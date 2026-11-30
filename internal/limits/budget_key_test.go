package limits

import (
	"context"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/qname"
)

// TestR_LIM_014_TheBudgetKeyIsTheSubjectAtItsPlace: the budget key of a request is its subject at the place of the rule that
// applies: a repository's rule keys that repository, a project's rule one key for every repository of the project without a rule
// of its own, the instance every other repository; consumption under a repository's rule counts against that rule only, and the
// subject's instance budget stays for every other repository (R-LIM-014, owner decision 15). Counters in memory.
func TestR_LIM_014_TheBudgetKeyIsTheSubjectAtItsPlace(t *testing.T) {
	shopRemote := qname.Repo{Project: "shop", Key: "npm-remote"}
	shop := Place{Kind: PlaceProject, ProjectKey: "shop", ProjectID: "proj-shop"}
	s := builtinSnapshot()
	for i := range s.Profiles { // 10 MB an hour for an anonymous caller, at the instance and under the repository's rule alike
		if s.Profiles[i].Key == ProfileAnonymous {
			s.Profiles[i].Figures[CachedBytesPerHour], s.Profiles[i].Figures[BytesPerDay] = 10*mb, 0
		}
	}
	s.Rules = append(s.Rules,
		Rule{ID: "r-shop", Place: shop, WhoKind: WhoEvery, WhoRef: EveryUser, Profile: ProfileRestricted},
		Rule{ID: "r-shop-remote", Place: repoPlace(shopRemote, 31), WhoKind: WhoEvery, WhoRef: EveryUser, Profile: ProfileStandard},
		Rule{ID: "r-hub-anon", Place: repoPlace(dockerhub, 21), WhoKind: WhoEvery, WhoRef: EveryAnonymous, Profile: ProfileAnonymous},
	)
	x := NewIndex(s)
	bob := Subject{Kind: KindUser, Ref: "u-bob"}

	t.Run("R-LIM-014 a repository's rule, a project's rule and the instance each key a budget of their own", func(t *testing.T) {
		for _, c := range []struct {
			repo qname.Repo
			want string
		}{
			{shopRemote, "user:u-bob@repository:31"},
			{qname.Repo{Project: "shop", Key: "npm-local"}, "user:u-bob@project:proj-shop"},
			{qname.Repo{Project: "shop", Key: "nuget-local"}, "user:u-bob@project:proj-shop"},
			{webNpmLocal, "user:u-bob@instance"},
			{qname.Repo{}, "user:u-bob@instance"},
		} {
			if got := BudgetKey(bob, x.Resolve(bob, c.repo, false).Place); got != c.want {
				t.Errorf("%s: budget key %s, want %s", c.repo, got, c.want)
			}
		}
	})

	t.Run("R-LIM-014 what a repository's rule counted leaves the instance budget of every other repository", func(t *testing.T) {
		clk := &clock{t: time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)}
		mem := cluster.NewMemoryLimits()
		mem.Now = clk.now
		e := NewEngine(Options{
			Store: &countingStore{mem: mem}, Index: func() *Index { return x }, Replica: "r1", Usage: &usageRecorder{}, Blocks: &blockRecorder{},
			Now: clk.now, LeaseTTL: time.Minute, Share: func() int { return 1 },
		})
		ctx := context.Background()
		at := func(repo qname.Repo, n int) error {
			c := e.Begin(anonCaller("198.51.100.50"), repo)
			defer e.Flush(ctx)
			defer e.Finish(c)
			if err := e.Admit(ctx, c); err != nil {
				return err
			}
			c.AddCached(n)
			return nil
		}
		if err := at(dockerhub, 10*mb); err != nil {
			t.Fatal(err)
		}
		if err := at(dockerhub, 1); codeOf(err) != CodeDownloadLimitReached {
			t.Fatalf("the repository's rule with its 10 MB used up: %v", err)
		}
		// One key for both would hold the 10 MB already and refuse here.
		if err := at(webNpmLocal, 10*mb); err != nil {
			t.Fatalf("another repository, decided at the instance: %v", err)
		}
		if err := at(webNpmLocal, 1); codeOf(err) != CodeDownloadLimitReached {
			t.Fatalf("the instance's budget with its 10 MB used up: %v", err)
		}
	})
}
