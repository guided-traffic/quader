-- quader:phase expand
--
-- When the advisories of a package changed by Quader's clock (formats/pub.md R-PUB-020, Q-PUB-29520): the sync replaces a record's
-- entries of vuln_affected and deletes a record its source no longer has, after which nothing there says that the package's advisories
-- changed. One row per name, its newest time; no reference to the record, which may be gone.
CREATE TABLE vuln_name_left (
    ecosystem text        NOT NULL,
    name      text        NOT NULL,  -- normalized by the format, as vuln_affected.name
    left_at   timestamptz NOT NULL,
    PRIMARY KEY (ecosystem, name)
);

-- When the state went from empty to complete, at the first import and at the one after a restore: a time of every name of the ecosystem.
ALTER TABLE vuln_source_state ADD COLUMN read_anew_at timestamptz;
