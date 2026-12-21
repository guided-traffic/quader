-- The statements of the Hex data port (internal/formatdata/hex; formats/hex.md R-HEX-010 to R-HEX-012): the release a publish writes, the
-- release a version holds once, and the releases the registry renders. A release is served while its tarball is a live item of the
-- repository that the malware gate has not found infected (R-HEX-012); its row stays while the tarball is in the trash, so that its
-- version stays held (Q-HEX-12). Names and versions are as Hex writes them; a checksum travels as bytea.

-- name: HexRelease :many
-- The row of a release and the state of its tarball: held is false for a row without a live or trashed tarball of the repository (a
-- remote's release it does not hold, a local's whose tarball was removed for good), trashed true for a tarball in the trash.
SELECT r.name, r.version, r.item_id, r.inner_checksum, r.outer_checksum,
       (i.id IS NOT NULL)::boolean AS held, COALESCE(i.trashed_at IS NOT NULL, false)::boolean AS trashed
FROM hex_releases r
LEFT JOIN items i ON i.id = r.item_id AND i.repo_id = r.repo_id
WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.name = sqlc.arg(name)::text AND r.version = sqlc.arg(version)::text;

-- name: HexPutRelease :exec
-- Records a stored release (R-HEX-010, R-HEX-011). A row of the same version without a held tarball is replaced; the storage hook has
-- admitted the release under the package's row lock.
INSERT INTO hex_releases (repo_id, name, version, precedence, item_id, inner_checksum, outer_checksum, requirements, meta, readme_name,
                          readme, readme_cut)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(version)::text, sqlc.arg(precedence)::bytea, sqlc.arg(item_id)::bigint,
        sqlc.arg(inner_checksum)::bytea, sqlc.arg(outer_checksum)::bytea, sqlc.arg(requirements)::jsonb, sqlc.arg(meta)::jsonb,
        sqlc.arg(readme_name)::text, sqlc.arg(readme)::bytea, sqlc.arg(readme_cut)::boolean)
ON CONFLICT (repo_id, name, version) DO UPDATE
   SET precedence = EXCLUDED.precedence, item_id = EXCLUDED.item_id, docs_item_id = NULL, inner_checksum = EXCLUDED.inner_checksum,
       outer_checksum = EXCLUDED.outer_checksum, requirements = EXCLUDED.requirements, meta = EXCLUDED.meta,
       readme_name = EXCLUDED.readme_name, readme = EXCLUDED.readme, readme_cut = EXCLUDED.readme_cut, retired_reason = NULL,
       retired_msg = '', unknown = '', published_at = now(), changed_at = now();

-- name: HexDropRelease :exec
-- Deletes the row of a release whose tarball was removed for good (R-HEX-012): the row of the item given, or one whose item is gone.
DELETE FROM hex_releases
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text
   AND (item_id IS NULL OR item_id = sqlc.arg(item_id)::bigint);

-- name: HexListed :many
-- The releases a repository serves, for names and versions (R-HEX-012): by name, then in Elixir's order.
SELECT r.name, r.version, (r.retired_reason IS NOT NULL)::boolean AS retired, r.changed_at
FROM hex_releases r
JOIN items i ON i.id = r.item_id AND i.repo_id = r.repo_id AND i.trashed_at IS NULL
WHERE r.repo_id = sqlc.arg(repo_id)::bigint
  AND NOT EXISTS (SELECT 1 FROM malware_scan ms WHERE ms.sha256 = i.blob_sha256 AND ms.state = 'infected'
                    AND NOT EXISTS (SELECT 1 FROM malware_release mr WHERE mr.sha256 = ms.sha256))
ORDER BY r.name, r.precedence;

-- name: HexPackageReleases :many
-- The releases a repository serves of one package, for its Package (R-HEX-004): in Elixir's order, oldest first.
SELECT r.version, r.inner_checksum, r.outer_checksum, r.requirements, r.retired_reason, r.retired_msg, r.published_at, r.changed_at
FROM hex_releases r
JOIN items i ON i.id = r.item_id AND i.repo_id = r.repo_id AND i.trashed_at IS NULL
WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.name = sqlc.arg(name)::text
  AND NOT EXISTS (SELECT 1 FROM malware_scan ms WHERE ms.sha256 = i.blob_sha256 AND ms.state = 'infected'
                    AND NOT EXISTS (SELECT 1 FROM malware_release mr WHERE mr.sha256 = ms.sha256))
ORDER BY r.precedence;

-- name: HexStoredVersions :many
-- At most max_rows versions of a package whose tarball is live, the newest publish first (R-API-029).
SELECT r.version
FROM hex_releases r
JOIN items i ON i.id = r.item_id AND i.repo_id = r.repo_id AND i.trashed_at IS NULL
WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.name = sqlc.arg(name)::text
ORDER BY r.published_at DESC, r.precedence DESC
LIMIT sqlc.arg(max_rows)::bigint;
