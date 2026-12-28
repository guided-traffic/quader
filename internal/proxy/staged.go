package proxy

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/uploads"
)

// Stager stages a fill larger than one part in the object store as an upload session is (storage.md R-STOR-118, Q-STOR-711);
// *uploads.Service implements it.
type Stager interface {
	// PartSize is storage.uploads.part_size: a fill of at most this many bytes is spooled whole.
	PartSize() int64
	StageFill(ctx context.Context, repo int64, body io.Reader, o uploads.FillOptions) (*uploads.Fill, error)
	// StageMaxAge is proxy.staged_fills.stage_max_age; the others are the stage of a cut fill (resume.go, Q-STOR-851).
	StageMaxAge() time.Duration
	FindStages(ctx context.Context, repo int64, path string) ([]uploads.Stage, error)
	ClaimStage(ctx context.Context, st uploads.Stage) (uploads.Stage, bool, error)
	ReleaseStage(ctx context.Context, st uploads.Stage)
	DropStage(ctx context.Context, st uploads.Stage)
	ContinueStage(ctx context.Context, st uploads.Stage, body io.Reader, o uploads.FillOptions) (*uploads.Fill, error)
}

// stagedFill is what a fetch does with what the stager made of its body; *uploads.Fill is one.
type stagedFill interface {
	Staged() bool
	Spooled() *blob.Spooled
	Commit(ctx context.Context, commit uploads.CommitFunc) error
	Close() error
}

// stages says that the artifact's body goes through the stager: one whose announced length is above one part, or unknown and so maybe
// above it. A body the format's fill hook reads is spooled whole, since the hook reads it from the spool; so is every body on a replica
// without a stager, and none that is passed through, which the object store never receives (R-REPO-044).
func (f *fetcher) stages(contentLength int64) bool {
	return f.mayStage() && (f.res.continuing() || contentLength < 0 || contentLength > f.e.o.Stager.PartSize())
}

// offerWindow hands the file a fetch is about to stage to the requests that wait for its flight: its newest bytes, of which the replica
// keeps proxy.staged_fills.read_window in the spool, on the share of the caller that leads the fetch (R-STOR-118, Q-REPO-77140). A client
// the fetch writes to reads nothing of it. It is nil for a file that is spooled whole or not offered ([fetcher.offers]), and where the
// spool has no room: the file is staged without, and everybody but that client waits for the stored one.
func (f *fetcher) offerWindow(resp *http.Response, tees bool) *blob.Window {
	size, length := int64(f.e.o.Config.StagedFills.ReadWindow), resp.ContentLength
	if size == 0 || f.e.o.Spool == nil || length <= f.res.from || !f.stages(length) || !f.offers(length) {
		return nil
	}
	w, err := f.e.o.Spool.Window(length, f.res.from, size, f.rq.spoolKey())
	if err != nil {
		f.e.m.stagedWindow.WithLabelValues(windowNone).Inc()
		if f.e.throttle("staged_window", time.Minute) {
			f.e.log.Debug("a remote fill is staged without a read window: the spool has no room for one", "repo", f.rq.Remote.Repo.Name, "path", f.rq.Path, "error", err)
		}
		return nil
	}
	f.arrives(w, resp, !tees)
	return w
}

// hookTakesStaged says that the format's fill hook, if it has one for the path, reads the size and the digests alone ([StagedFill]).
func hookTakesStaged(rq Request) bool {
	if !inspects(rq) {
		return true
	}
	s, ok := rq.Adapter.(StagedFill)
	return ok && s.InspectsStagedFill(rq.Path)
}

// ingest reads the fetched body of an artifact (storage.md R-STOR-114, R-STOR-118): into the spool when it is at most one part, or when
// the replica stages nothing; otherwise as a staged fill, which the returned fill commits and its Close aborts. The spooled body of a
// staged fill carries its digests alone.
func (f *fetcher) ingest(ctx context.Context, body io.Reader, resp *http.Response) (*items.Spooled, stagedFill, error) {
	if !f.stages(resp.ContentLength) {
		sp, err := f.e.o.Items.Spool(ctx, body, items.IngestOptions{
			ContentLength: resp.ContentLength, Caller: f.rq.spoolKey(), Fill: true, Arriving: f.offer(resp),
		})
		return sp, nil, err
	}
	fill, err := f.ingestStaged(ctx, body, resp)
	if err != nil {
		return nil, nil, f.stagedFailure(err)
	}
	if !fill.Staged() {
		return fill.Spooled(), nil, nil // at most one part: the spooled body is the caller's to close
	}
	return fill.Spooled(), fill, nil
}

// stagedFailure turns the stager's refusal of a body beyond what 10,000 parts hold into the remote's refusal of a too large item:
// 502 upstream_item_too_large, final, naming the part size to raise.
func (f *fetcher) stagedFailure(err error) error {
	if ee, ok := errs.As(err); ok && ee.Kind == errs.TooLarge {
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge,
			"The upstream item is larger than 10,000 parts of "+strconv.FormatInt(f.e.o.Stager.PartSize(), 10)+
				" bytes, the most a fill staged in the object store holds; an operator raises storage.uploads.part_size.", errs.WithCause(err))
	}
	return err
}

// commitStaged finalizes a staged fill: the item commit of spec runs on the staged blob, and the end of the fill's session is written in
// its transaction after spec's own Extra (R-STOR-118). It returns what the item commit returned.
func commitStaged(ctx context.Context, its ItemStore, fill stagedFill, spec items.CommitSpec) (items.CommitResult, error) {
	var out items.CommitResult
	extra := spec.Extra
	err := fill.Commit(ctx, func(ctx context.Context, staged *blob.Spooled, markDone func(context.Context, meta.Tx, int64) error) error {
		spec.Spooled = staged
		spec.Extra = func(ctx context.Context, tx meta.Tx, ref items.Ref) error {
			if extra != nil {
				if err := extra(ctx, tx, ref); err != nil {
					return err
				}
			}
			return markDone(ctx, tx, ref.ID)
		}
		var cerr error
		out, cerr = its.Commit(ctx, spec)
		return cerr
	})
	return out, err
}
