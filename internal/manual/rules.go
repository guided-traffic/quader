package manual

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
)

// The page rules (Q-UI-1678): as long as necessary, as short as possible, and illustrated. Held by the test of this package over
// every page but those it still lists as not rewritten; CheckRules is the check, so that a test can run it on a page of its own.

// The bounds of a page's text.
const (
	maxSummaryWords  = 25
	maxSentenceWords = 40
)

// maxWords is the most words a page of a kind may hold (prose and tables, not code); 0 is no bound.
func maxWords(k Kind) int {
	switch k {
	case KindConcept:
		return 800
	case KindTask:
		return 1200
	case KindFormat:
		return 1500
	case KindRunbook:
		return 2500
	}
	return 0
}

// pageStats is what the rules measure of a page.
type pageStats struct {
	// words counts the prose and the tables, the summary included, code and diagrams not.
	words int
	// long are the beginnings of the sentences of more than maxSentenceWords words outside tables and code.
	long []string
	// tables, diagrams, shots and code count the page's tables, drawn diagrams, screenshots and code blocks.
	tables, diagrams, shots, code int
}

// sentenceEnd is the last word of a sentence: one that ends with a full stop, a question or an exclamation mark, maybe in quotes,
// brackets or emphasis.
var sentenceEnd = regexp.MustCompile(`[.!?]["”')\]*_]*$`)

// sentences splits prose into its sentences, each as its words.
func sentences(prose string) [][]string {
	var out [][]string
	var cur []string
	for _, w := range strings.Fields(prose) {
		cur = append(cur, w)
		if sentenceEnd.MatchString(w) && w != "e.g." && w != "i.e." {
			out = append(out, cur)
			cur = nil
		}
	}
	if len(cur) > 0 {
		out = append(out, cur)
	}
	return out
}

// measure counts a page's words, its long sentences and its illustrations.
func measure(doc ast.Node, src []byte) pageStats {
	var st pageStats
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := n.(type) {
		case *ast.Paragraph, *ast.TextBlock:
			for _, s := range sentences(plainText(n, src)) {
				st.words += len(s)
				if len(s) > maxSentenceWords {
					st.long = append(st.long, strings.Join(s[:8], " ")+" …")
				}
			}
			return ast.WalkSkipChildren, nil
		case *ast.Heading, *east.TableCell, *availabilityItem:
			st.words += len(strings.Fields(plainText(n, src)))
			return ast.WalkSkipChildren, nil
		case *east.Table:
			st.tables++
		case *diagramNode:
			st.diagrams++
		case *shotNode:
			st.shots++
		case *ast.FencedCodeBlock, *ast.CodeBlock:
			st.code++
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	return st
}

// CheckRules checks every page against the page rules of its kind, except the pages notRewritten names (`<section>/<page>`),
// which are held to the rules once they are rewritten: a page of that list that keeps every rule must leave it, so the list only
// shrinks.
func CheckRules(m *Manual, notRewritten []string) []error {
	var problems []error
	for _, key := range notRewritten {
		if _, ok := m.Page(key); !ok {
			problems = append(problems, fmt.Errorf("%s: listed as not rewritten, but the documentation has no such page", key))
		}
	}
	for _, p := range m.Pages() {
		broken := pageRules(p)
		exempt := slices.Contains(notRewritten, p.Key())
		switch {
		case exempt && len(broken) == 0:
			problems = append(problems, fmt.Errorf("%s keeps every page rule: take it off the list of pages not rewritten", p.Key()))
		case !exempt:
			for _, b := range broken {
				problems = append(problems, fmt.Errorf("%s: %s", p.Key(), b))
			}
		}
	}
	return problems
}

// pageRules lists the rules a page breaks.
func pageRules(p *Page) []string {
	var broken []string
	if p.Kind == KindReference {
		return nil
	}
	sum := sentences(p.Summary)
	words := 0
	for _, s := range sum {
		words += len(s)
	}
	switch {
	case len(sum) != 1:
		broken = append(broken, fmt.Sprintf("the summary is %d sentences, not one", len(sum)))
	case words > maxSummaryWords:
		broken = append(broken, fmt.Sprintf("the summary has %d words, more than %d", words, maxSummaryWords))
	}
	if strings.HasPrefix(p.Summary, "This page") {
		broken = append(broken, `the summary starts "This page"; say what the reader does or learns`)
	}
	st := p.stats
	if total := st.words + words; maxWords(p.Kind) > 0 && total > maxWords(p.Kind) {
		broken = append(broken, fmt.Sprintf("%d words, more than the %d of a %s page", total, maxWords(p.Kind), p.Kind))
	}
	for _, s := range st.long {
		broken = append(broken, fmt.Sprintf("a sentence of more than %d words: %q", maxSentenceWords, s))
	}
	if st.tables+st.diagrams+st.shots == 0 {
		broken = append(broken, "no table, diagram or screenshot")
	}
	switch p.Kind {
	case KindConcept:
		if st.diagrams == 0 {
			broken = append(broken, "a concept page without a diagram")
		}
	case KindTask:
		if st.shots == 0 {
			broken = append(broken, "a task page without a screenshot of the screen it happens on")
		}
	case KindFormat:
		if st.shots == 0 || st.code == 0 {
			broken = append(broken, "a format page without the client's configuration as code and a screenshot of Set up client")
		}
	case KindRunbook:
		if st.tables == 0 {
			broken = append(broken, "a runbook without a table of symptom, cause and action")
		}
	}
	return broken
}
