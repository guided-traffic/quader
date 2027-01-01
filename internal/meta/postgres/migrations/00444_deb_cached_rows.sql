-- quader:phase expand
--
-- Every package file a remote repository cached keeps a row of its own (formats/debian.md R-DEB-037): cached_item is the file's item there
-- and 0 in a local repository, which stores a package, version and architecture once (Q-DEB-4).
ALTER TABLE deb_binaries ADD COLUMN cached_item bigint NOT NULL DEFAULT 0;
UPDATE deb_binaries b SET cached_item = b.item_id FROM repositories r WHERE r.id = b.repo_id AND r.class = 'remote';
ALTER TABLE deb_binaries
    DROP CONSTRAINT deb_binaries_repo_id_package_version_architecture_key,
    ADD CONSTRAINT deb_binaries_file_key UNIQUE (repo_id, package, version, architecture, cached_item),
    ADD CONSTRAINT deb_binaries_cached_item_check CHECK (cached_item IN (0, item_id));
