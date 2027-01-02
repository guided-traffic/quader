package v1

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/managed"
	"github.com/guided-traffic/quader/internal/meta"
)

// The permission policies of a project (Q-AUTHZ-209): /projects/{projectKey}/policies. A project's policy is
// named within its project in the API (name, project) and stored under "<projectKey>/<name>", which is the
// name the policy store addresses it by. storedPolicyName, storedPolicy and viewPolicy are the whole mapping
// between the two forms.

// storedPolicyName is the name the policy store knows a project's policy by.
func storedPolicyName(project, name string) string { return project + "/" + name }

// storedPolicy gives a policy the project of its route and the stored form of its name.
func storedPolicy(in authz.Policy, project string) authz.Policy {
	in.Project = &project
	in.Name = storedPolicyName(project, in.Name)
	return in
}

// viewPolicy is the policy as the API shows it: the name within its project.
func viewPolicy(p authz.Policy) authz.Policy {
	if p.Project != nil {
		p.Name = strings.TrimPrefix(p.Name, *p.Project+"/")
	}
	return p
}

// pagePolicies is the page of a list of policies: by the name the API shows, then by project with a policy of no project first
// (Q-UI-2604), so that the lists of one project and of every project are both in the order of their names. The cursor holds the
// name and the project of the last row, which no two policies share.
func pagePolicies(lq ListQuery, all []authz.Policy) Page[authz.Policy] {
	key := func(p authz.Policy) []string {
		if p.Project == nil {
			return []string{p.Name, ""}
		}
		return []string{viewPolicy(p).Name, *p.Project}
	}
	order := func(a, b []string) int {
		if lq.Desc {
			a, b = b, a
		}
		return slices.Compare(a, b)
	}
	slices.SortFunc(all, func(a, b authz.Policy) int { return order(key(a), key(b)) })
	rows := make([]authz.Policy, 0, lq.FetchLimit())
	for _, p := range all {
		if lq.After != nil && order(key(p), lq.After) <= 0 {
			continue
		}
		if rows = append(rows, p); len(rows) == lq.FetchLimit() {
			break
		}
	}
	return NewPage(lq, rows, key)
}

// projectPolicyBody checks the project member of a body written under a project: it is absent or the
// project of the route (a policy never changes its project).
func projectPolicyBody(in authz.Policy, project string) error {
	if in.Project != nil && *in.Project != project {
		return errs.E(errs.Invalid, errs.CodeValidation, "The project of the body is not the project of the path.",
			errs.WithFields(errs.InvalidValue("/project", errs.ReasonFixedValue, "the policy belongs to the project of the path")))
	}
	return nil
}

// projectExists answers 404 for a project that does not exist.
func (s *Server) projectExists(ctx context.Context, key string) error {
	svc, err := s.projects()
	if err != nil {
		return err
	}
	_, err = svc.Get(ctx, key)
	return err
}

// policyStanding is how a caller reaches the policies of a project: what an answer may tell it follows from this.
type policyStanding int

const (
	// asDelegate: neither of the other two, so the declaration admitted the caller as the manager of a policy (R-AUTHZ-025).
	asDelegate policyStanding = iota
	// asOwner: an Owner of the project without the capability, told nothing that lies outside the project (Q-AUTHZ-197).
	asOwner
	// asHolder: the holder of the capability the operation declares.
	asHolder
)

// policyStanding decides how the caller reaches the project's policies in an operation that declares capability. Without
// project questions the declaration admitted nobody through the role, and a caller without the capability is a delegate.
func (s *Server) policyStanding(ctx context.Context, project, capability string) (policyStanding, error) {
	if held, err := s.holds(ctx, capability); err != nil {
		return asDelegate, err
	} else if held {
		return asHolder, nil
	}
	if pa, ok := s.o.Access.(ProjectAccess); ok {
		if owns, err := pa.Owns(ctx, project); err != nil || owns {
			return asOwner, err
		}
	}
	return asDelegate, nil
}

// projectPolicyOpts adds to the options of a write or a validation of a project's policy what follows from who asks: nothing for
// the holder of the capability, [authz.AsProjectOwner] for an Owner of the project, [authz.AsDelegate] for a delegated manager.
func (s *Server) projectPolicyOpts(ctx context.Context, project, capability string, opts []authz.WriteOption) ([]authz.WriteOption, error) {
	standing, err := s.policyStanding(ctx, project, capability)
	if err != nil {
		return nil, err
	}
	switch standing {
	case asHolder:
		return opts, nil
	case asOwner:
		return append(opts, authz.AsProjectOwner(project)), nil
	default:
		return append(opts, authz.AsDelegate(project)), nil
	}
}

// projectWriteOpts is the options of a write of the project's policy: [Server.policyWriteOpts] and [Server.projectPolicyOpts].
func (s *Server) projectWriteOpts(ctx context.Context, project string) ([]authz.WriteOption, error) {
	opts, err := s.policyWriteOpts(ctx)
	if err != nil {
		return nil, err
	}
	return s.projectPolicyOpts(ctx, project, capPoliciesWrite, opts)
}

// managedOnly keeps the policies a delegated manager manages (R-AUTHZ-025): the project's list answers it those only.
func (s *Server) managedOnly(ctx context.Context, svc *authz.Service, project string, all []authz.Policy) ([]authz.Policy, error) {
	standing, err := s.policyStanding(ctx, project, capPoliciesRead)
	if err != nil || standing != asDelegate {
		return all, err
	}
	refs, err := svc.DelegatedPolicies(ctx, SubjectFrom(ctx), project)
	if err != nil {
		return nil, err
	}
	managed := make(map[string]bool, len(refs))
	for _, r := range refs {
		managed[storedPolicyName(project, r.Name)] = true
	}
	out := all[:0]
	for _, p := range all {
		if managed[p.Name] {
			out = append(out, p)
		}
	}
	return out, nil
}

func projectPolicyHref(r *http.Request, project, name string) string {
	return location(r, "/api/v1/projects/"+project+"/policies/"+name)
}

// projectPolicyFilter is the filter of a project's list. A caller without policies:read learns from it nothing about what the
// policies do not name: an unknown principal or repository selects nothing, and the groups of a principal are not expanded; asking
// for them is refused (Q-AUTHZ-197).
func (s *Server) projectPolicyFilter(ctx context.Context, lq ListQuery) (authz.ListFilter, error) {
	filter, err := policyFilter(lq)
	if err != nil {
		return filter, err
	}
	held, err := s.holds(ctx, capPoliciesRead)
	if err != nil || held {
		return filter, err
	}
	if lq.First("expandGroups") == "true" {
		return filter, errs.E(errs.Forbidden, errs.CodeForbidden, "expandGroups=true needs the permission "+capPoliciesRead+".")
	}
	filter.ProjectOwner = true
	return filter, nil
}

// ListProjectPermissionPolicies implements GET /api/v1/projects/{projectKey}/policies. The page is built from the
// project's policies the filter keeps ([pagePolicies]).
func (s *Server) ListProjectPermissionPolicies(w http.ResponseWriter, r *http.Request, projectKey string, _ gen.ListProjectPermissionPoliciesParams) {
	svc, err := s.policies()
	var lq ListQuery
	if err == nil {
		err = s.projectExists(r.Context(), projectKey)
	}
	if err == nil {
		lq, err = ParseList(r, ListSpec{
			Filters: []string{"principal", "expandGroups", "repository"}, Sorts: []string{"name", "-name"},
		}, s.o.API.Paging)
	}
	var filter authz.ListFilter
	if err == nil {
		filter, err = s.projectPolicyFilter(r.Context(), lq)
	}
	if err == nil && lq.After != nil && len(lq.After) != 2 {
		err = invalidCursor()
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	filter.Project = projectKey
	if filter.Repository != "" {
		filter.Repository = projectKey + "/" + filter.Repository
	}
	all, err := svc.List(r.Context())
	if err == nil {
		all, err = svc.Select(r.Context(), all, filter)
	}
	if err == nil {
		all, err = s.managedOnly(r.Context(), svc, projectKey, all)
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "authz.listProjectPolicies"))
		return
	}
	page := pagePolicies(lq, all)
	if err := svc.Annotate(r.Context(), page.Items); err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "authz.listProjectPolicies"))
		return
	}
	for i := range page.Items {
		page.Items[i] = viewPolicy(page.Items[i])
	}
	WritePage(w, r, page)
}

// CreateProjectPermissionPolicy implements POST /api/v1/projects/{projectKey}/policies.
func (s *Server) CreateProjectPermissionPolicy(w http.ResponseWriter, r *http.Request, projectKey string, _ gen.CreateProjectPermissionPolicyParams) {
	svc, err := s.policies()
	if err == nil && s.idem == nil {
		err = unavailable("The idempotency store")
	}
	if err == nil {
		err = s.projectExists(r.Context(), projectKey)
	}
	var body []byte
	var in authz.Policy
	if err == nil {
		body, err = ReadBody(w, r, MediaJSON, s.bodyLimit())
	}
	if err == nil {
		err = StrictUnmarshal(body, &in)
	}
	if err == nil {
		err = projectPolicyBody(in, projectKey)
	}
	var opts []authz.WriteOption
	if err == nil {
		opts, err = s.projectWriteOpts(r.Context(), projectKey)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	stored := storedPolicy(in, projectKey)
	actor := caller(r)
	var epoch int64
	err = s.idem.Do(w, r, body, IdempotentOp{Run: func(ctx context.Context, tx meta.Tx) (Outcome, error) {
		p, err := svc.CreateIn(ctx, tx, actor, stored.PolicyInput, &epoch, opts...)
		if err != nil {
			return Outcome{}, err
		}
		// The create has not committed: its marker is read in its transaction (R-TFP-013).
		if p.ManagedBy, err = managed.OneTx(ctx, tx, managed.Policy(p.ID)); err != nil {
			return Outcome{}, err
		}
		p = viewPolicy(p)
		return Outcome{
			Status: http.StatusCreated, Body: p,
			Header: map[string]string{"Location": projectPolicyHref(r, projectKey, p.Name), "ETag": ETag(p.Version, "")},
			Finish: finishEpoch(&epoch),
		}, nil
	}})
	if err != nil {
		httpserver.Problem(w, r, err)
	}
}

// GetProjectPermissionPolicy implements GET /api/v1/projects/{projectKey}/policies/{name}.
func (s *Server) GetProjectPermissionPolicy(w http.ResponseWriter, r *http.Request, projectKey, name string) {
	svc, err := s.policies()
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	p, err := svc.Get(r.Context(), storedPolicyName(projectKey, name))
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	tag := ETag(p.Version, "")
	if NotModified(w, r, tag) {
		return
	}
	if s.o.Managed != nil {
		if p.ManagedBy, err = s.o.Managed.One(r.Context(), managed.Policy(p.ID)); err != nil {
			httpserver.Problem(w, r, err)
			return
		}
	}
	w.Header().Set("ETag", tag)
	writeJSON(w, r, http.StatusOK, viewPolicy(p))
}

// ReplaceProjectPermissionPolicy implements PUT /api/v1/projects/{projectKey}/policies/{name}.
func (s *Server) ReplaceProjectPermissionPolicy(w http.ResponseWriter, r *http.Request, projectKey, name string, _ gen.ReplaceProjectPermissionPolicyParams) {
	svc, err := s.policies()
	var pre Precondition
	if err == nil {
		pre, err = ParseIfMatch(r)
	}
	var in authz.Policy
	if err == nil {
		err = DecodeJSON(w, r, &in, s.bodyLimit())
	}
	if err == nil && in.Name == "" {
		in.Name = name
	}
	if err == nil {
		err = CheckImmutable(authz.Policy{PolicyInput: authz.PolicyInput{Name: name}}, authz.Policy{PolicyInput: authz.PolicyInput{Name: in.Name}}, "name")
	}
	if err == nil {
		err = projectPolicyBody(in, projectKey)
	}
	var opts []authz.WriteOption
	if err == nil {
		opts, err = s.projectWriteOpts(r.Context(), projectKey)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	stored := storedPolicy(in, projectKey)
	p, epoch, err := svc.Update(r.Context(), caller(r), stored.Name, expectedRevision(pre), stored.PolicyInput, opts...)
	if err != nil {
		s.policyRefused(r.Context(), err, projectKey, stored.Name)
		httpserver.Problem(w, r, err)
		return
	}
	p.ManagedBy = s.policyMarkerAfterWrite(r, p.ID)
	writePolicyWrite(w, r, viewPolicy(p), epoch)
}

// PatchProjectPermissionPolicy implements PATCH /api/v1/projects/{projectKey}/policies/{name}: a merge patch on the
// current representation, written conditional on exactly the version it was computed on, as for a policy of no
// project.
func (s *Server) PatchProjectPermissionPolicy(w http.ResponseWriter, r *http.Request, projectKey, name string, _ gen.PatchProjectPermissionPolicyParams) {
	svc, err := s.policies()
	var pre Precondition
	if err == nil {
		pre, err = ParseIfMatch(r)
	}
	var raw []byte
	if err == nil {
		raw, err = ReadMergePatch(w, r, s.bodyLimit())
	}
	var cur authz.Policy
	if err == nil {
		cur, err = svc.Get(r.Context(), storedPolicyName(projectKey, name))
	}
	if err == nil && !pre.Matches(cur.Version, "") {
		err = Failed(cur.Version)
	}
	view := viewPolicy(cur)
	var next authz.Policy
	if err == nil {
		next, err = ApplyMergePatch(view, raw)
	}
	if err == nil {
		err = CheckImmutable(view, next, "name", "project")
	}
	var opts []authz.WriteOption
	if err == nil {
		opts, err = s.projectWriteOpts(r.Context(), projectKey)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	stored := storedPolicy(next, projectKey)
	p, epoch, err := svc.Update(r.Context(), caller(r), stored.Name, cur.Version, stored.PolicyInput, opts...)
	if err != nil {
		s.policyRefused(r.Context(), err, projectKey, stored.Name)
		httpserver.Problem(w, r, err)
		return
	}
	p.ManagedBy = s.policyMarkerAfterWrite(r, p.ID)
	writePolicyWrite(w, r, viewPolicy(p), epoch)
}

// policyRefused records the 403 of an update, which is what the rules of a delegated manager refuse (R-AUTHZ-025): an Owner and a holder of
// policies:write have none. The manager reads the policy it names.
func (s *Server) policyRefused(ctx context.Context, err error, projectKey, stored string) {
	s.recordRefused(ctx, lacks(err, capPoliciesWrite, audit.OfPolicy(projectKey, stored)))
}

// DeleteProjectPermissionPolicy implements DELETE /api/v1/projects/{projectKey}/policies/{name}; If-Match is
// optional.
func (s *Server) DeleteProjectPermissionPolicy(w http.ResponseWriter, r *http.Request, projectKey, name string, _ gen.DeleteProjectPermissionPolicyParams) {
	svc, err := s.policies()
	var pre Precondition
	if err == nil {
		pre, err = ParseIfMatch(r)
	}
	var opts []authz.WriteOption
	if err == nil {
		opts, err = s.projectPolicyOpts(r.Context(), projectKey, capPoliciesWrite, nil)
	}
	var epoch int64
	if err == nil {
		epoch, err = svc.Delete(r.Context(), caller(r), storedPolicyName(projectKey, name), expectedRevision(pre), opts...)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	setEpoch(w, epoch)
	w.WriteHeader(http.StatusNoContent)
}
