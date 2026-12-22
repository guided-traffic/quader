package errs

import (
	"bufio"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// standardCodes are the error codes of the standards Quader answers in (Q-ARCH-1514): OAuth 2.0 (RFC 6749 sections 4.1.2.1 and 5.2, RFC 6750
// section 3.1, RFC 8628 section 3.5, RFC 8693 section 2.2.2) on the token, device and exchange endpoints, and SCIM 2.0's scimType (RFC
// 7644 section 3.12). They are the standards' words, not Quader's, so no registry lists them.
var standardCodes = []string{
	"invalid_request", "invalid_client", "invalid_grant", "unauthorized_client", "unsupported_grant_type", "invalid_scope",
	"access_denied", "invalid_token", "insufficient_scope", "server_error", "temporarily_unavailable", "authorization_pending", "slow_down",
	"expired_token", "invalid_target",
	"uniqueness", "mutability", "invalidValue", "invalidSyntax", "invalidFilter", "invalidPath", "noTarget", "tooMany",
}

// notBuilt are the codes a requirement names for what is not built yet, with the requirement: the check takes them until the code
// sends them (Q-ARCH-1514). An entry the code sends or no page names any more fails, so the list only shrinks.
var notBuilt = map[string]string{
	"ownership_conflict":          "authorization.md R-AUTHZ-020, the shared ownership domains (P1)",
	"cluster_upgrade_in_progress": "ha-and-helm.md R-HA-020, the gate on the cluster minimum version, which no feature needs yet",
}

// TestR_API_009_TheDocumentsNameOnlyCodesTheServerSends: where the specification, the manual, the developer and security pages and the
// API description name a refusal by its code, or a refused field by its reason, the code is one the server sends, and every code the
// screens word (a case of describeProblem or of the avatar's texts) is one too (Q-ARCH-1514). What the server sends is read from the
// code (serverWords). A refusal is named in five shapes: "`422 code`"; "422 `code`" or "`422` `code`" with a snake_case code (a plain
// word after a status is as often a list's next member or a count's unit); "`validation_failed` with `code`"; a cell of a table whose
// header names a status and then a code; and "422 with the reason `x`" (a reason of errs.Reasons alone). A decision record (a section
// headed "### Q-…") keeps the codes of its time and of its options, and is not read. What it cannot tell is H-4699. About 3 s.
func TestR_API_009_TheDocumentsNameOnlyCodesTheServerSends(t *testing.T) {
	exact, broad := serverWords(t)
	reasons := map[string]bool{}
	for _, r := range Reasons() {
		reasons[r.key] = true
	}
	names, named := 0, map[string]bool{}
	check := func(at, code string, reasonOnly bool) {
		names++
		named[code] = true
		switch {
		case reasonOnly && !reasons[code]:
			t.Errorf("R-API-009 %s names the reason %q, which errs.Reasons does not list", at, code)
		case reasonOnly, exact[code], broad[code] && strings.Contains(code, "_"):
		case notBuilt[code] != "":
		default:
			t.Errorf("R-API-009 %s names the refusal %q, which the server does not send", at, code)
		}
	}
	for _, path := range documents(t) {
		for _, n := range namedRefusals(t, path) {
			check(n.at, n.code, n.reason)
		}
	}
	for code := range screenProblemCodes(t) {
		check("web/src/app/core/http/problem-messages*.ts", code, false)
	}
	avatar := "../../web/src/app/features/profile/avatar-messages.ts"
	src, err := os.ReadFile(avatar)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range caseLabel.FindAllStringSubmatch(string(src), -1) {
		check(avatar, m[1], false)
	}
	for code, req := range notBuilt {
		if exact[code] || broad[code] {
			t.Errorf("R-API-009 the code sends %q now (%s): take it off notBuilt", code, req)
		}
		if !named[code] {
			t.Errorf("R-API-009 no page names %q any more (%s): take it off notBuilt", code, req)
		}
	}
	if names < 3000 {
		t.Errorf("R-API-009 the documents name %d refusals, want the pages' (about 3,700 on 2026-12-22): are the shapes still read?", names)
	}
}

// TestR_API_009_TheDocumentCheckReadsEachShape: each shape of a named refusal is found with the status it names, an option of a decision record is not, and a
// status followed by a word that is no code (a count of commands, a column of figures) is not taken for one. Microseconds.
func TestR_API_009_TheDocumentCheckReadsEachShape(t *testing.T) {
	page := "# Page\n" +
		"A missing key answers `422 key_missing`.\n" +
		"An old one is 409 `old_rule`, `422` `older_rule`, and 547 `npm` commands ran.\n" +
		"It answers 422 with the reason `nope`.\n" +
		"Or `validation_failed` with `field_gone`.\n" +
		"| Status | `code` | When |\n|---|---|---|\n| 404 | `gone_code`, `other_code` (R-X-1) | never |\n" +
		"| 413 | `SIZE_INVALID` with the `detail` as `message` | big |\n" +
		"| Request | Old | New |\n|---|---|---|\n| a | 404 | `delete` on the ID |\n" +
		"### Q-X-1 · A decision\n(b) Refuse with `422 rejected_option`.\n" +
		"### R-X-2 · A requirement\nAgain `400 again_code`.\n"
	path := filepath.Join(t.TempDir(), "page.md")
	if err := os.WriteFile(path, []byte(page), 0o600); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, n := range namedRefusals(t, path) {
		got = append(got, fmt.Sprintf("%s%s %d %s", n.code, map[bool]string{true: " (reason)"}[n.reason], n.status, n.at[len(path)+1:]))
	}
	want := []string{
		"key_missing 422 2", "old_rule 409 3", "older_rule 422 3", "nope (reason) 0 4", "field_gone 0 5", "gone_code 404 8",
		"other_code 404 8", "again_code 400 16",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("R-API-009 the check read %q, want %q", got, want)
	}
}

// documents are the pages whose named refusals the checks read: the specification, the manual, the developer and security pages and
// the API description.
func documents(t *testing.T) []string {
	t.Helper()
	var files []string
	for _, dir := range []string{"spec", "manual", "developer", "security"} {
		err := filepath.WalkDir(filepath.Join("../../docs", dir), func(path string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(path, ".md") {
				files = append(files, path)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return append(files, "../../api/openapi.yaml")
}

type namedRefusal struct {
	at     string
	code   string
	reason bool
	status int // the status the page names beside the code, 0 in the shapes that name none (a field's code, a reason)
}

// httpStatus is a status of an error answer that HTTP defines (RFC 9110, RFC 6585): 547 commands are no status.
const httpStatus = `(?:4(?:0[0-9]|1[0-8]|2[1-9]|31|51)|5(?:0[0-8]|1[01]))`

var (
	refusalInSpan    = regexp.MustCompile("`(" + httpStatus + ") ([a-z][a-z0-9_]{2,}[a-z0-9])`")
	refusalAfter     = regexp.MustCompile("(?:^|[^-\\w.`])`?(" + httpStatus + ")`?,? `([a-z][a-z0-9]*_[a-z0-9_]*[a-z0-9])`")
	refusalOfField   = regexp.MustCompile("`?validation_failed`?,? (?:with|and)(?: the (?:reason|code|field code))? `([a-z][a-z0-9_]*[a-z0-9])`")
	refusalReason    = regexp.MustCompile("(?:\\b422\\b|`invalid_value`)[^.;|`]{0,30}?\\breasons? ((?:`[a-z][a-z0-9_]*`(?:,? (?:or |and )?)?)+)")
	codeInBackticks  = regexp.MustCompile("`([a-z][a-z0-9_]*[a-z0-9])`")
	codesOfCell      = regexp.MustCompile("^`[a-z][a-z0-9_]*[a-z0-9]`(?: \\([^)]*\\))?(?:(?:,? or |, )`[a-z][a-z0-9_]*[a-z0-9]`(?: \\([^)]*\\))?)*")
	statusCell       = regexp.MustCompile(`^(Status|HTTP)$`)
	codeHeader       = regexp.MustCompile("^(`code`|Codes?|Code or cause|`error`)$")
	decisionHeading  = regexp.MustCompile(`^### Q-`)
	sectionHeading   = regexp.MustCompile(`^#{1,3} `)
	tableSeparator   = regexp.MustCompile(`^\|[-:| ]+\|$`)
	statusOfRefusals = regexp.MustCompile(`^[45][0-9]{2}$`)
)

// namedRefusals are the refusals a page names, in the shapes of TestR_API_009_TheDocumentsNameOnlyCodesTheServerSends.
func namedRefusals(t *testing.T, path string) []namedRefusal {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []namedRefusal
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	decision := false
	codeColumn := -1 // the column of codes of the table being read, -1 outside such a table
	var header []string
	for n := 1; sc.Scan(); n++ {
		line := sc.Text()
		at := path + ":" + strconv.Itoa(n)
		if sectionHeading.MatchString(line) {
			decision = decisionHeading.MatchString(line)
		}
		if decision {
			continue
		}
		cells := tableCells(line)
		switch {
		case cells == nil:
			codeColumn, header = -1, nil
		case tableSeparator.MatchString(strings.TrimSpace(line)):
			codeColumn = -1
			for i := 0; i+1 < len(header); i++ {
				if statusCell.MatchString(header[i]) && codeHeader.MatchString(header[i+1]) {
					codeColumn = i + 1
				}
			}
		case codeColumn < 0:
			header = cells
		case codeColumn < len(cells) && statusOfRefusals.MatchString(cells[codeColumn-1]):
			status, _ := strconv.Atoi(cells[codeColumn-1])
			for _, m := range codeInBackticks.FindAllStringSubmatch(codesOfCell.FindString(cells[codeColumn]), -1) {
				out = append(out, namedRefusal{at, m[1], false, status})
			}
		}
		for _, re := range []*regexp.Regexp{refusalInSpan, refusalAfter} {
			for _, m := range re.FindAllStringSubmatch(line, -1) {
				status, _ := strconv.Atoi(m[1])
				out = append(out, namedRefusal{at, m[2], false, status})
			}
		}
		for _, m := range refusalOfField.FindAllStringSubmatch(line, -1) {
			out = append(out, namedRefusal{at, m[1], false, 0})
		}
		for _, m := range refusalReason.FindAllStringSubmatch(line, -1) {
			for _, c := range codeInBackticks.FindAllStringSubmatch(m[1], -1) {
				out = append(out, namedRefusal{at, c[1], true, 0})
			}
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// tableCells are the trimmed cells of a row of a Markdown table, nil for a line that is none.
func tableCells(line string) []string {
	s := strings.TrimSpace(line)
	if !strings.HasPrefix(s, "|") || !strings.HasSuffix(s, "|") || len(s) < 2 {
		return nil
	}
	cells := strings.Split(s[1:len(s)-1], "|")
	for i := range cells {
		cells[i] = strings.TrimSpace(cells[i])
	}
	return cells
}

// serverWords are what the server sends, read from the code. exact holds the registry, the five field codes, the reasons, the CI
// exchange's reasons, the standards' codes, the registry's codes as a format's protocol writes them without the format's prefix
// (strings.TrimPrefix(code, "ansible_") in the format's errors: Galaxy's version_exists), and every string constant named Code… in
// the source of internal and cmd (the scanners' and the Bastion's own answers, a backup's exit, a download failure's class). broad
// holds every constant named Reason… and every literal set as a Code (a login's reason on its error page, a signature gate's reason,
// a download failure's code): it is taken for a code with an underscore only, because such a vocabulary holds plain words
// ("invalid", "missing") that a page may not name as a refusal.
func serverWords(t *testing.T) (exact, broad map[string]bool) {
	t.Helper()
	exact, broad = map[string]bool{}, map[string]bool{}
	for _, c := range Codes() {
		exact[c.Code] = true
	}
	for _, c := range FieldCodes() {
		exact[c.key] = true
	}
	for _, r := range Reasons() {
		exact[r.key] = true
	}
	for _, v := range stringConsts(t, "../ci/reason/reason.go") {
		exact[v] = true
	}
	for _, c := range standardCodes {
		exact[c] = true
	}
	var prefixes []string
	consts := 0
	for _, root := range []string{"..", "../../cmd"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == "testdata" || d.Name() == "node_modules" || path == "../tools" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			for name, v := range fileStringConsts(f) {
				switch {
				case codeConstName.MatchString(name):
					exact[v] = true
					consts++
				case reasonConstName.MatchString(name):
					broad[v] = true
					consts++
				}
			}
			ast.Inspect(f, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.KeyValueExpr: // Code: "spool_busy"
					if id, ok := x.Key.(*ast.Ident); ok && strings.EqualFold(id.Name, "code") {
						addLiteral(broad, x.Value)
					}
				case *ast.AssignStmt: // f.Code = "spool_busy"
					for i, l := range x.Lhs {
						if sel, ok := l.(*ast.SelectorExpr); ok && strings.EqualFold(sel.Sel.Name, "code") && i < len(x.Rhs) {
							addLiteral(broad, x.Rhs[i])
						}
					}
				case *ast.CallExpr: // strings.TrimPrefix(code, "ansible_") in a format's errors
					if sel, ok := x.Fun.(*ast.SelectorExpr); ok && isIdent(sel.X, "strings") && sel.Sel.Name == "TrimPrefix" &&
						len(x.Args) == 2 && strings.HasPrefix(path, "../formats/") {
						if lit, ok := x.Args[1].(*ast.BasicLit); ok && strings.HasSuffix(lit.Value, `_"`) {
							prefixes = append(prefixes, strings.Trim(lit.Value, `"`))
						}
					}
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range Codes() {
		for _, p := range prefixes {
			if strings.HasPrefix(c.Code, p) {
				exact[strings.TrimPrefix(c.Code, p)] = true
			}
		}
	}
	if consts < 600 || len(prefixes) == 0 {
		t.Errorf("R-API-009 the source declares %d constants named Code… or Reason… and %d prefixes a format strips, want the code's "+
			"(1,029 and 2 on 2026-12-22): is the walk reading it?", consts, len(prefixes))
	}
	return exact, broad
}

var (
	codeConstName   = regexp.MustCompile(`^[cC]ode[A-Z0-9]`)
	reasonConstName = regexp.MustCompile(`^[rR]eason[A-Z0-9]`)
)

func addLiteral(out map[string]bool, e ast.Expr) {
	if lit, ok := e.(*ast.BasicLit); ok && lit.Kind == token.STRING {
		out[strings.Trim(lit.Value, "`\"")] = true
	}
}
