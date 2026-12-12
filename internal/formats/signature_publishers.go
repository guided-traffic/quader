package formats

import "context"

// SignaturePublishers is the optional interface of a format whose publisher statement (signatures.md R-SIG-080) is kept in its own rows
// and not in the bytes a detector is handed: npm's version `repository`, in the stored manifest of a local version (R-SIG-084).
// [SignatureAdapter.Detect] reads only those bytes; the core calls Publishers after it, in the transaction that records the event's
// candidates, so a row the commit's own hook wrote is seen, and stores what it set. A format without it hands what Detect named
// (ADR-445).
type SignaturePublishers interface {
	// Publishers sets the Publisher of the candidates Detect named for ev, in place, reading the format's data port data in tx. A
	// candidate whose subject the rows do not know keeps a nil statement. An error fails the record, as an error of the store does.
	Publishers(ctx context.Context, tx Tx, data any, ev SignatureEvent, cands []SignatureCandidate) error
}
