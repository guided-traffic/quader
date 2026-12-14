// Package rows holds the values that cross the Ollama format's data port (formats/ollama.md R-OLL-005): the format
// (internal/formats/ollama) and its data port (internal/formatdata/ollama) both import it, and it imports nothing of either. It is a leaf.
package rows

// The kinds of a reference (the column ollama_references.kind).
const (
	// KindBlob is a config or a layer of a model.
	KindBlob = "blob"
	// KindChild is a child of a model list, a model the client fetches as a blob of the name (Q-OLL-8).
	KindChild = "child"
)

// Manifest is a row of ollama_manifests.
type Manifest struct {
	RepoID int64
	Name   string
	// Digest is the manifest item's SHA-256.
	Digest    [32]byte
	MediaType string
	Size      int64
	// ContentSize is the sum of a model's config and layers, 0 for a list.
	ContentSize int64
}

// Reference is a row of ollama_references: what a manifest names.
type Reference struct {
	Target [32]byte
	Kind   string
	// Runner and Format are a child's, as the list names them; empty for a blob.
	Runner, Format string
}

// ManifestInput is a manifest's row with the references it names.
type ManifestInput struct {
	Manifest
	References []Reference
}

// Published is the event package.published of a push that gave a name a version (R-OLL-009, R-OCI-034's rule): the tag, the tag's
// item, the auto claim's outcome and the shadowing check's for the name's first version.
type Published struct {
	RepoKey string
	Name    string
	Version string
	Path    string
	SHA256  [32]byte
	Size    int64
	Actor   string
	// Claim is the outcome of the name's auto claim, "" when the version is not the first.
	Claim string
	// CopiedFrom is the repository ("<project>/<key>") a copy took the version from, "" for a push (storage.md R-STOR-019).
	CopiedFrom string
	// ShadowUndetermined says that the shadowing check of the first version could not determine its answer; Shadowed are the pairs of a
	// virtual repository and its remote member whose name the version shadows (R-REPO-048).
	ShadowUndetermined bool
	Shadowed           []ShadowPair
}

// ManifestCopy names the manifests whose rows a copy writes again under the target (formats/ollama.md Q-OLL-61): each row and its
// references as the source records them.
type ManifestCopy struct {
	FromRepoID int64
	FromName   string
	ToRepoID   int64
	ToName     string
	Digests    [][32]byte
}

// ShadowPair names a virtual repository and its remote member, both "<project>/<key>".
type ShadowPair struct{ Virtual, Remote string }

// ManifestDeleted is the event ollama.manifest.deleted of a manifest whose row a removal dropped, with its journal entry (R-OLL-020): the
// model or the list is gone from the name, so a restore that brings it back withholds it.
type ManifestDeleted struct {
	RepoID int64
	// RepoKey is "<projectKey>/<repoKey>".
	RepoKey string
	Name    string
	Digest  [32]byte
	// Deleted is the number of items the cascade removed for the manifest besides its own item: its tags, and the blobs and children
	// only it named.
	Deleted int
	// Actor is the principal id behind the removal, "" for a removal that no principal asked for (a retention run, a job).
	Actor string
}

// ManifestRestored is the event ollama.manifest.restored of a manifest a restore brought back from the trash can, with its journal entry (R-OLL-020,
// storage.md R-STOR-023): the replay after a backup restore lifts the mark the deletion's entry wrote.
type ManifestRestored struct {
	RepoID int64
	// RepoKey is "<projectKey>/<repoKey>".
	RepoKey string
	Name    string
	Digest  [32]byte
	// Actor is the principal id behind the restore.
	Actor string
}
