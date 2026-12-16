-- The versions a remote repository holds that its upstream no longer offers (repositories-and-proxy.md R-REPO-079, Q-REPO-620): learned
-- in the transaction of a fill that stored a document, from the versions the document names, and from the upstream's 404 or 410 for a
-- document; never by a request of its own. internal/packages decides which held versions a document leaves out or names again.

-- name: UpstreamHeldVersions :many
-- The versions the repository holds of the named packages, live rows and a remote's image tags alike (package_version_listing), with
-- the time their mark was set; every held version of the repository when every_package is set (a document that names every package of
-- the upstream, a Helm chart repository's index). One row per package and version.
SELECT DISTINCT p.id AS package_id, p.name, pv.version,
       g.gone_at
  FROM packages p
  JOIN package_version_listing pv ON pv.package_id = p.id AND pv.trashed_at IS NULL
  LEFT JOIN version_upstream_gone g ON g.package_id = p.id AND g.version = pv.version
 WHERE p.repo_id = sqlc.arg(repo_id)::bigint
   AND (sqlc.arg(every_package)::boolean OR p.name = ANY(sqlc.arg(names)::text[]));

-- name: UpstreamMarkGone :execrows
-- Marks held versions as no longer offered by the upstream; a version marked before keeps the time it was first learned.
INSERT INTO version_upstream_gone (package_id, version)
SELECT unnest(sqlc.arg(package_ids)::bigint[]), unnest(sqlc.arg(versions)::text[])
ON CONFLICT (package_id, version) DO NOTHING;

-- name: UpstreamClearGone :execrows
-- Clears the mark of versions the upstream names again.
DELETE FROM version_upstream_gone g
 USING (SELECT unnest(sqlc.arg(package_ids)::bigint[]) AS package_id, unnest(sqlc.arg(versions)::text[]) AS version) x
 WHERE g.package_id = x.package_id AND g.version = x.version;
