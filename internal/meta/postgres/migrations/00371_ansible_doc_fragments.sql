-- quader:phase expand
--
-- The documentation fragments of a collection version (formats/ansible.md R-ANS-063, Q-ANS-9940), which the entries of other collections
-- take over when they are read: one row per attribute of plugins/doc_fragments/<fragment>.py that could be read, of a local repository's
-- archives and of the archives a remote has cached. Derived data beside ansible_changelogs: written with it from the same read of the
-- archive (ansible_changelogs.generator says by which code), not exported by a backup (R-BAK-004) and rebuilt by the job
-- ansible-reindex; deleting the version, the item or the repository deletes the rows.
CREATE TABLE ansible_doc_fragments (
    repo_id   bigint NOT NULL,
    name      text   COLLATE "C" NOT NULL,
    version   text   COLLATE "C" NOT NULL,
    -- The fragment's name without the collection, and the attribute of its class: DOCUMENTATION, or the one a name's last part means.
    fragment  text   COLLATE "C" NOT NULL CHECK (length(fragment) BETWEEN 1 AND 256),
    attribute text   COLLATE "C" NOT NULL CHECK (length(attribute) BETWEEN 1 AND 256),
    -- The options, attributes, notes, requirements and see-also entries, shaped as an entry's are; at most 1 MiB (docgen.Limits.Entry).
    doc       jsonb  NOT NULL,
    PRIMARY KEY (repo_id, name, version, fragment, attribute),
    FOREIGN KEY (repo_id, name, version) REFERENCES ansible_collection_versions (repo_id, name, version) ON DELETE CASCADE
);
