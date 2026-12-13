-- name: LiveItem :many
SELECT id FROM items WHERE repo_id = $1 AND path = $2 AND trashed_at IS NULL;

-- name: BlobReferences :one
-- trash: a trashed item references its blob as a live one does.
SELECT count(*) FROM items WHERE blob_sha256 = $1;

-- name: ItemByID :many
-- The item of an id, which may be in the trash, and says nothing about it.
SELECT path FROM items i WHERE i.id = $1;

-- name: InsertItem :exec
INSERT INTO items (repo_id, path) VALUES ($1, $2);

-- name: ItemPropertiesOf :many
SELECT key FROM item_properties WHERE item_id = $1;
