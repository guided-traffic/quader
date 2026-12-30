package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"math"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The JSON documents of an upstream are read part by part (R-ARCH-028, Q-NUGET-263): the text is inflated within its byte bound, its
// values are counted, and then a list hands over one entry at a time, so an entry past a list's bound is refused before it is decoded.
// What a reader holds is charged to the replica's memory guard while it reads (R-ARCH-005, Q-NUGET-265).

// What the readers charge beside the bytes of a text.
const (
	// meterStep is how much a reader charges at once: a usual document costs one question to the guard.
	meterStep = 256 << 10
	// inflateCost is what an inflated byte is charged: the text, and the copy it is moved from while it grows.
	inflateCost = 2
	// pageCopies is what a byte added to a page is charged: the text, and the copy it is moved from while the page grows.
	pageCopies = 2
	// entryBytes is what an entry of a list costs beside its text: a Leaf or a string header, in a slice that grows by copying.
	entryBytes = 128
	// valueBytes is what a value of a catalog entry costs while the entry is decoded: a member of a map.
	valueBytes = 128
	// versionBytes is what a converted version costs beside its texts: its row twice, for it is sorted, and its place in a set.
	versionBytes = 1024
)

// NewMeter returns the meter the readers charge for the work of ctx. Its caller releases it once what they returned is garbage.
func NewMeter(ctx context.Context) *workmem.Meter { return workmem.NewMeter(ctx, meterStep) }

// docReader goes over one JSON document.
type docReader struct {
	doc []byte
	dec *json.Decoder
	m   *workmem.Meter
}

// newReader reads a document in plain text (decode): it bounds the document's nesting and its values, and charges the copies that are
// made of its parts.
func newReader(doc []byte, m *workmem.Meter) (*docReader, error) {
	if err := untrusted.CheckJSON(doc, untrusted.Limits{}); err != nil {
		return nil, err
	}
	if err := m.Add(int64(len(doc))); err != nil {
		return nil, err
	}
	return &docReader{doc: doc, dec: json.NewDecoder(bytes.NewReader(doc)), m: m}, nil
}

// object hands over the members of the object that comes next, in the order of the document. How many there are is what CheckJSON
// bounded: a member fn does not read is passed and nothing of it is kept.
func (r *docReader) object(fn func(key string) error) error {
	return untrusted.WalkObject(r.dec, math.MaxInt, fn)
}

// list hands over the entries of the list that comes next, at most max of them, each charged before fn reads it.
func (r *docReader) list(max int, fn func() error) error {
	return untrusted.WalkArray(r.dec, max, func() error {
		if err := r.m.Add(entryBytes); err != nil {
			return err
		}
		return fn()
	})
}

// value decodes the value that comes next.
func (r *docReader) value(v any) error {
	if err := r.dec.Decode(v); err != nil {
		return untrusted.Refused("the document is not valid JSON of the expected shape", errs.WithCause(err))
	}
	return nil
}

// null reports whether the value that comes next is null. It reads nothing: a walk passes the value.
func (r *docReader) null() bool {
	return bytes.HasPrefix(bytes.TrimLeft(r.doc[r.dec.InputOffset():], " \t\r\n:,"), []byte("null"))
}

// end refuses a document that goes on after its first value.
func (r *docReader) end() error {
	if _, err := r.dec.Token(); err != io.EOF {
		return untrusted.Refused("the document holds data after its first value")
	}
	return nil
}

// member reports whether a key names the member, as encoding/json matches it: without regard to letter case.
func member(key, name string) bool { return strings.EqualFold(key, name) }

// refused words what a reader refuses: what the document is not, and why. An error worded already, the guard's refusal and the end of
// the request pass as they are. The cause stays under it, and with it the bound of Quader's own that a list crossed (R-CUR-034).
func refused(err error, what string, word func(detail string, opts ...errs.Option) error) error {
	if !untrusted.IsRefused(err) && !untrusted.IsTooLarge(err) {
		return err
	}
	detail := ""
	if e, ok := errs.As(err); ok {
		detail = e.Detail
	}
	return word(what+": "+detail, errs.WithCause(err))
}
