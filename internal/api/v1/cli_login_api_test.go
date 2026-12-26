package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/auth/clilogin"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_AUTH_034_TheApprovalPageWarnsOfAnotherNetworkNotOfAnotherFamily: addressDiffers of the approval page's record compares the
// browser's address with the starting one by the poll binding's network (Q-AUTH-692): another address of the same /24 and an IPv6
// browser beside IPv4 npm warn of nothing, another /24 does. No database; microseconds.
func TestR_AUTH_034_TheApprovalPageWarnsOfAnotherNetworkNotOfAnotherFamily(t *testing.T) {
	b := clilogin.NewBinding(config.CLIPollBinding{Mode: "network", IPv4Prefix: 24, IPv6Prefix: 56})
	rec := clilogin.Record{Kind: "npm", Status: clilogin.StatusPending, RequestedAddr: "198.51.100.10", CreatedAt: time.Now(), ExpiresAt: time.Now().Add(time.Minute)}
	for _, c := range []struct {
		viewer string
		want   bool
	}{
		{"198.51.100.10", false},
		{"198.51.100.77", false},
		{"2001:db8::1", false},
		{"203.0.113.7", true},
	} {
		r := httptest.NewRequest("GET", "/api/v1/auth/cli-logins/pub", nil)
		r = r.WithContext(httpserver.WithResolved(r.Context(), httpserver.RequestInfo{Client: netip.MustParseAddr(c.viewer), BaseURL: "https://quader.example.com"}))
		got := cliLoginBody(r, b, "pub", rec)
		if got.AddressDiffers != c.want || got.ViewerAddress == nil || *got.ViewerAddress != c.viewer {
			t.Errorf("the browser at %s: addressDiffers %v (viewer %v), want %v", c.viewer, got.AddressDiffers, got.ViewerAddress, c.want)
		}
	}
}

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
			Authenticate: httpcaller.Stage(func(r *http.Request) (httpcaller.Principal, error) {
				ctx = r.Context()
				return httpcaller.AnonymousPrincipal(), nil
			}),
		}.Handler().ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	}
	if ctx == nil {
		t.Fatalf("no request reached the stages of endpoint %s", name)
	}
	return ctx
}

// TestR_AUTH_036_AnEndpointThatRefusesTheTokenOffersNoBrowserLogin: the device grant and the authorization code login answer 400
// unauthorized_client with the reason, before they start a login, on an endpoint that names no page of the web interface for the
// approval or would refuse the token the login mints (endpoints.md Q-EP-113). No database; microseconds.
func TestR_AUTH_036_AnEndpointThatRefusesTheTokenOffersNoBrowserLogin(t *testing.T) {
	s := &Server{}
	s.o.Auth.CLILogin = new(clilogin.Service)
	further := func(ui *string, types ...string) config.Endpoint {
		return config.Endpoint{
			Listen: ":8443", BaseURL: "https://registry.example.com", UIBaseURL: ui, Surface: []string{"api"}, Auth: config.EndpointAuth{TokenTypes: types},
		}
	}
	for why, ep := range map[string]config.Endpoint{
		"names no page of the web interface": further(ptr(""), "pat"),
		"takes no personal access token":     further(nil, "sat"),
		"takes only tokens bound to it":      further(nil, "pat"),
	} {
		ctx := endpointContext(t, config.Server{BaseURL: "https://quader.example.com", Endpoints: map[string]config.Endpoint{"e": ep}}, "e")
		for name, call := range map[string]func(http.ResponseWriter){
			"device": func(w http.ResponseWriter) {
				r := httptest.NewRequestWithContext(ctx, "POST", "/api/v1/auth/device/authorize", strings.NewReader("client_id=quader-cli"))
				r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				s.AuthorizeDevice(w, r)
			},
			"authorization code": func(w http.ResponseWriter) {
				s.AuthorizeCode(w, httptest.NewRequestWithContext(ctx, "GET", "/api/v1/auth/code/authorize?response_type=code&client_id=terraform-cli", nil), gen.AuthorizeCodeParams{})
			},
		} {
			w := httptest.NewRecorder()
			call(w)
			if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"error":"unauthorized_client"`) || !strings.Contains(w.Body.String(), why) {
				t.Errorf("%s: %d %s, want the reason %q", name, w.Code, w.Body, why)
			}
		}
	}
}

// sees decides that the caller sees the repositories it names, by key, and hides every other.
type sees struct {
	authz.Decider
	keys []string
}

func (sees) Begin(context.Context, authz.Subject, ...qname.Repo) (*authz.Index, error) {
	return nil, nil
}

func (d sees) MayPopulateOn(_ context.Context, _ *authz.Index, _ authz.Subject, c authz.Coordinate) authz.Decision {
	if slices.Contains(d.keys, c.Repository.Key) {
		return authz.Decision{Outcome: authz.DenyVisible}
	}
	return authz.Decision{Outcome: authz.DenyHidden}
}

// TestR_AUTH_034_TheRecordSaysWhetherTheAddressNamesARegistry: registryFound is true for an enabled npm repository the approver sees,
// false alike for a missing, a hidden, a disabled one and one of another format, and null for a decided login; the registry's URL is on
// the host the login started at, not on the browser's. No database; microseconds.
func TestR_AUTH_034_TheRecordSaysWhetherTheAddressNamesARegistry(t *testing.T) {
	repo := func(key, format string, disabled bool) repository.Repository {
		return repository.Repository{Name: qname.Repo{Project: "it", Key: key}, Format: format, Class: repository.Local, Disabled: disabled}
	}
	s := &Server{}
	s.o.Repositories.Authz = sees{keys: []string{"npm-local", "npm-off", "oci-local", "missing"}}
	s.o.Repositories.Reader = fakeReader{repos: map[string]repository.Repository{
		"npm-local": repo("npm-local", "npm", false), "npm-off": repo("npm-off", "npm", true),
		"npm-hidden": repo("npm-hidden", "npm", false), "oci-local": repo("oci-local", "oci", false),
	}}
	read := func(key, status string) gen.CliLogin {
		t.Helper()
		r := httptest.NewRequest("GET", "/api/v1/auth/cli-logins/pub", nil)
		r = r.WithContext(httpserver.WithResolved(r.Context(), httpserver.RequestInfo{BaseURL: "https://quader.example.com"}))
		w := httptest.NewRecorder()
		s.writeCliLogin(w, r, clilogin.Approver{Finds: s.findsNpmRegistry}, clilogin.Binding{}, "pub", clilogin.Record{
			Kind: clilogin.KindNpm, Status: status, Registry: "it/" + key, Host: "registry.example.com:8443",
		})
		var out gen.CliLogin
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != http.StatusOK {
			t.Fatalf("%s: %d %s %v", key, w.Code, w.Body, err)
		}
		return out
	}
	for key, want := range map[string]bool{"npm-local": true, "missing": false, "npm-hidden": false, "npm-off": false, "oci-local": false} {
		got := read(key, clilogin.StatusPending)
		if got.RegistryFound == nil || *got.RegistryFound != want {
			t.Errorf("%s: registryFound %v, want %v", key, got.RegistryFound, want)
		}
		if url := "https://registry.example.com:8443/api/npm/it/" + key + "/"; got.RegistryUrl == nil || *got.RegistryUrl != url {
			t.Errorf("%s: registryUrl %v, want %s", key, got.RegistryUrl, url)
		}
	}
	if got := read("npm-local", clilogin.StatusDenied); got.RegistryFound != nil {
		t.Errorf("a decided login: registryFound %v, want null", *got.RegistryFound)
	}
}
