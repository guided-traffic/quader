-- name: ServerInfo :one
SELECT current_setting('server_version_num')::int AS version_num,
       current_setting('server_version')::text    AS version,
       current_setting('server_encoding')::text   AS encoding,
       current_user::text                         AS role_name,
       coalesce((SELECT r.rolsuper FROM pg_catalog.pg_roles r WHERE r.rolname = current_user), false)::boolean AS is_superuser,
       current_setting('max_connections')::int    AS max_connections,
       current_setting('superuser_reserved_connections')::int AS superuser_reserved;

-- name: DatabaseLocale :one
-- The connected database's default collation and character type (R-HA-013, Q-HA-510): the provider (c libc, b builtin, i ICU),
-- LC_COLLATE, LC_CTYPE and the provider's own locale. PostgreSQL 17 renamed daticulocale to datlocale; the row's JSON form reads
-- whichever column the server has.
SELECT d.datlocprovider::text AS provider,
       d.datcollate::text     AS lc_collate,
       d.datctype::text       AS lc_ctype,
       coalesce(to_jsonb(d) ->> 'datlocale', to_jsonb(d) ->> 'daticulocale', '')::text AS provider_locale
  FROM pg_catalog.pg_database d
 WHERE d.datname = current_database();

-- name: SessionSettings :many
SELECT name::text, setting::text
  FROM pg_catalog.pg_settings
 WHERE name IN ('statement_timeout', 'lock_timeout', 'idle_in_transaction_session_timeout', 'client_connection_check_interval', 'search_path');

-- name: SchemaOwnedBy :one
SELECT pg_get_userbyid(nspowner)::text AS owner
  FROM pg_catalog.pg_namespace
 WHERE nspname = $1;

-- name: SchemaComment :one
SELECT coalesce(obj_description(to_regnamespace($1::text)::oid, 'pg_namespace'), '')::text AS comment;

-- name: TableExists :one
SELECT (to_regclass($1::text) IS NOT NULL)::boolean AS found;

-- name: GetSchemaState :one
SELECT applied, compat_floor FROM schema_state;

-- name: UpsertSchemaState :exec
INSERT INTO schema_state (id, applied, compat_floor)
VALUES (true, $1, $2)
ON CONFLICT (id) DO UPDATE SET applied = EXCLUDED.applied, compat_floor = EXCLUDED.compat_floor;

-- name: ListAppliedSteps :many
SELECT version, name, class, release, requires_app, transactional, checksum, applied_at, duration_ms
  FROM schema_migration
 ORDER BY version;

-- name: InsertAppliedStep :exec
INSERT INTO schema_migration (version, name, class, release, requires_app, transactional, checksum, duration_ms)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: LiveReplicas :many
SELECT name, version, roles, heartbeat_at
  FROM replica
 WHERE heartbeat_at > now() - make_interval(secs => $1::double precision)
 ORDER BY name;

-- name: MigrationLockHolders :many
SELECT a.application_name::text AS application_name, l.mode::text AS mode
  FROM pg_catalog.pg_locks l
  JOIN pg_catalog.pg_stat_activity a ON a.pid = l.pid
 WHERE l.locktype = 'advisory' AND l.database = (SELECT d.oid FROM pg_catalog.pg_database d WHERE d.datname = current_database())
   AND l.classid = 3 AND l.objid = 0 AND l.objsubid = 2 AND l.granted
 ORDER BY a.application_name;

-- name: InvalidIndexes :many
SELECT c.relname::text AS name
  FROM pg_catalog.pg_index i
  JOIN pg_catalog.pg_class c ON c.oid = i.indexrelid
  JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
 WHERE n.nspname = $1 AND NOT i.indisvalid;

-- name: SchemaOwnerAccessible :one
SELECT pg_catalog.pg_has_role(current_user, nspowner, 'USAGE')::boolean AS accessible
  FROM pg_catalog.pg_namespace
 WHERE nspname = $1;

-- name: WritableBookkeeping :many
-- The bookkeeping tables of the schema that the current role can change without
-- owning them (neither owner nor member of the owning role).
SELECT c.relname::text AS name
  FROM pg_catalog.pg_class c
  JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
 WHERE n.nspname = $1
   AND c.relname IN ('schema_migration', 'schema_state')
   AND NOT pg_catalog.pg_has_role(current_user, c.relowner, 'USAGE')
   AND (   pg_catalog.has_table_privilege(c.oid, 'INSERT')
        OR pg_catalog.has_table_privilege(c.oid, 'UPDATE')
        OR pg_catalog.has_table_privilege(c.oid, 'DELETE')
        OR pg_catalog.has_table_privilege(c.oid, 'TRUNCATE'))
 ORDER BY c.relname;

-- name: AuditGrantProblems :many
-- The privileges of the current role on the audit objects that R-HA-014 forbids or requires (migration 6): a surplus UPDATE,
-- DELETE or TRUNCATE on audit_event, any write on audit_policy, any privilege on a partition of audit_event; a missing SELECT or
-- INSERT on audit_event, SELECT on audit_policy, EXECUTE on audit_maintain_partitions(). Objects the current role owns or is a
-- member of the owner of (single-role mode, the migration role) are skipped. surplus is false for a missing privilege.
WITH obj AS (
    SELECT c.oid, c.relname::text AS name
      FROM pg_catalog.pg_class c
      JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
     WHERE n.nspname = sqlc.arg(schema)::text
       AND c.relname IN ('audit_event', 'audit_policy')
       AND NOT pg_catalog.pg_has_role(current_user, c.relowner, 'USAGE')
), part AS (
    SELECT c.oid, c.relname::text AS name
      FROM pg_catalog.pg_inherits i
      JOIN pg_catalog.pg_class c ON c.oid = i.inhrelid
      JOIN obj p ON p.oid = i.inhparent
     WHERE p.name = 'audit_event'
), want AS (
    SELECT w.name::text AS name, w.priv::text AS priv, w.held::boolean AS held
      FROM (VALUES ('audit_event', 'SELECT', true), ('audit_event', 'INSERT', true), ('audit_event', 'UPDATE', false),
                   ('audit_event', 'DELETE', false), ('audit_event', 'TRUNCATE', false),
                   ('audit_policy', 'SELECT', true), ('audit_policy', 'INSERT', false), ('audit_policy', 'UPDATE', false),
                   ('audit_policy', 'DELETE', false), ('audit_policy', 'TRUNCATE', false)) AS w(name, priv, held)
), fn AS (
    SELECT p.oid
      FROM pg_catalog.pg_proc p
      JOIN pg_catalog.pg_namespace n ON n.oid = p.pronamespace
     WHERE n.nspname = sqlc.arg(schema)::text AND p.proname = 'audit_maintain_partitions' AND p.pronargs = 0
       AND NOT pg_catalog.pg_has_role(current_user, p.proowner, 'USAGE')
)
SELECT o.name::text AS object, w.priv::text AS privilege, (NOT w.held)::boolean AS surplus
  FROM want w JOIN obj o ON o.name = w.name
 WHERE pg_catalog.has_table_privilege(o.oid, w.priv) <> w.held
UNION ALL
SELECT pt.name::text, x.priv::text, true
  FROM part pt
 CROSS JOIN (VALUES ('SELECT'), ('INSERT'), ('UPDATE'), ('DELETE'), ('TRUNCATE'), ('REFERENCES'), ('TRIGGER')) AS x(priv)
 WHERE pg_catalog.has_table_privilege(pt.oid, x.priv)
UNION ALL
SELECT 'audit_maintain_partitions()'::text, 'EXECUTE'::text, false
  FROM fn
 WHERE NOT pg_catalog.has_function_privilege(fn.oid, 'EXECUTE')
 ORDER BY 1, 2;

-- name: BackgroundMigrationJob :many
-- The newest job of a background data migration's kind (R-HA-022, Q-HA-114), with the first start of any of its runs: a
-- run that resumed from a checkpoint keeps the start of the migration. No row while no job of the kind exists.
SELECT j.state::text AS state, j.progress_done, j.progress_total,
       (SELECT min(f.started_at) FROM job f WHERE f.kind = j.kind)::timestamptz AS first_started_at
  FROM job j
 WHERE j.kind = sqlc.arg(kind)::text
 ORDER BY j.created_at DESC, j.id DESC
 LIMIT 1;
