-- name: BadTypeof :many
-- A comment may say (r.config -> 'oci' ->> 'comment')::int.
SELECT COALESCE(CASE WHEN jsonb_typeof(r.config -> 'oci' -> 'typeof') = 'number'
                     THEN (r.config -> 'oci' ->> 'typeof')::int END, 0)::int AS days FROM repositories r;

-- name: BadPath :one
SELECT COALESCE((config #>> '{rpm,path}')::bigint, 0)::int AS depth FROM repositories;

-- name: BadCast :one
SELECT CAST(r.config -> 'newformat' ->> 'called' AS numeric) FROM repositories r;

-- name: BadDefault :one
SELECT COALESCE(r.config -> 'oci' ->> 'default', '7')::integer FROM repositories r;

-- name: BadNested :one
SELECT ((r.config -> 'oci' -> 'mirror') ->> 'n')::int, (r.config -> 'oci' -> 'mirror' ->> 'nested')::int FROM repositories r;

-- name: BadOther :many
-- The test is of another value than the cast.
SELECT CASE WHEN (r.config -> 'oci' ->> 'days') ~ '^[0-9]{1,4}$' THEN (r.config -> 'oci' ->> 'another')::int END FROM repositories r;

-- name: BadDigits :many
SELECT CASE WHEN (r.config -> 'oci' ->> 'digits') ~ '^[0-9]+$' THEN (r.config -> 'oci' ->> 'digits')::int END FROM repositories r;

-- name: BadWhere :many
-- A condition in WHERE is not evaluated before the cast.
SELECT (r.config -> 'oci' ->> 'where')::int FROM repositories r WHERE (r.config -> 'oci' ->> 'where') ~ '^[0-9]{1,4}$';

-- name: Good :many
SELECT COALESCE(CASE WHEN (r.config -> 'oci' ->> 'days') ~ '^[0-9]{1,4}$'
                     THEN (r.config -> 'oci' ->> 'days')::int END, 0)::int AS days,
       CASE WHEN (r.config #>> '{rpm,depth}') ~ '^[0-9]{1,4}$' THEN (r.config -> 'rpm' ->> 'depth')::int END AS depth,
       (r.config -> 'virtual' ->> 'mergedMetadataTtlSeconds')::int, (r.config -> 'storage' ->> 'quota')::numeric::bigint,
       (r.config -> 'remote' -> 'cache' ->> 'notFoundTtlSeconds')::int, (r.config -> 'npm' ->> 'latestGuard')::boolean,
       r.config -> 'oci' ->> 'days' AS text, m.config_facts -> 'image' ->> 'os', (r.args ->> 'n')::int
  FROM repositories r WHERE r.id = sqlc.arg(id)::bigint;
