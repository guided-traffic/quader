//go:build integration

package valkey

import (
	"fmt"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_LIM_017_AFlushOfAThousandEndedDownloadsIsOneRoundTrip: the flush of a replica that ended a thousand downloads in
// an interval drops their thousand leases in its one batch; a batch was bounded to 255 operations, and the flush of a
// busy replica failed and left every lease in Valkey for its full minute (R-LIM-017, R-LIM-024). A take under a name the
// set holds is no further place.
func TestR_LIM_017_AFlushOfAThousandEndedDownloadsIsOneRoundTrip(t *testing.T) {
	c := newClient(t, stackConfig(t, 2*time.Second))
	waitAvailable(t, c)
	counters := kv.NewLimitCounters(c.Valkey)
	bucket := kv.LimitBucket("it:" + randHex(6))
	now := time.Now()
	var take, drop kv.LimitBatch
	for i := range 1000 {
		member := fmt.Sprintf("r1:%d", i)
		take.Add(kv.LimitOp{Kind: kv.OpLeaseTake, Bucket: bucket, Member: member, Until: now.Add(time.Minute), Now: now, TTL: 2 * time.Minute})
		drop.Add(kv.LimitOp{Kind: kv.OpLeaseDrop, Bucket: bucket, Member: member, TTL: 2 * time.Minute})
	}
	res, err := counters.Run(t.Context(), &take)
	if err != nil || res[999].Count != 1000 {
		t.Fatalf("a batch of 1,000 lease takes: %v, the last counted %v", err, res)
	}
	// A take under a name the set holds counts no place more: a download takes over the lease of one that ended (Q-LIM-316).
	if res, err = counters.Run(t.Context(), &kv.LimitBatch{Ops: take.Ops[:1]}); err != nil || res[0].Count != 1000 {
		t.Fatalf("a second take under the first name: %v, counted %v, want 1,000", err, res)
	}
	if _, err := counters.Run(t.Context(), &drop); err != nil {
		t.Fatalf("a batch of 1,000 lease drops: %v", err)
	}
	var count kv.LimitBatch
	count.Add(kv.LimitOp{Kind: kv.OpLeaseCount, Bucket: bucket, Now: now, TTL: 2 * time.Minute})
	if res, err := counters.Run(t.Context(), &count); err != nil || res[0].Count != 0 {
		t.Fatalf("leases after the drops: %v %v", res, err)
	}
}

// TestR_LIM_017_TheTakeLoadsItsScriptAgainAfterTheServerLostIt: a primary that lost its script cache (a restart, a
// failover) answers the take NOSCRIPT; the take is sent once more with the script's body, counts once, and the next one
// finds the script again (R-LIM-017, R-ARCH-034).
func TestR_LIM_017_TheTakeLoadsItsScriptAgainAfterTheServerLostIt(t *testing.T) {
	c := newClient(t, stackConfig(t, 2*time.Second))
	waitAvailable(t, c)
	v := testenv.ValkeyConfig(t)
	admin := adminAt(t, v, sentinelPrimary(t.Context(), t, v))
	if err := admin.Do(t.Context(), admin.B().ScriptFlush().Build()).Error(); err != nil {
		t.Fatalf("SCRIPT FLUSH: %v", err)
	}
	ls, err := kv.NewLimiterSet(kv.LimiterOptions{Valkey: c.Valkey})
	if err != nil {
		t.Fatal(err)
	}
	l := ls.NewLimiter("it.take_"+randHex(4), kv.ScopeCluster, 1, 2)
	for i, want := range []bool{true, true, false} {
		if v := l.Take(t.Context(), "a"); v.Allowed != want || v.Mode != kv.ModeCluster {
			t.Fatalf("take %d after the script cache was flushed: %+v, want allowed %v in the cluster", i+1, v, want)
		}
	}
}

// TestR_LIM_017_AGiveBackTakesBackWhatATakeCountedAndAPeekAddsNothing: the script of the take, with the least-privilege ACL of the
// stack, checks a window that is only peeked without adding to it, and the give-back takes an admitted take's units back from its
// window, never below 0: step 9a's uncached bytes and an upstream request a parallel lease refused (R-LIM-022), an endpoint's class
// after stage 7 refused (R-EP-015). Milliseconds.
func TestR_LIM_017_AGiveBackTakesBackWhatATakeCountedAndAPeekAddsNothing(t *testing.T) {
	c := newClient(t, stackConfig(t, 2*time.Second))
	waitAvailable(t, c)
	counters := kv.NewLimitCounters(c.Valkey)
	idx, el := kv.WindowIndex(time.Now(), time.Hour)
	bucket := kv.LimitBucket("it:" + randHex(6))
	up := kv.WindowTake{Figure: "up", Bucket: bucket, Window: time.Hour, Index: idx, Elapsed: el, Limit: 1}
	bytes := kv.WindowTake{Figure: "uh", Bucket: bucket, Window: time.Hour, Index: idx, Elapsed: el, Limit: 1, Peek: true}
	run := func(kind kv.LimitOpKind) kv.LimitResult {
		t.Helper()
		var b kv.LimitBatch
		b.Add(kv.LimitOp{Kind: kind, Windows: []kv.WindowTake{up, bytes}, N: 1})
		res, err := counters.Run(t.Context(), &b)
		if err != nil {
			t.Fatalf("%v: %v", kind, err)
		}
		return res[0]
	}
	if r := run(kv.OpTake); !r.Admitted || r.Windows[1].Cur != 0 {
		t.Fatalf("the first take: %+v", r)
	}
	if r := run(kv.OpTake); r.Admitted || r.Windows[0].Cur != 1 || r.Windows[1].Cur != 0 {
		t.Fatalf("a take beyond the upstream figure, the peeked window untouched: %+v", r)
	}
	run(kv.OpGiveBack)
	run(kv.OpGiveBack) // never below 0
	if r := run(kv.OpTake); !r.Admitted || r.Windows[0].Cur != 0 {
		t.Fatalf("the take after the give-back: %+v", r)
	}

	ls, err := kv.NewLimiterSet(kv.LimiterOptions{Valkey: c.Valkey})
	if err != nil {
		t.Fatal(err)
	}
	l := ls.NewLimiter("it.give_back_"+randHex(4), kv.ScopeCluster, 1, 1)
	v := l.Take(t.Context(), "a")
	if !v.Allowed || v.Mode != kv.ModeCluster || l.Take(t.Context(), "a").Allowed {
		t.Fatalf("a limiter's burst of one: %+v", v)
	}
	l.GiveBack(t.Context(), v)
	if v := l.Take(t.Context(), "a"); !v.Allowed {
		t.Fatalf("the take after the limiter gave its unit back: %+v", v)
	}
}

// TestR_BAS_016_ABatchIsChargedItsEventsInValkey: TakeNAt counts n units in one take, with the least-privilege ACL of
// the stack, against the shared window, so two replicas of the main installation together admit a registration's events
// up to the burst and refuse the batch that does not fit, with a Retry-After (R-ARCH-030, R-ARCH-034, Q-BAS-117).
func TestR_BAS_016_ABatchIsChargedItsEventsInValkey(t *testing.T) {
	ks := randHex(8)
	a, b := newClientIn(t, stackConfig(t, 2*time.Second), ks), newClientIn(t, stackConfig(t, 2*time.Second), ks)
	waitAvailable(t, a)
	waitAvailable(t, b)
	limiter := func(c *client) *kv.Limiter {
		ls, err := kv.NewLimiterSet(kv.LimiterOptions{Valkey: c.Valkey, LiveReplicas: func() int { return 2 }})
		if err != nil {
			t.Fatal(err)
		}
		return ls.NewLimiter("bastion.download_events", kv.ScopeCluster, 2, 20)
	}
	la, lb := limiter(a), limiter(b)
	bucket := "bastion:" + randHex(6)
	if v := la.TakeNAt(t.Context(), bucket, 10, time.Time{}); !v.Allowed || v.Mode != kv.ModeCluster {
		t.Fatalf("the first batch on one replica: %+v", v)
	}
	if v := lb.TakeNAt(t.Context(), bucket, 10, time.Time{}); !v.Allowed || v.Mode != kv.ModeCluster || v.Remaining > 0 {
		t.Fatalf("the second batch on the other replica: %+v", v)
	}
	v := la.TakeNAt(t.Context(), bucket, 10, time.Time{})
	if v.Allowed || v.Mode != kv.ModeCluster || v.RetryAfter < time.Second {
		t.Fatalf("a third batch: %+v", v)
	}
	if v := lb.TakeNAt(t.Context(), "bastion:"+randHex(6), 10, time.Time{}); !v.Allowed {
		t.Fatalf("another registration: %+v", v)
	}
}
