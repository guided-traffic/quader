{{if eq .Client "gradle"}}Gradle reads the repository from the `repositories` block of `build.gradle`, or of `settings.gradle` inside `dependencyResolutionManagement` for every project of a build. The block's `name` is the name the token's properties start with.

In the Kotlin DSL the block reads:

```kotlin
maven {
    name = "quader"
    url = uri("{{.RegistryURL}}")
    credentials(PasswordCredentials::class)
}
```

Gradle resolves plugins through `pluginManagement { repositories { … } }` in `settings.gradle`: put the same block there for a remote of the Gradle Plugin Portal, or a virtual repository over one.{{else}}Maven reads `~/.m2/settings.xml` for every build of your user.
{{if eq .Class "local"}}
- The profile adds this repository beside Maven Central, with snapshots on: Maven asks both for every dependency and plugin.
{{else}}
- The mirror of `*` sends every repository to this one: Maven Central, and the repositories a POM names. A build reads nothing past Quader.
- The profile turns snapshots on: Maven's own Maven Central takes releases alone, and a mirror takes what the repositories it stands for take.
{{end}}- The server's `<id>` is the one the {{if ne .Class "local"}}mirror, the {{end}}profile and `distributionManagement` name: one server carries the token for all of them.

In CI, keep the file in the project (`.mvn/settings.xml`) and run `mvn -s .mvn/settings.xml`.{{end}}
