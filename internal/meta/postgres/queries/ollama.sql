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
-- The tags a local repository serves of a name, newest push first: live versions whose manifest the replay did not withhold.
SELECT pv.version::text AS tag
FROM package_versions pv
JOIN packages p ON p.id = pv.package_id
JOIN items i ON i.id = pv.lead_item_id
WHERE p.repo_id = sqlc.arg(repo_id)::bigint AND p.name = sqlc.arg(name)::text AND pv.trashed_at IS NULL AND i.trashed_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM ollama_tombstones t WHERE t.repo_id = p.repo_id AND t.name = p.name AND t.digest = i.blob_sha256)
ORDER BY pv.id DESC
LIMIT sqlc.arg(max_rows)::int;

-- name: OllamaReplayRepository :many
-- The local Ollama repository a journal entry names (R-OLL-020). An entry about any other repository (a forged one included) finds
-- nothing and is "subject unknown".
SELECT r.id, (p.key || '/' || r.key)::text AS ref
FROM repositories r
JOIN project p ON p.id = r.project_id
WHERE r.id = sqlc.arg(repo_id)::bigint AND r.format = 'ollama' AND r.class = 'local';

-- name: OllamaManifestStored :one
-- Whether a manifest of the name is stored with exactly the digest: its row, and a live item at one of the paths (the manifest's own, or
-- the blob a list's child is stored as) whose content is the digest. The replay withholds and the command reinstates only such a manifest.
SELECT (EXISTS (
  SELECT 1 FROM ollama_manifests m
   WHERE m.repo_id = sqlc.arg(repo_id)::bigint AND m.name = sqlc.arg(name)::text AND m.digest = sqlc.arg(digest)::bytea
) AND EXISTS (
  SELECT 1 FROM items
   WHERE repo_id = sqlc.arg(repo_id)::bigint AND path = ANY(sqlc.arg(paths)::text[])
     AND kind = 'file' AND trashed_at IS NULL AND blob_sha256 = sqlc.arg(digest)::bytea
))::boolean AS stored;

-- name: OllamaPutTombstone :execrows
-- The mark of a manifest the journal replay withheld; a mark that is there stays.
INSERT INTO ollama_tombstones (repo_id, name, digest, withheld_at, deleted_by)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(digest)::bytea, sqlc.arg(withheld_at)::text::timestamptz,
        NULLIF(sqlc.arg(deleted_by)::text, '')::uuid)
ON CONFLICT (repo_id, name, digest) DO NOTHING;

-- name: OllamaDeleteTombstone :execrows
-- Reinstates a withheld manifest: removes the mark.
DELETE FROM ollama_tombstones
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND digest = sqlc.arg(digest)::bytea;

-- name: OllamaWithheldAmong :many
-- The digests among the given ones that a mark of the name withholds.
SELECT digest
FROM ollama_tombstones
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND digest = ANY(sqlc.arg(digests)::bytea[])
ORDER BY digest;

-- name: OllamaWithheldNames :many
-- The names that carry a mark: the set every replica keeps in memory.
SELECT DISTINCT repo_id, name FROM ollama_tombstones ORDER BY repo_id, name;

-- name: OllamaItemWithheld :one
-- Whether the live item at the path holds a manifest that a mark of the name withholds: a manifest item or a tag item.
SELECT EXISTS (
  SELECT 1 FROM items i
  JOIN ollama_tombstones t ON t.repo_id = i.repo_id AND t.name = sqlc.arg(name)::text AND t.digest = i.blob_sha256
  WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.path = sqlc.arg(path)::text AND i.kind = 'file' AND i.trashed_at IS NULL
)::boolean AS withheld;

-- name: OllamaBlobServed :one
-- Whether a blob of the name is served: the name carries no mark, or a manifest of it that is not withheld names the blob (as a config, a
-- layer or a list's child).
SELECT (NOT EXISTS (SELECT 1 FROM ollama_tombstones t WHERE t.repo_id = sqlc.arg(repo_id)::bigint AND t.name = sqlc.arg(name)::text)
     OR EXISTS (
        SELECT 1 FROM ollama_references r
         WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.name = sqlc.arg(name)::text AND r.target = sqlc.arg(target)::bytea
           AND NOT EXISTS (SELECT 1 FROM ollama_tombstones t WHERE t.repo_id = r.repo_id AND t.name = r.name AND t.digest = r.manifest)))::boolean;

-- name: OllamaWithheldVersions :many
-- The live versions (tags) of the repositories (by "<project>/<repository>") that point at a manifest the replay withheld.
SELECT pv.id
FROM package_versions pv
JOIN packages p ON p.id = pv.package_id
JOIN repositories r ON r.id = p.repo_id
JOIN project rp ON rp.id = r.project_id
JOIN items i ON i.id = pv.lead_item_id
JOIN ollama_tombstones t ON t.repo_id = p.repo_id AND t.name = p.name AND t.digest = i.blob_sha256
WHERE pv.trashed_at IS NULL AND r.format = 'ollama' AND (rp.key || '/' || r.key) = ANY(sqlc.arg(repos)::text[]);

-- name: OllamaStoredFile :many
-- The live file at a path of the repository that holds a version, as the package view reads it (formats/ollama.md R-OLL-018, Q-OLL-14).
-- At most one row. A tag a remote fetched is a cache entry and no version (H-3210), so only a repository's own files are read.
SELECT i.blob_sha256, b.size
FROM package_versions pv
JOIN packages p ON p.id = pv.package_id
JOIN items i ON i.repo_id = p.repo_id
JOIN blobs b ON b.sha256 = i.blob_sha256
WHERE pv.id = sqlc.arg(version_id)::bigint AND i.path = sqlc.arg(path)::text AND i.kind = 'file' AND i.trashed_at IS NULL
  -- What the serve check refuses (R-OLL-020, ServeCheck of delete.go) is not read either: an item that holds a manifest a mark of the
  -- name withholds, and a blob of a name with a mark that no manifest of the name that is not withheld names.
  AND NOT EXISTS (SELECT 1 FROM ollama_tombstones t WHERE t.repo_id = p.repo_id AND t.name = p.name AND t.digest = i.blob_sha256)
  AND (NOT starts_with(i.path, p.name || '/_blobs/')
       OR NOT EXISTS (SELECT 1 FROM ollama_tombstones t WHERE t.repo_id = p.repo_id AND t.name = p.name)
       OR EXISTS (
          SELECT 1 FROM ollama_references r
           WHERE r.repo_id = p.repo_id AND r.name = p.name AND r.target = i.blob_sha256
             AND NOT EXISTS (SELECT 1 FROM ollama_tombstones t WHERE t.repo_id = r.repo_id AND t.name = r.name AND t.digest = r.manifest)))
LIMIT 1;

-- name: OllamaVersionSizes :many
-- The size of each version as the package screens show it (formats/ollama.md R-OLL-018): the manifest its tag holds with the config and
-- the layers it names, and for a model list each child's the same. A version whose tag names no manifest row is absent.
SELECT pv.id AS version_id,
       (m.size + m.content_size + COALESCE((
         SELECT sum(c.size + c.content_size)
         FROM ollama_references r
         JOIN ollama_manifests c ON c.repo_id = r.repo_id AND c.name = r.name AND c.digest = r.target
         WHERE r.repo_id = m.repo_id AND r.name = m.name AND r.manifest = m.digest AND r.kind = 'child'
       ), 0))::bigint AS bytes
FROM package_versions pv
JOIN packages p ON p.id = pv.package_id
JOIN items i ON i.id = pv.lead_item_id
JOIN ollama_manifests m ON m.repo_id = p.repo_id AND m.name = p.name AND m.digest = i.blob_sha256
WHERE pv.id = ANY(sqlc.arg(version_ids)::bigint[]);
