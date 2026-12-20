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

-- name: OllamaReferencedByAny :many
-- The manifests of a name that name one of the targets, as a blob or as a child: one statement for every blob of a removed model, of
-- which a model in safetensors has thousands.
SELECT target, manifest
FROM ollama_references
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND target = ANY(sqlc.arg(targets)::bytea[])
ORDER BY target, manifest;

-- name: OllamaManifestsAmong :many
-- The digests among the given ones that are recorded manifests of the name.
SELECT digest
FROM ollama_manifests
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND digest = ANY(sqlc.arg(digests)::bytea[])
ORDER BY digest;

-- name: OllamaIsChild :one
-- Whether a manifest of the name names the target as a child (formats/ollama.md Q-OLL-8), by ollama_references_target.
SELECT EXISTS (
  SELECT 1 FROM ollama_references
   WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND target = sqlc.arg(target)::bytea AND kind = 'child'
)::boolean AS child;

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
-- At most one row. A version is a row of package_versions or, with a negative id, a remote's tag entry of ollama_remote_tags (00245),
-- whose path is the entry's: its document is the manifest, and the remote's other files are its items.
WITH v AS (
  SELECT p.repo_id, p.name::text AS name, NULL::bytea AS doc, ''::text AS doc_path
    FROM package_versions pv
    JOIN packages p ON p.id = pv.package_id
   WHERE pv.id = sqlc.arg(version_id)::bigint
  UNION ALL
  SELECT e.repo_id, e.tag_name::text, e.blob_sha256, e.path::text
    FROM remote_cache_entries e
   WHERE sqlc.arg(version_id)::bigint < 0 AND e.id = -sqlc.arg(version_id)::bigint
     AND e.tag_name IS NOT NULL AND e.kind = 'metadata' AND e.variant = ''
), f AS (
  SELECT v.repo_id, v.name, i.blob_sha256
    FROM v
    JOIN items i ON i.repo_id = v.repo_id AND i.path = sqlc.arg(path)::text AND i.kind = 'file' AND i.trashed_at IS NULL
  UNION ALL
  SELECT v.repo_id, v.name, v.doc
    FROM v
   WHERE v.doc IS NOT NULL AND v.doc_path = sqlc.arg(path)::text
)
SELECT f.blob_sha256, b.size
FROM f
JOIN blobs b ON b.sha256 = f.blob_sha256
  -- What the serve check refuses (R-OLL-020, ServeCheck of delete.go) is not read either: a file that holds a manifest a mark of the name
  -- withholds, and a blob of a name with a mark that no manifest of the name that is not withheld names. Only a local repository's
  -- replay writes a mark.
WHERE NOT EXISTS (SELECT 1 FROM ollama_tombstones t WHERE t.repo_id = f.repo_id AND t.name = f.name AND t.digest = f.blob_sha256)
  AND (NOT starts_with(sqlc.arg(path)::text, f.name || '/_blobs/')
       OR NOT EXISTS (SELECT 1 FROM ollama_tombstones t WHERE t.repo_id = f.repo_id AND t.name = f.name)
       OR EXISTS (
          SELECT 1 FROM ollama_references r
           WHERE r.repo_id = f.repo_id AND r.name = f.name AND r.target = f.blob_sha256
             AND NOT EXISTS (SELECT 1 FROM ollama_tombstones t WHERE t.repo_id = r.repo_id AND t.name = r.name AND t.digest = r.manifest)))
LIMIT 1;

-- name: OllamaVersionSizes :many
-- The size of each version as the package screens show it (formats/ollama.md R-OLL-018): the manifest its tag holds with the config and
-- the layers it names, and for a model list each child's the same. A version is a row of package_versions, whose lead item holds the
-- manifest, or, with a negative id, a remote's tag entry (00245), whose document is the manifest. A version whose tag names no manifest
-- row is absent.
WITH v AS (
  SELECT pv.id, p.repo_id, p.name::text AS name, i.blob_sha256 AS digest
    FROM package_versions pv
    JOIN packages p ON p.id = pv.package_id
    JOIN items i ON i.id = pv.lead_item_id AND i.trashed_at IS NULL
   WHERE pv.id = ANY(sqlc.arg(version_ids)::bigint[])
  UNION ALL
  SELECT -e.id, e.repo_id, e.tag_name::text, e.blob_sha256
    FROM remote_cache_entries e
   WHERE e.id = ANY(SELECT -x FROM unnest(sqlc.arg(version_ids)::bigint[]) AS x WHERE x < 0)
     AND e.tag_name IS NOT NULL AND e.kind = 'metadata' AND e.variant = ''
)
SELECT v.id::bigint AS version_id,
       (m.size + m.content_size + COALESCE((
         SELECT sum(c.size + c.content_size)
         FROM ollama_references r
         JOIN ollama_manifests c ON c.repo_id = r.repo_id AND c.name = r.name AND c.digest = r.target
         WHERE r.repo_id = m.repo_id AND r.name = m.name AND r.manifest = m.digest AND r.kind = 'child'
       ), 0))::bigint AS bytes
FROM v
JOIN ollama_manifests m ON m.repo_id = v.repo_id AND m.name = v.name AND m.digest = v.digest;

-- name: OllamaTagTargets :many
-- The manifests the tags at the paths name (formats/ollama.md R-OLL-005, Q-OLL-61): a local tag item's blob, or a remote's stored tag
-- document, whose bytes are the manifest. The copy of a tag starts its closure here.
SELECT i.path::text AS path, i.blob_sha256::bytea AS digest
  FROM items i
 WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.path = ANY(sqlc.arg(paths)::text[]) AND i.kind = 'file' AND i.trashed_at IS NULL
UNION ALL
SELECT e.path::text, e.blob_sha256::bytea
  FROM remote_cache_entries e
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.path = ANY(sqlc.arg(paths)::text[]) AND e.kind = 'metadata'
   AND e.blob_sha256 IS NOT NULL
   AND NOT EXISTS (SELECT 1 FROM items x WHERE x.repo_id = e.repo_id AND x.path = e.path AND x.kind = 'file' AND x.trashed_at IS NULL)
 ORDER BY 1;

-- name: OllamaCopyManifests :execrows
-- The rows of the manifests a copy linked into another repository or under another name (formats/ollama.md Q-OLL-61): each row as the
-- source records it, under the target's repository and name. A row is a function of the manifest's bytes, which are the target's bytes
-- too; a manifest the target records already keeps its row.
INSERT INTO ollama_manifests (repo_id, name, digest, media_type, size, content_size)
SELECT sqlc.arg(to_repo_id)::bigint, sqlc.arg(to_name)::text, m.digest, m.media_type, m.size, m.content_size
  FROM ollama_manifests m
 WHERE m.repo_id = sqlc.arg(from_repo_id)::bigint AND m.name = sqlc.arg(from_name)::text AND m.digest = ANY(sqlc.arg(digests)::bytea[])
ON CONFLICT (repo_id, name, digest) DO NOTHING;

-- name: OllamaCopyReferences :execrows
-- The references of the manifests OllamaCopyManifests copied, under the target's repository and name.
INSERT INTO ollama_references (repo_id, name, manifest, target, kind, runner, format)
SELECT sqlc.arg(to_repo_id)::bigint, sqlc.arg(to_name)::text, r.manifest, r.target, r.kind, r.runner, r.format
  FROM ollama_references r
 WHERE r.repo_id = sqlc.arg(from_repo_id)::bigint AND r.name = sqlc.arg(from_name)::text AND r.manifest = ANY(sqlc.arg(digests)::bytea[])
ON CONFLICT (repo_id, name, manifest, target) DO NOTHING;
