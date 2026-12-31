package config

import (
	"fmt"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

// CI is the ci section (R-CI-001, R-CI-003, R-CI-007, R-CI-009, R-CI-016, R-CI-018, R-CI-020,
// R-CI-021, R-CI-031): the CI OIDC federation's limits, lifetimes, retention and the issuers
// the configuration declares. The defaults are the specification's (proposed). The behaviour is
// docs/developer/ci-federation.md's.
type CI struct {
	SigningKeys CISigningKeys `yaml:"signing_keys"`
	Exchange    CIExchange    `yaml:"exchange"`
	Mappings    CIMappings    `yaml:"mappings"`
	Token       CIToken       `yaml:"token"`
	Replay      CIReplay      `yaml:"replay"`
	Issuances   CIIssuances   `yaml:"issuances"`

	Issuers []CIIssuer `yaml:"issuers" default:"[]" doc:"CI issuers declared here (R-CI-001, Q-CI-16): quader migrate applies them by name with source configuration, in one transaction, and disables the configuration issuers no longer listed; the API and the UI show them read-only. Each entry carries the fields of the issuer API in snake_case with the same validation and defaults; name, kind and issuer are required."`

	Providers []CIProvider `yaml:"providers" default:"[]" doc:"Provider connections (R-CI-037, Q-CI-80): an app registration per provider instance, so users connect their account there to pick pipelines (R-AUTH-047). quader migrate applies them by name; one no longer listed is deleted with the accounts users connected at it. Declared here only: the API and the UI show them read-only."`
}

// CIProvider is one entry of ci.providers (R-CI-037): an app registered at a provider instance. The client secret is a file mounted
// into the api pods only; it never reaches PostgreSQL. Without client_id the users of the connection paste a token instead (always
// for forgejo, whose OAuth has no scopes).
type CIProvider struct {
	Name             string `yaml:"name" json:"name" doc:"The connection's handle in the API, the audit trail and the callback URL /auth/connect/<name>/callback: ^[a-z0-9][a-z0-9._-]{1,63}$, unique; required."`
	Kind             string `yaml:"kind" json:"kind" doc:"github, gitlab, bitbucket or forgejo; required."`
	WebURL           string `yaml:"web_url" json:"web_url,omitempty" doc:"The provider's web address, https: where users sign in. Default per kind: https://github.com, https://gitlab.com, https://bitbucket.org; required for forgejo."`
	APIURL           string `yaml:"api_url" json:"api_url,omitempty" doc:"The provider's API, https. Default per kind: https://api.github.com (an Enterprise Server: <web_url>/api/v3), <web_url>/api/v4, https://api.bitbucket.org/2.0, <web_url>/api/v1."`
	ClientID         string `yaml:"client_id" json:"client_id,omitempty" doc:"The client ID of the app registered at the provider (a GitHub App, a GitLab application, a Bitbucket OAuth consumer). Empty: users paste a token. Never set for forgejo."`
	ClientSecretFile string `yaml:"client_secret_file" json:"-" secret:"file" doc:"File with the app's client secret, mounted into the api pods only; required with client_id."`
	CABundleRef      string `yaml:"ca_bundle_ref" json:"ca_bundle_ref,omitempty" doc:"A PEM bundle for a provider behind a private CA, beside the system roots: file:/path; never key material."`
	UseOutboundProxy bool   `yaml:"use_outbound_proxy" json:"use_outbound_proxy,omitempty" doc:"Default false: call the provider through the installation's outbound proxy."`
}

// CI provider kinds (R-CI-037).
const (
	CIProviderGitHub    = "github"
	CIProviderGitLab    = "gitlab"
	CIProviderBitbucket = "bitbucket"
	CIProviderForgejo   = "forgejo"
)

// EffectiveWebURL is web_url, or the kind's public host when it is empty.
func (p CIProvider) EffectiveWebURL() string {
	if p.WebURL != "" {
		return strings.TrimSuffix(p.WebURL, "/")
	}
	switch p.Kind {
	case CIProviderGitHub:
		return "https://github.com"
	case CIProviderGitLab:
		return "https://gitlab.com"
	case CIProviderBitbucket:
		return "https://bitbucket.org"
	}
	return ""
}

// EffectiveAPIURL is api_url, or the kind's API next to the web address when it is empty.
func (p CIProvider) EffectiveAPIURL() string {
	if p.APIURL != "" {
		return strings.TrimSuffix(p.APIURL, "/")
	}
	web := p.EffectiveWebURL()
	switch p.Kind {
	case CIProviderGitHub:
		if web == "https://github.com" {
			return "https://api.github.com"
		}
		return web + "/api/v3"
	case CIProviderGitLab:
		return web + "/api/v4"
	case CIProviderBitbucket:
		return "https://api.bitbucket.org/2.0"
	case CIProviderForgejo:
		return web + "/api/v1"
	}
	return ""
}

// CISigningKeys are the discovery and key-set settings of R-CI-003.
type CISigningKeys struct {
	DefaultRefreshInterval    time.Duration `yaml:"default_refresh_interval" default:"1h" validate:"min=1m,max=168h" doc:"Next refresh of a key set whose response carries no Cache-Control max-age."`
	MinRefreshInterval        time.Duration `yaml:"min_refresh_interval" default:"5m" validate:"min=10s,max=24h" doc:"Lower clamp of the refresh interval; also the retry delay after a failed fetch."`
	MaxRefreshInterval        time.Duration `yaml:"max_refresh_interval" default:"24h" validate:"min=1m,max=168h" doc:"Upper clamp of the refresh interval."`
	UnknownKIDRefreshInterval time.Duration `yaml:"unknown_kid_refresh_interval" default:"60s" validate:"min=1s,max=1h" doc:"At most one on-demand fetch per issuer and replica for a token whose kid is unknown (R-CI-003)."`
	MaxStale                  time.Duration `yaml:"max_stale" default:"24h" validate:"min=1m,max=720h" doc:"Age of the stored key set after which exchanges answer 503 signing_keys_unavailable."`
	FetchTimeout              time.Duration `yaml:"fetch_timeout" default:"5s" validate:"min=1s,max=60s" doc:"Timeout of one discovery or key request."`
	MaxResponseBytes          int           `yaml:"max_response_bytes" default:"1048576" validate:"min=4096,max=16777216" doc:"Largest discovery or key response read."`
	CacheSafetyTTL            time.Duration `yaml:"cache_safety_ttl" default:"10m" validate:"min=10s,max=24h" doc:"SafetyTTL of the in-process copy of the key sets (R-ARCH-018)."`
}

// CIExchange configures the token exchange (R-CI-007, R-CI-008, R-CI-021).
type CIExchange struct {
	Enabled              bool        `yaml:"enabled" default:"true" doc:"false answers every exchange with 404 and registers no limiter state."`
	ExposeReason         bool        `yaml:"expose_reason" default:"true" doc:"false leaves the reason member out of the 400 answers; logs and audit keep it (R-CI-008)."`
	MaxBodyBytes         int         `yaml:"max_body_bytes" default:"65536" validate:"min=1024,max=1048576" doc:"Largest request body of the exchange."`
	MaxSubjectTokenBytes int         `yaml:"max_subject_token_bytes" default:"16384" validate:"min=512,max=65536" doc:"Largest subject token (R-CI-004 step 1)."`
	RateLimit            CIRateLimit `yaml:"rate_limit"`
}

// CIRateLimit holds the two cluster-wide limiters of the exchange (R-CI-021, Q-CI-14).
type CIRateLimit struct {
	PerClientIPPerMinute int      `yaml:"per_client_ip_per_minute" default:"600" validate:"min=1" doc:"Limiter ci_exchange_address: requests per client address (an IPv6 address as its /64) and minute, cluster-wide."`
	PerClientIPBurst     int      `yaml:"per_client_ip_burst" default:"100" validate:"min=1" doc:"Burst of the per-address limiter."`
	PerSubjectPerMinute  int      `yaml:"per_subject_per_minute" default:"300" validate:"min=1" doc:"Limiter ci_exchange_subject: exchanges per CI issuer and subject (the first pin claim, usually project_id) and minute, cluster-wide."`
	PerSubjectBurst      int      `yaml:"per_subject_burst" default:"100" validate:"min=1" doc:"Burst of the per-subject limiter."`
	ExemptCIDRs          []string `yaml:"exempt_cidrs" default:"[]" doc:"Client addresses or CIDRs that skip the per-address limiter, for example a runner network behind NAT. They stay bounded by server.max_in_flight and the per-subject limiter."`
}

// CIMappings bounds the identity mappings (R-CI-009).
type CIMappings struct {
	MaxPerIssuer   int           `yaml:"max_per_issuer" default:"1000" validate:"min=1,max=100000" doc:"Most mappings of one CI issuer."`
	MaxPerProject  int           `yaml:"max_per_project" default:"100" validate:"min=1,max=100000" doc:"Most mappings of one project's tier on one CI issuer, at most max_per_issuer: no project fills the issuer's limit alone (Q-CI-49)."`
	CacheSafetyTTL time.Duration `yaml:"cache_safety_ttl" default:"10m" validate:"min=10s,max=24h" doc:"SafetyTTL of the in-process copy of the issuers and their mappings (R-ARCH-018)."`
}

// CIToken sets the lifetime of CI tokens (R-CI-016).
type CIToken struct {
	DefaultTTL time.Duration `yaml:"default_ttl" default:"15m" validate:"min=30s,max=6h" doc:"Lifetime of a CI token when the request names none."`
	MaxTTL     time.Duration `yaml:"max_ttl" default:"1h" validate:"min=30s,max=6h" doc:"Upper bound of every CI token; at most auth.tokens.cit.max_ttl (R-CI-016)."`
	MinTTL     time.Duration `yaml:"min_ttl" default:"30s" validate:"min=1s,max=1h" doc:"Shortest lifetime worth issuing; a subject token with less left answers subject_token_expires_too_soon."`
}

// CIMaxClockSkewSeconds is the largest clock skew a CI issuer can have (R-CI-001), as the CHECK of ci_issuers.clock_skew.
// ci-replay-cleanup keeps the record of a used subject token that long past its exp (R-CI-018, Q-CI-250).
const CIMaxClockSkewSeconds = 300

// CIReplay configures the replay set of subject tokens (R-CI-018).
type CIReplay struct {
	RetentionAfterExpiry time.Duration `yaml:"retention_after_expiry" default:"15m" validate:"min=1m,max=168h" doc:"How long a recorded jti is kept after the subject token's exp plus the largest clock skew an issuer can have (5m); at least 1m, so a replica whose clock lags the database's by less than that never accepts a single-use subject token whose row ci-replay-cleanup deleted (Q-CI-51)."`
	WarnAfterExchanges   int           `yaml:"warn_after_exchanges" default:"10" validate:"min=1" doc:"From this exchange count of one subject token on, every further exchange of an issuer without single use records ci.exchange.repeated."`
}

// CIIssuances configures the retention of the issuance records (R-CI-020).
type CIIssuances struct {
	Retention time.Duration `yaml:"retention" default:"8760h" validate:"min=24h,max=87600h" doc:"Issuance records whose token expired longer ago than this are deleted by the task ci-issuance-retention. Go durations have no day unit."`
}

// CIIssuer is one entry of ci.issuers (R-CI-001, Q-CI-16): the issuer fields of the API in snake_case.
// An element of a list is decoded as it is written, so a key left out is the zero value and the
// pointer fields tell "false" and "0" from "not set"; the defaults of R-CI-001 are applied by quader
// migrate when it stores the issuer.
type CIIssuer struct {
	Name                   string   `yaml:"name" json:"name" doc:"The issuer's handle in the API, the audit trail and the metrics: ^[a-z0-9][a-z0-9._-]{1,63}$ except new and provisioning, unique; required, never changes."`
	Kind                   string   `yaml:"kind" json:"kind" doc:"gitlab, github, bitbucket or generic (R-CI-031); required, never changes. A generic issuer names its CI system with recipe."`
	Issuer                 string   `yaml:"issuer" json:"issuer" doc:"The iss of the CI system's ID tokens, compared exactly, without trailing-slash or case normalization; an https URL, unique; required, never changes. For GitLab the instance's base URL, for GitHub https://token.actions.githubusercontent.com (or the enterprise's), for Bitbucket the workspace's OIDC URL."`
	Description            string   `yaml:"description" json:"description,omitempty" doc:"Free text, at most 1024 characters."`
	Enabled                *bool    `yaml:"enabled" json:"enabled,omitempty" doc:"Default true. A disabled issuer refuses every exchange; disabling revokes the unexpired tokens issued through it."`
	DiscoveryURL           *string  `yaml:"discovery_url" json:"discovery_url,omitempty" doc:"Default <issuer>/.well-known/openid-configuration. The document's issuer must equal issuer exactly. An https URL without user information."`
	JWKSURI                *string  `yaml:"jwks_uri" json:"jwks_uri,omitempty" doc:"Default the jwks_uri of the discovery document: where the signing keys are fetched; an https URL without user information."`
	AllowedAudiences       []string `yaml:"allowed_audiences" json:"allowed_audiences,omitempty" doc:"Default server.base_url and npm:<its host name>: the aud values accepted, exact strings, at least one. Add a further origin a pipeline uses as its audience."`
	ExclusiveAudience      *bool    `yaml:"exclusive_audience" json:"exclusive_audience,omitempty" doc:"Default true: every element of aud must be an allowed audience, so a token also addressed to another service is refused."`
	AllowedAlgorithms      []string `yaml:"allowed_algorithms" json:"allowed_algorithms,omitempty" doc:"Default [RS256]; of RS256, RS384, RS512, PS256, PS384, PS512, ES256, ES384 and EdDSA, never none or an HMAC algorithm."`
	AllowedTyp             []string `yaml:"allowed_typ" json:"allowed_typ,omitempty" doc:"Default [JWT]: the typ header values accepted, compared case-insensitively."`
	AllowMissingTyp        *bool    `yaml:"allow_missing_typ" json:"allow_missing_typ,omitempty" doc:"Default true: a token without a typ header is accepted."`
	ClockSkewSeconds       *int     `yaml:"clock_skew_seconds" json:"clock_skew_seconds,omitempty" doc:"Default 60, 0 to 300: the leeway for exp, nbf and iat."`
	RequiredClaims         []string `yaml:"required_claims" json:"required_claims,omitempty" doc:"Default the profile's (GET /api/v1/ci/profiles; GitLab: iss, aud, exp, iat, jti, sub, project_id, namespace_id, project_path, namespace_path, ref, ref_type, ref_protected, pipeline_source, pipeline_id, job_id, user_id, user_login, job_project_id). Each must be present and not null; a generic issuer requires at least iss, aud, exp and sub, and an issuer keeps the claims of its profile the fork guard compares (GitLab: project_id, job_project_id)."`
	PublicIssuer           *bool    `yaml:"public_issuer" json:"public_issuer,omitempty" doc:"Default the profile's (true for the named kinds): every mapping must pin an ID claim. False only for a CI of the organization itself, an internal GitLab included: there a read-only mapping may match by path alone, and a path freed by a rename or deletion matches whoever takes it. Never false for https://gitlab.com, https://token.actions.githubusercontent.com, https://codeberg.org/api/actions or https://agent.buildkite.com."`
	PinClaims              []string `yaml:"pin_claims" json:"pin_claims,omitempty" doc:"Default the profile's immutable ID claims (GitLab: project_id, namespace_id, job_project_id, job_namespace_id): the claims a pin may use; for a named kind only a subset of the default."`
	SingleUseSubjectTokens *bool    `yaml:"single_use_subject_tokens" json:"single_use_subject_tokens,omitempty" doc:"Default the profile's: true refuses a second exchange of the same ID token. Off for GitLab, whose job has one ID token for its whole run; on for GitHub, whose job requests one per use."`
	MaxTTLSeconds          *int64   `yaml:"max_ttl_seconds" json:"max_ttl_seconds,omitempty" doc:"Default none: an upper bound of this issuer's CI tokens in seconds, from ci.token.min_ttl to ci.token.max_ttl."`
	CABundleRef            *string  `yaml:"ca_bundle_ref" json:"ca_bundle_ref,omitempty" doc:"A PEM bundle for an instance behind a private CA, beside the system roots: file:/path or env:NAME; never key material."`
	UseOutboundProxy       *bool    `yaml:"use_outbound_proxy" json:"use_outbound_proxy,omitempty" doc:"Default false: fetch the discovery document and the keys through the installation's outbound proxy."`
	Recipe                 string   `yaml:"recipe" json:"recipe,omitempty" doc:"Only for kind generic: the recipe that fills the defaults (forgejo, jenkins, circleci, buildkite, entra, kubernetes; R-CI-034)."`
	ProtectionClaim        []string `yaml:"protection_claim" json:"protection_claim,omitempty" doc:"Only for kind generic: the claim path that is true when the CI system confirms the ref is protected. Left out: the recipe's; [] names none, and writes then pin repository and branch (R-CI-032)."`
	RepositoryClaim        []string `yaml:"repository_claim" json:"repository_claim,omitempty" doc:"Only for kind generic: the claim path of the repository's immutable ID. Left out: the recipe's."`
	RefClaim               []string `yaml:"ref_claim" json:"ref_claim,omitempty" doc:"Only for kind generic: the claim path of the branch. Left out: the recipe's."`
	EnvironmentClaim       []string `yaml:"environment_claim" json:"environment_claim,omitempty" doc:"Only for kind generic: the claim path of the deployment environment. Left out: the recipe's."`
	ToleratedAudiences     []string `yaml:"tolerated_audiences" json:"tolerated_audiences,omitempty" doc:"Globs of audiences that may stand beside Quader's own in aud without making a token non-exclusive, never alone. Default the profile's (Bitbucket: its workspace audience)."`
	BrowseProvider         *string  `yaml:"browse_provider" json:"browse_provider,omitempty" doc:"The provider connection of ci.providers the mapping editor's picker browses this CI system with (R-CI-038). Left out: the connection of the issuer's kind whose web address is on the host that runs it; empty: none."`
	AvailableToProjects    *bool    `yaml:"available_to_projects" json:"available_to_projects,omitempty" doc:"Default false: true offers the issuer to the Owners of every project, whose mappings on it then contribute. Switched off, the project mappings of the issuer stay and contribute nothing, and the tokens they gave end."`
}

var ciNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{1,63}$`)

// ciKinds are the CI issuer kinds a configuration entry may declare (R-CI-001, R-CI-031).
func ciKinds() []string { return []string{"gitlab", "github", "bitbucket", "generic"} }

// validateCI checks the ci section: the lifetime ceiling against auth.tokens.cit.max_ttl (R-CI-016),
// the refresh bounds, the exempt networks, the retired key and the declared issuers.
func (c *Config) validateCI(r *Report) {
	ci := c.CI
	if ci.Token.MaxTTL > c.Auth.Tokens.CIT.MaxTTL {
		r.Add("ci.token.max_ttl", "%s exceeds auth.tokens.cit.max_ttl (%s), the one ceiling of every CI token (R-CI-016); lower ci.token.max_ttl or raise auth.tokens.cit.max_ttl",
			ci.Token.MaxTTL, c.Auth.Tokens.CIT.MaxTTL)
	}
	if ci.Token.DefaultTTL > ci.Token.MaxTTL {
		r.Add("ci.token.default_ttl", "%s exceeds ci.token.max_ttl (%s)", ci.Token.DefaultTTL, ci.Token.MaxTTL)
	}
	if ci.Token.MinTTL > ci.Token.DefaultTTL {
		r.Add("ci.token.min_ttl", "%s exceeds ci.token.default_ttl (%s): a default exchange would always be refused", ci.Token.MinTTL, ci.Token.DefaultTTL)
	}
	sk := ci.SigningKeys
	if sk.MinRefreshInterval > sk.MaxRefreshInterval {
		r.Add("ci.signing_keys.min_refresh_interval", "%s exceeds ci.signing_keys.max_refresh_interval (%s)", sk.MinRefreshInterval, sk.MaxRefreshInterval)
	}
	if sk.DefaultRefreshInterval < sk.MinRefreshInterval || sk.DefaultRefreshInterval > sk.MaxRefreshInterval {
		r.Add("ci.signing_keys.default_refresh_interval", "%s lies outside [ci.signing_keys.min_refresh_interval, ci.signing_keys.max_refresh_interval] = [%s, %s]",
			sk.DefaultRefreshInterval, sk.MinRefreshInterval, sk.MaxRefreshInterval)
	}
	if sk.MaxStale < sk.MaxRefreshInterval {
		r.Add("ci.signing_keys.max_stale", "%s is shorter than ci.signing_keys.max_refresh_interval (%s): a key set would fail closed before its next scheduled refresh", sk.MaxStale, sk.MaxRefreshInterval)
	}
	if ci.Mappings.MaxPerProject > ci.Mappings.MaxPerIssuer {
		r.Add("ci.mappings.max_per_project", "(%d) must not exceed ci.mappings.max_per_issuer (%d)", ci.Mappings.MaxPerProject, ci.Mappings.MaxPerIssuer)
	}
	if ci.Exchange.MaxSubjectTokenBytes > ci.Exchange.MaxBodyBytes {
		r.Add("ci.exchange.max_subject_token_bytes", "(%d) must not exceed ci.exchange.max_body_bytes (%d)", ci.Exchange.MaxSubjectTokenBytes, ci.Exchange.MaxBodyBytes)
	}
	for i, cidr := range ci.Exchange.RateLimit.ExemptCIDRs {
		if _, err := netip.ParsePrefix(cidr); err == nil {
			continue
		}
		if _, err := netip.ParseAddr(cidr); err != nil {
			r.Add(fmt.Sprintf("ci.exchange.rate_limit.exempt_cidrs[%d]", i), "%q is neither an address nor a CIDR", cidr)
		}
	}
	ci.validateIssuers(r)
	ci.validateProviders(r)
}

// validateProviders checks ci.providers (R-CI-037).
func (c CI) validateProviders(r *Report) {
	names := map[string]int{}
	for i, p := range c.Providers {
		key := fmt.Sprintf("ci.providers[%d]", i)
		if !ciNamePattern.MatchString(p.Name) {
			r.Add(key+".name", "%q must match %s", p.Name, ciNamePattern)
		} else if j, dup := names[p.Name]; dup {
			r.Add(key+".name", "%q is also the name of ci.providers[%d]", p.Name, j)
		}
		names[p.Name] = i
		switch p.Kind {
		case CIProviderGitHub, CIProviderGitLab, CIProviderBitbucket:
		case CIProviderForgejo:
			if p.WebURL == "" {
				r.Add(key+".web_url", "is required for kind forgejo")
			}
			if p.ClientID != "" || p.ClientSecretFile != "" {
				r.Add(key+".client_id", "a forgejo connection has no app: its OAuth grants every right of the user, so users paste a scoped token")
			}
		default:
			r.Add(key+".kind", "%q is not a provider kind; github, gitlab, bitbucket or forgejo", p.Kind)
		}
		for field, u := range map[string]string{"web_url": p.WebURL, "api_url": p.APIURL} {
			if u != "" && !strings.HasPrefix(u, "https://") {
				r.Add(key+"."+field, "%q must be an https URL", u)
			}
		}
		if (p.ClientID == "") != (p.ClientSecretFile == "") && p.Kind != CIProviderForgejo {
			r.Add(key+".client_secret_file", "client_id and client_secret_file are set together, or neither (users then paste a token)")
		}
		if p.CABundleRef != "" && !strings.HasPrefix(p.CABundleRef, "file:") {
			r.Add(key+".ca_bundle_ref", "%q must be file:/path of a PEM bundle", p.CABundleRef)
		}
	}
}

func (c CI) validateIssuers(r *Report) {
	names, urls := map[string]int{}, map[string]int{}
	for i, is := range c.Issuers {
		key := fmt.Sprintf("ci.issuers[%d]", i)
		if !ciNamePattern.MatchString(is.Name) {
			r.Add(key+".name", "%q must match %s", is.Name, ciNamePattern)
		} else if j, dup := names[is.Name]; dup {
			r.Add(key+".name", "%q is also the name of ci.issuers[%d]", is.Name, j)
		}
		names[is.Name] = i
		if !slices.Contains(ciKinds(), is.Kind) {
			r.Add(key+".kind", "%q is not a CI issuer kind; the kinds are %s", is.Kind, strings.Join(ciKinds(), ", "))
		}
		if is.Kind != "generic" && (is.Recipe != "" || is.ProtectionClaim != nil || is.RepositoryClaim != nil || is.RefClaim != nil || is.EnvironmentClaim != nil) {
			r.Add(key+".recipe", "recipe and the role claims belong to kind generic; the profile of %q fixes them (R-CI-031)", is.Kind)
		}
		if j, dup := urls[is.Issuer]; checkIssuerAddress(r, key+".issuer", is.Issuer) && dup {
			r.Add(key+".issuer", "%q is also the issuer of ci.issuers[%d]", is.Issuer, j)
		}
		urls[is.Issuer] = i
		if is.DiscoveryURL != nil && *is.DiscoveryURL != "" {
			checkIssuerAddress(r, key+".discovery_url", *is.DiscoveryURL)
		}
		if is.JWKSURI != nil && *is.JWKSURI != "" {
			checkIssuerAddress(r, key+".jwks_uri", *is.JWKSURI)
		}
		if is.BrowseProvider != nil && *is.BrowseProvider != "" {
			c.validateBrowseProvider(r, key, is)
		}
		for _, alg := range is.AllowedAlgorithms {
			if !slices.Contains(CIAlgorithms(), alg) {
				r.Add(key+".allowed_algorithms", "%q is not an accepted algorithm (%s); none and the HMAC algorithms never are (RFC 8725)", alg, strings.Join(CIAlgorithms(), ", "))
			}
		}
		if is.ClockSkewSeconds != nil && (*is.ClockSkewSeconds < 0 || *is.ClockSkewSeconds > CIMaxClockSkewSeconds) {
			r.Add(key+".clock_skew_seconds", "(%d) must be between 0 and %d", *is.ClockSkewSeconds, CIMaxClockSkewSeconds)
		}
		if is.AllowedAudiences != nil && len(is.AllowedAudiences) == 0 {
			r.Add(key+".allowed_audiences", "needs at least one entry, or leave it out for the default audiences")
		}
		if is.MaxTTLSeconds != nil {
			if d := time.Duration(*is.MaxTTLSeconds) * time.Second; d < max(c.Token.MinTTL, time.Second) || d > c.Token.MaxTTL {
				r.Add(key+".max_ttl_seconds", "(%d) must be between ci.token.min_ttl (%s) and ci.token.max_ttl (%s)", *is.MaxTTLSeconds, c.Token.MinTTL, c.Token.MaxTTL)
			}
		}
	}
}

// checkIssuerAddress reports an address of an issuer that is no https URL with a host, or that carries user information, and tells
// whether it passed. A value that holds an "@" is never printed: what stands before it may be a credential in a form no parser reads.
func checkIssuerAddress(r *Report, key, raw string) bool {
	if u, err := url.Parse(raw); err != nil || !strings.HasPrefix(raw, "https://") || u.Hostname() == "" {
		if strings.Contains(raw, "@") {
			r.Add(key, "the value must be an https URL without user information (R-CI-001); it is not shown, because it holds an \"@\"")
		} else {
			r.Add(key, "%q must be an https URL (R-CI-001)", raw)
		}
		return false
	}
	if hasUserinfo(raw) {
		rejectUserinfo(r, key, raw, "")
		return false
	}
	return true
}

// CIAlgorithms are the JWS algorithms an issuer may accept (R-CI-001, RFC 8725).
func CIAlgorithms() []string {
	return []string{"RS256", "RS384", "RS512", "PS256", "PS384", "PS512", "ES256", "ES384", "EdDSA"}
}

// retiredKeys are keys of earlier designs: a configuration that sets one is refused with the name
// of its replacement instead of "unknown key" (R-CI-021).
func retiredKeys() map[string]string {
	return map[string]string{
		"ci.exchange.rate_limit.per_issuer_per_second": "the per-issuer bucket of the per-replica design no longer exists (R-CI-021, Q-CI-14); use ci.exchange.rate_limit.per_client_ip_per_minute and ci.exchange.rate_limit.per_subject_per_minute, which count cluster-wide",
	}
}

// retiredEnv finds the retired key an environment variable name belongs to.
func retiredEnv(name string) (path, why string, ok bool) {
	for p, w := range retiredKeys() {
		if envName(p) == name {
			return p, w, true
		}
	}
	return "", "", false
}

// browseKindOf is the connection kind an issuer's picker browses with (R-CI-038, Q-CI-81): the CI system's own provider, a
// generic issuer's by its recipe (forgejo); "" for a CI system without a picker.
func browseKindOf(kind, recipe string) string {
	switch kind {
	case "github", "gitlab", "bitbucket":
		return kind
	case "generic":
		if recipe == CIProviderForgejo {
			return CIProviderForgejo
		}
	}
	return ""
}

// validateBrowseProvider holds an issuer's browse_provider to a connection of ci.providers of the issuer's own CI system: a
// GitLab issuer's picker searches at GitLab, never at GitHub (R-CI-038).
func (c CI) validateBrowseProvider(r *Report, key string, is CIIssuer) {
	name, want := *is.BrowseProvider, browseKindOf(is.Kind, is.Recipe)
	i := slices.IndexFunc(c.Providers, func(p CIProvider) bool { return p.Name == name })
	switch {
	case want == "":
		r.Add(key+".browse_provider", "%q: an issuer of kind %s (recipe %q) has no pipeline picker (R-CI-038)", name, is.Kind, is.Recipe)
	case i < 0:
		r.Add(key+".browse_provider", "%q is not a connection of ci.providers (R-CI-038)", name)
	case c.Providers[i].Kind != want:
		r.Add(key+".browse_provider", "%q is a %s connection; an issuer of kind %s browses a %s connection (R-CI-038)", name, c.Providers[i].Kind, is.Kind, want)
	}
}
