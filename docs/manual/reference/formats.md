# What works with which format

Which format can be mirrored, searched, copied, deprecated and checked for vulnerabilities, in this version.

A dash means that the format does not have it. How each format is set up and used: [Formats](../formats/client-setup.md).

## Repositories

The classes are explained in [Repositories](../use/repositories.md). **Upload** is the button on the repository's page; every format also takes what its own client publishes.

| Format | Classes | Upload on the page | Own settings |
|---|---|---|---|
| Alpine (apk) | local, remote, virtual | yes | yes |
| Ansible Galaxy | local, remote, virtual | yes | yes |
| Cargo | local, remote, virtual | – | – |
| Composer | local, remote, virtual | yes | yes |
| Conan | local, remote, virtual | – | – |
| Conda | local, remote, virtual | yes | – |
| CRAN | local, remote, virtual | yes | – |
| Dart and Flutter (pub) | local, remote, virtual | yes | – |
| Debian (APT) | local, remote, virtual | yes | yes |
| Generic | local, remote, virtual | yes | yes |
| Go | local, remote, virtual | yes | yes |
| Helm | local, remote, virtual | yes | – |
| Hex | local, remote, virtual | yes | yes |
| Hugging Face | local, remote, virtual | yes | yes |
| Maven | local, remote, virtual | yes | yes |
| npm | local, remote, virtual | yes | yes |
| NuGet | local, remote, virtual | yes | yes |
| OCI (Docker) | local, remote, virtual | – | yes |
| Ollama | local, remote, virtual | – | – |
| PyPI | local, remote, virtual | yes | – |
| RPM (YUM/DNF) | local, remote, virtual | yes | yes |
| RubyGems | local, remote, virtual | yes | – |
| Terraform | local, remote, virtual | – | – |
| VS Code extensions | local, remote, virtual | yes | yes |

## Remote repositories

What a remote repository can do with its upstream: offer packages it has not stored yet ([the tab Upstream](../security/remote-curation.md#the-tab-upstream)), keep a [mirror](../administer/remote-repositories.md#mirror), or pass files through [without a copy](../administer/remote-without-a-copy.md).

| Format | Offered upstreams | Look up a name | Search | Mirror | Without a copy |
|---|---|---|---|---|---|
| Alpine (apk) | Alpine Linux, OpenWrt | yes | yes | yes | yes |
| Ansible Galaxy | Ansible Galaxy | yes | yes | yes | yes |
| Cargo | crates.io | yes | yes | yes | yes |
| Composer | Packagist, Drupal | yes | yes | yes | yes |
| Conan | ConanCenter | yes | yes | yes | yes |
| Conda | conda-forge, bioconda, Anaconda main, Anaconda R, Anaconda MSYS2 | yes | yes | – | yes |
| CRAN | CRAN, Bioconductor, Bioconductor annotation, Bioconductor experiment | yes | yes | yes | yes |
| Dart and Flutter (pub) | pub.dev | yes | yes | yes | yes |
| Debian (APT) | Debian, Debian security updates, Ubuntu, Ubuntu security updates, Ubuntu ports, Debian archive (old releases), Ubuntu old releases | yes | yes | yes | yes |
| Generic | GitHub releases, Flutter SDK | – | – | – | yes |
| Go | Go module mirror | yes | – | yes | yes |
| Helm | Prometheus Community | yes | yes | yes | yes |
| Hex | hex.pm | yes | yes | yes | yes |
| Hugging Face | Hugging Face | yes | yes | – | yes |
| Maven | Maven Central, Google Maven, Gradle Plugin Portal | yes | – | yes | yes |
| npm | npm public registry | yes | yes | yes | yes |
| NuGet | nuget.org, PowerShell Gallery, Chocolatey community | yes | yes | yes | yes |
| OCI (Docker) | Docker Hub, Quay, GitHub (ghcr.io), GitLab | yes | yes | yes | yes |
| Ollama | Ollama, Hugging Face GGUF | yes | – | – | yes |
| PyPI | PyPI | yes | – | yes | yes |
| RPM (YUM/DNF) | Rocky Linux, AlmaLinux, CentOS Stream, Fedora, EPEL, openSUSE | yes | yes | – | yes |
| RubyGems | rubygems.org | yes | yes | yes | yes |
| Terraform | Terraform Registry, OpenTofu Registry | yes | – | – | yes |
| VS Code extensions | Open VSX | yes | yes | yes | yes |

## Packages and versions

The actions of a package's page ([Packages](../use/packages.md)), and whether a [cleanup rule](../administer/cleanup-rules.md) can count by major or minor version. Copy out of the remote beside: the right you need on the local repository to copy a version its neighbour in a virtual repository fetched; to manage, where the copied version would stand in front of the remote's own. Where it says to upload, a priority member and a name that another remote beside it holds still take the right to manage.

| Format | Copy and move | Copy out of the remote beside | Deprecate | Yank | Used by | Cleanup by major or minor |
|---|---|---|---|---|---|---|
| Alpine (apk) | – | – | – | – | – | – |
| Ansible Galaxy | yes | to manage | the whole package | – | yes | yes |
| Cargo | yes | to upload | – | yes | yes | yes |
| Composer | yes | to manage | the whole package | – | yes | yes |
| Conan | yes | to manage | – | – | yes | yes |
| Conda | yes | to manage | – | – | yes | yes |
| CRAN | yes | to manage | – | – | yes | yes |
| Dart and Flutter (pub) | yes | to upload | the whole package | yes | yes | yes |
| Debian (APT) | yes | to manage | – | – | yes | – |
| Generic | – | – | – | – | – | – |
| Go | yes | to upload | – | – | yes | yes |
| Helm | yes | to manage | a version | – | yes | yes |
| Hex | yes | to manage | – | yes | yes | yes |
| Hugging Face | – | – | – | – | – | – |
| Maven | yes | to manage | – | – | yes | yes |
| npm | yes | to upload | a version | – | yes | yes |
| NuGet | yes | to upload | a version | – | yes | yes |
| OCI (Docker) | yes | to manage | – | – | yes | yes |
| Ollama | yes | to manage | – | – | – | – |
| PyPI | yes | to upload | – | yes | yes | yes |
| RPM (YUM/DNF) | – | – | – | – | – | yes |
| RubyGems | yes | to manage | – | yes | yes | yes |
| Terraform | yes | to manage | – | – | – | yes |
| VS Code extensions | yes | to manage | – | – | – | – |

## Security and access

[Vulnerabilities](../security/vulnerabilities.md) and [signatures](../security/signatures.md) of what is stored, the rules of an [endpoint](../operate/endpoints.md) that shows only a part of a repository, and whether the documentation of a package has a visibility level of its own ([Permissions](../administer/permissions.md#visibility-levels)).

| Format | Checked for vulnerabilities | Signatures read | Index signed by Quader | Endpoint rules | Visibility of the documentation |
|---|---|---|---|---|---|
| Alpine (apk) | by name and version, in repositories of some upstreams | yes | yes | yes | – |
| Ansible Galaxy | – | yes | – | – | yes |
| Cargo | by name and version | – | – | yes | – |
| Composer | by name and version | – | – | yes | yes |
| Conan | – | yes | – | yes | – |
| Conda | – | – | – | – | – |
| CRAN | by name and version | yes | – | yes | – |
| Dart and Flutter (pub) | by name and version | – | – | yes | yes |
| Debian (APT) | by name and version | yes | yes | – | – |
| Generic | – | yes | – | yes | – |
| Go | by name and version | – | – | yes | yes |
| Helm | – | yes | – | – | yes |
| Hex | by name and version | – | yes | yes | yes |
| Hugging Face | – | – | – | – | yes |
| Maven | by name and version | yes | – | yes | – |
| npm | by name and version | yes | – | yes | yes |
| NuGet | by name and version, in repositories of some upstreams | yes | – | yes | yes |
| OCI (Docker) | by the image's contents | yes | – | yes | yes |
| Ollama | – | – | – | – | – |
| PyPI | by name and version | yes | – | – | yes |
| RPM (YUM/DNF) | by name and version, in repositories of some upstreams | yes | yes | yes | – |
| RubyGems | by name and version | yes | – | yes | – |
| Terraform | – | yes | – | – | yes |
| VS Code extensions | by name and version | yes | – | – | yes |

This page is generated from the code of the formats by `go generate ./internal/manual`; change the source, not the page.
