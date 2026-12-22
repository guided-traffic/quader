package browse

import (
	"context"
	"encoding/json"
	"net/url"
)

// Forgejo and Codeberg through the token the user pasted (R-CI-037). The API is Gitea's:
//
//   - GET /user and GET /user/orgs: https://codeberg.org/api/swagger#/user/userGetCurrent and #/organization/orgListCurrentUserOrgs
//   - GET /repos/search?uid=&exclusive=true&q=: https://codeberg.org/api/swagger#/repository/repoSearch
//   - GET /repos/{owner}/{repo}/branches: https://codeberg.org/api/swagger#/repository/repoListBranches
//
// Its tokens carry no environment claim (R-CI-034), so its environments are never listed.
// Pagination: page and limit, the next page in the Link header.
type forgejo struct{}

type forgejoOwner struct {
	ID       json.Number `json:"id"`
	Username string      `json:"username"`
	Login    string      `json:"login"`
}

func (o forgejoOwner) name() string {
	if o.Username != "" {
		return o.Username
	}
	return o.Login
}

// The tenants are the user, on the first page, and the user's organizations; the key is the owner's ID, by which the repository
// search narrows to the owner.
func (forgejo) Tenants(ctx context.Context, c Call, q Query) (Page[Tenant], error) {
	if err := q.check(); err != nil {
		return Page[Tenant]{}, err
	}
	out := Page[Tenant]{Items: []Tenant{}}
	if q.Cursor == "" {
		var me forgejoOwner
		if _, err := get(ctx, c, "the signed-in user", "/user", nil, &me); err != nil {
			return Page[Tenant]{}, err
		}
		if matches(me.name(), q.Search) {
			out.Items = append(out.Items, Tenant{ID: me.ID.String(), Name: me.name(), Kind: "user", Key: me.ID.String()})
		}
	}
	var orgs []forgejoOwner
	h, err := get(ctx, c, "the organizations", "/user/orgs", url.Values{"limit": {"50"}, "page": {pageParam(q)}}, &orgs)
	if err != nil {
		return Page[Tenant]{}, err
	}
	out.Next = linkNext(h, "page")
	for _, o := range orgs {
		if matches(o.name(), q.Search) {
			out.Items = append(out.Items, Tenant{ID: o.ID.String(), Name: o.name(), Kind: "organization", Key: o.ID.String()})
		}
	}
	return out, nil
}

func (forgejo) Repositories(ctx context.Context, c Call, tenant string, q Query) (Page[Repository], error) {
	if !isNumber(tenant) {
		return Page[Repository]{}, BadQuery{ParamTenant}
	}
	if err := q.check(); err != nil {
		return Page[Repository]{}, err
	}
	query := url.Values{"uid": {tenant}, "exclusive": {"true"}, "limit": {"30"}, "page": {pageParam(q)}, "sort": {"alpha"}}
	if q.Search != "" {
		query.Set("q", q.Search)
	}
	var body struct {
		Data []struct {
			ID            json.Number `json:"id"`
			FullName      string      `json:"full_name"`
			Private       bool        `json:"private"`
			DefaultBranch string      `json:"default_branch"`
		} `json:"data"`
	}
	h, err := get(ctx, c, "the repositories", "/repos/search", query, &body)
	if err != nil {
		return Page[Repository]{}, err
	}
	out := Page[Repository]{Items: make([]Repository, 0, len(body.Data)), Next: linkNext(h, "page")}
	for _, r := range body.Data {
		out.Items = append(out.Items, Repository{ID: r.ID.String(), Path: r.FullName, Key: r.FullName, Private: r.Private, DefaultBranch: r.DefaultBranch})
	}
	return out, nil
}

// The branch list is not searchable: a page of 50 is filtered here, and the next page goes on.
func (forgejo) Branches(ctx context.Context, c Call, repository string, q Query) (Page[Branch], error) {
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
	h, err := get(ctx, c, "the branches of "+repository, "/repos/"+path+"/branches", url.Values{"limit": {"50"}, "page": {pageParam(q)}}, &body)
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

// Environments is never asked of Forgejo: its tokens carry no environment claim.
func (forgejo) Environments(context.Context, Call, string, Query) (Page[Environment], error) {
	return Page[Environment]{Items: []Environment{}}, nil
}
