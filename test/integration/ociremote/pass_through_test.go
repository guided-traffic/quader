//go:build integration

package ociremote

import (
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// R-REPO-044, R-REPO-024: a remote of images passes its artifacts through only while its vulnerability scanning lets an image without a
// scan through. The save on a replica of the role api, the one the chart serves the management API on, refuses
// `remote.cache.storeArtifacts: false` beside `vulnerabilities.onMissingData: block` with `422 validation_failed` at
// /remote/cache/storeArtifacts, whichever of the two the write turns on, and keeps what was stored; beside `allow` the same write is
// taken. Integration tier, about 6 s (measured 5.9 s, the installation's and the api replica's start; the writes and reads 0.2 s):
// four merge patches of a few dozen bytes and two reads, no image and no request to the upstream.
func TestR_REPO_044_ARemoteOfImagesPassesThroughOnlyBesideNoMissingDataBlock(t *testing.T) {
	e := newEnv(t, options{})
	api := e.st.Start(t, testenv.ReplicaOptions{Name: "api-1", Role: "api", DialOverride: e.dial})
	path := "/api/v1/projects/" + testenv.DefaultProject + "/repositories/" + rHub
	patch := func(body map[string]any) testenv.Answer {
		t.Helper()
		return e.st.Do(api, http.MethodPatch, path, e.admin, body, "Content-Type", "application/merge-patch+json", "If-Match", "*")
	}
	missingData := func(v string) map[string]any {
		return map[string]any{"vulnerabilities": map[string]any{"enabled": true, "onMissingData": v}}
	}
	passThrough := map[string]any{"remote": map[string]any{"cache": map[string]any{"storeArtifacts": false}}}
	// stored is what the api replica answers of the two members: storeArtifacts and onMissingData.
	stored := func() string {
		t.Helper()
		a := e.st.Do(api, http.MethodGet, path, e.admin, nil)
		if a.Status != http.StatusOK {
			t.Fatalf("the read: %d %s", a.Status, a.Body)
		}
		doc := a.JSON(t)
		cache, _ := doc["remote"].(map[string]any)["cache"].(map[string]any)
		vulns, _ := doc["vulnerabilities"].(map[string]any)
		keeps := "passes"
		if cache["storeArtifacts"] == true {
			keeps = "stores"
		}
		missing, _ := vulns["onMissingData"].(string)
		return keeps + " " + missing
	}
	refused := func(t *testing.T, a testenv.Answer) {
		t.Helper()
		if a.Status != http.StatusUnprocessableEntity || !fieldError(t, a, "/remote/cache/storeArtifacts", "not_for_kind") {
			t.Fatalf("%d %s, want 422 not_for_kind at /remote/cache/storeArtifacts", a.Status, a.Body)
		}
	}

	t.Run("R-REPO-044 pass-through is refused beside the block, and the stored copy stays", func(t *testing.T) {
		if a := patch(missingData("block")); a.Status != http.StatusOK {
			t.Fatalf("the block: %d %s", a.Status, a.Body)
		}
		refused(t, patch(passThrough))
		if got := stored(); got != "stores block" {
			t.Errorf("after the refusal: %s", got)
		}
	})
	t.Run("R-REPO-044 beside allow pass-through is taken, and the block turned on later is refused", func(t *testing.T) {
		both := missingData("allow")
		both["remote"] = passThrough["remote"]
		if a := patch(both); a.Status != http.StatusOK {
			t.Fatalf("pass-through beside allow: %d %s", a.Status, a.Body)
		}
		refused(t, patch(missingData("block")))
		if got := stored(); got != "passes allow" {
			t.Errorf("after the refusal: %s", got)
		}
	})
}

// fieldError reports whether a problem names the code at the pointer.
func fieldError(t *testing.T, a testenv.Answer, pointer, code string) bool {
	t.Helper()
	list, _ := a.JSON(t)["errors"].([]any)
	for _, x := range list {
		if m, _ := x.(map[string]any); m["pointer"] == pointer && testenv.FieldRule(m) == code {
			return true
		}
	}
	return false
}
