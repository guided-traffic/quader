-- quader:phase expand
--
-- Whether a version of a local repository is an upstream's is stored on its row (repositories-and-proxy.md R-REPO-023, storage.md
-- Q-STOR-810): true for a version a remote repository fetched and a copy brought under its name and its version, false for every other
-- one, a remote's own rows included. A name that holds only such versions is not the repository's own: its first version that is none
-- runs the shadowing check and the automatic claim. InsertPackageVersion writes it; an own file stored in the version ends it.
ALTER TABLE package_versions ADD COLUMN upstream boolean NOT NULL DEFAULT false;
