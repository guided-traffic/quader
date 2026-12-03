package proxy

import (
	"context"
	"net"
	"net/http"
	"os"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
)

// R-REPO-029 (Q-REPO-499): a connection that is not established within the connect timeout gets no second attempt, since TCP has
// retransmitted its SYN within that time already and a retry only doubles the stall; a refused connection keeps its one retry. The
// remote's client dials through a dialer of the test that waits 20 ms and fails as the system's dialer does; nothing is sent.
// Milliseconds.
func TestR_REPO_029_AConnectTimeoutIsNotRetried(t *testing.T) {
	for _, tc := range []struct {
		name     string
		fail     func() error
		attempts int32
		code     string
	}{
		{"a dialer that never connects is tried once", func() error {
			// The system's error of a dial whose time ran out: *net.OpError "dial" with an i/o timeout.
			_, err := (&net.Dialer{Timeout: time.Nanosecond}).Dial("tcp", "192.0.2.1:443")
			return err
		}, 1, errs.CodeUpstreamTimeout},
		{"a refused connection keeps its one retry", func() error {
			return &net.OpError{Op: "dial", Net: "tcp", Err: os.NewSyscallError("connect", syscall.ECONNREFUSED)}
		}, 2, errs.CodeUpstreamUnreachable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newQueryWorld(t, func(http.ResponseWriter, *http.Request) { t.Error("the upstream was reached") })
			cl, err := w.e.o.Clients.For(context.Background(), w.rem.Repo, w.rem.Settings)
			if err != nil {
				t.Fatal(err)
			}
			var dials atomic.Int32
			cl.HTTP().Transport = &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				dials.Add(1)
				select {
				case <-time.After(20 * time.Millisecond):
				case <-ctx.Done():
				}
				return nil, tc.fail()
			}}
			if code := w.query(t, "x"); code != tc.code {
				t.Fatalf("code %s, want %s", code, tc.code)
			}
			if n := dials.Load(); n != tc.attempts {
				t.Fatalf("%d attempts, want %d", n, tc.attempts)
			}
		})
	}
}
