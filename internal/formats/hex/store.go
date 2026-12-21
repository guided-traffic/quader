package hex

import (
	"context"
	"encoding/json"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/hex/rows"
)

// Store is the format's data port (Q-ARCH-193): the tables hex_releases, hex_packages and hex_key_lists and the repository's signing key, implemented by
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
	// Withheld lists the releases of the packages whose tarballs the repositories store and the malware gate withholds, which Listed,
	// PackageReleases and UpstreamReleases leave out: a virtual repository takes none of them from another member (R-HEX-019).
	Withheld(ctx context.Context, repoIDs []int64, names []string) ([]rows.Withheld, error)
	// PackageDetails lists the releases PackageReleases names with what the package's information shows of them (R-HEX-015).
	PackageDetails(ctx context.Context, repoID int64, name string) ([]rows.Detail, error)
	// SetDocs names in tx the documentation of a release, the item given (R-HEX-013); found is false for no such release.
	SetDocs(ctx context.Context, tx formats.Tx, repoID int64, name, version string, itemID int64) (found bool, err error)
	// SetRetirement retires, changes the retirement of or unretires a release in tx and records package.metadata_changed (R-HEX-014).
	SetRetirement(ctx context.Context, tx formats.Tx, c rows.RetireChange) error
	// ViewVersions reads the rows of versions by their generic ids for the package screens, with the README's text when readme is set; a
	// version without a row is absent.
	ViewVersions(ctx context.Context, versionIDs []int64, readme bool) ([]rows.ViewVersion, error)
	// ViewFind returns at most limit ids of versions of the repositories (qualified names) whose description contains text in any case.
	ViewFind(ctx context.Context, repos []string, text string, limit int) ([]int64, error)
	// PutDependencies writes in tx the dependencies of the generic version from its release's row, written before (R-API-086).
	PutDependencies(ctx context.Context, tx formats.Tx, versionID int64) error
	// CopyRelease records in tx the source repository's release in the target, with the copied tarball's item (R-HEX-014); found is
	// false when the source holds no row of it.
	CopyRelease(ctx context.Context, tx formats.Tx, fromRepoID, toRepoID int64, name, version string, itemID int64) (found bool, err error)
	// CallerEmail is the e-mail address of the user with the principal id, "" for a principal without one (R-HEX-015).
	CallerEmail(ctx context.Context, principalID string) (string, error)
	// StoredVersions lists at most limit versions of a package whose tarball is live, the newest publish first.
	StoredVersions(ctx context.Context, repoID int64, name string, limit int) ([]string, error)
	// PutUpstream stores what an upstream's verified Package says in tx (R-HEX-016): its releases, a held one's checksums and dependencies
	// aside, and drops the releases it lists no longer and the remote does not hold. changed is true when a row changed.
	PutUpstream(ctx context.Context, tx formats.Tx, up rows.Upstream) (changed bool, err error)
	// UpstreamPackage reads what a remote keeps of an upstream's Package besides its releases; found is false for a name it never read.
	UpstreamPackage(ctx context.Context, repoID int64, name string) (p rows.UpstreamPackage, found bool, err error)
	// UpstreamReleases lists the releases a remote lists of a package in Elixir's order: the upstream's and those it holds.
	UpstreamReleases(ctx context.Context, repoID int64, name string) ([]rows.Served, error)
	// HoldRelease records in tx the tarball a remote stored of a listed release; held is false when the remote lists no release of the
	// version with the tarball's outer checksum.
	HoldRelease(ctx context.Context, tx formats.Tx, r rows.Release) (held bool, err error)
	// HeldReplaced lists in tx, with their rows locked, the releases of up's package whose tarball the remote holds and whose outer checksum
	// up lists otherwise (Q-HEX-108).
	HeldReplaced(ctx context.Context, tx formats.Tx, up rows.Upstream) ([]rows.Replaced, error)
	// RecordReplaced records proxy.upstream_replaced of a release whose held tarball went because its upstream replaced it, in tx.
	RecordReplaced(ctx context.Context, tx formats.Tx, e rows.ReplacedEvent) error
	// RemoteSettings reads the hex member of a remote's settings in tx, the fill's, which holds the repository's row (Q-HEX-110).
	RemoteSettings(ctx context.Context, tx formats.Tx, repoID int64) (json.RawMessage, error)
	// DropKeyLists drops in tx the upstream's key lists a remote keeps (Q-HEX-110).
	DropKeyLists(ctx context.Context, tx formats.Tx, repoID int64) error
	// DropUpstream drops in tx what the upstream's Packages of the names wrote; the releases whose tarballs the remote holds stay.
	DropUpstream(ctx context.Context, tx formats.Tx, repoID int64, names []string) error
	// KeyLists reads the upstream's key lists a remote keeps; PutKeyList keeps in tx one that passed its checks (rows.ListIntermediate,
	// rows.ListSigning).
	KeyLists(ctx context.Context, repoID int64) (rows.KeyLists, error)
	PutKeyList(ctx context.Context, tx formats.Tx, repoID int64, list string, body []byte) error
	// RecordPublished records package.published of a publish in tx.
	RecordPublished(ctx context.Context, tx formats.Tx, p rows.Published) error
	// PublicKey is the PEM of the repository's primary public key (R-HEX-006); nil for a repository without one.
	PublicKey(ctx context.Context, repoID int64) ([]byte, error)
	// SignRegistry signs a registry resource's payload with the repository's primary key (R-HEX-006, Q-HEX-5): RSA PKCS#1 v1.5 over its
	// SHA-512 (registry.SignRSA), the key opened for this one call and never handed out (Q-ARCH-1503). pem is the primary key's PEM the
	// caller read first: a primary key that is another one signs nothing and is rows.ErrSigningKeyChanged (Q-HEX-117); a repository
	// without a primary key is rows.ErrNoSigningKey.
	SignRegistry(ctx context.Context, repoID int64, pem, payload []byte) ([]byte, error)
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
