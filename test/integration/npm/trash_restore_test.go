//go:build integration

package npm

import (
	"encoding/json"
	"testing"
)

// TestR_STOR_023_ARestoredNpmVersionIsListedAgain: a version deleted into the trash can and restored by its deletion's id is listed by
// the package document again, its tarball is served, and the tombstone its deletion wrote is lifted (R-NPM-008), over HTTP against the
// whole application, without the npm client. Integration, area npm, one publish of a few hundred bytes; about one second beside the
// replica's start.
func TestR_STOR_023_ARestoredNpmVersionIsListedAgain(t *testing.T) {
	e := newEnv(t)
	a := e.replica("web-a")
	e.mustPublish(a, "npm-local", e.tokA, pkg{Name: "widget", Version: "1.4.0"})
	e.mustPublish(a, "npm-local", e.tokA, pkg{Name: "widget", Version: "1.5.0"})
	listed := func() map[string]any {
		t.Helper()
		doc := e.get(a, "npm-local", "widget", e.tokA)
		var body struct {
			Versions map[string]any `json:"versions"`
		}
		if doc.Status != 200 || json.Unmarshal(doc.Body, &body) != nil {
			t.Fatalf("the package document: %d %s", doc.Status, doc.Body)
		}
		return body.Versions
	}

	if ans := e.st.Do(a, "DELETE", "/files/it/npm-local/widget/-/widget-1.4.0.tgz", e.tokA, nil); ans.Status != 204 {
		t.Fatalf("delete: %d %s", ans.Status, ans.Body)
	}
	if _, ok := listed()["1.4.0"]; ok || e.tombstones("npm-local", "widget") != 1 {
		t.Fatalf("after the delete: listed %v, %d tombstones", listed(), e.tombstones("npm-local", "widget"))
	}
	ans := e.st.Do(a, "GET", "/api/v1/trash-can/operations?repository=it/npm-local", e.tokA, nil)
	var ops struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	if ans.Status != 200 || json.Unmarshal(ans.Body, &ops) != nil || len(ops.Items) != 1 {
		t.Fatalf("the trash can's deletions: %d %s", ans.Status, ans.Body)
	}
	if ans := e.st.Do(a, "POST", "/api/v1/trash-can/restorations", e.tokC, map[string]any{"operationId": ops.Items[0].ID}); ans.Status != 403 {
		t.Errorf("a reader's restore answered %d %s", ans.Status, ans.Body)
	}
	ans = e.st.Do(a, "POST", "/api/v1/trash-can/restorations", e.tokA, map[string]any{"operationId": ops.Items[0].ID})
	var res struct {
		Restored, Skipped int
	}
	if ans.Status != 200 || json.Unmarshal(ans.Body, &res) != nil || res.Restored == 0 || res.Skipped != 0 {
		t.Fatalf("restore: %d %s", ans.Status, ans.Body)
	}
	if _, ok := listed()["1.4.0"]; !ok {
		t.Errorf("the package document lists %v after the restore", listed())
	}
	if n := e.tombstones("npm-local", "widget"); n != 0 {
		t.Errorf("%d tombstones after the restore", n)
	}
	if got := e.get(a, "npm-local", "widget/-/widget-1.4.0.tgz", e.tokA); got.Status != 200 {
		t.Errorf("the restored tarball answers %d", got.Status)
	}
	if n := e.versions("npm-local", "widget"); n != 2 {
		t.Errorf("%d live versions, want 2", n)
	}
}
