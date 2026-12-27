-- The statements of the sweep of unfinished uploads (internal/formatdata/conan/sweep.go; formats/conan.md R-CONAN-014). An unfinished
-- upload is a revision of a local repository that is not held, with a live file: its manifest was never accepted, or lies in the trash
-- while other files of the revision arrived again.

-- name: ConanSweepRevisions :many
-- The next max_rows revisions of the local Conan repositories after a row, by row, each with whether it is an unfinished upload and whether
-- its last file arrived before the time. The held ones are answered too, so that a statement reads max_rows revisions, whatever it finds.
SELECT r.id, r.repo_id, p.key::text AS project_key, repo.key::text AS repo_key, r.name, r.version, r.rrev, r.package_id, r.prev,
       (r.last_file_at < sqlc.arg(before)::text::timestamptz)::boolean AS old,
       (EXISTS (SELECT 1 FROM conan_files f JOIN items i ON i.id = f.item_id AND i.trashed_at IS NULL WHERE f.revision_id = r.id)
        AND (r.state = 'pending' OR NOT EXISTS (
              SELECT 1 FROM conan_files m JOIN items mi ON mi.id = m.item_id AND mi.trashed_at IS NULL
               WHERE m.revision_id = r.id AND m.path = sqlc.arg(manifest)::text)))::boolean AS unfinished
  FROM (SELECT c.* FROM conan_revisions c
          JOIN repositories x ON x.id = c.repo_id AND x.class = 'local' AND x.format = 'conan'
         WHERE c.id > sqlc.arg(after_id)::bigint
         ORDER BY c.id
         LIMIT sqlc.arg(max_rows)::int) r
  JOIN repositories repo ON repo.id = r.repo_id
  JOIN project p ON p.id = repo.project_id
 ORDER BY r.id;

-- name: ConanSweepLockFiles :many
-- Locks the live files of a revision in the order of their paths, as every removal locks files before the revision's row.
SELECT i.path
  FROM conan_files f
  JOIN items i ON i.id = f.item_id AND i.trashed_at IS NULL AND i.kind = 'file'
 WHERE f.revision_id = sqlc.arg(revision_id)::bigint
 ORDER BY i.path
   FOR UPDATE OF i;

-- name: ConanSweepLockRevision :many
-- Locks a revision's row, which the arrival of a file writes, when its last file still arrived before the time and it is still not held.
SELECT r.id
  FROM conan_revisions r
 WHERE r.id = sqlc.arg(id)::bigint AND r.last_file_at < sqlc.arg(before)::text::timestamptz
   FOR UPDATE;
