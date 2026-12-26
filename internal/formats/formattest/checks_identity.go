package formattest

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/repository"
)

// CheckIdentity is check 37 (Q-ARCH-14990): an identity route, a client's own login, answers a caller without a credential from the
// address alone. The dispatcher looks nothing up for that caller and hands the handler the name and the format the path states. The check
// serves every identity route's content cases, or its examples, without a credential on the seeded repository with its whole record and
// at a name no repository has, and wants the same status, headers and body; where a JSON body holds values drawn per request, the same
// members. In process, bytes, microseconds.
const CheckIdentity Check = 37

// missingKey is the repository key check 37 asks for that names nothing.
const missingKey = "no-such-registry"

// identity is check 37.
func (r *run) identity() {
	var routes []formats.Route
	for _, rt := range r.f.Routes() {
		if rt.Identity {
			routes = append(routes, rt)
		}
	}
	if len(routes) == 0 {
		r.res.Skipped = "the format has no identity route"
		return
	}
	logins := kitLogins{starts: new(atomic.Int64)}
	for _, rt := range routes {
		for _, c := range r.identityCases(rt) {
			there := NewHost(r.f, r.loginOptions(c, "", logins))
			if !r.seeded(c, there) {
				continue // check 7 reports it
			}
			a, okA := r.serveLogin(there, c, there.Repo())
			b, okB := r.serveLogin(NewHost(r.f, r.loginOptions(c, missingKey, logins)), c, nil)
			if !okA || !okB {
				continue
			}
			if diff := loginDiff(a, b, there.Repo().Name.String()); diff != "" {
				r.failf("%s %s (route %q): without a credential, a repository that exists and a name that does not get different answers (%s): "+
					"answer from the address alone (formats.Route.Identity)", rt.Method, c.Path, rt.Name, diff)
			}
		}
	}
}

// identityCases are the content cases the route serves, or its examples.
func (r *run) identityCases(rt formats.Route) []ContentCase {
	var out []ContentCase
	for _, c := range r.fx.Content {
		path, _, _ := strings.Cut(c.Path, "?")
		if m, _, err := r.f.Match(cmp.Or(c.Method, http.MethodGet), path); err == nil && m.Name == rt.Name {
			out = append(out, c)
		}
	}
	if len(out) == 0 {
		for _, e := range rt.Examples {
			out = append(out, ContentCase{Method: rt.Method, Path: e})
		}
	}
	return out
}

// loginOptions are the options of a case's host for a caller without a credential, with the key when it is not empty.
func (r *run) loginOptions(c ContentCase, key string, logins formats.CommandLineLogins) HostOptions {
	o := r.contentOptions(c, key != "")
	o.Subject, o.Logins = authz.Subject{Anonymous: true}, logins
	if key != "" {
		o.RepoKey = key
	}
	return o
}

// serveLogin serves the case on h with repo as the request's repository; nil is what the dispatcher hands over: the address alone.
func (r *run) serveLogin(h *Host, c ContentCase, repo *repository.Repository) (*Response, bool) {
	rq, err := h.NewRequest(context.Background(), cmp.Or(c.Method, http.MethodGet), c.Path, bytes.NewReader(c.Body))
	if err != nil {
		r.failf("%s: %v", c.Path, err)
		return nil, false
	}
	if repo == nil {
		repo = &repository.Repository{Name: h.Repo().Name, Format: h.Repo().Format}
	}
	rq.Repo = repo
	return h.ServeRequest(rq, false), true
}

// loginDiff names the first difference of the two answers, each read without the name it was asked at.
func loginDiff(there, missing *Response, name string) string {
	plain := func(s, name string) string { return strings.ReplaceAll(s, name, "<repository>") }
	missingName := missing.Request.Repo.Name.String()
	if there.Code != missing.Code {
		return fmt.Sprintf("status %d and %d", there.Code, missing.Code)
	}
	ha, hb := there.Header(), missing.Header()
	for _, k := range slices.Sorted(maps.Keys(ha)) {
		if va, vb := plain(strings.Join(ha.Values(k), ", "), name), plain(strings.Join(hb.Values(k), ", "), missingName); va != vb && k != "Content-Length" {
			return fmt.Sprintf("header %s: %q and %q", k, va, vb)
		}
	}
	if len(ha) != len(hb) {
		return fmt.Sprintf("%d and %d headers", len(ha), len(hb))
	}
	ba, bb := plain(there.Body.String(), name), plain(missing.Body.String(), missingName)
	if ba == bb {
		return ""
	}
	if ma, mb := members(ba), members(bb); ma != nil && slices.Equal(ma, mb) && there.Code < http.StatusBadRequest {
		return "" // values drawn per request
	}
	return fmt.Sprintf("body %q and %q", ba, bb)
}

// members are the sorted member names of a JSON object, nil for any other text.
func members(body string) []string {
	var doc map[string]json.RawMessage
	if json.Unmarshal([]byte(body), &doc) != nil {
		return nil
	}
	return slices.Sorted(maps.Keys(doc))
}

// kitLogins offers the web login with addresses drawn per start, as the core does, and refuses every password.
type kitLogins struct{ starts *atomic.Int64 }

func (l kitLogins) StartWeb(context.Context, *formats.Request) (string, string, error) {
	n := l.starts.Add(1)
	return fmt.Sprintf("%s/ui/cli-login/%d", DefaultBaseURL, n), fmt.Sprintf("%s/auth/cli/%d", DefaultBaseURL, n), nil
}

func (kitLogins) Legacy(ctx context.Context, rq *formats.Request, password string) (string, error) {
	return formats.NoCommandLineLogins().Legacy(ctx, rq, password)
}

func (kitLogins) Logout(context.Context, *formats.Request, string) {}

func (kitLogins) CodeLogin(context.Context, *formats.Request) (formats.CodeLogin, bool) {
	return formats.CodeLogin{}, false
}
