{{if eq .Client "gradle"}}Gradle adds a dependency by its coordinates, `group:artifact:version`, in the `dependencies` block. A range (`[4.0,5.0)`), `4.+` and `latest.release` are resolved from the artifact's `maven-metadata.xml`.{{else}}Maven adds a dependency by its coordinates in the POM's `<dependencies>`:

```xml
<dependency>
  <groupId>org.acme</groupId>
  <artifactId>http-client</artifactId>
  <version>4.2.0</version>
</dependency>
```

`mvn dependency:get -Dartifact=<groupId>:<artifactId>:<version>` fetches one artifact into `~/.m2/repository` without a project.{{end}}

A snapshot version (`4.3-SNAPSHOT`) resolves to its newest build; a build's stamp (`4.3-20261213.101500-7`) names that build alone. A version's page names its coordinates; its files' checksums stand in their details.
