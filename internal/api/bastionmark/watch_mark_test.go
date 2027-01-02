package bastionmark

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"
)

// TestR_BAS_9350_ANameThatIsNotDistributedCountsForAnAnonymousCallerToo: a forward that is refused counts the name it asks for when the
// Bastion does not distribute the repository, whether that exists or not, below a format's prefix and below the registry root, for a caller
// without a credential, who hears 401 for either, as for a token, which hears 404. What the Bastion distributes counts never: not when the
// caller may not read it, and not when a package is missing in it.
func TestR_BAS_9350_ANameThatIsNotDistributedCountsForAnAnonymousCallerToo(t *testing.T) {
	const anonymous, aToken = "anon", "token"
	for name, c := range map[string]struct {
		path, cred string
		outcome    authz.Outcome
		missing    bool // the repository is allowed and holds no such package
		status     int
		want       []string
	}{
		"no such repository, anonymous":              {path: "/api/mk/web/nope/f/x.bin", cred: anonymous, outcome: authz.DenyUnauthenticated, status: 401, want: []string{"web/nope"}},
		"no such repository, a token":                {path: "/api/mk/web/nope/f/x.bin", cred: aToken, outcome: authz.DenyHidden, status: 404, want: []string{"web/nope"}},
		"allowed by the decision, no such one":       {path: "/api/mk/web/nope/f/x.bin", cred: aToken, status: 404, want: []string{"web/nope"}},
		"not distributed, anonymous":                 {path: "/api/mk/data/mk-local/f/x.bin", cred: anonymous, outcome: authz.DenyUnauthenticated, status: 401, want: []string{"data/mk-local"}},
		"not distributed, a token":                   {path: "/api/mk/data/mk-local/f/x.bin", cred: aToken, outcome: authz.DenyHidden, status: 404, want: []string{"data/mk-local"}},
		"the registry root, anonymous":               {path: "/v2/web/nope/app/manifests/1", cred: anonymous, outcome: authz.DenyUnauthenticated, status: 401, want: []string{"web/nope"}},
		"the registry root, not distributed, token":  {path: "/v2/data/docker-local/app/manifests/1", cred: aToken, outcome: authz.DenyHidden, status: 404, want: []string{"data/docker-local"}},
		"distributed, anonymous without read":        {path: "/api/mk/web/mk-local/f/x.bin", cred: anonymous, outcome: authz.DenyUnauthenticated, status: 401},
		"distributed, a token without read":          {path: "/api/mk/web/mk-local/f/x.bin", cred: aToken, outcome: authz.DenyHidden, status: 404},
		"distributed, no such package":               {path: "/api/mk/web/mk-local/f/x.bin", cred: aToken, missing: true, status: 404},
		"the registry root, distributed and private": {path: "/v2/web/docker-local/app/manifests/1", cred: anonymous, outcome: authz.DenyUnauthenticated, status: 401},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.decider.outcome = c.outcome
			if c.missing {
				r.status = http.StatusNotFound
			}
			rec := r.do("GET", c.path, hRecognize, "forward", hCred, c.cred)
			if rec.Code != c.status || !slices.Equal(r.watch.names, c.want) {
				t.Fatalf("%d, counted %v, want %d and %v", rec.Code, r.watch.names, c.status, c.want)
			}
			// The same request of somebody who came without a Bastion counts nothing.
			r.watch.names = nil
			if r.do("GET", c.path, hCred, c.cred); len(r.watch.names) != 0 {
				t.Fatalf("an ordinary request counted %v", r.watch.names)
			}
		})
	}
}

// TestR_BAS_9350_ARefusedCredentialCounts: a 401 counts when the forward carried a credential and no stage accepted a caller for it; a
// challenge to somebody without one, a token that is accepted and lacks a scope, a limit, an outage and a link count nothing.
func TestR_BAS_9350_ARefusedCredentialCounts(t *testing.T) {
	const path = "/api/mk/web/mk-local/f/x.bin"
	bearer := []string{"Authorization", "Bearer x"}
	for name, c := range map[string]struct {
		path, cred string
		hdr        []string
		status     int // the handler's, where the request reaches it
		want       int
	}{
		"a token that is refused":                 {cred: "bad", hdr: bearer, want: 1},
		"no credential, challenged":               {cred: "anon", status: 401},
		"an accepted token without the scope":     {cred: "registry", hdr: bearer, status: 401},
		"an accepted token over its limit":        {cred: "token", hdr: bearer, status: 429},
		"an outage":                               {cred: "token", hdr: bearer, status: 503},
		"an accepted token that reads":            {cred: "token", hdr: bearer, status: 200},
		"a link, which is no credential to guess": {path: iface.LinkPrefix + "qdr_lnk_x/a.bin", cred: "anon", status: 200},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.status = c.status
			if c.path == "" {
				c.path = path
			}
			r.do("GET", c.path, append([]string{hRecognize, "forward", hCred, c.cred}, c.hdr...)...)
			if r.watch.refused != c.want {
				t.Fatalf("counted %d, want %d", r.watch.refused, c.want)
			}
		})
	}
}

// TestR_BAS_9350_WhatTheRegistryRootAsksAboutCountsOnce: the names a token request or a refused registry token asks about count as a route's
// do, without changing the marking; a link's repository counts never, and nothing counts while nobody can tell what is distributed.
func TestR_BAS_9350_WhatTheRegistryRootAsksAboutCountsOnce(t *testing.T) {
	rec := bastionmain.Recognition{Bastion: "edge-1"}
	stateWith := func(o Options) (*state, *watched) {
		w := &watched{}
		o.Watch = w
		return &state{m: New(o), rec: rec, subject: iface.Subject{Kind: iface.SubjectInvalid}, ctx: context.Background()}, w
	}
	none := Options{Distributes: func(_ string, key qname.Repo) bool { return key == qr("docker-local") }}
	s, w := stateWith(none)
	NoteRepositories(bastionmain.WithObserver(context.Background(), &observer{st: s}), qr("nope"), qr("docker-local"), qname.Repo{})
	if s.watch(http.StatusOK); !slices.Equal(w.names, []string{"web/nope"}) {
		t.Fatalf("counted %v, want web/nope", w.names)
	}
	if s.match != nil {
		t.Fatalf("the marking names a route: %+v", s.match)
	}
	NoteRepositories(context.Background(), qr("nope")) // no Bastion's request: nothing to tell

	s, w = stateWith(none)
	s.noteCaller(caller.Principal{Kind: caller.KindLink, Credential: caller.Credential{Method: caller.MethodLink, TokenID: "l", Link: &caller.LinkReach{}}})
	s.setRoute(bastionmain.RouteMatch{Repo: qr("nope")})
	if s.watch(http.StatusNotFound); len(w.names) != 0 {
		t.Fatalf("a link counted %v", w.names)
	}

	s, w = stateWith(Options{})
	s.setRoute(bastionmain.RouteMatch{Repo: qr("nope")})
	if s.watch(http.StatusNotFound); len(w.names) != 0 {
		t.Fatalf("counted %v without an answer to what is distributed", w.names)
	}
}
