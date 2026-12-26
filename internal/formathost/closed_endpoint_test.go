package formathost

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
)

// endpointContext is the context of a request on the named endpoint of srv, as the endpoint's chain hands it to the stages.
func endpointContext(t *testing.T, srv config.Server, name string) context.Context {
	t.Helper()
	var ctx context.Context
	for _, r := range srv.ResolveEndpoints() {
		if r.Name != name {
			continue
		}
		ep, err := httpserver.NewEndpoint(r, nil)
		if err != nil {
			t.Fatal(err)
		}
		httpserver.Chain{
			Router: httpserver.NewEndpointRouter(ep), Endpoint: ep,
			Authenticate: caller.Stage(func(r *http.Request) (caller.Principal, error) {
				ctx = r.Context()
				return caller.AnonymousPrincipal(), nil
			}),
		}.Handler().ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	}
	if ctx == nil {
		t.Fatalf("no request reached the stages of endpoint %s", name)
	}
	return ctx
}

// TestR_AUTH_037_AClosedEndpointAuthorizesNoAnonymousSubject: on an endpoint that admits no request without a credential the host refuses
// the anonymous subject as unauthenticated whatever the decision point allows, and asks it nothing; a caller with a credential, and the
// anonymous subject on an open endpoint, are decided as before. Unit, microseconds.
func TestR_AUTH_037_AClosedEndpointAuthorizesNoAnonymousSubject(t *testing.T) {
	closed := false
	for _, c := range []struct {
		what      string
		srv       config.Server
		anonymous bool
		allowed   bool
	}{
		{"anonymous on a closed endpoint", config.Server{Endpoints: map[string]config.Endpoint{"default": {Auth: config.EndpointAuth{Anonymous: &closed}}}}, true, false},
		{"a caller with a credential on a closed endpoint", config.Server{Endpoints: map[string]config.Endpoint{"default": {Auth: config.EndpointAuth{Anonymous: &closed}}}}, false, true},
		{"anonymous on an open endpoint", config.Server{}, true, true},
	} {
		d := &fakeDecider{} // allows everything
		rq := testRequest(formats.Computed)
		rq.Subject = authz.Subject{Anonymous: c.anonymous, Endpoint: "default"}
		err := newTestHost(t, d).Authorize(endpointContext(t, c.srv, "default"), rq, formats.Target{Path: "x", Actions: []formats.Action{formats.ActionRead}})
		if c.allowed && err != nil || !c.allowed && errs.KindOf(err) != errs.Unauthenticated {
			t.Errorf("%s: %v, want allowed %v", c.what, err, c.allowed)
		}
		if asked := d.got.Path != ""; asked != c.allowed {
			t.Errorf("%s: the decision point was asked: %v", c.what, asked)
		}
	}
}
