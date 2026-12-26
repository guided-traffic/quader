Quader answers a refusal on Maven's addresses with one line of text, `<code>: <detail>`. {{if eq .Client "sbt"}}sbt 1 prints the status alone, `Server returned HTTP response code: 409 for URL: <url>`, and the table says each code's cause; sbt 2 prints the line after the status{{else}}{{if eq .Client "gradle"}}Gradle{{else}}Maven{{end}} prints the status line{{end}}; `curl` the text.

| Status | Code | Why | What to do |
|---|---|---|---|
| 400 | `invalid_path` | The path is outside the Maven 2 layout, a checksum file or `maven-metadata.xml` was sent through `/files/`, or the file is `archetype-catalog.xml`, which Quader computes | Deploy with your build tool to the repository's URL; an archetype you deploy is listed by itself |
| 400 | `invalid_version` | The version folder is no Maven version | Use a version of letters, digits, `.` and `-` |
| 400 | `invalid_pom` | The POM is no project's XML, gives an element of its identity twice, or names a coordinate by a `${…}` the POM alone does not resolve | Name the coordinates in the POM, or in its `<properties>` |
| 400 | `version_policy` | The repository takes releases only, or snapshots only | Deploy the other kind to another repository |
| 401 | `credentials_required` | The request carries no credential, and the repository is not open to anonymous readers | Add the token{{if eq .Client "maven"}}: a `<server>` whose `<id>` the repository names{{else if eq .Client "sbt"}}: the credentials file, named in `global.sbt`{{end}} |
| 401 | `invalid_token` | The token is malformed, unknown, expired or revoked | Create a new token |
| 403 | `forbidden` | The token is valid and lacks the permission: deploy to deploy, delete to delete | Ask for the permission, or use a token whose scope includes it |
| 403 | `shadows_remote_package` | The first deploy of this artifact would replace one a remote member of a virtual repository serves | A holder of manage deploys it, or claims the group first |
| 404 | `not_found` | The file does not exist here or is hidden from you | Check the coordinates; a client sends no credential after a `404` |
| 405 | `method_not_allowed` | A deploy to a remote repository, which takes none | Deploy to a local repository, or through a virtual one |
| 405 | `no_deploy_target` | A deploy to a virtual repository without a deployment target | Deploy to one of its local members |
| 409 | `maven_file_exists` | A release file, or a build's, is stored or was deleted with other bytes | Deploy a new version: a release never changes |
| 409 | `pom_coordinates` | The POM's coordinates, its parent's applied, are not its path's | Deploy the POM at the path of its own coordinates |
| 409 | `checksum_mismatch` | A checksum file does not match the file it names | Deploy the file again |
| 409 | `snapshot_checksum_without_file` | A checksum file was sent by a snapshot's `-SNAPSHOT` name before its file, or by another token than its file | Publish again: the file first, then its checksum files |
| 413 | `payload_too_large` | The file is larger than the upload limit of the repository | Ask an administrator about the limit |
| 429 | `rate_limited` | Too many requests, or too many rejected credentials from your address | Wait for the period of `Retry-After` |
| 502 | `upstream_integrity_mismatch` | The upstream sent a file whose SHA-1 is not its `.sha1`'s; nothing was kept | Tell an administrator; do not work around it |
| 502 | `upstream_error` | The upstream answered with an error or with no Maven document, and nothing is stored | Retry later; tell an administrator when it persists |
| 503 | `malware_check_pending` | The file waits for its malware scan | {{if eq .Client "sbt"}}Run the publish again{{else}}{{if eq .Client "gradle"}}Gradle{{else}}Maven{{end}} retries it; when the build still fails, run it again{{end}} |
| 504 | `upstream_timeout` | The upstream did not answer in time, and nothing is stored | Retry later |

{{if eq .Client "sbt"}}`unauthorized: <url> (Quader)` while sbt loads the build means a credential the meta-build in `project/` does not get, or one of another realm: name the credentials file in `global.sbt`, not in `build.sbt`, and keep its `realm=Quader`.{{else if eq .Client "gradle"}}`Could not GET … Received status code 401` with the two properties set names a repository whose `name` is not the properties' prefix.{{else}}`status code: 401` with a `<server>` in place names a server whose `<id>` no repository, mirror or `distributionManagement` entry carries.{{end}} A failed checksum validation means a download's bytes differ from their checksum file: never turn the check off to get past it.
{{- if eq .Client "sbt"}}

- `PUT operation failed because the destination file exists and overwriting is disabled` is sbt's own refusal of a release published a second time: a release never changes, publish a new version.
- A plugin that resolves without Quader and not through it may be published only to an Ivy repository such as `repo.scala-sbt.org`; Quader serves the Maven layout alone. Use a version of the plugin on Maven Central.
- A repository that hides its existence answers `404` to sbt, which then never sends its credential: such a repository is not read by sbt.
- `400 invalid_path` on a plugin's publish to a local repository means `sbtPluginPublishLegacyMavenStyle := true`: a local takes the Maven-valid names sbt publishes by default; remove the setting. A remote serves both names.
{{- end}}
