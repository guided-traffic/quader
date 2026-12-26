-- quader:phase expand
--
-- The tokens of a deleted Bastion registration stay known as revoked (bastion.md R-BAS-004, Q-BAS-15533): the deletion removes the
-- registration's principal and with it the rows of api_token, so its last step before that keeps here what the rejection of a revoked
-- token reads: the token's ID, its hash, its hint, the registration's name and when the token ended. A later use then writes
-- token.rejected (R-AUTH-023 step 4), at most once an hour (rejection_logged_at), until the task token-cleanup deletes the row
-- auth.tokens.retention_after_end after ended_at, as it deletes a revoked token's.
--
-- No row here ever authenticates: the lookup asks api_token first and this table only when it holds no such token. The name of the
-- registration is free for a new one, and a value the configuration declares again is a token of the new registration; when that one is
-- deleted too, its row replaces the older one of the same value. bastion_id references nothing: the registration is gone.
CREATE TABLE bastion_deleted_token (
    token_id            uuid        PRIMARY KEY,
    secret_sha256       bytea       NOT NULL UNIQUE CHECK (octet_length(secret_sha256) = 32),
    hint                text        NOT NULL,
    bastion_id          uuid        NOT NULL,
    bastion_name        text        NOT NULL,
    ended_at            timestamptz NOT NULL,
    rejection_logged_at timestamptz NULL
);
