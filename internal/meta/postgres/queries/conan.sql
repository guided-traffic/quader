-- The statements of the Conan data port (internal/formatdata/conan; formats/conan.md R-CONAN-005, R-CONAN-011 to R-CONAN-014): the lookup
-- and the lock of a revision, the files it holds, its completion, and the stored versions of the screens. A revision is held when it is
-- complete and its manifest's item is live: one whose files went to the trash or were removed may be uploaded again. References, revisions
-- and paths are as the format read them.

-- name: ConanRevision :many
-- The revision of a key, with whether the repository holds it complete.
SELECT r.id, r.state, r.revised_at, r.last_file_at,
       (r.state = 'complete' AND EXISTS (
          SELECT 1 FROM conan_files f JOIN items i ON i.id = f.item_id AND i.trashed_at IS NULL
           WHERE f.revision_id = r.id AND f.path = sqlc.arg(manifest)::text))::boolean AS held
FROM conan_revisions r
WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.name = sqlc.arg(name)::text AND r.version = sqlc.arg(version)::text
  AND r.rrev = sqlc.arg(rrev)::text AND r.package_id = sqlc.arg(package_id)::text AND r.prev = sqlc.arg(prev)::text;

-- name: ConanTakeRevision :exec
-- Takes the row of a revision for the rest of the transaction, pending when the repository never held it, and notes the arrival of a file.
INSERT INTO conan_revisions (repo_id, name, version, rrev, package_id, prev)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(version)::text, sqlc.arg(rrev)::text, sqlc.arg(package_id)::text,
        sqlc.arg(prev)::text)
ON CONFLICT (repo_id, name, version, rrev, package_id, prev) DO UPDATE SET last_file_at = clock_timestamp();

-- name: ConanReopenRevision :exec
-- Makes a complete revision whose files are gone pending again, for the upload that brings them back (R-CONAN-013).
UPDATE conan_revisions SET state = 'pending', revised_at = NULL, conaninfo = NULL WHERE id = sqlc.arg(id)::bigint;

-- name: ConanPutFile :exec
-- Records an item as a file of a revision; an item written again keeps its row.
INSERT INTO conan_files (item_id, revision_id, path)
VALUES (sqlc.arg(item_id)::bigint, sqlc.arg(revision_id)::bigint, sqlc.arg(path)::text)
ON CONFLICT (item_id) DO UPDATE SET revision_id = EXCLUDED.revision_id, path = EXCLUDED.path;

-- name: ConanFiles :many
-- The files a revision holds, by their path in it.
SELECT f.item_id, f.path, i.path AS stored, i.blob_sha256, i.size::bigint AS size
FROM conan_files f
JOIN items i ON i.id = f.item_id AND i.trashed_at IS NULL AND i.kind = 'file'
WHERE f.revision_id = sqlc.arg(revision_id)::bigint
ORDER BY f.path;

-- name: ConanCompleteRevision :exec
-- Completes a revision at the time of its manifest's commit, in microseconds since the epoch, with a binary's conaninfo.txt.
UPDATE conan_revisions
   SET state = 'complete', revised_at = timestamptz 'epoch' + sqlc.arg(revised_us)::bigint * interval '1 microsecond',
       conaninfo = sqlc.narg(conaninfo)::bytea
 WHERE id = sqlc.arg(id)::bigint;

-- name: ConanItemPending :many
-- Whether an item is a file of a revision whose manifest is not accepted (R-CONAN-014); no row for an item of no revision.
SELECT (r.state = 'pending')::boolean AS pending
FROM conan_files f
JOIN conan_revisions r ON r.id = f.revision_id
WHERE f.item_id = sqlc.arg(item_id)::bigint;

-- name: ConanStoredVersions :many
-- At most max_rows versions of a package with a recipe revision the repository holds, the newest revision first: the screens' stored
-- versions (R-CONAN-026).
SELECT r.version
FROM conan_revisions r
JOIN conan_files f ON f.revision_id = r.id AND f.path = sqlc.arg(manifest)::text
JOIN items i ON i.id = f.item_id AND i.trashed_at IS NULL
WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.name = sqlc.arg(name)::text AND r.package_id = '' AND r.state = 'complete'
GROUP BY r.version
ORDER BY max(r.revised_at) DESC, r.version
LIMIT sqlc.arg(max_rows)::int;
