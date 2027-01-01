package oci

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
)

// GateFacts implements the data port's read of the signature gate (R-SIG-063) over the twin's rows.
func (t *twin) GateFacts(_ context.Context, repoID int64, keys []rows.ManifestKey) (map[rows.ManifestKey]rows.GateFacts, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := map[rows.ManifestKey]rows.GateFacts{}
	for _, k := range keys {
		m, ok := t.manifests[mkey{repoID, k.Name, k.Digest}]
		if !ok {
			continue
		}
		f := rows.GateFacts{Attachment: m.Attachment, LayersUnread: m.LayersUnread}
		for mk, refs := range t.refs {
			if mk.repo != repoID || mk.name != k.Name {
				continue
			}
			for _, r := range refs {
				if r.Kind == rows.KindManifest && r.Target == k.Digest {
					f.Indexes = append(f.Indexes, mk.digest)
				}
			}
		}
		out[k] = f
	}
	return out, nil
}

// referrersTagIndex builds an index whose descriptors carry an artifact type, as a referrers tag holds one.
func referrersTagIndex(artifactType string, manifests ...[]byte) []byte {
	descs := make([]sigDesc, len(manifests))
	for i, m := range manifests {
		descs[i] = descOf(ctImage, m)
		descs[i].ArtifactType = artifactType
	}
	b, _ := json.Marshal(map[string]any{"schemaVersion": 2, "mediaType": ctIndex, "manifests": descs})
	return b
}

func parsed(t *testing.T, body []byte, contentType string) *manifest.Manifest {
	t.Helper()
	m, err := manifest.Parse(body, contentType, New().parseLimits())
	if err != nil {
		t.Fatalf("%s: %v", body, err)
	}
	return m
}

// TestR_SIG_063_AnAttachmentIsRecognisedByItsContent: a Notation referrer, a cosign 3 bundle, an older .sig manifest with an image config,
// an SPDX referrer and a referrers tag's index are attachments; an image with a subject, a Helm chart with a subject and an index under a
// sha256-<hex> tag that lists images are not (Q-SIG-82). Unit, milliseconds, manifests built by the test.
func TestR_SIG_063_AnAttachmentIsRecognisedByItsContent(t *testing.T) {
	imageConfig := descOf("application/vnd.oci.image.config.v1+json", seedConfig)
	layer := descOf("application/vnd.oci.image.layer.v1.tar+gzip", seedLayer)
	notation := signatureManifest(artifactNotation, emptyConfig, seedSubject(), nil, descOf(layerJWS, sigEnvelope))
	bundle := signatureManifest("application/vnd.dev.sigstore.bundle.v0.3+json", emptyConfig, seedSubject(), nil,
		descOf("application/vnd.dev.sigstore.bundle.v0.3+json", sigBundle))
	oldSig := signatureManifest("", imageConfig, nil, nil, descOf(layerSimpleSigning, sigPayload1))
	spdx := signatureManifest("application/spdx+json", emptyConfig, seedSubject(), nil, descOf("application/spdx+json", sigSPDX))
	for name, body := range map[string][]byte{
		"a Notation referrer": notation, "a cosign 3 bundle": bundle, "an older .sig manifest": oldSig, "an SPDX referrer": spdx,
	} {
		if !IsAttachment(parsed(t, body, ctImage), manifest.LayersDocuments) {
			t.Errorf("%s is not recognised as an attachment", name)
		}
	}
	if !IsAttachment(parsed(t, referrersTagIndex(artifactNotation, notation), ctIndex), manifest.LayersDocuments) {
		t.Error("a referrers tag's index is not recognised as an attachment")
	}
	image := signatureManifest("", imageConfig, seedSubject(), nil, layer)
	helm := signatureManifest("", descOf("application/vnd.cncf.helm.config.v1+json", seedConfig), seedSubject(), nil,
		descOf("application/vnd.cncf.helm.chart.content.v1.tar+gzip", seedLayer))
	for name, body := range map[string][]byte{"an image with a subject": image, "a Helm chart with a subject": helm} {
		if IsAttachment(parsed(t, body, ctImage), manifest.LayersDocuments) {
			t.Errorf("%s is recognised as an attachment", name)
		}
	}
	if IsAttachment(parsed(t, indexOf(seedDigest+" linux/amd64"), ctIndex), manifest.LayersDocuments) {
		t.Error("an index that lists images is recognised as an attachment")
	}
}

// TestR_SIG_063_ARunnableImageNeverPassesAsAnAttachment: a manifest that marks itself as a signature (cosign's artifact type, or a
// simple-signing layer beside the image's) and carries a runnable layer of a type the former list of image layers did not name is an
// artifact the gate judges and an image the scanning scans (Q-SIG-82, Q-VULN-269), unless its config is the empty descriptor
// (R-VULN-059); so is one with a layer of a type nobody knows, an
// image config under a signature's artifact type without signature layers, and an index whose entries name a platform. The real
// carriers of every scheme R-SIG-023 reads stay attachments and are never an image to scan, those under an image config once their layers
// were read as documents. Under an image config a layer of each of these types that is not read, or begins as an archive, makes an artifact
// and an image. Unit, milliseconds, manifests built by the test.
func TestR_SIG_063_ARunnableImageNeverPassesAsAnAttachment(t *testing.T) {
	imageConfig := descOf(manifest.MediaTypeImageConfig, seedConfig)
	dockerConfig := descOf(manifest.MediaTypeDockerConfig, seedConfig)
	simple := descOf(layerSimpleSigning, sigPayload1)
	for _, layerType := range []string{
		"application/vnd.docker.image.rootfs.diff.tar",
		"application/vnd.docker.image.rootfs.diff.tar.zstd",
		"application/vnd.oci.image.layer.v1.tar+gzip+encrypted",
		"application/vnd.oci.image.layer.v1.tar+lz4",
	} {
		layer := descOf(layerType, seedLayer)
		for name, body := range map[string][]byte{
			"under cosign's artifact type":        signatureManifest(artifactCosignSig, imageConfig, nil, nil, layer),
			"beside a simple-signing layer":       signatureManifest("", imageConfig, nil, nil, simple, layer),
			"as a referrer of cosign's type":      signatureManifest(artifactCosignSig, imageConfig, seedSubject(), nil, simple, layer),
			"under a Sigstore bundle's type":      signatureManifest("application/vnd.dev.sigstore.bundle.v0.3+json", emptyConfig, nil, nil, layer),
			"with a Docker config and an in-toto": signatureManifest("", dockerConfig, nil, nil, descOf("application/vnd.in-toto+json", sigDSSE), layer),
		} {
			m := parsed(t, body, ctImage)
			if IsAttachment(m, manifest.LayersDocuments) {
				t.Errorf("an image with a %s layer %s is recognised as an attachment", layerType, name)
			}
			// Under the empty config the gate judges it and the scanning leaves it, whatever its layers (R-VULN-059).
			if wantImage := name != "under a Sigstore bundle's type"; IsImage(m, manifest.CacheConfigUnread, manifest.LayersUnread) != wantImage {
				t.Errorf("an image with a %s layer %s: an image to scan %v, want %v", layerType, name, !wantImage, wantImage)
			}
		}
	}
	for _, layerType := range append(attachmentTypes(), sigstoreBundlePrefix+"+json", sigstoreBundlePrefix+".v0.3+json") {
		for _, config := range []sigDesc{imageConfig, dockerConfig} {
			m := parsed(t, signatureManifest("", config, nil, nil, descOf(layerType, seedLayer)), ctImage)
			for _, layers := range []manifest.Layers{manifest.LayersUnread, manifest.LayersArchive} {
				if IsAttachment(m, layers) || !IsImage(m, manifest.CacheConfigUnread, layers) {
					t.Errorf("a %s layer under %s, read as %d: attachment %v, image %v; want an artifact and an image", layerType,
						config.MediaType, layers, IsAttachment(m, layers), IsImage(m, manifest.CacheConfigUnread, layers))
				}
			}
		}
	}
	unknown := signatureManifest(artifactCosignSig, imageConfig, nil, nil, simple, descOf("application/x-unknown", seedLayer))
	if IsAttachment(parsed(t, unknown, ctImage), manifest.LayersDocuments) {
		t.Error("a signature manifest with a layer of an unknown type is recognised as an attachment")
	}
	lookalike := signatureManifest("application/vnd.dev.sigstore.bundle.v9.tar+gzip", emptyConfig, nil, nil,
		descOf("application/vnd.dev.sigstore.bundle.v9.tar+gzip", seedLayer))
	if IsAttachment(parsed(t, lookalike, ctImage), manifest.LayersDocuments) {
		t.Error("a type that only begins like a Sigstore bundle's is recognised as an attachment")
	}
	notation := signatureManifest(artifactNotation, emptyConfig, seedSubject(), nil, descOf(layerJWS, sigEnvelope))
	withPlatform := []byte(`{"schemaVersion":2,"mediaType":"` + ctIndex + `","manifests":[{"mediaType":"` + ctImage + `","digest":"` +
		sha(notation) + `","size":` + strconv.Itoa(len(notation)) + `,"artifactType":"` + artifactNotation +
		`","platform":{"os":"linux","architecture":"amd64"}}]}`)
	if IsAttachment(parsed(t, withPlatform, ctIndex), manifest.LayersDocuments) {
		t.Error("an index whose entry names a platform is recognised as an attachment")
	}

	// The carriers of every scheme R-SIG-023 reads, in the shapes their tools push.
	bundleType := "application/vnd.dev.sigstore.bundle.v0.3+json"
	carriers := map[string][]byte{
		"a Notation JWS referrer":  notation,
		"a Notation COSE referrer": signatureManifest(artifactNotation, emptyConfig, seedSubject(), nil, descOf(layerCOSE, sigEnvelope)),
		"a Notation referrer in an image manifest's config": signatureManifest("", descOf(artifactNotation, seedConfig), seedSubject(), nil,
			descOf(layerJWS, sigEnvelope)),
		"a cosign 3 bundle referrer": signatureManifest(bundleType, emptyConfig, seedSubject(), nil, descOf(bundleType, sigBundle)),
		"a bundle layer of the unversioned type": signatureManifest("", emptyConfig, seedSubject(), nil,
			descOf("application/vnd.dev.sigstore.bundle+json", sigBundle)),
		"an older .sig manifest with two signatures": signatureManifest("", imageConfig, nil, nil, simple, descOf(layerSimpleSigning, sigPayload2)),
		"an older .sig manifest of Docker's types":   signatureManifest("", dockerConfig, nil, nil, simple),
		"a cosign referrer of the OCI 1.1 layout":    signatureManifest(artifactCosignSig, emptyConfig, seedSubject(), nil, simple),
		"an .att manifest":                           signatureManifest("", imageConfig, nil, nil, descOf(layerDSSE, sigDSSE)),
		"Docker's attestation manifest":              signatureManifest("", imageConfig, nil, nil, descOf("application/vnd.in-toto+json", sigDSSE)),
		"an SPDX referrer":                           signatureManifest("application/spdx+json", emptyConfig, seedSubject(), nil, descOf("application/spdx+json", sigSPDX)),
		"an .sbom manifest":                          signatureManifest("", imageConfig, nil, nil, descOf("text/spdx", sigSPDX)),
	}
	for name, body := range carriers {
		m := parsed(t, body, ctImage)
		if !IsAttachment(m, manifest.LayersDocuments) {
			t.Errorf("%s is not recognised as an attachment", name)
		}
		if IsImage(m, manifest.CacheConfigUnread, manifest.LayersDocuments) {
			t.Errorf("%s is an image to scan", name)
		}
	}
	if !IsAttachment(parsed(t, referrersTagIndex(artifactNotation, notation), ctIndex), manifest.LayersDocuments) {
		t.Error("a referrers tag's index is not recognised as an attachment")
	}
}

// TestR_SIG_063_UnderAnImageConfigTheLayersBytesDecide: a manifest under an image config whose layers have the types of R-SIG-023 waits for
// its layers; read as documents it is an attachment, Docker's recorded attestation manifest too. Under the empty config and a config of
// R-SIG-023 the types decide alone and nothing waits. More layers than are read are an image's. Unit, milliseconds, manifests built by the
// test and one recorded.
func TestR_SIG_063_UnderAnImageConfigTheLayersBytesDecide(t *testing.T) {
	imageConfig, simple := descOf(manifest.MediaTypeImageConfig, seedConfig), descOf(layerSimpleSigning, sigPayload1)
	layers := make([]sigDesc, manifest.MaxAttachmentLayers+1)
	for i := range layers {
		layers[i] = simple
	}
	for _, c := range []struct {
		what             string
		body             []byte
		waits, documents bool // waits for its layers; an attachment once they were read as documents
	}{
		{"the older layout of a signature", signatureManifest("", imageConfig, nil, nil, simple), true, true},
		{"the recorded attestation manifest", readAttestationFixture(t, "ubuntu-26.10-amd64-attestation.json"), true, true},
		{"as many layers as are read", signatureManifest("", imageConfig, nil, nil, layers[1:]...), true, true},
		{"one layer more", signatureManifest("", imageConfig, nil, nil, layers...), false, false},
		{"an image's layer beside", signatureManifest("", imageConfig, nil, nil, simple, descOf("application/vnd.oci.image.layer.v1.tar", seedLayer)), false, false},
	} {
		m := parsed(t, c.body, ctImage)
		for layers, attachment := range map[manifest.Layers]bool{
			manifest.LayersUnread: false, manifest.LayersArchive: false, manifest.LayersDocuments: c.documents,
		} {
			row := manifestInput(1, "app", m, nil, manifest.CacheConfigUnread, layers)
			if waits := c.waits && layers == manifest.LayersUnread; row.Attachment != attachment || row.Image == attachment || row.LayersUnread != waits {
				t.Errorf("%s, read as %d: attachment %v, image %v, waits %v; want %v, %v, %v", c.what, layers,
					row.Attachment, row.Image, row.LayersUnread, attachment, !attachment, waits)
			}
		}
	}
	for what, config := range map[string]sigDesc{"the empty config": emptyConfig, "a signature's config": descOf(artifactNotation, seedConfig)} {
		m := parsed(t, signatureManifest("", config, seedSubject(), nil, descOf(layerJWS, sigEnvelope)), ctImage)
		for _, layers := range []manifest.Layers{manifest.LayersUnread, manifest.LayersArchive, manifest.LayersDocuments} {
			if row := manifestInput(1, "app", m, nil, manifest.CacheConfigUnread, layers); !row.Attachment || row.Image || row.LayersUnread {
				t.Errorf("under %s, read as %d: attachment %v, image %v, waits %v; want an attachment by its types", what, layers,
					row.Attachment, row.Image, row.LayersUnread)
			}
		}
	}
}

// TestR_VULN_033_TheScanningSelectsWhatARuntimeRuns: an image is scanned by what it holds, whatever subject or artifact type it carries,
// and under a config nobody knows by one layer of any type a runtime unpacks: EROFS and encrypted ones too (Q-OCI-367). An artifact whose
// config and layers no runtime reads as an image's (a Helm chart, a Flux artifact) and an index are not. Unit, milliseconds, manifests
// built by the test.
func TestR_VULN_033_TheScanningSelectsWhatARuntimeRuns(t *testing.T) {
	imageConfig := descOf(manifest.MediaTypeImageConfig, seedConfig)
	// A config nobody knows, other than the empty object, which is no image's (TestR_VULN_059_AConfigLeavesAManifestOutByItsBytes).
	foreign := descOf("application/vnd.example.config+json", []byte(`{"example":1}`))
	layer := descOf("application/vnd.oci.image.layer.v1.tar+gzip", seedLayer)
	images := map[string][]byte{
		"an image":                          signatureManifest("", imageConfig, nil, nil, layer),
		"an image with a subject":           signatureManifest("", imageConfig, seedSubject(), nil, layer),
		"an image under a chart's type":     signatureManifest(manifest.MediaTypeHelmConfig, imageConfig, nil, nil, layer),
		"an image under an SPDX type":       signatureManifest("application/spdx+json", imageConfig, seedSubject(), nil, layer),
		"an image under a foreign config":   signatureManifest("", foreign, nil, nil, layer),
		"an image of Docker's legacy types": signatureManifest("", descOf("application/octet-stream", seedConfig), nil, nil, descOf("application/octet-stream", seedLayer)),
	}
	images["an EROFS layer under the empty type over other bytes"] = signatureManifest("", descOf(mediaTypeEmpty, seedLayer), nil, nil,
		descOf("application/vnd.erofs.layer.v1", seedLayer))
	for _, layerType := range []string{
		"application/vnd.erofs.layer.v1", "application/vnd.erofs.layer.v1+zstd", "Application/Vnd.EROFS.Layer.v1",
		"application/vnd.oci.image.layer.v1.tar+encrypted", "application/vnd.oci.image.layer.v1.tar+gzip+encrypted",
		"application/vnd.docker.image.rootfs.diff.tar.gzip+encrypted",
	} {
		images["a "+layerType+" layer under a foreign config"] = signatureManifest("", foreign, nil, nil, descOf(layerType, seedLayer))
	}
	for name, body := range images {
		if !IsImage(parsed(t, body, ctImage), manifest.CacheConfigUnread, manifest.LayersUnread) {
			t.Errorf("%s is not an image to scan", name)
		}
	}
	others := map[string][]byte{
		"a Helm chart": signatureManifest("", descOf(manifest.MediaTypeHelmConfig, seedConfig), seedSubject(), nil,
			descOf(manifest.MediaTypeHelmContent, seedLayer)),
		"a Flux artifact": signatureManifest("", descOf("application/vnd.cncf.flux.config.v1+json", seedConfig), nil, nil,
			descOf("application/vnd.cncf.flux.content.v1.tar+gzip", seedLayer)),
		"an EROFS layer under the empty config": signatureManifest("", emptyConfig, nil, nil, descOf("application/vnd.erofs.layer.v1", seedLayer)),
	}
	for name, body := range others {
		if IsImage(parsed(t, body, ctImage), manifest.CacheConfigUnread, manifest.LayersUnread) {
			t.Errorf("%s is an image to scan", name)
		}
	}
	if IsImage(parsed(t, indexOf(seedDigest+" linux/amd64"), ctIndex), manifest.CacheConfigUnread, manifest.LayersUnread) {
		t.Error("an index is an image to scan")
	}
}

// pushIndex pushes an index the way a client does.
func pushIndex(h *formattest.Host, path string, body []byte) error {
	resp, err := h.Serve(context.Background(), http.MethodPut, path, bytes.NewReader(body), false, func(r *http.Request) {
		r.Header.Set("Content-Type", ctIndex)
		r.ContentLength = int64(len(body))
	})
	if err != nil {
		return err
	}
	if resp.Code != http.StatusCreated {
		return fmt.Errorf("PUT %s: %d %s", path, resp.Code, resp.Body)
	}
	return nil
}

// gateCases is check 18's classification of OCI (R-SIG-063): a manifest by digest and by tag is an artifact, a platform manifest is
// covered by the index of the name that lists it, an attachment recognised by its content passes, a blob is none. Milliseconds.
func gateCases() []formattest.GateCase {
	idx := indexOf(seedDigest + " linux/amd64")
	notation := signatureManifest(artifactNotation, emptyConfig, seedSubject(), nil, descOf(layerJWS, sigEnvelope))
	withIndex := func(h *formattest.Host) error {
		if err := seed(h); err != nil {
			return err
		}
		return pushIndex(h, "app/manifests/multi", idx)
	}
	posing := signatureManifest(artifactCosignSig, descOf(manifest.MediaTypeImageConfig, seedConfig), nil, nil,
		descOf("application/vnd.docker.image.rootfs.diff.tar", seedLayer))
	withPosing := func(h *formattest.Host) error {
		if err := seed(h); err != nil {
			return err
		}
		return pushManifest(h, "app/manifests/posing", posing)
	}
	withReferrer := func(h *formattest.Host) error {
		if err := seed(h); err != nil {
			return err
		}
		h.PutItem(BlobPath("app", sha(sigEnvelope)), "application/octet-stream", sigEnvelope)
		return pushManifest(h, "app/manifests/"+sha(notation), notation)
	}
	payload := []byte(`{"critical":{"type":"cosign container image signature"},"optional":null}`)
	older := signatureManifest("", descOf(manifest.MediaTypeImageConfig, seedConfig), nil, nil, descOf(layerSimpleSigning, payload))
	withOlder := func(h *formattest.Host) error {
		if err := seed(h); err != nil {
			return err
		}
		h.PutItem(BlobPath("app", sha(payload)), "application/octet-stream", payload)
		return pushManifest(h, "app/manifests/"+sha(older), older)
	}
	return []formattest.GateCase{
		{Name: "a manifest by tag is an artifact", Seed: seed, Path: TagPath("app", "1"), Want: formats.GateArtifact},
		{Name: "a manifest by digest is an artifact", Seed: seed, Path: ManifestPath("app", seedDigest), Want: formats.GateArtifact, Attested: true},
		{
			Name: "a platform manifest is covered by its index", Seed: withIndex, Path: ManifestPath("app", seedDigest), Want: formats.GateArtifact,
			Covering: []string{ManifestPath("app", sha(idx))},
		},
		{
			Name: "a runnable image under a signature's artifact type is an artifact", Seed: withPosing, Path: TagPath("app", "posing"),
			Want: formats.GateArtifact,
		},
		{Name: "a Notation referrer is an attachment", Seed: withReferrer, Path: ManifestPath("app", sha(notation)), Want: formats.GateAttachment},
		{
			Name: "a signature of cosign's older layout is an attachment once its layers are read", Seed: withOlder,
			Path: ManifestPath("app", sha(older)), Want: formats.GateAttachment,
		},
		{Name: "a layer is none", Seed: seed, Path: BlobPath("app", sha(seedLayer)), Want: formats.GateNone},
	}
}
