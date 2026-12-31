-- The statements of the sweep of superseded snapshot builds (internal/formatdata/maven/sweep.go; formats/maven.md R-MVN-009, Q-MVN-27)
-- and of a snapshot version's earlier builds on its page. A build is the live files of maven_files that share a snapshot version and a
-- stamp; which of them are due is the sweep's decision (dueBuilds), made over the rows read here.

-- name: MavenSweepRepositories :many
-- The local Maven repositories that turned the sweep on (maven.snapshotBuildSweep), with their window in days
-- (maven.snapshotBuildRetentionDays; 0 when the document sets none, which is the field's default). A remote's files are its cache.
SELECT r.id, p.key::text AS project_key, r.key::text AS repo_key,
       COALESCE(CASE WHEN (r.config -> 'maven' ->> 'snapshotBuildRetentionDays') ~ '^[0-9]{1,4}$'
                     THEN (r.config -> 'maven' ->> 'snapshotBuildRetentionDays')::int END, 0)::int AS retention_days
FROM repositories r
JOIN project p ON p.id = r.project_id
WHERE r.format = 'maven' AND r.class = 'local' AND r.config -> 'maven' -> 'snapshotBuildSweep' = 'true'::jsonb
ORDER BY r.id;

-- name: MavenSweepSetting :many
-- The window in days of one repository that sweeps, as MavenSweepRepositories reads it; no row for one that does not or that is being
-- deleted. A removal reads it in the statement after it shared the lock of the repository's settings (cluster.LockSettings), so it is the
-- saved one to the commit.
SELECT COALESCE(CASE WHEN (r.config -> 'maven' ->> 'snapshotBuildRetentionDays') ~ '^[0-9]{1,4}$'
                     THEN (r.config -> 'maven' ->> 'snapshotBuildRetentionDays')::int END, 0)::int AS retention_days
FROM repositories r
WHERE r.id = sqlc.arg(repo_id)::bigint AND r.format = 'maven' AND r.class = 'local' AND r.lifecycle = 'active'
  AND r.config -> 'maven' -> 'snapshotBuildSweep' = 'true'::jsonb;

-- name: MavenSweepVersions :many
-- The snapshot versions of a repository after a cursor that hold more than one live build: those that can have a superseded build. At
-- most max_rows, in the order of their folder.
SELECT group_id, artifact_id, version
  FROM maven_files
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND removed_at IS NULL AND build_number > 0
   AND (group_id, artifact_id, version) > (sqlc.arg(after_group)::text, sqlc.arg(after_artifact)::text, sqlc.arg(after_version)::text)
 GROUP BY group_id, artifact_id, version
HAVING min(build_number) <> max(build_number) OR min(build_time) <> max(build_time)
 ORDER BY group_id, artifact_id, version
 LIMIT sqlc.arg(max_rows)::int;

-- name: MavenSweepFiles :many
-- The live files of a snapshot version's builds with what the sweep decides by: the build's stamp (its time in microseconds since the
-- epoch), when the file was stored, and its last download in microseconds since the epoch (0 for none, R-STOR-015).
SELECT f.path, f.build_number, (EXTRACT(EPOCH FROM f.build_time) * 1000000)::bigint AS build_us, f.stored_at,
       COALESCE((EXTRACT(EPOCH FROM s.last_download_at) * 1000000)::bigint, 0)::bigint AS downloaded_us
  FROM maven_files f
  LEFT JOIN items i ON i.repo_id = f.repo_id AND i.path = f.path AND i.kind = 'file' AND i.trashed_at IS NULL
  LEFT JOIN item_download_stats s ON s.item_id = i.id
 WHERE f.repo_id = sqlc.arg(repo_id)::bigint AND f.group_id = sqlc.arg(group_id)::text AND f.artifact_id = sqlc.arg(artifact_id)::text
   AND f.version = sqlc.arg(version)::text AND f.removed_at IS NULL AND f.build_number > 0
 ORDER BY f.path;

-- name: MavenViewBuilds :many
-- Of the given versions (by id and the coordinates of their folder), the live builds below the newest, newest first, at most max_rows
-- each, with when the build's first live file was stored (microseconds since the epoch), the name of the principal that stored the build,
-- the size of its live files and the number of the version's earlier builds; a release has none.
SELECT pv.id, b.build_number, b.build_time, b.stored_us, COALESCE(pr.name, '')::text AS uploader, b.size, (b.total - 1)::bigint AS earlier
  FROM (SELECT unnest(sqlc.arg(ids)::bigint[]) AS id, unnest(sqlc.arg(group_ids)::text[]) AS group_id,
               unnest(sqlc.arg(artifact_ids)::text[]) AS artifact_id, unnest(sqlc.arg(versions)::text[]) AS version) v
  JOIN package_versions pv ON pv.id = v.id AND pv.version = v.version COLLATE "C"
  JOIN packages p ON p.id = pv.package_id
  CROSS JOIN LATERAL (
      SELECT f.build_number, f.build_time, (EXTRACT(EPOCH FROM min(f.stored_at)) * 1000000)::bigint AS stored_us,
             COALESCE(sum(i.size), 0)::bigint AS size,
             row_number() OVER (ORDER BY f.build_number DESC, f.build_time DESC) AS rank,
             count(*) OVER () AS total
        FROM maven_files f
        LEFT JOIN items i ON i.repo_id = f.repo_id AND i.path = f.path AND i.trashed_at IS NULL
       WHERE f.repo_id = p.repo_id AND f.group_id = v.group_id COLLATE "C" AND f.artifact_id = v.artifact_id COLLATE "C"
         AND f.version = v.version COLLATE "C" AND f.removed_at IS NULL AND f.build_number > 0
       GROUP BY f.build_number, f.build_time) b
  LEFT JOIN maven_builds mb ON mb.repo_id = p.repo_id AND mb.group_id = v.group_id COLLATE "C" AND mb.artifact_id = v.artifact_id COLLATE "C"
                           AND mb.version = v.version COLLATE "C" AND mb.number = b.build_number AND mb.built_at = b.build_time
  LEFT JOIN principal pr ON pr.id = CASE WHEN mb.uploader ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
                                         THEN mb.uploader::uuid END
 WHERE b.rank > 1 AND b.rank <= sqlc.arg(max_rows)::bigint + 1
 ORDER BY pv.id, b.rank;
