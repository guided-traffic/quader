-- The statements of the Maven data port (internal/formatdata/maven; formats/maven.md R-MVN-006, R-MVN-008, R-MVN-028): the row of a file
-- a deploy writes, the tombstone a path keeps, and the row of a snapshot build. Paths and coordinates are the format's, as written.

-- name: MavenFile :many
-- The row of a path, live or the tombstone of a removed file.
SELECT group_id, artifact_id, version, build_number, build_time, classifier, extension, sha256, archetype, stored_at, removed_at
FROM maven_files
WHERE repo_id = sqlc.arg(repo_id)::bigint AND path = sqlc.arg(path)::text;

-- name: MavenPutFile :exec
-- Records a stored file. A deploy's tombstone of the path holds the same bytes (the format checked them under the package's lock) and
-- becomes live again; a remote's file fetched again after a removal takes the bytes its upstream holds now (R-MVN-014). A live row of these
-- bytes is a remote's POM read a second time (storage.md Q-STOR-8750): it keeps the time of its first.
INSERT INTO maven_files (repo_id, path, group_id, artifact_id, version, build_number, build_time, classifier, extension, sha256, archetype)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(path)::text, sqlc.arg(group_id)::text, sqlc.arg(artifact_id)::text,
        sqlc.arg(version)::text, sqlc.arg(build_number)::integer, sqlc.narg(build_time), sqlc.arg(classifier)::text,
        sqlc.arg(extension)::text, sqlc.arg(sha256)::bytea, sqlc.arg(archetype)::boolean)
ON CONFLICT (repo_id, path) DO UPDATE
   SET stored_at = CASE WHEN maven_files.removed_at IS NULL AND maven_files.sha256 = EXCLUDED.sha256 THEN maven_files.stored_at ELSE now() END,
       removed_at = NULL, sha256 = EXCLUDED.sha256, archetype = EXCLUDED.archetype;

-- name: MavenPutBuild :exec
-- Records a snapshot build at its first file, stamped when a base-version deploy opened it (R-MVN-028); a recorded build stays as it is.
INSERT INTO maven_builds (repo_id, group_id, artifact_id, version, number, built_at, uploader, stamped)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(group_id)::text, sqlc.arg(artifact_id)::text, sqlc.arg(version)::text,
        sqlc.arg(number)::integer, sqlc.arg(built_at), sqlc.arg(uploader)::text, sqlc.arg(stamped)::boolean)
ON CONFLICT DO NOTHING;

-- name: MavenNewestBuild :many
-- The newest build of a snapshot version, the highest number, then the latest stamp, by the primary key backwards: the build a
-- base-version file joins (R-MVN-028, Q-MVN-55). With stamped_only, the newest of the builds the uploader opened by a base-version deploy:
-- the build a base-version checksum file is declared in (Q-MVN-56).
SELECT number, built_at, uploader, stamped
FROM maven_builds
WHERE repo_id = sqlc.arg(repo_id)::bigint AND group_id = sqlc.arg(group_id)::text AND artifact_id = sqlc.arg(artifact_id)::text
  AND version = sqlc.arg(version)::text
  AND (NOT sqlc.arg(stamped_only)::boolean OR (stamped AND uploader = sqlc.arg(uploader)::text))
ORDER BY number DESC, built_at DESC
LIMIT 1;

-- name: MavenStoredVersions :many
-- The versions of a package that hold a live file, the newest deploy first.
SELECT version
FROM maven_files
WHERE repo_id = sqlc.arg(repo_id)::bigint AND group_id = sqlc.arg(group_id)::text AND artifact_id = sqlc.arg(artifact_id)::text
  AND removed_at IS NULL
GROUP BY version
ORDER BY max(stored_at) DESC, version
LIMIT sqlc.arg(max_rows)::bigint;

-- name: MavenLiveFiles :many
-- The live files of an artifact, of one version when version is not empty: what the documents and a base-version name are computed from
-- (R-MVN-008, R-MVN-010), by the index maven_files_version.
SELECT path, version, build_number, build_time, classifier, extension, sha256, stored_at
FROM maven_files
WHERE repo_id = sqlc.arg(repo_id)::bigint AND group_id = sqlc.arg(group_id)::text AND artifact_id = sqlc.arg(artifact_id)::text
  AND (sqlc.arg(version)::text = '' OR version = sqlc.arg(version)::text) AND removed_at IS NULL
ORDER BY path;

-- name: MavenGroupJARs :many
-- The live main JARs of a group's artifacts (no classifier, extension jar): the candidates of the group's plugin prefixes (R-MVN-010).
SELECT path, artifact_id, version, stored_at
FROM maven_files
WHERE repo_id = sqlc.arg(repo_id)::bigint AND group_id = sqlc.arg(group_id)::text AND classifier = '' AND extension = 'jar'
  AND removed_at IS NULL
ORDER BY artifact_id, path;

-- name: MavenGroupPluginFacts :many
-- The attributes of one live version per artifact of a group, by the unique keys of packages and package_versions: the facts a group's
-- document reads its plugin prefixes from (R-MVN-010), in one statement whatever the group's size.
SELECT v.artifact_id::text AS artifact_id, pv.attributes::text AS attributes
FROM (SELECT unnest(sqlc.arg(artifact_ids)::text[]) AS artifact_id, unnest(sqlc.arg(versions)::text[]) AS version) v
JOIN packages p ON p.repo_id = sqlc.arg(repo_id)::bigint AND p.name = sqlc.arg(group_id)::text || ':' || v.artifact_id
JOIN package_versions pv ON pv.package_id = p.id AND pv.version = v.version AND pv.trashed_at IS NULL
ORDER BY v.artifact_id;

-- name: MavenArchetypes :many
-- The live archetypes' JARs of a repository after a key, in the key's order, each with its version's description (R-MVN-4900): one page
-- of the partial index maven_files_archetypes, the files of one version sorted by path, then a lookup per row by the unique keys of
-- packages and package_versions. A description of more than max_description bytes is left out.
SELECT f.path, f.group_id, f.artifact_id, f.version, f.build_number, f.build_time,
       (CASE WHEN octet_length(pv.attributes ->> 'description') <= sqlc.arg(max_description)::integer
             THEN pv.attributes ->> 'description' ELSE '' END)::text AS description
FROM (SELECT path, group_id, artifact_id, version, build_number, build_time
      FROM maven_files
      WHERE repo_id = sqlc.arg(repo_id)::bigint AND archetype AND removed_at IS NULL
        AND (group_id, artifact_id, version, path) > (sqlc.arg(after_group)::text, sqlc.arg(after_artifact)::text, sqlc.arg(after_version)::text, sqlc.arg(after_path)::text)
      ORDER BY group_id, artifact_id, version, path
      LIMIT sqlc.arg(max_rows)::bigint) f
LEFT JOIN packages p ON p.repo_id = sqlc.arg(repo_id)::bigint AND p.name = f.group_id || ':' || f.artifact_id
LEFT JOIN package_versions pv ON pv.package_id = p.id AND pv.version = f.version AND pv.trashed_at IS NULL
ORDER BY f.group_id, f.artifact_id, f.version, f.path;

-- name: MavenMarkRemoved :many
-- Makes the row of a removed file its tombstone (R-MVN-013); a row that is one already is left. Returns the row it marked.
UPDATE maven_files SET removed_at = now()
WHERE repo_id = sqlc.arg(repo_id)::bigint AND path = sqlc.arg(path)::text AND removed_at IS NULL
RETURNING group_id, artifact_id, version, build_number, build_time;

-- name: MavenMarkRestored :exec
-- Makes the tombstone of a restored file live again (R-MVN-013): the restore brings back the bytes the tombstone holds.
UPDATE maven_files SET removed_at = NULL
WHERE repo_id = sqlc.arg(repo_id)::bigint AND path = sqlc.arg(path)::text AND removed_at IS NOT NULL;

-- name: MavenDeleteEmptyBuild :exec
-- Removes the row of a snapshot build that holds no file any more (R-MVN-013): neither a live one nor one in the trash can, whose restore
-- needs the build's number, uploader and mark. trash: reads the trashed files of the build's version on purpose.
DELETE FROM maven_builds b
WHERE b.repo_id = sqlc.arg(repo_id)::bigint AND b.group_id = sqlc.arg(group_id)::text AND b.artifact_id = sqlc.arg(artifact_id)::text
  AND b.version = sqlc.arg(version)::text AND b.number = sqlc.arg(number)::integer AND b.built_at = sqlc.arg(built_at)
  AND NOT EXISTS (
    SELECT 1 FROM maven_files f
    WHERE f.repo_id = b.repo_id AND f.group_id = b.group_id AND f.artifact_id = b.artifact_id AND f.version = b.version
      AND f.build_number = b.number AND f.build_time = b.built_at AND f.removed_at IS NULL)
  AND NOT EXISTS (
    SELECT 1
      FROM packages p
      JOIN package_versions pv ON pv.package_id = p.id AND pv.version = b.version
      JOIN items i ON i.version_id = pv.id AND i.trashed_at IS NOT NULL
      JOIN maven_files f ON f.repo_id = b.repo_id AND f.path = i.path
     WHERE p.repo_id = b.repo_id AND p.name = b.group_id || ':' || b.artifact_id
       AND f.build_number = b.number AND f.build_time = b.built_at);

-- name: BackupMavenDeleteRemoteFiles :execrows
-- The file rows of one Maven remote after its cache was emptied (R-BAK-008, R-MVN-014): a remote's removed file keeps no tombstone, so a
-- file the upstream still serves is fetched and recorded again.
DELETE FROM maven_files WHERE repo_id = sqlc.arg(repo_id)::bigint;

-- name: BackupMavenDeleteRemoteBuilds :execrows
-- The build rows of one Maven remote after its cache was emptied (R-BAK-008, R-MVN-014).
DELETE FROM maven_builds WHERE repo_id = sqlc.arg(repo_id)::bigint;
