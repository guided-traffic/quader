# Quader in five minutes

Quader keeps the packages your teams publish and caches public registries, each repository under one address your package manager uses.

## What Quader keeps

```mermaid
flowchart TD
  accTitle: Quader's objects
  accDescr: A token acts as its owner on a project. A project holds local, remote and virtual repositories: a local one holds what your teams publish, a remote one caches an upstream registry, a virtual one resolves from its members. Local and remote repositories hold packages with their versions and files.
  T["Token"] -->|acts as its owner on| P["Project"]
  P --> L["Local repository"]
  P --> V["Virtual repository"]
  P --> R["Remote repository"]
  V -.->|resolves from| L
  V -.->|resolves from| R
  L --> K["Packages, versions, files"]
  R --> K
  R -.->|fetches on demand| U[("Upstream registry")]
```

| Object | What it is | Read on |
|---|---|---|
| Project | A team's space: its members, each with a role, and its repositories | [Projects](../administer/projects.md) |
| Repository | Holds packages of one format, named `<project>/<key>`, reached at one address | [Repositories](../use/repositories.md) |
| Package, version, file | What a client installs; a version has its files, metadata, vulnerabilities and README | [Packages and versions](../use/packages.md) |
| Token | Lets a tool act as you, a service account or a CI job, never with more than its owner may | [Access tokens](../use/access-tokens.md) |
| The project Upstream | Built in: the public registries Quader offers to every project | [The project Upstream](../use/repositories.md#the-project-upstream) |

## Two ways to use it

| Where | What you do |
|---|---|
| The browser | Find packages and files, read their details and vulnerabilities, copy install commands, create tokens. You sign in through your organization's identity provider |
| Your tools | Your package manager or curl installs, publishes, downloads and uploads through the repository's address, signed in with a token, never your password |

**Set up client** on a repository's page shows the address and the client's configuration for your installation.

## Formats

| Format | Clients |
|---|---|
| [npm](../formats/npm.md) | npm, pnpm, Yarn |
| [NuGet](../formats/nuget.md) | .NET CLI, nuget.exe, Visual Studio, PowerShell, Chocolatey |
| [Container images (OCI)](../formats/container-images.md) | Docker, Podman, Kubernetes |
| [Debian](../formats/apt-packages.md) | APT |
| [Ansible](../formats/ansible-collections.md) | ansible-galaxy |
| [Terraform](../formats/terraform.md) | Terraform, OpenTofu |
| [Hugging Face](../formats/hugging-face.md) | hf, datasets, llama.cpp |
| [Ollama](../formats/ollama.md) | Ollama |
| [PyPI](../formats/pypi.md) | pip, uv, Poetry, Twine |
| [Helm](../formats/helm-charts.md) | Helm |
| [Go](../formats/go-modules.md) | the go command |
| [Maven](../formats/maven.md) | Maven, Gradle, sbt |
| [Cargo](../formats/cargo.md) | Cargo |
| [Composer](../formats/composer.md) | Composer |
| [Alpine and OpenWrt](../formats/apk-packages.md) | apk |
| [RPM](../formats/rpm.md) | dnf, yum, zypper |
| [Conda](../formats/conda.md) | conda, mamba, micromamba, pixi |
| [RubyGems](../formats/rubygems.md) | Bundler, gem |
| [Dart and Flutter (pub)](../formats/pub.md) | dart pub, flutter pub |
| [Conan](../formats/conan.md) | Conan 2 |
| [CRAN](../formats/cran.md) | R, renv, pak, remotes |
| [VS Code extensions](../formats/vsx.md) | a `.vsix` by its path for now; the editors later |
| [Hex](../formats/hex.md) | Mix, rebar3 |
| [Generic files](../formats/files.md) | curl, wget, the browser |

Every format has local, remote and virtual repositories, but VS Code extensions, which have remote ones only, and Hex, which has local ones only. [Known limitations](../operate/limitations.md) lists what is not built yet.

## Who sees what

You see only what you may read; anything else answers as if it did not exist.

| Who | Typically |
|---|---|
| A reader | Installs and downloads from the repositories of the projects that admit it |
| A Developer, Maintainer or Owner of a project | A Developer also publishes; a Maintainer also replaces and deletes; an Owner also administers the project |
| An administrator of the installation | Also the admin area: identity, upstream registries, endpoints, Bastions, limits |
| A visitor without an account | Only what is **Public**, where the installation has public content |

A project or repository is **Private** (members and grants only), **Internal** (everyone signed in) or **Public** (everyone).
[Permissions](../administer/permissions.md) explains roles, grants and levels.

## Where to go next

| To | Read |
|---|---|
| Sign in, find your way, set your language | [Sign in and find your way](sign-in-and-find-your-way.md) |
| Find a repository or a package | [Search](search.md) |
| Configure your package manager | [Set up a client](../formats/client-setup.md) |
| Create a token for a tool | [Access tokens](../use/access-tokens.md) |
| Publish from a CI pipeline without a stored token | [CI pipelines](../use/ci-pipelines.md) |
| Install and run Quader | [How Quader runs](../operate/overview.md) |
