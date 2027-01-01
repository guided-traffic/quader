package oci

import (
	"context"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
)

// What the signature gate of a repository judges of an image (signatures.md R-SIG-063, Q-SIG-82): a manifest or an index by tag and by
// digest is an artifact, and a platform manifest passes on an index of the name in the repository that lists it, because `cosign sign`
// of a tag signs the index; a manifest the format recognised by its content as a carrier of signatures, attestations or SBOMs is an
// attachment the gate passes, so that a client can reach and verify an image's signatures; a blob (a layer, a config) is no artifact of
// its own. The recognition looks at the content, never at a tag's name: an image pushed under `sha256-<hex>.sig` is judged.
//
// What passes without a signature is recognised by what it holds, never by what it lacks (Q-SIG-82): every layer of an attachment has a
// media type of R-SIG-023, so one layer of another type (an image layer of any compression, a type nobody knows) makes the manifest an
// artifact the gate judges. A layer's type is the pusher's word, so under an image's config the
// first bytes of every layer decide as well (manifest.BeginsAsArchive), and a manifest whose layers Quader has not read is an artifact and
// an image (attachment_layers.go).

// attachmentTypes are the artifact, config and layer media types R-SIG-023 recognises as a signature, an attestation or an SBOM, besides
// a Sigstore bundle's (isSigstoreBundleType). The row "every other artifact type" of R-SIG-023 is not among them: a Helm chart pushed
// with a subject is an artifact.
func attachmentTypes() []string {
	return []string{
		artifactNotation, layerJWS, layerCOSE, artifactCosignSig, layerSimpleSigning, layerDSSE,
		"application/vnd.in-toto+json",
		"application/spdx+json", "text/spdx", "application/vnd.cyclonedx+json", "application/vnd.cyclonedx+xml", "application/vnd.syft+json",
	}
}

// attachmentConfigTypes are the config media types an attachment may carry besides an attachment type: the empty config of an OCI
// artifact, and the image config of cosign's older layout and of Docker's attestation manifests.
func attachmentConfigTypes() []string {
	return []string{mediaTypeEmpty, manifest.MediaTypeImageConfig, manifest.MediaTypeDockerConfig}
}

// baseType is a media type without its parameters, in lower case (RFC 6838: type and subtype are case-insensitive).
func baseType(t string) string {
	base, _, _ := strings.Cut(t, ";")
	return strings.ToLower(strings.TrimSpace(base))
}

// isSigstoreBundleType reports whether a media type is a Sigstore bundle's: application/vnd.dev.sigstore.bundle+json (its version a
// parameter) or application/vnd.dev.sigstore.bundle.v0.<n>+json. A type that only begins like one is none.
func isSigstoreBundleType(base string) bool {
	if base == sigstoreBundlePrefix+"+json" {
		return true
	}
	minor, ok := strings.CutPrefix(base, sigstoreBundlePrefix+".v0.")
	if !ok {
		return false
	}
	minor, ok = strings.CutSuffix(minor, "+json")
	if !ok || minor == "" {
		return false
	}
	for _, c := range minor {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func isAttachmentType(t string) bool {
	base := baseType(t)
	return base != "" && (isSigstoreBundleType(base) || slices.Contains(attachmentTypes(), base))
}

// IsAttachment reports whether a parsed manifest is a carrier of signatures, attestations or SBOMs by its content (R-SIG-063). layers is
// what is known of its layers, which matters under an image's config alone. Every condition is a statement about what the manifest holds:
//   - an image manifest whose artifact type, when it has one, is an attachment type; whose config is an attachment type, the empty
//     config or an image config; whose every layer has an attachment type; and of which at least one of these names an attachment type.
//     Under an image config it has a layer, its layers were read, and none is empty or begins as an archive;
//   - an index that lists at least one manifest, every entry an image manifest with an attachment artifact type and no platform (a
//     referrers tag's index): a client that resolves a platform finds none in it, and an entry it fetches is judged on its own.
func IsAttachment(m *manifest.Manifest, layers manifest.Layers) bool {
	return attachmentTypesOnly(m) && (!layersDecide(m) || layers == manifest.LayersDocuments && manifest.LayersReadable(m))
}

// layersDecide reports whether a manifest names an image's config: there the first bytes of its layers decide beside their types, and one
// without a layer is no attachment.
func layersDecide(m *manifest.Manifest) bool {
	if m.Type != manifest.TypeImage || m.Config == nil {
		return false
	}
	base := baseType(m.Config.MediaType)
	return base == manifest.MediaTypeImageConfig || base == manifest.MediaTypeDockerConfig
}

// waitsForLayers reports whether only the bytes of its layers decide that a manifest is an attachment: it is an artifact and an image
// while they are not read.
func waitsForLayers(m *manifest.Manifest) bool {
	return attachmentTypesOnly(m) && layersDecide(m) && manifest.LayersReadable(m)
}

// attachmentTypesOnly is IsAttachment by the media types alone.
func attachmentTypesOnly(m *manifest.Manifest) bool {
	if m == nil {
		return false
	}
	if m.Type == manifest.TypeIndex {
		return attachmentIndex(m)
	}
	if m.ArtifactType != "" && !isAttachmentType(m.ArtifactType) {
		return false
	}
	named := m.ArtifactType != ""
	if m.Config != nil {
		switch {
		case isAttachmentType(m.Config.MediaType):
			named = true
		case !slices.Contains(attachmentConfigTypes(), baseType(m.Config.MediaType)):
			return false
		}
	}
	for _, l := range m.Layers {
		if !isAttachmentType(l.MediaType) {
			return false
		}
	}
	return named || len(m.Layers) > 0
}

func attachmentIndex(m *manifest.Manifest) bool {
	if len(m.Manifests) == 0 {
		return false
	}
	for _, d := range m.Manifests {
		if d.Platform != nil || !isAttachmentType(d.ArtifactType) {
			return false
		}
		if d.MediaType != manifest.MediaTypeImageManifest && d.MediaType != manifest.MediaTypeDockerManifest {
			return false
		}
	}
	return true
}

// IsImage reports whether a parsed manifest is a container image the image scanning scans (vulnerability-scanning.md R-VULN-033,
// Q-VULN-269): an image manifest that is no attachment, whose config a runtime reads as an image's or one of whose layers a runtime
// unpacks. Both are read as the runtimes read them, by family and not by a closed list: Docker Engine pulls a config of the image config
// types and of application/octet-stream, application/json and text/html, and a layer of any type under application/vnd.oci.image. or
// application/vnd.docker. or of those three (its distribution/registry.go); containerd unpacks the root filesystem's types
// (rootfsLayerType). What is left out holds neither (a Helm chart, a Flux artifact, a signature): nothing a runtime runs.
//
// A config leaves a manifest out in an OCI image manifest alone: under Docker's manifest type a config's type says nothing of what the
// manifest is, so its config's type, else its layers decide there. Two configs leave one out whatever begins like a runtime's in its
// layers, each by its bytes (vulnerability-scanning.md R-VULN-059, Q-OCI-5740): the empty config, which is one blob and known by its digest,
// under any type but an image's (an ORAS artifact, whose file layer is application/vnd.oci.image.layer.v1.tar), and BuildKit's cache config
// once it was read and names no root filesystem (formats/oci.md R-OCI-053: the layers are a build's, read by `--cache-from`). config says
// what is known of the latter; while it is not read, the manifest is an image. A model's config (R-OCI-047), whose layers may
// be application/vnd.docker.ai.*, leaves a manifest out only while no layer is a root filesystem's (rootfsLayerType), and an artifactType
// never does: it is the pusher's word, and no runtime reads it (Q-OCI-364). A modelcar carries an image config and is an image. layers is
// what is known of the layers, as IsAttachment takes it.
func IsImage(m *manifest.Manifest, config manifest.CacheConfig, layers manifest.Layers) bool {
	if m == nil || m.Type != manifest.TypeImage || IsAttachment(m, layers) {
		return false
	}
	unpacked, oci := runtimeLayerType, m.MediaType == manifest.MediaTypeImageManifest
	if m.Config != nil {
		switch {
		case runtimeConfigType(m.Config.MediaType):
			return true
		case oci && m.Config.Digest == emptyConfigDigest:
			return false
		case oci && config == manifest.CacheConfigCache && manifest.BuildCache(m):
			return false
		case oci && manifest.ModelConfigPackaging(m.Config.MediaType) != "":
			unpacked = rootfsLayerType
		}
	}
	return slices.ContainsFunc(m.Layers, func(l manifest.Descriptor) bool { return unpacked(l.MediaType) })
}

// waitsForCacheConfig reports whether only the bytes of its cache config decide that a manifest is no image (Q-OCI-5740): it is one while
// they are not read and would be none once they are a cache's.
func waitsForCacheConfig(m *manifest.Manifest) bool {
	return IsImage(m, manifest.CacheConfigUnread, manifest.LayersUnread) && !IsImage(m, manifest.CacheConfigCache, manifest.LayersUnread)
}

// runtimeLegacyTypes are the types Docker Engine takes for an image's config or layer from registries that served no better one.
func runtimeLegacyTypes() []string {
	return []string{"", "application/octet-stream", "application/json", "text/html"}
}

func runtimeConfigType(t string) bool {
	base := baseType(t)
	return base == manifest.MediaTypeImageConfig || base == manifest.MediaTypeDockerConfig || slices.Contains(runtimeLegacyTypes(), base)
}

func runtimeLayerType(t string) bool {
	base := baseType(t)
	return strings.HasPrefix(base, "application/vnd.oci.image.") || strings.HasPrefix(base, "application/vnd.docker.") ||
		slices.Contains(runtimeLegacyTypes(), base) || rootfsLayerType(t)
}

// rootfsLayerType reports whether a layer is of a type containerd unpacks as a root filesystem (IsLayerType of its
// core/images/mediatypes.go), in any compression and encrypted or not: OCI's, Docker's and EROFS's, a file system image (Q-OCI-367).
func rootfsLayerType(t string) bool {
	base := baseType(t)
	return strings.HasPrefix(base, "application/vnd.oci.image.layer.") || strings.HasPrefix(base, "application/vnd.docker.image.rootfs.") ||
		strings.HasPrefix(base, "application/vnd.erofs.layer.")
}

// Gate implements formats.SignatureAdapter (R-SIG-063). The facts of the manifests come from the format's data port in one read; a
// manifest that is not recorded is an artifact with nothing that covers it (fail closed). One that waits for its layers is read for the
// request it is served to before it is judged (settleForGate).
func (signatureAdapter) Gate(ctx context.Context, h formats.Host, repo formats.RepoRef, items []formats.GateItem) ([]formats.GateSubject, error) {
	out := make([]formats.GateSubject, len(items))
	keys := make([]rows.ManifestKey, 0, len(items))
	at := make([]int, 0, len(items))
	for i, it := range items {
		name, kind, _, ok := splitLayout(it.Path)
		if !ok || (kind != dirManifests && kind != dirTags) {
			continue // a blob, the tags list, a path outside the layout: no artifact of its own
		}
		out[i].Kind = formats.GateArtifact
		keys = append(keys, rows.ManifestKey{Name: name, Digest: it.Blob})
		at = append(at, i)
	}
	if len(keys) == 0 {
		return out, nil
	}
	st, err := storeOf(h)
	if err != nil {
		return nil, err
	}
	facts, err := st.GateFacts(ctx, repo.ID, keys)
	if err != nil {
		return nil, err
	}
	tried, err := settleForGate(ctx, repo.ID, facts)
	if err != nil {
		return nil, err
	}
	if tried {
		if facts, err = st.GateFacts(ctx, repo.ID, keys); err != nil {
			return nil, err
		}
	}
	for n, k := range keys {
		f, ok := facts[k]
		if !ok {
			continue
		}
		i := at[n]
		if f.Attachment {
			out[i].Kind = formats.GateAttachment
			continue
		}
		out[i].Covering = f.Indexes
	}
	return out, nil
}
