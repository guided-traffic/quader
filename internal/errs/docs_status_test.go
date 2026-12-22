package errs

import (
	"fmt"
	"go/ast"
	"go/parser"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// unread are the statuses a page names beside a code that no site the walk reads sends, with the reason (Q-ARCH-1517): a renderer of a
// protocol's shape that answers another status than the code's sites give, or a requirement that is not built. An entry the walk finds
// sent at its status, one the check no longer needs, or one no page names any more fails, so the list only shrinks.
var unread = map[string]string{
	"503 bad_gateway": "galaxyStatus of internal/bastion/engine/shape.go answers the Bastion's 502 as 503 to Ansible Galaxy's clients, " +
		"which retry a 503 (bastion.md Q-BAS-451)",
	"422 managed_by_product": "operations-and-observability.md R-OPS-029: a configuration document that declares the project upstream " +
		"(Q-OPS-211), configuration as code not built",
}

// TestR_API_009_ACodeIsNamedWithAStatusItIsSentWith: where a page names a refusal with its status (the shapes of
// TestR_API_009_TheDocumentsNameOnlyCodesTheServerSends that carry one), and where the registry gives a code the status the manual's
// list and /api/v1/problems/<code> show, some site sends that code with that status (Q-ARCH-1517). A site's status is read from its
// kind and options (siteStatus): errs.Invalid answers 400 without fields and 422 with them, which is how a refusal written
// `422 not_applicable` came to answer 400. A code is checked only where every way it is sent is read: not one of the standards' codes
// (their endpoints write their own statuses), no site whose status cannot be read (options handed on, Answering), and no use outside a
// site, a comparison and a case (a struct's member, a variable). Per code, not per refusal: a code sent at 400 by one operation and at
// 422 by another passes for both (H-4699). About 2 s for the pages and 2 s for the walk of the source, which the checks share.
func TestR_API_009_ACodeIsNamedWithAStatusItIsSentWith(t *testing.T) {
	src := readSource(t)
	sent := map[string]map[int]bool{}
	for _, s := range src.sent {
		if sent[s.code] == nil {
			sent[s.code] = map[int]bool{}
		}
		sent[s.code][s.status] = true
	}
	standard := map[string]bool{}
	for _, c := range standardCodes {
		standard[c] = true
	}
	checked, named, needed := 0, map[string]bool{}, map[string]bool{}
	check := func(at, code string, status int) {
		key := fmt.Sprintf("%d %s", status, code)
		named[key] = true
		statuses := sent[code]
		if one, held := kindStatus[code]; held && status != 0 {
			// The code has one status wherever it is sent (TestR_API_009_ARefusalHasTheStatusOfItsKind), also where it is used loosely.
			if checked++; status != one {
				t.Errorf("R-API-009 %s names %d %q, whose one status is %d", at, status, code, one)
			}
			return
		}
		if status == 0 || len(statuses) == 0 || statuses[0] || src.loose[code] || standard[code] {
			return
		}
		checked++
		if statuses[status] {
			return
		}
		if unread[key] != "" {
			needed[key] = true
			return
		}
		var have []int
		for s := range statuses {
			have = append(have, s)
		}
		slices.Sort(have)
		t.Errorf("R-API-009 %s names %d %q, and every site sends it with %v", at, status, code, have)
	}
	for _, c := range Codes() {
		check("codes.go (the manual's list of error codes, /api/v1/problems/"+c.Code+")", c.Code, E(c.Kind, c.Code, "").Status())
	}
	for _, path := range documents(t) {
		for _, n := range namedRefusals(t, path) {
			check(n.at, n.code, n.status)
		}
	}
	for key, why := range unread {
		var status int
		var code string
		if _, err := fmt.Sscanf(key, "%d %s", &status, &code); err != nil {
			t.Fatal(err)
		}
		switch {
		case sent[code][status]:
			t.Errorf("R-API-009 a site sends %s now (%s): take it off unread", key, why)
		case !named[key]:
			t.Errorf("R-API-009 no page names %s any more (%s): take it off unread", key, why)
		case !needed[key]:
			t.Errorf("R-API-009 the check reads no way %s is sent (%s): take it off unread", code, why)
		}
	}
	if checked < 1500 {
		t.Errorf("R-API-009 %d named statuses were checked, want the pages' and the registry's (1,745 on 2026-12-22): are they read?", checked)
	}
}

// TestR_API_009_AnOperationNamesAStatusItsHandlerSendsTheCodeWith: a refusal the API description names with its status in an
// operation (its description, a parameter's or a response's) is sent with that status by a site its handler reaches (Q-ARCH-1517).
// The handler is the method of internal/api/v1's Server the operation's ID names; what it reaches is followed through the calls by
// name of function.calls. Where the handler reaches sites of the code and none sends the named status, the description and the code
// disagree for this operation, which the check per code cannot see when another operation sends the same code with that status: the
// signature gate's refusal of a Debian repository was written 422 not_applicable and answered 400 while the cleanup rules sent 422
// not_applicable. An operation is not judged for a code its handler reaches no site of, reaches a site of whose status cannot be
// read, or uses loosely (a function value, or a method many types declare, is not followed: H-4699). Under a second after the walk.
func TestR_API_009_AnOperationNamesAStatusItsHandlerSendsTheCodeWith(t *testing.T) {
	src := readSource(t)
	const description = "../../api/openapi.yaml"
	ops := operationsOf(t, description)
	standard := map[string]bool{}
	for _, c := range standardCodes {
		standard[c] = true
	}
	reach := map[string]map[string]bool{}
	reached := func(op string) map[string]bool {
		if r, ok := reach[op]; ok {
			return r
		}
		seen := map[string]bool{}
		queue := []string{"../../internal/api/v1.Server." + strings.ToUpper(op[:1]) + op[1:]}
		for len(queue) > 0 {
			k := queue[0]
			queue = queue[1:]
			if seen[k] || src.funcs[k] == nil {
				continue
			}
			seen[k] = true
			queue = append(queue, src.funcs[k].calls...)
		}
		reach[op] = seen
		return seen
	}
	judged, handlers := 0, map[string]bool{}
	for _, n := range namedRefusals(t, description) {
		op := ops[lineOf(n.at)]
		if n.status == 0 || op == "" || standard[n.code] {
			continue
		}
		statuses, loose := map[int]bool{}, false
		for k := range reached(op) {
			handlers[op] = true
			fn := src.funcs[k]
			loose = loose || fn.loose[n.code]
			for _, s := range fn.sent {
				if s.code == n.code {
					statuses[s.status] = true
				}
			}
		}
		if len(statuses) == 0 || statuses[0] || loose {
			continue
		}
		judged++
		if !statuses[n.status] {
			have := slices.Sorted(maps.Keys(statuses))
			t.Errorf("R-API-009 %s names %d %q for %s, and every site its handler reaches sends it with %v", n.at, n.status, n.code, op, have)
		}
	}
	if judged < 200 || len(handlers) < 180 {
		t.Errorf("R-API-009 %d named statuses of %d operations' handlers were judged, want the description's (273 of 240 on 2026-12-22): "+
			"are the operations and their handlers read?", judged, len(handlers))
	}
}

// operationsOf maps each line of an operation of the API description (from its method under a path to the next method or path) to
// the operation's ID.
func operationsOf(t *testing.T, path string) map[int]string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(b), "\n")
	out := map[int]string{}
	start, inPaths := -1, false
	flush := func(end int) {
		if start < 0 {
			return
		}
		id := ""
		for _, l := range lines[start:end] {
			if m := operationID.FindStringSubmatch(l); m != nil {
				id = m[1]
				break
			}
		}
		for n := start + 1; n <= end; n++ {
			out[n] = id
		}
		start = -1
	}
	for i, l := range lines {
		switch {
		case topLevelKey.MatchString(l):
			flush(i)
			inPaths = l == "paths:"
		case !inPaths:
		case pathKey.MatchString(l):
			flush(i)
		case methodKey.MatchString(l):
			flush(i)
			start = i
		}
	}
	flush(len(lines))
	return out
}

var (
	topLevelKey = regexp.MustCompile(`^[a-z][A-Za-z]*:`)
	pathKey     = regexp.MustCompile(`^  /`)
	methodKey   = regexp.MustCompile(`^    (get|put|post|delete|patch|head|options):$`)
	operationID = regexp.MustCompile(`^      operationId: (\w+)$`)
)

// lineOf is the line number of a place "path:line".
func lineOf(at string) int {
	n, _ := strconv.Atoi(at[strings.LastIndex(at, ":")+1:])
	return n
}

// TestR_API_009_TheStatusOfASiteIsReadFromItsKindAndOptions: siteStatus gives the status errs.E answers, and 0 where an option is handed
// on; operationsOf ties a line of an operation to its ID and no line of a schema to any (Q-ARCH-1517). Microseconds.
func TestR_API_009_TheStatusOfASiteIsReadFromItsKindAndOptions(t *testing.T) {
	for src, want := range map[string]int{
		`errs.E(errs.Invalid, errs.CodeNotApplicable, "x")`:                                        400,
		`errs.E(errs.Unprocessable, errs.CodeNotApplicable, "x")`:                                  422,
		`errs.E(errs.Invalid, errs.CodeValidation, "x", errs.WithFields(errs.Required("/a", "")))`: 422,
		`errs.E(errs.Invalid, errs.CodeInvalid, "x", errs.WithBadRequest(), errs.WithFields(f))`:   400,
		`errs.E(errs.Conflict, errs.CodeConflict, "x", errs.WithOp("op"))`:                         409,
		`errs.E(errs.Invalid, errs.CodeValidation, "x", opts...)`:                                  0,
		`errs.E(errs.Invalid, errs.CodeValidation, "x", bounds)`:                                   0,
		`errs.E(kind, errs.CodeValidation, "x")`:                                                   0,
	} {
		x, err := parser.ParseExpr(src)
		if err != nil {
			t.Fatal(err)
		}
		got := siteStatus(x.(*ast.CallExpr), func(e ast.Expr) (string, bool) {
			return errsName(e, map[string]string{"errs": "errs"}, "errs")
		})
		if got != want {
			t.Errorf("R-API-009 siteStatus(%s) = %d, want %d", src, got, want)
		}
	}
	description := "paths:\n  /a:\n    get:\n      operationId: getA\n      description: |\n        `422 x_y`\n" +
		"    put:\n      operationId: putA\n  /b:\n    parameters: []\ncomponents:\n  schemas:\n    A:\n      description: `422 z_w`\n"
	path := filepath.Join(t.TempDir(), "openapi.yaml")
	if err := os.WriteFile(path, []byte(description), 0o600); err != nil {
		t.Fatal(err)
	}
	ops := operationsOf(t, path)
	for line, want := range map[int]string{4: "getA", 6: "getA", 8: "putA", 10: "", 14: ""} {
		if ops[line] != want {
			t.Errorf("R-API-009 line %d belongs to %q, want %q", line, ops[line], want)
		}
	}
}
