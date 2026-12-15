package huggingface

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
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
)

// TestR_HF_009_WhoamiNamesTheCaller: whoami-v2 names a signed-in caller as a user, so that hf auth login accepts a Quader token, and
// answers 401 with a Bearer challenge to an anonymous caller (R-HF-009). Unit tier, microseconds, no data.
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
	out, err := withoutXet([]byte(`{"a":[{"xetHash":"1","b":{"xetHash":"2","c":3}}],"xetHash":"4"}`))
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
	m.Docs[ModelInfoPath(testModel)] = modelInfoDoc(testModel, keptCommit)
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
	doc, err := convertPage(raw, []string{`<https://huggingface.co/api/models/x/y/tree/main?cursor=abc>; rel="next"`}, self)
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
	if _, err := convertPage(raw, []string{`<https://evil.example/api/models/x/y/tree/main?cursor=abc>; rel="next"`}, self); err == nil {
		t.Error("a Link to another host was taken")
	}
	for _, bad := range []string{
		`[{"type":"file","oid":"zz","size":1,"path":"a"}]`,
		`[{"type":"file","oid":"` + strings.Repeat("a", 40) + `","size":-1,"path":"a"}]`,
		`[{"type":"file","oid":"` + strings.Repeat("a", 40) + `","size":1,"path":"../a"}]`,
		`[{"type":"link","oid":"` + strings.Repeat("a", 40) + `","size":1,"path":"a"}]`,
	} {
		if _, err := convertPage([]byte(bad), nil, self); err == nil {
			t.Errorf("%s was taken", bad)
		}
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

// TestR_HF_007_AFileThatIsNotTheListingsIsNotStored: the fill inspection holds a git file to the git blob digest and every file to the
// size the commit's listing names, and refuses a different file with upstream_integrity_mismatch; a listing no longer at hand refuses as
// retryable (R-HF-007). Unit tier, microseconds; files of a few dozen bytes.
func TestR_HF_007_AFileThatIsNotTheListingsIsNotStored(t *testing.T) {
	h := remoteHost(upstream(), formattest.HostOptions{})
	resp, err := h.Serve(context.Background(), http.MethodGet, "api/models/"+testModel+"/tree/"+refusedCommit, nil, false)
	if err != nil || resp.Code != http.StatusOK {
		t.Fatalf("the tree that puts the listing in the cache: %v %d", err, resp.Code)
	}
	rc := formats.RemoteContext{Repo: h.Repo(), Data: h.FormatData(ID)}
	files := commitFiles(refusedCommit)
	inspect := func(path string, data []byte) error {
		_, err := remoteAdapter{}.InspectFill(context.Background(), rc, formats.Path{Path: FilePath(testModel, refusedCommit, path)}, formattest.Spool(data))
		return err
	}
	if err := inspect(files[0].path, files[0].data); err != nil {
		t.Errorf("the listing's file: %v", err)
	}
	if err := inspect(files[2].path, files[2].data); err != nil {
		t.Errorf("the listing's LFS file: %v", err)
	}
	tampered := append([]byte(nil), files[0].data...)
	tampered[0] = '['
	for name, data := range map[string][]byte{"other bytes": tampered, "another size": append(tampered, ' ')} {
		var e *errs.Error
		if err := inspect(files[0].path, data); !errors.As(err, &e) || e.Code != errs.CodeUpstreamIntegrityMismatch {
			t.Errorf("%s: %v, want %s", name, err, errs.CodeUpstreamIntegrityMismatch)
		}
	}
	other := formats.RemoteContext{Repo: h.Repo(), Data: &memStore{}}
	_, err = remoteAdapter{}.InspectFill(context.Background(), other, formats.Path{Path: FilePath(testModel, keptCommit, "config.json")}, formattest.Spool(files[0].data))
	var e *errs.Error
	if !errors.As(err, &e) || e.Kind != errs.UpstreamFailed || e.Code == errs.CodeUpstreamIntegrityMismatch {
		t.Errorf("a listing not at hand: %v", err)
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
}

func mustURL(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}
