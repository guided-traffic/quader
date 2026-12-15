//go:build integration

package cleanup

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

// TestR_STOR_041_AnImagesSharedManifestCarriesNoMarkOfOneTag: an image's one manifest is tagged a and b; a rule schedules the deletion of
// a. The tag item of a carries the mark, the tag item of b and the manifest both tags share carry none, in their reads and in their
// folders' rows; the execution removes the tag a alone, the manifest and b stay (storage.md Q-STOR-815, R-STOR-038). Integration, about
// 2 s, one manifest, a config and a layer of a few hundred bytes.
func TestR_STOR_041_AnImagesSharedManifestCarriesNoMarkOfOneTag(t *testing.T) {
	e := newEnv(t)
	const v2 = "/v2/it/images/app"
	digest := func(b []byte) string { s := sha256.Sum256(b); return "sha256:" + hex.EncodeToString(s[:]) }
	cfg, layer := []byte(`{"architecture":"amd64","os":"linux"}`), []byte("a layer of a few bytes")
	for _, b := range [][]byte{cfg, layer} {
		if a := e.do("POST", v2+"/blobs/uploads/?digest="+digest(b), e.tokMaint, b, "Content-Type", "application/octet-stream"); a.Status != http.StatusCreated {
			t.Fatalf("blob: %d %s", a.Status, a.Body)
		}
	}
	manifest, _ := json.Marshal(map[string]any{
		"schemaVersion": 2, "mediaType": "application/vnd.oci.image.manifest.v1+json",
		"config": map[string]any{"mediaType": "application/vnd.oci.image.config.v1+json", "digest": digest(cfg), "size": len(cfg)},
		"layers": []any{map[string]any{"mediaType": "application/vnd.oci.image.layer.v1.tar", "digest": digest(layer), "size": len(layer)}},
	})
	for _, tag := range []string{"a", "b"} {
		if a := e.do("PUT", v2+"/manifests/"+tag, e.tokMaint, manifest, "Content-Type", "application/vnd.oci.image.manifest.v1+json"); a.Status != http.StatusCreated {
			t.Fatalf("tag %s: %d %s", tag, a.Status, a.Body)
		}
	}
	// b is the newest tag, so the latest-protection holds b and not a.
	e.st.Exec(`UPDATE package_versions pv SET created_at = now() - interval '200 days'
		FROM packages p, repositories r WHERE p.id = pv.package_id AND r.id = p.repo_id AND r.key = 'images' AND pv.version = 'a'`)

	const imgRules = "/api/v1/projects/it/repositories/images/cleanup-rules"
	e.must(e.do("POST", imgRules, e.tokMaint, map[string]any{
		"key": "old-tags", "lifetime": "once", "runAt": time.Now().Add(24 * time.Hour).Format(time.RFC3339),
		"spec": map[string]any{"conditions": map[string]any{"olderThanDays": 30}},
	}), 201)
	run := e.must(e.do("POST", imgRules+"/old-tags/runs", e.tokMaint, nil), 202)
	if run = e.waitRun(run["id"].(string)); run["status"] != "completed" || num(run["marked"]) != 1 {
		t.Fatalf("%v", run)
	}

	const items = "/api/v1/projects/it/repositories/images/items?path="
	cleanupOf := func(path string) any {
		t.Helper()
		return e.must(e.do("GET", items+path, e.tokMaint, nil), 200)["cleanup"]
	}
	if c, _ := cleanupOf("app/_tags/a").(map[string]any); c == nil || c["rule"] != "old-tags" ||
		c["version"].(map[string]any)["version"] != "a" {
		t.Fatalf("the tag item of a: %v", c)
	}
	manifestPath := "app/_manifests/" + digest(manifest)
	for _, p := range []string{"app/_tags/b", manifestPath} {
		if c := cleanupOf(p); c != nil {
			t.Fatalf("%s carries %v", p, c)
		}
	}
	for folder, want := range map[string]int{"app/_tags": 1, "app/_manifests": 0} {
		n := 0
		for _, row := range e.must(e.do("GET", "/api/v1/projects/it/repositories/images/children?path="+folder, e.tokMaint, nil), 200)["items"].([]any) {
			if row.(map[string]any)["cleanup"] != nil {
				n++
			}
		}
		if n != want {
			t.Fatalf("%s: %d marked rows, want %d", folder, n, want)
		}
	}

	run = e.must(e.do("POST", imgRules+"/old-tags/execute", e.tokMaint, nil), 202)
	if run = e.waitRun(run["id"].(string)); run["status"] != "completed" || num(run["removed"]) != 1 {
		t.Fatalf("%v", run)
	}
	if a := e.do("GET", items+"app/_tags/a", e.tokMaint, nil); a.Status != http.StatusNotFound {
		t.Fatalf("the tag a after the execution: %d", a.Status)
	}
	for _, p := range []string{"app/_tags/b", manifestPath} {
		e.must(e.do("GET", items+p, e.tokMaint, nil), 200)
	}
}
