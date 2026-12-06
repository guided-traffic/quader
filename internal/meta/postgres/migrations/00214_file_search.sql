-- quader:phase expand
--
-- The search of files and the trigram matching of every search of names (api-and-ui.md R-API-028, R-API-064, Q-API-274 as revised on
-- the owner's decision of 2026-12-06: "pg_trgm für die Suche: auf jeden Fall!").
--
-- 1. The extension pg_trgm, from PostgreSQL's contrib and trusted since PostgreSQL 13, so the database's owner installs it without a
--    superuser. It is created in Quader's schema, the only schema on the connections' search_path, so the operator class and the
--    operators the statements use resolve there. An installation where it already lives in another schema is refused with the
--    command that moves it: Quader does not widen its search_path to a schema it does not own.
DO $$
DECLARE
    have name;
BEGIN
    SELECT n.nspname INTO have FROM pg_extension e JOIN pg_namespace n ON n.oid = e.extnamespace WHERE e.extname = 'pg_trgm';
    IF have IS NULL AND NOT EXISTS (SELECT 1 FROM pg_available_extensions WHERE name = 'pg_trgm') THEN
        RAISE EXCEPTION 'the extension pg_trgm is not available on this PostgreSQL server, and Quader needs it'
            USING HINT = 'install PostgreSQL''s contrib modules (the official image and the images of CloudNativePG hold them)';
    ELSIF have IS NULL THEN
        EXECUTE format('CREATE EXTENSION pg_trgm SCHEMA %I', current_schema());
    ELSIF have <> current_schema() THEN
        RAISE EXCEPTION 'the extension pg_trgm is installed in the schema %, and Quader needs it in its own schema %', have, current_schema()
            USING HINT = format('move it as its owner: ALTER EXTENSION pg_trgm SET SCHEMA %I', current_schema());
    END IF;
END $$;

-- 2. The folded name of a file (textfold.Fold of the last segment of its path, Q-HA-511), written by InsertFileItem and, for the rows
--    stored before this step, by the fill of `quader migrate` (TextFolds, items.FillFolds); items_name_fold_pending holds the files the
--    fill has yet to reach, so a run with nothing to fill reads no table. A folder has no name_fold: it is never a hit.
ALTER TABLE items ADD COLUMN name_fold text COLLATE "C";
CREATE INDEX items_name_fold_pending ON items (id) WHERE kind = 'file' AND name_fold IS NULL;

-- 3. The file search's indexes, over the live files only: the folded name in byte order (equal, prefix, the order of the name and a
--    walk that stops at a page), its trigrams (a part of the name, a word's start, a similar name, a glob's literal in the last segment)
--    and the time of the last change (the sort by it).
CREATE INDEX items_name_fold ON items (name_fold, id) WHERE kind = 'file' AND trashed_at IS NULL;
CREATE INDEX items_name_trgm ON items USING gin (name_fold gin_trgm_ops) WHERE kind = 'file' AND trashed_at IS NULL;
CREATE INDEX items_modified ON items (modified_at, id) WHERE kind = 'file' AND trashed_at IS NULL;

-- 4. A file found by its SHA-512 (an npm integrity `sha512-…`), as SHA-1 and MD5 are found through blobs_sha1 and blobs_md5.
CREATE INDEX blobs_sha512 ON blobs (sha512);

-- 5. The package searches on trigrams (R-API-062, R-API-029): a part of the folded name or display name and a similar one, for the
--    suggestions' statement C and the prefilter of the package list's text.
CREATE INDEX packages_name_trgm ON packages USING gin (name_fold gin_trgm_ops, display_fold gin_trgm_ops);

-- 6. The words of the names (Q-API-500): every word of a file's folded name and of a package's folded name and display name, once, with
--    its trigrams. The similar rung matches a text against these words first (a few thousand rows where the names are millions) and
--    then reads the names that hold the most similar ones as whole words, so a typo of a word that a fifth of the names hold costs
--    milliseconds instead of a check of every such name (measured, docs/developer/search.md). A word is a run between the separators
--    of textfold.WordStart (ASCII that is no letter and no figure) of 3 to 40 characters with a letter in it; a long run of hexadecimal
--    characters (a digest in an image's blob name) is no word, a checksum finds that file. Words are added by the writers' rows through
--    the triggers below and never removed: a word no live name holds leads to no row. The table is exported with the data (a restore
--    loads it with the triggers off).
CREATE TABLE search_words (
    word text COLLATE "C" PRIMARY KEY
);
CREATE INDEX search_words_trgm ON search_words USING gin (word gin_trgm_ops);

CREATE FUNCTION search_words_of(name text) RETURNS SETOF text
    LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE AS $$
  SELECT DISTINCT w FROM regexp_split_to_table(name, '[\u0001-\u002f\u003a-\u0040\u005b-\u0060\u007b-\u007f]+') AS w
   WHERE char_length(w) BETWEEN 3 AND 40 AND w ~ '[a-z\u0080-\U0010ffff]' AND NOT (char_length(w) >= 16 AND w ~ '^[0-9a-f]+$')
$$;

-- The words go in sorted, so two writers that add the same new words wait for each other in one order; a deadlock between two
-- transactions of several files each is retried as every 40P01 (R-ARCH-019).
CREATE FUNCTION search_words_add_item() RETURNS trigger
    LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO search_words (word) SELECT w FROM search_words_of(NEW.name_fold) AS w ORDER BY w ON CONFLICT DO NOTHING;
    RETURN NULL;
END $$;

CREATE FUNCTION search_words_add_package() RETURNS trigger
    LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO search_words (word)
    SELECT w FROM (SELECT search_words_of(NEW.name_fold) UNION SELECT search_words_of(COALESCE(NEW.display_fold, ''))) AS x(w)
     ORDER BY w ON CONFLICT DO NOTHING;
    RETURN NULL;
END $$;

CREATE TRIGGER items_search_words AFTER INSERT OR UPDATE OF name_fold ON items
    FOR EACH ROW WHEN (NEW.kind = 'file' AND NEW.name_fold IS NOT NULL) EXECUTE FUNCTION search_words_add_item();
CREATE TRIGGER packages_search_words AFTER INSERT OR UPDATE OF name_fold, display_fold ON packages
    FOR EACH ROW WHEN (NEW.name_fold IS NOT NULL) EXECUTE FUNCTION search_words_add_package();

-- The packages stored before this step have their folds (00172); the files get theirs from the fill, whose update adds their words.
INSERT INTO search_words (word)
SELECT DISTINCT w FROM packages p, LATERAL (SELECT search_words_of(p.name_fold) UNION SELECT search_words_of(COALESCE(p.display_fold, ''))) AS x(w)
 WHERE p.name_fold IS NOT NULL
ON CONFLICT DO NOTHING;
