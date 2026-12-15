//go:build integration

package proxy

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/proxy/offline"
	"github.com/guided-traffic/quader/internal/proxy/proxytest"
)

// TestR_REPO_031_TheSwitchCutsAFetchRunningOnAnotherReplica (Q-REPO-606): replica b fetches an artifact the stub trickles out, 1 KiB
// every 100 ms; the administrator turns the global offline switch on through replica a. b reads the change within its poll (200 ms
// here), its fetch ends there and stores nothing, its client gets 404 not_cached_offline, and nothing asks the stub again. Integration,
// area proxy, about 1 s: one artifact of 24 KiB, of which a few KiB are sent before the cut.
func TestR_REPO_031_TheSwitchCutsAFetchRunningOnAnotherReplica(t *testing.T) {
	e := newEnv(t)
	up := e.upstream()
	const path = "pkg/held/-/held-1.tgz"
	up.Set("/"+path, proxytest.Route{Body: proxytest.Body("held", 24<<10), Type: "application/octet-stream", Chunk: 1 << 10, ChunkDelay: 100 * time.Millisecond})
	rem := e.remote("cut", up)
	a := e.newReplica("a", replicaOpts{offline: true})
	b := e.newReplica("b", replicaOpts{offline: true})

	answer := make(chan served, 1)
	go func() { answer <- b.artifact(rem, path) }()
	waitFor(t, "b's fetch", 2*time.Second, func() bool { return up.Count("GET", "/"+path) == 1 })
	time.Sleep(150 * time.Millisecond) // the first KiBs are on their way
	if _, err := a.offline.Set(context.Background(), audit.Actor{Kind: "user", Name: "ops"}, audit.Source{},
		offline.Input{Enabled: true, Reason: "upstream incident", Revision: errs.AnyRevision}); err != nil {
		t.Fatalf("switching on through a: %v", err)
	}
	on := time.Now()
	var s served
	select {
	case s = <-answer:
	case <-time.After(5 * time.Second):
		t.Fatal("b's fetch did not end")
	}
	// The whole transfer takes 2.4 s; b's poll and a margin are well below it.
	if took := time.Since(on); took > time.Second {
		t.Fatalf("b's fetch ended %v after the switch, want within its poll", took)
	}
	if s.status != 404 || !strings.Contains(string(s.body), "not_cached_offline") {
		t.Fatalf("b's client: %d %s, want 404 not_cached_offline", s.status, s.body)
	}
	if n := e.number("SELECT count(*) FROM remote_cache_entries WHERE path = $1", path); n != 0 {
		t.Fatalf("%d cache entries of the cut fetch", n)
	}
	if n := e.number("SELECT count(*) FROM items WHERE path = $1", path); n != 0 {
		t.Fatalf("%d items of the cut fetch", n)
	}
	if s := a.artifact(rem, path); s.status != 404 || up.Count("GET", "/"+path) != 1 {
		t.Fatalf("a after the switch: %d, %d upstream requests; want 404 and the cut one alone", s.status, up.Count("GET", "/"+path))
	}
}
