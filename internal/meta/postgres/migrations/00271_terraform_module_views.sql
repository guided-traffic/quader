-- quader:phase expand
--
-- What a Terraform module version documents beside the README at its root (formats/terraform.md R-TF-022, Q-TF-88, Q-TF-90), read once
-- when the version is stored (a publish, a remote's fill, the reindex), as the root's README is (00235).
--
-- tf_module_views holds a row per view of a version: a submodule (modules/<name>) or an example (examples/<name>) below the module's
-- root, the path a client writes after "//" in a module source, at most 64 a version. readme and readme_file are the view's README as
-- the root's are kept: the file's name within the view's directory and its first 64 KiB as text, NULL for a view without one.
--
-- interface, here and on tf_versions for the module's root, is what the HCL read found in the .tf files at the view's root: the
-- variable and output blocks, the terraform block's required_version and the files it skipped with the reason, as a JSON object of at
-- most 1 MiB. NULL for a view whose .tf files were not read: every provider version, and a module stored before the read, which the
-- reindex fills (pre-alpha, no backfill).
--
-- A view goes with its version's row: a version in the trash keeps its views, so that a restore brings them back, and a delete or the
-- purge of a remote's rows (00228) deletes them with tf_versions.

CREATE TABLE tf_module_views (
    repo_id     bigint NOT NULL,
    name        text   COLLATE "C" NOT NULL,
    version     text   COLLATE "C" NOT NULL,
    path        text   COLLATE "C" NOT NULL CHECK (path ~ '^(modules|examples)/[A-Za-z0-9._-]{1,64}$' AND path !~ '/\.{1,2}$'),
    readme      text   NULL CHECK (octet_length(readme) BETWEEN 1 AND 65536),
    readme_file text   NULL CHECK (length(readme_file) BETWEEN 1 AND 255),
    interface   jsonb  NULL CHECK (octet_length(interface::text) <= 1048576),
    PRIMARY KEY (repo_id, name, version, path),
    FOREIGN KEY (repo_id, name, version) REFERENCES tf_versions (repo_id, name, version) ON DELETE CASCADE,
    CHECK ((readme IS NULL) = (readme_file IS NULL))
);

ALTER TABLE tf_versions
    ADD COLUMN interface jsonb NULL CHECK (octet_length(interface::text) <= 1048576),
    ADD CHECK (kind = 'module' OR interface IS NULL);
