package ci

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/ci/reason"
	"github.com/guided-traffic/quader/internal/ci/subject"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The dry run (R-CI-019, R-UI-036): a claim set in, the decision trace out. It evaluates the same Select
// the exchange does, on the mapping set read from PostgreSQL (not the copy, so an administrator who just
// saved a mapping sees it), and issues nothing, records no jti and writes no audit event.

// WarnScopeNotChecked is the warning of a dry run whose `scope` asks for an action only a listed policy or
// group may give: the dry run reads no policy, so it takes the item as held and says so.
const WarnScopeNotChecked reason.Reason = "scope_policy_grants_not_checked"

// Evaluate is the dry run over every tier of the issuer.
func (s *MappingService) Evaluate(ctx context.Context, issuer string, req EvaluateRequest) (EvaluateResult, error) {
	return s.evaluate(ctx, issuer, "", "", req)
}

// EvaluateIn is the dry run over the project's tier only, so the trace shows nothing of another tier
// (Q-CI-26), on an issuer available to projects (R-CI-035).
func (s *MappingService) EvaluateIn(ctx context.Context, project, issuer string, req EvaluateRequest) (EvaluateResult, error) {
	found := false
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		ids, err := q.New(db).CiProjectID(ctx, project)
		found = len(ids) > 0
		return err
	})
	if err != nil {
		return EvaluateResult{}, err
	}
	if !found {
		return EvaluateResult{}, projectNotFound(project)
	}
	return s.evaluate(ctx, issuer, project, ProjectTier(project), req)
}

// evaluate is the dry run on the issuer's mapping set, restricted to the tier only where it names one; project names the
// project of a project's dry run, whose issuer must be available to projects.
func (s *MappingService) evaluate(ctx context.Context, issuerName, project, only string, req EvaluateRequest) (EvaluateResult, error) {
	var is Issuer
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		rows, err := q.New(db).CiIssuerByName(ctx, issuerName)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return notFound(issuerName)
		}
		is = toIssuer(q.CiIssuerByIDRow(rows[0]))
		return nil
	})
	if err != nil {
		return EvaluateResult{}, err
	}
	if project != "" {
		if err := availableTo(is, projectTier(project)); err != nil {
			return EvaluateResult{}, err
		}
	}
	res := EvaluateResult{Trace: []TraceEntry{}, Selected: []string{}, Warnings: []claims.Warning{}}
	if failure, detail := checkDryRunTimes(req, is); failure != "" {
		res.Failure, res.Detail = failure, detail
		return res, nil
	}
	if failure, detail := checkRecorded(is.Profile().Roles.Of(req.Claims)); failure != "" {
		res.Failure, res.Detail = failure, detail
		return res, nil
	}
	set, err := s.loadSet(ctx, is.ID)
	if err != nil {
		return EvaluateResult{}, err
	}
	if only != "" {
		set = set.OnlyTier(only)
	}
	items, admin, scopeErr := claims.ParseRequestScope(req.Scope)
	sel := SelectTracedFor(set, is.Profile().Roles, req.Claims, admin)
	res.Trace = append(res.Trace, sel.Trace...)
	if sel.Failure != "" {
		res.Failure, res.Detail = sel.Failure, sel.Detail
		return res, nil
	}
	bundle := s.bundleOf(is, sel, req.Claims)
	if scopeErr != nil {
		return failed(res, scopeErr), nil
	}
	if _, ok := bundle.Provisioned(); admin && !ok {
		res.Failure, res.Detail = reason.ScopeNotGranted, "the scope names admin and no provisioning choice of the issuer matches the job"
		return res, nil
	}
	policyItems := []string(nil)
	held := func(a claims.Action, selector string) bool {
		if !hasPolicyGrants(sel.Contributions) {
			return false
		}
		item := claims.ScopeItem{Action: a, Selector: selector}
		if selector == "@any" {
			item.Selector = ""
		}
		policyItems = append(policyItems, item.String())
		return true
	}
	narrowed, err := claims.NarrowFrozen(bundle, items, held)
	if err != nil {
		return failed(res, err), nil
	}
	if len(policyItems) > 0 {
		res.Warnings = append(res.Warnings, claims.Warning{
			Code: WarnScopeNotChecked, Pointer: "/scope", Names: policyItems,
			Detail: "the scope asks for " + strings.Join(policyItems, ", ") + ", which only a listed policy or group may give; the dry run reads no policy and took the item as held",
		})
	}
	res.Selected = make([]string, 0, len(sel.Contributions))
	for _, c := range sel.Contributions {
		res.Selected = append(res.Selected, c.Mapping.ShortName())
	}
	grants := unionRendered(sel.Contributions)
	grants.Inline = nil
	for _, m := range narrowed.Contributions {
		grants.Inline = append(grants.Inline, m.Inline...)
	}
	res.Grants = &grants
	res.Scope = strings.Join(append(slices.Clone(policyItems), strings.Fields(narrowed.InlineScope())...), " ")
	if admin {
		res.Scope = strings.TrimSpace(claims.ScopeAdmin + " " + res.Scope)
	}
	ttl, failure, detail := s.dryRunTTL(is, sel.Contributions, req)
	if failure != "" {
		res.Failure, res.Detail = failure, detail
		res.Grants, res.Scope = nil, ""
		res.Selected = []string{}
		return res, nil
	}
	if res.ClaimGroups, err = s.dryRunClaimGroups(ctx, is, sel.Contributions); err != nil {
		return EvaluateResult{}, err
	}
	res.TTLSeconds = int64(ttl / time.Second)
	return res, nil
}

// failed is a dry run that stops at a refusal of the scope.
func failed(res EvaluateResult, err error) EvaluateResult {
	var ce *claims.Error
	if errors.As(err, &ce) {
		res.Failure, res.Detail = ce.Reason, ce.Detail
		return res
	}
	res.Failure, res.Detail = reason.Internal, err.Error()
	return res
}

// hasPolicyGrants reports whether a contribution grants through principals whose policies the dry run does not read: its
// policies, its groups, and its service accounts or claim groups (R-CI-024).
func hasPolicyGrants(cs []Contribution) bool {
	return slices.ContainsFunc(cs, func(c Contribution) bool {
		return len(c.Rendered.Policies) > 0 || len(c.Rendered.Groups) > 0 || c.Mapping.Grants.Derived()
	})
}

// dryRunClaimGroups is what the exchange would make of the names the contributions' groups_from_claim rendered (Q-CI-108): the
// exchange's rules and lookup (resolveClaimGroups), on a read of the dry run's own. Nil when no contribution has the kind. The
// triggering user and the service accounts are not resolved, as Q-CI-36 resolves no policy.
func (s *MappingService) dryRunClaimGroups(ctx context.Context, is Issuer, cs []Contribution) ([]ClaimGroupOutcome, error) {
	if !slices.ContainsFunc(cs, func(c Contribution) bool { return c.Mapping.Grants.GroupsFromClaim != nil }) {
		return nil, nil
	}
	cs = slices.Clone(cs)
	var ids map[string]string
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		var err error
		ids, err = resolveClaimGroups(ctx, q.New(db), is, cs)
		return err
	})
	if err != nil {
		return nil, err
	}
	var out []ClaimGroupOutcome
	for _, c := range cs {
		if c.Mapping.Grants.GroupsFromClaim == nil {
			continue
		}
		for _, name := range uniqueNames(c.ClaimGroupNames) {
			o := ClaimGroupOutcome{Name: name, GroupID: ids[name]}
			if i := slices.IndexFunc(c.Derived.Ignored, func(g IgnoredClaimGroup) bool { return g.Name == name }); i >= 0 {
				o.GroupID, o.Reason = "", c.Derived.Ignored[i].Reason
			}
			out = append(out, o)
		}
	}
	return out, nil
}

// bundleOf builds the frozen bundle of a selection, the way the exchange does: one entry per contribution.
func (s *MappingService) bundleOf(is Issuer, sel Selection, c claims.Claims) claims.Frozen {
	id := is.Profile().Roles.Of(c)
	f := claims.Frozen{
		Version: claims.FrozenVersion, Issuer: is.Name, IssuerID: is.ID, PublicIssuer: is.PublicIssuer, RepositoryID: id.RepositoryID,
		RepositoryPath: id.RepositoryPath,
	}
	for _, ct := range sel.Contributions {
		f.Add(ct.Frozen())
	}
	return f
}

// checkDryRunTimes is the time check of the dry run: only when the request carries `now` and the `exp` and
// `iat` claims (R-CI-019), with the issuer's clock skew, by the rule of the exchange.
func checkDryRunTimes(req EvaluateRequest, is Issuer) (reason.Reason, string) {
	if req.Now == nil {
		return "", ""
	}
	if _, hasExp := req.Claims["exp"]; !hasExp {
		return "", ""
	}
	if _, hasIat := req.Claims["iat"]; !hasIat {
		return "", ""
	}
	err := subject.CheckTimes(req.Claims, time.Duration(is.ClockSkewSeconds)*time.Second, time.Unix(*req.Now, 0))
	var f *subject.Failure
	if errors.As(err, &f) {
		return f.Reason, f.Detail
	}
	return "", ""
}

// dryRunTTL is the token's lifetime of R-CI-016 for a request without `ttl` ([ComputeLifetime], the exchange's
// formula: the bound of the mapping that owns the token, Q-CI-47): the subject token's remaining life counts when the
// request carries `now` and `exp` (Q-CI-36).
func (s *MappingService) dryRunTTL(is Issuer, cs []Contribution, req EvaluateRequest) (time.Duration, reason.Reason, string) {
	cfg := s.o.Config.Token
	in := TTLInput{Default: cfg.DefaultTTL, Max: cfg.MaxTTL, Min: cfg.MinTTL}
	if is.MaxTTLSeconds != nil {
		d := time.Duration(*is.MaxTTLSeconds) * time.Second
		in.IssuerMax = &d
	}
	if req.Now != nil {
		if exp, ok := req.Claims.First("exp"); ok {
			if n, err := strconv.ParseInt(exp, 10, 64); err == nil {
				in.SubjectExpiresAt, in.Now = time.Unix(n, 0), time.Unix(*req.Now, 0)
			}
		}
	}
	life, failure, detail := ComputeLifetime(in, cs)
	return life.TTL, failure, detail
}
