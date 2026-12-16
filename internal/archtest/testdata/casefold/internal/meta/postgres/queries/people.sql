-- name: Bad :many
-- A comment may say lower() and ILIKE.
SELECT id FROM principal WHERE lower(name) = sqlc.arg(text)::text OR email ILIKE '%x%' OR name ~* 'x' OR name ~ '[[:alpha:]]';

-- name: BadVector :many
SELECT id FROM nuget_version WHERE to_tsvector('simple', COALESCE(metadata ->> 'title', '')) @@ prefix_tsquery(sqlc.arg(q)::text)
   OR jsonb_to_tsvector('simple'::regconfig, tags, '["string"]') @@ prefix_tsquery(sqlc.arg(q)::text);

-- name: Good :many
SELECT id FROM packages
 WHERE name_fold = sqlc.arg(text)::text OR display_name ~ sqlc.arg(pattern)::text
    OR to_tsvector('simple'::regconfig, COALESCE(search_words, '')) @@ prefix_tsquery(sqlc.arg(q)::text)
    OR to_tsvector('simple', sqlc.arg(words)::text) @@ (SELECT prefix_tsquery(sqlc.arg(q)::text))
    OR to_tsvector('simple', COALESCE(l.search_fields ->> 'title', '')) @@ prefix_tsquery(sqlc.arg(q)::text);

-- name: BadQuestion :many
-- A comment may say ::tsquery and to_tsquery('simple', …).
SELECT id FROM npm_packages n WHERE n.search_vector @@ NULLIF(sqlc.arg(tsq)::text, '')::tsquery
    OR n.search_vector @@ CAST(sqlc.arg(tsq)::text AS tsquery) OR n.search_vector @@ to_tsquery(sqlc.arg(tsq)::text)
    OR n.search_vector @@ to_tsquery('simple', sqlc.arg(tsq)::text);
