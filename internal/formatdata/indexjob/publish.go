package indexjob

import (
	"bytes"
	"context"
	"errors"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/formats/indexbuild"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/repository"
)

// Observer receives what the shared metrics of the index builds count (R-REPO-081): quader_index_builds_total,
// quader_index_build_seconds and quader_index_delay_seconds, which the composition root labels with the format and each call with the
// class of the repository (local or virtual).
type Observer interface {
	// Build is one build of one unit of a repository of class and its outcome (indexbuild.Outcome*); seconds the time it took.
	Build(class, outcome string, seconds float64)
	// Delay is the time from the first change a published generation covers to its commit.
	Delay(class string, seconds float64)
}

// Built reports a build that started at started to o; a nil o records nothing.
func Built(o Observer, class, outcome string, started time.Time) {
	if o != nil {
		o.Build(class, outcome, time.Since(started).Seconds())
	}
}

// Generated is a generated file of a build: its path, body, media type and the time it is dated with.
func Generated(path string, body []byte, media string, at time.Time) items.GeneratedFile {
	return items.GeneratedFile{Path: repository.Cleaned{Path: path}, Body: bytes.NewReader(body), Size: int64(len(body)), MediaType: media, ModifiedAt: at}
}

// Record writes a build's own rows in the publication's transaction. applied is false when a newer build has published the unit
// already; the publication then rolls back. It may run more than once (a restarted transaction).
type Record func(ctx context.Context, tx meta.Tx) (applied bool, err error)

// Publish publishes one generation of a unit through the item store's port (Q-STOR-182): the blobs of files are written before its
// transaction, which upserts the generated items, removes those at remove, runs record and lifts hold, the unit's as the
// build's snapshot read it, in one transaction per build (R-REPO-081). A newer build that published first is the outcome unchanged, not an
// error.
func Publish(
	ctx context.Context, pub items.Publisher, repo items.RepoRef, files []items.GeneratedFile, remove []repository.Cleaned, hold Hold, record Record,
) (string, error) {
	if pub == nil {
		return indexbuild.OutcomeFailed, errors.New("indexjob: the publication port is not available on this replica")
	}
	err := pub.Publish(ctx, repo, files, remove, func(ctx context.Context, tx meta.Tx) error {
		applied, err := record(ctx, tx)
		if err != nil {
			return err
		}
		if !applied {
			return items.ErrSuperseded
		}
		return hold.Lift(ctx, tx, repo.ID)
	})
	switch {
	case errors.Is(err, items.ErrSuperseded):
		return indexbuild.OutcomeUnchanged, nil
	case err != nil:
		return indexbuild.OutcomeFailed, err
	}
	return indexbuild.OutcomePublished, nil
}

// Sleep waits for d or until ctx ends.
func Sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// Reason is the reason a unit's failed build is recorded with, for the errors every format shares: interrupted for a build that was
// cancelled or ran out of time, [ReasonSpoolTooSmall] and [ReasonSpoolBusy] for one without temporary room, [ReasonStoreFull] and
// [ReasonStoreUnavailable] for one the object store is at fault for, else build_error.
func Reason(err error) string {
	// Before the context's errors: a call the store let run into its deadline holds one, while a build that was cancelled or ran out of
	// time gets the context's error alone.
	if r := storeReason(err); r != "" {
		return r
	}
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return "interrupted"
	case errors.Is(err, blob.ErrBeyondSpool):
		return ReasonSpoolTooSmall
	case errors.Is(err, blob.ErrSpoolFull):
		return ReasonSpoolBusy
	}
	return "build_error"
}
