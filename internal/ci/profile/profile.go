// Package profile is the table of CI systems (R-CI-031, R-CI-033, R-CI-034): per named issuer kind and per
// recipe of a generic issuer, which claims play which role, the issuer URLs of its hosts, the defaults of an
// issuer (pin and required claims, single use, tolerated audiences), the ref format, the snippet kind, the claim
// suggestions and the token the profile was checked against. A further CI system is one entry here, one fixture
// and its test, never a code path (CLAUDE.md "Tests stay runnable": a provider adds a constant).
//
// The package is data and pure functions; it imports only the claim engine, whose roles it fills.
package profile

import (
	"embed"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/guided-traffic/quader/internal/ci/claims"
)

// The named kinds (R-CI-001); every other CI system is KindGeneric with a recipe.
const (
	KindGitLab    = "gitlab"
	KindGitHub    = "github"
	KindBitbucket = "bitbucket"
	KindGeneric   = "generic"
)

// Kinds are the closed set of issuer kinds, in the order the issuer editor offers them.
func Kinds() []string { return []string{KindGitLab, KindGitHub, KindBitbucket, KindGeneric} }

// Ref formats: how the ref claim writes a branch.
const (
	// RefBare: the branch name alone (GitLab `main`, Bitbucket `main`).
	RefBare = "bare"
	// RefFull: the full Git ref (GitHub and Forgejo `refs/heads/main`).
	RefFull = "full"
)

// Host is one place the administrator can pick for an issuer: a fixed URL or a template with one parameter.
type Host struct {
	// ID names the host in the API and the screens' texts: "gitlab.com", "self-managed", "github.com", …
	ID string `json:"id"`
	// Template is the issuer URL; "{param}" stands where the administrator's value goes, none when it is fixed.
	Template string `json:"template"`
	// Param names the value Template takes ("host", "slug", "subdomain", "workspace", …), "" for a fixed URL.
	Param string `json:"param,omitempty"`
	// Public: the issuer of this host is public by construction, so public_issuer false is refused (R-CI-001).
	Public bool `json:"public,omitempty"`
}

// Fill returns the issuer URL of the host with the administrator's value.
func (h Host) Fill(value string) string {
	if h.Param == "" {
		return h.Template
	}
	return strings.ReplaceAll(h.Template, "{"+h.Param+"}", value)
}

// Suggestion is a claim the condition builder offers, with one line of help for a reader of the API.
type Suggestion struct {
	Claim string `json:"claim"`
	Help  string `json:"help"`
}

// Fixture is the token a profile was checked against: its claims and where they come from, either
// "recorded <date> on <system and version>" or "documented <url>" (Q-CI-88).
type Fixture struct {
	Source string         `json:"source"`
	Claims map[string]any `json:"claims"`
}

// Recorded reports whether the fixture was recorded from a real system rather than taken from its documentation.
func (f Fixture) Recorded() bool { return strings.HasPrefix(f.Source, "recorded ") }

// Profile is one CI system.
type Profile struct {
	// ID is the kind for a named kind, the recipe's name for a recipe of a generic issuer.
	ID string `json:"id"`
	// Kind is the issuer kind it makes: the named kind, or generic for a recipe.
	Kind  string       `json:"kind"`
	Title string       `json:"title"`
	Hosts []Host       `json:"hosts"`
	Roles claims.Roles `json:"roles"`
	// PinClaims are the immutable ID claims a pin may use; for a named kind also the bound of an issuer's
	// pin_claims (R-CI-001).
	PinClaims      []string `json:"pinClaims"`
	RequiredClaims []string `json:"requiredClaims"`
	// SingleUse is the default of single_use_subject_tokens: true only where a job requests a fresh token per use
	// and the token carries a jti (R-CI-018).
	SingleUse bool `json:"singleUseSubjectTokens"`
	// PublicIssuer is the default of public_issuer (R-CI-005).
	PublicIssuer bool `json:"publicIssuer"`
	// ToleratedAudiences are audiences that may stand beside Quader's own in aud (R-CI-031).
	ToleratedAudiences []string `json:"-"`
	// AudienceRequired marks a system whose tokens never name this server's URL in aud, so the defaults of
	// allowed_audiences (the base URL and npm:<host>) could never match and an issuer names its audiences (R-CI-034):
	// a v2.0 Entra access token's aud is always the client ID of the app registration it is for.
	AudienceRequired bool   `json:"audienceRequired"`
	RefFormat        string `json:"refFormat"`
	// Snippet is the snippet kind of R-CI-027 for this profile, "" for a recipe (its job side is a manual page).
	Snippet     string       `json:"snippet,omitempty"`
	Suggestions []Suggestion `json:"suggestions"`
	Fixture     Fixture      `json:"fixture"`
}

//go:embed fixtures/*.json
var fixtureFS embed.FS

func fixture(name string) Fixture {
	raw, err := fixtureFS.ReadFile("fixtures/" + name + ".json")
	if err != nil {
		panic("profile: fixture " + name + ": " + err.Error())
	}
	var f Fixture
	if err := json.Unmarshal(raw, &f); err != nil {
		panic("profile: fixture " + name + ": " + err.Error())
	}
	return f
}

func ref(path ...string) claims.ClaimRef { return claims.ClaimRef(path) }

func sugg(pairs ...string) []Suggestion {
	out := make([]Suggestion, 0, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, Suggestion{Claim: pairs[i], Help: pairs[i+1]})
	}
	return out
}

// registered builds the table once and holds every entry to its fixture: a profile whose roles do not resolve from its
// token is a programming error, found when the process starts (init) and by the package's tests.
var registered = sync.OnceValue(func() []Profile {
	all := []Profile{gitlab(), github(), bitbucket(), forgejo(), jenkins(), circleci(), buildkite(), entra(), kubernetes()}
	for _, p := range all {
		if err := p.check(); err != nil {
			panic(err)
		}
	}
	return all
})

func init() { registered() }

// All returns every profile: the named kinds first, then the recipes. The slice is a copy.
func All() []Profile { return slices.Clone(registered()) }

// Recipes returns the IDs of the recipes of a generic issuer.
func Recipes() []string {
	var out []string
	for _, p := range registered() {
		if p.Kind == KindGeneric {
			out = append(out, p.ID)
		}
	}
	return out
}

// ByID returns the profile of a named kind or of a recipe.
func ByID(id string) (Profile, bool) {
	for _, p := range registered() {
		if p.ID == id {
			return p, true
		}
	}
	return Profile{}, false
}

// Generic is the profile of a generic issuer made without a recipe: no role is known until the administrator names
// the claims, nothing is required beyond the registered claims, and the tokens are single use.
func Generic() Profile {
	return Profile{
		ID: KindGeneric, Kind: KindGeneric, Title: "Other CI system", PublicIssuer: true, SingleUse: true, RefFormat: RefBare,
		RequiredClaims: []string{"iss", "aud", "exp", "sub"},
	}
}

// Of returns the profile an issuer evaluates with (R-CI-031): the named kind's, or for a generic issuer its recipe's
// (Generic without one) with the role claims the administrator set in place of the recipe's.
func Of(kind, recipe string, protection, repository, refClaim, environment claims.ClaimRef) Profile {
	if kind != KindGeneric {
		p, _ := ByID(kind)
		return p
	}
	p := Generic()
	if r, ok := ByID(recipe); ok && r.Kind == KindGeneric {
		p = r
	}
	p.Roles.Protection, p.Roles.RepositoryID, p.Roles.Ref, p.Roles.Environment = protection, repository, refClaim, environment
	return p
}

// HostOf returns the host of the profile whose issuer URL the given URL is, and the parameter's value.
func (p Profile) HostOf(issuer string) (Host, string, bool) {
	for _, h := range p.Hosts {
		if h.Param == "" {
			if h.Template == issuer {
				return h, "", true
			}
			continue
		}
		pre, post, _ := strings.Cut(h.Template, "{"+h.Param+"}")
		if v, ok := strings.CutPrefix(issuer, pre); ok && strings.HasSuffix(v, post) {
			v = strings.TrimSuffix(v, post)
			if v != "" && !strings.ContainsAny(v, "/?#") {
				return h, v, true
			}
		}
	}
	return Host{}, "", false
}

// PublicByConstruction reports whether an issuer URL is a host anyone can obtain a token from (R-CI-001): the
// public hosts of every profile.
func PublicByConstruction(issuer string) bool {
	for _, p := range registered() {
		if h, _, ok := p.HostOf(issuer); ok && h.Public {
			return true
		}
	}
	return false
}

// check holds a profile to the rules every profile follows: its fixture resolves every role it names, carries every
// required claim, and a single-use profile's fixture has a jti.
func (p Profile) check() error {
	c := claims.Claims(p.Fixture.Claims)
	for _, name := range p.RequiredClaims {
		if _, ok := c.Normalized(name, nil); !ok {
			return fmt.Errorf("profile %s: the fixture lacks the required claim %s", p.ID, name)
		}
	}
	for _, r := range p.roleRefs() {
		if _, ok := r.Value(c); !ok {
			return fmt.Errorf("profile %s: the fixture does not resolve the role claim %s", p.ID, r)
		}
	}
	if aud, _ := c["aud"].(string); p.AudienceRequired && strings.HasPrefix(aud, "https://") {
		return fmt.Errorf("profile %s: its tokens never name this server's URL, but the fixture's aud is one", p.ID)
	}
	if _, ok := c["jti"]; p.SingleUse && !ok {
		return fmt.Errorf("profile %s: single use without a jti in the fixture", p.ID)
	}
	if p.PinClaims == nil || p.RequiredClaims == nil {
		return fmt.Errorf("profile %s: pin and required claims are lists, empty where there are none", p.ID)
	}
	if p.Fixture.Source == "" || (!p.Fixture.Recorded() && !strings.HasPrefix(p.Fixture.Source, "documented ")) {
		return fmt.Errorf("profile %s: the fixture names no source", p.ID)
	}
	return nil
}

// roleRefs are the references the profile names, each once.
func (p Profile) roleRefs() []claims.ClaimRef {
	r := p.Roles
	var out []claims.ClaimRef
	for _, x := range append([]claims.ClaimRef{
		r.TenantID, r.RepositoryID, r.RepositoryPath, r.Ref, r.RefType, r.Protection,
		r.Environment, r.RunID, r.JobID, r.ActorID, r.ActorLogin, r.Event, r.Workflow, r.SHA,
	}, r.Identity...) {
		if !x.IsZero() {
			out = append(out, x)
		}
	}
	return out
}
