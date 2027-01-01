package terraform

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
)

// RemoteStore is the part of the data port a remote repository uses (R-TF-016): the rows of tf_versions and tf_files record a version
// of the upstream once its check passed, and its files once they are stored, so that the version stays served after the upstream
// dropped it (held versions) and the package screens show it as a local version.
type RemoteStore interface {
	// RecordVerified writes the row of a version whose check passed, in a transaction of its own, before its first file is fetched: its
	// kind, a provider's protocols and the key that signed its SHA256SUMS ("" for an upstream that returned no keys). A row that exists
	// takes the key of this check, and stays as it is otherwise (Q-TF-14790).
	RecordVerified(ctx context.Context, v rows.Version) error
	// KeysStored has the signatures the remote attaches below folder, a provider version's with its last slash, that the keys of a
	// download answer may decide checked again, in the transaction of the fill that stores the answer (signatures.md R-SIG-006).
	KeysStored(ctx context.Context, tx formats.Tx, repoID int64, folder string) error
	// PutRemoteFile writes the row of a stored file of a checked version in tx; found is false when the version has no row, which
	// refuses the file.
	PutRemoteFile(ctx context.Context, tx formats.Tx, repoID int64, name, ver string, f rows.File) (found bool, err error)
	// Held reads the versions of a package a remote holds: those with a row and a live file, newest first, each with its live files.
	Held(ctx context.Context, repoID int64, name string) ([]rows.Version, error)
	// RemoteSums reads the SHA256SUMS a remote stores at sumsPath for a provider version it checked: its blob, the subject of the
	// upstream's signature, and the key that verified the version; found is false for a version without a row or a SHA256SUMS that is
	// no longer stored.
	RemoteSums(ctx context.Context, repoID int64, name, ver, sumsPath string) (rows.RemoteSums, bool, error)
	// StoredDocument reads the document a remote stores at path, verified against its digest: a module version's download answer, whose
	// subdirectory names the module's root in the stored archive (Q-TF-89). found is false when none is stored or it is larger than
	// limit bytes.
	StoredDocument(ctx context.Context, repoID int64, path string, limit int64) (doc []byte, found bool, err error)
	// HoldLocation keeps the location of a module version, its credential included, in the replica's memory until ctx ends, at most a
	// minute and never stored: a fill without a client's archive request has no other place for it (Q-TF-108). It reports false, and keeps
	// nothing, when the replica holds as many as it may.
	HoldLocation(ctx context.Context, repoID int64, name, ver, location string) bool
	// HeldLocation is the location HoldLocation keeps of a module version.
	HeldLocation(repoID int64, name, ver string) (location string, ok bool)
	// ModuleSubdirectory reads the subdirectory a remote's fill recorded on a module archive, the item itemID
	// (rows.PropertySubdirectory, Q-TF-99): "" for the repository's root. found is false when the archive carries none.
	ModuleSubdirectory(ctx context.Context, itemID int64) (dir string, found bool, err error)
	// QueueProviderDocs queues in tx the fetch of a provider version's documentation from the upstream (R-TF-024), unless the version
	// holds a complete set; a set fetched in part is fetched on.
	QueueProviderDocs(ctx context.Context, tx formats.Tx, repoID int64, name, ver string) error
}
