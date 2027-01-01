package conda

import (
	"context"
	"io"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
	"github.com/guided-traffic/quader/internal/formats/scripttext"
)

// Store is the format's data port (Q-ARCH-193): the tables conda_records, conda_shards, conda_index_revisions and conda_builds,
// implemented by internal/formatdata/conda and bound by the composition root. The hooks write through it in the item's transaction; the publish and
// the indexes read through it. Where a method takes a transaction, a nil one reads in a transaction of its own.
type Store interface {
	// Record reads the record of a file in any state; found is false for a path that holds no package file.
	Record(ctx context.Context, tx formats.Tx, repoID int64, subdir, file string) (r rows.Record, found bool, err error)
	// PutRecord records a stored package file as live in tx.
	PutRecord(ctx context.Context, tx formats.Tx, r rows.Record) error
	// CopyRecords records in tx the files a copy linked into the repository to as the live records of the repository from describe them, their
	// facts included, in the order the source stored them; missing are those from has no live record of with the path and the bytes.
	CopyRecords(ctx context.Context, tx formats.Tx, from, to int64, files []rows.Copied) (missing []rows.Copied, err error)
	// CopiedRecords reads in tx the stored records of items of a repository, by item, with one statement; an item without one is absent.
	CopiedRecords(ctx context.Context, tx formats.Tx, repoID int64, items []int64) (map[int64][]byte, error)
	// TrashRecord marks the record of an item whose file went to the trash in tx; RestoreRecord makes it live again. Each returns the
	// record it changed; found is false for an item without one.
	TrashRecord(ctx context.Context, tx formats.Tx, repoID, itemID int64) (r rows.Record, found bool, err error)
	RestoreRecord(ctx context.Context, tx formats.Tx, repoID, itemID int64) (r rows.Record, found bool, err error)
	// RemoveRecords drops the records of items whose files were removed for good in tx. In PostgreSQL the item's foreign key has taken
	// them already; the call states it for every store.
	RemoveRecords(ctx context.Context, tx formats.Tx, repoID int64, itemIDs []int64) error
	// Files counts the records of a package version in the repository, live and in the trash, in tx: a version goes with its last
	// file (R-CONDA-011).
	Files(ctx context.Context, tx formats.Tx, repoID int64, name, version string) (live, trashed int, err error)
	// NameRecords reads the live records of a name in a subdir in tx: what the name's shard lists (R-CONDA-010).
	NameRecords(ctx context.Context, tx formats.Tx, repoID int64, subdir, name string) ([]rows.Record, error)
	// NameSize counts the live records of a name in a subdir and their bytes: what a commit of the name is charged for before it starts,
	// and a copy in its transaction.
	NameSize(ctx context.Context, tx formats.Tx, repoID int64, subdir, name string) (files, bytes int64, err error)
	// RaiseRevision raises the repository's index revision in tx and returns it, its time read under the row's lock (R-CONDA-010). The
	// row it writes is the one every commit of the repository waits on in turn, so it is taken after every package row of tx, and
	// whatever runs after it in tx runs alone among the repository's commits.
	RaiseRevision(ctx context.Context, tx formats.Tx, repoID int64) (rows.Revision, error)
	// BeforeRevision registers fn at the stage of tx's pre-commit step in which a transaction takes the rows every commit of a repository
	// takes (meta.StageRepositoryRows): after every hook's work, so after every package row of tx (R-CONDA-010).
	BeforeRevision(tx formats.Tx, fn func(ctx context.Context, tx formats.Tx) error)
	// Revision reads the repository's index revision with one indexed query; the zero Revision for a repository that never stored a
	// file.
	Revision(ctx context.Context, repoID int64) (rows.Revision, error)
	// PutShard makes s the current shard of its name in tx, written at the time at: the name's current shard before it is replaced as
	// of at (kept seven days by its hash, Q-CONDA-36); a shard of the same bytes the subdir held before becomes current again. DropShard
	// replaces the name's current shard by none, for a name without a live file in the subdir.
	PutShard(ctx context.Context, tx formats.Tx, s rows.Shard, at time.Time) error
	DropShard(ctx context.Context, tx formats.Tx, repoID int64, subdir, name string, at time.Time) error
	// PruneShards removes in tx the repository's shards replaced before the time given, and reports how many it removed.
	PruneShards(ctx context.Context, tx formats.Tx, repoID int64, before time.Time) (int64, error)
	// Shard reads a shard of a subdir by its hash: the current one, or one replaced at or after since. found is false for none.
	Shard(ctx context.Context, repoID int64, subdir string, sum [32]byte, since time.Time) (s rows.Shard, found bool, err error)
	// ShardIndex reads the current shards of a subdir with the revision they were read at, in one snapshot: begin with the revision
	// (the zero Revision for a repository that never stored a file), then entry for each name, by name.
	ShardIndex(ctx context.Context, repoID int64, subdir string, begin func(rows.Revision) error, entry func(rows.ShardEntry) error) error
	// ListingPage reads the next live files of a subdir after the file afterFile of the name afterName ("" and "" for the first), by name
	// and file name, at most limit: what the caller's filter decides. Two pages are two snapshots.
	ListingPage(ctx context.Context, repoID int64, subdir, afterName, afterFile string, limit int) (rows.ListingPage, error)
	// ClassicPage reads the next live records of a section of a subdir after the file name after, "" for the first, by file name: the
	// .conda files when conda, else the .tar.bz2 ones. A page is bounded in records and bytes, and no connection is held once it is
	// returned, so an index is written to a client between its pages (R-CONDA-007).
	ClassicPage(ctx context.Context, repoID int64, subdir string, conda bool, after string) (rows.ClassicPage, error)
	// StoredVersions lists at most limit versions of a package that hold a live file, the newest publish first.
	StoredVersions(ctx context.Context, repoID int64, name string, limit int) ([]string, error)
	// PutVersionFacts writes in tx the rows of what a package version declares, read from the live records of its name and version in
	// the repository: the packages its files depend on and the Python they need (R-CONDA-023, internal/formatdata/conda facts.go).
	PutVersionFacts(ctx context.Context, tx formats.Tx, versionID, repoID int64, name, version string) error
	// VersionFacts reads in tx the facts of the file stored last among the live files of a name and version that have any
	// (rows.Record.Facts, Q-CONDA-52490); nil for none.
	VersionFacts(ctx context.Context, tx formats.Tx, repoID int64, name, version string) ([]byte, error)
	// VersionAttributes reads the attributes of package versions by their ids: the facts the hooks keep of its files (R-CONDA-022).
	VersionAttributes(ctx context.Context, versionIDs []int64) (map[int64][]byte, error)
	// ViewFiles reads the live files of package versions for a version's page (R-CONDA-022): by version, subdir and file name, each
	// with its stored record, when it was stored and whether it is unverified (Q-CONDA-41).
	ViewFiles(ctx context.Context, versionIDs []int64) ([]rows.ViewFile, error)
	// ScriptNames are the names of the link scripts over the files of each version, each once, for a version whose every live file is read;
	// any other version is absent (R-CONDA-11570).
	ScriptNames(ctx context.Context, versionIDs []int64) (map[int64][]string, error)
	// LinkScripts reads in tx what is known of the link scripts of a live file: the state of their reading and the scripts.
	LinkScripts(ctx context.Context, tx formats.Tx, itemID int64) (state string, list []scripttext.Script, err error)
	// QueueLinkScripts queues in tx the job that reads the texts of the link scripts of the package's files in the repository.
	QueueLinkScripts(ctx context.Context, tx formats.Tx, repoID int64, name string) error
	// ViewFind returns at most limit versions of the repositories (qualified names) whose summary holds the text in any case (R-API-062).
	ViewFind(ctx context.Context, repos []string, text string, limit int) ([]int64, error)
	// RecordPublished records package.published of a publish in tx.
	RecordPublished(ctx context.Context, tx formats.Tx, p rows.Published) error
	// RemoteIndexes lists the shard indexes and classic indexes a remote stores, by path; OpenDocument reads one of them as it is stored
	// (R-CONDA-016, the shadowing check).
	RemoteIndexes(ctx context.Context, repoID int64) ([]rows.StoredDocument, error)
	OpenDocument(ctx context.Context, d rows.StoredDocument) (io.ReadCloser, error)

	// The built classic index (R-CONDA-018, build.go) and the reindex (R-REPO-016).

	// Build reads the build of a subdir; found is false for a subdir never built. Its Doc is read with OpenDocument. BuildSubdirs lists
	// the subdirs a repository has a build of, built or failed.
	Build(ctx context.Context, repoID int64, subdir string) (b rows.Build, found bool, err error)
	BuildSubdirs(ctx context.Context, repoID int64) ([]string, error)
	// PutBuild stores what write writes as the build of b's subdir with b's fingerprint and members; the build it replaces is released.
	PutBuild(ctx context.Context, b rows.Build, write func(io.Writer) error) error
	// FailBuild records that the build of a subdir failed for the state the fingerprint names; a build stored before stays.
	FailBuild(ctx context.Context, repoID int64, subdir, fingerprint, reason string) error
	// RequestBuild asks for the build of a subdir (the job conda-index), after the delay that keeps conda.virtual_index_interval since
	// the subdir's last build.
	RequestBuild(ctx context.Context, repoID int64, subdir string) error
	// ClaimsFingerprint names the claims of every Conda repository: a change of one changes which member a name is taken from.
	ClaimsFingerprint(ctx context.Context) (string, error)
	// IndexedNames lists every name a local repository's live records or current shards list, by subdir and name: what its reindex
	// writes the shard of again. Update runs fn in a transaction of its own.
	IndexedNames(ctx context.Context, repoID int64) ([]rows.IndexedName, error)
	Update(ctx context.Context, fn func(tx formats.Tx) error) error
}

// portOf asserts the data port a hook or a handler was handed.
func portOf(data any) (Store, error) {
	if st, ok := data.(Store); ok && st != nil {
		return st, nil
	}
	return nil, errs.E(errs.Internal, errs.CodeInternal, "conda: the data port is not bound")
}

// hostPort is the data port of the host a handler or the view runs on.
func hostPort(h formats.DataPorts) (Store, error) {
	if h == nil {
		return portOf(nil)
	}
	return portOf(h.FormatData(ID))
}
