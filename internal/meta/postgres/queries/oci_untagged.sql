-- The retention of untagged manifests in local OCI repositories (formats/oci.md R-OCI-018, R-OCI-019; migration 00206): the task
-- oci-sweep reads the manifest graph of one image name under the lock of its package row, marks what no tag reaches, clears the mark of
-- what a tag reaches again, and removes through the item store what was unreachable and not pulled by digest for the repository's
-- retention.

-- name: OCIUntaggedRepositories :many
-- The local OCI repositories the manifest phase walks, with the repository's own retention in days (oci.untaggedManifestRetentionDays
-- of the repository document; 0 when it sets none or no plain integer, which is the installation's value). A remote's manifests are
-- cache entries and are never swept here (D11).
SELECT r.id, p.key::text AS project_key, r.key::text AS repo_key,
       COALESCE(CASE WHEN (r.config -> 'oci' ->> 'untaggedManifestRetentionDays') ~ '^[0-9]{1,4}$'
                     THEN (r.config -> 'oci' ->> 'untaggedManifestRetentionDays')::int END, 0)::int AS retention_days
FROM repositories r
JOIN project p ON p.id = r.project_id
WHERE r.format = 'oci' AND r.class = 'local'
ORDER BY r.id;

-- name: OCIUntaggedSetting :many
-- The own retention in days of one local OCI repository, as OCIUntaggedRepositories reads it (0 for the installation's value); no row when
-- the repository is gone or being deleted. A removal reads it in the statement after it shared the lock of the repository's settings
-- (cluster.LockSettings), so it is the saved one to the commit.
SELECT COALESCE(CASE WHEN (r.config -> 'oci' ->> 'untaggedManifestRetentionDays') ~ '^[0-9]{1,4}$'
                     THEN (r.config -> 'oci' ->> 'untaggedManifestRetentionDays')::int END, 0)::int AS retention_days
FROM repositories r
WHERE r.id = sqlc.arg(repo_id)::bigint AND r.format = 'oci' AND r.class = 'local' AND r.lifecycle = 'active';

-- name: OCIUntaggedInstallation :many
-- The administrator's retention of the installation (system_state) as JSON text, shared to the commit of the removal that reads it: a change
-- of it waits, and a read that waited for one returns the new value. A run stores the value before its first removal
-- (OCIUntaggedInstallationInit).
SELECT value::text AS value FROM system_state WHERE key = sqlc.arg(key)::text FOR SHARE;

-- name: OCIUntaggedInstallationInit :exec
-- The installation's retention in force where nothing was saved yet, so that a removal and a save have a row to meet on. A stored value stays.
INSERT INTO system_state (key, value) VALUES (sqlc.arg(key)::text, sqlc.arg(value)::text::jsonb) ON CONFLICT (key) DO NOTHING;

-- name: OCIUntaggedNames :many
-- The image names of a repository after a cursor that may hold a manifest no tag reaches or a mark to clear: a name with a marked
-- manifest, or with a manifest no tag item other than an attachment tag (R-SIG-024) names directly. A name whose every manifest a tag
-- names directly has nothing to mark and is not read.
SELECT DISTINCT m.name::text AS name
FROM oci_manifests m
WHERE m.repo_id = sqlc.arg(repo_id)::bigint
  AND m.name > sqlc.arg(after_name)::text
  AND (m.unreachable_since IS NOT NULL
       OR NOT EXISTS (SELECT 1 FROM items t
                      WHERE t.repo_id = m.repo_id AND t.parent_path = m.name || '/_tags'
                        AND t.kind = 'file' AND t.trashed_at IS NULL AND t.blob_sha256 = m.digest
                        AND t.path !~ '/_tags/sha256-[0-9a-f]{64}(\.(sig|att|sbom))?$'))
ORDER BY 1
LIMIT sqlc.arg(max_rows)::int;

-- name: OCIUntaggedManifests :many
-- The manifests of an image name with what the retention decides by: the subject, the mark, and the last use in microseconds since
-- the epoch, the later of the manifest item's creation and its last download (a pull by digest stamps the manifest item, R-STOR-015).
-- A row whose manifest item is gone uses the row's creation. trashed says that no live item holds the manifest and one in the trash
-- does: the trash keeps the row (R-OCI-007), and the manifest is reachable until its entry leaves the trash (storage.md Q-STOR-744).
SELECT m.digest, m.subject,
       COALESCE((EXTRACT(EPOCH FROM m.unreachable_since) * 1000000)::bigint, 0)::bigint AS unreachable_us,
       (EXTRACT(EPOCH FROM GREATEST(COALESCE(i.created_at, m.created_at), COALESCE(s.last_download_at, i.created_at, m.created_at))) * 1000000)::bigint
         AS last_use_us,
       (i.id IS NULL AND EXISTS (SELECT 1 FROM items x
                                  WHERE x.repo_id = m.repo_id AND x.path = m.name || '/_manifests/sha256:' || encode(m.digest, 'hex')
                                    AND x.kind = 'file' AND x.trashed_at IS NOT NULL))::boolean AS trashed
FROM oci_manifests m
LEFT JOIN items i ON i.repo_id = m.repo_id AND i.path = m.name || '/_manifests/sha256:' || encode(m.digest, 'hex')
                 AND i.kind = 'file' AND i.trashed_at IS NULL
LEFT JOIN item_download_stats s ON s.item_id = i.id
WHERE m.repo_id = sqlc.arg(repo_id)::bigint AND m.name = sqlc.arg(name)::text
ORDER BY m.digest;

-- name: OCIUntaggedEdges :many
-- The manifests each manifest of an image name lists (an index's children, R-OCI-007).
SELECT r.manifest, r.target
FROM oci_references r
WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.name = sqlc.arg(name)::text AND r.kind = 'manifest';

-- name: OCIUntaggedTags :many
-- The tag items of an image name, attachment tags included, with the digest of the manifest each holds: the live ones and those in the
-- trash (trashed), which reach their manifest until their entry leaves the trash (storage.md Q-STOR-744). Each half reads its own index,
-- items_children and items_trash; one condition over both read every item of the installation. trash: reads the trashed rows.
SELECT substr(t.path, length(sqlc.arg(name)::text) + 8)::text AS tag, t.blob_sha256 AS digest, false::boolean AS trashed
FROM items t
WHERE t.repo_id = sqlc.arg(repo_id)::bigint AND t.parent_path = sqlc.arg(name)::text || '/_tags' AND t.kind = 'file' AND t.trashed_at IS NULL
UNION ALL
SELECT substr(t.path, length(sqlc.arg(name)::text) + 8)::text, t.blob_sha256, true
FROM items t
WHERE t.repo_id = sqlc.arg(repo_id)::bigint AND t.parent_path = sqlc.arg(name)::text || '/_tags' AND t.kind = 'file' AND t.trashed_at IS NOT NULL
  AND t.path > sqlc.arg(name)::text || '/_tags/' AND t.path < sqlc.arg(name)::text || '/_tags0';

-- name: OCIUntaggedMark :execrows
-- Marks the named manifests unreachable since the sweep's time, those not marked already.
UPDATE oci_manifests
   SET unreachable_since = sqlc.arg(since)::text::timestamptz
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text
   AND digest = ANY(sqlc.arg(digests)::bytea[]) AND unreachable_since IS NULL;

-- name: OCIUntaggedClear :execrows
-- Clears the mark of the named manifests: a tag reaches them again.
UPDATE oci_manifests
   SET unreachable_since = NULL
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text
   AND digest = ANY(sqlc.arg(digests)::bytea[]) AND unreachable_since IS NOT NULL;

-- name: OCIUntaggedCount :one
-- The number of manifests of an image name: what a removal took is the count before less the count after, cascade included.
SELECT count(*)::bigint AS n FROM oci_manifests WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text;

-- name: OCIRemoteTagEntries :many
-- The tag entries a remote repository holds of an image name (R-OCI-007): the stored tag documents with the digest of the manifest each
-- holds, also those the upstream deleted, which stay served (R-REPO-029). What the discard of an examination keeps reachable (Q-CUR-140).
SELECT e.tag::text AS tag, e.blob_sha256 AS digest
  FROM remote_cache_entries e
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.tag_name = sqlc.arg(name)::text
   AND e.kind = 'metadata' AND e.variant = '' AND e.blob_sha256 IS NOT NULL;

-- name: OCIBlobReferences :many
-- The blobs each manifest of an image name references (R-OCI-007).
SELECT r.manifest, r.target
FROM oci_references r
WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.name = sqlc.arg(name)::text AND r.kind = 'blob';

-- name: OCIItemsDownloaded :many
-- The paths among the given ones whose item a client downloaded at least once (R-STOR-015).
SELECT i.path::text AS path
  FROM items i
  JOIN item_download_stats s ON s.item_id = i.id
 WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.path = ANY(sqlc.arg(paths)::text[]) AND i.trashed_at IS NULL AND s.downloads > 0;
