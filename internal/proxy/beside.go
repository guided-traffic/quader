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
//	             └── every other ──▶ as without the mark: waits at most the bound, then fetches (a part far into the file: farpart.go)

// errBeside ends the wait for a holder that goes on, where a client streams a fetch of its own.
var errBeside = errors.New("proxy: the holder's fetch goes on, and a client reads one beside it as it comes")

// announceLong asks, from [paceFloor] on and every half [paceWindow], whether the fetch of a client's flight outlasts the wait of another
// replica, and marks the flight's lock when it does. The mark is not taken back: a fetch that speeds up has one beside it all the same.
// Every look says as well whether the fetch may be followed ([Engine.follow]), which the marked lock carries, until the flight ends.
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
		if fl.ended {
			return
		}
		armed := false
		defer func() {
			if !armed { // a look that panicked is the last one, and nobody would take back what the lock says
				e.say(fl, false)
			}
		}()
		e.follow(fl, t)
		if !fl.outlasts && e.outlasts(t) {
			fl.outlasts = true
			e.shorten(fl)
		}
		e.askLater(fl, t, paceWindow/2)
		armed = true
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
// background fetch is taken over or waited for instead (R-REPO-078 rule 1). A wait that follows a client's fetch past the bound ends with
// [errFollowed] once that is over: a request joined that does not follow it, or [unfollowed]. One read of the lock answers both. rq is the
// request that leads fl.
func (e *Engine) lookBeside(ctx context.Context, f kv.FlightKey, rq Request, fl *flight, follows bool, end context.CancelCauseFunc) {
	if ctx.Err() != nil {
		return
	}
	if c, ok := e.tellsMore(rq, fl); ok {
		e.tellHolder(f, fl, c)
	}
	if streams := fl.streams.Load() > 0; streams || follows {
		m, err := e.o.Flights.Marks(ctx, f)
		switch {
		case streams && err == nil && m.Watched && !m.Background:
			end(errBeside)
			return
		case follows && (err == nil && unfollowed(m) || fl.near.Load() > 0):
			end(errFollowed)
			return
		}
	}
	e.after(takeoverGrace, func() { e.lookBeside(ctx, f, rq, fl, follows, end) })
}

// timer runs f after d unless the function it returns is called before. No request waits for f and no recovery is above it, so a panic of f
// ends that look and the ones it would have set (R-ARCH-028): what they would have shortened goes on to its own bound.
func (e *Engine) timer(d time.Duration, f func()) func() bool {
	return time.AfterFunc(d, func() { _ = panics.Contain(e.log, "a timer of the proxy engine", f) }).Stop
}
