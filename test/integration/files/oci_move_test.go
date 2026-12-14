//go:build integration

package files

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
)

// TestR_STOR_119_AMoveLeavesWhatAKeptTagNamesInTheSource: app:1.0 and app:2.0 are two images that share their config and a layer, and
// app:latest names 1.0's manifest. A move of 2.0 into oci-release takes its manifest and its own layer out of the source and leaves the
// shared config and layer there; a move of latest takes the tag alone, since 1.0 still names its manifest (storage.md Q-STOR-778). Each
// item the move leaves is reported at level info with kept_in_source, the version as done, and 1.0 pulls whole from the source with
// every blob, as the moved tags do from the target. In process, one replica, seven items of a few dozen bytes, about 2 s past the stack.
func TestR_STOR_119_AMoveLeavesWhatAKeptTagNamesInTheSource(t *testing.T) {
	f := newOCIFixture(t)
	f.r.createRepository("oci-release", map[string]any{"format": "oci"})
	f.e.user("promoter")
	f.e.grant(f.r, "oci-promote", []string{"oci-local", "oci-release"}, authz.PatternLists{}, map[string][]string{
		"user:promoter": {"read", "deploy", "delete"},
	})
	waitFor(t, "the policies of oci-release", 10*time.Second, func() bool {
		return f.r.get("promoter", "/files/it/oci-release/").status == http.StatusOK
	})

	cfg := f.blob("app", []byte(`{"shared":"config"}`))
	shared := f.blob("app", []byte("shared layer"))
	one := ociManifest(cfg, shared, f.blob("app", []byte("layer of 1.0")))
	own := f.blob("app", []byte("layer of 2.0"))
	two := ociManifest(cfg, shared, own)
	wantOCI(t, f.push("promoter", "app", "1.0", one, ociCT), http.StatusCreated, "")
	wantOCI(t, f.push("promoter", "app", "latest", one, ociCT), http.StatusCreated, "")
	wantOCI(t, f.push("promoter", "app", "2.0", two, ociCT), http.StatusCreated, "")

	type moved struct {
		Files    int
		Messages []struct{ Level, Path, Code string }
		Versions []struct{ Version, Outcome, Code string }
	}
	move := func(tag string) moved {
		t.Helper()
		res := f.r.postJSON("promoter", "/api/v1/content/move", map[string]any{
			"source": map[string]string{"repository": "it/oci-local", "path": "app/_tags/" + tag},
			"target": map[string]string{"repository": "it/oci-release", "path": "app/_tags/" + tag},
		})
		var out moved
		if res.status != http.StatusOK || json.Unmarshal(res.body, &out) != nil {
			t.Fatalf("the move of app:%s: %d %s", tag, res.status, res.body)
		}
		if len(out.Versions) != 1 || out.Versions[0].Outcome != "done" {
			t.Fatalf("the move of app:%s reports %s", tag, res.body)
		}
		return out
	}
	kept := func(out moved) map[string]bool {
		got := map[string]bool{}
		for _, m := range out.Messages {
			if m.Level != "info" || m.Code != "kept_in_source" {
				t.Errorf("the move reports %s %s for %s", m.Level, m.Code, m.Path)
			}
			got[m.Path] = true
		}
		return got
	}
	live := func(repo, path string) bool {
		return f.count(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id
			WHERE r.key = $1 AND i.path = $2 AND i.trashed_at IS NULL`, repo, path) == 1
	}

	// 2.0: its tag, manifest and own layer move; the config and the shared layer stay for 1.0.
	out := move("2.0")
	if k := kept(out); len(k) != 2 || !k["app/_blobs/"+cfg] || !k["app/_blobs/"+shared] {
		t.Errorf("the move of 2.0 left %v in the source, want the config and the shared layer", k)
	}
	for _, p := range []string{"app/_tags/2.0", "app/_manifests/" + shaOf(two), "app/_blobs/" + own} {
		if live("oci-local", p) {
			t.Errorf("the source keeps %s of the moved 2.0", p)
		}
	}
	// latest: the tag alone moves, 1.0 still names the manifest.
	out = move("latest")
	if k := kept(out); len(k) != 4 || !k["app/_manifests/"+shaOf(one)] {
		t.Errorf("the move of latest left %v in the source, want 1.0's manifest, config and layers", k)
	}
	if live("oci-local", "app/_tags/latest") {
		t.Error("the source keeps the moved tag latest")
	}

	if got := f.pull("promoter", "app", "1.0", "Accept", ociCT); got.status != http.StatusOK || got.header.Get("Docker-Content-Digest") != shaOf(one) {
		t.Fatalf("1.0 in the source: %d %s", got.status, got.body)
	}
	for _, b := range []string{cfg, shared} {
		if got := f.r.get("promoter", "/api/oci/it/oci-local/app/blobs/"+b); got.status != http.StatusOK {
			t.Errorf("the source's blob %s of 1.0: %d", b, got.status)
		}
	}
	for tag, m := range map[string][]byte{"2.0": two, "latest": one} {
		got := f.r.get("promoter", "/api/oci/it/oci-release/app/manifests/"+tag, "Accept", ociCT)
		if got.status != http.StatusOK || got.header.Get("Docker-Content-Digest") != shaOf(m) {
			t.Errorf("the moved %s in the target: %d %s", tag, got.status, got.body)
		}
	}
	for _, b := range []string{cfg, shared, own} {
		if got := f.r.get("promoter", "/api/oci/it/oci-release/app/blobs/"+b); got.status != http.StatusOK {
			t.Errorf("the target's blob %s: %d", b, got.status)
		}
	}
}
