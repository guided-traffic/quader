-- The statements of the pub format's remote repositories (internal/formatdata/pub; formats/pub.md R-PUB-014 to R-PUB-016): the upstream's
-- listing a remote stores, which an archive's fill reads its version's time and retraction from, and what a listing says of the package
-- and the versions the remote holds, mirrored into their rows. The rows themselves are pub.sql's, written by the fill as a publish writes
-- them.

-- name: PubRemoteListing :one
-- The upstream's listing a remote stores at path (R-PUB-015): the blob of the stored metadata entry and its size. No row: none is stored.
SELECT e.blob_sha256, b.size
  FROM remote_cache_entries e
  JOIN blobs b ON b.sha256 = e.blob_sha256
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.path = sqlc.arg(path)::text AND e.variant = '' AND e.kind = 'metadata';

-- name: PubHoldRemoteListing :one
-- The blob of the listing a remote stores at path, its row held for the fill of an archive before the package's row is locked: a
-- fill of the document waits until the caller's transaction ended and then sees what it wrote (architecture.md Q-ARCH-150140). It joins
-- nothing: after a wait the row is read anew and a joined blob would not be.
SELECT e.blob_sha256
  FROM remote_cache_entries e
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.path = sqlc.arg(path)::text AND e.variant = '' AND e.kind = 'metadata'
   FOR SHARE OF e;

-- name: PubMirrorDiscontinued :exec
-- The upstream's discontinuation of a package a remote holds in this spelling (R-PUB-015): a row that already says it is left alone.
UPDATE pub_packages
   SET discontinued = sqlc.arg(discontinued)::boolean, replaced_by = sqlc.arg(replaced_by)::text,
       discontinued_at = CASE WHEN sqlc.arg(discontinued)::boolean THEN coalesce(discontinued_at, now()) END, changed_at = now()
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name_fold = sqlc.arg(name_fold)::text AND name = sqlc.arg(name)::text
   AND (discontinued <> sqlc.arg(discontinued)::boolean OR replaced_by <> sqlc.arg(replaced_by)::text);

-- name: PubMirrorRetracted :exec
-- The upstream's retraction of each live version of a remote's package in this spelling that its listing names (R-PUB-015): retracted
-- where the listing marks it, not where it does not; a version the listing does not name keeps its row as it is.
UPDATE pub_versions v
   SET retracted = (v.version = ANY(sqlc.arg(retracted)::text[])), retract_reason = '', changed_at = now()
  FROM pub_packages p
 WHERE p.repo_id = v.repo_id AND p.name_fold = v.name_fold AND p.name = sqlc.arg(name)::text
   AND v.repo_id = sqlc.arg(repo_id)::bigint AND v.name_fold = sqlc.arg(name_fold)::text AND v.state = 'live'
   AND v.version = ANY(sqlc.arg(listed)::text[]) AND v.retracted <> (v.version = ANY(sqlc.arg(retracted)::text[]));
