package condapkg

import (
	"encoding/json"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The bounds of the facts of about.json a version keeps (R-CONDA-005, R-CONDA-022): a summary is a line, a description a few paragraphs.
const (
	MaxSummaryBytes     = 1 << 10
	MaxDescriptionBytes = 16 << 10
	MaxLicenseBytes     = 256
	maxURLBytes         = 2 << 10
)

// About are the facts of a file's info/about.json the screens show (R-CONDA-022): the summary, the description, the license, and the
// project's home page, source and documentation. A member that is no string, a URL that is not absolute http or https, and an empty
// value are none; a text past its bound is cut at a character boundary.
type About struct {
	Summary       string `json:"summary,omitempty"`
	Description   string `json:"description,omitempty"`
	License       string `json:"license,omitempty"`
	Home          string `json:"home,omitempty"`
	Source        string `json:"source,omitempty"`
	Documentation string `json:"documentation,omitempty"`
}

// ParseAbout reads the facts of an about.json Read kept (bounded and checked as a JSON object there); nil and a document that is no
// object give none.
func ParseAbout(raw json.RawMessage) About {
	var m map[string]json.RawMessage
	if len(raw) == 0 || json.Unmarshal(raw, &m) != nil {
		return About{}
	}
	text := func(key string, limit int) string {
		var s string
		if json.Unmarshal(m[key], &s) != nil {
			return ""
		}
		return Cut(strings.TrimSpace(s), limit)
	}
	link := func(key string) string {
		s := text(key, maxURLBytes+1)
		if len(s) > maxURLBytes {
			return ""
		}
		u, err := url.Parse(s)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return ""
		}
		return s
	}
	return About{
		Summary: text("summary", MaxSummaryBytes), Description: text("description", MaxDescriptionBytes),
		License: text("license", MaxLicenseBytes), Home: link("home"), Source: link("dev_url"), Documentation: link("doc_url"),
	}
}

// Empty reports whether the file's about.json gave no fact.
func (a About) Empty() bool { return a == About{} }

// Cut cuts s to at most n bytes at a character boundary.
func Cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// Depend is one entry of a record's depends or constrains, conda's match spec in the form "name [version [build]]" that conda-build
// and rattler-build write: the name, the version spec as written without its spaces ("" for any version) and the build ("" for any).
type Depend struct {
	Name, Version, Build string
}

// ParseDepend splits an entry into its name (splitName) and the version spec; a last word after a space is the build unless an operator, a
// "," or a "|" joins it to the spec (">=1.2, <2" is one spec). An entry that starts with no name, or with a pattern, has none.
func ParseDepend(s string) (Depend, bool) {
	s = strings.TrimSpace(s)
	name, rest := splitName(s)
	if name == "" || name[0] == '*' || name[0] == '^' {
		return Depend{}, false
	}
	d := Depend{Name: name}
	d.Version, d.Build = splitSpec(rest)
	return d, true
}

// splitName splits an entry where its name ends: before white space, an operator, a bracket, a condition or a comment, as conda reads it,
// whatever the name's characters ("libsigc++"). Whether it is a name a package may have is the caller's question (ValidName).
func splitName(s string) (name, rest string) {
	i := strings.IndexFunc(s, func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune("=<>!~[;#", r) })
	if i < 0 {
		return s, ""
	}
	return s[:i], s[i:]
}

// splitSpec splits what follows an entry's name into the version spec and the build.
func splitSpec(s string) (spec, build string) {
	fields := strings.Fields(s)
	if n := len(fields); n > 1 && !joined(fields[n-2], fields[n-1]) {
		build, fields = fields[n-1], fields[:n-1]
	}
	return strings.Join(fields, ""), build
}

// joined reports whether two words of an entry belong to one version spec: the first ends in, or the second starts with, an operator, a
// "," or a "|".
func joined(a, b string) bool {
	const ops = "<>=!~,|"
	return strings.ContainsAny(a[len(a)-1:], ops) || strings.ContainsAny(b[:1], ops)
}
