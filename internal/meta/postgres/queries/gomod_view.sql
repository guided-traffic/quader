-- The Go side of the package view and of a version's dependencies (internal/formatdata/go/facts.go; formats/go.md R-GO-009, R-GO-019,
-- R-GO-020): what the screens read of a module version, the marks its module's newest version decides, the deprecated versions of the
-- package list's filter, and the attributes the task describe reads the dependencies from again. A version's attributes are the facts of
-- its go.mod as published (rows.Facts); gomod_versions holds its README.

-- name: GomodVersionAttributes :many
-- The attributes of the given versions, the facts of their go.mod.
SELECT pv.id, COALESCE(pv.attributes, '{}'::jsonb)::text AS attributes
  FROM package_versions pv
 WHERE pv.id = ANY(sqlc.arg(ids)::bigint[]);

-- name: GomodViewVersions :many
-- What the screens show of the given versions: the facts of the go.mod, of the module's README its file's name, whether it was cut
-- and, when asked, its text, and the version's record of a checksum database (R-GO-012): its state and the database's identity, '' while
-- there is none.
SELECT pv.id,
       COALESCE(pv.attributes, '{}'::jsonb)::text AS facts,
       COALESCE(g.readme_name, '')::text AS readme_name,
       COALESCE(g.readme_cut, false)::boolean AS readme_cut,
       (CASE WHEN sqlc.arg(with_readme)::boolean THEN COALESCE(g.readme, ''::bytea) ELSE ''::bytea END)::bytea AS readme,
       COALESCE(s.state, '')::text AS sumdb_state,
       COALESCE(s.database, '')::text AS sumdb_database
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
  LEFT JOIN gomod_versions g ON g.repo_id = p.repo_id AND g.module = p.name COLLATE "C" AND g.version = pv.version COLLATE "C"
  LEFT JOIN gomod_sumdb_records s ON s.repo_id = p.repo_id AND s.module = p.name COLLATE "C" AND s.version = pv.version COLLATE "C"
 WHERE pv.id = ANY(sqlc.arg(ids)::bigint[]);

-- name: GomodViewMarks :many
-- The retractions and the deprecation of every stored version of the modules the given versions belong to (R-GO-009): the newest of them
-- decides the marks of all.
SELECT pv.id, pv.package_id, pv.version,
       COALESCE(pv.attributes -> 'retracts', '[]'::jsonb)::text AS retracts,
       COALESCE(pv.attributes ->> 'deprecated', '')::text AS deprecated
  FROM package_versions pv
 WHERE pv.trashed_at IS NULL
   AND pv.package_id IN (SELECT a.package_id FROM package_versions a WHERE a.id = ANY(sqlc.arg(ids)::bigint[]));

-- name: GomodViewDeprecated :many
-- The stored versions of the given Go repositories (qualified names, <project>/<key>) whose own go.mod deprecates the module (R-API-085),
-- at most max_rows; the caller intersects them with what the subject may read.
SELECT pv.id
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
  JOIN repositories r ON r.id = p.repo_id
  JOIN project rp ON rp.id = r.project_id
 WHERE pv.trashed_at IS NULL AND r.format = 'go'
   AND (rp.key || '/' || r.key) = ANY(sqlc.arg(repos)::text[])
   AND COALESCE(pv.attributes ->> 'deprecated', '') <> ''
 ORDER BY pv.id
 LIMIT sqlc.arg(max_rows)::int;
