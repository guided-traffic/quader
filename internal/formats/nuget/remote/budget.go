package remote

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/workmem"
)

// Budget bounds what one rendering reads of an upstream's registration (Q-NUGET-83): the
// inflated bytes of the index and of every page it reads, together, and the leaves. The bound of
// R-ARCH-028 on one document held in memory applies to the whole rendering, not to each of its
// documents, so an index of many pages costs no more memory than one document of that size. It
// charges what it reads to the work memory of the request (Q-NUGET-265) until Release. A
// Budget is used by one goroutine; the virtual merge shares one over its remote members.
type Budget struct {
	limit  int64 // the bytes of the whole rendering
	bytes  int64 // what is left of them
	leaves int
	m      *workmem.Meter
	parts  []*Budget
}

// NewBudget returns the budget of one rendering for the work of ctx: bytes inflated bytes and
// MaxLeaves leaves. Its caller releases it once what was read is garbage.
func NewBudget(ctx context.Context, bytes int64) *Budget {
	return &Budget{limit: bytes, bytes: bytes, leaves: MaxLeaves, m: NewMeter(ctx)}
}

// Meter is what the budget's documents are charged to.
func (b *Budget) Meter() *workmem.Meter { return b.m }

// Release gives back the memory the budget and its parts charged.
func (b *Budget) Release() {
	b.m.Release()
	for _, p := range b.parts {
		p.Release()
	}
}

// Part returns a budget over what is left of b, for a member of a merge: the member's reads count
// in b once they are kept (Keep). A member that is left out is released instead, and b is as it was.
func (b *Budget) Part(ctx context.Context) *Budget {
	return &Budget{limit: b.limit, bytes: b.bytes, leaves: b.leaves, m: NewMeter(ctx)}
}

// Keep spends what the part p read. The memory p charged stays charged until b's Release.
func (b *Budget) Keep(p *Budget) {
	b.bytes, b.leaves, b.parts = p.bytes, p.leaves, append(b.parts, p)
}

// Index reads a stored registration index within the budget.
func (b *Budget) Index(doc []byte) (*Index, error) {
	plain, err := b.decode(doc)
	if err != nil {
		return nil, err
	}
	idx, err := parseIndex(plain, b.leaves, b.m)
	if err != nil {
		return nil, err
	}
	for _, p := range idx.Pages {
		b.leaves -= len(p.Leaves)
	}
	return idx, nil
}

// Page reads a stored registration page within the budget.
func (b *Budget) Page(doc []byte) ([]Leaf, error) {
	plain, err := b.decode(doc)
	if err != nil {
		return nil, err
	}
	leaves, err := parsePage(plain, b.leaves, b.m)
	if err != nil {
		return nil, err
	}
	b.leaves -= len(leaves)
	return leaves, nil
}

// crossed is the mark of the whole budget for err, the refusal of a document at what was left of it.
func (b *Budget) crossed(err error) errs.Option {
	seen, _ := errs.BoundOf(err)
	return errs.WithBound(errs.BoundUpstreamDocumentBytes, b.limit, b.limit-b.bytes+seen.Value)
}

// decode inflates a document within what is left of the bytes and spends them.
func (b *Budget) decode(doc []byte) ([]byte, error) {
	plain, err := decode(doc, b.bytes, b.m)
	if e, ok := errs.As(err); ok && e.Code == errs.CodeUpstreamItemTooLarge {
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge,
			"The upstream's registration index and the pages it lists are together larger than the limit of documents held in memory.", b.crossed(err))
	}
	if err != nil {
		return nil, err
	}
	b.bytes -= int64(len(plain))
	return plain, nil
}
