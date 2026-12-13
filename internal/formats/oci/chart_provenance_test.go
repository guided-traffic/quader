package oci

import (
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/chartarchive"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
)

// The chart of these tests as `helm push` writes it with its `.prov`: Chart.yaml as JSON, the chart layer and the provenance layer. The
// detector reads neither layer, so their bytes are short stand-ins; the OpenPGP check of a real provenance is the verifier's test
// (internal/signatures/scheme/openpgp).
var (
	chartConfig = []byte(`{"apiVersion":"v2","name":"chart","version":"0.1.0","annotations":{"artifacthub.io/images":` +
		`"- name: web\n  image: ghcr.io/acme/web:1.4.0\n- image: docker.io/library/redis:7.4\n"}}`)
	chartContent = []byte("the chart archive")
	chartProv    = []byte("-----BEGIN PGP SIGNED MESSAGE-----\n…")
)

// chartManifest is a chart's manifest over the layers named.
func chartManifest(layers ...sigDesc) []byte {
	return signatureManifest("", descOf(manifest.MediaTypeHelmConfig, chartConfig), nil, nil, layers...)
}

// chartProvenanceCase is check 18's sample of the kind "Helm provenance": the chart pushed with its provenance layer names one signature
// of its manifest, the provenance layer's first packet, held to the chart layer.
func chartProvenanceCase() formattest.SignatureCase {
	m := chartManifest(descOf(manifest.MediaTypeHelmContent, chartContent), descOf(manifest.MediaTypeHelmProv, chartProv))
	path := ManifestPath("chart", sha(m))
	chart := blobOf(chartContent)
	return formattest.SignatureCase{
		Kind: "provenance file", Path: path,
		Commit: func(h *formattest.Host) error {
			bind(h)
			for _, b := range [][]byte{chartConfig, chartContent, chartProv} {
				h.PutItem(BlobPath("chart", sha(b)), "application/octet-stream", b)
			}
			return pushManifest(h, "chart/manifests/0.1.0", m)
		},
		RemoveSubject: func(h *formattest.Host) error { return deleteManifest(h, "chart/manifests/"+sha(m)) },
		Want: []formats.SignatureCandidate{{
			Object: formats.SignatureLocator{Blob: blobOf(chartProv)}, Subject: blobOf(m), Role: formats.SignatureRolePublisher,
			SchemeHint: formats.SignatureSchemeOpenPGP, Source: formats.SignatureSourceEmbedded, Location: path + "#/layers/1",
			SignedContent: formats.SignatureLocator{
				Blob: blobOf(chartProv), Locator: formats.SignatureLocatorProvenancePrefix + "sha256:" + hex.EncodeToString(chart[:]),
			},
		}},
	}
}

// TestR_OCI_060_AChartsProvenanceLayerIsAPublishersSignatureOfItsManifest: a chart's provenance layer names one OpenPGP signature of the
// publisher whose subject is the chart's manifest and whose content is the layer's cleartext held to the chart layer's SHA-256
// (signatures.md Q-SIG-470), also one above 64 KiB, which the check refuses unread; a chart without a provenance layer, one without a
// chart layer and an image with a layer of the provenance type name none. Unit, milliseconds, manifests of a few hundred bytes.
func TestR_OCI_060_AChartsProvenanceLayerIsAPublishersSignatureOfItsManifest(t *testing.T) {
	content, prov := descOf(manifest.MediaTypeHelmContent, chartContent), descOf(manifest.MediaTypeHelmProv, chartProv)
	m := chartManifest(content, prov)
	p := ManifestPath("chart", sha(m))
	got := detectOCI(t, p, m)
	if len(got) != 1 {
		t.Fatalf("%d candidates, want 1: %+v", len(got), got)
	}
	g, chart := got[0], blobOf(chartContent)
	if g.Object.Blob != blobOf(chartProv) || g.Object.Size != int64(len(chartProv)) || g.Object.MediaType != manifest.MediaTypeHelmProv ||
		g.Part != 0 || g.Subject != blobOf(m) || g.Role != formats.SignatureRolePublisher || g.SchemeHint != formats.SignatureSchemeOpenPGP ||
		g.Source != formats.SignatureSourceEmbedded || g.Location != p+"#/layers/1" {
		t.Errorf("the candidate: %+v", g)
	}
	if want := "provenance:sha256:" + hex.EncodeToString(chart[:]); g.SignedContent.Blob != blobOf(chartProv) || g.SignedContent.Locator != want {
		t.Errorf("the signed content: %+v, want the provenance layer under %s", g.SignedContent, want)
	}

	// A layer above the bound is named with its size: the check refuses it unread (malformed, limits_exceeded) and never waits for it.
	big := prov
	big.Size = chartarchive.MaxProvenanceBytes + 1
	if got := detectOCI(t, p, chartManifest(content, big)); len(got) != 1 || got[0].Object.Size != int64(big.Size) {
		t.Errorf("a provenance layer above its bound names %+v, want one candidate of its size", got)
	}
	image := signatureManifest("", descOf("application/vnd.oci.image.config.v1+json", seedConfig), nil, nil, descOf("application/vnd.oci.image.layer.v1.tar", seedLayer), prov)
	for name, body := range map[string][]byte{
		"a chart without a provenance layer": chartManifest(content),
		"a chart without a chart layer":      chartManifest(prov),
		"an image with a provenance layer":   image,
	} {
		if got := detectOCI(t, ManifestPath("chart", sha(body)), body); len(got) != 0 {
			t.Errorf("%s names %+v", name, got)
		}
	}
}

// TestR_OCI_060_AChartsImagesAreReadAsAHelmRepositorysChart: the images of a chart's annotation stand in the version's metadata as a Helm
// repository's chart has them, as content of the config blob; an annotation the configuration's reader cut loses its last entry to
// omitted; a chart that names no image and an image carry none. Unit, milliseconds.
func TestR_OCI_060_AChartsImagesAreReadAsAHelmRepositorysChart(t *testing.T) {
	cfg := [32]byte{9}
	facts := func(raw []byte) rows.TagFacts {
		cf := manifest.ReadConfig(manifest.MediaTypeHelmConfig, raw)
		b, _ := json.Marshal(cf)
		return rows.TagFacts{Image: rows.ManifestFacts{
			MediaType: manifest.MediaTypeImageManifest, ArtifactType: manifest.MediaTypeHelmConfig, ConfigMediaType: manifest.MediaTypeHelmConfig,
			ConfigDigest: &cfg, ConfigFacts: b,
		}}
	}
	d := formats.ViewData{}
	describeFacts(&d, "chart", facts(chartConfig), formats.ViewDetails|formats.ViewFacts)
	imgs, _ := json.Marshal(d.Metadata[memberImages])
	if want := `{"invalid":false,"list":[{"name":"web","image":"ghcr.io/acme/web:1.4.0"},{"image":"docker.io/library/redis:7.4"}],"omitted":0}`; string(imgs) != want {
		t.Errorf("the images: %s, want %s", imgs, want)
	}
	if !strings.Contains(strings.Join(d.ContentMetadata, ","), memberImages) {
		t.Errorf("the images are not content of the config blob: %v", d.ContentMetadata)
	}

	// Entries of about 200 bytes: the 21st crosses the bound and is cut; 20 are listed, the cut one is omitted, never listed cut.
	entry := "- name: web\n  image: ghcr.io/acme/" + strings.Repeat("w", 170) + ":1.4.0\n"
	whole := manifest.MaxConfigString / len(entry)
	long, _ := json.Marshal(map[string]any{
		"name": "chart", "version": "0.1.0",
		"annotations": map[string]string{chartarchive.AnnotationImages: strings.Repeat(entry, whole+2)},
	})
	cut := formats.ViewData{}
	describeFacts(&cut, "chart", facts(long), formats.ViewDetails|formats.ViewFacts)
	if c, _ := cut.Metadata[memberImages].(map[string]any); c == nil || c["omitted"] != 1 || len(c["list"].([]chartarchive.Image)) != whole ||
		c["list"].([]chartarchive.Image)[whole-1].Image != strings.TrimSuffix(strings.TrimPrefix(entry, "- name: web\n  image: "), "\n") {
		t.Errorf("a cut annotation: %v", cut.Metadata[memberImages])
	}

	none := formats.ViewData{}
	describeFacts(&none, "chart", facts([]byte(`{"name":"chart","version":"0.1.0"}`)), formats.ViewDetails|formats.ViewFacts)
	if _, ok := none.Metadata[memberImages]; ok {
		t.Errorf("a chart without images carries them: %v", none.Metadata[memberImages])
	}
	img := formats.ViewData{}
	describeFacts(&img, "app", rows.TagFacts{Image: rows.ManifestFacts{
		MediaType: manifest.MediaTypeImageManifest, ConfigDigest: &cfg,
		ConfigFacts: configJSON(t, rows.ImageConfig{}),
	}}, formats.ViewDetails|formats.ViewFacts)
	if _, ok := img.Metadata[memberImages]; ok {
		t.Errorf("an image carries images: %v", img.Metadata[memberImages])
	}
}
