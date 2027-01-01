package untrusted

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/workmem"
)

// ListingStep is the step of the meter of a caller of [ReadListing] that has none of its own: a usual answer costs one charge.
const ListingStep = 256 << 10

// Listing says what [ReadListing] reads of a foreign JSON document that answers a question with a list, a search of an upstream's
// catalogue for one.
type Listing struct {
	// List is the member that holds the list, "" for a document that is the list itself.
	List string
	// First is how many entries are taken, as many as were asked for. Those after them are counted and passed.
	First int
	// Members are the other members the caller reads, each decoded into what its name points at.
	Members map[string]any
	// Unusable is the error of a document that is not of the shape or crosses a bound; nil returns the refusal itself. What ends the
	// reading for another reason, the memory guard's refusal above all, is returned as it is.
	Unusable error
}

// ReadListing reads the first entries of the list a document holds, one at a time, and how many the list has, -1 where the document
// holds none or null in its place. A member matches its name without regard to letter case, as encoding/json matches it. An entry is
// charged to m before it is decoded, and an entry after the first l.First is passed: nothing of it is kept and its shape does not
// matter. The document's bytes are bounded by the caller, its nesting and its values here.
func ReadListing[T any](doc []byte, l Listing, m *workmem.Meter) (rows []T, listed int, err error) {
	r := listingReader[T]{l: l, m: m, listed: -1}
	if err := r.read(doc); err != nil {
		if l.Unusable != nil && (IsRefused(err) || IsTooLarge(err)) {
			err = l.Unusable
		}
		return nil, 0, err
	}
	return r.rows, r.listed, nil
}

type listingReader[T any] struct {
	l      Listing
	m      *workmem.Meter
	dec    *json.Decoder
	rows   []T
	listed int
}

func (r *listingReader[T]) read(doc []byte) error {
	if err := CheckJSON(doc, Limits{}); err != nil {
		return err
	}
	if err := r.m.Add(int64(len(doc))); err != nil { // the copies the decoder makes of its parts
		return err
	}
	r.dec = json.NewDecoder(bytes.NewReader(doc))
	var err error
	if r.l.List == "" {
		err = r.list(doc)
	} else {
		err = WalkObject(r.dec, math.MaxInt, func(key string) error { return r.member(doc, key) })
	}
	if err != nil {
		return err
	}
	if _, err := r.dec.Token(); err != io.EOF {
		return Refused("the document holds data after its first value")
	}
	return nil
}

// member reads a member the caller names; any other is passed by the walk.
func (r *listingReader[T]) member(doc []byte, key string) error {
	if strings.EqualFold(key, r.l.List) {
		return r.list(doc)
	}
	for name, v := range r.l.Members {
		if strings.EqualFold(key, name) {
			return unmarshalNext(r.dec, v)
		}
	}
	return nil
}

// list reads the list that comes next; null is none.
func (r *listingReader[T]) list(doc []byte) error {
	if bytes.HasPrefix(bytes.TrimLeft(doc[r.dec.InputOffset():], " \t\r\n:,"), []byte("null")) {
		return SkipValue(r.dec)
	}
	r.listed = max(r.listed, 0)
	return WalkArray(r.dec, math.MaxInt, func() error {
		if r.listed++; r.listed > r.l.First {
			return nil
		}
		var text json.RawMessage
		if err := unmarshalNext(r.dec, &text); err != nil {
			return err
		}
		if err := r.m.Add(workmem.JSONCost(text)); err != nil {
			return err
		}
		var row T
		if err := json.Unmarshal(text, &row); err != nil {
			return Refused("the document is not valid JSON of the expected shape", errs.WithCause(err))
		}
		r.rows = append(r.rows, row)
		return nil
	})
}

// unmarshalNext decodes dec's next value into v.
func unmarshalNext(dec *json.Decoder, v any) error {
	if err := dec.Decode(v); err != nil {
		return Refused("the document is not valid JSON of the expected shape", errs.WithCause(err))
	}
	return nil
}
