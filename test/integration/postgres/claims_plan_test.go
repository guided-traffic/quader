//go:build integration

package postgres

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/repository"
)

// exactClaimProbe is a read of one claim of a repository by the primary key, manualClaimsRead one of its manual claims by their index.
var (
	exactClaimProbe  = regexp.MustCompile(`namespace_claims_pkey[^\n]*\n\s*Index Cond: \(\(repo_id = [^\n]* AND \(pattern = `)
	manualClaimsRead = regexp.MustCompile(`(?: using|Bitmap Index Scan on) namespace_claims_manual `)
)

// TestR_REPO_023_AStatementThatAsksForOneNameReadsNoOtherAutomaticClaim plans the statements that ask which claims can cover one name
// (the vulnerability check of a stored file, Q-VULN-24480; the automatic claim of a first publish and of its replay, Q-REPO-69030) beside
// many automatic claims, as the generic plans the pool's connections keep: each takes the name's exact claim from the primary key and the
// manual claims from namespace_claims_manual, and none scans the table (Q-REPO-747). Data: ten repositories, each with 300 automatic and 3 manual claims
// of some 20 bytes, written by one statement; well under a second.
func TestR_REPO_023_AStatementThatAsksForOneNameReadsNoOtherAutomaticClaim(t *testing.T) {
	st := getStack(t)
	_, _, admin := migrated(t, st)
	ctx := context.Background()
	mustExec(t, admin, "SET search_path = quader, public")
	fixture := newM2Fixture(t, admin)
	for i := range 10 {
		fixture.repo("npm-"+strconv.Itoa(i), "npm", "local")
	}
	mustExec(t, admin, `INSERT INTO namespace_claims (repo_id, pattern, source, scope)
		SELECT r.id, 'pkg-' || i, 'auto', 'members' FROM repositories r, generate_series(1, 300) i WHERE r.format = 'npm'
		UNION ALL SELECT r.id, 'team-' || i || '-*', 'manual', 'members' FROM repositories r, generate_series(1, 3) i WHERE r.format = 'npm'`)
	mustExec(t, admin, "ANALYZE namespace_claims, repositories")

	for _, c := range []struct{ file, name string }{
		{"vuln_evaluate.sql.go", "VulnClaimHolders"},
		{"vuln_evaluate.sql.go", "VulnClaimHoldersForItem"},
		{"vuln_evaluate.sql.go", "VulnClaimedMatchesForItem"},
		{"claims.sql.go", "ListOtherClaimsOfName"},
	} {
		sql, ok := generatedStatements(t, "../../../internal/meta/postgres/q/"+c.file)[c.name]
		if !ok {
			t.Errorf("%s holds no statement %s", c.file, c.name)
			continue
		}
		plans, err := explain(ctx, admin, []string{sql})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if strings.Contains(plans[0], "Seq Scan on namespace_claims") || !exactClaimProbe.MatchString(plans[0]) || !manualClaimsRead.MatchString(plans[0]) {
			t.Errorf("%s does not read the exact claim by the primary key and the manual claims by their index alone:\n%s", c.name, plans[0])
		}
	}
}

// TestR_REPO_023_ClaimExactIsTheExactClaimOfAName holds claim_exact to the form a claim is stored in (repository.ClaimPattern): its
// answer is an exact claim of the name, with the backslash that every `\`, `*` and `?` of a name carries. Data: ten names.
func TestR_REPO_023_ClaimExactIsTheExactClaimOfAName(t *testing.T) {
	st := getStack(t)
	_, _, admin := migrated(t, st)
	mustExec(t, admin, "SET search_path = quader, public")
	for _, name := range []string{"left-pad", "@acme/pkg", `a\b`, "a*b", "a?b", `a\\b`, `a\*`, "**", `?*\`, "größe-包"} {
		got := scalar[string](t, admin, "SELECT claim_exact($1)", name)
		p, err := repository.ParseClaimPattern(got)
		if err != nil {
			t.Errorf("claim_exact(%q) = %q: %v", name, got, err)
			continue
		}
		if p.String() != got || !p.Match(name) || p.Match(name+"x") {
			t.Errorf("claim_exact(%q) = %q, which is not the exact claim of the name", name, got)
		}
	}
	if got := scalar[string](t, admin, "SELECT claim_exact('')"); got != "" {
		t.Errorf("claim_exact of no name is %q", got)
	}
}
