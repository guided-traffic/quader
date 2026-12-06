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
