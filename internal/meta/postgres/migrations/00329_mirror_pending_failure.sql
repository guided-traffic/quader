-- A mirror's failed package keeps its failure in the download queue's form (repositories-and-proxy.md R-REPO-086, Q-REPO-696): the
-- class, whose it is, the step, the code, the retry decision, the address without its query, the status and the attempt's exchanges,
-- at most 8 KiB as compact JSON (remotecuration.Failure.Fit; the check leaves room for the spaces jsonb prints). It replaces the text
-- last_error. failed_at is the failure's time, the order and the cursor of GET …/mirror/failures (Q-REPO-698). The table stays
-- transient; pre-alpha, the texts kept go with their column (Q-ARCH-340).
ALTER TABLE mirror_pending
    DROP COLUMN last_error,
    ADD COLUMN failure jsonb CHECK (jsonb_typeof(failure) = 'object' AND octet_length(failure::text) <= 16384),
    ADD COLUMN failed_at timestamptz,
    ADD CONSTRAINT mirror_pending_failure_at CHECK ((failure IS NULL) = (failed_at IS NULL));

CREATE INDEX mirror_pending_failed ON mirror_pending (repo_id, failed_at DESC, name DESC) WHERE failure IS NOT NULL;
