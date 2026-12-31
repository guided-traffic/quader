-- The pub side of the package view and of a version's facts (internal/formatdata/pub/facts.go; formats/pub.md R-PUB-021, R-PUB-026): what
-- the screens read of a version, its search, and the pubspecs the task describe reads the dependencies from again. A generic version meets
-- its row by the repository, the name's fold and the version as written; the fold is Go's (names.Fold, R-HA-013), passed beside each id.

-- name: PubViewVersions :many
-- What the screens show of the given versions, each id with its name's fold: the live row's pubspec, SHA-256, size and retraction, the
-- package's spelling and discontinuation, whether the archive kept a README, and with texts the README, the CHANGELOG and the license file
-- (a version's page asks for them, a list does not), and the build hooks the version's attributes name. A version without a live row is absent.
SELECT pv.id, pk.name, pk.discontinued, pk.replaced_by, v.version, v.sha256, v.size, v.pubspec, v.retracted, v.retract_reason,
       (v.readme IS NOT NULL AND v.readme_size > 0)::boolean AS has_readme,
       v.readme_name, (CASE WHEN sqlc.arg(texts)::boolean THEN v.readme END)::bytea AS readme, v.readme_size, v.readme_cut,
       v.changelog_name, (CASE WHEN sqlc.arg(texts)::boolean THEN v.changelog END)::bytea AS changelog, v.changelog_size,
       v.changelog_cut,
       v.license_name, (CASE WHEN sqlc.arg(texts)::boolean THEN v.license END)::bytea AS license, v.license_size, v.license_cut,
       (pv.attributes -> 'hooks')::jsonb AS hooks
  FROM (SELECT unnest(sqlc.arg(ids)::bigint[]) AS id, unnest(sqlc.arg(folds)::text[]) AS fold) w
  JOIN package_versions pv ON pv.id = w.id
  JOIN packages p ON p.id = pv.package_id
  JOIN pub_packages pk ON pk.repo_id = p.repo_id AND pk.name_fold = w.fold
  JOIN pub_versions v ON v.repo_id = pk.repo_id AND v.name_fold = pk.name_fold AND v.version = pv.version COLLATE "C"
 WHERE v.state = 'live';

-- name: PubVersionNames :many
-- The package names of the given versions, which the task describe folds before it reads their pubspecs.
SELECT pv.id, p.name
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
 WHERE pv.id = ANY(sqlc.arg(ids)::bigint[]);

-- name: PubVersionPubspecs :many
-- The pubspecs of the given versions' live rows, each id with its name's fold, for the task describe's reading of their dependencies
-- (R-API-086). A version without a live row is absent.
SELECT pv.id, v.pubspec
  FROM (SELECT unnest(sqlc.arg(ids)::bigint[]) AS id, unnest(sqlc.arg(folds)::text[]) AS fold) w
  JOIN package_versions pv ON pv.id = w.id
  JOIN packages p ON p.id = pv.package_id
  JOIN pub_versions v ON v.repo_id = p.repo_id AND v.name_fold = w.fold AND v.version = pv.version COLLATE "C"
 WHERE v.state = 'live';

-- name: PubViewFind :many
-- Versions of the given pub repositories (qualified names, <project>/<key>) whose description contains the text in any case (text is
-- textfold.Pattern of it, Q-HA-511) or whose topics hold the topic; one of text and topic is set (R-PUB-026, R-API-062). The description
-- and the topics are the version's attributes, which its publish or fill wrote from its pubspec. At most max_rows rows; the caller asks
-- for one more than it accepts and intersects the ids with what the subject may read.
SELECT pv.id
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
  JOIN repositories r ON r.id = p.repo_id
  JOIN project rp ON rp.id = r.project_id
 WHERE pv.trashed_at IS NULL AND r.format = 'pub'
   AND (rp.key || '/' || r.key) = ANY(sqlc.arg(repos)::text[])
   AND ((sqlc.arg(text)::text <> '' AND COALESCE(pv.attributes ->> 'description', '') ~ sqlc.arg(text)::text)
     OR (sqlc.arg(topic)::text <> '' AND jsonb_typeof(pv.attributes -> 'topics') = 'array'
         AND (pv.attributes -> 'topics') @> to_jsonb(sqlc.arg(topic)::text)))
 ORDER BY pv.id
 LIMIT sqlc.arg(max_rows)::int;
