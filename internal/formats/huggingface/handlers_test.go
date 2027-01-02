package huggingface

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/huggingface/rows"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/test/hfstub"
)

// TestR_HF_009_WhoamiNamesTheCaller: whoami-v2 names a signed-in caller as a user, so that hf auth login accepts a Quader token, in an
// answer nothing stores, and answers 401 with a Bearer challenge to an anonymous caller (R-HF-009). Unit tier, microseconds, no data.
func TestR_HF_009_WhoamiNamesTheCaller(t *testing.T) {
	h := remoteHost(upstream(), formattest.HostOptions{Subject: authz.Subject{Kind: principal.KindUser, ID: "u1", Name: "alice"}})
	resp, err := h.Serve(context.Background(), http.MethodGet, whoamiPath, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	var who struct{ Type, Name string }
	if resp.Code != http.StatusOK || json.Unmarshal(resp.Body.Bytes(), &who) != nil || who.Type != "user" || who.Name != "alice" {
		t.Errorf("signed in: %d %s", resp.Code, resp.Body.String())
	}
	if h := resp.Header(); h.Get("Cache-Control") != "no-store" || h.Get("ETag") != "" {
		t.Errorf("signed in: Cache-Control %q, ETag %q, want no-store and none", h.Get("Cache-Control"), h.Get("ETag"))
	}
	anon := remoteHost(upstream(), formattest.HostOptions{Subject: authz.Subject{Anonymous: true}})
	resp, err = anon.Serve(context.Background(), http.MethodGet, whoamiPath, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Code != http.StatusUnauthorized || !strings.HasPrefix(resp.Header().Get("WWW-Authenticate"), "Bearer ") {
		t.Errorf("anonymous: %d %v", resp.Code, resp.Header())
	}
}

// TestR_HF_005_R_HF_016_PathsInfoAnswersFromTheListing: paths-info answers the entries of the named paths from the stored listing,
// form-encoded or JSON, leaves out a path the commit lacks, sends no POST upstream, and refuses a form of more than 1,000 paths (R-HF-005,
// R-HF-016). Unit tier, milliseconds; the fixture's listing of three entries.
func TestR_HF_005_R_HF_016_PathsInfoAnswersFromTheListing(t *testing.T) {
	for _, tc := range []struct {
		name, contentType, body string
		want                    []string
	}{
		{"form", "application/x-www-form-urlencoded", "paths=config.json&paths=nope&paths=model.gguf", []string{"config.json", "model.gguf"}},
		{"json", "application/json", `{"paths":["README.md"]}`, []string{"README.md"}},
	} {
		h := remoteHost(upstream(), formattest.HostOptions{})
		resp, err := h.Serve(context.Background(), http.MethodPost, "api/models/"+testModel+"/paths-info/main", strings.NewReader(tc.body), false,
			func(r *http.Request) { r.Header.Set("Content-Type", tc.contentType) })
		if err != nil {
			t.Fatal(err)
		}
		var got []Entry
		if resp.Code != http.StatusOK || json.Unmarshal(resp.Body.Bytes(), &got) != nil {
			t.Fatalf("%s: %d %s", tc.name, resp.Code, resp.Body.String())
		}
		var paths []string
		for _, e := range got {
			paths = append(paths, e.Path)
		}
		if strings.Join(paths, ",") != strings.Join(tc.want, ",") || resp.Header().Get(headerRepoCommit) != refusedCommit {
			t.Errorf("%s: paths %v, commit %q, want %v", tc.name, paths, resp.Header().Get(headerRepoCommit), tc.want)
		}
	}
	h := remoteHost(upstream(), formattest.HostOptions{})
	form := strings.Repeat("paths=a&", MaxPathsInfoPaths) + "paths=a"
	resp, err := h.Serve(context.Background(), http.MethodPost, "api/models/"+testModel+"/paths-info/main", strings.NewReader(form), false)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Code != http.StatusBadRequest {
		t.Errorf("1,001 paths: %d, want 400", resp.Code)
	}
}

// TestR_HF_006_AHeadOfAFileIsAnsweredFromTheListing: a HEAD of a file names the commit, the identity and the size as huggingface_hub reads
// them, without a request for the file; an LFS file's identity is its SHA-256 (R-HF-006, Q-HF-7). Unit tier, milliseconds, no data.
func TestR_HF_006_AHeadOfAFileIsAnsweredFromTheListing(t *testing.T) {
	m := upstream()
	h := remoteHost(m, formattest.HostOptions{})
	resp, err := h.Serve(context.Background(), http.MethodHead, testModel+"/resolve/main/model.gguf", nil, false)
	if err != nil {
		t.Fatal(err)
	}
	f := commitFiles(refusedCommit)[2]
	var lfs string
	page, err := parsePage(listingDoc(commitFiles(refusedCommit)))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range page.Entries {
		if e.Path == f.path {
			lfs = e.LFS.OID
		}
	}
	hd := resp.Header()
	size := strconv.Itoa(len(f.data))
	switch {
	case resp.Code != http.StatusOK:
		t.Fatalf("%d %v", resp.Code, hd)
	case hd.Get(headerRepoCommit) != refusedCommit, hd.Get("X-Linked-Etag") != `"`+lfs+`"`, hd.Get("ETag") != `"`+lfs+`"`:
		t.Errorf("identity: %v, want commit %s and ETag %q", hd, refusedCommit, lfs)
	case hd.Get("X-Linked-Size") != size, hd.Get("Content-Length") != size:
		t.Errorf("size: %v, want %s", hd, size)
	case hd.Get("Location") != "" || hd.Get("X-Xet-Hash") != "":
		t.Errorf("a redirect or a Xet header: %v", hd)
	}
	for _, a := range m.Asked() {
		if strings.HasPrefix(a, "artifact ") {
			t.Errorf("the HEAD fetched the file: %v", m.Asked())
		}
	}
}

// TestR_HF_004_TheModelInfoCarriesNoXetHash: the model info a client reads names no xetHash, so that no client takes the Xet road past
// Quader, and its sha is the commit the revision resolved to (R-HF-004). Unit tier, microseconds, a document of a few hundred bytes.
func TestR_HF_004_TheModelInfoCarriesNoXetHash(t *testing.T) {
	h := remoteHost(upstream(), formattest.HostOptions{})
	resp, err := h.Serve(context.Background(), http.MethodGet, "api/models/"+testModel+"/revision/v1.0", nil, false)
	if err != nil {
		t.Fatal(err)
	}
	var info struct{ SHA string }
	if resp.Code != http.StatusOK || strings.Contains(resp.Body.String(), "xetHash") || json.Unmarshal(resp.Body.Bytes(), &info) != nil || info.SHA != keptCommit {
		t.Errorf("%d %s", resp.Code, resp.Body.String())
	}
	out, err := withoutXet(free(), []byte(`{"a":[{"xetHash":"1","b":{"xetHash":"2","c":3}}],"xetHash":"4"}`))
	if err != nil || string(out) != `{"a":[{"b":{"c":3}}]}` {
		t.Errorf("withoutXet: %s %v", out, err)
	}
}

// TestR_HF_004_TheDefaultBranchNamesOneCommitWhateverTheClientAsks: the upstream's model info without a revision names the commit before
// a push and its model info of main the commit after, as two documents fetched on either side of the push do; the model info without a
// revision, the model info of main and a HEAD of a file by main name one commit, main's, never one of each (R-HF-004). Unit tier,
// milliseconds, documents of a few hundred bytes.
func TestR_HF_004_TheDefaultBranchNamesOneCommitWhateverTheClientAsks(t *testing.T) {
	m := upstream()
	m.Docs[InfoPath(testModel)] = modelInfoDoc(testModel, keptCommit)
	h := remoteHost(m, formattest.HostOptions{})
	for _, rq := range []struct{ method, path string }{
		{http.MethodGet, "api/models/" + testModel},
		{http.MethodGet, "api/models/" + testModel + "/revision/" + defaultRevision},
		{http.MethodHead, testModel + "/resolve/" + defaultRevision + "/config.json"},
	} {
		resp, err := h.Serve(context.Background(), rq.method, rq.path, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		var info struct{ SHA string }
		switch got := resp.Header().Get(headerRepoCommit); {
		case resp.Code != http.StatusOK || got != refusedCommit:
			t.Errorf("%s %s: %d, commit %s, want main's %s", rq.method, rq.path, resp.Code, got, refusedCommit)
		case rq.method == http.MethodGet && (json.Unmarshal(resp.Body.Bytes(), &info) != nil || info.SHA != refusedCommit):
			t.Errorf("%s %s: the body names %q, want main's %s", rq.method, rq.path, info.SHA, refusedCommit)
		}
	}
}

// TestR_HF_005_R_HF_016_AnUpstreamTreePageIsStoredWithTheMembersTheFormatKeeps: a tree page as the Hub wrote it (recorded once,
// testdata/catalogue/tree.json, 1.6 KB) is stored with type, oid, size, lfs and path; the xetHash is dropped; a Link to the next page
// becomes the page's cursor, and one to another host refuses the page (R-HF-005, R-HF-016). Unit tier, microseconds.
func TestR_HF_005_R_HF_016_AnUpstreamTreePageIsStoredWithTheMembersTheFormatKeeps(t *testing.T) {
	raw, err := os.ReadFile("testdata/catalogue/tree.json")
	if err != nil {
		t.Fatal(err)
	}
	self := mustURL(t, "https://huggingface.co/api/models/x/y/tree/main")
	doc, err := convertPage(free(), raw, []string{`<https://huggingface.co/api/models/x/y/tree/main?cursor=abc>; rel="next"`}, self)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(doc), "xetHash") {
		t.Errorf("the stored page keeps a xetHash: %s", doc)
	}
	page, err := parsePage(doc)
	if err != nil {
		t.Fatal(err)
	}
	var lfs int
	for _, e := range page.Entries {
		if e.LFS != nil {
			lfs++
		}
	}
	if len(page.Entries) == 0 || lfs == 0 || page.Next != "abc" {
		t.Errorf("%d entries, %d in LFS, next %q", len(page.Entries), lfs, page.Next)
	}
	if _, err := convertPage(free(), raw, []string{`<https://evil.example/api/models/x/y/tree/main?cursor=abc>; rel="next"`}, self); err == nil {
		t.Error("a Link to another host was taken")
	}
	for _, bad := range []string{
		`[{"type":"file","oid":"zz","size":1,"path":"a"}]`,
		`[{"type":"file","oid":"` + strings.Repeat("a", 40) + `","size":-1,"path":"a"}]`,
		`[{"type":"file","oid":"` + strings.Repeat("a", 40) + `","size":1,"path":"../a"}]`,
		`[{"type":"link","oid":"` + strings.Repeat("a", 40) + `","size":1,"path":"a"}]`,
	} {
		if _, err := convertPage(free(), []byte(bad), nil, self); err == nil {
			t.Errorf("%s was taken", bad)
		}
	}
}

// TestR_HF_005_R_HF_016_APageMayEndOnTheLongestPath: the test upstream's page that ends on a path of MaxFilePathBytes, whose cursor is as
// long as a cursor may be, is stored with that cursor, and the request its variant leads to brings the page after it (R-HF-005, R-HF-016).
// Unit tier, no network, two pages of five entries.
func TestR_HF_005_R_HF_016_APageMayEndOnTheLongestPath(t *testing.T) {
	stub, err := hfstub.New(hfstub.Config{})
	if err != nil {
		t.Fatal(err)
	}
	c, err := stub.Commit(hfstub.DatasetLongPaths, hfstub.DefaultBranch)
	if err != nil {
		t.Fatal(err)
	}
	base := mustURL(t, "https://127.0.0.1/")
	path := ListingPath(hfstub.DatasetLongPaths, c.SHA)
	read := func(cursor string) listingPage {
		t.Helper()
		u, err := upstreamURL(base, formats.Path{Path: path}, pageVariant(cursor))
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		stub.ServeHTTP(w, httptest.NewRequest(http.MethodGet, u.String(), nil))
		if w.Code != http.StatusOK {
			t.Fatalf("the upstream's page: %d %s", w.Code, w.Body)
		}
		doc, err := convertPage(free(), w.Body.Bytes(), w.Header().Values("Link"), u)
		if err != nil {
			t.Fatalf("the page is refused: %v", err)
		}
		page, err := parsePage(doc)
		if err != nil {
			t.Fatal(err)
		}
		return page
	}
	first := read("")
	last := first.Entries[len(first.Entries)-1].Path
	if len(last) != MaxFilePathBytes || last != hfstub.LongPath() || len(first.Next) != maxCursorBytes || maxCursorBytes != hfstub.LongCursor {
		t.Fatalf("the first page ends on a path of %d bytes, its cursor has %d", len(last), len(first.Next))
	}
	if second := read(first.Next); len(second.Entries) != 1 || second.Entries[0].Path != CardFile || second.Next != "" {
		t.Errorf("the second page: %+v", second)
	}
	if validCursor(first.Next + "=") {
		t.Errorf("a cursor of %d bytes is taken", len(first.Next)+1)
	}
}

// TestR_HF_012_DownloadFilesMatchesAsFromPretrainedReads: "*" stays within a segment, "**" crosses segments, and a pattern without "/"
// matches a file at the top level only (R-HF-012). Unit tier, microseconds.
func TestR_HF_012_DownloadFilesMatchesAsFromPretrainedReads(t *testing.T) {
	m := newFileMatcher(DefaultDownloadFiles())
	for p, want := range map[string]bool{
		"config.json": true, "model.safetensors": true, "tokenizer.model": true, "chat_template.jinja": true, "onnx/config.json": false,
		"model.gguf": false, "pytorch_model.bin": false,
	} {
		if m.Match(p) != want {
			t.Errorf("default %q: %v, want %v", p, !want, want)
		}
	}
	deep := newFileMatcher([]string{"onnx/**", "a.b"})
	for p, want := range map[string]bool{"onnx/model.onnx": true, "onnx/x/y.onnx": true, "a.b": true, "axb": false, "model.onnx": false} {
		if deep.Match(p) != want {
			t.Errorf("deep %q: %v, want %v", p, !want, want)
		}
	}
	if (fileMatcher{}).Match("config.json") {
		t.Error("no pattern matched a file")
	}
}

// TestR_HF_007_NoChecksumPolicyButTheDefaultApplies: every file is verified whatever the policy says, so ignore and pass-through are not
// applicable, and require is not either: a file in git announces no SHA-256 and would be refused, config.json of every model with it
// (R-HF-007, Q-HF-9, Q-HF-34). The repository validation's 422 for each is its own test's. Unit tier, microseconds.
func TestR_HF_007_NoChecksumPolicyButTheDefaultApplies(t *testing.T) {
	if d := New().Descriptor(); !d.ChecksumAlwaysVerified || !d.ChecksumRequireUnsupported {
		t.Errorf("ChecksumAlwaysVerified %t, ChecksumRequireUnsupported %t, want both", d.ChecksumAlwaysVerified, d.ChecksumRequireUnsupported)
	}
}

// TestR_HF_007_AFileThatIsNotTheListingsIsNotStored: the gate announces for an LFS file the SHA-256 its commit's listing names, the
// digest of the bytes the engine holds the download to, and none for a file in git; the fill inspection holds a git file to the git
// blob digest and every file to the size the listing names, and refuses a different file with upstream_integrity_mismatch; a listing no
// longer at hand refuses as retryable (R-HF-007). A dataset's files are held as a model's (R-HF-042). Unit tier, microseconds; files of
// a few dozen bytes.
func TestR_HF_007_AFileThatIsNotTheListingsIsNotStored(t *testing.T) {
	for _, c := range []struct{ pkg, git, lfs string }{
		{testModel, "config.json", "model.gguf"},
		{testDataset, "data/train.csv", "data/train.parquet"},
	} {
		t.Run(c.pkg, func(t *testing.T) {
			h := remoteHost(upstream(), formattest.HostOptions{})
			files := map[string][]byte{}
			for _, f := range hubFiles(c.pkg, refusedCommit) {
				files[f.path] = f.data
			}
			gate := func(file string) formats.Digests {
				t.Helper()
				rq, err := h.NewRequest(t.Context(), http.MethodGet, c.pkg+"/resolve/"+refusedCommit+"/"+file, nil)
				if err != nil {
					t.Fatal(err)
				}
				d, err := remoteAdapter{}.BeforeArtifact(t.Context(), h, rq, formats.Path{Path: FilePath(c.pkg, refusedCommit, file)})
				if err != nil {
					t.Fatalf("the gate of %s: %v", file, err)
				}
				return d
			}
			if d, want := gate(c.lfs), sha256.Sum256(files[c.lfs]); string(d.SHA256) != string(want[:]) || d.SHA512 != nil || d.SHA1 != nil {
				t.Errorf("the gate of the LFS file announces %x %x %x, want the SHA-256 %x of its bytes", d.SHA256, d.SHA512, d.SHA1, want)
			}
			if d := gate(c.git); d.SHA256 != nil || d.SHA512 != nil || d.SHA1 != nil {
				t.Errorf("the gate of the file in git announces %x %x %x, want none: its git blob SHA-1 is no digest of its bytes", d.SHA256, d.SHA512, d.SHA1)
			}
			rc := formats.RemoteContext{Repo: h.Repo(), Data: h.FormatData(ID)}
			inspect := func(path string, data []byte) error {
				_, err := remoteAdapter{}.InspectFill(t.Context(), rc, formats.Path{Path: FilePath(c.pkg, refusedCommit, path)}, formattest.Spool(data))
				return err
			}
			for _, f := range []string{c.git, c.lfs} {
				if err := inspect(f, files[f]); err != nil {
					t.Errorf("the listing's %s: %v", f, err)
				}
			}
			tampered := append([]byte(nil), files[c.git]...)
			tampered[0] ^= 1
			for name, data := range map[string][]byte{"other bytes": tampered, "another size": append(tampered, ' ')} {
				var e *errs.Error
				if err := inspect(c.git, data); !errors.As(err, &e) || e.Code != errs.CodeUpstreamIntegrityMismatch {
					t.Errorf("%s: %v, want %s", name, err, errs.CodeUpstreamIntegrityMismatch)
				}
			}
			other := formats.RemoteContext{Repo: h.Repo(), Data: &memStore{}}
			_, err := remoteAdapter{}.InspectFill(t.Context(), other, formats.Path{Path: FilePath(c.pkg, keptCommit, c.git)}, formattest.Spool(files[c.git]))
			var e *errs.Error
			if !errors.As(err, &e) || e.Kind != errs.UpstreamFailed || e.Code == errs.CodeUpstreamIntegrityMismatch {
				t.Errorf("a listing not at hand: %v", err)
			}
		})
	}
}

// TestR_HF_007_AFillWhoseListingLeftTheCacheIsStillVerified: a listing the replica's cache dropped while its file arrived is read again
// from the pages the remote stores: the listing's file is accepted, other bytes are refused as a mismatch, and the cache holds the
// listing again. A listing one of whose pages is not stored refuses as retryable (R-HF-007, Q-HF-2440). Unit tier, microseconds; two
// pages of one entry each.
func TestR_HF_007_AFillWhoseListingLeftTheCacheIsStillVerified(t *testing.T) {
	h := remoteHost(upstream(), formattest.HostOptions{})
	body := []byte("{}\n")
	oid, err := gitBlobOID(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatal(err)
	}
	page := func(variant, next string, e Entry) rows.Document {
		b, err := json.Marshal(listingPage{Next: next, Entries: []Entry{e}})
		if err != nil {
			t.Fatal(err)
		}
		return rows.Document{Path: ListingPath(testModel, keptCommit), Variant: variant, Body: b}
	}
	first := page("", "p2", Entry{Type: entryFile, OID: strings.Repeat("a", 40), Size: 1, Path: "a.txt"})
	second := page(pageVariant("p2"), "", Entry{Type: entryFile, OID: oid, Size: int64(len(body)), Path: "config.json"})
	inspect := func(st *memStore, data []byte) error {
		rc := formats.RemoteContext{Repo: h.Repo(), Data: st}
		_, err := remoteAdapter{}.InspectFill(t.Context(), rc, formats.Path{Path: FilePath(testModel, keptCommit, "config.json")}, formattest.Spool(data))
		return err
	}
	refused := func(err error, code string) bool {
		e, ok := errs.As(err)
		return ok && e.Kind == errs.UpstreamFailed && e.Code == code
	}
	st := &memStore{docs: []rows.Document{first, second}}
	if err := inspect(st, []byte("[]\n")); !refused(err, errs.CodeUpstreamIntegrityMismatch) {
		t.Errorf("other bytes: %v, want %s", err, errs.CodeUpstreamIntegrityMismatch)
	}
	st.docs = nil // the listing is in the cache again
	if err := inspect(st, body); err != nil {
		t.Errorf("the listing's file: %v", err)
	}
	if err := inspect(&memStore{docs: []rows.Document{first}}, body); !refused(err, errs.CodeUpstreamFailed) {
		t.Errorf("a listing without its second page: %v, want %s", err, errs.CodeUpstreamFailed)
	}
}

// TestR_HF_010_AnUnknownModelIsNoUnknownRevision: a model the upstream does not have answers 404 RepoNotFound also when it is asked by a
// revision, as huggingface_hub asks every model (revision/main, resolve/main); a revision a known model lacks answers 404
// RevisionNotFound (R-HF-010). Unit tier, milliseconds, no data.
func TestR_HF_010_AnUnknownModelIsNoUnknownRevision(t *testing.T) {
	h := remoteHost(upstream(), formattest.HostOptions{})
	for p, code := range map[string]string{
		"api/models/acme/unknown/revision/main":      codeRepoNotFound,
		"acme/unknown/resolve/main/config.json":      codeRepoNotFound,
		"api/models/" + testModel + "/revision/nope": codeRevisionNotFound,
		testModel + "/resolve/nope/config.json":      codeRevisionNotFound,
	} {
		resp, err := h.Serve(context.Background(), http.MethodGet, p, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		if resp.Code != http.StatusNotFound || resp.Header().Get(headerErrorCode) != code {
			t.Errorf("%s: %d %q, want 404 %s: %s", p, resp.Code, resp.Header().Get(headerErrorCode), code, resp.Body.String())
		}
	}
}

// TestR_AUTHZ_016_AFileHiddenInAReadableModelAnswersAsAMissingOne: a file a grant's pattern hides in a model the caller may read answers,
// by GET and by HEAD, the bytes and headers of a file the commit lacks: 404 EntryNotFound with the commit (R-HF-010). Unit tier,
// milliseconds, the fake upstream's documents of a few hundred bytes.
func TestR_AUTHZ_016_AFileHiddenInAReadableModelAnswersAsAMissingOne(t *testing.T) {
	hideGGUF := func(tg formats.Target) error {
		if strings.HasSuffix(tg.Path, "/model.gguf") {
			return authz.NotFound()
		}
		return nil
	}
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		hidden, err := remoteHost(upstream(), formattest.HostOptions{Allow: hideGGUF}).Serve(t.Context(), method, testModel+"/resolve/main/model.gguf", nil, false)
		if err != nil {
			t.Fatal(err)
		}
		missing, err := remoteHost(upstream(), formattest.HostOptions{}).Serve(t.Context(), method, testModel+"/resolve/main/nope.gguf", nil, false)
		if err != nil {
			t.Fatal(err)
		}
		if hidden.Code != http.StatusNotFound || hidden.Header().Get(headerErrorCode) != codeEntryNotFound || hidden.Header().Get(headerRepoCommit) != refusedCommit {
			t.Errorf("%s of a hidden file: %d %v", method, hidden.Code, hidden.Header())
		}
		if hidden.Body.String() != missing.Body.String() || !maps.EqualFunc(hidden.Header(), missing.Header(), slices.Equal) {
			t.Errorf("%s: a hidden file answers %d %v %s, a missing one %d %v %s", method, hidden.Code, hidden.Header(), hidden.Body,
				missing.Code, missing.Header(), missing.Body)
		}
	}
}

// TestR_HF_010_ErrorsTakeTheHubsShape: an error is the Hub's {"error"} with X-Error-Message, a 404 on a model's route is RepoNotFound and
// one elsewhere EntryNotFound, a 401 carries the Bearer challenge, a 429 the RateLimit header huggingface_hub waits by (R-HF-010).
// Unit tier, microseconds.
func TestR_HF_010_ErrorsTakeTheHubsShape(t *testing.T) {
	base := "/api/huggingface/it/main/"
	for _, tc := range []struct {
		name, path string
		err        error
		status     int
		header     map[string]string
	}{
		{"model", base + "api/models/acme/tiny", errs.E(errs.NotFound, errs.CodeNotFound, "gone"), 404, map[string]string{headerErrorCode: codeRepoNotFound}},
		{"other path", base + "nope", errs.E(errs.NotFound, errs.CodeNotFound, "gone"), 404, map[string]string{headerErrorCode: codeEntryNotFound}},
		{"anonymous", base + whoamiPath, errs.E(errs.Unauthenticated, errs.CodeUnauthenticated, "sign in"), 401, map[string]string{"WWW-Authenticate": defaultChallenge}},
		{"rate", base + "api/models/acme/tiny", errs.E(errs.RateLimited, errs.CodeRateLimited, "slow"), 429, map[string]string{"Retry-After": "1", "RateLimit": `"quader";r=0;t=1`}},
		{
			"upstream rate", base + "api/models/acme/tiny", errs.E(errs.Unavailable, errs.CodeUpstreamRateLimited, "slow", errs.WithRetryAfter(2*time.Minute)), 429,
			map[string]string{"Retry-After": "120", "RateLimit": `"quader";r=0;t=120`},
		},
		{
			"unavailable", base + "api/models/acme/tiny", errs.E(errs.Unavailable, errs.CodeUpstreamAssumedOffline, "down", errs.WithRetryAfter(time.Minute)), 503,
			map[string]string{"Retry-After": "60", "RateLimit": ""},
		},
	} {
		r := httptest.NewRequest(http.MethodGet, tc.path, nil)
		w := httptest.NewRecorder()
		Format{}.WriteError(w, r, tc.err)
		var body errorBody
		if w.Code != tc.status || json.Unmarshal(w.Body.Bytes(), &body) != nil || body.Error == "" || w.Header().Get(headerErrorMessage) != body.Error {
			t.Errorf("%s: %d %s %v", tc.name, w.Code, w.Body.String(), w.Header())
		}
		for k, v := range tc.header {
			if got := w.Header().Get(k); got != v {
				t.Errorf("%s: %s %q, want %q", tc.name, k, got, v)
			}
		}
	}
}

// TestR_HF_002_NamesAndRevisions: a model ID is what huggingface_hub 2.7.0's validate_repo_id takes, one or two segments of 1 to 96 of
// the Hub's characters, without "--" or "..", a leading or trailing "-" or ".", or a trailing ".git", and without a reserved first
// segment; a commit is 40 hexadecimal characters, compared without case; a revision is one opaque segment (its "/" escaped into the
// stored path) without control characters or backslash, not "." or "..", at most 255 bytes (R-HF-002, Q-HF-124). Unit tier,
// microseconds.
func TestR_HF_002_NamesAndRevisions(t *testing.T) {
	seg := strings.Repeat("a", MaxSegmentBytes)
	for id, want := range map[string]bool{
		"gpt2": true, "Qwen/Qwen2.5-0.5B-Instruct": true, "_a/b_": true, "a.b-c_d/E.F-g_9": true,
		seg: true, seg + "/" + seg: true, seg + "a": false, seg + "a/" + seg: false, seg + "/" + seg + "a": false,
		"a/b/c": false, "/a": false, "a/": false, "api/x": false, "datasets/x": false, "spaces/x": false, "a/resolve": false,
		"a/" + keptCommit: false, "-a/b": false, ".a/b": false, "a-/b": false, "a/b.": false, "a/-b": false,
		"a--b/c": false, "a/b..c": false, "a/b.git": false, "b.git": false, "a.git/b": true, "a/b.GIT": true,
		"a b/c": false, "a/b+c": false, "caf\u00e9/x": false, "": false,
	} {
		if ValidID(id) != want {
			t.Errorf("ValidID(%q) = %v", id, !want)
		}
	}
	upper := strings.ToUpper(keptCommit)
	if c, ok := CommitOf(upper); !ok || c != keptCommit {
		t.Errorf("CommitOf(%q) = %q %v", upper, c, ok)
	}
	for rev, want := range map[string]bool{
		"main": true, "refs/pr/1": true, "v1.0": true, "..": false, ".": false, `a\b`: false, "a\x00b": false, "": false,
		strings.Repeat("a", MaxRevisionBytes+1): false,
	} {
		if ValidRevision(rev) != want {
			t.Errorf("ValidRevision(%q) = %v", rev, !want)
		}
	}
	for _, c := range []struct {
		name         string
		stored, read bool // a write may store it; an upstream's listing may name it
	}{
		{"feature/x", true, true},
		{".gitattributes", true, true},
		{"caf\u00e9 notes.txt", true, true},
		{seg + "/" + seg, true, true},
		{"invoice\u202efdp.exe", false, true},
		{"left\u200eto-right", false, true},
		{strings.Repeat("a", 256), false, true},
		{"a/../b", false, false},
		{"a/./b", false, false},
		{"a//b", false, false},
		{"a/", false, false},
		{"/a", false, false},
		{"a\u0085b", false, false},
	} {
		if validRefName(c.name) != c.stored {
			t.Errorf("validRefName(%q) = %v", c.name, !c.stored)
		}
		if err := checkCommitPath(c.name); (err == nil) != c.stored || (err != nil && errs.KindOf(err) != errs.Invalid) {
			t.Errorf("checkCommitPath(%q) = %v, want it taken: %v", c.name, err, c.stored)
		}
		if ValidListedPath(c.name) != c.read {
			t.Errorf("ValidListedPath(%q) = %v", c.name, !c.read)
		}
	}
}

func mustURL(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// TestR_HF_041_ADatasetsNamesPathsAndUpstreamURLs: a dataset's package is datasets/ and an ID of R-HF-002's grammar, one or two
// segments; no model ID begins with datasets/ (nor with kernels/ or buckets/), so a dataset and a model of one ID are two packages with
// paths of their own; each canonical path of R-HF-041 is read back as the dataset's and from its request, the upstream's URL of each is
// the Hub's for a dataset, a screen renews the dataset's documents and a cleanup rule keeps the commits its refs name, not the model's
// (R-HF-041, R-HF-042). Unit tier, about a millisecond; documents of a few hundred bytes.
func TestR_HF_041_ADatasetsNamesPathsAndUpstreamURLs(t *testing.T) {
	for pkg, want := range map[string]bool{
		testDataset: true, "datasets/imdb": true, testModel: true, "gpt2": true,
		"datasets": false, "datasets/": false, "datasets/a/b/c": false, "datasets/datasets/x": false, "datasets/api/x": false,
		"datasets/a/resolve": false, "datasets/a/b.git": false, "kernels/x": false, "buckets/x": false, "spaces/x": false,
	} {
		if ValidPackage(pkg) != want {
			t.Errorf("ValidPackage(%q) = %v", pkg, !want)
		}
		if got, ok := (names{}).Normalize(pkg); ok != want || got != pkg {
			t.Errorf("Normalize(%q) = %q %v", pkg, got, ok)
		}
	}
	if ValidID(testDataset) || ValidID("datasets/x") {
		t.Error("a dataset's package name is taken as a model ID")
	}
	if FilePath(testModel, keptCommit, "a") == FilePath(testDataset, keptCommit, "a") || InfoPath(testModel) == InfoPath(testDataset) {
		t.Error("a model and a dataset of one ID share a path")
	}

	conv := "refs/convert/parquet"
	for _, tc := range []struct {
		path, request, upstream string
		kind                    int
		rev, commit, file       string
	}{
		{
			FilePath(testDataset, keptCommit, "data/train.parquet"), testDataset + "/resolve/" + keptCommit + "/data/train.parquet",
			"datasets/acme/tiny/resolve/" + keptCommit + "/data/train.parquet", kindFile, "", keptCommit, "data/train.parquet",
		},
		{
			FilePath("datasets/imdb", keptCommit, "a.csv"), "datasets/imdb/resolve/" + keptCommit + "/a.csv",
			"datasets/imdb/resolve/" + keptCommit + "/a.csv", kindFile, "", keptCommit, "a.csv",
		},
		{InfoPath(testDataset), "api/datasets/acme/tiny", "api/datasets/acme/tiny", kindModelInfo, "", "", ""},
		{
			RevisionInfoPath(testDataset, conv), "api/datasets/acme/tiny/revision/refs%2Fconvert%2Fparquet",
			"api/datasets/acme/tiny/revision/refs%2Fconvert%2Fparquet", kindRevisionInfo, conv, "", "",
		},
		{
			RevisionInfoPath(testDataset, keptCommit), "api/datasets/acme/tiny/revision/" + keptCommit,
			"api/datasets/acme/tiny/revision/" + keptCommit, kindRevisionInfo, keptCommit, keptCommit, "",
		},
		{
			ListingPath(testDataset, keptCommit), "api/datasets/acme/tiny/tree/" + keptCommit,
			"api/datasets/acme/tiny/tree/" + keptCommit + "?recursive=true", kindListing, "", keptCommit, "",
		},
		{RefsPath(testDataset), "api/datasets/acme/tiny/refs", "api/datasets/acme/tiny/refs", kindRefs, "", "", ""},
	} {
		s, ok := parseStored(tc.path)
		if !ok || s.id != testDataset && s.id != "datasets/imdb" || s.kind != tc.kind || s.rev != tc.rev || s.commit != tc.commit || s.file != tc.file {
			t.Errorf("parseStored(%q) = %+v %v", tc.path, s, ok)
		}
		got, ok := (Format{}).StoredPath(tc.request)
		if clean, err := repository.CleanPath(got); !ok || err != nil || clean.Path != tc.path {
			t.Errorf("the request %s stands for %q %v, want %s", tc.request, got, ok, tc.path)
		}
		u, err := upstreamURL(mustURL(t, hubURL), formats.Path{Path: tc.path}, pageVariant(""))
		if err != nil || u.String() != hubURL+tc.upstream {
			t.Errorf("the upstream's URL of %s: %v %v, want %s", tc.path, u, err, hubURL+tc.upstream)
		}
	}
	if u, err := upstreamURL(mustURL(t, hubURL), formats.Path{Path: FilePath(testModel, keptCommit, "config.json")}, ""); err != nil ||
		u.String() != hubURL+"acme/tiny/resolve/"+keptCommit+"/config.json" {
		t.Errorf("a model's file: %v %v", u, err)
	}
	for p, want := range map[string]string{
		testDataset + "/" + keptCommit + "/data/": testDataset, "datasets/acme/tiny/": testDataset, "datasets/imdb/": "datasets/imdb",
		"models/acme/tiny/": testModel, "datasets/": "", "datasets/api/x/": "",
	} {
		if got := (Format{}).Classify(formats.Path{Path: p, Folder: true}); got.Package != want {
			t.Errorf("the folder %s belongs to %q, want %q", p, got.Package, want)
		}
	}
	if p, ok := (Format{}).PackageDocumentPath(testDataset); !ok || p.Path != "api/datasets/acme/tiny" {
		t.Errorf("the package document of a dataset: %v %v", p, ok)
	}

	pages := (remoteAdapter{}).ViewPages(testDataset, keptCommit)
	if len(pages) != 3 || pages[0].Path.Path != InfoPath(testDataset) || pages[1].Path.Path != RefsPath(testDataset) ||
		pages[2].Path.Path != RevisionInfoPath(testDataset, keptCommit) {
		t.Errorf("a dataset's screen renews %v", pages)
	}
	st := &memStore{docs: []rows.Document{
		{Path: RefsPath(testDataset), ValidatedAt: time.Now(), Body: refsDocOf(refusedCommit, keptCommit)},
		{Path: RefsPath(testModel), ValidatedAt: time.Now(), Body: refsDocOf(otherCommit, otherCommit)},
	}}
	prot, err := New().CleanupProtected(context.Background(), portsOf{st}, formats.RepoRef{ID: 4, Class: formats.Remote}, []string{testDataset})
	if err != nil || len(prot[testDataset]) != 2 || prot[testDataset][keptCommit] == nil || prot[testDataset][refusedCommit] == nil {
		t.Errorf("a cleanup rule keeps of the dataset %v %v", prot, err)
	}
}

// datasetTwinName is a model route's twin's name by R-HF-042's rule: "dataset" where the model route's name has "model" or nothing.
func datasetTwinName(model string) string {
	switch rest := strings.TrimPrefix(model, "huggingface."); {
	case strings.HasPrefix(rest, "model."), strings.HasPrefix(rest, "model_"):
		return "huggingface.dataset" + strings.TrimPrefix(rest, "model")
	case strings.HasSuffix(rest, "_page.get"):
		return "huggingface.dataset_" + rest
	default:
		return "huggingface.dataset." + rest
	}
}

// TestR_HF_042_EveryModelRouteHasADatasetTwin: every route that names a model has one dataset twin, named by R-HF-042's rule, of its
// method, kind, action, classes and grants; the shared routes have none. Each twin's example matches the twin and no model route, and
// with the type's prefix taken out it is an example of the model route, so a dataset's path reads as the model's does (R-HF-042,
// Q-HF-140). Unit tier, about a millisecond, no data.
func TestR_HF_042_EveryModelRouteHasADatasetTwin(t *testing.T) {
	routes := (Format{}).Routes()
	byName := map[string]formats.Route{}
	for _, r := range routes {
		byName[r.Name] = r
	}
	twins := 0
	for _, m := range routes {
		if strings.HasPrefix(m.Name, "huggingface.dataset") {
			continue
		}
		d, ok := byName[datasetTwinName(m.Name)]
		if m.PackageParam == "" {
			if ok {
				t.Errorf("the shared route %s has a twin %s", m.Name, d.Name)
			}
			continue
		}
		if !ok {
			t.Errorf("the route %s has no twin %s", m.Name, datasetTwinName(m.Name))
			continue
		}
		twins++
		if d.Method != m.Method || d.Kind != m.Kind || d.Action != m.Action || !slices.Equal(d.Classes, m.Classes) || d.PackageParam != m.PackageParam ||
			d.UploadGrant != m.UploadGrant || d.XetToken != m.XetToken || d.DownloadGrant != m.DownloadGrant || d.RegistryTokenGrant != m.RegistryTokenGrant ||
			d.DownloadGrantTTL != m.DownloadGrantTTL || d.HubTokenSpelling != m.HubTokenSpelling {
			t.Errorf("the twin %s differs from %s: %+v", d.Name, m.Name, d)
		}
		for _, ex := range d.Examples {
			r, params, err := (Format{}).Match(d.Method, ex)
			if err != nil || r.Name != d.Name || !strings.HasPrefix(params.Get(paramModel), datasetPrefix) {
				t.Errorf("%s %s matches %v %v %v, want %s of a dataset", d.Method, ex, r, params, err, d.Name)
				continue
			}
			model := strings.Replace(strings.Replace(ex, apiDatasets+"/", apiModels+"/", 1), datasetPrefix, "", 1)
			if r, mp, err := (Format{}).Match(m.Method, model); err != nil || r.Name != m.Name || datasetPrefix+mp.Get(paramModel) != params.Get(paramModel) {
				t.Errorf("%s with the type's prefix taken out, %s, matches %v %v %v, want %s", ex, model, r, mp, err, m.Name)
			}
		}
	}
	if twins != 25 {
		t.Errorf("%d twins, R-HF-042 names 25", twins)
	}
}

// TestR_HF_042_ADatasetsReadsAnswerThroughItsTwins: over a remote of a Hub that holds a model and a dataset of one ID, the dataset's info,
// tree, paths-info, refs and files answer from the dataset's documents, a file the dataset lacks and the model holds answers 404
// EntryNotFound with the commit, and the model's routes still answer the model's; a HEAD of a file is a probe of the dataset's file and
// its card; the paths a dataset's API does not offer answer 404 EntryNotFound, a dataset the upstream lacks
// RepoNotFound, a revision RevisionNotFound; a dataset's write answers 405 on a remote; a file above the threshold names the Xet signals
// of the dataset's token route, and its reconstruction's links are the dataset's (R-HF-043); its pages redirect to its page; a gated
// dataset's refusal names the dataset (R-HF-010, R-HF-042).
// Unit tier, milliseconds; the fixture's files of a few dozen bytes.
func TestR_HF_042_ADatasetsReadsAnswerThroughItsTwins(t *testing.T) {
	ctx := context.Background()
	m := upstream()
	f := New()
	h := remoteHostOf(f, m, formattest.HostOptions{})
	bind(h)
	bindThreshold(f, h, 1)
	serve := func(method, path, body string) *formattest.Response {
		t.Helper()
		var rd io.Reader
		if body != "" {
			rd = strings.NewReader(body)
		}
		resp, err := h.Serve(ctx, method, path, rd, false, func(r *http.Request) {
			if body != "" {
				r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			}
		})
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	api := "api/datasets/" + testModel

	resp := serve(http.MethodGet, api, "")
	var info struct {
		ID, SHA string
		Tags    []string
	}
	if resp.Code != http.StatusOK || json.Unmarshal(resp.Body.Bytes(), &info) != nil || info.ID != testModel || info.SHA != refusedCommit ||
		resp.Header().Get(headerRepoCommit) != refusedCommit || strings.Contains(resp.Body.String(), "xetHash") || len(info.Tags) != 1 {
		t.Errorf("the dataset info: %d %s %v", resp.Code, resp.Body.String(), resp.Header())
	}
	resp = serve(http.MethodGet, api+"/tree/v1.0/data", "")
	var tree []Entry
	if resp.Code != http.StatusOK || json.Unmarshal(resp.Body.Bytes(), &tree) != nil || len(tree) != 2 || tree[0].Path != "data/train.csv" {
		t.Errorf("the dataset's tree: %d %s", resp.Code, resp.Body.String())
	}
	resp = serve(http.MethodPost, api+"/paths-info/main", "paths=data/train.parquet&paths=config.json")
	if resp.Code != http.StatusOK || json.Unmarshal(resp.Body.Bytes(), &tree) != nil || len(tree) != 1 || tree[0].LFS == nil {
		t.Errorf("the dataset's paths-info: %d %s", resp.Code, resp.Body.String())
	}
	if resp := serve(http.MethodGet, api+"/refs", ""); resp.Code != http.StatusOK || !strings.Contains(resp.Body.String(), keptCommit) {
		t.Errorf("the dataset's refs: %d %s", resp.Code, resp.Body.String())
	}

	file := testDataset + "/resolve/" + keptCommit + "/"
	before := len(m.ProbesSeen())
	resp = serve(http.MethodHead, file+"data/train.parquet", "")
	parquet := datasetFiles(keptCommit)[2].data
	sum := sha256.Sum256(parquet)
	repoURL := formattest.DefaultBaseURL + "/api/huggingface/" + h.Ref().Name.Project + "/" + h.Ref().Name.Key + "/"
	if resp.Code != http.StatusOK || resp.Header().Get("ETag") != `"`+hex.EncodeToString(sum[:])+`"` || resp.Header().Get(headerRepoCommit) != keptCommit ||
		resp.Header().Get(headerXetHash) != hex.EncodeToString(sum[:]) ||
		resp.Header().Get("Link") != "<"+repoURL+api+"/xet-read-token/"+keptCommit+`>; rel="xet-auth"` {
		t.Errorf("HEAD of a dataset's file above the threshold: %d %v", resp.Code, resp.Header())
	}
	want := formats.Probe{Name: testDataset, Version: keptCommit, Files: []formats.Path{
		{Path: FilePath(testDataset, keptCommit, "data/train.parquet")}, {Path: FilePath(testDataset, keptCommit, CardFile)},
	}}
	if p := m.ProbesSeen(); len(p) != before+1 || !reflect.DeepEqual(p[before], want) {
		t.Errorf("the HEAD's probe: %+v, want %+v", p[before:], want)
	}
	// A reconstruction starts its file's download whatever downloadOnProbe says (Q-HF-123), so it follows the probe's count.
	cas := xetReadPath + "/" + testDataset + "/" + keptCommit
	resp = serve(http.MethodGet, cas+"/v1/reconstructions/"+hex.EncodeToString(sum[:]), "")
	if resp.Code != http.StatusOK || !strings.Contains(resp.Body.String(), `"url":"`+repoURL+cas+"/xorbs/"+hex.EncodeToString(sum[:])+"/0") {
		t.Errorf("the reconstruction of a dataset's file: %d %s", resp.Code, resp.Body.String())
	}
	if resp := serve(http.MethodGet, file+"data/train.csv", ""); resp.Code != http.StatusOK || resp.Body.String() != string(datasetFiles(keptCommit)[1].data) {
		t.Errorf("GET of a dataset's file: %d %q", resp.Code, resp.Body.String())
	}
	for p, code := range map[string]string{
		file + "config.json": codeEntryNotFound, // the model's file, not the dataset's
		testModel + "/resolve/" + keptCommit + "/data/train.csv": codeEntryNotFound, // the dataset's file, not the model's
		"api/datasets/acme/nope":                                 codeRepoNotFound,
		"api/datasets/acme/nope/revision/main":                   codeRepoNotFound,
		"datasets/acme/nope/resolve/main/README.md":              codeRepoNotFound,
		api + "/revision/nope":                                   codeRevisionNotFound,
		"datasets/acme/tiny/resolve/nope/README.md":              codeRevisionNotFound,
		cas + "/v1/reconstructions/" + exampleSHA256:             codeEntryNotFound,
	} {
		resp := serve(http.MethodGet, p, "")
		if resp.Code != http.StatusNotFound || resp.Header().Get(headerErrorCode) != code {
			t.Errorf("GET %s: %d %q, want 404 %s: %s", p, resp.Code, resp.Header().Get(headerErrorCode), code, resp.Body.String())
		}
		if code == codeEntryNotFound && strings.Contains(p, "/resolve/"+keptCommit) && resp.Header().Get(headerRepoCommit) != keptCommit {
			t.Errorf("GET %s names no commit: %v", p, resp.Header())
		}
	}
	// What the Hub has and Quader does not offer matches no route, so its 404 is EntryNotFound: the Hub's list and search of datasets,
	// the dataset viewer's info and parquet, a dataset's commits, settings and copies, and the Hub's other repository types.
	for _, p := range []string{
		"api/datasets", "info", "parquet", api + "/commits/main", api + "/settings", api + "/lfs-files/duplicate",
		"spaces/acme/tiny/resolve/main/app.py", "kernels/tiny/resolve/main/x", "buckets/tiny/resolve/main/x",
	} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			if r, _, err := (Format{}).Match(method, p); err == nil {
				t.Errorf("%s %s matches %s", method, p, r.Name)
			}
		}
		w := httptest.NewRecorder()
		Format{}.WriteError(w, httptest.NewRequest(http.MethodGet, "/api/huggingface/ml/hf/"+p, nil), errs.NotFoundBecause("no route"))
		if w.Code != http.StatusNotFound || w.Header().Get(headerErrorCode) != codeEntryNotFound {
			t.Errorf("the 404 of %s: %d %v", p, w.Code, w.Header())
		}
	}
	// The dispatcher answers a route that does not serve the class remote 405 (Route.ServesClass); the kit's host serves it.
	if r, _, err := (Format{}).Match(http.MethodPost, api+"/commit/main"); err != nil || r.Name != RouteDatasetCommit || r.ServesClass(formats.Remote) {
		t.Errorf("a dataset's commit serves the class remote: %v %v", r, err)
	}
	if resp := serve(http.MethodGet, testModel+"/resolve/"+keptCommit+"/config.json", ""); resp.Code != http.StatusOK {
		t.Errorf("the model beside the dataset: %d %s", resp.Code, resp.Body.String())
	}

	page := formattest.DefaultBaseURL + "/ui/projects/" + h.Ref().Name.Project + "/packages/huggingface/datasets/acme/tiny"
	for p, want := range map[string]string{testDataset: page, testDataset + "/commit/" + keptCommit: page + "@" + keptCommit} {
		if resp := serve(http.MethodGet, p, ""); resp.Code != http.StatusFound || resp.Header().Get("Location") != want {
			t.Errorf("%s: %d to %q, want 302 to %s", p, resp.Code, resp.Header().Get("Location"), want)
		}
	}

	gated := http.Header{}
	gated.Set(headerErrorCode, codeGatedRepo)
	for pkg, what := range map[string]string{testDataset: `the dataset "acme/tiny"`, testModel: `the model "acme/tiny"`} {
		got := remoteAdapter{}.ReadRefusal(formats.Path{Path: FilePath(pkg, keptCommit, "a")}, http.StatusUnauthorized, gated)
		if got.Err == nil || !strings.Contains(got.Err.Error(), what) {
			t.Errorf("the gated refusal of %s: %v, want it to name %s", pkg, got.Err, what)
		}
	}
}
