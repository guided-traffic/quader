-- quader:phase expand
--
-- Vulnerability scanning (R-VULN-020, Q-VULN-395): the trigram indexes of the free-text search q of the findings, so that a search
-- reads what it returns. q matches a part of a finding's folded package name (LIKE of textfold.Contains), a pattern of its advisory
-- identifier (~ of textfold.Pattern), or a pattern of an advisory record's summary, identifier or aliases; pg_trgm (00214) reads the
-- trigrams of either form and the index narrows to the rows that hold them, which the operator then checks.
--
-- 1. A text as pg_trgm reads textfold.Pattern's classes. Under the C classification (Q-HA-510) only ASCII letters and digits make
--    trigrams, and two ASCII letters share their class with a code point outside ASCII: k with the Kelvin sign U+212A, s with the long
--    s U+017F. A pattern whose class may be one of those has no trigram there. The function writes the two as k and s, so the query's
--    pattern leaves them out of its classes and keeps its trigrams: the text matches the pattern exactly when its translation matches
--    the reduced one (translate keeps the length).
CREATE FUNCTION vuln_trgm_fold(t text) RETURNS text
    LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
  SELECT translate(t, chr(8490) || chr(383), 'ks')
$$;

-- 2. The record's searched text in one value, the parts joined by U+001F and folded as vuln_trgm_fold does: one index serves the
--    three parts, and an array has no trigram operator class. array_to_string is only stable (it calls the element type's output
--    function), which is immutable for text[]; the function says so, as an index expression must, and is not inlined, so a query names
--    the indexed expression by calling it. Its body calls only functions of pg_catalog: PostgreSQL 17 and later evaluate an index
--    expression in ANALYZE and REINDEX with pg_catalog alone on the search path.
CREATE FUNCTION vuln_advisory_text(summary text, id text, aliases text[]) RETURNS text
    LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
  SELECT translate(summary || chr(31) || id || chr(31) || array_to_string(aliases, chr(31)), chr(8490) || chr(383), 'ks')
$$;

-- 3. Without a pending list, as the other GIN indexes of the scanning (00041, 00309): an insert writes the index, so no search reads a
--    list an import or an evaluation left behind and no write pays for merging one. Each is built in the step's transaction under
--    SHARE on its table, during which an import or an evaluation waits.
CREATE INDEX vuln_advisory_text_trgm ON vuln_advisory USING gin (vuln_advisory_text(summary, id, aliases) gin_trgm_ops) WITH (fastupdate = off);
CREATE INDEX vuln_finding_text_trgm ON vuln_finding USING gin (package_fold gin_trgm_ops, vuln_trgm_fold(advisory_id) gin_trgm_ops)
    WITH (fastupdate = off);
