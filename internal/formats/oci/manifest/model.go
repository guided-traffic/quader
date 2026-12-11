package manifest

import "strings"

// What makes a manifest a model (formats/oci.md R-OCI-047, Q-OCI-300): its config is one of the five model configs, or its artifactType
// is one of the three model manifest types; an index is a model by KitOps' index type. Each packaging names itself in one of the two
// fields every producer writes, so neither the layers nor an annotation are read.

// The packagings of a model, the values of a version's metadata.modelPackaging.
const (
	PackagingDocker    = "docker"
	PackagingModelPack = "modelpack"
	PackagingKitOps    = "kitops"
)

// The media types of the model packagings.
const (
	MediaTypeDockerModelConfigV01 = "application/vnd.docker.ai.model.config.v0.1+json"
	MediaTypeDockerModelConfigV02 = "application/vnd.docker.ai.model.config.v0.2+json"
	MediaTypeModelPackConfig      = "application/vnd.cncf.model.config.v1+json"
	MediaTypeModelPackManifest    = "application/vnd.cncf.model.manifest.v1+json"
	// The first names of ModelPack, which modctl's releases v0.2.1 to v0.2.3 write: the same documents.
	MediaTypeModelPackConfigFirst   = "application/vnd.cnai.model.config.v1+json"
	MediaTypeModelPackManifestFirst = "application/vnd.cnai.model.manifest.v1+json"
	MediaTypeKitOpsConfig           = "application/vnd.kitops.modelkit.config.v1+json"
	MediaTypeKitOpsManifest         = "application/vnd.kitops.modelkit.manifest.v1+json"
	MediaTypeKitOpsIndex            = "application/vnd.kitops.modelkit.index.v1+json"
)

// baseMediaType is a media type without its parameters, in lower case (RFC 6838).
func baseMediaType(t string) string {
	base, _, _ := strings.Cut(t, ";")
	return strings.ToLower(strings.TrimSpace(base))
}

// ModelConfigPackaging is the packaging whose config has the media type, "" for a config that is no model's.
func ModelConfigPackaging(mediaType string) string {
	switch baseMediaType(mediaType) {
	case MediaTypeDockerModelConfigV01, MediaTypeDockerModelConfigV02:
		return PackagingDocker
	case MediaTypeModelPackConfig, MediaTypeModelPackConfigFirst:
		return PackagingModelPack
	case MediaTypeKitOpsConfig:
		return PackagingKitOps
	}
	return ""
}

// modelArtifactPackaging is the packaging whose manifest or index artifactType is the media type, "" for another.
func modelArtifactPackaging(artifactType string) string {
	switch baseMediaType(artifactType) {
	case MediaTypeModelPackManifest, MediaTypeModelPackManifestFirst:
		return PackagingModelPack
	case MediaTypeKitOpsManifest, MediaTypeKitOpsIndex:
		return PackagingKitOps
	}
	return ""
}

// PackagingOf is the packaging of a manifest by its artifactType and its config's media type (the config first: it is what a runtime
// reads); "" for a manifest that is no model. A row keeps the manifest's own artifactType, else its config's media type, as artifactType,
// and the config's media type in its blobs: either pair names the packaging.
func PackagingOf(artifactType, configMediaType string) string {
	if p := ModelConfigPackaging(configMediaType); p != "" {
		return p
	}
	if p := ModelConfigPackaging(artifactType); p != "" {
		return p
	}
	return modelArtifactPackaging(artifactType)
}

// ModelPackaging is the packaging of a parsed manifest that is a model (R-OCI-047): an image manifest by its config or its artifactType,
// an index by KitOps' index type; "" for anything else.
func ModelPackaging(m *Manifest) string {
	if m == nil {
		return ""
	}
	if m.Type == TypeIndex {
		if baseMediaType(m.ArtifactType) == MediaTypeKitOpsIndex {
			return PackagingKitOps
		}
		return ""
	}
	config := ""
	if m.Config != nil {
		config = m.Config.MediaType
	}
	return PackagingOf(m.ArtifactType, config)
}
