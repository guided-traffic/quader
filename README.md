# Quader

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/banner-dark.png">
  <source media="(prefers-color-scheme: light)" srcset="docs/images/banner-light.png">
  <img src="docs/images/banner-light.png" alt="Quader: keep and fetch every artifact, on your own cluster.">
</picture>

[![Build Status](https://github.com/guided-traffic/quader/actions/workflows/release.yml/badge.svg)](https://github.com/guided-traffic/quader/actions)
[![Coverage](https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/guided-traffic/quader/coverage/badges/coverage.json)](https://github.com/guided-traffic/quader/blob/coverage/docs/coverage/README.md)
[![License](https://img.shields.io/badge/License-Apache%202.0-blue.svg)](LICENSE)

**One repository for the packages, images and files of every team: your own, and the public ones you depend on, served from your
own Kubernetes cluster.**

Quader hosts what you publish, caches the public registries on demand and puts both behind one address per format. People sign in
through your OpenID Connect provider, GitLab CI jobs need no stored secret, and every download passes the vulnerability, malware and
signature checks you choose. The plain path stays simple; the details are there when you need them. Quader is pre-alpha: built,
tested, and not yet stable.

## ✨ Features

- 📦 **Twenty formats:** npm, NuGet, PyPI, Maven and Gradle, Go modules, container images and Helm charts (OCI), Helm chart repositories, Debian packages (APT), RPM packages, Alpine and OpenWrt packages (apk), Conda packages, Rust crates (Cargo), PHP packages (Composer), Ruby gems (RubyGems), Ansible Galaxy, Terraform and OpenTofu modules and providers, Hugging Face and Ollama models, generic files, ClamAV signatures.
- 🔁 **Local, remote and virtual repositories:** publish your own, cache a public registry on demand, merge both behind one address.
- 🪞 **Mirrors:** a remote can keep what its upstream offers, so builds go on when the upstream is gone.
- 🗂️ **Projects with members and roles:** Reader, Developer, Maintainer, Owner; every project private, internal or public.
- 🔐 **Your sign-in, your tokens:** OpenID Connect login, users and groups provisioned by SCIM from Entra ID or Okta, personal and service-account tokens, permission policies down to package names.
- 🪪 **GitLab CI without secrets:** a job trades its ID token for a Quader token that lives for minutes.
- 🛡️ **Vulnerability scanning:** Quader's own copy of the advisory data, findings with triage, blocked downloads, container images analysed, a runtime's end of life (.NET, Java, Kubernetes) named on every version that needs it.
- 🦠 **Malware scanning:** ClamAV checks every stored artifact; an infected file is refused.
- ✍️ **Signatures:** verified against your trust anchors and served the way each client expects; Quader can sign what it receives.
- 🚦 **Download limits:** per user, group, token, CI project or address, with an overview of who downloads what.
- 🌐 **Endpoints with exposure rules:** a further listener with its own hosts and credentials that serves only the packages, versions and paths its rules expose.
- 🧹 **Cleanup rules and storage quotas:** old versions deleted by rule, once or on a schedule; what a project or repository stores bounded.
- 🏗️ **Configuration as code:** every release publishes a Terraform provider, applied by a provisioning pipeline with its CI token instead of a person's.
- 🧾 **Audit log:** who did what, filtered and exported, kept as long as you choose.
- 🧳 **Import:** copy the packages of the npm registry, NuGet feed or Galaxy server you leave.
- 🏰 **Bastion:** a read-only, internet-facing cache that serves your packages to partners and the public.
- ⚙️ **Built for high availability:** API, package and worker roles scale apart; any replica answers any request; TLS on every connection.
- 🪣 **Several object stores:** every blob copied to one to eight S3-compatible buckets, optionally encrypted by Quader itself.
- 💾 **Backup and restore:** consistent backups into a bucket of their own; a restore replays the removals of access made after the backup.
- 📖 **Documentation inside:** every installation serves the manual of its version; a public documentation site is one chart away.

## 🧩 Registries

Every registry Quader serves today and every one planned. Every format is also served through a [Bastion](#-bastion).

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
| Hugging Face models | `hf`, transformers, vLLM, llama.cpp, mlx_lm and every tool that reads `HF_ENDPOINT` | ✅ local · remote · virtual |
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
| PHP Composer | `composer` | ✅ local · remote (virtual 🗓️ later) |
| RubyGems | `gem`, Bundler | ✅ local (remote and virtual 🗓️ later) |
| Ivy layouts | Gradle (`ivy { }`), Ivy | 🗓️ later |
| Eclipse P2 | Eclipse | 🗓️ later |
| Model-serving containers (NVIDIA NIM) | – | 🗓️ later |
| Conan | `conan` | 🗓️ later |
| Dart and Flutter pub | `dart pub`, `flutter pub` | 🗓️ later |
| Hex | `mix` | 🗓️ later |
| Swift packages | `swift package` | 🗓️ later |
| CRAN | R | 🗓️ later |
| LuaRocks | `luarocks` | 🗓️ later |
| Puppet | `puppet module` | 🗓️ later |
| Chef | – | 🗓️ later |
| CocoaPods | `pod` | 🗓️ later |
| Bower | `bower` | 🗓️ later |
| Opkg | `opkg` | 🗓️ later |
| Hugging Face datasets | `datasets`, `huggingface_hub` | 🗓️ later |
| Git LFS | `git lfs` | 🗓️ later |
| Version-control archives | – | 🗓️ later |
| VS Code compatible extension galleries | VS Code, Cursor, Kiro, Windsurf | 🗓️ later |
| JetBrains IDE plugins | JetBrains IDEs | 🗓️ later |
| AI agent plugins | Claude Code, Cursor, Codex, VS Code | 🗓️ later |
| AI agent packages (APM) | – | 🗓️ later |
| Agent skills | – | 🗓️ later |
| Vagrant | `vagrant` | 🗓️ later |
| Nix | `nix` | 🗓️ later |
| Bazel modules | `bazel` | 🗓️ later |
| Terraform state backend | `terraform`, `tofu` | 🗓️ later |

## 🚀 Install with Helm

You need Kubernetes 1.31 or later (tested on 1.34 and 1.37), PostgreSQL 16 or later with its contrib extension `pg_trgm` available (the migration installs it), Valkey 9 with Sentinel, an S3-compatible bucket, a cert-manager issuer and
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

Bastion by Quader is a second, small deployment with an image of its own, `guidedtraffic/quader-bastion`, that serves your packages on
the internet, to partners, customers and anonymous visitors, while your main installation stays inside your network.

- **Read-only by construction:** it accepts no upload, holds no repository list and no permission, and has no database.
- **Shields the main installation:** it serves from its own cache, blocks abusive clients in two stages, and bears the load alone.
- **Tokens only:** a client presents its personal, service-account or CI token, an anonymous one reads public content; no OpenID Connect, no password.
- **Smallest footprint:** a cache on a volume or in a bucket and an optional Valkey of its own; it connects to the main installation, never the reverse.
- **Opt-in content:** an administrator allows a project, its Owner picks the repositories; a public web interface is a switch.

Register it on the main installation first: put a token made with `quader admin bastion token generate` into a Secret in both
namespaces and declare it in the main installation's values (`bastions.declared`), or issue the token under **Admin area › Bastions**.
Then install its chart:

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
