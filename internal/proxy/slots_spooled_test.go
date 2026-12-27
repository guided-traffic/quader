package proxy

import (
	"context"
	"net/http"
	"strconv"
	"testing"
	"time"
)

// R-REPO-040, R-REPO-044: a file that lies whole in the spool is written to its client without a fetch slot, a body a remote passes
// through after it was spooled and one the object store did not take alike. Unit tier: a replica of one slot, a loopback upstream, a
// client that takes no byte until the test lets it; bodies of 80 KiB, a few milliseconds.
func TestR_REPO_040_AFileThatLiesInTheSpoolIsWrittenToItsClientWithoutASlot(t *testing.T) {
	const size = 80 << 10
	for _, c := range []struct {
		name   string
		stores bool
	}{
		{"a file the remote passes through", false},
		{"a file the object store did not take", true},
	} {
		t.Run("R-REPO-040 "+c.name, func(t *testing.T) {
			w := newLargeWorld(t, func(rw http.ResponseWriter, _ *http.Request) {
				rw.Header().Set("Content-Length", strconv.Itoa(size))
				_, _ = rw.Write(bodyOf(size))
			})
			w.rem.Settings.Cache.StoreArtifacts = c.stores
			w.e.o.Items = downItems{w.items}
			w.e.slots = newSlots(1, nil)
			get := func(path string, tk *taker) <-chan flightResult {
				tk.header = http.Header{}
				rq := w.artifact(path)
				rq.HoldFill = true // a gate judges the file first, so it is spooled whole
				st := &reqState{role: roleLeader, get: true, stream: newStream(tk, w.e.now)}
				done := make(chan flightResult, 1)
				go func() {
					var res flightResult
					if c.stores {
						res, _ = w.e.collapse(context.Background(), rq, st)
					} else {
						res, _ = w.e.passArtifact(context.Background(), rq, st)
					}
					done <- res
				}()
				return done
			}

			waits := &taker{takes: make(chan struct{})}
			slow := get("pkg/slow", waits)
			waitFor(t, func() bool { return waits.asked.Load() })
			if n := w.e.slots.held(); n != 0 {
				t.Errorf("%d slots held while the client is written to, want none", n)
			}
			next := &taker{}
			if res := within(t, "the next fetch", 3*time.Second, get("pkg/next", next)); res.err != nil || next.written.Len() != size {
				t.Errorf("the next fetch: %+v with %d bytes", res, next.written.Len())
			}
			close(waits.takes)
			if within(t, "the slow client's answer", 3*time.Second, slow); waits.written.Len() != size {
				t.Errorf("the slow client has %d bytes, want %d", waits.written.Len(), size)
			}
			if n := w.e.slots.held(); n != 0 {
				t.Errorf("%d slots held at the end", n)
			}
		})
	}
}
