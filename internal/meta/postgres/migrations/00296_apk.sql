-- quader:phase expand
--
-- The table of the apk format (formats/alpine.md R-APK-003, R-APK-004, R-APK-013, R-APK-014). It carries no blob reference (storage.md
-- R-STOR-003 rule 1); the items do. It is written by the storage hooks in the transaction that writes, trashes or restores the item.
--
-- apk_packages is a row per package file a local repository took: its path, its architecture directory (dir, the unit an index build
-- reads, R-APK-009) and that directory's architecture, the package's name, version and own architecture (the directory's or noarch),
-- its generation (v2, v3), its identity (the SHA-1 of a v2 package's control member, the SHA-256 of a v3 package's ADB block), a v2
-- package's datahash, the file's SHA-256 (Q-APK-10) and the fields an index lists (R-APK-006). A row goes to the trash with its file
-- and comes back with it; it goes with its item when the file is removed for good, so a name and version may be published again
-- (Q-APK-10). The repository is reached through the item, which cascades from it: the table needs no statement in the purge of a
-- retired repository (Q-APK-25).
CREATE TABLE apk_packages (
    item_id           bigint      PRIMARY KEY REFERENCES items (id) ON DELETE CASCADE,
    repo_id           bigint      NOT NULL,
    path              text        COLLATE "C" NOT NULL CHECK (length(path) BETWEEN 1 AND 1024),
    dir               text        COLLATE "C" NOT NULL CHECK (length(dir) BETWEEN 1 AND 512),
    arch              text        COLLATE "C" NOT NULL CHECK (length(arch) BETWEEN 1 AND 64),
    name              text        COLLATE "C" NOT NULL CHECK (length(name) BETWEEN 1 AND 128),
    version           text        COLLATE "C" NOT NULL CHECK (length(version) BETWEEN 1 AND 128),
    package_arch      text        COLLATE "C" NOT NULL CHECK (length(package_arch) BETWEEN 1 AND 64),
    format            text        NOT NULL CHECK (format IN ('v2', 'v3')),
    identity          bytea       NOT NULL CHECK (octet_length(identity) IN (20, 32)),
    datahash          bytea       CHECK (datahash IS NULL OR octet_length(datahash) = 32),
    sha256            bytea       NOT NULL CHECK (octet_length(sha256) = 32),
    size              bigint      NOT NULL CHECK (size >= 0),
    installed_size    bigint      NOT NULL DEFAULT 0 CHECK (installed_size >= 0),
    description       text        NOT NULL DEFAULT '',
    url               text        NOT NULL DEFAULT '',
    license           text        NOT NULL DEFAULT '',
    origin            text        NOT NULL DEFAULT '',
    maintainer        text        NOT NULL DEFAULT '',
    commit            text        NOT NULL DEFAULT '',
    build_time        bigint      NOT NULL DEFAULT 0,
    provider_priority bigint      NOT NULL DEFAULT 0,
    depends           text[]      NOT NULL DEFAULT '{}',
    provides          text[]      NOT NULL DEFAULT '{}',
    install_if        text[]      NOT NULL DEFAULT '{}',
    replaces          text[]      NOT NULL DEFAULT '{}',
    signatures        jsonb       NOT NULL DEFAULT '[]',
    stored_at         timestamptz NOT NULL DEFAULT now(),
    state             text        NOT NULL DEFAULT 'live' CHECK (state IN ('live', 'trashed')),
    UNIQUE (repo_id, path),
    CHECK ((format = 'v2') = (datahash IS NOT NULL)),
    CHECK (package_arch = arch OR package_arch = 'noarch')
);

-- The live packages of an architecture directory: what an index build lists (R-APK-009).
CREATE INDEX apk_packages_dir ON apk_packages (repo_id, dir) WHERE state = 'live';

-- The files of a package version, live and in the trash (R-APK-014), and a package's stored versions, the newest upload first.
CREATE INDEX apk_packages_version ON apk_packages (repo_id, name, version);
CREATE INDEX apk_packages_stored ON apk_packages (repo_id, name, stored_at) WHERE state = 'live';
