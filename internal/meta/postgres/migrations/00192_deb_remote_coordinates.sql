-- quader:phase expand
--
-- The suites and components a parsed index listed a package file in when a Debian remote cached it (formats/debian.md R-DEB-025,
-- Q-DEB-13, the owner's decision of 2026-12-03): a virtual repository created, or a member added, after the upstream dropped the
-- package finds here where to list the file the remote still holds. The rows are written in the fill's transaction from the remote's
-- parsed index rows (deb_remote_entries) and go with the item; they reference no repository, so the purge of a retired repository and
-- the restore without remote caches remove them with the items they delete.
CREATE TABLE deb_remote_coordinates (
    item_id    bigint NOT NULL REFERENCES items (id) ON DELETE CASCADE,
    repo_id    bigint NOT NULL,
    suite      text   COLLATE "C" NOT NULL,
    component  text   COLLATE "C" NOT NULL,
    PRIMARY KEY (item_id, suite, component)
);
CREATE INDEX deb_remote_coordinates_suite ON deb_remote_coordinates (repo_id, suite, component, item_id);
