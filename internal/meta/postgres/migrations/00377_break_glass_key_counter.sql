-- quader:phase expand
--
-- The signature counter of the local administrator's security keys (R-AUTH-048, Q-AUTH-20124): the highest value an accepted
-- assertion of the credential reported. A counter that does not grow means that a second device may hold the key; the sign-in is
-- recorded so and not refused. Passkeys that keep no counter report 0 and stay at 0.
CREATE TABLE break_glass_key_counter (
    credential_id bytea       PRIMARY KEY,
    sign_count    bigint      NOT NULL CHECK (sign_count BETWEEN 0 AND 4294967295),
    updated_at    timestamptz NOT NULL DEFAULT now()
);

-- The login providers (auth.oidc.providers) the replica lists, by ID (R-AUTH-009, Q-AUTH-20123): the worker's repeat of the end of a
-- removed provider's sessions waits until no live replica lists the provider any more.
ALTER TABLE replica ADD COLUMN login_providers text[] NOT NULL DEFAULT '{}';
