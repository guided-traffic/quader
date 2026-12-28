//go:build integration

package nuget

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

const (
	trashVersion = "acme.symbols/1.0.0"
	trashSnupkg  = trashVersion + "/acme.symbols.1.0.0.snupkg"
	trashPDB     = trashVersion + "/.symbols/lib/net10.0/Acme.Symbols.pdb"
	// otherSymKey is the key of rebuilt's PDB: symKey with another first byte of the index.
	otherSymKey = "acme.symbols.pdb/b5a2f711d5ce4919a0f1bf1dd94f925cffffffff/acme.symbols.pdb"
)

// rebuiltPDB is the PDB of another build: the parser's test data with another PDB ID, so with another key.
func rebuiltPDB(t testing.TB) []byte {
	t.Helper()
	pdb := pdbIn(t, symbolTestdata(t, "Acme.Symbols.1.0.0.snupkg"))
	id, err := hex.DecodeString("7ef7a2b5ced51949a0f1bf1dd94f925c")
	if err != nil {
		t.Fatal(err)
	}
	other := append([]byte{0x11}, id[1:]...)
	if bytes.Count(pdb, id) != 1 {
		t.Fatal("the PDB of the test data does not hold its ID once")
	}
	return bytes.Replace(pdb, id, other, 1)
}

// rebuilt is the symbol package of another build; the note makes two of them differ.
func rebuilt(t testing.TB, note string) []byte {
	t.Helper()
	return snupkg(t, "Acme.Symbols", "1.0.0", "", map[string]string{
		"lib/net10.0/Acme.Symbols.pdb": string(rebuiltPDB(t)), "note.xml": "<doc>" + note + "</doc>",
	})
}

// strash is one local repository of the test with what a client and a person do to its one version.
type strash struct {
	*wenv
	r    *testenv.Replica
	repo string
}

func (e strash) symbols(pkg []byte) {
	e.t.Helper()
	if a := e.pushSymbols(e.r, e.repo, e.tokDev, pkg); a.Status != 201 {
		e.t.Fatalf("the symbol push: %d %s", a.Status, a.Body)
	}
}

// remove deletes a path through /files/ and returns the deletion's id.
func (e strash) remove(path string) string {
	e.t.Helper()
	if a := e.st.Do(e.r, "DELETE", "/files/it/"+e.repo+"/"+path, e.tokDev, nil); a.Status != 204 {
		e.t.Fatalf("delete %s: %d %s", path, a.Status, a.Body)
	}
	return e.st.Text(`SELECT o.id::text FROM trash_operations o JOIN repositories r ON r.id = o.repo_id
		WHERE r.key = $1 AND o.path = $2 ORDER BY o.trashed_at DESC LIMIT 1`, e.repo, path)
}

// restore asks for a deletion's restore and returns "" when everything came back, else the code of the symbol package.
func (e strash) restore(operation string, overwrite bool) string {
	e.t.Helper()
	a := e.st.Do(e.r, "POST", "/api/v1/trash-can/restorations", e.tokDev, map[string]any{"operationId": operation, "overwrite": overwrite})
	var res struct {
		Restored int
		Skipped  int
		Messages []struct{ Path, Code string }
	}
	if a.Status != 200 || json.Unmarshal(a.Body, &res) != nil {
		e.t.Fatalf("restore: %d %s", a.Status, a.Body)
	}
	if res.Skipped == 0 {
		return ""
	}
	if res.Restored != 0 {
		e.t.Errorf("a restore in part: %s", a.Body)
	}
	for _, m := range res.Messages {
		if m.Path == trashSnupkg {
			return m.Code
		}
	}
	return "no message names the symbol package: " + string(a.Body)
}

// indexed waits until no symbol package of the installation waits for its job.
func (e *wenv) indexed() {
	e.t.Helper()
	testenv.WaitFor(e.t, "the indexing jobs", 60*time.Second, func() bool {
		return e.st.Number(`SELECT count(*) FROM job WHERE kind = 'nuget-symbol-index' AND state <> 'succeeded'`) == 0
	})
}

// shows checks what a client sees: the status of the symbol package, of the first build's key and of the other's, and of the PDB as a file.
func (e strash) shows(when string, snupkg, first, other, pdb int) {
	e.t.Helper()
	get := func(path string) int { return e.st.Do(e.r, "GET", path, e.tokReader, nil).Status }
	feed := "/api/nuget/it/" + e.repo + "/v3/symbols/"
	got := []int{get("/files/it/" + e.repo + "/" + trashSnupkg), get(feed + symKey), get(feed + otherSymKey), get("/files/it/" + e.repo + "/" + trashPDB)}
	if want := []int{snupkg, first, other, pdb}; fmt.Sprint(got) != fmt.Sprint(want) {
		e.t.Errorf("%s: symbol package, first key, other key, PDB file = %v, want %v", when, got, want)
	}
}

// TestR_NUGET_020_ASymbolPackageInTheTrashCanDoesNotBlockTheNextPush: a symbol package deleted alone takes its PDBs and their keys along,
// and the next push is accepted, of the same bytes and of others; of two at once one wins. The older one stays in the trash can with its
// own rows: its restore is refused while the newer one is stored, unless it replaces it, and while the version's package is not there;
// its purge leaves the newer one alone. A job queued for the older one never writes the newer one's keys. One installation, two
// repositories of one version, the parser's 8 KB package.
func TestR_NUGET_020_ASymbolPackageInTheTrashCanDoesNotBlockTheNextPush(t *testing.T) {
	w := newWriteEnv(t)
	web := w.replica("web-a")
	e := strash{w, web, "nuget-local"}
	raced := strash{w, web, "nuget-hard"}
	first := symbolTestdata(t, "Acme.Symbols.1.0.0.snupkg")
	// The version's assembly names the PDBs of both builds.
	version100 := nupkg(t, pkgSpec{id: "Acme.Symbols", version: "1.0.0", entries: map[string]string{
		"lib/net10.0/Acme.Symbols.dll": assemblyOf(t, pdbIn(t, first), rebuiltPDB(t)),
	}})
	for _, r := range []strash{e, raced} {
		r.mustPush(web, r.repo, r.tokDev, version100)
		r.symbols(first)
	}
	// No worker runs yet: the job of the first one waits when the second one is pushed.
	raced.remove(trashSnupkg)
	raced.symbols(rebuilt(t, "raced"))
	w.st.Start(t, testenv.ReplicaOptions{Name: "worker-a", Role: "worker", Env: []string{"QUADER_JOBS_POLL_INTERVAL=200ms"}})
	e.indexed()
	raced.shows("the job of the trashed one after the push", 200, 404, 200, 200)
	if got := w.st.Text(`SELECT string_agg(result->>'state', ' ' ORDER BY id) FROM job WHERE kind = 'nuget-symbol-index'`); got != "indexed_now gone indexed_now" {
		t.Errorf("the jobs recorded %q", got)
	}

	e.shows("pushed", 200, 200, 404, 200)
	older := e.remove(trashSnupkg)
	e.shows("deleted alone", 404, 404, 404, 404)
	e.symbols(first)
	e.indexed()
	e.shows("the same bytes again", 200, 200, 404, 200)
	e.remove(trashSnupkg)

	var wg sync.WaitGroup
	answers := make([]testenv.Answer, 2)
	for i, note := range []string{"one", "two"} {
		pkg := rebuilt(t, note)
		wg.Add(1)
		go func() {
			defer wg.Done()
			answers[i] = w.pushSymbols(web, e.repo, w.tokDev, pkg)
		}()
	}
	wg.Wait()
	if a, b := answers[0], answers[1]; a.Status+b.Status != 201+409 || a.Status == 409 && code(t, a) != "nuget_symbol_package_exists" ||
		b.Status == 409 && code(t, b) != "nuget_symbol_package_exists" {
		t.Fatalf("two pushes at once: %d %s, %d %s", a.Status, a.Body, b.Status, b.Body)
	}
	e.indexed()
	e.shows("other bytes", 200, 404, 200, 200)

	// The place is taken: refused, or exchanged with overwrite, and back.
	if got := e.restore(older, false); got != "exists" {
		t.Errorf("the restore beside a newer one: %q, want exists", got)
	}
	e.shows("the refused restore", 200, 404, 200, 200)
	if got := e.restore(older, true); got != "" {
		t.Fatalf("the restore that replaces: %q", got)
	}
	e.shows("the older one restored in its place", 200, 200, 404, 200)
	newer := w.st.Text(`SELECT id::text FROM trash_operations WHERE cause = 'overwrite'`)
	older = e.remove(trashSnupkg)
	if got := e.restore(newer, false); got != "" {
		t.Fatalf("the restore into the free place: %q", got)
	}
	e.shows("the newer one back", 200, 404, 200, 200)

	// The version goes with the newer one; the older one alone does not bring it back.
	version := e.remove(trashVersion)
	if got := e.restore(older, false); got != "nuget_package_missing" {
		t.Errorf("the restore without the version's package: %q, want nuget_package_missing", got)
	}
	e.shows("the version deleted", 404, 404, 404, 404)
	if n := w.versions(e.repo, "acme.symbols"); n != 0 {
		t.Errorf("%d live versions after the refused restore", n)
	}
	if got := e.restore(version, false); got != "" {
		t.Fatalf("the restore of the version: %q", got)
	}
	e.shows("the version back", 200, 404, 200, 200)

	// Everything older is purged.
	rows := func() string {
		return w.st.Text(`SELECT count(*) || ' ' || (SELECT count(*) FROM nuget_symbol_file f JOIN repositories r ON r.id = f.repository_id WHERE r.key = $1)
			FROM nuget_symbol_package sp JOIN items i ON i.id = sp.item_id JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1`, e.repo)
	}
	if got := rows(); got != "3 3" {
		t.Errorf("symbol packages and files before the purge: %s, want 3 3", got)
	}
	e.counted("before the purge")
	for _, op := range []string{older, w.st.Text(`SELECT o.id::text FROM trash_operations o JOIN repositories r ON r.id = o.repo_id WHERE r.key = $1 AND o.id::text <> $2`, e.repo, older)} {
		if a := w.st.Do(web, "DELETE", "/api/v1/trash-can/items?operationId="+op, w.tokDev, nil); a.Status != 204 {
			t.Fatalf("purge: %d %s", a.Status, a.Body)
		}
	}
	if got := rows(); got != "1 1" {
		t.Errorf("symbol packages and files after the purge: %s, want 1 1", got)
	}
	e.shows("the older ones purged", 200, 404, 200, 200)
	e.counted("after the purge")
}

// counted checks that the usage figures of the repository are the sizes of its files, live and trashed.
func (e strash) counted(when string) {
	e.t.Helper()
	const sums = `SELECT coalesce(sum(size) FILTER (WHERE trashed_at IS NULL), 0) || ' ' || count(*) FILTER (WHERE trashed_at IS NULL) || ' ' ||
		coalesce(sum(size) FILTER (WHERE trashed_at IS NOT NULL), 0) FROM items WHERE kind = 'file' AND repo_id = (SELECT id FROM repositories WHERE key = $1)`
	const figures = `SELECT sum(logical_bytes) || ' ' || sum(files) || ' ' || sum(trashed_bytes) FROM (
		SELECT repo_id, logical_bytes, files, trashed_bytes FROM repository_usage UNION ALL
		SELECT repo_id, logical_bytes, files, trashed_bytes FROM storage_usage_deltas) u WHERE repo_id = (SELECT id FROM repositories WHERE key = $1)`
	if got, want := e.st.Text(figures, e.repo), e.st.Text(sums, e.repo); got != want {
		e.t.Errorf("%s: the usage figures %q, the files %q", when, got, want)
	}
}
