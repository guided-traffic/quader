-- The statements of the RubyGems data port (internal/formatdata/rubygems; formats/rubygems.md R-GEMS-003, R-GEMS-005, R-GEMS-006,
-- R-GEMS-009, R-GEMS-010, R-GEMS-012): a gem's spelling and info MD5, the lock that serializes the pushes of one name, a gem's files with
-- their info lines, the row of a file a push writes, the yank of a version, the files a repository lists and a file's kept
-- specification. The fold, the info line and the MD5 are built by the format.

-- name: RubyGemsGem :many
-- The gem of a fold: its spelling and the MD5 of its info as served.
SELECT name, info_md5
FROM rubygems_gems
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name_fold = sqlc.arg(name_fold)::text;

-- name: RubyGemsInsertGem :exec
-- Takes a fold for a spelling when the repository never held it; a push of another spelling that inserts at the same time waits here for
-- the first one's transaction (R-GEMS-003).
INSERT INTO rubygems_gems (repo_id, name_fold, name)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name_fold)::text, sqlc.arg(name)::text)
ON CONFLICT (repo_id, name_fold) DO NOTHING;

-- name: RubyGemsLockGem :one
-- Locks the gem of a fold for the rest of the transaction and reads the spelling it holds.
SELECT name
FROM rubygems_gems
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name_fold = sqlc.arg(name_fold)::text
FOR UPDATE;

-- name: RubyGemsFiles :many
-- Every file of a gem, in any state, without its specification: the push's checks (R-GEMS-010), the info file (R-GEMS-005), the yank.
SELECT g.name, f.version, f.platform, f.original_platform, f.sha256, f.size, f.prerelease, f.info_line, f.attestations, f.yanked,
       f.yank_reason, f.state, f.published_at, f.removed_at
FROM rubygems_files f
JOIN rubygems_gems g ON g.repo_id = f.repo_id AND g.name_fold = f.name_fold
WHERE f.repo_id = sqlc.arg(repo_id)::bigint AND f.name_fold = sqlc.arg(name_fold)::text
ORDER BY f.version, f.platform;

-- name: RubyGemsPutFile :execrows
-- Records a stored .gem as live, published at the time of the commit in microseconds since the epoch. A row of the same name, version and platform that is no longer live (a tombstone the format checked
-- under the gem's lock) becomes live again with the new push's fields.
INSERT INTO rubygems_files (repo_id, name_fold, version, platform, original_platform, sha256, size, prerelease, spec, info_line,
                            attestations, yanked, yank_reason, published_at)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name_fold)::text, sqlc.arg(version)::text, sqlc.arg(platform)::text,
        sqlc.arg(original_platform)::text, sqlc.arg(sha256)::bytea, sqlc.arg(size)::bigint, sqlc.arg(prerelease)::boolean,
        sqlc.arg(spec)::jsonb, sqlc.arg(info_line)::text, sqlc.arg(attestations)::boolean, sqlc.arg(yanked)::boolean,
        sqlc.arg(yank_reason)::text, timestamptz 'epoch' + sqlc.arg(published_at_us)::bigint * interval '1 microsecond')
ON CONFLICT (repo_id, name_fold, version, platform) DO UPDATE
   SET original_platform = EXCLUDED.original_platform, sha256 = EXCLUDED.sha256, size = EXCLUDED.size,
       prerelease = EXCLUDED.prerelease, spec = EXCLUDED.spec, info_line = EXCLUDED.info_line, attestations = EXCLUDED.attestations,
       yanked = EXCLUDED.yanked, yank_reason = EXCLUDED.yank_reason, published_at = EXCLUDED.published_at, changed_at = now(),
       state = 'live', removed_at = NULL
 WHERE rubygems_files.state <> 'live';

-- name: RubyGemsSetInfoMD5 :execrows
-- Writes the MD5 of a gem's info as served, after its files changed.
UPDATE rubygems_gems
   SET info_md5 = sqlc.arg(info_md5)::text, changed_at = now()
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name_fold = sqlc.arg(name_fold)::text;

-- name: RubyGemsSetYank :execrows
-- Sets the yank and its reason of every live file of a version (R-GEMS-012); a file that holds them already is left as it is.
UPDATE rubygems_files
   SET yanked = sqlc.arg(yanked)::boolean, yank_reason = sqlc.arg(yank_reason)::text, changed_at = now()
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name_fold = sqlc.arg(name_fold)::text AND version = sqlc.arg(version)::text
   AND state = 'live' AND (yanked, yank_reason) IS DISTINCT FROM (sqlc.arg(yanked)::boolean, sqlc.arg(yank_reason)::text);

-- name: RubyGemsListed :many
-- The files a repository lists, the live files of unyanked versions, with their gems' spellings and info MD5s, by the gem's name in bytes:
-- versions, names and the specs files (R-GEMS-005, R-GEMS-006).
SELECT g.name_fold, g.name, g.info_md5, f.version, f.platform, f.original_platform, f.prerelease
FROM rubygems_files f
JOIN rubygems_gems g ON g.repo_id = f.repo_id AND g.name_fold = f.name_fold
WHERE f.repo_id = sqlc.arg(repo_id)::bigint AND f.state = 'live' AND NOT f.yanked
ORDER BY g.name, f.version, f.platform;

-- name: RubyGemsSpec :many
-- A live file with its kept specification, for its .rz (R-GEMS-006).
SELECT g.name, f.original_platform, f.sha256, f.size, f.prerelease, f.spec::text AS spec, f.info_line, f.attestations, f.yanked,
       f.yank_reason, f.published_at
FROM rubygems_files f
JOIN rubygems_gems g ON g.repo_id = f.repo_id AND g.name_fold = f.name_fold
WHERE f.repo_id = sqlc.arg(repo_id)::bigint AND f.name_fold = sqlc.arg(name_fold)::text AND f.version = sqlc.arg(version)::text
  AND f.platform = sqlc.arg(platform)::text AND f.state = 'live';

-- name: RubyGemsYanks :many
-- The yanked live versions of the named gems (spellings), each with its reason, for the screens (R-GEMS-012, R-API-085).
SELECT DISTINCT g.name, f.version, f.yank_reason
FROM rubygems_files f
JOIN rubygems_gems g ON g.repo_id = f.repo_id AND g.name_fold = f.name_fold
WHERE f.repo_id = sqlc.arg(repo_id)::bigint AND g.name = ANY(sqlc.arg(names)::text[]) AND f.state = 'live' AND f.yanked;

-- name: RubyGemsStoredVersions :many
-- The versions of a gem with a live file, the newest publish first, at most max_rows of them: what a local repository serves of it.
SELECT version
FROM rubygems_files
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name_fold = sqlc.arg(name_fold)::text AND state = 'live'
GROUP BY version
ORDER BY max(published_at) DESC, version
LIMIT sqlc.arg(max_rows)::bigint;

-- name: RubyGemsRemoveFile :execrows
-- Moves a file's row to the trash or to its tombstone (R-GEMS-013): the documents leave it out, its SHA-256 stays (R-GEMS-010). A row
-- that is a tombstone already stays one; a trashed row purged keeps the time it left.
UPDATE rubygems_files
   SET state = sqlc.arg(state)::text, removed_at = COALESCE(removed_at, now()), changed_at = now()
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name_fold = sqlc.arg(name_fold)::text AND version = sqlc.arg(version)::text
   AND platform = sqlc.arg(platform)::text AND state <> 'deleted';

-- name: RubyGemsRestoreFile :execrows
-- Brings a file's row back from the trash unchanged (R-GEMS-013): its specification, its info line and its publish time.
UPDATE rubygems_files
   SET state = 'live', removed_at = NULL, changed_at = now()
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name_fold = sqlc.arg(name_fold)::text AND version = sqlc.arg(version)::text
   AND platform = sqlc.arg(platform)::text AND state = 'trashed';

-- name: RubyGemsCopyFile :execrows
-- Records a file a copy stored in the target repository (R-GEMS-013, Q-GEMS-39): the source's live row with its specification, its info
-- line and its publish time, under the target, with the yank the format decided. The format checked under the gem's lock that the target
-- holds no live row of the file and that a tombstone there keeps the same bytes; no row is written when the source holds no live row.
INSERT INTO rubygems_files (repo_id, name_fold, version, platform, original_platform, sha256, size, prerelease, spec, info_line,
                            attestations, yanked, yank_reason, published_at)
SELECT sqlc.arg(to_repo_id)::bigint, s.name_fold, s.version, s.platform, s.original_platform, s.sha256, s.size, s.prerelease, s.spec,
       s.info_line, s.attestations, sqlc.arg(yanked)::boolean, sqlc.arg(yank_reason)::text, s.published_at
FROM rubygems_files s
WHERE s.repo_id = sqlc.arg(from_repo_id)::bigint AND s.name_fold = sqlc.arg(name_fold)::text AND s.version = sqlc.arg(version)::text
  AND s.platform = sqlc.arg(platform)::text AND s.state = 'live'
ON CONFLICT (repo_id, name_fold, version, platform) DO UPDATE
   SET original_platform = EXCLUDED.original_platform, sha256 = EXCLUDED.sha256, size = EXCLUDED.size,
       prerelease = EXCLUDED.prerelease, spec = EXCLUDED.spec, info_line = EXCLUDED.info_line, attestations = EXCLUDED.attestations,
       yanked = EXCLUDED.yanked, yank_reason = EXCLUDED.yank_reason, published_at = EXCLUDED.published_at, changed_at = now(),
       state = 'live', removed_at = NULL
 WHERE rubygems_files.state <> 'live';

-- name: RubyGemsStoredDocument :one
-- The upstream's document a remote stores at path (R-GEMS-017): the blob of the stored metadata entry and its size, which a .gem's fill
-- reads its gem's info line from. No row: none is stored.
SELECT e.blob_sha256, b.size
  FROM remote_cache_entries e
  JOIN blobs b ON b.sha256 = e.blob_sha256
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.path = sqlc.arg(path)::text AND e.variant = '' AND e.kind = 'metadata';
