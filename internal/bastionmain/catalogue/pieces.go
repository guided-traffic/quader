package catalogue

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"maps"
	"slices"

	"github.com/guided-traffic/quader/internal/bastion/cataloguebounds"
	"github.com/guided-traffic/quader/internal/bastion/iface"
)

const (
	// pieceBytes is how many raw bytes of a unit's documents are written at a time (Q-BAS-166520).
	pieceBytes = 8 << 20
	// WorkerMaxBytes is what one of the builder's workers holds of a unit's documents at most: the document in hand, and either its
	// compressed copy or the piece it does not fit (gzip adds a few bytes to what it cannot shrink). The chart counts it for every worker
	// (Q-HA-584). What reading an answer or a page of a list takes, the names of a list's rows, the compressed lists and the paths of the
	// unit, and the index of the run come on top.
	WorkerMaxBytes = 2 * cataloguebounds.DocumentMaxBytes
)

// pieces takes the documents of one unit as they are rendered and writes them a piece at a time, so that the builder never holds a unit
// whole (R-BAS-105). What names other documents, a package's lists, a folder's listing and the pages of an index, is held compressed
// (hold) and written by finish in one transaction with the deletions, the signature objects the unit names and its fingerprint: who
// reads the change list in between sees a version before a list names it, never the reverse. A document whose bytes are the kept ones is
// not written, and one whose path the grammar does not admit is left out (R-BAS-103): the table takes no longer path and a Bastion no
// other one, so one of them would stop its whole unit.
type pieces struct {
	r    *run
	unit string
	// part is set for a unit of which only some documents are rendered (renderLists, renderStates): no other path of it is deleted.
	part bool
	// old are the unit's rows before the run: each path's SHA-256, "" for a deleted one.
	old map[string]string
	// last is the highest number of the change list the unit holds as this writer knows it: the one read with old, then its own. Another
	// builder writes the unit at the same time when this one's job was given up and runs on, or the reverse; finish then sets no
	// fingerprint, since neither render knows the other's documents.
	last int64
	seen map[string]bool
	refs map[string]bool
	// piece are the documents of the next write, raw their size; held those that wait for finish.
	piece, held []Doc
	raw         int
	// lost is the first read of a part that failed in this render, without the paths it leaves out, inARow how many failed one after the
	// other (lose); failure is what is kept of the unit's failure, nil for a unit that stands whole.
	lost    error
	without []string
	inARow  int
	failure *Failure
}

// errOvertaken fails a unit another builder wrote during its render; it stands without a fingerprint, and the next run renders it.
var errOvertaken = errors.New("another run wrote the unit at the same time")

// open begins the writes of a unit. refs are the signature objects of the documents that stay as they are (part).
func (r *run) open(ctx context.Context, unit string, part bool, refs []string) (*pieces, error) {
	old, last, err := r.b.o.Store.UnitRows(ctx, r.reg.ID, unit)
	if err != nil {
		return nil, err
	}
	w := &pieces{r: r, unit: unit, part: part, old: old, last: last, seen: map[string]bool{}, refs: map[string]bool{}}
	for _, x := range refs {
		w.refs[x] = true
	}
	return w, nil
}

// add takes a document into the piece; a piece it does not fit is written first. nil, a document the main installation answers none for,
// is none.
func (w *pieces) add(ctx context.Context, d *rendered) error {
	if !w.moved(d) {
		return nil
	}
	if len(w.piece) > 0 && w.raw+len(d.body) > w.r.b.o.PieceBytes {
		last, err := w.r.b.o.Store.Put(ctx, w.r.reg.ID, w.unit, w.piece, nil, w.last)
		if err != nil {
			return err
		}
		w.last = last
		w.r.wrote(len(w.piece), 0)
		w.piece, w.raw = nil, 0
	}
	doc, err := NewDoc(d.path, d.body)
	if err != nil {
		return err
	}
	w.piece, w.raw = append(w.piece, doc), w.raw+len(d.body)
	return nil
}

// drop deletes paths of the unit at once, ahead of everything it renders.
func (w *pieces) drop(ctx context.Context, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	last, err := w.r.b.o.Store.Put(ctx, w.r.reg.ID, w.unit, nil, paths, w.last)
	if err != nil {
		return err
	}
	w.last = last
	for _, p := range paths {
		w.old[p] = ""
	}
	w.r.wrote(0, len(paths))
	return nil
}

// hold takes a document that names others; finish writes it after every one of them.
func (w *pieces) hold(d *rendered) error {
	if !w.moved(d) {
		return nil
	}
	doc, err := NewDoc(d.path, d.body)
	if err != nil {
		return err
	}
	w.held = append(w.held, doc)
	return nil
}

// moved records a document as one of the unit's and reports whether its bytes are not the kept ones. The first document of a path counts.
func (w *pieces) moved(d *rendered) bool {
	if d == nil || w.seen[d.path] {
		return false
	}
	if _, err := iface.ParseCataloguePath(d.path); err != nil {
		return false
	}
	w.seen[d.path] = true
	for _, x := range d.refs {
		w.refs[x] = true
	}
	sum := sha256.Sum256(d.body)
	return w.old[d.path] != hex.EncodeToString(sum[:])
}

// stay keeps the documents the unit holds at the paths match names, which this render could not read.
func (w *pieces) stay(match func(iface.CataloguePath) bool) {
	for at := range w.old {
		if p, err := iface.ParseCataloguePath(at); err == nil && match(p) {
			w.seen[at] = true
		}
	}
}

// gone are the paths the unit holds and this render has not, in their order; of a render of some documents those alone it could not read
// (lose).
func (w *pieces) gone() []string {
	var out []string
	if w.part {
		for _, p := range w.without {
			if w.old[p] != "" && !w.seen[p] {
				out = append(out, p)
			}
		}
		slices.Sort(out)
		return slices.Compact(out)
	}
	for p, sha := range w.old {
		if sha != "" && !w.seen[p] {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out
}

// finish writes what is left, the documents held, the deletions and the unit's fingerprint in one transaction (nil fp deletes the unit),
// and answers the signature objects the unit names, or errOvertaken.
func (w *pieces) finish(ctx context.Context, fp []byte) ([]string, error) {
	put, del := append(w.piece, w.held...), w.gone()
	refs := slices.AppendSeq(make([]string, 0, len(w.refs)), maps.Keys(w.refs))
	slices.Sort(refs)
	var u *Unit
	if fp != nil {
		u = &Unit{Fingerprint: fp, Refs: refs, Failure: w.failure}
	}
	alone, err := w.r.b.o.Store.Write(ctx, w.r.reg.ID, w.unit, put, del, w.last, u)
	if err != nil {
		return nil, err
	}
	w.r.wrote(len(put), len(del))
	if !alone && len(fp) > 0 {
		return nil, errOvertaken
	}
	return refs, nil
}

// wrote counts documents written and paths deleted.
func (r *run) wrote(put, del int) {
	if put+del == 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.changed = true
	r.rep.Documents += put
	r.rep.Deleted += del
}
