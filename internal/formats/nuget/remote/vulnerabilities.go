package remote

import (
	"bytes"
	"encoding/json"
	"strconv"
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
func ParseVulnIndex(doc []byte, max int64) ([]VulnEntry, error) {
	doc, err := Decode(doc, max)
	if err != nil {
		return nil, err
	}
	if t := bytes.TrimLeft(doc, " \t\r\n"); len(t) == 0 || t[0] != '[' {
		return nil, invalid("The upstream's vulnerability index is no JSON array.")
	}
	var raw []json.RawMessage
	if err := json.Unmarshal(doc, &raw); err != nil {
		return nil, invalid("The upstream's vulnerability index is no JSON array: " + shorten(err.Error()))
	}
	if len(raw) > MaxVulnEntries {
		return nil, invalid("The upstream's vulnerability index lists " + strconv.Itoa(len(raw)) + " pages; Quader serves at most " +
			strconv.Itoa(MaxVulnEntries) + ".")
	}
	out := make([]VulnEntry, 0, len(raw))
	seen := map[string]bool{}
	for _, r := range raw {
		var e struct {
			Name    string `json:"@name"`
			ID      string `json:"@id"`
			Updated string `json:"@updated"`
			Comment string `json:"comment"`
		}
		if err := json.Unmarshal(r, &e); err != nil {
			return nil, invalid("An entry of the upstream's vulnerability index is no object of texts: " + shorten(err.Error()))
		}
		if !VulnName(e.Name) || seen[e.Name] {
			return nil, invalid("An entry of the upstream's vulnerability index has a name Quader cannot serve, or one another entry has: " +
				strconv.Quote(shorten(e.Name)) + ".")
		}
		seen[e.Name] = true
		u, err := ContentURL(e.ID)
		if err != nil {
			return nil, invalid("The page " + e.Name + " of the upstream's vulnerability index names an address that cannot be used: " + err.Error())
		}
		if len(e.Updated) > maxVulnUpdated || len(e.Comment) > maxVulnComment {
			return nil, invalid("The page " + e.Name + " of the upstream's vulnerability index has a date or a comment that is too long.")
		}
		out = append(out, VulnEntry{Name: e.Name, ID: u.String(), Updated: e.Updated, Comment: e.Comment})
	}
	return out, nil
}

// VulnPage returns a vulnerability page, inflated when the upstream stored it gzip-coded and within max bytes; a document that is
// no JSON object is no page.
func VulnPage(doc []byte, max int64) ([]byte, error) {
	doc, err := Decode(doc, max)
	if err != nil {
		return nil, err
	}
	if t := bytes.TrimLeft(doc, " \t\r\n"); len(t) == 0 || t[0] != '{' || !json.Valid(doc) {
		return nil, invalid("The upstream's vulnerability page is no JSON object.")
	}
	return doc, nil
}
