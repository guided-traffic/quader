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
-- Records a stored package file as live (R-APK-013).
INSERT INTO apk_packages (item_id, repo_id, path, dir, arch, name, version, package_arch, format, identity, datahash, sha256, size,
                          installed_size, description, url, license, origin, maintainer, commit, build_time, provider_priority, depends,
                          provides, install_if, replaces, signatures)
VALUES (sqlc.arg(item_id)::bigint, sqlc.arg(repo_id)::bigint, sqlc.arg(path)::text, sqlc.arg(dir)::text, sqlc.arg(arch)::text,
        sqlc.arg(name)::text, sqlc.arg(version)::text, sqlc.arg(package_arch)::text, sqlc.arg(format)::text,
        sqlc.arg(identity)::bytea, sqlc.narg(datahash)::bytea, sqlc.arg(sha256)::bytea, sqlc.arg(size)::bigint,
        sqlc.arg(installed_size)::bigint, sqlc.arg(description)::text, sqlc.arg(url)::text, sqlc.arg(license)::text,
        sqlc.arg(origin)::text, sqlc.arg(maintainer)::text, sqlc.arg(commit)::text, sqlc.arg(build_time)::bigint,
        sqlc.arg(provider_priority)::bigint, sqlc.arg(depends)::text[], sqlc.arg(provides)::text[], sqlc.arg(install_if)::text[],
        sqlc.arg(replaces)::text[], sqlc.arg(signatures)::jsonb);

-- name: ApkSetState :many
-- Moves the row of an item to the trash or back (R-APK-014); returns its path when it had one.
UPDATE apk_packages
   SET state = sqlc.arg(state)::text
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND item_id = sqlc.arg(item_id)::bigint
RETURNING path;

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
