-- quader:phase expand
--
-- A run lists its kept versions up to cleanup.max_kept_items_per_run and counts the rest in kept_unlisted (storage.md R-STOR-042,
-- Q-STOR-816): kept counts every kept version, kept - kept_unlisted are the run's items of the status kept. A run's latest versions
-- repeat in every run, so the rows of a large repository's rule are bounded like its removals.
ALTER TABLE cleanup_runs ADD COLUMN kept_unlisted bigint NOT NULL DEFAULT 0;
