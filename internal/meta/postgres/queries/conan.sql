-- The statements of the Conan data port (internal/formatdata/conan; formats/conan.md R-CONAN-005, R-CONAN-006, R-CONAN-011 to
-- R-CONAN-015): the lookup and the lock of a revision, the files it holds, its completion, the revisions, binaries and references the JSON
-- answers are rendered from, the stored versions of the screens, and what a removal, a restore and a copy read and write of a version. A
-- revision is held when it is complete and its manifest's item is live: one whose files went to the trash may be uploaded again, and is
-- held again, at its old time, once they are restored. References, revisions and paths are as the format read them.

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

-- name: ConanCompleteCopy :exec
-- Completes a revision a copy brought, with the conaninfo.txt of the source's row (R-CONAN-015).
UPDATE conan_revisions r
   SET state = 'complete', revised_at = timestamptz 'epoch' + sqlc.arg(revised_us)::bigint * interval '1 microsecond',
       conaninfo = s.conaninfo
  FROM conan_revisions s
 WHERE r.id = sqlc.arg(id)::bigint AND s.id = sqlc.arg(source_id)::bigint;

-- name: ConanItemPending :many
-- Whether an item is a file of a revision the repository does not hold (R-CONAN-014): its manifest was never accepted, or lies in the
-- trash while the revision is uploaded again. No row for an item of no revision.
SELECT (r.state = 'pending' OR NOT EXISTS (
          SELECT 1 FROM conan_files m JOIN items i ON i.id = m.item_id AND i.trashed_at IS NULL
           WHERE m.revision_id = r.id AND m.path = sqlc.arg(manifest)::text))::boolean AS pending
FROM conan_files f
JOIN conan_revisions r ON r.id = f.revision_id
WHERE f.item_id = sqlc.arg(item_id)::bigint;

-- name: ConanFilesBelow :many
-- The live files of a revision and, of a recipe revision, of every binary below it, each with whether its own revision is complete.
SELECT i.path AS stored, (r.state = 'complete')::boolean AS complete
FROM conan_revisions r
JOIN conan_files f ON f.revision_id = r.id
JOIN items i ON i.id = f.item_id AND i.trashed_at IS NULL
WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.name = sqlc.arg(name)::text AND r.version = sqlc.arg(version)::text
  AND r.rrev = sqlc.arg(rrev)::text
  AND (sqlc.arg(package_id)::text = '' OR (r.package_id = sqlc.arg(package_id)::text AND r.prev = sqlc.arg(prev)::text))
ORDER BY i.path;

-- name: ConanHeldFiles :many
-- The files of every revision of a reference the repository holds, the oldest revision first and the files of one by their path in it, each
-- with whether a remote stored it with the mark unchecked (Q-CONAN-49).
SELECT r.id, r.rrev, r.package_id, r.prev, r.revised_at, f.item_id, f.path, i.path AS stored, i.blob_sha256, i.size::bigint AS size,
       EXISTS (SELECT 1 FROM item_properties ip WHERE ip.item_id = i.id AND ip.key = sqlc.arg(unchecked)::text)::boolean AS unchecked
FROM conan_revisions r
JOIN conan_files f ON f.revision_id = r.id
JOIN items i ON i.id = f.item_id AND i.trashed_at IS NULL AND i.kind = 'file'
WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.name = sqlc.arg(name)::text AND r.version = sqlc.arg(version)::text
  AND r.state = 'complete'
  AND EXISTS (SELECT 1 FROM conan_files m JOIN items mi ON mi.id = m.item_id AND mi.trashed_at IS NULL
               WHERE m.revision_id = r.id AND m.path = sqlc.arg(manifest)::text)
ORDER BY r.revised_at, r.id, f.path;

-- name: ConanLockRevisions :exec
-- Locks the revisions of a reference, so that ConanDropEmptied, which reads after it, sees the file of every upload that held one.
SELECT 1 FROM conan_revisions
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text
 ORDER BY id
   FOR UPDATE;

-- name: ConanDropEmptied :exec
-- Removes the revisions of a reference that keep no file, neither live nor in the trash: nothing can bring them back.
DELETE FROM conan_revisions r
 WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.name = sqlc.arg(name)::text AND r.version = sqlc.arg(version)::text
   AND NOT EXISTS (SELECT 1 FROM conan_files f WHERE f.revision_id = r.id);

-- name: ConanAdoptTrashed :exec
-- Links the files a reference has in the trash to its version, which was made anew while they lay there, so that a restore brings a
-- revision back beside those uploaded since (R-CONAN-015).
UPDATE items i SET version_id = sqlc.arg(version_id)::bigint
  FROM conan_files f
  JOIN conan_revisions r ON r.id = f.revision_id
 WHERE f.item_id = i.id AND i.trashed_at IS NOT NULL AND i.version_id IS DISTINCT FROM sqlc.arg(version_id)::bigint
   AND r.repo_id = sqlc.arg(repo_id)::bigint AND r.name = sqlc.arg(name)::text AND r.version = sqlc.arg(version)::text;

-- name: ConanEmptiedVersions :many
-- The trashed versions of a reference no item names any more.
SELECT v.id
FROM package_versions v
JOIN packages p ON p.id = v.package_id
WHERE p.repo_id = sqlc.arg(repo_id)::bigint AND p.name = sqlc.arg(name)::text AND v.version = sqlc.arg(version)::text
  AND v.trashed_at IS NOT NULL AND NOT EXISTS (SELECT 1 FROM items i WHERE i.version_id = v.id);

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

-- name: ConanRecipeRevisions :many
-- The recipe revisions of a reference the repository holds, the newest first; of two with one time the one whose text is later. At most
-- max_rows.
SELECT r.rrev AS revision, r.revised_at
FROM conan_revisions r
WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.name = sqlc.arg(name)::text AND r.version = sqlc.arg(version)::text
  AND r.package_id = '' AND r.state = 'complete'
  AND EXISTS (SELECT 1 FROM conan_files f JOIN items i ON i.id = f.item_id AND i.trashed_at IS NULL
               WHERE f.revision_id = r.id AND f.path = sqlc.arg(manifest)::text)
ORDER BY r.revised_at DESC, r.rrev DESC
LIMIT sqlc.arg(max_rows)::int;

-- name: ConanPackageRevisions :many
-- The package revisions of a binary the repository holds, in the order of ConanRecipeRevisions. At most max_rows.
SELECT r.prev AS revision, r.revised_at
FROM conan_revisions r
WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.name = sqlc.arg(name)::text AND r.version = sqlc.arg(version)::text
  AND r.rrev = sqlc.arg(rrev)::text AND r.package_id = sqlc.arg(package_id)::text AND r.package_id <> '' AND r.state = 'complete'
  AND EXISTS (SELECT 1 FROM conan_files f JOIN items i ON i.id = f.item_id AND i.trashed_at IS NULL
               WHERE f.revision_id = r.id AND f.path = sqlc.arg(manifest)::text)
ORDER BY r.revised_at DESC, r.prev DESC
LIMIT sqlc.arg(max_rows)::int;

-- name: ConanBinaries :many
-- The binaries of a recipe revision the repository holds a package revision of, by package ID, each with its conaninfo.txt, which is one
-- text in every revision of the binary. The rows end with the first whose text takes the sum of the texts past max_bytes, so that what is
-- read stays near the bound whatever the revision holds.
SELECT b.package_id, b.conaninfo
FROM (SELECT d.package_id, d.conaninfo,
             sum(octet_length(d.conaninfo)) OVER (ORDER BY d.package_id) - octet_length(d.conaninfo) AS bytes_before
        FROM (SELECT DISTINCT ON (r.package_id) r.package_id, r.conaninfo
                FROM conan_revisions r
               WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.name = sqlc.arg(name)::text AND r.version = sqlc.arg(version)::text
                 AND r.rrev = sqlc.arg(rrev)::text AND r.package_id <> '' AND r.state = 'complete'
                 AND EXISTS (SELECT 1 FROM conan_files f JOIN items i ON i.id = f.item_id AND i.trashed_at IS NULL
                              WHERE f.revision_id = r.id AND f.path = sqlc.arg(manifest)::text)
               ORDER BY r.package_id, r.revised_at DESC) d) b
WHERE b.bytes_before <= sqlc.arg(max_bytes)::bigint
ORDER BY b.package_id;

-- name: ConanReferences :many
-- At most max_rows references, by name and version, after the pair (after_name, after_version) and of names before to_name, of which the
-- repository holds a recipe revision. The pair is where the walk enters the index, so a search of one name starts it at that name: a lower
-- bound of its own beside the pair would be a filter over every entry before it. The walk probes the index once per reference, whatever
-- the number of its revisions and binaries, and hands them on one by one in its order: the LIMIT of held keeps it a nested loop over the
-- walk, which the LIMIT of the statement ends.
WITH RECURSIVE refs AS (
    (SELECT r.name, r.version
       FROM conan_revisions r
      WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.name < sqlc.arg(to_name)::text
        AND (r.name, r.version) > (sqlc.arg(after_name)::text, sqlc.arg(after_version)::text)
      ORDER BY r.name, r.version
      LIMIT 1)
    UNION ALL
    SELECT n.name, n.version
      FROM refs
     CROSS JOIN LATERAL (
           SELECT r.name, r.version
             FROM conan_revisions r
            WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.name < sqlc.arg(to_name)::text AND (r.name, r.version) > (refs.name, refs.version)
            ORDER BY r.name, r.version
            LIMIT 1) n
)
SELECT refs.name::text AS name, refs.version::text AS version
FROM refs
CROSS JOIN LATERAL (
    SELECT 1
      FROM conan_revisions r
      JOIN conan_files f ON f.revision_id = r.id AND f.path = sqlc.arg(manifest)::text
      JOIN items i ON i.id = f.item_id AND i.trashed_at IS NULL
     WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.name = refs.name AND r.version = refs.version AND r.package_id = '' AND r.state = 'complete'
     LIMIT 1) held
LIMIT sqlc.arg(max_rows)::int;
