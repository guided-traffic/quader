package browse

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
)

// GitHub through the GitHub App's user access token (R-CI-037). Such a token reaches only what the app is installed on and the
// user can see, so the tenants are the app's installations the user can reach and the repositories those of an installation:
//
//   - GET /user/installations: https://docs.github.com/en/rest/apps/installations#list-app-installations-accessible-to-the-user-access-token
//   - GET /user/installations/{installation_id}/repositories: the same page, "List repositories accessible to the user access token"
//   - GET /search/repositories?q=<text> in:name user:<owner>: https://docs.github.com/en/rest/search/search#search-repositories
//   - GET /repos/{owner}/{repo}/branches: https://docs.github.com/en/rest/branches/branches#list-branches
//   - GET /repos/{owner}/{repo}/environments: https://docs.github.com/en/rest/deployments/environments#list-environments
//
// Pagination: page and per_page, the next page in the Link header.
type github struct{}

type githubAccount struct {
	ID    json.Number `json:"id"`
	Login string      `json:"login"`
	Type  string      `json:"type"`
}

type githubRepo struct {
	ID            json.Number `json:"id"`
	FullName      string      `json:"full_name"`
	Private       bool        `json:"private"`
	DefaultBranch string      `json:"default_branch"`
}

func (r githubRepo) item() Repository {
	return Repository{ID: r.ID.String(), Path: r.FullName, Key: r.FullName, Private: r.Private, DefaultBranch: r.DefaultBranch}
}

// The tenant's key is "<installation ID>:<owner login>": its repositories are listed by the installation and searched by the owner.
func (github) Tenants(ctx context.Context, c Call, q Query) (Page[Tenant], error) {
	if err := q.check(); err != nil {
		return Page[Tenant]{}, err
	}
	var body struct {
		Installations []struct {
			ID      json.Number   `json:"id"`
			Account githubAccount `json:"account"`
		} `json:"installations"`
	}
	h, err := get(ctx, c, "the installations of the app", "/user/installations", url.Values{"per_page": {"100"}, "page": {pageParam(q)}}, &body)
	if err != nil {
		return Page[Tenant]{}, err
	}
	out := Page[Tenant]{Items: []Tenant{}, Next: linkNext(h, "page")}
	for _, in := range body.Installations {
		if !matches(in.Account.Login, q.Search) {
			continue
		}
		out.Items = append(out.Items, Tenant{
			ID: in.Account.ID.String(), Name: in.Account.Login, Kind: strings.ToLower(in.Account.Type), Key: in.ID.String() + ":" + in.Account.Login,
		})
	}
	return out, nil
}

func (github) Repositories(ctx context.Context, c Call, tenant string, q Query) (Page[Repository], error) {
	installation, owner, ok := strings.Cut(tenant, ":")
	if _, err := strconv.ParseUint(installation, 10, 64); err != nil || !ok || owner == "" || strings.ContainsAny(owner, " /") {
		return Page[Repository]{}, BadQuery{ParamTenant}
	}
	if err := q.check(); err != nil {
		return Page[Repository]{}, err
	}
	page := url.Values{"per_page": {"30"}, "page": {pageParam(q)}}
	var repos []githubRepo
	var next string
	if q.Search == "" {
		var body struct {
			Repositories []githubRepo `json:"repositories"`
		}
		h, err := get(ctx, c, "the repositories of "+owner, "/user/installations/"+installation+"/repositories", page, &body)
		if err != nil {
			return Page[Repository]{}, err
		}
		repos, next = body.Repositories, linkNext(h, "page")
	} else {
		var body struct {
			Items []githubRepo `json:"items"`
		}
		page.Set("q", q.Search+" in:name user:"+owner)
		h, err := get(ctx, c, "the repositories of "+owner, "/search/repositories", page, &body)
		if err != nil {
			return Page[Repository]{}, err
		}
		repos, next = body.Items, linkNext(h, "page")
	}
	out := Page[Repository]{Items: make([]Repository, 0, len(repos)), Next: next}
	for _, r := range repos {
		out.Items = append(out.Items, r.item())
	}
	return out, nil
}

// The branch list is not searchable at GitHub: a page of 100 is filtered here, and the next page goes on.
func (github) Branches(ctx context.Context, c Call, repository string, q Query) (Page[Branch], error) {
	path, err := ownerName(repository)
	if err == nil {
		err = q.check()
	}
	if err != nil {
		return Page[Branch]{}, err
	}
	var body []struct {
		Name      string `json:"name"`
		Protected bool   `json:"protected"`
	}
	h, err := get(ctx, c, "the branches of "+repository, "/repos/"+path+"/branches", url.Values{"per_page": {"100"}, "page": {pageParam(q)}}, &body)
	if err != nil {
		return Page[Branch]{}, err
	}
	out := Page[Branch]{Items: []Branch{}, Next: linkNext(h, "page")}
	for _, b := range body {
		if matches(b.Name, q.Search) {
			out.Items = append(out.Items, Branch{Name: b.Name, Protected: ptr(b.Protected)})
		}
	}
	return out, nil
}

func (github) Environments(ctx context.Context, c Call, repository string, q Query) (Page[Environment], error) {
	path, err := ownerName(repository)
	if err == nil {
		err = q.check()
	}
	if err != nil {
		return Page[Environment]{}, err
	}
	var body struct {
		Environments []struct {
			Name string `json:"name"`
		} `json:"environments"`
	}
	h, err := get(ctx, c, "the environments of "+repository, "/repos/"+path+"/environments", url.Values{"per_page": {"100"}, "page": {pageParam(q)}}, &body)
	if err != nil {
		return Page[Environment]{}, err
	}
	out := Page[Environment]{Items: []Environment{}, Next: linkNext(h, "page")}
	for _, e := range body.Environments {
		if matches(e.Name, q.Search) {
			out.Items = append(out.Items, Environment{Name: e.Name})
		}
	}
	return out, nil
}
