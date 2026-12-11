-- quader:phase expand
--
-- The README of a Terraform module version (formats/terraform.md R-TF-022, Q-TF-70, Q-TF-71): the file at the module's root, read once
-- when the version is stored (a publish, a remote's fill, the reindex), with the name the archive spells it by and its text, cut at 64 KiB
-- as an npm or a NuGet README is. NULL is a version without one: every provider version, a module whose archive has none or whose README
-- could not be read, and a module stored before this column, which the reindex fills (pre-alpha, no backfill).

ALTER TABLE tf_versions
    ADD COLUMN readme      text NULL CHECK (octet_length(readme) BETWEEN 1 AND 65536),
    ADD COLUMN readme_file text NULL CHECK (length(readme_file) BETWEEN 1 AND 255),
    ADD CHECK ((readme IS NULL) = (readme_file IS NULL)),
    ADD CHECK (kind = 'module' OR readme IS NULL);
