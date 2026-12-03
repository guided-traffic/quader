-- The stored grade of a package (api-and-ui.md Q-UI-373, migration 00194): the work of the job vuln-grade and its writes.

-- name: PackageGradeDue :many
-- The oldest pairs of package_grade_due, at most max_rows, with the format of the repository and whether the package row exists; a pair
-- appended twice comes back twice, and the job grades it once.
SELECT d.id, d.repo_id, d.name, COALESCE(r.format, '')::text AS format
  FROM package_grade_due d
  LEFT JOIN repositories r ON r.id = d.repo_id
 ORDER BY d.id
 LIMIT sqlc.arg(max_rows)::int;

-- name: DeletePackageGradeDue :exec
-- The pairs a run of the job graded, by id: a pair appended after the run read the table stays for the next run.
DELETE FROM package_grade_due WHERE id = ANY(sqlc.arg(ids)::bigint[]);

-- name: SetPackageGrades :exec
-- The ranks and the versions they are of, by (repository, name), the arrays side by side; a rank of 0 and a version of '' store NULL (no
-- grade). The rows are locked in id order before they change, so two writers of several packages never wait for each other in a circle,
-- and a row whose values are the same is not written.
WITH w AS (
  SELECT unnest(sqlc.arg(repo_ids)::bigint[]) AS repo_id, unnest(sqlc.arg(names)::text[]) AS name,
         unnest(sqlc.arg(ranks)::bigint[]) AS rank, unnest(sqlc.arg(versions)::text[]) AS version
), g AS (
  SELECT w.repo_id, w.name, NULLIF(w.rank, 0) AS rank, NULLIF(w.version, '') AS version FROM w
), locked AS (
  SELECT p.id, g.rank, g.version
    FROM packages p JOIN g ON g.repo_id = p.repo_id AND g.name = p.name
   WHERE p.grade_rank IS DISTINCT FROM g.rank OR p.grade_version IS DISTINCT FROM g.version
   ORDER BY p.id
     FOR UPDATE OF p
)
UPDATE packages p SET grade_rank = l.rank, grade_version = l.version
  FROM locked l
 WHERE p.id = l.id;

-- name: MarkPackageGradesDue :execrows
-- Appends every package of the formats, or of one repository when repo_id is not 0, to package_grade_due: after an advisory import, and
-- after a repository's rescan, whose evaluation can change a grade without writing a finding (a package that becomes checked).
INSERT INTO package_grade_due (repo_id, name)
SELECT p.repo_id, p.name
  FROM packages p
  JOIN repositories r ON r.id = p.repo_id
 WHERE r.format = ANY(sqlc.arg(formats)::text[])
   AND (sqlc.arg(repo_id)::bigint = 0 OR p.repo_id = sqlc.arg(repo_id)::bigint)
 ORDER BY p.id;

-- name: PackageGradeDueLeft :one
-- Whether package_grade_due holds a pair: the job wakes itself again for work appended while it ran.
SELECT EXISTS (SELECT 1 FROM package_grade_due)::boolean AS due;
