//go:build integration

package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/auth/token"
)

// The diagnostics of R-API-045 on the running replicas of TestReplicas: the lock list (R-OPS-026) and the log-level override
// (R-OPS-012). Integration tier, about 3 s on the replicas TestReplicas already started; bytes of JSON.

// testLockList holds R-OPS-026 on the replicas: the scheduler lease is listed once, granted, with the worker-capable replica that the
// registry names, its class lease and heldSince; no item names the web replica with class lease, and ?category= filters.
func testLockList(t *testing.T, web *replica) {
	type lock struct {
		Category, Key string
		Replica       *string
		Class         *string
		Pid           int
		Granted       bool
		HeldSince     *time.Time
		WaitStart     *time.Time
	}
	read := func(path string) []lock {
		code, _, body := web.getAdmin(t, path)
		if code != 200 {
			t.Fatalf("%s: %d %s", path, code, body)
		}
		var out struct {
			SnapshotAt time.Time
			Items      []lock
		}
		if err := json.Unmarshal([]byte(body), &out); err != nil || out.SnapshotAt.IsZero() {
			t.Fatalf("%s: %v %s", path, err, body)
		}
		return out.Items
	}
	holder := ""
	for _, it := range listReplicas(t, web) {
		for _, l := range it.Leases {
			if l.Name == "scheduler" {
				holder = it.Name
			}
		}
	}
	var sched []lock
	for _, it := range read("/api/v1/system/locks") {
		if it.Category == "lease" && it.Key == "scheduler" {
			sched = append(sched, it)
		}
		if it.Replica != nil && *it.Replica == "quader-web-it" && it.Class != nil && *it.Class == "lease" {
			t.Errorf("a lock names the web replica with class lease: %+v", it)
		}
	}
	if len(sched) != 1 || !sched[0].Granted || sched[0].Replica == nil || *sched[0].Replica != holder || *sched[0].Class != "lease" ||
		sched[0].Pid == 0 || sched[0].HeldSince == nil || sched[0].WaitStart != nil {
		t.Fatalf("the scheduler lease = %+v, want it once, granted, held by %s on a lease connection with heldSince", sched, holder)
	}
	for _, it := range read("/api/v1/system/locks?category=migration") {
		if it.Category != "migration" {
			t.Errorf("?category=migration lists %+v", it)
		}
	}
	if code, _, body := web.getAdmin(t, "/api/v1/system/locks?category=fetch"); code != 422 {
		t.Errorf("?category=fetch: %d %s", code, body)
	}
}

// testLogLevelOverride holds R-OPS-012 across replicas: an override set through the web replica is in force on the worker within
// cluster.epoch_poll_interval plus 1 s (its record says so), another replica's read shows it, a clear through the web replica ends it
// on the worker, and each change wrote system.log_levels_changed. The revert at the expiry is the unit test's (one minute is the
// shortest duration).
func testLogLevelOverride(t *testing.T, in *install, web, worker, all *replica) {
	writer := in.seedWriter(t)
	send := func(method, body string) (int, string) {
		req, _ := http.NewRequest(method, "http://"+web.client+"/api/v1/system/log-levels/override", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+writer)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := noKeepAlive.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	record := func(r *replica, msg string) bool {
		for _, rec := range jsonLines(r.logs.String()) {
			if rec["msg"] == msg && rec["component"] == "log-levels" {
				return true
			}
		}
		return false
	}
	before := scalarInt(t, in, `SELECT count(*) FROM audit_event WHERE action = 'system.log_levels_changed'`)

	if code, body := send(http.MethodPut, `{"levels":{"prxy":"debug"},"duration":"2m"}`); code != 422 || !strings.Contains(body, `"/levels/prxy"`) {
		t.Fatalf("an unknown component: %d %s", code, body)
	}
	code, body := send(http.MethodPut, `{"levels":{"proxy":"debug"},"duration":"2m"}`)
	var set struct {
		Levels           map[string]string
		ExpiresAt, SetAt time.Time
		SetBy            string
	}
	if err := json.Unmarshal([]byte(body), &set); code != 200 || err != nil || set.Levels["proxy"] != "debug" ||
		set.ExpiresAt.Sub(set.SetAt) != 2*time.Minute || set.SetBy != "srv-admin" {
		t.Fatalf("PUT: %d %s", code, body)
	}
	waitFor(t, "the override in force on the worker", 5*time.Second, func() bool { return record(worker, "log-level override in force") })
	code, _, got := all.getAdmin(t, "/api/v1/system/log-levels")
	if code != 200 || !strings.Contains(got, `"override":{`) || !strings.Contains(got, `"proxy":"debug"`) {
		t.Fatalf("GET through another replica: %d %s", code, got)
	}

	if code, body := send(http.MethodDelete, ""); code != 204 {
		t.Fatalf("DELETE: %d %s", code, body)
	}
	waitFor(t, "the override ended on the worker", 5*time.Second, func() bool { return record(worker, "log-level override ended; the configured levels apply") })
	if code, _, got := all.getAdmin(t, "/api/v1/system/log-levels"); code != 200 || !strings.Contains(got, `"override":null`) {
		t.Errorf("GET after the clear: %d %s", code, got)
	}
	if n := scalarInt(t, in, `SELECT count(*) FROM audit_event WHERE action = 'system.log_levels_changed'`); n != before+2 {
		t.Errorf("%d events system.log_levels_changed, want the set and the clear", n-before)
	}
}

// seedWriter writes a PAT scoped to settings:write for the installation's admin user, whom seedAdmin wrote before the first replica
// started; a new token needs no grant rebuild, because the principal and its role binding are unchanged.
func (in *install) seedWriter(t *testing.T) string {
	t.Helper()
	ctx := context.Background()
	raw, err := token.Generate(token.TypePAT)
	if err != nil {
		t.Fatal(err)
	}
	h := token.Hash(raw)
	if _, err := in.conn.Exec(ctx, `INSERT INTO api_token (id, type, secret_sha256, hint, principal_id, description, scope, created_via, expires_at)
		SELECT gen_random_uuid(), $1, $2, $3, p.id, 'test', $4::text::jsonb, 'admin-cli', now() + interval '1 day' FROM principal p WHERE p.name = 'srv-admin'`,
		string(token.TypePAT), h[:], token.Hint(raw), string(scope.Scope{Inherit: true, System: []string{"settings:write"}}.Marshal())); err != nil {
		t.Fatal(err)
	}
	return raw
}
