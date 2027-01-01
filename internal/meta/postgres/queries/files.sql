-- The statements of the files transfer and the items API (R-STOR-007, R-STOR-012,
-- R-STOR-016 to R-STOR-018, R-STOR-015). Parameters are plain Go types: a
-- principal id travels as text and is cast to uuid here, a digest as bytea. A
-- statement that may find no row is :many, so the caller needs no driver error.
-- A name that a join does not find is the empty string.
-- Paths are compared in the "C" collation (the column's), so that the range
-- [prefix + "/", prefix + "0") is exactly the subtree of prefix.

-- The item lookup of every download route, GetLiveItem, is the function live_item of migration 00280, whose plan a server
-- connection keeps (R-ARCH-027, ADR-604); its Go side is written by hand in q/live_item.go.

-- name: LockLiveItem :many
-- The first statement of a deploy's link step: two uploads to one path serialise
-- here, and the second is an overwrite (R-STOR-005).
SELECT id, kind, blob_sha256, size, explicit_folder, generated
  FROM items
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND path = sqlc.arg(path)::text AND trashed_at IS NULL
   FOR UPDATE;

-- name: InsertImplicitFolders :execrows
-- The missing ancestors of a file or folder, from the top, as a JSON array of
-- {"path", "parent"} objects (sqlc has no multi-array unnest). A folder that exists
-- stays as it is (explicit or not); a file at an ancestor path is found by the
-- caller with ListItemKinds and refused as path_conflict.
INSERT INTO items (repo_id, path, parent_path, kind, explicit_folder, created_by, modified_by)
SELECT sqlc.arg(repo_id)::bigint, f ->> 'path', f ->> 'parent', 'folder', false,
       NULLIF(sqlc.arg(actor)::text, '')::uuid, NULLIF(sqlc.arg(actor)::text, '')::uuid
  FROM jsonb_array_elements(sqlc.arg(folders)::text::jsonb) AS f
ON CONFLICT (repo_id, path) WHERE trashed_at IS NULL DO NOTHING;

-- name: ListItemKinds :many
SELECT path, kind
  FROM items
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND path = ANY(sqlc.arg(paths)::text[]) AND trashed_at IS NULL;

-- name: LockFolderShared :many
-- A deploy holds its parent folder FOR SHARE until it commits, so the removal of
-- an empty implicit folder (LockFolderExclusive) waits for it and then sees the
-- new child.
SELECT id
  FROM items
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND path = sqlc.arg(path)::text AND kind = 'folder' AND trashed_at IS NULL
   FOR SHARE;

-- name: LockFoldersShared :many
-- The whole ancestor chain of a deploy, FOR SHARE, deepest first: the order in
-- which the removal of folders takes its exclusive locks (bottom up), so the two
-- cannot wait for each other in a circle. The caller compares the count with the
-- chain: a folder that a concurrent delete removed is missing from the result.
SELECT id, path
  FROM items
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND path = ANY(sqlc.arg(paths)::text[]) AND kind = 'folder' AND trashed_at IS NULL
 ORDER BY path DESC
   FOR SHARE;

-- name: InsertFileItem :many
-- A concurrent upload to the same path wins the unique index; no row comes back
-- and the caller locks the winner and treats its own upload as an overwrite.
-- name_fold is the folded last segment of the path (textfold.Fold, Q-HA-511), the
-- name the file search reads (R-API-028, migration 00214).
INSERT INTO items (repo_id, path, parent_path, name_fold, kind, blob_sha256, size, media_type,
                   declared_sha256, declared_sha512, declared_sha1, declared_md5, upstream_url, upstream_public,
                   generated, created_by, modified_by, modified_at)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(path)::text, sqlc.arg(parent)::text, sqlc.arg(name_fold)::text, 'file',
        sqlc.arg(blob_sha256)::bytea, sqlc.arg(size)::bigint, NULLIF(sqlc.arg(media_type)::text, ''),
        sqlc.narg(declared_sha256)::bytea, sqlc.narg(declared_sha512)::bytea, sqlc.narg(declared_sha1)::bytea, sqlc.narg(declared_md5)::bytea,
        NULLIF(sqlc.arg(upstream_url)::text, ''), sqlc.arg(upstream_public)::boolean, sqlc.arg(generated)::boolean,
        NULLIF(sqlc.arg(actor)::text, '')::uuid, NULLIF(sqlc.arg(actor)::text, '')::uuid,
        COALESCE(NULLIF(sqlc.arg(modified_at)::text, '')::timestamptz, now()))
ON CONFLICT (repo_id, path) WHERE trashed_at IS NULL DO NOTHING
RETURNING id;

-- name: InsertExplicitFolder :many
INSERT INTO items (repo_id, path, parent_path, kind, explicit_folder, created_by, modified_by)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(path)::text, sqlc.arg(parent)::text, 'folder', true,
        NULLIF(sqlc.arg(actor)::text, '')::uuid, NULLIF(sqlc.arg(actor)::text, '')::uuid)
ON CONFLICT (repo_id, path) WHERE trashed_at IS NULL DO NOTHING
RETURNING id;

-- name: ReplaceFileContent :one
-- An overwrite in place (R-STOR-005) of the live row: the old blob is released by the statement trigger and found by the incremental
-- collection, unless the replaced content went to the trash as a copy of its own first (InsertTrashedCopy, Q-STOR-746).
UPDATE items
   SET blob_sha256 = sqlc.arg(blob_sha256)::bytea, size = sqlc.arg(size)::bigint,
       media_type = NULLIF(sqlc.arg(media_type)::text, ''),
       declared_sha256 = sqlc.narg(declared_sha256)::bytea, declared_sha512 = sqlc.narg(declared_sha512)::bytea,
       declared_sha1 = sqlc.narg(declared_sha1)::bytea, declared_md5 = sqlc.narg(declared_md5)::bytea,
       upstream_url = NULLIF(sqlc.arg(upstream_url)::text, ''), upstream_public = sqlc.arg(upstream_public)::boolean,
       generated = sqlc.arg(generated)::boolean,
       modified_at = COALESCE(NULLIF(sqlc.arg(modified_at)::text, '')::timestamptz, now()), updated_at = now(),
       modified_by = NULLIF(sqlc.arg(actor)::text, '')::uuid
 WHERE id = sqlc.arg(id)::bigint AND trashed_at IS NULL
RETURNING id;

-- name: TouchGeneratedItem :execrows
-- A generated file published again with the content it has (the publication port, Q-STOR-182): nothing changes but modified_at,
-- which the caller sets, so that two generations never share a Last-Modified.
UPDATE items SET modified_at = sqlc.arg(modified_at)::text::timestamptz, updated_at = now(), generated = true
 WHERE id = sqlc.arg(id)::bigint AND trashed_at IS NULL;

-- name: DeleteGeneratedItem :many
-- A generated file the publication port is told to remove. A path that holds a client's file is not touched. The statement trigger of
-- 00002 queues the released blob for collection.
DELETE FROM items
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND path = sqlc.arg(path)::text AND trashed_at IS NULL AND kind = 'file' AND generated
RETURNING id;

-- name: MarkFolderExplicit :execrows
UPDATE items SET explicit_folder = true, updated_at = now()
 WHERE id = sqlc.arg(id)::bigint AND NOT explicit_folder AND trashed_at IS NULL;

-- name: CountSubtree :one
-- The live items at a path and below it. lo and hi bound the subtree in the
-- "C" collation: [path + "/", path + "0"); an empty path is the whole repository
-- (an empty hi means no upper bound).
SELECT count(*)::bigint
  FROM items
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND trashed_at IS NULL
   AND (path = sqlc.arg(path)::text OR (path >= sqlc.arg(lo)::text AND (sqlc.arg(hi)::text = '' OR path < sqlc.arg(hi)::text)));

-- name: CountSubtreeUpTo :one
-- The live items at a path and below it, counted no further than up_to: whether a subtree is larger than a bound costs no more than the
-- bound. Same bounds as CountSubtree.
SELECT count(*)::bigint
  FROM (SELECT 1
          FROM items
         WHERE repo_id = sqlc.arg(repo_id)::bigint AND trashed_at IS NULL
           AND (path = sqlc.arg(path)::text OR (path >= sqlc.arg(lo)::text AND (sqlc.arg(hi)::text = '' OR path < sqlc.arg(hi)::text)))
         LIMIT sqlc.arg(up_to)::bigint) AS counted;

-- name: HasGeneratedInSubtree :one
-- Whether a generated item is at a path or below it that the delete of the subtree may not take: one of no version, or of a version whose
-- lead item stays outside the subtree. A client's delete of such a subtree answers 409 generated_item (R-STOR-018); a generated item of a
-- version whose lead goes in the same delete goes with it (ADR-484). Same bounds as CountSubtree.
SELECT EXISTS (
  SELECT 1 FROM items g
   WHERE g.repo_id = sqlc.arg(repo_id)::bigint AND g.trashed_at IS NULL AND g.generated
     AND (g.path = sqlc.arg(path)::text OR (g.path >= sqlc.arg(lo)::text AND (sqlc.arg(hi)::text = '' OR g.path < sqlc.arg(hi)::text)))
     AND NOT EXISTS (
       SELECT 1 FROM package_versions v JOIN items l ON l.id = v.lead_item_id
        WHERE v.id = g.version_id AND l.repo_id = g.repo_id AND l.trashed_at IS NULL AND NOT l.generated
          AND (l.path = sqlc.arg(path)::text OR (l.path >= sqlc.arg(lo)::text AND (sqlc.arg(hi)::text = '' OR l.path < sqlc.arg(hi)::text))))
) AS found;

-- name: LeadItemsOfVersions :many
-- The lead item of each version named (R-STOR-018): a generated item of a version goes with a delete that takes the version's lead.
SELECT id, COALESCE(lead_item_id, 0)::bigint AS lead_item_id FROM package_versions WHERE id = ANY(sqlc.arg(ids)::bigint[]);

-- name: ListSubtreeBatch :many
-- A keyset batch of the subtree in path order, files and folders. The delete
-- checks every item of it before anything is removed. With bounded, max_id bounds
-- the batch to the items that existed when the delete was authorized (Q-STOR-143,
-- Q-STOR-192); the request's own listing and the erasure of a cache are unbounded.
SELECT id, path, kind, blob_sha256, size, generated, COALESCE(version_id, 0)::bigint AS version_id
  FROM items
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND trashed_at IS NULL
   AND (path = sqlc.arg(path)::text OR (path >= sqlc.arg(lo)::text AND (sqlc.arg(hi)::text = '' OR path < sqlc.arg(hi)::text)))
   AND path > sqlc.arg(after)::text
   AND (NOT sqlc.arg(bounded)::bool OR id <= sqlc.arg(max_id)::bigint)
   AND (NOT sqlc.arg(files_only)::bool OR kind = 'file')
 ORDER BY path
 LIMIT sqlc.arg(row_limit)::int;

-- name: ListVersionFilesInRemoval :many
-- The live files of the given versions in the subtree after the path after, bounded as ListSubtreeBatch: what a full batch of the delete
-- job takes along of the versions it holds, so that a version's files go in one batch and the journal's entries of the removal hold
-- whole versions (storage.md Q-STOR-800).
SELECT id, path, kind, blob_sha256, size, generated, COALESCE(version_id, 0)::bigint AS version_id
  FROM items
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND trashed_at IS NULL AND kind = 'file'
   AND version_id = ANY(sqlc.arg(versions)::bigint[])
   AND (path = sqlc.arg(path)::text OR (path >= sqlc.arg(lo)::text AND (sqlc.arg(hi)::text = '' OR path < sqlc.arg(hi)::text)))
   AND path > sqlc.arg(after)::text
   AND (NOT sqlc.arg(bounded)::bool OR id <= sqlc.arg(max_id)::bigint)
 ORDER BY path;

-- name: ItemInRemovalScope :one
-- Whether the live file at the path belongs to the removal of the subtree (root path, bounds lo and hi) that was authorized at max_id
-- (with bounded; the erasure of a cache is unbounded): a storage hook asks it of an item that another batch of the same removal takes
-- (R-OCI-018).
SELECT EXISTS (
  SELECT 1 FROM items
   WHERE repo_id = sqlc.arg(repo_id)::bigint AND path = sqlc.arg(item_path)::text AND kind = 'file' AND trashed_at IS NULL
     AND (path = sqlc.arg(path)::text OR (path >= sqlc.arg(lo)::text AND (sqlc.arg(hi)::text = '' OR path < sqlc.arg(hi)::text)))
     AND (NOT sqlc.arg(bounded)::bool OR id <= sqlc.arg(max_id)::bigint)
)::boolean AS in_scope;

-- name: LockRemovedItems :many
-- Holds the files a removal deletes for good, live or in the trash can, and answers their versions (Q-ARCH-207040). FOR NO KEY UPDATE keeps
-- out the write that replaces such a file (LockLiveItem) and lets another removal name one as the lead of its version (SetLeadItem).
-- trash: reads the trashed rows.
SELECT COALESCE(version_id, 0)::bigint AS version_id
  FROM items
 WHERE id = ANY(sqlc.arg(ids)::bigint[]) AND repo_id = sqlc.arg(repo_id)::bigint
 ORDER BY id
   FOR NO KEY UPDATE;

-- name: DeleteItemsByID :many
-- Removes live items for good and returns what was removed, so that the event of a file carries its digest and size. The statement
-- trigger of 00002 queues the released blobs for collection.
DELETE FROM items
 WHERE id = ANY(sqlc.arg(ids)::bigint[]) AND repo_id = sqlc.arg(repo_id)::bigint AND trashed_at IS NULL
RETURNING id, path, kind, blob_sha256, size, COALESCE(version_id, 0)::bigint AS version_id;

-- name: LockFolderExclusive :many
SELECT id, explicit_folder
  FROM items
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND path = sqlc.arg(path)::text AND kind = 'folder' AND trashed_at IS NULL
   FOR UPDATE;

-- name: LockFolderExclusiveFree :many
-- LockFolderExclusive for a removing transaction, which may hold a package row that a deploy
-- holding this folder FOR SHARE waits for: it never waits. A folder another transaction holds
-- is skipped; FolderLive tells it from a folder that is gone, and the caller removes it after
-- the commit in a transaction of its own (Q-NUGET-88).
SELECT id, explicit_folder
  FROM items
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND path = sqlc.arg(path)::text AND kind = 'folder' AND trashed_at IS NULL
   FOR UPDATE SKIP LOCKED;

-- name: FolderLive :one
SELECT EXISTS (
    SELECT 1 FROM items
     WHERE repo_id = sqlc.arg(repo_id)::bigint AND path = sqlc.arg(path)::text AND kind = 'folder' AND trashed_at IS NULL
);

-- name: FolderHasChildren :one
SELECT EXISTS (
    SELECT 1 FROM items
     WHERE repo_id = sqlc.arg(repo_id)::bigint AND parent_path = sqlc.arg(path)::text AND trashed_at IS NULL
);

-- name: DeleteItemByIDOne :execrows
DELETE FROM items WHERE id = sqlc.arg(id)::bigint AND trashed_at IS NULL;

-- name: ListChildrenDirect :many
-- The live children of a folder in path order, after a cursor, which is "" or a
-- path below the folder. Within one folder the order of the names is the order
-- of the paths, and items_children holds the name (item_name, 00364): spelled
-- otherwise, the statement reads and sorts the whole folder. folders=false
-- leaves folders out. generated says that Quader wrote the file, which carries
-- no malware state (malware-scanning.md R-MAL-001, R-MAL-039).
SELECT i.id, i.path, i.kind, i.size, i.modified_at, i.blob_sha256, b.sha1 AS blob_sha1, i.generated
  FROM items i
  LEFT JOIN blobs b ON b.sha256 = i.blob_sha256
 WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.parent_path = sqlc.arg(path)::text AND i.trashed_at IS NULL
   AND item_name(i.path, i.parent_path) > item_name(sqlc.arg(after)::text, sqlc.arg(path)::text)
   AND (sqlc.arg(folders)::bool OR i.kind = 'file')
 ORDER BY item_name(i.path, i.parent_path)
 LIMIT sqlc.arg(row_limit)::int;

-- name: ListChildFoldersDirect :many
-- The live folders of a folder alone in path order, after a cursor (storage.md R-STOR-017, files=false, Q-STOR-780). Its own statement
-- with the kind written out, so that a prepared statement's generic plan still matches the partial index items_child_folders: a
-- parameter that switched the filter on would leave the planner of a generic plan items_children and every file of the level. Measured
-- (2026-12-24, 1,011,300 rows, generic plans forced, a folder with 50 folders and 5,000 files): items_child_folders alone, 5 buffers. The
-- cursor and the order are the name's, as in ListChildrenDirect.
SELECT i.id, i.path, i.kind, i.size, i.modified_at, i.blob_sha256, b.sha1 AS blob_sha1, i.generated
  FROM items i
  LEFT JOIN blobs b ON b.sha256 = i.blob_sha256
 WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.parent_path = sqlc.arg(path)::text AND i.trashed_at IS NULL
   AND i.kind = 'folder'
   AND item_name(i.path, i.parent_path) > item_name(sqlc.arg(after)::text, sqlc.arg(path)::text)
 ORDER BY item_name(i.path, i.parent_path)
 LIMIT sqlc.arg(row_limit)::int;

-- name: ListChildrenRecursive :many
-- The live items below a folder to a depth (max_depth is the most slashes the
-- path may hold below the folder; a negative value is no bound), in path order.
-- folders_only leaves the files out (files=false, Q-STOR-780), a filter of the range scan.
SELECT i.id, i.path, i.kind, i.size, i.modified_at, i.blob_sha256, b.sha1 AS blob_sha1, i.generated
  FROM items i
  LEFT JOIN blobs b ON b.sha256 = i.blob_sha256
 WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.trashed_at IS NULL
   AND i.path >= sqlc.arg(lo)::text AND (sqlc.arg(hi)::text = '' OR i.path < sqlc.arg(hi)::text)
   AND i.path > sqlc.arg(after)::text
   AND (sqlc.arg(folders)::bool OR i.kind = 'file')
   AND (NOT sqlc.arg(folders_only)::bool OR i.kind = 'folder')
   AND (sqlc.arg(max_slashes)::int < 0 OR cardinality(string_to_array(i.path, '/')) - 1 <= sqlc.arg(max_slashes)::int)
 ORDER BY i.path
 LIMIT sqlc.arg(row_limit)::int;

-- name: ItemPathByID :many
-- The position behind a listing cursor that ended on an entry the caller may
-- not read: the cursor holds the item's id, never its path (R-AUTHZ-016). A
-- trashed item still marks its place; a purged one ends the traversal.
-- trash: a trashed item marks its place, as said.
SELECT path FROM items WHERE id = sqlc.arg(id)::bigint AND repo_id = sqlc.arg(repo_id)::bigint;

-- name: GetItemStats :many
SELECT s.downloads, s.last_download_at,
       COALESCE(CASE p.kind WHEN 'ci_mapping' THEN 'ci' ELSE p.kind END || ':' || p.name, '')::text AS last_downloader_name
  FROM item_download_stats s
  LEFT JOIN principal p ON p.id = s.last_downloader
 WHERE s.item_id = sqlc.arg(item_id)::bigint;

-- name: UpsertDownloadStats :execrows
-- One flush of the statistics buffer (R-STOR-015), a JSON array of
-- {"id", "n", "at", "who"} objects: the rows go in in item id order
-- and join items, so the counts of an item removed since its download are dropped
-- instead of failing the batch on the foreign key.
-- trash: a download counted before its item went to the trash still counts.
INSERT INTO item_download_stats (item_id, downloads, last_download_at, last_downloader)
SELECT i.id, (d ->> 'n')::bigint, (d ->> 'at')::timestamptz, NULLIF(d ->> 'who', '')::uuid
  FROM jsonb_array_elements(sqlc.arg(stats)::text::jsonb) AS d
  JOIN items i ON i.id = (d ->> 'id')::bigint
 ORDER BY i.id
ON CONFLICT (item_id) DO UPDATE
   SET downloads = item_download_stats.downloads + EXCLUDED.downloads,
       last_download_at = greatest(item_download_stats.last_download_at, EXCLUDED.last_download_at),
       last_downloader = CASE WHEN item_download_stats.last_download_at IS NULL
                                OR EXCLUDED.last_download_at >= item_download_stats.last_download_at
                              THEN EXCLUDED.last_downloader ELSE item_download_stats.last_downloader END;

-- name: TouchRepositoryActivity :execrows
-- One flush of the activity buffer (R-REPO-012): at most one write per repository
-- and minute and replica; the later instant wins. A JSON array of {"id", "at"}.
UPDATE repositories r
   SET last_activity_at = greatest(r.last_activity_at, (a ->> 'at')::timestamptz)
  FROM jsonb_array_elements(sqlc.arg(activity)::text::jsonb) AS a
 WHERE r.id = (a ->> 'id')::bigint;

-- name: ItemRowVersions :many
-- The version each of the live files at the paths is of, as its row holds it, for files whose path does not say it
-- (formats.PathInfo.VersionInRow): a Composer archive under a hash. A file of no version is absent.
SELECT i.path, pv.version
  FROM items i
  JOIN package_versions pv ON pv.id = i.version_id
 WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.path = ANY(sqlc.arg(paths)::text[]) AND i.kind = 'file' AND i.trashed_at IS NULL;
