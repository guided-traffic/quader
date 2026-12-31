package pypi

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pypi/rows"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// Store is the format's data port (Q-ARCH-193): the table pypi_files, implemented by internal/formatdata/pypi and bound by the
// composition root. The hooks write through it in the item's transaction; the upload and the package view read through it. Where a
// method takes a transaction, a nil one reads in a transaction of its own.
type Store interface {
	// File reads the row of a file name in any state; found is false for a name the repository never took.
	File(ctx context.Context, tx formats.Tx, repoID int64, project, filename string) (f rows.File, found bool, err error)
	// PutFile records a stored file as live in tx.
	PutFile(ctx context.Context, tx formats.Tx, f rows.File) error
	// SetCompanions names in tx the companions of f that are set (f.CoreMetadata, f.Provenance) at the live row of f's name and bytes; named
	// is false when there is no such row or it names another companion, which stays (Q-STOR-862).
	SetCompanions(ctx context.Context, tx formats.Tx, f rows.File) (named bool, err error)
	// RemoveFile moves a file's row to state (rows.StateTrashed or rows.StateDeleted) in tx and returns its version; found is false for a
	// name without a row that is not a tombstone already.
	RemoveFile(ctx context.Context, tx formats.Tx, repoID int64, project, filename, state string) (version string, found bool, err error)
	// RestoreFile brings a file's row back from the trash in tx and returns its version; found is false for a row not in the trash.
	RestoreFile(ctx context.Context, tx formats.Tx, repoID int64, project, filename string) (version string, found bool, err error)
	// LiveFiles counts the live files of a version.
	LiveFiles(ctx context.Context, tx formats.Tx, repoID int64, project, version string) (int, error)
	// StoredVersions lists at most limit versions of a project that have a live file, the newest upload first.
	StoredVersions(ctx context.Context, repoID int64, project string, limit int) ([]string, error)
	// RecordPublished records package.published of an upload in tx.
	RecordPublished(ctx context.Context, tx formats.Tx, p rows.Published) error
	// ProjectFiles lists the live files of a project with their upload time, by file name (R-PYPI-006).
	ProjectFiles(ctx context.Context, tx formats.Tx, repoID int64, project string) ([]rows.File, error)
	// HeldItems says which of the paths hold a live file of the repository: the companions a copy of a version takes along with its
	// files (R-PYPI-012, Q-PYPI-58); a remote holds a wheel's core metadata only once it fetched it.
	HeldItems(ctx context.Context, repoID int64, paths []string) (map[string]bool, error)
	// LiveFilesOfRepo lists every live file of a repository by project and file name (the project list, R-PYPI-006).
	LiveFilesOfRepo(ctx context.Context, repoID int64) ([]rows.LiveFile, error)
	// Yanks reads the yanks of versions by their rows: the reason of each yanked one, "" for none; a version that is not yanked is
	// absent (R-PYPI-012).
	Yanks(ctx context.Context, versionIDs []int64) (map[int64]string, error)
	// SetYank yanks, changes the reason of or unyanks a version in tx and records package.metadata_changed with the change yank or
	// unyank; changed is false, and nothing is recorded, when the version holds that yank already.
	SetYank(ctx context.Context, tx formats.Tx, c rows.YankChange) (changed bool, err error)
	// SetRemoteYanks writes the upstream's yank of a remote's versions in tx (R-PYPI-013, Q-PYPI-63): each version of yanked takes its
	// reason, each of unyanked loses its yank. It records nothing, as the remote shows its upstream's state; changed says that a row
	// changed.
	SetRemoteYanks(ctx context.Context, tx formats.Tx, yanked map[int64]string, unyanked []int64) (changed bool, err error)
	// EnqueueSignatureFetchAgain queues in tx the background fetch of a remote file's provenance (R-PYPI-029, signatures.md R-SIG-026):
	// the target is the provenance's path, the subject the file's digest; an earlier fetch of the target is forgotten, since the file
	// was stored anew. A replica without the fetch queue queues nothing.
	EnqueueSignatureFetchAgain(ctx context.Context, tx formats.Tx, repoID int64, target string, subject [32]byte) error

	// A copy out of a remote (R-PYPI-012, Q-PYPI-61, Q-PYPI-62).

	// StoredPage reads the project page a remote stores at path, outside every transaction, verified against its digest; found is false for
	// a page that is not stored or is larger than limit, and on a replica without the blob store. sum is what PageDigest answers for it.
	StoredPage(ctx context.Context, repoID int64, path string, limit int64) (doc []byte, sum [32]byte, found bool, err error)
	// PageDigest is the digest of the project page a remote stores at path, in tx: zero when it is not stored.
	PageDigest(ctx context.Context, tx formats.Tx, repoID int64, path string) ([32]byte, error)
	// HoldPageDigest is PageDigest for a file's fill: the page's row stays held until tx ends, against the page's next fill. It is called
	// before the project's row is locked (architecture.md Q-ARCH-150140); a copy, which holds its target's by then, takes PageDigest.
	HoldPageDigest(ctx context.Context, tx formats.Tx, repoID int64, path string) ([32]byte, error)
	// StoredPageState says whether the project page a remote stores at path is current, on the database clock, and when the upstream
	// last validated it (Q-PYPI-64); a page that is not stored is the zero state.
	StoredPageState(ctx context.Context, repoID int64, path string) (rows.PageState, error)
	// BackgroundUpstream is a remote's upstream for background requests (Host.BackgroundUpstream, Q-REPO-272): its egress rules, its
	// offline switch and its background share apply. A replica that asks no upstream answers an error.
	BackgroundUpstream(ctx context.Context, repoID int64) (discover.Upstream, error)

	// The facts of a version (R-PYPI-021, R-PYPI-023).

	// PutVersionFacts writes the runtime and the dependencies a version declares (package_runtimes, package_dependencies) in tx, read
	// from its first file's Requires-Python and Requires-Dist as its attributes keep them.
	PutVersionFacts(ctx context.Context, tx formats.Tx, versionID int64, requiresPython string, requiresDist []string) error
	// VersionAttributes reads the attributes of the given versions (their row ids) as OnCommit recorded them; a version without a row is
	// absent.
	VersionAttributes(ctx context.Context, versionIDs []int64) (map[int64][]byte, error)
	// CoreMetadata reads the core metadata of a version from a stored file, for its page: a live wheel's companion, else the PKG-INFO of
	// a live source distribution. found is false for a version without such a file, a replica without the blob store, and a file that
	// cannot be read.
	CoreMetadata(ctx context.Context, versionID int64) (raw []byte, found bool, err error)
	// VersionFiles says what the live files of the given versions are, without reading one: whether a version's page has a README to show
	// (a file CoreMetadata reads) and what an install of it runs (R-UI-221). A version without a live file is absent.
	VersionFiles(ctx context.Context, versionIDs []int64) (map[int64]rows.VersionFiles, error)
}

// portOf asserts the data port a hook or a handler was handed.
func portOf(data any) (Store, error) {
	if st, ok := data.(Store); ok && st != nil {
		return st, nil
	}
	return nil, errs.E(errs.Internal, errs.CodeInternal, "pypi: the data port is not bound")
}

// hostPort is the data port of the host a handler or the view runs on.
func hostPort(h formats.DataPorts) (Store, error) {
	if h == nil {
		return portOf(nil)
	}
	return portOf(h.FormatData(ID))
}
