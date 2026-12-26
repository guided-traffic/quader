-- The statements of the apk data port (internal/formatdata/apk; formats/alpine.md R-APK-013, R-APK-014): the row of a package file an
-- upload writes, its move to the trash and back, the files of a version and a package's stored versions. Names, versions and paths are
-- as the format read them.

-- name: ApkPackage :many
-- The row of a path, in any state.
SELECT item_id, repo_id, path, dir, arch, name, version, package_arch, format, identity, datahash, sha256, size, installed_size,
       description, url, license, origin, maintainer, commit, build_time, provider_priority, depends, provides, install_if, replaces,
       signatures, state
FROM apk_packages
WHERE repo_id = sqlc.arg(repo_id)::bigint AND path = sqlc.arg(path)::text;

-- name: ApkPutPackage :exec
-- Records a stored package file as live (R-APK-013). An item has a row already when a remote's file is read a second time (storage.md
-- Q-STOR-8750): the row takes what the read found and keeps its path, its identity and the time it was stored.
INSERT INTO apk_packages (item_id, repo_id, path, dir, arch, name, version, package_arch, format, identity, datahash, sha256, size,
                          installed_size, description, url, license, origin, maintainer, commit, build_time, provider_priority, depends,
                          provides, install_if, replaces, signatures, v2_bytes, v2_decoded, v3_bytes, v3_decoded)
VALUES (sqlc.arg(item_id)::bigint, sqlc.arg(repo_id)::bigint, sqlc.arg(path)::text, sqlc.arg(dir)::text, sqlc.arg(arch)::text,
        sqlc.arg(name)::text, sqlc.arg(version)::text, sqlc.arg(package_arch)::text, sqlc.arg(format)::text,
        sqlc.arg(identity)::bytea, sqlc.narg(datahash)::bytea, sqlc.arg(sha256)::bytea, sqlc.arg(size)::bigint,
        sqlc.arg(installed_size)::bigint, sqlc.arg(description)::text, sqlc.arg(url)::text, sqlc.arg(license)::text,
        sqlc.arg(origin)::text, sqlc.arg(maintainer)::text, sqlc.arg(commit)::text, sqlc.arg(build_time)::bigint,
        sqlc.arg(provider_priority)::bigint, sqlc.arg(depends)::text[], sqlc.arg(provides)::text[], sqlc.arg(install_if)::text[],
        sqlc.arg(replaces)::text[], sqlc.arg(signatures)::jsonb, sqlc.arg(v2_bytes)::bigint, sqlc.arg(v2_decoded)::bigint,
        sqlc.arg(v3_bytes)::bigint, sqlc.arg(v3_decoded)::bigint)
ON CONFLICT (item_id) DO UPDATE
   SET installed_size = EXCLUDED.installed_size, description = EXCLUDED.description, url = EXCLUDED.url, license = EXCLUDED.license,
       origin = EXCLUDED.origin, maintainer = EXCLUDED.maintainer, commit = EXCLUDED.commit, build_time = EXCLUDED.build_time,
       provider_priority = EXCLUDED.provider_priority, depends = EXCLUDED.depends, provides = EXCLUDED.provides,
       install_if = EXCLUDED.install_if, replaces = EXCLUDED.replaces, signatures = EXCLUDED.signatures;

-- name: ApkSetState :many
-- Moves the row of an item to the trash or back (R-APK-014); returns what it takes of its directory's indexes when it had one.
UPDATE apk_packages
   SET state = sqlc.arg(state)::text
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND item_id = sqlc.arg(item_id)::bigint
RETURNING v2_bytes, v2_decoded, v3_bytes, v3_decoded;

-- name: ApkRemovePackages :exec
-- Drops the rows of items removed for good; the items' foreign key has taken them already in the removal's transaction.
DELETE FROM apk_packages WHERE repo_id = sqlc.arg(repo_id)::bigint AND item_id = ANY(sqlc.arg(item_ids)::bigint[]);

-- name: ApkFiles :one
-- The files of a package version in a repository, live and in the trash (R-APK-014).
SELECT count(*) FILTER (WHERE state = 'live')::bigint AS live, count(*) FILTER (WHERE state = 'trashed')::bigint AS trashed
FROM apk_packages
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text;

-- name: ApkStoredVersions :many
-- The versions of a package with a live file, the newest upload first.
SELECT version
FROM apk_packages
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND state = 'live'
GROUP BY version
ORDER BY max(stored_at) DESC, version
LIMIT sqlc.arg(max_rows)::bigint;

-- name: ApkViewRows :many
-- What the package screens show of versions (R-APK-022): the live package files of each, by their path.
SELECT i.version_id, a.path, a.dir, a.arch, a.package_arch, a.format, a.identity, a.datahash, a.sha256, a.size, a.installed_size,
       a.description, a.url, a.license, a.origin, a.maintainer, a.commit, a.build_time, a.provider_priority, a.depends, a.provides,
       a.install_if, a.replaces
  FROM apk_packages a
  JOIN items i ON i.id = a.item_id
 WHERE i.version_id = ANY(sqlc.arg(version_ids)::bigint[]) AND i.trashed_at IS NULL AND a.state = 'live'
 ORDER BY i.version_id, a.path;

-- name: ApkFindVersions :many
-- The versions of the repositories whose package's description contains the text in any case (needle is textfold.Pattern of it), or, with
-- origin set, whose package was built from that origin (R-APK-022).
SELECT DISTINCT i.version_id
  FROM apk_packages a
  JOIN items i ON i.id = a.item_id
  JOIN repositories r ON r.id = a.repo_id
  JOIN project rp ON rp.id = r.project_id
 WHERE (rp.key || '/' || r.key) = ANY(sqlc.arg(repos)::text[]) AND i.trashed_at IS NULL AND i.version_id IS NOT NULL AND a.state = 'live'
   AND (CASE WHEN sqlc.arg(origin)::text <> '' THEN a.origin = sqlc.arg(origin)::text ELSE a.description ~ sqlc.arg(needle)::text END)
 ORDER BY i.version_id
 LIMIT sqlc.arg(max_rows)::bigint;
