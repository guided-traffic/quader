-- quader:phase expand
--
-- A script that a package file names apart from its text (api-and-ui.md R-UI-221; formats/conda.md R-CONDA-11570): pending is one whose text
-- a job has yet to read, unread one the job could not read within its bounds, missing one the package file names and does not hold. The
-- file's row of item_script_reads says read, since the names of all its scripts are known. The check only loosens; it is added without a
-- read of the table, whose rows hold the texts, and 00415 validates it.
ALTER TABLE item_scripts
    DROP CONSTRAINT item_scripts_kind_check,
    ADD CONSTRAINT item_scripts_kind_check CHECK (kind IN ('text', 'too_large', 'binary', 'not_file', 'pending', 'unread', 'missing')) NOT VALID;
