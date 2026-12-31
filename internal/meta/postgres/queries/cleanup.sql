-- The cleanup rules (storage.md R-STOR-037 to R-STOR-042, internal/cleanup). Times go in and out as microseconds since the epoch; a row
-- goes out as its JSON document, which the package reads into its own types (R-ARCH-002).

-- name: CleanupRuleInsert :many
-- A new rule; a key the scope has already inserts nothing (cleanup_rules_key): the answer is empty.
INSERT INTO cleanup_rules (id, repo_id, key, description, enabled, lifetime, schedule, run_at, action, execute_mode, execute_at,
                           execute_after_days, spec, next_run_at, created_by, updated_by, created_at, updated_at)
VALUES (sqlc.arg(id)::text::uuid, NULLIF(sqlc.arg(repo_id)::bigint, 0), sqlc.arg(key)::text, sqlc.arg(description)::text,
        sqlc.arg(enabled)::bool, sqlc.arg(lifetime)::text, NULLIF(sqlc.arg(schedule)::text, ''),
        CASE WHEN sqlc.arg(run_at_us)::bigint = 0 THEN NULL ELSE to_timestamp(sqlc.arg(run_at_us)::bigint / 1000000.0) END,
        sqlc.arg(action)::text, sqlc.arg(execute_mode)::text,
        CASE WHEN sqlc.arg(execute_at_us)::bigint = 0 THEN NULL ELSE to_timestamp(sqlc.arg(execute_at_us)::bigint / 1000000.0) END,
        NULLIF(sqlc.arg(execute_after_days)::int, 0), sqlc.arg(spec)::text::jsonb,
        CASE WHEN sqlc.arg(next_run_us)::bigint = 0 THEN NULL ELSE to_timestamp(sqlc.arg(next_run_us)::bigint / 1000000.0) END,
        NULLIF(sqlc.arg(actor)::text, '')::uuid, NULLIF(sqlc.arg(actor)::text, '')::uuid,
        to_timestamp(sqlc.arg(now_us)::bigint / 1000000.0), to_timestamp(sqlc.arg(now_us)::bigint / 1000000.0))
ON CONFLICT DO NOTHING
RETURNING to_jsonb(cleanup_rules.*)::text AS doc;

-- name: CleanupRuleGet :many
-- A rule of a scope by its key; repo_id 0 is the instance-wide scope.
SELECT to_jsonb(r.*)::text AS doc
  FROM cleanup_rules r
 WHERE COALESCE(r.repo_id, 0) = sqlc.arg(repo_id)::bigint AND r.key = sqlc.arg(key)::text;

-- name: CleanupRuleByID :many
SELECT to_jsonb(r.*)::text AS doc FROM cleanup_rules r WHERE r.id = sqlc.arg(id)::text::uuid;

-- name: CleanupRuleLock :many
-- A rule locked for a change, a run's start or the dispatch's look at it.
SELECT to_jsonb(r.*)::text AS doc FROM cleanup_rules r WHERE r.id = sqlc.arg(id)::text::uuid FOR UPDATE;

-- name: CleanupRuleUpdate :many
-- Replaces a rule's configuration and raises its revision (R-API-012); the key and the scope stay.
UPDATE cleanup_rules
   SET description = sqlc.arg(description)::text, enabled = sqlc.arg(enabled)::bool, lifetime = sqlc.arg(lifetime)::text,
       schedule = NULLIF(sqlc.arg(schedule)::text, ''),
       run_at = CASE WHEN sqlc.arg(run_at_us)::bigint = 0 THEN NULL ELSE to_timestamp(sqlc.arg(run_at_us)::bigint / 1000000.0) END,
       action = sqlc.arg(action)::text, execute_mode = sqlc.arg(execute_mode)::text,
       execute_at = CASE WHEN sqlc.arg(execute_at_us)::bigint = 0 THEN NULL ELSE to_timestamp(sqlc.arg(execute_at_us)::bigint / 1000000.0) END,
       execute_after_days = NULLIF(sqlc.arg(execute_after_days)::int, 0), spec = sqlc.arg(spec)::text::jsonb,
       next_run_at = CASE WHEN sqlc.arg(next_run_us)::bigint = 0 THEN NULL ELSE to_timestamp(sqlc.arg(next_run_us)::bigint / 1000000.0) END,
       revision = revision + 1, updated_by = NULLIF(sqlc.arg(actor)::text, '')::uuid,
       updated_at = to_timestamp(sqlc.arg(now_us)::bigint / 1000000.0)
 WHERE id = sqlc.arg(id)::text::uuid
RETURNING to_jsonb(cleanup_rules.*)::text AS doc;

-- name: CleanupRuleDelete :execrows
-- A rule goes with its marks and exceptions; its runs stay (rule_id SET NULL).
DELETE FROM cleanup_rules WHERE id = sqlc.arg(id)::text::uuid;

-- name: CleanupRuleSetNext :exec
-- The next run of a rule, after the dispatch started one: NULL for a one-time rule that ran.
UPDATE cleanup_rules
   SET next_run_at = CASE WHEN sqlc.arg(next_run_us)::bigint = 0 THEN NULL ELSE to_timestamp(sqlc.arg(next_run_us)::bigint / 1000000.0) END
 WHERE id = sqlc.arg(id)::text::uuid;

-- name: CleanupRulesOfRepo :many
-- One page of a repository's rules by key, and, with instance set, of the instance-wide rules; repo_id 0 lists the instance-wide ones.
SELECT to_jsonb(r.*)::text AS doc
  FROM cleanup_rules r
 WHERE (COALESCE(r.repo_id, 0) = sqlc.arg(repo_id)::bigint OR (sqlc.arg(instance)::bool AND r.repo_id IS NULL))
   AND (r.repo_id IS NULL, r.key) > (sqlc.arg(after_instance)::bool, sqlc.arg(after_key)::text)
 ORDER BY r.repo_id IS NULL, r.key
 LIMIT sqlc.arg(max_rows)::int;

-- name: CleanupRulesDue :many
-- The enabled rules whose next run came (cleanup_rules_due), in turns over the projects: every project's longest due rule, then every
-- project's second. The instance-wide rules (project_id NULL) are one project more (R-STOR-040, Q-STOR-869).
SELECT d.id::text AS id
  FROM (SELECT c.id, c.next_run_at, row_number() OVER (PARTITION BY r.project_id ORDER BY c.next_run_at, c.id) AS turn
          FROM cleanup_rules c
          LEFT JOIN repositories r ON r.id = c.repo_id
         WHERE c.enabled AND c.next_run_at <= to_timestamp(sqlc.arg(now_us)::bigint / 1000000.0)) d
 ORDER BY d.turn, d.next_run_at, d.id
 LIMIT sqlc.arg(max_rows)::int;

-- name: CleanupRulesWithDueMarks :many
-- The enabled rules that hold a mark whose time came (cleanup_marks_due), by their longest due mark, in the turns of CleanupRulesDue.
SELECT d.id::text AS id
  FROM (SELECT m.rule_id AS id, min(m.execute_at) AS due_at,
               row_number() OVER (PARTITION BY r.project_id ORDER BY min(m.execute_at), m.rule_id) AS turn
          FROM cleanup_marks m
          JOIN cleanup_rules c ON c.id = m.rule_id
          LEFT JOIN repositories r ON r.id = c.repo_id
         WHERE m.execute_at <= to_timestamp(sqlc.arg(now_us)::bigint / 1000000.0) AND c.enabled
         GROUP BY m.rule_id, r.project_id) d
 ORDER BY d.turn, d.due_at, d.id
 LIMIT sqlc.arg(max_rows)::int;

-- name: CleanupRulesDisableAll :execrows
-- Disables every enabled rule, of every scope (R-STOR-041).
UPDATE cleanup_rules SET enabled = false, revision = revision + 1, updated_by = NULLIF(sqlc.arg(actor)::text, '')::uuid,
       updated_at = to_timestamp(sqlc.arg(now_us)::bigint / 1000000.0)
 WHERE enabled;

-- name: CleanupRunInsert :many
-- A new run, queued; a second open run of the rule inserts nothing (cleanup_runs_active): the answer is empty.
INSERT INTO cleanup_runs (id, rule_id, scope, repo_id, rule_key, rule_snapshot, kind, trigger, triggered_by, status, queued_at)
VALUES (sqlc.arg(id)::text::uuid, sqlc.arg(rule_id)::text::uuid, sqlc.arg(scope)::text, NULLIF(sqlc.arg(repo_id)::bigint, 0),
        sqlc.arg(rule_key)::text, sqlc.arg(snapshot)::text::jsonb, sqlc.arg(kind)::text, sqlc.arg(trigger)::text,
        NULLIF(sqlc.arg(actor)::text, '')::uuid, 'queued', to_timestamp(sqlc.arg(now_us)::bigint / 1000000.0))
ON CONFLICT DO NOTHING
RETURNING to_jsonb(cleanup_runs.*)::text AS doc;

-- name: CleanupRunGet :many
SELECT to_jsonb(r.*)::text AS doc FROM cleanup_runs r WHERE r.id = sqlc.arg(id)::text::uuid;

-- name: CleanupRunLock :many
SELECT to_jsonb(r.*)::text AS doc FROM cleanup_runs r WHERE r.id = sqlc.arg(id)::text::uuid FOR UPDATE;

-- name: CleanupRunActiveOfRule :many
-- The open run of a rule (409 cleanup_run_active names it).
SELECT to_jsonb(r.*)::text AS doc
  FROM cleanup_runs r
 WHERE r.rule_id = sqlc.arg(rule_id)::text::uuid AND r.status IN ('queued', 'running', 'stopping');

-- name: CleanupRunsPage :many
-- One page of runs, newest first: of one rule, or every run (rule_id empty); the cursor is the last run's queue time and id.
SELECT to_jsonb(r.*)::text AS doc
  FROM cleanup_runs r
 WHERE (sqlc.arg(rule_id)::text = '' OR r.rule_id = NULLIF(sqlc.arg(rule_id)::text, '')::uuid)
   AND (sqlc.arg(after_us)::bigint = 0
        OR (r.queued_at, r.id) < (to_timestamp(sqlc.arg(after_us)::bigint / 1000000.0), sqlc.arg(after_id)::text::uuid))
 ORDER BY r.queued_at DESC, r.id DESC
 LIMIT sqlc.arg(max_rows)::int;

-- name: CleanupGateLock :one
-- The lock of the one row of the gate: the start of runs across replicas is serialised behind it (R-STOR-040).
SELECT id FROM cleanup_run_gate WHERE id = 1 FOR UPDATE;

-- name: CleanupRunsRunning :one
-- The runs that hold a slot.
SELECT count(*)::int AS running FROM cleanup_runs WHERE status IN ('running', 'stopping');

-- name: CleanupRunsWaiting :one
-- The runs that wait in the project of a repository, with the project's key; repo_id 0: the instance-wide rules' (R-STOR-040).
SELECT count(*)::int AS waiting,
       COALESCE((SELECT p.key FROM repositories r JOIN project p ON p.id = r.project_id WHERE r.id = sqlc.arg(repo_id)::bigint), '')::text AS project
  FROM cleanup_runs c
  LEFT JOIN repositories o ON o.id = c.repo_id
 WHERE c.status = 'queued' AND (c.scope = 'instance') = (sqlc.arg(repo_id)::bigint = 0)
   AND (c.scope = 'instance' OR o.project_id = (SELECT r.project_id FROM repositories r WHERE r.id = sqlc.arg(repo_id)::bigint));

-- name: CleanupRunsQueued :many
-- The waiting runs in the order they start: the next one is of the project with the fewest running runs, those picked before it
-- counted, then the oldest. A run in ended_ids has just ended and still counts as running, so its slot goes to another project that
-- waits. The instance-wide runs are one project more, and so are the runs whose repository is gone (scope 'repository' without a
-- project), which fail as they start (R-STOR-040, Q-STOR-869).
SELECT w.id::text AS id
  FROM (SELECT c.id, c.status, c.queued_at,
               count(*) FILTER (WHERE c.status <> 'queued') OVER (PARTITION BY c.scope, r.project_id)
               + row_number() OVER (PARTITION BY c.scope, r.project_id, c.status = 'queued' ORDER BY c.queued_at, c.id) AS turn
          FROM cleanup_runs c
          LEFT JOIN repositories r ON r.id = c.repo_id
         WHERE c.status IN ('queued', 'running', 'stopping') OR c.id = ANY(sqlc.arg(ended_ids)::text[]::uuid[])) w
 WHERE w.status = 'queued'
 ORDER BY w.turn, w.queued_at, w.id
 LIMIT sqlc.arg(max_rows)::int;

-- name: CleanupRunStart :execrows
-- A waiting run starts with its job; a run resumed after a drain keeps its first start.
UPDATE cleanup_runs
   SET status = 'running', job_id = sqlc.arg(job_id)::text::uuid,
       started_at = COALESCE(started_at, to_timestamp(sqlc.arg(now_us)::bigint / 1000000.0))
 WHERE id = sqlc.arg(id)::text::uuid AND status = 'queued';

-- name: CleanupRunProgress :exec
-- The counters of a running run, written after every batch.
UPDATE cleanup_runs
   SET evaluated = sqlc.arg(evaluated)::bigint, selected = sqlc.arg(selected)::bigint, marked = sqlc.arg(marked)::bigint,
       unmarked = sqlc.arg(unmarked)::bigint, removed = sqlc.arg(removed)::bigint, unmatched = sqlc.arg(unmatched)::bigint,
       failed = sqlc.arg(failed)::bigint, kept = sqlc.arg(kept)::bigint, kept_unlisted = sqlc.arg(kept_unlisted)::bigint,
       bytes = sqlc.arg(bytes)::bigint, bytes_freed = sqlc.arg(bytes_freed)::bigint
 WHERE id = sqlc.arg(id)::text::uuid;

-- name: CleanupRunFinish :many
-- A run ends with its status and, for one that did not complete, the reason.
UPDATE cleanup_runs
   SET status = sqlc.arg(status)::text, finished_at = to_timestamp(sqlc.arg(now_us)::bigint / 1000000.0),
       error_code = NULLIF(sqlc.arg(error_code)::text, ''), error_detail = NULLIF(sqlc.arg(error_detail)::text, '')
 WHERE id = sqlc.arg(id)::text::uuid AND status IN ('queued', 'running', 'stopping')
RETURNING to_jsonb(cleanup_runs.*)::text AS doc;

-- name: CleanupRunStop :many
-- A stop: a running run is told to stop after its batch, a waiting one ends at once.
UPDATE cleanup_runs
   SET status = CASE WHEN status = 'queued' THEN 'stopped' ELSE 'stopping' END,
       finished_at = CASE WHEN status = 'queued' THEN to_timestamp(sqlc.arg(now_us)::bigint / 1000000.0) ELSE finished_at END,
       error_code = CASE WHEN status = 'queued' THEN 'stopped' ELSE error_code END
 WHERE id = sqlc.arg(id)::text::uuid AND status IN ('queued', 'running')
RETURNING to_jsonb(cleanup_runs.*)::text AS doc;

-- name: CleanupRunsOpen :many
-- The runs that wait or run, the oldest first: what disable-all stops (R-STOR-041).
SELECT id::text AS id
  FROM cleanup_runs
 WHERE status IN ('queued', 'running')
 ORDER BY queued_at, id;

-- name: CleanupRunStatus :one
-- The status of a run, which it reads before every batch.
SELECT status FROM cleanup_runs WHERE id = sqlc.arg(id)::text::uuid;

-- name: CleanupRunsLost :many
-- The runs whose job ended or is gone while they still run: their worker was lost (R-STOR-040); they fail.
UPDATE cleanup_runs r
   SET status = 'failed', finished_at = to_timestamp(sqlc.arg(now_us)::bigint / 1000000.0), error_code = 'worker_lost',
       error_detail = 'The replica that ran the cleanup run ended without finishing it; the next run starts from scratch.'
 WHERE r.status IN ('running', 'stopping')
   AND NOT EXISTS (SELECT 1 FROM job j WHERE j.id = r.job_id AND j.state IN ('queued', 'running', 'cancelling'))
RETURNING to_jsonb(r.*)::text AS doc;

-- name: CleanupRunsPrune :execrows
-- Finished runs older than cleanup.history_retention go, with their items, in batches.
DELETE FROM cleanup_runs
 WHERE id IN (SELECT id FROM cleanup_runs
               WHERE finished_at < to_timestamp(sqlc.arg(before_us)::bigint / 1000000.0)
               LIMIT sqlc.arg(max_rows)::int);

-- name: CleanupRunItemsPrune :execrows
-- The items of runs that finished before cleanup.item_detail_retention, in batches.
DELETE FROM cleanup_run_items
 WHERE (run_id, seq) IN (SELECT i.run_id, i.seq
                           FROM cleanup_run_items i
                           JOIN cleanup_runs r ON r.id = i.run_id
                          WHERE r.finished_at < to_timestamp(sqlc.arg(before_us)::bigint / 1000000.0)
                          LIMIT sqlc.arg(max_rows)::int);

-- name: CleanupRunItemsInsert :exec
-- What a batch did, a JSON array of the items' members; reasons only for a kept unit.
INSERT INTO cleanup_run_items (run_id, repo_id, repository, package, version, path, version_id, item_id, size, bytes_freed, created_at,
                               last_download_at, revised_at, status, message, reasons)
SELECT sqlc.arg(run_id)::text::uuid, (d ->> 'repoId')::bigint, d ->> 'repository', d ->> 'package', d ->> 'version', d ->> 'path',
       NULLIF((d ->> 'versionId')::bigint, 0), NULLIF((d ->> 'itemId')::bigint, 0), (d ->> 'size')::bigint, (d ->> 'bytesFreed')::bigint,
       CASE WHEN (d ->> 'createdUs')::bigint = 0 THEN NULL ELSE to_timestamp((d ->> 'createdUs')::bigint / 1000000.0) END,
       CASE WHEN (d ->> 'lastDownloadUs')::bigint = 0 THEN NULL ELSE to_timestamp((d ->> 'lastDownloadUs')::bigint / 1000000.0) END,
       to_timestamp((d ->> 'revisedUs')::bigint / 1000000.0), d ->> 'status', NULLIF(d ->> 'message', ''), d -> 'reasons'
  FROM jsonb_array_elements(sqlc.arg(items)::text::jsonb) AS d;

-- name: CleanupRunItemsPage :many
-- One page of a run's items in their order, optionally of one status.
SELECT to_jsonb(i.*)::text AS doc
  FROM cleanup_run_items i
 WHERE i.run_id = sqlc.arg(run_id)::text::uuid AND i.seq > sqlc.arg(after_seq)::bigint
   AND (sqlc.arg(status)::text = '' OR i.status = sqlc.arg(status)::text)
 ORDER BY i.seq
 LIMIT sqlc.arg(max_rows)::int;

-- name: CleanupPackagesPage :many
-- One page of a repository's packages by id.
SELECT id, name
  FROM packages
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND id > sqlc.arg(after_id)::bigint
 ORDER BY id
 LIMIT sqlc.arg(max_rows)::int;

-- name: CleanupPackageLock :many
-- The package row locked for the removal of its versions; a writer of the package waits (the pattern of Q-OCI-71).
SELECT id, rev_seq FROM packages WHERE id = sqlc.arg(id)::bigint FOR UPDATE;

-- name: CleanupVersionUnits :many
-- The live versions of packages with what the conditions read: the stored order, the pre-release flag, the creation, the size of the
-- version's files, its lead item's path and its last download: the latest of its files', its lead item's and, for a version that names a
-- document by digest (an image's tag), of every item of the repository that holds that document (the manifest pulled by digest).
SELECT pv.id, pv.package_id, p.name, pv.version, pv.sort_key, pv.prerelease,
       (extract(epoch FROM pv.created_at) * 1000000)::bigint AS created_us,
       COALESCE(li.path, '')::text AS lead_path,
       COALESCE((SELECT sum(i.size) FROM items i WHERE i.version_id = pv.id AND i.kind = 'file' AND i.trashed_at IS NULL), 0)::bigint AS size,
       COALESCE((extract(epoch FROM GREATEST(
           (SELECT max(s.last_download_at) FROM items i JOIN item_download_stats s ON s.item_id = i.id WHERE i.version_id = pv.id),
           (SELECT s.last_download_at FROM item_download_stats s WHERE s.item_id = pv.lead_item_id),
           (SELECT max(s.last_download_at) FROM items i JOIN item_download_stats s ON s.item_id = i.id
             WHERE pv.document_sha256 IS NOT NULL AND i.blob_sha256 = pv.document_sha256 AND i.repo_id = p.repo_id)
       )) * 1000000)::bigint, 0)::bigint AS last_download_us
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
  LEFT JOIN items li ON li.id = pv.lead_item_id
 WHERE pv.package_id = ANY(sqlc.arg(package_ids)::bigint[]) AND pv.trashed_at IS NULL
 ORDER BY pv.package_id, pv.id;

-- name: CleanupFileUnits :many
-- One page of a repository's files by id, for a format whose unit is the file (no versions): what the conditions read.
SELECT i.id, i.path, COALESCE(i.size, 0)::bigint AS size, (extract(epoch FROM i.created_at) * 1000000)::bigint AS created_us,
       COALESCE((extract(epoch FROM s.last_download_at) * 1000000)::bigint, 0)::bigint AS last_download_us
  FROM items i
  LEFT JOIN item_download_stats s ON s.item_id = i.id
 WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.kind = 'file' AND i.trashed_at IS NULL AND NOT i.generated
   AND i.id > sqlc.arg(after_id)::bigint
   AND (cardinality(sqlc.arg(ids)::bigint[]) = 0 OR i.id = ANY(sqlc.arg(ids)::bigint[]))
 ORDER BY i.id
 LIMIT sqlc.arg(max_rows)::int;

-- name: CleanupVersionPaths :many
-- The files a version's removal takes: the items linked to it and its lead item. The execution removes these paths (pathsOf) and a file
-- carries its version's mark only when it is one of them (MarksOfItems, Q-STOR-815).
SELECT i.version_id::bigint AS version_id, i.path
  FROM items i
 WHERE i.version_id = ANY(sqlc.arg(ids)::bigint[]) AND i.kind = 'file' AND i.trashed_at IS NULL
UNION
SELECT pv.id AS version_id, i.path
  FROM package_versions pv
  JOIN items i ON i.id = pv.lead_item_id
 WHERE pv.id = ANY(sqlc.arg(ids)::bigint[]) AND i.trashed_at IS NULL;

-- name: CleanupVersionsFreed :many
-- Per version, the logical size of its content that no item outside the version holds: what its removal frees once collection ran.
SELECT v.id::bigint AS id,
       COALESCE((SELECT sum(x.size)
                   FROM (SELECT DISTINCT i.blob_sha256, i.size
                           FROM items i
                          WHERE i.version_id = v.id AND i.kind = 'file' AND i.trashed_at IS NULL
                            AND NOT EXISTS (SELECT 1 FROM items j
                                             WHERE j.blob_sha256 = i.blob_sha256 AND j.version_id IS DISTINCT FROM v.id)) x), 0)::bigint AS freed
  FROM unnest(sqlc.arg(ids)::bigint[]) AS v(id);

-- name: CleanupItemsFreed :many
-- Per file, its logical size when no other item holds its content.
-- trash: an item in the trash holds its content as a live one does (R-STOR-022).
SELECT i.id, CASE WHEN EXISTS (SELECT 1 FROM items j WHERE j.blob_sha256 = i.blob_sha256 AND j.id <> i.id) THEN 0
                  ELSE COALESCE(i.size, 0) END::bigint AS freed
  FROM items i
 WHERE i.id = ANY(sqlc.arg(ids)::bigint[]);

-- The recipe revisions of a Conan version (formats/conan.md R-CONAN-027, Q-CONAN-10510): the unit of a rule that keeps the newest
-- revisions of each version. A revision is named by the item of its manifest, which a held revision has; its files are its own and those of
-- the binaries built from it, the rows of its revision text.

-- name: CleanupRevisionUnits :many
-- The recipe revisions packages hold, with what the conditions read: the version's order and pre-release flag, the revision's time, when
-- its manifest was stored, the size of its files and the last download of any of them.
SELECT mi.id AS item_id, pv.id AS version_id, p.id AS package_id, p.name, pv.version, pv.sort_key, pv.prerelease, mi.path,
       (extract(epoch FROM mi.created_at) * 1000000)::bigint AS created_us, (extract(epoch FROM r.revised_at) * 1000000)::bigint AS revised_us,
       COALESCE(s.size, 0)::bigint AS size, COALESCE((extract(epoch FROM s.last_download_at) * 1000000)::bigint, 0)::bigint AS last_download_us
  FROM packages p
  JOIN package_versions pv ON pv.package_id = p.id AND pv.trashed_at IS NULL
  JOIN conan_revisions r ON r.repo_id = p.repo_id AND r.name = p.name COLLATE "C" AND r.version = pv.version COLLATE "C"
                        AND r.package_id = '' AND r.state = 'complete'
  JOIN conan_files m ON m.revision_id = r.id AND m.path = sqlc.arg(manifest)::text
  JOIN items mi ON mi.id = m.item_id AND mi.trashed_at IS NULL
 CROSS JOIN LATERAL (
       SELECT sum(i.size) AS size, max(d.last_download_at) AS last_download_at
         FROM conan_revisions b
         JOIN conan_files f ON f.revision_id = b.id
         JOIN items i ON i.id = f.item_id AND i.trashed_at IS NULL
         LEFT JOIN item_download_stats d ON d.item_id = i.id
        WHERE b.repo_id = r.repo_id AND b.name = r.name AND b.version = r.version AND b.rrev = r.rrev) s
 WHERE p.id = ANY(sqlc.arg(package_ids)::bigint[])
 ORDER BY p.id, mi.id;

-- name: CleanupRevisionPaths :many
-- The files the removal of recipe revisions takes, each revision by its manifest's item.
SELECT m.item_id, i.path
  FROM conan_files m
  JOIN conan_revisions r ON r.id = m.revision_id
  JOIN conan_revisions b ON b.repo_id = r.repo_id AND b.name = r.name AND b.version = r.version AND b.rrev = r.rrev
  JOIN conan_files f ON f.revision_id = b.id
  JOIN items i ON i.id = f.item_id AND i.trashed_at IS NULL
 WHERE m.item_id = ANY(sqlc.arg(ids)::bigint[])
 ORDER BY m.item_id, i.path;

-- name: CleanupRevisionsFreed :many
-- Per recipe revision, by its manifest's item, the logical size of its content that no item outside it holds.
-- trash: an item in the trash holds its content as a live one does (R-STOR-022).
WITH taken AS (
    SELECT m.item_id AS id, i.id AS item_id, i.blob_sha256, i.size
      FROM conan_files m
      JOIN conan_revisions r ON r.id = m.revision_id
      JOIN conan_revisions b ON b.repo_id = r.repo_id AND b.name = r.name AND b.version = r.version AND b.rrev = r.rrev
      JOIN conan_files f ON f.revision_id = b.id
      JOIN items i ON i.id = f.item_id AND i.trashed_at IS NULL
     WHERE m.item_id = ANY(sqlc.arg(ids)::bigint[]))
SELECT x.id, COALESCE(sum(x.size), 0)::bigint AS freed
  FROM (SELECT DISTINCT t.id, t.blob_sha256, t.size
          FROM taken t
         WHERE NOT EXISTS (SELECT 1 FROM items j
                            WHERE j.blob_sha256 = t.blob_sha256
                              AND NOT EXISTS (SELECT 1 FROM taken u WHERE u.id = t.id AND u.item_id = j.id))) x
 GROUP BY x.id;

-- name: CleanupMarksInsert :execrows
-- Marks of a run, a JSON array of {"id", "versionId", "itemId", "entryId", "executeUs"}; a unit the rule has marked already keeps its
-- mark. entryId is a remote OCI repository's cached tag (Q-OCI-342).
INSERT INTO cleanup_marks (id, rule_id, repo_id, version_id, item_id, entry_id, run_id, marked_at, execute_at)
SELECT (d ->> 'id')::uuid, sqlc.arg(rule_id)::text::uuid, sqlc.arg(repo_id)::bigint, NULLIF((d ->> 'versionId')::bigint, 0),
       NULLIF((d ->> 'itemId')::bigint, 0), NULLIF((d ->> 'entryId')::bigint, 0), sqlc.arg(run_id)::text::uuid,
       to_timestamp(sqlc.arg(now_us)::bigint / 1000000.0),
       CASE WHEN (d ->> 'executeUs')::bigint = 0 THEN NULL ELSE to_timestamp((d ->> 'executeUs')::bigint / 1000000.0) END
  FROM jsonb_array_elements(sqlc.arg(marks)::text::jsonb) AS d
ON CONFLICT DO NOTHING;

-- name: CleanupMarksDeleteUnits :execrows
-- A rule's marks of the given units go: they no longer match, or they were removed.
DELETE FROM cleanup_marks
 WHERE rule_id = sqlc.arg(rule_id)::text::uuid
   AND (version_id = ANY(sqlc.arg(version_ids)::bigint[]) OR item_id = ANY(sqlc.arg(item_ids)::bigint[])
        OR entry_id = ANY(sqlc.arg(entry_ids)::bigint[]));

-- name: CleanupMarksOfUnits :many
-- A rule's marks of the given units, with their times; a cached tag's (entry_id) by the negative id of its entry, as the listing names
-- it (Q-OCI-342).
SELECT COALESCE(version_id, -entry_id, 0)::bigint AS version_id, COALESCE(item_id, 0)::bigint AS item_id,
       COALESCE((extract(epoch FROM execute_at) * 1000000)::bigint, 0)::bigint AS execute_us
  FROM cleanup_marks
 WHERE rule_id = sqlc.arg(rule_id)::text::uuid
   AND (version_id = ANY(sqlc.arg(version_ids)::bigint[]) OR item_id = ANY(sqlc.arg(item_ids)::bigint[])
        OR entry_id = ANY(sqlc.arg(entry_ids)::bigint[]));

-- name: CleanupExceptionsOfUnits :many
-- A rule's exceptions among the given units; a cached tag's by the negative id of its entry. A kept revision is answered for its version
-- too, by of_version_id: a rule that selected revisions when the person kept it may select versions now.
SELECT COALESCE(e.version_id, -e.entry_id, 0)::bigint AS version_id, COALESCE(e.item_id, 0)::bigint AS item_id,
       COALESCE(i.version_id, 0)::bigint AS of_version_id
  FROM cleanup_exceptions e
  LEFT JOIN items i ON i.id = e.item_id AND i.trashed_at IS NULL
 WHERE e.rule_id = sqlc.arg(rule_id)::text::uuid
   AND (e.version_id = ANY(sqlc.arg(version_ids)::bigint[]) OR e.item_id = ANY(sqlc.arg(item_ids)::bigint[])
        OR e.entry_id = ANY(sqlc.arg(entry_ids)::bigint[]) OR i.version_id = ANY(sqlc.arg(version_ids)::bigint[]));

-- name: CleanupMarksDeleteRule :execrows
-- Every mark of a rule goes: its unit changed between versions and revisions, so no run of it would decide on them again.
DELETE FROM cleanup_marks WHERE rule_id = sqlc.arg(rule_id)::text::uuid;

-- name: CleanupMarkedPackages :many
-- The packages of a rule's marks in a repository whose time came (every mark, with all set: the button), by package id: a version's
-- package, the image name of a remote OCI repository's cached tag (Q-OCI-342), or the package of a Conan revision (Q-CONAN-10510).
SELECT x.package_id::bigint AS package_id
  FROM (SELECT pv.package_id
          FROM cleanup_marks m
          JOIN package_versions pv ON pv.id = m.version_id
         WHERE m.rule_id = sqlc.arg(rule_id)::text::uuid AND m.repo_id = sqlc.arg(repo_id)::bigint
           AND (sqlc.arg(all_marks)::bool OR m.execute_at <= to_timestamp(sqlc.arg(now_us)::bigint / 1000000.0))
        UNION
        SELECT p.id
          FROM cleanup_marks m
          JOIN remote_cache_entries e ON e.id = m.entry_id
          JOIN packages p ON p.repo_id = e.repo_id AND p.name = e.tag_name
         WHERE m.rule_id = sqlc.arg(rule_id)::text::uuid AND m.repo_id = sqlc.arg(repo_id)::bigint
           AND (sqlc.arg(all_marks)::bool OR m.execute_at <= to_timestamp(sqlc.arg(now_us)::bigint / 1000000.0))
        UNION
        SELECT p.id
          FROM cleanup_marks m
          JOIN conan_files f ON f.item_id = m.item_id
          JOIN conan_revisions r ON r.id = f.revision_id
          JOIN packages p ON p.repo_id = r.repo_id AND p.name = r.name
         WHERE m.rule_id = sqlc.arg(rule_id)::text::uuid AND m.repo_id = sqlc.arg(repo_id)::bigint
           AND (sqlc.arg(all_marks)::bool OR m.execute_at <= to_timestamp(sqlc.arg(now_us)::bigint / 1000000.0))) x
 WHERE x.package_id > sqlc.arg(after_id)::bigint
 ORDER BY x.package_id
 LIMIT sqlc.arg(max_rows)::int;

-- name: CleanupMarkedItems :many
-- The files of a rule's marks in a repository whose time came, by item id.
SELECT m.item_id::bigint AS item_id
  FROM cleanup_marks m
 WHERE m.rule_id = sqlc.arg(rule_id)::text::uuid AND m.repo_id = sqlc.arg(repo_id)::bigint AND m.item_id IS NOT NULL
   AND (sqlc.arg(all_marks)::bool OR m.execute_at <= to_timestamp(sqlc.arg(now_us)::bigint / 1000000.0))
   AND m.item_id > sqlc.arg(after_id)::bigint
 ORDER BY m.item_id
 LIMIT sqlc.arg(max_rows)::int;

-- name: CleanupMarkedRepos :many
-- The repositories a rule holds marks in.
SELECT DISTINCT repo_id FROM cleanup_marks WHERE rule_id = sqlc.arg(rule_id)::text::uuid ORDER BY repo_id;

-- name: CleanupMarksPage :many
-- One page of a rule's marks, oldest first, with what a list shows of each.
-- trash: a marked item is named by its path whether or not it went to the trash since.
SELECT m.id::text AS id, m.repo_id, COALESCE(m.version_id, -m.entry_id, 0)::bigint AS version_id, COALESCE(m.item_id, 0)::bigint AS item_id,
       COALESCE(p.name, cr.name, i.path, ce.tag_name, '')::text AS package, COALESCE(pv.version, cr.version, ce.tag, '')::text AS version,
       COALESCE((extract(epoch FROM cr.revised_at) * 1000000)::bigint, 0)::bigint AS revised_us,
       (extract(epoch FROM m.marked_at) * 1000000)::bigint AS marked_us,
       COALESCE((extract(epoch FROM m.execute_at) * 1000000)::bigint, 0)::bigint AS execute_us
  FROM cleanup_marks m
  LEFT JOIN package_versions pv ON pv.id = m.version_id
  LEFT JOIN packages p ON p.id = pv.package_id
  LEFT JOIN items i ON i.id = m.item_id
  LEFT JOIN conan_files cf ON cf.item_id = m.item_id
  LEFT JOIN conan_revisions cr ON cr.id = cf.revision_id
  LEFT JOIN remote_cache_entries ce ON ce.id = m.entry_id
 WHERE m.rule_id = sqlc.arg(rule_id)::text::uuid
   AND (sqlc.arg(repo_id)::bigint = 0 OR m.repo_id = sqlc.arg(repo_id)::bigint)
   AND (sqlc.arg(after_us)::bigint = 0
        OR (m.marked_at, m.id) > (to_timestamp(sqlc.arg(after_us)::bigint / 1000000.0), sqlc.arg(after_id)::text::uuid))
 ORDER BY m.marked_at, m.id
 LIMIT sqlc.arg(max_rows)::int;

-- name: CleanupMarkCount :one
-- A rule's marks, of one repository or of all with 0.
SELECT count(*)::bigint AS n FROM cleanup_marks
 WHERE rule_id = sqlc.arg(rule_id)::text::uuid AND (sqlc.arg(repo_id)::bigint = 0 OR repo_id = sqlc.arg(repo_id));

-- name: CleanupMarksCountAll :one
-- Every mark of the installation, for the gauge quader_cleanup_versions_marked.
SELECT count(*)::bigint AS n FROM cleanup_marks;

-- name: CleanupMarkGet :many
-- One mark with its rule's key and scope and what it marks.
-- trash: a marked item is named by its path whether or not it went to the trash since.
SELECT m.id::text AS id, m.rule_id::text AS rule_id, r.key AS rule_key, COALESCE(r.repo_id, 0)::bigint AS rule_repo_id, m.repo_id,
       COALESCE(m.version_id, -m.entry_id, 0)::bigint AS version_id, COALESCE(m.item_id, 0)::bigint AS item_id,
       COALESCE(p.name, cr.name, ce.tag_name, '')::text AS package, COALESCE(pv.version, cr.version, ce.tag, '')::text AS version,
       COALESCE(li.path, i.path, ce.path, '')::text AS path
  FROM cleanup_marks m
  JOIN cleanup_rules r ON r.id = m.rule_id
  LEFT JOIN package_versions pv ON pv.id = m.version_id
  LEFT JOIN packages p ON p.id = pv.package_id
  LEFT JOIN items li ON li.id = pv.lead_item_id
  LEFT JOIN items i ON i.id = m.item_id
  LEFT JOIN conan_files cf ON cf.item_id = m.item_id
  LEFT JOIN conan_revisions cr ON cr.id = cf.revision_id
  LEFT JOIN remote_cache_entries ce ON ce.id = m.entry_id
 WHERE m.id = sqlc.arg(id)::text::uuid;

-- name: CleanupMarkDelete :execrows
DELETE FROM cleanup_marks WHERE id = sqlc.arg(id)::text::uuid;

-- name: CleanupMarksOfVersions :many
-- The marks of versions, for their reads (the badge "deletion scheduled"): the rule's key and scope, the marked repository and the
-- times. A remote OCI repository's cached tag is asked and answered by the negative id of its entry, as the listing names it (Q-OCI-342).
SELECT COALESCE(m.version_id, -m.entry_id)::bigint AS version_id, m.id::text AS id, m.repo_id, r.key AS rule_key,
       COALESCE(r.repo_id, 0)::bigint AS rule_repo_id,
       (extract(epoch FROM m.marked_at) * 1000000)::bigint AS marked_us,
       COALESCE((extract(epoch FROM m.execute_at) * 1000000)::bigint, 0)::bigint AS execute_us
  FROM cleanup_marks m
  JOIN cleanup_rules r ON r.id = m.rule_id
 WHERE m.version_id = ANY(sqlc.arg(ids)::bigint[])
    OR m.entry_id = ANY(SELECT -x FROM unnest(sqlc.arg(ids)::bigint[]) AS x WHERE x < 0)
 ORDER BY 1, m.execute_at NULLS LAST, m.marked_at;

-- name: CleanupMarksOfRevisions :many
-- The marks of the recipe revisions of Conan versions (Q-CONAN-10510), for a version's read: each by its version and its revision, from the
-- item of the revision's manifest a mark names; the rest as CleanupMarksOfVersions reads a version's.
SELECT i.version_id::bigint AS version_id, v.rrev::text AS revision, m.id::text AS id, m.repo_id, r.key AS rule_key,
       COALESCE(r.repo_id, 0)::bigint AS rule_repo_id,
       (extract(epoch FROM m.marked_at) * 1000000)::bigint AS marked_us,
       COALESCE((extract(epoch FROM m.execute_at) * 1000000)::bigint, 0)::bigint AS execute_us
  FROM items i
  JOIN cleanup_marks m ON m.item_id = i.id
  JOIN cleanup_rules r ON r.id = m.rule_id
  JOIN conan_files f ON f.item_id = i.id
  JOIN conan_revisions v ON v.id = f.revision_id
 WHERE i.version_id = ANY(sqlc.arg(ids)::bigint[]) AND i.trashed_at IS NULL
 ORDER BY i.version_id, v.rrev, m.execute_at NULLS LAST, m.marked_at;

-- name: CleanupMarksOfItems :many
-- The marks that may delete files, for a file's read and a folder's rows (the badge "deletion scheduled"), one statement for all of them:
-- a file's own, which a rule of a format without versions sets, that of the Conan recipe revision a file goes with (Q-CONAN-10510), and the
-- mark of the version a file belongs to (items.version_id, Q-STOR-803) with the version's package and name; the rule's key and scope, the
-- marked repository and the times. A version's mark is a
-- candidate: the caller keeps it only on a file CleanupVersionPaths names for the version, what the execution removes (Q-STOR-815).
SELECT i.id AS item_id, i.path, m.id::text AS id, m.repo_id, r.key AS rule_key, COALESCE(r.repo_id, 0)::bigint AS rule_repo_id,
       (extract(epoch FROM m.marked_at) * 1000000)::bigint AS marked_us,
       COALESCE((extract(epoch FROM m.execute_at) * 1000000)::bigint, 0)::bigint AS execute_us,
       COALESCE(m.version_id, 0)::bigint AS version_id, COALESCE((p.name COLLATE "C")::text, '')::text AS package,
       COALESCE(p.display_name, '')::text AS display_name, COALESCE(pv.display_version, '')::text AS version
  FROM items i
 CROSS JOIN LATERAL (
       SELECT c.* FROM cleanup_marks c WHERE c.item_id = i.id
       UNION ALL
       SELECT c.* FROM cleanup_marks c WHERE c.version_id = i.version_id
       UNION ALL
       SELECT c.*
         FROM conan_files f
         JOIN conan_revisions b ON b.id = f.revision_id
         JOIN conan_revisions r ON r.repo_id = b.repo_id AND r.name = b.name AND r.version = b.version AND r.rrev = b.rrev AND r.package_id = ''
         JOIN conan_files l ON l.revision_id = r.id AND l.item_id <> i.id
         JOIN cleanup_marks c ON c.item_id = l.item_id
        WHERE f.item_id = i.id) m
  JOIN cleanup_rules r ON r.id = m.rule_id
  LEFT JOIN package_versions pv ON pv.id = m.version_id
  LEFT JOIN packages p ON p.id = pv.package_id
 WHERE i.id = ANY(sqlc.arg(ids)::bigint[]) AND i.trashed_at IS NULL
 ORDER BY i.id, m.execute_at NULLS LAST, m.marked_at;

-- name: CleanupExceptionInsert :execrows
-- A person kept a unit against a rule; a unit kept already stays as it was.
INSERT INTO cleanup_exceptions (id, rule_id, repo_id, version_id, item_id, entry_id, created_at, created_by)
VALUES (sqlc.arg(id)::text::uuid, sqlc.arg(rule_id)::text::uuid, sqlc.arg(repo_id)::bigint, NULLIF(sqlc.arg(version_id)::bigint, 0),
        NULLIF(sqlc.arg(item_id)::bigint, 0), NULLIF(sqlc.arg(entry_id)::bigint, 0), to_timestamp(sqlc.arg(now_us)::bigint / 1000000.0),
        NULLIF(sqlc.arg(actor)::text, '')::uuid)
ON CONFLICT DO NOTHING;

-- name: CleanupExceptionsPage :many
-- One page of a rule's exceptions, newest first.
-- trash: an excepted item is named by its path whether or not it went to the trash since.
SELECT e.id::text AS id, e.repo_id, COALESCE(e.version_id, -e.entry_id, 0)::bigint AS version_id, COALESCE(e.item_id, 0)::bigint AS item_id,
       COALESCE(p.name, cr.name, i.path, ce.tag_name, '')::text AS package, COALESCE(pv.version, cr.version, ce.tag, '')::text AS version,
       COALESCE((extract(epoch FROM cr.revised_at) * 1000000)::bigint, 0)::bigint AS revised_us,
       (extract(epoch FROM e.created_at) * 1000000)::bigint AS created_us, COALESCE(e.created_by::text, '')::text AS created_by
  FROM cleanup_exceptions e
  LEFT JOIN package_versions pv ON pv.id = e.version_id
  LEFT JOIN packages p ON p.id = pv.package_id
  LEFT JOIN items i ON i.id = e.item_id
  LEFT JOIN conan_files cf ON cf.item_id = e.item_id
  LEFT JOIN conan_revisions cr ON cr.id = cf.revision_id
  LEFT JOIN remote_cache_entries ce ON ce.id = e.entry_id
 WHERE e.rule_id = sqlc.arg(rule_id)::text::uuid
   AND (sqlc.arg(after_us)::bigint = 0
        OR (e.created_at, e.id) < (to_timestamp(sqlc.arg(after_us)::bigint / 1000000.0), sqlc.arg(after_id)::text::uuid))
 ORDER BY e.created_at DESC, e.id DESC
 LIMIT sqlc.arg(max_rows)::int;

-- name: CleanupExceptionDelete :execrows
DELETE FROM cleanup_exceptions WHERE id = sqlc.arg(id)::text::uuid AND rule_id = sqlc.arg(rule_id)::text::uuid;

-- A remote OCI or Ollama repository's cached tags (formats/oci.md R-OCI-036, Q-OCI-342; formats/ollama.md Q-OLL-64): a rule's unit
-- there is a tag the repository lists, a metadata cache entry `<name>/_tags/<tag>` with no version row, named by the negative id of its
-- entry as the listing names it. Its removal is the cache's: the entry, and the manifests and blobs of its image no other cached tag of
-- the name reaches (internal/cleanup cachedtags.go).

-- name: CleanupCachedTagUnits :many
-- The tags of names a remote OCI or Ollama repository lists (the views oci_remote_tags and ollama_remote_tags: fetched by a client, or
-- the repository is a mirror, never an attachment tag; a package is of one repository, so one branch answers) with what the conditions
-- read: the tag's order, its fetch date where a version's creation stands, its entry's path and document, and its last download: the
-- latest of the repository's items that hold the document (the manifest pulled by the tag or by its digest, Q-OCI-222).
SELECT t.id::bigint AS id, t.package_id::bigint AS package_id, t.name::text AS name, t.version::text AS version, t.sort_key::bytea AS sort_key,
       COALESCE(t.prerelease, false)::boolean AS prerelease, (extract(epoch FROM t.created_at) * 1000000)::bigint AS created_us,
       e.path::text AS lead_path, e.blob_sha256 AS digest,
       COALESCE((extract(epoch FROM (SELECT max(s.last_download_at)
                                        FROM items i JOIN item_download_stats s ON s.item_id = i.id
                                       WHERE i.repo_id = e.repo_id AND i.blob_sha256 = e.blob_sha256
                                         AND i.trashed_at IS NULL)) * 1000000)::bigint, 0)::bigint AS last_download_us
  FROM (SELECT o.id, o.package_id, o.name, o.version, o.sort_key, o.prerelease, o.created_at FROM oci_remote_tags o
         WHERE o.package_id = ANY(sqlc.arg(package_ids)::bigint[])
        UNION ALL
        SELECT l.id, l.package_id, l.name, l.version, l.sort_key, l.prerelease, l.created_at FROM ollama_remote_tags l
         WHERE l.package_id = ANY(sqlc.arg(package_ids)::bigint[])) t
  JOIN remote_cache_entries e ON e.id = -t.id
 ORDER BY t.package_id, t.id;

-- name: CleanupCachedTagEntries :many
-- Every tag entry of the image names, listed or not (a HEAD's, an attachment tag's, one the upstream deleted, each variant): the roots
-- that keep the content of their image cached.
SELECT e.id::bigint AS id, e.tag_name::text AS name, e.tag::text AS tag, e.path::text AS path, e.blob_sha256 AS digest
  FROM remote_cache_entries e
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.tag_name = ANY(sqlc.arg(names)::text[]) AND e.kind = 'metadata'
 ORDER BY e.id;

-- name: CleanupCachedManifests :many
-- The manifest rows of the names with their subject (an OCI referrer's), and the references each names: `manifest` an OCI index's child
-- or an Ollama list's (`child`, a model stored as a blob of the name, Q-OLL-8), `blob` a config or a layer. A repository is of one
-- format, so one branch answers.
SELECT m.name::text AS name, m.digest, COALESCE(m.subject, '\x'::bytea)::bytea AS subject, COALESCE(r.target, '\x'::bytea)::bytea AS target,
       COALESCE(r.kind, '')::text AS kind
  FROM oci_manifests m
  LEFT JOIN oci_references r ON r.repo_id = m.repo_id AND r.name = m.name AND r.manifest = m.digest
 WHERE m.repo_id = sqlc.arg(repo_id)::bigint AND m.name = ANY(sqlc.arg(names)::text[])
UNION ALL
SELECT m.name::text, m.digest, '\x'::bytea, COALESCE(r.target, '\x'::bytea)::bytea,
       (CASE r.kind WHEN 'child' THEN 'manifest' ELSE COALESCE(r.kind, '') END)::text
  FROM ollama_manifests m
  LEFT JOIN ollama_references r ON r.repo_id = m.repo_id AND r.name = m.name AND r.manifest = m.digest
 WHERE m.repo_id = sqlc.arg(repo_id)::bigint AND m.name = ANY(sqlc.arg(names)::text[])
 ORDER BY 1, 2, 4;

-- name: CleanupCachedItems :many
-- The live manifest and blob items of the image names with what their removal frees: shared is set when another item, or a cache entry
-- other than an entry of the image name's own tags, holds the content; kept when an examination row names the path or the content is the
-- image scanning's database in use, which the cache's own eviction never removes (R-STOR-045, R-CUR-016).
WITH folders AS (
  SELECT n || '/_manifests' AS folder FROM unnest(sqlc.arg(names)::text[]) AS n
  UNION ALL
  SELECT n || '/_blobs' FROM unnest(sqlc.arg(names)::text[]) AS n
), examined AS (
  SELECT DISTINCT unnest(x.files) AS path FROM remote_examinations x WHERE x.repo_id = sqlc.arg(repo_id)::bigint
)
SELECT i.id, i.path::text AS path, i.blob_sha256 AS digest, COALESCE(i.size, 0)::bigint AS size,
       (EXISTS (SELECT 1 FROM items j WHERE j.blob_sha256 = i.blob_sha256 AND j.id <> i.id)
        OR EXISTS (SELECT 1 FROM remote_cache_entries x
                    WHERE x.blob_sha256 = i.blob_sha256 AND x.item_id IS DISTINCT FROM i.id
                      AND NOT (x.repo_id = i.repo_id AND x.kind = 'metadata' AND x.tag_name IS NOT NULL
                               AND x.tag_name || '/_manifests' = i.parent_path)))::boolean AS shared,
       (EXISTS (SELECT 1 FROM examined x WHERE x.path = i.path) OR vuln_image_database_in_use(i.blob_sha256))::boolean AS kept
  FROM items i
 WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.parent_path IN (SELECT folder FROM folders)
   AND i.kind = 'file' AND i.trashed_at IS NULL
 ORDER BY i.path;

-- name: CleanupCachedOllamaManifestsDelete :execrows
-- The rows of the manifests a removal of an Ollama remote's tags takes, with their references: the format's storage hook keeps a
-- remote's rows (it is a local repository's, formats/ollama.md R-OLL-005), so the removal that takes their items drops them (Q-OLL-64).
DELETE FROM ollama_manifests
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND digest = ANY(sqlc.arg(digests)::bytea[]);

-- name: CleanupCachedTagsDelete :execrows
-- The tag entries a removal takes, every variant of each, in the transaction that removes their images' items; their marks and
-- exceptions go with them (00278), and the trigger of the table releases each document's blob for R-STOR-024.
DELETE FROM remote_cache_entries
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND kind = 'metadata' AND id = ANY(sqlc.arg(ids)::bigint[]);
