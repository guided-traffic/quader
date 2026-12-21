-- quader:phase expand
--
-- The stage of a remote's fill that a later fill continues (storage.md R-STOR-118, Q-STOR-851): fill_path is the item's path, by which the
-- next fill of the item finds the stage, and fill_facts what it checks before it continues (the key of the address and the account, the
-- upstream's validators, the length and the announced digest) with what a commit without another request needs (the media type, the final
-- address). Both are set with the row of a fill that can be continued and are NULL for every other row: a fill whose upstream gave nothing
-- to check a continuation by is aborted when it is cut, as before.

ALTER TABLE upload_sessions
    ADD COLUMN fill_path  text,
    ADD COLUMN fill_facts jsonb CHECK (jsonb_typeof(fill_facts) = 'object'),
    ADD CHECK ((fill_path IS NULL) = (fill_facts IS NULL) AND (fill_path IS NULL OR origin = 'fill'));

-- A fill asks for the stage of its item before its request; the rows are few and leave the index when they end.
CREATE INDEX upload_sessions_fill_stage ON upload_sessions (repo_id, fill_path)
    WHERE fill_path IS NOT NULL AND state IN ('open', 'completing', 'assembled');

-- The bytes of an ended download that an earlier one had staged (operations-and-observability.md R-OPS-049): bytes stays what was read from
-- the upstream.
ALTER TABLE upstream_download_finished
    ADD COLUMN resumed bigint NOT NULL DEFAULT 0 CHECK (resumed >= 0);
