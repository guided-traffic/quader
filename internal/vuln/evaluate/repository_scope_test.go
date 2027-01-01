package evaluate

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/vuln"
)

// R-VULN-010, R-VULN-015, Q-VULN-75: the repository-level part of the scope rule, which the download path reads from the
// snapshot. A local repository with auto is undecided (the name decides) and counts as covered.
func TestR_VULN_015_RepositoryScopeIsDecidedFromTheSettingsAndTheUpstream(t *testing.T) {
	public := map[string][]string{"npm": {"registry.npmjs.org"}}
	for _, tc := range []struct {
		name    string
		class   repository.Class
		mode    vuln.MatchPublic
		host    string
		scope   Scope
		decided bool
	}{
		{"remote always", repository.Remote, vuln.MatchAlways, "mirror.internal", ScopeMatched, true},
		{"remote never", repository.Remote, vuln.MatchNever, "registry.npmjs.org", ScopeNotCovered, true},
		{"remote auto public", repository.Remote, vuln.MatchAuto, "registry.npmjs.org", ScopeMatched, true},
		{"remote auto not public", repository.Remote, vuln.MatchAuto, "mirror.internal", ScopeNotCovered, true},
		{"remote auto no host", repository.Remote, vuln.MatchAuto, "", ScopeNotCovered, true},
		{"local always", repository.Local, vuln.MatchAlways, "", ScopeMatched, true},
		{"local never", repository.Local, vuln.MatchNever, "", ScopeInternal, true},
		{"local auto", repository.Local, vuln.MatchAuto, "", ScopeMatched, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rv := repoView{Format: "npm", Class: tc.class, Settings: vuln.Settings{MatchPublicAdvisories: tc.mode}, UpstreamHost: tc.host}
			sc, decided := repositoryScope(public, rv)
			if sc != tc.scope || decided != tc.decided {
				t.Errorf("repositoryScope = %v, %v; want %v, %v", sc, decided, tc.scope, tc.decided)
			}
		})
	}
}

// A repository the evaluation does not apply to is covered: the answer never withholds less.
func TestR_VULN_015_RepositoryCoveredDefaultsToCovered(t *testing.T) {
	if !RepositoryCovered(nil, repository.Repository{Name: qr("x"), Format: "raw"}) {
		t.Error("a repository without the scanning is not covered")
	}
	if NameDecides(nil, repository.Repository{Name: qr("x"), Format: "raw"}) {
		t.Error("the claims decide by name in a repository without the scanning")
	}
}

// R-VULN-010: a repository of a format without an ecosystem is not covered, whatever its upstream or a claim says.
func TestR_VULN_010_ARepositoryWithoutTheScanningIsNotCovered(t *testing.T) {
	rule := ClaimRule{Claims: fakeClaims{"raw/x": {{Repository: "it/x", RepoID: 1, Scope: repository.ScopeGlobal}}}}
	for _, class := range []repository.Class{repository.Local, repository.Remote, repository.Virtual} {
		sc, by, err := ScopeOf(context.Background(), repository.Repository{Name: qr("x"), Class: class, Format: "raw"}, "x", false, rule, nil)
		if err != nil || sc != ScopeNotCovered || by != "" {
			t.Errorf("%s: scope %v by %q, %v; want not covered", class, sc, by, err)
		}
	}
}

// R-VULN-010, R-REPO-023: in a local repository with auto a claim makes internal the repository's own versions of the name; one a copy
// brought out of a remote is matched as in the remote. never and always decide without the mark.
func TestR_VULN_010_AClaimMakesOnlyTheRepositorysOwnVersionsInternal(t *testing.T) {
	const repo int64 = 7
	rule := ClaimRule{Claims: fakeClaims{"npm/ui": {{Repository: "it/npm-local", RepoID: repo, Scope: repository.ScopeMembers}}}}
	for _, tc := range []struct {
		mode        vuln.MatchPublic
		own, copied Scope
	}{
		{vuln.MatchAuto, ScopeInternal, ScopeMatched},
		{vuln.MatchNever, ScopeInternal, ScopeInternal},
		{vuln.MatchAlways, ScopeMatched, ScopeMatched},
	} {
		rv := repoView{ID: repo, Format: "npm", Class: repository.Local, Settings: vuln.Settings{Enabled: true, MatchPublicAdvisories: tc.mode}}
		for upstream, want := range map[bool]Scope{false: tc.own, true: tc.copied} {
			if got, _, err := (&Service{}).scopeOf(context.Background(), rv, "ui", upstream, rule); err != nil || got != want {
				t.Errorf("%s, upstream %v: scope %v, %v; want %v", tc.mode, upstream, got, err, want)
			}
		}
	}
}
