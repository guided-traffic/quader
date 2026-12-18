//go:build integration

package composerlocal

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/composer/composertest"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// expanded reads a package's document and expands its minified list as Composer does (a member an entry lacks is the previous entry's,
// "__unset" removes it), each entry's members as JSON text.
func expanded(t *testing.T, a testenv.Answer, name string) []map[string]string {
	t.Helper()
	if a.Status != http.StatusOK {
		t.Fatalf("the document of %s: %d %s", name, a.Status, a.Body)
	}
	var doc struct {
		Packages map[string][]map[string]json.RawMessage `json:"packages"`
	}
	if err := json.Unmarshal(a.Body, &doc); err != nil {
		t.Fatalf("the document of %s: %v %s", name, err, a.Body)
	}
	var out []map[string]string
	cur := map[string]string{}
	for _, en := range doc.Packages[name] {
		next := map[string]string{}
		for k, v := range cur {
			next[k] = v
		}
		for k, v := range en {
			if string(v) == `"__unset"` {
				delete(next, k)
				continue
			}
			next[k] = string(v)
		}
		out, cur = append(out, next), next
	}
	return out
}

// TestR_COMPOSER_011_To_R_COMPOSER_013_AbandonedDeleteRestoreCopyAndMove: a package marked abandoned with its replacement carries it in
// every version of its document and is found by the package list's filter, and cleared carries none; a delete leaves the version out of
// the document, refuses its upload naming the trash can, and the trash's restore brings it back with the same dist; a delete for good
// leaves the tombstone, which refuses other bytes and the same bytes; a copy to a second local serves the same bytes at its own address
// with the same SHA-1; a move leaves the source the tombstone, so a move back is refused (R-COMPOSER-011, R-COMPOSER-012,
// R-COMPOSER-013). One installation, about forty requests, archives of 300 to 400 bytes.
func TestR_COMPOSER_011_To_R_COMPOSER_013_AbandonedDeleteRestoreCopyAndMove(t *testing.T) {
	e := newEnv(t)
	spec := func(v string) composertest.Spec {
		return composertest.Spec{Name: "acme/hello", Data: "<?php // acme/hello " + v + "\n"}
	}
	for _, v := range []string{"1.0.0", "1.1.0", "2.0.0"} {
		status(t, e.put(e.tokA, "acme/hello/"+v+".zip", composertest.Archive(spec(v))), http.StatusCreated, "")
	}
	versions := func(a testenv.Answer) []string {
		t.Helper()
		vs, _ := document(t, a, "acme/hello")
		return vs
	}
	row := func(key, v string) string {
		t.Helper()
		return e.st.Text(`SELECT c.state FROM composer_versions c JOIN repositories r ON r.id = c.repo_id
			WHERE r.key = $1 AND c.name = 'acme/hello' AND c.version_normalized = $2`, key, v)
	}
	items := "/api/v1/projects/" + project + "/repositories/" + repo + "/items?path="
	pkgOp := "/api/v1/projects/" + project + "/repositories/" + repo + "/packages/acme%2Fhello/"

	t.Run("abandoned with its replacement, and cleared", func(t *testing.T) {
		e := e.at(t)
		op := pkgOp + "deprecation"
		replace := map[string]any{"alternatePackage": map[string]any{"name": "acme/new-hello"}}
		status(t, e.st.Do(e.r, http.MethodPut, op, e.tokC, replace), http.StatusForbidden, "")
		if a := e.st.Do(e.r, http.MethodPut, op, e.tokA, map[string]any{"version": "1.0.0"}); a.Status != http.StatusUnprocessableEntity {
			t.Fatalf("a version: %d %s", a.Status, a.Body)
		}
		if a := e.st.Do(e.r, http.MethodPut, op, e.tokA, replace); a.Status != http.StatusOK ||
			!bytes.Contains(a.Body, []byte(`"scope":"package"`)) || !bytes.Contains(a.Body, []byte(`"acme/new-hello"`)) {
			t.Fatalf("the mark: %d %s", a.Status, a.Body)
		}
		entries := expanded(t, e.get(e.tokC, "p2/acme/hello.json"), "acme/hello")
		if len(entries) != 3 {
			t.Fatalf("the document lists %d versions", len(entries))
		}
		for _, en := range entries {
			if en["abandoned"] != `"acme/new-hello"` {
				t.Errorf("%s says abandoned %q", en["version"], en["abandoned"])
			}
		}
		if dev := expanded(t, e.get(e.tokC, "p2/acme/hello~dev.json"), "acme/hello"); len(dev) != 0 {
			t.Errorf("the dev document lists %d versions", len(dev))
		}
		filter := "/api/v1/packages?format=composer&deprecated=true"
		if l := e.st.Do(e.r, http.MethodGet, filter, e.tokC, nil); !bytes.Contains(l.Body, []byte(`"name":"acme/hello"`)) {
			t.Errorf("the filter: %d %s", l.Status, l.Body)
		}
		status(t, e.st.Do(e.r, http.MethodDelete, op, e.tokA, nil), http.StatusNoContent, "")
		for _, en := range expanded(t, e.get(e.tokC, "p2/acme/hello.json"), "acme/hello") {
			if _, ok := en["abandoned"]; ok {
				t.Errorf("after the clear %s says abandoned %s", en["version"], en["abandoned"])
			}
		}
		if l := e.st.Do(e.r, http.MethodGet, filter, e.tokC, nil); bytes.Contains(l.Body, []byte("acme/hello")) {
			t.Errorf("the filter after the clear: %s", l.Body)
		}
	})

	t.Run("a delete leaves the version out, the restore brings it back", func(t *testing.T) {
		e := e.at(t)
		_, before := document(t, e.get(e.tokC, "p2/acme/hello.json"), "acme/hello")
		archive := "acme/hello/1.0.0.zip"
		status(t, e.st.Do(e.r, http.MethodDelete, items+url.QueryEscape(archive), e.tokC, nil), http.StatusForbidden, "")
		status(t, e.st.Do(e.r, http.MethodDelete, items+url.QueryEscape(archive), e.tokA, nil), http.StatusNoContent, "")
		if got := versions(e.get(e.tokC, "p2/acme/hello.json")); !slices.Equal(got, []string{"2.0.0", "1.1.0"}) {
			t.Fatalf("after the delete the document lists %v", got)
		}
		status(t, e.get(e.tokC, archive), http.StatusNotFound, "")
		if s := row(repo, "1.0.0.0"); s != "trashed" {
			t.Fatalf("after the delete the row is %q", s)
		}
		status(t, e.put(e.tokA, archive, composertest.Archive(spec("1.0.0"))), http.StatusConflict, "composer_version_exists")
		op := e.st.Text(`SELECT t.id::text FROM trash_operations t JOIN repositories r ON r.id = t.repo_id WHERE r.key = $1
			ORDER BY t.trashed_at DESC LIMIT 1`, repo)
		if a := e.st.Do(e.r, http.MethodPost, "/api/v1/trash-can/restorations", e.admin, map[string]any{"operationId": op}); a.Status != http.StatusOK ||
			!bytes.Contains(a.Body, []byte(`"restored":1`)) {
			t.Fatalf("the restore: %d %s", a.Status, a.Body)
		}
		got, after := document(t, e.get(e.tokC, "p2/acme/hello.json"), "acme/hello")
		if !slices.Equal(got, []string{"2.0.0", "1.1.0", "1.0.0"}) || !slices.Equal(after, before) {
			t.Fatalf("after the restore the document lists %v %+v, before %+v", got, after, before)
		}
		if a := e.get(e.tokC, archive); a.Status != http.StatusOK || sha1Of(a.Body) != after[2].Shasum {
			t.Fatalf("the restored archive: %d, SHA-1 %s against %s", a.Status, sha1Of(a.Body), after[2].Shasum)
		}
	})

	t.Run("a delete for good leaves the tombstone", func(t *testing.T) {
		e := e.at(t)
		e.st.Exec(`UPDATE storage_settings SET trash_enabled = false WHERE id = 1`)
		defer e.st.Exec(`UPDATE storage_settings SET trash_enabled = true WHERE id = 1`)
		status(t, e.st.Do(e.r, http.MethodDelete, items+url.QueryEscape("acme/hello/1.0.0.zip"), e.tokA, nil), http.StatusNoContent, "")
		if s := row(repo, "1.0.0.0"); s != "deleted" {
			t.Fatalf("after the delete for good the row is %q", s)
		}
		other := e.put(e.tokA, "acme/hello/1.0.0.zip", composertest.Archive(spec("another")))
		status(t, other, http.StatusConflict, "composer_version_exists")
		same := e.put(e.tokA, "acme/hello/v1.0.0.zip", composertest.Archive(spec("1.0.0")))
		status(t, same, http.StatusConflict, "composer_version_exists")
		if !strings.Contains(string(same.Body), "trash can") || strings.Contains(string(other.Body), "trash can") {
			t.Errorf("the tombstone's answers: other bytes %s, the same bytes %s", other.Body, same.Body)
		}
	})

	t.Run("a copy serves the same bytes at its address", func(t *testing.T) {
		e := e.at(t)
		a := e.st.Do(e.r, http.MethodPost, pkgOp+"versions/1.1.0/copy", e.tokA, map[string]any{"target": project + "/" + release})
		if a.Status != http.StatusOK || !bytes.Contains(a.Body, []byte(`"files":1`)) {
			t.Fatalf("the copy: %d %s", a.Status, a.Body)
		}
		target := "/api/composer/" + project + "/" + release + "/"
		got, ds := document(t, e.send(http.MethodGet, target+"p2/acme/hello.json", e.tokC, basic, nil), "acme/hello")
		_, src := document(t, e.get(e.tokC, "p2/acme/hello.json"), "acme/hello")
		if !slices.Equal(got, []string{"1.1.0"}) || ds[0].Shasum != src[1].Shasum || ds[0].Reference != src[1].Reference ||
			!strings.HasSuffix(ds[0].URL, target+"acme/hello/1.1.0.zip") {
			t.Fatalf("the target's document lists %v %+v, the source's %+v", got, ds, src)
		}
		if b := e.send(http.MethodGet, target+"acme/hello/1.1.0.zip", e.tokC, basic, nil); b.Status != http.StatusOK ||
			!bytes.Equal(b.Body, composertest.Archive(spec("1.1.0"))) {
			t.Fatalf("the target's archive: %d, %d bytes", b.Status, len(b.Body))
		}
		if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'package.published' AND repository = $1 AND details->>'copiedFrom' = $2`,
			project+"/"+release, project+"/"+repo); n != 1 {
			t.Errorf("%d package.published events of the copy", n)
		}
	})

	t.Run("a move leaves the source its tombstone, and a move back is refused", func(t *testing.T) {
		e := e.at(t)
		archive := "acme/hello/2.0.0.zip"
		move := func(from, to string) testenv.Answer {
			return e.st.Do(e.r, http.MethodPost, "/api/v1/content/move", e.tokA, map[string]any{
				"source": map[string]string{"repository": project + "/" + from, "path": archive},
				"target": map[string]string{"repository": project + "/" + to, "path": archive},
			})
		}
		if mv := move(repo, release); mv.Status != http.StatusOK || row(repo, "2.0.0.0") != "deleted" || row(release, "2.0.0.0") != "live" {
			t.Fatalf("the move: %d %s, the rows %q and %q", mv.Status, mv.Body, row(repo, "2.0.0.0"), row(release, "2.0.0.0"))
		}
		if back := move(release, repo); !bytes.Contains(back.Body, []byte("composer_version_exists")) || row(release, "2.0.0.0") != "live" {
			t.Fatalf("the move back: %d %s", back.Status, back.Body)
		}
		if got := versions(e.get(e.tokC, "p2/acme/hello.json")); !slices.Equal(got, []string{"1.1.0"}) {
			t.Errorf("the source lists %v after the move", got)
		}
	})
}
