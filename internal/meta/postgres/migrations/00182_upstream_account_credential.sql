-- quader:phase expand
--
-- The credentials of declared upstream accounts the replicas have read (repositories-and-proxy.md R-REPO-077, Q-REPO-495): one row per
-- repository of the project upstream, file of its account and keyed fingerprint of the file's value. The first replica that reads a value
-- inserts its row and, in the same transaction, records repository.upstream_account.credential_changed; a replica that reads the same value
-- later inserts nothing, so a rotation is one event however many replicas read it. The fingerprint is an HMAC-SHA-256 under the random key of
-- upstream_account_fingerprint_key, which the key ring seals (R-ARCH-021): the database alone offers no offline guess of a token, and a
-- rotation of the ring reseals the key and keeps every fingerprint.

CREATE TABLE upstream_account_fingerprint_key (
    singleton  boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    -- v1:<key id>:<base64>, registered with internal/secrets
    sealed_key text    NOT NULL
);

CREATE TABLE upstream_account_credential (
    repository_id bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    file          text        NOT NULL CHECK (file IN ('username', 'password')),
    fingerprint   bytea       NOT NULL CHECK (octet_length(fingerprint) = 32),
    first_seen_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (repository_id, file, fingerprint)
);
