//go:build integration

package pypilocal

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/packages/view"
)

// acceptPip is the Accept pip and uv send [I]: JSON first, HTML at a lower quality.
const acceptPip = "application/vnd.pypi.simple.v1+json, application/vnd.pypi.simple.v1+html; q=0.1, text/html; q=0.01"

// simplePage is a project's page in its JSON form (PEP 691).
type simplePage struct {
	Name  string `json:"name"`
	Files []struct {
		Filename     string            `json:"filename"`
		URL          string            `json:"url"`
		Hashes       map[string]string `json:"hashes"`
		CoreMetadata map[string]string `json:"core-metadata"`
		Yanked       any               `json:"yanked"`
		Provenance   *string           `json:"provenance"`
	} `json:"files"`
	Versions []string `json:"versions"`
}

// page reads a project's page as pip asks for it; status is the answer's.
func (e *env) page(token, project string) (simplePage, pageAnswer) {
	e.t.Helper()
	a := e.st.Do(e.r, http.MethodGet, base+"simple/"+project+"/", token, nil, "Accept", acceptPip)
	var p simplePage
	if a.Status == http.StatusOK {
		if err := json.Unmarshal(a.Body, &p); err != nil {
			e.t.Fatalf("the page of %s: %v %s", project, err, a.Body)
		}
	}
	return p, pageAnswer{a.Status, a.Header.Get("ETag"), a.Header.Get("Content-Type")}
}

// pageAnswer is what a test reads of a page's answer besides its body.
type pageAnswer struct {
	status            int
	etag, contentType string
}

// yanks maps each file of a page to its member yanked.
func (p simplePage) yanks() map[string]any {
	out := map[string]any{}
	for _, f := range p.Files {
		out[f.Filename] = f.Yanked
	}
	return out
}

// TestR_PYPI_006_TheReadsTheDeleteAndTheYank: the reads of a local repository through the stack (R-PYPI-006 to R-PYPI-008), the delete of
// a file and of a project (R-PYPI-012), the yank through the management API (R-PYPI-012, R-API-085) and the copy of a project into
// another local repository (R-PYPI-012). One installation; three files below
// 600 bytes; about thirty requests. The restore from the trash is the kit's change case (storage.md R-STOR-022).
func TestR_PYPI_006_TheReadsTheDeleteAndTheYank(t *testing.T) {
	e := newEnv(t)
	const whl, tgz, whl18 = "six-1.17.0-py3-none-any.whl", "six-1.17.0.tar.gz", "six-1.18.0-py3-none-any.whl"
	for _, f := range []form{
		twine("six", "1.17.0", whl, wheel(t, "six", "1.17.0", "a")),
		twine("six", "1.17.0", tgz, sdist(t, "six", "1.17.0")),
		twine("six", "1.18.0", whl18, wheel(t, "six", "1.18.0", "b")),
	} {
		if a := e.upload(e.tokA, base, f); a.Status != http.StatusOK {
			t.Fatalf("%s: %d %s", f.filename, a.Status, a.Body)
		}
	}

	t.Run("the pages list the files at once, in the form Accept asks", func(t *testing.T) {
		e := e.at(t)
		list := e.st.Do(e.r, http.MethodGet, base+"simple/", e.tokC, nil, "Accept", acceptPip)
		if list.Status != http.StatusOK || string(list.Body) != `{"meta":{"api-version":"1.3"},"projects":[{"name":"six"}]}`+"\n" {
			t.Fatalf("the project list: %d %s", list.Status, list.Body)
		}
		p, a := e.page(e.tokC, "six")
		if a.contentType != "application/vnd.pypi.simple.v1+json" || len(p.Files) != 3 || len(p.Versions) != 2 {
			t.Fatalf("the page: %+v %+v", a, p)
		}
		meta := e.get(e.tokC, "packages/six/"+whl+".metadata")
		sum := sha256.Sum256(meta.Body)
		if p.Files[0].Filename != whl || p.Files[0].URL != "../../packages/six/"+whl || p.Files[0].CoreMetadata["sha256"] != hex.EncodeToString(sum[:]) {
			t.Fatalf("the wheel's entry %+v, its core metadata's SHA-256 %x", p.Files[0], sum)
		}
		if a2 := e.st.Do(e.r, http.MethodGet, base+"simple/six/", e.tokC, nil, "Accept", acceptPip, "If-None-Match", a.etag); a2.Status != http.StatusNotModified {
			t.Fatalf("the page's ETag: %d", a2.Status)
		}
		if h := e.get(e.tokC, "simple/six/"); h.Status != http.StatusOK || h.Header.Get("Content-Type") != "text/html; charset=utf-8" || h.Header.Get("Vary") != "Accept" {
			t.Fatalf("the HTML page: %d %v", h.Status, h.Header)
		}
		if f := e.get(e.tokC, "packages/six/"+tgz); f.Header.Get("Cache-Control") != "private, max-age=31536000, immutable" {
			t.Fatalf("an sdist's Cache-Control is %q", f.Header.Get("Cache-Control"))
		}
	})

	yankPath := "/api/v1/projects/" + project + "/repositories/" + repo + "/packages/six/yank"
	t.Run("a yank marks the version's files on the page and in its details", func(t *testing.T) {
		e := e.at(t)
		if a := e.st.Do(e.r, http.MethodPut, yankPath, e.tokC, map[string]string{"version": "1.17.0", "reason": "broken build"}); a.Status != http.StatusForbidden {
			t.Fatalf("a reader's yank: %d %s", a.Status, a.Body)
		}
		if a := e.st.Do(e.r, http.MethodPut, yankPath, e.tokA, map[string]string{"version": "1.17.0", "reason": "broken build"}); a.Status != http.StatusOK {
			t.Fatalf("the yank: %d %s", a.Status, a.Body)
		}
		p, _ := e.page(e.tokC, "six")
		if y := p.yanks(); y[whl] != "broken build" || y[tgz] != "broken build" || y[whl18] != false {
			t.Fatalf("after the yank the page says %v", y)
		}
		d := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+view.ID("pypi", "six")+"/versions/1.17", e.tokC, nil)
		var details struct {
			Yanked *struct {
				Reason string `json:"reason"`
			} `json:"yanked"`
		}
		if err := json.Unmarshal(d.Body, &details); err != nil || d.Status != http.StatusOK || details.Yanked == nil || details.Yanked.Reason != "broken build" {
			t.Fatalf("the version's details: %d %s", d.Status, d.Body)
		}
		// Both files of 1.17 are held, a wheel alone of 1.18 (R-UI-221).
		if want := `"runs":[{"kind":"source-fallback","names":[]}]`; !strings.Contains(string(d.Body), want) {
			t.Errorf("version 1.17 lacks %s: %s", want, d.Body)
		}
		if d := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+view.ID("pypi", "six")+"/versions/1.18", e.tokC, nil); !strings.Contains(string(d.Body), `"runs":[]`) {
			t.Errorf("version 1.18: %d %s, want that nothing runs", d.Status, d.Body)
		}
		if a := e.st.Do(e.r, http.MethodDelete, yankPath+"?version=1.17", e.tokA, nil); a.Status != http.StatusNoContent {
			t.Fatalf("the unyank: %d %s", a.Status, a.Body)
		}
		if p, _ := e.page(e.tokC, "six"); p.yanks()[whl] != false {
			t.Fatalf("after the unyank the page says %v", p.yanks())
		}
		if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'package.metadata_changed' AND details->>'change' IN ('yank', 'unyank')`); n != 2 {
			t.Fatalf("%d events of a yank, want one per change", n)
		}
	})

	t.Run("R-PYPI-012 a copy into another local repository", func(t *testing.T) {
		e := e.at(t)
		aCopiedProject(t, e, whl, tgz, whl18)
	})

	t.Run("R-STOR-022 a file deleted, uploaded again and purged stays on the page, and comes back from the one deletion that is left", func(t *testing.T) {
		e := e.at(t)
		file := twine("six", "1.18.0", whl18, wheel(t, "six", "1.18.0", "b"))
		remove := func() (operation string) {
			t.Helper()
			if a := e.st.Do(e.r, http.MethodDelete, "/files/"+project+"/"+repo+"/packages/six/"+whl18, e.tokA, nil); a.Status != http.StatusNoContent {
				t.Fatalf("delete: %d %s", a.Status, a.Body)
			}
			return e.st.Text(`SELECT id::text FROM trash_operations ORDER BY trashed_at DESC LIMIT 1`)
		}
		purge := func(operation string) {
			t.Helper()
			if a := e.st.Do(e.r, http.MethodDelete, "/api/v1/trash-can/items?operationId="+operation, e.tokA, nil); a.Status != http.StatusNoContent {
				t.Fatalf("purge: %d %s", a.Status, a.Body)
			}
		}
		again := func() {
			t.Helper()
			if a := e.upload(e.tokA, base, file); a.Status != http.StatusOK {
				t.Fatalf("the same file again: %d %s", a.Status, a.Body)
			}
		}
		first := remove()
		again()
		purge(first)
		if p, _ := e.page(e.tokC, "six"); len(p.Files) != 3 {
			t.Fatalf("after the purge of the first deletion the page lists %+v", p)
		}
		second := remove()
		again()
		purge(remove())
		if a := e.st.Do(e.r, http.MethodPost, "/api/v1/trash-can/restorations", e.tokA, map[string]any{"operationId": second}); a.Status != http.StatusOK {
			t.Fatalf("the restore: %d %s", a.Status, a.Body)
		}
		if p, _ := e.page(e.tokC, "six"); len(p.Files) != 3 || len(p.Versions) != 2 || e.versions("six") != 2 {
			t.Fatalf("after the restore of the second deletion the page lists %+v", p)
		}
	})

	t.Run("a deleted file leaves the page, a deleted project the list", func(t *testing.T) {
		e := e.at(t)
		if a := e.st.Do(e.r, http.MethodDelete, "/files/"+project+"/"+repo+"/packages/six/"+whl18, e.tokA, nil); a.Status != http.StatusNoContent {
			t.Fatalf("delete: %d %s", a.Status, a.Body)
		}
		if p, _ := e.page(e.tokC, "six"); len(p.Files) != 2 || len(p.Versions) != 1 || e.items("packages/six/"+whl18+".metadata") != 0 {
			t.Fatalf("after the delete the page lists %+v", p)
		}
		if a := e.st.Do(e.r, http.MethodDelete, "/files/"+project+"/"+repo+"/packages/six/", e.tokA, nil); a.Status != http.StatusNoContent {
			t.Fatalf("the project's delete: %d %s", a.Status, a.Body)
		}
		if _, a := e.page(e.tokC, "six"); a.status != http.StatusNotFound {
			t.Fatalf("the page of a deleted project: %d", a.status)
		}
		if list := e.st.Do(e.r, http.MethodGet, base+"simple/", e.tokC, nil, "Accept", acceptPip); string(list.Body) != `{"meta":{"api-version":"1.3"},"projects":[]}`+"\n" {
			t.Fatalf("the project list after the delete: %s", list.Body)
		}
	})
}
