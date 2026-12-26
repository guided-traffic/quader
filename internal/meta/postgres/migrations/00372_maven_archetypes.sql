-- quader:phase expand
--
-- Whether a file is the main JAR of an archetype is stored on its row (formats/maven.md R-MVN-4900): the descriptor in the JAR says so,
-- which is read once, when the JAR is stored. A JAR stored before is not marked until it is stored again.
ALTER TABLE maven_files ADD COLUMN archetype boolean NOT NULL DEFAULT false;

-- The archetypes of a repository in the order its archetype-catalog.xml is read, a page at a time, however large the repository.
-- The path is not in the key: beside the coordinates, which it repeats, a long one would not fit an index row.
CREATE INDEX maven_files_archetypes ON maven_files (repo_id, group_id, artifact_id, version) WHERE archetype AND removed_at IS NULL;
