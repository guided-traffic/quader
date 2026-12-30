package app

import (
	"context"
	"io"
	"net"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// largeScrape is the size of the help text that makes one answer of /metrics larger than the socket buffers of a connection: Linux lets
// a send buffer grow to 4 MiB (tcp_wmem), and the peer's holds a few KiB.
const largeScrape = 16 << 20

// stalledOpsPeer opens a connection to the ops listener, asks once for the metrics and reads one byte of the answer, with a receive
// buffer of a few KiB. The answer is larger than the socket buffers, so the server's write stalls inside the handler, at every speed of
// the host. Pipelined answers of the usual size filled the buffers wherever in an answer they happened to be full, also in its last
// KiB, which net/http writes after the handler has returned (Q-ARCH-702).
func stalledOpsPeer(t *testing.T, addr string) net.Conn {
	t.Helper()
	d := net.Dialer{Control: nil}
	raw, err := d.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	tc := raw.(*net.TCPConn)
	if err := tc.SetReadBuffer(2048); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tc.Close() })
	if _, err := io.WriteString(tc, "GET /metrics HTTP/1.1\r\nHost: x\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	// One byte of the answer proves the connection is active and the server is writing, on a slow runner too; nothing is read after it.
	_ = tc.SetReadDeadline(time.Now().Add(30 * time.Second))
	if _, err := io.ReadFull(tc, make([]byte, 1)); err != nil {
		t.Fatalf("the ops listener did not start to answer: %v", err)
	}
	return tc
}

// awaitStalledWrite waits until a handler of the server is stalled in a write: a goroutine that runs a handler of the listener is parked
// in the poller's wait for a writable socket, twice in a row, so the socket buffers are full and the peer takes nothing. A fixed sleep of
// 300 ms assumed the server had filled them by then; on a host at a load of 40 to 60 it had not, the shutdown met the connection between
// two pipelined responses, closed it as idle and logged nothing (Q-ARCH-702).
func awaitStalledWrite(t *testing.T) {
	t.Helper()
	stalled := func() bool {
		buf := make([]byte, 1<<20)
		for {
			n := runtime.Stack(buf, true)
			if n < len(buf) {
				buf = buf[:n]
				break
			}
			buf = make([]byte, 2*len(buf))
		}
		for g := range strings.SplitSeq(string(buf), "\n\n") {
			if strings.Contains(g, "internal/poll.(*pollDesc).waitWrite") && strings.Contains(g, "internal/httpserver.(*Server).track") {
				return true
			}
		}
		return false
	}
	seen := 0
	for deadline := time.Now().Add(startGuard); seen < 2; time.Sleep(10 * time.Millisecond) {
		if stalled() {
			seen++
		} else {
			seen = 0
		}
		if time.Now().After(deadline) {
			t.Fatalf("no handler of the ops listener stalled in a write within %s", startGuard)
		}
	}
}

func TestShutdownOpsListener(t *testing.T) {
	t.Run("R-ARCH-024 R-HA-011 a peer on the ops listener that never reads its responses is reset at the ops bound and does not hold the exit to the end of the grace period", func(t *testing.T) {
		// drain 0, timeout 1 s: the plan's exit deadline is 1 s + 0.8 s - 0.1 s = 1.7 s after the signal.
		h := start(t, "web", map[string]string{"QUADER_HEALTH_SHUTDOWN_DRAIN_DELAY": "0s", "QUADER_SERVER_SHUTDOWN_TIMEOUT": "1s"})
		h.app.budget = scaledBudget()
		large := prometheus.NewGauge(prometheus.GaugeOpts{Name: "quader_test_large", Help: strings.Repeat("x", largeScrape)})
		h.app.tele.metrics.Registry().MustRegister(large)
		stalledOpsPeer(t, h.app.OpsAddr().String())
		awaitStalledWrite(t)

		stalls := measureStalls()
		begin := time.Now()
		_ = h.app.Shutdown(context.Background())
		took, stalled := time.Since(begin), stalls()
		// The server phase ends at once (no client peer) and the close phase has nothing to wait for: what is left is the ops
		// listener's own bound, OpsReserve (0.1 s here). Before the fix it waited for the stalled peer until the exit
		// deadline, 1.7 s here and 119.5 s of a grace period of 120 s in a pod.
		if took > 800*time.Millisecond+stalled {
			t.Errorf("Shutdown took %s with %s of stalls and a stalled peer on the ops listener, want about the ops bound of 0.1 s (the exit deadline is 1.7 s)", took, stalled)
		}
		// The answer is cut inside its handler, so the listener says that it reset a connection.
		if logs := h.logs.String(); !strings.Contains(logs, "ops listener: connections still open at the ops deadline were reset") {
			t.Errorf("the end of the stalled ops connection is not logged:\n%s", logs)
		}
	})
}
