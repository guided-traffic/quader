//go:build integration

package ociremote

import (
	"net/url"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/ocistub"
)

// TestR_STOR_039_ARuleCleansARemoteOCIRepositorysCachedTags: a cleanup rule on a remote OCI repository selects its cached tags (storage.md
// R-STOR-039, formats/oci.md Q-OCI-342). Of two cached tags of one image name that share a layer, `keepNewest: 1` selects the older one: the
// preview names it with the bytes of its image, a run marks it and its version page carries the mark (R-STOR-041), the execution removes
// its entry, its manifest and the layer only it names, and keeps the shared layer. The repository's scheduled figure counts the marked
// tag's manifest until the execution (Q-STOR-802). The other tag is still served from the cache, its page
// shows its manifest's properties (Q-STOR-799), and a pull of the removed tag fetches it again from the upstream. Integration, about
// 15 s with its replica's start, two images of a few hundred bytes.
func TestR_STOR_039_ARuleCleansARemoteOCIRepositorysCachedTags(t *testing.T) {
	e := newEnv(t, options{})
	const name, cfg, layer = "acme/clean", "application/vnd.oci.image.config.v1+json", "application/vnd.oci.image.layer.v1.tar"
	shared := ocistub.Layer{MediaType: layer, Data: []byte("a layer both tags name")}
	oldManifest, old := e.stub.PutLayers(name, "1.0", cfg, []byte(`{"v":"1.0"}`), shared, ocistub.Layer{MediaType: layer, Data: []byte("only 1.0")})
	e.stub.PutLayers(name, "2.0", cfg, []byte(`{"v":"2.0"}`), shared, ocistub.Layer{MediaType: layer, Data: []byte("only 2.0")})
	rep := e.st.Start(t, testenv.ReplicaOptions{
		Name: "all-1", Role: "all", DialOverride: e.dial,
		Env: []string{
			"QUADER_STORAGE_STATS_FLUSH_INTERVAL=1s", "QUADER_JOBS_POLL_INTERVAL=200ms",
			`QUADER_MAINTENANCE_TASKS={"cleanup-dispatch":{"enabled":false,"schedule":"* * * * *"}}`,
		},
	})
	e.pull(rep, rAnon, name, "1.0")
	e.pull(rep, rAnon, name, "2.0")

	api := func(method, path string, body any, want int) map[string]any {
		t.Helper()
		a := e.st.Do(rep, method, path, e.admin, body)
		if a.Status != want {
			t.Fatalf("%s %s: %d %s", method, path, a.Status, a.Body)
		}
		if len(a.Body) == 0 {
			return nil
		}
		return a.JSON(t)
	}
	wait := func(id string) map[string]any {
		t.Helper()
		for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(100 * time.Millisecond) {
			run := api("GET", "/api/v1/cleanup-runs/"+id, nil, 200)
			if s := run["status"]; s != "queued" && s != "running" && s != "stopping" {
				return run
			}
			if time.Now().After(deadline) {
				t.Fatalf("the run %s did not end", id)
			}
		}
	}
	rules := "/api/v1/projects/" + testenv.DefaultProject + "/repositories/" + rAnon + "/cleanup-rules"
	rule := api("POST", rules, map[string]any{
		"key": "older-tags", "lifetime": "once", "runAt": time.Now().Add(24 * time.Hour).Format(time.RFC3339),
		"spec": map[string]any{"conditions": map[string]any{"keepNewest": 1}},
	}, 201)
	if w, _ := rule["warnings"].([]any); len(w) != 1 {
		t.Errorf("a rule on a remote carries the warning remote_cache: %v", rule["warnings"])
	}

	run := wait(api("POST", rules+"/older-tags/runs", map[string]any{"dryRun": true}, 202)["id"].(string))
	if run["status"] != "completed" || num(run["selected"]) != 1 || num(run["bytes"]) <= 0 || num(run["bytesFreed"]) <= 0 {
		t.Fatalf("the preview: %v", run)
	}
	items := api("GET", "/api/v1/cleanup-runs/"+run["id"].(string)+"/items", nil, 200)["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["package"] != name || items[0].(map[string]any)["version"] != "1.0" {
		t.Fatalf("the preview names %v, want the tag 1.0", items)
	}

	run = wait(api("POST", rules+"/older-tags/runs", nil, 202)["id"].(string))
	if run["status"] != "completed" || num(run["marked"]) != 1 {
		t.Fatalf("the marking run: %v", run)
	}
	page := func(tag string) map[string]any {
		t.Helper()
		return api("GET", "/api/v1/packages/"+view.ID("oci", name)+"/versions/"+tag+"?repository="+url.QueryEscape(testenv.DefaultProject+"/"+rAnon), nil, 200)
	}
	if c, _ := page("1.0")["cleanup"].(map[string]any); c == nil || c["rule"] != "older-tags" {
		t.Fatalf("the marked tag's page carries no mark: %v", page("1.0")["cleanup"])
	}
	scheduled := func() int64 {
		t.Helper()
		return num(api("GET", "/api/v1/projects/"+testenv.DefaultProject+"/repositories/"+rAnon+"/storage-quota", nil, 200)["scheduledBytes"])
	}
	manifestSize := e.st.Number(`SELECT i.size FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1 AND i.path = $2`,
		rAnon, name+"/_manifests/"+oldManifest)
	if got := scheduled(); manifestSize <= 0 || got != manifestSize {
		t.Errorf("the scheduled figure is %d bytes, want the marked tag's manifest of %d", got, manifestSize)
	}

	run = wait(api("POST", rules+"/older-tags/execute", nil, 202)["id"].(string))
	if run["status"] != "completed" || num(run["removed"]) != 1 {
		t.Fatalf("the execution: %v", run)
	}
	if n := e.cacheEntries(rAnon, name+"/_tags/1.0"); n != 0 {
		t.Errorf("the removed tag keeps %d cache entries", n)
	}
	if n := e.itemCount(rAnon, name+"/_blobs/"+old[1]); n != 0 {
		t.Error("the layer only the removed tag named stays")
	}
	if n := e.itemCount(rAnon, name+"/_blobs/"+old[0]); n != 1 {
		t.Error("the shared layer went with the removed tag")
	}
	if got := scheduled(); got != 0 {
		t.Errorf("the scheduled figure is %d bytes after the execution, want 0", got)
	}

	before := e.stub.Counts()
	e.pull(rep, rAnon, name, "2.0")
	after := e.stub.Counts()
	if n := after.ManifestGets(name, "2.0") - before.ManifestGets(name, "2.0"); n != 0 {
		t.Errorf("the kept tag was fetched %d times from the upstream, want it served from the cache", n)
	}
	files, _ := page("2.0")["files"].([]any)
	if len(files) != 1 || files[0].(map[string]any)["lead"] != true {
		t.Errorf("the kept tag's manifest is not its lead file, whose properties its page shows: %v", files)
	}
	e.pull(rep, rAnon, name, "1.0")
	if n := e.stub.Counts().ManifestGets(name, "1.0") - after.ManifestGets(name, "1.0"); n != 1 {
		t.Errorf("the removed tag was fetched %d times from the upstream, want once", n)
	}
}

func num(v any) int64 {
	f, _ := v.(float64)
	return int64(f)
}
