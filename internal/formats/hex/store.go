package hex

import (
	"context"
	"crypto"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/hex/rows"
)

// Store is the format's data port (Q-ARCH-193): the table hex_releases and the repository's signing key, implemented by
// internal/formatdata/hex and bound by the composition root. The storage hook writes through it in the item's transaction; the publish,
// the registry and the view read through it. Where a method takes a transaction, a nil one reads in a transaction of its own.
type Store interface {
	// Release reads the row of a release (Q-HEX-12); found is false for none.
	Release(ctx context.Context, tx formats.Tx, repoID int64, name, version string) (r rows.Held, found bool, err error)
	// PutRelease records a stored release in tx (R-HEX-012).
	PutRelease(ctx context.Context, tx formats.Tx, r rows.Release) error
	// DropRelease deletes in tx the row of a release whose tarball, the item given, was removed for good.
	DropRelease(ctx context.Context, tx formats.Tx, repoID int64, name, version string, itemID int64) error
	// Listed lists the releases the repository serves, by name and in Elixir's order: names and versions (R-HEX-012).
	Listed(ctx context.Context, repoID int64) ([]rows.Listed, error)
	// PackageReleases lists the releases the repository serves of a package in Elixir's order: its Package (R-HEX-004).
	PackageReleases(ctx context.Context, repoID int64, name string) ([]rows.Served, error)
	// PackageDetails lists the releases PackageReleases names with what the package's information shows of them (R-HEX-015).
	PackageDetails(ctx context.Context, repoID int64, name string) ([]rows.Detail, error)
	// SetDocs names in tx the documentation of a release, the item given (R-HEX-013); found is false for no such release.
	SetDocs(ctx context.Context, tx formats.Tx, repoID int64, name, version string, itemID int64) (found bool, err error)
	// SetRetirement retires, changes the retirement of or unretires a release in tx and records package.metadata_changed (R-HEX-014).
	SetRetirement(ctx context.Context, tx formats.Tx, c rows.RetireChange) error
	// Retirements reads the retirements of versions for the package screens, by the version's id; a version not retired has none.
	Retirements(ctx context.Context, keys []rows.VersionKey) (map[int64]rows.Retirement, error)
	// CopyRelease records in tx the source repository's release in the target, with the copied tarball's item (R-HEX-014); found is
	// false when the source holds no row of it.
	CopyRelease(ctx context.Context, tx formats.Tx, fromRepoID, toRepoID int64, name, version string, itemID int64) (found bool, err error)
	// CallerEmail is the e-mail address of the user with the principal id, "" for a principal without one (R-HEX-015).
	CallerEmail(ctx context.Context, principalID string) (string, error)
	// StoredVersions lists at most limit versions of a package whose tarball is live, the newest publish first.
	StoredVersions(ctx context.Context, repoID int64, name string, limit int) ([]string, error)
	// RecordPublished records package.published of a publish in tx.
	RecordPublished(ctx context.Context, tx formats.Tx, p rows.Published) error
	// PublicKey is the PEM of the repository's primary public key (R-HEX-006); nil for a repository without one.
	PublicKey(ctx context.Context, repoID int64) ([]byte, error)
	// Signer is the repository's primary key, which signs every registry resource (R-HEX-006, Q-HEX-5); nil for a repository
	// without one.
	Signer(ctx context.Context, repoID int64) (crypto.Signer, error)
}

// portOf asserts the data port a hook or a handler was handed.
func portOf(data any) (Store, error) {
	if st, ok := data.(Store); ok && st != nil {
		return st, nil
	}
	return nil, errNoPort()
}

// hostPort is the data port of the host a handler or the view runs on.
func hostPort(h formats.DataPorts) (Store, error) {
	if h == nil {
		return portOf(nil)
	}
	return portOf(h.FormatData(ID))
}
