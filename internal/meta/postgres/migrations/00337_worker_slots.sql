-- quader:phase expand
-- What a worker runs at once and how fast it downloads (operations-and-observability.md R-OPS-003, architecture.md R-ARCH-016,
-- Q-HA-583, Q-OPS-503). replica.job_slots is the most jobs of each long queue the replica runs, from its configuration and only for the
-- queues it claims; '{}' is a replica that claims none. upstream_download_live.bytes_per_second is the speed of every download the
-- replica runs together, the ones left out of downloads and the ones shorter than a publication included.
ALTER TABLE replica
    ADD COLUMN job_slots jsonb NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(job_slots) = 'object');

ALTER TABLE upstream_download_live
    ADD COLUMN bytes_per_second bigint NOT NULL DEFAULT 0 CHECK (bytes_per_second >= 0);
