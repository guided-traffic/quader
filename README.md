# Quader

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/banner-dark.png">
  <source media="(prefers-color-scheme: light)" srcset="docs/images/banner-light.png">
  <img src="docs/images/banner-light.png" alt="Quader: keep and fetch every artifact, on your own cluster.">
</picture>

[![Build Status](https://github.com/guided-traffic/quader/actions/workflows/release.yml/badge.svg)](https://github.com/guided-traffic/quader/actions)
[![Coverage](https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/guided-traffic/quader/coverage/badges/coverage.json)](https://github.com/guided-traffic/quader/blob/coverage/docs/coverage/README.md)
[![Vulnerabilities of guidedtraffic/quader](https://artifacts.guided-traffic.com/ui/data/v1/projects/upstream/repositories/docker-hub/badges/vulnerabilities.svg?package=guidedtraffic/quader)](https://artifacts.guided-traffic.com/ui/projects/upstream/packages/oci/guidedtraffic/quader)
[![License](https://img.shields.io/badge/License-Apache%202.0-blue.svg)](LICENSE)

**One repository for the packages, images and files of every team: your own, and the public ones you depend on, served from your
own Kubernetes cluster.**

Simple by default, every detail when you need it. Pre-alpha: built and tested, not yet stable.

## ✨ Features

- 🔁 **One address per format:** your own packages and the public ones, merged.
- 📦 **Twenty-five formats:** from npm and container images to Hugging Face models, [listed below](#-registries).
- 🪞 **Upstream gone, builds go on:** a remote serves its cache, a mirror fetches ahead.
- 🪪 **CI without secrets:** a job trades its ID token for a Quader token that lives minutes.
- 🛡️ **Every artifact checked:** vulnerabilities, malware and signatures; you decide what is blocked.
- 🏰 **[Bastion](#-bastion):** your packages on the internet, your installation behind it.
- 🏗️ **Configuration as code:** a Terraform provider for projects, repositories, members and policies.
- ⚙️ **Highly available:** any replica answers any request, every role scales on its own.
- 🔐 **Your identity provider:** OpenID Connect sign-in, SCIM provisioning, projects with roles.
- 💾 **Backup and restore:** the database and every blob, consistent, into a bucket, signed with a key the bucket never holds.

**All features in detail:** the [manual](docs/manual/README.md), [what works with which format](docs/manual/reference/formats.md),
and the [feature catalogue](docs/features/README.md) with
[what is built of it](https://github.com/guided-traffic/quader/blob/coverage/docs/coverage/checklist.md).

## 🧩 Registries

Every registry Quader serves today and every one planned. Every format is also served through a [Bastion](#-bastion); what
works with which format: [the manual's table](docs/manual/reference/formats.md).

✅ built · 🗓️ later

| Registry | Clients | Status |
|---|---|---|
| npm | npm, pnpm, Yarn, Yarn Classic | ✅ local · remote · virtual |
| NuGet (v3 and v2) | `dotnet`, nuget.exe, Visual Studio, PSResourceGet, PowerShellGet, `choco` | ✅ local · remote · virtual |
| OCI: container images and Helm charts | Docker (with Buildx), Podman, Kubernetes, Helm | ✅ local · remote · virtual |
| Debian and Ubuntu (APT) | `apt`, `apt-get` | ✅ local · remote · virtual |
| Ansible Galaxy: collections and roles | `ansible-galaxy` | ✅ local · remote · virtual |
| Generic files | `curl`, any HTTP client | ✅ local · remote · virtual |
| ClamAV signatures | `freshclam` | ✅ local |
| Terraform and OpenTofu: modules and providers | `terraform`, `tofu` | ✅ local · remote · virtual |
| Hugging Face models and datasets | `hf`, `datasets`, transformers, vLLM, llama.cpp, mlx_lm and every tool that reads `HF_ENDPOINT` | ✅ local · remote · virtual |
| Ollama models | `ollama` | ✅ local · remote · virtual |
| Model artifacts on OCI | `docker model`, `modctl`, `kit`, `oras` | ✅ in the OCI format: local · remote · virtual |
| WebAssembly components and modules on OCI | `wkg` | ✅ in the OCI format: local · remote · virtual |
| PyPI | pip, Twine, Poetry, uv | ✅ local · remote · virtual |
| Helm chart repositories (`index.yaml`) | Helm, `helm cm-push` | ✅ local · remote · virtual |
| Go modules | `go` | ✅ local · remote · virtual |
| Maven | Maven, Gradle, sbt | ✅ local · remote · virtual |
| RPM | `dnf`, `yum`, `zypper` | ✅ local · remote · virtual |
| Alpine Linux and OpenWrt (apk) | `apk` | ✅ local · remote · virtual |
| Conda | `conda`, `mamba`, `micromamba`, `pixi` | ✅ local · remote · virtual |
| Cargo | `cargo` | ✅ local · remote · virtual |
| PHP Composer | `composer` | ✅ local · remote · virtual |
| RubyGems | `gem`, Bundler | ✅ local · remote · virtual |
| Dart and Flutter (pub) | `dart pub`, `flutter pub` | ✅ local · remote · virtual |
| Conan | `conan` | ✅ local · remote · virtual |
| CRAN | R, renv, pak | ✅ local · remote · virtual |
| VS Code compatible extension galleries | VSCodium, code-server, Kiro, Theia, Devin Desktop (formerly Windsurf), `ovsx` | ✅ local · remote · virtual |
| Hex | `mix`, `rebar3` | ✅ local · remote · virtual |
| Ivy layouts | Gradle (`ivy { }`), Ivy | 🗓️ later |
| Eclipse P2 | Eclipse | 🗓️ later |
| Model-serving containers (NVIDIA NIM) | – | 🗓️ later |
| Swift packages | `swift package` | 🗓️ later |
| LuaRocks | `luarocks` | 🗓️ later |
| Puppet | `puppet module` | 🗓️ later |
| Chef | – | 🗓️ later |
| CocoaPods | `pod` | 🗓️ later |
| Bower | `bower` | 🗓️ later |
| Opkg | `opkg` | 🗓️ later |
| JetBrains IDE plugins | JetBrains IDEs | 🗓️ later |
| AI agent plugins | Claude Code, Cursor, Codex, VS Code | 🗓️ later |
| AI agent packages (APM) | – | 🗓️ later |
| Agent skills | – | 🗓️ later |
| Vagrant | `vagrant` | 🗓️ later |
| Nix | `nix` | 🗓️ later |
| Bazel modules | `bazel` | 🗓️ later |

## 🚀 Install with Helm

You need Kubernetes 1.31 or later (tested on 1.34 and 1.37), PostgreSQL 18 with its contrib extensions `pg_trgm` and `fuzzystrmatch` available (the migration installs them), Valkey 9 with Sentinel, an S3-compatible bucket, a cert-manager issuer and
an OpenID Connect client. The chart creates no Secret: create them first. To try Quader on one Docker host instead, without high
availability, run the [Docker Compose setup](deploy/compose/README.md).

```shell
helm repo add quader https://guided-traffic.github.io/quader/
helm repo update quader
kubectl create namespace quader
# the key ring of stored secrets; keep a copy outside the cluster
kubectl -n quader create secret generic quader-encryption-keys \
  --from-file=2026-10.key=<(head -c 32 /dev/urandom | base64)   # example key ID
kubectl -n quader create secret generic quader-break-glass \
  --from-literal=password="$(head -c 24 /dev/urandom | base64)"
kubectl -n quader create secret generic quader-oidc-corp \
  --from-file=client-secret=./client-secret.txt          # example: your provider's
```

A `values.yaml` with what a first install needs:

```yaml
config:
  server:
    base_url: https://quader.example.com  # example: the HTTPS address clients reach
  database:
    host: quader-db-rw.quader.svc         # example: the PostgreSQL read-write Service
    name: quader                          # example
  valkey:
    sentinel:
      addresses:                          # example: three or more Sentinels
        - quader-valkey-sentinel-0.quader-valkey-sentinel.quader.svc:26379
        - quader-valkey-sentinel-1.quader-valkey-sentinel.quader.svc:26379
        - quader-valkey-sentinel-2.quader-valkey-sentinel.quader.svc:26379
      primary_name: quader                # example
  storage:
    connections:
      - bucket: quader-blobs              # example
        region: eu-central-1              # example
        credentials_source: static        # example: keys from secrets.storageConnections
  auth:
    oidc:
      providers:
        corp:                             # example: the provider ID
          display_name: Corporate sign-in  # example
          issuer: https://id.example.com  # example
          client_id: quader               # example
tls:
  certManager:
    issuerRef:
      name: cluster-ca                    # example: your ClusterIssuer
ingress:
  enabled: true
  className: haproxy                      # example
  tls:
    - secretName: quader-public-tls       # example
      hosts: [quader.example.com]         # example
secrets:
  database: {existingSecret: quader-db-app}  # example: username and password
  valkey: {existingSecret: quader-valkey}  # example
  storageConnections:
    - connectionId: default
      existingSecret: quader-s3           # example: access-key-id, secret-access-key
  encryption:
    existingSecret: quader-encryption-keys
    keys: [2026-10.key]                   # example
  breakGlass: {existingSecret: quader-break-glass}
  oidc:
    - providerId: corp
      existingSecret: quader-oidc-corp
```

```shell
helm search repo quader/quader --versions                     # pick a version
helm install quader quader/quader -n quader -f values.yaml --version <version>
kubectl -n quader rollout status deployment/quader-api
curl -s -o /dev/null -w '%{http_code}\n' https://quader.example.com/api/v1/system/ping  # 200
```

Sign in at `https://quader.example.com/ui/login?auto_sign_in=false` as `admin` with the local administrator's password, give your own user the
administrator role, then sign in through your provider. Private CAs, client addresses, encryption by Quader and the first sign-in in
detail: [Install](docs/manual/operate/installation.md).

## 🏰 Bastion

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/banner-bastion-dark.png">
  <source media="(prefers-color-scheme: light)" srcset="docs/images/banner-bastion-light.png">
  <img src="docs/images/banner-bastion-light.png" alt="Bastion by Quader: your packages online, your installation behind it.">
</picture>

Bastion by Quader is a second, small deployment with an image of its own, `guidedtraffic/quader-bastion`, that serves your packages on
the internet, to partners, customers and anonymous visitors, while your main installation stays inside your network.

- **Read-only by construction:** it accepts no upload, holds no repository list and no permission, and has no database.
- **Shields the main installation:** it serves from its own cache, blocks abusive clients in two stages, and bears the load alone.
- **Tokens only:** a client presents its personal, service-account or CI token, an anonymous one reads public content; no OpenID Connect, no password.
- **Smallest footprint:** a cache on a volume or in a bucket and an optional Valkey of its own; it connects to the main installation, never the reverse.
- **Opt-in content:** an administrator allows a project, its Owner picks the repositories; a public web interface is a switch.

Register it on the main installation first: put a token made with `quader admin bastion token generate` into a Secret in both
namespaces and declare it in the main installation's values (`bastions.declared`), or issue the token under **Admin area › Bastions**.
Make the key it signs its cache with, then install its chart:

```shell
kubectl -n quader-bastion create secret generic quader-bastion-signing \
  --from-file=key=<(head -c 32 /dev/urandom)
```

```yaml
config:
  server:
    base_url: https://packages.example.com  # example: the Bastion's public address
    trusted_proxies: ["10.244.0.0/16"]    # example: the pods of its ingress controller
  bastion:
    main:
      url: https://quader.example.com     # example: the main installation
secrets:
  mainToken:
    existingSecret: quader-bastion-token  # example
  signingKey:
    existingSecret: quader-bastion-signing  # example
tls:
  certManager:
    issuerRef:
      name: internal-ca                   # example
```

```shell
# the version of the main installation
helm install quader-bastion quader/quader-bastion -n quader-bastion \
  -f values.yaml --version <version>
```

Within a minute its card under **Admin area › Bastions** says **Connected**. The rest, from the addresses it connects from to its
Valkey and limits: [Set up a Bastion](docs/manual/bastion/set-up-a-bastion.md).

## 📚 Documentation

The [manual](docs/manual/README.md) for users and administrators (every installation serves it under `/docs/`), the
[Docker Compose setup](deploy/compose/README.md) for one host, the [developer documentation](docs/developer/README.md) (a development machine from scratch: [workstation.md](docs/developer/workstation.md)), the
[security architecture](docs/security/README.md) and [SECURITY.md](SECURITY.md) for reporting a vulnerability. All parts:
[docs/](docs/README.md).

## 📄 License

Apache License 2.0, see [LICENSE](LICENSE). The third-party notices of the web UI are served at `/ui/en/3rdpartylicenses.txt`; the
format logos and their licences are listed in [web/public/formats/NOTICE.txt](web/public/formats/NOTICE.txt).
