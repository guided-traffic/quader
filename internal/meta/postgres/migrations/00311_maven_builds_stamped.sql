-- quader:phase expand
--
-- A snapshot build Quader stamped (formats/maven.md R-MVN-028, Q-MVN-54, Q-MVN-55): maven_builds.stamped marks a build that a deploy of a
-- base-version name (`<a>-<base>-SNAPSHOT.jar`, as sbt 1 publishes) opened, with Quader's number and clock. A base-version file joins the
-- version's newest build only when it is so marked and its uploader is the file's, so a build Maven, Gradle or sbt 2 stamped, a copied
-- build and a remote's are never joined: they keep false. The open build is read by the primary key, newest first; no index is added.
ALTER TABLE maven_builds ADD COLUMN stamped boolean NOT NULL DEFAULT false;
