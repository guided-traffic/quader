-- quader:phase expand
--
-- Project and repository keys compare byte by byte (ha-and-helm.md, the database's settings): the two columns and their unique indexes
-- carried the collation the database was created with, so an operating-system collation update of the database server (the glibc 2.28
-- change of how `-` and `.` sort) could leave an index that misses a key or admits a duplicate until it is rebuilt. With COLLATE "C" the
-- order is the bytes', the same as the cursor of the repository list compares in Go (R-REPO-012), whatever the database's locale.
--
-- No other column needs it to stay comparable: every column that meets a key in a statement is a parameter or a literal (the default
-- collation, which yields to "C") or the other key, and an index on another table never serves a comparison with a key. The type change
-- rebuilds both tables and their indexes under an exclusive lock; both are small. A trigger that names a column in UPDATE OF blocks the
-- change of that column's type, so the two such triggers are dropped and created again unchanged.

DROP TRIGGER project_key_fixed ON project;
DROP TRIGGER repositories_upstream_fixed ON repositories;

ALTER TABLE project ALTER COLUMN key TYPE text COLLATE "C";
ALTER TABLE repositories ALTER COLUMN key TYPE text COLLATE "C";

CREATE TRIGGER project_key_fixed BEFORE UPDATE OF key ON project
    FOR EACH ROW WHEN (NEW.key IS DISTINCT FROM OLD.key) EXECUTE FUNCTION project_key_immutable();
CREATE TRIGGER repositories_upstream_fixed BEFORE UPDATE OF project_id, key, class, format ON repositories
    FOR EACH ROW WHEN (OLD.project_id = '00000000-0000-0000-0000-000000000100' OR NEW.project_id = '00000000-0000-0000-0000-000000000100')
    EXECUTE FUNCTION upstream_repository_fixed();
