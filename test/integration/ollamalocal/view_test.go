//go:build integration

package ollamalocal

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/ollamaclient"
)

// modelPage checks what the package view reads of a model through PostgreSQL (formats/ollama.md R-OLL-018): the page of tag reads the
// config and the template from the files of the version, and its size is the manifest's, the config's and the layers'. It then pushes
// a model list of the model under the tag list and checks that the list's size adds its child's. Payloads of the model m and a list of
// about 200 bytes, and the names the files browser gives the two manifests.
func (e *env) modelPage(t *testing.T, alice *ollamaclient.Client, base, name, tag, list string, m ollamaclient.Model) {
	t.Helper()
	version := func(ref string) map[string]any {
		t.Helper()
		a := e.st.Do(e.rep, http.MethodGet, "/api/v1/packages/"+view.ID("ollama", name)+"/versions/"+ref, e.alice, nil)
		if a.Status != http.StatusOK {
			t.Fatalf("version %s: %d %s", ref, a.Status, a.Body)
		}
		return a.JSON(t)
	}
	model := len(m.Manifest)
	for _, b := range m.Blobs {
		model += len(b.Data)
	}

	v := version(tag)
	md, _ := v["metadata"].(map[string]any)
	facts, _ := json.Marshal(md["modelFacts"])
	texts, _ := json.Marshal(md["texts"])
	if md["kind"] != "model" || !strings.Contains(string(facts), `"8B"`) || !strings.Contains(string(texts), "{{ .System }}") {
		t.Fatalf("the model's page: kind %v, modelFacts %s, texts %s", md["kind"], facts, texts)
	}
	if got := v["sizeBytes"]; got != float64(model) {
		t.Errorf("sizeBytes of the model = %v, want %d: the manifest, the config and the layers", got, model)
	}

	if a := alice.PushBlob(base, name, m.Manifest, len(m.Manifest)); a.Status != http.StatusCreated && a.Status != http.StatusOK {
		t.Fatalf("push the child as a blob: %d %s", a.Status, a.Body)
	}
	doc, err := json.Marshal(map[string]any{"schemaVersion": 2, "mediaType": ollamaclient.MediaList, "manifests": []map[string]any{{
		"mediaType": ollamaclient.MediaManifest, "digest": ollamaclient.Sha(m.Manifest), "size": len(m.Manifest), "runner": "llamacpp", "format": "gguf",
	}}})
	if err != nil {
		t.Fatal(err)
	}
	if a := alice.Call(http.MethodPut, base+"/v2/"+name+"/manifests/"+list, doc, http.Header{"Content-Type": {ollamaclient.MediaList}}); a.Status != http.StatusCreated {
		t.Fatalf("push the list: %d %s", a.Status, a.Body)
	}
	v = version(list)
	if md, _ := v["metadata"].(map[string]any); md["kind"] != "list" {
		t.Fatalf("the list's page: %v", md)
	}
	if got := v["sizeBytes"]; got != float64(len(doc)+model) {
		t.Errorf("sizeBytes of the list = %v, want %d: the list and its child's model", got, len(doc)+model)
	}

	// The files browser names the two manifests, whose files are named by their digests, by their tags (R-OLL-005, R-UI-283).
	a := e.st.Do(e.rep, http.MethodGet, "/api/v1/projects/"+project+"/repositories/"+private+"/children?path="+name+"/_manifests", e.alice, nil)
	if a.Status != http.StatusOK {
		t.Fatalf("the model's manifests: %d %s", a.Status, a.Body)
	}
	var folder struct {
		Items []struct{ Path, Label string } `json:"items"`
	}
	if err := json.Unmarshal(a.Body, &folder); err != nil {
		t.Fatal(err)
	}
	labels := map[string]string{}
	for _, c := range folder.Items {
		labels[c.Path] = c.Label
	}
	if labels[ollamaclient.Sha(m.Manifest)] != tag || labels[ollamaclient.Sha(doc)] != list {
		t.Errorf("the names of the manifests = %v, want %s and %s", labels, tag, list)
	}
}
