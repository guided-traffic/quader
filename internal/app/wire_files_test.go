package app

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/limits/httplimit"
	"github.com/guided-traffic/quader/internal/meta"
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

// slowCommits is a database whose commits wait for release, or for the end of their context.
type slowCommits struct {
	entered   chan struct{}
	release   chan struct{}
	committed atomic.Int64
}

func (s *slowCommits) InTx(ctx context.Context, _ func(meta.Tx) error) error {
	s.entered <- struct{}{}
	select {
	case <-s.release:
		s.committed.Add(1)
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// R-STOR-015, R-ARCH-024 step 6: the shutdown flushes the files component, then stops it, while the loop of the download statistics is
// writing a batch. The flush waits for the commit, so the stop has nothing left to end; a commit that does not come before the deadline
// is given up, and the stop logs what was lost, once per buffer. Both run on the test's own clock.
func TestR_STOR_015_AStopKeepsTheBatchTheLoopWritesOrSaysWhatIsLost(t *testing.T) {
	// start runs the component with one download counted and returns when the loop's transaction is open.
	start := func(t *testing.T) (*filesComponent, *slowCommits, *bytes.Buffer) {
		run := &slowCommits{entered: make(chan struct{}, 4), release: make(chan struct{})}
		var out bytes.Buffer
		log := slog.New(slog.NewTextHandler(&out, nil))
		c := &filesComponent{stats: items.NewStats(run, time.Second, log), activity: repository.NewActivity(run, time.Hour, log), log: log}
		c.stats.Add(7, "user-a")
		if err := c.Start(t.Context()); err != nil {
			t.Fatal(err)
		}
		<-run.entered
		return c, run, &out
	}
	t.Run("the commit ends in time", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			c, run, out := start(t)
			flushed := make(chan error, 1)
			go func() { flushed <- c.Flush(t.Context()) }()
			synctest.Wait()
			select {
			case err := <-flushed:
				t.Errorf("the flush answered %v while the loop's batch was not committed", err)
			default:
				close(run.release)
				if err := <-flushed; err != nil {
					t.Errorf("the flush: %v", err)
				}
			}
			if err := c.Stop(t.Context()); err != nil {
				t.Error(err)
			}
			if n := run.committed.Load(); n != 1 || out.Len() != 0 {
				t.Errorf("%d batches committed after the stop, want 1 and nothing logged: %s", n, out)
			}
		})
	})
	t.Run("the commit does not end", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			c, run, out := start(t)
			c.activity.Touch("12")
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			if err := c.Flush(ctx); !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("the flush answered %v, want the end of its deadline", err)
			}
			if err := c.Stop(ctx); err != nil {
				t.Error(err)
			}
			lines := strings.Split(strings.TrimSpace(out.String()), "\n")
			if len(lines) != 2 || !strings.Contains(lines[0], `"download statistics were not written before the stop and are lost" items=1 downloads=1`) ||
				!strings.Contains(lines[1], `"repository activity was not written before the stop and is lost" repositories=1`) {
				t.Errorf("the stop logged %q, want one line per buffer with what it lost", lines)
			}
			if n := run.committed.Load(); n != 0 {
				t.Errorf("%d batches committed", n)
			}
		})
	})
}

// ruledCeiling is an edge.Ceiling that knows one repository's rules.
type ruledCeiling struct{ exposed *authz.RepositoryExposure }

func (ruledCeiling) ExposureFingerprint(*authz.Index, string, qname.Repo) string { return "rules" }

func (c ruledCeiling) View(*authz.Index, string, qname.Repo) *authz.ExposureView {
	return c.exposed.View()
}

// TestR_EP_018_TheFilesViewReadsARuleInTheNamesOfTheRepositoryThatHoldsTheFile (formats/oci.md Q-OCI-29060): the raw view of the files hands on
// the endpoint's rules of the addressed virtual repository in the names of the member that holds the file: the Docker Hub member's image is
// exposed under both names, the local member's under the one the rule writes. No request, no data, microseconds.
func TestR_EP_018_TheFilesViewReadsARuleInTheNamesOfTheRepositoryThatHoldsTheFile(t *testing.T) {
	all, own, hub := qname.Repo{Project: "it", Key: "all"}, qname.Repo{Project: "it", Key: "own"}, qname.Repo{Project: "it", Key: "hub"}
	exposed, err := authz.NewRepositoryExposure(nil, authz.ExposedRepository{Name: all, Class: "virtual", Format: "oci", Members: []authz.ExposedRepository{
		{Name: own, Class: "local", Format: "oci"},
		{Name: hub, Class: "remote", Format: "oci", UpstreamURL: "https://registry-1.docker.io"},
	}}, []authz.ExposureRuleInput{{Name: "rule", Enabled: true, Packages: authz.PatternLists{Include: []string{"library/busybox"}}}})
	if err != nil {
		t.Fatal(err)
	}
	read := exposureReader(ruledCeiling{exposed})
	for _, c := range []struct {
		holder      qname.Repo
		short, full bool
	}{{hub, true, true}, {own, false, true}, {all, true, true}, {qname.Repo{Project: "it", Key: "gone"}, false, false}} {
		e := read(context.Background(), nil, "customers", all, c.holder)
		if e.Addressed != all || e.Fingerprint != "rules" || e.View == nil {
			t.Fatalf("a file of %s: %+v", c.holder, e)
		}
		if short, full := e.View.Package("busybox"), e.View.Package("library/busybox"); short != c.short || full != c.full {
			t.Errorf("a file of %s: busybox exposed %v, library/busybox %v, want %v and %v", c.holder, short, full, c.short, c.full)
		}
	}
}
