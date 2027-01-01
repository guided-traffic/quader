-- npm's search (internal/formatdata/npm/search.go; formats/npm.md R-NPM-037, Q-NPM-99, ADR-488). The words, the scope and the keywords
-- reach the database folded by Quader (internal/textfold, R-HA-013): the statements compare bytes they are given and fold nothing.
--
-- A query is tsq, a text of prefix words joined by & (empty for a query without a word: every package matches), read by prefix_tsquery
-- (00287) with the parser that built the vector, which splits 00e3f8 into 00e3 and f8 on both sides, the parts a phrase whose last
-- alone is a prefix (Q-NPM-115, Q-NPM-124); the subquery reads it once, not for every row. exact, the
-- free text as the client sent it (a name equal to it scores 1), scopes and keywords, the folded values of the qualifiers scope: and
-- keywords: (an empty array is no qualifier; a package matches one of the scopes and one of the keywords). The score is 1 for an exact
-- name or a query without a word, else ts_rank of the weighted vector normalized to rank/(rank+1), so below 1. The order is the score,
-- then the name in byte order (COLLATE "C"), so a page is stable and independent of the database's collation. total is the number of
-- matches before the page is cut (count over the window).
--
-- A local package is found by the version its latest tag names, when that version is neither trashed nor tombstoned: the statements read
-- package_versions and never a trashed row of it; they read no item. A remote's package is found by its stored document: the cache
-- entry of variant full, and while the repository refuses removed versions (with_gone false) only an entry the upstream still serves.

-- name: NPMSearchLocal :many
-- One page of the matches of a local repository: the name, the version latest names and whether it is a copy of an upstream's, the score
-- and the number of matches.
WITH q AS (
    SELECT (SELECT prefix_tsquery(NULLIF(sqlc.arg(tsq)::text, ''))) AS tsq
), hits AS (
    SELECT p.name, pv.version, pv.upstream,
           CASE WHEN q.tsq IS NULL OR p.name = sqlc.arg(exact)::text THEN 1
                ELSE ts_rank(n.search_vector, q.tsq, 32) END::float8 AS score
      FROM npm_packages n
      JOIN packages p ON p.id = n.package_id
      JOIN package_versions pv ON pv.package_id = p.id AND pv.version = n.dist_tags ->> 'latest' AND pv.trashed_at IS NULL
     CROSS JOIN q
     WHERE n.repo_id = sqlc.arg(repo_id)::bigint
       AND (q.tsq IS NULL OR n.search_vector @@ q.tsq)
       AND (cardinality(sqlc.arg(scopes)::text[]) = 0 OR n.search_scope = ANY (sqlc.arg(scopes)::text[]))
       AND (cardinality(sqlc.arg(keywords)::text[]) = 0 OR n.search_keywords && sqlc.arg(keywords)::text[])
       AND NOT EXISTS (SELECT 1 FROM npm_tombstones t WHERE t.repo_id = p.repo_id AND t.name = p.name AND t.version = pv.version)
)
SELECT h.name, h.version, h.upstream, h.score, count(*) OVER ()::bigint AS total
  FROM hits h
 ORDER BY h.score DESC, h.name COLLATE "C"
OFFSET sqlc.arg(row_offset)::bigint LIMIT sqlc.arg(row_limit)::bigint;

-- name: NPMSearchRemote :many
-- One page of the matches of a remote repository's stored documents, as NPMSearchLocal. A document is gone where the address the
-- repository has answered so (Q-REPO-206370).
WITH q AS (
    SELECT (SELECT prefix_tsquery(NULLIF(sqlc.arg(tsq)::text, ''))) AS tsq
), hits AS (
    SELECT n.name, n.search_hit ->> 'version' AS version,
           CASE WHEN q.tsq IS NULL OR n.name = sqlc.arg(exact)::text THEN 1
                ELSE ts_rank(n.search_vector, q.tsq, 32) END::float8 AS score
      FROM npm_remote_packages n
      JOIN remote_cache_entries e ON e.repo_id = n.repo_id AND e.path = n.name COLLATE "C" AND e.variant = 'full' AND e.kind = 'metadata'
     CROSS JOIN q
     WHERE n.repo_id = sqlc.arg(repo_id)::bigint
       AND n.search_hit IS NOT NULL
       AND (sqlc.arg(with_gone)::boolean OR e.upstream_gone_at IS NULL
            OR e.gone_remote_url IS DISTINCT FROM (SELECT r.config #>> '{remote,url}' FROM repositories r WHERE r.id = sqlc.arg(repo_id)::bigint))
       AND (q.tsq IS NULL OR n.search_vector @@ q.tsq)
       AND (cardinality(sqlc.arg(scopes)::text[]) = 0 OR n.search_scope = ANY (sqlc.arg(scopes)::text[]))
       AND (cardinality(sqlc.arg(keywords)::text[]) = 0 OR n.search_keywords && sqlc.arg(keywords)::text[])
)
SELECT h.name, COALESCE(h.version, '')::text AS version, h.score, count(*) OVER ()::bigint AS total
  FROM hits h
 ORDER BY h.score DESC, h.name COLLATE "C"
OFFSET sqlc.arg(row_offset)::bigint LIMIT sqlc.arg(row_limit)::bigint;

-- name: NPMSearchLocalHits :many
-- What the hits of a page show of local packages: the version latest names with its description, keywords (the manifest's JSON, a
-- list or a legacy string), date and publisher, and the distinct publishers of the versions the document holds (not trashed, not
-- tombstoned). A name whose latest version went since the page was cut yields no row.
SELECT p.name, pv.version,
       COALESCE(nv.manifest ->> 'description', '')::text AS description,
       COALESCE(nv.manifest -> 'keywords', 'null'::jsonb)::text AS keywords,
       to_char(nv.published_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.MS"Z"')::text AS published_at,
       COALESCE(nv.manifest -> '_npmUser' ->> 'name', '')::text AS publisher,
       (SELECT COALESCE(array_agg(DISTINCT u.name), '{}')
          FROM (SELECT v2.manifest -> '_npmUser' ->> 'name' AS name
                  FROM package_versions pv2
                  JOIN npm_versions v2 ON v2.version_id = pv2.id
                 WHERE pv2.package_id = p.id AND pv2.trashed_at IS NULL
                   AND NOT EXISTS (SELECT 1 FROM npm_tombstones t WHERE t.repo_id = p.repo_id AND t.name = p.name AND t.version = pv2.version)) u
         WHERE u.name IS NOT NULL AND u.name <> '')::text[] AS maintainers
  FROM npm_packages n
  JOIN packages p ON p.id = n.package_id
  JOIN package_versions pv ON pv.package_id = p.id AND pv.version = n.dist_tags ->> 'latest' AND pv.trashed_at IS NULL
  JOIN npm_versions nv ON nv.version_id = pv.id
 WHERE n.repo_id = sqlc.arg(repo_id)::bigint AND p.name = ANY (sqlc.arg(names)::text[])
   AND NOT EXISTS (SELECT 1 FROM npm_tombstones t WHERE t.repo_id = p.repo_id AND t.name = p.name AND t.version = pv.version);

-- name: NPMSearchRemoteHits :many
-- What the hits of a page show of a remote's stored documents: the record ApplyFill wrote.
SELECT n.name, n.search_hit::text AS hit
  FROM npm_remote_packages n
 WHERE n.repo_id = sqlc.arg(repo_id)::bigint AND n.name = ANY (sqlc.arg(names)::text[]) AND n.search_hit IS NOT NULL;

-- name: NPMSearchSource :many
-- The text a local package is found by: its name and the description and keywords of the version latest names, read in the
-- transaction of a write of its dist-tags, under the package's row lock. No version row (no latest, or a version without its npm row):
-- the name alone.
SELECT p.name,
       COALESCE(nv.manifest ->> 'description', '')::text AS description,
       COALESCE(nv.manifest -> 'keywords', 'null'::jsonb)::text AS keywords
  FROM packages p
  LEFT JOIN package_versions pv ON pv.package_id = p.id AND pv.version = sqlc.arg(latest)::text
  LEFT JOIN npm_versions nv ON nv.version_id = pv.id
 WHERE p.id = sqlc.arg(package_id)::bigint;

-- name: NPMSetSearch :exec
-- The search columns of a local package (ADR-488): the folded words of its name (weight A), keywords (B) and description (C), its folded
-- scope and keywords.
UPDATE npm_packages
   SET search_vector = setweight(to_tsvector('simple', sqlc.arg(name_words)::text), 'A')
                       || setweight(to_tsvector('simple', sqlc.arg(keyword_words)::text), 'B')
                       || setweight(to_tsvector('simple', sqlc.arg(description_words)::text), 'C'),
       search_scope = sqlc.arg(scope)::text,
       search_keywords = sqlc.arg(keywords)::text[]
 WHERE package_id = sqlc.arg(package_id)::bigint;

-- name: NPMSearchPending :many
-- Local packages whose search columns were never written (a step added them, or cleared them for a new fold), at most row_limit, with
-- the version their latest tag names: the fill of `quader migrate` (Q-HA-511).
SELECT n.package_id, COALESCE(n.dist_tags ->> 'latest', '')::text AS latest
  FROM npm_packages n
 WHERE n.search_vector IS NULL
 ORDER BY n.package_id
 LIMIT sqlc.arg(row_limit)::int;

-- name: NPMRemoteSetSearch :exec
-- The search columns of a remote's stored document and what its hit shows, written with the record of the document (ApplyFill).
UPDATE npm_remote_packages
   SET search_vector = setweight(to_tsvector('simple', sqlc.arg(name_words)::text), 'A')
                       || setweight(to_tsvector('simple', sqlc.arg(keyword_words)::text), 'B')
                       || setweight(to_tsvector('simple', sqlc.arg(description_words)::text), 'C'),
       search_scope = sqlc.arg(scope)::text,
       search_keywords = sqlc.arg(keywords)::text[],
       search_hit = sqlc.arg(hit)::text::jsonb
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text;

-- name: NPMSearchLocalVersions :many
-- The versions of local packages whose latest the caller may not see, with what a hit shows of each (R-NPM-037, Q-NPM-114): the search
-- answers such a package with the newest version the caller may see, which the format picks. Not trashed, not tombstoned; the manifest's
-- description, keywords, time and publisher, as NPMSearchLocalHits reads them of latest.
SELECT p.name, pv.version, pv.upstream,
       COALESCE(nv.manifest ->> 'description', '')::text AS description,
       COALESCE(nv.manifest -> 'keywords', 'null'::jsonb)::text AS keywords,
       to_char(nv.published_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.MS"Z"')::text AS published_at,
       COALESCE(nv.manifest -> '_npmUser' ->> 'name', '')::text AS publisher
  FROM npm_packages n
  JOIN packages p ON p.id = n.package_id
  JOIN package_versions pv ON pv.package_id = p.id AND pv.trashed_at IS NULL
  JOIN npm_versions nv ON nv.version_id = pv.id
 WHERE n.repo_id = sqlc.arg(repo_id)::bigint AND p.name = ANY (sqlc.arg(names)::text[])
   AND NOT EXISTS (SELECT 1 FROM npm_tombstones t WHERE t.repo_id = p.repo_id AND t.name = p.name AND t.version = pv.version);

-- name: NPMSearchRemoteVersions :many
-- The versions the stored documents of a remote list, of packages whose latest the caller may not see (R-NPM-037, Q-NPM-114), with each
-- version's time: a remote keeps no other text of a version than its document's, whose top-level text is the upstream's latest.
SELECT v.name, v.version,
       COALESCE(to_char(v.published_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.MS"Z"'), '')::text AS published_at
  FROM npm_remote_versions v
 WHERE v.repo_id = sqlc.arg(repo_id)::bigint AND v.name = ANY (sqlc.arg(names)::text[]) AND v.listed;
