-- The statements of the pub data port (internal/formatdata/pub; formats/pub.md R-PUB-003, R-PUB-007, R-PUB-009, R-PUB-010): a package's
-- spelling and discontinuation, the lock that serializes the publishes of one name, a package's versions in pub's order, the row of a
-- version a publish writes, and the live versions of the screens. The fold, the canonical version and the sort key are built by the
-- format.

-- name: PubPackage :many
-- The package of a fold: its spelling and its discontinuation.
SELECT name, discontinued, replaced_by
FROM pub_packages
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name_fold = sqlc.arg(name_fold)::text;

-- name: PubInsertPackage :exec
-- Takes a fold for a spelling when the repository never held it; a publish of another spelling that inserts at the same time waits here
-- for the first one's transaction (R-PUB-003).
INSERT INTO pub_packages (repo_id, name_fold, name)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name_fold)::text, sqlc.arg(name)::text)
ON CONFLICT (repo_id, name_fold) DO NOTHING;

-- name: PubLockPackage :one
-- Locks the package of a fold for the rest of the transaction and reads the spelling it holds.
SELECT name
FROM pub_packages
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name_fold = sqlc.arg(name_fold)::text
FOR UPDATE;

-- name: PubVersions :many
-- Every version of a package, in any state, in pub's order, the oldest first, without the texts kept of its archive: the publish's checks
-- (R-PUB-010) and the listing (R-PUB-007).
SELECT p.name, v.version_canon, v.version, v.sort_key, v.sha256, v.size, v.pubspec, v.sdk, v.flutter, v.retracted, v.retract_reason,
       v.state, v.published_at, v.removed_at
FROM pub_versions v
JOIN pub_packages p ON p.repo_id = v.repo_id AND p.name_fold = v.name_fold
WHERE v.repo_id = sqlc.arg(repo_id)::bigint AND v.name_fold = sqlc.arg(name_fold)::text
ORDER BY v.sort_key, v.version;

-- name: PubPutVersion :exec
-- Records a stored archive as a live version, published at the time of the commit in microseconds since the epoch. A row of the same
-- canonical version (a tombstone, or a row whose archive went without the format's delete, which the format checked under the package's
-- lock) becomes live with the new publish's fields.
INSERT INTO pub_versions (repo_id, name_fold, version_canon, version, sort_key, sha256, size, pubspec, sdk, flutter,
                          readme_name, readme, readme_size, readme_cut, changelog_name, changelog, changelog_size, changelog_cut,
                          license_name, license, license_size, license_cut, published_at)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name_fold)::text, sqlc.arg(version_canon)::text, sqlc.arg(version)::text,
        sqlc.arg(sort_key)::bytea, sqlc.arg(sha256)::bytea, sqlc.arg(size)::bigint, sqlc.arg(pubspec)::text, sqlc.arg(sdk)::text,
        sqlc.arg(flutter)::text, sqlc.arg(readme_name)::text, sqlc.narg(readme)::bytea, sqlc.arg(readme_size)::bigint,
        sqlc.arg(readme_cut)::boolean, sqlc.arg(changelog_name)::text, sqlc.narg(changelog)::bytea, sqlc.arg(changelog_size)::bigint,
        sqlc.arg(changelog_cut)::boolean, sqlc.arg(license_name)::text, sqlc.narg(license)::bytea, sqlc.arg(license_size)::bigint,
        sqlc.arg(license_cut)::boolean, timestamptz 'epoch' + sqlc.arg(published_at_us)::bigint * interval '1 microsecond')
ON CONFLICT (repo_id, name_fold, version_canon) DO UPDATE
   SET version = EXCLUDED.version, sort_key = EXCLUDED.sort_key, sha256 = EXCLUDED.sha256, size = EXCLUDED.size,
       pubspec = EXCLUDED.pubspec, sdk = EXCLUDED.sdk, flutter = EXCLUDED.flutter, readme_name = EXCLUDED.readme_name,
       readme = EXCLUDED.readme, readme_size = EXCLUDED.readme_size, readme_cut = EXCLUDED.readme_cut,
       changelog_name = EXCLUDED.changelog_name, changelog = EXCLUDED.changelog, changelog_size = EXCLUDED.changelog_size,
       changelog_cut = EXCLUDED.changelog_cut, license_name = EXCLUDED.license_name, license = EXCLUDED.license,
       license_size = EXCLUDED.license_size, license_cut = EXCLUDED.license_cut, retracted = false, retract_reason = '',
       published_at = EXCLUDED.published_at, changed_at = now(), state = 'live', removed_at = NULL;

-- name: PubStoredVersions :many
-- At most limit live versions of a package, the newest publish first: the screens' stored versions (R-PUB-026).
SELECT version
FROM pub_versions
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name_fold = sqlc.arg(name_fold)::text AND state = 'live'
ORDER BY published_at DESC, sort_key DESC
LIMIT sqlc.arg(max_rows)::int;
