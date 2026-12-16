//go:build integration

package npm

import (
	"fmt"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// race sends the requests at once, each to its replica, and returns their statuses.
func race(e *env, reqs []func() int) []int {
	out := make([]int, len(reqs))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, r := range reqs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			out[i] = r()
		}()
	}
	close(start)
	wg.Wait()
	return out
}

func publisher(e *env, r *testenv.Replica, token string, p pkg) func() int {
	b := body(e.t, p)
	return func() int { return tryPublish(r, "npm-local", token, p.Name, p.Version, b) }
}

// TestR_NPM_007_ConcurrentPublishes: two replicas publish at once. Different versions of
// one package both succeed (they serialize on the package row), two first publishes of
// one new name both succeed, and two first publishes of look-alike names end in one 201
// and one 400 npm_invalid_name, never in a 5xx.
func TestR_NPM_007_ConcurrentPublishes(t *testing.T) {
	e := newEnv(t)
	a, b := e.replica("web-a"), e.replica("web-b")
	t.Run("R-NPM-007 1.0.1 and 1.0.2 on two replicas", func(t *testing.T) {
		e := e.at(t)
		for round := range 5 {
			name := fmt.Sprintf("versions-%d", round)
			e.mustPublish(a, "npm-local", e.tokA, pkg{Name: name, Version: "1.0.0"})
			got := race(e, []func() int{
				publisher(e, a, e.tokA, pkg{Name: name, Version: "1.0.1"}),
				publisher(e, b, e.tokA, pkg{Name: name, Version: "1.0.2"}),
			})
			if got[0] != 201 || got[1] != 201 {
				t.Fatalf("%s: statuses %v", name, got)
			}
			if e.versions("npm-local", name) != 3 || e.revSeq("npm-local", name) != 3 {
				t.Fatalf("%s: versions %d rev_seq %d", name, e.versions("npm-local", name), e.revSeq("npm-local", name))
			}
			if tags := e.tags("npm-local", name); tags["latest"] != "1.0.2" && tags["latest"] != "1.0.1" {
				t.Fatalf("%s: tags %v", name, tags)
			}
		}
	})
	t.Run("R-NPM-007 two first publishes of one new name", func(t *testing.T) {
		e := e.at(t)
		for round := range 5 {
			name := fmt.Sprintf("newname-%d", round)
			got := race(e, []func() int{
				publisher(e, a, e.tokA, pkg{Name: name, Version: "1.0.0"}),
				publisher(e, b, e.tokA, pkg{Name: name, Version: "1.0.1"}),
			})
			if got[0] != 201 || got[1] != 201 || e.versions("npm-local", name) != 2 {
				t.Fatalf("%s: statuses %v versions %d", name, got, e.versions("npm-local", name))
			}
			if e.events("authz.ownership.claimed", name, "") != 1 {
				t.Fatalf("%s: the name was claimed %d times", name, e.events("authz.ownership.claimed", name, ""))
			}
		}
	})
	t.Run("R-NPM-007 acme-ui and acme_ui on two replicas", func(t *testing.T) {
		e := e.at(t)
		for round := range 8 {
			dash, under := fmt.Sprintf("acme-ui-%d", round), fmt.Sprintf("acme_ui_%d", round)
			got := race(e, []func() int{
				publisher(e, a, e.tokA, pkg{Name: dash}),
				publisher(e, b, e.tokA, pkg{Name: under}),
			})
			created, refused := 0, 0
			for _, s := range got {
				switch s {
				case 201:
					created++
				case 400:
					refused++
				}
			}
			if created != 1 || refused != 1 {
				t.Fatalf("round %d: statuses %v", round, got)
			}
			// the loser's transaction rolled back: no package row, no ownership
			if e.versions("npm-local", dash)+e.versions("npm-local", under) != 1 ||
				e.revSeq("npm-local", dash)+e.revSeq("npm-local", under) != 1 {
				t.Fatalf("round %d: the loser left rows", round)
			}
			loser := under
			if e.versions("npm-local", dash) == 0 {
				loser = dash
			}
			if e.owners("npm-local", loser) != "" {
				t.Fatalf("round %d: the loser %s is owned", round, loser)
			}
		}
	})
}

// TestR_NPM_007_ARetryThatOvertakesItsSlowOriginal: the retry reaches another replica
// while the original is still in its commit; both end in 201.
func TestR_NPM_007_TheSamePublishTwiceAtOnce(t *testing.T) {
	e := newEnv(t)
	a, b := e.replica("web-a"), e.replica("web-b")
	for round := range 6 {
		p := pkg{Name: fmt.Sprintf("twice-%d", round), Version: "1.0.0"}
		got := race(e, []func() int{publisher(e, a, e.tokA, p), publisher(e, b, e.tokA, p)})
		if got[0] != 201 || got[1] != 201 {
			t.Fatalf("round %d: %v", round, got)
		}
		if e.versions("npm-local", p.Name) != 1 || e.revSeq("npm-local", p.Name) != 1 {
			t.Fatalf("round %d: versions %d rev_seq %d", round, e.versions("npm-local", p.Name), e.revSeq("npm-local", p.Name))
		}
	}
}

// TestR_VULN_011_TenPublishesOfOneVersionWithDifferentBuildsDoNotStarveTheCommit: ten publishes of one version with ten different
// tarballs, over two replicas whose pool holds six connections. Nine wait for the row lock of the first publish while holding a
// connection each, so the commit of the first must evaluate the version on its own connection: a read of a replica cache that
// loads through the pool (the claim index, the repository snapshot, the data state) would wait for the waiters, which wait for
// the commit until their lock timeout, and the nine would answer 503 database_timeout instead of 409 (R-VULN-011, R-NPM-007).
func TestR_VULN_011_TenPublishesOfOneVersionWithDifferentBuildsDoNotStarveTheCommit(t *testing.T) {
	e := newEnv(t)
	a, b := e.replica("web-a"), e.replica("web-b")
	for round := range 3 {
		name := fmt.Sprintf("starve-%d", round)
		reqs := make([]func() int, 10)
		for i := range reqs {
			r := a
			if i%2 == 1 {
				r = b
			}
			reqs[i] = publisher(e, r, e.tokA, pkg{Name: name, Version: "1.0.0", Files: map[string]string{"build.txt": fmt.Sprintf("build %d", i)}})
		}
		counts := map[int]int{}
		for _, s := range race(e, reqs) {
			counts[s]++
		}
		if counts[201] != 1 || counts[409] != 9 {
			t.Fatalf("%s: statuses %v, want one 201 and nine 409", name, counts)
		}
		if e.versions("npm-local", name) != 1 {
			t.Fatalf("%s: %d versions", name, e.versions("npm-local", name))
		}
	}
}
