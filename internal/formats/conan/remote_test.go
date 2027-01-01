package conan

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/conantest"
	"github.com/guided-traffic/quader/internal/formats/conan/manifest"
	"github.com/guided-traffic/quader/internal/formats/conan/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/crafted"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// remoteHost is a remote over the fake upstream up, which answers a miss as the engine answers a 404.
func remoteHost(t *testing.T, up *formattest.MemRemote, steps ...func(h *formattest.Host) error) (*formattest.Host, *twin) {
	t.Helper()
	up.NegativeMisses = true
	o := hostOptions()
	o.Class, o.RemoteURL, o.Remote = formats.Remote, kitUpstream, up
	return newHost(t, o, steps...)
}

// documentAt is the document of a path the client asks for.
func documentAt(t *testing.T, p string) document {
	t.Helper()
	d, ok := documentOf(formats.Path{Path: p})
	if !ok {
		t.Fatalf("%s is no document", p)
	}
	return d
}

// inspect runs the check of a fetched file on a remote that holds what the twin holds.
func inspect(h *formattest.Host, st *twin, stored string, data []byte) (*formats.Inspection, error) {
	rc := formats.RemoteContext{Repo: h.Repo(), Data: st}
	return remoteAdapter{f: New()}.InspectFill(context.Background(), rc, formats.Path{Path: stored}, formattest.Spool(data))
}

// fetched stores files of a revision as the engine stores a fill: the check, then the hook of the commit.
func fetched(r conantest.Revision, names ...string) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		st := h.FormatData(ID).(*twin)
		for _, name := range names {
			p, data := r.Stored(name), r.File(name).Data
			ins, err := inspect(h, st, p, data)
			if err != nil {
				return err
			}
			st.contents[p] = data
			if _, err := h.Fill(context.Background(), formats.Path{Path: p}, mediaArchive, data, ins); err != nil {
				return err
			}
		}
		return nil
	}
}

func upstreamCode(err error) string {
	if e, ok := errs.As(err); ok && e.Kind == errs.UpstreamFailed {
		return e.Code
	}
	return ""
}

// TestR_CONAN_017_ConanCentersAnswersAreRenderedAnew: the bodies ConanCenter answered on 2026-12-19, shortened, in the form every class
// answers: UTC with microseconds and Z, the files Conan names, a binary by its conaninfo.txt or by the facts in its place. Bodies below a
// kilobyte.
func TestR_CONAN_017_ConanCentersAnswersAreRenderedAnew(t *testing.T) {
	const (
		rev = "cac0f6daea041b0ccf42934163defb20"
		old = "0da5b1c8a4f1a1f1b2c3d4e5f6071829"
		pkg = "0d7ba0ea0b1b3d1d1d1d1d1d1d1d1d1d1d1d1d1d"
		ref = "v2/conans/zlib/1.3.1/_/_"
		dir = ref + "/revisions/" + rev
	)
	for _, c := range []struct{ name, path, body, want string }{
		{
			"latest", ref + "/latest", `{"revision": "` + rev + `", "time": "2025-12-09T12:51:39.337+0000"}`,
			`{"revision":"` + rev + `","time":"2025-12-09T12:51:39.337000Z"}`,
		},
		{
			"revisions, sorted, one of another form and one without a time left out", ref + "/revisions",
			`{"revisions": [{"revision": "` + old + `", "time": "2025-01-01T00:00:00Z"}, {"revision": "../x", "time": "2025-01-01T00:00:00Z"},
			  {"revision": "` + rev + `", "time": "2025-12-09T13:51:39.337+01:00"}, {"revision": "` + strings.Repeat("a", 32) + `", "time": "soon"}]}`,
			`{"revisions":[{"revision":"` + rev + `","time":"2025-12-09T12:51:39.337000Z"},{"revision":"` + old + `","time":"2025-01-01T00:00:00.000000Z"}]}`,
		},
		{
			"files, one Conan does not name left out", dir + "/files",
			`{"files": {"conan_export.tgz": {}, "conan_sources.tgz": {}, "conanmanifest.txt": {}, "conanfile.py": {}, "../../x": {}, "index.html": {}}}`,
			`{"files":{"conan_export.tgz":{},"conan_sources.tgz":{},"conanfile.py":{},"conanmanifest.txt":{}}}`,
		},
		{
			"a binary by its conaninfo.txt", dir + "/search",
			`{"` + pkg + `": {"settings": {"os": "Linux"}, "options": {"shared": "False"}, "content": "[settings]\nos=Linux\n", "requires": []}, "x/y": {"content": ""}}`,
			`{"` + pkg + `":{"content":"[settings]\nos=Linux\n"}}`,
		},
		{
			"a binary without a content", ref + "/search",
			`{"` + pkg + `": {"settings": {"os": "Linux", "arch": "x86_64", "bad": "a\nb"}, "options": {"shared": false, "level": 2}, "requires": ["bzip2/1.0.8"]}}`,
			`{"` + pkg + `":{"content":"[settings]\narch=x86_64\nos=Linux\n[options]\nlevel=2\nshared=False\n[requires]\nbzip2/1.0.8\n"}}`,
		},
	} {
		d := documentAt(t, c.path)
		a, err := readAnswer(d, []byte(c.body))
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got, err := a.render(d); err != nil || string(got) != c.want {
			t.Errorf("%s: %v\n%s\nwant\n%s", c.name, err, got, c.want)
		}
	}
}

// TestR_CONAN_017_AnAnswerThatIsNoneOfItsPathsIsNotStored: what is not the JSON of its path is 502, and an answer past the bound as well.
// One body of 4 MiB and a byte.
func TestR_CONAN_017_AnAnswerThatIsNoneOfItsPathsIsNotStored(t *testing.T) {
	ref := kitReference(kitKept)
	fill := func(p, body string) error {
		_, err := remoteAdapter{f: New()}.PrepareFill(t.Context(), formats.RemoteContext{}, formats.Path{Path: p}, "", strings.NewReader(body), int64(len(body)))
		return err
	}
	for _, c := range []struct{ name, path, body string }{
		{"a web page", ref + "/latest", "<html></html>"},
		{"latest without a revision", ref + "/latest", "{}"},
		{"latest without a time", ref + "/latest", `{"revision":"` + kitRecipe(kitKept).RRev + `"}`},
		{"latest with a revision of another form", ref + "/latest", `{"revision":"../../x","time":"2026-12-01T10:00:00Z"}`},
		{"no list of revisions", ref + "/revisions", `{"results":[]}`},
		{"no list of files", kitRecipe(kitKept).Dir() + "/files", `{"files":null}`},
		{"a list in place of the binaries", ref + "/search", `[]`},
		{"JSON too deep", ref + "/search", strings.Repeat(`{"a":`, 100_000) + "1" + strings.Repeat("}", 100_000)},
	} {
		err := fill(c.path, c.body)
		if got := upstreamCode(err); got != errs.CodeUpstreamError {
			t.Errorf("%s: %q, want 502 upstream_error", c.name, got)
		}
		if _, refused := errs.RefusalOf(err); c.name == "a web page" && !refused {
			t.Errorf("%s: %v is not read as Quader's refusal (R-CUR-034)", c.name, err)
		}
	}
	if got := upstreamCode(fill(ref+"/revisions", strings.Repeat(" ", int(maxAnswerBytes)+1))); got != errs.CodeUpstreamItemTooLarge {
		t.Errorf("an answer past the bound: %q", got)
	}
}

// TestR_CONAN_017_AHeldRevisionStaysListed: what a remote holds is listed beside the upstream's answers, answers for a reference the
// upstream dropped, and latest is the upstream's as long as it names one. Two recipes and a binary below a kilobyte.
func TestR_CONAN_017_AHeldRevisionStaysListed(t *testing.T) {
	up := kitRemote(kitKept)
	ref := kitReference(kitKept)
	old := conantest.Recipe(kitPackage+"/"+kitKept, "before")
	binary := conantest.Binary(old, "Linux", "one")
	oldAt, newAt := `"time":"2026-11-30T10:00:00.000000Z"`, `"time":"2026-12-01T10:00:00.250000Z"`
	h, st := remoteHost(t, up, storedUpstream(up), func(h *formattest.Host) error {
		// The documents the remote stored while the upstream still named the revisions.
		st := h.FormatData(ID).(*twin)
		st.documents[ref+"/latest"] = conantest.LatestJSON(conantest.Dated{Revision: old.RRev, Time: "2026-11-30T10:00:00Z"})
		st.documents[old.Dir()+"/packages/"+binary.PkgID+"/latest"] = conantest.LatestJSON(conantest.Dated{Revision: binary.PRev, Time: "2026-11-30T10:00:00Z"})
		return nil
	}, fetched(old, "conanmanifest.txt", "conanfile.py"), fetched(binary, "conanmanifest.txt", "conaninfo.txt"))
	now := kitRecipe(kitKept)
	heldLine, upLine := `{"revision":"`+old.RRev+`",`+oldAt+`}`, `{"revision":"`+now.RRev+`",`+newAt+`}`
	info := `{"` + binary.PkgID + `":{"content":"[settings]\narch=x86_64\nos=Linux\n"}}`
	check := func(p, want string) {
		t.Helper()
		if res := read(t, h, p); res.Code != http.StatusOK || res.Body.String() != want {
			t.Errorf("%s: %d\n%s\nwant\n%s", p, res.Code, res.Body, want)
		}
	}
	check(ref+"/latest", upLine)
	check(ref+"/revisions", `{"revisions":[`+upLine+`,`+heldLine+`]}`)
	check(old.Dir()+"/files", `{"files":{"conanfile.py":{},"conanmanifest.txt":{}}}`)
	check(old.Dir()+"/search", info)
	check(binary.Dir()+"/files", `{"files":{"conaninfo.txt":{},"conanmanifest.txt":{}}}`)
	for _, seg := range []string{"/latest", "/revisions", "/search"} {
		delete(up.Docs, ref+seg)
	}
	check(ref+"/latest", heldLine)
	check(ref+"/revisions", `{"revisions":[`+heldLine+`]}`)
	check(ref+"/search", info)
	notHeld(t, h, kitReference("9.9.9")+"/latest")
	notHeld(t, h, now.Dir()+"/packages/"+strings.Repeat("a", 40)+"/latest")

	// The version is the remote's, with conanfile.py as its lead, until its last file goes; the revision keeps its time for the next fetch.
	vs := h.StoredVersions()
	if len(vs) != 1 || vs[0].Package != kitPackage || vs[0].Version != kitKept || vs[0].LeadPath != old.Stored("conanfile.py") {
		t.Fatalf("the versions %+v", vs)
	}
	rq, err := h.NewRequest(t.Context(), http.MethodGet, ref+"/latest", nil)
	if err != nil {
		t.Fatal(err)
	}
	for i, r := range []conantest.Revision{old, binary} {
		var paths []string
		for p := range st.contents {
			if strings.HasPrefix(p, strings.TrimSuffix(r.Stored("x"), "x")) {
				paths = append(paths, p)
			}
		}
		if err := h.Remove(t.Context(), rq, "purge", paths...); err != nil {
			t.Fatal(err)
		}
		if n := len(h.StoredVersions()); n != 1-i {
			t.Errorf("%d versions after the files of revision %d went", n, i)
		}
	}
	if got := st.at(location{ref: old.Ref, rrev: old.RRev}.key(h.Ref().ID)); got == nil || got.row.RevisedAt.Year() != 2026 {
		t.Errorf("the revision's row %+v", got)
	}
}

// TestR_CONAN_018_AFileIsHeldToItsRevision: the files of a revision are stored in any order once its manifest is, and each one that is
// not the revision's is 502. Recipes and binaries below a kilobyte.
func TestR_CONAN_018_AFileIsHeldToItsRevision(t *testing.T) {
	up := kitRemote(kitKept)
	recipe, other := kitRecipe(kitKept), conantest.Recipe(kitPackage+"/"+kitKept, "other")
	binary, rebuilt := conantest.Binary(recipe, "Linux", "one"), conantest.Binary(recipe, "Linux", "two")
	h, st := remoteHost(t, up, storedUpstream(up))
	link := conantest.Tar(conantest.Member{Name: "lib/libkit_core.a", Link: "../../../etc/passwd"})
	for _, c := range []struct {
		name, path string
		data       []byte
		bad        bool
	}{
		{"the manifest", recipe.Stored("conanmanifest.txt"), recipe.File("conanmanifest.txt").Data, false},
		{"conanfile.py", recipe.Stored("conanfile.py"), recipe.File("conanfile.py").Data, false},
		{"the sources", recipe.Stored("conan_sources.tgz"), recipe.File("conan_sources.tgz").Data, false},
		{"conaninfo.txt", binary.Stored("conaninfo.txt"), binary.File("conaninfo.txt").Data, false},
		{"the package", binary.Stored("conan_package.tgz"), binary.File("conan_package.tgz").Data, false},
		{"another revision's manifest", recipe.Stored("conanmanifest.txt"), other.File("conanmanifest.txt").Data, true},
		{"a manifest that does not read", recipe.Stored("conanmanifest.txt"), []byte("<html>"), true},
		{"another conanfile.py", recipe.Stored("conanfile.py"), []byte("import os\n"), true},
		{"another conaninfo.txt", binary.Stored("conaninfo.txt"), []byte("[settings]\nos=Windows\n"), true},
		{"another revision's sources", recipe.Stored("conan_sources.tgz"), other.File("conan_sources.tgz").Data, true},
		{"another revision's package", binary.Stored("conan_package.tgz"), rebuilt.File("conan_package.tgz").Data, true},
		{"a package without its file", binary.Stored("conan_package.tgz"), conantest.Tar(), true},
		{"a link out of the package", binary.Stored("conan_package.tgz"), link, true},
		{"an archive cut off", binary.Stored("conan_package.tgz"), binary.File("conan_package.tgz").Data[:60], true},
		{"a web page for an archive", binary.Stored("conan_package.tgz"), []byte("<html></html>"), true},
	} {
		ins, err := inspect(h, st, c.path, c.data)
		switch {
		case c.bad && upstreamCode(err) != errs.CodeUpstreamIntegrityMismatch:
			t.Errorf("%s: %v, want 502 upstream_integrity_mismatch", c.name, err)
		case !c.bad && (err != nil || ins.Package != kitPackage || ins.Version != kitKept || len(ins.Properties) != 0):
			t.Errorf("%s: %+v %v", c.name, ins, err)
		}
	}
	if _, err := inspect(h, newTwin(), recipe.Stored("conanfile.py"), recipe.File("conanfile.py").Data); err == nil {
		t.Error("a file without its stored manifest was taken")
	}
	// A manifest of more lines than Quader reads is Quader's refusal, not a file of another revision (remote-curation.md R-CUR-034).
	_, err := inspect(h, st, recipe.Stored("conanmanifest.txt"), []byte("1"+strings.Repeat("\n", manifest.MaxLines+1)))
	if b, ok := errs.BoundOf(err); !ok || b.Key != errs.BoundUpstreamDocumentLines || upstreamCode(err) != errs.CodeUpstreamIntegrityMismatch {
		t.Errorf("a manifest of too many lines: %v, the bound %+v (%t)", err, b, ok)
	}
}

// TestR_CONAN_018_AnArchivePastTheBoundsIsMarked: an archive past the bounds of the check is stored with the mark that its members were
// not held to the manifest (Q-CONAN-49). Half a megabyte that inflates to 512 MiB, of which the check reads what its ratio allows.
func TestR_CONAN_018_AnArchivePastTheBoundsIsMarked(t *testing.T) {
	up := kitRemote(kitKept)
	recipe := kitRecipe(kitKept)
	h, st := remoteHost(t, up, storedUpstream(up), fetched(recipe, "conanmanifest.txt", "conanfile.py"))
	p, bomb := recipe.Stored("conan_sources.tgz"), crafted.GzipZeros(512<<20)
	ins, err := inspect(h, st, p, bomb)
	if err != nil || ins.Properties[rows.PropUnchecked] != "true" {
		t.Fatalf("%+v %v", ins, err)
	}
	res, err := h.Fill(t.Context(), formats.Path{Path: p}, mediaArchive, bomb, ins)
	if err != nil || h.ItemProperties(res.Item.ID)[rows.PropUnchecked] != "true" {
		t.Errorf("the stored archive has no mark: %v", err)
	}
}

// lostManifest is a host whose cache holds the manifests without their objects.
type lostManifest struct{ formats.Host }

func (h lostManifest) Remote() formats.RemoteFetcher { return lostManifestRemote{h.Host.Remote()} }

type lostManifestRemote struct{ formats.RemoteFetcher }

func (r lostManifestRemote) Cached(ctx context.Context, rq *formats.Request, p formats.Path) (formats.Item, bool, error) {
	if strings.HasSuffix(p.Path, "/"+manifest.FileName) {
		return formats.Item{}, false, errs.ContentMissing("", nil)
	}
	return r.RemoteFetcher.Cached(ctx, rq, p)
}

// TestR_CONAN_018_TheManifestIsFetchedFirst: the gate of a file has the manifest fetched before it, once the upstream names the revision;
// a revision it does not name is 404 without a request for a file (Q-CONAN-48). A stored manifest whose object is lost is fetched as one that
// is not stored (repositories-and-proxy.md R-REPO-025).
func TestR_CONAN_018_TheManifestIsFetchedFirst(t *testing.T) {
	up := kitRemote(kitKept)
	kit, _ := remoteHost(t, up)
	gate := func(h formats.Host, r conantest.Revision, name string) error {
		rq, err := kit.NewRequest(t.Context(), http.MethodGet, r.Path(name), nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = kit.Format().Remote().BeforeArtifact(t.Context(), h, rq, formats.Path{Path: r.Stored(name)})
		return err
	}
	recipe := kitRecipe(kitKept)
	if err := gate(kit, recipe, "conan_sources.tgz"); err != nil || !slices.Equal(up.Asked(), []string{"own " + recipe.Stored("conanmanifest.txt")}) {
		t.Errorf("the gate of an archive: %v, asked %q", err, up.Asked())
	}
	before := len(up.Asked())
	if err := gate(lostManifest{kit}, recipe, "conan_sources.tgz"); err != nil || !slices.Equal(up.Asked()[before:], []string{"own " + recipe.Stored("conanmanifest.txt")}) {
		t.Errorf("the gate of an archive whose manifest is lost: %v, asked %q", err, up.Asked()[before:])
	}
	if err := gate(kit, recipe, "conanmanifest.txt"); err != nil {
		t.Errorf("the gate of the manifest: %v", err)
	}
	if e, ok := errs.As(gate(kit, conantest.Recipe(kitPackage+"/"+kitKept, "unknown"), "conanmanifest.txt")); !ok || e.Kind != errs.NotFound {
		t.Errorf("a revision the upstream does not name: %v", e)
	}
}

// TestR_CONAN_018_TheStatedSHA256: a file whose answer states another SHA-256 fails at its end; one that states none or a text that is no
// SHA-256 passes.
func TestR_CONAN_018_TheStatedSHA256(t *testing.T) {
	sum := sha256.Sum256([]byte("body"))
	p := formats.Path{Path: kitRecipe(kitKept).Stored("conan_sources.tgz")}
	for stated, ok := range map[string]bool{"": true, hex.EncodeToString(sum[:]): true, "abc": true, strings.Repeat("0", 64): false} {
		resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{headerSHA256: {stated}}, Body: io.NopCloser(strings.NewReader("body"))}
		if err := (remoteAdapter{}).AcceptResponse(p, resp); err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(resp.Body)
		if string(b) != "body" || ok != (err == nil) || !ok && upstreamCode(err) != errs.CodeUpstreamIntegrityMismatch {
			t.Errorf("stated %q: %q %v", stated, b, err)
		}
	}
}

// TestR_CONAN_019_TheSearchOfARemote: the client's pattern goes to the upstream as it came with the package it names, the answer is what
// the pattern matches and the caller may read, with the references the remote holds; an upstream that cannot answer leaves the held ones,
// marked partial, and its failure where there are none.
func TestR_CONAN_019_TheSearchOfARemote(t *testing.T) {
	up := kitRemote(kitKept)
	var asked []formats.Query
	fail := error(nil)
	up.Queries = func(_ context.Context, _ *formats.Request, q formats.Query) (*formats.QueryResult, error) {
		asked = append(asked, q)
		return &formats.QueryResult{Body: []byte(`{"results": ["kit_core/1.10.0@_/_", "kit_core/1.9.0@acme/stable", "other/1.0@_/_", "Not A Ref"]}`)}, fail
	}
	held := kitRecipe(kitKept)
	h, _ := remoteHost(t, up, storedUpstream(up), fetched(held, "conanmanifest.txt", "conanfile.py"))
	if code, body := search(t, h, "?q=kit_core/*&ignorecase=False&x=1"); code != http.StatusOK || body != `{"results":["kit_core/1.2.0","kit_core/1.9.0@acme/stable","kit_core/1.10.0"]}` {
		t.Errorf("%d %s", code, body)
	}
	want := url.Values{"q": {"kit_core/*"}, "ignorecase": {"False"}}
	if len(asked) != 1 || asked[0].Params.Encode() != want.Encode() || asked[0].Package != kitPackage || asked[0].TTL != time.Minute {
		t.Errorf("asked %+v", asked)
	}
	fail = errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream is broken.")
	if res := read(t, h, pathSearch+"?q=kit*"); res.Code != http.StatusOK || res.Body.String() != `{"results":["kit_core/1.2.0"]}` || res.Header().Get("Cache-Status") != cacheStatusPartial {
		t.Errorf("the fallback: %d %s %v", res.Code, res.Body, res.Header())
	}
	if code, _ := search(t, h, "?q=other/*"); code != http.StatusBadGateway {
		t.Errorf("a failed search with nothing held: %d", code)
	}
	fail = errors.Join(formats.ErrOffline)
	if code, body := search(t, h, "?q=other/*"); code != http.StatusOK || body != `{"results":[]}` {
		t.Errorf("a remote offline with nothing held: %d %s", code, body)
	}
}

// TestR_ARCH_019_ARevisionsTimeIsTheOneStoredAtItsCommit: a revision that the fill of its conanfile.py completes, whose latest was replaced
// between the inspection and the commit, takes the time of the new one. In process, two files, milliseconds.
func TestR_ARCH_019_ARevisionsTimeIsTheOneStoredAtItsCommit(t *testing.T) {
	recipe := conantest.Recipe("acme-core/1.0.0", "one")
	h, st := remoteHost(t, &formattest.MemRemote{}, fetched(recipe, "conanmanifest.txt"))
	l, _ := parseStored(recipe.Stored("conanfile.py"))
	latest := func(at string) {
		st.documents[l.document(segLatest)] = conantest.LatestJSON(conantest.Dated{Revision: l.rrev, Time: at})
	}
	latest("2026-12-01T10:00:00Z")
	formattest.FillAcrossAReplacement(t, h, formats.Path{Path: recipe.Stored("conanfile.py")}, mediaText, recipe.File("conanfile.py").Data, nil,
		func() { latest("2026-12-02T10:00:00Z") })
	if got := row(t, st, recipe); !got.Held || !got.RevisedAt.Equal(time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("the revision %+v, want it complete at the new document's time", got)
	}
}

// TestR_CONAN_017_AnAnswerThatListsTooMuchNamesTheBound: every list of an upstream is refused past the entries Quader reads, with the bound,
// its limit and the count. Unit tier, bytes.
func TestR_CONAN_017_AnAnswerThatListsTooMuchNamesTheBound(t *testing.T) {
	defer func(n int) { maxAnswerEntries = n }(maxAnswerEntries)
	maxAnswerEntries = 2
	const (
		ref = "v2/conans/zlib/1.3.1/_/_"
		rev = "/revisions/cac0f6daea041b0ccf42934163defb20"
	)
	read := func(path string) func([]byte) error {
		return func(body []byte) error {
			_, err := readAnswer(documentAt(t, path), body)
			return err
		}
	}
	search := func(body []byte) error {
		_, listed, err := readResults(body, workmem.NewMeter(t.Context(), untrusted.ListingStep))
		if err == nil && listed > maxAnswerEntries {
			err = tooManyReferences(listed)
		}
		return err
	}
	for _, c := range []struct {
		name, within, past string
		read               func([]byte) error
	}{
		{"a search", `{"results": ["a/1", "b/1"]}`, `{"results": ["a/1", "b/1", "c/1"]}`, search},
		{"revisions", `{"revisions": [{}, {}]}`, `{"revisions": [{}, {}, {}]}`, read(ref + "/revisions")},
		{"files", `{"files": {"a": {}, "b": {}}}`, `{"files": {"a": {}, "b": {}, "c": {}}}`, read(ref + rev + "/files")},
		{"binaries", `{"a": {}, "b": {}}`, `{"a": {}, "b": {}, "c": {}}`, read(ref + "/search")},
	} {
		if err := c.read([]byte(c.within)); err != nil {
			t.Errorf("%s of two: %v", c.name, err)
		}
		err := c.read([]byte(c.past))
		b, ok := errs.BoundOf(err)
		if !ok || b.Key != errs.BoundUpstreamListEntries || b.Limit != 2 || b.Value != 3 {
			t.Errorf("%s of three names the bound %+v (%v): %v", c.name, b, ok, err)
		}
		if e := new(errs.Error); !errors.As(err, &e) || e.Kind != errs.UpstreamFailed || e.Code != errs.CodeUpstreamError {
			t.Errorf("%s of three: %v", c.name, err)
		}
	}
}
