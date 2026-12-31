package v1

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/config"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/limits/httplimit"
	"github.com/guided-traffic/quader/internal/qname"
)

func limitedChain(t *testing.T, cfg config.APIRateLimits, opts ...func(*RateLimitOptions)) (http.Handler, *prometheus.Registry) {
	t.Helper()
	reg := prometheus.NewRegistry()
	ls, err := kv.NewLimiterSet(kv.LimiterOptions{Registry: reg})
	if err != nil {
		t.Fatal(err)
	}
	o := RateLimitOptions{Config: cfg, Limiters: ls, Registry: reg}
	for _, f := range opts {
		f(&o)
	}
	limit, err := NewRateLimit(o)
	if err != nil {
		t.Fatal(err)
	}
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) })
	return EdgeStage(CORS([]string{"https://portal.example.com"}), limit, "")(ok), reg
}

func tightLimits() config.APIRateLimits {
	return config.APIRateLimits{
		Enabled:   true,
		Read:      config.APIRateLimitRead{RequestsPerSecond: 1, Burst: 3},
		Write:     config.APIRateLimitWrite{RequestsPerSecond: 1, Burst: 2},
		Anonymous: config.APIRateLimitAnonymous{RequestsPerSecond: 1, Burst: 2},
		Image:     config.APIRateLimitImage{RequestsPerSecond: 1, Burst: 4},

		PackageWrite: config.APIRateLimitPackageWrite{RequestsPerSecond: 1, Burst: 2},
	}
}

// limitsEngine is an engine of the download limits in the mode, over an index without profiles or rules: every figure is
// unlimited, so what refuses is a class of R-API-016.
func limitsEngine(t *testing.T, mode limits.Mode) *limits.Engine {
	t.Helper()
	x := limits.NewIndex(limits.Snapshot{Settings: limits.Settings{Mode: mode, BlockSeconds: 900, Version: 1}})
	return limits.NewEngine(limits.Options{
		Store: kv.NewMemoryLimits(), Index: func() *limits.Index { return x }, Replica: "r1", LeaseTTL: time.Minute,
		Share: func() int { return 1 },
	})
}

func asPrincipal(r *http.Request, p httpcaller.Principal) *http.Request {
	return r.WithContext(httpcaller.WithPrincipal(r.Context(), p))
}

// rejectedByClass reads quader_api_rate_limited_total by class; it fails the test when the counter is not registered.
func rejectedByClass(t *testing.T, reg *prometheus.Registry) map[string]float64 {
	t.Helper()
	mfs, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, mf := range mfs {
		if mf.GetName() != "quader_api_rate_limited_total" {
			continue
		}
		got := map[string]float64{}
		for _, m := range mf.GetMetric() {
			got[m.GetLabel()[0].GetValue()] = m.GetCounter().GetValue()
		}
		return got
	}
	t.Fatal("quader_api_rate_limited_total missing")
	return nil
}

// fakeLevels is a grant index of artifact levels; a repository it does not hold is unknown.
type fakeLevels map[qname.Repo]authz.Level

func (f fakeLevels) Levels(key qname.Repo) (artifacts, wiki authz.Level, ok bool) {
	lv, ok := f[key]
	return lv, lv, ok
}

func TestR_API_016_ChallengedByLevels(t *testing.T) {
	levels := fakeLevels{
		{Project: "main", Key: "open"}:     authz.LevelPublic,
		{Project: "main", Key: "staff"}:    authz.LevelInternal,
		{Project: "main", Key: "team"}:     authz.LevelPrivate,
		{Project: "main", Key: "upstream"}: authz.LevelInternal,
	}
	// Maven reads matrix parameters after the repository key of its address (formats/maven.md Q-MVN-51); npm does not.
	matrix := func(format string) bool { return format == "maven" }
	challenged := ChallengedByLevels(func() LevelReader { return levels }, matrix)
	for _, tc := range []struct {
		name, path string
		want       bool
	}{
		{"R-LIM-005 a push into public artifacts without a credential answers the challenge", "POST /v2/main/open/app/blobs/uploads/", true},
		{"R-LIM-005 a manifest PUT into public artifacts without a credential answers the challenge", "PUT /v2/main/open/app/manifests/1", true},
		{"R-LIM-005 a HEAD of a blob in public artifacts is a read and is charged", "HEAD /v2/main/open/app/blobs/sha256:00", false},
		{"R-LIM-005 a write into a repository the index does not hold is charged", "POST /v2/main/nothing/app/blobs/uploads/", false},
		{"R-LIM-005 a POST of another format can be a read and is charged", "POST /api/npm/main/open/-/npm/v1/security/advisories/bulk", false},
		{"a repository with public artifacts is read without a credential", "/api/nuget/main/open/v3/index.json", false},
		{"internal artifacts answer the challenge", "/api/nuget/main/staff/v3/flatcontainer/acme.widgets/index.json", true},
		{"private artifacts answer the challenge", "/api/npm/main/team/left-pad", true},
		{"a repository the index does not hold is charged: its decision may ask PostgreSQL first", "/api/nuget/main/nothing/v3/index.json", false},
		{"the cache view is decided on its remote repository", "/api/nuget/main/upstream~cache/v3/index.json", true},
		{"the bare repository address", "/api/nuget/main/staff", true},
		{"a path that names no repository is charged", "/api/npm/main", false},
		{"a refused spelling of the repository segment is charged", "/api/npm/main/st%61ff/x", false},
		{"a raw-file path is charged", "/files/main/staff/a.txt", false},
		{"R-STOR-009 a document read from a Maven deploy URL with properties answers the challenge as without them", "/api/maven/main/team;build.number=17/org/acme/lib/maven-metadata.xml", true},
		{"R-STOR-009 a Maven deploy URL with properties into public artifacts is read without a credential", "/api/maven/main/open;build.number=17/org/acme/lib/maven-metadata.xml", false},
		{"R-STOR-009 a key with ; of a format without matrix parameters names no repository and is charged", "/api/npm/main/team;a=b/left-pad", false},
		{"the management API is charged", "/api/v1/repositories", false},
		{"the registry's version check answers the challenge whoever asks", "/v2/", true},
		{"a registry path of private artifacts answers the challenge", "/v2/main/team/app/manifests/latest", true},
		{"a registry upload to internal artifacts answers the challenge", "/v2/main/staff/app/blobs/uploads/", true},
		{"a registry path of public artifacts is read without a credential", "/v2/main/open/app/manifests/latest", false},
		{"a registry path of a repository the index does not hold is charged", "/v2/main/nothing/app/tags/list", false},
		{"the registry's token endpoint is charged", "/v2/_token", false},
		{"the registry's catalog is charged", "/v2/_catalog", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			method, path := "GET", tc.path
			if m, p, ok := strings.Cut(tc.path, " "); ok {
				method, path = m, p
			}
			if got := challenged(httptest.NewRequest(method, path, nil)); got != tc.want {
				t.Fatalf("Challenged(%s) = %v, want %v", tc.path, got, tc.want)
			}
		})
	}
	t.Run("a replica without an installed index charges", func(t *testing.T) {
		none := ChallengedByLevels(func() LevelReader { return nil }, matrix)
		if none(httptest.NewRequest("GET", "/api/nuget/main/staff/v3/index.json", nil)) {
			t.Fatal("challenged without an index")
		}
	})
}

func TestRateLimitStage(t *testing.T) {
	token := func(id string) httpcaller.Principal {
		return httpcaller.Principal{ID: "u-" + id, Name: id, Kind: httpcaller.KindUser, Credential: httpcaller.Credential{Method: httpcaller.MethodBearer, TokenID: id}}
	}
	do := func(h http.Handler, method, path string, p httpcaller.Principal) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, asPrincipal(httptest.NewRequest(method, path, nil), p))
		return rec
	}

	t.Run("R-API-016 the burst is admitted, then 429 with Retry-After; a second token is not slowed down", func(t *testing.T) {
		h, _ := limitedChain(t, tightLimits())
		var last *httptest.ResponseRecorder
		for i := range 4 {
			last = do(h, "GET", "/api/v1/repositories", token("a"))
			if i < 3 && last.Code != 200 {
				t.Fatalf("request %d: %d", i, last.Code)
			}
		}
		if last.Code != 429 {
			t.Fatalf("4th request: %d", last.Code)
		}
		ra, err := strconv.Atoi(last.Header().Get("Retry-After"))
		if err != nil || ra < 1 {
			t.Fatalf("Retry-After = %q", last.Header().Get("Retry-After"))
		}
		if !strings.Contains(last.Body.String(), `"code":"rate_limited"`) || !strings.HasPrefix(last.Header().Get("Content-Type"), "application/problem+json") {
			t.Fatalf("%s %s", last.Header().Get("Content-Type"), last.Body.String())
		}
		if do(h, "GET", "/api/v1/repositories", token("b")).Code != 200 {
			t.Fatal("a second token was slowed down")
		}
	})

	t.Run("R-API-016 every answer carries RateLimit-Policy and RateLimit", func(t *testing.T) {
		h, _ := limitedChain(t, tightLimits())
		rec := do(h, "GET", "/api/v1/repositories", token("a"))
		pol, rl := rec.Header().Get("RateLimit-Policy"), rec.Header().Get("RateLimit")
		if !strings.HasPrefix(pol, `"read";q=`) || !strings.Contains(pol, ";w=") || !strings.HasPrefix(rl, `"read";r=`) || !strings.Contains(rl, ";t=") {
			t.Fatalf("RateLimit-Policy %q RateLimit %q", pol, rl)
		}
	})

	t.Run("R-API-016 with the defaults the policy of a read is q=200;w=4", func(t *testing.T) {
		cfg := config.APIRateLimits{
			Enabled:   true,
			Read:      config.APIRateLimitRead{RequestsPerSecond: 50, Burst: 200},
			Write:     config.APIRateLimitWrite{RequestsPerSecond: 10, Burst: 50},
			Anonymous: config.APIRateLimitAnonymous{RequestsPerSecond: 5, Burst: 20},
			Image:     config.APIRateLimitImage{RequestsPerSecond: 50, Burst: 400},

			PackageWrite: config.APIRateLimitPackageWrite{RequestsPerSecond: 10, Burst: 50},
		}
		h, _ := limitedChain(t, cfg)
		// The default policy is announced as the cluster policy; the limiter without
		// Valkey runs the fallback, whose share is the whole budget with one replica.
		if pol := do(h, "GET", "/api/v1/x", token("a")).Header().Get("RateLimit-Policy"); pol != `"read";q=200;w=4` {
			t.Fatalf("policy = %q", pol)
		}
		if pol := do(h, "POST", "/api/v1/x", token("a")).Header().Get("RateLimit-Policy"); pol != `"write";q=50;w=5` {
			t.Fatalf("policy = %q", pol)
		}
		if pol := do(h, "GET", "/api/v1/x", httpcaller.AnonymousPrincipal()).Header().Get("RateLimit-Policy"); pol != `"anonymous";q=20;w=4` {
			t.Fatalf("policy = %q", pol)
		}
	})

	t.Run("R-API-016 reads and writes are separate classes per principal", func(t *testing.T) {
		h, _ := limitedChain(t, tightLimits())
		for range 3 {
			do(h, "GET", "/api/v1/x", token("a"))
		}
		if do(h, "GET", "/api/v1/x", token("a")).Code != 429 {
			t.Fatal("reads not limited")
		}
		if do(h, "POST", "/api/v1/x", token("a")).Code != 200 {
			t.Fatal("a write was refused with the read budget used up")
		}
	})

	t.Run("R-API-016 anonymous requests are limited per client address", func(t *testing.T) {
		h, _ := limitedChain(t, tightLimits())
		from := func(addr string) *httptest.ResponseRecorder {
			rec := httptest.NewRecorder()
			r := httptest.NewRequest("GET", "/api/v1/system/ping", nil)
			r.RemoteAddr = addr + ":1234"
			h.ServeHTTP(rec, asPrincipal(r, httpcaller.AnonymousPrincipal()))
			return rec
		}
		// Without the chain's address stage every request has the zero address, so
		// this checks the class and the 429 only.
		var last *httptest.ResponseRecorder
		for range 3 {
			last = from("10.0.0.1")
		}
		if last.Code != 429 || !strings.HasPrefix(last.Header().Get("RateLimit-Policy"), `"anonymous";`) {
			t.Fatalf("%d %v", last.Code, last.Header())
		}
	})

	t.Run("R-LIM-026 in audit nothing on a protocol path is refused or limited by a class: reads, reads without a credential, writes", func(t *testing.T) {
		h, reg := limitedChain(t, tightLimits(), func(o *RateLimitOptions) { o.Limits = limitsEngine(t, limits.ModeAudit) })
		for _, tc := range []struct {
			method, path string
			p            httpcaller.Principal
		}{
			{"GET", "/api/npm/main/left-pad", token("a")},
			{"GET", "/api/npm/main/left-pad", httpcaller.AnonymousPrincipal()},
			{"PUT", "/api/npm/main/left-pad", token("w")},
			{"GET", "/files/repo/a", token("f")},
			{"GET", "/v2/web/docker/library/nginx/manifests/latest", token("v")},
		} {
			for i := range 20 {
				rec := do(h, tc.method, tc.path, tc.p)
				if rec.Code != 200 || strings.Contains(rec.Header().Get("RateLimit-Policy"), `"package_`) {
					t.Fatalf("%s %s, request %d in audit: %d %v", tc.method, tc.path, i, rec.Code, rec.Header())
				}
			}
		}
		if got := rejectedByClass(t, reg); got["package_write"] != 0 {
			t.Fatalf("refused in audit: %v", got)
		}
	})

	t.Run("R-API-016 in enforce the unsafe methods of the protocol paths have the class package_write; reads have none", func(t *testing.T) {
		h, reg := limitedChain(t, tightLimits(), func(o *RateLimitOptions) { o.Limits = limitsEngine(t, limits.ModeEnforce) })
		for _, path := range []string{"/api/npm/main/left-pad", "/files/repo/a", "/v2/web/docker/library/nginx/manifests/latest"} {
			w := token("w-" + path)
			var put *httptest.ResponseRecorder
			for range 3 {
				put = do(h, "PUT", path, w)
			}
			if put.Code != 429 || put.Header().Get("Retry-After") == "" || !strings.HasPrefix(put.Header().Get("RateLimit-Policy"), `"package_write";q=2;`) {
				t.Fatalf("3rd write to %s: %d %v", path, put.Code, put.Header())
			}
			// The management API of the same token has its own budget, and so has the next token.
			if do(h, "POST", "/api/v1/x", w).Code != 200 {
				t.Fatal("the package protocol used up the budget of the management API")
			}
			if do(h, "PUT", path, token("other-"+path)).Code != 200 {
				t.Fatal("a second token was slowed down")
			}
		}
		// A read is counted by the figures of the download limits, which this index leaves unlimited, and by no class.
		for range 10 {
			if rec := do(h, "GET", "/api/npm/main/left-pad", token("r")); rec.Code != 200 || strings.Contains(rec.Header().Get("RateLimit-Policy"), `"package_`) {
				t.Fatalf("a read in enforce: %d %v", rec.Code, rec.Header())
			}
		}
		if got := rejectedByClass(t, reg)["package_write"]; got != 3 {
			t.Fatalf("quader_api_rate_limited_total{class=package_write} = %v, want 3", got)
		}
	})

	t.Run("R-API-016 R-LIM-001 package_write is keyed by the subject: a user's tokens share one bucket", func(t *testing.T) {
		h, _ := limitedChain(t, tightLimits(), func(o *RateLimitOptions) { o.Limits = limitsEngine(t, limits.ModeEnforce) })
		alice := func(tok string) httpcaller.Principal {
			return httpcaller.Principal{ID: "u-alice", Name: "alice", Kind: httpcaller.KindUser, Credential: httpcaller.Credential{Method: httpcaller.MethodBearer, TokenID: tok}}
		}
		for i := range 2 {
			do(h, "PUT", "/api/npm/main/left-pad", alice("t"+strconv.Itoa(i)))
		}
		if do(h, "PUT", "/api/npm/main/left-pad", alice("t9")).Code != 429 {
			t.Fatal("a third token of the same user has a bucket of its own")
		}
	})

	t.Run("R-LIM-005 without the engine of the download limits nothing on a protocol path is limited here", func(t *testing.T) {
		h, _ := limitedChain(t, tightLimits())
		for range 10 {
			if rec := do(h, "PUT", "/api/npm/main/left-pad", token("a")); rec.Code != 200 || rec.Header().Get("RateLimit") != "" {
				t.Fatalf("%d %v", rec.Code, rec.Header())
			}
			if rec := do(h, "GET", "/ui/index.html", token("a")); rec.Code != 200 || rec.Header().Get("RateLimit") != "" {
				t.Fatalf("%d %v", rec.Code, rec.Header())
			}
		}
	})

	t.Run("R-API-016 exempt_admins lets an administrator pass; enabled=false turns the limits off", func(t *testing.T) {
		cfg := tightLimits()
		cfg.ExemptAdmins = true
		h, _ := limitedChain(t, cfg, func(o *RateLimitOptions) {
			o.IsAdmin = func(r *http.Request) bool { return httpcaller.PrincipalFrom(r.Context()).Name == "root" }
		})
		for range 10 {
			if do(h, "GET", "/api/v1/x", token("root")).Code != 200 {
				t.Fatal("an administrator was limited")
			}
		}
		off := tightLimits()
		off.Enabled = false
		h2, _ := limitedChain(t, off)
		for range 10 {
			if do(h2, "GET", "/api/v1/x", token("a")).Code != 200 {
				t.Fatal("limits are off")
			}
		}
	})

	t.Run("R-API-016 refusals are counted by class", func(t *testing.T) {
		h, reg := limitedChain(t, tightLimits())
		for range 5 {
			do(h, "GET", "/api/v1/x", token("a"))
		}
		if got := rejectedByClass(t, reg); got["read"] != 2 || got["write"] != 0 {
			t.Fatalf("rejected = %v, want read 2", got)
		}
	})

	t.Run("R-API-017 /api/v1/ answers carry the security headers", func(t *testing.T) {
		h, _ := limitedChain(t, tightLimits())
		rec := do(h, "GET", "/api/v1/x", token("a"))
		if rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Referrer-Policy") != "no-referrer" ||
			rec.Header().Get("Content-Security-Policy") != "default-src 'none'; frame-ancestors 'none'" {
			t.Fatalf("%v", rec.Header())
		}
		if ui := do(h, "GET", "/ui/", token("a")); ui.Header().Get("Content-Security-Policy") != "" {
			t.Fatal("the API headers leak onto the UI")
		}
	})

	t.Run("R-UI-213 /api/v1/ answers name the web interface's build, other answers do not", func(t *testing.T) {
		ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) })
		h := EdgeStage(nil, nil, "0123456789abcdef")(ok)
		if got := do(h, "GET", "/api/v1/x", token("a")).Header().Get(HeaderBuild); got != "0123456789abcdef" {
			t.Fatalf("%s = %q", HeaderBuild, got)
		}
		if got := do(h, "GET", "/ui/", token("a")).Header().Get(HeaderBuild); got != "" {
			t.Fatalf("the build leaks onto the UI's documents: %q", got)
		}
		// A binary without the web build names none.
		if got := do(EdgeStage(nil, nil, "")(ok), "GET", "/api/v1/x", token("a")).Header().Values(HeaderBuild); len(got) != 0 {
			t.Fatalf("no build, yet %s = %q", HeaderBuild, got)
		}
	})

	t.Run("R-API-018 a preflight is answered before it counts against a limit", func(t *testing.T) {
		h, _ := limitedChain(t, tightLimits())
		for range 20 {
			rec := httptest.NewRecorder()
			r := httptest.NewRequest("OPTIONS", "/api/v1/repositories", nil)
			r.Header.Set("Origin", "https://portal.example.com")
			r.Header.Set("Access-Control-Request-Method", "GET")
			h.ServeHTTP(rec, asPrincipal(r, httpcaller.AnonymousPrincipal()))
			if rec.Code != 204 {
				t.Fatalf("preflight: %d", rec.Code)
			}
		}
		if do(h, "GET", "/api/v1/system/ping", httpcaller.AnonymousPrincipal()).Code != 200 {
			t.Fatal("preflights used up the anonymous budget")
		}
	})
}

// R-LIM-005, R-API-025: a GET or HEAD of the UI's content route is the /files/ download of its repository and is charged as one:
// the stage puts the session's charge, addressed to the repository, into the handler's context and counts the body's bytes, with
// the general limits on and off. A PUT of the content route stays a request of the management API. In-memory counters, 2 KiB.
func TestR_LIM_005_AContentRouteDownloadIsChargedAsAFilesDownload(t *testing.T) {
	alice := httpcaller.Principal{
		ID: "u-alice", Name: "alice", Kind: httpcaller.KindUser,
		Credential: httpcaller.Credential{Method: httpcaller.MethodSession, SessionID: "s-1"},
	}
	const content = "/api/v1/projects/web/repositories/generic/content/dist/app.tar"
	body := strings.Repeat("x", 2048)
	for _, general := range []bool{true, false} {
		cfg := tightLimits()
		cfg.Enabled = general
		var got []*limits.Charge
		reg := prometheus.NewRegistry()
		ls, err := kv.NewLimiterSet(kv.LimiterOptions{Registry: reg})
		if err != nil {
			t.Fatal(err)
		}
		limit, err := NewRateLimit(RateLimitOptions{Config: cfg, Limiters: ls, Registry: reg, Limits: limitsEngine(t, limits.ModeEnforce)})
		if err != nil {
			t.Fatal(err)
		}
		h := limit(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got = append(got, limits.FromContext(r.Context()))
			if r.Method == http.MethodGet {
				_, _ = w.Write([]byte(body))
			}
		}))
		for _, method := range []string{"GET", "HEAD", "PUT"} {
			got = nil
			h.ServeHTTP(httptest.NewRecorder(), asPrincipal(httptest.NewRequest(method, content, nil), alice))
			c := got[0]
			if method == "PUT" {
				if c != nil {
					t.Fatalf("general limits %v: a PUT of the content route was charged by the download limits", general)
				}
				continue
			}
			if c == nil {
				t.Fatalf("general limits %v: %s of the content route reached the handler without a charge", general, method)
			}
			want := limits.Subject{Kind: limits.KindUser, Ref: "u-alice", Credential: "session"}
			if c.Subject.Kind != want.Kind || c.Subject.Ref != want.Ref || c.Subject.Credential != want.Credential ||
				c.Addressed != (qname.Repo{Project: "web", Key: "generic"}) {
				t.Fatalf("general limits %v, %s: subject %+v, addressed %v", general, method, c.Subject, c.Addressed)
			}
			if cached, _ := c.Totals(); method == "GET" && cached != int64(len(body)) {
				t.Fatalf("general limits %v: %d cached bytes counted, want %d", general, cached, len(body))
			}
		}
	}
}

// R-LIM-020: a RateLimit member of the download limits with nothing left tells the wait of the answer's Retry-After, so its t keeps the
// longest wait the path's format declares (R-NUGET-002, R-ANS-007, R-CONAN-010): 30 s for NuGet, Ansible Galaxy and Conan, the true wait for a format
// that declares none and for /files/. It holds for the figure stage 7 refuses with, for a figure the handler's download meets, for
// the request figures, for the class of an upload and for an endpoint's class; a member with requests left keeps the end of its window.
// In-memory counters, a fixed clock, no body.
func TestR_LIM_020_TheRateLimitFieldKeepsTheLongestWaitOfThePathsFormat(t *testing.T) {
	at := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	alice := httpcaller.Principal{
		ID: "u-alice", Name: "alice", Kind: httpcaller.KindUser,
		Credential: httpcaller.Credential{Method: httpcaller.MethodBearer, TokenID: "t-1"},
	}
	// A class of three requests in a window of 120 s, longer than the 30 s; the clock stands at the window's begin.
	const rate, burst = 0.025, 3
	clock := func() time.Time { return at }
	stage := func(t *testing.T, fig limits.Figure, limit int64) (*limits.Engine, http.Handler) {
		t.Helper()
		var f limits.Figures
		f[fig] = limit
		x := limits.NewIndex(limits.Snapshot{
			Profiles: []limits.Profile{{ID: "p-one", Key: "one", Name: "one", Figures: f}},
			Rules: []limits.Rule{{
				ID: "r-user", Place: limits.InstancePlace(), WhoKind: limits.WhoEvery, WhoRef: limits.EveryUser, Profile: "one",
			}},
			Settings: limits.Settings{Mode: limits.ModeEnforce, BlockSeconds: 900, Version: 1},
		})
		e := limits.NewEngine(limits.Options{
			Store: kv.NewMemoryLimits(), Index: func() *limits.Index { return x }, Replica: "r1", LeaseTTL: time.Minute,
			Share: func() int { return 1 }, Now: clock,
		})
		reg := prometheus.NewRegistry()
		ls, err := kv.NewLimiterSet(kv.LimiterOptions{Registry: reg, Now: clock})
		if err != nil {
			t.Fatal(err)
		}
		cfg := tightLimits()
		cfg.PackageWrite = config.APIRateLimitPackageWrite{RequestsPerSecond: rate, Burst: burst}
		s, err := NewRateLimit(RateLimitOptions{Config: cfg, Limiters: ls, Registry: reg, Limits: e})
		if err != nil {
			t.Fatal(err)
		}
		return e, s(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if err := e.Admit(r.Context(), limits.FromContext(r.Context())); err != nil {
				w.WriteHeader(http.StatusTooManyRequests)
			}
		}))
	}
	// spend ends one request of the caller with what add charges it and flushes it to the counters.
	spend := func(t *testing.T, e *limits.Engine, add func(*limits.Charge)) {
		t.Helper()
		c := e.Begin(httplimit.CallerOfPrincipal(t.Context(), alice, false), qname.Repo{})
		add(c)
		e.Finish(c)
		e.Flush(t.Context())
	}
	// member is the RateLimit member of the figure in the last of n answers on the path, which is a GET unless a method stands before it.
	member := func(t *testing.T, h http.Handler, path, figure string, n int) string {
		t.Helper()
		var rec *httptest.ResponseRecorder
		method, path := http.MethodGet, path
		if m, p, ok := strings.Cut(path, " "); ok {
			method, path = m, p
		}
		for range n {
			rec = httptest.NewRecorder()
			h.ServeHTTP(rec, asPrincipal(httptest.NewRequest(method, path, nil), alice))
		}
		for _, v := range rec.Header().Values("RateLimit") {
			if strings.HasPrefix(v, `"`+figure+`"`) {
				return v
			}
		}
		t.Fatalf("%s: no RateLimit member of %s in %q (status %d)", path, figure, rec.Header().Values("RateLimit"), rec.Code)
		return ""
	}
	for _, p := range []struct {
		path   string
		capped bool
	}{
		{"/api/nuget/web/nuget-local/index.json", true},
		{"/api/ansible/web/ansible-local/api/", true},
		{"/api/npm/web/npm-local/left-pad", false},
		{"/files/web/nuget-local/a.nupkg", false},
	} {
		wait := func(whole string) string {
			if p.capped {
				return "30"
			}
			return whole
		}
		t.Run(p.path, func(t *testing.T) {
			e, h := stage(t, limits.RefusedPerHour, 1)
			for range 2 {
				spend(t, e, func(c *limits.Charge) { c.MarkRefused() })
			}
			e.Flush(t.Context()) // sets the marker of the block found due
			if got, want := member(t, h, p.path, "refused-hour", 1), `"refused-hour";r=0;t=`+wait("900"); got != want {
				t.Errorf("a block at stage 7: %q, want %q", got, want)
			}
			e, h = stage(t, limits.CachedBytesPerHour, 10)
			spend(t, e, func(c *limits.Charge) { c.AddCached(10) })
			if got, want := member(t, h, p.path, "cached-hour", 1), `"cached-hour";r=0;t=`+wait("3600"); got != want {
				t.Errorf("a figure met by the download: %q, want %q", got, want)
			}
			_, h = stage(t, limits.RequestsPerHour, 2)
			if got, want := member(t, h, p.path, "requests-hour", 1), `"requests-hour";r=1;t=3600`; got != want {
				t.Errorf("requests left: %q, want %q", got, want)
			}
			if got, want := member(t, h, p.path, "requests-hour", 2), `"requests-hour";r=0;t=`+wait("3600"); got != want {
				t.Errorf("no request left: %q, want %q", got, want)
			}
			_, h = stage(t, limits.RequestsPerHour, 1000)
			if got, want := member(t, h, "PUT "+p.path, "package_write", burst-1), `"package_write";r=1;t=120`; got != want {
				t.Errorf("an upload with one left: %q, want %q", got, want)
			}
			if got, want := member(t, h, "PUT "+p.path, "package_write", 2), `"package_write";r=0;t=`+wait("120"); got != want {
				t.Errorf("an upload refused: %q, want %q", got, want)
			}
			ls, err := kv.NewLimiterSet(kv.LimiterOptions{Now: clock})
			if err != nil {
				t.Fatal(err)
			}
			h = NewEndpointRateLimit(EndpointRateLimitOptions{
				Endpoint: "customers", Class: "external", Limit: config.EndpointRateLimit{RequestsPerSecond: rate, Burst: burst, Key: "principal"},
				Limiter: ls.NewLimiter(EndpointLimiterName("external"), kv.ScopeCluster, rate, burst),
			})(http.NotFoundHandler())
			if got, want := member(t, h, p.path, "endpoint:external", burst+1), `"endpoint:external";r=0;t=`+wait("120"); got != want {
				t.Errorf("a request an endpoint's class refused: %q, want %q", got, want)
			}
		})
	}
}
