# The Maven catalogue's recorded answers

Answers kept as they came, for the unit tests of the catalogue ([catalogue_lookup_test.go](../../catalogue_lookup_test.go),
remote-curation.md R-CUR-029):

| File | Request | Answer |
|---|---|---|
| `gradle-shadow-metadata.xml` | `GET https://plugins.gradle.org/m2/com/gradleup/shadow/com.gradleup.shadow.gradle.plugin/maven-metadata.xml` on 2026-12-18 | 200, `Content-Type: application/xml; charset=UTF-8`, 1,736 bytes; the document declares `encoding='US-ASCII'` and holds only ASCII bytes |
