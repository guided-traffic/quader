package audit

// The event types of the backup lane (R-BAK-014, R-OPS-016), written by the backup and restore commands. All are
// transactional and none is a webhook hook. The backup commands write as the actor system:backup, into the source database;
// the restore writes system.restored and system.restore.journal_replayed into the restored database in the transactions that
// finish the restore (R-BAK-021 step 9) and the replay (R-BAK-024). No detail holds a credential, a key or a name used for
// matching.
//
//   - system.backup.completed: a create run ended completed (outcome success) or completed_with_warnings (outcome warning,
//     Q-BAK-61). An interrupted run writes none. snapshotAt and manifestSha256 name the backup's content: backup_record_event()
//     builds the journal entry from them and backupId, the record a restore compares the manifest with (R-BAK-020 check 8).
//   - system.backup.failed: a create run ended failed.
//   - system.backup.deleted: a backup was deleted by retention or by quader backup delete.
//   - system.backup.target_adopted: a run adopted a target of an earlier incarnation (R-BAK-002).
//   - system.restored: a restore finished; source is backup (R-BAK-021) or pitr (R-HA-025). journal is replayed, or skipped
//     with --skip-revocation-journal. A restore of a backup adds its signature as it was judged, with acceptedUnauthenticated when it
//     did not hold (R-BAK-035), backupRecord and newerBackups, what the journal's records said of the backup and how many newer ones
//     they name (neither with --skip-revocation-journal), existingBlobs (refuse, reuse) and step 3's blobs counts; with reuse also
//     deletionsPaused and the adoption walk's counts per connection (R-BAK-025).
//   - system.restore.journal_replayed: the revocation journal was replayed after a restore (R-BAK-024, R-HA-054); the data are
//     the counts per outcome, in warnings the number of the run's warnings (the notes of its lines), and in refused the objects that did not authenticate, per refusal (Q-HA-589).

// Names of the backup events, for the producers.
const (
	EventBackupCompleted     = "system.backup.completed"
	EventBackupFailed        = "system.backup.failed"
	EventBackupDeleted       = "system.backup.deleted"
	EventBackupTargetAdopted = "system.backup.target_adopted"
	EventRestored            = "system.restored"
	EventJournalReplayed     = "system.restore.journal_replayed"
)

func init() {
	Register(EventType{
		Name: EventBackupCompleted, Category: CategorySystem, Mode: Transactional, Journal: JournalRevocation,
		Schema: `{"type":"object","properties":{` +
			`"backupId":{"type":"string"},"outcome":{"type":"string","enum":["completed","completed_with_warnings"]},` +
			`"databaseBytes":{"type":"integer"},"blobsCopied":{"type":"integer"},"damaged":{"type":"integer"},` +
			`"snapshotAt":{"type":"string","format":"date-time"},"manifestSha256":{"type":"string","pattern":"^[0-9a-f]{64}$"}},` +
			`"required":["backupId","outcome","databaseBytes","blobsCopied","damaged","snapshotAt","manifestSha256"],"additionalProperties":false}`,
	})
	Register(EventType{
		Name: EventBackupFailed, Category: CategorySystem, Mode: Transactional,
		Schema: `{"type":"object","properties":{"backupId":{"type":"string"},"code":{"type":"string"}},` +
			`"required":["backupId","code"],"additionalProperties":false}`,
	})
	Register(EventType{
		Name: EventBackupDeleted, Category: CategorySystem, Mode: Transactional,
		Schema: `{"type":"object","properties":{"backupId":{"type":"string"},"reason":{"type":"string","enum":["retention","manual"]}},` +
			`"required":["backupId","reason"],"additionalProperties":false}`,
	})
	Register(EventType{
		Name: EventBackupTargetAdopted, Category: CategorySystem, Mode: Transactional,
		Schema: `{"type":"object","properties":{"previousIncarnation":{"type":"string"}},` +
			`"required":["previousIncarnation"],"additionalProperties":false}`,
	})
	// backupId is empty for a point-in-time restore; t is the time the platform restore went to.
	Register(EventType{
		Name: EventRestored, Category: CategorySystem, Mode: Transactional,
		Schema: `{"type":"object","properties":{` +
			`"source":{"type":"string","enum":["backup","pitr"]},"backupId":{"type":"string"},"snapshotAt":{"type":"string","format":"date-time"},` +
			`"journal":{"type":"string","enum":["replayed","skipped"]},` +
			`"signature":{"type":"string","enum":["verified","unsigned","unknown_key","not_checked","invalid"]},"signatureKeyId":{"type":"string"},` +
			`"acceptedUnauthenticated":{"type":"boolean"},` +
			`"backupRecord":{"type":"string","enum":["same","none","different"]},"newerBackups":{"type":"integer","minimum":0},` +
			`"existingBlobs":{"type":"string","enum":["refuse","reuse"]},"deletionsPaused":{"type":"boolean"},` +
			`"blobs":{"type":"object","properties":{"kept":{"type":"integer"},"copied":{"type":"integer"},"rewritten":{"type":"integer"}},` +
			`"required":["kept","copied","rewritten"],"additionalProperties":false},` +
			`"connections":{"type":"array","maxItems":1000,"items":{"type":"object","properties":{` +
			`"id":{"type":"string"},"location":{"type":"string","enum":["empty","reused"]},"adopted":{"type":"integer"},"marked":{"type":"integer"},` +
			`"orphans":{"type":"integer"},"orphanBytes":{"type":"integer"},"foreignKeys":{"type":"integer"}},` +
			`"required":["id","location","adopted","marked","orphans","orphanBytes","foreignKeys"],"additionalProperties":false}}},` +
			`"required":["source","journal"],"additionalProperties":false}`,
	})
	Register(EventType{
		Name: EventJournalReplayed, Category: CategorySystem, Mode: Transactional,
		Schema: `{"type":"object","properties":{` +
			`"applied":{"type":"integer"},"alreadyInEffect":{"type":"integer"},"subjectUnknown":{"type":"integer"},` +
			`"skipped":{"type":"integer"},"suspended":{"type":"integer"},"unreadable":{"type":"integer"},` +
			`"warnings":{"type":"integer"},"refused":{"type":"object","maxProperties":6,"additionalProperties":{"type":"integer","minimum":1}}},` +
			`"required":["applied","alreadyInEffect","subjectUnknown","skipped","suspended","warnings"],"additionalProperties":false}`,
	})
}
