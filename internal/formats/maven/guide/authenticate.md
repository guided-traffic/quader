{{if .Anonymous}}This repository is open to anonymous readers: {{if eq .Client "gradle"}}Gradle{{else if eq .Client "sbt"}}sbt{{else}}Maven{{end}} reads it without a credential. A deploy always needs a token.
{{else}}{{if eq .Client "gradle"}}Gradle sends HTTP Basic credentials. `credentials(PasswordCredentials)` reads them from the properties `quaderUsername` and `quaderPassword`, named after the repository's `name`; the snippet appends them to `~/.gradle/gradle.properties`, which only you can read. Quader takes a Quader token as the password whatever the user name is.

In CI, set the two properties as variables of the job, `ORG_GRADLE_PROJECT_quaderUsername` and `ORG_GRADLE_PROJECT_quaderPassword`, from the job's secret.{{else if eq .Client "sbt"}}sbt sends HTTP Basic credentials from `~/.sbt/quader.credentials`, which the snippet writes: the realm `Quader`, the host of this repository's address, the user `quader` and the token as the password. Quader takes a Quader token as the password whatever the user name is. Keep the realm `Quader`, the one Quader announces: sbt picks a credential by its realm and host.

sbt resolves through Coursier, which sends the credential of a read only after a `401` of that realm. sbt 1 publishes through Ivy, which sends it from the first `PUT`'s `401` on; sbt 2 sends it at once.{{else}}Maven sends HTTP Basic credentials: those of the `<server>` in `settings.xml` whose `<id>` the repository names. Quader takes a Quader token as the password whatever the user name is; the snippet uses `quader`. `${env.QUADER_TOKEN}` makes Maven read the token from the environment at every build, so the file holds none.

Maven sends the credentials of a read only after a `401`, those of a deploy at once.{{end}}

A token that is present and wrong is refused with `401`; it never falls back to anonymous access.{{end}}
