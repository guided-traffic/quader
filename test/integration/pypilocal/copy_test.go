//go:build integration

package pypilocal

import (
	"encoding/json"
	"net/http"
	"testing"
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
