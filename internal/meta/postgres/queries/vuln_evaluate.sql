-- Statements of the vulnerability scanning, work package evaluate (docs/developer/vulnerabilities.md). One file per work package;
-- every statement of this file is the package's. Plain Go types only (no pgtype): COALESCE nullable columns, a time travels as
-- microseconds since the epoch, an id of a finding as text.

-- name: VulnAffectedForNames :many
-- The affected entries of the ecosystem that name any of the names, with the advisory's facts, in one query (R-VULN-011): the
-- index vuln_affected_name serves it. Severity, kind and the known-exploited flag are those of the canonical record of the alias
-- group when it is stored (Q-VULN-35), else those of the record itself; the kind is that of the record whose entry this is (Q-VULN-65:
-- a malicious record makes a version malicious only when its own entry affects it). Withdrawn records are returned with their
-- flag: they match nothing, and tell a resolution `advisory_withdrawn` from `no_longer_affected`.
SELECT a.name::text AS name, v.id::text AS record_id, v.canonical_id::text AS canonical_id,
       (extract(epoch FROM COALESCE(c.modified, v.modified)) * 1000000)::bigint AS modified_us,
       (v.withdrawn IS NOT NULL)::boolean AS withdrawn,
       v.kind::text AS kind,
       COALESCE(c.severity, v.severity)::text AS severity,
       COALESCE(c.cvss_score, v.cvss_score, -1)::float8 AS cvss_score,
       (COALESCE(c.known_exploited, false) OR v.known_exploited)::boolean AS known_exploited,
       a.ranges AS ranges, a.versions::text[] AS versions, a.every_version::boolean AS every_version, a.fixed::text[] AS fixed
  FROM vuln_affected a
  JOIN vuln_advisory v ON v.ecosystem = a.ecosystem AND v.id = a.advisory_id
  LEFT JOIN vuln_advisory c ON c.ecosystem = v.ecosystem AND c.id = v.canonical_id
 WHERE a.ecosystem = sqlc.arg(ecosystem)::text
   AND a.name = ANY(sqlc.arg(names)::text[]);

-- name: VulnAffectedForItem :many
-- VulnAffectedForNames for the name of an item (the commit hook, Q-VULN-82): the same columns and the same severity rules.
-- trash: the item is the one the hook commits; VulnItemVersion is the one liveness check.
SELECT a.name::text AS name, v.id::text AS record_id, v.canonical_id::text AS canonical_id,
       (extract(epoch FROM COALESCE(c.modified, v.modified)) * 1000000)::bigint AS modified_us,
       (v.withdrawn IS NOT NULL)::boolean AS withdrawn,
       v.kind::text AS kind,
       COALESCE(c.severity, v.severity)::text AS severity,
       COALESCE(c.cvss_score, v.cvss_score, -1)::float8 AS cvss_score,
       (COALESCE(c.known_exploited, false) OR v.known_exploited)::boolean AS known_exploited,
       a.ranges AS ranges, a.versions::text[] AS versions, a.every_version::boolean AS every_version, a.fixed::text[] AS fixed
  FROM vuln_affected a
  JOIN vuln_advisory v ON v.ecosystem = a.ecosystem AND v.id = a.advisory_id
  LEFT JOIN vuln_advisory c ON c.ecosystem = v.ecosystem AND c.id = v.canonical_id
 WHERE a.ecosystem = sqlc.arg(ecosystem)::text
   AND a.name = (SELECT p.name FROM items i
                    JOIN package_versions pv ON pv.id = i.version_id
                    JOIN packages p ON p.id = pv.package_id
                   WHERE i.id = sqlc.arg(item_id)::bigint);

-- name: VulnStoredVersions :many
-- The stored versions of the names in the repositories of the formats (the lookup of the advisory-driven evaluation by name,
-- served by packages_name, Q-VULN-24); repo_id restricts it to one repository, 0 is every repository. A repository being
-- deleted and a trashed version are not stored versions. fetched says that a copy brought files of it out of a remote: no claim makes
-- such a version internal (R-VULN-010).
SELECT p.repo_id::bigint AS repo_id, p.id::bigint AS package_id, p.name::text AS name, pv.id::bigint AS version_id, pv.version::text AS version,
       pv.fetched
  FROM packages p
  JOIN repositories r ON r.id = p.repo_id
  JOIN package_versions pv ON pv.package_id = p.id
 WHERE p.name = ANY(sqlc.arg(names)::text[])
   AND r.format = ANY(sqlc.arg(formats)::text[])
   AND r.class IN ('local', 'remote')
   AND r.lifecycle = 'active'
   AND pv.trashed_at IS NULL
   AND (sqlc.arg(repo_id)::bigint = 0 OR p.repo_id = sqlc.arg(repo_id)::bigint)
 ORDER BY p.repo_id, p.name, pv.id;

-- name: VulnClaimedPackages :many
-- The packages of the formats' local repositories that a claim covers (R-VULN-010, Q-VULN-32400): the exact names, and the names that
-- start with the literal of a wildcard claim. A name is one probe of packages_name; a prefix, which only a manual claim has, is one range
-- of the unique index (repo_id, name) per repository, so that it reads no package of another format. The database orders text by its
-- bytes (Q-HA-510). The OFFSET 0 keeps the planner from comparing every pattern with every package.
SELECT d.id::bigint AS package_id
  FROM (SELECT h.id
          FROM unnest(sqlc.arg(names)::text[]) AS n(name)
         CROSS JOIN LATERAL (SELECT p.id, p.repo_id FROM packages p WHERE p.name = n.name OFFSET 0) h
          JOIN repositories r ON r.id = h.repo_id
         WHERE r.format = ANY(sqlc.arg(formats)::text[]) AND r.class = 'local' AND r.lifecycle = 'active'
        UNION
        SELECT h.id
          FROM repositories r
         CROSS JOIN unnest(sqlc.arg(prefixes)::text[]) AS x(prefix)
         CROSS JOIN LATERAL (SELECT p.id FROM packages p
                              WHERE p.repo_id = r.id AND p.name >= x.prefix AND p.name < x.prefix || chr(1114111) OFFSET 0) h
         WHERE r.format = ANY(sqlc.arg(formats)::text[]) AND r.class = 'local' AND r.lifecycle = 'active') d
 ORDER BY 1;

-- name: VulnClaimableVersionsPage :many
-- One page of the live versions of the packages whose scope a claim decides, by version id after a cursor (R-VULN-010): a version that a
-- copy brought out of a remote is not among them, since no claim makes it internal (Q-VULN-9560).
SELECT p.repo_id::bigint AS repo_id, p.id::bigint AS package_id, p.name::text AS name, pv.id::bigint AS version_id, pv.version::text AS version
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
 WHERE pv.package_id = ANY(sqlc.arg(package_ids)::bigint[])
   AND pv.id > sqlc.arg(after)::bigint
   AND pv.trashed_at IS NULL
   AND NOT pv.fetched
 ORDER BY pv.id
 LIMIT sqlc.arg(max_rows)::int;

-- name: VulnPackageNamesPage :many
-- One page of the distinct package names of the repositories of the formats after a cursor, in byte order: the batches of the
-- full evaluation (1,000 names) and of a rescan (one repository when repo_id is not 0).
SELECT n.name::text AS name FROM (
    SELECT DISTINCT p.name
      FROM packages p
      JOIN repositories r ON r.id = p.repo_id
     WHERE p.name COLLATE "C" > sqlc.arg(after)::text COLLATE "C"
       AND r.format = ANY(sqlc.arg(formats)::text[])
       AND r.class IN ('local', 'remote')
       AND r.lifecycle = 'active'
       AND (sqlc.arg(repo_id)::bigint = 0 OR p.repo_id = sqlc.arg(repo_id)::bigint)
) n
 ORDER BY n.name COLLATE "C"
 LIMIT sqlc.arg(max_rows)::int;

-- name: VulnCountStoredVersions :one
-- The number of stored versions of the formats, in one repository when repo_id is not 0: the total of a job's progress.
SELECT count(*)::bigint
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
  JOIN repositories r ON r.id = p.repo_id
 WHERE r.format = ANY(sqlc.arg(formats)::text[])
   AND r.class IN ('local', 'remote')
   AND r.lifecycle = 'active'
   AND pv.trashed_at IS NULL
   AND (sqlc.arg(repo_id)::bigint = 0 OR p.repo_id = sqlc.arg(repo_id)::bigint);

-- name: VulnItemVersion :many
-- The version an item of a commit belongs to (items.version_id, set by the format's OnCommit): the name and the normalized
-- version. No row for an item that belongs to no version, or whose version is trashed. A lead item in the trash can leads nothing: each
-- file that joins the version or comes back to it is then evaluated (R-VULN-011).
SELECT pv.id::bigint AS version_id, p.id::bigint AS package_id, p.name::text AS name, pv.version::text AS version,
       COALESCE(l.id, 0)::bigint AS lead_item_id, pv.fetched
  FROM items i
  JOIN package_versions pv ON pv.id = i.version_id
  JOIN packages p ON p.id = pv.package_id
  LEFT JOIN items l ON l.id = pv.lead_item_id AND l.trashed_at IS NULL
 WHERE i.id = sqlc.arg(item_id)::bigint
   AND pv.trashed_at IS NULL;

-- name: VulnFindingsForNames :many
-- Every finding of the names of an ecosystem in every repository, resolved ones too; vuln_finding_package serves it.
SELECT f.id::text AS id, f.repo_id::bigint AS repo_id, f.package_name::text AS package_name, f.version::text AS version,
       f.advisory_id::text AS advisory_id, COALESCE(f.package_id, 0)::bigint AS package_id, COALESCE(f.version_id, 0)::bigint AS version_id,
       f.kind::text AS kind, f.severity::text AS severity, COALESCE(f.cvss_score, -1)::float8 AS cvss_score, f.known_exploited::boolean AS known_exploited,
       f.fix_available::boolean AS fix_available, f.fixed_versions::text[] AS fixed_versions, f.status::text AS status,
       COALESCE(f.status_before_resolution, '')::text AS status_before_resolution, COALESCE(f.resolved_reason, '')::text AS resolved_reason,
       (extract(epoch FROM f.advisory_modified) * 1000000)::bigint AS advisory_modified_us, f.revision::bigint AS revision,
       COALESCE(f.status_before_dismissal, '')::text AS status_before_dismissal,
       (f.dismissed_until IS NOT NULL AND f.dismissed_until <= now())::boolean AS dismissal_over
  FROM vuln_finding f
 WHERE f.ecosystem = sqlc.arg(ecosystem)::text
   AND f.package_name = ANY(sqlc.arg(names)::text[]);

-- name: VulnFindingsOfRepoNames :many
-- The findings of the names in one repository, resolved ones too (the batches of a rescan).
SELECT f.id::text AS id, f.repo_id::bigint AS repo_id, f.package_name::text AS package_name, f.version::text AS version,
       f.advisory_id::text AS advisory_id, COALESCE(f.package_id, 0)::bigint AS package_id, COALESCE(f.version_id, 0)::bigint AS version_id,
       f.kind::text AS kind, f.severity::text AS severity, COALESCE(f.cvss_score, -1)::float8 AS cvss_score, f.known_exploited::boolean AS known_exploited,
       f.fix_available::boolean AS fix_available, f.fixed_versions::text[] AS fixed_versions, f.status::text AS status,
       COALESCE(f.status_before_resolution, '')::text AS status_before_resolution, COALESCE(f.resolved_reason, '')::text AS resolved_reason,
       (extract(epoch FROM f.advisory_modified) * 1000000)::bigint AS advisory_modified_us, f.revision::bigint AS revision,
       COALESCE(f.status_before_dismissal, '')::text AS status_before_dismissal,
       (f.dismissed_until IS NOT NULL AND f.dismissed_until <= now())::boolean AS dismissal_over
  FROM vuln_finding f
 WHERE f.repo_id = sqlc.arg(repo_id)::bigint
   AND f.ecosystem = sqlc.arg(ecosystem)::text
   AND f.package_name = ANY(sqlc.arg(names)::text[]);

-- name: VulnFindingsOfRepoItem :many
-- VulnFindingsOfRepoNames for the name of an item: the commit hook reads it in the round trip that reads the item (Q-VULN-82),
-- before it knows the name. No row for an item that belongs to no version. The statement does not look at the trash: VulnItemVersion
-- is the one liveness check, as the statements by name never had one.
-- trash: as said.
SELECT f.id::text AS id, f.repo_id::bigint AS repo_id, f.package_name::text AS package_name, f.version::text AS version,
       f.advisory_id::text AS advisory_id, COALESCE(f.package_id, 0)::bigint AS package_id, COALESCE(f.version_id, 0)::bigint AS version_id,
       f.kind::text AS kind, f.severity::text AS severity, COALESCE(f.cvss_score, -1)::float8 AS cvss_score, f.known_exploited::boolean AS known_exploited,
       f.fix_available::boolean AS fix_available, f.fixed_versions::text[] AS fixed_versions, f.status::text AS status,
       COALESCE(f.status_before_resolution, '')::text AS status_before_resolution, COALESCE(f.resolved_reason, '')::text AS resolved_reason,
       (extract(epoch FROM f.advisory_modified) * 1000000)::bigint AS advisory_modified_us, f.revision::bigint AS revision,
       COALESCE(f.status_before_dismissal, '')::text AS status_before_dismissal,
       (f.dismissed_until IS NOT NULL AND f.dismissed_until <= now())::boolean AS dismissal_over
  FROM vuln_finding f
 WHERE f.repo_id = sqlc.arg(repo_id)::bigint
   AND f.ecosystem = sqlc.arg(ecosystem)::text
   AND f.package_name = (SELECT p.name FROM items i
                    JOIN package_versions pv ON pv.id = i.version_id
                    JOIN packages p ON p.id = pv.package_id
                   WHERE i.id = sqlc.arg(item_id)::bigint);

-- name: VulnFindingsByIdentity :many
-- The finding of one identity, read again after an insert that found it (a concurrent evaluation wrote it first).
SELECT f.id::text AS id, f.repo_id::bigint AS repo_id, f.package_name::text AS package_name, f.version::text AS version,
       f.advisory_id::text AS advisory_id, COALESCE(f.package_id, 0)::bigint AS package_id, COALESCE(f.version_id, 0)::bigint AS version_id,
       f.kind::text AS kind, f.severity::text AS severity, COALESCE(f.cvss_score, -1)::float8 AS cvss_score, f.known_exploited::boolean AS known_exploited,
       f.fix_available::boolean AS fix_available, f.fixed_versions::text[] AS fixed_versions, f.status::text AS status,
       COALESCE(f.status_before_resolution, '')::text AS status_before_resolution, COALESCE(f.resolved_reason, '')::text AS resolved_reason,
       (extract(epoch FROM f.advisory_modified) * 1000000)::bigint AS advisory_modified_us, f.revision::bigint AS revision,
       COALESCE(f.status_before_dismissal, '')::text AS status_before_dismissal,
       (f.dismissed_until IS NOT NULL AND f.dismissed_until <= now())::boolean AS dismissal_over
  FROM vuln_finding f
 WHERE f.repo_id = sqlc.arg(repo_id)::bigint AND f.ecosystem = sqlc.arg(ecosystem)::text AND f.package_name = sqlc.arg(package_name)::text
   AND f.version = sqlc.arg(version)::text AND f.advisory_id = sqlc.arg(advisory_id)::text;

-- name: VulnFindingByID :many
-- One finding by its id, read again after a conditional status update lost (Q-VULN-65).
SELECT f.id::text AS id, f.repo_id::bigint AS repo_id, f.package_name::text AS package_name, f.version::text AS version,
       f.advisory_id::text AS advisory_id, COALESCE(f.package_id, 0)::bigint AS package_id, COALESCE(f.version_id, 0)::bigint AS version_id,
       f.kind::text AS kind, f.severity::text AS severity, COALESCE(f.cvss_score, -1)::float8 AS cvss_score, f.known_exploited::boolean AS known_exploited,
       f.fix_available::boolean AS fix_available, f.fixed_versions::text[] AS fixed_versions, f.status::text AS status,
       COALESCE(f.status_before_resolution, '')::text AS status_before_resolution, COALESCE(f.resolved_reason, '')::text AS resolved_reason,
       (extract(epoch FROM f.advisory_modified) * 1000000)::bigint AS advisory_modified_us, f.revision::bigint AS revision,
       COALESCE(f.status_before_dismissal, '')::text AS status_before_dismissal,
       (f.dismissed_until IS NOT NULL AND f.dismissed_until <= now())::boolean AS dismissal_over
  FROM vuln_finding f
 WHERE f.id = sqlc.arg(id)::text::uuid;

-- name: VulnInsertFinding :many
-- The id comes back for the row this statement wrote and for none when the identity exists already, so that the history is
-- written for a row that exists (Q-VULN-65).
INSERT INTO vuln_finding (id, repo_id, ecosystem, package_name, package_fold, version, advisory_id, package_id, version_id, kind, severity,
                          severity_rank, cvss_score, known_exploited, fix_available, fixed_versions, status, advisory_modified, components)
VALUES (sqlc.arg(id)::text::uuid, sqlc.arg(repo_id)::bigint, sqlc.arg(ecosystem)::text, sqlc.arg(package_name)::text,
        sqlc.arg(package_fold)::text, sqlc.arg(version)::text,
        sqlc.arg(advisory_id)::text, NULLIF(sqlc.arg(package_id)::bigint, 0), NULLIF(sqlc.arg(version_id)::bigint, 0), sqlc.arg(kind)::text,
        sqlc.arg(severity)::text, sqlc.arg(severity_rank)::smallint, NULLIF(sqlc.arg(cvss_score)::float8, -1)::numeric(3,1),
        sqlc.arg(known_exploited)::boolean, sqlc.arg(fix_available)::boolean, sqlc.arg(fixed_versions)::text[], 'needs_triage',
        to_timestamp(sqlc.arg(advisory_modified_us)::bigint / 1000000.0), sqlc.arg(components)::jsonb)
ON CONFLICT (repo_id, ecosystem, package_name, version, advisory_id) DO NOTHING
RETURNING id::text AS id;

-- name: VulnRefreshFinding :exec
-- The facts of the advisory as the evaluation last saw them, and the version the finding points to now (a version fetched
-- again is a new row). The link moves only to a version that is stored. A job moves it only while the finding carries the revision it
-- read: a finding another transaction wrote meanwhile keeps its link. A commit whose transaction holds the package of its version moves the
-- link whatever the revision (a negative read_revision). Without a version the link is cleared. The status is not touched.
UPDATE vuln_finding f
   SET kind = sqlc.arg(kind)::text, severity = sqlc.arg(severity)::text, severity_rank = sqlc.arg(severity_rank)::smallint,
       cvss_score = NULLIF(sqlc.arg(cvss_score)::float8, -1)::numeric(3,1), known_exploited = sqlc.arg(known_exploited)::boolean,
       fix_available = sqlc.arg(fix_available)::boolean, fixed_versions = sqlc.arg(fixed_versions)::text[],
       advisory_modified = to_timestamp(sqlc.arg(advisory_modified_us)::bigint / 1000000.0),
       package_id = CASE WHEN sqlc.arg(version_id)::bigint = 0
                         OR ((sqlc.arg(read_revision)::bigint < 0 OR f.revision = sqlc.arg(read_revision)::bigint)
                            AND EXISTS (SELECT 1 FROM package_versions n WHERE n.id = sqlc.arg(version_id)::bigint AND n.trashed_at IS NULL))
                         THEN NULLIF(sqlc.arg(package_id)::bigint, 0) ELSE f.package_id END,
       version_id = CASE WHEN sqlc.arg(version_id)::bigint = 0
                         OR ((sqlc.arg(read_revision)::bigint < 0 OR f.revision = sqlc.arg(read_revision)::bigint)
                            AND EXISTS (SELECT 1 FROM package_versions n WHERE n.id = sqlc.arg(version_id)::bigint AND n.trashed_at IS NULL))
                         THEN NULLIF(sqlc.arg(version_id)::bigint, 0) ELSE f.version_id END,
       revision = f.revision + 1
 WHERE f.id = sqlc.arg(id)::text::uuid;

-- name: VulnTouchFindingModified :exec
-- The record of an advisory was modified and nothing a finding shows changed: the time is stored, the revision and the history
-- stay (Q-VULN-66).
UPDATE vuln_finding SET advisory_modified = to_timestamp(sqlc.arg(advisory_modified_us)::bigint / 1000000.0)
 WHERE id = sqlc.arg(id)::text::uuid;

-- name: VulnSetFindingStatus :execrows
-- quader's own status change: a re-detection or a reopen, only when the finding still has the status and the revision the evaluation
-- read, so that a triage that came between is never overwritten (Q-VULN-65). The resolution is cleared. The dismissal's reason,
-- comment, end and earlier status go when the finding moves away from dismissed (also from a resolution that came from dismissed);
-- a triage comment on any other status stays (the history keeps what went).
UPDATE vuln_finding
   SET status = sqlc.arg(status)::text, status_before_resolution = NULL, resolved_reason = NULL, resolved_at = NULL,
       dismissal_reason = CASE WHEN sqlc.arg(status)::text = 'dismissed' OR NOT (status = 'dismissed' OR (status = 'resolved' AND status_before_resolution = 'dismissed'))
                               THEN dismissal_reason END,
       dismissed_until = CASE WHEN sqlc.arg(status)::text = 'dismissed' OR NOT (status = 'dismissed' OR (status = 'resolved' AND status_before_resolution = 'dismissed'))
                              THEN dismissed_until END,
       status_before_dismissal = CASE WHEN sqlc.arg(status)::text = 'dismissed' OR NOT (status = 'dismissed' OR (status = 'resolved' AND status_before_resolution = 'dismissed'))
                                      THEN status_before_dismissal END,
       comment = CASE WHEN sqlc.arg(status)::text = 'dismissed' OR NOT (status = 'dismissed' OR (status = 'resolved' AND status_before_resolution = 'dismissed'))
                      THEN comment END,
       status_changed_at = now(), status_changed_by = NULL, revision = revision + 1
 WHERE id = sqlc.arg(id)::text::uuid AND status = sqlc.arg(expect_status)::text AND revision = sqlc.arg(expect_revision)::bigint;

-- name: VulnRekeyFinding :exec
-- The canonical identifier of the alias group changed: the finding follows it and keeps its status and history.
UPDATE vuln_finding SET advisory_id = sqlc.arg(advisory_id)::text, revision = revision + 1 WHERE id = sqlc.arg(id)::text::uuid;

-- name: VulnMoveFindingEvents :exec
-- The history of a finding that merges into another one (two findings of one version whose advisories joined one alias group).
UPDATE vuln_finding_event SET finding_id = sqlc.arg(to_id)::text::uuid WHERE finding_id = sqlc.arg(from_id)::text::uuid;

-- name: VulnDeleteFinding :execrows
-- The finding that merged into another one, only while it has the revision the merge read (Q-VULN-65).
DELETE FROM vuln_finding WHERE id = sqlc.arg(id)::text::uuid AND revision = sqlc.arg(expect_revision)::bigint;

-- name: VulnRecentFindingEvents :many
-- The last events of a finding, newest first, with their age: the evaluation coalesces a resolution that did not last (Q-VULN-66).
SELECT seq::bigint AS seq, change::text AS change, extract(epoch FROM now() - at)::float8 AS age_seconds
  FROM vuln_finding_event
 WHERE finding_id = sqlc.arg(finding_id)::text::uuid
 ORDER BY seq DESC
 LIMIT sqlc.arg(max_rows)::int;

-- name: VulnDeleteFindingEvent :exec
DELETE FROM vuln_finding_event WHERE finding_id = sqlc.arg(finding_id)::text::uuid AND seq = sqlc.arg(seq)::bigint;

-- name: VulnResolveFindings :many
-- quader resolves findings: the previous status is kept in status_before_resolution. Only a finding that is not resolved yet
-- changes, so a batch retried after a lost commit changes nothing the second time. A finding is resolved only as the caller read it, at its
-- revision, and only where it points to no stored version or to the one the caller evaluated (0 for none), which still says of fetched
-- files what the caller read (R-VULN-011, Q-VULN-15540, Q-VULN-15570). The old status is returned for the events.
WITH old AS (
    SELECT f.id, f.status
      FROM vuln_finding f
      JOIN (SELECT unnest(sqlc.arg(ids)::text[]::uuid[]) AS id, unnest(sqlc.arg(revisions)::bigint[]) AS revision) h
        ON h.id = f.id AND h.revision = f.revision
     WHERE f.status <> 'resolved'
       AND NOT EXISTS (SELECT 1 FROM package_versions pv WHERE pv.id = f.version_id AND pv.trashed_at IS NULL
                          AND (pv.id <> sqlc.arg(version_id)::bigint OR pv.fetched <> sqlc.arg(fetched)::boolean))
       FOR UPDATE OF f
)
UPDATE vuln_finding f
   SET status = 'resolved', status_before_resolution = old.status, resolved_reason = sqlc.arg(reason)::text, resolved_at = now(),
       status_changed_at = now(), status_changed_by = NULL, revision = f.revision + 1
  FROM old
 WHERE f.id = old.id
RETURNING f.id::text AS id, old.status::text AS old_status;

-- name: VulnRaiseOpenFindings :exec
-- The revision of the open findings of versions that hold fetched files from this transaction on (Q-VULN-15570): an evaluation that read
-- one before does not resolve it. A finding another transaction holds is waited for; one that is resolved by then stays as it is.
-- trash: the versions are those whose row the transaction wrote.
UPDATE vuln_finding f
   SET revision = f.revision + 1
  FROM package_versions v
  JOIN packages p ON p.id = v.package_id
 WHERE v.id = ANY(sqlc.arg(version_ids)::bigint[])
   AND f.repo_id = p.repo_id AND f.ecosystem = sqlc.arg(ecosystem)::text AND f.package_name = p.name AND f.version = v.version
   AND f.status <> 'resolved';

-- name: VulnFindingsOfVersions :many
-- The findings of the versions, resolved ones too, read before a removal's format hook: a version row it deletes clears their version_id,
-- and the evaluation may open a resolved one until then. vuln_finding_version_id serves it.
SELECT f.id::text AS id
  FROM vuln_finding f
 WHERE f.version_id = ANY(sqlc.arg(version_ids)::bigint[]);

-- name: VulnResolveRemovedVersions :many
-- Removal of versions (R-VULN-011), after the format's hook, which decides whether a version whose file went is still stored: of the
-- findings read before it (ids) and those of the versions, the ones whose version row is trashed or deleted resolve with version_removed.
-- A version that is stored keeps its findings, whichever of its files went.
WITH old AS (
    SELECT f.id, f.status FROM vuln_finding f
     WHERE (f.id = ANY(sqlc.arg(ids)::text[]::uuid[]) OR f.version_id = ANY(sqlc.arg(version_ids)::bigint[]))
       AND f.status <> 'resolved'
       AND NOT EXISTS (SELECT 1 FROM package_versions pv WHERE pv.id = f.version_id AND pv.trashed_at IS NULL)
       FOR UPDATE OF f
)
UPDATE vuln_finding f
   SET status = 'resolved', status_before_resolution = old.status, resolved_reason = 'version_removed', resolved_at = now(),
       status_changed_at = now(), status_changed_by = NULL, revision = f.revision + 1
  FROM old
 WHERE f.id = old.id
RETURNING f.id::text AS id, old.status::text AS old_status;

-- name: VulnResolveRepoFindings :many
-- A repository stops being scanned (R-VULN-002): every finding that is not resolved resolves with scanning_disabled.
WITH old AS (
    SELECT id, status FROM vuln_finding WHERE repo_id = sqlc.arg(repo_id)::bigint AND status <> 'resolved' FOR UPDATE
)
UPDATE vuln_finding f
   SET status = 'resolved', status_before_resolution = old.status, resolved_reason = 'scanning_disabled', resolved_at = now(),
       status_changed_at = now(), status_changed_by = NULL, revision = f.revision + 1
  FROM old
 WHERE f.id = old.id
RETURNING f.id::text AS id, old.status::text AS old_status;

-- name: VulnResolveRepoFindingsOutside :many
-- A repository whose upstream or settings moved it into another ecosystem (formats.RepositoryEcosystems, ADR-714): every finding of another ecosystem
-- that is not resolved resolves with scanning_disabled, since nothing evaluates it there any more.
WITH old AS (
    SELECT id, status FROM vuln_finding
     WHERE repo_id = sqlc.arg(repo_id)::bigint AND ecosystem <> sqlc.arg(ecosystem)::text AND status <> 'resolved' FOR UPDATE
)
UPDATE vuln_finding f
   SET status = 'resolved', status_before_resolution = old.status, resolved_reason = 'scanning_disabled', resolved_at = now(),
       status_changed_at = now(), status_changed_by = NULL, revision = f.revision + 1
  FROM old
 WHERE f.id = old.id
RETURNING f.id::text AS id, old.status::text AS old_status;

-- name: VulnInsertFindingEvent :exec
INSERT INTO vuln_finding_event (finding_id, change, from_status, to_status, reason, details)
VALUES (sqlc.arg(finding_id)::text::uuid, sqlc.arg(change)::text, NULLIF(sqlc.arg(from_status)::text, ''), NULLIF(sqlc.arg(to_status)::text, ''),
        NULLIF(sqlc.arg(reason)::text, ''), NULLIF(sqlc.arg(details)::text, '')::jsonb);

-- name: VulnDeleteResolvedFindings :execrows
-- The retention task (R-VULN-014): resolved findings older than the retention, with their events (the foreign key cascades), in
-- batches (vuln_finding_resolved_at serves the order). A finding re-detected before then is not resolved and stays.
DELETE FROM vuln_finding
 WHERE id IN (SELECT f.id FROM vuln_finding f
               WHERE f.status = 'resolved' AND f.resolved_at < now() - make_interval(secs => sqlc.arg(retention_seconds)::float8)
               ORDER BY f.resolved_at LIMIT sqlc.arg(max_rows)::int);

-- name: VulnInsertClaimedMatch :execrows
-- One row per advisory and name (R-VULN-010); the row count says whether it is new, which is when the security event is written.
INSERT INTO vuln_claimed_match (ecosystem, advisory_id, name, kind)
VALUES (sqlc.arg(ecosystem)::text, sqlc.arg(advisory_id)::text, sqlc.arg(name)::text, sqlc.arg(kind)::text)
ON CONFLICT (ecosystem, advisory_id, name) DO NOTHING;

-- name: VulnPruneClaimedMatches :exec
-- The matches of the names that the evaluation no longer finds: the claim is gone, or the advisory no longer names the name.
-- keep is the pairs that still match, each written name, a line feed, canonical identifier (a name holds no line feed); a name
-- that is in none of them loses every match.
DELETE FROM vuln_claimed_match m
 WHERE m.ecosystem = sqlc.arg(ecosystem)::text AND m.name = ANY(sqlc.arg(names)::text[])
   AND NOT ((m.name || E'\n' || m.advisory_id) = ANY(sqlc.arg(keep)::text[]));

-- name: VulnClaimedMatchesForItem :one
-- The claimed-name matches of the commit hook, written with its reads (Q-VULN-384): when a claim may make the item's name internal,
-- one row per canonical advisory that has a non-withdrawn entry for the name, with the kind malicious when such a record is. "May"
-- is wider than the claims rule of R-VULN-010, never narrower: the repository is active, not virtual and does not turn the scanning
-- off, no other live item leads its version, and a pending auto claim of the transaction (pending) or a claim of a local repository of the
-- ecosystem's formats that does not set matchPublicAdvisories always passes the prefilter of VulnClaimHolders, read with its two arms.
-- The caller decides with the rule and compares: inserted is what it undoes when the rule says otherwise, stale whether the prune has
-- rows to remove.
WITH n AS (
    SELECT p.name, r.config
      FROM items i
      JOIN package_versions pv ON pv.id = i.version_id
      JOIN packages p ON p.id = pv.package_id
      JOIN repositories r ON r.id = sqlc.arg(repo_id)::bigint
     WHERE i.id = sqlc.arg(item_id)::bigint
       AND pv.trashed_at IS NULL
       AND NOT EXISTS (SELECT 1 FROM items l WHERE l.id = pv.lead_item_id AND l.id <> i.id AND l.trashed_at IS NULL)
       AND r.lifecycle = 'active' AND r.class <> 'virtual'
       AND (r.config #> '{vulnerabilities,enabled}') IS DISTINCT FROM 'false'::jsonb
), claimed AS (
    SELECT n.name
      FROM n
     WHERE (EXISTS (SELECT 1 FROM unnest(sqlc.arg(pending)::text[]) AS pc(pattern)
                     WHERE pc.pattern = n.name
                        OR position(chr(92) IN pc.pattern) > 0
                        OR (right(pc.pattern, 1) = '*' AND starts_with(n.name, rtrim(pc.pattern, '*'))))
            AND (n.config #> '{vulnerabilities,matchPublicAdvisories}') IS DISTINCT FROM '"always"'::jsonb)
        OR EXISTS (SELECT 1
                     FROM repositories h
                    CROSS JOIN LATERAL (
                       SELECT x.pattern FROM namespace_claims x WHERE x.repo_id = h.id AND x.pattern = claim_exact(n.name)
                       UNION ALL
                       SELECT m.pattern FROM namespace_claims m
                        WHERE m.repo_id = h.id AND m.source = 'manual'
                          AND (position(chr(92) IN m.pattern) > 0
                               OR (right(m.pattern, 1) = '*' AND starts_with(n.name, rtrim(m.pattern, '*'))))) c
                    WHERE h.format = ANY(sqlc.arg(formats)::text[])
                      AND h.class = 'local'
                      AND (h.config #> '{vulnerabilities,matchPublicAdvisories}') IS DISTINCT FROM '"always"'::jsonb)
), live AS (
    SELECT a.name, v.canonical_id AS advisory_id,
           CASE WHEN bool_or(v.kind = 'malicious') THEN 'malicious' ELSE min(v.kind) END AS kind
      FROM claimed c
      JOIN vuln_affected a ON a.ecosystem = sqlc.arg(ecosystem)::text AND a.name = c.name
      JOIN vuln_advisory v ON v.ecosystem = a.ecosystem AND v.id = a.advisory_id
     WHERE v.withdrawn IS NULL
     GROUP BY a.name, v.canonical_id
), ins AS (
    INSERT INTO vuln_claimed_match (ecosystem, advisory_id, name, kind)
    SELECT sqlc.arg(ecosystem)::text, l.advisory_id, l.name, l.kind FROM live l
    ON CONFLICT (ecosystem, advisory_id, name) DO NOTHING
    RETURNING advisory_id
)
SELECT COALESCE((SELECT c.name FROM claimed c), '')::text AS name,
       COALESCE((SELECT array_agg(l.advisory_id) FROM live l), '{}')::text[] AS advisory_ids,
       COALESCE((SELECT array_agg(l.kind) FROM live l), '{}')::text[] AS kinds,
       COALESCE((SELECT array_agg(i.advisory_id) FROM ins i), '{}')::text[] AS inserted,
       EXISTS (SELECT 1 FROM vuln_claimed_match m JOIN claimed c ON m.name = c.name
                WHERE m.ecosystem = sqlc.arg(ecosystem)::text
                  AND NOT EXISTS (SELECT 1 FROM live l WHERE l.advisory_id = m.advisory_id))::boolean AS stale;

-- name: VulnDeleteClaimedMatches :exec
-- Undoes the rows VulnClaimedMatchesForItem inserted for a name the claims rule does not make internal, or whose advisories the
-- evaluation read otherwise (Q-VULN-384): they were new in the transaction, so removing them leaves the table as it was.
DELETE FROM vuln_claimed_match
 WHERE ecosystem = sqlc.arg(ecosystem)::text AND name = sqlc.arg(name)::text AND advisory_id = ANY(sqlc.arg(ids)::text[]);

-- name: VulnSourceFullEvaluations :many
-- The ecosystems whose full evaluation is requested (Q-VULN-18), with the value of the request.
SELECT ecosystem::text AS ecosystem, (extract(epoch FROM full_evaluation_requested_at) * 1000000)::bigint AS requested_us
  FROM vuln_source_state
 WHERE source = 'osv' AND full_evaluation_requested_at IS NOT NULL
 ORDER BY ecosystem;

-- name: VulnClearFullEvaluation :execrows
-- Clears the request only when it still holds the value read at the run's start: a request that arrived during the run stays.
UPDATE vuln_source_state
   SET full_evaluation_requested_at = NULL
 WHERE source = 'osv' AND ecosystem = sqlc.arg(ecosystem)::text
   AND (extract(epoch FROM full_evaluation_requested_at) * 1000000)::bigint = sqlc.arg(requested_us)::bigint;

-- name: VulnDataComplete :one
-- Whether the ecosystem's advisory data has been imported completely (R-VULN-011: no evaluation resolves a finding before). The
-- evaluation reads VulnDataGate; this statement is the plain fact, for the tests that arrange the state.
SELECT EXISTS (SELECT 1 FROM vuln_source_state WHERE source = 'osv' AND ecosystem = sqlc.arg(ecosystem)::text AND state = 'complete')::boolean;

-- name: VulnDataGate :one
-- The two facts about an ecosystem's advisory data that a commit's evaluation needs in one read: whether it is complete (R-VULN-011)
-- and whether the installation was restored and the ecosystem has not synced since (Q-VULN-132). A missing row is neither.
SELECT COALESCE(bool_or(s.state = 'complete'), false)::boolean AS complete,
       COALESCE(bool_or(r.restored_at IS NOT NULL AND (s.synced_at IS NULL OR s.synced_at < r.restored_at)), false)::boolean AS not_synced_since_restore
  FROM vuln_source_state s
  LEFT JOIN (SELECT (value #>> '{}')::timestamptz AS restored_at FROM system_state WHERE key = 'restored_at') r ON true
 WHERE s.source = 'osv' AND s.ecosystem = sqlc.arg(ecosystem)::text;

-- name: VulnPendingCount :one
-- The queued advisories of the ecosystems this build evaluates: a row of another ecosystem stays for a build that has its adapter.
SELECT count(*)::bigint FROM vuln_pending_evaluation WHERE ecosystem = ANY(sqlc.arg(ecosystems)::text[]);

-- name: VulnPendingBatch :many
SELECT ecosystem::text AS ecosystem, advisory_id::text AS advisory_id, (extract(epoch FROM enqueued_at) * 1000000)::bigint AS enqueued_us
  FROM vuln_pending_evaluation
 WHERE ecosystem = ANY(sqlc.arg(ecosystems)::text[])
 ORDER BY enqueued_at, ecosystem, advisory_id
 LIMIT sqlc.arg(max_rows)::int;

-- name: VulnDeletePending :exec
-- Deletes the rows of a batch that still hold the enqueue time read with them: an advisory that changed again meanwhile stays
-- queued.
DELETE FROM vuln_pending_evaluation p
 USING (SELECT unnest(sqlc.arg(ecosystems)::text[]) AS ecosystem, unnest(sqlc.arg(ids)::text[]) AS advisory_id,
               unnest(sqlc.arg(enqueued_us)::bigint[]) AS enqueued_us) d
 WHERE p.ecosystem = d.ecosystem AND p.advisory_id = d.advisory_id
   AND (extract(epoch FROM p.enqueued_at) * 1000000)::bigint = d.enqueued_us;

-- name: VulnGroupNames :many
-- The names the alias groups of the advisories name now: the affected entries of every record of each group.
SELECT DISTINCT a.name::text AS name
  FROM vuln_advisory v
  JOIN vuln_advisory g ON g.ecosystem = v.ecosystem AND g.canonical_id = v.canonical_id
  JOIN vuln_affected a ON a.ecosystem = g.ecosystem AND a.advisory_id = g.id
 WHERE v.ecosystem = sqlc.arg(ecosystem)::text AND v.id = ANY(sqlc.arg(ids)::text[]);

-- name: VulnCanonicalOfRecords :many
-- The canonical identifier of the records of the ids, to read what a queued advisory stood for.
SELECT id::text AS id, canonical_id::text AS canonical_id
  FROM vuln_advisory
 WHERE ecosystem = sqlc.arg(ecosystem)::text AND id = ANY(sqlc.arg(ids)::text[]);

-- name: VulnFindingNamesForAdvisories :many
-- The names that findings of the advisories (canonical identifiers) exist for: names an advisory named before.
SELECT DISTINCT package_name::text AS name
  FROM vuln_finding
 WHERE ecosystem = sqlc.arg(ecosystem)::text AND advisory_id = ANY(sqlc.arg(ids)::text[]);

-- name: VulnRekeyTargets :many
-- Where an advisory identifier that a finding carries has gone: the canonical identifier of the record that is, or aliases, the
-- identifier now (R-VULN-006: the canonical identifier of a group is recomputed, and the findings follow it).
SELECT v.id::text AS id, v.canonical_id::text AS canonical_id, v.aliases::text[] AS aliases
  FROM vuln_advisory v
 WHERE v.ecosystem = sqlc.arg(ecosystem)::text
   AND (v.id = ANY(sqlc.arg(ids)::text[]) OR v.aliases && sqlc.arg(ids)::text[]);

-- name: VulnClaimHolders :many
-- The namespace claims of the local repositories of a format that can cover a name, with the holder's scanning inputs, read in the
-- transaction of a commit: the claims rule of R-VULN-010 must not take a second connection while the commit holds one. It reads the
-- name's exact claim by the primary key and the manual claims by namespace_claims_manual, and no other automatic claim (Q-REPO-747,
-- Q-VULN-24480): a statement that asks which claims cover a name takes these two arms, LATERAL to the repository, which keeps the
-- planner from reading either index as a whole. The prefilter of the manual ones only narrows
-- (a literal prefix of the name); a manual pattern with an escape is always returned, and the caller matches every row with the
-- pattern semantics of the claim index. The key is the qualified name <project>/<key>.
-- shares_virtual says whether the holder is an effective member of a virtual repository of the format that the repository repo_id, the
-- evaluated one, is an effective member of (R-REPO-018, as ListOtherClaims reads it): where a claim of scope members is in effect.
WITH RECURSIVE up(virtual_id) AS (
    SELECT m.virtual_id FROM virtual_members m WHERE m.member_id = sqlc.arg(repo_id)::bigint
  UNION
    SELECT m.virtual_id FROM virtual_members m JOIN up ON up.virtual_id = m.member_id
), sharing(id) AS (
    SELECT u.virtual_id FROM up u JOIN repositories v ON v.id = u.virtual_id AND v.format = sqlc.arg(format)::text
  UNION
    SELECT m.member_id FROM sharing s JOIN virtual_members m ON m.virtual_id = s.id
)
SELECT c.repo_id::bigint AS repo_id, (rp.key || '/' || r.key)::text AS key, r.config::text AS config,
       c.pattern::text AS pattern, c.scope::text AS scope, c.source::text AS source,
       (c.repo_id IN (SELECT s.id FROM sharing s))::boolean AS shares_virtual
  FROM repositories r
  JOIN project rp ON rp.id = r.project_id
 CROSS JOIN LATERAL (
    SELECT x.repo_id, x.pattern, x.scope, x.source FROM namespace_claims x
     WHERE x.repo_id = r.id AND x.pattern = claim_exact(sqlc.arg(name)::text)
    UNION ALL
    SELECT m.repo_id, m.pattern, m.scope, m.source FROM namespace_claims m
     WHERE m.repo_id = r.id AND m.source = 'manual' AND m.pattern <> claim_exact(sqlc.arg(name)::text)
       AND (position(chr(92) IN m.pattern) > 0
            OR (right(m.pattern, 1) = '*' AND starts_with(sqlc.arg(name)::text, rtrim(m.pattern, '*'))))) c
 WHERE r.format = sqlc.arg(format)::text AND r.class = 'local';

-- name: VulnClaimHoldersForItem :many
-- VulnClaimHolders for the name of an item (the commit hook, Q-VULN-82): the same two arms, with the name read from the item.
-- trash: the item is the one the hook commits; VulnItemVersion is the one liveness check.
WITH RECURSIVE up(virtual_id) AS (
    SELECT m.virtual_id FROM virtual_members m WHERE m.member_id = sqlc.arg(repo_id)::bigint
  UNION
    SELECT m.virtual_id FROM virtual_members m JOIN up ON up.virtual_id = m.member_id
), sharing(id) AS (
    SELECT u.virtual_id FROM up u JOIN repositories v ON v.id = u.virtual_id AND v.format = sqlc.arg(format)::text
  UNION
    SELECT m.member_id FROM sharing s JOIN virtual_members m ON m.virtual_id = s.id
)
SELECT c.repo_id::bigint AS repo_id, (rp.key || '/' || r.key)::text AS key, r.config::text AS config,
       c.pattern::text AS pattern, c.scope::text AS scope, c.source::text AS source,
       (c.repo_id IN (SELECT s.id FROM sharing s))::boolean AS shares_virtual
  FROM repositories r
  JOIN project rp ON rp.id = r.project_id
 CROSS JOIN (SELECT p.name AS name FROM items i
               JOIN package_versions pv ON pv.id = i.version_id
               JOIN packages p ON p.id = pv.package_id
              WHERE i.id = sqlc.arg(item_id)::bigint) AS n
 CROSS JOIN LATERAL (
    SELECT x.repo_id, x.pattern, x.scope, x.source FROM namespace_claims x
     WHERE x.repo_id = r.id AND x.pattern = claim_exact(n.name)
    UNION ALL
    SELECT m.repo_id, m.pattern, m.scope, m.source FROM namespace_claims m
     WHERE m.repo_id = r.id AND m.source = 'manual' AND m.pattern <> claim_exact(n.name)
       AND (position(chr(92) IN m.pattern) > 0
            OR (right(m.pattern, 1) = '*' AND starts_with(n.name, rtrim(m.pattern, '*'))))) c
 WHERE r.format = sqlc.arg(format)::text AND r.class = 'local';

-- name: VulnRepositoryInputs :many
-- The scanning inputs of a repository, read from the row and not from a replica's snapshot, so that a rescan sees a change
-- committed just before it ran (R-VULN-011): the document as text.
-- key is the qualified name, project and repository: the form the events and the journal entries of the evaluation carry.
SELECT r.id::bigint AS id, (p.key || '/' || r.key)::text AS key, r.class::text AS class, r.format::text AS format,
       r.lifecycle::text AS lifecycle, r.config::text AS config
  FROM repositories r
  JOIN project p ON p.id = r.project_id
 WHERE r.id = sqlc.arg(id)::bigint;
