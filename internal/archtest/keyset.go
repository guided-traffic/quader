package archtest

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// The keyset rule of R-API-010. A page of a list or a step of a walk that continues after a cursor reads the rows that come after
// it in the statement's order. The cursor names one place in that order only when it compares the very terms the rows are ordered
// by, in the same order and the same direction, and the last of them is unique: a statement that orders by one term more than its
// cursor compares lets a page end between two rows equal in the cursor's terms, and the next page skips the second (the members of
// a group, ordered by kind, name and source behind a cursor of kind and name); a comparison against the other direction, or an
// inclusive one, reads a row twice. The check reads every sqlc statement for a comparison with an argument named after… or
// cursor…, and holds the ORDER BY of the same SELECT to it. That the last term is unique among the rows the statement reads (a
// primary key, a unique index, a DISTINCT ON) it cannot see; the spec's R-API-010 asks it of every statement the check reads.

// keysetQueries is the tree of the sqlc statements the rule reads.
const keysetQueries = "internal/meta/postgres/queries"

// keysetExempt are the statements whose cursor the check does not read, each with the reason. An entry names a statement that
// exists: a stale one fails the check.
func keysetExempt() map[string]string {
	return map[string]string{
		"BastionFeedBehind": "a window of the lookback up to and including the cursor, bounded by max_rows, not a page",
		"DeliveryRequestsList": "a keyset of (open first, last_at DESC, id) written as the expanded OR of its terms, " +
			"since the first term sorts ascending and the others descending",
		"RemoteDownloadList": "a keyset of (state rank, created_at DESC, id) written as the expanded OR of its terms, " +
			"since the terms sort in mixed directions",
		"RemoteDownloadBulkList": "a keyset of (created_at DESC, id DESC) written as the expanded OR of its terms over " +
			"microseconds since the epoch",
		"RemoteDownloadSyncList": "a keyset of (created_at DESC, id DESC) written as the expanded OR of its terms over " +
			"microseconds since the epoch",
		"SearchFilesByModified": "one statement for both directions: the order's terms are CASE expressions of the direction",
		"PackageViewList":       "one statement for every sort and direction: the order's terms are CASE expressions of both",
		"MalwareDiscover": "a batch of DISTINCT ON (blob_sha256), whose order names the holder's repository after the digest " +
			"to pick the holder; the cursor's digest is unique among the batch's rows",
		"OCIUntaggedNames": "SELECT DISTINCT of the name ordered by its position (ORDER BY 1)",
		"MalwareNewByRepository": "after_repo is no cursor: it orders the repositories after the one served last first (a " +
			"rotation), and filters nothing",
		"VulnPackageNamesPage": "the cursor filters the subquery of the distinct names, which the SELECT around it orders " +
			"by the same name under the subquery's alias",
	}
}

// keysetArg is an argument of a cursor: sqlc.arg(after…), sqlc.narg(cursor…), @after….
var keysetArg = regexp.MustCompile(`sqlc\.n?arg\(((?:after|cursor)\w*)\)|@((?:after|cursor)\w*)\b`)

// sqlcName is the head of a named sqlc statement.
var sqlcName = regexp.MustCompile(`(?m)^--\s*name:\s*(\w+)`)

// CheckKeysetOrders applies the keyset rule of R-API-010 to every statement in the queries tree below root.
func CheckKeysetOrders(root string) ([]Violation, error) {
	files, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(keysetQueries), "*.sql"))
	if err != nil {
		return nil, err
	}
	sources := make(map[string]string, len(files))
	for _, f := range files {
		b, err := os.ReadFile(f) //nolint:gosec // G304: a file of the module's own queries tree
		if err != nil {
			return nil, err
		}
		sources[keysetQueries+"/"+filepath.Base(f)] = string(b)
	}
	return checkKeysetSources(sources, keysetExempt()), nil
}

// checkKeysetSources applies the rule to the sources, by path relative to the module root, with the exemptions.
func checkKeysetSources(sources map[string]string, exempt map[string]string) []Violation {
	paths := make([]string, 0, len(sources))
	for p := range sources {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	var out []Violation
	seen := map[string]bool{}
	for _, p := range paths {
		text := sources[p]
		heads := sqlcName.FindAllStringSubmatchIndex(text, -1)
		for i, h := range heads {
			name := text[h[2]:h[3]]
			end := len(text)
			if i+1 < len(heads) {
				end = heads[i+1][0]
			}
			if _, ok := exempt[name]; ok {
				seen[name] = true
				continue
			}
			body := text[h[1]:end]
			many := strings.HasPrefix(strings.TrimLeft(body, " \t"), ":many")
			for _, problem := range keysetProblems(body, many) {
				out = append(out, Violation{Rule: "R-API-010", From: p + " " + name, Detail: problem})
			}
		}
	}
	for name := range exempt {
		if !seen[name] {
			out = append(out, Violation{
				Rule: "R-API-010", From: keysetQueries + " " + name,
				Detail: "the exemption names a statement that does not exist; drop it",
			})
		}
	}
	return out
}

// sqlBody is a statement in two forms of the same length: code, with its comments and the contents of its string literals blanked,
// which the structure is read from, and text, with its comments blanked only, which the terms are read from. depth is the
// parenthesis depth in front of each byte of code.
type sqlBody struct {
	code, text string
	depth      []int
}

func parseSQLBody(s string) sqlBody {
	code := []byte(s)
	text := []byte(s)
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '-' && i+1 < len(s) && s[i+1] == '-':
			for ; i < len(s) && s[i] != '\n'; i++ {
				code[i], text[i] = ' ', ' '
			}
		case s[i] == '\'':
			for i++; i < len(s); i++ {
				if s[i] == '\'' {
					if i+1 < len(s) && s[i+1] == '\'' {
						code[i], code[i+1] = ' ', ' '
						i++
						continue
					}
					break
				}
				code[i] = ' '
			}
		}
	}
	depth := make([]int, len(code)+1)
	d := 0
	for i, c := range code {
		depth[i] = d
		switch c {
		case '(':
			d++
		case ')':
			d--
		}
	}
	depth[len(code)] = d
	return sqlBody{code: string(code), text: string(text), depth: depth}
}

// open answers the position of the parenthesis that opens the group around pos, or -1 at the top level.
func (b sqlBody) open(pos int) int {
	bal := 0
	for i := pos - 1; i >= 0; i-- {
		switch b.code[i] {
		case ')':
			bal++
		case '(':
			if bal == 0 {
				return i
			}
			bal--
		}
	}
	return -1
}

// closing answers the position of the parenthesis that closes the group opened at pos, or len(code).
func (b sqlBody) closing(pos int) int {
	bal := 0
	for i := pos; i < len(b.code); i++ {
		switch b.code[i] {
		case '(':
			bal++
		case ')':
			bal--
			if bal == 0 {
				return i
			}
		}
	}
	return len(b.code)
}

// skipBack answers the position of the last byte before pos that is not white space, or -1.
func (b sqlBody) skipBack(pos int) int {
	i := pos - 1
	for i >= 0 && (b.code[i] == ' ' || b.code[i] == '\n' || b.code[i] == '\t' || b.code[i] == '\r') {
		i--
	}
	return i
}

// callee answers where the name of the function starts whose arguments the parenthesis at pos opens, or pos where it opens a group: a
// name stands right before its parenthesis, so AND (…) is a group.
func (b sqlBody) callee(pos int) int {
	for pos > 0 && isWordByte(b.code[pos-1]) {
		pos--
	}
	return pos
}

// operatorBefore answers the comparison operator that ends at the last non-space byte before pos and where it starts: "<", ">",
// "<=" or ">=", never "<>", "->", "=>" or "<<=".
func (b sqlBody) operatorBefore(pos int) (op string, start int) {
	i := b.skipBack(pos)
	if i < 0 {
		return "", -1
	}
	switch {
	case b.code[i] == '<' || b.code[i] == '>':
		start = i
	case b.code[i] == '=' && i > 0 && (b.code[i-1] == '<' || b.code[i-1] == '>'):
		start = i - 1
	default:
		return "", -1
	}
	if start > 0 && strings.ContainsRune("<>-=!", rune(b.code[start-1])) {
		return "", -1
	}
	return b.code[start : i+1], start
}

// keysetComparison is a cursor's comparison: the terms on its left and its operator, at pos.
type keysetComparison struct {
	terms []string
	op    string
	pos   int
}

var boolBoundary = regexp.MustCompile(`(?i)^(and|or|not|where|on|when|then|else|having)$`)

// leftOperand answers the expression that ends at end (inclusive) in front of a scalar comparison: back to a boolean keyword, a
// comma or the parenthesis of the group at its level.
func (b sqlBody) leftOperand(end int) string {
	i := end
	for i >= 0 {
		c := b.code[i]
		switch {
		case c == ')':
			o := b.open(i)
			if o < 0 {
				return strings.TrimSpace(b.text[0 : end+1])
			}
			i = o - 1
			continue
		case c == '(' || c == ',':
			return strings.TrimSpace(b.text[i+1 : end+1])
		case isWordByte(c):
			j := i
			for j >= 0 && isWordByte(b.code[j]) {
				j--
			}
			if boolBoundary.MatchString(b.code[j+1 : i+1]) {
				return strings.TrimSpace(b.text[i+1 : end+1])
			}
			i = j
			continue
		}
		i--
	}
	return strings.TrimSpace(b.text[:end+1])
}

func isWordByte(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

// comparisons answers the cursor's comparisons of the statement and whether it holds a cursor's argument at all. An argument is
// the right side of a comparison or a part of it: x > sqlc.arg(after), f(x) > f(sqlc.arg(after)),
// (a, b) > (sqlc.arg(after_a), sqlc.arg(after_b)),
// (a, b) < (SELECT a, b FROM t WHERE id = sqlc.arg(after)). An argument in no comparison (a cursor stored, or the row of a cursor
// looked up) stands in no cursor's comparison.
func (b sqlBody) comparisons() (out []keysetComparison, args bool) {
	done := map[int]bool{}
	for _, m := range keysetArg.FindAllStringSubmatchIndex(b.code, -1) {
		args = true
		if op, start := b.operatorBefore(m[0]); op != "" {
			out = append(out, keysetComparison{terms: []string{b.leftOperand(b.skipBack(start))}, op: op, pos: start})
			continue
		}
		for g := b.open(m[0]); g >= 0; g = b.open(g) {
			op, start := b.operatorBefore(b.callee(g))
			if op == "" {
				continue
			}
			if !done[g] {
				done[g] = true
				if l := b.skipBack(start); l >= 0 && b.code[l] == ')' && b.callee(b.open(l)) == b.open(l) {
					out = append(out, keysetComparison{terms: splitTerms(b, b.open(l)+1, l), op: op, pos: start})
				} else {
					out = append(out, keysetComparison{terms: []string{b.leftOperand(l)}, op: op, pos: start})
				}
			}
			break
		}
	}
	return out, args
}

// splitTerms answers the comma-separated terms of code[from:to] at the depth of from.
func splitTerms(b sqlBody, from, to int) []string {
	var out []string
	d := b.depth[from]
	start := from
	for i := from; i < to; i++ {
		if b.code[i] == ',' && b.depth[i] == d {
			out = append(out, b.text[start:i])
			start = i + 1
		}
	}
	return append(out, b.text[start:to])
}

var (
	orderBy    = regexp.MustCompile(`(?i)\border\s+by\b`)
	orderEnd   = regexp.MustCompile(`(?i)\b(limit|offset|fetch|for\s+update|for\s+share|for\s+no\s+key|union|intersect|except)\b|;`)
	selectHead = regexp.MustCompile(`(?i)^\s*(select|with)\b`)
	direction  = regexp.MustCompile(`(?i)\s+(asc|desc)(\s+nulls\s+(first|last))?$|\s+nulls\s+(first|last)$`)
	spaces     = regexp.MustCompile(`\s+`)
)

// scope answers the bounds of the SELECT a comparison at pos belongs to: the innermost group around it that holds a SELECT, or the
// statement.
func (b sqlBody) scope(pos int) (from, to int) {
	for o := b.open(pos); o >= 0; o = b.open(o) {
		if selectHead.MatchString(b.code[o+1:]) {
			return o + 1, b.closing(o)
		}
	}
	return 0, len(b.code)
}

// order answers the terms of the first ORDER BY after pos at the level of the scope [from, to) and their directions, or nil.
func (b sqlBody) order(from, to, pos int) (terms []string, dirs []string) {
	level := b.depth[from]
	for _, m := range orderBy.FindAllStringIndex(b.code[from:to], -1) {
		at := from + m[0]
		if at < pos || b.depth[at] != level {
			continue
		}
		start := from + m[1]
		end := to
		for _, e := range orderEnd.FindAllStringIndex(b.code[start:to], -1) {
			if b.depth[start+e[0]] == level {
				end = start + e[0]
				break
			}
		}
		for _, t := range splitTerms(b, start, end) {
			t = strings.TrimSpace(t)
			dir := "asc"
			if m := direction.FindStringSubmatch(t); m != nil {
				if strings.EqualFold(m[1], "desc") {
					dir = "desc"
				}
				t = strings.TrimSpace(t[:len(t)-len(m[0])])
			}
			terms = append(terms, t)
			dirs = append(dirs, dir)
		}
		return terms, dirs
	}
	return nil, nil
}

// normTerm answers a term for comparison: one space for any white space, none inside parentheses, lower case, without the
// parentheses around the whole.
func normTerm(t string) string {
	t = strings.ToLower(strings.TrimSpace(spaces.ReplaceAllString(t, " ")))
	t = strings.ReplaceAll(strings.ReplaceAll(t, "( ", "("), " )", ")")
	for strings.HasPrefix(t, "(") && strings.HasSuffix(t, ")") {
		inner := parseSQLBody(t)
		if inner.closing(0) != len(t)-1 {
			break
		}
		t = strings.TrimSpace(t[1 : len(t)-1])
	}
	return t
}

var limitWord = regexp.MustCompile(`(?i)\blimit\b`)

// limited reports whether the scope [from, to) holds a LIMIT at its level after pos.
func (b sqlBody) limited(from, to, pos int) bool {
	for _, m := range limitWord.FindAllStringIndex(b.code[from:to], -1) {
		if at := from + m[0]; at > pos && b.depth[at] == b.depth[from] {
			return true
		}
	}
	return false
}

// keysetProblems answers what breaks the rule in one statement; many is a statement that answers rows (sqlc's :many). A comparison
// in a SELECT with neither ORDER BY nor LIMIT filters a subquery (b.sha256 IN (SELECT c.sha256 … WHERE c.sha256 > after)) and is
// no page of its own; a statement of rows whose every comparison is such a filter, or that holds a cursor in no comparison, is
// one whose page the check cannot find, and is named so that an exemption says why it is total.
func keysetProblems(stmt string, many bool) []string {
	b := parseSQLBody(stmt)
	cmps, args := b.comparisons()
	var out []string
	pages := 0
	for _, c := range cmps {
		want := "asc"
		if c.op[0] == '<' {
			want = "desc"
		}
		from, to := b.scope(c.pos)
		terms, dirs := b.order(from, to, c.pos)
		cmp := make([]string, len(c.terms))
		for i, t := range c.terms {
			cmp[i] = normTerm(t)
		}
		if terms == nil && !b.limited(from, to, c.pos) {
			continue
		}
		pages++
		if strings.HasSuffix(c.op, "=") {
			out = append(out, fmt.Sprintf("the cursor's comparison %s is inclusive: the next page reads the last row again", c.op))
		}
		if terms == nil {
			out = append(out, fmt.Sprintf("the cursor compares (%s) but its SELECT has no ORDER BY", strings.Join(cmp, ", ")))
			continue
		}
		ord := make([]string, len(terms))
		for i, t := range terms {
			ord[i] = normTerm(t)
		}
		if strings.Join(cmp, "\x00") != strings.Join(ord, "\x00") {
			out = append(out, fmt.Sprintf("the cursor compares (%s) but the rows are ordered by (%s): the order and the cursor "+
				"name the same terms in the same order, the last one unique", strings.Join(cmp, ", "), strings.Join(ord, ", ")))
			continue
		}
		for i, d := range dirs {
			if d != want {
				out = append(out, fmt.Sprintf("the cursor's %s reads the order %s, but %s is ordered %s", c.op,
					strings.ToUpper(want), ord[i], strings.ToUpper(d)))
				break
			}
		}
	}
	if many && args && pages == 0 {
		out = append(out, "the statement holds a cursor but no page the check reads (a comparison of the cursor in a SELECT with "+
			"ORDER BY or LIMIT); write it as (terms) > (cursor) in the SELECT that orders, or exempt it with the reason it is total")
	}
	return out
}
