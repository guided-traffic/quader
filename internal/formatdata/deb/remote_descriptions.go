package deb

import (
	"crypto/md5" //nolint:gosec // Description-md5 is the key apt names a long description by, not a security boundary (R-DEB-036)
	"encoding/hex"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/formats/deb/control"
)

// The long descriptions the upstream catalogue searches (formats/debian.md R-DEB-036, remote-curation.md Q-CUR-269). An archive gives a
// package's long description in one of two places: in the English translation of its component (i18n/Translation-en, Debian's and
// Ubuntu's archives, whose Packages records hold the short description and a Description-md5 only), or as the continuation lines of the
// Description field of the Packages record itself (most third-party archives). Both are kept as rows of deb_remote_descriptions under the
// Description-md5 the Packages row names, which a record that carries its long description inline is given as apt computes it, so the
// search joins one table whichever place the archive used.

const (
	// maxDescriptionBytes bounds one long description, as deb_remote_descriptions.text does: a longer one is cut at a character's end.
	maxDescriptionBytes = 8 << 10
	// maxDescriptionsBytes bounds the long descriptions one index keeps: beyond it the parse keeps none of the rest, and the rows of
	// the index are parsed as before. Debian's main component of trixie holds 24.9 MB of them (measured 2026-12-10).
	maxDescriptionsBytes = 64 << 20
)

// longDescription reads the long description of a Description field's value as the control reader gives it (the synopsis, then each
// continuation line without its leading space, "." for an empty line): the md5 apt names it by (over the field as written, the lines
// joined by a newline and a space, with a final newline) and the text after the synopsis, an empty line for ".", cut at
// maxDescriptionBytes. ok is false for a field without a long description.
func longDescription(value string) (sum, text string, ok bool) {
	synopsis, rest, found := strings.Cut(value, "\n")
	if !found || strings.TrimSpace(rest) == "" {
		return "", "", false
	}
	lines := strings.Split(rest, "\n")
	h := md5.New() //nolint:gosec // see the import
	h.Write([]byte(synopsis))
	for _, l := range lines {
		h.Write([]byte("\n "))
		h.Write([]byte(l))
	}
	h.Write([]byte("\n"))
	for i, l := range lines {
		if l == "." {
			lines[i] = ""
		}
	}
	return hex.EncodeToString(h.Sum(nil)), cutBytes(strings.TrimSpace(strings.Join(lines, "\n")), maxDescriptionBytes), true
}

// cutBytes keeps at most n bytes of s, valid UTF-8 only, ending at a character's end.
func cutBytes(s string, n int) string {
	s = strings.ToValidUTF8(s, "")
	if len(s) <= n {
		return s
	}
	s = s[:n]
	for len(s) > 0 && !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}

// descriptions collects the long descriptions of one index for its insert: each md5 once, at most maxDescriptionsBytes of text.
type descriptions struct {
	md5s, texts []string
	seen        map[string]bool
	bytes       int
	// full says that the bound was reached and a description was left out.
	full bool
}

// add keeps one long description; it reports whether it was kept.
func (d *descriptions) add(sum, text string) bool {
	if sum == "" || text == "" || d.seen[sum] {
		return false
	}
	if d.bytes+len(text) > maxDescriptionsBytes {
		d.full = true
		return false
	}
	if d.seen == nil {
		d.seen = map[string]bool{}
	}
	d.seen[sum] = true
	d.bytes += len(text)
	d.md5s = append(d.md5s, sum)
	d.texts = append(d.texts, text)
	return true
}

// pending is how many descriptions wait for their insert.
func (d *descriptions) pending() int { return len(d.md5s) }

// taken empties the batch of descriptions, keeping what was seen and counted.
func (d *descriptions) taken() (md5s, texts []string) {
	md5s, texts = d.md5s, d.texts
	d.md5s, d.texts = nil, nil
	return md5s, texts
}

// translationEntry reads a paragraph of an English translation index (Package, Description-md5, Description-en): its long description
// under its Description-md5, or under the md5 of its Description-en where it names none. It reports whether the paragraph holds one; a
// description the index repeats, or one beyond the bound, is not kept again.
func translationEntry(p control.Paragraph, d *descriptions) bool {
	value, ok := p.Get("Description-en")
	if !ok {
		return false
	}
	sum, text, ok := longDescription(value)
	if !ok {
		return false
	}
	if m := strings.ToLower(strings.TrimSpace(p.Value("Description-md5"))); md5RE.MatchString(m) {
		sum = m
	}
	d.add(sum, text)
	return true
}
