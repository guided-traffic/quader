package rows

// TagView is a tag with the facts of the manifest it points at, for the package view (R-OCI-031).
type TagView struct {
	// VersionID is the id of the version row of the tag.
	VersionID int64
	Tag       string
	Digest    [32]byte
	MediaType string
	// ArtifactType is the manifest's own artifactType, else its config's media type; "" for none.
	ArtifactType string
	// ConfigMediaType is the media type of an image manifest's config, "" for an index; with ArtifactType it names a model (R-OCI-047).
	ConfigMediaType string
	// Image is whether the manifest is an image the image scanning scans, as recorded at its commit (oci_manifests.image): such a
	// manifest is no model, whatever it calls itself (R-OCI-047).
	Image bool
	// Size is the size of the manifest document; Sizes what the image's is made of, counted over every child of an index as TagSizes
	// counts them (Q-OCI-130).
	Size  int64
	Sizes TagSize
	// Children are what an index names, in platform order, the attestations last and no more than asked for (Q-OCI-86080); empty for an
	// image manifest.
	Children []Child
}

// Child is a manifest an index names: the platform of the edge and, when the repository holds it, the child's own facts.
type Child struct {
	// Platform is "os/arch[/variant]", "" when the index names none for the child.
	Platform string
	Digest   [32]byte
	// Stored says that the repository holds the child's manifest; MediaType, Size and ContentSize are known only then. A remote
	// repository holds a platform once a client fetched it (Q-OCI-221).
	Stored      bool
	MediaType   string
	Size        int64
	ContentSize int64
}

// AttestationPlatform is the platform an index names an attestation manifest with: it is no image of a platform.
const AttestationPlatform = "unknown/unknown"

// TagSize is what the size of a tag's image is made of (R-OCI-031, Q-OCI-221): the content size of its manifest and, for an index,
// its children, counted once over all of them and once over the images of a platform.
type TagSize struct {
	ContentSize int64
	// Children counts the manifests an index names, ChildrenStored those the repository holds and ChildrenSize their summed content
	// size; Platforms, PlatformsStored and PlatformsSize the same over the children whose platform is not AttestationPlatform.
	Children, ChildrenStored, ChildrenSize    int64
	Platforms, PlatformsStored, PlatformsSize int64
}
