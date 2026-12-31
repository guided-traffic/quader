-- quader:phase expand
--
-- The argument specs of the roles of a collection version a remote repository has cached (formats/ansible.md R-ANS-052): the documentation
-- of such a version is the upstream's, which names its roles without their entry points, so they are read from the archive. One row per
-- role whose specs could be read, joined to the role's row of ansible_doc_entries when that is read. A table of its own, since the archive
-- and the documentation arrive in either order and each replaces its own rows whole. Derived data beside ansible_changelogs: written with
-- it from the same read of the archive (ansible_changelogs.generator says by which code), not exported by a backup (R-BAK-004) and rebuilt
-- by the job ansible-reindex; deleting the version, the item or the repository deletes the rows.
CREATE TABLE ansible_role_specs (
    repo_id           bigint NOT NULL,
    name              text   COLLATE "C" NOT NULL,
    version           text   COLLATE "C" NOT NULL,
    role              text   COLLATE "C" NOT NULL CHECK (length(role) BETWEEN 1 AND 256),
    short_description text   NOT NULL DEFAULT '',
    -- The entry points in the form of ansible_doc_entries.doc of a role; at most 1 MiB (docgen.Limits.Entry).
    doc               jsonb  NOT NULL,
    -- The folded words, as ansible_doc_entries.search_text.
    search_text       text   NOT NULL DEFAULT '' CHECK (length(search_text) <= 4096),
    search            tsvector GENERATED ALWAYS AS (to_tsvector('simple', search_text)) STORED,
    PRIMARY KEY (repo_id, name, version, role),
    FOREIGN KEY (repo_id, name, version) REFERENCES ansible_collection_versions (repo_id, name, version) ON DELETE CASCADE
);

CREATE INDEX ansible_role_specs_search ON ansible_role_specs USING gin (search);
