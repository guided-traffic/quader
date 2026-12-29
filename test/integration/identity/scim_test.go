//go:build integration

package identity

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/api/v1/apitest"
	"github.com/guided-traffic/quader/internal/app"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/project"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/scim"
	"github.com/guided-traffic/quader/test/integration/idapi"
)

// SCIM provisioning over HTTP (R-AUTH-039): two replicas serve the SCIM routes behind the real authentication stage; the identity
// provider is this test, sending the requests Entra ID and Okta send as their published guides describe them (a conformance replay
// of the protocol subset, not a run against a live provider). Integration tier, one database, two replicas; bytes of data; about
// ten seconds, most of it the revocation bound waited on twice and two runs of quader migrate.

// scimAuth is the auth section with SCIM switched on for the provider corp, linked by username.
func scimAuth(tokens config.AuthTokens, enabled bool) config.Auth {
	a := idapi.AuthConfig(tokens)
	a.SCIM = config.AuthSCIM{Enabled: enabled, LoginProvider: "corp", LinkBy: config.SCIMLinkByUsername}
	return a
}

// serveSCIM is serve with the SCIM service of the replica's manager.
func (r *replica) serveSCIM(val *apitest.Validator, enabled bool) *served {
	r.t.Helper()
	auth := scimAuth(r.tokenCfg, enabled)
	svc, err := scim.New(scim.OptionsFrom(auth, r.manager, nil))
	if err != nil {
		r.t.Fatal(err)
	}
	h := idapi.Handler(r.t, idapi.Components{
		Name: r.name, DB: r.db, Changes: r.changes, Stage: r.stage, Manager: r.manager, Tokens: r.tokens, Settings: r.settings,
		Recorder: r.recorder, Auth: auth, BaseURL: baseURL, Validator: val, SCIM: svc,
		Options: func(engine *authz.Engine, o *v1.Options) {
			o.Authz.Engine = engine
			o.Authz.Policies = authz.NewService(authz.ServiceOptions{
				DB: r.db, Changes: r.changes, Principals: r.principals, Repositories: noRepositories{}, Recorder: r.recorder,
			})
			o.Authz.Projects = project.New(project.Options{
				DB: r.db, Changes: r.changes, Principals: r.principals, Repositories: noRepositories{}, Policies: o.Authz.Policies, Recorder: r.recorder,
			})
		},
	})
	s := &served{replica: r, srv: httptest.NewServer(h)}
	r.t.Cleanup(s.srv.Close)
	return s
}

// noRepositories is the reader of a policy service whose tests name repositories by pattern only.
type noRepositories struct{ repository.Reader }

func (noRepositories) List(context.Context) ([]repository.Repository, error) { return nil, nil }

// scimCall is a SCIM request with its media type.
func (s *served) scimCall(method, path, bearer, body string) reply {
	s.t.Helper()
	var b any
	if body != "" {
		b = body
	}
	return s.call(method, "/api/v1/scim/v2"+path, bearer, b, "Content-Type", scim.MediaType)
}

func scimWant(t testing.TB, rp reply, status int, scimType string) map[string]any {
	t.Helper()
	if rp.Status != status || !strings.HasPrefix(rp.Header.Get("Content-Type"), scim.MediaType) && status != http.StatusNoContent {
		t.Fatalf("want %d %s, got %d %q: %s", status, scimType, rp.Status, rp.Header.Get("Content-Type"), rp.Body)
	}
	if status == http.StatusNoContent {
		return nil
	}
	m := rp.json(t)
	if scimType != "" && m["scimType"] != scimType {
		t.Fatalf("scimType %v, want %s: %s", m["scimType"], scimType, rp.Body)
	}
	return m
}

// migrateSCIM runs quader migrate with auth.scim set, the step the command composes into its declared state (app.SCIMStep).
func (e *env) migrateSCIM(tokenFile string) error {
	e.t.Helper()
	cfg := &config.Config{Database: e.cfg}
	cfg.Auth = scimAuth(defaultAuthTokens(), true)
	cfg.Auth.SCIM.TokenFile = tokenFile
	cfg.Auth.RevocationBound = revocationBound
	cfg.Cluster = config.Cluster{EpochPollInterval: time.Second, EpochMaxStaleness: 20 * time.Second, ChangeRetention: time.Hour}
	cfg.Health.WatchdogTimeout = 30 * time.Second
	cfg.Audit = config.Audit{AsyncBuffer: 100, RetentionDays: 365}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	_, err := postgres.Migrate(ctx, e.cfg, postgres.MigrateOptions{
		Instance: "it-migrate", Version: "0.1.0", Log: quiet, AuditRetentionDays: &cfg.Audit.RetentionDays,
		Migrate:  config.Migrate{AdvisoryLockWait: 20 * time.Second, DDLLockTimeout: 2 * time.Second, DDLLockRetries: 3},
		Declared: app.SCIMStep(cfg, "it-migrate", quiet),
	})
	return err
}

func scimToken(t *testing.T, s *served, admin string, status int) string {
	t.Helper()
	rp := s.call(post, "/api/v1/settings/auth/scim/token", admin, nil)
	if rp.Status != status {
		t.Fatalf("issue: %d %s", rp.Status, rp.Body)
	}
	if status != http.StatusCreated {
		return rp.code()
	}
	v, _ := rp.json(t)["value"].(string)
	return v
}

func TestR_AUTH_039_SCIMProvisioning(t *testing.T) {
	e := newEnv(t)
	a := e.newReplica("a", replicaOpts{valkey: vkLive})
	fx := e.newFixture(a)
	bgID := e.insertBreakGlass("breakglass")
	b := e.newReplica("b", replicaOpts{valkey: vkLive})
	e.project("web")
	e.repository("web", "npm-open")
	e.repository("web", "npm-inner")
	e.exec(`UPDATE project SET visibility = 'public' WHERE key = 'web'`)
	e.exec(`UPDATE repositories SET visibility_artifacts = CASE key WHEN 'npm-open' THEN 'public' ELSE 'internal' END`)
	val := apitest.New(t, v1.EmbeddedYAML())
	sa, sb := a.serveSCIM(val, true), b.serveSCIM(val, true)
	ctx := context.Background()

	// An account scim that a policy names, or that has a technical token, is not made the connector: the run stops and names what to
	// remove (Q-AUTH-660).
	early := a.serviceAccount("scim")
	e.exec(`INSERT INTO authz_policy (id, name, resource_type) VALUES (gen_random_uuid(), 'early', 'repository')`)
	e.exec(`INSERT INTO authz_policy_entry (policy_id, principal_id, actions) SELECT id, $1::uuid, ARRAY['read'] FROM authz_policy WHERE name = 'early'`, early.ID)
	if err := e.migrateSCIM(""); err == nil || !strings.Contains(err.Error(), "permission policies") {
		t.Fatalf("an account a policy names became the connector: %v", err)
	}
	e.exec(`DELETE FROM authz_policy WHERE name = 'early'`)
	a.sat(early)
	if err := e.migrateSCIM(""); err == nil || !strings.Contains(err.Error(), "technical tokens") {
		t.Fatalf("an account with a technical token became the connector: %v", err)
	}
	e.exec(`DELETE FROM principal WHERE id = $1::uuid`, early.ID)

	// quader migrate creates the connector; the settings page issues its token.
	if err := e.migrateSCIM(""); err != nil {
		t.Fatal(err)
	}
	tok := scimToken(t, sa, fx.adminToken, http.StatusCreated)

	t.Run("R-AUTH-039 the SCIM routes admit the connector's token alone", func(t *testing.T) {
		sb := sb.at(t)
		a := a.at(t)
		e := e.at(t)
		rp := sb.scimCall(http.MethodGet, "/Users", "", "")
		m := scimWant(t, rp, 401, "")
		if rp.Header.Get("WWW-Authenticate") == "" || m["status"] != "401" {
			t.Fatalf("the anonymous refusal: %v %s", rp.Header, rp.Body)
		}
		alice := a.user("alice-scim")
		scimWant(t, sb.scimCall(http.MethodGet, "/Users", a.pat(alice).Secret, ""), 401, "")
		other := a.serviceAccount("other-bot")
		scimWant(t, sb.scimCall(http.MethodGet, "/Users", a.sat(other).Secret, ""), 403, "")
		off := a.serveSCIM(val, false)
		scimWant(t, off.scimCall(http.MethodGet, "/ServiceProviderConfig", tok, ""), 404, "")
		cfg := scimWant(t, sb.scimCall(http.MethodGet, "/ServiceProviderConfig", tok, ""), 200, "")
		if p, _ := cfg["patch"].(map[string]any); p["supported"] != true {
			t.Fatalf("patch support: %v", cfg)
		}
		// The connector holds no role and joins no group (AI012).
		connector := e.scalarText(`SELECT principal_id::text FROM service_account WHERE scim_connector`)
		if _, err := e.admin.Exec(ctx, `INSERT INTO authz_role_binding (role, principal_id) VALUES ('admin', $1::uuid)`, connector); err == nil {
			t.Fatal("a role was bound to the connector")
		}
	})

	t.Run("R-AUTH-039 outside SCIM the connector's token reads public content alone, and nothing can be granted to it", func(t *testing.T) {
		sa, sb := sa.at(t), sb.at(t)
		a, e := a.at(t), e.at(t)
		repos := []string{"web/npm-open", "web/npm-inner"}
		if got := sb.allowed(t, a.sat(a.serviceAccount("inner-bot")).Secret, "read", repos...); got != "[true true]" {
			t.Fatalf("another account reads the public and the internal repository: %s", got)
		}
		if got := sb.allowed(t, tok, "read", repos...); got != "[true false]" {
			t.Fatalf("the connector's token reads the public and the internal repository: %s, want [true false]", got)
		}
		const tokens = "/api/v1/service-accounts/scim/technical-tokens"
		want(t, sa.call(post, tokens, fx.adminToken, map[string]any{"name": "wide", "scope": map[string]any{"inherit": true, "admin": false, "repositories": []any{}, "system": []any{}}}), 422, "invalid_scope")
		rp := sa.call(post, tokens, fx.adminToken, map[string]any{"name": "second"})
		want(t, rp, 201, "")
		if n := e.scalar(`SELECT count(*) FROM api_token t JOIN service_account s ON s.principal_id = t.principal_id AND s.scim_connector
			WHERE t.scope::jsonb <> '{"inherit": false, "admin": false, "repositories": [], "system": []}'::jsonb`); n != 0 {
			t.Fatalf("%d tokens of the connector carry a scope that is not the empty one", n)
		}
		policy := func(name string, repo string) map[string]any {
			return map[string]any{
				"name": name, "resources": map[string]any{"repositories": []string{repo}},
				"entries": []any{map[string]any{"principal": "sa:scim", "actions": []string{"read"}}},
			}
		}
		want(t, sa.call(post, "/api/v1/permission-policies", fx.adminToken, policy("for-scim", "*/npm-*")), 409, "managed_by_config")
		want(t, sa.call(post, "/api/v1/projects/web/policies", fx.adminToken, policy("for-scim", "npm-*")), 409, "managed_by_config")
		want(t, sa.call(http.MethodPut, "/api/v1/role-bindings/auditor/sa%3Ascim", fx.adminToken, nil), 409, "managed_by_config")
		connector := e.scalarText(`SELECT principal_id::text FROM service_account WHERE scim_connector`)
		e.exec(`INSERT INTO authz_policy (id, name, resource_type) VALUES (gen_random_uuid(), 'global', 'repository')`)
		e.exec(`INSERT INTO authz_policy (id, name, resource_type, project_id) SELECT gen_random_uuid(), 'web/own', 'repository', id FROM project WHERE key = 'web'`)
		for table, insert := range map[string]string{
			"authz_policy_entry":         `INSERT INTO authz_policy_entry (policy_id, principal_id, actions) SELECT id, $1::uuid, ARRAY['read'] FROM authz_policy WHERE name = 'global'`,
			"authz_project_policy_entry": `INSERT INTO authz_project_policy_entry (policy_id, project_id, principal_id, actions) SELECT id, project_id, $1::uuid, ARRAY['read'] FROM authz_policy WHERE name = 'web/own'`,
		} {
			if _, err := e.admin.Exec(ctx, insert, connector); !postgres.IsState(err, "AI012") {
				t.Errorf("%s names the connector: %v, want SQLSTATE AI012", table, err)
			}
		}
	})

	var bobID, webID string
	t.Run("R-AUTH-039 acceptance: create bob, add him to team-web, deactivate him", func(t *testing.T) {
		sa := sa.at(t)
		sb := sb.at(t)
		a := a.at(t)
		e := e.at(t)
		u := scimWant(t, sa.scimCall(post, "/Users", tok, `{"schemas":["urn:ietf:params:scim:schemas:core:2.0:User"],
			"externalId":"e-bob","userName":"Bob","active":true,"displayName":"Bob Builder",
			"emails":[{"primary":true,"type":"work","value":"bob@corp.example"}],"name":{"givenName":"Bob","familyName":"Builder"}}`), 201, "")
		bobID, _ = u["id"].(string)
		if u["userName"] != "bob" || u["externalId"] != "e-bob" {
			t.Fatalf("created %v", u)
		}
		if n := e.scalar(`SELECT count(*) FROM app_user WHERE display_fold = 'bob builder'`); n != 1 {
			t.Fatal("bob's display name is not stored folded, so the list of users does not stand him by it")
		}
		scimWant(t, sb.scimCall(post, "/Users", tok, `{"userName":"bob"}`), 409, "uniqueness")
		l := scimWant(t, sb.scimCall(http.MethodGet, "/Users?filter="+url.QueryEscape(`userName eq "Bob"`), tok, ""), 200, "")
		if l["totalResults"] != float64(1) {
			t.Fatalf("filter: %v", l)
		}
		l = scimWant(t, sb.scimCall(http.MethodGet, "/Users?startIndex=2147483649", tok, ""), 200, "")
		if r, ok := l["Resources"].([]any); l["totalResults"] == float64(0) || !ok || len(r) != 0 {
			t.Fatalf("a page past every resource: %v", l)
		}
		scimWant(t, sb.scimCall(http.MethodGet, "/Users?filter="+url.QueryEscape(`userName sw "b"`), tok, ""), 400, "invalidFilter")
		g := scimWant(t, sb.scimCall(post, "/Groups", tok, fmt.Sprintf(`{"schemas":["urn:ietf:params:scim:schemas:core:2.0:Group"],
			"displayName":"team-web","externalId":"g-web","members":[{"value":%q}]}`, bobID)), 201, "")
		webID, _ = g["id"].(string)
		bob, err := a.manager.GetUser(ctx, "bob")
		if err != nil || bob.Origin != "scim" || len(bob.Identities) != 1 || bob.Identities[0].Provider != "corp" || bob.Identities[0].Linked {
			t.Fatalf("bob %+v %v", bob, err)
		}
		if !slices.Contains(bob.Groups, principal.Membership{Group: "team-web", Source: "scim"}) {
			t.Fatalf("bob's groups %v", bob.Groups)
		}
		pat := a.pat(bob).Secret
		if _, err := b.bearer(pat, "/api/v1/users/me"); err != nil {
			t.Fatalf("bob's token before: %v", err)
		}
		u = scimWant(t, sb.scimCall(http.MethodPatch, "/Users/"+bobID, tok,
			`{"schemas":["urn:ietf:params:scim:api:messages:2.0:PatchOp"],"Operations":[{"op":"Replace","path":"active","value":"False"}]}`), 200, "")
		if u["active"] != false {
			t.Fatalf("after the patch %v", u)
		}
		waitFor(t, "bob's token refused on replica a", revocationBound+time.Second, func() bool {
			_, err := a.bearer(pat, "/api/v1/users/me")
			return err != nil
		})
		ev := b.rec.named("user.disabled")
		if len(ev) != 1 || !strings.Contains(string(ev[0].Details), `"source":"scim"`) || ev[0].Reason != "scim" {
			t.Fatalf("user.disabled %+v", ev)
		}
	})

	t.Run("R-AUTH-039 a user of another origin is adopted at the first write", func(t *testing.T) {
		a := a.at(t)
		sb := sb.at(t)
		e := e.at(t)
		sa := sa.at(t)
		dora := a.user("dora")
		l := scimWant(t, sb.scimCall(http.MethodGet, "/Users?filter="+url.QueryEscape(`userName eq "dora"`), tok, ""), 200, "")
		if l["totalResults"] != float64(1) {
			t.Fatalf("dora is not visible: %v", l)
		}
		scimWant(t, sb.scimCall(http.MethodPut, "/Users/"+dora.ID, tok, `{"userName":"dora","externalId":"e-dora","displayName":"Dora"}`), 200, "")
		if o := e.scalarText(`SELECT origin || '/' || scim_external_id FROM app_user WHERE principal_id = $1::uuid`, dora.ID); o != "scim/e-dora" {
			t.Fatalf("dora's origin %q", o)
		}
		adopted := false
		for _, ev := range b.rec.named("user.updated") {
			adopted = adopted || ev.Subject.ID == dora.ID && strings.Contains(string(ev.Details), `"origin"`)
		}
		if !adopted {
			t.Fatal("no user.updated with the field origin")
		}
		// A rename to a free name keeps the ID; a taken one is uniqueness.
		scimWant(t, sb.scimCall(http.MethodPatch, "/Users/"+dora.ID, tok, `{"Operations":[{"op":"replace","value":{"userName":"bob"}}]}`), 409, "uniqueness")
		u := scimWant(t, sa.scimCall(http.MethodPatch, "/Users/"+dora.ID, tok, `{"Operations":[{"op":"replace","path":"userName","value":"Dora2"}]}`), 200, "")
		if u["userName"] != "dora2" || u["id"] != dora.ID {
			t.Fatalf("rename %v", u)
		}
	})

	t.Run("R-AUTH-039 SCIM never sees a group of another origin, nor the local administrator", func(t *testing.T) {
		sb := sb.at(t)
		ops, err := a.manager.CreateGroup(ctx, admin, principal.NewGroup{Name: "ops"})
		if err != nil {
			t.Fatal(err)
		}
		scimWant(t, sb.scimCall(post, "/Groups", tok, `{"displayName":"ops"}`), 409, "uniqueness")
		l := scimWant(t, sb.scimCall(http.MethodGet, "/Groups?filter="+url.QueryEscape(`displayName eq "ops"`), tok, ""), 200, "")
		if l["totalResults"] != float64(0) {
			t.Fatalf("an admin group is listed: %v", l)
		}
		scimWant(t, sb.scimCall(http.MethodGet, "/Groups/"+ops.ID, tok, ""), 404, "")
		scimWant(t, sb.scimCall(http.MethodGet, "/Users/"+bgID, tok, ""), 404, "")
		scimWant(t, sb.scimCall(http.MethodPatch, "/Users/"+bgID, tok, `{"Operations":[{"op":"replace","path":"active","value":false}]}`), 404, "")
		scimWant(t, sb.scimCall(http.MethodDelete, "/Users/"+bgID, tok, ""), 404, "")
	})

	t.Run("R-AUTH-039 under D2 the provider fills a role-bound group and disables an administrator", func(t *testing.T) {
		e := e.at(t)
		sa := sa.at(t)
		sb := sb.at(t)
		a := a.at(t)
		e.exec(`INSERT INTO authz_role_binding (role, principal_id) VALUES ('admin', $1::uuid)`, webID)
		carol := scimWant(t, sa.scimCall(post, "/Users", tok, `{"userName":"carol","externalId":"e-carol"}`), 201, "")
		carolID, _ := carol["id"].(string)
		scimWant(t, sb.scimCall(http.MethodPatch, "/Groups/"+webID, tok,
			fmt.Sprintf(`{"Operations":[{"op":"Add","path":"members","value":[{"value":%q}]},{"op":"remove","path":"members[value eq \"%s\"]"}]}`, carolID, bobID)), 200, "")
		if u, err := a.manager.GetUser(ctx, "carol"); err != nil || !u.IsAdmin {
			t.Fatalf("carol through the role-bound group: %+v %v", u, err)
		}
		erin := a.user("erin")
		e.bindAdmin(erin.ID)
		scimWant(t, sb.scimCall(http.MethodPatch, "/Users/"+erin.ID, tok, `{"Operations":[{"op":"replace","path":"active","value":false}]}`), 200, "")
		if st := e.scalarText(`SELECT status FROM principal WHERE id = $1::uuid`, erin.ID); st != "disabled" {
			t.Fatalf("erin %s", st)
		}
	})

	t.Run("R-AUTH-039 an administrator disables and deletes a SCIM user, never edits it, and enables only its own disable", func(t *testing.T) {
		sa := sa.at(t)
		e := e.at(t)
		sb := sb.at(t)
		want(t, sa.call(http.MethodPatch, "/api/v1/users/carol", fx.adminToken, map[string]any{"displayName": "C"}, "If-Match", "*"), 409, "managed_by_scim")
		want(t, sa.call(post, "/api/v1/users/bob/enable", fx.adminToken, nil), 409, "managed_by_scim")
		if rp := sa.call(post, "/api/v1/users/carol/disable", fx.adminToken, nil); rp.Status != http.StatusNoContent && rp.Status != http.StatusOK {
			t.Fatalf("the administrator's disable: %d %s", rp.Status, rp.Body)
		}
		// SCIM's active:true lifts its own disable, not an administrator's.
		carolID := e.scalarText(`SELECT id::text FROM principal WHERE name = 'carol' AND kind = 'user'`)
		scimWant(t, sb.scimCall(http.MethodPatch, "/Users/"+carolID, tok, `{"Operations":[{"op":"replace","path":"active","value":true}]}`), 409, "")
		// The administrator's own disable is the administrator's to lift (Q-AUTH-663): nobody else could.
		if rp := sa.call(post, "/api/v1/users/carol/enable", fx.adminToken, nil); rp.Status != http.StatusNoContent && rp.Status != http.StatusOK {
			t.Fatalf("the administrator's enable after its own disable: %d %s", rp.Status, rp.Body)
		}
		scimWant(t, sb.scimCall(http.MethodPatch, "/Users/"+bobID, tok, `{"Operations":[{"op":"replace","path":"active","value":true}]}`), 200, "")
		scimWant(t, sb.scimCall(http.MethodDelete, "/Groups/"+webID, tok, ""), 204, "")
		scimWant(t, sb.scimCall(http.MethodDelete, "/Users/"+bobID, tok, ""), 204, "")
		scimWant(t, sb.scimCall(http.MethodGet, "/Users/"+bobID, tok, ""), 404, "")
	})

	t.Run("R-AUTH-039 with link_by external_id_claim the first login claims the link by the claim, never by the name", func(t *testing.T) {
		sa := sa.at(t)
		u := scimWant(t, sa.scimCall(post, "/Users", tok, `{"userName":"frank","externalId":"oid-frank"}`), 201, "")
		frankID, _ := u["id"].(string)
		byClaim := func(c *principal.LoginClaims) { c.JIT, c.SCIMByClaim = false, true }
		// The name alone claims nothing under the claim rule.
		if _, err := a.provisioner.SignIn(ctx, claims("frank", "sub-other", byClaim)); err == nil {
			t.Fatal("a login of the same name claimed the SCIM user's link")
		}
		p, err := a.provisioner.SignIn(ctx, claims("frank-renamed-at-idp", "sub-frank", byClaim, func(c *principal.LoginClaims) {
			c.SCIMExternalID, c.SyncUsername = "oid-frank", false
		}))
		if err != nil || p.ID != frankID {
			t.Fatalf("the claim's login: %+v %v, want %s", p, err, frankID)
		}
	})

	t.Run("R-AUTH-039 a second issue replaces the token; a declared one rules it", func(t *testing.T) {
		sa := sa.at(t)
		e := e.at(t)
		sb := sb.at(t)
		second := scimToken(t, sb, fx.adminToken, http.StatusCreated)
		waitFor(t, "the first token refused", revocationBound+time.Second, func() bool {
			return sa.scimCall(http.MethodGet, "/Schemas", tok, "").Status == http.StatusUnauthorized
		})
		scimWant(t, sa.scimCall(http.MethodGet, "/Schemas", second, ""), 200, "")

		dir := t.TempDir()
		declared := generated(t)
		file := filepath.Join(dir, "token")
		if err := os.WriteFile(file, []byte(declared+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		// The identity provider may hold the value before the rollout stores it: the refusal ends with the change (R-AUTH-023).
		scimWant(t, sa.scimCall(http.MethodGet, "/Schemas", declared, ""), 401, "")
		if err := e.migrateSCIM(file); err != nil {
			t.Fatal(err)
		}
		waitFor(t, "the declared token accepted", revocationBound+time.Second, func() bool {
			return sa.scimCall(http.MethodGet, "/Schemas", declared, "").Status == http.StatusOK
		})
		waitFor(t, "the issued token refused beside the declared one", revocationBound+time.Second, func() bool {
			return sb.scimCall(http.MethodGet, "/Schemas", second, "").Status == http.StatusUnauthorized
		})
		if code := scimToken(t, sa, fx.adminToken, http.StatusConflict); code != "managed_by_config" {
			t.Fatalf("issue beside the declared token: %s", code)
		}
		id := e.scalarText(`SELECT id::text FROM api_token WHERE created_via = 'configuration' AND revoked_at IS NULL`)
		want(t, sa.call(http.MethodDelete, "/api/v1/tokens/"+id, fx.adminToken, nil), 409, "managed_by_config")
		st := sa.call(http.MethodGet, "/api/v1/settings/auth", fx.adminToken, nil).json(t)
		sc, _ := st["status"].(map[string]any)["scim"].(map[string]any)
		if tk, _ := sc["token"].(map[string]any); tk["declared"] != true || sc["enabled"] != true || sc["users"] == float64(0) {
			t.Fatalf("settings status %v", sc)
		}
		if err := e.migrateSCIM(""); err != nil {
			t.Fatal(err)
		}
		waitFor(t, "the undeclared token refused", revocationBound+time.Second, func() bool {
			return sa.scimCall(http.MethodGet, "/Schemas", declared, "").Status == http.StatusUnauthorized
		})
		// A value that was revoked is never stored again.
		if err := e.migrateSCIM(file); err == nil || !strings.Contains(err.Error(), "revoked") {
			t.Fatalf("a revoked value declared again: %v", err)
		}
	})
}

func generated(t *testing.T) string {
	t.Helper()
	v, err := token.Generate(token.TypeSAT)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func (e *env) scalarText(sql string, args ...any) string {
	e.t.Helper()
	var v string
	if err := e.admin.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return v
}
