-- quader:phase expand
--
-- The search in the control data of Debian packages (formats/debian.md R-DEB-030, Q-DEB-73950): the statement DebFindVersions tests
-- control ~ textfold.Pattern of the text, and pg_trgm (00214) reads the trigrams of that pattern, so the index narrows to the files that
-- hold them and the operator checks those. Built in the step's transaction under SHARE on the table, during which an upload of a Debian
-- package and the description of a cached one wait.
CREATE INDEX deb_binaries_control_trgm ON deb_binaries USING gin (control gin_trgm_ops);
