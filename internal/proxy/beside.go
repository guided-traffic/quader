package proxy

import (
	"context"
	"errors"
	"time"

	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/panics"
)

// A client's fetch that will outlast the wait of another replica says so on its flight lock, and a whole download there fetches beside it
// (R-REPO-026, Q-REPO-85320). The fetching process alone knows how far it is and how fast; no byte passes between replicas.
//
//	holder: rest at its pace + settling > proxy.fetch_wait_timeout_seconds, or the upstream fell silent ──▶ marks its lock, once
//
//	waiter: lock marked? ──no──▶ waits, at most proxy.fetch_wait_timeout_seconds
//	             │yes
//	             ├── a client asks for the whole file and would read it as it comes ──▶ fetches beside the holder
//	             └── every other ──▶ as without the mark: waits at most the bound, then fetches

// errBeside ends the wait for a holder that goes on, where a client streams a fetch of its own.
var errBeside = errors.New("proxy: the holder's fetch goes on, and a client reads one beside it as it comes")

// announceLong asks, from [paceFloor] on and every half [paceWindow], whether the fetch of a client's flight outlasts the wait of another
// replica, and marks the flight's lock when it does. The mark is not taken back: a fetch that speeds up has one beside it all the same.
func (e *Engine) announceLong(fl *flight, t *transfer) {
	fl.mu.Lock()
	defer fl.mu.Unlock()
	e.askLater(fl, t, paceFloor)
}

// askLater asks after d. The caller holds fl.mu.
func (e *Engine) askLater(fl *flight, t *transfer, d time.Duration) {
	fl.announce = e.after(d, func() {
		fl.mu.Lock()
		defer fl.mu.Unlock()
		switch {
		case fl.ended:
		case e.outlasts(t):
			e.shorten(fl)
		default:
			e.askLater(fl, t, paceWindow/2)
		}
	})
}

// outlasts says that a waiter of another replica would reach its bound before the file of t is stored, as far as the last window shows,
// or that the upstream sent nothing for that window although a read waits.
func (e *Engine) outlasts(t *transfer) bool {
	left, ok := t.eta()
	if (!ok || left > 0) && t.silence() >= paceWindow {
		return true
	}
	return ok && left+e.settling.whole(t.class, t.size) > e.o.Config.FetchWaitTimeout()
}

// lookBeside looks at the lock of the holder fl waits for, now and every [takeoverGrace] until the wait's ctx ends, and ends the wait with
// [errBeside] once a client's fetch holds it that goes on and a request of fl would stream a fetch of its own ([flight.streamsTo]). A
// background fetch is taken over or waited for instead (R-REPO-078 rule 1).
func (e *Engine) lookBeside(ctx context.Context, f kv.FlightKey, fl *flight, end context.CancelCauseFunc) {
	if ctx.Err() != nil {
		return
	}
	if fl.streams.Load() > 0 && e.watched(ctx, f) {
		if bg, err := e.o.Flights.HeldInBackground(ctx, f); err == nil && !bg {
			end(errBeside)
			return
		}
	}
	e.after(takeoverGrace, func() { e.lookBeside(ctx, f, fl, end) })
}

// timer runs f after d unless the function it returns is called before. No request waits for f and no recovery is above it, so a panic of f
// ends that look alone (R-ARCH-028): what the look would have shortened goes on to its own bound.
func (e *Engine) timer(d time.Duration, f func()) func() bool {
	return time.AfterFunc(d, func() { _ = panics.Contain(e.log, "a timer of the proxy engine", f) }).Stop
}
