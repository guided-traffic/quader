package v1

import (
	"context"
	"encoding/base64"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/catalogue"
	"github.com/guided-traffic/quader/internal/remotecuration/queue"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/vuln"
)

// The upstream catalogue's operations (remote-curation.md R-CUR-007 to R-CUR-009; work package R3 of docs/developer/remote-curation.md):
// the capabilities, a search, a level, a package by its exact name, and the vulnerability verdicts of versions not stored. Every
// operation needs read on the repository (R-CUR-005); the engine (internal/remotecuration/catalogue) reads the upstream through an
// upstream that stores nothing, and this file adds the repository's own state of every row at answer time (Quader's state is never
// cached): delivery, stored, queued, request.

// UpstreamCatalogueServices are the services of the catalogue's operations; a nil Engine answers them with 503.
type UpstreamCatalogueServices struct {
	Engine *catalogue.Engine
	// Decider decides delivery; nil delivers everything.
	Decider rc.Decider
	// Queue answers the rows that wait or run and counts them; nil has none.
	Queue *queue.Service
	// Requests answers the open request entries; nil has none (remotecuration.NoRequests).
	Requests rc.Requests
	// OpenRequests counts a repository's open request entries, at most a bound it names; nil counts none.
	OpenRequests func(ctx context.Context, repoID int64) (int, error)
	// Stored reads the versions the repository holds.
	Stored StoredVersions
	// Verdicts are the vulnerability verdicts of versions not stored; the zero value covers no format.
	Verdicts vuln.MissVerdicts
	// Withheld reads what the requests' examinations keep from a caller who may not decide (Q-CUR-283); nil withholds nothing.
	Withheld rc.WithheldReader
}

// StoredVersions reads which versions of a page's packages a repository holds (catalogue.Stored).
type StoredVersions interface {
	// Versions answers, per name, the versions the repository holds with their ids in package_version_listing.
	Versions(ctx context.Context, repoID int64, names []string) (map[string]map[string]int64, error)
}

// The codes of an answer's note, which the screen says in its language (R-UI-214, Q-CUR-280): guarded, the search guard kept the call
// from the upstream and the answer is what the repository holds; guardedPart, the same of a package whose version list the repository
// holds in part (formats/nuget.md Q-NUGET-42900); notAllowed, a package the caller is not shown (Q-CUR-14).
const (
	noteGuarded     = "guarded"
	noteGuardedPart = "guardedPart"
	noteNotAllowed  = "notAllowed"
)

// guardNote is the note of an answer the search guard kept from the upstream, else null.
func guardNote(guarded bool) any {
	if guarded {
		return noteGuarded
	}
	return nil
}

// packageNote is the note of a lookup's answer: guardNote's, guardedPart where the versions are a part of the list.
func packageNote(page catalogue.PackagePage) any {
	if page.Guarded && page.HeldPart {
		return noteGuardedPart
	}
	return guardNote(page.Guarded)
}

// catalogueCall is what every operation starts with: the decisions, read on the repository, the remote repository, the engine's target.
type catalogueCall struct {
	ctx     context.Context
	key     qname.Repo
	acc     *edge.Access
	repo    repository.Repository
	t       catalogue.Target
	manager bool
	// reads decides which names of the upstream the caller is told (queue_names.go).
	reads nameReads
	// rules are the repository's delivery rules, looked up once for the request (rulesOf, Q-CUR-110).
	rules rc.Rules
}

// catalogueSetup is what every operation starts with; listing is an operation that lists names (downloadReader).
func (s *Server) catalogueSetup(r *http.Request, projectKey, repoKey string, listing bool) (catalogueCall, error) {
	if s.o.UpstreamCatalogue.Engine == nil {
		return catalogueCall{}, unavailable("The upstream catalogue")
	}
	key := qname.Repo{Project: projectKey, Key: repoKey}
	ctx, acc, err := s.downloadAccess(r.Context(), key)
	if err != nil {
		return catalogueCall{}, err
	}
	if err := downloadReader(ctx, acc, key, listing); err != nil {
		return catalogueCall{}, err
	}
	svc, err := s.repositoryService()
	if err != nil {
		return catalogueCall{}, err
	}
	st, err := svc.Get(ctx, key)
	if err != nil {
		return catalogueCall{}, err
	}
	return s.catalogueCallOf(ctx, acc, key, st.Repository)
}

// catalogueCallOf is the call on a repository that is read: 422 not_applicable for a local or virtual one.
func (s *Server) catalogueCallOf(ctx context.Context, acc *edge.Access, key qname.Repo, repo repository.Repository) (catalogueCall, error) {
	rs, ok := repo.Remote()
	if !ok || repo.Class != repository.Remote {
		return catalogueCall{}, errs.E(errs.Unprocessable, errs.CodeNotApplicable,
			"Only a remote repository has an upstream catalogue; "+strconv.Quote(key.String())+" is a "+string(repo.Class)+" repository.")
	}
	id, err := parseRepositoryID(repo.ID)
	if err != nil {
		return catalogueCall{}, err
	}
	reads, err := readsOf(ctx, acc, key, repo.Format)
	if err != nil {
		return catalogueCall{}, err
	}
	rules, err := rulesOf(ctx, s.o.UpstreamCatalogue.Decider, id)
	if err != nil {
		return catalogueCall{}, err
	}
	return catalogueCall{
		ctx: ctx, key: key, acc: acc, repo: repo, manager: manages(ctx, acc, key), reads: reads, rules: rules,
		t: catalogue.Target{RepoID: id, Repo: key.String(), Format: repo.Format, Upstream: rs.URL, Evidence: repo.UpstreamEvidence(), Person: callerID(ctx)},
	}, nil
}

// GetUpstreamCatalogue implements GET …/upstream (R-CUR-009).
func (s *Server) GetUpstreamCatalogue(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey string) {
	c, err := s.catalogueSetup(r, projectKey, repoKey, false)
	var caps discover.CatalogueCaps
	if err == nil {
		caps, err = s.catalogueCaps(c)
	}
	var counts queue.Counts
	if err == nil && s.o.UpstreamCatalogue.Queue != nil {
		counts, err = catalogueCounts(c, s.o.UpstreamCatalogue.Queue.Reader())
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.getUpstreamCatalogue"))
		return
	}
	var open any
	if c.manager {
		n, err := s.openRequests(c)
		if err != nil {
			httpserver.Problem(w, r, errs.Wrap(err, "api.getUpstreamCatalogue"))
			return
		}
		open = n
	}
	set := c.repo.Delivery()
	writeJSON(w, r, http.StatusOK, map[string]any{
		"search": caps.Search, "searchWindow": nullInt(caps.SearchWindow), "searchHint": nullString(string(caps.SearchHint)),
		"guide": nullString(string(caps.Guide)), "sites": siteSearches(caps.Sites),
		"levels": listOf(caps.Levels), "levelsReason": nullString(caps.LevelsReason),
		"sizes": caps.Sizes, "hosts": listOf(caps.Hosts), "mode": set.Mode(), "rules": set.Len(), "openRequests": open,
		"queue":       map[string]int64{"waiting": counts.Waiting, "running": counts.Running, "failed": counts.Failed, "done": counts.Done},
		"maySetRules": c.manager,
	})
}

// catalogueCounts are the queue's counts as the list of the queue counts them for the caller.
func catalogueCounts(c catalogueCall, r queue.Reader) (queue.Counts, error) {
	f := queue.Filter{RepoID: c.t.RepoID, HideOrigin: hiddenOrigin(c.manager)}
	var err error
	if f.Shown, _, err = shownOf(c.ctx, r, c.t.RepoID, c.reads, c.manager); err != nil {
		return queue.Counts{}, err
	}
	return r.StateCounts(c.ctx, f)
}

// siteSearches are the searches of the provider's site as the API answers them (R-CUR-029): a parameter the site takes, else null.
func siteSearches(sites []discover.SiteSearch) []map[string]any {
	out := make([]map[string]any, 0, len(sites))
	for _, s := range sites {
		out = append(out, map[string]any{"kind": s.Kind, "url": s.URL, "query": nullString(s.Query)})
	}
	return out
}

// noCatalogueLevels is the reason a remote of a format without package names lists no levels (Q-REPO-545).
const noCatalogueLevels = "The format has no package names: the remote fetches files by their paths and has no catalogue."

// catalogueCaps are the capabilities of the repository's upstream catalogue (R-CUR-007). A remote of a format without package names
// has no catalogue (repositories-and-proxy.md Q-REPO-545): it searches nothing and lists no levels, and its upstream is not asked, so
// that the tab Upstream reads its delivery mode and its rules as every remote's does (api-and-ui.md Q-UI-2012, Q-UI-2014).
func (s *Server) catalogueCaps(c catalogueCall) (discover.CatalogueCaps, error) {
	if noPackageNames(c.repo.Format) {
		return discover.CatalogueCaps{Search: discover.SearchNone, LevelsReason: noCatalogueLevels, Sizes: "unknown"}, nil
	}
	return s.o.UpstreamCatalogue.Engine.Caps(c.ctx, c.t)
}

// openRequests counts the repository's open request entries (R-CUR-015).
func (s *Server) openRequests(c catalogueCall) (int, error) {
	if s.o.UpstreamCatalogue.OpenRequests == nil {
		return 0, nil
	}
	return s.o.UpstreamCatalogue.OpenRequests(c.ctx, c.t.RepoID)
}

// SearchUpstreamCatalogue implements GET …/upstream/search (R-CUR-007, R-CUR-009).
func (s *Server) SearchUpstreamCatalogue(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey string, p gen.SearchUpstreamCatalogueParams) {
	c, err := s.catalogueSetup(r, projectKey, repoKey, true)
	q := discover.SearchQuery{Text: p.Q, Limit: intOr(p.Limit, 0)}
	if p.NamesOnly != nil {
		q.NamesOnly = *p.NamesOnly
	}
	if err == nil && p.Level != nil {
		q.Level, err = parseLevelParam(*p.Level, "level")
	}
	if err == nil {
		q.Cursor, err = parseCatalogueCursor(p.Cursor)
	}
	var page catalogue.SearchPage
	if err == nil {
		page, err = s.o.UpstreamCatalogue.Engine.Search(c.ctx, c.t, q)
	}
	var hits []map[string]any
	var withheld int
	if err == nil {
		hits, withheld, err = s.hitRows(c, page.Hits)
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.searchUpstreamCatalogue"))
		return
	}
	out := map[string]any{
		"hits": hits, "total": toldTotal(c, page.Total), "nextCursor": catalogueCursor(page.Cursor, page.Done), "done": page.Done,
		"truncated": page.Truncated, "note": guardNote(page.Guarded), "withheld": nil,
	}
	withholding(out, c, withheld)
	writeJSON(w, r, http.StatusOK, out)
}

// ListUpstreamLevel implements GET …/upstream/levels (R-CUR-007, R-CUR-009).
func (s *Server) ListUpstreamLevel(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey string, p gen.ListUpstreamLevelParams) {
	c, err := s.catalogueSetup(r, projectKey, repoKey, true)
	rq := discover.LevelRequest{Limit: intOr(p.Limit, 0)}
	if err == nil && p.Level != nil {
		rq.Level, err = parseLevelParam(*p.Level, "level")
	}
	if err == nil {
		rq.Cursor, err = parseCatalogueCursor(p.Cursor)
	}
	var page catalogue.LevelPage
	if err == nil {
		page, err = s.o.UpstreamCatalogue.Engine.Children(c.ctx, c.t, rq)
	}
	var pkgs []map[string]any
	var withheld int
	if err == nil {
		pkgs, withheld, err = s.hitRows(c, page.Packages)
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.listUpstreamLevel"))
		return
	}
	out := map[string]any{
		"levels": listOf(page.Levels), "unread": listOf(page.Unread), "packages": pkgs, "total": toldTotal(c, page.Total), "nextCursor": catalogueCursor(page.Cursor, page.Done),
		"done": page.Done, "note": guardNote(page.Guarded), "withheld": nil, "unknown": s.unknownLevel(c, page.Unknown),
	}
	withholding(out, c, withheld)
	writeJSON(w, r, http.StatusOK, out)
}

// unknownLevel is the answer's `unknown` (Q-CUR-165): nil for a level the upstream has or does not tell apart, else why it lists
// nothing with the name a person knows the upstream by, as far as the caller may read it (catalogueUpstream).
func (s *Server) unknownLevel(c catalogueCall, u *discover.UnknownLevel) any {
	if u == nil {
		return nil
	}
	return map[string]any{
		"upstream": s.catalogueUpstream(c), "rule": nullString(string(u.Rule)),
		"forbidden": nullString(u.Forbidden), "suggestion": nullString(u.Suggestion),
	}
}

// catalogueUpstream is the name the tab Upstream says of the repository's upstream, by the line of a failure's address (remote-curation.md
// Q-CUR-325, Q-CUR-332): the preset's display name ("Docker Hub") to every reader; the host of an upstream that is no preset to a holder
// of manage or the system role admin and to whom may read the repository's configuration (repositories:read-config, the Owner of its
// project); nil to another reader, whom the screen tells "the upstream". A decision that fails withholds the host.
func (s *Server) catalogueUpstream(c catalogueCall) any {
	if name := presetName(c.repo.Format, c.t.Upstream); name != "" {
		return name
	}
	if !c.manager && !s.readsAddresses(c.ctx, c.key.Project) {
		return nil
	}
	return upstreamName(c.repo.Format, c.t.Upstream)
}

// versionFailed is a failed download of a version, or a failed read of a level's index (Q-CUR-9860), as its row answers it (Q-CUR-306):
// the row, when it failed, and its failure in the queue's list form, drawn by the queue's line for the caller (R-CUR-036, Q-CUR-325,
// Q-CUR-331), so that the version's row says the sentence the tab Downloads says of it.
func (s *Server) versionFailed(c catalogueCall, f rc.FailedDownload) map[string]any {
	t := downloadTarget{Key: c.key, Format: c.repo.Format, Upstream: c.t.Upstream}
	upstream := c.manager || (f.StartedBy != "" && f.StartedBy == callerID(c.ctx))
	return map[string]any{"id": f.ID, "at": f.At.UTC(), "failure": failureView(&f.Failure, s.failureReader(c.ctx, t, upstream), false)}
}

// upstreamName is the display name of the format's preset whose URL the repository has ("Docker Hub"), else the host of its URL.
func upstreamName(format, upstream string) string {
	if name := presetName(format, upstream); name != "" {
		return name
	}
	if u, err := url.Parse(upstream); err == nil && u.Host != "" {
		return u.Host
	}
	return upstream
}

// presetName is the display name of the format's preset whose URL the repository has ("Docker Hub"); "" for an upstream that is no
// preset.
func presetName(format, upstream string) string {
	if e, ok := catalog.Default().Lookup(format); ok {
		if p, ok := e.PresetFor(upstream); ok {
			return p.DisplayName
		}
	}
	return ""
}

// toldTotal is the upstream's count of a page's packages; null to a caller who does not read the whole repository, whom it would tell how
// many packages it may not read match (Q-CUR-343).
func toldTotal(c catalogueCall, total int) any {
	if !c.reads.all() {
		return nil
	}
	return nullTotal(total)
}

// withholding adds the count of the hits a reader does not see (Q-CUR-14); the screen says it in its language.
func withholding(out map[string]any, c catalogueCall, withheld int) {
	if c.manager || c.repo.Delivery().Mode() != rc.OnlyAllowed {
		return
	}
	out["withheld"] = withheld
}

// hidden is the one rule of what the catalogue does not show a caller (R-CUR-009, Q-CUR-14, Q-CUR-280): in mode onlyAllowed, to a
// caller who may not set rules, a package the rules do not deliver, whether a search's or a level's hit or a lookup by its exact name.
// It answers the package's decision as well.
func (c catalogueCall) hidden(name string) (rc.Decision, bool) {
	d := c.rules.Package(name)
	return d, !c.manager && c.repo.Delivery().Mode() == rc.OnlyAllowed && !d.Delivered
}

// GetUpstreamPackage implements GET …/upstream/package (R-CUR-007, R-CUR-009).
func (s *Server) GetUpstreamPackage(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey string, p gen.GetUpstreamPackageParams) {
	c, err := s.catalogueSetup(r, projectKey, repoKey, false)
	// A screen's read of the lookup it shows again is no person's lookup (formats/ollama.md Q-OLL-75).
	rq := discover.VersionsRequest{Limit: intOr(p.Limit, 0), Lookup: p.Refresh == nil || !*p.Refresh}
	if p.Filter != nil {
		rq.Filter = *p.Filter
	}
	if err == nil {
		rq.Cursor, err = parseCatalogueCursor(p.Cursor)
	}
	var out map[string]any
	if err == nil {
		out, err = s.upstreamPackage(c, p.Name, rq)
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.getUpstreamPackage"))
		return
	}
	writeJSON(w, r, http.StatusOK, out)
}

// upstreamPackage answers a lookup by exact name (R-CUR-009). What the search and the levels do not show the caller, its lookup does not
// either: answered without asking the upstream, the same whether the upstream has the package or not (Q-CUR-280).
// A name the caller does not read is answered as one the upstream does not have, before the upstream is asked (Q-CUR-343).
// The text is read as the format reads a lookup (R-CUR-029, Q-CUR-286): what is hidden is decided of the name it holds, and again of the
// name the upstream's answer stores the package by where that is another (an Ansible role's role/<id> for its <owner>.<name>, Q-CUR-293):
// a package the rules do not deliver under that name is answered as hidden under the name typed, which tells nothing of the answer.
func (s *Server) upstreamPackage(c catalogueCall, text string, rq discover.VersionsRequest) (map[string]any, error) {
	typed, err := s.o.UpstreamCatalogue.Engine.Read(c.t, text)
	if err != nil {
		return nil, err
	}
	if !c.reads.name(c.ctx, typed.Name) {
		return nil, catalogue.NotFound(c.t, typed.Name)
	}
	if d, hide := c.hidden(typed.Name); hide {
		return s.hiddenPackage(c, typed.Name, d)
	}
	page, err := s.o.UpstreamCatalogue.Engine.Package(c.ctx, c.t, text, rq)
	if err != nil {
		return nil, s.withFailedIndexes(c, page.FailedIndexes, err)
	}
	if page.Name != typed.Name {
		if !c.reads.name(c.ctx, page.Name) {
			return nil, catalogue.NotFound(c.t, typed.Name)
		}
		if d, hide := c.hidden(page.Name); hide {
			return s.hiddenPackage(c, typed.Name, d)
		}
	}
	return s.packageRow(c, page)
}

// withFailedIndexes adds to a catalogue_not_indexed the levels the lookup passed over (remote-curation.md Q-CUR-9860), each as the queue
// answers its failed row to the caller: the level as a read of the index takes it, when a start reads it again (retryAt), and the
// failure.
func (s *Server) withFailedIndexes(c catalogueCall, failed []rc.FailedIndex, err error) error {
	e, ok := errs.As(err)
	if !ok || len(failed) == 0 {
		return err
	}
	rows := make([]map[string]any, len(failed))
	for i, f := range failed {
		rows[i] = s.versionFailed(c, f.FailedDownload)
		rows[i]["level"], rows[i]["retryAt"] = f.Level, f.RetryAt.UTC()
	}
	errs.WithExtension("failedIndexes", rows)(e)
	return err
}

// verdictsRefused refuses a request that names no package, or not 1 to 50 versions.
func verdictsRefused(in gen.UpstreamVulnerabilitiesRequest) error {
	switch {
	case in.Name == "":
		return errs.RefusedField(errs.Required("/name", "The body names a package and 1 to 50 versions."))
	case len(in.Versions) == 0 || len(in.Versions) > maxVerdictVersions:
		return errs.RefusedField(errs.Between("/versions", 1, maxVerdictVersions, errs.UnitEntries).Saying("The body names a package and 1 to 50 versions."))
	}
	return nil
}

// maxVerdictVersions is how many versions one evaluation names.
const maxVerdictVersions = 50

// EvaluateUpstreamVulnerabilities implements POST …/upstream/vulnerabilities (R-CUR-009).
func (s *Server) EvaluateUpstreamVulnerabilities(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey string) {
	c, err := s.catalogueSetup(r, projectKey, repoKey, false)
	var in gen.UpstreamVulnerabilitiesRequest
	if err == nil {
		var body []byte
		if body, err = ReadBody(w, r, MediaJSON, s.bodyLimit()); err == nil {
			err = StrictUnmarshal(body, &in)
		}
	}
	if err == nil {
		err = verdictsRefused(in)
	}
	var out map[string]any
	if err == nil {
		out, err = s.verdicts(c, in.Name, in.Versions)
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.evaluateUpstreamVulnerabilities"))
		return
	}
	writeJSON(w, r, http.StatusOK, out)
}

// verdicts are the vulnerability verdicts of versions of a package. A name the caller does not read answers as its lookup does, and a
// package the caller is not shown (hidden), whose lookup names no version, answers 404 as well.
func (s *Server) verdicts(c catalogueCall, name string, versions []string) (map[string]any, error) {
	name = canonicalName(c.repo.Format, name)
	if !c.reads.name(c.ctx, name) {
		return nil, catalogue.NotFound(c.t, name)
	}
	if _, hide := c.hidden(name); hide {
		return nil, errs.E(errs.NotFound, errs.CodeCatalogueNotFound, "The package "+name+" is not allowed in "+c.t.Repo+", so its versions are not shown.")
	}
	canon := make([]string, 0, len(versions))
	for _, v := range versions {
		cv, ok := catalog.Default().CanonicalVersion(c.repo.Format, v)
		if !ok {
			return nil, errs.E(errs.Invalid, errs.CodeInvalidVersion, "The version "+strconv.Quote(v)+" is not one the format reads.")
		}
		canon = append(canon, cv)
	}
	stored, err := s.storedOf(c, []string{name})
	if err != nil {
		return nil, err
	}
	held := heldVersions(c.repo.Format, stored[name])
	var missing []string
	for _, v := range canon {
		if _, ok := held[v]; !ok {
			missing = append(missing, v)
		}
	}
	vs := s.o.UpstreamCatalogue.Verdicts
	got, covered, err := vs.Verdicts(c.ctx, qname.Repo{Project: c.repo.Name.Project, Key: c.repo.Name.Key}, c.repo.Format, name, missing)
	if err != nil {
		return nil, err
	}
	byVersion := map[string]vuln.Block{}
	for _, g := range got {
		byVersion[g.Version] = g.Block
	}
	rows := make([]map[string]any, 0, len(canon))
	for _, v := range canon {
		row := map[string]any{"version": v, "stored": false, "verdict": "none", "reason": nil, "advisoryId": nil, "enforced": false}
		_, isHeld := held[v]
		switch b, ok := byVersion[v]; {
		case isHeld:
			row["stored"], row["verdict"] = true, "stored"
		case !covered:
			row["verdict"] = "notCovered"
		case ok && b.Active():
			row["verdict"], row["reason"], row["advisoryId"], row["enforced"] = "blocked", string(b.Reason), nullString(b.AdvisoryID), b.Enforced
		}
		rows = append(rows, row)
	}
	return map[string]any{"notCovered": !covered, "versions": rows}, nil
}

// hitRows adds the repository's state to the hits of a page. A hit whose name the caller does not read is left out without a word
// (Q-CUR-343); in the mode onlyAllowed a caller who may not set rules is answered only the delivered ones of the others, and the count of
// those the rules hold back.
func (s *Server) hitRows(c catalogueCall, hits []discover.Hit) ([]map[string]any, int, error) {
	if !c.reads.all() {
		hits = slices.DeleteFunc(slices.Clone(hits), func(h discover.Hit) bool { return !c.reads.name(c.ctx, h.Name) })
	}
	names := make([]string, 0, len(hits))
	for _, h := range hits {
		names = append(names, h.Name)
	}
	stored, err := s.storedOf(c, names)
	if err != nil {
		return nil, 0, err
	}
	opened, err := s.requestsOf(c, names)
	if err != nil {
		return nil, 0, err
	}
	out := make([]map[string]any, 0, len(hits))
	withheld := 0
	for _, h := range hits {
		d, hide := c.hidden(h.Name)
		if hide {
			withheld++
			continue
		}
		st := "none"
		if len(stored[h.Name]) > 0 {
			st = "partial"
		}
		row := map[string]any{
			"name": h.Name, "description": h.Description, "latest": nullString(h.Latest), "updated": nullTimeValue(h.Updated),
			"flags": listOf(h.Flags), "delivery": toDeliveryDecision(d, c.repo.Delivery().Mode()), "stored": st,
			"request": requestRow(opened[h.Name]),
		}
		popularity(row, h.Popularity)
		switchFacts(c, row, h.Name)
		out = append(out, row)
	}
	return out, withheld, nil
}

// popularity adds what the upstream tells beside a package, each member only where it tells it (R-ANS-047, Q-ANS-129): its tags, its
// downloads at the upstream (named apart from Quader's own count) and its signed state.
func popularity(row map[string]any, p discover.Popularity) {
	if len(p.Keywords) > 0 {
		row["keywords"] = p.Keywords
	}
	if p.Downloads != nil {
		row["downloads"] = *p.Downloads
	}
	if p.Signed != nil {
		row["signed"] = *p.Signed
	}
}

// switchFacts adds what the package's switch shows and asks to the row of a package, for whoever may set rules (R-CUR-024): the
// package level's decision, what it inherits, and the counts of its version rules, from the replica's rule set.
func switchFacts(c catalogueCall, row map[string]any, name string) {
	if !c.manager {
		return
	}
	set := c.repo.Delivery()
	mode := set.Mode()
	allow, block := set.VersionRuleCounts(name)
	row["level"] = toDeliveryDecision(set.Level(name), mode)
	row["inherited"] = toDeliveryDecision(set.LevelInherited(name), mode)
	row["versionRules"] = map[string]int{"allow": allow, "block": block}
}

// mayDownload reports whether the caller may read the files of the package, the read an ask for it is decided on (readsSubject, Q-CUR-46530).
func mayDownload(c catalogueCall, name string) bool {
	return c.acc != nil && c.acc.MayRead(c.ctx, versionRead(c.key, name, ""))
}

// hiddenPackage is the answer of a package the caller is not shown (Q-CUR-280): its name, the repository's own state of it (the
// decision, what is stored, the open request entry) and no word of the upstream's, so the person can still ask for it (R-CUR-015).
func (s *Server) hiddenPackage(c catalogueCall, name string, d rc.Decision) (map[string]any, error) {
	name = canonicalName(c.repo.Format, name)
	stored, err := s.storedOf(c, []string{name})
	if err != nil {
		return nil, err
	}
	opened, err := s.requestsOf(c, []string{name})
	if err != nil {
		return nil, err
	}
	st := "none"
	if len(stored[name]) > 0 {
		st = "partial"
	}
	return map[string]any{
		"name": name, "description": "", "tags": map[string]string{}, "delivery": toDeliveryDecision(d, c.repo.Delivery().Mode()),
		"displayName": nil, "stored": st, "request": requestRow(opened[name]), "versions": []map[string]any{}, "total": nil, "nextCursor": nil, "done": true, "partial": false,
		"commitTags": 0, "about": nil, "readme": false, "note": noteNotAllowed, "askedVersion": nil,
		"mayDownload": mayDownload(c, name),
	}, nil
}

// packageRow is a package with the repository's state of it and of every version of the page; a package the search guard kept from the
// upstream carries the note guarded or guardedPart (packageNote, Q-CUR-280).
func (s *Server) packageRow(c catalogueCall, page catalogue.PackagePage) (map[string]any, error) {
	info := page.PackageInfo
	name := info.Name
	stored, err := s.storedOf(c, []string{name})
	if err != nil {
		return nil, err
	}
	versions := make([]string, 0, len(info.Versions))
	for _, v := range info.Versions {
		versions = append(versions, v.Version)
	}
	repoID := strconv.FormatInt(c.t.RepoID, 10)
	queued, failed := map[string]rc.QueuedDownload{}, map[string]rc.FailedDownload{}
	if q := s.o.UpstreamCatalogue.Queue; q != nil {
		if queued, err = q.Active(c.ctx, repoID, name, versions); err != nil {
			return nil, err
		}
		if failed, err = q.Failed(c.ctx, repoID, name, versions); err != nil {
			return nil, err
		}
	}
	for v, d := range queued {
		if !c.manager && d.Origin == rc.OriginRequest {
			delete(queued, v) // a request's examination is the deciders' (Q-CUR-283)
		}
	}
	requests := s.o.UpstreamCatalogue.Requests
	if requests == nil {
		requests = rc.NoRequests{}
	}
	open, err := requests.Open(c.ctx, repoID, name, versions)
	if err != nil {
		return nil, err
	}
	mode := c.repo.Delivery().Mode()
	held := heldVersions(c.repo.Format, stored[name])
	states, err := s.upstreamMalware(c, info.Versions, held)
	if err != nil {
		return nil, err
	}
	rows := make([]map[string]any, 0, len(info.Versions))
	for i, v := range info.Versions {
		st := "none"
		if _, ok := held[v.Version]; ok {
			st = "whole"
		}
		row := map[string]any{
			"version": v.Version, "published": nullTimeValue(v.Published), "size": nullInt64(v.Size), "unpackedSize": nullInt64(v.UnpackedSize),
			"flags": listOf(v.Flags), "platforms": listOf(v.Platforms), "digest": nullString(v.Digest),
			"delivery": toDeliveryDecision(c.rules.Decide(name, v.Version), mode), "stored": st,
			"queued": queuedRow(queued, v.Version), "request": requestRow(openOf(open, v.Version)),
		}
		if f, ok := failed[v.Version]; ok && st == "none" && row["queued"] == nil && (c.manager || f.Origin != rc.OriginRequest) {
			row["failed"] = s.versionFailed(c, f)
		}
		modelFacts(row, v)
		if c.manager {
			row["inherited"] = toDeliveryDecision(c.repo.Delivery().Inherited(name, v.Version), mode)
		}
		if states[i] != nil {
			row["malware"] = states[i]
		}
		rows = append(rows, row)
	}
	pst := "none"
	if len(stored[name]) > 0 {
		pst = "partial"
	}
	tags := info.Tags
	if tags == nil {
		tags = map[string]string{}
	}
	out := map[string]any{
		"name": name, "displayName": nullString(info.DisplayName), "description": info.Description, "tags": tags,
		"delivery": toDeliveryDecision(c.rules.Package(name), mode), "stored": pst,
		"request": requestRow(openOf(open, "")), "versions": rows, "total": nullTotal(info.Total),
		"nextCursor": catalogueCursor(info.Cursor, info.Done), "done": info.Done, "partial": info.Partial,
		"commitTags": info.CommitTags,
		// The newest version's facts and whether the screen asks for the README (R-CUR-028): the facts are every reader's, the README
		// the wiki's (R-AUTHZ-034).
		"about":        aboutRow(info.About),
		"readme":       info.Found && s.o.UpstreamCatalogue.Engine.ServesReadme(c.repo.Format) && mayReadUpstreamWiki(c, name),
		"note":         packageNote(page),
		"askedVersion": nullString(page.Asked),
		"mayDownload":  mayDownload(c, name),
	}
	popularity(out, info.Popularity)
	switchFacts(c, out, name)
	return out, nil
}

// modelFacts adds what only some upstreams tell of a version, each absent where it is not told: the rounded size, the builds, a model's
// context window and inputs (formats/ollama.md Q-OLL-73), and why the repository takes no such version (Q-OLL-72).
func modelFacts(row map[string]any, v discover.VersionFacts) {
	if v.SizeApprox > 0 && v.Size == 0 {
		row["sizeApprox"] = v.SizeApprox
	}
	if len(v.Builds) > 0 {
		builds := make([]map[string]any, len(v.Builds))
		for i, b := range v.Builds {
			builds[i] = map[string]any{}
			if b.Format != "" {
				builds[i]["format"] = b.Format
			}
			if b.Size > 0 {
				builds[i]["size"] = b.Size
			}
		}
		row["builds"] = builds
	}
	if v.ContextWindow != "" {
		row["contextWindow"] = v.ContextWindow
	}
	if len(v.Inputs) > 0 {
		row["inputs"] = v.Inputs
	}
	if v.Refused != "" {
		row["refused"] = v.Refused
	}
}

// upstreamMalware reads the malware state of the page's stored versions (R-MAL-039), in the page's order; nil for a version the
// repository does not hold.
func (s *Server) upstreamMalware(c catalogueCall, versions []discover.VersionFacts, held map[string]int64) ([]*gen.MalwareSummary, error) {
	units := make([]malwareUnit, len(versions))
	for i, v := range versions {
		units[i] = malwareUnit{id: held[v.Version], repo: c.repo.Name}
	}
	return s.malwareSummaries(c.ctx, units)
}

// storedOf reads the versions the repository stores of the names. To a caller who may not decide, a version a request's examination
// withholds is not stored (Q-CUR-283): the row, its malware state and its verdict read as for a version the repository lacks.
func (s *Server) storedOf(c catalogueCall, names []string) (map[string]map[string]int64, error) {
	if s.o.UpstreamCatalogue.Stored == nil {
		return map[string]map[string]int64{}, nil
	}
	stored, err := s.o.UpstreamCatalogue.Stored.Versions(c.ctx, c.t.RepoID, names)
	if err != nil || c.manager || s.o.UpstreamCatalogue.Withheld == nil {
		return stored, err
	}
	all, err := s.o.UpstreamCatalogue.Withheld(c.ctx, []int64{c.t.RepoID})
	if err != nil {
		return nil, err
	}
	w := all[c.t.RepoID]
	for name, versions := range stored {
		for v := range versions {
			if w.Version(name, v) {
				delete(versions, v)
			}
		}
	}
	return stored, nil
}

// heldVersions keys the versions a repository holds of one package by the text it stores and by the canonical form, the one the
// catalogue names a version by (Q-CUR-92810). A stored text stands for itself. Where several stored texts fold to one form and none of them is
// written in that form, the first in byte order has it. A text that is no version of the format keeps its own key alone.
func heldVersions(format string, stored map[string]int64) map[string]int64 {
	held := make(map[string]int64, len(stored))
	for _, v := range slices.Sorted(maps.Keys(stored)) {
		cv, ok := catalog.Default().CanonicalVersion(format, v)
		if _, taken := held[cv]; ok && !taken {
			held[cv] = stored[v]
		}
	}
	maps.Copy(held, stored)
	return held
}

// requestsOf reads the open package-level request entry of each name.
func (s *Server) requestsOf(c catalogueCall, names []string) (map[string]*rc.OpenRequest, error) {
	out := map[string]*rc.OpenRequest{}
	requests := s.o.UpstreamCatalogue.Requests
	if requests == nil {
		return out, nil
	}
	repoID := strconv.FormatInt(c.t.RepoID, 10)
	for _, n := range names {
		open, err := requests.Open(c.ctx, repoID, n, nil)
		if err != nil {
			return nil, err
		}
		out[n] = openOf(open, "")
	}
	return out, nil
}

func openOf(m map[string]rc.OpenRequest, version string) *rc.OpenRequest {
	if r, ok := m[version]; ok {
		return &r
	}
	return nil
}

func requestRow(r *rc.OpenRequest) any {
	if r == nil {
		return nil
	}
	return map[string]any{"id": r.ID, "askers": r.Askers, "refusals": r.Refusals}
}

func queuedRow(m map[string]rc.QueuedDownload, version string) any {
	q, ok := m[version]
	if !ok {
		return nil
	}
	var next any
	if !q.NextAttemptAt.IsZero() {
		next = q.NextAttemptAt.UTC()
	}
	return map[string]any{"id": q.ID, "state": q.State, "origin": q.Origin, "attempts": q.Attempts, "maxAttempts": q.MaxAttempts, "nextAttemptAt": next}
}

// canonicalName folds a name by the format's rule; a name the rule refuses stays as given.
func canonicalName(format, name string) string {
	if n, ok := catalog.Default().NormalizeName(format, name); ok {
		return n
	}
	return name
}

// parseLevelParam reads a level as the API spells it; pointer names the parameter or the member that carries it.
func parseLevelParam(s, pointer string) (discover.LevelRef, error) {
	l, err := discover.ParseLevel(s)
	if err != nil {
		return discover.LevelRef{}, errs.E(errs.Invalid, errs.CodeValidation, "A level is its path joined by /, each part URL-encoded and not empty.",
			errs.WithFields(errs.InvalidValue(pointer, errs.ReasonPath, "a level path")))
	}
	return l, nil
}

// parseCatalogueCursor reads a nextCursor: the format's cursor, base64url-encoded.
func parseCatalogueCursor(p *string) (discover.Cursor, error) {
	if p == nil || *p == "" {
		return nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(*p)
	if err != nil || len(raw) > discover.MaxCursorBytes {
		return nil, errs.E(errs.Invalid, errs.CodeValidation, "The cursor is not one this call answered.",
			errs.WithFields(errs.InvalidValue("cursor", errs.ReasonSyntax, "a nextCursor")))
	}
	return raw, nil
}

// catalogueCursor is the nextCursor of a page: null on the last.
func catalogueCursor(c discover.Cursor, done bool) any {
	if done || len(c) == 0 {
		return nil
	}
	return base64.RawURLEncoding.EncodeToString(c)
}

func intOr(p *int, d int) int {
	if p == nil {
		return d
	}
	return *p
}

func nullInt64(n int64) any {
	if n <= 0 {
		return nil
	}
	return n
}

func nullTotal(n int) any {
	if n < 0 {
		return nil
	}
	return n
}

func nullTimeValue(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t.UTC()
}

// listOf is a list member that is never null.
func listOf[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
