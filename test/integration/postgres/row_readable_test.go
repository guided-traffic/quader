//go:build integration

package postgres

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/rowfilter"
)

// TestR_API_029_CompiledRowsAgreeInTheDatabase: the database's row_readable and readable_packages (the migration step *_row_readable,
// Q-API-489) answer for every row what the decision point answered when it compiled the filter: the cases of
// internal/authz/testdata/compiled_rows.json, which TestR_API_029_ReadScopeAgreesWithTheDecisionPoint writes from DecideOn and holds
// rowfilter.Evaluator to. They cover every pattern form of R-AUTHZ-005 in grants, token scopes and exposure rules, the version globs of an
// exposure rule, a package without a document, and the two spellings of an official image. row_readable decides each version;
// readable_packages decides each package of a filter without a version expression, whose answer is then the same for every version.
func TestR_API_029_CompiledRowsAgreeInTheDatabase(t *testing.T) {
	st := getStack(t)
	// The step runs alone in an empty database beside the three columns of packages the functions read: a migration of the whole chain
	// would cost this test 45 s, and the other tests of this area migrate it.
	_, db := st.newDatabase(t)
	mustExec(t, db, `CREATE TABLE packages (id bigserial PRIMARY KEY, repo_id bigint NOT NULL, name text NOT NULL)`)
	steps, err := postgres.EmbeddedSteps()
	if err != nil {
		t.Fatal(err)
	}
	created := false
	for _, s := range steps {
		if strings.HasSuffix(s.Name, "_row_readable") {
			mustExec(t, db, s.SQL)
			created = true
		}
	}
	if !created {
		t.Fatal("no migration step creates row_readable")
	}
	raw, err := os.ReadFile("../../../internal/authz/testdata/compiled_rows.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Filter   rowfilter.Repo `json:"filter"`
		Names    []string       `json:"names"`
		Versions []string       `json:"versions"`
		Readable string         `json:"readable"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	// One repository holds every name of the cases as a package; each case's filter names it.
	const repo = int64(7)
	var names []string
	for _, c := range cases {
		for _, n := range c.Names {
			if !slices.Contains(names, n) {
				names = append(names, n)
			}
		}
	}
	mustExec(t, db, `INSERT INTO packages (repo_id, name) SELECT $1, n FROM unnest($2::text[]) AS n`, repo, names)

	rows, packages := 0, 0
	for i, c := range cases {
		filter := string(rowfilter.Filter{repo: c.Filter}.JSON())
		got := scalar[string](t, db, `SELECT string_agg(CASE WHEN row_readable($4, n.name, v.version, $1::jsonb) THEN '1' ELSE '0' END, '' ORDER BY n.i, v.j)
			FROM unnest($2::text[]) WITH ORDINALITY AS n(name, i), unnest($3::text[]) WITH ORDINALITY AS v(version, j)`, filter, c.Names, c.Versions, repo)
		for k := range c.Readable {
			if k >= len(got) || got[k] != c.Readable[k] {
				t.Errorf("case %d %s: row_readable of %s@%s differs from the decision point's %c", i, filter,
					c.Names[k/len(c.Versions)], c.Versions[k%len(c.Versions)], c.Readable[k])
			}
		}
		rows += len(c.Readable)
		if c.Filter.Versioned() {
			continue
		}
		readable := map[string]bool{}
		for _, n := range scalarList(t, db, `SELECT p.name FROM packages p WHERE p.id IN (SELECT readable_packages($1::jsonb))`, filter) {
			readable[n] = true
		}
		for j, n := range c.Names {
			want := c.Readable[j*len(c.Versions)+1] == '1' // a version that is not empty
			if readable[n] != want {
				t.Errorf("case %d %s: readable_packages says %v of %s, the decision point %v", i, filter, readable[n], n, want)
			}
			packages++
		}
	}
	if scalar[bool](t, db, `SELECT row_readable($1 + 1, 'x', '1.0.0', '{"`+strconv.FormatInt(repo, 10)+`":{"a":[[]]}}'::jsonb) OR row_readable($1, 'x', '1.0.0', '{}'::jsonb)
		OR EXISTS (SELECT readable_packages('{}'::jsonb))`, repo) {
		t.Error("a repository the filter does not name is readable")
	}
	if len(cases) < 20 || rows < 1000 || packages < 200 {
		t.Fatalf("%d cases, %d rows, %d packages", len(cases), rows, packages)
	}
}

// scalarList reads one text column of every row.
func scalarList(t *testing.T, db interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}, sql string, args ...any,
) []string {
	t.Helper()
	rs, err := db.Query(context.Background(), sql, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	var out []string
	for rs.Next() {
		var s string
		if err := rs.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := rs.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}
