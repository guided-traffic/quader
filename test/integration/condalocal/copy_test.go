//go:build integration

package condalocal

import (
	"bytes"
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
	"github.com/guided-traffic/quader/test/integration/testenv"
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

// copyTakesTheRevisionLast copies a folder of two names, held at the target's revision row by a second connection (R-CONDA-010): the copy
// waits there with the package rows of both names, and that of a third name is free. After the other commit it raises the revision once, at a
// time that is not before that commit's. Seven requests of packages below 1 KB.
func copyTakesTheRevisionLast(t *testing.T, e *env) {
	const subdir = "linux-ppc64le"
	releases := "/api/conda/" + project + "/" + release + "/"
	pkg := func(name, version string) (string, []byte) {
		s := condatest.Spec{Name: name, Version: version, Build: "h0_0", Subdir: subdir}
		return subdir + "/" + condatest.FileName(s), condatest.Build(s)
	}
	for _, n := range []string{"acme-row-a", "acme-row-b", "acme-row-c"} {
		p, body := pkg(n, "1.0")
		status(t, e.send(http.MethodPut, releases+p, e.tokA, false, body), http.StatusCreated, "")
	}
	for _, n := range []string{"acme-row-a", "acme-row-b"} {
		p, body := pkg(n, "2.0")
		status(t, e.put(e.tokA, p, body), http.StatusCreated, "")
	}

	ctx := t.Context()
	conn, err := pgx.Connect(ctx, testenv.PgDSN(t, e.st.Database()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	id := e.st.Number(`SELECT id FROM repositories WHERE key = $1`, release)
	other, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	const raise = `UPDATE quader.conda_index_revisions SET revision = revision + 1, changed_at = clock_timestamp() WHERE repo_id = $1 RETURNING revision, changed_at`
	if _, err := other.Exec(ctx, raise, id); err != nil {
		t.Fatal(err)
	}
	answer := make(chan testenv.Answer, 1)
	go func() {
		answer <- e.st.Do(e.r, http.MethodPost, "/api/v1/content/copy", e.tokA, map[string]any{
			"source": map[string]string{"repository": project + "/" + repo, "path": subdir},
			"target": map[string]string{"repository": project + "/" + release, "path": subdir},
		})
	}()
	testenv.WaitFor(t, "the copy at the target's revision row", 20*time.Second, func() bool {
		return e.st.Number(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND $1::int = ANY(pg_blocking_pids(pid))
			AND query LIKE '%CondaRaiseRevision%'`, conn.PgConn().PID()) == 1
	})
	rows, err := other.Query(ctx, `SELECT name FROM quader.packages WHERE repo_id = $1 AND name LIKE 'acme-row-%' ORDER BY name FOR NO KEY UPDATE SKIP LOCKED`, id)
	if err != nil {
		t.Fatal(err)
	}
	free, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || !slices.Equal(free, []string{"acme-row-c"}) {
		t.Errorf("while the copy waits, the package rows of %v are free, want the one it does not copy: %v", free, err)
	}
	var revision int64
	var at time.Time
	if err := other.QueryRow(ctx, raise, id).Scan(&revision, &at); err != nil {
		t.Fatal(err)
	}
	if err := other.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if a := <-answer; a.Status != http.StatusOK {
		t.Fatalf("the copy: %d %s", a.Status, a.Body)
	}
	if n := e.st.Number(`SELECT count(*) FROM conda_index_revisions WHERE repo_id = $1 AND revision = $2 AND changed_at >= $3`, id, revision+1, at); n != 1 {
		t.Errorf("the copy did not raise the revision once after %d, at %s or later", revision, at)
	}
}
