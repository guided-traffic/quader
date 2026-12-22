//go:build integration

package virtual

import (
	"context"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/virtual"
	vt "github.com/guided-traffic/quader/internal/virtual/virtualtest"
)

// fieldCode is the code of the refusal's field at pointer, "" when the error names none there.
func fieldCode(err error, pointer string) string {
	e, ok := errs.As(err)
	if !ok {
		return ""
	}
	for _, f := range e.Fields {
		if f.Pointer == pointer {
			return f.Rule()
		}
	}
	return ""
}

func TestR_REPO_018_NestedVirtualRepositories(t *testing.T) {
	e := newEnv(t)
	opts := replicaOpts{grants: standardGrants(), remote: vt.NewRemote()}
	a, b := e.newReplica("virt-a", opts), e.newReplica("virt-b", opts)
	ctx := context.Background()
	a.create("npm-team-local", "local", `"local":{"autoClaim":false}`)
	a.create("npm-remote", "remote", "")
	a.create("npm-team", "virtual", `"virtual":{"members":["npm-team-local"]}`)
	a.create("npm-all", "virtual", `"virtual":{"members":["npm-team","npm-remote"]}`)

	t.Run("R-REPO-018 effectiveMembers lists npm-team-local through npm-team, then npm-remote", func(t *testing.T) {
		got, err := b.svc.Get(ctx, qr("npm-all"))
		if err != nil {
			t.Fatal(err)
		}
		want := []repository.EffectiveMember{{Key: "npm-team-local", Chain: []string{"npm-team"}}, {Key: "npm-remote", Chain: []string{}}}
		if !reflect.DeepEqual(got.Document.Virtual.EffectiveMembers, want) {
			t.Fatalf("effectiveMembers = %+v, want %+v", got.Document.Virtual.EffectiveMembers, want)
		}
		if !reflect.DeepEqual(got.Document.Virtual.Members, []string{"npm-team", "npm-remote"}) {
			t.Fatalf("members = %v", got.Document.Virtual.Members)
		}
	})

	t.Run("R-REPO-018 updating npm-team to include npm-all answers 422 virtual_cycle at the member", func(t *testing.T) {
		a := a.at(t)
		err := a.patchDoc("npm-team", "", setMembers("npm-team-local", "npm-all"))
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeVirtualCycle || e.Status() != 422 || fieldCode(err, "/virtual/members/1") != errs.ReasonNesting.String() {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("R-REPO-018 two concurrent updates that together would form a cycle leave exactly one committed", func(t *testing.T) {
		a := a.at(t)
		a.create("npm-x", "virtual", `"virtual":{"members":["npm-team-local"]}`)
		a.create("npm-y", "virtual", `"virtual":{"members":["npm-remote"]}`)
		// The test holds the lock of virtual membership, so both saves are inside their transactions and wait on it before either
		// reads a member list; it lets go once both wait.
		hold := admin(t, e.cfg.Name)
		if _, err := hold.Exec(ctx, "SELECT pg_advisory_lock(4, 1)"); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		results := make([]error, 2)
		for i, w := range []struct {
			r       *replica
			key     string
			members []string
		}{{a, "npm-x", []string{"npm-team-local", "npm-y"}}, {b, "npm-y", []string{"npm-remote", "npm-x"}}} {
			wg.Go(func() { results[i] = w.r.patchDoc(w.key, "", setMembers(w.members...)) })
		}
		waitFor(t, "both saves wait on pg_advisory_xact_lock(4, 1)", 4*time.Second, func() bool {
			var waiting int
			err := hold.QueryRow(ctx, `SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND classid = 4 AND objid = 1 AND objsubid = 2 AND NOT granted`).Scan(&waiting)
			return err == nil && waiting == 2
		})
		if _, err := hold.Exec(ctx, "SELECT pg_advisory_unlock(4, 1)"); err != nil {
			t.Fatal(err)
		}
		wg.Wait()
		committed, cycles := 0, 0
		for _, err := range results {
			switch {
			case err == nil:
				committed++
			case fieldCode(err, "/virtual/members/1") == errs.ReasonNesting.String():
				cycles++
			default:
				t.Fatalf("a save answered %v", err)
			}
		}
		if committed != 1 || cycles != 1 {
			t.Fatalf("%d committed, %d refused as a cycle: %v", committed, cycles, results)
		}
	})
}

// TestR_REPO_018_TheInnerRepositorysRulesHoldThroughTheOuterOne: a request to npm-outer resolves through npm-inner's effective members
// only as npm-inner admits it (R-REPO-018's last bullet, Q-REPO-588): its exclude pattern and its pin rule hold through npm-outer,
// and a version npm-inner-local holds is served through npm-outer. The routing and the merge run on the stored rows of one replica.
func TestR_REPO_018_TheInnerRepositorysRulesHoldThroughTheOuterOne(t *testing.T) {
	e := newEnv(t)
	everything := []string{"npm-outer", "npm-inner", "npm-inner-local", "npm-inner-remote", "npm-outer-remote"}
	a := e.newReplica("nest-a", replicaOpts{grants: grants{reads: map[string][]string{"alice": everything}}, remote: vt.NewRemote()})
	ctx := context.Background()
	a.create("npm-inner-local", "local", `"local":{"autoClaim":false}`)
	a.create("npm-inner-remote", "remote", "")
	a.create("npm-outer-remote", "remote", "")
	a.create("npm-inner", "virtual", `"excludePatterns":["internal-*"],"virtual":{"members":["npm-inner-local","npm-inner-remote"],`+
		`"pinning":{"rules":[{"packages":["@acme/*"],"members":["npm-inner-local"]}]}}`)
	outer := a.create("npm-outer", "virtual", `"virtual":{"members":["npm-inner","npm-outer-remote"]}`)
	a.publish("npm-inner-local", "@acme/ui", "1.0.0")

	planned := func(pkg string) []string {
		t.Helper()
		p, err := a.engine.Plan(ctx, virtual.Caller{Subject: subject("alice")}, outer, metadataOf(pkg))
		if err != nil {
			t.Fatal(err)
		}
		var keys []string
		for _, m := range p.Members {
			keys = append(keys, m.Repo.Name.Key)
		}
		return keys
	}
	t.Run("R-REPO-018 the effective members take part where nothing narrows the name", func(t *testing.T) {
		if got := planned("left-pad"); !reflect.DeepEqual(got, []string{"npm-inner-local", "npm-inner-remote", "npm-outer-remote"}) {
			t.Fatalf("members = %v", got)
		}
	})
	t.Run("R-REPO-018 npm-inner's exclude pattern keeps its members from the name through npm-outer", func(t *testing.T) {
		if got := planned("internal-tool"); !reflect.DeepEqual(got, []string{"npm-outer-remote"}) {
			t.Fatalf("members = %v", got)
		}
	})
	t.Run("R-REPO-018 npm-inner's pin rule restricts its own subtree through npm-outer", func(t *testing.T) {
		if got := planned("@acme/ui"); !reflect.DeepEqual(got, []string{"npm-inner-local", "npm-outer-remote"}) {
			t.Fatalf("members = %v", got)
		}
	})
	t.Run("R-REPO-019 a version of a member reached through npm-inner is served through npm-outer", func(t *testing.T) {
		a := a.at(t)
		m, err := a.metadata("npm-outer", subject("alice"), "@acme/ui")
		if err != nil || !strings.Contains(string(m.Bytes), "1.0.0") {
			t.Fatalf("merged = %v, %v", m, err)
		}
	})
}
