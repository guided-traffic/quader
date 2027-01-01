-- The statements of the Ollama data port's remote class (internal/formatdata/ollama; formats/ollama.md R-OLL-011, R-OLL-016): the remote's
-- own key, the tags a remote holds, the version of a client's pull and the purge after a restore without the remote caches.

-- name: OllamaInsertRemoteKey :exec
-- The key of a remote, in the transaction that creates it or at its first use (Q-OLL-29); a remote that has one keeps it, and a
-- repository that is no Ollama remote gets none.
INSERT INTO ollama_remote_keys (repo_id, public_key, private_key)
SELECT sqlc.arg(repo_id)::bigint, sqlc.arg(public_key)::text, sqlc.arg(private_key)::text
 WHERE EXISTS (SELECT 1 FROM repositories WHERE id = sqlc.arg(repo_id)::bigint AND format = 'ollama' AND class = 'remote')
ON CONFLICT (repo_id) DO NOTHING;

-- name: OllamaRemoteKey :one
SELECT public_key::text AS public_key, private_key::text AS private_key, created_at
  FROM ollama_remote_keys
 WHERE repo_id = sqlc.arg(repo_id)::bigint;

-- name: OllamaListSealedRemoteKeysAfter :many
-- The sealed private keys after a repository, in its order: the walk of secrets-reencrypt over ollama_remote_keys.private_key
-- (R-ARCH-021). The rows of a batch are locked, so a concurrent change of a key waits.
SELECT repo_id, private_key::text AS private_key
  FROM ollama_remote_keys
 WHERE repo_id > sqlc.arg(after_id)::bigint
 ORDER BY repo_id
 LIMIT sqlc.arg(batch)::bigint
   FOR UPDATE;

-- name: OllamaUpdateSealedRemoteKey :exec
UPDATE ollama_remote_keys SET private_key = sqlc.arg(sealed)::text WHERE repo_id = sqlc.arg(repo_id)::bigint;

-- name: OllamaHeldTags :many
-- The tags of a name a remote repository holds: its stored tag documents (`<name>/_tags/<tag>`, R-OLL-005), also those whose document the
-- upstream deleted, which stay served (repositories-and-proxy.md R-REPO-029, Q-REPO-494), each with the row of the manifest its fill
-- recorded. The most recently fetched first; the index remote_cache_entries_tag_time answers the name. children are the recorded manifests
-- among a list's children, a JSON array of {"digest": "<hex>", "size": <config and layers>}; a model, which has a size, names none.
SELECT e.tag::text AS tag, e.blob_sha256::bytea AS digest, m.content_size, e.fetched_at,
       (CASE WHEN m.content_size = 0 THEN COALESCE((
         SELECT jsonb_agg(jsonb_build_object('digest', encode(c.digest, 'hex'), 'size', c.content_size) ORDER BY c.digest)
           FROM ollama_references r
           JOIN ollama_manifests c ON c.repo_id = r.repo_id AND c.name = r.name AND c.digest = r.target
          WHERE r.repo_id = m.repo_id AND r.name = m.name AND r.manifest = m.digest AND r.kind = 'child'), '[]'::jsonb)
        ELSE '[]'::jsonb END)::jsonb AS children
  FROM remote_cache_entries e
  JOIN ollama_manifests m ON m.repo_id = e.repo_id AND m.name = e.tag_name AND m.digest = e.blob_sha256
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.tag_name = sqlc.arg(name)::text
   AND e.tag_name IS NOT NULL AND e.kind = 'metadata' AND e.variant = ''
 ORDER BY e.fetched_at DESC, e.tag
 LIMIT sqlc.arg(max_rows)::int;

-- name: OllamaDownloadVersions :many
-- The version of a client's pull of a model (operations-and-observability.md R-OPS-049, formats/ollama.md R-OLL-016): for each
-- (repository, name, digest of the pull's first file), the tag of the remote whose manifest is that digest, names it, or names a child
-- that names it (a list, its child, the child's config and layers), the most recently validated first. Without such a tag, the digest of
-- the topmost manifest the file belongs to (a pull by digest); "" when the file belongs to no stored manifest. The queries are a JSON
-- array of {ord, repo_id, name, digest (hex)}; the answer has one row per query, in the order of ord.
SELECT t.ord::bigint AS ord,
       COALESCE(
         (SELECT substr(e.path, char_length(t.name) + 8)
            FROM (SELECT decode(t.digest, 'hex') AS m
                  UNION ALL
                  SELECT r1.manifest FROM ollama_references r1
                   WHERE r1.repo_id = t.repo_id AND r1.name = t.name AND r1.target = decode(t.digest, 'hex')
                  UNION ALL
                  SELECT r2.manifest FROM ollama_references r1
                    JOIN ollama_references r2 ON r2.repo_id = r1.repo_id AND r2.name = r1.name AND r2.target = r1.manifest
                   WHERE r1.repo_id = t.repo_id AND r1.name = t.name AND r1.target = decode(t.digest, 'hex')) c
            JOIN remote_cache_entries e ON e.repo_id = t.repo_id AND e.blob_sha256 = c.m
           WHERE e.kind = 'metadata' AND e.variant = ''
             AND left(e.path, char_length(t.name) + 7) = t.name || '/_tags/'
             AND position('/' IN substr(e.path, char_length(t.name) + 8)) = 0
           ORDER BY e.validated_at DESC, e.path
           LIMIT 1),
         (SELECT 'sha256:' || encode(c.m, 'hex')
            FROM (SELECT decode(t.digest, 'hex') AS m, 0 AS lvl
                  UNION ALL
                  SELECT r1.manifest, 1 FROM ollama_references r1
                   WHERE r1.repo_id = t.repo_id AND r1.name = t.name AND r1.target = decode(t.digest, 'hex')
                  UNION ALL
                  SELECT r2.manifest, 2 FROM ollama_references r1
                    JOIN ollama_references r2 ON r2.repo_id = r1.repo_id AND r2.name = r1.name AND r2.target = r1.manifest
                   WHERE r1.repo_id = t.repo_id AND r1.name = t.name AND r1.target = decode(t.digest, 'hex')) c
            JOIN ollama_manifests om ON om.repo_id = t.repo_id AND om.name = t.name AND om.digest = c.m
           ORDER BY c.lvl DESC, c.m
           LIMIT 1),
         '')::text AS version
  FROM jsonb_to_recordset(sqlc.arg(queries)::text::jsonb) AS t(ord bigint, repo_id bigint, name text, digest text)
 ORDER BY t.ord;

-- name: OllamaPurgeRemote :execrows
-- The manifest rows of a remote after its cache was emptied (R-BAK-008): a fill records them anew. The references go with them.
DELETE FROM ollama_manifests WHERE repo_id = sqlc.arg(repo_id)::bigint;

-- name: OllamaListedTags :one
-- The tags ollama.com's page listed of a name at the last lookup (formats/ollama.md Q-OLL-75), as the catalogue wrote them.
SELECT tags::jsonb AS tags, read_at
  FROM ollama_listed_tags
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text;

-- name: OllamaKeepListedTags :exec
-- Keeps what a lookup read of the page, in place of what an earlier one read.
INSERT INTO ollama_listed_tags (repo_id, name, tags, read_at)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(tags)::jsonb, now())
ON CONFLICT (repo_id, name) DO UPDATE SET tags = EXCLUDED.tags, read_at = EXCLUDED.read_at;

-- name: OllamaTrimListedTags :exec
-- Bounds the models a repository keeps a list of: the most recently read max_rows stay.
DELETE FROM ollama_listed_tags
 WHERE repo_id = sqlc.arg(repo_id)::bigint
   AND name IN (SELECT l.name FROM ollama_listed_tags l
                 WHERE l.repo_id = sqlc.arg(repo_id)::bigint
                 ORDER BY l.read_at DESC, l.name
                OFFSET sqlc.arg(max_rows)::int);

-- name: OllamaForgetListedTags :exec
-- Forgets the list of a name whose page answered that ollama.com does not have the model.
DELETE FROM ollama_listed_tags WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text;

-- name: OllamaWithheldContent :many
-- The files of a remote's models that name no tag and that no delivered tag holds, by item path (remote-curation.md Q-CUR-108150): of the
-- names, the stored manifests and blobs and the recorded manifests, without what a delivered tag holds. tag_names and digests are parallel
-- arrays, one entry per delivered tag with the manifest it names. A tag holds its manifest, and a config, a layer or a list's child, which
-- are blobs of the model; a child holds its own files. A child a client asked for as a manifest is stored as one too, so it is named by
-- both paths.
WITH RECURSIVE shown AS (
    SELECT t.name, t.digest, 'manifest'::text AS kind
      FROM (SELECT unnest(sqlc.arg(tag_names)::text[]) AS name, unnest(sqlc.arg(digests)::bytea[]) AS digest) t
    UNION
    SELECT s.name, r.target, r.kind::text
      FROM shown s
      JOIN ollama_references r ON r.repo_id = sqlc.arg(repo_id)::bigint AND r.name = s.name AND r.manifest = s.digest
     WHERE s.kind <> 'blob'
), stored AS (
    SELECT n.name, i.path::text AS path
      FROM unnest(sqlc.arg(names)::text[]) AS n(name)
     CROSS JOIN unnest(ARRAY['/_manifests', '/_blobs']) AS f(folder)
      JOIN items i ON i.repo_id = sqlc.arg(repo_id)::bigint AND i.parent_path = n.name || f.folder AND i.kind = 'file' AND i.trashed_at IS NULL
    UNION
    SELECT m.name::text, m.name || '/_manifests/sha256:' || encode(m.digest, 'hex')
      FROM ollama_manifests m
     WHERE m.repo_id = sqlc.arg(repo_id)::bigint AND m.name = ANY(sqlc.arg(names)::text[])
)
SELECT c.name::text AS name, c.path::text AS path
  FROM stored c
 WHERE c.path NOT IN (
           SELECT s.name || '/_manifests/sha256:' || encode(s.digest, 'hex') FROM shown s WHERE s.kind <> 'blob'
           UNION ALL
           SELECT s.name || '/_blobs/sha256:' || encode(s.digest, 'hex') FROM shown s WHERE s.kind <> 'manifest')
 ORDER BY 1, 2;
