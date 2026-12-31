//go:build integration

package vulnapi

import (
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/vuln/store"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_VULN_028_ThePackagePrefixReadsItsIndex: the prefix filter compares the folded prefix with package_fold (migration 00175,
// Q-HA-511) and reads vuln_finding_package_fold for it, as it read vuln_finding_package with the lower-cased prefix before: the
// statements of the scope, the list and the count, planned for their values (the plan a statement sent with its values gets), with
// enable_seqscan off, on 3,000 findings of which one matches. The rows are written by SQL and folded by the fill of `quader migrate`.
// On the same rows a claim over every name walks no further than the request's bound (Q-VULN-51170).
func TestR_VULN_028_ThePackagePrefixReadsItsIndex(t *testing.T) {
	st := testenv.NewStack(t, testenv.StackOptions{Name: "vulnprefix"})
	st.Repository("npm-local", "local", "npm", `{}`)
	st.Exec(`INSERT INTO vuln_finding (id, repo_id, ecosystem, package_name, version, advisory_id, kind, severity, severity_rank,
			fix_available, status, advisory_modified)
		SELECT gen_random_uuid(), r.id, 'npm', 'pkg-' || g, '1.0.0', 'GHSA-plan-0001', 'vulnerability', 'high', 4, false, 'needs_triage', now()
		  FROM generate_series(1, 3000) g, repositories r WHERE r.key = 'npm-local'`)
	st.FoldText()
	if got := st.Number(`SELECT count(*) FROM vuln_finding WHERE package_fold = $1`, store.PackageFold("pkg-2711")); got != 1 {
		t.Fatalf("the fill wrote package_fold of %d rows named pkg-2711", got)
	}
	st.Exec(`ANALYZE vuln_finding`)
	repos := "'" + st.Text(`SELECT array_agg(id)::text FROM repositories`) + "'::bigint[]"
	prefix := "'" + store.PackageFold("PKG-2711") + "'"
	args := map[string]string{
		"keys": repos, "whole": repos, "rows": "'{}'", "package_rows": "'{}'", "has_repos": "false", "repos": "'{}'", "formats": "'{}'",
		"withheld_rows": "'{}'", "withheld_packages": "'{}'",
		"packages": "'{}'", "nuget_packages": "'{}'", "package_prefix": prefix, "versions": "'{}'", "ecosystem": "''", "advisory": "''",
		"severities": "'{}'", "statuses": "'{}'", "kind": "''", "has_known_exploited": "false", "known_exploited": "false",
		"has_fix_available": "false", "fix_available": "false", "has_blocked": "false", "blocked": "false", "enabled_repos": "'{}'",
		"malicious_repos": "'{}'", "block_reason": "''", "has_from": "false", "detected_from": "''", "has_to": "false", "detected_to": "''",
		"ids": "'{}'", "q_like": "''", "q_trgm": "''", "q_found": "'{}'", "q_walk": "false", "q_pattern": "''", "q_ids": "'{}'", "q_ecosystems": "'{}'", "q_keys": "'{}'", "q_each": "false", "q_cve": "''", "with_upstream": "false", "sort": "'severity'", "descending": "true", "has_after": "false", "after_num": "0",
		"after_txt": "''", "after_id": "'00000000-0000-0000-0000-000000000000'", "max_rows": "51", "cap": "10001",
		"epss_on": "false", "epss_rows": "false", "has_epss_from": "false", "epss_from": "0",
	}
	for _, name := range []string{"VulnScopeCandidates", "VulnScopePackages", "VulnFindingsList", "VulnFindingsCount"} {
		t.Run("R-VULN-028 "+name+" reads vuln_finding_package_fold", func(t *testing.T) {
			st := st.For(t)
			st.Exec(`SET enable_seqscan = off`)
			defer st.Exec(`RESET enable_seqscan`)
			var plan []string
			st.Query(`EXPLAIN (COSTS OFF) `+testenv.QueryText(t, "vuln_api.sql", name, args), func(r pgx.Rows) error {
				var line string
				if err := r.Scan(&line); err != nil {
					return err
				}
				plan = append(plan, line)
				return nil
			})
			if text := strings.Join(plan, "\n"); !strings.Contains(text, "vuln_finding_package_fold") {
				t.Errorf("the plan does not read vuln_finding_package_fold:\n%s", text)
			}
		})
	}
	t.Run("R-VULN-019 the walk through a claim's names ends at the bound", func(t *testing.T) {
		st := st.For(t)
		for _, bound := range []int{5, 3001} {
			wantCut := bound < 3001
			sql := testenv.QueryText(t, "vuln_api.sql", "VulnRefusedPackages", map[string]string{
				"lows": "ARRAY['']::text[]", "highs": "ARRAY['zzz']::text[]", "names": "'{}'", "repos": "ARRAY[0]::bigint[]", "package_prefix": "''", "max_rows": strconv.Itoa(bound),
			})
			if read := st.RowsRead(sql)["vuln_finding"]; wantCut && read > float64(bound) {
				t.Errorf("bound %d: the statement read %v findings, want at most the bound", bound, read)
			}
			cut := false
			st.Query("SELECT coalesce(bool_or(x.cut), false) FROM ("+sql+") x", func(r pgx.Rows) error { return r.Scan(&cut) })
			if cut != wantCut {
				t.Errorf("bound %d: the walk says it was cut: %v, want %v", bound, cut, wantCut)
			}
		}
	})
}
