package v1

import (
	"net/http"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/packages/readme"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/internal/repository"
)

// The README of a package of the upstream, read through and not stored (remote-curation.md R-CUR-028), and the facts of its newest
// version on the package's answer. The facts are no wiki content and every reader of the tab gets them; the README is (R-AUTHZ-034), so
// the handler asks the wiki of the repository for the package before the engine sends anything, and a caller who may not read it gets
// the 404 of a package without a README, as the README of a stored version answers (R-API-029). The operation is authenticated and
// not public, so it carries no x-quader-part (which marks the public GETs whose check runs before the handler, Q-API-260): the check
// is this handler's.

// mayReadUpstreamWiki is the wiki question for a package of the repository's upstream: the question form, nothing audited.
func mayReadUpstreamWiki(c catalogueCall, name string) bool {
	if c.acc == nil {
		return false
	}
	return c.acc.D.WikiReadableOn(c.acc.Index(), c.acc.Subject, authz.Coordinate{
		Repository: c.repo.Name, Class: repository.Remote, Kind: authz.KindMetadata, Package: canonicalName(c.repo.Format, name),
		Actions: []authz.Action{authz.Read},
	})
}

// readmeShown answers 404 for a package without a README and for one whose README the caller is not told of, whatever the upstream holds:
// it does not read the package's wiki, which reading its name is part of, or the package is not shown to it (Q-CUR-280). The name is
// decided as the engine asks for it, without the blanks around it.
func (s *Server) readmeShown(c catalogueCall, name string) error {
	name = strings.TrimSpace(name)
	if mayReadUpstreamWiki(c, name) {
		if _, hide := s.hidden(c, name); !hide {
			return nil
		}
	}
	return errs.E(errs.NotFound, errs.CodeNotFound, "The package has no README.")
}

// GetUpstreamReadme implements GET …/upstream/readme (R-CUR-028).
func (s *Server) GetUpstreamReadme(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey string, p gen.GetUpstreamReadmeParams) {
	c, err := s.catalogueSetup(r, projectKey, repoKey, false)
	var ps PackageServices
	if err == nil {
		ps, err = s.packageServices()
	}
	if err == nil && ps.Readme == nil {
		err = unavailable("The README renderer")
	}
	if err == nil {
		err = s.readmeShown(c, p.Name)
	}
	// While the upstream's rate limit holds the repository's queue (R-CUR-011), the README waits for it as the downloads do, and says so;
	// the package and its versions are another call and show.
	var until time.Time
	if err == nil {
		until, err = s.upstreamLimitHolds(c)
	}
	if err == nil && !until.IsZero() {
		w.Header().Set("Cache-Control", "no-store")
		version := ""
		if p.Version != nil {
			version = *p.Version
		}
		at := until.UTC()
		writeJSON(w, r, http.StatusOK, gen.UpstreamReadme{Version: version, State: gen.UpstreamReadmeLimited, Until: &at})
		return
	}
	var rd discover.Readme
	if err == nil {
		version := ""
		if p.Version != nil {
			version = *p.Version
		}
		rd, err = s.o.UpstreamCatalogue.Engine.Readme(c.ctx, c.t, p.Name, version)
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.getUpstreamReadme"))
		return
	}
	out := gen.UpstreamReadme{Version: rd.Version, State: gen.UpstreamReadmeNone}
	switch {
	case rd.Unreachable != "":
		host := rd.Unreachable
		out.State, out.Host = gen.UpstreamReadmeUnreachable, &host
	case rd.Found:
		out.State, out.Readme = gen.UpstreamReadmeAvailable, upstreamReadmeBody(ps.Readme, rd)
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, r, http.StatusOK, out)
}

// upstreamReadmeBody renders an upstream's README: the HTML an upstream rendered (the Galaxy's docs-blob, a role's readme_html) is
// sanitized as it is, Markdown (npm's, NuGet's) is rendered and sanitized; a README the upstream cut stays marked truncated. A model
// card's relative images go through the stored card's resolver over no stored file, so each is its alternative text (Q-UI-2067).
func upstreamReadmeBody(rr *readme.Renderer, rd discover.Readme) *gen.PackageReadme {
	var res readme.Result
	contentType := gen.PackageReadmeContentTypeTextmarkdown
	switch {
	case rd.HTML:
		res, contentType = rr.RenderHTML(rd.Text), gen.PackageReadmeContentTypeTexthtml
	case rd.RelativeImages:
		res = rr.RenderLinked(rd.Text, nil, storedImages(view.Readme{Linked: map[string]view.File{}}))
	default:
		res = rr.Render(rd.Text)
	}
	return &gen.PackageReadme{
		ContentType: contentType, Html: res.HTML, Truncated: res.Truncated || rd.Truncated, ExternalImagesBlocked: res.ExternalImagesBlocked,
	}
}

// upstreamLimitHolds is the time until which the upstream's rate limit holds the repository's queue (R-CUR-011), zero where none holds.
func (s *Server) upstreamLimitHolds(c catalogueCall) (time.Time, error) {
	q := s.o.UpstreamCatalogue.Queue
	if q == nil {
		return time.Time{}, nil
	}
	l, found, err := q.Limit(c.ctx, c.t.RepoID)
	if err != nil || !found || !l.Holds(time.Now()) {
		return time.Time{}, err
	}
	return l.Until, nil
}

// aboutRow is the package answer's about (R-CUR-028): nil where the answers told nothing.
func aboutRow(a discover.About) any {
	if a.Empty() {
		return nil
	}
	links := make([]map[string]any, 0, len(a.Links))
	for _, l := range a.Links {
		links = append(links, map[string]any{"kind": string(l.Kind), "url": l.URL})
	}
	deps := make([]map[string]any, 0, len(a.Dependencies))
	for _, d := range a.Dependencies {
		deps = append(deps, map[string]any{"name": d.Name, "range": nullString(d.Range), "group": nullString(d.Group)})
	}
	var dep any
	if d := a.Deprecation; d != nil {
		dep = map[string]any{
			"message": nullString(d.Message), "reasons": listOf(d.Reasons), "alternate": nullString(d.Alternate),
			"alternateRange": nullString(d.AlternateRange),
		}
	}
	return map[string]any{"version": a.Version, "license": nullString(a.License), "links": links, "dependencies": deps, "deprecation": dep}
}
