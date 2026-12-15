//go:build integration

package packages

import (
	"encoding/json"
	"net/http"
	"testing"
)

// TestR_API_029_AVersionCopiedOrMovedBetweenLocalRepositoriesReadsCopied: left-pad 1.0.0, published to npm-local, is copied into
// npm-old through the version route (a promotion) and then moved from npm-old into npm-new. The version's details say how it came to
// each repository (storage.md Q-STOR-797, Q-STOR-810): npm-local by an upload, npm-new by a copy, though no file of it carries an
// upstream address; the move left npm-old without it. In process, one replica, one npm tarball of 181 bytes; 2.4 s, the start of
// its stack included.
func TestR_API_029_AVersionCopiedOrMovedBetweenLocalRepositoriesReadsCopied(t *testing.T) {
	e := newEnv(t)
	e.publish("npm-local", spec{Name: "left-pad", Version: "1.0.0"})
	cp := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/it/repositories/npm-local/packages/left-pad/versions/1.0.0/copy", e.tokA,
		map[string]any{"target": "it/npm-old"})
	if cp.Status != http.StatusOK {
		t.Fatalf("the copy: %d %s", cp.Status, cp.Body)
	}
	arrivals := func() map[string]string {
		t.Helper()
		d := e.get(e.tokA, "/api/v1/packages/"+e.idOf(e.tokA, "left-pad")+"/versions/1.0.0")
		var v struct {
			Repositories []struct{ Key, ArrivedBy string }
		}
		if d.Status != http.StatusOK || json.Unmarshal(d.Body, &v) != nil {
			t.Fatalf("the version: %d %s", d.Status, d.Body)
		}
		out := map[string]string{}
		for _, h := range v.Repositories {
			out[h.Key] = h.ArrivedBy
		}
		return out
	}
	if got := arrivals(); len(got) != 2 || got["it/npm-local"] != "upload" || got["it/npm-old"] != "copy" {
		t.Errorf("after the copy: %v, want npm-local's upload and npm-old's copy", got)
	}

	mv := e.st.Do(e.r, http.MethodPost, "/api/v1/content/move", e.tokA, map[string]any{
		"source": map[string]string{"repository": "it/npm-old", "path": "left-pad/-/left-pad-1.0.0.tgz"},
		"target": map[string]string{"repository": "it/npm-new", "path": "left-pad/-/left-pad-1.0.0.tgz"},
	})
	if mv.Status != http.StatusOK {
		t.Fatalf("the move: %d %s", mv.Status, mv.Body)
	}
	if got := arrivals(); len(got) != 2 || got["it/npm-local"] != "upload" || got["it/npm-new"] != "copy" {
		t.Errorf("after the move: %v, want npm-local's upload and npm-new's copy", got)
	}
}
