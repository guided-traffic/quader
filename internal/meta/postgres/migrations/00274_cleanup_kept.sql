-- quader:phase expand
--
-- A cleanup run names every version its rule matched but kept, and why (storage.md R-STOR-042, Q-STOR-790): the package's latest, a
-- person's exception, a version the format withholds, or the format's protection with its detail (an npm dist-tag, a Debian suite's
-- newest, a Hugging Face ref). Such a version is a run item of the status kept whose reasons are a JSON array of {"kind", "detail"}, the
-- core's first, then the format's; reasons is NULL for every other status. The run counts them in kept, which no bound of the run counts.
ALTER TABLE cleanup_runs ADD COLUMN kept bigint NOT NULL DEFAULT 0;
ALTER TABLE cleanup_run_items ADD COLUMN reasons jsonb NULL;
ALTER TABLE cleanup_run_items DROP CONSTRAINT cleanup_run_items_status_check;
ALTER TABLE cleanup_run_items ADD CONSTRAINT cleanup_run_items_status_check
    CHECK (status IN ('selected', 'marked', 'unmarked', 'removed', 'unmatched', 'failed', 'skipped', 'kept'));
