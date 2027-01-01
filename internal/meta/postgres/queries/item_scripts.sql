-- The scripts a package file carries (migration 00400, api-and-ui.md R-UI-221), one set of statements for every format
-- (internal/packages/scripts). The row of item_script_reads is the lock of a file's scripts and is written first.

-- name: ItemScriptsHold :execrows
-- Holds a stored file with the content sha256, or whatever it holds for null, until the transaction ends: a job takes it before the
-- format's own row of the file, so that it waits for a fill or a delete of the file here and nowhere else (docs/developer/database.md). It
-- counts no row for a file that holds other bytes or is gone.
-- trash: a file in the trash can is held too, as ItemScriptsMark writes its row.
SELECT i.id
  FROM items i
 WHERE i.id = sqlc.arg(item_id)::bigint AND i.kind = 'file'
   AND (sqlc.narg(sha256)::bytea IS NULL OR i.blob_sha256 = sqlc.narg(sha256)::bytea)
   FOR SHARE OF i;

-- name: ItemScriptsMark :execrows
-- Says whether the scripts of a stored file are known, and locks the row until the transaction ends. sha256 is the content they were read
-- from: a file that holds other bytes meanwhile, or is gone, gets no row; null takes the content the item holds now. The share lock waits
-- for a transaction that replaces the item's content and reads the item again after it, so that no mark names the content before; it holds
-- the content until this transaction ends.
-- trash: a file in the trash can keeps what was read of it, so that a restore shows its scripts.
INSERT INTO item_script_reads (item_id, sha256, state)
SELECT i.id, i.blob_sha256, sqlc.arg(state)::text
  FROM items i
 WHERE i.id = sqlc.arg(item_id)::bigint AND i.kind = 'file'
   AND (sqlc.narg(sha256)::bytea IS NULL OR i.blob_sha256 = sqlc.narg(sha256)::bytea)
   FOR SHARE OF i
ON CONFLICT (item_id) DO UPDATE SET sha256 = EXCLUDED.sha256, state = EXCLUDED.state;

-- name: ItemScriptsClear :exec
-- The scripts of a file before they are written again, after its mark: a file's scripts are replaced, never merged.
DELETE FROM item_scripts WHERE item_id = sqlc.arg(item_id)::bigint;

-- name: ItemScriptsPut :exec
-- Writes the scripts of a file in the order given, one element of each array per script; the body is kept for a script of the kind text
-- only.
INSERT INTO item_scripts (item_id, position, name, interpreter, kind, size, lines, bidi, controls, rewritten, body)
SELECT sqlc.arg(item_id)::bigint, s.position, s.name, s.interpreter, s.kind, s.size, s.lines, s.bidi, s.controls, s.rewritten,
       CASE WHEN s.kind = 'text' THEN s.body END
  FROM (SELECT generate_series(1, cardinality(sqlc.arg(names)::text[])) AS position, unnest(sqlc.arg(names)::text[]) AS name,
               unnest(sqlc.arg(interpreters)::text[]) AS interpreter, unnest(sqlc.arg(kinds)::text[]) AS kind,
               unnest(sqlc.arg(sizes)::bigint[]) AS size, unnest(sqlc.arg(line_counts)::int[]) AS lines,
               unnest(sqlc.arg(bidis)::int[]) AS bidi, unnest(sqlc.arg(control_counts)::int[]) AS controls,
               unnest(sqlc.arg(rewrites)::boolean[]) AS rewritten, unnest(sqlc.arg(bodies)::text[]) AS body) AS s;

-- name: ItemScripts :many
-- The scripts of a live file in the format's order with the state of their reading, in one statement, so that neither is of another
-- reading: no row for a file not read yet, and one row without a name for a file without a script or with unread ones.
SELECT sr.state, COALESCE(s.name, '')::text AS name, COALESCE(s.interpreter, '')::text AS interpreter, COALESCE(s.kind, '')::text AS kind,
       COALESCE(s.size, 0)::bigint AS size, COALESCE(s.lines, 0)::int AS lines, COALESCE(s.bidi, 0)::int AS bidi,
       COALESCE(s.controls, 0)::int AS controls, COALESCE(s.rewritten, false)::boolean AS rewritten, COALESCE(s.body, '')::text AS body
  FROM items i
  JOIN item_script_reads sr ON sr.item_id = i.id AND sr.sha256 IS NOT DISTINCT FROM i.blob_sha256
  LEFT JOIN item_scripts s ON s.item_id = i.id
 WHERE i.id = sqlc.arg(item_id)::bigint AND i.trashed_at IS NULL
 ORDER BY s.position;

-- name: ItemScriptFiles :many
-- The live files of a version in a repository with the state of the reading of their scripts, '' for one not read yet or read from other
-- bytes than the file holds.
SELECT pv.id AS version_id, i.id AS item_id, i.path::text AS path, COALESCE(sr.state, '')::text AS state
  FROM packages p
  JOIN package_versions pv ON pv.package_id = p.id AND pv.version = sqlc.arg(version)::text AND pv.trashed_at IS NULL
  JOIN items i ON i.version_id = pv.id AND i.trashed_at IS NULL AND i.kind = 'file'
  LEFT JOIN item_script_reads sr ON sr.item_id = i.id AND sr.sha256 IS NOT DISTINCT FROM i.blob_sha256
 WHERE p.repo_id = sqlc.arg(repo_id)::bigint AND p.name = sqlc.arg(package)::text
 ORDER BY i.path;

-- name: ItemScriptNames :many
-- The live files of versions, each with whether its scripts are known and their names in the format's order: what a version runs.
SELECT i.version_id::bigint AS version_id, COALESCE(sr.state = 'read', false)::boolean AS known,
       ARRAY(SELECT s.name FROM item_scripts s WHERE s.item_id = i.id ORDER BY s.position)::text[] AS names
  FROM items i
  LEFT JOIN item_script_reads sr ON sr.item_id = i.id AND sr.sha256 IS NOT DISTINCT FROM i.blob_sha256
 WHERE i.version_id = ANY(sqlc.arg(version_ids)::bigint[]) AND i.trashed_at IS NULL AND i.kind = 'file'
 ORDER BY i.version_id, i.path;
