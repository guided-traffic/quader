package galaxydoc

import (
	"fmt"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// DocumentLimits bounds the values and the nesting of every document an upstream sends, checked before anything of it is built
// (Q-ARCH-1583): the largest role page, 1,000 roles, held 40,391 values on 2026-12-23, and the documentation of a collection of 1,167
// modules, built from its archive, about 311,000 in 9.3 MB. A variable, so that a test lowers it.
var DocumentLimits = untrusted.Limits{JSONMembers: 500_000}

// Decode reads a whole JSON document of an upstream of at most [MaxDocumentBytes] into v, as encoding/json does; what names it in the
// refusal ("a role lookup"). Every document an upstream sends is read here (R-ANS-031): its bytes, its values and its nesting are counted
// before anything of it is built, and a document past one of them carries the mark of Quader's bound (remote-curation.md R-CUR-034,
// errs.BoundOf). A document that is not of the shape of v is refused without one, and v may then hold a part of it.
func Decode(doc []byte, what string, v any) error { return DecodeUpTo(doc, MaxDocumentBytes, what, v) }

// DecodeUpTo is [Decode] for a document of another size, a page of the upstream's index.
func DecodeUpTo(doc []byte, limit int64, what string, v any) error {
	return decode(doc, limit, what, nil, v)
}

// decode is DecodeUpTo with what clean makes of a document of the allowed size; nil leaves it as it is.
func decode(doc []byte, limit int64, what string, clean func([]byte) []byte, v any) error {
	if size := int64(len(doc)); size > limit {
		detail := fmt.Sprintf("the document is larger than %d MiB", limit>>20)
		err := untrusted.TooLarge(detail, errs.WithBound(errs.BoundUpstreamDocumentBytes, limit, size))
		return Unusable(what, detail, errs.WithCause(fmt.Errorf("%w: %w", ErrInvalid, err)))
	}
	if clean != nil {
		doc = clean(doc)
	}
	err := untrusted.UnmarshalJSON(doc, DocumentLimits, v)
	if err == nil {
		return nil
	}
	why := "it is not JSON of the expected shape"
	if e, ok := errs.As(err); ok && untrusted.IsTooLarge(err) {
		why = e.Detail
	}
	return Unusable(what, why, errs.WithCause(fmt.Errorf("%w: %w", ErrInvalid, err)))
}

// Unusable is the 502 of a document of the upstream that Quader does not use: what it is, and why.
func Unusable(what, why string, opts ...errs.Option) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "The upstream sent "+what+" that Quader cannot use: "+why+".", opts...)
}

// Crossed is err where a bound of Quader's was crossed, else nil: for a caller to whom a document that does not read tells nothing.
func Crossed(err error) error {
	if _, ok := errs.BoundOf(err); ok {
		return err
	}
	return nil
}
