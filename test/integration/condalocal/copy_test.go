//go:build integration

package condalocal

import (
	"bytes"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
)

// copyAndMove copies a version of two builds and subdirs into another channel and moves one of a single file (R-CONDA-001, storage.md
// R-STOR-019): the target's indexes and shards list both files as the source's do, its version tells what the source's tells although
// the copy stored both files at one time, each file's package.published names the source, and other bytes at a copied path are refused
// as after an upload; the move leaves the source without the file and the target with it. About fifteen requests of packages below 1 KB.
func copyAndMove(t *testing.T, e *env) {
	releases := "/api/conda/" + project + "/" + release + "/"
	versions := "/api/v1/projects/" + project + "/repositories/" + repo + "/packages/"
	target := map[string]any{"target": project + "/" + release}
	// The file that sorts last is stored first: the summary is the other's.
	last := condatest.Spec{Name: "acme-copied", Version: "1.0", Build: "h9_0", Subdir: "osx-arm64", About: `{"summary":"Built first."}`}
	first := condatest.Spec{Name: "acme-copied", Version: "1.0", Build: "h0_0", Subdir: "linux-64", About: `{"summary":"Built last."}`}
	for _, s := range []condatest.Spec{last, first} {
		status(t, e.put(e.tokA, s.Subdir+"/"+condatest.FileName(s), condatest.Build(s)), http.StatusCreated, "")
	}
	if a := e.st.Do(e.r, http.MethodPost, versions+"acme-copied/versions/1.0/copy", e.tokA, target); a.Status != http.StatusOK {
		t.Fatalf("the copy: %d %s", a.Status, a.Body)
	}
	for _, s := range []condatest.Spec{last, first} {
		file := condatest.FileName(s)
		index := e.send(http.MethodGet, releases+s.Subdir+"/repodata.json", e.tokA, false, nil)
		status(t, index, http.StatusOK, "")
		if c := readClassic(t, index.Body).Conda; len(c) != 1 || c[file].Name != "acme-copied" {
			t.Errorf("the target's %s lists %v", s.Subdir, c)
		}
		got := shards(t, e.send(http.MethodGet, releases+s.Subdir+"/repodata_shards.msgpack.zst", e.tokA, false, nil).Body)["acme-copied"]
		if want := shards(t, e.get(e.tokA, s.Subdir+"/repodata_shards.msgpack.zst").Body)["acme-copied"]; got == "" || got != want {
			t.Errorf("the shard of acme-copied in %s is %q in the target, %q in the source", s.Subdir, got, want)
		}
		if a := e.send(http.MethodGet, releases+s.Subdir+"/"+file, e.tokA, false, nil); a.Status != http.StatusOK || !bytes.Equal(a.Body, condatest.Build(s)) {
			t.Errorf("the target's %s: %d, %d bytes", file, a.Status, len(a.Body))
		}
	}
	if got := e.st.Text(`SELECT COALESCE(pv.attributes ->> 'summary', '') FROM package_versions pv JOIN packages p ON p.id = pv.package_id
		JOIN repositories r ON r.id = p.repo_id WHERE r.key = $1 AND p.name = 'acme-copied'`, release); got != "Built last." {
		t.Errorf("the copied version's summary is %q, want the source's", got)
	}
	if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'package.published' AND repository = $1 AND details->>'copiedFrom' = $2`,
		project+"/"+release, project+"/"+repo); n != 2 {
		t.Errorf("%d package.published events of the copy, want one per file", n)
	}
	other := first
	other.Data = "other bytes\n"
	status(t, e.send(http.MethodPut, releases+"linux-64/"+condatest.FileName(first), e.tokA, false, condatest.Build(other)), http.StatusConflict, "conda_file_exists")

	moved := condatest.Spec{Name: "acme-moved", Version: "1.0", Build: "h0_0", Subdir: "linux-64"}
	p := "linux-64/" + condatest.FileName(moved)
	status(t, e.put(e.tokA, p, condatest.Build(moved)), http.StatusCreated, "")
	a := e.st.Do(e.r, http.MethodPost, "/api/v1/content/move", e.tokA, map[string]any{
		"source": map[string]string{"repository": project + "/" + repo, "path": p},
		"target": map[string]string{"repository": project + "/" + release, "path": p},
	})
	if a.Status != http.StatusOK {
		t.Fatalf("the move: %d %s", a.Status, a.Body)
	}
	if _, ok := readClassic(t, e.get(e.tokA, "linux-64/repodata.json").Body).Conda[condatest.FileName(moved)]; ok {
		t.Error("the source still lists the moved file")
	}
	if _, ok := readClassic(t, e.send(http.MethodGet, releases+"linux-64/repodata.json", e.tokA, false, nil).Body).Conda[condatest.FileName(moved)]; !ok {
		t.Error("the target does not list the moved file")
	}
}
