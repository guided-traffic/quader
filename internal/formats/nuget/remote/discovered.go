package remote

import (
	"encoding/json"
	"fmt"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// What a mirror reads to find the IDs of a feed (Q-NUGET-95): the index of the catalog, its pages, and the answers of the search. Each
// reader undoes the coding of the document within max bytes, hands over one decoded entry at a time, so that its caller keeps what it
// needs and no more, and refuses the document at the entry after its bound, before that one is decoded (Q-NUGET-66300).

// MaxCatalogPages is the most pages the index of a catalog may list: with nuget.org's 550 items a page, 110 million records. The index
// has no paging, so a page past the bound could never be reached.
const MaxCatalogPages = 200_000

// MaxCatalogItems is the most items one page of a catalog may list, some nine times the 550 of nuget.org, and the most packages one
// answer of a listing's search may: a feed of static files answers all it has, however many are asked for.
const MaxCatalogItems = 5_000

// CatalogPageRef is a page as the index of a catalog lists it: its address and the time of its last commit, as the upstream wrote them.
type CatalogPageRef struct {
	ID    string `json:"@id"`
	Stamp string `json:"commitTimeStamp"`
}

// CatalogItem is an item of a page of a catalog: its type, a string or a list of them, the time of its commit and the ID it is about.
type CatalogItem struct {
	Type  json.RawMessage `json:"@type"`
	Stamp string          `json:"commitTimeStamp"`
	ID    string          `json:"nuget:id"`
}

// CatalogIndex hands over the pages the index of a catalog lists, at most pages of them, in the order of the document.
func CatalogIndex(doc []byte, max int64, pages int, m *workmem.Meter, each func(CatalogPageRef) error) error {
	return readEntries(doc, max, m, "catalog index is not a catalog index", func(r *docReader, key string) error {
		return entriesIn(r, key, "items", pages, "catalog index lists more than %d pages", each)
	})
}

// CatalogPage hands over the items of a page of a catalog, at most items of them, in the order of the document.
func CatalogPage(doc []byte, max int64, items int, m *workmem.Meter, each func(CatalogItem) error) error {
	return readEntries(doc, max, m, "catalog page is not a catalog page", func(r *docReader, key string) error {
		return entriesIn(r, key, "items", items, "catalog page lists more than %d items", each)
	})
}

// SearchIDs returns the IDs of the packages a search answer lists, in its order, and the number of hits it reports. An answer of more
// than hits packages is refused.
func SearchIDs(doc []byte, max int64, hits int, m *workmem.Meter) (ids []string, total int, err error) {
	type row struct {
		ID string `json:"id"`
	}
	err = readEntries(doc, max, m, "search answer is not a search result", func(r *docReader, key string) error {
		if member(key, "totalHits") {
			return r.value(&total)
		}
		return entriesIn(r, key, "data", hits, "search answer lists more than %d packages", func(p row) error {
			ids = append(ids, p.ID)
			return nil
		})
	})
	return ids, total, err
}

// SearchHit is a hit of the search resource as the catalogue shows it. Tags is a list of texts, or one text that separates them by spaces;
// Deprecation is there for a deprecated package.
type SearchHit struct {
	ID             string          `json:"id"`
	Version        string          `json:"version"`
	Description    string          `json:"description"`
	Verified       bool            `json:"verified"`
	Tags           json.RawMessage `json:"tags"`
	TotalDownloads *int64          `json:"totalDownloads"`
	Deprecation    *struct{}       `json:"deprecation"`
}

// SearchHits returns the first hits of a search answer, in its order, how many it lists and the number of hits it reports. What an answer
// lists beyond those is passed (Q-NUGET-66300).
func SearchHits(doc []byte, max int64, hits int, m *workmem.Meter) (found []SearchHit, listed, total int, err error) {
	plain, err := decode(doc, max, m)
	if err != nil {
		return nil, 0, 0, err
	}
	found, listed, err = untrusted.ReadListing[SearchHit](plain, untrusted.Listing{List: "data", First: hits, Members: map[string]any{"totalHits": &total}}, m)
	if err != nil {
		return nil, 0, 0, refused(err, "The upstream's search answer is not a search result", invalid)
	}
	return found, listed, total, nil
}

// readEntries walks the members of an upstream's document; isNot is what the document is not when it cannot be read.
func readEntries(doc []byte, max int64, m *workmem.Meter, isNot string, fn func(r *docReader, key string) error) error {
	plain, err := decode(doc, max, m)
	if err != nil {
		return err
	}
	r, err := newReader(plain, m)
	if err == nil {
		err = r.object(func(key string) error { return fn(r, key) })
	}
	if err == nil {
		err = r.end()
	}
	if err != nil {
		return refused(err, "The upstream's "+isNot, invalid)
	}
	return nil
}

// entriesIn hands over the entries of the list name, at most most of them, where the member key is that list; tooMany says what an entry
// after them makes of the document. A null is an empty list.
func entriesIn[T any](r *docReader, key, name string, most int, tooMany string, each func(T) error) error {
	if !member(key, name) || r.null() {
		return nil
	}
	err := r.list(most, func() error {
		var e T
		if err := r.value(&e); err != nil {
			return err
		}
		return each(e)
	})
	if _, over := errs.BoundIs(err, errs.BoundUpstreamListEntries); over && untrusted.IsTooLarge(err) {
		return invalid("The upstream's "+fmt.Sprintf(tooMany, most)+".", errs.WithCause(err))
	}
	return err
}
