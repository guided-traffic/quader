-- Statements of the vulnerability scanning that read what an RPM package is matched under (vulnerability-scanning.md R-VULN-009,
-- formats/rpm.md R-RPM-027). They return the raw facts, the <EVR>, the path, the distribution the repository's settings name and a remote's
-- upstream URL; the ecosystem, the release and the key are derived by the caller (internal/formats/rpm/advisorykey), so the rule lives in
-- one place.

-- name: VulnRPMMissAt :many
-- The package a remote's parsed rows name for the path of a remote miss (formats/rpm.md Q-RPM-83, R-VULN-015), as the fill of the path
-- reads it: the row of the first root, empty when no row names the path.
SELECT COALESCE(p.name, '')::text AS name, COALESCE(p.evr, '')::text AS evr, COALESCE(r.config -> 'remote' ->> 'url', '')::text AS upstream,
       COALESCE(r.config -> 'rpm' ->> 'distribution', '')::text AS distribution
  FROM repositories r
  LEFT JOIN LATERAL (SELECT rp.name, rp.evr FROM rpm_remote_packages rp
                      WHERE rp.repo_id = r.id AND rp.path = sqlc.arg(path)::text
                      ORDER BY rp.root LIMIT 1) p ON true
 WHERE r.id = sqlc.arg(repo_id)::bigint;

-- name: VulnRPMMissVersions :many
-- The <EVR>s and paths a remote's parsed rows list of a version named without a path (formats/rpm.md R-RPM-027, remote-curation.md
-- R-CUR-009): the version may be spelled without the epoch the rows carry.
SELECT p.evr::text AS evr, p.path::text AS path, COALESCE(r.config -> 'remote' ->> 'url', '')::text AS upstream,
       COALESCE(r.config -> 'rpm' ->> 'distribution', '')::text AS distribution
  FROM rpm_remote_packages p
  JOIN repositories r ON r.id = p.repo_id
 WHERE p.repo_id = sqlc.arg(repo_id)::bigint AND p.name = sqlc.arg(name)::text
   AND (p.evr = sqlc.arg(version)::text OR regexp_replace(p.evr, '^[0-9]+:', '') = sqlc.arg(version)::text)
 ORDER BY 1, 2;

-- name: VulnRPMVersionFacts :many
-- The paths of the live package files of the versions.
SELECT i.version_id::bigint AS version_id, i.path::text AS path, COALESCE(r.config -> 'remote' ->> 'url', '')::text AS upstream,
       COALESCE(r.config -> 'rpm' ->> 'distribution', '')::text AS distribution
  FROM items i
  JOIN repositories r ON r.id = i.repo_id AND r.format = 'rpm' AND r.class <> 'virtual'
 WHERE i.version_id = ANY(sqlc.arg(version_ids)::bigint[])
   AND i.trashed_at IS NULL AND i.kind = 'file'
 ORDER BY i.version_id, i.id;

-- name: VulnRPMHolderFacts :many
-- The paths of the live package files of the versions of a report's page, named by repository, package and version (R-VULN-021): what tells
-- a version that stands in no release.
SELECT p.repo_id::bigint AS repo_id, p.name::text AS name, pv.version::text AS version, i.path::text AS path,
       COALESCE(r.config -> 'remote' ->> 'url', '')::text AS upstream,
       COALESCE(r.config -> 'rpm' ->> 'distribution', '')::text AS distribution
  FROM (SELECT unnest(sqlc.arg(repo_ids)::bigint[]) AS repo_id, unnest(sqlc.arg(names)::text[]) AS name,
               unnest(sqlc.arg(versions)::text[]) AS version) AS h
  JOIN packages p ON p.repo_id = h.repo_id AND p.name = h.name
  JOIN repositories r ON r.id = p.repo_id AND r.format = 'rpm' AND r.class <> 'virtual'
  JOIN package_versions pv ON pv.package_id = p.id AND pv.version = h.version AND pv.trashed_at IS NULL
  JOIN items i ON i.version_id = pv.id AND i.trashed_at IS NULL AND i.kind = 'file'
 ORDER BY p.repo_id, p.name, pv.version, i.path;

-- name: VulnRPMRepositoryFacts :many
-- What the live packages of the RPM repositories say of their releases, by repository (R-VULN-021, Q-VULN-346): the directories that hold one
-- and the end of the <EVR>s from the first ".el", "+el" or "_el" with a number on, each pair once; a repository that holds none is absent.
SELECT DISTINCT p.repo_id::bigint AS repo_id, i.parent_path::text AS dir,
       COALESCE(substring(pv.version FROM '[.+_]el[0-9].*$'), '')::text AS evr_end, COALESCE(r.config -> 'remote' ->> 'url', '')::text AS upstream,
       COALESCE(r.config -> 'rpm' ->> 'distribution', '')::text AS distribution
  FROM packages p
  JOIN repositories r ON r.id = p.repo_id AND r.format = 'rpm' AND r.class <> 'virtual'
  JOIN package_versions pv ON pv.package_id = p.id AND pv.trashed_at IS NULL
  JOIN items i ON i.version_id = pv.id AND i.trashed_at IS NULL AND i.kind = 'file'
 WHERE p.repo_id = ANY(sqlc.arg(repo_ids)::bigint[])
 ORDER BY 1, 2, 3;
