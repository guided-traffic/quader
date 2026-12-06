//go:build integration

package quota

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

const gib = int64(1) << 30

// capacityEnv is the environment of a replica whose one connection states capacity (storage.md R-STOR-050), on the stack's bucket.
func capacityEnv(t *testing.T, st *testenv.Stack, capacity string) string {
	t.Helper()
	var els []map[string]any
	if err := json.Unmarshal([]byte(testenv.ConnectionsJSON(t, st.Dir(), st.ObjectPrefix())), &els); err != nil {
		t.Fatal(err)
	}
	els[0]["capacity"] = capacity
	b, err := json.Marshal(els)
	if err != nil {
		t.Fatal(err)
	}
	return "QUADER_STORAGE_CONNECTIONS=" + string(b)
}

// TestR_STOR_029_TheCapacityGuard: the administrator's levels through the API (read-only rules, 422, the audit of a change), an
// upload refused at the refusal level with the system's members, the summary's member quota, and quota-watch's transitions of the
// guard, once each. The stored bytes are set on the folded total, so nothing larger than a few bytes is uploaded.
func TestR_STOR_029_TheCapacityGuard(t *testing.T) {
	st := testenv.NewStack(t, testenv.StackOptions{Name: "capacity"})
	dep, admin := st.User("dep"), st.User("root")
	st.Repository("raw", "local", "generic", "")
	st.Policy("deployers", []string{"read", "deploy"}, []string{"raw"}, dep)
	st.Bind("admin", admin)
	e := &env{t: t, st: st, tokDeploy: st.Token(dep, scope.Default()), tokAdm: st.Token(admin, scope.Scope{Inherit: true, Admin: true})}
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "all-1", Role: "all", Env: []string{
		"QUADER_JOBS_POLL_INTERVAL=200ms", `QUADER_MAINTENANCE_TASKS={"quota-watch":{"enabled":false,"schedule":"* * * * *"}}`,
		capacityEnv(t, st, "1GiB"),
	}})
	capacity := func() map[string]any {
		t.Helper()
		return e.must(e.do("GET", "/api/v1/settings/storage", e.tokAdm, nil), 200)["capacity"].(map[string]any)
	}
	// stored sets the live blobs' folded bytes to a share of the capacity: what the guard reads.
	stored := func(share float64) {
		st.Exec(`UPDATE storage_usage_totals SET physical_bytes = $1 WHERE id = 1`, int64(share*float64(gib)))
	}

	t.Run("R-STOR-029 the levels, 80 and 95 until changed, and their writes", func(t *testing.T) {
		c := capacity()
		if c["warnPercent"] != 80.0 || c["limitPercent"] != 95.0 || c["capacityBytes"] != float64(gib) || c["state"] != "ok" {
			t.Fatalf("capacity = %v", c)
		}
		e.must(e.do("PUT", "/api/v1/settings/storage", e.tokDeploy, map[string]any{"capacity": map[string]any{"warnPercent": 70, "limitPercent": 95}}), 403)
		e.must(e.do("PUT", "/api/v1/settings/storage", e.tokAdm, map[string]any{"capacity": map[string]any{"warnPercent": 96, "limitPercent": 95}}), 422)
		c = e.must(e.do("PUT", "/api/v1/settings/storage", e.tokAdm, map[string]any{"capacity": map[string]any{"warnPercent": 70, "limitPercent": 95}}), 200)["capacity"].(map[string]any)
		if c["warnPercent"] != 70.0 || e.audits("storage.capacity.changed") != 1 {
			t.Fatalf("after the write: %v, %d events", c, e.audits("storage.capacity.changed"))
		}
		e.must(e.do("PUT", "/api/v1/settings/storage", e.tokAdm, map[string]any{"capacity": map[string]any{"warnPercent": 70, "limitPercent": 95}}), 200)
		if n := e.audits("storage.capacity.changed"); n != 1 {
			t.Fatalf("a repeated write recorded %d events", n)
		}
	})

	t.Run("R-STOR-029 at the warning level uploads pass and quota-watch records the warning once", func(t *testing.T) {
		stored(0.75)
		if c := capacity(); c["state"] != "warning" {
			t.Fatalf("state %v", c["state"])
		}
		e.must(e.do("PUT", "/files/it/raw/one.txt", e.tokDeploy, "hello"), 201)
		e.runWatch(map[string]int64{"storage.capacity.warning": 1, "storage.capacity.limit_reached": 0})
	})

	t.Run("R-STOR-029 at the refusal level an upload is refused with the system's members and nothing stored", func(t *testing.T) {
		stored(0.96)
		e.refused(e.do("PUT", "/files/it/raw/two.txt", e.tokDeploy, "hello"), "system", "system", gib*95/100)
		if n := st.Number(`SELECT count(*) FROM items WHERE path = 'two.txt'`); n != 0 {
			t.Fatalf("the refused upload stored %d items", n)
		}
		e.must(e.do("DELETE", "/files/it/raw/one.txt", e.tokAdm, nil), 204) // a delete is never refused
		e.runWatch(map[string]int64{"storage.capacity.warning": 1, "storage.capacity.limit_reached": 1})
	})

	t.Run("R-STOR-029 the summary carries the levels and the use of the capacity", func(t *testing.T) {
		e.must(e.do("POST", "/api/v1/system/tasks/storage-summary/run", e.tokAdm, nil), 202)
		deadline := time.Now().Add(20 * time.Second)
		var a testenv.Answer
		for a = e.do("GET", "/api/v1/storage/summary", e.tokAdm, nil); a.Status == 404 && time.Now().Before(deadline); {
			time.Sleep(100 * time.Millisecond)
			a = e.do("GET", "/api/v1/storage/summary", e.tokAdm, nil)
		}
		q := e.must(a, 200)["quota"].(map[string]any)
		if q["capacityBytes"] != float64(gib) || q["warnPercent"] != 70.0 || q["limitPercent"] != 95.0 || q["usedRatio"] == nil {
			t.Fatalf("quota = %v", q)
		}
	})

	t.Run("R-STOR-029 below the warning level again quota-watch records the guard cleared", func(t *testing.T) {
		stored(0.1)
		e.must(e.do("PUT", "/files/it/raw/three.txt", e.tokDeploy, "hello"), 201)
		e.runWatch(map[string]int64{"storage.capacity.cleared": 1})
		if n := st.Number(`SELECT count(*) FROM storage_limit_state WHERE scope = 'system'`); n != 0 {
			t.Fatalf("%d states of the guard left", n)
		}
	})
}
