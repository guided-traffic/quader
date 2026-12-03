-- quader:phase expand
--
-- A version's container may be the .cld freshclam patched (formats/clamav.md R-CLAMAV-002); the unsigned .cud is no longer stored.
-- The check of 00094 named .cvd and .cud; that file stays as released, because a database that applied it refuses an edited one.
--
-- A row of a .cud, stored before the format refused that path, cannot pass the new check, and a NOT VALID check would still fail the
-- next update of the row (the set marks update every row of a repository). It becomes history, as if the cleanup had removed its
-- container (R-MAL-034): no file name, no marks, files_removed_at now. The database task's end of history then deletes its version
-- row after malware.rescan.cycle; the .cud file itself stays in the repository until it is deleted there.
UPDATE clamav_version
   SET file = NULL, in_use = false, previous = false, files_removed_at = COALESCE(files_removed_at, now())
 WHERE file ~ '\.cud$';

ALTER TABLE clamav_version DROP CONSTRAINT clamav_version_file_check;
ALTER TABLE clamav_version ADD CONSTRAINT clamav_version_file_check CHECK (file ~ '^(main|daily|bytecode)\.(cvd|cld)$');
