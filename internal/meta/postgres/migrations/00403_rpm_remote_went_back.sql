-- quader:phase expand
--
-- Whether an upstream went back to older metadata of a root (formats/rpm.md R-RPM-017, Q-RPM-60590): newest_at is the newest time a stored
-- repomd.xml named for itself, at most a day after its fetch, null while none named one, and went_back_at when the first one older than
-- that was stored, null while the newest is served. A change of the upstream's address drops the row, so both are of the address the remote
-- has.
ALTER TABLE rpm_remote_roots
    ADD COLUMN newest_at    timestamptz NULL,
    ADD COLUMN went_back_at timestamptz NULL;
