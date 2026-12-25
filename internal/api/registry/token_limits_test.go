package registry

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/limits"
)

// usage keeps what the engine hands to the usage store.
type usage struct {
	mu sync.Mutex
	d  []limits.UsageDelta
}

func (u *usage) Add(d limits.UsageDelta) { u.mu.Lock(); u.d = append(u.d, d); u.mu.Unlock() }

// requests are the requests recorded per subject.
func (u *usage) requests() map[string]int64 {
	u.mu.Lock()
	defer u.mu.Unlock()
	out := map[string]int64{}
	for _, d := range u.d {
		out[d.Subject.String()] += d.Requests
	}
	return out
}

// tokenEdge is the token service behind the two limits that count its requests, as the composition root chains them: the class of
// an endpoint (R-EP-015) and stage 7 with the download limits (R-LIM-005). The clocks do not move, so nothing refills.
type tokenEdge struct {
	*fixture
	eng   *limits.Engine
	usage *usage
}

func newTokenEdge(t *testing.T, mode limits.Mode, perHour int64) *tokenEdge {
	t.Helper()
	e := &tokenEdge{fixture: newFixture(t, true), usage: &usage{}}
	var f limits.Figures
	f[limits.RequestsPerHour] = perHour
	x := limits.NewIndex(limits.Snapshot{
		Profiles: []limits.Profile{{ID: "p", Key: "p", Name: "p", Figures: f}},
		Rules: []limits.Rule{
			{ID: "users", WhoKind: limits.WhoEvery, WhoRef: limits.EveryUser, Profile: "p", Place: limits.InstancePlace()},
			{ID: "anonymous", WhoKind: limits.WhoEvery, WhoRef: limits.EveryAnonymous, Profile: "p", Place: limits.InstancePlace()},
		},
		Settings: limits.Settings{Mode: mode, BlockSeconds: 900, Version: 1},
	})
	mem := kv.NewMemoryLimits()
	mem.Now = func() time.Time { return t0 }
	e.eng = limits.NewEngine(limits.Options{
		Store: mem, Index: func() *limits.Index { return x }, Replica: "r1", LeaseTTL: time.Minute, Usage: e.usage,
		Share: func() int { return 1 }, Now: func() time.Time { return t0 },
	})
	return e
}

// endpoint is the chain of an endpoint whose class admits burst requests of a bucket.
func (e *tokenEdge) endpoint(t *testing.T, name string, burst int, key string) http.Handler {
	t.Helper()
	set, err := kv.NewLimiterSet(kv.LimiterOptions{Now: func() time.Time { return t0 }})
	if err != nil {
		t.Fatal(err)
	}
	class := v1.NewEndpointRateLimit(v1.EndpointRateLimitOptions{
		Endpoint: name, Class: "ext", Limit: config.EndpointRateLimit{RequestsPerSecond: 1, Burst: burst, Key: key},
		Limiter: set.NewLimiter(v1.EndpointLimiterName("ext"), kv.ScopeCluster, 1, burst),
	})
	stage, err := v1.NewRateLimit(v1.RateLimitOptions{Limits: e.eng})
	if err != nil {
		t.Fatal(err)
	}
	res, err := httpserver.NewResolver(nil, "https://packages.example.com", nil)
	if err != nil {
		t.Fatal(err)
	}
	router := httpserver.NewClientRouter()
	router.Handle("/v2/_token", e.h)
	return httpserver.Chain{
		Router: router, Resolver: res,
		// The chain does not authenticate the token service's route (auth.Stage.Authenticate).
		Authenticate: caller.Stage(func(*http.Request) (caller.Principal, error) { return caller.AnonymousPrincipal(), nil }),
		RateLimit:    func(next http.Handler) http.Handler { return class(stage(next)) },
	}.Handler()
}

// ask sends one token request from the one address of the test, with the secret as Basic, or without a credential for "".
func ask(h http.Handler, secret string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, "/v2/_token?scope="+url.QueryEscape("repository:web/docker-local/app:pull"), nil)
	r.RemoteAddr = "198.51.100.1:40000"
	if secret != "" {
		r.Header.Set("Authorization", basic(secret))
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func policies(w *httptest.ResponseRecorder) string {
	return strings.Join(w.Header().Values("RateLimit-Policy"), ", ")
}

// R-EP-015, R-LIM-003: a token request of the registry is counted where the request of the caller it authenticated is, in the class
// of the endpoint and in the request figures, and is refused there: the address its clients share pays for no caller's. Unit tier,
// milliseconds, no data.
func TestR_EP_015_ATokenRequestIsChargedToTheCallerItAuthenticated(t *testing.T) {
	const plenty = 1000
	want := func(t *testing.T, what string, w *httptest.ResponseRecorder, status int) {
		t.Helper()
		if w.Code != status {
			t.Fatalf("%s: %d %q %s, want %d", what, w.Code, policies(w), w.Body, status)
		}
	}
	// refused checks the 429 of the policy: the registry's shape, the wait, no token, no name looked up.
	refused := func(t *testing.T, e *tokenEdge, what string, h http.Handler, secret, policy string) {
		t.Helper()
		begun := e.begun
		w := ask(h, secret)
		want(t, what, w, http.StatusTooManyRequests)
		if w.Header().Get("Retry-After") == "" || !strings.HasPrefix(w.Body.String(), `{"errors":[`) || strings.Contains(w.Body.String(), "token") {
			t.Fatalf("%s: %v %s", what, w.Header(), w.Body)
		}
		if e.begun != begun {
			t.Fatalf("%s: the refused request looked a name up", what)
		}
		if i := slices.IndexFunc(w.Header().Values("RateLimit"), func(v string) bool { return strings.HasPrefix(v, policy+";r=0") }); i < 0 {
			t.Fatalf("%s: RateLimit %q, want %s with nothing left", what, w.Header().Values("RateLimit"), policy)
		}
	}

	t.Run("two tokens of one address have a bucket each, and the address's keeps its own", func(t *testing.T) {
		e := newTokenEdge(t, limits.ModeEnforce, plenty)
		h := e.endpoint(t, "customers", 2, "principal")
		for range 2 {
			w := ask(h, e.pat)
			want(t, "alice", w, http.StatusOK)
			if n := strings.Count(policies(w), `"endpoint:ext"`); n != 1 {
				t.Fatalf("RateLimit-Policy %q names the class %d times", policies(w), n)
			}
		}
		if v := ask(h, e.bob).Header().Values("RateLimit"); len(v) == 0 || !strings.HasPrefix(v[0], `"endpoint:ext";r=1;`) {
			t.Fatalf("bob's first token request: RateLimit %q, want his own bucket's", v)
		}
		for range 4 {
			refused(t, e, "alice past the class", h, e.pat, `"endpoint:ext"`)
		}
		want(t, "bob beside alice", ask(h, e.bob), http.StatusOK)
		for range 2 {
			want(t, "without a credential, in the address's bucket", ask(h, ""), http.StatusOK)
		}
		want(t, "the address past the class", ask(h, ""), http.StatusTooManyRequests)
	})
	t.Run("a request the class refuses counts in no request window and in no usage", func(t *testing.T) {
		e := newTokenEdge(t, limits.ModeEnforce, 2)
		customers, partners := e.endpoint(t, "customers", 1, "principal"), e.endpoint(t, "partners", 5, "principal")
		want(t, "the first", ask(customers, e.pat), http.StatusOK)
		for range 3 {
			refused(t, e, "past the class", customers, e.pat, `"endpoint:ext"`)
		}
		want(t, "the hour's second, on another endpoint", ask(partners, e.pat), http.StatusOK)
		refused(t, e, "past the hour", partners, e.pat, `"requests-hour"`)
		e.eng.Flush(context.Background())
		if got := e.usage.requests(); len(got) != 1 || got["user:"+aliceID] != 3 {
			t.Fatalf("recorded requests %v, want the two answered and the one past the hour under alice alone", got)
		}
	})
	t.Run("a request the request figures refuse is given back to the class", func(t *testing.T) {
		e := newTokenEdge(t, limits.ModeEnforce, 1)
		h := e.endpoint(t, "customers", 2, "principal")
		want(t, "alice's hour", ask(h, e.pat), http.StatusOK)
		for range 4 {
			refused(t, e, "alice past her hour", h, e.pat, `"requests-hour"`)
		}
		want(t, "bob", ask(h, e.bob), http.StatusOK)
		want(t, "without a credential", ask(h, ""), http.StatusOK)
		refused(t, e, "the address past its hour", h, "", `"requests-hour"`)
	})
	t.Run("in audit the request figures refuse nothing", func(t *testing.T) {
		e := newTokenEdge(t, limits.ModeAudit, 1)
		h := e.endpoint(t, "customers", 9, "principal")
		for range 3 {
			want(t, "alice", ask(h, e.pat), http.StatusOK)
		}
	})
	t.Run("a failed credential, and the key address, stay in the address's bucket", func(t *testing.T) {
		e := newTokenEdge(t, limits.ModeEnforce, plenty)
		h := e.endpoint(t, "customers", 1, "principal")
		want(t, "a wrong token", ask(h, "wrong"), http.StatusUnauthorized)
		want(t, "the address past the class", ask(h, ""), http.StatusTooManyRequests)
		byAddress := e.endpoint(t, "partners", 2, "address")
		want(t, "alice", ask(byAddress, e.pat), http.StatusOK)
		want(t, "bob", ask(byAddress, e.bob), http.StatusOK)
		want(t, "alice again, the address's third", ask(byAddress, e.pat), http.StatusTooManyRequests)
	})
}
