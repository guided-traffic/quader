-- quader:phase expand
--
-- Whether an image's findings are those of a finished detection (vulnerability-scanning.md R-VULN-015, Q-VULN-64580): the record of a
-- detection sets it, and the record of a row the job worked off without one, in a repository whose images are not scanned, clears it, as
-- does the resolution of the repository's findings. A pull passes the missing-data rule by it, and an image without it reads as one that waits for its scan. db_digest says only what is due: it names
-- the database in use in both records. A row kept before the column counts as not detected until its next detection.
ALTER TABLE vuln_image_scan ADD COLUMN detected boolean NOT NULL DEFAULT false;

-- An image's stored grade is due when its mark changes too: a detection of a row without one leaves the state as it was. The function of
-- 00194 with that comparison.
CREATE OR REPLACE FUNCTION package_grade_due_image() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        INSERT INTO package_grade_due (repo_id, name) SELECT DISTINCT n.repo_id, n.name FROM new_rows n;
    ELSIF TG_OP = 'DELETE' THEN
        INSERT INTO package_grade_due (repo_id, name) SELECT DISTINCT o.repo_id, o.name FROM old_rows o;
    ELSE
        INSERT INTO package_grade_due (repo_id, name)
        SELECT DISTINCT n.repo_id, n.name
          FROM new_rows n JOIN old_rows o ON o.repo_id = n.repo_id AND o.name = n.name AND o.digest = n.digest
         WHERE o.state IS DISTINCT FROM n.state OR o.os_eosl IS DISTINCT FROM n.os_eosl OR o.detected IS DISTINCT FROM n.detected;
    END IF;
    RETURN NULL;
END $$;
