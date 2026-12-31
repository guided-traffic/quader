-- quader:phase expand
--
-- parsed_at is the time the rows of a root of an rpm remote count for (formats/rpm.md R-RPM-018): the database's clock before the parse
-- read the primary, or, where it is earlier, when the upstream confirmed the repomd.xml that names it. The shadowing check lets those rows
-- answer until the parse of a renewed repomd.xml ended, unless an invalidation is newer (repositories-and-proxy.md R-REPO-048). It is null
-- for a root that was never parsed, whose rows decide nothing.
ALTER TABLE rpm_remote_roots
    ADD COLUMN parsed_at timestamptz NULL;

-- voided_at is the time of the newest invalidation that covered a stored metadata document (repositories-and-proxy.md R-REPO-045), null
-- for none: what was read of the document before it does not count for the shadowing check. The entry keeps it once the invalidation's row
-- is deleted, so that a document read before it is told from one past its period.
ALTER TABLE remote_cache_entries
    ADD COLUMN voided_at timestamptz NULL;
