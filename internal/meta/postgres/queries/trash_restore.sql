-- The trash can's listing, restore and permanent removal (storage.md R-STOR-023, Q-STOR-747, Q-STOR-748). Every statement here reads or
-- writes trashed rows on purpose; each says so for the rule of Q-STOR-750.

-- name: ListTrashOperations :many
-- One page of the deletions of the trash can, newest first (Q-STOR-748): of one repository (repo_id 0: of every repository), whose
-- named path is the prefix or lies below it ('' for any), the one deletion an id names ('' for any, Q-UI-2091), only those the purge could
-- not remove (failed, Q-STOR-859), after the cursor (the last row's time and id). expires_at is the deletion's
-- time plus the retention in force (R-STOR-022). revised_at is the time of the revision the deletion took, in a format whose versions have
-- revisions (Q-UI-2432): of a Conan package revision where its files are one's, else of the recipe revision they lie below (formats/conan.md
-- R-CONAN-015); NULL for every other format. committed_at and commit_made_at are the time the deleted version recorded and when it was
-- made, in a format whose versions are commits (formats/huggingface.md R-HF-014, api-and-ui.md R-UI-283). A repository being deleted is left
-- out. trash: lists the trash operations.
SELECT o.id::text AS id, o.repo_id, pr.key::text AS project_key, r.key::text AS repo_key, r.class::text AS class, r.format::text AS format,
       o.path::text AS path, o.cause, o.package, o.version, o.items, o.bytes, o.trashed_at,
       COALESCE(CASE tb.kind WHEN 'ci_mapping' THEN 'ci' ELSE tb.kind END || ':' || tb.name, '')::text AS trashed_by,
       (o.trashed_at + make_interval(days => sqlc.arg(days)::integer))::timestamptz AS expires_at,
       rv.revised_at::timestamptz AS revised_at,
       COALESCE(cv.committed_at, '')::text AS committed_at, cv.made_at::timestamptz AS commit_made_at,
       o.purge_failures, o.purge_failed_at, o.purge_retry_at, o.purge_code, o.purge_error
  FROM trash_operations o
  JOIN repositories r ON r.id = o.repo_id
  JOIN project pr ON pr.id = r.project_id
  LEFT JOIN principal tb ON tb.id = o.trashed_by
  LEFT JOIN LATERAL (
       SELECT CASE WHEN count(DISTINCT c.id) = 1 THEN max(c.revised_at)
                   WHEN count(DISTINCT c.rrev) = 1 THEN max(rr.revised_at) END AS revised_at
         FROM items ti
         JOIN conan_files f ON f.item_id = ti.id
         JOIN conan_revisions c ON c.id = f.revision_id
         LEFT JOIN conan_revisions rr ON rr.repo_id = c.repo_id AND rr.name = c.name AND rr.version = c.version AND rr.rrev = c.rrev
                                      AND rr.package_id = ''
        WHERE r.format = 'conan' AND ti.trash_operation = o.id
  ) rv ON true
  LEFT JOIN LATERAL (
       SELECT v.attributes ->> 'committedAt' AS committed_at, v.created_at AS made_at
         FROM items ti
         JOIN package_versions v ON v.id = ti.version_id
        WHERE r.format = 'huggingface' AND ti.trash_operation = o.id AND v.version = o.version
        LIMIT 1
  ) cv ON true
 WHERE (sqlc.arg(repo_id)::bigint = 0 OR o.repo_id = sqlc.arg(repo_id)::bigint)
   AND (sqlc.arg(path)::text = '' OR o.path = sqlc.arg(path)::text OR starts_with(o.path, sqlc.arg(path)::text || '/'))
   AND (sqlc.arg(operation)::text = '' OR o.id = NULLIF(sqlc.arg(operation)::text, '')::uuid)
   AND (NOT sqlc.arg(failed)::boolean OR o.purge_failures > 0)
   AND r.lifecycle <> 'deleting'
   AND (NOT sqlc.arg(after)::boolean OR (o.trashed_at, o.id) < (sqlc.arg(after_at)::timestamptz, sqlc.arg(after_id)::text::uuid))
 ORDER BY o.trashed_at DESC, o.id DESC
 LIMIT sqlc.arg(row_limit)::integer;

-- name: ListTrashedItems :many
-- One page of the trash entries (R-STOR-023), newest first: one operation's (operation '' for none), or one repository's whose path is the
-- prefix or lies below it, after the cursor (the last row's id). revised_at is the time of the revision the file is of, in a format whose
-- versions have revisions (formats/conan.md R-CONAN-015); committed_at and commit_made_at as in ListTrashOperations, of the file's own
-- version; NULL or '' for every other file (api-and-ui.md R-UI-283). trash: lists the trashed rows.
SELECT i.id, o.repo_id, pr.key::text AS project_key, r.key::text AS repo_key, (i.path COLLATE "C")::text AS path, i.kind,
       COALESCE(i.size, 0)::bigint AS size, i.blob_sha256, i.trashed_at,
       COALESCE(CASE tb.kind WHEN 'ci_mapping' THEN 'ci' ELSE tb.kind END || ':' || tb.name, '')::text AS trashed_by,
       o.id::text AS operation_id, (o.trashed_at + make_interval(days => sqlc.arg(days)::integer))::timestamptz AS expires_at,
       cr.revised_at, COALESCE(cv.attributes ->> 'committedAt', '')::text AS committed_at, cv.created_at AS commit_made_at
  FROM items i
  JOIN trash_operations o ON o.id = i.trash_operation
  JOIN repositories r ON r.id = o.repo_id
  JOIN project pr ON pr.id = r.project_id
  LEFT JOIN principal tb ON tb.id = i.trashed_by
  LEFT JOIN conan_files cf ON r.format = 'conan' AND cf.item_id = i.id
  LEFT JOIN conan_revisions cr ON cr.id = cf.revision_id
  LEFT JOIN package_versions cv ON r.format = 'huggingface' AND cv.id = i.version_id
 WHERE i.trashed_at IS NOT NULL
   AND (sqlc.arg(operation)::text = '' OR i.trash_operation = NULLIF(sqlc.arg(operation)::text, '')::uuid)
   AND (sqlc.arg(repo_id)::bigint = 0 OR i.repo_id = sqlc.arg(repo_id)::bigint)
   AND (sqlc.arg(path)::text = '' OR i.path = sqlc.arg(path)::text OR starts_with(i.path, sqlc.arg(path)::text || '/'))
   AND r.lifecycle <> 'deleting'
   AND (sqlc.arg(after_id)::bigint = 0 OR i.id < sqlc.arg(after_id)::bigint)
 ORDER BY i.id DESC
 LIMIT sqlc.arg(row_limit)::integer;

-- name: TrashOperationRepos :many
-- The repositories of trash operations, for a restore or a permanent removal that names them. trash: reads the trash operations.
SELECT o.id::text AS id, o.repo_id, pr.key::text AS project_key, r.key::text AS repo_key, r.class::text AS class, r.format::text AS format
  FROM trash_operations o
  JOIN repositories r ON r.id = o.repo_id
  JOIN project pr ON pr.id = r.project_id
 WHERE o.id = ANY(sqlc.arg(ids)::text[]::uuid[]) AND r.lifecycle <> 'deleting';

-- name: TrashedSeeds :many
-- The trashed files a restore or a permanent removal names (R-STOR-023): by id, or the files of one repository at a path and below it;
-- each with its operation, which the caller widens to whole units. trash: reads the trashed rows.
SELECT i.id, i.repo_id, i.trash_operation::text AS operation, (i.path COLLATE "C")::text AS path
  FROM items i
 WHERE i.trashed_at IS NOT NULL AND i.kind = 'file' AND i.trash_operation IS NOT NULL
   AND (cardinality(sqlc.arg(ids)::bigint[]) = 0 OR i.id = ANY(sqlc.arg(ids)::bigint[]))
   AND (sqlc.arg(repo_id)::bigint = 0 OR i.repo_id = sqlc.arg(repo_id)::bigint)
   AND (sqlc.arg(path)::text = '' OR i.path = sqlc.arg(path)::text OR starts_with(i.path, sqlc.arg(path)::text || '/'))
 ORDER BY i.id
 LIMIT sqlc.arg(row_limit)::integer;

-- name: TrashedFilesOfOperations :many
-- Every trashed file of the operations: what a restore or a permanent removal cuts into units. In path order, what Quader generated
-- after what it was generated from: a restore that replaces a file clears that file's path first, whose removal takes the generated files
-- beside it along (NuGet's PDBs, Q-NUGET-262). own_version says that the file belongs to a version that is no upstream's
-- (R-REPO-048), package names that version's package, empty for a file of no version. trash: reads the trashed rows.
SELECT i.id, i.repo_id, i.trash_operation::text AS operation, (i.path COLLATE "C")::text AS path, i.blob_sha256,
       COALESCE(i.size, 0)::bigint AS size, COALESCE(i.version_id, 0)::bigint AS version_id, i.generated,
       COALESCE(NOT v.upstream, false)::boolean AS own_version, COALESCE(p.name, '')::text AS package
  FROM items i
  LEFT JOIN package_versions v ON v.id = i.version_id
  LEFT JOIN packages p ON p.id = v.package_id
 WHERE i.trash_operation = ANY(sqlc.arg(ids)::text[]::uuid[]) AND i.trashed_at IS NOT NULL AND i.kind = 'file'
 ORDER BY i.trash_operation, i.generated, i.path COLLATE "C", i.id;

-- name: RepublishedVersions :many
-- The trashed version rows among the given ones whose version holds a live row again: published again while the old one was in the
-- trash (R-STOR-023). trash: reads the trashed version rows.
SELECT v.id
  FROM package_versions v
 WHERE v.id = ANY(sqlc.arg(ids)::bigint[]) AND v.trashed_at IS NOT NULL
   AND EXISTS (SELECT 1 FROM package_versions l WHERE l.package_id = v.package_id AND l.version = v.version AND l.trashed_at IS NULL);

-- name: UntrashItems :many
-- Brings trashed files of one repository back where they were (R-STOR-023): the trash fields are cleared, the counters move their size
-- back to the live bytes (00260). The caller checked that no live item holds their paths. trash: the rows restored are trashed ones.
UPDATE items
   SET trashed_at = NULL, trashed_by = NULL, trash_operation = NULL, updated_at = now()
 WHERE id = ANY(sqlc.arg(ids)::bigint[]) AND repo_id = sqlc.arg(repo_id)::bigint AND trashed_at IS NOT NULL AND kind = 'file'
RETURNING id, (path COLLATE "C")::text AS path, blob_sha256, COALESCE(size, 0)::bigint AS size, COALESCE(version_id, 0)::bigint AS version_id;

-- name: UntrashVersions :many
-- The version rows of restored files live again where no live row of their version exists (Q-STOR-748): the row keeps its attributes,
-- a PyPI yank among them. Returns the packages whose revision the caller raises.
UPDATE package_versions v
   SET trashed_at = NULL
 WHERE v.id = ANY(sqlc.arg(ids)::bigint[]) AND v.trashed_at IS NOT NULL
   AND NOT EXISTS (SELECT 1 FROM package_versions l WHERE l.package_id = v.package_id AND l.version = v.version AND l.trashed_at IS NULL)
RETURNING v.package_id;

-- name: SubtractFromTrashOperation :exec
-- Files restored or removed out of an operation: its count and bytes shrink; the caller removes it once no item names it.
UPDATE trash_operations
   SET items = GREATEST(items - sqlc.arg(n)::bigint, 0), bytes = GREATEST(bytes - sqlc.arg(bytes)::bigint, 0)
 WHERE id = sqlc.arg(id)::text::uuid;

-- name: LivePackagesOf :many
-- The packages of a repository among the names that hold a live version, and whether one of them is the repository's own, no
-- upstream's: a restore that gives a name its first such version again runs the shadowing check (R-STOR-023, R-REPO-048).
SELECT p.name::text AS name,
       EXISTS (SELECT 1 FROM package_versions v WHERE v.package_id = p.id AND v.trashed_at IS NULL AND NOT v.upstream) AS own
  FROM packages p
 WHERE p.repo_id = sqlc.arg(repo_id)::bigint AND p.name = ANY(sqlc.arg(names)::text[])
   AND EXISTS (SELECT 1 FROM package_versions v WHERE v.package_id = p.id AND v.trashed_at IS NULL);
