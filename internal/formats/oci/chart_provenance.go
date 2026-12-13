package oci

import (
	"encoding/hex"
	"strconv"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
)

// A Helm chart's provenance layer (formats/oci.md R-OCI-060, signatures.md Q-SIG-470): `helm push` stores the chart's `.prov` as a layer
// beside the chart layer. It is an OpenPGP cleartext-signed message whose text names the SHA-256 of the chart archive, which is the chart
// layer's digest. Its signature is a publisher's signature of the chart's manifest, so the gate judges a chart as every OCI artifact by its
// manifest; it is valid only when its signed text names the manifest's chart layer, which the OpenPGP check holds it to through the
// content locator "provenance:sha256:<chart layer>".
//
//	manifest (the subject) ── layers[0] chart layer  sha256:9f86…  ◀─┐
//	                       └─ layers[1] provenance   ── files: app-0.1.0.tgz: sha256:9f86…
//
// The detector reads the committed manifest only, never a layer (Q-SIG-48): the check reads the provenance layer by its digest. A
// remote's background fetch stores the layer, which Helm without --verify never asks for (fetchChartProvenance).

// chartProvenance finds a Helm chart's chart layer and its provenance layers in a manifest: ok is false for a manifest that is no chart
// or a chart without a chart layer.
func chartProvenance(m sigManifest) (chart [32]byte, provs []int, ok bool) {
	if m.Config == nil || baseType(m.Config.MediaType) != manifest.MediaTypeHelmConfig {
		return chart, nil, false
	}
	for _, l := range m.Layers {
		if baseType(l.MediaType) == manifest.MediaTypeHelmContent {
			chart, ok = manifest.ParseDigest(l.Digest)
			break
		}
	}
	if !ok {
		return chart, nil, false
	}
	for i, l := range m.Layers {
		if _, valid := manifest.ParseDigest(l.Digest); valid && l.Size > 0 && baseType(l.MediaType) == manifest.MediaTypeHelmProv {
			provs = append(provs, i)
		}
	}
	return chart, provs, true
}

// chartProvenanceCandidates are the signatures a Helm chart's manifest carries in its provenance layers: one each, its first signature
// packet (`helm package --sign` writes one), of the manifest committed. A manifest that is no chart, or a chart without a chart layer,
// names none. A layer above the bound Helm reads is named with its size, and the check refuses it unread (malformed, limits_exceeded).
func chartProvenanceCandidates(m sigManifest, self formats.SignatureLocator, location string) []formats.SignatureCandidate {
	chart, provs, ok := chartProvenance(m)
	if !ok {
		return nil
	}
	held := formats.SignatureLocatorProvenancePrefix + "sha256:" + hex.EncodeToString(chart[:])
	out := make([]formats.SignatureCandidate, 0, len(provs))
	for _, i := range provs {
		l := m.Layers[i]
		prov, _ := manifest.ParseDigest(l.Digest)
		out = append(out, formats.SignatureCandidate{
			Object: formats.SignatureLocator{Blob: prov, Size: l.Size, MediaType: manifest.MediaTypeHelmProv}, Subject: self.Blob,
			Role: formats.SignatureRolePublisher, SchemeHint: formats.SignatureSchemeOpenPGP, Source: formats.SignatureSourceEmbedded,
			Location:      location + "#/layers/" + strconv.Itoa(i),
			SignedContent: formats.SignatureLocator{Blob: prov, Locator: held},
		})
	}
	return out
}
