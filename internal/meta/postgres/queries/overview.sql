-- The counts of GET /api/v1/system/overview (R-OPS-004, Q-OPS-175). The handler runs the six statements on one
-- connection of the request pool and keeps the result for its cache time, so a dashboard that refreshes does not count
-- again on every request. A count is linear in the rows it counts; where a predicate matches a partial index, the
-- statement says which. The cost per count is in docs/developer/http-api.md (System overview). Plain Go types only:
-- counts are cast to int or bigint.

-- name: OverviewRepositories :many
-- The repositories per class and format: the handler counts a repository of a system-only format as `system` by the catalog's fact
-- (Q-UI-1217). A repository whose deletion runs (lifecycle 'deleting') no longer counts.
SELECT class, format, count(*)::int AS repositories
  FROM repositories
 WHERE lifecycle = 'active'
 GROUP BY class, format
 ORDER BY class, format;

-- name: OverviewPrincipals :many
-- The principals of the kinds the overview names, disabled ones included: users, groups, service accounts and Bastion
-- registrations. Reads the unique index on (kind, name).
SELECT kind, count(*)::int AS principals
  FROM principal
 WHERE kind IN ('user', 'group', 'service_account', 'bastion')
 GROUP BY kind
 ORDER BY kind;

-- name: OverviewContent :one
-- Packages, live versions (trashed_at IS NULL, the predicate of the index package_versions_live), tokens neither revoked
-- nor expired (the predicate of IdentityCountActiveTokens; the partial index api_token_expiry_active) and projects.
SELECT (SELECT count(*) FROM packages)::bigint AS packages,
       (SELECT count(*) FROM package_versions WHERE trashed_at IS NULL)::bigint AS package_versions,
       (SELECT count(*) FROM api_token
         WHERE revoked_at IS NULL AND (expires_at IS NULL OR expires_at > now()))::int AS active_tokens,
       (SELECT count(*) FROM project)::int AS projects;

-- name: OverviewStorage :one
-- The live blobs and their bytes as the usage fold maintains them in the single row of storage_usage_totals (R-STOR-003;
-- never a sum over blobs), and the candidates of the garbage collection's queue.
SELECT COALESCE((SELECT t.blobs FROM storage_usage_totals t WHERE t.id = 1), 0)::bigint AS blobs,
       COALESCE((SELECT t.physical_bytes FROM storage_usage_totals t WHERE t.id = 1), 0)::bigint AS bytes,
       (SELECT count(*) FROM blob_gc_queue)::bigint AS pending_deletion;

-- name: OverviewJobs :one
-- The job queue: one scalar subquery per partial index (job_fetch for queued, job_lease for running and cancelling,
-- job_finished for the failures of the last 24 hours on PostgreSQL's clock).
SELECT (SELECT count(*) FROM job WHERE state = 'queued')::int AS queued,
       (SELECT count(*) FROM job WHERE state IN ('running', 'cancelling'))::int AS running,
       (SELECT count(*) FROM job
         WHERE state = 'failed' AND finished_at > now() - interval '24 hours')::int AS failed_last_24h;

-- name: OverviewUsage :many
-- The folded usage counters per format (R-STOR-003): the untrashed files and their gross bytes, each file in full however often the
-- blob store keeps its content. One row of repository_usage per repository, by its primary key; no item is read. A repository whose
-- deletion runs counts until its row is gone, as in a project's figure (R-STOR-049), so the projects' figures add up to this. The
-- handler counts the files of a format without package names as its artifacts (R-OPS-004).
SELECT r.format, sum(u.files)::bigint AS files, sum(u.logical_bytes)::bigint AS logical_bytes
  FROM repository_usage u
  JOIN repositories r ON r.id = u.repo_id
 GROUP BY r.format
 ORDER BY r.format;
