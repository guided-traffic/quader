// Package rows holds the values that cross the data port of the OCI format (Q-ARCH-193, D-1, R-OCI-007): the format, an edge
// package that runs no SQL, passes them to the store, and internal/formatdata/oci, a domain package that may not import the
// format, receives them. Both import this leaf, which holds plain data and imports nothing of the module.
//
// The store persists what the format decided: the manifest parser of the format reads a manifest, and the rows arrive as the
// facts a referrers answer and a package screen need and the references the manifest names.
package rows

import (
	"encoding/json"
	"time"
)

// Reference kinds of oci_references.kind.
const (
	// KindManifest is a reference from an index to a manifest, or from a manifest to the manifest it points at.
	KindManifest = "manifest"
	// KindBlob is a reference from an image manifest to its config or a layer.
	KindBlob = "blob"
)

// MaxAnnotationBytes bounds the annotations a manifest row keeps; the rest is cut and the cut is recorded (R-OCI-007).
const MaxAnnotationBytes = 64 << 10

// Reference is one edge of the graph: a manifest names a manifest or a blob of the same image name.
type Reference struct {
	Target [32]byte
	// Kind is KindManifest or KindBlob.
	Kind string
	// Platform is "os/arch[/variant]" of the index entry that names the child manifest the edge points at; "" for every other
	// edge. The edge is where the fact lives, because only the index knows the platform of its child.
	Platform string
}

// Manifest is the row of a manifest of an image name (oci_manifests).
type Manifest struct {
	RepoID int64
	// Name is the image name below the repository.
	Name   string
	Digest [32]byte
	// MediaType is the manifest's media type without parameters.
	MediaType    string
	ArtifactType string
	// Subject is the digest the manifest names as its subject; nil for none.
	Subject *[32]byte
	// Size is the size of the manifest's own bytes.
	Size int64
	// ContentSize is the summed size of the config and the layers of an image manifest; the store sets it for an index to the sum of the
	// children's, at any depth (Q-OCI-130).
	ContentSize int64
	// Annotations is the JSON object of the annotations a referrers answer needs, at most MaxAnnotationBytes.
	Annotations json.RawMessage
	// AnnotationsCut says the annotations were cut at MaxAnnotationBytes, which a referrers answer reports.
	AnnotationsCut bool
	// Attachment says the format recognised the manifest by its content as a carrier of signatures, attestations or SBOMs and not as a
	// runnable image (signatures.md R-SIG-063, Q-SIG-82): the signature gate passes it.
	Attachment bool
	// Receipt says that Quader wrote the manifest, its own attestation of the subject (signatures.md R-SIG-054), whose signed statement
	// names the repository that holds the image. The commit of the attestation sets it; a client's push never does.
	Receipt bool
	// Image says the format recognised the manifest by its content as a container image a runtime may run (vulnerability-scanning.md
	// R-VULN-033): the image scanning scans it, and nothing else.
	Image bool
	// LayersUnread says that the manifest has the media types of an attachment under an image's config and that its layers, whose bytes
	// decide, were not read yet (signatures.md R-SIG-063). Until then Image is true and Attachment false.
	LayersUnread bool
	CreatedAt    time.Time
	// ConfigDigest is the digest of an image's configuration (R-OCI-040); nil for an index and for a config of another kind.
	ConfigDigest *[32]byte
	// CacheConfigUnread is the digest of BuildKit's cache config whose bytes decide whether the manifest is an image and were not read yet;
	// Image is true until then (Q-OCI-5740). nil for every other manifest.
	CacheConfigUnread *[32]byte
	// Blobs is the JSON of the [ImageBlobs] of an image manifest; nil for an index.
	Blobs json.RawMessage
	// ConfigFacts is the JSON of the [ConfigFacts] the reader read of the configuration; nil while it is not read.
	ConfigFacts json.RawMessage
	// ChartLayer is the digest of a Helm chart's content layer (R-OCI-042); nil for every other manifest.
	ChartLayer *[32]byte
	// ChartFiles is the JSON of the README and values read from the chart's content layer (chartarchive.Docs, Q-OCI-348); nil while
	// they are not read.
	ChartFiles json.RawMessage
}

// ManifestCopy names the manifests a copy linked from an image name of one repository to an image name of another (R-OCI-059): their
// rows and references are recorded under the target as the source holds them.
type ManifestCopy struct {
	FromRepoID int64
	FromName   string
	ToRepoID   int64
	ToName     string
	Digests    [][32]byte
}

// ManifestKey names a manifest of an image name.
type ManifestKey struct {
	Name   string
	Digest [32]byte
}

// GateFacts is what the signature gate asks of a recorded manifest (signatures.md R-SIG-063): whether it is an attachment, and the
// indexes of the name that list it, whose passing signature passes it too.
type GateFacts struct {
	Attachment bool
	// LayersUnread is [Manifest].LayersUnread: what the manifest is, is known once its layers were read.
	LayersUnread bool
	Indexes      [][32]byte
}

// ServeFacts is what the format asks of a stored manifest before it serves, copies or restores it: the first layer of one of the media
// types asked for (formats/oci.md R-OCI-056), nil for none, and whether the manifest waits for its layers ([Manifest].LayersUnread).
// SignaturesUnasked says that it is a remote's top-level manifest whose signatures are fetched and that no fetch of them was ever queued
// (signatures.md R-SIG-026).
type ServeFacts struct {
	Layer             *BlobDescriptor
	LayersUnread      bool
	SignaturesUnasked bool
}

// ManifestInput is a manifest to record in the transaction that writes its item, with the references it names.
type ManifestInput struct {
	Manifest
	References []Reference
}

// TagPage is a page of a tags list (R-OCI-015): the tags in the tag order of the format, after the cursor.
type TagPage struct {
	Tags []string
	// Next is the last tag of a full page and "" on the last page.
	Next string
}

// Published is a version an image name was given (R-REPO-048, R-OPS-014): a new tag, or the first manifest of the name pushed by its
// digest. Its event package.published carries what the guards of a first version decided.
type Published struct {
	// RepoKey is "<projectKey>/<repoKey>".
	RepoKey string
	Name    string
	// Version is the tag, or "sha256:<hex>" for a push by digest.
	Version string
	// Path, SHA256 and Size are those of the item the push committed: the tag item, or the manifest item.
	Path   string
	SHA256 [32]byte
	Size   int64
	// Actor is the principal id behind the push.
	Actor string
	// Claim is the outcome of the namespace auto claim of the name's first version, "" for a later version.
	Claim string
	// ShadowUndetermined says that a remote member of a containing virtual repository could not be asked whether it serves the name;
	// Shadowed are the virtual repositories and the remote members that serve it, published on the strength of manage.
	ShadowUndetermined bool
	Shadowed           []ShadowPair
	// CopiedFrom is the source repository ("<projectKey>/<repoKey>") of a version a copy gave the name (R-OCI-059), "" for a push.
	CopiedFrom string
}

// ShadowPair names a virtual repository and its remote member that serves a name.
type ShadowPair struct {
	Virtual, Remote string
}

// ManifestDeleted is the deletion of a manifest to record in the transaction that removes its item (R-OCI-018): the audit event
// oci.manifest.deleted.
type ManifestDeleted struct {
	RepoID int64
	// RepoKey is "<projectKey>/<repoKey>".
	RepoKey string
	Name    string
	Digest  [32]byte
	// Deleted is the number of items the cascade of the deletion removed besides the manifest itself (its tags, its referrers and
	// the children only it named).
	Deleted int
	// Actor is the principal id behind the removal, "" for a removal that no principal asked for (a retention run, a job).
	Actor string
}

// Graph is the manifest graph of one image name in one repository as the exposure of an endpoint reads it (formats/oci.md R-OCI-057):
// what an exposed tag reaches is decided over it. Each list holds at most the store's bound of rows; Cut says a list was cut there.
type Graph struct {
	// Manifests are the recorded manifests of the name with their subject (a referrer's), nil for none.
	Manifests []GraphManifest
	// Edges are the references the manifests name: an index's children (KindManifest), an image's config and layers (KindBlob).
	Edges []GraphEdge
	// Tags are the tags of the name with the digest of the manifest each holds: a local repository's tag items, a remote's stored tag
	// documents; attachment tags included.
	Tags []GraphTag
	Cut  bool
}

// GraphManifest is a manifest of a Graph. Receipt marks Quader's own attestation of the subject (Manifest.Receipt).
type GraphManifest struct {
	Digest  [32]byte
	Subject *[32]byte
	Receipt bool
}

// GraphEdge is a reference of a Graph: From names To, of kind KindManifest or KindBlob.
type GraphEdge struct {
	From, To [32]byte
	Kind     string
}

// GraphTag is a tag of a Graph.
type GraphTag struct {
	Tag    string
	Digest [32]byte
}
