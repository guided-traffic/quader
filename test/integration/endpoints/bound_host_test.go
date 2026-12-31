//go:build integration

package endpoints

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_TF_013_TheReadOfARepositoryNamesTheHostItsEndpointBinds: on a replica of the role api, the read of one repository names the
// host that the endpoint of the request binds to it (endpoints.default.host_roots), with the port of that host's base URL, for a
// reader of the configuration and for a consumer alike; the read of a repository no host is bound to, and the read through an endpoint
// that serves packages and binds no host, carry no boundHost, and the tag of the read moves with the host, so a revalidation through the
// other endpoint gets the other answer (formats/terraform.md R-TF-013, Q-REPO-533). Through an endpoint that serves no packages the read
// and the client setup name the host of the one that does (endpoints.md R-EP-005). About 3 s, no payload.
func TestR_TF_013_TheReadOfARepositoryNamesTheHostItsEndpointBinds(t *testing.T) {
	const host = "tf-registry.quader.test"
	s := testenv.NewStack(t, testenv.StackOptions{Name: "ephost"})
	s.Repository("tf", "local", "terraform", "")
	s.Repository("generic-local", "local", "generic", "{}")
	ops, alice := s.User("ops"), s.User("alice")
	s.Bind("admin", ops)
	s.Policy("tf-read", []string{"read"}, []string{"tf"}, alice)
	opsPAT := s.Token(ops, scope.Scope{Inherit: true, Admin: true})
	alicePAT := s.Token(alice, scope.Default())
	r := s.Start(t, testenv.ReplicaOptions{
		Name: "api-a", Role: "api",
		Env: []string{`QUADER_SERVER_ADDITIONAL_BASE_URLS=["https://` + host + `:8443"]`},
		Endpoints: `{"default":{"host_roots":{"` + host + `":"` + testenv.DefaultProject + `/tf"}},` +
			`"plain":{"listen":"127.0.0.1:0","base_url":"https://plain.quader.test","surface":["api","packages"],"exposure":"all",` +
			`"auth":{"token_types":["pat"],"bound_tokens_only":false}},` +
			`"pages":{"listen":"127.0.0.1:0","base_url":"https://pages.quader.test","surface":["api"],"exposure":"all",` +
			`"auth":{"token_types":["pat"],"bound_tokens_only":false}}}`,
	})
	const tf, generic = "/api/v1/projects/" + testenv.DefaultProject + "/repositories/tf", "/api/v1/projects/" + testenv.DefaultProject + "/repositories/generic-local"

	// read sends the read through the default endpoint, whose answers the harness validates against the API document.
	read := func(path, token string) (testenv.Answer, map[string]any) {
		t.Helper()
		a := s.Do(r, "GET", path, token, nil)
		if a.Status != 200 {
			t.Fatalf("GET %s: %d %s", path, a.Status, a.Body)
		}
		var doc map[string]any
		if err := json.Unmarshal(a.Body, &doc); err != nil {
			t.Fatal(err)
		}
		return a, doc
	}

	bound, doc := read(tf, opsPAT)
	if doc["boundHost"] != host+":8443" || doc["lifecycle"] == nil {
		t.Fatalf("the administrator's read of the bound repository: boundHost %v, lifecycle %v, want %s:8443 beside the configuration",
			doc["boundHost"], doc["lifecycle"], host)
	}
	if _, doc := read(tf, alicePAT); doc["boundHost"] != host+":8443" || doc["lifecycle"] != nil {
		t.Fatalf("the consumer's read of the bound repository: boundHost %v, lifecycle %v, want %s:8443 and no configuration",
			doc["boundHost"], doc["lifecycle"], host)
	}
	if _, doc := read(generic, opsPAT); doc["boundHost"] != nil {
		t.Fatalf("the read of a repository no host is bound to carries boundHost %v", doc["boundHost"])
	}

	// The same repository through an endpoint that binds no host: no member, and the tag of the bound read is not this answer's.
	a := s.DoAt(r.Addr("plain"), "plain.quader.test", "GET", tf, opsPAT, nil, "If-None-Match", bound.Header.Get("ETag"))
	if a.Status != 200 {
		t.Fatalf("the read through the endpoint that binds no host, revalidated with the bound read's tag: %d %s, want 200", a.Status, a.Body)
	}
	var plain map[string]any
	if err := json.Unmarshal(a.Body, &plain); err != nil {
		t.Fatal(err)
	}
	if plain["boundHost"] != nil || a.Header.Get("ETag") == bound.Header.Get("ETag") {
		t.Fatalf("the read through the endpoint that binds no host: boundHost %v, tag %s (the bound read's %s)",
			plain["boundHost"], a.Header.Get("ETag"), bound.Header.Get("ETag"))
	}
	if a := s.Do(r, "GET", tf, opsPAT, nil, "If-None-Match", bound.Header.Get("ETag")); a.Status != 304 {
		t.Fatalf("the bound read revalidated with its own tag: %d, want 304", a.Status)
	}

	// Through the endpoint without packages, the host of the default endpoint: in the read, and in the client setup's snippets.
	if a := s.DoAt(r.Addr("pages"), "pages.quader.test", "GET", tf, alicePAT, nil); a.Status != 200 ||
		!strings.Contains(string(a.Body), `"boundHost":"`+host+`:8443"`) {
		t.Fatalf("the read through the endpoint that serves no packages: %d %s, want boundHost %s:8443", a.Status, a.Body, host)
	}
	a = s.DoAt(r.Addr("pages"), "pages.quader.test", "GET", tf+"/client-setup?client=terraform&credentials=env", alicePAT, nil)
	var setup struct {
		RegistryURL string `json:"registryUrl"`
		Host        *struct {
			Name string `json:"name"`
		} `json:"host"`
	}
	if err := json.Unmarshal(a.Body, &setup); err != nil || a.Status != 200 {
		t.Fatalf("the client setup through the endpoint that serves no packages: %d %v %s", a.Status, err, a.Body)
	}
	if setup.Host == nil || !strings.Contains(setup.RegistryURL, "://"+setup.Host.Name+"/api/terraform/") || setup.Host.Name == "pages.quader.test" ||
		!strings.Contains(string(a.Body), host+":8443/") {
		t.Fatalf("the client setup through the endpoint that serves no packages names %+v at %s: %s", setup.Host, setup.RegistryURL, a.Body)
	}
}
