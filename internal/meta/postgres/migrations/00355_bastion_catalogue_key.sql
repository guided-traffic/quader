-- quader:phase expand
--
-- A row of the public catalogue is keyed by the SHA-256 of its document's path in place of the path (bastion.md R-BAS-103, Q-BAS-602). A
-- path is percent-escaped and has up to 4,096 bytes, an index row at most 2,704: one long path failed the write of its whole unit, a
-- generic repository, at every run of the builder. The statements that name a path compute its hash; the path stays in the row, for the
-- change list and the builder.
--
-- The rows stay, with their numbers, so no catalogue is built again and no Bastion's cursor answers reset.
ALTER TABLE bastion_catalogue ADD COLUMN path_sha256 bytea;
-- The key goes before the rows are filled, so that the update writes no entry of it.
ALTER TABLE bastion_catalogue DROP CONSTRAINT bastion_catalogue_pkey;
UPDATE bastion_catalogue SET path_sha256 = sha256(convert_to(path, 'UTF8'));
ALTER TABLE bastion_catalogue
    ALTER COLUMN path_sha256 SET NOT NULL,
    ADD CHECK (octet_length(path_sha256) = 32),
    ADD PRIMARY KEY (bastion_id, path_sha256);
