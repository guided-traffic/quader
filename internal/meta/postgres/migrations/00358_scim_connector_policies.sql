-- quader:phase expand
--
-- No permission policy names the SCIM connector (identity-and-authentication.md Q-AUTH-660, Q-AUTH-1360), as no role binding and no group
-- does since 00215: the identity provider's token holds no grant, whoever writes one. SQLSTATE AI012; the API answers 409
-- managed_by_config.
CREATE FUNCTION policy_entry_not_scim_connector() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF EXISTS (SELECT 1 FROM service_account WHERE principal_id = NEW.principal_id AND scim_connector) THEN
        RAISE EXCEPTION 'the SCIM connector is named in no permission policy' USING ERRCODE = 'AI012';
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER authz_policy_entry_scim_connector BEFORE INSERT OR UPDATE OF principal_id ON authz_policy_entry
    FOR EACH ROW EXECUTE FUNCTION policy_entry_not_scim_connector();
CREATE TRIGGER authz_project_policy_entry_scim_connector BEFORE INSERT OR UPDATE OF principal_id ON authz_project_policy_entry
    FOR EACH ROW EXECUTE FUNCTION policy_entry_not_scim_connector();
