//go:build integration

package ollamaremote

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/ollamastub"
)

// TestR_OLL_018_ARemotesFetchedTagsAreVersionsWithTheModelPage: a tag a client pulled through a remote is a version of the package
// screens, read through PostgreSQL (ollama_remote_tags, migration 00245): the name is listed with the one tag pulled and not the tag the
// upstream has beside it, the tag with its pull, its fetch time and the model's size, and its page with the facts of the config and the
// texts of the layers, as a pushed tag's. The stub's model of about 1 KiB.
func TestR_OLL_018_ARemotesFetchedTagsAreVersionsWithTheModelPage(t *testing.T) {
	e := newEnv(t)
	e.remote("reg", e.registry(), nil)
	repo := url.QueryEscape(project + "/reg")
	id := view.ID("ollama", ollamastub.ModelSmol)

	// The pull as ollama pull makes it: the manifest by its tag, then the config and the layers.
	m := e.manifest(ollamastub.ModelSmol, ollamastub.TagSmol)
	if a := e.get("reg", manifestPath(ollamastub.ModelSmol, ollamastub.TagSmol)); a.Status != http.StatusOK {
		t.Fatalf("pull: %d %s", a.Status, a.Body)
	}
	model := len(m.Body)
	for _, d := range append([]ollamastub.Descriptor{m.Config}, m.Layers...) {
		if a := e.get("reg", blobPath(ollamastub.ModelSmol, d.Digest)); a.Status != http.StatusOK {
			t.Fatalf("blob %s: %d", d.Digest, a.Status)
		}
		model += int(d.Size)
	}

	var vs []any
	testenv.WaitFor(t, "the pulled tag to be listed with its pull", 20*time.Second, func() bool {
		a := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+id+"/versions?repository="+repo, e.admin, nil)
		if a.Status == http.StatusNotFound {
			return false // the name is listed once the pull is counted or the probe's download stored the model
		}
		if a.Status != http.StatusOK {
			t.Fatalf("the versions: %d %s", a.Status, a.Body)
		}
		vs, _ = a.JSON(t)["items"].([]any)
		return len(vs) > 0 && vs[0].(map[string]any)["downloadCount"] == float64(1)
	})
	v := vs[0].(map[string]any)
	if len(vs) != 1 || v["version"] != ollamastub.TagSmol {
		t.Fatalf("the versions are %v, want the one tag pulled", vs)
	}
	if v["sizeBytes"] != float64(model) || v["publishedAt"] == "" {
		t.Errorf("the tag lists %v bytes, fetched at %v; want %d and its fetch", v["sizeBytes"], v["publishedAt"], model)
	}
	list := e.st.Do(e.r, http.MethodGet, "/api/v1/packages?repository="+repo, e.admin, nil)
	if items, _ := list.JSON(t)["items"].([]any); len(items) != 1 || items[0].(map[string]any)["versionCount"] != float64(1) {
		t.Errorf("the repository lists %s, want the one name with one tag", list.Body)
	}

	a := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+id+"/versions/"+ollamastub.TagSmol+"?repository="+repo, e.admin, nil)
	if a.Status != http.StatusOK {
		t.Fatalf("the tag's page: %d %s", a.Status, a.Body)
	}
	md, _ := a.JSON(t)["metadata"].(map[string]any)
	facts, _ := json.Marshal(md["modelFacts"])
	texts, _ := json.Marshal(md["texts"])
	manifest, _ := md["manifest"].(map[string]any)
	if md["kind"] != "model" || manifest["digest"] != m.Digest || !strings.Contains(string(facts), `"134.52M"`) || !strings.Contains(string(texts), "named SmolLM") {
		t.Fatalf("the model's page: kind %v, manifest %v, modelFacts %s, texts %s", md["kind"], manifest, facts, texts)
	}
	e.st.CopiedOut(e.r, e.admin, "ollama", "reg", ollamastub.ModelSmol, ollamastub.TagSmol)
	// A claimed size and the manifest's own can add up past the largest number: the list then answers that number, not an error (formats/ollama.md Q-OLL-84).
	t.Run("R-OLL-018 the size of a model whose manifest claims the largest number is answered", func(t *testing.T) {
		e := e.at(t)
		was := e.st.Number(`SELECT content_size FROM ollama_manifests WHERE repo_id = $1 AND name = $2`, e.repoID(t, project, "reg"), ollamastub.ModelSmol)
		set := func(n int64) {
			e.st.Exec(`UPDATE ollama_manifests SET content_size = $3 WHERE repo_id = $1 AND name = $2`, e.repoID(t, project, "reg"), ollamastub.ModelSmol, n)
		}
		set(math.MaxInt64)
		defer set(was)
		a := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+id+"/versions?repository="+repo, e.admin, nil)
		if a.Status != http.StatusOK || !strings.Contains(string(a.Body), `"sizeBytes":9223372036854775807`) {
			t.Fatalf("the versions: %d %s", a.Status, a.Body)
		}
	})
	// formats/ollama.md Q-OLL-76: the tags a lookup read of ollama.com's page are kept per model in ollama_listed_tags, replaced by the
	// next lookup, forgotten at a 404, and a repository keeps the lists of at most 1,000 models, the most recently read. The rows are a
	// few bytes each; the bound is filled by one INSERT.
	t.Run("R-OLL-016 the tags a lookup listed are kept per model, bounded and forgotten", func(t *testing.T) {
		e := e.at(t)
		st := e.store(t)
		id := e.repoID(t, project, "reg")
		ctx := context.Background()
		kept := func(name string) string {
			t.Helper()
			b, found, err := st.ListedTags(ctx, id, name)
			if err != nil {
				t.Fatal(err)
			}
			if !found {
				return ""
			}
			return string(b)
		}
		if err := st.KeepListedTags(ctx, id, "library/m", []byte(`[{"tag":"latest"}]`)); err != nil {
			t.Fatal(err)
		}
		if err := st.KeepListedTags(ctx, id, "library/m", []byte(`[{"tag":"1b","size":800000000}]`)); err != nil {
			t.Fatal(err)
		}
		if got := kept("library/m"); got != `[{"tag": "1b", "size": 800000000}]` {
			t.Fatalf("kept %s, want the second lookup's", got)
		}
		e.st.Exec(`INSERT INTO ollama_listed_tags (repo_id, name, tags, read_at)
		           SELECT $1, 'old/m' || g, '[]'::jsonb, now() - interval '1 day' - g * interval '1 second' FROM generate_series(1, 1000) g`, id)
		if err := st.KeepListedTags(ctx, id, "library/n", []byte(`[]`)); err != nil {
			t.Fatal(err)
		}
		if n := e.st.Number(`SELECT count(*) FROM ollama_listed_tags WHERE repo_id = $1`, id); n != 1000 {
			t.Errorf("the repository keeps %d lists, want 1,000", n)
		}
		if kept("library/m") == "" || kept("library/n") == "" || kept("old/m1") == "" || kept("old/m1000") != "" || kept("old/m999") != "" {
			t.Error("the bound removed other lists than the two read longest ago")
		}
		if err := st.ForgetListedTags(ctx, id, "library/m"); err != nil {
			t.Fatal(err)
		}
		if kept("library/m") != "" {
			t.Error("a forgotten list is still kept")
		}
	})
}
