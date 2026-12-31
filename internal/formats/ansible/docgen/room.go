package docgen

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/formats/yamlscan"
	"github.com/guided-traffic/quader/internal/workmem"
)

const (
	// roomStep is what the texts a pass keeps are charged by.
	roomStep = 64 << 10
	// expandStep is how many nodes of an expanded copy are charged at a time.
	expandStep = 256
	// itemBytes is the fixed part of an item of a result: its struct, its name and the headers of its texts.
	itemBytes = 256
)

// room charges what a pass over the texts of an archive or of an entry holds to the work memory of the request or the job it runs for
// (Q-ARCH-1080, Q-ANS-175): the texts it keeps, and the tree of each text before it is built. The guard's refusal
// is kept: every later charge gets it at once, and the pass ends with it. What the pass returns stays charged (result). A room is for one
// goroutine.
type room struct {
	ctx   context.Context //nolint:containedctx // for the charges alone; no loop asks it (Q-ANS-175)
	texts *workmem.Meter
	now   int64 // the texts kept or reserved
	most  int64 // the most they were at once, which is what texts holds
	trees []func()
	kept  []func()
	err   error
	// copies and copiedText are the nodes and the bytes of text the aliases of the pass's texts copied so far (copied).
	copies, copiedText int
}

func newRoom(ctx context.Context) *room {
	return &room{ctx: ctx, texts: workmem.NewMeter(ctx, roomStep)}
}

// hold charges n bytes of a text that is kept, before it is read; false is the guard's refusal. What was charged stays until the pass
// ends, so a text that takes the place of a dropped one costs nothing more.
func (r *room) hold(n int64) bool {
	r.now += n
	if r.err == nil && r.now > r.most {
		if r.err = r.texts.Add(r.now - r.most); r.err == nil {
			r.most = r.now
		}
	}
	return r.err == nil
}

// dropped says that n bytes of the texts are kept no longer.
func (r *room) dropped(n int64) { r.now -= n }

// charge charges n bytes of what is built of a text, given back by drop or, after keep, when the pass ends.
func (r *room) charge(n int64) error {
	if r.err != nil {
		return r.err
	}
	release, err := workmem.Charge(r.ctx, n)
	if err != nil {
		r.err = err
		return err
	}
	r.trees = append(r.trees, release)
	return nil
}

// tree charges the tree of a YAML text of n bytes with the given count of indicators.
func (r *room) tree(n, indicators int) error { return r.charge(yamlscan.TreeCost(n, indicators)) }

// copied counts a node that an alias copies, with n bytes of text; false is a pass past maxCopiedNodes or maxCopiedText, which stays so for
// every later copy.
func (r *room) copied(n int) bool {
	r.copies++
	r.copiedText += n
	return r.copies <= maxCopiedNodes && r.copiedText <= maxCopiedText
}

// mark is the place of the next charge, for drop and keep.
func (r *room) mark() int { return len(r.trees) }

// drop gives back what was charged since mark, once the trees are shaped.
func (r *room) drop(mark int) {
	for _, release := range r.trees[mark:] {
		release()
	}
	r.trees = r.trees[:mark]
}

// keep leaves what was charged since mark charged until the pass ends, for a shape that is kept: the charge of its tree is above what the
// shape holds.
func (r *room) keep(mark int) {
	r.kept = append(r.kept, r.trees[mark:]...)
	r.trees = r.trees[:mark]
}

// result charges what a pass returns, n bytes of text in the given number of items, before the pass gives back what it holds itself. It is
// never given back: the request holds the result until it is stored, and ends then.
func (r *room) result(n int64, items int) error {
	if r.err == nil {
		_, r.err = workmem.Charge(r.ctx, n+int64(items)*itemBytes)
	}
	return r.err
}

// textsSize is the size of an archive's texts for result.
func textsSize(t rows.ArchiveTexts) (n int64, items int) {
	if t.Changelog != nil {
		n, items = int64(len(t.Changelog.Body)), 1
	}
	for _, f := range t.Fragments {
		n += int64(len(f.Doc))
	}
	for _, r := range t.Roles {
		n += int64(len(r.Doc) + len(r.Short) + len(r.SearchText))
	}
	return n, items + len(t.Fragments) + len(t.Roles)
}

// setSize is the size of a set for result.
func setSize(d *rows.DocSet) (n int64, items int) {
	n = d.TextBytes()
	if d.Changelog != nil {
		n += int64(len(d.Changelog.Body))
	}
	for _, e := range d.Entries {
		n += int64(len(e.ShortDescription) + len(e.SearchText))
	}
	return n, 1 + len(d.Files) + len(d.Entries) + len(d.Fragments) + len(d.Warnings)
}

// close gives everything back. A second call gives nothing back.
func (r *room) close() {
	r.drop(0)
	for _, release := range r.kept {
		release()
	}
	r.kept = nil
	r.texts.Release()
}
