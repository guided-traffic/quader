package config

import (
	"strings"
	"time"
)

// The sections of the M1 areas (docs/developer/m1-contracts.md). Each struct is
// empty until its owner fills it inside its own markers; the field of the
// section in [Config] exists from the start so that parallel work only adds
// fields here and never edits the aggregate. Add the doc, default and validate
// tags like the sections around them, and run `make generate` for schema.json.

// Auth is the auth section (R-AUTH-004 to R-AUTH-040): providers, sessions,
// tokens, break-glass, rate limits. The identity and the login keys sit inside
// their own markers.
type Auth struct {
	// >>> M1 identity

	// RevocationBound is how long a replica may answer from its auth caches
	// after its last change-log poll started (R-AUTH-023, Q-AUTH-10).
	RevocationBound time.Duration `yaml:"revocation_bound" default:"2s" validate:"min=500ms,max=10s" doc:"Revocation bound; at least 2 x cluster.epoch_poll_interval."`
	Tokens          AuthTokens    `yaml:"tokens"`
	Users           AuthUsers     `yaml:"users"`
	Clients         AuthClients   `yaml:"clients"`
	RateLimit       AuthRateLimit `yaml:"rate_limit"`
	// CLILogin is the browser login of command-line tools (R-AUTH-034, R-AUTH-036).
	CLILogin AuthCLILogin `yaml:"cli_login"`
	// SCIM is the SCIM 2.0 provisioning of R-AUTH-039; the type and its validation are in auth_identity.go.
	SCIM AuthSCIM `yaml:"scim"`

	// <<< M1 identity

	// >>> M1 login
	// OIDC, LoginPage, Sessions and BreakGlass are the login keys; their types are
	// in login.go (R-AUTH-004 to R-AUTH-014).
	OIDC       AuthOIDC       `yaml:"oidc"`
	LoginPage  AuthLoginPage  `yaml:"login_page"`
	Sessions   AuthSessions   `yaml:"sessions"`
	BreakGlass AuthBreakGlass `yaml:"break_glass"`
	// <<< M1 login
}

// Authz is the authz section (R-AUTHZ-010, R-AUTHZ-017, R-AUTHZ-028, R-AUTHZ-029):
// hiding, cache bounds, audit of reads, declared role bindings. WP1.3 owns it.
type Authz struct {
	// >>> M1 authz

	HideExistence bool       `yaml:"hide_existence" default:"true" doc:"A refused read answers 404, indistinguishable from a missing resource (R-AUTHZ-016, R-AUTHZ-017); false answers 403 for a resource that exists, for troubleshooting only. A repository's hideExistence overrides it."`
	Cache         AuthzCache `yaml:"cache"`
	Audit         AuthzAudit `yaml:"audit"`
	// RoleBindings are the system role bindings this file declares (R-AUTHZ-010,
	// Q-AUTHZ-170); the type and its validation are in authz.go.
	RoleBindings []AuthzRoleBinding `yaml:"role_bindings" default:"[]" doc:"System role bindings declared here (R-AUTHZ-010, Q-AUTHZ-170): quader migrate applies them with source configuration and removes the configuration bindings no longer listed; the API and the UI show them read-only. Each entry names role and exactly one of group, user and service_account. Whoever controls the membership of a declared IdP group holds the role."`

	// <<< M1 authz
}

// API is the api section (R-API-016 to R-API-022): body limits, page size,
// idempotency retention, CORS, rate limits. WP1.6 owns it.
type API struct {
	// >>> M1 api
	PageSizeDefault           int           `yaml:"page_size_default" default:"50" validate:"min=1" doc:"limit of a list request that sends none (R-API-010)."`
	PageSizeMax               int           `yaml:"page_size_max" default:"500" validate:"min=1" doc:"Largest limit; a larger one is clamped to it (R-API-010)."`
	IdempotencyRetention      time.Duration `yaml:"idempotency_retention" default:"24h" validate:"min=1m" doc:"How long the outcome of an Idempotency-Key is replayed (R-API-014)."`
	MaxRequestBodyBytes       ByteSize      `yaml:"max_request_body_bytes" default:"1MiB" validate:"min=1KiB" doc:"Largest JSON request body of /api/v1/; larger answers 413 (R-API-017)."`
	MaxConfigurationBodyBytes ByteSize      `yaml:"max_configuration_body_bytes" default:"4MiB" validate:"min=1KiB" doc:"Largest YAML configuration body (R-API-017)."`
	HandlerTimeout            time.Duration `yaml:"handler_timeout" default:"25s" validate:"min=1s" doc:"Longest a synchronous /api/v1/ handler may take before its answer starts; a longer one is cut off with 503 handler_timeout. Event streams and transfers whose length decides their time are exempt (R-API-017). On a role that serves /api/v1/ at most server.shutdown_timeout, set, derived from the grace period or its 25 s default, so a drain never cuts a request its bound still lets run."`
	CORS                      APICORS       `yaml:"cors"`
	RateLimits                APIRateLimits `yaml:"rate_limits"`
	// <<< M1 api
}

// Validate checks the cross-field rules of the section.
func (a *API) Validate(r *Report) {
	if a.PageSizeDefault > a.PageSizeMax {
		r.Add("page_size_default", "must not exceed page_size_max (is %d, page_size_max is %d)", a.PageSizeDefault, a.PageSizeMax)
	}
	for i, o := range a.CORS.AllowedOrigins {
		if !validOrigin(o) {
			r.Add("cors.allowed_origins", "entry %d (%q) must be an exact origin: scheme://host[:port], no path, no wildcard", i, o)
		}
	}
}

// validOrigin reports whether s is an exact web origin without wildcard.
func validOrigin(s string) bool {
	scheme, rest, ok := strings.Cut(s, "://")
	if !ok || (scheme != "http" && scheme != "https") || rest == "" {
		return false
	}
	return !strings.ContainsAny(rest, "*/?#@ ")
}

// APICORS enables cross-origin access for requests that carry an Authorization
// header (R-API-018). Credentials are never allowed cross-origin.
type APICORS struct {
	AllowedOrigins []string `yaml:"allowed_origins" default:"[]" doc:"Exact origins (scheme://host[:port]), no wildcards. Empty: CORS is off and no Access-Control-Allow-* header is sent."`
}

// APIRateLimits are the general rate-limit classes of /api/v1/ and /files/
// (R-API-016). Each value is the budget of one bucket across the whole
// installation (R-ARCH-034).
type APIRateLimits struct {
	Enabled      bool                  `yaml:"enabled" default:"true"`
	ExemptAdmins bool                  `yaml:"exempt_admins" default:"false" doc:"Callers who hold the admin capability bypass the limits."`
	Read         APIRateLimitRead      `yaml:"read"`
	Write        APIRateLimitWrite     `yaml:"write"`
	Anonymous    APIRateLimitAnonymous `yaml:"anonymous"`
	Image        APIRateLimitImage     `yaml:"image"`
	// The class of the unsafe methods on the protocol paths (R-API-016), with buckets of its own; it
	// refuses in enforce only (Q-LIM-4, Q-LIM-27).
	PackageWrite APIRateLimitPackageWrite `yaml:"package_write"`
}

// APIRateLimitRead is the class of safe methods (R-API-016, limiter api_read).
type APIRateLimitRead struct {
	RequestsPerSecond float64 `yaml:"requests_per_second" default:"50" validate:"min=0.001" doc:"Sustained rate; the window is burst divided by this, at least 1s."`
	Burst             int     `yaml:"burst" default:"200" validate:"min=1" doc:"Most requests one window admits."`
}

// APIRateLimitWrite is the class of unsafe methods (R-API-016, limiter api_write).
type APIRateLimitWrite struct {
	RequestsPerSecond float64 `yaml:"requests_per_second" default:"10" validate:"min=0.001"`
	Burst             int     `yaml:"burst" default:"50" validate:"min=1"`
}

// APIRateLimitAnonymous is the class of requests without credentials, keyed by
// client address (R-API-016, limiter api_anonymous).
type APIRateLimitAnonymous struct {
	RequestsPerSecond float64 `yaml:"requests_per_second" default:"5" validate:"min=0.001"`
	Burst             int     `yaml:"burst" default:"20" validate:"min=1"`
}

// APIRateLimitImage is the class of the reads of a picture (R-API-016, R-API-055, limiter
// api_image), keyed by principal, or by client address without credentials.
type APIRateLimitImage struct {
	RequestsPerSecond float64 `yaml:"requests_per_second" default:"50" validate:"min=0.001"`
	Burst             int     `yaml:"burst" default:"400" validate:"min=1" doc:"Most pictures one window admits: a page of a list asks for one per row, and a browser keeps each."`
}

// APIRateLimitPackageWrite is the class of unsafe methods on the package protocols
// (R-API-016, limiter api_package_write): publish, unpublish, dist-tags, a registry's manifest; in
// enforce only (Q-LIM-4). It counts what publishes: a route that is a step of an upload and
// the registry's token request are not counted, so a push costs a unit per manifest and a model its commit and the few requests that prepare it (R-LIM-005).
type APIRateLimitPackageWrite struct {
	RequestsPerSecond float64 `yaml:"requests_per_second" default:"10" validate:"min=0.001"`
	Burst             int     `yaml:"burst" default:"1600" validate:"min=1" doc:"Most writes one window admits. It counts what publishes: a registry push is one per manifest, a model its commit and the few requests that prepare it; the uploads of layers and files are not counted."`
}

// Repositories is the repositories section (R-REPO-009 to R-REPO-015): the batch
// limit, virtual depth. WP1.4 owns it.
type Repositories struct {
	// >>> M1 repository

	LookupWait time.Duration `yaml:"lookup_wait" default:"5s" validate:"min=100ms" doc:"How long a request for a repository key that PostgreSQL knows and the snapshot does not waits for the change-log poll before it answers 503 (R-ARCH-011 step 2)."`

	// <<< M1 repository

	BatchLimit int `yaml:"batch_limit" default:"100" validate:"min=1,max=1000" doc:"The most entries one batch operation on repositories may name: batch-create, batch-update, batch-get and batch-delete answer 400 batch_too_large above it (R-REPO-014)."`

	// >>> M2 virtual

	MaxVirtualMembers int `yaml:"max_virtual_members" default:"100" validate:"min=1,max=10000" doc:"The most members one virtual repository may list (R-REPO-017)."`

	MaxVirtualDepth int `yaml:"max_virtual_depth" default:"5" validate:"min=1,max=16" doc:"The most virtual repositories that may stand inside each other, the outermost counted: 1 lets no virtual repository be a member of another, 5 lets five stand nested. A save that would nest deeper answers 422 virtual_too_deep (R-REPO-018)."`

	// <<< M2 virtual

	// UpstreamAccounts is keyed by the key of a repository of the project upstream, the way signatures.anchors is keyed by the
	// anchor's key: a map of structs may nest, a list element may not (R-ARCH-020).
	UpstreamAccounts map[string]UpstreamAccount `yaml:"upstream_accounts" default:"{}" doc:"Accounts of the repositories of the built-in project upstream (the presets and scanner-trivy), keyed by the repository's key (R-REPO-077). Each entry names auth_mode (basic, the default, or bearer), username_file (basic only) and password_file, absolute paths read at every use and never at load, and secret_name, the Kubernetes Secret the admin page names. quader migrate applies the map: it removes an account an administrator stored and records the change; the API and the UI show the account read-only. A missing, empty or unreadable file fails that repository's fetches with 502 upstream_secret_unavailable and stops no role. In the chart, secrets.upstreamAccounts renders this map. As an environment variable the map is JSON, for example QUADER_REPOSITORIES_UPSTREAM_ACCOUNTS='{\"docker-hub\":{\"username_file\":\"/run/secrets/docker-hub/username\",\"password_file\":\"/run/secrets/docker-hub/password\"}}'."`
}
