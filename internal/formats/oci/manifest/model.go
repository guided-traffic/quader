package manifest

import "strings"

// What names a manifest a model (formats/oci.md R-OCI-047, Q-OCI-300): its config is one of the five model configs, or its artifactType
// is one of the three model manifest types; an index is a model by KitOps' index type. Each packaging names itself in one of the two
// fields every producer writes, so neither the layers nor an annotation are read for the name.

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

// PackagingOf is the packaging a manifest's row names: an image manifest's by its config's media type, else by its artifactType (its own,
// else its config's media type), an index's by KitOps' index type; "" for one that names no model. The name is the producer's word: a
// manifest that names a model and holds what a runtime runs is an image (oci.IsImage, R-OCI-047, Q-OCI-364).
func PackagingOf(mediaType, artifactType, configMediaType string) string {
	switch mediaType {
	case MediaTypeImageIndex, MediaTypeDockerList:
		if baseMediaType(artifactType) == MediaTypeKitOpsIndex {
			return PackagingKitOps
		}
		return ""
	}
	if p := ModelConfigPackaging(configMediaType); p != "" {
		return p
	}
	if p := ModelConfigPackaging(artifactType); p != "" {
		return p
	}
	return modelArtifactPackaging(artifactType)
}
