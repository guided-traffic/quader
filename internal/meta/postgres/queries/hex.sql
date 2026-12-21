-- The statements of the Hex data port (internal/formatdata/hex; formats/hex.md R-HEX-010 to R-HEX-015): the release a publish writes, the
-- release a version holds once, the releases the registry and the package's information render, the documentation, the retirement and the
-- copy of a release. A release is served while its tarball is a live item of the
-- repository that the malware gate has not found infected (R-HEX-012); its row stays while the tarball is in the trash, so that its
-- version stays held (Q-HEX-12). Names and versions are as Hex writes them; a checksum travels as bytea.

-- name: HexRelease :many
-- The row of a release and the state of its tarball: held is false for a row without a live or trashed tarball of the repository (a
-- remote's release it does not hold, a local's whose tarball was removed for good), trashed true for a tarball in the trash.
SELECT r.name, r.version, r.item_id, COALESCE(r.docs_item_id, 0)::bigint AS docs_item_id, r.inner_checksum, r.outer_checksum,
       r.retired_reason, r.retired_msg, (i.id IS NOT NULL)::boolean AS held, COALESCE(i.trashed_at IS NOT NULL, false)::boolean AS trashed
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
-- The releases a repository serves of one package, for its Package (R-HEX-004): in Elixir's order, oldest first. It holds the tarball of
-- each (held).
SELECT r.version, r.inner_checksum, r.outer_checksum, r.requirements, r.retired_reason, r.retired_msg, r.unknown, r.published_at,
       r.changed_at, (i.id IS NOT NULL)::boolean AS held
FROM hex_releases r
JOIN items i ON i.id = r.item_id AND i.repo_id = r.repo_id AND i.trashed_at IS NULL
WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.name = sqlc.arg(name)::text
  AND NOT EXISTS (SELECT 1 FROM malware_scan ms WHERE ms.sha256 = i.blob_sha256 AND ms.state = 'infected'
                    AND NOT EXISTS (SELECT 1 FROM malware_release mr WHERE mr.sha256 = ms.sha256))
ORDER BY r.precedence;

-- name: HexWithheld :many
-- The releases of packages whose tarballs repositories hold and the malware gate found infected and not released, which HexListed,
-- HexPackageReleases and HexUpstreamReleases leave out: a virtual repository serves such a version from no other member (R-HEX-019).
SELECT r.repo_id, r.name, r.version
FROM hex_releases r
JOIN items i ON i.id = r.item_id AND i.repo_id = r.repo_id AND i.trashed_at IS NULL
JOIN malware_scan ms ON ms.sha256 = i.blob_sha256 AND ms.state = 'infected'
WHERE r.repo_id = ANY(sqlc.arg(repo_ids)::bigint[]) AND r.name = ANY(sqlc.arg(names)::text[])
  AND NOT EXISTS (SELECT 1 FROM malware_release mr WHERE mr.sha256 = ms.sha256)
ORDER BY r.repo_id, r.name, r.precedence;

-- name: HexPackageDetails :many
-- The releases HexPackageReleases names with what the package's information shows of them (R-HEX-015): the metadata and whether the
-- documentation is stored, which it is not while it lies in the trash. In Elixir's order, oldest first.
SELECT r.version, r.outer_checksum, r.requirements, r.meta, r.retired_reason, r.retired_msg, r.published_at, r.changed_at,
       (d.id IS NOT NULL)::boolean AS has_docs
FROM hex_releases r
JOIN items i ON i.id = r.item_id AND i.repo_id = r.repo_id AND i.trashed_at IS NULL
LEFT JOIN items d ON d.id = r.docs_item_id AND d.repo_id = r.repo_id AND d.trashed_at IS NULL
WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.name = sqlc.arg(name)::text
  AND NOT EXISTS (SELECT 1 FROM malware_scan ms WHERE ms.sha256 = i.blob_sha256 AND ms.state = 'infected'
                    AND NOT EXISTS (SELECT 1 FROM malware_release mr WHERE mr.sha256 = ms.sha256))
ORDER BY r.precedence;

-- name: HexSetDocs :execrows
-- Names the documentation of a release (R-HEX-013): the item a publish, a copy, a restore or a remote's fill stored. No release, no row.
UPDATE hex_releases SET docs_item_id = sqlc.arg(docs_item_id)::bigint
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text;

-- name: HexSetRetirement :execrows
-- Retires a release with Hex's reason and the message, changes them, or unretires it with a NULL reason and no message (R-HEX-014).
UPDATE hex_releases SET retired_reason = sqlc.narg(retired_reason)::smallint, retired_msg = sqlc.arg(retired_msg)::text, changed_at = now()
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text;

-- name: HexCopyRelease :execrows
-- Records a release a copy stored in the target repository (R-HEX-014): the source's row with its checksums, requirements, metadata,
-- README and retirement, under the target and the copied tarball, published now. The fields of an upstream's file Quader does not know
-- stay with the remote (Q-HEX-44). A row of the version without a held tarball is replaced, as a publish replaces it; the copier has
-- admitted the release under the package's row lock.
INSERT INTO hex_releases (repo_id, name, version, precedence, item_id, inner_checksum, outer_checksum, requirements, meta, readme_name,
                          readme, readme_cut, retired_reason, retired_msg)
SELECT sqlc.arg(to_repo_id)::bigint, s.name, s.version, s.precedence, sqlc.arg(item_id)::bigint, s.inner_checksum, s.outer_checksum,
       (SELECT COALESCE(jsonb_agg(e.v - 'unknown' ORDER BY e.n), '[]') FROM jsonb_array_elements(s.requirements) WITH ORDINALITY AS e (v, n)),
       s.meta, s.readme_name, s.readme, s.readme_cut, s.retired_reason, s.retired_msg
FROM hex_releases s
WHERE s.repo_id = sqlc.arg(from_repo_id)::bigint AND s.name = sqlc.arg(name)::text AND s.version = sqlc.arg(version)::text
ON CONFLICT (repo_id, name, version) DO UPDATE
   SET precedence = EXCLUDED.precedence, item_id = EXCLUDED.item_id, docs_item_id = NULL, inner_checksum = EXCLUDED.inner_checksum,
       outer_checksum = EXCLUDED.outer_checksum, requirements = EXCLUDED.requirements, meta = EXCLUDED.meta,
       readme_name = EXCLUDED.readme_name, readme = EXCLUDED.readme, readme_cut = EXCLUDED.readme_cut,
       retired_reason = EXCLUDED.retired_reason, retired_msg = EXCLUDED.retired_msg, unknown = '', published_at = now(),
       changed_at = now();

-- name: HexCallerEmail :many
-- The e-mail address of the user a request comes from, for api/users/me (R-HEX-015); no row for a service account or a CI identity.
SELECT COALESCE(u.email, '')::text AS email FROM app_user u WHERE u.principal_id = sqlc.arg(principal_id)::text::uuid;

-- name: HexStoredVersions :many
-- At most max_rows versions of a package whose tarball is live, the newest publish first (R-API-029).
SELECT r.version
FROM hex_releases r
JOIN items i ON i.id = r.item_id AND i.repo_id = r.repo_id AND i.trashed_at IS NULL
WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.name = sqlc.arg(name)::text
ORDER BY r.published_at DESC, r.precedence DESC
LIMIT sqlc.arg(max_rows)::bigint;
