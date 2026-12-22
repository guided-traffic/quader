-- quader:phase expand
--
-- The time of the newest entry of the revocation journal a key of the stored-secret ring signed (R-ARCH-021, Q-HA-590): a restore to an
-- earlier point in time replays entries of that key, so it is needed as long as such a restore is possible. A key that signed none
-- has none.
ALTER TABLE secret_key_canary ADD COLUMN journal_signed_until timestamptz;
