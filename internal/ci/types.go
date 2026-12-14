package ci

import (
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/ci/profile"
	"github.com/guided-traffic/quader/internal/ci/reason"
	"github.com/guided-traffic/quader/internal/ci/subject"
)

// Reason is a reason name of the exchange or a management `code` (internal/ci/reason).
type Reason = reason.Reason

// Kinds of CI issuer (R-CI-001, R-CI-031): the named kinds and generic, whose recipe names the CI system.
const (
	KindGitLab    = profile.KindGitLab
	KindGitHub    = profile.KindGitHub
	KindBitbucket = profile.KindBitbucket
	KindGeneric   = profile.KindGeneric
)

// Sources of a CI issuer (R-CI-001, Q-CI-16).
const (
	SourceAPI           = "api"
	SourceConfiguration = "configuration"
)

// The tier of administrator mappings.
const TierSystem = "system"

// DelegationTier is the tier of the mappings of one delegation (R-CI-023): "delegation:<id>". Tiers combine by union and
// each is first-match inside, so a delegate's mapping can neither shadow a system mapping nor reduce what it gives.
func DelegationTier(id string) string { return claims.TierDelegationPrefix + id }

// delegationOf returns the delegation ID of a tier, "" for a tier of another kind.
func delegationOf(tier string) string {
	if id, ok := strings.CutPrefix(tier, claims.TierDelegationPrefix); ok {
		return id
	}
	return ""
}

// TierEveryJob is the tier of an issuer's every-job mapping (R-CI-039): at most one mapping, named EveryJobName, whose
// condition {"everyJob": true} matches every token of the issuer. Tiers combine by union, so it shadows no system
// mapping; it reads only, and only on an issuer that is not public.
const (
	TierEveryJob = claims.TierEveryJob
	EveryJobName = claims.EveryJobName
)

// TierProvisioning is the tier of the provisioning choices (R-CI-040, Q-CI-120): mappings an administrator chooses, whose
// principal is "<issuer>/provisioning:<name>", that contribute to a token only when the exchange asks for admin.
const TierProvisioning = claims.TierProvisioning

// ProjectTier is the tier of the mappings of one project (Q-CI-26): "project:<key>". Tiers combine by
// union and each is first-match inside, so a project's mapping can neither shadow a system mapping nor
// another project's.
func ProjectTier(key string) string { return "project:" + key }

// Issuer is a CI issuer as the API and the services read it (R-CI-001, R-CI-002). Durations are
// integer seconds on the wire (ClockSkewSeconds, MaxTTLSeconds); the store keeps intervals.
type Issuer struct {
	ID          string
	Name        string
	Kind        string
	Issuer      string
	Description string
	Enabled     bool

	// DiscoveryURL and JWKSURI are nil for the defaults (<issuer>/.well-known/openid-configuration,
	// the discovery document's jwks_uri).
	DiscoveryURL *string
	JWKSURI      *string

	AllowedAudiences       []string
	ExclusiveAudience      bool
	AllowedAlgorithms      []string
	AllowedTyp             []string
	AllowMissingTyp        bool
	ClockSkewSeconds       int
	RequiredClaims         []string
	PublicIssuer           bool
	PinClaims              []string
	SingleUseSubjectTokens bool
	MaxTTLSeconds          *int64
	CABundleRef            *string
	UseOutboundProxy       bool
	// Recipe is the recipe a generic issuer was made from (R-CI-034), "" for a named kind and for a generic issuer
	// made without one.
	Recipe string
	// ProtectionClaim, RepositoryClaim, RefClaim and EnvironmentClaim are the role claims a generic issuer names
	// (R-CI-031); a named kind's profile fixes them and they are nil there.
	ProtectionClaim  claims.ClaimRef
	RepositoryClaim  claims.ClaimRef
	RefClaim         claims.ClaimRef
	EnvironmentClaim claims.ClaimRef
	// AvailableToProjects is the administrator's approval of the issuer for projects (R-CI-035): only then is it
	// offered to a project's Owner and accepts a project-tier mapping, and only then do its project-tier mappings
	// contribute.
	AvailableToProjects bool
	// BrowseProvider names the provider connection the mapping editor browses the issuer's CI system with (R-CI-038), ""
	// for none.
	BrowseProvider string
	// ToleratedAudiences are globs of audiences that may stand beside Quader's own in aud (R-CI-031).
	ToleratedAudiences       []string
	Source                   string
	RemovedFromConfiguration bool

	// Version is the ETag (R-CI-002). MappingsVersion is internal and never shown in the API; the
	// exchange compares it (R-CI-007, Q-CI-15).
	Version         int64
	MappingsVersion int64
	CreatedAt       time.Time
	UpdatedAt       time.Time

	// MappingCount and Keys are filled by List and Get only.
	MappingCount int
	Keys         *KeySummary
}

// Settings is the part of the issuer the subject-token validation reads (R-CI-004).
func (i Issuer) Settings() subject.Settings {
	return subject.Settings{
		Issuer: i.Issuer, AllowedAudiences: i.AllowedAudiences, ExclusiveAudience: i.ExclusiveAudience,
		AllowedAlgorithms: i.AllowedAlgorithms, AllowedTyp: i.AllowedTyp, AllowMissingTyp: i.AllowMissingTyp,
		ClockSkew: time.Duration(i.ClockSkewSeconds) * time.Second, RequiredClaims: i.RequiredClaims,
		ToleratedAudiences: i.ToleratedAudiences,
	}
}

// Profile is the profile the issuer evaluates with (R-CI-031): its named kind's, or its recipe's with the role claims
// it names.
func (i Issuer) Profile() profile.Profile {
	return profile.Of(i.Kind, i.Recipe, i.ProtectionClaim, i.RepositoryClaim, i.RefClaim, i.EnvironmentClaim)
}

// Facts are the settings the save-time rules of a mapping read (R-CI-005, R-CI-010, R-CI-011, R-CI-032); project is
// the key of the mapping's project, "" for the system tier.
func (i Issuer) Facts(project string) claims.IssuerFacts {
	return claims.IssuerFacts{
		Kind: i.Kind, Issuer: i.Issuer, Roles: i.Profile().Roles, PublicIssuer: i.PublicIssuer, PinClaims: i.PinClaims,
		RequiredClaims: i.RequiredClaims, Project: project,
	}
}

// FactsOf are the facts of a saved mapping of the issuer: those of its project's tier, and for the every-job mapping
// the rules of its tier (R-CI-039), and for a delegation's mapping its tier (R-CI-023).
func (i Issuer) FactsOf(m Mapping) claims.IssuerFacts {
	f := i.Facts(m.Project)
	f.EveryJob = m.Tier == TierEveryJob
	f.Delegation = m.Delegation != ""
	f.Provisioning = m.Choice()
	return f
}

// IssuerInput is the request body of POST and PUT of an issuer (R-CI-002): the full representation.
// A nil optional field takes its default, so a PUT is a full replacement; name and issuer of a PUT
// must equal the stored ones. The read-only members of a GET body are ignored by the decoder.
type IssuerInput struct {
	Name        string
	Kind        string
	Issuer      string
	Description string
	Enabled     *bool

	DiscoveryURL *string
	JWKSURI      *string

	// AllowedAudiences nil: [<server.base_url>, "npm:<host>"] filled at create time (R-CI-001).
	AllowedAudiences       []string
	ExclusiveAudience      *bool
	AllowedAlgorithms      []string
	AllowedTyp             []string
	AllowMissingTyp        *bool
	ClockSkewSeconds       *int
	RequiredClaims         []string
	PublicIssuer           *bool
	PinClaims              []string
	SingleUseSubjectTokens *bool
	MaxTTLSeconds          *int64
	CABundleRef            *string
	UseOutboundProxy       *bool
	// Recipe names the recipe of a generic issuer (R-CI-034); its values fill what the input leaves out.
	Recipe string
	// The role claims of a generic issuer (R-CI-031): nil takes the recipe's, an empty reference names none.
	ProtectionClaim     claims.ClaimRef
	RepositoryClaim     claims.ClaimRef
	RefClaim            claims.ClaimRef
	EnvironmentClaim    claims.ClaimRef
	ToleratedAudiences  []string
	AvailableToProjects *bool
	// BrowseProvider names the provider connection of the picker (R-CI-038): nil takes the one whose host runs the issuer's
	// CI system, "" names none.
	BrowseProvider *string
}

// DeclaredIssuer is an issuer of ci.issuers in the system configuration (R-CI-001, Q-CI-16): the
// same fields in snake_case, applied by `quader migrate` with source "configuration".
type DeclaredIssuer = IssuerInput

// KeyInfo is one key of a stored key set as the key status shows it (R-CI-002).
type KeyInfo struct {
	KID string
	KTY string
	Alg string
	// Ignored keys do not meet the key rules of R-CI-003 and are reported with the reason.
	Ignored       bool
	IgnoredReason string
}

// KeySummary is the short form on the issuer list: the count and the last fetch or error.
type KeySummary struct {
	Usable      int
	Ignored     int
	FetchedAt   *time.Time
	LastError   string
	LastErrorAt *time.Time
}

// KeyStatus is the answer of GET …/keys and POST …/keys/refresh (R-CI-002, R-CI-003). It holds the
// failure class, the HTTP status and the host of a failed fetch, never bytes of a response body.
type KeyStatus struct {
	Issuer        string
	JWKSURI       string
	Keys          []KeyInfo
	FetchedAt     *time.Time
	NextRefreshAt *time.Time
	LastError     string
	LastErrorAt   *time.Time
}

// RefreshTrigger is the trigger label of quader_ci_signing_keys_refresh_total (R-CI-020).
type RefreshTrigger string

// The triggers.
const (
	TriggerScheduled  RefreshTrigger = "scheduled"
	TriggerUnknownKID RefreshTrigger = "unknown_kid"
	TriggerAdmin      RefreshTrigger = "admin"
)

// Mapping is an identity mapping (R-CI-009, R-CI-019). Match, Grants and Options are the wire forms
// of ci_mappings.match, .grants and .options (lowerCamelCase JSON); Grants.Groups holds the names of the
// groups that still exist, GroupIDs their principal IDs, which the stored form keeps (R-CI-013), and so do
// Grants.ServiceAccounts and ServiceAccountIDs for the service accounts (R-CI-024, Q-CI-101).
type Mapping struct {
	ID          string
	IssuerID    string
	Issuer      string // the issuer's name
	PrincipalID string
	// Ref is "ci:<issuer>/<mapping>" (R-CI-009, Q-CI-10).
	Ref  string
	Name string
	Tier string
	// Project is the project key of a project-tier mapping and ProjectID its ID, "" otherwise.
	Project   string
	ProjectID string
	// Delegation is the ID of the delegation of a mapping of the tier "delegation:<id>" (R-CI-023), "" otherwise.
	Delegation string
	Priority   int
	Enabled    bool
	Match      claims.Node
	Grants     claims.Spec
	// GroupIDs are the principal IDs of the groups of Grants.Groups, in the same order; the token's bundle
	// carries them (R-AUTHZ-002: a group created again under a listed name is another principal).
	GroupIDs []string
	// ServiceAccountIDs are the principal IDs of the service accounts of Grants.ServiceAccounts, in the same order
	// (R-CI-024, Q-CI-101): an account deleted and created again under its name is another principal.
	ServiceAccountIDs []string
	MaxTTLSeconds     *int64
	Options           claims.Options
	// Labels are the picker's display texts of the values the condition's pins compare (R-CI-038, Q-CI-84): a
	// repository's or a tenant's ID → its path. Shown beside the ID, never evaluated.
	Labels      map[string]string
	Description string
	Version     int64
	// GrantVersion moves with every edit that is not a pure widening; a token's contribution counts only at the
	// version it was issued at (R-CI-017).
	GrantVersion int64
	CreatedBy    string
	CreatedAt    time.Time
	UpdatedAt    time.Time
	// Unconfirmed is the note of R-CI-032: the case of an issuer without a protection claim when the mapping writes,
	// claims.Confirmed otherwise. Derived on every read of the management API, never stored.
	Unconfirmed claims.UnconfirmedCase
	// policyActions are the actions the policies that list the mapping give it, read with the bindings.
	policyActions []claims.Action
	// Suspended is derived, never stored: a project-tier mapping whose issuer is not available to projects (R-CI-035).
	// It stays as it is and contributes nothing until the issuer is available again.
	Suspended bool
}

// Choice reports whether the mapping is a provisioning choice: a mapping of the provisioning tier (R-CI-040) or a project's
// choice (R-CI-041), the one kind of mapping that names what it administers.
func (m Mapping) Choice() bool { return m.Tier == TierProvisioning || m.Options.Provisioning != nil }

// ProjectChoice reports whether the mapping is a project's provisioning choice (R-CI-041): a mapping of the project's tier
// that administers that project. Its routes are the project's provisioning routes, never those of the project's mappings.
func (m Mapping) ProjectChoice() bool { return m.Project != "" && m.Options.Provisioning != nil }

// PrincipalName is the name of the mapping's principal: "<issuer>/<name>" for a mapping of the system
// tier, "<issuer>/<project>/<name>" for one of a project's tier (R-CI-009, Q-AUTHZ-214).
func (m Mapping) PrincipalName() string {
	return principalNameOf(m.Issuer, m.segment(), nameInTier(m.Tier, m.Name))
}

// nameInTier is the last part of a mapping's principal name: the name, "provisioning:<name>" in the provisioning tier
// (R-CI-040), which no other tier's name can be since a mapping's name holds no ":".
func nameInTier(tier, name string) string {
	if tier == TierProvisioning {
		return claims.ProvisioningPrefix + name
	}
	return name
}

// segment is the middle part of the principal's name: the project key of a project's tier, the tier "delegation:<id>" of a
// delegation's (Q-CI-94), "" for the system and the every-job tier.
func (m Mapping) segment() string {
	if m.Delegation != "" {
		return DelegationTier(m.Delegation)
	}
	return m.Project
}

// ShortName is the mapping's name without its issuer, as the exchange response and the issuance filters
// write it: "<name>", "<project>/<name>" for a mapping of a project's tier, or "delegation:<id>/<name>" for one of a
// delegation's (R-CI-007).
func (m Mapping) ShortName() string {
	if seg := m.segment(); seg != "" {
		return seg + "/" + m.Name
	}
	return nameInTier(m.Tier, m.Name)
}

// MappingOptions are the options of a mapping (R-CI-011, R-CI-012).
type MappingOptions = claims.Options

// MappingInput is the request body of POST and PUT of a mapping (R-CI-019). A nil optional field
// takes its default (enabled true, options deny and false); the name of a
// PUT must equal the stored one.
type MappingInput struct {
	// Issuer names the issuer of a project mapping's create (Q-CI-26); the issuer routes carry it in the
	// path and leave it empty.
	Issuer      string
	Name        string
	Description string
	Priority    int
	Enabled     *bool
	Match       claims.Node
	Grants      claims.Spec
	// GroupIDs are the principal IDs of the groups of Grants.Groups, in the same order; the token's bundle
	// carries them (R-AUTHZ-002: a group created again under a listed name is another principal).
	GroupIDs      []string
	MaxTTLSeconds *int64
	Options       *MappingOptions
	// Labels are the picker's display texts (R-CI-038); nil keeps none.
	Labels map[string]string
}

// MappingResult is a saved mapping with the warnings of its save (R-CI-010, R-CI-011).
type MappingResult struct {
	Mapping  Mapping
	Warnings []claims.Warning
}

// IssuerChoice is what a project Owner sees of an issuer (Q-CI-26): enough to choose one.
type IssuerChoice struct {
	Name         string
	Kind         string
	Issuer       string
	PublicIssuer bool
	// Recipe, PinClaims and the role claims are what a mapping of the issuer needs (R-CI-031).
	Recipe                                                       string
	PinClaims                                                    []string
	ProtectionClaim, RepositoryClaim, RefClaim, EnvironmentClaim claims.ClaimRef
	// BrowseProvider is the provider connection the picker browses the issuer's CI system with (R-CI-038), "" for none.
	BrowseProvider string
}

// MappingSet is the mapping set of one issuer as a replica evaluates it: the enabled and the
// disabled mappings in evaluation order (tier, priority) with the issuer versions they were read at
// (R-CI-009, Q-CI-15). The exchange compares MappingsVersion with the issuer row it locks.
type MappingSet struct {
	IssuerID        string
	IssuerVersion   int64
	MappingsVersion int64
	Mappings        []Mapping

	// conds holds the compiled condition of every mapping by ID, and sorted says Mappings is in evaluation
	// order: the state the copy owns (newMappingSet, Q-CI-49, R-ARCH-032), so an exchange compiles and sorts
	// nothing. A set built by hand has neither; Select then compiles and sorts per call.
	conds  map[string]claims.Condition
	sorted bool
}

// newMappingSet is a mapping set as a replica holds it: the mappings in evaluation order, each condition compiled
// once (Q-CI-49).
func newMappingSet(issuerID string, issuerVersion, mappingsVersion int64, ms []Mapping) MappingSet {
	ordered := slices.Clone(ms)
	sortMappings(ordered)
	conds := make(map[string]claims.Condition, len(ordered))
	for _, m := range ordered {
		conds[m.ID] = claims.CompileCondition(m.Match)
	}
	return MappingSet{IssuerID: issuerID, IssuerVersion: issuerVersion, MappingsVersion: mappingsVersion, Mappings: ordered, conds: conds, sorted: true}
}

// ordered returns the mappings in evaluation order; the slice of a set that is sorted is shared and never changed.
func (s MappingSet) ordered() []Mapping {
	if s.sorted {
		return s.Mappings
	}
	out := slices.Clone(s.Mappings)
	sortMappings(out)
	return out
}

// condition returns the compiled condition of a mapping of the set, compiling it when the set holds none.
func (s MappingSet) condition(m Mapping) claims.Condition {
	if c, ok := s.conds[m.ID]; ok {
		return c
	}
	return claims.CompileCondition(m.Match)
}

// Actor is who performs a management write: the caller of the request, as the audit event records
// it, the same value the project service takes (internal/project).
type Actor = authz.Subject

// OnlyTier returns the set restricted to the mappings of one tier, for the dry run of a project
// administrator, who must not see the trace of any other tier (Q-CI-26).
func (s MappingSet) OnlyTier(tier string) MappingSet {
	out := s
	out.Mappings = nil
	for _, m := range s.Mappings {
		if m.Tier == tier {
			out.Mappings = append(out.Mappings, m)
		}
	}
	return out
}
