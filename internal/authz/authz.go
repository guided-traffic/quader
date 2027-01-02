package authz

import (
	"context"

	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/repository"
)

// Action is a repository action (R-AUTHZ-006). No action implies another.
type Action string

// The repository actions.
const (
	Read      Action = "read"
	Annotate  Action = "annotate"
	Deploy    Action = "deploy"
	Overwrite Action = "overwrite"
	Delete    Action = "delete"
	Manage    Action = "manage"
)

// Capability is a system capability (R-AUTHZ-010). The same names are the system
// scope items of R-AUTH-025 and the values of x-quader-permission.
type Capability string

// The capabilities of R-AUTHZ-010.
const (
	ContentBypass         Capability = "content:bypass"
	IdentitiesRead        Capability = "identities:read"
	IdentitiesWrite       Capability = "identities:write"
	PoliciesRead          Capability = "policies:read"
	PoliciesWrite         Capability = "policies:write"
	RolesRead             Capability = "roles:read"
	RolesWrite            Capability = "roles:write"
	CIRead                Capability = "ci:read"
	CIWrite               Capability = "ci:write"
	TokensRead            Capability = "tokens:read"
	TokensRevoke          Capability = "tokens:revoke"
	RepositoriesRead      Capability = "repositories:read-config"
	RepositoriesWrite     Capability = "repositories:write-config"
	ProjectsRead          Capability = "projects:read"
	ProjectsWrite         Capability = "projects:write"
	WebhooksRead          Capability = "webhooks:read"
	WebhooksWrite         Capability = "webhooks:write"
	SettingsRead          Capability = "settings:read"
	SettingsWrite         Capability = "settings:write"
	SecuritySettingsWrite Capability = "security-settings:write"
	AuditRead             Capability = "audit:read"
	EndpointsRead         Capability = "endpoints:read"
	EndpointsWrite        Capability = "endpoints:write"
	// ContentMetadataRead is read on the metadata of every repository (request
	// kinds metadata and search: package lists, versions, the format's documents,
	// search, the package pages) and never on an artifact (Q-AUTHZ-172). Unlike
	// content:bypass it is a system scope item, and a token's repository scope
	// narrows it like a grant (R-AUTHZ-013).
	ContentMetadataRead Capability = "content:metadata-read"
	// VulnerabilitiesTriage changes the status of vulnerability findings, which sets, lifts or restores download
	// blocks (R-VULN-013, Q-VULN-8, Q-VULN-20). It is effective only together with read on the finding's repository or
	// content:metadata-read (R-VULN-019), no repository action grants it, and it is a system scope item, so a token's scope
	// can carry it (R-AUTHZ-013). admin, auditor and security-admin hold it (Q-VULN-27).
	VulnerabilitiesTriage Capability = "vulnerabilities:triage"
	// LimitsRead reads the download limits: profiles, rules, ceilings, the mode, project maxima, blocks and the explanation
	// of any subject; LimitsWrite changes them and raises above the instance (owner, decision 14); UsageRead reads every
	// subject's usage (R-AUTHZ-040). An Owner of a project holds none of them: its rights over its project's limits come from
	// its role through the declarations of R-API-082.
	LimitsRead  Capability = "limits:read"
	LimitsWrite Capability = "limits:write"
	UsageRead   Capability = "usage:read"
)

// RequestKind is the request kind of the request descriptor (R-REPO-003); the
// catalog owns the type, so a format and the decision point name one.
type RequestKind = catalog.RequestKind

// The request kinds.
const (
	KindArtifact = catalog.KindArtifact
	KindMetadata = catalog.KindMetadata
	KindSearch   = catalog.KindSearch
	KindWrite    = catalog.KindWrite
	KindOther    = catalog.KindOther
)

// Subject is what authentication hands to authorization for one request
// (Model at a glance): who, which groups, the ceiling the credential puts on
// them, and the endpoint the request arrived on. It is built by
// internal/api/edge.SubjectFrom from caller.Principal and the listener's
// endpoint; the architecture test refuses a Subject built anywhere else
// (R-EP-013, Q-EP-20).
//
// Whether the subject holds a system role is not a field: Decide and Require
// derive it from role bindings, the scope and Kind (a break-glass subject holds
// admin without a binding, R-AUTHZ-010).
type Subject struct {
	Anonymous bool
	Kind      principal.Kind
	// ID is the principal-table ID; empty when anonymous.
	ID   string
	Name string
	// Groups were resolved at request time by the authentication stage.
	Groups []principal.GroupRef
	// Mappings are the CI identity mapping references ("ci:<issuer>/<mapping>") recorded on a CI
	// token at exchange (R-AUTHZ-002); the principal set of a CI subject.
	Mappings []string
	// CI is the frozen use-time bundle of a CI token (R-AUTHZ-014, Q-CI-17): its inline grants,
	// groups and project identity. Nil for every other subject. It travels with the token cache
	// entry, so reading it costs no query (R-AUTHZ-015).
	CI *claims.Frozen
	// CIPrincipals are the principals the bundle names besides its mappings, the triggering users and the service accounts of
	// R-CI-024, as the authentication stage read them from the principal cache at the request (Q-AUTH-666): their status, external
	// flag and groups are live, their IDs frozen. A principal the cache did not know is absent and gives nothing. Nil for every
	// subject without such a bundle.
	CIPrincipals []CIPrincipal
	// Scope is the credential's ceiling; nil means none (sessions).
	Scope *scope.Scope
	// Endpoint is the name of the endpoint whose listener accepted the request
	// (R-EP-002). It selects the exposure ceiling of every decision on this
	// subject (R-EP-013, Q-EP-20 (b)), so a decision keeps the ceiling of the
	// request on a detached context, in a collapsed single-flight and in a
	// fanned-out probe alike: the subject travels with the decision, the context
	// may not. Empty only for a subject no request carries (a job, a command, a
	// test), which has no ceiling. Nothing reads it from request data.
	Endpoint string
	// CacheFill is the cache_fill setting of that endpoint (R-EP-019), set by the
	// same conversion from the same endpoint: with Endpoint set and CacheFill
	// false no subject passes the populate check (R-AUTHZ-008), so a request on
	// an endpoint that does not fill caches never makes quader contact an
	// upstream, also in a collapsed or fanned-out decision (Q-AUTHZ-153). A
	// subject without an endpoint has no such ceiling.
	CacheFill bool
	// ExposureRules says that the endpoint serves under exposure rules (R-EP-012), set by the same conversion from the same endpoint:
	// no answer to the subject names a member of a virtual repository there (R-EP-018). It words answers and decides nothing, the
	// ceiling reads Endpoint. Whoever answers a request reads it here, so no caller can forget to say it. A job's subject, which
	// answers nobody, does not carry it.
	ExposureRules bool
	// TokenID and SessionID identify the credential for audit.
	TokenID   string
	SessionID string
	// AuthMethod is how the credential was presented (session, bearer, basic,
	// api_key), for the actor of an audit event; empty when unknown.
	AuthMethod string
	// External is the user's status as the authentication stage resolved it with the status and the groups: its own flag or
	// a group that marks its members external (R-AUTH-044); it makes a user subject, through its session and through each of its tokens, not internal (R-AUTHZ-030).
	// Set by edge.SubjectOf only.
	External bool
	// MinEpoch is the value of the Quader-Authz-Min-Epoch header (R-AUTHZ-032); zero
	// when absent.
	MinEpoch int64
	// SystemRepo is the repository the credential of a system subject names (Kind system, system.go): the one entry of a
	// scan token's grant (R-OCI-037). Set by edge.SubjectOf only; zero for every other subject.
	SystemRepo qname.Repo
	// Bastion is the principal ID of the Bastion registration the request came through: a forward the recognition stage recognized,
	// the caller of a Bastion's check, the renderer of a Bastion's catalogue (R-AUTHZ-043, Q-AUTHZ-342). It selects the distribution
	// ceiling of every decision on this subject, as Endpoint selects the exposure, so it travels with the decision on any context.
	// Set by edge.SubjectOf only; empty for every request at the main installation's own door.
	Bastion string
	// CertSerial is the serial of the certificate subject's client certificate (Kind certificate, formats/clamav.md R-CLAMAV-010), which
	// its audit events name (Q-CLAMAV-12). Set by edge.SubjectOf only; empty for every other subject.
	CertSerial string
	// Link is the one file the link subject reads (Kind link, R-AUTHZ-044): nil for a link that opens nothing, which reads nothing. Set
	// by edge.SubjectOf only; nil for every other subject.
	Link *LinkTarget
	// Narrowed is what the principal lost between the request's authentication and the commit-time re-check of its write, which
	// renews the groups and the external status ([Subject.Renewed], identity-and-authentication.md Q-AUTH-612): a refusal that only
	// this loss causes names it. Nil for every subject that was not renewed or lost nothing.
	Narrowed *Narrowing
}

// Shown is the repository an answer to the subject names where holder answered a read of addressed: the holder, and on an endpoint with
// exposure rules the addressed repository, whoever asks (R-EP-018). The zero addressed name is a read of the holder itself.
func (s Subject) Shown(addressed, holder qname.Repo) qname.Repo {
	if s.ExposureRules && !addressed.IsZero() {
		return addressed
	}
	return holder
}

// Narrowing is what the principal of a request lost while its write's body arrived: the groups it is no longer a member of, and
// whether it became external (R-AUTH-044).
type Narrowing struct {
	Left     []principal.GroupRef
	External bool
}

// LinkTarget is the file a link opens (storage.md R-STOR-112): the repository, the item's path and the link's creator, whose access
// decides whether the link opens it (Q-STOR-645, link.go).
type LinkTarget struct {
	Repo    qname.Repo
	Path    string
	Creator *LinkCreator
}

// Coordinate is the authorization view of the request descriptor (R-REPO-003).
type Coordinate struct {
	// Repository is the name addressed by the client.
	Repository qname.Repo
	Class      repository.Class
	Format     string
	Kind       RequestKind
	// Path is the canonical path (R-AUTHZ-005); Package is the normalized
	// package name; both may be empty.
	Path    string
	Package string
	// Version is the normalized version of a coordinate that names one version
	// of a package (R-EP-012); empty for a package document, a path of a
	// format without versions and a repository-level coordinate.
	Version string
	// Actions are the actions the operation needs, e.g. {Deploy, Overwrite}.
	Actions []Action
	// Addressed is the repository the client named when Repository is a member
	// that resolution consults (R-AUTHZ-015 WithRepo); empty means Repository.
	// Exposure is decided on the addressed repository (Q-EP-11).
	Addressed qname.Repo
	// Part is the part of the repository the coordinate reads (R-AUTHZ-034). The zero value is the artifacts, so every
	// coordinate keeps its meaning; a coordinate with PartWiki asks only Read, any other action is a programming error and
	// is refused.
	Part Part
	// Listing marks a read of what lies in a repository rather than of one file the caller addressed: the listing of a folder or of
	// the root (the directory index of /files/, children), the description of an item and its statistics. It is a metadata read in
	// every other respect; only on an unlisted repository does it matter, where a level never reads it (R-GENERIC-018).
	Listing bool
}

// Outcome is the class of a decision, one per row of R-AUTHZ-016's table.
type Outcome int

// The outcomes. Deny* values are refusals.
const (
	// Allow admits the request.
	Allow Outcome = iota
	// DenyUnauthenticated: 401 with the challenge of R-AUTH-002.
	DenyUnauthenticated
	// DenyHidden: 404 byte-identical to a missing resource (read-type requests,
	// exposure).
	DenyHidden
	// DenyVisible: 403 naming the missing action (write-type requests and
	// management operations).
	DenyVisible
	// DenyStale: 503 authz_stale with Retry-After (the grant index is not
	// confirmed current).
	DenyStale
	// DenyEpochUnknown: 412 authz_epoch_unknown (Quader-Authz-Min-Epoch names an
	// epoch the database has not reached, R-AUTHZ-032).
	DenyEpochUnknown
)

// Decision is the result of Decide.
type Decision struct {
	Outcome Outcome
	// Reason is a stable reason code of R-AUTHZ-029; empty on Allow.
	Reason string
	// Missing is the first required action that was refused, for the 403 text.
	Missing Action
	// Epoch is the epoch of the index that decided (R-AUTHZ-032).
	Epoch int64
	// Target names the coordinate the caller sent, for the text of a 403: the
	// repository, and the package or path when there is one. It never holds
	// anything the caller did not send.
	Target string
	// Sources names what allowed the request on Allow: policy names, "role:admin"
	// for content:bypass (R-AUTHZ-029).
	Sources []string
	// AskedBy is whose act the system recorded an allowed write for; the zero value for every write a caller makes itself.
	AskedBy AskedBy
	// narrowed is the loss of a renewed subject that alone refused the decision ([Subject.Narrowed]), with the principal's name:
	// the 403 names it. Nil for every other decision.
	narrowed *Narrowing
	who      string
	// reserved is the reservation that refused an ownership check (R-AUTHZ-018 rule 1): the 403 is name_reserved and names its
	// pattern. Nil for every other decision.
	reserved *reservedBy
	// spelling is the claimed name of another spelling whose owners refused an ownership check (R-AUTHZ-018 rule 1), for the audit
	// event; the 403 does not name it, since the caller need not be able to read it (R-AUTHZ-016). "" for every other decision.
	spelling string
	// noTarget says that the write was refused because the virtual repository it was addressed to has no deploy target
	// ([Decision.NoDeployTarget]).
	noTarget bool
}

// AskedBy is a principal whose act made the system do something, with the trace ID of its request, "" for a job's. The event of what the
// system did names both (R-AUTHZ-008).
type AskedBy struct {
	Principal audit.Actor
	TraceID   string
}

// AskedBy is the subject as the one whose act, in the request with the trace ID, made the system do something.
func (s Subject) AskedBy(traceID string) AskedBy {
	return AskedBy{Principal: actorOf(s), TraceID: traceID}
}

// NoDeployTarget reports that the decision refused a write because the virtual repository it was addressed to has no deploy target
// (R-AUTHZ-009 rule 5): the repository is read-only, not the caller short of a grant. Only a caller with a credential that the virtual
// repository's gate let through gets such a refusal, so its error, 405 no_deploy_target (R-REPO-021, Q-REPO-549), tells nothing the caller could not read;
// every other caller keeps the 403 or 404 of R-AUTHZ-016.
func (d Decision) NoDeployTarget() bool { return d.noTarget }

// Decider is the decision point as a request uses it (R-AUTHZ-015
// `index.ForRequest`): a request takes its index once with Begin and asks every
// question of it with the …On forms, so all of them are answered on one index
// and a swap of the installed index never changes the decisions of one request
// (R-AUTHZ-028). The ceiling of the subject's endpoint is applied by every
// question (R-EP-013); the context carries deadlines and cancellation, never
// authority. *Engine implements it.
//
// The edge holds the index and the subject of a request in internal/api/edge
// (Access); a format receives them in its request. Jobs and commands, which
// have no request to share an index with, use the [Authorizer] forms.
type Decider interface {
	// Begin returns the index a request decides on: it waits for a confirmed
	// index or for the epoch of Quader-Authz-Min-Epoch, and first makes the keys
	// known (R-ARCH-011 step 2, R-API-052). The error is the refusal: 503
	// authz_stale or 412 authz_epoch_unknown.
	Begin(ctx context.Context, sub Subject, names ...qname.Repo) (*Index, error)
	// Know advances a request to a newer index when it learns a key the index
	// does not hold (R-ARCH-011 step 2); the request decides every later question
	// on the index returned. An index that holds the key is returned as it is.
	Know(ctx context.Context, idx *Index, sub Subject, key qname.Repo) (*Index, error)
	// DecideOn decides every action of the coordinate (R-AUTHZ-015); the request
	// proceeds only if it is allowed. The caller turns a refusal into the status
	// of R-AUTHZ-016.
	DecideOn(ctx context.Context, idx *Index, sub Subject, c Coordinate) Decision
	// ReadableOn filters repository keys to those the subject may read, in the
	// order given, for listings and search (R-AUTHZ-016). An error is a refusal to
	// decide.
	ReadableOn(ctx context.Context, idx *Index, sub Subject, keys []qname.Repo) ([]qname.Repo, error)
	// ExposedOn filters repository keys to those the subject's endpoint exposes
	// for read, whatever the subject's grants (R-EP-014, Q-EP-12).
	ExposedOn(idx *Index, sub Subject, keys []qname.Repo) []qname.Repo
	// PathsAllowedOn decides one action for many paths of one repository, the
	// listing form of DecideOn; it writes no audit event. classify completes the
	// coordinate of each path with what the repository's format makes of it
	// (R-EP-014); nil leaves the paths without a package.
	PathsAllowedOn(ctx context.Context, idx *Index, sub Subject, base Coordinate, a Action, paths []string, classify Classifier) ([]bool, error)
	// RequireOn checks a system capability for a management operation (R-API-008):
	// 401 for an anonymous subject, 403 otherwise; it runs before any lookup.
	RequireOn(ctx context.Context, idx *Index, sub Subject, permission string) error
	// HoldsOn reports whether the subject holds a permission as RequireOn would
	// decide it, as a question: nothing is audited or counted as a denial.
	HoldsOn(idx *Index, sub Subject, permission string) bool
	// CheckOn evaluates the subject's own rights for up to MaxChecks coordinates
	// (R-AUTHZ-023); it audits nothing.
	CheckOn(idx *Index, sub Subject, items []CheckItem) ([]bool, error)
	// MayPopulateOn asks the populate check of R-AUTHZ-008 for a coordinate of a
	// remote repository: read, the repository's cacheFillAction, not the session
	// cookie, and an endpoint that fills caches (R-EP-019). It is a question:
	// nothing is audited, so the caller that serves what the cache holds instead
	// asks it. A refused read comes back as that refusal (404 stays 404).
	MayPopulateOn(ctx context.Context, idx *Index, sub Subject, c Coordinate) Decision
	// PopulateOn is the populate check as a request's refusal: the decision of
	// MayPopulateOn, counted and, when refused, audited as authz.denied with
	// deny.populate (403 populate_not_permitted). The caller that has nothing to
	// serve without a fetch asks it; the allowed populate is recorded with
	// RecordAllowed in the fill transaction.
	PopulateOn(ctx context.Context, idx *Index, sub Subject, c Coordinate) Decision
	// MembershipsOn lists the projects the subject is a member of with the role in
	// force for its credential, on the index the request decides on (Q-AUTHZ-207).
	MembershipsOn(idx *Index, sub Subject) []Membership
	// RoleOn returns the subject's role in the named project in force for its
	// credential (an Owner through a credential that may not administer holds
	// ProjectRoleMaintainer), ProjectRoleNone for no membership and for an unknown
	// project alike; it is a question and audits nothing (Q-AUTHZ-215).
	RoleOn(idx *Index, sub Subject, project string) ProjectRole
	// OwnsOn asks whether the subject may administer the named project: an Owner of
	// it through a session or a token with admin: true (Q-AUTHZ-208); it is a
	// question and audits nothing. An unknown project is false, as is one the subject
	// is no Owner of, so the answer does not tell them apart.
	OwnsOn(idx *Index, sub Subject, project string) bool
	// ProjectWideOn returns the actions the subject holds on every repository of the named project, those of today and
	// those created later: the actions of its role in force there, when its credential's scope does not narrow it by
	// repository (a session, a token that inherits); none otherwise. It is a question and audits nothing (R-CI-019,
	// Q-CI-98: what a project's Maintainer may grant to a CI mapping through a pattern, a template or a policy).
	ProjectWideOn(idx *Index, sub Subject, project string) ActionSet
	// WikiReadableOn reports whether the subject may read the wiki of the coordinate's package in its repository, on the index
	// the request decides on (R-AUTHZ-034): the question form of a wiki read. Nothing is audited or counted. A handler asks it
	// before it puts a wiki member into a document whose artifacts it serves, and leaves the member out on false.
	WikiReadableOn(idx *Index, sub Subject, c Coordinate) bool
	// MemberUsableOn is MemberUsable of R-AUTHZ-015 for a member of the virtual
	// repository the coordinate addresses: read says the resolver may consult the
	// member, fill that it may also populate the member's cache (a remote member
	// only). Whether the member needs its upstream for the coordinate is the
	// resolver's to know; a member it may not use is skipped silently.
	MemberUsableOn(ctx context.Context, idx *Index, sub Subject, member qname.Repo, c Coordinate) (read, fill bool)
	// RecordAllowed records an allowed write or populate in the transaction of the
	// change (R-AUTHZ-029), with the decision the writer acted on.
	RecordAllowed(ctx context.Context, tx meta.Tx, sub Subject, c Coordinate, d Decision) error
	// RecordRefused records a change that its service or its handler refused with 403 after the decision point had admitted it
	// (R-AUTHZ-029, Q-AUTHZ-15550). The caller asks it once for the answer of a request, outside the transaction that rolled back.
	RecordRefused(ctx context.Context, idx *Index, sub Subject, c audit.RefusedChange)
}

// Authorizer is the decision point for a caller that has no request to share an
// index with, a job or a command: each call takes the installed index at that
// moment, as Begin and the matching …On form of [Decider] would. A request
// handler uses [Decider].
type Authorizer interface {
	// Decide runs for every coordinate of an operation; it proceeds only if every
	// coordinate is allowed (R-AUTHZ-015). The caller turns a refusal into the
	// status of R-AUTHZ-016.
	Decide(ctx context.Context, sub Subject, c Coordinate) Decision
	// Readable filters repository keys to those the subject may read, for
	// listings and search (R-AUTHZ-016: listings contain only what the subject
	// may read).
	Readable(ctx context.Context, sub Subject, keys []qname.Repo) ([]qname.Repo, error)
	// Require checks a system capability for a management operation. A refusal
	// is an *errs.Error: 401 for an anonymous subject, 403 otherwise
	// (R-API-008). It runs before any lookup, so it does not depend on whether
	// the addressed object exists.
	Require(ctx context.Context, sub Subject, permission string) error
}

// Prober answers whether a subject holds a permission without recording a denial:
// the question of a handler that chooses between two answers and of the rate
// limit that exempts administrators (R-AUTHZ-029: only a refusal of an operation
// is audited). *Engine implements it next to [Authorizer].
type Prober interface {
	Holds(ctx context.Context, sub Subject, permission string) (bool, error)
}
