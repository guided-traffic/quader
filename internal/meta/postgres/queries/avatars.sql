-- The statements of the pictures of users, projects and repositories (R-API-055, internal/avatar). A picture is two rows, the source and
-- the icon, so every statement says which owner and which part it means. The owner is one of three parameters; the other two are NULL
-- and match nothing. The source's row is written and locked before the icon's on every path, so two writers never wait for each other in
-- opposite orders. The blob reference triggers of the table queue a replaced or removed blob for collection (R-STOR-024).

-- name: AvatarRows :many
-- Both rows of an owner's picture, the source first; no row without a picture.
SELECT part, blob_sha256, size, coalesce(zoom, 0)::float8 AS zoom, coalesce(x, 0)::float8 AS x, coalesce(y, 0)::float8 AS y,
       coalesce(width, 0)::int AS width, coalesce(height, 0)::int AS height
  FROM avatars
 WHERE (user_id = sqlc.narg(user_id)::text::uuid OR project_id = sqlc.narg(project_id)::text::uuid OR repository_id = sqlc.narg(repository_id)::bigint)
 ORDER BY part DESC;

-- name: AvatarRowsLocked :many
-- AvatarRows with both rows locked for the change that follows, the source's first.
SELECT part, blob_sha256, size, coalesce(zoom, 0)::float8 AS zoom, coalesce(x, 0)::float8 AS x, coalesce(y, 0)::float8 AS y,
       coalesce(width, 0)::int AS width, coalesce(height, 0)::int AS height
  FROM avatars
 WHERE (user_id = sqlc.narg(user_id)::text::uuid OR project_id = sqlc.narg(project_id)::text::uuid OR repository_id = sqlc.narg(repository_id)::bigint)
 ORDER BY part DESC
   FOR UPDATE;

-- name: AvatarSourceInsert :execrows
-- 0 rows: another request gave the owner its first picture since AvatarRowsLocked found none. The insert waited for that request to
-- commit, so the next AvatarRowsLocked sees its rows. It runs, as every write of a blob's name here, in the link transaction of the
-- commit, whose guard trigger checks that the blob is live (R-STOR-005).
INSERT INTO avatars (user_id, project_id, repository_id, part, blob_sha256, size, width, height)
VALUES (sqlc.narg(user_id)::text::uuid, sqlc.narg(project_id)::text::uuid, sqlc.narg(repository_id)::bigint, 'source',
        sqlc.arg(blob_sha256)::bytea, sqlc.arg(size)::bigint, sqlc.arg(width)::int, sqlc.arg(height)::int)
ON CONFLICT DO NOTHING;

-- name: AvatarIconInsert :exec
INSERT INTO avatars (user_id, project_id, repository_id, part, blob_sha256, size, zoom, x, y)
VALUES (sqlc.narg(user_id)::text::uuid, sqlc.narg(project_id)::text::uuid, sqlc.narg(repository_id)::bigint, 'icon',
        sqlc.arg(blob_sha256)::bytea, sqlc.arg(size)::bigint, sqlc.arg(zoom)::float8, sqlc.arg(x)::float8, sqlc.arg(y)::float8);

-- name: AvatarSourceUpdate :exec
UPDATE avatars
   SET blob_sha256 = sqlc.arg(blob_sha256)::bytea, size = sqlc.arg(size)::bigint,
       width = sqlc.arg(width)::int, height = sqlc.arg(height)::int, updated_at = now()
 WHERE part = 'source'
   AND (user_id = sqlc.narg(user_id)::text::uuid OR project_id = sqlc.narg(project_id)::text::uuid OR repository_id = sqlc.narg(repository_id)::bigint);

-- name: AvatarIconUpdate :exec
UPDATE avatars
   SET blob_sha256 = sqlc.arg(blob_sha256)::bytea, size = sqlc.arg(size)::bigint,
       zoom = sqlc.arg(zoom)::float8, x = sqlc.arg(x)::float8, y = sqlc.arg(y)::float8, updated_at = now()
 WHERE part = 'icon'
   AND (user_id = sqlc.narg(user_id)::text::uuid OR project_id = sqlc.narg(project_id)::text::uuid OR repository_id = sqlc.narg(repository_id)::bigint);

-- name: AvatarDelete :exec
-- Both rows, which the caller holds locked.
DELETE FROM avatars
 WHERE (user_id = sqlc.narg(user_id)::text::uuid OR project_id = sqlc.narg(project_id)::text::uuid OR repository_id = sqlc.narg(repository_id)::bigint);

-- name: AvatarIconOfOwner :many
-- The size of the icon of a project or a repository when the digest is its present icon: a digest opens only what the caller was admitted
-- to, and never a source (R-API-055).
SELECT size FROM avatars
 WHERE part = 'icon' AND blob_sha256 = sqlc.arg(blob_sha256)::bytea
   AND (user_id = sqlc.narg(user_id)::text::uuid OR project_id = sqlc.narg(project_id)::text::uuid OR repository_id = sqlc.narg(repository_id)::bigint);

-- name: AvatarIconOfAnyUser :many
-- The size of the icon of whichever user has it. The route of a user's image names no user, so this lookup is what keeps it from serving a
-- project's or a repository's icon, a source, or any other blob of the store.
SELECT size FROM avatars WHERE user_id IS NOT NULL AND part = 'icon' AND blob_sha256 = sqlc.arg(blob_sha256)::bytea LIMIT 1;

-- name: AvatarDigests :many
-- The icons of a batch of users, by user ID.
SELECT user_id::text AS user_id, blob_sha256 FROM avatars WHERE part = 'icon' AND user_id = ANY(sqlc.arg(ids)::text[]::uuid[]);

-- name: AvatarDigestsOfRepositories :many
-- The icons of a page of repositories, by repository ID.
SELECT repository_id::bigint AS repository_id, blob_sha256 FROM avatars WHERE part = 'icon' AND repository_id = ANY(sqlc.arg(ids)::bigint[]);
