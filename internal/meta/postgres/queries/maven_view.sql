-- The Maven side of the package view and of what a version declares (internal/formatdata/maven/facts.go; formats/maven.md R-MVN-021,
-- R-MVN-023): what the screens read of a version, its search, and the attributes the task describe reads the runtime and the
-- dependencies from again. A version's attributes are the facts of its POM and its main JAR (rows.Facts); maven_files holds its files.

-- name: MavenVersionAttributes :many
-- The attributes of the given versions, the facts of their POM and their main JAR.
SELECT pv.id, COALESCE(pv.attributes, '{}'::jsonb)::text AS attributes
  FROM package_versions pv
 WHERE pv.id = ANY(sqlc.arg(ids)::bigint[]);

-- name: MavenViewFiles :many
-- Of the given versions (by id and the coordinates of their folder), per classifier and extension the live file of the newest build
-- that holds one, with the size of the item at its path (0 while none holds it), by the index maven_files_version.
SELECT DISTINCT ON (pv.id, f.classifier, f.extension)
       pv.id, f.path, f.build_number, f.build_time, f.classifier, f.extension, COALESCE(i.size, 0)::bigint AS size
  FROM (SELECT unnest(sqlc.arg(ids)::bigint[]) AS id, unnest(sqlc.arg(group_ids)::text[]) AS group_id,
               unnest(sqlc.arg(artifact_ids)::text[]) AS artifact_id, unnest(sqlc.arg(versions)::text[]) AS version) v
  JOIN package_versions pv ON pv.id = v.id AND pv.version = v.version COLLATE "C"
  JOIN packages p ON p.id = pv.package_id
  JOIN maven_files f ON f.repo_id = p.repo_id AND f.group_id = v.group_id COLLATE "C" AND f.artifact_id = v.artifact_id COLLATE "C"
                    AND f.version = v.version COLLATE "C" AND f.removed_at IS NULL
  LEFT JOIN items i ON i.repo_id = f.repo_id AND i.path = f.path AND i.trashed_at IS NULL
 ORDER BY pv.id, f.classifier, f.extension, f.build_number DESC, f.build_time DESC;

-- name: MavenViewFind :many
-- Versions of the given Maven repositories (qualified names, <project>/<key>) whose POM's description contains the text in any case
-- (text is textfold.Pattern of it, Q-HA-511). At most max_rows rows; the caller asks for one more than it accepts and intersects the ids
-- with what the subject may read.
SELECT pv.id
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
  JOIN repositories r ON r.id = p.repo_id
  JOIN project rp ON rp.id = r.project_id
 WHERE pv.trashed_at IS NULL AND r.format = 'maven'
   AND (rp.key || '/' || r.key) = ANY(sqlc.arg(repos)::text[])
   AND COALESCE(pv.attributes ->> 'description', '') ~ sqlc.arg(text)::text
 ORDER BY pv.id
 LIMIT sqlc.arg(max_rows)::int;
