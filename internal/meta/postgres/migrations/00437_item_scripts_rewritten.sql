-- quader:phase expand
--
-- A script the package asks its installer to change before it runs it, by expanding macros in the text or formatting it with the package's own
-- fields (formats/rpm.md R-RPM-8530): what runs is then not yet what body says. An RPM scriptlet or trigger alone has the flag.
ALTER TABLE item_scripts ADD COLUMN rewritten boolean NOT NULL DEFAULT false;
