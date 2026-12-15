-- The read of a stored chart's README and values (internal/formatdata/helm/describe.go; formats/helm.md R-HELM-021, Q-HELM-42): the
-- job helm-describe reads the archive of a live version whose row holds none, which a remote's fill and a copy of an unread row queue,
-- and the task describe walks the versions left. An upload writes them with its row (HelmPutVersion) and queues nothing.

-- name: HelmDescribeTarget :many
-- The archive of a live version whose README and values are not read: its digest and size; no row for a version read, gone or unknown.
SELECT sha256, size
FROM helm_versions
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text
  AND state = 'live' AND chart_files IS NULL;

-- name: HelmPutChartFiles :exec
-- Records what the reader read of a version's archive, while the row still holds that archive unread.
UPDATE helm_versions
   SET chart_files = sqlc.arg(chart_files)::jsonb
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text
   AND sha256 = sqlc.arg(sha256)::bytea AND chart_files IS NULL;

-- name: HelmFilesUnread :one
-- Whether a live version's README and values are still to be read: the question of a fill and of a copy before they queue the job.
SELECT EXISTS (SELECT 1 FROM helm_versions
                WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text
                  AND state = 'live' AND chart_files IS NULL)::boolean;

-- name: HelmUndescribedVersions :many
-- The live versions after the cursor (the id of the version) whose README and values are still to be read, at most row_limit of them
-- (the task describe), answered from the partial index of such rows.
SELECT pv.id, hv.repo_id, hv.name::text AS name, hv.version::text AS version
FROM helm_versions hv
JOIN packages p ON p.repo_id = hv.repo_id AND p.name = hv.name COLLATE "C"
JOIN package_versions pv ON pv.package_id = p.id AND pv.version = hv.version COLLATE "C" AND pv.trashed_at IS NULL
WHERE hv.state = 'live' AND hv.chart_files IS NULL AND pv.id > sqlc.arg(after)::bigint
ORDER BY pv.id
LIMIT sqlc.arg(row_limit)::int;

-- name: HelmHasUndescribed :one
-- Whether a live version's README and values are still to be read (the start of the task describe).
SELECT EXISTS (SELECT 1 FROM helm_versions WHERE state = 'live' AND chart_files IS NULL)::boolean;
