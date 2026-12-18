-- name: VulnRPMMissVersions :many
-- The <EVR>s a remote's parsed rows list of a version a remote miss names (formats/rpm.md R-RPM-027, R-VULN-015): the package and its
-- version as the file name spells it, without the epoch the rows carry.
SELECT DISTINCT p.evr::text AS evr
  FROM rpm_remote_packages p
 WHERE p.repo_id = sqlc.arg(repo_id)::bigint AND p.name = sqlc.arg(name)::text
   AND (p.evr = sqlc.arg(version)::text OR regexp_replace(p.evr, '^[0-9]+:', '') = sqlc.arg(version)::text)
 ORDER BY 1;
