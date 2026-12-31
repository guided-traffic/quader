package mirror

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/repository"
)

// The end of a pass attempt (R-REPO-053 step 4, the stops and the errors): what is written, counted and recorded for each of
// the ways it can end.

// endOpts say how an end changes the row.
type endOpts struct {
	next         time.Time
	keep         bool
	clearPending bool
	advance      bool
	completed    bool
	resetFails   bool
	bound        string
	clearBound   bool
	moved        bool   // another remote.url: the state is cleared, and a hold the update took is no error
	reason       string // the job's result says it, "" for none
}

// finish ends the attempt after the work stopped: execErr is an error of the pass itself, else the reason it halted tells
// what the end is.
func (p *pass) finish(ctx context.Context, execErr error) error {
	p.mu.Lock()
	h, herr := p.halted, p.err
	p.mu.Unlock()
	if execErr == nil && h == haltFatal {
		execErr = herr
	}
	switch {
	case errors.Is(execErr, ErrFenceLost):
		return p.fenceLost(ctx)
	case execErr != nil:
		return p.fail(ctx, execErr)
	}
	now := p.e.o.Clock.Now()
	switch h {
	case haltShutdown:
		return p.shutdownEnd(ctx)
	case haltDeferred:
		return p.deferredEnd()
	case haltPause:
		return p.end(ctx, OutcomeStopped, endOpts{keep: true, next: now})
	case haltChanged:
		return p.end(ctx, OutcomeStopped, endOpts{keep: true, next: now, reason: "configuration_changed"})
	case haltMoved:
		return p.movedEnd(ctx)
	case haltMode:
		return p.end(ctx, OutcomeStopped, endOpts{clearPending: true, next: now})
	case haltOffline:
		recheck := min(time.Duration(p.settings.Mirror.IntervalSeconds)*time.Second, OfflineRecheck)
		return p.end(ctx, OutcomeOffline, endOpts{keep: true, next: now.Add(recheck)})
	case haltBound:
		return p.end(ctx, OutcomeBoundReached, endOpts{next: p.nextPass(now), advance: p.done, completed: true, resetFails: true, bound: p.reachedKind()})
	}
	outcome := OutcomeComplete
	p.mu.Lock()
	if p.c.failed > 0 || p.incomplete {
		outcome = OutcomePartial
	}
	p.mu.Unlock()
	return p.end(ctx, outcome, endOpts{next: p.nextPass(now), advance: p.done, completed: true, resetFails: true, clearBound: true})
}

// nextPass is when the pass after this one is due: its start plus the interval, or now when that has passed (R-REPO-053).
func (p *pass) nextPass(now time.Time) time.Time {
	p.mu.Lock()
	defer p.mu.Unlock()
	next := p.state.PassStartedAt.Add(time.Duration(p.settings.Mirror.IntervalSeconds) * time.Second)
	if next.Before(now) {
		return now
	}
	return next
}

// summary is the summary of the attempt for the status and the event.
func (p *pass) summary(outcome string, now time.Time) passSummary {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := passSummary{
		Kind: string(p.kind), StartedAt: p.state.PassStartedAt.UTC().Format(time.RFC3339), FinishedAt: now.UTC().Format(time.RFC3339),
		Outcome: outcome, Packages: p.c.done, PackagesFailed: p.c.failed, ItemsStored: p.c.items, BytesStored: p.c.bytes,
		DiscoveryComplete: p.state.PassDiscoveryComplete,
	}
	if p.method != "" {
		m := string(p.method)
		s.Method = &m
	}
	if p.state.PassDiscoveryNote != "" {
		n := p.state.PassDiscoveryNote
		s.DiscoveryNote = &n
	}
	return s
}

// end writes the end of the attempt, counts it, records the event and sets the job's result.
func (p *pass) end(ctx context.Context, outcome string, o endOpts) error {
	now := p.e.o.Clock.Now()
	sum := p.summary(outcome, now)
	boundNew, err := p.e.o.Store.EndPass(ctx, p.fence, End{
		Outcome: outcome, LastPass: sum.json(), Now: now, NextPassAt: o.next, KeepPass: o.keep, ClearPending: o.clearPending, Forget: o.moved,
		Advance: o.advance, Completed: o.completed, Fingerprint: p.fingerprint, ResetFailures: o.resetFails, Bound: o.bound, ClearBound: o.clearBound,
	})
	if lost := errors.Is(err, ErrFenceLost); lost && !o.moved {
		return p.fenceLost(ctx)
	} else if err != nil && !lost {
		return fmt.Errorf("mirror: the end of the pass is not written: %w", err)
	}
	p.m.pass(string(p.kind), outcome)
	method := ""
	if sum.Method != nil {
		method = *sum.Method
	}
	p.mu.Lock()
	skipped := p.c.skipped
	p.mu.Unlock()
	p.record(ctx, audit.EventMirrorPassCompleted, audit.Success, "", map[string]any{
		"kind": sum.Kind, "method": method, "outcome": outcome, "packages": sum.Packages, "packagesFailed": sum.PackagesFailed,
		"itemsStored": sum.ItemsStored, "bytesStored": sum.BytesStored, "discoveryComplete": sum.DiscoveryComplete, "job": p.fence.JobID,
		"versionsSkipped": skipped,
	})
	if boundNew {
		p.mu.Lock()
		v := p.reached
		p.mu.Unlock()
		if v.kind == "" {
			v.kind = BoundBytes
		}
		p.record(ctx, audit.EventMirrorBoundReached, audit.Success, "", map[string]any{"bound": v.kind, "usedBytes": v.used, "limitBytes": v.limit})
	}
	result := map[string]any{
		"outcome": outcome, "kind": sum.Kind, "method": method, "packages": sum.Packages, "packagesFailed": sum.PackagesFailed,
		"itemsStored": sum.ItemsStored, "bytesStored": sum.BytesStored, "discoveryComplete": sum.DiscoveryComplete, "versionsSkipped": skipped,
	}
	if o.reason != "" {
		result["reason"] = o.reason
	}
	return p.res.SetResult(result)
}

// shutdownEnd ends the attempt of a pass whose requests the process's shutdown cancelled: nothing is written, and the job is
// released with its attempt unchanged, as if its own context had ended (R-REPO-053 drain, Q-ARCH-313). The framework cancels the
// job's context a few seconds before the deadline; the attempt waits for that, for a minute at most, and returns the cause.
func (p *pass) shutdownEnd(ctx context.Context) error {
	_ = p.e.o.Clock.Sleep(ctx, time.Minute)
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	return ErrShuttingDown
}

// deferredEnd ends the job of an attempt that met a long rate-limit wait: the state was written when the wait began, the
// pass stays, and the result says until when (R-REPO-054).
func (p *pass) deferredEnd() error {
	p.mu.Lock()
	until := p.deferUntil
	p.mu.Unlock()
	p.m.pass(string(p.kind), OutcomeDeferred)
	return p.res.SetResult(map[string]string{"deferred": "rate_limited", "until": until.UTC().Format(time.RFC3339)})
}

// movedEnd ends the attempt of a repository that has another remote.url (R-REPO-053, Q-REPO-131350). An update that found the attempt
// running cleared the state and took the hold, so nothing is written here; one before the claim left the hold, and what the attempt wrote
// is cleared with it.
func (p *pass) movedEnd(ctx context.Context) error {
	return p.end(ctx, OutcomeStopped, endOpts{clearPending: true, clearBound: true, moved: true, next: p.e.o.Clock.Now(), reason: "configuration_changed"})
}

// fenceLost ends the job of an attempt that lost its hold: to an update that gave the repository another remote.url, or to another job,
// and then nothing more is written (Q-ARCH-287).
func (p *pass) fenceLost(ctx context.Context) error {
	repo, _ := p.current()
	if now, err := repository.ReadStored(ctx, p.e.o.Repos, p.id, repo.Version); err == nil && p.moved(now) {
		return p.movedEnd(ctx)
	}
	p.m.pass(string(p.kind), OutcomeStopped)
	p.log.Warn("the pass is owned by another job; this job stops without writing")
	return p.res.SetResult(map[string]string{"outcome": OutcomeStopped, "reason": "fence_lost"})
}

// fail records a failure of the pass itself: the error and the count in the state, the next attempt after the back-off, the
// event. The pass in progress stays; the job ends with the error (R-REPO-053 errors, Q-REPO-136).
func (p *pass) fail(ctx context.Context, cause error) error {
	code := CodeInternal
	var pe *passError
	if errors.As(cause, &pe) {
		code = pe.code
	}
	msg := sanitize(jobs.CallerDetail(cause)) // the code and the detail of an errs.Error; its cause goes to the log alone
	now := p.e.o.Clock.Now()
	f, err := p.e.o.Store.RecordFailure(ctx, p.fence, now, code, msg, JitterFactor(p.e.o.Jitter.Float64()))
	if errors.Is(err, ErrFenceLost) {
		return p.fenceLost(ctx)
	}
	out := fmt.Errorf("mirror pass failed (%s): %s", code, msg)
	if err != nil {
		p.log.Error("the failure of the pass is not recorded", "error", err)
		return out
	}
	p.m.pass(string(p.kind), OutcomeFailed)
	p.record(ctx, audit.EventMirrorPassFailed, audit.Failure, code, map[string]any{
		"code": code, "failures": f.Failures, "nextPassAt": f.NextPassAt.UTC().Format(time.RFC3339), "job": p.fence.JobID,
	})
	p.log.Warn("the pass failed", "code", code, "failures", f.Failures, "next", f.NextPassAt, "error", sanitize(cause.Error()))
	return out
}

var urlPattern = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://[^\s"'<>)\]]+`)

// sanitize removes what a message may not show: a URL becomes its host, so that no path, query or credential is kept
// (R-REPO-056: the message names hosts, never a URL or a credential), and the log scrubber takes what stands outside a URL (a
// Quader token, an Authorization value). The stored text, its log line and its event carry the result.
func sanitize(msg string) string {
	return observability.Scrub(urlPattern.ReplaceAllStringFunc(msg, func(s string) string {
		if u, err := url.Parse(s); err == nil && u.Hostname() != "" {
			return u.Hostname()
		}
		return "<url>"
	}))
}

// reachedKind is the bound the attempt ended at; bytes when none was recorded.
func (p *pass) reachedKind() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.reached.kind == "" {
		return BoundBytes
	}
	return p.reached.kind
}
