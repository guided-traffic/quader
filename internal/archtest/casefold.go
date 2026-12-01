package archtest

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// The rule of ha-and-helm.md R-HA-013 and Q-HA-511: case is folded by Quader (internal/textfold), never by the database. The database
// orders and classifies text like C (Q-HA-510), so lower(), upper(), ILIKE, ~* and its letter classes treat a letter outside ASCII as a
// stranger, and a search that leaves the fold to it misses `Ölmann` for `ölmann`. CheckCaseFold reads every sqlc query, every migration
// after the last one written before the rule (the earlier ones are history; migration 00172 removed what they built, and the test of
// the migrated schema in test/integration/postgres holds that) and every string literal of Go that looks like SQL.

// caseFoldWhy is the sentence every violation of the rule carries.
const caseFoldWhy = "case is folded by Quader, not by the database (R-HA-013, Q-HA-511): store the text folded by internal/textfold " +
	"and compare it with the folded question, or match a column that is not stored folded with textfold.Pattern and ~"

// caseFoldBaseline is the last migration written before the rule: the steps up to it are history and are not read.
const caseFoldBaseline = 169

// caseFoldAllowed are the files that keep a database fold for now, each with the number of its occurrences and the reason. A new
// occurrence in such a file fails as in any other, and so does an allowance that has more room than the file uses.
func caseFoldAllowed() map[string]struct {
	n   int
	why string
} {
	return map[string]struct {
		n   int
		why string
	}{
		// The filters of the vulnerability lists fold the NuGet names and the prefix with lower(), whose ASCII rule is NuGet's own
		// (R-NUGET-003), and their text filter (q) folds ASCII letters only: the statements belong to internal/vuln/store, which another
		// change was rewriting when the rule came (Q-HA-511, "Not yet"; the limitation of docs/manual/operate/limitations.md).
		"internal/meta/postgres/queries/vuln_api.sql": {n: 26, why: "the vulnerability lists' filters, Q-HA-511 not yet"},
	}
}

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
	// tsvectorCall is to_tsvector with the 'simple' configuration and what follows its comma.
	tsvectorCall = regexp.MustCompile(`(?is)\bto_tsvector\s*\(\s*('simple'(?:::regconfig)?\s*,)?\s*`)
	// foldedArg is the text a vector may be built of: an argument (Go folds it), a column or a field of folded words.
	foldedArg       = regexp.MustCompile(`(?is)^(?:COALESCE\(\s*)?(?:sqlc\.arg\(\w+\)|\(sqlc\.arg\(\w+\)::text\[\]\)\[i\]|(?:\w+\.)?(?:\w+_words|search_text)\b|(?:\w+\.)?search_fields\s*->>)`)
	migrationNumber = regexp.MustCompile(`/migrations/(\d{5})_[a-z0-9_]+\.sql$`)
)

// CheckCaseFold applies the rule to the tree at root. Each violation names the file, the line where there is one, and the text.
func CheckCaseFold(root string) ([]Violation, error) {
	counts := map[string]int{}
	var found []Violation
	add := func(rel string, line int, text string) {
		for _, v := range caseFoldScan(rel, line, text) {
			counts[rel]++
			found = append(found, v)
		}
	}
	for _, tree := range sqlTrees() {
		base := filepath.Join(root, tree)
		if _, err := os.Stat(base); os.IsNotExist(err) {
			continue
		}
		err := filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(root, path)
			rel = filepath.ToSlash(rel)
			if d.IsDir() {
				if d.Name() == "testdata" || strings.HasPrefix(d.Name(), ".") || sqlSkipped(rel) || rel == "internal/meta/postgres/q" {
					return fs.SkipDir
				}
				return nil
			}
			switch {
			case strings.HasSuffix(rel, ".sql"):
				if m := migrationNumber.FindStringSubmatch(rel); m != nil {
					if n, _ := strconv.Atoi(m[1]); n <= caseFoldBaseline {
						return nil
					}
				}
				b, err := os.ReadFile(path) //nolint:gosec // G304: walking the module's own source tree
				if err != nil {
					return err
				}
				add(rel, 0, commentRE.ReplaceAllString(string(b), " "))
			case strings.HasSuffix(rel, ".go") && !strings.HasSuffix(rel, "_test.go"):
				return caseFoldGo(root, rel, add)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	var out []Violation
	allowed := caseFoldAllowed()
	for _, v := range found {
		file, _, _ := strings.Cut(v.From, ":")
		if a, ok := allowed[file]; ok && counts[file] <= a.n {
			continue
		}
		out = append(out, v)
	}
	for file, a := range allowed {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(file))); err != nil {
			continue // a tree without the file (a fixture)
		}
		if counts[file] < a.n {
			out = append(out, Violation{Rule: "R-HA-013", From: file, Detail: fmt.Sprintf(
				"the allowance of %d database folds (%s) has room for more than the %d the file holds: lower it", a.n, a.why, counts[file])})
		}
	}
	sortViolations(out)
	return out, nil
}

// caseFoldGo reads the string literals of one Go file that look like SQL.
func caseFoldGo(root, rel string, add func(rel string, line int, text string)) error {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filepath.Join(root, filepath.FromSlash(rel)), nil, parser.SkipObjectResolution)
	if err != nil {
		return fmt.Errorf("parsing %s: %w", rel, err)
	}
	if isGenerated(f) {
		return nil
	}
	ast.Inspect(f, func(n ast.Node) bool {
		if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
			if s, err := strconv.Unquote(lit.Value); err == nil && sqlLike.MatchString(s) {
				add(rel, fset.Position(lit.Pos()).Line, commentRE.ReplaceAllString(s, " "))
			}
		}
		return true
	})
	return nil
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
	sort.SliceStable(out, func(i, j int) bool { return out[i].To < out[j].To })
	return out
}
