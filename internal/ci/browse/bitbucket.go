package browse

import (
	"context"
	"net/url"
	"regexp"
	"strings"
)

// Bitbucket Cloud through the OAuth consumer's token (R-CI-037). An issuer of Bitbucket Pipelines is one workspace's, so the
// picker asks for that workspace alone (Query.Only):
//
//   - GET /workspaces/{workspace}: https://developer.atlassian.com/cloud/bitbucket/rest/api-group-workspaces/#api-workspaces-workspace-get
//   - GET /user/permissions/workspaces: https://developer.atlassian.com/cloud/bitbucket/rest/api-group-workspaces/#api-user-permissions-workspaces-get
//   - GET /repositories/{workspace}?q=name~"…": https://developer.atlassian.com/cloud/bitbucket/rest/api-group-repositories/#api-repositories-workspace-get
//   - GET /repositories/{workspace}/{repo_slug}/refs/branches: https://developer.atlassian.com/cloud/bitbucket/rest/api-group-refs/#api-repositories-workspace-repo-slug-refs-branches-get
//
// Its tokens carry no environment claim (R-CI-033), so its environments are never listed. Branch restrictions are a list of their
// own that no token claim reflects: a branch's protection is not said (D3: a write pins the branch, R-CI-032).
// Pagination: page and pagelen, the next page as the next URL in the body, of which only the page value is kept.
type bitbucket struct{}

var bitbucketSlug = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

type bitbucketWorkspace struct {
	UUID string `json:"uuid"`
	Slug string `json:"slug"`
}

// bbql quotes a typed text in a BBQL string literal.
func bbql(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// The tenant's key is the workspace's slug.
func (bitbucket) Tenants(ctx context.Context, c Call, q Query) (Page[Tenant], error) {
	if err := q.check(); err != nil {
		return Page[Tenant]{}, err
	}
	if q.Only != "" {
		if !bitbucketSlug.MatchString(q.Only) {
			return Page[Tenant]{}, BadQuery{ParamOnly}
		}
		var ws bitbucketWorkspace
		if _, err := get(ctx, c, "the workspace "+q.Only, "/workspaces/"+url.PathEscape(q.Only), nil, &ws); err != nil {
			return Page[Tenant]{}, err
		}
		out := Page[Tenant]{Items: []Tenant{}}
		if matches(ws.Slug, q.Search) {
			out.Items = append(out.Items, Tenant{ID: ws.UUID, Name: ws.Slug, Kind: "workspace", Key: ws.Slug})
		}
		return out, nil
	}
	query := url.Values{"pagelen": {"20"}, "page": {pageParam(q)}}
	if q.Search != "" {
		query.Set("q", "workspace.slug ~ "+bbql(q.Search))
	}
	var body struct {
		Values []struct {
			Workspace bitbucketWorkspace `json:"workspace"`
		} `json:"values"`
		Next string `json:"next"`
	}
	if _, err := get(ctx, c, "the workspaces", "/user/permissions/workspaces", query, &body); err != nil {
		return Page[Tenant]{}, err
	}
	out := Page[Tenant]{Items: make([]Tenant, 0, len(body.Values)), Next: nextOfURL(body.Next, "page")}
	for _, v := range body.Values {
		out.Items = append(out.Items, Tenant{ID: v.Workspace.UUID, Name: v.Workspace.Slug, Kind: "workspace", Key: v.Workspace.Slug})
	}
	return out, nil
}

func (bitbucket) Repositories(ctx context.Context, c Call, tenant string, q Query) (Page[Repository], error) {
	if !bitbucketSlug.MatchString(tenant) {
		return Page[Repository]{}, BadQuery{ParamTenant}
	}
	if err := q.check(); err != nil {
		return Page[Repository]{}, err
	}
	query := url.Values{"pagelen": {"20"}, "page": {pageParam(q)}, "sort": {"slug"}}
	if q.Search != "" {
		query.Set("q", "name ~ "+bbql(q.Search))
	}
	var body struct {
		Values []struct {
			UUID       string `json:"uuid"`
			FullName   string `json:"full_name"`
			IsPrivate  bool   `json:"is_private"`
			MainBranch *struct {
				Name string `json:"name"`
			} `json:"mainbranch"`
		} `json:"values"`
		Next string `json:"next"`
	}
	if _, err := get(ctx, c, "the repositories of "+tenant, "/repositories/"+url.PathEscape(tenant), query, &body); err != nil {
		return Page[Repository]{}, err
	}
	out := Page[Repository]{Items: make([]Repository, 0, len(body.Values)), Next: nextOfURL(body.Next, "page")}
	for _, r := range body.Values {
		item := Repository{ID: r.UUID, Path: r.FullName, Key: r.FullName, Private: r.IsPrivate}
		if r.MainBranch != nil {
			item.DefaultBranch = r.MainBranch.Name
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

func (bitbucket) Branches(ctx context.Context, c Call, repository string, q Query) (Page[Branch], error) {
	path, err := ownerName(repository)
	if err == nil {
		err = q.check()
	}
	if err != nil {
		return Page[Branch]{}, err
	}
	query := url.Values{"pagelen": {"30"}, "page": {pageParam(q)}, "sort": {"name"}}
	if q.Search != "" {
		query.Set("q", "name ~ "+bbql(q.Search))
	}
	var body struct {
		Values []struct {
			Name string `json:"name"`
		} `json:"values"`
		Next string `json:"next"`
	}
	if _, err := get(ctx, c, "the branches of "+repository, "/repositories/"+path+"/refs/branches", query, &body); err != nil {
		return Page[Branch]{}, err
	}
	out := Page[Branch]{Items: make([]Branch, 0, len(body.Values)), Next: nextOfURL(body.Next, "page")}
	for _, b := range body.Values {
		out.Items = append(out.Items, Branch{Name: b.Name})
	}
	return out, nil
}

// Environments is never asked of Bitbucket: its tokens carry no environment claim, so no pick could pin one.
func (bitbucket) Environments(context.Context, Call, string, Query) (Page[Environment], error) {
	return Page[Environment]{Items: []Environment{}}, nil
}
