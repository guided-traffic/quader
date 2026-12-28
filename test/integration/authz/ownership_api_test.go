//go:build integration

package authz

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/api/v1/apitest"
	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/test/integration/idapi"
)

// ownAPI serves the management API on the two replicas of an ownWorld: the real
// v1 handlers on the production chain (test/integration/idapi), each with the
// replica's own engine and ownership service, and a stand-in authentication that
// names the caller in X-Test-Person. Every answer is validated against the
// document.
type ownAPI struct {
	w      *ownWorld
	val    *apitest.Validator
	a, b   *httptest.Server
	people map[string]authz.Subject
	// scopes are the token scopes of the people who present a narrowed token; the others have none.
	scopes map[string]*scope.Scope
}

func newOwnAPI(t *testing.T) *ownAPI {
	t.Helper()
	w := newOwnWorld(t)
	api := &ownAPI{w: w, val: apitest.New(t, v1.EmbeddedYAML()), people: map[string]authz.Subject{}, scopes: map[string]*scope.Scope{}}
	for _, s := range []authz.Subject{w.alice, w.dave, w.mallory, w.lead, w.root, w.carol, w.bot} {
		api.people[s.Name] = s
	}
	mapping := w.e.ciMapping("gitlab-internal/acme-publish")
	api.people["ci"] = authz.Subject{Kind: mapping.Kind, ID: mapping.ID, Name: "ci", Mappings: []string{"ci:" + mapping.Name}}
	serve := func(r *replica, own *authz.Ownership) *httptest.Server {
		h := idapi.Handler(t, idapi.Components{
			Name: r.name, DB: r.db, Changes: r.changes, Recorder: r.rec, BaseURL: "http://quader.test", Log: quiet,
			Engine: r.engine, Validator: api.val, Authenticate: api.authenticate,
			Options: func(eng *authz.Engine, o *v1.Options) { o.Authz = v1.AuthzServices{Engine: eng, Owners: own} },
		})
		srv := httptest.NewServer(h)
		t.Cleanup(srv.Close)
		return srv
	}
	api.a, api.b = serve(w.a, w.oa), serve(w.b, w.ob)
	return api
}

// authenticate turns the X-Test-Person header into the principal the stage would
// hand over: a bearer token of that person, with its groups, CI mappings and scope.
func (api *ownAPI) authenticate(req *http.Request) (caller.Principal, error) {
	name := req.Header.Get("X-Test-Person")
	if name == "" {
		return caller.AnonymousPrincipal(), nil
	}
	s, ok := api.people[name]
	if !ok {
		return caller.Principal{}, errs.E(errs.Unauthenticated, errs.CodeUnauthenticated, "unknown test person", errs.WithChallenge("Bearer"))
	}
	p := caller.Principal{
		Kind: caller.PrincipalKind(s.Kind), ID: s.ID, Name: s.Name, Mappings: s.Mappings,
		Credential: caller.Credential{Method: caller.MethodBearer, TokenID: "00000000-0000-4000-8000-000000000001", Scope: api.scopes[name]},
	}
	for _, g := range s.Groups {
		p.Groups = append(p.Groups, caller.GroupRef{ID: g.ID, Name: g.Name})
	}
	return p, nil
}

type ownAnswer struct {
	status int
	header http.Header
	body   []byte
}

func (a ownAnswer) code() string {
	var p struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(a.body, &p)
	return p.Code
}

// do sends one request; path is sent as written, so an encoded "/" stays encoded.
func (api *ownAPI) do(t *testing.T, srv *httptest.Server, person, method, path, body string, hdr ...string) ownAnswer {
	t.Helper()
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	req, err := http.NewRequestWithContext(t.Context(), method, srv.URL+path, rd)
	if err != nil {
		t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if person != "" {
		req.Header.Set("X-Test-Person", person)
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return ownAnswer{status: res.StatusCode, header: res.Header, body: b}
}

func want(t *testing.T, a ownAnswer, status int, code string) {
	t.Helper()
	if a.status != status || (code != "" && a.code() != code) {
		t.Fatalf("status %d code %q, want %d %q: %s", a.status, a.code(), status, code, a.body)
	}
}

const ownersOf = "/api/v1/projects/it/repositories/npm-internal/packages/"

// TestR_AUTHZ_019_OwnershipOperationsOverHTTP drives the four operations of
// R-AUTHZ-019 through the management API: the package name as one encoded path
// segment, pre-assignment with its Location, 409 already_exists and an
// Idempotency-Key replay, 403 for refused writes whatever exists, 403
// ci_token_restricted, 422 with the reason unknown, 409 last_owner and release, the
// list by owner with its cursor, and the owners read on the other replica at
// once (they are read from PostgreSQL, no index carries them).
func TestR_AUTHZ_019_OwnershipOperationsOverHTTP(t *testing.T) {
	api := newOwnAPI(t)
	notYet := ownersOf + "@acme%2Fnot-yet/owners"

	t.Run("R-AUTHZ-019 an unclaimed name reads back unclaimed, with no owners", func(t *testing.T) {
		got := api.do(t, api.a, "lead", "GET", notYet, "")
		want(t, got, 200, "")
		var po struct {
			Package, State string
			Owners         []any
		}
		if err := json.Unmarshal(got.body, &po); err != nil || po.Package != "@acme/not-yet" || po.State != "unclaimed" || len(po.Owners) != 0 {
			t.Fatalf("%s", got.body)
		}
	})
	t.Run("R-AUTHZ-019 a holder of manage pre-assigns the name; Location shows it on the other replica", func(t *testing.T) {
		got := api.do(t, api.a, "lead", "POST", notYet, `{"owner":"group:team-web"}`)
		want(t, got, 201, "")
		var o struct{ Owner, Reason, AddedBy string }
		if err := json.Unmarshal(got.body, &o); err != nil || o.Owner != "group:team-web" || o.Reason != "pre-assigned" || o.AddedBy != "user:lead" {
			t.Fatalf("%s", got.body)
		}
		loc := got.header.Get("Location")
		if loc != "http://quader.test"+notYet {
			t.Fatalf("Location %q", loc)
		}
		read := api.do(t, api.b, "dave", "GET", strings.TrimPrefix(loc, "http://quader.test"), "")
		want(t, read, 200, "")
		if !strings.Contains(string(read.body), `"state":"claimed"`) || !strings.Contains(string(read.body), `"group:team-web"`) {
			t.Fatalf("%s", read.body)
		}
	})
	t.Run("R-AUTHZ-019 an owner added twice is 409 already_exists; an Idempotency-Key replays the first answer", func(t *testing.T) {
		want(t, api.do(t, api.b, "lead", "POST", notYet, `{"owner":"group:team-web"}`), 409, errs.CodeAlreadyExists)
		first := api.do(t, api.a, "lead", "POST", notYet, `{"owner":"sa:ci-bot"}`, "Idempotency-Key", "own-1")
		want(t, first, 201, "")
		again := api.do(t, api.a, "lead", "POST", notYet, `{"owner":"sa:ci-bot"}`, "Idempotency-Key", "own-1")
		want(t, again, 201, "")
		if again.header.Get("Idempotency-Replayed") != "true" || string(again.body) != string(first.body) {
			t.Fatalf("replay %v %s", again.header, again.body)
		}
	})
	t.Run("R-AUTHZ-016 a refused owner change is 403 whether or not the repository or name exists", func(t *testing.T) {
		for _, path := range []string{notYet, ownersOf + "@nope%2Fnothing/owners", "/api/v1/projects/it/repositories/ghost/packages/x/owners"} {
			want(t, api.do(t, api.a, "carol", "POST", path, `{"owner":"user:carol"}`), 403, errs.CodeForbidden)
		}
		want(t, api.do(t, api.a, "carol", "DELETE", notYet+"/group:team-web", ""), 403, errs.CodeForbidden)
		want(t, api.do(t, api.a, "", "POST", notYet, `{"owner":"user:carol"}`), 401, "")
	})
	t.Run("R-AUTHZ-019 a CI token never changes owners", func(t *testing.T) {
		want(t, api.do(t, api.a, "ci", "POST", notYet, `{"owner":"group:team-mobile"}`), 403, errs.CodeCITokenRestricted)
		want(t, api.do(t, api.a, "ci", "DELETE", notYet+"/group:team-web", ""), 403, errs.CodeCITokenRestricted)
	})
	t.Run("R-AUTHZ-019 an owner reference that names no owner identity is 422 unknown", func(t *testing.T) {
		for _, owner := range []string{"user:nobody", "ci:gitlab-internal:repo:4712"} {
			want(t, api.do(t, api.a, "lead", "POST", notYet, `{"owner":"`+owner+`"}`), 422, errs.CodeValidation)
		}
		// The anonymous subject and the principal authenticated are levels, never owners (R-AUTHZ-033): the refusal names the levels.
		for _, owner := range []string{"anonymous", "authenticated"} {
			want(t, api.do(t, api.a, "lead", "POST", notYet, `{"owner":"`+owner+`"}`), 422, "principal_not_allowed")
		}
		want(t, api.do(t, api.a, "lead", "POST", notYet, `{"owner":"group:team-web","extra":1}`), 400, "")
	})
	t.Run("R-AUTHZ-019 an account of another project or repository answers as a missing one, unless the caller holds identities:read", func(t *testing.T) {
		e := api.w.e.at(t)
		e.exec(`WITH a AS (INSERT INTO principal (id, kind, name) VALUES (gen_random_uuid(), 'service_account', 'shop/bot') RETURNING id)
		        INSERT INTO service_account (principal_id, project_id) SELECT a.id, $1::uuid FROM a`, e.project("shop"))
		e.exec(`WITH a AS (INSERT INTO principal (id, kind, name) VALUES (gen_random_uuid(), 'service_account', 'it/npm-loose/bot') RETURNING id)
		        INSERT INTO service_account (principal_id, project_id, repository_id) SELECT a.id, r.project_id, r.id FROM a, repositories r WHERE r.key = 'npm-loose'`)
		for account, reason := range map[string]string{"shop/": errs.ReasonOutsideProject.String(), "it/npm-loose/": errs.ReasonOutsideRepository.String()} {
			add := func(who, name string) string {
				got := api.do(t, api.a, who, "POST", notYet, `{"owner":"sa:`+account+name+`"}`)
				want(t, got, 422, errs.CodeValidation)
				var p struct{ Errors json.RawMessage }
				if err := json.Unmarshal(got.body, &p); err != nil {
					t.Fatal(err)
				}
				return strings.ReplaceAll(string(p.Errors), account+name, "<account>")
			}
			existing, missing := add("lead", "bot"), add("lead", "ghost")
			if existing != missing || !strings.Contains(existing, `"unknown"`) {
				t.Errorf("lead: an existing account of %s answers %s, a missing one %s", account, existing, missing)
			}
			if got := add("root", "bot"); !strings.Contains(got, `"`+reason+`"`) {
				t.Errorf("root: %s, want the reason %s", got, reason)
			}
		}
	})
	t.Run("R-AUTHZ-019 removing the only owner is 409 last_owner; release=true releases the name", func(t *testing.T) {
		solo := ownersOf + "@acme%2Fsolo/owners"
		want(t, api.do(t, api.a, "lead", "POST", solo, `{"owner":"user:lead"}`), 201, "")
		want(t, api.do(t, api.a, "lead", "DELETE", solo+"/user:lead", ""), 409, errs.CodeLastOwner)
		want(t, api.do(t, api.b, "lead", "DELETE", solo+"/user:lead?release=true", ""), 204, "")
		got := api.do(t, api.a, "lead", "GET", solo, "")
		if !strings.Contains(string(got.body), `"state":"released"`) {
			t.Fatalf("%s", got.body)
		}
		want(t, api.do(t, api.a, "lead", "DELETE", solo+"/user:lead", ""), 404, "")
	})
	t.Run("R-AUTHZ-019 an owner reference with a slash is one encoded segment", func(t *testing.T) {
		mapped := ownersOf + "@acme%2Fmapped/owners"
		want(t, api.do(t, api.a, "lead", "POST", mapped, `{"owner":"ci:gitlab-internal/acme-publish"}`), 201, "")
		want(t, api.do(t, api.a, "lead", "POST", mapped, `{"owner":"group:team-web"}`), 201, "")
		want(t, api.do(t, api.a, "lead", "DELETE", mapped+"/ci:gitlab-internal%2Facme-publish", ""), 204, "")
	})
	t.Run("R-AUTHZ-019 a dot-dot inside the encoded name stays one name, never a path", func(t *testing.T) {
		got := api.do(t, api.a, "lead", "GET", ownersOf+"@acme%2F..%2Fx/owners", "")
		want(t, got, 200, "")
		if !strings.Contains(string(got.body), `"package":"@acme/../x"`) {
			t.Fatalf("%s", got.body)
		}
	})
	t.Run("R-AUTHZ-019 a user among the owners carries its ID, its display name and its picture", func(t *testing.T) {
		drawn := ownersOf + "@acme%2Fdrawn/owners"
		id := api.w.dave.ID
		e := api.w.e.at(t)
		e.exec("UPDATE app_user SET display_name = 'Dave Doe' WHERE principal_id = $1::uuid", id)
		want(t, api.do(t, api.a, "lead", "POST", drawn, `{"owner":"user:dave"}`), 201, "")
		got := api.do(t, api.b, "lead", "GET", drawn, "")
		want(t, got, 200, "")
		var po struct {
			Owners []struct {
				Owner                      string
				ID, DisplayName, AvatarURL *string
			}
		}
		if err := json.Unmarshal(got.body, &po); err != nil || len(po.Owners) != 1 {
			t.Fatalf("%s", got.body)
		}
		if o := po.Owners[0]; o.ID == nil || *o.ID != id || o.DisplayName == nil || *o.DisplayName != "Dave Doe" || o.AvatarURL != nil {
			t.Errorf("%s", got.body)
		}
	})
	t.Run("R-AUTHZ-016 reading the owners needs read: 404 for a caller without it", func(t *testing.T) {
		want(t, api.do(t, api.a, "carol", "GET", notYet, ""), 404, errs.CodeNotFound)
		want(t, api.do(t, api.a, "root", "GET", "/api/v1/projects/it/repositories/npmjs/packages/left-pad/owners", ""), 404, errs.CodeNotFound)
	})
	t.Run("R-AUTHZ-019 R-API-010 the names an identity owns, page by page", func(t *testing.T) {
		var names []string
		path := "/api/v1/package-owners?owner=group:team-web&limit=1"
		for range 10 {
			got := api.do(t, api.b, "dave", "GET", path, "")
			want(t, got, 200, "")
			var page struct {
				Items []struct {
					Repository, Package string
				}
				NextCursor *string
			}
			if err := json.Unmarshal(got.body, &page); err != nil {
				t.Fatal(err)
			}
			for _, it := range page.Items {
				names = append(names, it.Repository+"/"+it.Package)
			}
			if page.NextCursor == nil {
				break
			}
			path = "/api/v1/package-owners?owner=group:team-web&limit=1&cursor=" + *page.NextCursor
		}
		if strings.Join(names, ",") != "it/npm-internal/@acme/mapped,it/npm-internal/@acme/not-yet" {
			t.Fatalf("names %v", names)
		}
		want(t, api.do(t, api.b, "mallory", "GET", "/api/v1/package-owners?owner=group:team-web", ""), 403, errs.CodeForbidden)
		want(t, api.do(t, api.b, "root", "GET", "/api/v1/package-owners?owner=group:team-web", ""), 200, "")
		want(t, api.do(t, api.b, "dave", "GET", "/api/v1/package-owners", ""), 422, "")
	})
	t.Run("R-API-002 every ownership operation was reached and answered as documented", func(t *testing.T) {
		if missing := api.val.Uncovered("getPackageOwners", "addPackageOwner", "removePackageOwner", "listOwnedPackages"); len(missing) > 0 {
			t.Fatalf("not reached: %v", missing)
		}
	})
}

// TestR_AUTHZ_019_ANarrowedTokenChangesOwnersOnlyWhereItsScopeListsManage: dave is an owner of a name through the group
// team-web and holds no manage. Through a token whose scope does not inherit his rights he counts as an owner only where
// the scope lists manage on the repository and the name; a refusal is the 403 of any refused owner change and changes
// nothing. An inheriting token keeps the owner path (Q-AUTHZ-240).
func TestR_AUTHZ_019_ANarrowedTokenChangesOwnersOnlyWhereItsScopeListsManage(t *testing.T) {
	api := newOwnAPI(t)
	name := ownersOf + "@acme%2Fscoped/owners"
	grant := func(pkg string, actions ...string) scope.Grant {
		return scope.Grant{Repositories: []string{"it/npm-internal"}, Packages: scope.Patterns{Include: []string{pkg}}, Actions: actions}
	}
	as := func(person string, sc scope.Scope) string {
		key := "dave/" + person
		api.people[key], api.scopes[key] = api.w.dave, &sc
		return key
	}
	inherit := as("inherit", scope.Scope{Inherit: true})
	refused := map[string]string{
		"deploy on the name":          as("deploy", scope.Scope{Repositories: []scope.Grant{grant("@acme/*", "read", "deploy")}}),
		"manage on other names":       as("other", scope.Scope{Repositories: []scope.Grant{grant("@web/*", "manage")}}),
		"one system capability":       as("capability", scope.Scope{System: []string{"settings:read"}}),
		"admin: true without inherit": as("admin", scope.Scope{Admin: true}),
	}
	manage := as("manage", scope.Scope{Repositories: []scope.Grant{grant("@acme/scoped", "manage")}})
	owners := func() string {
		got := api.do(t, api.b, "lead", "GET", name, "")
		want(t, got, 200, "")
		return string(got.body)
	}
	want(t, api.do(t, api.a, "lead", "POST", name, `{"owner":"group:team-web"}`), 201, "")

	t.Run("R-AUTHZ-019 a narrowed token of an owner without manage in its scope neither adds nor removes owners", func(t *testing.T) {
		before := owners()
		for what, person := range refused {
			if got := api.do(t, api.a, person, "POST", name, `{"owner":"group:team-mobile"}`); got.status != 403 || got.code() != errs.CodeForbidden {
				t.Errorf("%s adds: %d %s", what, got.status, got.body)
			}
			if got := api.do(t, api.a, person, "DELETE", name+"/group:team-web", ""); got.status != 403 || got.code() != errs.CodeForbidden {
				t.Errorf("%s removes: %d %s", what, got.status, got.body)
			}
		}
		if after := owners(); after != before {
			t.Fatalf("the owners changed: %s -> %s", before, after)
		}
	})
	t.Run("R-AUTHZ-019 a narrowed token whose scope lists manage on the name adds and removes owners", func(t *testing.T) {
		want(t, api.do(t, api.a, manage, "POST", name, `{"owner":"group:team-mobile"}`), 201, "")
		want(t, api.do(t, api.b, manage, "DELETE", name+"/group:team-mobile", ""), 204, "")
	})
	t.Run("R-AUTHZ-019 R-API-014 a narrowed token that may not add an owner is refused under a key its person used", func(t *testing.T) {
		const body = `{"owner":"group:team-mobile"}`
		want(t, api.do(t, api.a, manage, "POST", name, body, "Idempotency-Key", "scoped-1"), 201, "")
		got := api.do(t, api.b, refused["deploy on the name"], "POST", name, body, "Idempotency-Key", "scoped-1")
		if got.status != 403 || got.code() != errs.CodeForbidden || got.header.Get("Idempotency-Replayed") != "" {
			t.Errorf("the repeat: %d %v %s", got.status, got.header, got.body)
		}
		if got := api.do(t, api.b, manage, "POST", name, body, "Idempotency-Key", "scoped-1"); got.status != 201 || got.header.Get("Idempotency-Replayed") != "true" {
			t.Errorf("the repeat of the token that may: %d %v %s", got.status, got.header, got.body)
		}
		want(t, api.do(t, api.b, manage, "DELETE", name+"/group:team-mobile", ""), 204, "")
	})
	t.Run("R-AUTHZ-019 an inheriting token of an owner keeps the owner path", func(t *testing.T) {
		want(t, api.do(t, api.a, inherit, "POST", name, `{"owner":"user:carol"}`), 201, "")
		want(t, api.do(t, api.b, inherit, "DELETE", name+"/user:carol", ""), 204, "")
	})
}
