package ollama

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ollama/rows"
)

// Store is the format's data port (Q-ARCH-193): the tables ollama_manifests and ollama_references, implemented by
// internal/formatdata/ollama and bound by the composition root. The hooks write through it in the item's transaction; the handlers and
// the package view read through it. Where a method takes a transaction, a nil one reads in a transaction of its own.
type Store interface {
	RemoteStore
	// ExistingItems returns the paths among the given ones that are live files of the repository, with their sizes. In a transaction
	// it holds their rows against a concurrent removal until the transaction ends.
	ExistingItems(ctx context.Context, tx formats.Tx, repoID int64, paths []string) (map[string]int64, error)
	// TrashedOnly returns those of the item paths whose file is in the trash can and that hold no live file (Q-OLL-81).
	TrashedOnly(ctx context.Context, tx formats.Tx, repoID int64, paths []string) (map[string]bool, error)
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
	// ManifestTags reads, in one statement, the live tags that name each of the manifests, the newest first (R-UI-283): a local tag's item or
	// a remote's stored tag document; of each manifest at most perManifest after the first skip, and limit in all. The order holds over the
	// tags read of one manifest, which are bounded.
	ManifestTags(ctx context.Context, of []rows.ManifestName, skip, perManifest, limit int) ([]rows.ManifestTag, error)
	// CopyManifests writes the rows of the manifests a copy linked, and their references, under the target in tx; a manifest the target
	// records already keeps its row (Q-OLL-61).
	CopyManifests(ctx context.Context, tx formats.Tx, in rows.ManifestCopy) error
	// RemoveManifest deletes a manifest's row and its references in tx.
	RemoveManifest(ctx context.Context, tx formats.Tx, repoID int64, name string, digest [32]byte) error
	// RecordPublished records package.published of a push in tx.
	RecordPublished(ctx context.Context, tx formats.Tx, p rows.Published) error
	// StoredTags lists at most limit tags a local repository serves of a name, newest push first.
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
	// RecordManifestDeleted writes ollama.manifest.deleted in tx (R-OLL-020).
	RecordManifestDeleted(ctx context.Context, tx formats.Tx, in rows.ManifestDeleted) error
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
