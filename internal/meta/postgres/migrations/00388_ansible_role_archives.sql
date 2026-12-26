-- quader:phase expand
--
-- What the archive of a role version a remote Ansible Galaxy repository cached says of the role (formats/ansible.md R-ANS-020, R-ANS-056,
-- Q-ANS-19880): the licence, the minimum Ansible version and the platforms of galaxy_info in meta/main.yml, and the entry points of the
-- argument specs. One row per archive, also for one that names nothing, so that it is read once: written in the transaction of the fill
-- (generator says by which code), not exported by a backup (R-BAK-004) and rebuilt by the job ansible-reindex. The row is the archive's:
-- it goes with the item, however that is removed. The role and the version are those of the item's version.
CREATE TABLE ansible_role_archives (
    item_id             bigint      PRIMARY KEY REFERENCES items (id) ON DELETE CASCADE,
    generator           integer     NOT NULL CHECK (generator >= 1),
    -- '' and an empty list: the archive does not name it.
    min_ansible_version text        NOT NULL DEFAULT '' CHECK (char_length(min_ansible_version) <= 64),
    licenses            jsonb       NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(licenses) = 'array'),
    platforms           jsonb       NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(platforms) = 'array'),
    -- The entry points, shaped as ansible_doc_entries.doc of a collection's role; NULL for none. At most 1 MiB (docgen.Limits.Entry).
    doc                 jsonb       NULL,
    short_description   text        NOT NULL DEFAULT '' CHECK (char_length(short_description) <= 300),
    search_text         text        NOT NULL DEFAULT '',
    read_at             timestamptz NOT NULL DEFAULT now()
);
