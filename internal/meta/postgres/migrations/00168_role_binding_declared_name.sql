-- quader:phase expand
--
-- A binding authz.role_bindings declares keeps the name it was declared for (R-AUTHZ-010, Q-AUTHZ-235): quader migrate resolves a
-- declaration by its kind and name on every run, and refuses to bind the role to another principal than the one it bound for the
-- same declaration, instead of moving it to whoever holds the name now. A binding of the API has none.

ALTER TABLE authz_role_binding ADD COLUMN declared_name text;

UPDATE authz_role_binding b SET declared_name = p.name
  FROM principal p
 WHERE p.id = b.principal_id AND b.source = 'configuration';

ALTER TABLE authz_role_binding
    ADD CONSTRAINT authz_role_binding_declared_name CHECK ((source = 'configuration') = (declared_name IS NOT NULL));
