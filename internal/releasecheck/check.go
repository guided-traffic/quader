package releasecheck

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/outbound"
)

const (
	// Task is the name of the task and of its kind.
	Task = "release-check"
	// Schedule is the task's default schedule: once a day.
	Schedule = "38 4 * * *"
	// UserAgent is the whole User-Agent of the request: the product's name and no version (Q-OPS-2260).
	UserAgent = "quader"
)

// The reasons of a failed check that are not a connection's ([outbound.FailureReason]).
const (
	ReasonStatus     = "http_status"
	ReasonTooLarge   = "too_large"
	ReasonUnreadable = "unreadable"
)

// Kind is the task's kind: queue maintenance, exclusive. A failed check is an outcome and is not tried again before the next day; the
// attempts are for a run whose outcome could not be stored.
var Kind = jobs.DeclareKind(Task, jobs.KindSpec{Queue: "maintenance", DedupMode: jobs.Exclusive, MaxAttempts: 3})

// Wake enqueues a check in tx; one that is queued or running already is enough.
func Wake(ctx context.Context, tx meta.Tx) error {
	if _, err := jobs.EnqueueTx(ctx, tx, Kind, jobs.EnqueueSpec{DedupKey: Task}); err != nil {
		return fmt.Errorf("wake %s: %w", Task, err)
	}
	return nil
}

// Result is the outcome of the last attempt and what the last successful one found.
type Result struct {
	// CheckedAt is when the last attempt ended; By the version of the replica that made it.
	CheckedAt time.Time
	By        string
	// Reason is why the last attempt failed, "" when it did not; Status the answer's code of ReasonStatus.
	Reason string
	Status int
	// Newest is what the last successful attempt found; its Version is "" while none succeeded.
	Newest Release
}

// Store keeps the switch and the result where every replica reads them; internal/sysstate implements it.
type Store interface {
	// ReleaseCheckEnabled reports whether the check may run.
	ReleaseCheckEnabled(ctx context.Context) (bool, error)
	// StoreReleaseCheck keeps the outcome of an attempt; an outcome with a Reason keeps the version an earlier one found.
	StoreReleaseCheck(ctx context.Context, r Result) error
}

// Checker makes one check.
type Checker struct {
	Store Store
	// Client is the outbound client of the purpose release_check; URL the index it reads.
	Client *http.Client
	URL    string
	// Running is the version of this binary.
	Running string
	Log     *slog.Logger
	Now     func() time.Time
}

// Run makes a check while the switch is on: it reads the index, keeps the outcome and writes one log record. A failed check is an
// outcome, not an error, so the job is not tried again before its next slot.
func (c *Checker) Run(ctx context.Context) (Result, bool, error) {
	on, err := c.Store.ReleaseCheckEnabled(ctx)
	if err != nil || !on {
		return Result{}, false, err
	}
	r := Result{By: c.Running}
	newest, err := c.fetch(ctx, &r)
	if ctx.Err() != nil {
		return Result{}, false, context.Cause(ctx) // the replica stops: no outcome
	}
	r.CheckedAt, r.Newest = c.Now().UTC(), newest
	switch {
	case err != nil:
		c.Log.WarnContext(ctx, "the newest released version could not be looked up", "reason", r.Reason, "error", observability.Scrub(err.Error()))
	default:
		c.Log.InfoContext(ctx, "the newest released version was looked up", "newest", newest.Version, "running", c.Running)
	}
	return r, true, c.Store.StoreReleaseCheck(ctx, r)
}

// fetch reads the index and notes in r why it could not.
func (c *Checker) fetch(ctx context.Context, r *Result) (Release, error) {
	// The check writes its one record itself, so the request's own goes to DEBUG; a redirect is followed on the index's host alone.
	ctx = outbound.WithCall(outbound.WithSameHostRedirects(ctx), outbound.Call{Quiet: func(int, error) bool { return true }})
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL, nil)
	if err != nil {
		r.Reason = outbound.ReasonRequestFailed
		return Release{}, err
	}
	req.Header.Set("User-Agent", UserAgent)
	resp, err := c.Client.Do(req)
	if err != nil {
		r.Reason = outbound.FailureReason(err)
		return Release{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		r.Reason, r.Status = ReasonStatus, resp.StatusCode
		return Release{}, fmt.Errorf("the chart repository answered %d", resp.StatusCode)
	}
	doc, err := io.ReadAll(io.LimitReader(resp.Body, MaxIndexBytes+1))
	if err != nil {
		r.Reason = outbound.FailureReason(err)
		return Release{}, err
	}
	newest, err := Newest(doc)
	switch {
	case errors.Is(err, ErrTooLarge):
		r.Reason = ReasonTooLarge
	case err != nil:
		r.Reason = ReasonUnreadable
	}
	return newest, err
}
