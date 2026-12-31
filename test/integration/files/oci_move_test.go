//go:build integration

package files

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/authz"
)

// TestR_STOR_119_AMoveLeavesWhatAKeptTagNamesInTheSource: app:1.0 and app:2.0 are two images that share their config and a layer, and
// app:latest names 1.0's manifest. A move of 2.0 into oci-release takes its manifest and its own layer out of the source and leaves the
// shared config and layer there; a move of latest takes the tag alone, since 1.0 still names its manifest (storage.md Q-STOR-778). Each
// item the move leaves is reported at level info with kept_in_source, the version as done, and 1.0 pulls whole from the source with
// every blob, as the moved tags do from the target. Quader's receipt of a moved manifest goes from the source with it, as a delete takes it,
// recorded and journaled as deleted, and is not in the target; the receipt of 1.0, whose manifest stays, stays. tool:3.0, an artifact whose
// empty config its receipt names too, moves whole. In process, one replica, eighteen items of a few dozen bytes, about 2 s past the stack.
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
	empty, content := f.blob("tool", []byte("{}")), f.blob("tool", []byte("content of 3.0"))
	three := ociManifest(empty, content)
	wantOCI(t, f.push("promoter", "tool", "3.0", three, ociCT), http.StatusCreated, "")
	receiptOne, _ := f.receipt("promoter", "app", one, ociCT)
	receiptTwo, _ := f.receipt("promoter", "app", two, ociCT)
	receiptThree, _ := f.receipt("promoter", "tool", three, ociCT)

	type moved struct {
		Files    int
		Messages []struct{ Level, Path, Code string }
		Versions []struct{ Version, Outcome, Code string }
	}
	move := func(name, tag string) moved {
		t.Helper()
		res := f.r.postJSON("promoter", "/api/v1/content/move", map[string]any{
			"source": map[string]string{"repository": "it/oci-local", "path": name + "/_tags/" + tag},
			"target": map[string]string{"repository": "it/oci-release", "path": name + "/_tags/" + tag},
		})
		var out moved
		if res.status != http.StatusOK || json.Unmarshal(res.body, &out) != nil {
			t.Fatalf("the move of %s:%s: %d %s", name, tag, res.status, res.body)
		}
		if len(out.Versions) != 1 || out.Versions[0].Outcome != "done" {
			t.Fatalf("the move of %s:%s reports %s", name, tag, res.body)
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

	// The receipt of a moved manifest is deleted from the source: one artifact.deleted, whose journal entry a restore's replay withholds.
	receiptGone := func(name, tag, receipt string) {
		t.Helper()
		path := name + "/_manifests/" + receipt
		if live("oci-local", path) || live("oci-release", path) {
			t.Errorf("the receipt of the moved %s:%s is in the source: %v, in the target: %v, want neither", name, tag, live("oci-local", path), live("oci-release", path))
		}
		var entries []string
		for _, ev := range f.r.rec.ofType(audit.EventArtifactDeleted) {
			if ev.Path == path {
				entries = append(entries, string(ev.Journal))
			}
		}
		if len(entries) != 1 || !strings.Contains(entries[0], path) {
			t.Errorf("the deletion of the receipt of the moved %s:%s is recorded with %q, want one event with its journal entry", name, tag, entries)
		}
	}

	// A dry run rolls the whole move back, the deletion of the receipt included.
	if res := f.r.postJSON("promoter", "/api/v1/content/move", map[string]any{
		"source": map[string]string{"repository": "it/oci-local", "path": "tool/_tags/3.0"},
		"target": map[string]string{"repository": "it/oci-release", "path": "tool/_tags/3.0"}, "dryRun": true,
	}); res.status != http.StatusOK || !live("oci-local", "tool/_manifests/"+receiptThree) || !live("oci-local", "tool/_manifests/"+shaOf(three)) {
		t.Errorf("a dry run of the move of 3.0 took from the source: %d %s", res.status, res.body)
	}

	// 3.0: whole, its empty config with it, which only the receipt named beside it.
	out := move("tool", "3.0")
	if k := kept(out); len(k) != 0 {
		t.Errorf("the move of 3.0 left %v in the source, want nothing", k)
	}
	for _, p := range []string{"tool/_tags/3.0", "tool/_manifests/" + shaOf(three), "tool/_blobs/" + empty, "tool/_blobs/" + content} {
		if live("oci-local", p) || !live("oci-release", p) {
			t.Errorf("%s of the moved 3.0 is in the source: %v, in the target: %v", p, live("oci-local", p), live("oci-release", p))
		}
	}
	receiptGone("tool", "3.0", receiptThree)

	// 2.0: its tag, manifest and own layer move; the config and the shared layer stay for 1.0.
	out = move("app", "2.0")
	if k := kept(out); len(k) != 2 || !k["app/_blobs/"+cfg] || !k["app/_blobs/"+shared] {
		t.Errorf("the move of 2.0 left %v in the source, want the config and the shared layer", k)
	}
	for _, p := range []string{"app/_tags/2.0", "app/_manifests/" + shaOf(two), "app/_blobs/" + own} {
		if live("oci-local", p) {
			t.Errorf("the source keeps %s of the moved 2.0", p)
		}
	}
	receiptGone("app", "2.0", receiptTwo)
	// latest: the tag alone moves, 1.0 still names the manifest.
	out = move("app", "latest")
	if k := kept(out); len(k) != 4 || !k["app/_manifests/"+shaOf(one)] {
		t.Errorf("the move of latest left %v in the source, want 1.0's manifest, config and layers", k)
	}
	if live("oci-local", "app/_tags/latest") {
		t.Error("the source keeps the moved tag latest")
	}
	if path := "app/_manifests/" + receiptOne; !live("oci-local", path) || live("oci-release", path) {
		t.Errorf("the receipt of 1.0, whose manifest stays, is in the source: %v, in the target: %v", live("oci-local", path), live("oci-release", path))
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
