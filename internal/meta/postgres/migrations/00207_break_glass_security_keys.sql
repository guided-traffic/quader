-- quader:phase expand
--
-- The second factor of the local administrator (R-AUTH-048, Q-AUTH-618). A security key's assertion answers a challenge the
-- browser carries in a sealed cookie; the challenge route writes no row. A sign-in whose assertion was accepted claims the
-- challenge's SHA-256 here in one statement before its password is verified, so an assertion is accepted once, on whichever replica
-- it arrives. A row is needed only until the challenge expires (two minutes); every claim deletes the expired ones.
CREATE TABLE break_glass_challenge_used (
    challenge_sha256 bytea       PRIMARY KEY CHECK (octet_length(challenge_sha256) = 32),
    expires_at       timestamptz NOT NULL
);

-- The declared security key a local administrator session was opened with, by its name in auth.break_glass.security_keys; null for a
-- session opened with the password alone. A replica refuses the session once the key is no longer declared, and one opened with the
-- password alone once any key is.
ALTER TABLE ui_session ADD COLUMN break_glass_key text;
ALTER TABLE ui_session ADD CONSTRAINT ui_session_break_glass_key
    CHECK (auth_method = 'break_glass' OR break_glass_key IS NULL);
