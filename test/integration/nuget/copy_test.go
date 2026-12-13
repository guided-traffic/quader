//go:build integration

package nuget

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// copyResult is the answer of a copy or a move (R-STOR-019).
type copyResult struct {
	Files, Unchanged int
	Messages         []struct{ Level, Path, Code string }
}

// errorCodes are the codes of a copy's error messages.
func (r copyResult) errorCodes() []string {
	var out []string
	for _, m := range r.Messages {
		if m.Level == "error" {
			out = append(out, m.Code)
		}
	}
	return out
}

// content sends a copy or a move of a path between two repositories of the project it.
func (e *wenv) content(r *testenv.Replica, op, from, to, path string, overwrite bool) copyResult {
	e.t.Helper()
	a := e.st.Do(r, http.MethodPost, "/api/v1/content/"+op, e.tokDev, map[string]any{
		"source":    map[string]string{"repository": "it/" + from, "path": path},
		"target":    map[string]string{"repository": "it/" + to, "path": path},
		"overwrite": overwrite,
	})
	var res copyResult
	if a.Status != 200 || json.Unmarshal(a.Body, &res) != nil {
		e.t.Fatalf("%s %s: %d %s", op, path, a.Status, a.Body)
	}
	return res
}

// TestR_STOR_019_ANuGetVersionIsCopiedAndMovedAsAPushDecides: a version with its indexed symbol package copied into another local
// repository is listed there, and the target's symbol server answers the PDB's key at once with the PDB, a generated item of the
// version, without indexing anything again (Q-NUGET-187); the same copy again finds every file unchanged. Moving Acme.Widgets 1.2.6
// leaves a tombstone in the source, and moving it back, overwrite or not, is refused with nuget_version_deleted while the version stays in
// the target (R-STOR-019's acceptance, R-NUGET-005, R-NUGET-006). One replica and one worker; the 8 KB symbol package a .NET SDK built and
// packages of a few hundred bytes; about 2 s past the stack, most of it the source's indexing job.
func TestR_STOR_019_ANuGetVersionIsCopiedAndMovedAsAPushDecides(t *testing.T) {
	e := newWriteEnv(t)
	e.st.Repository("nuget-release", "local", "nuget", "{}")
	e.st.Policy("release-devs", []string{"read", "deploy", "delete", "overwrite"}, []string{"nuget-release"}, testenv.Person{ID: e.devID})
	a := e.replica("web-a")
	nup, sym := symbolTestdata(t, "Acme.Symbols.1.0.0.nupkg"), symbolTestdata(t, "Acme.Symbols.1.0.0.snupkg")
	e.mustPush(a, "nuget-local", e.tokDev, nup)
	if ans := e.pushSymbols(a, "nuget-local", e.tokDev, sym); ans.Status != 201 {
		t.Fatalf("symbol push: %d %s", ans.Status, ans.Body)
	}
	e.st.Start(t, testenv.ReplicaOptions{Name: "worker-a", Role: "worker"})
	testenv.WaitFor(t, "the indexing job", 60*time.Second, func() bool { return e.indexJobs("succeeded") == 1 })

	copied := e.content(a, "copy", "nuget-local", "nuget-release", "acme.symbols/1.0.0", false)
	if copied.Files != 4 || len(copied.errorCodes()) != 0 {
		t.Fatalf("the copy: %+v", copied)
	}
	if got := e.versions("nuget-release", "acme.symbols"); got != 1 {
		t.Errorf("the target holds %d versions", got)
	}
	ans := e.st.Do(a, http.MethodGet, "/api/nuget/it/nuget-release/v3/symbols/"+symKey, e.tokDev, nil, "SymbolChecksum", symChecksum)
	if ans.Status != 200 || !bytes.Equal(ans.Body, pdbIn(t, sym)) {
		t.Errorf("the target's symbol server: %d, %d bytes", ans.Status, len(ans.Body))
	}
	if got := e.indexJobs(""); got != 1 {
		t.Errorf("%d indexing jobs; the copy of an indexed symbol package needs none", got)
	}
	if got := e.st.Text(`SELECT (generated AND version_id IS NOT NULL)::text FROM items i JOIN repositories r ON r.id = i.repo_id
		WHERE r.key = 'nuget-release' AND i.path = 'acme.symbols/1.0.0/.symbols/lib/net10.0/Acme.Symbols.pdb' AND i.trashed_at IS NULL`); got != "true" {
		t.Errorf("the copied PDB is no generated item of its version: %q", got)
	}
	if again := e.content(a, "copy", "nuget-local", "nuget-release", "acme.symbols/1.0.0", false); again.Unchanged != 4 || len(again.errorCodes()) != 0 {
		t.Errorf("the same copy again: %+v", again)
	}

	e.mustPush(a, "nuget-local", e.tokDev, nupkg(t, pkgSpec{id: "Acme.Widgets", version: "1.2.6"}))
	if moved := e.content(a, "move", "nuget-local", "nuget-release", "acme.widgets/1.2.6", false); moved.Files != 2 || len(moved.errorCodes()) != 0 {
		t.Fatalf("the move: %+v", moved)
	}
	if kind, _ := e.tombstone("nuget-local", "acme.widgets", "1.2.6"); kind != "removed" || e.versions("nuget-local", "acme.widgets") != 0 {
		t.Errorf("the source after the move: tombstone %q, %d versions", kind, e.versions("nuget-local", "acme.widgets"))
	}
	for _, overwrite := range []bool{false, true} {
		back := e.content(a, "move", "nuget-release", "nuget-local", "acme.widgets/1.2.6", overwrite)
		if codes := back.errorCodes(); len(codes) == 0 || codes[0] != "nuget_version_deleted" {
			t.Errorf("the move back (overwrite %v): %+v", overwrite, back)
		}
	}
	if e.versions("nuget-release", "acme.widgets") != 1 || e.versions("nuget-local", "acme.widgets") != 0 {
		t.Errorf("after the refused move back: %d versions in the target, %d in the source",
			e.versions("nuget-release", "acme.widgets"), e.versions("nuget-local", "acme.widgets"))
	}
}
