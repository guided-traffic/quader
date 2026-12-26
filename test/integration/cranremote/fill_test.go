//go:build integration

package cranremote

import (
	"bytes"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/formats/cran/crantest"
	"github.com/guided-traffic/quader/test/cranstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// rootFill is the upstream of the remote a reader may not fill: acmehello 1.1.0 and acmetool, with acmehello 1.0.0 archived.
const rootFill = "fill"

// fillRepos writes a remote that only a caller who may deploy fills, and returns the token of a member who may only read it.
func fillRepos(e *tenv) (reader string) {
	e.t.Helper()
	e.stub.SetRoot(rootFill, cranstub.Options{}, cranstub.Root{Current: []crantest.Spec{hello11, tool}, Archived: []crantest.Spec{hello10}})
	e.filledBy("cran-frozen", rootFill, "deploy")
	p := e.st.User("frozen-reader")
	e.st.Member(project, p, "reader")
	return e.st.Token(p, scope.Scope{Inherit: true})
}

// fillCase: a caller who may read a remote and not fill it is listed what the remote stores alone, and fetches every file it is listed;
// a caller who may fill it is listed the upstream's entries as before, and neither gets the other's rendition (formats/cran.md R-CRAN-016,
// R-CRAN-018, R-AUTHZ-008). Under a second beside the area's stack, five files of a few hundred bytes.
func fillCase(t *testing.T, e *tenv, reader string) {
	t.Run("R-CRAN-016 a caller who may not fill the remote is listed what it stores alone", func(t *testing.T) {
		e := e.at(t)
		read := func(p string) testenv.Answer {
			t.Helper()
			return e.st.Do(e.r, http.MethodGet, "/api/cran/"+project+"/cran-frozen/"+p, reader, nil)
		}
		if a := read(src + "/PACKAGES"); a.Status != http.StatusForbidden || !bytes.Contains(a.Body, []byte("populate_not_permitted")) {
			t.Fatalf("an index the remote never stored: %d %s, want 403 populate_not_permitted", a.Status, snippet(a.Body))
		}
		// The administrator's R brings in the index, the archive, acmetool and the archived acmehello 1.0.0.
		for _, p := range []string{"PACKAGES", "Meta/archive.rds", crantest.SourceFile(tool), crantest.SourceFile(hello10)} {
			if a := e.get("cran-frozen", src+"/"+p); a.Status != http.StatusOK {
				t.Fatalf("the administrator's %s: %d %s", p, a.Status, snippet(a.Body))
			}
		}
		all := e.get("cran-frozen", src+"/PACKAGES")
		stored := read(src + "/PACKAGES")
		if stored.Status != http.StatusOK || all.Status != http.StatusOK {
			t.Fatalf("PACKAGES: %d for the reader, %d for the administrator", stored.Status, all.Status)
		}
		const current, held = "Package: acmehello\nVersion: 1.1.0", "Package: acmehello\nVersion: 1.0.0"
		if !bytes.Contains(all.Body, []byte(current)) || bytes.Contains(all.Body, []byte(held)) {
			t.Errorf("the administrator's index is not the upstream's:\n%s", snippet(all.Body))
		}
		if bytes.Contains(stored.Body, []byte(current)) || !bytes.Contains(stored.Body, []byte(held)) || !bytes.Contains(stored.Body, []byte("Package: acmetool")) {
			t.Errorf("the reader's index is not what the remote stores:\n%s", snippet(stored.Body))
		}
		for file, want := range map[string]int{
			crantest.SourceFile(tool): http.StatusOK, crantest.SourceFile(hello10): http.StatusOK, crantest.SourceFile(hello11): http.StatusForbidden,
		} {
			if a := read(src + "/" + file); a.Status != want {
				t.Errorf("the reader's %s: %d, want %d", file, a.Status, want)
			}
		}
		if got := archived(t, e.get("cran-frozen", src+"/Meta/archive.rds").Body); len(got) != 1 {
			t.Errorf("the administrator's archive.rds lists %v, want acmehello 1.0.0", got)
		}
		if a := read(src + "/Meta/archive.rds"); a.Status != http.StatusOK || len(archived(t, a.Body)) != 0 {
			t.Errorf("the reader's archive.rds: %d, want an empty list: the version it stores is the one its index names", a.Status)
		}
	})
}
