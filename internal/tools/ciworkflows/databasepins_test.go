package ciworkflows

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// tools/check-database-pins.sh, a step of `make versions-check` (Q-ARCH-1280): every tier runs one Valkey and one PostgreSQL version.
// It runs here against tools/versions.env and against copies that break the rule once each.
func TestDatabasePinsHoldOneVersion(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(filepath.Join(repoRoot, "tools", "versions.env"))
	if err != nil {
		t.Fatal(err)
	}
	pins := string(raw)
	pg := envLine(t, pins, "INTEGRATION_POSTGRES_IMAGE=")
	cases := []struct {
		name, env, want string
	}{
		{"the repository's pins", pins, ""},
		{
			"a second Valkey pin", pins + "DEV_VALKEY_IMAGE=docker.io/valkey/valkey:9.1.3-alpine3.24@sha256:" + strings.Repeat("0", 64) + "\n",
			"DEV_VALKEY_IMAGE is a second Valkey pin",
		},
		{
			"a third PostgreSQL pin", pins + "PERF_POSTGRES_IMAGE=docker.io/library/postgres:18.7@sha256:" + strings.Repeat("0", 64) + "\n",
			"PERF_POSTGRES_IMAGE is a third PostgreSQL pin",
		},
		{
			"the dev profile on another PostgreSQL version",
			strings.Replace(pins, pg, "INTEGRATION_POSTGRES_IMAGE=docker.io/library/postgres:17.9@sha256:"+strings.Repeat("0", 64), 1),
			"INTEGRATION_POSTGRES_IMAGE runs '17.9'",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			env := filepath.Join(t.TempDir(), "versions.env")
			write(t, env, c.env)
			out, err := exec.Command("bash", filepath.Join(repoRoot, "tools", "check-database-pins.sh"), env).CombinedOutput()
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
