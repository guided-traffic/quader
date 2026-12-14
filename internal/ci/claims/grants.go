package claims

import (
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/ci/reason"
)

// Action is an action of an inline grant (R-CI-013). `manage` is never grantable to a CI token and
// has no constant here: a spec that names it is refused with 422 action_not_allowed.
type Action string

// The actions an inline grant may hold.
const (
	Read      Action = "read"
	Annotate  Action = "annotate"
	Deploy    Action = "deploy"
	Overwrite Action = "overwrite"
	Delete    Action = "delete"
)

// Writes reports whether the action changes content (`deploy`, `overwrite`, `delete`): the actions
// the unprotected-write, unpinned-write and ownership rules look at.
func (a Action) Writes() bool { return a == Deploy || a == Overwrite || a == Delete }

// Valid reports whether the action may be granted to a CI token: one of the five above.
func (a Action) Valid() bool {
	switch a {
	case Read, Annotate, Deploy, Overwrite, Delete:
		return true
	}
	return false
}

// Ownership is the ownership value of an inline grant (R-CI-013, R-CI-015, Q-CI-6).
type Ownership string

// The ownership values. The empty value is a request for the default and never stored: a saved
// mapping and every issuance record carry the resolved value (R-AUTHZ-014).
const (
	// OwnershipBindProject binds the names the grant claims to the GitLab project that first
	// publishes them (owner ci:<issuer>:project:<project_id>).
	OwnershipBindProject Ownership = "bind_project"
	// OwnershipNone makes the mapping the owner of the names it claims (R-AUTHZ-018 rule 2), so
	// every project it matches co-owns them; a save with it on a writing grant warns shared_ownership.
	OwnershipNone Ownership = "none"
)

// PatternSet is an include/exclude pair of package-name or path patterns (R-AUTHZ-005). An empty
// include list is unrestricted. In a mapping the patterns may be templates; in a rendered grant they
// are glob patterns.
type PatternSet struct {
	Include []string `json:"include,omitempty"`
	Exclude []string `json:"exclude,omitempty"`
}

// InlineGrant is one inline grant (R-CI-013): the same shape as a grant of a permission policy
// (R-AUTHZ-004, R-AUTHZ-005, selectors, exactly one of Packages or Paths, actions) plus Ownership.
// The same type is the mapping's template form (patterns may contain {{ … }}) and the rendered form
// (patterns are glob patterns), so that one matcher evaluates policies, scopes and CI grants.
type InlineGrant struct {
	// Repositories are repository keys or patterns (INV-9); templates render in ContextRepositories.
	Repositories []string `json:"repositories"`
	// Packages and Paths: exactly one is set.
	Packages  *PatternSet `json:"packages,omitempty"`
	Paths     *PatternSet `json:"paths,omitempty"`
	Actions   []Action    `json:"actions"`
	Ownership Ownership   `json:"ownership,omitempty"`
}

// Writes reports whether the grant holds deploy, overwrite or delete.
func (g InlineGrant) Writes() bool { return slices.ContainsFunc(g.Actions, Action.Writes) }

// ResolvedOwnership is the ownership the grant has: its own value, or the default of R-CI-013 and
// R-AUTHZ-014 when it names none (bind_project for a writing grant, none otherwise).
func (g InlineGrant) ResolvedOwnership() Ownership {
	switch {
	case g.Ownership != "":
		return g.Ownership
	case g.Writes():
		return OwnershipBindProject
	}
	return OwnershipNone
}

func (g InlineGrant) clone() InlineGrant {
	out := InlineGrant{
		Repositories: slices.Clone(g.Repositories),
		Actions:      slices.Clone(g.Actions),
		Ownership:    g.Ownership,
	}
	if g.Packages != nil {
		out.Packages = &PatternSet{Include: slices.Clone(g.Packages.Include), Exclude: slices.Clone(g.Packages.Exclude)}
	}
	if g.Paths != nil {
		out.Paths = &PatternSet{Include: slices.Clone(g.Paths.Include), Exclude: slices.Clone(g.Paths.Exclude)}
	}
	return out
}

// Spec is the grant specification of a mapping (R-CI-013): the three combinable ways. The JSON form
// is the stored and the wire form of ci_mappings.grants.
type Spec struct {
	// Policies are names of permission policies; the mapping becomes a principal of each. The
	// binding is stored once, in the policy's principal list (R-CI-013), and this field reads and
	// writes that same binding.
	Policies []string `json:"policies,omitempty"`
	// Groups are quader groups whose grants the token also carries: in the API their names, which a save resolves to
	// principal IDs and a read shows again by name (R-CI-013); the stored form keeps the IDs (the mapping store's
	// storedGrants), so a group deleted and created again under the name gives the mapping nothing (R-AUTHZ-002).
	Groups []string `json:"groups,omitempty"`
	// Inline are the grants defined in the mapping, rendered once at exchange time.
	Inline []InlineGrant `json:"inline,omitempty"`
	// ServiceAccounts are service accounts whose live grants the token also carries (R-CI-024): in the API their names
	// without the "sa:" prefix ("deploy-bot", "web/publisher"), which a save resolves to principal IDs and a read shows
	// again by name; the stored form keeps the IDs, as for Groups (Q-CI-101). The system tier only (Q-CI-99).
	ServiceAccounts []string `json:"serviceAccounts,omitempty"`
	// GroupsFromClaim names quader groups by a claim of the job (R-CI-024, Q-CI-102); the system tier only (Q-CI-99).
	GroupsFromClaim *ClaimGroups `json:"groupsFromClaim,omitempty"`
	// TriggeringUser bounds the token by the rights of the user who triggered the job (R-CI-024, Q-CI-103). It grants
	// nothing: a spec that holds only it is empty.
	TriggeringUser *TriggeringUser `json:"triggeringUser,omitempty"`
}

// ClaimGroups is groups_from_claim (R-CI-024, R-CI-014, Q-CI-102): the template renders once per element of the claim's
// array, with the source `value` for the element, and a rendered name counts only when a group of that name exists and an
// Allowed glob matches it.
type ClaimGroups struct {
	// Claim is the top-level claim, a JSON array of strings or one string (never split).
	Claim string `json:"claim"`
	// Template renders a group name in ContextGroups; it substitutes `value`.
	Template string `json:"template"`
	// Allowed are condition globs (R-CI-010) a rendered name must match; required, each with a literal character.
	Allowed []string `json:"allowed"`
}

// Allows reports whether a rendered name matches one of the Allowed globs, compared literally: the name is a value, never
// a pattern, so a `*` in it matches only a `*`.
func (g ClaimGroups) Allows(name string) bool {
	return slices.ContainsFunc(g.Allowed, func(glob string) bool { return GlobMatch(glob, name, false) })
}

// MaxClaimGroupElements is the most elements of a groups_from_claim claim that render (Q-CI-102): a longer array is a
// render error, so one claim bounds the work of an exchange. GitLab omits groups_direct for a user in more than 200 groups.
const MaxClaimGroupElements = 256

// Render renders the template once per element of the claim (R-CI-014): a JSON array of strings gives one name per
// element, a JSON string one name and is never split. A missing or null claim, another type, an element that is no
// string, more than MaxClaimGroupElements elements and a render error of any element are a render error
// (grant_render_failed at /groupsFromClaim/…); there is no partial outcome. The names are returned unchecked: whether one
// is a valid group name, matches Allowed and exists is the exchange's.
func (g ClaimGroups) Render(c Claims) ([]string, error) {
	const ptr = "/groupsFromClaim"
	raw, ok := c[g.Claim]
	if !ok || raw == nil {
		return nil, &Error{Reason: reason.GrantRenderFailed, Pointer: ptr + "/claim", Detail: "the claim " + g.Claim + " is missing or null"}
	}
	var elems []string
	switch v := raw.(type) {
	case string:
		elems = []string{v}
	case []any:
		if len(v) > MaxClaimGroupElements {
			detail := "the claim " + g.Claim + " has more than " + strconv.Itoa(MaxClaimGroupElements) + " elements"
			return nil, &Error{Reason: reason.GrantRenderFailed, Pointer: ptr + "/claim", Detail: detail}
		}
		for _, el := range v {
			s, isString := el.(string)
			if !isString {
				return nil, &Error{Reason: reason.GrantRenderFailed, Pointer: ptr + "/claim", Detail: "an element of the claim " + g.Claim + " is not a string"}
			}
			elems = append(elems, s)
		}
	default:
		return nil, &Error{Reason: reason.GrantRenderFailed, Pointer: ptr + "/claim", Detail: "the claim " + g.Claim + " is neither a string nor an array of strings"}
	}
	t, err := ParseTemplate(g.Template)
	if err != nil {
		return nil, renderErrorAt(err, ptr+"/template")
	}
	out := make([]string, 0, len(elems))
	for _, el := range elems {
		name, err := t.RenderValue(c, el)
		if err != nil {
			return nil, renderErrorAt(err, ptr+"/template")
		}
		out = append(out, name)
	}
	return out, nil
}

// TriggeringUser is triggering_user (R-CI-024, Q-CI-103): the login provider whose users the job's actor-ID claim names,
// and what the exchange does when it names none.
type TriggeringUser struct {
	// LoginProvider is the ID of a login provider of auth.oidc.providers; its issuer equals the CI issuer's.
	LoginProvider string `json:"loginProvider"`
	// IfUnknown is IfUnknownDeny (the default) or IfUnknownMappingOnly; a saved mapping carries the resolved value.
	IfUnknown string `json:"ifUnknown,omitempty"`
}

// The values of TriggeringUser.IfUnknown.
const (
	// IfUnknownDeny: no user found, no contribution (Q-CI-103's default).
	IfUnknownDeny = "deny"
	// IfUnknownMappingOnly: no user found, the mapping's grant without the bound.
	IfUnknownMappingOnly = "mapping_only"
)

// ResolvedIfUnknown is the value of IfUnknown, IfUnknownDeny when it names none.
func (u TriggeringUser) ResolvedIfUnknown() string {
	if u.IfUnknown == "" {
		return IfUnknownDeny
	}
	return u.IfUnknown
}

// Empty reports whether the spec grants nothing (422 empty_grant). TriggeringUser grants nothing: it only narrows.
func (s Spec) Empty() bool {
	return len(s.Policies) == 0 && len(s.Groups) == 0 && len(s.Inline) == 0 && len(s.ServiceAccounts) == 0 && s.GroupsFromClaim == nil
}

// Derived reports whether the spec holds a grant kind of R-CI-024 that adds grants: service accounts or claim groups.
func (s Spec) Derived() bool { return len(s.ServiceAccounts) > 0 || s.GroupsFromClaim != nil }

// Actions returns every action of the inline grants.
func (s Spec) Actions() []Action {
	var out []Action
	for _, g := range s.Inline {
		out = append(out, g.Actions...)
	}
	return out
}

// Render renders the inline grants for the claims (R-CI-014): repositories in ContextRepositories,
// packages in ContextPackages and paths in ContextPaths. Policies and groups pass through. A render
// error fails the whole exchange (grant_render_failed); evaluation never falls through to another
// mapping (R-CI-009). The result carries the resolved ownership of every grant.
//
// The error is an *Error whose Pointer is relative to the grants ("/inline/0/packages/include/1")
// and whose Detail names the claim, never its value.
func (s Spec) Render(c Claims) (Rendered, error) {
	out := Rendered{Policies: slices.Clone(s.Policies), Groups: slices.Clone(s.Groups)}
	for i, g := range s.Inline {
		ptr := "/inline/" + strconv.Itoa(i)
		rg := InlineGrant{Actions: slices.Clone(g.Actions), Ownership: g.ResolvedOwnership()}
		var err error
		if rg.Repositories, err = renderList(g.Repositories, c, ContextRepositories, ptr+"/repositories"); err != nil {
			return Rendered{}, err
		}
		if rg.Packages, err = renderSet(g.Packages, c, ContextPackages, ptr+"/packages"); err != nil {
			return Rendered{}, err
		}
		if rg.Paths, err = renderSet(g.Paths, c, ContextPaths, ptr+"/paths"); err != nil {
			return Rendered{}, err
		}
		out.Inline = append(out.Inline, rg)
	}
	return out, nil
}

func renderSet(set *PatternSet, c Claims, ctx Context, ptr string) (*PatternSet, error) {
	if set == nil {
		return nil, nil
	}
	inc, err := renderList(set.Include, c, ctx, ptr+"/include")
	if err != nil {
		return nil, err
	}
	exc, err := renderList(set.Exclude, c, ctx, ptr+"/exclude")
	if err != nil {
		return nil, err
	}
	return &PatternSet{Include: inc, Exclude: exc}, nil
}

func renderList(list []string, c Claims, ctx Context, ptr string) ([]string, error) {
	if list == nil {
		return nil, nil
	}
	out := make([]string, 0, len(list))
	for i, src := range list {
		p := ptr + "/" + strconv.Itoa(i)
		t, err := ParseTemplate(src)
		if err != nil {
			return nil, renderErrorAt(err, p)
		}
		v, err := t.Render(c, ctx)
		if err != nil {
			return nil, renderErrorAt(err, p)
		}
		out = append(out, v)
	}
	return out, nil
}

// renderErrorAt turns any error of a template into grant_render_failed at the pattern's pointer.
func renderErrorAt(err error, ptr string) *Error {
	var e *Error
	detail := err.Error()
	if errors.As(err, &e) {
		detail = e.Detail
	}
	return &Error{Reason: reason.GrantRenderFailed, Pointer: ptr, Detail: detail}
}

// Rendered is what one matched mapping contributes to a token before narrowing: the policy and group
// names and the rendered inline grants. It is frozen into the issuance record and into the token
// ([Frozen], one [FrozenMapping] per contributing mapping), which carries the groups by ID ([Freeze]).
type Rendered struct {
	Policies []string      `json:"policies,omitempty"`
	Groups   []string      `json:"groups,omitempty"`
	Inline   []InlineGrant `json:"inline,omitempty"`
}

// Options are the options of a mapping (R-CI-009, R-CI-011). The JSON form is the stored and the wire form of
// ci_mappings.options. No option admits a fork's pipeline (R-CI-012): the exchange refuses one before any mapping.
type Options struct {
	AllowUnprotectedRefs bool `json:"allowUnprotectedRefs,omitempty"`
	// Provisioning is what a provisioning choice administers: a mapping of the provisioning tier (R-CI-040), or a project's
	// choice, whose value is its own project alone (R-CI-041); nil on every other mapping. It is stored with the options, so the
	// record of a mapping's audit event and its journal replay carry it with the rest of the mapping, and the schema ties it to the
	// tier.
	Provisioning *Provisioning `json:"provisioning,omitempty"`
}

// FrozenVersion is the version of the JSON form of [Frozen] that this code writes and reads. Version 2 (Q-CI-47)
// added the per-contribution expiry (FrozenMapping.ExpiresAt) and the authorization epoch of the exchange
// (Frozen.AuthzEpoch); version 3 (R-CI-013, R-CI-017) carries the groups of a contribution by principal ID and the
// grant version of its mapping (FrozenMapping.GrantVersion); version 4 (R-CI-031) names the job's repository of the
// normalised identity instead of a GitLab project; version 5 (R-CI-024) carries per contribution the triggering user, the
// service accounts and the claim groups by principal ID and whether those grants are capped to read; version 6 (R-CI-012)
// drops the cross-project flag and the caps, since a fork's pipeline gets no token; version 7 (Q-CI-112) records whether the
// issuer is public (Frozen.PublicIssuer); version 8 (R-CI-040, authorization.md Q-AUTHZ-447) carries what a provisioning choice
// administers (FrozenMapping.Provisioning) and the job that the audit names (Frozen.Job). A bundle of any other version is a storage
// fault, never an acceptance: pre-alpha, no reader of an earlier shape is kept.
const FrozenVersion = 8

// MaxFrozenClaimGroups is the most claim groups one contribution carries (Q-CI-102): the bundle lives in the token cache
// entry, so what a claim names is bounded there too.
const MaxFrozenClaimGroups = 64

// Frozen is what a CI token carries to its use (R-AUTHZ-014, Q-CI-17): the identity, the mappings that
// make its principal set and, per contributing mapping, its tier, its groups and its frozen inline
// grants. The exchange writes it as api_token.ci_context in the transaction that
// inserts the token; the token cache entry carries it ([internal/auth/token.Info.CI]), so the
// evaluator reads it without a query (R-AUTHZ-015). The JSON form is the stored form of that column
// and of the issuance record's grants.
//
// A token unites at most one match per tier (R-CI-009): the system tier and any number of project
// tiers. Everything that differs between them is per mapping ([FrozenMapping]), so the evaluator
// bounds each mapping's inline grants by its own tier's project.
type Frozen struct {
	// Version is FrozenVersion.
	Version int `json:"version"`
	// Issuer is the CI issuer name and IssuerID its ID; both are immutable.
	Issuer   string `json:"issuer"`
	IssuerID string `json:"issuerId"`
	// PublicIssuer is the issuer's public_issuer at the exchange (R-CI-005, Q-CI-112): the token of a CI anyone can use is not
	// internal (authorization.md R-AUTHZ-030, Q-AUTHZ-268) and reads only what is public and what its mappings grant. Switching
	// an issuer public revokes its tokens, so a token never reads as private after its issuer became public.
	PublicIssuer bool `json:"publicIssuer"`
	// RepositoryID and RepositoryPath are the repository of the normalised identity (R-CI-031; RepositoryPath is a
	// display value); with the issuer they give the owner identity of R-CI-015. They are not a quader repository.
	// RepositoryID is empty for a token that names no repository.
	RepositoryID   string `json:"repositoryId,omitempty"`
	RepositoryPath string `json:"repositoryPath,omitempty"`
	// Mappings are the references "ci:<issuer>/<mapping>" of the matched mappings that contribute, in the order
	// of Contributions; MappingIDs are their IDs. They are the token's principal set.
	Mappings   []string `json:"mappings"`
	MappingIDs []string `json:"mappingIds"`
	// Contributions are the contributing mappings, one per tier that matched, in evaluation order.
	Contributions []FrozenMapping `json:"contributions"`
	// Job is the job of the token as its claims name it (authorization.md Q-AUTHZ-447): every audit event the token causes names
	// it, read from here without a query. Nil for a bundle no exchange made (the dry run, the explanation).
	Job *FrozenJob `json:"job,omitempty"`
	// AuthzEpoch is the authorization epoch the exchange read in its transaction (Q-CI-47). Every write that
	// creates, enables, disables, deletes or narrows a mapping notifies the change area authz, so a grant index
	// whose epoch is at least this one knows the state of every contributing mapping: the evaluator drops a
	// contribution whose mapping such an index does not hold as active at the contribution's grant version. An older
	// index cannot know a mapping created just before the exchange, so it keeps every contribution.
	AuthzEpoch int64 `json:"authzEpoch,omitempty"`
}

// FrozenMapping is what one contributing mapping gives a token: the policies naming Ref, the groups in Groups
// and Inline, which the evaluator compiles against the repositories of Project when the tier is a project's.
type FrozenMapping struct {
	// Ref is "ci:<issuer>/<mapping>" and ID the mapping's ID.
	Ref string `json:"ref"`
	ID  string `json:"id"`
	// Tier is "system", "every-job" (R-CI-039), "project:<key>" (Q-CI-26) or "delegation:<id>" (R-CI-023).
	Tier string `json:"tier"`
	// Project is the quader project of a project tier, nil for the system tier. The evaluator compiles
	// Inline only against that project's repositories, so `@any` means "every repository of the
	// project" (Q-CI-26, Q-AUTHZ-179).
	Project *FrozenProject `json:"project,omitempty"`
	// Groups are the principal IDs of the groups the mapping lists, evaluated at use time: a group deleted since holds
	// no grant, and one created again under its name is another principal (R-AUTHZ-002).
	Groups []string `json:"groups,omitempty"`
	// Inline are the mapping's rendered inline grants, narrowed by the request's scope; a later edit
	// of the mapping does not change them.
	Inline []InlineGrant `json:"inline,omitempty"`
	// ExpiresAt ends this contribution before the token (Q-CI-47): a mapping's maxTtlSeconds bounds what that
	// mapping gives, never the token of another tier's mapping (R-CI-016). nil: the contribution lives as long as
	// the token. The evaluator ignores the contribution from this instant on.
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
	// GrantVersion is the grant version of the mapping at the exchange (R-CI-017): every edit of the mapping that is
	// not a pure widening moves it, and the evaluator ignores the contribution once a grant index at least as fresh as
	// the bundle holds the mapping at another version, as it ignores one whose mapping was disabled.
	GrantVersion int64 `json:"grantVersion"`
	// TriggeringUser is the principal ID of the user who triggered the job when the mapping sets triggering_user and the
	// exchange found the user (R-CI-024): the contribution allows only what that user's own rights allow at use time.
	// nil: unbound. The system, a project's and a delegation's tier (Q-CI-99).
	TriggeringUser *string `json:"triggeringUser,omitempty"`
	// ServiceAccounts are the principal IDs of the mapping's service accounts, whose live grants the contribution
	// carries (R-CI-024); the system tier only (Q-CI-99).
	ServiceAccounts []string `json:"serviceAccounts,omitempty"`
	// ClaimGroups are the principal IDs of the groups groups_from_claim named for this job (R-CI-024), at most
	// MaxFrozenClaimGroups; the system tier only (Q-CI-99).
	ClaimGroups []string `json:"claimGroups,omitempty"`
	// DerivedReadOnly caps the grants of ServiceAccounts and ClaimGroups to read (Q-CI-100): the mapping fails the write
	// rules of R-CI-010 and R-CI-011 as if it wrote.
	DerivedReadOnly bool `json:"derivedReadOnly,omitempty"`
	// Writer is the principal ID of the user who last created or replaced the mapping, as the exchange read it (authorization.md
	// Q-AUTHZ-430): the contribution reads as internal only while that user is not external, asked with every request. "" when the
	// mapping records none; WriterWasExternal when it was deleted while external, and the contribution never reads as internal.
	Writer            string `json:"writer,omitempty"`
	WriterWasExternal bool   `json:"writerWasExternal,omitempty"`
	// Provisioning is what a provisioning choice administers: in the provisioning tier (R-CI-040) the capabilities of the bundle of
	// authorization.md Q-AUTHZ-445 within these projects, in a project's tier (R-CI-041) the role Owner in that one project while the
	// choice's writer is an Owner of it; either only while the token's scope carries admin. Unset in every other contribution.
	Provisioning *Provisioning `json:"provisioning,omitempty"`
}

// FrozenJob is the job of a CI token for its audit events (authorization.md Q-AUTHZ-447): the values of the issuer profile's
// roles (R-CI-031) that answer "which pipeline run did this", beside the bundle's repository. Every member is a claim value of a verified token, never a secret.
type FrozenJob struct {
	Ref         string `json:"ref,omitempty"`
	Environment string `json:"environment,omitempty"`
	PipelineID  string `json:"pipelineId,omitempty"`
	JobID       string `json:"jobId,omitempty"`
	TriggeredBy string `json:"triggeredBy,omitempty"`
}

// JobOf is the job of an identity, nil when the identity names none of its members.
func JobOf(id Identity) *FrozenJob {
	j := FrozenJob{Ref: id.Ref, Environment: id.Environment, PipelineID: id.RunID, JobID: id.JobID, TriggeredBy: id.ActorLogin}
	if j == (FrozenJob{}) {
		return nil
	}
	return &j
}

// Provisioned is what the provisioning contributions of the bundle administer together, and ok whether it has one. Whether a
// contribution still counts (its mapping active, its window open) is the evaluator's question, not the bundle's.
func (f Frozen) Provisioned() (p Provisioning, ok bool) {
	for _, m := range f.Contributions {
		if m.Provisioning != nil {
			p, ok = p.Union(*m.Provisioning), true
		}
	}
	return p, ok
}

// FrozenProject names the quader project of a project-tier mapping by key and ID; the ID survives a
// rename of the key.
type FrozenProject struct {
	Key string `json:"key"`
	ID  string `json:"id"`
}

// ExpiredAt reports whether the contribution has ended at now (Q-CI-47); one without an expiry of its own ends
// with the token.
func (m FrozenMapping) ExpiredAt(now time.Time) bool {
	return m.ExpiresAt != nil && !now.Before(*m.ExpiresAt)
}

// Add appends a contributing mapping and keeps Mappings and MappingIDs in step with it.
func (f *Frozen) Add(m FrozenMapping) {
	f.Contributions = append(f.Contributions, m)
	f.Mappings = append(f.Mappings, m.Ref)
	f.MappingIDs = append(f.MappingIDs, m.ID)
}

// Groups returns the group IDs of every contributing mapping, each once, in order of first use: the evaluator
// asks per mapping, this list is for display and the issuance record.
func (f Frozen) Groups() []string {
	var out []string
	for _, m := range f.Contributions {
		for _, g := range m.Groups {
			if !slices.Contains(out, g) {
				out = append(out, g)
			}
		}
	}
	return out
}

// Check reports why a bundle must not be used: a version other than FrozenVersion, a negative epoch, no issuer,
// no contribution, Mappings and MappingIDs out of step with Contributions, a contribution without ref, tier or grant
// version, and a contribution that carries what its tier may not (checkTier, Q-CI-99).
func (f Frozen) Check() error {
	switch {
	case f.Version != FrozenVersion:
		return errors.New("claims: frozen bundle of version " + strconv.Itoa(f.Version) + ", this code reads " + strconv.Itoa(FrozenVersion))
	case f.AuthzEpoch < 0:
		return errors.New("claims: frozen bundle with a negative authorization epoch")
	case f.Issuer == "" || f.IssuerID == "":
		return errors.New("claims: frozen bundle without issuer")
	case len(f.Contributions) == 0:
		return errors.New("claims: frozen bundle without a contributing mapping")
	case len(f.Mappings) != len(f.Contributions) || len(f.MappingIDs) != len(f.Contributions):
		return errors.New("claims: frozen bundle whose mappings are out of step with its contributions")
	}
	for i, m := range f.Contributions {
		if m.Ref == "" || m.ID == "" || m.Ref != f.Mappings[i] || m.ID != f.MappingIDs[i] {
			return errors.New("claims: frozen contribution " + strconv.Itoa(i) + " without ref or ID, or out of step with mappings")
		}
		if m.GrantVersion < 1 {
			return errors.New("claims: frozen contribution " + strconv.Itoa(i) + " without a grant version")
		}
		if err := m.checkTier(i); err != nil {
			return err
		}
	}
	return nil
}

// checkTier holds what a contribution of its tier may carry (Q-CI-99): a project only in a project tier; groups only in the
// system and the every-job tier; service accounts, claim groups and their read cap only in the system tier; the triggering
// user in every tier but the every-job one.
func (m FrozenMapping) checkTier(i int) error {
	at := "claims: frozen contribution " + strconv.Itoa(i)
	derived := len(m.ServiceAccounts) > 0 || len(m.ClaimGroups) > 0 || m.DerivedReadOnly
	switch {
	case len(m.ClaimGroups) > MaxFrozenClaimGroups:
		return errors.New(at + " carries more than " + strconv.Itoa(MaxFrozenClaimGroups) + " claim groups")
	case m.TriggeringUser != nil && *m.TriggeringUser == "":
		return errors.New(at + " names an empty triggering user")
	}
	switch key, isProject := strings.CutPrefix(m.Tier, "project:"); {
	case m.Tier == "system":
		if m.Project != nil {
			return errors.New(at + " of the system tier names a project")
		}
	case m.Tier == TierEveryJob:
		if m.Project != nil || derived || m.TriggeringUser != nil {
			return errors.New(at + " of the every-job tier names a project or a grant derived from the job's subject")
		}
	case m.Tier == TierProvisioning:
		if m.Project != nil || derived || m.TriggeringUser != nil || m.Provisioning == nil {
			return errors.New(at + " of the provisioning tier names a project or a grant derived from the job's subject, or not what it administers")
		}
		return nil
	case isProject:
		if m.Project == nil || m.Project.Key != key || m.Project.ID == "" {
			return errors.New(at + " of a project tier without its project")
		}
		if len(m.Groups) > 0 || derived {
			return errors.New(at + " of a project tier lists groups, service accounts or claim groups")
		}
		// A project's provisioning choice administers its own project and no other (R-CI-041).
		if m.Provisioning != nil && (m.Provisioning.All || !slices.Equal(m.Provisioning.Projects, []string{key}) || m.TriggeringUser != nil) {
			return errors.New(at + " of a project tier administers more than its project, or is bound to the triggering user")
		}
		return nil
	case strings.HasPrefix(m.Tier, TierDelegationPrefix) && len(m.Tier) > len(TierDelegationPrefix):
		// A delegation's mapping grants inline only (R-CI-023): no project, no group; the triggering user only narrows.
		if m.Project != nil || len(m.Groups) > 0 || derived {
			return errors.New(at + " of a delegation's tier names a project, groups, service accounts or claim groups")
		}
	default:
		return errors.New(at + " of an unknown tier")
	}
	if m.Provisioning != nil {
		return errors.New(at + " outside the provisioning tier names what it administers")
	}
	return nil
}

// DecodeFrozen decodes api_token.ci_context or the grants of an issuance record and checks it
// ([Frozen.Check]): the token validator treats an error as a storage fault, never as an acceptance. It reads
// [FrozenVersion] only.
func DecodeFrozen(raw []byte) (*Frozen, error) {
	var f Frozen
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, errors.New("claims: frozen bundle is not JSON of the bundle's shape")
	}
	if err := f.Check(); err != nil {
		return nil, err
	}
	return &f, nil
}

// OwnerRef is the owner identity of the token's repository, "ci:<issuer>:repo:<repository id>"
// (R-CI-015, R-AUTHZ-018): the issuer by name, as the API refers to it. The ownership store keeps the
// issuer ID.
func (f Frozen) OwnerRef() string { return "ci:" + f.Issuer + ":repo:" + f.RepositoryID }

// TierDelegationPrefix starts the tier of a delegation's mappings, "delegation:<id>" (R-CI-023).
const TierDelegationPrefix = "delegation:"

// MappingRef is the reference of a mapping principal, "ci:<issuer>/<mapping>" for a mapping of the
// system tier and "ci:<issuer>/<project>/<mapping>" for one of a project's tier (R-CI-009,
// Q-AUTHZ-214); project is "" for the system tier. A delegation's mapping passes its tier,
// "delegation:<id>", as project: "ci:<issuer>/delegation:<id>/<mapping>" (Q-CI-94).
func MappingRef(issuer, project, mapping string) string {
	if project == "" {
		return "ci:" + issuer + "/" + mapping
	}
	return "ci:" + issuer + "/" + project + "/" + mapping
}
