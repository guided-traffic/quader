-- The statements of a Go remote's checksum database (internal/formatdata/go; formats/go.md R-GO-012, R-GO-014): the record of a stored
-- version, replaced when a lookup answers again (Q-GO-45), and the newest verified tree head of a database, swapped only for the one the
-- caller read.

-- name: GomodSumRecord :many
-- The record of a version a remote stored, with when it was taken.
SELECT state, zip_hash, mod_hash, database, recorded_at
FROM gomod_sumdb_records
WHERE repo_id = sqlc.arg(repo_id)::bigint AND module = sqlc.arg(module)::text AND version = sqlc.arg(version)::text;

-- name: GomodSumServed :many
-- What decides whether a remote serves a stored .zip or .mod of a version, in one statement by three primary keys (Q-GO-10790): the
-- repository's checksum policy, checksum database and private paths, empty for one that is not set, the version's record, with an empty
-- state where there is none, and the h1: hash of the stored zip, empty for a zip that was never stored. No row: no such repository.
SELECT COALESCE(r.config #>> '{remote,integrity,checksumPolicy}', '')::text AS policy,
       COALESCE(r.config #>> '{go,checksumDatabase}', '')::text AS checksum_database,
       COALESCE(r.config #>> '{go,privatePaths}', '')::text AS private_paths,
       COALESCE(s.state, '')::text AS state, COALESCE(s.zip_hash, '')::text AS zip_hash, COALESCE(s.mod_hash, '')::text AS mod_hash,
       COALESCE(s.database, '')::text AS database, s.recorded_at,
       COALESCE(v.zip_hash, '')::text AS stored_zip_hash
FROM repositories r
LEFT JOIN gomod_sumdb_records s ON s.repo_id = r.id AND s.module = sqlc.arg(module)::text AND s.version = sqlc.arg(version)::text
LEFT JOIN gomod_versions v ON v.repo_id = r.id AND v.module = sqlc.arg(module)::text AND v.version = sqlc.arg(version)::text
WHERE r.id = sqlc.arg(repo_id)::bigint;

-- name: GomodPutSumRecord :exec
-- Records what a lookup of a version answered: it replaces the version's record, which the plan it was taken under no longer holds
-- (Q-GO-45).
INSERT INTO gomod_sumdb_records (repo_id, module, version, state, zip_hash, mod_hash, database)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(module)::text, sqlc.arg(version)::text, sqlc.arg(state)::text, sqlc.arg(zip_hash)::text,
        sqlc.arg(mod_hash)::text, sqlc.arg(database)::text)
ON CONFLICT (repo_id, module, version) DO UPDATE
SET state = EXCLUDED.state, zip_hash = EXCLUDED.zip_hash, mod_hash = EXCLUDED.mod_hash, database = EXCLUDED.database, recorded_at = now();

-- name: GomodAddSumRecord :exec
-- Records a version a fill stored without a lookup (notChecked) where it has no record: a lookup's record of the same fill stands.
INSERT INTO gomod_sumdb_records (repo_id, module, version, state, zip_hash, mod_hash, database)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(module)::text, sqlc.arg(version)::text, sqlc.arg(state)::text, sqlc.arg(zip_hash)::text,
        sqlc.arg(mod_hash)::text, sqlc.arg(database)::text)
ON CONFLICT (repo_id, module, version) DO NOTHING;

-- name: GomodSumHead :many
-- The newest verified tree head of a database.
SELECT note FROM gomod_sumdb_heads WHERE key = sqlc.arg(key)::text;

-- name: GomodInsertSumHead :execrows
-- The first tree head of a database; 0 rows when another request recorded one meanwhile.
INSERT INTO gomod_sumdb_heads (key, note) VALUES (sqlc.arg(key)::text, sqlc.arg(note)::bytea)
ON CONFLICT (key) DO NOTHING;

-- name: GomodSwapSumHead :execrows
-- Replaces the tree head the caller read with a newer one; 0 rows when another request replaced it meanwhile.
UPDATE gomod_sumdb_heads SET note = sqlc.arg(next)::bytea, updated_at = now()
WHERE key = sqlc.arg(key)::text AND note = sqlc.arg(old)::bytea;

-- name: BackupGomodDeleteRemoteSumRecords :execrows
-- The records of one Go remote after its cache was emptied (R-BAK-008, R-GO-010): a version fetched again is looked up again.
DELETE FROM gomod_sumdb_records WHERE repo_id = sqlc.arg(repo_id)::bigint;

-- name: GomodCopySumRecord :exec
-- The record of a version a copy stored in the target repository, now or before (R-GO-009, Q-GO-42, Q-GO-16941): the source's verified
-- record, under the target, where its two hashes are those of the target's live version. It replaces the record the target holds
-- (Q-GO-23371); any other record of the source writes nothing.
INSERT INTO gomod_sumdb_records (repo_id, module, version, state, zip_hash, mod_hash, database)
SELECT v.repo_id, s.module, s.version, s.state, s.zip_hash, s.mod_hash, s.database
FROM gomod_sumdb_records s
JOIN gomod_versions v ON v.repo_id = sqlc.arg(to_repo_id)::bigint AND v.module = s.module AND v.version = s.version AND v.state = 'live'
  AND v.zip_hash = s.zip_hash AND v.mod_hash = s.mod_hash
WHERE s.repo_id = sqlc.arg(from_repo_id)::bigint AND s.module = sqlc.arg(module)::text AND s.version = sqlc.arg(version)::text
  AND s.state = 'verified'
ON CONFLICT (repo_id, module, version) DO UPDATE
SET state = EXCLUDED.state, zip_hash = EXCLUDED.zip_hash, mod_hash = EXCLUDED.mod_hash, database = EXCLUDED.database, recorded_at = now();

-- name: GomodHoldsUnverified :one
-- Whether a repository holds a live version of a module that no verified record of the database, by its identity (Q-GO-23370), proves
-- with the version's own two hashes (R-GO-014, Q-GO-42): such a version keeps the module private to a virtual's relay.
SELECT EXISTS (
    SELECT 1 FROM gomod_versions v
    WHERE v.repo_id = sqlc.arg(repo_id)::bigint AND v.module = sqlc.arg(module)::text AND v.state = 'live'
      AND NOT EXISTS (SELECT 1 FROM gomod_sumdb_records r
                      WHERE r.repo_id = v.repo_id AND r.module = v.module AND r.version = v.version AND r.state = 'verified'
                        AND r.database = sqlc.arg(database)::text AND r.zip_hash = v.zip_hash AND r.mod_hash = v.mod_hash))::bool;
