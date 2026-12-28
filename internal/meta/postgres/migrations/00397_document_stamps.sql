-- quader:phase expand
--
-- The dates of the documents a replica makes at the request (formats/alpine.md R-APK-018, Q-APK-47; formats/composer.md R-COMPOSER-005,
-- Q-COMPOSER-4): what a client's If-Modified-Since is compared with is one row for every replica, dated by the database's clock.
--
-- document is the SHA-256 of what names the document (docstamp.Of: the repository, the path, the endpoint, the address it names and the
-- view it shows), content the SHA-256 of the bytes it was last served with, dated_at the second those bytes were first served, at least a
-- second after the date before. The row names no repository: what goes with one is a digest and a date, and a row goes 30 days after its
-- date (DocumentStampsPrune), after which the same bytes are dated anew. Transient: a restore starts without rows.
CREATE TABLE document_stamps (
    document bytea       PRIMARY KEY CHECK (octet_length(document) = 32),
    content  bytea       NOT NULL CHECK (octet_length(content) = 32),
    dated_at timestamptz NOT NULL
);

CREATE INDEX document_stamps_dated_at ON document_stamps (dated_at);
