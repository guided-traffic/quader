package archtest

import (
	"fmt"
	"go/ast"
	"go/token"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// The rule of ha-and-helm.md R-HA-013 and Q-HA-511: case is folded by Quader (internal/textfold), never by the database. The database
// orders and classifies text like C (Q-HA-510), so lower(), upper(), ILIKE, ~* and its letter classes treat a letter outside ASCII as a
// stranger, and a search that leaves the fold to it misses `Ölmann` for `ölmann`. CheckCaseFold reads every sqlc query, every migration
// after the last one written before the rule (the earlier ones are history; migration 00172 removed what they built, and the test of
// the migrated schema in test/integration/postgres holds that) and every string literal of Go that looks like SQL. The same read names a
// question of a vector that prefix_tsquery does not read (ADR-619, Q-NPM-124): a cast to tsquery, or to_tsquery outside the migration
// that defines prefix_tsquery.

// caseFoldWhy is the sentence every violation of the rule carries.
const caseFoldWhy = "case is folded by Quader, not by the database (R-HA-013, Q-HA-511): store the text folded by internal/textfold " +
	"and compare it with the folded question, or match a column that is not stored folded with textfold.Pattern and ~"

// caseFoldBaseline is the last migration written before the rule: the steps up to it are history and are not read.
const caseFoldBaseline = 169

var (
	caseFoldRules = []struct {
		re   *regexp.Regexp
		what string
	}{
		{regexp.MustCompile(`(?i)\b(?:lower|upper|initcap|casefold)\s*\(`), "a fold function"},
		{regexp.MustCompile(`(?i)\bilike\b`), "ILIKE"},
		{regexp.MustCompile(`~\*`), "a case-insensitive regular expression"},
		{regexp.MustCompile(`(?i)\bcitext\b`), "citext"},
		{regexp.MustCompile(`\[\[:(?:alpha|alnum|upper|lower|word):\]\]`), "a letter class of the character type"},
		{regexp.MustCompile(`(?i)\bjsonb_to_tsvector\s*\(`), "a vector the database builds of stored JSON"},
	}
	// tsqueryCast is a text cast to tsquery, tsqueryCall to_tsquery and what follows its parenthesis: a question is read by
	// prefix_tsquery, which cuts a word such as 00e3f8 as the vector's parser did and marks its last part alone as a prefix (ADR-619,
	// Q-NPM-124). tsqueryDefinition is the definition of prefix_tsquery, the one place to_tsquery is called.
	tsqueryCast       = regexp.MustCompile(`(?i)::\s*tsquery\b|\bAS\s+tsquery\b`)
	tsqueryCall       = regexp.MustCompile(`(?i)\bto_tsquery\s*\(\s*`)
	tsqueryDefinition = regexp.MustCompile(`(?i)\bFUNCTION\s+prefix_tsquery\s*\(`)
	// tsvectorCall is to_tsvector with the 'simple' configuration and what follows its comma.
	tsvectorCall = regexp.MustCompile(`(?is)\bto_tsvector\s*\(\s*('simple'(?:::regconfig)?\s*,)?\s*`)
	// foldedArg is the text a vector may be built of: an argument (Go folds it), a column or a field of folded words.
	foldedArg       = regexp.MustCompile(`(?is)^(?:COALESCE\(\s*)?(?:sqlc\.arg\(\w+\)|\(sqlc\.arg\(\w+\)::text\[\]\)\[i\]|(?:\w+\.)?(?:\w+_words|search_text)\b|(?:\w+\.)?search_fields\s*->>)`)
	migrationNumber = regexp.MustCompile(`/migrations/(\d{5})_[a-z0-9_]+\.sql$`)
)

// CheckCaseFold applies the rule to the tree at root. Each violation names the file, the line where there is one, and the text.
// The files are those of the SQL rules (sqlTreeFiles) that caseFoldReads.
func CheckCaseFold(root string) ([]Violation, error) {
	_, vs, err := checkSQLTrees(root, false, true)
	return vs, err
}

// caseFoldReads reports whether the rule reads the file at rel: not the generated statements of internal/meta/postgres/q, and
// no migration up to caseFoldBaseline.
func caseFoldReads(rel string) bool {
	if under(rel, "internal/meta/postgres/q") {
		return false
	}
	if m := migrationNumber.FindStringSubmatch(rel); m != nil {
		if n, _ := strconv.Atoi(m[1]); n <= caseFoldBaseline {
			return false
		}
	}
	return true
}

// caseFoldGo reads the string literals of one Go file that look like SQL.
func caseFoldGo(fset *token.FileSet, f *ast.File, rel string) []Violation {
	if isGenerated(f) {
		return nil
	}
	var out []Violation
	ast.Inspect(f, func(n ast.Node) bool {
		if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
			if s, err := strconv.Unquote(lit.Value); err == nil && looksLikeSQL(s) {
				out = append(out, caseFoldScan(rel, fset.Position(lit.Pos()).Line, stripSQLComments(s))...)
			}
		}
		return true
	})
	return out
}

// caseFoldScan returns the violations of one piece of SQL.
func caseFoldScan(rel string, line int, text string) []Violation {
	from := rel
	if line > 0 {
		from = fmt.Sprintf("%s:%d", rel, line)
	}
	var out []Violation
	for _, r := range caseFoldRules {
		for _, m := range r.re.FindAllString(text, -1) {
			out = append(out, Violation{Rule: "R-HA-013", From: from, To: strings.Join(strings.Fields(m), " "), Detail: r.what + ": " + caseFoldWhy})
		}
	}
	for _, loc := range tsvectorCall.FindAllStringSubmatchIndex(text, -1) {
		if strings.HasSuffix(strings.ToLower(text[:loc[0]]), "jsonb_") {
			continue // named by the rule of jsonb_to_tsvector
		}
		rest := text[loc[1]:]
		if loc[2] < 0 || !foldedArg.MatchString(rest) {
			end := min(len(rest), 60)
			out = append(out, Violation{
				Rule: "R-HA-013", From: from, To: strings.Join(strings.Fields(text[loc[0]:loc[1]]+rest[:end]), " "),
				Detail: "a vector of text the database folds: build it with the 'simple' configuration of words folded by textfold " +
					"(an argument, a column *_words or search_text, or search_fields): " + caseFoldWhy,
			})
		}
	}
	out = append(out, tsqueryScan(from, text)...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].To < out[j].To })
	return out
}

// tsqueryWhy is the sentence every violation of the question's rule carries.
const tsqueryWhy = "a question is read by the parser of its vector (ADR-619): prefix_tsquery(…) of a text of folded words " +
	"(textfold.PrefixQuery), so a word the parser cuts (1e5x into 1e5 and x) is cut alike in the vector and the question, and only " +
	"its last part is a prefix (Q-NPM-124)"

// tsqueryScan returns the questions of one piece of SQL that prefix_tsquery does not read: a cast to tsquery, and to_tsquery outside
// the definition of prefix_tsquery.
func tsqueryScan(from, text string) []Violation {
	var out []Violation
	for _, m := range tsqueryCast.FindAllString(text, -1) {
		out = append(out, Violation{Rule: "R-HA-013", From: from, To: strings.Join(strings.Fields(m), " "), Detail: "a cast to tsquery: " + tsqueryWhy})
	}
	if tsqueryDefinition.MatchString(text) {
		return out
	}
	for _, loc := range tsqueryCall.FindAllStringIndex(text, -1) {
		rest := text[loc[1]:]
		end := min(len(rest), 40)
		out = append(out, Violation{
			Rule: "R-HA-013", From: from, To: strings.Join(strings.Fields(text[loc[0]:loc[1]]+rest[:end]), " "),
			Detail: "to_tsquery outside prefix_tsquery: " + tsqueryWhy,
		})
	}
	return out
}
