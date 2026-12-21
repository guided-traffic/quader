-- What the screens, the search and the dependencies read of CRAN versions (internal/formatdata/cran/facts.go; formats/cran.md R-CRAN-024,
-- R-CRAN-025, R-API-086): a version's files are reached through the generic version their items link, live and not in the trash.

-- name: CranViewLeads :many
-- The file whose DESCRIPTION speaks for each of the given versions: its source package where it has one, else the file stored first.
-- A version without a live file is absent.
SELECT DISTINCT ON (i.version_id) i.version_id::bigint AS version_id,
       f.item_id, f.repo_id, f.dir, f.file, f.name, f.version, f.version_canon, f.sha256, f.md5, f.size, f.built, f.description,
       f.stored_at, f.state
  FROM items i
  JOIN cran_files f ON f.item_id = i.id AND f.repo_id = i.repo_id
 WHERE i.version_id = ANY(sqlc.arg(version_ids)::bigint[]) AND i.trashed_at IS NULL AND f.state = 'live'
 ORDER BY i.version_id, (f.dir = 'src/contrib') DESC, f.stored_at, f.item_id;

-- name: CranViewFiles :many
-- Every live file of the given versions without its DESCRIPTION, the source package first, then the binaries by directory: what a
-- version's page lists as its source and its binaries.
SELECT i.version_id::bigint AS version_id, f.item_id, f.dir, f.file, f.version, f.sha256, f.md5, f.size, f.built, f.stored_at
  FROM items i
  JOIN cran_files f ON f.item_id = i.id AND f.repo_id = i.repo_id
 WHERE i.version_id = ANY(sqlc.arg(version_ids)::bigint[]) AND i.trashed_at IS NULL AND f.state = 'live'
 ORDER BY i.version_id, (f.dir = 'src/contrib') DESC, f.dir, f.file;

-- name: CranVersionDescriptions :many
-- The DESCRIPTIONs of every live file of the given versions, for their dependencies (R-API-086): a version depends on what any of its
-- files names, its source package and each binary.
SELECT i.version_id::bigint AS version_id, f.description
  FROM items i
  JOIN cran_files f ON f.item_id = i.id AND f.repo_id = i.repo_id
 WHERE i.version_id = ANY(sqlc.arg(version_ids)::bigint[]) AND i.trashed_at IS NULL AND f.state = 'live'
 ORDER BY i.version_id, f.item_id;

-- name: CranViewFind :many
-- Versions of the given CRAN repositories (qualified names, <project>/<key>) one of whose live files has a Title that contains the text in
-- any case (text is textfold.Pattern of it, Q-HA-511; R-CRAN-024, R-API-062). The Title is read from the DESCRIPTION the row keeps, which
-- no index covers: the repositories bound the scan (H-4563). At most max_rows ids; the caller asks for one more than it accepts and
-- intersects them with what the subject may read.
SELECT DISTINCT i.version_id::bigint AS version_id
  FROM cran_files f
  JOIN items i ON i.id = f.item_id AND i.repo_id = f.repo_id
  JOIN repositories r ON r.id = f.repo_id
  JOIN project rp ON rp.id = r.project_id
 WHERE f.state = 'live' AND i.trashed_at IS NULL AND i.version_id IS NOT NULL AND r.format = 'cran'
   AND (rp.key || '/' || r.key) = ANY(sqlc.arg(repos)::text[])
   AND EXISTS (SELECT 1 FROM jsonb_array_elements(convert_from(f.description, 'UTF8')::jsonb) e
                WHERE e ->> 0 = 'Title' AND e ->> 1 ~ sqlc.arg(text)::text)
 ORDER BY version_id
 LIMIT sqlc.arg(max_rows)::int;
