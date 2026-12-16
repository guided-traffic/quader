//go:build integration

package api

import (
	"strings"
	"testing"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/clientcerts"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/secrets"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_REPO_034_TheClientCertificateOperations: the operations of /api/v1/system/client-certificates over HTTP against a migrated
// database, every answer validated against the OpenAPI document: a create seals the key and answers the leaf's facts, never the key;
// a create without hosts is 422; a password-protected key is 422 encrypted_key_unsupported; a certificate a remote names is 409 certificate_in_use with the
// repository; reads need settings:read and writes settings:write. That the outbound clients present it is the proxy area's.
// Integration tier, one component server, rows only; about 1.5 s.
func TestR_REPO_034_TheClientCertificateOperations(t *testing.T) {
	e := newEnv(t, false)
	db := e.openDB("clientcerts")
	ring, err := secrets.Load(config.Secrets{EncryptionKeyFiles: []string{e.keyFile("2026-12", 9)}, ActiveKeyID: "2026-12"})
	if err != nil {
		t.Fatal(err)
	}
	store := clientcerts.New(clientcerts.Options{DB: db, Ring: ring, Changes: apiNotifier{}})
	n := e.serveComponent(db, v1.RepositoryServices{}, func(o *v1.Options) { o.ClientCertificates = store })
	c := e.cluster(n)
	c.val = nil // the component server validates its answers itself
	admin := []string{"X-Test-Principal", uuidV4(), "X-Test-Caps", "settings:read,settings:write"}
	reader := []string{"X-Test-Principal", uuidV4(), "X-Test-Caps", "settings:read"}
	const base = "/api/v1/system/client-certificates"
	_, bundle := testenv.ClientPKI(t, "quader-it-client")
	key := bundle[strings.Index(bundle, "-----BEGIN PRIVATE KEY-----"):]

	t.Run("R-REPO-034 a create seals the key and answers the leaf's facts", func(t *testing.T) {
		e := e.at(t)
		a := send(t, c, "POST", base, map[string]any{"name": "partner", "pem": map[string]any{"value": bundle}, "hosts": []string{"Registry.Partner.Example"}}, admin...)
		if a.Status != 201 || !strings.HasSuffix(a.Header.Get("Location"), base+"/partner") {
			t.Fatalf("%d %v %s", a.Status, a.Header, a.Body)
		}
		got := a.JSON(t)
		if got["subject"] != "CN=quader-it-client" || len(got["fingerprint"].(string)) != 64 || strings.Contains(string(a.Body), "PRIVATE KEY") ||
			!strings.Contains(string(a.Body), `"hosts":["registry.partner.example"]`) {
			t.Fatalf("%s", a.Body)
		}
		if v := e.scalar(`SELECT count(*) FROM client_certificates WHERE name = 'partner' AND private_key LIKE 'v1:%' AND private_key NOT LIKE '%PRIVATE KEY%'`); v != 1 {
			t.Fatal("the key is not stored sealed")
		}
	})
	t.Run("R-REPO-034 a certificate names its hosts", func(t *testing.T) {
		a := send(t, c, "POST", base, map[string]any{"name": "anywhere", "pem": map[string]any{"value": bundle}, "hosts": []string{}}, admin...)
		if a.Status != 422 || !strings.Contains(string(a.Body), `"/hosts"`) {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
	})
	t.Run("R-REPO-034 a password-protected key is refused", func(t *testing.T) {
		enc := strings.Replace(bundle, key, "-----BEGIN ENCRYPTED PRIVATE KEY-----\nAAAA\n-----END ENCRYPTED PRIVATE KEY-----\n", 1)
		a := send(t, c, "POST", base, map[string]any{"name": "locked", "pem": map[string]any{"value": enc}, "hosts": []string{"registry.partner.example"}}, admin...)
		if a.Status != 422 || a.Code(t) != "encrypted_key_unsupported" {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
	})
	t.Run("R-REPO-034 a certificate a remote names is not deleted", func(t *testing.T) {
		e := e.at(t)
		e.exec(`INSERT INTO repositories (key, format, class, config, project_id)
		        SELECT 'via-partner', 'npm', 'remote', '{"remote":{"url":"https://registry.example/","clientCertificate":"partner"}}', id
		          FROM project WHERE key = 'it'`)
		l := send(t, c, "GET", base, nil, reader...)
		if l.Status != 200 || !strings.Contains(string(l.Body), "it/via-partner") {
			t.Fatalf("%d %s", l.Status, l.Body)
		}
		a := send(t, c, "DELETE", base+"/partner", nil, admin...)
		if a.Status != 409 || a.Code(t) != "certificate_in_use" || !strings.Contains(string(a.Body), "it/via-partner") {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
		e.exec(`DELETE FROM repositories WHERE key = 'via-partner'`)
		if a := send(t, c, "DELETE", base+"/partner", nil, admin...); a.Status != 204 {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
	})
	t.Run("R-REPO-034 reads need settings:read and writes settings:write", func(t *testing.T) {
		if a := send(t, c, "GET", base, nil); a.Status != 401 {
			t.Errorf("anonymous: %d", a.Status)
		}
		if a := send(t, c, "POST", base, map[string]any{"name": "x", "pem": map[string]any{"value": bundle}, "hosts": []string{"x.example"}}, reader...); a.Status != 403 {
			t.Errorf("a reader's create: %d %s", a.Status, a.Body)
		}
	})
}
