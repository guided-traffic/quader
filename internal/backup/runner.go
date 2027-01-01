package backup

import (
	"context"
	"encoding/json"
	"time"

	"github.com/guided-traffic/quader/internal/backup/format"
	storagekeys "github.com/guided-traffic/quader/internal/blob/keys"
	"github.com/guided-traffic/quader/internal/journal"
)

// The operation interfaces of the backup commands. cmd/quader builds one implementation of each and calls it; the work
// packages of the lane replace the implementation behind the interface, never the command wiring (docs/developer/backup.md).
// Every method returns an error that [ExitCode] maps to the exit code of R-BAK-013, and a result for the log and --json.

// CreateOptions are the flags of `quader backup create` (R-BAK-009).
type CreateOptions struct {
	Trigger             Trigger
	ExcludeRemoteCaches bool
	NoPrune             bool
	AdoptTarget         bool
}

// Creator runs one backup. A returned result with a nil error is a completed run or one with warnings.
type Creator interface {
	Create(ctx context.Context, opts CreateOptions) (*Result, error)
}

// ListOptions are the flags of `quader backup list` (R-BAK-018).
type ListOptions struct{ All bool }

// Listing is one line of `quader backup list` (R-BAK-018): a backup of the target, complete, refused or incomplete. The fields from
// QuaderVersion on come from the manifest and are empty for an incomplete directory and for a refused backup.
type Listing struct {
	BackupID format.ID `json:"backupId"`
	Complete bool      `json:"complete"`
	// Signature is what the trusted keys say of the backup's signature and SignatureKeyID the key it names (R-BAK-034); Refused says
	// why the backup is not taken for one, and is empty for any other.
	Signature      format.SignatureState `json:"signature,omitempty"`
	SignatureKeyID string                `json:"signatureKeyId,omitempty"`
	Refused        string                `json:"refused,omitempty"`

	SnapshotAt    time.Time          `json:"snapshotAt,omitzero"`
	QuaderVersion string             `json:"quaderVersion,omitempty"`
	SchemaStep    int                `json:"schemaStep,omitempty"`
	DatabaseBytes int64              `json:"databaseBytes,omitempty"`
	BlobCount     int64              `json:"blobCount,omitempty"`
	BlobBytes     int64              `json:"blobBytes,omitempty"`
	BlobsCopied   int64              `json:"blobsCopied,omitempty"`
	Options       *format.Options    `json:"options,omitempty"`
	KeyIDs        []string           `json:"keyIds,omitempty"`
	Incarnation   string             `json:"incarnation,omitempty"`
	Damaged       bool               `json:"damaged,omitempty"`
	Encryption    *format.Encryption `json:"encryption,omitempty"`
}

// Lister reads the target.
type Lister interface {
	List(ctx context.Context, opts ListOptions) ([]Listing, error)
}

// VerifyOptions are the flags of `quader backup verify` (R-BAK-019). Exactly one of ID, Latest and All is set.
type VerifyOptions struct {
	ID             format.ID
	Latest, All    bool
	Deep           bool
	BytesPerSecond int64
	// KeyRing is the key ring of --key-ring, which opens the storage keys a backup holds, so that --deep reads every encrypted pool
	// object as the scrub reads a copy; nil checks their records' form only (R-BAK-031, Q-BAK-66).
	KeyRing storagekeys.Sealer
	// Identities are the age identities of --identity-file. A verification reads no plaintext, so a backup encrypted client-side is
	// verified without one; an identity that is given must be one of its recipients' (R-BAK-027, Q-BAK-85).
	Identities *format.Identities
	// Trigger is --trigger: schedule for the CronJob <fullname>-backup-verify, manual otherwise. A scheduled verification that cannot
	// be recorded fails (Q-BAK-85).
	Trigger Trigger
}

// Scope is what the options select: one backup, the newest or all.
func (o VerifyOptions) Scope() VerifyScope {
	switch {
	case o.ID != "":
		return ScopeBackup
	case o.All:
		return ScopeAll
	}
	return ScopeLatest
}

// FindingKind is what verify found wrong (R-BAK-019).
type FindingKind string

// The finding kinds.
const (
	FindingMissing              FindingKind = "missing"
	FindingSizeMismatch         FindingKind = "size_mismatch"
	FindingDigestMismatch       FindingKind = "digest_mismatch"
	FindingFileChecksumMismatch FindingKind = "file_checksum_mismatch"
	// FindingNotAuthenticated is a backup no trusted key signed (R-BAK-034): its Detail says whether it has no signature, one of a
	// key that is not trusted, or one that does not hold. Nothing else of the backup was checked.
	FindingNotAuthenticated FindingKind = "backup_not_authenticated"
)

// Finding is one line of verify's output.
type Finding struct {
	Kind     FindingKind `json:"kind"`
	BackupID string      `json:"backupId"`
	// Object is the digest or the target key.
	Object string `json:"object"`
	// Detail says what is wrong in words, for the log and --json; it is empty where Kind says it all.
	Detail string `json:"detail,omitempty"`
}

// VerifyReport is the outcome of verify. A report with findings comes with [ErrFindings].
type VerifyReport struct {
	Verified []format.ID `json:"verified"`
	Findings []Finding   `json:"findings"`
	// NotAuthenticated counts the encrypted pool objects a --deep run checked without the key ring: their record's form, its key in
	// the backup's storage_keys and their size, not their bytes (R-BAK-031); without an identity for a backup encrypted client-side
	// also without the key check.
	NotAuthenticated int64 `json:"notAuthenticated"`
	// Superseded are the backups that retention deleted while they were being verified: their findings are dropped (Q-BAK-85).
	Superseded []format.ID `json:"superseded"`
	// FindingsTruncated is set on the stored report when it keeps only the first [MaxStoredFindings] findings.
	FindingsTruncated bool `json:"findingsTruncated"`
	// NewestBackup is the newest complete backup in the target's listing; nil when it holds none. A backup refused by its signature is
	// not one (R-BAK-034).
	NewestBackup *VerifiedBackup `json:"newestBackup,omitempty"`
	// CompleteBackups counts the complete backups of the listing.
	CompleteBackups int `json:"completeBackups"`
}

// VerifiedBackup names a backup of the target and its snapshot time.
type VerifiedBackup struct {
	ID         format.ID `json:"id"`
	SnapshotAt time.Time `json:"snapshotAt"`
}

// Verifier checks backups without changing them.
type Verifier interface {
	Verify(ctx context.Context, opts VerifyOptions) (*VerifyReport, error)
}

// DeleteOptions are the flags of `quader backup delete` (R-BAK-016).
type DeleteOptions struct {
	ID        format.ID
	Yes       bool
	AllowLast bool
}

// Deleter deletes one backup regardless of the retention policy, then sweeps the pool.
type Deleter interface {
	Delete(ctx context.Context, opts DeleteOptions) (*Result, error)
}

// Pruner applies the retention policy and sweeps the pool (`quader backup prune`, the pruning phase of create).
type Pruner interface {
	Prune(ctx context.Context) (*Result, error)
}

// PruneStage is the pruning phase as the create pipeline calls it inside its own run: same run row, same lease handle, no
// slot of its own (R-BAK-009 state pruning). The retention work package implements it; the same implementation serves
// `quader backup prune` and `delete` through their own runs.
type PruneStage interface {
	Prune(ctx context.Context, h *Handle, into *Result) error
}

// RestoreOptions are the flags of `quader backup restore` (R-BAK-020).
type RestoreOptions struct {
	ID                     format.ID
	Check                  bool
	SkipRevocationJournal  bool
	JournalCredentialsFile string
	// WithoutJournalKeys are the key IDs of --without-journal-key: journal entries the key ring cannot authenticate because of one of
	// them are left out instead of refusing the restore (ha-and-helm.md Q-HA-589).
	WithoutJournalKeys []string
	// Identities are the age identities of --identity-file, which open a backup encrypted client-side (R-BAK-027); nil restores
	// only a backup that is not.
	Identities *format.Identities
	// ExistingBlobs is --existing-blobs: ExistingBlobsRefuse (also when empty) takes only empty blob prefixes, ExistingBlobsReuse
	// restores onto the prefixes of this installation's stopped predecessor and keeps what they hold (R-BAK-025).
	ExistingBlobs string
	// Deep is --deep: every object step 3 keeps is read and hashed, and one whose bytes are not the blob is written again (R-BAK-025).
	Deep bool
	// AcceptUnauthenticated is --accept-unauthenticated: this run restores a backup whose signature no trusted key verifies, unsigned,
	// signed with another key or changed (R-BAK-035). It changes nothing for a backup that verifies.
	AcceptUnauthenticated bool
}

// The values of --existing-blobs (R-BAK-025).
const (
	ExistingBlobsRefuse = "refuse"
	ExistingBlobsReuse  = "reuse"
)

// Reuse reports --existing-blobs reuse.
func (o RestoreOptions) Reuse() bool { return o.ExistingBlobs == ExistingBlobsReuse }

// ExistingBlobsMode is --existing-blobs with its default: refuse when it is empty.
func (o RestoreOptions) ExistingBlobsMode() string {
	if o.ExistingBlobs == "" {
		return ExistingBlobsRefuse
	}
	return o.ExistingBlobs
}

// RestoreBlobCounts is what step 3 did with the listed digests (R-BAK-021, R-BAK-025): kept the object the sink held, copied one from
// the pool where none was, or wrote one again whose object was there but not the blob's (another generation's key on an encrypted
// sink, other bytes found by --deep).
type RestoreBlobCounts struct {
	Kept      int64 `json:"kept"`
	Copied    int64 `json:"copied"`
	Rewritten int64 `json:"rewritten"`
}

// RestoreConnection is one connection of the restoring configuration in the report (R-BAK-025): what check 5 found there (empty, or
// reused: it holds this installation's objects) and, after a restore with --existing-blobs reuse, what the adoption walk did there:
// the objects of live blobs it recorded as copies, the copies it marked for another size, the objects the restored database does not
// reference that are older than storage.orphans.min_age (count and bytes; the orphan sweep removes them once deletions resume), and
// the keys outside Quader's layout it left alone.
type RestoreConnection struct {
	ID          string `json:"id"`
	Location    string `json:"location"`
	Adopted     int    `json:"adopted"`
	Marked      int    `json:"marked"`
	Orphans     int    `json:"orphans"`
	OrphanBytes int64  `json:"orphanBytes"`
	ForeignKeys int    `json:"foreignKeys"`
}

// The values of RestoreConnection.Location.
const (
	LocationEmpty  = "empty"
	LocationReused = "reused"
)

// The values of RestoreReport.BackupRecord.
const (
	// RecordSame: the journal records the backup with the manifest the target holds.
	RecordSame = "same"
	// RecordNone: the journal holds no record of the backup, or the manifest says that its source kept no journal.
	RecordNone = "none"
	// RecordDifferent: it records the backup with another manifest, which --accept-unauthenticated accepted.
	RecordDifferent = "different"
)

// NewerBackups are the completed backups the journal records whose snapshot is later than the restored one.
type NewerBackups struct {
	Count int `json:"count"`
	// Missing counts those of the newest 20 that the target does not hold.
	Missing int `json:"missing"`
	// Newest is absent when there is none.
	Newest *NewestBackup `json:"newest,omitempty"`
}

// NewestBackup is the newest recorded backup and whether the target holds its manifest.
type NewestBackup struct {
	ID         format.ID `json:"id"`
	SnapshotAt time.Time `json:"snapshotAt"`
	InTarget   bool      `json:"inTarget"`
}

// RestoreReport is the summary a finished restore prints (R-BAK-021 step 9).
type RestoreReport struct {
	BackupID   format.ID `json:"backupId"`
	SnapshotAt time.Time `json:"snapshotAt"`
	// Tables lists the loaded row count per table.
	Tables map[string]int64 `json:"tables,omitempty"`
	// Signature is the backup's signature as the restore judged it and SignatureKeyID the key it names; anything but verified was
	// restored because of --accept-unauthenticated (R-BAK-035).
	Signature      format.SignatureState `json:"signature"`
	SignatureKeyID string                `json:"signatureKeyId,omitempty"`
	// Journal is "replayed" or "skipped".
	Journal string `json:"journal"`
	// Replay holds the outcome counts of the journal replay, and the objects it suspended.
	Replay json.RawMessage `json:"replay,omitempty"`
	// JournalLeftOut are the objects below the journal's prefix that check 8 found and the replay leaves out: unreadable, or without a
	// signature of this installation (R-BAK-020, Q-HA-589). Only --check fills it; a restore reports them with its replay.
	JournalLeftOut []journal.Unreadable `json:"journalLeftOut,omitempty"`
	// JournalStores are the stores the manifest names for the journal, as it names them: set for a backup that is not verified, when the
	// restore reads the journal. An empty endpoint is the configured one (R-BAK-035, Q-BAK-1971).
	JournalStores []format.ConnectionRef `json:"journalStores,omitempty"`
	// BackupRecord is what the source's revocation journal records of the backup, one of the Record values, and NewerBackups the newer
	// completed backups it names; both are absent where the restore read no record (R-BAK-020 check 8).
	BackupRecord string        `json:"backupRecord,omitempty"`
	NewerBackups *NewerBackups `json:"newerBackups,omitempty"`
	// Phases holds the duration of each restore phase in seconds, for the drill (R-BAK-029 scenario 9).
	Phases map[string]float64 `json:"phasesSeconds,omitempty"`
	// Checked is true for --check, which changed nothing.
	Checked bool `json:"checked,omitempty"`
	// AlreadyRestored is true when the database holds the finished restore of this very backup: an earlier pod committed step 9
	// and was killed before it exited, so the Job's next pod finds nothing to do (R-BAK-021).
	AlreadyRestored bool `json:"alreadyRestored,omitempty"`
	// ExistingBlobs is the restore's --existing-blobs, refuse or reuse (R-BAK-025).
	ExistingBlobs string `json:"existingBlobs,omitempty"`
	// Blobs is what step 3 did, absent when an earlier pod of the restore ran it.
	Blobs *RestoreBlobCounts `json:"blobs,omitempty"`
	// Connections is every configured connection: what check 5 found there and, with reuse, what the adoption walk did.
	Connections []RestoreConnection `json:"connections,omitempty"`
	// DeletionsPaused is true when the restore left the deletion pause set: a restore onto an existing blob store does (R-BAK-025).
	DeletionsPaused bool `json:"deletionsPaused,omitempty"`
}

// Restorer restores a backup into an empty installation, or resumes an interrupted restore of the same backup.
type Restorer interface {
	Restore(ctx context.Context, opts RestoreOptions) (*RestoreReport, error)
}

// PostRestoreOptions are the flags of `quader admin post-restore` (R-HA-025 step 4).
type PostRestoreOptions struct {
	// RestoredTo is t, the point in time the platform restore went to.
	RestoredTo time.Time
	// CredentialsFile is the journal reader credential, when the runtime credential cannot list object versions.
	CredentialsFile string
	// SkipJournal skips the replay, for the disaster in which the source bucket is gone.
	SkipJournal bool
	// WithoutJournalKeys are the key IDs of --without-journal-key (ha-and-helm.md Q-HA-589).
	WithoutJournalKeys []string
}

// PostRestoreReport is what post-restore prints.
type PostRestoreReport struct {
	// Steps lists what it did, one line each.
	Steps []string `json:"steps"`
	// Replay holds the journal summary.
	Replay json.RawMessage `json:"replay,omitempty"`
	// MissingBlobs is the number of referenced blobs whose objects are missing (admin storage verify).
	MissingBlobs int64 `json:"missingBlobs"`
}

// PostRestorer is the clean-up of a platform restore (PITR): `quader admin post-restore`. It runs the fix-ups of R-BAK-022
// that a PITR needs, sets the deletion pause, replays the journal and writes system.restored with source "pitr".
type PostRestorer interface {
	PostRestore(ctx context.Context, opts PostRestoreOptions) (*PostRestoreReport, error)
}

// Result is the outcome of a create, delete or prune run: the object stored in backup_run.result, printed by --json and
// summarised by the audit event (R-BAK-009, R-BAK-014, R-BAK-016).
type Result struct {
	BackupID string `json:"backupId,omitempty"`
	// Outcome is "completed" or "completed_with_warnings".
	Outcome string `json:"outcome,omitempty"`

	DatabaseBytes   int64 `json:"databaseBytes,omitempty"`
	BlobCount       int64 `json:"blobCount,omitempty"`
	BlobBytes       int64 `json:"blobBytes,omitempty"`
	BlobsCopied     int64 `json:"blobsCopied,omitempty"`
	BytesCopied     int64 `json:"bytesCopied,omitempty"`
	DamagedBlobs    int64 `json:"damaged,omitempty"`
	DurationSeconds int64 `json:"durationSeconds,omitempty"`
	// SourceFailures counts, per connection, the copies the run could not take: a missing object, another size, another
	// digest, a connection that did not answer. The run went on with the next copy of the blob, or recorded the blob as damaged
	// when none was left (R-BAK-030); the reads and the scrub of the installation find the same damage.
	SourceFailures map[string]int64 `json:"sourceFailures,omitempty"`
	// Repooled counts the blobs the run copied into the pool again because the pool object they inherited is wrapped under a storage
	// key of a connection that drains or is gone, while a connection that stays holds them (R-BAK-032).
	Repooled int64 `json:"repooled,omitempty"`
	// Repaired counts the blobs the run copied into the pool again because verify marked the pool object they inherited damaged, or a
	// read or the scrub found the copy it may have been taken from corrupt (R-BAK-032 item 8). Those no copy gave are named in Warnings.
	Repaired int64 `json:"repaired,omitempty"`

	// SignatureKeyID is the key a create run signed its backup with; empty for an unsigned backup (R-BAK-033).
	SignatureKeyID string `json:"signatureKeyId,omitempty"`
	// Refused are the backups of the target no trusted key signed, which the run neither counted nor deleted (R-BAK-034).
	Refused []RefusedBackup `json:"refused,omitempty"`

	UnregisteredTables []string `json:"unregisteredTables,omitempty"`
	Warnings           []string `json:"warnings,omitempty"`
	Encryption         string   `json:"encryption,omitempty"`

	// Retention, Retained and the deletion counters are recorded by every run that lists the target and prunes
	// (R-BAK-016); a create with --no-prune records neither Retention nor Retained.
	Retention          *Retention `json:"retention,omitempty"`
	Retained           []Retained `json:"retained,omitempty"`
	BackupsDeleted     []string   `json:"backupsDeleted,omitempty"`
	IncompleteDeleted  []string   `json:"incompleteDeleted,omitempty"`
	PoolObjectsDeleted int64      `json:"poolObjectsDeleted,omitempty"`
	PoolBytesReclaimed int64      `json:"poolBytesReclaimed,omitempty"`
	// PoolSweptAt is when a run last swept the pool; the sweep interval of R-BAK-017 counts from the newest value among
	// the recorded results.
	PoolSweptAt *time.Time `json:"poolSweptAt,omitempty"`
}

// RefusedBackup is a backup refused by its signature: what was found and the key the signature names.
type RefusedBackup struct {
	BackupID       string                `json:"backupId"`
	Signature      format.SignatureState `json:"signature"`
	SignatureKeyID string                `json:"signatureKeyId,omitempty"`
}

// Retention is the policy a run applied.
type Retention struct {
	KeepLast          int   `json:"keepLast"`
	KeepWithinSeconds int64 `json:"keepWithinSeconds"`
}

// Retained is one complete backup left after a run's deletions, the item of `storedBackups` in the summary of R-API-050.
type Retained struct {
	BackupID      string    `json:"backupId"`
	SnapshotAt    time.Time `json:"snapshotAt"`
	QuaderVersion string    `json:"quaderVersion"`
	SchemaStep    int       `json:"schemaStep"`
	DatabaseBytes int64     `json:"databaseBytes"`
	BlobCount     int64     `json:"blobCount"`
	BlobBytes     int64     `json:"blobBytes"`
	Damaged       bool      `json:"damaged"`
	// PoolKeyIDs and SealedKeyIDs are copied from storageKeys.pool and storageKeys.sealed of the backup's manifest; null for a manifest
	// without storageKeys, which the destruction of a retired connection's keys counts as unknown (R-BAK-016, R-BAK-032, storage.md
	// R-STOR-100).
	PoolKeyIDs   []string `json:"poolKeyIds"`
	SealedKeyIDs []string `json:"sealedKeyIds"`
	// Signature is what the run found out about the backup's signature: verified, or, in a run without a trusted key, not_checked, unsigned
	// or invalid (a malformed signature object). A backup refused by it is among Refused and never here (R-BAK-034).
	Signature      format.SignatureState `json:"signature"`
	SignatureKeyID string                `json:"signatureKeyId,omitempty"`
}

// Runners is the set of implementations cmd/quader calls. A work package fills one field; until it does, the constructor
// of the command returns [NotBuilt].
type Runners struct {
	Creator  Creator
	Lister   Lister
	Verifier Verifier
	Deleter  Deleter
	Pruner   Pruner
	Restorer Restorer
}

// NotBuilt is the implementation every operation has until its work package replaces it: it returns an error that wraps
// [ErrNotBuilt] and exits 1, so a Job that ran it fails loudly instead of succeeding without a backup.
type NotBuilt struct{ Operation string }

// PostRestore implements PostRestorer.
func (n NotBuilt) PostRestore(context.Context, PostRestoreOptions) (*PostRestoreReport, error) {
	return nil, n.err()
}

func (n NotBuilt) err() error {
	return Failf(ExitFailed, CodeInternal, "backup %s: %w", n.Operation, ErrNotBuilt)
}

// Create implements Creator.
func (n NotBuilt) Create(context.Context, CreateOptions) (*Result, error) { return nil, n.err() }

// List implements Lister.
func (n NotBuilt) List(context.Context, ListOptions) ([]Listing, error) { return nil, n.err() }

// Verify implements Verifier.
func (n NotBuilt) Verify(context.Context, VerifyOptions) (*VerifyReport, error) { return nil, n.err() }

// Delete implements Deleter.
func (n NotBuilt) Delete(context.Context, DeleteOptions) (*Result, error) { return nil, n.err() }

// Prune implements Pruner.
func (n NotBuilt) Prune(context.Context) (*Result, error) { return nil, n.err() }

// Restore implements Restorer.
func (n NotBuilt) Restore(context.Context, RestoreOptions) (*RestoreReport, error) {
	return nil, n.err()
}
