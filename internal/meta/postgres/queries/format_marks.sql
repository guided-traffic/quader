-- The statements of the marks of versions and packages in the revocation journal (internal/formatdata/marks; ha-and-helm.md R-HA-054):
-- what the entry of a yank, a retirement, a retraction, a listing or a deprecation names, and what a replay looks up before it repeats one.

-- name: MarksRepository :many
-- The local repository of a format a journal entry names; an entry about any other repository finds nothing.
SELECT r.id, (p.key || '/' || r.key)::text AS ref
  FROM repositories r
  JOIN project p ON p.id = r.project_id
 WHERE r.id = sqlc.arg(repo_id)::bigint AND r.format = sqlc.arg(format)::text AND r.class = 'local';

-- name: MarksDigest :many
-- The SHA-256 of a live version's file: its lead file, or the lowest live one where the lead is in the trash can.
SELECT i.blob_sha256
  FROM packages p
  JOIN package_versions pv ON pv.package_id = p.id AND pv.trashed_at IS NULL
  JOIN items i ON i.version_id = pv.id AND i.trashed_at IS NULL AND i.kind = 'file'
 WHERE p.repo_id = sqlc.arg(repo_id)::bigint AND p.name = sqlc.arg(name)::text AND pv.version = sqlc.arg(version)::text
 ORDER BY (i.id = pv.lead_item_id) IS TRUE DESC, i.id
 LIMIT 1;

-- name: MarksLaterActs :many
-- The later acts the database holds on what an entry is about, the act that marks it or its undoing: the platform each was asked for, ""
-- for a whole version or a package. The act names the version as the format displays it, which can differ from the stored one.
SELECT DISTINCT COALESCE(details ->> 'platform', '')::text AS platform
  FROM audit_event
 WHERE repository = sqlc.arg(repository)::text AND occurred_at > sqlc.arg(at)::text::timestamptz
   AND action = 'package.metadata_changed' AND details ->> 'package' = sqlc.arg(package)::text
   AND COALESCE(details ->> 'version', '') = ANY(sqlc.arg(versions)::text[]) AND details ->> 'change' = ANY(sqlc.arg(changes)::text[]);

-- name: MarksVersion :many
-- The live version of a package, with its attributes.
SELECT id, display_version, attributes
  FROM package_versions
 WHERE package_id = sqlc.arg(package_id)::bigint AND version = sqlc.arg(version)::text AND trashed_at IS NULL;

-- name: MarksHasVersion :one
-- Whether a package has a live version.
SELECT EXISTS (SELECT 1 FROM package_versions WHERE package_id = sqlc.arg(package_id)::bigint AND trashed_at IS NULL)::boolean;

-- name: MarksHeldDigests :many
-- Which of the digests a live file of the version has.
SELECT DISTINCT i.blob_sha256
  FROM items i
 WHERE i.version_id = sqlc.arg(version_id)::bigint AND i.trashed_at IS NULL AND i.kind = 'file'
   AND i.blob_sha256 = ANY(sqlc.arg(digests)::bytea[]);
