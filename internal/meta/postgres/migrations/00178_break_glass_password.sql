-- quader:phase expand
--
-- The break-glass passwords the replicas have mounted (R-AUTH-014, Q-AUTH-610). Each row is the keyed fingerprint of one
-- password file's content, HMAC-SHA-256 under the key of break_glass_fingerprint_key, numbered in the order a replica first
-- recorded it: the highest generation is the newest password. A replica records its file at start and when it notices a change;
-- a file whose fingerprint has a lower generation than the newest is a password that was replaced, and that replica refuses the
-- local login. The order is the database's, so no replica's clock decides which password is newer; first_seen_at is shown only.
-- The key is sealed by the stored-secret key ring (R-ARCH-021) and is not derived from it, so a rotation of the ring reseals it
-- and leaves every fingerprint as it is; the database alone does not hold what an offline guess of the password needs.
CREATE TABLE break_glass_fingerprint_key (
    singleton   boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    sealed_key  text    NOT NULL
);

CREATE TABLE break_glass_password (
    generation     bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    fingerprint    bytea       NOT NULL UNIQUE CHECK (octet_length(fingerprint) = 32),
    first_seen_at  timestamptz NOT NULL DEFAULT now()
);

-- The generation of the password a break-glass session was opened with. Only a session of the newest generation is valid.
ALTER TABLE ui_session ADD COLUMN break_glass_generation bigint;
ALTER TABLE ui_session ADD CONSTRAINT ui_session_break_glass_generation
    CHECK (auth_method = 'break_glass' OR break_glass_generation IS NULL);
