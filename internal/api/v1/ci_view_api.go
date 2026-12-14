package v1

import (
	"context"
	"net/http"
	"time"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/ci"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/managed"
)

// The CI view (R-CI-036, R-UI-279), work package P3 of docs/developer/ci-federation.md: the pipelines and the
// repositories, ci:read (declared in the document). Both lists page by an opaque cursor over their sort keys
// (ci.PipelineSortKey, ci.RepositorySortKey); a mapping of a row carries its route and its ETag, so an edit is the
// mapping's own PUT or DELETE with If-Match and the view adds no write.

var ciViewListSpec = ListSpec{Filters: []string{"issuer", "project", "repository", "pipeline", "writes", "q"}}

func (s *Server) ciViewService() (ci.View, error) {
	if s.o.CI.View == nil {
		return nil, unavailable("The CI view")
	}
	return s.o.CI.View, nil
}

// ciViewQuery parses the filters, the limit and the cursor of both lists; keys is the number of values a cursor holds.
func (s *Server) ciViewQuery(r *http.Request, keys int) (ListQuery, ci.ViewFilter, error) {
	lq, err := ParseList(r, ciViewListSpec, s.o.API.Config)
	if err != nil {
		return lq, ci.ViewFilter{}, err
	}
	f := ci.ViewFilter{
		Issuer: lq.First("issuer"), Project: lq.First("project"), Repository: lq.First("repository"), Pipeline: lq.First("pipeline"),
		Text: lq.First("q"), Limit: lq.FetchLimit(),
	}
	switch lq.First("writes") {
	case "", "false":
	case "true":
		f.WritesOnly = true
	default:
		return lq, f, errs.E(errs.Invalid, errs.CodeInvalid, "The query parameter writes must be true or false.")
	}
	if len(lq.After) > 0 {
		if len(lq.After) != keys {
			return lq, f, invalidCursor()
		}
		f.After = lq.After
	}
	return lq, f, nil
}

// ListCiViewPipelines implements GET /api/v1/ci/view/pipelines.
func (s *Server) ListCiViewPipelines(w http.ResponseWriter, r *http.Request, _ gen.ListCiViewPipelinesParams) {
	svc, err := s.ciViewService()
	var lq ListQuery
	var f ci.ViewFilter
	if err == nil {
		lq, f, err = s.ciViewQuery(r, 3)
	}
	var page ci.PipelinePage
	if err == nil {
		page, err = svc.Pipelines(r.Context(), f)
	}
	var markers map[managed.Object]managed.Marker
	if err == nil {
		markers, err = s.mappingMarkers(r.Context(), page.Items)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	WritePage(w, r, MapPage(NewPage(lq, page.Items, ci.PipelineSortKey), func(p ci.Pipeline) ciViewPipelineOut {
		out := pipelineOut(p)
		for j, m := range p.Mappings {
			if mk, ok := markers[managed.CIMapping(m.Mapping.ID)]; ok {
				out.Mappings[j].Mapping.ManagedBy = managedOut(&mk)
			}
		}
		return out
	}))
}

// mappingMarkers reads the markers of the mappings of a page of pipelines in one query (R-TFP-013): the view's acts that take access
// away (disable, delete, a grant removed) name the pipeline that manages the mapping.
func (s *Server) mappingMarkers(ctx context.Context, pipelines []ci.Pipeline) (map[managed.Object]managed.Marker, error) {
	var objs []managed.Object
	for _, p := range pipelines {
		for _, m := range p.Mappings {
			objs = append(objs, managed.CIMapping(m.Mapping.ID))
		}
	}
	if s.o.Managed == nil || len(objs) == 0 {
		return nil, nil
	}
	return s.o.Managed.Of(ctx, objs...)
}

// ListCiViewRepositories implements GET /api/v1/ci/view/repositories.
func (s *Server) ListCiViewRepositories(w http.ResponseWriter, r *http.Request, _ gen.ListCiViewRepositoriesParams) {
	svc, err := s.ciViewService()
	var lq ListQuery
	var f ci.ViewFilter
	if err == nil {
		lq, f, err = s.ciViewQuery(r, 1)
	}
	var page ci.RepositoryPage
	if err == nil {
		page, err = svc.Repositories(r.Context(), f)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	WritePage(w, r, MapPage(NewPage(lq, page.Items, ci.RepositorySortKey), repositoryReachOut))
}

type ciViewPinOut struct {
	Kind   string   `json:"kind"`
	Claim  string   `json:"claim"`
	Values []string `json:"values"`
}

type ciViewFactOut struct {
	Repository string `json:"repository"`
	Format     string `json:"format"`
	Class      string `json:"class"`
	Visibility string `json:"visibility"`
}

type ciViewGrantOut struct {
	Kind            string          `json:"kind"`
	Policy          *string         `json:"policy"`
	Group           *string         `json:"group"`
	Ordinal         *int            `json:"ordinal"`
	Selectors       []string        `json:"selectors"`
	Actions         []string        `json:"actions"`
	Narrowed        bool            `json:"narrowed"`
	Templated       bool            `json:"templated"`
	RepositoryCount int             `json:"repositoryCount"`
	Repositories    []ciViewFactOut `json:"repositories"`
}

type ciViewMappingOut struct {
	Mapping ciMappingOut     `json:"mapping"`
	Route   string           `json:"route"`
	ETag    string           `json:"etag"`
	Grants  []ciViewGrantOut `json:"grants"`
}

type ciViewPipelineOut struct {
	Key             string             `json:"key"`
	Issuer          string             `json:"issuer"`
	IssuerKind      string             `json:"issuerKind"`
	Recipe          *string            `json:"recipe"`
	Pin             ciViewPinOut       `json:"pin"`
	Ref             []string           `json:"ref"`
	Environment     []string           `json:"environment"`
	Name            *string            `json:"name"`
	Writes          bool               `json:"writes"`
	Actions         []string           `json:"actions"`
	RepositoryCount int                `json:"repositoryCount"`
	Templated       bool               `json:"templated"`
	LastExchangeAt  *time.Time         `json:"lastExchangeAt"`
	Mappings        []ciViewMappingOut `json:"mappings"`
}

type ciViewReachOut struct {
	Key        string       `json:"key"`
	Issuer     string       `json:"issuer"`
	IssuerKind string       `json:"issuerKind"`
	Pin        ciViewPinOut `json:"pin"`
	Ref        []string     `json:"ref"`
	Name       *string      `json:"name"`
	Mappings   []string     `json:"mappings"`
	Actions    []string     `json:"actions"`
}

type ciViewRepositoryOut struct {
	Repository          string           `json:"repository"`
	Format              string           `json:"format"`
	Class               string           `json:"class"`
	Visibility          string           `json:"visibility"`
	EveryPrivateCIToken bool             `json:"everyPrivateCiToken"`
	Actions             []string         `json:"actions"`
	PipelineCount       int              `json:"pipelineCount"`
	Pipelines           []ciViewReachOut `json:"pipelines"`
}

func pinOut(p ci.PipelinePin) ciViewPinOut {
	return ciViewPinOut{Kind: p.Kind, Claim: p.Claim, Values: orEmpty(p.Values)}
}

func factOut(f authz.RepositoryFact) ciViewFactOut {
	return ciViewFactOut{Repository: f.Name.String(), Format: f.Format, Class: string(f.Class), Visibility: f.Artifacts.String()}
}

// mappingRoute is the path of a mapping's own operations: the issuer's for the system tier, the project's for a project's, and
// the project's provisioning routes for a project's provisioning choice (R-CI-041).
func mappingRoute(m ci.Mapping) string {
	switch m.Tier {
	case claims.TierEveryJob:
		return "/api/v1/ci/issuers/" + m.Issuer + "/every-job"
	case claims.TierProvisioning:
		return "/api/v1/ci/issuers/" + m.Issuer + "/provisioning/" + m.Name
	}
	switch {
	case m.ProjectChoice():
		return "/api/v1/projects/" + m.Project + "/ci/provisioning/" + m.Issuer + "/" + m.Name
	case m.Project != "":
		return "/api/v1/projects/" + m.Project + "/ci/mappings/" + m.Issuer + "/" + m.Name
	}
	return "/api/v1/ci/issuers/" + m.Issuer + "/mappings/" + m.Name
}

func pipelineOut(p ci.Pipeline) ciViewPipelineOut {
	out := ciViewPipelineOut{
		Key: p.Key, Issuer: p.Issuer, IssuerKind: p.IssuerKind, Recipe: nonEmpty(p.Recipe), Pin: pinOut(p.Pin),
		Ref: orEmpty(p.Ref), Environment: orEmpty(p.Environment), Name: nonEmpty(p.Name), Writes: p.Writes,
		Actions: orEmpty(p.Actions.Strings()), RepositoryCount: p.RepositoryCount(), Templated: p.Templated, LastExchangeAt: p.LastExchange, Mappings: make([]ciViewMappingOut, 0, len(p.Mappings)),
	}
	for _, m := range p.Mappings {
		vm := ciViewMappingOut{
			Mapping: mappingOut(m.Mapping, nil, false), Route: mappingRoute(m.Mapping), ETag: ETag(m.Mapping.Version, ""),
			Grants: make([]ciViewGrantOut, 0, len(m.Grants)),
		}
		for _, g := range m.Grants {
			vg := ciViewGrantOut{
				Kind: string(g.Kind), Policy: nonEmpty(g.Policy), Group: nonEmpty(g.Group), Selectors: orEmpty(g.Selectors),
				Actions: orEmpty(g.Actions.Strings()), Narrowed: g.Narrowed, Templated: g.Templated, RepositoryCount: g.RepositoryCount,
				Repositories: make([]ciViewFactOut, 0, len(g.Repositories)),
			}
			if g.Kind == authz.SourceInline {
				n := g.Ordinal
				vg.Ordinal = &n
			}
			for _, f := range g.Repositories {
				vg.Repositories = append(vg.Repositories, factOut(f))
			}
			vm.Grants = append(vm.Grants, vg)
		}
		out.Mappings = append(out.Mappings, vm)
	}
	return out
}

func repositoryReachOut(r ci.RepositoryReach) ciViewRepositoryOut {
	f := factOut(r.Repository)
	out := ciViewRepositoryOut{
		Repository: f.Repository, Format: f.Format, Class: f.Class, Visibility: f.Visibility, EveryPrivateCIToken: r.EveryPrivateCIToken,
		Actions: orEmpty(r.Actions.Strings()), PipelineCount: r.PipelineCount, Pipelines: make([]ciViewReachOut, 0, len(r.Pipelines)),
	}
	for _, p := range r.Pipelines {
		out.Pipelines = append(out.Pipelines, ciViewReachOut{
			Key: p.Key, Issuer: p.Issuer, IssuerKind: p.IssuerKind, Pin: pinOut(p.Pin), Ref: orEmpty(p.Ref), Name: nonEmpty(p.Name),
			Mappings: orEmpty(p.Mappings), Actions: orEmpty(p.Actions.Strings()),
		})
	}
	return out
}
