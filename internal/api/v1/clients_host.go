package v1

import (
	"context"
	"net/url"
	"slices"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/qname"
)

// clientsHost is the endpoint a format's clients reach a repository through, as the addresses of a client setup and of a guide name it
// (endpoints.md R-EP-005, Q-EP-64020): the endpoint of the request, another one, or none the caller may be told of.
type clientsHost struct {
	// other is the endpoint in place of the request's own; nil where the addresses are its own, and where there is none.
	other *config.ResolvedEndpoint
	// none says that the request's endpoint does not serve the family and that no other one can be named: a setup then has no address.
	none bool
}

// clientsHost picks it: the endpoint of the request where its configured surface holds the family of the format's address, whatever the
// process's role leaves of it, else the first endpoint of the installation that holds it, one that shows every repository before one
// with exposure rules, and one with rules only where they show the caller repo: for the zero name, the guide of a class, none with rules.
// An endpoint that takes a publish shows every repository, so the first of those takes one too (takesPublish).
func (s *Server) clientsHost(ctx context.Context, f formats.Format, repo qname.Repo) clientsHost {
	family := addressFamily(f)
	if ep := httpserver.EndpointFrom(ctx); ep == nil || slices.Contains(ep.ConfiguredSurface(), family) {
		return clientsHost{}
	}
	told := s.toldEndpoints(ctx)
	for _, e := range told {
		if takesPublish(e.Surface, e.Exposure, family) {
			return clientsHost{other: &e}
		}
	}
	for _, e := range told {
		h := clientsHost{other: &e}
		if e.Serves(family) && !repo.IsZero() && h.shows(ctx, repo) {
			return h
		}
	}
	return clientsHost{none: true}
}

// addressFamily is the route family of a format's address: files for a format whose protocol is the files address, else packages.
func addressFamily(f formats.Format) string {
	if f.Descriptor().ServedAtFiles() {
		return config.SurfaceFiles
	}
	return config.SurfacePackages
}

// toldEndpoints are the endpoints of the installation beside the request's own that an answer may name to the caller, in the order of
// the configuration (the default endpoint, then the others by name). One endpoint tells nobody unknown what another serves, so a caller
// who is not signed in is told of none, and so are the certificate subject and a caller through a Bastion, which know no other door. An
// endpoint with exposure rules serves an audience of its own and names no other to anybody. A token bound to endpoints opens no other
// one, so it is told of those alone (R-EP-011).
func (s *Server) toldEndpoints(ctx context.Context) []config.ResolvedEndpoint {
	sub := SubjectFrom(ctx)
	if sub.Anonymous || sub.ExposureRules || sub.Bastion != "" || sub.Kind == principal.KindCertificate {
		return nil
	}
	own := httpserver.EndpointFrom(ctx).Name()
	var out []config.ResolvedEndpoint
	for _, e := range s.o.Endpoints.Endpoints {
		if e.Name == own || endpointHost(e) == "" || sub.Scope != nil && len(sub.Scope.Endpoints) > 0 && !slices.Contains(sub.Scope.Endpoints, e.Name) {
			continue
		}
		out = append(out, e)
	}
	return out
}

// endpointHost is the host of an endpoint's base URL, with its port where the URL names one; "" without a base URL.
func endpointHost(e config.ResolvedEndpoint) string {
	u, err := url.Parse(e.BaseURL)
	if err != nil {
		return ""
	}
	return u.Host
}

// base is the base URL the addresses are built on; what names the operation in the 503 of an endpoint without one. Not asked where
// none is named.
func (h clientsHost) base(ctx context.Context, what string) (string, error) {
	if h.other != nil {
		return h.other.BaseURL, nil
	}
	return setupBase(ctx, what)
}

// takesPublish reports whether a publish at the addresses can arrive. On the request's own endpoint the decision point has answered it.
func (h clientsHost) takesPublish() bool {
	return !h.none && (h.other == nil || h.other.Exposure != config.ExposureRules)
}

// publish says what of the caller's right to publish an answer shows: whether its snippets publish, and whether a publish is left out
// that the caller may do with a client that has one (offered), because no host that can be named takes it.
func (h clientsHost) publish(may, offered bool) (shown, leftOut bool) {
	if h.takesPublish() {
		return may, false
	}
	return false, may && offered && !h.none
}

// boundHost is the host the endpoint binds to the repository (host_roots, R-EP-006), "" for none.
func (s *Server) boundHost(ctx context.Context, h clientsHost, repo qname.Repo) string {
	switch {
	case h.none:
		return ""
	case h.other == nil:
		return httpserver.BoundHost(ctx, repo)
	}
	return httpserver.BoundHostOf(*h.other, s.o.Packages.AdditionalBaseURLs, repo)
}

// endpoint is the name of the endpoint of the addresses, and rules whether it serves under exposure rules (R-EP-012); "" and false where
// there are no addresses.
func (h clientsHost) endpoint(ctx context.Context) (name string, rules bool) {
	switch {
	case h.none:
		return "", false
	case h.other != nil:
		return h.other.Name, h.other.Exposure == config.ExposureRules
	}
	sub := SubjectFrom(ctx)
	return sub.Endpoint, sub.ExposureRules
}

// personalTokens reports whether the named endpoint takes a personal access token bound to no endpoint (R-EP-010), as the page creates
// one; true where none is named.
func (h clientsHost) personalTokens() bool {
	return h.other == nil || !h.other.BoundTokensOnly && (len(h.other.TokenTypes) == 0 || slices.Contains(h.other.TokenTypes, string(token.TypePAT)))
}

// shows reports whether the caller reads the repository on the other endpoint; false without a decision point.
func (h clientsHost) shows(ctx context.Context, repo qname.Repo) bool {
	acc, ok := edge.AccessFrom(ctx)
	if !ok {
		return false
	}
	keys, err := h.readable(ctx, acc, []qname.Repo{repo})
	return err == nil && len(keys) == 1
}

// readable filters repositories to those the caller reads through the addresses.
func (h clientsHost) readable(ctx context.Context, acc *edge.Access, keys []qname.Repo) ([]qname.Repo, error) {
	if h.other == nil {
		return acc.Readable(ctx, keys)
	}
	return acc.ReadableThrough(ctx, *h.other, keys)
}

// readableAnonymously filters repositories to those a client reads through the addresses without a credential: none on an endpoint that
// admits no request without one (R-EP-010).
func (h clientsHost) readableAnonymously(ctx context.Context, acc *edge.Access, keys []qname.Repo) ([]qname.Repo, error) {
	if h.other == nil {
		return acc.ReadableAnonymously(ctx, keys)
	}
	return acc.ReadableAnonymouslyThrough(ctx, *h.other, keys)
}

// rep is the member host of the client setup and the guide; nil where the addresses are the request's own. publishLeftOut says that the
// caller may publish with the client and that no host takes it.
func (h clientsHost) rep(publishLeftOut bool) *gen.ClientsHost {
	if h.other == nil && !h.none {
		return nil
	}
	out := &gen.ClientsHost{PublishLeftOut: publishLeftOut, PersonalTokens: h.personalTokens()}
	if h.other != nil {
		host := endpointHost(*h.other)
		out.Name = &host
	}
	return out
}

// publishes reports whether the client has a template that publishes.
func publishes(templates []formats.SetupTemplate, client string) bool {
	return slices.ContainsFunc(templates, func(t formats.SetupTemplate) bool { return t.Client == client && t.Section == "publish" })
}
