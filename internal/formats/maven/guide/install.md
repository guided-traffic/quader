{{if eq .Client "gradle"}}Gradle adds a dependency by its coordinates, `group:artifact:version`, in the `dependencies` block. A range (`[4.0,5.0)`), `4.+` and `latest.release` are resolved from the artifact's `maven-metadata.xml`.{{else if eq .Client "sbt"}}sbt adds a dependency in `build.sbt` by its three coordinates, `"<groupId>" % "<artifactId>" % "<version>"`. The artifact ID is written as stored, a Scala library's suffix included (`lib_2.13`), so the line takes `%`, not `%%`. A range (`[4.0,5.0)`) and `latest.integration` are resolved from the artifact's `maven-metadata.xml`.

A plugin goes into `project/plugins.sbt`, such as `addSbtPlugin("org.acme" % "sbt-acme" % "1.2.0")`, and is resolved {{if eq .Class "local"}}through this repository when that file names its resolver too{{else}}through this repository like any dependency{{end}}.{{else}}Maven adds a dependency by its coordinates in the POM's `<dependencies>`:

```xml
<dependency>
  <groupId>org.acme</groupId>
  <artifactId>http-client</artifactId>
  <version>4.2.0</version>
</dependency>
```

`mvn dependency:get -Dartifact=<groupId>:<artifactId>:<version>` fetches one artifact into `~/.m2/repository` without a project.{{end}}

A snapshot version (`4.3-SNAPSHOT`) resolves to its newest build; a build's stamp (`4.3-20261213.101500-7`) names that build alone.{{if eq .Client "sbt"}} sbt keeps a snapshot it resolved for `COURSIER_TTL`, 24 hours by default, before it asks again; `COURSIER_TTL=0s sbt update` reads a newer build at once.{{end}} A version's page names its coordinates; its files' checksums stand in their details.
