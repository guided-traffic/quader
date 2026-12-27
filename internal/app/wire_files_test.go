package app

import (
	"context"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/limits/httplimit"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// R-LIM-001, R-STOR-019 (Q-STOR-15190): the job of a large copy spends the budget its caller's requests spend. One upstream request an
// hour per user on in-memory counters: a request of alice uses it, so the fetch of the job is refused, bob's is admitted, and an
// administrator's, whom the figure does not hold, too. No upstream is asked; milliseconds.
func TestR_LIM_001_ACopyJobSpendsTheBudgetOfWhoAskedForIt(t *testing.T) {
	ctx := context.Background()
	var one limits.Figures
	one[limits.UpstreamRequestsPerHour] = 1
	x := limits.NewIndex(limits.Snapshot{
		Profiles: []limits.Profile{{ID: "p-one", Key: "one", Name: "one", Figures: one}},
		Rules: []limits.Rule{{
			ID: "r-users", Place: limits.InstancePlace(), WhoKind: limits.WhoEvery, WhoRef: limits.EveryUser, Profile: "one",
		}},
		Settings: limits.Settings{Mode: limits.ModeEnforce, BlockSeconds: 900, Version: 1},
	})
	eng := limits.NewEngine(limits.Options{
		Store: kv.NewMemoryLimits(), Index: func() *limits.Index { return x }, Replica: "r1", LeaseTTL: time.Minute,
		Share: func() int { return 1 },
	})
	idx := authz.BuildIndex(&authz.Snapshot{Bindings: []q.AuthzBuildBindingsRow{{Role: string(authz.RoleAdmin), PrincipalID: "p-root"}}}, nil, nil)
	remote := repository.Repository{Name: qname.Repo{Project: "it", Key: "charts"}}
	fetch := func(ctx context.Context, end func()) error {
		defer end()
		return eng.MayFetch(ctx, limits.FromContext(ctx), 5, false)
	}
	job := func(id string) error {
		j := authz.JobSubject{Kind: principal.KindUser, ID: id, TokenID: "tok-" + id}
		now := authz.Standing{Kind: principal.KindUser}
		fctx, end := copyJobCharge(eng)(j.Subject(now), now, idx)(ctx, remote)
		// The records of the fetch name who asked, as a request's do (R-OPS-049).
		if p := caller.PrincipalFrom(fctx); p.Anonymous || p.Kind != caller.KindUser || p.ID != id || p.Credential.TokenID != "tok-"+id {
			t.Errorf("the fetch of %s's job names %+v", id, p)
		}
		return fetch(fctx, end)
	}

	alice := httplimit.CallerOfPrincipal(ctx, caller.Principal{Kind: caller.KindUser, ID: "p-alice"}, false)
	if err := fetch(httplimit.BeginRead(ctx, eng, alice, remote.Name, 5)); err != nil {
		t.Fatalf("the one fetch of alice's request: %v", err)
	}
	if e, ok := errs.As(job("p-alice")); !ok || e.Code != limits.CodeUpstreamLimitReached {
		t.Errorf("alice's job after her request spent the hour: %v, want the refusal of the spent budget", e)
	}
	for _, id := range []string{"p-bob", "p-root", "p-root"} {
		if err := job(id); err != nil {
			t.Errorf("the job of %s: %v", id, err)
		}
	}
	if copyJobCharge(nil) != nil {
		t.Error("without the limits a job carries a charge")
	}
}
