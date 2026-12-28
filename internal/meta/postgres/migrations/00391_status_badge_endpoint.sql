-- quader:phase expand
--
-- A kept status badge belongs to the endpoint it was asked on (api-and-ui.md R-API-087, Q-API-20900): the endpoint's exposure rules decide
-- which version is the newest a visitor may read there, so one address has one row per endpoint.
--
-- The kept rows are derived and name no endpoint: they go, and the next request of each address reads it live and writes its row again.
DELETE FROM status_badge;
ALTER TABLE status_badge
    DROP CONSTRAINT status_badge_pkey,
    ADD COLUMN endpoint text NOT NULL CHECK (endpoint ~ '^[a-z][a-z0-9-]{0,19}$'),
    ADD PRIMARY KEY (repository_id, endpoint, subject_sha256, version);
