package discover

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
)

// A reading of several folders of one remote (formats/conda.md Q-CONDA-69390): a channel's subdirs, an Alpine tree's directories. A
// folder the upstream refuses is skipped as one it does not have, if another folder was read in the same reading:
//
//	Document(form of a folder's index) ─▶ there, and current ─▶ a folder was read
//	Hold(refusal of a folder's every form) ─▶ held
//	Settle() ─▶ a folder was read                       ─▶ nil: the refused ones are skipped
//	         ─▶ only stored copies past their period    ─▶ Confirm: the upstream still serves one ─▶ nil
//	         ─▶ none was                                ─▶ the first refusal, nil without one
//	Refusal() ─▶ the first refusal, skipped or not: the answer where nothing was found of the one name asked for

// Dated is implemented by the [Upstream] of the engine: [Upstream.Document] with whether the document is the upstream's as it is: answered
// by it in this reading, or stored within its period. A format asks with [Folders.Document].
type Dated interface {
	DatedDocument(ctx context.Context, path, variant string) (doc []byte, found, current bool, err error)
}

// Confirming is implemented by the [Upstream] that answers a stored copy past its period without asking the upstream (the catalogue's).
// Confirm sends one conditional request, for the smallest of the copies it answered at paths, and stores nothing: there is true for a 200
// or a 304, false for a 404, a 410, a refusal ([errs.IsUpstreamForbidden]) and where no path has such a copy; anything else is the error.
type Confirming interface {
	Confirm(ctx context.Context, paths []string) (there bool, err error)
}

// Folders is what one reading of several folders of a remote learned; the zero value starts one. It is for one goroutine.
type Folders struct {
	read    bool
	past    []string // the documents found that are not current
	refusal error
}

// Document is u's document of one form of a folder's index. An Upstream that is not [Dated] reads no folder by it, so that a refusal
// stands.
func (f *Folders) Document(ctx context.Context, u Upstream, path string) ([]byte, bool, error) {
	d, ok := u.(Dated)
	if !ok {
		return u.Document(ctx, path, "")
	}
	doc, found, current, err := d.DatedDocument(ctx, path, "")
	f.Read(err == nil && found && current)
	if err == nil && found && !current {
		f.past = append(f.past, path)
	}
	return doc, found, err
}

// Read notes a folder of which one form is current.
func (f *Folders) Read(current bool) { f.read = f.read || current }

// Hold keeps the upstream's refusal of a folder until the reading has ended and reports true; every other error, which ends the
// reading, it does not keep.
func (f *Folders) Hold(err error) bool {
	if !errs.IsUpstreamForbidden(err) {
		return false
	}
	if f.refusal == nil {
		f.refusal = err
	}
	return true
}

// Settle is the answer of a reading through u once it has ended: Err, after one request of a [Confirming] u where folders were refused
// and the others are stored copies past their period.
func (f *Folders) Settle(ctx context.Context, u Upstream) error {
	if c, ok := u.(Confirming); ok && f.Err() != nil && len(f.past) > 0 {
		there, err := c.Confirm(ctx, f.past)
		if err != nil {
			return err
		}
		f.Read(there)
	}
	return f.Err()
}

// Refusal is the first refusal of a folder, nil for none, also where the reading skipped it. A question about one name that the folders
// read do not answer is answered with it: the name may be in the refused one. A mirror pass ends with it.
func (f *Folders) Refusal() error { return f.refusal }

// Err is the answer of the reading by what it read alone: the first refusal when no folder was read, else nil.
func (f *Folders) Err() error {
	if f.read {
		return nil
	}
	return f.refusal
}
