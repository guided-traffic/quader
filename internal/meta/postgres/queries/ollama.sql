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
-- The tags a local repository serves of a name, newest push first.
SELECT pv.version::text AS tag
FROM package_versions pv
JOIN packages p ON p.id = pv.package_id
JOIN items i ON i.id = pv.lead_item_id
WHERE p.repo_id = sqlc.arg(repo_id)::bigint AND p.name = sqlc.arg(name)::text AND pv.trashed_at IS NULL AND i.trashed_at IS NULL
ORDER BY pv.id DESC
LIMIT sqlc.arg(max_rows)::int;

-- name: OllamaStoredFile :many
-- The live file at a path of the repository that holds a version, as the package view reads it (formats/ollama.md R-OLL-018, Q-OLL-14).
-- At most one row. A version is a row of package_versions or, with a negative id, a remote's tag entry of ollama_remote_tags (00245),
-- whose path is the entry's: its document is the manifest, and the remote's other files are its items.
WITH v AS (
  SELECT p.repo_id, NULL::bytea AS doc, ''::text AS doc_path
    FROM package_versions pv
    JOIN packages p ON p.id = pv.package_id
   WHERE pv.id = sqlc.arg(version_id)::bigint
  UNION ALL
  SELECT e.repo_id, e.blob_sha256, e.path::text
    FROM remote_cache_entries e
   WHERE sqlc.arg(version_id)::bigint < 0 AND e.id = -sqlc.arg(version_id)::bigint
     AND e.tag_name IS NOT NULL AND e.kind = 'metadata' AND e.variant = ''
), f AS (
  SELECT i.blob_sha256
    FROM v
    JOIN items i ON i.repo_id = v.repo_id AND i.path = sqlc.arg(path)::text AND i.kind = 'file' AND i.trashed_at IS NULL
  UNION ALL
  SELECT v.doc
    FROM v
   WHERE v.doc IS NOT NULL AND v.doc_path = sqlc.arg(path)::text
)
SELECT f.blob_sha256, b.size
FROM f
JOIN blobs b ON b.sha256 = f.blob_sha256
LIMIT 1;

-- name: OllamaVersionSizes :many
-- The size of each version as the package screens show it (formats/ollama.md R-OLL-018): the manifest its tag holds with the config and
-- the layers it names, and for a model list each child's the same. A version is a row of package_versions, whose lead item holds the
-- manifest, or, with a negative id, a remote's tag entry (00245), whose document is the manifest. A version whose tag names no manifest
-- row is absent. The sizes are what the manifests claim, so the sum stops at the largest bigint, as each row's content_size does.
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
       LEAST(m.size::numeric + m.content_size + COALESCE((
         SELECT sum(c.size::numeric + c.content_size)
         FROM ollama_references r
         JOIN ollama_manifests c ON c.repo_id = r.repo_id AND c.name = r.name AND c.digest = r.target
         WHERE r.repo_id = m.repo_id AND r.name = m.name AND r.manifest = m.digest AND r.kind = 'child'
       ), 0), 9223372036854775807)::bigint AS bytes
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

-- name: OllamaManifestTags :many
-- The live tags that name each given manifest (the three arrays name one each by their place: the repository's qualified name, the name and
-- the digest): what a screen names a manifest by (formats/ollama.md R-OLL-005, api-and-ui.md R-UI-283). A local tag by the content of its
-- item, a remote's by its stored tag document. Of each manifest at most max_read tags are read, and only these are ordered: the newest
-- first, at most max_tags of a manifest after the first skip and max_rows in all, the first of each manifest before the second of any. Read
-- by the digests (items_blob, remote_cache_entries_tag_digest) or by the name's tags (items_children).
WITH asked AS MATERIALIZED (
    SELECT DISTINCT k.repo, pr.id AS repo_id, k.name, k.digest
      FROM (SELECT unnest(sqlc.arg(repos)::text[]) AS repo, unnest(sqlc.arg(names)::text[]) AS name, unnest(sqlc.arg(digests)::bytea[]) AS digest) k
      JOIN project rp ON rp.key = split_part(k.repo, '/', 1)
      JOIN repositories pr ON pr.project_id = rp.id AND pr.key = split_part(k.repo, '/', 2)
     WHERE pr.format = 'ollama'
), named AS (
    SELECT a.repo, a.name, a.digest, c.tag, c.at
      FROM asked a
     CROSS JOIN LATERAL (
        SELECT substr(i.path, length(a.name) + 8)::text AS tag, i.modified_at AS at
          FROM items i
         WHERE i.blob_sha256 = a.digest AND i.repo_id = a.repo_id AND i.parent_path = a.name || '/_tags'
           AND i.kind = 'file' AND i.trashed_at IS NULL
        UNION ALL
        SELECT e.tag::text, e.fetched_at
          FROM remote_cache_entries e
         WHERE e.repo_id = a.repo_id AND e.tag_name = a.name AND e.blob_sha256 = a.digest
           AND e.tag_name IS NOT NULL AND e.kind = 'metadata' AND e.variant = ''
         LIMIT sqlc.arg(max_read)::int) c
)
SELECT t.repo::text AS repo, t.name::text AS name, t.digest::bytea AS digest, t.tag::text AS tag
  FROM (SELECT n.*, row_number() OVER (PARTITION BY n.repo, n.name, n.digest ORDER BY n.at DESC, n.tag) AS place FROM named n) t
 WHERE t.place > sqlc.arg(skip)::bigint AND t.place <= sqlc.arg(skip)::bigint + sqlc.arg(max_tags)::bigint
 ORDER BY t.place, t.repo, t.name, t.digest
 LIMIT sqlc.arg(max_rows)::int;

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

-- name: OllamaSweepRepositories :many
-- The local Ollama repositories the task ollama-sweep walks (formats/ollama.md R-OLL-020): a remote's blobs are cache entries and are
-- never swept.
SELECT r.id, p.key::text AS project_key, r.key::text AS repo_key
FROM repositories r
JOIN project p ON p.id = r.project_id
WHERE r.format = 'ollama' AND r.class = 'local'
ORDER BY r.id;

-- name: OllamaUnnamedBlobs :many
-- The blob items of a repository that no manifest of their model name names and that are older than the cut-off, in path order after a
-- cursor (R-OLL-020). The rows of a manifest in the trash can count, so what a restore needs is no candidate, nor is a blob an unfinished
-- upload session of the name holds the digest of. name is the path without its last two segments.
SELECT i.path::text AS path,
       left(i.parent_path, length(i.parent_path) - 7)::text AS name,
       i.blob_sha256 AS digest
FROM items i
WHERE i.repo_id = sqlc.arg(repo_id)::bigint
  AND i.kind = 'file' AND i.trashed_at IS NULL
  AND right(i.parent_path, 7) = '/_blobs'
  AND i.path > sqlc.arg(after_path)::text
  AND i.created_at < sqlc.arg(before)::text::timestamptz
  AND NOT EXISTS (SELECT 1 FROM ollama_references r
                  WHERE r.repo_id = i.repo_id AND r.name = left(i.parent_path, length(i.parent_path) - 7)
                    AND r.target = i.blob_sha256)
  AND NOT EXISTS (SELECT 1 FROM upload_sessions s
                  WHERE s.repo_id = i.repo_id AND s.binding = left(i.parent_path, length(i.parent_path) - 7)
                    AND s.digest = i.blob_sha256 AND s.state IN ('open', 'completing', 'assembled'))
ORDER BY i.path
LIMIT sqlc.arg(max_rows)::int;

-- name: OllamaBlobStillUnnamed :one
-- The sweep's re-check in the transaction that removes a blob item, after it locked the model name's package row: OllamaUnnamedBlobs'
-- conditions hold now, and the item is the one the scan saw.
SELECT COALESCE(NOT EXISTS (SELECT 1 FROM ollama_references r
                   WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.name = sqlc.arg(name)::text AND r.target = sqlc.arg(digest)::bytea)
   AND EXISTS (SELECT 1 FROM items i
               WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.path = sqlc.arg(path)::text AND i.kind = 'file'
                 AND i.trashed_at IS NULL AND i.blob_sha256 = sqlc.arg(digest)::bytea
                 AND i.created_at < sqlc.arg(before)::text::timestamptz)
   AND NOT EXISTS (SELECT 1 FROM upload_sessions s
                   WHERE s.repo_id = sqlc.arg(repo_id)::bigint AND s.binding = sqlc.arg(name)::text
                     AND s.digest = sqlc.arg(digest)::bytea AND s.state IN ('open', 'completing', 'assembled')), false)::boolean
  AS unnamed;

-- name: OllamaUnrecordedManifests :many
-- The manifests stored under a model name that have no row (Q-OLL-80), as a file of their own or as a list's child, which is a blob:
-- nobody knows which files they name, so ollama-sweep leaves the name. With trash those in the trash can count, since a restore brings them
-- back; the range of the path is what the index items_trash filters by. trash: reads the trashed rows.
SELECT f.path::text AS path, f.trashed::boolean AS trashed
FROM (SELECT i.blob_sha256 AS digest, i.path, false AS trashed FROM items i
       WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.parent_path = sqlc.arg(name)::text || '/_manifests' AND i.kind = 'file'
         AND i.trashed_at IS NULL
      UNION ALL
      SELECT i.blob_sha256, i.path, true FROM items i
       WHERE sqlc.arg(trash)::boolean AND i.repo_id = sqlc.arg(repo_id)::bigint AND i.kind = 'file' AND i.trashed_at IS NOT NULL
         AND i.parent_path = sqlc.arg(name)::text || '/_manifests'
         AND i.path > sqlc.arg(name)::text || '/_manifests/' AND i.path < sqlc.arg(name)::text || '/_manifests0'
      UNION
      SELECT r.target, r.name || '/_blobs/sha256:' || encode(r.target, 'hex'), false FROM ollama_references r
       WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.name = sqlc.arg(name)::text AND r.kind = 'child') f
WHERE NOT EXISTS (SELECT 1 FROM ollama_manifests m
                  WHERE m.repo_id = sqlc.arg(repo_id)::bigint AND m.name = sqlc.arg(name)::text AND m.digest = f.digest)
ORDER BY f.path, f.trashed;
