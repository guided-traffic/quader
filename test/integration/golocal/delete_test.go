//go:build integration

package golocal

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_GO_009_ADeleteTakesTheVersionAndLeavesItsTombstone: a reader's delete is refused; the delete of a version's zip through the items
// API takes its .mod with it, the list drops the version and its row becomes the tombstone; the tombstone refuses other files and takes
// the same files again, also in a zip of other timestamps; a .mod is not deleted without its zip; the delete of the module's folder
// through /files/ takes every version (R-GO-007, R-GO-009). One installation, about twenty requests of zips below 600 bytes. The restore
// from the trash is the kit's: the platform has no trash yet (storage.md R-STOR-022).
func TestR_GO_009_ADeleteTakesTheVersionAndLeavesItsTombstone(t *testing.T) {
	e := newEnv(t)
	e.st.Exec(`UPDATE storage_settings SET trash_enabled = false WHERE id = 1`) // a tombstone is what a permanent removal leaves; the trash keeps the version (storage.md R-STOR-022)
	const lib = "git.example.com/acme/lib"
	one := module(t, lib, "v1.0.0", "one")
	for v, z := range map[string][]byte{"v1.0.0": one, "v1.1.0": module(t, lib, "v1.1.0", "two")} {
		if a := e.put(e.tokA, lib, v, z); a.Status != http.StatusCreated {
			t.Fatalf("the publish of %s: %d %s", v, a.Status, a.Body)
		}
	}
	items := "/api/v1/projects/" + project + "/repositories/" + repo + "/items?path="
	del := func(token, p string) testenv.Answer {
		t.Helper()
		return e.st.Do(e.r, http.MethodDelete, items+url.QueryEscape(p), token, nil)
	}
	list := func(want string) {
		t.Helper()
		if a := e.get(e.tokC, lib+"/@v/list"); a.Status != http.StatusOK || string(a.Body) != want {
			t.Fatalf("the list: %d %q, want %q", a.Status, a.Body, want)
		}
	}
	state := func(v string) string {
		t.Helper()
		return e.st.Text(`SELECT g.state FROM gomod_versions g JOIN repositories r ON r.id = g.repo_id
			WHERE r.key = $1 AND g.module = $2 AND g.version = $3`, repo, lib, v)
	}

	t.Run("a reader's delete is refused", func(t *testing.T) {
		if a := del(e.tokC, lib+"/@v/v1.0.0.zip"); a.Status != http.StatusForbidden {
			t.Fatalf("a reader's delete: %d %s", a.Status, a.Body)
		}
		list("v1.0.0\nv1.1.0\n")
	})

	t.Run("the delete of a zip takes its .mod, the list drops the version", func(t *testing.T) {
		e := e.at(t)
		if a := del(e.tokA, lib+"/@v/v1.0.0.zip"); a.Status != http.StatusNoContent {
			t.Fatalf("the delete: %d %s", a.Status, a.Body)
		}
		list("v1.1.0\n")
		want(t, e.get(e.tokC, lib+"/@v/v1.0.0.zip"), http.StatusNotFound, "")
		want(t, e.get(e.tokC, lib+"/@v/v1.0.0.mod"), http.StatusNotFound, "")
		want(t, e.get(e.tokC, lib+"/@v/v1.0.0.info"), http.StatusNotFound, "")
		if n, s := e.versions(lib), state("v1.0.0"); n != 1 || s != "deleted" {
			t.Fatalf("after the delete %s has %d versions and v1.0.0 the row %q", lib, n, s)
		}
	})

	t.Run("the tombstone refuses other files and takes the same ones", func(t *testing.T) {
		e := e.at(t)
		want(t, e.put(e.tokA, lib, "v1.0.0", module(t, lib, "v1.0.0", "other")), http.StatusConflict, "deleted")
		again := gitArchive(t, lib, "v1.0.0", time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC),
			file{"go.mod", gomod(lib)}, file{"README.md", "# lib\n\nA library.\n"}, file{"lib.go", "// one\npackage lib\n"})
		if a := e.put(e.tokA, lib, "v1.0.0", again); a.Status != http.StatusCreated {
			t.Fatalf("the same files after the delete: %d %s", a.Status, a.Body)
		}
		list("v1.0.0\nv1.1.0\n")
		if a := e.get(e.tokC, lib+"/@v/v1.0.0.mod"); a.Status != http.StatusOK || string(a.Body) != gomod(lib) {
			t.Fatalf("the .mod after the publish again: %d %q", a.Status, a.Body)
		}
		if s := state("v1.0.0"); s != "live" {
			t.Fatalf("the row of v1.0.0 is %q after the publish again", s)
		}
	})

	t.Run("a .mod is not deleted without its zip", func(t *testing.T) {
		e := e.at(t)
		if a := del(e.tokA, lib+"/@v/v1.1.0.mod"); a.Status != http.StatusConflict {
			t.Fatalf("the delete of a .mod alone: %d %s", a.Status, a.Body)
		}
		if a := e.get(e.tokC, lib+"/@v/v1.1.0.mod"); a.Status != http.StatusOK {
			t.Fatalf("the .mod after the refused delete: %d %s", a.Status, a.Body)
		}
	})

	t.Run("the delete of the module's folder takes every version", func(t *testing.T) {
		e := e.at(t)
		if a := e.send(http.MethodDelete, files+lib+"/", e.tokA, nil); a.Status != http.StatusNoContent {
			t.Fatalf("the module's delete: %d %s", a.Status, a.Body)
		}
		want(t, e.get(e.tokC, lib+"/@v/list"), http.StatusNotFound, "")
		if n, a, b := e.versions(lib), state("v1.0.0"), state("v1.1.0"); n != 0 || a != "deleted" || b != "deleted" {
			t.Fatalf("after the module's delete %d versions, the rows %q and %q", n, a, b)
		}
	})
}
