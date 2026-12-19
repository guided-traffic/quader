-- The npm side of the package view (R-API-029): the statements behind
-- internal/formatdata/npm/view.go. The generic rows answer names, versions and
-- counts (package_view.sql); these answer what only the npm tables hold.

-- name: NPMViewSummaries :many
-- The description and the keywords of the manifests of the given versions, and their deprecation message (R-API-085).
SELECT nv.version_id,
       COALESCE(nv.manifest ->> 'description', '')::text AS description,
       CASE WHEN jsonb_typeof(nv.manifest -> 'keywords') = 'array' THEN (nv.manifest -> 'keywords')::text ELSE '[]' END::text AS keywords,
       COALESCE(nv.deprecated, '')::text AS deprecated
  FROM npm_versions nv
 WHERE nv.version_id = ANY(sqlc.arg(ids)::bigint[]);

-- name: NPMViewDeprecated :many
-- The versions of the given repositories (qualified names) that carry a deprecation message (R-API-085), at most max_rows; the caller
-- intersects them with what the subject may read.
SELECT nv.version_id
  FROM npm_versions nv
  JOIN package_versions pv ON pv.id = nv.version_id
  JOIN packages p ON p.id = pv.package_id
  JOIN repositories r ON r.id = p.repo_id
  JOIN project rp ON rp.id = r.project_id
 WHERE pv.trashed_at IS NULL AND COALESCE(nv.deprecated, '') <> ''
   AND (rp.key || '/' || r.key) = ANY(sqlc.arg(repos)::text[])
 ORDER BY nv.version_id
 LIMIT sqlc.arg(max_rows)::int;

-- name: NPMViewDetails :many
-- The manifest, the deprecation, the README (when asked), the facts Quader read of
-- the tarball (its file count, unpacked size and install script, R-NPM-007) and the
-- dist-tags of the package row of each given version, with the blob of its tarball. A published
-- version has a README when its text is stored; a version a remote cached when the
-- read of its tarball named one, whose text is read from the tarball (R-NPM-051). A
-- version without its row (a remote's whose describe job has not run or failed,
-- R-NPM-050) answers described false and the blob of its tarball alone, whose digest
-- names its content (api-and-ui.md Q-UI-2411, ADR-805).
SELECT pv.id AS version_id,
       (nv.version_id IS NOT NULL)::boolean AS described,
       COALESCE(nv.manifest, '{}'::jsonb)::text AS manifest,
       COALESCE(nv.deprecated, '')::text AS deprecated,
       (COALESCE(nv.readme, '') <> ''
        OR (r.class = 'remote' AND COALESCE(nv.readme_filename, '') <> ''))::boolean AS has_readme,
       CASE WHEN sqlc.arg(with_readme)::boolean THEN COALESCE(nv.readme, '') ELSE '' END::text AS readme,
       COALESCE(nv.readme_filename, '')::text AS readme_filename,
       COALESCE(nv.file_count, 0)::int AS file_count,
       COALESCE(nv.unpacked_size, 0)::bigint AS unpacked_size,
       COALESCE(nv.has_install_script, false)::boolean AS has_install_script,
       COALESCE(np.dist_tags, '{}'::jsonb)::text AS dist_tags,
       COALESCE(i.blob_sha256, ''::bytea)::bytea AS sha256,
       COALESCE(i.size, 0)::bigint AS size,
       COALESCE(d.sha256, ''::bytea)::bytea AS doc_sha256,
       COALESCE(d.size, 0)::bigint AS doc_size
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
  JOIN repositories r ON r.id = p.repo_id
  LEFT JOIN npm_versions nv ON nv.version_id = pv.id
  LEFT JOIN npm_packages np ON np.package_id = pv.package_id
  LEFT JOIN items i ON i.id = pv.lead_item_id AND i.trashed_at IS NULL
  -- A remote's version: the blob of the stored package document, whose dist-tags the screens read (R-NPM-050).
  LEFT JOIN LATERAL (SELECT e.blob_sha256 AS sha256, b.size
                       FROM remote_cache_entries e JOIN blobs b ON b.sha256 = e.blob_sha256
                      WHERE r.class = 'remote' AND e.repo_id = p.repo_id AND e.path = p.name COLLATE "C"
                        AND e.variant = 'full' AND e.kind = 'metadata') d ON true
 WHERE pv.id = ANY(sqlc.arg(ids)::bigint[]);

-- name: NPMViewFind :many
-- Versions of the given repositories (qualified names, <project>/<key>) whose description contains the text
-- in any case (text is textfold.Pattern of it, Q-HA-511) or whose keywords contain the keyword. One of text and
-- keyword is set. At most max_rows rows; the caller asks for one more than it
-- accepts. The caller intersects the ids with what the subject may read.
SELECT nv.version_id
  FROM npm_versions nv
  JOIN package_versions pv ON pv.id = nv.version_id
  JOIN packages p ON p.id = pv.package_id
  JOIN repositories r ON r.id = p.repo_id
  JOIN project rp ON rp.id = r.project_id
 WHERE pv.trashed_at IS NULL
   AND (rp.key || '/' || r.key) = ANY(sqlc.arg(repos)::text[])
   AND ((sqlc.arg(text)::text <> '' AND COALESCE(nv.manifest ->> 'description', '') ~ sqlc.arg(text)::text)
     OR (sqlc.arg(keyword)::text <> '' AND jsonb_typeof(nv.manifest -> 'keywords') = 'array'
         AND (nv.manifest -> 'keywords') @> to_jsonb(sqlc.arg(keyword)::text)))
 ORDER BY nv.version_id
 LIMIT sqlc.arg(max_rows)::int;

-- name: NPMViewWithheld :many
-- Stored versions the format does not serve: tombstoned and not trashed, which a
-- restore's replay leaves behind (R-NPM-047).
SELECT pv.id
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
  JOIN repositories r ON r.id = p.repo_id
  JOIN project rp ON rp.id = r.project_id
  JOIN npm_tombstones t ON t.repo_id = p.repo_id AND t.name = p.name AND t.version = pv.version
 WHERE pv.trashed_at IS NULL
   AND (rp.key || '/' || r.key) = ANY(sqlc.arg(repos)::text[]);

-- name: NPMViewStoredLocal :many
-- The versions a hosted repository serves of a package: live, not tombstoned, in
-- newest first, at most max_rows (the dry run of the exposure rules, R-EP-016).
SELECT pv.version::text AS version
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
 WHERE p.repo_id = sqlc.arg(repo_id)::bigint AND p.name = sqlc.arg(name)::text AND pv.trashed_at IS NULL
   AND NOT EXISTS (SELECT 1 FROM npm_tombstones t WHERE t.repo_id = p.repo_id AND t.name = p.name AND t.version = pv.version)
 ORDER BY pv.id DESC
 LIMIT sqlc.arg(max_rows)::int;

-- name: NPMViewStoredRemote :many
-- The versions a remote repository serves of a package, from the cached document,
-- newest published first (unknown times last), at most max_rows. A version the document
-- no longer lists is served while the repository holds it with its row of npm_versions,
-- as the served document lists it, unless the repository sets serveRemovedVersions false
-- (R-NPM-026, NPMRemoteHeldRemoved).
SELECT v.version::text AS version
  FROM npm_remote_versions v
  JOIN repositories r ON r.id = v.repo_id
 WHERE v.repo_id = sqlc.arg(repo_id)::bigint AND v.name = sqlc.arg(name)::text
   AND (v.listed OR COALESCE(r.config #>> '{npm,serveRemovedVersions}', 'true') = 'true' AND EXISTS (
        SELECT 1
          FROM packages p
          JOIN package_versions pv ON pv.package_id = p.id AND pv.version = v.version AND pv.trashed_at IS NULL
          JOIN npm_versions nv ON nv.version_id = pv.id
         WHERE p.repo_id = v.repo_id AND p.name = v.name))
 ORDER BY v.published_at DESC NULLS LAST, v.version DESC
 LIMIT sqlc.arg(max_rows)::int;
