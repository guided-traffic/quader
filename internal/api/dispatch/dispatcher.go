// Package dispatch is the format dispatcher: the HTTP entry point of the package
// protocols under /api/<format>/<repoKey>/ (R-ARCH-005, R-ARCH-011, R-ARCH-014). It
// routes a request to the route of the format that owns the prefix, runs the
// checks every protocol request owes before a format sees it - the repository key,
// the clean path, the match, the index, the coarse authorization, the repository's
// lifecycle and class - and hands the format a [formats.Request] and the Host.
//
// A format registers one prefix when it has routes, unless its protocol is /files/
// itself: such a format's routes serve the reads of its remote and virtual
// repositories at /files/, handed over by the raw handler ([Dispatcher.ServeFiles],
// Q-ARCH-1172). Every error of the prefix is rendered by the format's own
// [formats.Format.WriteError], including the refusals of the chain's stages
// (Q-ARCH-214, errors.go).
//
// The registry root below /v2/ is served by [Dispatcher.RegistryHandler] (registry.go) through the same checks after its own match
// (registry_target.go), which the enforcement point of the registry tokens' grants asks as well.
//
// It is an edge package: it imports the shared conversions of internal/api/edge, never
// the management API, and talks to the host through [formats.Host] only.
package dispatch

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/properties"
	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/repository"
)

// Options configure [New].
type Options struct {
	Host    formats.Host
	Decider authz.Decider
	Repos   repository.Reader
	// Formats lists the formats; nil is formats.List.
	Formats func() []formats.Format
	// Ceiling gives the exposure fingerprint; nil yields none (mode all).
	Ceiling edge.Ceiling
	// Label names the handler of the request for the request log and the metrics:
	// the dispatcher calls it with the route name (R-ARCH-005 step 3). Nil does not
	// label.
	Label func(ctx context.Context, name string)
	// Writes refuses the routes that change packages (kinds Upload, Delete and Admin) while the installation is in read-only
	// maintenance mode (R-OPS-024); nil allows them. The refusal is rendered in the format's own error shape, after the
	// coarse check, so a caller who may not write is told 403 and not the mode.
	Writes WriteGate
}

// WriteGate is the question the read-only maintenance mode puts to a write: nil while writes are allowed, the 503 otherwise.
// *sysstate.Store implements it.
type WriteGate interface {
	RefuseWrite(ctx context.Context) error
}

// Dispatcher serves the format prefixes.
type Dispatcher struct {
	o       Options
	formats map[string]formats.Format
	// keyed holds the IDs of the formats with a route that declares the API-key
	// header ([Dispatcher.APIKeyRoute]).
	keyed map[string]bool
	// schemed holds the IDs of the formats with a route that declares an authorization scheme ([Dispatcher.AuthSchemeRoute]).
	schemed map[string]bool
	// hubbed holds the IDs of the formats with a route that declares the Hub spelling of a token ([Dispatcher.HubTokenSpellingRoute]).
	hubbed map[string]bool
	// bound maps each bound path a format declares to that format ([Dispatcher.BoundPaths], bound.go).
	bound map[string]formats.Format
	// granted holds the IDs of the formats with a route that declares the download grant ([Dispatcher.DownloadGrantRoute]).
	granted map[string]bool
	// xetted holds the IDs of the formats with a route that declares the Xet token ([Dispatcher.XetTokenRoute]).
	xetted map[string]bool
	// uploadGranted holds the IDs of the formats with a route that declares the upload grant ([Dispatcher.UploadGrantRoute]).
	uploadGranted map[string]bool
	// stepped holds the IDs of the formats with a route that is a step of an upload ([Dispatcher.UploadStepRoute]).
	stepped map[string]bool
	// constant holds the IDs of the formats with a route that declares a constant answer ([Dispatcher.ConstantRoute]).
	constant map[string]bool
	// queryCredential maps the ID of each format that declares the query parameter of a credential to it
	// ([Dispatcher.QueryCredentialRefused]).
	queryCredential map[string]string
	// grantedBelowV2 says that a format that declares BoundRegistry has a route below v2/ that declares the download grant
	// (R-EP-023): only then does [Dispatcher.DownloadGrantRoute] read the match below /v2/.
	grantedBelowV2 bool
	// registries maps the ID of each format that serves /v2/ on a host bound to one of its repositories to that format: the
	// registry root's (R-OCI-029) and every one that declares catalog.Facts.BoundRegistry (R-EP-022), as registered, without
	// the challenge wrapper ([Dispatcher.RegistryBinding], registry_target.go).
	registries map[string]formats.Format
	// files maps the ID of each format whose protocol is /files/ and that has routes to that format: it has no prefix, and
	// [Dispatcher.ServeFiles] serves its routes for the reads the raw handler hands over (Q-ARCH-1172).
	files map[string]formats.Format
	// matrixed holds the IDs of the formats whose address takes matrix parameters after the repository key
	// (catalog.Facts.MatrixParameters, [Dispatcher.address]).
	matrixed map[string]bool
}

// New creates the dispatcher over the formats that have routes below /api/<id>/. The format that declares the registry root has
// its routes below /v2/<project>/<key>/ ([catalog.Facts.RegistryRoot]): it is served by [Dispatcher.RegistryHandler], which the
// registry root mounts below /v2/, and not at /api/<id>/, so it must not answer there.
func New(o Options) (*Dispatcher, error) {
	switch {
	case o.Host == nil:
		return nil, errs.E(errs.Internal, errs.CodeInternal, "dispatch: no host")
	case o.Decider == nil:
		return nil, errs.E(errs.Internal, errs.CodeInternal, "dispatch: no decision point")
	case o.Repos == nil:
		return nil, errs.E(errs.Internal, errs.CodeInternal, "dispatch: no repository reader")
	}
	if o.Formats == nil {
		o.Formats = formats.List
	}
	d := &Dispatcher{
		o: o, formats: map[string]formats.Format{}, keyed: map[string]bool{}, schemed: map[string]bool{}, hubbed: map[string]bool{},
		bound: map[string]formats.Format{}, granted: map[string]bool{}, xetted: map[string]bool{}, uploadGranted: map[string]bool{},
		registries: map[string]formats.Format{}, files: map[string]formats.Format{}, matrixed: map[string]bool{}, constant: map[string]bool{},
		queryCredential: map[string]string{}, stepped: map[string]bool{},
	}
	for _, f := range o.Formats() {
		for _, p := range f.Descriptor().BoundPaths {
			d.bound[p] = challenged{f}
		}
		routes := f.Routes()
		if len(routes) > 0 && (f.Descriptor().RegistryRoot || f.Descriptor().BoundRegistry) {
			d.registries[string(f.Descriptor().ID)] = f
		}
		if f.Descriptor().BoundRegistry {
			d.grantedBelowV2 = d.grantedBelowV2 || slices.ContainsFunc(routes, func(r formats.Route) bool {
				return r.DownloadGrant && formats.IsBoundRegistryRoute(&r)
			})
		}
		if len(routes) > 0 && f.Descriptor().ServedAtFiles() {
			d.files[string(f.Descriptor().ID)] = f
			continue
		}
		if len(routes) == 0 || f.Descriptor().RegistryRoot {
			continue
		}
		id := string(f.Descriptor().ID)
		d.formats[id] = challenged{f}
		d.keyed[id] = slices.ContainsFunc(routes, func(r formats.Route) bool { return r.APIKey })
		d.schemed[id] = slices.ContainsFunc(routes, func(r formats.Route) bool { return r.AuthScheme != formats.AuthSchemeNone })
		d.hubbed[id] = slices.ContainsFunc(routes, func(r formats.Route) bool { return r.HubTokenSpelling })
		d.granted[id] = slices.ContainsFunc(routes, func(r formats.Route) bool { return r.DownloadGrant })
		d.xetted[id] = slices.ContainsFunc(routes, func(r formats.Route) bool { return r.XetToken })
		d.uploadGranted[id] = slices.ContainsFunc(routes, func(r formats.Route) bool { return r.UploadGrant })
		d.stepped[id] = slices.ContainsFunc(routes, func(r formats.Route) bool { return r.UploadStep })
		d.constant[id] = slices.ContainsFunc(routes, func(r formats.Route) bool { return r.Constant != nil })
		d.matrixed[id] = f.Descriptor().MatrixParameters
		if p := f.Descriptor().QueryCredential; p != "" {
			d.queryCredential[id] = p
		}
	}
	return d, nil
}

// APIKeyRoute reports whether the request reaches a route that declares
// [formats.Route.APIKey] (Q-ARCH-266). The authentication stage runs before the
// dispatcher and asks it to know where the API-key header is a credential
// (R-AUTH-001 item 1, Q-AUTH-186). The answer is the dispatcher's own: the
// endpoint's surface, the prefix, the key shape, the clean path and the format's
// Match, the steps [Dispatcher.ServeHTTP] takes before the coarse check, so the
// stage and the dispatcher agree on the route. It reads the request line only;
// whether the key names a repository of the format is decided after
// authentication, as on every route. A format without such a route costs a map
// lookup.
func (d *Dispatcher) APIKeyRoute(r *http.Request) bool {
	route := d.matchedRoute(r, d.keyed)
	return route != nil && route.APIKey
}

// AuthSchemeRoute is the authorization scheme the route the request reaches declares ([formats.Route.AuthScheme], ADR-693), none for
// a request that reaches no such route: the Galaxy clients' "Token <token>" (R-ANS-006) or Cargo's token without a scheme (R-CARGO-009).
// The authentication stage asks it to know where that form is a credential (R-AUTH-001), with the same match as
// [Dispatcher.APIKeyRoute], so the stage and the dispatcher agree on the route. A format without such a route costs a map lookup.
func (d *Dispatcher) AuthSchemeRoute(r *http.Request) formats.AuthScheme {
	if route := d.matchedRoute(r, d.schemed); route != nil {
		return route.AuthScheme
	}
	return formats.AuthSchemeNone
}

// HubTokenSpellingRoute reports whether the request reaches a route that declares [formats.Route.HubTokenSpelling] (ADR-368): a route of
// a format whose client sends a token only in the Hugging Face Hub's own form (formats/huggingface.md R-HF-009). The authentication stage
// asks it to know where hf_qdr<type><rest> is a Quader token (R-AUTH-022), with the same match as [Dispatcher.APIKeyRoute], so the stage
// and the dispatcher agree on the route. A format without such a route costs a map lookup.
func (d *Dispatcher) HubTokenSpellingRoute(r *http.Request) bool {
	route := d.matchedRoute(r, d.hubbed)
	return route != nil && route.HubTokenSpelling
}

// DownloadGrantRoute reports whether the request reaches a route that declares [formats.Route.DownloadGrant] (endpoints.md R-EP-021,
// ADR-340): a route whose URLs a client fetches without its credential. The authentication stage asks it to know where a download grant
// in the query is a credential, with the same match as [Dispatcher.APIKeyRoute], so the stage and the dispatcher agree on the route. A
// format without such a route costs a map lookup. Below /v2/ the match is the registry root's (registryMatch), which serves a bound
// format's route there (R-EP-022, R-EP-023); it reads the host's binding only when such a format declares a grant below v2/.
func (d *Dispatcher) DownloadGrantRoute(r *http.Request) bool {
	if strings.HasPrefix(r.URL.EscapedPath(), "/v2/") {
		if !d.grantedBelowV2 || !servedHere(r) {
			return false
		}
		m, err := d.registryMatch(r)
		return err == nil && m.route != nil && m.route.DownloadGrant
	}
	route := d.matchedRoute(r, d.granted)
	return route != nil && route.DownloadGrant
}

// XetTokenRoute reports whether the request reaches a route that declares [formats.Route.XetToken] (ADR-486): a Xet read route of the
// Hugging Face format (formats/huggingface.md R-HF-029, R-HF-034). The authentication stage asks it to know where a registry token outside
// /v2/ is a credential and where an expired grant answers 403, with the same match as [Dispatcher.APIKeyRoute], so the stage and the
// dispatcher agree on the route. A format without such a route costs a map lookup.
func (d *Dispatcher) XetTokenRoute(r *http.Request) bool {
	route := d.matchedRoute(r, d.xetted)
	return route != nil && route.XetToken
}

// xetCeiling holds a request a Xet token authenticated to the token's one grant entry (formats/huggingface.md R-HF-029, ADR-486): the
// repository and the package the route names, with pull for a read and push for a write. A Xet token's grant is a further ceiling, as a
// registry token's below /v2/; a package outside it answers as a package the caller may not see. A write route that declares the Xet
// token (the CAS routes of a Xet upload, R-HF-030) takes that token alone: a request of any other credential, or of none, answers as
// an unknown upload. Every other request passes.
func xetCeiling(ctx context.Context, route *formats.Route, params formats.Params, key qname.Repo) error {
	if !route.XetToken {
		return nil
	}
	write := route.Action != formats.ActionRead
	g := caller.PrincipalFrom(ctx).Credential.Registry
	switch {
	case g == nil && write:
		return errs.NotFoundBecause("a Xet upload is reached with its Xet token alone")
	case g == nil:
		return nil
	}
	action := "pull"
	if write {
		action = "push"
	}
	if route.PackageParam != "" && g.Allows(key, params.Get(route.PackageParam), action) {
		return nil
	}
	return errs.NotFoundBecause("the Xet token does not reach the package")
}

// UploadGrantRoute reports whether the request reaches a route that declares [formats.Route.UploadGrant] (ADR-486): a route a client
// writes to without its credential. The authentication stage asks it to know where an upload grant in the query is a credential, with
// the same match as [Dispatcher.APIKeyRoute]. No route below /v2/ declares it (Register refuses it in a format of the registry root).
func (d *Dispatcher) UploadGrantRoute(r *http.Request) bool {
	if strings.HasPrefix(r.URL.EscapedPath(), "/v2/") {
		return false
	}
	route := d.matchedRoute(r, d.uploadGranted)
	return route != nil && route.UploadGrant
}

// UploadStepRoute reports whether the request reaches a route that declares [formats.Route.UploadStep] (usage-and-limits.md R-LIM-005):
// a step of an upload, which publishes nothing by itself. The class of publishes, which runs before the dispatcher, asks it with the same
// match as [Dispatcher.APIKeyRoute], and below /v2/ with the registry root's (registryMatch), so that a step is one on whatever address
// the format serves it. A request that reaches no route is no step. A format without such a route costs a map lookup.
func (d *Dispatcher) UploadStepRoute(r *http.Request) bool {
	if strings.HasPrefix(r.URL.EscapedPath(), "/v2/") {
		if !servedHere(r) {
			return false
		}
		m, err := d.registryMatch(r)
		return err == nil && m.route != nil && m.route.UploadStep
	}
	route := d.matchedRoute(r, d.stepped)
	return route != nil && route.UploadStep
}

// ConstantRoute reports whether the request reaches a route that declares a constant answer ([formats.Route.Constant], Q-ARCH-1500,
// ADR-907): the one answer of a fixed path that the dispatcher gives every caller of every repository name. The authentication stage
// asks it to read no credential of such a request (R-AUTH-001, Q-REPO-723), with the same match as [Dispatcher.APIKeyRoute], so the
// stage and the dispatcher agree on the route. A format without such a route costs a map lookup.
func (d *Dispatcher) ConstantRoute(r *http.Request) bool {
	route := d.matchedRoute(r, d.constant)
	return route != nil && route.Constant != nil
}

// QueryCredentialRefused reports whether the request's query names, below /api/<id>/ of its format, the parameter in which that
// format's clients have carried a credential ([formats.Descriptor.QueryCredential], formats/vsx.md Q-VSX-112): the authentication stage
// refuses it before it reads any credential. It reads the request line only and matches no route, so the refusal is the same for every
// path below the prefix, whatever repository or route it names. A format without the declaration costs a map lookup.
func (d *Dispatcher) QueryCredentialRefused(r *http.Request) bool {
	id, _, _ := splitPath(r.URL.EscapedPath())
	param := d.queryCredential[id]
	return param != "" && servedHere(r) && r.URL.Query().Has(param)
}

// servedHere reports whether the request's endpoint serves packages and the route family of its path (R-EP-005); without an endpoint
// in the context, it does.
func servedHere(r *http.Request) bool {
	ep := httpserver.EndpointFrom(r.Context())
	return ep == nil || (ep.Serves(config.SurfacePackages) && ep.ServesRequest(r.URL.Path))
}

// matchedRoute is the route the request reaches, or nil: the dispatcher's own match, which the stage asks before the dispatcher runs.
// It reads the request line only (the endpoint's surface, the prefix, the key shape, the clean path and the format's Match, the steps
// [Dispatcher.ServeHTTP] takes before the coarse check); whether the key names a repository of the format is decided after
// authentication, as on every route. flagged holds the IDs of the formats that have a route with the flag asked about.
func (d *Dispatcher) matchedRoute(r *http.Request, flagged map[string]bool) *formats.Route {
	id, addr, _, ok, _ := d.address(r.Method, r.URL.EscapedPath())
	f := d.formats[id]
	if !ok || f == nil || !flagged[id] {
		return nil
	}
	rest := addr.Rest
	if !servedHere(r) {
		return nil
	}
	if strings.HasPrefix(rest, "/") {
		return nil
	}
	if _, err := repository.CleanPath(cleanable(rest)); err != nil {
		return nil
	}
	route, _, err := f.Match(r.Method, rest)
	if err != nil {
		return nil
	}
	return route
}

// Prefixes returns the format IDs the dispatcher serves, sorted.
func (d *Dispatcher) Prefixes() []string {
	out := make([]string, 0, len(d.formats))
	for id := range d.formats {
		out = append(out, id)
	}
	sortStrings(out)
	return out
}

// Register mounts the prefix of every format with routes (R-ARCH-005): one pattern
// per format ID, the bare repository key too, and the subtree for the paths
// ServeMux would redirect (a//b, a/../b), which reach the dispatcher and answer 400
// invalid_path. No method is in the pattern: the format's Match answers 405 with
// Allow in its own shape. Each prefix also gets the error shape of its format.
// Every bound path a format declares is mounted as it is (R-EP-006, bound.go).
func (d *Dispatcher) Register(r *httpserver.Router) {
	for _, id := range d.Prefixes() {
		r.Handle("/api/"+id+"/{projectKey}/{repoKey}", d)
		r.Handle("/api/"+id+"/{projectKey}/{repoKey}/{rest...}", d)
		r.HandleUncleaned("/api/"+id+"/", d)
		registerShape(r, id, d.formats[id])
	}
	for _, p := range d.BoundPaths() {
		r.Handle(p, boundHandler{d: d, path: p, f: d.bound[p]})
	}
}

// ServeHTTP is the request path of R-ARCH-011 as far as the dispatcher owns it.
func (d *Dispatcher) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	id, addr, matrix, ok, matrixErr := d.address(r.Method, r.URL.EscapedPath())
	f := d.formats[id]
	if f == nil {
		httpserver.Problem(w, r, errs.E(errs.NotFound, errs.CodeNotFound, "No route matches the request path."))
		return
	}
	if matrixErr != nil { // a deploy's malformed matrix parameters (R-STOR-009), before anything is decided
		f.WriteError(w, r, matrixErr)
		return
	}
	if !ok {
		// A path with fewer than two segments below the prefix, or with a project or key that is none, names no
		// repository (a project of one segment is not an address).
		f.WriteError(w, r, errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "No repository has the requested name."))
		return
	}
	// <key>~cache addresses the cache view of remote repository <key> (R-REPO-032): the
	// request is decided and served on the remote repository itself.
	key, rest, cacheView := addr.Repo, addr.Rest, addr.CacheView
	// From here on a refusal can build links: it knows the repository and the base
	// URL (Q-ARCH-263).
	r = formats.WithRefusal(r, formats.Refusal{
		Format: f.Descriptor().ID, Name: key, CacheView: cacheView, BaseURL: strings.TrimSuffix(httpserver.InfoFrom(r.Context()).BaseURL, "/"),
	})
	fail := func(err error) { f.WriteError(w, r, err) }
	// The path is cleaned before authorization (R-ARCH-005): an escaped dot is as
	// dead as a dot, and an invalid path never reaches the decision point.
	if strings.HasPrefix(rest, "/") { // "/api/npm/key//x": an empty first segment
		fail(repository.InvalidPath(repository.PathEmptySegment, "the path has an empty segment"))
		return
	}
	cleaned, err := repository.CleanPath(cleanable(rest))
	if err != nil {
		fail(err)
		return
	}
	route, params, err := f.Match(r.Method, rest)
	if err != nil {
		fail(err)
		return
	}
	if route.Constant != nil {
		d.serveConstant(w, r, f, key, route)
		return
	}
	d.serveRoute(w, r, f, key, cacheView, routed{route: route, params: params, escaped: rest, cleaned: cleaned, matrix: matrix})
}

// serveConstant answers a route that declares a constant answer (Q-ARCH-1500, ADR-907): after the match and before the decision, the
// repository lookup and the class, so the answer is the same for every repository name whether it exists, is private, hidden or
// missing, and no step whose time depends on the repository runs. A constant that names a page redirects to it on the web interface of
// the request's endpoint, and is the format's 404 on one that names no page (Q-EP-112). The route is labelled for the request log and
// told to a Bastion's marking like every other (R-BAS-013), which marks it pass, since no decision computed a shape.
func (d *Dispatcher) serveConstant(w http.ResponseWriter, r *http.Request, f formats.Format, key qname.Repo, route *formats.Route) {
	ctx := r.Context()
	if d.o.Label != nil {
		d.o.Label(ctx, route.Name)
	}
	if obs := bastionmain.ObserverFrom(ctx); obs != nil {
		match := bastionmain.RouteMatch{
			Format: string(f.Descriptor().ID), Repo: key, Name: route.Name, Method: r.Method, Kind: route.Kind.String(), Action: route.Action,
		}
		if handled, err := obs.Matched(w, r, match); err != nil || handled {
			if err != nil {
				f.WriteError(w, r, err)
			}
			return
		}
	}
	if err := formats.ServeConstant(w, r, route, httpserver.InfoFrom(ctx).Page); err != nil {
		f.WriteError(w, r, err)
	}
}

// cleanable is the path CleanPath reads: the path as received, except that a first segment "." is dropped. An APT client reads the source
// line `deb <repository URL> ./` as the flat repository at the root and requests `<repository URL>/./InRelease`; a dot segment is
// refused everywhere else, but the root of a flat repository is named by it, so the format's Match is handed the path as received (it
// reads a leading "./" as the root directory and refuses any other dot segment) and the canonical path is the one below the dot
// (Q-ARCH-385, R-DEB-003). A second dot segment ("./.", "././x") stays in the path and is refused.
func cleanable(rest string) string {
	if tail, ok := strings.CutPrefix(rest, "./"); ok {
		return tail
	}
	return rest
}

// routed is a request after the match: the route, its parameters and the path below the repository segment, escaped as
// received and cleaned.
type routed struct {
	route   *formats.Route
	params  formats.Params
	escaped string
	cleaned repository.Cleaned
	// boundRepo is the repository the host is bound to when the match read the request on a host bound to the addressed repository
	// (R-OCI-029), the zero value otherwise: the registry root's match says it, a request below /api/<format>/ never is. It becomes
	// EndpointFacts.BoundRepo and, non-zero, EndpointFacts.Bound, so a format and the host's link builder read the address the way the
	// match and the enforcement point did, and never from the raw binding.
	boundRepo qname.Repo
	// marked is the route the raw handler marked a request of /files/ as for a Bastion before it handed it over
	// ([Dispatcher.ServeFiles]); nil for a request the dispatcher marks itself.
	marked *bastionmain.RouteMatch
	// toTarget says that the route is the deploy target's format's and the addressed repository may be a virtual repository of
	// another format whose deploy target it is ([Dispatcher.ServeDeploy], R-REPO-021).
	toTarget bool
	// matrix are the properties of a deploy's matrix parameters (formats.Request.Matrix), nil for none.
	matrix properties.Set
}

// serveRoute is the request path of R-ARCH-011 from the label of the matched route on: the Bastion's marking, the coarse
// check, the repository's lifecycle and class, the format's handler. The prefix /api/<format>/ and the registry root /v2/
// both end here, so a request is decided and served by one code path whatever its address. r carries the refusal context.
func (d *Dispatcher) serveRoute(w http.ResponseWriter, r *http.Request, f formats.Format, key qname.Repo, cacheView bool, m routed) {
	route, params, rest, cleaned := m.route, m.params, m.escaped, m.cleaned
	id := string(f.Descriptor().ID)
	fail := func(err error) { f.WriteError(w, r, err) }
	ctx := r.Context()
	if d.o.Label != nil {
		d.o.Label(ctx, route.Name)
	}
	// The Bastion marking stage learns the route here (R-BAS-013, R-BAS-014): it may refuse a write probe
	// in the format's shape or answer the request itself, before any decision or body read.
	obs := bastionmain.ObserverFrom(ctx)
	match := bastionmain.RouteMatch{
		Format: id, Repo: key, Name: route.Name, Method: r.Method, Kind: route.Kind.String(), Action: route.Action,
	}
	if m.marked != nil {
		// A read of /files/ is marked by the raw handler before it is handed over, so the Bastion's family table is the one of
		// /files/ (Q-ARCH-1172); it is not marked again, and the decision below is told with that marking.
		match = *m.marked
	} else if obs != nil {
		handled, err := obs.Matched(w, r, match)
		if err != nil {
			fail(err)
			return
		}
		if handled {
			return
		}
	}
	if route.Identity && edge.SubjectFrom(r).Anonymous {
		d.serveLogin(w, r, f, key, m)
		return
	}
	acc, err := edge.Resolve(ctx, d.o.Decider, edge.SubjectFrom(r), key)
	if err != nil { // 503 authz_stale, 412 authz_epoch_unknown
		fail(err)
		return
	}
	if err := d.decide(ctx, acc, key, m); err != nil {
		fail(err)
		return
	}
	if err := xetCeiling(ctx, route, params, key); err != nil {
		fail(err)
		return
	}
	if d.o.Writes != nil && route.Kind.RequestKind() == formats.KindWrite {
		if err := d.o.Writes.RefuseWrite(ctx); err != nil {
			fail(err)
			return
		}
	}
	repo, err := d.lookup(ctx, f, key, m.toTarget)
	if err != nil {
		fail(err)
		return
	}
	if cacheView && repo.Class != repository.Remote {
		fail(errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "No repository has the requested key."))
		return
	}
	if obs != nil {
		obs.Decided(r, bastionmain.RouteDecision{Match: match, Subject: acc.Subject, Index: acc.Index(), Class: string(repo.Class)})
	}
	rq := &formats.Request{
		Request: r, Repo: &repo, Route: route, Params: params, Path: cleaned, Escaped: rest,
		Subject: acc.Subject, Uploaders: edge.InternalCaller(ctx), Index: acc.Index(), Endpoint: d.endpointFacts(r, acc, key, m.boundRepo),
		Host: d.o.Host, Log: httpserver.Logger(ctx), CacheView: cacheView, SourceMaxBytes: bastionmain.SourceMaxBytes(ctx), Matrix: m.matrix,
	}
	defer d.o.Host.Begin(rq)()
	if !route.ServesClass(repo.Class) {
		target, err := d.redirectClass(ctx, f, rq)
		if err != nil {
			fail(err)
			return
		}
		rq.Repo = target
	}
	formats.ServeRoute(f, w, rq, caller.SessionAuthenticated(r))
}

// serveLogin answers an identity route, a client's own login, for a caller without a credential (Q-ARCH-14990): from the address alone.
// Nothing is decided and no repository is looked up, so the answer is the same for every name, and the handler gets the name and the
// format the path states and nothing of a record. A Bastion's marking hears no decision, as for a constant answer.
func (d *Dispatcher) serveLogin(w http.ResponseWriter, r *http.Request, f formats.Format, key qname.Repo, m routed) {
	ctx := r.Context()
	sub := edge.SubjectFrom(r)
	rq := &formats.Request{
		Request: r, Repo: &repository.Repository{Name: key, Format: string(f.Descriptor().ID)}, Route: m.route, Params: m.params,
		Path: m.cleaned, Escaped: m.escaped, Subject: sub, Uploaders: edge.InternalCaller(ctx), Endpoint: endpointOf(ctx, sub.Endpoint), Host: d.o.Host,
		Log: httpserver.Logger(ctx),
	}
	defer d.o.Host.Begin(rq)()
	formats.ServeRoute(f, w, rq, false)
}

// decide is the coarse check: the route's action on the repository, before any body is read and before the repository is looked up.
// The exposure ceiling of the subject's endpoint applies first (R-EP-013). A route that answers an anonymous caller gets that caller
// past the check on a host bound to the repository, and its handler decides what it shows (ADR-550). Below /api/<format>/ the caller
// chose the name: there it hears the challenge of every other route, so the answer tells no name that exists from one that does not
// (Q-ARCH-1602). An identity route asks only whether the caller may know the repository ([decideLogin]).
func (d *Dispatcher) decide(ctx context.Context, acc *edge.Access, key qname.Repo, m routed) error {
	if m.route.Identity {
		return decideLogin(ctx, acc, key)
	}
	dec := acc.Decide(ctx, authz.Coordinate{
		Repository: key, Kind: m.route.Kind.RequestKind(), Actions: []authz.Action{m.route.Action}, Part: partOf(m.route),
	})
	if dec.Allowed() || m.route.AnswersAnonymous && !m.boundRepo.IsZero() && dec.Outcome == authz.DenyUnauthenticated {
		return nil
	}
	return refused(ctx, dec)
}

// decideLogin decides the repository of a login for the subject the login's credential names (ADR-334, Q-ARCH-14990): a caller who logs
// in may hold no right on the repository yet, so a refusal that shows the repository passes; one that hides it answers as a name that
// does not exist, the endpoint's exposure included.
func decideLogin(ctx context.Context, acc *edge.Access, key qname.Repo) error {
	if acc.Sees(ctx, key) {
		return nil
	}
	// Decided again, so that this refusal is counted and audited as every hidden read is.
	return refused(ctx, acc.Decide(ctx, authz.Coordinate{Repository: key, Kind: authz.KindMetadata, Actions: []authz.Action{authz.Read}}))
}

// refused is the answer of a refusal. One of the decision point is a refused request of the subject; the challenge is none (R-LIM-008).
func refused(ctx context.Context, dec authz.Decision) error {
	if dec.Outcome == authz.DenyHidden || dec.Outcome == authz.DenyVisible {
		limits.FromContext(ctx).MarkRefused()
	}
	return dec.Err()
}

// LoginRepository decides and looks up the repository of a login whose credential is in the request's body (npm's legacy login,
// R-AUTH-035), as an identity route does for the credential of its header: ctx carries the principal of the presented credential, and
// the error is what the route answers. The decision takes an index of its own: the request began on the caller without a credential.
func (d *Dispatcher) LoginRepository(ctx context.Context, format string, key qname.Repo) error {
	f := d.formats[format]
	if f == nil {
		return errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "No repository has the requested key.")
	}
	acc, err := edge.Begin(ctx, d.o.Decider, edge.SubjectOf(ctx), key)
	if err != nil {
		return err
	}
	if err := decideLogin(ctx, acc, key); err != nil {
		return err
	}
	_, err = d.lookup(ctx, f, key, false)
	return err
}

// lookup is [Dispatcher.resolve] with what a request leaves behind: the refusal of the subject, the served repository, the request record.
func (d *Dispatcher) lookup(ctx context.Context, f formats.Format, key qname.Repo, toTarget bool) (repository.Repository, error) {
	repo, err := d.resolve(ctx, f, key, toTarget)
	if err != nil {
		// A repository that does not exist, asked for with a credential, is a refused request (R-LIM-008).
		if e, ok := errs.As(err); ok && e.Code == errs.CodeRepositoryNotFound && !caller.PrincipalFrom(ctx).Anonymous {
			limits.FromContext(ctx).MarkRefused()
		}
		return repository.Repository{}, err
	}
	if id, perr := strconv.ParseInt(repo.ID, 10, 64); perr == nil {
		limits.FromContext(ctx).Served(id)
	}
	// The request record names the repository and the format of every request on a protocol path (R-OPS-010, R-LIM-030).
	observability.RequestInfoFrom(ctx).SetRepo(key.String(), string(f.Descriptor().ID))
	return repo, nil
}

// resolve looks the repository up after the decision allowed the request (R-ARCH-011
// step 2): one being deleted, one of another format and a disabled one are not
// served. A repository of another format is a 404 repository_not_found like a missing
// one, whose message says that the repository is not of this format: the decision
// allowed the caller a request on the key, so the key is one the caller may name
// (Q-ARCH-263). One kind of route reaches it without that decision (Q-ARCH-1602): a route
// that answers an anonymous caller, on a bound host alone, where the caller names no key.
// toTarget accepts a
// virtual repository of another format whose deploy target is of this format: a write
// through /files/ is its target's ([Dispatcher.ServeDeploy]).
func (d *Dispatcher) resolve(ctx context.Context, f formats.Format, key qname.Repo, toTarget bool) (repository.Repository, error) {
	repo, err := d.o.Repos.ByName(ctx, key)
	if err != nil {
		return repository.Repository{}, err
	}
	switch {
	case repo.Lifecycle == repository.Deleting:
		return repository.Repository{}, errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "No repository has the requested key.")
	case repo.Upstream.Closed():
		// A system repository of the project upstream answers no client, administrators included: only the product's own work
		// reads it, in process (R-REPO-070, Q-REPO-380). It answers as a repository that does not exist. upstream/clamav answers
		// clients at its level while an administrator has switched its clients on (R-REPO-075).
		return repository.Repository{}, errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "No repository has the requested key.")
	case repo.Format != string(f.Descriptor().ID) && (!toTarget || writeFormat(repo) != string(f.Descriptor().ID)):
		name := f.Descriptor().DisplayName
		if name == "" {
			name = string(f.Descriptor().ID)
		}
		return repository.Repository{}, errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "The repository is not a "+name+" repository.")
	case repo.Disabled:
		return repository.Repository{}, errs.E(errs.NotFound, errs.CodeRepositoryDisabled, "The repository is disabled.")
	}
	return repo, nil
}

// redirectClass answers a route that the addressed repository's class does not
// serve: a write to a virtual repository, whatever kind of write, goes to its deploy
// target (R-REPO-021, 405 no_deploy_target without one); anything else is 405 with
// the methods the path does have for the class. The refusal names the class, so that
// a format words it in its own code (npm: npm_class_not_writable, R-NPM-005).
func (d *Dispatcher) redirectClass(ctx context.Context, f formats.Format, rq *formats.Request) (*repository.Repository, error) {
	if rq.Repo.Class == formats.Virtual && rq.Route.Kind.RequestKind() == formats.KindWrite {
		target, err := d.o.Host.Resolver().DeployTarget(ctx, rq)
		if err != nil {
			return nil, err
		}
		if target != nil && rq.Route.ServesClass(target.Class) {
			return target, nil
		}
	}
	return nil, errs.E(errs.MethodNotAllowed, errs.CodeMethodNotAllowed,
		"A "+string(rq.Repo.Class)+" repository does not serve this request.", errs.WithAllow(d.allowFor(f, rq)...),
		errs.WithExtension("repositoryClass", string(rq.Repo.Class)))
}

// allower is a format whose refusal of a class names methods of its own: a deploy through /files/ names what /files/ serves there.
type allower interface {
	allowOn(c formats.Class) []string
}

// allowFor lists the methods the path has a route for in the repository's class.
func (d *Dispatcher) allowFor(f formats.Format, rq *formats.Request) []string {
	if a, ok := f.(allower); ok {
		return a.allowOn(rq.Repo.Class)
	}
	var allow []string
	for _, r := range f.Routes() {
		if !r.ServesClass(rq.Repo.Class) {
			continue
		}
		if _, ok := routeMatcher(r)(rq.Escaped); ok {
			allow = append(allow, r.Method)
			if r.Method == http.MethodGet {
				allow = append(allow, http.MethodHead)
			}
		}
	}
	sortStrings(allow)
	return allow
}

func routeMatcher(r formats.Route) func(string) (formats.Params, bool) {
	if r.Match != nil {
		return r.Match
	}
	return formats.Template(r.Template)
}

// endpointFacts derives what a format reads of the request's endpoint from the
// listener's endpoint and the request's index, never from request data (C-17,
// Q-EP-20 (b)).
func (d *Dispatcher) endpointFacts(r *http.Request, acc *edge.Access, key, boundRepo qname.Repo) formats.EndpointFacts {
	facts := endpointOf(r.Context(), acc.Subject.Endpoint)
	facts.Bound, facts.BoundRepo = !boundRepo.IsZero(), boundRepo
	// A nil view stays a nil interface.
	view, fingerprint := edge.ExposureOf(r.Context(), d.o.Ceiling, acc.Index(), facts.Name, key)
	if facts.ExposureFingerprint = fingerprint; view != nil {
		facts.Exposure = view
	}
	return facts
}

// endpointOf is what the endpoint named name says of itself, without what it exposes of a repository.
func endpointOf(ctx context.Context, name string) formats.EndpointFacts {
	facts := formats.EndpointFacts{Name: name, CacheFill: true}
	if ep := httpserver.EndpointFrom(ctx); ep != nil {
		facts.Rules = ep.ExposureMode() == config.ExposureRules
		facts.CacheFill = ep.CacheFill()
		facts.HostRoot = ep.HostRoot
	}
	return facts
}

// address splits a request path below /api/ as splitPath does. For a format whose address takes matrix parameters after the repository
// key (catalog.Facts.MatrixParameters, storage.md R-STOR-009) it first cuts them from that segment: a PUT returns them as the properties
// of its deploy, and malformed ones as err (400); every other method ignores them and is served by the address without them
// (formats/maven.md Q-MVN-51). For every other format a key with ";" stays no key.
func (d *Dispatcher) address(method, escaped string) (id string, addr qname.Address, matrix properties.Set, ok bool, err error) {
	id, addr, ok = splitPath(escaped)
	if !d.matrixed[id] {
		return id, addr, nil, ok, nil
	}
	cut, set, err := properties.CutPathMatrix(escaped, 3)
	if method != http.MethodPut {
		set, err = nil, nil
	}
	id, addr, ok = splitPath(cut)
	return id, addr, set, ok, err
}

// splitPath cuts "/api/<id>/<project>/<key>[~cache][/<rest>]" into the format ID and the address, parsed by
// qname.ParseAddress (R-ARCH-005: the path is decoded exactly once, after it was split; the named segments
// hold no escape). ok is false when the path is no address; id is still the format ID where there is one.
func splitPath(escaped string) (id string, addr qname.Address, ok bool) {
	if tail, found := strings.CutPrefix(escaped, "/api/"); found {
		id, _, _ = strings.Cut(tail, "/")
	}
	addr, ok = qname.ParseAddress(escaped)
	if !ok || addr.Family != qname.FamilyAPI {
		return id, qname.Address{}, false
	}
	return addr.Format, addr, true
}

// partOf is the part of the repository a route reads (R-AUTHZ-034): the wiki for a route that serves only wiki content.
func partOf(route *formats.Route) authz.Part {
	if route.Wiki {
		return authz.PartWiki
	}
	return authz.PartArtifacts
}
