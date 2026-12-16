//go:build integration

package api

import (
	"testing"
)

// TestR_OPS_047_CacheFlushOnTheRoleAPI is POST /api/v1/system/caches/flush through the production composition root of an `api` replica
// against PostgreSQL: an administrator's, refused to anyone else, one negative invalidation per remote repository and its event. That
// the flush reaches a second replica is TestR_OPS_047 of test/integration/proxy. About a second, no payload.
func TestR_OPS_047_CacheFlushOnTheRoleAPI(t *testing.T) {
	e := newEnv(t, false)
	e.stack.Repository("npmjs-flush", "remote", "npm", `{"remote":{"cacheFillAction":"read"}}`)
	e.stack.Repository("gen-flush", "local", "generic", "{}")
	val := e.stack.Validator()
	c := e.cluster(e.newNode("api-1", nodeOpts{role: "api"}))
	const path = "/api/v1/system/caches/flush"
	remotes := e.scalar(`SELECT count(*) FROM repositories WHERE class = 'remote' AND lifecycle = 'active'`)

	t.Run("R-OPS-047 only an administrator flushes", func(t *testing.T) {
		e := e.at(t)
		if a := send(t, c, "POST", path, nil); a.Status != 401 {
			t.Errorf("anonymous: %d %s", a.Status, a.Body)
		}
		if a := send(t, c, "POST", path, nil, e.alice.header()...); a.Status != 403 {
			t.Errorf("alice: %d %s", a.Status, a.Body)
		}
		if n := e.scalar(`SELECT count(*) FROM audit_event WHERE action = 'system.caches_flushed'`); n != 0 {
			t.Fatalf("a refused flush wrote %d events", n)
		}
	})

	t.Run("R-OPS-047 a request that drops nothing names both members", func(t *testing.T) {
		a := send(t, c, "POST", path, map[string]any{"inProcess": false, "negative": false}, e.admin.header()...)
		if a.Status != 422 {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
	})

	t.Run("R-OPS-047 a flush invalidates the misses of every remote repository and is audited", func(t *testing.T) {
		e := e.at(t)
		before := e.scalar(`SELECT count(*) FROM remote_cache_invalidations WHERE scope = 'negative' AND prefix = ''`)
		a := send(t, c, "POST", path, nil, e.admin.header()...)
		if a.Status != 200 || a.JSON(t)["inProcess"] != true || a.JSON(t)["negativeRepositories"] != float64(remotes) || remotes < 1 {
			t.Fatalf("%d %s, %d remote repositories", a.Status, a.Body, remotes)
		}
		if n := e.scalar(`SELECT count(*) FROM remote_cache_invalidations WHERE scope = 'negative' AND prefix = ''`); n != before+remotes {
			t.Errorf("%d rows of scope negative, want %d", n, before+remotes)
		}
		if got := e.stack.Text(`SELECT details::text FROM audit_event WHERE action = 'system.caches_flushed'`); got != `{"inProcess": true, "negativeRepositories": `+itoa(int(remotes))+`}` {
			t.Errorf("the event's details %s", got)
		}
	})

	// Every answer above was validated against api/openapi.yaml by the stack's validator.
	if missing := val.Uncovered("flushCaches"); len(missing) > 0 {
		t.Fatalf("operations not reached: %v", missing)
	}
}
