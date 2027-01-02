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
	// Unstored is the object store's error for a part it did not take of a body that was read to its end all the same, nil for none.
	Unstored() error
	// Keep leaves the stage of an unstored fill, whose body was accepted, to the next fill of the item; without it, Close aborts it.
	Keep()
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
// keeps proxy.staged_fills.read_window in the spool, on the share of the caller that leads the fetch (R-STOR-118, Q-REPO-77140). It
// decides, once, how the first client of the whole file has the body: from the window, which then waits for it ([fetcher.ledWindow]), or
// from the returned stream, beside which the others read the window. The window is nil for a file that is spooled whole or not offered
// ([fetcher.offers]), and where the spool has no room: the file is staged without, and everybody but a streamed client waits for the
// stored one.
func (f *fetcher) offerWindow(ctx context.Context, resp *http.Response) (*blob.Window, *stream) {
	size, length := int64(f.e.o.Config.StagedFills.ReadWindow), resp.ContentLength
	if f.e.o.Spool == nil || length <= f.res.from || !f.stages(length) || !f.offers(length) {
		size = 0
	}
	if !f.tees(length) {
		w := f.window(size, length)
		if w != nil {
			f.arrives(w, resp, w)
		}
		return w, nil
	}
	if w := f.ledWindow(ctx, size, resp); w != nil {
		return w, nil
	}
	tee := f.begin(resp)
	w := f.window(size, length)
	if w != nil {
		f.arrives(w, resp, nil)
	}
	return w, tee
}

// ledWindow offers the window whose writer waits for the first client (Q-REPO-102450), nil where that one does not read the file while it
// arrives, and where its part of the spool has no room for a window that is kept for it. A window of less than the withheld tail would
// stand still with its leader, who waits there for the end of the file.
func (f *fetcher) ledWindow(ctx context.Context, size int64, resp *http.Response) *blob.Window {
	if size < withheldTail || !f.fl.leaderWaits() {
		return nil
	}
	l, err := f.e.o.Spool.LedWindow(ctx, f.e.now, resp.ContentLength, size, f.rq.spoolKey())
	if err != nil {
		return nil
	}
	if f.arrives(l.Window, resp, l); !f.leaderReads {
		l.LetGo() // it has left meanwhile
	}
	return l.Window
}

// window is a window of size bytes that waits for nobody, nil for size 0 and where the spool has no room for it.
func (f *fetcher) window(size, length int64) *blob.Window {
	if size == 0 {
		return nil
	}
	w, err := f.e.o.Spool.Window(length, f.res.from, size, f.rq.spoolKey(), f.part.Bytes())
	if err != nil {
		f.e.m.stagedWindow.WithLabelValues(windowNone).Inc()
		if f.e.throttle("staged_window", time.Minute) {
			f.e.log.Debug("a remote fill is staged without a read window: the spool has no room for one", "repo", f.rq.Remote.Repo.Name, "path", f.rq.Path, "error", err)
		}
		return nil
	}
	return w
}

// pacedNow says that the request that leads the fetch paces its body now: its client is written to, its caller's rate holds, or the
// window waits for its client's place.
func (f *fetcher) pacedNow() bool { return f.tee != nil || f.paced || f.win.Waiting() }

// slowedByLeader says that the fetch waited for its own client for more than half of the time since the body began: in its writes to it, or
// for its place in the window (Q-REPO-31370).
func (f *fetcher) slowedByLeader() bool {
	waited, of := f.win.Waited()
	return waited > of/2 || f.st.stream.slowed()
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
		most := f.e.o.Stager.PartSize() * stagedMaxParts
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge,
			"The upstream item is larger than 10,000 parts of "+strconv.FormatInt(f.e.o.Stager.PartSize(), 10)+
				" bytes, the most a fill staged in the object store holds; an operator raises storage.uploads.part_size.", errs.WithCause(err),
			errs.WithBound(errs.BoundStagedFillPartsBytes, most, most+1))
	}
	return err
}

// commitStaged finalizes a staged fill: the item commit of spec runs on the staged blob, and the end of the fill's session is written in
// its transaction after spec's own Extra (R-STOR-118). It returns what the item commit returned; the staged blob stays while the commit is
// repeated ([commitInspected]). A fill the object store did not take has nothing to commit: its error is the answer.
func commitStaged(ctx context.Context, its ItemStore, fill stagedFill, rq Request, spec items.CommitSpec) (items.CommitResult, error) {
	var out items.CommitResult
	if err := fill.Unstored(); err != nil {
		return out, err
	}
	extra, hashed := spec.Extra, spec.Spooled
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
		out, cerr = commitInspected(ctx, rq, hashed, spec, its.Commit)
		return cerr
	})
	return out, err
}
