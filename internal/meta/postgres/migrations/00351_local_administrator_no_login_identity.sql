-- quader:phase expand
--
-- The local administrator holds no login identity, linked or pending (identity-and-authentication.md R-AUTH-014, Q-AUTH-695): it is
-- administrator by its kind, so a link would sign in whoever holds the subject as the administrator. The API answers 409
-- break_glass_immutable before it gets here, and the sign-in refuses a link that exists anyway. SQLSTATE AI013.
-- Pre-alpha, no data path (Q-ARCH-340): a link an earlier release accepted stays and signs in nobody.
CREATE FUNCTION user_identity_not_break_glass() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF EXISTS (SELECT 1 FROM app_user WHERE principal_id = NEW.user_id AND is_break_glass) THEN
        RAISE EXCEPTION 'the local administrator holds no login identity' USING ERRCODE = 'AI013';
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER user_identity_not_break_glass BEFORE INSERT OR UPDATE OF user_id ON user_identity
    FOR EACH ROW EXECUTE FUNCTION user_identity_not_break_glass();
