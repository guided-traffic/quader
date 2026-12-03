-- quader:phase expand
--
-- The pool objects of a backup target that `quader backup verify` found damaged (backup-and-restore.md R-BAK-032 item 8, Q-BAK-84):
-- one row per target and pool object, written by verify for a pool object that is missing, of another size or does not hash or
-- authenticate to its digest. The next create run of that target inherits no such object: it copies the blob again from a connection's
-- copy and deletes the row once its manifest names the object written again. location is the target's endpoint, bucket and prefix
-- (config.BackupTarget.Location); pool is '-' for the plain pool object or the identifier of the storage key of an encrypted one.
CREATE TABLE backup_pool_damage (
    location text        NOT NULL CHECK (length(location) BETWEEN 1 AND 1024),
    sha256   bytea       NOT NULL CHECK (octet_length(sha256) = 32),
    pool     text        NOT NULL CHECK (pool = '-' OR pool ~ '^[a-z0-9-]{3,64}$'),
    kind     text        NOT NULL CHECK (kind IN ('missing', 'size_mismatch', 'digest_mismatch')),
    detail   text        NOT NULL DEFAULT '' CHECK (length(detail) <= 500),
    run_id   uuid,       -- the verify run that found it, when its run row was written
    found_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (location, sha256, pool)
);
