package main

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
)

// The Markdown the pages are written in: what the documentation site's renderer admits (internal/manual: a `# Title` line, a
// summary of plain text, raw HTML only <details> and <summary>, a literal angle bracket escaped) and what GitHub shows the same.

// doc builds one page.
type doc struct {
	b bytes.Buffer
}

// newDoc starts a page with its title and its summary, one sentence of plain text.
func newDoc(title, summary string) *doc {
	d := &doc{}
	fmt.Fprintf(&d.b, "# %s\n\n%s\n\n", title, summary)
	return d
}

// para writes a paragraph of Markdown as it is.
func (d *doc) para(md string) {
	d.b.WriteString(md)
	d.b.WriteString("\n\n")
}

// heading writes a second-level heading.
func (d *doc) heading(md string) {
	fmt.Fprintf(&d.b, "## %s\n\n", md)
}

// table writes a table whose cells are Markdown already escaped for a cell (cell, code).
func (d *doc) table(head []string, rows [][]string) {
	d.b.WriteString("| " + strings.Join(head, " | ") + " |\n|")
	for range head {
		d.b.WriteString("---|")
	}
	d.b.WriteString("\n")
	for _, r := range rows {
		d.b.WriteString("| " + strings.Join(r, " | ") + " |\n")
	}
	d.b.WriteString("\n")
}

// htmlText escapes the text of a raw HTML element: the summary is written as it is, so only the three characters HTML reads.
var htmlText = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// open starts a closed <details> block with its summary, plain text; close ends it.
func (d *doc) open(summary string) {
	fmt.Fprintf(&d.b, "<details>\n<summary>%s</summary>\n\n", htmlText.Replace(summary))
}

func (d *doc) close() {
	d.b.WriteString("</details>\n\n")
}

// code writes a fenced code block.
func (d *doc) code(lang, text string) {
	fmt.Fprintf(&d.b, "```%s\n%s\n```\n\n", lang, strings.TrimRight(text, "\n"))
}

// done ends the page with the line that names its source.
func (d *doc) done(source string) []byte {
	fmt.Fprintf(&d.b, "This page is generated from %s by `go generate ./internal/manual`; change the source, not the page.\n", source)
	return d.b.Bytes()
}

// count is a number with its noun, singular or plural.
func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// code is a value as inline code in a table cell.
func code(s string) string {
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, "|", `\|`)
	if strings.Contains(s, "`") {
		return "`` " + s + " ``"
	}
	return "`" + s + "`"
}

// cell is a text of a source as the content of a table cell: one line, its requirement and decision identifiers left out (clean),
// the characters Markdown would read as markup escaped outside its code spans, and a pipe escaped everywhere.
func cell(s string) string {
	return inline(clean(strings.Join(strings.Fields(s), " ")))
}

// inline escapes a line of text for Markdown: outside a code span the characters that start emphasis, a link, raw HTML or a table
// cell; inside one only the pipe, which ends a cell even there.
func inline(s string) string {
	parts := strings.Split(s, "`")
	if len(parts)%2 == 0 {
		// An odd number of backticks: the last one is a character, not the start of a span.
		parts[len(parts)-2] += "\\`" + parts[len(parts)-1]
		parts = parts[:len(parts)-1]
	}
	var b strings.Builder
	for i, p := range parts {
		if i%2 == 1 {
			b.WriteString("`" + strings.ReplaceAll(p, "|", `\|`) + "`")
			continue
		}
		for _, r := range p {
			if strings.ContainsRune(`\*_[]<>|`, r) {
				b.WriteByte('\\')
			}
			b.WriteRune(r)
		}
	}
	return b.String()
}

var (
	// parenthetical is a text in round brackets without nested brackets.
	parenthetical = regexp.MustCompile(`\s*\(([^()]*)\)`)
	// reference is an identifier of the specification (a requirement, a decision, an ADR, a gap, an invariant, a work package) or the
	// name of a page of the specification, which a reader of the documentation does not look up.
	reference = regexp.MustCompile(`\b(?:[RQ]-[A-Z0-9]+-\d+[a-z]?|ADR-\d+|H-\d+|INV-\d+|WP\d+(?:\.\d+)*[a-z]?)\b|(?:[\w./-]+/)?[\w-]+\.md\b`)
	// filler are the words that join references in a bracket ("R-AUTH-027 to R-AUTH-030", "R-AUTHZ-033 rule 5").
	filler = regexp.MustCompile(`\b(?:and|to|see|also)\b|(?:\b(?:rules?|items?|steps?)|§)\s*\d+[a-z]?\b|[,;:\s]`)
	// numbered is a part of a referenced requirement ("rule 5", "item 3", "step 2").
	numbered = regexp.MustCompile(`(?:\b(?:rules?|items?|steps?)|§)\s*\d+[a-z]?\b`)
	// separators is a run of commas and semicolons a removed reference leaves.
	separators = regexp.MustCompile(`\s*[,;]\s*(?:[,;]\s*)+`)
)

// clean leaves out the brackets of a text that hold only references to the specification, and the references in a bracket that also
// says something else ("(0.2 to 1.8 s measured, R-HA-059)" keeps "(0.2 to 1.8 s measured)").
func clean(s string) string {
	return parenthetical.ReplaceAllStringFunc(s, func(m string) string {
		inner := parenthetical.FindStringSubmatch(m)[1]
		if !reference.MatchString(inner) {
			return m
		}
		rest := reference.ReplaceAllString(inner, "")
		if strings.TrimSpace(filler.ReplaceAllString(rest, "")) == "" {
			return ""
		}
		// "rule 5" of a reference that went says nothing without it.
		rest = numbered.ReplaceAllString(rest, "")
		rest = strings.Trim(separators.ReplaceAllString(strings.Join(strings.Fields(rest), " "), ", "), " ,;")
		lead := m[:strings.Index(m, "(")]
		return lead + "(" + rest + ")"
	})
}
