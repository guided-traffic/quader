-- quader:phase expand
-- quader:no-transaction
--
-- The byte bound of a mirror pass reads the repository's unfolded usage deltas before every artifact it fetches (repositories-and-proxy.md
-- R-REPO-052, Q-REPO-159, the query MirrorUsage). Without an index on the repository that read scans the whole table, whose length is
-- the cluster's writes since the last fold: 0.5 ms at 15,000 rows, 55 ms at 1.5 million (measured 2026-12-05, Q-REPO-159). Partial to the
-- logical rows: the physical rows of the blob triggers (repo_id NULL) are summed whole by the storage summary and pay no index entry.
-- Built beside the table without blocking the triggers' appends.
CREATE INDEX CONCURRENTLY IF NOT EXISTS storage_usage_deltas_repo ON storage_usage_deltas (repo_id) WHERE repo_id IS NOT NULL;
