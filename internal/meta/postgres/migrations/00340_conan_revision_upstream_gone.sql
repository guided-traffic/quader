-- quader:phase expand
--
-- A remote's revision its upstream no longer lists (repositories-and-proxy.md R-REPO-079, formats/conan.md Q-CONAN-79): when Quader
-- learned it, on the database clock; NULL while the upstream lists it, and on every local revision. Set and cleared in the transaction of a
-- fill whose revisions list leaves the revision out or names it again, and set after the upstream's 404 or 410 of a document of the
-- revision; never by a request of its own. Without a default, so the step rewrites no row.
ALTER TABLE conan_revisions ADD COLUMN upstream_gone_at timestamptz;
