package pypi

import (
	"mime"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/formats/pypi/dist"
)

// versionAttributes are the facts of a version taken from its first file's core metadata (R-PYPI-009, R-PYPI-021, R-PYPI-023), stored
// as the version row's attributes: what the package screens show of a version and what its runtime and dependency rows are read from
// again (internal/formatdata/pypi). The description is not among them: a version's page reads it from the stored core metadata
// (Store.CoreMetadata), so that the version lists, which read every version's attributes, never carry a README.
type versionAttributes struct {
	Summary        string       `json:"summary,omitempty"`
	RequiresPython string       `json:"requiresPython,omitempty"`
	License        string       `json:"license,omitempty"`
	Keywords       []string     `json:"keywords,omitempty"`
	RequiresDist   []string     `json:"requiresDist,omitempty"`
	ProvidesExtra  []string     `json:"providesExtra,omitempty"`
	ProjectURLs    []projectURL `json:"projectUrls,omitempty"`
	Author         string       `json:"author,omitempty"`
	Maintainer     string       `json:"maintainer,omitempty"`
	// Readme is the media type of the description (Description-Content-Type without its parameters, text/x-rst when the metadata names
	// none, as the core metadata specification says), "" for a version without a description.
	Readme string `json:"readme,omitempty"`
}

// projectURL is a link of a version: a Project-URL's label and address, or the Home-page.
type projectURL struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// The bounds of the stored facts: a value of the metadata is one line of at most 64 KiB (dist.MaxLineBytes), and a version's row is read
// with every version of its project, so each text is cut at maxFact bytes and each list at maxFacts entries.
const (
	maxFact  = 1024
	maxFacts = 500
	// rstType is the description's media type when the metadata names none (the core metadata specification).
	rstType = "text/x-rst"
)

// attributesOf builds the stored facts of a version from its first file's core metadata.
func attributesOf(m dist.Metadata) versionAttributes {
	a := versionAttributes{
		Summary: fact(m.Summary), RequiresPython: fact(m.RequiresPython), License: fact(firstLine(m.License)),
		Keywords: factsOf(keywords(m.Keywords)), RequiresDist: factsOf(m.RequiresDist), ProvidesExtra: factsOf(m.ProvidesExtra),
		ProjectURLs: projectURLs(m.HomePage, m.ProjectURLs), Author: fact(m.Author), Maintainer: fact(m.Maintainer),
	}
	if strings.TrimSpace(m.Description) != "" {
		a.Readme = readmeType(m.DescriptionContentType)
	}
	return a
}

// keywords splits Keywords as the metadata versions write it: by commas, or by white space in a field without one.
func keywords(s string) []string {
	sep := func(r rune) bool { return r == ',' }
	if !strings.ContainsRune(s, ',') {
		sep = func(r rune) bool { return r == ' ' || r == '\t' }
	}
	var out []string
	for _, k := range strings.FieldsFunc(s, sep) {
		if k = strings.TrimSpace(k); k != "" {
			out = append(out, k)
		}
	}
	return out
}

// projectURLs are the links of a version: the Home-page first, then each Project-URL "Label, URL" whose address is not one already
// listed. An entry without an http or https address is no link.
func projectURLs(home string, raw []string) []projectURL {
	var out []projectURL
	add := func(label, url string) {
		label, url = fact(strings.TrimSpace(label)), strings.TrimSpace(url)
		if len(out) == maxFacts || len(url) > maxFact || !strings.HasPrefix(url, "https://") && !strings.HasPrefix(url, "http://") {
			return
		}
		for _, l := range out {
			if l.URL == url {
				return
			}
		}
		out = append(out, projectURL{Label: label, URL: url})
	}
	add("Homepage", home)
	for _, r := range raw {
		label, url, ok := strings.Cut(r, ",")
		if !ok {
			label, url = "", r
		}
		add(label, url)
	}
	return out
}

// readmeType is the media type of a Description-Content-Type, lower-cased without its parameters (`text/markdown; variant=GFM` is
// text/markdown); text/x-rst for none, and the value as written for one that does not parse.
func readmeType(s string) string {
	if strings.TrimSpace(s) == "" {
		return rstType
	}
	t, _, err := mime.ParseMediaType(s)
	if err != nil {
		return fact(strings.ToLower(strings.TrimSpace(s)))
	}
	return fact(t)
}

// firstLine is a value's first non-empty line: a License field that holds a whole license text is named by its first line.
func firstLine(s string) string {
	for l := range strings.Lines(s) {
		if l = strings.TrimSpace(l); l != "" {
			return l
		}
	}
	return ""
}

// fact cuts s at maxFact bytes on a character boundary.
func fact(s string) string {
	s = strings.TrimSpace(s)
	if len(s) <= maxFact {
		return s
	}
	cut := maxFact
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

// factsOf cuts each value and keeps at most maxFacts of them.
func factsOf(in []string) []string {
	if len(in) > maxFacts {
		in = in[:maxFacts]
	}
	var out []string
	for _, s := range in {
		out = append(out, fact(s))
	}
	return out
}
