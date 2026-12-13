-- The statements of the Maven data port (internal/formatdata/maven; formats/maven.md R-MVN-006, R-MVN-008): the row of a file a deploy
-- writes, the tombstone a path keeps, and the row of a snapshot build. Paths and coordinates are the format's, as written.

-- name: MavenFile :many
-- The row of a path, live or the tombstone of a removed file.
SELECT group_id, artifact_id, version, build_number, build_time, classifier, extension, sha256, stored_at, removed_at
FROM maven_files
WHERE repo_id = sqlc.arg(repo_id)::bigint AND path = sqlc.arg(path)::text;

-- name: MavenPutFile :exec
-- Records a stored file. The tombstone of the path holds the same bytes (the format checked them under the package's lock) and becomes
-- live again.
INSERT INTO maven_files (repo_id, path, group_id, artifact_id, version, build_number, build_time, classifier, extension, sha256)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(path)::text, sqlc.arg(group_id)::text, sqlc.arg(artifact_id)::text,
        sqlc.arg(version)::text, sqlc.arg(build_number)::integer, sqlc.narg(build_time), sqlc.arg(classifier)::text,
        sqlc.arg(extension)::text, sqlc.arg(sha256)::bytea)
ON CONFLICT (repo_id, path) DO UPDATE SET stored_at = now(), removed_at = NULL;

-- name: MavenPutBuild :exec
-- Records a snapshot build at its first file; a recorded build stays as it is.
INSERT INTO maven_builds (repo_id, group_id, artifact_id, version, number, built_at, uploader)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(group_id)::text, sqlc.arg(artifact_id)::text, sqlc.arg(version)::text,
        sqlc.arg(number)::integer, sqlc.arg(built_at), sqlc.arg(uploader)::text)
ON CONFLICT DO NOTHING;

-- name: MavenStoredVersions :many
-- The versions of a package that hold a live file, the newest deploy first.
SELECT version
FROM maven_files
WHERE repo_id = sqlc.arg(repo_id)::bigint AND group_id = sqlc.arg(group_id)::text AND artifact_id = sqlc.arg(artifact_id)::text
  AND removed_at IS NULL
GROUP BY version
ORDER BY max(stored_at) DESC, version
LIMIT sqlc.arg(max_rows)::bigint;
