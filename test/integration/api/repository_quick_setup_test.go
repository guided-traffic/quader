//go:build integration

package api

import (
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_API_023_QuickSetupOnTheWire is the wire form of quick setup (R-REPO-015, R-API-023, Q-API-552) on a replica of the role api,
// every answer validated against the document: a system-only format is refused at /format, a refused part is
// named by a pointer into it, and the set answers its three documents by part. The transaction and the keys are the repository
// area's (TestR_REPO_015_QuickSetup). Rows only, no upstream contacted.
func TestR_API_023_QuickSetupOnTheWire(t *testing.T) {
	e := newEnv(t, false)
	r := e.stack.Start(t, testenv.ReplicaOptions{Name: "quick", Role: "api"})
	const path = "/api/v1/projects/it/repositories/quick-setup"
	pointer := func(a testenv.Answer) string {
		errors, _ := a.JSON(t)["errors"].([]any)
		if len(errors) == 0 {
			return ""
		}
		p, _ := errors[0].(map[string]any)["pointer"].(string)
		return p
	}

	noSet := e.stack.Do(r, http.MethodPost, path, e.admin.token, map[string]any{"format": "clamav"})
	if noSet.Status != http.StatusUnprocessableEntity || pointer(noSet) != "/format" {
		t.Fatalf("a system-only format: %d %s", noSet.Status, noSet.Body)
	}
	refused := e.stack.Do(r, http.MethodPost, path, e.admin.token, map[string]any{
		"format": "generic", "remote": map[string]any{"remote": map[string]any{"url": "ftp://files.example.test/"}},
	})
	if refused.Status != http.StatusUnprocessableEntity || pointer(refused) != "/remote/remote/url" {
		t.Fatalf("a remote with an ftp address: %d %s", refused.Status, refused.Body)
	}
	created := e.stack.Do(r, http.MethodPost, path, e.admin.token, map[string]any{
		"format": "generic", "remote": map[string]any{"remote": map[string]any{"url": "https://files.example.test/"}},
		"virtual": map[string]any{"key": "qs-files"},
	}, "Idempotency-Key", "qs-create")
	if created.Status != http.StatusCreated {
		t.Fatalf("quick setup: %d %s", created.Status, created.Body)
	}
	virtual, _ := created.JSON(t)["virtual"].(map[string]any)
	section, _ := virtual["virtual"].(map[string]any)
	members, _ := section["members"].([]any)
	if virtual["key"] != "qs-files" || len(members) != 2 || members[0] != "generic-local" {
		t.Fatalf("the set of a quick setup: %s", created.Body)
	}
}
