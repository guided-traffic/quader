# What each format can do

One row per registered format and one column per thing a format may have, read from the code.

The source of a column is the format's `Descriptor`, its `Facts`, the optional interfaces `formats.CapabilitiesOf` finds and the declarations of its adapters. What a mechanism does is in its own page; how a format declares it is in [formats.md](formats.md). A dash means that the format does not have it. The manual's page for a user is [What works with which format](../manual/reference/formats.md).

## Repositories and clients

| Format | Name | Classes | Client address | Property prefix | Clients and tested majors | Settings of its own | Ownership default | Namespaces | System repository only |
|---|---|---|---|---|---|---|---|---|---|
| `apk` | Alpine (apk) | local, remote, virtual | `/api/apk/{project}/{key}/` | `apk.` | apk on Alpine Linux 2.14, 3.0; apk on OpenWrt 3.0 | yes | `enforce` | – | – |
| `ansible` | Ansible Galaxy | local, remote, virtual | `/api/ansible/{project}/{key}/` | `ansible.` | Ansible Galaxy (ansible-galaxy) 2.17, 2.21 | yes | `enforce` | namespace | – |
| `cargo` | Cargo | local, remote, virtual | `/api/cargo/{project}/{key}/` | `cargo.` | Cargo 1 | – | `enforce` | – | – |
| `clamav` | ClamAV definitions | local | `/api/clamav/{project}/{key}/` | `clamav.` | freshclam | – | – | – | yes |
| `composer` | Composer | local, remote, virtual | `/api/composer/{project}/{key}/` | `composer.` | Composer 2 | yes | `enforce` | – | – |
| `conan` | Conan | local, remote, virtual | `/api/conan/{project}/{key}/` | `conan.` | Conan 2 | – | `enforce` | – | – |
| `conda` | Conda | local, remote, virtual | `/api/conda/{project}/{key}/` | `conda.` | conda 26; mamba and micromamba 2; pixi 0 | – | `enforce` | – | – |
| `cran` | CRAN | local, remote, virtual | `/api/cran/{project}/{key}/` | `cran.` | R 4; renv 1; pak 0 | – | `enforce` | – | – |
| `pub` | Dart and Flutter (pub) | local, remote, virtual | `/api/pub/{project}/{key}/` | `pub.` | Dart (dart pub) 3; Flutter (flutter pub) | – | `enforce` | – | – |
| `deb` | Debian (APT) | local, remote, virtual | `/api/deb/{project}/{key}/` | `deb.` | APT (apt, apt-get) 2.4, 2.6, 2.7, 3.0 | yes | `enforce` | – | – |
| `generic` | Generic | local, remote, virtual | `/files/{project}/{key}/` | – | curl; wget; PowerShell (Invoke-WebRequest) | yes | – | – | – |
| `go` | Go | local, remote, virtual | `/api/go/{project}/{key}/` | `go.` | Go (go command) 1 | yes | `enforce` | – | – |
| `helm` | Helm | local, remote, virtual | `/api/helm/{project}/{key}/` | `helm.` | Helm 4; Helm push plugin (helm cm-push) 0.11 | – | `enforce` | – | – |
| `hex` | Hex | local, remote, virtual | `/api/hex/{project}/{key}/` | `hex.` | Mix 1; rebar3 3 | yes | `enforce` | – | – |
| `huggingface` | Hugging Face | local, remote, virtual | `/api/huggingface/{project}/{key}/` | `huggingface.` | hf and huggingface\_hub; datasets; llama.cpp | yes | – | – | – |
| `maven` | Maven | local, remote, virtual | `/api/maven/{project}/{key}/` | `maven.` | Maven (mvn) 3; Gradle 9; sbt 1 | yes | `enforce` | – | – |
| `npm` | npm | local, remote, virtual | `/api/npm/{project}/{key}/` | `npm.` | npm; pnpm; Yarn Berry (2 and later); Yarn Classic (1.x) | yes | `enforce` | scope | – |
| `nuget` | NuGet | local, remote, virtual | `/api/nuget/{project}/{key}/` | `nuget.` | .NET CLI (dotnet) 8.0, 9.0, 10.0; nuget.exe 6.8; Visual Studio 2022 17.8; PowerShell (PSResourceGet) 1; Chocolatey CLI (choco) 2 | yes | `enforce` | – | – |
| `oci` | OCI (Docker) | local, remote, virtual | `/v2/{project}/{key}/` | `oci.` | Docker CLI (with Buildx) 28; Podman 5; Helm 3; Docker Model Runner (docker model) 1; modctl 0; KitOps (kit) 1; wkg 0; ORAS 1 | yes | `enforce` | path | – |
| `ollama` | Ollama | local, remote, virtual | `/api/ollama/{project}/{key}/` | `ollama.` | Ollama | – | `enforce` | namespace | – |
| `pypi` | PyPI | local, remote, virtual | `/api/pypi/{project}/{key}/` | `pypi.` | pip and Twine; uv; Poetry | – | `enforce` | – | – |
| `rpm` | RPM (YUM/DNF) | local, remote, virtual | `/api/rpm/{project}/{key}/` | `rpm.` | DNF (dnf, yum) 4.7, 4.14, 4.20, 5.4; zypper 1.14 | yes | `enforce` | – | – |
| `rubygems` | RubyGems | local, remote, virtual | `/api/rubygems/{project}/{key}/` | `gem.` | Bundler; RubyGems (gem) | – | `enforce` | – | – |
| `terraform` | Terraform | local, remote, virtual | `/api/terraform/{project}/{key}/` | `terraform.` | Terraform; OpenTofu | – | `enforce` | namespace | – |
| `vsx` | VS Code extensions | local, remote, virtual | `/api/vsx/{project}/{key}/` | `vsx.` | VSCodium 1; code-server 4; Kiro 1; Devin Desktop; Theia 1; ovsx 1 | yes | `enforce` | namespace | – |

Settings: `SettingsSchema`, the member of the repository document named after the format.

## The upstream of a remote

| Format | Presets | Probe | Token handshake | Hint | Stage Signature | Own stages | Look up a name | Search | Levels to browse | README in the lookup |
|---|---|---|---|---|---|---|---|---|---|---|
| `apk` | Alpine Linux, OpenWrt | `latest-stable/main/x86_64/APKINDEX.tar.gz` | – | yes | yes | directories | yes | yes | directory | – |
| `ansible` | Ansible Galaxy | – | – | yes | – | – | yes | yes | namespace | yes |
| `cargo` | crates.io | `config.json` | – | yes | – | – | yes | yes | – | – |
| `clamav` | – | – | – | – | – | – | – | – | – | – |
| `composer` | Packagist, Drupal | `packages.json` | – | yes | – | – | yes | yes | – | – |
| `conan` | ConanCenter | `v1/ping` | – | yes | – | – | yes | yes | – | – |
| `conda` | conda-forge, bioconda, Anaconda main, Anaconda R, Anaconda MSYS2 | `noarch/repodata.json` | – | yes | – | index | yes | yes | – | – |
| `cran` | CRAN, Bioconductor, Bioconductor annotation, Bioconductor experiment | `src/contrib/PACKAGES.gz`, else `src/contrib/PACKAGES` | – | yes | – | index, file | yes | yes | – | – |
| `pub` | pub.dev | `api/packages/meta` | – | yes | – | – | yes | yes | – | – |
| `deb` | Debian, Debian security updates, Ubuntu, Ubuntu security updates, Ubuntu ports, Debian archive (old releases), Ubuntu old releases | –, or `dists/<suite>/Release` | – | – | yes | – | yes | yes | suite, component, architecture | – |
| `generic` | GitHub releases, Flutter SDK | – | – | – | – | – | – | – | – | – |
| `go` | Go module mirror | `golang.org/x/mod/@v/list` | – | yes | – | – | yes | – | – | – |
| `helm` | Prometheus Community | `index.yaml` | – | yes | – | – | yes | yes | – | – |
| `hex` | hex.pm | `names` | – | yes | – | keys, names | yes | yes | – | – |
| `huggingface` | Hugging Face | – | – | – | – | – | yes | yes | – | yes |
| `maven` | Maven Central, Google Maven, Gradle Plugin Portal | `org/apache/maven/apache-maven/maven-metadata.xml` | – | yes | – | – | yes | – | – | – |
| `npm` | npm public registry | `-/ping` | – | yes | – | – | yes | yes | scope | yes |
| `nuget` | nuget.org, PowerShell Gallery, Chocolatey community | – | – | yes | – | – | yes | yes | – | yes |
| `oci` | Docker Hub, Quay, GitHub (ghcr.io), GitLab | `v2/` | yes | yes | – | – | yes | yes | namespace | – |
| `ollama` | Ollama, Hugging Face GGUF | `v2/` | yes | – | – | – | yes | – | – | – |
| `pypi` | PyPI | – | – | yes | – | – | yes | – | – | – |
| `rpm` | Rocky Linux, AlmaLinux, CentOS Stream, Fedora, EPEL, openSUSE | `repodata/repomd.xml`, or `<folder>/repodata/repomd.xml` | – | yes | yes | packageList | yes | yes | root | – |
| `rubygems` | rubygems.org | `versions` | – | yes | – | index | yes | yes | – | – |
| `terraform` | Terraform Registry, OpenTofu Registry | `.well-known/terraform.json` | – | – | – | – | yes | – | – | – |
| `vsx` | Open VSX | `api/-/search?size=1` | – | yes | – | registry, extension, signingKey | yes | yes | – | – |

Probe: what the connection test asks below the upstream's address; a dash asks the address itself, and a preset or the remote's settings may name another; a place holder stands for what a person names in the test. Hint: `formats.ProbeHinter` reads the answer. Stage Signature: `formats.ProbeVerifier` judges it. Own stages: `formats.ProbeStager`'s stages after it.

<details>
<summary>Why an upstream is not searched</summary>

| Format | Reason the code gives |
|---|---|
| `go` | no module proxy offers a search; a module is looked up by its path |
| `maven` | the Maven 2 layout offers no search; an artifact is looked up by its groupId:artifactId |
| `ollama` | registry.ollama.ai and Hugging Face's Ollama view answer no search; enter a model's name, such as library/llama3.2 |
| `pypi` | pypi.org offers no search API; its XML-RPC search is disabled |
| `terraform` | The registry protocols have no search; enter an address, such as registry.terraform.io/hashicorp/null. |

</details>

## Mirror, versions and the stored copy

| Format | Names for a mirror | Versions the upstream offers | Renewed when a screen reads | Pass-through | Sources on other hosts | Announced digest | Hook on a fill |
|---|---|---|---|---|---|---|---|
| `apk` | `upstream` | – | – | yes | – | always verified; `require` refused | read before it is stored; streams to the first client |
| `ansible` | `list` | yes | yes | yes | – | always verified | read before it is stored; held back until then |
| `cargo` | `names` | yes | – | yes | – | always verified | read before it is stored; streams to the first client |
| `clamav` | – | – | – | – | – | – | – |
| `composer` | `names` | yes | – | yes | – | by policy; `require` refused | read before it is stored; streams to the first client; a large one whose bytes are not read is staged |
| `conan` | `names` | yes | – | yes | – | by policy; `require` refused | read before it is stored; streams to the first client |
| `conda` | – | – | – | yes | – | always verified | read before it is stored; streams to the first client |
| `cran` | `names` | yes | – | yes | – | always verified; `require` refused | read before it is stored; streams to the first client |
| `pub` | `names` | yes | – | yes | – | always verified | read before it is stored; held back until then |
| `deb` | `list` | – | – | yes | – | by policy | read before it is stored; streams to the first client |
| `generic` | – | – | – | yes | – | by policy | – |
| `go` | `names` | yes | yes | yes | – | by policy; the format's own hashes count | read before it is stored; streams to the first client |
| `helm` | `list` | yes | yes | yes | – | always verified | read before it is stored; streams to the first client |
| `hex` | `list` | yes | – | yes | – | always verified | read before it is stored; held back until then |
| `huggingface` | – | yes | yes | yes | – | always verified; `require` refused | read before it is stored; streams to the first client; a large one whose bytes are not read is staged |
| `maven` | `names` | yes | yes | yes | – | always verified; `require` refused | read before it is stored; streams to the first client |
| `npm` | `upstream` | yes | yes | yes | – | always verified | – |
| `nuget` | `upstream` | yes | yes | yes | – | by policy; `require` refused | read before it is stored; held back until then |
| `oci` | `upstream` | yes | yes | yes | – | always verified | read before it is stored; held back until then |
| `ollama` | – | yes | yes | yes | – | always verified | read before it is stored; streams to the first client; a large one whose bytes are not read is staged |
| `pypi` | `list` | yes | yes | yes | – | always verified | read before it is stored; streams to the first client |
| `rpm` | – | – | – | yes | – | by policy | read before it is stored unless the metadata list it; streams to the first client |
| `rubygems` | `names` | yes | – | yes | – | always verified | read before it is stored; streams to the first client |
| `terraform` | – | yes | yes | yes | yes | always verified | read before it is stored; held back until then |
| `vsx` | `search` | yes | – | yes | – | always verified | read before it is stored; streams to the first client |

Names for a mirror: `discover.Lister.MirrorReach`, what the lines of its scope reach: `list` the upstream's list or feed, `search` a wildcard by the upstream's search, `names` whole names only, `upstream` a list or names by the upstream ([mirror.md](mirror.md)). Versions: `formats.VersionLister` (removed upstream). Renewed: `formats.ViewRefresher`. Pass-through: `cache.storeArtifacts: false`; a format without it says why in `catalog.Facts.NoPassThrough`. A large staged fill: `formats.StagedFillInspector`.

## The shadowing check

| Format | What says that a remote member serves a name |
|---|---|
| `apk` | the rows of the remote's indexes; a directory the format names of which none is stored is fetched from the upstream first (`NameIndexer`), and an index past its period is renewed before a name counts as not served |
| `ansible` | the status of the package document |
| `cargo` | a probe document of its own (`ShadowProber`); each spelling of the name |
| `clamav` | – |
| `composer` | the status of the package document |
| `conan` | a probe document of its own (`ShadowProber`) |
| `conda` | the rows of the remote's indexes; a directory the format names of which none is stored is fetched from the upstream first (`NameIndexer`), and an index past its period is renewed before a name counts as not served |
| `cran` | the rows of the remote's indexes; an index past its period is renewed before a name counts as not served |
| `pub` | the status of the package document |
| `deb` | the rows of the remote's indexes; an index past its period is renewed first at a configuration change, and a publish queues the renewal |
| `generic` | – |
| `go` | the status of the package document |
| `helm` | the rows of the remote's indexes; an index past its period is renewed before a name counts as not served |
| `hex` | the status of the package document |
| `huggingface` | the status of the package document |
| `maven` | the status of the package document |
| `npm` | the status of the package document |
| `nuget` | a probe document of its own (`ShadowProber`) |
| `oci` | the status of the package document |
| `ollama` | the status of the package document; the document is a folder |
| `pypi` | the status of the package document |
| `rpm` | the rows of the remote's indexes; an index past its period is renewed first at a configuration change, and a publish queues the renewal |
| `rubygems` | the status of the package document |
| `terraform` | the status of the package document |
| `vsx` | the status of the package document |

## Packages and versions

| Format | Copy and move | Deprecate marks | Deprecated versions are found | Yank | Version line | Protects versions from cleanup | Versions named in lists | Dependency ranges | Scripts shown | Stored files journaled | Pre-release by its data | Versions fixed |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| `apk` | – | – | – | – | – | – | – | – | yes | – | – | – |
| `ansible` | yes | package | yes | – | yes | – | – | yes | – | yes | – | – |
| `cargo` | yes | – | – | yes | yes | – | – | yes | – | – | – | yes |
| `clamav` | – | – | – | – | – | – | – | – | – | – | – | – |
| `composer` | yes | package | yes | – | yes | – | – | yes | – | – | – | – |
| `conan` | yes | – | yes | – | yes | – | – | yes | – | – | – | – |
| `conda` | yes | – | – | – | yes | – | – | yes | yes | – | – | – |
| `cran` | yes | – | – | – | yes | – | – | yes | – | – | – | – |
| `pub` | yes | package | yes | yes | yes | – | – | yes | – | – | – | yes |
| `deb` | yes | – | – | – | – | yes | – | yes | yes | yes | – | – |
| `generic` | – | – | – | – | – | – | – | – | – | – | – | – |
| `go` | yes | – | yes | – | yes | – | – | yes | – | – | – | yes |
| `helm` | yes | version | yes | – | yes | – | – | yes | – | – | – | – |
| `hex` | yes | – | – | yes | yes | – | – | yes | – | – | – | – |
| `huggingface` | – | – | – | – | – | yes | yes | – | – | – | – | – |
| `maven` | yes | – | – | – | yes | – | – | yes | – | – | – | – |
| `npm` | yes | version | yes | – | yes | yes | – | yes | – | – | – | yes |
| `nuget` | yes | version | yes | – | yes | – | – | yes | – | – | – | yes |
| `oci` | yes, under another name too | – | yes | – | yes | – | – | yes | – | yes | – | – |
| `ollama` | yes, under another name too | – | – | – | – | – | – | – | – | yes | – | – |
| `pypi` | yes | – | – | yes | yes | – | – | yes | – | – | – | yes |
| `rpm` | – | – | – | – | yes | – | – | – | yes | – | – | – |
| `rubygems` | yes | – | – | yes | yes | – | – | yes | – | – | – | – |
| `terraform` | yes | – | – | – | yes | – | – | – | – | – | – | – |
| `vsx` | yes | – | – | – | – | – | – | – | – | – | yes | – |

Versions fixed: a copy out of a remote is not checked against that remote. Version line: major and minor for the cleanup conditions over them. Versions named in lists: `formats.VersionNamer` says what a person knows a version by that is a hash. Dependency ranges: **Used by** and the dependents. Scripts shown: a version's page shows the scripts its package files carry (`ScriptCarrier`). Stored files journaled: `StoredJournal`, the platform's journal names each published, copied or moved file too. Pre-release by its data: `PrereleaseFlag`, a flag of the version beside the number's rule, read by the lists, the latest and a download's bounds.

<details>
<summary>Why a format takes no copy</summary>

| Format | Reason the code gives |
|---|---|
| `apk` | a copy of an apk package comes with the indexes of its directories (formats/alpine.md Q-APK-27) |
| `clamav` | its one repository is a system repository that Quader writes |
| `huggingface` | A model's or a dataset's file exists only in a commit its client made; a copy brings no commit, branch or tag. |
| `rpm` | a copy of an RPM package comes with the index builds of its roots (formats/rpm.md R-RPM-012, package RPM-5) |

</details>

## Publishing without the client

| Format | Upload on its page | Upload token | Deploy through `/files/` | Checksum files | Matrix parameters |
|---|---|---|---|---|---|
| `apk` | yes | yes | yes | – | – |
| `ansible` | yes | yes | – | – | – |
| `cargo` | – | – | – | – | – |
| `clamav` | – | – | – | – | – |
| `composer` | yes | yes | yes | – | – |
| `conan` | – | – | – | – | – |
| `conda` | yes | yes | yes | – | – |
| `cran` | yes | yes | yes | – | – |
| `pub` | yes | yes | yes | – | – |
| `deb` | yes | yes | – | – | – |
| `generic` | yes | – | its own protocol | yes | – |
| `go` | yes | yes | yes | – | – |
| `helm` | yes | yes | yes | – | – |
| `hex` | yes | yes | yes | – | – |
| `huggingface` | yes | yes | – | – | – |
| `maven` | yes | yes | yes | yes | yes |
| `npm` | yes | yes | yes | – | – |
| `nuget` | yes | yes | – | – | – |
| `oci` | – | – | – | – | – |
| `ollama` | – | – | – | – | – |
| `pypi` | yes | yes | yes | – | – |
| `rpm` | yes | yes | – | – | – |
| `rubygems` | yes | yes | yes | – | – |
| `terraform` | – | – | – | – | – |
| `vsx` | yes | yes | – | – | – |

Upload on its page: the set `UPLOAD_FORMATS` of the UI, which names the formats with an upload token and no other (a unit test of refdocs holds it), and the generic format's folders. Upload token: `formats.ScreenPublisher`, the operation `createUploadToken`.

## Access

| Format | Exposure rules narrow | Exposed whole | Wiki content | Path patterns | Index of the whole repository | Unlisted | Lower-case paths | Priority members | Pins and claims | Signed link, checked against |
|---|---|---|---|---|---|---|---|---|---|---|
| `apk` | packages, versions, documents cut to the view | remote | – | – | yes | – | – | yes | yes | – |
| `ansible` | – | – | yes | yes | – | – | yes | yes | yes | artifact.sha256 of the collection version |
| `cargo` | packages, versions | – | – | yes | – | – | – | yes | yes | the cksum of the version's line in the index file |
| `clamav` | the repository or paths | – | – | – | – | – | – | – | – | – |
| `composer` | packages, versions | – | yes | yes | – | – | – | yes | yes | the shasum of the version's dist entry, the archive's SHA-1, which a local's dist always names |
| `conan` | packages, versions, documents cut to the view | – | – | yes | – | – | – | yes | yes | – |
| `conda` | – | – | – | – | – | – | – | yes | yes | – |
| `cran` | packages, versions, documents cut to the view | – | – | – | – | – | – | yes | yes | – |
| `pub` | packages, versions, documents cut to the view | – | yes | yes | – | – | – | yes | yes | the archive\_sha256 of the version's object in the package's listing |
| `deb` | – | – | – | – | yes | – | – | yes | yes | – |
| `generic` | the repository or paths | – | – | yes | – | yes | – | – | – | – |
| `go` | packages, versions, paths of the whole repository | – | yes | yes | – | – | – | yes | yes | – |
| `helm` | – | – | yes | – | – | – | – | yes | yes | – |
| `hex` | packages, versions, documents cut to the view | – | yes | yes | – | – | – | yes | yes | the outer checksum of the release in the signed packages/\<name\> |
| `huggingface` | – | – | yes | yes | – | – | – | – | yes | – |
| `maven` | packages, versions | – | – | yes | – | – | – | yes | yes | – |
| `npm` | packages, versions, tags | – | yes | yes | – | – | – | yes | yes | – |
| `nuget` | packages, versions | – | yes | yes | – | – | yes | yes | yes | – |
| `oci` | packages, versions | – | yes | yes | – | – | – | yes | yes | the digest in the path |
| `ollama` | – | – | – | yes | – | – | yes | – | yes | – |
| `pypi` | – | – | yes | yes | – | – | – | yes | yes | – |
| `rpm` | packages, versions, documents cut to the view | remote | – | – | yes | – | – | yes | yes | – |
| `rubygems` | packages, versions, documents cut to the view | – | – | yes | – | – | – | yes | yes | – |
| `terraform` | – | – | yes | yes | – | – | – | yes | yes | shasum of the download answer and the zip's line of SHA256SUMS, whose signature the clients verify with the answer's key |
| `vsx` | – | – | yes | yes | – | – | – | – | yes | – |

Exposure rules: a dash refuses a rule on the format, and an endpoint with `exposure: rules` shows none of it. Wiki content: the README or the documentation has a visibility level of its own. Path patterns: a dash takes only `**` in a grant, a token scope or a rule.

<details>
<summary>Why a package has no document, so that a path pattern cannot narrow it</summary>

| Format | Reason the code gives |
|---|---|
| `apk` | an apk repository has no document per package: the index of a directory lists every package of it |
| `clamav` | a ClamAV database has no document of its own |
| `conda` | a conda channel has no document per package at a path of its name: a subdir's indexes list every package, and a name's shard is named by its hash |
| `cran` | a CRAN repository has no document per package at a path of its name: a contrib directory's index lists every package of it |
| `deb` | an APT archive has no document per package |
| `helm` | a chart repository has one index for all its charts |
| `rpm` | an RPM repository has no document per package: the metadata of a root list every package of it |

</details>

<details>
<summary>Why a class is exposed whole</summary>

| Format | Reason the code gives |
|---|---|
| `apk` | remote: a remote serves its upstream's indexes, signed by the upstream's key that its clients trust, which Quader cannot cut to a subset; narrow the packages in a virtual repository over the remote, whose indexes Quader signs |
| `rpm` | remote: a remote serves its upstream's metadata, signed by the upstream's key, which Quader cannot cut to a subset; narrow the packages in a virtual repository over the remote, whose metadata Quader signs |

</details>

## Signatures

| Format | Kinds read, with their role | Quader attests | Quader signs the index | Fetched in the background |
|---|---|---|---|---|
| `apk` | package signature (publisher) | every package (.apk); never an index or a key file | rsa, co-sign | – |
| `ansible` | signing service signature (registry), uploaded signature (publisher) | every collection archive | – | – |
| `cargo` | – | every .crate | – | – |
| `clamav` | – | – | – | – |
| `composer` | – | every archive | – | – |
| `conan` | package signing plugin (publisher) | every file of a revision but its metadata/ files | – | – |
| `conda` | – | every package file (.conda and .tar.bz2) | – | – |
| `cran` | package signature (publisher) | every package file (a source package or a binary); never an index or Meta/archive.rds | – | – |
| `pub` | – | every archive | – | – |
| `deb` | release signature (registry) | every binary package (.deb, .udeb); never an index | openpgp, co-sign | – |
| `generic` | signature file (publisher) | every file, but one named like a signature of the file beside it | – | yes |
| `go` | – | every module zip | – | – |
| `helm` | provenance file (publisher) | every chart archive | – | – |
| `hex` | – | – | rsa, announce, remotes too | – |
| `huggingface` | – | – | – | – |
| `maven` | signature file (publisher) | every file of a version, but its .asc | – | – |
| `npm` | registry signature (registry), provenance attestation (provenance), publish attestation (registry) | every tarball | – | yes |
| `nuget` | author signature (publisher), repository signature (registry) | every .nupkg and every .snupkg | – | – |
| `oci` | Notation (publisher), Sigstore bundle (publisher), cosign signature (publisher), provenance attestation (provenance), provenance file (publisher), attestation or SBOM (attestation) | every top-level manifest or index (one a tag names, or one pulled by digest that no stored index lists) | – | yes |
| `ollama` | – | – | – | – |
| `pypi` | publish attestation (publisher), provenance attestation (provenance) | every wheel and source distribution | – | yes |
| `rpm` | package signature (publisher) | every package (.rpm); never a root's metadata, a key file or another file beside the packages | openpgp, announce | – |
| `rubygems` | gem signature (publisher), provenance attestation (provenance) | every .gem; never an index document, a specification's .rz or the attestations kept beside a .gem | – | – |
| `terraform` | publisher SHA256SUMS signature (publisher), registry SHA256SUMS signature (registry) | every module archive and every provider zip | – | – |
| `vsx` | Open VSX registry signature (registry) | every .vsix | – | – |

<details>
<summary>Why a format has no signature</summary>

| Format | Reason the code gives |
|---|---|
| `cargo` | neither crates.io nor Cargo signs a crate: Cargo checks a .crate against the cksum of its index line, which is no signature (formats/cargo.md R-CARGO-026, Q-CARGO-22) |
| `clamav` | ClamAV's signature of a container is part of its file format: the import checks it before the container is stored, and the version shows it as its verification. |
| `composer` | neither Packagist nor Composer signs a package: Composer checks an archive against the shasum of its dist entry, which is no signature (formats/composer.md R-COMPOSER-028) |
| `conda` | no channel in use publishes signatures of its files: CEP-27's attestations are named by a record and served beside a file, and conda and mamba check none (formats/conda.md R-CONDA-024, Q-CONDA-20) |
| `pub` | neither pub.dev nor dart pub signs a package: the client checks the archive against the listing's archive\_sha256, which is no signature (formats/pub.md R-PUB-023, Q-PUB-31) |
| `go` | Go has no signature of a module: the go command checks a module's h1: hashes against go.sum and the checksum database, a log its operator signs (formats/go.md Q-GO-18). |
| `hex` | a Hex package carries no signature: the registry resources are signed by the repository's own key (formats/hex.md R-HEX-006, R-HEX-026) |
| `huggingface` | The Hugging Face Hub publishes no signatures of models, and neither huggingface\_hub nor llama.cpp checks one. |
| `ollama` | Ollama has no signature of a model and checks none; a manifest names its config and layers by their SHA-256. |

</details>

## Vulnerabilities

| Format | Advisories of the ecosystem |
|---|---|
| `apk` | Alpine, by the repository's upstream |
| `ansible` | – |
| `cargo` | crates.io |
| `clamav` | – |
| `composer` | Packagist |
| `conan` | – |
| `conda` | – |
| `cran` | CRAN |
| `pub` | Pub |
| `deb` | Debian |
| `generic` | – |
| `go` | Go |
| `helm` | – |
| `hex` | Hex |
| `huggingface` | – |
| `maven` | Maven |
| `npm` | npm |
| `nuget` | NuGet, by the repository's upstream |
| `oci` | by image contents (OCI) |
| `ollama` | – |
| `pypi` | PyPI |
| `rpm` | Rocky Linux, AlmaLinux, openSUSE, by the repository's upstream |
| `rubygems` | RubyGems |
| `terraform` | – |
| `vsx` | VSCode |

## Upstream presets

| Format | Id and repository key in `upstream` | Name | Address | Further hosts | Delivers only | Default | Terms to confirm |
|---|---|---|---|---|---|---|---|
| `apk` | `alpine` | Alpine Linux | `https://cdn.alpinelinux.org/` | – | – | yes | – |
| `apk` | `openwrt` | OpenWrt | `https://downloads.openwrt.org/` | – | – | – | – |
| `ansible` | `galaxy` | Ansible Galaxy | `https://galaxy.ansible.com/api/` | `github.com`, `codeload.github.com` | – | yes | – |
| `cargo` | `crates-io` | crates.io | `https://index.crates.io/` | `static.crates.io`, `crates.io` | – | yes | – |
| `composer` | `packagist` | Packagist | `https://repo.packagist.org/` | `api.github.com`, `codeload.github.com`, `gitlab.com`, `bitbucket.org`, `codeberg.org` | – | yes | – |
| `composer` | `drupal` | Drupal | `https://packages.drupal.org/8/` | `ftp.drupal.org` | – | – | – |
| `conan` | `conancenter` | ConanCenter | `https://center2.conan.io/` | – | – | yes | – |
| `conda` | `conda-forge` | conda-forge | `https://conda.anaconda.org/conda-forge/` | – | – | yes | – |
| `conda` | `bioconda` | bioconda | `https://conda.anaconda.org/bioconda/` | – | – | – | – |
| `conda` | `anaconda-main` | Anaconda main | `https://repo.anaconda.com/pkgs/main/` | – | – | – | yes |
| `conda` | `anaconda-r` | Anaconda R | `https://repo.anaconda.com/pkgs/r/` | – | – | – | yes |
| `conda` | `anaconda-msys2` | Anaconda MSYS2 | `https://repo.anaconda.com/pkgs/msys2/` | – | – | – | yes |
| `cran` | `cran` | CRAN | `https://cloud.r-project.org/` | – | – | yes | – |
| `cran` | `bioconductor` | Bioconductor | `https://bioconductor.org/packages/3.24/bioc/` | – | – | – | – |
| `cran` | `bioconductor-annotation` | Bioconductor annotation | `https://bioconductor.org/packages/3.24/data/annotation/` | – | – | – | – |
| `cran` | `bioconductor-experiment` | Bioconductor experiment | `https://bioconductor.org/packages/3.24/data/experiment/` | – | – | – | – |
| `pub` | `pub-dev` | pub.dev | `https://pub.dev/` | – | – | yes | – |
| `deb` | `debian` | Debian | `https://deb.debian.org/debian/` | – | – | yes | – |
| `deb` | `debian-security` | Debian security updates | `https://deb.debian.org/debian-security/` | – | – | – | – |
| `deb` | `ubuntu` | Ubuntu | `https://archive.ubuntu.com/ubuntu/` | – | – | – | – |
| `deb` | `ubuntu-security` | Ubuntu security updates | `https://security.ubuntu.com/ubuntu/` | – | – | – | – |
| `deb` | `ubuntu-ports` | Ubuntu ports | `https://ports.ubuntu.com/ubuntu-ports/` | – | – | – | – |
| `deb` | `debian-archive` | Debian archive (old releases) | `https://archive.debian.org/debian/` | – | – | – | – |
| `deb` | `ubuntu-old-releases` | Ubuntu old releases | `https://old-releases.ubuntu.com/ubuntu/` | – | – | – | – |
| `generic` | `github` | GitHub releases | `https://github.com/` | – | – | yes | – |
| `generic` | `flutter-sdk` | Flutter SDK | `https://storage.googleapis.com/` | – | `flutter_infra_release/**`, `download.flutter.io/**` | – | – |
| `go` | `golang` | Go module mirror | `https://proxy.golang.org/` | `sum.golang.org` | – | yes | – |
| `helm` | `prometheus-community` | Prometheus Community | `https://prometheus-community.github.io/helm-charts/` | `github.com` | – | yes | – |
| `hex` | `hex-pm` | hex.pm | `https://repo.hex.pm/` | – | – | yes | – |
| `huggingface` | `huggingface` | Hugging Face | `https://huggingface.co/` | – | – | yes | – |
| `maven` | `maven-central` | Maven Central | `https://repo.maven.apache.org/maven2/` | – | – | yes | – |
| `maven` | `google` | Google Maven | `https://maven.google.com/` | `dl.google.com` | – | – | – |
| `maven` | `gradle-plugins` | Gradle Plugin Portal | `https://plugins.gradle.org/m2/` | `plugins-artifacts.gradle.org`, `repo.maven.apache.org` | – | – | – |
| `npm` | `npmjs` | npm public registry | `https://registry.npmjs.org/` | – | – | yes | – |
| `nuget` | `nuget-org` | nuget.org | `https://api.nuget.org/v3/index.json` | `*.nuget.org`, `*.blob.core.windows.net` | – | yes | – |
| `nuget` | `powershell-gallery` | PowerShell Gallery | `https://www.powershellgallery.com/api/v2/` | `cdn.powershellgallery.com` | – | – | – |
| `nuget` | `chocolatey` | Chocolatey community | `https://community.chocolatey.org/api/v2/` | `packages.chocolatey.org` | – | – | yes |
| `oci` | `docker-hub` | Docker Hub | `https://registry-1.docker.io/` | `auth.docker.io` | – | yes | – |
| `oci` | `quay` | Quay | `https://quay.io/` | – | – | – | – |
| `oci` | `ghcr` | GitHub (ghcr.io) | `https://ghcr.io/` | – | – | – | – |
| `oci` | `gitlab` | GitLab | `https://registry.gitlab.com/` | `gitlab.com` | – | – | – |
| `ollama` | `ollama` | Ollama | `https://registry.ollama.ai/` | – | – | yes | yes |
| `ollama` | `huggingface-gguf` | Hugging Face GGUF | `https://huggingface.co/` | – | – | – | – |
| `pypi` | `pypi` | PyPI | `https://pypi.org/simple/` | `files.pythonhosted.org` | – | yes | – |
| `rpm` | `rocky` | Rocky Linux | `https://dl.rockylinux.org/pub/rocky/` | – | – | yes | – |
| `rpm` | `almalinux` | AlmaLinux | `https://repo.almalinux.org/almalinux/` | – | – | – | – |
| `rpm` | `centos-stream` | CentOS Stream | `https://mirror.stream.centos.org/` | – | – | – | – |
| `rpm` | `fedora` | Fedora | `https://dl.fedoraproject.org/pub/fedora/linux/` | – | – | – | – |
| `rpm` | `epel` | EPEL | `https://dl.fedoraproject.org/pub/epel/` | – | – | – | – |
| `rpm` | `opensuse` | openSUSE | `https://downloadcontentcdn.opensuse.org/` | – | – | – | – |
| `rubygems` | `rubygems` | rubygems.org | `https://rubygems.org/` | `index.rubygems.org` | – | yes | – |
| `terraform` | `terraform-registry` | Terraform Registry | `https://registry.terraform.io/` | `releases.hashicorp.com`, `github.com`, `codeload.github.com` | – | yes | – |
| `terraform` | `opentofu-registry` | OpenTofu Registry | `https://registry.opentofu.org/` | `api.opentofu.org`, `github.com`, `codeload.github.com` | – | – | – |
| `vsx` | `open-vsx` | Open VSX | `https://open-vsx.org/` | `openvsx.eclipsecontent.org` | – | yes | – |

This page is generated from the registered formats (`internal/formats/all`) by `go generate ./internal/manual`; change the source, not the page.
