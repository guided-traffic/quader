package config

import (
	"net/netip"
	"net/url"
	"time"
)

// The identity part of the auth section (R-AUTH-022 to R-AUTH-040): the
// credential caches and the revocation bound, token lifetimes, anonymous access,
// the client switches and the brute-force limits. The fields of Auth that use
// these structs are declared in m1.go inside the identity markers.

// AuthUsers is auth.users: the dormancy of users (R-AUTH-021, Q-AUTH-5).
type AuthUsers struct {
	DormancyPeriod  time.Duration `yaml:"dormancy_period" default:"2160h" doc:"The task user-dormancy disables an active user of origin jit or admin whose last interactive sign-in (or creation) is older than this, with reason dormant; its tokens stay and work again after one OIDC sign-in. 0 switches the task off (R-AUTH-021)."`
	DormancyWarning time.Duration `yaml:"dormancy_warning" default:"336h" doc:"A user this long before the dormancy deadline gets one user.dormancy_warning event per dormancy period (R-AUTH-021)."`
}

// Validate checks auth.users: neither duration is negative, and the warning comes before the deadline.
func (u *AuthUsers) Validate(r *Report) {
	if u.DormancyPeriod < 0 {
		r.Add("dormancy_period", "must not be negative; 0 switches the dormancy off")
	}
	if u.DormancyWarning < 0 {
		r.Add("dormancy_warning", "must not be negative")
	}
	if u.DormancyPeriod > 0 && u.DormancyWarning >= u.DormancyPeriod {
		r.Add("dormancy_warning", "must be shorter than dormancy_period")
	}
}

// AuthTokens configures token lifetimes, limits and retention (R-AUTH-023,
// R-AUTH-026, R-AUTH-032). The lifetimes are ceilings: the runtime settings of
// R-AUTH-040 may lower them, never raise them.
type AuthTokens struct {
	CacheTTL          time.Duration `yaml:"cache_ttl" default:"15s" validate:"min=1s,max=60s" doc:"SafetyTTL of the four auth caches; bounds staleness only if an invalidation were lost."`
	RetentionAfterEnd time.Duration `yaml:"retention_after_end" default:"2160h" validate:"min=1h" doc:"The token-cleanup task deletes a token row this long after expiry or revocation."`
	ExpiryNotice      time.Duration `yaml:"expiry_notice" default:"168h" validate:"min=1h" doc:"A token expiring within this period produces one token.expiring event; runtime-adjustable."`
	// LastUsedGranularity bounds the writes of the last-used time (R-AUTH-031).
	LastUsedGranularity time.Duration `yaml:"last_used_granularity" default:"5m" validate:"min=1s,max=24h" doc:"A token's last-used time is written at most once per this period, however often and on however many replicas the token is used."`
	PAT                 AuthTokenPAT  `yaml:"pat"`
	SAT                 AuthTokenSAT  `yaml:"sat"`
	CIT                 AuthTokenCIT  `yaml:"cit"`
	BST                 AuthTokenBST  `yaml:"bst"`
	MaxActive           AuthTokenMax  `yaml:"max_active_per_principal"`
	// MaxTechnicalPerAccount bounds the technical tokens of one service account, ended ones included (R-AUTH-045).
	MaxTechnicalPerAccount int `yaml:"max_technical_tokens_per_account" default:"100" validate:"min=1" doc:"Technical tokens of one service account, ended ones included (R-AUTH-045); those with a live secret are bounded by max_active_per_principal.sat."`
}

// MaxTokenLifetime is the longest maximum lifetime of a personal or service-account token: the bound of max_ttl and of the
// runtime maximum, and the bound the replay of settings.auth.changed reads, so that the producer never writes a value the
// reader rejects (R-AUTH-041, Q-AUTH-207). The validate tags below spell it as 876000h.
const MaxTokenLifetime = 876000 * time.Hour

// AuthTokenPAT is the lifetime policy of personal access tokens (R-AUTH-026).
type AuthTokenPAT struct {
	DefaultTTL    time.Duration `yaml:"default_ttl" default:"2160h" validate:"min=1m"`
	MaxTTL        time.Duration `yaml:"max_ttl" default:"8760h" validate:"min=1m,max=876000h" doc:"Ceiling for the runtime setting; at most 876000h (100 years), the largest maximum the revocation journal replays (R-AUTH-041)."`
	AllowedGroups []string      `yaml:"allowed_groups" default:"[]" doc:"Empty: every user may create personal tokens; otherwise only members of these groups (R-AUTH-017)."`
}

// AuthTokenSAT is the lifetime policy of service-account tokens (R-AUTH-026).
type AuthTokenSAT struct {
	DefaultTTL       time.Duration `yaml:"default_ttl" default:"2160h" validate:"min=1m"`
	MaxTTL           time.Duration `yaml:"max_ttl" default:"8760h" validate:"min=1m,max=876000h" doc:"Ceiling for the runtime setting; at most 876000h (100 years), the largest maximum the revocation journal replays (R-AUTH-041)."`
	AllowNonExpiring bool          `yaml:"allow_non_expiring" default:"false" doc:"Lets an administrator create a service-account token without expiry."`
}

// AuthTokenCIT is the ceiling of CI tokens (R-AUTH-026).
type AuthTokenCIT struct {
	MaxTTL time.Duration `yaml:"max_ttl" default:"6h" validate:"min=1m,max=6h" doc:"Hard ceiling; the CI exchange sets the issued lifetime."`
}

// AuthTokenBST is the lifetime policy of Bastion tokens (R-BAS-004, R-AUTH-026). A Bastion token always
// expires, and the default and the ceiling leave room for a renewal by hand with an overlap (R-BAS-006).
type AuthTokenBST struct {
	DefaultTTL time.Duration `yaml:"default_ttl" default:"8760h" validate:"min=1h" doc:"Lifetime of a Bastion token when the request names none: one year (R-BAS-004)."`
	MaxTTL     time.Duration `yaml:"max_ttl" default:"9480h" validate:"min=1h" doc:"Ceiling of a Bastion token's lifetime: one year and a month, so a yearly renewal fits its overlap (R-BAS-004)."`
}

// AuthTokenMax bounds the active tokens of one principal (R-AUTH-026).
type AuthTokenMax struct {
	PAT int `yaml:"pat" default:"50" validate:"min=1"`
	SAT int `yaml:"sat" default:"20" validate:"min=1"`
	BST int `yaml:"bst" default:"3" validate:"min=1" doc:"Unrevoked Bastion tokens per registration, so that a renewal's overlap fits (R-BAS-004)."`
}

// AuthClients switches client authentication forms (R-AUTH-033).
type AuthClients struct {
	Basic             AuthClientBasic `yaml:"basic"`
	NuGetAPIKeyHeader bool            `yaml:"nuget_api_key_header" default:"true" doc:"Examine X-NuGet-ApiKey on the routes that declare the API key: NuGet push, delete, relist (R-AUTH-033)."`
	// NpmLegacyLogin and NpmLogoutRevokes are npm's legacy login and its logout (R-AUTH-035).
	NpmLegacyLogin   bool `yaml:"npm_legacy_login" default:"true" doc:"npm's legacy login (PUT -/user/org.couchdb.user:<name>) accepts an existing personal or service-account token as password and hands that same token back; off answers 401 (R-AUTH-035)."`
	NpmLogoutRevokes bool `yaml:"npm_logout_revokes" default:"true" doc:"npm logout revokes the token it presents (reason npm-logout); a token shared by several machines then ends everywhere at one logout (R-AUTH-035)."`
}

// AuthCLILogin is auth.cli_login: the browser login of command-line tools, npm's web login and the device grant (R-AUTH-034,
// R-AUTH-036). It is read from the values only; no runtime setting changes it.
type AuthCLILogin struct {
	TTL         time.Duration  `yaml:"ttl" default:"10m" validate:"min=1m,max=1h" doc:"How long a started command-line login waits for its approval and its poll (R-AUTH-034, R-AUTH-036); also the window of auth.rate_limit.device_code_failures."`
	NpmWebLogin bool           `yaml:"npm_web_login" default:"true" doc:"npm's web login (POST -/v1/login); off answers 404, and npm falls back to its legacy login (R-AUTH-034)."`
	TokenTTL    time.Duration  `yaml:"token_ttl" default:"720h" validate:"min=1m,max=876000h" doc:"Lifetime of the personal access token a command-line login mints, capped by the personal token maximum; the approver may choose a shorter one (R-AUTH-034, R-AUTH-036)."`
	PollBinding CLIPollBinding `yaml:"poll_binding"`
}

// CLIPollBinding is auth.cli_login.poll_binding: the address binding of npm's poll (R-AUTH-034, Q-AUTH-8).
type CLIPollBinding struct {
	Mode             string   `yaml:"mode" default:"network" validate:"oneof=network|exact|off" doc:"Which poll of npm's web login receives the token: network (the starting address's /24 or /56, or one entry of equivalent_ranges), exact (the address itself or one entry), off (any poll: the poll URL is then a bearer URL, H-20)."`
	IPv4Prefix       int      `yaml:"ipv4_prefix" default:"24" validate:"min=16,max=32" doc:"The IPv4 bits a poll shares with the starting address in mode network."`
	IPv6Prefix       int      `yaml:"ipv6_prefix" default:"56" validate:"min=32,max=128" doc:"The IPv6 bits a poll shares with the starting address in mode network."`
	EquivalentRanges []string `yaml:"equivalent_ranges" default:"[]" doc:"CIDR blocks of the egress pools whose addresses count as one network for the binding; an IPv4 entry at most /16 wide, an IPv6 entry at most /32 wide."`
}

// Validate checks the equivalent ranges of the binding (R-AUTH-034): each is a CIDR, an IPv4 entry no wider than /16 and an IPv6
// entry no wider than /32; switching the binding off takes mode off.
func (b *CLIPollBinding) Validate(r *Report) {
	for _, e := range b.EquivalentRanges {
		p, err := netip.ParsePrefix(e)
		if err != nil {
			r.Add("equivalent_ranges", "%q is not a CIDR block", e)
			continue
		}
		switch p = unmapPrefix(p); {
		case p.Addr().Is4() && p.Bits() < 16:
			r.Add("equivalent_ranges", "%q is wider than /16; switching the binding off takes mode: off", e)
		case p.Addr().Is6() && p.Bits() < 32:
			r.Add("equivalent_ranges", "%q is wider than /32; switching the binding off takes mode: off", e)
		}
	}
}

// unmapPrefix turns an IPv4-mapped IPv6 prefix into the IPv4 prefix it names, and masks it.
func unmapPrefix(p netip.Prefix) netip.Prefix {
	if p.Addr().Is4In6() {
		return netip.PrefixFrom(p.Addr().Unmap(), max(p.Bits()-96, 0)).Masked()
	}
	return p.Masked()
}

// Ranges returns the parsed equivalent ranges, masked and unmapped; an entry that does not parse is left out (Validate refused it).
func (b CLIPollBinding) Ranges() []netip.Prefix {
	var out []netip.Prefix
	for _, e := range b.EquivalentRanges {
		if p, err := netip.ParsePrefix(e); err == nil {
			out = append(out, unmapPrefix(p))
		}
	}
	return out
}

// AuthClientBasic switches Basic presentation of a token.
type AuthClientBasic struct {
	Enabled bool `yaml:"enabled" default:"true" doc:"Off breaks NuGet restore, _auth users, every PyPI client (pip, Twine, uv and Poetry send the token as Basic's password) and every OCI registry client (Docker, Podman, containerd: the token service takes the Quader token as Basic or as the password of the OAuth 2.0 form, Q-OCI-57), and no Conan client can log in; Basic with a password is impossible regardless. Every Bastion follows at its next handshake, within a minute while it reaches the main installation."`
}

// AuthRateLimit holds the brute-force limits of R-AUTH-038.
type AuthRateLimit struct {
	FailuresPerAddress int           `yaml:"failures_per_address" default:"300" validate:"min=1" doc:"Rejected credentials per minute and client address (an IPv6 address as its /64), cluster-wide; a per-replica share while Valkey is unavailable."`
	StartsPerAddress   int           `yaml:"starts_per_address" default:"30" validate:"min=1" doc:"Requests per minute and address, cluster-wide, to the unauthenticated endpoints that start a sign-in, create rows or run the password hash."`
	DeviceCodeFailures int           `yaml:"device_code_failures" default:"5" validate:"min=1" doc:"Wrong device user codes per user within auth.cli_login.ttl, cluster-wide."`
	RecentTokenWindow  time.Duration `yaml:"recent_token_window" default:"10m" validate:"min=1s,max=1h" doc:"Throttle exemption of a credential validated on any replica."`
	ExemptCIDRs        []string      `yaml:"exempt_cidrs" default:"[]" doc:"Client addresses or CIDRs that are never throttled."`
}

// The two ways a first login completes the pending link of a SCIM user (R-AUTH-039, auth.scim.link_by).
const (
	SCIMLinkByUsername        = "username"
	SCIMLinkByExternalIDClaim = "external_id_claim"
)

// AuthSCIM is auth.scim: the SCIM 2.0 provisioning of R-AUTH-039. The identity provider writes users and groups at
// /api/v1/scim/v2/ with a token of the SCIM connector, a service account quader migrate creates while enabled; token_file and
// secret_name are the chart's, rendered from scim.token.existingSecret.
type AuthSCIM struct {
	Enabled         bool   `yaml:"enabled" default:"false" doc:"Serve the SCIM routes below /api/v1/scim/v2/ (R-AUTH-039); off: they answer 404. quader migrate creates the connector account scim while on."`
	LoginProvider   string `yaml:"login_provider" default:"" doc:"The OIDC provider (an ID of auth.oidc.providers) a SCIM user signs in with: SCIM creates the user with a pending link of this provider. Required while enabled."`
	LinkBy          string `yaml:"link_by" default:"username" doc:"How the first login completes a SCIM user's pending link: username (the mapped username equals userName; works behind Dex; refused when the login provider has a public issuer) or external_id_claim (the claim external_id_claim equals externalId, for example Entra ID's oid)."`
	ExternalIDClaim string `yaml:"external_id_claim" default:"" doc:"The claim that carries the SCIM externalId; required with link_by external_id_claim."`
	TokenFile       string `yaml:"token_file" default:"" secret:"file" doc:"File with the connector's token (qdr_sat_), read by quader migrate only: declared, it is the one token of the connector and the screen issues none; rendered by the chart from scim.token.existingSecret."`
	SecretName      string `yaml:"secret_name" default:"" doc:"The Secret the chart mounts token_file from; the settings page names it. Rendered by the chart."`
}

// Validate checks auth.scim: the link rule's values and the claim it needs.
func (s *AuthSCIM) Validate(r *Report) {
	switch s.LinkBy {
	case SCIMLinkByUsername:
	case SCIMLinkByExternalIDClaim:
		if s.ExternalIDClaim == "" {
			r.Add("external_id_claim", "is required with link_by %s", SCIMLinkByExternalIDClaim)
		}
	default:
		r.Add("link_by", "%q is not %s or %s", s.LinkBy, SCIMLinkByUsername, SCIMLinkByExternalIDClaim)
	}
}

// Validate checks the lifetime pairs (R-AUTH-026).
func (t *AuthTokens) Validate(r *Report) {
	if t.PAT.DefaultTTL > t.PAT.MaxTTL {
		r.Add("pat.default_ttl", "(%s) must not exceed pat.max_ttl (%s)", t.PAT.DefaultTTL, t.PAT.MaxTTL)
	}
	if t.SAT.DefaultTTL > t.SAT.MaxTTL {
		r.Add("sat.default_ttl", "(%s) must not exceed sat.max_ttl (%s)", t.SAT.DefaultTTL, t.SAT.MaxTTL)
	}
	if t.BST.DefaultTTL > t.BST.MaxTTL {
		r.Add("bst.default_ttl", "(%s) must not exceed bst.max_ttl (%s)", t.BST.DefaultTTL, t.BST.MaxTTL)
	}
}

// Validate checks that every exempt entry is an address or a CIDR (R-AUTH-038).
func (r *AuthRateLimit) Validate(rep *Report) {
	for _, e := range r.ExemptCIDRs {
		if _, err := netip.ParsePrefix(e); err == nil {
			continue
		}
		if _, err := netip.ParseAddr(e); err != nil {
			rep.Add("exempt_cidrs", "%q is neither an address nor a CIDR", e)
		}
	}
}

// ExemptPrefixes returns the parsed exempt_cidrs; a single address is a /32 or /128.
func (r *AuthRateLimit) ExemptPrefixes() []netip.Prefix {
	var out []netip.Prefix
	for _, e := range r.ExemptCIDRs {
		if p, err := netip.ParsePrefix(e); err == nil {
			out = append(out, p.Masked())
		} else if a, err := netip.ParseAddr(e); err == nil {
			out = append(out, netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen()))
		}
	}
	return out
}

// validateAuthIdentity checks the rule that spans sections: the revocation
// bound against the change-log poll (R-AUTH-023). Config.Validate calls it.
func (c *Config) validateAuthIdentity(r *Report) {
	b, poll := c.Auth.RevocationBound, c.Cluster.EpochPollInterval
	if b < 2*poll || b > 10*time.Second {
		r.Add("auth.revocation_bound", "(%s) must be at least 2 x cluster.epoch_poll_interval (%s) and at most 10s (R-AUTH-023)", b, poll)
	}
	if sc := c.Auth.SCIM; sc.Enabled {
		p, ok := c.Auth.OIDC.Providers[sc.LoginProvider]
		switch {
		case !ok:
			r.Add("auth.scim.login_provider", "%q is not a provider of auth.oidc.providers: a SCIM user signs in through it (R-AUTH-039)", sc.LoginProvider)
		case sc.LinkBy == SCIMLinkByUsername && p.Defaulted().PublicIssuer:
			// Anyone chooses a name at a public issuer, so a name would hand a SCIM user to whoever registers it first (Q-AUTH-668).
			r.Add("auth.scim.link_by", "must be %s: the login provider %s has a public issuer, where anyone chooses a username (R-AUTH-039)", SCIMLinkByExternalIDClaim, sc.LoginProvider)
		}
	}
	if bg := c.Auth.BreakGlass; bg.Enabled && len(bg.SecurityKeys) > 0 {
		if u, err := url.Parse(c.Server.BaseURL); c.Server.BaseURL == "" || err != nil || u.Hostname() == "" {
			r.Add("auth.break_glass.security_keys", "need server.base_url: its host is the relying party ID the keys answer to (R-AUTH-048)")
		}
	}
}
