-- quader:phase expand
--
-- The tables of the CRAN format (formats/cran.md R-CRAN-003, R-CRAN-008, R-CRAN-010 to R-CRAN-012). They carry no blob reference
-- (storage.md R-STOR-003 rule 1); the items do. The storage hook writes them in the transaction that writes a package file.
--
-- cran_files is a row per package file a local repository took: its contrib directory and file name, the package's name and version as
-- its DESCRIPTION writes them, version_canon the version as R compares it (its parts as numbers, the zero parts at its end dropped:
-- 1.0-2 and 1.0.2.0 are 1.0.2), the file's digests and size, its Built ('' for a source package), and its DESCRIPTION's fields in their
-- order as JSON, every value in UTF-8 (R-CRAN-004), from which an index is rendered (R-CRAN-005). A directory holds a version once
-- (R-CRAN-012, Q-CRAN-15): a row in the trash holds it too. A row goes to the trash with its file and comes back with it; it goes with its
-- item when the file is removed for good. The repository is reached through the item, which cascades from it: the table needs no
-- statement in the purge of a retired repository.
CREATE TABLE cran_files (
    item_id       bigint      PRIMARY KEY REFERENCES items (id) ON DELETE CASCADE,
    repo_id       bigint      NOT NULL,
    dir           text        COLLATE "C" NOT NULL CHECK (length(dir) BETWEEN 11 AND 200),
    file          text        COLLATE "C" NOT NULL CHECK (octet_length(file) BETWEEN 1 AND 255),
    name          text        COLLATE "C" NOT NULL CHECK (length(name) BETWEEN 2 AND 128),
    version       text        COLLATE "C" NOT NULL CHECK (length(version) BETWEEN 3 AND 64),
    version_canon text        COLLATE "C" NOT NULL CHECK (length(version_canon) BETWEEN 1 AND 64),
    sha256        bytea       NOT NULL CHECK (octet_length(sha256) = 32),
    md5           bytea       NOT NULL CHECK (octet_length(md5) = 16),
    size          bigint      NOT NULL CHECK (size >= 0),
    built         text        NOT NULL DEFAULT '' CHECK (octet_length(built) <= 512),
    description   bytea       NOT NULL CHECK (octet_length(description) BETWEEN 2 AND 2097152),
    stored_at     timestamptz NOT NULL DEFAULT now(),
    state         text        NOT NULL DEFAULT 'live' CHECK (state IN ('live', 'trashed')),
    UNIQUE (repo_id, dir, file),
    UNIQUE (repo_id, dir, name, version_canon)
);

-- A package's stored versions, the newest upload first (R-API-029).
CREATE INDEX cran_files_stored ON cran_files (repo_id, name, stored_at) WHERE state = 'live';

-- cran_names is the one spelling a local repository holds of a name, keyed by the name folded to lower case (R-CRAN-003): an upload of
-- another spelling meets the row it collides with and waits for the commit that holds it. A local's names only, which no remote has: it
-- stays in the purge of a retired repository of the built-in project upstream, which is a remote.
CREATE TABLE cran_names (
    repo_id   bigint NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    name_fold text   COLLATE "C" NOT NULL CHECK (length(name_fold) BETWEEN 2 AND 128),
    name      text   COLLATE "C" NOT NULL CHECK (length(name) BETWEEN 2 AND 128),
    PRIMARY KEY (repo_id, name_fold)
);

-- cran_directories is the revision of a contrib directory (R-CRAN-008): raised in the transaction of every change of the directory's
-- files, so that a rendering of its index is keyed by it and no replica serves an index older than the last commit. A restore of a backup
-- raises it as every revision column. changed_at is the time of the revision. Commits to one directory wait on its row in turn. A local's
-- directories only: a remote's index is its upstream's document, so the row stays in the purge of a retired remote.
CREATE TABLE cran_directories (
    repo_id    bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    dir        text        COLLATE "C" NOT NULL CHECK (length(dir) BETWEEN 11 AND 200),
    revision   bigint      NOT NULL DEFAULT 1 CHECK (revision >= 1),
    changed_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (repo_id, dir)
);
