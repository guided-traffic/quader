package formattest

import (
	"context"
	"sync"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/workmem"
)

// WorkLedger stands in for a request's ticket of the memory guard (architecture.md R-ARCH-005 step 4): it records what a format charges
// for its work and what of it is given back. Goroutines may charge it side by side; its fields are read once the work is done, Now while it
// goes on.
type WorkLedger struct {
	mu sync.Mutex
	// Charged is everything charged so far, Held what of it was not given back.
	Charged, Held int64
	// Refuse answers every charge after the first Grants with Err, nil for what the guard answers where it has no room.
	Refuse bool
	Grants int
	Err    error
	// Asked counts the charges, Refused those it answered so.
	Asked, Refused int
}

// In returns ctx with the ledger as its ticket.
func (l *WorkLedger) In(ctx context.Context) context.Context { return workmem.With(ctx, l) }

// ChargeWork implements [workmem.Charger].
func (l *WorkLedger) ChargeWork(_ context.Context, n int64) (func(), error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.Asked++
	if l.Refuse && l.Asked > l.Grants {
		l.Refused++
		if l.Err != nil {
			return nil, l.Err
		}
		return nil, errs.E(errs.Unavailable, errs.CodeServerBusy, "The replica is at the limit of what its memory holds; retry.")
	}
	l.Charged += n
	l.Held += n
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.Held -= n
	}, nil
}

// Now returns Charged and Held while the work may go on.
func (l *WorkLedger) Now() (charged, held int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.Charged, l.Held
}

// JobLedger stands in for the ticket of a job's run (httpserver.MemoryGuard.Flight): it hands out a part for each step of the run
// ([workmem.Scope]) and records the most that was held at once. It is for one goroutine.
type JobLedger struct {
	WorkLedger
	// Most is the most that was held at once, Steps how many parts were handed out.
	Most  int64
	Steps int
}

var _ workmem.ScopeCharger = (*JobLedger)(nil)

// In returns ctx with the ledger as its ticket.
func (l *JobLedger) In(ctx context.Context) context.Context { return workmem.With(ctx, l) }

// ChargeWork implements [workmem.Charger].
func (l *JobLedger) ChargeWork(ctx context.Context, n int64) (func(), error) {
	release, err := l.WorkLedger.ChargeWork(ctx, n)
	_, held := l.Now()
	l.Most = max(l.Most, held)
	return release, err
}

// ChargeScope implements [workmem.ScopeCharger].
func (l *JobLedger) ChargeScope() (workmem.Charger, func()) {
	l.Steps++
	p := &jobStep{job: l}
	return p, p.end
}

// jobStep is one step of a job: its end gives back what is still charged to it, once.
type jobStep struct {
	job  *JobLedger
	open []func()
}

func (p *jobStep) ChargeWork(ctx context.Context, n int64) (func(), error) {
	release, err := p.job.ChargeWork(ctx, n)
	if err != nil {
		return nil, err
	}
	once := sync.OnceFunc(release)
	p.open = append(p.open, once)
	return once, nil
}

func (p *jobStep) ChargeScope() (workmem.Charger, func()) { return p.job.ChargeScope() }

func (p *jobStep) end() {
	for _, release := range p.open {
		release()
	}
	p.open = nil
}
