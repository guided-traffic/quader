-- Statements of the vulnerability scanning that read what a Debian package is matched under (vulnerability-scanning.md R-VULN-009,
-- formats/debian.md Q-DEB-26, Q-DEB-149): an advisory of Debian names a source package in one release, a stored package file is a
-- binary package listed in suites. These statements return the raw facts; the release a suite stands for and the source package and
-- version a Source field names are derived by the caller (internal/formats/deb/advisorykey), so the rule lives in one place.

-- name: VulnDebVersionFacts :many
-- The facts of the live package files of the versions: the Source field (the file's own control data when its row of deb_binaries is
-- written, else the field of the upstream's index row of a cached file, empty for none) and the suites the file is listed in (a local
-- file's deb_coordinates, a cached file's deb_remote_coordinates).
SELECT i.version_id::bigint AS version_id,
       COALESCE(substring(b.control FROM '(?:^|\n)[Ss][Oo][Uu][Rr][Cc][Ee]:[ \t]*([^\n]*)'),
                (SELECT e.source FROM deb_remote_entries e
                  JOIN deb_remote_indexes x ON x.repo_id = e.repo_id AND x.dir = e.dir AND x.path = e.index_path AND x.generation = e.generation
                  WHERE e.repo_id = i.repo_id AND e.path = i.path::text AND e.architecture <> 'source' AND e.source <> ''
                  ORDER BY e.dir, e.index_path LIMIT 1),
                '')::text AS source,
       ARRAY(SELECT c.suite FROM deb_coordinates c WHERE c.item_id = i.id
             UNION
             SELECT rc.suite FROM deb_remote_coordinates rc WHERE rc.item_id = i.id)::text[] AS suites
  FROM items i
  LEFT JOIN deb_binaries b ON b.item_id = i.id
 WHERE i.version_id = ANY(sqlc.arg(version_ids)::bigint[])
   AND i.trashed_at IS NULL AND i.kind = 'file'
 ORDER BY i.version_id, i.id;

-- name: VulnDebHolderFacts :many
-- VulnDebVersionFacts for the versions of a report's page, named by repository, package and version (R-VULN-021): what tells a version
-- whose suites name no release of Debian.
SELECT p.repo_id::bigint AS repo_id, p.name::text AS name, pv.version::text AS version,
       ARRAY(SELECT c.suite FROM deb_coordinates c WHERE c.item_id = i.id
             UNION
             SELECT rc.suite FROM deb_remote_coordinates rc WHERE rc.item_id = i.id)::text[] AS suites
  FROM (SELECT unnest(sqlc.arg(repo_ids)::bigint[]) AS repo_id, unnest(sqlc.arg(names)::text[]) AS name,
               unnest(sqlc.arg(versions)::text[]) AS version) AS h
  JOIN packages p ON p.repo_id = h.repo_id AND p.name = h.name
  JOIN repositories r ON r.id = p.repo_id AND r.format = 'deb'
  JOIN package_versions pv ON pv.package_id = p.id AND pv.version = h.version AND pv.trashed_at IS NULL
  JOIN items i ON i.version_id = pv.id AND i.trashed_at IS NULL AND i.kind = 'file'
 ORDER BY p.repo_id, p.name, pv.version, i.id;

-- name: VulnDebStoredNames :many
-- The stored package names an advisory's source packages concern: the binary packages whose row of deb_binaries names one of them
-- (deb_binaries_source), and a package of a Debian repository that is named like one (a binary without a Source field, or a cached
-- file whose row of deb_binaries the describe job has not written yet).
SELECT b.package::text AS name FROM deb_binaries b WHERE b.source = ANY(sqlc.arg(sources)::text[])
UNION
SELECT p.name::text AS name
  FROM packages p
  JOIN repositories r ON r.id = p.repo_id AND r.format = 'deb'
 WHERE p.name = ANY(sqlc.arg(sources)::text[])
 ORDER BY 1;

-- name: VulnDebMissFacts :many
-- The upstream's index rows of a version a remote miss names (R-VULN-015): the package and its version as the file name spells it,
-- without the epoch the index carries. Each row is the version with its epoch, the Source field and the suite its index belongs to
-- (empty for an index outside dists/).
SELECT e.version::text AS version, e.source::text AS source,
       (CASE WHEN e.dir LIKE 'dists/%' THEN substr(e.dir, 7) ELSE '' END)::text AS suite
  FROM deb_remote_entries e
  JOIN deb_remote_indexes x ON x.repo_id = e.repo_id AND x.dir = e.dir AND x.path = e.index_path AND x.generation = e.generation
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.package = sqlc.arg(package)::text
   AND e.architecture <> 'source'
   AND (e.version = sqlc.arg(version)::text OR regexp_replace(e.version, '^[0-9]+:', '') = sqlc.arg(version)::text)
 ORDER BY e.dir, e.index_path;

-- name: VulnDebRepositorySuites :many
-- The suites of the Debian repositories that list a live package file (R-VULN-021, Q-VULN-346): a local repository's suites, a remote's the
-- suites of the releases it fetched, each probed through the index of its coordinates, so the cost follows the suites, not the files.
SELECT s.repo_id::bigint AS repo_id, s.suite::text AS suite
  FROM deb_suites s
 WHERE s.repo_id = ANY(sqlc.arg(repo_ids)::bigint[])
   AND EXISTS (SELECT 1 FROM deb_coordinates c JOIN items i ON i.id = c.item_id AND i.trashed_at IS NULL
                WHERE c.repo_id = s.repo_id AND c.suite = s.suite)
UNION
SELECT r.repo_id::bigint, r.suite::text
  FROM (SELECT DISTINCT repo_id, substr(dir, 7) AS suite FROM deb_remote_releases
         WHERE repo_id = ANY(sqlc.arg(repo_ids)::bigint[]) AND dir LIKE 'dists/%') r
 WHERE EXISTS (SELECT 1 FROM deb_remote_coordinates c JOIN items i ON i.id = c.item_id AND i.trashed_at IS NULL
                WHERE c.repo_id = r.repo_id AND c.suite = r.suite)
 ORDER BY 1, 2;
