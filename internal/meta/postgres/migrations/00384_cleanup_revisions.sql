-- quader:phase expand
--
-- A cleanup rule that keeps the newest revisions of each version (storage.md R-STOR-038, formats/conan.md R-CONAN-027) records the
-- revisions of a run, named by their time: revised_at is the revision's time as its version's page shows it, NULL for every other unit.
-- Without a default, so the step rewrites no row.
ALTER TABLE cleanup_run_items ADD COLUMN revised_at timestamptz;
