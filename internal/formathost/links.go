package formathost

import (
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
)

// linkBuilder builds the absolute URLs of a response on the base URL the request's
// endpoint and host resolved (R-EP-003, R-ARCH-006, R-ARCH-007). It is the one place
// a format's links come from: nothing reads the Host header.
type linkBuilder struct {
	base string
	// ui is the origin of the web interface (httpserver.RequestInfo.UIBaseURL): base, but a further endpoint's ui_base_url
	// (server.base_url by default, Q-EP-112).
	ui string
	// noPages names no page: the endpoint's ui_base_url is empty (httpserver.RequestInfo.NoPageLinks, Q-EP-112).
	noPages bool
	// template is the protocol base path of the request's format (catalog.Facts.ProtocolBasePath).
	template string
	key      qname.Repo
	// bound is true on a host whose root is bound to the repository (EndpointFacts.Bound) for a format whose routes answer there without
	// the project and the key: the registry root's and one that declares catalog.Facts.BoundRegistry (R-EP-022). Every other format
	// answers on a bound host only below its protocol base path with both (a declared bound path aside, catalog.Facts.BoundPaths), so
	// its links keep them.
	bound bool
	// boundBase is the path the format's routes lie below on its bound host: the registry root's "/v2/", "/" for a format that declares
	// BoundRegistry, whose routes are "v2/…" (R-EP-022).
	boundBase string
	// origins reports an origin as the base URL of an endpoint (Options.Origins); nil knows none but base.
	origins func(origin string) bool
}

var _ formats.LinkBuilder = linkBuilder{}

// newLinks builds the links of a request of a format whose protocol base path is template; boundBase is the path its routes lie below
// on a host bound to one of its repositories, "" for a format whose routes answer there only below template.
func newLinks(rq *formats.Request, template, boundBase string) linkBuilder {
	info := httpserver.InfoFrom(rq.Context())
	return linkBuilder{
		base: strings.TrimSuffix(info.BaseURL, "/"), ui: strings.TrimSuffix(info.UIBaseURL, "/"), noPages: info.NoPageLinks,
		template: template, key: rq.Repo.Name, bound: rq.Endpoint.Bound && boundBase != "", boundBase: boundBase,
	}
}

func (l linkBuilder) Base() string { return l.base }

// Page implements [formats.LinkBuilder]: a screen below the web interface's mount path (webui.MountPath) on its origin.
func (l linkBuilder) Page(route string) string {
	if l.noPages {
		return ""
	}
	return qname.Page(l.ui, route)
}

func (l linkBuilder) Registry(serving qname.Repo) string {
	if l.bound {
		return l.base + l.boundBase
	}
	return l.base + qname.ProtocolBase(l.template, serving)
}

func (l linkBuilder) ClientName(name string) string {
	if l.bound {
		return name
	}
	return l.key.Project + "/" + l.key.Key + "/" + name
}

func (l linkBuilder) Repository() string { return l.Registry(l.key) }

// RepositoryAt implements [formats.LinkBuilder] (endpoints.md Q-EP-3280).
func (l linkBuilder) RepositoryAt(registry string) (qname.Repo, bool) {
	u, err := url.Parse(registry)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return qname.Repo{}, false
	}
	repo, ok := qname.ProtocolRepo(l.template, u.EscapedPath())
	if !ok {
		return qname.Repo{}, false
	}
	origin := u.Scheme + "://" + u.Host
	return repo, strings.EqualFold(origin, l.base) || l.origins != nil && l.origins(origin)
}

// Path appends a canonical path, every segment escaped once.
func (l linkBuilder) Path(p string) string {
	if p == "" {
		return l.Repository()
	}
	segs := strings.Split(strings.TrimPrefix(p, "/"), "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	return l.Repository() + strings.Join(segs, "/")
}

func (l linkBuilder) File(repoKey qname.Repo, p string) string {
	return edge.Links{Base: l.base}.File(repoKey, p, false)
}
