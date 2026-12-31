-- quader:phase expand
--
-- A write into a root of a local rpm repository holds the root's row for its commit only (formats/rpm.md R-RPM-009, Q-RPM-72130). The
-- triggers that raise change_seq and keep the sums are constraint triggers, which run at the commit; a transaction with a pre-commit step
-- runs them there, by rpm_roots_settle(). They run for every writer, the cascade of an item's deletion included, and a savepoint that is
-- rolled back takes its changes with it. A backup's load runs with them off, as with every trigger of a user.
DROP TRIGGER rpm_packages_mark_ins ON rpm_packages;
DROP TRIGGER rpm_packages_mark_upd ON rpm_packages;
DROP TRIGGER rpm_packages_mark_del ON rpm_packages;
DROP TRIGGER rpm_root_files_mark ON rpm_root_files;
DROP FUNCTION rpm_roots_mark_insert();
DROP FUNCTION rpm_roots_mark_update();
DROP FUNCTION rpm_roots_mark_delete();

-- A change of a package's row takes the row as it was out of its root and puts the row as it is into its own. The root is raised by what
-- changes its listing: a row that comes, leaves or moves, not one whose sizes alone change. A root is created only for a package that comes:
-- the deletion of a repository removes its items before its row. octet_length of a stored frame reads its length, not the frame.
CREATE FUNCTION rpm_packages_settle() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    mark int := 1;
BEGIN
    IF TG_OP = 'UPDATE' THEN
        mark := CASE WHEN NEW.state <> OLD.state OR NEW.root <> OLD.root THEN 1 ELSE 0 END;
    END IF;
    IF TG_OP <> 'INSERT' AND OLD.state = 'live' THEN
        UPDATE rpm_roots r
           SET change_seq = r.change_seq + mark,
               dirty_since = CASE WHEN mark = 1 THEN COALESCE(r.dirty_since, now()) ELSE r.dirty_since END,
               packages = r.packages - 1,
               primary_bytes = r.primary_bytes - OLD.primary_bytes,
               filelists_bytes = r.filelists_bytes - OLD.filelists_bytes,
               other_bytes = r.other_bytes - OLD.other_bytes,
               kept_bytes = r.kept_bytes - OLD.kept_bytes,
               primary_frame_bytes = r.primary_frame_bytes - octet_length(OLD.primary_xml),
               filelists_frame_bytes = r.filelists_frame_bytes - octet_length(OLD.filelists_xml),
               other_frame_bytes = r.other_frame_bytes - octet_length(OLD.other_xml)
         WHERE r.repo_id = OLD.repo_id AND r.root = OLD.root;
    END IF;
    IF TG_OP <> 'DELETE' AND NEW.state = 'live' THEN
        INSERT INTO rpm_roots (repo_id, root, packages, primary_bytes, filelists_bytes, other_bytes, kept_bytes, primary_frame_bytes,
                               filelists_frame_bytes, other_frame_bytes)
        VALUES (NEW.repo_id, NEW.root, 1, NEW.primary_bytes, NEW.filelists_bytes, NEW.other_bytes, NEW.kept_bytes,
                octet_length(NEW.primary_xml), octet_length(NEW.filelists_xml), octet_length(NEW.other_xml))
        ON CONFLICT (repo_id, root) DO UPDATE
           SET change_seq = rpm_roots.change_seq + mark,
               dirty_since = CASE WHEN mark = 1 THEN COALESCE(rpm_roots.dirty_since, now()) ELSE rpm_roots.dirty_since END,
               packages = rpm_roots.packages + 1,
               primary_bytes = rpm_roots.primary_bytes + EXCLUDED.primary_bytes,
               filelists_bytes = rpm_roots.filelists_bytes + EXCLUDED.filelists_bytes,
               other_bytes = rpm_roots.other_bytes + EXCLUDED.other_bytes,
               kept_bytes = rpm_roots.kept_bytes + EXCLUDED.kept_bytes,
               primary_frame_bytes = rpm_roots.primary_frame_bytes + EXCLUDED.primary_frame_bytes,
               filelists_frame_bytes = rpm_roots.filelists_frame_bytes + EXCLUDED.filelists_frame_bytes,
               other_frame_bytes = rpm_roots.other_frame_bytes + EXCLUDED.other_frame_bytes;
    END IF;
    RETURN NULL;
END $$;

CREATE CONSTRAINT TRIGGER rpm_packages_settle AFTER INSERT OR DELETE ON rpm_packages
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION rpm_packages_settle();

-- The condition is read with the statement, so an update that changes nothing a root counts leaves no trigger to run.
CREATE CONSTRAINT TRIGGER rpm_packages_settle_upd AFTER UPDATE ON rpm_packages
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW
    WHEN ((OLD.state = 'live' OR NEW.state = 'live')
          AND (OLD.state, OLD.root, OLD.primary_bytes, OLD.filelists_bytes, OLD.other_bytes, OLD.kept_bytes,
               octet_length(OLD.primary_xml), octet_length(OLD.filelists_xml), octet_length(OLD.other_xml))
              IS DISTINCT FROM
              (NEW.state, NEW.root, NEW.primary_bytes, NEW.filelists_bytes, NEW.other_bytes, NEW.kept_bytes,
               octet_length(NEW.primary_xml), octet_length(NEW.filelists_xml), octet_length(NEW.other_xml)))
    EXECUTE FUNCTION rpm_packages_settle();

CREATE CONSTRAINT TRIGGER rpm_root_files_mark AFTER INSERT OR UPDATE OR DELETE ON rpm_root_files
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION rpm_root_files_mark();

-- rpm_roots_settle runs what the transaction's changes left the triggers to do, and what it changes after it at once.
CREATE FUNCTION rpm_roots_settle() RETURNS void LANGUAGE plpgsql AS $$
BEGIN
    SET CONSTRAINTS rpm_packages_settle, rpm_packages_settle_upd, rpm_root_files_mark IMMEDIATE;
END $$;
