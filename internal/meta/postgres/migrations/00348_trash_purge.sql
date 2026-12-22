-- quader:phase expand
--
-- A deletion the purge of the trash can could not remove (storage.md R-STOR-022, Q-STOR-859): how often it failed, when it did last, when
-- the purge tries it again, and why, as the administrators' trash can shows it. The purge goes on with the other deletions.
ALTER TABLE trash_operations
    ADD COLUMN purge_failures  integer     NOT NULL DEFAULT 0 CHECK (purge_failures >= 0),
    ADD COLUMN purge_failed_at timestamptz,
    ADD COLUMN purge_retry_at  timestamptz,
    ADD COLUMN purge_code      text        NOT NULL DEFAULT '',
    ADD COLUMN purge_error     text        NOT NULL DEFAULT '',
    ADD CHECK ((purge_failures = 0) = (purge_failed_at IS NULL) AND (purge_failures = 0) = (purge_retry_at IS NULL));
CREATE INDEX trash_operations_purge_failed ON trash_operations (trashed_at, id) WHERE purge_failures > 0;

-- The trashed items by repository and path (Q-STOR-860): every question about the trash can names both, and none asks by the time of an
-- item, which the index began with.
DROP INDEX items_trash;
CREATE INDEX items_trash ON items (repo_id, path) WHERE trashed_at IS NOT NULL;
