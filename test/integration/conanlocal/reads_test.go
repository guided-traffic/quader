//go:build integration

package conanlocal

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/conan/conantest"
)

// reads is what the client reads of two recipe revisions and two package revisions of one binary (R-CONAN-006): every answer rendered from
// PostgreSQL's rows, its ETag and 304, the newest first; the same bytes from the object store (R-CONAN-005); the metadata/ files and their
// replacement (R-CONAN-013); an unfinished upload, in no answer until its manifest arrives (R-CONAN-014); and a revision whose manifest is
// in the trash. A repository of its own, about 110 requests.
func (e *env) reads() {
	e.base = "/api/conan/" + project + "/" + reads + "/"
	one, two := conantest.Recipe("acme-log/1.9.0", "one"), conantest.Recipe("acme-log/1.9.0", "two")
	binary, rebuilt := conantest.Binary(one, "Linux", "one"), conantest.Binary(one, "Linux", "two")
	later, channel := conantest.Recipe("acme-log/1.10.0", "one"), conantest.Recipe("acme-net/2.0.0@acme/stable", "one")
	for _, r := range []conantest.Revision{one, binary, rebuilt, two, later, channel} {
		e.upload(r)
	}
	ref, pkg := "v2/conans/acme-log/1.9.0/_/_", one.Dir()+"/packages/"+binary.PkgID

	e.t.Run("the JSON answers", func(t *testing.T) {
		e := e.at(t)
		for p, want := range map[string][]string{
			ref + "/revisions": {two.RRev, one.RRev}, pkg + "/revisions": {rebuilt.PRev, binary.PRev},
		} {
			var list struct{ Revisions []dated }
			e.json(p, &list)
			var got []string
			for _, d := range list.Revisions {
				got = append(got, d.Revision)
			}
			if !slices.Equal(got, want) || !list.Revisions[0].at(t).After(list.Revisions[1].at(t)) {
				t.Errorf("%s: %+v, want %v", p, list, want)
			}
			var latest dated
			if e.json(strings.TrimSuffix(p, "revisions")+"latest", &latest); latest != list.Revisions[0] {
				t.Errorf("latest %+v, the first revision %+v", latest, list.Revisions[0])
			}
		}
		info := `{"` + binary.PkgID + `":{"content":` + quoted(string(binary.File("conaninfo.txt").Data)) + `}}`
		for p, want := range map[string]string{
			one.Dir() + "/files":                              `{"files":{"conan_sources.tgz":{},"conanfile.py":{},"conanmanifest.txt":{}}}`,
			binary.Dir() + "/files":                           `{"files":{"conan_package.tgz":{},"conaninfo.txt":{},"conanmanifest.txt":{}}}`,
			one.Dir() + "/search":                             info,
			ref + "/search":                                   `{}`, // the newest revision has no binary
			"v2/conans/search":                                `{"results":["acme-log/1.9.0","acme-log/1.10.0","acme-net/2.0.0@acme/stable"]}`,
			"v2/conans/search?q=acme-log/*":                   `{"results":["acme-log/1.9.0","acme-log/1.10.0"]}`,
			"v2/conans/search?q=ACME-NET*":                    `{"results":["acme-net/2.0.0@acme/stable"]}`,
			"v2/conans/search?q=ACME-NET*&ignorecase=False":   `{"results":[]}`,
			"v2/conans/search?q=acme-%25/*":                   `{"results":[]}`,
			"v2/conans/search?q=acme-net/2.0.0%40acme/stable": `{"results":["acme-net/2.0.0@acme/stable"]}`,
		} {
			if got := string(e.json(p, nil)); got != want {
				t.Errorf("%s\n%s\nwant\n%s", p, got, want)
			}
		}
	})

	e.t.Run("the same bytes", func(t *testing.T) {
		e := e.at(t)
		for _, r := range []conantest.Revision{one, two, binary, rebuilt} {
			for _, f := range r.Files {
				a := e.get(e.carol, r.Path(f.Name))
				if a.Status != http.StatusOK || string(a.Body) != string(f.Data) || a.Header.Get("Cache-Control") != "private, max-age=31536000, immutable" {
					t.Fatalf("%s: %d %v, %d bytes", r.Path(f.Name), a.Status, a.Header, len(a.Body))
				}
				if again := e.get(e.carol, r.Path(f.Name), "If-None-Match", a.Header.Get("ETag")); again.Status != http.StatusNotModified || len(again.Body) != 0 {
					t.Fatalf("%s asked again: %d", r.Path(f.Name), again.Status)
				}
			}
		}
	})

	e.t.Run("what is not there", func(t *testing.T) {
		e := e.at(t)
		for _, p := range []string{
			"v2/conans/acme-log/3.0.0/_/_/latest", "v2/conans/acme-net/2.0.0/_/_/revisions", one.Path("conan_export.tgz"),
			two.Dir() + "/packages/" + binary.PkgID + "/latest", conantest.Recipe("acme-log/1.9.0", "three").Dir() + "/files",
		} {
			refused(t, e.get(e.carol, p), http.StatusNotFound, "not_found", "")
		}
		if a := e.get("", ref+"/latest"); a.Status != http.StatusUnauthorized || a.Header.Get("WWW-Authenticate") != `Basic realm="quader"` {
			t.Fatalf("a read without credentials: %d %v", a.Status, a.Header)
		}
	})

	e.t.Run("metadata files", func(t *testing.T) {
		e := e.at(t)
		log := func(s string) conantest.File { return conantest.File{Name: "metadata/logs/build.log", Data: []byte(s)} }
		put := func(token, s string, status int) {
			t.Helper()
			if a := e.put(token, one, log(s)); a.Status != status {
				t.Fatalf("%q: %d %s, want %d", s, a.Status, a.Body, status)
			}
		}
		served := func(want string) {
			t.Helper()
			a := e.get(e.carol, one.Path(log("").Name))
			if a.Status != http.StatusOK || string(a.Body) != want || strings.Contains(a.Header.Get("Cache-Control"), "immutable") {
				t.Fatalf("%d %v %q, want %q", a.Status, a.Header, a.Body, want)
			}
		}
		put(e.dave, "built\n", http.StatusCreated)
		served("built\n")
		put(e.dave, "built again\n", http.StatusForbidden) // deploy alone replaces nothing
		served("built\n")
		put(e.alice, "built again\n", http.StatusCreated)
		served("built again\n")
		want := `{"files":{"conan_sources.tgz":{},"conanfile.py":{},"conanmanifest.txt":{},"metadata/logs/build.log":{}}}`
		if got := string(e.json(one.Dir()+"/files", nil)); got != want {
			t.Fatalf("the files\n%s\nwant\n%s", got, want)
		}
		var latest dated
		if e.json(ref+"/latest", &latest); latest.Revision != two.RRev {
			t.Fatalf("a metadata file made %s the latest", latest.Revision)
		}
	})

	e.t.Run("an unfinished upload", func(t *testing.T) {
		e := e.at(t)
		r := conantest.Recipe("acme-log/2.0.0", "one")
		absent := []string{"v2/conans/acme-log/2.0.0/_/_/latest", "v2/conans/acme-log/2.0.0/_/_/revisions", r.Dir() + "/files", r.Path("conanfile.py")}
		for _, f := range r.Files[:len(r.Files)-1] {
			if a := e.put(e.dave, r, f); a.Status != http.StatusCreated {
				t.Fatalf("%s: %d %s", f.Name, a.Status, a.Body)
			}
		}
		for _, p := range absent {
			refused(t, e.get(e.alice, p), http.StatusNotFound, "not_found", "")
		}
		if got := string(e.json("v2/conans/search?q=acme-log/2*", nil)); got != `{"results":[]}` {
			t.Fatalf("the search names it: %s", got)
		}
		if a := e.put(e.dave, r, r.Files[len(r.Files)-1]); a.Status != http.StatusCreated {
			t.Fatalf("the manifest: %d %s", a.Status, a.Body)
		}
		for _, p := range absent {
			if a := e.get(e.carol, p); a.Status != http.StatusOK {
				t.Fatalf("%s once complete: %d %s", p, a.Status, a.Body)
			}
		}
	})

	e.t.Run("a revision in the trash", func(t *testing.T) {
		e := e.at(t)
		// One file of the revision by its path takes the revision (Q-CONAN-54).
		if a := e.send(http.MethodDelete, "/files/"+project+"/"+reads+"/"+two.Stored("conanfile.py"), e.alice, nil); a.Status/100 != 2 {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
		var latest dated
		if e.json(ref+"/latest", &latest); latest.Revision != one.RRev {
			t.Fatalf("latest %s, want %s", latest.Revision, one.RRev)
		}
		refused(t, e.get(e.carol, two.Dir()+"/files"), http.StatusNotFound, "not_found", "")
		if got := string(e.json("v2/conans/search?q=acme-log/1.9.0", nil)); got != `{"results":["acme-log/1.9.0"]}` {
			t.Fatalf("the search: %s", got)
		}
	})
}

// dated is a revision as latest and revisions write it.
type dated struct{ Revision, Time string }

// at is the revision's time, in the layout every client parses.
func (d dated) at(t *testing.T) time.Time {
	t.Helper()
	at, err := time.Parse("2006-01-02T15:04:05.000000Z", d.Time)
	if err != nil {
		t.Fatal(err)
	}
	return at
}

// json is a JSON answer as carol reads it, also decoded into v unless it is nil: 200 with the type without a parameter, and 304 to its
// ETag.
func (e *env) json(p string, v any) []byte {
	e.t.Helper()
	a := e.get(e.carol, p)
	if a.Status != http.StatusOK || a.Header.Get("Content-Type") != "application/json" || a.Header.Get("Cache-Control") != "private, no-cache" {
		e.t.Fatalf("%s: %d %v %s", p, a.Status, a.Header, a.Body)
	}
	if again := e.get(e.carol, p, "If-None-Match", a.Header.Get("ETag")); again.Status != http.StatusNotModified || len(again.Body) != 0 {
		e.t.Fatalf("%s asked again: %d %s", p, again.Status, again.Body)
	}
	if v != nil {
		if err := json.Unmarshal(a.Body, v); err != nil {
			e.t.Fatalf("%s: %v in %s", p, err, a.Body)
		}
	}
	return a.Body
}

// quoted is s as a JSON string.
func quoted(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
