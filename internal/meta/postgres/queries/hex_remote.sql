-- The statements of the class remote of the Hex format (internal/formatdata/hex; formats/hex.md R-HEX-016, R-HEX-017): the releases of
-- the upstream's verified Package, the package itself, the tarballs and documentation the remote stored, and the upstream's key lists.
-- A release whose tarball the remote holds has an item_id; its checksums and dependencies are those the tarball was read with. When the
-- upstream's verified Package names another outer checksum for it, the fill removes the tarball first (HexHeldReplaced, Q-HEX-108), and
-- the row then takes the upstream's.

-- name: HexPutPackage :many
-- Records that an upstream's Package was read and verified; changed is true for a first read and for other fields Quader does not know.
WITH before AS (
    SELECT b.unknown FROM hex_packages b WHERE b.repo_id = sqlc.arg(repo_id)::bigint AND b.name = sqlc.arg(name)::text
)
INSERT INTO hex_packages AS p (repo_id, name, read_at, unknown)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, now(), sqlc.arg(unknown)::bytea)
ON CONFLICT (repo_id, name) DO UPDATE SET read_at = now(), unknown = EXCLUDED.unknown
RETURNING (NOT EXISTS (SELECT 1 FROM before WHERE before.unknown = p.unknown))::boolean AS changed;

-- name: HexPackage :many
-- What a remote keeps of an upstream's Package besides its releases.
SELECT read_at, unknown FROM hex_packages WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text;

-- name: HexDropUnlisted :execrows
-- Drops the releases of a package the upstream lists no longer and whose tarball the remote does not hold (Q-REPO-494).
DELETE FROM hex_releases
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND item_id IS NULL
   AND version <> ALL(sqlc.arg(versions)::text[]);

-- name: HexHeldReplaced :many
-- The releases of a package whose tarball the remote holds and for whose version an upstream's verified Package names another outer
-- checksum (Q-HEX-108): the upstream replaced the release since the remote stored it. Read in the fill's transaction after the package's
-- lock, with the row's lock, so that a tarball's fill of the same release waits for the replacement and then finds the new checksum.
SELECT r.version, r.outer_checksum, ((sqlc.arg(outer_checksums)::bytea[])[i])::bytea AS listed_checksum, r.item_id::bigint AS item_id
  FROM hex_releases r
  JOIN generate_series(1, cardinality(sqlc.arg(versions)::text[])) AS i ON r.version = (sqlc.arg(versions)::text[])[i]
 WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.name = sqlc.arg(name)::text AND r.item_id IS NOT NULL
   AND r.outer_checksum <> (sqlc.arg(outer_checksums)::bytea[])[i]
 ORDER BY r.precedence
   FOR UPDATE OF r;

-- name: HexRemoteSettings :one
-- The hex member of a remote's settings, read in a fill's transaction (Q-HEX-110). The fill shares the lock of the repository's settings,
-- which an update takes exclusively, and reads the keys in the statement after it (proxy.SettingsChecked): an update committed before and
-- is read here, or waits for the fill and then drops what it recorded.
SELECT COALESCE(config -> 'hex', '{}'::jsonb)::text AS hex
  FROM repositories
 WHERE id = sqlc.arg(repo_id)::bigint;

-- name: HexDropKeyLists :exec
-- Drops the upstream's key lists a remote keeps, after a change of the keys they were checked with (Q-HEX-110).
DELETE FROM hex_key_lists WHERE repo_id = sqlc.arg(repo_id)::bigint;

-- name: HexPutUpstreamReleases :execrows
-- Writes the releases of an upstream's Package, one statement for all of them, and touches no row that says the same already. A reason
-- below 0 is no retirement; a publication time is in microseconds of Unix time, 0 for none. A row that holds no tarball takes the
-- upstream's checksums and dependencies; where its outer checksum changes, the metadata and the README its former tarball brought go with
-- it, and the next tarball's fill writes them anew.
INSERT INTO hex_releases AS r (repo_id, name, version, precedence, inner_checksum, outer_checksum, requirements, retired_reason,
                               retired_msg, unknown, published_at)
SELECT sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, (sqlc.arg(versions)::text[])[i], (sqlc.arg(precedences)::bytea[])[i],
       (sqlc.arg(inner_checksums)::bytea[])[i], (sqlc.arg(outer_checksums)::bytea[])[i], (sqlc.arg(requirements)::text[])[i]::jsonb,
       CASE WHEN (sqlc.arg(retired_reasons)::integer[])[i] < 0 THEN NULL ELSE (sqlc.arg(retired_reasons)::integer[])[i] END,
       (sqlc.arg(retired_msgs)::text[])[i], (sqlc.arg(unknowns)::bytea[])[i],
       timestamptz 'epoch' + (sqlc.arg(published_micros)::bigint[])[i] * interval '1 microsecond'
  FROM generate_series(1, cardinality(sqlc.arg(versions)::text[])) AS i
ON CONFLICT (repo_id, name, version) DO UPDATE
   SET precedence = EXCLUDED.precedence, retired_reason = EXCLUDED.retired_reason, retired_msg = EXCLUDED.retired_msg,
       unknown = EXCLUDED.unknown, published_at = EXCLUDED.published_at, changed_at = now(),
       inner_checksum = CASE WHEN r.item_id IS NULL THEN EXCLUDED.inner_checksum ELSE r.inner_checksum END,
       outer_checksum = CASE WHEN r.item_id IS NULL THEN EXCLUDED.outer_checksum ELSE r.outer_checksum END,
       requirements = CASE WHEN r.item_id IS NULL THEN EXCLUDED.requirements ELSE r.requirements END,
       meta = CASE WHEN r.item_id IS NULL AND r.outer_checksum <> EXCLUDED.outer_checksum THEN '{}'::jsonb ELSE r.meta END,
       readme_name = CASE WHEN r.item_id IS NULL AND r.outer_checksum <> EXCLUDED.outer_checksum THEN '' ELSE r.readme_name END,
       readme = CASE WHEN r.item_id IS NULL AND r.outer_checksum <> EXCLUDED.outer_checksum THEN ''::bytea ELSE r.readme END,
       readme_cut = CASE WHEN r.item_id IS NULL AND r.outer_checksum <> EXCLUDED.outer_checksum THEN false ELSE r.readme_cut END
 WHERE (r.retired_reason, r.retired_msg, r.unknown, r.published_at)
       IS DISTINCT FROM (EXCLUDED.retired_reason, EXCLUDED.retired_msg, EXCLUDED.unknown, EXCLUDED.published_at)
    OR r.item_id IS NULL AND (r.inner_checksum, r.outer_checksum, r.requirements)
       IS DISTINCT FROM (EXCLUDED.inner_checksum, EXCLUDED.outer_checksum, EXCLUDED.requirements);

-- name: HexUpstreamReleases :many
-- The releases a remote lists of a package: those of the upstream's Package and those whose tarball it holds, in Elixir's order. A
-- release whose tarball the malware gate found infected is left out, as of a local (R-HEX-012). held says that the remote stores the
-- release's tarball, which ranks it before a listed one in a virtual repository (R-REPO-019 step 6).
SELECT r.version, r.inner_checksum, r.outer_checksum, r.requirements, r.retired_reason, r.retired_msg, r.unknown, r.published_at,
       r.changed_at, (i.id IS NOT NULL)::boolean AS held
FROM hex_releases r
LEFT JOIN items i ON i.id = r.item_id AND i.repo_id = r.repo_id
WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.name = sqlc.arg(name)::text
  AND i.trashed_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM malware_scan ms WHERE ms.sha256 = i.blob_sha256 AND ms.state = 'infected'
                    AND NOT EXISTS (SELECT 1 FROM malware_release mr WHERE mr.sha256 = ms.sha256))
ORDER BY r.precedence;

-- name: HexHoldRelease :execrows
-- Records the tarball a remote stored of a listed release: only while the row still names its outer checksum.
UPDATE hex_releases
   SET item_id = sqlc.arg(item_id)::bigint, meta = sqlc.arg(meta)::jsonb, readme_name = sqlc.arg(readme_name)::text,
       readme = sqlc.arg(readme)::bytea, readme_cut = sqlc.arg(readme_cut)::boolean
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text
   AND outer_checksum = sqlc.arg(outer_checksum)::bytea;

-- name: HexDropUpstreamPackages :exec
-- Drops what the cache cleanup's documents wrote (storage.md R-STOR-045): the packages' rows.
DELETE FROM hex_packages WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = ANY(sqlc.arg(names)::text[]);

-- name: HexDropUnheldReleases :exec
-- Drops the releases of packages whose tarballs the remote does not hold, with their packages' rows (storage.md R-STOR-045).
DELETE FROM hex_releases
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = ANY(sqlc.arg(names)::text[]) AND item_id IS NULL;

-- name: HexPutKeyList :exec
-- Keeps a key list that passed its checks as it came: the next one is held to its version (R-HEX-016).
INSERT INTO hex_key_lists (repo_id, list, body, read_at)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(list)::text, sqlc.arg(body)::bytea, now())
ON CONFLICT (repo_id, list) DO UPDATE SET body = EXCLUDED.body, read_at = now();

-- name: HexKeyLists :many
-- The upstream's key lists a remote keeps.
SELECT list, body FROM hex_key_lists WHERE repo_id = sqlc.arg(repo_id)::bigint;
