//go:build integration

package proxy

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/proxy/proxytest"
	"github.com/guided-traffic/quader/internal/sysstate"
)

// TestR_OPS_047_TheFlushReachesEveryReplica is the installation-wide cache flush across two replicas: a cached miss is gone on both, each
// counted its flush, and the miss's key is still in Valkey. About a second, payloads of bytes.
func TestR_OPS_047_TheFlushReachesEveryReplica(t *testing.T) {
	const path = "pkg/flushed"
	e := newEnv(t)
	up := e.upstream()
	rem := e.remote("flush", up)
	a, b := e.newReplica("a", replicaOpts{invalidations: true}), e.newReplica("b", replicaOpts{invalidations: true})
	for _, r := range []*replica{a, b} {
		r.changes.AddListener(sysstate.NewFlushListener(r.caches))
	}
	for _, r := range []*replica{a, b} {
		if s := r.metadata(rem, path); s.status != 404 {
			t.Fatalf("%s before the package exists: %d %q", r.name, s.status, s.cacheStatus())
		}
	}
	up.Set("/"+path, proxytest.Route{Body: []byte(`{"flushed":true}`), Type: "application/json"})
	for _, r := range []*replica{a, b} {
		if s := r.metadata(rem, path); s.status != 404 || s.cacheStatus() != "quader; hit; detail=negative" {
			t.Fatalf("%s holds no miss: %d %q", r.name, s.status, s.cacheStatus())
		}
	}

	flush, err := sysstate.NewCacheFlush(sysstate.CacheFlushOptions{Runner: a.db, Notifier: a.changes, Negatives: a.invSvc, Recorder: a.rec})
	if err != nil {
		t.Fatal(err)
	}
	res, err := flush.Flush(context.Background(), sysstate.Caller{}, sysstate.FlushRequest{InProcess: true, Negative: true})
	if err != nil || !res.InProcess || res.NegativeRepositories < 1 {
		t.Fatalf("%+v %v", res, err)
	}
	if got := a.metric("quader_cache_flushes_total", "reason", cache.ReasonAdmin); got < 1 {
		t.Fatalf("the writing replica had not flushed when the call returned: %v", got)
	}
	waitFor(t, "the flush on the other replica", 5*time.Second, func() bool {
		return b.metric("quader_cache_flushes_total", "reason", cache.ReasonAdmin) >= 1 &&
			!b.inv.NegativeValid(rem.ID(), path, time.Now().Add(-time.Second))
	})
	if _, ok := getKey(t, e.valkeyAdmin(a), e.negativeKey(rem, path, "")); !ok {
		t.Fatal("the flush deleted the miss's key in Valkey")
	}
	for _, r := range []*replica{a, b} {
		waitFor(t, r.name+"'s reload of the invalidations", 5*time.Second, func() bool {
			return !r.inv.NegativeValid(rem.ID(), path, time.Now().Add(-time.Second))
		})
		if s := r.metadata(rem, path); s.status != 200 {
			t.Fatalf("%s after the flush: %d %q", r.name, s.status, s.cacheStatus())
		}
	}
	want := fmt.Sprintf(`{"inProcess":true,"negativeRepositories":%d}`, res.NegativeRepositories)
	if evs := a.rec.ofType(audit.EventCachesFlushed); len(evs) != 1 || string(evs[0].Details) != want {
		t.Fatalf("events %+v, want one with %s", evs, want)
	}
}
