package report

import (
	"context"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

type appliedEpochs struct {
	mu sync.Mutex
	m  map[string]int64
}

func (e *appliedEpochs) Applied(area string) int64 { e.mu.Lock(); defer e.mu.Unlock(); return e.m[area] }
func (e *appliedEpochs) bump(area string)          { e.mu.Lock(); e.m[area]++; e.mu.Unlock() }

// anonymousService is a report with the anonymous answer cache on a registry of its own, and a computation that counts its calls.
func anonymousService(t *testing.T) (*Service, *appliedEpochs, *cache.Registry, versionCompute, *atomic.Int32) {
	t.Helper()
	ep := &appliedEpochs{m: map[string]int64{}}
	reg, err := cache.NewRegistry(ep, prometheus.NewRegistry())
	if err != nil {
		t.Fatal(err)
	}
	anon, err := newAnonymousVersions(reg, ep)
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	compute := func(_ context.Context, sc Scope, _, _, version string) ([]RepositoryVersion, bool, error) {
		calls.Add(1)
		var out []RepositoryVersion
		for _, h := range sc.Holders {
			if h.Version == version {
				out = append(out, RepositoryVersion{Repository: strconv.FormatInt(h.RepoID, 10)})
			}
		}
		return out, len(out) > 0, nil
	}
	return &Service{anon: anon}, ep, reg, compute, &calls
}

// scopeOf is a caller's scope of version 4.17.20 of lodash held by the repositories, read whole, on a snapshot taken now.
func scopeOf(s *Service, anonymous bool, holders ...int64) Scope {
	sn := newSnapshot(nil)
	sn.revision = s.anon.revision()
	sc := Scope{snap: sn, anonymous: anonymous}
	for _, id := range holders {
		sc.Holders = append(sc.Holders, store.Candidate{RepoID: id, Package: "lodash", Version: "4.17.20"})
		sc.Whole = append(sc.Whole, id)
	}
	return sc
}

func read(t *testing.T, s *Service, sc Scope, compute versionCompute) {
	t.Helper()
	readVia(t, s, sc, true, compute)
}

func readVia(t *testing.T, s *Service, sc Scope, cached bool, compute versionCompute) {
	t.Helper()
	if _, found, err := s.versionVia(context.Background(), sc, "npm", "lodash", "4.17.20", cached, compute); err != nil || !found {
		t.Errorf("found %v, %v", found, err)
	}
}

// R-VULN-020, Q-VULN-302: two callers without a credential who read the same holders of a version are answered from one computation;
// one whose door admits another holder, or reads a holder in part, gets an answer of its own. Unit, milliseconds, no data.
func TestR_VULN_020_TwoAnonymousReadsOfAVersionComputeOnce(t *testing.T) {
	s, _, _, compute, calls := anonymousService(t)
	read(t, s, scopeOf(s, true, 7), compute)
	read(t, s, scopeOf(s, true, 7), compute)
	if got := calls.Load(); got != 1 {
		t.Fatalf("two anonymous reads computed %d times, want 1", got)
	}
	read(t, s, scopeOf(s, true, 7, 9), compute)
	partial := scopeOf(s, true, 7)
	partial.Whole = nil
	read(t, s, partial, compute)
	if got := calls.Load(); got != 3 {
		t.Fatalf("another set of holders and a holder read in part computed %d times in all, want 3", got)
	}
	if _, found, err := s.versionVia(context.Background(), scopeOf(s, true), "npm", "lodash", "4.17.20", true, compute); found || err != nil || calls.Load() != 3 {
		t.Fatalf("a version no holder admits: found %v, %v, %d computations", found, err, calls.Load())
	}
}

// R-VULN-020, Q-VULN-302: a new advisory epoch or a new configuration revision (a repository's settings, a claim) computes the anonymous
// answer again, by the key alone and by the flush the change brings. Unit, milliseconds, no data.
func TestR_VULN_020_ANewEpochOrConfigurationRevisionComputesTheAnonymousAnswerAgain(t *testing.T) {
	s, ep, reg, compute, calls := anonymousService(t)
	read(t, s, scopeOf(s, true, 7), compute)
	want := int32(1)
	for _, area := range []string{cluster.AreaVulnData, cluster.AreaRepoConfig, cluster.AreaClaims} {
		ep.bump(area)
		read(t, s, scopeOf(s, true, 7), compute)
		want++
		if got := calls.Load(); got != want {
			t.Fatalf("after a new epoch of %s: %d computations, want %d", area, got, want)
		}
		read(t, s, scopeOf(s, true, 7), compute)
		if got := calls.Load(); got != want {
			t.Fatalf("the answer of the new epoch of %s is not kept: %d computations, want %d", area, got, want)
		}
		reg.ApplyChange(area, 1, nil)
		read(t, s, scopeOf(s, true, 7), compute)
		want++
		if got := calls.Load(); got != want {
			t.Fatalf("a change of %s did not flush the cache: %d computations, want %d", area, got, want)
		}
	}
}

// R-VULN-020, R-VULN-019, Q-VULN-302: a signed-in caller is never answered from the cache, neither before nor after an anonymous caller
// filled it with the same holders, and fills nothing an anonymous caller reads. Unit, milliseconds, no data.
func TestR_VULN_020_ASignedInCallerIsNeverAnsweredFromTheAnonymousCache(t *testing.T) {
	s, _, _, compute, calls := anonymousService(t)
	read(t, s, scopeOf(s, false, 7), compute)
	read(t, s, scopeOf(s, true, 7), compute)
	if got := calls.Load(); got != 2 {
		t.Fatalf("an anonymous read after a signed-in one: %d computations, want 2", got)
	}
	read(t, s, scopeOf(s, false, 7), compute)
	read(t, s, scopeOf(s, false, 7), compute)
	if got := calls.Load(); got != 4 {
		t.Fatalf("signed-in reads after an anonymous one: %d computations, want 4", got)
	}
}

// R-API-087, Q-VULN-302: the read of a status badge's states, whose pictures are kept until the next change, is computed now, never
// taken from the anonymous answer cache. Unit, milliseconds, no data.
func TestR_API_087_ABadgesReadOfAVersionIsNeverAnsweredFromTheAnonymousCache(t *testing.T) {
	s, _, _, compute, calls := anonymousService(t)
	read(t, s, scopeOf(s, true, 7), compute)
	readVia(t, s, scopeOf(s, true, 7), false, compute)
	readVia(t, s, scopeOf(s, true, 7), false, compute)
	if got := calls.Load(); got != 3 {
		t.Fatalf("two reads of a badge after an anonymous visitor's: %d computations, want 3", got)
	}
}

// R-VULN-020, Q-VULN-302: anonymous callers who ask for a version while its answer is being computed wait for that computation instead
// of each running the statements. Unit, milliseconds, no data.
func TestR_VULN_020_ConcurrentAnonymousReadsJoinOneComputation(t *testing.T) {
	s, _, _, compute, calls := anonymousService(t)
	release := make(chan struct{})
	slow := func(ctx context.Context, sc Scope, format, name, version string) ([]RepositoryVersion, bool, error) {
		<-release
		return compute(ctx, sc, format, name, version)
	}
	const joiners = 8
	var wg sync.WaitGroup
	for range joiners + 1 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			read(t, s, scopeOf(s, true, 7), slow)
		}()
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		s.anon.mu.Lock()
		waiting := 0
		for _, f := range s.anon.flights {
			waiting = f.waiters
		}
		s.anon.mu.Unlock()
		if waiting == joiners {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d callers joined the computation, want %d", waiting, joiners)
		}
		time.Sleep(time.Millisecond)
	}
	close(release)
	wg.Wait()
	if got := calls.Load(); got != 1 {
		t.Fatalf("%d concurrent anonymous reads computed %d times, want 1", joiners+1, got)
	}
}
