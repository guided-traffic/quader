//go:build integration

package api

import (
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_REPO_033_AnAdministratorGivesTheSecretAgainWhereTheURLMoves drives the two rules of a remote's address on a replica of the
// role api, which serves the management API in the chart: an administrator's update that moves the url keeps no sealed credential
// (Q-REPO-503), and no remote's url, saved or tested unsaved, carries a query (Q-REPO-195). Nothing is sent to an upstream.
func TestR_REPO_033_AnAdministratorGivesTheSecretAgainWhereTheURLMoves(t *testing.T) {
	e := newEnv(t, false)
	r := e.stack.Start(t, testenv.ReplicaOptions{Name: "api-remote", Role: "api"})
	repos := "/api/v1/projects/" + testenv.DefaultProject + "/repositories"
	do := func(method, path string, body any, hdr ...string) testenv.Answer {
		t.Helper()
		return e.stack.Do(r, method, path, e.admin.token, body, hdr...)
	}
	field := func(a testenv.Answer, pointer, code string) bool {
		t.Helper()
		list, _ := a.JSON(t)["errors"].([]any)
		for _, x := range list {
			if f, _ := x.(map[string]any); f["pointer"] == pointer && f["code"] == code {
				return true
			}
		}
		return false
	}
	created := do(http.MethodPost, repos, map[string]any{"key": "npm-partner", "class": "remote", "format": "npm", "remote": map[string]any{
		"url": "https://registry.example.test/npm/", "authMode": "bearer", "password": map[string]any{"value": "t0ken"},
	}}, "Idempotency-Key", "remote-credential")
	if created.Status != http.StatusCreated {
		t.Fatalf("create: %d %s", created.Status, created.Body)
	}
	patch := func(remote map[string]any) testenv.Answer {
		t.Helper()
		return do(http.MethodPatch, repos+"/npm-partner", map[string]any{"remote": remote}, "Content-Type", "application/merge-patch+json", "If-Match", "*")
	}

	t.Run("R-REPO-033 an administrator's new path keeps no sealed credential", func(t *testing.T) {
		moved := patch(map[string]any{"url": "https://registry.example.test/other/"})
		if moved.Status != http.StatusUnprocessableEntity || moved.Code(t) != "secret_value_required" || !field(moved, "/remote/password", "secret_value_required") {
			t.Fatalf("%d %s", moved.Status, moved.Body)
		}
		if got := patch(map[string]any{"url": "https://registry.example.test/other/", "password": map[string]any{"value": "n3w"}}); got.Status != http.StatusOK {
			t.Fatalf("with a new value: %d %s", got.Status, got.Body)
		}
	})

	t.Run("R-REPO-024 no remote's url carries a query, saved or tested unsaved", func(t *testing.T) {
		for _, u := range []string{"https://registry.example.test/npm?token=t", "https://registry.example.test/?"} {
			if a := patch(map[string]any{"url": u}); a.Status != http.StatusUnprocessableEntity || !field(a, "/remote/url", "invalid_upstream_url") {
				t.Errorf("save %s: %d %s", u, a.Status, a.Body)
			}
			probe := do(http.MethodPost, "/api/v1/projects/"+testenv.DefaultProject+"/upstream-tests",
				map[string]any{"format": "npm", "remote": map[string]any{"url": u}})
			if probe.Status != http.StatusUnprocessableEntity || !field(probe, "/remote/url", "invalid_upstream_url") {
				t.Errorf("unsaved test %s: %d %s", u, probe.Status, probe.Body)
			}
		}
	})
}
