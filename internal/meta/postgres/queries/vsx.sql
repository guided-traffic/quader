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
INSERT INTO vsx_files (item_id, repo_id, folded, version, platform, signature, key_id, contents, assets)
VALUES (sqlc.arg(item_id)::bigint, sqlc.arg(repo_id)::bigint, sqlc.arg(folded)::text, sqlc.arg(version)::text, sqlc.arg(platform)::text,
        sqlc.arg(signature)::text, sqlc.arg(key_id)::text, sqlc.arg(contents)::jsonb, sqlc.arg(assets)::text[])
ON CONFLICT (item_id) DO UPDATE
   SET folded = EXCLUDED.folded, version = EXCLUDED.version, platform = EXCLUDED.platform, signature = EXCLUDED.signature,
       key_id = EXCLUDED.key_id, contents = EXCLUDED.contents, assets = EXCLUDED.assets;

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
-- Every version and platform of the extensions of the folded IDs given that a page lists or whose .vsix the repository holds live, with
-- the documents that .vsix holds: a version whose .vsix lies in the trash is none (R-VSX-029).
SELECT v.folded, v.version, v.platform, v.sort_key,
       COALESCE((extract(epoch FROM v.published_at) * 1000000)::bigint, 0)::bigint AS published_at_us,
       (extract(epoch FROM v.seen_at) * 1000000)::bigint AS seen_at_us, v.pre_release, v.engine, v.dependencies, v.pack, v.web,
       v.signature_listed, v.sha256_listed, v.key_id, v.page, COALESCE(held.assets, '{}')::text[] AS assets
  FROM vsx_versions v
  LEFT JOIN LATERAL (SELECT f.assets
                       FROM vsx_files f JOIN items i ON i.id = f.item_id AND i.trashed_at IS NULL
                      WHERE f.repo_id = v.repo_id AND f.folded = v.folded AND f.version = v.version AND f.platform = v.platform
                      LIMIT 1) held ON true
 WHERE v.repo_id = sqlc.arg(repo_id)::bigint AND v.folded = ANY (sqlc.arg(folded)::text[]) AND (v.page <> '' OR held.assets IS NOT NULL);

-- name: VsxFolded :many
-- The folded ID of every extension of a repository.
SELECT folded FROM vsx_extensions WHERE repo_id = sqlc.arg(repo_id)::bigint;

-- name: VsxMapped :many
-- Those of the stored paths given whose upstream address a document recorded in the URL map (repositories-and-proxy.md R-REPO-043), one
-- that was asked at the address the repository has now (Q-REPO-206370).
SELECT m.path
  FROM remote_url_map m
  JOIN repositories r ON r.id = m.repo_id AND m.remote_url = r.config #>> '{remote,url}'
 WHERE m.repo_id = sqlc.arg(repo_id)::bigint AND m.path = ANY (sqlc.arg(paths)::text[]);

-- name: VsxHeldFile :many
-- The stored .vsix of a version and platform, live or in the trash, with its digest (the once-rule, Q-VSX-26). No row: none is stored.
SELECT i.blob_sha256, (i.trashed_at IS NOT NULL)::boolean AS trashed
  FROM vsx_files f
  JOIN items i ON i.id = f.item_id
 WHERE f.repo_id = sqlc.arg(repo_id)::bigint AND f.folded = sqlc.arg(folded)::text AND f.version = sqlc.arg(version)::text
   AND f.platform = sqlc.arg(platform)::text
 ORDER BY (i.trashed_at IS NULL) DESC, i.id DESC;

-- name: VsxFileByItem :many
-- What the live .vsix of an item says of itself, for a copy of it (R-VSX-029).
SELECT f.folded, f.version, f.platform, f.contents, f.assets, i.blob_sha256
  FROM vsx_files f
  JOIN items i ON i.id = f.item_id AND i.trashed_at IS NULL
 WHERE f.repo_id = sqlc.arg(repo_id)::bigint AND f.item_id = sqlc.arg(item_id)::bigint;

-- name: VsxVersionCounts :one
-- How many .vsix files of a version, one per platform, are live and how many lie in the trash.
SELECT count(*) FILTER (WHERE i.trashed_at IS NULL)::bigint AS live, count(*) FILTER (WHERE i.trashed_at IS NOT NULL)::bigint AS trashed
  FROM vsx_files f
  JOIN items i ON i.id = f.item_id
 WHERE f.repo_id = sqlc.arg(repo_id)::bigint AND f.folded = sqlc.arg(folded)::text AND f.version = sqlc.arg(version)::text;

-- name: VsxLiveFiles :many
-- The live .vsix files of an extension: the version, the platform and the path of each (R-VSX-029).
SELECT f.version, f.platform, i.path
  FROM vsx_files f
  JOIN items i ON i.id = f.item_id AND i.trashed_at IS NULL
 WHERE f.repo_id = sqlc.arg(repo_id)::bigint AND f.folded = sqlc.arg(folded)::text
 ORDER BY f.version, f.platform;

-- name: VsxDropUnheld :exec
-- The versions of an extension that no page lists and of which no .vsix is stored, live or in the trash: gone with their file.
DELETE FROM vsx_versions v
 WHERE v.repo_id = sqlc.arg(repo_id)::bigint AND v.folded = sqlc.arg(folded)::text AND v.page = ''
   AND NOT EXISTS (SELECT 1 FROM vsx_files f
                    WHERE f.repo_id = v.repo_id AND f.folded = v.folded AND f.version = v.version AND f.platform = v.platform);

-- name: VsxNewestContents :many
-- What the newest live .vsix of an extension says: of the highest version, the universal platform before the others.
SELECT f.contents
  FROM vsx_files f
  JOIN items i ON i.id = f.item_id AND i.trashed_at IS NULL
  JOIN vsx_versions v ON v.repo_id = f.repo_id AND v.folded = f.folded AND v.version = f.version AND v.platform = f.platform
 WHERE f.repo_id = sqlc.arg(repo_id)::bigint AND f.folded = sqlc.arg(folded)::text
 ORDER BY v.sort_key DESC, (f.platform = 'universal') DESC, f.platform
 LIMIT 1;

-- name: VsxSearch :many
-- The extensions of a repository with a live .vsix (of the platform given, any for '') that a search finds (R-VSX-030): the text in the
-- ID, the display name, the description or a tag, the category and the tag as a whole, each in any case; '' asks for none of them. The
-- patterns are textfold.Pattern's. The caller orders them.
SELECT e.folded, e.display_name, (extract(epoch FROM max(v.published_at)) * 1000000)::bigint AS published_at_us
  FROM vsx_extensions e
  JOIN vsx_files f ON f.repo_id = e.repo_id AND f.folded = e.folded
  JOIN items i ON i.id = f.item_id AND i.trashed_at IS NULL
  JOIN vsx_versions v ON v.repo_id = f.repo_id AND v.folded = f.folded AND v.version = f.version AND v.platform = f.platform
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint
   AND (sqlc.arg(platform)::text = '' OR f.platform = sqlc.arg(platform)::text)
   AND (sqlc.arg(text)::text = '' OR e.folded ~ sqlc.arg(text)::text OR e.display_name ~ sqlc.arg(text)::text
        OR COALESCE(e.facts ->> 'description', '') ~ sqlc.arg(text)::text
        OR EXISTS (SELECT 1 FROM jsonb_array_elements_text(COALESCE(e.facts -> 'tags', '[]')) t (word) WHERE t.word ~ sqlc.arg(text)::text))
   AND (sqlc.arg(category)::text = ''
        OR EXISTS (SELECT 1 FROM jsonb_array_elements_text(COALESCE(e.facts -> 'categories', '[]')) c (word)
                    WHERE c.word ~ ('^(' || sqlc.arg(category)::text || ')$')))
   AND (sqlc.arg(tag)::text = ''
        OR EXISTS (SELECT 1 FROM jsonb_array_elements_text(COALESCE(e.facts -> 'tags', '[]')) t (word)
                    WHERE t.word ~ ('^(' || sqlc.arg(tag)::text || ')$')))
 GROUP BY e.folded, e.display_name;

-- name: VsxMalicious :many
-- The extensions of a repository whose every live version carries an open finding of a malicious package (R-VSX-023).
SELECT p.name
  FROM packages p
  JOIN package_versions pv ON pv.package_id = p.id AND pv.trashed_at IS NULL
 WHERE p.repo_id = sqlc.arg(repo_id)::bigint
 GROUP BY p.id, p.name
HAVING bool_and(EXISTS (SELECT 1 FROM vuln_finding vf
                         WHERE vf.version_id = pv.id AND vf.kind = 'malicious' AND vf.status IN ('needs_triage', 'confirmed', 'blocked')))
 ORDER BY p.name;
