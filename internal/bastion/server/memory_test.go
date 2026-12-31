package server

import (
	"math"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/httpserver"
)

// TestR_HA_036_ABastionSetsTheGoMemoryLimit: a replica starts with its share of the container's memory limit as the Go memory limit and
// sizes its connections from the limit in effect; an explicit GOMEMLIMIT is left as the runtime read it and counts for the connections too.
func TestR_HA_036_ABastionSetsTheGoMemoryLimit(t *testing.T) {
	before := debug.SetMemoryLimit(math.MaxInt64)
	t.Cleanup(func() { debug.SetMemoryLimit(before) })
	build := func(extra string, env ...string) (*Server, string) {
		t.Helper()
		loaded, err := load(t, minimal(writeTokenFile(t, t.TempDir()), "")+extra)
		if err != nil {
			t.Fatal(err)
		}
		logs := &syncBuffer{}
		s, err := New(Options{Loaded: loaded, Environ: append([]string{"QUADER_POD_NAME=quader-bastion-test"}, env...), LogWriter: logs})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(s.abort)
		return s, logs.String()
	}
	connections := func(s *Server) int {
		t.Helper()
		srv, err := s.newServer("client", "127.0.0.1:0", nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = srv.Close() })
		return srv.MaxConnections()
	}
	const known = "runtime:\n  memory_limit_bytes: 256MiB\n"

	if _, logs := build(""); debug.SetMemoryLimit(-1) != math.MaxInt64 || strings.Count(logs, "no memory limit is known") != 1 {
		t.Errorf("without a known limit: the runtime's limit is %d; the log %s", debug.SetMemoryLimit(-1), logs)
	}

	ratio := 0.85
	s, logs := build(known)
	if got, want := debug.SetMemoryLimit(-1), int64(ratio*(256<<20)); got != want {
		t.Errorf("256 MiB: the Go memory limit is %d, want %d", got, want)
	}
	if !strings.Contains(logs, `"go_memory_limit_bytes":228170137,"source":"runtime.memory_limit_bytes"`) {
		t.Errorf("256 MiB: the log %s", logs)
	}
	if got := connections(s); got != 675 {
		t.Errorf("256 MiB: %d connections, want 675", got)
	}

	debug.SetMemoryLimit(300 << 20) // as the runtime read GOMEMLIMIT when the process started
	s, logs = build(known, "GOMEMLIMIT=300MiB")
	if got := debug.SetMemoryLimit(-1); got != 300<<20 || !strings.Contains(logs, `"source":"GOMEMLIMIT"`) {
		t.Errorf("GOMEMLIMIT=300MiB: the Go memory limit is %d; the log %s", got, logs)
	}
	if got, want := connections(s), httpserver.NewConnectionBudget(300<<20).Connections(); got != want {
		t.Errorf("GOMEMLIMIT=300MiB: %d connections, want %d", got, want)
	}
}
