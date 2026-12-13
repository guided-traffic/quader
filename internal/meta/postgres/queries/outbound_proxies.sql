-- Named outbound proxies (repositories-and-proxy.md R-REPO-037, 00260): read by every replica's snapshot and by the management API,
-- written by the store internal/outboundproxies, the remote repositories that name one read from repositories.config.

-- name: ListOutboundProxies :many
-- Every proxy with the remote repositories that name it, as qualified names.
SELECT o.name, o.proxy_url, o.username, COALESCE(o.password, '')::text AS password, COALESCE(o.password_ref::text, '')::text AS password_ref,
       o.bypass_hosts, o.default_scopes, o.revision, o.created_at, o.updated_at,
       COALESCE((SELECT array_agg(p.key || '/' || r.key ORDER BY p.key || '/' || r.key)
                   FROM repositories r
                   JOIN project p ON p.id = r.project_id
                  WHERE r.class = 'remote' AND r.config -> 'remote' -> 'outboundProxy' ->> 'mode' = 'named'
                    AND r.config -> 'remote' -> 'outboundProxy' ->> 'name' = o.name), '{}')::text[] AS repositories
  FROM outbound_proxies o
 WHERE (sqlc.arg(name)::text = '' OR o.name = sqlc.arg(name)::text)
 ORDER BY o.name COLLATE "C";

-- name: LockOutboundProxyWriters :exec
-- Orders the writers of the table, so that one default per scope holds without a constraint over the arrays. The mode conflicts
-- with itself and with row writes, not with reads or with the key-share lock a repository write takes on the proxy it names.
LOCK TABLE outbound_proxies IN SHARE ROW EXCLUSIVE MODE;

-- name: OutboundProxyForUpdate :many
SELECT name, proxy_url, username, COALESCE(password, '')::text AS password, COALESCE(password_ref::text, '')::text AS password_ref,
       bypass_hosts, default_scopes, revision
  FROM outbound_proxies
 WHERE name = sqlc.arg(name)::text
   FOR UPDATE;

-- name: OutboundProxyDefaultsOf :many
-- The proxies other than name that are the default of a scope in scopes.
SELECT name, default_scopes
  FROM outbound_proxies
 WHERE name <> sqlc.arg(name)::text AND default_scopes && sqlc.arg(scopes)::text[]
 ORDER BY name COLLATE "C";

-- name: InsertOutboundProxy :execrows
INSERT INTO outbound_proxies (name, proxy_url, username, password, password_ref, bypass_hosts, default_scopes, created_by, updated_by)
VALUES (sqlc.arg(name)::text, sqlc.arg(proxy_url)::text, sqlc.arg(username)::text, NULLIF(sqlc.arg(password)::text, ''),
        NULLIF(sqlc.arg(password_ref)::text, '')::jsonb, sqlc.arg(bypass_hosts)::text[], sqlc.arg(default_scopes)::text[],
        (SELECT pr.id FROM principal pr WHERE pr.id::text = sqlc.arg(actor)::text),
        (SELECT pr.id FROM principal pr WHERE pr.id::text = sqlc.arg(actor)::text))
ON CONFLICT (name) DO NOTHING;

-- name: UpdateOutboundProxy :execrows
-- Replaces a proxy's settings when its revision matches, and raises the revision.
UPDATE outbound_proxies
   SET proxy_url = sqlc.arg(proxy_url)::text, username = sqlc.arg(username)::text, password = NULLIF(sqlc.arg(password)::text, ''),
       password_ref = NULLIF(sqlc.arg(password_ref)::text, '')::jsonb, bypass_hosts = sqlc.arg(bypass_hosts)::text[],
       default_scopes = sqlc.arg(default_scopes)::text[], revision = revision + 1, updated_at = now(),
       updated_by = (SELECT pr.id FROM principal pr WHERE pr.id::text = sqlc.arg(actor)::text)
 WHERE name = sqlc.arg(name)::text AND revision = sqlc.arg(revision)::bigint;

-- name: DeleteOutboundProxy :execrows
DELETE FROM outbound_proxies WHERE name = sqlc.arg(name)::text AND revision = sqlc.arg(revision)::bigint;

-- name: OutboundProxyReferences :many
-- The remote repositories whose document names the proxy, as qualified names: the 409 proxy_in_use of a delete, read after the
-- delete locked the row, so a repository write that named it has committed or waits for the delete.
SELECT (p.key || '/' || r.key)::text AS repository
  FROM repositories r
  JOIN project p ON p.id = r.project_id
 WHERE r.class = 'remote' AND r.config -> 'remote' -> 'outboundProxy' ->> 'mode' = 'named'
   AND r.config -> 'remote' -> 'outboundProxy' ->> 'name' = sqlc.arg(name)::text
 ORDER BY 1;

-- name: ShareOutboundProxy :many
-- A repository write that names a proxy holds its row against a delete until it commits (FOR KEY SHARE); no row is the 422
-- unknown_reference of a name no proxy has.
SELECT name FROM outbound_proxies WHERE name = sqlc.arg(name)::text FOR KEY SHARE;

-- name: OutboundProxySealedAfter :many
-- A batch of the walk of secrets-reencrypt over outbound_proxies.password, by name.
SELECT name, password::text AS password
  FROM outbound_proxies
 WHERE password IS NOT NULL AND name COLLATE "C" > sqlc.arg(after_name)::text COLLATE "C"
 ORDER BY name COLLATE "C"
 LIMIT sqlc.arg(batch)::bigint
   FOR UPDATE;

-- name: OutboundProxyUpdateSealed :exec
UPDATE outbound_proxies SET password = sqlc.arg(sealed)::text WHERE name = sqlc.arg(name)::text;
