package v1

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/managed"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/project"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/textfold"
	"github.com/guided-traffic/quader/internal/wellknown"
)

// The project operations (R-AUTHZ-026, R-API-047). The handlers are thin: the rules
// (delete order, members and roles, move, the audit event, the change-log note, the
// epoch) are in internal/project, the conventions (paging, ETag, idempotency, the
// header Quader-Authz-Epoch) in this package.
//
// What each handler adds to its declaration (api/openapi.yaml, docs/developer/projects.md):
//
//   - listProjects and getProject are public in the declaration and decided here: a holder of projects:read sees every
//     project, a member its own, any caller the projects its level admits (R-AUTHZ-035 rule 8); membership=true keeps the
//     caller's own. The counts of repositories and the size are the caller's (forCaller, Q-STOR-545); the members, the
//     service accounts and the policies are counted only for a caller who may list them (projectReads, R-AUTHZ-026).
//   - the member operations are the project service's (group and user only, the audit event);
//     the handler maps the body and the status (201 added, 200 role set).
//   - the writes: the declaration is the capability or an Owner of the project. They answer
//     Quader-Authz-Epoch; createProject is idempotent, replaceProject takes If-Match.

// projects returns the project service, or the 503 of a replica without it.
func (s *Server) projects() (project.Service, error) {
	if s.o.Authz.Projects == nil {
		return nil, unavailable("The project service")
	}
	return s.o.Authz.Projects, nil
}

// toProject renders a project; role is the caller's own role in it, "" for a caller that is no member. The members, the service
// accounts and the policies are counted only where rd lets the caller list them; for any other caller the figure is absent, never
// 0. The Owners, who are whom to ask for access (Q-UI-323), the creator and the last editor are named where rd.people says so and
// null for any other caller (Q-AUTHZ-470); an empty list of Owners says that the project has none.
func toProject(p project.Project, role authz.ProjectRole, rd projectReads) gen.Project {
	out := gen.Project{
		Key: p.Key, DisplayName: p.DisplayName, Description: p.Description, Visibility: gen.VisibilityLevel(p.Visibility),
		Repositories: p.Repositories, LogicalBytes: p.LogicalBytes, Version: p.Version,
		CreatedAt: utc(p.CreatedAt), UpdatedAt: utc(p.UpdatedAt), AvatarUrl: projectAvatarURL(p.Key, p.AvatarSHA256),
	}
	if rd.people(p.Key) {
		owners := ownersOf(p)
		out.Owners, out.CreatedBy, out.UpdatedBy = &owners, &p.CreatedBy, &p.UpdatedBy
	}
	if p.QuotaBytes > 0 {
		q := p.QuotaBytes
		out.QuotaBytes = &q
	}
	if rd.members(p.Key) {
		members := len(p.Members)
		out.Members = &members
	}
	if rd.serviceAccounts(p.Key) {
		out.ServiceAccounts = &p.ServiceAccounts
	}
	if rd.policies(p.Key) {
		out.Policies = &p.Policies
	}
	if role.Valid() {
		r := gen.ProjectRole(role.String())
		out.Role = &r
	}
	return out
}

// ownersOf is the references of the project's Owners, an empty list where it has none.
func ownersOf(p project.Project) []string {
	owners := make([]string, 0, len(p.Members))
	for _, m := range p.Members {
		if m.Role == authz.ProjectRoleOwner {
			owners = append(owners, m.Principal.String())
		}
	}
	return owners
}

func projectHref(r *http.Request, key string) string { return location(r, "/api/v1/projects/"+key) }

// projectMatches is the filter q of the list, folded: a substring of the key or of the display
// name in any case (textfold.Fold, Q-HA-511).
func projectMatches(p project.Project, q string) bool {
	return strings.Contains(p.Key, q) || strings.Contains(textfold.Fold(p.DisplayName), q)
}

// ListProjects implements GET /api/v1/projects (R-AUTHZ-026). The page is built from
// the projects the caller may see, by key; the cursor holds the last key.
func (s *Server) ListProjects(w http.ResponseWriter, r *http.Request, _ gen.ListProjectsParams) {
	svc, err := s.projects()
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	lq, err := ParseList(r, ListSpec{Filters: []string{"q", "membership", "visibility"}, Sorts: []string{"key", "-key"}}, s.o.API.Paging)
	if err == nil && lq.After != nil && len(lq.After) != 1 {
		err = invalidCursor()
	}
	membership := false
	if err == nil {
		switch lq.First("membership") {
		case "", "false":
		case "true":
			membership = true
		default:
			err = unreadParam("membership", errs.ReasonType, "must be true or false")
		}
	}
	var levels []string
	if err == nil {
		levels, err = levelFilter(lq)
	}
	if err == nil {
		err = s.anonymousGate(r.Context())
	}
	sub := caller(r)
	var sight projectSight
	if err == nil {
		sight, err = s.sight(r.Context())
	}
	var list []project.Project
	if err == nil {
		list, err = svc.List(r.Context())
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "projects.list"))
		return
	}
	// page is the page of the projects the caller sees that match; found reports one on any page.
	page := func(matches func(project.Project) bool) (rows []project.Project, found bool) {
		rows = make([]project.Project, 0, lq.FetchLimit())
		for _, p := range projectOrder(list, lq.Desc) {
			if !sight.listed(sub, p, membership) || !hasLevel(p, levels) || !matches(p) {
				continue
			}
			found = true
			if lq.After != nil && !projectAfter(p.Key, lq.After[0], lq.Desc) {
				continue
			}
			if rows = append(rows, p); len(rows) == lq.FetchLimit() {
				break
			}
		}
		return rows, found
	}
	q := textfold.Fold(lq.First("q"))
	rows, found := page(func(p project.Project) bool { return projectMatches(p, q) })
	like := textfold.NewLikeness(q)
	similar := !found && textfold.HasSimilar(q)
	if similar {
		// No project the caller sees holds the text: those with a name like it (Q-API-7501).
		rows, _ = page(func(p project.Project) bool { return like.Of(p.Key, p.DisplayName) > 0 })
	}
	err = s.forCaller(r.Context(), sight.all, rows)
	var rd projectReads
	if err == nil {
		rd, err = s.projectReads(r.Context(), sight.roles, sight.all)
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "projects.list"))
		return
	}
	out := NewPage(lq, rows, func(p project.Project) []string { return []string{p.Key} })
	WritePage(w, r, MapPage(out, func(p project.Project) gen.Project {
		row := toProject(p, sight.roles[p.Key], rd)
		if similar {
			row.SimilarNames = similarProjectNames(like, p.Key, p.DisplayName)
		}
		return row
	}))
}

// hasLevel reports whether the project has one of the levels; no level asks for every project. The built-in project upstream has none of
// its own: the level stored for it admits nobody (Q-AUTHZ-301), so a list by level leaves it out (Q-API-52000).
func hasLevel(p project.Project, levels []string) bool {
	return len(levels) == 0 || !wellknown.IsProject(p.Key) && slices.Contains(levels, p.Visibility)
}

// projectOrder is the order of the list of projects (Q-UI-837): the built-in project upstream first, whatever the sort, then the
// projects by key, ascending or descending. list is sorted by key.
func projectOrder(list []project.Project, desc bool) []project.Project {
	out := make([]project.Project, 0, len(list))
	for i := range list {
		p := list[i]
		if desc {
			p = list[len(list)-1-i]
		}
		if wellknown.IsProject(p.Key) {
			out = append([]project.Project{p}, out...)
			continue
		}
		out = append(out, p)
	}
	return out
}

// projectAfter reports whether a project comes after the cursor's key in the order of projectOrder: after upstream every other
// project does, and upstream comes after none.
func projectAfter(key, cursor string, desc bool) bool {
	switch {
	case wellknown.IsProject(key):
		return false
	case wellknown.IsProject(cursor):
		return true
	case desc:
		return key < cursor
	}
	return key > cursor
}

// levelAdmits reports whether a project's level admits the caller: internal for an internal subject (every authenticated subject
// but an external user, R-AUTHZ-030), public for every request (R-AUTHZ-035 rule 8). The token scope does not narrow it: the
// project is named, its content is decided repository by repository. The level of the built-in project upstream admits nobody: it
// is stored public so that its repositories can take any level (Q-AUTHZ-301).
func levelAdmits(sub authz.Subject, p project.Project) bool {
	if wellknown.IsProject(p.Key) {
		return false
	}
	switch p.Visibility {
	case "public":
		return true
	case "internal":
		return sub.Internal()
	}
	return false
}

// projectSight is what decides which projects the caller of a request sees: its memberships with the role, whether it holds
// projects:read and so sees every project, and whether it reads a repository of the built-in project upstream, which is how a
// caller without the capability sees that project (R-AUTHZ-041, Q-AUTHZ-301).
type projectSight struct {
	roles    map[string]authz.ProjectRole
	all      bool
	upstream bool
}

// listed decides whether the list shows the project: a holder of projects:read sees every project, a member its own, and any
// caller the projects its level admits, without a role, and the project upstream when it reads one of its repositories.
// membership keeps the caller's own projects (R-API-057).
func (v projectSight) listed(sub authz.Subject, p project.Project, membership bool) bool {
	if _, member := v.roles[p.Key]; member {
		return true
	}
	if membership {
		return false
	}
	return v.all || levelAdmits(sub, p) || v.upstream && wellknown.IsProject(p.Key)
}

// sight reads the caller's projectSight on the request's index. Whether the caller reads a repository of the project upstream is
// decided only for a caller that does not see every project.
func (s *Server) sight(ctx context.Context) (projectSight, error) {
	roles, all, err := s.memberProjects(ctx, string(authz.ProjectsRead))
	if err != nil || all {
		return projectSight{roles: roles, all: all}, err
	}
	reads, err := s.readsUpstream(ctx)
	return projectSight{roles: roles, upstream: reads}, err
}

// readsUpstream reports whether the caller reads a repository of the built-in project upstream that serves: one that is switched
// on, not being deleted and no system repository (R-AUTHZ-041, Q-AUTHZ-301). Without a snapshot reader nothing is read.
func (s *Server) readsUpstream(ctx context.Context) (bool, error) {
	reader := s.o.Repositories.Reader
	if reader == nil {
		return false, nil
	}
	repos, err := reader.ListProject(ctx, wellknown.ProjectKey)
	if err != nil {
		return false, err
	}
	names := make([]qname.Repo, 0, len(repos))
	for _, r := range repos {
		if upstreamServes(r) {
			names = append(names, r.Name)
		}
	}
	if len(names) == 0 {
		return false, nil
	}
	ctx, acc, err := requestHolder(ctx, s.o.Repositories.Authz)
	if err != nil {
		return false, err
	}
	visible, err := s.visibleKeys(ctx, acc, names, false)
	return len(visible) > 0, err
}

// memberProjects returns the caller's memberships with its role, and whether the caller holds the
// capability and so sees every project.
func (s *Server) memberProjects(ctx context.Context, capability string) (roles map[string]authz.ProjectRole, all bool, err error) {
	if all, err = s.holds(ctx, capability); err != nil {
		return nil, false, err
	}
	roles = map[string]authz.ProjectRole{}
	if pa, ok := s.o.Access.(ProjectAccess); ok {
		members, err := pa.Memberships(ctx)
		if err != nil {
			return nil, false, err
		}
		for _, m := range members {
			roles[m.Key] = m.Role
		}
	}
	return roles, all, nil
}

// forCaller narrows the repository count and the gross size of the projects to the repositories the caller's list of each
// project shows (listRepositories, R-STOR-049, Q-STOR-545), so that a project's figures tell nobody of a repository it may not
// read. A holder of projects:read (all) keeps the stored figures over every repository but those of the project upstream, whose
// list leaves out the registries that are not switched on for every caller (Q-UI-2396). A project without a repository has
// nothing to narrow; for the others the page costs one read of the repository snapshot, one batch of decisions and one read of
// the counters by primary key, never a sum over items.
func (s *Server) forCaller(ctx context.Context, all bool, ps []project.Project) error {
	var keys []string
	for _, p := range ps {
		if p.Repositories > 0 && (!all || wellknown.IsProject(p.Key)) {
			keys = append(keys, p.Key)
		}
	}
	if len(keys) == 0 {
		return nil
	}
	shares, err := s.readableShares(ctx, keys)
	if err != nil {
		return err
	}
	for i := range ps {
		if !slices.Contains(keys, ps[i].Key) {
			continue
		}
		sh := shares[ps[i].Key]
		ps[i].Repositories, ps[i].LogicalBytes = sh.repositories, sh.bytes
	}
	return nil
}

// oneForCaller is forCaller for one project.
func (s *Server) oneForCaller(ctx context.Context, all bool, p project.Project) (project.Project, error) {
	ps := []project.Project{p}
	err := s.forCaller(ctx, all, ps)
	return ps[0], err
}

// projectAnswer renders the project of a write that has committed with the caller's figures (oneForCaller, projectReads): a
// failed read cannot undo the write, so it answers the project with no repository and no member counted and logs why, and the
// next read shows the figures.
func (s *Server) projectAnswer(r *http.Request, p project.Project) gen.Project {
	out, marker := s.projectFigures(r, p)
	if marker {
		out.ManagedBy = s.markerAfterWrite(r, managed.Project(p.ID))
	}
	return out
}

// projectFigures is projectAnswer without the marker, and whether the caller is told the marker (toldMarker).
func (s *Server) projectFigures(r *http.Request, p project.Project) (answer gen.Project, marker bool) {
	roles, all, err := s.memberProjects(r.Context(), string(authz.ProjectsRead))
	var rd projectReads
	if err == nil {
		rd, err = s.projectReads(r.Context(), roles, all)
	}
	if err == nil {
		var narrowed project.Project
		if narrowed, err = s.oneForCaller(r.Context(), all, p); err == nil {
			return toProject(narrowed, authz.ProjectRoleNone, rd), toldMarker(r.Context(), rd, p.Key)
		}
	}
	httpserver.Logger(r.Context()).Warn("project figures: the caller's reads could not be decided, the answer counts none",
		"project", p.Key, "error", err)
	p.Repositories, p.LogicalBytes = 0, 0
	return toProject(p, authz.ProjectRoleNone, projectReads{internal: internalCaller(r.Context())}), false
}

// projectReads is what the caller is told of a project beyond its repositories (R-AUTHZ-026): the people it names (people), and the
// counts, each by the rule of the list it counts: the members a member of the project and a holder of projects:read
// (GET …/members); the service accounts an Owner of the project and a holder of identities:read (GET …/service-accounts); the
// policies an Owner and a holder of policies:read (GET …/policies). The zero value counts none of them and names nobody.
type projectReads struct {
	// all, identities and policiesRead are projects:read, identities:read and policies:read.
	all, identities, policiesRead bool
	// internal is internalCaller: an internal subject at the main installation's own door.
	internal bool
	// roles are the caller's memberships, owns the projects of which it is an Owner as projectRoleAdmits decides (Owns).
	roles map[string]authz.ProjectRole
	owns  map[string]bool
}

// toldMarker reports whether the caller is told which pipeline marked the project: who may read its members, and a pipeline whose own
// writes mark (terraform-provider.md R-TFP-013), whose provider asks whether the project carries a marker.
func toldMarker(ctx context.Context, rd projectReads, key string) bool {
	_, marks := managed.WriterFrom(ctx)
	return marks || rd.members(key)
}

func (rd projectReads) members(key string) bool {
	_, member := rd.roles[key]
	return rd.all || member
}

// people reports whether the caller is told the project's Owners, its creator and its last editor (Q-AUTHZ-470): an internal caller
// at the main installation's own door, and who may read the members anyway.
func (rd projectReads) people(key string) bool { return rd.internal || rd.members(key) }

func (rd projectReads) serviceAccounts(key string) bool { return rd.identities || rd.owns[key] }

func (rd projectReads) policies(key string) bool { return rd.policiesRead || rd.owns[key] }

// projectReads decides projectReads for the caller with its memberships and whether it holds projects:read, on the request's
// index: two capabilities and Owns for each project of which the caller is an Owner, no read of the store.
func (s *Server) projectReads(ctx context.Context, roles map[string]authz.ProjectRole, all bool) (projectReads, error) {
	rd := projectReads{all: all, internal: internalCaller(ctx), roles: roles, owns: map[string]bool{}}
	var err error
	if rd.identities, err = s.holds(ctx, string(authz.IdentitiesRead)); err != nil {
		return projectReads{}, err
	}
	if rd.policiesRead, err = s.holds(ctx, string(authz.PoliciesRead)); err != nil {
		return projectReads{}, err
	}
	pa, ok := s.o.Access.(ProjectAccess)
	if !ok || rd.identities && rd.policiesRead {
		return rd, nil
	}
	for key, role := range roles {
		if role != authz.ProjectRoleOwner {
			continue
		}
		if rd.owns[key], err = pa.Owns(ctx, key); err != nil {
			return projectReads{}, err
		}
	}
	return rd, nil
}

// readableShare is what a project's figures count for a caller: the repositories its list of the project shows, and their
// gross size.
type readableShare struct {
	repositories int
	bytes        int64
}

// readableShares reads the readableShare of each of the projects, by key: the repositories of listRepositories' summary for
// the caller (visibleRepositories), and their folded counters (repository_usage, R-STOR-003).
func (s *Server) readableShares(ctx context.Context, keys []string) (map[string]readableShare, error) {
	svc, err := s.repositoryService()
	if err != nil {
		return nil, err
	}
	ctx, acc, err := requestHolder(ctx, s.o.Repositories.Authz)
	if err != nil {
		return nil, err
	}
	own, err := s.configScope(ctx)
	if err != nil {
		return nil, err
	}
	f := repository.ListFilter{Projects: keys, IncludeDeleting: own.global || own.anyOwned()}
	rows, err := s.visibleRepositories(ctx, acc, svc, f, own, false)
	if err != nil {
		return nil, err
	}
	repos := make([]repository.Repository, 0, len(rows))
	for _, st := range rows {
		repos = append(repos, st.Repository)
	}
	sizes, err := svc.LogicalBytes(ctx, repos)
	if err != nil {
		return nil, err
	}
	out := make(map[string]readableShare, len(keys))
	for _, r := range repos {
		sh := out[r.Name.Project]
		sh.repositories++
		sh.bytes += sizes[r.ID]
		out[r.Name.Project] = sh
	}
	return out, nil
}

// projectBody is what the create and the replace read: the members a client writes,
// with the read-only ones of a representation obtained by GET ignored.
type projectBody = gen.ProjectInput

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func required(pointer string) errs.FieldError {
	return errs.Required(pointer, "The member is required.")
}

// CreateProject implements POST /api/v1/projects.
func (s *Server) CreateProject(w http.ResponseWriter, r *http.Request, _ gen.CreateProjectParams) {
	svc, err := s.projects()
	if err == nil && s.idem == nil {
		err = unavailable("The idempotency store")
	}
	var body []byte
	var in projectBody
	if err == nil {
		body, err = ReadBody(w, r, MediaJSON, s.bodyLimit())
	}
	if err == nil {
		err = StrictUnmarshal(body, &in)
	}
	if err == nil && in.Key == nil {
		err = errs.E(errs.Invalid, errs.CodeValidation, "The key is required.", errs.WithFields(required("/key")))
	}
	if err == nil {
		// A provisioning token whose choice is narrowed to projects creates only one of them (Q-AUTHZ-445).
		// Its refusal names no project: the key may be that of one the caller is not told of.
		err = lacks(provisioningCovers(r, *in.Key), string(authz.ProjectsWrite))
	}
	if err != nil {
		s.recordRefused(r.Context(), err)
		httpserver.Problem(w, r, err)
		return
	}
	input := project.Input{
		Key: *in.Key, DisplayName: derefStr(in.DisplayName), Description: derefStr(in.Description),
	}
	if in.Visibility != nil {
		input.Visibility = string(*in.Visibility)
	}
	if in.Owners != nil {
		input.Owners = *in.Owners
	}
	// An administrator names a level the installation restricts (R-AUTHZ-037, Q-AUTHZ-283).
	if input.MayChooseRestricted, err = s.holds(r.Context(), string(authz.SecuritySettingsWrite)); err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	actor := caller(r)
	var epoch int64
	err = s.idem.Do(w, r, body, IdempotentOp{Run: func(ctx context.Context, tx meta.Tx) (Outcome, error) {
		p, err := svc.CreateIn(ctx, tx, actor, input, &epoch)
		if err != nil {
			// A restricted level is the service's only 403.
			return Outcome{}, lacks(err, string(authz.SecuritySettingsWrite), audit.OfProject(input.Key))
		}
		answer, marker := s.projectFigures(r, p)
		if marker {
			// The create has not committed: its marker is read in its transaction (R-TFP-013).
			if answer.ManagedBy, err = markerInTx(ctx, tx, managed.Project(p.ID)); err != nil {
				return Outcome{}, err
			}
		}
		return Outcome{
			Status: http.StatusCreated, Body: answer,
			Header: map[string]string{"Location": projectHref(r, p.Key), "ETag": ETag(p.Version, "")},
			Finish: finishEpoch(&epoch),
		}, nil
	}})
	if err != nil {
		s.recordRefused(r.Context(), err)
		httpserver.Problem(w, r, err)
	}
}

// projectInSight reads a project for a caller who may see it, with what the caller sees of the projects. The order is the rule of
// every read that names a project and is public in the declaration (R-AUTHZ-035 rule 8): the anonymous gate, then the project, then
// the caller's sight. So a caller without a credential is answered 401 for every key while nothing is public, before the project is
// read, and a project the caller does not see is answered as one that does not exist (Q-AUTHZ-469).
func (s *Server) projectInSight(r *http.Request, svc project.Service, key string) (project.Project, projectSight, error) {
	if err := s.anonymousGate(r.Context()); err != nil {
		return project.Project{}, projectSight{}, err
	}
	p, err := svc.Get(r.Context(), key)
	if err != nil {
		return project.Project{}, projectSight{}, err
	}
	sight, err := s.sight(r.Context())
	if err != nil {
		return project.Project{}, projectSight{}, err
	}
	if !sight.listed(caller(r), p, false) {
		return project.Project{}, projectSight{}, notFoundProject(key)
	}
	return p, sight, nil
}

// GetProject implements GET /api/v1/projects/{projectKey}. The declaration admits the holder of
// projects:read and a member of the project. The ETag is the version of the PUT fields; members and counts
// are in the body and do not move it (Q-AUTHZ-185), so If-None-Match is not honoured: a 304 would hide a
// member added after the read (Q-AUTHZ-202).
func (s *Server) GetProject(w http.ResponseWriter, r *http.Request, key string) {
	svc, err := s.projects()
	var p project.Project
	var sight projectSight
	if err == nil {
		p, sight, err = s.projectInSight(r, svc, key)
	}
	if err == nil {
		p, err = s.oneForCaller(r.Context(), sight.all, p)
	}
	var rd projectReads
	if err == nil {
		rd, err = s.projectReads(r.Context(), sight.roles, sight.all)
	}
	var marker *gen.ManagedBy
	if err == nil && toldMarker(r.Context(), rd, key) {
		marker, err = s.markerOf(r.Context(), managed.Project(p.ID))
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	out := toProject(p, sight.roles[key], rd)
	out.ManagedBy = marker
	SetETag(w, p.Version, "")
	writeJSON(w, r, http.StatusOK, out)
}

// ReplaceProject implements PUT /api/v1/projects/{key}. The binder answers 428 for a
// missing If-Match before this runs; the service answers 412 for a stale one.
func (s *Server) ReplaceProject(w http.ResponseWriter, r *http.Request, key string, _ gen.ReplaceProjectParams) {
	svc, err := s.projects()
	var pre Precondition
	if err == nil {
		pre, err = ParseIfMatch(r)
	}
	var in projectBody
	if err == nil {
		err = DecodeJSON(w, r, &in, s.bodyLimit())
	}
	var missing []errs.FieldError
	if err == nil {
		if in.DisplayName == nil {
			missing = append(missing, required("/displayName"))
		}
		if len(missing) > 0 {
			err = errs.E(errs.Invalid, errs.CodeValidation, "A replacement names displayName.", errs.WithFields(missing...))
		}
	}
	if err == nil && in.Key != nil {
		err = CheckImmutable(map[string]string{"key": key}, map[string]string{"key": *in.Key}, "key")
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	p, epoch, err := svc.Replace(r.Context(), caller(r), key, expectedRevision(pre), project.Input{
		Key: key, DisplayName: *in.DisplayName, Description: derefStr(in.Description),
	})
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	SetETag(w, p.Version, "")
	setEpoch(w, epoch)
	writeJSON(w, r, http.StatusOK, s.projectAnswer(r, p))
}

// DeleteProject implements DELETE /api/v1/projects/{key}; If-Match is optional.
func (s *Server) DeleteProject(w http.ResponseWriter, r *http.Request, key string, _ gen.DeleteProjectParams) {
	svc, err := s.projects()
	var pre Precondition
	if err == nil {
		pre, err = ParseIfMatch(r)
	}
	var epoch int64
	if err == nil {
		epoch, err = svc.Delete(r.Context(), caller(r), key, expectedRevision(pre))
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	setEpoch(w, epoch)
	w.WriteHeader(http.StatusNoContent)
}

// memberPage is the page of a project's members the request asks for (Q-API-44100). The cursor holds the last member's place: how its
// name matched, its kind and the name the list is ordered by.
func memberPage(lq ListQuery) (project.MemberQuery, error) {
	query := project.MemberQuery{Text: lq.First("q"), Limit: lq.FetchLimit()}
	if lq.After == nil {
		return query, nil
	}
	if len(lq.After) != 3 {
		return query, invalidCursor()
	}
	rank, err := strconv.ParseInt(lq.After[0], 10, 32)
	if err != nil {
		return query, invalidCursor()
	}
	query.After = &project.MemberPlace{Rank: int32(rank), Kind: project.PrincipalKind(lq.After[1]), Key: lq.After[2]}
	return query, nil
}

// ListProjectMembers implements GET /api/v1/projects/{projectKey}/members.
func (s *Server) ListProjectMembers(w http.ResponseWriter, r *http.Request, projectKey string, _ gen.ListProjectMembersParams) {
	svc, err := s.projects()
	var lq ListQuery
	if err == nil {
		lq, err = ParseList(r, ListSpec{Filters: []string{"q"}}, s.o.API.Paging)
	}
	var query project.MemberQuery
	if err == nil {
		query, err = memberPage(lq)
	}
	var members []project.Member
	if err == nil {
		members, err = svc.Members(r.Context(), projectKey, query)
	}
	markers := map[string]managed.Marker{}
	if err == nil && s.o.Managed != nil {
		markers, err = s.o.Managed.Members(r.Context(), projectKey)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	page := NewPage(lq, members, func(m project.Member) []string {
		return []string{strconv.Itoa(int(m.Place.Rank)), string(m.Place.Kind), m.Place.Key}
	})
	WritePage(w, r, MapPage(page, func(m project.Member) gen.Member {
		item := toProjectMember(m)
		if mk, ok := markers[m.Principal.ID]; ok {
			item.ManagedBy = managedOut(&mk)
		}
		item.Id, item.DisplayName, item.AvatarUrl = &m.Principal.ID, optString(m.DisplayName), avatarURL(m.AvatarSHA256)
		return item
	}))
}

func toProjectMember(m project.Member) gen.Member {
	return gen.Member{
		Kind: gen.MemberKind(m.Principal.Kind), Name: m.Principal.Name, Principal: m.Principal.String(),
		Project: m.Project, Role: gen.ProjectRole(m.Role.String()),
	}
}

// SetProjectMember implements PUT /api/v1/projects/{projectKey}/members/{principalRef}: 201 when the
// principal became a member, 200 when its role was set.
func (s *Server) SetProjectMember(w http.ResponseWriter, r *http.Request, projectKey, principalRef string) {
	svc, err := s.projects()
	var in gen.MemberInput
	if err == nil {
		err = DecodeJSON(w, r, &in, s.bodyLimit())
	}
	var role authz.ProjectRole
	if err == nil {
		var ok bool
		if role, ok = authz.ParseProjectRole(string(in.Role)); !ok {
			err = errs.E(errs.Invalid, errs.CodeValidation, "The role is reader, developer, maintainer or owner.",
				errs.WithFields(errs.NotOneOf("/role", "reader", "developer", "maintainer", "owner")))
		}
	}
	var member project.Member
	var created bool
	var epoch int64
	if err == nil {
		member, created, epoch, err = svc.AddMember(r.Context(), caller(r), projectKey, principalRef, role)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	setEpoch(w, epoch)
	writeJSON(w, r, status, toProjectMember(member))
}

// RemoveProjectMember implements DELETE /api/v1/projects/{projectKey}/members/{principalRef}.
func (s *Server) RemoveProjectMember(w http.ResponseWriter, r *http.Request, projectKey, principalRef string) {
	svc, err := s.projects()
	var epoch int64
	if err == nil {
		epoch, err = svc.RemoveMember(r.Context(), caller(r), projectKey, principalRef)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	setEpoch(w, epoch)
	w.WriteHeader(http.StatusNoContent)
}

// maxLookupQuery is the longest prefix the lookup accepts (the document's maxLength).
const maxLookupQuery = 128

// LookupProjectPrincipals implements GET /api/v1/projects/{key}/principals
// (Q-AUTHZ-182, R-API-077): a caller with identities:read, or an Owner of the project. The project must exist (404). The
// answer is what a member's row shows and the reference to write: the project's own service accounts, and the instance-wide
// ones for a holder of identities:read, who lists them anyway.
func (s *Server) LookupProjectPrincipals(w http.ResponseWriter, r *http.Request, key string, params gen.LookupProjectPrincipalsParams) {
	svc, err := s.projects()
	if err == nil {
		_, err = svc.Get(r.Context(), key)
	}
	query := project.Lookup{Prefix: params.Q, Project: key}
	if err == nil {
		err = lookupParams(params, &query)
	}
	if err == nil {
		err = edge.CheckFilter("q", params.Q)
	}
	if err == nil {
		query.InstanceAccounts, err = s.holds(r.Context(), string(authz.IdentitiesRead))
	}
	var found []project.Found
	if err == nil {
		found, err = svc.LookupPrincipals(r.Context(), query)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	out := gen.ProjectPrincipalList{Items: make([]gen.ProjectPrincipal, 0, len(found))}
	for _, p := range found {
		out.Items = append(out.Items, toProjectPrincipal(p))
	}
	writeJSON(w, r, http.StatusOK, out)
}

// lookupParams checks the bounds of the document the generated binding does not (the length of q, the limit) and reads the
// kinds, repeated or comma-separated, into the lookup (422).
func lookupParams(params gen.LookupProjectPrincipalsParams, query *project.Lookup) error {
	var fields []errs.FieldError
	if utf8.RuneCountInString(params.Q) > maxLookupQuery {
		fields = append(fields, errs.AtMost("q", maxLookupQuery, errs.UnitCharacters))
	}
	if params.Limit != nil {
		if query.Limit = *params.Limit; query.Limit < 1 || query.Limit > project.MaxLookup {
			fields = append(fields, errs.Between("limit", 1, project.MaxLookup, errs.UnitNumber))
		}
	}
	if params.Kind != nil {
		raw := make([]string, 0, len(*params.Kind))
		for _, k := range *params.Kind {
			raw = append(raw, string(k))
		}
		for _, k := range splitValues(raw) {
			kind := project.PrincipalKind(k)
			if kind != project.KindUser && kind != project.KindGroup && kind != project.KindServiceAccount {
				fields = append(fields, errs.NotOneOf("kind", project.KindUser, project.KindGroup, project.KindServiceAccount))
				break
			}
			query.Kinds = append(query.Kinds, kind)
		}
	}
	if len(fields) > 0 {
		return errs.E(errs.Invalid, errs.CodeValidation, fields[0].Detail, errs.WithFields(fields...))
	}
	return nil
}

// toProjectPrincipal renders a principal of the lookup: a user with its display name and what its avatar needs, a service
// account with its project.
func toProjectPrincipal(p project.Found) gen.ProjectPrincipal {
	item := gen.ProjectPrincipal{Kind: gen.ProjectPrincipalKind(p.Kind), Name: p.Name, Principal: p.Ref()}
	switch p.Kind {
	case project.KindUser:
		item.Id = &p.ID
		item.DisplayName = optString(p.DisplayName)
		item.AvatarUrl = avatarURL(p.AvatarSHA256)
	case project.KindServiceAccount:
		item.Project = optString(p.Project)
	}
	return item
}

// notFoundProject is the answer for a project the caller may not see: the same as for one that does not exist.
func notFoundProject(key string) error {
	return errs.E(errs.NotFound, errs.CodeNotFound, "The project "+strconv.Quote(key)+" does not exist.")
}
