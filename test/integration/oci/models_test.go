//go:build integration

package oci

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/internal/vuln/store"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// modelFixture reads a fixture of the format's model tests (internal/formats/oci/testdata/models): Docker Hub's ai/smollm2 configs and a
// GGUF of 112 bytes.
func modelFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("../../../internal/formats/oci/testdata/models/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// modelImage is a model or an artifact of OCI 1.1: its config of the media type, its layers with their media types and paths, and the
// manifest that names them.
func modelImage(t *testing.T, artifactType, configType string, config []byte, layers ...modelLayer) image {
	t.Helper()
	ls := []any{}
	bodies := [][]byte{}
	for _, l := range layers {
		d := map[string]any{"mediaType": l.mediaType, "digest": digestOf(l.body), "size": len(l.body)}
		if l.path != "" {
			d["annotations"] = map[string]string{l.pathKey: l.path}
		}
		ls = append(ls, d)
		bodies = append(bodies, l.body)
	}
	doc := map[string]any{
		"schemaVersion": 2, "mediaType": manifestType, "layers": ls,
		"config": map[string]any{"mediaType": configType, "digest": digestOf(config), "size": len(config)},
	}
	if artifactType != "" {
		doc["artifactType"] = artifactType
	}
	m, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return image{config: config, layers: bodies, manifest: m}
}

type modelLayer struct {
	mediaType, pathKey, path string
	body                     []byte
}

// TestR_OCI_047_AModelIsStoredAndNotScannedAsAnImage: a Docker model (Docker Hub's ai/smollm2:latest config, a GGUF of 112 bytes and a
// licence), a ModelPack (ai/smollm2:360m's config, the GGUF under its path) and an ORAS file (the empty config), also in its older
// layout, pushed in process are stored as every artifact; the two models are of the kind model with their packaging, the ORAS files other artifacts, and none is an
// image (oci_manifests.image false): the image scanning's discovery makes no row for any, and each version grades N/A with the word
// Not an image, as every artifact that is no image (R-VULN-059), and so does the recorded build cache of BuildKit, whose config the push
// reads. An image pushed under a ModelPack's artifactType is the image it holds (Q-OCI-364): of the kind image in the version and in both
// lists, and queued by the discovery; so is one pushed under the empty config's type or BuildKit's cache config's (Q-OCI-5740). The push reads a model's config: its facts stand for whoever may read the
// config blob (R-OCI-048), and a layer keeps the path it names (R-OCI-049). The files of a model's folder, a tar, are listed
// (layerFilesListed). One replica and one of the role api; nine pushes of a few hundred bytes to 5 KiB; about 3 s.
func TestR_OCI_047_AModelIsStoredAndNotScannedAsAnImage(t *testing.T) {
	p := newProto(t, protoOptions{replicas: 1, setup: func(p *proto) {
		p.pathUser("noblobs", []string{"read"}, nil, []string{"**/_blobs/**"})
	}})
	gguf := modelFixture(t, "tiny.gguf")
	if len(gguf) != 112 {
		t.Fatalf("the GGUF fixture has %d bytes", len(gguf))
	}
	docker := modelImage(t, "", "application/vnd.docker.ai.model.config.v0.1+json", modelFixture(t, "smollm2-latest.config.json"),
		modelLayer{mediaType: "application/vnd.docker.ai.gguf.v3", body: gguf},
		modelLayer{mediaType: "application/vnd.docker.ai.license", body: []byte("Apache License 2.0")})
	modelpack := modelImage(t, "application/vnd.cncf.model.manifest.v1+json", "application/vnd.cncf.model.config.v1+json",
		modelFixture(t, "smollm2-360m.config.json"),
		modelLayer{mediaType: "application/vnd.cncf.model.weight.v1.raw", pathKey: "org.cncf.model.filepath", path: "SmolLM2-360M-Instruct-Q4_K_M.gguf", body: gguf})
	oras := modelImage(t, "application/vnd.unknown.artifact.v1", "application/vnd.oci.empty.v1+json", []byte("{}"),
		modelLayer{mediaType: "application/vnd.oci.image.layer.v1.tar", pathKey: "org.opencontainers.image.title", path: "model.gguf", body: gguf})
	want(t, p.pushImage(p.as("admin"), repoLocal, "ai/smollm2", "latest", docker), http.StatusCreated, "")
	want(t, p.pushImage(p.as("admin"), repoLocal, "ai/smollm2", "360m", modelpack), http.StatusCreated, "")
	want(t, p.pushImage(p.as("admin"), repoLocal, "files/model", "1.0", oras), http.StatusCreated, "")
	older := modelImage(t, "", "application/vnd.unknown.config.v1+json", []byte("{}"),
		modelLayer{mediaType: "application/vnd.oci.image.layer.v1.tar", pathKey: "org.opencontainers.image.title", path: "model.gguf", body: gguf})
	want(t, p.pushImage(p.as("admin"), repoLocal, "files/older", "1.0", older), http.StatusCreated, "")

	disguised := modelImage(t, "application/vnd.cncf.model.manifest.v1+json", "application/vnd.oci.image.config.v1+json",
		[]byte(`{"architecture":"amd64","os":"linux"}`), modelLayer{mediaType: "application/vnd.oci.image.layer.v1.tar+gzip", body: []byte("busybox")})
	want(t, p.pushImage(p.as("admin"), repoLocal, "acme/app", "1.0", disguised), http.StatusCreated, "")

	// The two configs that leave a manifest out by their bytes: BuildKit's own cache, and an image's configuration under either type.
	cached := image{config: cacheFile(t, "recorded/cache-config.json"), layers: [][]byte{[]byte("one"), []byte("two")}}
	cached.manifest = modelImage(t, "", "application/vnd.buildkit.cacheconfig.v0", cached.config,
		modelLayer{mediaType: "application/vnd.oci.image.layer.v1.tar+gzip", body: cached.layers[0]},
		modelLayer{mediaType: "application/vnd.oci.image.layer.v1.tar+gzip", body: cached.layers[1]}).manifest
	want(t, p.pushImage(p.as("admin"), repoLocal, "builds/cache", "buildcache", cached), http.StatusCreated, "")
	for name, configType := range map[string]string{"acme/empty": "application/vnd.oci.empty.v1+json", "acme/cache": "application/vnd.buildkit.cacheconfig.v0"} {
		img := modelImage(t, "", configType, []byte(`{"architecture":"amd64","os":"linux","rootfs":{"type":"layers","diff_ids":[]}}`),
			modelLayer{mediaType: "application/vnd.oci.image.layer.v1.tar+gzip", body: []byte("busybox")})
		want(t, p.pushImage(p.as("admin"), repoLocal, name, "1.0", img), http.StatusCreated, "")
	}

	if n := p.st.Number(`SELECT count(*) FROM oci_manifests WHERE image AND name NOT LIKE 'acme/%'`); n != 0 {
		t.Errorf("%d of the models, artifacts and build caches are images", n)
	}
	if n := p.st.Number(`SELECT count(*) FROM oci_manifests WHERE image AND name LIKE 'acme/%'`); n != 3 {
		t.Errorf("%d of the three images under another type are recorded as images", n)
	}
	if n := p.st.Number(`SELECT count(*) FROM oci_manifests WHERE cache_config_unread IS NOT NULL`); n != 0 {
		t.Errorf("%d pushed manifests wait for a config the push could read", n)
	}

	apiRep := p.st.Start(t, testenv.ReplicaOptions{Name: "api-a", Role: "api"})
	get := func(who, path string) map[string]any {
		t.Helper()
		tok := p.admin
		if who != "admin" {
			tok = p.quaderToken[who]
		}
		a := p.st.Do(apiRep, http.MethodGet, path, tok, nil)
		if a.Status != http.StatusOK {
			t.Fatalf("%s reads %s: %d %s", who, path, a.Status, a.Body)
		}
		return a.JSON(t)
	}
	version := func(who, name, tag string) map[string]any {
		t.Helper()
		md, _ := get(who, "/api/v1/packages/"+view.ID("oci", name)+"/versions/"+tag)["metadata"].(map[string]any)
		return md
	}
	for _, tc := range []struct{ name, tag, kind, packaging string }{
		{"ai/smollm2", "latest", "model", "docker"},
		{"ai/smollm2", "360m", "model", "modelpack"},
		{"files/model", "1.0", "other", ""},
		{"files/older", "1.0", "other", ""},
		{"acme/app", "1.0", "image", ""},
		{"acme/empty", "1.0", "image", ""},
		{"acme/cache", "1.0", "image", ""},
		{"builds/cache", "buildcache", "build-cache", ""},
	} {
		md := version("admin", tc.name, tc.tag)
		if md["kind"] != tc.kind || (tc.packaging == "" && md["modelPackaging"] != nil) || (tc.packaging != "" && md["modelPackaging"] != tc.packaging) {
			t.Errorf("%s:%s: kind %v, packaging %v, want %s %q", tc.name, tc.tag, md["kind"], md["modelPackaging"], tc.kind, tc.packaging)
		}
	}
	// R-OCI-050: the lists name a model's packaging beside its kind, so that a row offers the clients that read it: the package list by
	// the latest version, the version list with include=kind by each version.
	list, _ := get("admin", "/api/v1/packages?repository="+url.QueryEscape(project+"/"+repoLocal))["items"].([]any)
	for _, it := range list {
		if pkg := it.(map[string]any); pkg["name"] == "files/model" && pkg["modelPackaging"] != nil {
			t.Errorf("the package list names a packaging of the ORAS file: %v", pkg)
		} else if pkg["name"] == "acme/app" && (pkg["kind"] != "image" || pkg["modelPackaging"] != nil) {
			t.Errorf("the package list names the image under a model's artifactType a model: %v", pkg)
		}
	}
	versions, _ := get("admin", "/api/v1/packages/"+view.ID("oci", "ai/smollm2")+"/versions?include=kind")["items"].([]any)
	packagings := map[any]any{}
	for _, it := range versions {
		v := it.(map[string]any)
		packagings[v["version"]] = v["modelPackaging"]
	}
	if packagings["latest"] != "docker" || packagings["360m"] != "modelpack" {
		t.Errorf("the version list's packagings: %v", packagings)
	}

	// R-OCI-048: the push read the Docker model's config; its facts stand in the version's configs and modelFacts for whoever may read
	// the config blob, and nowhere for a person whose grant excludes the blobs, who still reads the kind and the layers.
	md := version("admin", "ai/smollm2", "latest")
	cfg, _ := md["configs"].(map[string]any)[docker.digest()].(map[string]any)
	if m, _ := cfg["model"].(map[string]any); m["parameters"] != "361.82 M" || m["quantization"] != "IQ2_XXS/Q4_K_M" || m["packaging"] != "docker" {
		t.Errorf("the Docker model's config: %v", cfg)
	}
	if facts, _ := md["modelFacts"].([]any); len(facts) < 4 || facts[0].(map[string]any)["key"] != "parameters" || facts[0].(map[string]any)["plain"] != true {
		t.Errorf("the Docker model's facts: %v", md["modelFacts"])
	}
	md = version("noblobs", "ai/smollm2", "latest")
	if md["configs"] != nil || md["modelFacts"] != nil || md["kind"] != "model" || md["blobs"] == nil {
		t.Errorf("a person who may not read the config blob: configs %v, facts %v, kind %v", md["configs"], md["modelFacts"], md["kind"])
	}
	// R-OCI-049: a layer keeps the path its annotation names.
	md = version("admin", "ai/smollm2", "360m")
	own, _ := md["blobs"].(map[string]any)[modelpack.digest()].(map[string]any)
	if layers, _ := own["layers"].([]any); len(layers) != 1 || layers[0].(map[string]any)["path"] != "SmolLM2-360M-Instruct-Q4_K_M.gguf" {
		t.Errorf("the ModelPack's layers: %v", own)
	}

	layerFilesListed(t, p, apiRep, modelpack)

	// The image scanning's discovery selects by oci_manifests.image: it queues the three images under another type and none of the others.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := postgres.Open(ctx, p.st.DatabaseConfig(), "ocimodels", "worker", testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := store.NewImages(db, store.SourceGrype).Discover(ctx, 0, 100); err != nil {
		t.Fatal(err)
	}
	if n := p.st.Number(`SELECT count(*) FROM vuln_image_scan WHERE name NOT LIKE 'acme/%'`); n != 0 {
		t.Errorf("the discovery queued %d scans of models, artifacts and build caches", n)
	}
	if n := p.st.Number(`SELECT count(*) FROM vuln_image_scan WHERE name LIKE 'acme/%'`); n != 3 {
		t.Errorf("the discovery queued %d scans of the three images under another type", n)
	}
	for _, v := range []struct {
		name, tag string
		image     bool
	}{
		{"ai/smollm2", "latest", false},
		{"ai/smollm2", "360m", false},
		{"files/model", "1.0", false},
		{"files/older", "1.0", false},
		{"builds/cache", "buildcache", false},
		{"acme/app", "1.0", true},
		{"acme/empty", "1.0", true},
		{"acme/cache", "1.0", true},
	} {
		r := get("admin", "/api/v1/packages/"+view.ID("oci", v.name)+"/versions/"+v.tag+"/vulnerabilities")
		repos, _ := r["repositories"].([]any)
		if len(repos) != 1 {
			t.Fatalf("%s:%s: the vulnerability report %v", v.name, v.tag, r)
		}
		g, _ := repos[0].(map[string]any)["grade"].(map[string]any)
		if (g["state"] == "not_an_image") == v.image || g["grade"] != "N/A" {
			t.Errorf("%s:%s: the grade %v, want N/A, Not an image %v", v.name, v.tag, g, !v.image)
		}
	}
}

// layerFilesListed is R-OCI-041 over a KitOps model whose folder is one tar of four files: the replica of the role api lists them from
// the stored layer in pages, to whoever may read the layer's content. A layer of another version, a person whose grant excludes the
// blobs, and another layer's cursor are refused, and a layer that is no tar says so.
func layerFilesListed(t *testing.T, p *proto, apiRep *testenv.Replica, other image) {
	t.Helper()
	folder := tarOf(t, "model/", "model/config.json", "model/weights.gguf", "model/tokenizer.json", "model/README.md")
	kit := modelImage(t, "", "application/vnd.kitops.modelkit.config.v1+json", modelFixture(t, "kitops.config.json"),
		modelLayer{mediaType: "application/vnd.kitops.modelkit.model.v1.tar", body: folder})
	want(t, p.pushImage(p.as("admin"), repoLocal, "ai/kit", "1.0", kit), http.StatusCreated, "")
	files := func(token, name, tag, digest, query string) testenv.Answer {
		t.Helper()
		return p.st.Do(apiRep, http.MethodGet, "/api/v1/packages/"+view.ID("oci", name)+"/versions/"+tag+"/layers/"+digest+"/files?"+query, token, nil)
	}
	refused := func(a testenv.Answer, status int, code string) {
		t.Helper()
		if a.Status != status || a.JSON(t)["code"] != code {
			t.Errorf("the files of a layer: %d %s, want %d %s", a.Status, a.Body, status, code)
		}
	}
	var paths []string
	cursor, pages := "", 0
	for more := true; more && pages < 5; pages++ {
		a := files(p.admin, "ai/kit", "1.0", digestOf(folder), "limit=3"+cursor)
		var page struct {
			State      string `json:"state"`
			Complete   bool   `json:"complete"`
			NextCursor string `json:"nextCursor"`
			Items      []struct {
				Path string `json:"path"`
				Kind string `json:"kind"`
				Size int64  `json:"size"`
			} `json:"items"`
		}
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &page) != nil || page.State != "listed" || !page.Complete {
			t.Fatalf("the files of the layer: %d %s", a.Status, a.Body)
		}
		for _, f := range page.Items {
			paths = append(paths, f.Path)
			if f.Kind != "file" || f.Size != int64(len(f.Path)) {
				t.Errorf("a file of the layer: %+v", f)
			}
		}
		if cursor, more = "&cursor="+url.QueryEscape(page.NextCursor), page.NextCursor != ""; more {
			refused(files(p.admin, "ai/smollm2", "360m", digestOf(other.layers[0]), cursor), http.StatusBadRequest, "invalid_cursor")
		}
	}
	if pages != 2 || !slices.Equal(paths, []string{"model/config.json", "model/weights.gguf", "model/tokenizer.json", "model/README.md"}) {
		t.Errorf("%d pages of the layer's files: %q", pages, paths)
	}
	refused(files(p.quaderToken["noblobs"], "ai/kit", "1.0", digestOf(folder), ""), http.StatusNotFound, "not_found")
	refused(files(p.admin, "ai/smollm2", "360m", digestOf(folder), ""), http.StatusNotFound, "not_found")
	if a := files(p.admin, "ai/smollm2", "360m", digestOf(other.layers[0]), ""); a.Status != http.StatusOK || a.JSON(t)["state"] != "not_a_tar" {
		t.Errorf("a GGUF's files: %d %s", a.Status, a.Body)
	}
}

// tarOf is a tar of the names, a folder where one ends with a slash, else a file that holds its name.
func tarOf(t *testing.T, names ...string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	for _, n := range names {
		h, body := &tar.Header{Name: n, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(n))}, n
		if strings.HasSuffix(n, "/") {
			h.Typeflag, h.Size, body = tar.TypeDir, 0, ""
		}
		if err := w.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
