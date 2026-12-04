package cistub

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

// The listing endpoints of the picker (ci-federation.md R-CI-038), over a seeded corpus of two tenants with three repositories of
// three branches each and two environments, served in pages of two in each kind's own pagination: GitHub's and Forgejo's Link
// header, GitLab's X-Next-Page, Bitbucket's next. The shapes are the providers' documented ones, trimmed to the members Quader
// reads (the links are in internal/ci/browse). Each answer needs a token the double issued or a test added.

// pageSize is the double's page: two, so that a corpus of bytes exercises the pagination.
const pageSize = 2

// Tenant, Repo and Branch are the corpus.
type Tenant struct {
	ID, Name, Kind string
	Repos          []Repo
}

// Repo is a repository of the corpus.
type Repo struct {
	ID, Name     string
	Branches     []Branch
	Environments []string
}

// Branch is a branch of the corpus.
type Branch struct {
	Name      string
	Protected bool
}

// DefaultCorpus is the seeded corpus: acme (an organization, ID 9001) and its three repositories, and the user's own account
// (ID 583231) with three.
func DefaultCorpus() []Tenant {
	repos := func(base int, names ...string) []Repo {
		out := make([]Repo, 0, len(names))
		for i, n := range names {
			out = append(out, Repo{
				ID: strconv.Itoa(base + i), Name: n,
				Branches:     []Branch{{"main", true}, {"release/1.x", true}, {"feature/login", false}},
				Environments: []string{"production", "staging"},
			})
		}
		return out
	}
	return []Tenant{
		{ID: "9001", Name: "acme", Kind: "Organization", Repos: repos(812734, "app", "infra", "web")},
		{ID: "583231", Name: "octo-alice", Kind: "User", Repos: repos(912000, "dotfiles", "notes", "tools")},
	}
}

// SetCorpus replaces the corpus.
func (s *Stub) SetCorpus(c []Tenant) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.corpus = c
}

// FailNextWith makes the next call to kind answer status with the headers given (GitHub's X-GitHub-SSO, a Retry-After).
func (s *Stub) FailNextWith(kind string, status int, header map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failNext[kind] = status
	s.failHeader[kind] = header
}

func (s *Stub) browseRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /github/api/user/installations", s.list(GitHub, "Bearer ", s.githubInstallations))
	mux.HandleFunc("GET /github/api/user/installations/{iid}/repositories", s.list(GitHub, "Bearer ", s.githubRepos))
	mux.HandleFunc("GET /github/api/search/repositories", s.list(GitHub, "Bearer ", s.githubSearch))
	mux.HandleFunc("GET /github/api/repos/{owner}/{repo}/branches", s.list(GitHub, "Bearer ", s.githubBranches))
	mux.HandleFunc("GET /github/api/repos/{owner}/{repo}/environments", s.list(GitHub, "Bearer ", s.githubEnvironments))
	mux.HandleFunc("GET /gitlab/api/v4/namespaces", s.list(GitLab, "Bearer ", s.gitlabNamespaces))
	mux.HandleFunc("GET /gitlab/api/v4/groups/{id}/projects", s.list(GitLab, "Bearer ", s.gitlabProjects))
	mux.HandleFunc("GET /gitlab/api/v4/users/{id}/projects", s.list(GitLab, "Bearer ", s.gitlabProjects))
	mux.HandleFunc("GET /gitlab/api/v4/projects/{id}/repository/branches", s.list(GitLab, "Bearer ", s.gitlabBranches))
	mux.HandleFunc("GET /gitlab/api/v4/projects/{id}/environments", s.list(GitLab, "Bearer ", s.gitlabEnvironments))
	mux.HandleFunc("GET /bitbucket/2.0/workspaces/{slug}", s.list(Bitbucket, "Bearer ", s.bitbucketWorkspace))
	mux.HandleFunc("GET /bitbucket/2.0/user/permissions/workspaces", s.list(Bitbucket, "Bearer ", s.bitbucketWorkspaces))
	mux.HandleFunc("GET /bitbucket/2.0/repositories/{ws}", s.list(Bitbucket, "Bearer ", s.bitbucketRepos))
	mux.HandleFunc("GET /bitbucket/2.0/repositories/{ws}/{repo}/refs/branches", s.list(Bitbucket, "Bearer ", s.bitbucketBranches))
	mux.HandleFunc("GET /forgejo/api/v1/user/orgs", s.list(Forgejo, "token ", s.forgejoOrgs))
	mux.HandleFunc("GET /forgejo/api/v1/repos/search", s.list(Forgejo, "token ", s.forgejoRepos))
	mux.HandleFunc("GET /forgejo/api/v1/repos/{owner}/{repo}/branches", s.list(Forgejo, "token ", s.forgejoBranches))
}

// lister answers one listing with the caller's user; it returns the body and the headers to set, or a status.
type lister func(r *http.Request, who User) (body any, header http.Header, status int)

// list checks the token like the user endpoint, then serves the listing.
func (s *Stub) list(kind, scheme string, f lister) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.failed(kind, w, r) {
			return
		}
		tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), scheme)
		who, known := s.tokens[tok]
		if !ok || !known || who.kind != kind {
			s.record(kind, r, tok, http.StatusUnauthorized)
			http.Error(w, `{"message":"Bad credentials"}`, http.StatusUnauthorized)
			return
		}
		body, header, status := f(r, who.user)
		if status == 0 {
			status = http.StatusOK
		}
		s.record(kind, r, tok, status)
		for k, v := range header {
			w.Header()[k] = v
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	}
}

// page cuts a list into the page the request asks for (page, 1-based) and says whether one follows.
func page[T any](r *http.Request, all []T) ([]T, int, bool) {
	n, err := strconv.Atoi(r.URL.Query().Get("page"))
	if err != nil || n < 1 {
		n = 1
	}
	from := min((n-1)*pageSize, len(all))
	to := min(from+pageSize, len(all))
	return all[from:to], n, to < len(all)
}

// link is a Link header with rel="next" to the same request's next page.
func link(r *http.Request, next int) http.Header {
	u := *r.URL
	q := u.Query()
	q.Set("page", strconv.Itoa(next))
	u.RawQuery = q.Encode()
	return http.Header{"Link": {fmt.Sprintf(`<https://provider.example%s>; rel="next", <https://provider.example%s>; rel="last"`, u.String(), u.Path)}}
}

func contains(name, q string) bool {
	return q == "" || strings.Contains(strings.ToLower(name), strings.ToLower(q))
}

func (s *Stub) tenant(pred func(Tenant) bool) (Tenant, bool) {
	for _, t := range s.corpus {
		if pred(t) {
			return t, true
		}
	}
	return Tenant{}, false
}

func (s *Stub) repo(owner, name string) (Tenant, Repo, bool) {
	for _, t := range s.corpus {
		for _, r := range t.Repos {
			if (t.Name == owner && r.Name == name) || (owner == "" && r.ID == name) {
				return t, r, true
			}
		}
	}
	return Tenant{}, Repo{}, false
}

// GitHub

func (s *Stub) githubInstallations(r *http.Request, _ User) (any, http.Header, int) {
	items, n, more := page(r, s.corpus)
	type account struct {
		ID    json.Number `json:"id"`
		Login string      `json:"login"`
		Type  string      `json:"type"`
	}
	type inst struct {
		ID      json.Number `json:"id"`
		Account account     `json:"account"`
	}
	out := []inst{}
	for i, t := range items {
		out = append(out, inst{ID: json.Number(strconv.Itoa(40000 + (n-1)*pageSize + i)), Account: account{json.Number(t.ID), t.Name, t.Kind}})
	}
	var h http.Header
	if more {
		h = link(r, n+1)
	}
	return map[string]any{"total_count": len(s.corpus), "installations": out}, h, 0
}

type ghRepo struct {
	ID            json.Number `json:"id"`
	Name          string      `json:"name"`
	FullName      string      `json:"full_name"`
	Private       bool        `json:"private"`
	DefaultBranch string      `json:"default_branch"`
}

func (s *Stub) githubRepoList(t Tenant, q string) []ghRepo {
	var out []ghRepo
	for _, x := range t.Repos {
		if contains(x.Name, q) {
			out = append(out, ghRepo{json.Number(x.ID), x.Name, t.Name + "/" + x.Name, true, "main"})
		}
	}
	return out
}

func (s *Stub) githubRepos(r *http.Request, _ User) (any, http.Header, int) {
	i, err := strconv.Atoi(r.PathValue("iid"))
	if err != nil || i < 40000 || i-40000 >= len(s.corpus) {
		return map[string]string{"message": "Not Found"}, nil, http.StatusNotFound
	}
	all := s.githubRepoList(s.corpus[i-40000], "")
	items, n, more := page(r, all)
	var h http.Header
	if more {
		h = link(r, n+1)
	}
	return map[string]any{"total_count": len(all), "repositories": items}, h, 0
}

func (s *Stub) githubSearch(r *http.Request, _ User) (any, http.Header, int) {
	q := r.URL.Query().Get("q")
	var text, owner string
	for _, f := range strings.Fields(q) {
		switch {
		case strings.HasPrefix(f, "user:"):
			owner = strings.TrimPrefix(f, "user:")
		case f == "in:name":
		default:
			text = f
		}
	}
	t, _ := s.tenant(func(t Tenant) bool { return t.Name == owner })
	all := s.githubRepoList(t, text)
	items, n, more := page(r, all)
	var h http.Header
	if more {
		h = link(r, n+1)
	}
	return map[string]any{"total_count": len(all), "incomplete_results": false, "items": items}, h, 0
}

func (s *Stub) githubBranches(r *http.Request, _ User) (any, http.Header, int) {
	_, x, ok := s.repo(r.PathValue("owner"), r.PathValue("repo"))
	if !ok {
		return map[string]string{"message": "Not Found"}, nil, http.StatusNotFound
	}
	items, n, more := page(r, x.Branches)
	out := []map[string]any{}
	for _, b := range items {
		out = append(out, map[string]any{"name": b.Name, "protected": b.Protected, "commit": map[string]string{"sha": "0f3c"}})
	}
	var h http.Header
	if more {
		h = link(r, n+1)
	}
	return out, h, 0
}

func (s *Stub) githubEnvironments(r *http.Request, _ User) (any, http.Header, int) {
	_, x, ok := s.repo(r.PathValue("owner"), r.PathValue("repo"))
	if !ok {
		return map[string]string{"message": "Not Found"}, nil, http.StatusNotFound
	}
	out := []map[string]any{}
	for i, e := range x.Environments {
		out = append(out, map[string]any{"id": 161088068 + i, "name": e})
	}
	return map[string]any{"total_count": len(out), "environments": out}, nil, 0
}

// GitLab

func gitlabNext(n int, more bool) http.Header {
	h := http.Header{"X-Page": {strconv.Itoa(n)}, "X-Per-Page": {strconv.Itoa(pageSize)}}
	if more {
		h.Set("X-Next-Page", strconv.Itoa(n+1))
	} else {
		h.Set("X-Next-Page", "")
	}
	return h
}

func (s *Stub) gitlabNamespaces(r *http.Request, _ User) (any, http.Header, int) {
	q := r.URL.Query().Get("search")
	var all []map[string]any
	for _, t := range s.corpus {
		if contains(t.Name, q) {
			kind := "group"
			if t.Kind == "User" {
				kind = "user"
			}
			all = append(all, map[string]any{"id": json.Number(t.ID), "name": t.Name, "path": t.Name, "full_path": t.Name, "kind": kind})
		}
	}
	items, n, more := page(r, all)
	return items, gitlabNext(n, more), 0
}

func (s *Stub) gitlabProjects(r *http.Request, _ User) (any, http.Header, int) {
	id := r.PathValue("id")
	t, ok := s.tenant(func(t Tenant) bool { return t.ID == id || t.Name == id })
	if !ok {
		return map[string]string{"message": "404 Group Not Found"}, nil, http.StatusNotFound
	}
	q := r.URL.Query().Get("search")
	var all []map[string]any
	for _, x := range t.Repos {
		if contains(x.Name, q) {
			all = append(all, map[string]any{
				"id": json.Number(x.ID), "path": x.Name, "path_with_namespace": t.Name + "/" + x.Name, "visibility": "private", "default_branch": "main",
			})
		}
	}
	items, n, more := page(r, all)
	return items, gitlabNext(n, more), 0
}

func (s *Stub) gitlabBranches(r *http.Request, _ User) (any, http.Header, int) {
	_, x, ok := s.repo("", r.PathValue("id"))
	if !ok {
		return map[string]string{"message": "404 Project Not Found"}, nil, http.StatusNotFound
	}
	q := r.URL.Query().Get("search")
	var all []map[string]any
	for _, b := range x.Branches {
		if contains(b.Name, q) {
			all = append(all, map[string]any{"name": b.Name, "protected": b.Protected, "default": b.Name == "main"})
		}
	}
	items, n, more := page(r, all)
	return items, gitlabNext(n, more), 0
}

func (s *Stub) gitlabEnvironments(r *http.Request, _ User) (any, http.Header, int) {
	_, x, ok := s.repo("", r.PathValue("id"))
	if !ok {
		return map[string]string{"message": "404 Project Not Found"}, nil, http.StatusNotFound
	}
	var all []map[string]any
	for i, e := range x.Environments {
		all = append(all, map[string]any{"id": 30 + i, "name": e, "state": "available"})
	}
	items, n, more := page(r, all)
	return items, gitlabNext(n, more), 0
}

// Bitbucket

func bitbucketPage(r *http.Request, items any, n int, more bool) map[string]any {
	out := map[string]any{"pagelen": pageSize, "page": n, "values": items}
	if more {
		u := *r.URL
		q := u.Query()
		q.Set("page", strconv.Itoa(n+1))
		u.RawQuery = q.Encode()
		out["next"] = "https://api.bitbucket.example" + u.String()
	}
	return out
}

func uuidOf(id string) string { return fmt.Sprintf("{00000000-0000-4000-8000-%012s}", id) }

func (s *Stub) bitbucketWorkspace(r *http.Request, _ User) (any, http.Header, int) {
	t, ok := s.tenant(func(t Tenant) bool { return t.Name == r.PathValue("slug") })
	if !ok {
		return map[string]any{"type": "error", "error": map[string]string{"message": "No workspace"}}, nil, http.StatusNotFound
	}
	return map[string]any{"type": "workspace", "uuid": uuidOf(t.ID), "slug": t.Name, "name": t.Name}, nil, 0
}

func (s *Stub) bitbucketWorkspaces(r *http.Request, _ User) (any, http.Header, int) {
	var all []map[string]any
	for _, t := range s.corpus {
		all = append(all, map[string]any{
			"type": "workspace_membership", "permission": "member",
			"workspace": map[string]any{"type": "workspace", "uuid": uuidOf(t.ID), "slug": t.Name, "name": t.Name},
		})
	}
	items, n, more := page(r, all)
	return bitbucketPage(r, items, n, more), nil, 0
}

// bbqlText is the text of a `name ~ "…"` query.
func bbqlText(r *http.Request) string {
	q := r.URL.Query().Get("q")
	if _, v, ok := strings.Cut(q, "~"); ok {
		return strings.Trim(strings.TrimSpace(v), `"`)
	}
	return ""
}

func (s *Stub) bitbucketRepos(r *http.Request, _ User) (any, http.Header, int) {
	t, ok := s.tenant(func(t Tenant) bool { return t.Name == r.PathValue("ws") })
	if !ok {
		return map[string]any{"type": "error"}, nil, http.StatusNotFound
	}
	q := bbqlText(r)
	var all []map[string]any
	for _, x := range t.Repos {
		if contains(x.Name, q) {
			all = append(all, map[string]any{
				"type": "repository", "uuid": uuidOf(x.ID), "full_name": t.Name + "/" + x.Name, "slug": x.Name,
				"is_private": true, "mainbranch": map[string]string{"type": "branch", "name": "main"},
			})
		}
	}
	items, n, more := page(r, all)
	return bitbucketPage(r, items, n, more), nil, 0
}

func (s *Stub) bitbucketBranches(r *http.Request, _ User) (any, http.Header, int) {
	_, x, ok := s.repo(r.PathValue("ws"), r.PathValue("repo"))
	if !ok {
		return map[string]any{"type": "error"}, nil, http.StatusNotFound
	}
	q := bbqlText(r)
	var all []map[string]any
	for _, b := range x.Branches {
		if contains(b.Name, q) {
			all = append(all, map[string]any{"type": "branch", "name": b.Name, "target": map[string]string{"hash": "0f3c"}})
		}
	}
	items, n, more := page(r, all)
	return bitbucketPage(r, items, n, more), nil, 0
}

// Forgejo

func (s *Stub) forgejoOrgs(r *http.Request, _ User) (any, http.Header, int) {
	var all []map[string]any
	for _, t := range s.corpus {
		if t.Kind != "User" {
			all = append(all, map[string]any{"id": json.Number(t.ID), "username": t.Name, "full_name": ""})
		}
	}
	items, n, more := page(r, all)
	var h http.Header
	if more {
		h = link(r, n+1)
	}
	return items, h, 0
}

func (s *Stub) forgejoRepos(r *http.Request, _ User) (any, http.Header, int) {
	uid := r.URL.Query().Get("uid")
	t, ok := s.tenant(func(t Tenant) bool { return t.ID == uid })
	if !ok {
		return map[string]any{"ok": true, "data": []any{}}, nil, 0
	}
	q := r.URL.Query().Get("q")
	var all []map[string]any
	for _, x := range t.Repos {
		if contains(x.Name, q) {
			all = append(all, map[string]any{"id": json.Number(x.ID), "full_name": t.Name + "/" + x.Name, "private": false, "default_branch": "main"})
		}
	}
	items, n, more := page(r, all)
	var h http.Header
	if more {
		h = link(r, n+1)
	}
	return map[string]any{"ok": true, "data": items}, h, 0
}

func (s *Stub) forgejoBranches(r *http.Request, _ User) (any, http.Header, int) {
	_, x, ok := s.repo(r.PathValue("owner"), r.PathValue("repo"))
	if !ok {
		return map[string]string{"message": "not found"}, nil, http.StatusNotFound
	}
	items, n, more := page(r, x.Branches)
	out := []map[string]any{}
	for _, b := range items {
		out = append(out, map[string]any{"name": b.Name, "protected": b.Protected})
	}
	var h http.Header
	if more {
		h = link(r, n+1)
	}
	return out, h, 0
}
