package auth

import (
	"context"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/errs"
)

// The token without a scheme that Cargo and RubyGems send (R-CARGO-009, R-GEMS-008, ADR-693, ADR-740). The stage reads
// "Authorization: <token>" only where EndpointRules.SchemeRoute says the request reaches a route that declares the bare token; the
// tests stand the dispatcher's answer in with a path list, beside a Galaxy route that declares the scheme Token. RubyGems declares it
// on its push and not on its reads.

const (
	cargoIndex   = "/api/cargo/web/cargo-local/ac/me/acme_core"
	cargoPublish = "/api/cargo/web/cargo-local/api/v1/crates/new"
	gemsPush     = "/api/rubygems/web/gems-local/api/v1/gems"
	gemsInfo     = "/api/rubygems/web/gems-local/info/rack"
)

var schemePaths = map[string]Scheme{
	"GET " + cargoIndex: SchemeBare, "PUT " + cargoPublish: SchemeBare, "POST " + gemsPush: SchemeBare, "GET " + galaxyRead: SchemeToken,
}

// schemeRules are the default endpoint's rules with the routes above, counting how often the stage asked.
func schemeRules(asked *atomic.Int64) EndpointRules {
	ep := defaultRules()
	ep.SchemeRoute = func(r *http.Request) Scheme {
		if asked != nil {
			asked.Add(1)
		}
		return schemePaths[r.Method+" "+r.URL.Path]
	}
	return ep
}

// everyLookup counts every question to the token validator, a value that fails the syntax included, so a count of zero shows that
// the stage refused a value before any lookup.
type everyLookup struct {
	*fakeTokens
	n atomic.Int64
}

func (e *everyLookup) Validate(ctx context.Context, raw string) (token.Info, error) {
	e.n.Add(1)
	return e.fakeTokens.Validate(ctx, raw)
}

func (e *everyLookup) Check(ctx context.Context, raw string, req token.Request) (token.Info, error) {
	e.n.Add(1)
	return e.fakeTokens.Check(ctx, raw, req)
}

// TestR_CARGO_009_ABareTokenIsAQuaderTokenOnlyOnARouteThatDeclaresIt: a well-formed token without a scheme is the token, method
// bare_token, on a route that declares the bare token; on any other route, a Galaxy route and the management API included, it is
// unsupported_scheme without a lookup; on a declaring route a value that fails the syntax is malformed, again without a lookup. Bearer
// and Basic keep working there, and the scheme Token is no credential there.
func TestR_CARGO_009_ABareTokenIsAQuaderTokenOnlyOnARouteThatDeclaresIt(t *testing.T) {
	c := newAPIKeyCast(t)
	flipped := c.pat[:len(c.pat)-1] + map[bool]string{true: "1", false: "0"}[c.pat[len(c.pat)-1] == '0']
	for _, tc := range []struct {
		name         string
		method, path string
		header       string
		rules        EndpointRules
		wantMethod   Method // "" a rejection
		wantReason   string // the reason a rejection is counted under
		lookups      int64
	}{
		{"a token on a declared GET route", "GET", cargoIndex, c.pat, schemeRules(nil), MethodBareToken, "", 1},
		{"a token on the declared publish route", "PUT", cargoPublish, c.sat, schemeRules(nil), MethodBareToken, "", 1},
		{"Bearer keeps working on a declared route", "GET", cargoIndex, "Bearer " + c.pat, schemeRules(nil), MethodBearer, "", 1},
		{"a Basic user name is ignored on a declared route", "GET", cargoIndex, basic("cargo", c.pat), schemeRules(nil), MethodBasic, "", 1},
		{"a revoked token is refused after its lookup", "GET", cargoIndex, c.revoked, schemeRules(nil), "", "revoked", 1},
		{"a token with a wrong checksum is malformed", "GET", cargoIndex, flipped, schemeRules(nil), "", "malformed", 0},
		{"a JWT is malformed", "GET", cargoIndex, "eyJhbGciOiJSUzI1NiJ9.eyJzdWIiOiJ4In0.c2ln", schemeRules(nil), "", "malformed", 0},
		{"the scheme Token is no credential on a Cargo route", "GET", cargoIndex, "Token " + c.pat, schemeRules(nil), "", "unsupported_scheme", 0},
		{"a token on a route of another format", "GET", otherFormat, c.pat, schemeRules(nil), "", "unsupported_scheme", 0},
		{"a token on a route that declares the scheme Token", "GET", galaxyRead, c.pat, schemeRules(nil), "", "unsupported_scheme", 0},
		{"a token on the management API", "GET", "/api/v1/users/me", c.pat, schemeRules(nil), "", "unsupported_scheme", 0},
		{"without the declaration anywhere", "GET", cargoIndex, c.pat, defaultRules(), "", "unsupported_scheme", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reg := prometheus.NewRegistry()
			m, err := principal.NewMetrics(reg)
			if err != nil {
				t.Fatal(err)
			}
			v := &everyLookup{fakeTokens: c.ft}
			s := New(Options{Tokens: v, Uses: c.ft, Principals: fakeStore{}, BasicEnabled: true, Metrics: m})
			res, err := s.Authenticate(req(tc.method, tc.path, "Authorization", tc.header), tc.rules)
			if v.n.Load() != tc.lookups {
				t.Errorf("the validator was asked %d times, want %d", v.n.Load(), tc.lookups)
			}
			if tc.wantMethod == "" {
				wantErr(t, err, 401, errs.CodeInvalidToken)
				// A header the route does not read is no method's; one it reads is counted as a bare token's.
				label := MethodBareToken
				if tc.wantReason == "unsupported_scheme" {
					label = MethodNone
				}
				if got := attempts(t, reg); got[string(label)+"/failure/"+tc.wantReason] != 1 || len(got) != 1 {
					t.Errorf("quader_auth_attempts_total: %v, want %s/failure/%s", got, label, tc.wantReason)
				}
				return
			}
			if err != nil || res.Principal.Name != "alice" || res.Credential.Method != tc.wantMethod {
				t.Fatalf("%+v %v", res, err)
			}
			if got := attempts(t, reg); got[string(tc.wantMethod)+"/success/"] != 1 {
				t.Errorf("quader_auth_attempts_total: %v", got)
			}
		})
	}
}

// TestR_GEMS_008_ABareTokenIsReadOnRubyGemsPushAndNotOnItsReads: the bare token is a format's declaration, not Cargo's: on
// RubyGems' push it is the token with the same method bare_token, counted under it; on RubyGems' info file, a read that declares no
// scheme, it is unsupported_scheme without a lookup.
func TestR_GEMS_008_ABareTokenIsReadOnRubyGemsPushAndNotOnItsReads(t *testing.T) {
	c := newAPIKeyCast(t)
	for _, tc := range []struct {
		name, method, path string
		want               Method
		label              string
		lookups            int64
	}{
		{"the push", "POST", gemsPush, MethodBareToken, "bare_token/success/", 1},
		{"the info file", "GET", gemsInfo, MethodNone, "/failure/unsupported_scheme", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reg := prometheus.NewRegistry()
			m, err := principal.NewMetrics(reg)
			if err != nil {
				t.Fatal(err)
			}
			v := &everyLookup{fakeTokens: c.ft}
			s := New(Options{Tokens: v, Uses: c.ft, Principals: fakeStore{}, BasicEnabled: true, Metrics: m})
			res, err := s.Authenticate(req(tc.method, tc.path, "Authorization", c.pat), schemeRules(nil))
			if v.n.Load() != tc.lookups {
				t.Errorf("the validator was asked %d times, want %d", v.n.Load(), tc.lookups)
			}
			if tc.want == MethodNone {
				wantErr(t, err, 401, errs.CodeInvalidToken)
			} else if err != nil || res.Credential.Method != tc.want {
				t.Fatalf("%+v %v", res, err)
			}
			if got := attempts(t, reg); got[tc.label] != 1 || len(got) != 1 {
				t.Errorf("quader_auth_attempts_total: %v, want %s", got, tc.label)
			}
		})
	}
}

// TestR_CARGO_009_TheRouteIsAskedOnlyForAHeaderWithoutAScheme: the stage asks the dispatcher's match at most once, and only for a
// header without a scheme or with the scheme Token; Bearer, Basic and a request without the header pay nothing for it.
func TestR_CARGO_009_TheRouteIsAskedOnlyForAHeaderWithoutAScheme(t *testing.T) {
	c := newAPIKeyCast(t)
	s := newStage(c.ft, Options{})
	for _, tc := range []struct {
		name   string
		header []string
		want   int64
	}{
		{"no header", nil, 0},
		{"a Bearer token", []string{"Authorization", "Bearer " + c.pat}, 0},
		{"a Basic credential", []string{"Authorization", basic("u", c.pat)}, 0},
		{"an unknown scheme", []string{"Authorization", "Digest " + c.pat}, 0},
		{"a token without a scheme", []string{"Authorization", c.pat}, 1},
		{"a Token header", []string{"Authorization", "Token " + c.pat}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var asked atomic.Int64
			_, _ = s.Authenticate(req("GET", cargoIndex, tc.header...), schemeRules(&asked))
			if asked.Load() != tc.want {
				t.Fatalf("the route was asked %d times, want %d", asked.Load(), tc.want)
			}
		})
	}
}

// attempts reads quader_auth_attempts_total as method/outcome/reason.
func attempts(t *testing.T, reg *prometheus.Registry) map[string]float64 {
	t.Helper()
	mfs, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]float64{}
	for _, mf := range mfs {
		if mf.GetName() != "quader_auth_attempts_total" {
			continue
		}
		for _, x := range mf.GetMetric() {
			labels := map[string]string{}
			for _, l := range x.GetLabel() {
				labels[l.GetName()] = l.GetValue()
			}
			got[labels["method"]+"/"+labels["outcome"]+"/"+labels["reason"]] += x.GetCounter().GetValue()
		}
	}
	return got
}
