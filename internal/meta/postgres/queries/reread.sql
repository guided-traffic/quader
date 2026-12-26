-- The statements of the second read of a remote's unread files (internal/packages/reread; storage.md Q-STOR-8750). A file is marked by the
-- property <prefix>unread, whose value is the code of the refusal, and stamped by <prefix>unreadBy, the release and the limits that refused
-- it last. A stamp is settled for a replica when it is the replica's own or a newer release's: Go says which are, over the few there are.

-- name: RereadStamps :many
-- The stamps that stand at the files of a format, each once.
SELECT DISTINCT value FROM item_properties WHERE key = sqlc.arg(stamp_key)::text ORDER BY value;

-- name: RereadDueItems :many
-- The marked live files of a format's remote repositories after the cursor (by item id) without a settled stamp, at most row_limit.
SELECT m.item_id
  FROM item_properties m
  JOIN items i ON i.id = m.item_id AND i.trashed_at IS NULL AND i.kind = 'file'
  JOIN repositories r ON r.id = i.repo_id AND r.class = 'remote' AND r.format = sqlc.arg(format)::text
 WHERE m.key = sqlc.arg(mark_key)::text AND m.item_id > sqlc.arg(after)::bigint
   AND NOT EXISTS (SELECT 1 FROM item_properties s
                    WHERE s.item_id = m.item_id AND s.key = sqlc.arg(stamp_key)::text AND s.value = ANY(sqlc.arg(settled)::text[]))
 ORDER BY m.item_id
 LIMIT sqlc.arg(row_limit)::int;

-- name: RereadItem :many
-- A live file of a remote repository with the digests of its blob and the format's property prefix below which its mark stands; no row
-- for a file that is gone, trashed or no remote's.
SELECT i.repo_id, r.format::text AS format, i.path::text AS path, b.sha256, b.sha512, b.sha1, b.md5, b.size, b.content_status
  FROM items i
  JOIN repositories r ON r.id = i.repo_id AND r.class = 'remote'
  JOIN blobs b ON b.sha256 = i.blob_sha256
 WHERE i.id = sqlc.arg(item_id)::bigint AND i.trashed_at IS NULL AND i.kind = 'file';

-- name: RereadLockItem :many
-- Locks a live file while it holds the bytes that were read and returns its version, 0 for none; no row for one that changed.
SELECT COALESCE(version_id, 0)::bigint AS version_id
  FROM items
 WHERE id = sqlc.arg(item_id)::bigint AND trashed_at IS NULL AND blob_sha256 = sqlc.arg(sha256)::bytea
   FOR UPDATE;

-- name: RereadProperty :many
-- The value of one property of a file.
SELECT value FROM item_properties WHERE item_id = sqlc.arg(item_id)::bigint AND key = sqlc.arg(key)::text;
