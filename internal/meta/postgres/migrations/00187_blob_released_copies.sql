-- quader:phase expand
--
-- The copies collection released without a delete (storage.md R-STOR-057, Q-STOR-543): a copy whose connection's circuit was open, or
-- that this replica does not configure, loses its copy row without a request, and its object stays in that connection's bucket. The
-- record keeps (connection, key) until a later run's delete succeeds there: a run of collection sends it once the connection answers
-- again, and a circuit's close enqueues such a run. forget-connection lists the records of the connection it gives up and deletes them.
--
-- No foreign key to blobs (R-STOR-024 rule 3: collection reads every single-column key to blobs as a reference); sha256 and
-- stored_size are what the claim of the delete needs (the blob row in state deleting of R-STOR-026's orphan claim).
CREATE TABLE blob_released_copies (
    connection_id text        NOT NULL REFERENCES storage_connections (id),
    object_key    text        NOT NULL,
    sha256        bytea       NOT NULL CHECK (octet_length(sha256) = 32),
    stored_size   bigint      NOT NULL CHECK (stored_size >= 0),
    released_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (connection_id, object_key)
);
