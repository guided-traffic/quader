package v1

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_EP_005_TheClientSetupNamesAHostThatServesPackages: the addresses of the client setup and of the guides lie on the endpoint of
// the request where it serves the family of the format's address, else on the first one of the installation that does, one that shows
// every repository before one with exposure rules, and `host` says which (endpoints.md Q-EP-64020). A caller who may not be told of
// another endpoint gets no address; `personalTokens` says whether the named one takes a token a reader creates for himself. One format of
// each family: the address is built in one place. No database; milliseconds.
func TestR_EP_005_TheClientSetupNamesAHostThatServesPackages(t *testing.T) {
	endpoint := func(host, exposure string, surface ...string) config.ResolvedEndpoint {
		return config.ResolvedEndpoint{
			Name: host, Listen: ":8443", BaseURL: "https://" + host, Hosts: []string{strings.Split(host, ":")[0]}, Surface: surface,
			Exposure: exposure, Anonymous: true,
		}
	}
	page := endpoint("quader.example.com", config.ExposureAll, "ui", "api")
	page.Default = true
	rules := endpoint("a-rules.example.com", config.ExposureRules, "packages")
	clients := endpoint("clients.example.com:8443", config.ExposureAll, "packages")
	files := endpoint("files.example.com", config.ExposureAll, "files")
	bound := clients
	bound.HostRoots = map[string]string{"tf.example.com": "it/tf-local"}
	bound.Hosts = append(slices.Clone(bound.Hosts), "tf.example.com")
	door := clients
	door.Anonymous = false
	issued, boundOnly := clients, clients
	issued.TokenTypes = []string{"sat", "cit"}
	boundOnly.TokenTypes, boundOnly.BoundTokensOnly = []string{"pat", "sat"}, true
	own := endpoint("clients.example.com:8443", config.ExposureAll, "api", "packages")
	shared := endpoint("shared.example.com", config.ExposureRules, "api")

	user := func(endpoints ...string) func(*http.Request) (httpcaller.Principal, error) {
		return func(r *http.Request) (httpcaller.Principal, error) {
			p, err := authed(r)
			if len(endpoints) > 0 {
				p.Credential.Scope = &scope.Scope{Endpoints: endpoints}
			}
			return p, err
		}
	}
	certificate := func(*http.Request) (httpcaller.Principal, error) {
		return httpcaller.Principal{Kind: httpcaller.KindCertificate, Name: "CN=scan-01.example.com"}, nil
	}
	visitor := func(*http.Request) (httpcaller.Principal, error) { return httpcaller.AnonymousPrincipal(), nil }

	const elsewhere, nowhere = "https://clients.example.com:8443/api/cargo/it/crates/", ""
	for _, c := range []struct {
		name    string
		page    config.ResolvedEndpoint
		further []config.ResolvedEndpoint
		caller  func(*http.Request) (httpcaller.Principal, error)
		repo    string // it/<repo>, of the format its name says; the repository the caller reads
		client  string
		reads   bool // the caller reads the repository on an endpoint with rules
		address string
		host    string // the answer's host as JSON
		publish bool   // the answer holds publish snippets
		credit  bool   // a snippet names the token
	}{
		{
			"a host for clients beside the page's", page,
			[]config.ResolvedEndpoint{rules, clients},
			user(), "crates", "cargo", true,
			elsewhere, `{"name":"clients.example.com:8443","personalTokens":true,"publishLeftOut":false}`, true, false,
		},
		{"the page's own host", own, []config.ResolvedEndpoint{rules}, user(), "crates", "cargo", true, elsewhere, `null`, true, false},
		{
			"a host that asks everyone to sign in", page,
			[]config.ResolvedEndpoint{door},
			user(), "crates", "cargo", true,
			elsewhere, `{"name":"clients.example.com:8443","personalTokens":true,"publishLeftOut":false}`, true, true,
		},
		{
			"only a host with exposure rules", page,
			[]config.ResolvedEndpoint{rules},
			user(), "crates", "cargo", true,
			"https://a-rules.example.com/api/cargo/it/crates/", `{"name":"a-rules.example.com","personalTokens":true,"publishLeftOut":true}`, false, false,
		},
		{
			"only a host whose rules do not show the repository", page,
			[]config.ResolvedEndpoint{rules},
			user(), "crates", "cargo", false,
			nowhere, `{"name":null,"personalTokens":true,"publishLeftOut":false}`, false, false,
		},
		{"no other host", page, nil, user(), "crates", "cargo", true, nowhere, `{"name":null,"personalTokens":true,"publishLeftOut":false}`, false, false},
		{"a visitor", page, []config.ResolvedEndpoint{clients}, visitor, "crates", "cargo", true, nowhere, `{"name":null,"personalTokens":true,"publishLeftOut":false}`, false, false},
		{
			"an endpoint with exposure rules is asked", shared,
			[]config.ResolvedEndpoint{clients},
			user(), "crates", "cargo", true,
			nowhere, `{"name":null,"personalTokens":true,"publishLeftOut":false}`, false, false,
		},
		{
			"a client certificate alone", page,
			[]config.ResolvedEndpoint{clients},
			certificate, "crates", "cargo", true,
			nowhere, `{"name":null,"personalTokens":true,"publishLeftOut":false}`, false, false,
		},
		{
			"a host that takes no personal access token", page,
			[]config.ResolvedEndpoint{issued},
			user(), "crates", "cargo", true,
			elsewhere, `{"name":"clients.example.com:8443","personalTokens":false,"publishLeftOut":false}`, true, false,
		},
		{
			"a host that takes only tokens bound to it", page,
			[]config.ResolvedEndpoint{boundOnly},
			user(), "crates", "cargo", true,
			elsewhere, `{"name":"clients.example.com:8443","personalTokens":false,"publishLeftOut":false}`, true, false,
		},
		{
			"a token bound to the page's endpoint", page,
			[]config.ResolvedEndpoint{clients},
			user(page.Name), "crates", "cargo", true,
			nowhere, `{"name":null,"personalTokens":true,"publishLeftOut":false}`, false, false,
		},
		{
			"a format served at the files address", page,
			[]config.ResolvedEndpoint{clients, files},
			user(), "files", "curl", true,
			"https://files.example.com/files/it/files/", `{"name":"files.example.com","personalTokens":true,"publishLeftOut":false}`, true, false,
		},
		{
			"a host the clients' endpoint binds", page,
			[]config.ResolvedEndpoint{bound},
			user(), "tf-local", "terraform", true,
			"https://clients.example.com:8443/api/terraform/it/tf-local/", `{"name":"clients.example.com:8443","personalTokens":true,"publishLeftOut":false}`, true, false,
		},
	} {
		t.Run("R-EP-005 "+c.name, func(t *testing.T) {
			ep, err := httpserver.NewEndpoint(c.page, nil)
			if err != nil {
				t.Fatal(err)
			}
			key := "it/" + c.repo
			decider := packagesDecider{deploy: true, public: []string{key}}
			if c.reads {
				decider.reads = []string{key}
			}
			h := setupServerOn(t, ep, c.caller, func(o *Options) {
				o.Endpoints.Endpoints = append([]config.ResolvedEndpoint{c.page}, c.further...)
				o.Packages.Decider = decider
				o.Packages.Reader = packagesReader{repos: map[string]repository.Repository{
					"crates":   {Name: qr("crates"), Class: repository.Local, Format: "cargo"},
					"files":    {Name: qr("files"), Class: repository.Local, Format: "generic"},
					"tf-local": {Name: qr("tf-local"), Class: repository.Local, Format: "terraform"},
				}}
			})
			for _, path := range []string{
				"/api/v1/projects/it/repositories/" + c.repo + "/client-setup?credentials=env&client=" + c.client,
				"/api/v1/projects/it/repositories/" + c.repo + "/guide?client=" + c.client,
			} {
				w := get(h, path)
				var a struct {
					RegistryURL   string          `json:"registryUrl"`
					Host          json.RawMessage `json:"host"`
					PublishTarget *string         `json:"publishTarget"`
					Snippets      []struct{ Tab, Content string }
					Sections      []struct{ HTML string }
					ExposureRules bool `json:"exposureRules"` // the guide's
				}
				if err := json.Unmarshal(w.Body.Bytes(), &a); err != nil || w.Code != http.StatusOK {
					t.Fatalf("%s: %d %v %s", path, w.Code, err, w.Body)
				}
				var publish, credit bool
				for _, sn := range a.Snippets {
					publish = publish || sn.Tab == "publish"
					credit = credit || sn.Tab == "configure" && strings.Contains(sn.Content, "MY_TOKEN")
				}
				if a.RegistryURL != c.address || string(a.Host) != c.host || publish != c.publish {
					t.Errorf("%s: address %q, host %s, publish %v; want %q, %s, %v", path, a.RegistryURL, a.Host, publish, c.address, c.host, c.publish)
				}
				// The setup keeps the target of a publish no host takes, so a screen tells it from a repository without one.
				if leftOut := strings.Contains(c.host, `"publishLeftOut":true`); (a.PublishTarget != nil) != (c.publish || leftOut && strings.Contains(path, "client-setup")) {
					t.Errorf("%s: publish target %v", path, a.PublishTarget)
				}
				if (len(a.Snippets) == 0) != (c.address == "") || c.address == "" && len(a.Sections) > 0 {
					t.Errorf("%s: %d snippets and %d sections at %q", path, len(a.Snippets), len(a.Sections), c.address)
				}
				if strings.Contains(path, "/guide") && a.ExposureRules != strings.HasPrefix(a.RegistryURL, "https://a-rules.") {
					t.Errorf("%s: exposure rules %v at %q", path, a.ExposureRules, a.RegistryURL)
				}
				if c.client == "cargo" && credit != c.credit {
					t.Errorf("%s: a token in the snippets %v, want %v", path, credit, c.credit)
				}
				if c.page.Name == page.Name && strings.Contains(w.Body.String(), "quader.example.com") {
					t.Errorf("%s names the page's host: %s", path, w.Body)
				}
				if c.repo == "tf-local" && !strings.Contains(w.Body.String(), "tf.example.com:8443/") {
					t.Errorf("%s does not name the bound host: %s", path, w.Body)
				}
				if c.address == "" && strings.Contains(w.Body.String(), "clients.example.com") {
					t.Errorf("%s names another endpoint's host: %s", path, w.Body)
				}
			}
			if c.client != "cargo" {
				return
			}
			// The guide of the class names no repository, so it names an endpoint with rules to nobody.
			w := get(h, "/api/v1/formats/cargo/guide?class=local&client=cargo")
			var g struct {
				RegistryURL string `json:"registryUrl"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &g); err != nil || w.Code != http.StatusOK {
				t.Fatalf("%d %v %s", w.Code, err, w.Body)
			}
			want := strings.Replace(c.address, "it/crates", "<project>/<repository>", 1)
			if strings.HasPrefix(want, "https://a-rules.") {
				want = nowhere
			}
			if g.RegistryURL != want {
				t.Errorf("the class's guide is at %q, want %q", g.RegistryURL, want)
			}
		})
	}
}
