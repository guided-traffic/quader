package discover

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
)

// A document the catalogue keeps (remote-curation.md R-CUR-008, Q-CUR-296): an upstream's document that the repository does not store,
// which a format reads whole for every call (Helm's index.yaml, of megabytes, for one chart's versions or a search over all of them).
// The catalogue keeps it per replica in the form the format parsed it into, never in the repository's cache. A discovery document alone
// (Composer's packages.json, NuGet's service index) is kept as it came ([KeptBytes]), so that the engine's resolver and the format read one
// kept document; the format parses it at each call, it is small. The catalogue reads a document again only after its period, then with the
// upstream's validators, so an unchanged document costs one request and no body:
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

// KeepParse turns a document into the form a format keeps of it, and that form's size in bytes, which the keeper's bound counts. The parse
// is charged to the replica's memory guard through ctx (workmem.Charge); a refusal of the guard is returned as it is.
type KeepParse func(ctx context.Context, doc []byte) (v any, size int64, err error)

// Keeper is the catalogue's per-replica store of kept documents, lent with the upstream of a call (Q-CUR-296).
type Keeper interface {
	// Keep answers the kept form of the document of key while it was checked within the catalogue's period; else it reads the document
	// through read, with the kept form's validators, and keeps what parse makes of a 200. found is false for a document the upstream does
	// not have. One read at a time per key: a call that finds one running waits for it.
	Keep(ctx context.Context, key string, read KeepRead, parse KeepParse) (v any, found bool, err error)
	// Gather answers the form of the list of key while it is whole and was gathered within the catalogue's period; else it runs step from
	// the form a stopped read kept (nil for none, or after a whole form's period) and keeps what step answers, also beside step's error.
	// One step at a time per key: a call that finds one running waits for it.
	Gather(ctx context.Context, key string, step GatherStep) (Gathered, error)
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
	v, _, err := parse(ctx, doc)
	if err != nil {
		return nil, false, err
	}
	return v, true, nil
}

// KeptBytes is the document at path through u's [Keeping], kept as it came. The engine resolves a discovery document (Composer's
// packages.json, NuGet's service index) from the same kept document before it reads any other, so a format reads one with KeptBytes and
// nothing else: two forms under one key would hand one reader the other's. check, when set, judges what was read of the upstream before it
// is kept: a document it refuses is not kept, and its error is the call's.
func KeptBytes(ctx context.Context, u Upstream, path, variant string, check func(ctx context.Context, doc []byte) error) ([]byte, bool, error) {
	v, found, err := Kept(ctx, u, path, variant, func(ctx context.Context, doc []byte) (any, int64, error) {
		if check != nil {
			if err := check(ctx, doc); err != nil {
				return nil, 0, err
			}
		}
		return doc, int64(len(doc)), nil
	})
	if err != nil || !found {
		return nil, false, err
	}
	doc, ok := v.([]byte)
	if !ok {
		return nil, false, errs.E(errs.Internal, errs.CodeInternal, "The catalogue keeps "+path+" in another form than its bytes.")
	}
	return doc, true, nil
}

// A list the catalogue gathers (R-CUR-008, Q-CUR-299): an upstream's list read in many pages (an image's tags), which the repository
// does not store and a lookup needs whole to order. The keeper keeps what was read per replica, as a document's parsed form, so that the
// next page of the tab and a retry cost no request; a read the catalogue's budget, the upstream's rate limit or the call's time stopped is
// kept too, and the next call reads on from where it stopped instead of from the first page:
//
//	Gather(key) ─▶ whole, gathered within the period ─▶ the kept form, no request
//	            ─▶ part of it kept ─▶ step(the part) ─▶ reads on from where it stopped
//	            ─▶ none kept, or whole and older ─▶ step(nil) ─▶ reads from the first page
//
// A step keeps what it read even when a request of it fails: the form it answers with the error is kept and answered too.

// Gathered is what a [GatherStep] read of a list.
type Gathered struct {
	// V is the format's form of what is read so far; nil for nothing.
	V any
	// Size is V's size in bytes, which the keeper's bound counts.
	Size int64
	// Whole says that V holds the whole list; Found is false for a list the upstream does not have.
	Whole, Found bool
}

// GatherStep reads a list on from the form a read that stopped kept of it (nil: from the first page). It answers what it holds then, also
// beside the error that stopped it. A step never changes the form it was given: the keeper may have lent it to another call.
type GatherStep func(ctx context.Context, from any) (Gathered, error)

// Gathering is implemented by the [Upstream] the catalogue lends: the list of key, gathered through the catalogue's keeper (Q-CUR-299).
type Gathering interface {
	Gathered(ctx context.Context, key string, step GatherStep) (Gathered, error)
}

// Gather is the list of key through u's [Gathering]; an upstream that does not keep (a test's, a call the search guard withholds) runs
// step from the first page at every call.
func Gather(ctx context.Context, u Upstream, key string, step GatherStep) (Gathered, error) {
	if g, ok := u.(Gathering); ok {
		return g.Gathered(ctx, key, step)
	}
	return step(ctx, nil)
}
