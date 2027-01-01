package ansible

import (
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
)

// Store is the data port of the Ansible Galaxy format (Q-ARCH-193): everything the format needs of its own tables
// (internal/meta/postgres/migrations: 00068_ansible_collections.sql and 00069_ansible_import_tasks.sql, and the migration of
// ansible_upstream_versions that the remote class adds), behind an interface the format declares and internal/formatdata/ansible
// implements. The format runs no SQL (R-ARCH-008); the composition root binds the implementation per format ID and refuses to start
// without it ([Format.Descriptor] names the type).
//
// The port is three groups, each implemented in files of the package that builds it: LocalStore by the local class
// (internal/formatdata/ansible/local_store.go), RemoteStore by the remote class (remote_store.go) and DocsStore by the documentation
// of collections (docs_store.go, R-ANS-033). The values that cross it are those of internal/formats/ansible/rows. The groups are
// frozen with this file: a change after it goes through the architecture
// reviewer, because several packages build against them at once.
//
// The reindex job's enqueue (the endpoint POST .../reindex, R-REPO-016) is the optional interface api/v1.Reindexer of the same value,
// not a method of this port; the step of the job itself is [LocalStore.RebuildRows].
type Store interface {
	LocalStore
	RemoteStore
	DocsStore
	RoleStore
	DeprecationStore
	CopyStore
}

// CopyStore is the part of the data port a copy into a local repository writes beside the version row and the documentation
// (R-ANS-012, Q-ANS-157), in the copy's transaction.
type CopyStore interface {
	// CopySignatures writes the signatures of a copied version on the target's row, which the copy wrote before: the posted signatures
	// of the source's row (signatures.md R-SIG-031), and the signatures a remote source's version document names for the archive, as
	// posted for the target's archive (Q-ANS-160). A signature of a key the target's row holds already stays.
	CopySignatures(ctx context.Context, tx formats.Tx, in rows.SignatureCopy) error
	// QueueReindex queues the repository's reindex (the job ansible-reindex, coalescing on the key of R-REPO-016), which generates the
	// documentation of every version that has none from its archive; the request generates the copied version's itself, within its
	// bound, once tx committed (Q-ANS-166).
	QueueReindex(ctx context.Context, tx formats.Tx, repoID int64, name, version, by string) error
}

// DeprecationStore keeps the deprecation of a collection (R-ANS-060, the table ansible_collection_deprecations of migration
// 00137_ansible_collection_deprecations): a local repository's, set through the management operation, and a remote's, its upstream's
// flag.
type DeprecationStore interface {
	// CollectionDeprecation reads, in tx, the deprecation of a collection; found is false when it is not deprecated.
	CollectionDeprecation(ctx context.Context, tx formats.Tx, repoID int64, name string) (rows.CollectionDeprecation, bool, error)
	// SetCollectionDeprecation deprecates a local collection with the message d holds, changes the message, or clears the deprecation
	// (d nil), and records package.metadata_changed with the change deprecate or undeprecate. It reports whether anything changed: a
	// collection in that state already changes nothing and records nothing. The caller raises the package revision in the same
	// transaction.
	SetCollectionDeprecation(ctx context.Context, tx formats.Tx, repoID int64, name string, d *rows.CollectionDeprecation, a rows.Audit) (changed bool, err error)
	// SetUpstreamDeprecated records the flag of a remote's collection document, in the transaction of the document's fill or in one of its
	// own for a nil tx (the job ansible-remote-describe): a row for a deprecated collection, none for one that is not. It records no event:
	// the remote shows its upstream's state.
	SetUpstreamDeprecated(ctx context.Context, tx formats.Tx, repoID int64, name string, deprecated bool) error
	// QueueDescribe queues, in the transaction of a remote's fill of a collection archive, the job ansible-remote-describe of the
	// collection: it reads the collection document through the remote and records its flag (R-ANS-060). The job coalesces per repository
	// and collection.
	QueueDescribe(ctx context.Context, tx formats.Tx, repoID int64, name string) error
}

// LocalStore is the part of the data port the local class writes and reads (R-ANS-008 to R-ANS-012).
type LocalStore interface {
	// PutVersion records a stored version in the transaction that writes its item (OnCommit): the row of ansible_collection_versions
	// and the event package.published, without a journal entry (the item store journals the archive, Q-ANS-172). A row of the same
	// name and version is replaced. The revision of the collection is raised by the caller, through the package writer.
	PutVersion(ctx context.Context, tx formats.Tx, v rows.VersionRow, a rows.Audit, p rows.PublishInfo) error
	// RemoveVersion deletes the row of a version in the transaction of the removal of its item, if it is still there, and with
	// tombstone true leaves the tombstone (name, version, sha256 of the archive that went) and writes the journaled event
	// ansible.version.deleted in the same transaction.
	RemoveVersion(ctx context.Context, tx formats.Tx, repoID int64, name, version string, sha256 []byte, tombstone bool, a rows.Audit) error
	// RestoreVersion brings a version back in the transaction that restores its archive from the trash (R-ANS-012, storage.md
	// R-STOR-023): the repository's narrowed reindex is queued, which writes the version's row and documentation from the archive again
	// (the removal deleted them, Q-STOR-756), also when an administrator cleared the tombstone before; the request writes them itself,
	// within its bound, once tx committed (Q-ANS-166). The tombstone of the number goes when it holds the digest of the restored archive,
	// with the journaled event ansible.tombstone.cleared (Q-ANS-172); cleared reports whether it went.
	RestoreVersion(ctx context.Context, tx formats.Tx, repoID int64, name, version string, sha256 []byte, a rows.Audit) (cleared bool, err error)
	// Version reads the row of a version; found is false when there is none.
	Version(ctx context.Context, repoID int64, name, version string) (rows.VersionRow, bool, error)
	// Versions lists the versions of a collection newest first by precedence (the sort key descending) with the count of all of them.
	Versions(ctx context.Context, repoID int64, name string, limit, offset int) (list []rows.VersionRow, total int, err error)
	// Collection reads what the collection document shows; found is false for a name without versions.
	Collection(ctx context.Context, repoID int64, name string) (rows.CollectionSummary, bool, error)
	// Tombstoned reads the digest of the deleted version of the name; ok is false when the number is free.
	Tombstoned(ctx context.Context, repoID int64, name, version string) (sha256 []byte, ok bool, err error)
	// ClearTombstone deletes a tombstone and writes ansible.tombstone.cleared, journaled, in one transaction; found is false when
	// the number has none.
	ClearTombstone(ctx context.Context, repoID int64, name, version string, a rows.Audit) (found bool, err error)
	// Tombstones lists the tombstones of a repository in name and version order after the cursor (the name and version of the
	// last one seen, "" for the first page).
	Tombstones(ctx context.Context, repoID int64, after string, limit int) ([]rows.Tombstone, error)
	// CreateTask records an import task, in the publish transaction (tx) or alone (nil) for a failed task, which also writes the
	// event ansible.import_task.failed.
	CreateTask(ctx context.Context, tx formats.Tx, t rows.Task, a rows.Audit) error
	// Task reads a task of the repository; found is false for an unknown id.
	Task(ctx context.Context, repoID int64, id string) (rows.Task, bool, error)
	// Tasks lists the tasks of a repository newest first, optionally of one state, collection and version, after the cursor (the id of the last one seen).
	Tasks(ctx context.Context, repoID int64, f rows.TaskFilter, after string, limit int) ([]rows.Task, error)
	// RebuildRows is one step of the job ansible-reindex (R-ANS-012): it reads the archive of every stored item after the checkpoint
	// through reader, rewrites the version rows from it and creates the rows of archives that have none. It returns the checkpoint to
	// continue from, and done true after the last package name. It never changes stored bytes.
	RebuildRows(ctx context.Context, repoID int64, reader rows.ArchiveReader, checkpoint string) (next string, done bool, err error)
}

// ViewStore is the part of the data port the package screens read (R-ANS-026, R-EP-016): the statements are in
// internal/formatdata/ansible/view_store.go. It is a separate interface because the contract's DataPort ([Store]) is the port of the
// protocol and the writes; the same bound value implements both.
type ViewStore interface {
	// ViewSummaries reads the description and the tags of the given generic versions; a version without a row is absent.
	ViewSummaries(ctx context.Context, ids []int64) ([]rows.ViewSummary, error)
	// ViewDetails reads the stored metadata of the given generic versions and, with readme, the text of their README.
	ViewDetails(ctx context.Context, ids []int64, readme bool) ([]rows.ViewDetail, error)
	// ViewFind returns at most limit generic versions of the repositories (by key) with their rank: with query (a to_tsquery text of
	// prefix words, textfold.PrefixQuery), those whose namespace, name, tags or description hold every word, ranked by the full-text
	// configuration of the documentation search; with keyword, those whose tags contain it exactly, ranked 0 (R-ANS-057). Exactly one of
	// the two is set.
	ViewFind(ctx context.Context, repos []string, query, keyword string, limit int) ([]rows.Found, error)
	// ViewStored lists the versions a local repository serves of a collection, newest first.
	ViewStored(ctx context.Context, repoID int64, name string, limit int) ([]string, error)
	// ViewWithheld lists the generic versions of the repositories (by key) whose number a tombstone withholds.
	ViewWithheld(ctx context.Context, repos []string) ([]int64, error)
	// ViewRoles reads the facts of the roles of the given generic versions (R-ANS-056) and, with readme, the README HTML; a version of
	// a role without facts, and a version of a collection, is absent.
	ViewRoles(ctx context.Context, ids []int64, readme bool) ([]rows.RoleView, error)
	// ViewRoleArchives reads what the archives of the given generic versions of roles name (R-ANS-056); a version whose archive names
	// nothing, or was not read, is absent.
	ViewRoleArchives(ctx context.Context, ids []int64) ([]rows.RoleArchiveView, error)
	// ViewDeprecated lists at most limit generic versions of the repositories (by key) whose collection is deprecated (R-ANS-060).
	ViewDeprecated(ctx context.Context, repos []string, limit int) ([]int64, error)
}

// RemoteStore is the part of the data port the remote class writes and reads (R-ANS-018).
type RemoteStore interface {
	// RecordAnnounced records the digests a remote's version documents announce in the fill's transaction; the first digest recorded
	// for a version stays. It returns the rows whose offered digest differs from the one that stays, as recorded.
	RecordAnnounced(ctx context.Context, tx formats.Tx, repoID int64, announced []rows.Announced) (changed []rows.Announced, err error)
	// Announced reads the digest recorded for a version; found is false when none was.
	Announced(ctx context.Context, repoID int64, name, version string) (rows.Announced, bool, error)
	// AnnouncedNames lists the versions recorded for a collection name: the virtual repository's cached-version set.
	AnnouncedNames(ctx context.Context, repoID int64, name string) ([]rows.Announced, error)
	// PutCachedVersion records what the manifest of an archive a remote cached says, in the transaction of the fill (Q-ANS-76): the row the
	// package screens read for the description, the licences, the dependencies and the links. It writes no event and no tombstone; a row of
	// the same version is replaced, and it goes with the cached item.
	PutCachedVersion(ctx context.Context, tx formats.Tx, v rows.VersionRow) error
	// DropDocuments drops, in tx, the rows the remote's fill parsed from the documents the cache cleanup removes (storage.md R-STOR-045,
	// Q-ANS-162), and keeps what an archive the repository holds still needs: the deprecation flag of a collection it holds a version of,
	// the digest and the documentation of a version whose archive is cached (R-ANS-018), the facts and the README of a role it holds a
	// version of.
	DropDocuments(ctx context.Context, tx formats.Tx, repoID int64, d rows.RemovedDocuments) error
	// StoredDocuments answers, in tx, which of the documents the remote has stored, and keeps each it found from being removed until tx
	// ends (Q-ANS-5390).
	StoredDocuments(ctx context.Context, tx formats.Tx, repoID int64, docs []rows.DocumentKey) (map[rows.DocumentKey]bool, error)
	// StoredVariants lists, in tx, at most limit variants stored of a document path in their order, after the variant after ("" for the
	// first page).
	StoredVariants(ctx context.Context, tx formats.Tx, repoID int64, path, after string, limit int) ([]string, error)
}

// RoleStore is the part of the data port that keeps the facts of the roles a remote read from its upstream (R-ANS-056): the table
// ansible_roles (migration ansible_roles). The rows are derived from the upstream's documents and decide nothing: the package of a role
// stays "role/<id>" (Q-ANS-36).
type RoleStore interface {
	// PutRoles records the facts of the roles of a lookup in the transaction of its fill (OnFill), read at the repository's remote.url
	// upstream; a role's README and its state stay.
	PutRoles(ctx context.Context, tx formats.Tx, repoID int64, upstream string, roles []rows.Role) error
	// Role reads the facts of a role without the README's HTML, in tx or alone (nil); found is false when the remote has none.
	Role(ctx context.Context, tx formats.Tx, repoID int64, id string) (rows.Role, bool, error)
	// RoleNames reads the owner and name of those of the roles that have facts, by the role's id, and whether each is current: recorded, or
	// confirmed for the role's own document, within the period (Q-ANS-30180) and at the address the repository has (Q-REPO-206370).
	RoleNames(ctx context.Context, repoID int64, ids []string, period time.Duration) (map[string]rows.RoleName, error)
	// SetRoleReadme records the README of a role and its state, in the fill's transaction (tx) or alone (nil); a role without facts is
	// left alone.
	SetRoleReadme(ctx context.Context, tx formats.Tx, repoID int64, id string, r rows.RoleReadme) error
	// EnqueueRoleReadme marks the README of a role queued and queues the job ansible-docs-fill for it in tx; it queues nothing when a job
	// for the role exists.
	EnqueueRoleReadme(ctx context.Context, tx formats.Tx, repoID int64, id string) error
	// PutRoleArchive records what the archive of a role version, the stored item, says of the role, in the transaction of the fill
	// (R-ANS-056); the row goes with the item. It reports whether a fact changed.
	PutRoleArchive(ctx context.Context, tx formats.Tx, itemID int64, a rows.RoleArchive) (changed bool, err error)
	// UnlistRoles drops, in the transaction of a lookup's fill, the facts of the roles of the lookup's owner and name, compared without
	// case, that its answer does not list (listed are the ids it lists). A role the repository holds a version of keeps its facts until
	// its last archive goes (UnheldRole.Listed).
	UnlistRoles(ctx context.Context, tx formats.Tx, repoID int64, lookup rows.RoleLookup, listed []string) error
	// UnheldRoles reads, in tx, those of the roles that have facts and of which the repository holds no version.
	UnheldRoles(ctx context.Context, tx formats.Tx, repoID int64, ids []string) ([]rows.UnheldRole, error)
	// DropRoleFacts drops, in tx, the facts of the roles with their READMEs, as UnheldRoles read them.
	DropRoleFacts(ctx context.Context, tx formats.Tx, repoID int64, roles []rows.UnheldRole) error
}

// DocsStore is the part of the data port that keeps the documentation of a collection version (R-ANS-033 to R-ANS-036): the tables
// ansible_version_docs, ansible_doc_entries, ansible_doc_files and ansible_doc_fetches (migrations ansible_doc_tables and ansible_doc_fetches). The documentation is
// derived data: a local repository's rows are generated from the archive (source generated), a remote's are parsed from the stored
// docs-blob document (source upstream), a virtual repository has none of its own. The writes join the transaction of the publish
// (OnCommit), of the fill (OnFill) or of the removal (OnItemsRemoved); the reads never leave the rows (R-ANS-036).
type DocsStore interface {
	// PutDocs replaces the documentation of a version in the transaction of the publish (OnCommit) or of the fill (OnFill): the version's
	// rows are deleted and written again, and the fetch row of the version, if any, is deleted.
	PutDocs(ctx context.Context, tx formats.Tx, repoID int64, name, version string, d rows.DocSet) error
	// RemoveDocs deletes the rows of a version (OnItemsRemoved); a missing one is not an error.
	RemoveDocs(ctx context.Context, tx formats.Tx, repoID int64, name, version string) error
	// SetDocFetch records, in tx, the fetch row of a remote version: state queued, unavailable or none (rows.DocFetch*), with the reason
	// (rows.DocReason*, "" for queued and none).
	SetDocFetch(ctx context.Context, tx formats.Tx, repoID int64, name, version, state, reason string) error
	// EnqueueDocsFill queues the job ansible-docs-fill in tx and writes the queued fetch row; it queues nothing when a job for the version
	// exists (the key of the job, R-ANS-042).
	EnqueueDocsFill(ctx context.Context, tx formats.Tx, repoID int64, name, version string) error
	// DocState reads the state of the documentation of a version; the state is none when there is nothing, and a queued fetch row older
	// than one hour counts as none (R-ANS-033).
	DocState(ctx context.Context, repoID int64, name, version string) (rows.DocState, error)
	// DocTree reads the tree of a version: the entries and the file titles, with q applied (a nil q is no search) and the counts before q.
	DocTree(ctx context.Context, repoID int64, name, version string, q *rows.DocQuery) (rows.DocTree, error)
	// DocEntry reads one entry; found is false for an entry that does not exist.
	DocEntry(ctx context.Context, repoID int64, name, version, typ, entry string) (rows.DocEntry, bool, error)
	// DocFile reads the README or a Markdown file; found is false for a name that is none.
	DocFile(ctx context.Context, repoID int64, name, version, file string) (rows.DocFile, bool, error)
	// SearchDocs answers one page of the documentation searched across collections (R-ANS-058): the entries of the versions asked that
	// match, in the order of the tier, the entry's name, the collection, the repository and the type. One statement.
	SearchDocs(ctx context.Context, q rows.DocSearch) ([]rows.DocHit, error)
	// DocCandidates lists the versions of the repositories that hold an entry the query matches, through the search index, at most
	// limit (R-ANS-058, Q-ANS-127); with similar, those that hold an entry whose name holds one of these words (Q-ANS-20240).
	DocCandidates(ctx context.Context, repoIDs []int64, query string, similar []string, limit int) ([]rows.DocVersionKey, error)
	// DocSet reads the whole set of a version, for the protocol document; found is false when the version has no rows.
	DocSet(ctx context.Context, repoID int64, name, version string) (rows.DocSet, bool, error)
	// RebuildDocs is the documentation step of the job ansible-reindex for a local repository: it reads the archive of every stored item
	// after the checkpoint through reader and rewrites the rows of the versions whose generator is older than docgen.Version or that have
	// none. It returns the checkpoint to continue from and done true after the last package name.
	RebuildDocs(ctx context.Context, repoID int64, reader rows.ArchiveReader, checkpoint string) (next string, done bool, err error)
	// RebuildRemoteDocs re-derives a remote's rows from its stored docs-blob documents; the same checkpoint rule as RebuildDocs.
	RebuildRemoteDocs(ctx context.Context, repoID int64, checkpoint string) (next string, done bool, err error)
	// PutArchiveTexts records the changelog of a version (R-ANS-053), its documentation fragments (R-ANS-063) and, of a remote's archive,
	// the argument specs of its roles (R-ANS-052) in the transaction that writes its version row: at a publish, at the fill of a remote's
	// archive and in the reindex. A nil changelog records that the archive holds none; the fragments and specs of an earlier read go.
	PutArchiveTexts(ctx context.Context, tx formats.Tx, repoID int64, name, version string, t rows.ArchiveTexts) error
	// DocChangelog reads the changelog of a version; found is false when it has none or was not read.
	DocChangelog(ctx context.Context, repoID int64, name, version string) (rows.DocChangelog, bool, error)
	// DocFragments reads the fragments of the given names of a version, every attribute of them; nil names read every fragment (a copy).
	DocFragments(ctx context.Context, repoID int64, name, version string, names []string) ([]rows.DocFragment, error)
	// FragmentHolders lists the versions of a collection the repositories hold an archive of, the highest first, at most 5,000: what an
	// entry of another collection may take fragments from.
	FragmentHolders(ctx context.Context, repoIDs []int64, name string) ([]rows.DocVersionKey, error)
	// Requirement is what a version declares it needs of another collection, "" when it does not depend on it.
	Requirement(ctx context.Context, repoID int64, name, version, collection string) (string, error)
}
