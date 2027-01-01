-- The statements of the Cargo data port (internal/formatdata/cargo; formats/cargo.md R-CARGO-004, R-CARGO-006, R-CARGO-010 to
-- R-CARGO-014): the row of a crate version a publish or a copy writes, the checks of a version and of a name's spelling, a crate's
-- lines in the order of their publishes, the yank of a version, its removal and restore, the search of a local repository, a crate's
-- stored versions and what the screens show of a version (R-CARGO-024); of a remote, the upstream's index file it stores and the
-- upstream's later lines of the versions it holds. The canonical name, the canonical version and the line are built by the format.

-- name: CargoVersion :many
-- The row of a crate version, whatever its state: a deleted row is the version's tombstone.
SELECT name, version, cksum, line, yanked, yank_reason, state, published_at, changed_at
FROM cargo_versions
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name_canon = sqlc.arg(name_canon)::text
  AND version_canon = sqlc.arg(version_canon)::text;

-- name: CargoSpelling :many
-- The spelling of a crate the repository holds or held: a tombstone keeps the spelling, as every Cargo.lock that pinned the crate does.
SELECT name
FROM cargo_versions
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name_canon = sqlc.arg(name_canon)::text
ORDER BY seq
LIMIT 1;

-- name: CargoPutVersion :exec
-- Records a stored version: a publish's, not yanked, or a remote's .crate with its line's yanked (formats/cargo.md R-CARGO-015). A row
-- of the version that is a tombstone holds the same checksum (the format checked it under the crate's lock) and becomes live again with
-- the new publish's line, facts and place in the order of the publishes.
INSERT INTO cargo_versions (repo_id, name_canon, name, version_canon, version, cksum, line, yanked, facts, readme, readme_cut)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name_canon)::text, sqlc.arg(name)::text, sqlc.arg(version_canon)::text,
        sqlc.arg(version)::text, sqlc.arg(cksum)::bytea, sqlc.arg(line)::bytea, sqlc.arg(yanked)::boolean, sqlc.arg(facts)::jsonb,
        sqlc.arg(readme)::bytea, sqlc.arg(readme_cut)::boolean)
ON CONFLICT (repo_id, name_canon, version_canon) DO UPDATE
   SET name = EXCLUDED.name, version = EXCLUDED.version, seq = DEFAULT, cksum = EXCLUDED.cksum, line = EXCLUDED.line, yanked = EXCLUDED.yanked,
       yank_reason = '', facts = EXCLUDED.facts, readme = EXCLUDED.readme, readme_cut = EXCLUDED.readme_cut, published_at = now(),
       changed_at = now(), state = 'live', removed_at = NULL;

-- name: CargoLines :many
-- The live lines of a crate in the order of their publishes, each with its row's spelling: its index file (R-CARGO-006), a remote's held
-- lines (R-CARGO-016).
SELECT name, version, line, changed_at
FROM cargo_versions
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name_canon = sqlc.arg(name_canon)::text AND state = 'live'
ORDER BY seq;

-- name: CargoSetYank :execrows
-- Sets a live version's yanked, its line and its reason (R-CARGO-012); a row that holds them already is left as it is.
UPDATE cargo_versions
   SET yanked = sqlc.arg(yanked)::boolean, yank_reason = sqlc.arg(yank_reason)::text, line = sqlc.arg(line)::bytea, changed_at = now()
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name_canon = sqlc.arg(name_canon)::text
   AND version_canon = sqlc.arg(version_canon)::text AND state = 'live'
   AND (yanked, yank_reason) IS DISTINCT FROM (sqlc.arg(yanked)::boolean, sqlc.arg(yank_reason)::text);

-- name: CargoSetRemoteLine :execrows
-- Sets a remote's live version's line and yanked as its upstream's index file now lists them (R-CARGO-016); the upstream gives no reason.
-- A row that holds the line already is left as it is.
UPDATE cargo_versions
   SET line = sqlc.arg(line)::bytea, yanked = sqlc.arg(yanked)::boolean, yank_reason = '', changed_at = now()
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name_canon = sqlc.arg(name_canon)::text
   AND version_canon = sqlc.arg(version_canon)::text AND state = 'live' AND line <> sqlc.arg(line)::bytea;

-- name: CargoSetRemoteFacts :exec
-- Sets the facts and the README of a remote's live version as a second read of its stored .crate found them (storage.md Q-STOR-8750); its
-- line, its place and its times stay.
UPDATE cargo_versions
   SET facts = sqlc.arg(facts)::jsonb, readme = sqlc.arg(readme)::bytea, readme_cut = sqlc.arg(readme_cut)::boolean
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name_canon = sqlc.arg(name_canon)::text
   AND version_canon = sqlc.arg(version_canon)::text AND state = 'live';

-- name: CargoRemoteIndex :one
-- The upstream's index file a remote stores at path (R-CARGO-015): the blob of the stored metadata entry and its size, which the .crate's
-- address and its fill read the line from. No row: none is stored.
SELECT e.blob_sha256, b.size
  FROM remote_cache_entries e
  JOIN blobs b ON b.sha256 = e.blob_sha256
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.path = sqlc.arg(path)::text AND e.variant = '' AND e.kind = 'metadata';

-- name: CargoHoldRemoteIndex :one
-- The blob of the index file a remote stores at path, its row held for the fill of a .crate before the crate's package row is locked: a
-- fill of the document waits until the caller's transaction ended and then sees what it wrote (architecture.md Q-ARCH-150140). It joins
-- nothing: after a wait the row is read anew and a joined blob would not be.
SELECT e.blob_sha256
  FROM remote_cache_entries e
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.path = sqlc.arg(path)::text AND e.variant = '' AND e.kind = 'metadata'
   FOR SHARE OF e;

-- name: CargoViewVersions :many
-- What the screens show of package versions by their ids (formats/cargo.md R-CARGO-024), from the live row of the version's repository,
-- crate and version without its build metadata: the facts of the publish or of a remote's fill, the yank and its reason, whether a README is kept and whether
-- it was cut; the line only with with_line and the README's text only with with_readme, which a list of versions never reads.
SELECT pv.id, v.facts::text AS facts, v.yanked, v.yank_reason,
       (CASE WHEN sqlc.arg(with_line)::boolean THEN v.line ELSE ''::bytea END)::bytea AS line,
       (CASE WHEN sqlc.arg(with_readme)::boolean THEN v.readme ELSE ''::bytea END)::bytea AS readme,
       octet_length(v.readme) > 0 AS has_readme, v.readme_cut
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
  JOIN cargo_versions v ON v.repo_id = p.repo_id AND v.name_canon = p.name AND v.version_canon = split_part(pv.version, '+', 1)
 WHERE pv.id = ANY(sqlc.arg(ids)::bigint[]) AND v.state = 'live';

-- name: CargoViewFind :many
-- Versions of the given Cargo repositories (qualified names, <project>/<key>) whose description contains the text in any case (text is
-- textfold.Pattern of it, Q-HA-511) or whose keywords hold the keyword; one of text and keyword is set (formats/cargo.md R-CARGO-024). At
-- most max_rows rows; the caller asks for one more than it accepts and intersects the ids with what the subject may read.
SELECT pv.id
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
  JOIN repositories r ON r.id = p.repo_id
  JOIN project rp ON rp.id = r.project_id
 WHERE pv.trashed_at IS NULL AND r.format = 'cargo'
   AND (rp.key || '/' || r.key) = ANY(sqlc.arg(repos)::text[])
   AND ((sqlc.arg(text)::text <> '' AND COALESCE(pv.attributes ->> 'description', '') ~ sqlc.arg(text)::text)
     OR (sqlc.arg(keyword)::text <> '' AND jsonb_typeof(pv.attributes -> 'keywords') = 'array'
         AND (pv.attributes -> 'keywords') @> to_jsonb(sqlc.arg(keyword)::text)))
 ORDER BY pv.id
 LIMIT sqlc.arg(max_rows)::int;

-- name: CargoVersionLines :many
-- The index lines of the given package versions, for the task describe's reading of their dependencies (R-API-086): the live row of
-- the version's repository, crate and version without its build metadata. A version without a live row is absent.
SELECT pv.id, c.line
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
  JOIN cargo_versions c ON c.repo_id = p.repo_id AND c.name_canon = p.name AND c.version_canon = split_part(pv.version, '+', 1)
 WHERE pv.id = ANY(sqlc.arg(ids)::bigint[]) AND c.state = 'live';

-- name: CargoSearch :many
-- The crates of a local repository whose canonical name contains the canonical query (R-CARGO-014), the exact name first and then by
-- name, at most max_crates of them, each with its live versions in the order of their publishes, whether each is yanked, whether it is a
-- copy of an upstream's and the description its publish sent.
WITH found AS (
    SELECT DISTINCT name_canon
    FROM cargo_versions
    WHERE repo_id = sqlc.arg(repo_id)::bigint AND state = 'live' AND strpos(name_canon, sqlc.arg(query)::text) > 0
    ORDER BY name_canon
)
SELECT f.name_canon,
       (array_agg(v.name ORDER BY v.seq))[1]::text AS name,
       array_agg(v.version ORDER BY v.seq)::text[] AS versions,
       array_agg(v.yanked ORDER BY v.seq)::boolean[] AS yanked,
       array_agg(COALESCE(pv.upstream, false) ORDER BY v.seq)::boolean[] AS upstream,
       array_agg(COALESCE(v.facts ->> 'description', '') ORDER BY v.seq)::text[] AS descriptions
FROM (SELECT name_canon FROM found ORDER BY name_canon <> sqlc.arg(query)::text, name_canon LIMIT sqlc.arg(max_crates)::bigint) f
JOIN cargo_versions v ON v.repo_id = sqlc.arg(repo_id)::bigint AND v.name_canon = f.name_canon AND v.state = 'live'
LEFT JOIN packages p ON p.repo_id = v.repo_id AND p.name = v.name_canon
LEFT JOIN package_versions pv ON pv.package_id = p.id AND split_part(pv.version, '+', 1) = v.version_canon AND pv.trashed_at IS NULL
GROUP BY f.name_canon
ORDER BY f.name_canon <> sqlc.arg(query)::text, f.name_canon;

-- name: CargoStoredVersions :many
-- The live versions of a crate, the newest publish first.
SELECT version
FROM cargo_versions
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name_canon = sqlc.arg(name_canon)::text AND state = 'live'
ORDER BY seq DESC
LIMIT sqlc.arg(max_rows)::bigint;

-- name: CargoRemoveVersion :execrows
-- Moves a version's row to the trash or to its tombstone (R-CARGO-013): its line leaves the index file, its checksum and spelling stay.
-- A row that is a tombstone already stays one.
UPDATE cargo_versions
   SET state = sqlc.arg(state)::text, removed_at = COALESCE(removed_at, now())
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name_canon = sqlc.arg(name_canon)::text
   AND version_canon = sqlc.arg(version_canon)::text AND state <> 'deleted';

-- name: CargoRestoreVersion :execrows
-- Brings a version's row back from the trash (R-CARGO-013): its line is listed again at its place in the order of the publishes, and
-- the restore is its line's last change.
UPDATE cargo_versions
   SET state = 'live', removed_at = NULL, changed_at = now()
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name_canon = sqlc.arg(name_canon)::text
   AND version_canon = sqlc.arg(version_canon)::text AND state = 'trashed';

-- name: CargoCopyVersion :execrows
-- Records a version a copy stored in the target repository (R-CARGO-013): the source's live row with its line, its checksum and its
-- yank, under the target, as a publish of the same line. A tombstone of the version in the target holds the same checksum (the format
-- checked it under the crate's lock) and becomes live again, last in the order of the publishes. No row is written when the source
-- holds no live row of the version.
INSERT INTO cargo_versions (repo_id, name_canon, name, version_canon, version, cksum, line, yanked, yank_reason, facts, readme,
                            readme_cut)
SELECT sqlc.arg(to_repo_id)::bigint, s.name_canon, s.name, s.version_canon, s.version, s.cksum, s.line, s.yanked, s.yank_reason,
       s.facts, s.readme, s.readme_cut
FROM cargo_versions s
WHERE s.repo_id = sqlc.arg(from_repo_id)::bigint AND s.name_canon = sqlc.arg(name_canon)::text
  AND s.version_canon = sqlc.arg(version_canon)::text AND s.state = 'live'
ON CONFLICT (repo_id, name_canon, version_canon) DO UPDATE
   SET name = EXCLUDED.name, version = EXCLUDED.version, seq = DEFAULT, cksum = EXCLUDED.cksum, line = EXCLUDED.line,
       yanked = EXCLUDED.yanked, yank_reason = EXCLUDED.yank_reason, facts = EXCLUDED.facts, readme = EXCLUDED.readme,
       readme_cut = EXCLUDED.readme_cut, published_at = now(), changed_at = now(), state = 'live', removed_at = NULL;
