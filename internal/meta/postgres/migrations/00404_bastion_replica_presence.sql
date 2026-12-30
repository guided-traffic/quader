-- quader:phase expand
--
-- Which replica of a Bastion runs, is silent or is an earlier one (bastion.md R-BAS-133, Q-BAS-78240), read from three times of its
-- contact, each NULL while it is not known or has not happened:
--   first_contact_at      the replica's first contact, set when its row is written. The rows written before this step stay NULL: a time
--                         taken from the step would make every old row look like the successor of a replica that is silent.
--   left_at               its goodbye: the last status of a replica that stopped in order.
--   disable_confirmed_at  when its status first named the disable in force. It counts only where it is later than the registration's
--                         disabled_at, which every change of the way sets anew, so the way is not kept beside it.
-- The contact's upsert writes the first alone; the statement that stores a replica's status writes the other two.
ALTER TABLE bastion_contact
    ADD COLUMN first_contact_at     timestamptz,
    ADD COLUMN left_at              timestamptz,
    ADD COLUMN disable_confirmed_at timestamptz;

-- When a registration's revision last moved, NULL for not since this step: what a replica's applied revision is judged late by. A
-- trigger of the column and not the statements, because the revision is raised by the triggers of 00147 and 00158 and by the restore.
ALTER TABLE principal ADD COLUMN revision_at timestamptz;

CREATE FUNCTION principal_revision_time() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    NEW.revision_at := now();
    RETURN NEW;
END
$$;

CREATE TRIGGER principal_revision_time BEFORE UPDATE OF revision ON principal
    FOR EACH ROW WHEN (NEW.kind = 'bastion' AND NEW.revision IS DISTINCT FROM OLD.revision)
    EXECUTE FUNCTION principal_revision_time();
