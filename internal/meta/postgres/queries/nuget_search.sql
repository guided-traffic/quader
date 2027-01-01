-- The search of the NuGet format's local repositories (internal/formatdata/nuget/search.go;
-- R-NUGET-010). A package matches by its latest visible version: the highest listed,
-- untrashed version that the request's pre-release and SemVer 2.0.0 filters leave
-- (R-NUGET-004), picked by DISTINCT ON over the index nuget_version_latest. The terms and
-- the type are tested against that row alone, so the metadata that matches is the metadata
-- the result shows.
--
-- The terms travel as one JSON array (sqlc has no multi-array unnest), each
-- {"field", "value", "tsq", "tsq_id", "sim"}: value is the folded text of the term, tsq a
-- text of prefix words joined by the phrase operator, tsq_id the same limited
-- to weight A, the ID tokens of search_doc, and sim the regular expression of an ID that holds
-- a word of the vocabulary like the term as a whole word (SearchSimilarWords,
-- textfold.WholeWords; Q-NUGET-180), '' for a term without similar words. An empty tsq is a
-- term without a word (only punctuation); the substring test on the ID still serves it. tsq
-- and tsq_id are read once per term by prefix_tsquery (00287) with the parser that built the
-- vectors, so a word it splits (00e3f8 into 00e3 and f8) is split alike on both sides, its parts
-- a phrase whose last alone is a prefix (Q-NUGET-198, Q-NPM-124).
--
-- A free-text term matches when the ID contains it, or search_doc has the words as ID
-- token prefixes, title, tags, authors, summary or description (Q-NUGET-12, Q-NUGET-46), or
-- the ID holds a word like it (sim). A field term reads the same field of search_fields, the
-- folded words of the metadata's fields; search_doc is built of folded words too (Q-HA-511).
-- 'owner' and any other field match nothing: a local package has no owners to match
-- (Q-NUGET-46).
--
-- The rank is the best tier over the free-text terms: the ID equals the term (0), the ID
-- starts with it (1), the ID contains it or has an ID token that starts with it (2), any
-- other field (3), a similar word of the ID (4). A query without a free-text term ranks every
-- package 3, which is the order of an empty query: lower_id (R-NUGET-010; the downloads of
-- R-STOR-015 are 0 until they ship). Ties break by lower_id in byte order (COLLATE "C"), so a
-- page is stable and the order does not depend on the collation of the installation's database.
--
-- The field 'name' is autocomplete's (R-NUGET-011, Q-NUGET-172), never a field of the query
-- syntax: it reads the ID alone. It matches when the ID contains the word, has an ID token that
-- starts with it or holds a word like it (sim), and ranks the ID equal to the word (0), the ID
-- starting with it (1), an ID token starting with it (2), the word inside the ID (3), a similar
-- word (4). An autocomplete request holds 'name' terms only, so its order is that rank, then
-- lower_id.
--
-- sim needs no index of this file's: the statements read the latest row of every package of
-- the repository anyway, and the words like the term come from search_words_trgm (00214).

-- name: NuGetSearchCount :one
-- How many packages match (totalHits for a caller who reads the repository whole).
WITH terms AS MATERIALIZED (
    SELECT e ->> 'field' AS field, e ->> 'value' AS value, prefix_tsquery(e ->> 'tsq') AS tsq,
           prefix_tsquery(e ->> 'tsq_id') AS tsq_id, NULLIF(e ->> 'sim', '') AS sim
      FROM jsonb_array_elements(sqlc.arg(terms)::text::jsonb) AS e
), latest AS (
    SELECT DISTINCT ON (nv.lower_id)
           nv.lower_id, nv.package_types, nv.search_doc, nv.metadata, nv.search_fields
      FROM nuget_version nv
      JOIN package_versions pv ON pv.id = nv.version_id
     WHERE nv.repository_id = sqlc.arg(repository_id)::bigint
       AND nv.listed AND pv.trashed_at IS NULL
       AND (sqlc.arg(prerelease)::boolean OR NOT nv.is_prerelease)
       AND (sqlc.arg(semver2)::boolean OR NOT nv.is_semver2)
     ORDER BY nv.lower_id, nv.sort_key DESC
)
SELECT count(*)::bigint AS total
  FROM latest l
 WHERE (sqlc.arg(package_type)::text = '' OR sqlc.arg(package_type)::text = ANY (l.package_types))
   AND NOT EXISTS (
       SELECT 1 FROM terms t
        WHERE NOT COALESCE(CASE t.field
              WHEN '' THEN strpos(l.lower_id, t.value) > 0 OR l.search_doc @@ t.tsq OR l.lower_id ~ t.sim
              WHEN 'id' THEN strpos(l.lower_id, t.value) > 0
              WHEN 'name' THEN strpos(l.lower_id, t.value) > 0 OR COALESCE(l.search_doc @@ t.tsq_id, false) OR l.lower_id ~ t.sim
              WHEN 'packageid' THEN l.lower_id = t.value
              WHEN 'version' THEN t.value <> '' AND EXISTS (
                   SELECT 1 FROM nuget_version v JOIN package_versions p ON p.id = v.version_id
                    WHERE v.repository_id = sqlc.arg(repository_id)::bigint AND v.lower_id = l.lower_id
                      AND v.listed AND p.trashed_at IS NULL AND p.version = t.value
                      AND (sqlc.arg(prerelease)::boolean OR NOT v.is_prerelease)
                      AND (sqlc.arg(semver2)::boolean OR NOT v.is_semver2))
              WHEN 'title' THEN to_tsvector('simple', COALESCE(l.search_fields ->> 'title', '')) @@ t.tsq
              WHEN 'tags' THEN to_tsvector('simple', COALESCE(l.search_fields ->> 'tags', '')) @@ t.tsq
              WHEN 'author' THEN to_tsvector('simple', COALESCE(l.search_fields ->> 'authors', '')) @@ t.tsq
              WHEN 'description' THEN to_tsvector('simple', COALESCE(l.search_fields ->> 'description', '')) @@ t.tsq
              WHEN 'summary' THEN to_tsvector('simple', COALESCE(l.search_fields ->> 'summary', '')) @@ t.tsq
              ELSE false
              END, false));

-- name: NuGetSearchPage :many
-- One page of the matches in rank order, each with its latest visible version, whose declared ID
-- is the ID a result shows (Q-NUGET-27250), and the
-- listed visible versions as one JSON array in ascending order. with_metadata false leaves
-- the metadata of the latest version out (the scan of a caller whose reads are decided row
-- by row needs the keys and the package types only).
WITH terms AS MATERIALIZED (
    SELECT e ->> 'field' AS field, e ->> 'value' AS value, prefix_tsquery(e ->> 'tsq') AS tsq,
           prefix_tsquery(e ->> 'tsq_id') AS tsq_id, NULLIF(e ->> 'sim', '') AS sim
      FROM jsonb_array_elements(sqlc.arg(terms)::text::jsonb) AS e
), latest AS (
    SELECT DISTINCT ON (nv.lower_id)
           nv.version_id, nv.lower_id, nv.declared_id, nv.sort_key, nv.package_types, nv.search_doc, nv.metadata, nv.search_fields,
           nv.is_prerelease, nv.is_semver2, nv.published_at, pv.version AS lower_version, pv.display_version, pv.upstream
      FROM nuget_version nv
      JOIN package_versions pv ON pv.id = nv.version_id
     WHERE nv.repository_id = sqlc.arg(repository_id)::bigint
       AND nv.listed AND pv.trashed_at IS NULL
       AND (sqlc.arg(prerelease)::boolean OR NOT nv.is_prerelease)
       AND (sqlc.arg(semver2)::boolean OR NOT nv.is_semver2)
     ORDER BY nv.lower_id, nv.sort_key DESC
), ranked AS (
    SELECT l.*,
           COALESCE((SELECT min(CASE
                          WHEN l.lower_id = t.value THEN 0
                          WHEN starts_with(l.lower_id, t.value) THEN 1
                          WHEN t.field = 'name' AND COALESCE(l.search_doc @@ t.tsq_id, false) THEN 2
                          WHEN strpos(l.lower_id, t.value) > 0 AND t.field = 'name' THEN 3
                          WHEN strpos(l.lower_id, t.value) > 0 OR COALESCE(l.search_doc @@ t.tsq_id, false) THEN 2
                          WHEN t.field = '' AND COALESCE(l.search_doc @@ t.tsq, false) THEN 3
                          WHEN COALESCE(l.lower_id ~ t.sim, false) THEN 4
                          ELSE 3 END)
                       FROM terms t WHERE t.field IN ('', 'name')), 3) AS tier
      FROM latest l
     WHERE (sqlc.arg(package_type)::text = '' OR sqlc.arg(package_type)::text = ANY (l.package_types))
       AND NOT EXISTS (
           SELECT 1 FROM terms t
            WHERE NOT COALESCE(CASE t.field
                  WHEN '' THEN strpos(l.lower_id, t.value) > 0 OR l.search_doc @@ t.tsq OR l.lower_id ~ t.sim
                  WHEN 'id' THEN strpos(l.lower_id, t.value) > 0
                  WHEN 'name' THEN strpos(l.lower_id, t.value) > 0 OR COALESCE(l.search_doc @@ t.tsq_id, false) OR l.lower_id ~ t.sim
                  WHEN 'packageid' THEN l.lower_id = t.value
                  WHEN 'version' THEN t.value <> '' AND EXISTS (
                       SELECT 1 FROM nuget_version v JOIN package_versions p ON p.id = v.version_id
                        WHERE v.repository_id = sqlc.arg(repository_id)::bigint AND v.lower_id = l.lower_id
                          AND v.listed AND p.trashed_at IS NULL AND p.version = t.value
                          AND (sqlc.arg(prerelease)::boolean OR NOT v.is_prerelease)
                          AND (sqlc.arg(semver2)::boolean OR NOT v.is_semver2))
                  WHEN 'title' THEN to_tsvector('simple', COALESCE(l.search_fields ->> 'title', '')) @@ t.tsq
                  WHEN 'tags' THEN to_tsvector('simple', COALESCE(l.search_fields ->> 'tags', '')) @@ t.tsq
                  WHEN 'author' THEN to_tsvector('simple', COALESCE(l.search_fields ->> 'authors', '')) @@ t.tsq
                  WHEN 'description' THEN to_tsvector('simple', COALESCE(l.search_fields ->> 'description', '')) @@ t.tsq
                  WHEN 'summary' THEN to_tsvector('simple', COALESCE(l.search_fields ->> 'summary', '')) @@ t.tsq
                  ELSE false
                  END, false))
     ORDER BY tier, l.lower_id COLLATE "C"
    OFFSET sqlc.arg(row_offset)::bigint LIMIT sqlc.arg(row_limit)::bigint
)
SELECT r.lower_id, r.declared_id, r.version_id, r.lower_version, r.display_version, r.is_prerelease, r.is_semver2,
       to_char(r.published_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"') AS published_at, r.package_types, r.upstream,
       CASE WHEN sqlc.arg(with_metadata)::boolean THEN r.metadata::text ELSE '' END::text AS metadata,
       (SELECT COALESCE(jsonb_agg(jsonb_build_object(
                   'id', v.version_id, 'lower', p.version, 'full', p.display_version, 'declared', v.declared_id,
                   'pre', v.is_prerelease, 'sv2', v.is_semver2, 'at', v.published_at, 'types', v.package_types)
                 ORDER BY v.sort_key), '[]'::jsonb)::text
          FROM nuget_version v JOIN package_versions p ON p.id = v.version_id
         WHERE v.repository_id = sqlc.arg(repository_id)::bigint AND v.lower_id = r.lower_id
           AND v.listed AND p.trashed_at IS NULL
           AND (sqlc.arg(prerelease)::boolean OR NOT v.is_prerelease)
           AND (sqlc.arg(semver2)::boolean OR NOT v.is_semver2))::text AS versions
  FROM ranked r
 ORDER BY r.tier, r.lower_id COLLATE "C";

-- name: NuGetSearchVersions :many
-- The packages holding the listed versions the caller was found to read: the full hit of
-- each, with Latest the highest of those versions and the versions array limited to them.
-- refs is a JSON array of {"lower_id", "lower_version"}. The filters of the query were
-- applied by the scan that produced the refs.
WITH want AS (
    SELECT e ->> 'lower_id' AS lower_id, e ->> 'lower_version' AS lower_version
      FROM jsonb_array_elements(sqlc.arg(refs)::text::jsonb) AS e
), picked AS (
    SELECT nv.version_id, nv.lower_id, nv.declared_id, nv.sort_key, nv.package_types, nv.metadata,
           nv.is_prerelease, nv.is_semver2, nv.published_at, pv.version AS lower_version, pv.display_version, pv.upstream
      FROM nuget_version nv
      JOIN package_versions pv ON pv.id = nv.version_id
      JOIN want w ON w.lower_id = nv.lower_id AND w.lower_version = pv.version
     WHERE nv.repository_id = sqlc.arg(repository_id)::bigint
       AND nv.listed AND pv.trashed_at IS NULL
), latest AS (
    SELECT DISTINCT ON (k.lower_id) k.*
      FROM picked k
     ORDER BY k.lower_id, k.sort_key DESC
)
SELECT l.lower_id, l.declared_id, l.version_id, l.lower_version, l.display_version, l.is_prerelease, l.is_semver2,
       to_char(l.published_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"') AS published_at, l.package_types, l.upstream, l.metadata::text AS metadata,
       (SELECT COALESCE(jsonb_agg(jsonb_build_object(
                   'id', k.version_id, 'lower', k.lower_version, 'full', k.display_version, 'declared', k.declared_id,
                   'pre', k.is_prerelease, 'sv2', k.is_semver2, 'at', k.published_at, 'types', k.package_types)
                 ORDER BY k.sort_key), '[]'::jsonb)::text
          FROM picked k WHERE k.lower_id = l.lower_id)::text AS versions
  FROM latest l
 ORDER BY l.lower_id;

-- name: NuGetSearchScan :many
-- The scan of a caller whose read is decided per version (Q-NUGET-45, Q-NUGET-74): the terms
-- are tested on the row of every listed visible version, not on the latest alone, because the
-- latest version may be one the caller cannot read. A package is a candidate when some version
-- satisfies every term but the version: terms, and every version: term names one of its listed
-- visible versions. Each element of versions carries tier, the rank of NuGetSearchPage that version
-- gives the package, null for one that does not satisfy every term but the version: terms; the
-- format then applies the text terms to the latest version the caller may read and the version:
-- terms to the versions the caller may read, so a hidden version decides neither whether a package
-- matches nor what is counted. A candidate has one row per tier of its versions, at that tier's
-- place in the order: the format keeps the row whose tier is that of the latest version the caller
-- may read, so a hidden version does not decide the place either (Q-NUGET-27240). Keys only:
-- the page is read afterwards with NuGetSearchVersions. With filtered, readable is the caller's
-- read compiled by the decision point (internal/rowfilter, api-and-ui.md Q-API-489) and the scan
-- holds only the versions readable_packages or row_readable (00193) allows, so it walks what the caller may read; the
-- format still asks the read scope about each, and decides the delivery rules of a remote.
WITH terms AS MATERIALIZED (
    SELECT e ->> 'field' AS field, e ->> 'value' AS value, prefix_tsquery(e ->> 'tsq') AS tsq,
           prefix_tsquery(e ->> 'tsq_id') AS tsq_id, NULLIF(e ->> 'sim', '') AS sim
      FROM jsonb_array_elements(sqlc.arg(terms)::text::jsonb) AS e
), visible AS (
    SELECT nv.version_id, nv.lower_id, nv.declared_id, nv.sort_key, nv.package_types,
           nv.is_prerelease, nv.is_semver2, nv.published_at, pv.version AS lower_version, pv.display_version,
           CASE WHEN NOT EXISTS (
               SELECT 1 FROM terms t
                WHERE t.field <> 'version' AND NOT COALESCE(CASE t.field
                      WHEN '' THEN strpos(nv.lower_id, t.value) > 0 OR nv.search_doc @@ t.tsq OR nv.lower_id ~ t.sim
                      WHEN 'id' THEN strpos(nv.lower_id, t.value) > 0
                      WHEN 'name' THEN strpos(nv.lower_id, t.value) > 0 OR COALESCE(nv.search_doc @@ t.tsq_id, false) OR nv.lower_id ~ t.sim
                      WHEN 'packageid' THEN nv.lower_id = t.value
                      WHEN 'title' THEN to_tsvector('simple', COALESCE(nv.search_fields ->> 'title', '')) @@ t.tsq
                      WHEN 'tags' THEN to_tsvector('simple', COALESCE(nv.search_fields ->> 'tags', '')) @@ t.tsq
                      WHEN 'author' THEN to_tsvector('simple', COALESCE(nv.search_fields ->> 'authors', '')) @@ t.tsq
                      WHEN 'description' THEN to_tsvector('simple', COALESCE(nv.search_fields ->> 'description', '')) @@ t.tsq
                      WHEN 'summary' THEN to_tsvector('simple', COALESCE(nv.search_fields ->> 'summary', '')) @@ t.tsq
                      ELSE false
                      END, false)) THEN
               COALESCE((SELECT min(CASE
                          WHEN nv.lower_id = t.value THEN 0
                          WHEN starts_with(nv.lower_id, t.value) THEN 1
                          WHEN t.field = 'name' AND COALESCE(nv.search_doc @@ t.tsq_id, false) THEN 2
                          WHEN strpos(nv.lower_id, t.value) > 0 AND t.field = 'name' THEN 3
                          WHEN strpos(nv.lower_id, t.value) > 0 OR COALESCE(nv.search_doc @@ t.tsq_id, false) THEN 2
                          WHEN t.field = '' AND COALESCE(nv.search_doc @@ t.tsq, false) THEN 3
                          WHEN COALESCE(nv.lower_id ~ t.sim, false) THEN 4
                          ELSE 3 END)
                       FROM terms t WHERE t.field IN ('', 'name')), 3) END AS tier
      FROM nuget_version nv
      JOIN package_versions pv ON pv.id = nv.version_id
     WHERE nv.repository_id = sqlc.arg(repository_id)::bigint
       AND nv.listed AND pv.trashed_at IS NULL
       AND (sqlc.arg(prerelease)::boolean OR NOT nv.is_prerelease)
       AND (sqlc.arg(semver2)::boolean OR NOT nv.is_semver2)
       AND (NOT sqlc.arg(filtered)::boolean
            OR pv.package_id IN (SELECT readable_packages(sqlc.arg(readable)::jsonb))
            OR (sqlc.arg(readable)::jsonb -> sqlc.arg(repository_id)::bigint::text ->> 'v' IS NOT NULL
                AND row_readable(sqlc.arg(repository_id)::bigint, nv.lower_id, pv.version, sqlc.arg(readable)::jsonb)))
), candidates AS (
    SELECT v.lower_id,
           array_agg(DISTINCT v.tier) FILTER (WHERE v.tier IS NOT NULL) AS tiers,
           array_agg(v.lower_version) AS lower_versions,
           jsonb_agg(jsonb_build_object(
               'id', v.version_id, 'lower', v.lower_version, 'full', v.display_version, 'declared', v.declared_id,
               'pre', v.is_prerelease, 'sv2', v.is_semver2, 'at', v.published_at, 'types', v.package_types, 'tier', v.tier)
             ORDER BY v.sort_key) AS versions
      FROM visible v
     GROUP BY v.lower_id
    HAVING bool_or(v.tier IS NOT NULL)
)
SELECT c.lower_id, r.tier::int AS tier, c.versions::text AS versions
  FROM candidates c CROSS JOIN LATERAL unnest(c.tiers) AS r(tier)
 WHERE NOT EXISTS (
       SELECT 1 FROM terms t
        WHERE t.field = 'version' AND (t.value = '' OR NOT (t.value = ANY (c.lower_versions))))
 ORDER BY r.tier, c.lower_id COLLATE "C"
OFFSET sqlc.arg(row_offset)::bigint LIMIT sqlc.arg(row_limit)::bigint;

-- name: NuGetSearchSettings :exec
-- The similarity of a similar word in a search's transaction (threshold, textfold.SimilarityThreshold), which the operator % of
-- SearchSimilarWords reads; set before the words of a term are read (Q-NUGET-180).
SELECT set_config('pg_trgm.similarity_threshold', sqlc.arg(threshold)::text, true);
