package httpserver

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/qname"
)

// Endpoint is the immutable snapshot of one client endpoint (R-EP-002): its
// name, hosts, surface, credential rules, exposure mode, cache-fill policy and
// rate-limit class. Only NewEndpoint builds one, from the validated
// configuration, and only the chain of the endpoint's listener places it in a
// request context (EndpointFrom). Nothing derives it from request data.
//
// The credential rules, the exposure mode, the cache-fill policy and the
// rate-limit class are carried for the later stages that enforce them
// (R-EP-010, R-EP-012, R-EP-015, R-EP-019); the MVP chain enforces the hosts,
// the surface, the in-flight limit and the replica header.
type Endpoint struct {
	name    string
	def     bool
	listen  string
	baseURL string // normalised origin, "" for a default endpoint without one

	hosts    []string
	hostSet  map[string]struct{}
	wildcard string
	check    bool
	// additional maps the host of a server.additional_base_urls entry to its
	// origin (default endpoint only).
	additional map[string]string

	hostRoots map[string]qname.Repo

	// surface is the effective surface: the configured one narrowed to the families of the process's role.
	surface         []string
	configured      []string
	tokenTypes      []string
	boundTokensOnly bool
	anonymous       bool
	pageLinks       bool
	exposure        string
	cacheFill       bool
	rateClass       string
	replicaHeader   string
	maxInFlight     int
	pool            string
	trustedProxies  []string
}

// EndpointOption changes how [NewEndpoint] builds the snapshot.
type EndpointOption func(*Endpoint)

// ForRoleFamilies narrows the endpoint's surface to the route families a process's role serves (R-EP-005, Q-ARCH-298):
// the effective surface is the configured one intersected with families. [Endpoint.Serves], the router, the route-table
// check, the session rule of R-EP-010 and the dispatcher all read the effective surface, so a family the role does not
// serve is answered exactly as a family outside the surface. The configured surface stays readable as
// [Endpoint.ConfiguredSurface].
func ForRoleFamilies(families []string) EndpointOption {
	return func(e *Endpoint) { e.surface = config.IntersectFamilies(e.surface, families) }
}

// NewEndpoint builds the snapshot of a resolved endpoint. additionalBaseURLs are
// server.additional_base_urls; they matter to the default endpoint only.
func NewEndpoint(r config.ResolvedEndpoint, additionalBaseURLs []string, opts ...EndpointOption) (*Endpoint, error) {
	e := &Endpoint{
		name: r.Name, def: r.Default, listen: r.Listen, hosts: slices.Clone(r.Hosts), hostSet: map[string]struct{}{},
		wildcard: strings.ToLower(r.WildcardHost), check: r.CheckHost, additional: map[string]string{},
		hostRoots: map[string]qname.Repo{},
		surface:   slices.Clone(r.Surface), tokenTypes: slices.Clone(r.TokenTypes), boundTokensOnly: r.BoundTokensOnly,
		anonymous: r.Anonymous, pageLinks: r.PageLinks, exposure: r.Exposure, cacheFill: r.CacheFill, rateClass: r.RateLimitClass,
		replicaHeader: r.ReplicaHeader, maxInFlight: r.MaxInFlight, pool: r.Pool, trustedProxies: slices.Clone(r.TrustedProxies),
	}
	if r.BaseURL != "" {
		o, err := normaliseOrigin(r.BaseURL)
		if err != nil {
			return nil, fmt.Errorf("endpoint %s: base_url: %w", r.Name, err)
		}
		e.baseURL = o
	}
	for _, h := range r.Hosts {
		e.hostSet[strings.ToLower(h)] = struct{}{}
	}
	if r.Default {
		for _, s := range additionalBaseURLs {
			o, err := normaliseOrigin(s)
			if err != nil {
				return nil, err
			}
			if u, err := url.Parse(o); err == nil {
				e.additional[strings.ToLower(u.Hostname())] = o
			}
		}
	}
	for h, root := range r.HostRoots {
		repo, err := qname.ParseRepo(root)
		if err != nil {
			return nil, fmt.Errorf("endpoint %s: host_roots[%s]: %w", r.Name, h, err)
		}
		e.hostRoots[strings.ToLower(h)] = repo
	}
	e.configured = slices.Clone(e.surface)
	for _, o := range opts {
		o(e)
	}
	return e, nil
}

// Name is the endpoint's name ("default" for the default endpoint).
func (e *Endpoint) Name() string {
	if e == nil {
		return ""
	}
	return e.name
}

// IsDefault reports whether this is the default endpoint.
func (e *Endpoint) IsDefault() bool { return e != nil && e.def }

// Listen is the configured listen address.
func (e *Endpoint) Listen() string { return e.listen }

// BaseURL is the endpoint's base URL (an origin without trailing slash).
func (e *Endpoint) BaseURL() string { return e.baseURL }

// Hosts returns the exact hosts of the host set.
func (e *Endpoint) Hosts() []string { return slices.Clone(e.hosts) }

// WildcardHost returns the wildcard host, "" when none.
func (e *Endpoint) WildcardHost() string { return e.wildcard }

// ChecksHost reports whether the endpoint answers 421 for a host outside its set.
func (e *Endpoint) ChecksHost() bool { return e != nil && e.check }

// ConfiguredSurface returns the route families of the endpoint's configuration, before the process's role narrowed them.
func (e *Endpoint) ConfiguredSurface() []string { return slices.Clone(e.configured) }

// Surface returns the route families the endpoint serves on this process: the configured surface intersected with the
// families of the role ([ForRoleFamilies]).
func (e *Endpoint) Surface() []string { return slices.Clone(e.surface) }

// Serves reports whether the surface holds the family.
func (e *Endpoint) Serves(family string) bool { return e != nil && slices.Contains(e.surface, family) }

// TokenTypes returns the token types the endpoint accepts (R-EP-010).
func (e *Endpoint) TokenTypes() []string { return slices.Clone(e.tokenTypes) }

// BoundTokensOnly reports whether the endpoint refuses unbound tokens (R-EP-010).
func (e *Endpoint) BoundTokensOnly() bool { return e.boundTokensOnly }

// AnonymousAllowed reports whether a request may be anonymous on this endpoint (R-EP-010).
func (e *Endpoint) AnonymousAllowed() bool { return e.anonymous }

// BrowserLoginRefusal says why the endpoint offers no command-line login that ends in the browser (npm's web login, the device grant,
// Terraform's login: R-AUTH-034, R-AUTH-036), as the end of "this endpoint, which …"; "" where it offers them. The approval is a page of
// the web interface, so the endpoint names one: a further endpoint by its ui_base_url, the default endpoint by serving ui itself. The
// login mints a personal access token bound to no endpoint, so the endpoint takes one. It is the one reading of that condition: the
// authentication stage opens the start of a login by it (R-AUTH-037), and the start answers by it (endpoints.md Q-EP-113).
func (e *Endpoint) BrowserLoginRefusal() string {
	switch {
	case e == nil, e.def && !slices.Contains(e.configured, config.SurfaceUI), !e.def && !e.pageLinks:
		return "names no page of the web interface"
	case !slices.Contains(e.tokenTypes, "pat"):
		return "takes no personal access token"
	case e.boundTokensOnly:
		return "takes only tokens bound to it"
	}
	return ""
}

// OffersBrowserLogin reports whether a command-line login that ends in the browser can start on the endpoint ([Endpoint.BrowserLoginRefusal]).
func (e *Endpoint) OffersBrowserLogin() bool { return e.BrowserLoginRefusal() == "" }

// OffersCodeLogin reports whether the endpoint offers the authorization code login (R-AUTH-036): a browser login whose two endpoints lie
// in the management API, which the configured surface holds. A process whose role leaves the API out still announces it
// (formats/terraform.md Q-TF-91).
func (e *Endpoint) OffersCodeLogin() bool {
	return e.OffersBrowserLogin() && slices.Contains(e.configured, config.SurfaceAPI)
}

// OffersCodeLoginOf is [Endpoint.OffersCodeLogin] of an endpoint of the installation as the configuration resolves it, for an answer that
// names another endpoint than the request's own (endpoints.md Q-EP-64020).
func OffersCodeLoginOf(cfg config.ResolvedEndpoint) bool {
	e, err := NewEndpoint(cfg, nil)
	return err == nil && e.OffersCodeLogin() // an error is not reachable: the process started with this configuration
}

// ExposureMode is "all" or "rules" (R-EP-012).
func (e *Endpoint) ExposureMode() string { return e.exposure }

// CacheFill reports whether the endpoint may make quader contact an upstream (R-EP-019).
func (e *Endpoint) CacheFill() bool { return e.cacheFill }

// RateLimitClass names the endpoint's rate-limit class, "" for none (R-EP-015).
func (e *Endpoint) RateLimitClass() string { return e.rateClass }

// ReplicaHeader is the endpoint's replica_header mode (R-OPS-002).
func (e *Endpoint) ReplicaHeader() string { return e.replicaHeader }

// MaxInFlight is the in-flight limit of this endpoint on one replica (R-EP-002).
func (e *Endpoint) MaxInFlight() int { return e.maxInFlight }

// Pool is the pool name that serves the endpoint, "" for the main web Deployment.
func (e *Endpoint) Pool() string { return e.pool }

// TrustedProxies returns the addresses or CIDRs whose forwarded host counts.
func (e *Endpoint) TrustedProxies() []string { return slices.Clone(e.trustedProxies) }

// matchHost reports whether host (lower case, no port) lies in the host set and
// returns the label a wildcard host matched.
func (e *Endpoint) matchHost(host string) (label string, ok bool) {
	if _, ok := e.hostSet[host]; ok {
		return "", true
	}
	if e.wildcard != "" {
		if l, ok := config.WildcardLabel(e.wildcard, host); ok {
			return l, true
		}
	}
	return "", false
}

// inSet reports whether host lies in the host set.
func (e *Endpoint) inSet(host string) bool {
	_, ok := e.matchHost(host)
	return ok
}

// baseURLFor returns the response base URL for an effective host in the set
// (R-EP-003): the endpoint's own base URL for its host, an additional base URL
// for its host, otherwise the base URL's scheme and port on the host.
func (e *Endpoint) baseURLFor(host string) string {
	if e.baseURL != "" {
		u, err := url.Parse(e.baseURL)
		if err == nil {
			if strings.EqualFold(u.Hostname(), host) {
				return e.baseURL
			}
			if o, ok := e.additional[host]; ok {
				return o
			}
			h := host
			if strings.Contains(h, ":") {
				h = "[" + h + "]"
			}
			if p := u.Port(); p != "" {
				h = net.JoinHostPort(host, p)
			}
			return originOf(u.Scheme, h)
		}
	}
	if o, ok := e.additional[host]; ok {
		return o
	}
	return ""
}

// AnswersAt reports whether origin ("https://packages.example.com") is the response base URL of a request to its host on this endpoint
// (R-EP-003): the endpoint's base URL, an additional base URL, or one of its other hosts, a wildcard's included.
func (e *Endpoint) AnswersAt(origin string) bool {
	o, err := normaliseOrigin(origin)
	if err != nil {
		return false
	}
	u, err := url.Parse(o)
	if err != nil {
		return false
	}
	host := u.Hostname()
	return e.inSet(host) && e.baseURLFor(host) == o
}

// rootFor returns the repository a host's root is bound to (R-EP-006, Q-EP-76): an exact
// binding of host_roots. A wildcard host's label binds nothing; it names no project and key.
func (e *Endpoint) rootFor(host string) qname.Repo { return e.hostRoots[host] }

// HostRoot returns the repository (project and key) the host is bound to, the zero value when
// unbound. It is the lookup that middleware step 5 stores in the request information
// (R-EP-006); a name that matches no repository behaves as no binding, which the consumer
// decides per request.
func (e *Endpoint) HostRoot(host string) qname.Repo {
	if e == nil {
		return qname.Repo{}
	}
	return e.rootFor(strings.ToLower(host))
}

// BoundHost is the host the endpoint binds to a repository (host_roots, R-EP-006) as an address of a client names it: the host,
// with ":<port>" when the endpoint's base URL for that host has a port other than its scheme's default (formats/terraform.md
// R-TF-012, where a module address starts with it). "" when no host of the endpoint is bound to the repository; of several bound
// hosts the lexically first, so the answer does not change between two reads.
func (e *Endpoint) BoundHost(repo qname.Repo) string {
	if e == nil || repo.IsZero() {
		return ""
	}
	var hosts []string
	for h, r := range e.hostRoots {
		if strings.EqualFold(r.Project, repo.Project) && strings.EqualFold(r.Key, repo.Key) {
			hosts = append(hosts, h)
		}
	}
	if len(hosts) == 0 {
		return ""
	}
	slices.Sort(hosts)
	if u, err := url.Parse(e.baseURLFor(hosts[0])); err == nil && u.Host != "" {
		return u.Host
	}
	return hosts[0]
}

// BoundHost is [Endpoint.BoundHost] of the endpoint whose listener accepted the request: the host that endpoint binds to the
// repository, "" when none does or outside a chain bound to an endpoint.
func BoundHost(ctx context.Context, repo qname.Repo) string {
	return EndpointFrom(ctx).BoundHost(repo)
}

// BoundHostOf is [Endpoint.BoundHost] of an endpoint of the installation as the configuration resolves it, for an answer that names
// another endpoint than the request's own (endpoints.md Q-EP-64020). additional are the default endpoint's further base URLs.
func BoundHostOf(cfg config.ResolvedEndpoint, additional []string, repo qname.Repo) string {
	e, err := NewEndpoint(cfg, additional)
	if err != nil {
		return "" // not reachable: the process started with this configuration
	}
	return e.BoundHost(repo)
}

type ctxEndpoint struct{}

// withEndpoint places the endpoint in ctx. It is unexported: only the chain of the endpoint's
// listener calls it (R-EP-002), and the archtest check allows only internal/app
// to build the endpoint and the chain.
func withEndpoint(ctx context.Context, e *Endpoint) context.Context {
	return context.WithValue(ctx, ctxEndpoint{}, e)
}

// EndpointFrom returns the endpoint whose listener accepted the request; nil
// outside a chain that is bound to an endpoint. The methods of a nil *Endpoint
// that report policy are not safe to call: check for nil first.
func EndpointFrom(ctx context.Context) *Endpoint {
	e, _ := ctx.Value(ctxEndpoint{}).(*Endpoint)
	return e
}

// RootRepository returns the repository the effective host's root is bound to,
// the zero value when the host is unbound (R-EP-006).
func RootRepository(ctx context.Context) qname.Repo { return InfoFrom(ctx).RootRepository }

// hostOnly lower-cases a Host or forwarded host value and removes its port, the
// brackets of an IPv6 literal and a trailing dot. It returns "" for a value no
// DNS name can match.
func hostOnly(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	// Only ASCII text can be a host name here: a non-ASCII byte (a Unicode letter
	// whose lower case is ASCII, an IDN that arrived undecoded) or a control byte
	// is no host (R-EP-003). HTTP/2 does not validate :authority, so this is the
	// only gate on that path.
	for i := 0; i < len(v); i++ {
		if c := v[i]; c < 0x20 || c >= 0x7f {
			return ""
		}
	}
	if h, _, err := net.SplitHostPort(v); err == nil {
		v = h
	}
	v = strings.Trim(v, "[]")
	v = strings.TrimSuffix(strings.ToLower(v), ".")
	if strings.ContainsAny(v, " /\\@?#,") {
		return ""
	}
	return v
}
