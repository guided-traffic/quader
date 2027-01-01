-- The statements of the rpm index build (internal/formatdata/rpm; formats/rpm.md R-RPM-002, R-RPM-005, R-RPM-006, R-RPM-011,
-- R-RPM-012): the roots of a repository with their sequences, a build's snapshot and its record, the retirement of a root that left the
-- folder depth, the index state, the attached documents, and the change of the folder depth. The triggers of migration 00412
-- raise a root's change_seq with every change of its live rows and its documents.

-- name: RpmSettleRoots :exec
-- Runs what the transaction's changes of packages and documents left the triggers of migration 00412 to do: the roots are raised and count
-- the changes from here on, and their rows are the transaction's to its end.
SELECT rpm_roots_settle();

-- name: RpmRootSeqs :many
-- The numbers of roots after the triggers raised them in the change's transaction: what an upload answers and a client waits on.
SELECT root, change_seq, built_seq
  FROM rpm_roots
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND root = ANY(sqlc.arg(roots)::text[]);

-- name: RpmRootsAmong :many
-- The roots a repository has among the directories named: those whose metadata may name a file below them, a retired root included.
SELECT root FROM rpm_roots WHERE repo_id = sqlc.arg(repo_id)::bigint AND root = ANY(sqlc.arg(dirs)::text[]) ORDER BY root;

-- name: RpmDatabaseNow :one
SELECT (extract(epoch FROM now()) * 1000000)::bigint;

-- name: RpmIndexRepository :many
-- The repository a build is for: its names, its class and its folder depth; only an rpm repository.
SELECT r.id, p.key AS project, r.key, r.class,
       COALESCE(CASE WHEN (r.config #>> '{rpm,depth}') ~ '^[0-9]{1,4}$' THEN (r.config #>> '{rpm,depth}')::int END, 0)::int AS depth
  FROM repositories r JOIN project p ON p.id = r.project_id
 WHERE r.id = sqlc.arg(id)::bigint AND r.format = 'rpm';

-- name: RpmIndexedRepositories :many
-- The local and virtual rpm repositories, for the restore's full builds.
SELECT id FROM repositories WHERE format = 'rpm' AND class IN ('local', 'virtual') ORDER BY id;

-- name: RpmDueRoots :many
-- The roots a build reads: those with changes not yet built, those that left the folder depth (until they go), or every root of a full
-- build.
SELECT root, change_seq, built_seq, generation,
       COALESCE((extract(epoch FROM published_at) * 1000000)::bigint, 0)::bigint AS published_us,
       COALESCE((extract(epoch FROM dirty_since) * 1000000)::bigint, 0)::bigint AS dirty_us,
       COALESCE((extract(epoch FROM retired_at) * 1000000)::bigint, 0)::bigint AS retired_us
  FROM rpm_roots
 WHERE repo_id = sqlc.arg(repo_id)::bigint
   AND (sqlc.arg(every)::boolean OR change_seq > built_seq OR retired_at IS NOT NULL)
 ORDER BY root;

-- name: RpmRoot :many
-- One root's row, read again in the snapshot its build lists.
SELECT root, change_seq, built_seq, generation, state,
       COALESCE((extract(epoch FROM published_at) * 1000000)::bigint, 0)::bigint AS published_us,
       COALESCE((extract(epoch FROM dirty_since) * 1000000)::bigint, 0)::bigint AS dirty_us,
       COALESCE((extract(epoch FROM retired_at) * 1000000)::bigint, 0)::bigint AS retired_us, inputs,
       COALESCE(refused_inputs, '')::text AS refused_inputs
  FROM rpm_roots
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND root = sqlc.arg(root)::text;

-- name: RpmRootPackages :one
-- The number of live packages of the root a build lists, which the head of each list states before the first of them is read.
SELECT count(*) FROM rpm_packages WHERE repo_id = sqlc.arg(repo_id)::bigint AND root = sqlc.arg(root)::text AND state = 'live';

-- name: RpmRootFrames :many
-- The next live packages' frames of the root a build lists, by path (R-RPM-012, Q-RPM-51830): those after a path and before the end of
-- the root's paths, at most max_rows and max_bytes of frames, and always the first. The size of a frame is read without the frame, and
-- the walk of the paths ends with the page.
SELECT s.path, s.primary_xml, s.filelists_xml, s.other_xml
  FROM (SELECT p.path, p.primary_xml, p.filelists_xml, p.other_xml, row_number() OVER w AS n,
               sum(octet_length(p.primary_xml)::bigint + octet_length(p.filelists_xml) + octet_length(p.other_xml)) OVER w AS through
          FROM (SELECT path, primary_xml, filelists_xml, other_xml
                  FROM rpm_packages
                 WHERE repo_id = sqlc.arg(repo_id)::bigint AND root = sqlc.arg(root)::text AND state = 'live'
                   AND path > sqlc.arg(after)::text AND path < sqlc.arg(before)::text
                 ORDER BY path
                 LIMIT sqlc.arg(max_rows)::int) p
        WINDOW w AS (ORDER BY p.path ROWS UNBOUNDED PRECEDING)) s
 WHERE s.n = 1 OR s.through <= sqlc.arg(max_bytes)::bigint
 ORDER BY s.path;

-- name: RpmRootDocuments :many
-- The attached documents of the root a build lists (R-RPM-011).
SELECT name, body
  FROM rpm_root_files
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND root = sqlc.arg(root)::text
 ORDER BY name;

-- name: RpmRootGenerations :many
-- The published generations of a root, for the retention rule, the end of a retired root and the cut an endpoint with rules serves.
SELECT generation, files, COALESCE((extract(epoch FROM superseded_at) * 1000000)::bigint, 0)::bigint AS superseded_us
  FROM rpm_root_generations
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND root = sqlc.arg(root)::text
 ORDER BY generation;

-- name: RpmApplyBuild :execrows
-- Records a published generation while built_seq is still below the change_seq the build read and the generation is the one it started
-- from: a slower build of an older snapshot changes nothing (R-REPO-081). A full build of rows that did not change (a reindex) publishes
-- again. A root back at the folder depth is no longer retired.
UPDATE rpm_roots
   SET built_seq = sqlc.arg(read_seq)::bigint, generation = generation + 1, published_at = to_timestamp(sqlc.arg(published_unix)::bigint),
       state = 'current', reason = NULL, signed_by = sqlc.arg(signed_by)::text[], retired_at = NULL, refused_inputs = NULL,
       dirty_since = CASE WHEN change_seq > sqlc.arg(read_seq)::bigint THEN now() ELSE NULL END
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND root = sqlc.arg(root)::text AND generation = sqlc.arg(prev_generation)::bigint
   AND (built_seq < sqlc.arg(read_seq)::bigint OR (sqlc.arg(rebuild)::boolean AND built_seq = sqlc.arg(read_seq)::bigint));

-- name: RpmInsertGeneration :exec
INSERT INTO rpm_root_generations (repo_id, root, generation, built_seq, files)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(root)::text, sqlc.arg(generation)::bigint, sqlc.arg(built_seq)::bigint, sqlc.arg(files)::jsonb);

-- name: RpmSupersedeGenerations :exec
-- The generations before the one just published are superseded now: the retention's keep period runs from here.
UPDATE rpm_root_generations SET superseded_at = now()
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND root = sqlc.arg(root)::text AND generation < sqlc.arg(generation)::bigint
   AND superseded_at IS NULL;

-- name: RpmDeleteGenerations :exec
-- Drops the generations whose files the build gave up.
DELETE FROM rpm_root_generations
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND root = sqlc.arg(root)::text AND generation = ANY(sqlc.arg(generations)::bigint[]);

-- name: RpmFailRoot :exec
-- A failed build keeps the root's published generation and says why (R-REPO-081). refused_inputs, '' for none, names the inputs of a
-- virtual root's merge that the next automatic build refuses again (Q-RPM-114530): the failure is then a check of the root, too.
UPDATE rpm_roots
   SET state = 'failed', reason = left(sqlc.arg(reason)::text, 256), refused_inputs = NULLIF(sqlc.arg(refused_inputs)::text, ''),
       checked_at = CASE WHEN sqlc.arg(refused_inputs)::text = '' THEN checked_at ELSE now() END
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND root = sqlc.arg(root)::text AND built_seq < sqlc.arg(read_seq)::bigint;

-- name: RpmRetireRoot :execrows
-- Marks a root that left the folder depth (Q-RPM-46), unless a change arrived after the build read it: from now on its files stay for
-- rpm.metadata_keep, and nothing is built for it.
UPDATE rpm_roots
   SET retired_at = COALESCE(retired_at, now()), built_seq = change_seq, state = 'current', reason = NULL, dirty_since = NULL,
       refused_inputs = NULL
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND root = sqlc.arg(root)::text AND change_seq <= sqlc.arg(read_seq)::bigint;

-- name: RpmDropRoot :execrows
-- Drops a retired root whose keep period has passed, with its generations, unless a change arrived after the build read it.
DELETE FROM rpm_roots
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND root = sqlc.arg(root)::text AND change_seq <= sqlc.arg(read_seq)::bigint
   AND retired_at IS NOT NULL;

-- name: RpmRootStates :many
-- The roots of a repository at its folder depth with their state: the index state of R-API-090. A retired root is no unit any more.
SELECT root, change_seq, built_seq, generation,
       COALESCE((extract(epoch FROM published_at) * 1000000)::bigint, 0)::bigint AS published_us, state,
       COALESCE(reason, '')::text AS reason, signed_by
  FROM rpm_roots
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND retired_at IS NULL
   AND (sqlc.narg(root)::text IS NULL OR root = sqlc.narg(root)::text)
 ORDER BY root;

-- name: RpmDocument :many
-- An attached document of a root (R-RPM-011).
SELECT body, sha256, (extract(epoch FROM uploaded_at) * 1000000)::bigint AS uploaded_us
  FROM rpm_root_files
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND root = sqlc.arg(root)::text AND name = sqlc.arg(name)::text;

-- name: RpmPutDocument :one
-- Writes or replaces an attached document; created is false for a replacement. The trigger marks the root changed.
INSERT INTO rpm_root_files AS f (repo_id, root, name, body, sha256)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(root)::text, sqlc.arg(name)::text, sqlc.arg(body)::bytea, sqlc.arg(sha256)::bytea)
ON CONFLICT (repo_id, root, name) DO UPDATE SET body = EXCLUDED.body, sha256 = EXCLUDED.sha256, uploaded_at = now()
RETURNING (xmax = 0) AS created;

-- name: RpmDeleteDocument :execrows
-- Removes an attached document; the trigger marks the root changed.
DELETE FROM rpm_root_files
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND root = sqlc.arg(root)::text AND name = sqlc.arg(name)::text;

-- name: RpmDepth :one
-- The folder depth of a repository. A write that goes by it reads it in its body and again under the shared lock of the settings in its
-- commit step, a batch of the move reads it under that lock (Q-RPM-45, Q-RPM-35380).
SELECT COALESCE(CASE WHEN (config #>> '{rpm,depth}') ~ '^[0-9]{1,4}$' THEN (config #>> '{rpm,depth}')::int END, 0)::int AS depth
  FROM repositories WHERE id = sqlc.arg(id)::bigint;

-- name: RpmRerootRows :many
-- Every package row of a repository, live and in the trash, with what it counts in a root and without its frames: what a change of the
-- folder depth checks.
SELECT item_id, path, root, nevra, state, primary_bytes, filelists_bytes, other_bytes, kept_bytes,
       octet_length(primary_xml)::bigint AS primary_frame, octet_length(filelists_xml)::bigint AS filelists_frame,
       octet_length(other_xml)::bigint AS other_frame
  FROM rpm_packages
 WHERE repo_id = sqlc.arg(repo_id)::bigint
 ORDER BY path;

-- name: RpmAddRoots :exec
-- Creates the rows of the roots a change of the folder depth gives a repository, as waiting for a build; one that has a row keeps it.
INSERT INTO rpm_roots (repo_id, root)
SELECT sqlc.arg(repo_id)::bigint, unnest(sqlc.arg(roots)::text[])
ON CONFLICT (repo_id, root) DO NOTHING;

-- name: RpmHoldingRoots :many
-- The roots of a repository that hold a live package: one that is no root of the folder depth waits for the move (Q-RPM-35380).
SELECT r.root
  FROM rpm_roots r
 WHERE r.repo_id = sqlc.arg(repo_id)::bigint
   AND EXISTS (SELECT FROM rpm_packages p WHERE p.repo_id = r.repo_id AND p.root = r.root AND p.state = 'live')
 ORDER BY r.root;

-- name: RpmRowsToMove :many
-- The next live packages of a root the folder depth left, with their primary frames: one batch of the move.
SELECT item_id, path, root, kept_bytes, primary_xml
  FROM rpm_packages
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND root = sqlc.arg(root)::text AND state = 'live'
 ORDER BY nevra
 LIMIT sqlc.arg(max_rows)::bigint;

-- name: RpmTrashedToMove :many
-- The row of an item in the trash with its primary frame, which moves to its root at its restore.
SELECT item_id, path, root, kept_bytes, primary_xml
  FROM rpm_packages
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND item_id = sqlc.arg(item_id)::bigint AND state = 'trashed';

-- name: RpmDocumentCount :one
-- The attached documents of a repository: each lies at a root of the depth it was uploaded at, so a change of the depth leaves them
-- in no root.
SELECT count(*)::bigint FROM rpm_root_files WHERE repo_id = sqlc.arg(repo_id)::bigint;

-- name: RpmReroot :exec
-- Moves package rows, one batch, to their roots at the folder depth with their relocated primary frames and the sizes of those; the update's
-- trigger marks the old and the new roots changed and moves the rows' sizes from the ones to the others.
UPDATE rpm_packages p
   SET root = u.root, primary_xml = u.primary_xml, primary_bytes = u.primary_bytes, kept_bytes = u.kept_bytes
  FROM (SELECT unnest(sqlc.arg(item_ids)::bigint[]) AS item_id, unnest(sqlc.arg(roots)::text[]) AS root,
               unnest(sqlc.arg(frames)::bytea[]) AS primary_xml, unnest(sqlc.arg(primary_bytes)::bigint[]) AS primary_bytes,
               unnest(sqlc.arg(kept_bytes)::bigint[]) AS kept_bytes) u
 WHERE p.repo_id = sqlc.arg(repo_id)::bigint AND p.item_id = u.item_id;
