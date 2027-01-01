package formathost

import (
	"context"
	"errors"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/mirror"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/remotecuration"
)

// Why a document that a copy's closure needs renewed was not (storage.md R-STOR-019, formats/pypi.md Q-PYPI-7170): the page of a project a
// PyPI remote stores, past its period. The closure asks through the remote's background upstream and not through a route, so the failure
// comes from here; it is classified and worded by the functions of copy_fetch.go, as a file's failed fetch.
//
//	closure ──▶ Renew: the engine's error, or why it answered the stored document ──▶ copyFetchFailure, copyFetchWords ──▶ copyAskFailed
//	                                                                                                                       │
//	refusal of the format (its code and what the copy lacks, this error its cause) ──▶ Hooks.VersionClosure: text and Fetch ◀──┘

// copyAskFailed is the classified failure of a copy's own request to the upstream: why says what happened and whether another copy can
// help. A format puts it under its refusal as the cause.
type copyAskFailed struct {
	why   string
	fetch items.CopyFetchFailure
	err   error
}

func (e *copyAskFailed) Error() string { return "the document was not renewed: " + e.err.Error() }

func (e *copyAskFailed) Unwrap() error { return e.err }

// closurePath is an item of a format's closure as the item store plans it. A refusal whose cause is a failed request of the copy's own says
// why after the format's sentence, and carries the failure.
func closurePath(c formats.ClosureItem) items.ClosurePath {
	p := items.ClosurePath{Source: c.Source, Target: c.Target, Refusal: c.Refusal, Document: c.Document, Read: c.Read}
	var failed *copyAskFailed
	if ee, ok := errs.As(c.Refusal); ok && errors.As(c.Refusal, &failed) {
		p.Refusal = errs.E(ee.Kind, ee.Code, ee.Detail+" "+failed.why, errs.WithCause(failed))
		p.Fetch = &failed.fetch
	}
	return p
}

// Renew is Document for a caller that needs the stored document renewed and has none to serve it stale to: found is false where the upstream
// answered that it has none, and err says why the document was not renewed, also where the engine answered the stored one for it. The error
// is classified as the failed fetch of a copy; one of the caller's own context, which ended, is that context's. It is an optional
// capability of the upstream of a background run: a caller asserts it.
func (b *backgroundUpstream) Renew(ctx context.Context, path, variant string) (found bool, err error) {
	asked, why := ctx, error(nil)
	err = b.do(ctx, false, func(c context.Context, u *passUpstream) (e error) {
		asked = proxy.WithAttemptLog(c)
		log := proxy.AttemptLogOf(asked)
		_, _, found, e = u.document(asked, path, variant)
		switch {
		case e == nil:
			why = log.Unrenewed()
		case c.Err() == nil:
			why = e // the window repeats a wait and a rate limit: this is what the time ran out over
		case log.Sent():
			why = unanswered()
		}
		return e
	})
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		return false, ctx.Err()
	case err != nil && why == nil:
		why = errs.E(errs.Unavailable, errs.CodeServerBusy, "Other requests to "+b.now().repo.Name.String()+" ran for as long as a copy waits, and this one was not sent.")
	case why == nil:
		return found, nil
	}
	return false, b.renewFailed(asked, path, ownWait(b.now().repo.Name.String(), why))
}

// unanswered is the error of a request that was sent and had no answer when the copy's time was over: the connection's failure, as the
// engine's own timeout.
func unanswered() error {
	return errs.E(errs.UpstreamTimeout, errs.CodeUpstreamTimeout, "The upstream had not answered when the time was over that Quader gives this request in a copy; it may only be slow.",
		errs.WithCause(&proxy.Exchange{Step: remotecuration.StepRequest}))
}

// ownWait is the error of a background request that waited inside Quader and got no turn before the copy's time ran out, in words for the
// copy's caller; any other error is returned as it is. A pre-emption is Quader's doing, and only the pace knows when a turn comes.
func ownWait(repo string, err error) error {
	var w *mirror.WaitError
	switch {
	case errors.Is(err, mirror.ErrPreempted):
		return errs.E(errs.Unavailable, errs.CodeServerBusy, "Clients' downloads took the turn of the copy's request to "+repo+".")
	case !errors.As(err, &w):
		return err
	}
	switch w.Reason {
	case proxy.WaitPace:
		return errs.E(errs.Unavailable, errs.CodeUpstreamPaced, "The settings of "+repo+" limit how many requests a minute it sends, and none was free in time.",
			errs.WithRetryAfter(w.After))
	case proxy.WaitCircuitOpen:
		return errs.E(errs.Unavailable, errs.CodeUpstreamAssumedOffline, "Quader holds the upstream as unavailable for now, after repeated failures.")
	case proxy.WaitUpstreamPause:
		return errs.E(errs.Unavailable, errs.CodeUpstreamPause, "The upstream asked Quader to wait before it asks again. Nothing was sent.")
	}
	return errs.E(errs.Unavailable, errs.CodeServerBusy, "This replica had no room for the answer in the time a copy waits.")
}

// renewFailed classifies and words err, and logs one inside Quader, of which its caller reads nothing else.
func (b *backgroundUpstream) renewFailed(ctx context.Context, path string, err error) error {
	u := b.now()
	d, f := copyFetchFailure(ctx, err)
	if errs.KindOf(err) == errs.Internal {
		u.m.h.o.Log.ErrorContext(ctx, "a copy could not renew a document of its source remote",
			"repository", u.repo.Name.String(), "path", path, "error", observability.Scrub(err.Error()))
	}
	return &copyAskFailed{why: copyFetchWords(d, err, u.base.String()) + " " + copyFetchFollows(f), fetch: f, err: err}
}
