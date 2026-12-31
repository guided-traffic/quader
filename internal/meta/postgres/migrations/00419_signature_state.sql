-- quader:phase expand
--
-- A target of the background fetch has at most 2,120 bytes: a path of a repository (2,048 bytes), "@sha256:" and 64 hex digits
-- (signatures.md R-SIG-067, generic.md R-GENERIC-023, fetch.MaxTargetBytes). The primary key and the keys of job hold a target of that
-- length (TestR_SIG_026_ATargetOfTheLongestPathIsQueued).
ALTER TABLE signature_fetches
    DROP CONSTRAINT signature_fetches_target_check,
    ADD CONSTRAINT signature_fetches_target_check CHECK (octet_length(target) BETWEEN 1 AND 2120);

-- When the journal's replay suspended a trust anchor after a restore (signatures.md R-SIG-041, Q-SIG-66850), NULL for one it did not or one
-- somebody decided about since: switched on, or given other material.
ALTER TABLE signature_anchors ADD COLUMN suspended_at timestamptz NULL;
