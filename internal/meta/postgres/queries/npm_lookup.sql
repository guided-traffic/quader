-- The build tool's lookup of one npm version (internal/formatdata/npm/lookup.go; formats/npm.md R-NPM-039, Q-NPM-104). It reads what
-- a repository stores and nothing an upstream would have to be asked for.

-- name: NPMVersionLookup :many
-- The version in each of the repositories that holds it live with its tarball stored: neither the version nor its tarball trashed, the
-- number not tombstoned. The digests are the stored blob's, so a local version and a version a remote cached answer alike, and a cached
-- version answers before the job of R-NPM-050 wrote its row of npm_versions. published_at is that row's (a local publish's time, the
-- upstream's time of a cached version), else the upstream's time of the stored document, else the time the version was stored;
-- published_by is the name the manifest's _npmUser carries, '' for none. One row per repository; their order is the caller's.
SELECT p.repo_id,
       i.blob_sha256 AS sha256,
       b.sha512,
       b.sha1,
       b.size,
       COALESCE(nv.published_at, rv.published_at, pv.created_at)::timestamptz AS published_at,
       COALESCE(nv.manifest #>> '{_npmUser,name}', '')::text AS published_by
  FROM packages p
  JOIN package_versions pv ON pv.package_id = p.id AND pv.version = sqlc.arg(version)::text AND pv.trashed_at IS NULL
  JOIN items i ON i.id = pv.lead_item_id AND i.trashed_at IS NULL
  JOIN blobs b ON b.sha256 = i.blob_sha256
  LEFT JOIN npm_versions nv ON nv.version_id = pv.id
  LEFT JOIN npm_remote_versions rv ON rv.repo_id = p.repo_id AND rv.name = p.name AND rv.version = pv.version
 WHERE p.repo_id = ANY (sqlc.arg(repo_ids)::bigint[]) AND p.name = sqlc.arg(name)::text
   AND NOT EXISTS (SELECT 1 FROM npm_tombstones t WHERE t.repo_id = p.repo_id AND t.name = p.name AND t.version = pv.version);
