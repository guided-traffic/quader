package conan

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/conantest"
	"github.com/guided-traffic/quader/internal/formats/conan/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// read sends a GET with the headers of hdr in pairs.
func read(t *testing.T, h *formattest.Host, p string, hdr ...string) *formattest.Response {
	t.Helper()
	res, err := send(h, http.MethodGet, p, nil, func(r *http.Request) {
		for i := 0; i+1 < len(hdr); i += 2 {
			r.Header.Set(hdr[i], hdr[i+1])
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// notHeld checks the 404 of something the repository does not hold.
func notHeld(t *testing.T, h *formattest.Host, p string) {
	t.Helper()
	if res := read(t, h, p); res.Code != http.StatusNotFound || !strings.HasPrefix(res.Body.String(), "not_found: ") {
		t.Errorf("%s: %d %s", p, res.Code, res.Body)
	}
}

// search is the answer to a recipe search.
func search(t *testing.T, h *formattest.Host, query string) (int, string) {
	t.Helper()
	res := read(t, h, pathSearch+query)
	return res.Code, res.Body.String()
}

// TestR_CONAN_006_TheJSONAnswers holds every body byte for byte, rendered from rows with fixed times: the type without a parameter, the
// ETag and its 304. Two recipe revisions, one with two revisions of one binary, under 2 KB.
func TestR_CONAN_006_TheJSONAnswers(t *testing.T) {
	one, two := conantest.Recipe("acme-core/1.0.0@acme", "one"), conantest.Recipe("acme-core/1.0.0@acme", "two")
	binary, rebuilt := conantest.Binary(one, "Linux", "one"), conantest.Binary(one, "Linux", "two")
	h, st := newHost(t, hostOptions(), uploaded(one, binary, rebuilt, two))
	for i, at := range []time.Time{
		time.Date(2026, 12, 19, 11, 37, 35, 661196789, time.UTC), time.Date(2026, 12, 19, 11, 38, 0, 0, time.UTC),
		time.Date(2026, 12, 19, 13, 39, 0, 1000, time.FixedZone("CET", 3600)), time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC),
	} {
		st.revisions[i].row.RevisedAt = at
	}
	dated := func(rev, at string) string { return `{"revision":"` + rev + `","time":"` + at + `"}` }
	ref := "v2/conans/acme-core/1.0.0/acme/_"
	pkg := one.Dir() + "/packages/" + binary.PkgID
	info := `{"` + binary.PkgID + `":{"content":"[settings]\narch=x86_64\nos=Linux\n"}}`
	for _, c := range []struct{ path, want string }{
		{ref + "/latest", dated(two.RRev, "2026-12-20T00:00:00.000000Z")},
		{ref + "/revisions", `{"revisions":[` + dated(two.RRev, "2026-12-20T00:00:00.000000Z") + "," + dated(one.RRev, "2026-12-19T11:37:35.661196Z") + `]}`},
		{ref + "/search", `{}`},
		{one.Dir() + "/files", `{"files":{"conan_sources.tgz":{},"conanfile.py":{},"conanmanifest.txt":{}}}`},
		{one.Dir() + "/search", info},
		{one.Dir() + "/search?list_only=True", info},
		{pkg + "/latest", dated(rebuilt.PRev, "2026-12-19T12:39:00.000001Z")},
		{pkg + "/revisions", `{"revisions":[` + dated(rebuilt.PRev, "2026-12-19T12:39:00.000001Z") + "," + dated(binary.PRev, "2026-12-19T11:38:00.000000Z") + `]}`},
		{binary.Dir() + "/files", `{"files":{"conan_package.tgz":{},"conaninfo.txt":{},"conanmanifest.txt":{}}}`},
		{pathSearch + "?q=acme-core/*", `{"results":["acme-core/1.0.0@acme"]}`},
		{pathSearch + "?q=other", `{"results":[]}`},
	} {
		res := read(t, h, c.path)
		hd := res.Header()
		if res.Code != http.StatusOK || res.Body.String() != c.want || hd.Get("Content-Type") != "application/json" ||
			hd.Get("Cache-Control") != "private, no-cache" || hd.Get("ETag") == "" {
			t.Errorf("%s: %d %v\n%s\nwant\n%s", c.path, res.Code, hd, res.Body, c.want)
		}
		if res := read(t, h, c.path, "If-None-Match", "W/"+hd.Get("ETag")); res.Code != http.StatusNotModified || res.Body.Len() != 0 {
			t.Errorf("%s asked again: %d %s", c.path, res.Code, res.Body)
		}
	}
	// A package ID's conaninfo.txt keeps its version ranges as they stand.
	if b, err := renderBinaries([]rows.Binary{{PackageID: "a", Conaninfo: []byte("[requires]\nzlib/[>=1.3 <2]\n")}}); err != nil || string(b) != `{"a":{"content":"[requires]\nzlib/[>=1.3 <2]\n"}}` {
		t.Errorf("%s %v", b, err)
	}
}

// TestR_CONAN_006_WhatIsNotHeldIs404: an absent reference, revision and binary, an unfinished revision (R-CONAN-014) and a binary whose
// recipe revision is gone answer 404 on every document, and the search leaves out a reference with no complete revision. Four revisions
// under 1 KB.
func TestR_CONAN_006_WhatIsNotHeldIs404(t *testing.T) {
	held, pending := conantest.Recipe("acme-core/1.0.0", "one"), conantest.Recipe("acme-core/2.0.0", "one")
	binary, building := conantest.Binary(held, "Linux", "one"), conantest.Binary(held, "Windows", "one")
	h, st := newHost(t, hostOptions(), uploaded(held, binary), started(pending), started(building))
	binaryOf := func(r conantest.Revision) string { return held.Dir() + "/packages/" + r.PkgID }
	for _, p := range []string{
		"v2/conans/acme-none/1.0.0/_/_/latest", "v2/conans/acme-core/1.0.0/acme/_/revisions", "v2/conans/acme-none/1.0.0/_/_/search",
		"v2/conans/acme-core/2.0.0/_/_/latest", "v2/conans/acme-core/2.0.0/_/_/revisions", "v2/conans/acme-core/2.0.0/_/_/search",
		pending.Dir() + "/files", pending.Dir() + "/search", pending.Path("conanfile.py"),
		binaryOf(building) + "/latest", binaryOf(building) + "/revisions", building.Dir() + "/files", building.Path("conaninfo.txt"),
		held.Path("conan_export.tgz"), held.Path("notes.txt"), held.Path("metadata/build.log"),
	} {
		notHeld(t, h, p)
	}
	if code, body := search(t, h, ""); code != http.StatusOK || body != `{"results":["acme-core/1.0.0"]}` {
		t.Errorf("the search: %d %s", code, body)
	}
	if res := read(t, h, held.Dir()+"/search"); strings.Contains(res.Body.String(), building.PkgID) {
		t.Errorf("an unfinished binary is listed: %s", res.Body)
	}
	st.gone(st.itemAt(1, held.Stored("conanmanifest.txt")), true)
	for _, p := range []string{binaryOf(binary) + "/latest", binaryOf(binary) + "/revisions", held.Dir() + "/search", held.Dir() + "/files"} {
		notHeld(t, h, p)
	}
}

// TestR_CONAN_006_TheRecipeSearch: the pattern of R-CONAN-003 from the query, the order by name and Conan's versions (Q-CONAN-47), only
// what the caller may read (R-AUTHZ-009), and the bound: 10,000 references are answered, the 10,001st match is refused, counted over what
// the caller may read (Q-CONAN-18). Rows alone, no files.
func TestR_CONAN_006_TheRecipeSearch(t *testing.T) {
	o := hostOptions()
	refused := ""
	o.Allow = func(x formats.Target) error {
		if refused != "" && x.Package == refused {
			return errs.E(errs.NotFound, errs.CodeNotFound, "hidden")
		}
		return nil
	}
	h, st := newHost(t, o)
	add := func(name, version string) {
		st.revisions = append(st.revisions, &twinRevision{
			key:   rows.Key{RepoID: 1, Name: name, Version: version, RRev: exRRev},
			row:   rows.Revision{ID: int64(len(st.revisions) + 1), Complete: true, RevisedAt: time.Now()},
			files: []rows.File{{ItemID: int64(-1 - len(st.revisions)), Path: "conanmanifest.txt"}},
		})
	}
	for _, v := range []string{"1.10.0", "1.9.0", "1.9.0@acme/stable", "1.9.0-rc.1"} {
		add("zlib", v)
	}
	add("zlib-ng", "2.0.0")
	zlib := `"zlib/1.9.0-rc.1","zlib/1.9.0","zlib/1.9.0@acme/stable","zlib/1.10.0"`
	for query, want := range map[string]string{
		"":                           zlib + `,"zlib-ng/2.0.0"`,
		"?q=zlib/*":                  zlib,
		"?q=ZLIB":                    zlib,
		"?q=ZLIB&ignorecase=False":   "",
		"?q=*@acme/*":                `"zlib/1.9.0@acme/stable"`,
		"?q=" + url.QueryEscape("*"): zlib + `,"zlib-ng/2.0.0"`,
		"?q=%00":                     "",
	} {
		if code, body := search(t, h, query); code != http.StatusOK || body != `{"results":[`+want+`]}` {
			t.Errorf("%s: %d %s", query, code, body)
		}
	}
	refused = "zlib"
	if code, body := search(t, h, "?q=zlib*"); code != http.StatusOK || body != `{"results":["zlib-ng/2.0.0"]}` {
		t.Errorf("a caller who may not read zlib: %d %s", code, body)
	}
	notHeld(t, h, "v2/conans/zlib/1.9.0/_/_/latest")

	for i := range maxReferences {
		add("many", fmt.Sprintf("1.%d", i))
	}
	if code, body := search(t, h, "?q=many/*"); code != http.StatusOK || strings.Count(body, "many/1.") != maxReferences {
		t.Errorf("%d references: %d, %d bytes", maxReferences, code, len(body))
	}
	if code, body := search(t, h, "?q=zlib/*"); code != http.StatusOK || body != `{"results":[]}` {
		t.Errorf("references the caller may not read: %d %s", code, body)
	}
	add("many", "2.0")
	want := "conan_search_too_large: The pattern matches more than 10000 references; name more of the reference."
	if code, body := search(t, h, "?q=many/*"); code != http.StatusBadRequest || body != want {
		t.Errorf("the 10,001st match: %d %.200s", code, body)
	}
}

// TestR_CONAN_006_ABinarySearchIsBounded: the binaries of a revision whose conaninfo.txt texts pass the bound together are refused
// (Q-CONAN-46). One zero text of half the bound and a byte, for two binaries.
func TestR_CONAN_006_ABinarySearchIsBounded(t *testing.T) {
	recipe := conantest.Recipe("acme-core/1.0.0", "one")
	h, st := newHost(t, hostOptions(), uploaded(recipe, conantest.Binary(recipe, "Linux", "one"), conantest.Binary(recipe, "Windows", "one")))
	text := make([]byte, maxBinaryBytes/2+1)
	st.revisions[1].conaninfo, st.revisions[2].conaninfo = text, text
	res := read(t, h, recipe.Dir()+"/search")
	if want := "conan_search_too_large: The binaries of the recipe revision " + recipe.RRev; res.Code != http.StatusBadRequest || !strings.HasPrefix(res.Body.String(), want) {
		t.Fatalf("%d %.200s", res.Code, res.Body)
	}
}

// TestR_CONAN_005_AFileOfARevisionIsKept: a file of a revision is served with its bytes and kept by the client, since its path names the
// revision; a file below metadata/ may be replaced and is asked for again. Files under 1 KB.
func TestR_CONAN_005_AFileOfARevisionIsKept(t *testing.T) {
	recipe := conantest.Recipe("acme-core/1.0.0", "one")
	log := conantest.File{Name: "metadata/build.log", Data: []byte("ok\n")}
	h, _ := newHost(t, hostOptions(), uploaded(recipe, conantest.Revision{Ref: recipe.Ref, RRev: recipe.RRev, Files: []conantest.File{log}}))
	for _, c := range []struct {
		file conantest.File
		kept bool
	}{{recipe.File("conanfile.py"), true}, {recipe.File("conan_sources.tgz"), true}, {log, false}} {
		res := read(t, h, recipe.Path(c.file.Name))
		if res.Code != http.StatusOK || res.Body.String() != string(c.file.Data) {
			t.Errorf("%s: %d %q", c.file.Name, res.Code, res.Body)
		}
		if got := res.Header().Get("Cache-Control"); strings.Contains(got, "immutable") != c.kept {
			t.Errorf("%s: Cache-Control %q", c.file.Name, got)
		}
	}
}

// TestR_CONAN_006_AnEndpointWithRulesHidesEveryReference: until the format has an exposure adapter (package CONAN-9), an endpoint whose
// rules decide what it shows shows nothing of a Conan repository (R-EP-018).
func TestR_CONAN_006_AnEndpointWithRulesHidesEveryReference(t *testing.T) {
	recipe := conantest.Recipe("acme-core/1.0.0", "one")
	o := hostOptions()
	newHost(t, o, uploaded(recipe))
	o.Endpoint.Rules = true
	hidden := formattest.NewHost(noting{New()}, o) // another host over the same rows
	if code, body := search(t, hidden, ""); code != http.StatusOK || body != `{"results":[]}` {
		t.Errorf("the search: %d %s", code, body)
	}
	notHeld(t, hidden, "v2/conans/acme-core/1.0.0/_/_/latest")
}
