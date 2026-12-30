package huggingface

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// How a document of an upstream is read (R-HF-016, Q-HF-189), at its fill and at every read of the stored copy: its values are counted
// before anything is decoded, a list hands over one entry at a time, and what a reader keeps is charged to the replica's memory guard.
//
//	an info   ─▶ readInfo      the few members a caller asks for; withoutXet its text for a client
//	the refs  ─▶ parseRefs     name 10,001 is refused before it is decoded
//	a page    ─▶ convertPage   the upstream's, into the stored form; walkPage a stored one. Both end at the first bad entry

// The counts past which a document is refused (R-HF-016). Variables so that a unit test passes them with a few entries.
var (
	// maxInfoValues bounds the values of an info: 100,000 files with every member the Hub can give one are 800,000.
	maxInfoValues = 1_000_000
	// maxRefs bounds the branches, tags and converts of the refs together.
	maxRefs = 10_000
	// maxRemoteEntries bounds the entries of a page, and of all pages of a listing together.
	maxRemoteEntries = MaxListingEntries
)

// What an entry a reader keeps costs beside its texts, with the slices and maps its caller makes of it, an estimate from their sizes;
// chargeStep is how much is charged at a time.
const (
	refCost     = 256
	entryCost   = 256
	hitCost     = 256
	keywordCost = 32
	childCost   = 64 // the name of a folder's child among those already answered
	chargeStep  = 64 << 10
)

// readMeter charges what a reader keeps; the caller releases it when it is done with it.
func readMeter(ctx context.Context) *workmem.Meter { return workmem.NewMeter(ctx, chargeStep) }

// readInfo decodes the members of an info that v names. Every reader of an info goes through it, so none meets more than maxInfoValues.
func readInfo(doc []byte, v any) error {
	err := untrusted.CheckJSON(doc, untrusted.Limits{JSONMembers: maxInfoValues})
	if err != nil {
		return refusedDoc(err, "a model info", "JSON object")
	}
	if err := json.Unmarshal(doc, v); err != nil {
		return upstreamBroken("a model info that is no JSON object")
	}
	return nil
}

// walkDoc hands read a decoder before the one value of doc, whose nesting and values are bounded, and refuses a document that goes on
// after it.
func walkDoc(doc []byte, read func(dec *json.Decoder) error) error {
	if err := untrusted.CheckJSON(doc, untrusted.Limits{}); err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(doc))
	if err := read(dec); err != nil {
		return err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return untrusted.Refused("the document holds data after its first value")
	}
	return nil
}

// walkMembers calls fn for each member of the object that comes next. How many there are is what walkDoc bounded.
func walkMembers(dec *json.Decoder, fn func(key string) error) error {
	return untrusted.WalkObject(dec, math.MaxInt, fn)
}

// walkEntries calls fn before each entry of doc's list that comes next; null is a list of none. fn counts them where they have a bound
// of their own.
func walkEntries(doc []byte, dec *json.Decoder, fn func() error) error {
	if bytes.HasPrefix(bytes.TrimLeft(doc[dec.InputOffset():], " \t\r\n:,"), []byte("null")) {
		return untrusted.SkipValue(dec)
	}
	return untrusted.WalkArray(dec, math.MaxInt, fn)
}

// decodeNext decodes the value that comes next.
func decodeNext(dec *json.Decoder, v any) error {
	if err := dec.Decode(v); err != nil {
		return untrusted.Refused("the document is not valid JSON of the expected shape", errs.WithCause(err))
	}
	return nil
}

// refusedDoc words what the walks refuse of a document: what it is, and the shape it does not have. A refusal worded already, the memory
// guard's and the end of the request pass as they are; a bound of Quader's own stays under the 502 (remote-curation.md R-CUR-034).
func refusedDoc(err error, what, shape string) error {
	switch {
	case untrusted.IsTooLarge(err):
		detail := ""
		if e, ok := errs.As(err); ok {
			detail = ": " + e.Detail
		}
		return upstreamBroken(what+" past a bound of Quader's"+detail, errs.WithCause(err))
	case untrusted.IsRefused(err):
		return upstreamBroken(what+" that is no "+shape, errs.WithCause(err))
	}
	return err
}

// tooManyEntries is the refusal of entry max+1 of a list.
func tooManyEntries(detail string, max int) error {
	return upstreamBroken(detail, errs.WithBound(errs.BoundUpstreamListEntries, int64(max), int64(max)+1))
}

// isBroken reports whether err says that a document is no document of the format, not that this replica could not read it now.
func isBroken(err error) bool { return errs.KindOf(err) == errs.UpstreamFailed }

// refsDoc is the refs of a model as the Hub writes them.
type refsDoc struct {
	Branches []refEntry `json:"branches"`
	Tags     []refEntry `json:"tags"`
	Converts []refEntry `json:"converts"`
}

type refEntry struct {
	Name         string `json:"name"`
	Ref          string `json:"ref"`
	TargetCommit string `json:"targetCommit"`
}

// parseRefs reads the refs name by name, charges m for each, and holds every target to a commit.
func parseRefs(m *workmem.Meter, doc []byte) (refsDoc, error) {
	var r refsDoc
	lists := map[string]*[]refEntry{"branches": &r.Branches, "tags": &r.Tags, "converts": &r.Converts}
	n := 0
	err := walkDoc(doc, func(dec *json.Decoder) error {
		return walkMembers(dec, func(key string) error {
			list := lists[strings.ToLower(key)]
			if list == nil {
				return nil
			}
			*list = nil // of two members of one name the last counts
			return walkEntries(doc, dec, func() error {
				if n++; n > maxRefs {
					return tooManyEntries("refs of more than 10000 branches and tags", maxRefs)
				}
				var e refEntry
				if err := decodeNext(dec, &e); err != nil {
					return err
				}
				if _, ok := CommitOf(e.TargetCommit); !ok {
					return upstreamBroken("refs whose target is no commit")
				}
				*list = append(*list, e)
				return m.Add(refCost + int64(len(e.Name)+len(e.Ref)+len(e.TargetCommit)))
			})
		})
	})
	if err != nil {
		return refsDoc{}, refusedDoc(err, "refs", "JSON object")
	}
	return r, nil
}
