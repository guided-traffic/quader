-- name: Below :many
-- A pattern built here: LIKE $1 || '/%'.
SELECT id FROM principal p WHERE p.name LIKE sqlc.arg(project)::text || '/%';

-- name: Holding :many
SELECT id FROM principal p WHERE p.name NOT LIKE ('%' || $1 || '%');

-- name: Folded :many
SELECT id FROM principal p WHERE p.name LIKE concat(sqlc.arg(a)::text || '/', '%');

-- name: Escaped :many
SELECT id, first || ' ' || last FROM principal p WHERE p.name LIKE sqlc.arg(name_like)::text AND p.kind || '' <> '' OR p.name LIKE 'sa:%';

-- name: Prefix :many
SELECT id FROM principal p WHERE starts_with(p.name, sqlc.arg(project)::text || '/');
