package formattest

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/workmem"
)

// WorkLedger stands in for a request's ticket of the memory guard (architecture.md R-ARCH-005 step 4): it records what a format charges
// for its work and what of it is given back. It is for one goroutine.
type WorkLedger struct {
	// Charged is everything charged so far, Held what of it was not given back.
	Charged, Held int64
	// Refuse answers every charge as the guard answers one it has no room for.
	Refuse bool
	// Refused counts the charges it answered so.
	Refused int
}

// In returns ctx with the ledger as its ticket.
func (l *WorkLedger) In(ctx context.Context) context.Context { return workmem.With(ctx, l) }

// ChargeWork implements [workmem.Charger].
func (l *WorkLedger) ChargeWork(_ context.Context, n int64) (func(), error) {
	if l.Refuse {
		l.Refused++
		return nil, errs.E(errs.Unavailable, errs.CodeServerBusy, "The replica is at the limit of what its memory holds; retry.")
	}
	l.Charged += n
	l.Held += n
	return func() { l.Held -= n }, nil
}
