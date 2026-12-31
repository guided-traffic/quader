-- Queries of the repository model (R-REPO-001 to R-REPO-013). The repository
-- package is a domain package and imports no driver, so parameters are plain Go
-- types: a principal id travels as text and is cast to uuid here, and a document
-- as text cast to jsonb. Rows come back as the generated Repository model; the
-- package reads its pgtype fields through their methods and never imports the
-- driver. Statements that return at most one row are :many, so the caller never
-- meets the driver's no-rows error.

-- name: ListRepositories :many
-- Every repository of the installation, by project key and key in byte order (both
-- columns are COLLATE "C", 00165): the list's cursor is the last (project, key) of a
-- page compared in Go, byte by byte (R-REPO-012).
SELECT r.*
  FROM repositories r
  JOIN project p ON p.id = r.project_id
 ORDER BY p.key, r.key;

-- name: ListProjectRepositories :many
-- The repositories of one project by key in byte order (Q-REPO-212).
SELECT r.*
  FROM repositories r
  JOIN project p ON p.id = r.project_id
 WHERE p.key = sqlc.arg(project)::text
 ORDER BY r.key;

-- name: GetRepositoryByName :many
-- A repository is named by its project key and its key (Q-REPO-212).
SELECT r.*
  FROM repositories r
  JOIN project p ON p.id = r.project_id
 WHERE p.key = sqlc.arg(project)::text AND r.key = sqlc.arg(key)::text;

-- name: RepositoryLockKeys :many
-- What a save or a delete of a repository chooses its locks by, read without one: the id is the key of the settings' lock
-- (cluster.LockSettings). A repository keeps its id, class and format as long as its row lives.
SELECT r.id, r.class, r.format
  FROM repositories r
  JOIN project p ON p.id = r.project_id
 WHERE p.key = sqlc.arg(project)::text AND r.key = sqlc.arg(key)::text;

-- name: LockRepositoryForSave :many
-- The row of a repository a transaction writes, after the exclusive lock of its settings (cluster.LockSettings), which orders the write
-- with the first publishes and the fills that decided by the settings (Q-ARCH-97070). FOR NO KEY UPDATE serialises the writers of the
-- row and does not wait for the transactions that store a row naming the repository, which hold it FOR KEY SHARE. A caller takes it
-- through lockRow, which words a wait that ran out.
SELECT r.*
  FROM repositories r
  JOIN project p ON p.id = r.project_id
 WHERE p.key = sqlc.arg(project)::text AND r.key = sqlc.arg(key)::text
   FOR NO KEY UPDATE OF r;

-- name: LockRepositoryByName :many
-- The row of a repository FOR UPDATE, which also waits for every open transaction that stores a row naming the repository: for a delete
-- that removes the row in its own transaction, and for the update of a repository whose writes read a setting in their own transaction, in
-- the body or in a pre-commit step, and hold the row FOR KEY SHARE on it (catalog.Facts.WritesHoldSettings). A caller takes it through
-- lockRow.
SELECT r.*
  FROM repositories r
  JOIN project p ON p.id = r.project_id
 WHERE p.key = sqlc.arg(project)::text AND r.key = sqlc.arg(key)::text
   FOR UPDATE OF r;

-- name: LockRepositoriesForWrite :many
-- The rows of the repositories of a project that one transaction writes several of (a bulk operation of the project upstream, the
-- reconcile, a batch of updates or deletes), in id order before the first write and after the exclusive locks of their settings, which a first publish's pre-commit
-- step shares in id order too (Q-ARCH-1118, Q-ARCH-97070). FOR NO KEY UPDATE as LockRepositoryForSave. The caller holds
-- the project FOR SHARE first, as every update does (lockForUpdate). Each write locks its row again, which it then holds already.
SELECT r.id
  FROM repositories r
  JOIN project p ON p.id = r.project_id
 WHERE p.key = sqlc.arg(project)::text AND r.key = ANY(sqlc.arg(keys)::text[])
 ORDER BY r.id
   FOR NO KEY UPDATE OF r;

-- name: GetRepositoryByID :many
SELECT *
  FROM repositories
 WHERE id = sqlc.arg(id)::bigint;

-- name: RepositoryKeyShare :many
-- The repository's row FOR KEY SHARE, by its id, for a write that is about to lock a row the removal of the repository takes after
-- the row itself (a name's ownership row, Q-AUTHZ-33690): the removal waits for the write. No row: the repository has gone.
SELECT id FROM repositories WHERE id = sqlc.arg(id)::bigint FOR KEY SHARE;

-- name: InsertRepository :many
-- A key that is taken in the project (also by a repository being deleted) conflicts
-- on the unique constraint repositories_project_key; ON CONFLICT DO NOTHING returns
-- no row and the caller answers already_exists. The project is required
-- (Q-AUTHZ-206): the repository is created in it, in this statement.
INSERT INTO repositories (key, format, class, config, project_id, visibility_artifacts, visibility_wiki, created_by, updated_by)
VALUES (sqlc.arg(key)::text, sqlc.arg(format)::text, sqlc.arg(class)::text, sqlc.arg(config)::text::jsonb,
        sqlc.arg(project_id)::text::uuid, sqlc.arg(visibility_artifacts)::text, sqlc.arg(visibility_wiki)::text,
        NULLIF(sqlc.arg(actor)::text, '')::uuid, NULLIF(sqlc.arg(actor)::text, '')::uuid)
ON CONFLICT (project_id, key) DO NOTHING
RETURNING *;

-- name: UpdateRepositoryConfig :many
-- The write of R-REPO-011. The caller holds the row lock and has compared the
-- version already; the version in the WHERE clause is the second guard. serves says
-- that the change can alter what the repository serves (repository.changesServing).
UPDATE repositories
   SET config = sqlc.arg(config)::text::jsonb,
       visibility_artifacts = sqlc.arg(visibility_artifacts)::text,
       visibility_wiki = sqlc.arg(visibility_wiki)::text,
       config_version = config_version + 1,
       serving_version = serving_version + CASE WHEN sqlc.arg(serves)::boolean THEN 1 ELSE 0 END,
       updated_at = now(),
       updated_by = NULLIF(sqlc.arg(actor)::text, '')::uuid
 WHERE id = sqlc.arg(id)::bigint AND config_version = sqlc.arg(version)::bigint AND lifecycle = 'active'
RETURNING *;

-- name: MarkRepositoryDeleting :many
-- The first transaction of R-REPO-013. The version moves on, because a client
-- holding the old ETag must not write over a repository being deleted.
UPDATE repositories
   SET lifecycle = 'deleting',
       config_version = config_version + 1,
       serving_version = serving_version + 1,
       updated_at = now(),
       updated_by = NULLIF(sqlc.arg(actor)::text, '')::uuid
 WHERE id = sqlc.arg(id)::bigint AND lifecycle = 'active'
RETURNING *;

-- name: CountRepositoryItems :one
-- trash: the deletion of a repository counts and removes its trashed items too (R-REPO-013).
SELECT count(*)::bigint FROM items WHERE repo_id = sqlc.arg(id)::bigint;

-- name: DeleteRepositoryItemsBatch :execrows
-- One batch of the deletion job (R-REPO-013). Items go permanently, bypassing
-- trash: the trashed items go as well.
-- the trash can; the statement trigger of 00002 queues their blobs for garbage
-- collection. Rows that other tables reference by item (properties, statistics)
-- cascade.
DELETE FROM items
 WHERE id IN (SELECT i.id FROM items i WHERE i.repo_id = sqlc.arg(id)::bigint ORDER BY i.id LIMIT sqlc.arg(batch)::int);

-- name: DeleteRepositoryRow :execrows
-- The last transaction of R-REPO-013: the key becomes free.
DELETE FROM repositories WHERE id = sqlc.arg(id)::bigint AND lifecycle = 'deleting';

-- name: SetRepositoryTerms :exec
-- The latest confirmation of the terms of the provider of a remote's upstream (R-REPO-062, Q-REPO-121420): it replaces the one before.
-- confirmed_by is empty for an actor that is no principal.
INSERT INTO repository_terms (repo_id, preset, version, url, confirmed_by)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(preset)::text, sqlc.arg(version)::text, sqlc.arg(url)::text,
        NULLIF(sqlc.arg(confirmed_by)::text, '')::uuid)
ON CONFLICT (repo_id) DO UPDATE
   SET preset = EXCLUDED.preset, version = EXCLUDED.version, url = EXCLUDED.url,
       confirmed_at = EXCLUDED.confirmed_at, confirmed_by = EXCLUDED.confirmed_by;

-- name: RepositoryTermsOf :many
-- The latest confirmation of a remote's terms, none for a repository without one; the kind and the name of who gave it are empty when
-- the account is gone.
SELECT t.preset, t.version, t.url, (extract(epoch FROM t.confirmed_at) * 1000000)::bigint AS confirmed_us,
       COALESCE(p.kind, '')::text AS by_kind, COALESCE(p.name, '')::text AS by_name
  FROM repository_terms t
  LEFT JOIN principal p ON p.id = t.confirmed_by
 WHERE t.repo_id = sqlc.arg(repo_id)::bigint;

-- name: AllowRemoteCheckFills :exec
-- The shadowing check of a change that enables these remotes may have their upstream read for keep_secs from now, in the version each is
-- stored in (R-REPO-048, Q-REPO-142090). A row that was changed or enabled since it was read, or is being deleted, gets none. The records
-- that have ended go with it.
WITH ended AS (
    DELETE FROM remote_check_fills
     WHERE repo_id IN (SELECT f.repo_id FROM remote_check_fills f
                        WHERE f.expires_at <= now() AND f.repo_id <> ALL (sqlc.arg(ids)::bigint[])
                          FOR UPDATE SKIP LOCKED)
)
INSERT INTO remote_check_fills (repo_id, config_version, expires_at)
SELECT r.id, r.config_version, now() + make_interval(secs => sqlc.arg(keep_secs)::float8)
  FROM repositories r
  JOIN (SELECT unnest(sqlc.arg(ids)::bigint[]) AS id, unnest(sqlc.arg(versions)::bigint[]) AS version) w
    ON w.id = r.id AND w.version = r.config_version
 WHERE r.lifecycle = 'active'
 ORDER BY r.id
   FOR KEY SHARE OF r
ON CONFLICT (repo_id) DO UPDATE SET config_version = EXCLUDED.config_version, expires_at = EXCLUDED.expires_at;

-- name: RemoteCheckFill :many
-- The configuration version for which the fill of the shadowing check may read a disabled remote, none when no record holds now.
SELECT config_version FROM remote_check_fills WHERE repo_id = sqlc.arg(repo_id)::bigint AND expires_at > now();

-- name: RepositoryProjectKeys :many
-- Every project's id and key: the readers resolve project_id of the rows they hold
-- to the key (Q-REPO-212).
SELECT id::text AS id, key FROM project;

-- name: RepositoryProjectShare :many
-- The project a repository is created in or moved into, locked FOR SHARE: a concurrent
-- delete of the project (FOR UPDATE, which counts the repositories under that lock)
-- waits for this transaction, so the new repository is counted or the project is gone.
SELECT id::text AS id, key, visibility FROM project WHERE key = sqlc.arg(key)::text FOR SHARE;

-- name: CountProjectRepositories :one
-- The active repositories of a project, for its bound (Q-REPO-121430); one being deleted is not counted, so its place is free at once.
SELECT count(*)::bigint FROM repositories WHERE project_id = sqlc.arg(project_id)::text::uuid AND lifecycle = 'active';

-- name: RepositoryProjectLevel :many
-- The project a new repository's defaults are read for (R-REPO-063): its id, key and level, without a lock, because the read
-- writes nothing.
SELECT id::text AS id, key, visibility FROM project WHERE key = sqlc.arg(key)::text;

-- name: TakenRepositoryKeys :many
-- The keys among the candidates that a repository of the project holds, a repository being deleted included: the key stays
-- taken until its deletion job completes (R-REPO-013), so it is no suggestion (R-REPO-063).
SELECT r.key
  FROM repositories r
  JOIN project p ON p.id = r.project_id
 WHERE p.key = sqlc.arg(project)::text AND r.key = ANY(sqlc.arg(keys)::text[]);

-- name: RepositoriesOfProjectByKeys :many
-- The class, format and lifecycle of the repositories of a project that a format setting names by key (npm.externalDependencies,
-- R-NPM-034), without a lock: the setting is read again against the repositories when a document is served (Q-NPM-112).
SELECT r.key, r.class, r.format, r.lifecycle
  FROM repositories r
  JOIN project p ON p.id = r.project_id
 WHERE p.key = sqlc.arg(project)::text AND r.key = ANY(sqlc.arg(keys)::text[]);

-- name: RepositoryLogicalBytes :many
-- The gross size of the listed repositories (R-REPO-012, R-STOR-049): repository_usage.logical_bytes, the folded sum of their
-- untrashed files, each in full however often the blob store keeps its content (R-STOR-003), plus the deltas the fold has not taken
-- yet, so that the column Size and a quota's admission read one number (R-STOR-029). Read by the primary key and one index probe of
-- the deltas for the repositories of one page of the list; no item is read. A repository without a row holds no file yet.
SELECT r.id::bigint AS repo_id,
       (COALESCE(u.logical_bytes, 0)
      + COALESCE((SELECT sum(d.logical_bytes) FROM storage_usage_deltas d WHERE d.repo_id = r.id), 0))::bigint AS logical_bytes
  FROM unnest(sqlc.arg(ids)::bigint[]) AS r(id)
  LEFT JOIN repository_usage u ON u.repo_id = r.id;
