-- quader:phase expand
--
-- The row decision of a listing as a function of the database (api-and-ui.md R-API-029, Q-API-489): the package view and the NuGet
-- search pass the caller's patterns into their statements as one JSON value (internal/rowfilter), and row_readable says whether the
-- caller may read one version of a package of a repository, so the database returns only what the caller may read and no version is
-- decided in Go for it (H-299, H-335). rowfilter.Evaluator is the same evaluation in Go; the tests hold the two and the decision point
-- to one answer.
--
-- filter is an object keyed by the repository ID in decimal; a repository it does not name reads nothing. Its value holds
--   d  the rules that give a name its document's path, s the rules that give it its other spelling: [pattern, replacement] pairs, the
--      first whose pattern matches applies (regexp_replace; an empty result is none);
--   a  the alternatives: a row is readable when one holds; an alternative is a list of factors and holds when each factor has a set
--      that holds; a set holds when each of its dimensions passes.
-- A set's members ni/ne, pi/pe and vi/ve are the include and exclude expressions of the name, of "/" and the document's path, and of the
-- version; an absent one is an empty list. An include passes a value it matches, an exclude refuses one it matches. sp lets the other
-- spelling of the name, and of the path in it, decide as well (an include passes when either matches, an exclude refuses when either
-- does). A row without a path passes a set without a path expression only (Q-AUTHZ-250); a version that is empty passes the version
-- dimension. Nothing is folded here (R-HA-013): names are stored normalized and compared bytewise (COLLATE "C") with patterns the
-- decision point folded, and a format whose paths it compares in lower case has lower-case documents' paths already.
CREATE FUNCTION row_readable(repo bigint, name text, version text, filter jsonb) RETURNS boolean
    LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
  WITH f AS (
    SELECT filter -> repo::text AS f, name COLLATE "C" AS n, version COLLATE "C" AS v
  ), r AS (
    SELECT f.f, f.n, f.v,
           NULLIF((SELECT regexp_replace(f.n, w ->> 0, w ->> 1) FROM jsonb_array_elements(f.f -> 'd') WITH ORDINALITY AS d(w, i)
                    WHERE f.n ~ (w ->> 0) ORDER BY d.i LIMIT 1), '') AS path,
           NULLIF((SELECT regexp_replace(f.n, w ->> 0, w ->> 1) FROM jsonb_array_elements(f.f -> 's') WITH ORDINALITY AS s(w, i)
                    WHERE f.n ~ (w ->> 0) ORDER BY s.i LIMIT 1), '') AS alt
      FROM f
     WHERE f.f IS NOT NULL
  ), x AS (
    SELECT r.f, r.n, r.v, r.alt, '/' || r.path AS path,
           CASE WHEN r.alt IS NOT NULL AND starts_with(r.path, r.n || '/') THEN '/' || r.alt || substr(r.path, length(r.n) + 1) END AS alt_path
      FROM r
  )
  SELECT EXISTS (
    SELECT 1
      FROM x, jsonb_array_elements(x.f -> 'a') AS a(alt)
     WHERE NOT EXISTS (
           SELECT 1 FROM jsonb_array_elements(a.alt) AS fa(sets)
            WHERE NOT EXISTS (
                  SELECT 1
                    FROM jsonb_array_elements(fa.sets) AS st(t),
                         LATERAL (SELECT COALESCE((t ->> 'sp')::boolean, false) AS sp, x.path AS p, x.alt_path AS ap) o
                   WHERE (t ->> 'ne' IS NULL OR NOT (x.n ~ (t ->> 'ne') OR (o.sp AND COALESCE(x.alt ~ (t ->> 'ne'), false))))
                     AND (t ->> 'ni' IS NULL OR x.n ~ (t ->> 'ni') OR (o.sp AND COALESCE(x.alt ~ (t ->> 'ni'), false)))
                     AND CASE WHEN o.p IS NULL THEN t ->> 'pi' IS NULL AND t ->> 'pe' IS NULL
                              ELSE (t ->> 'pe' IS NULL OR NOT (o.p ~ (t ->> 'pe') OR (o.sp AND COALESCE(o.ap ~ (t ->> 'pe'), false))))
                               AND (t ->> 'pi' IS NULL OR o.p ~ (t ->> 'pi') OR (o.sp AND COALESCE(o.ap ~ (t ->> 'pi'), false)))
                         END
                     AND (x.v = '' OR ((t ->> 've' IS NULL OR x.v !~ (t ->> 've')) AND (t ->> 'vi' IS NULL OR x.v ~ (t ->> 'vi')))))))
$$;

-- readable_packages is the same decision for every package at once, for the filters whose sets have no version expression (no member v):
-- such a filter decides a package and every version of it alike (Q-AUTHZ-255), so a statement asks "p.id IN (SELECT
-- readable_packages(...))", which PostgreSQL computes once per statement and probes by hash, instead of calling row_readable for each
-- version. It reads each package of the named repositories once, its document's path and other spelling once, and matches the sets in
-- one join. A filter with a version expression (an exposure rule's version globs) is left to row_readable. JIT compilation is off for
-- its statement: the planner cannot know how many elements the JSON holds and costs the expansion high enough to compile it for about
-- a second on every call (measured 2026-12-03; the view turns it off for its transactions as well, Q-API-428).
CREATE FUNCTION readable_packages(filter jsonb) RETURNS SETOF bigint
    LANGUAGE sql STABLE PARALLEL SAFE SET jit = off AS $$
  WITH f AS MATERIALIZED (
    SELECT e.key::bigint AS repo, e.value AS f FROM jsonb_each(filter) AS e WHERE e.value ->> 'v' IS NULL
  ), whole AS MATERIALIZED (
    SELECT DISTINCT f.repo FROM f, jsonb_array_elements(f.f -> 'a') AS a(alt) WHERE jsonb_array_length(a.alt) = 0
  ), sets AS MATERIALIZED (
    SELECT f.repo, a.i AS alt, jsonb_array_length(a.alt) AS factors, fa.j AS factor,
           st.t ->> 'ni' AS ni, st.t ->> 'ne' AS ne, st.t ->> 'pi' AS pi, st.t ->> 'pe' AS pe, COALESCE((st.t ->> 'sp')::boolean, false) AS sp
      FROM f, jsonb_array_elements(f.f -> 'a') WITH ORDINALITY AS a(alt, i), jsonb_array_elements(a.alt) WITH ORDINALITY AS fa(sets, j),
           jsonb_array_elements(fa.sets) AS st(t)
  ), rules AS MATERIALIZED (
    SELECT f.repo, k.kind, w.i, w.r ->> 0 AS re, w.r ->> 1 AS rep
      FROM f, (VALUES ('d'), ('s')) AS k(kind), jsonb_array_elements(f.f -> k.kind) WITH ORDINALITY AS w(r, i)
  ), pk AS (
    SELECT p.id, p.repo_id, p.name COLLATE "C" AS n,
           NULLIF((SELECT regexp_replace(p.name COLLATE "C", r.re, r.rep) FROM rules r
                    WHERE r.repo = p.repo_id AND r.kind = 'd' AND (p.name COLLATE "C") ~ r.re ORDER BY r.i LIMIT 1), '') AS path,
           NULLIF((SELECT regexp_replace(p.name COLLATE "C", r.re, r.rep) FROM rules r
                    WHERE r.repo = p.repo_id AND r.kind = 's' AND (p.name COLLATE "C") ~ r.re ORDER BY r.i LIMIT 1), '') AS alt
      FROM packages p
     WHERE p.repo_id IN (SELECT repo FROM sets) AND p.repo_id NOT IN (SELECT repo FROM whole)
  ), x AS (
    SELECT pk.id, pk.repo_id, pk.n, pk.alt, '/' || pk.path AS path,
           CASE WHEN pk.alt IS NOT NULL AND starts_with(pk.path, pk.n || '/') THEN '/' || pk.alt || substr(pk.path, length(pk.n) + 1) END AS alt_path
      FROM pk
  )
  SELECT p.id FROM packages p WHERE p.repo_id IN (SELECT repo FROM whole)
  UNION ALL
  SELECT x.id
    FROM x JOIN sets s ON s.repo = x.repo_id
   WHERE (s.ne IS NULL OR NOT (x.n ~ s.ne OR (s.sp AND COALESCE(x.alt ~ s.ne, false))))
     AND (s.ni IS NULL OR x.n ~ s.ni OR (s.sp AND COALESCE(x.alt ~ s.ni, false)))
     AND CASE WHEN x.path IS NULL THEN s.pi IS NULL AND s.pe IS NULL
              ELSE (s.pe IS NULL OR NOT (x.path ~ s.pe OR (s.sp AND COALESCE(x.alt_path ~ s.pe, false))))
               AND (s.pi IS NULL OR x.path ~ s.pi OR (s.sp AND COALESCE(x.alt_path ~ s.pi, false)))
         END
   GROUP BY x.id, s.alt, s.factors
  HAVING count(DISTINCT s.factor) = s.factors
$$;
