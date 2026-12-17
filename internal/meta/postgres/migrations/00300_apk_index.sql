-- quader:phase expand
--
-- The indexes and the keys of an apk repository (formats/alpine.md R-APK-006 to R-APK-012). Pre-alpha, no data path (Q-ARCH-340).
--
-- apk_index_dirs is a row per architecture directory of a local repository that holds or held a package: the unit of its index build
-- (R-APK-009) with the sequences every format's units carry (repositories-and-proxy.md R-REPO-081, Q-REPO-657). change_seq is raised
-- by every change of the directory's packages and by every change of the repository's keys; built_seq is the change_seq the published
-- pair of indexes was built from; generation counts the published pairs; signed_by are the fingerprints of the keys that signed them;
-- dirty_since is the first change no build has published. A build drops the row of a directory that holds no live package, with
-- its two generated items (R-APK-006). A restore raises both sequences by 2^32 (R-ARCH-009, tables_apk.go).
CREATE TABLE apk_index_dirs (
    repo_id       bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    dir           text        COLLATE "C" NOT NULL CHECK (length(dir) BETWEEN 1 AND 512),
    change_seq    bigint      NOT NULL DEFAULT 1,
    built_seq     bigint      NOT NULL DEFAULT 0,
    generation    bigint      NOT NULL DEFAULT 0,
    dirty_since   timestamptz DEFAULT now(),
    published_at  timestamptz,
    state         text        NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'current', 'failed')),
    reason        text        CHECK (length(reason) <= 256),
    signed_by     text[]      NOT NULL DEFAULT '{}',
    PRIMARY KEY (repo_id, dir)
);

-- The kind rsa of the key custody (repositories-and-proxy.md R-REPO-080, Q-REPO-658): abuild's raw RSA keys, which apk reads
-- (R-APK-010). Its fingerprint is the SHA-256 of the key's SubjectPublicKeyInfo in lower-case hexadecimal, its algorithm RSA (1), its
-- size 2048 to 8192 bits, its key name the file apk finds it by (<repository key>-<8 hex digits>.rsa.pub, Q-APK-5); it has no binding
-- time.
ALTER TABLE repo_signing_keys DROP CONSTRAINT repo_signing_keys_kind;
ALTER TABLE repo_signing_keys ADD CONSTRAINT repo_signing_keys_kind CHECK (
    (kind = 'openpgp' AND fingerprint ~ '^[0-9A-F]{40}$' AND algorithm IN (1, 22) AND bound_since IS NOT NULL AND key_name IS NULL)
    OR (kind = 'rsa' AND fingerprint ~ '^[0-9a-f]{64}$' AND algorithm = 1 AND bits BETWEEN 2048 AND 8192 AND bound_since IS NULL
        AND key_name ~ '^[a-z0-9][a-z0-9._-]{0,63}-[0-9a-f]{8}\.rsa\.pub$')
);
