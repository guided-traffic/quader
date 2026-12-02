-- quader:phase expand
--
-- The windows of the reads of the audit trail (R-OPS-017, Q-OPS-474): a read writes audit.read once per principal and query in a
-- window, across the replicas. A row is a window that is open until `until`; the replica that inserts it, or takes over an expired
-- one, writes the event in the same transaction, and a replica that finds it open writes nothing. key is the SHA-256 of the
-- principal and the query (internal/audit/reads.go). The rows are transient: a restore starts without them, and the next read of
-- each query writes its event again.

CREATE TABLE audit_read_mark (
    key   bytea       PRIMARY KEY CHECK (octet_length(key) = 32),
    until timestamptz NOT NULL
);

CREATE INDEX audit_read_mark_until ON audit_read_mark (until);
