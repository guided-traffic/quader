package huggingface

import (
	"errors"
	"net/url"
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/workmem"
)

// A tree whose entries do not fit one page a remote reads is answered in pages (R-HF-005, Q-HF-40760). A page's cursor is the number of
// entries of the same answer the pages before it held; a commit's listing never changes, so the count names the same entry on every
// replica:
//
//	tree/main?recursive=true ───▶ entries 0 … n-1, Link: <…/tree/{commit}?cursor=n&recursive=true>; rel="next"
//	tree/{commit}?cursor=n&… ───▶ entries n … , the last page without Link

// treePageBytes is the longest body of one page of a tree Quader answers (R-HF-005): what a remote reads of a page (MaxDocumentBytes), less
// room for the envelope and the cursor of the page as the remote stores it. A variable, so that a test lowers it.
var treePageBytes = MaxDocumentBytes - 64<<10

// errPageFull ends the walk over a tree's entries at the first one the page has no room for.
var errPageFull = errors.New("huggingface: the page is full")

// treePage is the body of one page of a tree.
type treePage struct {
	// skip is the number of entries the pages before held, seen that of the entries met.
	skip, seen int
	body       []byte
}

// newTreePage is the page the query of a request names: the first, or the one its cursor names.
func newTreePage(query url.Values) (*treePage, error) {
	p := &treePage{body: []byte{'['}}
	if !query.Has("cursor") {
		return p, nil
	}
	c := query.Get("cursor")
	n, err := strconv.Atoi(c)
	if err != nil || n <= 0 || strconv.Itoa(n) != c {
		return nil, errCursor()
	}
	p.skip = n
	return p, nil
}

// keep adds the next entry of the answer to the page, past those of the pages before; errPageFull when the page has no room for it. A page
// holds at least one entry.
func (p *treePage) keep(m *workmem.Meter, e Entry) error {
	if p.seen++; p.seen <= p.skip {
		return nil
	}
	end := len(p.body)
	body, err := appendEntry(m, p.body, e)
	if err != nil {
		return err
	}
	if end > 1 && len(body)+1 > treePageBytes {
		p.body, p.seen = body[:end], p.seen-1
		return errPageFull
	}
	p.body = body
	return nil
}

// errCursor is the refusal of a cursor that names no entry of the answer.
func errCursor() error {
	return errs.E(errs.Invalid, errs.CodeInvalid, "The cursor names no page of this listing.")
}

// nextTreePage is the Link to the page that begins after the first seen entries of the tree of a commit: on the repository the client
// addressed, by the commit, whichever revision the request named.
func nextTreePage(rq *formats.Request, id, commit, sub string, recursive bool, seen int) string {
	path := ListingPath(id, commit)
	if sub != "" {
		path += "/" + sub
	}
	query := url.Values{"cursor": {strconv.Itoa(seen)}}
	if recursive {
		query.Set("recursive", "true")
	}
	return "<" + repoURL(rq) + escapePath(path) + "?" + query.Encode() + `>; rel="next"`
}
