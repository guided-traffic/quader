-- name: ListAdvisoryLocks :many
-- The advisory locks of the two-key form held or awaited in this database, with the application_name of the session that holds or
-- awaits each (quader:<replica>:<class>, R-ARCH-019), for the lock diagnostics of R-OPS-026. classid is the category (R-ARCH-017),
-- objid the second key; objsubid 2 marks the two-key form. A lock of a prepared transaction has no session: pid 0, no name. The lock
-- of a name (lock_names, categories 7 and 8) comes with the repository's id and the name, '' when its row is not committed yet (the
-- name's first lock) or gone.
SELECT l.classid::int8 AS category,
       l.objid::int8 AS object,
       COALESCE(l.pid, 0)::int4 AS pid,
       COALESCE(l.granted, false)::bool AS granted,
       l.waitstart AS wait_start,
       COALESCE(a.application_name, '')::text AS application_name,
       COALESCE(n.repo_id::text || ':' || n.name, '')::text AS lock_name
  FROM pg_catalog.pg_locks l
  LEFT JOIN pg_catalog.pg_stat_activity a ON a.pid = l.pid
  LEFT JOIN lock_names n ON n.category = l.classid::int8 AND n.id = l.objid::int8
 WHERE l.locktype = 'advisory' AND l.objsubid = 2
   AND l.database = (SELECT d.oid FROM pg_catalog.pg_database d WHERE d.datname = current_database())
 ORDER BY l.classid, l.objid, l.granted DESC, l.waitstart NULLS FIRST, l.pid;
