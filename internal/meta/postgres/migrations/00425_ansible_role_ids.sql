-- The id of a role is the upstream's text (formats/ansible.md R-ANS-020, Q-ANS-41580): a number, or, where the upstream is another Quader's
-- virtual repository, the number behind the tags of the members it came through. It compares byte by byte. The rows are derived from the
-- upstream's documents; their numbers are kept as text.
ALTER TABLE ansible_roles
    DROP CONSTRAINT ansible_roles_role_id_check,
    ALTER COLUMN role_id TYPE text COLLATE "C" USING role_id::text,
    ADD CONSTRAINT ansible_roles_role_id_check CHECK (role_id ~ '^([0-9a-f]{16}-){0,3}[1-9][0-9]{0,11}$');
