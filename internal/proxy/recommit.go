package proxy

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
)

// A format's hook that reads a fetched file with a document its repository stores (an index file's line, a page's yank) reads the document
// where it inspects the file, before the commit's transaction, and compares its digest in it (architecture.md R-ARCH-019, Q-ARCH-150040).
// A document that was replaced in between gives the commit up, and the fetch inspects the same bytes again and repeats it. A body the
// format inspects is in the spool, and one of a staged fill is inspected by its digests alone ([StagedFill]), so nothing is asked of the
// upstream for it. Only a file whose digests were announced and whose hook reads the others' bytes ([UnlistedFill]) may be staged and need the
// hook after all: it gets the 503 at once.
//
//	InspectFill ─▶ commit ─▶ stored
//	    ▲            └─▶ errs.DocumentChanged ─┐
//	    └────── at most errs.DocumentTries ◀───┘ ─▶ 503, nothing stored

// inspectError is the format's refusal of a body it inspected again.
type inspectError struct{ err error }

func (e *inspectError) Error() string { return e.err.Error() }
func (e *inspectError) Unwrap() error { return e.err }

// commitInspected runs commit, which is one transaction of spec, and repeats it with a new inspection of sp while a stored document that the
// inspection read was replaced before it. The error of the last try is a retryable failure of Quader's own.
func commitInspected(ctx context.Context, rq Request, sp *items.Spooled, spec items.CommitSpec,
	commit func(ctx context.Context, spec items.CommitSpec) (items.CommitResult, error),
) (items.CommitResult, error) {
	for try := 1; ; try++ {
		out, err := commit(ctx, spec)
		if try == errs.DocumentTries || !errs.IsDocumentChanged(err) {
			return out, err
		}
		if u, ok := rq.Adapter.(UnlistedFill); ok && u.InspectsUnlistedFill(rq.Path) && !sp.Readable() {
			return out, err // staged without the hook, which cannot read it now: the next request fetches it anew
		}
		if spec.Payload, err = rq.Adapter.InspectFill(ctx, rq.Path, sp); err != nil {
			return items.CommitResult{}, &inspectError{err}
		}
	}
}
