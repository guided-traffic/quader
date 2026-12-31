package ansible

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/galaxydoc"
	"github.com/guided-traffic/quader/internal/formats/searchguard"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
)

// `ansible-galaxy role search` through a remote repository (R-ANS-056): the client's query passes through to the upstream's
// `v1/search/roles/`, as the engine passes every Volatile request (R-ARCH-013 step 6): through the repository's client under its
// egress rules, credential policy, fetch slots and circuit, kept for a short time per replica and never stored. Only the parameters the
// client sends pass, each bounded; the answer keeps the roles the caller may see, each with its addresses on the repository's routes.

// roleSearchPath is the repository path of the pass-through, the key the engine keeps an answer under with its parameters.
const roleSearchPath = dirRoles + "/search"

// noRoles is an upstream's answer to a search that finds no role.
const noRoles = `{"count":0,"next":null,"next_link":null,"previous":null,"previous_link":null,"results":[]}`

// roleSearchTTL is how long a replica keeps an upstream's answer to one search.
const roleSearchTTL = time.Minute

// The bounds of a search (R-ANS-056): a word of the query, the page and its size. ansible-galaxy asks for page_size 1000.
const (
	maxRoleSearchText = 128
	maxRoleSearchPage = 1000
	maxRoleSearchSize = 1000
)

// roleSearchWords are the parameters of `v1/search/roles/` that ansible-galaxy sends (api.py, search_roles): the text, the tags, the
// platforms and the author; anything else is dropped.
func roleSearchWords() []string {
	return []string{"autocomplete", "tags_autocomplete", "platforms_autocomplete", "username_autocomplete"}
}

// roleSearchParams reads the client's query: the words that pass, each at most maxRoleSearchText characters of printable text, and the
// page and its size as numbers in their bounds. A value outside them is 400 in the v1 shape.
func roleSearchParams(q url.Values) (url.Values, error) {
	out := url.Values{}
	for _, k := range roleSearchWords() {
		v := strings.TrimSpace(q.Get(k))
		if v == "" {
			continue
		}
		if utf8.RuneCountInString(v) > maxRoleSearchText || !utf8.ValidString(v) || strings.ContainsFunc(v, isControl) {
			return nil, errs.E(errs.Invalid, errs.CodeAnsibleInvalidRequest,
				k+" is at most "+strconv.Itoa(maxRoleSearchText)+" characters of text.")
		}
		out.Set(k, v)
	}
	for k, bound := range map[string]int{"page": maxRoleSearchPage, "page_size": maxRoleSearchSize} {
		s := q.Get(k)
		if s == "" {
			continue
		}
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > bound {
			return nil, errs.E(errs.Invalid, errs.CodeAnsibleInvalidRequest, k+" is a number from 1 to "+strconv.Itoa(bound)+".")
		}
		out.Set(k, strconv.Itoa(n))
	}
	return out, nil
}

// UpstreamQuery maps the pass-through of a role search to the upstream request: the v1 API the API root announced, search/roles/, with
// the parameters the format cleaned (R-ANS-056). The address is built from the repository's URL and the announced prefix only.
func (remoteAdapter) UpstreamQuery(ctx context.Context, rc formats.RemoteContext, q formats.Query) (*http.Request, error) {
	if q.Path.Path != roleSearchPath {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The Ansible remote passes the role search through and nothing else.")
	}
	d, err := discoveryOf(rc)
	if err != nil {
		return nil, err
	}
	if d.v1 == "" {
		return nil, missing()
	}
	base := *rc.Upstream
	base.User, base.Fragment, base.RawFragment, base.RawQuery = nil, "", "", ""
	if !strings.HasSuffix(base.Path, "/") {
		base.Path += "/"
	}
	u, err := url.Parse(base.String() + d.v1 + "search/roles/")
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The upstream address does not build.", errs.WithCause(err))
	}
	u.RawQuery = q.Params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	req.Header.Set("Accept", "application/json")
	return req, nil
}

// roleSearchKept reports whether the search guard keeps a role search from the member's upstream (R-CUR-002): a word of what the client
// typed is a name the configuration in effect for the request keeps away from the member.
func roleSearchKept(ctx context.Context, rq *formats.Request, member formats.RepoRef, params url.Values) (bool, error) {
	var typed []string
	for _, k := range roleSearchWords() {
		typed = append(typed, params.Get(k))
	}
	return searchguard.KeepsAway(ctx, rq, member, searchguard.Words(strings.Join(typed, " "), nameRune, "._"))
}

// roleName is the name a role's lookup tells the upstream, as a rule or a claim could name it: <owner>.<name> in lower case, with "_" for a
// "-", which no collection's name holds.
func roleName(owner, name string) string {
	return strings.ReplaceAll(strings.ToLower(owner+"."+name), "-", "_")
}

// roleLookupKept reports whether a role lookup is kept from the remote's upstream (R-CUR-002): its name is one a rule blocks or a claim
// protects, or, in mode onlyAllowed, neither a name a rule allows nor that of a role one allows (Q-ANS-1360, Q-ANS-30180). The rules name a
// role by the upstream's number (Q-ANS-36): where a pattern allows roles, any name may be one's, and the lookup is sent (H-5070).
func roleLookupKept(ctx context.Context, rq *formats.Request, owner, name string) (bool, error) {
	folded, set := roleName(owner, name), formats.Delivery(rq)
	if set.Package(folded).Reason == rc.ReasonBlocked || set.Package(strings.ToLower(owner+"."+name)).Reason == rc.ReasonBlocked {
		return true, nil
	}
	if away, err := roleNameKept(ctx, rq, rq.RepoRef(), folded); err != nil || away {
		return away, err
	}
	if set.Package(folded).Delivered {
		return false, nil
	}
	ids, every := allowedRoles(rq, set)
	if every {
		return false, nil
	}
	allowed, err := namesAllowedRole(ctx, rq, ids, folded)
	return !allowed, err
}

// roleNameKept reports whether a claim or a pin rule in effect for the request keeps a role's name (roleName) away from the member.
func roleNameKept(ctx context.Context, rq *formats.Request, member formats.RepoRef, folded string) (bool, error) {
	return searchguard.KeepsName(ctx, rq, member, (&Format{}).Classify(formats.Path{Path: RoleLookupDocument}), folded)
}

// remoteRoleSearch answers `ansible-galaxy role search` (R-ANS-056): the upstream's answer with the roles the caller may see, and none for
// a search kept from the upstream (roleSearchKept), as a role search is not kept.
func (f *Format) remoteRoleSearch(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	params, err := roleSearchParams(rq.URL.Query())
	if err != nil {
		return err
	}
	rq, narrow, err := namesRead(ctx, rq, roleSearchPath)
	if err != nil {
		return err
	}
	if err := requireV1(ctx, rq); err != nil {
		return err
	}
	away, err := roleSearchKept(ctx, rq, rq.RepoRef(), params)
	if err != nil {
		return err
	}
	res := &formats.QueryResult{Body: []byte(noRoles)}
	if !away {
		res, err = rq.Host.Remote().Query(ctx, rq, formats.Query{Path: formats.Path{Path: roleSearchPath}, Params: params, TTL: roleSearchTTL})
	}
	if errors.Is(err, formats.ErrOffline) {
		return errs.E(errs.Unavailable, errs.CodeUnavailable,
			"The repository may not ask its upstream now, and a role search is not kept: search again when it may.")
	}
	if err != nil {
		return err
	}
	keep, err := f.roleSearchKeep(ctx, rq)
	if err != nil {
		return err
	}
	body, err := renderRoleSearch(res.Body, rq.Host.Links(rq).Registry(servingName(rq)), params, keep, narrow)
	if err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", "application/json")
	h.Set("Cache-Control", "private, no-store")
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	_, err = w.Write(body)
	return err
}

// roleSearchKeep decides a role of a search or a lookup by its role's package (Q-ANS-36): the repository's include and exclude patterns,
// its delivery rules (a role they refuse whole is not listed, as a role install of it is refused), and the caller's read of the package.
func (f *Format) roleSearchKeep(ctx context.Context, rq *formats.Request) (func(pkg string) bool, error) {
	scope, err := rq.Host.Resolver().ReadScope(ctx, rq, []qname.Repo{rq.Repo.Name})
	if err != nil {
		return nil, err
	}
	set := formats.Delivery(rq)
	return func(pkg string) bool {
		if !rq.Repo.Admits(pkg, false) || !set.Package(pkg).Delivered {
			return false
		}
		switch scope.Shape(rq.Repo.Name) {
		case formats.ReadAll:
			return true
		case formats.ReadRows:
			return scope.MayRead(rq.Repo.Name, pkg, "")
		}
		return false
	}, nil
}

// renderRoleSearch renders the upstream's answer for the repository whose URL is repo: the roles keep decides on, each with its own
// addresses on the repository's routes and without a download_url or a GitHub repository, the count less the roles left out of this
// page, and the links of the page on the repository's search with the parameters that passed (R-ANS-056). Every other member passes
// unchanged. For a narrow caller, whose read depends on the role, the page counts only what it lists (ownPage).
func renderRoleSearch(doc []byte, repo string, params url.Values, keep func(pkg string) bool, narrow bool) ([]byte, error) {
	var page map[string]json.RawMessage
	if err := galaxydoc.Decode(doc, "a role search", &page); err != nil {
		return nil, err
	}
	if page == nil {
		return nil, invalidDocument("a role search", "it is not a JSON object")
	}
	var results []map[string]json.RawMessage
	if raw, ok := page["results"]; ok {
		if err := json.Unmarshal(raw, &results); err != nil {
			return nil, invalidDocument("a role search", "results is not a list of objects")
		}
	}
	kept := results[:0]
	for _, r := range results {
		var id int64
		if json.Unmarshal(r["id"], &id) != nil || id < 1 || !roleNumber(strconv.FormatInt(id, 10)) {
			continue
		}
		sid := strconv.FormatInt(id, 10)
		if !keep(RolePackage(sid)) {
			continue
		}
		// A client is never sent to download from an address the repository did not write (R-ANS-020): a hit names none.
		delete(r, "download_url")
		withoutGitHubRepository(r)
		r["url"] = rawString(repo + "v1/roles/" + sid + "/")
		if raw, ok := r["related"]; ok {
			var rel map[string]string
			if json.Unmarshal(raw, &rel) == nil {
				for k := range rel {
					rel[k] = repo + "v1/roles/" + sid + "/" + k + "/"
				}
				r["related"], _ = json.Marshal(rel) //nolint:errcheck // a map of strings
			}
		}
		kept = append(kept, r)
	}
	keptCount(page, len(results), len(kept))
	if narrow {
		ownPage(page, len(kept))
	}
	extra := url.Values{}
	for k, v := range params {
		if k != "page" && k != "page_size" {
			extra[k] = v
		}
	}
	size := roleSearchDefaultSize
	if n, err := strconv.Atoi(params.Get("page_size")); err == nil {
		size = n
	}
	return renderRolePage(page, kept, repo, "v1/search/roles/", extra, size)
}

// keptCount lowers a page's count by the roles left out of it, to 0 when none is kept.
func keptCount(page map[string]json.RawMessage, results, kept int) {
	var count int
	if json.Unmarshal(page["count"], &count) != nil {
		return
	}
	count = max(count-(results-kept), kept)
	if kept == 0 {
		// ansible-galaxy lists the hits of a count above zero and fails on an empty page (max of no names): a page left empty says none.
		count = 0
	}
	page["count"] = json.RawMessage(strconv.Itoa(count))
}

// ownPage makes a page of roles count only the roles it lists, for a caller whose read depends on the role (Q-ANS-168): the count is
// theirs, the page is the last one, and no link leads to another page, so that neither tells how many roles the caller may not read the
// upstream holds. A page asked for by its number is answered so as well.
func ownPage(page map[string]json.RawMessage, kept int) {
	page["count"] = json.RawMessage(strconv.Itoa(kept))
	if cur, ok := page["cur_page"]; ok {
		if _, ok := page["num_pages"]; ok {
			page["num_pages"] = cur
		}
	}
	for _, k := range []string{"next", "next_link"} {
		if _, ok := page[k]; ok {
			page[k] = json.RawMessage("null")
		}
	}
}

// roleSearchDefaultSize is the page size a link names when the client asked for none (the public Galaxy's default).
const roleSearchDefaultSize = 10
