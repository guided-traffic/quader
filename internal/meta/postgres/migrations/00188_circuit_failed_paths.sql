-- quader:phase expand
--
-- The circuit of a remote counts distinct paths (repositories-and-proxy.md R-REPO-029, Q-REPO-498): failed_paths holds a 64-bit key of
-- each path whose failure counted since the last success, so a repeated failure of the same path counts once. The circuit opens at
-- failureThreshold (1 to 100) distinct paths and no path is added once the count reaches it, so the array holds at most 100 keys,
-- 800 bytes per remote. A success empties it.
ALTER TABLE remote_upstream_state
    ADD COLUMN failed_paths bigint[] NOT NULL DEFAULT '{}' CHECK (cardinality(failed_paths) <= 100);
