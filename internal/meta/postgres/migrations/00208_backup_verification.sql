-- quader:phase expand
--
-- The record of `quader backup verify` (backup-and-restore.md R-BAK-019, Q-BAK-85, closing the record half of H-555). A verification
-- writes one row at its end, insert-only: what it found in the target, which backup was the newest the target's listing held and its
-- snapshot time. The verify pod writes it with the replicas' runtime login; the backup's own login (database.backup_role) reads every
-- table and writes backup_run, backup_blob_pin and backup_pool_damage only (R-BAK-015, backup_grants.go), so a backup cannot record that
-- its target is fine. The runtime role gets the table through the default privileges of the migration role (ha-and-helm.md R-HA-014),
-- the backup role SELECT through its grant on all tables: no grant names this table.
--
-- No running state, no lease, no heartbeat: a verification killed before its end records nothing, and QuaderBackupVerifyStale reports
-- the gap. result holds the verified backup IDs, the first 1,000 findings, findingsTruncated, notAuthenticated and superseded;
-- findings_count counts every finding. newest_backup_id is NULL when the target held no complete backup (a finding) or the run did not
-- get as far as the listing. Export class transient (tables_backup.go): a restored installation starts with no verification.
-- backup_pool_damage.run_id (00183) names the verification that found a damaged pool object; it has no foreign key.
CREATE TABLE backup_verification (
    id                 uuid        PRIMARY KEY,
    trigger            text        NOT NULL CHECK (trigger IN ('schedule', 'manual')),
    scope              text        NOT NULL CHECK (scope IN ('latest', 'all', 'backup')),
    deep               boolean     NOT NULL,
    target             text        NOT NULL CHECK (length(target) BETWEEN 1 AND 2048),
    pod                text        NOT NULL CHECK (length(pod) BETWEEN 1 AND 253),
    job_name           text        CHECK (length(job_name) BETWEEN 1 AND 253),
    quader_version     text        NOT NULL CHECK (length(quader_version) <= 128),
    state              text        NOT NULL CHECK (state IN ('completed', 'failed', 'interrupted')),
    newest_backup_id   text        CHECK (length(newest_backup_id) BETWEEN 1 AND 128),
    newest_snapshot_at timestamptz,
    complete_backups   integer     NOT NULL DEFAULT 0 CHECK (complete_backups >= 0),
    findings_count     bigint      NOT NULL DEFAULT 0 CHECK (findings_count >= 0),
    result             jsonb,
    error              jsonb,
    started_at         timestamptz NOT NULL,
    finished_at        timestamptz NOT NULL,
    CHECK ((newest_backup_id IS NULL) = (newest_snapshot_at IS NULL)),
    CHECK (finished_at >= started_at)
);
-- The list pages newest first (R-API-050), the gauges and the summary read the newest ended row, the history prune by finish time.
CREATE INDEX backup_verification_finished ON backup_verification (finished_at DESC, id DESC);

-- A verification is no backup_run any more: its rows go, and the operation leaves the run table's check.
DELETE FROM backup_run WHERE operation = 'verify';
ALTER TABLE backup_run DROP CONSTRAINT backup_run_operation_check;
ALTER TABLE backup_run ADD CONSTRAINT backup_run_operation_check CHECK (operation IN ('create', 'delete'));
