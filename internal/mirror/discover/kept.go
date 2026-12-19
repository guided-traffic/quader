package discover

import "context"

// A document the catalogue keeps (remote-curation.md R-CUR-008, Q-CUR-296): an upstream's document that the repository does not store,
// which a format reads whole for every call (Helm's index.yaml, of megabytes, for one chart's versions or a search over all of them).
// The catalogue keeps it per replica in the form the format parsed it into, never as bytes and never in the repository's cache, and
// reads it again only after the catalogue's period, then with the upstream's validators, so an unchanged document costs one request and
// no body:
//
//	Kept(index.yaml) ─▶ kept and checked within the period ─▶ the parsed form, no request
//	                 ─▶ older, or none kept ─▶ GET with If-None-Match / If-Modified-Since ─▶ 304: the kept form, checked now
//	                                                                                     ─▶ 200: parsed and kept
//	                                                                                     ─▶ 404, 410: none
//
// A call the search guard withholds (R-CUR-008, Q-CUR-280) is lent no keeper: it answers from what the repository holds, never from a
// form kept of the upstream's answer.

// Validators are the validators of an upstream's answer (RFC 9110 section 8.8): its ETag and its Last-Modified, "" for none.
type Validators struct {
	ETag, LastModified string
}

// KeepAnswer is what a [KeepRead] got of the upstream.
type KeepAnswer struct {
	// Doc is the document of a 200; Found is false for a 404 or 410; Unchanged is true for a 304, whose Doc is nil.
	Doc              []byte
	Found, Unchanged bool
	// Validators are those of a 200, for the next read.
	Validators Validators
}

// KeepRead reads the document from the upstream, sent with the validators of the form kept of it (the zero Validators for none).
type KeepRead func(ctx context.Context, v Validators) (KeepAnswer, error)

// KeepParse turns a document into the form a format keeps of it, and that form's size in bytes, which the keeper's bound counts.
type KeepParse func(doc []byte) (v any, size int64, err error)

// Keeper is the catalogue's per-replica store of kept documents, lent with the upstream of a call (Q-CUR-296).
type Keeper interface {
	// Keep answers the kept form of the document of key while it was checked within the catalogue's period; else it reads the document
	// through read, with the kept form's validators, and keeps what parse makes of a 200. found is false for a document the upstream does
	// not have. One read at a time per key: a call that finds one running waits for it.
	Keep(ctx context.Context, key string, read KeepRead, parse KeepParse) (v any, found bool, err error)
}

// Keeping is implemented by the [Upstream] the catalogue lends: the upstream's document at path, which the repository does not store,
// in the form parse makes of it, kept by the catalogue (Q-CUR-296). It never answers the repository's stored copy and never stores.
type Keeping interface {
	Kept(ctx context.Context, path, variant string, parse KeepParse) (v any, found bool, err error)
}

// Kept is the document at path through u's [Keeping]; an upstream that does not keep (a test's) answers [Upstream.Document] parsed anew
// at every call.
func Kept(ctx context.Context, u Upstream, path, variant string, parse KeepParse) (any, bool, error) {
	if k, ok := u.(Keeping); ok {
		return k.Kept(ctx, path, variant, parse)
	}
	doc, found, err := u.Document(ctx, path, variant)
	if err != nil || !found {
		return nil, false, err
	}
	v, _, err := parse(doc)
	if err != nil {
		return nil, false, err
	}
	return v, true, nil
}
