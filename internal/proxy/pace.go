package proxy

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/proxy/upstream"
)

// The pace of a remote (repositories-and-proxy.md R-REPO-3270): limits.maxUpstreamRequestsPerMinute bounds how many upstream requests the
// paced remotes of one upstream host start in any 60 seconds, whoever causes them. Everything the engine sends to that host takes its turn
// in [Engine.turn], right before it leaves: a fetch, a revalidation, a pass-through query, a forwarded HEAD and a probe through
// [fetcher.send], a pass's discovery and the tab Upstream through [Engine.Get], a format's own request through [Engine.Exchange].
//
//	turn free ──────────────────────────────▶ sent
//	not free: a client holds a stored copy ──▶ the copy at once, detail=stale-pace
//	          a client without one ──────────▶ waits, at most the rest of proxy.queue_timeout_seconds ──▶ sent
//	                                                                      └─ longer ──▶ 503 upstream_paced, Retry-After
//	          a background request ──────────▶ sends nothing, repeats later (WaitPace)

// WaitPace is the reason of a [BackgroundWait] for a turn of the upstream's pace: nothing was sent.
const WaitPace = "upstream_pace"

// paceAgainWait is the least a further exchange of a fetch waits for its turn (the GET after a revalidation, the whole file after a refused
// range): the longest interval between two turns, so that a fetch whose first exchange took the only turn of a minute still ends.
const paceAgainWait = time.Minute

// The outcomes of quader_remote_paced_requests_total.
const (
	paceAdmitted = "admitted" // sent at once
	paceWaited   = "waited"   // sent after a wait
	paceStale    = "stale"    // not sent: the client has a stored document
	paceRefused  = "refused"  // not sent: 503 upstream_paced
	paceDeferred = "deferred" // not sent: a background request that repeats later
)

// unsentError ends an exchange before anything of it was sent: the pace has no turn for it, the circuit opened while it waited, or its
// caller left. It is no failure of the upstream: err is the answer, and neither the circuit nor the negative cache nor the download queue
// hears of it.
type unsentError struct{ err error }

func (e *unsentError) Error() string { return e.err.Error() }
func (e *unsentError) Unwrap() error { return e.err }

// pacedError is the refusal of a request that would have waited longer than bound for its turn, free after wait.
func pacedError(rem Remote, limit int, bound, wait time.Duration) *errs.Error {
	after := max(time.Second, ceilSecond(wait))
	return errs.E(errs.Unavailable, errs.CodeUpstreamPaced, rem.Repo.Name.String()+" sends its upstream at most "+strconv.Itoa(limit)+
		" requests a minute, and this one would have waited longer than "+seconds(bound)+" s for its turn. Nothing was fetched. What is stored "+
		"is served; try again in "+seconds(after)+" s.", errs.WithRetryAfter(after))
}

func ceilSecond(d time.Duration) time.Duration { return (d + time.Second - 1).Truncate(time.Second) }

func seconds(d time.Duration) string { return strconv.FormatInt(int64(ceilSecond(d)/time.Second), 10) }

// isPaced reports the refusal of the pace.
func isPaced(err error) bool {
	ee, ok := errs.As(err)
	return ok && ee.Code == errs.CodeUpstreamPaced
}

// pacedFlight gives a background request that waited for a client's flight, which the pace refused, its own outcome: it repeats later.
func pacedFlight(rq Request, err error) error {
	if ee, ok := errs.As(err); ok && rq.background() && ee.Code == errs.CodeUpstreamPaced {
		return &BackgroundWait{Reason: WaitPace, After: ee.RetryAfter}
	}
	return err
}

// hostPort is the host and port of a URL, the port of its scheme filled in: what an upstream's turns are counted by.
func hostPort(u *url.URL) string {
	port := u.Port()
	if port == "" {
		port = "443"
		if u.Scheme == "http" {
			port = "80"
		}
	}
	return strings.ToLower(u.Hostname()) + ":" + port
}

// turnAsk is what a request may do when the pace has no turn free.
type turnAsk struct {
	// bound is the longest the request waits.
	bound time.Duration
	// background: the request leaves a client's turn free. again: it is a further exchange of a fetch, which waits like a client's.
	background, again bool
	// stored: the client has a stored copy to be served at once.
	stored bool
	// unit is the key of the download the request belongs to (R-OPS-049), which shows the wait; "" for none.
	unit string
}

// turn takes the turn of an upstream request to u under the pace of the remote, and waits for it. It takes none for a remote without a pace
// and for a request to another host than the remote's own (an extra host, a mirror host, a service). waited is how long it waited; an error
// is an [unsentError]: nothing may be sent.
func (e *Engine) turn(ctx context.Context, rem Remote, cl *upstream.Client, u *url.URL, a turnAsk) (waited time.Duration, err error) {
	limit := rem.Settings.Limits.MaxUpstreamRequestsPerMinute
	host := hostPort(cl.Origin())
	if limit == nil || hostPort(u) != host {
		return 0, nil
	}
	spare := a.background && !a.again
	switch {
	case a.again:
		a.bound = max(a.bound, paceAgainWait)
	case spare, a.stored:
		a.bound = 0
	}
	t, err := e.o.Pace.Take(ctx, kv.PaceAsk{Host: host, PerMinute: *limit, Now: e.now(), MaxWait: a.bound, Spare: spare})
	if err != nil {
		return 0, &unsentError{err}
	}
	name := rem.Repo.Name.String()
	switch {
	case !t.Taken && a.background:
		e.m.paced.WithLabelValues(name, paceDeferred).Inc()
		return 0, &unsentError{&BackgroundWait{Reason: WaitPace, After: max(time.Second, ceilSecond(t.Wait))}}
	case !t.Taken:
		outcome := paceRefused
		if a.stored {
			outcome = paceStale
		}
		e.m.paced.WithLabelValues(name, outcome).Inc()
		return 0, &unsentError{pacedError(rem, *limit, max(a.bound, e.o.Config.QueueTimeout()), t.Wait)}
	case t.Wait <= 0:
		e.m.paced.WithLabelValues(name, paceAdmitted).Inc()
		return 0, nil
	}
	if err := e.pauseForTurn(ctx, a.unit, t.Wait); err != nil {
		return 0, &unsentError{err}
	}
	e.m.paced.WithLabelValues(name, paceWaited).Inc()
	e.m.paceWait.WithLabelValues(name).Observe(t.Wait.Seconds())
	return t.Wait, nil
}

// pauseForTurn waits d for a turn that is taken, and the download of unit says so meanwhile.
func (e *Engine) pauseForTurn(ctx context.Context, unit string, d time.Duration) error {
	if t := e.o.Downloads; t != nil && unit != "" {
		defer t.Waits(unit, e.now().Add(d))()
	}
	return e.pause(ctx, d)
}

// pause waits for d, or for the end of ctx.
func pause(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// takeTurn is [Engine.turn] for an exchange of a fetch: a client's waits for what its slot left of proxy.queue_timeout_seconds. A circuit
// that opened during the wait ends the exchange as it ends one that begins.
func (f *fetcher) takeTurn(ctx context.Context, u *url.URL) error {
	e, rem := f.e, f.rq.Remote
	waited, err := e.turn(ctx, rem, f.cl, u, turnAsk{
		bound: max(0, e.o.Config.QueueTimeout()-f.wait-f.paceWait), background: f.rq.background(), again: f.exchanges > 0, stored: f.st.holdsStale,
		unit: f.rq.download().Unit,
	})
	if err != nil {
		return err
	}
	f.paceWait += waited
	f.turnWait = waited
	if waited == 0 || rem.Settings.Availability.CircuitOpenSeconds == 0 {
		return nil
	}
	st, err := e.stateOf(ctx, rem)
	if now := e.now(); err == nil && st.open(now) {
		return &unsentError{st.hold(now).refusal(f.rq)}
	}
	return nil // a state that cannot be read now was read when the fetch began
}

// notSent is the result of a fetch whose exchange was not sent: its answer is the request's own or the flight's, and the upstream request
// step 9a counted is given back when it is the fetch's first (R-LIM-022).
func (f *fetcher) notSent(ctx context.Context, err error) (flightResult, bool) {
	var u *unsentError
	if !errors.As(err, &u) {
		return flightResult{}, false
	}
	if f.exchanges == 0 {
		f.admitted.NotSent(context.WithoutCancel(ctx))
	}
	return resultOf(u.err), true
}
