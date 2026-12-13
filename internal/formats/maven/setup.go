package maven

import "github.com/guided-traffic/quader/internal/formats"

// The clients of the format (R-MVN-020): Maven, and Gradle, which reads and publishes through the same URL (R-MVN-019).
const (
	ClientMaven  = "maven"
	ClientGradle = "gradle"
)

// clients are the clients of the format, with the majors the e2e set runs (R-MVN-026): Maven 3, Gradle 9.
func clients() []formats.Client {
	return []formats.Client{
		{ID: ClientMaven, DisplayName: "Maven (mvn)", Versions: []string{"3"}},
		{ID: ClientGradle, DisplayName: "Gradle", Versions: []string{"9"}},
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
// (R-MVN-018), so a repository open to anonymous readers is read without it and deployed to with it. The password is the shell's
// spelling of the token's variable, which Maven 3 expands from the environment in settings.xml as it expands `${env.…}` (its
// settings builder asks the environment for a name with or without `env.`, read in Maven 3.9.16's classes; Q-MVN-45).
const (
	settingsHead = `<settings>
{{if not .Anonymous}}  <servers>
    <server>
      <id>` + credentialID + `</id>
      <username>` + loginUser + `</username>
      <password>` + formats.SetupTokenRef + `</password>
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

// SetupTemplates are the client setup snippets of R-MVN-020 (Q-MVN-45). Maven: settings.xml with the server and, for a remote and a
// virtual repository, a mirror of every repository; for a local one the repository in a profile beside Maven Central; the install is
// `mvn dependency:get`; the publish distributionManagement. Gradle (Groovy DSL): the token in `~/.gradle/gradle.properties`, the
// repository block, the dependency, and `maven-publish`'s publication. A template sees [formats.SetupData] and never a token: the
// credential is the reference the client or the shell expands, in a line the API drops for a reader without one. The API shows a publish
// only to a caller who may deploy there; a virtual repository's goes to its deploy target (R-MVN-016).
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
		{ID: "maven.settings.configure", Client: ClientMaven, Section: "configure", Lang: "xml", File: "settings.xml", Template: settingsHead + settingsProfile, Classes: local},
		{ID: "maven.settings-mirror.configure", Client: ClientMaven, Section: "configure", Lang: "xml", File: "settings.xml", Template: settingsHead + settingsMirror + settingsProfile, Classes: reading},
		{ID: "maven.install", Client: ClientMaven, Section: "install", Lang: "shell", Template: install, PackageExample: exampleArtifact},
		{ID: "maven.pom.publish", Client: ClientMaven, Section: "publish", Lang: "xml", File: "pom.xml", Template: distributionManagement, Classes: writable},

		{ID: "gradle.properties.configure", Client: ClientGradle, Section: "configure", Lang: "shell", Template: gradleProperties},
		{ID: "gradle.repositories.configure", Client: ClientGradle, Section: "configure", Lang: "text", File: "build.gradle", Template: "repositories {\n" + gradleRepository("    ") + "}\n"},
		{ID: "gradle.install", Client: ClientGradle, Section: "install", Lang: "text", File: "build.gradle", Template: gradleInstall, PackageExample: exampleArtifact},
		{ID: "gradle.publishing.publish", Client: ClientGradle, Section: "publish", Lang: "text", File: "build.gradle", Template: gradlePublish, Classes: writable},
	}
}
