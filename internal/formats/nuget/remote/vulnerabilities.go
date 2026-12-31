package remote

import (
	"bytes"
	"encoding/json"
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The vulnerability information an upstream announces as VulnerabilityInfo/6.7.0 (R-NUGET-023): an index, a JSON array of
// pages, each named by @name, found at @id and dated by @updated, which a client compares with the copy it holds before it
// downloads the page again. A page is a JSON object keyed by package ID. Both are upstream input: bounded, and refused whole when
// an entry cannot be served, so that a client is never handed a part of the upstream's data as if it were all of it.

// MaxVulnEntries is the most pages one vulnerability index may list (R-NUGET-023): the bound of a virtual repository's
// concatenation, and so of every index Quader serves. nuget.org lists two (a base and an update).
const MaxVulnEntries = 16

// maxVulnName, maxVulnUpdated and maxVulnComment bound the texts of an entry.
const (
	maxVulnName    = 64
	maxVulnUpdated = 64
	maxVulnComment = 1024
)

// VulnEntry is one page of an upstream's vulnerability index.
type VulnEntry struct {
	// Name is @name: letters, digits, '.', '_' and '-', at most 64, never "index" (VulnName).
	Name string
	// ID is the page's address, @id: absolute http or https, without user info.
	ID string
	// Updated is @updated as the upstream wrote it; a client keeps a page until it changes.
	Updated string
	// Comment is the entry's comment, "" when it has none.
	Comment string
}

// VulnName reports whether a name can name a page in a URL of Quader's: "<feed>/vulnerabilities/<name>.json". "index" would be
// the index itself.
func VulnName(s string) bool {
	if s == "" || len(s) > maxVulnName || s == "index" {
		return false
	}
	for i := range len(s) {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case (c == '.' || c == '_' || c == '-') && i > 0:
		default:
			return false
		}
	}
	return true
}

// ParseVulnIndex reads a vulnerability index, inflated when the upstream stored it gzip-coded and within max bytes. An index
// that is no array, lists more than MaxVulnEntries pages, or holds an entry without a usable name or address, or a name twice,
// is no index Quader serves.
func ParseVulnIndex(doc []byte, max int64, m *workmem.Meter) ([]VulnEntry, error) {
	const what = "The upstream's vulnerability index is no JSON array"
	plain, err := decode(doc, max, m)
	if err != nil {
		return nil, err
	}
	r, err := newReader(plain, m)
	if err != nil {
		return nil, refused(err, what, invalid)
	}
	var out []VulnEntry
	seen := map[string]bool{}
	err = r.list(MaxVulnEntries, func() error {
		e, err := r.vulnEntry()
		if err != nil {
			return err
		}
		if seen[e.Name] {
			return unservedVulnName(e.Name)
		}
		seen[e.Name] = true
		out = append(out, e)
		return nil
	})
	if _, over := errs.BoundIs(err, errs.BoundUpstreamListEntries); over {
		return nil, invalid("The upstream's vulnerability index lists more than "+strconv.Itoa(MaxVulnEntries)+" pages; Quader serves at most that many.",
			errs.WithCause(err))
	}
	if err == nil {
		err = r.end()
	}
	if err != nil {
		return nil, refused(err, what, invalid)
	}
	return out, nil
}

// vulnEntry reads the entry that comes next.
func (r *docReader) vulnEntry() (VulnEntry, error) {
	var e struct {
		Name    string `json:"@name"`
		ID      string `json:"@id"`
		Updated string `json:"@updated"`
		Comment string `json:"comment"`
	}
	if err := r.value(&e); err != nil {
		return VulnEntry{}, refused(err, "An entry of the upstream's vulnerability index is no object of texts", invalid)
	}
	if !VulnName(e.Name) {
		return VulnEntry{}, unservedVulnName(e.Name)
	}
	u, err := ContentURL(e.ID)
	if err != nil {
		return VulnEntry{}, invalid("The page " + e.Name + " of the upstream's vulnerability index names an address that cannot be used: " + err.Error())
	}
	if len(e.Updated) > maxVulnUpdated || len(e.Comment) > maxVulnComment {
		return VulnEntry{}, invalid("The page " + e.Name + " of the upstream's vulnerability index has a date or a comment that is too long.")
	}
	return VulnEntry{Name: e.Name, ID: u.String(), Updated: e.Updated, Comment: e.Comment}, nil
}

func unservedVulnName(name string) error {
	return invalid("An entry of the upstream's vulnerability index has a name Quader cannot serve, or one another entry has: " +
		strconv.Quote(shorten(name)) + ".")
}

// VulnPage returns a vulnerability page, inflated when the upstream stored it gzip-coded and within max bytes; a document that is
// no JSON object is no page.
func VulnPage(doc []byte, max int64, m *workmem.Meter) ([]byte, error) {
	doc, err := decode(doc, max, m)
	if err != nil {
		return nil, err
	}
	if t := bytes.TrimLeft(doc, " \t\r\n"); len(t) == 0 || t[0] != '{' || !json.Valid(doc) {
		return nil, invalid("The upstream's vulnerability page is no JSON object.")
	}
	return doc, nil
}

// vulnMember is a package of a vulnerability page: its ID as the upstream wrote it and the text of its list.
type vulnMember struct {
	id   string
	list json.RawMessage
}

// VulnListEdit writes what a page serves in place of a package's list, entry by entry: add charges an entry and takes it into the page,
// and its error ends the edit. A package is left out when no entry was added or keep is false.
type VulnListEdit func(list json.RawMessage, add func(entry []byte) error) (keep bool, err error)

// VulnPageNarrowed is VulnPage with the lists of some packages narrowed: narrow is asked once, about every ID of the page as the upstream
// wrote it, and answers the edits by ID. The lists of the other packages are the upstream's text. A page without an edit is returned as
// VulnPage returns it. An edited list is charged while it grows, not once it is made, since it can
// be longer than the upstream's, and the page made is held to max bytes too.
func VulnPageNarrowed(doc []byte, max int64, m *workmem.Meter, narrow func(ids []string) (map[string]VulnListEdit, error)) ([]byte, error) {
	const what = "The upstream's vulnerability page is no JSON object"
	plain, err := VulnPage(doc, max, m)
	if err != nil {
		return nil, err
	}
	r, err := newReader(plain, m)
	if err != nil {
		return nil, refused(err, what, invalid)
	}
	var (
		members []vulnMember
		ids     []string
	)
	err = r.object(func(key string) error {
		if err := m.Add(entryBytes); err != nil {
			return err
		}
		v := vulnMember{id: key}
		if err := r.value(&v.list); err != nil {
			return err
		}
		members, ids = append(members, v), append(ids, key)
		return nil
	})
	if err != nil {
		return nil, refused(err, what, invalid)
	}
	edits, err := narrow(ids)
	if err != nil {
		return nil, err
	}
	if len(edits) == 0 {
		return plain, nil
	}
	if err := m.Add(int64(len(plain))); err != nil {
		return nil, err
	}
	out := bytes.NewBuffer(make([]byte, 0, len(plain)))
	out.WriteByte('{')
	for _, v := range members {
		start := out.Len()
		if start > 1 {
			out.WriteByte(',')
		}
		key, err := json.Marshal(v.id)
		if err != nil {
			return nil, err
		}
		out.Write(key)
		out.WriteByte(':')
		edit := edits[v.id]
		if edit == nil {
			out.Write(v.list)
			continue
		}
		keep, err := writeEdited(out, max, v.list, edit, m)
		if err != nil {
			return nil, err
		}
		if !keep {
			out.Truncate(start)
		}
	}
	out.WriteByte('}')
	if int64(out.Len()) > max {
		return nil, narrowedTooLarge(max, int64(out.Len()))
	}
	return out.Bytes(), nil
}

// narrowedTooLarge is the refusal of a page made of size bytes or more, past max, the format's own bound.
func narrowedTooLarge(max, size int64) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge,
		"The upstream's vulnerability page, with an entry for each copied version of a claimed name, is larger than Quader's limit of documents held in memory ("+
			strconv.FormatInt(max>>20, 10)+" MiB), which no setting raises.", errs.WithBound(errs.BoundUpstreamDocumentBytes, max, size))
}

// writeEdited writes the list an edit makes of a package's into a page of at most max bytes; keep is false for a package the page leaves out.
func writeEdited(out *bytes.Buffer, max int64, list json.RawMessage, edit VulnListEdit, m *workmem.Meter) (keep bool, err error) {
	if err := m.Add(int64(len(list))); err != nil { // the edit decodes the list, one entry of it at a time
		return false, err
	}
	added := 0
	out.WriteByte('[')
	keep, err = edit(list, func(entry []byte) error {
		if size := int64(out.Len() + len(entry)); size > max {
			return narrowedTooLarge(max, size)
		}
		if err := m.Add(pageCopies*int64(len(entry)) + entryBytes); err != nil {
			return err
		}
		if added++; added > 1 {
			out.WriteByte(',')
		}
		out.Write(entry)
		return nil
	})
	out.WriteByte(']')
	return keep && added > 0, err
}
