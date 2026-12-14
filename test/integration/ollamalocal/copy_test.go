//go:build integration

package ollamalocal

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"github.com/guided-traffic/quader/test/ollamaclient"
)

// TestR_STOR_119_AnOllamaListIsCopiedUnderAnotherNameWithItsChild: a model list's tag in the private repository, copied through the
// management API into the public repository as another name and tag, is pulled there as Ollama pulls it: the list by the new tag, its
// child and the child's config and layers by digest (R-STOR-119, formats/ollama.md Q-OLL-61). The target records the list's and the
// child's rows with their references, package.published names the source, and the same copy again finds every item unchanged. A move
// of a model that shares nothing with another tag of the source leaves nothing of it there; a move of a tag whose template another tag
// shares leaves the template.
//
// Integration, area ollamalocal: four models of a config, a GGUF of 256 bytes and a template each, and a list naming one; about 1 s on the
// area's shared installation.
func TestR_STOR_119_AnOllamaListIsCopiedUnderAnotherNameWithItsChild(t *testing.T) {
	e := newEnv(t)
	carol := e.ollama(e.carolKey)
	bound, published := on(boundHost), on(publicHost)
	const name, renamed = "copy/llama", "copy/renamed"
	m := ollamaclient.NewModel("copy", 256, []byte("{{ .Prompt }} copy"))
	if a := carol.Push(bound, name, "1b", m); a.Status != http.StatusCreated {
		t.Fatalf("push the model: %d %s", a.Status, a.Body)
	}
	if a := carol.PushBlob(bound, name, m.Manifest, len(m.Manifest)); a.Status != http.StatusCreated && a.Status != http.StatusOK {
		t.Fatalf("push the child as a blob: %d %s", a.Status, a.Body)
	}
	list, err := json.Marshal(map[string]any{"schemaVersion": 2, "mediaType": ollamaclient.MediaList, "manifests": []map[string]any{{
		"mediaType": ollamaclient.MediaManifest, "digest": ollamaclient.Sha(m.Manifest), "size": len(m.Manifest), "runner": "llamacpp", "format": "gguf",
	}}})
	if err != nil {
		t.Fatal(err)
	}
	if a := carol.Call(http.MethodPut, bound+"/v2/"+name+"/manifests/latest", list, http.Header{"Content-Type": {ollamaclient.MediaList}}); a.Status != http.StatusCreated {
		t.Fatalf("push the list: %d %s", a.Status, a.Body)
	}

	route := "/api/v1/projects/" + project + "/repositories/" + private + "/packages/" + url.PathEscape(name) + "/versions/latest/copy"
	type result struct {
		Files, Unchanged int
		Messages         []struct{ Level, Path, Code string }
	}
	copyOnce := func() result {
		t.Helper()
		a := e.st.Do(e.rep, http.MethodPost, route, e.carol, map[string]any{"target": project + "/" + public, "package": renamed, "version": "V1"})
		var res result
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &res) != nil {
			t.Fatalf("the copy: %d %s", a.Status, a.Body)
		}
		return res
	}
	// The tag, the list, the child and its config, GGUF and template.
	if res := copyOnce(); res.Files != 6 || len(res.Messages) != 0 {
		t.Fatalf("the copy: %+v", res)
	}

	if a := carol.Manifest(published, renamed, "v1"); a.Status != http.StatusOK || !bytes.Equal(a.Body, list) {
		t.Fatalf("the copied tag: %d %s", a.Status, a.Body)
	}
	if got := carol.PullBlob(published, renamed, ollamaclient.Sha(m.Manifest)); !bytes.Equal(got, m.Manifest) {
		t.Errorf("the copied child: %q", got)
	}
	for _, b := range m.Blobs {
		if got := carol.PullBlob(published, renamed, ollamaclient.Sha(b.Data)); !bytes.Equal(got, b.Data) {
			t.Errorf("the copied blob %s: %d bytes", b.MediaType, len(got))
		}
	}
	rowsOf := `SELECT count(*) FROM %s x JOIN repositories r ON r.id = x.repo_id WHERE r.key = $1 AND x.name = $2`
	if n := e.st.Number(fmt.Sprintf(rowsOf, "ollama_manifests"), public, renamed); n != 2 {
		t.Errorf("%d manifest rows in the target, want the list's and the child's", n)
	}
	if n := e.st.Number(fmt.Sprintf(rowsOf, "ollama_references"), public, renamed); n != 4 {
		t.Errorf("%d references in the target, want the list's child and the child's config and two layers", n)
	}
	if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'package.published' AND details->>'package' = $1
		AND details->>'copiedFrom' = $2`, renamed, project+"/"+private); n != 1 {
		t.Errorf("%d events package.published naming the source, want 1", n)
	}
	if res := copyOnce(); res.Unchanged != 6 || len(res.Messages) != 0 {
		t.Errorf("the same copy again: %+v", res)
	}

	// A move of a model no other tag of the source shares anything with: the source keeps nothing of it, the target serves it.
	solo := ollamaclient.NewModel("solo", 256, []byte("{{ .Prompt }} solo"))
	if a := carol.Push(bound, "copy/solo", "1", solo); a.Status != http.StatusCreated {
		t.Fatalf("push the solo model: %d %s", a.Status, a.Body)
	}
	mv := e.st.Do(e.rep, http.MethodPost, "/api/v1/content/move", e.admin, map[string]any{
		"source": map[string]string{"repository": project + "/" + private, "path": "copy/solo/_tags/1"},
		"target": map[string]string{"repository": project + "/" + public, "path": "copy/solo/_tags/1"},
	})
	var moved result
	if mv.Status != http.StatusOK || json.Unmarshal(mv.Body, &moved) != nil || moved.Files != 5 || len(moved.Messages) != 0 {
		t.Fatalf("the move: %d %s", mv.Status, mv.Body)
	}
	if n := e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1 AND i.path LIKE 'copy/solo/%'
		AND i.kind = 'file' AND i.trashed_at IS NULL`, private); n != 0 {
		t.Errorf("the source keeps %d files of the moved model", n)
	}
	if a := carol.Manifest(published, "copy/solo", "1"); a.Status != http.StatusOK || !bytes.Equal(a.Body, solo.Manifest) {
		t.Errorf("the moved tag: %d %s", a.Status, a.Body)
	}

	// A move of a tag whose template another tag of the source shares: the template stays in the source for the kept tag, reported as
	// kept_in_source, and the rest moves (storage.md Q-STOR-778).
	template := []byte("{{ .Prompt }} shared")
	kept, gone := ollamaclient.NewModel("kept", 256, template), ollamaclient.NewModel("gone", 256, template)
	for tag, m := range map[string]ollamaclient.Model{"kept": kept, "gone": gone} {
		if a := carol.Push(bound, "copy/shared", tag, m); a.Status != http.StatusCreated {
			t.Fatalf("push copy/shared:%s: %d %s", tag, a.Status, a.Body)
		}
	}
	mv = e.st.Do(e.rep, http.MethodPost, "/api/v1/content/move", e.admin, map[string]any{
		"source": map[string]string{"repository": project + "/" + private, "path": "copy/shared/_tags/gone"},
		"target": map[string]string{"repository": project + "/" + public, "path": "copy/shared/_tags/gone"},
	})
	moved = result{}
	if mv.Status != http.StatusOK || json.Unmarshal(mv.Body, &moved) != nil || len(moved.Messages) != 1 || moved.Messages[0].Code != "kept_in_source" ||
		moved.Messages[0].Path != "copy/shared/_blobs/"+ollamaclient.Sha(template) {
		t.Fatalf("the move of a tag that shares its template: %d %s", mv.Status, mv.Body)
	}
	if got := carol.PullBlob(bound, "copy/shared", ollamaclient.Sha(template)); !bytes.Equal(got, template) {
		t.Errorf("the kept tag's template in the source: %q", got)
	}
	if a := carol.Manifest(published, "copy/shared", "gone"); a.Status != http.StatusOK || !bytes.Equal(a.Body, gone.Manifest) {
		t.Errorf("the moved tag in the target: %d %s", a.Status, a.Body)
	}
}
