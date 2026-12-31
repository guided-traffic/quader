//go:build integration

package pypilocal

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// promoted is the local repository a copy takes releases into (R-PYPI-012).
const promoted = "pypi-release"

// copyOutcome is what the test reads of a copy's answer (storage.md R-STOR-019).
type copyOutcome struct {
	Files, Unchanged int
	Messages         []struct{ Level, Path, Code string }
}

// aCopiedProject: the copy of a project's folder into another local repository takes each release's files with the core metadata
// beside its wheels, which the folder's own listing would report as in no version, and a yank travels with its release; the target's
// page lists the files with their core metadata's digest and the yank's reason, and serves the core metadata; the same copy again is
// unchanged (R-PYPI-012, R-STOR-019, formats/pypi.md Q-PYPI-58, Q-PYPI-59). Uses the three files the test uploaded; four requests.
func aCopiedProject(t *testing.T, e *env, whl, tgz, whl18 string) {
	yankPath := "/api/v1/projects/" + project + "/repositories/" + repo + "/packages/six/yank"
	if a := e.st.Do(e.r, http.MethodPut, yankPath, e.tokA, map[string]string{"version": "1.17.0", "reason": "broken build"}); a.Status != http.StatusOK {
		t.Fatalf("the yank: %d %s", a.Status, a.Body)
	}
	copyOnce := func() copyOutcome {
		t.Helper()
		a := e.st.Do(e.r, http.MethodPost, "/api/v1/content/copy", e.tokA, map[string]any{
			"source": map[string]string{"repository": project + "/" + repo, "path": "packages/six"},
			"target": map[string]string{"repository": project + "/" + promoted, "path": "packages/six"},
		})
		var out copyOutcome
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &out) != nil {
			t.Fatalf("the copy: %d %s", a.Status, a.Body)
		}
		return out
	}
	if got := copyOnce(); got.Files != 5 || len(got.Messages) != 0 {
		t.Fatalf("the copy: %+v", got)
	}

	page := e.st.Do(e.r, http.MethodGet, "/api/pypi/"+project+"/"+promoted+"/simple/six/", e.tokC, nil, "Accept", acceptPip)
	var p simplePage
	if page.Status != http.StatusOK || json.Unmarshal(page.Body, &p) != nil || len(p.Files) != 3 || len(p.Versions) != 2 {
		t.Fatalf("the target's page: %d %s", page.Status, page.Body)
	}
	if y := p.yanks(); y[whl] != "broken build" || y[tgz] != "broken build" || y[whl18] != false {
		t.Fatalf("the target's page says %v", y)
	}
	src, _ := e.page(e.tokC, "six")
	for i, f := range p.Files {
		if f.CoreMetadata["sha256"] != src.Files[i].CoreMetadata["sha256"] || f.Hashes["sha256"] != src.Files[i].Hashes["sha256"] {
			t.Fatalf("the target's entry %+v, the source's %+v", f, src.Files[i])
		}
	}
	if m := e.st.Do(e.r, http.MethodGet, "/api/pypi/"+project+"/"+promoted+"/packages/six/"+whl+".metadata", e.tokC, nil); m.Status != http.StatusOK {
		t.Fatalf("the target's core metadata: %d %s", m.Status, m.Body)
	}
	if got := copyOnce(); got.Files != 0 || got.Unchanged != 5 || len(got.Messages) != 0 {
		t.Fatalf("the same copy again: %+v", got)
	}
}

// aProvenanceThatArrivesLater: the target holds the attested wheel, uploaded there without its attestations. The copy of the release
// brings the provenance, and the target's page announces it with the bytes the source serves; the same copy again changes nothing. So it
// is where the copy brings a further file of the release as well (R-PYPI-012, formats/pypi.md; storage.md Q-STOR-862). Ten requests, the
// wheel of 564 bytes.
func aProvenanceThatArrivesLater(t *testing.T, e *env, wheel form) {
	const target = "/api/pypi/" + project + "/" + promoted + "/"
	src := e.get(e.tokC, "packages/acme-tools/"+attestedWheel+".provenance")
	copied := func(files, unchanged int) {
		t.Helper()
		a := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/repositories/"+repo+"/packages/acme-tools/versions/1/copy", e.tokA,
			map[string]any{"target": project + "/" + promoted})
		var out copyOutcome
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &out) != nil || out.Files != files || out.Unchanged != unchanged || len(out.Messages) != 0 {
			t.Fatalf("the copy: %d %s, want %d files and %d unchanged", a.Status, a.Body, files, unchanged)
		}
	}
	announced := func(files int) {
		t.Helper()
		page := e.st.Do(e.r, http.MethodGet, target+"simple/acme-tools/", e.tokC, nil, "Accept", acceptPip)
		var p simplePage
		if page.Status != http.StatusOK || json.Unmarshal(page.Body, &p) != nil || len(p.Files) != files {
			t.Fatalf("the target's page: %d %s", page.Status, page.Body)
		}
		for _, f := range p.Files {
			if f.Filename != attestedWheel {
				continue
			}
			if f.Provenance == nil || *f.Provenance != "http://"+testenv.DefaultHost+target+"packages/acme-tools/"+attestedWheel+".provenance" {
				t.Fatalf("the target's page names the provenance %v", f.Provenance)
			}
		}
		if a := e.st.Do(e.r, http.MethodGet, target+"packages/acme-tools/"+attestedWheel+".provenance", e.tokC, nil); a.Status != http.StatusOK ||
			!bytes.Equal(a.Body, src.Body) {
			t.Fatalf("the target's provenance: %d %s", a.Status, a.Body)
		}
	}
	revision := func() int64 {
		return e.st.Number(`SELECT p.rev_seq FROM packages p JOIN repositories r ON r.id = p.repo_id WHERE r.key = $1 AND p.name = 'acme-tools'`, promoted)
	}

	if a := e.upload(e.tokA, target, wheel); a.Status != http.StatusOK {
		t.Fatalf("the upload into the target: %d %s", a.Status, a.Body)
	}
	copied(1, 2)
	announced(1)
	before := revision()
	copied(0, 3)
	if got := revision(); got != before {
		t.Errorf("the same copy again took the revision from %d to %d", before, got)
	}

	// The same wheel anew without its provenance, and an sdist of the release in the source.
	e.st.Exec(`UPDATE storage_settings SET trash_enabled = false WHERE id = 1`)
	defer e.st.Exec(`UPDATE storage_settings SET trash_enabled = true WHERE id = 1`)
	if a := e.st.Do(e.r, http.MethodDelete, "/files/"+project+"/"+promoted+"/packages/acme-tools/"+attestedWheel, e.tokA, nil); a.Status != http.StatusNoContent {
		t.Fatalf("the delete in the target: %d %s", a.Status, a.Body)
	}
	if a := e.upload(e.tokA, target, wheel); a.Status != http.StatusOK {
		t.Fatalf("the upload into the target again: %d %s", a.Status, a.Body)
	}
	if a := e.upload(e.tokA, base, twine("acme-tools", "1.0", "acme_tools-1.0.tar.gz", sdist(t, "acme_tools", "1.0"))); a.Status != http.StatusOK {
		t.Fatalf("the sdist: %d %s", a.Status, a.Body)
	}
	copied(2, 2)
	announced(2)
}
