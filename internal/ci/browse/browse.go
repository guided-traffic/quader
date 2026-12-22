// Package browse reads tenants, repositories, branches and environments at a CI provider with a user's connected account, for the
// mapping editor's picker (ci-federation.md R-CI-038, api-and-ui.md R-UI-281). It only reads, one page of the provider per request
// and never a whole list, through the account's HTTP client (the outbound factory with the connection's CA bundle and proxy,
// internal/ci/account.Clients). Each kind is one file: the calls it makes, the shapes it reads (the providers' documented REST
// shapes, trimmed to the fields read here; testdata holds them as recorded fixtures) and its pagination: GitHub's and Forgejo's
// Link header, GitLab's X-Next-Page, Bitbucket's next.
package browse

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Tenant is a group, an organization, a user or a workspace: what a job's tenant claim names.
type Tenant struct {
	// ID is the immutable ID as the job's token carries it (GitLab's namespace_id, GitHub's repository_owner_id, Bitbucket's
	// workspaceUuid with braces).
	ID string `json:"id"`
	// Name is its path or login.
	Name string `json:"name"`
	// Kind is organization, user, group or workspace.
	Kind string `json:"kind"`
	// Key is what the repositories of the tenant are listed by, opaque to the caller.
	Key string `json:"key"`
}

// Repository is a repository (a GitLab project).
type Repository struct {
	// ID is the immutable ID as the job's token carries it.
	ID   string `json:"id"`
	Path string `json:"path"`
	// Key is what its branches and environments are listed by, opaque to the caller.
	Key           string `json:"key"`
	Private       bool   `json:"private"`
	DefaultBranch string `json:"defaultBranch,omitempty"`
}

// Branch is a branch; Protected is nil where the provider's list does not say (Bitbucket).
type Branch struct {
	Name      string `json:"name"`
	Protected *bool  `json:"protected"`
}

// Environment is a deployment environment of a repository.
type Environment struct {
	Name string `json:"name"`
}

// Page is one page of a list and the cursor of the next, "" on the last.
type Page[T any] struct {
	Items []T
	Next  string
}

// Call is what a request to the provider needs: the account's client, the connection's API address and the Authorization header.
type Call struct {
	Client        *http.Client
	API           string
	Authorization string
}

// Query narrows a list: the text typed (Search), the page (Cursor, from the previous page's Next), and for the tenants the one
// tenant a per-tenant issuer allows (Only: Bitbucket's workspace slug).
type Query struct {
	Search, Cursor, Only string
}

// MaxSearch bounds the typed text a query sends to the provider.
const MaxSearch = 100

var cursorPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// BadQuery is a query with a cursor or a key that no page of this package handed out, or a search text over MaxSearch: Param names the
// parameter of the browse operation that is refused.
type BadQuery struct{ Param string }

// The parameters a BadQuery names.
const (
	ParamSearch     = "q"
	ParamCursor     = "cursor"
	ParamOnly       = "only"
	ParamTenant     = "tenant"
	ParamRepository = "repository"
)

func (e BadQuery) Error() string { return "browse: the " + e.Param + " is not one this list takes" }

func (q Query) check() error {
	switch {
	case q.Cursor != "" && !cursorPattern.MatchString(q.Cursor):
		return BadQuery{ParamCursor}
	case len(q.Search) > MaxSearch || strings.ContainsAny(q.Search, "\x00\r\n"):
		return BadQuery{ParamSearch}
	case strings.ContainsAny(q.Only, "\x00\r\n"):
		return BadQuery{ParamOnly}
	}
	return nil
}

// Lister is the four lists of one provider kind.
type Lister interface {
	Tenants(ctx context.Context, c Call, q Query) (Page[Tenant], error)
	Repositories(ctx context.Context, c Call, tenant string, q Query) (Page[Repository], error)
	Branches(ctx context.Context, c Call, repository string, q Query) (Page[Branch], error)
	Environments(ctx context.Context, c Call, repository string, q Query) (Page[Environment], error)
}

// For returns the lists of a provider connection kind (config.CIProvider*), false for another.
func For(kind string) (Lister, bool) {
	switch kind {
	case "github":
		return github{}, true
	case "gitlab":
		return gitlab{}, true
	case "bitbucket":
		return bitbucket{}, true
	case "forgejo":
		return forgejo{}, true
	}
	return nil, false
}

// Failure classifies a provider's refusal.
type Failure int

// The failures the picker says in full (R-UI-281).
const (
	// Failed: no answer, or an error status the picker does not tell apart.
	Failed Failure = iota
	// Expired: 401, the access is no longer accepted; the user connects again.
	Expired
	// SSORequired: GitHub's 403 with X-GitHub-SSO: the app is not authorized for the organization's SAML single sign-on.
	SSORequired
	// RateLimited: 429, or 403 with no request left.
	RateLimited
	// NotFound: 404, gone or not visible to the account.
	NotFound
)

// Error is a call to the provider that did not answer with a page. Its text carries no token and no answer body.
type Error struct {
	Failure Failure
	// Call names the request ("the repositories of acme"); Status is the provider's, 0 when none came.
	Call   string
	Status int
	// RetryAt is the provider's time to try again (RateLimited), zero when it named none.
	RetryAt time.Time
	// SSOURL is the provider's page that authorizes the app for the organization (SSORequired), "" when it named none.
	SSOURL string
	Err    error
}

func (e *Error) Error() string {
	switch {
	case e.Status != 0:
		return fmt.Sprintf("the provider answered %s with %d", e.Call, e.Status)
	case e.Err != nil:
		return fmt.Sprintf("the request of %s failed: %v", e.Call, e.Err)
	}
	return "the request of " + e.Call + " failed"
}

func (e *Error) Unwrap() error { return e.Err }

// maxPage bounds an answer the package reads: a page of 30 GitHub repositories is about 200 KiB.
const maxPage = 2 << 20

// get calls GET <api><path>?<query> and decodes the answer into out; it returns the answer's headers for the pagination.
func get(ctx context.Context, c Call, call, path string, query url.Values, out any) (http.Header, error) {
	u := strings.TrimSuffix(c.API, "/") + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, &Error{Call: call, Err: err}
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", c.Authorization)
	resp, err := c.Client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, &Error{Call: call, Err: errors.Unwrap(err)}
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxPage))
		return nil, classify(call, resp.StatusCode, resp.Header, time.Now())
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxPage)).Decode(out); err != nil {
		return nil, &Error{Call: call, Err: errors.New("the answer is not the JSON the provider documents")}
	}
	return resp.Header, nil
}

// classify reads a refusal's status and headers.
func classify(call string, status int, h http.Header, now time.Time) *Error {
	e := &Error{Call: call, Status: status}
	switch {
	case status == http.StatusUnauthorized:
		e.Failure = Expired
	case status == http.StatusForbidden && h.Get("X-GitHub-SSO") != "":
		e.Failure = SSORequired
		if _, u, ok := strings.Cut(h.Get("X-GitHub-SSO"), "url="); ok {
			e.SSOURL = strings.TrimSpace(u)
		}
	case status == http.StatusTooManyRequests, status == http.StatusForbidden && h.Get("X-RateLimit-Remaining") == "0":
		e.Failure = RateLimited
		e.RetryAt = retryAt(h, now)
	case status == http.StatusNotFound:
		e.Failure = NotFound
	}
	return e
}

// retryAt is the time a rate-limited request may be sent again: Retry-After in seconds, else the reset time GitHub
// (X-RateLimit-Reset) and GitLab (RateLimit-Reset) send as Unix seconds; zero when none is there.
func retryAt(h http.Header, now time.Time) time.Time {
	if s, err := strconv.Atoi(strings.TrimSpace(h.Get("Retry-After"))); err == nil && s >= 0 {
		return now.Add(time.Duration(s) * time.Second).Truncate(time.Second)
	}
	for _, name := range []string{"X-RateLimit-Reset", "RateLimit-Reset"} {
		if s, err := strconv.ParseInt(strings.TrimSpace(h.Get(name)), 10, 64); err == nil && s > 0 {
			return time.Unix(s, 0).UTC()
		}
	}
	return time.Time{}
}

// linkNext is the page parameter of the Link header's rel="next" (GitHub, Forgejo), "" on the last page.
func linkNext(h http.Header, param string) string {
	for _, part := range strings.Split(h.Get("Link"), ",") {
		target, rel, ok := strings.Cut(part, ";")
		if !ok || !strings.Contains(rel, `rel="next"`) {
			continue
		}
		u, err := url.Parse(strings.Trim(strings.TrimSpace(target), "<>"))
		if err != nil {
			return ""
		}
		return safeCursor(u.Query().Get(param))
	}
	return ""
}

// nextOfURL is the page parameter of a next URL in an answer's body (Bitbucket), "" for none.
func nextOfURL(next, param string) string {
	if next == "" {
		return ""
	}
	u, err := url.Parse(next)
	if err != nil {
		return ""
	}
	return safeCursor(u.Query().Get(param))
}

// safeCursor keeps a provider's page value only when the next query takes it back: the provider's URL itself is never followed.
func safeCursor(v string) string {
	if cursorPattern.MatchString(v) {
		return v
	}
	return ""
}

// pageParam is the page a query asks for: its cursor, or the first.
func pageParam(q Query) string {
	if q.Cursor == "" {
		return "1"
	}
	return q.Cursor
}

// matches reports whether a name holds the search text, ignoring case: the filter of a list the provider cannot search.
func matches(name, search string) bool {
	return search == "" || strings.Contains(strings.ToLower(name), strings.ToLower(search))
}

// segs escapes a key that holds a slash (owner/name) part by part.
func segs(v string) string {
	parts := strings.Split(v, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return strings.Join(parts, "/")
}

// ownerName checks an owner/name key: exactly two non-empty parts without dot segments.
func ownerName(key string) (string, error) {
	owner, name, ok := strings.Cut(key, "/")
	if !ok || owner == "" || name == "" || strings.Contains(name, "/") || owner == "." || owner == ".." || name == "." || name == ".." {
		return "", BadQuery{ParamRepository}
	}
	return segs(key), nil
}

func ptr[T any](v T) *T { return &v }
