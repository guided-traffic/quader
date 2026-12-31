package claims

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/ci/reason"
	"github.com/guided-traffic/quader/internal/qname"
)

// Warning is a finding of a save that does not refuse it (R-CI-010, R-CI-011): the save succeeds and
// the response carries it in `warnings`. The screen says it per Code with Names in its own language (R-UI-214); Detail is
// the English sentence for a reader of the API.
type Warning struct {
	Code    reason.Reason `json:"code"`
	Pointer string        `json:"pointer,omitempty"`
	// Names are the claims or the scope items the warning is about, where its sentence names them.
	Names  []string `json:"names,omitempty"`
	Detail string   `json:"detail"`
}

// TierEveryJob is the tier of an issuer's every-job mapping (R-CI-039) beside "system" and "project:<key>", and
// EveryJobName the name of its one mapping, reserved in the system tier: both tiers' principals are "<issuer>/<name>".
const (
	TierEveryJob = "every-job"
	EveryJobName = "every-job"
)

// IssuerFacts are the settings of the mapping's CI issuer that the save-time rules read.
type IssuerFacts struct {
	// Kind is gitlab, github, bitbucket or generic.
	Kind string
	// Issuer is the issuer's `iss`, which the login provider of a triggering_user must have (R-CI-024).
	Issuer string
	// Roles are the roles of the issuer's profile (R-CI-031): the protection claim of R-CI-011, the pins of
	// R-CI-032, the event claim and the mutable claims of the warnings.
	Roles Roles
	// PublicIssuer turns on the ID-pinning rule (R-CI-005).
	PublicIssuer bool
	// PinClaims are the claims that count as immutable identifiers.
	PinClaims []string
	// RequiredClaims are the claims every token carries (templates may use them unguarded).
	RequiredClaims []string
	// Project is the key of the project a project Owner saves the mapping for, "" for the
	// system tier. In a project every rule applies unchanged, `groups` is refused
	// (groups_not_allowed_in_project); the name is bare within the project (R-CI-009).
	// Whether the policies and repositories are the project's needs the database and is the service's.
	Project string
	// EveryJob is set for the issuer's every-job mapping (R-CI-039): its condition is exactly {"everyJob": true}, it
	// exists only on an issuer that is not public, and it grants `read` only; the pin and write rules have nothing to
	// judge in it. Unset, the node {"everyJob": true} is refused anywhere in a condition.
	EveryJob bool
	// Delegation is set for a mapping of a delegation's tier (R-CI-023), whose bounds are CheckDelegated's.
	Delegation bool
	// Provisioning is set for a provisioning choice (R-CI-040): it is pinned as a write is whatever its grants are, it names
	// what it administers (Options.Provisioning), and it grants no kind derived from the job's subject (Q-CI-126).
	Provisioning bool
}

// tierName names the tier of the save for the refusal of a grant kind of R-CI-024 in it, "" for the system tier (Q-CI-99).
func (f IssuerFacts) tierName() string {
	switch {
	case f.EveryJob:
		return "the every-job mapping"
	case f.Project != "":
		return "a project's mapping"
	case f.Delegation:
		return "a delegation's mapping"
	case f.Provisioning:
		return "a provisioning choice"
	}
	return ""
}

// SaveInput is a mapping as submitted, before any storage.
type SaveInput struct {
	// Name is the mapping's name; a project mapping's starts with "<project>-" and goes on after it
	// (Q-CI-26). The name's own syntax is the service's and the schema's.
	Name    string
	Match   Node
	Grants  Spec
	Options Options
	// PolicyActions are the actions that the policies and groups of Grants give the mapping, which
	// only the mapping service can read (from the policy store) before it calls Check. The rules
	// unprotected_write and unpinned_write count writes granted through policies and groups
	// (R-CI-010, R-CI-011), and `manage` among them is action_not_allowed (R-AUTHZ-014). Nil when the
	// grants list no policy and no group. The service accounts and claim groups of R-CI-024 are not counted: their
	// grants are known only at use time, and the write rules cap them instead (DerivedWriteRule, Q-CI-100).
	PolicyActions []Action
	// LoginIssuer answers the issuer of a login provider of auth.oidc.providers by its ID, for triggering_user
	// (R-CI-024); known is false for a provider that is not configured. Nil knows no provider.
	LoginIssuer func(provider string) (issuer string, known bool)
}

// Checked is a mapping that passed the save-time rules: Grants carries the resolved ownership of every
// inline grant (R-CI-013, R-AUTHZ-014) and Options the mapping's options; the stored and the returned
// record show these.
type Checked struct {
	Grants  Spec
	Options Options
	// Templates are the parsed templates by JSON pointer, so the save does not parse twice.
	Templates map[string]*Template
}

// maxPatterns is the limit of a pattern list of R-AUTHZ-005.
const maxPatterns = 256

// maxInlineGrants is the limit of a mapping's inline grants (R-CI-013).
const maxInlineGrants = 256

// maxGrantNames is the limit of the policies a mapping names, and of the groups (R-CI-013).
const maxGrantNames = 256

// Check applies every save-time rule of a mapping that needs no database (R-CI-005, R-CI-010 to
// R-CI-014) and returns the checked mapping and the warnings, or the first *Error: condition limits
// and syntax (condition_invalid), catch_all_condition, pin_required, unprotected_write (unless
// Options.AllowUnprotectedRefs) or unconfirmed_write_unpinned (R-CI-032), unpinned_write, action_not_allowed
// (`manage` or an unknown action), empty_grant, template_invalid and template_unanchored.
//
// Rules that need the database (the policy and group names exist, the issuer's mapping count, the
// priority) are the mapping service's (internal/ci Mappings), after this check.
//
// The warnings are the list of R-CI-010 and R-CI-011: unpinned_condition, repository_template_unconstrained,
// shared_ownership, a glob or regex on `sub`, a condition on user_login or user_email, a template claim
// that is neither required nor guarded, a write mapping without a condition on the profile's event claim, and the
// visible opt-in of unprotected refs.
//
// The order of the refusals: the condition
// (catch_all_condition, condition_invalid), the grants (empty_grant, groups_not_allowed_in_project,
// action_not_allowed, the shape and templates of each inline grant, then the kinds of R-CI-024 in checkDerived), then pin_required,
// unprotected_write or unconfirmed_write_unpinned, and unpinned_write. Every pointer is relative to the mapping's body ("/match/all/1",
// "/grants/inline/0/packages/include/1").
//
// The every-job mapping (IssuerFacts.EveryJob, R-CI-039) is judged by its own rules in this order: every_job_tier_only
// (its condition is not exactly {"everyJob": true}), every_job_on_public_issuer, the grants as above, then
// every_job_read_only for any action but `read`, inline or through its policies and groups. Every other mapping that
// holds the node {"everyJob": true} anywhere is every_job_tier_only before any other rule.
func Check(f IssuerFacts, in SaveInput, l Limits) (Checked, []Warning, error) {
	if err := checkEveryJobTier(f, in.Match); err != nil {
		return Checked{}, nil, err
	}
	if err := in.Match.Validate(l); err != nil {
		return Checked{}, nil, under("/match", err)
	}
	out := Checked{Templates: map[string]*Template{}}
	var err error
	if out.Grants, err = checkGrants(f, in, out.Templates); err != nil {
		return Checked{}, nil, err
	}
	out.Options = in.Options
	if f.EveryJob {
		if err := checkReadOnly(in, out.Grants); err != nil {
			return Checked{}, nil, err
		}
		return out, warnings(f, in, out), nil
	}
	if err := checkOptionsOfTier(f, in); err != nil {
		return Checked{}, nil, err
	}
	if f.Provisioning {
		if err := checkProvisioning(f, in); err != nil {
			return Checked{}, nil, err
		}
	}
	if err := checkWriteRules(f, in, out.Grants); err != nil {
		return Checked{}, nil, err
	}
	return out, warnings(f, in, out), nil
}

// checkEveryJobTier is the rule of the node {"everyJob": true} (R-CI-039): the every-job mapping's whole condition is
// that node, on an issuer that is not public, and no other mapping holds it anywhere (every_job_tier_only,
// every_job_on_public_issuer).
func checkEveryJobTier(f IssuerFacts, match Node) error {
	if !f.EveryJob {
		if ptr, ok := match.FindEveryJob(); ok {
			return refuse(reason.EveryJobTierOnly, "/match"+ptr, "the condition {\"everyJob\": true} belongs to the issuer's every-job mapping (PUT /api/v1/ci/issuers/{issuer}/every-job) and stands in no other mapping")
		}
		return nil
	}
	if !match.IsEveryJob() {
		return refuse(reason.EveryJobTierOnly, "/match", "the every-job mapping's condition is exactly {\"everyJob\": true}; a mapping that tests claims belongs to the system tier")
	}
	if f.PublicIssuer {
		return refuse(reason.EveryJobOnPublicIssuer, "/match", "the issuer is public: \"every job\" would be every job of every account at the CI service; pin one group, organisation or workspace by its ID in a system mapping instead (R-CI-005)")
	}
	return nil
}

// checkReadOnly is every_job_read_only (R-CI-039): the every-job mapping grants `read` and nothing else, inline, through
// its policies or through its groups (in.PolicyActions), and it never writes, so it allows no unprotected refs.
func checkReadOnly(in SaveInput, grants Spec) error {
	for i, g := range grants.Inline {
		for j, a := range g.Actions {
			if a != Read {
				return refuse(reason.EveryJobReadOnly, "/grants/inline/"+strconv.Itoa(i)+"/actions/"+strconv.Itoa(j),
					"every job of the issuer reads, nothing more: the action "+strconv.Quote(string(a))+" is not granted to it")
			}
		}
	}
	if err := policiesReadOnly(in.PolicyActions); err != nil {
		return err
	}
	if in.Options.AllowUnprotectedRefs {
		return refuse(reason.EveryJobReadOnly, "/options/allowUnprotectedRefs", "the every-job mapping never writes, so there is no unprotected ref to allow")
	}
	return nil
}

// policiesReadOnly refuses actions other than `read` that the policies and groups of an every-job mapping give it.
func policiesReadOnly(actions []Action) error {
	for _, a := range actions {
		if a != Read {
			return refuse(reason.EveryJobReadOnly, "/grants/policies", "a listed policy or group grants "+strconv.Quote(string(a))+": every job of the issuer reads, nothing more")
		}
	}
	return nil
}

// under prefixes the pointer of an *Error with the member that holds the checked value.
func under(prefix string, err error) error {
	var e *Error
	if errors.As(err, &e) {
		c := *e
		c.Pointer = prefix + c.Pointer
		return &c
	}
	return err
}

// checkGrants checks the grant specification and returns it with the resolved ownership of every
// inline grant; it fills templates with every parsed pattern.
func checkGrants(f IssuerFacts, in SaveInput, templates map[string]*Template) (Spec, error) {
	g := in.Grants
	if g.Empty() && f.Provisioning && g.TriggeringUser == nil {
		// A provisioning choice's rights are the bundle of Q-AUTHZ-445; its ordinary grants are optional (R-CI-040). A
		// triggering user alone goes on to the check below that refuses it in this tier.
		return Spec{}, nil
	}
	if g.Empty() && f.Provisioning {
		return Spec{}, derivedTier(f, "/grants/triggeringUser", "the triggering user", false)
	}
	if g.Empty() {
		return Spec{}, refuse(reason.EmptyGrant, "/grants", "the mapping grants nothing: list a policy, a group, an inline grant, a service account or groups from a claim; a triggering user only narrows")
	}
	if f.Project != "" && len(g.Groups) > 0 {
		return Spec{}, refuse(reason.GroupsNotAllowedInProject, "/grants/groups", "a project's mapping grants through the project's policies and inline grants; groups are global grants")
	}
	for _, a := range in.PolicyActions {
		if !a.Valid() {
			return Spec{}, refuse(reason.ActionNotAllowed, "/grants/policies", "a listed policy or group grants "+strconv.Quote(string(a))+", which a CI token never holds")
		}
	}
	if err := CheckNames(g); err != nil {
		return Spec{}, err
	}
	out := Spec{Policies: slices.Clone(g.Policies), Groups: slices.Clone(g.Groups)}
	var err error
	if out.Inline, err = checkInlineGrants(f.Project, g.Inline, templates); err != nil {
		return Spec{}, err
	}
	if err := checkDerived(f, in, &out, templates); err != nil {
		return Spec{}, err
	}
	return out, nil
}

// CheckNames checks how many policies and groups a mapping names, as Check does, for a caller that looks the names up before the save. The
// error is an *Error.
func CheckNames(g Spec) error {
	if len(g.Policies) > maxGrantNames {
		return refuse(reason.InvalidValue, "/grants/policies", "a mapping names at most 256 policies")
	}
	if len(g.Groups) > maxGrantNames {
		return refuse(reason.InvalidValue, "/grants/groups", "a mapping names at most 256 groups")
	}
	return nil
}

// CheckInline checks a mapping's inline grants as Check does, for a caller that reads them before the save: their number, then the shape
// and the templates of each. project is the mapping's project, "" in the instance's tiers. The error is an *Error.
func CheckInline(project string, grants []InlineGrant) error {
	_, err := checkInlineGrants(project, grants, map[string]*Template{})
	return err
}

// checkInlineGrants returns the grants with their resolved ownership; it fills templates with every parsed pattern.
func checkInlineGrants(project string, grants []InlineGrant, templates map[string]*Template) ([]InlineGrant, error) {
	if len(grants) > maxInlineGrants {
		return nil, refuse(reason.InvalidPattern, "/grants/inline", "a mapping holds at most 256 inline grants")
	}
	var out []InlineGrant
	for i, ig := range grants {
		resolved, err := checkInline(ig, "/grants/inline/"+strconv.Itoa(i), contextOf(project), templates)
		if err != nil {
			return nil, err
		}
		out = append(out, resolved)
	}
	return out, nil
}

func checkInline(g InlineGrant, ptr string, in qname.Context, templates map[string]*Template) (InlineGrant, error) {
	if len(g.Repositories) == 0 {
		return InlineGrant{}, refuse(reason.EmptyGrant, ptr+"/repositories", "an inline grant names at least one repository selector")
	}
	if len(g.Actions) == 0 {
		return InlineGrant{}, refuse(reason.EmptyGrant, ptr+"/actions", "an inline grant names at least one action")
	}
	for i, a := range g.Actions {
		if !a.Valid() {
			return InlineGrant{}, refuse(reason.ActionNotAllowed, ptr+"/actions/"+strconv.Itoa(i),
				"the action "+strconv.Quote(string(a))+" is not grantable to a CI token (read, annotate, deploy, overwrite, delete; never manage)")
		}
	}
	if (g.Packages == nil) == (g.Paths == nil) {
		return InlineGrant{}, refuse(reason.InvalidValue, ptr, "an inline grant names exactly one of packages and paths")
	}
	switch g.Ownership {
	case "", OwnershipBindProject, OwnershipNone:
	default:
		return InlineGrant{}, refuse(reason.InvalidValue, ptr+"/ownership", "ownership is bind_project or none")
	}
	if err := checkRepositories(g.Repositories, ptr+"/repositories", in, templates); err != nil {
		return InlineGrant{}, err
	}
	if g.Packages != nil {
		if err := checkPatternSet(*g.Packages, ptr+"/packages", templates); err != nil {
			return InlineGrant{}, err
		}
	}
	if g.Paths != nil {
		if err := checkPatternSet(*g.Paths, ptr+"/paths", templates); err != nil {
			return InlineGrant{}, err
		}
	}
	out := g.clone()
	out.Ownership = g.ResolvedOwnership()
	return out, nil
}

func checkRepositories(list []string, ptr string, in qname.Context, templates map[string]*Template) error {
	if len(list) > maxPatterns {
		return refuse(reason.InvalidPattern, ptr, "a selector list holds at most 256 selectors")
	}
	for i, src := range list {
		p := ptr + "/" + strconv.Itoa(i)
		t, err := ParseTemplate(src)
		if err != nil {
			return under(p, err)
		}
		templates[p] = t
		switch {
		case t.IsLiteral():
			if _, err := parseSelector(src, in); err != nil {
				return refuse(reason.InvalidPattern, p, "invalid repository selector: "+err.Error())
			}
		case t.classLike():
			return refuse(reason.TemplateInvalid, p, "a template never renders a class selector (@…); write the class without a substitution")
		case !t.Anchored():
			return refuse(reason.TemplateUnanchored, p, "a repositories template needs literal text other than * and ? next to every claim substitution, within the same part of project/key, for example {{ … }}-releases, so a claim value alone cannot select a project or a repository")
		}
		if !t.IsLiteral() {
			// The shape of the rendered selector is checked with a stand-in for every substitution: a
			// template of a system mapping names the project (web/{{ … }}-releases), one of a project's
			// mapping names a bare key, so a template of the wrong shape is refused at the save.
			if _, err := parseSelector(t.Skeleton("a0"), in); err != nil {
				return refuse(reason.InvalidPattern, p, "invalid repository selector: "+err.Error())
			}
		}
	}
	return nil
}

func checkPatternSet(set PatternSet, ptr string, templates map[string]*Template) error {
	for _, part := range []struct {
		name string
		list []string
	}{{"include", set.Include}, {"exclude", set.Exclude}} {
		if len(part.list) > maxPatterns {
			return refuse(reason.InvalidPattern, ptr+"/"+part.name, "a pattern list holds at most 256 patterns")
		}
		for i, src := range part.list {
			p := ptr + "/" + part.name + "/" + strconv.Itoa(i)
			t, err := ParseTemplate(src)
			if err != nil {
				return under(p, err)
			}
			templates[p] = t
			if t.IsLiteral() && (src == "" || utf8.RuneCountInString(src) > MaxRenderedLength) {
				return refuse(reason.InvalidPattern, p, "a pattern has 1 to 1024 characters")
			}
		}
	}
	return nil
}

// writeFacts are the writes of a mapping as the rules see them.
type writeFacts struct {
	// policy: a policy or group grants deploy, overwrite or delete.
	policy bool
	// inline: an inline grant does; unbound: one of those is not bind_project.
	inline, unbound bool
}

func writesOf(in SaveInput, grants Spec) writeFacts {
	var w writeFacts
	w.policy = slices.ContainsFunc(in.PolicyActions, Action.Writes)
	for _, g := range grants.Inline {
		if g.Writes() {
			w.inline = true
			w.unbound = w.unbound || g.ResolvedOwnership() != OwnershipBindProject
		}
	}
	return w
}

func (w writeFacts) any() bool { return w.policy || w.inline }

// pinnedBy reports whether a condition pins the issuer: an equals or in leaf on a pin claim (R-CI-005), or, where the
// token names only an identity (R-CI-032, D4), an equals leaf on each of the identity's claims; never a leaf that ignores case.
func pinnedBy(f IssuerFacts, n Node) bool {
	if n.Pins(f.PinClaims) {
		return true
	}
	return f.Roles.Unconfirmed() == UnconfirmedIdentity && pinsAll(n, f.Roles.Identity)
}

func pinsAll(n Node, refs []ClaimRef) bool {
	for _, ref := range refs {
		if !n.PinsEquals(ref) {
			return false
		}
	}
	return len(refs) > 0
}

// checkWriteRules is pin_required (R-CI-005), unprotected_write (R-CI-011) or, on an issuer whose profile names no
// protection claim, unconfirmed_write_unpinned (R-CI-032), and unpinned_write (R-CI-010), in that order.
func checkWriteRules(f IssuerFacts, in SaveInput, grants Spec) error {
	pinned := pinnedBy(f, in.Match)
	w := writesOf(in, grants)
	if f.PublicIssuer && !pinned {
		return refuse(reason.PinRequired, "/match", "the CI issuer is public: the condition needs an equals or in leaf without ignoreCase on one of "+strings.Join(f.PinClaims, ", ")+" at the top level of its all")
	}
	if w.any() {
		if err := checkProtection(f, in); err != nil {
			return err
		}
	}
	if !f.PublicIssuer && !pinned && (w.policy || w.unbound) {
		return refuse(reason.UnpinnedWrite, "/match", "the mapping writes through a policy, a group or an inline grant without ownership bind_project: its condition needs an equals or in leaf without ignoreCase on one of "+strings.Join(f.PinClaims, ", ")+" at the top level of its all")
	}
	return nil
}

// checkProtection is the rule of a write: the issuer's protection claim equals true (R-CI-011), or, where the CI
// system asserts no protection, the exact pins of R-CI-032.
func checkProtection(f IssuerFacts, in SaveInput) error {
	switch f.Roles.Unconfirmed() {
	case Confirmed:
		if !in.Match.RequiresTrue(f.Roles.Protection) && !in.Options.AllowUnprotectedRefs {
			return refuse(reason.UnprotectedWrite, "/match", "the mapping grants deploy, overwrite or delete: its top-level all needs {\"claim\": \""+f.Roles.Protection.String()+"\", \"equals\": true}, or options.allowUnprotectedRefs")
		}
	case UnconfirmedUnnamed:
		return refuse(reason.UnconfirmedWriteUnpinned, "/match", "the CI system confirms no branch protection and the issuer names no repository and ref claim and no identity: no write can be pinned on this issuer")
	default:
		var missing []string
		for _, ref := range f.Roles.WritePins() {
			if !in.Match.PinsEquals(ref) {
				missing = append(missing, ref.String())
			}
		}
		if len(missing) > 0 {
			return refuse(reason.UnconfirmedWriteUnpinned, "/match", "the CI system confirms no branch protection: a write mapping needs an equals leaf without ignoreCase at the top level of its all on each of "+strings.Join(missing, ", "))
		}
	}
	return nil
}

// PinViolation applies the two rules of a saved mapping that the issuer's pin settings decide: pin_required on a
// public issuer (R-CI-005) and unpinned_write on a private one (R-CI-010). in carries the stored condition, the
// stored grants (their ownership resolved) and the actions its policies and groups give. An issuer change that
// switches public_issuer on or removes a claim from pin_claims is refused while a mapping of the issuer would fail
// one of them (Q-CI-50), so no mapping holds a grant that its save would refuse. The every-job mapping
// (IssuerFacts.EveryJob) pins nothing by design and never writes: on a public issuer it is every_job_on_public_issuer,
// on a private one nothing (R-CI-039).
func PinViolation(f IssuerFacts, in SaveInput) error {
	if f.EveryJob {
		if f.PublicIssuer {
			return refuse(reason.EveryJobOnPublicIssuer, "/match", "the issuer is public: \"every job\" would be every job of every account at the CI service")
		}
		return nil
	}
	pinned := pinnedBy(f, in.Match)
	w := writesOf(in, in.Grants)
	switch {
	case f.Provisioning && !pinned:
		return refuse(reason.PinRequired, "/match", "the provisioning choice's condition pins none of "+strings.Join(f.PinClaims, ", "))
	case f.PublicIssuer && !pinned:
		return refuse(reason.PinRequired, "/match", "the condition pins none of "+strings.Join(f.PinClaims, ", "))
	case !f.PublicIssuer && !pinned && (w.policy || w.unbound):
		return refuse(reason.UnpinnedWrite, "/match", "the mapping writes without ownership bind_project and its condition pins none of "+strings.Join(f.PinClaims, ", "))
	}
	return nil
}

// WriteRuleViolation applies every write rule of a save to a saved mapping: pin_required (R-CI-005), unprotected_write
// (R-CI-011) or unconfirmed_write_unpinned (R-CI-032), and unpinned_write (R-CI-010), in that order. in carries the
// stored condition, grants and options and the actions the mapping's policies and groups give it after a policy write.
// A policy write that would make a listed mapping fail one of them is refused (R-CI-013), so no mapping holds a write
// that its save would refuse; the sibling [PinViolation] judges an issuer change, which moves only the pin settings.
// For the every-job mapping (IssuerFacts.EveryJob) the rule is every_job_read_only over the actions its policies and
// groups give it (R-CI-039): a policy write that would give it anything but `read` is refused the same way.
func WriteRuleViolation(f IssuerFacts, in SaveInput) error {
	if f.EveryJob {
		return policiesReadOnly(in.PolicyActions)
	}
	if f.Provisioning {
		if err := checkProvisioning(f, in); err != nil {
			return err
		}
	}
	return checkWriteRules(f, in, in.Grants)
}

// checkOptionsOfTier refuses options.provisioning outside the provisioning tier: what a choice administers is the tier's.
func checkOptionsOfTier(f IssuerFacts, in SaveInput) error {
	if in.Options.Provisioning != nil && !f.Provisioning {
		return refuse(reason.InvalidValue, "/provisioning", "only a provisioning choice names what it administers (PUT /api/v1/ci/issuers/{issuer}/provisioning/{name})")
	}
	return nil
}

// Unconfirmed is the note of R-CI-032 a saved mapping carries: the issuer's case when the mapping writes (inline, or
// through policies and groups whose actions in.PolicyActions holds) and the issuer's profile names no protection
// claim; Confirmed otherwise.
func Unconfirmed(f IssuerFacts, in SaveInput) UnconfirmedCase {
	if !f.Provisioning && !writesOf(in, in.Grants).any() {
		return Confirmed
	}
	return f.Roles.Unconfirmed()
}

// warnings collects the findings of R-CI-010 and R-CI-011 that do not refuse the save, in a fixed
// order: the condition's, the templates', the grants', the options'.
func warnings(f IssuerFacts, in SaveInput, c Checked) []Warning {
	out := []Warning{}
	add := func(code reason.Reason, ptr, detail string, names ...string) {
		out = append(out, Warning{Code: code, Pointer: ptr, Detail: detail, Names: names})
	}
	// The every-job mapping pins nothing by design (R-CI-039): the warning would say what the mapping is for.
	pinned := pinnedBy(f, in.Match)
	if !f.PublicIssuer && !pinned && !f.EveryJob {
		add(reason.WarnUnpinnedCondition, "/match", "the condition pins no immutable ID claim ("+strings.Join(f.PinClaims, ", ")+"); a path claim follows renames and transfers, and a project that inherits a released path matches (H-30)", f.PinClaims...)
	}
	if w := provisioningWarning(f, in); w != nil {
		out = append(out, *w)
	}
	walkLeaves(in.Match, "/match", func(leaf Node, ptr string) {
		switch name := leaf.claimName(); {
		case name == "sub" && (leaf.Glob != nil || leaf.Regex != nil):
			add(reason.WarnSubjectPattern, ptr, "a glob or regex on sub: a repository can reconfigure the components of sub; test the separate claims (the repository ID, the ref type, the ref, …)")
		case slices.Contains(f.Roles.Mutable, name):
			add(reason.WarnMutableUserClaim, ptr, "a condition on "+name+": users of the CI system can change it", name)
		}
	})
	writes := writesOf(in, c.Grants).any()
	if ev := f.Roles.Event.Top(); writes && ev != "" && !in.Match.TestsClaim(ev) {
		add(reason.WarnWriteWithoutEvent, "/match", "a write mapping without a condition on "+ev+": allowlist the events that may write (a push, a schedule); a merge or pull request should not write", ev)
	}
	out = append(out, templateWarnings(f, in, c)...)
	for i, g := range c.Grants.Inline {
		if g.Writes() && in.Grants.Inline[i].Ownership == OwnershipNone {
			add(reason.WarnSharedOwnership, "/grants/inline/"+strconv.Itoa(i)+"/ownership", "a writing grant with ownership none: the mapping owns the names it claims, so every project it matches can publish versions of them")
		}
	}
	out = append(out, derivedWarnings(f, in, c)...)
	if in.Options.AllowUnprotectedRefs {
		add(reason.WarnUnprotectedRefsAllowed, "/options/allowUnprotectedRefs", "the mapping may write from unprotected refs: anyone who can push a branch matching the condition gets its grants")
	}
	return out
}

// templateWarnings are repository_template_unconstrained and unguarded_template_claim, ordered by the
// pointer of the pattern (numbers numerically), so a save answers the same list every time.
func templateWarnings(f IssuerFacts, in SaveInput, c Checked) []Warning {
	ptrs := make([]string, 0, len(c.Templates))
	for p := range c.Templates {
		ptrs = append(ptrs, p)
	}
	slices.SortFunc(ptrs, comparePointers)
	guarded := in.Match.GuardedClaims()
	var out []Warning
	for _, p := range ptrs {
		t := c.Templates[p]
		if strings.Contains(p, "/repositories/") && t.unconstrained() {
			out = append(out, Warning{
				Code: reason.WarnRepositoryTemplateUnconstraint, Pointer: p,
				Detail: "a repositories template without a require filter: every project inside the pin chooses the substituted value through its own path, so it can select any existing repository whose key fits the literal part",
			})
		}
		for _, name := range t.ClaimNames() {
			if name == ValueSource && strings.HasPrefix(p, "/grants/groupsFromClaim/") {
				continue // the element of the claim, which derivedWarnings judges
			}
			if !slices.Contains(f.RequiredClaims, name) && !slices.Contains(guarded, name) {
				out = append(out, Warning{
					Code: reason.WarnUnguardedTemplateClaim, Pointer: p, Names: []string{name},
					Detail: "the template uses the claim " + name + ", which the issuer does not require and no top-level present: true guards; a token without it fails the exchange with grant_render_failed",
				})
			}
		}
	}
	return out
}

// comparePointers orders JSON pointers by their tokens, numbers numerically.
func comparePointers(a, b string) int {
	at, bt := strings.Split(a, "/"), strings.Split(b, "/")
	for i := 0; i < len(at) && i < len(bt); i++ {
		if at[i] == bt[i] {
			continue
		}
		an, errA := strconv.Atoi(at[i])
		bn, errB := strconv.Atoi(bt[i])
		if errA == nil && errB == nil {
			return an - bn
		}
		return strings.Compare(at[i], bt[i])
	}
	return len(at) - len(bt)
}
