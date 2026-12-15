//go:build integration

package ollamaremote

import (
	"encoding/hex"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/ollamastub"
)

// TestR_STOR_039_ARuleCleansARemoteOllamaRepositorysCachedTags: a cleanup rule on a remote Ollama repository selects its cached tags
// (storage.md R-STOR-039, formats/ollama.md Q-OLL-64). Two tags of one model that share the GGUF and the template, `latest` pulled before a
// moved `135m`: `keepNewest: 1` selects `latest`. The preview names it with the bytes of its model, a run marks it, its page carries the
// mark and the repository's scheduled figure counts its manifest (Q-STOR-802); the execution removes its entry, its manifest, its row and
// the config and params only it names, and keeps the shared GGUF. `135m` is still served from the cache with its manifest as its lead file,
// and a pull of `latest` fetches it again from the upstream. Integration, about 15 s with its replica's start, two models of a few hundred
// bytes.
func TestR_STOR_039_ARuleCleansARemoteOllamaRepositorysCachedTags(t *testing.T) {
	e := newEnvWith(t, []string{
		"QUADER_JOBS_POLL_INTERVAL=200ms",
		`QUADER_MAINTENANCE_TASKS={"cleanup-dispatch":{"enabled":false,"schedule":"* * * * *"}}`,
	})
	e.remote("reg", e.registry(), nil)
	const name, moved = ollamastub.ModelSmol, ollamastub.TagSmol
	if _, err := e.stub.MoveTag(name, moved); err != nil {
		t.Fatal(err)
	}
	old, kept := e.manifest(name, "latest"), e.manifest(name, moved)
	pull := func(tag string, m ollamastub.Manifest) {
		t.Helper()
		if a := e.get("reg", manifestPath(name, tag)); a.Status != http.StatusOK {
			t.Fatalf("pull %s: %d %s", tag, a.Status, a.Body)
		}
		for _, d := range append([]ollamastub.Descriptor{m.Config}, m.Layers...) {
			if a := e.get("reg", blobPath(name, d.Digest)); a.Status != http.StatusOK {
				t.Fatalf("blob %s of %s: %d", d.Digest, tag, a.Status)
			}
		}
	}
	pull("latest", old)
	pull(moved, kept)

	repo := url.QueryEscape(project + "/reg")
	id := view.ID("ollama", name)
	api := func(method, path string, body any, want int) map[string]any {
		t.Helper()
		a := e.st.Do(e.r, method, path, e.admin, body)
		if a.Status != want {
			t.Fatalf("%s %s: %d %s", method, path, a.Status, a.Body)
		}
		if len(a.Body) == 0 {
			return nil
		}
		return a.JSON(t)
	}
	testenv.WaitFor(t, "both pulled tags to be listed", 20*time.Second, func() bool {
		a := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+id+"/versions?repository="+repo, e.admin, nil)
		vs, _ := a.JSON(t)["items"].([]any)
		return a.Status == http.StatusOK && len(vs) == 2
	})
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
	scheduled := func() int64 {
		t.Helper()
		return num(api("GET", "/api/v1/projects/"+project+"/repositories/reg/storage-quota", nil, 200)["scheduledBytes"])
	}
	rules := "/api/v1/projects/" + project + "/repositories/reg/cleanup-rules"
	api("POST", rules, map[string]any{
		"key": "older-tags", "lifetime": "once", "runAt": time.Now().Add(24 * time.Hour).Format(time.RFC3339),
		"spec": map[string]any{"conditions": map[string]any{"keepNewest": 1}},
	}, 201)

	run := wait(api("POST", rules+"/older-tags/runs", map[string]any{"dryRun": true}, 202)["id"].(string))
	if run["status"] != "completed" || num(run["selected"]) != 1 || num(run["bytes"]) <= 0 || num(run["bytesFreed"]) <= 0 {
		t.Fatalf("the preview: %v", run)
	}
	items := api("GET", "/api/v1/cleanup-runs/"+run["id"].(string)+"/items", nil, 200)["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["package"] != name || items[0].(map[string]any)["version"] != "latest" {
		t.Fatalf("the preview names %v, want the tag latest", items)
	}

	run = wait(api("POST", rules+"/older-tags/runs", nil, 202)["id"].(string))
	if run["status"] != "completed" || num(run["marked"]) != 1 {
		t.Fatalf("the marking run: %v", run)
	}
	page := func(tag string) map[string]any {
		t.Helper()
		return api("GET", "/api/v1/packages/"+id+"/versions/"+tag+"?repository="+repo, nil, 200)
	}
	if c, _ := page("latest")["cleanup"].(map[string]any); c == nil || c["rule"] != "older-tags" {
		t.Fatalf("the marked tag's page carries no mark: %v", page("latest")["cleanup"])
	}
	if got := scheduled(); got != int64(len(old.Body)) {
		t.Errorf("the scheduled figure is %d bytes, want the marked tag's manifest of %d", got, len(old.Body))
	}

	run = wait(api("POST", rules+"/older-tags/execute", nil, 202)["id"].(string))
	if run["status"] != "completed" || num(run["removed"]) != 1 {
		t.Fatalf("the execution: %v", run)
	}
	if n := e.st.Number(`SELECT count(*) FROM remote_cache_entries WHERE repo_id = $1 AND path = $2`, e.repoID(t, project, "reg"), name+"/_tags/latest"); n != 0 {
		t.Errorf("the removed tag keeps %d cache entries", n)
	}
	sum, _ := hex.DecodeString(strings.TrimPrefix(old.Digest, "sha256:"))
	if n := e.st.Number(`SELECT count(*) FROM ollama_manifests WHERE repo_id = $1 AND digest = $2`, e.repoID(t, project, "reg"), sum); n != 0 {
		t.Error("the removed tag's manifest keeps its row")
	}
	if e.stored("reg", old.Digest) != 0 || e.stored("reg", old.Config.Digest) != 0 || e.stored("reg", layer(old, ollamastub.MediaParams).Digest) != 0 {
		t.Error("the manifest, the config or the params only the removed tag named stay")
	}
	if e.stored("reg", layer(old, ollamastub.MediaModel).Digest) != 1 {
		t.Error("the GGUF both tags name went with the removed tag")
	}
	if got := scheduled(); got != 0 {
		t.Errorf("the scheduled figure is %d bytes after the execution, want 0", got)
	}

	before := e.stub.Counts()
	pull(moved, kept)
	after := e.stub.Counts()
	if n := after.Requests("GET", "/v2/"+name+"/manifests/"+moved) - before.Requests("GET", "/v2/"+name+"/manifests/"+moved); n != 0 {
		t.Errorf("the kept tag was fetched %d times from the upstream, want it served from the cache", n)
	}
	files, _ := page(moved)["files"].([]any)
	if len(files) != 1 || files[0].(map[string]any)["lead"] != true {
		t.Errorf("the kept tag's manifest is not its lead file, whose properties its page shows: %v", files)
	}
	pull("latest", old)
	if n := e.stub.Counts().Requests("GET", "/v2/"+name+"/manifests/latest") - after.Requests("GET", "/v2/"+name+"/manifests/latest"); n != 1 {
		t.Errorf("the removed tag was fetched %d times from the upstream, want once", n)
	}
}

func num(v any) int64 {
	f, _ := v.(float64)
	return int64(f)
}
