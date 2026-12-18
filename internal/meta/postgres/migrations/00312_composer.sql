-- quader:phase expand
--
-- The table of the Composer format (formats/composer.md R-COMPOSER-005, R-COMPOSER-009, R-COMPOSER-011). It carries no blob reference
-- (storage.md R-STOR-003 rule 1); the items do. It is written by the storage hook in the transaction that stores the archive.
--
-- composer_versions is a row per version a local repository took, keyed by the package's name in lower case (R-COMPOSER-003) and the
-- normalized version (R-COMPOSER-004), so that 1.2.0 and v1.2.0 meet one row. It holds the version as uploaded (the archive's path), the
-- sort key of Composer's order (internal/formats/composer/semver Key), in which a package's documents list the versions newest first,
-- the archive's SHA-1 (the dist's reference and shasum, which every composer.lock pins) and SHA-256, and the version's entry: the members
-- of the archive's composer.json the documents keep (Q-COMPOSER-15), a JSON object. published_at is the second the upload was stored,
-- the entry's published-time. state is live, trashed or deleted: the removal and the tombstone are package COMPOSER-3's.
CREATE TABLE composer_versions (
    repo_id            bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    name               text        COLLATE "C" NOT NULL CHECK (length(name) BETWEEN 3 AND 214),
    version_normalized text        COLLATE "C" NOT NULL CHECK (length(version_normalized) BETWEEN 1 AND 512),
    version            text        COLLATE "C" NOT NULL CHECK (length(version) BETWEEN 1 AND 256),
    sort_key           bytea       NOT NULL CHECK (octet_length(sort_key) BETWEEN 1 AND 2048),
    sha1               bytea       NOT NULL CHECK (octet_length(sha1) = 20),
    sha256             bytea       NOT NULL CHECK (octet_length(sha256) = 32),
    entry              bytea       NOT NULL CHECK (octet_length(entry) BETWEEN 2 AND 2097152),
    published_at       timestamptz NOT NULL DEFAULT now(),
    changed_at         timestamptz NOT NULL DEFAULT now(),
    state              text        NOT NULL DEFAULT 'live' CHECK (state IN ('live', 'trashed', 'deleted')),
    removed_at         timestamptz,
    PRIMARY KEY (repo_id, name, version_normalized),
    CHECK ((state = 'live') = (removed_at IS NULL))
);

-- The live versions of a package in Composer's order, the newest first: its documents (R-COMPOSER-005).
CREATE INDEX composer_versions_live ON composer_versions (repo_id, name, sort_key DESC) WHERE state = 'live';

-- The newest uploads of a package first: the stored versions of the package screens (R-COMPOSER-025).
CREATE INDEX composer_versions_published ON composer_versions (repo_id, name, published_at DESC) WHERE state = 'live';
