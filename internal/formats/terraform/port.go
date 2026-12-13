package terraform

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
)

// Store is the format's data port (Q-ARCH-193): the side tables tf_versions, tf_files, tf_tombstones, tf_signing_keys and
// tf_signatures, implemented by internal/formatdata/terraform and bound by the composition root. The hooks write through it in the
// item's transaction; the publish and the package view read through it.
type Store interface {
	// PutVersion writes the row of a version and of its files in tx.
	PutVersion(ctx context.Context, tx formats.Tx, v rows.Version) error
	// RemoveVersion records the number of a removed version as deleted in tx (R-TF-003, R-TF-011): t names the version, its kind, the
	// digest of its lead file and the principal; an existing tombstone stays as it is. With purge it deletes the version's row as well,
	// which a version in the trash keeps for its restore.
	RemoveVersion(ctx context.Context, tx formats.Tx, repoID int64, t rows.Tombstone, purge bool) error
	// Tombstoned reports whether the number of a version was deleted; tx may be nil for a read of its own.
	Tombstoned(ctx context.Context, tx formats.Tx, repoID int64, name, ver string) (bool, error)
	// ClearTombstone deletes the tombstone of a version in tx: a restore from the trash brings the version back (R-TF-011).
	ClearTombstone(ctx context.Context, tx formats.Tx, repoID int64, name, ver string) error
	// ViewRows reads the rows of the versions the keys name, each with the key's generic version id and whether it has a README; with
	// readme, the README's text as well (R-TF-022). A key without a row is absent.
	ViewRows(ctx context.Context, keys []rows.VersionKey, readme bool) ([]rows.ViewRow, error)
	// Stored lists at most limit versions of a package a repository serves, newest first by the time they were published.
	Stored(ctx context.Context, repoID int64, name string, limit int) ([]string, error)
	// PutDocSet writes the documentation set of a provider version in tx (R-TF-023), replacing one it holds; the version's row must
	// exist. The publish writes the set of its archive, a remote's fill the set of its upstream registry (R-TF-024).
	PutDocSet(ctx context.Context, tx formats.Tx, repoID int64, name, ver string, set rows.DocSet) error

	// Sign makes the binary detached signatures of data (a rendered SHA256SUMS) with the keys that sign (R-TF-008, R-TF-021): the
	// primary key's first, then the next key's while a rotation runs. The private keys are opened for this call alone and never leave
	// the data port.
	Sign(ctx context.Context, repoID int64, data []byte) ([]rows.Signature, error)
	// PutSignatures stores, in the publish's transaction, the signatures of a version beyond the first, the one the publish stores as
	// its file (Q-TF-56). The keys that sign must still be those that made sigs; else it answers 409 and the publish is sent again.
	PutSignatures(ctx context.Context, tx formats.Tx, repoID int64, name, ver string, sigs []rows.Signature) error
	// ServedKey is the key a version's download answer names (Q-TF-55): the primary key when it has signed the version, else the key
	// that signed the version at its publish (signedBy). found is false when neither is stored.
	ServedKey(ctx context.Context, repoID int64, name, ver, signedBy string) (key rows.ServedKey, found bool, err error)
	// StoredSignature is the stored signature of a version's SHA256SUMS by the key with the 64-bit ID, while the version is served.
	StoredSignature(ctx context.Context, repoID int64, name, ver, keyID string) (sig []byte, found bool, err error)
	// Keys are the repository's keys without their private part, the primary first.
	Keys(ctx context.Context, repoID int64) ([]rows.SigningKey, error)
	// RecordPublished records package.published of a publish in tx (R-TF-004, R-TF-006).
	RecordPublished(ctx context.Context, tx formats.Tx, p rows.Published) error
	// QueueReindex queues the reindex of a repository in tx (R-TF-011), whose run adds the signatures of the keys that sign now to a
	// version that lacks them (R-TF-021): a reindex that waits takes the change with it, one that runs gets one queued behind it.
	QueueReindex(ctx context.Context, tx formats.Tx, repoID int64) error

	RemoteStore
}

// portOf asserts the data port a hook or a handler was handed.
func portOf(data any) (Store, error) {
	if p, ok := data.(Store); ok && p != nil {
		return p, nil
	}
	return nil, errs.E(errs.Internal, errs.CodeInternal, "terraform: the data port is not bound")
}

// hostPort is the data port of the host a handler runs on.
func hostPort(h formats.DataPorts) (Store, error) {
	if h == nil {
		return portOf(nil)
	}
	return portOf(h.FormatData(ID))
}
