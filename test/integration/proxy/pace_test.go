//go:build integration

package proxy

import (
	"bytes"
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/proxy/proxytest"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_REPO_3270_ThePacedRemotesOfAHostShareItsTurns: two remotes of one upstream on two replicas take the turns of one pace in Valkey.
// At 4 a minute two requests start at once and the next 30 s later, so every request after the second meets no turn: a stored document
// past its period is served at once, a file nobody stored is refused with the time to wait, and a pass sends nothing.
func TestR_REPO_3270_ThePacedRemotesOfAHostShareItsTurns(t *testing.T) {
	e := newEnv(t)
	up := e.upstream()
	doc := []byte(`{"name":"paced"}`)
	up.Set("/pkg/paced", proxytest.Route{Body: doc, Type: "application/json", ETag: `"p1"`})
	for _, f := range []string{"1", "2", "3"} {
		up.Set("/pkg/paced/-/paced-"+f+".tgz", proxytest.Route{Body: []byte("file " + f), Type: "application/octet-stream"})
	}
	four := 4
	paced := func(s *repository.RemoteSettings) {
		s.Limits.MaxUpstreamRequestsPerMinute = &four
		s.Cache.MetadataTTLSeconds = 0 // a stored document is always past its period
	}
	one, two := e.remote("paced-one", up, paced), e.remote("paced-two", up, paced)
	short := replicaOpts{proxy: func(p *config.Proxy) { p.QueueTimeoutSeconds = 1 }}
	a, b := e.newReplica("a", short), e.newReplica("b", short)

	if s := a.metadata(one, "pkg/paced"); s.status != 200 {
		t.Fatalf("the first request: %d %s", s.status, s.body)
	}
	if s := b.artifact(two, "pkg/paced/-/paced-1.tgz"); s.status != 200 {
		t.Fatalf("the second request, of the other remote on the other replica: %d %s", s.status, s.body)
	}
	for _, c := range []struct {
		r    *replica
		rem  proxy.Remote
		file string
	}{{a, one, "pkg/paced/-/paced-2.tgz"}, {b, two, "pkg/paced/-/paced-3.tgz"}} {
		s := c.r.artifact(c.rem, c.file)
		after, _ := strconv.Atoi(s.header.Get("Retry-After"))
		if s.status != 503 || !strings.Contains(string(s.body), "upstream_paced") || after < 2 || after > 30 {
			t.Errorf("%s without a turn: %d, Retry-After %q, %s", c.file, s.status, s.header.Get("Retry-After"), s.body)
		}
	}
	if s := a.metadata(one, "pkg/paced"); s.status != 200 || !bytes.Equal(s.body, doc) || s.cacheStatus() != "quader; hit; detail=stale-pace" {
		t.Errorf("the stored document: %d %q", s.status, s.cacheStatus())
	}
	if s := b.artifact(two, "pkg/paced/-/paced-1.tgz"); s.status != 200 {
		t.Errorf("the stored file: %d %s", s.status, s.body)
	}
	_, err := a.fill(one, "pkg/paced/-/paced-2.tgz", 2)
	var w *proxy.BackgroundWait
	if !errors.As(err, &w) || w.Reason != proxy.WaitPace {
		t.Errorf("a pass's file: %v, want a wait for the pace", err)
	}
	u, _ := url.Parse(up.URL + "/pkg/paced")
	if _, err := b.engine.Get(context.Background(), proxy.Get{Remote: two, URL: u, Ceiling: 2, JobID: "job-1"}); !errors.As(err, &w) || w.Reason != proxy.WaitPace {
		t.Errorf("a pass's discovery: %v, want a wait for the pace", err)
	}
	if n := up.Total(); n != 2 {
		t.Errorf("the upstream saw %d requests, want 2", n)
	}
	if n := e.number("SELECT count(*) FROM remote_upstream_state WHERE consecutive_failures > 0 OR open_until IS NOT NULL"); n != 0 {
		t.Error("a refusal of the pace moved the circuit")
	}
	if n := a.metric("quader_remote_paced_requests_total", "repo", "paced-one", "outcome", "stale"); n != 1 {
		t.Errorf("%v requests counted as served stale for the pace, want 1", n)
	}
}
