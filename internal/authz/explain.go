package authz

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The decision explanation (R-AUTHZ-024, POST /api/v1/authz/explain): why a subject can or cannot act on a coordinate. The
// explanation is the evaluator that enforces decisions run in trace mode (R-API-034): evaluateWith and allowedAction record their
// checks into a trace when the evaluation state carries one (evalState.trace), and every request's decision carries none. Nothing of
// the rules is written twice: what decides is evaluateWith, what the answer shows is what it recorded. This file holds the trace and
// the engine's part, which reads only the index; explain_service.go adds the gate, the subject of another principal or a token, the
// ownership check and the names, which read the database.

// The checks a step names (R-AUTHZ-024 `check`), in evaluation order.
const (
	CheckPrincipal        = "principal"
	CheckCredential       = "credential"
	CheckExposure         = "exposure"
	CheckRepository       = "repository"
	CheckAnonymousVirtual = "anonymous-virtual"
	CheckVirtualGate      = "virtual-gate"
	CheckDeployTarget     = "deploy-target"
	CheckBypass           = "bypass"
	CheckLevel            = "level"
	CheckMetadataRead     = "metadata-read"
	CheckGrant            = "grant"
	CheckScope            = "scope"
	CheckCICaps           = "ci-caps"
	CheckOwnership        = "ownership"
	CheckShadowing        = "shadowing"
	CheckPopulate         = "populate"
)

// The results of a step.
const (
	ResultAllow = "allow"
	ResultDeny  = "deny"
	// ResultSkip: the check does not apply to the coordinate (no level reads it, ownership is not checked).
	ResultSkip = "skip"
	// ResultInfo: a fact that decides nothing.
	ResultInfo = "info"
	// ResultConditional: only a CI job whose claims render to the coordinate holds the action.
	ResultConditional = "conditional"
)

// The kinds of a step's source (R-AUTHZ-024 `sources`).
const (
	SourceKindPolicy     = "policy"
	SourceKindRole       = "role"
	SourceKindAccount    = "account"
	SourceKindSystemRole = "system-role"
	SourceKindCapability = "capability"
	SourceKindVisibility = "visibility"
	SourceKindCIInline   = "ci-inline"
	SourceKindOwnership  = "ownership"
)

// ExposureHidden is the exposure of a deploy-target step whose target the endpoint the question was asked on does not show.
const ExposureHidden = "hidden"

// ExplainSource is one source of an action in a step.
type ExplainSource struct {
	Kind string
	// Name is a policy's name within its project, the repository's service account, a capability or a level; Project and Role a
	// policy's project and a project role, Role also a system role.
	Name, Project, Role string
	// Via is the reference of the principal of the subject's set the source names (the user, a group, a CI mapping).
	Via   string
	viaID string
	// Ordinal is the position of a CI inline grant in its mapping, from 0; Ownership its ownership mode (none, bind_project);
	// Template its selectors and patterns as written, for a grant that renders from a job's claims, which is Conditional.
	Ordinal     *int
	Ownership   string
	Template    []string
	Conditional bool
}

// ExplainOwnership is what package ownership makes of a publish of the name's next version (R-AUTHZ-018).
type ExplainOwnership struct {
	State    string
	Versions bool
	// Verdict is the effective read's word for it: bypass, owner, manage, free, not-owner.
	Verdict string
	// Owners are the name's owners; OwnersHidden says they are not named to the caller (R-API-048), and then the reservation's
	// are not either.
	Owners       []Owner
	OwnersHidden bool
	Reservation  *EffectiveReservation

	// spelling is the claimed name of another spelling whose state and owners these are, "" for the name's own.
	spelling string
}

// ExplainStep is one check of the evaluation.
type ExplainStep struct {
	Check string
	// Action is the action the step decides, "" for a step of the whole coordinate.
	Action  Action
	Result  string
	Decides bool
	// Reason is the reason code of R-AUTHZ-029 the step gives, "" for none.
	Reason string
	Detail string
	// Repository is the repository the step is decided on where it is not the coordinate's own: a virtual repository's deployment target,
	// "" where the endpoint the question was asked on does not show it (hideTarget).
	Repository string
	// Level is the visibility level of a level step.
	Level string
	// Endpoint, Rule and Exposure are an exposure step's: the endpoint, the rule that exposes the item and why it is exposed or hidden.
	// Exposure is ExposureHidden in the step of a deployment target the answer does not name.
	Endpoint, Rule, Exposure string
	Sources                  []ExplainSource
	Ownership                *ExplainOwnership
	// CacheFillAction is the cacheFillAction of a remote repository in a populate step.
	CacheFillAction string
}

// ExplainRole is the subject's role in the repository's project and the members it came through.
type ExplainRole struct {
	Project string
	Role    ProjectRole
	Via     []string
}

// ExplainToken is the token an explanation is about.
type ExplainToken struct {
	ID, Type  string
	ExpiresAt *time.Time
}

// ExplainSubject is who was explained, as the decision point sees it.
type ExplainSubject struct {
	// Principal is the reference; Kind user, group, service_account, ci_mapping, anonymous, or other for a subject a fixed rule
	// decides.
	Principal, Kind string
	Principals      []string
	Internal        bool
	ProjectRole     *ExplainRole
	Capabilities    []Capability
	Scope           *scope.Scope
	Token           *ExplainToken
	ProjectIdentity string
}

// ExplainCoordinate is what was asked; Known is false where the repository is unknown or hidden from the caller (Engine.explains), and
// then Class and Format are empty.
type ExplainCoordinate struct {
	Repository    qname.Repo
	Known         bool
	Class         repository.Class
	Format        string
	Package, Path string
	Actions       []Action
	Endpoint      string
}

// Explanation is the answer of an explanation (R-AUTHZ-024).
type Explanation struct {
	// Decision is the one the enforcement gives a request for the first refused action in the order asked, or the allow of them
	// all; Status its HTTP status.
	Decision    Decision
	Status      int
	Conditional bool
	Subject     ExplainSubject
	Coordinate  ExplainCoordinate
	Steps       []ExplainStep
	Epoch       int64
}

// MaxExplainActions is the most actions one explanation asks: the six of R-AUTHZ-006, each at most once.
const MaxExplainActions = 6

// trace is what one action's evaluation records. Every method is a no-op on a nil trace, the request path's.
type trace struct {
	action Action
	steps  []ExplainStep
	// srcs are the sources the checks found; mark is where the current grant step's begin, gateMark where the gate's.
	srcs           []ExplainSource
	mark, gateMark int
	// muted: the gate of a virtual repository is running, whose checks the gate's one step sums up.
	muted bool
	// repo is the repository the action is decided on when it is not the coordinate's own (a deployment target).
	repo string
	// readByGate: a read on a virtual repository, which its gate decided (R-AUTHZ-009 rule 2).
	readByGate bool
}

// tracer is the state's trace, nil for a nil state.
func (st *evalState) tracer() *trace {
	if st == nil {
		return nil
	}
	return st.trace
}

func (t *trace) add(s ExplainStep) {
	if t == nil || t.muted {
		return
	}
	if s.Action == "" {
		s.Action = t.action
	}
	if s.Repository == "" {
		s.Repository = t.repo
	}
	t.steps = append(t.steps, s)
}

func (t *trace) source(s ExplainSource) {
	if t != nil {
		t.srcs = append(t.srcs, s)
	}
}

// sourceMark is the count of sources recorded so far, for drop; 0 without a trace.
func (t *trace) sourceMark() int {
	if t == nil {
		return 0
	}
	return len(t.srcs)
}

// drop forgets the sources recorded since mark: a CI contribution whose triggering user's bound took its grants away gives none
// (Q-AUTHZ-424).
func (t *trace) drop(mark int) {
	if t != nil && mark <= len(t.srcs) {
		t.srcs = t.srcs[:mark]
	}
}

func (t *trace) mute(on bool) {
	if t == nil {
		return
	}
	t.muted = on
	if on {
		t.gateMark = len(t.srcs)
	}
}

func (t *trace) since(mark int) []ExplainSource {
	return slices.Clone(t.srcs[min(mark, len(t.srcs)):])
}

// roleSources records a project role as a source, once per member it came through.
func (t *trace) roleSources(p *projectInfo, sub Subject, role ProjectRole) {
	_, via := p.roleVia(sub)
	for _, id := range via {
		t.source(ExplainSource{Kind: SourceKindRole, Project: p.key, Role: role.String(), viaID: id})
	}
}

func (t *trace) bypass(a Action, st *evalState) {
	if t == nil {
		return
	}
	mark := len(t.srcs)
	roles := st.idx.rolesOf(st.sub)
	for _, r := range Roles() {
		if roles.has(r) && roleCaps(r).has(ContentBypass) {
			t.source(ExplainSource{Kind: SourceKindSystemRole, Role: string(r)})
		}
	}
	t.add(ExplainStep{
		Check: CheckBypass, Action: a, Result: ResultAllow, Reason: ReasonAllowRole, Sources: t.since(mark),
		Detail: "content:bypass passes every check of the coordinate.",
	})
}

func (t *trace) level(a Action, lv Level, result string, sub Subject) {
	if t == nil {
		return
	}
	s := ExplainStep{Check: CheckLevel, Action: a, Result: result, Level: lv.String()}
	switch result {
	case ResultAllow:
		s.Reason = ReasonAllowVisibility
		s.Sources = []ExplainSource{{Kind: SourceKindVisibility, Name: lv.String()}}
		t.source(s.Sources[0])
		s.Detail = fmt.Sprintf("The level %s reads it for this subject.", lv)
	case ResultInfo:
		s.Detail = fmt.Sprintf("The level %s reads the repository and its files by their paths, never a listing of it.", lv)
	default:
		s.Detail = levelSkipped(lv, sub)
	}
	t.add(s)
}

// levelSkipped says why a level does not read for the subject.
func levelSkipped(lv Level, sub Subject) string {
	switch {
	case lv == LevelInternal && sub.CI != nil && sub.CI.PublicIssuer:
		return "The level internal reads for internal subjects only, and the token of a public CI issuer is not one."
	case lv == LevelInternal && !sub.Internal():
		return "The level internal reads for internal subjects only, and this subject is not one."
	case lv == LevelInternal || lv == LevelPublic:
		return fmt.Sprintf("The level %s reads no further for this subject.", lv)
	}
	return "The level private reads for no one beyond the grants."
}

// levelOf is the level of the part of the repository the coordinate reads.
func levelOf(r *repoInfo, c Coordinate) Level {
	if c.Part == PartWiki {
		return r.wiki
	}
	return r.artifacts
}

func (t *trace) metadataRead(a Action) {
	if t == nil {
		return
	}
	src := ExplainSource{Kind: SourceKindCapability, Name: string(ContentMetadataRead)}
	t.source(src)
	t.add(ExplainStep{
		Check: CheckMetadataRead, Action: a, Result: ResultAllow, Reason: ReasonAllowRole, Sources: []ExplainSource{src},
		Detail: "content:metadata-read reads the metadata of every repository, never an artifact.",
	})
}

func (t *trace) beginGrants() {
	if t != nil {
		t.mark = len(t.srcs)
	}
}

func (t *trace) grants(a Action, result, reason string) {
	if t == nil {
		return
	}
	srcs := t.since(t.mark)
	s := ExplainStep{Check: CheckGrant, Action: a, Result: result, Reason: reason, Sources: srcs}
	switch {
	case result == ResultAllow && len(srcs) == 1:
		s.Detail = fmt.Sprintf("%s is granted by one source.", a)
	case result == ResultAllow:
		s.Detail = fmt.Sprintf("%s is granted by %d sources.", a, len(srcs))
	case reason == ReasonUnlisted:
		s.Detail = "The repository is unlisted: its level reads no listing, and no grant gives it."
	case reason == ReasonTriggeringUser:
		// The user is not named: the issuance record names it to holders of tokens:read (Q-AUTHZ-424).
		s.Detail = fmt.Sprintf("The mappings that give %s here are bound to the user who triggered the job, whose own rights do not.", a)
	default:
		s.Detail = fmt.Sprintf("No policy, project role or account grant gives %s here.", a)
	}
	t.add(s)
}

func (t *trace) scope(a Action, result, reason string) {
	if t == nil {
		return
	}
	s := ExplainStep{Check: CheckScope, Action: a, Result: result, Reason: reason, Detail: "The token's scope admits it."}
	if result == ResultDeny {
		s.Detail = fmt.Sprintf("The token's scope does not admit %s here: a scope is a ceiling over what the principal holds.", a)
	}
	t.add(s)
}

func (t *trace) ciCaps(a Action) {
	if t == nil {
		return
	}
	t.add(ExplainStep{Check: CheckCICaps, Action: a, Result: ResultInfo, Detail: "A CI token never holds manage."})
}

func (t *trace) anonymousVirtual(reason string) {
	t.add(ExplainStep{
		Check: CheckAnonymousVirtual, Action: Read, Result: ResultDeny, Reason: reason,
		Detail: "An anonymous caller reads through a virtual repository only where it and every member have public artifacts.",
	})
}

func (t *trace) gate(result, reason string) {
	if t == nil {
		return
	}
	s := ExplainStep{
		Check: CheckVirtualGate, Result: result, Reason: reason, Sources: t.since(t.gateMark),
		Detail: "Read on the virtual repository opens it; content is decided on the member that holds it.",
	}
	if result == ResultDeny {
		s.Detail = "Without read on the virtual repository nothing passes through it."
	}
	t.add(s)
}

func (t *trace) deployTarget(name qname.Repo, ok bool) {
	if t == nil {
		return
	}
	s := ExplainStep{
		Check: CheckDeployTarget, Result: ResultInfo, Repository: name.String(),
		Detail: fmt.Sprintf("A write is decided on the deployment target %s.", name),
	}
	if !ok {
		s.Result, s.Reason, s.Repository = ResultDeny, ReasonNoGrant, ""
		s.Detail = "The virtual repository has no deployment target, so it takes no write."
	}
	t.add(s)
	if ok {
		t.repo = name.String()
	}
}

func (t *trace) readThroughGate() {
	if t != nil {
		t.readByGate = true
	}
}

// accountSource is the source of a repository's service account from its decision source "account:sa:<name>".
func accountSource(source string) ExplainSource {
	return ExplainSource{Kind: SourceKindAccount, Name: strings.TrimPrefix(source, "account:sa:")}
}

// policySource is the source of a policy grant named by the principal viaID of the set.
func policySource(stored, viaID string) ExplainSource {
	project, name := splitPolicyName(stored)
	s := ExplainSource{Kind: SourceKindPolicy, Name: name, viaID: viaID}
	if project != nil {
		s.Project = *project
	}
	return s
}

// inlineSource is the source of a CI token's inline grant.
func inlineSource(c *ciContribution, n int, g claims.InlineGrant) ExplainSource {
	return ExplainSource{Kind: SourceKindCIInline, Ordinal: &n, Ownership: string(g.ResolvedOwnership()), viaID: c.pid, Via: "ci:" + c.name}
}

// sourceOfDecision reads a source of Decision.Sources (R-AUTHZ-029) as an explanation's source: the ownership check names what
// allowed manage that way.
func sourceOfDecision(s string) ExplainSource {
	switch {
	case s == SourceOwnership:
		return ExplainSource{Kind: SourceKindOwnership}
	case strings.HasPrefix(s, "account:sa:"):
		return accountSource(s)
	case strings.HasPrefix(s, "role:"):
		rest := strings.TrimPrefix(s, "role:")
		if project, role, ok := strings.Cut(rest, ":"); ok {
			return ExplainSource{Kind: SourceKindRole, Project: project, Role: role}
		}
		return ExplainSource{Kind: SourceKindSystemRole, Role: rest}
	case strings.HasPrefix(s, "capability:"):
		return ExplainSource{Kind: SourceKindCapability, Name: strings.TrimPrefix(s, "capability:")}
	case strings.HasPrefix(s, "visibility:"):
		return ExplainSource{Kind: SourceKindVisibility, Name: strings.TrimPrefix(s, "visibility:")}
	case strings.HasPrefix(s, "ci-inline:"):
		ref, n, _ := strings.Cut(strings.TrimPrefix(s, "ci-inline:"), "#")
		out := ExplainSource{Kind: SourceKindCIInline, Via: "ci:" + ref}
		var ord int
		if _, err := fmt.Sscanf(n, "%d", &ord); err == nil {
			out.Ordinal = &ord
		}
		return out
	}
	return policySource(s, "")
}

// actionTrace is one action's evaluation in trace mode.
type actionTrace struct {
	action Action
	c      Coordinate
	d      Decision
	steps  []ExplainStep
	gate   bool
}

// traceActions evaluates each action alone, in trace mode, as POST /authz/check decides it (a read as a metadata read, any other
// action as a write; a package without a path on its document's path): the decision of each is evaluateWith's, and its steps are
// what that evaluation recorded, after the endpoint's exposure. A subject a fixed rule decides records no steps.
func (e *Engine) traceActions(idx *Index, sub Subject, c Coordinate, actions []Action) []actionTrace {
	out := make([]actionTrace, 0, len(actions))
	for _, a := range actions {
		ca := c
		ca.Actions, ca.Kind = []Action{a}, KindMetadata
		if a != Read {
			ca.Kind = KindWrite
		}
		ca = e.atPackage(idx, ca)
		at := actionTrace{action: a, c: ca}
		if s, ok := e.exposureStep(idx, sub, ca, a); ok {
			at.steps = append(at.steps, s)
		}
		st := e.newEvalState(idx, sub)
		st.trace = &trace{action: a}
		at.d = e.evaluateWith(idx, sub, st, ca)
		at.steps = append(at.steps, st.trace.steps...)
		at.gate = st.trace.readByGate
		out = append(out, at)
	}
	return out
}

// exposureStep is the endpoint's exposure of one action (R-EP-013): none without an endpoint, which has no ceiling.
func (e *Engine) exposureStep(idx *Index, sub Subject, c Coordinate, a Action) (ExplainStep, bool) {
	cl := e.o.Ceiling
	if sub.Endpoint == "" || cl == nil {
		return ExplainStep{}, false
	}
	s := ExplainStep{Check: CheckExposure, Action: a, Endpoint: sub.Endpoint, Result: ResultAllow}
	switch cl.Admits(idx, sub.Endpoint, c, a) {
	case CeilingAdmits:
		s.Detail = fmt.Sprintf("The endpoint %s exposes it.", sub.Endpoint)
	case CeilingReadOnly:
		s.Result, s.Reason = ResultDeny, ReasonEndpointReadOnly
		s.Detail = fmt.Sprintf("The endpoint %s serves content under exposure rules and takes no write.", sub.Endpoint)
	default:
		s.Result, s.Reason = ResultDeny, ReasonExposure
		s.Detail = fmt.Sprintf("The endpoint %s does not expose it: no enabled rule admits it.", sub.Endpoint)
	}
	if ec, ok := cl.(*ExposureCeiling); ok {
		s.Rule, s.Exposure = ec.explainAt(idx, sub.Endpoint, c, a)
	}
	return s, true
}

// traceMissing explains the actions on a repository the index does not hold, on one the request's endpoint hides (Q-AUTHZ-472), and
// for a caller who explains itself on one it may not read (R-AUTHZ-016): the coordinate is decided with no repository, so the exposure,
// the decision and the steps are those of a missing one, byte for byte, and nothing of the repository enters them.
func (e *Engine) traceMissing(idx *Index, sub Subject, c Coordinate, actions []Action) []actionTrace {
	none := Coordinate{Package: c.Package, Path: c.Path}
	out := make([]actionTrace, 0, len(actions))
	for _, a := range actions {
		ca := none
		ca.Actions, ca.Kind = []Action{a}, KindMetadata
		if a != Read {
			ca.Kind = KindWrite
		}
		at := actionTrace{action: a, c: ca, d: e.evaluate(idx, sub, ca)}
		if s, ok := e.exposureStep(idx, sub, ca, a); ok {
			s.Rule, s.Exposure = "", ""
			at.steps = append(at.steps, s)
		}
		if at.d.Reason != ReasonExposure && at.d.Reason != ReasonEndpointReadOnly {
			at.steps = append(at.steps, ExplainStep{
				Check: CheckRepository, Action: a, Result: ResultDeny, Reason: at.d.Reason,
				Detail: "No repository of this name is known.",
			})
		}
		out = append(out, at)
	}
	return out
}

// traceHidden explains the actions on a package or a path that the endpoint the question was asked on hides inside a repository it shows
// (Q-AUTHZ-472): the exposure alone, decided before any grant or owner is read, so a name that exists and one that does not have
// one answer. The step names no endpoint, which would be the question's, and no rule.
func (e *Engine) traceHidden(idx *Index, sub Subject, c Coordinate, actions []Action) []actionTrace {
	out := make([]actionTrace, 0, len(actions))
	for _, a := range actions {
		out = append(out, actionTrace{
			action: a, c: c, d: e.refusal(sub, c, nil, ReasonExposure, a, idx.label.AuthzEpoch),
			steps: []ExplainStep{{
				Check: CheckExposure, Action: a, Result: ResultDeny, Reason: ReasonExposure, Detail: "The endpoint you ask on does not expose it.",
			}},
		})
	}
	return out
}

// hideTarget leaves out the deployment target of a write on a virtual repository where the endpoint the question was asked on does not
// show the coordinate c on it (Q-AUTHZ-472): its name and every step decided on it, the grants, the owners and the reservation there.
// The decision stays, and the target's step carries it.
func (e *Engine) hideTarget(idx *Index, caller Subject, c Coordinate, at *actionTrace) {
	i := slices.IndexFunc(at.steps, func(s ExplainStep) bool { return s.Check == CheckDeployTarget && s.Repository != "" })
	if i < 0 {
		return
	}
	c.Repository = idx.repo(c.Repository).deployTarget
	if e.shows(idx, caller, c) {
		return
	}
	s := &at.steps[i]
	s.Repository, s.Exposure, s.Result, s.Reason = "", ExposureHidden, ResultAllow, at.d.Reason
	s.Detail = "A write is decided on the deployment target, which this endpoint does not show."
	switch {
	case slices.ContainsFunc(at.steps[i+1:], func(s ExplainStep) bool { return s.Result == ResultConditional }):
		s.Result = ResultConditional
	case at.d.Outcome != Allow:
		s.Result = ResultDeny
	}
	at.steps = at.steps[:i+1]
}

// markDecides marks the step that decided the action: for a refusal the last step that refused, for an allow the step whose
// source allowed it (content:bypass, a level, content:metadata-read, a grant, a deployment target the answer does not name, or for a
// read on a virtual repository its gate).
func markDecides(at *actionTrace) {
	steps := at.steps
	if at.d.Outcome != Allow {
		for i := len(steps) - 1; i >= 0; i-- {
			if steps[i].Result == ResultDeny {
				steps[i].Decides = true
				return
			}
		}
		return
	}
	for i := range steps {
		if steps[i].Result != ResultAllow {
			continue
		}
		switch steps[i].Check {
		case CheckBypass, CheckLevel, CheckMetadataRead, CheckGrant, CheckDeployTarget:
			steps[i].Decides = true
			return
		case CheckVirtualGate:
			if at.gate {
				steps[i].Decides = true
				return
			}
		}
	}
}

// combine is the answer's decision: the first refused action's in the order asked, else an allow with the strongest reason of them
// all (R-AUTHZ-029).
func combine(ats []actionTrace, epoch int64) Decision {
	reason := ""
	for _, at := range ats {
		if at.d.Outcome != Allow {
			return at.d
		}
		reason = strongerReason(reason, at.d.Reason)
	}
	if reason == "" {
		reason = ReasonAllowGrant
	}
	return Decision{Outcome: Allow, Reason: reason, Epoch: epoch}
}

// statusOf is the HTTP status a request decided so gets (R-AUTHZ-016).
func statusOf(o Outcome) int {
	switch o {
	case Allow:
		return 200
	case DenyUnauthenticated:
		return 401
	case DenyHidden:
		return 404
	}
	return 403
}

// explainKind is the kind an explanation names for a subject.
func explainKind(sub Subject) string {
	switch {
	case sub.Anonymous:
		return "anonymous"
	case isSystem(sub) || isCertificate(sub) || isLink(sub) || kindOf(sub) == kindBastion:
		return "other"
	}
	switch kindOf(sub) {
	case kindServiceAccount:
		return dbServiceAcct
	case kindCI:
		return dbCIMapping
	}
	return dbUser
}

// principalRefs is the subject's principal set by reference (R-AUTHZ-002), as GET /authz/me names it.
func principalRefs(sub Subject) []string {
	if sub.Anonymous {
		return []string{"anonymous"}
	}
	var out []string
	switch kindOf(sub) {
	case kindServiceAccount:
		out = append(out, "sa:"+sub.Name)
	case kindCI:
		out = append(out, sub.Mappings...)
	case kindBastion:
		return nil
	default:
		if sub.ID != "" {
			out = append(out, "user:"+sub.Name)
		}
	}
	for _, g := range sub.Groups {
		out = append(out, "group:"+g.Name)
	}
	return out
}

// refsOf maps the principal IDs the subject's sources may name to their references: its user or service account, its groups, its CI
// mappings and the groups they list, which the index names.
func refsOf(idx *Index, sub Subject) map[string]string {
	out := map[string]string{}
	if sub.ID != "" && !sub.Anonymous {
		switch kindOf(sub) {
		case kindServiceAccount:
			out[sub.ID] = "sa:" + sub.Name
		case kindCI:
		default:
			out[sub.ID] = "user:" + sub.Name
		}
	}
	for _, g := range sub.Groups {
		out[g.ID] = "group:" + g.Name
	}
	for _, m := range sub.Mappings {
		if id := idx.ci[strings.TrimPrefix(m, "ci:")]; id != "" {
			out[id] = m
		}
	}
	if sub.CI != nil {
		for _, c := range sub.CI.Contributions {
			for _, gid := range append(slices.Clone(c.Groups), c.ClaimGroups...) {
				if name := idx.groupNames[gid]; name != "" {
					out[gid] = "group:" + name
				}
			}
		}
	}
	for _, p := range sub.CIPrincipals {
		// The service accounts of R-CI-024 and their groups; a triggering user gives no grant, so no source names it.
		if p.Kind == principal.KindServiceAccount {
			out[p.ID] = "sa:" + p.Name
			for _, g := range p.Groups {
				out[g.ID] = "group:" + g.Name
			}
		}
	}
	if sub.Anonymous {
		out[AnonymousID] = "anonymous"
	}
	return out
}

// subjectOn is the subject block of the answer on the index: the principal set, whether it is internal, its role in the project of
// r (nil for an unknown repository), the capabilities its credential exercises and its scope.
func (e *Engine) subjectOn(idx *Index, sub Subject, r *repoInfo) ExplainSubject {
	out := ExplainSubject{
		Kind: explainKind(sub), Principals: principalRefs(sub), Internal: sub.Internal(),
		Capabilities: e.capabilities(idx, sub).list(), Scope: sub.Scope,
	}
	if len(out.Principals) > 0 {
		out.Principal = out.Principals[0]
	}
	if p, ok := sub.CIRepository(); ok {
		out.ProjectIdentity = p.Ref()
	}
	if r != nil && r.proj != nil {
		if role, via := r.proj.roleVia(sub); role != ProjectRoleNone {
			refs := refsOf(idx, sub)
			pr := &ExplainRole{Project: r.proj.key, Role: role}
			for _, id := range via {
				pr.Via = append(pr.Via, refs[id])
			}
			out.ProjectRole = pr
		}
	}
	return out
}

// nameSources fills the references of the sources' principals.
func nameSources(steps []ExplainStep, refs map[string]string) {
	for i := range steps {
		for j := range steps[i].Sources {
			s := &steps[i].Sources[j]
			if s.Via == "" && s.viaID != "" {
				s.Via = refs[s.viaID]
			}
		}
	}
}
