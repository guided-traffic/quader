-- The links to one stored file (storage.md R-STOR-112, R-STOR-113, 00173): internal/filelinks is the table's one door, and the item
-- store revokes the links of the files it removes (FileLinksRevokeItems) in the removing transaction.

-- name: FileLinkInsert :exec
INSERT INTO file_link (id, repository_id, item_id, path, secret_sha256, hint, sealed_secret, created_by)
VALUES (sqlc.arg(id)::text::uuid, sqlc.arg(repository_id)::bigint, sqlc.arg(item_id)::bigint, sqlc.arg(path)::text,
        sqlc.arg(secret_sha256)::bytea, sqlc.arg(hint)::text, sqlc.arg(sealed_secret)::text, NULLIF(sqlc.arg(created_by)::text, '')::uuid);

-- name: FileLinkBySecret :many
-- The resolution of a link on the link route: one statement by the unique hash, with the live file the link opens, the name of its
-- repository and the principal ID of its creator, whose access the decision asks at every request (Q-STOR-645). A link whose file is
-- gone reads no path.
SELECT l.id::text AS id, l.hint, (l.revoked_at IS NOT NULL)::boolean AS revoked, l.repository_id, l.item_id,
       COALESCE(i.path, '')::text AS path, p.key AS project_key, r.key AS repository_key, COALESCE(l.created_by::text, '')::text AS created_by
  FROM file_link l
  JOIN repositories r ON r.id = l.repository_id
  JOIN project p ON p.id = r.project_id
  LEFT JOIN items i ON i.id = l.item_id AND i.repo_id = l.repository_id AND i.kind = 'file' AND i.trashed_at IS NULL
 WHERE l.secret_sha256 = sqlc.arg(secret_sha256)::bytea;

-- name: FileLinksOfRepository :many
-- A page of a repository's links, or of the links of one path of it (an empty path names all): those nobody revoked first, each half newest
-- first (R-API-088), after the position of a link (an empty after_at reads from the first). With the names of who created and revoked them,
-- the creator's principal ID and whether the file is still there. The order is an index's: file_link_repository of one path,
-- file_link_repository_order of all (00393).
-- after_live stands in a SELECT of its own, so that the plan does not know its value: PostgreSQL estimates the comparison by its first
-- term, expects no row below false, and would read and sort every link after the cursor.
SELECT l.id::text AS id, l.item_id, l.path, l.hint, l.created_at,
       COALESCE(CASE cp.kind WHEN 'ci_mapping' THEN 'ci' ELSE cp.kind END || ':' || cp.name, '')::text AS created_by_name,
       COALESCE(l.created_by::text, '')::text AS created_by_id,
       l.revoked_at, COALESCE(l.revoked_reason, '')::text AS revoked_reason,
       COALESCE(CASE rp.kind WHEN 'ci_mapping' THEN 'ci' ELSE rp.kind END || ':' || rp.name, '')::text AS revoked_by_name,
       l.downloads, l.last_used_at,
       EXISTS (SELECT 1 FROM items i WHERE i.id = l.item_id AND i.repo_id = l.repository_id AND i.kind = 'file' AND i.trashed_at IS NULL)::boolean AS file_present
  FROM file_link l
  LEFT JOIN principal cp ON cp.id = l.created_by
  LEFT JOIN principal rp ON rp.id = l.revoked_by
 WHERE l.repository_id = sqlc.arg(repository_id)::bigint
   AND (sqlc.arg(path)::text = '' OR l.path = sqlc.arg(path)::text)
   AND (sqlc.arg(id)::text = '' OR l.id = NULLIF(sqlc.arg(id)::text, '')::uuid)
   AND (sqlc.arg(after_at)::text = ''
        OR ((l.revoked_at IS NULL), l.created_at, l.id)
         < ((SELECT sqlc.arg(after_live)::boolean), sqlc.arg(after_at)::text::timestamptz, sqlc.arg(after_id)::text::uuid))
 ORDER BY (l.revoked_at IS NULL) DESC, l.created_at DESC, l.id DESC
 LIMIT sqlc.arg(row_limit)::int;

-- name: FileLinksOfPathCount :one
-- How many links a path of the repository has, revoked ones included.
SELECT count(*)::bigint FROM file_link WHERE repository_id = sqlc.arg(repository_id)::bigint AND path = sqlc.arg(path)::text;

-- name: FileLinkSealedSecret :many
-- The sealed secret of a live link of the repository, for its creator, who is shown it again (Q-STOR-646).
SELECT COALESCE(sealed_secret, '')::text AS sealed_secret FROM file_link
 WHERE repository_id = sqlc.arg(repository_id)::bigint AND id = sqlc.arg(id)::text::uuid AND revoked_at IS NULL;

-- name: FileLinkRevoke :many
-- Revokes one live link of the repository and drops its sealed copy; a link revoked already, or of another repository, is not touched.
UPDATE file_link
   SET revoked_at = now(), revoked_reason = 'revoked', sealed_secret = NULL, revoked_by = NULLIF(sqlc.arg(revoked_by)::text, '')::uuid
 WHERE repository_id = sqlc.arg(repository_id)::bigint AND id = sqlc.arg(id)::text::uuid AND revoked_at IS NULL
RETURNING id::text AS id, path, hint;

-- name: FileLinkRevokeBySecret :many
-- Revokes the live link of a value handed in at the revocation of a token by its value (R-AUTH-029): whoever found it somewhere. The
-- reason stays revoked; the event names the leak. A revoked or unknown value touches nothing.
UPDATE file_link l
   SET revoked_at = now(), revoked_reason = 'revoked', sealed_secret = NULL, revoked_by = NULLIF(sqlc.arg(revoked_by)::text, '')::uuid
  FROM repositories r JOIN project p ON p.id = r.project_id
 WHERE l.secret_sha256 = sqlc.arg(secret_sha256)::bytea AND l.revoked_at IS NULL AND r.id = l.repository_id
RETURNING l.id::text AS id, l.path, p.key AS project_key, r.key AS repository_key,
          COALESCE((SELECT cp.kind FROM principal cp WHERE cp.id = l.created_by), '')::text AS created_by_kind,
          COALESCE((SELECT cp.name FROM principal cp WHERE cp.id = l.created_by), '')::text AS created_by_name;

-- name: FileLinksRevokeItems :many
-- The links of the files a removal took (R-STOR-018): revoked for good in the removing transaction, so that a later upload to the path
-- opens none of them.
UPDATE file_link
   SET revoked_at = now(), revoked_reason = 'file_deleted', sealed_secret = NULL, revoked_by = NULLIF(sqlc.arg(revoked_by)::text, '')::uuid
 WHERE item_id = ANY(sqlc.arg(item_ids)::bigint[]) AND repository_id = sqlc.arg(repository_id)::bigint AND revoked_at IS NULL
RETURNING id::text AS id;

-- name: FileLinksRevokeByID :many
-- The replay of a journaled revocation after a restore (R-HA-054): the links of the entry that the restored database holds alive.
UPDATE file_link
   SET revoked_at = now(), revoked_reason = sqlc.arg(reason)::text, sealed_secret = NULL
 WHERE id = ANY(sqlc.arg(ids)::text[]::uuid[]) AND revoked_at IS NULL
RETURNING id::text AS id;

-- name: FileLinksKnown :one
-- How many of the IDs the restored database holds, revoked or not.
SELECT count(*)::bigint FROM file_link WHERE id = ANY(sqlc.arg(ids)::text[]::uuid[]);

-- name: FileLinksNoteUses :execrows
-- The downloads a replica counted since its last flush, one row per link: {"id": "<uuid>", "n": <count>, "at": "<RFC 3339>"}.
UPDATE file_link l
   SET downloads = l.downloads + u.n, last_used_at = GREATEST(COALESCE(l.last_used_at, u.at), u.at)
  FROM jsonb_to_recordset(sqlc.arg(uses)::jsonb) AS u(id uuid, n bigint, at timestamptz)
 WHERE l.id = u.id;

-- name: FileLinksSealedAfter :many
-- The walk of secrets-reencrypt over file_link.sealed_secret (R-ARCH-021 rotation step 3): a keyset batch of the live links' sealed
-- copies in ID order, locked so that a concurrent revoke waits for the batch.
SELECT id::text AS id, sealed_secret::text AS sealed_secret FROM file_link
 WHERE id > sqlc.arg(after)::text::uuid AND sealed_secret IS NOT NULL
 ORDER BY id
 LIMIT sqlc.arg(batch)::int
   FOR UPDATE;

-- name: FileLinkUpdateSealed :exec
UPDATE file_link SET sealed_secret = sqlc.arg(sealed)::text WHERE id = sqlc.arg(id)::text::uuid AND sealed_secret IS NOT NULL;
