-- The statements of the Ollama data port (internal/formatdata/ollama; formats/ollama.md R-OLL-005, R-OLL-009): the rows a push writes,
-- the checks it makes under the package's lock, the reads of a removal and of the package view. A digest travels as bytea; the format's
-- paths are built by the format and arrive as text.

-- name: OllamaPutManifest :exec
-- Records a manifest of a name; its row is a function of its bytes, so one that is recorded already stays as it is.
INSERT INTO ollama_manifests (repo_id, name, digest, media_type, size, content_size)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(digest)::bytea, sqlc.arg(media_type)::text,
        sqlc.arg(size)::bigint, sqlc.arg(content_size)::bigint)
ON CONFLICT (repo_id, name, digest) DO NOTHING;

-- name: OllamaPutReferences :exec
-- What a manifest names, one row per target; a row that is recorded already changes nothing. They travel as one JSON array of
-- {"target": "<hex>", "kind": "...", "runner": "...", "format": "..."} (sqlc has no multi-array unnest); an empty runner or format is
-- none.
INSERT INTO ollama_references (repo_id, name, manifest, target, kind, runner, format)
SELECT sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(manifest)::bytea, decode(e ->> 'target', 'hex'), e ->> 'kind',
       NULLIF(e ->> 'runner', ''), NULLIF(e ->> 'format', '')
FROM jsonb_array_elements(sqlc.arg(refs)::jsonb) AS e
ON CONFLICT (repo_id, name, manifest, target) DO NOTHING;

-- name: OllamaHasManifest :one
SELECT EXISTS (
  SELECT 1 FROM ollama_manifests
   WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND digest = sqlc.arg(digest)::bytea
)::boolean AS found;

-- name: OllamaReferences :many
-- What a manifest names, in the order of the targets.
SELECT target, kind, COALESCE(runner, '')::text AS runner, COALESCE(format, '')::text AS format
FROM ollama_references
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND manifest = sqlc.arg(manifest)::bytea
ORDER BY target;

-- name: OllamaReferencedBy :many
-- The manifests of a name that name the target, as a blob or as a child.
SELECT DISTINCT manifest
FROM ollama_references
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND target = sqlc.arg(target)::bytea
ORDER BY manifest;

-- name: OllamaRemoveManifest :exec
-- Deletes a manifest's row; its references go with it.
DELETE FROM ollama_manifests
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND digest = sqlc.arg(digest)::bytea;

-- name: OllamaTagsPointingAt :many
-- The tag items of a name whose content is the manifest with the digest: the tags a removal of the manifest takes.
SELECT path::text AS path
FROM items
WHERE repo_id = sqlc.arg(repo_id)::bigint AND parent_path = sqlc.arg(parent)::text AND kind = 'file' AND trashed_at IS NULL
  AND blob_sha256 = sqlc.arg(digest)::bytea
ORDER BY path;

-- name: OllamaExistingItems :many
-- The live files among the paths and their sizes (R-OLL-009: what a manifest names must be stored under the name, at the size its
-- descriptor declares).
SELECT path::text AS path, size
FROM items
WHERE repo_id = sqlc.arg(repo_id)::bigint AND path = ANY(sqlc.arg(paths)::text[]) AND kind = 'file' AND trashed_at IS NULL;

-- name: OllamaLockExistingItems :many
-- The same inside the commit transaction, with the rows held against a concurrent removal until the manifest's rows are written.
SELECT path::text AS path, size
FROM items
WHERE repo_id = sqlc.arg(repo_id)::bigint AND path = ANY(sqlc.arg(paths)::text[]) AND kind = 'file' AND trashed_at IS NULL
ORDER BY path
FOR SHARE;

-- name: OllamaStoredTags :many
-- The tags a local repository serves of a name, newest push first.
SELECT pv.version::text AS tag
FROM package_versions pv
JOIN packages p ON p.id = pv.package_id
JOIN items i ON i.id = pv.lead_item_id
WHERE p.repo_id = sqlc.arg(repo_id)::bigint AND p.name = sqlc.arg(name)::text AND pv.trashed_at IS NULL AND i.trashed_at IS NULL
ORDER BY pv.id DESC
LIMIT sqlc.arg(max_rows)::int;
