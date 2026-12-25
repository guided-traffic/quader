//go:build integration

package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

const releaseCheckPath = "/api/v1/system/release-check"

// TestR_OPS_1080_TheReleaseCheckAcrossReplicas runs the look-up of the newest released version through a worker, its real outbound
// client and a stub of the chart repository, and reads the outcome from another replica: what it finds, what a failed look-up keeps,
// what the switch does. The index and its bounds are unit tests (internal/releasecheck).
func TestR_OPS_1080_TheReleaseCheckAcrossReplicas(t *testing.T) {
	var (
		asked   atomic.Int32
		broken  atomic.Bool
		foreign atomic.Value
	)
	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		for k, v := range r.Header {
			if (k != "User-Agent" || v[0] != "quader") && k != "Accept-Encoding" {
				foreign.Store(k)
			}
		}
		if broken.Load() {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = io.WriteString(w, "entries:\n  quader:\n  - version: 0.400.0\n    created: \"2026-12-25T07:42:26Z\"\n  - version: 0.399.10\n    created: \"2026-12-24T18:20:00Z\"\n")
	}))
	defer stub.Close()
	e := newEnv(t, false, testenv.PipelineEgress, "QUADER_SYSTEM_RELEASE_INDEX_URL="+stub.URL+"/index.yaml")
	c := e.cluster(e.newNode("web-1", nodeOpts{}))
	e.newNode("worker-1", nodeOpts{role: "worker"})
	admin := e.admin.header()

	read := func(t *testing.T) map[string]any {
		t.Helper()
		a := send(t, c, "GET", releaseCheckPath, nil, e.reader.header()...)
		if a.Status != 200 {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
		return a.JSON(t)
	}
	run := func(t *testing.T) {
		t.Helper()
		if a := send(t, c, "POST", "/api/v1/system/tasks/release-check/run", nil, admin...); a.Status != 202 {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
	}
	until := func(t *testing.T, state string) map[string]any {
		t.Helper()
		var got map[string]any
		waitFor(t, "the state "+state, 15*time.Second, func() bool { got = read(t); return got["state"] == state })
		return got
	}
	newest := func(t *testing.T, got map[string]any) {
		t.Helper()
		n, _ := got["newest"].(map[string]any)
		if n["version"] != "v0.400.0" || n["releasedAt"] != "2026-12-25T07:42:26Z" || got["checkedAt"] == nil {
			t.Errorf("%v", got)
		}
	}

	t.Run("R-OPS-1080 only who may read the settings reads it, and only who may write them switches it", func(t *testing.T) {
		if a := send(t, c, "GET", releaseCheckPath, nil, e.alice.header()...); a.Status != 403 {
			t.Errorf("alice reads: %d %s", a.Status, a.Body)
		}
		if a := send(t, c, "PUT", releaseCheckPath, map[string]any{"enabled": false}, e.reader.header()...); a.Status != 403 {
			t.Errorf("a reader writes: %d %s", a.Status, a.Body)
		}
	})
	t.Run("R-OPS-1080 on by default, and nothing is known before the first check", func(t *testing.T) {
		if got := read(t); got["enabled"] != true || got["declared"] != false || got["state"] != "pending" || asked.Load() != 0 {
			t.Errorf("%v, asked %d times", got, asked.Load())
		}
	})
	t.Run("R-OPS-1080 a check finds the newest version and names nothing of the installation", func(t *testing.T) {
		run(t)
		newest(t, until(t, "development")) // the test's build is no release
		if k := foreign.Load(); k != nil || asked.Load() != 1 {
			t.Errorf("asked %d times, with the header %v", asked.Load(), k)
		}
	})
	t.Run("R-OPS-1080 a failed check says why and keeps the version found before", func(t *testing.T) {
		broken.Store(true)
		run(t)
		got := until(t, "failed")
		newest(t, got)
		if got["reason"] != "http_status" || got["httpStatus"] != float64(502) {
			t.Errorf("%v", got)
		}
		broken.Store(false)
	})
	t.Run("R-OPS-1080 turned off nothing is fetched, turned on a check runs at once, and each change is audited once", func(t *testing.T) {
		for range 2 {
			if a := send(t, c, "PUT", releaseCheckPath, map[string]any{"enabled": false}, admin...); a.Status != 200 || a.JSON(t)["state"] != "off" {
				t.Fatalf("%d %s", a.Status, a.Body)
			}
		}
		before := asked.Load()
		run(t)
		e := e.at(t)
		waitFor(t, "the skipped run", 15*time.Second, func() bool {
			return e.scalar(`SELECT count(*) FROM job WHERE kind = 'release-check' AND state = 'succeeded'`) == 3
		})
		if n := asked.Load(); n != before {
			t.Errorf("a check that is off asked %d times", n-before)
		}
		if a := send(t, c, "PUT", releaseCheckPath, map[string]any{"enabled": true}, admin...); a.Status != 200 {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
		newest(t, until(t, "development"))
		if n := e.scalar(`SELECT count(*) FROM audit_event WHERE action = 'system.release_check_changed'`); n != 2 {
			t.Errorf("%d events of two changes", n)
		}
	})
}
