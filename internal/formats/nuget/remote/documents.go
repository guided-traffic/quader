package remote

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// Decode returns the text of a stored upstream document. A registration hive may be stored
// gzip-coded whatever the request asked for - the upstream's blob carries the coding itself -
// so a stream that starts with the gzip magic is inflated, bounded: the result is never larger
// than max bytes (R-ARCH-028). Anything else is returned as it is, and the bound applies to it
// too. It charges nothing: it is for an answer of a few MiB that is read once; the readers of this
// package, whose documents may be large and are read per request, charge what they inflate.
func Decode(doc []byte, max int64) ([]byte, error) {
	return decode(doc, max, NewMeter(context.Background()))
}

// decode is Decode with the text charged to m, an inflated one while it is inflated.
func decode(doc []byte, max int64, m *workmem.Meter) ([]byte, error) {
	if !gzipCoded(doc) {
		if int64(len(doc)) > max {
			return nil, tooLarge(max, int64(len(doc)))
		}
		return doc, m.Add(int64(len(doc)))
	}
	invalidGzip := func(err error) error {
		return upstream("The upstream document is not a valid gzip stream: " + shorten(err.Error()))
	}
	zr, err := gzip.NewReader(bytes.NewReader(doc))
	if err != nil {
		return nil, invalidGzip(err)
	}
	defer func() { _ = zr.Close() }()
	out, err := io.ReadAll(io.LimitReader(charged{zr, m}, max+1))
	if noRoom := m.Add(0); noRoom != nil {
		return nil, noRoom
	}
	if err != nil {
		return nil, invalidGzip(err)
	}
	if int64(len(out)) > max {
		return nil, tooLarge(max, int64(len(out)))
	}
	return out, nil
}

// charged charges what it reads of an inflating stream before the next bytes are asked for.
type charged struct {
	r io.Reader
	m *workmem.Meter
}

func (c charged) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if noRoom := c.m.Add(inflateCost * int64(n)); noRoom != nil {
		return n, noRoom
	}
	return n, err
}

func gzipCoded(doc []byte) bool { return len(doc) >= 2 && doc[0] == 0x1f && doc[1] == 0x8b }

// tooLarge is the 502 of a document of size bytes or more, past max.
func tooLarge(max, size int64) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge, "The upstream document is larger than the limit of documents held in memory.",
		errs.WithBound(errs.BoundUpstreamDocumentBytes, max, size))
}

// StoredXML reports whether a stored document, gzip-coded or not, starts as XML (IsXML). Only its first bytes are inflated.
func StoredXML(doc []byte) bool {
	if !gzipCoded(doc) {
		return IsXML(doc)
	}
	zr, err := gzip.NewReader(bytes.NewReader(doc))
	if err != nil {
		return false
	}
	defer func() { _ = zr.Close() }()
	head, err := io.ReadAll(io.LimitReader(zr, 512))
	return err == nil && IsXML(head)
}

// invalid is the error of a document that is not what its path promises.
func invalid(detail string, opts ...errs.Option) error {
	return errs.E(errs.UpstreamFailed, errs.CodeNuGetInvalidUpstreamDocument, detail, opts...)
}

// Leaf is one version of a registration page as the upstream wrote it.
type Leaf struct {
	// PackageContent is the address of the package the leaf names: its own member, else the
	// catalog entry's. Empty when the upstream gave none.
	PackageContent string
	// Entry is the catalog entry as its JSON text. It is taken apart where it is converted (Members), so
	// that one entry's members are held at a time and not those of every version.
	Entry json.RawMessage
}

// Members are the members of a catalog entry, nil for a text that is no object.
func Members(entry json.RawMessage) map[string]json.RawMessage {
	var e map[string]json.RawMessage
	if json.Unmarshal(entry, &e) != nil {
		return nil
	}
	return e
}

// PageRef is a page of a registration index: its bounds as the upstream wrote them, its
// address, and its leaves when the index inlines them.
type PageRef struct {
	// ID is the address of the page; for an inlined page it is the index address with a
	// fragment.
	ID           string
	Lower, Upper string
	// Inline is true when the index holds the leaves, in Leaves.
	Inline bool
	Leaves []Leaf
}

// Index is a registration index: the pages in the order the upstream listed them.
type Index struct{ Pages []PageRef }

// leaf reads the leaf that comes next.
func (r *docReader) leaf() (Leaf, error) {
	var l struct {
		PackageContent string          `json:"packageContent"`
		CatalogEntry   json.RawMessage `json:"catalogEntry"`
	}
	if err := r.value(&l); err != nil {
		return Leaf{}, err
	}
	if t := bytes.TrimSpace(l.CatalogEntry); len(t) > 0 && t[0] != '{' && string(t) != "null" {
		return Leaf{}, untrusted.Refused("a leaf's catalog entry is no object")
	}
	if l.PackageContent == "" {
		var e struct {
			PackageContent json.RawMessage `json:"packageContent"`
		}
		if err := json.Unmarshal(l.CatalogEntry, &e); err == nil {
			l.PackageContent = stringOf(e.PackageContent)
		}
	}
	return Leaf{PackageContent: l.PackageContent, Entry: l.CatalogEntry}, nil
}

// page reads the page that comes next, with at most left leaves: the leaf after them is refused before
// it is decoded, so a fill never converts or maps more leaves than one rendering reads (Q-NUGET-83).
func (r *docReader) page(left int) (PageRef, error) {
	var p PageRef
	err := r.object(func(key string) error {
		switch {
		case member(key, "@id"):
			return r.value(&p.ID)
		case member(key, "lower"):
			return r.value(&p.Lower)
		case member(key, "upper"):
			return r.value(&p.Upper)
		case member(key, "items"):
			p.Leaves, p.Inline = nil, !r.null()
			if !p.Inline {
				return nil
			}
			err := r.list(left, func() error {
				l, err := r.leaf()
				p.Leaves = append(p.Leaves, l)
				return err
			})
			if _, over := errs.BoundIs(err, errs.BoundUpstreamListEntries); over {
				return tooManyLeaves()
			}
			return refused(err, "A page of the upstream's registration has leaves that are no list of leaf objects", invalid)
		}
		return nil
	})
	return p, err
}

// tooManyLeaves is the refusal of a registration's leaf after the last one Quader reads, which may be fewer than MaxLeaves into the
// document it stands in.
func tooManyLeaves() error {
	return invalid("The upstream's registration lists more than "+strconv.Itoa(MaxLeaves)+" versions; Quader reads at most that many of one ID.",
		errs.WithBound(errs.BoundUpstreamListEntries, MaxLeaves, MaxLeaves+1))
}

// MaxPages is the most pages one registration index may list, inlined or not (Q-NUGET-83). Every
// page that is not inlined costs an upstream request, a stored document and possibly a URL-map
// row when the index is read, so an index that lists more is no document quader reads: 512 pages of
// nuget.org's 64 leaves are 32,768 versions, which is MaxLeaves.
const MaxPages = 512

// MaxLeaves is the most versions one rendering of a registration reads, over the index and its
// pages together (Q-NUGET-83): the leaves are converted to rows held in memory, and a page of tiny
// leaves would otherwise turn the byte bound into millions of them.
const MaxLeaves = 32768

// ParseIndex reads a registration index (R-NUGET-009 shape): a list of pages, each inlined
// with its leaves or listed by bounds and address. The coding of the stored bytes is undone
// first, within max bytes. An index that lists more than MaxPages pages, or inlines more than
// MaxLeaves leaves over all its pages, is refused at the page or the leaf after them.
func ParseIndex(doc []byte, max int64, m *workmem.Meter) (*Index, error) {
	plain, err := decode(doc, max, m)
	if err != nil {
		return nil, err
	}
	return parseIndex(plain, MaxLeaves, m)
}

func parseIndex(plain []byte, left int, m *workmem.Meter) (*Index, error) {
	const what = "The upstream's registration index is not a registration document"
	r, err := newReader(plain, m)
	if err != nil {
		return nil, refused(err, what, invalid)
	}
	idx := &Index{}
	err = r.object(func(key string) error {
		if !member(key, "items") || r.null() {
			return nil
		}
		err := r.list(MaxPages-len(idx.Pages), func() error {
			p, err := r.page(left)
			if err != nil {
				return err
			}
			if !p.Inline && (p.ID == "" || p.Lower == "" || p.Upper == "") {
				return invalid("A page of the upstream's registration index names neither its address nor its bounds.")
			}
			left -= len(p.Leaves)
			idx.Pages = append(idx.Pages, p)
			return nil
		})
		if _, over := errs.BoundIs(err, errs.BoundUpstreamListEntries); over && untrusted.IsTooLarge(err) {
			return invalid("The upstream's registration index lists more than "+strconv.Itoa(MaxPages)+" pages; Quader reads at most that many.",
				errs.WithBound(errs.BoundUpstreamListEntries, MaxPages, MaxPages+1))
		}
		return err
	})
	if err == nil {
		err = r.end()
	}
	if err != nil {
		return nil, refused(err, what, invalid)
	}
	return idx, nil
}

// ParsePage reads a registration page fetched on its own, like ParseIndex; a page of more than MaxLeaves
// leaves is refused.
func ParsePage(doc []byte, max int64, m *workmem.Meter) ([]Leaf, error) {
	plain, err := decode(doc, max, m)
	if err != nil {
		return nil, err
	}
	return parsePage(plain, MaxLeaves, m)
}

func parsePage(plain []byte, left int, m *workmem.Meter) ([]Leaf, error) {
	r, err := newReader(plain, m)
	var p PageRef
	if err == nil {
		p, err = r.page(left)
	}
	if err == nil {
		err = r.end()
	}
	if err != nil {
		return nil, refused(err, "The upstream's registration page is not a registration document", invalid)
	}
	if !p.Inline {
		return nil, invalid("The upstream's registration page holds no leaves.")
	}
	return p.Leaves, nil
}

// stringOf reads a JSON string, "" for anything else.
func stringOf(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return ""
	}
	return s
}

// ContentURL validates an address an upstream document names for a package or a page: absolute
// http or https, with a host, no user info. The fragment goes. The host is the engine's to
// judge (R-REPO-043).
func ContentURL(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, errors.New("it does not parse")
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return nil, errors.New("it is no absolute http or https address")
	}
	if u.User != nil {
		return nil, errors.New("it carries user info")
	}
	u.Fragment, u.RawFragment = "", ""
	return u, nil
}
