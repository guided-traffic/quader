package formats

import (
	"context"
	"sync/atomic"

	"github.com/guided-traffic/quader/internal/errs"
)

// What a format's gate finds in rows that a document the object store did not take would have written (repositories-and-proxy.md
// Q-REPO-15560):
//
//	gate ─▶ document, marked NotStored ─▶ rows: nothing ─▶ 404 ─▶ the document's refusal, 507 or 503
//	                                            └─ a row that refuses ─▶ that refusal stands

// unstoredNote holds the refusal of the first document without rows that a gate read.
type unstoredNote struct{ refusal atomic.Pointer[error] }

type unstoredKey struct{}

// GateOverUnstored runs the gate of a file ([RemoteAdapter.BeforeArtifact], [FactsGate]) on a context that notes the documents it reads
// ([NoteUnstored]), and returns its answer. A 404 of the gate after a document the object store did not take does not say that the upstream
// lacks the file: it is that document's refusal. An answer that is no 404 stands, and so does one whose 404 is the upstream's own or the
// cache's alone.
func GateOverUnstored(ctx context.Context, gate func(context.Context) error) error {
	n := &unstoredNote{}
	err := gate(context.WithValue(ctx, unstoredKey{}, n))
	if refusal := n.refusal.Load(); refusal != nil && errs.IsUpstreamNotFound(err) && !errs.IsAbsent(err) {
		return *refusal
	}
	return err
}

// NoteUnstored tells the gate whose context ctx is that doc was handed to it. A [RemoteFetcher] calls it for every document it returns.
func NoteUnstored(ctx context.Context, doc *RemoteDocument) {
	if n, ok := ctx.Value(unstoredKey{}).(*unstoredNote); ok && doc.RowsMissing() != nil {
		refusal := doc.RowsMissing()
		n.refusal.CompareAndSwap(nil, &refusal)
	}
}
