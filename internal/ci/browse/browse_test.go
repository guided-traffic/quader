package browse

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// fixtureServer answers each path with a fixture of testdata and the headers of its pagination; it records the requests.
type fixtureServer struct {
	t      *testing.T
	routes map[string]route
	seen   []*http.Request
}

type route struct {
	file   string
	header map[string]string
}

func serve(t *testing.T, routes map[string]route) (*fixtureServer, Call) {
	t.Helper()
	fs := &fixtureServer{t: t, routes: routes}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fs.seen = append(fs.seen, r)
		rt, ok := fs.routes[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer t0k" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		for k, v := range rt.header {
			w.Header().Set(k, v)
		}
		body, err := os.ReadFile(filepath.Join("testdata", rt.file))
		if err != nil {
			t.Errorf("fixture %s: %v", rt.file, err)
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return fs, Call{Client: srv.Client(), API: srv.URL, Authorization: "Bearer t0k"}
}

func (fs *fixtureServer) last() *http.Request { return fs.seen[len(fs.seen)-1] }

const ghNext = `<https://api.github.com/user/installations?page=2&per_page=100>; rel="next", <https://api.github.com/user/installations?page=5>; rel="last"`

// R-CI-038: the GitHub adapter reads the app's installations, their repositories, the search, the branches with their protection
// and the environments from GitHub's documented shapes, and follows the Link header's next page by its page number only.
func TestR_CI_038_GitHubListsFromItsDocumentedShapes(t *testing.T) {
	fs, c := serve(t, map[string]route{
		"/user/installations":                     {"github/installations.json", map[string]string{"Link": ghNext}},
		"/user/installations/3/repositories":      {"github/repositories.json", nil},
		"/search/repositories":                    {"github/search.json", nil},
		"/repos/octocat/Hello-World/branches":     {"github/branches.json", nil},
		"/repos/octocat/Hello-World/environments": {"github/environments.json", nil},
	})
	ctx := context.Background()
	g := github{}
	tenants, err := g.Tenants(ctx, c, Query{})
	if err != nil || len(tenants.Items) != 2 || tenants.Next != "2" {
		t.Fatalf("tenants %+v, %v", tenants, err)
	}
	if got := tenants.Items[1]; got != (Tenant{ID: "9919", Name: "github", Kind: "organization", Key: "3:github"}) {
		t.Errorf("an organization reads %+v", got)
	}
	if only, _ := g.Tenants(ctx, c, Query{Search: "OCTO"}); len(only.Items) != 1 || only.Items[0].Name != "octocat" {
		t.Errorf("the search keeps the matches of the page: %+v", only.Items)
	}
	repos, err := g.Repositories(ctx, c, "3:github", Query{})
	if err != nil || len(repos.Items) != 1 || repos.Items[0] != (Repository{ID: "1296269", Path: "octocat/Hello-World", Key: "octocat/Hello-World", DefaultBranch: "master"}) {
		t.Fatalf("repositories %+v, %v", repos, err)
	}
	if _, err := g.Repositories(ctx, c, "3:github", Query{Search: "tetris", Cursor: "2"}); err != nil {
		t.Fatal(err)
	}
	if q := fs.last().URL.Query(); q.Get("q") != "tetris in:name user:github" || q.Get("page") != "2" {
		t.Errorf("the search asks %v", q)
	}
	branches, err := g.Branches(ctx, c, "octocat/Hello-World", Query{})
	if err != nil || len(branches.Items) != 2 || !*branches.Items[0].Protected || *branches.Items[1].Protected {
		t.Fatalf("branches %+v, %v", branches, err)
	}
	envs, err := g.Environments(ctx, c, "octocat/Hello-World", Query{Search: "stag"})
	if err != nil || len(envs.Items) != 1 || envs.Items[0].Name != "staging" {
		t.Fatalf("environments %+v, %v", envs, err)
	}
	for _, key := range []string{"octocat", "a/b/c", "../x", "x:y"} {
		if _, err := g.Branches(ctx, c, key, Query{}); !errors.As(err, new(BadQuery)) {
			t.Errorf("the key %q: %v", key, err)
		}
	}
}

// R-CI-038: the GitLab adapter lists namespaces with their subgroups, a group's and a user's projects, branches and environments,
// and takes the next page from X-Next-Page.
func TestR_CI_038_GitLabListsFromItsDocumentedShapes(t *testing.T) {
	fs, c := serve(t, map[string]route{
		"/namespaces":                     {"gitlab/namespaces.json", map[string]string{"X-Next-Page": "2"}},
		"/groups/2/projects":              {"gitlab/projects.json", map[string]string{"X-Next-Page": ""}},
		"/users/user1/projects":           {"gitlab/projects.json", nil},
		"/projects/9/repository/branches": {"gitlab/branches.json", nil},
		"/projects/9/environments":        {"gitlab/environments.json", nil},
	})
	ctx := context.Background()
	g := gitlab{}
	tenants, err := g.Tenants(ctx, c, Query{Search: "o"})
	if err != nil || len(tenants.Items) != 3 || tenants.Next != "2" || fs.last().URL.Query().Get("search") != "o" {
		t.Fatalf("tenants %+v, %v", tenants, err)
	}
	if tenants.Items[0].Key != "user:user1" || tenants.Items[2] != (Tenant{ID: "3", Name: "foo/bar", Kind: "group", Key: "group:3"}) {
		t.Errorf("namespaces read %+v", tenants.Items)
	}
	repos, err := g.Repositories(ctx, c, "group:2", Query{})
	if err != nil || repos.Next != "" || repos.Items[0] != (Repository{ID: "9", Path: "h5bp/html5-boilerplate", Key: "9", Private: true, DefaultBranch: "main"}) || repos.Items[1].Private {
		t.Fatalf("projects %+v, %v", repos, err)
	}
	if _, err := g.Repositories(ctx, c, "user:user1", Query{}); err != nil {
		t.Errorf("a user's projects: %v", err)
	}
	branches, err := g.Branches(ctx, c, "9", Query{Search: "ma"})
	if err != nil || len(branches.Items) != 2 || fs.last().URL.Query().Get("search") != "ma" {
		t.Fatalf("branches %+v, %v", branches, err)
	}
	envs, err := g.Environments(ctx, c, "9", Query{Search: "pr"})
	if err != nil || len(envs.Items) != 1 || envs.Items[0].Name != "production" || fs.last().URL.Query().Has("search") {
		t.Fatalf("a short search filters the page: %+v, %v, %v", envs, err, fs.last().URL.Query())
	}
	if _, err := g.Repositories(ctx, c, "group:x", Query{}); !errors.As(err, new(BadQuery)) {
		t.Errorf("a group key that is no ID: %v", err)
	}
}

// R-CI-038: the Bitbucket adapter reads one workspace or the user's workspaces, repositories and branches, quotes a search in BBQL
// and takes only the page value of the body's next URL.
func TestR_CI_038_BitbucketListsFromItsDocumentedShapes(t *testing.T) {
	fs, c := serve(t, map[string]route{
		"/workspaces/bitbucket":                        {"bitbucket/workspace.json", nil},
		"/user/permissions/workspaces":                 {"bitbucket/workspaces.json", nil},
		"/repositories/bbworkspace1":                   {"bitbucket/repositories.json", nil},
		"/repositories/bbworkspace1/app/refs/branches": {"bitbucket/branches.json", nil},
	})
	ctx := context.Background()
	b := bitbucket{}
	one, err := b.Tenants(ctx, c, Query{Only: "bitbucket"})
	if err != nil || len(one.Items) != 1 || one.Items[0].ID != "{a15fb181-db1f-48f7-b41f-e1eff06929d6}" || one.Next != "" {
		t.Fatalf("the issuer's workspace %+v, %v", one, err)
	}
	all, err := b.Tenants(ctx, c, Query{})
	if err != nil || all.Next != "2" || all.Items[0].Key != "bbworkspace1" {
		t.Fatalf("workspaces %+v, %v", all, err)
	}
	repos, err := b.Repositories(ctx, c, "bbworkspace1", Query{Search: `a"pp`})
	if err != nil || len(repos.Items) != 2 || repos.Next != "2" || repos.Items[0].DefaultBranch != "main" || repos.Items[1].DefaultBranch != "" {
		t.Fatalf("repositories %+v, %v", repos, err)
	}
	if q := fs.last().URL.Query().Get("q"); q != `name ~ "a\"pp"` {
		t.Errorf("BBQL %q", q)
	}
	branches, err := b.Branches(ctx, c, "bbworkspace1/app", Query{})
	if err != nil || len(branches.Items) != 1 || branches.Items[0].Protected != nil {
		t.Fatalf("branches %+v, %v", branches, err)
	}
	if _, err := b.Tenants(ctx, c, Query{Only: "../x"}); !errors.As(err, new(BadQuery)) {
		t.Errorf("a slug with a dot segment: %v", err)
	}
}

// R-CI-038: the Forgejo adapter puts the user before the organizations, searches an owner's repositories by its ID and filters a
// page of branches; Forgejo takes "token" as its scheme, as the account says.
func TestR_CI_038_ForgejoListsFromItsDocumentedShapes(t *testing.T) {
	fs, c := serve(t, map[string]route{
		"/user":                           {"forgejo/user.json", nil},
		"/user/orgs":                      {"forgejo/orgs.json", nil},
		"/repos/search":                   {"forgejo/repos-search.json", map[string]string{"Link": `<https://codeberg.org/api/v1/repos/search?page=3&uid=12>; rel="next"`}},
		"/repos/forgejo/forgejo/branches": {"forgejo/branches.json", nil},
	})
	ctx := context.Background()
	f := forgejo{}
	tenants, err := f.Tenants(ctx, c, Query{})
	if err != nil || len(tenants.Items) != 2 || tenants.Items[0] != (Tenant{ID: "90210", Name: "sam", Kind: "user", Key: "90210"}) || tenants.Items[1].Key != "12" {
		t.Fatalf("tenants %+v, %v", tenants, err)
	}
	repos, err := f.Repositories(ctx, c, "12", Query{Search: "forg"})
	if q := fs.last().URL.Query(); err != nil || repos.Next != "3" || repos.Items[0].ID != "177" || q.Get("uid") != "12" || q.Get("exclusive") != "true" || q.Get("q") != "forg" {
		t.Fatalf("repositories %+v, %v, %v", repos, err, q)
	}
	branches, err := f.Branches(ctx, c, "forgejo/forgejo", Query{Search: "v12"})
	if err != nil || len(branches.Items) != 1 || *branches.Items[0].Protected {
		t.Fatalf("branches %+v, %v", branches, err)
	}
}

// R-UI-281: a refusal is told apart as the picker says it: 401 leads to connecting again, GitHub's 403 with X-GitHub-SSO names the
// authorization, a rate limit its time from Retry-After or the reset header, 404 and the rest keep their status.
func TestR_UI_281_TheProvidersRefusalsAreToldApart(t *testing.T) {
	now := time.Date(2026, 12, 4, 15, 0, 0, 0, time.UTC)
	type answer struct {
		status int
		header http.Header
	}
	resp := func(status int, h map[string]string) answer {
		a := answer{status: status, header: http.Header{}}
		for k, v := range h {
			a.header.Set(k, v)
		}
		return a
	}
	cases := []struct {
		name string
		resp answer
		want Failure
	}{
		{"expired", resp(401, nil), Expired},
		{"sso", resp(403, map[string]string{"X-GitHub-SSO": "required; url=https://github.com/orgs/acme/sso?authorization_request=AZ"}), SSORequired},
		{"github limit", resp(403, map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": strconv.FormatInt(now.Add(7*time.Minute).Unix(), 10)}), RateLimited},
		{"429 retry-after", resp(429, map[string]string{"Retry-After": "90"}), RateLimited},
		{"forbidden", resp(403, nil), Failed},
		{"gone", resp(404, nil), NotFound},
		{"server", resp(502, nil), Failed},
	}
	for _, c := range cases {
		e := classify("the branches of acme/app", c.resp.status, c.resp.header, now)
		if e.Failure != c.want || e.Status != c.resp.status {
			t.Errorf("%s: %+v", c.name, e)
		}
	}
	if e := classify("x", 403, cases[1].resp.header, now); e.SSOURL != "https://github.com/orgs/acme/sso?authorization_request=AZ" {
		t.Errorf("the SSO URL %q", e.SSOURL)
	}
	if e := classify("x", 403, cases[2].resp.header, now); !e.RetryAt.Equal(now.Add(7 * time.Minute)) {
		t.Errorf("the reset time %v", e.RetryAt)
	}
	if e := classify("x", 429, cases[3].resp.header, now); !e.RetryAt.Equal(now.Add(90 * time.Second)) {
		t.Errorf("Retry-After %v", e.RetryAt)
	}
	if e := classify("the branches of acme/app", 500, nil, now); !strings.Contains(e.Error(), "the branches of acme/app with 500") {
		t.Errorf("the text %q", e.Error())
	}
}

// R-CI-038: a cursor is a page value the package handed out, never a provider's URL, and the search text is bounded.
func TestR_CI_038_ACursorIsAPageValueNeverAURL(t *testing.T) {
	for _, q := range []Query{{Cursor: "https://evil.example/x"}, {Cursor: "2&x=1"}, {Search: strings.Repeat("a", MaxSearch+1)}, {Search: "a\nb"}} {
		if err := q.check(); !errors.As(err, new(BadQuery)) {
			t.Errorf("%+v: %v", q, err)
		}
	}
	h := http.Header{"Link": {`<https://api.github.com/x?page=https%3A%2F%2Fevil>; rel="next"`}}
	if got := linkNext(h, "page"); got != "" {
		t.Errorf("a next page that is no page value: %q", got)
	}
	if got := nextOfURL("https://api.bitbucket.org/2.0/x?page=Y3Vyc29y", "page"); got != "Y3Vyc29y" {
		t.Errorf("an opaque page value %q", got)
	}
}
