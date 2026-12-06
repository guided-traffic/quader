-- quader:phase expand
--
-- The end of life of the runtimes package versions declare (vulnerability-scanning.md R-VULN-038, R-VULN-056, Q-VULN-304; H-982
-- closed): a version that cannot run on any supported release of the runtime it declares grades C at best, as an image on an OS at its
-- end of life.
--
-- runtime_eol_line holds the release lines of the products the formats declare (nodejs, dotnet, dotnetfx, ansible-core) as the last
-- import of the source eol (the task vuln-sync-eol, endoflife.date's /api/v1/products/full) read them, replaced as a whole by an import
-- that changed them. eol_from NULL is a line without an announced end; latest '' a line whose newest version the data does not name.
CREATE TABLE runtime_eol_line (
    product      text COLLATE "C" NOT NULL CHECK (length(product) BETWEEN 1 AND 64),
    line         text COLLATE "C" NOT NULL CHECK (length(line) BETWEEN 1 AND 64),
    release_date date,
    eol_from     date,
    latest       text COLLATE "C" NOT NULL DEFAULT '' CHECK (length(latest) <= 64),
    PRIMARY KEY (product, line)
);

-- vuln_source_state.ended_digest: for the source eol, the SHA-256 of the release lines that had ended on the day of the run that last
-- compared them. Every run of vuln-sync-eol (a 304 and the mode off included) computes the set again with the server's date; a set that
-- differs makes every package of the graded formats due for vuln-grade, so a line's end of life reaches the stored grades at most one
-- schedule interval after its day, without a new download. NULL before the first comparison and for every other source.
ALTER TABLE vuln_source_state ADD COLUMN ended_digest bytea;

-- package_runtimes: one row per runtime a stored version declares, by the product of the end-of-life data and the declaration as written
-- (npm's engines.node, a NuGet package's target frameworks, an Ansible collection's requires_ansible). Written where the version's facts are
-- written (a local publish's commit, a remote's fill or describe, NuGet's reading of a file list) by the format's extractor
-- (internal/packages/runtimes), and for what was stored before by the task describe. package_runtime_reads marks a version the extractor
-- read, with the extractor's version, as package_dependency_reads does for the dependencies (00139). Derived data, not exported.
CREATE TABLE package_runtimes (
    version_id bigint NOT NULL REFERENCES package_versions (id) ON DELETE CASCADE,
    product    text   COLLATE "C" NOT NULL CHECK (length(product) BETWEEN 1 AND 64),
    declared   text   COLLATE "C" NOT NULL CHECK (length(declared) BETWEEN 1 AND 256),
    PRIMARY KEY (version_id, product, declared)
);

CREATE TABLE package_runtime_reads (
    version_id bigint  PRIMARY KEY REFERENCES package_versions (id) ON DELETE CASCADE,
    reader     integer NOT NULL CHECK (reader >= 1)
);

-- A version's runtimes, written or removed, can change its package's stored grade (00194's work queue): the package is appended to
-- package_grade_due. A version that is deleted with its rows appends nothing here; its own trigger of 00194 does.
CREATE FUNCTION package_grade_due_runtime() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        INSERT INTO package_grade_due (repo_id, name)
        SELECT p.repo_id, p.name FROM packages p
         WHERE p.id IN (SELECT pv.package_id FROM package_versions pv WHERE pv.id IN (SELECT DISTINCT n.version_id FROM new_rows n));
    ELSE
        INSERT INTO package_grade_due (repo_id, name)
        SELECT p.repo_id, p.name FROM packages p
         WHERE p.id IN (SELECT pv.package_id FROM package_versions pv WHERE pv.id IN (SELECT DISTINCT o.version_id FROM old_rows o));
    END IF;
    RETURN NULL;
END $$;

CREATE TRIGGER package_runtimes_grade_ins AFTER INSERT ON package_runtimes
    REFERENCING NEW TABLE AS new_rows FOR EACH STATEMENT EXECUTE FUNCTION package_grade_due_runtime();
CREATE TRIGGER package_runtimes_grade_del AFTER DELETE ON package_runtimes
    REFERENCING OLD TABLE AS old_rows FOR EACH STATEMENT EXECUTE FUNCTION package_grade_due_runtime();
