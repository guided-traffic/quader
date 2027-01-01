//go:build integration

package proxy

import (
	"context"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/proxy/invalidation"
	"github.com/guided-traffic/quader/internal/proxy/proxytest"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_REPO_011_AnAnswerToTheSettingsBeforeAChangeIsNotStored (Q-REPO-192540): the stub answers after the repository's credential was
// changed, which raises its configuration version and invalidates all it stores. For an adapter whose documents the shadowing check reads
// names from, a document, a 304 and a 404 count for nothing: the client gets 503 with Retry-After, or the stored copy where the remote may
// serve stale ones, and no document is current. The next request, with the changed settings, stores the document. A change without an
// invalidation, such as a description's, an invalidation of the settings in force and an adapter that is not bound refuse nothing.
// Integration, area proxy, about 1 s: documents of 5 bytes.
func TestR_REPO_011_AnAnswerToTheSettingsBeforeAChangeIsNotStored(t *testing.T) {
	e := newEnv(t)
	up := e.upstream()
	r := e.newReplica("a", replicaOpts{invalidations: true})
	ctx := context.Background()
	const saved, cleared = 1, 2
	change := func(rem proxy.Remote, what int) {
		if what&saved != 0 {
			e.exec("UPDATE repositories SET config_version = config_version + 1 WHERE key = $1", rem.Repo.Name.Key)
		}
		if what&cleared != 0 {
			if _, err := r.invSvc.Invalidate(ctx, repository.Caller{}, rem.Repo, "", invalidation.ScopeAll); err != nil {
				t.Error(err)
			}
		}
	}
	for name, c := range map[string]struct {
		free            bool // the adapter is not bound
		held            bool // a copy past its period is stored
		maxStale        int  // 0: no bound
		answer, change  int
		status          int
		current, absent bool // after the request
	}{
		"document":            {answer: 200, change: saved | cleared, status: 503, absent: true},
		"document-held":       {held: true, maxStale: 1, answer: 200, change: saved | cleared, status: 503},
		"document-stale":      {held: true, answer: 200, change: saved | cleared, status: 200},
		"confirmed":           {held: true, maxStale: 1, answer: 304, change: saved | cleared, status: 503},
		"confirmed-stale":     {held: true, answer: 304, change: saved | cleared, status: 200},
		"missing":             {answer: 404, change: saved | cleared, status: 503, absent: true},
		"missing-held":        {held: true, maxStale: 1, answer: 404, change: saved | cleared, status: 503},
		"description":         {answer: 200, change: saved, status: 200, current: true},
		"description-missing": {answer: 404, change: saved, status: 404, absent: true},
		"free":                {free: true, answer: 200, change: saved | cleared, status: 200, current: true},
	} {
		t.Run(name, func(t *testing.T) {
			e, r := e.at(t), r.at(t)
			rem := e.remote(name, up, func(s *repository.RemoteSettings) { s.Cache.MaxStaleSeconds = c.maxStale })
			path := name + "/index"
			bound := func(rq *proxy.Request) { rq.Adapter = &proxytest.Adapter{Bound: !c.free} }
			names := proxytest.Route{Body: []byte("names"), Type: "application/json", ETag: `"v1"`}
			if c.held {
				up.Set("/"+path, names)
				if s := r.metadata(rem, path, bound); s.status != http.StatusOK {
					t.Fatalf("the fill: %d %s", s.status, s.body)
				}
				e.exec("UPDATE remote_cache_entries SET expires_at = now() - interval '1 minute', validated_at = now() - interval '2 minutes' WHERE path = $1", path)
			}
			up.Set("/"+path, proxytest.Route{Handler: func(w http.ResponseWriter, _ *http.Request) {
				change(rem, c.change)
				w.Header().Set("ETag", `"v1"`)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(c.answer)
				if c.answer == http.StatusOK {
					_, _ = w.Write([]byte("names"))
				}
			}})
			s := r.metadata(rem, path, bound)
			if s.status != c.status || s.status == http.StatusServiceUnavailable && s.header.Get("Retry-After") != "1" {
				t.Errorf("%d with Retry-After %q, want %d", s.status, s.header.Get("Retry-After"), c.status)
			}
			state := func(rem proxy.Remote) proxy.DocumentState {
				st, err := r.engine.DocumentStates(ctx, rem, []string{path})
				if err != nil {
					t.Fatal(err)
				}
				return st[path]
			}
			if n := e.number("SELECT count(*) FROM remote_cache_entries WHERE path = $1 AND expires_at > now()", path); (n == 1) != c.current {
				t.Errorf("%d documents within their period, want one: %t", n, c.current)
			}
			if n := e.number("SELECT count(*) FROM remote_cache_entries WHERE path = $1 AND upstream_gone_at IS NULL", path); (n == 0) != c.absent {
				t.Errorf("%d documents the upstream has, want none: %t", n, c.absent)
			}
			if c.change&cleared == 0 || c.free {
				return
			}
			up.Set("/"+path, names)
			after := e.lookup(name)
			if s := r.metadata(after, path, bound); s.status != http.StatusOK {
				t.Errorf("the next request: %d %s, want the document", s.status, s.body)
			}
			if n := e.number("SELECT count(*) FROM remote_cache_entries WHERE path = $1 AND expires_at > now()", path); n != 1 || !state(after).Stored {
				t.Errorf("%d documents within their period after it, want one", n)
			}
		})
	}

	t.Run("an invalidation of the settings in force", func(t *testing.T) {
		e, r := e.at(t), r.at(t)
		const name, path = "in-force", "in-force/index"
		change(e.remote(name, up), saved|cleared)
		rem := e.lookup(name)
		up.Set("/"+path, proxytest.Route{Handler: func(w http.ResponseWriter, _ *http.Request) {
			change(rem, cleared)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte("names"))
		}})
		if s := r.metadata(rem, path, func(rq *proxy.Request) { rq.Adapter = &proxytest.Adapter{Bound: true} }); s.status != http.StatusOK {
			t.Errorf("%d %s, want the document", s.status, s.body)
		}
	})
}
