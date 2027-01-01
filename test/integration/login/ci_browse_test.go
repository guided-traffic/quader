//go:build integration

package login

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/test/cistub"
)

// The pipeline picker's reads at the provider double (ci-federation.md R-CI-038, api-and-ui.md R-UI-281): one case per kind of
// connection, each over the double's corpus of two tenants with three repositories of three branches, in pages of two, so the
// pagination of each kind runs on bytes of data; and the refusals of a request without this sign-in's access.

// browseIDs reads the members of a page's items.
func browseItems(t *testing.T, body string) ([]map[string]any, string) {
	t.Helper()
	doc := jsonOf(t, body)
	var out []map[string]any
	for _, it := range doc["items"].([]any) {
		out = append(out, it.(map[string]any))
	}
	next, _ := doc["next"].(string)
	return out, next
}

// browse calls one list with the browser's session and returns its items and the next cursor; it fails the test on another status.
func (b *browser) browse(accountID, list string, q url.Values) ([]map[string]any, string) {
	b.t.Helper()
	resp, body := b.send(http.MethodGet, "/api/v1/users/me/ci-accounts/"+accountID+"/browse/"+list+"?"+q.Encode(), "", nil)
	if resp.StatusCode != http.StatusOK {
		b.t.Fatalf("%s: %d %s", list, resp.StatusCode, body)
	}
	return browseItems(b.t, body)
}

func (b *browser) accountOf(provider string) string {
	b.t.Helper()
	for _, a := range b.accounts() {
		if a["provider"] == provider {
			return a["id"].(string)
		}
	}
	b.t.Fatalf("no account at %s", provider)
	return ""
}

func names(items []map[string]any, member string) string {
	var out []string
	for _, it := range items {
		out = append(out, it[member].(string))
	}
	return strings.Join(out, ",")
}

// TestR_CI_038_BrowseGitHubThroughTheApp: the app's installations are the tenants, an installation's repositories come in pages of
// the Link header, the search narrows them, branches say their protection and environments are listed; every answer records
// ci_account.used with the session's access token at the provider; GitHub's single sign-on refusal is said with its URL.
func TestR_CI_038_BrowseGitHubThroughTheApp(t *testing.T) {
	e, stub := ciEnv(t)
	alice := e.browser()
	alice.mustLogin("corp")
	alice.connect("gh")
	id := alice.accountOf("gh")

	tenants, _ := alice.browse(id, "tenants", nil)
	if names(tenants, "name") != "acme,octo-alice" || tenants[0]["id"] != "9001" || tenants[0]["kind"] != "organization" {
		t.Fatalf("tenants %v", tenants)
	}
	repos, next := alice.browse(id, "repositories", url.Values{"tenant": {tenants[0]["key"].(string)}})
	if names(repos, "path") != "acme/app,acme/infra" || repos[0]["id"] != "812734" || next != "2" {
		t.Fatalf("first page %v, next %q", repos, next)
	}
	rest, next := alice.browse(id, "repositories", url.Values{"tenant": {tenants[0]["key"].(string)}, "cursor": {next}})
	if names(rest, "path") != "acme/web" || next != "" {
		t.Fatalf("second page %v, next %q", rest, next)
	}
	found, _ := alice.browse(id, "repositories", url.Values{"tenant": {tenants[0]["key"].(string)}, "q": {"inf"}})
	if names(found, "path") != "acme/infra" {
		t.Fatalf("search %v", found)
	}
	branches, next := alice.browse(id, "branches", url.Values{"repository": {"acme/app"}})
	if names(branches, "name") != "main,release/1.x" || branches[0]["protected"] != true || next != "2" {
		t.Fatalf("branches %v, next %q", branches, next)
	}
	envs, _ := alice.browse(id, "environments", url.Values{"repository": {"acme/app"}, "q": {"prod"}})
	if names(envs, "name") != "production" {
		t.Fatalf("environments %v", envs)
	}
	access, _ := stub.Issued()
	for _, c := range stub.Calls() {
		if strings.Contains(c.Path, "/repos/") && (c.Token == "" || c.Token != access[0]) {
			t.Errorf("%s carried %q, want the session's access", c.Path, c.Token)
		}
	}
	if used := e.audit.events(audit.EventCIAccountUsed); len(used) != 6 {
		t.Errorf("ci_account.used: %d events, want one per answer", len(used))
	}

	stub.FailNextWith(cistub.GitHub, http.StatusForbidden, map[string]string{"X-GitHub-SSO": "required; url=https://github.com/orgs/acme/sso?authorization_request=AZ"})
	resp, body := alice.send(http.MethodGet, "/api/v1/users/me/ci-accounts/"+id+"/browse/branches?repository=acme/app", "", nil)
	if resp.StatusCode != http.StatusForbidden || !strings.Contains(body, "ci_provider_sso_required") || !strings.Contains(body, "authorization_request=AZ") {
		t.Errorf("single sign-on: %d %s", resp.StatusCode, body)
	}
	stub.FailNextWith(cistub.GitHub, http.StatusTooManyRequests, map[string]string{"Retry-After": "120"})
	resp, body = alice.send(http.MethodGet, "/api/v1/users/me/ci-accounts/"+id+"/browse/tenants", "", nil)
	if resp.StatusCode != http.StatusTooManyRequests || !strings.Contains(body, "retryAt") || resp.Header.Get("Retry-After") == "" {
		t.Errorf("rate limit: %d %v %s", resp.StatusCode, resp.Header, body)
	}
}

// TestR_CI_038_BrowseGitLabAndBitbucket: GitLab's namespaces with X-Next-Page and its server-side branch search; Bitbucket's one
// workspace of a per-workspace issuer, its repositories in pages of the body's next and branches whose protection it does not say.
func TestR_CI_038_BrowseGitLabAndBitbucket(t *testing.T) {
	e, _ := ciEnv(t)
	alice := e.browser()
	alice.mustLogin("corp")
	alice.connect("gl")
	alice.connect("bb")

	gl := alice.accountOf("gl")
	tenants, _ := alice.browse(gl, "tenants", url.Values{"q": {"acme"}})
	if len(tenants) != 1 || tenants[0]["key"] != "group:9001" {
		t.Fatalf("gitlab tenants %v", tenants)
	}
	repos, next := alice.browse(gl, "repositories", url.Values{"tenant": {"group:9001"}})
	if names(repos, "id") != "812734,812735" || next != "2" {
		t.Fatalf("gitlab projects %v, next %q", repos, next)
	}
	branches, _ := alice.browse(gl, "branches", url.Values{"repository": {"812734"}, "q": {"release"}})
	if names(branches, "name") != "release/1.x" || branches[0]["protected"] != true {
		t.Fatalf("gitlab branches %v", branches)
	}

	bb := alice.accountOf("bb")
	only, _ := alice.browse(bb, "tenants", url.Values{"only": {"acme"}})
	if len(only) != 1 || only[0]["id"] != "{00000000-0000-4000-8000-000000009001}" || only[0]["key"] != "acme" {
		t.Fatalf("the issuer's workspace %v", only)
	}
	repos, next = alice.browse(bb, "repositories", url.Values{"tenant": {"acme"}})
	if names(repos, "path") != "acme/app,acme/infra" || next != "2" {
		t.Fatalf("bitbucket repositories %v, next %q", repos, next)
	}
	branches, _ = alice.browse(bb, "branches", url.Values{"repository": {"acme/app"}})
	if names(branches, "name") != "main,release/1.x" || branches[0]["protected"] != nil {
		t.Fatalf("bitbucket branches %v", branches)
	}
}

// TestR_CI_038_BrowseForgejoWithAPastedToken: a pasted token browses like an app's access: the user first, then the organizations,
// and an owner's repositories by its ID.
func TestR_CI_038_BrowseForgejoWithAPastedToken(t *testing.T) {
	e, stub := ciEnv(t)
	alice := e.browser()
	alice.mustLogin("corp")
	stub.AddToken(cistub.Forgejo, "forge-token-of-alice", cistub.User{ID: "583231", Login: "octo-alice"})
	if resp, body := alice.send(http.MethodPost, "/api/v1/users/me/ci-accounts", `{"provider":"forge","token":"forge-token-of-alice"}`, nil); resp.StatusCode != http.StatusCreated {
		t.Fatalf("paste: %d %s", resp.StatusCode, body)
	}
	id := alice.accountOf("forge")
	tenants, _ := alice.browse(id, "tenants", nil)
	if names(tenants, "name") != "octo-alice,acme" || tenants[0]["kind"] != "user" {
		t.Fatalf("tenants %v", tenants)
	}
	repos, _ := alice.browse(id, "repositories", url.Values{"tenant": {"583231"}, "q": {"note"}})
	if names(repos, "path") != "octo-alice/notes" {
		t.Fatalf("repositories %v", repos)
	}
	for _, c := range stub.Calls() {
		if strings.HasPrefix(c.Path, "/forgejo/api/v1/repos/") && c.Token != "forge-token-of-alice" {
			t.Errorf("%s carried %q", c.Path, c.Token)
		}
	}
}

// TestR_CI_038_BrowsingNeedsThisSignInsAccess: another session of the same user, an access the provider no longer takes (401) and
// a personal access token reach no list: 409 connect_required with the connect's start, and 403 session_required.
func TestR_CI_038_BrowsingNeedsThisSignInsAccess(t *testing.T) {
	e, stub := ciEnv(t)
	ctx := context.Background()
	alice := e.browser()
	alice.mustLogin("corp")
	alice.connect("gh")
	id := alice.accountOf("gh")

	other := e.browser()
	other.mustLogin("corp")
	resp, body := other.send(http.MethodGet, "/api/v1/users/me/ci-accounts/"+id+"/browse/tenants", "", nil)
	if resp.StatusCode != http.StatusConflict || !strings.Contains(body, `"code":"connect_required"`) || jsonOf(t, body)["startUrl"] != other.startURL("gh") ||
		other.startURL("gh") == alice.startURL("gh") {
		t.Fatalf("another session: %d %s", resp.StatusCode, body)
	}
	stub.FailNext(cistub.GitHub, http.StatusUnauthorized)
	resp, body = alice.send(http.MethodGet, "/api/v1/users/me/ci-accounts/"+id+"/browse/tenants", "", nil)
	if resp.StatusCode != http.StatusConflict || !strings.Contains(body, "connect_required") || !strings.Contains(body, "401") {
		t.Fatalf("an expired access: %d %s", resp.StatusCode, body)
	}
	p := e.components[0]
	u, err := p.manager.GetUser(ctx, "alice")
	if err != nil {
		t.Fatal(err)
	}
	pat, err := p.tokens.Create(ctx, token.CreateRequest{
		Caller: principal.Caller{Actor: audit.Actor{Kind: "user", ID: u.ID, Name: u.Name}}, Type: token.TypePAT, OwnerID: u.ID,
		Description: "ci", Scope: []byte(`{"inherit":true}`), Via: "api",
	})
	if err != nil {
		t.Fatal(err)
	}
	if code, body := e.bearer(pat.Secret, http.MethodGet, "/api/v1/users/me/ci-accounts/"+id+"/browse/tenants", ""); code != http.StatusForbidden || !strings.Contains(body, "session_required") {
		t.Fatalf("a personal access token: %d %s", code, body)
	}
	// Nor does it read the start of a connect, which is of a session.
	if code, body := e.bearer(pat.Secret, http.MethodGet, "/api/v1/users/me/ci-providers", ""); code != http.StatusOK || strings.Contains(body, "/start?") {
		t.Fatalf("a personal access token's connections: %d %s", code, body)
	}
}
