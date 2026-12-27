package virtual_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/virtual"
	vt "github.com/guided-traffic/quader/internal/virtual/virtualtest"
)

// TestR_REPO_048_ConfigurationChangeReadsStoredStateFirstAndBoundsItsProbes holds the bounds of the shadowing check of a
// configuration change (Q-REPO-502): a name the remote member stores is answered without a probe, at most ConfigShadowProbes names
// are probed, and every name beyond the bound is unchecked, never "not served".
func TestR_REPO_048_ConfigurationChangeReadsStoredStateFirstAndBoundsItsProbes(t *testing.T) {
	rem := vt.NewRemote()
	rem.Register(remote)
	rem.SetProbe("npm-remote", virtual.ProbeResult{Outcome: virtual.Served})
	rem.SetPathState("npm-remote", "stored", virtual.EntryState{Stored: true})
	r, err := virtual.New(virtual.Options{
		Router: &vt.Router{}, Decider: vt.NewDecider(t, specs("read"), grants()), Locals: vt.NewRows(), Remotes: rem,
		Documents: func(_, name string) (string, bool) { return name, true },
	})
	if err != nil {
		t.Fatal(err)
	}
	v := vt.VirtualRepo(5, "npm-all", 7200, nil, local, remote)
	extra := 10
	cands := []repository.ShadowCandidate{{Virtual: v, Local: local, Name: "stored", Remotes: []repository.Repository{remote}}}
	for i := range virtual.ConfigShadowProbes + extra {
		cands = append(cands, repository.ShadowCandidate{Virtual: v, Local: local, Name: fmt.Sprintf("n-%03d", i), Remotes: []repository.Repository{remote}})
	}
	answers, err := r.ShadowAnswers(t.Context(), cands, time.Now().Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	count := map[repository.ShadowAnswer]int{}
	for _, a := range answers {
		count[a]++
	}
	if probes := rem.Count("probe:"); probes != virtual.ConfigShadowProbes {
		t.Fatalf("%d probes, want %d", probes, virtual.ConfigShadowProbes)
	}
	if count[repository.ShadowServed] != virtual.ConfigShadowProbes+1 || count[repository.ShadowUnchecked] != extra || len(answers) != len(cands) {
		t.Fatalf("answers %v", count)
	}
	if a := answers[repository.ShadowKey{Virtual: v.Name, Remote: idRemote, Name: "stored"}]; a != repository.ShadowServed {
		t.Fatalf("the stored name answered %v", a)
	}
	if rem.MaxInflight > 8 {
		t.Fatalf("%d probes ran at once", rem.MaxInflight)
	}
}

// silentRemote is a remote engine whose probes wait until their context ends, but for the names in answers. It returns the cut probe as
// the engine does: undetermined, without an error.
type silentRemote struct {
	*vt.Remote
	answers map[string]virtual.ProbeOutcome

	mu       sync.Mutex
	asked    int
	deadline bool
	ends     []error
}

func (s *silentRemote) Probe(ctx context.Context, rc virtual.RemoteCall) (virtual.ProbeResult, error) {
	if o, ok := s.answers[rc.Path]; ok {
		return virtual.ProbeResult{Outcome: o}, nil
	}
	s.mu.Lock()
	s.asked++
	_, has := ctx.Deadline()
	s.deadline = s.deadline || has
	s.mu.Unlock()
	<-ctx.Done()
	s.mu.Lock()
	s.ends = append(s.ends, context.Cause(ctx))
	s.mu.Unlock()
	return virtual.ProbeResult{Outcome: virtual.Undetermined}, nil
}

// indexServer is a name server whose remote has read its index once readAt has come; it waits as the format host's does.
type indexServer struct {
	readAt time.Time
	served func(name string) bool

	mu    sync.Mutex
	asked int
	// waited counts the questions that waited for the index.
	waited int
}

func (s *indexServer) ServesName(ctx context.Context, _ virtual.Caller, _ virtual.Exposure, name string, end time.Time) (virtual.ProbeResult, error) {
	s.mu.Lock()
	s.asked++
	unread := time.Now().Before(s.readAt)
	if unread && time.Now().Before(end) {
		s.waited++
	}
	s.mu.Unlock()
	if unread {
		t := time.NewTimer(min(time.Until(s.readAt), time.Until(end)))
		defer t.Stop()
		select {
		case <-ctx.Done():
			return virtual.ProbeResult{Outcome: virtual.Undetermined}, ctx.Err()
		case <-t.C:
		}
		if time.Now().Before(s.readAt) {
			return virtual.ProbeResult{Outcome: virtual.Undetermined}, nil
		}
	}
	if s.served(name) {
		return virtual.ProbeResult{Outcome: virtual.Served}, nil
	}
	return virtual.ProbeResult{Outcome: virtual.NotServed}, nil
}

// shadowQuestions asks n names of the local member of one pair, "n-000" on, until end; names is nil for a format with a document per
// package. It returns the answers by name.
func shadowQuestions(ctx context.Context, t *testing.T, remotes virtual.Remotes, names virtual.NameServers, n int, end time.Time) (map[string]repository.ShadowAnswer, error) {
	t.Helper()
	r, err := virtual.New(virtual.Options{
		Router: &vt.Router{}, Decider: vt.NewDecider(t, specs("read"), grants()), Locals: vt.NewRows(), Remotes: remotes, Names: names,
		Documents: func(_, name string) (string, bool) {
			if names != nil {
				return "", true
			}
			return name, true
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	v := vt.VirtualRepo(5, "npm-all", 7200, nil, local, remote)
	var cands []repository.ShadowCandidate
	for i := range n {
		cands = append(cands, repository.ShadowCandidate{Virtual: v, Local: local, Name: fmt.Sprintf("n-%03d", i), Remotes: []repository.Repository{remote}})
	}
	answers, err := r.ShadowAnswers(ctx, cands, end)
	out := map[string]repository.ShadowAnswer{}
	for k, a := range answers {
		out[k.Name] = a
	}
	return out, err
}

// TestR_REPO_048_TheAskingOfAConfigurationChangeEndsAtItsBound: the check answers at its bound whatever a remote member does
// (Q-REPO-45760). A name without an answer then is late, one answered before keeps its answer, no question starts afterwards, and the
// probes end by a cancel, which no circuit counts. The end of the request itself fails the check. On a test clock: no real wait, no data.
func TestR_REPO_048_TheAskingOfAConfigurationChangeEndsAtItsBound(t *testing.T) {
	const bound = 10 * time.Second
	t.Run("a remote that answers no document", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			rem := &silentRemote{Remote: vt.NewRemote(), answers: map[string]virtual.ProbeOutcome{"n-000": virtual.Served, "n-001": virtual.NotServed, "n-002": virtual.Undetermined}}
			rem.Register(remote)
			start := time.Now()
			answers, err := shadowQuestions(t.Context(), t, rem, nil, 20, start.Add(bound))
			if err != nil || time.Since(start) != bound {
				t.Fatalf("%v after %s, want the answers at the bound of %s", err, time.Since(start), bound)
			}
			want := map[string]repository.ShadowAnswer{"n-000": repository.ShadowServed, "n-001": repository.ShadowNotServed, "n-002": repository.ShadowUnchecked}
			for name, a := range answers {
				w, ok := want[name]
				if !ok {
					w = repository.ShadowLate
				}
				if a != w {
					t.Errorf("%s answered %v, want %v", name, a, w)
				}
			}
			if len(answers) != 20 || rem.asked != 8 {
				t.Errorf("%d answers after %d silent probes, want 20 after the 8 that run at once", len(answers), rem.asked)
			}
			if rem.deadline {
				t.Error("a probe carried a deadline, which the engine would count as the upstream's timeout")
			}
			for _, cause := range rem.ends {
				if !errors.Is(cause, context.Canceled) {
					t.Errorf("a probe ended with %v, want a cancel", cause)
				}
			}
		})
	})
	t.Run("a remote that never reads its index", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			start := time.Now()
			ns := &indexServer{readAt: start.Add(time.Hour)}
			answers, err := shadowQuestions(t.Context(), t, vt.NewRemote(), ns, 120, start.Add(bound))
			if err != nil || time.Since(start) != bound || len(answers) != 120 {
				t.Fatalf("%d answers and %v after %s, want 120 at the bound of %s", len(answers), err, time.Since(start), bound)
			}
			for name, a := range answers {
				if a != repository.ShadowLate {
					t.Errorf("%s answered %v, want late", name, a)
				}
			}
			if ns.asked != 2 || ns.waited != 1 {
				t.Errorf("%d questions, %d of them waited; want one without a wait and one wait", ns.asked, ns.waited)
			}
		})
	})
	t.Run("a bound that has passed asks nothing", func(t *testing.T) {
		rem := &silentRemote{Remote: vt.NewRemote()}
		rem.Register(remote)
		answers, err := shadowQuestions(t.Context(), t, rem, nil, 1, time.Now().Add(-time.Second))
		if err != nil || answers["n-000"] != repository.ShadowLate || len(rem.Calls()) != 0 || rem.asked != 0 {
			t.Errorf("%v %v after the calls %v, want late without a call", answers, err, rem.Calls())
		}
	})
	t.Run("the end of the request fails the check", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			rem := &silentRemote{Remote: vt.NewRemote()}
			rem.Register(remote)
			if answers, err := shadowQuestions(ctx, t, rem, nil, 1, time.Now().Add(bound)); !errors.Is(err, context.DeadlineExceeded) || answers["n-000"] != 0 {
				t.Errorf("%v %v, want the request's own end", answers, err)
			}
		})
	})
}

// TestR_REPO_048_AReadIndexAnswersEveryNameOfAConfigurationChange: a format without a package document answers every name from the index
// its remote holds, beyond the bound of the probes, and an index the remote has not read is waited for once for all its names
// (Q-REPO-45760). On a test clock: no real wait, no data.
func TestR_REPO_048_AReadIndexAnswersEveryNameOfAConfigurationChange(t *testing.T) {
	for _, c := range []struct {
		name   string
		fill   time.Duration
		asked  int
		waited int
	}{{"read before", 0, 120, 0}, {"read while the check waits", 3 * time.Second, 121, 1}} {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				ns := &indexServer{readAt: start.Add(c.fill), served: func(name string) bool { return name == "n-077" }}
				answers, err := shadowQuestions(t.Context(), t, vt.NewRemote(), ns, 120, start.Add(10*time.Second))
				if err != nil || time.Since(start) != c.fill || len(answers) != 120 {
					t.Fatalf("%d answers and %v after %s, want 120 after %s", len(answers), err, time.Since(start), c.fill)
				}
				for name, a := range answers {
					want := repository.ShadowNotServed
					if name == "n-077" {
						want = repository.ShadowServed
					}
					if a != want {
						t.Errorf("%s answered %v, want %v", name, a, want)
					}
				}
				if ns.asked != c.asked || ns.waited != c.waited {
					t.Errorf("%d questions, %d of them waited; want %d and %d", ns.asked, ns.waited, c.asked, c.waited)
				}
			})
		})
	}
}
