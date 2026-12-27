-- quader:phase expand
--
-- A deletion of the trash can may come from the sweep of unfinished uploads (storage.md R-STOR-022, formats/conan.md R-CONAN-014): nobody
-- deleted the files and no cleanup rule did.
ALTER TABLE trash_operations
    DROP CONSTRAINT trash_operations_cause_check,
    ADD CONSTRAINT trash_operations_cause_check CHECK (cause IN ('delete', 'overwrite', 'cleanup', 'unfinished'));
