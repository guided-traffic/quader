//go:build integration

// Package repokeys tests the custody of the repositories' signing keys against the integration stack (R-REPO-080, R-API-089), through
// Debian, the co-signing format (R-DEB-015 to R-DEB-018, R-DEB-032): the first key a repository gets in the transaction that creates it,
// the management API of the keys with its permissions, the rotation by a co-signing next key, the sealed private keys, the audit events
// and journal entries of a key change, and the replay of those entries after a restore. The replicas are the production composition
// root; the replay is run through the handlers the custody registered, in a transaction of its own, the way the replayer does.
package repokeys

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/config"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/repokeys"
	"github.com/guided-traffic/quader/internal/secrets"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const project = testenv.DefaultProject

// env is one installation with a replica and the cast of the scenarios: an administrator, a project maintainer (every repository
// action), a developer and a reader of the project, and a user without any membership.
type env struct {
	t    *testing.T
	st   *testenv.Stack
	r    *testenv.Replica
	db   *postgres.DB
	ring *secrets.KeyRing
	// custody is the replica's custody of the keys (the one its composition root made last).
	custody *repokeys.Custody

	tok map[string]string
	who map[string]testenv.Person
}

func newEnv(t *testing.T) *env {
	t.Helper()
	st := testenv.NewStack(t, testenv.StackOptions{Name: "repokeys"})
	e := &env{t: t, st: st, tok: map[string]string{}, who: map[string]testenv.Person{}}
	admin := st.User("ops")
	st.Bind("admin", admin)
	e.add("admin", admin, scope.Scope{Inherit: true, Admin: true})
	for name, role := range map[string]string{"reader": "reader", "developer": "developer", "maintainer": "maintainer"} {
		p := st.User(name)
		st.Member(project, p, role)
		e.add(name, p, scope.Scope{Inherit: true})
	}
	e.add("stranger", st.User("stranger"), scope.Scope{Inherit: true})
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "web-1"})
	if e.custody = repokeys.Last(); e.custody == nil {
		t.Fatal("the replica composed no signing-key custody")
	}

	loaded, err := config.Load(config.Options{Environ: st.Environ(), Command: config.CommandAdmin})
	if err != nil {
		t.Fatal(err)
	}
	if e.ring, err = secrets.Load(loaded.Config.Secrets); err != nil {
		t.Fatal(err)
	}
	if e.db, err = postgres.Open(context.Background(), loaded.Config.Database, "repokeys", meta.RoleWeb, testenv.Quiet()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.db.Close)
	return e
}

// at is the env as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *env) at(t *testing.T) *env {
	c := *e
	c.t, c.st = t, e.st.For(t)
	return &c
}

func (e *env) add(name string, p testenv.Person, sc scope.Scope) {
	e.who[name] = p
	e.tok[name] = e.st.Token(p, sc)
}

// call sends a request as the person.
func (e *env) call(who, method, path string, body any) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, method, path, e.tok[who], body)
}

func keysPath(repo string, tail ...string) string {
	return "/api/v1/projects/" + project + "/repositories/" + repo + "/signing-keys" + strings.Join(tail, "")
}

// createRepo creates a repository through the management API (so the creation hook runs) as the administrator.
func (e *env) createRepo(key, class, format string) testenv.Answer {
	e.t.Helper()
	return e.call("admin", "POST", "/api/v1/projects/"+project+"/repositories", map[string]any{"key": key, "class": class, "format": format})
}

func (e *env) localRepo(key string) int64 {
	e.t.Helper()
	if a := e.createRepo(key, "local", "deb"); a.Status != 201 {
		e.t.Fatalf("create %s: %d %s", key, a.Status, a.Body)
	}
	return e.repoID(key)
}

func (e *env) repoID(key string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT r.id FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key = $1 AND r.key = $2`, project, key)
}

// keys lists the keys of the repository as the administrator.
func (e *env) keys(repo string) []map[string]any {
	e.t.Helper()
	a := e.call("admin", "GET", keysPath(repo), nil)
	if a.Status != 200 {
		e.t.Fatalf("list %s: %d %s", repo, a.Status, a.Body)
	}
	raw, _ := a.JSON(e.t)["keys"].([]any)
	out := make([]map[string]any, 0, len(raw))
	for _, k := range raw {
		out = append(out, k.(map[string]any))
	}
	return out
}

// byState returns the key in a state, nil when there is none.
func byState(keys []map[string]any, state string) map[string]any {
	for _, k := range keys {
		if k["state"] == state {
			return k
		}
	}
	return nil
}

// primaryOf is the primary key of an answer that lists the keys (a promotion's), nil when there is none.
func primaryOf(t *testing.T, a testenv.Answer) map[string]any {
	t.Helper()
	raw, _ := a.JSON(t)["keys"].([]any)
	keys := make([]map[string]any, 0, len(raw))
	for _, k := range raw {
		keys = append(keys, k.(map[string]any))
	}
	return byState(keys, "primary")
}

func fp(k map[string]any) string {
	s, _ := k["fingerprint"].(string)
	return s
}

// dbState reads a key row straight from the database: the state and whether it still holds a private key.
func (e *env) dbState(fingerprint string) (state string, hasPrivate bool) {
	e.t.Helper()
	state = e.st.Text(`SELECT state FROM repo_signing_keys WHERE fingerprint = $1`, fingerprint)
	hasPrivate = e.st.Number(`SELECT count(*) FROM repo_signing_keys WHERE fingerprint = $1 AND private_key IS NOT NULL`, fingerprint) == 1
	return state, hasPrivate
}

func (e *env) changeSeq(repoID int64, suite string) int64 {
	return e.st.Number(`SELECT change_seq FROM deb_suites WHERE repo_id = $1 AND suite = $2`, repoID, suite)
}

// events counts the audit events of an action of the repository.
func (e *env) eventCount(action, repo string) int64 {
	return e.st.Number(`SELECT count(*) FROM audit_event WHERE action = $1 AND repository = $2`, action, project+"/"+repo)
}
