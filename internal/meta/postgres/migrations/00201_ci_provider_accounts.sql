-- quader:phase expand
--
-- Provider connections and the accounts users connect at them (ci-federation.md R-CI-037, identity-and-authentication.md
-- R-AUTH-047). quader migrate writes ci_provider_connections from ci.providers of the values; the client secret is a mounted file
-- and never stored. A connection removed from the values deletes its accounts and their access through the cascades.
--
-- user_ci_account is the account link: no secret. user_ci_account_token is the provider's access token of one session, sealed with a
-- key derived from that session's cookie (secrets.SessionSealer): the database and the key ring alone do not open it. It ends with
-- its session: the trigger deletes the rows when the session ends for any reason, the cascade when the session row goes.
CREATE TABLE ci_provider_connections (
    name               text        PRIMARY KEY CHECK (name ~ '^[a-z0-9][a-z0-9._-]{1,63}$'),
    kind               text        NOT NULL CHECK (kind IN ('github', 'gitlab', 'bitbucket', 'forgejo')),
    web_url            text        NOT NULL,
    api_url            text        NOT NULL,
    -- NULL: no app registration, so users paste a token (always for forgejo).
    client_id          text,
    ca_bundle_ref      text,
    use_outbound_proxy boolean     NOT NULL DEFAULT false,
    applied_at         timestamptz NOT NULL DEFAULT now(),
    CHECK (kind <> 'forgejo' OR client_id IS NULL)
);

CREATE TABLE user_ci_account (
    id                  uuid        PRIMARY KEY,
    principal_id        uuid        NOT NULL REFERENCES principal (id) ON DELETE CASCADE,
    provider            text        NOT NULL REFERENCES ci_provider_connections (name) ON DELETE CASCADE,
    -- The provider's immutable ID of the account (GitHub and GitLab a number, Bitbucket a UUID) and its login when connected.
    provider_account_id text        NOT NULL CHECK (provider_account_id <> '' AND length(provider_account_id) <= 128),
    login               text        NOT NULL CHECK (length(login) <= 256),
    how                 text        NOT NULL CHECK (how IN ('app', 'token')),
    connected_at        timestamptz NOT NULL DEFAULT now(),
    last_used_at        timestamptz,
    UNIQUE (principal_id, provider, provider_account_id)
);
CREATE INDEX user_ci_account_provider ON user_ci_account (provider);
CREATE TRIGGER user_ci_account_kind BEFORE INSERT OR UPDATE OF principal_id ON user_ci_account
    FOR EACH ROW EXECUTE FUNCTION principal_kind_guard('principal_id', 'user');

CREATE TABLE user_ci_account_token (
    session_id uuid        NOT NULL REFERENCES ui_session (id) ON DELETE CASCADE,
    account_id uuid        NOT NULL REFERENCES user_ci_account (id) ON DELETE CASCADE,
    sealed     text        NOT NULL,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (session_id, account_id)
);
CREATE INDEX user_ci_account_token_account ON user_ci_account_token (account_id);
CREATE INDEX user_ci_account_token_expiry ON user_ci_account_token (expires_at);

-- Every end of a session (logout, idle, absolute, evicted, revoked, a disabled user, a re-authentication, a password change) ends the
-- provider access sealed with its cookie, in the statement that ends it.
CREATE FUNCTION ui_session_end_ci_access() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    DELETE FROM user_ci_account_token WHERE session_id = NEW.id;
    RETURN NULL;
END $$;
CREATE TRIGGER ui_session_end_ci_access AFTER UPDATE OF ended_at ON ui_session
    FOR EACH ROW WHEN (OLD.ended_at IS NULL AND NEW.ended_at IS NOT NULL)
    EXECUTE FUNCTION ui_session_end_ci_access();
