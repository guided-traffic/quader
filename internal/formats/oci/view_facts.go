package oci

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/chartarchive"
	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// An image's facts on the package screens (R-OCI-039 to R-OCI-041, Q-OCI-271 to Q-OCI-274).
//
// The description, the licence and the links of an image are the keys org.opencontainers.image.* of the image specification, read from
// the annotations of the tag's manifest, then of the first platform's manifest (an index is often annotated per platform only), then
// from the labels of the first platform's configuration: an annotation wins over a label. The annotations are part of the manifest, which
// every caller who reads the tag reads; the labels and the rest of the configuration are the config blob's content and reach only a
// caller who may read that blob (ViewData.ContentMetadata), so a list and a search show the annotations' description alone.

// imageKey is a key of the image specification the screens show and the member of the metadata it becomes.
type imageKey struct{ key, member string }

// imageKeys are the keys of the image specification the screens show, the licences last: the names of the links are those every format's
// Links block reads (homepage, documentationUrl, repositoryUrl).
func imageKeys() []imageKey {
	return []imageKey{
		{"org.opencontainers.image.description", "description"},
		{"org.opencontainers.image.title", "title"},
		{"org.opencontainers.image.url", "homepage"},
		{"org.opencontainers.image.documentation", "documentationUrl"},
		{"org.opencontainers.image.source", "repositoryUrl"},
		{"org.opencontainers.image.revision", "revision"},
		{"org.opencontainers.image.created", "created"},
		{"org.opencontainers.image.version", "imageVersion"},
		{"org.opencontainers.image.vendor", "vendor"},
		{"org.opencontainers.image.authors", "authors"},
		{"org.opencontainers.image.base.name", "baseName"},
		{"org.opencontainers.image.base.digest", "baseDigest"},
		{"org.opencontainers.image.licenses", "licenses"},
	}
}

// maxFactBytes bounds a fact taken from an annotation or a label: a description longer than a screen shows is cut there.
const maxFactBytes = 4 << 10

// The members of a version's metadata that are read from the config blob's content (ViewData.ContentMetadata).
const (
	memberConfigs = "configs"
	memberLabeled = "labeled"
	// memberChartFiles is a Helm chart's values read from its content layer (R-OCI-042).
	memberChartFiles = "chartFiles"
	// memberImages is the image list a Helm chart's Chart.yaml names (R-OCI-060), in the shape of a Helm repository's chart.
	memberImages = "images"
)

// The reasons of a configuration that is not read: configNotRead while the repository holds its blob and the job oci-describe reads it
// (Q-OCI-271), configNotStored while it does not (a remote's manifest is stored before its config, and the config is stored once a
// client pulls the image through the repository).
const (
	configNotRead   = "not-read"
	configNotStored = "not-stored"
)

// annotationsOf reads the stored annotations of a manifest row; none for a row without.
func annotationsOf(raw json.RawMessage) map[string]string {
	if len(raw) == 0 {
		return nil
	}
	var out map[string]string
	if json.Unmarshal(raw, &out) != nil {
		return nil
	}
	return out
}

// firstPlatform is the child of an index whose facts stand for the image: the first in platform order that is an image of a platform
// (an attestation is none). nil for an image manifest and for an index that holds none of its platforms.
func firstPlatform(tf rows.TagFacts) *rows.ManifestFacts {
	for i := range tf.Children {
		if tf.Children[i].Platform != rows.AttestationPlatform {
			return &tf.Children[i]
		}
	}
	return nil
}

// clipFact bounds a fact at maxFactBytes, at a character boundary.
func clipFact(s string) string {
	s = strings.TrimSpace(s)
	if len(s) <= maxFactBytes {
		return s
	}
	end := maxFactBytes
	for end > 0 && s[end]&0xC0 == 0x80 {
		end--
	}
	return s[:end]
}

// annotationFacts are the facts of the image from the annotations: the tag's manifest's first, then the first platform's.
func annotationFacts(tf rows.TagFacts) map[string]string {
	sources := []map[string]string{annotationsOf(tf.Image.Annotations)}
	if p := firstPlatform(tf); p != nil {
		sources = append(sources, annotationsOf(p.Annotations))
	}
	out := map[string]string{}
	for _, k := range imageKeys() {
		for _, src := range sources {
			if v := clipFact(src[k.key]); v != "" {
				out[k.member] = v
				break
			}
		}
	}
	return out
}

// imageConfigOf decodes a stored configuration; nil for none or one that is not an image's.
func imageConfigOf(raw json.RawMessage) *rows.ConfigFacts {
	if len(raw) == 0 {
		return nil
	}
	var cf rows.ConfigFacts
	if json.Unmarshal(raw, &cf) != nil {
		return nil
	}
	return &cf
}

// labelFacts are the facts of the image from the labels of the first platform's configuration (or the image's own), for the keys the
// annotations did not give.
func labelFacts(tf rows.TagFacts, given map[string]string) map[string]string {
	src := &tf.Image
	if p := firstPlatform(tf); p != nil {
		src = p
	}
	cf := imageConfigOf(src.ConfigFacts)
	if cf == nil {
		return nil
	}
	var labels map[string]string
	switch {
	case cf.Image != nil:
		labels = make(map[string]string, len(cf.Image.Labels))
		for _, l := range cf.Image.Labels {
			labels[l.Name] = l.Value
		}
	case cf.Chart != nil:
		labels = chartLabels(cf.Chart)
	case cf.Model != nil:
		labels = modelLabels(cf.Model)
	default:
		return nil
	}
	out := map[string]string{}
	for _, k := range imageKeys() {
		if _, ok := given[k.member]; ok {
			continue
		}
		if v := clipFact(labels[k.key]); v != "" {
			out[k.member] = v
		}
	}
	return out
}

// chartLabels are a Helm chart's facts under the keys of the image specification (R-OCI-042): Chart.yaml's description, home and
// first source, and the licence its annotation `artifacthub.io/license` names, which Artifact Hub's convention puts there.
func chartLabels(c *rows.ChartConfig) map[string]string {
	out := map[string]string{
		"org.opencontainers.image.description": c.Description,
		"org.opencontainers.image.url":         c.Home,
		"org.opencontainers.image.title":       c.Name,
	}
	if len(c.Sources) > 0 {
		out["org.opencontainers.image.source"] = c.Sources[0]
	}
	for _, a := range c.Annotations {
		if a.Name == "artifacthub.io/license" {
			out["org.opencontainers.image.licenses"] = a.Value
		}
	}
	return out
}

// chartImagesOf is the image list of a Helm chart's annotation `artifacthub.io/images` (R-OCI-060), read from its Chart.yaml by the
// reader a Helm repository's chart is read with (chartarchive.ImagesOf, formats/helm.md R-HELM-022), in the shape of its view data. An
// annotation the configuration's reader cut at its bound (manifest.MaxConfigString) ends in an entry that may be cut too: that entry is
// counted in omitted and not read. ok is false for a manifest that is no chart and for a chart that names no image.
func chartImagesOf(tf rows.TagFacts) (map[string]any, bool) {
	cf := imageConfigOf(tf.Image.ConfigFacts)
	if cf == nil || cf.Chart == nil {
		return nil, false
	}
	annotations := make(map[string]string, len(cf.Chart.Annotations))
	cutEntry := 0
	for _, a := range cf.Chart.Annotations {
		annotations[a.Name] = a.Value
		if a.Name == chartarchive.AnnotationImages && a.Cut {
			// The last entry of a block list starts at its last line that begins with "-"; before it, every entry is whole.
			whole := ""
			if i := strings.LastIndex(a.Value, "\n-"); i >= 0 {
				whole = a.Value[:i+1]
			}
			annotations[a.Name], cutEntry = whole, 1
		}
	}
	imgs := chartarchive.ImagesOf(annotations)
	imgs.Omitted += cutEntry
	if len(imgs.List) == 0 && imgs.Omitted == 0 && !imgs.Invalid {
		return nil, false
	}
	list := imgs.List
	if list == nil {
		list = []chartarchive.Image{}
	}
	return map[string]any{"list": list, "omitted": imgs.Omitted, "invalid": imgs.Invalid}, true
}

// chartLayer is the content layer of a Helm chart's manifest: its digest and size; ok false for a manifest that names none.
func chartLayer(blobs []byte) (rows.BlobDescriptor, bool) {
	var b rows.ImageBlobs
	if len(blobs) == 0 || json.Unmarshal(blobs, &b) != nil || b.Config == nil || b.Config.MediaType != manifest.MediaTypeHelmConfig {
		return rows.BlobDescriptor{}, false
	}
	for _, l := range b.Layers {
		if l.MediaType == manifest.MediaTypeHelmContent {
			return l, true
		}
	}
	return rows.BlobDescriptor{}, false
}

// chartDocs adds a Helm chart's README and values (R-OCI-042), read on demand from its content layer when the repository holds it:
// with facts, whether it has a README (wiki content, as every format's README) and its values (content of the layer, with the layer's
// path); with the README, its text and its file's name. A layer the repository does not hold (a remote's that no client fetched), or
// one that cannot be read, gives neither.
func chartDocs(ctx context.Context, st Store, d *formats.ViewData, name string, tf rows.TagFacts, want formats.ViewFields) {
	layer, ok := chartLayer(tf.Image.Blobs)
	if !ok || (!want.Has(formats.ViewFacts) && !want.Has(formats.ViewReadme)) {
		return
	}
	sum, ok := manifest.ParseDigest(layer.Digest)
	path := BlobPath(name, layer.Digest)
	if !ok {
		return
	}
	held, err := st.ExistingItems(ctx, nil, tf.RepoID, []string{path})
	if err != nil || len(held) == 0 {
		return
	}
	body, err := st.OpenBlob(ctx, sum, layer.Size)
	if err != nil {
		return
	}
	files := chartarchive.Read(ctx, body, chartarchive.Readme|chartarchive.Values)
	_ = body.Close()
	d.HasReadme = files.Readme != ""
	if want.Has(formats.ViewReadme) {
		d.Readme, d.ReadmeFile = files.Readme, files.ReadmeName
	}
	if !want.Has(formats.ViewFacts) {
		return
	}
	if d.Metadata == nil {
		d.Metadata = map[string]any{}
	}
	docs := map[string]any{"hasValues": files.HasValues}
	if files.HasValues {
		docs["values"], docs["valuesCut"] = files.Values, files.ValuesCut
	}
	if files.ReadmeCut {
		docs["readmeCut"] = true
	}
	if files.Err != nil {
		docs["unreadable"] = chartUnreadable(files.Err)
	}
	d.Metadata[memberChartFiles] = docs
	d.ContentMetadata = append(d.ContentMetadata, memberChartFiles)
	d.ContentPaths = append(d.ContentPaths, path)
}

// chartUnreadable names why a chart's package was not read to its end, as an unreadable configuration is named.
func chartUnreadable(err error) string {
	if untrusted.IsTooLarge(err) {
		return rows.UnreadableTooLarge
	}
	return rows.UnreadableInvalid
}

// The kinds of a model (R-OCI-047), of BuildKit's registry cache (R-OCI-053) and of a WebAssembly module (R-OCI-054), and the member of
// the version's metadata that names a model's packaging.
const (
	kindModel            = "model"
	kindBuildCache       = "build-cache"
	kindWasm             = "wasm"
	memberModelPackaging = "modelPackaging"
)

// setKind writes the kind of a manifest into a version's metadata (R-OCI-041), and a model's packaging beside it (R-OCI-047).
func setKind(md map[string]any, mediaType, artifactType, configMediaType string) {
	md["kind"] = artifactKind(mediaType, artifactType, configMediaType)
	if p := manifest.PackagingOf(artifactType, configMediaType); p != "" {
		md[memberModelPackaging] = p
	}
}

// artifactKind is the word for what a manifest holds (R-OCI-041, R-OCI-047, R-OCI-053, R-OCI-054): an image, a Helm chart, a model, a
// build cache, a WebAssembly module, a signature, an SBOM, an attestation, or another artifact. It reads the media type, the artifact
// type (the manifest's own, else its config's; a build cache's index records its cache config's, manifest.RowArtifactType) and the
// config's media type ("" for an index and where it is not known): a model is known by either (Q-OCI-300).
func artifactKind(mediaType, artifactType, configMediaType string) string {
	if manifest.PackagingOf(artifactType, configMediaType) != "" {
		return kindModel
	}
	switch mediaType {
	case manifest.MediaTypeImageIndex, manifest.MediaTypeDockerList:
		if artifactType == "" {
			return "image"
		}
	}
	switch {
	case artifactType == "" || manifest.ConfigKind(artifactType) == rows.ConfigImage:
		return "image"
	case artifactType == "application/vnd.cncf.helm.config.v1+json":
		return "helm-chart"
	case artifactType == manifest.MediaTypeBuildCacheConfig:
		return kindBuildCache
	case manifest.IsWasm(artifactType):
		return kindWasm
	case artifactType == "application/vnd.dev.cosign.simplesigning.v1+json", artifactType == "application/vnd.cncf.notary.signature",
		artifactType == "application/vnd.dev.cosign.artifact.sig.v1+json":
		return "signature"
	case artifactType == "application/spdx+json", artifactType == "text/spdx", artifactType == "application/vnd.cyclonedx+json",
		artifactType == "application/vnd.cyclonedx+xml", artifactType == "application/vnd.syft+json":
		return "sbom"
	case artifactType == "application/vnd.in-toto+json", artifactType == "application/vnd.dsse.envelope.v1+json",
		strings.HasPrefix(artifactType, "application/vnd.dev.sigstore.bundle"):
		return "attestation"
	}
	return "other"
}

// describeFacts adds the facts of a tag to its view data (R-OCI-039, R-OCI-040): with summary the description of the annotations and
// the kind of the artifact (the member kind, R-OCI-041: a list offers a chart's commands for a chart); with details and facts the
// annotations' facts, the licences, every held manifest's blobs and, as content of the config blobs, the configurations and the labels'
// facts with the paths of the blobs they were read from.
func describeFacts(d *formats.ViewData, name string, tf rows.TagFacts, want formats.ViewFields) {
	given := annotationFacts(tf)
	if want.Has(formats.ViewSummary) {
		d.Description = given["description"]
		if tf.Image.MediaType != "" {
			if d.Metadata == nil {
				d.Metadata = map[string]any{}
			}
			setKind(d.Metadata, tf.Image.MediaType, tf.Image.ArtifactType, tf.Image.ConfigMediaType)
		}
		// A Helm chart its Chart.yaml marks deprecated is deprecated, that version only and without a message (R-API-085).
		if tf.Image.ChartDeprecated {
			d.Deprecation = &formats.Deprecation{}
		}
	}
	if !want.Has(formats.ViewDetails | formats.ViewFacts) {
		return
	}
	if d.Metadata == nil {
		d.Metadata = map[string]any{}
	}
	if lic := given["licenses"]; lic != "" {
		d.Licenses = []string{lic}
	}
	for k, v := range given {
		if k != "licenses" {
			d.Metadata[k] = v
		}
	}
	blobs, configs := map[string]json.RawMessage{}, map[string]any{}
	var paths []string
	manifests := append([]rows.ManifestFacts{tf.Image}, tf.Children...)
	for _, m := range manifests {
		digest := "sha256:" + hex.EncodeToString(m.Digest[:])
		if len(m.Blobs) > 0 {
			blobs[digest] = m.Blobs
		}
		if m.ConfigDigest == nil {
			continue
		}
		cf := imageConfigOf(m.ConfigFacts)
		if cf == nil {
			kind := manifest.ConfigKind(m.ConfigMediaType)
			if kind == "" {
				kind = rows.ConfigImage
			}
			cf = &rows.ConfigFacts{Kind: kind, Unreadable: configNotStored}
			if m.ConfigStored {
				cf.Unreadable = configNotRead
			}
		}
		configs[digest] = cf
		paths = append(paths, BlobPath(name, "sha256:"+hex.EncodeToString(m.ConfigDigest[:])))
	}
	if len(blobs) > 0 {
		d.Metadata["blobs"] = blobs
	}
	if len(configs) == 0 {
		return
	}
	d.Metadata[memberConfigs] = configs
	if labeled := labelFacts(tf, given); len(labeled) > 0 {
		d.Metadata[memberLabeled] = labeled
	}
	if facts := modelFactsOf(tf, given); len(facts) > 0 {
		d.Metadata[memberModelFacts] = facts
	}
	if imgs, ok := chartImagesOf(tf); ok {
		d.Metadata[memberImages] = imgs
	}
	d.ContentMetadata = []string{memberConfigs, memberLabeled, memberModelFacts, memberImages}
	d.ContentPaths = paths
}
