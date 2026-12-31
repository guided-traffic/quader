package v1

import (
	"net/http"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/qname"
)

// The decision explanation of R-AUTHZ-024: why a principal, a token or the caller itself can or cannot act on a coordinate. The
// handler reads the question, completes a path to its package as the check of R-AUTHZ-023 does, and asks the ownership service on the
// request's index, which decides who may ask about whom, builds the subject and runs the evaluator in trace mode.

// ExplainPermissions implements POST /api/v1/authz/explain.
func (s *Server) ExplainPermissions(w http.ResponseWriter, r *http.Request) {
	var in gen.PermissionExplainRequest
	err := DecodeJSON(w, r, &in, s.bodyLimit())
	var eq authz.ExplainQuery
	if err == nil {
		eq, err = s.explainQuery(r, in)
	}
	var got authz.Explanation
	if err == nil {
		if s.o.Authz.Explain == nil {
			err = unavailable("The decision explanation")
		} else {
			ctx, svc, acc, err2 := s.ownership(r.Context(), eq.Repository)
			if err = err2; err == nil {
				got, err = svc.Explain(ctx, acc.Index(), acc.Subject, eq, s.o.Authz.Explain)
			}
		}
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, explanationRep(got))
}

// explainQuery reads the question: a repository, at most one of package and path, at most one of principal and token. A path that is
// not canonical is refused; a canonical one is decided on the package and the version its format gives it.
func (s *Server) explainQuery(r *http.Request, in gen.PermissionExplainRequest) (authz.ExplainQuery, error) {
	var eq authz.ExplainQuery
	repo, err := qname.ParseRepo(in.Repository)
	if err != nil {
		return eq, errs.E(errs.Invalid, errs.CodeValidation, "\"repository\" is not a repository name <projectKey>/<repoKey>.",
			errs.WithFields(errs.InvalidValue("/repository", errs.ReasonPattern, "is not a repository name <projectKey>/<repoKey>")))
	}
	eq.Repository = repo
	pkg, path := derefString(in.Package), derefString(in.Path)
	if pkg != "" && path != "" {
		return eq, errs.E(errs.Invalid, errs.CodeValidation, "Name a package or a path, not both.",
			errs.WithFields(errs.InvalidValue("/path", errs.ReasonExactlyOne, "Name a package or a path, not both.")))
	}
	eq.Package, eq.Path, eq.Principal, eq.Endpoint = pkg, path, derefString(in.Principal), derefString(in.Endpoint)
	if in.Token != nil {
		eq.TokenID = in.Token.String()
	}
	for _, a := range in.Actions {
		eq.Actions = append(eq.Actions, authz.Action(a))
	}
	if path != "" {
		if _, err := CheckItemPath(path, PathOptions{}); err != nil {
			return eq, err
		}
		if s.o.Files != nil {
			pc, _, _ := s.o.Files.ClassOf(r.Context(), repo, path)
			eq.PathPackage, eq.PathVersion = pc.Package, pc.Version
		}
	}
	return eq, nil
}

// explanationRep is the answer as the API shows it.
func explanationRep(x authz.Explanation) gen.PermissionExplanation {
	decision := gen.PermissionExplanationDecisionAllow
	if x.Decision.Outcome != authz.Allow {
		decision = gen.PermissionExplanationDecisionDeny
	}
	out := gen.PermissionExplanation{
		Decision: decision, Reason: x.Decision.Reason, Status: gen.PermissionExplanationStatus(x.Status), Conditional: x.Conditional,
		Subject: explanationSubjectRep(x.Subject), Coordinate: explanationCoordinateRep(x.Coordinate),
		Steps: make([]gen.ExplanationStep, 0, len(x.Steps)), Epoch: x.Epoch,
	}
	for _, st := range x.Steps {
		out.Steps = append(out.Steps, explanationStepRep(st))
	}
	return out
}

func explanationSubjectRep(s authz.ExplainSubject) gen.ExplanationSubject {
	out := gen.ExplanationSubject{
		Principal: s.Principal, Kind: gen.ExplanationSubjectKind(s.Kind), Principals: nonNil(s.Principals), Internal: s.Internal,
		Capabilities: make([]string, 0, len(s.Capabilities)), ProjectIdentity: optString(s.ProjectIdentity),
	}
	for _, c := range s.Capabilities {
		out.Capabilities = append(out.Capabilities, string(c))
	}
	if pr := s.ProjectRole; pr != nil {
		out.ProjectRole = &gen.ExplanationProjectRole{Project: pr.Project, Role: gen.ExplanationProjectRoleRole(pr.Role.String()), Via: nonNil(pr.Via)}
	}
	if sc := s.Scope; sc != nil {
		out.Scope = &gen.ScopeSummary{Inherit: sc.Inherit, Admin: sc.Admin, System: nonNil(sc.System), Grants: len(sc.Repositories)}
	}
	if t := s.Token; t != nil {
		out.Token = &gen.ExplanationToken{Id: uuidOf(t.ID), Type: t.Type, ExpiresAt: t.ExpiresAt}
	}
	return out
}

func explanationCoordinateRep(c authz.ExplainCoordinate) gen.ExplanationCoordinate {
	out := gen.ExplanationCoordinate{
		Repository: c.Repository.String(), Package: optString(c.Package), Path: optString(c.Path), Endpoint: optString(c.Endpoint),
		Actions: make([]gen.ExplanationCoordinateActions, 0, len(c.Actions)),
	}
	if c.Known {
		class := gen.ExplanationCoordinateClass(c.Class)
		out.Class, out.Format = &class, optString(c.Format)
	}
	for _, a := range c.Actions {
		out.Actions = append(out.Actions, gen.ExplanationCoordinateActions(a))
	}
	return out
}

func explanationStepRep(s authz.ExplainStep) gen.ExplanationStep {
	out := gen.ExplanationStep{
		Check: gen.ExplanationStepCheck(s.Check), Result: gen.ExplanationStepResult(s.Result), Decides: s.Decides,
		Reason: optString(s.Reason), Detail: s.Detail, Repository: optString(s.Repository), Endpoint: optString(s.Endpoint),
		Rule: optString(s.Rule), Exposure: optString(s.Exposure), CacheFillAction: optString(s.CacheFillAction),
		Sources: make([]gen.ExplanationSource, 0, len(s.Sources)),
	}
	if s.Action != "" {
		a := gen.ExplanationStepAction(s.Action)
		out.Action = &a
	}
	if s.Level != "" {
		lv := gen.VisibilityLevel(s.Level)
		out.Level = &lv
	}
	for _, src := range s.Sources {
		out.Sources = append(out.Sources, explanationSourceRep(src))
	}
	if o := s.Ownership; o != nil {
		own := gen.ExplanationOwnership{
			State: gen.ExplanationOwnershipState(o.State), Versions: o.Versions, Verdict: gen.ExplanationOwnershipVerdict(o.Verdict),
		}
		if !o.OwnersHidden {
			owners := ownersRep(o.Owners)
			own.Owners = &owners
		}
		if res := o.Reservation; res != nil {
			own.Reservation = &gen.ExplanationReservation{Pattern: res.Pattern}
			if !o.OwnersHidden {
				owners := ownersRep(res.Owners)
				own.Reservation.Owners = &owners
			}
		}
		out.Ownership = &own
	}
	return out
}

func explanationSourceRep(s authz.ExplainSource) gen.ExplanationSource {
	out := gen.ExplanationSource{
		Kind: gen.ExplanationSourceKind(s.Kind), Name: optString(s.Name), Project: optString(s.Project), Role: optString(s.Role),
		Via: optString(s.Via), Ordinal: s.Ordinal,
	}
	if s.Ownership != "" {
		o := gen.ExplanationSourceOwnership(s.Ownership)
		out.Ownership = &o
	}
	if len(s.Template) > 0 {
		t := s.Template
		out.Template = &t
	}
	if s.Conditional {
		c := true
		out.Conditional = &c
	}
	return out
}
