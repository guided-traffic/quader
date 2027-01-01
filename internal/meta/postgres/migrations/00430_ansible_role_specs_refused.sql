-- quader:phase expand
--
-- A role whose argument specs could not be read says so on its page (formats/ansible.md R-ANS-052): refused is the code of the generator's
-- warning (docs_yaml_refused and its kin), '' for specs that were read. ansible_role_specs then has a row for such a role of a local
-- version as well, whose specs that were read stand in its entry; the row's doc is an empty object and is not read. ansible_role_archives
-- says it of a role of its own, whose doc is NULL then. Derived data as the rest of both rows, written again by the job ansible-reindex.
ALTER TABLE ansible_role_specs ADD COLUMN refused text NOT NULL DEFAULT '' CHECK (length(refused) <= 64);
ALTER TABLE ansible_role_archives ADD COLUMN refused text NOT NULL DEFAULT '' CHECK (length(refused) <= 64);
