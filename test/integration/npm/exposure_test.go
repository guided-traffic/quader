//go:build integration

package npm

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// npm on an endpoint with exposure rules (R-NPM-048, R-EP-018), on the fixture of R-EP-012: a
// second endpoint customers with a listener of its own, a host that shares nothing with the
// default endpoint's, and the example rule acme-sdk on npm-customers. The npm format has the local
// class only in this build, so npm-customers is the local repository that holds the fixture;
// the virtual repository of the fixture, its members and its remote (R-EP-019) join with the
// remote and virtual classes of npm.

// customersHost is the host of the endpoint customers: it shares no label with quader.test, so
// a body that names the default endpoint's host is found by a substring search.
const customersHost = "registry.acme.test"

// customersEndpoint is server.endpoints of every replica: customers with the defaults of a
// further endpoint (exposure rules, no cache fill, bound service-account tokens only).
const customersEndpoint = `{"customers":{"listen":"127.0.0.1:0","base_url":"https://` + customersHost + `","surface":["packages"]}}`

// pageLinkEndpoints is customersEndpoint with the endpoints on which npm's web login is asked for (endpoints.md Q-EP-113): proxied and
// closed name https://quader.test, the default endpoint behind a TLS proxy, and take the unbound personal token the login mints, closed
// without admitting anonymous requests; sealed takes it and names no page; bound has the credentials of a further endpoint by default
// and admits anonymous requests.
const pageLinkEndpoints = `{"customers":{"listen":"127.0.0.1:0","base_url":"https://` + customersHost + `","surface":["packages"]},` +
	`"proxied":{"listen":"127.0.0.1:0","base_url":"https://registry.proxied.test","surface":["packages"],"ui_base_url":"https://` +
	testenv.DefaultHost + `","auth":{"token_types":["pat"],"bound_tokens_only":false,"anonymous":true}},` +
	`"closed":{"listen":"127.0.0.1:0","base_url":"https://registry.closed.test","surface":["packages"],"ui_base_url":"https://` +
	testenv.DefaultHost + `","auth":{"token_types":["pat"],"bound_tokens_only":false}},` +
	`"sealed":{"listen":"127.0.0.1:0","base_url":"https://registry.sealed.test","surface":["packages"],"ui_base_url":"","auth":{"token_types":["pat"],"bound_tokens_only":false,"anonymous":true}},` +
	`"bound":{"listen":"127.0.0.1:0","base_url":"https://registry.bound.test","surface":["packages"],"auth":{"anonymous":true}}}`

// acmeRule is the example rule of R-EP-012.
const acmeRule = `{"name":"acme-sdk","repository":"it/npm-customers","enabled":true,
	"packages":{"include":["@acme/sdk","@acme/sdk-*"],"exclude":["@acme/sdk-internal"]},
	"versions":{"include":[],"exclude":["2.0.1"],"range":">=2.0.0"},"prereleases":false,
	"distTags":{"include":["latest","lts"],"exclude":[]}}`

// exposureEnv is the installation of the fixture with its replicas.
type exposureEnv struct {
	*env
	reps []*testenv.Replica
	// opsPAT administers through the default endpoint; acmeSAT is customer-acme's token,
	// bound to customers.
	opsPAT, acmeSAT string
	// epoch is the authz epoch of the last rule write.
	epoch string
}

// at is the exposureEnv as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (x *exposureEnv) at(t *testing.T) *exposureEnv {
	if x == nil {
		return nil
	}
	c := *x
	c.env = x.env.at(t)
	return &c
}

// newExposureEnv seeds the fixture, starts n replicas and creates the rule.
func newExposureEnv(t *testing.T, n int) *exposureEnv {
	return newExposureEnvOn(t, n, customersEndpoint)
}

// newExposureEnvOn is newExposureEnv with server.endpoints of its own: the surfaces of
// customers are the test's.
func newExposureEnvOn(t *testing.T, n int, endpoints string) *exposureEnv {
	t.Helper()
	x := &exposureEnv{env: newEnv(t)}
	st := x.st
	st.Repository("npm-customers", "local", "npm", `{"local":{"packageOwnership":"enforce"}}`)
	ops, acme := st.User("ops"), st.ServiceAccount("customer-acme")
	st.Bind("admin", ops)
	st.Policy("customers-publish", []string{"read", "deploy", "delete"}, []string{"npm-customers"}, x.alice)
	st.Policy("customers-read", []string{"read"}, []string{"npm-customers"}, acme)
	x.opsPAT = st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	x.acmeSAT = st.Token(acme, scope.Scope{Inherit: true, Endpoints: []string{"customers"}})
	for i := range n {
		x.reps = append(x.reps, st.Start(t, testenv.ReplicaOptions{Name: fmt.Sprintf("web-%c", 'a'+i), Endpoints: endpoints}))
	}
	r := x.reps[0]
	for _, v := range []string{"1.9.0", "2.0.0", "2.0.1", "2.1.0"} {
		x.mustPublish(r, "npm-customers", x.tokA, pkg{Name: "@acme/sdk", Version: v})
	}
	x.mustPublish(r, "npm-customers", x.tokA, pkg{Name: "@acme/sdk", Version: "2.1.0-rc.1", Tag: "next"})
	x.mustPublish(r, "npm-customers", x.tokA, pkg{Name: "@acme/sdk-internal", Version: "1.0.0"})
	x.mustPublish(r, "npm-customers", x.tokA, pkg{Name: "@acme/billing", Version: "3.0.0"})
	a := x.api("POST", "/api/v1/endpoints/customers/exposure-rules", []byte(acmeRule))
	if a.Status != http.StatusCreated {
		t.Fatalf("create the rule: %d %s", a.Status, a.Body)
	}
	x.epoch = a.Header.Get("Quader-Authz-Epoch")
	return x
}

// api sends a management API request through the first replica's default endpoint.
func (x *exposureEnv) api(method, path string, body any, hdr ...string) testenv.Answer {
	x.t.Helper()
	return x.st.Do(x.reps[0], method, path, x.opsPAT, body, hdr...)
}

// onCustomers sends a request below npm-customers to a replica's customers listener, with
// customer-acme's token, at the epoch of the last rule write.
func (x *exposureEnv) onCustomers(r *testenv.Replica, method, path string, body any, hdr ...string) testenv.Answer {
	x.t.Helper()
	hdr = append(hdr, "Quader-Authz-Min-Epoch", x.epoch)
	return x.st.DoAt(r.Addr("customers"), customersHost, method, "/api/npm/it/npm-customers/"+path, x.acmeSAT, body, hdr...)
}

// onDefault sends a request below npm-customers to a replica's default endpoint as alice.
func (x *exposureEnv) onDefault(r *testenv.Replica, method, path string, body any, hdr ...string) testenv.Answer {
	x.t.Helper()
	return x.st.Do(r, method, "/api/npm/it/npm-customers/"+path, x.tokA, body, hdr...)
}

var urlPattern = regexp.MustCompile(`https?://[^"\s]+`)

// TestR_NPM_048_DocumentsOnAnEndpointWithRules: what the npm client sees on customers.
func TestR_NPM_048_DocumentsOnAnEndpointWithRules(t *testing.T) {
	x := newExposureEnvOn(t, 1, pageLinkEndpoints)
	r := x.reps[0]

	t.Run("R-NPM-048 R-EP-018 the versions of the full and the abbreviated document; default lists every version", func(t *testing.T) {
		x := x.at(t)
		for _, accept := range []string{"application/json", abbreviatedAccept} {
			doc := document(t, x.onCustomers(r, "GET", "@acme%2fsdk", nil, "Accept", accept))
			if got := versionNames(doc); !slices.Equal(got, []string{"2.0.0", "2.1.0"}) {
				t.Fatalf("%s: versions %v", accept, got)
			}
			if tags := tagsOfDoc(doc); len(tags) != 1 || tags["latest"] != "2.1.0" {
				t.Fatalf("%s: dist-tags %v", accept, tags)
			}
		}
		all := document(t, x.onDefault(r, "GET", "@acme%2fsdk", nil))
		if got := versionNames(all); len(got) != 5 {
			t.Fatalf("default lists %v", got)
		}
		if tags := tagsOfDoc(all); tags["latest"] != "2.1.0" || tags["next"] != "2.1.0-rc.1" {
			t.Fatalf("default dist-tags %v", tags)
		}
	})

	t.Run("R-NPM-048 R-EP-018 every URL names the endpoint's host, and nothing names the default endpoint's", func(t *testing.T) {
		x := x.at(t)
		a := x.onCustomers(r, "GET", "@acme%2fsdk", nil)
		urls := urlPattern.FindAllString(string(a.Body), -1)
		if len(urls) != 2 {
			t.Fatalf("tarball URLs %v", urls)
		}
		for _, u := range urls {
			if !strings.HasPrefix(u, "https://"+customersHost+"/api/npm/it/npm-customers/@acme/sdk/-/sdk-") {
				t.Fatalf("URL %s", u)
			}
		}
		for k, v := range a.Header {
			if strings.Contains(strings.Join(v, " "), testenv.DefaultHost) {
				t.Fatalf("header %s names the default endpoint: %v", k, v)
			}
		}
		if strings.Contains(string(a.Body), testenv.DefaultHost) {
			t.Fatalf("the body names the default endpoint: %s", a.Body)
		}
		if tgz := x.onCustomers(r, "GET", "@acme%2fsdk/-/sdk-2.1.0.tgz", nil); tgz.Status != http.StatusOK {
			t.Fatalf("a listed tarball: %d %s", tgz.Status, tgz.Body)
		}
	})

	t.Run("R-NPM-037 R-EP-005 the search's link to a package on customers is its page on the web interface's origin", func(t *testing.T) {
		x := x.at(t)
		// The web interface is the default endpoint's alone (Q-EP-13): links.npm names server.base_url below /ui/, and a browser that
		// follows it gets the page (Q-NPM-116, Q-EP-111).
		a := x.onCustomers(r, "GET", "-/v1/search?text=sdk", nil)
		var d struct {
			Objects []struct {
				Package struct {
					Name  string            `json:"name"`
					Links map[string]string `json:"links"`
				} `json:"package"`
			} `json:"objects"`
		}
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &d) != nil || len(d.Objects) == 0 || d.Objects[0].Package.Name != "@acme/sdk" {
			t.Fatalf("search: %d %s", a.Status, a.Body)
		}
		link := d.Objects[0].Package.Links["npm"]
		if link != "http://"+testenv.DefaultHost+"/ui/projects/it/packages/npm/@acme/sdk" {
			t.Fatalf("links.npm %q", link)
		}
		x.st.OpenPage(r, link)
	})

	t.Run("R-AUTH-034 R-EP-005 npm's web login on a further endpoint opens and polls the web interface its ui_base_url names", func(t *testing.T) {
		x := x.at(t)
		// npm login --auth-type=web's first request (R-AUTH-034 step 1): both URLs name ui_base_url, never the endpoint's own base URL,
		// whose surface holds no page and no /auth/ (Q-EP-13, Q-EP-112); the poll answers on the default endpoint. closed starts it
		// without a credential too (R-AUTH-037).
		const origin = "https://" + testenv.DefaultHost
		for _, endpoint := range []string{"proxied", "closed"} {
			a := x.st.DoAt(r.Addr(endpoint), "registry."+endpoint+".test", "POST", "/api/npm/it/npm-customers/-/v1/login", "", "{}")
			var urls struct{ LoginURL, DoneURL string }
			if a.Status != http.StatusOK || json.Unmarshal(a.Body, &urls) != nil {
				t.Fatalf("start on %s: %d %s", endpoint, a.Status, a.Body)
			}
			if !strings.HasPrefix(urls.LoginURL, origin+"/ui/cli-login/") || !strings.HasPrefix(urls.DoneURL, origin+"/auth/cli/") {
				t.Fatalf("start on %s: %+v", endpoint, urls)
			}
			if p := x.st.Do(r, "GET", strings.TrimPrefix(urls.DoneURL, origin), "", nil); p.Status != http.StatusAccepted {
				t.Fatalf("poll %s: %d %s", urls.DoneURL, p.Status, p.Body)
			}
			x.st.OpenPage(r, urls.LoginURL)
		}
	})

	t.Run("R-AUTH-034 R-EP-005 an endpoint that names no page or refuses the login's token offers no web login", func(t *testing.T) {
		x := x.at(t)
		// 404 as a switched-off web login, on which npm falls back to its legacy login (Q-EP-113); a further endpoint with its defaults
		// keeps the one 401 of every request without a credential.
		for _, c := range []struct {
			endpoint, host string
			status         int
			detail         string
		}{
			{"sealed", "registry.sealed.test", http.StatusNotFound, "names no page of the web interface"},
			{"bound", "registry.bound.test", http.StatusNotFound, "takes no personal access token"},
			{"customers", customersHost, http.StatusUnauthorized, "This endpoint requires a credential."},
		} {
			a := x.st.DoAt(r.Addr(c.endpoint), c.host, "POST", "/api/npm/it/npm-customers/-/v1/login", "", "{}")
			if a.Status != c.status || !strings.Contains(string(a.Body), c.detail) {
				t.Errorf("start on %s: %d %s, want %d %q", c.endpoint, a.Status, a.Body, c.status, c.detail)
			}
		}
	})

	t.Run("R-AUTH-035 npm's legacy login decides the password as this endpoint decides a header, then the repository for its token", func(t *testing.T) {
		x := x.at(t)
		login := func(addr, host, key, password string) testenv.Answer {
			return x.st.DoAt(addr, host, "PUT", "/api/npm/it/"+key+"/-/user/org.couchdb.user:x", "", map[string]string{"name": "x", "password": password})
		}
		// npm-customers grants bob nothing, and the installation has no npm-custumers.
		for _, c := range []struct {
			what, password string
			status         int
		}{
			{"a password that is no token", "wrong", http.StatusUnauthorized},
			{"a token that does not see the repository", x.tokB, http.StatusNotFound},
		} {
			hidden := login(r.Addr("default"), testenv.DefaultHost, "npm-customers", c.password)
			missing := login(r.Addr("default"), testenv.DefaultHost, "npm-custumers", c.password)
			if hidden.Status != c.status || missing.Status != c.status || string(hidden.Body) != string(missing.Body) {
				t.Errorf("%s: hidden %d %s, missing %d %s", c.what, hidden.Status, hidden.Body, missing.Status, missing.Body)
			}
		}
		// bound takes the service account tokens bound to it alone: neither a person's token nor one bound to customers is a login there.
		for what, password := range map[string]string{"a personal access token": x.tokA, "a token bound to customers": x.acmeSAT} {
			if a := login(r.Addr("bound"), "registry.bound.test", "npm-customers", password); a.Status != http.StatusUnauthorized {
				t.Errorf("%s on bound: %d", what, a.Status)
			}
		}
		if a := login(r.Addr("default"), testenv.DefaultHost, "npm-customers", x.tokA); a.Status != http.StatusCreated {
			t.Errorf("a personal access token on the default endpoint: %d", a.Status)
		}
	})

	t.Run("R-EP-018 the ETag of the document differs per endpoint", func(t *testing.T) {
		x := x.at(t)
		c := x.onCustomers(r, "GET", "@acme%2fsdk", nil).Header.Get("ETag")
		d := x.onDefault(r, "GET", "@acme%2fsdk", nil).Header.Get("ETag")
		if c == "" || c == d {
			t.Fatalf("ETag customers %q default %q", c, d)
		}
	})

	t.Run("R-NPM-048 R-EP-013 a hidden version answers like a missing one, a hidden package like a missing package", func(t *testing.T) {
		x := x.at(t)
		same := func(t *testing.T, what string, hidden, missing testenv.Answer) {
			t.Helper()
			if hidden.Status != http.StatusNotFound || missing.Status != http.StatusNotFound || string(hidden.Body) != string(missing.Body) {
				t.Fatalf("%s: hidden %d %s, missing %d %s", what, hidden.Status, hidden.Body, missing.Status, missing.Body)
			}
			for _, h := range []string{"Content-Type", "Cache-Control", "WWW-Authenticate"} {
				if hidden.Header.Get(h) != missing.Header.Get(h) {
					t.Fatalf("%s: %s %q and %q", what, h, hidden.Header.Get(h), missing.Header.Get(h))
				}
			}
		}
		same(t, "version", x.onCustomers(r, "GET", "@acme%2fsdk/1.9.0", nil), x.onCustomers(r, "GET", "@acme%2fsdk/9.9.9", nil))
		same(t, "pre-release", x.onCustomers(r, "GET", "@acme%2fsdk/2.1.0-rc.1", nil), x.onCustomers(r, "GET", "@acme%2fsdk/9.9.9", nil))
		same(t, "dropped tag", x.onCustomers(r, "GET", "@acme%2fsdk/next", nil), x.onCustomers(r, "GET", "@acme%2fsdk/nosuchtag", nil))
		same(t, "tarball", x.onCustomers(r, "GET", "@acme%2fsdk/-/sdk-1.9.0.tgz", nil), x.onCustomers(r, "GET", "@acme%2fsdk/-/sdk-9.9.9.tgz", nil))
		same(t, "excluded package", x.onCustomers(r, "GET", "@acme%2fsdk-internal", nil), x.onCustomers(r, "GET", "@acme%2fnothing", nil))
		same(t, "package without a rule", x.onCustomers(r, "GET", "@acme%2fbilling", nil), x.onCustomers(r, "GET", "@acme%2fnothing", nil))
		same(t, "dist-tags of a hidden package", x.onCustomers(r, "GET", "-/package/@acme%2fbilling/dist-tags", nil), x.onCustomers(r, "GET", "-/package/@acme%2fnothing/dist-tags", nil))
		if v := x.onCustomers(r, "GET", "@acme%2fsdk/2.0.0", nil); v.Status != http.StatusOK {
			t.Fatalf("an exposed version: %d %s", v.Status, v.Body)
		}
	})

	t.Run("R-NPM-048 latest moved to a hidden version on default stays on the highest exposed release on customers", func(t *testing.T) {
		x := x.at(t)
		if a := x.onDefault(r, "PUT", "-/package/@acme%2fsdk/dist-tags/latest", `"1.9.0"`); a.Status != http.StatusOK {
			t.Fatalf("dist-tag add: %d %s", a.Status, a.Body)
		}
		if tags := x.tags("npm-customers", "@acme/sdk"); tags["latest"] != "1.9.0" {
			t.Fatalf("stored tags %v", tags)
		}
		for _, accept := range []string{"application/json", abbreviatedAccept} {
			if tags := tagsOfDoc(document(t, x.onCustomers(r, "GET", "@acme%2fsdk", nil, "Accept", accept))); tags["latest"] != "2.1.0" || len(tags) != 1 {
				t.Fatalf("%s: dist-tags on customers %v", accept, tags)
			}
		}
		a := x.onCustomers(r, "GET", "-/package/@acme%2fsdk/dist-tags", nil)
		if a.Status != http.StatusOK || a.JSON(t)["latest"] != "2.1.0" {
			t.Fatalf("dist-tags route: %d %s", a.Status, a.Body)
		}
		if v := x.onCustomers(r, "GET", "@acme%2fsdk/latest", nil); v.Status != http.StatusOK || v.JSON(t)["version"] != "2.1.0" {
			t.Fatalf("version route latest: %d %s", v.Status, v.Body)
		}
		if tags := tagsOfDoc(document(t, x.onDefault(r, "GET", "@acme%2fsdk", nil))); tags["latest"] != "1.9.0" {
			t.Fatalf("default dist-tags %v", tags)
		}
	})

	t.Run("R-NPM-048 R-EP-013 the read of a write and the writes answer 403 endpoint_read_only", func(t *testing.T) {
		x := x.at(t)
		for _, c := range []struct {
			method, path string
			body         any
		}{
			{"GET", "@acme%2fsdk?write=true", nil},
			{"PUT", "-/package/@acme%2fsdk/dist-tags/lts", `"2.0.0"`},
			{"PUT", escapeName("@acme/sdk"), body(t, pkg{Name: "@acme/sdk", Version: "2.2.0"})},
		} {
			a := x.onCustomers(r, c.method, c.path, c.body)
			if a.Status != http.StatusForbidden || code(t, a) != errs.CodeEndpointReadOnly {
				t.Fatalf("%s %s: %d %s", c.method, c.path, a.Status, a.Body)
			}
		}
		if x.versions("npm-customers", "@acme/sdk") != 5 {
			t.Fatal("a write through customers changed the package")
		}
	})
}

// TestR_EP_018_ARuleChangeFailsTheEarlierValidatorOnEveryReplica: a conditional request with
// the ETag of a document that listed 2.0.0 answers 200 without it on every replica once a rule
// update hides 2.0.0, and the replicas shared the validator before.
func TestR_EP_018_ARuleChangeFailsTheEarlierValidatorOnEveryReplica(t *testing.T) {
	x := newExposureEnv(t, 3)
	first := x.onCustomers(x.reps[0], "GET", "@acme%2fsdk", nil)
	if got := versionNames(document(t, first)); !slices.Equal(got, []string{"2.0.0", "2.1.0"}) {
		t.Fatalf("versions %v", got)
	}
	etag := first.Header.Get("ETag")
	for _, r := range x.reps {
		if a := x.onCustomers(r, "GET", "@acme%2fsdk", nil, "If-None-Match", etag); a.Status != http.StatusNotModified {
			t.Fatalf("%s: the validator of another replica answered %d", r.Name, a.Status)
		}
	}
	g := x.api("GET", "/api/v1/endpoints/customers/exposure-rules/acme-sdk", nil)
	narrowed := strings.Replace(acmeRule, `"exclude":["2.0.1"]`, `"exclude":["2.0.1","2.0.0"]`, 1)
	a := x.api("PUT", "/api/v1/endpoints/customers/exposure-rules/acme-sdk", []byte(narrowed), "If-Match", g.Header.Get("ETag"))
	if a.Status != http.StatusOK {
		t.Fatalf("narrow the rule: %d %s", a.Status, a.Body)
	}
	x.epoch = a.Header.Get("Quader-Authz-Epoch")
	for _, r := range x.reps {
		b := x.onCustomers(r, "GET", "@acme%2fsdk", nil, "If-None-Match", etag)
		if got := versionNames(document(t, b)); !slices.Equal(got, []string{"2.1.0"}) {
			t.Fatalf("%s: versions %v", r.Name, got)
		}
		if b.Header.Get("ETag") == etag {
			t.Fatalf("%s: the validator did not change", r.Name)
		}
		if tgz := x.onCustomers(r, "GET", "@acme%2fsdk/-/sdk-2.0.0.tgz", nil); tgz.Status != http.StatusNotFound {
			t.Fatalf("%s: the tarball of a version hidden since: %d", r.Name, tgz.Status)
		}
	}
}
