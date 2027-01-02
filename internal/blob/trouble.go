package blob

import (
	"github.com/guided-traffic/quader/internal/blob/object"
)

// Trouble is what of a failure is the object store's state and passes without a change of what was asked (storage.md Q-STOR-15330),
// ordered by how surely it does: of an error that joins several, the greatest counts.
type Trouble uint8

// The troubles of an object store.
const (
	// NoTrouble: the failure is none of the store's, or an answer that stays the same when asked again: a rejected credential, a missing
	// bucket, an object that is not there.
	NoTrouble Trouble = iota
	// TroubleCallFailed: a call to the store failed while its circuit was closed.
	TroubleCallFailed
	// TroubleCircuitOpen: the circuit of the connection is open, or this call opened it or was the probe that failed.
	TroubleCircuitOpen
	// TroubleFull: the store is full or over its quota.
	TroubleFull
)

// TroubleOf is the trouble of the object store that err holds anywhere in its tree, every branch of a joined error included.
func TroubleOf(err error) Trouble {
	if err == nil {
		return NoTrouble
	}
	worst := NoTrouble
	switch e := err.(type) { //nolint:errorlint // every node of the tree is looked at on its own
	case *object.StoreError:
		switch e.Kind {
		case object.KindFull:
			return TroubleFull
		case object.KindTransient:
			worst = TroubleCallFailed
		}
	case *retryHintError:
		// The circuit is open with this failure; of one that a retry does not mend, a rejected credential, that says nothing.
		if object.IsTransient(e.err) {
			worst = TroubleCircuitOpen
		}
	case interface{ Is(error) bool }:
		if e.Is(object.ErrCircuitOpen) {
			worst = TroubleCircuitOpen
		}
	default:
		if err == object.ErrCircuitOpen { //nolint:errorlint // as above
			worst = TroubleCircuitOpen
		}
	}
	switch u := err.(type) { //nolint:errorlint // as above
	case interface{ Unwrap() error }:
		return max(worst, TroubleOf(u.Unwrap()))
	case interface{ Unwrap() []error }:
		for _, b := range u.Unwrap() {
			worst = max(worst, TroubleOf(b))
		}
	}
	return worst
}
