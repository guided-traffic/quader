-- The signing keys of Debian become the platform's custody of every format that signs an index it builds (repositories-and-proxy.md
-- R-REPO-080, formats/rpm.md Q-RPM-12): deb_signing_keys becomes repo_signing_keys, with the format and the kind of each key, the
-- name a kind may give its key and who promoted it. Pre-alpha, no data path (Q-ARCH-340):
--
--   - A sealed private key is bound to its table (R-ARCH-021), so one sealed under deb_signing_keys no longer opens. Every key of the
--     old table comes over retired, its private key erased and its certificate kept as the record of what signed (Q-REPO-641): a
--     Debian repository then has no primary key, its builds fail with no_signing_key, and its last generation stays served until a
--     next key is created and promoted.
--   - The kind's rules are one check per kind (repo_signing_keys_kind): openpgp has a v4 fingerprint, the algorithm RSA (1) or
--     EdDSALegacy (22), a binding time and no key name. A kind added later (Alpine's rsa, R-REPO-080) adds its branch to the check.
--
-- A key belongs to one repository, which has at most one primary and one next key (the partial unique indexes). The fingerprint is unique
-- in every state, every repository and every format, so a retired or withheld key cannot come back by import (Q-DEB-31). private_key is
-- NULL exactly in state retired; a withheld key keeps it. key_created is the key's own creation time (an hour before the creating
-- transaction for a generated key, Q-DEB-30), bound_since the creation time of its earliest valid binding self-signature (Q-DEB-40).
CREATE TABLE repo_signing_keys (
    id           uuid        PRIMARY KEY,
    repo_id      bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    format       text        NOT NULL CHECK (format ~ '^[a-z][a-z0-9]*(-+[a-z0-9]+)*$'),
    kind         text        NOT NULL,
    fingerprint  text        NOT NULL,
    key_name     text,
    algorithm    smallint    NOT NULL,
    bits         integer     NOT NULL CHECK (bits > 0),
    key_created  timestamptz NOT NULL,
    bound_since  timestamptz,
    state        text        NOT NULL CHECK (state IN ('primary', 'next', 'withheld', 'retired')),
    origin       text        NOT NULL CHECK (origin IN ('generated', 'imported')),
    public_key   text        NOT NULL CHECK (octet_length(public_key) <= 65536),
    private_key  text,
    created_at   timestamptz NOT NULL DEFAULT now(),
    created_by   uuid,
    promoted_at  timestamptz,
    promoted_by  uuid,
    withheld_at  timestamptz,
    retired_at   timestamptz,
    retired_by   uuid,
    CONSTRAINT repo_signing_keys_private CHECK ((state = 'retired') = (private_key IS NULL)),
    CONSTRAINT repo_signing_keys_kind CHECK (
        kind = 'openpgp' AND fingerprint ~ '^[0-9A-F]{40}$' AND algorithm IN (1, 22) AND bound_since IS NOT NULL AND key_name IS NULL
    )
);
CREATE UNIQUE INDEX repo_signing_keys_primary ON repo_signing_keys (repo_id) WHERE state = 'primary';
CREATE UNIQUE INDEX repo_signing_keys_next ON repo_signing_keys (repo_id) WHERE state = 'next';
CREATE UNIQUE INDEX repo_signing_keys_fpr ON repo_signing_keys (fingerprint);

INSERT INTO repo_signing_keys (id, repo_id, format, kind, fingerprint, algorithm, bits, key_created, bound_since, state, origin,
                               public_key, private_key, created_at, created_by, promoted_at, withheld_at, retired_at, retired_by)
SELECT id, repo_id, 'deb', 'openpgp', fingerprint, algorithm, bits, key_created, bound_since, 'retired', origin,
       public_key, NULL, created_at, created_by, promoted_at, NULL, COALESCE(retired_at, now()), retired_by
  FROM deb_signing_keys;

DROP TABLE deb_signing_keys;
