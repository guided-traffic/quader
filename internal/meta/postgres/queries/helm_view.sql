-- The Helm side of the package view and of a version's facts (internal/formatdata/helm/facts.go; formats/helm.md R-HELM-012, R-HELM-021,
-- R-HELM-022): what the screens read of a chart version, its search, its deprecation set through the platform, and the attributes the
-- task describe reads the runtime and the dependencies from again. A version's attributes are the facts of its Chart.yaml as uploaded
-- (chart.Metadata); helm_versions.chart is what the index writes of it, the same facts with `deprecated` set or cleared through the
-- platform (Q-HELM-32), so that the index, rendered from that table alone, writes the flag either way.

-- name: HelmVersionAttributes :many
-- The attributes of the given versions, the facts of their Chart.yaml.
SELECT pv.id, COALESCE(pv.attributes, '{}'::jsonb)::text AS attributes
  FROM package_versions pv
 WHERE pv.id = ANY(sqlc.arg(ids)::bigint[]);

-- name: HelmViewVersions :many
-- What the screens show of the given versions: the facts of Chart.yaml, the archive (the lead item while it is not in the trash),
-- whether the index writes the version deprecated (the version's row) and, with with_files, the README and values read from the archive
-- once (the row's chart_files, Q-HELM-42; NULL while unread): a version's page asks for them, a list does not.
SELECT pv.id,
       COALESCE(pv.attributes, '{}'::jsonb)::text AS chart,
       COALESCE(i.path, '')::text AS path,
       COALESCE(i.blob_sha256, ''::bytea)::bytea AS sha256,
       COALESCE(i.size, 0)::bigint AS size,
       COALESCE(hv.chart -> 'deprecated' = 'true'::jsonb, false)::boolean AS deprecated,
       (CASE WHEN sqlc.arg(with_files)::boolean AND hv.sha256 = i.blob_sha256 THEN hv.chart_files END)::jsonb AS chart_files
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
  LEFT JOIN items i ON i.id = pv.lead_item_id AND i.trashed_at IS NULL
  LEFT JOIN helm_versions hv ON hv.repo_id = p.repo_id AND hv.name = p.name COLLATE "C" AND hv.version = pv.version COLLATE "C"
 WHERE pv.id = ANY(sqlc.arg(ids)::bigint[]);

-- name: HelmViewFind :many
-- Versions of the given Helm repositories (qualified names, <project>/<key>) whose description contains the text in any case (text is
-- textfold.Pattern of it, Q-HA-511) or whose keywords hold the keyword; one of text and keyword is set. At most max_rows rows; the caller
-- asks for one more than it accepts and intersects the ids with what the subject may read.
SELECT pv.id
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
  JOIN repositories r ON r.id = p.repo_id
  JOIN project rp ON rp.id = r.project_id
 WHERE pv.trashed_at IS NULL AND r.format = 'helm'
   AND (rp.key || '/' || r.key) = ANY(sqlc.arg(repos)::text[])
   AND ((sqlc.arg(text)::text <> '' AND COALESCE(pv.attributes ->> 'description', '') ~ sqlc.arg(text)::text)
     OR (sqlc.arg(keyword)::text <> '' AND jsonb_typeof(pv.attributes -> 'keywords') = 'array'
         AND (pv.attributes -> 'keywords') @> to_jsonb(sqlc.arg(keyword)::text)))
 ORDER BY pv.id
 LIMIT sqlc.arg(max_rows)::int;

-- name: HelmViewDeprecated :many
-- The versions of the given Helm repositories that are deprecated, by their Chart.yaml or through the platform (R-API-085), at most
-- max_rows; the caller intersects them with what the subject may read.
SELECT pv.id
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
  JOIN repositories r ON r.id = p.repo_id
  JOIN project rp ON rp.id = r.project_id
  LEFT JOIN helm_versions hv ON hv.repo_id = p.repo_id AND hv.name = p.name COLLATE "C" AND hv.version = pv.version COLLATE "C"
 WHERE pv.trashed_at IS NULL AND r.format = 'helm'
   AND (rp.key || '/' || r.key) = ANY(sqlc.arg(repos)::text[])
   AND (pv.attributes -> 'deprecated' = 'true'::jsonb OR COALESCE(hv.chart -> 'deprecated' = 'true'::jsonb, false))
 ORDER BY pv.id
 LIMIT sqlc.arg(max_rows)::int;

-- name: HelmSetDeprecation :execrows
-- Sets or clears `deprecated` of what the index writes of a live version; a row that says it already is not written.
UPDATE helm_versions
   SET chart = CASE WHEN sqlc.arg(deprecated)::boolean THEN chart || '{"deprecated": true}'::jsonb ELSE chart - 'deprecated' END
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text AND state = 'live'
   AND COALESCE(chart -> 'deprecated' = 'true'::jsonb, false) <> sqlc.arg(deprecated)::boolean;
