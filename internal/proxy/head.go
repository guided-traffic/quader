package proxy

import (
	"mime"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/observability"
)

// What the engine keeps of the head of an upstream's answer (repositories-and-proxy.md R-REPO-025, Q-REPO-743): the entity tag, the media
// type and the address it came from. They are the upstream's words, and every writer (a document, a 304, an alias, an artifact, a staged
// fill) reads them from the answer after [keepHead] and [keptAddress], so that none of them can carry a value the database refuses or that
// is longer than an upstream needs. The head itself is bounded where it is read (outbound.MaxResponseHeadBytes).
//
//	exchange ──▶ keepHead: ETag, Content-Type ──▶ recordAnswer, checks, every writer
//	                                       address ──▶ keptAddress ──▶ upstream_url

const (
	// maxKeptETag is the longest entity tag that is kept.
	maxKeptETag = 1 << 10
	// maxKeptMediaType is the longest Content-Type that is kept as it was sent, the column's own bound.
	maxKeptMediaType = 255
	// maxKeptAddress is the longest address of an answer that is kept whole.
	maxKeptAddress = 8 << 10
)

// keepHead leaves in the answer's head what the engine keeps of it: an entity tag above 1 KiB or outside HTTP's printable ASCII is
// dropped, so the next refresh asks without it and fetches the document whole; a Content-Type above 255 bytes or outside printable ASCII
// is cut to its type, and dropped where that is no better. It reports whether a tag was dropped.
func keepHead(resp *http.Response) (tagDropped bool) {
	h := resp.Header
	if v := h.Get("ETag"); v != "" && (len(v) > maxKeptETag || !printable(v, 0x21)) {
		h.Del("ETag")
		tagDropped = true
	}
	if v := h.Get("Content-Type"); len(v) > maxKeptMediaType || !printable(v, 0x20) {
		if mt := mediaType(v); mt != "" {
			h.Set("Content-Type", mt)
		} else {
			h.Del("Content-Type")
		}
	}
	return tagDropped
}

// printable says that every byte of s is ASCII from least to '~'.
func printable(s string, least byte) bool {
	for i := range len(s) {
		if s[i] < least || s[i] > 0x7e {
			return false
		}
	}
	return true
}

// mediaType is the media type of a Content-Type value without its parameters, "" when the value names none that can be kept. A parameter
// that does not parse does not hide the type (R-REPO-042): "text/html; charset" is text/html.
func mediaType(ct string) string {
	mt, _, err := mime.ParseMediaType(ct)
	if err != nil && mt == "" {
		typ, _, _ := strings.Cut(ct, ";")
		if mt, _, err = mime.ParseMediaType(typ); err != nil {
			return ""
		}
	}
	if len(mt) > maxKeptMediaType || !printable(mt, 0x21) {
		return ""
	}
	return mt
}

// keptAddress is the scrubbed address s of an answer from u as it is stored: whole up to 8 KiB, else its scheme and host. An address whose
// query holds a byte outside printable ASCII is cut the same way.
func keptAddress(s string, u *url.URL) string {
	_, query, _ := strings.Cut(s, "?")
	if len(s) <= maxKeptAddress && utf8.ValidString(s) && printable(query, 0x21) {
		return s
	}
	return observability.ScrubURL(&url.URL{Scheme: u.Scheme, Host: u.Host})
}
