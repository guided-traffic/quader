-- The statements of a Helm remote (internal/formatdata/helm; formats/helm.md R-HELM-013, Q-HELM-13): the rows of the upstream's index,
-- written by the fill of `index.yaml` where an entry changed, and the remote's index read from them and from the versions the remote
-- stored. A digest travels as bytea, "" for none; a time as RFC 3339 text, "" for none; the chart's facts as JSON text.

-- name: HelmRemoteEntrySums :many
-- The rows of a remote's upstream index, each by the SHA-256 of what it holds: what a fill compares the upstream's entries with.
SELECT name, version, entry_sha256
FROM helm_remote_entries
WHERE repo_id = sqlc.arg(repo_id)::bigint;

-- name: HelmRemotePutEntries :exec
-- Writes the entries that changed, one statement for a batch of them.
INSERT INTO helm_remote_entries (repo_id, name, version, display_version, sha256, created, chart, entry_sha256)
SELECT sqlc.arg(repo_id)::bigint, (sqlc.arg(names)::text[])[i], (sqlc.arg(versions)::text[])[i],
       (sqlc.arg(display_versions)::text[])[i], NULLIF((sqlc.arg(sha256s)::bytea[])[i], ''::bytea),
       NULLIF((sqlc.arg(createds)::text[])[i], '')::timestamptz, (sqlc.arg(charts)::text[])[i]::jsonb,
       (sqlc.arg(entry_sha256s)::bytea[])[i]
  FROM generate_series(1, cardinality(sqlc.arg(names)::text[])) AS i
ON CONFLICT (repo_id, name, version) DO UPDATE
   SET display_version = EXCLUDED.display_version, sha256 = EXCLUDED.sha256, created = EXCLUDED.created, chart = EXCLUDED.chart,
       entry_sha256 = EXCLUDED.entry_sha256;

-- name: HelmRemoteDropEntries :execrows
-- Deletes the entries the upstream no longer lists, one statement for a batch of them.
DELETE FROM helm_remote_entries e
 USING generate_series(1, cardinality(sqlc.arg(names)::text[])) AS i
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.name = (sqlc.arg(names)::text[])[i] AND e.version = (sqlc.arg(versions)::text[])[i];

-- name: HelmRemoteEntry :many
-- The row of one version of the upstream's index: what the fill of its archive records and what BeforeArtifact holds it to.
SELECT display_version, sha256, created, chart
FROM helm_remote_entries
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text;

-- name: HelmRemoteChartEntries :many
-- The rows of one chart of the upstream's index: what the upstream catalogue's lookup lists (R-HELM-014).
SELECT version, display_version, sha256, created, chart
FROM helm_remote_entries
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text
ORDER BY version;

-- name: HelmRemoteIndexRows :many
-- The rows of a remote's index (R-HELM-013) with the revision they were read at, in one statement and so one snapshot: no row for a
-- remote without a revision; one row without a version for one with neither entries nor stored versions; else one row per version the
-- upstream lists or the remote stored (R-REPO-029), by chart name byte for byte. A stored version is listed as stored: its digest, its
-- version as written and its facts; created is the entry's, else the time of the fill, NULL for neither. Read as the rows arrive through
-- HelmRemoteIndexRowsSQL.
WITH rev AS (
    SELECT revision, changed_at FROM helm_index_revisions WHERE repo_id = sqlc.arg(repo_id)::bigint
), listed AS (
    SELECT e.name, e.version, COALESCE(v.display_version, e.display_version) AS display_version, COALESCE(v.sha256, e.sha256) AS sha256,
           COALESCE(v.chart, e.chart) AS chart, COALESCE(e.created, v.uploaded_at) AS created
    FROM helm_remote_entries e
    LEFT JOIN helm_versions v ON v.repo_id = e.repo_id AND v.name = e.name AND v.version = e.version AND v.state = 'live'
    WHERE e.repo_id = sqlc.arg(repo_id)::bigint
    UNION ALL
    SELECT v.name, v.version, v.display_version, v.sha256, v.chart, v.uploaded_at
    FROM helm_versions v
    WHERE v.repo_id = sqlc.arg(repo_id)::bigint AND v.state = 'live'
      AND NOT EXISTS (SELECT 1 FROM helm_remote_entries e WHERE e.repo_id = v.repo_id AND e.name = v.name AND e.version = v.version)
)
SELECT rev.revision, rev.changed_at, l.name, l.display_version, l.sha256, l.chart, l.created
FROM rev
LEFT JOIN listed l ON true
ORDER BY l.name, l.version;

-- name: BackupHelmDeleteRemoteRows :exec
-- The rows of one Helm remote after its cache was emptied (R-BAK-008): the upstream index's entries and the versions' rows, whose
-- tombstones the erase left: a remote keeps no tombstone, so an archive the upstream still lists is fetched again.
WITH entries AS (
    DELETE FROM helm_remote_entries WHERE repo_id = sqlc.arg(repo_id)::bigint
)
DELETE FROM helm_versions WHERE repo_id = sqlc.arg(repo_id)::bigint;
