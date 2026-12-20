-- quader:phase expand
--
-- A download kept in sync is edited in place (remote-curation.md R-CUR-027, Q-CUR-303): its revision is the ETag an edit names
-- (api-and-ui.md R-API-012), so that a person does not write over bounds somebody else changed meanwhile. It grows with every edit and
-- with every pause and resume, not with a run. A constant default, so the step rewrites no row.
ALTER TABLE remote_download_syncs ADD COLUMN revision bigint NOT NULL DEFAULT 1 CHECK (revision >= 1);
