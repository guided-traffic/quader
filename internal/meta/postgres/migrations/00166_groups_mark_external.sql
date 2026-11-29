-- quader:phase expand
--
-- A group marks its members external (R-AUTH-044, Q-AUTH-230): a user is external when its own flag is set or it is a member of
-- at least one group whose members_external is on. The installation's newUsersExternal goes without replacement: a new user's
-- own flag starts false and nothing but an administrator sets it. Pre-alpha, so no value is carried over.

ALTER TABLE auth_settings DROP COLUMN new_users_external;

ALTER TABLE user_group ADD COLUMN members_external boolean NOT NULL DEFAULT false;

-- A change of the switch changes the group's representation, so it moves the principal's revision (the ETag of the group, R-API-012).
DROP TRIGGER user_group_revision ON user_group;
CREATE TRIGGER user_group_revision AFTER UPDATE ON user_group
    FOR EACH ROW WHEN (OLD.description IS DISTINCT FROM NEW.description OR OLD.auto_join IS DISTINCT FROM NEW.auto_join
                       OR OLD.members_external IS DISTINCT FROM NEW.members_external)
    EXECUTE FUNCTION principal_revision_bump('principal_id');
