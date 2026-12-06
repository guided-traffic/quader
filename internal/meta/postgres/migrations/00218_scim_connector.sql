-- quader:phase expand
--
-- The SCIM connector (identity-and-authentication.md R-AUTH-039, Q-AUTH-660): the one service account whose tokens the SCIM routes
-- accept. It holds no role and joins no group: its authority over users and groups is the SCIM handler's rules, never a grant, so a
-- leaked connector token reaches no repository, no policy and no other token. quader migrate creates and marks it while
-- auth.scim.enabled, and its declared token follows auth.scim.token_file.
ALTER TABLE service_account ADD COLUMN scim_connector boolean NOT NULL DEFAULT false;
CREATE UNIQUE INDEX service_account_one_scim_connector ON service_account (scim_connector) WHERE scim_connector;

-- The connector is no group member: a group's grants would reach the SCIM token. SQLSTATE AI012; the API answers 409
-- managed_by_config before it gets here.
CREATE FUNCTION group_member_not_scim_connector() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF EXISTS (SELECT 1 FROM service_account WHERE principal_id = NEW.member_id AND scim_connector) THEN
        RAISE EXCEPTION 'the SCIM connector cannot be a group member' USING ERRCODE = 'AI012';
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER group_membership_scim_connector BEFORE INSERT OR UPDATE OF member_id ON group_membership
    FOR EACH ROW EXECUTE FUNCTION group_member_not_scim_connector();

-- The connector holds no system role either, for the same reason. SQLSTATE AI012.
CREATE FUNCTION role_binding_not_scim_connector() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF EXISTS (SELECT 1 FROM service_account WHERE principal_id = NEW.principal_id AND scim_connector) THEN
        RAISE EXCEPTION 'the SCIM connector holds no role' USING ERRCODE = 'AI012';
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER authz_role_binding_scim_connector BEFORE INSERT OR UPDATE OF principal_id ON authz_role_binding
    FOR EACH ROW EXECUTE FUNCTION role_binding_not_scim_connector();
