//go:build integration

package cargolocal

import (
	"bytes"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/cargo/cargotest"
)

// TestR_CARGO_011_R_CARGO_013_ADeleteDropsTheLineAndACopyKeepsIt: a reader's delete is refused; the delete of a .crate through the items
// API drops its line from the index file and trashes its row and version, and the trash's restore lists the line again at its place; a
// delete for good leaves the tombstone, which refuses another .crate and takes the same one back, listed last (the upsert's new seq); a
// yanked version copied by the version route into a second local repository serves the same line, cksum and yank there and is recorded
// with copiedFrom; a copy of a crate the target holds in another spelling is refused; a move leaves the source its tombstone
// (R-CARGO-011, R-CARGO-013, H-4107 closed). One installation, about thirty requests with publish bodies of 600 to 900 bytes.
func TestR_CARGO_011_R_CARGO_013_ADeleteDropsTheLineAndACopyKeepsIt(t *testing.T) {
	e := newEnv(t)
	core := cargotest.Spec{Name: "acme_core", Version: "1.0.0", Description: "The core of acme."}
	core2 := cargotest.Spec{Name: "acme_core", Version: "1.1.0"}
	for _, s := range []cargotest.Spec{core, core2} {
		status(t, e.publish(e.tokA, cargotest.Publish(s)), http.StatusOK, "")
	}
	items := "/api/v1/projects/" + project + "/repositories/" + repo + "/items?path="
	crate := "crates/acme_core/acme_core-1.0.0.crate"
	target := "/api/cargo/" + project + "/" + release + "/"
	// listed reads the versions an index file lists, in its order.
	listed := func(base, p string) string {
		t.Helper()
		a := e.send(http.MethodGet, base+p, e.tokC, bare, nil)
		if a.Status == http.StatusNotFound {
			return ""
		}
		status(t, a, http.StatusOK, "")
		var vs []string
		for _, l := range lines(t, a.Body) {
			vs = append(vs, l.Vers)
		}
		return strings.Join(vs, " ")
	}
	row := func(key, v string) string {
		t.Helper()
		return e.st.Text(`SELECT c.state FROM cargo_versions c JOIN repositories r ON r.id = c.repo_id
			WHERE r.key = $1 AND c.name_canon = 'acme_core' AND c.version_canon = $2`, key, v)
	}
	versions := func(key string) int64 {
		t.Helper()
		return e.st.Number(`SELECT count(*) FROM package_versions pv JOIN packages p ON p.id = pv.package_id
			JOIN repositories r ON r.id = p.repo_id WHERE r.key = $1 AND p.name = 'acme_core' AND pv.trashed_at IS NULL`, key)
	}

	t.Run("a delete drops the line, the restore lists it again", func(t *testing.T) {
		e := e.at(t)
		status(t, e.st.Do(e.r, http.MethodDelete, items+url.QueryEscape(crate), e.tokC, nil), http.StatusForbidden, "")
		if a := e.st.Do(e.r, http.MethodDelete, items+url.QueryEscape(crate), e.tokA, nil); a.Status != http.StatusNoContent {
			t.Fatalf("the delete: %d %s", a.Status, a.Body)
		}
		if got := listed(base, "ac/me/acme_core"); got != "1.1.0" {
			t.Fatalf("the index file after the delete lists %q", got)
		}
		status(t, e.get(e.tokC, crate), http.StatusNotFound, "")
		if s, n := row(repo, "1.0.0"), versions(repo); s != "trashed" || n != 1 {
			t.Fatalf("after the delete the row is %q and %d versions are live", s, n)
		}
		op := e.st.Text(`SELECT t.id::text FROM trash_operations t JOIN repositories r ON r.id = t.repo_id WHERE r.key = $1
			ORDER BY t.trashed_at DESC LIMIT 1`, repo)
		if a := e.st.Do(e.r, http.MethodPost, "/api/v1/trash-can/restorations", e.admin, map[string]any{"operationId": op}); a.Status != http.StatusOK ||
			!strings.Contains(string(a.Body), `"restored":1`) {
			t.Fatalf("the restore: %d %s", a.Status, a.Body)
		}
		if got := listed(base, "ac/me/acme_core"); got != "1.0.0 1.1.0" {
			t.Fatalf("the index file after the restore lists %q", got)
		}
		status(t, e.get(e.tokC, crate), http.StatusOK, "")
		if s, n := row(repo, "1.0.0"), versions(repo); s != "live" || n != 2 {
			t.Fatalf("after the restore the row is %q and %d versions are live", s, n)
		}
	})

	t.Run("a delete for good leaves the tombstone, which takes the same .crate back", func(t *testing.T) {
		e := e.at(t)
		e.st.Exec(`UPDATE storage_settings SET trash_enabled = false WHERE id = 1`)
		defer e.st.Exec(`UPDATE storage_settings SET trash_enabled = true WHERE id = 1`)
		if a := e.st.Do(e.r, http.MethodDelete, items+url.QueryEscape(crate), e.tokA, nil); a.Status != http.StatusNoContent {
			t.Fatalf("the delete: %d %s", a.Status, a.Body)
		}
		if s := row(repo, "1.0.0"); s != "deleted" {
			t.Fatalf("after the delete for good the row is %q", s)
		}
		changed := core
		changed.Data = "//! another file\n"
		status(t, e.publish(e.tokA, cargotest.Publish(changed)), http.StatusConflict, "cargo_version_exists")
		status(t, e.publish(e.tokA, cargotest.Publish(core)), http.StatusOK, "")
		if got := listed(base, "ac/me/acme_core"); got != "1.1.0 1.0.0" {
			t.Fatalf("the index file after the publish again lists %q, want the version last", got)
		}
	})

	t.Run("a copy serves the same line, cksum and yank", func(t *testing.T) {
		e := e.at(t)
		status(t, e.send(http.MethodDelete, base+"api/v1/crates/acme_core/1.1.0/yank", e.tokA, bare, nil), http.StatusOK, "")
		a := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/repositories/"+repo+"/packages/acme_core/versions/1.1.0/copy", e.tokA,
			map[string]any{"target": project + "/" + release})
		if a.Status != http.StatusOK || !bytes.Contains(a.Body, []byte(`"files":1`)) {
			t.Fatalf("the copy: %d %s", a.Status, a.Body)
		}
		src, dst := e.get(e.tokC, "ac/me/acme_core"), e.send(http.MethodGet, target+"ac/me/acme_core", e.tokC, bare, nil)
		status(t, dst, http.StatusOK, "")
		ls := lines(t, src.Body)
		if want := ls[0]; len(lines(t, dst.Body)) != 1 || !want.Yanked || !bytes.Contains(src.Body, dst.Body) {
			t.Fatalf("the target's index file %q is not the source's line of 1.1.0 %q", dst.Body, src.Body)
		}
		got := e.send(http.MethodGet, target+"crates/acme_core/acme_core-1.1.0.crate", e.tokC, bare, nil)
		if got.Status != http.StatusOK || !bytes.Equal(got.Body, cargotest.Crate(core2)) {
			t.Fatalf("the target's .crate: %d, %d bytes", got.Status, len(got.Body))
		}
		if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'package.published' AND repository = $1 AND details->>'copiedFrom' = $2`,
			project+"/"+release, project+"/"+repo); n != 1 {
			t.Errorf("%d package.published events of the copy", n)
		}
	})

	t.Run("a copy of a crate the target holds in another spelling is refused", func(t *testing.T) {
		e := e.at(t)
		status(t, e.publish(e.tokA, cargotest.Publish(cargotest.Spec{Name: "zeta-log", Version: "0.1.0"})), http.StatusOK, "")
		status(t, e.send(http.MethodPut, target+"api/v1/crates/new", e.tokA, bare, cargotest.Publish(cargotest.Spec{Name: "Zeta_Log", Version: "0.2.0"})),
			http.StatusOK, "")
		a := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/repositories/"+repo+"/packages/zeta_log/versions/0.1.0/copy", e.tokA,
			map[string]any{"target": project + "/" + release})
		if !bytes.Contains(a.Body, []byte("cargo_name_taken")) {
			t.Fatalf("the copy of another spelling: %d %s", a.Status, a.Body)
		}
		if got := listed(target, "ze/ta/zeta_log"); got != "0.2.0" {
			t.Fatalf("the target's index file of Zeta_Log lists %q after the refused copy", got)
		}
	})

	t.Run("a move leaves the source its tombstone", func(t *testing.T) {
		e := e.at(t)
		mv := e.st.Do(e.r, http.MethodPost, "/api/v1/content/move", e.tokA, map[string]any{
			"source": map[string]string{"repository": project + "/" + repo, "path": crate},
			"target": map[string]string{"repository": project + "/" + release, "path": crate},
		})
		if mv.Status != http.StatusOK || row(repo, "1.0.0") != "deleted" || row(release, "1.0.0") != "live" {
			t.Fatalf("the move: %d %s, the rows %q and %q", mv.Status, mv.Body, row(repo, "1.0.0"), row(release, "1.0.0"))
		}
		if got, moved := listed(base, "ac/me/acme_core"), listed(target, "ac/me/acme_core"); got != "1.1.0" || moved != "1.1.0 1.0.0" {
			t.Fatalf("after the move the source lists %q and the target %q", got, moved)
		}
	})
}
