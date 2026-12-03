-- quader:phase expand
--
-- The stored grade of a package (api-and-ui.md Q-UI-373, H-980 closed): the list sorts by grade on the server over the whole list. A
-- package row keeps the rank of R-VULN-038 of the grade of its newest version in its repository (grade_rank, worse higher) and that version
-- (grade_version); the list uses a rank only where grade_version is the newest version the caller sees, so a version the caller may not
-- read never orders a row. NULL is not graded yet, or a package without a version.
--
-- package_grade_due is the work of the job vuln-grade: the (repository, name) pairs whose grade may have changed. The statement triggers
-- below append to it whenever a finding, an image scan or a version of a package is written; the job reads the pairs in id order, grades
-- them and deletes them in one transaction. A pair is appended, never merged: the table has no unique key, so a writer never waits for
-- another transaction on it, and the job reads each pair once however often it was appended.
ALTER TABLE packages
    ADD COLUMN grade_rank    bigint,
    ADD COLUMN grade_version text;

CREATE TABLE package_grade_due (
    id      bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    repo_id bigint NOT NULL,
    name    text   NOT NULL
);

-- Every package is graded once after the migration; the job's first run reads them.
INSERT INTO package_grade_due (repo_id, name) SELECT repo_id, name FROM packages ORDER BY id;

-- A finding's write: a new or deleted finding, or one whose status or severity changed (what the grade counts).
CREATE FUNCTION package_grade_due_finding() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        INSERT INTO package_grade_due (repo_id, name) SELECT DISTINCT n.repo_id, n.package_name FROM new_rows n;
    ELSIF TG_OP = 'DELETE' THEN
        INSERT INTO package_grade_due (repo_id, name) SELECT DISTINCT o.repo_id, o.package_name FROM old_rows o;
    ELSE
        INSERT INTO package_grade_due (repo_id, name)
        SELECT DISTINCT n.repo_id, n.package_name
          FROM new_rows n JOIN old_rows o ON o.id = n.id
         WHERE o.status IS DISTINCT FROM n.status OR o.severity IS DISTINCT FROM n.severity OR o.version IS DISTINCT FROM n.version;
    END IF;
    RETURN NULL;
END $$;

CREATE TRIGGER vuln_finding_grade_ins AFTER INSERT ON vuln_finding
    REFERENCING NEW TABLE AS new_rows FOR EACH STATEMENT EXECUTE FUNCTION package_grade_due_finding();
CREATE TRIGGER vuln_finding_grade_upd AFTER UPDATE ON vuln_finding
    REFERENCING OLD TABLE AS old_rows NEW TABLE AS new_rows FOR EACH STATEMENT EXECUTE FUNCTION package_grade_due_finding();
CREATE TRIGGER vuln_finding_grade_del AFTER DELETE ON vuln_finding
    REFERENCING OLD TABLE AS old_rows FOR EACH STATEMENT EXECUTE FUNCTION package_grade_due_finding();

-- An image's scan: its state, and with it whether the image is checked, and the end of life of its OS.
CREATE FUNCTION package_grade_due_image() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        INSERT INTO package_grade_due (repo_id, name) SELECT DISTINCT n.repo_id, n.name FROM new_rows n;
    ELSIF TG_OP = 'DELETE' THEN
        INSERT INTO package_grade_due (repo_id, name) SELECT DISTINCT o.repo_id, o.name FROM old_rows o;
    ELSE
        INSERT INTO package_grade_due (repo_id, name)
        SELECT DISTINCT n.repo_id, n.name
          FROM new_rows n JOIN old_rows o ON o.repo_id = n.repo_id AND o.name = n.name AND o.digest = n.digest
         WHERE o.state IS DISTINCT FROM n.state OR o.os_eosl IS DISTINCT FROM n.os_eosl;
    END IF;
    RETURN NULL;
END $$;

CREATE TRIGGER vuln_image_scan_grade_ins AFTER INSERT ON vuln_image_scan
    REFERENCING NEW TABLE AS new_rows FOR EACH STATEMENT EXECUTE FUNCTION package_grade_due_image();
CREATE TRIGGER vuln_image_scan_grade_upd AFTER UPDATE ON vuln_image_scan
    REFERENCING OLD TABLE AS old_rows NEW TABLE AS new_rows FOR EACH STATEMENT EXECUTE FUNCTION package_grade_due_image();
CREATE TRIGGER vuln_image_scan_grade_del AFTER DELETE ON vuln_image_scan
    REFERENCING OLD TABLE AS old_rows FOR EACH STATEMENT EXECUTE FUNCTION package_grade_due_image();

-- A version's write: a new version, one trashed or restored, one deleted: the newest version may be another.
CREATE FUNCTION package_grade_due_version() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        INSERT INTO package_grade_due (repo_id, name)
        SELECT p.repo_id, p.name FROM packages p WHERE p.id IN (SELECT n.package_id FROM new_rows n);
    ELSIF TG_OP = 'DELETE' THEN
        INSERT INTO package_grade_due (repo_id, name)
        SELECT p.repo_id, p.name FROM packages p WHERE p.id IN (SELECT o.package_id FROM old_rows o);
    ELSE
        INSERT INTO package_grade_due (repo_id, name)
        SELECT p.repo_id, p.name
          FROM packages p
         WHERE p.id IN (SELECT n.package_id FROM new_rows n JOIN old_rows o ON o.id = n.id
                         WHERE o.trashed_at IS DISTINCT FROM n.trashed_at OR o.version IS DISTINCT FROM n.version
                            OR o.sort_key IS DISTINCT FROM n.sort_key);
    END IF;
    RETURN NULL;
END $$;

CREATE TRIGGER package_versions_grade_ins AFTER INSERT ON package_versions
    REFERENCING NEW TABLE AS new_rows FOR EACH STATEMENT EXECUTE FUNCTION package_grade_due_version();
CREATE TRIGGER package_versions_grade_upd AFTER UPDATE ON package_versions
    REFERENCING OLD TABLE AS old_rows NEW TABLE AS new_rows FOR EACH STATEMENT EXECUTE FUNCTION package_grade_due_version();
CREATE TRIGGER package_versions_grade_del AFTER DELETE ON package_versions
    REFERENCING OLD TABLE AS old_rows FOR EACH STATEMENT EXECUTE FUNCTION package_grade_due_version();
