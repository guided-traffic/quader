package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Priority values of the rubric, in rubric order.
const (
	prioMVP   = "MVP"
	prioP1    = "P1"
	prioP2    = "P2"
	prioLater = "Later"
	prioOut   = "Out of scope"

	quaderOnly = "quader-only"
)

func priorities() []string { return []string{prioMVP, prioP1, prioP2, prioLater, prioOut} }

func inScopePriorities() []string { return []string{prioMVP, prioP1, prioP2, prioLater} }

const (
	idPattern   = `[A-Z][A-Z0-9]*(?:-[A-Z0-9]+)*-[0-9]+`
	prioPattern = `(MVP|P1|P2|Later|Out of scope)`
)

var (
	catHeading   = regexp.MustCompile(`^### (` + idPattern + `) · (\S.*?)\s*$`)
	catLookalike = regexp.MustCompile(`^### +[A-Z][A-Z0-9]*(?:-[A-Z0-9]+)*-[0-9]`)
	catPriority  = regexp.MustCompile(`^Priority: \*\*` + prioPattern + `\*\*\s*$`)
	reqHeading   = regexp.MustCompile(`^### (R-` + idPattern + `) · (\S.*?)\s*$`)
	reqLookalike = regexp.MustCompile(`^### +R-`)
	reqPriority  = regexp.MustCompile(`^Priority: \*\*` + prioPattern + `\*\* · Covers: (\S.*?)\s*$`)
	catalogID    = regexp.MustCompile(`^` + idPattern + `$`)
	qHeading     = regexp.MustCompile(`^### (Q-` + idPattern + `) · `)
	hHeading     = regexp.MustCompile(`^### (H-[0-9]+) · `)
	// anyIDHead is a heading of any level, in a fence or not, that begins with an identifier: a requirement's or a catalogue entry's own
	// heading, a quote of it, or another heading under its identifier (underOneHeading).
	anyIDHead = regexp.MustCompile(`^#{1,6}[ \t]+(` + idPattern + `)\b`)
	fenceLine = regexp.MustCompile("^\\s*(`{3,}|~{3,})(.*)$")
	h1Line    = regexp.MustCompile(`^# (\S.*?)\s*$`)
)

type feature struct {
	ID, Title, Priority string
	Page                string // path below docs/features
	Line                int
}

type requirement struct {
	ID, Title, Priority string
	Covers              []string
	Page                string // path below docs/spec
	Line                int
	// Built is true when the requirement's block says it is built and says of nothing in it that it is not (builtStatus).
	Built bool
}

var (
	// builtMark begins a line of a requirement's block that says it is built: `Built …`, `*Built*`, `**Built**`,
	// `Status: **Built**`, `**Status.** Built`.
	builtMark = regexp.MustCompile(`^(?:Status: |\*\*Status\.\*\* )?\*{0,2}Built\b`)
	// notBuilt anywhere in the block keeps it from counting as built: a part not built, or a block that is not built at all.
	notBuilt     = regexp.MustCompile(`(?i)\b(?:not (?:yet )?built|partly built|unbuilt)\b`)
	blockHeading = regexp.MustCompile(`^#{1,3} `)
)

// builtStatus reads a requirement's block for its status: below are the visible lines after its heading, and the block ends at the
// next heading of level three or above. It is built when a line begins with builtMark and no line names a part not built. A block
// that says neither is not counted as built: only a requirement the specification marks built in whole is held to its tests.
func builtStatus(lines []string, below []int) bool {
	built := false
	for _, idx := range below {
		line := lines[idx]
		if blockHeading.MatchString(line) {
			break
		}
		if !strings.Contains(line, "uilt") { // what both expressions need; most lines have neither
			continue
		}
		if notBuilt.MatchString(line) {
			return false
		}
		if builtMark.MatchString(line) {
			built = true
		}
	}
	return built
}

type page struct {
	Rel, Title string
	Features   []feature
}

// corpus is everything read from docs/features and docs/spec plus the
// problems found while reading it.
type corpus struct {
	Pages     map[string]*page
	Reqs      []requirement
	Questions []question // the decided questions of every page below docs except the catalog, in walk order
	Fenced    []string   // headings skipped inside code fences
	Errors    []string
	// idHeads are the headings below docs that begin with an identifier, the catalogue's pages first, then the others in walk order
	// (anyIDHead).
	idHeads []idHead
}

// idHead is a heading that begins with an identifier: where it stands, its line, and whether a code fence holds it.
type idHead struct {
	ID, Page, Text string // Page is relative to docs
	Line           int
	Fenced         bool
}

func (c *corpus) errorf(format string, args ...any) {
	c.Errors = append(c.Errors, fmt.Sprintf(format, args...))
}

// markdownFiles lists the .md files below dir in walk order (names sorted
// within each directory), as slash-separated paths relative to dir.
func markdownFiles(dir string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(d.Name(), ".md") {
			rel, err := filepath.Rel(dir, p)
			if err != nil {
				return err
			}
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	return out, err
}

// readLines splits a file into lines and returns the indexes of the lines that
// lie outside fenced code blocks. Headings inside a fence are recorded in
// fenced; an unclosed fence is an error.
func readLines(path, shown string, c *corpus) (lines []string, visible []int, err error) {
	data, err := os.ReadFile(path) //nolint:gosec // G304: path below the repository root given on the command line
	if err != nil {
		return nil, nil, err
	}
	lines = strings.Split(string(data), "\n")
	visible, fenceOpen := visibleLines(lines, func(idx int, line string) {
		c.Fenced = append(c.Fenced, fmt.Sprintf("%s:%d: %s", shown, idx+1, line))
	})
	if fenceOpen > 0 {
		c.errorf("%s:%d: code fence opened here is never closed", shown, fenceOpen)
	}
	return lines, visible, nil
}

// visibleLines returns the indexes of lines outside fenced code blocks. The
// callback receives each "### " line found inside a fence. The second result is
// the 1-based line of a fence that is never closed, or 0.
func visibleLines(lines []string, inFence func(idx int, line string)) ([]int, int) {
	var visible []int
	var fenceChar byte
	fenceLen, fenceAt := 0, 0
	for idx, line := range lines {
		var m []string
		if strings.Contains(line, "```") || strings.Contains(line, "~~~") { // what fenceLine needs; most lines have neither
			m = fenceLine.FindStringSubmatch(line)
		}
		if fenceChar == 0 {
			if m != nil && (m[1][0] != '`' || !strings.Contains(m[2], "`")) {
				fenceChar, fenceLen, fenceAt = m[1][0], len(m[1]), idx+1
				continue
			}
			visible = append(visible, idx)
			continue
		}
		if m != nil && m[1][0] == fenceChar && len(m[1]) >= fenceLen && strings.TrimSpace(m[2]) == "" {
			fenceChar = 0
			continue
		}
		if inFence != nil && strings.HasPrefix(line, "### ") {
			inFence(idx, line)
		}
	}
	if fenceChar != 0 {
		return visible, fenceAt
	}
	return visible, 0
}

func nextLine(lines []string, idx int) string {
	if idx+1 < len(lines) {
		return lines[idx+1]
	}
	return ""
}

func parseCatalog(docs string, c *corpus) error {
	dir := filepath.Join(docs, "features")
	files, err := markdownFiles(dir)
	if err != nil {
		return err
	}
	for _, rel := range files {
		lines, visible, err := readLines(filepath.Join(dir, filepath.FromSlash(rel)), "features/"+rel, c)
		if err != nil {
			return err
		}
		c.idHeads = append(c.idHeads, idHeads("features/"+rel, lines, visible)...)
		title := ""
		var feats []feature
		for _, idx := range visible {
			line := lines[idx]
			if title == "" {
				if m := h1Line.FindStringSubmatch(line); m != nil {
					title = m[1]
				}
			}
			if !strings.HasPrefix(line, "### ") {
				continue
			}
			where := fmt.Sprintf("features/%s:%d", rel, idx+1)
			m := catHeading.FindStringSubmatch(line)
			if m == nil {
				if catLookalike.MatchString(line) || strings.Contains(line, " · ") {
					c.errorf("%s: entry heading not in the form '### <ID> · <Title>': %s", where, line)
				}
				continue
			}
			p := catPriority.FindStringSubmatch(nextLine(lines, idx))
			if p == nil {
				c.errorf("%s: %s has no 'Priority: **<P>**' line directly below, with <P> one of %s",
					where, m[1], strings.Join(priorities(), ", "))
				continue
			}
			feats = append(feats, feature{ID: m[1], Title: m[2], Priority: p[1], Page: rel, Line: idx + 1})
		}
		if len(feats) == 0 {
			continue
		}
		if title == "" {
			c.errorf("features/%s: page has entries but no '# ' title", rel)
			title = rel
		}
		c.Pages[rel] = &page{Rel: rel, Title: title, Features: feats}
	}
	return nil
}

func parseSpec(docs string, c *corpus) error {
	dir := filepath.Join(docs, "spec")
	files, err := markdownFiles(dir)
	if err != nil {
		return err
	}
	for _, rel := range files {
		lines, visible, err := readLines(filepath.Join(dir, filepath.FromSlash(rel)), "spec/"+rel, c)
		if err != nil {
			return err
		}
		for vi, idx := range visible {
			line := lines[idx]
			if !reqLookalike.MatchString(line) {
				continue
			}
			where := fmt.Sprintf("spec/%s:%d", rel, idx+1)
			m := reqHeading.FindStringSubmatch(line)
			if m == nil {
				c.errorf("%s: requirement heading not in the form '### R-<...>-<n> · <Title>': %s", where, line)
				continue
			}
			p := reqPriority.FindStringSubmatch(nextLine(lines, idx))
			if p == nil {
				c.errorf("%s: %s has no 'Priority: **<P>** · Covers: ...' line directly below, with <P> one of %s",
					where, m[1], strings.Join(priorities(), ", "))
				continue
			}
			var covers []string
			tokens := strings.Split(p[2], ",")
			for i := range tokens {
				tokens[i] = strings.TrimSpace(tokens[i])
			}
			for _, tok := range tokens {
				switch {
				case tok == quaderOnly:
				case !catalogID.MatchString(tok):
					c.errorf("%s: %s Covers token is neither a catalog ID nor '%s': %q", where, m[1], quaderOnly, tok)
				case contains(covers, tok):
					c.errorf("%s: %s lists %s twice in Covers", where, m[1], tok)
				default:
					covers = append(covers, tok)
				}
			}
			if contains(tokens, quaderOnly) && len(tokens) > 1 {
				c.errorf("%s: %s mixes '%s' with catalog IDs", where, m[1], quaderOnly)
			}
			c.Reqs = append(c.Reqs, requirement{
				ID: m[1], Title: m[2], Priority: p[1], Covers: covers, Page: rel, Line: idx + 1,
				Built: builtStatus(lines, visible[vi+1:]),
			})
		}
	}
	return nil
}

// checkQuestionsAndGaps scans every page below docs for decided questions
// (### Q-<AREA>-<n> · …) and security gaps (### H-<n> · …) and reports
// duplicates. The lines come from all pages, since a Q- heading lives on spec
// pages and on the roadmap, an H- heading on spec and security pages. Each
// question is kept with its block for the index of docs/decisions.md.
func checkQuestionsAndGaps(docs string, c *corpus) error {
	files, err := markdownFiles(docs)
	if err != nil {
		return err
	}
	seen := map[string][]string{}
	var order []string
	for _, rel := range files {
		if strings.HasPrefix(rel, "features/") {
			continue
		}
		scratch := &corpus{}
		lines, visible, err := readLines(filepath.Join(docs, filepath.FromSlash(rel)), rel, scratch)
		if err != nil {
			return err
		}
		if !strings.HasPrefix(rel, "spec/") { // spec pages report their own fences
			c.Errors = append(c.Errors, scratch.Errors...)
		}
		c.idHeads = append(c.idHeads, idHeads(rel, lines, visible)...)
		for vi, idx := range visible {
			if !strings.HasPrefix(lines[idx], "### ") {
				continue // neither heading: both start with it
			}
			var id string
			if m := qHeading.FindStringSubmatch(lines[idx]); m != nil {
				id = m[1]
				c.Questions = append(c.Questions, question{
					ID: id, Heading: strings.TrimPrefix(lines[idx], "### "), Page: rel, Line: idx + 1,
					Body: lines[idx+1 : blockEnd(lines, visible[vi+1:])],
				})
			} else if m := hHeading.FindStringSubmatch(lines[idx]); m != nil {
				id = m[1]
			} else {
				continue
			}
			if _, ok := seen[id]; !ok {
				order = append(order, id)
			}
			seen[id] = append(seen[id], fmt.Sprintf("%s:%d", rel, idx+1))
		}
	}
	for _, id := range order {
		if len(seen[id]) > 1 {
			kind := "question"
			if strings.HasPrefix(id, "H-") {
				kind = "gap"
			}
			c.errorf("duplicate %s ID %s: %s", kind, id, strings.Join(seen[id], ", "))
		}
	}
	return nil
}

// idHeads lists the headings of a page that begin with an identifier, those inside a code fence marked.
func idHeads(rel string, lines []string, visible []int) []idHead {
	shown := make(map[int]bool, len(visible))
	for _, idx := range visible {
		shown[idx] = true
	}
	var out []idHead
	for idx, line := range lines {
		if !strings.HasPrefix(line, "#") || !strings.Contains(line, "-") { // what anyIDHead needs; most lines have neither
			continue
		}
		if m := anyIDHead.FindStringSubmatch(line); m != nil {
			out = append(out, idHead{ID: m[1], Page: rel, Text: line, Line: idx + 1, Fenced: !shown[idx]})
		}
	}
	return out
}

// planDir holds the plan's working pages below docs. They name their own items with prefixes the catalogue does not reserve (the
// security review's findings SEC-<n>), so a catalogue ID's heading there is not counted (Q-ARCH-1510); a requirement ID's prefix is
// reserved and is counted there too.
const planDir = "projektplan/"

// ownHeading is where an identifier's own heading stands (relative to docs, with its line) and its text.
type ownHeading struct{ Where, Text string }

// underOneHeading refuses a requirement ID or a catalogue ID under more than one heading (Q-ARCH-1496, Q-ARCH-1510).
func underOneHeading(c *corpus) {
	reqs := map[string]ownHeading{}
	var reqAt []string
	for _, r := range c.Reqs {
		where := fmt.Sprintf("spec/%s:%d", r.Page, r.Line)
		reqs[r.ID] = ownHeading{Where: where, Text: "### " + r.ID + " · " + r.Title}
		reqAt = append(reqAt, where)
	}
	oneHeading(c, "requirement", reqs, reqAt, func(h idHead) bool { return strings.HasPrefix(h.ID, "R-") })
	entries := map[string]ownHeading{}
	var entryAt []string
	for _, p := range c.Pages {
		for _, f := range p.Features {
			where := fmt.Sprintf("features/%s:%d", f.Page, f.Line)
			entries[f.ID] = ownHeading{Where: where, Text: "### " + f.ID + " · " + f.Title}
			entryAt = append(entryAt, where)
		}
	}
	oneHeading(c, "catalog", entries, entryAt, func(h idHead) bool {
		_, ok := entries[h.ID]
		return ok && !strings.HasPrefix(h.Page, planDir)
	})
}

// oneHeading refuses an identifier of one kind under more than one heading: its own heading (own, at every place in at), and any other
// heading of any page below docs, of any level, that begins with it. A heading inside a code fence that is the identifier's own heading
// word for word quotes it and is not another; a fenced heading of a requirement ID no spec page defines is an example and stands alone.
// The kind's headings are those takes accepts: every requirement ID's, and of the catalogue's shape only the IDs the catalogue defines,
// since the shape is shared with the decisions and the gaps. Two own headings of one ID are the duplicate that load reports.
func oneHeading(c *corpus, kind string, own map[string]ownHeading, ownAt []string, takes func(h idHead) bool) {
	at := make(map[string]bool, len(ownAt))
	for _, where := range ownAt {
		at[where] = true
	}
	heads := map[string][]string{}
	others := map[string]int{}
	var order []string
	for _, h := range c.idHeads {
		if !takes(h) {
			continue
		}
		where := fmt.Sprintf("%s:%d", h.Page, h.Line)
		o, defined := own[h.ID]
		if !at[where] && defined && h.Fenced && h.Text == o.Text {
			continue // a quote of the identifier's own heading
		}
		if _, ok := heads[h.ID]; !ok {
			order = append(order, h.ID)
		}
		heads[h.ID] = append(heads[h.ID], where)
		if !at[where] {
			others[h.ID]++
		}
	}
	for _, id := range order {
		if _, defined := own[id]; others[id] > 1 || defined && others[id] > 0 {
			c.errorf("%s ID %s stands under more than one heading: %s", kind, id, strings.Join(heads[id], ", "))
		}
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// load reads docs/features and docs/spec under the docs directory and applies
// the generator's rules. Problems accumulate in corpus.Errors.
func load(docs string) (*corpus, error) {
	c := &corpus{Pages: map[string]*page{}}
	if err := parseCatalog(docs, c); err != nil {
		return nil, err
	}
	if err := parseSpec(docs, c); err != nil {
		return nil, err
	}
	if err := checkQuestionsAndGaps(docs, c); err != nil {
		return nil, err
	}

	catalogAt := map[string][]string{}
	var catalogOrder []string
	rels := make([]string, 0, len(c.Pages))
	for rel := range c.Pages {
		rels = append(rels, rel)
	}
	sort.Strings(rels)
	for _, rel := range rels {
		for _, f := range c.Pages[rel].Features {
			if _, ok := catalogAt[f.ID]; !ok {
				catalogOrder = append(catalogOrder, f.ID)
			}
			catalogAt[f.ID] = append(catalogAt[f.ID], fmt.Sprintf("features/%s:%d", f.Page, f.Line))
		}
	}
	for _, id := range catalogOrder {
		if len(catalogAt[id]) > 1 {
			c.errorf("duplicate catalog ID %s: %s", id, strings.Join(catalogAt[id], ", "))
		}
	}
	reqAt := map[string][]string{}
	var reqOrder []string
	for _, r := range c.Reqs {
		if _, ok := reqAt[r.ID]; !ok {
			reqOrder = append(reqOrder, r.ID)
		}
		reqAt[r.ID] = append(reqAt[r.ID], fmt.Sprintf("spec/%s:%d", r.Page, r.Line))
	}
	for _, id := range reqOrder {
		if len(reqAt[id]) > 1 {
			c.errorf("duplicate requirement ID %s: %s", id, strings.Join(reqAt[id], ", "))
		}
	}
	underOneHeading(c)
	for _, r := range c.Reqs {
		for _, fid := range r.Covers {
			if _, ok := catalogAt[fid]; !ok {
				c.errorf("spec/%s:%d: %s covers %s, which is not in the catalog", r.Page, r.Line, r.ID, fid)
			}
		}
	}
	return c, nil
}
