-- quader:phase expand
--
-- A checksum database is named by its whole key (formats/go.md R-GO-012, Q-GO-23370), and a post-quantum key takes about 1,800 bytes: an
-- identity has at most 2,600 bytes (Q-GO-36600), as many as the setting go.checksumDatabase has characters. As the key of
-- gomod_sumdb_heads it stays below the 2,704 bytes a B-tree entry may have, also where it does not compress.
ALTER TABLE gomod_sumdb_records
    DROP CONSTRAINT gomod_sumdb_records_database_check,
    ADD CONSTRAINT gomod_sumdb_records_database_check CHECK (octet_length(database) <= 2600);

ALTER TABLE gomod_sumdb_heads
    DROP CONSTRAINT gomod_sumdb_heads_key_check,
    ADD CONSTRAINT gomod_sumdb_heads_key_check CHECK (octet_length(key) BETWEEN 1 AND 2600);

-- No statement reads this index of 00286 (formats/helm.md Q-HELM-901).
DROP INDEX helm_versions_files_unread;
