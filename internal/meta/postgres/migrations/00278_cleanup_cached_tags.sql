-- quader:phase expand
--
-- A cleanup rule selects the tags a remote OCI repository lists (storage.md R-STOR-039, formats/oci.md Q-OCI-342): such a tag is a
-- metadata cache entry `<name>/_tags/<tag>` and owns no version row (R-OCI-036), so a mark or a person's exception of it names the entry.
-- The entry keeps its id when a revalidation stores the tag's new document (the upsert of ProxyMetadataUpsert), so a moved tag keeps its
-- mark, and the execution judges it again on the new fetch date. An entry the cache evicts takes its marks and exceptions with it, as a
-- removed version row does.
ALTER TABLE cleanup_marks ADD COLUMN entry_id bigint NULL REFERENCES remote_cache_entries (id) ON DELETE CASCADE;
ALTER TABLE cleanup_marks DROP CONSTRAINT cleanup_marks_check;
ALTER TABLE cleanup_marks ADD CONSTRAINT cleanup_marks_unit_check CHECK (num_nonnulls(version_id, item_id, entry_id) = 1);
CREATE UNIQUE INDEX cleanup_marks_rule_entry ON cleanup_marks (rule_id, entry_id) WHERE entry_id IS NOT NULL;
CREATE INDEX cleanup_marks_entry ON cleanup_marks (entry_id) WHERE entry_id IS NOT NULL;

ALTER TABLE cleanup_exceptions ADD COLUMN entry_id bigint NULL REFERENCES remote_cache_entries (id) ON DELETE CASCADE;
ALTER TABLE cleanup_exceptions DROP CONSTRAINT cleanup_exceptions_check;
ALTER TABLE cleanup_exceptions ADD CONSTRAINT cleanup_exceptions_unit_check CHECK (num_nonnulls(version_id, item_id, entry_id) = 1);
CREATE UNIQUE INDEX cleanup_exceptions_rule_entry ON cleanup_exceptions (rule_id, entry_id) WHERE entry_id IS NOT NULL;
CREATE INDEX cleanup_exceptions_entry ON cleanup_exceptions (entry_id) WHERE entry_id IS NOT NULL;
