-- quader:phase expand
--
-- Since when a NuGet symbol package waits for its indexing (formats/nuget.md R-NUGET-021, R-NUGET-025, R-NUGET-028, Q-NUGET-181): the
-- push sets it with the row, a reindex sets it again when it clears index_error, and quader_nuget_symbol_index_lag_seconds is the age
-- of the oldest one without indexed_at per repository. The time the .snupkg item was stored is not that time: a reindex of a package
-- that failed months ago starts a new wait, which the item's time would report as months of lag. The rows of the partial index
-- nuget_symbol_package_pending (00017) are the ones the gauge and the task describe read.
ALTER TABLE nuget_symbol_package
    ADD COLUMN pending_since timestamptz NOT NULL DEFAULT now();
