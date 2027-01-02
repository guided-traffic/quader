package v1

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/limits/store"
	"github.com/guided-traffic/quader/internal/limits/usage"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/textfold"
)

// The usage overview, the blocks, the explanation and the suggestions of subjects (usage-and-limits.md R-LIM-029,
// R-LIM-033 to R-LIM-035; R-API-082). Who sees what is R-LIM-029: a holder of usage:read everything, an Owner of a project
// the rows of its project's repositories, every signed-in user its own subject.

// ---- the place keys of the store

// placeOfKey reads a place key of the store (instance, project:<uuid>, repository:<id>, bastion:<uuid>) back.
func placeOfKey(key string) limits.Place {
	switch {
	case strings.HasPrefix(key, limits.BastionPlaceKeyPrefix):
		return limits.Place{Kind: limits.PlaceBastion, BastionID: strings.TrimPrefix(key, limits.BastionPlaceKeyPrefix)}
	case strings.HasPrefix(key, "project:"):
		return limits.Place{Kind: limits.PlaceProject, ProjectID: strings.TrimPrefix(key, "project:")}
	case strings.HasPrefix(key, "repository:"):
		id, _ := strconv.ParseInt(strings.TrimPrefix(key, "repository:"), 10, 64)
		return limits.Place{Kind: limits.PlaceRepository, RepoID: id}
	}
	return limits.InstancePlace()
}

// placeName renders a place key for the API: names instead of IDs.
func (s *Server) placeName(ctx context.Context, l LimitsServices, key string) map[string]any {
	p := placeOfKey(key)
	switch p.Kind {
	case limits.PlaceRepository:
		if l.Repos != nil {
			if repo, err := l.Repos.ByID(ctx, p.RepoID); err == nil {
				return map[string]any{"kind": "repository", "repository": repo.Name.String()}
			}
		}
		return map[string]any{"kind": "repository", "repository": key}
	case limits.PlaceProject:
		return map[string]any{"kind": "project", "project": s.projectKeyOf(ctx, l, p.ProjectID)}
	case limits.PlaceBastion:
		return map[string]any{"kind": "bastion", "bastion": s.bastionNameOf(ctx, l, p.BastionID)}
	}
	return map[string]any{"kind": "instance"}
}

// bastionNameOf names a Bastion's place by its registration's name, the key's ID for a registration that is gone.
func (s *Server) bastionNameOf(ctx context.Context, l LimitsServices, id string) string {
	if l.BastionName != nil {
		if name, ok := l.BastionName(ctx, id); ok {
			return name
		}
	}
	return id
}

// usagePlace reads the place filter of the overview (R-LIM-045, R-UI-242): installation, or bastion:<name> into the place key of
// that registration; absent is every place.
func (s *Server) usagePlace(ctx context.Context, l LimitsServices, v *string) (string, error) {
	switch {
	case v == nil || *v == "":
		return "", nil
	case *v == usage.PlaceInstallation:
		return usage.PlaceInstallation, nil
	case strings.HasPrefix(*v, limits.BastionPlaceKeyPrefix) && l.Bastion != nil:
		id, err := l.Bastion(ctx, strings.TrimPrefix(*v, limits.BastionPlaceKeyPrefix))
		if err != nil {
			return "", err
		}
		return limits.BastionPlaceKeyPrefix + id, nil
	}
	return "", refusedParam(errs.InvalidValue("place", errs.ReasonPattern, "must be installation or bastion:<name>"))
}

// projectKeyOf finds a project's key from its ID among the repositories (a project without repositories has no rows).
func (s *Server) projectKeyOf(ctx context.Context, l LimitsServices, id string) string {
	if l.Repos != nil {
		if all, err := l.Repos.List(ctx); err == nil {
			for _, r := range all {
				if r.ProjectID == id {
					return r.Name.Project
				}
			}
		}
	}
	return id
}

// ---- blocks (R-LIM-025, R-LIM-033)

// ownerPlaces are the place keys of a project and its repositories, for an Owner's view of blocks.
func (s *Server) ownerPlaces(ctx context.Context, l LimitsServices, projectKey string) ([]string, error) {
	id, err := l.Projects(ctx, projectKey)
	if err != nil {
		return nil, err
	}
	out := []string{"project:" + id}
	all, err := l.Repos.List(ctx)
	if err != nil {
		return nil, err
	}
	for _, r := range all {
		if r.Name.Project == projectKey {
			out = append(out, "repository:"+r.ID)
		}
	}
	return out, nil
}

func (s *Server) owns(ctx context.Context, projectKey string) bool {
	pa, ok := s.o.Access.(ProjectAccess)
	if !ok || projectKey == "" {
		return false
	}
	owns, err := pa.Owns(ctx, projectKey)
	return err == nil && owns
}

// blockPlace is the place filter of the blocks as it is written, project:<key> or repository:<project>/<key>: the project it belongs to
// and the repository when it names one. It looks nothing up, so the caller's right to the project is decided before anything says
// whether the place exists.
func blockPlace(v string) (project string, repo *qname.Repo, err error) {
	if key, ok := strings.CutPrefix(v, "project:"); ok {
		return key, nil, nil
	}
	if key, ok := strings.CutPrefix(v, "repository:"); ok {
		if name, ok := parseRepoName(key); ok {
			return name.Project, &name, nil
		}
	}
	return "", nil, refusedParam(errs.InvalidValue("place", errs.ReasonPattern, "must be project:<key> or repository:<project>/<key>"))
}

// blockPlaceKeys are the store keys a place filter selects, for a caller who holds limits:read (reader) or owns the place's project.
func (s *Server) blockPlaceKeys(ctx context.Context, l LimitsServices, v string, reader bool) ([]string, error) {
	project, name, err := blockPlace(v)
	if err != nil {
		return nil, err
	}
	if !reader && !s.owns(ctx, project) {
		return nil, errs.E(errs.Forbidden, errs.CodeForbidden, "An Owner reads the blocks of its own project only.")
	}
	if name == nil {
		return s.ownerPlaces(ctx, l, project)
	}
	repo, err := l.Repos.ByName(ctx, *name)
	if err != nil {
		return nil, err
	}
	return []string{"repository:" + repo.ID}, nil
}

// projectOfPlace is the project a place as an answer names it (placeName) belongs to, "" for none and for one that is gone.
func projectOfPlace(place map[string]any) string {
	if key, ok := place["project"].(string); ok {
		return key
	}
	repo, _ := place["repository"].(string)
	name, _ := parseRepoName(repo)
	return name.Project
}

func (s *Server) blockRep(ctx context.Context, l LimitsServices, n store.Names, b store.BlockRow) map[string]any {
	var lifted any
	if b.LiftedAt != nil {
		lifted = b.LiftedAt.UTC()
	}
	place := s.placeName(ctx, l, b.PlaceKey)
	return map[string]any{
		"id": b.ID, "subject": s.subjectRep(ctx, l, n, b.Subject.Kind, b.Subject.Ref), "place": place,
		"startedAt": b.Started.UTC(), "until": b.Until.UTC(), "refused": b.Refused, "limit": b.Limit, "liftedAt": lifted,
		"liftedBy": s.authorName(ctx, l, b.LiftedBy, s.toldAuthors(ctx, projectOfPlace(place))),
	}
}

// ListLimitBlocks implements GET /api/v1/limits/blocks.
func (s *Server) ListLimitBlocks(w http.ResponseWriter, r *http.Request, params gen.ListLimitBlocksParams) {
	ctx := r.Context()
	l, err := s.limitsServices()
	reader := false
	if err == nil {
		reader, err = s.holds(ctx, string(authz.LimitsRead))
	}
	var places []string
	if err == nil && params.Place != nil && *params.Place != "" {
		places, err = s.blockPlaceKeys(ctx, l, *params.Place, reader)
	} else if err == nil && !reader {
		err = refusedParam(errs.Required("place", "is required for an Owner of a project"))
	}
	active := params.Active == nil || *params.Active
	limit := 50
	if params.Limit != nil {
		limit = min(200, max(1, *params.Limit))
	}
	var rows []store.BlockRow
	if err == nil {
		rows, err = l.Store.Blocks(ctx, active, places, limit)
	}
	var refs nameRefs
	for _, b := range rows {
		refs.subject(b.Subject.Kind, b.Subject.Ref)
	}
	var n store.Names
	if err == nil {
		n, err = s.names(ctx, l, refs)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	items := make([]map[string]any, 0, len(rows))
	for _, b := range rows {
		items = append(items, s.blockRep(ctx, l, n, b))
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"items": items, "nextCursor": nil})
}

// LiftLimitBlock implements DELETE /api/v1/limits/blocks/{id}: the marker goes, the refused counters of the window are reset
// (R-LIM-025).
func (s *Server) LiftLimitBlock(w http.ResponseWriter, r *http.Request, id string) {
	ctx := r.Context()
	l, err := s.limitsServices()
	var b store.BlockRow
	found := false
	if err == nil {
		b, found, err = l.Store.Block(ctx, id)
	}
	if err == nil && !found {
		err = errs.E(errs.NotFound, errs.CodeNotFound, "No block has this ID.")
	}
	writer := false
	if err == nil {
		writer, err = s.holds(ctx, string(authz.LimitsWrite))
	}
	if err == nil && !writer && !s.ownsPlace(ctx, l, b.PlaceKey) {
		err = errs.E(errs.Forbidden, errs.CodeForbidden, "An Owner lifts the blocks of its own project only.")
	}
	if err == nil && (b.LiftedAt != nil || !b.Until.After(time.Now())) {
		err = errs.E(errs.Conflict, codeBlockEnded, "The block has ended.")
	}
	lifted := false
	if err == nil {
		lifted, err = l.Store.LiftBlock(ctx, limitsActor(r), b)
	}
	if err == nil && !lifted {
		err = errs.E(errs.Conflict, codeBlockEnded, "The block has ended.")
	}
	if err == nil {
		blk := b.Block
		blk.Place = placeOfKey(b.PlaceKey)
		err = l.Engine.LiftBlock(ctx, blk)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ownsPlace reports whether the caller is an Owner of the project a block's place belongs to.
func (s *Server) ownsPlace(ctx context.Context, l LimitsServices, key string) bool {
	p := placeOfKey(key)
	switch p.Kind {
	case limits.PlaceRepository:
		repo, err := l.Repos.ByID(ctx, p.RepoID)
		return err == nil && s.owns(ctx, repo.Name.Project)
	case limits.PlaceProject:
		return s.owns(ctx, s.projectKeyOf(ctx, l, p.ProjectID))
	}
	return false
}

// ---- subjects

// subjectOfParam reads <kind>/<id> of the explanation and the usage paths into a subject (R-LIM-034): user/<username>,
// technicalToken/<ID>, ci/<issuer name>:<project ID>, anonymous/<address or prefix>, system/system.
func (s *Server) subjectOfParam(ctx context.Context, l LimitsServices, kind, id string) (limits.Subject, error) {
	k, ok := limits.ParseSubjectKind(kind)
	if !ok {
		return limits.Subject{}, errs.E(errs.NotFound, errs.CodeNotFound, "No subject of this kind.")
	}
	switch k {
	case limits.KindUser:
		if l.Principals == nil {
			return limits.Subject{}, unavailable("The principal store")
		}
		p, err := l.Principals.ByName(ctx, "user", id)
		if err != nil {
			return limits.Subject{}, errs.E(errs.NotFound, errs.CodeNotFound, "No user has this name.")
		}
		s := limits.Subject{Kind: k, Ref: p.ID}
		if groups, err := l.Principals.Groups(ctx, p.ID); err == nil {
			for _, g := range groups {
				s.Groups = append(s.Groups, g.ID)
			}
		}
		if l.IsAdministrator != nil {
			s.Admin = l.IsAdministrator(ctx, p.ID, s.Groups)
		}
		return s, nil
	case limits.KindCI:
		issuer, project, ok := strings.Cut(id, ":")
		if !ok || l.CI == nil {
			return limits.Subject{}, errs.E(errs.NotFound, errs.CodeNotFound, "No CI project has this name.")
		}
		iid, found, err := l.CI.IssuerID(ctx, issuer)
		if err != nil || !found {
			return limits.Subject{}, errs.E(errs.NotFound, errs.CodeNotFound, "No CI issuer has this name.")
		}
		return limits.Subject{Kind: k, Ref: iid + ":" + project}, nil
	case limits.KindAnonymous:
		if id != limits.UnknownAddress && !strings.Contains(id, "/") {
			if a, err := netipParse(id); err == nil {
				id = limits.AddressPrefix(a)
			}
		}
		return limits.Subject{Kind: k, Ref: id}, nil
	case limits.KindSystem:
		return limits.System(), nil
	case limits.KindTechnicalToken:
		if u, err := openapiUUID(id); err == nil {
			id = u.String() // the form the usage and the rules hold, however it was typed
		}
		return s.tokenSubject(ctx, l, id), nil
	}
	return limits.Subject{Kind: k, Ref: id}, nil
}

// tokenSubject is a technical token's subject with its account's groups and administrator role, which resolution reads as it
// reads a user's (R-LIM-013, R-LIM-038). A token that no longer exists is its ID alone.
func (s *Server) tokenSubject(ctx context.Context, l LimitsServices, id string) limits.Subject {
	out := limits.Subject{Kind: limits.KindTechnicalToken, Ref: id}
	var refs nameRefs
	refs.subject(limits.KindTechnicalToken, id)
	n, err := s.names(ctx, l, refs)
	t, ok := n.Tokens[id]
	if err != nil || !ok || l.Principals == nil {
		return out
	}
	acct, err := l.Principals.ByName(ctx, principal.KindServiceAccount, t.Account)
	if err != nil {
		return out
	}
	if groups, err := l.Principals.Groups(ctx, acct.ID); err == nil {
		for _, g := range groups {
			out.Groups = append(out.Groups, g.ID)
		}
	}
	if l.IsAdministrator != nil {
		out.Admin = l.IsAdministrator(ctx, acct.ID, out.Groups)
	}
	return out
}

// ---- the explanation (R-LIM-035)

func (s *Server) explain(ctx context.Context, l LimitsServices, subj limits.Subject, repoParam string) (map[string]any, error) {
	_, snap, x, err := s.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	var repo qname.Repo
	var repoID int64
	var class repository.Class
	if repoParam != "" {
		name, ok := parseRepoName(repoParam)
		if !ok {
			return nil, refusedParam(errs.InvalidValue("repository", errs.ReasonPattern, "must be <projectKey>/<repoKey>"))
		}
		stored, err := l.Repos.ByName(ctx, name)
		if err != nil {
			return nil, err
		}
		repo, class = name, stored.Class
		repoID, _ = strconv.ParseInt(stored.ID, 10, 64)
	}
	res := x.Resolve(subj, repo, true)
	var refs nameRefs
	refs.subject(subj.Kind, subj.Ref)
	for _, st := range res.Steps {
		for _, r := range st.Rules {
			refs.rule(*r)
		}
	}
	if res.Rule != nil {
		refs.rule(*res.Rule)
	}
	n, err := s.names(ctx, l, refs)
	if err != nil {
		return nil, err
	}
	steps := make([]map[string]any, 0, len(res.Steps))
	for _, st := range res.Steps {
		step := map[string]any{"place": placeRep(st.Place), "step": st.Step, "outcome": "none"}
		if st.Matched {
			step["outcome"] = "matched"
			rules := make([]any, 0, len(st.Rules))
			for _, r := range st.Rules {
				rules = append(rules, s.ruleRef(ctx, l, n, x, r))
			}
			step["rules"] = rules
		}
		steps = append(steps, step)
	}
	rule := s.ruleRef(ctx, l, n, x, res.Rule)
	sources := map[string]string{}
	for i, src := range res.Sources {
		if src != "" {
			sources[limits.Figure(i).String()] = src
		}
	}
	var ceiling any
	if class == repository.Remote {
		cls := limits.CeilingSignedIn
		if subj.Kind == limits.KindAnonymous {
			cls = limits.CeilingAnonymous
		}
		c, _ := x.Ceiling(repoID, cls)
		rep := ceilingRep(c)
		rep["class"] = map[limits.CeilingClass]string{limits.CeilingAnonymous: "anonymous", limits.CeilingSignedIn: "signedIn"}[cls]
		ceiling = rep
	}
	var repoOut any
	if repoParam != "" {
		repoOut = repo.String()
	}
	return map[string]any{
		"subject": s.subjectRep(ctx, l, n, subj.Kind, subj.Ref), "repository": repoOut, "mode": snap.Settings.Mode,
		"administrator": subj.Admin, "steps": steps, "place": placeRep(res.Place), "rule": rule, "effective": res.Figures,
		"clamped": clampedRep(res.Figures, res.Clamped), "figureSources": sources, "ceiling": ceiling,
	}, nil
}

// ExplainLimits implements GET /api/v1/limits/explain. An Owner asks for a repository of its project.
func (s *Server) ExplainLimits(w http.ResponseWriter, r *http.Request, params gen.ExplainLimitsParams) {
	ctx := r.Context()
	l, err := s.limitsServices()
	reader := false
	if err == nil {
		reader, err = s.holds(ctx, string(authz.LimitsRead))
	}
	repoParam := ""
	if params.Repository != nil {
		repoParam = *params.Repository
	}
	var project string
	if err == nil && !reader {
		name, ok := parseRepoName(repoParam)
		if !ok || !s.owns(ctx, name.Project) {
			err = errs.E(errs.Forbidden, errs.CodeForbidden, "An Owner asks for a repository of its own project.")
		}
		project = name.Project
	}
	var subj limits.Subject
	if err == nil {
		kind, id, ok := strings.Cut(limitParam(params.Subject), "/")
		if !ok {
			err = refusedParam(errs.InvalidValue("subject", errs.ReasonPattern, "must be <kind>/<id>"))
		} else {
			subj, err = s.subjectOfParam(ctx, l, kind, id)
		}
		if !reader {
			if e, ok := errs.As(err); ok && e.Status() == http.StatusNotFound {
				err = ownerUnseenSubject()
			} else if err == nil {
				err = s.ownerSeesSubject(ctx, l, project, subj)
			}
		}
	}
	var out map[string]any
	if err == nil {
		out, err = s.explain(ctx, l, subj, repoParam)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, out)
}

// ownerSeesSubject is the Owner's bound on the explanation (R-LIM-035): the resolution of a user or a technical token reads its
// administrator role and its groups, and the answer names a CI project's path, which an Owner may not read of anyone. So an Owner
// explains itself, and another such subject only where the usage of its project already shows it with the rule that applies to it
// (R-LIM-034, the usage of the last 24 hours at its repositories); any other answers as an unknown one, so the answer says nothing of
// who exists or what they hold. An address, a kind's own subject and a certificate's name are what the caller typed.
func (s *Server) ownerSeesSubject(ctx context.Context, l LimitsServices, project string, subj limits.Subject) error {
	switch subj.Kind {
	case limits.KindUser, limits.KindTechnicalToken, limits.KindCI:
	default:
		return nil
	}
	if subj.Kind == limits.KindUser && subj.Ref != "" && subj.Ref == callerID(ctx) {
		return nil
	}
	scope, err := s.projectScope(ctx, l, project, "")
	if err != nil {
		return err
	}
	places, err := l.Usage.Places(ctx, subj.Kind, subj.Ref, scope)
	if err != nil {
		return err
	}
	if len(places) > 0 {
		return nil
	}
	return ownerUnseenSubject()
}

// ownerUnseenSubject is the Owner's answer for a subject it may not explain, the same for one that does not exist.
func ownerUnseenSubject() error {
	return errs.E(errs.NotFound, errs.CodeNotFound, "No subject of this name used the repositories of this project in the last 24 hours.")
}

// projectUsageShows reports whether the project's usage list can show the subject: its longest period, 30 days, read with the list's
// own function, so list and answer cannot disagree.
func (s *Server) projectUsageShows(ctx context.Context, l LimitsServices, project string, kind limits.SubjectKind, ref string) (bool, error) {
	scope, err := s.projectScope(ctx, l, project, "")
	if err != nil {
		return false, err
	}
	rows, err := l.Usage.Subjects(ctx, usage.Period30d, scope, []limits.SubjectKind{kind}, ref)
	return slices.ContainsFunc(rows, func(u usage.SubjectUsage) bool { return u.Kind == kind && u.Ref == ref }), err
}

// projectKnows reports whether a project's Owner may name the technical token or the CI project in a rule (Q-LIM-660): a token of an
// account of the project or of one of its repositories, or a caller the project's usage of the last 30 days shows; the callers
// SuggestLimitSubjects offers an Owner, and the ones its usage list shows.
func (s *Server) projectKnows(ctx context.Context, l LimitsServices, project string, kind limits.SubjectKind, ref string) (bool, error) {
	if kind == limits.KindTechnicalToken {
		var refs nameRefs
		refs.subject(kind, ref)
		n, err := s.names(ctx, l, refs)
		if err != nil || strings.HasPrefix(n.Tokens[ref].Account, project+"/") {
			return err == nil, err
		}
	}
	return s.projectUsageShows(ctx, l, project, kind, ref)
}

// ownerUnknownCaller is an Owner's answer for a technical token or a CI project its project does not know, the same for one that does
// not exist and for an issuer nobody registered.
func ownerUnknownCaller() error {
	return errs.E(errs.NotFound, errs.CodeNotFound,
		"No technical token or CI project of this name belongs to this project or used its repositories in the last 30 days.")
}

// ownerOpensSubject is the Owner's bound on the subject detail (R-LIM-034, Q-LIM-662): itself, and a subject of any kind the project's
// usage list can show, so every row of the list opens in every period.
func (s *Server) ownerOpensSubject(ctx context.Context, l LimitsServices, project string, subj limits.Subject) error {
	if subj.Kind == limits.KindUser && subj.Ref != "" && subj.Ref == callerID(ctx) {
		return nil
	}
	shown, err := s.projectUsageShows(ctx, l, project, subj.Kind, subj.Ref)
	if err == nil && !shown {
		err = ownerUnlistedSubject()
	}
	return err
}

// ownerUnlistedSubject is the Owner's answer for a subject whose detail it may not open, the same for one that does not exist.
func ownerUnlistedSubject() error {
	return errs.E(errs.NotFound, errs.CodeNotFound, "No subject of this name used the repositories of this project in the last 30 days.")
}

func limitParam(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// mySubject is the caller's own subject: a user's, with its groups (R-LIM-029); a technical token or a CI token reads
// nothing of its own here.
func (s *Server) mySubject(ctx context.Context, l LimitsServices) (limits.Subject, error) {
	p := httpcaller.PrincipalFrom(ctx)
	if p.Anonymous || (p.Kind != httpcaller.KindUser && p.Kind != httpcaller.KindBreakGlass && p.Kind != "") {
		return limits.Subject{}, errs.E(errs.Forbidden, errs.CodeForbidden, "Only a user has usage of its own here.")
	}
	s2 := limits.Subject{Kind: limits.KindUser, Ref: p.ID}
	for _, g := range p.Groups {
		s2.Groups = append(s2.Groups, g.ID)
	}
	if l.IsAdministrator != nil {
		s2.Admin = l.IsAdministrator(ctx, p.ID, s2.Groups) || p.Kind == httpcaller.KindBreakGlass
	}
	return s2, nil
}

// GetMyLimits implements GET /api/v1/users/me/limits, for a repository the caller can read.
func (s *Server) GetMyLimits(w http.ResponseWriter, r *http.Request, params gen.GetMyLimitsParams) {
	ctx := r.Context()
	l, err := s.limitsServices()
	var subj limits.Subject
	if err == nil {
		subj, err = s.mySubject(ctx, l)
	}
	repoParam := limitParam(params.Repository)
	if err == nil && repoParam != "" {
		name, ok := parseRepoName(repoParam)
		if !ok {
			err = refusedParam(errs.InvalidValue("repository", errs.ReasonPattern, "must be <projectKey>/<repoKey>"))
		} else if _, acc, aerr := requestHolder(ctx, s.o.FilesDecider, name); aerr != nil {
			err = aerr
		} else if acc != nil {
			err = acc.Decide(ctx, authz.Coordinate{Repository: name, Kind: authz.KindMetadata, Actions: []authz.Action{authz.Read}}).Err()
		}
	}
	var out map[string]any
	if err == nil {
		out, err = s.explain(ctx, l, subj, repoParam)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, out)
}

// suggestionLimit is the most suggestions of one answer (R-LIM-034).
const suggestionLimit = 20

// SuggestLimitSubjects implements GET /api/v1/limits/subjects: technical tokens and CI projects by name for the rule dialog
// (R-LIM-034, R-UI-179). The technical tokens are every token whose name or account matches, of the accounts of the instance,
// the projects and the repositories; with project= the accounts of that project and its repositories. The CI projects are the
// ones CI tokens were issued for, by path or ID; an Owner, who names its project, gets the CI projects that downloaded from the
// project's repositories in the last 30 days, since the issuances of other projects are not its to read (Q-LIM-50).
func (s *Server) SuggestLimitSubjects(w http.ResponseWriter, r *http.Request, params gen.SuggestLimitSubjectsParams) {
	ctx := r.Context()
	l, err := s.limitsServices()
	reader := false
	if err == nil {
		reader, err = s.holds(ctx, string(authz.LimitsRead))
	}
	project := limitParam(params.Project)
	if err == nil {
		err = edge.CheckFilter("q", limitParam(params.Q))
	}
	if err == nil {
		err = edge.CheckFilter("project", project)
	}
	if err == nil && !reader && (project == "" || !s.owns(ctx, project)) {
		err = errs.E(errs.Forbidden, errs.CodeForbidden, "An Owner asks for the subjects of its own project.")
	}
	want := map[string]bool{}
	if params.Kinds != nil {
		for _, k := range *params.Kinds {
			for _, one := range strings.Split(string(k), ",") {
				want[one] = true
			}
		}
	}
	all := len(want) == 0
	text := strings.TrimSpace(limitParam(params.Q))
	items := []map[string]any{}
	if err == nil && (all || want["technicalToken"]) {
		var tokens []store.TokenName
		tokens, err = l.Store.SearchTechnicalTokens(ctx, text, project, suggestionLimit)
		for _, t := range tokens {
			items = append(items, tokenSubject(t))
		}
	}
	if err == nil && (all || want["ci"]) && len(items) < suggestionLimit {
		items, err = s.ciSuggestions(ctx, l, text, project, reader, items)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"items": items})
}

// ciSuggestions adds the CI projects of a suggestion (R-LIM-034).
func (s *Server) ciSuggestions(ctx context.Context, l LimitsServices, text, project string, reader bool, items []map[string]any) ([]map[string]any, error) {
	room := suggestionLimit - len(items)
	if reader && project == "" {
		found, err := l.Store.SearchCIProjects(ctx, text, room)
		for _, c := range found {
			items = append(items, ciSubject(c))
		}
		return items, err
	}
	scope, err := s.projectScope(ctx, l, project, "")
	if err != nil {
		return items, err
	}
	rows, err := l.Usage.Subjects(ctx, usage.Period30d, scope, []limits.SubjectKind{limits.KindCI}, "")
	if err != nil {
		return items, err
	}
	var refs nameRefs
	for _, u := range rows {
		refs.subject(u.Kind, u.Ref)
	}
	n, err := s.names(ctx, l, refs)
	if err != nil {
		return items, err
	}
	needle := textfold.Fold(text)
	sort.Slice(rows, func(i, j int) bool { return rows[i].Ref < rows[j].Ref })
	for _, u := range rows {
		rep := s.subjectRep(ctx, l, n, u.Kind, u.Ref)
		path, _ := rep["projectPath"].(string)
		if needle != "" && !strings.Contains(textfold.Fold(path), needle) && rep["projectId"] != text {
			continue
		}
		items = append(items, rep)
		if room--; room == 0 {
			break
		}
	}
	return items, nil
}

// ---- usage (R-LIM-034)

// usageQuery is the parsed parameters of a usage list.
type usageQuery struct {
	period usage.Period
	kinds  []limits.SubjectKind
	state  string
	q      string
	sort   string
	asc    bool
	limit  int
	// after is the place of the last row of the previous page, from the cursor; nil on the first page.
	after *usageKey
}

// usageKey is the place of a row in the list's order (R-API-010): the value of the sort field (0 for the name), the name the row shows (orderByShown),
// and the subject's kind and ID, which no two rows share, as the tie-breaker.
type usageKey struct {
	Value float64 `json:"v"`
	Name  string  `json:"n"`
	Kind  string  `json:"k"`
	Ref   string  `json:"r"`
}

// usageCursor is the cursor of the usage list: the place of the last row of a page and the order it is a place in, so that a
// cursor of another sort or direction answers 400 invalid_cursor instead of a page of another place.
type usageCursor struct {
	Sort string   `json:"s"`
	Asc  bool     `json:"a"`
	Key  usageKey `json:"p"`
}

func encodeUsageCursor(c usageCursor) string {
	b, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(b)
}

// decodeUsageCursor reads a cursor of the query's sort and direction; anything else is 400 invalid_cursor.
func decodeUsageCursor(raw string, uq usageQuery) (*usageKey, error) {
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return nil, invalidCursor()
	}
	var c usageCursor
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil || dec.More() || c.Sort != uq.sort || c.Asc != uq.asc || c.Key.Kind == "" {
		return nil, invalidCursor()
	}
	return &c.Key, nil
}

func parseUsageQuery(r *http.Request) (usageQuery, error) {
	v := r.URL.Query()
	uq := usageQuery{period: usage.PeriodDay, sort: "requests", limit: 50}
	switch p := v.Get("period"); p {
	case "", "day":
	case "hour", "30d":
		uq.period = usage.Period(p)
	default:
		return uq, refusedParam(errs.NotOneOf("period", "hour", "day", "30d"))
	}
	for _, k := range v["kind"] {
		for _, one := range strings.Split(k, ",") {
			sk, ok := limits.ParseSubjectKind(one)
			if !ok {
				return uq, refusedParam(errs.NotOneOf("kind", usageKindNames()...))
			}
			uq.kinds = append(uq.kinds, sk)
		}
	}
	if len(uq.kinds) == 0 {
		uq.kinds = limits.SubjectKinds()
	}
	if err := edge.CheckFilter("q", v["q"]...); err != nil {
		return uq, err
	}
	uq.state, uq.q = v.Get("state"), textfold.Fold(v.Get("q"))
	switch st := uq.state; st {
	case "", "close", "limitReached", "wouldBeLimited", "blocked":
	default:
		return uq, refusedParam(errs.NotOneOf("state", "close", "limitReached", "wouldBeLimited", "blocked"))
	}
	if s := v.Get("sort"); s != "" {
		if !slices.Contains(usageSorts(), s) {
			return uq, refusedParam(errs.NotOneOf("sort", usageSorts()...))
		}
		uq.sort = s
	}
	if o := v.Get("order"); o != "" {
		if !slices.Contains(usageOrders(), o) {
			return uq, refusedParam(errs.NotOneOf("order", usageOrders()...))
		}
		uq.asc = o == "asc"
	}
	if s := v.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil {
			return uq, unreadParam("limit", errs.ReasonNumber, "must be an integer of 1 or more")
		}
		if n < 1 {
			return uq, refusedParam(errs.AtLeast("limit", 1, errs.UnitNumber))
		}
		uq.limit = min(n, 200)
	}
	if c := v.Get("cursor"); c != "" {
		after, err := decodeUsageCursor(c, uq)
		if err != nil {
			return uq, err
		}
		uq.after = after
	}
	return uq, nil
}

// usageRow is one row of the overview with what the list filters and sorts on.
type usageRow struct {
	rep   map[string]any
	name  string
	order string // what the sort by name compares (orderByShown)
	text  string // what the search q= matches: every name of the subject, lower case
	state string
	u     usage.SubjectUsage
}

// usageSorts are the values of sort= of the usage lists and their exports, as the enum of the API description lists them (Q-ARCH-1549).
func usageSorts() []string {
	return []string{"requests", "cachedBytes", "uncachedBytes", "upstreamRequests", "refused", "utilisation", "name"}
}

// usageOrders are the values of order=.
func usageOrders() []string { return []string{"asc", "desc"} }

// usageKindNames are the values of kind=.
func usageKindNames() []string {
	var out []string
	for _, k := range limits.SubjectKinds() {
		out = append(out, k.APIName())
	}
	return out
}

// subjectNames are the name a row exports, the name the list sorts by and the text its search matches (R-LIM-034: "a search on the
// subject's name or address"): a user's name and display name, a technical token's name and account, a CI project's path and ID. The
// list sorts by the name a caller's row shows, a user's display name where it has one, without regard to case, then by the name itself
// (Q-UI-2608).
func subjectNames(rep map[string]any) (name, order, text string) {
	str := func(k string) string { v, _ := rep[k].(string); return v }
	switch rep["kind"] {
	case "user", "technicalToken":
		name = str("name")
	case "ci":
		if name = str("projectPath"); name == "" {
			name = str("id")
		}
	default:
		name = str("id")
	}
	return name, orderByShown(str("displayName"), name), textfold.Fold(strings.Join([]string{name, str("id"), str("displayName"), str("account"), str("address")}, "\x00"))
}

// orderByShown is what a list of callers compares for the sort by name: the display name where there is one, else the name, folded, and
// the name after it, so that two people of one display name keep one order.
func orderByShown(display, name string) string {
	return textfold.Fold(cmp.Or(display, name)) + "\x00" + name
}

// usageRows reads, names and states the rows of a scope (R-LIM-034).
func (s *Server) usageRows(ctx context.Context, l LimitsServices, uq usageQuery, scope usage.Scope) ([]usageRow, limits.Mode, time.Time, time.Time, error) {
	mode := l.Engine.Mode()
	rows, err := l.Usage.Subjects(ctx, uq.period, scope, uq.kinds, "")
	if err != nil {
		return nil, mode, time.Time{}, time.Time{}, err
	}
	blocks, err := l.Store.ActiveBlocks(ctx)
	if err != nil {
		return nil, mode, time.Time{}, time.Time{}, err
	}
	var refs nameRefs
	for _, u := range rows {
		refs.subject(u.Kind, u.Ref)
	}
	n, err := s.names(ctx, l, refs)
	if err != nil {
		return nil, mode, time.Time{}, time.Time{}, err
	}
	now := time.Now()
	from, _ := uq.period.Window(now)
	out := make([]usageRow, 0, len(rows))
	for _, u := range rows {
		rep := s.subjectRep(ctx, l, n, u.Kind, u.Ref)
		name, order, text := subjectNames(rep)
		until := blockedUntil(blocks[store.BlockedSubject{Kind: u.Kind, Ref: u.Ref}], u.Places, scope)
		isBlocked := !until.IsZero()
		state := usageState(u, mode, isBlocked, now)
		var util any
		if u.Figure != "" {
			util = map[string]any{"ratio": u.Utilisation, "figure": u.Figure, "place": s.placeName(ctx, l, u.Place)}
		}
		var blockedUntil any
		if isBlocked {
			blockedUntil = until.UTC()
		}
		out = append(out, usageRow{u: u, name: name, order: order, text: text, state: state, rep: map[string]any{
			"subject": rep, "requests": u.Requests, "refused": u.Refused, "cachedBytes": u.Cached, "uncachedBytes": u.Uncached,
			"upstreamRequests": u.Upstream, "limitedEvents": u.Limited, "wouldLimitEvents": u.WouldLimit, "utilisation": util,
			"state": state, "blockedUntil": blockedUntil,
		}})
	}
	return out, mode, from, now, nil
}

// blockedUntil is the latest end of a subject's active blocks (by place key) that mark its row in a scope, the zero time without one.
// In a list of some repositories or of one place a block counts only at a place the subject's rows there recorded, the budget keys its
// detail shows: a block at another project's place is that project's to read (R-LIM-033). The instance's list counts every block.
func blockedUntil(blocks map[string]time.Time, places []string, scope usage.Scope) time.Time {
	instance := len(scope.Repos) == 0 && scope.Place == ""
	var until time.Time
	for place, end := range blocks {
		if (instance || slices.Contains(places, place)) && end.After(until) {
			until = end
		}
	}
	return until
}

// usageState is the state of a row (R-LIM-034).
func usageState(u usage.SubjectUsage, mode limits.Mode, blocked bool, now time.Time) string {
	recent := now.Add(-time.Hour)
	switch {
	case blocked:
		return "blocked"
	case mode == limits.ModeEnforce && (u.LastLimited.After(recent) || u.Utilisation >= 1):
		return "limitReached"
	case mode == limits.ModeAudit && (u.LastWouldLimit.After(recent) || u.Utilisation >= 1):
		return "wouldBeLimited"
	case u.Utilisation >= 0.7:
		return "close"
	case u.Unlimited:
		return "unlimited"
	}
	return "normal"
}

func filterSort(rows []usageRow, uq usageQuery) []usageRow {
	out := rows[:0]
	for _, r := range rows {
		if uq.state != "" && r.state != uq.state {
			continue
		}
		if uq.q != "" && !strings.Contains(r.text, uq.q) {
			continue
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return uq.compare(uq.key(out[i]), uq.key(out[j])) < 0 })
	return out
}

// key answers the place of a row in the query's order.
func (uq usageQuery) key(r usageRow) usageKey {
	k := usageKey{Name: r.order, Kind: string(r.u.Kind), Ref: r.u.Ref}
	switch uq.sort {
	case "name":
	case "cachedBytes":
		k.Value = float64(r.u.Cached)
	case "uncachedBytes":
		k.Value = float64(r.u.Uncached)
	case "upstreamRequests":
		k.Value = float64(r.u.Upstream)
	case "refused":
		k.Value = float64(r.u.Refused)
	case "utilisation":
		k.Value = r.u.Utilisation
	default:
		k.Value = float64(r.u.Requests)
	}
	return k
}

// compare is the list's order, a total one (R-API-010): the sort field in the query's direction, then the name (in the query's
// direction when the name is the sort field, ascending otherwise), then the subject's kind and ID.
func (uq usageQuery) compare(a, b usageKey) int {
	c := cmp.Compare(a.Value, b.Value)
	if !uq.asc {
		c = -c
	}
	if c == 0 {
		if c = strings.Compare(a.Name, b.Name); uq.sort == "name" && !uq.asc {
			c = -c
		}
	}
	if c == 0 {
		c = strings.Compare(a.Kind, b.Kind)
	}
	if c == 0 {
		c = strings.Compare(a.Ref, b.Ref)
	}
	return c
}

// usagePage answers one page of the list: the rows the query filters, in its order, after the cursor's place, at most limit of
// them, and the cursor of the next page ("" after the last). The cursor is the place of the page's last row, not a position, so a
// row that comes or goes before it moves no other row into the next page twice or out of it (R-API-010).
func usagePage(rows []usageRow, uq usageQuery) ([]usageRow, string) {
	rows = filterSort(rows, uq)
	start := 0
	if uq.after != nil {
		start = sort.Search(len(rows), func(i int) bool { return uq.compare(uq.key(rows[i]), *uq.after) > 0 })
	}
	end := min(len(rows), start+uq.limit)
	if end == len(rows) {
		return rows[start:end], ""
	}
	return rows[start:end], encodeUsageCursor(usageCursor{Sort: uq.sort, Asc: uq.asc, Key: uq.key(rows[end-1])})
}

func (s *Server) listUsage(w http.ResponseWriter, r *http.Request, scope usage.Scope) {
	ctx := r.Context()
	l, err := s.limitsServices()
	var uq usageQuery
	if err == nil {
		uq, err = parseUsageQuery(r)
	}
	var rows []usageRow
	var mode limits.Mode
	var from, to time.Time
	if err == nil {
		rows, mode, from, to, err = s.usageRows(ctx, l, uq, scope)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	page, cursor := usagePage(rows, uq)
	items := make([]map[string]any, 0, len(page))
	for _, row := range page {
		items = append(items, row.rep)
	}
	var next any
	if cursor != "" {
		next = cursor
		w.Header().Set("Link", "<"+nextURL(r, cursor)+`>; rel="next"`)
	}
	writeJSON(w, r, http.StatusOK, map[string]any{
		"period": map[string]any{"from": from.UTC(), "to": to.UTC()}, "mode": mode,
		"items": items, "nextCursor": next,
	})
}

func (s *Server) exportUsage(w http.ResponseWriter, r *http.Request, scope usage.Scope) {
	ctx := r.Context()
	l, err := s.limitsServices()
	var uq usageQuery
	if err == nil {
		uq, err = parseUsageQuery(r)
	}
	var rows []usageRow
	var from, to time.Time
	if err == nil {
		rows, _, from, to, err = s.usageRows(ctx, l, uq, scope)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	rows = filterSort(rows, uq)
	if len(rows) > 100_000 {
		rows = rows[:100_000]
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="usage.csv"`)
	w.WriteHeader(http.StatusOK)
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{
		"subject_kind", "subject", "display_name", "account", "from", "to", "requests", "refused", "cached_bytes",
		"uncached_bytes", "upstream_requests", "limited_events", "would_limit_events", "utilisation", "utilisation_figure", "state",
	})
	for _, row := range rows {
		rep := row.rep["subject"].(map[string]any)
		display, _ := rep["displayName"].(string)
		account, _ := rep["account"].(string)
		_ = cw.Write([]string{
			row.u.Kind.APIName(), csvSafe(row.name), csvSafe(display), csvSafe(account), from.UTC().Format(time.RFC3339),
			to.UTC().Format(time.RFC3339), i64(row.u.Requests), i64(row.u.Refused), i64(row.u.Cached), i64(row.u.Uncached),
			i64(row.u.Upstream), i64(row.u.Limited), i64(row.u.WouldLimit), strconv.FormatFloat(row.u.Utilisation, 'f', 3, 64),
			row.u.Figure, row.state,
		})
	}
	cw.Flush()
}

func i64(v int64) string { return strconv.FormatInt(v, 10) }

// projectScope is the repositories of a project, optionally one of them (R-LIM-029: an Owner reads its project's rows).
func (s *Server) projectScope(ctx context.Context, l LimitsServices, projectKey, repoKey string) (usage.Scope, error) {
	all, err := l.Repos.List(ctx)
	if err != nil {
		return usage.Scope{}, err
	}
	scope := usage.Scope{Repos: []int64{}}
	for _, r := range all {
		if r.Name.Project != projectKey || (repoKey != "" && r.Name.Key != repoKey) {
			continue
		}
		if id, err := strconv.ParseInt(r.ID, 10, 64); err == nil {
			scope.Repos = append(scope.Repos, id)
		}
	}
	if len(scope.Repos) == 0 {
		scope.Repos = []int64{-1} // a project without repositories has no rows
	}
	return scope, nil
}

// ListUsage implements GET /api/v1/usage.
func (s *Server) ListUsage(w http.ResponseWriter, r *http.Request, params gen.ListUsageParams) {
	scope, err := s.instanceScope(r, params.Project, params.Place)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	s.listUsage(w, withoutQuery(withoutQuery(r, "project"), "place"), scope)
}

// instanceScope is the instance's overview, or one project's repositories with project= (Q-API-353), narrowed with place= to the
// main installation's places or to one Bastion's (R-LIM-045, R-UI-242).
func (s *Server) instanceScope(r *http.Request, project, place *string) (usage.Scope, error) {
	if (project == nil || *project == "") && (place == nil || *place == "") {
		return usage.Scope{}, nil
	}
	l, err := s.limitsServices()
	if err != nil {
		return usage.Scope{}, err
	}
	scope := usage.Scope{}
	if project != nil && *project != "" {
		if scope, err = s.projectScope(r.Context(), l, *project, ""); err != nil {
			return usage.Scope{}, err
		}
	}
	scope.Place, err = s.usagePlace(r.Context(), l, place)
	return scope, err
}

// ExportUsage implements GET /api/v1/usage/export.
func (s *Server) ExportUsage(w http.ResponseWriter, r *http.Request, params gen.ExportUsageParams) {
	scope, err := s.instanceScope(r, params.Project, params.Place)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	s.exportUsage(w, withoutQuery(withoutQuery(r, "project"), "place"), scope)
}

// ListLimitProjects implements GET /api/v1/limits/projects (Q-API-351): per project its maximum and the number of rules at the
// project and at its repositories, in one read for the projects tab of the download limits.
func (s *Server) ListLimitProjects(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	// Only the projects with a maximum or a rule (R-UI-177): a project's repositories alone do not make it a row.
	l, snap, x, err := s.snapshot(ctx)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	keys := map[string]bool{}
	projectRules, repoRules := map[string]int{}, map[string]int{}
	for _, rule := range snap.Rules {
		switch rule.Place.Kind {
		case limits.PlaceProject:
			keys[rule.Place.ProjectKey] = true
			projectRules[rule.Place.ProjectKey]++
		case limits.PlaceRepository:
			keys[rule.Place.Repo.Project] = true
			repoRules[rule.Place.Repo.Project]++
		}
	}
	maxima := map[string]limits.Maximum{}
	for _, m := range snap.Maxima {
		keys[m.ProjectKey] = true
		maxima[m.ProjectKey] = m
	}
	sorted := make([]string, 0, len(keys))
	for k := range keys {
		sorted = append(sorted, k)
	}
	sort.Strings(sorted)
	items := make([]map[string]any, 0, len(sorted))
	for _, k := range sorted {
		var maximum any
		if m, ok := maxima[k]; ok {
			maximum = s.maximumRep(ctx, l, x, k, m)
		}
		items = append(items, map[string]any{"project": k, "maximum": maximum, "projectRules": projectRules[k], "repositoryRules": repoRules[k]})
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"items": items, "nextCursor": nil})
}

// ListProjectUsage implements GET /api/v1/projects/{projectKey}/usage.
func (s *Server) ListProjectUsage(w http.ResponseWriter, r *http.Request, projectKey string, params gen.ListProjectUsageParams) {
	l, err := s.limitsServices()
	var scope usage.Scope
	if err == nil {
		scope, err = s.projectScope(r.Context(), l, projectKey, limitParam(params.Repository))
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	r = withoutQuery(r, "repository")
	s.listUsage(w, r, scope)
}

// ExportProjectUsage implements GET /api/v1/projects/{projectKey}/usage/export.
func (s *Server) ExportProjectUsage(w http.ResponseWriter, r *http.Request, projectKey string, params gen.ExportProjectUsageParams) {
	l, err := s.limitsServices()
	var scope usage.Scope
	if err == nil {
		scope, err = s.projectScope(r.Context(), l, projectKey, limitParam(params.Repository))
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	s.exportUsage(w, r, scope)
}

func withoutQuery(r *http.Request, name string) *http.Request {
	q := r.URL.Query()
	q.Del(name)
	u := *r.URL
	u.RawQuery = q.Encode()
	r2 := r.Clone(r.Context())
	r2.URL = &u
	return r2
}

// detail is a subject's detail in a scope (R-LIM-034).
func (s *Server) detail(ctx context.Context, l LimitsServices, subj limits.Subject, period usage.Period, scope usage.Scope) (map[string]any, error) {
	rows, err := l.Usage.Subjects(ctx, period, scope, []limits.SubjectKind{subj.Kind}, subj.Ref)
	if err != nil {
		return nil, err
	}
	var u usage.SubjectUsage
	for _, row := range rows {
		if row.Kind == subj.Kind && row.Ref == subj.Ref {
			u = row
		}
	}
	history, err := l.Usage.History(ctx, subj.Kind, subj.Ref, scope)
	if err != nil {
		return nil, err
	}
	repos, err := l.Usage.Repositories(ctx, period, subj.Kind, subj.Ref, scope)
	if err != nil {
		return nil, err
	}
	// A user's credentials are its session and its personal tokens, a certificate subject's its certificates by serial (R-LIM-027).
	var cs []usage.CredentialUsage
	if subj.Kind == limits.KindUser || subj.Kind == limits.KindCertificate {
		if cs, err = l.Usage.Credentials(ctx, period, subj.Kind, subj.Ref, scope); err != nil {
			return nil, err
		}
	}
	budgets, err := s.budgetKeys(ctx, l, subj, scope)
	if err != nil {
		return nil, err
	}
	var refs nameRefs
	refs.subject(subj.Kind, subj.Ref)
	for _, b := range budgets {
		if b.res.Rule != nil {
			refs.rule(*b.res.Rule)
		}
	}
	for _, c := range cs {
		if subj.Kind == limits.KindUser && c.Credential != limits.SessionCredential {
			refs.r.APITokens = append(refs.r.APITokens, c.Credential)
		}
	}
	n, err := s.names(ctx, l, refs)
	if err != nil {
		return nil, err
	}
	hist := make([]map[string]any, 0, len(history))
	for _, p := range history {
		hist = append(hist, map[string]any{
			"start": p.Start.UTC(), "requests": p.Requests, "cachedBytes": p.Cached, "uncachedBytes": p.Uncached,
			"upstreamRequests": p.Upstream, "refused": p.Refused, "limitedEvents": p.Limited, "wouldLimitEvents": p.WouldLimit,
		})
	}
	repoRows := make([]map[string]any, 0, len(repos))
	for _, x := range repos {
		name := ""
		if x.ProjectKey != "" {
			name = x.ProjectKey + "/" + x.RepoKey
		}
		repoRows = append(repoRows, map[string]any{
			"repository": name, "requests": x.Requests, "cachedBytes": x.Cached,
			"uncachedBytes": x.Uncached, "upstreamRequests": x.Upstream, "refused": x.Refused,
		})
	}
	creds := make([]map[string]any, 0, len(cs))
	for _, c := range cs {
		cred := map[string]any{"kind": "session"}
		if subj.Kind == limits.KindCertificate {
			cred = map[string]any{"kind": "certificate", "serial": c.Credential}
		} else if c.Credential != limits.SessionCredential {
			cred = map[string]any{"kind": "token", "id": c.Credential, "hint": nil, "description": nil}
			if h, ok := n.APITokens[c.Credential]; ok {
				cred["hint"], cred["description"] = h.Hint, h.Description
			}
		}
		creds = append(creds, map[string]any{"credential": cred, "requests": c.Requests, "cachedBytes": c.Cached, "uncachedBytes": c.Uncached})
	}
	budgetReps := make([]map[string]any, 0, len(budgets))
	for _, b := range budgets {
		budgetReps = append(budgetReps, s.budgetRep(ctx, l, n, b))
	}
	now := time.Now()
	from, _ := period.Window(now)
	return map[string]any{
		"subject": s.subjectRep(ctx, l, n, subj.Kind, subj.Ref), "period": map[string]any{"from": from.UTC(), "to": now.UTC()},
		"mode": l.Engine.Mode(),
		"totals": map[string]any{
			"requests": u.Requests, "refused": u.Refused, "cachedBytes": u.Cached, "uncachedBytes": u.Uncached,
			"upstreamRequests": u.Upstream, "limitedEvents": u.Limited, "wouldLimitEvents": u.WouldLimit,
		},
		"budgets": budgetReps, "history": hist, "repositories": repoRows, "credentials": creds,
	}, nil
}

// budgetKey is one budget key of a subject's detail: its place key, the rule that applies there now, the live estimate of its
// windowed figures and the end of an active block.
type budgetKey struct {
	key     string
	x       *limits.Index
	res     limits.Resolution
	used    limits.Figures
	blocked time.Time
}

// budgetKeys are the subject's budget keys of the last 24 hours in the scope (R-LIM-034): the places its usage rows recorded,
// each with the rule that applies there now from the index (limits.Index.ResolveAt), the live estimate of each windowed figure
// (one pipeline of reads per key) and its active block.
func (s *Server) budgetKeys(ctx context.Context, l LimitsServices, subj limits.Subject, scope usage.Scope) ([]budgetKey, error) {
	places, err := l.Usage.Places(ctx, subj.Kind, subj.Ref, scope)
	if err != nil || len(places) == 0 {
		return nil, err
	}
	_, _, x, err := s.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(places))
	for _, p := range places {
		keys = append(keys, p.Place)
	}
	blocks, err := l.Store.Blocks(ctx, true, keys, 1_000)
	if err != nil {
		return nil, err
	}
	out := make([]budgetKey, 0, len(places))
	for _, p := range places {
		b := budgetKey{key: p.Place, x: x, res: x.ResolveAt(subj, s.fullPlace(ctx, l, p.Place))}
		b.used, _ = l.Engine.Live(ctx, subj.String()+"@"+p.Place)
		for _, blk := range blocks {
			if blk.PlaceKey == p.Place && blk.Subject.Kind == subj.Kind && blk.Subject.Ref == subj.Ref && blk.Until.After(b.blocked) {
				b.blocked = blk.Until
			}
		}
		out = append(out, b)
	}
	sort.SliceStable(out, func(i, j int) bool { return placeOrder(out[i].key) < placeOrder(out[j].key) })
	return out, nil
}

// placeOrder puts the instance first, then the projects, then the repositories.
func placeOrder(key string) int {
	switch {
	case strings.HasPrefix(key, "project:"):
		return 1
	case strings.HasPrefix(key, "repository:"):
		return 2
	case strings.HasPrefix(key, limits.BastionPlaceKeyPrefix):
		return 3
	}
	return 0
}

// fullPlace reads a place key of the store into the place the index resolves at: a repository by its name, a project by its
// key.
func (s *Server) fullPlace(ctx context.Context, l LimitsServices, key string) limits.Place {
	p := placeOfKey(key)
	switch p.Kind {
	case limits.PlaceRepository:
		if l.Repos != nil {
			if repo, err := l.Repos.ByID(ctx, p.RepoID); err == nil {
				p.Repo, p.ProjectKey, p.ProjectID = repo.Name, repo.Name.Project, repo.ProjectID
			}
		}
	case limits.PlaceProject:
		p.ProjectKey = s.projectKeyOf(ctx, l, p.ProjectID)
	case limits.PlaceBastion:
		p.BastionName = s.bastionNameOf(ctx, l, p.BastionID)
	}
	return p
}

// budgetRep renders a budget key with every figure (R-LIM-034): a windowed figure its limit, the live estimate and its window;
// a rate its limit (and the burst of the request rate).
func (s *Server) budgetRep(ctx context.Context, l LimitsServices, n store.Names, b budgetKey) map[string]any {
	limit := func(f limits.Figure) any {
		if v := b.res.Figures[f]; v > 0 {
			return v
		}
		return nil
	}
	windowed := func(f limits.Figure, w int) map[string]any {
		return map[string]any{"limit": limit(f), "used": b.used[f], "windowSeconds": w}
	}
	var blocked any
	if !b.blocked.IsZero() {
		blocked = b.blocked.UTC()
	}
	return map[string]any{
		"place": s.placeName(ctx, l, b.key),
		"rule":  s.ruleRef(ctx, l, n, b.x, b.res.Rule),
		"figures": map[string]any{
			"requestsPerSecond":       map[string]any{"limit": limit(limits.RequestsPerSecond), "burst": limit(limits.RequestsBurst)},
			"requestsPerHour":         windowed(limits.RequestsPerHour, 3600),
			"cachedBytesPerSecond":    map[string]any{"limit": limit(limits.CachedBytesPerSecond)},
			"cachedBytesPerHour":      windowed(limits.CachedBytesPerHour, 3600),
			"uncachedBytesPerSecond":  map[string]any{"limit": limit(limits.UncachedBytesPerSecond)},
			"uncachedBytesPerHour":    windowed(limits.UncachedBytesPerHour, 3600),
			"upstreamRequestsPerHour": windowed(limits.UpstreamRequestsPerHour, 3600),
			"parallelTransfers":       map[string]any{"limit": limit(limits.ParallelTransfers), "used": b.used[limits.ParallelTransfers]},
			"bytesPerDay":             windowed(limits.BytesPerDay, 86400),
			"refusedPerHour":          windowed(limits.RefusedPerHour, 3600),
		},
		"blockedUntil": blocked,
	}
}

// GetUsageSubject implements GET /api/v1/usage/subjects/{kind}/{id}.
func (s *Server) GetUsageSubject(w http.ResponseWriter, r *http.Request, kind, id string, params gen.GetUsageSubjectParams) {
	s.subjectDetail(w, r, kind, id, periodOf(params.Period), usage.Scope{}, "")
}

// GetProjectUsageSubject implements GET /api/v1/projects/{projectKey}/usage/subjects/{kind}/{id}.
func (s *Server) GetProjectUsageSubject(w http.ResponseWriter, r *http.Request, projectKey, kind, id string, params gen.GetProjectUsageSubjectParams) {
	l, err := s.limitsServices()
	var scope usage.Scope
	if err == nil {
		scope, err = s.projectScope(r.Context(), l, projectKey, "")
	}
	reader := false
	if err == nil {
		reader, err = s.holds(r.Context(), string(authz.UsageRead))
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	owned := projectKey
	if reader {
		owned = ""
	}
	s.subjectDetail(w, r, kind, id, periodOf(params.Period), scope, owned)
}

func periodOf[T ~string](p *T) usage.Period {
	if p == nil {
		return usage.PeriodDay
	}
	return usage.Period(*p)
}

// subjectDetail answers one subject's detail in the scope. owned is the project of a caller who reads it as its Owner, without
// usage:read: it opens only what the project's usage list can show (ownerOpensSubject).
func (s *Server) subjectDetail(w http.ResponseWriter, r *http.Request, kind, id string, period usage.Period, scope usage.Scope, owned string) {
	ctx := r.Context()
	l, err := s.limitsServices()
	var subj limits.Subject
	if err == nil {
		raw, uerr := url.PathUnescape(id)
		if uerr != nil {
			raw = id
		}
		subj, err = s.subjectOfParam(ctx, l, kind, raw)
		if owned != "" {
			if errs.KindOf(err) == errs.NotFound {
				err = ownerUnlistedSubject()
			} else if err == nil {
				err = s.ownerOpensSubject(ctx, l, owned, subj)
			}
		}
	}
	var out map[string]any
	if err == nil {
		out, err = s.detail(ctx, l, subj, period, scope)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, out)
}

// parseRepoName reads <projectKey>/<repoKey>.
func parseRepoName(s string) (qname.Repo, bool) {
	r, err := qname.ParseRepo(s)
	return r, err == nil
}

func netipParse(s string) (netip.Addr, error) { return netip.ParseAddr(s) }

// GetMyUsage implements GET /api/v1/users/me/usage.
func (s *Server) GetMyUsage(w http.ResponseWriter, r *http.Request, params gen.GetMyUsageParams) {
	ctx := r.Context()
	l, err := s.limitsServices()
	var subj limits.Subject
	if err == nil {
		subj, err = s.mySubject(ctx, l)
	}
	var out map[string]any
	if err == nil {
		out, err = s.detail(ctx, l, subj, periodOf(params.Period), usage.Scope{})
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, out)
}
