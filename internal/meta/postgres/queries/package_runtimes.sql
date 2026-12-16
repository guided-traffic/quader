-- The runtimes package versions declare (vulnerability-scanning.md R-VULN-038): the writes of package_runtimes (migration 00209), which a
-- format's extractor fills where the version's facts are written (internal/packages/runtimes), and the selection of the task describe's
-- entry that fills it for what was stored before. The read of the grades is VulnRuntimeNeeds (queries/vuln_api.sql). The mark
-- (package_runtime_reads) is the lock of a version's rows, as package_dependency_reads is of its dependencies (package_dependencies.sql).

-- name: PackageRuntimesClear :exec
-- The rows of a version before they are written again, after its mark: a version's runtimes are replaced, never merged.
DELETE FROM package_runtimes WHERE version_id = sqlc.arg(version_id)::bigint;

-- name: PackageRuntimesMark :exec
-- Marks a version's runtimes read by the extractor of version reader and locks the mark until the transaction ends; the extractor's first
-- statement for the version, before it clears and writes the rows. A version that no longer exists writes nothing.
INSERT INTO package_runtime_reads (version_id, reader)
SELECT pv.id, sqlc.arg(reader)::integer FROM package_versions pv WHERE pv.id = sqlc.arg(version_id)::bigint
ON CONFLICT (version_id) DO UPDATE SET reader = EXCLUDED.reader;

-- name: PackageRuntimesClaim :many
-- The task describe's mark: marks the versions read by the extractor of version reader where no mark of that reader or a later one is
-- there, and returns those, the versions the task writes; a mark taken in an open transaction is waited for. In version order.
INSERT INTO package_runtime_reads (version_id, reader)
SELECT pv.id, sqlc.arg(reader)::integer FROM package_versions pv WHERE pv.id = ANY(sqlc.arg(version_ids)::bigint[]) ORDER BY pv.id
ON CONFLICT (version_id) DO UPDATE SET reader = EXCLUDED.reader WHERE package_runtime_reads.reader < EXCLUDED.reader
RETURNING version_id;

-- name: PackageRuntimesPut :exec
-- The rows of a version, after its mark (PackageRuntimesMark or PackageRuntimesClaim). The two lists are side by side (unnest zips arrays
-- of one length); a row that is there already is kept. A version that no longer exists writes nothing.
INSERT INTO package_runtimes (version_id, product, declared)
SELECT pv.id, n.product, n.declared
  FROM package_versions pv
 CROSS JOIN (SELECT unnest(sqlc.arg(products)::text[]) AS product, unnest(sqlc.arg(declared)::text[]) AS declared) n
 WHERE pv.id = sqlc.arg(version_id)::bigint
ON CONFLICT DO NOTHING;

-- name: PackageRuntimesUnread :many
-- The live versions of the formats after the cursor (by version id) whose runtimes no extractor of version reader or later has read: what
-- the task describe's entry reads, at most row_limit of them, oldest id first.
SELECT pv.id AS version_id, r.format
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
  JOIN repositories r ON r.id = p.repo_id
 WHERE pv.id > sqlc.arg(after)::bigint AND pv.trashed_at IS NULL
   AND r.format = ANY(sqlc.arg(formats)::text[])
   AND NOT EXISTS (SELECT 1 FROM package_runtime_reads d WHERE d.version_id = pv.id AND d.reader >= sqlc.arg(reader)::integer)
 ORDER BY pv.id
 LIMIT sqlc.arg(row_limit)::int;

-- name: PackageRuntimesAnsible :many
-- The stored requires_ansible of Ansible Galaxy collection versions (ansible_collection_versions.requires_ansible), by the version of their
-- archive.
SELECT i.version_id::bigint AS version_id, a.requires_ansible
  FROM items i
  JOIN ansible_collection_versions a ON a.item_id = i.id
 WHERE i.version_id = ANY(sqlc.arg(version_ids)::bigint[]) AND i.trashed_at IS NULL;

-- name: RuntimeEOLLines :many
-- The release lines of the products (R-VULN-056), in the order of product and line; the days as YYYY-MM-DD, '' for none; the codename
-- '' for none (00218); ended for a line the data marks ended without its day (00288).
SELECT product, line, COALESCE(to_char(release_date, 'YYYY-MM-DD'), '')::text AS release_date,
       COALESCE(to_char(eol_from, 'YYYY-MM-DD'), '')::text AS eol_from, ended, latest, codename
  FROM runtime_eol_line
 WHERE product = ANY(sqlc.arg(products)::text[])
 ORDER BY product, line;

-- name: RuntimeEOLStoredProducts :many
-- The products the stored lines hold: a product the source keeps and the stored data lacks (one added to the table since the last import)
-- makes the next run read the whole document again, whatever its ETag or the mirror file's digest says (R-VULN-056).
SELECT DISTINCT product FROM runtime_eol_line ORDER BY product;

-- name: RuntimeEOLClear :exec
-- The stored lines before an import writes the new ones: the data is replaced as a whole.
DELETE FROM runtime_eol_line;

-- name: RuntimeEOLPut :exec
-- The lines of an import, the lists side by side; a date '' is NULL.
INSERT INTO runtime_eol_line (product, line, release_date, eol_from, ended, latest, codename)
SELECT u.product, u.line, NULLIF(u.release_date, '')::date, NULLIF(u.eol_from, '')::date, u.ended, u.latest, u.codename
  FROM (SELECT unnest(sqlc.arg(products)::text[]) AS product, unnest(sqlc.arg(lines)::text[]) AS line,
               unnest(sqlc.arg(release_dates)::text[]) AS release_date, unnest(sqlc.arg(eol_froms)::text[]) AS eol_from,
               unnest(sqlc.arg(endeds)::boolean[]) AS ended, unnest(sqlc.arg(latests)::text[]) AS latest,
               unnest(sqlc.arg(codenames)::text[]) AS codename) u;

-- name: RuntimeEOLEndedDigest :one
-- The digest of the lines that had ended on the day of the source eol's last comparison; NULL before one (00209).
SELECT ended_digest FROM vuln_source_state WHERE source = 'eol' AND ecosystem = '';

-- name: RuntimeEOLSetEndedDigest :exec
-- Keeps the digest of the lines that have ended today, after the comparison.
UPDATE vuln_source_state SET ended_digest = sqlc.arg(digest)::bytea WHERE source = 'eol' AND ecosystem = '';
