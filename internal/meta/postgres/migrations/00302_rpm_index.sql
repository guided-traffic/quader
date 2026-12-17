-- quader:phase expand
--
-- The index build of a local rpm repository (formats/rpm.md R-RPM-005, R-RPM-006, R-RPM-011, R-RPM-012). Pre-alpha, no data path
-- (Q-ARCH-340).
--
-- rpm_roots becomes the unit of the build with the columns every format's units carry (repositories-and-proxy.md R-REPO-081,
-- Q-REPO-657): generation counts the published generations, published_at is the time the current one is dated with (repomd.xml's
-- revision, R-RPM-012), signed_by the fingerprint of the key that signed it, dirty_since the first change no build has published, state
-- and reason the outcome of the last build. retired_at is set when a change of the folder depth left the root above or below the depth:
-- its files stay for rpm.metadata_keep and then go with the row (R-RPM-002, Q-RPM-46). A restore raises both sequences by 2^32
-- (R-ARCH-009, tables.go of internal/formatdata/rpm).
ALTER TABLE rpm_roots
    ADD COLUMN generation   bigint      NOT NULL DEFAULT 0,
    ADD COLUMN dirty_since  timestamptz DEFAULT now(),
    ADD COLUMN published_at timestamptz,
    ADD COLUMN state        text        NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'current', 'failed')),
    ADD COLUMN reason       text        CHECK (length(reason) <= 256),
    ADD COLUMN signed_by    text[]      NOT NULL DEFAULT '{}',
    ADD COLUMN retired_at   timestamptz;

-- rpm_root_generations is a published generation of a root: the content-addressed files its repomd.xml names, as their path below the
-- root and their SHA-256 (hex), and when a newer generation superseded it. The retention rule of R-REPO-081 reads them; a build drops
-- the rows of the generations whose files it gave up.
CREATE TABLE rpm_root_generations (
    repo_id       bigint      NOT NULL,
    root          text        COLLATE "C" NOT NULL,
    generation    bigint      NOT NULL CHECK (generation >= 1),
    built_seq     bigint      NOT NULL,
    files         jsonb       NOT NULL,
    superseded_at timestamptz,
    PRIMARY KEY (repo_id, root, generation),
    FOREIGN KEY (repo_id, root) REFERENCES rpm_roots (repo_id, root) ON DELETE CASCADE
);

-- rpm_root_files is an attached document of a root (R-RPM-011, Q-RPM-16, Q-RPM-44): its group file, module metadata or advisories as
-- uploaded, at most rpm's MaxDocumentBytes (16 MiB), checked at the upload. A new upload replaces the root's document of the name.
CREATE TABLE rpm_root_files (
    repo_id     bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    root        text        COLLATE "C" NOT NULL CHECK (length(root) <= 1024),
    name        text        NOT NULL CHECK (name IN ('comps.xml', 'modules.yaml', 'updateinfo.xml')),
    body        bytea       NOT NULL CHECK (octet_length(body) BETWEEN 1 AND 16777216),
    sha256      bytea       NOT NULL CHECK (octet_length(sha256) = 32),
    uploaded_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (repo_id, root, name)
);

-- A raise keeps the first unpublished change's time (R-REPO-081): the three triggers of rpm_packages set dirty_since with change_seq.
CREATE OR REPLACE FUNCTION rpm_roots_mark_insert() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO rpm_roots (repo_id, root)
    SELECT DISTINCT n.repo_id, n.root FROM new_rows n WHERE n.state = 'live'
    ON CONFLICT (repo_id, root) DO UPDATE
       SET change_seq = rpm_roots.change_seq + 1, dirty_since = COALESCE(rpm_roots.dirty_since, now());
    RETURN NULL;
END $$;

CREATE OR REPLACE FUNCTION rpm_roots_mark_update() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO rpm_roots (repo_id, root)
    SELECT o.repo_id, o.root FROM old_rows o JOIN new_rows n USING (item_id)
     WHERE o.state = 'live' AND (n.state <> o.state OR n.root <> o.root)
    UNION
    SELECT n.repo_id, n.root FROM old_rows o JOIN new_rows n USING (item_id)
     WHERE n.state = 'live' AND (n.state <> o.state OR n.root <> o.root)
    ON CONFLICT (repo_id, root) DO UPDATE
       SET change_seq = rpm_roots.change_seq + 1, dirty_since = COALESCE(rpm_roots.dirty_since, now());
    RETURN NULL;
END $$;

CREATE OR REPLACE FUNCTION rpm_roots_mark_delete() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE rpm_roots r SET change_seq = r.change_seq + 1, dirty_since = COALESCE(r.dirty_since, now())
      FROM (SELECT DISTINCT o.repo_id, o.root FROM old_rows o WHERE o.state = 'live') d
     WHERE r.repo_id = d.repo_id AND r.root = d.root;
    RETURN NULL;
END $$;

-- An attached document written, replaced or removed changes what its root lists, as a package does; the deletion of a repository
-- removes its documents before its row, so a removal creates no root.
CREATE FUNCTION rpm_root_files_mark() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        UPDATE rpm_roots r SET change_seq = r.change_seq + 1, dirty_since = COALESCE(r.dirty_since, now())
         WHERE r.repo_id = OLD.repo_id AND r.root = OLD.root;
        RETURN NULL;
    END IF;
    INSERT INTO rpm_roots (repo_id, root) VALUES (NEW.repo_id, NEW.root)
    ON CONFLICT (repo_id, root) DO UPDATE
       SET change_seq = rpm_roots.change_seq + 1, dirty_since = COALESCE(rpm_roots.dirty_since, now());
    RETURN NULL;
END $$;

CREATE TRIGGER rpm_root_files_mark AFTER INSERT OR UPDATE OR DELETE ON rpm_root_files
    FOR EACH ROW EXECUTE FUNCTION rpm_root_files_mark();
