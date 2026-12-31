package mirror

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/mirror/quota"
	"github.com/guided-traffic/quader/internal/panics"
	"github.com/guided-traffic/quader/internal/workmem"
)

// call sends one request of the pass through the window (R-REPO-054): it waits while a wait is in force and while the window
// is full, repeats the request after a rate-limit answer (with the window halved) and after a wait (waitOf, without counting
// anything), and returns every other error. An answer that leaves no more of the upstream's limit than the clients' share makes the
// next request wait (finished). A pre-emption comes back as ErrPreempted for the caller to defer the item.
// A request that was not sent because another version of the repository is stored (ErrRepositoryChanged, Q-REPO-8400) makes the pass read
// its repository again and send the request once more, with the upstream and the settings fn takes when it runs; it is no failure of the
// item. After the pass stopped taking work it returns errHalted.
func (p *pass) call(ctx context.Context, fn func(context.Context) error) error {
	again := false
	for {
		tk, err := p.th.acquire(ctx)
		if err != nil {
			return err
		}
		held, _ := p.current()
		var quotas quota.Notes
		// A panic of the request, the format's code under the engine included, is a failure of the request like any other: the
		// ticket goes back and the item fails (R-ARCH-028). What the request's reading charges to the replica's memory ends with it, so a
		// pass over many packages holds what the requests that run now hold (Q-ARCH-179560).
		if perr := panics.Contain(p.log, "a request of a mirror pass", func() { err = scoped(quota.With(ctx, &quotas), lastOfItsOwn(fn)) }); perr != nil {
			err = perr
		}
		if err == nil {
			p.finished(ctx, tk, &quotas, true)
			return nil
		}
		if errors.Is(err, ErrShuttingDown) {
			// The process is shutting down: the pass stops as if its job's context had ended and writes nothing (R-REPO-053).
			p.th.abandoned(tk)
			p.setHalt(haltShutdown, nil)
			return errHalted
		}
		if ctx.Err() != nil {
			p.th.abandoned(tk)
			return ctx.Err()
		}
		if p.offline() {
			// The repository or the installation went offline while the request ran: the global offline switch cuts a request where it
			// is (repositories-and-proxy.md Q-REPO-606), so its failure is no failure of the item; the attempt ends offline and the
			// package stays pending (R-REPO-053).
			p.th.abandoned(tk)
			p.setHalt(haltOffline, nil)
			return errHalted
		}
		if errors.Is(err, ErrRepositoryChanged) {
			p.th.abandoned(tk)
			if !p.reread(ctx, held.Version) {
				if again {
					p.setHalt(haltChanged, nil) // refused twice for the version that is read: the next attempt goes on
				}
				again = true
			}
			if p.isHalted() {
				return errHalted
			}
			continue
		}
		if errors.Is(err, ErrPreempted) {
			p.th.abandoned(tk)
			return err
		}
		if after, ok := waitOf(err); ok {
			p.th.abandoned(tk)
			if serr := p.e.o.Clock.Sleep(ctx, after); serr != nil {
				return serr
			}
			continue
		}
		if rl, ok := discover.AsRateLimited(err); ok {
			hint, hinted := rl.RetryAfter()
			waitFor, started := p.th.rateLimited(tk, hint, hinted)
			p.onRateLimit(ctx, rl, waitFor, hinted, started)
			continue
		}
		p.finished(ctx, tk, &quotas, false)
		return err
	}
}

// lastOfItsOwn is fn with a place of its own for what its upstream handed it last, since the requests of a pass run side by side: a plan of
// many documents holds one's charge (Q-ARCH-192350).
func lastOfItsOwn(fn func(context.Context) error) func(context.Context) error {
	return func(ctx context.Context) error { return fn(workmem.WithLast(ctx)) }
}

// finished ends a request the upstream answered, or that failed for another reason than a rate limit (answered false). Where its answers
// say that no more of the upstream's limit is left than the clients' share, the pass sends nothing until the limit is renewed
// (R-REPO-054, Q-REPO-38640): the wait is counted and recorded, and a wait longer than LongWait ends the attempt. It is no rate-limit
// answer: no event, no reason, and the repository's download queue goes on.
func (p *pass) finished(ctx context.Context, tk ticket, quotas *quota.Notes, answered bool) {
	left, said := quotas.Tightest()
	if !said || !left.Low() {
		if said {
			p.th.enoughQuota()
		}
		if answered {
			p.th.success(tk)
		} else {
			p.th.failed(tk)
		}
		return
	}
	wait, started := p.th.lowQuota(tk, left, answered)
	if !started || ctx.Err() != nil { // a pass whose job ended records nothing: the next request finds the end of ctx
		return
	}
	p.m.waited(wait.Seconds())
	p.log.Debug("the pass leaves the rest of the upstream's rate limit to the clients", "remaining", left.Remaining, "limit", left.Limit,
		"seconds", int64(wait.Seconds()))
	now := p.e.o.Clock.Now()
	if p.wrote(p.e.o.Store.RecordPause(ctx, p.fence, now, wait)) && wait > LongWait {
		p.deferLong(ctx, now.Add(wait))
	}
}

// callDiscovery is call for a request of discovery (the methods, a page, a deleted package's document): a client that
// pre-empted it makes the pass wait PreemptRetry and send it again, and never fails the pass (R-REPO-055, Q-REPO-184).
func (p *pass) callDiscovery(ctx context.Context, fn func(context.Context) error) error {
	for {
		err := p.call(ctx, fn)
		if !errors.Is(err, ErrPreempted) {
			return err
		}
		p.m.preempted()
		if serr := p.e.o.Clock.Sleep(ctx, PreemptRetry); serr != nil {
			return serr
		}
	}
}

// onRateLimit counts a rate-limit answer. An answer that begins a wait is also recorded in the state and, at most once per
// pass and hour, in the audit trail; a wait longer than LongWait ends the attempt (R-REPO-054).
func (p *pass) onRateLimit(ctx context.Context, rl discover.RateLimited, wait time.Duration, hinted, started bool) {
	p.m.rateLimited(rl.RateLimitReason())
	if !started {
		return
	}
	p.m.waited(wait.Seconds())
	now := p.e.o.Clock.Now()
	if !p.wrote(p.e.o.Store.RecordRateLimit(ctx, p.fence, now, wait, rateLimitStatus(rl), hinted)) {
		return
	}
	p.eventRateLimited(ctx, rl, int64(wait.Seconds()), hinted)
	if wait > LongWait {
		p.deferLong(ctx, now.Add(wait))
	}
}

// deferLong stores the end of a long wait and stops the attempt: no job slot is held through the wait, the dispatch enqueues
// the next job when it is over.
func (p *pass) deferLong(ctx context.Context, until time.Time) {
	if !p.wrote(p.e.o.Store.Defer(ctx, p.fence, until)) {
		return
	}
	p.mu.Lock()
	p.deferUntil = until
	p.mu.Unlock()
	p.setHalt(haltDeferred, nil)
}

// record writes an asynchronous event of the pass: the system is the actor, the repository its subject (R-REPO-057).
func (p *pass) record(ctx context.Context, typ string, outcome audit.Outcome, reason string, details map[string]any) {
	d, _ := json.Marshal(details)
	repo, _ := p.current() // the name as the snapshot holds it now: a move renames the repository under a running pass
	name := repo.Name
	p.e.o.Audit.Record(context.WithoutCancel(ctx), audit.Event{
		Type: typ, Actor: audit.Actor{Kind: "system", Name: "mirror"}, Outcome: outcome, Reason: reason,
		Subject: audit.Subject{Kind: "repository", Name: name.String()}, Repository: name.String(), Project: name.Project, Details: d,
	})
}
