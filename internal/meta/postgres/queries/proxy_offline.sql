-- The runtime offline switch (repositories-and-proxy.md R-REPO-031, 00265): read by every replica's copy and by the management API,
-- written by PUT /api/v1/system/proxy-offline under If-Match and by the journal's replay of a switch turned on.

-- name: ProxyOfflineSwitch :one
SELECT st.enabled, st.reason, st.revision, st.updated_at,
       COALESCE(CASE p.kind WHEN 'ci_mapping' THEN 'ci' ELSE p.kind END || ':' || p.name, '')::text AS updated_by_name
  FROM proxy_offline_switch st
  LEFT JOIN principal p ON p.id = st.updated_by
 WHERE st.singleton;

-- name: ProxyOfflineSwitchForUpdate :one
SELECT enabled, reason, revision
  FROM proxy_offline_switch
 WHERE singleton
   FOR UPDATE;

-- name: UpdateProxyOfflineSwitch :execrows
UPDATE proxy_offline_switch
   SET enabled = sqlc.arg(enabled)::boolean, reason = sqlc.arg(reason)::text, revision = revision + 1, updated_at = now(),
       updated_by = NULLIF(sqlc.arg(actor)::text, '')::uuid
 WHERE singleton AND revision = sqlc.arg(revision)::bigint;

-- name: EnableProxyOfflineSwitch :execrows
-- The replay of proxy.global_offline_changed that switched the mode on (Q-REPO-578): on again with the journaled reason, nothing else.
UPDATE proxy_offline_switch
   SET enabled = true, reason = sqlc.arg(reason)::text, revision = revision + 1, updated_at = now(), updated_by = NULL
 WHERE singleton AND NOT enabled;
