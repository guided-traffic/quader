-- What the screens, the search and the dependencies read of Hex versions (internal/formatdata/hex/facts.go; formats/hex.md R-HEX-023,
-- R-HEX-024, R-API-086): a generic version meets its release by the repository, the package's name and the version, all as Hex writes them.

-- name: HexViewVersions :many
-- What the screens show of the given versions: the release's checksums, requirements, metadata and retirement, whether its
-- documentation is stored, which it is not while it lies in the trash, and its README's file name; the README's text (up to 64 KiB) only
-- with readme, for a version's own page. A version without a release's row is absent.
SELECT pv.id, r.name, r.version, r.inner_checksum, r.outer_checksum, r.requirements, r.meta, r.retired_reason, r.retired_msg,
       r.published_at, r.changed_at, (d.id IS NOT NULL)::boolean AS has_docs, r.readme_name, r.readme_cut,
       (CASE WHEN sqlc.arg(readme)::boolean THEN r.readme ELSE ''::bytea END)::bytea AS readme
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
  JOIN hex_releases r ON r.repo_id = p.repo_id AND r.name = p.name AND r.version = pv.version
  LEFT JOIN items d ON d.id = r.docs_item_id AND d.repo_id = r.repo_id AND d.trashed_at IS NULL
 WHERE pv.id = ANY(sqlc.arg(ids)::bigint[]);

-- name: HexVersionRequirements :many
-- The requirements of the given versions' releases, for their dependencies (R-API-086). A version without a release's row is absent.
SELECT pv.id, r.requirements
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
  JOIN hex_releases r ON r.repo_id = p.repo_id AND r.name = p.name AND r.version = pv.version
 WHERE pv.id = ANY(sqlc.arg(ids)::bigint[]);

-- name: HexViewFind :many
-- Versions of the given Hex repositories (qualified names, <project>/<key>) whose description contains the text in any case (text is
-- textfold.Pattern of it, Q-HA-511; R-HEX-024, R-API-062). The description is read from the release's metadata, which no index covers:
-- the repositories bound the scan (H-4650). At most max_rows ids; the caller asks for one more than it accepts and intersects them with
-- what the subject may read.
SELECT pv.id
  FROM hex_releases h
  JOIN packages p ON p.repo_id = h.repo_id AND p.name = h.name
  JOIN package_versions pv ON pv.package_id = p.id AND pv.version = h.version
  JOIN repositories r ON r.id = h.repo_id
  JOIN project rp ON rp.id = r.project_id
 WHERE pv.trashed_at IS NULL AND r.format = 'hex'
   AND (rp.key || '/' || r.key) = ANY(sqlc.arg(repos)::text[])
   AND COALESCE(h.meta ->> 'description', '') ~ sqlc.arg(text)::text
 ORDER BY pv.id
 LIMIT sqlc.arg(max_rows)::int;
