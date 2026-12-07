-- quader:phase expand
--
-- The codename of a release line of the end-of-life data (vulnerability-scanning.md R-VULN-056, Q-VULN-340): Debian and Ubuntu name their
-- releases by it ("Bookworm", "Noble Numbat"), and a Debian repository's suite names a release by its first word (bookworm, noble), so the
-- index state says of each suite whether its release is supported. '' for a line the data names no codename of (Node.js, Kubernetes).
ALTER TABLE runtime_eol_line
    ADD COLUMN codename text COLLATE "C" NOT NULL DEFAULT '' CHECK (length(codename) <= 64);
