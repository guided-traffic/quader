//go:build integration

package golocal

import (
	"bytes"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_GO_009_ACopiedVersionKeepsItsHashesAndTheTargetRelaysNoChecksumDatabase: a module version copied by the version route into a
// second local repository is listed there and serves the source's .mod and .zip byte for byte, its row holds the source's two h1: hashes
// and README, package.published records copiedFrom, and the target answers the checksum database's paths 404 as every local repository
// does; a move of another version through /content/move takes its .zip and .mod and leaves the source the tombstone, which refuses
// other files (R-GO-007, R-GO-009, R-GO-014, Q-GO-40, Q-GO-41). What the kit cannot show: the store's SQL of the copied row and the
// sumdb answer. One replica; module zips below 600 bytes; about 1 s past the stack.
func TestR_GO_009_ACopiedVersionKeepsItsHashesAndTheTargetRelaysNoChecksumDatabase(t *testing.T) {
	const release, lib = "go-release", "git.example.com/acme/lib"
	st := testenv.NewStack(t, testenv.StackOptions{Name: "golocal", Env: []string{"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off"}})
	alice := st.User("alice")
	st.Repository(repo, "local", "go", "")
	st.Repository(release, "local", "go", "")
	st.Policy("go-writers", []string{"read", "deploy", "delete"}, []string{repo, release}, alice)
	e := &env{t: t, st: st, tokA: st.Token(alice, scope.Default())}
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "web-1", Role: "all"})
	for v, seed := range map[string]string{"v1.0.0": "one", "v1.1.0": "two"} {
		if a := e.put(e.tokA, lib, v, module(t, lib, v, seed)); a.Status != http.StatusCreated {
			t.Fatalf("the publish of %s: %d %s", v, a.Status, a.Body)
		}
	}

	escaped := strings.ReplaceAll(lib, "/", "%2F")
	a := st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/repositories/"+repo+"/packages/"+escaped+"/versions/v1.0.0/copy", e.tokA,
		map[string]any{"target": project + "/" + release})
	if a.Status != http.StatusOK || !bytes.Contains(a.Body, []byte(`"files":2`)) {
		t.Fatalf("the copy: %d %s", a.Status, a.Body)
	}
	target := "/api/go/" + project + "/" + release + "/"
	if l := st.Do(e.r, http.MethodGet, target+lib+"/@v/list", e.tokA, nil); l.Status != http.StatusOK || string(l.Body) != "v1.0.0\n" {
		t.Fatalf("the target's list: %d %q", l.Status, l.Body)
	}
	for _, f := range []string{"/@v/v1.0.0.mod", "/@v/v1.0.0.zip"} {
		from, to := e.get(e.tokA, lib+f), st.Do(e.r, http.MethodGet, target+lib+f, e.tokA, nil)
		if from.Status != http.StatusOK || to.Status != http.StatusOK || !bytes.Equal(from.Body, to.Body) {
			t.Fatalf("%s: the source's %d, the target's %d, the same bytes %v", f, from.Status, to.Status, bytes.Equal(from.Body, to.Body))
		}
	}
	row := func(r string) string {
		return st.Text(`SELECT coalesce((SELECT g.zip_hash || ' ' || g.mod_hash || ' ' || g.readme_name FROM gomod_versions g
			JOIN repositories r ON r.id = g.repo_id WHERE r.key = $1 AND g.module = $2 AND g.version = 'v1.0.0' AND g.state = 'live'), '')`, r, lib)
	}
	if from, to := row(repo), row(release); to == "" || to != from {
		t.Fatalf("the target's row %q, the source's %q", to, from)
	}
	if n := st.Number(`SELECT count(*) FROM audit_event WHERE action = 'package.published' AND repository = $1 AND details->>'copiedFrom' = $2`,
		project+"/"+release, project+"/"+repo); n != 1 {
		t.Errorf("%d package.published events of the copy", n)
	}
	// A local relays no database, and says so with 403: a 404 would send the go command to the database itself (Q-GO-44).
	if s := st.Do(e.r, http.MethodGet, target+"sumdb/sum.golang.org/supported", e.tokA, nil); s.Status != http.StatusForbidden ||
		!strings.HasPrefix(string(s.Body), "go_sumdb_not_relayed: ") {
		t.Errorf("the target's sumdb/…/supported: %d %s, want 403 go_sumdb_not_relayed", s.Status, s.Body)
	}

	// A move: the version's .zip and .mod leave the source, whose row is the tombstone that takes only the same files back.
	mv := st.Do(e.r, http.MethodPost, "/api/v1/content/move", e.tokA, map[string]any{
		"source": map[string]string{"repository": project + "/" + repo, "path": lib + "/@v/v1.1.0.zip"},
		"target": map[string]string{"repository": project + "/" + release, "path": lib + "/@v/v1.1.0.zip"},
	})
	state := st.Text(`SELECT coalesce((SELECT g.state FROM gomod_versions g JOIN repositories r ON r.id = g.repo_id
		WHERE r.key = $1 AND g.module = $2 AND g.version = 'v1.1.0'), '')`, repo, lib)
	if mv.Status != http.StatusOK || !bytes.Contains(mv.Body, []byte(`"files":2`)) || state != "deleted" {
		t.Fatalf("the move: %d %s, the source's row %q", mv.Status, mv.Body, state)
	}
	want(t, e.get(e.tokA, lib+"/@v/v1.1.0.mod"), http.StatusNotFound, "")
	want(t, e.put(e.tokA, lib, "v1.1.0", module(t, lib, "v1.1.0", "other")), http.StatusConflict, "deleted")
}
