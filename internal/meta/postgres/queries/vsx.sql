-- The statements of the VS Code extension data port (internal/formatdata/vsx; formats/vsx.md R-VSX-013 to R-VSX-015): the extensions and
-- versions a remote mirrors from the upstream's documents, the .vsix files it stored with their signature's check, and the documents it
-- stores.

-- name: VsxMirrorExtension :exec
-- What an extension's document says of the extension: its spelling, display name and facts.
INSERT INTO vsx_extensions (repo_id, folded, namespace, name, display_name, facts)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(folded)::text, sqlc.arg(namespace)::text, sqlc.arg(name)::text, sqlc.arg(display_name)::text,
        sqlc.arg(facts)::jsonb)
ON CONFLICT (repo_id, folded) DO UPDATE
   SET namespace = EXCLUDED.namespace, name = EXCLUDED.name, display_name = EXCLUDED.display_name, facts = EXCLUDED.facts
 WHERE (vsx_extensions.namespace, vsx_extensions.name, vsx_extensions.display_name, vsx_extensions.facts)
       IS DISTINCT FROM (EXCLUDED.namespace, EXCLUDED.name, EXCLUDED.display_name, EXCLUDED.facts);

-- name: VsxEnsureExtension :exec
-- The extension's row a page writes where its document has written none yet.
INSERT INTO vsx_extensions (repo_id, folded, namespace, name, display_name, facts)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(folded)::text, sqlc.arg(namespace)::text, sqlc.arg(name)::text, sqlc.arg(display_name)::text,
        sqlc.arg(facts)::jsonb)
ON CONFLICT (repo_id, folded) DO NOTHING;

-- name: VsxPutVersion :exec
-- One version and platform a page lists, as the page says it; seen_at is the first write's and stays (R-VSX-022).
INSERT INTO vsx_versions (repo_id, folded, version, platform, sort_key, published_at, pre_release, engine, dependencies, pack, web,
                          signature_listed, sha256_listed, key_id, page)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(folded)::text, sqlc.arg(version)::text, sqlc.arg(platform)::text, sqlc.arg(sort_key)::bytea,
        CASE WHEN sqlc.arg(published_at_us)::bigint = 0 THEN NULL
             ELSE timestamptz 'epoch' + sqlc.arg(published_at_us)::bigint * interval '1 microsecond' END, sqlc.arg(pre_release)::boolean, sqlc.arg(engine)::text, sqlc.arg(dependencies)::text[],
        sqlc.arg(pack)::text[], sqlc.arg(web)::boolean, sqlc.arg(signature_listed)::boolean, sqlc.arg(sha256_listed)::boolean,
        sqlc.arg(key_id)::text, sqlc.arg(page)::text)
ON CONFLICT (repo_id, folded, version, platform) DO UPDATE
   SET sort_key = EXCLUDED.sort_key, published_at = EXCLUDED.published_at, pre_release = EXCLUDED.pre_release, engine = EXCLUDED.engine,
       dependencies = EXCLUDED.dependencies, pack = EXCLUDED.pack, web = EXCLUDED.web, signature_listed = EXCLUDED.signature_listed,
       sha256_listed = EXCLUDED.sha256_listed, key_id = EXCLUDED.key_id, page = EXCLUDED.page;

-- name: VsxHoldUnlisted :exec
-- The versions the pages at page wrote that are not among listed (version/platform) and whose .vsix the repository holds live: they
-- stay, without their page (repositories-and-proxy.md R-REPO-079).
UPDATE vsx_versions v
   SET page = ''
 WHERE v.repo_id = sqlc.arg(repo_id)::bigint AND v.page = ANY (sqlc.arg(pages)::text[])
   AND NOT (v.version || '/' || v.platform = ANY (sqlc.arg(listed)::text[]))
   AND EXISTS (SELECT 1 FROM vsx_files f JOIN items i ON i.id = f.item_id AND i.trashed_at IS NULL
                WHERE f.repo_id = v.repo_id AND f.folded = v.folded AND f.version = v.version AND f.platform = v.platform);

-- name: VsxDropUnlisted :exec
-- The versions the pages at page wrote that are not among listed and that the repository does not hold: gone with the page's word.
DELETE FROM vsx_versions v
 WHERE v.repo_id = sqlc.arg(repo_id)::bigint AND v.page = ANY (sqlc.arg(pages)::text[])
   AND NOT (v.version || '/' || v.platform = ANY (sqlc.arg(listed)::text[]));

-- name: VsxDropBareExtensions :exec
-- The extensions of a repository left with no version and no stored .vsix, after the pages that named them went.
DELETE FROM vsx_extensions e
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.folded = ANY (sqlc.arg(folded)::text[])
   AND NOT EXISTS (SELECT 1 FROM vsx_versions v WHERE v.repo_id = e.repo_id AND v.folded = e.folded)
   AND NOT EXISTS (SELECT 1 FROM vsx_files f WHERE f.repo_id = e.repo_id AND f.folded = e.folded);

-- name: VsxPagesExtensions :many
-- The extensions whose versions the pages wrote.
SELECT DISTINCT folded FROM vsx_versions WHERE repo_id = sqlc.arg(repo_id)::bigint AND page = ANY (sqlc.arg(pages)::text[]);

-- name: VsxListedVersion :one
-- One version and platform of an extension. No row: none is listed or held.
SELECT version, platform, sort_key, COALESCE((extract(epoch FROM published_at) * 1000000)::bigint, 0)::bigint AS published_at_us,
       (extract(epoch FROM seen_at) * 1000000)::bigint AS seen_at_us, pre_release, engine, dependencies, pack, web, signature_listed,
       sha256_listed, key_id, page
  FROM vsx_versions
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND folded = sqlc.arg(folded)::text AND version = sqlc.arg(version)::text
   AND platform = sqlc.arg(platform)::text;

-- name: VsxPutFile :exec
-- A stored .vsix with its signature's check, in the transaction that commits its item.
INSERT INTO vsx_files (item_id, repo_id, folded, version, platform, signature, key_id)
VALUES (sqlc.arg(item_id)::bigint, sqlc.arg(repo_id)::bigint, sqlc.arg(folded)::text, sqlc.arg(version)::text, sqlc.arg(platform)::text,
        sqlc.arg(signature)::text, sqlc.arg(key_id)::text)
ON CONFLICT (item_id) DO UPDATE
   SET folded = EXCLUDED.folded, version = EXCLUDED.version, platform = EXCLUDED.platform, signature = EXCLUDED.signature,
       key_id = EXCLUDED.key_id;

-- name: VsxStoredDocument :one
-- The upstream's document a remote stores at path: the blob of the stored metadata entry and its size. No row: none is stored.
SELECT e.blob_sha256, b.size
  FROM remote_cache_entries e
  JOIN blobs b ON b.sha256 = e.blob_sha256
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.path = sqlc.arg(path)::text AND e.variant = '' AND e.kind = 'metadata';

-- name: VsxExtensionsOf :many
-- The extensions of the folded IDs given.
SELECT folded, namespace, name, display_name, facts
  FROM vsx_extensions
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND folded = ANY (sqlc.arg(folded)::text[]);

-- name: VsxVersionsOf :many
-- Every version and platform of the extensions of the folded IDs given.
SELECT folded, version, platform, sort_key, COALESCE((extract(epoch FROM published_at) * 1000000)::bigint, 0)::bigint AS published_at_us,
       (extract(epoch FROM seen_at) * 1000000)::bigint AS seen_at_us, pre_release, engine, dependencies, pack, web, signature_listed,
       sha256_listed, key_id, page
  FROM vsx_versions
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND folded = ANY (sqlc.arg(folded)::text[]);

-- name: VsxFolded :many
-- The folded ID of every extension of a repository.
SELECT folded FROM vsx_extensions WHERE repo_id = sqlc.arg(repo_id)::bigint;

-- name: VsxMapped :many
-- Those of the stored paths given whose upstream address a document recorded in the URL map (repositories-and-proxy.md R-REPO-043).
SELECT path FROM remote_url_map WHERE repo_id = sqlc.arg(repo_id)::bigint AND path = ANY (sqlc.arg(paths)::text[]);
