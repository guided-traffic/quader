-- quader:phase expand
--
-- The facts of a recipe revision (formats/conan.md R-CONAN-027, Q-CONAN-63): what the reader of conanfile.py took of it as written, as JSON,
-- written once when the revision completes (an upload, a remote's fill, a copy takes the source's) and never changed, as the revision
-- never changes. A version shows, finds and depends by the facts of its newest recipe revision the repository holds. NULL for a package
-- revision, and for a recipe the reader could not read (Q-CONAN-41). Without a default, so the step rewrites no row.
ALTER TABLE conan_revisions ADD COLUMN recipe jsonb CHECK (recipe IS NULL OR (package_id = '' AND octet_length(recipe::text) <= 2097152));
