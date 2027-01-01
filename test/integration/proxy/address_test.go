//go:build integration

package proxy

import (
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/proxy/proxytest"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_REPO_048_AnAnswerOfAnAddressTheRepositoryLeftIsNotStored (Q-REPO-85600): the stub answers a document after the repository's
// address was changed. For an adapter bound to the address the fill stores nothing, and the 304 of a revalidation renews nothing; the
// client gets 503 with Retry-After, also where the remote may serve stale copies. A fill whose address stands, and one of an adapter that
// is not bound, are stored. Integration, area proxy, about 1 s: documents of 5 bytes.
func TestR_REPO_048_AnAnswerOfAnAddressTheRepositoryLeftIsNotStored(t *testing.T) {
	e := newEnv(t)
	up := e.upstream()
	r := e.newReplica("a", replicaOpts{})
	stored := func(path string) int64 {
		t.Helper()
		return e.number("SELECT count(*) FROM remote_cache_entries WHERE path = $1 AND expires_at > now()", path)
	}
	// answers serves the document at path, after the repository of the key moved when move is set.
	answers := func(path, key string, move bool) {
		up.Set("/"+path, proxytest.Route{Handler: func(w http.ResponseWriter, rq *http.Request) {
			if move {
				e.exec(`UPDATE repositories SET config = jsonb_set(config, '{remote,url}', '"https://moved.example.com/"') WHERE key = $1`, key)
			}
			w.Header().Set("ETag", `"v1"`)
			w.Header().Set("Content-Type", "application/json")
			if rq.Header.Get("If-None-Match") != "" {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			_, _ = w.Write([]byte("names"))
		}})
	}
	bound := func(on bool) func(*proxy.Request) {
		return func(rq *proxy.Request) { rq.Adapter = &proxytest.Adapter{Bound: on} }
	}
	for name, c := range map[string]struct {
		bound, move bool
		status      int
		stored      int64
	}{
		"bound-moved": {bound: true, move: true, status: http.StatusServiceUnavailable},
		"bound-stays": {bound: true, status: http.StatusOK, stored: 1},
		"free-moved":  {move: true, status: http.StatusOK, stored: 1},
	} {
		rem, path := e.remote(name, up), name+"/index"
		answers(path, name, c.move)
		s := r.metadata(rem, path, bound(c.bound))
		if s.status != c.status || stored(path) != c.stored {
			t.Errorf("%s: %d %s with %d entries, want %d with %d", name, s.status, s.body, stored(path), c.status, c.stored)
		}
		if c.status != http.StatusOK && s.header.Get("Retry-After") != "1" {
			t.Errorf("%s: Retry-After %q, want 1", name, s.header.Get("Retry-After"))
		}
	}

	const key, path = "renewed", "renewed/index"
	rem := e.remote(key, up, func(s *repository.RemoteSettings) { s.Cache.MaxStaleSeconds = 3600 })
	answers(path, key, false)
	if s := r.metadata(rem, path, bound(true)); s.status != http.StatusOK || stored(path) != 1 {
		t.Fatalf("the fill: %d, %d entries", s.status, stored(path))
	}
	e.exec("UPDATE remote_cache_entries SET expires_at = now() - interval '1 minute', validated_at = now() - interval '2 minutes' WHERE path = $1", path)
	answers(path, key, true)
	if s := r.metadata(rem, path, bound(true)); s.status != http.StatusServiceUnavailable || stored(path) != 0 {
		t.Errorf("a revalidation the address before answered: %d with %d renewed entries, want 503 with none", s.status, stored(path))
	}
}

// TestR_REPO_028_A404CountsForTheAddressThatAnsweredIt (Q-REPO-85600): the stub has no document below old/ and one below new/, and the
// repository moves from the first address to the second. A 404 of the first is no answer for a request of the second, on the replica that
// remembered it, on another one that shares the negative entry, and where the request finds the fetch of the first still running. A 404 of
// an address the repository has left marks no stored document gone. No invalidation is written, so that only the address tells the
// answers apart. Integration, area proxy, about 1 s: documents of 5 bytes.
func TestR_REPO_028_A404CountsForTheAddressThatAnsweredIt(t *testing.T) {
	e := newEnv(t)
	up := e.upstream()
	a, b := e.newReplica("a", replicaOpts{}), e.newReplica("b", replicaOpts{})
	bound := func(rq *proxy.Request) { rq.Adapter = &proxytest.Adapter{Bound: true} }
	names := proxytest.Route{Body: []byte("names"), Type: "application/json"}
	move := func(e *env, key string) { // the update of the address alone, as a new version of the configuration
		e.exec(`UPDATE repositories SET config = jsonb_set(config, '{remote,url}', to_jsonb($2::text)), config_version = config_version + 1
			WHERE key = $1`, key, up.URL+"/new/")
	}
	remote := func(e *env, key string) proxy.Remote {
		return e.remote(key, up, func(s *repository.RemoteSettings) { s.URL = up.URL + "/old/" })
	}

	t.Run("a remembered 404", func(t *testing.T) {
		e := e.at(t)
		before := remote(e, "remembered")
		asked := map[string]*replica{"here/index": a, "there/index": b}
		for path := range asked {
			up.Set("/new/"+path, names)
			if s := a.metadata(before, path, bound); s.status != http.StatusNotFound {
				t.Fatalf("%s at the first address: %d", path, s.status)
			}
		}
		move(e, "remembered")
		for path, r := range asked {
			if s := r.metadata(e.lookup("remembered"), path, bound); s.status != http.StatusOK || string(s.body) != "names" {
				t.Errorf("%s at the second address: %d %s, want its document", path, s.status, s.header.Get("Cache-Status"))
			}
		}
	})

	t.Run("a 404 on its way", func(t *testing.T) {
		e := e.at(t)
		const path = "way/index"
		before := remote(e, "way")
		asked, answer := make(chan struct{}), make(chan struct{})
		up.Set("/old/"+path, proxytest.Route{Handler: func(w http.ResponseWriter, r *http.Request) {
			close(asked)
			<-answer
			http.NotFound(w, r)
		}})
		up.Set("/new/"+path, names)
		first, second := make(chan served, 1), make(chan served, 1)
		go func() { first <- a.metadata(before, path, bound) }()
		<-asked
		move(e, "way")
		after := e.lookup("way")
		go func() { second <- a.metadata(after, path, bound) }()
		var got served
		select {
		case got = <-second:
			close(answer)
		case <-time.After(3 * time.Second): // it waits for the first address's answer
			close(answer)
			got = <-second
		}
		<-first
		if got.status != http.StatusOK {
			t.Errorf("a request of the second address beside the fetch of the first: %d, want its document", got.status)
		}
		if s := a.metadata(after, path, bound); s.status != http.StatusOK {
			t.Errorf("the next request of the second address: %d, want its document", s.status)
		}
	})

	t.Run("a 404 for a stored document", func(t *testing.T) {
		e := e.at(t)
		const path = "stored/index"
		before := remote(e, "stored")
		up.Set("/old/"+path, names)
		if s := a.metadata(before, path, bound); s.status != http.StatusOK {
			t.Fatalf("the fill: %d", s.status)
		}
		e.exec("UPDATE remote_cache_entries SET expires_at = now() - interval '1 minute', validated_at = now() - interval '2 minutes' WHERE path = $1", path)
		up.Set("/old/"+path, proxytest.Route{Handler: func(w http.ResponseWriter, r *http.Request) {
			move(e, "stored")
			http.NotFound(w, r)
		}})
		s := a.metadata(before, path, bound)
		if s.status != http.StatusServiceUnavailable || s.header.Get("Retry-After") != "1" {
			t.Errorf("the 404 of the address the repository left: %d, want 503 with Retry-After 1", s.status)
		}
		if n := e.number("SELECT count(*) FROM remote_cache_entries WHERE path = $1 AND upstream_gone_at IS NOT NULL", path); n != 0 {
			t.Error("the stored document is marked gone by an address the repository has left")
		}
	})
}
