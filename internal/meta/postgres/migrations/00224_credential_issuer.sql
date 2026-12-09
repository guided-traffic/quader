-- quader:phase expand
--
-- A credential reads as external while the user who issued it is external (authorization.md Q-AUTHZ-430): a technical
-- token's secret and a CI mapping record that user, and the authentication stage asks the principal cache for the user's status
-- with every request, so the user's own flag, a group's mark, a membership change and an identity provider's group sync reach every
-- credential the user issued, whichever path changed it.
--
-- issuer_id is the user who issued a token's secret: the caller when it is a user, the presenting token's issuer when a token of a
-- service account issued it (a rotation, a derivation), none for a configuration or a command. written_by is the user who last
-- created or replaced a mapping, by the same rule. A user's deletion sets both to NULL; *_was_external keeps what the user was at
-- that moment, so a credential an external user issued never reads as internal again because its issuer is gone.
-- Pre-alpha, no data path (Q-ARCH-340): the rows of an earlier release record no issuer and read as before.

ALTER TABLE api_token
    ADD COLUMN issuer_id uuid NULL REFERENCES principal (id) ON DELETE SET NULL,
    ADD COLUMN issuer_was_external boolean NOT NULL DEFAULT false;
CREATE INDEX api_token_issuer ON api_token (issuer_id) WHERE issuer_id IS NOT NULL;

ALTER TABLE ci_mappings
    ADD COLUMN written_by uuid NULL REFERENCES principal (id) ON DELETE SET NULL,
    ADD COLUMN writer_was_external boolean NOT NULL DEFAULT false;
CREATE INDEX ci_mappings_written_by ON ci_mappings (written_by) WHERE written_by IS NOT NULL;

-- The status of a user as the principal cache derives it (R-AUTH-044), read before the row goes: its own flag or a group that marks
-- its members external; the local administrator never is. It runs before the foreign keys clear the references, while the user's
-- memberships still exist.
CREATE FUNCTION issuer_gone() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF EXISTS (SELECT 1 FROM app_user u
                WHERE u.principal_id = OLD.id AND NOT u.is_break_glass
                  AND (u.external OR EXISTS (SELECT 1 FROM group_membership m JOIN user_group g ON g.principal_id = m.group_id
                                              WHERE m.member_id = OLD.id AND g.members_external))) THEN
        UPDATE api_token SET issuer_was_external = true WHERE issuer_id = OLD.id;
        UPDATE ci_mappings SET writer_was_external = true WHERE written_by = OLD.id;
    END IF;
    RETURN OLD;
END $$;
CREATE TRIGGER principal_issuer_gone BEFORE DELETE ON principal
    FOR EACH ROW WHEN (OLD.kind = 'user') EXECUTE FUNCTION issuer_gone();
