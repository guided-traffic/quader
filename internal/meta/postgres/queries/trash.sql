-- The trash can (storage.md R-STOR-022, Q-STOR-744 to Q-STOR-750): the storage settings' row, the trash operations, the move of items
-- to the trash and their purge. Every statement here reads or writes trashed rows on purpose; each says so for the rule of Q-STOR-750.

-- name: StorageSettingsRead :one
-- The storage settings' row (00260): its revision and the trash can's switch and retention, read by GET /api/v1/settings/storage and
-- by every removal that decides whether it goes to the trash, in its own transaction.
SELECT version, trash_enabled, trash_retention_days FROM storage_settings WHERE id = 1;

-- name: StorageSettingsLock :one
-- The row held until the write of PUT /api/v1/settings/storage commits: two writes of the document run one after the other, and the
-- second compares its If-Match with the revision the first left.
SELECT version, trash_enabled, trash_retention_days FROM storage_settings WHERE id = 1 FOR UPDATE;

-- name: StorageSettingsWrite :one
-- The trash member and the next revision; the caller holds the row (StorageSettingsLock) and writes only when the document changed.
UPDATE storage_settings
   SET trash_enabled = sqlc.arg(trash_enabled)::boolean, trash_retention_days = sqlc.arg(trash_retention_days)::integer,
       version = version + 1, updated_at = now(), updated_by = NULLIF(sqlc.arg(updated_by)::text, '')::uuid
 WHERE id = 1
RETURNING version;

-- name: InsertTrashOperation :exec
-- A deletion of the trash can (Q-STOR-748): its repository, the path the person named, its cause and who; items and bytes grow with
-- every statement that trashes files in it (AddToTrashOperation). Every batch of the delete job names its operation again: the first
-- writes the row. replay_of is the journaled deletion a backup's replay withholds the files for (Q-STOR-792), '' for none.
INSERT INTO trash_operations (id, repo_id, path, cause, trashed_by, replay_of)
VALUES (sqlc.arg(id)::text::uuid, sqlc.arg(repo_id)::bigint, sqlc.arg(path)::text, sqlc.arg(cause)::text, NULLIF(sqlc.arg(actor)::text, '')::uuid,
        NULLIF(sqlc.arg(replay_of)::text, '')::uuid)
ON CONFLICT (id) DO NOTHING;

-- name: AddToTrashOperation :exec
-- Files trashed in an operation: their count and bytes are added, and its package and version stay only while every file is the one
-- package's and names no other version (pkg and ver are the batch's, Store.unitOf: '' for a version where the batch's files name none,
-- both '' where they are not one package's or name two versions). A batch that names no version takes the operation's, and the first
-- batch that names one gives it (an image's manifest, then its tag; Q-API-540).
UPDATE trash_operations
   SET package = CASE WHEN items = 0 THEN sqlc.arg(pkg)::text
                      WHEN package <> '' AND package = sqlc.arg(pkg)::text
                       AND (version = sqlc.arg(ver)::text OR version = '' OR sqlc.arg(ver)::text = '') THEN package ELSE '' END,
       version = CASE WHEN items = 0 THEN sqlc.arg(ver)::text
                      WHEN package <> '' AND package = sqlc.arg(pkg)::text
                       AND (version = sqlc.arg(ver)::text OR version = '' OR sqlc.arg(ver)::text = '')
                      THEN CASE WHEN version = '' THEN sqlc.arg(ver)::text ELSE version END ELSE '' END,
       items = items + sqlc.arg(n)::bigint, bytes = bytes + sqlc.arg(bytes)::bigint
 WHERE id = sqlc.arg(id)::text::uuid;

-- name: TrashItemsByID :many
-- Moves live files of one repository to the trash in an operation (R-STOR-022) and returns them as DeleteItemsByID does, so that their
-- events carry digest and size. The rows stay: they keep their blobs, and the counters move their size to the trashed bytes (00260).
UPDATE items
   SET trashed_at = now(), trashed_by = NULLIF(sqlc.arg(actor)::text, '')::uuid, trash_operation = sqlc.arg(operation)::text::uuid,
       updated_at = now()
 WHERE id = ANY(sqlc.arg(ids)::bigint[]) AND repo_id = sqlc.arg(repo_id)::bigint AND trashed_at IS NULL AND kind = 'file'
RETURNING id, path, kind, blob_sha256, size, COALESCE(version_id, 0)::bigint AS version_id;

-- name: DropCleanupMarksOfTrashed :exec
-- A mark of a cleanup rule ends with its unit, as the foreign keys end it at a removal: the marks of trashed files, and of the versions
-- of which no live file is left. A rule's exceptions stay, so that a Keep holds again after a restore (R-STOR-022).
DELETE FROM cleanup_marks m
 WHERE m.item_id = ANY(sqlc.arg(item_ids)::bigint[])
    OR (m.version_id = ANY(sqlc.arg(version_ids)::bigint[])
        AND NOT EXISTS (SELECT 1 FROM items i WHERE i.version_id = m.version_id AND i.trashed_at IS NULL));

-- name: InsertTrashedCopy :many
-- The replaced content of an overwrite as an entry of its own (Q-STOR-746): a trashed copy of the live file before its content is
-- replaced in place, with its blob and description; it belongs to no version, and the live row keeps its id, links and statistics.
INSERT INTO items (repo_id, path, parent_path, name_fold, kind, blob_sha256, size, media_type,
                   declared_sha256, declared_sha512, declared_sha1, declared_md5, upstream_url, upstream_public, generated,
                   created_at, created_by, modified_at, modified_by, trashed_at, trashed_by, trash_operation)
SELECT i.repo_id, i.path, i.parent_path, i.name_fold, i.kind, i.blob_sha256, i.size, i.media_type,
       i.declared_sha256, i.declared_sha512, i.declared_sha1, i.declared_md5, i.upstream_url, i.upstream_public, i.generated,
       i.created_at, i.created_by, i.modified_at, i.modified_by,
       now(), NULLIF(sqlc.arg(actor)::text, '')::uuid, sqlc.arg(operation)::text::uuid
  FROM items i
 WHERE i.id = sqlc.arg(id)::bigint AND i.kind = 'file' AND i.trashed_at IS NULL
RETURNING id, size;

-- name: CopyPropertiesToTrashedCopy :exec
-- The properties of a file copied to its trashed copy (Q-STOR-746); trash: the target is the trashed row.
INSERT INTO item_properties (item_id, key, value)
SELECT sqlc.arg(to_id)::bigint, p.key, p.value FROM item_properties p WHERE p.item_id = sqlc.arg(from_id)::bigint;

-- name: CountExpiredTrash :one
-- The trashed files of the operations whose retention has passed (R-STOR-022: the operation's trashed_at before now() less the retention
-- in days) and whose purge is not put off after a failure: what a dry run of the collection would purge. trash: counts trashed rows.
SELECT count(*)::bigint FROM items i
  JOIN trash_operations o ON o.id = i.trash_operation
 WHERE i.trashed_at IS NOT NULL AND o.trashed_at < now() - make_interval(days => sqlc.arg(days)::integer)
   AND (o.purge_retry_at IS NULL OR o.purge_retry_at <= now());

-- name: TrashOperationsToPurge :many
-- One step of a purge, oldest first, after the last deletion the run took: the deletions whose retention has passed and whose purge is not
-- put off after a failure (R-STOR-022, R-STOR-025, Q-STOR-760, Q-STOR-859), or every deletion for the emptying of the trash can (POST
-- /api/v1/trash-can/purge); with what the storage hooks of their repository need. A deletion is purged as one, its time is the deletion's.
-- A repository being deleted is left to its own deletion.
SELECT o.id::text AS id, o.repo_id, pr.key::text AS project_key, r.key::text AS repo_key, r.class::text AS class, r.format::text AS format,
       o.path::text AS path, o.trashed_at, o.purge_failures
  FROM trash_operations o
  JOIN repositories r ON r.id = o.repo_id
  JOIN project pr ON pr.id = r.project_id
 WHERE (sqlc.arg(every)::boolean
        OR (o.trashed_at < now() - make_interval(days => sqlc.arg(days)::integer) AND (o.purge_retry_at IS NULL OR o.purge_retry_at <= now())))
   AND (NOT sqlc.arg(after)::boolean OR (o.trashed_at, o.id) > (sqlc.arg(after_at)::timestamptz, sqlc.arg(after_id)::text::uuid))
   AND r.lifecycle <> 'deleting'
 ORDER BY o.trashed_at, o.id
 LIMIT sqlc.arg(row_limit)::integer;

-- name: TrashPurgeFailed :exec
-- A deletion the purge could not remove (Q-STOR-859): the failure, the time of the next attempt, and what the deletion still holds, since
-- its earlier batches may be gone. trash: counts the trashed rows.
UPDATE trash_operations o
   SET purge_failures = o.purge_failures + 1, purge_failed_at = now(),
       purge_retry_at = now() + make_interval(secs => sqlc.arg(pause_seconds)::double precision),
       purge_code = sqlc.arg(code)::text, purge_error = sqlc.arg(reason)::text, items = h.n, bytes = h.bytes
  FROM (SELECT count(*)::bigint AS n, COALESCE(sum(i.size), 0)::bigint AS bytes
          FROM items i WHERE i.trash_operation = sqlc.arg(id)::text::uuid AND i.trashed_at IS NOT NULL) h
 WHERE o.id = sqlc.arg(id)::text::uuid;

-- name: TrashedItemsOfOperation :many
-- One batch of an operation's purge: its trashed items, in the order of their ids. trash: reads the trashed rows.
SELECT i.id, (i.path COLLATE "C")::text AS path, i.kind, i.blob_sha256, COALESCE(i.size, 0)::bigint AS size,
       COALESCE(i.version_id, 0)::bigint AS version_id
  FROM items i
 WHERE i.trash_operation = sqlc.arg(operation)::text::uuid AND i.trashed_at IS NOT NULL
 ORDER BY i.id
 LIMIT sqlc.arg(row_limit)::integer;

-- name: TrashedItemsOfOperationAt :many
-- The trashed items of an operation at the paths a purge's cascade names, a path and what lies below it: the cascade purges what the
-- operation holds there and never a live item (Q-STOR-760, Q-STOR-757). trash: reads the trashed rows.
SELECT i.id, (i.path COLLATE "C")::text AS path, i.kind, i.blob_sha256, COALESCE(i.size, 0)::bigint AS size,
       COALESCE(i.version_id, 0)::bigint AS version_id
  FROM items i
 WHERE i.trash_operation = sqlc.arg(operation)::text::uuid AND i.trashed_at IS NOT NULL AND i.repo_id = sqlc.arg(repo_id)::bigint
   AND EXISTS (SELECT 1 FROM unnest(sqlc.arg(paths)::text[]) AS p(path)
                WHERE i.path = p.path OR starts_with(i.path, p.path || '/'))
 ORDER BY i.id;

-- name: TrashedPathOfOperation :one
-- Whether an operation holds a trashed item at a path: the scope of its purge (ItemsEvent.InScope), which a hook asks for a reference
-- outside the batch it is given. trash: reads the trashed rows.
SELECT EXISTS (SELECT 1 FROM items i
                WHERE i.trash_operation = sqlc.arg(operation)::text::uuid AND i.trashed_at IS NOT NULL
                  AND i.repo_id = sqlc.arg(repo_id)::bigint AND i.path = sqlc.arg(path)::text)::boolean;

-- name: PathsOnlyInTrash :many
-- The paths among the given ones whose file is in the trash can and that hold no live file: what a format asks of a manifest that names a
-- shared file (formats/oci.md Q-OCI-340, formats/ollama.md Q-OLL-81). A path that holds no file at all is not listed.
SELECT DISTINCT t.path::text AS path
FROM items t
WHERE t.repo_id = sqlc.arg(repo_id)::bigint AND t.path = ANY(sqlc.arg(paths)::text[]) AND t.kind = 'file' AND t.trashed_at IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM items l WHERE l.repo_id = t.repo_id AND l.path = t.path AND l.kind = 'file' AND l.trashed_at IS NULL)
ORDER BY 1;

-- name: LockLivePaths :many
-- The paths among the given ones that hold a live file, held FOR SHARE until the transaction ends: a removal of that file waits, and then
-- sees what this one left (storage.md Q-STOR-857).
SELECT path::text AS path
  FROM items
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND path = ANY(sqlc.arg(paths)::text[]) AND kind = 'file' AND trashed_at IS NULL
 ORDER BY path
   FOR SHARE;

-- name: PathsInTrash :many
-- The paths among the given ones that hold a file in the trash can outside the operation, '' for none (storage.md Q-STOR-857). trash: reads
-- the trashed rows.
SELECT DISTINCT path::text AS path
  FROM items
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND path = ANY(sqlc.arg(paths)::text[]) AND kind = 'file' AND trashed_at IS NOT NULL
   AND trash_operation IS DISTINCT FROM NULLIF(sqlc.arg(operation)::text, '')::uuid
 ORDER BY 1;

-- name: VersionInTrash :one
-- Whether a file in the trash can outside the operation, '' for none, belongs to a version: its restore needs the version's row
-- (storage.md Q-STOR-857). trash: reads the trashed rows.
SELECT EXISTS (SELECT 1 FROM items
                WHERE version_id = sqlc.arg(version_id)::bigint AND kind = 'file' AND trashed_at IS NOT NULL
                  AND trash_operation IS DISTINCT FROM NULLIF(sqlc.arg(operation)::text, '')::uuid)::boolean;

-- name: PurgeTrashedItems :many
-- Removes trashed items of one repository for good (the purge, a permanent removal); the statement trigger of 00002 queues their blobs
-- for collection. Returns what was removed, with the operations they belonged to.
DELETE FROM items
 WHERE id = ANY(sqlc.arg(ids)::bigint[]) AND repo_id = sqlc.arg(repo_id)::bigint AND trashed_at IS NOT NULL
RETURNING id, path, kind, blob_sha256, size, COALESCE(version_id, 0)::bigint AS version_id, COALESCE(trash_operation::text, '')::text AS operation;

-- name: DeleteEmptiedTrashOperations :execrows
-- The operations among the given ones that no item names any more go: the purge took their last item. trash: reads the trashed items
-- that name an operation.
DELETE FROM trash_operations o
 WHERE o.id = ANY(sqlc.arg(ids)::text[]::uuid[])
   AND NOT EXISTS (SELECT 1 FROM items i WHERE i.trash_operation = o.id);

-- name: ReplayRepository :many
-- The repository a journal entry of the platform names by its id (Q-STOR-792), with what the item store and the storage hooks dispatch
-- on; no row for an unknown id or a repository being deleted. trash: reads no item.
SELECT r.id, pr.key::text AS project_key, r.key::text AS repo_key, r.class::text AS class, r.format::text AS format
  FROM repositories r
  JOIN project pr ON pr.id = r.project_id
 WHERE r.id = sqlc.arg(repo_id)::bigint AND r.lifecycle <> 'deleting';

-- name: ReplayFilesAt :many
-- The files of a repository at the paths a journal entry names, live and trashed, with the operation of a trashed one and the deletion
-- that operation stands for (Q-STOR-792): the replay acts only on a file whose digest is the entry's. trash: reads the trashed rows on
-- purpose.
SELECT i.id, (i.path COLLATE "C")::text AS path, i.blob_sha256, COALESCE(i.size, 0)::bigint AS size, COALESCE(i.version_id, 0)::bigint AS version_id,
       i.generated, (i.trashed_at IS NOT NULL)::boolean AS trashed, COALESCE(i.trash_operation::text, '')::text AS operation,
       COALESCE(o.replay_of::text, '')::text AS replay_of
  FROM items i
  LEFT JOIN trash_operations o ON o.id = i.trash_operation
 WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.path = ANY(sqlc.arg(paths)::text[]) AND i.kind = 'file'
 ORDER BY i.path COLLATE "C", i.id;

-- name: ReplayTrashOperation :many
-- The trash operation a backup's replay withholds files in for one journaled deletion (Q-STOR-792): every entry of the deletion joins
-- it, as every batch of a delete job joins the deletion's. trash: reads the trash operations.
SELECT id::text AS id FROM trash_operations
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND replay_of = sqlc.arg(replay_of)::text::uuid
 ORDER BY trashed_at, id
 LIMIT 1;
