package v1

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/auth/oidc"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
)

type fakeLogin struct{ password oidc.PasswordStatus }

func (fakeLogin) LoginOptions(bool) oidc.LoginOptions { return oidc.LoginOptions{} }
func (fakeLogin) BreakGlassRPID() string              { return "quader.example.com" }
func (f fakeLogin) BreakGlassPassword(context.Context) (oidc.PasswordStatus, error) {
	return f.password, nil
}

func breakGlassStatus(t *testing.T, cfg config.AuthBreakGlass, login LoginService) map[string]any {
	t.Helper()
	return settingsStatus(t, config.Auth{BreakGlass: cfg}, login)["breakGlass"].(map[string]any)
}

// settingsStatus is the read-only status of GET /api/v1/settings/auth under the configuration a.
func settingsStatus(t *testing.T, a config.Auth, login LoginService) map[string]any {
	t.Helper()
	reg, err := cache.NewRegistry(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	a.Tokens.CacheTTL = 15 * time.Second
	s := &Server{o: Options{Auth: AuthServices{
		Config: a, Login: login,
		Settings: token.NewSettingsStore(token.SettingsOptions{Cache: reg, Tokens: a.Tokens}),
	}}}
	out, err := s.authSettings(httptest.NewRequestWithContext(context.Background(), "GET", "/api/v1/settings/auth", nil), token.Settings{})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m["status"].(map[string]any)
}

func TestR_AUTH_040_TheStatusCarriesTheBastionTokensLifetime(t *testing.T) {
	t.Run("R-AUTH-040 R-BAS-004 the default and the ceiling of a Bastion token's lifetime, from the configuration", func(t *testing.T) {
		var a config.Auth
		a.Tokens.BST.DefaultTTL, a.Tokens.BST.MaxTTL = 8760*time.Hour, 9480*time.Hour
		got, _ := settingsStatus(t, a, nil)["bastionTokens"].(map[string]any)
		if got["defaultTTLSeconds"] != float64(31_536_000) || got["maxTTLSeconds"] != float64(34_128_000) || len(got) != 2 {
			t.Fatalf("status.bastionTokens = %v", got)
		}
	})
}

func TestR_AUTH_040_BreakGlassStatusNamesTheMissingPassword(t *testing.T) {
	enabled := func(file string) config.AuthBreakGlass {
		return config.AuthBreakGlass{Enabled: true, Username: "admin", PasswordFile: file}
	}
	for _, tc := range []struct {
		name  string
		cfg   config.AuthBreakGlass
		login LoginService
		want  string
	}{
		{"enabled without a password file", enabled(""), fakeLogin{password: oidc.PasswordNotConfigured}, "not_configured"},
		{"enabled without a password file and without a login service", enabled(""), nil, "not_configured"},
		{"a password file the replica could not use", enabled("/run/secrets/bg"), fakeLogin{password: oidc.PasswordUnusable}, "unusable"},
		{"a usable password", enabled("/run/secrets/bg"), fakeLogin{password: oidc.PasswordOK}, "ok"},
		{"a password another replica replaced", enabled("/run/secrets/bg"), fakeLogin{password: oidc.PasswordSuperseded}, "superseded"},
		{"a file and no login service to check it", enabled("/run/secrets/bg"), nil, "unusable"},
		{"the account is disabled", config.AuthBreakGlass{Username: "admin"}, fakeLogin{password: oidc.PasswordNotApplicable}, "not_applicable"},
	} {
		t.Run("R-AUTH-040 "+tc.name, func(t *testing.T) {
			got := breakGlassStatus(t, tc.cfg, tc.login)
			if got["passwordStatus"] != tc.want {
				t.Fatalf("status.breakGlass = %v, want passwordStatus %q", got, tc.want)
			}
		})
	}
}

func TestR_AUTH_048_TheStatusListsTheDeclaredSecurityKeys(t *testing.T) {
	cfg := config.AuthBreakGlass{Enabled: true, Username: "admin", PasswordFile: "/run/secrets/bg", SecurityKeys: []config.AuthSecurityKey{{
		Name: "safe-a", CredentialID: "AAEC", PublicKey: "MCowBQYDK2VwAyEAGb9ECWmEzf6FQbrBZ9w7lshQhqowtrbLDFw4rXAxZuE=",
	}}}
	t.Run("R-AUTH-048 the RP ID and each key's name, credential ID and algorithm, and nothing else of the key", func(t *testing.T) {
		got := breakGlassStatus(t, cfg, fakeLogin{password: oidc.PasswordOK})
		keys, _ := got["securityKeys"].([]any)
		if got["rpId"] != "quader.example.com" || len(keys) != 1 {
			t.Fatalf("%v", got)
		}
		k := keys[0].(map[string]any)
		if k["name"] != "safe-a" || k["credentialId"] != "AAEC" || k["algorithm"] != "EdDSA" || len(k) != 3 {
			t.Fatalf("%v", k)
		}
	})
	t.Run("R-AUTH-048 without a key the list is empty, never null", func(t *testing.T) {
		got := breakGlassStatus(t, config.AuthBreakGlass{Enabled: true, Username: "admin"}, nil)
		if keys, ok := got["securityKeys"].([]any); !ok || len(keys) != 0 || got["rpId"] != nil {
			t.Fatalf("%v", got)
		}
	})
}

func TestR_AUTH_040_TheETagFollowsTheStatusAndAWriteTakesOnlyTheRevision(t *testing.T) {
	var a, b gen.AuthSettingsStatus
	b.BreakGlass.PasswordStatus = gen.AuthSettingsStatusBreakGlassPasswordStatusNotConfigured
	if settingsETag(7, a) == settingsETag(7, b) {
		t.Fatal("a change of the status left the ETag as it was: a client would be told 304 about a stale status")
	}
	again := a
	if settingsETag(7, a) != settingsETag(7, again) || settingsETag(7, a) == settingsETag(8, a) {
		t.Fatal("the tag must be stable for one revision and status, and move with the revision")
	}
	for _, tc := range []struct {
		ifMatch string
		want    int64
	}{{settingsETag(7, b), 7}, {`"7"`, 7}, {"*", errs.AnyRevision}, {`"junk-x"`, 0}} {
		r := httptest.NewRequestWithContext(context.Background(), "PATCH", "/", nil)
		r.Header.Set("If-Match", tc.ifMatch)
		pre, err := ParseIfMatch(r)
		if err != nil || settingsRevision(pre) != tc.want {
			t.Errorf("If-Match %s: revision %d (%v), want %d", tc.ifMatch, settingsRevision(pre), err, tc.want)
		}
	}
	if settingsRevision(Precondition{}) != errs.AnyRevision {
		t.Error("no header means no revision condition")
	}
}

// TestR_AUTH_039_TheSettingsPageNamesTheEndpointThatServesSCIM: the address an administrator copies into the identity provider is the
// one of the further endpoint that serves the family scim, and the request's own where none does. Unit tier, microseconds.
func TestR_AUTH_039_TheSettingsPageNamesTheEndpointThatServesSCIM(t *testing.T) {
	std := config.ResolvedEndpoint{Name: "default", Default: true, BaseURL: "https://quader.example.com", Surface: config.Surfaces()}
	customers := config.ResolvedEndpoint{Name: "customers", BaseURL: "https://packages.example.com", Surface: []string{config.SurfacePackages}}
	idp := config.ResolvedEndpoint{Name: "scim", BaseURL: "https://scim.example.com", Surface: []string{config.SurfaceSCIM}}
	ctx := httpserver.WithResolved(t.Context(), httpserver.RequestInfo{BaseURL: "https://alias.example.com"})
	for _, tc := range []struct {
		name      string
		endpoints []config.ResolvedEndpoint
		want      string
	}{
		{"no further endpoint serves it", []config.ResolvedEndpoint{std, customers}, "https://alias.example.com/api/v1/scim/v2"},
		{"an endpoint of its own", []config.ResolvedEndpoint{std, customers, idp}, "https://scim.example.com/api/v1/scim/v2"},
	} {
		s := &Server{o: Options{Endpoints: EndpointServices{Endpoints: tc.endpoints}}}
		got, err := s.scimStatus(ctx)
		if err != nil || got.Endpoint != tc.want {
			t.Errorf("R-AUTH-039 %s: %q, %v, want %q", tc.name, got.Endpoint, err, tc.want)
		}
	}
}
