package formats

import "github.com/guided-traffic/quader/internal/errs"

// DocumentRead is what a format read from a document its repository stores, before a transaction that needs it (architecture.md R-ARCH-019,
// Q-ARCH-150040): no object-store call runs inside a transaction, so a [FillInspector] reads the document for the commit hook and a
// [VersionCopier] for the copier, and the hook compares the document's digest, which is in its row:
//
//	InspectFill, VersionClosure ─▶ the document's bytes ─▶ DocumentRead: what the hook needs of them, the document's digest
//	OnCommit, OnItemsCopied     ─▶ the digest of the row ─▶ Of: the same ─▶ the value
//	                                                         another     ─▶ errs.DocumentChanged: the transaction is given up, the document
//	                                                                        read again and the transaction repeated, errs.DocumentTries in all
type DocumentRead[T any] struct {
	Value T
	// SHA256 is the digest of the document that was read; zero where the repository stored none.
	SHA256 [32]byte
	// Err is why a stored document could not be read. The hook returns it: the failure is Quader's own, not the upstream's, which an error of
	// InspectFill would be answered as.
	Err error
}

// Of is the value for a hook whose transaction finds the digest stored for the document, zero for none; it takes what the data port
// answers. A document that was replaced since it was read gives no value, whatever its read said.
func (r DocumentRead[T]) Of(stored [32]byte, err error) (T, error) {
	var none T
	switch {
	case err != nil:
		return none, err
	case stored != r.SHA256:
		return none, errs.DocumentChanged()
	case r.Err != nil:
		return none, r.Err
	}
	return r.Value, nil
}
