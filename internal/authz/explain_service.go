package authz

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The service part of the explanation (R-AUTHZ-024): who may ask about whom, the subject of another principal or of a token, and
// what the database adds to the engine's trace (the ownership of a name, a CI mapping's stored grants). The authentication layer
// resolves a principal or a token (auth.ExplainResolver, through WhoResolver), so nothing here reads a credential; the subject is
// built here, where every authz.Subject is built (archtest R-EP-013).
//
// The work of one explanation is bounded: at most MaxExplainActions evaluations of the trace, each the work of one decision of the
// subject on the index; one principal lookup through the principal cache, or one token row; and at most two read-only transactions:
// a CI mapping's row, and a name's state, owners, reservation, versions and the names of the claim's mappings (at most seven
// statements). No upstream is contacted, nothing is audited or counted.

// Who is a principal or a token as the authentication layer resolves it for an explanation.
type Who struct {
	// Kind is the principal's kind (user, break_glass, group, service_account, ci); ID and Name its row.
	Kind     principal.Kind
	ID, Name string
	// Active is false for a principal that is disabled or locked: it holds no working credential.
	Active bool
	// Groups and External are the principal's groups and external status now (R-AUTH-044), as the principal cache holds them; for a
	// group, External is its switch that marks its members external.
	Groups   []principal.GroupRef
	External bool
	// Token is the token explained; nil for a principal.
	Token *WhoToken
}

// WhoToken is a token by its ID: its type, expiry and state, its scope and a CI token's frozen grants; never its value.
type WhoToken struct {
	ID, Type  string
	ExpiresAt *time.Time
	Revoked   bool
	Scope     scope.Scope
	CI        *claims.Frozen
	// CIPrincipals are the triggering users and service accounts the bundle names, as a request would read them now (Q-AUTH-666).
	CIPrincipals []CIPrincipal
}

// WhoResolver resolves who an explanation is about. auth.ExplainResolver implements it over the principal cache and the token rows.
type WhoResolver interface {
	// Principal resolves a reference: 422 with the reason unknown for one that names no principal.
	Principal(ctx context.Context, ref Ref) (Who, error)
	// Token resolves a token ID: 404 for one that does not exist; a revoked token resolves with Token.Revoked.
	Token(ctx context.Context, id string) (Who, error)
}

// ExplainQuery is the question of an explanation.
type ExplainQuery struct {
	// Principal (a reference) or TokenID (a token by its ID), at most one; neither explains the caller's own credential.
	Principal, TokenID string
	Repository         qname.Repo
	// Package and Path as asked, at most one; PathPackage and PathVersion are the package and the version the repository's format gives
	// Path, completed by the API ("" for none).
	Package, Path, PathPackage, PathVersion string
	Actions                                 []Action
	// Endpoint names a configured endpoint whose exposure is applied; "" applies none.
	Endpoint string
}

// asked is how the explanation was asked: about the caller itself (self) or another subject, and whether the caller reads
// everything (full: policies:read and identities:read).
type asked struct {
	self, full bool
	// readOnly says that the endpoint the question was asked on has exposure rules, so it takes no write.
	readOnly bool
	who      *Who
	// group is the group explained as what its membership gives.
	group bool
	// mapping is the stored specification of a CI mapping explained without a token.
	mapping *claims.Spec
	// origin is where the jobs of that mapping can come from, nil where its condition does not parse.
	origin *jobOrigin
	// project is the context of a project tier's selectors.
	project string
}

// Explain answers the explanation on the request's index. The gate (R-AUTHZ-024, Q-AUTHZ-401): every signed-in caller explains its
// own credential and its own tokens; another principal needs policies:read and identities:read, another's token tokens:read as well,
// refused with 403 before the reference is resolved, so a refused caller learns nothing of principals. A caller who explains itself
// gets the answer of a missing repository for one it may not read, and the owners of a name only where it may read the package. Every
// caller gets that answer for a repository the request's own endpoint hides, the exposure alone for a package or a path it hides in one
// it shows, no word of a deployment target it hides, and no ownership of a name on an endpoint with exposure rules (Q-AUTHZ-472).
func (o *Ownership) Explain(ctx context.Context, idx *Index, caller Subject, eq ExplainQuery, who WhoResolver) (Explanation, error) {
	if caller.Anonymous {
		return Explanation{}, Unauthenticated()
	}
	if err := o.e.validateExplain(eq); err != nil {
		return Explanation{}, err
	}
	in := asked{full: o.e.HoldsOn(idx, caller, string(PoliciesRead)) && o.e.HoldsOn(idx, caller, string(IdentitiesRead))}
	in.readOnly = o.e.o.Ceiling != nil && o.e.o.Ceiling.Admits(idx, caller.Endpoint, Coordinate{Repository: eq.Repository}, Deploy) == CeilingReadOnly
	sub, err := o.explainSubject(ctx, idx, caller, eq, who, &in)
	if err != nil {
		return Explanation{}, err
	}
	out := Explanation{Epoch: idx.Epoch(), Coordinate: ExplainCoordinate{Repository: eq.Repository, Actions: eq.Actions, Endpoint: eq.Endpoint}}
	if stopped, ok := o.e.explainStanding(idx, sub, in, &out); ok {
		return stopped, nil
	}
	r := idx.repo(eq.Repository)
	if r == nil || !o.e.explains(idx, caller, sub, in, eq.Repository) {
		// R-AUTHZ-016, R-EP-014: decided on the question as asked, before the repository's format spells the package or completes a
		// path to one, so the answer is a missing repository's, byte for byte.
		out.Coordinate.Package, out.Coordinate.Path = eq.Package, eq.Path
		o.e.finish(idx, &out, sub, in, o.e.traceMissing(idx, sub, Coordinate{Package: eq.Package, Path: eq.Path}, eq.Actions))
		return out, nil
	}
	c := Coordinate{
		Repository: eq.Repository, Package: o.e.normalizeName(r.Format, firstNonEmpty(eq.Package, eq.PathPackage)), Path: eq.Path, Version: eq.PathVersion,
	}
	out.Coordinate.Known, out.Coordinate.Class, out.Coordinate.Format = true, r.Class, r.Format
	out.Coordinate.Package, out.Coordinate.Path = c.Package, c.Path
	out.Subject = o.e.subjectFor(idx, sub, in, r)
	if !o.e.shows(idx, caller, c) {
		o.e.finish(idx, &out, sub, in, o.e.traceHidden(idx, sub, c, eq.Actions))
		return out, nil
	}
	ats := o.e.traceActions(idx, sub, c, eq.Actions)
	if err := o.explainWrites(ctx, idx, sub, in, ats); err != nil {
		return Explanation{}, err
	}
	o.e.explainExtras(idx, sub, in, r, ats)
	for i := range ats {
		o.e.hideTarget(idx, caller, c, &ats[i])
	}
	o.e.finish(idx, &out, sub, in, ats)
	return out, nil
}

// validateExplain refuses what no index could answer: no action or too many, an action twice or one that is none of the six, and
// an endpoint the configuration does not hold.
func (e *Engine) validateExplain(eq ExplainQuery) error {
	var ps []ProblemField
	switch {
	case len(eq.Actions) == 0:
		ps = append(ps, errs.Required("/actions", "name at least one action"))
	case len(eq.Actions) > MaxExplainActions:
		ps = append(ps, errs.AtMost("/actions", MaxExplainActions, errs.UnitEntries))
	}
	for i, a := range eq.Actions {
		switch {
		case !a.Valid():
			ps = append(ps, errs.NotOneOf(fmt.Sprintf("/actions/%d", i), Actions()...).Saying(fmt.Sprintf("%q is not one of the six actions", a)))
		case slices.Contains(eq.Actions[:i], a):
			ps = append(ps, errs.Duplicate(fmt.Sprintf("/actions/%d", i), fmt.Sprintf("%s is named twice", a)))
		}
	}
	if eq.Endpoint != "" {
		ec, ok := e.o.Ceiling.(*ExposureCeiling)
		if !ok || !slices.Contains(ec.Endpoints(), eq.Endpoint) {
			ps = append(ps, field("/endpoint", errs.ReasonUnknown, fmt.Sprintf("no endpoint %q is configured", eq.Endpoint)))
		}
	}
	return problemError(ps)
}

// explainSubject is the subject the explanation decides on, after the gate: the caller's own credential, another principal or a
// token, with the endpoint of the question in place of the request's (no endpoint: no exposure ceiling).
func (o *Ownership) explainSubject(ctx context.Context, idx *Index, caller Subject, eq ExplainQuery, who WhoResolver, in *asked) (Subject, error) {
	switch {
	case eq.Principal != "" && eq.TokenID != "":
		return Subject{}, errs.E(errs.Invalid, errs.CodeValidation, "Name a principal or a token, not both.",
			errs.WithFields(errs.InvalidValue("/principal", errs.ReasonExactlyOne, "Name a principal or a token, not both.")))
	case eq.Principal != "":
		if !in.full {
			return Subject{}, errs.E(errs.Forbidden, errs.CodeForbidden,
				"Explaining another principal needs the permissions policies:read and identities:read.")
		}
		return o.principalSubject(ctx, eq, who, in)
	case eq.TokenID != "":
		return o.tokenSubject(ctx, idx, caller, eq, who, in)
	}
	in.self = true
	return caller.explained(eq.Endpoint), nil
}

// principalSubject is the subject of a principal reference: anonymous, a user, a group as what its membership gives, a service
// account, or a CI mapping as its policy grants and its stored inline grants.
func (o *Ownership) principalSubject(ctx context.Context, eq ExplainQuery, who WhoResolver, in *asked) (Subject, error) {
	ref, err := ParseRef(eq.Principal)
	if err != nil {
		return Subject{}, problemError([]ProblemField{field("/principal", errs.ReasonUnknown, err.Error())})
	}
	switch ref.Kind {
	case principal.KindAnonymous:
		return Subject{Anonymous: true, Kind: principal.KindAnonymous, Endpoint: eq.Endpoint, CacheFill: eq.Endpoint != ""}, nil
	case kindAuthenticated:
		return Subject{}, principal.LevelPrincipalNotAllowed("explained: explain a user, whose level internal it shows")
	case principal.KindBastion:
		return Subject{}, principal.BastionNotAllowed("explained")
	}
	w, err := who.Principal(ctx, ref)
	if err != nil {
		return Subject{}, err
	}
	in.who = &w
	sub := w.subject(eq.Endpoint)
	switch w.Kind {
	case principal.KindGroup:
		in.group = true
	case principal.KindCI:
		if err := o.mappingOf(ctx, &sub, in); err != nil {
			return Subject{}, err
		}
	}
	return sub, nil
}

// tokenSubject is the subject of a token by its ID: its owner now, with the token's scope and a CI token's frozen grants. A caller
// without policies:read, identities:read and tokens:read explains only a token of its own (a narrowed token only itself, as it sees
// only its line, R-AUTH-029); any other token, and one that does not exist, answers the same 403.
func (o *Ownership) tokenSubject(ctx context.Context, idx *Index, caller Subject, eq ExplainQuery, who WhoResolver, in *asked) (Subject, error) {
	privileged := in.full && o.e.HoldsOn(idx, caller, string(TokensRead))
	refused := errs.E(errs.Forbidden, errs.CodeForbidden,
		"Explaining a token that is not the caller's needs the permissions policies:read, identities:read and tokens:read.")
	if !privileged && caller.Scope != nil && !caller.Scope.Inherit && eq.TokenID != caller.TokenID {
		return Subject{}, refused
	}
	w, err := who.Token(ctx, eq.TokenID)
	if e, ok := errs.As(err); ok && e.Kind == errs.NotFound && !privileged {
		return Subject{}, refused
	}
	if err != nil {
		return Subject{}, err
	}
	if !privileged {
		if w.ID == "" || w.ID != caller.ID {
			return Subject{}, refused
		}
		in.self = true
	}
	in.who = &w
	return w.subject(eq.Endpoint), nil
}

// subject is the subject of the principal or token: a user, the break-glass administrator, a service account or a CI token as it
// would authenticate now; a group as a user with no ID of its own whose one group it is, external where the group marks its members
// external (R-AUTH-044, Q-AUTHZ-451), as each member then is; a CI mapping by its principal (its grants are added by mappingOf). A subject with an endpoint is taken to be on one that fills caches: the explanation does not read an
// endpoint's cache_fill (the populate step says so).
// Subject is the subject of the principal or token as it would authenticate now, on no endpoint: the owner whose reads a token
// scope's warning counts (Engine.HidesIndexFor, Q-AUTHZ-461).
func (w Who) Subject() Subject { return w.subject("") }

func (w Who) subject(endpoint string) Subject {
	s := Subject{Kind: w.Kind, ID: w.ID, Name: w.Name, Groups: slices.Clone(w.Groups), External: w.External, Endpoint: endpoint, CacheFill: endpoint != ""}
	switch w.Kind {
	case principal.KindGroup:
		s = Subject{Kind: principal.KindUser, Groups: []principal.GroupRef{{ID: w.ID, Name: w.Name}}, External: w.External, Endpoint: endpoint, CacheFill: endpoint != ""}
	case principal.KindCI:
		s.Groups, s.Mappings = nil, []string{"ci:" + w.Name}
	}
	if t := w.Token; t != nil {
		sc := t.Scope
		s.Scope, s.TokenID, s.AuthMethod = &sc, t.ID, "bearer"
		if t.CI != nil {
			s.CI, s.Mappings, s.CIPrincipals = t.CI, slices.Clone(t.CI.Mappings), slices.Clone(t.CIPrincipals)
		}
	}
	return s
}

// explained is the caller's own subject for its explanation: the credential as it is, with the endpoint of the question in place of
// the request's, and nothing a renewed write carried.
func (s Subject) explained(endpoint string) Subject {
	s.Endpoint, s.CacheFill, s.ExposureRules, s.MinEpoch, s.Narrowed = endpoint, endpoint != "", false, 0, nil
	return s
}

// mappingOf adds a CI mapping's stored grants to its subject: a bundle of one contribution as an exchange would freeze it, with the
// inline grants whose selectors or patterns render from a job's claims left out (they give nothing until a job renders them, and
// the explanation lists them as conditional).
func (o *Ownership) mappingOf(ctx context.Context, sub *Subject, in *asked) error {
	if o.db == nil {
		return errors.New("authz: the explanation of a CI mapping needs a transaction runner")
	}
	var row q.AuthzExplainCIMappingRow
	found := false
	err := o.db.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queriesOf(tx)
		if err != nil {
			return err
		}
		rows, err := qs.AuthzExplainCIMapping(ctx, sub.ID)
		if err != nil || len(rows) == 0 {
			return err
		}
		row, found = rows[0], true
		return nil
	})
	if err != nil {
		return err
	}
	if !found {
		in.who.Active = false // no mapping row: no grant (fail closed)
		return nil
	}
	frozenByMapping(sub, in, row)
	return nil
}

// frozenByMapping gives sub the bundle of the row's mapping, whose contribution claims.Freeze builds as it does for an exchange, and in
// the grants as stored. A mapping that is disabled and a stored grant that does not parse hold nothing (fail closed).
func frozenByMapping(sub *Subject, in *asked, row q.AuthzExplainCIMappingRow) {
	var spec claims.Spec
	if json.Unmarshal(row.Grants, &spec) != nil || !row.Enabled {
		in.who.Active = false
		return
	}
	in.mapping, in.project = &spec, row.ProjectKey
	in.origin = originOf(row.IssuerID, row.IssuerKind, row.IssuerRecipe, row.RepositoryClaim, row.Match)
	m := claims.FrozenMapping{Ref: "ci:" + sub.Name, ID: row.ID, Tier: row.Tier, Groups: spec.Groups}
	if row.ProjectID != "" {
		m.Project = &claims.FrozenProject{Key: row.ProjectKey, ID: row.ProjectID}
	}
	var definite claims.Rendered
	for _, g := range spec.Inline {
		if hasTemplate(g) {
			g = claims.InlineGrant{} // an inert grant keeps the ordinals of the others
		}
		definite.Inline = append(definite.Inline, g)
	}
	// AuthzEpoch above every index's: the contribution counts whatever the index (ciContributes); the mapping is enabled.
	// The issuer's public_issuer as an exchange would freeze it now (Q-CI-112): a public issuer's token is not internal.
	sub.CI = &claims.Frozen{
		Version: claims.FrozenVersion, PublicIssuer: row.PublicIssuer, Mappings: []string{m.Ref}, MappingIDs: []string{row.ID},
		Contributions: []claims.FrozenMapping{claims.Freeze(m, definite)}, AuthzEpoch: math.MaxInt64,
	}
}

// explainStanding answers a principal or a token that holds no working credential: a disabled principal, a revoked or expired
// token. The answer is 401 with the one step that says so; ok is false for every other subject, whose state is a step that allows.
func (e *Engine) explainStanding(idx *Index, sub Subject, in asked, out *Explanation) (Explanation, bool) {
	out.Subject = e.subjectFor(idx, sub, in, nil)
	var step ExplainStep
	switch w := in.who; {
	case in.self && w == nil:
		step = ExplainStep{Check: CheckCredential, Result: ResultAllow, Detail: "The caller's own credential, as it authenticated this request."}
	case w == nil:
		step = ExplainStep{Check: CheckPrincipal, Result: ResultAllow, Detail: "The anonymous caller: a request without a credential."}
	case w.Token != nil && w.Token.Revoked:
		step = ExplainStep{Check: CheckCredential, Result: ResultDeny, Reason: ReasonUnauthenticated, Detail: "The token was revoked."}
	case w.Token != nil && w.Token.ExpiresAt != nil && !w.Token.ExpiresAt.After(time.Now()):
		step = ExplainStep{Check: CheckCredential, Result: ResultDeny, Reason: ReasonUnauthenticated, Detail: "The token has expired."}
	case !w.Active:
		step = ExplainStep{
			Check: CheckPrincipal, Result: ResultDeny, Reason: ReasonUnauthenticated,
			Detail: "The principal is not active: it holds no working credential.",
		}
	case w.Token != nil:
		step = ExplainStep{Check: CheckCredential, Result: ResultAllow, Detail: "The token is valid; its scope is a ceiling over what its owner holds."}
	default:
		step = ExplainStep{Check: CheckPrincipal, Result: ResultAllow, Detail: "The principal is active."}
	}
	out.Steps = append(out.Steps, step)
	if step.Result != ResultDeny {
		return Explanation{}, false
	}
	out.Steps[0].Decides = true
	out.Decision = Decision{Outcome: DenyUnauthenticated, Reason: ReasonUnauthenticated, Epoch: out.Epoch}
	out.Status = statusOf(DenyUnauthenticated)
	return *out, true
}

// whoRef is the reference of the principal explained: the token's owner for a token.
func whoRef(w Who, group bool) string {
	switch {
	case group:
		return "group:" + w.Name
	case w.Name == "":
		return ""
	}
	return Ref{Kind: refKindOf(w.Kind), Name: w.Name}.String()
}

func refKindOf(k principal.Kind) principal.Kind {
	if k == principal.KindBreakGlass {
		return principal.KindUser
	}
	return k
}

// explains reports whether an existing repository exists for the caller of an explanation: the endpoint the request came on exposes it
// (Q-AUTHZ-472: the caller's endpoint, never the question's, and whoever asks about whom), and a caller who explains itself may read it.
func (e *Engine) explains(idx *Index, caller, sub Subject, in asked, name qname.Repo) bool {
	return len(e.ExposedOn(idx, caller, []qname.Repo{name})) > 0 && (!in.self || in.full || e.readsRepository(idx, sub, name))
}

// shows reports whether the endpoint the caller asks on shows the coordinate: its exposure admits a read of it, a package on its
// document's path (R-EP-013). A caller without an endpoint is shown everything.
func (e *Engine) shows(idx *Index, caller Subject, c Coordinate) bool {
	return e.o.Ceiling == nil || e.o.Ceiling.Admits(idx, caller.Endpoint, e.atPackage(idx, c), Read) == CeilingAdmits
}

// readsRepository reports whether the subject may read the repository itself, as a listing of repositories decides it.
func (e *Engine) readsRepository(idx *Index, sub Subject, name qname.Repo) bool {
	return e.evaluate(idx, sub, Coordinate{Repository: name, Kind: KindMetadata, Actions: []Action{Read}}).Outcome == Allow
}

// normalizeName is the package name normalized with the format's name rule, the name as asked where the rule refuses it.
func (e *Engine) normalizeName(format, name string) string {
	if name == "" {
		return ""
	}
	if names := e.namesOf(format); names != nil {
		if n, ok := names.Normalize(name); ok {
			return n
		}
	}
	return name
}

// explainWrites adds the ownership check of a publish to each deploy the grants allowed on a local repository (R-AUTHZ-018), read in
// one read-only transaction without the precheck's count and audit, and the shadowing check, which is stated and never probed: it may
// ask an upstream (R-REPO-048). Asked on an endpoint with exposure rules the ownership is not read, since no publish meets the check
// there (Q-AUTHZ-53040).
func (o *Ownership) explainWrites(ctx context.Context, idx *Index, sub Subject, in asked, ats []actionTrace) error {
	for i := range ats {
		at := &ats[i]
		if at.action != Deploy || at.d.Outcome != Allow {
			continue
		}
		target := targetOfWrite(idx, at.c.Repository)
		if target == nil || target.Class != repository.Local {
			continue
		}
		step, d, err := o.ownershipStep(ctx, idx, sub, in, at.c)
		if err != nil {
			return err
		}
		at.steps = append(at.steps, step)
		if d != nil {
			at.d = *d
		}
		at.steps = append(at.steps, ExplainStep{
			Check: CheckShadowing, Action: Deploy, Result: ResultInfo,
			Detail: "Not probed: the first version of a name that a remote member of a virtual repository serves needs manage or a " +
				"claim that covers it (R-REPO-048); an explanation contacts no upstream.",
		})
	}
	return nil
}

// ownershipStep runs judge on the name as a publish of its next version would meet it: the state, owners and reservation read without
// a lock, whether the name holds a live version, the subject's facts on the index. d is the refusal, nil where the check allows or
// does not apply.
func (o *Ownership) ownershipStep(ctx context.Context, idx *Index, sub Subject, in asked, c Coordinate) (ExplainStep, *Decision, error) {
	step := ExplainStep{Check: CheckOwnership, Action: Deploy, Result: ResultSkip}
	if in.readOnly {
		step.Detail = "Not read here: the endpoint you ask on has exposure rules and takes no write."
		return step, nil, nil
	}
	k, applies, err := o.keyFor(idx, sub, c)
	if err != nil {
		return step, nil, err
	}
	if !applies {
		step.Detail = "Ownership is not checked here: the repository's packageOwnership is not enforce, or the coordinate names no package."
		return step, nil, nil
	}
	if o.db == nil {
		return step, nil, errors.New("authz: the explanation of ownership needs a transaction runner")
	}
	var chk OwnershipCheck
	var versions bool
	err = o.db.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queriesOf(tx)
		if err != nil {
			return err
		}
		if versions, err = qs.OwnershipHasVersions(ctx, q.OwnershipHasVersionsParams{RepoID: k.repo.ID, PackageName: k.name}); err != nil {
			return err
		}
		state, owners, res, err := readCheckState(ctx, qs, k, !versions, false)
		if err != nil {
			return err
		}
		facts, err := ciResolveClaimers(ctx, qs, o.factsOf(idx, sub, k, c))
		if err != nil {
			return err
		}
		chk = o.decide(OwnershipCheck{
			Applies: true, State: state, Owners: owners, reservation: res,
			key: k, write: OwnershipWrite{Publish: true, FirstVersion: !versions}, facts: facts, sub: sub, c: c, epoch: idx.Epoch(),
		})
		return nil
	})
	if err != nil {
		return step, nil, err
	}
	return ownershipStepOf(chk, versions, in), refusalOf(chk), nil
}

// refusalOf is the decision of a refused check, nil for an allowed one.
func refusalOf(chk OwnershipCheck) *Decision {
	if chk.Decision.Outcome == Allow {
		return nil
	}
	d := chk.Decision
	return &d
}

// ownershipStepOf is the step of a check: its verdict in the effective read's words, the owners and the reservation, and for an
// allow by manage or content:bypass its sources. A CI mapping explained without a token has no project identity, which a job's
// token owns and claims through (R-CI-015): a refusal that a job of one of its projects does not meet is conditional.
func ownershipStepOf(chk OwnershipCheck, versions bool, in asked) ExplainStep {
	own := &ExplainOwnership{Versions: versions}
	own.State, own.Owners, own.Reservation = shownOwnership(chk.State, chk.Owners, chk.reservation)
	if chk.reservation != nil {
		own.spelling = chk.reservation.spelling
	}
	step := ExplainStep{Check: CheckOwnership, Action: Deploy, Result: ResultAllow, Reason: chk.Decision.Reason, Ownership: own}
	src := chk.Decision.Sources
	switch {
	case chk.facts.bypass:
		own.Verdict, step.Detail = PublishBypass, "content:bypass passes the ownership check."
	case chk.Decision.Outcome != Allow:
		own.Verdict, step.Result = PublishNotOwner, ResultDeny
		step.Detail = notOwnerDetail(chk)
		if projects := ownerIdentitiesOf(in.origin, refusingOwners(chk)); len(projects) > 0 {
			own.Verdict, step.Result = PublishOwner, ResultConditional
			step.Detail = "Only a job of " + strings.Join(projects, ", ") + " publishes the name; the mapping alone owns nothing."
		} else if allowed, claim, _ := judge(chk.State, chk.Owners, chk.write, chk.facts, chk.reservation); allowed && claim && in.mapping != nil {
			step.Result = ResultConditional
			step.Detail = "A publish would claim the name for the job's project, which only a job's token names; the mapping alone claims for no one."
		}
	case len(src) == 1 && src[0] == SourceOwnership:
		own.Verdict, step.Detail = PublishOwner, "The subject is an owner of the name, of its other spelling or of the reservation that decides it."
	case len(src) == 0:
		own.Verdict, step.Detail = PublishFree, "Nobody owns or reserves the name and it holds no version: the publish claims it."
	default:
		own.Verdict, step.Detail = PublishManage, "manage on the name passes the ownership check."
	}
	for _, s := range src {
		step.Sources = append(step.Sources, sourceOfDecision(s))
	}
	return step
}

// refusingOwners are the owners a refused publish is none of: the name's, or those of its other spelling or of the reservation that decides a new name.
func refusingOwners(chk OwnershipCheck) []Owner {
	if len(chk.Owners) == 0 && chk.reservation != nil && chk.State != StateClaimed && chk.write.FirstVersion {
		return chk.reservation.owners
	}
	return chk.Owners
}

// notOwnerDetail says why the check refuses.
func notOwnerDetail(chk OwnershipCheck) string {
	switch {
	case len(chk.Owners) > 0:
		return "The name has owners, and the subject is none of them and holds no manage on it."
	case chk.Decision.spelling != "":
		return "Another spelling of the name is claimed, and the subject is none of its owners and holds no manage."
	case chk.reservation != nil && chk.State != StateClaimed && chk.write.FirstVersion:
		return fmt.Sprintf("The name lies under the reservation %s, and the subject is none of its owners and holds no manage.", chk.reservation.pattern)
	case chk.State == StateClaimed || !chk.write.FirstVersion:
		return "The name has no owner left but is claimed or holds versions: only manage publishes it (rule 3)."
	}
	return "The publish would claim the name, and no grant of the subject names an owner to record."
}

// explainExtras adds what the engine's trace does not hold: the populate check of a read on a remote repository, which decides no
// asked action, and the conditional inline grants of a CI mapping explained without a token.
func (e *Engine) explainExtras(idx *Index, sub Subject, in asked, r *repoInfo, ats []actionTrace) {
	for i := range ats {
		at := &ats[i]
		if at.action == Read && at.d.Outcome == Allow && r.Class == repository.Remote {
			at.steps = append(at.steps, e.populateStep(idx, sub, r, at.c))
		}
		if in.mapping != nil {
			e.conditionalGrants(r, in, at)
		}
	}
}

// populateStep is the populate check of R-AUTHZ-008 for a read the subject may make on a remote repository.
func (e *Engine) populateStep(idx *Index, sub Subject, r *repoInfo, c Coordinate) ExplainStep {
	d, _ := e.populate(idx, sub, c)
	s := ExplainStep{
		Check: CheckPopulate, Action: Read, Result: ResultAllow, CacheFillAction: firstNonEmpty(r.cacheFill, string(Read)),
		Detail: "A read that the cache cannot answer fetches from the upstream; an endpoint's cache_fill is not part of the explanation.",
	}
	if d.Outcome != Allow {
		s.Result, s.Reason = ResultDeny, ReasonPopulate
		s.Detail = "The subject reads what the cache holds and never fills it: a browser session never does, and the fill needs the " +
			"action the repository's cacheFillAction names."
	}
	return s
}

// conditionalGrants adds the inline grants of a CI mapping whose selectors or patterns render from a job's claims and may reach the
// coordinate (as the effective read lists them): a grant step gains them as conditional sources, and a refused grant becomes
// conditional, since a job whose claims render to the coordinate holds the action.
func (e *Engine) conditionalGrants(r *repoInfo, in asked, at *actionTrace) {
	h := holders{e: e, r: r, hq: HoldersQuery{Repository: r.Name, Package: at.c.Package, Path: at.c.Path}, by: map[string]*Holder{}}
	h.repoLevel = at.c.Package == "" && at.c.Path == ""
	ctxIn := instanceContext
	if in.project != "" {
		ctxIn = projectContext(in.project)
	}
	var srcs []ExplainSource
	for n, g := range in.mapping.Inline {
		if !hasTemplate(g) || !slices.Contains(g.Actions, claims.Action(at.action)) || at.action == Manage ||
			(r.Class == repository.Virtual && at.action != Read) || !h.inlineSelects(g, ctxIn, true) {
			continue
		}
		if reach, _ := h.inlineReach(g, true); reach == "" {
			continue
		}
		srcs = append(srcs, ExplainSource{
			Kind: SourceKindCIInline, Ordinal: &n, Ownership: string(g.ResolvedOwnership()),
			Template: templateOf(g), Conditional: true,
		})
	}
	if len(srcs) == 0 {
		return
	}
	for i := range at.steps {
		s := &at.steps[i]
		if s.Check != CheckGrant {
			continue
		}
		s.Sources = append(s.Sources, srcs...)
		if s.Result == ResultDeny {
			s.Result = ResultConditional
			s.Detail = "No definite grant gives it; an inline grant gives it to the jobs whose claims render to this coordinate."
		}
	}
}

// finish combines the actions' traces into the answer: the steps in order, each action's deciding step marked, the decision, the
// status, whether a CI template may change it, the principals' references, and the owners hidden from a caller who explains itself
// and may not read the package, or the other spelling whose owners they are (R-API-048).
func (e *Engine) finish(idx *Index, out *Explanation, sub Subject, in asked, ats []actionTrace) {
	for i := range ats {
		markDecides(&ats[i])
		out.Steps = append(out.Steps, ats[i].steps...)
	}
	out.Decision = combine(ats, out.Epoch)
	out.Status = statusOf(out.Decision.Outcome)
	nameSources(out.Steps, refsOf(idx, sub))
	hidden := func(c ExplainCoordinate) bool { return in.self && !in.full && !e.readsPackage(idx, sub, c) }
	hide := hidden(out.Coordinate)
	for i := range out.Steps {
		s := &out.Steps[i]
		if s.Result == ResultConditional {
			out.Conditional = true
		}
		if own := s.Ownership; own != nil && (hide || own.spelling != "" && hidden(ExplainCoordinate{Repository: out.Coordinate.Repository, Package: own.spelling})) {
			s.Ownership.Owners, s.Ownership.OwnersHidden = nil, true
			if s.Ownership.Reservation != nil {
				s.Ownership.Reservation.Owners = nil
			}
		}
	}
}

// readsPackage reports whether the subject may read the package of the coordinate (the owners list's gate, R-API-048).
func (e *Engine) readsPackage(idx *Index, sub Subject, c ExplainCoordinate) bool {
	rc := e.atPackage(idx, Coordinate{Repository: c.Repository, Package: c.Package, Path: c.Path, Kind: KindMetadata, Actions: []Action{Read}})
	return e.evaluate(idx, sub, rc).Outcome == Allow
}

// subjectFor is the subject block of the answer: the engine's view of the subject, named as it was asked (a group as the group, a
// token by its owner) with the token's facts.
func (e *Engine) subjectFor(idx *Index, sub Subject, in asked, r *repoInfo) ExplainSubject {
	out := e.subjectOn(idx, sub, r)
	if w := in.who; w != nil {
		out.Principal = whoRef(*w, in.group)
		if in.group {
			out.Kind, out.Principals = dbGroup, []string{out.Principal}
		}
		if t := w.Token; t != nil {
			out.Token = &ExplainToken{ID: t.ID, Type: t.Type, ExpiresAt: t.ExpiresAt}
		}
	}
	return out
}
