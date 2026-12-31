package composer

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/rows"
	"github.com/guided-traffic/quader/internal/formats/docstamp"
)

// Store is the format's data port (Q-ARCH-193): the tables composer_versions and composer_abandoned and a remote's stored documents,
// implemented by internal/formatdata/composer and bound by the composition root. The storage, removal, restore and copy hooks write
// through it in the items' transaction; the upload, the documents and the package view read through it. Where a method takes a
// transaction, a nil one reads in a transaction of its own.
type Store interface {
	// DocumentDate dates a rendered document for every replica (Q-COMPOSER-15390).
	docstamp.Port
	// Version reads the row of a version by the package's name and the normalized version, in any state; found is false for a version
	// the repository never took.
	Version(ctx context.Context, tx formats.Tx, repoID int64, name, normalized string) (v rows.Version, found bool, err error)
	// PutVersion records a stored version as live in tx. The repository never took the version: the hook checked it under the package's
	// lock, so no row of it, live or removed, is there.
	PutVersion(ctx context.Context, tx formats.Tx, v rows.Version) error
	// Entries calls visit with each live version of a package, the newest first by the sort key, one row at a time (R-COMPOSER-005): a
	// document is rendered while the rows are read, never with all of them in memory. An error of visit ends the read and is returned.
	// begin is called at each start of the read, which may start over; visit asks nothing of the database.
	Entries(ctx context.Context, repoID int64, name string, begin func(), visit func(*rows.Version) error) error
	// StoredVersions lists at most limit live versions of a package as written, the newest upload first.
	StoredVersions(ctx context.Context, repoID int64, name string, limit int) ([]string, error)
	// RecordPublished records package.published of an upload or a copy in tx.
	RecordPublished(ctx context.Context, tx formats.Tx, p rows.Published) error
	// RemoveVersion moves a version's row to state (rows.StateTrashed or rows.StateDeleted) in tx; a tombstone stays one. found is false
	// when the repository holds no live or trashed row of the version (R-COMPOSER-013).
	RemoveVersion(ctx context.Context, tx formats.Tx, repoID int64, name, normalized, state string) (found bool, err error)
	// RestoreVersion brings a trashed version's row back unchanged in tx (R-COMPOSER-013); found is false for none in the trash.
	RestoreVersion(ctx context.Context, tx formats.Tx, repoID int64, name, normalized string) (found bool, err error)
	// CopyVersion writes the live row of a version of fromRepo as a live row of toRepo in tx, with its digests and dates and its entry,
	// or with entry in its place where entry is not nil (a remote's version promoted into a local, R-COMPOSER-013). The copier checked
	// under the package's lock that toRepo never took the version; found is false when fromRepo holds no live row of it.
	CopyVersion(ctx context.Context, tx formats.Tx, fromRepo, toRepo int64, name, normalized string, entry []byte) (found bool, err error)
	// PutRemoteVersion records a version a remote stored as live in tx (R-COMPOSER-016): a new row, a tombstone the upstream lists again
	// revived, or the row of a dev version whose later archive it stored updated, each with the upstream's entry as it came.
	PutRemoteVersion(ctx context.Context, tx formats.Tx, v rows.Version) error
	// SetRemoteReadme writes the README of a remote's live version in tx, as a second read of its archive of the SHA-256 found it (storage.md
	// Q-STOR-8750); a version whose row names another archive keeps its own.
	SetRemoteReadme(ctx context.Context, tx formats.Tx, repoID int64, name, normalized string, sha256 [32]byte, readme rows.Readme) error
	// VersionsBySHA256 lists the versions of a package whose rows name the archive of the SHA-256, live or in the trash: none for an
	// earlier archive of a dev version, which no row names any more, two for two versions of one upstream archive (Q-COMPOSER-55).
	VersionsBySHA256(ctx context.Context, tx formats.Tx, repoID int64, name string, sha256 [32]byte) ([]rows.Named, error)
	// StoredDocument reads the upstream's document a remote stores at path, whole from the blob store, outside every transaction, and
	// verified against its digest; none when it is not stored or larger than limit. sum is what HoldDocumentDigest answers for it.
	StoredDocument(ctx context.Context, repoID int64, path string, limit int64) (doc []byte, sum [32]byte, found bool, err error)
	// HoldDocumentDigest is the digest of the document a remote stores at path, in tx: zero when it is not stored. The document's row stays
	// held until tx ends, against its next fill, and is asked for before the package's row is locked (architecture.md Q-ARCH-150140).
	HoldDocumentDigest(ctx context.Context, tx formats.Tx, repoID int64, path string) ([32]byte, error)
	// MirrorAbandoned sets, changes or, for a nil a, clears a remote package's abandoned mark as its upstream's document states it, in tx
	// and without an event (R-COMPOSER-012); changed is false when the package held that mark already.
	MirrorAbandoned(ctx context.Context, tx formats.Tx, repoID int64, name string, a *rows.Abandoned) (changed bool, err error)
	// Abandoned reads a package's abandoned mark (R-COMPOSER-012); found is false for a package that is not abandoned.
	Abandoned(ctx context.Context, tx formats.Tx, repoID int64, name string) (a rows.Abandoned, found bool, err error)
	// SetAbandoned sets, changes or, for a nil a, clears a package's abandoned mark in tx and records package.metadata_changed by actor
	// of the repository repoKey; changed is false, and nothing is recorded, when the package held that mark already.
	SetAbandoned(ctx context.Context, tx formats.Tx, repoID int64, repoKey, name string, a *rows.Abandoned, actor string) (changed bool, err error)
	// AbandonedOf reads the abandoned marks of the packages keys names; a package that is not abandoned has no entry.
	AbandonedOf(ctx context.Context, keys []rows.PackageKey) (map[rows.PackageKey]rows.Abandoned, error)
	// ViewAbandoned lists at most limit stored versions of the repositories (by key) whose package is abandoned (R-API-085).
	ViewAbandoned(ctx context.Context, repos []string, limit int) ([]int64, error)
	// PutVersionFacts writes, in tx, the rows of the PHP a version runs on (package_runtimes) and of the packages it requires
	// (package_dependencies), read from its entry (R-COMPOSER-026).
	PutVersionFacts(ctx context.Context, tx formats.Tx, versionID int64, entry []byte) error
	// ViewVersions reads the live rows of package versions by their generic ids (R-COMPOSER-025), the README's text only with readme; a
	// version without one is absent.
	ViewVersions(ctx context.Context, ids []int64, readme bool) ([]rows.ViewVersion, error)
	// ViewFind returns the ids of at most limit versions of the repositories (by key) whose description contains text in any case or
	// whose keywords hold keyword; exactly one of the two is set (R-API-062).
	ViewFind(ctx context.Context, repos []string, text, keyword string, limit int) ([]int64, error)
}

// portOf asserts the data port a hook or a handler was handed.
func portOf(data any) (Store, error) {
	if st, ok := data.(Store); ok && st != nil {
		return st, nil
	}
	return nil, errs.E(errs.Internal, errs.CodeInternal, "composer: the data port is not bound")
}

// hostPort is the data port of the host a handler or the view runs on.
func hostPort(h formats.DataPorts) (Store, error) {
	if h == nil {
		return portOf(nil)
	}
	return portOf(h.FormatData(ID))
}
