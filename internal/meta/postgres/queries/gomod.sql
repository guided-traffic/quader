-- The statements of the Go data port (internal/formatdata/go; formats/go.md R-GO-005, R-GO-007, R-GO-009, R-GO-010, Q-GO-2): the row of
-- a module version a publish, a copy or a remote's fill writes, the checks of a version and of a path's case under the lock of the path's fold, a
-- module's stored versions, the row's move to the trash or to its tombstone and back, and the purge of a remote's rows. The module path is as written; its fold and the canonical version are
-- built by the format.

-- name: GomodVersion :many
-- The row of a module version, whatever its state: a deleted row is the version's tombstone.
SELECT zip_hash, mod_hash, state, published_at
FROM gomod_versions
WHERE repo_id = sqlc.arg(repo_id)::bigint AND module = sqlc.arg(module)::text AND version = sqlc.arg(version)::text;

-- name: GomodLockFolded :exec
-- Takes the transaction's advisory lock of a module path's fold in a repository: the commits of paths of one fold wait on it in turn.
SELECT pg_advisory_xact_lock(hashtextextended('gomod_versions:' || sqlc.arg(repo_id)::bigint::text || ':' || sqlc.arg(module_folded)::text, 0));

-- name: GomodConfused :many
-- A live module whose path is the folded path and is not the path itself.
SELECT module
FROM gomod_versions
WHERE repo_id = sqlc.arg(repo_id)::bigint AND module_folded = sqlc.arg(module_folded)::text AND module <> sqlc.arg(module)::text
  AND state = 'live'
ORDER BY module
LIMIT 1;

-- name: GomodPutVersion :exec
-- Records a stored version. A row of the version that is a tombstone holds the same hashes (the format checked them under the package's
-- lock) and becomes live again with the new publish's facts.
INSERT INTO gomod_versions (repo_id, module, module_folded, version, zip_hash, mod_hash, facts, readme_name, readme, readme_cut)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(module)::text, sqlc.arg(module_folded)::text, sqlc.arg(version)::text,
        sqlc.arg(zip_hash)::text, sqlc.arg(mod_hash)::text, sqlc.arg(facts)::jsonb, sqlc.arg(readme_name)::text,
        sqlc.arg(readme)::bytea, sqlc.arg(readme_cut)::boolean)
ON CONFLICT (repo_id, module, version) DO UPDATE
   SET module_folded = EXCLUDED.module_folded, zip_hash = EXCLUDED.zip_hash, mod_hash = EXCLUDED.mod_hash, facts = EXCLUDED.facts,
       readme_name = EXCLUDED.readme_name, readme = EXCLUDED.readme, readme_cut = EXCLUDED.readme_cut, published_at = now(),
       state = 'live', removed_at = NULL;

-- name: GomodCopyVersion :execrows
-- Records a version a copy stored in the target repository (R-GO-009, Q-GO-40): the source's live row, its two h1: hashes, its facts
-- and its README, under the target; a tombstone of the version in the target holds the same hashes (the format checked them under the
-- module's lock) and becomes live again. No row is written when the source holds no live row of the version.
INSERT INTO gomod_versions (repo_id, module, module_folded, version, zip_hash, mod_hash, facts, readme_name, readme, readme_cut)
SELECT sqlc.arg(to_repo_id)::bigint, s.module, s.module_folded, s.version, s.zip_hash, s.mod_hash, s.facts, s.readme_name, s.readme,
       s.readme_cut
FROM gomod_versions s
WHERE s.repo_id = sqlc.arg(from_repo_id)::bigint AND s.module = sqlc.arg(module)::text AND s.version = sqlc.arg(version)::text
  AND s.state = 'live'
ON CONFLICT (repo_id, module, version) DO UPDATE
   SET module_folded = EXCLUDED.module_folded, zip_hash = EXCLUDED.zip_hash, mod_hash = EXCLUDED.mod_hash, facts = EXCLUDED.facts,
       readme_name = EXCLUDED.readme_name, readme = EXCLUDED.readme, readme_cut = EXCLUDED.readme_cut, published_at = now(),
       state = 'live', removed_at = NULL;

-- name: GomodStoredVersions :many
-- The live versions of a module, the newest publish first.
SELECT version
FROM gomod_versions
WHERE repo_id = sqlc.arg(repo_id)::bigint AND module = sqlc.arg(module)::text AND state = 'live'
ORDER BY published_at DESC, version
LIMIT sqlc.arg(max_rows)::bigint;

-- name: GomodRemoveVersion :execrows
-- Moves a version's row to the trash or to its tombstone (R-GO-009); a row that is a tombstone already stays one, with its hashes.
UPDATE gomod_versions
   SET state = sqlc.arg(state)::text, removed_at = COALESCE(removed_at, now())
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND module = sqlc.arg(module)::text AND version = sqlc.arg(version)::text
   AND state <> 'deleted';

-- name: GomodRestoreVersion :execrows
-- Brings a version's row back from the trash (R-GO-009).
UPDATE gomod_versions
   SET state = 'live', removed_at = NULL
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND module = sqlc.arg(module)::text AND version = sqlc.arg(version)::text
   AND state = 'trashed';

-- name: BackupGomodDeleteRemoteVersions :execrows
-- The version rows of one Go remote after its cache was emptied (R-BAK-008, R-GO-010): a remote keeps no tombstone, so a version the
-- upstream still serves is fetched and recorded again.
DELETE FROM gomod_versions WHERE repo_id = sqlc.arg(repo_id)::bigint;
