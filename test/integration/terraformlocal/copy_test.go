//go:build integration

package terraformlocal

import (
	"encoding/json"
	"net/http"
	"testing"
)

// copyResult is the answer of a copy or a move (storage.md R-STOR-019).
type copyResult struct {
	Files, Unchanged int
	Messages         []struct{ Level, Path, Code string }
}

// errorCodes are the codes of a copy's error messages.
func (r copyResult) errorCodes() []string {
	var out []string
	for _, m := range r.Messages {
		if m.Level == "error" {
			out = append(out, m.Code)
		}
	}
	return out
}

// content sends a copy or a move of a path between two repositories of the project, as the administrator.
func (e *env) content(op, from, to, path string) copyResult {
	e.t.Helper()
	a := e.st.Do(e.r, http.MethodPost, "/api/v1/content/"+op, e.tokAdmin, map[string]any{
		"source": map[string]string{"repository": project + "/" + from, "path": path},
		"target": map[string]string{"repository": project + "/" + to, "path": path},
	})
	var res copyResult
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &res) != nil {
		e.t.Fatalf("%s %s: %d %s", op, path, a.Status, a.Body)
	}
	return res
}

// TestR_TF_011_ACopiedProviderVersionIsSignedWithTheTargetsKey: acme/inventory 0.3.0 copied from the repository it was published to into
// a second local repository is served there with a download answer that names the target's key, and the SHA256SUMS signature the answer
// points at verifies with that key, not with the source's (R-TF-021, Q-TF-84); the same copy again finds every file unchanged. Moving the
// version onto the copy leaves a tombstone in the source, and moving it back is refused with terraform_version_deleted (Q-TF-85).
//
// Integration, area terraformlocal: the two fixture zips of a few hundred bytes and two RSA-3072 keys generated at the creations; about
// 3 s past the stack.
func TestR_TF_011_ACopiedProviderVersionIsSignedWithTheTargetsKey(t *testing.T) {
	e := newEnv(t)
	const release = "tf-release"
	for _, key := range []string{providerRepo, release} {
		if a := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/repositories", e.tokAdmin,
			map[string]any{"key": key, "class": "local", "format": "terraform"}); a.Status != http.StatusCreated {
			t.Fatalf("the creation of %s: %d %s", key, a.Status, a.Body)
		}
	}
	if a := e.publishProvider(e.tokAdmin, providerParts(t, false, nil)); a.Status != http.StatusCreated {
		t.Fatalf("the publish: %d %s", a.Status, a.Body)
	}
	keyOf := func(repo string) string {
		return e.st.Text(`SELECT k.fingerprint FROM tf_signing_keys k JOIN repositories r ON r.id = k.repo_id WHERE r.key = $1`, repo)
	}
	source, target := keyOf(providerRepo), keyOf(release)
	path := "providers/" + providerName + "/0.3.0"

	copied := e.content("copy", providerRepo, release, path)
	if copied.Files == 0 || len(copied.errorCodes()) != 0 {
		t.Fatalf("the copy: %+v", copied)
	}
	releaseBase := "/api/terraform/" + project + "/" + release + "/"
	if id := e.download(t, releaseBase, target); id != target || id == source {
		t.Errorf("the copy's answer names %s, want the target's key %s", id, target)
	}
	if id := e.download(t, providerBase, source); id != source {
		t.Errorf("the source's answer names %s after the copy, want its own key %s", id, source)
	}
	if again := e.content("copy", providerRepo, release, path); again.Unchanged != copied.Files || len(again.errorCodes()) != 0 {
		t.Errorf("the same copy again: %+v", again)
	}

	if moved := e.content("move", providerRepo, release, path); len(moved.errorCodes()) != 0 {
		t.Fatalf("the move: %+v", moved)
	}
	if n := e.st.Number(`SELECT count(*) FROM tf_tombstones t JOIN repositories r ON r.id = t.repo_id WHERE r.key = $1 AND t.version = '0.3.0'`,
		providerRepo); n != 1 {
		t.Errorf("%d tombstones of 0.3.0 in the source after the move, want 1", n)
	}
	back := e.content("move", release, providerRepo, path)
	if codes := back.errorCodes(); len(codes) == 0 || codes[0] != "terraform_version_deleted" {
		t.Errorf("the move back: %+v", back)
	}
	if id := e.download(t, releaseBase, target); id != target {
		t.Errorf("after the refused move back the target's answer names %s, want %s", id, target)
	}
}
