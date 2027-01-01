package ci

import (
	"errors"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/ci/reason"
	"github.com/guided-traffic/quader/internal/errs"
)

func limits() issuerLimits {
	return issuerLimits{BaseURL: "https://packages.example.com", TokenMaxTTL: time.Hour, TokenMinTTL: 30 * time.Second}
}

func base() IssuerInput {
	return IssuerInput{Name: "gitlab-main", Kind: KindGitLab, Issuer: "https://gitlab.example.com"}
}

func codes(fields []errs.FieldError) []string {
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		out = append(out, f.Pointer+" "+f.Rule())
	}
	return out
}

func TestR_CI_001_DefaultsAreFilledIn(t *testing.T) {
	is, fields := buildIssuer(base(), limits())
	if len(fields) > 0 {
		t.Fatalf("a minimal issuer is refused: %v", codes(fields))
	}
	if !slices.Equal(is.AllowedAudiences, []string{"https://packages.example.com", "npm:packages.example.com"}) {
		t.Errorf("default audiences = %v", is.AllowedAudiences)
	}
	if !is.ExclusiveAudience || !is.AllowMissingTyp || !is.PublicIssuer || !is.Enabled || is.SingleUseSubjectTokens || is.UseOutboundProxy {
		t.Errorf("flag defaults wrong: %+v", is)
	}
	if !slices.Equal(is.AllowedAlgorithms, []string{"RS256"}) || !slices.Equal(is.AllowedTyp, []string{"JWT"}) || is.ClockSkewSeconds != 60 {
		t.Errorf("algorithm, typ and skew defaults wrong: %v %v %d", is.AllowedAlgorithms, is.AllowedTyp, is.ClockSkewSeconds)
	}
	if !slices.Equal(is.PinClaims, []string{"project_id", "namespace_id", "job_project_id", "job_namespace_id"}) {
		t.Errorf("pin claims = %v", is.PinClaims)
	}
	if !slices.Contains(is.RequiredClaims, "project_id") || !slices.Contains(is.RequiredClaims, "jti") || len(is.RequiredClaims) != 19 {
		t.Errorf("required claims = %v", is.RequiredClaims)
	}
	if is.MaxTTLSeconds != nil || is.CABundleRef != nil || is.DiscoveryURL != nil || is.JWKSURI != nil {
		t.Errorf("optional members are not nil: %+v", is)
	}
}

func TestR_CI_001_TheDefaultAudiencesFollowTheBaseURLWithoutItsPort(t *testing.T) {
	l := limits()
	l.BaseURL = "https://packages.example.com:8443"
	is, fields := buildIssuer(base(), l)
	if len(fields) > 0 {
		t.Fatal(codes(fields))
	}
	want := []string{"https://packages.example.com:8443", "npm:packages.example.com"}
	if !slices.Equal(is.AllowedAudiences, want) {
		t.Errorf("audiences = %v, want %v", is.AllowedAudiences, want)
	}
	l.BaseURL = ""
	if _, fields := buildIssuer(base(), l); !slices.Contains(codes(fields), "/allowedAudiences required") {
		t.Errorf("a missing base URL without audiences is not refused: %v", codes(fields))
	}
	in := base()
	in.AllowedAudiences = []string{"https://other.example.com"}
	if is, fields := buildIssuer(in, l); len(fields) > 0 || len(is.AllowedAudiences) != 1 {
		t.Errorf("explicit audiences = %v %v", is.AllowedAudiences, codes(fields))
	}
}

func TestR_CI_001_RefusalsOfTheSettings(t *testing.T) {
	str := func(s string) *string { return &s }
	off, five := false, 301
	long := int64(7200)
	zero, belowFloor, wraps := int64(0), int64(29), int64(18446744374)
	for _, tc := range []struct {
		name string
		edit func(*IssuerInput)
		want string
	}{
		{"HS256 is no algorithm", func(in *IssuerInput) { in.AllowedAlgorithms = []string{"HS256"} }, "/allowedAlgorithms not_one_of"},
		{"none is no algorithm", func(in *IssuerInput) { in.AllowedAlgorithms = []string{"RS256", "none"} }, "/allowedAlgorithms not_one_of"},
		{"an empty algorithm list", func(in *IssuerInput) { in.AllowedAlgorithms = []string{} }, "/allowedAlgorithms required"},
		{"http issuer", func(in *IssuerInput) { in.Issuer = "http://gitlab.example.com" }, "/issuer https_required"},
		{"an issuer with a credential", func(in *IssuerInput) { in.Issuer = "https://user:pw@gitlab.example.com" }, "/issuer url_no_userinfo"},
		{"an issuer with a fragment", func(in *IssuerInput) { in.Issuer = "https://gitlab.example.com/#x" }, "/issuer url_no_userinfo"},
		{"an issuer of 2,049 bytes", func(in *IssuerInput) {
			in.Issuer = "https://gitlab.example.com/" + strings.Repeat("a", MaxIssuerBytes+1-len("https://gitlab.example.com/"))
		}, "/issuer out_of_range"},
		{"an http discovery URL", func(in *IssuerInput) { in.DiscoveryURL = str("http://gitlab.example.com/d") }, "/discoveryUrl https_required"},
		{"an http key URL", func(in *IssuerInput) { in.JWKSURI = str("http://gitlab.example.com/k") }, "/jwksUri https_required"},
		{"a discovery URL with a credential", func(in *IssuerInput) { in.DiscoveryURL = str(withUser("https://gitlab.example.com/d")) }, "/discoveryUrl url_no_userinfo"},
		{"a key URL with a credential", func(in *IssuerInput) { in.JWKSURI = str(withUser("https://gitlab.example.com/k?p=main")) }, "/jwksUri url_no_userinfo"},
		{"a path claim in pin_claims", func(in *IssuerInput) { in.PinClaims = []string{"project_path"} }, "/pinClaims pin_claim_not_immutable"},
		{"gitlab.com as a private issuer", func(in *IssuerInput) { in.Issuer = "https://gitlab.com"; in.PublicIssuer = &off }, "/publicIssuer public_issuer_required"},
		// R-CI-031: a named kind's profile fixes the recipe and the role claims; a generic issuer names a known recipe.
		{"a recipe on a named kind", func(in *IssuerInput) { in.Recipe = "jenkins" }, "/recipe not_for_kind"},
		{"a role claim on a named kind", func(in *IssuerInput) { in.ProtectionClaim = claims.ClaimRef{"protected"} }, "/protectionClaim fixed_value"},
		{"an unknown recipe", func(in *IssuerInput) { in.Kind, in.Recipe = KindGeneric, "drone" }, "/recipe not_one_of"},
		// R-CI-026: a public generic issuer pins on something, and requires at least iss, aud, exp and sub.
		{"R-CI-026 a public generic issuer without pin claims", func(in *IssuerInput) { in.Kind = KindGeneric }, "/pinClaims required"},
		{"R-CI-026 a generic issuer that does not require sub", func(in *IssuerInput) {
			in.Kind, in.Recipe, in.RequiredClaims = KindGeneric, "buildkite", []string{"iss", "aud", "exp"}
		}, "/requiredClaims must_include"},
		{"a role claim path with an empty member", func(in *IssuerInput) { in.Kind, in.RefClaim = KindGeneric, claims.ClaimRef{"a", ""} }, "/refClaim syntax"},
		// R-CI-031: a tolerated audience is a glob of the condition syntax.
		{"a tolerated audience that is no glob", func(in *IssuerInput) { in.ToleratedAudiences = []string{"a**"} }, "/toleratedAudiences pattern"},
		{"a display name as the kind", func(in *IssuerInput) { in.Kind = "GitHub" }, "/kind not_one_of"},
		{"an invalid name", func(in *IssuerInput) { in.Name = "Gitlab Main" }, "/name name"},
		{"the name of the page of a new issuer", func(in *IssuerInput) { in.Name = "new" }, "/name reserved"},
		{"the name of the page of the provisioning pipelines", func(in *IssuerInput) { in.Name = "provisioning" }, "/name reserved"},
		{"a clock skew above 300", func(in *IssuerInput) { in.ClockSkewSeconds = &five }, "/clockSkewSeconds out_of_range"},
		{"a max TTL above the ceiling", func(in *IssuerInput) { in.MaxTTLSeconds = &long }, "/maxTtlSeconds out_of_range"},
		{"a max TTL whose product with a second wraps into the bounds", func(in *IssuerInput) { in.MaxTTLSeconds = &wraps }, "/maxTtlSeconds out_of_range"},
		{"a max TTL of zero", func(in *IssuerInput) { in.MaxTTLSeconds = &zero }, "/maxTtlSeconds out_of_range"},
		// R-CI-016, Q-CI-47: a bound below ci.token.min_ttl would refuse every exchange of the issuer.
		{"a max TTL below ci.token.min_ttl", func(in *IssuerInput) { in.MaxTTLSeconds = &belowFloor }, "/maxTtlSeconds out_of_range"},
		{"a bundle variable outside the prefix", func(in *IssuerInput) { in.CABundleRef = str("env:GITLAB_CA") }, "/caBundleRef syntax"},
		{"a relative bundle path", func(in *IssuerInput) { in.CABundleRef = str("file:ca.crt") }, "/caBundleRef syntax"},
		{"an empty audience", func(in *IssuerInput) { in.AllowedAudiences = []string{""} }, "/allowedAudiences required"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := base()
			tc.edit(&in)
			_, fields := buildIssuer(in, limits())
			if !slices.Contains(codes(fields), tc.want) {
				t.Errorf("fields = %v, want %q", codes(fields), tc.want)
			}
		})
	}
	five = 300
	if _, fields := buildIssuer(IssuerInput{Name: "gitlab-main", Kind: KindGitLab, Issuer: "https://gitlab.example.com", ClockSkewSeconds: &five}, limits()); len(fields) > 0 {
		t.Errorf("a skew of 300 is refused: %v", codes(fields))
	}
	in := base()
	in.Issuer = "https://gitlab.example.com/" + strings.Repeat("a", MaxIssuerBytes-len("https://gitlab.example.com/"))
	if _, fields := buildIssuer(in, limits()); len(fields) != 0 {
		t.Errorf("an issuer of 2,048 bytes is refused: %v", codes(fields))
	}
	in = base()
	in.JWKSURI = str("https://gitlab.example.com/k?p=main")
	if _, fields := buildIssuer(in, limits()); len(fields) != 0 {
		t.Errorf("a key URL with a query is refused: %v", codes(fields))
	}
}

// withUser puts user information into the address.
func withUser(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		panic(err)
	}
	u.User = url.UserPassword("reader", "pw")
	return u.String()
}

func TestR_CI_001_AllowedPinClaimsAndBundles(t *testing.T) {
	ref := "file:/var/run/secrets/gitlab-ca/ca.crt"
	in := base()
	in.PinClaims = []string{"project_id"}
	in.CABundleRef = &ref
	is, fields := buildIssuer(in, limits())
	if len(fields) > 0 {
		t.Fatal(codes(fields))
	}
	if !slices.Equal(is.PinClaims, []string{"project_id"}) || is.CABundleRef == nil || *is.CABundleRef != ref {
		t.Errorf("pin claims %v, bundle %v", is.PinClaims, is.CABundleRef)
	}
}

func TestR_CI_002_AValidationErrorCarriesANamedRuleAsItsCode(t *testing.T) {
	err := validationError([]errs.FieldError{named("/pinClaims", reason.PinClaimNotImmutable, "x")})
	e, ok := errs.As(err)
	if !ok || e.Code != "pin_claim_not_immutable" || e.Status() != 422 || len(e.Fields) != 1 {
		t.Fatalf("one field with a management code: %+v", e)
	}
	err = validationError([]errs.FieldError{field("/kind", errs.ReasonUnknown, "x")})
	if e, _ := errs.As(err); e.Code != errs.CodeValidation || e.Status() != 422 {
		t.Errorf("a field code that is no management code: %+v", e)
	}
	err = validationError([]errs.FieldError{field("/name", errs.ReasonName, "y"), named("/pinClaims", reason.PinClaimNotImmutable, "x")})
	if e, _ := errs.As(err); e.Code != "pin_claim_not_immutable" || len(e.Fields) != 2 {
		t.Errorf("a named rule among several fields is the code, all stay in errors[]: %+v", e)
	}
	err = validationError([]errs.FieldError{field("/name", errs.ReasonName, "y"), field("/kind", errs.ReasonUnknown, "x")})
	if e, _ := errs.As(err); e.Code != errs.CodeValidation || !strings.Contains(e.Detail, "2 fields") {
		t.Errorf("several fields without a named rule: %+v", e)
	}
	if validationError(nil) != nil {
		t.Error("no fields is an error")
	}
}

func TestR_CI_002_TheEventOfAPutFollowsEnabled(t *testing.T) {
	on, off := Issuer{Enabled: true}, Issuer{Enabled: false}
	for _, tc := range []struct {
		before, after Issuer
		want          string
	}{
		{on, off, "ci.issuer.disabled"}, {off, on, "ci.issuer.enabled"}, {on, on, "ci.issuer.updated"}, {off, off, "ci.issuer.updated"},
	} {
		if got := replaceEvent(tc.before, tc.after); got != tc.want {
			t.Errorf("%v -> %v: %q, want %q", tc.before.Enabled, tc.after.Enabled, got, tc.want)
		}
	}
}

func TestR_CI_002_TheEventRecordsBeforeAfterAndTheJournalEntry(t *testing.T) {
	before := Issuer{ID: "i-1", Name: "gitlab-main", Issuer: "https://gitlab.example.com", Enabled: true, Version: 1, Source: SourceAPI}
	after := before
	after.Enabled, after.Version = false, 2
	ev := issuerEvent("ci.issuer.disabled", authActor(), &before, &after, false, 0)
	if ev.Journal == nil || !strings.Contains(string(ev.Journal), `"before"`) || strings.Contains(string(ev.Journal), `"after"`) {
		t.Errorf("a disable journals the record before the change: %s", ev.Journal)
	}
	if !strings.Contains(string(ev.Details), `"before"`) || !strings.Contains(string(ev.Details), `"after"`) {
		t.Errorf("the event shows both records: %s", ev.Details)
	}
	up := issuerEvent("ci.issuer.updated", authActor(), &before, &after, false, 0)
	if !strings.Contains(string(up.Journal), `"after"`) {
		t.Errorf("an update journals before and after: %s", up.Journal)
	}
	created := issuerEvent("ci.issuer.created", authActor(), nil, &after, false, 0)
	if created.Journal != nil {
		t.Errorf("a create is not journaled: %s", created.Journal)
	}
	del := issuerEvent("ci.issuer.deleted", authActor(), &before, nil, true, 3)
	if !strings.Contains(string(del.Details), `"cascade":true`) || !strings.Contains(string(del.Details), `"mappingsDeleted":3`) || del.Journal == nil {
		t.Errorf("delete event: %s / %s", del.Details, del.Journal)
	}
	if strings.Contains(string(ev.Details), "caBundleRef\":\"file") {
		t.Error("unexpected bundle content")
	}
}

func TestR_CI_001_SameSettingsIgnoresVersionAndTimes(t *testing.T) {
	a, fields := buildIssuer(base(), limits())
	if len(fields) > 0 {
		t.Fatal(codes(fields))
	}
	b := a
	b.Version, b.MappingsVersion, b.MappingCount = 7, 3, 12
	if !sameSettings(a, b) {
		t.Error("versions and counts are settings")
	}
	b.Description = "changed"
	if sameSettings(a, b) {
		t.Error("a changed description is not the same")
	}
}

func TestFlightSharesOneCall(t *testing.T) {
	var f flight[int]
	release := make(chan struct{})
	started := make(chan struct{})
	calls := 0
	done := make(chan int, 3)
	run := func() {
		v, _, err := f.do("k", func() (int, error) {
			calls++
			close(started)
			<-release
			return 42, nil
		})
		if err != nil {
			t.Error(err)
		}
		done <- v
	}
	go run()
	<-started
	go run()
	go run()
	time.Sleep(50 * time.Millisecond)
	close(release)
	for range 3 {
		if v := <-done; v != 42 {
			t.Errorf("value %d", v)
		}
	}
	if calls != 1 {
		t.Errorf("the function ran %d times", calls)
	}
	// A finished call leaves nothing behind.
	if _, shared, _ := f.do("k", func() (int, error) { return 1, errors.New("x") }); shared {
		t.Error("a later call joined a finished one")
	}
}

// R-CI-001, Q-CI-48: quader migrate refuses a declared name whose issuer URL or kind changes, naming both values and
// the remedy; the integration test TestR_CI_001_ADeclaredIssuerKeepsItsIssuerURL runs it through the command.
func TestR_CI_001_ADeclaredNameKeepsItsIdentity(t *testing.T) {
	before := Issuer{Name: "gitlab-main", Kind: KindGitLab, Issuer: "https://gitlab.example.com"}
	if err := sameIdentity(before, before); err != nil {
		t.Fatal(err)
	}
	moved, kind := before, before
	moved.Issuer, kind.Kind = "https://gitlab.other.example.com", KindGitHub
	for _, c := range []struct {
		next Issuer
		want []string
	}{
		{moved, []string{"https://gitlab.example.com", "https://gitlab.other.example.com", "new name"}},
		{kind, []string{KindGitLab, KindGitHub, "new name"}},
	} {
		err := sameIdentity(before, c.next)
		for _, w := range c.want {
			if err == nil || !strings.Contains(err.Error(), w) {
				t.Errorf("%v does not name %q", err, w)
			}
		}
	}
}

// R-CI-031, R-CI-025, R-CI-033, R-CI-034: an issuer left at its defaults takes them from its kind's profile, or a generic
// issuer from its recipe; the role claims a named kind's profile fixes stay unset on the issuer.
func TestR_CI_031_AnIssuerTakesItsProfilesDefaults(t *testing.T) {
	build := func(in IssuerInput) Issuer {
		t.Helper()
		is, fields := buildIssuer(in, limits())
		if len(fields) > 0 {
			t.Fatal(codes(fields))
		}
		return is
	}
	gh := build(IssuerInput{Name: "gh", Kind: KindGitHub, Issuer: "https://token.actions.githubusercontent.com"})
	if !gh.SingleUseSubjectTokens || !gh.PublicIssuer || !slices.Equal(gh.PinClaims, []string{"repository_id", "repository_owner_id", "enterprise_id"}) ||
		gh.ProtectionClaim != nil || gh.Profile().Roles.Protection.String() != "ref_protected" {
		t.Errorf("github: %+v", gh)
	}
	bb := build(IssuerInput{Name: "bb", Kind: KindBitbucket, Issuer: "https://api.bitbucket.org/2.0/workspaces/acme/pipelines-config/identity/oidc"})
	if bb.SingleUseSubjectTokens || !bb.ExclusiveAudience || !slices.Equal(bb.ToleratedAudiences, []string{"ari:cloud:bitbucket::workspace/*"}) ||
		bb.Profile().Roles.Unconfirmed() != claims.UnconfirmedBranch {
		t.Errorf("bitbucket: %+v", bb)
	}
	off := false
	k8s := build(IssuerInput{Name: "k8s", Kind: KindGeneric, Recipe: "kubernetes", Issuer: "https://kubernetes.default.svc.cluster.local", PublicIssuer: &off})
	if k8s.Recipe != "kubernetes" || k8s.RepositoryClaim.String() != "kubernetes.io.serviceaccount.uid" || k8s.ProtectionClaim != nil ||
		k8s.SingleUseSubjectTokens || k8s.Profile().Roles.Unconfirmed() != claims.UnconfirmedIdentity {
		t.Errorf("kubernetes: %+v", k8s)
	}
	fj := build(IssuerInput{Name: "fj", Kind: KindGeneric, Recipe: "forgejo", Issuer: "https://forgejo.example.com/api/actions", ProtectionClaim: claims.ClaimRef{}})
	if fj.ProtectionClaim != nil || fj.Profile().Roles.Unconfirmed() != claims.UnconfirmedBranch {
		t.Errorf("an empty protection claim names none: %+v", fj.ProtectionClaim)
	}
}

// TestR_CI_034_AnEntraIssuerNamesItsAudience: a v2.0 Entra access token's aud is always the client ID of the app registration it
// is for, never this server's URL, so an issuer of the Entra recipe without allowed_audiences is refused instead of taking the
// base URL that no token would carry; with the client ID it is created and the fixture's token is of that audience.
func TestR_CI_034_AnEntraIssuerNamesItsAudience(t *testing.T) {
	in := IssuerInput{Name: "ado", Kind: KindGeneric, Recipe: "entra", Issuer: "https://login.microsoftonline.com/72f988bf-86f1-41af-91ab-2d7cd011db47/v2.0"}
	if _, fields := buildIssuer(in, limits()); !slices.Contains(codes(fields), "/allowedAudiences required") {
		t.Fatalf("without audiences: %v", codes(fields))
	}
	in.AllowedAudiences = []string{"8a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d"}
	is, fields := buildIssuer(in, limits())
	if len(fields) > 0 {
		t.Fatal(codes(fields))
	}
	if aud, _ := is.Profile().Fixture.Claims["aud"].(string); !slices.Contains(is.AllowedAudiences, aud) {
		t.Errorf("the fixture's aud %v is not among %v", aud, is.AllowedAudiences)
	}
}
