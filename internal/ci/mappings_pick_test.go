package ci

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/ci/profile"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
)

func pickProfile(t *testing.T, id string) profile.Profile {
	t.Helper()
	p, ok := profile.ByID(id)
	if !ok {
		t.Fatalf("no profile %s", id)
	}
	return p
}

// R-CI-038: a pick becomes top-level equals leaves on the claims each profile names: GitHub's full ref with ref_type and the
// protection for a write, GitLab's bare ref, Bitbucket's UUIDs without a protection claim, and the tenant alone without a
// repository. The condition passes the save rules of a write on its issuer, and its labels name the IDs.
func TestR_CI_038_APickBecomesThePinsOfTheProfile(t *testing.T) {
	repo := &PickedRepository{ID: "812734", Path: "acme/app"}
	cases := []struct {
		profile string
		pick    Pick
		want    string
	}{
		{
			"github",
			Pick{Repository: repo, Branch: "main", Environment: "production", Write: true},
			`{"all":[{"claim":"repository_id","equals":"812734"},{"claim":"ref","equals":"refs/heads/main"},{"claim":"ref_type","equals":"branch"},{"claim":"ref_protected","equals":true},{"claim":"environment","equals":"production"}]}`,
		},
		{
			"gitlab",
			Pick{Repository: &PickedRepository{ID: "4242", Path: "acme/app"}, Branch: "main", Write: true},
			`{"all":[{"claim":"project_id","equals":"4242"},{"claim":"ref","equals":"main"},{"claim":"ref_type","equals":"branch"},{"claim":"ref_protected","equals":true}]}`,
		},
		{
			"gitlab",
			Pick{Repository: &PickedRepository{ID: "4242", Path: "acme/app"}, Branch: "main"},
			`{"all":[{"claim":"project_id","equals":"4242"},{"claim":"ref","equals":"main"},{"claim":"ref_type","equals":"branch"}]}`,
		},
		{
			"bitbucket",
			Pick{Repository: &PickedRepository{ID: "{3b3a}", Path: "ws/app"}, Branch: "main", Write: true},
			`{"all":[{"claim":"repositoryUuid","equals":"{3b3a}"},{"claim":"branchName","equals":"main"}]}`,
		},
		{
			"forgejo",
			Pick{Repository: &PickedRepository{ID: "177", Path: "forgejo/forgejo"}, Branch: "refs/heads/forgejo", Write: true},
			`{"all":[{"claim":"repository_id","equals":"177"},{"claim":"ref","equals":"refs/heads/forgejo"},{"claim":"ref_type","equals":"branch"},{"claim":"ref_protected","equals":true}]}`,
		},
		{
			"github",
			Pick{Tenant: &PickedTenant{ID: "9001", Name: "acme"}},
			`{"all":[{"claim":"repository_owner_id","equals":"9001"}]}`,
		},
	}
	for _, c := range cases {
		p := pickProfile(t, c.profile)
		got, err := ConditionOfPick(p, c.pick)
		if err != nil {
			t.Fatalf("%s: %v", c.profile, err)
		}
		if raw, _ := json.Marshal(got.Match); string(raw) != c.want {
			t.Errorf("%s: %s\nwant %s", c.profile, raw, c.want)
		}
		id, text := c.pick.Tenant, ""
		if c.pick.Repository != nil {
			text = c.pick.Repository.Path
			if got.Labels[c.pick.Repository.ID] != text {
				t.Errorf("%s: labels %v", c.profile, got.Labels)
			}
		} else if got.Labels[id.ID] != id.Name {
			t.Errorf("%s: labels %v", c.profile, got.Labels)
		}
		if !c.pick.Write {
			continue
		}
		facts := claims.IssuerFacts{PublicIssuer: true, PinClaims: p.PinClaims, Roles: p.Roles}
		grants := claims.Spec{Inline: []claims.InlineGrant{{
			Repositories: []string{"web/npm"}, Packages: &claims.PatternSet{Include: []string{"@acme/*"}},
			Actions: []claims.Action{claims.Read, claims.Deploy},
		}}}
		if _, _, err := claims.Check(facts, claims.SaveInput{Name: "m", Match: got.Match, Grants: grants}, claims.DefaultLimits()); err != nil {
			t.Errorf("%s: the picked write mapping is refused: %v", c.profile, err)
		}
	}
}

// R-CI-038: a pick names a tenant or a repository, a branch or an environment only in a repository, and a role the CI system's
// tokens do not carry cannot be picked (Bitbucket and Forgejo carry no environment).
func TestR_CI_038_APickIsRefusedWhereItCannotBecomeAPin(t *testing.T) {
	repo := &PickedRepository{ID: "1", Path: "a/b"}
	for _, c := range []struct {
		profile string
		pick    Pick
		code    string
	}{
		{"github", Pick{}, errs.CodeValidation},
		{"github", Pick{Tenant: &PickedTenant{ID: "1", Name: "a"}, Branch: "main"}, errs.CodeValidation},
		{"github", Pick{Repository: &PickedRepository{ID: "", Path: "a/b"}}, errs.CodeValidation},
		{"github", Pick{Repository: repo, Branch: strings.Repeat("b", 257)}, errs.CodeValidation},
		{"bitbucket", Pick{Repository: repo, Environment: "production"}, errs.CodePickNotSupported},
		{"forgejo", Pick{Repository: repo, Environment: "production"}, errs.CodePickNotSupported},
		{"entra", Pick{Repository: repo, Branch: "main"}, errs.CodePickNotSupported},
	} {
		_, err := ConditionOfPick(pickProfile(t, c.profile), c.pick)
		if e, ok := errs.As(err); !ok || e.Code != c.code {
			t.Errorf("%s %+v: %v, want %s", c.profile, c.pick, err, c.code)
		}
	}
}

// R-CI-038: the picker's connection defaults to the one of the issuer's kind on the host that runs it, and an issuer names only a
// declared connection of its kind; a CI system without a picker names none (Q-CI-81).
func TestR_CI_038_TheBrowseProviderOfAnIssuer(t *testing.T) {
	providers := []config.CIProvider{
		{Name: "github", Kind: "github"},
		{Name: "ghe", Kind: "github", WebURL: "https://acme.ghe.com"},
		{Name: "gitlab-corp", Kind: "gitlab", WebURL: "https://gitlab.example.com"},
		{Name: "bitbucket", Kind: "bitbucket"},
		{Name: "codeberg", Kind: "forgejo", WebURL: "https://codeberg.org"},
	}
	for _, c := range []struct{ kind, recipe, issuer, want string }{
		{KindGitHub, "", "https://token.actions.githubusercontent.com", "github"},
		{KindGitHub, "", "https://token.actions.githubusercontent.com/acme-corp", "github"},
		{KindGitHub, "", "https://token.actions.acme.ghe.com", "ghe"},
		{KindGitHub, "", "https://ghes.example.com/_services/token", ""},
		{KindGitLab, "", "https://gitlab.example.com", "gitlab-corp"},
		{KindGitLab, "", "https://gitlab.com", ""},
		{KindBitbucket, "", "https://api.bitbucket.org/2.0/workspaces/acme/pipelines-config/identity/oidc", "bitbucket"},
		{KindGeneric, "forgejo", "https://codeberg.org/api/actions", "codeberg"},
		{KindGeneric, "jenkins", "https://jenkins.example.com/oidc", ""},
	} {
		if got := DefaultBrowseProvider(c.kind, c.recipe, c.issuer, providers); got != c.want {
			t.Errorf("%s %s: %q, want %q", c.kind, c.issuer, got, c.want)
		}
	}
	if f := browseProviderField("gitlab-corp", KindGitHub, "", providers); f == nil || f.Rule() != "browse_provider_invalid" {
		t.Errorf("a connection of another kind: %v", f)
	}
	if f := browseProviderField("nope", KindGitHub, "", providers); f == nil {
		t.Error("an undeclared connection is accepted")
	}
	if f := browseProviderField("github", KindGeneric, "entra", providers); f == nil {
		t.Error("an Entra issuer takes a picker")
	}
	if f := browseProviderField("ghe", KindGitHub, "", providers); f != nil {
		t.Errorf("a declared connection of the kind: %v", f)
	}
}

// R-CI-038, Q-CI-84: a mapping's labels are bounded: 16 entries, each value and text 1 to 256 characters.
func TestR_CI_038_LabelsAreBounded(t *testing.T) {
	ok := map[string]string{"812734": "acme/app"}
	if fe := labelFields(ok); len(fe) != 0 {
		t.Errorf("a label is refused: %v", fe)
	}
	many := map[string]string{}
	for i := range 17 {
		many[strings.Repeat("x", i+1)] = "t"
	}
	for _, l := range []map[string]string{many, {"": "t"}, {"k": ""}, {"k": strings.Repeat("t", 257)}} {
		if fe := labelFields(l); len(fe) != 1 || fe[0].Rule() != errs.FieldOutOfRange.String() {
			t.Errorf("%d labels: %v", len(l), fe)
		}
	}
}

// R-CI-038: an issuer's input takes the picker's connection by host when it names none, keeps "" as none, and refuses a connection
// of another CI system with the problem's own code: a GitLab issuer never browses at GitHub, a Forgejo recipe browses at Forgejo.
func TestR_CI_038_AnIssuerInputTakesItsBrowseProvider(t *testing.T) {
	lim := limits()
	lim.Providers = []config.CIProvider{{Name: "gitlab-corp", Kind: "gitlab", WebURL: "https://gitlab.example.com"}, {Name: "github", Kind: "github"}}
	in := IssuerInput{Name: "gitlab-main", Kind: KindGitLab, Issuer: "https://gitlab.example.com"}
	if is, fields := buildIssuer(in, lim); len(fields) > 0 || is.BrowseProvider != "gitlab-corp" {
		t.Fatalf("the default by host: %q %v", is.BrowseProvider, codes(fields))
	}
	none := ""
	in.BrowseProvider = &none
	if is, fields := buildIssuer(in, lim); len(fields) > 0 || is.BrowseProvider != "" {
		t.Fatalf("none: %q %v", is.BrowseProvider, codes(fields))
	}
	other := "github"
	in.BrowseProvider = &other
	_, fields := buildIssuer(in, lim)
	if !slices.Contains(codes(fields), "/browseProvider browse_provider_invalid") {
		t.Fatalf("a connection of another kind: %v", codes(fields))
	}
	if e, ok := errs.As(validationError(fields)); !ok || e.Code != errs.CodeBrowseProviderInvalid || e.Kind != errs.Invalid {
		t.Fatalf("the refusal's code: %v", validationError(fields))
	}
	lim.Providers = append(lim.Providers, config.CIProvider{Name: "codeberg", Kind: "forgejo", WebURL: "https://codeberg.org"})
	forgejo := IssuerInput{Name: "codeberg", Kind: KindGeneric, Recipe: "forgejo", Issuer: "https://codeberg.org/api/actions"}
	if is, fields := buildIssuer(forgejo, lim); len(fields) > 0 || is.BrowseProvider != "codeberg" {
		t.Fatalf("a Forgejo recipe's default: %q %v", is.BrowseProvider, codes(fields))
	}
	forgejo.BrowseProvider = &other
	if _, fields := buildIssuer(forgejo, lim); !slices.Contains(codes(fields), "/browseProvider browse_provider_invalid") {
		t.Fatalf("a Forgejo recipe with a GitHub connection: %v", codes(fields))
	}
	codeberg := "codeberg"
	in.BrowseProvider = &codeberg
	if _, fields := buildIssuer(in, lim); !slices.Contains(codes(fields), "/browseProvider browse_provider_invalid") {
		t.Fatalf("a GitLab issuer with a Forgejo connection: %v", codes(fields))
	}
}
