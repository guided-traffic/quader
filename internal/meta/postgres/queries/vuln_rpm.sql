-- name: VulnRPMMissAt :many
-- The package a remote's parsed rows name for the path of a remote miss (formats/rpm.md Q-RPM-83, R-VULN-015), as the fill of the path
-- reads it: the row of the first root, none when no row names the path.
SELECT p.name::text AS name, p.evr::text AS evr
  FROM rpm_remote_packages p
 WHERE p.repo_id = sqlc.arg(repo_id)::bigint AND p.path = sqlc.arg(path)::text
 ORDER BY p.root
 LIMIT 1;

-- name: VulnRPMMissVersions :many
-- The <EVR>s a remote's parsed rows list of a version named without a path (formats/rpm.md R-RPM-027, remote-curation.md R-CUR-009): the
-- version may be spelled without the epoch the rows carry.
SELECT DISTINCT p.evr::text AS evr
  FROM rpm_remote_packages p
 WHERE p.repo_id = sqlc.arg(repo_id)::bigint AND p.name = sqlc.arg(name)::text
   AND (p.evr = sqlc.arg(version)::text OR regexp_replace(p.evr, '^[0-9]+:', '') = sqlc.arg(version)::text)
 ORDER BY 1;
