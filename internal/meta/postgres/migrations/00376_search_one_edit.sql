-- quader:phase expand
--
-- The similar names one edit away (api-and-ui.md Q-API-13410): a word of a name in which one letter is missing, too many or another, or two
-- neighbours are swapped, which trigrams miss in a short word.
--
-- 1. The extension fuzzystrmatch, from PostgreSQL's contrib and trusted since PostgreSQL 13, in Quader's schema under the rules of
--    pg_trgm (00214): the database's owner installs it, and one that already lives in another schema is refused with the command that
--    moves it.
DO $$
DECLARE
    have name;
BEGIN
    SELECT n.nspname INTO have FROM pg_extension e JOIN pg_namespace n ON n.oid = e.extnamespace WHERE e.extname = 'fuzzystrmatch';
    IF have IS NULL AND NOT EXISTS (SELECT 1 FROM pg_available_extensions WHERE name = 'fuzzystrmatch') THEN
        RAISE EXCEPTION 'the extension fuzzystrmatch is not available on this PostgreSQL server, and Quader needs it'
            USING HINT = 'install PostgreSQL''s contrib modules (the official image and the images of CloudNativePG hold them)';
    ELSIF have IS NULL THEN
        EXECUTE format('CREATE EXTENSION fuzzystrmatch SCHEMA %I', current_schema());
    ELSIF have <> current_schema() THEN
        RAISE EXCEPTION 'the extension fuzzystrmatch is installed in the schema %, and Quader needs it in its own schema %', have, current_schema()
            USING HINT = format('move it as its owner: ALTER EXTENSION fuzzystrmatch SET SCHEMA %I', current_schema());
    END IF;
END $$;

-- 2. Whether a word is at most one edit away from the text q. levenshtein counts a swap as two edits, so swaps holds the texts with two
--    neighbours of q swapped (textfold.NearOf); without any the answer is no. The lengths are compared first, in a CASE, which keeps
--    the order: levenshtein refuses a word of more than 255 characters. The planner writes both functions into the statement.
CREATE FUNCTION search_one_edit(word text, q text, swaps text[]) RETURNS boolean
    LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
  SELECT CASE WHEN coalesce(cardinality(swaps), 0) = 0 OR char_length(word) NOT BETWEEN char_length(q) - 1 AND char_length(q) + 1 THEN false
              WHEN word = ANY(swaps) THEN true
              ELSE levenshtein_less_equal(word, q, 1) <= 1 END
$$;

-- 3. The words of names, folded as q is, at most one edit away from q, for a statement that reads every row of its table (Q-API-7500).
--    The separators are those of search_words_of (00214).
CREATE FUNCTION search_words_near(q text, swaps text[], names text) RETURNS SETOF text
    LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
  SELECT w FROM regexp_split_to_table(names, '[\u0001-\u002f\u003a-\u0040\u005b-\u0060\u007b-\u007f]+') AS w
   WHERE search_one_edit(w, q, swaps)
$$;

-- 4. The vocabulary from the end of its words. A word one missing, added or other letter away from a text starts with the text's first
--    half or ends with its second, so the primary key and this index find it without reading every word.
CREATE INDEX search_words_reverse ON search_words (reverse(word) COLLATE "C");
