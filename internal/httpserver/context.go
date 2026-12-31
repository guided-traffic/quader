package httpserver

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/qname"
)

type ctxKey int

const (
	keyRequestID ctxKey = iota
	keyInfo
	keyShapes
	keyAuthStage
)

// RequestInfo is what the chain resolves once per request (R-ARCH-005 step 5).
// No handler, format or job reads Host, X-Forwarded-* or Forwarded itself
// (R-ARCH-006).
type RequestInfo struct {
	// Peer is the TCP peer.
	Peer netip.Addr
	// Client is the address of the caller after the trusted-proxy rule.
	Client netip.Addr
	// UserAgent is the User-Agent header of the request, for the source of an audit
	// event (R-OPS-015); the chain fills it where it resolves the client address.
	UserAgent string
	// BaseURL is the origin generated URLs are built from, without a trailing
	// slash (R-OPS-005).
	BaseURL string
	// BaseURLSource is "config" when BaseURL comes from server.base_url or an
	// additional base URL, "request" when it was derived from the request
	// (development only).
	BaseURLSource string
	// UIBaseURL is the origin of the web interface, without a trailing slash: the
	// default endpoint serves it alone (endpoints.md Q-EP-13), so a request of a
	// further endpoint names its ui_base_url, server.base_url by default
	// (Q-EP-112), and every other request its own BaseURL. A link a protocol answer
	// hands a person to a screen is built on it.
	UIBaseURL string
	// NoPageLinks is true on a further endpoint whose ui_base_url is empty (endpoints.md Q-EP-112): its answers name no page
	// of the web interface, and it offers no login that opens one.
	NoPageLinks bool
	// Host is the effective host: the request's own host, or a forwarded host a
	// trusted peer sent. On an endpoint that checks hosts only a host of its set
	// counts as forwarded (R-EP-003). It is for the record; no decision reads it.
	Host string
	// HostLabel is the label a wildcard host matched (R-EP-003), "" otherwise.
	HostLabel string
	// RootRepository is the repository the effective host's root is bound to
	// (R-EP-006, Q-EP-76), the zero value when unbound. No route reads it in the MVP.
	RootRepository qname.Repo
	// ForwardedHostIgnored is true when a trusted peer sent a forwarded host
	// outside the endpoint's host set.
	ForwardedHostIgnored bool
	// Misdirected is true when the endpoint checks hosts and the effective host
	// is not in its set; the chain answers 421.
	Misdirected bool
	// Received is when step 5 took the request. The rate limits charge the
	// request to the window of this time, not of their own check (Q-HA-66).
	Received time.Time
}

// Page is the address of a screen of the web interface on UIBaseURL (qname.Page,
// endpoints.md Q-EP-111); outside the chain the path alone; "" where the endpoint
// names no page (NoPageLinks, Q-EP-112), and the caller leaves the link out.
func (i RequestInfo) Page(route string) string {
	if i.NoPageLinks {
		return ""
	}
	return qname.Page(i.UIBaseURL, route)
}

// InfoFrom returns the resolved request information; the zero value outside the
// chain.
func InfoFrom(ctx context.Context) RequestInfo {
	v, _ := ctx.Value(keyInfo).(RequestInfo)
	return v
}

// RequestID returns the request's ID, the trace ID the client receives as
// X-Request-Id. It is empty outside the chain.
func RequestID(ctx context.Context) string {
	v, _ := ctx.Value(keyRequestID).(string)
	return v
}

// Logger returns the request-scoped logger, or a discarding one outside the chain. The chain keeps it under the key of
// observability.ContextWithLogger, so code that may not import this package (a format) finds the same logger.
func Logger(ctx context.Context) *slog.Logger {
	return observability.LoggerFrom(ctx)
}

// WithClient returns ctx whose resolved request information names client as the caller's address. The check
// operation of the Bastion interface uses it to run a credential through the authentication stage on behalf
// of the caller the Bastion serves: the failed-credential throttle and the audit events of the stage then
// apply to that address and not to the Bastion's (R-BAS-011).
func WithClient(ctx context.Context, client netip.Addr) context.Context {
	info := InfoFrom(ctx)
	info.Client = client
	return context.WithValue(ctx, keyInfo, info)
}

// WithResolved returns ctx whose resolved request information is info, as a resolver with another set of trusted
// proxies computed it for the same request; the user agent and the time step 5 took the request stay. The
// recognition of a Bastion request uses it once the Bastion token was checked: the forwarded headers then count
// with the Bastions' egress addresses trusted, for that request only (R-BAS-017).
func WithResolved(ctx context.Context, info RequestInfo) context.Context {
	old := InfoFrom(ctx)
	info.UserAgent, info.Received = old.UserAgent, old.Received
	return context.WithValue(ctx, keyInfo, info)
}

// Problem renders err as problem+json with the request's ID and logger
// (R-ARCH-023, R-API-009).
//
// A path that has an error shape of its own (Router.HandleErrorShape: a format's
// protocol answers in its own body and with its own challenge) is rendered by it,
// so a refusal of the chain's own stages - authentication, the host check, the
// in-flight limit, a rate limit - reaches a package client in the form it parses
// (R-ARCH-023, Q-ARCH-214).
//
// The error a handler ends with after [Bound] cut it off is an answer nobody gets: it is logged at debug level, beside the cut's own
// line, and nothing is written.
func Problem(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(context.Cause(r.Context()), ErrHandlerTimeout) {
		errs.LogDropped(Logger(r.Context()), r, RequestID(r.Context()), err, "the handler ended after its bound")
		return
	}
	if sh := shapeFor(r); sh != nil {
		sh(w, r, err)
		return
	}
	errs.Write(w, r, PackageChallenge(r, err), RequestID(r.Context()), Logger(r.Context()))
}

// PackageChallenge gives the 401 that the decision point answers to a caller without a credential the challenge of the route's
// family (R-AUTH-002, Q-AUTH-173, Q-AUTH-235): Basic on the package and raw-file routes, which package clients answer with their
// configured credentials, and Bearer everywhere else and for a browser. The decision point does not know the route; the default
// endpoint admits a request without a credential (R-EP-010), so a refused read on a package route reaches here as often as the
// stage's own 401 did. Problem applies it to a path without an error shape; the format dispatcher applies it to every error a
// format renders, the chain's refusals that reach the format's shape included.
func PackageChallenge(r *http.Request, err error) error {
	e, ok := errs.As(err)
	if !ok || e.Kind != errs.Unauthenticated || e.Challenge != "Bearer" {
		return err
	}
	p := r.URL.Path
	pkg := strings.HasPrefix(p, "/files/") || (strings.HasPrefix(p, "/api/") && !strings.HasPrefix(p, "/api/v1/"))
	if !pkg || r.Header.Get("Sec-Fetch-Mode") != "" || r.Header.Get("Sec-Fetch-Dest") != "" {
		return err
	}
	c := *e
	c.Challenge = `Basic realm="quader"`
	return &c
}

// shapeFor returns the error shape of the request's path, nil for none. A path of a family the endpoint does not serve has none,
// also below a format's prefix (npm's exchange on packages): it answers as every path without a route does (R-ARCH-005).
func shapeFor(r *http.Request) ShapeFunc {
	sh, _ := r.Context().Value(keyShapes).(*shapeTable)
	if sh == nil {
		return nil
	}
	if ep := EndpointFrom(r.Context()); ep != nil && !ep.ServesRequest(r.URL.Path) {
		return nil
	}
	return sh.forPath(r.URL.Path)
}

// CodeServerBusy is the problem code of the in-flight limit (R-ARCH-005 step 4).
const CodeServerBusy = errs.CodeServerBusy
