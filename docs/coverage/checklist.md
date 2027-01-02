# Coverage checklist

<!-- Generated file: do not edit by hand. -->

Generated from the headings of the [feature catalog](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/README.md) (`### <ID> · <Title>`
and the `Priority:` line below it) and of the [specification](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/README.md)
(`### R-… · …` and the `Priority: … · Covers: …` line below it). Do not edit it by hand: change
the catalog or the spec, then regenerate this file whenever an ID, a title, a priority or a
`Covers:` line changes. The rules and the headline numbers are in
[README.md](README.md#how-the-numbers-are-produced).

**Status.** 2,043 of 2,115 spec requirements are implemented: a passing test names them and no
failing test does (the list is [implemented.txt](implemented.txt)). *implemented*: every requirement
that lists the feature in its `Covers:` line is implemented. *specified*: at least one spec
requirement lists the feature in its `Covers:` line and not all of them are implemented. *open*: no
requirement does. For entries with priority *Out of scope*, open is the intended end state.

**Totals.** 2,208 catalog features on 58 pages: 1,076 specified (988 of them implemented), 1,132
open. 2,115 spec requirements: 1,258 cover catalog features, 857 cover none (`quader-only`, [listed
at the end](#requirements-that-cover-no-catalog-feature)).

## Pages

<details>
<summary>58 catalog pages</summary>

| Catalog page | Prefix | Features | MVP specified | Specified | Open | Implemented |
|---|---|---:|---:|---:|---:|---:|
| [Repositories](#repositories-repo) | `REPO` | 68 | 24 of 24 | 41 | 27 | 39 |
| [Remote repositories](#remote-repositories-rmt) | `RMT` | 49 | 18 of 18 | 32 | 17 | 30 |
| [Replication, federation and multi-site topology](#replication-federation-and-multi-site-topology-repl) | `REPL` | 72 | – | 0 | 72 | 0 |
| [Artifact management](#artifact-management-art) | `ART` | 53 | 10 of 10 | 33 | 20 | 33 |
| [Search and query language](#search-and-query-language-srch) | `SRCH` | 64 | – | 3 | 61 | 3 |
| [Builds and CI integration](#builds-and-ci-integration-bld) | `BLD` | 49 | – | 0 | 49 | 0 |
| [Identity and access](#identity-and-access-iam) | `IAM` | 69 | 24 of 24 | 37 | 32 | 35 |
| [Authentication providers and human login](#authentication-providers-and-human-login-authn) | `AUTHN` | 44 | 13 of 13 | 18 | 26 | 18 |
| [Access tokens](#access-tokens-tok) | `TOK` | 48 | 24 of 24 | 27 | 21 | 26 |
| [OIDC federation for CI systems](#oidc-federation-for-ci-systems-cioidc) | `CIOIDC` | 40 | 20 of 20 | 31 | 9 | 28 |
| [Storage and blob providers](#storage-and-blob-providers-stor) | `STOR` | 41 | 12 of 12 | 24 | 17 | 23 |
| [Retention, cleanup and archiving](#retention-cleanup-and-archiving-ret) | `RET` | 42 | – | 26 | 16 | 24 |
| [High availability and deployment](#high-availability-and-deployment-ha) | `HA` | 79 | 49 of 49 | 61 | 18 | 60 |
| [Operations, monitoring and configuration](#operations-monitoring-and-configuration-ops) | `OPS` | 100 | 17 of 17 | 43 | 57 | 38 |
| [Events and extensibility](#events-and-extensibility-evt) | `EVT` | 82 | 1 of 1 | 26 | 56 | 2 |
| [Distribution and release lifecycle](#distribution-and-release-lifecycle-dist) | `DIST` | 70 | 2 of 2 | 2 | 68 | 2 |
| [Security scanning and curation](#security-scanning-and-curation-sec) | `SEC` | 98 | 18 of 18 | 23 | 75 | 20 |
| [UI inventory](#ui-inventory-ui) | `UI` | 61 | 33 of 33 | 47 | 14 | 43 |
| [Content API operation catalog](#content-api-operation-catalog-api) | `API` | 163 | 15 of 15 | 71 | 92 | 52 |
| [Operation catalog: administration API](#operation-catalog-administration-api-admapi) | `ADMAPI` | 114 | 34 of 34 | 54 | 60 | 48 |
| [Package formats: matrix and cross-format behavior](#package-formats-matrix-and-cross-format-behavior-fmt) | `FMT` | 14 | 8 of 8 | 9 | 5 | 9 |
| [npm package format](#npm-package-format-pkg-npm) | `PKG-NPM` | 62 | 37 of 37 | 54 | 8 | 53 |
| [NuGet](#nuget-pkg-nuget) | `PKG-NUGET` | 56 | 35 of 35 | 45 | 11 | 45 |
| [Docker image format](#docker-image-format-pkg-docker) | `PKG-DOCKER` | 52 | – | 36 | 16 | 36 |
| [OCI images and artifacts](#oci-images-and-artifacts-pkg-oci) | `PKG-OCI` | 20 | – | 19 | 1 | 19 |
| [Helm chart format](#helm-chart-format-pkg-helm) | `PKG-HELM` | 25 | – | 17 | 8 | 17 |
| [Maven package format](#maven-package-format-pkg-maven) | `PKG-MAVEN` | 39 | – | 28 | 11 | 28 |
| [PyPI package format](#pypi-package-format-pkg-pypi) | `PKG-PYPI` | 29 | – | 27 | 2 | 27 |
| [Go modules format](#go-modules-format-pkg-go) | `PKG-GO` | 16 | – | 10 | 6 | 10 |
| [Generic format](#generic-format-pkg-generic) | `PKG-GENERIC` | 11 | – | 11 | 0 | 9 |
| [Ansible collection format](#ansible-collection-format-pkg-ansible) | `PKG-ANSIBLE` | 13 | – | 13 | 0 | 13 |
| [Alpine Linux package format](#alpine-linux-package-format-pkg-apk) | `PKG-APK` | 14 | – | 12 | 2 | 12 |
| [Bazel modules package format](#bazel-modules-package-format-pkg-bazel) | `PKG-BAZEL` | 12 | – | 0 | 12 | 0 |
| [Bower package format](#bower-package-format-pkg-bower) | `PKG-BOWER` | 14 | – | 0 | 14 | 0 |
| [Cargo (Rust crates) format](#cargo-rust-crates-format-pkg-cargo) | `PKG-CARGO` | 14 | – | 12 | 2 | 11 |
| [Chef cookbook format](#chef-cookbook-format-pkg-chef) | `PKG-CHEF` | 10 | – | 0 | 10 | 0 |
| [CocoaPods package format](#cocoapods-package-format-pkg-pods) | `PKG-PODS` | 15 | – | 0 | 15 | 0 |
| [PHP Composer format](#php-composer-format-pkg-composer) | `PKG-COMPOSER` | 11 | – | 11 | 0 | 11 |
| [Conan (C/C++) format](#conan-cc-format-pkg-conan) | `PKG-CONAN` | 14 | – | 11 | 3 | 10 |
| [Conda package format](#conda-package-format-pkg-conda) | `PKG-CONDA` | 15 | – | 15 | 0 | 15 |
| [CRAN package format](#cran-package-format-pkg-cran) | `PKG-CRAN` | 16 | – | 15 | 1 | 13 |
| [Debian package format](#debian-package-format-pkg-deb) | `PKG-DEB` | 28 | – | 23 | 5 | 20 |
| [Gradle, Ivy, sbt and Eclipse P2 formats](#gradle-ivy-sbt-and-eclipse-p2-formats-pkg-jvm) | `PKG-JVM` | 24 | – | 3 | 21 | 3 |
| [Hex package format (Elixir and Erlang)](#hex-package-format-elixir-and-erlang-pkg-hex) | `PKG-HEX` | 18 | – | 17 | 1 | 16 |
| [Hugging Face models and datasets](#hugging-face-models-and-datasets-pkg-hf) | `PKG-HF` | 18 | – | 15 | 3 | 15 |
| [LuaRocks package format](#luarocks-package-format-pkg-lua) | `PKG-LUA` | 18 | – | 0 | 18 | 0 |
| [Nix package format](#nix-package-format-pkg-nix) | `PKG-NIX` | 20 | – | 0 | 20 | 0 |
| [Opkg package format](#opkg-package-format-pkg-opkg) | `PKG-OPKG` | 8 | – | 0 | 8 | 0 |
| [pub package format (Dart and Flutter)](#pub-package-format-dart-and-flutter-pkg-pub) | `PKG-PUB` | 19 | – | 18 | 1 | 17 |
| [Puppet module format](#puppet-module-format-pkg-puppet) | `PKG-PUPPET` | 12 | – | 0 | 12 | 0 |
| [RPM package format](#rpm-package-format-pkg-rpm) | `PKG-RPM` | 18 | – | 17 | 1 | 17 |
| [RubyGems format](#rubygems-format-pkg-gems) | `PKG-GEMS` | 18 | – | 13 | 5 | 12 |
| [Swift package format](#swift-package-format-pkg-swift) | `PKG-SWIFT` | 18 | – | 0 | 18 | 0 |
| [Terraform and OpenTofu formats](#terraform-and-opentofu-formats-pkg-tf) | `PKG-TF` | 17 | – | 15 | 2 | 15 |
| [Vagrant box format](#vagrant-box-format-pkg-vagrant) | `PKG-VAGRANT` | 4 | – | 0 | 4 | 0 |
| [Machine-learning models and model-serving containers](#machine-learning-models-and-model-serving-containers-pkg-ml) | `PKG-ML` | 19 | – | 0 | 19 | 0 |
| [AI agent assets and IDE extension formats](#ai-agent-assets-and-ide-extension-formats-pkg-ai) | `PKG-AI` | 37 | – | 3 | 34 | 3 |
| [Beyond the baseline: further formats and capabilities](#beyond-the-baseline-further-formats-and-capabilities-beyond) | `BEYOND` | 34 | 1 of 1 | 8 | 26 | 8 |

</details>

## Repositories (REPO)

Catalog page: [repositories.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/repositories.md) · specified by priority: MVP 24 of 24 · P1 17 of 26 · P2 0 of 16 · Later 0 of 1 · Out of scope 0 of 1

<details>
<summary>68 features: 41 specified, 27 open, 39 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| REPO-001 | Repository classes | MVP | implemented | [R-REPO-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| REPO-002 | One package format per repository | MVP | implemented | [R-ARCH-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-REPO-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| REPO-003 | Generic repositories | P1 | open | – |
| REPO-004 | Repository key naming rules | MVP | implemented | [R-REPO-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| REPO-005 | Repository addressing | MVP | implemented | [R-ARCH-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-NPM-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-NUGET-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-REPO-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| REPO-006 | Format support per repository class | MVP | implemented | [R-ARCH-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-REPO-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| REPO-007 | Repository administration list | MVP | implemented | [R-UI-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-REPO-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| REPO-008 | Quick repository setup wizard | P1 | implemented | [R-UI-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-REPO-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| REPO-009 | Recalculate repository index | P1 | implemented | [R-NPM-035](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-REPO-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| REPO-010 | Public description and internal notes | MVP | implemented | [R-REPO-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented), [R-REPO-063](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| REPO-011 | Include and exclude patterns | MVP | implemented | [R-NPM-033](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-REPO-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| REPO-012 | Repository layout reference | P1 | implemented | [R-REPO-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| REPO-013 | Project assignment and environments | P1 | open | – |
| REPO-014 | Sharing a repository with other projects | P2 | open | – |
| REPO-015 | Project-scoped connection to a shared repository | P2 | open | – |
| REPO-016 | Local repository | MVP | implemented | [R-ARCH-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-REPO-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented), [R-REPO-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| REPO-017 | Disable resolution | P1 | implemented | [R-REPO-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| REPO-018 | Priority resolution | P1 | specified | [R-NPM-028](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md), [R-REPO-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| REPO-019 | Download redirect | P2 | open | – |
| REPO-020 | CDN download redirect | Out of scope | open | – |
| REPO-021 | Scanner indexing | MVP | implemented | [R-VULN-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented) |
| REPO-022 | Deployment checksum policy | P1 | open | – |
| REPO-023 | Release and snapshot handling | P1 | open | – |
| REPO-024 | Snapshot naming behavior | P1 | open | – |
| REPO-025 | Maximum unique snapshots | P1 | implemented | [R-STOR-038](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| REPO-026 | Descriptor consistency check | P1 | open | – |
| REPO-027 | Container tag limits and retention | P1 | implemented | [R-STOR-038](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| REPO-028 | Force authentication per repository | MVP | implemented | [R-NUGET-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-REPO-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| REPO-029 | npm local repository settings | MVP | implemented | [R-NPM-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| REPO-030 | NuGet local and virtual repository settings | MVP | implemented | [R-NUGET-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| REPO-031 | NuGet version normalization rules | MVP | implemented | [R-NUGET-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| REPO-032 | Other format-specific local repository settings | P2 | open | – |
| REPO-033 | Virtual repository | MVP | implemented | [R-ARCH-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-NPM-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-REPO-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| REPO-034 | Nested virtual repositories | P1 | implemented | [R-REPO-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| REPO-035 | Virtual resolution order | MVP | implemented | [R-ARCH-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-NPM-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-NUGET-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-REPO-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| REPO-036 | Latest-version resolution across members | MVP | implemented | [R-ARCH-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-NPM-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-NUGET-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-REPO-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| REPO-037 | Merged metadata and virtual metadata cache period | MVP | specified | [R-ARCH-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-NPM-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-NPM-032](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md), [R-NUGET-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-REPO-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| REPO-038 | Default deployment repository | MVP | implemented | [R-ARCH-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-ARCH-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-NPM-029](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-NUGET-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-REPO-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| REPO-039 | Remote retrieval for requests from other instances | P2 | open | – |
| REPO-040 | External dependency rewrite | P1 | implemented | [R-NPM-034](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| REPO-041 | Descriptor repository-reference cleanup | P1 | open | – |
| REPO-042 | Signing keys on virtual repositories | P2 | open | – |
| REPO-043 | Container tag resolution by latest timestamp | P1 | open | – |
| REPO-044 | Other format-specific virtual repository settings | P2 | open | – |
| REPO-045 | Virtual repositories in projects | P1 | open | – |
| REPO-046 | Module identification from paths | P1 | implemented | [R-REPO-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| REPO-047 | Bundled layouts | P1 | implemented | [R-REPO-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| REPO-048 | Path pattern syntax | P2 | open | – |
| REPO-049 | Integration revision expressions | P2 | open | – |
| REPO-050 | Layout management | P2 | open | – |
| REPO-051 | Layouts per repository class and path translation | P2 | open | – |
| REPO-052 | Layout-based maintenance functions | P2 | open | – |
| REPO-053 | Create repository | MVP | implemented | [R-REPO-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented), [R-REPO-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| REPO-054 | Update repository configuration | MVP | implemented | [R-REPO-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented), [R-REPO-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| REPO-055 | Get repository configuration | MVP | implemented | [R-REPO-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| REPO-056 | Get format-filtered repository configuration | P1 | implemented | [R-REPO-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| REPO-057 | List repositories | MVP | implemented | [R-REPO-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| REPO-058 | Get all repository configurations | P1 | implemented | [R-REPO-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| REPO-059 | Get repository configurations by key | P1 | implemented | [R-REPO-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| REPO-060 | Check repository existence | P2 | open | – |
| REPO-061 | Create repositories in a batch | P1 | implemented | [R-REPO-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| REPO-062 | Update repositories in a batch | P1 | implemented | [R-REPO-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| REPO-063 | Delete repository | MVP | implemented | [R-REPO-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| REPO-064 | Delete repositories in a batch | P1 | implemented | [R-REPO-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| REPO-065 | Shared remote configuration (deprecated) | P2 | open | – |
| REPO-066 | Release-set storage repository | Later | open | – |
| REPO-067 | Format normalization migration | P2 | open | – |
| REPO-068 | System-wide repository search order | P2 | open | – |

</details>

## Remote repositories (RMT)

Catalog page: [remote-repositories.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/remote-repositories.md) · specified by priority: MVP 18 of 18 · P1 13 of 14 · P2 1 of 17

<details>
<summary>49 features: 32 specified, 17 open, 30 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| RMT-001 | Remote repository (pull-through proxy and cache) | MVP | implemented | [R-ARCH-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-NPM-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-REPO-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented), [R-REPO-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| RMT-002 | Remote repository configuration operations | MVP | implemented | [R-REPO-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented), [R-REPO-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented), [R-REPO-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented), [R-REPO-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented), [R-REPO-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| RMT-003 | Cache view and cached-content management | MVP | implemented | [R-REPO-032](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| RMT-004 | Upstream URL | MVP | implemented | [R-UI-082](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-NUGET-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-REPO-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented), [R-REPO-062](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented), [R-REPO-064](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| RMT-005 | Upstream credentials | MVP | implemented | [R-REPO-064](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented), [R-REPO-033](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| RMT-006 | Bearer token authentication to the upstream | P1 | implemented | [R-NPM-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-REPO-033](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| RMT-007 | Client TLS certificate for the upstream | P1 | implemented | [R-REPO-034](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| RMT-008 | Trust for upstream server certificates | P1 | implemented | [R-REPO-035](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| RMT-009 | Custom HTTP headers to the upstream | P1 | implemented | [R-REPO-036](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| RMT-010 | Static query parameters | P2 | open | – |
| RMT-011 | Client query parameter propagation | P2 | open | – |
| RMT-012 | Credential forwarding on cross-host redirects | P1 | implemented | [R-REPO-039](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| RMT-013 | Cookie management | P2 | open | – |
| RMT-014 | URL normalization control | P2 | open | – |
| RMT-015 | Network timeouts and source interface | MVP | implemented | [R-ARCH-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-REPO-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| RMT-016 | Outbound proxy selection per repository | P1 | implemented | [R-REPO-037](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| RMT-017 | Store artifacts locally or pass through | P1 | implemented | [R-REPO-044](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| RMT-018 | Metadata retrieval cache period | MVP | implemented | [R-ARCH-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-NPM-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-NUGET-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-REPO-027](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| RMT-019 | Metadata retrieval timeout with stale fallback | MVP | implemented | [R-ARCH-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-NPM-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-REPO-027](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| RMT-020 | Negative cache period | MVP | implemented | [R-ARCH-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-NPM-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-NUGET-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-REPO-028](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| RMT-021 | Unused cached artifact cleanup | P1 | implemented | [R-REPO-046](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| RMT-022 | Remote checksum policy | P1 | specified | [R-NPM-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-NUGET-029](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md), [R-REPO-041](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| RMT-023 | MIME-type mismatch blocking | MVP | implemented | [R-REPO-042](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| RMT-024 | HEAD request bypass | P2 | open | – |
| RMT-025 | Eager fetching of companion artifacts | P2 | open | – |
| RMT-026 | Cache invalidation | MVP | implemented | [R-ARCH-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-NPM-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-REPO-045](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| RMT-027 | Cache pre-population without client transfer | P2 | implemented | [R-CUR-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/remote-curation.md) (implemented), [R-CUR-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/remote-curation.md) (implemented), [R-CUR-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/remote-curation.md) (implemented), [R-CUR-027](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/remote-curation.md) (implemented) |
| RMT-028 | Download redirect for cached artifacts | P2 | open | – |
| RMT-029 | Assumed-offline period | MVP | implemented | [R-ARCH-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-REPO-029](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| RMT-030 | Repository offline mode | MVP | implemented | [R-REPO-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented), [R-REPO-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| RMT-031 | Global offline mode | P1 | implemented | [R-REPO-031](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| RMT-032 | Hard fail | P2 | open | – |
| RMT-033 | Behavior when the upstream fails | MVP | implemented | [R-ARCH-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-NUGET-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-REPO-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented), [R-REPO-029](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| RMT-034 | Include and exclude patterns | MVP | implemented | [R-NPM-033](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-NUGET-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-REPO-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| RMT-035 | Cache layout and remote layout mapping | P2 | open | – |
| RMT-036 | Release and snapshot handling | P1 | open | – |
| RMT-037 | Priority resolution | P1 | specified | [R-NPM-028](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md), [R-REPO-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| RMT-038 | Remote folder listing | P2 | open | – |
| RMT-039 | Configuration sharing | P2 | open | – |
| RMT-040 | Chained remote repository | MVP | implemented | [R-BAS-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) (implemented), [R-BAS-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) (implemented), [R-BAS-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) (implemented), [R-BAS-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) (implemented), [R-BAS-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) (implemented), [R-BAS-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) (implemented), [R-BAS-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) (implemented), [R-BAS-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) (implemented), [R-BAS-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) (implemented) |
| RMT-041 | Download statistics reporting | MVP | implemented | [R-BAS-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) (implemented), [R-BAS-039](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) (implemented), [R-BAS-059](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) (implemented) |
| RMT-042 | Property synchronization | P2 | open | – |
| RMT-043 | Source absence detection | P2 | open | – |
| RMT-044 | Uncached retrieval through a virtual repository for chained requests | MVP | implemented | [R-BAS-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) (implemented), [R-BAS-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) (implemented) |
| RMT-045 | Search through a chained remote | P2 | open | – |
| RMT-046 | Parallel chunked download of large files | P2 | open | – |
| RMT-047 | Project-scoped remote repository | P2 | open | – |
| RMT-048 | Outbound HTTP proxy definitions | P1 | implemented | [R-REPO-037](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| RMT-049 | Default proxy | P1 | implemented | [R-REPO-037](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |

</details>

## Replication, federation and multi-site topology (REPL)

Catalog page: [replication-and-federation.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/replication-and-federation.md) · specified by priority: P2 0 of 17 · Later 0 of 51 · Out of scope 0 of 4

<details>
<summary>72 features: 0 specified, 72 open, 0 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| REPL-001 | Repository replication between instances | P2 | open | – |
| REPL-002 | Scheduled replication | P2 | open | – |
| REPL-003 | Event-based push replication | P2 | open | – |
| REPL-004 | Multi-target push replication | P2 | open | – |
| REPL-005 | Push replication target settings | P2 | open | – |
| REPL-006 | Pull replication | P2 | open | – |
| REPL-007 | Event channel for event-based pull replication | P2 | open | – |
| REPL-008 | Delete synchronization | P2 | open | – |
| REPL-009 | Property and download-statistics synchronization | P2 | open | – |
| REPL-010 | Path filters | P2 | open | – |
| REPL-011 | Replication configuration operations | P2 | open | – |
| REPL-012 | Run replication now | P2 | open | – |
| REPL-013 | Replication status | P2 | open | – |
| REPL-014 | Enable or disable replications in bulk | P2 | open | – |
| REPL-015 | Global replication block | P2 | open | – |
| REPL-016 | Metadata-only replication over storage-level copy | P2 | open | – |
| REPL-017 | Replication monitoring across sites | P2 | open | – |
| REPL-018 | Federated repository | Later | open | – |
| REPL-019 | Members and mesh topology | Later | open | – |
| REPL-020 | Mirror modes: bidirectional, receive-only, send-only | Later | open | – |
| REPL-021 | Receive-only trust enforced at site level | Later | open | – |
| REPL-022 | Pause and resume a member | Later | open | – |
| REPL-023 | Federation priority | Later | open | – |
| REPL-024 | Repository class conversions | Later | open | – |
| REPL-025 | Delete a federated repository | Later | open | – |
| REPL-026 | Format support and exclusions | Later | open | – |
| REPL-027 | Members on different versions | Later | open | – |
| REPL-028 | Event-driven synchronization | Later | open | – |
| REPL-029 | Event queue processing, deduplication and retention | Later | open | – |
| REPL-030 | Binary transfer tasks | Later | open | – |
| REPL-031 | Failed binary task management | Later | open | – |
| REPL-032 | Conflict resolution | Later | open | – |
| REPL-033 | Synchronized metadata and site-local settings | Later | open | – |
| REPL-034 | Configuration synchronization and drift detection | Later | open | – |
| REPL-035 | Full synchronization | Later | open | – |
| REPL-036 | Full synchronization from a pre-generated file list | Later | open | – |
| REPL-037 | Auto-healing and manual recovery | Later | open | – |
| REPL-038 | Bulk mirroring and ordered parallel apply | Later | open | – |
| REPL-039 | Member states and health | Later | open | – |
| REPL-040 | Federation status dashboard | Later | open | – |
| REPL-041 | Federation monitoring operations | Later | open | – |
| REPL-042 | Detailed per-repository and per-site status | Later | open | – |
| REPL-043 | Federation metrics | Later | open | – |
| REPL-044 | Permissions and service-to-service authorization | Later | open | – |
| REPL-045 | Synchronization service | Later | open | – |
| REPL-046 | Network paths and outbound proxy | Later | open | – |
| REPL-047 | Base URL and dedicated federation URL | Later | open | – |
| REPL-048 | Geo-synchronized topology behind a geographic load balancer | Later | open | – |
| REPL-049 | Interaction of federation with other features | Later | open | – |
| REPL-050 | Converting push replication into receive-only federation | Later | open | – |
| REPL-051 | Site registry | Later | open | – |
| REPL-052 | Site topology and health map | Later | open | – |
| REPL-053 | Identity federation | Later | open | – |
| REPL-054 | Identity federation topologies | Later | open | – |
| REPL-055 | Identity federation synchronization settings | Later | open | – |
| REPL-056 | Identity federation conflict handling | Later | open | – |
| REPL-057 | Full broadcast and stale-target recovery | Later | open | – |
| REPL-058 | Central identity federation configuration | Later | open | – |
| REPL-071 | Identity federation target operations on a single site | Later | open | – |
| REPL-059 | Workspace federation of projects and access settings | Later | open | – |
| REPL-060 | Workspace federation monitoring | Later | open | – |
| REPL-061 | Upstream-curation policy federation | Later | open | – |
| REPL-062 | Outbound tunnel for sites behind a firewall | Later | open | – |
| REPL-063 | Tunnel creation and pairing | Later | open | – |
| REPL-064 | Tunnel lifecycle controls | Later | open | – |
| REPL-065 | Tunnel scaling and advanced parameters | Later | open | – |
| REPL-066 | Tunnel diagnostics | Later | open | – |
| REPL-067 | Repository federation over the tunnel | Later | open | – |
| REPL-068 | License gating of multi-site features | Out of scope | open | – |
| REPL-069 | Hosted tenant relocation with federation state | Out of scope | open | – |
| REPL-070 | Usage telemetry from the synchronization service | Out of scope | open | – |
| REPL-072 | Migration from the embedded synchronization mode to the separate service | Out of scope | open | – |

</details>

## Artifact management (ART)

Catalog page: [artifacts.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/artifacts.md) · specified by priority: MVP 10 of 10 · P1 20 of 20 · P2 3 of 22 · Out of scope 0 of 1

<details>
<summary>53 features: 33 specified, 20 open, 33 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| ART-001 | Items, artifacts and packages | MVP | implemented | [R-STOR-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented), [R-STOR-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| ART-002 | Deploy a single artifact or create a folder | MVP | implemented | [R-ARCH-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-STOR-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| ART-003 | Properties attached at deploy time (matrix parameters) | P1 | implemented | [R-STOR-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| ART-004 | Deploy by checksum | P1 | implemented | [R-STOR-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| ART-005 | Deploy an archive and extract it on arrival | P2 | open | – |
| ART-006 | Deploy dialog in the UI | P1 | implemented | [R-NPM-036](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| ART-007 | Multi-part upload of large files through object storage | P2 | open | – |
| ART-008 | Checksum computation and exposure | MVP | implemented | [R-ARCH-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-STOR-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| ART-009 | Client checksum verification policy | P1 | implemented | [R-STOR-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| ART-010 | SHA-256 backfill operation | P2 | open | – |
| ART-011 | Retrieve an artifact | MVP | implemented | [R-ARCH-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-STOR-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| ART-012 | Property-constrained resolution (matrix parameters on download) | P2 | open | – |
| ART-013 | Latest-version tokens in download paths | P2 | open | – |
| ART-014 | Download an entry from inside an archive | P2 | open | – |
| ART-015 | Download a folder or a whole repository as an archive | P2 | open | – |
| ART-016 | Download the artifacts of a build as an archive | P2 | open | – |
| ART-017 | Server-side download without transferring content | P2 | open | – |
| ART-018 | Time-limited signed download URLs | P2 | open | – |
| ART-019 | Rotate the signed-URL key | P2 | open | – |
| ART-020 | Filtered (templated) resources | P2 | open | – |
| ART-021 | Item property model | P1 | implemented | [R-STOR-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| ART-022 | Read item properties | P1 | implemented | [R-STOR-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| ART-023 | Set item properties | P1 | implemented | [R-STOR-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| ART-024 | Update item properties (partial update) | P1 | implemented | [R-STOR-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| ART-025 | Delete item properties | P1 | implemented | [R-STOR-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| ART-026 | Property sets | P1 | implemented | [R-STOR-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| ART-027 | Item information | MVP | implemented | [R-API-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-STOR-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| ART-028 | File list | P1 | implemented | [R-API-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-STOR-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| ART-029 | Download statistics | P1 | implemented | [R-STOR-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| ART-030 | Last-modified lookup | P2 | open | – |
| ART-031 | Effective permissions of an item | P1 | implemented | [R-API-034](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTHZ-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented) |
| ART-032 | Copy items | P1 | implemented | [R-STOR-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| ART-033 | Move items | P1 | implemented | [R-STOR-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| ART-034 | Delete items | MVP | implemented | [R-STOR-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| ART-035 | Delete versions (bulk UI) | P2 | open | – |
| ART-036 | Trash can with retention period | P1 | implemented | [R-STOR-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| ART-037 | Restore from the trash can | P1 | implemented | [R-STOR-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| ART-038 | Permanently delete from the trash can | P1 | implemented | [R-STOR-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| ART-039 | Purge redundant trash-can folder records | P2 | open | – |
| ART-040 | File tree browser | MVP | implemented | [R-UI-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| ART-041 | Item details pane | MVP | implemented | [R-UI-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| ART-042 | HTML directory-listing browser | P1 | implemented | [R-STOR-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| ART-043 | Public repository view under a path prefix | P2 | implemented | [R-EP-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/endpoints.md) (implemented) |
| ART-044 | Browsing uncached remote content | P2 | implemented | [R-CUR-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/remote-curation.md) (implemented), [R-CUR-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/remote-curation.md) (implemented), [R-CUR-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/remote-curation.md) (implemented), [R-CUR-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/remote-curation.md) (implemented) |
| ART-045 | Content browsing of files and archives | P2 | open | – |
| ART-046 | Followers (change notifications) | P2 | open | – |
| ART-047 | WebDAV access | P2 | open | – |
| ART-048 | Package list | MVP | implemented | [R-API-029](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-UI-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| ART-049 | Package details and install commands | MVP | implemented | [R-API-029](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-UI-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-UI-111](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| ART-050 | Invalidate cached metadata in a remote repository | P1 | implemented | [R-REPO-045](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| ART-051 | List background tasks | P2 | implemented | [R-OPS-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| ART-052 | RubyGems version list | P2 | open | – |
| ART-053 | Push to a discontinued external distribution service | Out of scope | open | – |

</details>

## Search and query language (SRCH)

Catalog page: [search-and-query.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/search-and-query.md) · specified by priority: P1 3 of 24 · P2 0 of 35 · Later 0 of 5

<details>
<summary>64 features: 3 specified, 61 open, 3 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| SRCH-001 | Two search sources: stored items and extracted package metadata | P1 | open | – |
| SRCH-002 | Common conventions of the search operations | P1 | open | – |
| SRCH-003 | Result cap on search operations | P1 | open | – |
| SRCH-004 | Name search | P1 | open | – |
| SRCH-005 | Archive entry search | Later | open | – |
| SRCH-006 | Maven coordinate search | P1 | open | – |
| SRCH-007 | Property search | P1 | open | – |
| SRCH-008 | Checksum search | P1 | open | – |
| SRCH-009 | Bad or missing client checksum search | P2 | open | – |
| SRCH-010 | Not-downloaded-since search | P1 | open | – |
| SRCH-011 | Date-range search on selectable date fields | P1 | open | – |
| SRCH-012 | Created-in-date-range search | P1 | open | – |
| SRCH-013 | Path pattern search | P1 | open | – |
| SRCH-014 | Builds for a dependency | P2 | open | – |
| SRCH-015 | License search | Later | open | – |
| SRCH-016 | Version list search | P2 | open | – |
| SRCH-017 | Latest version by layout | P2 | open | – |
| SRCH-018 | Latest version by properties | P2 | open | – |
| SRCH-019 | Build artifacts search | P1 | open | – |
| SRCH-020 | Container image catalog listing | P1 | open | – |
| SRCH-021 | Container tag listing | P1 | open | – |
| SRCH-022 | Parent manifest list lookup | P2 | open | – |
| SRCH-023 | Query execution operation | P2 | open | – |
| SRCH-024 | Query structure and primary domains | P2 | open | – |
| SRCH-025 | Domain fields | P2 | open | – |
| SRCH-026 | Cross-domain relation paths | P2 | open | – |
| SRCH-027 | Field criteria and property criteria | P2 | open | – |
| SRCH-028 | Logical composition of criteria | P2 | open | – |
| SRCH-029 | Single-property match group | P2 | open | – |
| SRCH-030 | Comparison operators and wildcards | P2 | open | – |
| SRCH-031 | Absolute and relative time criteria | P2 | open | – |
| SRCH-032 | Output field selection | P2 | open | – |
| SRCH-033 | Sorting, offset and limit | P2 | open | – |
| SRCH-034 | Distinct results toggle | P2 | open | – |
| SRCH-035 | Virtual repository targeting | P2 | open | – |
| SRCH-036 | Query permission model | P2 | open | – |
| SRCH-037 | Limit before permission filter and scan multiplier | P2 | open | – |
| SRCH-038 | Include/exclude patterns filter query results | P2 | open | – |
| SRCH-039 | Transitive search into chained remote instances | Later | open | – |
| SRCH-040 | Bulk delete action with dry run | P2 | open | – |
| SRCH-041 | Bulk property update action with dry run | P2 | open | – |
| SRCH-042 | Result-set hard cap | P2 | open | – |
| SRCH-043 | Query text size limit | P2 | open | – |
| SRCH-044 | Query timeouts | P2 | open | – |
| SRCH-045 | Concurrency limiting for queries and searches | P2 | open | – |
| SRCH-046 | Streaming mode for large result sets | P2 | open | – |
| SRCH-047 | Compact output | P2 | open | – |
| SRCH-064 | Index-friendly criteria and query cost guidance | P2 | open | – |
| SRCH-048 | Global search box | P1 | implemented | [R-UI-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| SRCH-049 | Search keywords | P1 | open | – |
| SRCH-050 | Format-specific package metadata search fields | P1 | implemented | [R-NPM-037](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| SRCH-051 | Package search | P1 | open | – |
| SRCH-052 | Artifact advanced search types | P1 | open | – |
| SRCH-053 | Trash search | P2 | open | – |
| SRCH-054 | Show the generated query | P2 | open | – |
| SRCH-055 | Build search | P1 | open | – |
| SRCH-056 | Release set search | Later | open | – |
| SRCH-057 | Scanned resource search | Later | open | – |
| SRCH-058 | Artifact browser search | P1 | implemented | [R-UI-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| SRCH-059 | Artifact browser scope keywords | P1 | open | – |
| SRCH-060 | Search suggestions and recent searches | P2 | open | – |
| SRCH-061 | Artifact search results table | P1 | open | – |
| SRCH-062 | Repository tree filters, sort order and favorites | P1 | open | – |
| SRCH-063 | Search keyboard shortcuts | P2 | open | – |

</details>

## Builds and CI integration (BLD)

Catalog page: [builds-and-ci.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/builds-and-ci.md) · specified by priority: P1 0 of 15 · P2 0 of 22 · Later 0 of 11 · Out of scope 0 of 1

<details>
<summary>49 features: 0 specified, 49 open, 0 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| BLD-001 | Build record and run identity | P1 | open | – |
| BLD-002 | Run-level information | P1 | open | – |
| BLD-003 | Modules | P1 | open | – |
| BLD-004 | Module artifacts and artifact linking | P1 | open | – |
| BLD-005 | Module dependencies | P1 | open | – |
| BLD-006 | Environment and system variables | P1 | open | – |
| BLD-007 | Version-control information | P1 | open | – |
| BLD-008 | Issue-tracker references | P2 | open | – |
| BLD-009 | License-check request | Later | open | – |
| BLD-010 | Build metadata repository | P1 | open | – |
| BLD-011 | Project scoping of builds | P2 | open | – |
| BLD-012 | Privileges per build operation | P1 | open | – |
| BLD-013 | Publish a build run | P1 | open | – |
| BLD-014 | List builds | P1 | open | – |
| BLD-015 | List runs of a build | P1 | open | – |
| BLD-016 | Retrieve a build run | P1 | open | – |
| BLD-017 | Compare two runs | P2 | open | – |
| BLD-018 | Append modules to a stored run | P2 | open | – |
| BLD-019 | Aggregate published runs by reference | P2 | open | – |
| BLD-020 | Promote a build run | P2 | open | – |
| BLD-021 | Promotion status and history | P2 | open | – |
| BLD-022 | Rename a build | P2 | open | – |
| BLD-023 | Delete build runs | P1 | open | – |
| BLD-024 | Retention criteria carried in a published run | P1 | open | – |
| BLD-025 | Promote a container image | P2 | open | – |
| BLD-026 | Promotion and staging extensions | Later | open | – |
| BLD-027 | One build identity per CI job | P2 | open | – |
| BLD-028 | Build identity defaults derived from CI variables | P2 | open | – |
| BLD-029 | GitLab CI include template | P2 | open | – |
| BLD-030 | GitHub Actions setup action | P2 | open | – |
| BLD-031 | CI job summary | Later | open | – |
| BLD-047 | Package links between the CI platform and the package view | Later | open | – |
| BLD-032 | Other CI system integrations | Later | open | – |
| BLD-033 | Build-tool plugins for Maven and Gradle | Later | open | – |
| BLD-034 | Legacy CI plugins | Out of scope | open | – |
| BLD-035 | Connection profiles and CLI authentication | P2 | open | – |
| BLD-036 | Generic file operations | P2 | open | – |
| BLD-037 | Spec files | P2 | open | – |
| BLD-038 | Path placeholders | P2 | open | – |
| BLD-039 | Local build metadata collection and publication | P2 | open | – |
| BLD-040 | Package-manager wrapping | P2 | open | – |
| BLD-041 | Native execution mode | P2 | open | – |
| BLD-042 | Transparent command interception | Later | open | – |
| BLD-043 | Command summaries | Later | open | – |
| BLD-044 | Instance-to-instance transfer | Later | open | – |
| BLD-045 | Attach externally pushed container images to a run | P2 | open | – |
| BLD-046 | Configuration commands for repositories, replication and access | P2 | open | – |
| BLD-048 | Extension plugins for the companion client | Later | open | – |
| BLD-049 | Instance statistics and shell conveniences | Later | open | – |

</details>

## Identity and access (IAM)

Catalog page: [identity-and-access.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/identity-and-access.md) · specified by priority: MVP 24 of 24 · P1 11 of 11 · P2 2 of 23 · Later 0 of 6 · Out of scope 0 of 5

<details>
<summary>69 features: 37 specified, 32 open, 35 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| IAM-001 | User accounts | MVP | implemented | [R-AUTH-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented), [R-AUTH-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| IAM-002 | System administrator | MVP | implemented | [R-AUTHZ-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-AUTHZ-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-AUTH-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| IAM-003 | Per-user options | MVP | implemented | [R-AUTH-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented), [R-AUTH-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| IAM-004 | User status and disabling | MVP | implemented | [R-AUTH-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| IAM-005 | Anonymous user | MVP | implemented | [R-AUTHZ-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-AUTHZ-035](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-NPM-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-AUTH-037](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| IAM-006 | Auditor role | P1 | implemented | [R-AUTHZ-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented) |
| IAM-007 | Delegated system roles: resource manager and webhook manager | P1 | implemented | [R-AUTHZ-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented) |
| IAM-008 | Scan-related roles | MVP | implemented | [R-VULN-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented) |
| IAM-009 | User management operations | MVP | implemented | [R-AUTH-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| IAM-010 | Administrator recovery by bootstrap credentials | MVP | implemented | [R-AUTH-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented), [R-AUTH-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| IAM-011 | User invitation by email | Out of scope | open | – |
| IAM-012 | Persistent login ("remember me") | P2 | open | – |
| IAM-013 | Groups | MVP | implemented | [R-AUTHZ-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-AUTH-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented), [R-AUTH-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| IAM-014 | Group membership management | MVP | implemented | [R-AUTH-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented), [R-AUTH-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| IAM-015 | Auto-join groups | P1 | implemented | [R-AUTH-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| IAM-016 | Administrator groups | MVP | implemented | [R-AUTHZ-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-AUTHZ-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-AUTH-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented), [R-AUTH-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| IAM-017 | Groups from external realms | P2 | open | – |
| IAM-018 | Group management operations | MVP | implemented | [R-AUTH-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| IAM-019 | Permission policy model | MVP | implemented | [R-AUTHZ-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-AUTHZ-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented) |
| IAM-020 | Repository resources and repository wildcards | MVP | implemented | [R-AUTHZ-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented) |
| IAM-021 | Include and exclude patterns | MVP | implemented | [R-AUTHZ-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-NPM-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| IAM-022 | Repository actions | MVP | implemented | [R-AUTHZ-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-NPM-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| IAM-023 | Permissions on remote repositories | MVP | implemented | [R-AUTHZ-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-NPM-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| IAM-024 | Permissions through virtual repositories | MVP | implemented | [R-AUTHZ-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-AUTHZ-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-NPM-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| IAM-025 | Build resources and actions | P1 | specified | [R-AUTHZ-027](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) |
| IAM-026 | Release-set resources and actions | Later | open | – |
| IAM-027 | Distribution-target resources and actions | Later | open | – |
| IAM-028 | CI pipeline-source resources and actions | Out of scope | open | – |
| IAM-029 | Delegated policy management (manage action) | P1 | implemented | [R-AUTHZ-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented) |
| IAM-030 | Effective permissions view | P1 | implemented | [R-API-034](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-UI-028](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTHZ-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented) |
| IAM-031 | Permission policy operations | MVP | implemented | [R-API-033](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTHZ-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented) |
| IAM-032 | Hide existence of unauthorized resources | P1 | specified | [R-API-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTHZ-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-AUTHZ-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md), [R-EP-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/endpoints.md) (implemented) |
| IAM-033 | Older permission interfaces | P2 | open | – |
| IAM-034 | Control over anonymous grants by non-administrators | P2 | open | – |
| IAM-035 | Encrypted client passwords | P2 | open | – |
| IAM-036 | Basic-authentication controls | P1 | implemented | [R-AUTH-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented), [R-AUTH-033](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| IAM-037 | Token generation by basic-authenticated users | P1 | implemented | [R-AUTH-027](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| IAM-038 | Token lifetime limits and expiry notifications | MVP | implemented | [R-AUTH-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented), [R-AUTH-032](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented), [R-AUTH-040](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| IAM-039 | Multi-factor authentication (TOTP) | P2 | implemented | [R-AUTH-048](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| IAM-040 | Hide global identity mappings from project administrators | P2 | open | – |
| IAM-041 | Password expiration policy | P2 | open | – |
| IAM-069 | Password strength policy | P1 | implemented | [R-AUTH-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| IAM-042 | Temporary login suspension and account lockout | P1 | implemented | [R-AUTH-038](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| IAM-043 | Inter-service join key | Out of scope | open | – |
| IAM-044 | Legacy API keys | Out of scope | open | – |
| IAM-045 | Encryption of stored configuration secrets | MVP | implemented | [R-ARCH-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-REPO-033](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| IAM-046 | Signing key pairs | P2 | open | – |
| IAM-047 | External secret-manager connectors (HashiCorp Vault) | P2 | open | – |
| IAM-048 | JAR signing keystore for virtual repositories | P2 | open | – |
| IAM-049 | Trusted public keys | Later | open | – |
| IAM-050 | SSH authentication | P2 | open | – |
| IAM-051 | Projects | MVP | implemented | [R-AUTHZ-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented) |
| IAM-052 | Project administrators and delegated privileges | MVP | implemented | [R-AUTHZ-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented) |
| IAM-053 | Project members | P2 | open | – |
| IAM-054 | Global roles | P2 | open | – |
| IAM-055 | Project roles | P2 | open | – |
| IAM-056 | Role action catalog | P2 | open | – |
| IAM-057 | Repository ownership by projects | MVP | implemented | [R-AUTHZ-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented) |
| IAM-058 | Sharing repositories across projects | P2 | open | – |
| IAM-059 | Project-aware sharing through internal remote repositories | Later | open | – |
| IAM-060 | Builds in projects | P2 | open | – |
| IAM-061 | Project storage quotas | P2 | open | – |
| IAM-062 | Anonymous access in projects | P2 | implemented | [R-AUTHZ-033](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented) |
| IAM-063 | Environments | P2 | open | – |
| IAM-064 | Environments on roles and repositories | P2 | open | – |
| IAM-065 | Project-scoped scan policies, scopes and reports | Later | open | – |
| IAM-066 | Migration from permission policies to projects | Later | open | – |
| IAM-067 | Project count limits per subscription | Out of scope | open | – |
| IAM-068 | Project and role management operations | P2 | open | – |

</details>

## Authentication providers and human login (AUTHN)

Catalog page: [authentication-providers.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/authentication-providers.md) · specified by priority: MVP 13 of 13 · P1 5 of 5 · P2 0 of 25 · Out of scope 0 of 1

<details>
<summary>44 features: 18 specified, 26 open, 18 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| AUTHN-001 | Delegated authentication with one internal credential | MVP | implemented | [R-AUTH-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| AUTHN-002 | External base URL as a prerequisite for single sign-on | MVP | implemented | [R-AUTH-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| AUTHN-003 | Internal password login and the basic-authentication switch | MVP | implemented | [R-AUTH-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| AUTHN-004 | Fallback from an external directory to the internal password | P2 | open | – |
| AUTHN-005 | Just-in-time user creation and transient users | MVP | implemented | [R-AUTH-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| AUTHN-006 | Profile access for externally created users | MVP | implemented | [R-AUTH-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented), [R-AUTH-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| AUTHN-007 | OAuth single sign-on general settings | MVP | implemented | [R-AUTH-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented), [R-AUTH-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| AUTHN-008 | OpenID Connect provider definition | MVP | implemented | [R-AUTH-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| AUTHN-009 | Authorization code flow with PKCE | MVP | implemented | [R-AUTH-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented), [R-AUTH-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| AUTHN-010 | Preset provider types: Google, GitHub, Cloud Foundry UAA | P2 | open | – |
| AUTHN-011 | Login-flow state across cluster nodes | MVP | implemented | [R-AUTH-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented), [R-AUTH-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented), [R-AUTH-042](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| AUTHN-012 | Binding an internal account to an OAuth identity | P2 | open | – |
| AUTHN-013 | Automatic pairing of SSO users by e-mail address | P2 | open | – |
| AUTHN-014 | Personal sign-up through public OAuth providers and invitations | Out of scope | open | – |
| AUTHN-015 | SAML service-provider login | P2 | open | – |
| AUTHN-016 | SAML configurations | P2 | open | – |
| AUTHN-017 | Encrypted SAML assertions | P2 | open | – |
| AUTHN-018 | Group association from SAML attributes | P2 | open | – |
| AUTHN-019 | Automatic redirect to the SAML IdP | P2 | open | – |
| AUTHN-020 | SAML single logout | P2 | open | – |
| AUTHN-021 | LDAP group lookup for SAML users | P2 | open | – |
| AUTHN-022 | LDAP connection settings | P2 | open | – |
| AUTHN-023 | LDAP login flow | P2 | open | – |
| AUTHN-024 | LDAPS, timeouts and directory tuning | P2 | open | – |
| AUTHN-025 | LDAP group settings and mapping strategies | P2 | open | – |
| AUTHN-026 | Importing and synchronizing directory groups | P2 | open | – |
| AUTHN-027 | Authentication caching and directory revalidation | P2 | open | – |
| AUTHN-028 | SCIM 2.0 user and group provisioning | P1 | implemented | [R-AUTH-039](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| AUTHN-029 | SCIM connector token | P1 | implemented | [R-AUTH-039](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| AUTHN-030 | Effects of de-provisioning on credentials | P1 | implemented | [R-AUTH-039](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| AUTHN-031 | Trusted reverse-proxy authentication | P2 | open | – |
| AUTHN-032 | Crowd / Jira user-management connector | P2 | open | – |
| AUTHN-033 | Crowd group import | P2 | open | – |
| AUTHN-034 | Mutual TLS client authentication | P2 | open | – |
| AUTHN-035 | One-time-password second factor | P2 | open | – |
| AUTHN-036 | Anonymous access | P1 | implemented | [R-AUTHZ-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-AUTH-037](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented), [R-AUTH-040](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| AUTHN-037 | Login page presentation | MVP | implemented | [R-UI-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTH-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| AUTHN-038 | UI session behavior | MVP | implemented | [R-UI-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTH-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented), [R-AUTH-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented), [R-AUTH-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| AUTHN-039 | User profile page | MVP | implemented | [R-UI-029](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTH-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| AUTHN-040 | Personal identity tokens | MVP | implemented | [R-UI-029](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTH-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented), [R-AUTH-027](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| AUTHN-041 | SSH public keys | P2 | open | – |
| AUTHN-042 | Password self-service and reset | P2 | open | – |
| AUTHN-043 | Legacy API key | P2 | open | – |
| AUTHN-044 | Browser login handoff for command-line tools | P1 | implemented | [R-AUTH-034](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented), [R-AUTH-036](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |

</details>

## Access tokens (TOK)

Catalog page: [access-tokens.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/access-tokens.md) · specified by priority: MVP 24 of 24 · P1 3 of 3 · P2 0 of 12 · Later 0 of 6 · Out of scope 0 of 3

<details>
<summary>48 features: 27 specified, 21 open, 26 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| TOK-001 | Access token as the system's own credential | MVP | implemented | [R-AUTH-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| TOK-002 | Token attributes and claims | MVP | implemented | [R-AUTH-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| TOK-003 | Self-contained signed token format | P2 | open | – |
| TOK-004 | Reference tokens | MVP | implemented | [R-AUTH-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented), [R-AUTH-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| TOK-005 | Identity tokens | MVP | implemented | [R-AUTH-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| TOK-006 | One-time display of token secrets | MVP | implemented | [R-AUTH-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented), [R-AUTH-027](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| TOK-007 | Scope expression | MVP | implemented | [R-AUTHZ-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-EP-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/endpoints.md) (implemented), [R-AUTH-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| TOK-008 | User-permissions scope | MVP | implemented | [R-AUTHZ-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-AUTHZ-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-AUTH-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| TOK-009 | Administrator scope | MVP | implemented | [R-AUTHZ-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-AUTH-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| TOK-010 | Group scope | MVP | implemented | [R-AUTHZ-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-AUTH-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| TOK-011 | Project-role scope | P2 | open | – |
| TOK-012 | Resource permission scope | MVP | implemented | [R-AUTHZ-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-AUTH-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| TOK-013 | Project membership read scopes | P2 | open | – |
| TOK-014 | System scopes | P1 | specified | [R-AUTHZ-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-AUTH-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) |
| TOK-015 | Transient subjects and automatic group membership | MVP | implemented | [R-AUTHZ-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-AUTHZ-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-AUTH-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| TOK-016 | Audience restriction | P2 | open | – |
| TOK-017 | Token lifetime and non-expiring tokens | MVP | implemented | [R-AUTH-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| TOK-018 | Default token expiry | MVP | implemented | [R-AUTH-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| TOK-019 | Maximum expiry for non-administrators | MVP | implemented | [R-AUTH-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| TOK-020 | Revocability threshold | P2 | open | – |
| TOK-021 | Persistence threshold | P2 | open | – |
| TOK-022 | Force-revocable flag | P2 | open | – |
| TOK-023 | Token expiry notifications | P2 | open | – |
| TOK-024 | Refreshable tokens and the refresh grant | P1 | implemented | [R-AUTH-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| TOK-025 | Create a token | MVP | implemented | [R-AUTH-027](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| TOK-026 | Token management screen | MVP | implemented | [R-UI-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTH-028](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| TOK-027 | List tokens | MVP | implemented | [R-AUTH-028](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| TOK-028 | Get token details | MVP | implemented | [R-AUTH-028](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| TOK-029 | Last-used tracking | P1 | implemented | [R-AUTH-031](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| TOK-030 | Revoke a token by ID | MVP | implemented | [R-AUTH-029](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| TOK-031 | Revoke a token by value | MVP | implemented | [R-AUTH-029](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| TOK-032 | Revocation semantics | MVP | implemented | [R-AUTH-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented), [R-AUTH-029](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| TOK-033 | Bearer authentication | MVP | implemented | [R-NPM-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-AUTH-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented), [R-AUTH-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented), [R-AUTH-033](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| TOK-034 | Token as the password in Basic authentication | MVP | implemented | [R-NPM-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-AUTH-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented), [R-AUTH-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented), [R-AUTH-033](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| TOK-035 | Command-line client token handling | P2 | open | – |
| TOK-036 | Token-signing key pair | P2 | open | – |
| TOK-037 | Custom signing certificates | P2 | open | – |
| TOK-038 | Signing key reset and rotation | P2 | open | – |
| TOK-039 | Cross-instance token trust | Later | open | – |
| TOK-040 | Centrally managed trust links between instances | Later | open | – |
| TOK-041 | Bootstrap administrator token | MVP | implemented | [R-AUTH-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| TOK-042 | Pairing tokens | Later | open | – |
| TOK-043 | Shared inter-service secret | Out of scope | open | – |
| TOK-048 | Lifetimes and cleanup of internal service credentials | Out of scope | open | – |
| TOK-044 | Legacy API keys | Later | open | – |
| TOK-045 | Hosted account-portal token | Out of scope | open | – |
| TOK-046 | Deprecated token operations of the repository service | Later | open | – |
| TOK-047 | Token operations of the distribution service | Later | open | – |

</details>

## OIDC federation for CI systems (CIOIDC)

Catalog page: [oidc-ci-integration.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/oidc-ci-integration.md) · specified by priority: MVP 20 of 20 · P1 9 of 9 · P2 2 of 10 · Later 0 of 1

<details>
<summary>40 features: 31 specified, 9 open, 28 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| CIOIDC-001 | OIDC provider configuration | MVP | implemented | [R-CI-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented), [R-CI-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented) |
| CIOIDC-002 | Generic OpenID Connect provider type | MVP | implemented | [R-CI-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented), [R-CI-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented), [R-CI-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented), [R-CI-031](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented), [R-CI-034](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented) |
| CIOIDC-003 | GitHub Actions provider type with organization restriction | P1 | implemented | [R-CI-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented), [R-CI-031](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented) |
| CIOIDC-004 | Azure DevOps provider type | P1 | implemented | [R-CI-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented), [R-CI-034](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented) |
| CIOIDC-005 | Provider configuration management operations | MVP | implemented | [R-CI-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented) |
| CIOIDC-006 | Project association of provider configurations | P1 | implemented | [R-CI-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented), [R-CI-035](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented) |
| CIOIDC-007 | Identity mapping | MVP | implemented | [R-CI-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented), [R-CI-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented) |
| CIOIDC-008 | Claims filter matching | MVP | implemented | [R-CI-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented) |
| CIOIDC-009 | Mapping evaluation order | MVP | implemented | [R-CI-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented) |
| CIOIDC-010 | Mapped token subject kinds and their combinations | MVP | implemented | [R-CI-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented), [R-CI-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented), [R-CI-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented) |
| CIOIDC-011 | Dynamic mapping pattern language | MVP | implemented | [R-CI-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented) |
| CIOIDC-012 | Dynamic user and group subjects | P1 | implemented | [R-CI-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented) |
| CIOIDC-013 | Dynamic resource scope from a claim | MVP | implemented | [R-AUTHZ-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-CI-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented), [R-CI-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented), [R-CI-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented) |
| CIOIDC-014 | Transient users from user-subject mappings | P1 | implemented | [R-AUTHZ-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-CI-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented), [R-CI-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented) |
| CIOIDC-015 | Project-scoped identity mappings | P1 | implemented | [R-CI-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented) |
| CIOIDC-016 | Hiding global identity mappings from project administrators | P2 | open | – |
| CIOIDC-017 | Identity mapping management operations | MVP | implemented | [R-CI-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented) |
| CIOIDC-018 | OIDC token exchange operation | MVP | implemented | [R-CI-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented), [R-CI-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented), [R-CI-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented), [R-CI-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented), [R-CI-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented), [R-CI-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented), [R-NPM-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| CIOIDC-019 | ID-token verification during exchange | MVP | implemented | [R-CI-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented), [R-CI-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented), [R-CI-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented) |
| CIOIDC-020 | Reference token in the exchange response | P2 | open | – |
| CIOIDC-021 | Explicit identity-mapping selection on exchange | P2 | open | – |
| CIOIDC-022 | Application-scoped exchange | Later | open | – |
| CIOIDC-023 | CI run metadata on exchange | P2 | implemented | [R-CI-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented) |
| CIOIDC-024 | Workflow snippet generator | P2 | implemented | [R-UI-035](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-CI-027](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented) |
| CIOIDC-025 | Companion CLI token exchange | P2 | open | – |
| CIOIDC-026 | GitHub App onboarding mode | P2 | open | – |
| CIOIDC-027 | Cloud IAM role binding to a user | P2 | open | – |
| CIOIDC-028 | Signed cloud caller-identity token exchange | P2 | open | – |
| CIOIDC-029 | Passwordless image pulls for Kubernetes workloads | P2 | open | – |
| CIOIDC-030 | `id_tokens` keyword | MVP | implemented | [R-CI-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented), [R-CI-028](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented), [R-NPM-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| CIOIDC-031 | ID-token signing, issuer, keys and lifetime | MVP | implemented | [R-CI-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented), [R-CI-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented), [R-CI-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented), [R-CI-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented) |
| CIOIDC-032 | Standard JWT claims in GitLab ID tokens | MVP | implemented | [R-CI-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented), [R-CI-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented) |
| CIOIDC-033 | GitLab-specific ID-token claims | MVP | implemented | [R-CI-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented), [R-CI-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented) |
| CIOIDC-034 | `sub` claim format and customization | MVP | implemented | [R-CI-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented), [R-CI-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented) |
| CIOIDC-035 | Pipeline source values | MVP | implemented | [R-CI-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented) |
| CIOIDC-036 | Fork and merge request pipelines | MVP | implemented | [R-CI-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented) |
| CIOIDC-037 | Protected refs and protected environments | MVP | implemented | [R-CI-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented) |
| CIOIDC-038 | `CI_JOB_TOKEN` properties | P1 | specified | [R-CI-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) |
| CIOIDC-039 | API endpoints that accept `CI_JOB_TOKEN` | P1 | specified | [R-CI-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) |
| CIOIDC-040 | Job-token allowlist and scope | P1 | specified | [R-CI-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) |

</details>

## Storage and blob providers (STOR)

Catalog page: [storage-and-blobs.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/storage-and-blobs.md) · specified by priority: MVP 12 of 12 · P1 7 of 7 · P2 5 of 20 · Later 0 of 1 · Out of scope 0 of 1

<details>
<summary>41 features: 24 specified, 17 open, 23 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| STOR-001 | Content-addressed binary storage with deduplication | MVP | implemented | [R-ARCH-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-ARCH-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-STOR-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented), [R-STOR-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented), [R-STOR-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented), [R-STOR-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| STOR-002 | Reference-only copy, move and delete | MVP | implemented | [R-ARCH-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-STOR-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented), [R-STOR-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented), [R-STOR-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented), [R-STOR-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| STOR-003 | Checksum-first transfers | P1 | implemented | [R-STOR-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| STOR-004 | SHA-256 kept as a first-class checksum | MVP | implemented | [R-ARCH-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-STOR-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| STOR-005 | SHA-256 backfill job | P2 | open | – |
| STOR-006 | Binary store configuration | MVP | implemented | [R-STOR-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented), [R-STOR-035](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| STOR-007 | Composable provider chain and built-in templates | P2 | open | – |
| STOR-008 | Local file-system store | P2 | open | – |
| STOR-009 | Node-local read cache | P2 | open | – |
| STOR-010 | Database blob store | P2 | open | – |
| STOR-011 | Sharded store with redundancy | P2 | implemented | [R-STOR-050](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented), [R-STOR-053](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| STOR-012 | Health-aware shards and read-only shards | P2 | implemented | [R-STOR-050](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented), [R-STOR-051](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented), [R-STOR-055](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented), [R-STOR-060](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| STOR-013 | Cross-zone sharding | P2 | open | – |
| STOR-014 | Cluster-shared node-local stores | P2 | open | – |
| STOR-015 | Rebalancing and storage optimization | P2 | implemented | [R-STOR-056](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented), [R-STOR-087](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| STOR-016 | Asynchronous upload to the persistent store | P2 | open | – |
| STOR-017 | Retry of store operations | P1 | implemented | [R-STOR-033](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| STOR-018 | Binary fetch workers for federated repositories | Later | open | – |
| STOR-019 | Direct (synchronous) upload to object storage | MVP | implemented | [R-ARCH-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-STOR-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented), [R-STOR-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| STOR-020 | Object-store connection and bucket settings | MVP | implemented | [R-STOR-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| STOR-021 | Object-store authentication | MVP | implemented | [R-STOR-031](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| STOR-022 | Object-store encryption | P1 | specified | [R-STOR-048](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md), [R-STOR-032](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented), [R-STOR-075](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented), [R-STOR-080](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented), [R-STOR-081](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented), [R-STOR-082](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented), [R-STOR-083](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented), [R-STOR-084](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented), [R-STOR-085](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented), [R-STOR-086](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented), [R-STOR-087](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented), [R-STOR-088](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented), [R-STOR-089](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented), [R-STOR-090](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md), [R-STOR-097](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented), [R-STOR-098](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented), [R-STOR-099](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented), [R-STOR-100](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented), [R-STOR-101](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented), [R-STOR-102](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented), [R-STOR-103](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| STOR-023 | Multipart upload and transfer thresholds | MVP | implemented | [R-STOR-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| STOR-024 | Object-store connection pool, timeouts and transport health | MVP | implemented | [R-STOR-033](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| STOR-025 | Outbound proxy for object-store traffic | P1 | implemented | [R-STOR-034](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| STOR-026 | Multi-bucket sharding on object storage | P2 | open | – |
| STOR-027 | Migration of an existing store into object storage | P2 | open | – |
| STOR-028 | Storage-class compatibility | P2 | open | – |
| STOR-029 | Compatibility with S3-compatible object stores | MVP | implemented | [R-STOR-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented), [R-STOR-035](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| STOR-030 | Google Cloud Storage | P2 | open | – |
| STOR-031 | Azure Blob Storage | P2 | open | – |
| STOR-032 | Download redirect to signed object-storage URLs | P2 | implemented | [R-UI-200](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-UI-201](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-STOR-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented), [R-STOR-070](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented), [R-STOR-072](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented), [R-STOR-074](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| STOR-033 | Minimum size for redirected downloads | P2 | implemented | [R-UI-200](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-STOR-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented), [R-STOR-070](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| STOR-034 | CDN-signed download URLs | P2 | open | – |
| STOR-035 | Client choice of the redirect target | P2 | open | – |
| STOR-036 | Garbage collection of unreferenced binaries | MVP | implemented | [R-STOR-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| STOR-037 | Garbage-collection schedule and manual run | MVP | implemented | [R-ARCH-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-STOR-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| STOR-038 | Pruning unreferenced data in the store | P1 | implemented | [R-STOR-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| STOR-039 | Storage summary | P1 | implemented | [R-OPS-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented), [R-STOR-028](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| STOR-040 | Storage quota and disk-space thresholds | P1 | implemented | [R-STOR-029](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| STOR-041 | Compact the embedded database | Out of scope | open | – |

</details>

## Retention, cleanup and archiving (RET)

Catalog page: [retention-and-cleanup.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/retention-and-cleanup.md) · specified by priority: P1 26 of 26 · P2 0 of 3 · Later 0 of 11 · Out of scope 0 of 2

<details>
<summary>42 features: 26 specified, 16 open, 24 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| RET-001 | Retention policy model | P1 | implemented | [R-UI-282](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-STOR-037](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| RET-002 | Global and project-scoped policies | P2 | open | – |
| RET-003 | Repository and path scope | P1 | implemented | [R-STOR-038](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| RET-004 | Package name and version selectors | P1 | implemented | [R-STOR-038](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| RET-005 | Age and usage conditions | P1 | implemented | [R-STOR-038](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| RET-006 | Property conditions | P1 | implemented | [R-STOR-038](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| RET-007 | Keep last N versions | P1 | implemented | [R-STOR-038](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| RET-008 | Combining conditions | P1 | implemented | [R-STOR-038](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| RET-009 | Lead file and format support | P1 | implemented | [R-STOR-039](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| RET-010 | Container images under package policies | P1 | implemented | [R-STOR-039](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| RET-011 | Cron schedule | P1 | implemented | [R-STOR-040](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| RET-012 | Maximum run duration and incremental processing | P1 | implemented | [R-STOR-040](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| RET-013 | Enable and disable a policy | P1 | implemented | [R-STOR-037](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| RET-014 | Manual run | P1 | implemented | [R-UI-282](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-STOR-041](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| RET-015 | Dry run | P1 | implemented | [R-UI-282](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-STOR-041](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| RET-016 | Stop a run and stop all runs | P1 | implemented | [R-STOR-041](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| RET-017 | Disable all policies | P1 | implemented | [R-STOR-041](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| RET-018 | Run concurrency, queuing and limits | P1 | implemented | [R-STOR-040](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| RET-019 | Edit and delete a policy | P1 | implemented | [R-STOR-037](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| RET-020 | Policy list and run history | P1 | implemented | [R-STOR-042](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| RET-021 | Run reports | P1 | implemented | [R-STOR-042](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| RET-022 | Package cleanup policy | P1 | implemented | [R-STOR-038](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| RET-023 | Build cleanup policy | P1 | specified | [R-STOR-043](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| RET-024 | Release-set cleanup policy | Later | open | – |
| RET-025 | Cleanup and archiving on federated repositories | Later | open | – |
| RET-026 | Retention and push replication | P2 | open | – |
| RET-027 | Package archive policy | Later | open | – |
| RET-028 | Archive instance pairing | Later | open | – |
| RET-029 | Archive search | Later | open | – |
| RET-030 | Restore from the archive | Later | open | – |
| RET-031 | Restore runs and reports | Later | open | – |
| RET-032 | Archive storage overview | Later | open | – |
| RET-033 | Archive and restore logging | Later | open | – |
| RET-034 | Artifact-level archive policy (older archive) | Later | open | – |
| RET-035 | Maximum unique snapshots, unique tags and tag revisions | P1 | implemented | [R-STOR-038](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| RET-036 | Unused-cache expiry on remote repositories | P1 | implemented | [R-STOR-045](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| RET-037 | Retention parameters per build name | P1 | specified | [R-STOR-043](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| RET-038 | Trash can interaction | P1 | implemented | [R-STOR-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| RET-039 | Release-set retention policies | Later | open | – |
| RET-042 | Search-driven and scripted custom cleanup | P2 | open | – |
| RET-040 | License-tier gating of retention features | Out of scope | open | – |
| RET-041 | Portal provisioning of hosted archive instances | Out of scope | open | – |

</details>

## High availability and deployment (HA)

Catalog page: [ha-and-deployment.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/ha-and-deployment.md) · specified by priority: MVP 49 of 49 · P1 11 of 14 · P2 1 of 10 · Later 0 of 3 · Out of scope 0 of 3

<details>
<summary>79 features: 61 specified, 18 open, 60 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| HA-001 | Active-active cluster of identical nodes | MVP | implemented | [R-ARCH-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-ARCH-032](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-HA-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented), [R-AUTH-042](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| HA-002 | Cluster-wide task execution without a primary node | MVP | implemented | [R-ARCH-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-ARCH-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-ARCH-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-HA-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented), [R-HA-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-003 | Shared metadata database as the cluster backbone | MVP | implemented | [R-ARCH-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-HA-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented), [R-HA-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-004 | Shared binary storage for all nodes | MVP | implemented | [R-ARCH-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-HA-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented), [R-HA-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-005 | Node-local persistent volume for transient data | MVP | implemented | [R-ARCH-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-HA-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented), [R-HA-035](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented), [R-HA-061](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-006 | Cluster-wide synchronization of configuration and state | MVP | implemented | [R-ARCH-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-ARCH-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-ARCH-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-ARCH-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-HA-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented), [R-HA-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-007 | Distributed locking through the database | MVP | implemented | [R-ARCH-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-ARCH-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-ARCH-033](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-HA-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented), [R-HA-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-008 | Network locality of cluster components | MVP | implemented | [R-HA-049](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-009 | Horizontal scaling: adding and removing nodes | MVP | implemented | [R-ARCH-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-ARCH-032](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-HA-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented), [R-HA-059](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented), [R-HA-032](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented), [R-AUTH-042](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| HA-010 | Deployment topology: single node or cluster | MVP | implemented | [R-ARCH-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-HA-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-011 | Active-passive warm standby | P2 | open | – |
| HA-012 | Single client entry point with path-based routing | MVP | implemented | [R-ARCH-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-HA-037](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-013 | Internal service registry and health-gated routing | Later | open | – |
| HA-014 | Availability-zone affinity for internal routing | P2 | open | – |
| HA-015 | Components deployed as separately scaled workloads | P1 | implemented | [R-ARCH-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-ARCH-036](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-HA-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented), [R-HA-062](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented), [R-HA-065](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented), [R-HA-068](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented), [R-HA-070](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-016 | Cluster encryption key | MVP | implemented | [R-API-049](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-ARCH-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-HA-027](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-017 | Service trust key provisioning and rotation | Out of scope | open | – |
| HA-018 | Internal TLS with a built-in certificate authority | P2 | implemented | [R-ARCH-035](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-ARCH-038](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-HA-063](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented), [R-HA-066](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-019 | Trust store for outbound TLS connections | MVP | implemented | [R-ARCH-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-HA-043](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-020 | IPv6 and dual-stack networking | P1 | implemented | [R-ARCH-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-HA-044](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-021 | Network ports and listener layout | MVP | implemented | [R-ARCH-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-EP-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/endpoints.md) (implemented), [R-HA-028](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-022 | Load balancer in front of the cluster | MVP | implemented | [R-HA-037](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-023 | Health endpoints for load balancers and probes | MVP | implemented | [R-HA-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented), [R-OPS-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| HA-024 | Proxy requirements for large and long transfers | MVP | implemented | [R-ARCH-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-HA-039](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-025 | Forwarded headers and the public base URL | MVP | implemented | [R-ARCH-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-EP-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/endpoints.md) (implemented), [R-HA-040](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-026 | Reverse-proxy configuration generator | P2 | open | – |
| HA-027 | Container-registry routing at the edge | P1 | implemented | [R-EP-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/endpoints.md) (implemented), [R-HA-041](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-028 | Client-certificate forwarding from the reverse proxy | P2 | open | – |
| HA-029 | Helm chart as the Kubernetes deployment | MVP | implemented | [R-HA-028](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented), [R-HA-031](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-030 | Fail-fast chart validation | MVP | implemented | [R-HA-029](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-031 | Cluster key provisioning in the chart | MVP | implemented | [R-HA-027](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-032 | Replica count and clustered mode in the chart | MVP | implemented | [R-HA-028](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented), [R-HA-032](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-033 | External database configuration in the chart | MVP | implemented | [R-HA-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-034 | Bundled evaluation database | P2 | open | – |
| HA-035 | Secrets handling in the chart | MVP | implemented | [R-HA-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-036 | Configuration rendering and override precedence | MVP | implemented | [R-HA-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented), [R-OPS-028](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| HA-037 | First-start bootstrap | MVP | specified | [R-HA-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented), [R-OPS-031](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| HA-038 | Kubernetes Service exposure | MVP | implemented | [R-EP-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/endpoints.md) (implemented), [R-HA-028](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented), [R-HA-037](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-039 | Ingress exposure | MVP | implemented | [R-EP-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/endpoints.md) (implemented), [R-HA-037](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-040 | Gateway API exposure | P1 | implemented | [R-EP-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/endpoints.md) (implemented), [R-HA-038](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented), [R-HA-053](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-041 | Bundled edge reverse proxy | P2 | open | – |
| HA-042 | TLS termination topology in Kubernetes | MVP | implemented | [R-HA-037](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-043 | Horizontal pod autoscaling | MVP | implemented | [R-HA-032](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-044 | Scheduling and disruption controls | MVP | implemented | [R-HA-032](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-045 | Container security hardening | MVP | implemented | [R-HA-033](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-046 | Health probes in the chart | MVP | implemented | [R-HA-034](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-047 | Graceful termination and connection draining | MVP | implemented | [R-ARCH-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-HA-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented), [R-HA-059](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-048 | Custom volumes and volume mounts | P1 | implemented | [R-HA-046](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-049 | Custom init containers | P1 | implemented | [R-HA-046](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-050 | Custom sidecar containers | P1 | implemented | [R-HA-046](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-051 | Environment variables, lifecycle hooks and ConfigMaps | P1 | implemented | [R-HA-046](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-052 | Resource requests, limits and sizing profiles | MVP | implemented | [R-HA-036](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented), [R-HA-050](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-053 | Persistence and storage back-end selection in the chart | MVP | implemented | [R-HA-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-054 | Network policies | MVP | implemented | [R-HA-042](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-055 | Log shipping and metrics integration in the chart | P1 | implemented | [R-HA-045](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-056 | Private image registry and air-gapped installation | P1 | implemented | [R-HA-047](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-057 | Server-side extension scripts delivered through the chart | Later | open | – |
| HA-073 | Message-broker TLS for the scanning component | Later | open | – |
| HA-058 | Supported database engine and versions | MVP | implemented | [R-HA-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-059 | Non-PostgreSQL database engines | Out of scope | open | – |
| HA-060 | Database provisioning | MVP | implemented | [R-HA-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-061 | Database connection settings | MVP | implemented | [R-HA-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-062 | Connection pool sizing and the cluster-wide connection budget | MVP | implemented | [R-ARCH-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-HA-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented), [R-HA-058](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-063 | TLS to the database | MVP | implemented | [R-HA-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-064 | PostgreSQL high availability and failover | MVP | implemented | [R-HA-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-065 | Database password rotation without downtime | P1 | implemented | [R-HA-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-066 | Schema migration on upgrade | MVP | implemented | [R-ARCH-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-HA-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented), [R-HA-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-067 | Hardware sizing tiers | MVP | implemented | [R-HA-050](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-068 | Platform prerequisites | MVP | implemented | [R-HA-049](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-074 | Preflight environment check | P2 | open | – |
| HA-075 | Deployment-wide outbound proxy for service traffic | P1 | open | – |
| HA-076 | Outbound destinations and air-gapped operation | P1 | open | – |
| HA-077 | Container installation without Kubernetes | P1 | open | – |
| HA-078 | Host installation from OS packages, archives and playbooks | P2 | open | – |
| HA-079 | Single-host evaluation installer | P2 | open | – |
| HA-069 | Rolling upgrade without downtime | MVP | implemented | [R-ARCH-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-HA-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented), [R-HA-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-070 | Upgrade preparation | MVP | implemented | [R-HA-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-071 | Uninstall and data cleanup | MVP | implemented | [R-HA-048](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| HA-072 | License installation and license gating of clustering | Out of scope | open | – |

</details>

## Operations, monitoring and configuration (OPS)

Catalog page: [operations-and-monitoring.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/operations-and-monitoring.md) · specified by priority: MVP 17 of 17 · P1 19 of 23 · P2 7 of 34 · Later 0 of 1 · Out of scope 0 of 25

<details>
<summary>100 features: 43 specified, 57 open, 38 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| OPS-001 | Ping | MVP | implemented | [R-OPS-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| OPS-002 | Readiness probe | MVP | implemented | [R-ARCH-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-OPS-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| OPS-003 | Liveness probe | MVP | implemented | [R-ARCH-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-OPS-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| OPS-004 | Health-check tuning | P1 | implemented | [R-OPS-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| OPS-005 | Version information | MVP | implemented | [R-OPS-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| OPS-006 | Application headers for anonymous callers | P1 | implemented | [R-OPS-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| OPS-007 | System information report | P2 | implemented | [R-OPS-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| OPS-008 | Service status overview | P1 | implemented | [R-API-038](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-UI-038](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-OPS-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented), [R-OPS-048](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented), [R-OPS-1080](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| OPS-009 | Cluster lock diagnostics | P2 | implemented | [R-OPS-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| OPS-010 | Outbound connection test | P2 | open | – |
| OPS-011 | Metrics endpoint | MVP | implemented | [R-OPS-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| OPS-012 | Core metric families | MVP | implemented | [R-BAK-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) (implemented), [R-EP-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/endpoints.md) (implemented), [R-OPS-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented), [R-OPS-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| OPS-013 | Auxiliary service metric families | P1 | implemented | [R-OPS-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| OPS-014 | Federation metric families | Later | open | – |
| OPS-015 | Metrics log output | P2 | open | – |
| OPS-016 | Runtime management beans | Out of scope | open | – |
| OPS-017 | Log set and file naming | MVP | implemented | [R-OPS-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| OPS-018 | Service log record format | MVP | implemented | [R-OPS-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| OPS-019 | Request log | MVP | implemented | [R-EP-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/endpoints.md) (implemented), [R-OPS-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| OPS-020 | Outbound request log | MVP | implemented | [R-OPS-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| OPS-021 | Front router access log | P2 | open | – |
| OPS-022 | Security access log | MVP | implemented | [R-AUTH-041](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented), [R-OPS-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented), [R-OPS-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| OPS-023 | Audit trail of security changes | MVP | implemented | [R-API-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-API-039](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-UI-037](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTH-041](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented), [R-OPS-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented), [R-OPS-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented), [R-OPS-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| OPS-024 | Log rotation and archiving | P2 | open | – |
| OPS-025 | Log level configuration | P1 | implemented | [R-OPS-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| OPS-026 | Temporary logger level override | P1 | implemented | [R-OPS-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| OPS-027 | System log viewer | P2 | open | – |
| OPS-028 | Live log API | P2 | open | – |
| OPS-029 | Syslog forwarding | P2 | open | – |
| OPS-030 | Log analytics integrations | P2 | open | – |
| OPS-031 | Support bundle | P1 | implemented | [R-OPS-027](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| OPS-032 | Scheduled system backups | P2 | implemented | [R-API-050](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-UI-048](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-BAK-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) (implemented), [R-BAK-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) (implemented), [R-BAK-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) (implemented), [R-BAK-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) (implemented), [R-BAK-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) (implemented), [R-BAK-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) (implemented), [R-BAK-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) (implemented), [R-BAK-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) (implemented), [R-BAK-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) (implemented), [R-BAK-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) (implemented), [R-BAK-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) (implemented), [R-BAK-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) (implemented), [R-BAK-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) (implemented), [R-BAK-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) (implemented), [R-BAK-029](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) (implemented), [R-HA-060](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| OPS-033 | Component backup and disaster recovery | P1 | implemented | [R-BAK-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) (implemented), [R-BAK-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) (implemented), [R-BAK-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) (implemented), [R-BAK-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) (implemented), [R-BAK-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) (implemented), [R-BAK-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) (implemented), [R-BAK-028](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) (implemented), [R-HA-060](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented), [R-HA-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented), [R-HA-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented), [R-HA-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented), [R-HA-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| OPS-034 | System export | P2 | implemented | [R-BAK-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) (implemented), [R-BAK-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) (implemented), [R-BAK-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) (implemented) |
| OPS-035 | System import | P2 | implemented | [R-BAK-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) (implemented), [R-BAK-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) (implemented), [R-BAK-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) (implemented), [R-BAK-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) (implemented), [R-BAK-029](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) (implemented) |
| OPS-036 | Repository export | P2 | open | – |
| OPS-037 | Repository import | P2 | open | – |
| OPS-038 | Identity-service configuration export and import | P2 | open | – |
| OPS-039 | Instance migration by export and import | P2 | implemented | [R-BAK-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) (implemented), [R-BAK-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) (implemented), [R-BAK-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) (implemented) |
| OPS-040 | Node configuration file | MVP | implemented | [R-ARCH-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-OPS-028](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| OPS-041 | Advanced runtime properties | P2 | open | – |
| OPS-042 | Central configuration descriptor | P2 | open | – |
| OPS-043 | Declarative configuration patch | P1 | specified | [R-OPS-029](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md), [R-OPS-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| OPS-044 | Configuration patch sections | P1 | specified | [R-OPS-029](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| OPS-045 | Deleting elements through a patch | P1 | specified | [R-OPS-029](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md), [R-OPS-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| OPS-046 | First-start bootstrap file | P1 | specified | [R-OPS-031](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| OPS-047 | Authentication-provider bootstrap file | P2 | open | – |
| OPS-048 | Identity-service configuration documents | P2 | open | – |
| OPS-049 | Application integrations | P2 | open | – |
| OPS-050 | MIME type mapping | P1 | implemented | [R-OPS-034](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| OPS-051 | External base URL | MVP | implemented | [R-EP-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/endpoints.md) (implemented), [R-AUTH-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented), [R-OPS-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| OPS-052 | Per-request base URL override | P1 | implemented | [R-EP-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/endpoints.md) (implemented), [R-OPS-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| OPS-053 | Server name, date format and help | P2 | open | – |
| OPS-054 | Logo | P2 | open | – |
| OPS-055 | System banner message | P1 | implemented | [R-OPS-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| OPS-056 | Login notice | P2 | open | – |
| OPS-057 | Repository-manager general settings | P1 | open | – |
| OPS-058 | Folder download limits | P2 | open | – |
| OPS-059 | Global replication blocking | P2 | open | – |
| OPS-060 | Mail server | P1 | specified | [R-OPS-033](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| OPS-061 | Reverse proxy configuration generator | P2 | open | – |
| OPS-062 | Container registry addressing method | P1 | open | – |
| OPS-063 | Reverse proxy deployment rules | P1 | open | – |
| OPS-064 | Load protection | P2 | open | – |
| OPS-065 | Maintenance jobs and schedules | P1 | implemented | [R-OPS-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| OPS-066 | Storage quota | P1 | implemented | [R-STOR-029](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| OPS-067 | Prune unreferenced data | P1 | implemented | [R-STOR-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) (implemented) |
| OPS-068 | Compact the embedded database | Out of scope | open | – |
| OPS-069 | SHA-256 backfill job | P2 | open | – |
| OPS-070 | Package metadata re-index | P2 | implemented | [R-REPO-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| OPS-071 | Maven index calculation | P2 | open | – |
| OPS-072 | Upgrade compatibility policy | MVP | implemented | [R-ARCH-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-HA-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| OPS-073 | Rolling upgrade of a cluster | MVP | implemented | [R-ARCH-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-HA-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| OPS-074 | Schema and data migrations on upgrade | MVP | implemented | [R-ARCH-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-ARCH-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-HA-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented), [R-HA-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) (implemented) |
| OPS-075 | Migration from another repository manager | P2 | open | – |
| OPS-076 | Signed release artifacts | P1 | open | – |
| OPS-077 | License-tier gating | Out of scope | open | – |
| OPS-078 | License management | Out of scope | open | – |
| OPS-079 | Portal accounts and sign-in | Out of scope | open | – |
| OPS-080 | Portal single sign-on | Out of scope | open | – |
| OPS-081 | DNS domain validation | Out of scope | open | – |
| OPS-082 | Usage explorer | Out of scope | open | – |
| OPS-083 | Detailed data-transfer logs | Out of scope | open | – |
| OPS-084 | Billing | Out of scope | open | – |
| OPS-085 | Hosted instance provisioning | Out of scope | open | – |
| OPS-086 | Portal users and roles | Out of scope | open | – |
| OPS-087 | Usage alert notifications | Out of scope | open | – |
| OPS-088 | Portal audit log | Out of scope | open | – |
| OPS-089 | Support contacts and support portal | Out of scope | open | – |
| OPS-090 | Subscription management | Out of scope | open | – |
| OPS-091 | Custom domain names for hosted instances | Out of scope | open | – |
| OPS-092 | Hosted log collection | Out of scope | open | – |
| OPS-093 | Hosted log streaming | Out of scope | open | – |
| OPS-094 | Hosted network access controls | Out of scope | open | – |
| OPS-095 | DNS routing policies | Out of scope | open | – |
| OPS-096 | Preview feature program | Out of scope | open | – |
| OPS-097 | Deployment registry and usage reporting | Out of scope | open | – |
| OPS-099 | Entitlement connector and offline entitlement registration | Out of scope | open | – |
| OPS-100 | Contributing-developer count | Out of scope | open | – |
| OPS-098 | Global read access to build information | P2 | open | – |

</details>

## Events and extensibility (EVT)

Catalog page: [events-and-extensibility.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/events-and-extensibility.md) · specified by priority: MVP 1 of 1 · P1 24 of 24 · P2 1 of 12 · Later 0 of 43 · Out of scope 0 of 2

<details>
<summary>82 features: 26 specified, 56 open, 2 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| EVT-001 | Asynchronous event dispatch to webhooks | P1 | specified | [R-OPS-035](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md), [R-OPS-042](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| EVT-002 | Common event envelope | P1 | specified | [R-OPS-036](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| EVT-003 | Actor context in events | P1 | specified | [R-OPS-036](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| EVT-004 | Artifact events | P1 | specified | [R-OPS-037](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| EVT-005 | Artifact property events | P1 | specified | [R-OPS-037](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| EVT-006 | Container image tag events | P1 | specified | [R-OPS-037](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| EVT-007 | Build events | P1 | specified | [R-OPS-037](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| EVT-008 | User lockout event | P2 | open | – |
| EVT-009 | First-generation release set events | Later | open | – |
| EVT-010 | Release set creation events | Later | open | – |
| EVT-011 | Release set promotion events | Later | open | – |
| EVT-012 | Distribution events | Later | open | – |
| EVT-013 | Distribution destination events | Later | open | – |
| EVT-014 | Upstream curation events | Later | open | – |
| EVT-015 | Scan status events | Later | open | – |
| EVT-016 | Application lifecycle events | Later | open | – |
| EVT-017 | Event catalog discovery | P1 | specified | [R-OPS-037](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| EVT-018 | Webhook subscription | P1 | specified | [R-OPS-038](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| EVT-019 | Repository and path filter | P1 | specified | [R-OPS-038](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| EVT-020 | Build filter | P1 | specified | [R-OPS-038](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| EVT-021 | Release, environment and application filters | Later | open | – |
| EVT-022 | Project-scoped subscriptions | P2 | open | – |
| EVT-023 | Standard webhook handler | P1 | specified | [R-OPS-040](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| EVT-024 | Payload signing and shared-secret header | P1 | specified | [R-OPS-040](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| EVT-025 | Templated webhook handler | P1 | specified | [R-OPS-041](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| EVT-026 | Payload template language | P1 | specified | [R-OPS-041](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| EVT-027 | Handler secrets | P1 | specified | [R-OPS-041](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| EVT-028 | Outbound proxy for delivery | P1 | specified | [R-OPS-042](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| EVT-029 | Private-network target protection | P1 | specified | [R-OPS-042](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| EVT-030 | Webhook management privileges | P1 | specified | [R-OPS-039](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| EVT-031 | Test delivery | P1 | specified | [R-OPS-043](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| EVT-032 | Delivery log | P1 | specified | [R-OPS-044](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| EVT-033 | Delivery log storage and streaming | P1 | specified | [R-OPS-044](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| EVT-034 | Webhook management UI | P1 | specified | [R-UI-039](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| EVT-035 | Recipes: triggering CI pipelines | P1 | specified | [R-OPS-041](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| EVT-036 | Recipes: chat and incident tools | P2 | open | – |
| EVT-037 | Interactive chat application | Out of scope | open | – |
| EVT-081 | Retired issue-tracker applications | Out of scope | open | – |
| EVT-038 | Scripting hook service | Later | open | – |
| EVT-039 | Hook kinds | Later | open | – |
| EVT-040 | Hook definition | Later | open | – |
| EVT-041 | Hook trigger filter | Later | open | – |
| EVT-042 | Hook decision protocol | Later | open | – |
| EVT-043 | Upload and storage pre-operation hooks | Later | open | – |
| EVT-044 | Download-flow hooks | Later | open | – |
| EVT-045 | Post-operation notification hooks | Later | open | – |
| EVT-046 | Build-information hooks | Later | open | – |
| EVT-047 | Replication hooks | Later | open | – |
| EVT-048 | Repository configuration hooks | Later | open | – |
| EVT-049 | Token lifecycle hooks | Later | open | – |
| EVT-050 | Runtime workload hook | Later | open | – |
| EVT-051 | HTTP-triggered hooks | Later | open | – |
| EVT-052 | Scheduled hooks | Later | open | – |
| EVT-053 | Script runtime API | Later | open | – |
| EVT-054 | Per-hook state store | Later | open | – |
| EVT-055 | Execution limits and failure backoff | Later | open | – |
| EVT-056 | Hook testing | Later | open | – |
| EVT-057 | Execution history and rerun | Later | open | – |
| EVT-058 | Action discovery metadata | Later | open | – |
| EVT-059 | Hook versions | Later | open | – |
| EVT-060 | Hook service settings | Later | open | – |
| EVT-061 | Hook management UI | Later | open | – |
| EVT-062 | Local development tooling and declarative management | Later | open | – |
| EVT-063 | Extension scripts: deployment and reload | Later | open | – |
| EVT-064 | Extension point catalog | Later | open | – |
| EVT-065 | Execution identity and elevation | Later | open | – |
| EVT-066 | REST-invoked executions | Later | open | – |
| EVT-067 | Build promotion and staging strategies | Later | open | – |
| EVT-068 | Extension authentication realms | Later | open | – |
| EVT-069 | Extension inventory, source retrieval, logging and UI | Later | open | – |
| EVT-070 | Machine-readable API description | MVP | implemented | [R-API-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| EVT-071 | Typed JSON configuration documents | P2 | open | – |
| EVT-072 | API deprecation lifecycle | P2 | implemented | [R-API-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-ARCH-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented) |
| EVT-073 | GraphQL query gateway | P2 | open | – |
| EVT-074 | Schema introspection and interactive console | P2 | open | – |
| EVT-075 | Package metadata GraphQL domain | P2 | open | – |
| EVT-076 | Legacy package metadata GraphQL | Later | open | – |
| EVT-077 | Remote tool server for AI assistants | P2 | open | – |
| EVT-078 | Experimental tool gating and approval | P2 | open | – |
| EVT-079 | Tool catalog | P2 | open | – |
| EVT-082 | In-product AI assistant | Later | open | – |
| EVT-080 | Client SDKs | P2 | open | – |

</details>

## Distribution and release lifecycle (DIST)

Catalog page: [distribution-and-lifecycle.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/distribution-and-lifecycle.md) · specified by priority: MVP 2 of 2 · Later 0 of 67 · Out of scope 0 of 1

<details>
<summary>70 features: 2 specified, 68 open, 2 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| DIST-001 | Release set model | Later | open | – |
| DIST-002 | Release set storage repositories | Later | open | – |
| DIST-003 | Create a release set version from sources | Later | open | – |
| DIST-004 | Release set signing keys | Later | open | – |
| DIST-005 | Creation validation, conflict resolution and dry run | Later | open | – |
| DIST-006 | Draft release set versions | Later | open | – |
| DIST-007 | Derive a version with include and exclude filters | Later | open | – |
| DIST-008 | Tags on release set versions | Later | open | – |
| DIST-009 | Properties on release set versions | Later | open | – |
| DIST-010 | Release set lists, version details and timeline | Later | open | – |
| DIST-011 | Find release set versions containing an artifact | Later | open | – |
| DIST-012 | Independent verification of a release set version | Later | open | – |
| DIST-013 | Delete and restore release set versions | Later | open | – |
| DIST-014 | Release set permissions | Later | open | – |
| DIST-015 | Release set background settings and metrics | Later | open | – |
| DIST-016 | Release sets across federated sites | Later | open | – |
| DIST-017 | Lifecycle stages | Later | open | – |
| DIST-018 | Assign repositories to stages | Later | open | – |
| DIST-019 | Lifecycle definition | Later | open | – |
| DIST-020 | Promote a release set version | Later | open | – |
| DIST-021 | Promotion rollback | Later | open | – |
| DIST-022 | Promotion records and queries | Later | open | – |
| DIST-023 | Security scan gate for release sets | Later | open | – |
| DIST-024 | Distribution topology and edge instances | MVP | implemented | [R-BAS-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) (implemented), [R-BAS-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) (implemented), [R-BAS-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) (implemented), [R-BAS-045](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) (implemented), [R-BAS-046](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) (implemented), [R-BAS-050](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) (implemented), [R-BAS-051](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) (implemented), [R-BAS-053](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) (implemented), [R-BAS-055](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) (implemented), [R-BAS-093](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) (implemented) |
| DIST-025 | Trust between source and edge instances | MVP | implemented | [R-BAS-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) (implemented), [R-BAS-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) (implemented), [R-BAS-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) (implemented), [R-BAS-052](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) (implemented), [R-BAS-133](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) (implemented), [R-BAS-127](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) (implemented) |
| DIST-026 | Signing key propagation to targets | Later | open | – |
| DIST-027 | Distribute a release set version | Later | open | – |
| DIST-028 | Target path mapping and repository auto-creation | Later | open | – |
| DIST-029 | Distribution tracking and monitoring | Later | open | – |
| DIST-030 | Abort a distribution | Later | open | – |
| DIST-031 | Distribution priority queue | Later | open | – |
| DIST-032 | Remote deletion from targets | Later | open | – |
| DIST-033 | Reporting of deletions made on targets | Later | open | – |
| DIST-034 | Received release sets on targets | Later | open | – |
| DIST-035 | Destination permissions | Later | open | – |
| DIST-036 | Distribution task maintenance | Later | open | – |
| DIST-037 | Distribution service operations | Later | open | – |
| DIST-038 | Legacy release sets assembled by the distribution service | Later | open | – |
| DIST-039 | One-step create, sign and distribute | Later | open | – |
| DIST-040 | Retention of received release sets on targets | Later | open | – |
| DIST-041 | Hosted-service edges and pooled edge licenses | Out of scope | open | – |
| DIST-068 | Edge instance capability profile and setup | Later | open | – |
| DIST-042 | Export a release set version as an archive | Later | open | – |
| DIST-043 | Import a release set archive | Later | open | – |
| DIST-044 | Evidence model | Later | open | – |
| DIST-045 | Evidence file format | Later | open | – |
| DIST-046 | Evidence signing keys and server-side verification | Later | open | – |
| DIST-047 | Deploy evidence to a subject | Later | open | – |
| DIST-048 | Server-assisted evidence preparation | Later | open | – |
| DIST-049 | Evidence on entities | Later | open | – |
| DIST-050 | Evidence attachments | Later | open | – |
| DIST-051 | Internally generated evidence | Later | open | – |
| DIST-052 | View, search and download evidence | Later | open | – |
| DIST-053 | Evidence lifecycle | Later | open | – |
| DIST-066 | Client-side evidence verification | Later | open | – |
| DIST-069 | Pull-request merge evidence collected at promotion | Later | open | – |
| DIST-070 | Evidence from CI attestations and third-party tools | Later | open | – |
| DIST-054 | Applications | Later | open | – |
| DIST-055 | Package binding | Later | open | – |
| DIST-056 | Application versions | Later | open | – |
| DIST-057 | Application promotion, release and rollback | Later | open | – |
| DIST-058 | Lifecycle policies, rules and templates | Later | open | – |
| DIST-059 | Gate evaluations | Later | open | – |
| DIST-060 | Waivers | Later | open | – |
| DIST-061 | Compliance frameworks | Later | open | – |
| DIST-062 | Governance activity log | Later | open | – |
| DIST-063 | Governance insights | Later | open | – |
| DIST-064 | External governance integrations | Later | open | – |
| DIST-065 | Distribution and air-gapped transfer of application versions | Later | open | – |
| DIST-067 | Runtime status of released application versions | Later | open | – |

</details>

## Security scanning and curation (SEC)

Catalog page: [security-scanning-and-curation.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/security-scanning-and-curation.md) · specified by priority: MVP 18 of 18 · P1 4 of 18 · P2 1 of 17 · Later 0 of 43 · Out of scope 0 of 2

<details>
<summary>98 features: 23 specified, 75 open, 20 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| SEC-001 | Package risk data source | MVP | implemented | [R-VULN-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-035](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-049](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-044](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-058](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented) |
| SEC-002 | Online synchronization of the vulnerability database | MVP | implemented | [R-VULN-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-035](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-045](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented) |
| SEC-003 | Offline synchronization of the vulnerability database | MVP | implemented | [R-VULN-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-035](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-049](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-044](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-058](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented) |
| SEC-004 | Malicious package intelligence | MVP | implemented | [R-VULN-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented) |
| SEC-005 | Package labels | P2 | open | – |
| SEC-006 | Custom licenses | P2 | open | – |
| SEC-090 | Package intelligence browser | P2 | open | – |
| SEC-007 | Upstream curation service | P1 | implemented | [R-CUR-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/remote-curation.md) (implemented), [R-CUR-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/remote-curation.md) (implemented), [R-CUR-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/remote-curation.md) (implemented), [R-CUR-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/remote-curation.md) (implemented), [R-CUR-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/remote-curation.md) (implemented), [R-CUR-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/remote-curation.md) (implemented), [R-CUR-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/remote-curation.md) (implemented) |
| SEC-008 | Curated remote repositories | P1 | open | – |
| SEC-009 | Curation policy | P1 | open | – |
| SEC-010 | Curation policy scope | P1 | open | – |
| SEC-011 | Curation condition model | P1 | open | – |
| SEC-012 | Malicious package condition | MVP | implemented | [R-VULN-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented) |
| SEC-013 | Vulnerability conditions | P1 | open | – |
| SEC-014 | Package age conditions | P1 | open | – |
| SEC-015 | Single-version and end-of-life conditions | P2 | open | – |
| SEC-016 | License conditions | P2 | open | – |
| SEC-017 | Project health and image provenance conditions | P2 | open | – |
| SEC-018 | Label list conditions | P2 | open | – |
| SEC-019 | Package integrity condition | P2 | open | – |
| SEC-020 | Custom conditions | P2 | open | – |
| SEC-021 | Block and dry-run actions | P1 | open | – |
| SEC-022 | Pending-data handling | P1 | open | – |
| SEC-023 | Enforcement on cached packages | P1 | open | – |
| SEC-024 | Pass-through evaluation mode | P2 | open | – |
| SEC-025 | Compliant version fallback | P1 | open | – |
| SEC-026 | Compliant version fallback per client | P1 | open | – |
| SEC-027 | Curated remote repositories inside virtual repositories | P1 | open | – |
| SEC-028 | Policy waivers | P1 | open | – |
| SEC-029 | Waiver requests and approval | P2 | implemented | [R-CUR-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/remote-curation.md) (implemented) |
| SEC-030 | Time-limited waivers | P2 | open | – |
| SEC-031 | Waivers for pending and fully blocked packages | P2 | open | – |
| SEC-032 | Curation audit log | P1 | implemented | [R-CUR-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/remote-curation.md) (implemented), [R-CUR-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/remote-curation.md) (implemented) |
| SEC-033 | Compliant version fallback audit | P2 | open | – |
| SEC-034 | Curation notifications | P2 | open | – |
| SEC-035 | Curation roles | P1 | implemented | [R-CUR-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/remote-curation.md) (implemented) |
| SEC-036 | Effective policies of a repository | P1 | open | – |
| SEC-037 | Curation management operations | P1 | implemented | [R-CUR-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/remote-curation.md) (implemented), [R-CUR-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/remote-curation.md) (implemented) |
| SEC-038 | Dependency pre-check | P2 | open | – |
| SEC-039 | On-demand evaluation of uncovered packages | Later | open | – |
| SEC-040 | Curation policy sharing across sites | Later | open | – |
| SEC-041 | Redirect endpoint for intercepted public registry traffic | P2 | open | – |
| SEC-042 | Indexing scope | MVP | implemented | [R-MAL-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) (implemented), [R-VULN-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-033](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-048](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-057](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented) |
| SEC-043 | Scanning on upload and on cache | MVP | implemented | [R-MAL-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) (implemented), [R-MAL-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) (implemented), [R-MAL-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) (implemented), [R-VULN-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-033](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-048](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-057](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented) |
| SEC-044 | On-demand indexing and reindexing | MVP | implemented | [R-VULN-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented) |
| SEC-045 | Scan data retention | Later | open | – |
| SEC-046 | File-name exclusion from indexing | Later | open | – |
| SEC-047 | Scan status | MVP | specified | [R-MAL-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) (implemented), [R-VULN-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-037](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) |
| SEC-048 | Continuous re-evaluation | MVP | implemented | [R-MAL-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) (implemented), [R-MAL-037](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) (implemented), [R-VULN-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented) |
| SEC-049 | Scan results view | MVP | specified | [R-UI-255](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-UI-258](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-MAL-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) (implemented), [R-MAL-039](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) (implemented), [R-MAL-042](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) (implemented), [R-MAL-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) (implemented), [R-VULN-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-037](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) |
| SEC-050 | Scan policy model | Later | open | – |
| SEC-051 | Security rule criteria | Later | open | – |
| SEC-052 | License rule criteria | Later | open | – |
| SEC-053 | Operational risk rules and scoring | Later | open | – |
| SEC-054 | Scan policy actions | Later | open | – |
| SEC-055 | Scan scopes | Later | open | – |
| SEC-056 | Apply a scan scope to existing content | Later | open | – |
| SEC-057 | Violations | Later | open | – |
| SEC-058 | Ignore rules | Later | open | – |
| SEC-059 | Violation notifications and webhooks | Later | open | – |
| SEC-060 | Issue tracker integration | Later | open | – |
| SEC-097 | Export of findings to external security dashboards | Later | open | – |
| SEC-061 | Block downloads on violation | MVP | specified | [R-MAL-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) (implemented), [R-VULN-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-037](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) |
| SEC-062 | Block downloads of not-yet-scanned artifacts | MVP | implemented | [R-MAL-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) (implemented), [R-MAL-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) (implemented), [R-MAL-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) (implemented), [R-VULN-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented) |
| SEC-063 | Download status check | MVP | implemented | [R-MAL-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) (implemented), [R-MAL-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) (implemented), [R-VULN-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented) |
| SEC-064 | Global blocking overrides | MVP | implemented | [R-MAL-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) (implemented), [R-VULN-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented) |
| SEC-065 | SBOM generation | Later | open | – |
| SEC-066 | SBOM export | Later | open | – |
| SEC-067 | SBOM import and aggregation | Later | open | – |
| SEC-068 | Dependency graph and transitive SBOM | Later | open | – |
| SEC-091 | Base image detection | Later | open | – |
| SEC-069 | License detection and management | Later | open | – |
| SEC-070 | License conclusion by priority | Later | open | – |
| SEC-071 | License attribution report | Later | open | – |
| SEC-072 | Scan result export per resource | MVP | implemented | [R-VULN-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented) |
| SEC-073 | Aggregated security reports | Later | open | – |
| SEC-074 | Affected-resource search | MVP | implemented | [R-VULN-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented) |
| SEC-075 | Scanned-resource search | Later | open | – |
| SEC-076 | Summaries, comparison and differences | Later | open | – |
| SEC-077 | Remediation suggestions | Later | open | – |
| SEC-078 | Custom issues | Later | open | – |
| SEC-079 | Scanner audit log | Later | open | – |
| SEC-080 | Scanner operational settings | Later | open | – |
| SEC-092 | Security overview dashboard | MVP | implemented | [R-VULN-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented) |
| SEC-094 | Threat intelligence feed with impact check | Later | open | – |
| SEC-095 | Scanner processing failures and retries | Later | open | – |
| SEC-096 | Scanner system status | Later | open | – |
| SEC-081 | Vulnerability applicability analysis | Later | open | – |
| SEC-082 | Secret detection in stored artifacts | Later | open | – |
| SEC-083 | Misconfiguration and first-party code analysis | Later | open | – |
| SEC-084 | Runtime-aware filtering and runtime monitoring | Later | open | – |
| SEC-085 | Source-code scanning outside the registry | Later | open | – |
| SEC-086 | Patched-package substitution at resolution time | Later | open | – |
| SEC-087 | Malicious model and agent-skill detection | Later | open | – |
| SEC-093 | Snippet detection | Later | open | – |
| SEC-098 | CI workflow injection detection | Later | open | – |
| SEC-088 | Entitlement checks | Out of scope | open | – |
| SEC-089 | Data-provider malicious-package digest | Out of scope | open | – |

</details>

## UI inventory (UI)

Catalog page: [ui-inventory.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/ui-inventory.md) · specified by priority: MVP 33 of 33 · P1 14 of 14 · P2 0 of 8 · Later 0 of 3 · Out of scope 0 of 3

<details>
<summary>61 features: 47 specified, 14 open, 43 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| UI-001 | Application shell and header | MVP | implemented | [R-UI-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-002 | Areas and navigation map | MVP | implemented | [R-UI-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-003 | Project scope selector | MVP | implemented | [R-UI-041](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-004 | User menu | MVP | implemented | [R-UI-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-005 | Permission-driven rendering | MVP | implemented | [R-UI-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTHZ-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented) |
| UI-006 | Login screen | MVP | implemented | [R-UI-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-007 | First-run onboarding wizard | P2 | open | – |
| UI-058 | Supported browsers | MVP | implemented | [R-UI-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-008 | Packages list screen | MVP | implemented | [R-UI-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-009 | Package details screen | MVP | implemented | [R-UI-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-UI-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-UI-111](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-010 | Install command panel | MVP | implemented | [R-UI-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-011 | Artifact browser screen | MVP | implemented | [R-UI-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-012 | Item actions and their required permissions | MVP | implemented | [R-UI-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-013 | Deploy dialog | P1 | implemented | [R-UI-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-014 | Copy and move dialog | P1 | implemented | [R-UI-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-015 | Folder download dialog | P2 | open | – |
| UI-016 | Delete item action | MVP | implemented | [R-UI-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-017 | Delete-versions dialog | P2 | open | – |
| UI-018 | Trash can in the tree | P1 | implemented | [R-UI-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-019 | Global search box | P1 | implemented | [R-UI-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-020 | Artifact search on the browser page | P1 | implemented | [R-UI-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-021 | Client setup dialog | MVP | implemented | [R-UI-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-022 | Credential step and token embedding | MVP | implemented | [R-UI-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-023 | Snippet templating | MVP | implemented | [R-API-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-UI-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-024 | npm client instructions | MVP | implemented | [R-UI-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-NPM-041](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| UI-025 | NuGet client instructions | MVP | implemented | [R-UI-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-NUGET-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| UI-026 | Instructions for other formats | P1 | implemented | [R-UI-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-027 | Federated repository instructions | Later | open | – |
| UI-028 | Builds list | P1 | specified | [R-UI-040](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| UI-029 | Build run details | P1 | specified | [R-UI-040](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| UI-030 | Repositories screen | MVP | implemented | [R-UI-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-031 | Create and edit repository form | MVP | implemented | [R-UI-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-UI-080](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-UI-081](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-UI-082](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-UI-083](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-UI-084](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-UI-085](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-UI-086](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-UI-087](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-UI-088](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-REPO-063](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| UI-032 | Virtual repository member selector | MVP | implemented | [R-UI-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-UI-081](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-033 | Quick repository setup wizard | P1 | implemented | [R-UI-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-034 | Property sets screen | P2 | open | – |
| UI-035 | Users screen | MVP | implemented | [R-UI-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-036 | User editor | MVP | implemented | [R-UI-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-037 | Groups screen and group editor | MVP | implemented | [R-UI-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-038 | Anonymous user page | P1 | implemented | [R-UI-032](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-039 | Permissions screen | MVP | implemented | [R-UI-027](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-040 | Permission policy editor | MVP | implemented | [R-UI-027](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-041 | Access tokens screen | MVP | implemented | [R-UI-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-042 | User management settings screen | P1 | implemented | [R-UI-032](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-043 | General security settings screen | MVP | implemented | [R-UI-031](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-044 | General settings screen | MVP | implemented | [R-UI-033](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-045 | General repository settings screen | P1 | implemented | [R-UI-034](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-046 | Webhooks screen | P1 | specified | [R-UI-039](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| UI-047 | Webhook editor | P1 | specified | [R-UI-039](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| UI-048 | Webhook troubleshooting tab | P2 | open | – |
| UI-049 | CI identity integration screen | MVP | implemented | [R-UI-035](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-CI-027](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented) |
| UI-050 | Projects overview | MVP | implemented | [R-UI-041](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-051 | Create and edit project dialog | MVP | implemented | [R-UI-041](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-052 | Project storage quota indicators | P2 | open | – |
| UI-056 | Project members screen | P2 | open | – |
| UI-057 | Global roles and project roles screens | P2 | open | – |
| UI-053 | Profile page | MVP | implemented | [R-UI-029](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| UI-054 | Federation status dashboard | Later | open | – |
| UI-061 | Federation monitoring screens of the older embedded synchronization mode | Later | open | – |
| UI-055 | Hosted account portal dashboard | Out of scope | open | – |
| UI-059 | Site launcher across hosted sites and subscriptions | Out of scope | open | – |
| UI-060 | In-product AI assistant panel | Out of scope | open | – |

</details>

## Content API operation catalog (API)

Catalog page: [api-content-operations.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/api-content-operations.md) · specified by priority: MVP 15 of 15 · P1 56 of 56 · P2 0 of 41 · Later 0 of 48 · Out of scope 0 of 3

<details>
<summary>163 features: 71 specified, 92 open, 52 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| API-001 | Common operation conventions | MVP | implemented | [R-API-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-API-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-API-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-API-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-API-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-API-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| API-002 | Start, monitor and stop unreferenced-binary pruning | P1 | implemented | [R-API-040](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| API-003 | Item information (file or folder) | MVP | implemented | [R-API-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| API-004 | File list | P1 | implemented | [R-API-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| API-005 | Download statistics of a file | P1 | implemented | [R-API-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| API-006 | Last-modified item under a path | P2 | open | – |
| API-007 | Read item properties | P1 | implemented | [R-API-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| API-008 | Effective permissions on an item | P1 | implemented | [R-API-034](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| API-009 | Set item properties | P1 | implemented | [R-API-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| API-010 | Delete item properties | P1 | implemented | [R-API-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| API-011 | Update item properties (partial) | P1 | implemented | [R-API-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| API-012 | Compute SHA-256 for legacy items | P2 | open | – |
| API-013 | Deploy a file or create a folder | MVP | implemented | [R-API-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| API-014 | Deploy by checksum | P1 | implemented | [R-API-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| API-015 | Deploy and extract an archive | P2 | open | – |
| API-016 | Download a file | MVP | implemented | [R-API-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| API-017 | Download a single entry from an archive | P2 | open | – |
| API-018 | Download all artifacts of a build as an archive | P2 | open | – |
| API-019 | Download a folder or repository as an archive | P2 | open | – |
| API-020 | Server-side download (cache warm-up) | P2 | open | – |
| API-021 | RubyGems version list | P2 | open | – |
| API-022 | Delete a file or folder | MVP | implemented | [R-API-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| API-023 | Copy a file or folder | P1 | implemented | [R-API-027](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| API-024 | Move a file or folder | P1 | implemented | [R-API-027](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| API-025 | Create a signed download URL | P2 | open | – |
| API-026 | Rotate the signed-URL key | P2 | open | – |
| API-027 | Push artifacts to a discontinued external distribution service | Out of scope | open | – |
| API-028 | Invalidate cached remote metadata | P1 | implemented | [R-API-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-OPS-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| API-029 | List background tasks | P2 | open | – |
| API-030 | Rebalance redundant storage | P2 | open | – |
| API-031 | Storage summary | P1 | implemented | [R-API-040](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-OPS-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| API-032 | Recalculate the storage summary | P1 | implemented | [R-API-040](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-OPS-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| API-033 | Application metrics in OpenMetrics format | P1 | implemented | [R-API-038](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-OPS-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| API-034 | Puppet module and release listing | P2 | open | – |
| API-038 | Recalculate the index of other formats | P2 | open | – |
| API-039 | Recalculate RPM (YUM) metadata | P2 | open | – |
| API-040 | Recalculate NuGet metadata | P1 | implemented | [R-API-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-NUGET-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| API-041 | Recalculate npm indexes | P1 | implemented | [R-API-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-REPO-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| API-042 | Calculate a Maven index | P2 | open | – |
| API-043 | Calculate Maven metadata | P1 | implemented | [R-API-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| API-044 | Generate a Maven POM | P2 | open | – |
| API-045 | Recalculate PyPI indexes | P1 | implemented | [R-API-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| API-046 | PyPI JSON project metadata | P1 | specified | [R-API-036](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| API-047 | Recalculate Debian metadata | P2 | open | – |
| API-048 | Recalculate coordinates of cached Debian packages | P2 | open | – |
| API-049 | Create a Debian snapshot | P2 | open | – |
| API-050 | Recalculate a Helm chart index | P1 | implemented | [R-API-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| API-051 | Relocate misplaced CRAN archives | P2 | open | – |
| API-052 | Create a repository | MVP | implemented | [R-API-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-REPO-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| API-053 | Create repositories in a batch | P1 | implemented | [R-API-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-REPO-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| API-054 | Update a repository configuration | MVP | implemented | [R-API-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-REPO-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| API-055 | Update repositories in a batch | P1 | implemented | [R-API-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-REPO-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| API-056 | Check whether repositories exist | P2 | open | – |
| API-057 | Get a repository configuration | MVP | implemented | [R-API-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-REPO-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| API-058 | Get a format-filtered repository configuration | P1 | implemented | [R-API-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-REPO-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| API-059 | Get repository configurations by key | P1 | implemented | [R-API-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-REPO-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| API-060 | Get all repository configurations | P1 | implemented | [R-API-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-REPO-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| API-061 | List repositories | MVP | implemented | [R-API-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-REPO-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| API-062 | Shared remote repository configuration (deprecated) | P2 | open | – |
| API-063 | Delete a repository | MVP | implemented | [R-API-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-API-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-REPO-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| API-064 | Delete repositories in a batch | P1 | implemented | [R-API-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-REPO-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| API-065 | List repositories connectable from a project | P2 | open | – |
| API-066 | List project-scoped consumers of a repository | P2 | open | – |
| API-067 | Convert a local repository to federated | Later | open | – |
| API-068 | Convert federated repositories back to local | Later | open | – |
| API-069 | List federated repositories with configuration drift | Later | open | – |
| API-070 | Recover exhausted federation queues | Later | open | – |
| API-071 | Reconnect to the federation service | Out of scope | open | – |
| API-072 | Full synchronization of a federated repository | Later | open | – |
| API-073 | Propagate creation time during full sync | Later | open | – |
| API-074 | Resynchronize a member's configuration | Later | open | – |
| API-075 | Remove a member from all federations | Later | open | – |
| API-076 | Federation connection details of a repository | Later | open | – |
| API-077 | Federation state list and summary | Later | open | – |
| API-078 | Prioritize a federated repository | Later | open | – |
| API-079 | Legacy federation status (built-in synchronization) | Later | open | – |
| API-080 | Failed binary transfer tasks | Later | open | – |
| API-081 | Instance trust pairing | Later | open | – |
| API-082 | Replication configuration document | MVP | implemented | [R-REPO-050](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| API-083 | Get, set, update and delete a repository's replication | MVP | implemented | [R-REPO-050](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| API-084 | Replication status of a path | MVP | implemented | [R-REPO-056](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| API-085 | Run replication now | MVP | implemented | [R-REPO-056](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| API-086 | Create, replace or update multi-push replication | P2 | open | – |
| API-087 | Enable or disable replications in bulk | P2 | open | – |
| API-088 | Event-based pull replication channels | P2 | open | – |
| API-089 | Block and unblock replication globally | P2 | open | – |
| API-090 | Checksum (metadata-only) replication | P2 | open | – |
| API-091 | Query language execution | P2 | open | – |
| API-092 | Name search | P1 | implemented | [R-API-028](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| API-093 | Archive entry search (deprecated) | Later | open | – |
| API-094 | Maven coordinate search | P1 | implemented | [R-API-029](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| API-095 | Property search | P1 | implemented | [R-API-028](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| API-096 | Checksum search | P1 | implemented | [R-API-028](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| API-097 | Bad or missing client checksum search | P2 | open | – |
| API-098 | Not-downloaded-since search | P1 | implemented | [R-API-028](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| API-099 | Date-range search on selected date fields | P1 | implemented | [R-API-028](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| API-100 | Created-in-date-range search | P1 | implemented | [R-API-028](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| API-101 | Path pattern search | P1 | implemented | [R-API-028](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| API-102 | Builds that use an artifact as dependency | P2 | open | – |
| API-103 | License search | Later | open | – |
| API-104 | Version list search | P2 | open | – |
| API-105 | Latest version by layout | P2 | open | – |
| API-106 | Latest version by properties | P2 | open | – |
| API-107 | Build artifacts search | P1 | specified | [R-API-042](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| API-108 | Parent manifest lists of a container image | P2 | open | – |
| API-109 | Container image catalog | P1 | implemented | [R-API-029](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| API-110 | Container tag listing | P1 | implemented | [R-API-029](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| API-111 | Trash can operations | P1 | implemented | [R-API-027](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| API-112 | Remove redundant trash directory records | P2 | open | – |
| API-113 | Run garbage collection | MVP | implemented | [R-API-040](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-OPS-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| API-114 | List and read stored release sets | Later | open | – |
| API-115 | Delete a source release-set version | Later | open | – |
| API-116 | Import a release-set version from an archive | Later | open | – |
| API-117 | Retention of first-generation release sets | Later | open | – |
| API-118 | Distribution service metrics | Later | open | – |
| API-119 | Distribution target rules | Later | open | – |
| API-120 | Read release sets in the distribution service | Later | open | – |
| API-121 | Create, update and delete release sets | Later | open | – |
| API-122 | Sign a release-set version | Later | open | – |
| API-123 | Trigger a vulnerability scan of a release-set version | Later | open | – |
| API-124 | First-generation distribution status | Later | open | – |
| API-125 | Distribute a first-generation release-set version | Later | open | – |
| API-126 | Delete a first-generation release-set version from edge instances | Later | open | – |
| API-127 | Abort a first-generation distribution | Later | open | – |
| API-128 | Create, sign and distribute in one request | Later | open | – |
| API-129 | List registered edge instances | Later | open | – |
| API-130 | Distribute a second-generation release-set version | Later | open | – |
| API-131 | Abort, remote-delete and track second-generation distributions | Later | open | – |
| API-132 | Change the priority of a running distribution | Later | open | – |
| API-133 | Export and import release sets for disconnected sites | Later | open | – |
| API-134 | Release-set signing key | Later | open | – |
| API-135 | GPG keys for artifact signatures | Later | open | – |
| API-136 | Distribution service tokens | Out of scope | open | – |
| API-137 | Destination permissions | Later | open | – |
| API-138 | Stuck distributions and emergency actions | Later | open | – |
| API-139 | Redistribute recent release sets to one edge instance | Later | open | – |
| API-140 | Distribution service health and settings | Later | open | – |
| API-141 | Execute a named plugin execution | Later | open | – |
| API-142 | Download plugin source | Later | open | – |
| API-143 | List plugin executions and staging strategies | Later | open | – |
| API-144 | Get a build staging strategy | Later | open | – |
| API-145 | Execute a plugin-defined build promotion | Later | open | – |
| API-146 | Reload plugins | Later | open | – |
| API-147 | Tail server logs over the API | P2 | open | – |
| API-148 | Webhook subscription document | P1 | specified | [R-API-041](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md), [R-OPS-038](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| API-149 | List webhook subscriptions | P1 | specified | [R-API-041](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md), [R-OPS-038](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| API-150 | Create a webhook subscription | P1 | specified | [R-API-041](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md), [R-OPS-038](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| API-151 | Get a webhook subscription | P1 | specified | [R-API-041](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md), [R-OPS-038](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| API-152 | Replace a webhook subscription | P1 | specified | [R-API-041](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md), [R-OPS-038](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| API-153 | Delete a webhook subscription | P1 | specified | [R-API-041](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md), [R-OPS-038](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| API-154 | Test a webhook subscription | P1 | specified | [R-API-041](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md), [R-OPS-043](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| API-155 | Stream or fetch webhook delivery records | P1 | specified | [R-API-041](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md), [R-OPS-044](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| API-156 | Build information document | P1 | specified | [R-API-042](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| API-157 | List builds | P1 | specified | [R-API-042](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| API-158 | Upload build information | P1 | specified | [R-API-042](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| API-159 | List the runs of a build | P1 | specified | [R-API-042](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| API-160 | Delete build runs | P1 | specified | [R-API-042](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| API-161 | Append modules to a build run | P2 | open | – |
| API-162 | Get a build run | P1 | specified | [R-API-042](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| API-163 | Promote a build run | P1 | specified | [R-API-042](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| API-164 | Rename a build | P2 | open | – |
| API-165 | Set build retention | P1 | specified | [R-API-042](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| API-166 | Promote a container image | P1 | specified | [R-API-036](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |

</details>

## Operation catalog: administration API (ADMAPI)

Catalog page: [api-admin-operations.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/api-admin-operations.md) · specified by priority: MVP 34 of 34 · P1 20 of 23 · P2 0 of 23 · Later 0 of 28 · Out of scope 0 of 6

<details>
<summary>114 features: 54 specified, 60 open, 48 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| ADMAPI-001 | Callers and privilege tiers | MVP | implemented | [R-API-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-API-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTHZ-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-AUTHZ-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented) |
| ADMAPI-002 | Status codes and response bodies | MVP | implemented | [R-API-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-API-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-API-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-API-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTHZ-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented) |
| ADMAPI-003 | Paging styles | MVP | implemented | [R-API-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| ADMAPI-004 | Create user | MVP | implemented | [R-API-031](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTH-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| ADMAPI-005 | Get user | MVP | implemented | [R-API-031](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTH-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| ADMAPI-006 | List users | MVP | implemented | [R-API-031](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTH-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| ADMAPI-007 | Update user (partial) | MVP | implemented | [R-API-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-API-031](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTH-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| ADMAPI-008 | Delete user | MVP | implemented | [R-API-031](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTH-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| ADMAPI-009 | Add or remove groups of a user | MVP | implemented | [R-API-031](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTH-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| ADMAPI-010 | Change a user's password | P2 | open | – |
| ADMAPI-011 | Password expiry operations | P2 | open | – |
| ADMAPI-012 | Unlock a user | P1 | implemented | [R-API-031](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTH-038](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| ADMAPI-114 | Deprecated identity operations of the repository service | Later | open | – |
| ADMAPI-013 | Create group | MVP | implemented | [R-API-031](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTH-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| ADMAPI-014 | Get group | MVP | implemented | [R-API-031](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTH-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| ADMAPI-015 | List groups | MVP | implemented | [R-API-031](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTH-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| ADMAPI-016 | Update group | MVP | implemented | [R-API-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-API-031](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTH-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| ADMAPI-017 | Delete group | MVP | implemented | [R-API-031](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTH-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| ADMAPI-018 | Add or remove group members | MVP | implemented | [R-API-031](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTH-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| ADMAPI-019 | Global role operations | P1 | open | – |
| ADMAPI-020 | Create permission policy | MVP | implemented | [R-API-033](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTHZ-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented) |
| ADMAPI-021 | List permission policies | MVP | implemented | [R-API-033](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTHZ-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented) |
| ADMAPI-022 | Get permission policy | MVP | implemented | [R-API-033](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTHZ-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented) |
| ADMAPI-023 | Delete permission policy | MVP | implemented | [R-API-033](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTHZ-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented) |
| ADMAPI-024 | Operate on one resource section of a policy | MVP | implemented | [R-API-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-API-033](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTHZ-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented) |
| ADMAPI-025 | Older permission interface with resource sections | P2 | open | – |
| ADMAPI-026 | Oldest repository-only permission interface | P2 | open | – |
| ADMAPI-027 | Webhook management rights and webhook token scope | P1 | specified | [R-API-041](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md), [R-AUTHZ-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-OPS-039](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| ADMAPI-028 | OIDC provider configuration operations | MVP | implemented | [R-API-035](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-CI-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented) |
| ADMAPI-029 | Identity mapping operations | MVP | implemented | [R-API-035](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-CI-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented) |
| ADMAPI-030 | Project-scoped identity mappings | P1 | implemented | [R-API-035](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-CI-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented) |
| ADMAPI-031 | OIDC token exchange | MVP | implemented | [R-API-035](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-CI-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) (implemented) |
| ADMAPI-032 | SAML configuration operations | P2 | open | – |
| ADMAPI-033 | Directory (LDAP) connection operations | P2 | open | – |
| ADMAPI-034 | Directory group settings, search and import operations | P2 | open | – |
| ADMAPI-035 | SCIM 2.0 provisioning endpoint | P1 | specified | [R-API-046](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md), [R-AUTH-039](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| ADMAPI-036 | Trusted reverse-proxy login configuration | P2 | open | – |
| ADMAPI-037 | Crowd connector configuration | Later | open | – |
| ADMAPI-038 | Cloud IAM role binding operations | P2 | open | – |
| ADMAPI-039 | Create or refresh an access token | MVP | implemented | [R-API-032](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTH-027](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| ADMAPI-040 | Scope expressions accepted by token creation | MVP | implemented | [R-API-032](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTHZ-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-AUTH-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| ADMAPI-041 | Read operations open to non-administrators through system scopes | P1 | specified | [R-API-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTHZ-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-AUTH-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) |
| ADMAPI-042 | Token lifetime policy settings | MVP | implemented | [R-API-037](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTH-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| ADMAPI-043 | List tokens | MVP | implemented | [R-API-032](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTH-028](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| ADMAPI-044 | Get token details | MVP | implemented | [R-API-032](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTH-028](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| ADMAPI-045 | Revoke a token by ID | MVP | implemented | [R-API-032](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTH-029](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| ADMAPI-046 | Revoke a token by value | MVP | implemented | [R-API-032](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTH-029](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| ADMAPI-047 | Read and set the default token expiry | MVP | implemented | [R-API-037](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTH-040](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| ADMAPI-048 | Create a pairing token | Later | open | – |
| ADMAPI-049 | Legacy API key operations | Later | open | – |
| ADMAPI-050 | Account lockout policy and locked users | P1 | implemented | [R-API-037](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTH-038](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| ADMAPI-051 | Password expiration policy and bulk expiry | P2 | open | – |
| ADMAPI-052 | Encrypted client password | P2 | open | – |
| ADMAPI-053 | Activate and deactivate secret encryption | P2 | open | – |
| ADMAPI-054 | Password complexity policy | P2 | open | – |
| ADMAPI-055 | Basic-authentication switch | P1 | implemented | [R-API-037](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTH-033](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| ADMAPI-056 | Trust-root certificates of the token issuer | P2 | open | – |
| ADMAPI-057 | External secret-manager connections | P2 | open | – |
| ADMAPI-058 | Default package-signing key (older interface) | P2 | open | – |
| ADMAPI-059 | Signing key pairs | P2 | open | – |
| ADMAPI-060 | Key-pair assignment to repositories | P2 | open | – |
| ADMAPI-061 | Trusted public keys of other services | Later | open | – |
| ADMAPI-062 | Installed TLS certificates | P2 | open | – |
| ADMAPI-063 | Project operations | P1 | implemented | [R-API-047](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| ADMAPI-064 | Project user membership operations | P1 | implemented | [R-API-047](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| ADMAPI-065 | Project group membership operations | P1 | implemented | [R-API-047](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| ADMAPI-066 | Project role operations | P1 | open | – |
| ADMAPI-067 | Repository assignment and sharing operations | P1 | implemented | [R-API-047](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| ADMAPI-068 | Environment operations | P1 | open | – |
| ADMAPI-069 | Health probes | MVP | implemented | [R-API-038](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-OPS-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| ADMAPI-070 | Version and system information | MVP | implemented | [R-API-038](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-OPS-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented), [R-OPS-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| ADMAPI-071 | External base URL | MVP | implemented | [R-API-037](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-OPS-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| ADMAPI-072 | Read and replace the whole configuration document | P1 | specified | [R-API-044](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md), [R-OPS-032](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| ADMAPI-073 | Apply partial configuration changes from YAML | P1 | specified | [R-API-044](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md), [R-OPS-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| ADMAPI-074 | Verify an outbound connection | P2 | open | – |
| ADMAPI-075 | Reverse-proxy configuration generator | P2 | open | – |
| ADMAPI-076 | SHA-256 migration task | Later | open | – |
| ADMAPI-077 | Re-index paths in the package metadata service | P2 | open | – |
| ADMAPI-078 | Cluster lock diagnostics | P1 | implemented | [R-API-045](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-OPS-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| ADMAPI-079 | Upstream curation availability setting | Later | open | – |
| ADMAPI-080 | Temporary logger levels | P1 | implemented | [R-API-045](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-OPS-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| ADMAPI-081 | Support bundles | P1 | implemented | [R-API-045](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-OPS-027](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) (implemented) |
| ADMAPI-082 | Support bundles of the distribution service | Later | open | – |
| ADMAPI-083 | System and repository import and export | P2 | open | – |
| ADMAPI-084 | Identity configuration export and import | P1 | specified | [R-API-044](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md), [R-OPS-032](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| ADMAPI-085 | Package cleanup policy operations | P1 | implemented | [R-API-043](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| ADMAPI-086 | Build cleanup policy operations | P1 | implemented | [R-API-043](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| ADMAPI-087 | Release-set cleanup policy operations | Later | open | – |
| ADMAPI-088 | Cleanup run control, views and reports | P1 | implemented | [R-API-043](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented) |
| ADMAPI-089 | Package archive policy operations | Later | open | – |
| ADMAPI-090 | Older artifact-level archive operations | Later | open | – |
| ADMAPI-091 | Hook definition operations | Later | open | – |
| ADMAPI-092 | Hook event kinds | Later | open | – |
| ADMAPI-093 | Execute, test and rerun hooks | Later | open | – |
| ADMAPI-094 | Hook discovery metadata | Later | open | – |
| ADMAPI-095 | Hook service health probes | Later | open | – |
| ADMAPI-096 | Central instance registry | Later | open | – |
| ADMAPI-097 | Topology operations | Later | open | – |
| ADMAPI-098 | Entity synchronization monitoring | Later | open | – |
| ADMAPI-099 | Identity federation targets on one instance | Later | open | – |
| ADMAPI-100 | Central identity federation configuration | Later | open | – |
| ADMAPI-101 | Curation policy federation | Later | open | – |
| ADMAPI-102 | Central console system operations | Later | open | – |
| ADMAPI-103 | License installation and inspection | Out of scope | open | – |
| ADMAPI-104 | License pools in the central console | Out of scope | open | – |
| ADMAPI-105 | Network tunnel between a hosted and a self-hosted instance | Out of scope | open | – |
| ADMAPI-106 | Entitlement connector and offline registration | Out of scope | open | – |
| ADMAPI-107 | Hosted account portal operations | Out of scope | open | – |
| ADMAPI-108 | Hosted log collection | Out of scope | open | – |
| ADMAPI-109 | Application lifecycle service operations | Later | open | – |
| ADMAPI-110 | Policy, rule, template and evaluation operations | Later | open | – |
| ADMAPI-111 | Lifecycle stage operations | Later | open | – |
| ADMAPI-112 | Evidence operations | Later | open | – |
| ADMAPI-113 | Release set operations | Later | open | – |

</details>

## Package formats: matrix and cross-format behavior (FMT)

Catalog page: [formats/README.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/formats/README.md) · specified by priority: MVP 8 of 8 · P1 1 of 3 · P2 0 of 1 · Later 0 of 1 · Out of scope 0 of 1

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| FMT-001 | Format catalog and repository-class matrix | MVP | implemented | [R-ARCH-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-ARCH-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented) |
| FMT-002 | Several native clients per format | MVP | implemented | [R-ARCH-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-NPM-045](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| FMT-003 | Client version floors and validated client versions | MVP | implemented | [R-ARCH-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-NPM-045](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| FMT-004 | Format eligibility for federation | Later | open | – |
| FMT-005 | Container-only deployment profile | Out of scope | open | – |
| FMT-006 | Client setup instructions across formats | MVP | implemented | [R-ARCH-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-GENERIC-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) (implemented), [R-GENERIC-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) (implemented), [R-NPM-041](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| FMT-007 | Package view and file view | MVP | implemented | [R-ARCH-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented) |
| FMT-008 | Format property namespaces | MVP | implemented | [R-ARCH-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-NPM-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| FMT-009 | Format-aware deploy coordinates | P2 | open | – |
| FMT-010 | Default layout per format and layout mapping | P1 | open | – |
| FMT-011 | Automatic metadata calculation | MVP | implemented | [R-ARCH-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-ARCH-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-ARCH-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-NPM-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-NUGET-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| FMT-012 | Manual metadata recalculation | P1 | implemented | [R-ARCH-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) (implemented), [R-NPM-035](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-NUGET-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| FMT-013 | Client authentication styles and anonymous fallbacks | MVP | implemented | [R-AUTH-033](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| FMT-014 | Package settings screen | P1 | open | – |

## npm package format (PKG-NPM)

Catalog page: [formats/npm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/formats/npm.md) · specified by priority: MVP 37 of 37 · P1 15 of 15 · P2 2 of 8 · Later 0 of 1 · Out of scope 0 of 1

<details>
<summary>62 features: 54 specified, 8 open, 53 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| PKG-NPM-001 | npm repositories in all three repository classes | MVP | implemented | [R-NPM-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-002 | Registry URL of a repository | MVP | implemented | [R-NPM-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-003 | Scoped packages and encoded slashes | MVP | implemented | [R-AUTHZ-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-NPM-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-004 | Package name rules | MVP | implemented | [R-NPM-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-005 | Bearer token in client configuration | MVP | implemented | [R-NPM-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-AUTH-033](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| PKG-NPM-006 | Basic credentials in client configuration | MVP | implemented | [R-NPM-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-AUTH-033](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| PKG-NPM-007 | When clients send credentials | MVP | implemented | [R-AUTHZ-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-NPM-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-AUTH-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| PKG-NPM-008 | Browser (web) login | P1 | implemented | [R-NPM-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-AUTH-034](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| PKG-NPM-009 | Legacy username and password login | P1 | implemented | [R-NPM-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-AUTH-035](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| PKG-NPM-010 | Logout | P1 | implemented | [R-NPM-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-AUTH-035](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| PKG-NPM-011 | Identity and connectivity checks | MVP | implemented | [R-NPM-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-AUTH-033](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| PKG-NPM-012 | One-time-password challenge on writes | P2 | open | – |
| PKG-NPM-013 | Trusted publishing through CI OIDC token exchange | P1 | implemented | [R-NPM-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-014 | Client-side token and profile management | P2 | open | – |
| PKG-NPM-015 | Publish through the npm protocol | MVP | implemented | [R-AUTHZ-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-NPM-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-016 | Immutable versions | MVP | implemented | [R-NPM-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-017 | Deploy a package tarball through the UI or generic upload | P1 | implemented | [R-NPM-036](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-018 | Reject uploads whose path does not match the package | P1 | implemented | [R-NPM-036](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-019 | Unpublish | MVP | implemented | [R-AUTHZ-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-NPM-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-020 | Deprecate and undeprecate | P1 | implemented | [R-API-085](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-NPM-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-021 | Dist-tag management | MVP | implemented | [R-AUTHZ-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-NPM-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-022 | Maintainer list changes | P2 | open | – |
| PKG-NPM-023 | Staged publishing | Later | open | – |
| PKG-NPM-024 | Provenance bundles and attestation links | P2 | implemented | [R-SIG-028](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) (implemented) |
| PKG-NPM-025 | Full package document | MVP | implemented | [R-NPM-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-026 | Abbreviated package document | MVP | implemented | [R-NPM-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-027 | Publish times for client-side release-age policies | MVP | implemented | [R-NPM-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-028 | Single-version document | P1 | implemented | [R-NPM-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-062 | Tarball download | MVP | implemented | [R-NPM-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-NPM-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-029 | Metadata calculation for local repositories | MVP | implemented | [R-NPM-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-030 | Recalculate npm metadata | P1 | implemented | [R-NPM-035](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-031 | Selection of the `latest` dist-tag | MVP | implemented | [R-NPM-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-NPM-031](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-032 | Conditional requests and cache headers | MVP | implemented | [R-NPM-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-033 | Stored package properties | MVP | implemented | [R-NPM-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-034 | Storage layout | MVP | implemented | [R-NPM-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-NPM-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-035 | Strict layout enforcement per local repository | P2 | open | – |
| PKG-NPM-036 | Strict-layout conversion of existing repositories | P2 | open | – |
| PKG-NPM-037 | Registry signatures for `npm audit signatures` | P2 | implemented | [R-SIG-050](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) (implemented) |
| PKG-NPM-038 | Proxying an upstream npm registry | MVP | implemented | [R-AUTHZ-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-NPM-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-NPM-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-NPM-027](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-039 | Remote metadata freshness and invalidation | MVP | implemented | [R-NPM-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-040 | Credentials for a private upstream registry | P1 | implemented | [R-NPM-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-041 | FHIR package registry as upstream | P2 | open | – |
| PKG-NPM-042 | Merged package documents | MVP | implemented | [R-AUTHZ-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-NPM-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-NPM-033](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-043 | Dist-tag resolution across members | MVP | implemented | [R-NPM-031](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-044 | Virtual metadata cache period | MVP | specified | [R-NPM-032](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) |
| PKG-NPM-045 | Publishing through a virtual repository | MVP | implemented | [R-AUTHZ-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-NPM-029](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-046 | External dependency rewrite | P1 | implemented | [R-NPM-034](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-047 | Permissions covering metadata as well as tarballs | MVP | implemented | [R-AUTHZ-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-NPM-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-048 | `npm search` | P1 | implemented | [R-NPM-037](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-049 | `npm audit` forwarding | P1 | implemented | [R-NPM-038](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-VULN-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented) |
| PKG-NPM-050 | npm client configuration | MVP | implemented | [R-NPM-041](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-051 | pnpm | MVP | implemented | [R-NPM-040](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-052 | Yarn Classic (1.x) | MVP | implemented | [R-NPM-040](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-053 | Yarn Modern (2 and later) | MVP | implemented | [R-NPM-042](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-054 | Client setup instructions in the UI | MVP | implemented | [R-NPM-041](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-055 | Build metadata through a companion CLI wrapper | P1 | implemented | [R-NPM-039](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-056 | Read endpoints | MVP | implemented | [R-NPM-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-057 | Write endpoints | MVP | implemented | [R-NPM-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-NPM-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-058 | Authentication endpoints | MVP | implemented | [R-NPM-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-NPM-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-NPM-043](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-059 | Security audit endpoints | P1 | implemented | [R-NPM-038](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-VULN-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented) |
| PKG-NPM-060 | Headers and error bodies | MVP | implemented | [R-NPM-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented), [R-NPM-043](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) (implemented) |
| PKG-NPM-061 | Public-registry-only endpoints | Out of scope | open | – |

</details>

## NuGet (PKG-NUGET)

Catalog page: [formats/nuget.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/formats/nuget.md) · specified by priority: MVP 35 of 35 · P1 7 of 7 · P2 3 of 12 · Later 0 of 2

<details>
<summary>56 features: 45 specified, 11 open, 45 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| PKG-NUGET-001 | NuGet repositories in all three classes | MVP | implemented | [R-NUGET-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-002 | Feed addresses per protocol | MVP | implemented | [R-NUGET-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-003 | NuGet v3 protocol | MVP | implemented | [R-NUGET-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-004 | NuGet v2 (OData) and v1 feed | P2 | implemented | [R-NUGET-040](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-NUGET-041](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-NUGET-042](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-NUGET-043](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-NUGET-044](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-NUGET-045](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-NUGET-047](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-005 | Package recognition and stored properties | MVP | implemented | [R-NUGET-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-006 | Automatic metadata calculation | MVP | implemented | [R-NUGET-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-007 | Recalculate NuGet metadata (reindex) | P1 | implemented | [R-NUGET-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-008 | Enforced layout (normalized repositories) | MVP | implemented | [R-NUGET-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-009 | Version normalization and duplicate detection | MVP | implemented | [R-NUGET-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-010 | Global normalization for new repositories | P2 | open | – |
| PKG-NUGET-011 | Normalization compatibility between repositories | MVP | implemented | [R-NUGET-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-012 | Custom layouts and folder paths | P2 | open | – |
| PKG-NUGET-013 | Normalization migration of existing repositories | P2 | open | – |
| PKG-NUGET-014 | SemVer 2.0.0 packages | MVP | implemented | [R-NUGET-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-015 | Maximum unique snapshots on NuGet repositories | P2 | open | – |
| PKG-NUGET-016 | Anonymous access and forced authentication | MVP | implemented | [R-AUTHZ-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-NUGET-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-AUTH-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented), [R-AUTH-037](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| PKG-NUGET-017 | Client credentials over HTTP Basic | MVP | implemented | [R-NUGET-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-AUTH-033](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| PKG-NUGET-018 | API key for push and delete | MVP | implemented | [R-NUGET-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-NUGET-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-AUTH-033](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented) |
| PKG-NUGET-019 | Permissions per NuGet operation | MVP | implemented | [R-AUTHZ-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-AUTHZ-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-NUGET-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-020 | Push through the NuGet protocol | MVP | implemented | [R-NUGET-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-021 | Deploy through the UI and generic upload | MVP | implemented | [R-NUGET-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-022 | Delete, unlist and relist | MVP | implemented | [R-AUTHZ-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-NUGET-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-023 | NuGet remote repository settings | MVP | implemented | [R-NUGET-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-024 | Proxying the public NuGet gallery | MVP | implemented | [R-NUGET-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-NUGET-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-NUGET-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-025 | Chained remote NuGet repository | P2 | open | – |
| PKG-NUGET-026 | NuGet virtual repository | MVP | implemented | [R-NUGET-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-NUGET-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-027 | Push through a virtual repository | MVP | implemented | [R-AUTHZ-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-NUGET-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-056 | Federated NuGet repositories | Later | open | – |
| PKG-NUGET-028 | Client search and version listing | MVP | implemented | [R-NUGET-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-NUGET-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-NUGET-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-029 | Symbol package upload | MVP | implemented | [R-NUGET-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-030 | Symbol server for debuggers | P1 | implemented | [R-NUGET-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-031 | Proxying an upstream symbol server | P1 | implemented | [R-NUGET-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-032 | Symbol resolution through virtual repositories | P1 | implemented | [R-NUGET-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-033 | nuget.exe (NuGet CLI) | MVP | implemented | [R-NUGET-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-034 | .NET CLI | MVP | implemented | [R-NUGET-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-035 | Visual Studio | MVP | implemented | [R-NUGET-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-036 | nuget.config elements the server relies on | MVP | implemented | [R-NUGET-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-037 | PowerShell package management | P2 | implemented | [R-NUGET-043](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-NUGET-045](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-NUGET-046](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-NUGET-048](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-NUGET-050](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-NUGET-052](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-038 | Chocolatey | P2 | implemented | [R-NUGET-043](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-NUGET-045](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-NUGET-046](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-NUGET-048](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-NUGET-049](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-NUGET-050](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-NUGET-052](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-039 | Companion client wrapping nuget and dotnet | P2 | open | – |
| PKG-NUGET-040 | Newest-compliant-version selection for NuGet clients | Later | open | – |
| PKG-NUGET-041 | Protocol conventions | MVP | implemented | [R-NUGET-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-042 | Package IDs and versions on the wire | MVP | implemented | [R-NUGET-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-NUGET-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-NUGET-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-043 | Service index | MVP | implemented | [R-NUGET-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-044 | Resource URL placement for authenticated feeds | MVP | implemented | [R-NUGET-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-045 | Package content (flat container) | MVP | implemented | [R-NUGET-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-046 | Package metadata (registrations) | MVP | implemented | [R-NUGET-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-047 | Search query service | MVP | implemented | [R-NUGET-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-048 | Search autocomplete service | P1 | implemented | [R-NUGET-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-049 | Push, delete and relist (package publish) | MVP | implemented | [R-NUGET-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-NUGET-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-050 | Symbol package publish | MVP | implemented | [R-NUGET-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |
| PKG-NUGET-051 | Vulnerability information | P1 | implemented | [R-NUGET-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented), [R-VULN-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-032](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented) |
| PKG-NUGET-052 | Repository signatures | P2 | open | – |
| PKG-NUGET-053 | Catalog | P2 | open | – |
| PKG-NUGET-054 | URI template resources | P2 | open | – |
| PKG-NUGET-055 | Embedded icon, license and README files | P1 | implemented | [R-NUGET-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) (implemented) |

</details>

## Docker image format (PKG-DOCKER)

Catalog page: [formats/docker.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/formats/docker.md) · specified by priority: P1 30 of 34 · P2 6 of 13 · Later 0 of 3 · Out of scope 0 of 2

<details>
<summary>52 features: 36 specified, 16 open, 36 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| PKG-DOCKER-001 | Docker registries in all three repository classes | P1 | implemented | [R-OCI-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-DOCKER-002 | Repository keys usable as registry names | P1 | implemented | [R-OCI-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-DOCKER-003 | Image-name visibility for readers | P1 | implemented | [R-OCI-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-DOCKER-004 | Registry API version per repository | P1 | implemented | [R-OCI-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-DOCKER-005 | How clients address a repository | P1 | implemented | [R-OCI-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-029](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-DOCKER-006 | Repository path method | P1 | implemented | [R-OCI-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-DOCKER-007 | Subdomain method | P2 | implemented | [R-EP-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/endpoints.md) (implemented) |
| PKG-DOCKER-008 | Port method | P2 | implemented | [R-OCI-029](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-DOCKER-009 | Reverse-proxy configuration for registry access | P2 | open | – |
| PKG-DOCKER-010 | Hosted-service address formats | Out of scope | open | – |
| PKG-DOCKER-011 | Login and stored client credentials | P1 | implemented | [R-OCI-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-DOCKER-012 | Authentication challenge on the registry API | P1 | implemented | [R-OCI-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-DOCKER-013 | Credential snippet operation | P2 | implemented | [R-OCI-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-DOCKER-014 | Docker client login through an OAuth session | P2 | open | – |
| PKG-DOCKER-015 | Image pull credentials for Kubernetes | P1 | implemented | [R-OCI-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-DOCKER-016 | Registry HTTP API v2 | P1 | implemented | [R-OCI-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-DOCKER-017 | Pulling images | P1 | implemented | [R-OCI-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-DOCKER-018 | Pushing image layers | P1 | implemented | [R-OCI-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-028](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-DOCKER-019 | Layer deduplication | P1 | implemented | [R-OCI-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-DOCKER-020 | Pushing manifests and tags | P1 | implemented | [R-OCI-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-DOCKER-021 | Blocking schema-1 manifests | P1 | implemented | [R-OCI-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-DOCKER-022 | Catalog and tag listing | P1 | implemented | [R-OCI-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-DOCKER-023 | Manifest lists and image indexes | P1 | implemented | [R-OCI-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-031](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-DOCKER-024 | Operating-system-qualified tag on platform-specific push | P2 | open | – |
| PKG-DOCKER-025 | Delete a multi-architecture tag | P1 | implemented | [R-OCI-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-DOCKER-026 | Tag syntax validation | P1 | implemented | [R-OCI-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-DOCKER-027 | Overwrite permission for existing tags | P1 | implemented | [R-OCI-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-DOCKER-028 | Maximum unique tags per image | P1 | open | – |
| PKG-DOCKER-029 | Retention of overwritten tag revisions | P1 | implemented | [R-OCI-058](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-DOCKER-030 | Download statistics shared across tags of one digest | P2 | open | – |
| PKG-DOCKER-031 | Deleting images and tags | P1 | implemented | [R-OCI-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-DOCKER-032 | Promote an image between repositories | P1 | implemented | [R-OCI-059](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-DOCKER-033 | Proxying Docker Hub and other registries | P1 | implemented | [R-OCI-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-DOCKER-034 | Docker Hub rate limits | P1 | implemented | [R-OCI-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-DOCKER-035 | Official-image namespace on Docker Hub | P1 | implemented | [R-OCI-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-DOCKER-036 | Foreign layers | P2 | implemented | [R-OCI-056](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-DOCKER-037 | Project scope for Google registries | P2 | open | – |
| PKG-DOCKER-038 | Chaining to another instance | P2 | implemented | [R-OCI-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-DOCKER-039 | Virtual Docker registry | P1 | implemented | [R-OCI-027](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-028](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-DOCKER-040 | Resolve tags by latest timestamp | P1 | open | – |
| PKG-DOCKER-052 | Upstream for a cloud registry's pass-through repository | P2 | implemented | [R-OCI-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-DOCKER-041 | Image tag details | P1 | implemented | [R-OCI-031](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-040](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-DOCKER-042 | Image labels as searchable properties | P1 | open | – |
| PKG-DOCKER-043 | Storage layout of images | P1 | implemented | [R-OCI-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-DOCKER-044 | Docker Content Trust | P2 | open | – |
| PKG-DOCKER-045 | Supported container clients | P1 | open | – |
| PKG-DOCKER-046 | Client setup instructions | P1 | implemented | [R-OCI-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-DOCKER-047 | Build metadata for images through a companion CLI | P2 | open | – |
| PKG-DOCKER-048 | Local image scanning through the companion CLI | Later | open | – |
| PKG-DOCKER-049 | Docker registry API v1 repositories | Later | open | – |
| PKG-DOCKER-050 | Migrate a v1 repository to v2 | Later | open | – |
| PKG-DOCKER-051 | Container-only deployment profile | Out of scope | open | – |

</details>

## OCI images and artifacts (PKG-OCI)

Catalog page: [formats/oci.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/formats/oci.md) · specified by priority: P1 14 of 15 · P2 4 of 4 · Later 1 of 1

<details>
<summary>20 features: 19 specified, 1 open, 19 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| PKG-OCI-001 | OCI repositories in all three repository classes | P1 | implemented | [R-OCI-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-OCI-002 | Local OCI repository settings | P1 | open | – |
| PKG-OCI-003 | Proxying OCI-compliant registries | P1 | implemented | [R-OCI-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-OCI-004 | Virtual OCI repositories | P1 | implemented | [R-OCI-027](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-OCI-005 | How OCI clients address a repository | P1 | implemented | [R-OCI-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-OCI-006 | Distribution specification endpoints | P1 | implemented | [R-OCI-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-OCI-007 | Manifest kinds and content negotiation | P1 | implemented | [R-OCI-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-OCI-008 | Non-image artifacts | P1 | implemented | [R-OCI-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-OCI-009 | Referrers API | P1 | implemented | [R-OCI-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-OCI-010 | Referrer storage and the referrers index | P1 | implemented | [R-OCI-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-OCI-011 | Referrers tag schema | P2 | implemented | [R-OCI-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-OCI-012 | Moving referrers with their subject | P2 | implemented | [R-OCI-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-059](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-OCI-013 | Podman | P1 | implemented | [R-OCI-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-OCI-014 | Docker Buildx | P1 | implemented | [R-OCI-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-053](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-OCI-015 | BuildKit and registry build caches | P2 | implemented | [R-OCI-053](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-OCI-016 | WebAssembly modules | P2 | implemented | [R-OCI-054](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-OCI-017 | ORAS | P1 | implemented | [R-OCI-050](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-OCI-018 | Helm charts in OCI repositories | P1 | implemented | [R-OCI-042](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented), [R-OCI-060](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-OCI-019 | Client setup instructions | P1 | implemented | [R-OCI-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) (implemented) |
| PKG-OCI-020 | Scanning limited to container images | Later | implemented | [R-MAL-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) (implemented), [R-VULN-033](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented), [R-VULN-059](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) (implemented) |

</details>

## Helm chart format (PKG-HELM)

Catalog page: [formats/helm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/formats/helm.md) · specified by priority: P1 13 of 18 · P2 3 of 6 · Later 1 of 1

<details>
<summary>25 features: 17 specified, 8 open, 17 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| PKG-HELM-001 | Two flavors of Helm repositories | P1 | implemented | [R-HELM-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/helm.md) (implemented) |
| PKG-HELM-002 | Supported Helm client versions | P1 | implemented | [R-HELM-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/helm.md) (implemented) |
| PKG-HELM-003 | Chart repository protocol | P1 | implemented | [R-HELM-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/helm.md) (implemented), [R-HELM-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/helm.md) (implemented) |
| PKG-HELM-004 | Deploying charts to an index-based repository | P1 | implemented | [R-HELM-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/helm.md) (implemented), [R-HELM-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/helm.md) (implemented) |
| PKG-HELM-005 | Automatic index calculation for local repositories | P1 | implemented | [R-HELM-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/helm.md) (implemented), [R-HELM-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/helm.md) (implemented), [R-HELM-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/helm.md) (implemented) |
| PKG-HELM-006 | Recalculate the chart index | P1 | implemented | [R-HELM-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/helm.md) (implemented) |
| PKG-HELM-007 | Partial re-indexing | P2 | implemented | [R-HELM-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/helm.md) (implemented) |
| PKG-HELM-008 | Relative chart URLs in the index | P1 | implemented | [R-HELM-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/helm.md) (implemented), [R-HELM-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/helm.md) (implemented) |
| PKG-HELM-009 | Prevent duplicate chart paths | P1 | implemented | [R-HELM-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/helm.md) (implemented), [R-HELM-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/helm.md) (implemented) |
| PKG-HELM-010 | Enforce chart name, version and SemVer | P1 | implemented | [R-HELM-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/helm.md) (implemented), [R-HELM-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/helm.md) (implemented), [R-HELM-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/helm.md) (implemented) |
| PKG-HELM-011 | Proxying an index-based chart repository | P1 | implemented | [R-HELM-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/helm.md) (implemented), [R-HELM-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/helm.md) (implemented), [R-HELM-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/helm.md) (implemented), [R-HELM-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/helm.md) (implemented) |
| PKG-HELM-012 | Charts base URL | P1 | implemented | [R-HELM-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/helm.md) (implemented) |
| PKG-HELM-013 | External dependency rewrite | P2 | open | – |
| PKG-HELM-014 | Merged index in virtual repositories | P1 | implemented | [R-HELM-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/helm.md) (implemented), [R-HELM-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/helm.md) (implemented) |
| PKG-HELM-015 | Member selection by namespace in virtual repositories | P2 | open | – |
| PKG-HELM-016 | Chart information views | P2 | implemented | [R-HELM-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/helm.md) (implemented) |
| PKG-HELM-017 | Helm-via-OCI repositories | P1 | open | – |
| PKG-HELM-018 | Pushing and pulling charts over OCI | P1 | open | – |
| PKG-HELM-019 | Helm-via-OCI repository settings | P1 | open | – |
| PKG-HELM-020 | Container access method applies to chart registries | P1 | open | – |
| PKG-HELM-021 | Generic content and list handling in Helm-via-OCI repositories | P2 | open | – |
| PKG-HELM-022 | Promoting charts stored as OCI | P1 | open | – |
| PKG-HELM-023 | Build metadata for charts through a companion CLI | P2 | implemented | [R-HELM-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/helm.md) (implemented) |
| PKG-HELM-024 | Client setup instructions | P1 | implemented | [R-HELM-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/helm.md) (implemented) |
| PKG-HELM-025 | Chart scanning | Later | implemented | [R-HELM-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/helm.md) (implemented) |

</details>

## Maven package format (PKG-MAVEN)

Catalog page: [formats/maven.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/formats/maven.md) · specified by priority: P1 23 of 23 · P2 5 of 15 · Later 0 of 1

<details>
<summary>39 features: 28 specified, 11 open, 28 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| PKG-MAVEN-001 | Maven repositories in all repository classes | P1 | implemented | [R-MVN-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented), [R-MVN-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented), [R-MVN-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented), [R-MVN-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented), [R-MVN-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented) |
| PKG-MAVEN-002 | Repository URL and Maven 2 path layout | P1 | implemented | [R-MVN-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented) |
| PKG-MAVEN-003 | Release and snapshot handling | P1 | implemented | [R-MVN-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented) |
| PKG-MAVEN-004 | Deploy through the Maven protocol | P1 | implemented | [R-MVN-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented) |
| PKG-MAVEN-005 | POM consistency check | P1 | implemented | [R-MVN-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented) |
| PKG-MAVEN-006 | Deployment checksum policy | P1 | implemented | [R-MVN-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented) |
| PKG-MAVEN-007 | Checksum files next to artifacts | P1 | implemented | [R-MVN-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented), [R-MVN-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented) |
| PKG-MAVEN-008 | Deploy dialog for Maven artifacts | P2 | implemented | [R-MVN-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented) |
| PKG-MAVEN-009 | Generate a POM for a stored JAR | P2 | open | – |
| PKG-MAVEN-010 | Snapshot naming behavior | P1 | implemented | [R-MVN-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented) |
| PKG-MAVEN-011 | Maximum unique snapshots | P1 | implemented | [R-MVN-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented), [R-MVN-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented) |
| PKG-MAVEN-012 | Overwrite rules for releases and snapshots | P1 | implemented | [R-MVN-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented) |
| PKG-MAVEN-013 | Newest snapshot and release by symbolic version | P2 | implemented | [R-MVN-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented), [R-MVN-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented) |
| PKG-MAVEN-014 | Metadata calculation for local repositories | P1 | implemented | [R-MVN-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented) |
| PKG-MAVEN-015 | Recalculate Maven metadata | P1 | implemented | [R-MVN-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented) |
| PKG-MAVEN-016 | Metadata kept consistent on deletion | P1 | implemented | [R-MVN-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented), [R-MVN-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented) |
| PKG-MAVEN-017 | Proxying a Maven upstream | P1 | implemented | [R-MVN-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented), [R-MVN-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented) |
| PKG-MAVEN-018 | Upstream checksum policy | P1 | implemented | [R-MVN-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented) |
| PKG-MAVEN-019 | Eager fetching of jars and sources | P2 | open | – |
| PKG-MAVEN-020 | Browsing upstream content that is not cached | P2 | open | – |
| PKG-MAVEN-021 | Upstreams that need cookies and cross-host credentials | P2 | open | – |
| PKG-MAVEN-022 | Aggregated resolution through a virtual repository | P1 | implemented | [R-MVN-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented) |
| PKG-MAVEN-023 | Repository references removed from served POMs | P1 | implemented | [R-MVN-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented) |
| PKG-MAVEN-024 | Cleanup of cached POMs in virtual repositories | P2 | implemented | [R-MVN-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented) |
| PKG-MAVEN-025 | Force authentication on virtual Maven repositories | P1 | implemented | [R-MVN-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented) |
| PKG-MAVEN-026 | JAR signing on download through a virtual repository | P2 | open | – |
| PKG-MAVEN-027 | Credentials in Maven client configuration | P1 | implemented | [R-MVN-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented) |
| PKG-MAVEN-028 | Existence check before authentication | P2 | implemented | [R-MVN-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented) |
| PKG-MAVEN-029 | Maven settings in the client setup instructions | P1 | implemented | [R-MVN-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented) |
| PKG-MAVEN-030 | Personalised settings files | P2 | open | – |
| PKG-MAVEN-031 | Maven index for IDE integrations | P2 | open | – |
| PKG-MAVEN-032 | Scheduled index calculation | P2 | open | – |
| PKG-MAVEN-033 | Calculate the Maven index on demand | P2 | open | – |
| PKG-MAVEN-034 | Wrapping Maven with the companion CLI | P2 | open | – |
| PKG-MAVEN-035 | Build-tool plugin for Maven | Later | open | – |
| PKG-MAVEN-036 | Repository paths and HTTP semantics | P1 | implemented | [R-MVN-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented) |
| PKG-MAVEN-037 | `maven-metadata.xml` documents | P1 | implemented | [R-MVN-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented) |
| PKG-MAVEN-038 | Snapshot file naming | P1 | implemented | [R-MVN-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented), [R-MVN-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented) |
| PKG-MAVEN-039 | Repository-root auxiliary files | P2 | implemented | [R-MVN-4900](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented) |

</details>

## PyPI package format (PKG-PYPI)

Catalog page: [formats/pypi.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/formats/pypi.md) · specified by priority: P1 23 of 23 · P2 4 of 6

<details>
<summary>29 features: 27 specified, 2 open, 27 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| PKG-PYPI-001 | PyPI repositories in all three repository classes | P1 | implemented | [R-PYPI-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented) |
| PKG-PYPI-002 | Base URL, index URL and upload URL | P1 | implemented | [R-PYPI-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented) |
| PKG-PYPI-003 | Names that differ only in dots and underscores | P1 | implemented | [R-PYPI-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented) |
| PKG-PYPI-004 | Reserved paths inside a repository | P1 | implemented | [R-PYPI-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented) |
| PKG-PYPI-005 | HTTP Basic credentials for Python clients | P1 | implemented | [R-PYPI-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented), [R-PYPI-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented) |
| PKG-PYPI-006 | Upload through the PyPI upload protocol | P1 | implemented | [R-PYPI-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented), [R-PYPI-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented) |
| PKG-PYPI-007 | Package properties from distribution metadata | P1 | implemented | [R-PYPI-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented), [R-PYPI-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented) |
| PKG-PYPI-008 | Deploy a distribution through the UI or generic upload | P1 | implemented | [R-PYPI-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented) |
| PKG-PYPI-009 | Enforce agreement between file name and metadata | P2 | implemented | [R-PYPI-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented) |
| PKG-PYPI-010 | Enforce standard distribution file names | P2 | implemented | [R-PYPI-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented) |
| PKG-PYPI-011 | Simple index in HTML | P1 | implemented | [R-PYPI-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented) |
| PKG-PYPI-012 | Simple index in JSON | P1 | implemented | [R-PYPI-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented) |
| PKG-PYPI-013 | Metadata calculation for local repositories | P1 | implemented | [R-PYPI-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented) |
| PKG-PYPI-014 | Recalculate PyPI metadata | P1 | implemented | [R-PYPI-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented) |
| PKG-PYPI-015 | Project metadata in JSON | P2 | open | – |
| PKG-PYPI-016 | PyPI details in the UI | P2 | implemented | [R-PYPI-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented) |
| PKG-PYPI-017 | Proxying an upstream Python index | P1 | implemented | [R-PYPI-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented), [R-PYPI-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented) |
| PKG-PYPI-018 | Custom index suffix and scoped upstream paths | P2 | implemented | [R-PYPI-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented) |
| PKG-PYPI-019 | Merged index across members | P1 | implemented | [R-PYPI-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented), [R-PYPI-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented) |
| PKG-PYPI-020 | `pip search` | P2 | open | – |
| PKG-PYPI-021 | Property and package search | P1 | implemented | [R-PYPI-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented) |
| PKG-PYPI-022 | pip | P1 | implemented | [R-PYPI-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented) |
| PKG-PYPI-023 | Poetry | P1 | implemented | [R-PYPI-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented) |
| PKG-PYPI-024 | Twine and setuptools | P1 | implemented | [R-PYPI-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented) |
| PKG-PYPI-025 | uv | P1 | implemented | [R-PYPI-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented) |
| PKG-PYPI-026 | Client setup instructions in the UI | P1 | implemented | [R-PYPI-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented) |
| PKG-PYPI-027 | Build metadata through a companion CLI wrapper | P1 | implemented | [R-PYPI-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented) |
| PKG-PYPI-028 | Simple repository API | P1 | implemented | [R-PYPI-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented), [R-PYPI-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented), [R-PYPI-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented) |
| PKG-PYPI-029 | Upload API | P1 | implemented | [R-PYPI-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented) |

</details>

## Go modules format (PKG-GO)

Catalog page: [formats/go.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/formats/go.md) · specified by priority: P1 9 of 13 · P2 1 of 3

<details>
<summary>16 features: 10 specified, 6 open, 10 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| PKG-GO-001 | Go repositories in all three repository classes | P1 | implemented | [R-GO-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/go.md) (implemented), [R-GO-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/go.md) (implemented) |
| PKG-GO-002 | Module proxy endpoint of a repository | P1 | implemented | [R-GO-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/go.md) (implemented), [R-GO-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/go.md) (implemented), [R-GO-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/go.md) (implemented), [R-GO-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/go.md) (implemented), [R-GO-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/go.md) (implemented) |
| PKG-GO-003 | Resolution only through local and virtual repositories | P1 | implemented | [R-GO-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/go.md) (implemented) |
| PKG-GO-004 | Native `go` client configuration | P1 | implemented | [R-GO-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/go.md) (implemented), [R-GO-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/go.md) (implemented) |
| PKG-GO-005 | Companion client integration for Go | P2 | implemented | [R-GO-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/go.md) (implemented) |
| PKG-GO-006 | Publish a module version | P1 | implemented | [R-GO-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/go.md) (implemented), [R-GO-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/go.md) (implemented), [R-GO-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/go.md) (implemented), [R-GO-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/go.md) (implemented) |
| PKG-GO-007 | Go remote repository and upstream kind | P1 | implemented | [R-GO-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/go.md) (implemented), [R-GO-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/go.md) (implemented), [R-GO-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/go.md) (implemented), [R-GO-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/go.md) (implemented) |
| PKG-GO-008 | Module-mirror remote | P1 | implemented | [R-GO-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/go.md) (implemented), [R-GO-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/go.md) (implemented) |
| PKG-GO-009 | VCS-backed remote for private modules | P1 | open | – |
| PKG-GO-010 | GitHub and GitHub Enterprise upstreams | P2 | open | – |
| PKG-GO-011 | GitLab upstream | P1 | open | – |
| PKG-GO-012 | GitLab subgroup resolution | P1 | open | – |
| PKG-GO-013 | Bitbucket Cloud and Bitbucket Server upstreams | P2 | open | – |
| PKG-GO-014 | Checksum database proxy | P1 | implemented | [R-GO-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/go.md) (implemented), [R-GO-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/go.md) (implemented) |
| PKG-GO-015 | Following `go-import` meta tags | P1 | open | – |
| PKG-GO-016 | Routing module paths to members of a virtual repository | P1 | implemented | [R-GO-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/go.md) (implemented), [R-GO-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/go.md) (implemented), [R-GO-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/go.md) (implemented) |

</details>

## Generic format (PKG-GENERIC)

Catalog page: [formats/generic.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/formats/generic.md) · specified by priority: P1 8 of 8 · P2 3 of 3

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| PKG-GENERIC-001 | Generic repositories in all three repository classes | P1 | implemented | [R-GENERIC-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) (implemented), [R-GENERIC-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) (implemented), [R-GENERIC-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) (implemented), [R-GENERIC-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) (implemented), [R-GENERIC-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) (implemented), [R-GENERIC-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) (implemented), [R-GENERIC-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) (implemented) |
| PKG-GENERIC-002 | Non-conformant content belongs in a generic repository | P1 | implemented | [R-GENERIC-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) (implemented) |
| PKG-GENERIC-003 | Free-form paths and the repository layout reference | P1 | implemented | [R-GENERIC-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) (implemented) |
| PKG-GENERIC-004 | Deploy any file | P1 | implemented | [R-GENERIC-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) (implemented), [R-GENERIC-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) (implemented) |
| PKG-GENERIC-005 | Download any file | P1 | implemented | [R-GENERIC-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) (implemented), [R-GENERIC-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) (implemented), [R-GENERIC-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) (implemented) |
| PKG-GENERIC-006 | Generic remote repository for any HTTP source | P1 | implemented | [R-GENERIC-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) (implemented), [R-GENERIC-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) (implemented), [R-GENERIC-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) (implemented), [R-GENERIC-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) (implemented), [R-GENERIC-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) (implemented), [R-GENERIC-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) (implemented), [R-GENERIC-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) (implemented), [R-GENERIC-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) (implemented), [R-GENERIC-031](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) (implemented) |
| PKG-GENERIC-007 | SHA-256 lookup for uncached items | P2 | implemented | [R-GENERIC-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) (implemented) |
| PKG-GENERIC-008 | Generic virtual repository | P1 | implemented | [R-GENERIC-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) (implemented), [R-GENERIC-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) (implemented), [R-GENERIC-027](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) (implemented), [R-GENERIC-028](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) (implemented), [R-GENERIC-029](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) (implemented), [R-GENERIC-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) (implemented), [R-GENERIC-031](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) (implemented) |
| PKG-GENERIC-009 | HTTP build cache on a generic repository | P2 | specified | [R-GENERIC-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) |
| PKG-GENERIC-010 | Bulk file operations on generic content | P2 | specified | [R-GENERIC-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) |
| PKG-GENERIC-011 | Generic repository as cross-format copy and move target | P1 | implemented | [R-GENERIC-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) (implemented) |

## Ansible collection format (PKG-ANSIBLE)

Catalog page: [formats/ansible.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/formats/ansible.md) · specified by priority: P1 13 of 13

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| PKG-ANSIBLE-001 | Ansible repositories in all three repository classes | P1 | implemented | [R-ANS-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) (implemented) |
| PKG-ANSIBLE-002 | Galaxy v3 API per repository | P1 | implemented | [R-ANS-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) (implemented), [R-ANS-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) (implemented), [R-ANS-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) (implemented), [R-ANS-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) (implemented) |
| PKG-ANSIBLE-003 | Publish collections with ansible-galaxy | P1 | implemented | [R-ANS-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) (implemented), [R-ANS-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) (implemented), [R-ANS-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) (implemented), [R-ANS-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) (implemented) |
| PKG-ANSIBLE-004 | Deploy collection archives through the UI or plain HTTP | P1 | implemented | [R-ANS-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) (implemented), [R-ANS-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) (implemented), [R-ANS-061](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) (implemented) |
| PKG-ANSIBLE-005 | Install collections | P1 | implemented | [R-ANS-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) (implemented), [R-ANS-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) (implemented) |
| PKG-ANSIBLE-006 | Collection metadata calculation and recalculation | P1 | implemented | [R-ANS-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) (implemented), [R-ANS-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) (implemented), [R-ANS-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) (implemented), [R-ANS-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) (implemented) |
| PKG-ANSIBLE-007 | Install legacy roles through remote repositories | P1 | implemented | [R-ANS-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) (implemented), [R-ANS-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) (implemented), [R-ANS-056](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) (implemented) |
| PKG-ANSIBLE-008 | No browsing of uncached remote content | P1 | implemented | [R-ANS-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) (implemented) |
| PKG-ANSIBLE-009 | Remote repositories for Ansible Galaxy | P1 | implemented | [R-ANS-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) (implemented), [R-ANS-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) (implemented), [R-ANS-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) (implemented), [R-ANS-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) (implemented) |
| PKG-ANSIBLE-010 | Proxy Red Hat Ansible Automation Hub | P1 | implemented | [R-ANS-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) (implemented) |
| PKG-ANSIBLE-011 | Virtual Ansible repositories | P1 | implemented | [R-ANS-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) (implemented), [R-ANS-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) (implemented) |
| PKG-ANSIBLE-012 | ansible.cfg configuration for collections | P1 | implemented | [R-ANS-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) (implemented), [R-ANS-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) (implemented) |
| PKG-ANSIBLE-013 | Credentials for role installation | P1 | implemented | [R-ANS-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) (implemented), [R-ANS-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) (implemented) |

## Alpine Linux package format (PKG-APK)

Catalog page: [formats/alpine.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/formats/alpine.md) · specified by priority: P2 12 of 14

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| PKG-APK-001 | Alpine repositories in all three repository classes | P2 | implemented | [R-APK-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/alpine.md) (implemented), [R-APK-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/alpine.md) (implemented), [R-APK-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/alpine.md) (implemented), [R-APK-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/alpine.md) (implemented) |
| PKG-APK-002 | Branch, repository and architecture structure | P2 | implemented | [R-APK-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/alpine.md) (implemented) |
| PKG-APK-003 | Automatic index calculation for local repositories | P2 | implemented | [R-APK-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/alpine.md) (implemented), [R-APK-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/alpine.md) (implemented), [R-APK-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/alpine.md) (implemented) |
| PKG-APK-004 | Recalculate Alpine index | P2 | implemented | [R-APK-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/alpine.md) (implemented) |
| PKG-APK-005 | Package metadata as searchable properties | P2 | implemented | [R-APK-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/alpine.md) (implemented), [R-APK-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/alpine.md) (implemented) |
| PKG-APK-006 | Index signing with an RSA key pair | P2 | implemented | [R-APK-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/alpine.md) (implemented), [R-APK-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/alpine.md) (implemented) |
| PKG-APK-007 | Index re-signing in virtual repositories | P2 | implemented | [R-APK-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/alpine.md) (implemented), [R-APK-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/alpine.md) (implemented) |
| PKG-APK-008 | RSA key pairs in the key store | P2 | implemented | [R-APK-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/alpine.md) (implemented) |
| PKG-APK-009 | Public key for clients | P2 | implemented | [R-APK-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/alpine.md) (implemented) |
| PKG-APK-010 | Unsigned operation with untrusted mode | P2 | open | – |
| PKG-APK-011 | Remote Alpine repositories | P2 | implemented | [R-APK-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/alpine.md) (implemented), [R-APK-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/alpine.md) (implemented), [R-APK-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/alpine.md) (implemented) |
| PKG-APK-012 | Deploy Alpine packages | P2 | implemented | [R-APK-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/alpine.md) (implemented), [R-APK-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/alpine.md) (implemented) |
| PKG-APK-013 | apk client configuration | P2 | implemented | [R-APK-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/alpine.md) (implemented) |
| PKG-APK-014 | Companion CLI integration for apk | P2 | open | – |

## Bazel modules package format (PKG-BAZEL)

Catalog page: [formats/bazel.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/formats/bazel.md) · specified by priority: P1 0 of 1 · P2 0 of 11

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| PKG-BAZEL-001 | Bazel module repositories | P2 | open | – |
| PKG-BAZEL-002 | Registry URL | P2 | open | – |
| PKG-BAZEL-003 | Index registry layout | P2 | open | – |
| PKG-BAZEL-004 | Source description and source archives | P2 | open | – |
| PKG-BAZEL-005 | Client authentication through netrc | P2 | open | – |
| PKG-BAZEL-006 | Registry configuration | P2 | open | – |
| PKG-BAZEL-007 | Publish a module version | P2 | open | – |
| PKG-BAZEL-008 | Proxying the Bazel Central Registry | P2 | open | – |
| PKG-BAZEL-009 | Virtual Bazel module repositories | P2 | open | – |
| PKG-BAZEL-010 | Generic repository as Bazel HTTP remote cache | P2 | open | – |
| PKG-BAZEL-011 | Maven repositories for Bazel JVM dependencies | P1 | open | – |
| PKG-BAZEL-012 | Limitations | P2 | open | – |

## Bower package format (PKG-BOWER)

Catalog page: [formats/bower.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/formats/bower.md) · specified by priority: P2 0 of 13 · Later 0 of 1

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| PKG-BOWER-001 | Bower repositories in all three repository classes | P2 | open | – |
| PKG-BOWER-002 | Registry URL of a repository | P2 | open | – |
| PKG-BOWER-003 | Package lookup | P2 | open | – |
| PKG-BOWER-004 | Package list and search | P2 | open | – |
| PKG-BOWER-005 | Register and unregister packages | P2 | open | – |
| PKG-BOWER-006 | Resolver plugin and client configuration | P2 | open | – |
| PKG-BOWER-007 | Shorthand resolver for GitHub dependencies | P2 | open | – |
| PKG-BOWER-008 | Clients below Bower 1.5 | Later | open | – |
| PKG-BOWER-009 | Deploy packages | P2 | open | – |
| PKG-BOWER-010 | Recalculate the Bower index | P2 | open | – |
| PKG-BOWER-011 | Remote Bower repository settings | P2 | open | – |
| PKG-BOWER-012 | Registering private Git repositories | P2 | open | – |
| PKG-BOWER-013 | Virtual Bower repositories | P2 | open | – |
| PKG-BOWER-014 | External dependency rewrite | P2 | open | – |

## Cargo (Rust crates) format (PKG-CARGO)

Catalog page: [formats/cargo.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/formats/cargo.md) · specified by priority: P2 12 of 13 · Later 0 of 1

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| PKG-CARGO-001 | Cargo repositories: local and remote only | P2 | implemented | [R-CARGO-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cargo.md) (implemented), [R-CARGO-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cargo.md) (implemented), [R-CARGO-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cargo.md) (implemented) |
| PKG-CARGO-002 | Sparse registry index of a repository | P2 | implemented | [R-CARGO-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cargo.md) (implemented), [R-CARGO-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cargo.md) (implemented), [R-CARGO-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cargo.md) (implemented), [R-CARGO-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cargo.md) (implemented), [R-CARGO-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cargo.md) (implemented) |
| PKG-CARGO-003 | Sparse index setting and the retired Git index | P2 | implemented | [R-CARGO-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cargo.md) (implemented) |
| PKG-CARGO-004 | Cargo client configuration | P2 | implemented | [R-CARGO-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cargo.md) (implemented), [R-CARGO-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cargo.md) (implemented), [R-CARGO-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cargo.md) (implemented) |
| PKG-CARGO-005 | Anonymous download and search for older clients | P2 | implemented | [R-CARGO-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cargo.md) (implemented), [R-CARGO-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cargo.md) (implemented) |
| PKG-CARGO-006 | Publish through the Cargo web API | P2 | implemented | [R-CARGO-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cargo.md) (implemented), [R-CARGO-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cargo.md) (implemented), [R-CARGO-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cargo.md) (implemented), [R-CARGO-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cargo.md) (implemented) |
| PKG-CARGO-007 | Deploy a crate file by path | P2 | open | – |
| PKG-CARGO-008 | Yank and unyank | P2 | implemented | [R-CARGO-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cargo.md) (implemented), [R-CARGO-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cargo.md) (implemented) |
| PKG-CARGO-009 | Cargo web API surface | P2 | specified | [R-CARGO-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cargo.md), [R-CARGO-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cargo.md) (implemented) |
| PKG-CARGO-010 | Remote repository for crates.io | P2 | implemented | [R-CARGO-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cargo.md) (implemented), [R-CARGO-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cargo.md) (implemented), [R-CARGO-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cargo.md) (implemented), [R-CARGO-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cargo.md) (implemented) |
| PKG-CARGO-011 | Chained Cargo remote | P2 | implemented | [R-CARGO-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cargo.md) (implemented), [R-CARGO-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cargo.md) (implemented) |
| PKG-CARGO-012 | Recalculate the Cargo index | P2 | implemented | [R-CARGO-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cargo.md) (implemented) |
| PKG-CARGO-013 | Source replacement across federated members | Later | open | – |
| PKG-CARGO-014 | Companion client setup and build metadata for Cargo | P2 | implemented | [R-CARGO-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cargo.md) (implemented) |

## Chef cookbook format (PKG-CHEF)

Catalog page: [formats/chef.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/formats/chef.md) · specified by priority: P2 0 of 10

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| PKG-CHEF-001 | Chef repositories in all three repository classes | P2 | open | – |
| PKG-CHEF-002 | Supermarket endpoint per repository | P2 | open | – |
| PKG-CHEF-003 | Cookbook metadata calculation | P2 | open | – |
| PKG-CHEF-004 | Remote Chef repositories | P2 | open | – |
| PKG-CHEF-005 | Virtual Chef repositories | P2 | open | – |
| PKG-CHEF-006 | Publish cookbooks | P2 | open | – |
| PKG-CHEF-007 | Install, download and inspect cookbooks | P2 | open | – |
| PKG-CHEF-008 | Unshare a cookbook version | P2 | open | – |
| PKG-CHEF-009 | Knife configuration and authentication | P2 | open | – |
| PKG-CHEF-010 | Berkshelf configuration | P2 | open | – |

## CocoaPods package format (PKG-PODS)

Catalog page: [formats/cocoapods.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/formats/cocoapods.md) · specified by priority: P2 0 of 14 · Later 0 of 1

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| PKG-PODS-001 | CocoaPods repositories in all three repository classes | P2 | open | – |
| PKG-PODS-002 | Specs-source URL of a repository | P2 | open | – |
| PKG-PODS-003 | CDN specs index | P2 | open | – |
| PKG-PODS-004 | Pod archives and served podspecs | P2 | open | – |
| PKG-PODS-005 | Client setup with a CDN source | P2 | open | – |
| PKG-PODS-006 | Authentication and anonymous access | P2 | open | – |
| PKG-PODS-007 | Legacy Git-based specs index with a client plugin | Later | open | – |
| PKG-PODS-008 | Deploy pods | P2 | open | – |
| PKG-PODS-009 | Recalculate the CocoaPods index | P2 | open | – |
| PKG-PODS-010 | CDN readiness check | P2 | open | – |
| PKG-PODS-011 | URL base for generated URLs | P2 | open | – |
| PKG-PODS-012 | Remote CocoaPods repository settings | P2 | open | – |
| PKG-PODS-013 | Source archives from Git providers | P2 | open | – |
| PKG-PODS-014 | Virtual CocoaPods repositories | P2 | open | – |
| PKG-PODS-015 | Unsupported commands and content | P2 | open | – |

## PHP Composer format (PKG-COMPOSER)

Catalog page: [formats/composer.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/formats/composer.md) · specified by priority: P2 11 of 11

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| PKG-COMPOSER-001 | Composer repositories in all three repository classes | P2 | implemented | [R-COMPOSER-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/composer.md) (implemented), [R-COMPOSER-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/composer.md) (implemented) |
| PKG-COMPOSER-002 | Composer protocol endpoint of a repository | P2 | implemented | [R-COMPOSER-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/composer.md) (implemented), [R-COMPOSER-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/composer.md) (implemented), [R-COMPOSER-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/composer.md) (implemented), [R-COMPOSER-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/composer.md) (implemented), [R-COMPOSER-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/composer.md) (implemented), [R-COMPOSER-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/composer.md) (implemented) |
| PKG-COMPOSER-003 | Composer client configuration | P2 | implemented | [R-COMPOSER-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/composer.md) (implemented), [R-COMPOSER-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/composer.md) (implemented) |
| PKG-COMPOSER-004 | Install packages | P2 | implemented | [R-COMPOSER-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/composer.md) (implemented), [R-COMPOSER-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/composer.md) (implemented) |
| PKG-COMPOSER-005 | Deploy a package archive | P2 | implemented | [R-COMPOSER-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/composer.md) (implemented), [R-COMPOSER-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/composer.md) (implemented), [R-COMPOSER-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/composer.md) (implemented) |
| PKG-COMPOSER-006 | Metadata calculation for local repositories | P2 | implemented | [R-COMPOSER-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/composer.md) (implemented), [R-COMPOSER-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/composer.md) (implemented), [R-COMPOSER-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/composer.md) (implemented) |
| PKG-COMPOSER-007 | Remote Composer repository: metadata and download addresses | P2 | implemented | [R-COMPOSER-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/composer.md) (implemented), [R-COMPOSER-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/composer.md) (implemented), [R-COMPOSER-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/composer.md) (implemented), [R-COMPOSER-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/composer.md) (implemented), [R-COMPOSER-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/composer.md) (implemented), [R-COMPOSER-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/composer.md) (implemented) |
| PKG-COMPOSER-008 | Download providers and custom download URL template | P2 | implemented | [R-COMPOSER-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/composer.md) (implemented) |
| PKG-COMPOSER-009 | Drupal upstreams | P2 | implemented | [R-COMPOSER-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/composer.md) (implemented), [R-COMPOSER-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/composer.md) (implemented) |
| PKG-COMPOSER-010 | Virtual Composer repositories | P2 | implemented | [R-COMPOSER-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/composer.md) (implemented), [R-COMPOSER-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/composer.md) (implemented) |
| PKG-COMPOSER-011 | Source installs under upstream curation | P2 | implemented | [R-COMPOSER-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/composer.md) (implemented) |

## Conan (C/C++) format (PKG-CONAN)

Catalog page: [formats/conan.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/formats/conan.md) · specified by priority: P2 11 of 13 · Later 0 of 1

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| PKG-CONAN-001 | Conan repositories in all three repository classes | P2 | implemented | [R-CONAN-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conan.md) (implemented), [R-CONAN-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conan.md) (implemented) |
| PKG-CONAN-002 | Conan server protocol of a repository | P2 | specified | [R-CONAN-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conan.md) (implemented), [R-CONAN-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conan.md) (implemented), [R-CONAN-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conan.md) (implemented), [R-CONAN-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conan.md), [R-CONAN-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conan.md) (implemented), [R-CONAN-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conan.md) (implemented) |
| PKG-CONAN-003 | Conan 2 client configuration and login | P2 | implemented | [R-CONAN-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conan.md) (implemented), [R-CONAN-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conan.md) (implemented) |
| PKG-CONAN-004 | Conan 1 legacy client | P2 | open | – |
| PKG-CONAN-005 | Anonymous access and forced authentication | P2 | implemented | [R-CONAN-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conan.md) (implemented), [R-CONAN-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conan.md) (implemented) |
| PKG-CONAN-006 | Upload recipes and binary packages | P2 | implemented | [R-CONAN-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conan.md) (implemented), [R-CONAN-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conan.md) (implemented), [R-CONAN-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conan.md) (implemented) |
| PKG-CONAN-007 | Install packages | P2 | implemented | [R-CONAN-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conan.md) (implemented), [R-CONAN-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conan.md) (implemented), [R-CONAN-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conan.md) (implemented), [R-CONAN-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conan.md) (implemented) |
| PKG-CONAN-008 | Revisions and storage layout | P2 | implemented | [R-CONAN-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conan.md) (implemented), [R-CONAN-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conan.md) (implemented), [R-CONAN-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conan.md) (implemented), [R-CONAN-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conan.md) (implemented), [R-CONAN-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conan.md) (implemented) |
| PKG-CONAN-009 | Migration of revisionless packages | P2 | open | – |
| PKG-CONAN-010 | Recalculate Conan metadata | P2 | implemented | [R-CONAN-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conan.md) (implemented) |
| PKG-CONAN-011 | Remote Conan repositories | P2 | implemented | [R-CONAN-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conan.md) (implemented), [R-CONAN-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conan.md) (implemented), [R-CONAN-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conan.md) (implemented), [R-CONAN-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conan.md) (implemented) |
| PKG-CONAN-012 | Virtual Conan repositories | P2 | implemented | [R-CONAN-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conan.md) (implemented), [R-CONAN-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conan.md) (implemented) |
| PKG-CONAN-013 | Scanning Conan packages and C/C++ builds | Later | open | – |
| PKG-CONAN-014 | Companion client for Conan | P2 | implemented | [R-CONAN-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conan.md) (implemented) |

## Conda package format (PKG-CONDA)

Catalog page: [formats/conda.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/formats/conda.md) · specified by priority: P2 15 of 15

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| PKG-CONDA-001 | Conda repositories in all three repository classes | P2 | implemented | [R-CONDA-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) (implemented) |
| PKG-CONDA-002 | Channel URL, platform subdirectories and sub-channels | P2 | implemented | [R-CONDA-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) (implemented) |
| PKG-CONDA-003 | Client authentication | P2 | implemented | [R-CONDA-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) (implemented) |
| PKG-CONDA-004 | Deploy a package to its subdirectory path | P2 | implemented | [R-CONDA-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) (implemented), [R-CONDA-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) (implemented), [R-CONDA-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) (implemented), [R-CONDA-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) (implemented), [R-CONDA-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) (implemented), [R-CONDA-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) (implemented) |
| PKG-CONDA-005 | Automatic index calculation | P2 | implemented | [R-CONDA-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) (implemented) |
| PKG-CONDA-006 | Recalculate conda metadata | P2 | implemented | [R-CONDA-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) (implemented), [R-CONDA-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) (implemented) |
| PKG-CONDA-007 | Index calculation worker pool | P2 | implemented | [R-CONDA-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) (implemented), [R-CONDA-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) (implemented) |
| PKG-CONDA-008 | Channel index documents | P2 | implemented | [R-CONDA-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) (implemented), [R-CONDA-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) (implemented) |
| PKG-CONDA-009 | Sharded channel index (CEP 16) | P2 | implemented | [R-CONDA-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) (implemented), [R-CONDA-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) (implemented) |
| PKG-CONDA-010 | Package information and metadata search | P2 | implemented | [R-CONDA-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) (implemented), [R-CONDA-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) (implemented), [R-CONDA-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) (implemented) |
| PKG-CONDA-011 | Proxying an upstream channel | P2 | implemented | [R-CONDA-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) (implemented), [R-CONDA-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) (implemented), [R-CONDA-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) (implemented), [R-CONDA-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) (implemented), [R-CONDA-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) (implemented) |
| PKG-CONDA-012 | Aggregated channel index | P2 | implemented | [R-CONDA-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) (implemented), [R-CONDA-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) (implemented), [R-CONDA-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) (implemented) |
| PKG-CONDA-013 | conda client configuration | P2 | implemented | [R-CONDA-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) (implemented) |
| PKG-CONDA-014 | Client setup instructions in the UI | P2 | implemented | [R-CONDA-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) (implemented), [R-CONDA-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) (implemented) |
| PKG-CONDA-015 | Channel endpoints | P2 | implemented | [R-CONDA-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) (implemented), [R-CONDA-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) (implemented), [R-CONDA-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) (implemented) |

## CRAN package format (PKG-CRAN)

Catalog page: [formats/cran.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/formats/cran.md) · specified by priority: P2 15 of 16

<details>
<summary>16 features: 15 specified, 1 open, 13 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| PKG-CRAN-001 | CRAN repositories in all three repository classes | P2 | implemented | [R-CRAN-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md) (implemented), [R-CRAN-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md) (implemented) |
| PKG-CRAN-002 | Repository URL and directory layout | P2 | implemented | [R-CRAN-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md) (implemented), [R-CRAN-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md) (implemented) |
| PKG-CRAN-003 | Client authentication | P2 | implemented | [R-CRAN-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md) (implemented) |
| PKG-CRAN-004 | Deploy a source package | P2 | specified | [R-CRAN-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md) (implemented), [R-CRAN-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md), [R-CRAN-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md) (implemented), [R-CRAN-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md) (implemented) |
| PKG-CRAN-005 | Deploy a binary package | P2 | specified | [R-CRAN-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md) (implemented), [R-CRAN-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md), [R-CRAN-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md) (implemented), [R-CRAN-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md) (implemented) |
| PKG-CRAN-006 | Deploy through a virtual repository | P2 | implemented | [R-CRAN-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md) (implemented) |
| PKG-CRAN-007 | Automatic index calculation | P2 | implemented | [R-CRAN-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md) (implemented), [R-CRAN-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md) (implemented), [R-CRAN-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md) (implemented) |
| PKG-CRAN-008 | Recalculate CRAN metadata | P2 | implemented | [R-CRAN-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md) (implemented) |
| PKG-CRAN-009 | Archived versions in the standard location | P2 | implemented | [R-CRAN-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md) (implemented), [R-CRAN-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md) (implemented) |
| PKG-CRAN-010 | Move archives to the standard location | P2 | open | – |
| PKG-CRAN-011 | Package information in the UI | P2 | implemented | [R-CRAN-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md) (implemented), [R-CRAN-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md) (implemented), [R-CRAN-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md) (implemented) |
| PKG-CRAN-012 | Proxying an upstream CRAN mirror | P2 | implemented | [R-CRAN-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md) (implemented), [R-CRAN-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md) (implemented), [R-CRAN-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md) (implemented), [R-CRAN-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md) (implemented), [R-CRAN-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md) (implemented) |
| PKG-CRAN-013 | Aggregated index in virtual repositories | P2 | implemented | [R-CRAN-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md) (implemented) |
| PKG-CRAN-014 | R client usage | P2 | implemented | [R-CRAN-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md) (implemented), [R-CRAN-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md) (implemented) |
| PKG-CRAN-015 | Client setup instructions in the UI | P2 | implemented | [R-CRAN-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md) (implemented) |
| PKG-CRAN-016 | Repository paths R requests | P2 | implemented | [R-CRAN-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md) (implemented), [R-CRAN-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md) (implemented) |

</details>

## Debian package format (PKG-DEB)

Catalog page: [formats/debian.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/formats/debian.md) · specified by priority: P2 22 of 27 · Later 1 of 1

<details>
<summary>28 features: 23 specified, 5 open, 20 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| PKG-DEB-001 | Debian repositories in all three repository classes | P2 | specified | [R-DEB-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) |
| PKG-DEB-002 | Automatic layout and package coordinates | P2 | specified | [R-DEB-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md), [R-DEB-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) (implemented), [R-DEB-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) (implemented) |
| PKG-DEB-003 | Legacy trivial (flat) layout | Later | implemented | [R-DEB-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) (implemented) |
| PKG-DEB-004 | Deploy a binary package with its coordinates | P2 | implemented | [R-DEB-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) (implemented) |
| PKG-DEB-005 | Several coordinate sets for one package | P2 | implemented | [R-DEB-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) (implemented), [R-DEB-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) (implemented) |
| PKG-DEB-006 | Architecture-independent packages | P2 | implemented | [R-DEB-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) (implemented), [R-DEB-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) (implemented), [R-DEB-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) (implemented) |
| PKG-DEB-007 | Source packages | P2 | open | – |
| PKG-DEB-008 | Automatic index calculation for local repositories | P2 | implemented | [R-DEB-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) (implemented) |
| PKG-DEB-009 | Package metadata validation and index status | P2 | implemented | [R-DEB-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) (implemented) |
| PKG-DEB-010 | Package metadata as searchable properties | P2 | implemented | [R-DEB-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) (implemented), [R-DEB-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) (implemented), [R-DEB-038](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) (implemented) |
| PKG-DEB-011 | Index compression formats | P2 | implemented | [R-DEB-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) (implemented) |
| PKG-DEB-012 | Debug-symbol package indexing | P2 | open | – |
| PKG-DEB-013 | Acquire-by-hash | P2 | implemented | [R-DEB-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) (implemented), [R-DEB-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) (implemented), [R-DEB-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) (implemented) |
| PKG-DEB-014 | MD5 checksums in the Packages index | P2 | implemented | [R-DEB-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) (implemented) |
| PKG-DEB-015 | Origin and Label of the Release file | P2 | implemented | [R-DEB-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) (implemented) |
| PKG-DEB-016 | Recalculate Debian metadata | P2 | implemented | [R-DEB-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) (implemented) |
| PKG-DEB-017 | Release signing with GPG | P2 | implemented | [R-DEB-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) (implemented) |
| PKG-DEB-018 | Signing keys per repository and key rotation | P2 | implemented | [R-DEB-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) (implemented), [R-DEB-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) (implemented) |
| PKG-DEB-019 | Instance-wide default GPG key | P2 | implemented | [R-DEB-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) (implemented) |
| PKG-DEB-020 | Public key for client trust | P2 | implemented | [R-DEB-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) (implemented) |
| PKG-DEB-021 | Remote Debian repositories | P2 | implemented | [R-DEB-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) (implemented), [R-DEB-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) (implemented), [R-DEB-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) (implemented), [R-DEB-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) (implemented) |
| PKG-DEB-022 | Coordinate calculation for cached remote packages | P2 | implemented | [R-DEB-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) (implemented) |
| PKG-DEB-023 | Virtual Debian repositories | P2 | specified | [R-DEB-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) (implemented), [R-DEB-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) (implemented), [R-DEB-027](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) (implemented), [R-DEB-028](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) |
| PKG-DEB-024 | Create a Debian snapshot | P2 | open | – |
| PKG-DEB-025 | Resolve and delete snapshots | P2 | open | – |
| PKG-DEB-026 | APT source configuration | P2 | implemented | [R-DEB-029](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) (implemented) |
| PKG-DEB-027 | Authenticated APT access | P2 | implemented | [R-DEB-029](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) (implemented) |
| PKG-DEB-028 | Companion CLI integration for APT | P2 | open | – |

</details>

## Gradle, Ivy, sbt and Eclipse P2 formats (PKG-JVM)

Catalog page: [formats/jvm-other.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/formats/jvm-other.md) · specified by priority: P1 0 of 4 · P2 3 of 19 · Later 0 of 1

<details>
<summary>24 features: 3 specified, 21 open, 3 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| PKG-JVM-001 | Maven-family formats and their shared settings | P1 | open | – |
| PKG-JVM-002 | Gradle repositories | P1 | open | – |
| PKG-JVM-003 | Gradle client setup instructions | P1 | open | – |
| PKG-JVM-004 | Gradle cache layout | P2 | open | – |
| PKG-JVM-005 | Gradle module metadata files | P1 | open | – |
| PKG-JVM-006 | Wrapping Gradle with the companion CLI | P2 | open | – |
| PKG-JVM-007 | Build-tool plugin for Gradle | Later | open | – |
| PKG-JVM-008 | Ivy repositories | P2 | open | – |
| PKG-JVM-009 | Ivy layout and integration revisions | P2 | open | – |
| PKG-JVM-010 | Ivy dynamic revisions against remote repositories | P2 | open | – |
| PKG-JVM-011 | Ivy settings in the client setup instructions | P2 | open | – |
| PKG-JVM-012 | sbt repositories | P2 | implemented | [R-MVN-027](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented) |
| PKG-JVM-013 | sbt layouts | P2 | open | – |
| PKG-JVM-014 | sbt client configuration | P2 | implemented | [R-MVN-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented) |
| PKG-JVM-015 | Separate Maven and Ivy proxies for sbt | P2 | open | – |
| PKG-JVM-016 | Publishing sbt snapshots | P2 | implemented | [R-MVN-028](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) (implemented) |
| PKG-JVM-017 | P2 repositories: remote and virtual only | P2 | open | – |
| PKG-JVM-018 | Remote P2 repository URL | P2 | open | – |
| PKG-JVM-019 | P2 virtual repository composition | P2 | open | – |
| PKG-JVM-020 | One remote repository per upstream base URL | P2 | open | – |
| PKG-JVM-021 | P2 metadata aggregation and caching | P2 | open | – |
| PKG-JVM-022 | Force authentication for P2 | P2 | open | – |
| PKG-JVM-023 | Eclipse and Tycho client configuration | P2 | open | – |
| PKG-JVM-024 | P2 in the configuration interfaces | P2 | open | – |

</details>

## Hex package format (Elixir and Erlang) (PKG-HEX)

Catalog page: [formats/hex.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/formats/hex.md) · specified by priority: P2 17 of 18

<details>
<summary>18 features: 17 specified, 1 open, 16 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| PKG-HEX-001 | Hex repositories in all three repository classes | P2 | implemented | [R-HEX-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/hex.md) (implemented) |
| PKG-HEX-002 | Repository URL and client-side repository name | P2 | specified | [R-HEX-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/hex.md) |
| PKG-HEX-003 | Registry resources | P2 | implemented | [R-HEX-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/hex.md) (implemented) |
| PKG-HEX-004 | Package tarballs | P2 | implemented | [R-HEX-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/hex.md) (implemented) |
| PKG-HEX-005 | Installs metadata file | P2 | implemented | [R-HEX-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/hex.md) (implemented) |
| PKG-HEX-006 | Organization (private) packages | P2 | open | – |
| PKG-HEX-007 | Repository signing key pair | P2 | implemented | [R-HEX-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/hex.md) (implemented) |
| PKG-HEX-008 | Upstream public key on remote repositories | P2 | implemented | [R-HEX-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/hex.md) (implemented) |
| PKG-HEX-009 | Public key download for clients | P2 | implemented | [R-HEX-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/hex.md) (implemented) |
| PKG-HEX-010 | Mix client setup per repository class | P2 | implemented | [R-HEX-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/hex.md) (implemented) |
| PKG-HEX-011 | Declaring dependencies | P2 | implemented | [R-HEX-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/hex.md) (implemented) |
| PKG-HEX-012 | Supported clients, versions and commands | P2 | implemented | [R-HEX-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/hex.md) (implemented) |
| PKG-HEX-013 | OAuth token exchange of newer Hex clients | P2 | implemented | [R-HEX-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/hex.md) (implemented), [R-HEX-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/hex.md) (implemented) |
| PKG-HEX-014 | Deploy package tarballs | P2 | implemented | [R-HEX-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/hex.md) (implemented) |
| PKG-HEX-015 | Local repository layout and metadata generation | P2 | implemented | [R-HEX-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/hex.md) (implemented) |
| PKG-HEX-016 | Remote Hex repositories | P2 | implemented | [R-HEX-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/hex.md) (implemented), [R-HEX-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/hex.md) (implemented), [R-HEX-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/hex.md) (implemented) |
| PKG-HEX-017 | Virtual Hex repositories | P2 | implemented | [R-HEX-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/hex.md) (implemented) |
| PKG-HEX-018 | Per-package permissions on layout folders | P2 | implemented | [R-HEX-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/hex.md) (implemented) |

</details>

## Hugging Face models and datasets (PKG-HF)

Catalog page: [formats/huggingface.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/formats/huggingface.md) · specified by priority: P2 14 of 15 · Later 1 of 3

<details>
<summary>18 features: 15 specified, 3 open, 15 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| PKG-HF-001 | Hugging Face repositories in all three repository classes | P2 | implemented | [R-HF-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-035](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-037](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-040](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-049](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented) |
| PKG-HF-002 | Hub endpoint of a repository | P2 | implemented | [R-HF-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented) |
| PKG-HF-003 | Client authentication | P2 | implemented | [R-HF-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented) |
| PKG-HF-004 | Naming rules for organizations, names and revisions | P2 | implemented | [R-HF-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-041](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented) |
| PKG-HF-005 | Upload models and datasets | P2 | implemented | [R-HF-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-027](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-028](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-036](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-037](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-040](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-045](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented) |
| PKG-HF-006 | Download whole repositories (snapshot) | P2 | implemented | [R-HF-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-042](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-044](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented) |
| PKG-HF-007 | Download individual files through ML libraries | P2 | implemented | [R-HF-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-033](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-042](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-043](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-044](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented) |
| PKG-HF-008 | Client configuration and timeouts | P2 | implemented | [R-HF-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-050](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented) |
| PKG-HF-009 | Revision-based storage layout | P2 | implemented | [R-HF-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-041](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented) |
| PKG-HF-010 | Legacy revision layout | Later | open | – |
| PKG-HF-011 | Layout upgrade and restore | Later | open | – |
| PKG-HF-012 | Proxying the public Hub | P2 | implemented | [R-HF-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-040](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-043](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented) |
| PKG-HF-013 | Private upstream repositories | P2 | implemented | [R-HF-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-043](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented) |
| PKG-HF-014 | Virtual repositories | P2 | implemented | [R-HF-035](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-037](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-046](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented) |
| PKG-HF-015 | Xet large-file protocol | P2 | implemented | [R-HF-029](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-031](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-032](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-033](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-034](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-045](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented) |
| PKG-HF-016 | Companion CLI download and upload with build metadata | P2 | open | – |
| PKG-HF-017 | Model scanning and upstream curation | Later | implemented | [R-MAL-044](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) (implemented) |
| PKG-HF-018 | Hub API endpoints used by the supported clients | P2 | implemented | [R-HF-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented), [R-HF-042](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) (implemented) |

</details>

## LuaRocks package format (PKG-LUA)

Catalog page: [formats/luarocks.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/formats/luarocks.md) · specified by priority: P2 0 of 17 · Later 0 of 1

<details>
<summary>18 features: 0 specified, 18 open, 0 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| PKG-LUA-001 | LuaRocks repositories in all repository classes | P2 | open | – |
| PKG-LUA-002 | Rocks-server URL | P2 | open | – |
| PKG-LUA-003 | Manifest files | P2 | open | – |
| PKG-LUA-004 | Rocks, rockspecs and package identity | P2 | open | – |
| PKG-LUA-005 | Upload protocol | P2 | open | – |
| PKG-LUA-006 | Client configuration for installs | P2 | open | – |
| PKG-LUA-007 | Install authentication | P2 | open | – |
| PKG-LUA-008 | Upload configuration and authentication | P2 | open | – |
| PKG-LUA-009 | Install commands | P2 | open | – |
| PKG-LUA-010 | Automatic manifest maintenance | P2 | open | – |
| PKG-LUA-011 | Recalculate the LuaRocks index | P2 | open | – |
| PKG-LUA-012 | Package views for LuaRocks | P2 | open | – |
| PKG-LUA-013 | Remote LuaRocks repositories | P2 | open | – |
| PKG-LUA-014 | Chained remote LuaRocks repositories | P2 | open | – |
| PKG-LUA-015 | Federated LuaRocks repositories | Later | open | – |
| PKG-LUA-016 | Virtual LuaRocks repositories | P2 | open | – |
| PKG-LUA-017 | Cleanup and archive policies for LuaRocks | P2 | open | – |
| PKG-LUA-018 | Limitations | P2 | open | – |

</details>

## Nix package format (PKG-NIX)

Catalog page: [formats/nix.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/formats/nix.md) · specified by priority: P2 0 of 19 · Later 0 of 1

<details>
<summary>20 features: 0 specified, 20 open, 0 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| PKG-NIX-001 | Nix repositories in all repository classes | P2 | open | – |
| PKG-NIX-002 | Binary-cache URL of a repository | P2 | open | – |
| PKG-NIX-003 | Cache information document | P2 | open | – |
| PKG-NIX-004 | Store-object metadata | P2 | open | – |
| PKG-NIX-005 | NAR archives | P2 | open | – |
| PKG-NIX-006 | Upload build outputs with `nix copy` | P2 | open | – |
| PKG-NIX-007 | Channel resolution | P2 | open | – |
| PKG-NIX-008 | Publish a channel expression snapshot | P2 | open | – |
| PKG-NIX-009 | Ed25519 signing of cache entries | P2 | open | – |
| PKG-NIX-010 | Client trust configuration | P2 | open | – |
| PKG-NIX-011 | Substituter configuration and priority | P2 | open | – |
| PKG-NIX-012 | Authentication methods | P2 | open | – |
| PKG-NIX-013 | Installing packages | P2 | open | – |
| PKG-NIX-014 | Package identification from store paths | P2 | open | – |
| PKG-NIX-015 | Naming and versioning guidance | P2 | open | – |
| PKG-NIX-016 | Remote Nix repositories | P2 | open | – |
| PKG-NIX-017 | Virtual Nix repositories | P2 | open | – |
| PKG-NIX-018 | Federated Nix repositories | Later | open | – |
| PKG-NIX-019 | Build metadata for Nix through the companion client | P2 | open | – |
| PKG-NIX-020 | Limitations | P2 | open | – |

</details>

## Opkg package format (PKG-OPKG)

Catalog page: [formats/opkg.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/formats/opkg.md) · specified by priority: P2 0 of 8

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| PKG-OPKG-001 | Opkg repositories | P2 | open | – |
| PKG-OPKG-002 | Feeds at arbitrary paths | P2 | open | – |
| PKG-OPKG-003 | Automatic index calculation per feed | P2 | open | – |
| PKG-OPKG-004 | Recalculate Opkg metadata | P2 | open | – |
| PKG-OPKG-005 | Index signing with GPG | P2 | open | – |
| PKG-OPKG-006 | Remote Opkg repositories | P2 | open | – |
| PKG-OPKG-007 | Deploy Opkg packages | P2 | open | – |
| PKG-OPKG-008 | opkg client configuration | P2 | open | – |

## pub package format (Dart and Flutter) (PKG-PUB)

Catalog page: [formats/pub.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/formats/pub.md) · specified by priority: P2 17 of 18 · Later 1 of 1

<details>
<summary>19 features: 18 specified, 1 open, 17 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| PKG-PUB-001 | pub repositories in all three repository classes | P2 | specified | [R-PUB-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pub.md) (implemented), [R-PUB-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pub.md) (implemented), [R-PUB-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pub.md) (implemented), [R-PUB-027](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pub.md) |
| PKG-PUB-002 | Hosted URL of a repository | P2 | implemented | [R-PUB-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pub.md) (implemented) |
| PKG-PUB-003 | API version header, errors and retries | P2 | implemented | [R-PUB-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pub.md) (implemented) |
| PKG-PUB-004 | List all versions of a package | P2 | implemented | [R-PUB-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pub.md) (implemented) |
| PKG-PUB-005 | Archive download | P2 | implemented | [R-PUB-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pub.md) (implemented) |
| PKG-PUB-006 | Publish a package version | P2 | implemented | [R-PUB-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pub.md) (implemented), [R-PUB-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pub.md) (implemented), [R-PUB-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pub.md) (implemented), [R-PUB-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pub.md) (implemented), [R-PUB-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pub.md) (implemented) |
| PKG-PUB-007 | Publishing with an attestation | P2 | open | – |
| PKG-PUB-008 | Security advisories for a package | Later | implemented | [R-PUB-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pub.md) (implemented) |
| PKG-PUB-009 | Deprecated per-version endpoints | P2 | implemented | [R-PUB-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pub.md) (implemented) |
| PKG-PUB-010 | Discontinued packages and retracted versions | P2 | implemented | [R-PUB-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pub.md) (implemented) |
| PKG-PUB-011 | Token authentication | P2 | implemented | [R-PUB-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pub.md) (implemented), [R-PUB-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pub.md) (implemented) |
| PKG-PUB-012 | Client setup for Dart and Flutter | P2 | implemented | [R-PUB-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pub.md) (implemented), [R-PUB-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pub.md) (implemented) |
| PKG-PUB-013 | Storage layout and per-package index | P2 | implemented | [R-PUB-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pub.md) (implemented), [R-PUB-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pub.md) (implemented) |
| PKG-PUB-014 | Deploy through the UI or file upload | P2 | implemented | [R-PUB-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pub.md) (implemented), [R-PUB-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pub.md) (implemented) |
| PKG-PUB-015 | SemVer 2.0 versions | P2 | implemented | [R-PUB-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pub.md) (implemented) |
| PKG-PUB-016 | Recalculate pub repository metadata | P2 | implemented | [R-PUB-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pub.md) (implemented) |
| PKG-PUB-017 | Remote pub repositories | P2 | implemented | [R-PUB-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pub.md) (implemented), [R-PUB-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pub.md) (implemented), [R-PUB-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pub.md) (implemented), [R-PUB-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pub.md) (implemented) |
| PKG-PUB-018 | Virtual pub repositories | P2 | implemented | [R-PUB-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pub.md) (implemented), [R-PUB-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pub.md) (implemented), [R-PUB-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pub.md) (implemented) |
| PKG-PUB-019 | Supported client versions | P2 | implemented | [R-PUB-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pub.md) (implemented) |

</details>

## Puppet module format (PKG-PUPPET)

Catalog page: [formats/puppet.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/formats/puppet.md) · specified by priority: P2 0 of 11 · Later 0 of 1

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| PKG-PUPPET-001 | Puppet repositories in all three repository classes | P2 | open | – |
| PKG-PUPPET-002 | Forge v3 API per repository | P2 | open | – |
| PKG-PUPPET-003 | Free layout and module archive deploy | P2 | open | – |
| PKG-PUPPET-004 | Module metadata calculation and properties | P2 | open | – |
| PKG-PUPPET-005 | Asynchronous search availability | P2 | open | – |
| PKG-PUPPET-006 | Remote Puppet repositories | P2 | open | – |
| PKG-PUPPET-007 | Virtual Puppet repositories | P2 | open | – |
| PKG-PUPPET-008 | Puppet CLI configuration | P2 | open | – |
| PKG-PUPPET-009 | r10k configuration | P2 | open | – |
| PKG-PUPPET-010 | librarian-puppet configuration | P2 | open | – |
| PKG-PUPPET-011 | Reverse-proxy workaround for old Puppet clients | Later | open | – |
| PKG-PUPPET-012 | Anonymous and authenticated access | P2 | open | – |

## RPM package format (PKG-RPM)

Catalog page: [formats/rpm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/formats/rpm.md) · specified by priority: P2 17 of 18

<details>
<summary>18 features: 17 specified, 1 open, 17 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| PKG-RPM-001 | RPM repositories in all three repository classes | P2 | implemented | [R-RPM-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) (implemented), [R-RPM-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) (implemented) |
| PKG-RPM-002 | Metadata folder depth | P2 | implemented | [R-RPM-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) (implemented) |
| PKG-RPM-003 | Automatic metadata calculation | P2 | implemented | [R-RPM-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) (implemented) |
| PKG-RPM-004 | Generated repodata files | P2 | implemented | [R-RPM-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) (implemented) |
| PKG-RPM-005 | File-list indexing | P2 | implemented | [R-RPM-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) (implemented) |
| PKG-RPM-006 | Recalculate YUM metadata | P2 | implemented | [R-RPM-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) (implemented) |
| PKG-RPM-007 | YUM group files | P2 | implemented | [R-RPM-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) (implemented) |
| PKG-RPM-008 | Module metadata | P2 | implemented | [R-RPM-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) (implemented) |
| PKG-RPM-009 | Weak-dependency tags | P2 | implemented | [R-RPM-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) (implemented) |
| PKG-RPM-010 | SHA-256 checksums in repomd.xml | P2 | implemented | [R-RPM-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) (implemented) |
| PKG-RPM-011 | RPM package settings screen | P2 | open | – |
| PKG-RPM-012 | Metadata signing with GPG | P2 | implemented | [R-RPM-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) (implemented) |
| PKG-RPM-013 | Signing keys for RPM repositories | P2 | implemented | [R-RPM-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) (implemented), [R-RPM-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) (implemented), [R-RPM-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) (implemented) |
| PKG-RPM-014 | Remote RPM repositories | P2 | implemented | [R-RPM-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) (implemented), [R-RPM-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) (implemented) |
| PKG-RPM-015 | Virtual RPM repositories | P2 | implemented | [R-RPM-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) (implemented), [R-RPM-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) (implemented), [R-RPM-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) (implemented) |
| PKG-RPM-016 | Deploy RPM packages | P2 | implemented | [R-RPM-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) (implemented) |
| PKG-RPM-017 | YUM and DNF client configuration | P2 | implemented | [R-RPM-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) (implemented) |
| PKG-RPM-018 | Client authentication | P2 | implemented | [R-RPM-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) (implemented) |

</details>

## RubyGems format (PKG-GEMS)

Catalog page: [formats/rubygems.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/formats/rubygems.md) · specified by priority: P2 13 of 18

<details>
<summary>18 features: 13 specified, 5 open, 12 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| PKG-GEMS-001 | RubyGems repositories in all three repository classes | P2 | specified | [R-GEMS-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented), [R-GEMS-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented), [R-GEMS-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented), [R-GEMS-028](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) |
| PKG-GEMS-002 | RubyGems endpoint of a repository | P2 | implemented | [R-GEMS-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented) |
| PKG-GEMS-003 | Gem source configuration | P2 | implemented | [R-GEMS-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented), [R-GEMS-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented), [R-GEMS-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented) |
| PKG-GEMS-004 | Push credentials | P2 | implemented | [R-GEMS-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented), [R-GEMS-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented), [R-GEMS-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented) |
| PKG-GEMS-005 | Bundler configuration | P2 | implemented | [R-GEMS-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented), [R-GEMS-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented), [R-GEMS-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented) |
| PKG-GEMS-006 | Push a gem | P2 | implemented | [R-GEMS-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented), [R-GEMS-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented), [R-GEMS-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented), [R-GEMS-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented), [R-GEMS-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented), [R-GEMS-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented), [R-GEMS-027](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented) |
| PKG-GEMS-007 | Deploy a gem file by path | P2 | implemented | [R-GEMS-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented) |
| PKG-GEMS-008 | Yank a gem version | P2 | implemented | [R-GEMS-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented), [R-GEMS-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented), [R-GEMS-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented), [R-GEMS-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented) |
| PKG-GEMS-009 | Gem information | P2 | open | – |
| PKG-GEMS-010 | Search | P2 | open | – |
| PKG-GEMS-011 | Dependency API | P2 | open | – |
| PKG-GEMS-012 | Version list of a gem | P2 | open | – |
| PKG-GEMS-013 | Automatic spec index maintenance | P2 | implemented | [R-GEMS-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented) |
| PKG-GEMS-014 | Reindex and update-index operations | P2 | implemented | [R-GEMS-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented) |
| PKG-GEMS-015 | Compact index for Bundler | P2 | implemented | [R-GEMS-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented), [R-GEMS-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented), [R-GEMS-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented) |
| PKG-GEMS-016 | Virtual RubyGems repositories | P2 | implemented | [R-GEMS-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented), [R-GEMS-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented), [R-GEMS-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented), [R-GEMS-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented) |
| PKG-GEMS-017 | Remote RubyGems repository | P2 | implemented | [R-GEMS-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented), [R-GEMS-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented), [R-GEMS-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented), [R-GEMS-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rubygems.md) (implemented) |
| PKG-GEMS-018 | Companion client for RubyGems and Bundler | P2 | open | – |

</details>

## Swift package format (PKG-SWIFT)

Catalog page: [formats/swift.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/formats/swift.md) · specified by priority: P2 0 of 18

<details>
<summary>18 features: 0 specified, 18 open, 0 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| PKG-SWIFT-001 | Swift repositories in all three repository classes | P2 | open | – |
| PKG-SWIFT-002 | Registry URL and package identity | P2 | open | – |
| PKG-SWIFT-003 | API version negotiation, media types and errors | P2 | open | – |
| PKG-SWIFT-004 | List package releases | P2 | open | – |
| PKG-SWIFT-005 | Fetch release metadata | P2 | open | – |
| PKG-SWIFT-006 | Fetch the package manifest | P2 | open | – |
| PKG-SWIFT-007 | Download a source archive | P2 | open | – |
| PKG-SWIFT-008 | Look up package identifiers by source URL | P2 | open | – |
| PKG-SWIFT-009 | Publish a release | P2 | open | – |
| PKG-SWIFT-010 | Client authentication | P2 | open | – |
| PKG-SWIFT-011 | Client setup | P2 | open | – |
| PKG-SWIFT-012 | Storage layout and index calculation | P2 | open | – |
| PKG-SWIFT-013 | Recalculate the Swift index | P2 | open | – |
| PKG-SWIFT-014 | Proxying a Swift registry | P2 | open | – |
| PKG-SWIFT-015 | External dependencies on remote repositories | P2 | open | – |
| PKG-SWIFT-016 | Virtual Swift repositories | P2 | open | – |
| PKG-SWIFT-017 | Replacing source-control dependencies with registry identities | P2 | open | – |
| PKG-SWIFT-018 | Supported client versions | P2 | open | – |

</details>

## Terraform and OpenTofu formats (PKG-TF)

Catalog page: [formats/terraform.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/formats/terraform.md) · specified by priority: P2 15 of 17

<details>
<summary>17 features: 15 specified, 2 open, 15 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| PKG-TF-001 | Registry repositories for modules and providers | P2 | implemented | [R-TF-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/terraform.md) (implemented), [R-TF-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/terraform.md) (implemented) |
| PKG-TF-002 | OpenTofu clients | P2 | implemented | [R-TF-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/terraform.md) (implemented) |
| PKG-TF-004 | Module layout and deploy | P2 | implemented | [R-TF-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/terraform.md) (implemented), [R-TF-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/terraform.md) (implemented) |
| PKG-TF-005 | Module source addresses and module registry protocol | P2 | implemented | [R-TF-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/terraform.md) (implemented), [R-TF-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/terraform.md) (implemented), [R-TF-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/terraform.md) (implemented), [R-TF-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/terraform.md) (implemented) |
| PKG-TF-006 | Module source host override | P2 | implemented | [R-TF-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/terraform.md) (implemented) |
| PKG-TF-007 | Provider registry protocol (origin registry) | P2 | implemented | [R-TF-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/terraform.md) (implemented), [R-TF-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/terraform.md) (implemented), [R-TF-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/terraform.md) (implemented) |
| PKG-TF-008 | Provider network mirror | P2 | implemented | [R-TF-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/terraform.md) (implemented) |
| PKG-TF-009 | Provider package layout and deploy | P2 | implemented | [R-TF-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/terraform.md) (implemented), [R-TF-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/terraform.md) (implemented) |
| PKG-TF-010 | Provider signing key | P2 | implemented | [R-TF-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/terraform.md) (implemented), [R-TF-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/terraform.md) (implemented) |
| PKG-TF-011 | Remote Terraform repositories | P2 | implemented | [R-TF-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/terraform.md) (implemented), [R-TF-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/terraform.md) (implemented), [R-TF-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/terraform.md) (implemented), [R-TF-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/terraform.md) (implemented) |
| PKG-TF-012 | Token-authenticated upstream registries | P2 | implemented | [R-TF-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/terraform.md) (implemented) |
| PKG-TF-013 | Include and exclude patterns for providers | P2 | implemented | [R-TF-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/terraform.md) (implemented) |
| PKG-TF-014 | Virtual Terraform repositories | P2 | implemented | [R-TF-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/terraform.md) (implemented) |
| PKG-TF-015 | Recalculate Terraform index | P2 | implemented | [R-TF-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/terraform.md) (implemented) |
| PKG-TF-016 | Interactive client login | P2 | open | – |
| PKG-TF-017 | Manually configured client token | P2 | implemented | [R-TF-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/terraform.md) (implemented), [R-TF-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/terraform.md) (implemented) |
| PKG-TF-023 | Module publishing with the companion CLI | P2 | open | – |

</details>

## Vagrant box format (PKG-VAGRANT)

Catalog page: [formats/vagrant.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/formats/vagrant.md) · specified by priority: P2 0 of 4

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| PKG-VAGRANT-001 | Local Vagrant repositories | P2 | open | – |
| PKG-VAGRANT-002 | Deploy a box with name, provider and version | P2 | open | – |
| PKG-VAGRANT-003 | Box endpoint for `vagrant box add` | P2 | open | – |
| PKG-VAGRANT-004 | Client authentication and server URL | P2 | open | – |

## Machine-learning models and model-serving containers (PKG-ML)

Catalog page: [formats/ml-models.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/formats/ml-models.md) · specified by priority: P2 0 of 15 · Later 0 of 3 · Out of scope 0 of 1

<details>
<summary>19 features: 0 specified, 19 open, 0 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| PKG-ML-001 | Machine-learning model repositories | P2 | open | – |
| PKG-ML-002 | Model storage layout | P2 | open | – |
| PKG-ML-003 | Log a single-file model | P2 | open | – |
| PKG-ML-004 | Load a single-file model | P2 | open | – |
| PKG-ML-005 | Framework-aware models | P2 | open | – |
| PKG-ML-006 | Model information lookup | P2 | open | – |
| PKG-ML-007 | Inference code packaging rules | P2 | open | – |
| PKG-ML-008 | Model metadata and search | P2 | open | – |
| PKG-ML-009 | SDK configuration and client setup | P2 | open | – |
| PKG-ML-010 | Model-serving containers: two-repository setup | P2 | open | – |
| PKG-ML-011 | NIM model remote repository | P2 | open | – |
| PKG-ML-012 | Running a NIM container through the system | P2 | open | – |
| PKG-ML-013 | NIM cache layout | P2 | open | – |
| PKG-ML-014 | Cached model properties and search | P2 | open | – |
| PKG-ML-015 | Model versions and tags | P2 | open | – |
| PKG-ML-016 | Model catalog with per-project allow-listing | Later | open | – |
| PKG-ML-017 | Gateway for external model APIs | Later | open | – |
| PKG-ML-018 | Managed model build, deployment and monitoring | Out of scope | open | – |
| PKG-ML-019 | Model bill of materials | Later | open | – |

</details>

## AI agent assets and IDE extension formats (PKG-AI)

Catalog page: [formats/ai-and-ide.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/formats/ai-and-ide.md) · specified by priority: P2 2 of 18 · Later 1 of 16 · Out of scope 0 of 3

<details>
<summary>37 features: 3 specified, 34 open, 3 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| PKG-AI-001 | Skills repositories | P2 | open | – |
| PKG-AI-002 | Skill package identity and metadata extraction | P2 | open | – |
| PKG-AI-003 | Skill registry base URL and discovery document | P2 | open | – |
| PKG-AI-004 | Publish a skill through the registry protocol | P2 | open | – |
| PKG-AI-005 | Download, resolve and single-file operations for skills | P2 | open | – |
| PKG-AI-006 | List, detail, version and search operations for skills | P2 | open | – |
| PKG-AI-007 | Scan gate for skills | Later | open | – |
| PKG-AI-008 | Signed evidence for skills and plugins | Later | open | – |
| PKG-AI-009 | Skill installation targets and client workflow | P2 | open | – |
| PKG-AI-010 | Agent plugin repositories | P2 | open | – |
| PKG-AI-011 | Plugin bundle layouts | P2 | open | – |
| PKG-AI-012 | Marketplace index documents | P2 | open | – |
| PKG-AI-013 | Native marketplace connection for Claude Code | P2 | open | – |
| PKG-AI-014 | Plugin publish and install workflow | P2 | open | – |
| PKG-AI-015 | Agent package repositories for APM | P2 | open | – |
| PKG-AI-016 | APM v1 registry protocol | P2 | open | – |
| PKG-AI-017 | Build metadata for agent assets | P2 | open | – |
| PKG-AI-018 | VS Code compatible extension gallery proxy | P2 | implemented | [R-VSX-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/vsx.md) (implemented), [R-VSX-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/vsx.md) (implemented), [R-VSX-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/vsx.md) (implemented), [R-VSX-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/vsx.md) (implemented), [R-VSX-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/vsx.md) (implemented), [R-VSX-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/vsx.md) (implemented), [R-VSX-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/vsx.md) (implemented), [R-VSX-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/vsx.md) (implemented), [R-VSX-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/vsx.md) (implemented), [R-VSX-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/vsx.md) (implemented), [R-VSX-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/vsx.md) (implemented), [R-VSX-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/vsx.md) (implemented), [R-VSX-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/vsx.md) (implemented), [R-VSX-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/vsx.md) (implemented), [R-VSX-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/vsx.md) (implemented), [R-VSX-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/vsx.md) (implemented), [R-VSX-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/vsx.md) (implemented), [R-VSX-031](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/vsx.md) (implemented), [R-VSX-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/vsx.md) (implemented), [R-VSX-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/vsx.md) (implemented) |
| PKG-AI-019 | Read-only reference token in the gallery URL | P2 | implemented | [R-VSX-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/vsx.md) (implemented) |
| PKG-AI-020 | JetBrains plugin marketplace proxy | P2 | open | – |
| PKG-AI-021 | Curation of IDE extensions and plugins | Later | implemented | [R-VSX-033](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/vsx.md) (implemented), [R-VSX-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/vsx.md) (implemented), [R-VSX-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/vsx.md) (implemented), [R-VSX-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/vsx.md) (implemented), [R-VSX-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/vsx.md) (implemented), [R-VSX-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/vsx.md) (implemented) |
| PKG-AI-022 | MCP server registry with project-scoped approval | Later | open | – |
| PKG-AI-023 | Register a local custom MCP server | Later | open | – |
| PKG-AI-024 | Register a remote custom MCP server | Later | open | – |
| PKG-AI-025 | MCP tool policies | Later | open | – |
| PKG-AI-026 | Client-side policy proxy for MCP servers | Later | open | – |
| PKG-AI-027 | Organization-wide lockdown of agent clients | Later | open | – |
| PKG-AI-028 | AI asset catalog | Later | open | – |
| PKG-AI-029 | Project-scoped registries with automatic repository provisioning | Later | open | – |
| PKG-AI-030 | Skill policies | Later | open | – |
| PKG-AI-031 | Skill waivers | Later | open | – |
| PKG-AI-032 | Roles for unscanned skills | Later | open | – |
| PKG-AI-033 | AI asset scanner with operator-supplied model credentials | Later | open | – |
| PKG-AI-036 | Plugin scanning and allowed-plugin status | Later | open | – |
| PKG-AI-034 | Hosted-service activation of AI features | Out of scope | open | – |
| PKG-AI-035 | Separately distributed agent integrations | Out of scope | open | – |
| PKG-AI-037 | Command-output compression for coding agents | Out of scope | open | – |

</details>

## Beyond the baseline: further formats and capabilities (BEYOND)

Catalog page: [beyond-baseline.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/features/beyond-baseline.md) · specified by priority: MVP 1 of 1 · P1 3 of 5 · P2 4 of 25 · Later 0 of 3

<details>
<summary>34 features: 8 specified, 26 open, 8 implemented</summary>

| ID | Feature | Priority | Status | Covered by |
|---|---|---|---|---|
| BEYOND-001 | Arch Linux pacman repositories | P2 | open | – |
| BEYOND-002 | Homebrew bottle, API and download mirrors | P2 | open | – |
| BEYOND-003 | winget REST sources | P2 | open | – |
| BEYOND-004 | Flatpak applications from OCI repositories | P2 | open | – |
| BEYOND-005 | OSTree archive repositories for Flatpak | Later | open | – |
| BEYOND-006 | Julia package server protocol | P2 | open | – |
| BEYOND-007 | Hackage repositories for Haskell | P2 | open | – |
| BEYOND-008 | opam repositories for OCaml | P2 | open | – |
| BEYOND-009 | CPAN repositories for Perl | P2 | open | – |
| BEYOND-010 | JSR (JavaScript Registry) | P2 | open | – |
| BEYOND-011 | Hosted editor extensions with the Open VSX API | P2 | open | – |
| BEYOND-012 | WebAssembly components on OCI | P2 | open | – |
| BEYOND-013 | Gentoo binary package hosts | P2 | open | – |
| BEYOND-014 | FreeBSD pkg repositories | P2 | open | – |
| BEYOND-015 | Referrers through remote and virtual repositories | P1 | implemented | [R-SIG-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) (implemented), [R-SIG-027](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) (implemented) |
| BEYOND-016 | Referrer-aware lifecycle operations | P2 | implemented | [R-SIG-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) (implemented) |
| BEYOND-017 | Artifact-type recognition | P2 | open | – |
| BEYOND-018 | Upstream selection by source namespace | P2 | open | – |
| BEYOND-019 | Signature verification gate for Sigstore-signed content | P2 | implemented | [R-SIG-061](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) (implemented), [R-SIG-062](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) (implemented), [R-SIG-064](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) (implemented), [R-SIG-065](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) (implemented), [R-SIG-067](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) (implemented) |
| BEYOND-020 | SLSA provenance verification policy | P2 | open | – |
| BEYOND-021 | npm provenance for locally published packages | P1 | implemented | [R-SIG-028](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) (implemented), [R-SIG-084](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) (implemented) |
| BEYOND-022 | PyPI digital attestations (PEP 740) | P2 | implemented | [R-PYPI-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented), [R-PYPI-027](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented), [R-PYPI-028](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented), [R-PYPI-029](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented), [R-PYPI-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) (implemented) |
| BEYOND-023 | Project status markers in the Python index (PEP 792) | P2 | open | – |
| BEYOND-024 | SBOM attachment store | P2 | open | – |
| BEYOND-025 | TUF-signed repository metadata | Later | open | – |
| BEYOND-026 | Checksum database for hosted Go modules | Later | open | – |
| BEYOND-034 | Notary Project signature verification for OCI artifacts | P2 | implemented | [R-SIG-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) (implemented) |
| BEYOND-027 | Minimum release age for remote repositories | P1 | open | – |
| BEYOND-028 | Namespace claims against dependency confusion | P1 | implemented | [R-REPO-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented), [R-REPO-048](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) (implemented) |
| BEYOND-029 | Cache pre-warming from lockfiles and SBOMs | P2 | open | – |
| BEYOND-030 | Per-tenant quotas and rate limits | MVP | implemented | [R-API-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-API-082](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-UI-177](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-UI-178](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-UI-179](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-UI-180](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-UI-181](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-UI-182](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-UI-183](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-UI-184](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-UI-185](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-UI-186](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) (implemented), [R-AUTHZ-039](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-AUTHZ-040](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) (implemented), [R-BAS-096](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) (implemented), [R-EP-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/endpoints.md) (implemented), [R-AUTH-046](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented), [R-AUTH-045](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) (implemented), [R-LIM-001](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-002](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-003](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-004](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-005](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-006](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-007](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-008](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-009](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-010](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-011](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-012](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-013](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-014](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-015](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-016](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-017](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-018](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-019](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-020](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-021](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-022](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-023](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-024](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-040](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-041](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-042](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-025](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-026](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-027](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-028](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-029](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-030](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-043](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-044](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-045](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-046](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-031](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-032](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-033](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-034](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-035](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-036](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-037](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-038](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented), [R-LIM-039](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/usage-and-limits.md) (implemented) |
| BEYOND-031 | Provider presets for further CI systems | P1 | open | – |
| BEYOND-032 | Kubernetes service-account token trust | P2 | open | – |
| BEYOND-033 | SPIFFE JWT-SVID trust | P2 | open | – |

</details>

## Requirements that cover no catalog feature

Requirements whose `Covers:` line says `quader-only`: Quader's own design work that no
catalog feature measures. They count toward the requirement total, not toward any share.

<details>
<summary>857 requirements</summary>

| Requirement | Title | Priority | Spec page |
|---|---|---|---|
| R-AGENT-001 (implemented) | The model endpoint and who may use the assistant are an instance setting, and without an endpoint the assistant is off | P1 | [agent.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/agent.md) |
| R-AGENT-002 (implemented) | A turn is one streamed request of a UI session or of a visitor | P1 | [agent.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/agent.md) |
| R-AGENT-003 (implemented) | The loop: one dispatch point, read tools on the server, UI tools end the turn | P1 | [agent.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/agent.md) |
| R-AGENT-004 (implemented) | The agent reads and prepares; the user's click saves | P1 | [agent.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/agent.md) |
| R-AGENT-005 (implemented) | No token value reaches the model | P1 | [agent.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/agent.md) |
| R-AGENT-006 (implemented) | Every tool runs with the caller's rights; a forged history gains nothing | P1 | [agent.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/agent.md) |
| R-AGENT-007 (implemented) | The server keeps nothing of a conversation and logs no content | P1 | [agent.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/agent.md) |
| R-AGENT-008 (implemented) | The history lives in the browser, per user and instance, until sign-out | P1 | [agent.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/agent.md) |
| R-AGENT-009 (implemented) | Per-user limits of turns and tokens, and what each user used | P1 | [agent.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/agent.md) |
| R-AGENT-010 (implemented) | Every view and every form has an entry of the registry | P1 | [agent.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/agent.md) |
| R-AGENT-011 (implemented) | The UI tools: `ui_state`, `ui_navigate`, `form_fill` | P1 | [agent.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/agent.md) |
| R-AGENT-012 (implemented) | The read operations are the `GET` operations of the API that answer JSON | P1 | [agent.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/agent.md) |
| R-AGENT-013 (implemented) | The chat panel | P1 | [agent.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/agent.md) |
| R-AGENT-014 (implemented) | A form marks what the agent filled until the user changes or saves it | P1 | [agent.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/agent.md) |
| R-AGENT-015 (implemented) | The answer renders without HTML, images or hidden link targets | P1 | [agent.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/agent.md) |
| R-AGENT-016 (implemented) | Each release builds the manual's index | P1 | [agent.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/agent.md) |
| R-AGENT-017 (implemented) | The embedding model the release ships | P1 | [agent.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/agent.md) |
| R-AGENT-018 (implemented) | The search: vector and exact-name ranks fused, `search_docs` and `read_page` | P1 | [agent.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/agent.md) |
| R-AGENT-019 (implemented) | The docs-search pod: its own Deployment, two containers, read-only | P1 | [agent.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/agent.md) |
| R-AGENT-020 (implemented) | An installation's agent searches its own pod or the URL its administrator enters | P1 | [agent.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/agent.md) |
| R-AGENT-021 (implemented) | The public endpoint: MCP over streamable HTTP, stateless, anonymous | P1 | [agent.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/agent.md) |
| R-AGENT-022 (implemented) | The public endpoint's limits, and what it keeps of a caller | P1 | [agent.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/agent.md) |
| R-AGENT-023 (implemented) | `llms.txt` at the site's root | P1 | [agent.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/agent.md) |
| R-API-006 (implemented) | CSRF protection on the management API | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-API-007 (implemented) | Recent authentication for sensitive actions | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-API-012 (implemented) | Optimistic concurrency with ETag and If-Match | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-API-014 (implemented) | Idempotency keys for creates | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-API-017 (implemented) | Request limits, timeouts and response headers | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-API-018 (implemented) | Cross-origin access | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-API-051 (implemented) | Requests that span replicas | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-API-052 (implemented) | Visibility of a management write on other replicas | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-API-020 (implemented) | Resource map and routing | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-API-021 (implemented) | Current caller and UI preferences | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-API-065 (implemented) | When a client last downloaded a version | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-API-079 (implemented) | What a fetch of a version is, in every format and class | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-API-080 (implemented) | A size that is not known is not a number | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-API-081 (implemented) | A remote repository lists what was fetched through it | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-API-053 (implemented) | Guides of the formats | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-API-070 (implemented) | A guide carries its snippets beside its sections | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-API-054 (implemented) | The documentation is served under /docs | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-API-055 (implemented) | Avatars of users, projects and repositories | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-API-056 (implemented) | The installation's visibility settings | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-API-057 (implemented) | The visibility of projects and repositories in the API | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-API-075 (implemented) | The restricted levels in the visibility settings | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-API-076 (implemented) | The levels a caller may choose | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-API-077 (implemented) | The principal lookup of a project answers what a member's row shows | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-API-078 (implemented) | The admin area's principal search: service accounts and avatars in the suggestions | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-API-083 (implemented) | The operations of the well-known repositories | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-API-084 (implemented) | The operations of the installation's registry presets | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-API-086 (implemented) | A version's page lists the packages that depend on its package | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-API-087 (implemented) | A public package's status badge, for another site's page | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-API-088 (implemented) | The links to one stored file | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-API-089 (implemented) | The signing keys of a repository | P2 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-API-090 (implemented) | The index state of a repository | P2 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-API-058 (implemented) | Operations that serve wiki content | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-API-060 (implemented) | One operation answers the suggestions of the search field | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-API-061 (implemented) | A suggestion names only what the caller may read | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-API-062 (implemented) | How a suggestion matches and is ranked | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-API-063 (implemented) | The repository list answers named repositories | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-API-064 (implemented) | The indexes and the bounds of the suggestions | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-API-048 (implemented) | Package ownership surface | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-052 (implemented) | Repository content page | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-049 (implemented) | Guides for every registry variant | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-050 (implemented) | The documentation site | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-026 (implemented) | Service accounts | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-036 (implemented) | Claim tester | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-053 (implemented) | The installation's visibility in the general settings | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-054 (implemented) | The visibility of a project | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-055 (implemented) | The visibility of a repository | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-140 (implemented) | The restricted visibility levels in the general settings | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-141 (implemented) | A level the caller cannot choose is disabled where a level is chosen | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-056 (implemented) | The external flag on the user page and the switch on the group page | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-057 (implemented) | What the UI shows of the wiki and of public content | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-042 (implemented) | Errors, conflicts and feedback | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-043 (implemented) | Secrets in the browser | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-044 (implemented) | Accessibility | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-045 (implemented) | Internationalization | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-046 (implemented) | State management with signals | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-047 (implemented) | Testing | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-051 (implemented) | Avatar and icon: where a picture is set | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-060 (implemented) | The Documentation tab of an Ansible collection | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-061 (implemented) | An entry page and a file page | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-062 (implemented) | The Contents tab | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-063 (implemented) | The Import log tab and the other tabs of the reference | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-064 (implemented) | States, the wiki check, responsiveness and tests of the documentation screens | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-065 (implemented) | One read-only address field with a joined copy button for every client address | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-066 (implemented) | The screens that show a client address use the address field | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-067 (implemented) | Three kinds of user: the plain user, the power user and the administrator | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-090 (implemented) | The grade shield | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-091 (implemented) | The grade's text and rule | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-092 (implemented) | The severity bar | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-093 (implemented) | The grade card | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-094 (implemented) | Where the grade shows | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-095 (implemented) | One search field in the top bar for every caller | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-096 (implemented) | What the opened field offers before anything is typed | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-097 (implemented) | Live suggestions while typing | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-098 (implemented) | Enter opens the results page of the main area | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-099 (implemented) | The search leads into the admin area only by an administrator's choice of a marked suggestion | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-100 (implemented) | The head of every list: the search by name, Filters and the filters that are set | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-101 (implemented) | The filters open in a drawer over the page | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-102 (implemented) | A project has its mark wherever it is listed, and an icon before a name stays on the name's first line | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-103 (implemented) | One way to write a time | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-110 (implemented) | A package's versions as one table | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-112 (implemented) | A version's vulnerabilities in one statement | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-120 (implemented) | Set up client is one page of a repository | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-121 (implemented) | The job first, the explanation after | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-122 (implemented) | The token without leaving the page | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-123 (implemented) | What each reader sees | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-124 (implemented) | Guides: the formats as tiles, a format's repositories, the guide of a class | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-125 (implemented) | The explanation reads like a page, not like a reference | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-126 (implemented) | Set up client is one action with one target and one look per place | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-127 (implemented) | The format tiles are one component | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-142 (implemented) | The members list is built like every other list | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-143 (implemented) | A grade says the same thing in every list | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-144 (implemented) | An empty repository says what fills it, and for whom | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-145 (implemented) | Nothing in a list breaks where it must not | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-146 (implemented) | One thing is written and built one way in the admin area | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-150 (implemented) | A principal is chosen from a search that shows the people it found | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-151 (implemented) | A member of a group shows its avatar, its name and its username | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-152 (implemented) | Every place that names a principal uses the field | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-158 (implemented) | The security dashboard is the auditor's page, under Your work | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-159 (implemented) | The security dashboard has one filter: the head of its list | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-163 (implemented) | A row with one action names it, a row with several has a menu | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-164 (implemented) | System status, Jobs and Backups are the tabs of one page | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-165 (implemented) | The dashboard shows the state of the backup | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-166 (implemented) | The start page is the list of projects | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-167 (implemented) | Recently opened is a folding group of the side bar of Your work | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-168 (implemented) | A side bar is made of titled blocks; Security audit is the second title of Your work's side bar | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-169 (implemented) | A repository's address stands in a field on Set up client only | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-170 (implemented) | An icon stands on the line of its label, and the renders find one that does not | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-171 (implemented) | A short thing stays on one line | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-172 (implemented) | A row reads along one line, and its actions are built like its neighbours' | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-173 (implemented) | Nothing is cut while there is room beside it, and nothing scrolls sideways | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-174 (implemented) | A list stacks its rows only where its columns do not fit, and a stacked row is dense | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-175 (implemented) | A control or an icon beside a text stands on the middle of that text's first line | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-176 (implemented) | The checks of a control's line are proven on their own pages, and the render set shows every row with a control | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-187 (implemented) | Upstream registries in the admin area | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-188 (implemented) | A well-known repository's page in the admin area | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-189 (implemented) | A well-known repository as a member of a virtual repository | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-190 (implemented) | The project `upstream` in the main area | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-191 (implemented) | A new remote repository names the central one | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-192 (implemented) | The system repositories of the project `upstream` stand apart on its page | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-194 (implemented) | The ClamAV definitions: databases, versions and what each holds | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-193 (implemented) | A system repository is set apart wherever it is shown, and nothing offers what it refuses | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-195 (implemented) | The registries of this installation in the admin area | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-196 | The object-store connections on the tab Storage of System status | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-197 | The object store on the dashboard, one line per connection | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-210 (implemented) | The Downloads button in the top bar | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-211 (implemented) | The Downloads panel: what runs | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-212 (implemented) | The Downloads panel: what finished, and Hide all | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-213 (implemented) | No view needs a reload | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-214 (implemented) | A screen speaks its own language, never the server's sentence | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-215 (implemented) | One scrollbar per page | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-216 (implemented) | A failure shows every fact of its answer | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-217 (implemented) | Every load shows the spinner the owner picked | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-218 (implemented) | A package leads with the documentation its format carries | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-221 (implemented) | A version's general properties read the same in every format | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-222 (implemented) | Every table of versions says each version's downloads, and an image's digest | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-223 (implemented) | The reading parts of the package screens are views without a session and without acts | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-224 (implemented) | A visitor without a session reads the open findings of a public repository | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-240 (implemented) | A Bastion's card: its limits, its throughput and its state | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-241 (implemented) | A Bastion's limits page | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-242 (implemented) | Usage through a Bastion | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-243 (implemented) | The addresses a Bastion connects from | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-225 (implemented) | The installation serves its own imprint and privacy notice from the chart's Markdown | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-226 (implemented) | Every screen ends with the line of the imprint and the privacy notice | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-227 (implemented) | The Bastion's application: its addresses and its shell | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-228 (implemented) | The Bastion's reads, and a bundle without a write, a session or a screen of the main installation | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-229 (implemented) | The Bastion's pages are the main installation's views | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-230 (implemented) | The Bastion's pages are rendered and their layout checked | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-231 (implemented) | The Bastion's application for search engines | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-232 (implemented) | The Bastion's pages show the documentation as the main installation's, while its switch docs is on | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-250 (implemented) | Every time stands in the form the reader chose, `26.11.2026 21:39:22 (Thu.)` by default | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-251 (implemented) | The installation's default form of a time | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-252 (implemented) | The spinner sits in the middle of what loads, and a page that loads does not scroll | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-256 (implemented) | Details on demand open on hover, focus and touch | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-267 (implemented) | Help behind an info sign | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-257 (implemented) | The scan controller and the coverage on their pages | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-262 (implemented) | Admin area › Settings › Storage is one page of the stored content | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-263 (implemented) | The sections Connections and Availability | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-264 (implemented) | The section Encryption | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-265 (implemented) | The sections Integrity and Problems | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-266 (implemented) | The dashboard's card Storage is the page's summary | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-268 (implemented) | A fixed value names the Helm configuration | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-269 (implemented) | Every list of things a client fetches offers its command | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-270 (implemented) | A control fixed by the Helm configuration is offered unavailable, its reason its tooltip | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-271 (implemented) | A repository says where it is distributed | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-272 (implemented) | A text the product writes is shown in the reader's language | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-273 (implemented) | A Bastion's project view | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-274 (implemented) | A Bastion with hidden repositories | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-275 (implemented) | A list's description is bounded and opens downward, and the name takes only the room the other columns leave | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-276 (implemented) | The documentation's illustrations stay current | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-277 (implemented) | Tables stacked on one page share the column lines they agree on | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-278 (implemented) | Share by link | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-279 (implemented) | The CI view | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-280 (implemented) | Connected accounts | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-281 (implemented) | Picking a pipeline at the provider | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-283 (implemented) | A hash is a detail | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-284 (implemented) | The user's Ollama keys | P2 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-287 (implemented) | A model is shown as a model | P2 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-288 (implemented) | A connection test shows its stages | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-220 (implemented) | The page of a name: a namespace, a scope or a path prefix, in every format that has one | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-290 (implemented) | The signing keys panel | P2 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-291 (implemented) | The index panel | P2 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-292 (implemented) | The repository list stays a table longer, and its cards are compact | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-293 (implemented) | Two themes, Cold and Warm, are colours only, and every reader picks theirs | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-294 (implemented) | The installation's theme, Warm unless set | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-299 (implemented) | A failed download from a remote says why, with its technical details on demand | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-300 (implemented) | A bare number says what it is | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-301 (implemented) | The crop dialog | MVP | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-UI-14180 (implemented) | No text changes the order in which a page shows it | P1 | [api-and-ui.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/api-and-ui.md) |
| R-ARCH-037 (implemented) | The scan listener of `packages` | P1 | [architecture.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) |
| R-ARCH-003 (implemented) | Go module and package layout | MVP | [architecture.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) |
| R-ARCH-004 (implemented) | Angular workspace layout | MVP | [architecture.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) |
| R-ARCH-007 (implemented) | One origin for UI and package content | MVP | [architecture.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) |
| R-ARCH-029 | Optional separate content origin | P1 | [architecture.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) |
| R-ARCH-031 (implemented) | Valkey client, Sentinel discovery, TLS, ACL and degradation | MVP | [architecture.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) |
| R-ARCH-034 (implemented) | Cluster-wide rate-limit counters | MVP | [architecture.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) |
| R-ARCH-023 (implemented) | Error model | MVP | [architecture.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) |
| R-ARCH-039 (implemented) | Each release publishes its documentation as a container of its own | P1 | [architecture.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) |
| R-ARCH-027 (implemented) | Performance targets | MVP | [architecture.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) |
| R-ARCH-028 (implemented) | Resource limits for untrusted package content | MVP | [architecture.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/architecture.md) |
| R-AUTHZ-030 (implemented) | Internal subjects and external users | MVP | [authorization.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) |
| R-AUTHZ-034 (implemented) | The wiki of a repository | MVP | [authorization.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) |
| R-AUTHZ-036 (implemented) | Visibility changes: operations, audit, journal and propagation | MVP | [authorization.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) |
| R-AUTHZ-037 (implemented) | Restricted visibility levels | MVP | [authorization.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) |
| R-AUTHZ-038 (implemented) | The order in which a level is refused | MVP | [authorization.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) |
| R-AUTHZ-018 (implemented) | Package ownership | MVP | [authorization.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) |
| R-AUTHZ-019 (implemented) | Package ownership API | MVP | [authorization.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) |
| R-AUTHZ-020 (implemented) | Shared ownership domains | P1 | [authorization.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) |
| R-AUTHZ-028 (implemented) | Compiled grant index and invalidation across replicas | MVP | [authorization.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) |
| R-AUTHZ-032 (implemented) | Seeing one's own permission change on any replica | MVP | [authorization.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) |
| R-AUTHZ-029 (implemented) | Audit of authorization decisions | MVP | [authorization.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) |
| R-AUTHZ-031 (implemented) | Revocation journal entries and the narrowing comparator | MVP | [authorization.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) |
| R-AUTHZ-041 (implemented) | The built-in project `upstream` in the permission model | MVP | [authorization.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) |
| R-AUTHZ-043 (implemented) | A Bastion's distribution is a ceiling of every decision through it | P1 | [authorization.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) |
| R-AUTHZ-044 (implemented) | The link subject reads one file | P1 | [authorization.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) |
| R-AUTHZ-045 (implemented) | A grant that narrows a Debian, RPM or apk repository by package says that its clients get no index | P1 | [authorization.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/authorization.md) |
| R-BAK-004 (implemented) | Table registry and export classes | MVP | [backup-and-restore.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) |
| R-BAK-007 (implemented) | Garbage-collection hold | MVP | [backup-and-restore.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) |
| R-BAK-022 (implemented) | State a restore rebuilds or invalidates | MVP | [backup-and-restore.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) |
| R-BAK-024 (implemented) | Revocation journal replay after a restore | MVP | [backup-and-restore.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) |
| R-BAK-030 (implemented) | Backup and restore with several object-store connections | P1 | [backup-and-restore.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) |
| R-BAK-031 (implemented) | Backup and restore of encrypted connections | P1 | [backup-and-restore.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) |
| R-BAK-032 (implemented) | The pool's keys, their record and the re-pool | P1 | [backup-and-restore.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) |
| R-BAK-027 (implemented) | Client-side encryption of the database files | P1 | [backup-and-restore.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) |
| R-BAK-033 (implemented) | A backup is signed with a key the target never holds | P1 | [backup-and-restore.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) |
| R-BAK-034 (implemented) | No reader uses a manifest before its signature was judged | P1 | [backup-and-restore.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) |
| R-BAK-035 (implemented) | Restoring a backup no trusted key signed | P1 | [backup-and-restore.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) |
| R-BAK-036 (implemented) | Quader makes the signing key | P1 | [backup-and-restore.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/backup-and-restore.md) |
| R-BAS-007 (implemented) | Bastions in the main installation's screen, client setup and manual | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-009 (implemented) | The interface version | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-014 (implemented) | Writes through a Bastion are refused by the main installation | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-017 (implemented) | The real client and the Bastion's host at the main installation | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-018 (implemented) | Request classification at the Bastion | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-019 (implemented) | Credentials at the Bastion | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-020 (implemented) | Answers and their validity | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-024 (implemented) | Negative cache | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-025 (implemented) | Concurrency budget towards the main installation and collapsed misses | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-026 (implemented) | Applying the revocation feed | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-027 (implemented) | The main installation unreachable: grace period, then nothing | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-028 (implemented) | Interface version mismatch at the Bastion | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-029 (implemented) | Responses of the Bastion's own | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-030 (implemented) | Cache backends | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-031 (implemented) | Size, eviction by last access and sweeps | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-089 (implemented) | The cache stays below its size between sweeps | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-032 (implemented) | Integrity of cached content | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-061 (implemented) | The cache encrypted in the stored format | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-033 (implemented) | Routing by path for local volumes | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-034 (implemented) | Optional Valkey | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-136 (implemented) | A Bastion never uses the main installation's Valkey | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-137 (implemented) | A replica reports whether its limits are shared, and the card shows it | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-035 (implemented) | Per-address rate limits | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-036 (implemented) | Failed-authentication timeout | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-037 (implemented) | Blocking of flooding addresses and the shared block list | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-038 (implemented) | The coarse per-address limit at HAProxy Ingress | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-092 (implemented) | The built-in figures hold one normal command of every client | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-040 (implemented) | Metrics | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-090 (implemented) | The bytes between a Bastion and the main installation are counted | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-041 (implemented) | PrometheusRule | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-042 (implemented) | Logs, traces and redaction | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-043 (implemented) | Startup, readiness and drains | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-044 (implemented) | TLS on every connection of the Bastion | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-047 (implemented) | Network policy | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-048 (implemented) | Integration suite against an in-process main installation | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-049 (implemented) | End-to-end suite on kind with npm and NuGet | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-054 (implemented) | Large artifacts | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-141 (implemented) | RPM through a Bastion | P2 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-056 (implemented) | The ClamAV definitions through a Bastion | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-057 (implemented) | Format facts at the Bastion: the handshake's format table and bound hosts | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-058 (implemented) | What a format owes a Bastion, and kit check 19 | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-091 (implemented) | The longest wait a format's client is told, and the interface version 7 | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-060 (implemented) | Tests of the feature and what they cost | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-070 (implemented) | The handover per blob: a link and a data key per released blob | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-071 (implemented) | The switch: per registration at the main installation, off by default | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-072 (implemented) | The Bastion offers to take a handover on a miss | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-073 (implemented) | The handover answer and the interface version 6 | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-074 (implemented) | The direct read and its verification | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-075 (implemented) | A direct read that fails | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-076 (implemented) | The data key at the Bastion: held for one read, written nowhere | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-077 (implemented) | A blob withdrawn while its link lives | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-078 (implemented) | The operator's side: the charts, the admin area, the manual and the egress | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-079 | Tests of the handover and what they cost | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-080 (implemented) | Read shapes per package at the decision point | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-081 (implemented) | The package of a response | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-082 (implemented) | The marking per package | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-083 (implemented) | The check per package | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-084 (implemented) | Package answers at the Bastion | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-085 (implemented) | Serving per package | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-086 (implemented) | What a format owes: kit check 21 | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-087 (implemented) | The interface version | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-088 | Tests and what they cost | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-094 (implemented) | What an anonymous request may cause at the main installation | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-095 (implemented) | Writes are refused by the Bastion itself | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-097 (implemented) | The throughput between the main installation and a Bastion | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-098 (implemented) | The cache protects what was served twice | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-099 (implemented) | A Bastion names nothing of the main installation | MVP | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-114 (implemented) | A forward's problems name nothing of the main installation | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-115 (implemented) | A registry token a Bastion relays names nothing of the main installation | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-100 (implemented) | A Bastion's own imprint and privacy notice from its chart | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-101 (implemented) | The catalogue's routes: a change list, documents and the public set | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-102 (implemented) | The switches gui and docs | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-103 (implemented) | The grammar of a document's path | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-104 (implemented) | The builder renders the anonymous answers on the Bastion's base URL | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-105 (implemented) | When the builder runs: triggers, the hourly reconciliation by fingerprints | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-106 (implemented) | The strip: no internal identity, no infrastructure, no time of a check | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-107 (implemented) | Links on the Bastion's base URL and its data path | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-108 (implemented) | The catalogue's tables: derived, deduplicated, and a reset after a restore | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-109 (implemented) | The sync: the change list, the documents by batch, verified, and one replica of a shared bucket | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-110 (implemented) | The store: a tree of the cache backend with a share of its own, a signed state, a sweep | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-111 (implemented) | The age: confirmedAt, serving on without the main installation, a restart with and without a kept state | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-112 (implemented) | The switches and the feed's hooks | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-113 (implemented) | The reader | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-116 (implemented) | The web interface is a bundle of the Bastion's own, mounted before the engine, that reaches nothing behind the Bastion | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-117 (implemented) | The web interface's state, headers and request class | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-118 (implemented) | The data a page reads: the main installation's shapes below `/ui/data/v1/` | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-119 (implemented) | The Bastion's bundle is built, checked and embedded beside the main installation's | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-120 (implemented) | No page of the Bastion names the main installation | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-121 (implemented) | A page's head and text for a reader that runs no script | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-122 (implemented) | `robots.txt` and the sitemap at the host's root | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-123 (implemented) | A page's address over the limit of the class gui is a page in the Bastion's shape | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-124 (implemented) | The documentation travels in the catalogue only with docs on and a public wiki, with the words of the main installation's search | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-125 (implemented) | The documentation is searched at the Bastion: a version in the browser, across packages at the Bastion | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-126 (implemented) | The pages show the documentation while docs is on, and lead with it | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-128 (implemented) | The interface version 10: a package's grade per version, the projects' names and the installation's form of a time | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-129 (implemented) | The page Set up client at the Bastion | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-130 (implemented) | The catalogue of the project view: the indexes per project and repository, an image's list by content, the set-ups of every holder | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-131 (implemented) | Hide repositories | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-132 (implemented) | A crawler finds the project view | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-134 (implemented) | What a Bastion may distribute: the administrator's projects and the owner's choice | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-135 (implemented) | A pair of deployments under one registration | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-138 (implemented) | The deployments of one registration share its ceiling, slots and throughput | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-139 (implemented) | A Bastion serves a link to one file and refuses it as the main installation does | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-140 (implemented) | A Bastion's cache hits count as downloads at the main installation | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-BAS-9350 (implemented) | The main installation notices what no Bastion does | P1 | [bastion.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/bastion.md) |
| R-CI-029 (implemented) | CI state across replicas, Valkey outages and restores | MVP | [ci-federation.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) |
| R-CI-030 (implemented) | Background tasks of the CI exchange | MVP | [ci-federation.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) |
| R-CI-032 (implemented) | Writes where the CI system asserts no protection | MVP | [ci-federation.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) |
| R-CI-033 (implemented) | Bitbucket Pipelines as a CI issuer | MVP | [ci-federation.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) |
| R-CI-036 (implemented) | The CI view: every mapping by pipeline and by repository, with its effective grants | P1 | [ci-federation.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) |
| R-CI-037 (implemented) | Provider connections | P1 | [ci-federation.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) |
| R-CI-038 (implemented) | Picking a pipeline at the provider | P1 | [ci-federation.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) |
| R-CI-039 (implemented) | Every job of an issuer reads | P1 | [ci-federation.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) |
| R-CI-040 (implemented) | A pipeline an administrator chooses provisions the installation | P1 | [ci-federation.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) |
| R-CI-041 (implemented) | A project's Owner chooses a pipeline that provisions the project | P1 | [ci-federation.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ci-federation.md) |
| R-EP-002 (implemented) | Endpoint identity comes from the listener | MVP | [endpoints.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/endpoints.md) |
| R-EP-004 (implemented) | TLS on endpoint listeners: certificates by SNI, wildcard certificates, reload | MVP | [endpoints.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/endpoints.md) |
| R-EP-006 (implemented) | Host-root binding: the reserved mechanism | MVP | [endpoints.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/endpoints.md) |
| R-EP-022 (implemented) | The `/v2/` of a host bound to a repository of a format that declares it | P2 | [endpoints.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/endpoints.md) |
| R-EP-010 (implemented) | Accepted credentials per endpoint | MVP | [endpoints.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/endpoints.md) |
| R-EP-021 (implemented) | Download grant: a token's short-lived URL for a client that sends no credential | P2 | [endpoints.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/endpoints.md) |
| R-EP-023 (implemented) | A grant for a registry token's request, with a route's own life | P2 | [endpoints.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/endpoints.md) |
| R-EP-012 (implemented) | Exposure rules: model, validation and storage | MVP | [endpoints.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/endpoints.md) |
| R-EP-014 (implemented) | Exposure on raw files, listings and the management API | MVP | [endpoints.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/endpoints.md) |
| R-EP-016 (implemented) | Endpoint and exposure management API | MVP | [endpoints.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/endpoints.md) |
| R-EP-017 (implemented) | Endpoint administration screen | MVP | [endpoints.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/endpoints.md) |
| R-EP-018 (implemented) | Package metadata on an endpoint: filtering, URLs and cache keys | MVP | [endpoints.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/endpoints.md) |
| R-EP-019 (implemented) | Cache-fill policy per endpoint | MVP | [endpoints.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/endpoints.md) |
| R-EP-020 (implemented) | Exposure changes in the revocation journal | MVP | [endpoints.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/endpoints.md) |
| R-APK-11560 (implemented) | The scripts a package runs as root are named on its version's page and shown as text | P1 | [formats/alpine.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/alpine.md) |
| R-APK-023 (implemented) | Advisories from OSV's `Alpine` | P2 | [formats/alpine.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/alpine.md) |
| R-APK-024 (implemented) | Signatures: a v2 package's signature, the indexes' keys, the gate | P2 | [formats/alpine.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/alpine.md) |
| R-APK-025 (implemented) | Exposure, cleanup, quotas, malware, the Bastion | P2 | [formats/alpine.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/alpine.md) |
| R-APK-026 (implemented) | Test suites and their cost | P2 | [formats/alpine.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/alpine.md) |
| R-ANS-027 (implemented) | Import of the content of an existing Galaxy | P1 | [formats/ansible.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) |
| R-ANS-028 (implemented) | Ansible on n replicas, without Valkey and during a drain | P1 | [formats/ansible.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) |
| R-ANS-029 (implemented) | Ansible data in backups and restores | P1 | [formats/ansible.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) |
| R-ANS-030 (implemented) | Audit events and metrics | P1 | [formats/ansible.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) |
| R-ANS-031 (implemented) | Limits for untrusted content | P1 | [formats/ansible.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) |
| R-ANS-032 (implemented) | Test suites | P1 | [formats/ansible.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) |
| R-ANS-033 (implemented) | The documentation of a collection version: what Quader keeps, per class | P1 | [formats/ansible.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) |
| R-ANS-034 (implemented) | Generating the documentation of a local publish | P1 | [formats/ansible.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) |
| R-ANS-035 (implemented) | The documentation as a protocol document, per class | P1 | [formats/ansible.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) |
| R-ANS-036 (implemented) | The documentation operations of the screens, their rendering and the search | P1 | [formats/ansible.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) |
| R-ANS-037 (implemented) | The documentation is wiki content: which routes, documents and fields the wiki check gates | P1 | [formats/ansible.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) |
| R-ANS-038 (implemented) | Tests of the documentation: unit and integration | P1 | [formats/ansible.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) |
| R-ANS-039 (implemented) | Rendering and sanitizing: Markdown, HTML and the Ansible markup | P1 | [formats/ansible.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) |
| R-ANS-040 (implemented) | A mirror keeps the documentation of the versions it keeps | P1 | [formats/ansible.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) |
| R-ANS-041 (implemented) | A virtual repository shows the winner's documentation | P1 | [formats/ansible.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) |
| R-ANS-042 (implemented) | The job that fetches a remote's documentation | P1 | [formats/ansible.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) |
| R-ANS-043 (implemented) | Storage and bounds of the documentation | P1 | [formats/ansible.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) |
| R-ANS-044 (implemented) | Reindex, restore and the generator version | P1 | [formats/ansible.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) |
| R-ANS-045 (implemented) | Metrics and audit of the documentation | P1 | [formats/ansible.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) |
| R-ANS-046 (implemented) | End-to-end rows per class | P1 | [formats/ansible.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) |
| R-ANS-047 (implemented) | The upstream catalogue and the delivery rules of an Ansible Galaxy remote | P1 | [formats/ansible.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) |
| R-ANS-048 (implemented) | Links and anchors in the documentation | P1 | [formats/ansible.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) |
| R-ANS-049 (implemented) | Plugin configuration and the collection behind a version number | P1 | [formats/ansible.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) |
| R-ANS-050 (implemented) | The page's contents, highlighted examples, and the sections of filter, test and lookup plugins | P1 | [formats/ansible.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) |
| R-ANS-051 (implemented) | Fragments of the same collection are merged | P1 | [formats/ansible.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) |
| R-ANS-052 (implemented) | A role's argument specs | P1 | [formats/ansible.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) |
| R-ANS-053 (implemented) | The changelog of a version | P1 | [formats/ansible.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) |
| R-ANS-060 (implemented) | A collection is deprecated as a whole | P1 | [formats/ansible.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) |
| R-ANS-057 (implemented) | Collections are found by namespace, tags and description, ranked, filtered by namespace and signature | P1 | [formats/ansible.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) |
| R-ANS-058 (implemented) | The documentation is searched across collections | P1 | [formats/ansible.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) |
| R-ANS-062 (implemented) | The import warns of a missing changelog, README, requires_ansible and licence | P1 | [formats/ansible.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) |
| R-ANS-063 (implemented) | An entry takes over the fragments of other collections | P1 | [formats/ansible.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ansible.md) |
| R-CARGO-013 (implemented) | Deleting, restoring and copying a version | P2 | [formats/cargo.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cargo.md) |
| R-CARGO-024 (implemented) | Advisories, the runtime, dependencies, cleanup, quotas and malware | P2 | [formats/cargo.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cargo.md) |
| R-CARGO-025 (implemented) | Endpoint exposure | P2 | [formats/cargo.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cargo.md) |
| R-CARGO-026 | Signatures and the Bastion | P2 | [formats/cargo.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cargo.md) |
| R-CARGO-027 | Test suites and their cost | P2 | [formats/cargo.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cargo.md) |
| R-CLAMAV-001 (implemented) | The format `clamav` and its descriptor | P1 | [formats/clamav.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/clamav.md) |
| R-CLAMAV-002 (implemented) | Packages, versions and the layout | P1 | [formats/clamav.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/clamav.md) |
| R-CLAMAV-003 (implemented) | What a version shows | P1 | [formats/clamav.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/clamav.md) |
| R-CLAMAV-004 (implemented) | The routes a stock `freshclam` asks | P1 | [formats/clamav.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/clamav.md) |
| R-CLAMAV-005 (implemented) | Answers a `freshclam` can live with: never `403` and never `429` | P1 | [formats/clamav.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/clamav.md) |
| R-CLAMAV-006 (implemented) | Setting up a ClamAV installation | P1 | [formats/clamav.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/clamav.md) |
| R-CLAMAV-010 (implemented) | A ClamAV installation admitted by its client certificate | P1 | [formats/clamav.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/clamav.md) |
| R-CLAMAV-007 (implemented) | The package view | P1 | [formats/clamav.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/clamav.md) |
| R-CLAMAV-008 (implemented) | What the format leaves out | P1 | [formats/clamav.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/clamav.md) |
| R-CLAMAV-009 (implemented) | The tests and what they cost | P1 | [formats/clamav.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/clamav.md) |
| R-COMPOSER-012 (implemented) | Abandoned packages | P2 | [formats/composer.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/composer.md) |
| R-COMPOSER-013 (implemented) | Deleting, restoring, copying and moving a version | P2 | [formats/composer.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/composer.md) |
| R-COMPOSER-021 (implemented) | Security advisories answered by Quader | P2 | [formats/composer.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/composer.md) |
| R-COMPOSER-026 (implemented) | Advisory matching, the runtime, dependencies, cleanup, quotas and malware | P2 | [formats/composer.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/composer.md) |
| R-COMPOSER-027 (implemented) | Endpoint exposure | P2 | [formats/composer.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/composer.md) |
| R-COMPOSER-028 | Signatures and the Bastion | P2 | [formats/composer.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/composer.md) |
| R-COMPOSER-029 | Test suites and their cost | P2 | [formats/composer.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/composer.md) |
| R-CONAN-027 (implemented) | Recipe facts, dependencies, cleanup, quotas, malware; no advisories and no runtime | P2 | [formats/conan.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conan.md) |
| R-CONAN-028 (implemented) | Endpoint exposure | P2 | [formats/conan.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conan.md) |
| R-CONAN-029 (implemented) | Signatures and the Bastion | P2 | [formats/conan.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conan.md) |
| R-CONAN-030 | Test suites and their cost | P2 | [formats/conan.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conan.md) |
| R-CONDA-11570 (implemented) | The link scripts a package runs are named on its version's page and shown as text | P1 | [formats/conda.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) |
| R-CONDA-023 (implemented) | Advisories, the runtime, dependencies, cleanup, quotas and malware | P2 | [formats/conda.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) |
| R-CONDA-024 | Signatures and the Bastion | P2 | [formats/conda.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) |
| R-CONDA-025 (implemented) | Test suites and their cost | P2 | [formats/conda.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/conda.md) |
| R-CRAN-007 (implemented) | Errors | P2 | [formats/cran.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md) |
| R-CRAN-026 (implemented) | Endpoint exposure | P2 | [formats/cran.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md) |
| R-CRAN-027 (implemented) | Signatures and the Bastion | P2 | [formats/cran.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md) |
| R-CRAN-028 (implemented) | Test suites and their cost | P2 | [formats/cran.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/cran.md) |
| R-DEB-004 (implemented) | Permissions per operation | P2 | [formats/debian.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) |
| R-DEB-005 | Errors and response headers | P2 | [formats/debian.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) |
| R-DEB-024 (implemented) | Mirror settings of a Debian remote | P2 | [formats/debian.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) |
| R-DEB-037 (implemented) | A package file a remote cached is described by its control paragraph | P1 | [formats/debian.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) |
| R-DEB-039 (implemented) | A package file's changelog, copyright and file list are read from its data archive, under bounds | P1 | [formats/debian.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) |
| R-DEB-3980 (implemented) | The scripts a package runs as root are named on its version's page and shown as text | P1 | [formats/debian.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) |
| R-DEB-031 | Debian on n replicas, without Valkey and during a drain | P2 | [formats/debian.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) |
| R-DEB-032 (implemented) | Debian data in backups and restores | P2 | [formats/debian.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) |
| R-DEB-033 | Audit events and metrics | P2 | [formats/debian.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) |
| R-DEB-034 (implemented) | Limits for untrusted content | P2 | [formats/debian.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) |
| R-DEB-035 (implemented) | Test suites | P2 | [formats/debian.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) |
| R-DEB-036 (implemented) | The upstream catalogue and the delivery rules of a Debian remote | P1 | [formats/debian.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/debian.md) |
| R-GENERIC-018 (implemented) | An unlisted repository: a file opens by its address and nothing lists it | P1 | [formats/generic.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) |
| R-GENERIC-019 | Checksum files beside a file | P1 | [formats/generic.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) |
| R-GENERIC-033 (implemented) | Remote: private addresses only with an administrator's flag | P1 | [formats/generic.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) |
| R-GENERIC-032 (implemented) | Test suites and their cost | P1 | [formats/generic.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/generic.md) |
| R-GO-020 (implemented) | Advisories, the runtime, dependencies, cleanup, quotas and malware | P1 | [formats/go.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/go.md) |
| R-GO-021 (implemented) | Endpoint exposure | P1 | [formats/go.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/go.md) |
| R-GO-022 (implemented) | Signatures and the Bastion | P1 | [formats/go.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/go.md) |
| R-GO-023 (implemented) | Test suites and their cost | P1 | [formats/go.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/go.md) |
| R-HELM-023 (implemented) | Provenance, receipt attestations and the Bastion | P1 | [formats/helm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/helm.md) |
| R-HELM-024 (implemented) | Test suites and their cost | P1 | [formats/helm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/helm.md) |
| R-HEX-003 (implemented) | Package names, versions and requirements | P2 | [formats/hex.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/hex.md) |
| R-HEX-008 (implemented) | Errors and the API's term format | P2 | [formats/hex.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/hex.md) |
| R-HEX-010 (implemented) | Publishing with `mix hex.publish` | P2 | [formats/hex.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/hex.md) |
| R-HEX-013 (implemented) | Documentation tarballs | P2 | [formats/hex.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/hex.md) |
| R-HEX-014 (implemented) | Revert, retirement, removal and copies | P2 | [formats/hex.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/hex.md) |
| R-HEX-015 (implemented) | The package's information and the caller | P2 | [formats/hex.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/hex.md) |
| R-HEX-020 (implemented) | Virtual: publishes go to the deploy target | P2 | [formats/hex.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/hex.md) |
| R-HEX-023 (implemented) | The screens of a Hex repository | P2 | [formats/hex.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/hex.md) |
| R-HEX-024 (implemented) | Advisories, dependencies, cleanup, quotas, malware; no runtime | P2 | [formats/hex.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/hex.md) |
| R-HEX-026 (implemented) | Signatures and the Bastion | P2 | [formats/hex.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/hex.md) |
| R-HEX-027 (implemented) | Test suites and their cost | P2 | [formats/hex.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/hex.md) |
| R-HF-015 (implemented) | Replicas, backups, audit and metrics | P2 | [formats/huggingface.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) |
| R-HF-016 (implemented) | Limits for untrusted content | P2 | [formats/huggingface.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) |
| R-HF-017 (implemented) | Test suites | P2 | [formats/huggingface.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) |
| R-HF-018 (implemented) | The model card is the README of its commit | P2 | [formats/huggingface.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) |
| R-HF-019 (implemented) | The facts of the card on the plain path | P2 | [formats/huggingface.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) |
| R-HF-038 (implemented) | Limits for untrusted uploads | P2 | [formats/huggingface.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) |
| R-HF-039 (implemented) | The test suites of L3 | P2 | [formats/huggingface.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) |
| R-HF-047 (implemented) | The dataset card and its facts | P2 | [formats/huggingface.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) |
| R-HF-048 (implemented) | The upstream catalogue's datasets | P2 | [formats/huggingface.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) |
| R-HF-051 (implemented) | The tests of datasets | P2 | [formats/huggingface.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/huggingface.md) |
| R-MVN-026 (implemented) | Tests and what they cost | P1 | [formats/maven.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) |
| R-MVN-029 (implemented) | A remote reads an sbt plugin's legacy file names | P2 | [formats/maven.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) |
| R-MVN-031 (implemented) | sbt's tests and what they cost | P2 | [formats/maven.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/maven.md) |
| R-NPM-026 (implemented) | Versions removed upstream | MVP | [formats/npm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) |
| R-NPM-050 (implemented) | A version a remote cached is described as a published one | P1 | [formats/npm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) |
| R-NPM-051 (implemented) | The README of a version is stored from its tarball | P1 | [formats/npm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) |
| R-NPM-044 (implemented) | npm audit events and metrics | MVP | [formats/npm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) |
| R-NPM-046 (implemented) | npm across replicas: no state between requests, Valkey degradation, drain | MVP | [formats/npm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) |
| R-NPM-047 (implemented) | npm data in backups and restores | MVP | [formats/npm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) |
| R-NPM-048 (implemented) | npm documents on an endpoint with exposure rules | MVP | [formats/npm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) |
| R-NPM-049 (implemented) | The upstream catalogue and the delivery rules of an npm remote | P1 | [formats/npm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/npm.md) |
| R-NUGET-027 (implemented) | Acceptance test suite | MVP | [formats/nuget.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) |
| R-NUGET-028 (implemented) | Audit events and metrics for NuGet | MVP | [formats/nuget.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) |
| R-NUGET-030 (implemented) | NuGet on interchangeable replicas (INV-18) | MVP | [formats/nuget.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) |
| R-NUGET-031 (implemented) | Valkey unavailable or emptied | MVP | [formats/nuget.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) |
| R-NUGET-032 (implemented) | Pushes and deletes across drains, restarts and client retries | MVP | [formats/nuget.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) |
| R-NUGET-033 (implemented) | NuGet data in backups and restores | MVP | [formats/nuget.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) |
| R-NUGET-034 (implemented) | NuGet documents on an endpoint with exposure rules | MVP | [formats/nuget.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) |
| R-NUGET-035 (implemented) | The upstream catalogue and the delivery rules of a NuGet remote | P1 | [formats/nuget.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) |
| R-NUGET-036 (implemented) | A version is deprecated with reasons, a message and an alternate package | P1 | [formats/nuget.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) |
| R-NUGET-037 (implemented) | The install forms of nuget.org, by package type | P1 | [formats/nuget.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) |
| R-NUGET-038 (implemented) | The icon, the licence file, the frameworks, the symbols, the revision and the release notes on a version's page | P1 | [formats/nuget.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) |
| R-NUGET-039 (implemented) | What a build, a compile or an install runs of a package is said on its page | P1 | [formats/nuget.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) |
| R-NUGET-051 (implemented) | Advisories for the packages of the PowerShell Gallery and Chocolatey | P2 | [formats/nuget.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/nuget.md) |
| R-OCI-026 (implemented) | Mirror settings of an OCI remote | P1 | [formats/oci.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) |
| R-OCI-032 (implemented) | OCI on n replicas, without Valkey and during a drain | P1 | [formats/oci.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) |
| R-OCI-033 (implemented) | OCI data in backups and restores | P1 | [formats/oci.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) |
| R-OCI-034 (implemented) | Audit events and metrics | P1 | [formats/oci.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) |
| R-OCI-035 (implemented) | Test suites | P1 | [formats/oci.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) |
| R-OCI-036 (implemented) | The tags of a remote repository on the package screens | P1 | [formats/oci.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) |
| R-OCI-037 (implemented) | Scan tokens: the registry token of the image scanning's pull | P1 | [formats/oci.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) |
| R-OCI-038 (implemented) | The upstream catalogue and the delivery rules of an OCI remote | P1 | [formats/oci.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) |
| R-OCI-039 (implemented) | The description, the licence and the links from annotations and labels | P1 | [formats/oci.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) |
| R-OCI-041 (implemented) | The version page's head, the commands and the files of an image | P1 | [formats/oci.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) |
| R-OCI-047 (implemented) | What a model is, and that it is no image | P1 | [formats/oci.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) |
| R-OCI-048 (implemented) | A model's facts | P2 | [formats/oci.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) |
| R-OCI-049 (implemented) | A model's files are named by their path or their role | P2 | [formats/oci.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) |
| R-OCI-051 (implemented) | Large layers | P2 | [formats/oci.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) |
| R-OCI-052 (implemented) | The model clients' tests | P2 | [formats/oci.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) |
| R-OCI-055 (implemented) | An attachment tag that only grows moves with deploy | P1 | [formats/oci.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) |
| R-OCI-057 (implemented) | The exposure rules of the format | P1 | [formats/oci.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) |
| R-OCI-043 (implemented) | The registry root's services for the format bound to a host | P2 | [formats/oci.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/oci.md) |
| R-OLL-001 (implemented) | The format `ollama`, its classes and where a client reaches a repository | P2 | [formats/ollama.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ollama.md) |
| R-OLL-002 (implemented) | Names, tags and digests | P2 | [formats/ollama.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ollama.md) |
| R-OLL-003 (implemented) | The routes a repository answers, and its error shape | P2 | [formats/ollama.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ollama.md) |
| R-OLL-004 (implemented) | Manifests and model lists | P2 | [formats/ollama.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ollama.md) |
| R-OLL-005 (implemented) | Storage layout, packages and the format's tables | P2 | [formats/ollama.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ollama.md) |
| R-OLL-006 (implemented) | The token handshake on a bound host | P2 | [formats/ollama.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ollama.md) |
| R-OLL-007 (implemented) | Pulling a blob: its size, its body and the URL its parts read | P2 | [formats/ollama.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ollama.md) |
| R-OLL-008 (implemented) | Pushing blobs: the GGUF path, the tensor path and mounts | P2 | [formats/ollama.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ollama.md) |
| R-OLL-009 (implemented) | Pushing manifests, tags and model lists | P2 | [formats/ollama.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ollama.md) |
| R-OLL-010 (implemented) | Large models: what bounds a push and a fill | P2 | [formats/ollama.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ollama.md) |
| R-OLL-011 (implemented) | Remote repository: upstreams, presets and the remote's own key | P2 | [formats/ollama.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ollama.md) |
| R-OLL-012 (implemented) | Remote repository: manifests and lists by tag | P2 | [formats/ollama.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ollama.md) |
| R-OLL-013 (implemented) | Remote repository: blobs | P2 | [formats/ollama.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ollama.md) |
| R-OLL-014 (implemented) | The Ollama view of Hugging Face | P2 | [formats/ollama.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ollama.md) |
| R-OLL-015 (implemented) | Virtual repository: resolution and pushes | P2 | [formats/ollama.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ollama.md) |
| R-OLL-016 (implemented) | The upstream catalogue, probes and what one download is | P2 | [formats/ollama.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ollama.md) |
| R-OLL-017 (implemented) | Scans: the malware gate and the model check, never the image scanner | P2 | [formats/ollama.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ollama.md) |
| R-OLL-018 (implemented) | A model on the package screens | P2 | [formats/ollama.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ollama.md) |
| R-OLL-019 (implemented) | Client setup: the snippets and the guide | P2 | [formats/ollama.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ollama.md) |
| R-OLL-020 (implemented) | Deletion, and Ollama data in backups and restores | P2 | [formats/ollama.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ollama.md) |
| R-OLL-021 (implemented) | Test suites and their cost | P2 | [formats/ollama.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/ollama.md) |
| R-PYPI-012 (implemented) | Deleting, and yanking a version | P1 | [formats/pypi.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) |
| R-PYPI-015 (implemented) | Remote: delivery rules, the shadowing check and the account | P1 | [formats/pypi.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) |
| R-PYPI-016 (implemented) | Remote: a mirror of named projects or of the upstream's list | P1 | [formats/pypi.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) |
| R-PYPI-023 (implemented) | Vulnerabilities, the Python runtime, dependencies and cleanup | P1 | [formats/pypi.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) |
| R-PYPI-024 (implemented) | Signatures, receipt attestations and the Bastion | P1 | [formats/pypi.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) |
| R-PYPI-025 (implemented) | Test suites and their cost | P1 | [formats/pypi.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/pypi.md) |
| R-RPM-003 (implemented) | An RPM file and what Quader reads of it | P2 | [formats/rpm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) |
| R-RPM-004 (implemented) | Names, versions and architectures | P2 | [formats/rpm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) |
| R-RPM-010 (implemented) | A package once | P2 | [formats/rpm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) |
| R-RPM-013 (implemented) | Deleting a package | P2 | [formats/rpm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) |
| R-RPM-014 (implemented) | What a repository serves | P2 | [formats/rpm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) |
| R-RPM-017 (implemented) | Remote: the upstream's metadata signature | P2 | [formats/rpm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) |
| R-RPM-018 (implemented) | Remote: presets, the connection test, the probe, shadowing | P2 | [formats/rpm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) |
| R-RPM-022 (implemented) | Virtual: uploads go to the deploy target | P2 | [formats/rpm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) |
| R-RPM-026 (implemented) | The screens of an RPM repository | P2 | [formats/rpm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) |
| R-RPM-8530 (implemented) | The scripts a package runs as root are named on its version's page and shown as text | P1 | [formats/rpm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) |
| R-RPM-027 (implemented) | Advisories | P2 | [formats/rpm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) |
| R-RPM-028 | Malware, quotas, cleanup and dependencies | P2 | [formats/rpm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) |
| R-RPM-029 (implemented) | Endpoint exposure | P2 | [formats/rpm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) |
| R-RPM-030 (implemented) | Signatures of packages and the gate | P2 | [formats/rpm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) |
| R-RPM-031 | The Bastion | P2 | [formats/rpm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) |
| R-RPM-032 (implemented) | Test suites and their cost | P2 | [formats/rpm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/rpm.md) |
| R-TF-010 (implemented) | Actions, errors and headers | P2 | [formats/terraform.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/terraform.md) |
| R-TF-014 (implemented) | The test suites | P2 | [formats/terraform.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/terraform.md) |
| R-TF-022 (implemented) | What a module documents: its README, its inputs and outputs, its submodules and examples | P2 | [formats/terraform.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/terraform.md) |
| R-TF-023 (implemented) | A provider's documentation, published with it and shown as pages | P2 | [formats/terraform.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/terraform.md) |
| R-TF-024 (implemented) | A remote fetches its provider's documentation | P2 | [formats/terraform.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/terraform.md) |
| R-VSX-011 (implemented) | Error answers | P2 | [formats/vsx.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/vsx.md) |
| R-VSX-013 (implemented) | Rows and rendering | P2 | [formats/vsx.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/vsx.md) |
| R-VSX-027 (implemented) | A local repository takes `ovsx publish` | P2 | [formats/vsx.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/vsx.md) |
| R-VSX-028 (implemented) | What a publish checks | P2 | [formats/vsx.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/vsx.md) |
| R-VSX-029 (implemented) | The page's upload, deleting, copying and namespaces | P2 | [formats/vsx.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/vsx.md) |
| R-VSX-032 (implemented) | A publish through the virtual goes to its deploy target | P2 | [formats/vsx.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/vsx.md) |
| R-VSX-034 (implemented) | The screens and the setup of a local and a virtual repository | P2 | [formats/vsx.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/vsx.md) |
| R-VSX-026 (implemented) | Test suites and their cost | P2 | [formats/vsx.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/formats/vsx.md) |
| R-HA-067 (implemented) | Where the scanner runs outside the chart | P1 | [ha-and-helm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) |
| R-HA-069 (implemented) | The updater Deployment `malware-updater-freshclam` | P1 | [ha-and-helm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) |
| R-HA-071 (implemented) | The signing identity's Secret, in the worker pods only | P1 | [ha-and-helm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) |
| R-HA-073 (implemented) | The accounts of the upstream registries from existing Secrets | MVP | [ha-and-helm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) |
| R-HA-072 (implemented) | The object-store connections in the chart | P1 | [ha-and-helm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) |
| R-HA-056 (implemented) | Valkey with Sentinel: connection and supported topologies | MVP | [ha-and-helm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) |
| R-HA-057 (implemented) | Valkey failover, outage and degraded mode | MVP | [ha-and-helm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) |
| R-HA-054 (implemented) | Revocation journal in object storage | MVP | [ha-and-helm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) |
| R-HA-055 | Optional content host at the edge | P1 | [ha-and-helm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) |
| R-HA-051 (implemented) | Local development profile | MVP | [ha-and-helm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) |
| R-HA-052 (implemented) | Failure-injection test suite | MVP | [ha-and-helm.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/ha-and-helm.md) |
| R-AUTH-012 (implemented) | CSRF protection for cookie-authenticated requests | MVP | [identity-and-authentication.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) |
| R-AUTH-044 (implemented) | Who is external: the user's own flag or a group that marks its members external | MVP | [identity-and-authentication.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) |
| R-AUTH-021 (implemented) | Dormant-user deactivation | P1 | [identity-and-authentication.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) |
| R-AUTH-049 (implemented) | An Ollama key: an Ollama server's public key as a user's credential | P2 | [identity-and-authentication.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) |
| R-AUTH-050 (implemented) | Ollama's signed token request | P2 | [identity-and-authentication.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) |
| R-AUTH-047 (implemented) | Connected accounts at CI providers | P1 | [identity-and-authentication.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) |
| R-AUTH-043 (implemented) | Scheduled authentication tasks | MVP | [identity-and-authentication.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/identity-and-authentication.md) |
| R-IMP-001 (implemented) | The command, and what it is | P1 | [import.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/import.md) |
| R-IMP-002 (implemented) | The source and the credentials | P1 | [import.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/import.md) |
| R-IMP-003 (implemented) | Which packages | P1 | [import.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/import.md) |
| R-IMP-004 (implemented) | The road into Quader, and what it guarantees | P1 | [import.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/import.md) |
| R-IMP-005 (implemented) | What is kept, and what is not | P1 | [import.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/import.md) |
| R-IMP-006 (implemented) | Outcomes, idempotence and conflicts | P1 | [import.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/import.md) |
| R-IMP-007 (implemented) | Resume after an interruption | P1 | [import.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/import.md) |
| R-IMP-008 (implemented) | Politeness towards the source | P1 | [import.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/import.md) |
| R-IMP-009 (implemented) | The seam for a format | P1 | [import.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/import.md) |
| R-MAL-003 (implemented) | The name and the promise | P1 | [malware-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) |
| R-MAL-035 (implemented) | Every stored file is checked at once after any fill, in order under load | P1 | [malware-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) |
| R-MAL-005 (implemented) | The call from the worker to the malware scanner | P1 | [malware-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) |
| R-MAL-036 (implemented) | A verdict names the scanner, its engine and its replica | P1 | [malware-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) |
| R-MAL-006 (implemented) | The scanner's read of a blob: the route on the scan listener and its token | P1 | [malware-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) |
| R-MAL-007 (implemented) | The malware scanner: what it unpacks and what it hands to `clamd` | P1 | [malware-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) |
| R-MAL-008 (implemented) | Limits | P1 | [malware-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) |
| R-MAL-038 (implemented) | The scan controller | P1 | [malware-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) |
| R-MAL-046 (implemented) | A model in a tar layer: the model check reads its large entries, ClamAV the rest | P2 | [malware-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) |
| R-MAL-047 (implemented) | No stored file ends the worker that checks it | P1 | [malware-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) |
| R-MAL-010 (implemented) | The updater `malware-updater-freshclam`, and the task `malware-sync-db` that asks it | P1 | [malware-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) |
| R-MAL-032 (implemented) | The updater's `quader` container: the seed, the listing and the files | P1 | [malware-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) |
| R-MAL-033 (implemented) | Verifying a container before it is stored | P1 | [malware-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) |
| R-MAL-034 (implemented) | The cleanup: the set in use and the one before it, and the history | P1 | [malware-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) |
| R-MAL-011 (implemented) | `upstream/clamav` keeps every set the scanning uses | P1 | [malware-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) |
| R-MAL-012 (implemented) | An installation without a way to ClamAV's network | P1 | [malware-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) |
| R-MAL-016 (implemented) | The answer each format's client gets | P1 | [malware-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) |
| R-MAL-045 (implemented) | Ollama | P2 | [malware-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) |
| R-MAL-018 (implemented) | Virtual repositories, the cache view and the Bastion | P1 | [malware-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) |
| R-MAL-020 (implemented) | The repository's stricter-only setting | P1 | [malware-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) |
| R-MAL-021 (implemented) | Releasing a blob | P1 | [malware-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) |
| R-MAL-023 (implemented) | Admin area › Settings › Malware scanning | P1 | [malware-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) |
| R-MAL-040 (implemented) | Today's signatures | P1 | [malware-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) |
| R-MAL-041 (implemented) | What the scan controller and the coverage show, and the rescan settings | P1 | [malware-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) |
| R-MAL-043 (implemented) | A public package's malware scan as a status badge | P1 | [malware-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) |
| R-MAL-026 (implemented) | Audit events, metrics and alerts | P1 | [malware-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) |
| R-MAL-027 (implemented) | Configuration, the chart's defaults and what the scanning costs | P1 | [malware-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) |
| R-MAL-028 (implemented) | Backups, restores and replicas | P1 | [malware-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) |
| R-MAL-029 (implemented) | What a format brings | P1 | [malware-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) |
| R-MAL-030 (implemented) | The tests and what they cost | P1 | [malware-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) |
| R-MAL-031 (implemented) | The source tree's malware scan runs the product's ClamAV | P1 | [malware-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/malware-scanning.md) |
| R-OPS-049 (implemented) | What a download from an upstream is | P1 | [operations-and-observability.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| R-OPS-050 (implemented) | The running downloads, across replicas | P1 | [operations-and-observability.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| R-OPS-051 (implemented) | The last 100 finished downloads | P1 | [operations-and-observability.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| R-OPS-052 (implemented) | The API, who reads it, metrics and configuration | P1 | [operations-and-observability.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| R-OPS-053 (implemented) | A format declares what one download is | P1 | [operations-and-observability.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| R-OPS-045 (implemented) | Valkey and coordination observability | MVP | [operations-and-observability.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| R-OPS-046 (implemented) | Operational signals for availability, horizontal scale and backup | MVP | [operations-and-observability.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| R-OPS-013 (implemented) | Secret redaction | MVP | [operations-and-observability.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| R-OPS-014 (implemented) | Event registry | MVP | [operations-and-observability.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| R-OPS-054 (implemented) | A download is audited per item, and its events name their unit | P1 | [operations-and-observability.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| R-OPS-055 (implemented) | The audit log shows a download as one row | P1 | [operations-and-observability.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| R-OPS-056 (implemented) | The audit log shows a push, a publish and a delete as one row too | P1 | [operations-and-observability.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| R-OPS-018 (implemented) | Trace context and OpenTelemetry export | MVP | [operations-and-observability.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| R-OPS-047 (implemented) | Installation-wide cache flush | P1 | [operations-and-observability.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| R-OPS-024 (implemented) | Read-only maintenance mode | P1 | [operations-and-observability.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/operations-and-observability.md) |
| R-CUR-002 (implemented) | The include and exclude patterns of a remote repository are rules | P1 | [remote-curation.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/remote-curation.md) |
| R-CUR-013 (implemented) | A probe's background download is a row of the queue | P1 | [remote-curation.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/remote-curation.md) |
| R-CUR-016 (implemented) | What was fetched for examination is not kept for ever | P1 | [remote-curation.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/remote-curation.md) |
| R-CUR-017 (implemented) | Future versions, and the mirror | P1 | [remote-curation.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/remote-curation.md) |
| R-CUR-020 (implemented) | Configuration | P1 | [remote-curation.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/remote-curation.md) |
| R-CUR-021 | Replicas, Valkey, drains, backups and restores | P1 | [remote-curation.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/remote-curation.md) |
| R-CUR-022 | Tests and what they cost | P1 | [remote-curation.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/remote-curation.md) |
| R-CUR-023 (implemented) | Formats that come later | P1 | [remote-curation.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/remote-curation.md) |
| R-CUR-028 (implemented) | An opened package of the tab Upstream shows its documentation and the facts of its newest version, read through and not stored | P1 | [remote-curation.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/remote-curation.md) |
| R-CUR-029 (implemented) | Where the upstream answers no search, the tab Upstream links the provider's own search and says how to enter a name | P1 | [remote-curation.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/remote-curation.md) |
| R-CUR-034 (implemented) | A failure says whose it is and whether another attempt can change it | P1 | [remote-curation.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/remote-curation.md) |
| R-CUR-035 (implemented) | An attempt keeps what it saw, and the row its attempts | P1 | [remote-curation.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/remote-curation.md) |
| R-CUR-036 (implemented) | The details through the API, and who reads which | P1 | [remote-curation.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/remote-curation.md) |
| R-REPO-060 (implemented) | Move a repository to another project | MVP | [repositories-and-proxy.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) |
| R-REPO-061 (implemented) | Narrowings of a repository in the revocation journal | MVP | [repositories-and-proxy.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) |
| R-REPO-066 (implemented) | The project `upstream` and the repositories the product declares in it | MVP | [repositories-and-proxy.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) |
| R-REPO-067 (implemented) | The reconcile with the catalog | MVP | [repositories-and-proxy.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) |
| R-REPO-068 (implemented) | Switching a well-known repository on and off | MVP | [repositories-and-proxy.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) |
| R-REPO-069 (implemented) | What the product manages and what an administrator changes | MVP | [repositories-and-proxy.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) |
| R-REPO-070 (implemented) | `scanner-trivy`: the database of the image scanning | MVP | [repositories-and-proxy.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) |
| R-REPO-075 (implemented) | `clamav`: ClamAV's definitions for the malware scanning and, switched on, for the company's ClamAV installations | P1 | [repositories-and-proxy.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) |
| R-REPO-071 (implemented) | Members of `upstream` in a virtual repository | MVP | [repositories-and-proxy.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) |
| R-REPO-072 (implemented) | A placeholder member: resolution, the explanation and the 404 | MVP | [repositories-and-proxy.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) |
| R-REPO-073 (implemented) | The operations of the well-known repositories | MVP | [repositories-and-proxy.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) |
| R-REPO-074 (implemented) | The tests of the built-in project, their tier and their cost | MVP | [repositories-and-proxy.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) |
| R-REPO-076 (implemented) | The installation's registry presets | MVP | [repositories-and-proxy.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) |
| R-REPO-077 (implemented) | An account from the installation's configuration | MVP | [repositories-and-proxy.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) |
| R-REPO-026 (implemented) | Collapsing concurrent misses (single-flight and Valkey flight lock) | MVP | [repositories-and-proxy.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) |
| R-REPO-038 (implemented) | Egress address rules for remote repositories | MVP | [repositories-and-proxy.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) |
| R-REPO-040 (implemented) | Size and concurrency limits | MVP | [repositories-and-proxy.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) |
| R-REPO-3270 (implemented) | The pace of a remote's upstream requests | P1 | [repositories-and-proxy.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) |
| R-REPO-11280 (implemented) | The installation's contact address for registries that ask for one | P1 | [repositories-and-proxy.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) |
| R-REPO-078 (implemented) | What a remote of large files needs of the engine | P2 | [repositories-and-proxy.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) |
| R-REPO-043 (implemented) | Metadata URL rewriting | MVP | [repositories-and-proxy.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) |
| R-REPO-079 (implemented) | A version the upstream no longer offers says so | P2 | [repositories-and-proxy.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) |
| R-REPO-065 (implemented) | A probe starts the background download of its version | P1 | [repositories-and-proxy.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) |
| R-REPO-051 (implemented) | What a mirror discovers, and what bounds it | MVP | [repositories-and-proxy.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) |
| R-REPO-052 (implemented) | Storage bounds of a mirror | MVP | [repositories-and-proxy.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) |
| R-REPO-053 (implemented) | Mirror passes as jobs on the queue `mirror` | MVP | [repositories-and-proxy.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) |
| R-REPO-054 (implemented) | Upstream throttling of a mirror | MVP | [repositories-and-proxy.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) |
| R-REPO-055 (implemented) | Client requests first | MVP | [repositories-and-proxy.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) |
| R-REPO-086 (implemented) | A mirror's failed packages say why | P1 | [repositories-and-proxy.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) |
| R-REPO-057 (implemented) | Mirror observability | MVP | [repositories-and-proxy.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) |
| R-REPO-058 (implemented) | The mirror on n replicas, without Valkey and during a drain | MVP | [repositories-and-proxy.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) |
| R-REPO-059 (implemented) | The mirror's test suites | MVP | [repositories-and-proxy.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) |
| R-REPO-049 (implemented) | Repository and proxy state on n replicas, without Valkey and during a drain | MVP | [repositories-and-proxy.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) |
| R-REPO-047 (implemented) | Proxy and resolution observability | MVP | [repositories-and-proxy.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) |
| R-REPO-080 (implemented) | Signing keys of a repository whose format signs its index | P2 | [repositories-and-proxy.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) |
| R-REPO-081 (implemented) | Index builds of a format that builds its index | P2 | [repositories-and-proxy.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/repositories-and-proxy.md) |
| R-SIG-001 | The three steps and the words of this page | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-002 (implemented) | What each format knows as a signature | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-003 (implemented) | The store: signature objects and signatures, once per content | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-004 (implemented) | Attachments: where a signature reaches a subject in a repository | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-005 (implemented) | The read: what is taken from a signature | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-006 (implemented) | The integrity check of each scheme | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-007 (implemented) | Time: what proves when a signature was made | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-008 (implemented) | The trust step and its scopes | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-009 (implemented) | The state of an artifact: the badge and the four states without one | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-010 (implemented) | The origin of an upload | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-011 (implemented) | The job `signature-verify`, its queue and its order | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-012 (implemented) | Trust recomputed on a change of anchors, blocks or the switch | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-013 (implemented) | Bounds on hostile signature containers | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-014 (implemented) | Libraries in process, one version each | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-015 (implemented) | The four kinds of anchor and the checks on save | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-016 (implemented) | Scopes and their precedence | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-017 (implemented) | Shipped anchors: what, how they are packaged and how they stay current | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-018 (implemented) | Anchors declared in the Helm values | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-019 (implemented) | The switch for project Owners, and project anchors | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-020 (implemented) | Blocking a signer | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-021 (implemented) | Permissions | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-022 (implemented) | The format contract's declaration and the kit's case | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-024 (implemented) | OCI: attachments in no list and no count, shown at the image | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-029 (implemented) | NuGet: the signature inside the package | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-030 (implemented) | Debian: the index is signed, the package is not | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-031 (implemented) | Ansible Galaxy: `signatures[]` of a remote and of a local version | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-032 (implemented) | Generic repositories: a file beside the file | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-033 (implemented) | The Bastion | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-034 (implemented) | The API | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-035 (implemented) | The badge and the details at a version, a file and an image | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-036 (implemented) | Admin area › Settings › Signatures | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-037 (implemented) | Trust anchors in a project | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-038 (implemented) | The page Signatures under Security audit | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-079 (implemented) | A public package's signature as a status badge | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-039 (implemented) | Audit events, metrics and alerts | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-040 (implemented) | Configuration, defaults and what it costs | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-041 (implemented) | Backups, restores and replicas | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-042 | The tests and what they cost | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-043 | What stage 1 keeps for stage 2 and stage 3 | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-044 (implemented) | What stage 2 signs, per format | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-045 (implemented) | The signing identity: what it must be and its states | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-046 (implemented) | The identity from the Helm values | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-047 (implemented) | The identity uploaded in the admin area | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-048 (implemented) | Rotation, removal, retirement, and what the old signatures do | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-049 (implemented) | Where signing runs: the job `signing` in the worker | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-051 (implemented) | The receipt attestation: an in-toto statement with a predicate of Quader's own | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-052 (implemented) | The envelope, the trusted root, and how a client verifies | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-053 (implemented) | When an attestation is made, made again and removed | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-054 (implemented) | Where attestations are kept and served | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-055 (implemented) | The API of stage 2 | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-056 (implemented) | The screens of stage 2 | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-057 (implemented) | Audit events, metrics and alerts of stage 2 | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-058 (implemented) | Configuration, defaults and what stage 2 costs | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-059 (implemented) | Backups, restores and replicas of stage 2 | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-060 | The tests of stage 2 and what they cost | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-063 (implemented) | What the gate judges: the format names it | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-066 (implemented) | A trust row older than a narrowing: the gate subtracts | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-068 (implemented) | The answer each client gets | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-069 (implemented) | One decision, one wait: the malware gate, the vulnerability block and the signature gate | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-070 (implemented) | Releasing an artifact for one repository | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-071 (implemented) | A change of anchors, blocks or the switch, and what an administrator sees before saving it | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-072 (implemented) | The repository's preview before the gate is switched on | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-073 (implemented) | The API of stage 3 | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-074 (implemented) | The screens of stage 3 | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-075 (implemented) | Audit events, metrics, alerts and the Bastion's feed of stage 3 | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-076 (implemented) | Configuration, backups, restores and replicas of stage 3 | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-077 | Mirrors, the Bastion, stage 2, metadata documents, and what stage 3 does not do | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-078 | The tests of stage 3 and what they cost | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-080 (implemented) | A publisher statement holds a Sigstore attestation to its publisher | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-081 (implemented) | A publisher's attestation is checked while its upload waits, offline | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-082 (implemented) | The publisher of an upload is the CI job that made it | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-SIG-083 (implemented) | What the badge, the details, the API and the audit say of a publisher attestation | P1 | [signatures.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/signatures.md) |
| R-STOR-114 (implemented) | A remote's fill is bounded by its artifact limit and the spool, not by the upload limit | P2 | [storage.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| R-STOR-117 (implemented) | An upload session is bounded by a size of its own | P2 | [storage.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| R-STOR-118 (implemented) | A fill larger than one part is staged in the object store, not in the spool | P2 | [storage.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| R-STOR-011 (implemented) | Multi-request upload sessions | P1 | [storage.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| R-STOR-013 (implemented) | Download integrity verification | MVP | [storage.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| R-STOR-071 (implemented) | The format declares whether its clients check a digest | P1 | [storage.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| R-STOR-073 (implemented) | What a link counts and records | P1 | [storage.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| R-STOR-095 (implemented) | The handover to a Bastion at the serve point | P1 | [storage.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| R-STOR-096 (implemented) | The connection a handover names, its link check and the trace of a data key | P1 | [storage.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| R-STOR-119 (implemented) | Copy a version to another repository | P1 | [storage.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| R-STOR-027 (implemented) | Integrity scrub | P1 | [storage.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| R-STOR-049 (implemented) | The storage of a project | MVP | [storage.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| R-STOR-036 (implemented) | Behavior during an object-store outage | MVP | [storage.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| R-STOR-052 (implemented) | The copies of a blob | P1 | [storage.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| R-STOR-054 (implemented) | An upload session stays on its connection | P1 | [storage.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| R-STOR-057 (implemented) | Collection with several connections | P1 | [storage.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| R-STOR-058 (implemented) | The operator check of every copy | P1 | [storage.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| R-STOR-059 (implemented) | The other key families on several connections | P1 | [storage.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| R-STOR-061 (implemented) | The connections in the API | P1 | [storage.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| R-STOR-062 (implemented) | The seams the encryption and the signed links build on | P1 | [storage.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| R-STOR-063 | The tests of the feature | P1 | [storage.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| R-STOR-076 (implemented) | The stored format: segments, the final segment and the stored size | P1 | [storage.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| R-STOR-077 (implemented) | The record at the object: the wrapped data key, the key's identifier, the format and the commitment | P1 | [storage.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| R-STOR-078 (implemented) | What the format withstands | P1 | [storage.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| R-STOR-079 (implemented) | Test vectors, fuzz targets and an independent check of the format | P1 | [storage.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| R-STOR-091 (implemented) | The tests of the feature | P1 | [storage.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| R-STOR-106 (implemented) | The copies of the installation in figures | P1 | [storage.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| R-STOR-107 (implemented) | The storage overview | P1 | [storage.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| R-STOR-108 (implemented) | A copy found damaged is a finding, resolved by what happens to its copy | P1 | [storage.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| R-STOR-109 (implemented) | A connection a replica cannot reach, and a start check that fails, are intervals | P1 | [storage.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| R-STOR-110 (implemented) | What the reads and writes absorbed is counted per hour, and the history is kept bounded | P1 | [storage.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| R-STOR-111 (implemented) | The history in the API: the cells, the problems and the findings of a period, and the acknowledgement | P1 | [storage.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| R-STOR-112 (implemented) | A link opens one stored file to whoever holds it | P1 | [storage.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| R-STOR-113 (implemented) | The link route answers its file, and every refusal alike | P1 | [storage.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| R-STOR-046 (implemented) | Storage work per role and across replicas | MVP | [storage.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| R-STOR-047 (implemented) | Storage state in backups and restores | MVP | [storage.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/storage.md) |
| R-TFP-001 (implemented) | The provider, its framework and the CLIs it serves | P1 | [terraform-provider.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/terraform-provider.md) |
| R-TFP-002 (implemented) | Versions, release and documentation | P1 | [terraform-provider.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/terraform-provider.md) |
| R-TFP-003 (implemented) | Authentication | P1 | [terraform-provider.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/terraform-provider.md) |
| R-TFP-004 (implemented) | What every resource does alike | P1 | [terraform-provider.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/terraform-provider.md) |
| R-TFP-005 (implemented) | Projects | P1 | [terraform-provider.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/terraform-provider.md) |
| R-TFP-006 (implemented) | Project members | P1 | [terraform-provider.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/terraform-provider.md) |
| R-TFP-007 (implemented) | Repositories | P1 | [terraform-provider.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/terraform-provider.md) |
| R-TFP-008 (implemented) | Secrets are write-only | P1 | [terraform-provider.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/terraform-provider.md) |
| R-TFP-009 (implemented) | Policies and CI mappings | P1 | [terraform-provider.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/terraform-provider.md) |
| R-TFP-010 (implemented) | Data sources | P1 | [terraform-provider.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/terraform-provider.md) |
| R-TFP-011 (implemented) | The module `quader-project` | P1 | [terraform-provider.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/terraform-provider.md) |
| R-TFP-012 (implemented) | The snippet of a provisioning pipeline | P1 | [terraform-provider.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/terraform-provider.md) |
| R-TFP-013 (implemented) | An object a pipeline writes is marked as the pipeline's | P1 | [terraform-provider.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/terraform-provider.md) |
| R-VULN-014 (implemented) | History and retention | MVP | [vulnerability-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) |
| R-VULN-054 (implemented) | A write of findings is announced to what renders public state | P1 | [vulnerability-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) |
| R-VULN-038 (implemented) | The grade of a version | P1 | [vulnerability-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) |
| R-VULN-039 (implemented) | The grade in the API | P1 | [vulnerability-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) |
| R-VULN-040 (implemented) | How many open findings of a version have a fix | P1 | [vulnerability-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) |
| R-VULN-051 (implemented) | A grade names when, by which scanner and against which database it was checked | P1 | [vulnerability-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) |
| R-VULN-052 (implemented) | Today's vulnerability database | P1 | [vulnerability-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) |
| R-VULN-053 (implemented) | The image scanning's page in the admin area | P1 | [vulnerability-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) |
| R-VULN-055 (implemented) | A public package's grade as a status badge | P1 | [vulnerability-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) |
| R-VULN-056 (implemented) | The end-of-life data of the runtimes | P1 | [vulnerability-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) |
| R-VULN-024 (implemented) | Metrics, audit events, alerts and status | MVP | [vulnerability-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) |
| R-VULN-026 (implemented) | Vulnerability data in backups and restores | MVP | [vulnerability-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) |
| R-VULN-027 (implemented) | Across replicas, without Valkey and during a drain | MVP | [vulnerability-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) |
| R-VULN-028 (implemented) | Performance bounds | MVP | [vulnerability-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) |
| R-VULN-029 (implemented) | Acceptance suite | MVP | [vulnerability-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) |
| R-VULN-034 (implemented) | The state of a scan, and that no finding is not the same as clean | P1 | [vulnerability-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) |
| R-VULN-050 (implemented) | An image is scanned at once after any fill, in order under load | P1 | [vulnerability-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) |
| R-VULN-036 (implemented) | Scanning untrusted layers | P1 | [vulnerability-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) |
| R-VULN-041 (implemented) | The call from the worker to the scanner | P1 | [vulnerability-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) |
| R-VULN-042 (implemented) | The scanner's pull through the registry | P1 | [vulnerability-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) |
| R-VULN-043 (implemented) | What the worker keeps of an analysis | P1 | [vulnerability-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) |
| R-VULN-046 (implemented) | The tests of the scanner and the database's repository, and what they cost | P1 | [vulnerability-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) |
| R-VULN-031 (implemented) | Time-limited dismissals | P1 | [vulnerability-scanning.md](https://github.com/guided-traffic/quader/blob/74b9bb3d1ffd13664e3c7f521a2cb60e0a375d12/docs/spec/vulnerability-scanning.md) |

</details>
