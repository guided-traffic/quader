-- The statements of the Cargo data port (internal/formatdata/cargo; formats/cargo.md R-CARGO-004, R-CARGO-006, R-CARGO-010 to
-- R-CARGO-012, R-CARGO-014): the row of a crate version a publish writes, the checks of a version and of a name's spelling, a crate's
-- lines in the order of their publishes, the yank of a version, the search of a local repository and a crate's stored versions. The
-- canonical name, the canonical version and the line are built by the format.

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
-- Records a stored version. A row of the version that is a tombstone holds the same checksum (the format checked it under the crate's
-- lock) and becomes live again with the new publish's line, facts and place in the order of the publishes.
INSERT INTO cargo_versions (repo_id, name_canon, name, version_canon, version, cksum, line, facts, readme, readme_cut)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name_canon)::text, sqlc.arg(name)::text, sqlc.arg(version_canon)::text,
        sqlc.arg(version)::text, sqlc.arg(cksum)::bytea, sqlc.arg(line)::bytea, sqlc.arg(facts)::jsonb, sqlc.arg(readme)::bytea,
        sqlc.arg(readme_cut)::boolean)
ON CONFLICT (repo_id, name_canon, version_canon) DO UPDATE
   SET name = EXCLUDED.name, version = EXCLUDED.version, seq = DEFAULT, cksum = EXCLUDED.cksum, line = EXCLUDED.line, yanked = false,
       yank_reason = '', facts = EXCLUDED.facts, readme = EXCLUDED.readme, readme_cut = EXCLUDED.readme_cut, published_at = now(),
       changed_at = now(), state = 'live', removed_at = NULL;

-- name: CargoLines :many
-- The live lines of a crate in the order of their publishes: its index file (R-CARGO-006).
SELECT version, line, changed_at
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

-- name: CargoYanks :many
-- The yanked live versions of the crates named, of one repository: what the screens mark, by canonical name and canonical version.
SELECT name_canon, version_canon, yank_reason
FROM cargo_versions
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name_canon = ANY (sqlc.arg(name_canons)::text[]) AND state = 'live' AND yanked;

-- name: CargoSearch :many
-- The crates of a local repository whose canonical name contains the canonical query (R-CARGO-014), the exact name first and then by
-- name, at most max_crates of them, each with its live versions in the order of their publishes, whether each is yanked and the
-- description its publish sent.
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
       array_agg(COALESCE(v.facts ->> 'description', '') ORDER BY v.seq)::text[] AS descriptions
FROM (SELECT name_canon FROM found ORDER BY name_canon <> sqlc.arg(query)::text, name_canon LIMIT sqlc.arg(max_crates)::bigint) f
JOIN cargo_versions v ON v.repo_id = sqlc.arg(repo_id)::bigint AND v.name_canon = f.name_canon AND v.state = 'live'
GROUP BY f.name_canon
ORDER BY f.name_canon <> sqlc.arg(query)::text, f.name_canon;

-- name: CargoStoredVersions :many
-- The live versions of a crate, the newest publish first.
SELECT version
FROM cargo_versions
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name_canon = sqlc.arg(name_canon)::text AND state = 'live'
ORDER BY seq DESC
LIMIT sqlc.arg(max_rows)::bigint;
