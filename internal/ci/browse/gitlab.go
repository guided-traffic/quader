package browse

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
)

// GitLab through the user's OAuth token with read_api (R-CI-037). The tenants are the namespaces the user can see, subgroups
// included and each by its own ID, because a job's namespace_id names its project's immediate namespace (H-27):
//
//   - GET /namespaces?search=: https://docs.gitlab.com/api/namespaces/#list-all-namespaces
//   - GET /groups/{id}/projects and GET /users/{username}/projects: https://docs.gitlab.com/api/groups/#list-projects and
//     https://docs.gitlab.com/api/projects/#list-a-users-projects
//   - GET /projects/{id}/repository/branches?search=: https://docs.gitlab.com/api/branches/#list-repository-branches
//   - GET /projects/{id}/environments: https://docs.gitlab.com/api/environments/#list-environments (its search takes three
//     characters at least, so a shorter text filters the page here)
//
// Pagination: page and per_page, the next page in X-Next-Page.
type gitlab struct{}

func gitlabNext(h interface{ Get(string) string }) string { return safeCursor(h.Get("X-Next-Page")) }

// The tenant's key is "group:<id>" or "user:<path>": a group's projects are listed by its ID, a user's by the username.
func (gitlab) Tenants(ctx context.Context, c Call, q Query) (Page[Tenant], error) {
	if err := q.check(); err != nil {
		return Page[Tenant]{}, err
	}
	query := url.Values{"per_page": {"20"}, "page": {pageParam(q)}}
	if q.Search != "" {
		query.Set("search", q.Search)
	}
	var body []struct {
		ID       json.Number `json:"id"`
		FullPath string      `json:"full_path"`
		Kind     string      `json:"kind"`
	}
	h, err := get(ctx, c, "the groups", "/namespaces", query, &body)
	if err != nil {
		return Page[Tenant]{}, err
	}
	out := Page[Tenant]{Items: make([]Tenant, 0, len(body)), Next: gitlabNext(h)}
	for _, n := range body {
		key := "group:" + n.ID.String()
		if n.Kind == "user" {
			key = "user:" + n.FullPath
		}
		out.Items = append(out.Items, Tenant{ID: n.ID.String(), Name: n.FullPath, Kind: n.Kind, Key: key})
	}
	return out, nil
}

func (gitlab) Repositories(ctx context.Context, c Call, tenant string, q Query) (Page[Repository], error) {
	kind, ref, _ := strings.Cut(tenant, ":")
	var path string
	switch {
	case kind == "group" && isNumber(ref):
		path = "/groups/" + ref + "/projects"
	case kind == "user" && ref != "" && !strings.ContainsAny(ref, "/ ") && ref != "." && ref != "..":
		path = "/users/" + url.PathEscape(ref) + "/projects"
	default:
		return Page[Repository]{}, BadQuery{ParamTenant}
	}
	if err := q.check(); err != nil {
		return Page[Repository]{}, err
	}
	query := url.Values{"per_page": {"20"}, "page": {pageParam(q)}, "order_by": {"path"}, "sort": {"asc"}, "simple": {"true"}, "archived": {"false"}}
	if q.Search != "" {
		query.Set("search", q.Search)
	}
	var body []struct {
		ID                json.Number `json:"id"`
		PathWithNamespace string      `json:"path_with_namespace"`
		Visibility        string      `json:"visibility"`
		DefaultBranch     string      `json:"default_branch"`
	}
	h, err := get(ctx, c, "the projects of "+ref, path, query, &body)
	if err != nil {
		return Page[Repository]{}, err
	}
	out := Page[Repository]{Items: make([]Repository, 0, len(body)), Next: gitlabNext(h)}
	for _, p := range body {
		out.Items = append(out.Items, Repository{
			ID: p.ID.String(), Path: p.PathWithNamespace, Key: p.ID.String(), Private: p.Visibility != "public", DefaultBranch: p.DefaultBranch,
		})
	}
	return out, nil
}

func (gitlab) Branches(ctx context.Context, c Call, repository string, q Query) (Page[Branch], error) {
	if !isNumber(repository) {
		return Page[Branch]{}, BadQuery{ParamRepository}
	}
	if err := q.check(); err != nil {
		return Page[Branch]{}, err
	}
	query := url.Values{"per_page": {"20"}, "page": {pageParam(q)}}
	if q.Search != "" {
		query.Set("search", q.Search)
	}
	var body []struct {
		Name      string `json:"name"`
		Protected bool   `json:"protected"`
	}
	h, err := get(ctx, c, "the branches of project "+repository, "/projects/"+repository+"/repository/branches", query, &body)
	if err != nil {
		return Page[Branch]{}, err
	}
	out := Page[Branch]{Items: make([]Branch, 0, len(body)), Next: gitlabNext(h)}
	for _, b := range body {
		out.Items = append(out.Items, Branch{Name: b.Name, Protected: ptr(b.Protected)})
	}
	return out, nil
}

func (gitlab) Environments(ctx context.Context, c Call, repository string, q Query) (Page[Environment], error) {
	if !isNumber(repository) {
		return Page[Environment]{}, BadQuery{ParamRepository}
	}
	if err := q.check(); err != nil {
		return Page[Environment]{}, err
	}
	query := url.Values{"per_page": {"20"}, "page": {pageParam(q)}}
	if len([]rune(q.Search)) >= 3 {
		query.Set("search", q.Search)
	}
	var body []struct {
		Name string `json:"name"`
	}
	h, err := get(ctx, c, "the environments of project "+repository, "/projects/"+repository+"/environments", query, &body)
	if err != nil {
		return Page[Environment]{}, err
	}
	out := Page[Environment]{Items: []Environment{}, Next: gitlabNext(h)}
	for _, e := range body {
		if matches(e.Name, q.Search) {
			out.Items = append(out.Items, Environment{Name: e.Name})
		}
	}
	return out, nil
}

func isNumber(s string) bool {
	_, err := strconv.ParseUint(s, 10, 64)
	return err == nil
}
