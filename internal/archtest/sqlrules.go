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
	"unicode/utf8"
)

// The SQL source rules of R-ARCH-018 and R-ARCH-019. They read every non-test Go
// file (string literals and selected identifiers) and every .sql file below
// internal/ and cmd/, so a statement in a sqlc query, in a migration or in a Go
// constant is looked at the same way.

// sqlTrees are the trees the SQL rules scan.
func sqlTrees() []string { return []string{"internal", "cmd"} }

// sqlSkipped are trees whose sources are the rules' own subject matter.
func sqlSkipped(rel string) bool {
	return underAny(rel, []string{"internal/archtest", "internal/tools"})
}

// sessionClass reports whether a source runs on a session-class connection, where
// session-level statements are legal: migrations run on the migrate class (R-ARCH-026).
func sessionClass(rel string) bool {
	return strings.Contains(rel, "/migrations/") || rel == "internal/meta/postgres/migrate.go" || restoreFile(rel)
}

// restoreFile are the files of `quader backup restore` that run on its session connection under the migration lock: the load
// copies into temporary tables and names tables by catalog and registry values (R-BAK-021 step 4).
func restoreFile(rel string) bool {
	return rel == "internal/meta/postgres/backup_load.go" || rel == "internal/meta/postgres/backup_restore_state.go" ||
		rel == "internal/meta/postgres/migrate_restore.go"
}

// isolationExempt are the trees R-ARCH-019 lets run at REPEATABLE READ READ ONLY:
// the backup's snapshot (R-BAK-005, whose pgx half is internal/meta/postgres/backup_snapshot.go) and the grant-index build
// (R-AUTHZ-028), and the snapshot of an index build (R-REPO-081, R-DEB-010, Q-DEB-57).
func isolationExempt(rel string) bool {
	return underAny(rel, []string{"internal/backup", "internal/authz", "internal/meta/postgres/backup_snapshot.go", "internal/formatdata/indexjob/units.go"})
}

// sqlBuilders are the only places that assemble SQL text at run time: the
// confined list/search builder, and the named catalog exception that reads
// referencing columns from the catalog (R-STOR-024 rule 3). A file is listed by
// exact path; the builder by its tree.
func sqlBuilders() (trees, files []string) {
	return []string{"internal/meta/postgres/listq"}, []string{"internal/meta/postgres/blobrefs.go", "internal/meta/postgres/backup_load.go", "internal/meta/postgres/backup_restore_state.go", "internal/meta/postgres/backup_snapshot.go", "internal/meta/postgres/backup_grants.go"}
}

// sqlStatementStart matches the start of a statement in a literal: the start of
// the text or after a semicolon.
const sqlStatementStart = `(?:\A|;)\s*`

// statementKeyword is the statement start for the keywords that are also
// ordinary English words (SET, RESET): upper case anywhere a statement can start,
// any case only at the very start of a literal. A log message that reads
// "...; set the key to..." is no statement.
func statementKeyword(word string) string {
	return `(?:\A\s*(?i:` + word + `)|;\s*` + word + `)`
}

type sqlRule struct {
	rule string
	re   *regexp.Regexp
	// words holds what every match of re contains, one of them at least, in any case, written in lower case: an ASCII text
	// without any of them is not searched (asciiLower). A rule without words searches every text.
	words  []string
	why    string
	exempt func(rel string) bool
	// allow, when set, receives the submatches of a match and returns true for a
	// match that is fine after all (RE2 has no look-ahead).
	allow func(sub []string) bool
}

func sqlRules() []sqlRule {
	never := func(string) bool { return false }
	return []sqlRule{
		{
			rule:   "R-ARCH-018",
			re:     regexp.MustCompile(`(?is)` + sqlStatementStart + `(?:LISTEN|UNLISTEN|NOTIFY)\s+(?:"[^"]+"|[a-z_][a-z0-9_]*)\s*(?:,\s*'[^']*')?\s*;?\s*\z`),
			words:  []string{"listen", "notify"},
			why:    "quader issues no LISTEN or NOTIFY (Q-ARCH-15)",
			exempt: never,
		},
		{
			rule:   "R-ARCH-018",
			re:     regexp.MustCompile(`(?i)\bpg_notify\s*\(`),
			words:  []string{"pg_notify"},
			why:    "quader issues no pg_notify (Q-ARCH-15)",
			exempt: never,
		},
		{
			rule:  "R-ARCH-018",
			re:    regexp.MustCompile(`(?is)\b(?:insert\s+into|update|delete\s+from|truncate(?:\s+table)?|merge\s+into)\s+(?:only\s+)?(?:"?public"?\.)?"?(?:cluster_epoch|cluster_change)\b`),
			words: []string{"cluster_epoch", "cluster_change"},
			why:   "only internal/cluster writes cluster_epoch and cluster_change; its sqlc statements are the one other place, and migrations create the rows",
			exempt: func(rel string) bool {
				return under(rel, "internal/cluster") || strings.Contains(rel, "/migrations/") || clusterSQLFile(rel)
			},
		},
		{
			rule:  "R-ARCH-019",
			re:    regexp.MustCompile(`(?s)` + statementKeyword("SET") + `\s+((?i:SESSION\s+|LOCAL\s+))?([a-zA-Z_][a-zA-Z0-9_.]*)\s*(?:=|(?i:\bTO\b))\s*(?:'[^']*'|"[^"]*"|\$\d+|[A-Za-z0-9_.+\-]+)\s*(?:[;,]|\z)`),
			words: []string{"set"},
			// SET LOCAL is the transaction-scoped form and is fine.
			allow:  func(sub []string) bool { return strings.HasPrefix(strings.ToUpper(sub[1]), "LOCAL") },
			why:    "session-level SET never works behind a transaction-mode pooler; use SET LOCAL",
			exempt: sessionClass,
		},
		{
			rule:   "R-ARCH-019",
			re:     regexp.MustCompile(`(?s)` + statementKeyword("RESET") + `\s+(?:ALL|[a-zA-Z_][a-zA-Z0-9_.]*)\s*;?\s*\z`),
			words:  []string{"reset"},
			why:    "session-level RESET never works behind a transaction-mode pooler",
			exempt: sessionClass,
		},
		{
			rule:   "R-ARCH-019",
			re:     regexp.MustCompile(`(?i)\bset_config\s*\([^)]*,\s*false\s*\)`),
			words:  []string{"set_config"},
			why:    "set_config(..., false) is a session-level SET; use SET LOCAL or set_config(..., true)",
			exempt: sessionClass,
		},
		{
			rule:   "R-ARCH-019",
			re:     regexp.MustCompile(`(?i)\bCREATE\s+(?:GLOBAL\s+|LOCAL\s+)?(?:TEMP|TEMPORARY)\b`),
			words:  []string{"temp"},
			why:    "temporary tables are session state and never work behind a transaction-mode pooler",
			exempt: sessionClass,
		},
		{
			rule:   "R-ARCH-019",
			re:     regexp.MustCompile(`(?i)\bISOLATION\s+LEVEL\s+(?:REPEATABLE\s+READ|SERIALIZABLE|READ\s+UNCOMMITTED)\b`),
			words:  []string{"isolation"},
			why:    "transactions run at READ COMMITTED; REPEATABLE READ READ ONLY is allowed only for the backup snapshot and the grant-index build",
			exempt: isolationExempt,
		},
		{
			rule:   "R-ARCH-019",
			re:     regexp.MustCompile(`(?i)\bWITH\s+HOLD\b`),
			words:  []string{"hold"},
			why:    "WITH HOLD cursors are session state and never work behind a transaction-mode pooler",
			exempt: sessionClass,
		},
		{
			// The operand of LIKE is a text, a parameter, a column or a call, perhaps cast or in parentheses, and a || follows it or
			// stands in the call.
			rule: "R-HA-013",
			re: regexp.MustCompile(`(?is)\bI?LIKE\s+(?:(?:ANY|ALL)\b\s*)?[(\s]*(?:(?:'(?:[^']|'')*'|[\w.$@"]+(?:\([^()]*\))?)(?:::\w+(?:\[\])?)*|` +
				`[\w.]+\([^()]*(?:\([^()]*\)[^()]*)*)\s*\|\|`),
			words: []string{"like"},
			why: "a statement builds no LIKE pattern itself, or a text that holds % or _ asks for more than it says (Q-HA-1100): " +
				"use starts_with, or pass a pattern escaped by internal/textfold",
			exempt: never,
		},
	}
}

// The rule of Q-STOR-750 (storage.md R-STOR-022): a trashed item stays a row of items, invisible to every protocol, listing and
// document, so every statement that reads or writes that table says whether it means the trash: it names trashed_at, or one of its
// comments says why it reads trashed rows on purpose ("-- trash: <why>"). Inserts alone are not reads. The sqlc statements are looked
// at in their query files, where their comments are; a Go literal that is SQL carries its comment in its text.
var (
	itemsTable  = regexp.MustCompile(`(?i)\b(?:from|join|update)\s+(?:only\s+)?items\b`)
	trashMarker = regexp.MustCompile(`(?m)--[^\n]*\btrash:\s*\S`)
)

// trashRead reports whether the Go literals of a file are held to the rule: the generated statements of sqlc are held in their query
// files, and the migrations are history.
func trashRead(rel string) bool {
	return !under(rel, "internal/meta/postgres/q") && !strings.Contains(rel, "/migrations/")
}

// trashQueries applies the rule to every statement of one sqlc query file, named by its name tag.
func trashQueries(rel, file string) []Violation {
	var out []Violation
	idx := nameTag.FindAllStringSubmatchIndex(file, -1)
	for i, m := range idx {
		end := len(file)
		if i+1 < len(idx) {
			end = idx[i+1][0]
		}
		out = append(out, trashStatement(rel, file[m[2]:m[3]], file[m[1]:end])...)
	}
	return out
}

// trashStatement applies the rule to one statement with its comments; name is the sqlc name, "" for a Go literal.
func trashStatement(from, name, text string) []Violation {
	if !strings.Contains(strings.ToLower(text), "items") {
		return nil
	}
	stripped := stripSQLComments(text)
	if !itemsTable.MatchString(stripped) || strings.Contains(stripped, "trashed_at") || trashMarker.MatchString(text) {
		return nil
	}
	to := name
	if to == "" {
		to = itemsTable.FindString(stripped)
	}
	return []Violation{{
		Rule: "R-STOR-022", From: from, To: to,
		Detail: "a statement over items names trashed_at, or a comment \"-- trash: <why>\" says it reads trashed rows on purpose (Q-STOR-750)",
	}}
}

// clusterSQLFile are the sqlc files of the change log: sqlc generates the typed
// access that internal/cluster calls, and the generator needs the statements in
// the meta/postgres tree.
func clusterSQLFile(rel string) bool {
	return rel == "internal/meta/postgres/queries/cluster.sql" || rel == "internal/meta/postgres/q/cluster.sql.go"
}

var (
	sqlLike = regexp.MustCompile(`(?is)\bselect\b.+\bfrom\b|\binsert\s+into\b|\bupdate\s+\S+\s+set\b|\bdelete\s+from\b|\bwith\s+\w+\s+as\s*\(|\bfor\s+update\b`)
	nameTag = regexp.MustCompile(`(?m)^--\s*name:\s*(\w+)\s+:\w+\s*$`)
)

// sqlLikeWords holds what every match of sqlLike contains, one of them at least, in any case.
func sqlLikeWords() []string { return []string{"select", "insert", "update", "delete", "with"} }

// looksLikeSQL is sqlLike.MatchString, without the search where the text holds none of sqlLikeWords.
func looksLikeSQL(s string) bool {
	if lower, ascii := asciiLower(s); ascii && !containsAny(lower, sqlLikeWords()) {
		return false
	}
	return sqlLike.MatchString(s)
}

// asciiLower returns text in lower case and whether it is ASCII. Only an ASCII text may be ruled out by the words a match must
// contain: under (?i) the long s (U+017F) matches s and the Kelvin sign matches k, which a comparison in lower case misses.
func asciiLower(text string) (string, bool) {
	for i := 0; i < len(text); i++ {
		if text[i] >= utf8.RuneSelf {
			return "", false
		}
	}
	return strings.ToLower(text), true
}

// containsAny reports whether lower contains one of words, which are in lower case. No words is no condition.
func containsAny(lower string, words []string) bool {
	if len(words) == 0 {
		return true
	}
	for _, w := range words {
		if strings.Contains(lower, w) {
			return true
		}
	}
	return false
}

// commentRE strips SQL comments so a comment that names a forbidden statement is not a statement.
var commentRE = regexp.MustCompile(`(?s)/\*.*?\*/|--[^\n]*`)

// CheckSQLSources implements the SQL source rules of R-ARCH-018, R-ARCH-019 and Q-HA-1100
// on the tree at root: no LISTEN, NOTIFY or pg_notify; no write to cluster_epoch
// or cluster_change outside internal/cluster; no cast of a format's setting that can fail (settingscast.go); no LIKE pattern put together in the
// statement; no session-level SET, temporary
// table, non-default isolation level or WITH HOLD cursor; and no SQL assembled
// with fmt.Sprintf, fmt.Fprintf or string concatenation outside the confined
// builders. Each violation names the file, the line where there is one, and the
// offending text.
func CheckSQLSources(root string) ([]Violation, error) {
	vs, _, err := checkSQLTrees(root, true, false)
	return vs, err
}

// CheckSQLSourcesAndCaseFold returns what CheckSQLSources and CheckCaseFold return, from one read of the tree at root: each file
// is read and parsed once for both rules, and on the module's tree reading and parsing is most of what the two cost.
func CheckSQLSourcesAndCaseFold(root string) (sql, fold []Violation, err error) {
	return checkSQLTrees(root, true, true)
}

// sqlTreeFiles lists what the SQL rules and the case-fold rule read below sqlTrees: every .sql file and every Go file that is not
// a test, without testdata, directories whose name starts with a dot and sqlSkipped. The paths are relative to root, with slashes.
func sqlTreeFiles(root string) (sqlFiles, goFiles []string, err error) {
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
				if d.Name() == "testdata" || strings.HasPrefix(d.Name(), ".") || sqlSkipped(rel) {
					return fs.SkipDir
				}
				return nil
			}
			switch {
			case strings.HasSuffix(rel, ".sql"):
				sqlFiles = append(sqlFiles, rel)
			case strings.HasSuffix(rel, ".go") && !strings.HasSuffix(rel, "_test.go"):
				goFiles = append(goFiles, rel)
			}
			return nil
		})
		if err != nil {
			return nil, nil, err
		}
	}
	sort.Strings(goFiles)
	return sqlFiles, goFiles, nil
}

// checkSQLTrees applies the SQL rules (withSQL) and the case-fold rule (withFold) to the tree at root. The .sql files come first:
// the statements of the query files that write the change log are what a Go file outside internal/cluster must not call.
func checkSQLTrees(root string, withSQL, withFold bool) (sqlOut, foldOut []Violation, err error) {
	sqlFiles, goFiles, err := sqlTreeFiles(root)
	if err != nil {
		return nil, nil, err
	}
	rules := sqlRules()
	var clusterWriters []string
	for _, rel := range sqlFiles {
		fold := withFold && caseFoldReads(rel)
		if !withSQL && !fold {
			continue
		}
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel))) //nolint:gosec // G304: walking the module's own source tree
		if err != nil {
			return nil, nil, err
		}
		text := string(b)
		stripped := stripSQLComments(text)
		if withSQL {
			sqlOut = append(sqlOut, scanSQL(rules, rel, 0, stripped)...)
			sqlOut = append(sqlOut, settingsCastScan(rel, stripped)...)
			if strings.Contains(rel, "/queries/") {
				clusterWriters = append(clusterWriters, writerNames(text)...)
				sqlOut = append(sqlOut, trashQueries(rel, text)...)
			}
		}
		if fold {
			foldOut = append(foldOut, caseFoldScan(rel, 0, stripped)...)
		}
	}
	sort.Strings(clusterWriters)
	for _, rel := range goFiles {
		fold := withFold && caseFoldReads(rel)
		if !withSQL && !fold {
			continue
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, filepath.Join(root, filepath.FromSlash(rel)), nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, nil, fmt.Errorf("parsing %s: %w", rel, err)
		}
		if withSQL {
			sqlOut = append(sqlOut, scanGo(fset, f, rel, rules)...)
			if !under(rel, "internal/cluster") && !under(rel, "internal/meta/postgres/q") {
				sqlOut = append(sqlOut, callsOfWriters(fset, f, rel, clusterWriters)...)
			}
		}
		if fold {
			foldOut = append(foldOut, caseFoldGo(fset, f, rel)...)
		}
	}
	sortViolations(sqlOut)
	sortViolations(foldOut)
	return sqlOut, foldOut, nil
}

// stripSQLComments replaces the SQL comments of text with a space. Text without "--" and "/*" has none, as most string literals
// of the tree have none, and skips the regular expression.
func stripSQLComments(text string) string {
	if !strings.Contains(text, "--") && !strings.Contains(text, "/*") {
		return text
	}
	return commentRE.ReplaceAllString(text, " ")
}

// scanSQL applies the text rules to one piece of SQL.
func scanSQL(rules []sqlRule, rel string, line int, text string) []Violation {
	var out []Violation
	lower, ascii := asciiLower(text)
	for _, r := range rules {
		if r.exempt(rel) || ascii && !containsAny(lower, r.words) {
			continue
		}
		for _, sub := range r.re.FindAllStringSubmatch(text, -1) {
			if r.allow != nil && r.allow(sub) {
				continue
			}
			from := rel
			if line > 0 {
				from = fmt.Sprintf("%s:%d", rel, line)
			}
			out = append(out, Violation{Rule: r.rule, From: from, To: strings.Join(strings.Fields(sub[0]), " "), Detail: r.why})
		}
	}
	return out
}

// writerNames returns the names of the sqlc statements of one query file that
// write cluster_epoch or cluster_change.
func writerNames(file string) []string {
	var out []string
	write := regexp.MustCompile(`(?is)\b(?:insert\s+into|update|delete\s+from|truncate(?:\s+table)?)\s+(?:only\s+)?"?(?:cluster_epoch|cluster_change)\b`)
	idx := nameTag.FindAllStringSubmatchIndex(file, -1)
	for i, m := range idx {
		end := len(file)
		if i+1 < len(idx) {
			end = idx[i+1][0]
		}
		if write.MatchString(commentRE.ReplaceAllString(file[m[1]:end], " ")) {
			out = append(out, file[m[2]:m[3]])
		}
	}
	return out
}

// scanGo checks one Go file: its string literals as SQL, the calls and
// concatenations that assemble SQL, and the pgx notification API.
func scanGo(fset *token.FileSet, f *ast.File, rel string, rules []sqlRule) []Violation {
	if isGenerated(f) && !strings.HasSuffix(rel, ".sql.go") {
		return nil
	}
	var out []Violation
	trees, files := sqlBuilders()
	builder := underAny(rel, trees)
	for _, p := range files {
		builder = builder || rel == p
	}
	at := func(p token.Pos) int { return fset.Position(p).Line }

	// Ranges of literals that belong to a flagged assembly are reported once, by the assembly.
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.BasicLit:
			if n.Kind != token.STRING {
				return true
			}
			s, err := strconv.Unquote(n.Value)
			if err != nil {
				return true
			}
			out = append(out, scanSQL(rules, rel, at(n.Pos()), stripSQLComments(s))...)
			if trashRead(rel) && looksLikeSQL(s) {
				from := fmt.Sprintf("%s:%d", rel, at(n.Pos()))
				out = append(out, trashStatement(from, "", s)...)
				out = append(out, settingsCastScan(from, stripSQLComments(s))...)
			}
		case *ast.CallExpr:
			if sel, ok := n.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "WaitForNotification" {
				out = append(out, Violation{
					Rule: "R-ARCH-018", From: fmt.Sprintf("%s:%d", rel, at(n.Pos())), To: "WaitForNotification",
					Detail: "quader issues no LISTEN, so nothing waits for a notification (Q-ARCH-15)",
				})
			}
			if builder {
				return true
			}
			if name, ok := formatCall(n); ok && len(n.Args) > 0 {
				idx := 0
				if name == "Fprintf" || name == "Appendf" {
					idx = 1
				}
				if idx < len(n.Args) {
					if s, ok := stringConst(n.Args[idx]); ok && sqlLike.MatchString(s) {
						out = append(out, Violation{
							Rule: "R-ARCH-019", From: fmt.Sprintf("%s:%d", rel, at(n.Pos())), To: "fmt." + name,
							Detail: "SQL is built by fmt." + name + "; only internal/meta/postgres/listq and the named catalog exception assemble SQL",
						})
					}
				}
			}
		case *ast.BinaryExpr:
			if builder || n.Op != token.ADD {
				return true
			}
			if lit, other := constAndDynamic(n); lit != "" && sqlLike.MatchString(lit) && other {
				out = append(out, Violation{
					Rule: "R-ARCH-019", From: fmt.Sprintf("%s:%d", rel, at(n.Pos())), To: "+",
					Detail: "SQL is built by string concatenation; only internal/meta/postgres/listq and the named catalog exception assemble SQL",
				})
			}
		}
		return true
	})
	// Isolation level through the pgx API.
	if !isolationExempt(rel) {
		ast.Inspect(f, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok {
				if id, ok := sel.X.(*ast.Ident); ok && id.Name == "pgx" {
					switch sel.Sel.Name {
					case "RepeatableRead", "Serializable", "ReadUncommitted":
						out = append(out, Violation{
							Rule: "R-ARCH-019", From: fmt.Sprintf("%s:%d", rel, at(sel.Pos())), To: "pgx." + sel.Sel.Name,
							Detail: "transactions run at READ COMMITTED; REPEATABLE READ READ ONLY is allowed only for the backup snapshot and the grant-index build",
						})
					}
				}
			}
			return true
		})
	}
	return dedupe(out)
}

// callsOfWriters reports a call of a generated function that writes the change log
// from outside internal/cluster.
func callsOfWriters(fset *token.FileSet, f *ast.File, rel string, writers []string) []Violation {
	if len(writers) == 0 {
		return nil
	}
	set := map[string]bool{}
	for _, w := range writers {
		set[w] = true
	}
	var out []Violation
	ast.Inspect(f, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && set[sel.Sel.Name] {
			out = append(out, Violation{
				Rule: "R-ARCH-018", From: fmt.Sprintf("%s:%d", rel, fset.Position(sel.Pos()).Line), To: sel.Sel.Name,
				Detail: "this generated statement writes cluster_epoch or cluster_change; only internal/cluster calls it",
			})
		}
		return true
	})
	return out
}

func dedupe(vs []Violation) []Violation {
	seen := map[string]bool{}
	out := vs[:0]
	for _, v := range vs {
		if k := v.String(); !seen[k] {
			seen[k] = true
			out = append(out, v)
		}
	}
	return out
}

// formatCall reports a call of fmt.Sprintf, fmt.Fprintf or fmt.Appendf.
func formatCall(c *ast.CallExpr) (string, bool) {
	sel, ok := c.Fun.(*ast.SelectorExpr)
	if !ok {
		return "", false
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok || id.Name != "fmt" {
		return "", false
	}
	switch sel.Sel.Name {
	case "Sprintf", "Fprintf", "Appendf":
		return sel.Sel.Name, true
	}
	return "", false
}

// stringConst returns the value of a string literal or of a concatenation of literals.
func stringConst(e ast.Expr) (string, bool) {
	switch e := e.(type) {
	case *ast.BasicLit:
		if e.Kind == token.STRING {
			s, err := strconv.Unquote(e.Value)
			return s, err == nil
		}
	case *ast.BinaryExpr:
		if e.Op == token.ADD {
			l, lok := stringConst(e.X)
			r, rok := stringConst(e.Y)
			if lok && rok {
				return l + r, true
			}
		}
	case *ast.ParenExpr:
		return stringConst(e.X)
	}
	return "", false
}

// constAndDynamic returns the literal text on the left-most chain of a
// concatenation and whether any operand of the chain is not a constant.
func constAndDynamic(b *ast.BinaryExpr) (lit string, dynamic bool) {
	var walk func(e ast.Expr)
	walk = func(e ast.Expr) {
		if bb, ok := e.(*ast.BinaryExpr); ok && bb.Op == token.ADD {
			walk(bb.X)
			walk(bb.Y)
			return
		}
		if s, ok := stringConst(e); ok {
			lit += s
			return
		}
		dynamic = true
	}
	walk(b)
	return lit, dynamic
}
