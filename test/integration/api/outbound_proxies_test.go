//go:build integration

package api

import (
	"strings"
	"testing"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/outboundproxies"
	"github.com/guided-traffic/quader/internal/secrets"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_REPO_037_TheOutboundProxyOperations: the operations of /api/v1/system/outbound-proxies over HTTP against a migrated database,
// every answer validated against the OpenAPI document: a create seals the password and answers {"set": true}, never the value; a
// merge patch needs If-Match and keeps the password with {"set": true}; a second default of a scope is 409 proxy_default_taken; a
// proxy a remote names is 409 proxy_in_use with the repository; reads need settings:read and writes settings:write. That the
// outbound clients use the proxy is the proxy area's. Integration tier, one component server, rows only; about 1.6 s.
func TestR_REPO_037_TheOutboundProxyOperations(t *testing.T) {
	e := newEnv(t, false)
	db := e.openDB("proxies")
	ring, err := secrets.Load(config.Secrets{EncryptionKeyFiles: []string{e.keyFile("2026-12", 9)}, ActiveKeyID: "2026-12"})
	if err != nil {
		t.Fatal(err)
	}
	store := outboundproxies.New(outboundproxies.Options{DB: db, Ring: ring, Changes: apiNotifier{}, Log: testenv.Quiet()})
	n := e.serveComponent(db, v1.RepositoryServices{}, func(o *v1.Options) { o.OutboundProxies = store })
	c := e.cluster(n)
	c.val = nil // the component server validates its answers itself
	admin := []string{"X-Test-Principal", uuidV4(), "X-Test-Caps", "settings:read,settings:write"}
	reader := []string{"X-Test-Principal", uuidV4(), "X-Test-Caps", "settings:read"}
	const base = "/api/v1/system/outbound-proxies"
	// The password is assembled at run time: no literal in the source looks like a credential.
	password := "proxy-" + "pw-" + uuidV4()[:8]

	t.Run("R-REPO-037 a create seals the password and never answers it", func(t *testing.T) {
		e := e.at(t)
		a := send(t, c, "POST", base, map[string]any{
			"name": "corp", "proxyUrl": "http://egress.corp.example:3128", "username": "quader",
			"password": map[string]any{"value": password}, "bypassHosts": []string{"*.Corp.Example"}, "defaultScopes": []string{"system", "repositories"},
		}, admin...)
		if a.Status != 201 || a.Header.Get("ETag") == "" || !strings.HasSuffix(a.Header.Get("Location"), base+"/corp") {
			t.Fatalf("%d %v %s", a.Status, a.Header, a.Body)
		}
		got := a.JSON(t)
		if pw, _ := got["password"].(map[string]any); pw["set"] != true || strings.Contains(string(a.Body), password) {
			t.Fatalf("%s", a.Body)
		}
		if s := got["defaultScopes"].([]any); len(s) != 2 || s[0] != "repositories" || got["bypassHosts"].([]any)[0] != "*.corp.example" {
			t.Fatalf("%s", a.Body)
		}
		if v := e.scalar(`SELECT count(*) FROM outbound_proxies WHERE name = 'corp' AND password LIKE 'v1:%' AND password NOT LIKE $1`, "%"+password+"%"); v != 1 {
			t.Fatal("the password is not stored sealed")
		}
	})
	t.Run("R-REPO-037 a scope has one default", func(t *testing.T) {
		a := send(t, c, "POST", base, map[string]any{"name": "spare", "proxyUrl": "http://spare.example:8080", "defaultScopes": []string{"system"}}, admin...)
		if a.Status != 409 || a.Code(t) != "proxy_default_taken" {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
	})
	t.Run("R-REPO-037 a merge patch needs If-Match and keeps the password with set", func(t *testing.T) {
		patch := map[string]any{"bypassHosts": nil, "password": map[string]any{"set": true}}
		if a := send(t, c, "PATCH", base+"/corp", patch, append(admin, "Content-Type", "application/merge-patch+json")...); a.Status != 428 {
			t.Fatalf("without If-Match: %d %s", a.Status, a.Body)
		}
		g := send(t, c, "GET", base+"/corp", nil, reader...)
		a := send(t, c, "PATCH", base+"/corp", patch, append(admin, "Content-Type", "application/merge-patch+json", "If-Match", g.Header.Get("ETag"))...)
		if a.Status != 200 || len(a.JSON(t)["bypassHosts"].([]any)) != 0 || a.JSON(t)["password"].(map[string]any)["set"] != true {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
	})
	t.Run("R-REPO-037 a proxy a remote names is not deleted", func(t *testing.T) {
		e := e.at(t)
		e.exec(`INSERT INTO repositories (key, format, class, config, project_id)
		        SELECT 'via-corp', 'npm', 'remote', '{"remote":{"url":"https://registry.example/","outboundProxy":{"mode":"named","name":"corp"}}}', id
		          FROM project WHERE key = 'it'`)
		a := send(t, c, "DELETE", base+"/corp", nil, admin...)
		if a.Status != 409 || a.Code(t) != "proxy_in_use" || !strings.Contains(string(a.Body), "it/via-corp") {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
		e.exec(`DELETE FROM repositories WHERE key = 'via-corp'`)
		if a := send(t, c, "DELETE", base+"/corp", nil, admin...); a.Status != 204 {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
	})
	t.Run("R-REPO-037 reads need settings:read and writes settings:write", func(t *testing.T) {
		if a := send(t, c, "GET", base, nil); a.Status != 401 {
			t.Errorf("anonymous: %d", a.Status)
		}
		if a := send(t, c, "POST", base, map[string]any{"name": "x", "proxyUrl": "http://x.example:1"}, reader...); a.Status != 403 {
			t.Errorf("a reader's create: %d %s", a.Status, a.Body)
		}
		if a := send(t, c, "GET", base, nil, reader...); a.Status != 200 {
			t.Errorf("a reader's list: %d %s", a.Status, a.Body)
		}
	})
}
