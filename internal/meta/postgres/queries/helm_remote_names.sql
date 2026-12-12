-- A Helm remote's charts by name (internal/formatdata/helm; formats/helm.md R-HELM-014 to R-HELM-016): the names of the upstream's index
-- for the mirror and the search, and whether a remote serves a name for the shadowing check. Names compare byte for byte, as Helm's do.

-- name: HelmRemoteChartNames :many
-- At most lim names of the upstream's index after after, by name (the primary key's order): a page of a mirror's listing.
SELECT DISTINCT name
FROM helm_remote_entries
WHERE repo_id = sqlc.arg(repo_id)::bigint AND name > sqlc.arg(after)::text COLLATE "C"
ORDER BY name
LIMIT sqlc.arg(lim)::int;

-- name: HelmRemoteSearch :many
-- At most lim names after after, by name, of the charts with a version whose name, description or keywords (whose name alone with
-- names_only) match every pattern: the upstream catalogue's search over a remote's index (R-HELM-014). A pattern is a word as
-- textfold.Pattern writes it, so the case is folded by Quader and every character of the word is a literal (R-HA-013).
SELECT DISTINCT e.name
FROM helm_remote_entries e
WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.name > sqlc.arg(after)::text COLLATE "C"
  AND NOT EXISTS (
      SELECT 1 FROM unnest(sqlc.arg(patterns)::text[]) AS w(pattern)
      WHERE e.name !~ w.pattern
        AND (sqlc.arg(names_only)::boolean
             OR (COALESCE(e.chart->>'description', '') !~ w.pattern
                 AND COALESCE(e.chart->>'keywords', '') !~ w.pattern)))
ORDER BY e.name
LIMIT sqlc.arg(lim)::int;

-- name: HelmRemoteServesName :one
-- Whether a remote serves a chart: its upstream index lists the name or the remote holds a live version of it (R-REPO-029); known is
-- false while the remote holds no upstream index (the shadowing check, R-HELM-015).
SELECT (EXISTS (SELECT 1 FROM helm_remote_entries WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text)
        OR EXISTS (SELECT 1 FROM helm_versions
                   WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND state = 'live'))::boolean AS served,
       EXISTS (SELECT 1 FROM remote_cache_entries
               WHERE repo_id = sqlc.arg(repo_id)::bigint AND path = 'index.yaml' AND variant = '' AND kind = 'metadata')::boolean AS known;
