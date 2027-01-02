//go:build integration

package repository

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/api/v1/apitest"
	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// claimsAccess is the decision point of this test, small enough to read: the
// shared step of the API asks it for read and manage on a repository, the claims
// handler asks it whether the caller holds repositories:write-config or
// repositories:read-config, and claimsDecider whether it holds manage.
//
//	admin  manage on every repository, repositories:write-config and identities:read
//	lead   manage, no write-config
//	config repositories:read-config and read, no manage
//	reader read only
//	other  nothing: the repository does not exist for it
type claimsAccess struct{}

// claimsAdminID is the principal the test's authentication gives admin.
const claimsAdminID = "0198a000-0000-7000-8000-00000000000a"

func nameOf(ctx context.Context) string { return httpcaller.PrincipalFrom(ctx).Name }

func (claimsAccess) Require(ctx context.Context, permission string) error {
	switch {
	case (permission == string(authz.RepositoriesWrite) || permission == string(authz.IdentitiesRead)) && nameOf(ctx) == "admin",
		permission == string(authz.RepositoriesRead) && nameOf(ctx) == "config":
		return nil
	}
	return errs.E(errs.Forbidden, errs.CodeForbidden, "The operation is not permitted.")
}

func (a claimsAccess) Holds(ctx context.Context, permission string) (bool, error) {
	return a.Require(ctx, permission) == nil, nil
}

func (claimsAccess) RequireAction(ctx context.Context, c authz.Coordinate) error {
	name := nameOf(ctx)
	switch {
	case name == "":
		return errs.E(errs.Unauthenticated, errs.CodeUnauthenticated, "credentials required", errs.WithChallenge("Bearer"))
	case name == "other":
		return errs.E(errs.NotFound, errs.CodeNotFound, "not found")
	case c.Actions[0] == authz.Manage && !claimsManager(name):
		return errs.E(errs.Forbidden, errs.CodeForbidden, "The operation is not permitted.")
	}
	return nil
}

func claimsManager(name string) bool { return name == "admin" || name == "lead" }

// claimsDecider answers the one question the read of the claims asks the decision point: does the caller hold manage. Any other
// question ends the test, a decision that would audit a refusal included.
type claimsDecider struct{ authz.Decider }

func (claimsDecider) Begin(context.Context, authz.Subject, ...qname.Repo) (*authz.Index, error) {
	return nil, nil
}

// Know leaves the request on its index, as the engine does with one that holds the key.
func (claimsDecider) Know(_ context.Context, idx *authz.Index, _ authz.Subject, _ qname.Repo) (*authz.Index, error) {
	return idx, nil
}

// RecordRefused drops the refusal of a global claim: the audit of it is tested in the area api, with a replica (Q-AUTHZ-15550).
func (claimsDecider) RecordRefused(context.Context, *authz.Index, authz.Subject, audit.RefusedChange) {
}

func (claimsDecider) CheckOn(_ *authz.Index, sub authz.Subject, items []authz.CheckItem) ([]bool, error) {
	out := make([]bool, len(items))
	for i, it := range items {
		out[i] = it.Action == authz.Manage && claimsManager(sub.Name)
	}
	return out, nil
}

type claimsServer struct {
	t   *testing.T
	url string
	rep *replica
}

// at is the claimsServer as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (s *claimsServer) at(t *testing.T) *claimsServer {
	if s == nil {
		return nil
	}
	c := *s
	c.t = t
	c.rep = s.rep.at(t)
	return &c
}

func (e *env) serveClaims(rep *replica) *claimsServer {
	t := e.t
	url := "http://" + testenv.FreeAddr(t) // an address no other listener of the process was handed (F-047)
	doc, err := v1.LoadDocument(v1.EmbeddedYAML())
	if err != nil {
		t.Fatal(err)
	}
	router := httpserver.NewClientRouter()
	v1.New(v1.Options{
		Document: doc, Identity: v1.Identity{Replica: "claims", Role: "web"}, Ready: func() bool { return true },
		Access: claimsAccess{},
		API: v1.Services{Config: config.API{
			PageSizeDefault: 50, PageSizeMax: 500, IdempotencyRetention: time.Hour,
			MaxRequestBodyBytes: config.MiB, MaxConfigurationBodyBytes: 4 * config.MiB,
		}},
		Repositories: v1.RepositoryServices{Service: rep.svc, Authz: claimsDecider{}},
	}).Register(router)
	resolver, err := httpserver.NewResolver(nil, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	authenticate := func(r *http.Request) (httpcaller.Principal, error) {
		h := r.Header.Get("Authorization")
		if h == "" {
			return httpcaller.AnonymousPrincipal(), nil
		}
		name := strings.TrimPrefix(h, "Bearer ")
		return httpcaller.Principal{
			Kind: httpcaller.KindUser, ID: "0198a000-0000-7000-8000-00000000000" + string(name[0]), Name: name,
			Credential: httpcaller.Credential{Method: httpcaller.MethodBearer, TokenID: "test-" + name},
		}, nil
	}
	chain := httpserver.Chain{Router: router, Resolver: resolver, Authenticate: httpcaller.Stage(authenticate), Replica: "claims", ReplicaHeader: httpserver.ReplicaAlways}
	val := apitest.New(t, v1.EmbeddedYAML())
	srv, err := httpserver.NewServer(httpserver.ServerConfig{
		Name: "client", Addr: strings.TrimPrefix(url, "http://"), Handler: val.Handler(t, chain.Handler()), Log: quiet,
		ReadHeaderTimeout: 10 * time.Second, IdleTimeout: time.Minute, MaxHeaderBytes: 1 << 20,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Bind(); err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve() }()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	})
	return &claimsServer{t: t, url: url, rep: rep}
}

type answer struct {
	status int
	header http.Header
	body   []byte
}

func (a answer) json(t *testing.T) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(a.body, &m); err != nil {
		t.Fatalf("answer %d is not a JSON object: %v\n%s", a.status, err, a.body)
	}
	return m
}

// claims are the claims of a 200; any other answer, and one without the member, ends the subtest with what was answered.
func (a answer) claims(t *testing.T) []any {
	t.Helper()
	claims, ok := a.json(t)["claims"].([]any)
	if a.status != 200 || !ok {
		t.Fatalf("%d %.300s, want 200 with the claims", a.status, a.body)
	}
	return claims
}

func (s *claimsServer) do(user, method, path, body string, hdr ...string) answer {
	s.t.Helper()
	var rd io.Reader
	if body != "" {
		rd = bytes.NewReader([]byte(body))
	}
	req, err := http.NewRequest(method, s.url+path, rd)
	if err != nil {
		s.t.Fatal(err)
	}
	if user != "" {
		req.Header.Set("Authorization", "Bearer "+user)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	res, err := (&http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return answer{status: res.StatusCode, header: res.Header, body: b}
}

func TestClaimsAPI(t *testing.T) {
	e := newEnv(t)
	rep := e.newReplica("claims-http", replicaOpts{poll: 300 * time.Millisecond, catalog: pkgCatalog(), audited: true})
	rep.mustCreate("npm-local", "local", "pkgfmt", `"local":{"packageOwnership":"enforce"}`)
	srv := e.serveClaims(rep)
	const path = "/api/v1/projects/it/repositories/npm-local/claims"

	t.Run("R-REPO-023 GET answers the claims with ETag claims_version", func(t *testing.T) {
		srv := srv.at(t)
		a := srv.do("lead", "GET", path, "")
		if a.status != 200 || a.header.Get("ETag") != `"1"` {
			t.Fatalf("%d %q %s", a.status, a.header.Get("ETag"), a.body)
		}
		if claims := a.claims(t); len(claims) != 0 {
			t.Fatalf("claims = %v", claims)
		}
		if a := srv.do("lead", "GET", path, "", "If-None-Match", `"1"`); a.status != 304 {
			t.Fatalf("If-None-Match: %d", a.status)
		}
	})
	t.Run("R-REPO-023 a caller who cannot read the repository gets 404, an anonymous one 401", func(t *testing.T) {
		srv := srv.at(t)
		if a := srv.do("other", "GET", path, ""); a.status != 404 {
			t.Fatalf("%d %s", a.status, a.body)
		}
		if a := srv.do("", "GET", path, ""); a.status != 401 {
			t.Fatalf("%d", a.status)
		}
	})
	t.Run("R-REPO-023 R-API-012 PUT without If-Match answers 428 and changes no claim", func(t *testing.T) {
		srv := srv.at(t)
		e := e.at(t)
		a := srv.do("lead", "PUT", path, `{"claims":[{"pattern":"@acme/*"}]}`)
		if a.status != 428 || a.json(t)["code"] != "precondition_required" {
			t.Fatalf("%d %s", a.status, a.body)
		}
		if n := e.scalar(`SELECT count(*) FROM namespace_claims`); n != 0 {
			t.Fatalf("%d claims", n)
		}
	})
	t.Run("R-REPO-023 manage is enough for a members claim: 200 with the new tag", func(t *testing.T) {
		srv := srv.at(t)
		a := srv.do("lead", "PUT", path, `{"claims":[{"pattern":"@acme/*"}]}`, "If-Match", `"1"`)
		if a.status != 200 || a.header.Get("ETag") != `"2"` {
			t.Fatalf("%d %q %s", a.status, a.header.Get("ETag"), a.body)
		}
		m, claims := a.json(t), a.claims(t)
		if len(claims) != 1 {
			t.Fatalf("claims = %v, want one", claims)
		}
		first, _ := claims[0].(map[string]any)
		if first["pattern"] != "@acme/*" || first["scope"] != "members" || first["source"] != "manual" {
			t.Fatalf("claims = %v", claims)
		}
		if w, ok := m["warnings"].([]any); !ok || len(w) != 0 {
			t.Fatalf("warnings = %v", m["warnings"])
		}
	})
	t.Run("R-REPO-023 a stale If-Match answers 412 with currentEtag", func(t *testing.T) {
		srv := srv.at(t)
		a := srv.do("lead", "PUT", path, `{"claims":[{"pattern":"@acme/*"}]}`, "If-Match", `"1"`)
		m := a.json(t)
		if a.status != 412 || m["currentEtag"] != `"2"` {
			t.Fatalf("%d %s", a.status, a.body)
		}
	})
	t.Run("R-REPO-023 a global claim without repositories:write-config is 403, with it 200; manage alone keeps the same pattern as members", func(t *testing.T) {
		srv := srv.at(t)
		body := `{"claims":[{"pattern":"@acme/*","scope":"global"}]}`
		if a := srv.do("lead", "PUT", path, body, "If-Match", `"2"`); a.status != 403 {
			t.Fatalf("lead: %d %s", a.status, a.body)
		}
		if a := srv.do("reader", "PUT", path, body, "If-Match", `"2"`); a.status != 403 {
			t.Fatalf("reader: %d %s", a.status, a.body)
		}
		a := srv.do("admin", "PUT", path, body, "If-Match", `"2"`)
		if a.status != 200 || a.header.Get("ETag") != `"3"` {
			t.Fatalf("admin: %d %q %s", a.status, a.header.Get("ETag"), a.body)
		}
		// The same pattern as a members claim, written by the manager with the current tag:
		// narrowing a global claim is a global change and needs the permission as well.
		if a := srv.do("lead", "PUT", path, `{"claims":[{"pattern":"@acme/*"}]}`, "If-Match", `"3"`); a.status != 403 {
			t.Fatalf("lead narrowing: %d %s", a.status, a.body)
		}
		if a := srv.do("admin", "PUT", path, `{"claims":[{"pattern":"@acme/*"}]}`, "If-Match", `"3"`); a.status != 200 {
			t.Fatalf("admin narrowing: %d %s", a.status, a.body)
		}
		if a := srv.do("lead", "PUT", path, `{"claims":[{"pattern":"@acme/*"},{"pattern":"left-*"}]}`, "If-Match", `"4"`); a.status != 200 {
			t.Fatalf("lead members claims: %d %s", a.status, a.body)
		}
	})
	t.Run("R-REPO-023 an automatic claim moves the tag: the PUT with the tag read before answers 412 with the new one", func(t *testing.T) {
		srv := srv.at(t)
		rep := rep.at(t)
		before := srv.do("lead", "GET", path, "").header.Get("ETag")
		if _, err := rep.autoClaim("npm-local", "fresh-name"); err != nil {
			t.Fatal(err)
		}
		a := srv.do("lead", "PUT", path, `{"claims":[]}`, "If-Match", before)
		m := a.json(t)
		now := srv.do("lead", "GET", path, "").header.Get("ETag")
		if a.status != 412 || m["currentEtag"] != now || now == before {
			t.Fatalf("%d %s (tag before %s, now %s)", a.status, a.body, before, now)
		}
	})
	t.Run("R-REPO-023 R-API-009 an invalid pattern is 422 at its field, an unknown member 400", func(t *testing.T) {
		srv := srv.at(t)
		tag := srv.do("lead", "GET", path, "").header.Get("ETag")
		a := srv.do("lead", "PUT", path, `{"claims":[{"pattern":"a*b"}]}`, "If-Match", tag)
		m := a.json(t)
		if a.status != 422 || m["code"] != "validation_failed" || !strings.Contains(string(a.body), `"reason":"pattern"`) {
			t.Fatalf("%d %s", a.status, a.body)
		}
		if a := srv.do("lead", "PUT", path, `{"claim":[]}`, "If-Match", tag); a.status != 400 {
			t.Fatalf("%d %s", a.status, a.body)
		}
		if a := srv.do("lead", "PUT", path, `{"claims":[{"pattern":"x","scope":"galactic"}]}`, "If-Match", tag); a.status != 422 {
			t.Fatalf("%d %s", a.status, a.body)
		}
	})
	t.Run("R-REPO-023 a claim takes a name of 1024 bytes and no more", func(t *testing.T) {
		srv := srv.at(t)
		tag := srv.do("lead", "GET", path, "").header.Get("ETag")
		body := func(n int) string {
			return `{"claims":[{"pattern":"@acme/*"},{"pattern":"` + strings.Repeat("n", n) + `"}]}`
		}
		if a := srv.do("lead", "PUT", path, body(1025), "If-Match", tag); a.status != 422 {
			t.Fatalf("1025 bytes: %d %s", a.status, a.body)
		}
		if a := srv.do("lead", "PUT", path, body(1024), "If-Match", tag); a.status != 200 {
			t.Fatalf("1024 bytes: %d %s", a.status, a.body)
		}
	})
	t.Run("R-REPO-023 the read counts the automatic claims and lists them only when asked, each form with its tag", func(t *testing.T) {
		srv := srv.at(t)
		plain, full := srv.do("lead", "GET", path, ""), srv.do("lead", "GET", path+"?include=auto", "")
		for name, a := range map[string]answer{"the default": plain, "include=auto": full} {
			auto, _ := a.json(t)["auto"].(map[string]any)
			if a.status != 200 || auto["count"] != 1.0 || auto["limit"] != float64(repository.MaxAutoClaims) {
				t.Errorf("%s: %d %v, want one automatic claim of at most %d", name, a.status, auto, repository.MaxAutoClaims)
			}
		}
		if strings.Contains(string(plain.body), "fresh-name") || !strings.Contains(string(full.body), `"pattern":"fresh-name","source":"auto"`) {
			t.Errorf("fresh-name is listed only with include=auto:\n%s\n%s", plain.body, full.body)
		}
		tag := plain.header.Get("ETag")
		autoTag := strings.TrimSuffix(tag, `"`) + `-auto"`
		if got := full.header.Get("ETag"); got != autoTag {
			t.Errorf("the tag with include=auto is %s, want %s", got, autoTag)
		}
		if a := srv.do("lead", "GET", path+"?include=auto", "", "If-None-Match", tag); a.status != 200 {
			t.Errorf("include=auto with the default form's tag: %d, want 200", a.status)
		}
		if a := srv.do("lead", "GET", path+"?include=auto", "", "If-None-Match", autoTag); a.status != 304 {
			t.Errorf("include=auto with its own tag: %d, want 304", a.status)
		}
		readerTag := strings.TrimSuffix(tag, `"`) + `-reader-auto"`
		if a := srv.do("reader", "GET", path+"?include=auto", ""); a.status != 200 || a.header.Get("ETag") != readerTag {
			t.Errorf("a reader with include=auto: %d %s, want the tag %s", a.status, a.header.Get("ETag"), readerTag)
		}
		if a := srv.do("lead", "PUT", path, `{"claims":[]}`, "If-Match", readerTag); a.status != 412 {
			t.Errorf("PUT with the reader's tag: %d, want 412", a.status)
		}
	})
	t.Run("R-REPO-023 removeAuto drops an automatic claim and keeps the manual set, on the tag of the read that listed it", func(t *testing.T) {
		srv := srv.at(t)
		e := e.at(t)
		tag := srv.do("lead", "GET", path+"?include=auto", "").header.Get("ETag")
		a := srv.do("lead", "PUT", path, `{"claims":[{"pattern":"@acme/*"}],"removeAuto":["fresh-name"]}`, "If-Match", tag)
		if a.status != 200 {
			t.Fatalf("%d %s", a.status, a.body)
		}
		if n := e.scalar(`SELECT count(*) FROM namespace_claims WHERE pattern = 'fresh-name'`); n != 0 {
			t.Fatal("the automatic claim remains")
		}
	})
	t.Run("R-REPO-023 a reservation's owners go to who manages the repository or reads its configuration, never to a plain reader", func(t *testing.T) {
		srv := srv.at(t)
		e := e.at(t)
		e.exec(`INSERT INTO principal (id, kind, name) VALUES (gen_random_uuid(), 'group', 'team-web'), ($1, 'user', 'admin')`, claimsAdminID)
		put := srv.do("admin", "PUT", path, `{"claims":[{"pattern":"@acme/*","reservation":{"owners":["group:team-web"]}}]}`, "If-Match", "*")
		tag := put.header.Get("ETag")
		if put.status != 200 || !strings.Contains(string(put.body), `"owner":"group:team-web"`) {
			t.Fatalf("PUT: %d %s", put.status, put.body)
		}
		for _, who := range []string{"admin", "lead", "config"} {
			a := srv.do(who, "GET", path, "")
			for _, want := range []string{`"owner":"group:team-web"`, `"display":"team-web"`, `"addedBy":"user:admin"`} {
				if a.status != 200 || a.header.Get("ETag") != tag || !strings.Contains(string(a.body), want) {
					t.Errorf("%s: %d %q %s, want %s and the tag %s", who, a.status, a.header.Get("ETag"), a.body, want, tag)
				}
			}
		}
		readerTag := strings.TrimSuffix(tag, `"`) + `-reader"`
		a := srv.do("reader", "GET", path, "")
		claims := a.claims(t)
		if len(claims) != 1 {
			t.Fatalf("reader: %s, want one claim", a.body)
		}
		claim, _ := claims[0].(map[string]any)
		res, _ := claim["reservation"].(map[string]any)
		if owners, has := res["owners"]; !has || owners != nil || claim["pattern"] != "@acme/*" || strings.Contains(string(a.body), "team-web") ||
			strings.Contains(string(a.body), "user:admin") {
			t.Errorf("reader: %s, want the pattern and a reservation with owners null", a.body)
		}
		// The tag of the full form, as after the loss of a right, is no 304 on the reduced one.
		if a := srv.do("reader", "GET", path, "", "If-None-Match", tag); a.status != 200 || a.header.Get("ETag") != readerTag {
			t.Errorf("reader with the full form's tag: %d %q, want 200 and the tag %s", a.status, a.header.Get("ETag"), readerTag)
		}
		if a := srv.do("reader", "GET", path, "", "If-None-Match", readerTag); a.status != 304 {
			t.Errorf("reader with its own tag: %d, want 304", a.status)
		}
		if a := srv.do("lead", "GET", path, "", "If-None-Match", readerTag); a.status != 200 {
			t.Errorf("a manager with the reader's tag: %d, want 200 with the owners", a.status)
		}
		if a := srv.do("lead", "PUT", path, `{"claims":[]}`, "If-Match", readerTag); a.status != 412 {
			t.Errorf("PUT with the reader's tag: %d %s, want 412", a.status, a.body)
		}
		// A removed reservation takes its owners along.
		if a := srv.do("lead", "PUT", path, `{"claims":[]}`, "If-Match", tag); a.status != 200 {
			t.Errorf("PUT without the reservation: %d %s", a.status, a.body)
		}
		if claims, owners := e.scalar(`SELECT count(*) FROM namespace_claims WHERE pattern = '@acme/*'`), e.scalar(`SELECT count(*) FROM namespace_claim_owners`); claims != 0 || owners != 0 {
			t.Errorf("%d claims and %d owners are left of the removed reservation", claims, owners)
		}
	})
	t.Run("R-REPO-023 an account of another project answers as a missing one to a manager without identities:read", func(t *testing.T) {
		srv := srv.at(t)
		e := e.at(t)
		e.exec(`INSERT INTO project (id, key, display_name) VALUES (gen_random_uuid(), 'shop', 'shop') ON CONFLICT (key) DO NOTHING`)
		e.exec(`WITH a AS (INSERT INTO principal (id, kind, name) VALUES (gen_random_uuid(), 'service_account', 'shop/bot') RETURNING id)
		        INSERT INTO service_account (principal_id, project_id) SELECT a.id, p.id FROM a, project p WHERE p.key = 'shop'`)
		reserve := func(who, account string) string {
			a := srv.do(who, "PUT", path, `{"claims":[{"pattern":"@new/*","reservation":{"owners":["sa:shop/`+account+`"]}}]}`, "If-Match", "*")
			if a.status != 422 {
				t.Fatalf("%s reserves for sa:shop/%s: %d %s", who, account, a.status, a.body)
			}
			raw, _ := json.Marshal(a.json(t)["errors"])
			return strings.ReplaceAll(string(raw), account, "<account>")
		}
		if existing, missing := reserve("lead", "bot"), reserve("lead", "ghost"); existing != missing || !strings.Contains(existing, `"unknown"`) {
			t.Errorf("lead: an existing account answers %s, a missing one %s", existing, missing)
		}
		if got := reserve("admin", "bot"); !strings.Contains(got, `"outside_project"`) {
			t.Errorf("admin, who holds identities:read: %s, want outside_project", got)
		}
	})
	t.Run("R-REPO-023 as many claims as a repository holds, of the longest patterns, are one write, recorded in parts", func(t *testing.T) {
		srv, rep, e := srv.at(t), rep.at(t), e.at(t)
		rep.mustCreate("npm-many", "local", "pkgfmt", "")
		claims := make([]string, repository.MaxClaims)
		for i := range claims {
			n := fmt.Sprintf("n-%04d-", i)
			claims[i] = `{"pattern":"` + n + strings.Repeat("x", repository.MaxClaimPatternLength-len(n)) + `"}`
		}
		const many = "/api/v1/projects/it/repositories/npm-many/claims"
		a := srv.do("lead", "PUT", many, `{"claims":[`+strings.Join(claims, ",")+`]}`, "If-Match", "*")
		if a.status != 200 {
			t.Fatalf("PUT: %d %.300s", a.status, a.body)
		}
		if got := srv.do("lead", "GET", many, "").claims(t); len(got) != len(claims) {
			t.Errorf("the read lists %d claims, want %d", len(got), len(claims))
		}
		const events = `FROM audit_event WHERE action = 'repository.claims_changed' AND repository = 'it/npm-many'`
		for what, want := range map[string]int64{
			`count(*) ` + events: 3,
			`count(DISTINCT details->'claimsVersion') ` + events:                                                 1,
			`count(DISTINCT details->'part') ` + events + ` AND (details->>'part')::int BETWEEN 1 AND 3`:         3,
			`count(*) ` + events + ` AND (details->>'parts')::int = 3`:                                           3,
			`sum(jsonb_array_length(details->'added')) ` + events:                                                int64(len(claims)),
			`count(*) FROM revocation_outbox WHERE entry->>'key' = 'it/npm-many'`:                                3,
			`sum(jsonb_array_length(entry->'added')) FROM revocation_outbox WHERE entry->>'key' = 'it/npm-many'`: int64(len(claims)),
		} {
			if n := e.scalar("SELECT " + what); n != want {
				t.Errorf("SELECT %s: %d, want %d", what, n, want)
			}
		}
	})
	t.Run("R-REPO-023 the audit trail records the claim changes", func(t *testing.T) {
		n := 0
		for _, ty := range rep.rec.types() {
			if ty == repository.EventClaimsChanged {
				n++
			}
		}
		if n < 5 {
			t.Fatalf("%d claims_changed events: %v", n, rep.rec.types())
		}
	})
}
