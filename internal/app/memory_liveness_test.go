package app

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/observability/health"
)

// TestR_OPS_001_AReplicaWhoseHeapGateStaysClosedOnRetainedMemoryIsNotLive drives the watchdog and the guard with one fake clock and a
// fake heap: /healthz names the heap gate once it was closed past its bound, and /readyz does not change.
func TestR_OPS_001_AReplicaWhoseHeapGateStaysClosedOnRetainedMemoryIsNotLive(t *testing.T) {
	clock, heap, cycles := time.Unix(1_800_000_000, 0), uint64(0), uint64(0)
	now := func() time.Time { return clock }
	h := health.New(config.Health{}, health.WithClock(now))
	g := httpserver.NewMemoryGuard(httpserver.MemoryGuardConfig{
		Limit: 1000, RequestBytes: 1, Now: now, Read: func() (uint64, uint64) { cycles++; return heap, cycles },
	})
	watchHeapGate(h, g)
	probe := func(after time.Duration, bytes uint64) (int, string) {
		clock, heap = clock.Add(after), bytes
		g.Sample()
		w := httptest.NewRecorder()
		h.LiveHandler().ServeHTTP(w, httptest.NewRequest("GET", "/healthz", nil))
		if !h.Ready() {
			t.Fatal("the heap gate made the replica unready")
		}
		return w.Code, strings.TrimSpace(w.Body.String())
	}
	for _, s := range []struct {
		after time.Duration
		bytes uint64
		code  int
		what  string
	}{
		{0, 900, 200, "the gate closes"},
		{httpserver.HeapGateStuck, 750, 200, "closed for the bound"},
		{time.Second, 750, 503, "closed past the bound"},
		{time.Second, 600, 200, "the memory was freed after all"},
		{2 * httpserver.HeapGateStuck, 600, 200, "open"},
	} {
		code, body := probe(s.after, s.bytes)
		if code != s.code || (code == 503) != strings.Contains(body, `"stuck":["memory.heap_gate"]`) {
			t.Errorf("%s: %d %s, want %d", s.what, code, body, s.code)
		}
	}
}
