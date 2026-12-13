package ci

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/ci/profile"
	"github.com/guided-traffic/quader/internal/ci/reason"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
)

// The validation and the defaults of an issuer (R-CI-001, R-CI-002). The functions here are pure: the
// service calls them before it opens a transaction or contacts the issuer, and `quader migrate` calls the
// same ones for a declared issuer, so the API and the configuration agree on what an issuer is.

var issuerNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{1,63}$`)

// reservedIssuerName reports a name an issuer cannot take: a page of the CI settings beside an issuer's own, whose address would
// otherwise be the issuer's (R-CI-001).
func reservedIssuerName(name string) bool { return name == "new" || name == "provisioning" }

// maxDescription bounds the free text of an issuer.
const maxDescription = 1024

// genericMinimumClaims are the claims every generic issuer requires (R-CI-026).
func genericMinimumClaims() []string { return []string{"iss", "aud", "exp", "sub"} }

// maxClaimRef bounds a role claim of a generic issuer: the members of a path and the length of one member, as the
// condition grammar bounds a leaf's path (R-CI-010).
const maxClaimRef = 16

// presetOf is the profile whose values fill what an input leaves out (R-CI-031): the named kind's, the recipe's of a
// generic issuer, or the bare generic profile.
func presetOf(kind, recipe string) profile.Profile {
	if kind != KindGeneric {
		p, _ := profile.ByID(kind)
		return p
	}
	if p, ok := profile.ByID(recipe); ok && p.Kind == KindGeneric {
		return p
	}
	return profile.Generic()
}

// issuerLimits are the installation facts the defaults and bounds of an issuer come from.
type issuerLimits struct {
	// BaseURL is server.base_url; the default audiences are made from it.
	BaseURL string
	// TokenMaxTTL and TokenMinTTL are ci.token.max_ttl and ci.token.min_ttl, the bounds of max_ttl_seconds: a bound
	// below the floor would refuse every exchange of the issuer with ttl_below_minimum (R-CI-016, Q-CI-47). A zero
	// TokenMinTTL bounds at 1 s.
	TokenMaxTTL, TokenMinTTL time.Duration
	// Providers are ci.providers: an issuer's browse_provider names one of them (R-CI-038).
	Providers []config.CIProvider
}

// publicByConstruction reports whether an issuer URL is public by construction: anyone can obtain a
// token from it, so public_issuer false is refused (R-CI-001). The profiles name these hosts (gitlab.com,
// github.com, codeberg.org, Buildkite's shared issuer).
func publicByConstruction(issuer string) bool { return profile.PublicByConstruction(issuer) }

// defaultAudiences are the audiences of an issuer created without any (R-CI-001): the base URL and
// npm: followed by its host name as new URL(...).hostname yields it, without the port.
func defaultAudiences(baseURL string) ([]string, error) {
	u, err := url.Parse(baseURL)
	if err != nil || u.Hostname() == "" {
		return nil, fmt.Errorf("server.base_url %q has no host name", baseURL)
	}
	return []string{baseURL, "npm:" + u.Hostname()}, nil
}

func field(pointer, code, detail string) errs.FieldError {
	return errs.FieldError{Pointer: pointer, Code: code, Detail: detail}
}

// managementCodes are the codes of R-CI-002 that are the top-level code of a 422 when one field carries
// them; any other field error answers validation_failed with errors[].
func managementCodes() []string {
	return []string{
		string(reason.PinClaimNotImmutable), string(reason.PublicIssuerRequired), string(reason.BrowseProviderInvalid),
	}
}

// validationError builds the 422 of a list of field errors, in the shape of the rest of the management
// API (R-API-009, Q-CI-30): errors[] lists every violation with its pointer and code, and a rule that the
// specification names by its code (the codes of managementCodes) is also the problem's `code`; the
// first such violation decides it. Any other violation answers validation_failed.
func validationError(fields []errs.FieldError) error {
	if len(fields) == 0 {
		return nil
	}
	code, detail := errs.CodeValidation, fields[0].Detail
	if len(fields) > 1 {
		detail = fmt.Sprintf("%d fields are invalid.", len(fields))
	}
	for _, f := range fields {
		if slices.Contains(managementCodes(), f.Code) {
			code, detail = f.Code, f.Detail
			break
		}
	}
	return errs.E(errs.Invalid, code, detail, errs.WithFields(fields...))
}

// buildIssuer applies the defaults of R-CI-001 to an input and checks every rule of R-CI-001 and
// R-CI-002 that needs no database: the name, the closed kind and its recipe, the https URLs, the algorithms, the
// bounds, the pin claims, the public issuers and the role claims of a generic issuer (R-CI-031). A nil optional member
// takes its default from the kind's profile, so a PUT is a full replacement. The result has no ID, version or source.
func buildIssuer(in IssuerInput, lim issuerLimits) (Issuer, []errs.FieldError) {
	var fe []errs.FieldError
	is := Issuer{Name: in.Name, Kind: in.Kind, Issuer: in.Issuer, Description: in.Description}

	switch {
	case !issuerNamePattern.MatchString(in.Name):
		fe = append(fe, field("/name", "invalid_name", "The name matches ^[a-z0-9][a-z0-9._-]{1,63}$."))
	case reservedIssuerName(in.Name):
		fe = append(fe, field("/name", "invalid_name", "The names new and provisioning are reserved: they name pages of the CI settings."))
	}
	fe = append(fe, buildProfile(in, &is)...)
	if err := checkIssuerURL(in.Issuer); err != "" {
		fe = append(fe, field("/issuer", "invalid_issuer", err))
	}
	if utf8.RuneCountInString(in.Description) > maxDescription {
		fe = append(fe, field("/description", "invalid_description", fmt.Sprintf("The description has at most %d characters.", maxDescription)))
	}
	if v := derefStr(in.DiscoveryURL); v != "" {
		if !isHTTPS(v) {
			fe = append(fe, field("/discoveryUrl", "invalid_url", "The discovery URL is an https URL."))
		}
		is.DiscoveryURL = &v
	}
	if v := derefStr(in.JWKSURI); v != "" {
		if !isHTTPS(v) {
			fe = append(fe, field("/jwksUri", "invalid_url", "The key set URL is an https URL."))
		}
		is.JWKSURI = &v
	}

	fe = append(fe, buildPolicy(in, lim, &is)...)
	is.SingleUseSubjectTokens = pick(in.SingleUseSubjectTokens, presetOf(is.Kind, is.Recipe).SingleUse)

	if in.MaxTTLSeconds != nil {
		v := *in.MaxTTLSeconds
		floor := max(lim.TokenMinTTL, time.Second)
		if d := time.Duration(v) * time.Second; d < floor || d > lim.TokenMaxTTL {
			fe = append(fe, field("/maxTtlSeconds", "invalid_max_ttl",
				fmt.Sprintf("The bound is ci.token.min_ttl (%d) to ci.token.max_ttl (%d) seconds, or null.",
					int64(floor/time.Second), int64(lim.TokenMaxTTL/time.Second))))
		}
		is.MaxTTLSeconds = &v
	}
	if ref := derefStr(in.CABundleRef); ref != "" {
		if err := validBundleRef(ref); err != nil {
			fe = append(fe, field("/caBundleRef", "invalid_ca_bundle_ref", err.Error()))
		}
		is.CABundleRef = &ref
	}
	is.UseOutboundProxy = pick(in.UseOutboundProxy, false)
	is.AvailableToProjects = pick(in.AvailableToProjects, false)
	fe = append(fe, resolveBrowseProvider(in, &is, lim.Providers)...)
	is.Enabled = pick(in.Enabled, true)
	return is, fe
}

// buildProfile checks the kind and the recipe and fills the role claims and the tolerated audiences (R-CI-031): a
// named kind takes neither a recipe nor role claims, its profile fixes them; a generic issuer takes a known recipe or
// none, and a role claim left out is the recipe's.
func buildProfile(in IssuerInput, is *Issuer) []errs.FieldError {
	var fe []errs.FieldError
	refs := []struct {
		ptr string
		in  claims.ClaimRef
		out *claims.ClaimRef
		def func(claims.Roles) claims.ClaimRef
	}{
		{"/protectionClaim", in.ProtectionClaim, &is.ProtectionClaim, func(r claims.Roles) claims.ClaimRef { return r.Protection }},
		{"/repositoryClaim", in.RepositoryClaim, &is.RepositoryClaim, func(r claims.Roles) claims.ClaimRef { return r.RepositoryID }},
		{"/refClaim", in.RefClaim, &is.RefClaim, func(r claims.Roles) claims.ClaimRef { return r.Ref }},
		{"/environmentClaim", in.EnvironmentClaim, &is.EnvironmentClaim, func(r claims.Roles) claims.ClaimRef { return r.Environment }},
	}
	switch in.Kind {
	case KindGitLab, KindGitHub, KindBitbucket:
		if in.Recipe != "" {
			fe = append(fe, field("/recipe", "invalid_recipe", "Only a generic issuer takes a recipe; a named kind is its own profile."))
		}
		for _, r := range refs {
			if r.in != nil {
				fe = append(fe, field(r.ptr, "role_claim_fixed", "The profile of the kind fixes this claim; only a generic issuer names it."))
			}
		}
	case KindGeneric:
		if in.Recipe != "" && !slices.Contains(profile.Recipes(), in.Recipe) {
			fe = append(fe, field("/recipe", "invalid_recipe", fmt.Sprintf("The recipes are %s.", strings.Join(profile.Recipes(), ", "))))
		}
		is.Recipe = in.Recipe
		preset := presetOf(KindGeneric, in.Recipe).Roles
		for _, r := range refs {
			*r.out = r.def(preset)
			if r.in == nil {
				continue
			}
			*r.out = nil
			if len(r.in) > 0 {
				*r.out = slices.Clone(r.in)
			}
			if len(r.in) > maxClaimRef || slices.ContainsFunc(r.in, func(m string) bool { return m == "" || utf8.RuneCountInString(m) > 256 }) {
				fe = append(fe, field(r.ptr, "invalid_claims", "A claim path has 1 to 16 members of 1 to 256 characters."))
			}
		}
	default:
		fe = append(fe, field("/kind", "invalid_kind", "The kind is one of the literals gitlab, github, bitbucket and generic."))
	}
	if in.ToleratedAudiences == nil {
		is.ToleratedAudiences = slices.Clone(presetOf(in.Kind, in.Recipe).ToleratedAudiences)
	} else {
		is.ToleratedAudiences = dedupe(in.ToleratedAudiences)
		for _, g := range in.ToleratedAudiences {
			if g == "" || claims.GlobValid(g) != nil {
				fe = append(fe, field("/toleratedAudiences", "invalid_audiences", fmt.Sprintf("%q is not a glob of the condition syntax.", g)))
				break
			}
		}
	}
	return fe
}

// buildRequiredClaims fills the required claims from the input or the profile and returns the violations: no empty
// name, a generic issuer's minimum, and the fork claims the profile requires. The fork guard compares those (R-CI-012):
// one the profile requires stays required, so no configuration lets a token without it pass unclassified (Q-CI-109).
func buildRequiredClaims(in IssuerInput, preset profile.Profile, is *Issuer) []errs.FieldError {
	var fe []errs.FieldError
	if in.RequiredClaims == nil {
		is.RequiredClaims = slices.Clone(preset.RequiredClaims)
	} else {
		is.RequiredClaims = dedupe(in.RequiredClaims)
		if slices.Contains(in.RequiredClaims, "") {
			fe = append(fe, field("/requiredClaims", "invalid_claims", "A claim name is not empty."))
		}
	}
	for _, c := range preset.RequiredClaims {
		if slices.Contains(preset.Roles.Fork, c) && !slices.Contains(is.RequiredClaims, c) {
			fe = append(fe, field("/requiredClaims", "invalid_claims", "The issuer requires "+c+": the guard against a fork's pipeline compares it."))
			break
		}
	}
	if in.Kind == KindGeneric {
		for _, c := range genericMinimumClaims() {
			if !slices.Contains(is.RequiredClaims, c) {
				fe = append(fe, field("/requiredClaims", "invalid_claims", "A generic issuer requires at least iss, aud, exp and sub."))
				break
			}
		}
	}
	return fe
}

// buildPolicy applies the defaults and rules of the members that decide which tokens are accepted: the
// audiences, the algorithms, the typ values, the clock skew, the required claims, the public flag and the
// pin claims. It fills is and returns the violations.
func buildPolicy(in IssuerInput, lim issuerLimits, is *Issuer) []errs.FieldError {
	var fe []errs.FieldError
	switch {
	case in.AllowedAudiences == nil && presetOf(in.Kind, in.Recipe).AudienceRequired:
		fe = append(fe, field("/allowedAudiences", "audience_required",
			"Enter at least one audience. For Entra, the client ID of Quader's app registration; its tokens never name this server's address."))
	case in.AllowedAudiences == nil:
		auds, err := defaultAudiences(lim.BaseURL)
		if err != nil {
			fe = append(fe, field("/allowedAudiences", "required", "Name the audiences: server.base_url is not set, so there are no defaults."))
		}
		is.AllowedAudiences = auds
	case len(in.AllowedAudiences) == 0 || slices.Contains(in.AllowedAudiences, ""):
		fe = append(fe, field("/allowedAudiences", "invalid_audiences", "At least one audience, none of them empty."))
	default:
		is.AllowedAudiences = dedupe(in.AllowedAudiences)
	}
	is.ExclusiveAudience = pick(in.ExclusiveAudience, true)

	switch {
	case in.AllowedAlgorithms == nil:
		is.AllowedAlgorithms = []string{"RS256"}
	case len(in.AllowedAlgorithms) == 0:
		fe = append(fe, field("/allowedAlgorithms", "invalid_algorithms", "At least one algorithm."))
	default:
		for _, a := range in.AllowedAlgorithms {
			if !slices.Contains(config.CIAlgorithms(), a) {
				fe = append(fe, field("/allowedAlgorithms", "algorithm_not_allowed",
					fmt.Sprintf("%q is not accepted; the entries are %s, never none or an HMAC algorithm (RFC 8725).", a, strings.Join(config.CIAlgorithms(), ", "))))
				break
			}
		}
		is.AllowedAlgorithms = dedupe(in.AllowedAlgorithms)
	}
	switch {
	case in.AllowedTyp == nil:
		is.AllowedTyp = []string{"JWT"}
	case slices.Contains(in.AllowedTyp, ""):
		fe = append(fe, field("/allowedTyp", "invalid_typ", "A typ value is not empty."))
	default:
		is.AllowedTyp = dedupe(in.AllowedTyp)
	}
	is.AllowMissingTyp = pick(in.AllowMissingTyp, true)

	is.ClockSkewSeconds = 60
	if in.ClockSkewSeconds != nil {
		is.ClockSkewSeconds = *in.ClockSkewSeconds
		if is.ClockSkewSeconds < 0 || is.ClockSkewSeconds > 300 {
			fe = append(fe, field("/clockSkewSeconds", "invalid_clock_skew", "The clock skew is 0 to 300 seconds."))
		}
	}
	preset := presetOf(in.Kind, in.Recipe)
	fe = append(fe, buildRequiredClaims(in, preset, is)...)
	is.PublicIssuer = pick(in.PublicIssuer, preset.PublicIssuer)
	if !is.PublicIssuer && publicByConstruction(in.Issuer) {
		fe = append(fe, field("/publicIssuer", string(reason.PublicIssuerRequired),
			"This issuer URL is public by construction: anyone can obtain a token from it, so it is a public issuer."))
	}
	if in.PinClaims == nil {
		is.PinClaims = slices.Clone(preset.PinClaims)
	} else {
		is.PinClaims = dedupe(in.PinClaims)
	}
	switch {
	case in.Kind != KindGeneric:
		// A named kind pins on its immutable ID claims only (R-CI-001): a path or name claim would satisfy the pin rule
		// with the claims that rule exists to exclude.
		for _, c := range is.PinClaims {
			if !slices.Contains(preset.PinClaims, c) {
				fe = append(fe, field("/pinClaims", string(reason.PinClaimNotImmutable),
					fmt.Sprintf("%q is not an immutable ID claim; pin_claims names %s.", c, strings.Join(preset.PinClaims, ", "))))
				break
			}
		}
	case is.PublicIssuer && len(is.PinClaims) == 0:
		fe = append(fe, field("/pinClaims", "invalid_claims", "A public generic issuer names at least one pin claim (R-CI-026)."))
	case slices.Contains(is.PinClaims, ""):
		fe = append(fe, field("/pinClaims", "invalid_claims", "A claim name is not empty."))
	}
	if is.PinClaims == nil {
		is.PinClaims = []string{}
	}
	return fe
}

// checkIssuerURL returns the reason an issuer URL is refused, "" when it is an https URL. The URL is
// compared exactly with `iss` (R-CI-001), so it is stored as written: the check refuses what could never
// equal an `iss` or would smuggle a credential into a URL.
func checkIssuerURL(raw string) string {
	if !strings.HasPrefix(raw, "https://") {
		return "The issuer is an https URL."
	}
	u, err := url.Parse(raw)
	switch {
	case err != nil || u.Hostname() == "":
		return "The issuer is not a URL with a host name."
	case u.User != nil || u.Fragment != "" || u.RawQuery != "" || strings.ContainsAny(raw, " \t\r\n"):
		return "The issuer has no user information, query, fragment or white space."
	}
	return ""
}

func pick(p *bool, def bool) bool {
	if p == nil {
		return def
	}
	return *p
}

// dedupe returns the list without repeated entries, in order.
func dedupe(in []string) []string {
	out := make([]string, 0, len(in))
	for _, v := range in {
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}
