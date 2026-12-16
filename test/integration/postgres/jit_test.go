//go:build integration

package postgres

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// planCost is the total cost of a plan's top node.
var planCost = regexp.MustCompile(`cost=[0-9.]+\.\.([0-9.]+)`)

// TestNoStatementIsCompiledOnAnEmptyInstallation plans every statement of the generated query code (internal/meta/postgres/q) on a
// freshly migrated, empty database, as a generic plan with the server's settings, and fails on each whose plan PostgreSQL would compile
// (a "JIT:" section: the plan is costed past jit_above_cost). Empty tables that were never analyzed are planned as ten pages each and
// a recursive query's work table as ten times its start; a statement costed so pays a compilation of 20 to 600 ms on every run for a run
// of a millisecond, also where it runs under a row lock (Q-HA-566, Q-HA-574). The utility statements (SAVEPOINT, LOCK, SET, ANALYZE)
// have no plan; hand-written SQL outside the generated code is not read.
func TestNoStatementIsCompiledOnAnEmptyInstallation(t *testing.T) {
	st := getStack(t)
	_, _, admin := migrated(t, st)
	ctx := context.Background()
	mustExec(t, admin, "SET search_path = quader, public")
	if !scalar[bool](t, admin, "SELECT pg_jit_available() AND current_setting('jit')::boolean") {
		t.Fatal("the server compiles nothing (jit off or no JIT provider): no plan would name a compilation")
	}

	files, err := filepath.Glob("../../../internal/meta/postgres/q/*.sql.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no generated query files: %v", err)
	}
	var names, stmts []string
	for _, file := range files {
		for name, sql := range generatedStatements(t, file) {
			if plannable(sql) {
				names, stmts = append(names, name+" of "+filepath.Base(file)), append(stmts, sql)
			}
		}
	}
	// The statements are explained a hundred to a round trip; a batch with an error is explained again one by one, which names the
	// statement.
	planned, started := 0, time.Now()
	for i := 0; i < len(stmts); i += explainBatch {
		end := min(i+explainBatch, len(stmts))
		plans, err := explain(ctx, admin, stmts[i:end])
		if err != nil {
			for j := i; j < end; j++ {
				if plans, err = explain(ctx, admin, stmts[j:j+1]); err != nil {
					t.Errorf("%s: %v", names[j], err)
					continue
				}
				checkPlan(t, names[j], plans[0])
				planned++
			}
			continue
		}
		for j, plan := range plans {
			checkPlan(t, names[i+j], plan)
		}
		planned += len(plans)
	}
	if planned < 1000 {
		t.Fatalf("planned %d statements; the generated code holds more than 2,000", planned)
	}
	t.Logf("planned %d statements in %s", planned, time.Since(started).Round(time.Millisecond))
}

// explainBatch is the number of statements explained in one round trip.
const explainBatch = 100

// explain plans the statements in one round trip and returns each one's plan text.
func explain(ctx context.Context, admin *pgx.Conn, stmts []string) ([]string, error) {
	var b strings.Builder
	for _, sql := range stmts {
		b.WriteString("EXPLAIN (GENERIC_PLAN) ")
		b.WriteString(sql)
		b.WriteString("\n;\n") // a trailing comment line of a statement ends before the separator
	}
	res, err := admin.PgConn().Exec(ctx, b.String()).ReadAll()
	if err != nil {
		return nil, err
	}
	plans := make([]string, 0, len(res))
	for _, r := range res {
		lines := make([]string, 0, len(r.Rows))
		for _, row := range r.Rows {
			lines = append(lines, string(row[0]))
		}
		plans = append(plans, strings.Join(lines, "\n"))
	}
	if len(plans) != len(stmts) {
		return nil, fmt.Errorf("%d statements returned %d plans", len(stmts), len(plans))
	}
	return plans, nil
}

// checkPlan fails the test if the plan names a compilation.
func checkPlan(t *testing.T, name, plan string) {
	t.Helper()
	if strings.Contains(plan, "\nJIT:") {
		cost := ""
		if m := planCost.FindStringSubmatch(plan); m != nil {
			cost = m[1]
		}
		t.Errorf("%s is costed at %s and compiled on every run:\n%s", name, cost, plan)
	}
}

// generatedStatements returns the statements of one generated file by name: the string constants sqlc writes, each starting with
// its "-- name:" line, with the arguments already numbered.
func generatedStatements(t *testing.T, file string) map[string]string {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, d := range f.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != token.CONST {
			continue
		}
		for _, s := range g.Specs {
			for _, v := range s.(*ast.ValueSpec).Values {
				lit, ok := v.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					continue
				}
				sql, err := strconv.Unquote(lit.Value)
				if err != nil || !strings.HasPrefix(sql, "-- name: ") {
					continue
				}
				out[strings.Fields(sql)[2]] = sql
			}
		}
	}
	return out
}

// plannable reports whether a statement has a plan: its first word after the comment lines is one EXPLAIN takes.
func plannable(sql string) bool {
	for _, l := range strings.Split(sql, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "--") {
			continue
		}
		word := strings.ToUpper(strings.FieldsFunc(l, func(r rune) bool { return r == ' ' || r == '(' })[0])
		switch word {
		case "SELECT", "WITH", "INSERT", "UPDATE", "DELETE", "VALUES", "MERGE", "TABLE":
			return true
		}
		return false
	}
	return false
}
