package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// The index of gaps: the part of docs/security/README.md between the marker pair of the block "gaps" holds one row per page of
// docs/security (the README excepted), in file-name order, naming the page's own `### H-<n> · <title>` headings in page order.
// The gaps of the spec pages that a security page links in its `What this does not cover` section are not repeated: they stand
// on that page under their number. The rest of the README is written by hand and never touched.

const (
	gapsBlock   = "gaps"
	gapsSection = "What this does not cover"
	gapsReadme  = "docs/security/README.md"
)

var gapRowPage = regexp.MustCompile(`^\| \[([^\]]+\.md)\]\([^)#\s]+#what-this-does-not-cover\) \|`)

// gapPage is a page of docs/security: its file name and its gap headings, each as ID and anchor, in page order.
type gapPage struct {
	Rel  string
	Gaps [][2]string
}

// loadGapPages reads the pages of docs/security. A page without the section `What this does not cover`, and a gap heading
// outside that section, are errors: the form of the directory puts every gap there, and the index links the section.
func loadGapPages(dir string) ([]gapPage, []string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, err
	}
	var pages []gapPage
	var errs []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") || e.Name() == "README.md" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name())) //nolint:gosec // G304: a page below the repository root given on the command line
		if err != nil {
			return nil, nil, err
		}
		p, pageErrs := parseGapPage(e.Name(), string(data))
		pages = append(pages, p)
		errs = append(errs, pageErrs...)
	}
	sort.Slice(pages, func(i, j int) bool { return pages[i].Rel < pages[j].Rel })
	return pages, errs, nil
}

// parseGapPage reads one page's gap headings with their anchors, numbered as the Markdown hosts number repeated headings.
func parseGapPage(rel, text string) (gapPage, []string) {
	p := gapPage{Rel: rel}
	lines := strings.Split(text, "\n")
	visible, _ := visibleLines(lines, nil)
	used := map[string]int{}
	section, hasSection := "", false
	var errs []string
	for _, idx := range visible {
		m := atxHeading.FindStringSubmatch(lines[idx])
		if m == nil {
			continue
		}
		base := headingSlug(m[2])
		anchor := base
		if n := used[base]; n > 0 {
			anchor = fmt.Sprintf("%s-%d", base, n)
		}
		used[base]++
		if len(m[1]) == 2 {
			section = m[2]
			hasSection = hasSection || section == gapsSection
		}
		h := hHeading.FindStringSubmatch(lines[idx])
		if h == nil {
			continue
		}
		if section != gapsSection {
			errs = append(errs, fmt.Sprintf("docs/security/%s:%d: %s stands outside the section `%s`, where every gap of the page belongs",
				rel, idx+1, h[1], gapsSection))
		}
		p.Gaps = append(p.Gaps, [2]string{h[1], anchor})
	}
	if !hasSection {
		errs = append(errs, fmt.Sprintf("docs/security/%s: the page has no section `## %s`", rel, gapsSection))
	}
	return p, errs
}

// gapRow is the page's row of the index: the page linked to its section, then its gap headings or "none".
func gapRow(p gapPage) string {
	cells := make([]string, 0, len(p.Gaps))
	for _, g := range p.Gaps {
		cells = append(cells, fmt.Sprintf("[%s](%s#%s)", g[0], p.Rel, g[1]))
	}
	heads := "none"
	if len(cells) > 0 {
		heads = strings.Join(cells, ", ")
	}
	return fmt.Sprintf("| [%s](%s#what-this-does-not-cover) | %s |", p.Rel, p.Rel, heads)
}

// generateGaps reads the security README at path and the pages beside it and returns the README with its index regenerated.
func generateGaps(path string) (string, []string, error) {
	text, err := os.ReadFile(path) //nolint:gosec // G304: fixed path below the repository root given on the command line
	if err != nil {
		return "", []string{gapsReadme + " does not exist; it holds the prose around the generated index of gaps"}, nil
	}
	pages, errs, err := loadGapPages(filepath.Dir(path))
	if err != nil || len(errs) > 0 {
		return "", errs, err
	}
	out, errs := renderGaps(pages, string(text))
	return out, errs, nil
}

// renderGaps replaces the generated part of the security README. A row of the index outside the marker pair is an error.
func renderGaps(pages []gapPage, text string) (string, []string) {
	begin, end := markerPair(gapsBlock)
	if strings.Count(text, begin) != 1 || strings.Count(text, end) != 1 || strings.Index(text, begin) > strings.Index(text, end) {
		return "", []string{fmt.Sprintf("%s: marker pair for block %q missing or malformed", gapsReadme, gapsBlock)}
	}
	var errs []string
	inside := false
	for i, l := range strings.Split(text, "\n") {
		switch {
		case l == begin:
			inside = true
		case l == end:
			inside = false
		case !inside && gapRowPage.MatchString(l):
			errs = append(errs, fmt.Sprintf("%s:%d: a row of the index of gaps stands outside the generated part; the index is "+
				"generated from the pages' gap headings: delete the row and run `%s`", gapsReadme, i+1, regenerate))
		}
	}
	rows := []string{"| Page | Gap headings on the page |", "|---|---|"}
	for _, p := range pages {
		rows = append(rows, gapRow(p))
	}
	head, rest, _ := strings.Cut(text, begin)
	_, tail, _ := strings.Cut(rest, end)
	return head + begin + "\n" + strings.Join(rows, "\n") + "\n" + end + tail, errs
}

// gapRows returns the rows of the generated part of the security README by page.
func gapRows(text string) map[string]string {
	begin, end := markerPair(gapsBlock)
	_, rest, _ := strings.Cut(text, begin)
	region, _, _ := strings.Cut(rest, end)
	out := map[string]string{}
	for _, l := range strings.Split(region, "\n") {
		if m := gapRowPage.FindStringSubmatch(l); m != nil {
			out[m[1]] = l
		}
	}
	return out
}

// gapsDiff names the rows in which the committed index differs from the generated one: a page without a row, a row without a
// page, a row that no longer names the page's gap headings.
func gapsDiff(committed, generated string) []string {
	old, gen := gapRows(committed), gapRows(generated)
	var pages []string
	for p := range gen {
		pages = append(pages, p)
	}
	for p := range old {
		if _, ok := gen[p]; !ok {
			pages = append(pages, p)
		}
	}
	sort.Strings(pages)
	var out []string
	for _, p := range pages {
		o, inOld := old[p]
		g, inGen := gen[p]
		switch {
		case !inOld:
			out = append(out, fmt.Sprintf("%s: docs/security/%s has no row in the index of gaps", gapsReadme, p))
		case !inGen:
			out = append(out, fmt.Sprintf("%s: the index of gaps has a row for %s, which is no page of docs/security", gapsReadme, p))
		case o != g:
			out = append(out, fmt.Sprintf("%s: the row of %s no longer names the page's gap headings (docs/security/%s)", gapsReadme, p, p))
		}
	}
	if len(out) > diffShown {
		out = append(out[:diffShown], fmt.Sprintf("%s: and %d more rows", gapsReadme, len(out)-diffShown))
	}
	if len(out) > 0 {
		out = append(out, fmt.Sprintf("%s: the index is generated: run `%s` and commit the result", gapsReadme, regenerate))
	}
	return out
}
