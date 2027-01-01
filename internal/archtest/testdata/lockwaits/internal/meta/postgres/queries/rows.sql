-- name: LockRow :many
-- A comment that says UPDATE changes nothing.
SELECT id FROM rows WHERE id = sqlc.arg(id)::bigint FOR NO KEY UPDATE;

-- name: ShareRow :many
SELECT r.id FROM rows r WHERE r.state <> 'delete' FOR SHARE OF r;

-- name: NextRow :many
SELECT id FROM rows FOR UPDATE SKIP LOCKED;

-- name: RemoveRow :many
WITH gone AS (SELECT id FROM rows FOR UPDATE) DELETE FROM rows USING gone WHERE rows.id = gone.id;

-- name: ReadRow :many
SELECT id FROM rows;

-- name: LockWriters :exec
LOCK TABLE rows IN SHARE ROW EXCLUSIVE MODE;
