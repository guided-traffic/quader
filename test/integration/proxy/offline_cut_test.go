//go:build integration

package proxy

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/proxy/offline"
	"github.com/guided-traffic/quader/internal/proxy/proxytest"
)

// TestR_REPO_031_TheSwitchCutsAFetchRunningOnAnotherReplica (Q-REPO-606): replica b fetches an artifact of which the stub sends
// the first KiB and holds the rest; the administrator turns the global offline switch on through replica a. b reads the change within
// its poll (200 ms here), its fetch, which nothing else can end, ends there and stores nothing, its client gets 404 not_cached_offline,
// and nothing asks the stub again. Integration, area proxy, about 1 s: one artifact of 24 KiB, of which one is sent before the cut.
func TestR_REPO_031_TheSwitchCutsAFetchRunningOnAnotherReplica(t *testing.T) {
	e := newEnv(t)
	up := e.upstream()
	const path = "pkg/held/-/held-1.tgz"
	body := proxytest.Body("held", 24<<10)
	up.Set("/"+path, proxytest.Route{Handler: func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		_, _ = w.Write(body[:1<<10])
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}})
	rem := e.remote("cut", up, patientUpstream)
	received := &receivedBytes{}
	a := e.newReplica("a", replicaOpts{offline: true})
	b := e.newReplica("b", replicaOpts{offline: true, downloads: received})

	answer := make(chan served, 1)
	go func() { answer <- b.artifact(rem, path) }()
	waitFor(t, "the first KiB of b's fetch", slotsBound, func() bool { return received.n.Load() == 1<<10 })
	if _, err := a.offline.Set(context.Background(), audit.Actor{Kind: "user", Name: "ops"}, audit.Source{},
		offline.Input{Enabled: true, Reason: "upstream incident", Revision: errs.AnyRevision}); err != nil {
		t.Fatalf("switching on through a: %v", err)
	}
	on := time.Now()
	s := next(t, "the end of b's fetch", answer)
	if took := time.Since(on); took > 2*time.Second {
		t.Fatalf("b's fetch ended %v after the switch; every replica follows it within 2 s (R-REPO-031)", took)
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
