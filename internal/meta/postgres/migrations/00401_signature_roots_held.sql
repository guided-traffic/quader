-- quader:phase expand
--
-- The hold of the public Sigstore root and of npm's keys after a restore (signatures.md R-SIG-017, R-SIG-041, Q-SIG-8430): the replay of
-- a journaled refresh that took something away puts the restored document out of use until a refresh succeeds or a release ships that
-- state. Each of the first two columns is the number of the TUF snapshot its document is held for, 0 while it is not held: a number of the
-- update repository, which a restore must not raise (00100). roots_let_go_at is the time of the last replayed refresh that let a kept
-- version go: the numbers before it and after it do not order, so a release ends the hold only when it was built after that time.
ALTER TABLE signature_settings
    ADD COLUMN trusted_root_held_for bigint      NOT NULL DEFAULT 0 CHECK (trusted_root_held_for >= 0),
    ADD COLUMN npm_keys_held_for     bigint      NOT NULL DEFAULT 0 CHECK (npm_keys_held_for >= 0),
    ADD COLUMN roots_let_go_at       timestamptz NULL;
