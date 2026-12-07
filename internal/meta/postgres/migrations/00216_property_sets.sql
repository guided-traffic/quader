-- quader:phase expand
--
-- Property sets (storage.md R-STOR-021): an administrator's named lists of property definitions, assigned to repositories, which
-- the UI offers when someone annotates an item of such a repository. The server does not enforce them: a property of an item is
-- written by the rules of R-STOR-020 whatever the sets say. The properties themselves are item_properties (00002).
--
-- property_sets: data, one row per set. revision is the set's ETag (R-API-012), registered as a revision column; an assignment
-- through a repository raises it too, so the set's editor never overwrites one it has not seen.
CREATE TABLE property_sets (
    name        text        PRIMARY KEY CHECK (name ~ '^[A-Za-z0-9._-]{1,64}$'),
    description text        NOT NULL DEFAULT '' CHECK (char_length(description) <= 1024),
    revision    bigint      NOT NULL DEFAULT 1 CHECK (revision >= 1),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    updated_by  uuid        NULL REFERENCES principal (id) ON DELETE SET NULL
);

-- property_set_entries: the definitions of a set in the editor's order (position). value_type says how the editor offers the
-- property: any value, one of the allowed values (single), or several of them (multi); a default is a value of the field.
CREATE TABLE property_set_entries (
    set_name       text   NOT NULL REFERENCES property_sets (name) ON DELETE CASCADE,
    position       int    NOT NULL CHECK (position >= 0),
    property       text   NOT NULL CHECK (char_length(property) BETWEEN 1 AND 255),
    value_type     text   NOT NULL CHECK (value_type IN ('any', 'single', 'multi')),
    default_value  text   NULL CHECK (char_length(default_value) <= 2400),
    allowed_values text[] NOT NULL DEFAULT '{}',
    PRIMARY KEY (set_name, property)
);

-- property_set_repositories: which repositories a set is assigned to. A set is deleted only once no repository holds it (409
-- property_set_in_use); a repository's rows go with it. Configuration: the purge of a retired well-known repository keeps them.
CREATE TABLE property_set_repositories (
    set_name text   NOT NULL REFERENCES property_sets (name) ON DELETE RESTRICT,
    repo_id  bigint NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    PRIMARY KEY (set_name, repo_id)
);
CREATE INDEX property_set_repositories_repo ON property_set_repositories (repo_id);
