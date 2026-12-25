package profile_test

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/ci/profile"
	"github.com/guided-traffic/quader/internal/ci/reason"
)

// R-CI-031, R-CI-034, Q-CI-88: every profile's fixture names its source, carries every required claim and resolves every role
// the profile names; the identity Quader reads of the fixture is the one the table promises. A new CI system adds one case.
func TestR_CI_031_EachProfileResolvesItsRolesFromItsFixture(t *testing.T) {
	want := map[string]claims.Identity{
		"gitlab": {
			TenantID: "3", RepositoryID: "1", RepositoryPath: "quader-oidc-validation/billing/invoice-api", Ref: "v1.4.0-rec.20261102t201310",
			RefType: "tag", RefProtected: "true", Environment: "production", RunID: "22", JobID: "43", ActorID: "1", ActorLogin: "jdoe",
			Event: "push",
		},
		"github": {
			TenantID: "65", RepositoryID: "74", RepositoryPath: "octo-org/octo-repo", Ref: "refs/heads/main", RefType: "branch",
			RefProtected: "true", Environment: "prod", RunID: "11", JobID: "29872831472", ActorID: "12", ActorLogin: "octocat", Event: "push",
		},
		"bitbucket": {
			TenantID: "{4b7d1c3e-5a2f-4e8b-9c1d-2f6a8b0e7d11}", RepositoryID: "{0e9c8b7a-6d5f-4e3d-a2c1-b0a9f8e7d6c5}", Ref: "main",
			RunID: "{a3e1c0b2-7d44-4f15-8e2a-91b0c6d5e4f3}", JobID: "{c1d2e3f4-a5b6-4c7d-8e9f-0a1b2c3d4e5f}",
		},
		"forgejo": {TenantID: "3", RepositoryID: "42", RepositoryPath: "acme/invoice-api", Ref: "refs/heads/main", RefType: "branch", RefProtected: "true", RunID: "118", ActorID: "7", ActorLogin: "jdoe", Event: "push"},
		"jenkins": {RepositoryID: "https://jenkins.example.com/job/acme/job/invoice-api/job/main/", RepositoryPath: "acme/invoice-api/main", Ref: "main", RunID: "123"},
		"circleci": {
			TenantID: "7f3d9a10-2b4c-4e5d-8f6a-1b2c3d4e5f60", RepositoryID: "2a3b4c5d-6e7f-4a8b-9c0d-1e2f3a4b5c6d", RepositoryPath: "github.com/acme/invoice-api", Ref: "refs/heads/main",
			RunID: "8e9f0a1b-2c3d-4e5f-9a6b-7c8d9e0f1a2b", JobID: "5b6c7d8e-9f0a-4b1c-8d2e-3f4a5b6c7d8e",
		},
		"buildkite": {
			TenantID: "0184990a-477b-4fa8-9968-496074483cec", RepositoryID: "0184990a-4782-42b5-afc1-16715b10b1b0", RepositoryPath: "super-duper-app", Ref: "main",
			RunID: "019583d7-3737-4e38-af67-f7cc356bd580", JobID: "0184990a-477b-4fa8-9968-496074483cee", Event: "ui",
		},
		"entra":      {TenantID: "72f988bf-86f1-41af-91ab-2d7cd011db47", RepositoryID: "5c6d7e8f-9a0b-4c1d-8e2f-3a4b5c6d7e8f"},
		"kubernetes": {TenantID: "ci", RepositoryID: "14ee3fa4-a7e2-420f-9f9a-dbc4507c3798", RepositoryPath: "system:serviceaccount:ci:publisher"},
	}
	all := profile.All()
	if len(all) != len(want) {
		t.Fatalf("%d profiles, %d expected identities: a new profile adds its case here", len(all), len(want))
	}
	for _, p := range all {
		t.Run("R-CI-031 "+p.ID, func(t *testing.T) {
			src := p.Fixture.Source
			if !strings.HasPrefix(src, "recorded ") && !strings.HasPrefix(src, "documented http") {
				t.Fatalf("source %q", src)
			}
			c := claims.Claims(p.Fixture.Claims)
			for _, name := range p.RequiredClaims {
				if _, ok := c.Normalized(name, nil); !ok {
					t.Errorf("the required claim %s is missing", name)
				}
			}
			got := p.Roles.Of(c)
			// The workflow and the commit are compared only where the expectation names them: their values are long.
			got.Workflow, got.SHA = "", ""
			if got != want[p.ID] {
				t.Fatalf("identity\n got %+v\nwant %+v", got, want[p.ID])
			}
			if _, has := c["jti"]; p.SingleUse && !has {
				t.Errorf("single use without a jti")
			}
		})
	}
}

// R-CI-031: a profile's hosts fill their issuer URL and find it again; the public hosts are public by construction.
func TestR_CI_031_TheHostsOfAProfile(t *testing.T) {
	gh, _ := profile.ByID(profile.KindGitHub)
	for _, c := range []struct{ host, value, issuer string }{
		{"github.com", "", "https://token.actions.githubusercontent.com"},
		{"enterprise-cloud", "octocorp", "https://token.actions.githubusercontent.com/octocorp"},
		{"ghe.com", "octocorp", "https://token.actions.octocorp.ghe.com"},
		{"enterprise-server", "github.example.com", "https://github.example.com/_services/token"},
	} {
		i := slices.IndexFunc(gh.Hosts, func(h profile.Host) bool { return h.ID == c.host })
		if i < 0 || gh.Hosts[i].Fill(c.value) != c.issuer {
			t.Fatalf("%s: %v", c.host, gh.Hosts)
		}
		h, v, ok := gh.HostOf(c.issuer)
		if !ok || h.ID != c.host || v != c.value {
			t.Errorf("%s: found %s %q %v", c.issuer, h.ID, v, ok)
		}
	}
	for issuer, public := range map[string]bool{
		"https://gitlab.com": true, "https://token.actions.githubusercontent.com": true, "https://agent.buildkite.com": true,
		"https://codeberg.org/api/actions": true, "https://gitlab.example.com": false, "https://token.actions.githubusercontent.com/octocorp": false,
		"https://api.bitbucket.org/2.0/workspaces/acme/pipelines-config/identity/oidc": false,
	} {
		if profile.PublicByConstruction(issuer) != public {
			t.Errorf("%s public %v", issuer, !public)
		}
	}
}

// R-CI-031, R-CI-032: a generic issuer evaluates with its recipe's roles and the role claims it names; the named kinds put
// their writes in the cases of the owner's D3 and D4.
func TestR_CI_032_TheCaseOfEachProfile(t *testing.T) {
	cases := map[string]claims.UnconfirmedCase{
		"gitlab": claims.Confirmed, "github": claims.Confirmed, "forgejo": claims.Confirmed,
		"bitbucket": claims.UnconfirmedBranch, "jenkins": claims.UnconfirmedBranch, "circleci": claims.UnconfirmedBranch,
		"buildkite": claims.UnconfirmedBranch, "entra": claims.UnconfirmedIdentity, "kubernetes": claims.UnconfirmedIdentity,
	}
	for _, p := range profile.All() {
		if got := p.Roles.Unconfirmed(); got != cases[p.ID] {
			t.Errorf("%s: %q, want %q", p.ID, got, cases[p.ID])
		}
	}
	k := profile.Of(profile.KindGeneric, "kubernetes", nil, nil, nil, nil)
	if k.Roles.Unconfirmed() != claims.UnconfirmedIdentity || len(k.Roles.Identity) != 2 {
		t.Fatalf("%+v", k.Roles)
	}
	named := profile.Of(profile.KindGeneric, "buildkite", claims.ClaimRef{"protected"}, claims.ClaimRef{"pipeline_id"}, claims.ClaimRef{"build_branch"}, nil)
	if named.Roles.Unconfirmed() != claims.Confirmed || named.Roles.TenantID.String() != "organization_id" {
		t.Fatalf("the administrator's protection claim decides: %+v", named.Roles)
	}
	if bare := profile.Of(profile.KindGeneric, "", nil, nil, nil, nil); bare.Roles.Unconfirmed() != claims.UnconfirmedUnnamed {
		t.Fatalf("a generic issuer without a recipe names nothing: %+v", bare.Roles)
	}
}

func node(t *testing.T, s string) claims.Node {
	t.Helper()
	var n claims.Node
	if err := json.Unmarshal([]byte(s), &n); err != nil {
		t.Fatal(err)
	}
	return n
}

// R-CI-032: on an issuer whose CI system confirms no protection, a write mapping pins the repository and the exact branch
// (Bitbucket, D3) or the identity (Kubernetes, D4) with equals in its top-level all, else 422 unconfirmed_write_unpinned;
// saved, it carries the note of its case. A read-only mapping needs neither and carries no note.
func TestR_CI_032_AWriteWhereTheCISystemAssertsNoProtection(t *testing.T) {
	bb, _ := profile.ByID(profile.KindBitbucket)
	k8s := profile.Of(profile.KindGeneric, "kubernetes", nil, nil, nil, nil)
	facts := func(p profile.Profile, public bool) claims.IssuerFacts {
		return claims.IssuerFacts{Kind: p.Kind, Roles: p.Roles, PublicIssuer: public, PinClaims: p.PinClaims, RequiredClaims: p.RequiredClaims}
	}
	write := claims.Spec{Inline: []claims.InlineGrant{{
		Repositories: []string{"web/npm-internal"}, Packages: &claims.PatternSet{Include: []string{"*"}},
		Actions: []claims.Action{claims.Read, claims.Deploy},
	}}}
	read := claims.Spec{Inline: []claims.InlineGrant{{
		Repositories: []string{"web/npm-internal"}, Packages: &claims.PatternSet{Include: []string{"*"}},
		Actions: []claims.Action{claims.Read},
	}}}
	const (
		wsOnly     = `{"all":[{"claim":"workspaceUuid","equals":"{w}"}]}`
		repoBranch = `{"all":[{"claim":"repositoryUuid","equals":"{r}"},{"claim":"branchName","equals":"main"}]}`
		repoIn     = `{"all":[{"claim":"repositoryUuid","equals":"{r}"},{"claim":"branchName","in":["main","dev"]}]}`
		branchFold = `{"all":[{"claim":"repositoryUuid","equals":"{r}"},{"claim":"branchName","equals":"main","ignoreCase":true}]}`
		nsOnly     = `{"all":[{"path":["kubernetes.io","namespace"],"equals":"ci"}]}`
		nsAndSA    = `{"all":[{"path":["kubernetes.io","namespace"],"equals":"ci"},{"path":["kubernetes.io","serviceaccount","uid"],"equals":"14ee3fa4"}]}`
	)
	for _, c := range []struct {
		name   string
		f      claims.IssuerFacts
		match  string
		grants claims.Spec
		want   reason.Reason
		note   claims.UnconfirmedCase
	}{
		{"Bitbucket: a write pinned on the workspace only", facts(bb, true), wsOnly, write, reason.UnconfirmedWriteUnpinned, ""},
		{"Bitbucket: a write on a list of branches", facts(bb, true), repoIn, write, reason.UnconfirmedWriteUnpinned, ""},
		{"Bitbucket: a write on a branch whose case is ignored", facts(bb, true), branchFold, write, reason.UnconfirmedWriteUnpinned, ""},
		{"Bitbucket: a write pinned on repository and branch", facts(bb, true), repoBranch, write, "", claims.UnconfirmedBranch},
		{"Bitbucket: a read on the workspace", facts(bb, true), wsOnly, read, "", claims.Confirmed},
		{"Kubernetes: a write pinned on the namespace only", facts(k8s, false), nsOnly, write, reason.UnconfirmedWriteUnpinned, ""},
		{"Kubernetes: a write pinned on namespace and service account", facts(k8s, false), nsAndSA, write, "", claims.UnconfirmedIdentity},
	} {
		t.Run("R-CI-032 "+c.name, func(t *testing.T) {
			in := claims.SaveInput{Name: "m", Match: node(t, c.match), Grants: c.grants}
			_, _, err := claims.Check(c.f, in, claims.DefaultLimits())
			if c.want != "" {
				var ce *claims.Error
				if err == nil || !errorAs(err, &ce) || ce.Reason != c.want || ce.Pointer != "/match" {
					t.Fatalf("err %v, want %s", err, c.want)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := claims.Unconfirmed(c.f, in); got != c.note {
				t.Fatalf("note %q, want %q", got, c.note)
			}
		})
	}
	t.Run("R-CI-032 allowUnprotectedRefs lifts nothing where no protection is asserted", func(t *testing.T) {
		in := claims.SaveInput{Name: "m", Match: node(t, wsOnly), Grants: write, Options: claims.Options{AllowUnprotectedRefs: true}}
		if _, _, err := claims.Check(facts(bb, true), in, claims.DefaultLimits()); err == nil {
			t.Fatal("saved")
		}
	})
}

func errorAs(err error, target **claims.Error) bool {
	return errors.As(err, target)
}
