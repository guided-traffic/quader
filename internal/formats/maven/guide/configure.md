{{if eq .Client "gradle"}}Gradle reads the repository from the `repositories` block of `build.gradle`, or of `settings.gradle` inside `dependencyResolutionManagement` for every project of a build. The block's `name` is the name the token's properties start with.

In the Kotlin DSL the block reads:

```kotlin
maven {
    name = "quader"
    url = uri("{{.RegistryURL}}")
    credentials(PasswordCredentials::class)
}
```

Gradle resolves plugins through `pluginManagement { repositories { … } }` in `settings.gradle`: put the same block there for a remote of the Gradle Plugin Portal, or a virtual repository over one.{{if eq .Class "local"}}

The build's own repositories, such as `mavenCentral()`, stay beside the block, and Gradle reads them past Quader. For everything else, the one address is {{if .ProjectVirtual}}`{{.ProjectVirtual}}`, this project's virtual repository: its block{{else}}a virtual repository of your project: its block, which the guide of a virtual Maven repository under **Guides** shows,{{end}} in their place brings Maven Central through Quader.{{end}}{{else if eq .Client "sbt"}}sbt reads the repositories and the credential from files of your user, for every build and for the build of `project/`, which resolves the plugins.
{{if eq .Class "local"}}
- `resolvers += "quader" at …` in `build.sbt` adds this repository beside Maven Central and the build's other resolvers, which sbt still reads past Quader. A plugin of this repository needs the same line in `project/plugins.sbt`.
- For everything else, the one address is {{if .ProjectVirtual}}`{{.ProjectVirtual}}`, this project's virtual repository: its setup makes{{else}}a virtual repository of your project: its setup, which the guide of a virtual Maven repository under **Guides** shows, makes{{end}} sbt read Maven Central, the plugins and sbt itself through Quader.
{{else}}
- `~/.sbt/repositories` names `local` and this repository, and `-Dsbt.override.build.repos=true` in `~/.config/sbt/sbtopts` makes sbt read them alone: for sbt itself, its plugins and every build, in place of Maven Central and the resolvers a build names. A build reads nothing past Quader, so the repository serves sbt and Scala too, as a remote of Maven Central or a virtual repository over one does.
- A plugin published only to an Ivy repository, such as `repo.scala-sbt.org`, is then not found: Quader serves the Maven layout alone.
{{end}}{{if not .Anonymous}}- `~/.sbt/quader.credentials` holds the token, and only you can read it. The `global.sbt` of sbt 1 (`~/.sbt/1.0/`) and of sbt 2 (`~/.config/sbt/2/`) names it, so the build of `project/` gets it too: a credential in `build.sbt` does not reach that build, whose resolve then fails with `unauthorized`.
{{end}}
In CI, run the same commands in the job before sbt{{if not .Anonymous}}, with the token in the job's secret variable `{{.TokenEnvVar}}`. sbt reads neither Coursier's `COURSIER_CREDENTIALS` nor its `credentials.properties`{{end}}.{{else}}Maven reads `~/.m2/settings.xml` for every build of your user.
{{if eq .Class "local"}}
- The profile adds this repository beside Maven Central, with snapshots on: Maven asks both for every dependency and plugin.
- For everything else, the one address is {{if .ProjectVirtual}}`{{.ProjectVirtual}}`, this project's virtual repository: its setup sends{{else}}a virtual repository of your project: its setup, which the guide of a virtual Maven repository under **Guides** shows, sends{{end}} Maven Central and every repository a POM names through Quader.
{{else}}
- The mirror of `*` sends every repository to this one: Maven Central, and the repositories a POM names. A build reads nothing past Quader.
- The profile turns snapshots on: Maven's own Maven Central takes releases alone, and a mirror takes what the repositories it stands for take.
{{end}}- The server's `<id>` is the one the {{if ne .Class "local"}}mirror, the {{end}}profile and `distributionManagement` name: one server carries the token for all of them.

In CI, keep the file in the project (`.mvn/settings.xml`) and run `mvn -s .mvn/settings.xml`.{{end}}
