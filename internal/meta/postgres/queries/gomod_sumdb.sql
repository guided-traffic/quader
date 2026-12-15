-- The statements of a Go remote's checksum database (internal/formatdata/go; formats/go.md R-GO-012, R-GO-014): the record of a stored
-- version, replaced when a lookup answers again (Q-GO-45), and the newest verified tree head of a database, swapped only for the one the
-- caller read.

-- name: GomodSumRecord :many
-- The record of a version a remote stored, with when it was taken.
SELECT state, zip_hash, mod_hash, database, recorded_at
FROM gomod_sumdb_records
WHERE repo_id = sqlc.arg(repo_id)::bigint AND module = sqlc.arg(module)::text AND version = sqlc.arg(version)::text;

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
-- The record of a version a copy stored in the target repository (R-GO-009, Q-GO-42): the source's verified record, under the target. A
-- record of another state, and a version the target recorded before, write nothing.
INSERT INTO gomod_sumdb_records (repo_id, module, version, state, zip_hash, mod_hash, database)
SELECT sqlc.arg(to_repo_id)::bigint, s.module, s.version, s.state, s.zip_hash, s.mod_hash, s.database
FROM gomod_sumdb_records s
WHERE s.repo_id = sqlc.arg(from_repo_id)::bigint AND s.module = sqlc.arg(module)::text AND s.version = sqlc.arg(version)::text
  AND s.state = 'verified'
ON CONFLICT (repo_id, module, version) DO NOTHING;

-- name: GomodHoldsUnverified :one
-- Whether a repository holds a live version of a module that no verified record of the database proves with the version's own two
-- hashes (R-GO-014, Q-GO-42): such a version keeps the module private to a virtual's relay.
SELECT EXISTS (
    SELECT 1 FROM gomod_versions v
    WHERE v.repo_id = sqlc.arg(repo_id)::bigint AND v.module = sqlc.arg(module)::text AND v.state = 'live'
      AND NOT EXISTS (SELECT 1 FROM gomod_sumdb_records r
                      WHERE r.repo_id = v.repo_id AND r.module = v.module AND r.version = v.version AND r.state = 'verified'
                        AND r.database = sqlc.arg(database)::text AND r.zip_hash = v.zip_hash AND r.mod_hash = v.mod_hash))::bool;
