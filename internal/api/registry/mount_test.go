package registry_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/api/dispatch"
	"github.com/guided-traffic/quader/internal/api/registry"
	"github.com/guided-traffic/quader/internal/api/registry/route"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"
)

// mounts are the sources of the two routes that take a mount: OCI's, and the upload start of a second format on a bound host, whose names
// are stored in lower case.
var mounts = map[string]registry.MountSource{
	"oci.upload.start": func(from string, bound qname.Repo) (qname.Repo, string, bool, bool) {
		if !bound.IsZero() {
			return bound, from, false, true
		}
		p := strings.SplitN(from, "/", 3)
		if len(p) != 3 {
			return qname.Repo{}, "", false, false
		}
		key, cache := strings.CutSuffix(p[1], qname.CacheSuffix)
		return qname.Repo{Project: p[0], Key: key}, p[2], cache, true
	},
	"models.upload.start": func(from string, bound qname.Repo) (qname.Repo, string, bool, bool) {
		return bound, strings.ToLower(from), false, !strings.HasPrefix(from, "/")
	},
}

// ociName stands in for OCI's grammar: no name ends in an underscore.
func ociName(n string) bool { return !strings.HasSuffix(n, "_") }

// modelsRepo is the repository models.test is bound to, modelsStart its route that takes a mount: its names may end in an underscore.
var (
	modelsRepo  = qname.Repo{Project: "ai", Key: "models"}
	modelsStart = registry.Route{
		Name: "models.upload.start", Kind: registry.RouteRepository, Action: formats.ActionDeploy, Method: http.MethodPost,
		Example: "/v2/team/new/blobs/uploads/", ValidName: func(n string) bool { return strings.HasPrefix(n, "team/") },
	}
)

// withModels is the dispatcher's match with the second format's route on models.test beside it.
type withModels struct{ route.Matcher }

func (m withModels) RegistryTarget(r *http.Request) (route.Target, bool) {
	if r.Host != "models.test" {
		return m.Matcher.RegistryTarget(r)
	}
	name, ok := strings.CutSuffix(strings.TrimPrefix(r.URL.Path, "/v2/"), "/blobs/uploads/")
	return route.Target{Route: modelsStart.Name, Repo: modelsRepo, Image: name, Bound: true}, ok
}

// R-OCI-006 (the source of a mount needs pull): a registry token without pull on the source gets the answer of an unreadable
// source - the handler sees a request without mount and from and opens a session - and no 401 that would tell the source exists.
func TestAMountWithoutPullOnTheSourceFallsBackToASession(t *testing.T) {
	disp, err := dispatch.New(dispatch.Options{Host: stubHost{}, Decider: stubDecider{}, Repos: stubRepos{}})
	if err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	e, err := registry.NewEnforcer(registry.EnforcerOptions{Matcher: withModels{disp}, WriteError: writeError, Log: slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})), MountSources: mounts})
	if err != nil {
		t.Fatal(err)
	}
	var oci formats.Format
	for _, f := range formats.List() {
		if f.Descriptor().RegistryRoot {
			oci = f
		}
	}
	var seen string
	var formParsed bool
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.URL.RawQuery
		// A form marked as parsed holds the stripped values, and the body is never read for it.
		formParsed = r.Form == nil || r.PostForm == nil || r.Form.Has("mount") || r.Form.Has("from")
		w.WriteHeader(http.StatusAccepted)
	})
	router := httpserver.NewClientRouter()
	if err := e.Mount(router, []string{"/v2/{rest...}"}, h, append(registry.RepositoryRoutes(oci.Routes(), "/v2/web/docker-local/"), modelsStart)...); err != nil {
		t.Fatal(err)
	}
	grant := func(entries ...caller.RegistryEntry) caller.Principal {
		return caller.Principal{Kind: caller.KindUser, Credential: caller.Credential{Registry: &caller.RegistryGrant{Entries: entries}}}
	}
	target := caller.RegistryEntry{Repo: local, Name: "app", Push: true}
	sourcePull := caller.RegistryEntry{Repo: hub, Name: "library/alpine", Pull: true}
	digest := "sha256:" + strings.Repeat("a", 64)
	run := func(p caller.Principal, query string) string {
		seen = "<not served>"
		r := withPrincipal(httptest.NewRequestWithContext(context.Background(), "POST", "/v2/web/docker-local/app/blobs/uploads/?"+query, nil), p)
		_ = r.ParseForm() // a form parsed from the old query must not survive a stripped mount
		router.ServeHTTP(httptest.NewRecorder(), r)
		return seen
	}
	q := "mount=" + digest + "&from=web/docker-hub/library/alpine"
	if got := run(grant(target, sourcePull), q); got != q {
		t.Errorf("pull on the source: the mount was dropped: %q", got)
	}
	if got := run(grant(target), q); got != "" {
		t.Errorf("no pull on the source: %q, want the request without mount and from", got)
	}
	if formParsed || !strings.Contains(logs.String(), "mount stripped") || !strings.Contains(logs.String(), "source=web/docker-hub/library/alpine") {
		t.Errorf("a stripped mount keeps the old form or leaves the form unparsed (%v) or leaves no trace: %q", formParsed, logs.String())
	}
	if got := run(grant(target, caller.RegistryEntry{Repo: hub, Name: "other", Pull: true}), q); got != "" {
		t.Errorf("pull on another image: %q", got)
	}
	// A cache view as the source is its base repository.
	if got := run(grant(target, sourcePull), "mount="+digest+"&from=web/docker-hub~cache/library/alpine"); got == "" {
		t.Errorf("pull on the base repository of a cache view: the mount was dropped")
	}
	// Other requests are untouched, and a request without a registry token is the decision point's.
	if got := run(grant(target), "digest="+digest); got != "digest="+digest {
		t.Errorf("an upload without a mount: %q", got)
	}
	if got := run(caller.Principal{Kind: caller.KindUser}, q); got != q {
		t.Errorf("a quader token presented directly: %q", got)
	}

	// The rule holds on every route that takes a mount, with the source as the route's format reads it (Q-OCI-920).
	runModels := func(p caller.Principal, query string) string {
		seen = "<not served>"
		r := withPrincipal(httptest.NewRequestWithContext(context.Background(), "POST", "http://models.test/v2/team/new/blobs/uploads/?"+query, nil), p)
		router.ServeHTTP(httptest.NewRecorder(), r)
		return seen
	}
	push := caller.RegistryEntry{Repo: modelsRepo, Name: "team/new", Push: true}
	q = "mount=" + digest + "&from=Team/Base"
	if got := runModels(grant(push), q); got != "" {
		t.Errorf("the second format, no pull on the source: %q, want the request without mount and from", got)
	}
	if got := runModels(grant(push, caller.RegistryEntry{Repo: modelsRepo, Name: "team/base", Pull: true}), q); got != q {
		t.Errorf("the second format, pull on the source: the mount was dropped: %q", got)
	}
	if got := runModels(grant(push), "mount="+digest+"&from=/a/file"); got != "mount="+digest+"&from=/a/file" {
		t.Errorf("the second format, a from that is no name is the handler's: %q", got)
	}
}

// The challenge of a mount asks for push on the target and pull on the source (the distribution specification's token flow): a
// client that follows the challenge gets a token that carries both, so the mount is served as a mount and not dropped to a session.
// Found by the conformance suite, whose client takes the scope from the challenge: its mount answered 202 for lack of the source's pull.
func TestTheChallengeOfAMountNamesTheSourcesPullToo(t *testing.T) {
	disp, err := dispatch.New(dispatch.Options{Host: stubHost{}, Decider: stubDecider{}, Repos: stubRepos{}})
	if err != nil {
		t.Fatal(err)
	}
	e, err := registry.NewEnforcer(registry.EnforcerOptions{Matcher: withModels{disp}, WriteError: writeError, ValidName: ociName, MountSources: mounts})
	if err != nil {
		t.Fatal(err)
	}
	var oci formats.Format
	for _, f := range formats.List() {
		if f.Descriptor().RegistryRoot {
			oci = f
		}
	}
	router := httpserver.NewClientRouter()
	if err := e.Mount(router, []string{"/v2/{rest...}"}, http.NotFoundHandler(), append(registry.RepositoryRoutes(oci.Routes(), "/v2/web/docker-local/"), modelsStart)...); err != nil {
		t.Fatal(err)
	}
	digest := "sha256:" + strings.Repeat("a", 64)
	req := func(method, query string) *http.Request {
		return httptest.NewRequestWithContext(context.Background(), method, "/v2/web/docker-local/app/blobs/uploads/?"+query, nil)
	}
	const target, source = "repository:web/docker-local/app:push", "repository:web/docker-hub/library/alpine:pull"
	if got := e.Scope(req("POST", "mount="+digest+"&from=web/docker-hub/library/alpine")); got != target+" "+source {
		t.Errorf("scope of a mount = %q, want the target's push and the source's pull", got)
	}
	for name, q := range map[string]string{"an upload without a mount": "digest=" + digest, "a mount without from": "mount=" + digest, "a from that names no image": "mount=" + digest + "&from=x"} {
		if got := e.Scope(req("POST", q)); got != target {
			t.Errorf("%s: scope = %q, want the target's push alone", name, got)
		}
	}
	// The source is spelled by the grammar of the route's format: OCI's would refuse this name and leave the pull out.
	models := httptest.NewRequestWithContext(context.Background(), "POST", "http://models.test/v2/team/new/blobs/uploads/?mount="+digest+"&from=Team/base__", nil)
	if got := e.Scope(models); got != "repository:team/new:push repository:team/base__:pull" {
		t.Errorf("scope of a mount of the second format = %q", got)
	}
	// A registry token without push on the target is told both entries as well.
	p := caller.Principal{Kind: caller.KindUser, Credential: caller.Credential{Registry: &caller.RegistryGrant{}}}
	err = e.Check(withPrincipal(req("POST", "mount="+digest+"&from=web/docker-hub/library/alpine"), p))
	if ee, ok := errs.As(err); !ok || !strings.Contains(ee.Challenge, `scope="`+target+" "+source+`"`) {
		t.Errorf("the challenge of a token without push on a mount's target: %v", err)
	}
}
