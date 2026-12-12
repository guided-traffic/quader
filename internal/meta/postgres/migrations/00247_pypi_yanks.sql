-- quader:phase expand
--
-- The yank of a PyPI version (formats/pypi.md R-PYPI-012, PEP 592): a row per yanked version of a local repository, with the publisher's
-- reason ("" for none). The pages of the simple index carry it on every file of the version (R-PYPI-007) and the package screens read it
-- as the version's yank (api-and-ui.md R-API-085). The row hangs on the version row: it goes with the version to the trash and back, and
-- a version removed for good takes it, so a file name taken again later starts unyanked. Who yanked and when is in the audit event
-- package.metadata_changed, written in the same transaction.
CREATE TABLE pypi_yanks (
    version_id bigint      PRIMARY KEY REFERENCES package_versions (id) ON DELETE CASCADE,
    reason     text        NOT NULL DEFAULT '' CHECK (char_length(reason) <= 512),
    yanked_at  timestamptz NOT NULL DEFAULT now()
);
