//go:build integration

package proxy

import (
	"bytes"
	"context"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/proxy/proxytest"
)

// lateItems answers the first lookup of an item with a miss, as a statement that ran before a concurrent fill committed does.
type lateItems struct {
	proxy.ItemStore
	missed atomic.Bool
}

func (l *lateItems) Live(ctx context.Context, repo items.RepoRef, path string) (items.Item, bool, error) {
	if l.missed.CompareAndSwap(false, true) {
		return items.Item{}, false, nil
	}
	return l.ItemStore.Live(ctx, repo, path)
}

// R-REPO-026, R-ARCH-027: a request whose item lookup ran just before a fill on another replica committed finds the cache entry
// afterwards. The item and the entry of a fill become visible together, so the request reads the item again and serves it; it is
// never answered with the 404 of an entry without its item, which would fail every client that raced a fill.
func TestHitRace_ALookupBeforeACommitAndAnEntryAfterItIsServed(t *testing.T) {
	e := newEnv(t)
	const path = "pkg/-/pkg-1.0.0.tgz"
	tarball := bytes.Repeat([]byte("x"), 4096)
	up := e.upstream()
	up.Set("/"+path, proxytest.Route{Body: tarball, Type: "application/octet-stream"})
	rem := e.remote("hit-race", up)
	a := e.newReplica("a", replicaOpts{})
	if s := a.artifact(rem, path); s.status != 200 {
		t.Fatalf("fill: %d (%v)", s.status, s.err)
	}
	late := &lateItems{}
	b := e.newReplica("b", replicaOpts{items: func(s proxy.ItemStore) proxy.ItemStore { late.ItemStore = s; return late }})
	s := b.artifact(rem, path)
	if !late.missed.Load() {
		t.Fatal("the late lookup was not exercised")
	}
	if s.status != 200 || !bytes.Equal(s.body, tarball) {
		t.Fatalf("the request that read the item before the commit: %d (%v)", s.status, s.err)
	}
	if n := up.Count("GET", "/"+path); n != 1 {
		t.Errorf("the upstream saw %d GETs, want 1", n)
	}
}

// filledMeanwhile runs meanwhile once when the engine asks whether the caller may fill: after the request's lookup, before it enters a
// flight.
type filledMeanwhile struct {
	*proxytest.Populate
	once      sync.Once
	meanwhile func()
}

func (p *filledMeanwhile) May(ctx context.Context) bool {
	p.once.Do(p.meanwhile)
	return p.Populate.May(ctx)
}

// R-REPO-047, R-REPO-026: a request that leads a flight and finds the file stored at its second look, because another one stored it since
// its lookup, sent nothing upstream: its answer is a hit, for a file nobody had and for one whose stored copy was lost.
func TestR_REPO_047_ARequestThatFindsTheFileStoredWhenItsTurnComesIsAHit(t *testing.T) {
	e := newEnv(t)
	const path = "pkg/-/pkg-1.0.0.tgz"
	tarball := bytes.Repeat([]byte("x"), 4096)
	up := e.upstream()
	up.Set("/"+path, proxytest.Route{Body: tarball, Type: "application/octet-stream"})
	rem := e.remote("late-hit", up)
	a := e.newReplica("a", replicaOpts{})
	for i, what := range []string{"a file nobody had", "a file whose stored copy was lost"} {
		if i == 1 {
			e.loseObject(e.itemDigest("late-hit", path))
		}
		var other served
		s := a.artifact(rem, path, func(rq *proxy.Request) {
			rq.Populate = &filledMeanwhile{Populate: proxytest.Allowed(), meanwhile: func() { other = a.artifact(rem, path) }}
		})
		if other.status != 200 || other.cacheStatus() != "quader; fwd=uri-miss; fwd-status=200; stored" {
			t.Fatalf("%s: the request that fetched: %d %q (%v)", what, other.status, other.cacheStatus(), other.err)
		}
		if n := up.Count("GET", "/"+path); n != i+1 {
			t.Fatalf("%s: the upstream saw %d GETs, want %d", what, n, i+1)
		}
		if s.status != 200 || !bytes.Equal(s.body, tarball) || s.cacheStatus() != "quader; hit" {
			t.Errorf("%s: the request that sent nothing: %d %q (%v), want a hit", what, s.status, s.cacheStatus(), s.err)
		}
	}
}
