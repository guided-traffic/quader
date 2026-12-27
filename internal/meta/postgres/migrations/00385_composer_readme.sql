-- quader:phase expand
--
-- The README of a Composer version (formats/composer.md R-COMPOSER-025) is read once out of its archive, at the upload or a remote's fill,
-- and kept in the version's row: at most 64 KiB of its text and its name below the package's root, both empty for a version without one.
-- Constant defaults, so the step rewrites no row.
ALTER TABLE composer_versions
    ADD COLUMN readme      bytea NOT NULL DEFAULT ''::bytea CHECK (octet_length(readme) <= 65536),
    ADD COLUMN readme_file text  NOT NULL DEFAULT '' CHECK (length(readme_file) <= 256);
