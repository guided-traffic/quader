-- The statements of the RubyGems data port (internal/formatdata/rubygems; formats/rubygems.md R-GEMS-003, R-GEMS-005, R-GEMS-006,
-- R-GEMS-009, R-GEMS-010, R-GEMS-012): a gem's spelling and info MD5, the lock that serializes the pushes of one name, a gem's files with
-- their info lines, the row of a file a push writes, the yank of a version, the files a repository lists, a file's kept specification
-- and what the screens and the facts of a version read of its files (R-GEMS-024, R-GEMS-025). The fold, which is the key of a gem's rows
-- (a remote's is the name as written, Q-GEMS-38910), the info line and the MD5 are built by the format.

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
SELECT g.name, f.version, f.platform, f.sha256, f.size, f.prerelease, f.unread, f.info_line, f.attestations, f.yanked,
       f.yank_reason, f.state, f.published_at, f.removed_at
FROM rubygems_files f
JOIN rubygems_gems g ON g.repo_id = f.repo_id AND g.name_fold = f.name_fold
WHERE f.repo_id = sqlc.arg(repo_id)::bigint AND f.name_fold = sqlc.arg(name_fold)::text
ORDER BY f.version, f.platform;

-- name: RubyGemsPutFile :execrows
-- Records a stored .gem as live, published at the time of the commit in microseconds since the epoch. A row of the same name, version and platform that is no longer live (a tombstone the format checked
-- under the gem's lock) becomes live again with the new push's fields. A live row changes only when it says that Quader did not read these
-- bytes: a second read of a remote's file writes what it found (R-GEMS-017, storage.md Q-STOR-8750).
INSERT INTO rubygems_files (repo_id, name_fold, version, platform, sha256, size, prerelease, spec, unread, info_line,
                            attestations, yanked, yank_reason, published_at)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name_fold)::text, sqlc.arg(version)::text, sqlc.arg(platform)::text,
        sqlc.arg(sha256)::bytea, sqlc.arg(size)::bigint, sqlc.arg(prerelease)::boolean,
        sqlc.arg(spec)::jsonb, sqlc.arg(unread)::boolean, sqlc.arg(info_line)::text, sqlc.arg(attestations)::boolean, sqlc.arg(yanked)::boolean,
        sqlc.arg(yank_reason)::text, timestamptz 'epoch' + sqlc.arg(published_at_us)::bigint * interval '1 microsecond')
ON CONFLICT (repo_id, name_fold, version, platform) DO UPDATE
   SET sha256 = EXCLUDED.sha256, size = EXCLUDED.size,
       prerelease = EXCLUDED.prerelease, spec = EXCLUDED.spec, unread = EXCLUDED.unread, info_line = EXCLUDED.info_line, attestations = EXCLUDED.attestations,
       yanked = EXCLUDED.yanked, yank_reason = EXCLUDED.yank_reason, published_at = EXCLUDED.published_at, changed_at = now(),
       state = 'live', removed_at = NULL
 WHERE rubygems_files.state <> 'live' OR (rubygems_files.unread AND rubygems_files.sha256 = EXCLUDED.sha256);

-- name: RubyGemsSetInfoMD5 :execrows
-- Writes the MD5 of a gem's info as served, after its files changed.
UPDATE rubygems_gems
   SET info_md5 = sqlc.arg(info_md5)::text, changed_at = now()
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name_fold = sqlc.arg(name_fold)::text;

-- name: RubyGemsSetYank :execrows
-- Sets the yank and its reason of the live files of a version that files names by the last part of their names (R-GEMS-012); a file that
-- holds them already is left as it is.
UPDATE rubygems_files
   SET yanked = sqlc.arg(yanked)::boolean, yank_reason = sqlc.arg(yank_reason)::text, changed_at = now()
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name_fold = sqlc.arg(name_fold)::text AND version = sqlc.arg(version)::text
   AND platform = ANY(sqlc.arg(files)::text[]) AND state = 'live'
   AND (yanked, yank_reason) IS DISTINCT FROM (sqlc.arg(yanked)::boolean, sqlc.arg(yank_reason)::text);

-- name: RubyGemsListed :many
-- The files a repository lists, the live files that are not yanked, with their gems' spellings and info MD5s, by the gem's name in bytes:
-- versions, names and the specs files (R-GEMS-005, R-GEMS-006). A remote's file Quader did not read is in none of them (R-GEMS-017).
SELECT g.name_fold, g.name, g.info_md5, f.version, f.platform, f.prerelease
FROM rubygems_files f
JOIN rubygems_gems g ON g.repo_id = f.repo_id AND g.name_fold = f.name_fold
WHERE f.repo_id = sqlc.arg(repo_id)::bigint AND f.state = 'live' AND NOT f.yanked AND NOT f.unread
ORDER BY g.name, f.version, f.platform;

-- name: RubyGemsListedSize :one
-- How many files RubyGemsListed answers and how long their texts are, but for the MD5s, which all have one length: what a build charges to
-- the replica's memory before it reads them (Q-GEMS-38490).
SELECT count(*)::bigint AS files,
       COALESCE(sum(octet_length(g.name_fold) + octet_length(g.name) + octet_length(f.version) + octet_length(f.platform)), 0)::bigint AS texts
FROM rubygems_files f
JOIN rubygems_gems g ON g.repo_id = f.repo_id AND g.name_fold = f.name_fold
WHERE f.repo_id = sqlc.arg(repo_id)::bigint AND f.state = 'live' AND NOT f.yanked AND NOT f.unread;

-- name: RubyGemsSpec :many
-- A live file with its kept specification, for its .rz (R-GEMS-006); none for a file Quader did not read.
SELECT g.name, f.sha256, f.size, f.prerelease, f.spec::text AS spec, f.info_line, f.attestations, f.yanked,
       f.yank_reason, f.published_at
FROM rubygems_files f
JOIN rubygems_gems g ON g.repo_id = f.repo_id AND g.name_fold = f.name_fold
WHERE f.repo_id = sqlc.arg(repo_id)::bigint AND f.name_fold = sqlc.arg(name_fold)::text AND f.version = sqlc.arg(version)::text
  AND f.platform = sqlc.arg(platform)::text AND f.state = 'live' AND NOT f.unread;

-- name: RubyGemsVersionSpecs :many
-- The kept specifications of the live files of a version, by platform: what the version declares, its dependencies and the Ruby it needs,
-- is read from them at a commit, a removal, a restore and a copy (R-GEMS-025). A file Quader did not read declares nothing.
SELECT spec::text AS spec
FROM rubygems_files
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name_fold = sqlc.arg(name_fold)::text AND version = sqlc.arg(version)::text AND state = 'live'
  AND NOT unread
ORDER BY platform;

-- name: RubyGemsVersionsSpecs :many
-- The kept specifications of the live files of the given package versions, for the task describe's reading of their dependencies and
-- runtime (R-API-086, R-VULN-038): the version's package names the gem by its spelling. A version without a live file Quader read is absent.
SELECT pv.id, f.spec::text AS spec
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
  JOIN rubygems_gems g ON g.repo_id = p.repo_id AND g.name = p.name
  JOIN rubygems_files f ON f.repo_id = g.repo_id AND f.name_fold = g.name_fold AND f.version = pv.version
 WHERE pv.id = ANY(sqlc.arg(ids)::bigint[]) AND f.state = 'live' AND NOT f.unread
 ORDER BY pv.id, f.platform;

-- name: RubyGemsViewFiles :many
-- The live files of the given package versions for the screens (R-GEMS-024): by version and platform, each with its SHA-256, size, yank
-- and summary, whether Quader read it, and with its kept specification where with_spec is set (an empty text otherwise: a list of versions
-- reads the summary alone).
SELECT pv.id AS version_id, f.platform, f.sha256, f.size, f.unread, f.attestations, f.yanked, f.yank_reason,
       COALESCE(f.spec ->> 'summary', '')::text AS summary,
       (CASE WHEN sqlc.arg(with_spec)::boolean THEN f.spec::text ELSE '' END)::text AS spec
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
  JOIN rubygems_gems g ON g.repo_id = p.repo_id AND g.name = p.name
  JOIN rubygems_files f ON f.repo_id = g.repo_id AND f.name_fold = g.name_fold AND f.version = pv.version
 WHERE pv.id = ANY(sqlc.arg(ids)::bigint[]) AND f.state = 'live'
 ORDER BY pv.id, f.platform;

-- name: RubyGemsAddressFiles :many
-- The files at a content address of the given versions (the three arrays name one version each by their place: the repository's qualified
-- name, the gem's fold and the version), a trashed one too, with its gem's spelling, the platform and the required Ruby of the kept specification: what a
-- screen names such a file by (R-GEMS-024, R-UI-283). In the order of their publish and then of their address, which numbers two files
-- that would read alike. Read by the primary key, a prefix of it per version.
SELECT k.repo::text AS repo, f.name_fold, g.name, f.version, f.platform AS address,
       COALESCE(f.spec ->> 'platform', '')::text AS platform, COALESCE(f.spec ->> 'requiredRuby', '')::text AS required_ruby
  FROM (SELECT DISTINCT unnest(sqlc.arg(repos)::text[]) AS repo, unnest(sqlc.arg(folds)::text[]) AS name_fold,
               unnest(sqlc.arg(versions)::text[]) AS version) k
  JOIN project rp ON rp.key = split_part(k.repo, '/', 1)
  JOIN repositories r ON r.project_id = rp.id AND r.key = split_part(k.repo, '/', 2)
  JOIN rubygems_files f ON f.repo_id = r.id AND f.name_fold = k.name_fold AND f.version = k.version
  JOIN rubygems_gems g ON g.repo_id = f.repo_id AND g.name_fold = f.name_fold
 WHERE r.format = 'rubygems' AND f.state <> 'deleted' AND f.platform ~ '^[0-9a-f]{8,64}$'
 ORDER BY f.published_at, f.platform;

-- name: RubyGemsViewFind :many
-- Versions of the given RubyGems repositories (qualified names, <project>/<key>) a live file of which has a summary that contains the
-- text in any case (text is textfold.Pattern of it, Q-HA-511; R-GEMS-024). At most max_rows rows; the caller asks for one more than it
-- accepts and intersects the ids with what the subject may read.
SELECT DISTINCT pv.id
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
  JOIN repositories r ON r.id = p.repo_id
  JOIN project rp ON rp.id = r.project_id
  JOIN rubygems_gems g ON g.repo_id = p.repo_id AND g.name = p.name
  JOIN rubygems_files f ON f.repo_id = g.repo_id AND f.name_fold = g.name_fold AND f.version = pv.version
 WHERE pv.trashed_at IS NULL AND r.format = 'rubygems' AND f.state = 'live'
   AND (rp.key || '/' || r.key) = ANY(sqlc.arg(repos)::text[])
   AND COALESCE(f.spec ->> 'summary', '') ~ sqlc.arg(text)::text
 ORDER BY pv.id
 LIMIT sqlc.arg(max_rows)::int;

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
-- line and its publish time, under the target and its key of the gem, with the yank the format decided. The format checked under the gem's lock that the target
-- holds no live row of the file and that a tombstone there keeps the same bytes; no row is written when the source holds no live row, or
-- one of a file Quader did not read, which the platform refuses before (storage.md Q-STOR-2210).
INSERT INTO rubygems_files (repo_id, name_fold, version, platform, sha256, size, prerelease, spec, info_line,
                            attestations, yanked, yank_reason, published_at)
SELECT sqlc.arg(to_repo_id)::bigint, sqlc.arg(to_fold)::text, s.version, s.platform, s.sha256, s.size, s.prerelease, s.spec,
       s.info_line, s.attestations, sqlc.arg(yanked)::boolean, sqlc.arg(yank_reason)::text, s.published_at
FROM rubygems_files s
WHERE s.repo_id = sqlc.arg(from_repo_id)::bigint AND s.name_fold = sqlc.arg(from_fold)::text AND s.version = sqlc.arg(version)::text
  AND s.platform = sqlc.arg(platform)::text AND s.state = 'live' AND NOT s.unread
ON CONFLICT (repo_id, name_fold, version, platform) DO UPDATE
   SET sha256 = EXCLUDED.sha256, size = EXCLUDED.size,
       prerelease = EXCLUDED.prerelease, spec = EXCLUDED.spec, info_line = EXCLUDED.info_line, attestations = EXCLUDED.attestations,
       yanked = EXCLUDED.yanked, yank_reason = EXCLUDED.yank_reason, published_at = EXCLUDED.published_at, changed_at = now(),
       state = 'live', removed_at = NULL
 WHERE rubygems_files.state <> 'live';

-- name: RubyGemsSetAttestations :execrows
-- Notes at a live .gem the repository holds that a copy brought its attestations (R-GEMS-013, storage.md Q-STOR-862). A file of other bytes
-- is no row. The info line does not say it, so no document of the index changes.
UPDATE rubygems_files
   SET attestations = true, changed_at = now()
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name_fold = sqlc.arg(name_fold)::text AND version = sqlc.arg(version)::text
   AND platform = sqlc.arg(platform)::text AND sha256 = sqlc.arg(sha256)::bytea AND state = 'live';

-- name: RubyGemsStoredDocument :one
-- The upstream's document a remote stores at path (R-GEMS-017): the blob of the stored metadata entry and its size, which a .gem's fill
-- reads its gem's info line from. No row: none is stored.
SELECT e.blob_sha256, b.size
  FROM remote_cache_entries e
  JOIN blobs b ON b.sha256 = e.blob_sha256
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.path = sqlc.arg(path)::text AND e.variant = '' AND e.kind = 'metadata';

-- name: RubyGemsHoldRemoteDocument :one
-- The blob of the document a remote stores at path, its row held for the fill of a .gem before the package's row is locked: a fill of the
-- document waits until the caller's transaction ended and then finds the version (architecture.md Q-ARCH-150140). It joins nothing: after a
-- wait the row is read anew and a joined blob would not be.
SELECT e.blob_sha256
  FROM remote_cache_entries e
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.path = sqlc.arg(path)::text AND e.variant = '' AND e.kind = 'metadata'
   FOR SHARE OF e;
