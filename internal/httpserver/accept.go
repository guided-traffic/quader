package httpserver

import "strings"

// PrefersHTML reports whether text/html is the preferred type of an Accept header: listed with a quality above that of every other
// type, or first at equal quality. An absent header or a wildcard prefers JSON. A browser's navigation prefers HTML; a package
// client, curl and a script's fetch do not. The directory index of /files/ (storage.md R-STOR-017) and the error page of /docs/
// (api-and-ui.md R-API-054) choose their answer by it.
func PrefersHTML(accept string) bool {
	best, bestQ := "", -1.0
	for part := range strings.SplitSeq(accept, ",") {
		mt, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		mt = strings.ToLower(strings.TrimSpace(mt))
		q := 1.0
		for prm := range strings.SplitSeq(params, ";") {
			if k, v, ok := strings.Cut(strings.TrimSpace(prm), "="); ok && strings.EqualFold(k, "q") {
				if f, ok := parseQ(v); ok {
					q = f
				}
			}
		}
		if q > 0 && q > bestQ && (mt == "text/html" || mt == "application/json") {
			best, bestQ = mt, q
		}
	}
	return best == "text/html"
}

// parseQ reads a quality value: digits with at most one dot, nothing else.
func parseQ(v string) (float64, bool) {
	var whole, frac float64
	div := 1.0
	seenDot := false
	for _, c := range strings.TrimSpace(v) {
		switch {
		case c == '.' && !seenDot:
			seenDot = true
		case c >= '0' && c <= '9':
			if seenDot {
				div *= 10
				frac += float64(c-'0') / div
			} else {
				whole = whole*10 + float64(c-'0')
			}
		default:
			return 0, false
		}
	}
	return whole + frac, true
}
