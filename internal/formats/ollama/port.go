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
	// PutManifest writes a manifest's row and its references in tx; a row that exists stays as it is.
	PutManifest(ctx context.Context, tx formats.Tx, in rows.ManifestInput) error
	// HasManifest reports whether a manifest of the name has its row.
	HasManifest(ctx context.Context, tx formats.Tx, repoID int64, name string, digest [32]byte) (bool, error)
	// References lists what a manifest names.
	References(ctx context.Context, tx formats.Tx, repoID int64, name string, manifest [32]byte) ([]rows.Reference, error)
	// ReferencedBy lists the manifests of the name that name the target, as a blob or as a child.
	ReferencedBy(ctx context.Context, tx formats.Tx, repoID int64, name string, target [32]byte) ([][32]byte, error)
	// TagsPointingAt lists the tags of a name whose item holds the manifest with the digest.
	TagsPointingAt(ctx context.Context, tx formats.Tx, repoID int64, name string, digest [32]byte) ([]string, error)
	// RemoveManifest deletes a manifest's row and its references in tx.
	RemoveManifest(ctx context.Context, tx formats.Tx, repoID int64, name string, digest [32]byte) error
	// RecordPublished records package.published of a push in tx.
	RecordPublished(ctx context.Context, tx formats.Tx, p rows.Published) error
	// StoredTags lists at most limit tags a local repository serves of a name, newest push first.
	StoredTags(ctx context.Context, repoID int64, name string, limit int) ([]string, error)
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
