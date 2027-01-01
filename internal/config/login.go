package config

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

// The login keys of the auth section (R-AUTH-003 to R-AUTH-014, WP1.1): the
// OpenID Connect providers, the login page, the UI sessions and the break-glass
// account. The fields of [Auth] that hold them are declared at the login marker
// of m1.go; the types live here.

// AuthOIDC is auth.oidc (R-AUTH-004).
type AuthOIDC struct {
	// Providers is keyed by the provider ID, the path segment of the redirect URI
	// (Q-AUTH-30). A map of structs is one key: in the environment it is JSON
	// (QUADER_AUTH_OIDC_PROVIDERS).
	Providers map[string]AuthOIDCProvider `yaml:"providers" default:"{}" doc:"Login providers by ID; see R-AUTH-004. Keys of an entry that are left out take the defaults of R-AUTH-004, R-AUTH-007 and R-AUTH-008."`
}

// AuthOIDCProvider is one login provider (R-AUTH-004, R-AUTH-007, R-AUTH-008).
// An element of a map is decoded as it is written, so a key left out is the zero
// value; [AuthOIDCProvider.Defaulted] fills in the defaults of the specification,
// and the pointer fields tell "false" from "not set".
type AuthOIDCProvider struct {
	// Order sorts the login buttons (R-AUTH-009); equal values sort by ID.
	Order       int    `yaml:"order"`
	DisplayName string `yaml:"display_name"`
	Issuer      string `yaml:"issuer"`
	ClientID    string `yaml:"client_id"`
	// ClientSecretFile is read again whenever its modification time changes
	// (R-AUTH-004); ClientSecretEnv names an environment variable read at start.
	ClientSecretFile   string            `yaml:"client_secret_file" secret:"file"`
	ClientSecretEnv    string            `yaml:"client_secret_env"`
	ClientAuthMethod   string            `yaml:"client_auth_method"`
	Scopes             []string          `yaml:"scopes"`
	ExtraAuthParams    map[string]string `yaml:"extra_auth_params"`
	AllowedSigningAlgs []string          `yaml:"allowed_signing_algs"`
	TrustedAudiences   []string          `yaml:"trusted_audiences"`
	ClockSkew          time.Duration     `yaml:"clock_skew"`
	MaxIDTokenAge      time.Duration     `yaml:"max_id_token_age"`
	UseUserInfo        *bool             `yaml:"use_user_info"`
	DiscoveryRefresh   time.Duration     `yaml:"discovery_refresh"`
	RPInitiatedLogout  *bool             `yaml:"rp_initiated_logout"`

	Claims               AuthOIDCClaims    `yaml:"claims"`
	UsernamePrefix       string            `yaml:"username_prefix"`
	SyncUsername         *bool             `yaml:"sync_username"`
	JIT                  *bool             `yaml:"jit"`
	RequireVerifiedEmail bool              `yaml:"require_verified_email"`
	LoginRequiresGroups  []string          `yaml:"login_requires_groups"`
	PublicIssuer         bool              `yaml:"public_issuer"`
	GroupSync            AuthOIDCGroupSync `yaml:"group_sync"`
}

// AuthOIDCClaims names the claims of the mapped attributes (R-AUTH-007). A name
// may be a dotted path into nested objects (realm_access.roles).
type AuthOIDCClaims struct {
	Username    string `yaml:"username"`
	Email       string `yaml:"email"`
	DisplayName string `yaml:"display_name"`
	Groups      string `yaml:"groups"`
}

// AuthOIDCGroupSync is the group synchronization of a provider (R-AUTH-008).
type AuthOIDCGroupSync struct {
	Enabled        *bool               `yaml:"enabled"`
	OnMissingClaim string              `yaml:"on_missing_claim"`
	CreateGroups   bool                `yaml:"create_groups"`
	Rules          []AuthOIDCGroupRule `yaml:"rules"`
}

// AuthOIDCGroupRule maps claim values to a quader group: exactly one of Match
// (exact, case-sensitive) and MatchRegex (RE2, anchored to the whole value;
// Group may use $1 or ${name}).
type AuthOIDCGroupRule struct {
	Match      string `yaml:"match"`
	MatchRegex string `yaml:"match_regex"`
	Group      string `yaml:"group"`
}

// Client authentication methods at the token endpoint (R-AUTH-004).
const (
	OIDCClientAuthBasic = "client_secret_basic"
	OIDCClientAuthPost  = "client_secret_post"
	OIDCClientAuthNone  = "none"
)

// OIDCEmailClaim is the standard claim of the e-mail address, the default of claims.email and the only claim email_verified speaks
// of (OpenID Connect Core 1.0 §5.1, Q-AUTH-703).
const OIDCEmailClaim = "email"

// Values of group_sync.on_missing_claim (Q-AUTH-4).
const (
	OnMissingClear = "clear"
	OnMissingKeep  = "keep"
	OnMissingDeny  = "deny"
)

// SupportedSigningAlgs are the ID-token algorithms the verifier implements
// (R-AUTH-006, Q-AUTH-31). none and HS* are never among them.
func SupportedSigningAlgs() []string {
	return []string{"RS256", "RS384", "RS512", "PS256", "PS384", "PS512", "ES256", "ES384"}
}

// ReservedAuthParams are the authorization request parameters that
// extra_auth_params must not set (R-AUTH-004).
func ReservedAuthParams() []string {
	return []string{"response_type", "client_id", "redirect_uri", "scope", "state", "nonce", "code_challenge", "code_challenge_method"}
}

// KnownPublicIssuers are treated as public_issuer whatever the entry says
// (R-AUTH-007).
func KnownPublicIssuers() []string {
	return []string{"https://gitlab.com", "https://accounts.google.com"}
}

// ReservedUsernames are the names no user may carry besides the break-glass
// username (R-AUTH-007).
func ReservedUsernames() []string { return []string{"anonymous", "authenticated", "system", "me"} }

var (
	providerIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)
	usernamePattern   = regexp.MustCompile(`^[a-z0-9][a-z0-9._@+-]{0,127}$`)
	groupNamePattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,127}$`)
)

// ValidProviderID reports whether id may name a provider (R-AUTH-004).
func ValidProviderID(id string) bool { return providerIDPattern.MatchString(id) }

// ValidUsername reports whether name may be a user name (R-AUTH-007): the
// pattern, and none of the reserved names.
func ValidUsername(name string) bool {
	return usernamePattern.MatchString(name) && !slices.Contains(ReservedUsernames(), name)
}

// ValidGroupName reports whether name may be a group name (R-AUTH-018).
func ValidGroupName(name string) bool { return groupNamePattern.MatchString(name) }

func boolPtr(b bool) *bool { return &b }

// sortedMapKeys returns the keys of m in order, so reports are stable.
func sortedMapKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// Defaulted returns the entry with every key that was left out set to its
// default (R-AUTH-004, R-AUTH-007, R-AUTH-008).
func (p AuthOIDCProvider) Defaulted() AuthOIDCProvider {
	if p.ClientAuthMethod == "" {
		p.ClientAuthMethod = OIDCClientAuthBasic
	}
	if p.Scopes == nil {
		p.Scopes = []string{"openid", "profile", "email"}
	}
	if p.ExtraAuthParams == nil {
		p.ExtraAuthParams = map[string]string{}
	}
	if p.AllowedSigningAlgs == nil {
		p.AllowedSigningAlgs = []string{"RS256", "PS256", "ES256"}
	}
	if p.TrustedAudiences == nil {
		p.TrustedAudiences = []string{}
	}
	if p.ClockSkew == 0 {
		p.ClockSkew = 60 * time.Second
	}
	if p.MaxIDTokenAge == 0 {
		p.MaxIDTokenAge = 10 * time.Minute
	}
	if p.UseUserInfo == nil {
		p.UseUserInfo = boolPtr(true)
	}
	if p.DiscoveryRefresh == 0 {
		p.DiscoveryRefresh = 24 * time.Hour
	}
	if p.RPInitiatedLogout == nil {
		p.RPInitiatedLogout = boolPtr(true)
	}
	if p.Claims.Username == "" {
		p.Claims.Username = "preferred_username"
	}
	if p.Claims.Email == "" {
		p.Claims.Email = OIDCEmailClaim
	}
	if p.Claims.DisplayName == "" {
		p.Claims.DisplayName = "name"
	}
	if p.Claims.Groups == "" {
		p.Claims.Groups = "groups"
	}
	if p.SyncUsername == nil {
		p.SyncUsername = boolPtr(true)
	}
	if p.JIT == nil {
		p.JIT = boolPtr(true)
	}
	if p.LoginRequiresGroups == nil {
		p.LoginRequiresGroups = []string{}
	}
	if p.GroupSync.Enabled == nil {
		p.GroupSync.Enabled = boolPtr(true)
	}
	if p.GroupSync.OnMissingClaim == "" {
		p.GroupSync.OnMissingClaim = OnMissingClear
	}
	if p.GroupSync.Rules == nil {
		p.GroupSync.Rules = []AuthOIDCGroupRule{}
	}
	if p.PublicIssuer || slices.Contains(KnownPublicIssuers(), strings.TrimSuffix(p.Issuer, "/")) {
		p.PublicIssuer = true
	}
	return p
}

// Validate checks every provider entry (R-AUTH-004, R-AUTH-007, R-AUTH-008).
// The rule that a provider needs server.base_url spans two sections and is
// checked where the login is built (oidc.CheckBaseURL).
func (o *AuthOIDC) Validate(r *Report) {
	for _, id := range sortedMapKeys(o.Providers) {
		key := "providers." + id
		if !ValidProviderID(id) {
			r.Add(key, "the provider ID must match ^[a-z0-9][a-z0-9-]{0,31}$ (it is part of the redirect URI)")
			continue
		}
		o.Providers[id].validate(r, key)
	}
}

func (p AuthOIDCProvider) validate(r *Report, key string) {
	d := p.Defaulted()
	if strings.TrimSpace(d.DisplayName) == "" {
		r.Add(key+".display_name", "is required")
	}
	if msg := checkIssuer(d.Issuer); msg != "" {
		r.Add(key+".issuer", "%s", msg)
	}
	if d.ClientID == "" {
		r.Add(key+".client_id", "is required")
	}
	p.validateClientAuth(r, key, d)
	if !slices.Contains(d.Scopes, "openid") {
		r.Add(key+".scopes", "must contain openid")
	}
	for _, k := range sortedMapKeys(d.ExtraAuthParams) {
		if slices.Contains(ReservedAuthParams(), k) {
			r.Add(key+".extra_auth_params", "must not set %q: Quader sets it itself", k)
		}
	}
	if len(d.AllowedSigningAlgs) == 0 {
		r.Add(key+".allowed_signing_algs", "must name at least one algorithm")
	}
	for _, a := range d.AllowedSigningAlgs {
		if !slices.Contains(SupportedSigningAlgs(), a) {
			r.Add(key+".allowed_signing_algs", "%q is not supported (supported: %s; none and HS* are always refused)", a, strings.Join(SupportedSigningAlgs(), ", "))
		}
	}
	if d.ClockSkew < 0 || d.ClockSkew > 5*time.Minute {
		r.Add(key+".clock_skew", "must be between 0s and 5m")
	}
	if d.MaxIDTokenAge < time.Minute || d.MaxIDTokenAge > 24*time.Hour {
		r.Add(key+".max_id_token_age", "must be between 1m and 24h")
	}
	if d.DiscoveryRefresh < time.Minute {
		r.Add(key+".discovery_refresh", "must be at least 1m")
	}
	validateClaims(r, key, d)
	switch d.GroupSync.OnMissingClaim {
	case OnMissingClear, OnMissingKeep, OnMissingDeny:
	default:
		r.Add(key+".group_sync.on_missing_claim", "must be clear, keep or deny")
	}
	p.validateRules(r, key, d)
}

// validateClaims checks the claim paths, and that require_verified_email reads an address the provider can vouch for: no address of
// another claim than email is verified, so such an entry would refuse every sign-in (Q-AUTH-703).
func validateClaims(r *Report, key string, d AuthOIDCProvider) {
	for name, v := range map[string]string{"username": d.Claims.Username, "email": d.Claims.Email, "display_name": d.Claims.DisplayName, "groups": d.Claims.Groups} {
		if strings.HasPrefix(v, ".") || strings.HasSuffix(v, ".") || strings.Contains(v, "..") {
			r.Add(key+".claims."+name, "%q is not a claim path", v)
		}
	}
	if d.RequireVerifiedEmail && d.Claims.Email != OIDCEmailClaim {
		r.Add(key+".require_verified_email", "is true, but claims.email is %q: email_verified vouches for the claim %q only, so every sign-in would be refused; take one of the two settings out", d.Claims.Email, OIDCEmailClaim)
	}
}

func (p AuthOIDCProvider) validateClientAuth(r *Report, key string, d AuthOIDCProvider) {
	switch d.ClientAuthMethod {
	case OIDCClientAuthBasic, OIDCClientAuthPost:
		switch {
		case d.ClientSecretFile == "" && d.ClientSecretEnv == "":
			r.Add(key+".client_secret_file", "or client_secret_env is required for client_auth_method %s", d.ClientAuthMethod)
		case d.ClientSecretFile != "" && d.ClientSecretEnv != "":
			r.Add(key+".client_secret_file", "and client_secret_env are both set; set one")
		}
	case OIDCClientAuthNone:
		if d.ClientSecretFile != "" || d.ClientSecretEnv != "" {
			r.Add(key+".client_auth_method", "is none, so no client secret may be configured")
		}
	default:
		r.Add(key+".client_auth_method", "must be client_secret_basic, client_secret_post or none")
	}
}

// validateRules checks the group rules and, for a public issuer, the gates of
// R-AUTH-007: no just-in-time users without login_requires_groups, and no rule
// that a self-registered group can satisfy.
func (p AuthOIDCProvider) validateRules(r *Report, key string, d AuthOIDCProvider) {
	for i, rule := range d.GroupSync.Rules {
		rk := key + ".group_sync.rules"
		switch {
		case (rule.Match == "") == (rule.MatchRegex == ""):
			r.Add(rk, "rule %d: set exactly one of match and match_regex", i)
		case rule.MatchRegex != "":
			re, err := regexp.Compile(`^(?:` + rule.MatchRegex + `)$`)
			if err != nil {
				r.Add(rk, "rule %d: match_regex: %v", i, err)
				break
			}
			if d.PublicIssuer && !namespacedPrefix(re) {
				r.Add(rk, "rule %d: provider %s has a public issuer, so match_regex %q must start with a literal namespace ending in / (for example acme/): anyone can create a group the pattern matches", i, strings.TrimPrefix(key, "providers."), rule.MatchRegex)
			}
		}
		if rule.Group == "" {
			r.Add(rk, "rule %d: group is required", i)
		}
	}
	if d.PublicIssuer && *d.JIT && len(d.LoginRequiresGroups) == 0 {
		r.Add(key+".login_requires_groups", "must not be empty: provider %s has a public issuer and jit is true, so every account of the issuer would become a Quader user", strings.TrimPrefix(key, "providers."))
	}
}

// namespacedPrefix reports whether the literal prefix of an anchored pattern
// holds a non-empty namespace ending in "/" (acme/ in acme/quader-(.+)).
func namespacedPrefix(re *regexp.Regexp) bool {
	prefix, _ := re.LiteralPrefix()
	return strings.Index(prefix, "/") > 0
}

// MaxLoginIssuerBytes is the longest issuer URL of a login provider (Q-STOR-207270): the key of user_identity holds it beside a subject.
const MaxLoginIssuerBytes = 2048

// checkIssuer returns why an issuer URL is not acceptable, or "": https, or
// http for a loopback host (tests), no query and no fragment, and no longer
// than MaxLoginIssuerBytes (R-AUTH-004).
func checkIssuer(raw string) string {
	if raw == "" {
		return "is required"
	}
	if len(raw) > MaxLoginIssuerBytes {
		return "must be at most 2,048 bytes long"
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "must be an absolute URL"
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "must not carry a query or a fragment"
	}
	if u.Scheme == "https" || (u.Scheme == "http" && LoopbackHost(u.Hostname())) {
		return ""
	}
	return "must be https (http only for a loopback host)"
}

// LoopbackHost reports whether host is localhost or a loopback address.
func LoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// AuthLoginPage is auth.login_page (R-AUTH-009).
type AuthLoginPage struct {
	AutoRedirect bool `yaml:"auto_redirect" default:"true" doc:"Redirect the login page to the provider when exactly one is configured."`
}

// AuthSessions is auth.sessions (R-AUTH-010, R-AUTH-011).
type AuthSessions struct {
	IdleTimeout      time.Duration `yaml:"idle_timeout" default:"1h" validate:"min=5m,max=24h" doc:"Ends a session this long after its last request (R-AUTH-010)."`
	AbsoluteTimeout  time.Duration `yaml:"absolute_timeout" default:"12h" validate:"min=5m,max=168h" doc:"Ends a session this long after its creation."`
	MaxPerUser       int           `yaml:"max_per_user" default:"20" validate:"min=1,max=1000" doc:"Concurrent sessions of one user; one more ends the oldest."`
	RecentAuthWindow time.Duration `yaml:"recent_auth_window" default:"1h" validate:"min=1m,max=24h" doc:"Credential-minting actions need an interactive authentication this recent (R-AUTH-011)."`
}

// Validate keeps the idle timeout within the absolute one.
func (s *AuthSessions) Validate(r *Report) {
	if s.IdleTimeout > s.AbsoluteTimeout {
		r.Add("idle_timeout", "(%s) must not exceed absolute_timeout (%s)", s.IdleTimeout, s.AbsoluteTimeout)
	}
}

// AuthBreakGlass is auth.break_glass (R-AUTH-014, R-AUTH-038).
type AuthBreakGlass struct {
	Enabled  bool   `yaml:"enabled" default:"false" doc:"The one local account, off unless it is asked for (R-AUTH-014); true needs password_file, or the configuration is refused. The Helm chart sets it with secrets.breakGlass. Switch it off again once an administrator signs in through a provider."`
	Username string `yaml:"username" default:"admin"`
	// PasswordFile holds an Argon2id PHC hash or a plaintext password; it is read
	// again when its modification time changes (Q-AUTH-14).
	PasswordFile    string        `yaml:"password_file" secret:"file" doc:"Argon2id PHC hash or plaintext password; read by the replicas of role api (and by the development roles web and all) only (R-AUTH-042)."`
	ShowOnLoginPage bool          `yaml:"show_on_login_page" default:"false"`
	IdleTimeout     time.Duration `yaml:"idle_timeout" default:"15m" validate:"min=1m,max=24h"`
	AbsoluteTimeout time.Duration `yaml:"absolute_timeout" default:"1h" validate:"min=1m,max=168h"`
	// MaxConcurrentVerifications bounds the Argon2id verifications of a replica.
	MaxConcurrentVerifications int           `yaml:"max_concurrent_verifications" default:"2" validate:"min=1,max=64"`
	Lockout                    AuthLockout   `yaml:"lockout"`
	CheckInterval              time.Duration `yaml:"check_interval" default:"10s" validate:"min=1s,max=5m" doc:"How often a replica of role api (or web, all) looks at the password file for a rotation."`
	// SecurityKeys are the second factor of the local administrator (R-AUTH-048): the public keys of WebAuthn security keys or
	// passkeys. Public material, declared here only; the API and the UI show it read-only. A list of structs is one key: in the
	// environment it is JSON (QUADER_AUTH_BREAK_GLASS_SECURITY_KEYS).
	SecurityKeys []AuthSecurityKey `yaml:"security_keys" default:"[]" doc:"The security keys or passkeys of the local administrator (R-AUTH-048), at most 16; with one or more the local sign-in needs the password and an assertion of any one of them, and a key taken out ends the sessions it opened. Empty: the password alone signs in. Each entry has name (^[a-z0-9]+(-[a-z0-9]+)*$, at most 64 characters, unique), credential_id (base64url, unique) and public_key (base64 of the SubjectPublicKeyInfo: P-256, Ed25519 or RSA of 2048 to 8192 bits), as the page /ui/login/security-key writes them. Needs server.base_url: its host is the relying party ID."`
}

// AuthSecurityKey is one entry of auth.break_glass.security_keys (R-AUTH-048): a WebAuthn credential of the local administrator,
// by its public key only.
type AuthSecurityKey struct {
	Name         string `yaml:"name" json:"name"`
	CredentialID string `yaml:"credential_id" json:"credential_id"`
	PublicKey    string `yaml:"public_key" json:"public_key"`
}

// The algorithms of a declared security key (R-AUTH-048), named as WebAuthn's COSE algorithms are: the key's type decides it.
const (
	SecurityKeyES256 = "ES256"
	SecurityKeyEdDSA = "EdDSA"
	SecurityKeyRS256 = "RS256"
)

// The bounds of auth.break_glass.security_keys (R-AUTH-048). A WebAuthn credential ID is at most 1023 bytes (WebAuthn Level 3,
// credential ID).
const (
	MaxSecurityKeys          = 16
	maxSecurityKeyName       = 64
	maxSecurityCredentialID  = 1023
	minSecurityKeyRSABits    = 2048
	maxSecurityKeyRSABits    = 8192
	securityKeyNameRule      = `^[a-z0-9]+(-[a-z0-9]+)*$`
	securityKeyNameRuleWords = "must match " + securityKeyNameRule + " with at most 64 characters"
)

var securityKeyNamePattern = regexp.MustCompile(securityKeyNameRule)

// ParsedSecurityKey is a declared security key with its material decoded.
type ParsedSecurityKey struct {
	Name         string
	CredentialID []byte
	// Key is an *ecdsa.PublicKey on P-256, an ed25519.PublicKey or an *rsa.PublicKey of 2048 to 8192 bits.
	Key       crypto.PublicKey
	Algorithm string
}

// Parse decodes the key: the credential ID from base64url (with or without padding) and the public key from base64 of its
// SubjectPublicKeyInfo, of the types R-AUTH-048 admits.
func (k AuthSecurityKey) Parse() (ParsedSecurityKey, error) {
	out := ParsedSecurityKey{Name: k.Name}
	id, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(k.CredentialID, "="))
	switch {
	case k.CredentialID == "":
		return out, errors.New("credential_id is empty")
	case err != nil:
		return out, errors.New("credential_id is not base64url")
	case len(id) > maxSecurityCredentialID:
		return out, fmt.Errorf("credential_id is %d bytes, more than WebAuthn's %d", len(id), maxSecurityCredentialID)
	}
	out.CredentialID = id
	der, err := base64.StdEncoding.DecodeString(strings.TrimSpace(k.PublicKey))
	if err != nil || len(der) == 0 {
		return out, errors.New("public_key is not the base64 of a SubjectPublicKeyInfo")
	}
	pub, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return out, fmt.Errorf("public_key is not a SubjectPublicKeyInfo: %w", err)
	}
	switch key := pub.(type) {
	case *ecdsa.PublicKey:
		if key.Curve != elliptic.P256() {
			return out, fmt.Errorf("public_key is an ECDSA key on %s; only P-256 (ES256) is admitted", key.Curve.Params().Name)
		}
		out.Algorithm = SecurityKeyES256
	case ed25519.PublicKey:
		out.Algorithm = SecurityKeyEdDSA
	case *rsa.PublicKey:
		switch bits := key.N.BitLen(); {
		case bits < minSecurityKeyRSABits:
			return out, fmt.Errorf("public_key is an RSA key of %d bits; at least %d are required", bits, minSecurityKeyRSABits)
		case bits > maxSecurityKeyRSABits:
			return out, fmt.Errorf("public_key is an RSA key of %d bits; at most %d are admitted", bits, maxSecurityKeyRSABits)
		}
		out.Algorithm = SecurityKeyRS256
	default:
		return out, fmt.Errorf("public_key is a %T; admitted are P-256 (ES256), Ed25519 (EdDSA) and RSA (RS256)", pub)
	}
	out.Key = pub
	return out, nil
}

// ParsedSecurityKeys decodes every declared key; [AuthBreakGlass.Validate] has refused a configuration where one fails.
func (b *AuthBreakGlass) ParsedSecurityKeys() ([]ParsedSecurityKey, error) {
	out := make([]ParsedSecurityKey, 0, len(b.SecurityKeys))
	for i, k := range b.SecurityKeys {
		p, err := k.Parse()
		if err != nil {
			return nil, fmt.Errorf("auth.break_glass.security_keys[%d] (%s): %w", i, k.Name, err)
		}
		out = append(out, p)
	}
	return out, nil
}

// SecurityKeyNames are the names of the declared keys, in the order of the configuration.
func (b *AuthBreakGlass) SecurityKeyNames() []string {
	out := make([]string, 0, len(b.SecurityKeys))
	for _, k := range b.SecurityKeys {
		out = append(out, k.Name)
	}
	return out
}

// AuthLockout is auth.break_glass.lockout (R-AUTH-038).
type AuthLockout struct {
	Threshold int           `yaml:"threshold" default:"5" validate:"min=1,max=1000"`
	Window    time.Duration `yaml:"window" default:"15m" validate:"min=1m,max=24h"`
	Duration  time.Duration `yaml:"duration" default:"15m" validate:"min=1m,max=24h"`
}

// Validate checks the break-glass username and the timeouts (R-AUTH-007,
// R-AUTH-014), and that an enabled account has a password file: an account that
// could never sign in is a mistake to name at the start.
func (b *AuthBreakGlass) Validate(r *Report) {
	if slices.Contains(ReservedUsernames(), b.Username) {
		r.Add("username", "%q is reserved (anonymous, authenticated, system and me)", b.Username)
	} else if !usernamePattern.MatchString(b.Username) {
		r.Add("username", "%q must match ^[a-z0-9][a-z0-9._@+-]{0,127}$", b.Username)
	}
	if b.Enabled && b.PasswordFile == "" {
		r.Add("password_file", "is required with auth.break_glass.enabled: true (R-AUTH-014)")
	}
	if b.IdleTimeout > b.AbsoluteTimeout {
		r.Add("idle_timeout", "(%s) must not exceed absolute_timeout (%s)", b.IdleTimeout, b.AbsoluteTimeout)
	}
	b.validateSecurityKeys(r)
}

// validateSecurityKeys checks the declared security keys (R-AUTH-048): at most 16; each with a name of the rule, a credential ID and a
// public key of an admitted type; no name and no credential ID twice. Every violation names its key.
func (b *AuthBreakGlass) validateSecurityKeys(r *Report) {
	if n := len(b.SecurityKeys); n > MaxSecurityKeys {
		r.Add("security_keys", "declares %d keys; at most %d are allowed", n, MaxSecurityKeys)
	}
	names, ids := map[string]int{}, map[string]int{}
	for i, k := range b.SecurityKeys {
		at := fmt.Sprintf("security_keys[%d]", i)
		if k.Name != "" {
			at += " (" + k.Name + ")"
		}
		if !securityKeyNamePattern.MatchString(k.Name) || len(k.Name) > maxSecurityKeyName {
			r.Add(at+".name", "%q %s", k.Name, securityKeyNameRuleWords)
		} else if j, dup := names[k.Name]; dup {
			r.Add(at+".name", "%q is the name of security_keys[%d] too; names are unique", k.Name, j)
		} else {
			names[k.Name] = i
		}
		p, err := k.Parse()
		if err != nil {
			r.Add(at, "%v", err)
			continue
		}
		id := string(p.CredentialID)
		if j, dup := ids[id]; dup {
			r.Add(at+".credential_id", "is the credential ID of security_keys[%d] too; one key is declared once", j)
			continue
		}
		ids[id] = i
	}
}
