-- quader:phase expand
--
-- An Ollama key (identity-and-authentication.md R-AUTH-049, Q-AUTH-681) is the public key of an Ollama server that a user registers: a
-- row of api_token of the type olk, so that scope, expiry, endpoint binding, revocation with its causes, last use, notices, audit and the
-- token cache apply to it unchanged. secret_sha256 is the SHA-256 of the key's SSH wire blob, hint its OpenSSH fingerprint, and
-- public_key the line the user pasted, which only an olk row holds and the key list shows (its comment names the server).

ALTER TABLE api_token
    DROP CONSTRAINT api_token_type_check,
    ADD CONSTRAINT api_token_type_check CHECK (type IN ('pat', 'sat', 'cit', 'bst', 'olk')),
    ADD COLUMN public_key text NULL CHECK (public_key IS NULL OR char_length(public_key) <= 2048),
    ADD CONSTRAINT api_token_olk_public_key CHECK ((type = 'olk') = (public_key IS NOT NULL));
