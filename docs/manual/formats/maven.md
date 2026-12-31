# Maven

Resolve and deploy Java and Scala artifacts with Maven, Gradle or sbt, keep releases and snapshot builds in one repository, and cache
Maven Central.

| Class | What it serves | How a client reaches it |
|---|---|---|
| Local | the releases and snapshot builds you deploy | `settings.xml` names it beside Maven Central; `mvn deploy` and `gradle publish` send to it |
| Remote | the artifacts of an upstream such as Maven Central, fetched when a build first asks | a mirror of every repository in `settings.xml` |
| Virtual | its members' artifacts behind one URL; a version comes from the first member that holds it | a mirror of every repository; a deploy goes to its deployment target |

A package is `groupId:artifactId`, such as `org.acme:http-client`. A version is a release (`4.2.0`), which never changes once deployed,
or a snapshot version (`4.3-SNAPSHOT`), which collects timestamped builds; a build resolves the snapshot version to its newest build.
Through a Bastion a file asked by its `-SNAPSHOT` name counts against the download limits like every other file.

## Configure the client

**Set up client** has three tabs, **Maven**, **Gradle** and **sbt**. The token never stands in a POM or a build file:

- **Maven** reads it from the variable `QUADER_TOKEN` through the `<server>` named `quader` in `~/.m2/settings.xml`. The same server
  serves the reads and `distributionManagement`'s deploys.
- **Gradle** reads it from `~/.gradle/gradle.properties`, which the snippet makes readable by you alone; the repository named `quader`
  takes it with `credentials(PasswordCredentials)`.
- **sbt** reads it from `~/.sbt/quader.credentials`, readable by you alone, which the snippet names in the `global.sbt` of sbt 1 and
  sbt 2, so the build of `project/` that resolves the plugins gets it too. Keep its `realm=Quader`: sbt picks a credential by realm and
  host.

A local repository is added beside Maven Central (Gradle and sbt: beside the build's own repositories), which a build still reads past Quader;
its guide names the project's virtual repository as the one address for everything else. A remote or virtual one mirrors every repository
a build names, so nothing is read past it. The guide below the snippets gives the Kotlin DSL, the `<dependency>` block and Gradle's plugin repositories.

What sbt's snippets write, by class:

| File | Local | Remote, virtual |
|---|---|---|
| `~/.sbt/quader.credentials`, named in `~/.sbt/1.0/global.sbt` and `~/.config/sbt/2/global.sbt` | yes | yes |
| `~/.sbt/repositories` with `local` and the repository, `-Dsbt.override.build.repos=true` in `~/.config/sbt/sbtopts` | no | yes: sbt, its plugins and every build read the repository alone |
| `resolvers += "quader" at "<repo>"` in `build.sbt` | yes, beside Maven Central | no |
| `publishTo := Some("quader" at "<repo>")` in `build.sbt` | yes | a virtual: yes, the deploy goes to its deployment target |

![Set up client of a local Maven repository: the client Maven, the token read from QUADER_TOKEN, and settings.xml with the server quader](../shots/setup-maven.light.webp)

```xml
<!-- example: the repository web/maven-local, ~/.m2/settings.xml -->
<settings>
  <servers>
    <server>
      <id>quader</id>
      <username>quader</username>
      <password>${env.QUADER_TOKEN}</password>
    </server>
  </servers>
  <!-- the profile with the repository at https://quader.example.com/api/maven/web/maven-local/, snapshots on -->
</settings>
```

```groovy
// example: build.gradle
repositories {
    maven {
        name = 'quader'
        url = 'https://quader.example.com/api/maven/web/maven-local/'
        credentials(PasswordCredentials)
    }
}
```

```scala
// example: build.sbt
libraryDependencies += "org.acme" % "http-client" % "4.2.0"
```

The artifact ID stands as stored, a Scala library's suffix included (`lib_2.13`), so the line takes `%`, not `%%`. sbt 1 publishes a
snapshot by its `-SNAPSHOT` names; Quader stamps them, and each `sbt publish` becomes a build of its own.

Maven 3 reads `${QUADER_TOKEN}` from the environment. If your Maven leaves the text as it stands and gets `401`, write
`${env.QUADER_TOKEN}`.

## Create a repository

**New Maven repository** asks the class and the key. A remote offers **Maven Central**, **Google Maven** and **Gradle Plugin Portal**
with one click, Maven Central chosen; **Test connection** checks the address before you save. A virtual asks its **Members** and its
**Deployment target**. Under **Advanced settings**:

| Setting | Default | What it does |
|---|---|---|
| **Versions taken** | Releases and snapshots | takes releases alone or snapshots alone; a file of the other kind is refused, and so is a version of it you copy or move there |
| **Remove earlier snapshot builds** | off | removes a build once a newer build of its version replaced it and nobody downloaded it for the window |
| **Keep earlier snapshot builds (days)** | `7` | the window, counted from the later of its replacement and its last download; a changed window holds at once, also for a clean-up that is running |

A release is deployed once: deploying other bytes to its file answers `maven_file_exists`. The same holds for a snapshot build's file;
deploy a new build instead. A group ID and an artifact ID have at most 1,024 characters together; a longer pair answers `invalid_path`.

## Upload from the page

**Upload package** on a local repository's page takes the POM and the files of one release version, dropped together, such as `pom.xml`
and the JARs `mvn package` writes into `target/`. Quader reads the coordinates from the POM, its parent's group and version included, and
lists each file's path before anything is sent:

| Chosen | Sent as |
|---|---|
| `pom.xml` or `http-client-4.4.0.pom` | `org/acme/http-client/4.4.0/http-client-4.4.0.pom` |
| `http-client-4.4.0.jar`, `http-client-4.4.0-sources.jar` | the same name in that folder |
| `….sha1`, `….md5`, `maven-metadata.xml` | not sent: Quader computes them |
| a file whose name does not start with `http-client-4.4.0` | not sent |

The POM goes first; a refused file stops the files after it, and each row says what became of its file. A snapshot version is deployed
with `mvn deploy`, `gradle publish` or `sbt publish`, which number its builds.

## Archetypes

`mvn archetype:generate` offers the archetypes you can fetch from the repository your `settings.xml` mirrors. Quader makes the list,
`archetype-catalog.xml`, itself:

| Class | What it lists |
|---|---|
| Local | every archetype deployed to it, known by the archetype descriptor in its JAR |
| Remote | its upstream's list; the archetypes it already holds, where the upstream has none or you may not fetch new packages |
| Virtual | the lists of its members; a version comes from the first member that has it |

- With the setup of a remote or virtual repository it works as it is. A local repository has no mirror: read it through a virtual one, or
  give the repository and its `<server>` in `settings.xml` the id `archetype`.
- Deploy an archetype like any other artifact. The list itself cannot be uploaded: `400` `invalid_path`.
- An archetype missing from the list can still be named: `-DarchetypeGroupId`, `-DarchetypeArtifactId` and `-DarchetypeVersion`.

## A version's page

The POM's description stands under the title, its licence, homepage and source repository beside the version's facts.
A JAR with annotation processors says in [the line under the links](../use/packages.md#a-versions-page) which classes can run in the compiler of a project that depends on it.

| Tab | What it shows |
|---|---|
| **Files** | the POM, the main artifact and the classified ones (sources, Javadoc, Gradle module metadata), each named as Maven resolves it, with its size, its malware scan and its `.asc` signature |
| **Details** | the dependencies by scope (`compile`, `provided`, `runtime`, `test`), an optional one marked; under **Package details** the POM's name, packaging and parent, the Java the classes need, a plugin's prefix, the source tag and a snapshot version's newest build |

An artifact its publisher moved says **Moved to** with the new coordinates under **Package details**: a link where your project holds the
artifact, with the publisher's message.

A file's stored name, its build stamp, its SHA-256 and its SHA-1 are in its details, each with a copy button. A snapshot version lists its
**Earlier builds** under its files, each by its number, the time it was built and, inside your company, who deployed it; ten at first, then **Show all**. A build's details
give its stamp and the version that pins it in a POM, such as `4.3-20261212.093011-12`.

## A file still being scanned

Where only scanned files are served, a download whose malware scan is still running waits up to 25 seconds (the default), then
answers `503` `malware_check_pending`. Maven and Gradle try again on their own, and each new try waits for the scan again, so a scan
that ends in time delivers the file in the same build:

| Client | Tries again | Gives up after, with the 25-second wait | Makes it wait longer |
|---|---|---|---|
| Maven 3.10 | 3 times, 30 s apart, with a `[WARNING] … Retrying in 30000 ms` | 190 s | `-Daether.transport.http.retryHandler.count=10` |
| Maven 3.9 | 3 times, 30 s apart, silently | 190 s | `-Daether.connector.http.retryHandler.count=10` |
| Gradle | twice, after 1 s and 2 s, silently | 78 s | `systemProp.org.gradle.internal.repository.max.tentatives=6` in `gradle.properties` |

A build that gives up prints `503` and fails; run it again once the scan is done. Gradle's property is internal to Gradle and may change
in a later release.
