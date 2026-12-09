//go:build e2e

package e2e

import (
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// runFormatJourney runs one file of a format's browser journeys (web/e2e/formats/<format>/<file>, playwright.formats.config.ts,
// Q-ARCH-1095) against the scatter profile, with axe, and fails on any failure of any journey in it. A format's journeys run in its own
// e2e leg, from a test of its set; what is the same for every format stays in the journeys of TestE1_11Journeys (access-long).
// extraEnv passes what a journey needs of its set (QUADER_E2E_*). The suite needs `npm ci` in web/ and `npx playwright install
// --with-deps chromium` on the host; without them the test fails and says what to run, it does not skip.
func runFormatJourney(t *testing.T, format, file string, extraEnv ...string) {
	t.Helper()
	spec := filepath.Join("formats", format, file)
	dir := filepath.Join(cfg.repo, "web", "e2e")
	if _, err := os.Stat(filepath.Join(dir, spec)); err != nil {
		t.Fatalf("the journey %s is missing (%v)", spec, err)
	}
	if _, err := os.Stat(filepath.Join(cfg.repo, "web", "node_modules", ".bin", "playwright")); err != nil {
		t.Fatal("the Playwright suite is not installed; run `npm ci` in web/ and `npx playwright install --with-deps chromium`")
	}
	useScatter(t)
	// The journeys sign in with the break-glass password; a lockout left by an earlier test would fail them for a reason that is not the UI.
	adminAPI(t).do(http.MethodPost, "/api/v1/users/admin/unlock", nil).want(t, "unlock break-glass", 204)
	name := format + "-" + strings.TrimSuffix(file, ".spec.ts")
	args := append([]string{"playwright", "test", "--config", "playwright.formats.config.ts", spec}, strings.Fields(os.Getenv("QUADER_E2E_PLAYWRIGHT_ARGS"))...)
	cmd := exec.Command("npx", args...)
	cmd.Dir = dir
	reportFile := filepath.Join(cfg.repo, ".out", "playwright", "journeys-"+name+".json")
	_ = os.Remove(reportFile)
	cmd.Env = append(append(os.Environ(), extraEnv...),
		"QUADER_E2E_EDGE_URL="+cfg.edgeURL,
		"QUADER_E2E_KEYCLOAK_ADDR="+keycloakAddr(t),
		"NODE_EXTRA_CA_CERTS="+cfg.caFile,
		"QUADER_E2E_ALICE_PASSWORD="+secretValue(t, "quader-keycloak", "alice-password"),
		"QUADER_E2E_BOB_PASSWORD="+secretValue(t, "quader-keycloak", "bob-password"),
		"QUADER_E2E_BREAKGLASS_PASSWORD="+secretValue(t, "quader-break-glass", "password"),
		"QUADER_E2E_ADMIN_TOKEN="+adminToken(t),
		"PLAYWRIGHT_JSON_OUTPUT_NAME="+reportFile,
	)
	out, err := cmd.CombinedOutput()
	_ = os.WriteFile(filepath.Join(cfg.out, "playwright-"+name+".log"), out, 0o644)
	// One subtest per journey, named by its title (which carries the requirement IDs), so that the report says which journey failed.
	specs := playwrightSpecs(t, reportFile)
	for _, sp := range specs {
		t.Run(sp.Title, func(t *testing.T) {
			if !sp.OK {
				t.Errorf("journey %s failed (see playwright-%s.log and .out/playwright/report)", sp.File, name)
			}
		})
	}
	if err != nil {
		t.Fatalf("playwright: %v\n%s", err, tail(string(out), 6000))
	}
	if len(specs) == 0 {
		t.Fatalf("playwright ran no journey:\n%s", tail(string(out), 2000))
	}
	t.Logf("playwright: %d journeys of %s passed\n%s", len(specs), spec, tail(string(out), 1500))
}
