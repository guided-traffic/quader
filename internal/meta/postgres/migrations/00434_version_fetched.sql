-- quader:phase expand
--
-- Whether a version of a local repository holds files that a copy brought out of a remote repository under its name and its version is
-- stored on its row (vulnerability-scanning.md R-VULN-010, Q-VULN-78610): true for as long as the version is stored, also once a file of the
-- repository's own joined it, which ends package_versions.upstream; false for every other version, a remote's own rows included. The
-- vulnerability scanning alone reads it. InsertPackageVersion and MarkVersionFetched write it.
ALTER TABLE package_versions ADD COLUMN fetched boolean NOT NULL DEFAULT false;
