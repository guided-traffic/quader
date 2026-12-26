//go:build chart

package chart_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestR_BAS_032_EveryRenderNeedsTheSigningKeysSecret (R-BAS-032, R-BAS-045, Q-BAS-98): no backend renders without
// secrets.signingKey.existingSecret, and the error carries the command that makes the Secret in the release's namespace; with it
// every backend mounts the key and names its file, and the chart renders no Secret of its own.
func TestR_BAS_032_EveryRenderNeedsTheSigningKeysSecret(t *testing.T) {
	t.Parallel()
	const without = "secrets.signingKey.existingSecret="
	backends := map[string]struct {
		files []string
		sets  []string
	}{
		"ephemeral volume":   {bstRequired(), nil},
		"persistent volume":  {[]string{bastionSet("persistent-routed")}, nil},
		"emptyDir":           {[]string{bastionSet("existing-tls")}, nil},
		"bucket with Valkey": {[]string{bastionSet("bucket-valkey")}, nil},
		"bucket":             {[]string{bastionSet("bucket-valkey")}, []string{"config.valkey.mode=none"}},
	}
	for name, b := range backends {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			bstFails(t, b.files, append([]string{without}, b.sets...), "secrets.signingKey.existingSecret is required", "never creates a Secret",
				"kubectl -n default create secret generic quader-bastion-signing", "--from-file=key=<(head -c 32 /dev/urandom)")
			_, docs := bstRender(t, b.files, append([]string{"secrets.signingKey.existingSecret=signing", "secrets.signingKey.key=hmac"}, b.sets...)...)
			if got := at(bstConfig(t, docs), "bastion", "signing_key_file"); got != "/var/run/secrets/quader/signing-key/key" {
				t.Errorf("bastion.signing_key_file = %v", got)
			}
			v := volumeNamed(at(bstWorkload(t, docs), "spec", "template", "spec"), "secret-signing-key")
			if str(v, "secret", "secretName") != "signing" || str(v, "secret", "items", "0", "key") != "hmac" || str(v, "secret", "items", "0", "path") != "key" {
				t.Errorf("the signing key's volume = %v", v)
			}
			if n := len(ofKind(docs, "Secret")); n != 0 {
				t.Errorf("the chart renders %d Secrets", n)
			}
		})
	}
	t.Run("the command names the namespace of the release", func(t *testing.T) {
		t.Parallel()
		_, stderr, err := helm(t, "template", bastionRelease, bastionDir(), "--namespace", "partners", "-f", bastionSet("required-only"), "--set", without)
		if err == nil || !strings.Contains(stderr, "kubectl -n partners create secret generic") {
			t.Errorf("err = %v:\n%s", err, stderr)
		}
	})
}

// TestR_BAS_045_NoChartCallsAFunctionThatDiffersBetweenTwoRenders (R-BAS-045, Q-BAS-98, ADR-079): a template that reads the cluster
// or draws a random value renders something else where it runs without a cluster and at the next render, so no template of any
// chart calls such a function. The one exception is the chart quader's replica count of a live, autoscaled Deployment (R-HA-032,
// Q-HA-91). Reads the templates, no helm.
func TestR_BAS_045_NoChartCallsAFunctionThatDiffersBetweenTwoRenders(t *testing.T) {
	t.Parallel()
	action := regexp.MustCompile(`(?s)\{\{.*?\}\}`)
	quoted := regexp.MustCompile("(?s)/\\*.*?\\*/|\"(?:\\\\.|[^\"\\\\])*\"|`[^`]*`")
	varies := regexp.MustCompile(`(^|[^.$\w-])(lookup|rand\w+|gen(PrivateKey|CA|CAWithKey|SelfSignedCert|SelfSignedCertWithKey|SignedCert|SignedCertWithKey)|uuidv4|now|ago|shuffle|htpasswd|bcrypt|encryptAES|getHostByName)\b`)
	calls := func(text string) (out []string) {
		for _, a := range action.FindAllString(text, -1) {
			if m := varies.FindStringSubmatch(quoted.ReplaceAllString(a, `""`)); m != nil {
				out = append(out, m[2])
			}
		}
		return out
	}
	if got := calls(`{{ $s := lookup "v1" "Secret" .Release.Namespace "k" }}{{ randAlphaNum 32 | b64enc }}{{- fail "now" -}}{{ .Values.now }}`); strings.Join(got, ",") != "lookup,randAlphaNum" {
		t.Fatalf("the check itself finds %v", got)
	}
	var read int
	err := filepath.WalkDir(filepath.Join(repoRoot, "deploy", "helm"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.Contains(filepath.ToSlash(p), "/templates/") {
			return err
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		read++
		text := string(raw)
		if strings.HasPrefix(p, filepath.Join(chartDir, "templates")) {
			text = strings.ReplaceAll(text, `lookup "apps/v1" "Deployment"`, "liveReplicas")
		}
		if got := calls(text); len(got) != 0 {
			t.Errorf("%s calls %s: a render would differ from the next one", p, strings.Join(got, ", "))
		}
		return nil
	})
	if err != nil || read < 30 {
		t.Fatalf("read %d templates: %v", read, err)
	}
}

// TestR_BAS_061_TheNotesSayWhetherTheCacheIsPlain (R-BAS-061, R-BAS-032): the install notes say for each backend whether what the
// cache keeps is encrypted, and which Secret holds the signing key.
func TestR_BAS_061_TheNotesSayWhetherTheCacheIsPlain(t *testing.T) {
	t.Parallel()
	const key = "secrets.cacheKey.existingSecret=quader-bastion-cache-key"
	for _, c := range []struct {
		name, file string
		sets       []string
		want       string
	}{
		{"volume", "required-only", nil, "cache           volume, plain (no secrets.cacheKey)"},
		{"volume with a cache key", "required-only", []string{key}, "cache           volume, encrypted (secrets.cacheKey)"},
		{"persistent volume", "persistent-routed", nil, "cache           volume (persistent volume per pod), plain (no secrets.cacheKey)"},
		{"bucket", "bucket-valkey", nil, "cache           bucket, plain (no secrets.cacheKey)"},
		{"bucket with a cache key", "bucket-valkey", []string{key}, "cache           bucket, encrypted (secrets.cacheKey)"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got := bstNotes(t, []string{bastionSet(c.file)}, c.sets...)
			for _, want := range []string{c.want, "the Secret quader-bastion-signing, key key"} {
				if !strings.Contains(got, want) {
					t.Errorf("the notes lack %q:\n%s", want, got)
				}
			}
		})
	}
}

// TestR_BAS_040_StaticMetricsAuthentication (R-BAS-040): config.metrics.auth is none by default; static needs the Secret of
// secrets.metricsToken, mounts it, names its file, and gives the ServiceMonitor the same Secret, which the Prometheus operator reads
// in the ServiceMonitor's own namespace.
func TestR_BAS_040_StaticMetricsAuthentication(t *testing.T) {
	t.Parallel()
	const auth, secret, monitor = "config.metrics.auth=static", "secrets.metricsToken.existingSecret=quader-bastion-metrics", "metrics.serviceMonitor.enabled=true"
	t.Run("none by default: no mount, no file, no authorization", func(t *testing.T) {
		t.Parallel()
		_, docs := bstRender(t, bstRequired(), monitor)
		cfg := bstConfig(t, docs)
		if at(cfg, "metrics", "auth") != "none" || at(cfg, "metrics", "bearer_token_file") != nil {
			t.Errorf("metrics = %v", at(cfg, "metrics"))
		}
		if volumeNamed(at(bstWorkload(t, docs), "spec", "template", "spec"), "secret-metrics") != nil {
			t.Error("the metrics token is mounted without static")
		}
		if a := at(find(docs, "ServiceMonitor", bastionRelease), "spec", "endpoints", "0", "authorization"); a != nil {
			t.Errorf("authorization = %v", a)
		}
	})
	t.Run("static without the Secret is refused", func(t *testing.T) {
		t.Parallel()
		bstFails(t, bstRequired(), []string{auth}, "config.metrics.auth: static", "secrets.metricsToken.existingSecret")
	})
	t.Run("static with the Secret", func(t *testing.T) {
		t.Parallel()
		_, docs := bstRender(t, bstRequired(), auth, secret, monitor, "secrets.metricsToken.key=scrape")
		if got := at(bstConfig(t, docs), "metrics", "bearer_token_file"); got != "/var/run/secrets/quader/metrics/token" {
			t.Errorf("metrics.bearer_token_file = %v", got)
		}
		v := volumeNamed(at(bstWorkload(t, docs), "spec", "template", "spec"), "secret-metrics")
		if str(v, "secret", "secretName") != "quader-bastion-metrics" || str(v, "secret", "items", "0", "key") != "scrape" || str(v, "secret", "items", "0", "path") != "token" {
			t.Errorf("the token's volume = %v", v)
		}
		a := at(find(docs, "ServiceMonitor", bastionRelease), "spec", "endpoints", "0", "authorization")
		if str(a, "type") != "Bearer" || str(a, "credentials", "name") != "quader-bastion-metrics" || str(a, "credentials", "key") != "scrape" {
			t.Errorf("authorization = %v", a)
		}
	})
	t.Run("a ServiceMonitor in another namespace cannot read the token's Secret, with or without TLS", func(t *testing.T) {
		t.Parallel()
		bstFails(t, bstRequired(), []string{auth, secret, monitor, "tls.enabled=false", "metrics.serviceMonitor.namespace=monitoring"},
			"metrics.serviceMonitor.namespace", "config.metrics.auth")
		bstRender(t, bstRequired(), monitor, "tls.enabled=false", "metrics.serviceMonitor.namespace=monitoring")
	})
}
