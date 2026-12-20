package ollama

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ollama/rows"
)

// Store is the format's data port (Q-ARCH-193): the tables ollama_manifests, ollama_references and ollama_tombstones, implemented by
// internal/formatdata/ollama and bound by the composition root. The hooks write through it in the item's transaction; the handlers and
// the package view read through it. Where a method takes a transaction, a nil one reads in a transaction of its own.
type Store interface {
	RemoteStore
	// ExistingItems returns the paths among the given ones that are live files of the repository, with their sizes. In a transaction
	// it holds their rows against a concurrent removal until the transaction ends.
	ExistingItems(ctx context.Context, tx formats.Tx, repoID int64, paths []string) (map[string]int64, error)
	// PutManifest writes a manifest's row and its references in tx; a row that exists stays as it is.
	PutManifest(ctx context.Context, tx formats.Tx, in rows.ManifestInput) error
	// HasManifest reports whether a manifest of the name has its row.
	HasManifest(ctx context.Context, tx formats.Tx, repoID int64, name string, digest [32]byte) (bool, error)
	// References lists what a manifest names.
	References(ctx context.Context, tx formats.Tx, repoID int64, name string, manifest [32]byte) ([]rows.Reference, error)
	// ReferencedByAny lists, by target, the manifests of the name that name it, as a blob or as a child; a target none names is absent.
	ReferencedByAny(ctx context.Context, tx formats.Tx, repoID int64, name string, targets [][32]byte) (map[[32]byte][][32]byte, error)
	// ManifestsAmong returns the digests among the given ones that are recorded manifests of the name.
	ManifestsAmong(ctx context.Context, tx formats.Tx, repoID int64, name string, digests [][32]byte) ([][32]byte, error)
	// TagsPointingAt lists the tags of a name whose item holds the manifest with the digest.
	TagsPointingAt(ctx context.Context, tx formats.Tx, repoID int64, name string, digest [32]byte) ([]string, error)
	// TagTargets returns, for the tag paths among the given ones that the repository holds, the digest of the manifest each names: a
	// local tag item's content, or a remote's stored tag document.
	TagTargets(ctx context.Context, tx formats.Tx, repoID int64, paths []string) (map[string][32]byte, error)
	// CopyManifests writes the rows of the manifests a copy linked, and their references, under the target in tx; a manifest the target
	// records already keeps its row (Q-OLL-61).
	CopyManifests(ctx context.Context, tx formats.Tx, in rows.ManifestCopy) error
	// RemoveManifest deletes a manifest's row and its references in tx.
	RemoveManifest(ctx context.Context, tx formats.Tx, repoID int64, name string, digest [32]byte) error
	// RecordPublished records package.published of a push in tx.
	RecordPublished(ctx context.Context, tx formats.Tx, p rows.Published) error
	// StoredTags lists at most limit tags a local repository serves of a name, newest push first; a tag of a withheld manifest is none.
	StoredTags(ctx context.Context, repoID int64, name string, limit int) ([]string, error)
	// StoredFile reads at most max bytes of the live file at path in the repository that holds the version, and its whole size; found is
	// false where the repository holds none. A remote's tag is a version under the negative ID of its cache entry, whose document is the
	// file at the tag's path (ollama_remote_tags, migration 00245). The package view reads a model's manifest, config and text layers
	// through it when the page is shown (R-OLL-018, Q-OLL-14); it knows the version's ID and the repository's name, not the repository's
	// ID.
	StoredFile(ctx context.Context, versionID int64, path string, max int64) (body []byte, size int64, found bool, err error)
	// VersionSizes answers, for the given version IDs, a remote's tags among them, the bytes of the manifest each tag holds with the
	// config and the layers it names, and of a model list each child's the same; a version whose tag names no manifest row is absent.
	VersionSizes(ctx context.Context, versionIDs []int64) (map[int64]int64, error)

	// Deletion and restore (R-OLL-020, Q-OLL-35, delete.go).

	// RecordManifestDeleted writes ollama.manifest.deleted with its journal entry in tx.
	RecordManifestDeleted(ctx context.Context, tx formats.Tx, in rows.ManifestDeleted) error
	// RecordManifestRestored writes ollama.manifest.restored with its journal entry in tx (storage.md R-STOR-023).
	RecordManifestRestored(ctx context.Context, tx formats.Tx, in rows.ManifestRestored) error
	// NameWithheld answers from the replica's memory whether the name carries a withheld mark; known is false while the replica has not
	// read its set of such names, and for a port that keeps none.
	NameWithheld(repoID int64, name string) (withheld, known bool)
	// ItemWithheld reports whether the live item at the path holds a manifest that a mark of the name withholds.
	ItemWithheld(ctx context.Context, repoID int64, name, path string) (bool, error)
	// BlobServed reports whether a blob of the name is served: the name carries no mark, or a manifest of it that is not withheld names
	// the blob.
	BlobServed(ctx context.Context, repoID int64, name string, blob [32]byte) (bool, error)
	// WithheldAmong returns the digests among the given ones that a mark of the name withholds.
	WithheldAmong(ctx context.Context, tx formats.Tx, repoID int64, name string, digests [][32]byte) ([][32]byte, error)
	// WithheldVersions returns the ids of the live tags of the repositories (by "<project>/<key>") that name a withheld manifest.
	WithheldVersions(ctx context.Context, repos []string) ([]int64, error)
}

// portOf asserts the data port a hook or a handler was handed.
func portOf(data any) (Store, error) {
	if st, ok := data.(Store); ok && st != nil {
		return st, nil
	}
	return nil, errs.E(errs.Internal, errs.CodeInternal, "ollama: the data port is not bound")
}

// hostPort is the data port of the host a handler or the view runs on.
func hostPort(h formats.DataPorts) (Store, error) {
	if h == nil {
		return portOf(nil)
	}
	return portOf(h.FormatData(ID))
}
