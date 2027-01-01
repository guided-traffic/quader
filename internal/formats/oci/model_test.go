package oci

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
)

// The model fixtures (formats/oci.md R-OCI-047): Docker Hub's ai/smollm2:latest (a Docker model of Model Runner) and :360m (ModelPack),
// manifests and configs as Docker Hub served them on 2026-12-12 (testdata/models/smollm2-*), and the other packagings assembled here in
// the shapes their tools write [the clients' sources: Model Runner v1.2.11, modctl v0.2.3, kit v1.17.0, oras v1.4.0]: a few hundred
// bytes each, a GGUF of 112 bytes (testdata/models/tiny.gguf) as the only weight, never a real model.

// modelFixture is a manifest of the fixtures with what R-OCI-047 says it is.
type modelFixture struct {
	name        string
	body        []byte
	contentType string
	// kind and packaging are the kind of R-OCI-041 and metadata.modelPackaging ("" for none); image whether it is an image to scan.
	kind, packaging string
	image           bool
	// paths are the paths R-OCI-049 keeps for its layers, in the manifest's order: the annotations', else the Kitfile's; "" for a layer
	// named by its role.
	paths []string
}

func readModelFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/models/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// layerAt is a layer descriptor with annotations.
func layerAt(mediaType string, body []byte, annotations map[string]string) sigDesc {
	d := descOf(mediaType, body)
	d.Annotations = annotations
	return d
}

// modelManifest is an OCI image manifest of a model or an artifact.
func modelManifest(t *testing.T, artifactType string, config sigDesc, layers ...sigDesc) []byte {
	t.Helper()
	m := map[string]any{"schemaVersion": 2, "mediaType": ctImage, "config": config, "layers": layers}
	if artifactType != "" {
		m["artifactType"] = artifactType
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func modelFixtures(t *testing.T) []modelFixture {
	t.Helper()
	gguf := readModelFixture(t, "tiny.gguf")
	licence := []byte("Apache License 2.0")
	readme := []byte("# quader-tiny\n")
	tarOf := []byte("a tar of the model's folder")
	empty := []byte("{}")
	kitConfig := readModelFixture(t, "kitops.config.json")
	// The digests the Kitfile of kitops.config.json names for its model and its docs, as kit pack writes them into the config.
	kitModel := sigDesc{MediaType: "application/vnd.kitops.modelkit.model.v1.tar", Digest: "sha256:" + repeat("1"), Size: 2048}
	kitDocs := sigDesc{MediaType: "application/vnd.kitops.modelkit.docs.v1.tar", Digest: "sha256:" + repeat("3"), Size: 1024}
	busyboxConfig := []byte(`{"architecture":"amd64","os":"linux","config":{"Cmd":["sh"]},"rootfs":{"type":"layers","diff_ids":[]}}`)
	return []modelFixture{
		{
			name: "Docker Hub's ai/smollm2:latest (Model Runner, config v0.1)", body: readModelFixture(t, "smollm2-latest.manifest.json"),
			contentType: ctImage, kind: kindModel, packaging: manifest.PackagingDocker, paths: []string{"", ""},
		},
		{
			name: "Docker Hub's ai/smollm2:360m (ModelPack)", body: readModelFixture(t, "smollm2-360m.manifest.json"),
			contentType: ctImage, kind: kindModel, packaging: manifest.PackagingModelPack, paths: []string{"SmolLM2-360M-Instruct-Q4_K_M.gguf"},
		},
		{
			name: "docker model package (config v0.2, a file a layer)", contentType: ctImage, kind: kindModel, packaging: manifest.PackagingDocker,
			body: modelManifest(t, "", descOf(manifest.MediaTypeDockerModelConfigV02, readModelFixture(t, "docker-v02.config.json")),
				layerAt("application/vnd.docker.ai.gguf.v3", gguf, map[string]string{"org.cncf.model.filepath": "model.gguf"}),
				layerAt("application/vnd.docker.ai.license", licence, map[string]string{"org.cncf.model.filepath": "LICENSE"})),
			paths: []string{"model.gguf", "LICENSE"},
		},
		{
			name: "docker model package --format cncf", contentType: ctImage, kind: kindModel, packaging: manifest.PackagingModelPack,
			body: modelManifest(t, manifest.MediaTypeModelPackManifest, descOf(manifest.MediaTypeModelPackConfig, readModelFixture(t, "smollm2-360m.config.json")),
				layerAt("application/vnd.cncf.model.weight.v1.raw", gguf, map[string]string{"org.cncf.model.filepath": "model.gguf"})),
			paths: []string{"model.gguf"},
		},
		{
			name: "modctl v0.2.3 (the first names)", contentType: ctImage, kind: kindModel, packaging: manifest.PackagingModelPack,
			body: modelManifest(t, manifest.MediaTypeModelPackManifestFirst, descOf(manifest.MediaTypeModelPackConfigFirst, readModelFixture(t, "modctl-cnai.config.json")),
				layerAt("application/vnd.cnai.model.weight.v1.raw", gguf, map[string]string{"org.cnai.model.filepath": "model.gguf"}),
				layerAt("application/vnd.cnai.model.doc.v1.raw", readme, map[string]string{"org.cnai.model.filepath": "README.md"})),
			paths: []string{"model.gguf", "README.md"},
		},
		{
			name: "modctl on main", contentType: ctImage, kind: kindModel, packaging: manifest.PackagingModelPack,
			body: modelManifest(t, manifest.MediaTypeModelPackManifest, descOf(manifest.MediaTypeModelPackConfig, readModelFixture(t, "modctl-cnai.config.json")),
				layerAt("application/vnd.cncf.model.weight.v1.raw", gguf, nil),
				layerAt("application/vnd.cncf.model.weight.v1.raw", licence, nil)),
			paths: []string{"", ""},
		},
		{
			name: "kit pack (the Kitfile names the paths)", contentType: ctImage, kind: kindModel, packaging: manifest.PackagingKitOps,
			body:  modelManifest(t, manifest.MediaTypeKitOpsManifest, descOf(manifest.MediaTypeKitOpsConfig, kitConfig), kitModel, kitDocs),
			paths: []string{"model", "README.md"},
		},
		{
			name: "kit pack --use-model-pack (tar layers)", contentType: ctImage, kind: kindModel, packaging: manifest.PackagingModelPack,
			body: modelManifest(t, manifest.MediaTypeModelPackManifest, descOf(manifest.MediaTypeModelPackConfig, readModelFixture(t, "smollm2-360m.config.json")),
				layerAt("application/vnd.cncf.model.weight.v1.tar", tarOf, nil), layerAt("application/vnd.cncf.model.doc.v1.tar", readme, nil)),
			paths: []string{"", ""},
		},
		{
			name: "oras push of a file", contentType: ctImage, kind: "other",
			body: modelManifest(t, "application/vnd.unknown.artifact.v1", descOf(mediaTypeEmpty, empty),
				layerAt("application/vnd.oci.image.layer.v1.tar", gguf, map[string]string{"org.opencontainers.image.title": "model.gguf"})),
			paths: []string{"model.gguf"},
		},
		{
			name: "oras push of a folder", contentType: ctImage, kind: "other",
			body: modelManifest(t, "application/vnd.unknown.artifact.v1", descOf(mediaTypeEmpty, empty),
				layerAt("application/vnd.oci.image.layer.v1.tar+gzip", tarOf,
					map[string]string{"org.opencontainers.image.title": "model", "io.deis.oras.content.unpack": "true"})),
			paths: []string{"model"},
		},
		{
			name: "a modelcar FROM busybox", contentType: ctImage, kind: "image", image: true,
			body: modelManifest(t, "", descOf(manifest.MediaTypeImageConfig, busyboxConfig),
				layerAt("application/vnd.oci.image.layer.v1.tar+gzip", []byte("busybox"), nil),
				layerAt("application/vnd.oci.image.layer.v1.tar+gzip", tarOf, nil)),
		},
		{
			name: "an image with a GGUF layer under an image config", contentType: ctImage, kind: "image", image: true,
			body: modelManifest(t, "", descOf(manifest.MediaTypeImageConfig, busyboxConfig), layerAt("application/vnd.docker.ai.gguf.v3", gguf, nil)),
		},
	}
}

// disguisedImages are manifests that name a model and hold what a runtime runs (SR-037): each artifactType that names one over an image's
// config and layer, and each model config over a layer containerd unpacks as a root filesystem, alone and beside a model's layer. With them
// the manifests that name a model by the artifactType alone and hold nothing a runtime runs, which stay models.
func disguisedImages(t *testing.T) []modelFixture {
	t.Helper()
	config, layer := []byte(`{"architecture":"amd64","os":"linux"}`), []byte("busybox")
	modelConfigs := []string{
		manifest.MediaTypeDockerModelConfigV01, manifest.MediaTypeDockerModelConfigV02, manifest.MediaTypeModelPackConfig,
		manifest.MediaTypeModelPackConfigFirst, manifest.MediaTypeKitOpsConfig,
	}
	var out []modelFixture
	for _, artifactType := range append([]string{
		manifest.MediaTypeModelPackManifest, manifest.MediaTypeModelPackManifestFirst, manifest.MediaTypeKitOpsManifest, manifest.MediaTypeKitOpsIndex,
	}, modelConfigs...) {
		out = append(out, modelFixture{
			name: "an image under the artifactType " + artifactType, contentType: ctImage, kind: "image", image: true,
			body: modelManifest(t, artifactType, descOf(manifest.MediaTypeImageConfig, config), descOf("application/vnd.oci.image.layer.v1.tar+gzip", layer)),
		})
	}
	for _, configType := range modelConfigs {
		for _, layerType := range []string{
			"application/vnd.oci.image.layer.v1.tar+gzip", "application/vnd.docker.image.rootfs.diff.tar.gzip",
			"application/vnd.oci.image.layer.v1.tar+gzip+encrypted", "application/vnd.erofs.layer.v1",
		} {
			out = append(out, modelFixture{
				name: "a " + layerType + " layer under the config " + configType, contentType: ctImage, kind: "image", image: true,
				body: modelManifest(t, "", descOf(configType, config), descOf(layerType, layer)),
			})
		}
	}
	return append(out,
		modelFixture{
			name: "an image's layer beside a model's under a model's config and artifactType", contentType: ctImage, kind: "image", image: true,
			body: modelManifest(t, manifest.MediaTypeModelPackManifest, descOf(manifest.MediaTypeModelPackConfig, config),
				descOf("application/vnd.cncf.model.weight.v1.raw", []byte("GGUF")), descOf("Application/Vnd.OCI.Image.Layer.v1.tar", layer)),
		},
		modelFixture{
			name: "a model's artifactType over the empty config", contentType: ctImage, kind: kindModel, packaging: manifest.PackagingModelPack,
			body: modelManifest(t, manifest.MediaTypeModelPackManifest, descOf(mediaTypeEmpty, []byte("{}")),
				descOf("application/vnd.oci.image.layer.v1.tar", []byte("GGUF"))),
		},
		modelFixture{
			name: "a model's artifactType over a config and layers no runtime reads", contentType: ctImage, kind: kindModel, packaging: manifest.PackagingKitOps,
			body: modelManifest(t, manifest.MediaTypeKitOpsManifest, descOf("application/vnd.example.config.v1+json", config),
				descOf("application/vnd.kitops.modelkit.model.v1.tar", []byte("GGUF"))),
		},
	)
}

func repeat(c string) string {
	out := ""
	for range 64 {
		out += c
	}
	return out
}

// TestR_OCI_047_R_VULN_059_AModelIsNoImage: each packaging's manifest is a model with its packaging, an ORAS artifact (the empty config) is
// another artifact, and neither is an image to scan (R-VULN-059, Q-VULN-366); a modelcar and an image whose layer is a GGUF stay images,
// and a KitOps index is a model too. A manifest that only calls itself a model is the image it holds (Q-OCI-364): an artifactType never
// takes an image out of the scan, a model's config only while no layer is a root filesystem's. Unit, milliseconds, the fixtures of
// modelFixtures and disguisedImages, a few hundred bytes each.
func TestR_OCI_047_R_VULN_059_AModelIsNoImage(t *testing.T) {
	for _, fx := range append(modelFixtures(t), disguisedImages(t)...) {
		m := parsed(t, fx.body, fx.contentType)
		if got := IsImage(m, manifest.CacheConfigUnread, manifest.LayersUnread); got != fx.image {
			t.Errorf("%s: an image to scan %v, want %v", fx.name, got, fx.image)
		}
		config := ""
		if m.Config != nil {
			config = m.Config.MediaType
		}
		md := map[string]any{}
		setKind(md, m.MediaType, m.EffectiveArtifactType(), config, IsImage(m, manifest.CacheConfigUnread, manifest.LayersUnread))
		if md["kind"] != fx.kind || (fx.packaging == "" && md[memberModelPackaging] != nil) || (fx.packaging != "" && md[memberModelPackaging] != fx.packaging) {
			t.Errorf("%s: metadata %v, want the kind %s and the packaging %q", fx.name, md, fx.kind, fx.packaging)
		}
		// A row keeps the manifest's own artifactType, else its config's media type: the kind of a list reads that, with the config's media
		// type of the blobs where the statement has it.
		if got := artifactKind(m.MediaType, m.EffectiveArtifactType(), "", IsImage(m, manifest.CacheConfigUnread, manifest.LayersUnread)); fx.kind == kindModel && got != kindModel {
			t.Errorf("%s: without the config's media type the kind is %s", fx.name, got)
		}
	}
	kitIndex, _ := json.Marshal(map[string]any{
		"schemaVersion": 2, "mediaType": ctIndex, "artifactType": manifest.MediaTypeKitOpsIndex,
		"manifests": []any{map[string]any{"mediaType": ctImage, "digest": seedDigest, "size": len(seedManifest)}},
	})
	m := parsed(t, kitIndex, ctIndex)
	md := map[string]any{}
	setKind(md, m.MediaType, m.EffectiveArtifactType(), "", IsImage(m, manifest.CacheConfigUnread, manifest.LayersUnread))
	if IsImage(m, manifest.CacheConfigUnread, manifest.LayersUnread) || md["kind"] != kindModel || md[memberModelPackaging] != manifest.PackagingKitOps {
		t.Errorf("a KitOps index: image %v, metadata %v", IsImage(m, manifest.CacheConfigUnread, manifest.LayersUnread), md)
	}
	// No other packaging has an index: one that names a model's manifest type lists images like any other.
	if got := artifactKind(ctIndex, manifest.MediaTypeModelPackManifest, "", false); got != "other" {
		t.Errorf("an index under a ModelPack's artifactType: %s", got)
	}
	// An artifact whose own artifactType is not a model's and whose config is: the config names the packaging (Q-OCI-300).
	if got := artifactKind(ctImage, "application/vnd.example.thing", manifest.MediaTypeDockerModelConfigV01, false); got != kindModel {
		t.Errorf("a model config under another artifactType: %s", got)
	}
}

// configsByDigest are the config fixtures by their digest, as a repository holds them.
func configsByDigest(t *testing.T) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	for _, f := range []string{"smollm2-latest.config.json", "smollm2-360m.config.json", "docker-v02.config.json", "modctl-cnai.config.json", "kitops.config.json"} {
		b := readModelFixture(t, f)
		out[sha(b)] = b
	}
	return out
}

// TestR_OCI_049_ALayerKeepsThePathItNames: the row of each fixture keeps the path its layers' annotations name (org.cncf.model.filepath,
// org.cnai.model.filepath, org.opencontainers.image.title), and a KitOps config the path its Kitfile names for the layer's digest; a layer
// that names none keeps none (the screens name it by its role, model-layers.spec.ts); a path above 512 bytes is cut and marked. Unit,
// milliseconds, the fixtures of modelFixtures.
func TestR_OCI_049_ALayerKeepsThePathItNames(t *testing.T) {
	configs := configsByDigest(t)
	for _, fx := range modelFixtures(t) {
		if fx.paths == nil {
			continue
		}
		m := parsed(t, fx.body, fx.contentType)
		var blobs rows.ImageBlobs
		if err := json.Unmarshal(manifest.ImageBlobs(m), &blobs); err != nil {
			t.Fatal(err)
		}
		files := map[string]string{}
		if cfg, ok := configs[m.Config.Digest]; ok {
			if model := manifest.ReadConfig(m.Config.MediaType, cfg).Model; model != nil {
				for _, f := range model.Files {
					files[f.Digest] = f.Path
				}
			}
		}
		got := make([]string, len(blobs.Layers))
		for i, l := range blobs.Layers {
			got[i] = l.Path
			if got[i] == "" {
				got[i] = files[l.Digest]
			}
		}
		if !slices.Equal(got, fx.paths) {
			t.Errorf("%s: paths %q, want %q", fx.name, got, fx.paths)
		}
	}
	long := strings.Repeat("dir/", 150) + "model.gguf"
	body := modelManifest(t, manifest.MediaTypeModelPackManifest, descOf(manifest.MediaTypeModelPackConfig, []byte("{}")),
		layerAt("application/vnd.cncf.model.weight.v1.raw", []byte("w"), map[string]string{"org.cncf.model.filepath": long}))
	var blobs rows.ImageBlobs
	if err := json.Unmarshal(manifest.ImageBlobs(parsed(t, body, ctImage)), &blobs); err != nil {
		t.Fatal(err)
	}
	if l := blobs.Layers[0]; len(l.Path) != rows.MaxLayerPath || !l.PathCut || !strings.HasPrefix(long, l.Path) {
		t.Errorf("a path of %d bytes is kept as %d bytes, cut %v", len(long), len(l.Path), l.PathCut)
	}
}

// TestR_OCI_048_AModelsFactsStandForWhoMayReadItsConfig: the version's facts of a model are the config's, in the order of R-OCI-048 with
// the plain path's four first and marked (Q-UI-2001), a fact the model does not name left out; the description, the licence and the
// links of a ModelPack fill what the annotations leave (labeled); all of it is content of the config blob, as the configurations are.
// Unit, milliseconds, Docker Hub's two configs.
func TestR_OCI_048_AModelsFactsStandForWhoMayReadItsConfig(t *testing.T) {
	facts := func(mediaType, file string) json.RawMessage {
		b, err := json.Marshal(manifest.ReadConfig(mediaType, readModelFixture(t, file)))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	var d formats.ViewData
	tf := rows.TagFacts{Image: rows.ManifestFacts{
		MediaType: ctImage, ArtifactType: manifest.MediaTypeDockerModelConfigV01, ConfigMediaType: manifest.MediaTypeDockerModelConfigV01,
		ConfigDigest: &[32]byte{1}, ConfigFacts: facts(manifest.MediaTypeDockerModelConfigV01, "smollm2-latest.config.json"),
	}}
	describeFacts(&d, "ai/smollm2", tf, formats.ViewSummary|formats.ViewDetails|formats.ViewFacts)
	got, _ := json.Marshal(d.Metadata[memberModelFacts])
	want := `[{"key":"parameters","value":"361.82 M","plain":true},{"key":"quantization","value":"IQ2_XXS/Q4_K_M","plain":true},` +
		`{"key":"format","value":"gguf","plain":true},{"key":"architecture","value":"llama","plain":true},` +
		`{"key":"created","value":"2025-03-24T12:49:41.576435+01:00"}]`
	if string(got) != want {
		t.Errorf("the facts of a Docker model:\n%s\nwant\n%s", got, want)
	}
	if d.Metadata["kind"] != kindModel || d.Metadata[memberModelPackaging] != manifest.PackagingDocker ||
		!slices.Contains(d.ContentMetadata, memberModelFacts) || len(d.ContentPaths) != 1 {
		t.Errorf("the kind, the packaging and the content: %v %v %v", d.Metadata, d.ContentMetadata, d.ContentPaths)
	}

	var p formats.ViewData
	tf.Image.ArtifactType, tf.Image.ConfigMediaType = manifest.MediaTypeModelPackManifest, manifest.MediaTypeModelPackConfig
	tf.Image.ConfigFacts = facts(manifest.MediaTypeModelPackConfig, "smollm2-360m.config.json")
	describeFacts(&p, "ai/smollm2", tf, formats.ViewDetails|formats.ViewFacts)
	got, _ = json.Marshal(p.Metadata[memberModelFacts])
	if string(got) != `[{"key":"format","value":"gguf","plain":true}]` {
		t.Errorf("a ModelPack that names only its format: %s", got)
	}
	if labeled, _ := p.Metadata[memberLabeled].(map[string]string); labeled["licenses"] != "Apache-2.0" {
		t.Errorf("a ModelPack's licence fills what the annotations leave: %v", p.Metadata[memberLabeled])
	}
}
