-- quader:phase expand
--
-- The question of every full-text search (formats/npm.md Q-NPM-124, decisions.md ADR-619). query is the text Go builds of folded
-- words, each 'w':* or 'w':*A, joined by & or <-> (textfold.PrefixQuery, NuGet's phrase); a word holds only letters, marks and digits,
-- so the text holds no other operator. Each word is read by the parser of the vectors, to_tsquery('simple', …), as an exact word, and
-- the prefix mark is put on its last part alone: a word the parser cuts (1e5x into 1e5 and x) is the phrase of its parts with only the
-- last a prefix, so 1e5x finds 1e5xylo and not 1e55 xylophone, and 00e3f finds 00e3f8. NULL for a text without a word.
CREATE FUNCTION prefix_tsquery(query text) RETURNS tsquery
    LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE AS $$
  SELECT to_tsquery('simple', string_agg(
           CASE WHEN t.m[1] IS NULL THEN t.m[3]
                WHEN x.exact = '' THEN '''' || t.m[1] || ''':*' || t.m[2]
                ELSE '(' || x.exact || CASE WHEN t.m[2] = '' THEN ':*' ELSE '*' END || ')' END, '' ORDER BY t.n))
    FROM regexp_matches(query, '''([^'']+)'':\*([A-D]?)|([^'']+)', 'g') WITH ORDINALITY AS t(m, n)
    CROSS JOIN LATERAL (
        SELECT to_tsquery('simple', '''' || t.m[1] || '''' || CASE WHEN t.m[2] = '' THEN '' ELSE ':' || t.m[2] END)::text AS exact
    ) AS x
$$;
