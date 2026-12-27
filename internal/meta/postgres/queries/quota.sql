-- The storage quotas (storage.md R-STOR-029, R-STOR-049; internal/quota). A figure is the gross size of R-STOR-049: the folded
-- repository_usage rows plus the deltas the fold has not taken yet (storage_usage_deltas_repo, 00203), read in one statement so that
-- one snapshot covers both and a concurrent fold neither hides a stored file nor counts it twice (as MirrorUsage). IDs travel as text.

-- name: QuotaAdmission :one
-- The figures one upload's admission decides on, in one round trip (R-STOR-029): the repository's gross size, the project's quota
-- (0 when it has none) and, only when it has one, the project's gross size, the sum over its repositories (those being deleted
-- included), one primary-key read and one index probe of the deltas per repository. A repo_id of 0 reads the project alone. The
-- capacity guard's figures ride along: the installation's folded physical bytes (its deltas have no index; the fold lags by
-- storage.usage.fold_interval) and the administrator's levels ('' when never set), two primary-key reads.
SELECT (COALESCE((SELECT u.logical_bytes FROM repository_usage u WHERE u.repo_id = sqlc.arg(repo_id)::bigint), 0)
      + COALESCE((SELECT sum(d.logical_bytes) FROM storage_usage_deltas d WHERE d.repo_id = sqlc.arg(repo_id)::bigint), 0))::bigint
       AS repo_used,
       COALESCE(q.quota_bytes, 0)::bigint AS project_quota,
       (CASE WHEN q.quota_bytes IS NULL THEN 0
             ELSE (SELECT COALESCE(sum(COALESCE(u.logical_bytes, 0)
                        + COALESCE((SELECT sum(d.logical_bytes) FROM storage_usage_deltas d WHERE d.repo_id = r.id), 0)), 0)
                     FROM repositories r LEFT JOIN repository_usage u ON u.repo_id = r.id
                    WHERE r.project_id = q.project_id)
        END)::bigint AS project_used,
       COALESCE((SELECT t.physical_bytes FROM storage_usage_totals t WHERE t.id = 1), 0)::bigint AS physical_used,
       COALESCE((SELECT s.value::text FROM system_state s WHERE s.key = 'storage_capacity'), '')::text AS capacity_levels
  FROM (SELECT 1) AS one
  LEFT JOIN project_storage_quota q ON q.project_id = sqlc.arg(project_id)::text::uuid;

-- name: CapacityAdmission :one
-- The capacity guard's figures alone, for a remote's cache fill (R-STOR-029, P10 of #68): the folded physical bytes and the
-- administrator's levels ('' when never set); two primary-key reads.
SELECT COALESCE((SELECT t.physical_bytes FROM storage_usage_totals t WHERE t.id = 1), 0)::bigint AS physical_used,
       COALESCE((SELECT s.value::text FROM system_state s WHERE s.key = 'storage_capacity'), '')::text AS capacity_levels;

-- name: ProjectGrossBytes :one
-- A project's gross size, the figure its quota is measured against, whether it has a quota or not, and the part of it its remote
-- repositories' caches hold, which a quota never refuses (the owner's O1 of #68, R-STOR-029).
SELECT COALESCE(sum(g.bytes), 0)::bigint AS used,
       COALESCE(sum(g.bytes) FILTER (WHERE g.class = 'remote'), 0)::bigint AS cached
  FROM (SELECT r.class, COALESCE(u.logical_bytes, 0)
             + COALESCE((SELECT sum(d.logical_bytes) FROM storage_usage_deltas d WHERE d.repo_id = r.id), 0) AS bytes
          FROM repositories r LEFT JOIN repository_usage u ON u.repo_id = r.id
         WHERE r.project_id = sqlc.arg(project_id)::text::uuid) AS g;

-- name: ProjectStorageQuota :many
-- A project's quota; no row is none. :many, so the caller never meets the driver's no-rows error.
SELECT quota_bytes, version, updated_at, COALESCE(updated_by::text, '')::text AS updated_by
  FROM project_storage_quota WHERE project_id = sqlc.arg(project_id)::text::uuid;

-- name: UpsertProjectStorageQuota :execrows
-- Sets or replaces a project's quota; version 0 creates, any other replaces when it matches.
INSERT INTO project_storage_quota (project_id, quota_bytes, updated_by)
VALUES (sqlc.arg(project_id)::text::uuid, sqlc.arg(quota_bytes)::bigint, NULLIF(sqlc.arg(actor)::text, '')::uuid)
ON CONFLICT (project_id) DO UPDATE
   SET quota_bytes = EXCLUDED.quota_bytes, version = project_storage_quota.version + 1, updated_at = now(),
       updated_by = EXCLUDED.updated_by
 WHERE project_storage_quota.version = sqlc.arg(version)::bigint;

-- name: DeleteProjectStorageQuota :execrows
DELETE FROM project_storage_quota WHERE project_id = sqlc.arg(project_id)::text::uuid AND version = sqlc.arg(version)::bigint;

-- name: QuotaWatchRepositories :many
-- The repositories with a quota (the member storage.quota of their document) and their gross size, for the task quota-watch.
SELECT r.id::text AS id, (p.key || '/' || r.key)::text AS name, p.key AS project_key,
       (r.config -> 'storage' ->> 'quota')::numeric::bigint AS quota_bytes,
       (COALESCE(u.logical_bytes, 0)
      + COALESCE((SELECT sum(d.logical_bytes) FROM storage_usage_deltas d WHERE d.repo_id = r.id), 0))::bigint AS used
  FROM repositories r
  JOIN project p ON p.id = r.project_id
  LEFT JOIN repository_usage u ON u.repo_id = r.id
 WHERE jsonb_typeof(r.config -> 'storage' -> 'quota') = 'number';

-- name: QuotaWatchProjects :many
-- The projects with a quota and their gross size, for the task quota-watch.
SELECT q.project_id::text AS id, p.key, q.quota_bytes,
       (SELECT COALESCE(sum(COALESCE(u.logical_bytes, 0)
             + COALESCE((SELECT sum(d.logical_bytes) FROM storage_usage_deltas d WHERE d.repo_id = r.id), 0)), 0)
          FROM repositories r LEFT JOIN repository_usage u ON u.repo_id = r.id
         WHERE r.project_id = q.project_id)::bigint AS used
  FROM project_storage_quota q
  JOIN project p ON p.id = q.project_id;

-- name: StorageLimitStates :many
SELECT scope, scope_id FROM storage_limit_state;

-- name: StorageLimitReached :execrows
-- One row per scope at its limit; the run that inserts it writes the event.
INSERT INTO storage_limit_state (scope, scope_id) VALUES (sqlc.arg(scope)::text, sqlc.arg(scope_id)::text)
ON CONFLICT (scope, scope_id) DO NOTHING;

-- name: StorageLimitCleared :execrows
-- The run that deletes the row writes the event.
DELETE FROM storage_limit_state WHERE scope = sqlc.arg(scope)::text AND scope_id = sqlc.arg(scope_id)::text;

-- name: RepositoryScheduledBytes :one
-- The gross bytes the repository's scheduled deletions would free (storage.md R-STOR-041, R-STOR-029): the untrashed files of the
-- versions and files its cleanup rules hold marked, a marked Conan revision's with its binaries' (Q-CONAN-10510), and the manifest item
-- a marked cached tag of a remote OCI or Ollama repository names,
-- as a local tag's mark counts its tag item (Q-STOR-802); each file once, through the marks' and the items' indexes.
SELECT COALESCE(sum(i.size), 0)::bigint AS bytes
  FROM items i
 WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.kind = 'file' AND i.trashed_at IS NULL
   AND (i.id IN (SELECT m.item_id FROM cleanup_marks m WHERE m.repo_id = sqlc.arg(repo_id)::bigint AND m.item_id IS NOT NULL)
     OR i.version_id IN (SELECT m.version_id FROM cleanup_marks m WHERE m.repo_id = sqlc.arg(repo_id)::bigint AND m.version_id IS NOT NULL)
     OR i.id IN (SELECT f.item_id
                   FROM cleanup_marks m
                   JOIN conan_files l ON l.item_id = m.item_id
                   JOIN conan_revisions r ON r.id = l.revision_id
                   JOIN conan_revisions b ON b.repo_id = r.repo_id AND b.name = r.name AND b.version = r.version AND b.rrev = r.rrev
                   JOIN conan_files f ON f.revision_id = b.id
                  WHERE m.repo_id = sqlc.arg(repo_id)::bigint AND m.item_id IS NOT NULL)
     OR i.path IN (SELECT e.tag_name || '/_manifests/sha256:' || encode(e.blob_sha256, 'hex')
                     FROM cleanup_marks m JOIN remote_cache_entries e ON e.id = m.entry_id
                    WHERE m.repo_id = sqlc.arg(repo_id)::bigint AND m.entry_id IS NOT NULL));

-- name: CapacityStateRecorded :many
-- The capacity guard's state quota-watch last recorded ('warning', 'limit' or 'none'); no row is none. :many, so the caller never
-- meets the driver's no-rows error.
SELECT (value #>> '{}')::text AS state FROM system_state WHERE key = 'storage_capacity_state';

-- name: CapacityStateSwap :execrows
-- Records the capacity guard's new state when the recorded one is still the one the run read (R-STOR-029): the run that changes the
-- row writes the transition's event, so two runs at once record nothing twice. A key never written is the state none.
INSERT INTO system_state (key, value) VALUES ('storage_capacity_state', to_jsonb(sqlc.arg(next)::text))
ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()
 WHERE system_state.value #>> '{}' = sqlc.arg(prev)::text;
