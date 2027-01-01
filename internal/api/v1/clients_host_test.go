package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/filelinks"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/wellknown"
)

// TestR_EP_005_TheClientSetupNamesAHostThatServesPackages: the addresses of the client setup and of the guides lie on the endpoint of
// the request where it serves the family of the format's address, else on the first one of the installation that does, one that shows
// every repository before one with exposure rules, and `host` says which (endpoints.md Q-EP-64020). A caller who may not be told of
// another endpoint gets no address; `personalTokens` says whether the named one takes a token a reader creates for himself. The setup and
// the guide of Terraform name the client's own login where the endpoint of the address offers it (Q-TF-35560). One format of each family:
// the address is built in one place. No database; milliseconds.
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
	// A bound host that asks everyone to sign in, on an endpoint that offers the login a client starts itself (R-AUTH-036) and on one that
	// does not, because it takes only tokens bound to it.
	login := bound
	login.Surface, login.TokenTypes, login.PageLinks, login.Anonymous = []string{"api", "packages"}, []string{"pat"}, true, false
	noLogin := login
	noLogin.BoundTokensOnly = true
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
	const tfElsewhere = "https://clients.example.com:8443/api/terraform/it/tf-local/"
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
			tfElsewhere, `{"name":"clients.example.com:8443","personalTokens":true,"publishLeftOut":false}`, true, false,
		},
		{
			"a host the clients' endpoint binds, with the client's own login", page,
			[]config.ResolvedEndpoint{login},
			user(), "tf-local", "terraform", true,
			tfElsewhere, `{"name":"clients.example.com:8443","personalTokens":true,"publishLeftOut":false}`, true, false,
		},
		{
			"a host the clients' endpoint binds, without that login", page,
			[]config.ResolvedEndpoint{noLogin},
			user(), "tf-local", "terraform", true,
			tfElsewhere, `{"name":"clients.example.com:8443","personalTokens":false,"publishLeftOut":false}`, true, false,
		},
		{"a host the page's own endpoint binds, with the client's own login", login, nil, user(), "tf-local", "terraform", true, tfElsewhere, `null`, true, false},
		{"a host the page's own endpoint binds, without that login", noLogin, nil, user(), "tf-local", "terraform", true, tfElsewhere, `null`, true, false},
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
				if got := strings.Contains(w.Body.String(), "terraform login tf.example.com:8443"); got != strings.HasSuffix(c.name, ", with the client's own login") {
					t.Errorf("%s names the client's own login: %v\n%s", path, got, w.Body)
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

// oneBase is the bases of an installation that serves everything on one host.
func oneBase(base string) addressBases { return func(string, qname.Repo) string { return base } }

// TestR_EP_005_EveryAddressForAClientNamesAHostThatServesIt: the hosts of a CI snippet, a repository's client addresses, the download
// address of a file and of a version's file, each format's base address in the list of formats, the address ClamAV installations update from
// and a file's link lie on an endpoint that serves them, by the rule for who is told of another one (endpoints.md Q-EP-65420). A snippet
// names an endpoint only where it takes a CI token, for the exchange, the API and the registry apart, and a link one that takes links,
// also where that one takes only tokens bound to it: a link is bound to none. No database; milliseconds.
func TestR_EP_005_EveryAddressForAClientNamesAHostThatServesIt(t *testing.T) {
	endpoint := func(host, exposure string, types []string, surface ...string) config.ResolvedEndpoint {
		return config.ResolvedEndpoint{
			Name: host, Listen: ":8443", BaseURL: "https://" + host, Hosts: []string{strings.Split(host, ":")[0]}, Surface: surface,
			Exposure: exposure, Anonymous: true, TokenTypes: types,
		}
	}
	const pageURL, clientsURL, filesURL, rulesURL, stsURL = "https://quader.example.com", "https://clients.example.com:8443",
		"https://files.example.com", "https://a-rules.example.com", "https://sts.example.com"
	page := endpoint("quader.example.com", config.ExposureAll, nil, "ui", "api")
	page.Default = true
	whole := page
	whole.Surface = config.Surfaces()
	clients := endpoint("clients.example.com:8443", config.ExposureAll, nil, "ci_exchange", "packages", "files")
	noCI := endpoint("clients.example.com:8443", config.ExposureAll, []string{"pat"}, "ci_exchange", "packages", "files")
	boundOnly := clients
	boundOnly.BoundTokensOnly = true
	packages := endpoint("clients.example.com:8443", config.ExposureAll, []string{"cit"}, "packages")
	files := endpoint("files.example.com", config.ExposureAll, nil, "files")
	sts := endpoint("sts.example.com", config.ExposureAll, []string{"cit"}, "api", "ci_exchange")
	rules := endpoint("a-rules.example.com", config.ExposureRules, nil, "packages", "files")
	patOnly := page
	patOnly.TokenTypes = []string{"pat"}
	visitor := func(*http.Request) (httpcaller.Principal, error) { return httpcaller.AnonymousPrincipal(), nil }
	const npm, raw = "/api/npm/it/npm-local/", "/files/it/npm-local/"

	type snippet struct {
		exchange, api, registry string // "" for none; the exchange or the registry without a host is the 409
		readOnly                bool
	}
	for name, c := range map[string]struct {
		page                config.ResolvedEndpoint
		further             []config.ResolvedEndpoint
		caller              func(*http.Request) (httpcaller.Principal, error)
		reads               bool // the caller reads the repository on an endpoint with rules
		snippet             snippet
		addresses           []string
		npmBase, fileBase   string // the formats' base addresses, null as ""
		fileURL, versionURL string // the download addresses, none as ""
		clamav, link        string // the hosts of the address for ClamAV installations and of a file's link, null as ""
	}{
		"everything on the page's host": {
			whole,
			[]config.ResolvedEndpoint{clients},
			authed, true,
			snippet{exchange: pageURL, api: pageURL, registry: pageURL},
			[]string{pageURL + npm, pageURL + raw},
			pageURL, pageURL, pageURL + raw + "a.tgz", pageURL + npm + "a.tgz",
			pageURL, pageURL,
		},
		"a host for clients beside the page's": {
			page,
			[]config.ResolvedEndpoint{rules, clients},
			authed, true,
			snippet{exchange: clientsURL, api: pageURL, registry: clientsURL},
			[]string{clientsURL + npm, clientsURL + raw},
			clientsURL, clientsURL, clientsURL + raw + "a.tgz", clientsURL + npm + "a.tgz",
			clientsURL, clientsURL,
		},
		"a host for each": {
			page,
			[]config.ResolvedEndpoint{packages, files, sts},
			authed, true,
			snippet{exchange: stsURL, api: stsURL, registry: clientsURL},
			[]string{clientsURL + npm, filesURL + raw},
			clientsURL, filesURL, filesURL + raw + "a.tgz", clientsURL + npm + "a.tgz",
			clientsURL, filesURL,
		},
		"a host that takes no CI token": {
			page,
			[]config.ResolvedEndpoint{noCI},
			authed, true,
			snippet{},
			[]string{clientsURL + npm, clientsURL + raw},
			clientsURL, clientsURL, clientsURL + raw + "a.tgz", clientsURL + npm + "a.tgz",
			clientsURL, "",
		},
		"a host that takes no link before one that does": {
			page,
			[]config.ResolvedEndpoint{noCI, files},
			authed, true,
			snippet{},
			[]string{clientsURL + npm, clientsURL + raw},
			clientsURL, clientsURL, clientsURL + raw + "a.tgz", clientsURL + npm + "a.tgz",
			clientsURL, filesURL,
		},
		"a host that takes only tokens bound to it": {
			page,
			[]config.ResolvedEndpoint{boundOnly},
			authed, true,
			snippet{},
			[]string{clientsURL + npm, clientsURL + raw},
			clientsURL, clientsURL, clientsURL + raw + "a.tgz", clientsURL + npm + "a.tgz",
			clientsURL, clientsURL,
		},
		"no host for the revocation": {
			patOnly,
			[]config.ResolvedEndpoint{clients},
			authed, true,
			snippet{exchange: clientsURL, registry: clientsURL},
			[]string{clientsURL + npm, clientsURL + raw},
			clientsURL, clientsURL, clientsURL + raw + "a.tgz", clientsURL + npm + "a.tgz",
			clientsURL, clientsURL,
		},
		"packages only on a host with exposure rules": {
			page,
			[]config.ResolvedEndpoint{rules, sts},
			authed, true,
			snippet{exchange: stsURL, api: stsURL, registry: rulesURL, readOnly: true},
			[]string{rulesURL + npm, rulesURL + raw},
			"", "", rulesURL + raw + "a.tgz", rulesURL + npm + "a.tgz",
			rulesURL, rulesURL,
		},
		"a host whose rules do not show the repository": {
			page,
			[]config.ResolvedEndpoint{rules, sts},
			authed, false,
			snippet{exchange: stsURL, api: stsURL},
			[]string{},
			"", "", "", "",
			"", "",
		},
		"no other host": {page, nil, authed, true, snippet{}, []string{}, "", "", "", "", "", ""},
		"a visitor":     {page, []config.ResolvedEndpoint{clients}, visitor, true, snippet{}, []string{}, "", "", "", "", "", ""},
	} {
		t.Run("R-EP-005 "+name, func(t *testing.T) {
			ep, err := httpserver.NewEndpoint(c.page, nil)
			if err != nil {
				t.Fatal(err)
			}
			change := func(o *Options) { o.Endpoints.Endpoints = append([]config.ResolvedEndpoint{c.page}, c.further...) }
			var list struct {
				Formats []struct {
					Name           string
					ClientsBaseURL *string `json:"clientsBaseUrl"`
				}
			}
			if w := get(setupServerOn(t, ep, c.caller, change), "/api/v1/formats"); w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &list) != nil {
				t.Fatalf("the formats: %d %s", w.Code, w.Body)
			}
			for _, f := range list.Formats {
				want, ok := map[string]string{"npm": c.npmBase, "generic": c.fileBase}[f.Name]
				if ok && derefStr(f.ClientsBaseURL) != want {
					t.Errorf("the base address of %s: %q, want %q", f.Name, derefStr(f.ClientsBaseURL), want)
				}
			}

			decider := packagesDecider{}
			if c.reads {
				decider.reads = []string{"it/npm-local", "upstream/clamav"}
			}
			askOn(t, ep, c.caller, change, decider, func(ctx context.Context, s *Server) {
				repo := qr("npm-local")
				bases := s.addressBases(ctx)
				if got := bases.addresses(repo, repository.Document{Key: repo.Key, Format: "npm"}); !slices.Equal(got, c.addresses) {
					t.Errorf("the client addresses %q, want %q", got, c.addresses)
				}
				if got := s.links(ctx).File(repo, "a.tgz", false); got != c.fileURL {
					t.Errorf("the file's address %q, want %q", got, c.fileURL)
				}
				if got := derefStr(downloadURL(bases, "npm", repo, "a.tgz")); got != c.versionURL {
					t.Errorf("the address of a version's file %q, want %q", got, c.versionURL)
				}
				checkClamavAddress(ctx, t, s, c.clamav)
				checkLinkURL(ctx, t, s, repo, c.link)
				hosts, err := s.snippetHosts(ctx)
				if (err != nil) != (c.snippet.exchange == "") {
					t.Fatalf("the snippet's hosts: %v, want the exchange at %q", err, c.snippet.exchange)
				}
				if err != nil {
					if e, ok := errs.As(err); !ok || e.Code != errs.CodeCIHostUnknown || strings.Contains(err.Error(), "example.com") {
						t.Errorf("the refusal %v, want %s and no host", err, errs.CodeCIHostUnknown)
					}
					return
				}
				got := snippet{exchange: hosts.Exchange, api: hosts.API}
				if reg, err := hosts.Registry(repo); err == nil {
					got.registry, got.readOnly = reg.BaseURL, reg.ReadOnly
				}
				if got != c.snippet {
					t.Errorf("the snippet's hosts %+v, want %+v", got, c.snippet)
				}
			})
		})
	}
}

// askOn calls fn with the context of a request on the endpoint, behind its chain and with the caller's decisions taken.
func askOn(t *testing.T, ep *httpserver.Endpoint, authn func(*http.Request) (httpcaller.Principal, error), change func(*Options), d packagesDecider,
	fn func(context.Context, *Server),
) {
	t.Helper()
	res, err := httpserver.NewResolver(nil, ep.BaseURL(), nil, httpserver.ForEndpoint(ep))
	if err != nil {
		t.Fatal(err)
	}
	o := Options{}
	change(&o)
	router, asked := httpserver.NewClientRouter(), false
	router.HandleFunc("GET /api/v1/ask", func(_ http.ResponseWriter, r *http.Request) {
		asked = true
		ctx, _, err := requestHolder(r.Context(), d)
		if err != nil {
			t.Error(err)
		}
		if _, ok := edge.AccessFrom(ctx); !ok {
			t.Error("the request holds no decisions")
		}
		fn(ctx, New(o))
	})
	h := httpserver.Chain{Router: router, Endpoint: ep, Resolver: res, Authenticate: httpcaller.Stage(authn)}.Handler()
	if w := get(h, "/api/v1/ask"); !asked {
		t.Fatalf("the request did not arrive: %d %s", w.Code, w.Body)
	}
}

// checkClamavAddress asks the item of the definitions' repository for the address ClamAV installations update from: on the host, null for "".
func checkClamavAddress(ctx context.Context, t *testing.T, s *Server, host string) {
	t.Helper()
	w := httptest.NewRecorder()
	s.writeUpstream(w, httptest.NewRequest(http.MethodGet, "/api/v1/upstream-repositories/clamav", nil).WithContext(ctx), repository.UpstreamItem{
		Key: wellknown.ClamavKey, Format: "clamav", Kind: wellknown.KindSystem, Clients: &repository.UpstreamClients{Enabled: true},
	})
	var item struct{ Clients map[string]any }
	if err := json.Unmarshal(w.Body.Bytes(), &item); err != nil {
		t.Fatal(err)
	}
	want := any(nil)
	if host != "" {
		want = host + "/api/clamav/upstream/clamav"
	}
	if got, ok := item.Clients["address"]; !ok || got != want {
		t.Errorf("the address for ClamAV installations %v, want %v", got, want)
	}
}

// checkLinkURL asks for the url of a file's link: on the host, null for ""; its path stays.
func checkLinkURL(ctx context.Context, t *testing.T, s *Server, repo qname.Repo, host string) {
	t.Helper()
	const address = "/files/-/qdr_lnk_7Hq2secret/a.tgz"
	raw, err := json.Marshal(s.revealedFileLinkView(ctx, repo, filelinks.Link{Path: "a.tgz"}, "", "qdr_lnk_7Hq2secret"))
	var link map[string]any
	if err == nil {
		err = json.Unmarshal(raw, &link)
	}
	if err != nil {
		t.Fatal(err)
	}
	want := any(nil)
	if host != "" {
		want = host + address
	}
	if got, ok := link["url"]; !ok || got != want || link["address"] != address {
		t.Errorf("the link's url %v at the path %v, want %v", got, link["address"], want)
	}
}
