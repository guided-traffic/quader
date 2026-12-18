-- Statements of the vulnerability scanning that read what an apk package is matched under (vulnerability-scanning.md R-VULN-009,
-- formats/alpine.md R-APK-023, Q-APK-11): an advisory of Alpine names a source package in one release branch, a stored package file is a
-- package with an origin in a directory whose path, after a remote's upstream URL, names the branch. These statements return the raw
-- facts; the branch and the key are derived by the caller (internal/formats/apk/advisorykey), so the rule lives in one place. upstream is
-- a remote's upstream URL, '' for another class.

-- name: VulnApkVersionFacts :many
-- The directory and the origin of the live package files of the versions.
SELECT i.version_id::bigint AS version_id, a.dir::text AS dir, a.origin::text AS origin,
       (CASE WHEN r.class = 'remote' THEN COALESCE(r.config -> 'remote' ->> 'url', '') ELSE '' END)::text AS upstream
  FROM items i
  JOIN apk_packages a ON a.item_id = i.id
  JOIN repositories r ON r.id = i.repo_id
 WHERE i.version_id = ANY(sqlc.arg(version_ids)::bigint[])
   AND i.trashed_at IS NULL AND i.kind = 'file'
 ORDER BY i.version_id, i.id;

-- name: VulnApkStoredNames :many
-- The stored package names an advisory's source packages concern: the packages built from one of them (apk_packages_origin), and a
-- package of an apk repository named like one (a package without an origin).
SELECT a.name::text AS name FROM apk_packages a WHERE a.origin = ANY(sqlc.arg(origins)::text[]) AND a.origin <> ''
UNION
SELECT p.name::text AS name
  FROM packages p
  JOIN repositories r ON r.id = p.repo_id AND r.format = 'apk'
 WHERE p.name = ANY(sqlc.arg(origins)::text[])
 ORDER BY 1;

-- name: VulnApkMissFacts :many
-- The upstream's index rows of a version a remote miss names (R-VULN-015): the directory and the origin of each.
SELECT DISTINCT e.dir::text AS dir, e.origin::text AS origin, COALESCE(r.config -> 'remote' ->> 'url', '')::text AS upstream
  FROM apk_remote_entries e
  JOIN repositories r ON r.id = e.repo_id
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.name = sqlc.arg(name)::text AND e.version = sqlc.arg(version)::text
 ORDER BY 1, 2;

-- name: VulnApkHolderFacts :many
-- The directories of the live package files of the versions of a report's page, named by repository, package and version (R-VULN-021):
-- what tells a version that stands in no release branch.
SELECT p.repo_id::bigint AS repo_id, p.name::text AS name, pv.version::text AS version, a.dir::text AS dir,
       (CASE WHEN r.class = 'remote' THEN COALESCE(r.config -> 'remote' ->> 'url', '') ELSE '' END)::text AS upstream
  FROM (SELECT unnest(sqlc.arg(repo_ids)::bigint[]) AS repo_id, unnest(sqlc.arg(names)::text[]) AS name,
               unnest(sqlc.arg(versions)::text[]) AS version) AS h
  JOIN packages p ON p.repo_id = h.repo_id AND p.name = h.name
  JOIN repositories r ON r.id = p.repo_id AND r.format = 'apk'
  JOIN package_versions pv ON pv.package_id = p.id AND pv.version = h.version AND pv.trashed_at IS NULL
  JOIN items i ON i.version_id = pv.id AND i.trashed_at IS NULL AND i.kind = 'file'
  JOIN apk_packages a ON a.item_id = i.id
 ORDER BY p.repo_id, p.name, pv.version, a.dir;

-- name: VulnApkRepositoryDirs :many
-- The directories that hold a live package of the apk repositories, by repository (R-VULN-021, Q-VULN-346): a repository that holds none is
-- absent.
SELECT DISTINCT a.repo_id::bigint AS repo_id, a.dir::text AS dir,
       (CASE WHEN r.class = 'remote' THEN COALESCE(r.config -> 'remote' ->> 'url', '') ELSE '' END)::text AS upstream
  FROM apk_packages a
  JOIN repositories r ON r.id = a.repo_id
 WHERE a.repo_id = ANY(sqlc.arg(repo_ids)::bigint[]) AND a.state = 'live'
 ORDER BY 1, 2;
