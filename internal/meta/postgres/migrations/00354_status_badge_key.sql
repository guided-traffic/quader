-- quader:phase expand
--
-- A kept status badge is keyed by the SHA-256 of its subject (api-and-ui.md R-API-087, Q-API-650): a file's subject is a slash and its
-- path of up to 4,096 bytes (repository.MaxPathBytes), which an index over the text does not hold once it does not compress. The
-- statements of queries/status_badges.sql compute the hash from the subject they are given; the subject stays in the row, since the job
-- status-badges reads the address from it. Its bound is the longest subject there is, counted in bytes as the path's rule counts.
--
-- The kept rows are derived: they go, and the next request of each address reads it live and writes its row again.
DELETE FROM status_badge;
ALTER TABLE status_badge
    DROP CONSTRAINT status_badge_pkey,
    DROP CONSTRAINT status_badge_subject_check,
    ADD COLUMN subject_sha256 bytea NOT NULL CHECK (octet_length(subject_sha256) = 32),
    ADD CONSTRAINT status_badge_subject_check CHECK (subject <> '' AND octet_length(subject) <= 4097),
    ADD PRIMARY KEY (repository_id, subject_sha256, version);
