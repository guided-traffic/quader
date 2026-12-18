A local repository holds the artifacts your organization deploys, in the Maven 2 layout that Maven and Gradle read and deploy to.

- One URL takes releases and snapshots: `{{.RegistryURL}}`. A repository can be narrowed to one of the two kinds in its advanced settings.
- A release file never changes. The same bytes again are answered `200`, other bytes `409` for everybody, as Maven caches a release for good.
- A snapshot is deployed as timestamped builds. A file sent by its `-SNAPSHOT` name, as sbt 1 publishes, becomes a file of a build Quader stamps. Every build stays downloadable by its stamped name; the version's page lists the earlier ones.
- Quader computes every `maven-metadata.xml` and every checksum file itself; what a client sends of them is discarded.
- A deployed POM must name the coordinates of its path, its parent's applied; Quader refuses one that does not.
