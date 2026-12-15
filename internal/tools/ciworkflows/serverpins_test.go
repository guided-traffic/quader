package ciworkflows

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// tools/check-server-pins.sh, a step of `make versions-check` (Q-ARCH-1280, Q-ARCH-1290, Q-ARCH-1291): every tier runs one Valkey,
// one SeaweedFS and one PostgreSQL version, and each chart of the dev profile and its images are one release. It runs here against
// tools/versions.env and against copies that break the rule once each.
func TestServerPinsHoldOneVersion(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(filepath.Join(repoRoot, "tools", "versions.env"))
	if err != nil {
		t.Fatal(err)
	}
	pins := string(raw)
	pg := envLine(t, pins, "INTEGRATION_POSTGRES_IMAGE=")
	operator := envLine(t, pins, "DEV_VALKEY_OPERATOR_CHART_VERSION=")
	// retag replaces the tag of the image pin name, keeping its digest.
	retag := func(name, tag string) string {
		line := envLine(t, pins, name+"=")
		ref, digest, _ := strings.Cut(line, "@")
		return strings.Replace(pins, line, ref[:strings.LastIndex(ref, ":")+1]+tag+"@"+digest, 1)
	}
	cases := []struct {
		name, env, want string
	}{
		{"the repository's pins", pins, ""},
		{
			"a second Valkey pin", pins + "DEV_VALKEY_IMAGE=docker.io/valkey/valkey:9.1.3-alpine3.24@sha256:" + strings.Repeat("0", 64) + "\n",
			"DEV_VALKEY_IMAGE is another valkey pin",
		},
		{
			"a third PostgreSQL pin", pins + "PERF_POSTGRES_IMAGE=docker.io/library/postgres:18.7@sha256:" + strings.Repeat("0", 64) + "\n",
			"PERF_POSTGRES_IMAGE is another postgres pin",
		},
		{
			"the dev profile on another PostgreSQL version",
			strings.Replace(pins, pg, "INTEGRATION_POSTGRES_IMAGE=docker.io/library/postgres:17.9@sha256:"+strings.Repeat("0", 64), 1),
			"INTEGRATION_POSTGRES_IMAGE runs '17.9'",
		},
		{
			"a second SeaweedFS pin", pins + "DEV_SEAWEEDFS_IMAGE=docker.io/chrislusf/seaweedfs:4.50@sha256:" + strings.Repeat("0", 64) + "\n",
			"DEV_SEAWEEDFS_IMAGE is another seaweedfs pin",
		},
		{
			"the Valkey operator's chart on another version than its image",
			strings.Replace(pins, operator, "DEV_VALKEY_OPERATOR_CHART_VERSION=1.14.12", 1),
			"DEV_VALKEY_OPERATOR_CHART_VERSION is '1.14.12'",
		},
		{
			"the secret generator's image on another version than its chart", retag("DEV_ISO_IMAGE", "1.6.13"),
			"DEV_ISO_IMAGE runs '1.6.13' instead of '" + envValue(t, pins, "DEV_ISO_CHART_VERSION") + "'",
		},
		{
			"one of cert-manager's four images on another version than its chart", retag("DEV_CERT_MANAGER_STARTUPAPICHECK_IMAGE", "v1.21.2"),
			"DEV_CERT_MANAGER_STARTUPAPICHECK_IMAGE runs 'v1.21.2' instead of '" + envValue(t, pins, "DEV_CERT_MANAGER_CHART_VERSION") + "'",
		},
		{
			// The chart's appVersion is its version with a leading v: the bare version is another tag.
			"HAProxy Ingress's image tagged with the chart's version instead of its appVersion",
			retag("DEV_HAPROXY_INGRESS_IMAGE", envValue(t, pins, "DEV_HAPROXY_INGRESS_CHART_VERSION")),
			"DEV_HAPROXY_INGRESS_IMAGE runs '" + envValue(t, pins, "DEV_HAPROXY_INGRESS_CHART_VERSION") + "' instead of 'v",
		},
		{
			"Envoy Gateway's image on another version than its chart", retag("DEV_ENVOY_GATEWAY_IMAGE", "v1.9.9"),
			"DEV_ENVOY_GATEWAY_IMAGE runs 'v1.9.9' instead of '" + envValue(t, pins, "DEV_ENVOY_GATEWAY_CHART_VERSION") + "'",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			env := filepath.Join(t.TempDir(), "versions.env")
			write(t, env, c.env)
			out, err := exec.Command("bash", filepath.Join(repoRoot, "tools", "check-server-pins.sh"), env).CombinedOutput()
			if c.want == "" {
				if err != nil {
					t.Fatalf("refused: %v\n%s", err, out)
				}
				return
			}
			if err == nil || !strings.Contains(string(out), c.want) {
				t.Fatalf("want a refusal naming %q, got %v:\n%s", c.want, err, out)
			}
		})
	}
}

// envValue returns the value of the line of text that sets name.
func envValue(t *testing.T, text, name string) string {
	t.Helper()
	return strings.TrimPrefix(envLine(t, text, name+"="), name+"=")
}

// envLine returns the line of text that starts with prefix.
func envLine(t *testing.T, text, prefix string) string {
	t.Helper()
	for l := range strings.SplitSeq(text, "\n") {
		if strings.HasPrefix(l, prefix) {
			return l
		}
	}
	t.Fatalf("no line starts with %q", prefix)
	return ""
}
