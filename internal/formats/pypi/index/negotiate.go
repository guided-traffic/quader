package index

import (
	"strconv"
	"strings"
)

// Form is one of the two forms of a page (Q-PYPI-4).
type Form uint8

// The forms.
const (
	// HTML is PEP 503's page with PEP 629's meta element.
	HTML Form = iota + 1
	// JSON is PEP 691's page.
	JSON
)

// The media types of the simple repository API (PEP 691). A "latest" type is answered with the concrete version 1.
const (
	MediaJSON       = "application/vnd.pypi.simple.v1+json"
	MediaHTML       = "application/vnd.pypi.simple.v1+html"
	MediaLatestJSON = "application/vnd.pypi.simple.latest+json"
	MediaLatestHTML = "application/vnd.pypi.simple.latest+html"
	MediaTextHTML   = "text/html"
)

// offer is a media type Quader answers, the form it stands for and the Content-Type of the answer.
type offer struct {
	media, contentType string
	form               Form
}

// offers are the media types in Quader's order of preference: at equal quality HTML comes first, so a client that sends no Accept, or
// */*, gets HTML (R-PYPI-006).
func offers() []offer {
	return []offer{
		{MediaTextHTML, "text/html; charset=utf-8", HTML},
		{MediaHTML, MediaHTML, HTML},
		{MediaLatestHTML, MediaHTML, HTML},
		{MediaJSON, MediaJSON, JSON},
		{MediaLatestJSON, MediaJSON, JSON},
	}
}

// Negotiate chooses the form of a page by the request's Accept and its q-values (RFC 9110 section 12.5.1, PEP 691): each offer takes the
// quality of the most specific range that matches it, the highest quality wins, and a tie goes to the earlier offer. No Accept is */*.
// ok is false when no offer has a quality above zero: the answer is 406.
func Negotiate(accept string) (form Form, contentType string, ok bool) {
	if strings.TrimSpace(accept) == "" {
		accept = "*/*"
	}
	ranges := parseAccept(accept)
	best, bestQ := -1, 0.0
	for i, o := range offers() {
		if q := quality(ranges, o.media); q > bestQ {
			best, bestQ = i, q
		}
	}
	if best < 0 {
		return 0, "", false
	}
	o := offers()[best]
	return o.form, o.contentType, true
}

// mediaRange is one member of Accept: a type and a subtype, either "*", and the quality.
type mediaRange struct {
	typ, sub string
	q        float64
}

// parseAccept reads the members of an Accept header; a member that is no media range is skipped.
func parseAccept(accept string) []mediaRange {
	var out []mediaRange
	for _, part := range strings.Split(accept, ",") {
		media, params, _ := strings.Cut(part, ";")
		typ, sub, ok := strings.Cut(strings.ToLower(strings.TrimSpace(media)), "/")
		if !ok || typ == "" || sub == "" || (typ == "*" && sub != "*") {
			continue
		}
		r := mediaRange{typ: typ, sub: sub, q: 1}
		for _, p := range strings.Split(params, ";") {
			k, v, ok := strings.Cut(strings.TrimSpace(p), "=")
			if !ok || !strings.EqualFold(strings.TrimSpace(k), "q") {
				continue
			}
			f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
			if err != nil || f < 0 || f > 1 {
				f = 0
			}
			r.q = f
		}
		out = append(out, r)
	}
	return out
}

// quality is the quality the ranges give a media type: that of the most specific matching range (type/subtype before type/* before
// */*), 0 when none matches.
func quality(ranges []mediaRange, media string) float64 {
	typ, sub, _ := strings.Cut(media, "/")
	q, rank := 0.0, 0
	for _, r := range ranges {
		var k int
		switch {
		case r.typ == typ && r.sub == sub:
			k = 3
		case r.typ == typ && r.sub == "*":
			k = 2
		case r.typ == "*":
			k = 1
		default:
			continue
		}
		if k > rank || (k == rank && r.q > q) {
			q, rank = r.q, k
		}
	}
	return q
}
