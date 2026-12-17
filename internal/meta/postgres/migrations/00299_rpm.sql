-- quader:phase expand
--
-- The tables of the rpm format (formats/rpm.md R-RPM-002, R-RPM-005, R-RPM-009, R-RPM-010, R-RPM-013). They carry no blob reference
-- (storage.md R-STOR-003 rule 1); the items do. rpm_packages is written by the storage hooks in the transaction that writes, trashes or
-- restores the item.
--
-- rpm_packages is a row per package file a local repository took: its path, the metadata root it is indexed in (root, "" for the
-- repository's top, R-RPM-002), the package version it belongs to, the header's name, <EVR> and architecture, its <NEVRA> with the epoch
-- always written (the key of "a <NEVRA> once per root", R-RPM-010), whether it is a source package and a binary package's source
-- package, the file's SHA-256 and size, and its entries of the three metadata files as rendered at the upload, one zstd frame each
-- (R-RPM-005, Q-RPM-6). A row goes to the trash with its file and comes back with it; it goes with its item when the file is removed for
-- good. The repository is reached through the item, which cascades from it: the table needs no statement in the purge of a retired
-- repository.
CREATE TABLE rpm_packages (
    item_id       bigint      PRIMARY KEY REFERENCES items (id) ON DELETE CASCADE,
    repo_id       bigint      NOT NULL,
    version_id    bigint      NOT NULL,
    path          text        COLLATE "C" NOT NULL CHECK (length(path) BETWEEN 1 AND 1024),
    root          text        COLLATE "C" NOT NULL CHECK (length(root) <= 1024),
    name          text        COLLATE "C" NOT NULL CHECK (length(name) BETWEEN 1 AND 255),
    evr           text        COLLATE "C" NOT NULL CHECK (length(evr) BETWEEN 1 AND 1024),
    arch          text        COLLATE "C" NOT NULL CHECK (length(arch) BETWEEN 1 AND 255),
    nevra         text        COLLATE "C" NOT NULL CHECK (length(nevra) BETWEEN 1 AND 2048),
    source        boolean     NOT NULL,
    source_rpm    text        NOT NULL DEFAULT '',
    sha256        bytea       NOT NULL CHECK (octet_length(sha256) = 32),
    size          bigint      NOT NULL CHECK (size >= 0),
    primary_xml   bytea       NOT NULL,
    filelists_xml bytea       NOT NULL,
    other_xml     bytea       NOT NULL,
    stored_at     timestamptz NOT NULL DEFAULT now(),
    state         text        NOT NULL DEFAULT 'live' CHECK (state IN ('live', 'trashed')),
    UNIQUE (repo_id, path)
);

-- A <NEVRA> once per root among the live packages (R-RPM-010); also the live packages of a root, what an index build lists (R-RPM-012).
CREATE UNIQUE INDEX rpm_packages_nevra ON rpm_packages (repo_id, root, nevra) WHERE state = 'live';

-- The files of a package version, live and in the trash (R-RPM-013), and a package's stored versions, the newest upload first.
CREATE INDEX rpm_packages_version ON rpm_packages (version_id);
CREATE INDEX rpm_packages_stored ON rpm_packages (repo_id, name, stored_at) WHERE state = 'live';

-- rpm_roots is a row per metadata root of a local repository (R-RPM-012): change_seq, raised by every change of what the root lists, and
-- built_seq, the change_seq the root's last build listed (written by the index build, package RPM-5). A root whose change_seq is above
-- its built_seq waits for a build. A remote's roots are its upstream's and have no row; a retired repository of the built-in project
-- upstream, the only one the purge removes, is a remote, so the purge has nothing to take here.
CREATE TABLE rpm_roots (
    repo_id    bigint NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    root       text   COLLATE "C" NOT NULL CHECK (length(root) <= 1024),
    change_seq bigint NOT NULL DEFAULT 1 CHECK (change_seq >= 1),
    built_seq  bigint NOT NULL DEFAULT 0 CHECK (built_seq >= 0),
    PRIMARY KEY (repo_id, root)
);

-- What a root lists changes with every live row that is written, trashed, restored or removed for good, the removal by the cascade of an
-- item's deletion included, which runs no hook of the format. The triggers raise change_seq for every writer, so no caller can forget it.
CREATE FUNCTION rpm_roots_mark_insert() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO rpm_roots (repo_id, root)
    SELECT DISTINCT n.repo_id, n.root FROM new_rows n WHERE n.state = 'live'
    ON CONFLICT (repo_id, root) DO UPDATE SET change_seq = rpm_roots.change_seq + 1;
    RETURN NULL;
END $$;

CREATE FUNCTION rpm_roots_mark_update() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO rpm_roots (repo_id, root)
    SELECT o.repo_id, o.root FROM old_rows o JOIN new_rows n USING (item_id)
     WHERE o.state = 'live' AND (n.state <> o.state OR n.root <> o.root)
    UNION
    SELECT n.repo_id, n.root FROM old_rows o JOIN new_rows n USING (item_id)
     WHERE n.state = 'live' AND (n.state <> o.state OR n.root <> o.root)
    ON CONFLICT (repo_id, root) DO UPDATE SET change_seq = rpm_roots.change_seq + 1;
    RETURN NULL;
END $$;

-- A removal raises the root it leaves and creates none: the deletion of a repository removes its items before its row.
CREATE FUNCTION rpm_roots_mark_delete() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE rpm_roots r SET change_seq = r.change_seq + 1
      FROM (SELECT DISTINCT o.repo_id, o.root FROM old_rows o WHERE o.state = 'live') d
     WHERE r.repo_id = d.repo_id AND r.root = d.root;
    RETURN NULL;
END $$;

CREATE TRIGGER rpm_packages_mark_ins AFTER INSERT ON rpm_packages
    REFERENCING NEW TABLE AS new_rows FOR EACH STATEMENT EXECUTE FUNCTION rpm_roots_mark_insert();
CREATE TRIGGER rpm_packages_mark_upd AFTER UPDATE ON rpm_packages
    REFERENCING OLD TABLE AS old_rows NEW TABLE AS new_rows FOR EACH STATEMENT EXECUTE FUNCTION rpm_roots_mark_update();
CREATE TRIGGER rpm_packages_mark_del AFTER DELETE ON rpm_packages
    REFERENCING OLD TABLE AS old_rows FOR EACH STATEMENT EXECUTE FUNCTION rpm_roots_mark_delete();
