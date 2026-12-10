//go:build chart

package chart_test

import (
	"path/filepath"
	"reflect"
	"testing"

	"go.yaml.in/yaml/v3"
)

// TestDeclaredCIIssuersReachTheMigrationJob (R-CI-001): ci.issuers and the other ci.* keys under
// config are rendered into the file of the migration Job, which applies the issuers (quader migrate,
// R-CI-001, Q-CI-16), and into the file of the replicas unchanged.
// Contract of R-CI-001 (phase 5); the requirement's evidence comes from the tests of its work package.
func TestDeclaredCIIssuersReachTheMigrationJob(t *testing.T) {
	t.Parallel()
	_, docs := render(t, []string{filepath.Join(chartDir, "ci", "ha-ingress.yaml")})
	ciOf := func(t *testing.T, configMap string) map[string]any {
		t.Helper()
		cm := find(docs, "ConfigMap", configMap)
		if cm == nil {
			t.Fatalf("no ConfigMap %s", configMap)
		}
		var cfg map[string]any
		if err := yaml.Unmarshal([]byte(str(cm, "data", "quader.yaml")), &cfg); err != nil {
			t.Fatal(err)
		}
		got, _ := cfg["ci"].(map[string]any)
		if got == nil {
			t.Fatalf("%s has no ci section", configMap)
		}
		return got
	}
	wantIssuers := []any{map[string]any{
		"name": "gitlab-main", "kind": "gitlab", "issuer": "https://gitlab.example.com", "public_issuer": false,
		"allowed_audiences": []any{"https://packages.example.com"}, "ca_bundle_ref": "file:/var/run/secrets/gitlab-ca/ca.crt",
	}}
	for _, name := range []string{"quader-migrate", "quader-config"} {
		t.Run("the file of "+name+" carries ci.issuers and the ci keys", func(t *testing.T) { // R-CI-001
			t.Parallel()
			ci := ciOf(t, name)
			if !reflect.DeepEqual(ci["issuers"], wantIssuers) {
				t.Fatalf("ci.issuers = %#v", ci["issuers"])
			}
			if at(ci, "token", "max_ttl") != "30m" || !reflect.DeepEqual(at(ci, "exchange", "rate_limit", "exempt_cidrs"), []any{"10.20.0.0/16"}) {
				t.Fatalf("ci = %#v", ci)
			}
		})
	}
}

// ciProviderSets declares a GitHub connection with an app and a Forgejo one without (R-CI-037).
func ciProviderSets(extra ...string) []string {
	return append([]string{
		"config.ci.providers[0].name=gh", "config.ci.providers[0].kind=github", "config.ci.providers[0].client_id=Iv1.abc",
		"config.ci.providers[1].name=forge", "config.ci.providers[1].kind=forgejo", "config.ci.providers[1].web_url=https://code.example.com",
	}, extra...)
}

// TestR_CI_037_ProviderConnectionSecrets: the app secret of a provider connection is mounted into the api pods only and its path is
// rendered into the connection's entry; the other keys of the entry and the connection without an app stay as written.
func TestR_CI_037_ProviderConnectionSecrets(t *testing.T) {
	t.Parallel()
	t.Run("secrets.ciProviders mounts the app secret into api pods and renders client_secret_file", func(t *testing.T) {
		t.Parallel()
		_, docs := render(t, required(), ciProviderSets("secrets.ciProviders[0].name=gh", "secrets.ciProviders[0].existingSecret=quader-ci-gh")...)
		providers := list(configOf(t, docs), "ci", "providers")
		if len(providers) != 2 || str(providers[0], "client_secret_file") != "/var/run/secrets/quader/ci-provider-gh/client-secret" ||
			str(providers[0], "client_id") != "Iv1.abc" || at(providers[1], "client_secret_file") != nil || str(providers[1], "web_url") != "https://code.example.com" {
			t.Fatalf("ci.providers = %v", providers)
		}
		pod := at(find(docs, "Deployment", "quader-api"), "spec", "template", "spec")
		vol := secretVolume(pod, "quader-ci-gh")
		if vol == nil {
			t.Fatal("quader-api does not mount quader-ci-gh")
		}
		if m := mountOf(pod, vol); str(m, "mountPath") != "/var/run/secrets/quader/ci-provider-gh" || at(m, "readOnly") != true {
			t.Errorf("mount = %v", m)
		}
		for _, pod := range []any{
			at(find(docs, "Deployment", "quader-packages"), "spec", "template", "spec"),
			at(find(docs, "Deployment", "quader-worker"), "spec", "template", "spec"),
			at(find(docs, "Job", "quader-migrate"), "spec", "template", "spec"),
		} {
			if secretVolume(pod, "quader-ci-gh") != nil {
				t.Error("a pod that is not api mounts the app secret")
			}
		}
	})

	t.Run("the secret entries are validated", func(t *testing.T) {
		t.Parallel()
		renderFails(t, required(), ciProviderSets(), "config.ci.providers entry \"gh\"", "secrets.ciProviders")
		renderFails(t, required(), ciProviderSets("secrets.ciProviders[0].name=other", "secrets.ciProviders[0].existingSecret=x"), "secrets.ciProviders[0].name", "config.ci.providers")
		renderFails(t, required(), ciProviderSets("secrets.ciProviders[0].name=gh", "secrets.ciProviders[0].existingSecret=x",
			"config.ci.providers[0].client_secret_file=/x"), "client_secret_file", "managed")
		renderFails(t, required(), ciProviderSets("secrets.ciProviders[0].name=gh", "secrets.ciProviders[0].existingSecret=x",
			"secrets.ciProviders[1].name=gh", "secrets.ciProviders[1].existingSecret=y"), "two entries", "gh")
	})
}
