package maven

import "github.com/guided-traffic/quader/internal/formats"

// The clients of the format (R-MVN-020): Maven, and Gradle and sbt, which read and publish through the same URL (R-MVN-019,
// R-MVN-027).
const (
	ClientMaven  = "maven"
	ClientGradle = "gradle"
	ClientSbt    = "sbt"
)

// clients are the clients of the format, with the majors the e2e set runs (R-MVN-026, R-MVN-031): Maven 3, Gradle 9, sbt 1.
func clients() []formats.Client {
	return []formats.Client{
		{ID: ClientMaven, DisplayName: "Maven (mvn)", Versions: []string{"3"}},
		{ID: ClientGradle, DisplayName: "Gradle", Versions: []string{"9"}},
		{ID: ClientSbt, DisplayName: "sbt", Versions: []string{"1"}},
	}
}

// The names the templates spell although they read like a credential (kit check 8): settings.xml's element `<password>`, Gradle's
// type `PasswordCredentials` and the property `quaderPassword` it reads. None is a value.
func optionNames() []string { return []string{"password", "Password"} }

// credentialID is the one name of the credential in both clients (Q-MVN-45): the `<id>` of settings.xml's `<server>`, which the mirror,
// the profile's repository and distributionManagement name, and the `name` of Gradle's repository, from which Gradle reads the
// properties `quaderUsername` and `quaderPassword`. One name, so one server block serves a read through a virtual repository and a
// deploy to its local member.
const credentialID = "quader"

// loginUser is the user name of Basic: Quader reads the token as the password whatever the name (R-AUTH-001, R-MVN-018).
const loginUser = "quader"

// exampleArtifact is the example of an install snippet, the reader's to replace (R-API-030), the coordinates the spec's examples use.
const exampleArtifact = "org.acme:http-client"

// The parts of settings.xml (R-MVN-020). The server block is left out for an anonymous reader alone: Maven sends it only after a `401`
// (R-MVN-018), so a repository open to anonymous readers is read without it and deployed to with it. The password is the token's
// variable as the property `env.QUADER_TOKEN`: Maven 4 interpolates settings.xml from its properties alone, where the environment
// stands under `env.`, and leaves a bare `${QUADER_TOKEN}` as text; Maven 3 expands both (Q-MVN-49).
const (
	settingsHead = `<settings>
{{if not .Anonymous}}  <servers>
    <server>
      <id>` + credentialID + `</id>
      <username>` + loginUser + `</username>
      <password>` + formats.SetupTokenRefProp + `</password>
    </server>
  </servers>
{{end}}`
	// settingsMirror sends every repository a build names to the repository: a remote's and a virtual's reader reads nothing past it.
	settingsMirror = `  <mirrors>
    <mirror>
      <id>` + credentialID + `</id>
      <mirrorOf>*</mirrorOf>
      <url>{{xml .RegistryURL}}</url>
    </mirror>
  </mirrors>
`
	// settingsProfile adds the repository with snapshots on: Maven's own central takes releases alone, so a snapshot of the repository
	// would not resolve through the mirror without it (Maven merges the policies of the repositories a mirror stands for).
	settingsProfile = `  <profiles>
    <profile>
      <id>` + credentialID + `</id>
      <repositories>
        <repository>
          <id>` + credentialID + `</id>
          <url>{{xml .RegistryURL}}</url>
          <snapshots><enabled>true</enabled></snapshots>
        </repository>
      </repositories>
      <pluginRepositories>
        <pluginRepository>
          <id>` + credentialID + `</id>
          <url>{{xml .RegistryURL}}</url>
          <snapshots><enabled>true</enabled></snapshots>
        </pluginRepository>
      </pluginRepositories>
    </profile>
  </profiles>
  <activeProfiles>
    <activeProfile>` + credentialID + `</activeProfile>
  </activeProfiles>
</settings>
`
)

// distributionManagement is the deploy target of `mvn deploy` in the project's POM: releases and snapshots to the same URL, as one
// repository takes both (R-MVN-005); the credential is settings.xml's server of the same id.
const distributionManagement = `<distributionManagement>
  <repository>
    <id>` + credentialID + `</id>
    <url>{{xml .RegistryURL}}</url>
  </repository>
  <snapshotRepository>
    <id>` + credentialID + `</id>
    <url>{{xml .RegistryURL}}</url>
  </snapshotRepository>
</distributionManagement>
`

// gradleProperties appends the credential to Gradle's user properties, which `credentials(PasswordCredentials)` reads by the
// repository's name: the build files name no token (R-MVN-018). printf is a builtin, so the token stands in no process list; the file
// is the reader's alone.
const gradleProperties = `{{if not .Anonymous}}mkdir -p ~/.gradle && touch ~/.gradle/gradle.properties && chmod 600 ~/.gradle/gradle.properties
printf '` + credentialID + `Username=` + loginUser + `\n` + credentialID + `Password=%s\n' "` + formats.SetupTokenRef + `" >>~/.gradle/gradle.properties
{{end}}`

// gradleRepository is the repository block of build.gradle (Groovy DSL), indented for the block it stands in.
func gradleRepository(indent string) string {
	return indent + `maven {
` + indent + `    name = '` + credentialID + `'
` + indent + `    url = '{{.RegistryURL}}'
{{if not .Anonymous}}` + indent + `    credentials(PasswordCredentials)
{{end}}` + indent + `}
`
}

// sbtCredentials writes the credential both majors of sbt read (R-MVN-030, Q-MVN-59): a file of its own, the reader's alone, named in
// the global.sbt of sbt 1 and of sbt 2, which reach the build of project/ as no build.sbt does. Its realm is the one every Maven route
// announces (errors.go): Ivy picks a credential by realm and host, and Coursier sends it only after a 401 of that realm. Its host is the
// URL's without a port. The file is written whole, so a second run replaces the token; the line of each global.sbt is added once. The
// here-document reaches cat on its standard input, so the token stands in no process list.
const sbtCredentials = `{{if not .Anonymous}}mkdir -p ~/.sbt/1.0 ~/.config/sbt/2 && touch ~/.sbt/quader.credentials && chmod 600 ~/.sbt/quader.credentials
cat >~/.sbt/quader.credentials <<EOF
realm=Quader
host={{hostname .RegistryURL}}
user=` + loginUser + `
password=` + formats.SetupTokenRef + `
EOF
for f in ~/.sbt/1.0/global.sbt ~/.config/sbt/2/global.sbt; do
  grep -qsF quader.credentials "$f" || echo 'credentials += Credentials(Path.userHome / ".sbt" / "quader.credentials")' >>"$f"
done
{{end}}`

// sbtRepositories makes sbt read the repository alone, for sbt itself, its plugins and every build (R-MVN-030, Q-MVN-60), as Maven's
// mirror of `*` does: the launchers of sbt 1 and 2 read ~/.sbt/repositories, and the runner reads the override from the user's options
// file. `local` keeps what `publishLocal` wrote readable. The quoted here-document is written as it stands.
const sbtRepositories = `mkdir -p ~/.sbt ~/.config/sbt
cat >~/.sbt/repositories <<'EOF'
[repositories]
  local
  ` + credentialID + `: {{.RegistryURL}}
EOF
grep -qsxF -- -Dsbt.override.build.repos=true ~/.config/sbt/sbtopts || echo -Dsbt.override.build.repos=true >>~/.config/sbt/sbtopts
`

// sbtInstall is the dependency in build.sbt, the coordinates written apart by the package's head and leaf (architecture.md
// Q-ARCH-1380): `%` with the artifact ID as stored, its Scala suffix included, so no `%%`.
const sbtInstall = `libraryDependencies += "` + formats.SetupPackageHeadRef + `" % "` + formats.SetupPackageLeafRef + `" % "` + formats.SetupVersionRef + `"
`

// SetupTemplates are the client setup snippets of R-MVN-020 (Q-MVN-45). Maven: settings.xml with the server and, for a remote and a
// virtual repository, a mirror of every repository; for a local one the repository in a profile beside Maven Central; the install is
// `mvn dependency:get`; the publish distributionManagement. Gradle (Groovy DSL): the token in `~/.gradle/gradle.properties`, the
// repository block, the dependency, and `maven-publish`'s publication. sbt (R-MVN-030): the credentials file named in global.sbt; for a
// remote and a virtual repository the repositories file with the override, for a local one a resolver in build.sbt; the dependency;
// `publishTo`. A template sees [formats.SetupData] and never a token: the credential is the reference the client or the shell expands, in
// a line the API drops for a reader without one. The API shows a publish only to a caller who may deploy there; a virtual repository's
// goes to its deploy target (R-MVN-016).
func (f *Format) SetupTemplates() []formats.SetupTemplate {
	local := []formats.Class{formats.Local}
	reading := []formats.Class{formats.Remote, formats.Virtual}
	writable := []formats.Class{formats.Local, formats.Virtual}
	install := "mvn dependency:get -Dartifact=" + formats.SetupPackageRef + ":" + formats.SetupVersionRef + "\n"
	gradleInstall := "dependencies {\n    implementation '" + formats.SetupPackageRef + ":" + formats.SetupVersionRef + "'\n}\n"
	gradlePublish := `plugins {
    id 'maven-publish'
}

publishing {
    publications {
        maven(MavenPublication) {
            from components.java
        }
    }
    repositories {
` + gradleRepository("        ") + `    }
}
`
	return []formats.SetupTemplate{
		{ID: "maven.settings.configure", Client: ClientMaven, Section: "configure", Lang: "xml", File: "settings.xml", FileIs: formats.FileWhole, Template: settingsHead + settingsProfile, Classes: local},
		{ID: "maven.settings-mirror.configure", Client: ClientMaven, Section: "configure", Lang: "xml", File: "settings.xml", FileIs: formats.FileWhole, Template: settingsHead + settingsMirror + settingsProfile, Classes: reading},
		{ID: "maven.install", Client: ClientMaven, Section: "install", Lang: "shell", Template: install, PackageExample: exampleArtifact},
		{ID: "maven.pom.publish", Client: ClientMaven, Section: "publish", Lang: "xml", File: "pom.xml", FileIs: formats.FilePart, Template: distributionManagement, Classes: writable},

		{ID: "gradle.properties.configure", Client: ClientGradle, Section: "configure", Lang: "shell", Template: gradleProperties},
		{ID: "gradle.repositories.configure", Client: ClientGradle, Section: "configure", Lang: "text", File: "build.gradle", FileIs: formats.FilePart, Template: "repositories {\n" + gradleRepository("    ") + "}\n"},
		{ID: "gradle.install", Client: ClientGradle, Section: "install", Lang: "text", File: "build.gradle", FileIs: formats.FilePart, Template: gradleInstall, PackageExample: exampleArtifact},
		{ID: "gradle.publishing.publish", Client: ClientGradle, Section: "publish", Lang: "text", File: "build.gradle", FileIs: formats.FilePart, Template: gradlePublish, Classes: writable},

		{ID: "sbt.credentials.configure", Client: ClientSbt, Section: "configure", Lang: "shell", Template: sbtCredentials},
		{ID: "sbt.repositories.configure", Client: ClientSbt, Section: "configure", Lang: "shell", Template: sbtRepositories, Classes: reading},
		{ID: "sbt.resolvers.configure", Client: ClientSbt, Section: "configure", Lang: "text", File: "build.sbt", FileIs: formats.FilePart, Template: `resolvers += "` + credentialID + `" at "{{.RegistryURL}}"` + "\n", Classes: local},
		{ID: "sbt.install", Client: ClientSbt, Section: "install", Lang: "text", File: "build.sbt", FileIs: formats.FilePart, Template: sbtInstall, PackageExample: exampleArtifact},
		{ID: "sbt.publish", Client: ClientSbt, Section: "publish", Lang: "text", File: "build.sbt", FileIs: formats.FilePart, Template: `publishTo := Some("` + credentialID + `" at "{{.RegistryURL}}")` + "\n", Classes: writable},
	}
}
