-- quader:phase expand
--
-- Every version row carries the sort key of its format's order and its pre-release answer (api-and-ui.md R-API-029, Q-API-430): the
-- host's package writer refuses a version without its key (packages.Writer.InsertVersion), and the reads order the versions by the
-- stored key alone. A row without a key could only be one an earlier release stored before migration 00116, or one whose key 00123 or
-- 00126 cleared; until the first stable release no such row is kept (CLAUDE.md, Q-ARCH-340): it goes, with the rows that cascade from
-- it, and the columns say the invariant.
DELETE FROM package_versions WHERE sort_key IS NULL OR prerelease IS NULL;

ALTER TABLE package_versions
    ALTER COLUMN sort_key SET NOT NULL,
    ALTER COLUMN prerelease SET NOT NULL,
    DROP CONSTRAINT package_versions_sort_key_whole;

DROP INDEX package_versions_unkeyed;
