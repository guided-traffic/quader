//go:build integration

package endpoints

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"slices"
)

// ociFiles: on an endpoint with rules whose surface holds files and api, an image's content named by digest is exposed by /files/ and by
// the items operations as the container protocol exposes it (R-EP-014, R-OCI-057, Q-EP-119): of app with the tags 1.0 and 2.0 and a rule
// below 2, the manifest and the layer of 2.0 are the 404 of a missing file on both, a listing names neither, and 1.0's are
// served. On the default endpoint 2.0's are served. It runs on the installation of its caller: two images of a layer of one byte each.
func ociFiles(e *env, r *replica) {
	t := e.t
	digestOf := func(b []byte) string {
		h := sha256.Sum256(b)
		return "sha256:" + hex.EncodeToString(h[:])
	}
	push := func(tag, layer string) (manifestPath, layerPath string) {
		t.Helper()
		put := func(method, path string, body []byte, mediaType string) {
			t.Helper()
			if a := e.send(r.def, "quader.test", method, "/v2/it/oci-images/app"+path, e.opsPAT, body, "Content-Type", mediaType); a.Status != http.StatusCreated {
				t.Fatalf("%s %s: %d %s", method, path, a.Status, a.Body)
			}
		}
		config := []byte(`{"architecture":"amd64","os":"linux"}`)
		for _, b := range [][]byte{config, []byte(layer)} {
			put(http.MethodPost, "/blobs/uploads/?digest="+digestOf(b), b, "application/octet-stream")
		}
		manifest, err := json.Marshal(map[string]any{
			"schemaVersion": 2, "mediaType": "application/vnd.oci.image.manifest.v1+json",
			"config": map[string]any{"mediaType": "application/vnd.oci.image.config.v1+json", "digest": digestOf(config), "size": len(config)},
			"layers": []any{map[string]any{"mediaType": "application/vnd.oci.image.layer.v1.tar", "digest": digestOf([]byte(layer)), "size": len(layer)}},
		})
		if err != nil {
			t.Fatal(err)
		}
		put(http.MethodPut, "/manifests/"+tag, manifest, "application/vnd.oci.image.manifest.v1+json")
		return "app/_manifests/" + digestOf(manifest), "app/_blobs/" + digestOf([]byte(layer))
	}
	oneManifest, oneLayer := push("1.0", "1")
	twoManifest, twoLayer := push("2.0", "2")
	a := e.api(http.MethodPost, "/api/v1/endpoints/partners/exposure-rules",
		[]byte(`{"name":"app-1","repository":"it/oci-images","packages":{"include":["app"]},"versions":{"range":">=1.0 <2"}}`))
	if a.Status != http.StatusCreated {
		t.Fatalf("the rule: %d %s", a.Status, a.Body)
	}
	epoch := a.Header.Get("Quader-Authz-Epoch")
	on := func(path string) answer {
		return e.send(r.partner, partnersHost, http.MethodGet, path, e.acmeSAT, nil, "Quader-Authz-Min-Epoch", epoch, "Accept", "application/json")
	}
	const items = "/api/v1/projects/it/repositories/oci-images/"
	describe := func(path string) string { return items + "items?path=" + url.QueryEscape(path) }

	for _, path := range []string{oneManifest, oneLayer} {
		for _, road := range []string{"/files/it/oci-images/" + path, describe(path)} {
			if a := on(road); a.Status != http.StatusOK {
				t.Errorf("exposed %s: %d %s", road, a.Status, a.Body)
			}
		}
	}
	// problem is a refusal without what names the request itself.
	problem := func(a answer) map[string]any {
		t.Helper()
		var out map[string]any
		if err := json.Unmarshal(a.Body, &out); err != nil {
			t.Fatalf("%d %s: %v", a.Status, a.Body, err)
		}
		delete(out, "instance")
		delete(out, "requestId")
		return out
	}
	missing := problem(on("/files/it/oci-images/app/_blobs/" + digestOf([]byte("none"))))
	for _, path := range []string{twoManifest, twoLayer} {
		if a := on("/files/it/oci-images/" + path); a.Status != http.StatusNotFound || !maps.Equal(problem(a), missing) {
			t.Errorf("hidden /files/ %s: %d %s, want the answer of a missing file %s", path, a.Status, a.Body, missing)
		}
		if a := on(describe(path)); a.Status != http.StatusNotFound {
			t.Errorf("hidden item %s: %d %s", path, a.Status, a.Body)
		}
		if a := e.send(r.def, "quader.test", http.MethodGet, "/files/it/oci-images/"+path, e.opsPAT, nil); a.Status != http.StatusOK {
			t.Errorf("%s on the default endpoint: %d %s", path, a.Status, a.Body)
		}
	}
	var page struct {
		Items []struct {
			Path string `json:"path"`
		} `json:"items"`
	}
	a = on(items + "children?recursive=true&limit=100")
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &page) != nil {
		t.Fatalf("the listing: %d %s", a.Status, a.Body)
	}
	var listed []string
	for _, it := range page.Items {
		listed = append(listed, it.Path)
	}
	for path, want := range map[string]bool{oneManifest: true, oneLayer: true, "app/_tags/1.0": true, twoManifest: false, twoLayer: false, "app/_tags/2.0": false} {
		if slices.Contains(listed, path) != want {
			t.Errorf("the listing names %s: %v, want %v (%v)", path, !want, want, listed)
		}
	}
}
