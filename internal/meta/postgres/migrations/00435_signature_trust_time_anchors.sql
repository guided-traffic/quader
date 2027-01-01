-- quader:phase expand
--
-- A trust row names the timestamping anchors that proved the time it was judged at (signatures.md R-SIG-007, R-SIG-066), so that the gate
-- holds the row back while none of them stands. The rows carry no such member yet and are transient (R-SIG-041): they are removed, and the
-- trust job computes each again from the stored fields; until then the gate waits. The column has no default: a write that does not say
-- what the time rests on fails.
DELETE FROM signature_trust;
ALTER TABLE signature_trust ADD COLUMN time_anchor_ids bigint[] NOT NULL;
COMMENT ON COLUMN signature_trust.time_anchor_ids IS
    'the timestamping anchors that proved the time the row was judged at (R-SIG-007, R-SIG-066)';
-- The rows that rest on an authority, for the count of its signatures and the impact of its change (R-SIG-071); most rows name none.
CREATE INDEX signature_trust_time_anchors ON signature_trust USING gin (time_anchor_ids) WHERE time_anchor_ids <> '{}';
