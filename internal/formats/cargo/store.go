package cargo

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/rows"
)

// Store is the format's data port (Q-ARCH-193): the table cargo_versions and a remote's stored index files, implemented by internal/formatdata/cargo and bound by the
// composition root. The hooks, the copier and the yank write through it in the item's, the copy's or the yank's transaction; the
// publish, the index files, the search and the package view read through it. Where a method takes a transaction, a nil one reads in a
// transaction of its own.
type Store interface {
	// Version reads the row of a crate version by its canonical name and canonical version, in any state; found is false for a version
	// the repository never took.
	Version(ctx context.Context, tx formats.Tx, repoID int64, canonical, versionCanon string) (v rows.Version, found bool, err error)
	// Spelling reads the spelling of a crate the repository holds or held, a tombstone's included (R-CARGO-004); found is false for a
	// canonical name it never took.
	Spelling(ctx context.Context, tx formats.Tx, repoID int64, canonical string) (name string, found bool, err error)
	// PutVersion records a stored version as live in tx; a tombstone of the version becomes live with the new row.
	PutVersion(ctx context.Context, tx formats.Tx, v rows.Version) error
	// RemoveVersion moves a version's row to the trash (state rows.StateTrashed) or to its tombstone (rows.StateDeleted) in tx
	// (R-CARGO-013); found is false for a version the repository does not hold or holds as a tombstone already.
	RemoveVersion(ctx context.Context, tx formats.Tx, repoID int64, canonical, versionCanon, state string) (found bool, err error)
	// RestoreVersion brings a version's row back from the trash in tx; found is false for a row that is not in the trash.
	RestoreVersion(ctx context.Context, tx formats.Tx, repoID int64, canonical, versionCanon string) (found bool, err error)
	// CopyVersion writes the source's live row of a version, its line, checksum and yank included, into the target in tx; a tombstone of
	// the version in the target becomes live with it (R-CARGO-013). found is false when the source holds no live row of the version.
	CopyVersion(ctx context.Context, tx formats.Tx, fromRepoID, toRepoID int64, canonical, versionCanon string) (found bool, err error)
	// Lines reads the live lines of a crate in the order of their publishes (R-CARGO-006), each with the crate's spelling of its row.
	Lines(ctx context.Context, tx formats.Tx, repoID int64, canonical string) ([]rows.Line, error)
	// SetRemoteLines sets the lines and the yanked of live versions of a remote's crate in tx, which holds the crate's lock, as the
	// upstream's index file now lists them (R-CARGO-016); the reason is cleared and no event is recorded. changed is false when every
	// row held its line already.
	SetRemoteLines(ctx context.Context, tx formats.Tx, repoID int64, canonical string, lines []rows.RemoteLine) (changed bool, err error)
	// SetRemoteFacts writes the facts and the README of a remote's live version in tx, as a second read of its .crate found them (storage.md
	// Q-STOR-8750); the line, the yank, the order and the times stay.
	SetRemoteFacts(ctx context.Context, tx formats.Tx, repoID int64, canonical, versionCanon string, facts []byte, readme rows.Readme) error
	// StoredIndex reads the upstream's index file a remote stores at path, whole from the blob store, outside every transaction, and
	// verified against its digest (R-CARGO-015); found is false when none is stored, or it is larger than limit. sum is what IndexDigest
	// answers for it.
	StoredIndex(ctx context.Context, repoID int64, path string, limit int64) (doc []byte, sum [32]byte, found bool, err error)
	// IndexDigest is the digest of the index file a remote stores at path, in tx: zero when it is not stored. The file's row stays held
	// until tx ends, against its next fill: call it before the crate's row is locked (architecture.md Q-ARCH-150140).
	IndexDigest(ctx context.Context, tx formats.Tx, repoID int64, path string) ([32]byte, error)
	// SetYank sets a live version's yank in tx, which holds the crate's lock, and records package.metadata_changed with the change yank
	// or unyank (R-CARGO-012). changed is false when the version held the yank and the reason already, and then nothing is recorded.
	SetYank(ctx context.Context, tx formats.Tx, c rows.YankChange) (changed bool, err error)
	// ViewVersions reads what the screens show of package versions by their ids (R-CARGO-024): their live rows' facts, yank, whether a
	// README is kept, the line only with line and the README's text only with readme. A version without a live row is absent.
	ViewVersions(ctx context.Context, ids []int64, line, readme bool) ([]rows.ViewVersion, error)
	// ViewFind returns at most limit versions of the repositories (qualified names) whose description contains text in any case or
	// whose keywords hold keyword; exactly one of the two is set.
	ViewFind(ctx context.Context, repos []string, text, keyword string, limit int) ([]int64, error)
	// PutVersionFacts writes, in tx, the rows of who depends on what (package_dependencies) of a package version from its index line
	// (R-API-086, R-CARGO-024).
	PutVersionFacts(ctx context.Context, tx formats.Tx, versionID int64, line []byte) error
	// Search reads at most limit crates of a repository whose canonical name contains query, the exact name first and then by name,
	// each with its live versions (R-CARGO-014).
	Search(ctx context.Context, repoID int64, query string, limit int) ([]rows.Crate, error)
	// StoredVersions lists at most limit live versions of a crate, the newest publish first.
	StoredVersions(ctx context.Context, repoID int64, canonical string, limit int) ([]string, error)
	// RecordPublished records package.published of a publish in tx.
	RecordPublished(ctx context.Context, tx formats.Tx, p rows.Published) error
}

// portOf asserts the data port a hook or a handler was handed.
func portOf(data any) (Store, error) {
	if st, ok := data.(Store); ok && st != nil {
		return st, nil
	}
	return nil, errs.E(errs.Internal, errs.CodeInternal, "cargo: the data port is not bound")
}

// hostPort is the data port of the host a handler or the view runs on.
func hostPort(h formats.DataPorts) (Store, error) {
	if h == nil {
		return portOf(nil)
	}
	return portOf(h.FormatData(ID))
}
