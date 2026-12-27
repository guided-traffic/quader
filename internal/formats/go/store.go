package gomod

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/go/rows"
)

// Store is the format's data port (Q-ARCH-193): the tables gomod_versions, gomod_sumdb_records and gomod_sumdb_heads, implemented by internal/formatdata/go and bound by the
// composition root. The hooks write through it in the item's transaction; the publish and the package view read through it. Where a
// method takes a transaction, a nil one reads in a transaction of its own.
type Store interface {
	// Version reads the row of a module version in any state; found is false for a version the repository never took.
	Version(ctx context.Context, tx formats.Tx, repoID int64, module, version string) (v rows.Version, found bool, err error)
	// LockFolded takes, in tx, the lock of a module path's case fold in the repository, held until tx ends: every commit of a path of
	// the same fold waits on it in turn, so that the check of the case confusion after it runs alone among them (Q-GO-2).
	LockFolded(ctx context.Context, tx formats.Tx, repoID int64, folded string) error
	// Confused returns a module path of the repository with a live version that differs from module only by case (Q-GO-2); found is
	// false for none.
	Confused(ctx context.Context, tx formats.Tx, repoID int64, module, folded string) (held string, found bool, err error)
	// PutVersion records a stored version as live in tx; a tombstone of the version becomes live with the new row's facts.
	PutVersion(ctx context.Context, tx formats.Tx, v rows.Version) error
	// CopyVersion records in tx, under the repository toRepoID, the live row of a version the repository fromRepoID holds, its two h1:
	// hashes, facts and README (R-GO-009, Q-GO-40): a copy's row; a tombstone of the version in the target becomes live with it. The
	// source's verified record of the checksum database goes along where it is of these hashes (Q-GO-42, Q-GO-23371). found is false when
	// the source holds no live row of the version, and then nothing is written.
	CopyVersion(ctx context.Context, tx formats.Tx, fromRepoID, toRepoID int64, module, version string) (found bool, err error)
	// CopySumRecord copies in tx the source's verified record alone, for a version the target holds already (Q-GO-16941), over the record the
	// target has; a record of other hashes than the target's version, and a source without a verified one, write nothing (Q-GO-23371).
	CopySumRecord(ctx context.Context, tx formats.Tx, fromRepoID, toRepoID int64, module, version string) error
	// RemoveVersion moves a version's row in tx to state, rows.StateTrashed or rows.StateDeleted (R-GO-009): a tombstone keeps the
	// version's hashes, and a row that is one already stays one. found is false for a version without a row or one deleted before.
	RemoveVersion(ctx context.Context, tx formats.Tx, repoID int64, module, version, state string) (found bool, err error)
	// RestoreVersion brings a version's row back from the trash in tx; found is false for a row that is not in the trash.
	RestoreVersion(ctx context.Context, tx formats.Tx, repoID int64, module, version string) (found bool, err error)
	// StoredVersions lists at most limit live versions of a module, the newest publish first.
	StoredVersions(ctx context.Context, repoID int64, module string, limit int) ([]string, error)
	// RecordPublished records package.published of a publish in tx.
	RecordPublished(ctx context.Context, tx formats.Tx, p rows.Published) error
	// Facts are the screens' and the dependencies' reads and writes (view.go).
	Facts
	// SumDB is what a remote's check against its checksum database reads and writes (sumdb.go, verify.go).
	SumDB
}

// SumDB is the part of the data port the check against a checksum database keeps (R-GO-012): the record of each version a remote
// looked up or stored unchecked, the newest verified tree head of each database, and the replica's cache of the databases' tiles.
type SumDB interface {
	// SumRecord reads what a repository recorded of a version against its database, with when, in tx when there is one; found is false
	// for none.
	SumRecord(ctx context.Context, tx formats.Tx, repoID int64, module, version string) (r rows.SumRecord, found bool, err error)
	// SumServed reads, in one statement, what decides whether the repository serves a stored file of a version (servecheck.go): its
	// settings, the version's record and the h1: hash of its stored zip. A repository that does not exist is errs.NotFound.
	SumServed(ctx context.Context, repoID int64, module, version string) (rows.SumServed, error)
	// PutSumRecord records what a lookup answered of a version, in tx when there is one: it replaces the version's record (Q-GO-45).
	PutSumRecord(ctx context.Context, tx formats.Tx, repoID int64, module, version string, r rows.SumRecord) error
	// AddSumRecord records a version's state where it has no record, in tx when there is one: a fill's notChecked, which leaves a
	// lookup's record of the same fill standing.
	AddSumRecord(ctx context.Context, tx formats.Tx, repoID int64, module, version string, r rows.SumRecord) error
	// HoldsUnverified reports whether the repository holds a live version of module that no verified record of database, by its
	// identity (Q-GO-23370), proves with the version's own hashes: one that keeps the module private to a virtual's relay (R-GO-014, Q-GO-42).
	HoldsUnverified(ctx context.Context, repoID int64, module, database string) (bool, error)
	// SumHead reads the newest verified tree head (a signed note) of the database of the verifier key; empty for none.
	SumHead(ctx context.Context, key string) ([]byte, error)
	// SwapSumHead replaces the database's tree head old by next, an empty old meaning none; ok is false when the stored head is not
	// old, which the caller reads again (compare and swap, x/mod's WriteConfig).
	SwapSumHead(ctx context.Context, key string, old, next []byte) (ok bool, err error)
	// SumTiles is the replica's cache of the databases' tiles, bounded in bytes.
	SumTiles() rows.TileCache
}

// portOf asserts the data port a hook or a handler was handed.
func portOf(data any) (Store, error) {
	if st, ok := data.(Store); ok && st != nil {
		return st, nil
	}
	return nil, errs.E(errs.Internal, errs.CodeInternal, "go: the data port is not bound")
}

// hostPort is the data port of the host a handler or the view runs on.
func hostPort(h formats.DataPorts) (Store, error) {
	if h == nil {
		return portOf(nil)
	}
	return portOf(h.FormatData(ID))
}
