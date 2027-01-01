package nuget

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"

	"github.com/guided-traffic/quader/internal/formats/nuget/remote"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// listingCursor is the position of a listing pass (nuget.md "Cursor", Q-NUGET-100): the rows read so far and the hit count the
// search reported with them, so that a refusal later says "<n> of <total>", and the mark of the row an answer from the first row begins
// with (rowMark), by which another such answer is known.
type listingCursor struct {
	Skip  int    `json:"skip"`
	Total int    `json:"total,omitempty"`
	First string `json:"first,omitempty"`
}

// place finds the rows that follow the cursor in an answer: all of it where the search takes skip. A feed of static files answers every
// package whatever skip says: an answer of more rows than can follow the cursor that begins as the one before did is the whole listing,
// of which the rows from Skip on are left. One that begins otherwise is marked, since such a feed may change while it is read.
func (c *listingCursor) place(ids []string, total int) (rest []string, whole bool) {
	if len(ids) == 0 || c.Skip > 0 && c.Skip+len(ids) <= total {
		return ids, false
	}
	first := rowMark(ids[0])
	if c.Skip > 0 && first == c.First {
		return ids[min(c.Skip, len(ids)):], true
	}
	c.First = first
	return ids, false
}

// rowMark is a short text that stands for a row's ID, whatever the upstream wrote there, in a cursor of bounded size.
func rowMark(id string) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:8])
}

// mirrorListing pages the search resource with an empty query (Q-NUGET-98): take=1000 and a skip that grows by the rows
// read, until a page is empty or short, totalHits is reached or the upstream refuses a larger skip. A listing that ends
// before totalHits ends the pass as truncated with the note "listing truncated at <n> of <totalHits>" (Q-NUGET-101). The
// search lists no unlisted package, and it has no incremental pass: Page.Cursor stays nil at the end.
func mirrorListing(ctx context.Context, u discover.Upstream, rq discover.PageRequest) (discover.Page, error) {
	d, err := feedDiscovery(ctx, u)
	if err != nil {
		return discover.Page{}, err
	}
	if d == nil || d.Search == nil {
		return discover.Page{}, discover.ErrMethodUnavailable
	}
	var cur listingCursor
	if len(rq.Cursor) > 0 {
		if err := json.Unmarshal(rq.Cursor, &cur); err != nil || cur.Skip < 0 || cur.Total < 0 {
			return discover.Page{}, errBadCursor
		}
	}
	target, _ := d.SearchURL(url.Values{
		"q": {""}, "prerelease": {"true"}, "semVerLevel": {"2.0.0"},
		"take": {strconv.Itoa(searchTake)}, "skip": {strconv.Itoa(cur.Skip)},
	})
	resp, err := u.Get(ctx, target, "application/json", maxDiscoveryBytes)
	if err != nil {
		return discover.Page{}, err
	}
	if cur.Skip > 0 && resp.Status >= 400 && resp.Status < 500 {
		// The upstream refuses a skip that it answered a smaller one of: its window ends here.
		return discover.Page{Done: true, Truncated: true, Note: listingNote(cur.Skip, cur.Total)}, nil
	}
	body, err := answered(resp, "search")
	if err != nil {
		return discover.Page{}, err
	}
	m := remote.NewMeter(ctx)
	defer m.Release()
	ids, total, err := remote.SearchIDs(body, maxDiscoveryBytes, remote.MaxCatalogItems, m)
	if err != nil {
		return discover.Page{}, err
	}
	total = max(total, 0)
	ids, whole := cur.place(ids, total)

	limit := limitOf(rq)
	page := discover.Page{}
	seen := map[string]bool{}
	consumed := 0
	for _, id := range ids {
		if len(page.Names) >= limit {
			break
		}
		consumed++
		if name, ok := admitted(rq.Scope, id); ok && !seen[name] {
			seen[name] = true
			page.Names = append(page.Names, name)
		}
	}
	next := cur.Skip + consumed
	// The last row of a whole listing ends the pass, whatever count the upstream reports.
	if consumed == len(ids) && (whole || len(ids) < searchTake || next >= total) {
		page.Done = true
		if next < total {
			page.Truncated, page.Note = true, listingNote(next, total)
		}
		return page, nil
	}
	// The rows are not all read, or a full page may be followed by another: read on from the next row.
	page.Cursor, _ = json.Marshal(listingCursor{Skip: next, Total: total, First: cur.First})
	return page, nil
}

// listingNote is the note of a truncated listing, in words for the status: no URL, no credential, at most 256 characters.
func listingNote(read, total int) string {
	note := fmt.Sprintf("listing truncated at %d of %d", read, total)
	if len(note) > maxNote {
		note = note[:maxNote]
	}
	return note
}
