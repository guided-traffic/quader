package httplimit_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/limits/httplimit"
	"github.com/guided-traffic/quader/internal/qname"
)

// R-LIM-020, Q-LIM-26: the 429 of a figure that refuses beside the request figures carries that figure's member of RateLimit-Policy
// and RateLimit, with the quota unit of a figure that does not count requests. Each of the six is refused by the engine on in-memory
// counters and its fields are read from the header SetRefusalPolicy writes, and from the answer of a handler with each status the formats
// answer a limit with; an answer of the same status that no figure refused has none. Milliseconds.
func TestR_LIM_020_TheRateLimitPolicyOfEveryFigureThatRefusesBesideTheRequestFigures(t *testing.T) {
	ctx := context.Background()
	at := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	caller := limits.Caller{Kind: limits.CallerAnonymous, Anonymous: true, Client: netip.MustParseAddr("198.51.100.20")}
	engine := func(fig limits.Figure, limit int64) *limits.Engine {
		var f limits.Figures
		f[fig] = limit
		x := limits.NewIndex(limits.Snapshot{
			Profiles: []limits.Profile{{ID: "p-one", Key: "one", Name: "one", Figures: f}},
			Rules: []limits.Rule{{
				ID: "r-anon", Place: limits.InstancePlace(), WhoKind: limits.WhoEvery, WhoRef: limits.EveryAnonymous, Profile: "one",
			}},
			Settings: limits.Settings{Mode: limits.ModeEnforce, BlockSeconds: 900, Version: 1},
		})
		return limits.NewEngine(limits.Options{
			Store: kv.NewMemoryLimits(), Index: func() *limits.Index { return x }, Replica: "r1", LeaseTTL: time.Minute,
			Share: func() int { return 1 }, Now: func() time.Time { return at },
		})
	}
	// spend ends a request with what add charges it and flushes it to the counters.
	spend := func(e *limits.Engine, add func(*limits.Charge)) {
		c := e.Begin(caller, qname.Repo{})
		add(c)
		e.Finish(c)
		e.Flush(ctx)
	}
	for _, tc := range []struct {
		fig    limits.Figure
		limit  int64
		policy string
		refuse func(e *limits.Engine, c *limits.Charge) error
	}{
		{limits.CachedBytesPerHour, 10, `"cached-hour";q=10;w=3600;qu="content-bytes"`, func(e *limits.Engine, c *limits.Charge) error {
			spend(e, func(c *limits.Charge) { c.AddCached(10) })
			return e.Admit(ctx, c)
		}},
		{limits.BytesPerDay, 10, `"day";q=10;w=86400;qu="content-bytes"`, func(e *limits.Engine, c *limits.Charge) error {
			spend(e, func(c *limits.Charge) { c.AddCached(10) })
			return e.Admit(ctx, c)
		}},
		{limits.ParallelTransfers, 1, `"parallel";q=1;w=1;qu="concurrent-requests"`, func(e *limits.Engine, c *limits.Charge) error {
			if err := e.Admit(ctx, e.Begin(caller, qname.Repo{})); err != nil {
				t.Fatalf("the first download: %v", err)
			}
			return e.Admit(ctx, c)
		}},
		{limits.UncachedBytesPerHour, 10, `"uncached-hour";q=10;w=3600;qu="content-bytes"`, func(e *limits.Engine, c *limits.Charge) error {
			spend(e, func(c *limits.Charge) { c.AddUncached(10) })
			return e.MayFetch(ctx, c, 5, false)
		}},
		{limits.UpstreamRequestsPerHour, 1, `"upstream-hour";q=1;w=3600`, func(e *limits.Engine, c *limits.Charge) error {
			if err := e.MayFetch(ctx, e.Begin(caller, qname.Repo{}), 5, false); err != nil {
				t.Fatalf("the first upstream request: %v", err)
			}
			return e.MayFetch(ctx, c, 5, false)
		}},
		{limits.RefusedPerHour, 1, `"refused-hour";q=1;w=3600`, func(e *limits.Engine, c *limits.Charge) error {
			for range 2 {
				spend(e, func(c *limits.Charge) { c.MarkRefused() })
			}
			e.Flush(ctx) // sets the marker of the block found due
			return e.Check(ctx, c, time.Time{}, nil).Err
		}},
	} {
		t.Run(tc.fig.String(), func(t *testing.T) {
			e := engine(tc.fig, tc.limit)
			c := e.Begin(caller, qname.Repo{})
			if err := tc.refuse(e, c); err == nil {
				t.Fatal("the figure did not refuse")
			}
			h := http.Header{}
			httplimit.SetRefusalPolicy(h, c, nil)
			name := tc.policy[:strings.Index(tc.policy, ";")]
			if got := h.Values("RateLimit-Policy"); len(got) != 1 || got[0] != tc.policy {
				t.Fatalf("RateLimit-Policy %q, want %q", got, tc.policy)
			}
			if got := h.Values("RateLimit"); len(got) != 1 || !strings.HasPrefix(got[0], name+";r=0;t=") || strings.HasSuffix(got[0], "t=0") {
				t.Fatalf("RateLimit %q, want %s with r=0 and the time of the Retry-After", got, name)
			}
			for _, status := range []int{http.StatusTooManyRequests, http.StatusServiceUnavailable} {
				rec := httptest.NewRecorder()
				httplimit.Wrap(ctx, rec, e, c, nil).WriteHeader(status)
				if got := rec.Header().Values("RateLimit-Policy"); rec.Code != status || len(got) != 1 || got[0] != tc.policy {
					t.Errorf("an answer %d: RateLimit-Policy %q, want %q", rec.Code, got, tc.policy)
				}
				rec = httptest.NewRecorder()
				httplimit.Wrap(ctx, rec, e, e.Begin(caller, qname.Repo{}), nil).WriteHeader(status)
				if got := rec.Header().Values("RateLimit-Policy"); len(got) != 0 {
					t.Errorf("an answer %d no figure refused: RateLimit-Policy %q", status, got)
				}
			}
		})
	}
}

// TestR_LIM_005_TheProtocolPaths: the paths the download limits charge, the formats' bound paths below /.well-known/ among them
// (endpoints.md R-EP-006, Q-EP-102), and the paths they leave to the classes of the management API.
func TestR_LIM_005_TheProtocolPaths(t *testing.T) {
	for p, want := range map[string]bool{
		"/api/npm/web/npm-all/lodash": true, "/files/web/raw/a.txt": true, "/v2/": true, "/v2": true, "/v2/web/oci/app/manifests/1": true,
		"/.well-known/terraform.json": true, "/scan/v1/blobs/sha256:ab": true,
		"/api/v1/system/ping": false, "/api/v1": false, "/ui/": false, "/auth/oidc/corp/start": false, "/.well-known": false,
		"/": false,
	} {
		if got := httplimit.ProtocolPath(p); got != want {
			t.Errorf("ProtocolPath(%q) = %v, want %v", p, got, want)
		}
	}
}

// TestR_LIM_005_ADeployWithMatrixParametersCountsAgainstItsRepository: the repository of a request is read without the matrix
// parameters after its key, on /files/ and on the address of a format that takes them, as the dispatcher and the raw handler read
// it (storage.md R-STOR-009); a format that does not take them names no repository with such a key. Unit, microseconds.
func TestR_LIM_005_ADeployWithMatrixParametersCountsAgainstItsRepository(t *testing.T) {
	maven := func(format string) bool { return format == "maven" }
	web := func(key string) qname.Repo { return qname.Repo{Project: "web", Key: key} }
	for _, tc := range []struct {
		method, path string
		want         qname.Repo
	}{
		{http.MethodPut, "/api/maven/web/maven-local;build.number=17/org/acme/lib/1.0/lib-1.0.jar", web("maven-local")},
		{http.MethodGet, "/api/maven/web/maven-local;build.number=17/org/acme/lib/maven-metadata.xml", web("maven-local")},
		{http.MethodPut, "/files/web/generic-local;build.number=17/a/b.bin", web("generic-local")},
		{http.MethodPut, "/api/npm/web/npm-local;a=b/left-pad", qname.Repo{}},
		{http.MethodGet, "/api/maven/web/maven-local/org/acme/lib/maven-metadata.xml", web("maven-local")},
	} {
		r, err := http.NewRequestWithContext(context.Background(), tc.method, "http://quader.test"+tc.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := httplimit.Repo(r, maven); got != tc.want {
			t.Errorf("%s %s: %v, want %v", tc.method, tc.path, got, tc.want)
		}
	}
}

// R-LIM-001: a job that continues a request is charged to the subject, the groups and the administrator status its request is charged
// to, for every credential a request that queues a job carries. Only a CI token without a CI project differs: a request falls back to its
// client address, which a job does not carry.
func TestR_LIM_001_AJobIsChargedToTheSubjectOfTheRequestItContinues(t *testing.T) {
	ci := &claims.Frozen{IssuerID: "iss-1", RepositoryID: "42"}
	groups := []principal.GroupRef{{ID: "g1", Name: "developers"}}
	for _, tc := range []struct {
		name string
		p    caller.Principal
		sub  authz.Subject
		now  authz.Standing
		want string
	}{
		{
			"a session",
			caller.Principal{Kind: caller.KindUser, ID: "u1", Credential: caller.Credential{SessionID: "s1"}},
			authz.Subject{Kind: principal.KindUser, ID: "u1", SessionID: "s1"},
			authz.Standing{},
			"user:u1",
		},
		{
			"a personal token",
			caller.Principal{Kind: caller.KindUser, ID: "u1", Credential: caller.Credential{TokenID: "t1"}},
			authz.Subject{Kind: principal.KindUser, ID: "u1", TokenID: "t1"},
			authz.Standing{},
			"user:u1",
		},
		{
			"a break-glass session",
			caller.Principal{Kind: caller.KindBreakGlass, ID: "b1", Credential: caller.Credential{SessionID: "s1"}},
			authz.Subject{Kind: principal.KindBreakGlass, ID: "b1", SessionID: "s1"},
			authz.Standing{},
			"user:b1",
		},
		{
			"a technical token",
			caller.Principal{Kind: caller.KindServiceAccount, ID: "a1", Credential: caller.Credential{TokenID: "t1", TechnicalTokenID: "tt1"}},
			authz.Subject{Kind: principal.KindServiceAccount, ID: "a1", TokenID: "t1"},
			authz.Standing{TechnicalTokenID: "tt1"},
			"technical_token:tt1",
		},
		{
			"a CI token",
			caller.Principal{Kind: caller.KindCI, ID: "c1", CI: ci, Credential: caller.Credential{TokenID: "t1"}},
			authz.Subject{Kind: principal.KindCI, ID: "c1", CI: ci, TokenID: "t1"},
			authz.Standing{CI: ci},
			"ci:iss-1:42",
		},
		{
			"a CI token without a CI project",
			caller.Principal{Kind: caller.KindCI, ID: "c1", CI: &claims.Frozen{}},
			authz.Subject{Kind: principal.KindCI, ID: "c1", CI: &claims.Frozen{}, TokenID: "t1"},
			authz.Standing{},
			"anonymous:" + limits.UnknownAddress,
		},
		{"the anonymous caller", caller.AnonymousPrincipal(), authz.Subject{Anonymous: true}, authz.Standing{}, "anonymous:" + limits.UnknownAddress},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.p.Groups, tc.sub.Groups = []caller.GroupRef{{ID: "g1", Name: "developers"}}, groups
			for _, admin := range []bool{false, true} {
				job, _ := limits.SubjectOf(httplimit.CallerOfJob(tc.sub, tc.now, admin))
				// The request has no client address here either, so the two fallbacks are the same subject.
				request, _ := limits.SubjectOf(httplimit.CallerOfPrincipal(t.Context(), tc.p, admin))
				if job.String() != tc.want || !reflect.DeepEqual(job, request) {
					t.Errorf("admin %t: the job is charged to %+v, its request to %+v, want %s", admin, job, request, tc.want)
				}
			}
		})
	}
}
