//go:build integration

package querybudget

import (
	"fmt"
	"net/url"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/formats/nuget/version"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/rowfilter"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestMeasureCompiledRows is a measurement, not a test (CLAUDE.md, "Tests stay runnable"; api-and-ui.md Q-API-489, H-299, H-335): the
// cost of the compiled row decision (readable_packages and row_readable, 00193) on an npm repository and a NuGet repository of
// 200,000 versions each (20,000 packages of 10 versions), for a reader of the whole repositories and for a reader whose grant narrows them to the one package in ten
// whose name starts with "team". It runs only with QUADER_TEST_MEASURE_ROWS set and writes the medians to the log, which the H-299
// entry of docs/security/permissions.md keeps:
//
//	QUADER_TEST_MEASURE_ROWS=1 test/integration/run.sh -run TestMeasureCompiledRows -v ./test/integration/querybudget/
func TestMeasureCompiledRows(t *testing.T) {
	if os.Getenv("QUADER_TEST_MEASURE_ROWS") == "" {
		t.Skip("a measurement: set QUADER_TEST_MEASURE_ROWS=1")
	}
	const packages, perPackage = 20_000, 10
	st := testenv.NewStack(t, testenv.StackOptions{Name: "querybudget"})
	st.Repository("npm-big", "local", "npm", `{}`)
	st.Repository("nuget-big", "local", "nuget", `{}`)
	whole, narrow := st.User("whole"), st.User("narrow")
	st.Policy("big-whole", []string{"read"}, []string{"npm-big", "nuget-big"}, whole)
	st.Policy("big-narrow", []string{"read"}, []string{"npm-big", "nuget-big"}, narrow)
	for _, p := range []string{"team-*", "Team.*"} {
		st.Exec(`INSERT INTO authz_policy_pattern (policy_id, dimension, mode, pattern) SELECT id, 'package', 'include', $1 FROM authz_policy WHERE name = 'big-narrow'`, p)
	}
	tokWhole, tokNarrow := st.Token(whole, scope.Default()), st.Token(narrow, scope.Default())

	versions := make([]string, perPackage)
	npmKeys, nugetKeys, pkgKeys := make([][]byte, perPackage), make([][]byte, perPackage), make([][]byte, perPackage)
	pres := make([]bool, perPackage)
	for i := range versions {
		versions[i] = fmt.Sprintf("1.0.%d", i)
		npmKeys[i], pres[i] = st.VersionKey("npm", versions[i])
		pkgKeys[i], _ = st.VersionKey("nuget", versions[i])
		nugetKeys[i] = version.MustParse(versions[i]).SortKey()
	}
	// One package in ten is "team": npm's "team-<g>", NuGet's "team.<g>"; the rest "p-<g>" and "p.<g>".
	for _, r := range []struct{ repo, sep string }{{"npm-big", "-"}, {"nuget-big", "."}} {
		st.Exec(`INSERT INTO packages (repo_id, name, display_name)
		         SELECT r.id, n, n FROM repositories r, generate_series(1, $2::int) g,
		                LATERAL (SELECT CASE WHEN g % 10 = 0 THEN 'team' ELSE 'p' END || $3 || g AS n) x
		          WHERE r.key = $1`, r.repo, packages, r.sep)
	}
	st.Exec(`INSERT INTO package_versions (package_id, version, display_version, sort_key, prerelease)
	         SELECT p.id, v.v, v.v, CASE WHEN r.format = 'npm' THEN v.k ELSE v.nk END, v.pre
	           FROM packages p JOIN repositories r ON r.id = p.repo_id,
	                unnest($1::text[], $2::bytea[], $3::bytea[], $4::boolean[]) AS v(v, k, nk, pre)
	          WHERE r.key IN ('npm-big', 'nuget-big')`, versions, npmKeys, pkgKeys, pres)
	st.Exec(`INSERT INTO nuget_version (version_id, repository_id, lower_id, declared_id, original_version, sort_key,
	                                    is_prerelease, is_semver2, listed, published_at, package_types, metadata, search_doc, origin)
	         SELECT pv.id, r.id, p.name, p.name, pv.version, v.k, false, false, true, now(), '{dependency}',
	                '{"title":"t","description":"widget"}'::jsonb, ''::tsvector, 'push'
	           FROM package_versions pv JOIN packages p ON p.id = pv.package_id JOIN repositories r ON r.id = p.repo_id
	           JOIN unnest($1::text[], $2::bytea[]) AS v(v, k) ON v.v = pv.version
	          WHERE r.key = 'nuget-big'`, versions, nugetKeys)
	st.Exec(`ANALYZE packages, package_versions, nuget_version`)
	st.FoldText()
	r := st.Start(t, testenv.ReplicaOptions{Name: "web-rows"})
	if n := st.Number(`SELECT count(*) FROM package_versions`); n != 2*packages*perPackage {
		t.Fatalf("%d versions", n)
	}

	// The function alone: a count of the npm repository's versions with and without it.
	include, _ := repository.CompilePattern(repository.SubjectName, "team-*")
	repo := st.Number(`SELECT id FROM repositories WHERE key = 'npm-big'`)
	filter := rowfilter.Filter{repo: {Alts: [][][]rowfilter.Set{{{{NameInclude: repository.Regexp([]*repository.Pattern{include})}}}}}}.JSON()
	timed := func(sql string, args ...any) (time.Duration, int64) {
		var d []time.Duration
		var n int64
		for range 5 {
			t0 := time.Now()
			n = st.Number(sql, args...)
			d = append(d, time.Since(t0))
		}
		slices.Sort(d)
		return d[len(d)/2], n
	}
	bare, all := timed(`SELECT count(*) FROM package_versions pv JOIN packages p ON p.id = pv.package_id WHERE p.repo_id = $1`, repo)
	with, readable := timed(`SELECT count(*) FROM package_versions pv JOIN packages p ON p.id = pv.package_id
	                         WHERE p.repo_id = $1 AND row_readable(p.repo_id, p.name, pv.version, $2::jsonb)`, repo, string(filter))
	byPackage, readableByPackage := timed(`SELECT count(*) FROM package_versions pv JOIN packages p ON p.id = pv.package_id
	                                      WHERE p.repo_id = $1 AND p.id IN (SELECT readable_packages($2::jsonb))`, repo, string(filter))
	t.Logf("MEASURE the count of %d versions: %s without the filter, %s with row_readable per version (%d readable), %s with readable_packages (%d readable)",
		all, ms(bare), ms(with), readable, ms(byPackage), readableByPackage)

	median := func(token, path string) (time.Duration, int) {
		t.Helper()
		var d []time.Duration
		status := 0
		st.Do(r, "GET", path, token, nil)
		for range 7 {
			t0 := time.Now()
			a := st.Do(r, "GET", path, token, nil)
			d = append(d, time.Since(t0))
			status = a.Status
		}
		slices.Sort(d)
		return d[len(d)/2], status
	}
	paths := []struct{ what, path string }{
		{"list by name", "/api/v1/packages?repository=" + url.QueryEscape("it/npm-big") + "&limit=25"},
		{"list by update time (counts every version)", "/api/v1/packages?repository=" + url.QueryEscape("it/npm-big") + "&sort=-updatedAt&limit=25"},
		{"NuGet search, no query", "/api/nuget/it/nuget-big/v3/search?take=20"},
		{"NuGet search q=team", "/api/nuget/it/nuget-big/v3/search?q=team&take=20"},
	}
	for _, p := range paths {
		dw, sw := median(tokWhole, p.path)
		dn, sn := median(tokNarrow, p.path)
		t.Logf("MEASURE %s: whole reader %s (%d), narrowed reader %s (%d)", p.what, ms(dw), sw, ms(dn), sn)
	}
}

func ms(d time.Duration) string { return d.Round(100 * time.Microsecond).String() }
