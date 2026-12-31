//go:build integration

package ci

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// The CI snippet (R-API-035, R-UI-035; R-CI-027 is the broader P1 requirement): built from the reference pipeline
// of R-CI-028, a text/plain answer that holds no secret.

const snippetBase = "http://quader.test"

func TestR_API_035_TheGitLabCISnippetOfAMapping(t *testing.T) {
	e := newEnv(t, options{valkey: true})
	a := e.web("web-a")
	e.issuer(t, a, "gitlab-main", false)
	e.stack.Repository("npm-internal", "local", "npm", "{}")
	e.stack.Repository("npm-all", "virtual", "npm", `{"members":["npm-internal"]}`)
	e.stack.Repository("nuget-internal", "local", "nuget", "{}")
	wantStatus(t, e.do(a, "POST", mappingsOf("gitlab-main"), mapping("acme-publish", 100,
		all(eq("project_id", "4242"), eq("ref_protected", true)),
		grants(inline("it/npm-internal", []string{"@acme/*"}, "read", "deploy"), inline("it/nuget-internal", []string{"Acme.*"}, "read", "deploy")))), 201, "")
	snippet := func(format string) string {
		t.Helper()
		path := issuersPath + "/gitlab-main/snippets/gitlab-ci?mapping=acme-publish"
		if format != "" {
			path += "&format=" + format
		}
		r := e.do(a, "GET", path, nil)
		wantStatus(t, r, 200, "")
		if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
			t.Errorf("Content-Type = %q", ct)
		}
		return string(r.Body)
	}

	npm := snippet("")
	for _, want := range []string{
		"id_tokens:", "QUADER_ID_TOKEN:", `aud: "` + snippetBase + `"`, // the issuer's first allowed audience
		`QUADER_URL: "` + snippetBase + `"`,
		"printf '%s' \"$QUADER_ID_TOKEN\" | curl -sS --retry 3", "subject_token@-",
		"grant_type=urn:ietf:params:oauth:grant-type:token-exchange", "subject_token_type=urn:ietf:params:oauth:token-type:id_token",
		"/api/v1/auth/oidc/token",
		"{error, error_description, reason, requestId}", // a failed exchange prints what the administrator needs
		"//quader.test/api/npm/it/npm-internal/:_authToken=${QUADER_TOKEN}",
		"npm publish --registry " + snippetBase + "/api/npm/it/npm-internal/",
		"$CI_COMMIT_REF_PROTECTED", // the mapping requires a protected ref
	} {
		if !strings.Contains(npm, want) {
			t.Errorf("the npm snippet lacks %q:\n%s", want, npm)
		}
	}
	lines := strings.Split(strings.TrimRight(npm, "\n"), "\n")
	if last := lines[len(lines)-1]; !strings.Contains(last, "-X DELETE") || !strings.Contains(last, "/api/v1/tokens/current") {
		t.Errorf("the last line is %q: the revocation closes the script (R-CI-017)", last)
	}
	if strings.Contains(npm, "dotnet") {
		t.Error("the npm snippet carries NuGet commands")
	}

	nuget := snippet("nuget")
	for _, want := range []string{
		"dotnet nuget push", "/api/nuget/it/nuget-internal/v3/index.json", `--api-key "$QUADER_TOKEN"`, "%QUADER_TOKEN%",
		"{error, error_description, reason, requestId}", "id_tokens:",
	} {
		if !strings.Contains(nuget, want) {
			t.Errorf("the NuGet snippet lacks %q:\n%s", want, nuget)
		}
	}
	for _, s := range []string{npm, nuget} {
		if strings.Contains(s, "qdr_") || strings.Contains(s, "eyJ") {
			t.Error("a snippet holds a token")
		}
	}

	t.Run("the refusals", func(t *testing.T) {
		e := e.at(t)
		wantStatus(t, e.do(a, "GET", issuersPath+"/gitlab-main/snippets/gitlab-ci?mapping=nobody", nil), 404, "not_found")
		wantStatus(t, e.do(a, "GET", issuersPath+"/nobody/snippets/gitlab-ci?mapping=acme-publish", nil), 404, "not_found")
		if r := e.do(a, "GET", issuersPath+"/gitlab-main/snippets/gitlab-ci?mapping=acme-publish&format=maven", nil); r.Status != 400 && r.Status != 422 {
			t.Errorf("an unknown format answered %d", r.Status)
		}
		if r := e.do(a, "GET", issuersPath+"/gitlab-main/snippets/gitlab-ci", nil); r.Status != 400 && r.Status != 422 {
			t.Errorf("a snippet without a mapping answered %d", r.Status)
		}
		if r := e.as(a, e.alicePAT, "GET", issuersPath+"/gitlab-main/snippets/gitlab-ci?mapping=acme-publish", nil); r.Status != 403 {
			t.Errorf("a user without a role got %d", r.Status)
		}
	})
}

func TestR_CI_019_AProjectOwnerReadsTheSnippetOfItsMappings(t *testing.T) {
	p := newProjectEnv(t)
	a := p.a
	wantStatus(t, p.bob(a, "POST", projectMappings("web"), webPublish("web-publish", 100)), 201, "")
	wantStatus(t, p.do(a, "POST", mappingsOf("gitlab-main"), readOnlyMapping("sys-read", 10, all(eq("project_id", "4242")), "data/other-npm")), 201, "")
	path := "/api/v1/projects/web/ci/issuers/gitlab-main/snippets/gitlab-ci?mapping="

	r := p.bob(a, "GET", path+"web-publish", nil)
	wantStatus(t, r, 200, "")
	if !strings.Contains(string(r.Body), "//quader.test/api/npm/web/web-npm/:_authToken=${QUADER_TOKEN}") || !strings.Contains(string(r.Body), "id_tokens:") {
		t.Errorf("the snippet of the project's mapping:\n%s", r.Body)
	}
	// A mapping of another tier is not the project Owner's: 404, as a mapping that does not exist.
	wantStatus(t, p.bob(a, "GET", path+"sys-read", nil), 404, "not_found")
	wantStatus(t, p.bob(a, "GET", "/api/v1/projects/data/ci/issuers/gitlab-main/snippets/gitlab-ci?mapping=web-publish", nil), 404, "not_found")
	if r := p.bob(a, "GET", issuersPath+"/gitlab-main/snippets/gitlab-ci?mapping=web-publish", nil); r.Status != 403 {
		t.Errorf("the system route answered %d to a project Owner", r.Status)
	}
}

// TestR_EP_005_EveryAddressForAClientNamesAHostThatServesIt: where the endpoint of the request serves the screens and the API alone, and
// another one the exchange, the packages and the files, the answers name that one: the CI snippet for the exchange and the registry, the
// repository's reads for its addresses, the list of formats for each format's base address and a file's description for its download
// (endpoints.md R-EP-005, Q-EP-65420). One replica of the role all, one file of 5 bytes;
// about 3 s.
func TestR_EP_005_EveryAddressForAClientNamesAHostThatServesIt(t *testing.T) {
	e := newEnv(t, options{valkey: true})
	const clients = "https://clients.example.com:8443"
	a := e.stack.Start(t, testenv.ReplicaOptions{
		Name: "all-a", Role: "all",
		Endpoints: `{"default":{"surface":["ui","api"]},"clients":{"listen":"127.0.0.1:0","base_url":"` + clients + `",` +
			`"surface":["ci_exchange","packages","files"],"exposure":"all","auth":{"token_types":["pat","cit"],"bound_tokens_only":false}}}`,
	})
	e.issuer(t, a, "gitlab-main", false)
	e.stack.Repository("npm-internal", "local", "npm", "{}")
	reader := e.stack.User("reader")
	e.stack.Policy("npm-read", []string{"read"}, []string{"npm-internal"}, reader)
	readerPAT := e.stack.Token(reader, scope.Default())
	e.stack.Repository("files-internal", "local", "generic", "{}")
	wantStatus(t, e.do(a, "POST", mappingsOf("gitlab-main"), mapping("acme-publish", 100, all(eq("project_id", "4242"), eq("ref_protected", true)),
		grants(inline("it/npm-internal", []string{"@acme/*"}, "read", "deploy")))), 201, "")

	r := e.do(a, "GET", issuersPath+"/gitlab-main/snippets/gitlab-ci?mapping=acme-publish", nil)
	wantStatus(t, r, 200, "")
	for _, want := range []string{
		`QUADER_URL: "` + clients + `"`, "//clients.example.com:8443/api/npm/it/npm-internal/:_authToken=${QUADER_TOKEN}",
		"npm publish --registry " + clients + "/api/npm/it/npm-internal/", `"` + snippetBase + `/api/v1/tokens/current"`,
	} {
		if !strings.Contains(string(r.Body), want) {
			t.Errorf("the CI snippet lacks %q:\n%s", want, r.Body)
		}
	}

	const repositories = "/api/v1/projects/it/repositories"
	want := `"addresses":["` + clients + `/api/npm/it/npm-internal/","` + clients + `/files/it/npm-internal/"]`
	for _, tok := range []string{e.opsPAT, readerPAT} {
		for what, ask := range map[string]func() testenv.Answer{
			"the read": func() testenv.Answer { return e.as(a, tok, "GET", repositories+"/npm-internal", nil) },
			"the list": func() testenv.Answer { return e.as(a, tok, "GET", repositories, nil) },
			"the batch": func() testenv.Answer {
				return e.as(a, tok, "POST", repositories+"/batch-get", map[string]any{"keys": []string{"npm-internal"}})
			},
		} {
			if got := ask(); got.Status != 200 || !strings.Contains(string(got.Body), want) {
				t.Errorf("%s: %d %s, want %s", what, got.Status, got.Body, want)
			}
		}
	}

	formats := func() map[string]any {
		t.Helper()
		var out struct {
			Formats []map[string]any `json:"formats"`
		}
		got := e.as(a, readerPAT, "GET", "/api/v1/formats", nil)
		if err := json.Unmarshal(got.Body, &out); err != nil || got.Status != 200 {
			t.Fatalf("the formats: %d %v %s", got.Status, err, got.Body)
		}
		bases := map[string]any{}
		for _, f := range out.Formats {
			bases[f["name"].(string)] = f["clientsBaseUrl"]
		}
		return bases
	}
	if got := formats(); got["npm"] != clients || got["generic"] != clients {
		t.Errorf("the formats' base addresses: npm %v, generic %v, want %s", got["npm"], got["generic"], clients)
	}

	// The page's host serves no files: the file comes in where the addresses say.
	wantStatus(t, e.stack.DoAt(a.Addr("clients"), "clients.example.com:8443", "PUT", "/files/it/files-internal/a.txt", e.opsPAT, []byte("hello"),
		"Content-Type", "application/octet-stream"), 201, "")
	got := e.do(a, "GET", repositories+"/files-internal/items?path=a.txt", nil)
	if file := clients + "/files/it/files-internal/a.txt"; got.Status != 200 || !strings.Contains(string(got.Body), `"downloadUrl":"`+file+`"`) {
		t.Errorf("the file's description: %d %s, want the download at %s", got.Status, got.Body, file)
	}
}
