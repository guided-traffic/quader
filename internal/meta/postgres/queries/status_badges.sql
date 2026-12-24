-- The kept status badges (api-and-ui.md R-API-087, 00170, 00354): a request reads one row by its key; the address's first request writes
-- it, the job status-badges keeps the rows current and deletes the ones that name nothing public any more. A row is keyed by the SHA-256
-- of its subject, which each statement computes from the subject it is given (Q-API-650).

-- name: StatusBadge :many
SELECT pictures::text AS pictures
  FROM status_badge
 WHERE repository_id = sqlc.arg(repository_id)::bigint
   AND subject_sha256 = sha256(convert_to(sqlc.arg(subject)::text, 'UTF8')) AND version = sqlc.arg(version)::text;

-- name: InsertStatusBadge :exec
-- The first request's row; a row the job wrote meanwhile stays, it is the newer.
INSERT INTO status_badge (repository_id, subject, subject_sha256, version, fingerprint, pictures)
VALUES (sqlc.arg(repository_id)::bigint, sqlc.arg(subject)::text, sha256(convert_to(sqlc.arg(subject)::text, 'UTF8')),
        sqlc.arg(version)::text, sqlc.arg(fingerprint)::text, sqlc.arg(pictures)::jsonb)
ON CONFLICT (repository_id, subject_sha256, version) DO NOTHING;

-- name: StatusBadgeKeys :many
-- Every kept address with its fingerprint and its repository's name now, for the job: the addresses someone asked for, a few hundred in a
-- large installation.
SELECT b.repository_id, p.key AS project_key, r.key AS repository_key, b.subject, b.version, b.fingerprint
  FROM status_badge b
  JOIN repositories r ON r.id = b.repository_id
  JOIN project p ON p.id = r.project_id
 ORDER BY b.repository_id, b.subject, b.version;

-- name: UpdateStatusBadge :execrows
UPDATE status_badge
   SET fingerprint = sqlc.arg(fingerprint)::text, pictures = sqlc.arg(pictures)::jsonb, updated_at = now()
 WHERE repository_id = sqlc.arg(repository_id)::bigint
   AND subject_sha256 = sha256(convert_to(sqlc.arg(subject)::text, 'UTF8')) AND version = sqlc.arg(version)::text;

-- name: DeleteStatusBadge :execrows
DELETE FROM status_badge
 WHERE repository_id = sqlc.arg(repository_id)::bigint
   AND subject_sha256 = sha256(convert_to(sqlc.arg(subject)::text, 'UTF8')) AND version = sqlc.arg(version)::text;

-- name: StatusBadgesHeld :one
SELECT EXISTS (SELECT 1 FROM status_badge)::boolean AS held;
