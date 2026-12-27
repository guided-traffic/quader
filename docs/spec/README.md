# Quader specification

Status: built in large part. Each page's status line says what of it is built and what is not; the evidence record on the branch
`coverage` lists the requirements whose tests pass ([docs/coverage](../coverage/README.md) says where it is and how the pipeline
writes it).

This directory is Quader's target design: what Quader will do and how, requirement by
requirement. Each requirement names the catalog features it covers (`Covers:` line, IDs from
[docs/features/](../features/README.md)), so coverage can be measured in
[docs/coverage/](../coverage/README.md). Design decisions and their alternatives are logged in
[docs/decisions.md](../decisions.md).

## Owner constraints

Given by the project owner; not up for redesign in these pages:

- Backend in Go 1.27.5; frontend in Angular 22.
- PostgreSQL as database; S3 as binary storage.
- High availability; deployment through a Helm chart.
- OIDC user login, token issuance, detailed permission management.
- GitLab CI jobs obtain Quader permissions through an OIDC procedure, with detailed,
  configurable permissions (read other packages, write the packages the job produces).
- Pull-through proxy: external package sources can be connected.
- Package formats: every format in the feature catalog, more welcome; npm and NuGet first.
- High availability is a core requirement that cannot be deselected: Quader runs on HA PostgreSQL,
  HA Valkey (with Sentinel) and S3.
- Horizontal scale: n replicas answer requests that a Kubernetes Service distributes at random.
  The expected load exceeds what one replica can carry, so the service is cut for load sharing
  from the start. A node drain causes no outage when the setup is sized for it. There may be more
  than one type of worker, and the service may be split.
- A configurable backup job, comparable to GitLab's, creates a consistent backup of the service
  when it runs and stores it in S3.
- No ReadWriteMany storage class can be assumed in the cluster: no volume may be attached to
  several pods. If a worker type needs a ReadWriteOnce volume, that is acceptable but not desired.
- Versioning: releases stay on major version 0, starting at `v0.1.0`. Semantic Release cuts every
  release from the commits; no phase or milestone has a version number expected beforehand, and the
  beta release is the release cut from the commits that close phase 8 of the
  [project plan](../coverage/roadmap.md) (2026-10-31). No major release until the owner explicitly
  decides otherwise ([ADR-124](../decisions.md#adr-124--releases-stay-on-major-version-0)).
- **Transport encryption on every connection, Quader's listeners included (2026-10-29).** Every connection that a
  component of this repository makes or accepts can run fully encrypted with TLS: PostgreSQL, Valkey and Sentinel,
  the object store, outbound HTTP, Quader's own client and ops listeners (so a reverse proxy can connect to Quader over
  TLS), and the chart's probes, Service and monitoring. Certificates may be rotated while the service runs: Quader
  picks up its own rotated certificates and the rotated client material it uses without a restart
  ([architecture.md](architecture.md) R-ARCH-035, [ha-and-helm.md](ha-and-helm.md) R-HA-063, INV-20). Plain HTTP
  remains a chart choice (`tls.enabled: false`), recorded as an open gap ([ha-and-helm.md](ha-and-helm.md) H-38).
- **The owner's Kubernetes operators (2026-10-29).** The chart and the production topology use the owner's
  operators: [internal-secrets-operator](https://github.com/guided-traffic/internal-secrets-operator) for the generated
  Secrets, HAProxy Ingress as the edge, [valkey-operator](https://github.com/guided-traffic/valkey-operator) for Valkey
  with Sentinel over TLS, CloudNativePG for PostgreSQL, [stackit-s3-provisioner](https://github.com/guided-traffic/stackit-s3-provisioner)
  for buckets and object-store credentials (SeaweedFS stands in for the local profile, because the provisioner has no
  other backend), [dex-operator](https://github.com/guided-traffic/dex-operator) for the OIDC client from M1, and
  cert-manager for certificates. Where an operator cannot yet provide what a requirement needs, the requirement stays as
  written and the gap is recorded on the page of its mechanism: the Valkey gaps in [ha-and-helm.md](ha-and-helm.md) Q-HA-15,
  the edge in Q-HA-24, and the security consequences in [../security/](../security/README.md). The record is
  [ADR-129](../decisions.md#adr-129--the-owners-kubernetes-operators-are-the-standard-stack).
- **The organisation's CI and release standard (2026-10-29).** Together with the toolstack of ADR-129, Quader follows the
  CI and release standard of the organisation: Test and Release on every push and pull request, Semantic Release from
  conventional commits, Release Docker & Helm on a published release (the image on Docker Hub, the chart on GitHub Pages),
  and Renovate. No ghcr.io, no keyless signatures, no nightly workflow, and no AWS S3 leg until an AWS account exists. The
  record is [ADR-130](../decisions.md#adr-130--the-organisations-ci-and-release-standard).
- **Own vulnerability scanning in the beta (2026-10-31).** Quader scans the packages it stores itself and shows a
  vulnerability dashboard, and this is part of the beta. How it scans (advisory data, matching, blocking) is the development
  agent's design on [vulnerability-scanning.md](vulnerability-scanning.md); the record is
  [ADR-131](../decisions.md#adr-131--own-vulnerability-scanning-with-a-dashboard-in-the-beta).
- **The Bastion in the beta (2026-10-31, moved into the beta on 2026-11-02).** A second, smaller deployment of Quader,
  installed with the Helm chart `quader-bastion` and reached through an Ingress of its own, that gives external parties read
  access to a main installation's content with the main installation's tokens, is exposed to the internet, keeps a cache of
  what it served and takes as much load as possible off the main installation. It is phase 5b of the
  [project plan](../coverage/roadmap.md#after-the-beta-p1) (milestone M13), specified on [bastion.md](bastion.md).
  It is read-only for package content: publishes and every other write go to the main installation (owner, 2026-10-31).
  It asks the main installation whether a credential is valid and what it may read, and keeps the answers for a
  short, bounded time; it holds no copy of users, tokens or policies (owner, 2026-10-31). It has no web interface, is
  configured only through its chart, and talks to the main installation only when both speak the same interface version
  (owner, 2026-11-02; [ADR-142](../decisions.md#adr-142--the-bastion-an-internet-facing-read-only-cache-instance-in-the-beta)).
  *Revised by the owner on 2026-11-26 (built the same day):* its limits, its throughput and its switches are set on its card at the main
  installation and reach it with the handshake, it refuses writes itself, and it names nothing of the main installation
  ([ADR-300](../decisions.md#adr-300--a-bastion-is-a-place-of-the-download-limits-configured-from-the-main-installation-and-names-nothing-of-it),
  [bastion.md](bastion.md#limits-configuration-and-throughput-from-the-main-installation)); the chart keeps what the installation sizes.

## Design invariants

Baseline that every spec page builds on, so the pages agree. The development agent decided it, and
it stands until the owner objects; each invariant is an ADR in
[docs/decisions.md](../decisions.md) (INV-1 to INV-17: ADR-012 to ADR-028; INV-18: ADR-096;
INV-19: ADR-097; INV-20: ADR-127). A page may refine an invariant but must
not contradict it. A page that finds an invariant wrong raises a question in its `## Decisions`
section; a choice that changes an invariant says so and edits it here as a cross-page consequence,
as the choices behind INV-6, INV-8, INV-9, INV-12, INV-15 and INV-17 did.

**INV-1 · Toolchain.** Go 1.27.5 (Go 1.27.3 verified 2026-10-28: local `go version` and the go.dev
download list both showed go1.27.3 as current stable; raised to the patch release 1.27.4 on 2026-11-11, which closes GO-2026-6859 in
`net/http`, and to 1.27.5 on 2026-12-11, which closes six vulnerabilities of the standard library that `govulncheck` reported in
`net/http`, `encoding/json` and `mime/multipart`). Angular 22 (npm `@angular/core` dist-tag
`latest` = 22.2.3 on 2026-10-28). The Angular build is embedded into the Go binary (`embed`), so
one container image serves UI, management API and package protocols.

**INV-2 · Process model and roles.** One binary and one container image, `quader`, with roles. Two internet-facing
units have a binary and a container image of their own and link none of the product's subsystems: the public documentation site, `quader-docs`
([architecture.md](architecture.md) R-ARCH-039), and the Bastion, `quader-bastion` ([bastion.md](bastion.md)
[Q-BAS-22](bastion.md#q-bas-22--the-bastion-is-a-binary-of-its-own-that-links-none-of-the-main-installations-subsystems), #99). A
role is a set of enabled subsystems and wiring areas chosen by configuration, not a separate build,
and every role the chart deploys runs as a Deployment of its own (the task areas of
[ADR-153](../decisions.md#adr-153--quader-is-cut-into-task-areas-roles-of-one-binary-network-seams-only-at-trust-or-load-boundaries)
and [ADR-155](../decisions.md#adr-155--three-roles-api-packages-and-worker-variants-are-pools), owner, 2026-11-04;
built in phase 6a). Roles:
- `api`: the route families `ui`, `api`, `ci_exchange` and `scim` ([endpoints.md](endpoints.md) R-EP-005): the UI, the
  management API, the sign-in with its sessions, the OIDC client secrets and the local administrator, the CI token
  exchange;
- `packages`: the route families `packages` and `files`: the package protocols and the raw file transfer, with tokens
  only and no session evaluation, and the cache fills of client misses;
- `worker`: the job queue, the leases, the scheduler, the mirror's passes and the advisory sync, split into pools by
  queue where an installation wants it;
- `scanner`: a scanning tool's wrapper, without any secret of PostgreSQL, the object store or Valkey: the analysis of container images
  for the worker's image scanning with Trivy (owner, 2026-11-20, [ADR-212](../decisions.md#adr-212--the-image-analysis-runs-in-a-role-scanner-that-holds-no-secret)),
  the Deployment `vuln-scanner-trivy`, which the chart renders while the image scanning is on; a second Deployment of the role,
  `malware-scanner-clamav`, scans every artifact with ClamAV's `clamd` beside it while the malware scanning is on (owner, 2026-11-20,
  [ADR-221](../decisions.md#adr-221--the-malware-scanner-is-a-kind-of-the-role-scanner-with-clamd-beside-it-and-reads-one-blob-by-its-digest)). A third, `malware-updater-freshclam`, runs ClamAV's `freshclam`, the one pod that fetches the signature
  database from the internet, from which the worker takes each update (owner, 2026-11-21,
  [ADR-225](../decisions.md#adr-225--the-clamav-updater-is-a-deployment-of-its-own-and-clamavs-definitions-are-a-repository-format)): the
  role is the wrapper of a third-party tool, whether it scans or not ([architecture.md](architecture.md) Q-ARCH-562).
  A unit that runs a tool carries the tool's name (owner, 2026-11-21, [ADR-223](../decisions.md#adr-223--a-unit-that-runs-a-tool-carries-the-tools-name)).
  Built on 2026-11-21 (owner, 2026-11-21, [ADR-229](../decisions.md#adr-229--the-scanner-unit-detects-as-well-and-the-analyser-comes-from-its-own-image)):
  `vuln-scanner-trivy` detects as well, with the database in its pod read-only, written by a second container of the kind `trivy-db`, and its
  analyser comes from the analyser's own image through an init container, so the one image of Quader carries no analyser and no other role
  runs one;
- `backup` (the backup and restore commands, run as Kubernetes Job or CronJob) and `bastion` (the internet-facing
  read-only cache instance of [bastion.md](bastion.md), deployed only by the chart `quader-bastion`, without
  PostgreSQL; Q-BAS-22), both unchanged by the cut. The Bastion's process is the binary `quader-bastion` of the image
  `guidedtraffic/quader-bastion`; `quader serve` has no role `bastion`.

A variant of a role by path prefix or by queue is a pool of that role, rendered from chart values without code
([ha-and-helm.md](ha-and-helm.md) R-HA-062). The configuration key `process.role` selects the role of `quader serve`:
`api`, `packages`, `worker`, `scanner`, `web` or `all`, with no default ([architecture.md](architecture.md)
R-ARCH-001). `web` is `api` and `packages` in one process, the role of the releases before the cut; the binary keeps it
for development and as the replica of the integration tests ([ha-and-helm.md](ha-and-helm.md) Q-HA-315). `all` is every
role but `bastion` in one process, for a binary started outside the chart during development; the chart renders
neither, and `bastion` keeps a configuration schema of its own. The Helm chart
deploys `api`, `packages`, `worker` and, while the image scanning is on, `scanner` as separate Deployments, each with its own replica count, autoscaler,
disruption budget and ingress policy; the local development profile runs the chart the same way
([ha-and-helm.md](ha-and-helm.md) R-HA-001, R-HA-002, R-HA-051). Where a page says `web` without naming a family,
the statement applies to the role that serves the family in question, and to both `api` and `packages` where it
concerns every request (R-ARCH-001). Every replica of a role is identical and interchangeable; there is no primary
node. Subcommands: `quader serve`, `quader migrate`, `quader backup …`, `quader admin …` (bootstrap and recovery).
Owner constraint since 2026-10-28; the roles of the cut since 2026-11-04.

**INV-3 · State.** PostgreSQL is the system of record: repository configuration, package and file
metadata, users, groups, tokens, permissions, audit events, the durable job queue, the change log
that carries cross-replica invalidation ([architecture.md](architecture.md) R-ARCH-018) and backup
run records. The backup target, not the database, is the record of backups: run records are not
part of a backup ([backup-and-restore.md](backup-and-restore.md) R-BAK-004). Valkey holds shared
ephemeral state: request collapsing across replicas, the negative cache of remote repositories,
rate-limit counters with cluster scope, the fast path of change messages and signals, and
short-lived coordination ([architecture.md](architecture.md) R-ARCH-030). Nothing that Quader
serves to a client and no positive authentication or authorization result is read from Valkey,
so Valkey holds no shared cache of either (Q-ARCH-16). Nothing in Valkey is the only copy of
durable data: losing Valkey or its contents (an outage, a Sentinel failover with asynchronous
replication, a flush, a restart) costs performance only, never correctness or data. The Bastion
refines this for its own optional Valkey: by the owner's decision it may hold the main
installation's answers, signed so that a Valkey writer cannot forge them, and every use checks them
against the revocation feed ([bastion.md](bastion.md) R-BAS-020, R-BAS-034, Q-BAS-11, Q-BAS-32). Request
collapsing and negative caching then work per replica, rate limits are approximated per replica,
and changes reach the other replicas at the speed of the change-log poll (INV-12). A backup does
not include Valkey. Mutual exclusion whose failure would corrupt data (schema migrations,
singleton jobs that must not run twice) stays in PostgreSQL. No shared filesystem, no embedded
database. Schema migrations are embedded in the binary and applied by `quader migrate` (Helm
pre-install/pre-upgrade Job) under a PostgreSQL advisory lock. From the first stable release on,
migrations follow expand/contract, so version N and N-1 replicas can run side by side during a
rolling upgrade; before it there is no backward compatibility, and an upgrade may need a new
database ([Q-ARCH-340](architecture.md#q-arch-340--no-backward-compatibility-until-the-first-stable-release)).
Valkey is an owner constraint since 2026-10-28.

**INV-4 · Blob store.** S3-compatible object storage (AWS S3, MinIO, Ceph RGW and similar).
Binaries are content-addressed by SHA-256 under `<prefix>/sha256/<h0h1>/<h2h3>/<64 hex>` and
stored once, however many repositories and paths reference them, on each of the installation's object-store connections, every one of
which holds every blob ([storage.md](storage.md) R-STOR-050, R-STOR-052; one connection in the plain case). SHA-256, SHA-1, MD5 and SHA-512
are computed for every upload, in one pass while it is spooled to local temporary storage; the
upload is then written to its content address unless that object already exists
([storage.md](storage.md) R-STOR-002, Q-STOR-2). PostgreSQL holds every reference to a blob; a
garbage-collection job deletes unreferenced blobs after a grace period. No binary content is
stored in PostgreSQL; the one exception is a signature that is metadata of the kind of an OCI annotation, at most 256 KiB: the
original of a signature taken out of a metadata document (an npm registry signature, an Ansible signature of a remote;
[signatures.md](signatures.md) R-SIG-003, [Q-SIG-22](signatures.md#q-sig-22--the-original-of-a-signature-that-is-no-item-is-kept-in-postgresql-bounded)),
and Quader's own npm signature and receipt attestation of an item, about 2.5 KiB, except an image's, whose attestation is a referrer
(R-SIG-054, [Q-SIG-65](signatures.md#q-sig-65--attestations-live-in-the-store-of-stage-1-oci-as-a-referrer-every-other-format-through-the-api)).

**INV-5 · Repository model.** Every repository belongs to exactly one project and has a key that is
unique within its project, exactly one package format and one class: `local` (hosted), `remote` (pull-through proxy and cache of one upstream)
or `virtual` (ordered aggregation of local and remote repositories of the same format, with one
deployment target). Federated repositories are not part of the MVP. A repository key and a project key are
path components of every container image reference, so both are components in the grammar of the OCI distribution
specification ([Q-OCI-3](formats/oci.md#q-oci-3--repository-and-project-keys-follow-the-oci-component-grammar-for-every-format)):
repository keys match `^[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*$` with 2 to 64 characters, project keys
`^[a-z][a-z0-9]*(?:-+[a-z0-9]+)*$` with 2 to 32. No repository is shared but those of the built-in project `upstream`: a
virtual repository lists repositories of its own project and of `upstream`, whose remote repositories of the well-known public
registries the product declares and an administrator switches on ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-066,
R-REPO-071). Outside its project a repository is named `<projectKey>/<repoKey>`. Owner's
decision of 2026-11-06 ([ADR-156](../decisions.md#adr-156--projects-own-their-repositories-members-hold-roles-names-are-scoped-to-the-project),
[authorization.md](authorization.md) R-AUTHZ-026); until then keys were unique in the installation. The project `upstream` is the
owner's amendment of 2026-11-20 ([ADR-209](../decisions.md#adr-209--the-built-in-project-upstream-holds-the-products-well-known-repositories-and-a-virtual-repository-may-list-them)).

**INV-6 · URL layout.** One client listener per endpoint and one listener for operations (port
8081). The default endpoint listens on port 8080 with `server.base_url`; further endpoints each
listen on a port of their own, with their own hosts, base URL and certificates
([endpoints.md](endpoints.md) R-EP-001). The endpoint of a request is the one whose listener the
connection arrived on, never one derived from `Host` or forwarded headers; host data only selects
among that endpoint's own hosts, and a foreign host answers `421` (R-EP-002, R-EP-003, Q-EP-1). The
path layout below is the same on every endpoint; an endpoint's surface decides which rows it serves
(R-EP-005). Quader owns the host root of every endpoint's base URL and hosts, each an origin without a
path ([operations-and-observability.md](operations-and-observability.md) R-OPS-005). A host may bind
its root to one repository, for clients that cannot use a path (R-EP-006, Q-EP-6).

| Path | Purpose |
|---|---|
| `/api/v1/…` | Management REST API (JSON). The OpenAPI 3.1 document at `/api/v1/openapi.json` is the source of truth. |
| `/api/<format>/<projectKey>/<repoKey>/…` | Package-manager protocols, e.g. `/api/npm/web/npm-all/`, `/api/nuget/web/nuget-all/v3/index.json` |
| `/files/<projectKey>/<repoKey>/<path>` | Raw file access to any repository |
| `/files/-/<link>/<name>` | One stored file to whoever holds its link, a token of the type `lnk` in the path; `-` is no project key ([storage.md](storage.md) R-STOR-113) |
| `/auth/…` | Browser login flow (OIDC redirect and callback, logout) |
| `/ui/…` | Angular UI |
| `/api/ansible/<projectKey>/<repoKey>/…` | The Galaxy API of `ansible-galaxy`: the repository URL answers the discovery document and serves `v3/…` and `v1/…` below it ([formats/ansible.md](formats/ansible.md) R-ANS-003, P1) |
| `/api/apk/<projectKey>/<repoKey>/…` | apk repositories of Alpine and OpenWrt: the repository URL is what a repository line names, with `<path>/<arch>/APKINDEX.tar.gz`, `Packages.adb` and the packages below it, the key files below `-/keys/`, and a package's publish by `PUT` ([formats/alpine.md](formats/alpine.md) R-APK-002, P2, built) |
| `/api/conda/<projectKey>/<repoKey>/…` | Conda channels: the repository URL is the channel conda, mamba and pixi read, with `<subdir>/repodata_shards.msgpack.zst`, its shards, `<subdir>/repodata.json` and `.zst` and the package files below it, and a file's publish by `PUT <subdir>/<file>` ([formats/conda.md](formats/conda.md) R-CONDA-002, P2, built) |
| `/api/cargo/<projectKey>/<repoKey>/…` | Cargo registries: the repository URL is the sparse index after `sparse+` (`config.json` and one index file per crate), with the `.crate` files below `crates/` and Cargo's web API (publish, yank, search) below `api/v1/` ([formats/cargo.md](formats/cargo.md) R-CARGO-002, P2, built) |
| `/api/composer/<projectKey>/<repoKey>/…` | Composer repositories: the repository URL is what `composer repo add` takes, with `packages.json`, the per-package documents `p2/<vendor>/<package>.json` and `~dev.json`, the archives (`<vendor>/<package>/<version>.zip`, a remote's below `dist/`) and the advisories at `api/security-advisories` ([formats/composer.md](formats/composer.md) R-COMPOSER-002, P2, built) |
| `/api/conan/<projectKey>/<repoKey>/…` | Conan 2 remotes for C and C++ packages: the repository URL is what `conan remote add` takes, with `v1/ping`, the login below `v2/users/` and the recipes, revisions and binaries below `v2/conans/<name>/<version>/<user>/<channel>/` ([formats/conan.md](formats/conan.md) R-CONAN-002, P2; local and remote repositories built) |
| `/api/cran/<projectKey>/<repoKey>/…` | CRAN-style repositories of R packages: the repository URL is the root R, renv, remotes and pak take in `repos`, with the index in three forms below `src/contrib`, `Archive/`, `Meta/archive.rds`, the Windows, macOS and R 4.6 binary trees below `bin/`, and the upload by `PUT` at the path R reads ([formats/cran.md](formats/cran.md) R-CRAN-002, P2; a local repository's uploads built) |
| `/api/go/<projectKey>/<repoKey>/…` | The Go module proxy protocol: the repository URL is the go command's `GOPROXY`, with `<module>/@v/…`, `<module>/@latest` and the checksum database's `sumdb/<name>/…` below it, and a module zip's publish by `PUT` ([formats/go.md](formats/go.md) R-GO-002, P1, built) |
| `/api/helm/<projectKey>/<repoKey>/…` | Helm chart repositories: the repository URL is what `helm repo add` takes, `index.yaml` and `charts/…` below it, and ChartMuseum's upload API `api/charts` that `helm cm-push` and `curl` use ([formats/helm.md](formats/helm.md) R-HELM-002, P1, built) |
| `/api/hex/<projectKey>/<repoKey>/…` | Hex repositories for Mix and rebar3: the repository URL is what `mix hex.repo set hexpm --url` and rebar3's `rebar_packages_cdn` take, with the signed registry `names`, `versions`, `packages/<name>`, the tarballs below `tarballs/`, `public_key`, and below `api/` the publish, revert, retirement and documentation routes `HEX_API_URL` names ([formats/hex.md](formats/hex.md) R-HEX-002, P2; the three classes built) |
| `/api/huggingface/<projectKey>/<repoKey>/…` | The Hub's read API for `huggingface_hub` and llama.cpp: the repository URL is the client's `HF_ENDPOINT` (`MODEL_ENDPOINT`), with `api/models/…` and `<org>/<name>/resolve/…` below it ([formats/huggingface.md](formats/huggingface.md) R-HF-003, P2, built); for the classes local and virtual the upload API, the LFS batch and Xet's routes below it (R-HF-021, P2, built); a dataset's twins of every route, `api/datasets/…` and `datasets/<org>/<name>/resolve/…` (R-HF-042, P2, built; a dataset's writes answer 501 until R-HF-045) |
| `/api/maven/<projectKey>/<repoKey>/…` | Maven repositories in the Maven 2 layout: the repository URL is what a `settings.xml` mirror, a `distributionManagement` and a Gradle `maven { url }` take; files by `GET` and `PUT`, `maven-metadata.xml` computed by Quader ([formats/maven.md](formats/maven.md) R-MVN-002, P1) |
| `/api/ollama/<projectKey>/<repoKey>/v2/…` | Ollama's registry routes by path, for tools and tests; the Ollama client itself reaches a repository only on a host bound to it ([formats/ollama.md](formats/ollama.md) R-OLL-001, R-OLL-003, P2, built) |
| `/api/pub/<projectKey>/<repoKey>/…` | Dart and Flutter pub repositories: the repository URL is the hosted URL `PUB_HOSTED_URL`, a `hosted:` dependency and `dart pub token add` take, with the listings `api/packages/<name>`, their advisories, the archives below `packages/<name>/versions/` and the publishing flow below `api/packages/versions/` ([formats/pub.md](formats/pub.md) R-PUB-002, P2, built but the setup) |
| `/api/pypi/<projectKey>/<repoKey>/…` | The simple repository API and PyPI's upload API: the repository URL takes the uploads of Twine, uv and Poetry, `simple/` below it is the index of pip, uv and Poetry ([formats/pypi.md](formats/pypi.md) R-PYPI-002, P1) |
| `/api/rpm/<projectKey>/<repoKey>/…` | RPM repositories: the repository URL and a root below it are a `.repo` file's `baseurl`, with `repodata/repomd.xml` and the files it names, the packages, uploads by `PUT` and `signing-key.asc` ([formats/rpm.md](formats/rpm.md) R-RPM-014, P2, built) |
| `/api/rubygems/<projectKey>/<repoKey>/…` | RubyGems sources for `gem` and Bundler: the repository URL is the source a `Gemfile` and `gem sources` name, with the compact index (`versions`, `info/<name>`, `names`), the classic index (`specs.4.8.gz` and its siblings, `quick/Marshal.4.8/…`), the `.gem` files below `gems/` and RubyGems' push and yank below `api/v1/` ([formats/rubygems.md](formats/rubygems.md) R-GEMS-002, P2, built) |
| `/api/vsx/<projectKey>/<repoKey>/…` | VS Code extensions for the editors that read an Open VSX registry (VSCodium, code-server, Kiro, Devin Desktop, Theia): the repository URL is an Open VSX registry URL, with the editors' gallery below `vscode/gallery/`, the assets below `vscode/asset/` and Open VSX's read API below `api/` ([formats/vsx.md](formats/vsx.md) R-VSX-002, P2; the three classes built) |
| `/-/npm/v1/oidc/token/exchange/package/…` (host root) | npm trusted-publishing token exchange. npm resolves it against the registry's host root ([formats/npm.md](formats/npm.md) R-NPM-022). |
| `/v2/…` (host root) | The OCI distribution API (OCI format, P1), served below the one pattern `/v2/{rest...}` of the registry root, mounted through the enforcement point of the registry tokens' grants; the version check, `/v2/_catalog` and `/v2/_token` belong to the core, and the project key and the repository key are the first two path segments of a repository route ([formats/oci.md](formats/oci.md) R-OCI-001, R-OCI-003; [architecture.md](architecture.md) R-ARCH-005); no other route may use this prefix; on an endpoint without the `packages` family it answers `404` ([ha-and-helm.md](ha-and-helm.md) Q-HA-4, R-HA-041). On a host whose root is bound to one repository, the repository comes from the binding instead (Docker Engine mirrors, [endpoints.md](endpoints.md) R-EP-007, P1); on a host bound to a repository of a format that declares `BoundRegistry`, `/v2/<rest>` other than the core routes is that format's (Ollama, [endpoints.md](endpoints.md) R-EP-022, P2, built). |
| `/.well-known/…` (host root) | Reserved for discovery documents that clients fetch at the host root ([RFC 8615](https://www.rfc-editor.org/rfc/rfc8615)), Terraform's `terraform.json` on a host bound to a Terraform repository ([formats/terraform.md](formats/terraform.md) R-TF-002, built); no other route may use this prefix; every path below it that no format declares, and Terraform's on any other host, answers `404` ([endpoints.md](endpoints.md) R-EP-006). |
| `:8081/healthz`, `:8081/readyz`, `:8081/metrics` | Liveness, readiness, Prometheus metrics |

**INV-7 · Human identity.** Humans authenticate only through an external OpenID Connect provider
(authorization code flow with PKCE; e.g. Keycloak, Microsoft Entra ID, GitLab, Dex). Quader is a
relying party and stores no user passwords. Users are created just in time from ID-token claims;
group membership comes from a configurable claim and maps to Quader groups. One local
local administrator exists for bootstrap and recovery; its credential comes from a
Kubernetes Secret and it can be disabled.

**INV-8 · Tokens.** Quader issues its own credentials and never accepts an identity provider's
access token on package endpoints. Every Quader token is an opaque random string with a type
prefix, stored only as a SHA-256 hash, revocable immediately, with an expiry and a scope.

| Prefix | Token |
|---|---|
| `qdr_pat_` | Personal access token of a user |
| `qdr_sat_` | Service-account token |
| `qdr_cit_` | CI token from an OIDC exchange (short-lived) |
| `qdr_bst_` | Bastion token of a Bastion registration; accepted only by the Bastion interface ([bastion.md](bastion.md) R-BAS-004, Q-BAS-23) |
| `qdr_lnk_` | Link to one stored file; read only from the path of its route, stored hashed and sealed so its publisher is shown it again, without expiry ([storage.md](storage.md) R-STOR-112) |

Format: `<prefix><32 random bytes, base62><6-character base62 CRC32 of the preceding part>`, so
secret scanners can recognise and pre-validate a leaked token offline. On the Hugging Face format's routes the same token is also read in
the Hub's spelling `hf_qdr<type><rest>`, which llama.cpp sends; it is no type of its own
([identity-and-authentication.md](identity-and-authentication.md) R-AUTH-022, ADR-368). UI sessions are separate:
a server-side session row referenced by the `__Host-qdr_session` cookie (CSRF cookie
`__Host-qdr_csrf`, login-binding cookie `__Host-qdr_oidc_binding`, sealed login-flow cookie `__Secure-qdr_oidc_flow_*`;
[identity-and-authentication.md](identity-and-authentication.md) Q-AUTH-2). Clients present a
token as `Authorization: Bearer <token>`, as HTTP Basic password (any username; for NuGet and
other clients that only speak Basic) or as `X-NuGet-ApiKey` for NuGet pushes.

**INV-9 · Authorization.** Deny by default. Permissions are allow-only grants: a *permission
policy* binds principals (users, groups, service accounts, CI identity mappings) to resources
(repositories by key or pattern, narrowed by include/exclude patterns on paths or package names)
and the actions `read`, `annotate`, `deploy`, `overwrite`, `delete`, `manage`. A request's
effective permission is the union of the grants of its principal and the principal's groups, the role of a project member
([authorization.md](authorization.md) R-AUTHZ-026) and the actions a repository's service account holds on its repository
(R-AUTHZ-039, owner's decision of 2026-11-19, Q-AUTHZ-296), intersected with the presented token's scope and with the exposure of the endpoint the request
arrived on ([endpoints.md](endpoints.md) R-EP-013). Exposure is a ceiling that binds every subject,
administrators included (Q-EP-12); an endpoint without exposure rules (`exposure: all`, the default
endpoint's default) adds none. System administration is a separate role, not a repository action.
Every authorization decision can be audited.

**INV-10 · CI identity.** A CI job authenticates with an OIDC ID token that its CI system issues
(GitLab's `id_tokens:` keyword, GitHub's `id-token: write`, Bitbucket's `oidc: true`, a generic issuer's
equivalent; audience = Quader's base URL) and exchanges it at `POST /api/v1/auth/oidc/token` for a
short-lived `qdr_cit_` token. Quader validates the signature against the JWKS of the configured CI
issuer, and `iss`, `aud`, `exp`, `nbf`, `iat`. Identity mappings then match claims (`project_id`,
`ref`, `ref_protected`, `environment`, `pipeline_source`, …, as the CI system names them) and grant
permissions; a grant may be templated from claims (e.g. a package-name pattern derived from
`project_path`). A CI system's native job token (`CI_JOB_TOKEN`, `GITHUB_TOKEN`) is never accepted
(the owner, 2026-12-04, [ci-federation.md](ci-federation.md#q-ci-71--a-pipeline-signs-in-with-its-jobs-oidc-id-token-only)).

**INV-11 · Pull-through proxy.** A remote repository fetches from its upstream on a cache miss, and
fetches ahead only for a reason: the content of a version a client probed (named exactly that
version or file without fetching it, directly or through a virtual repository the remote serves it for), in the background right after the probe, while that
client's upstream budget has room and as the system's work, unless the repository turns it off ([repositories-and-proxy.md](repositories-and-proxy.md)
R-REPO-065, [usage-and-limits.md](usage-and-limits.md) R-LIM-037); what a person starts through the management API (a version, every
version of a package, a sub-section) and what a request for an allow starts for examination, each a row of the repository's download
queue ([remote-curation.md](remote-curation.md) R-CUR-010, R-CUR-011, R-CUR-015, built); and, in the mode
`mirror`, what its passes discover within the mirror's scope (R-REPO-050). What it delivers is decided by its delivery mode and rules
(R-CUR-001). It stores the binary in the blob store, caches metadata for a configurable
period, caches misses (negative cache), and serves stale metadata when the upstream is unreachable. Concurrent misses
for the same object are collapsed: in-process single-flight plus a Valkey lock across replicas. A
lock lost in a Valkey failover only causes a duplicate upstream fetch, which content addressing
makes harmless. URLs in upstream metadata are rewritten to point at Quader.

**INV-12 · High availability and horizontal scale.** Owner constraint; it cannot be deselected.
The production topology is HA PostgreSQL (e.g. CloudNativePG, Patroni, a managed service), HA
Valkey with Sentinel (one primary, at least one replica, at least three Sentinels; Quader finds the
primary through Sentinel and follows failovers), or a managed Valkey whose primary endpoint follows a failover (the owner,
2026-12-06, [ha-and-helm.md](ha-and-helm.md) Q-HA-540), and S3-compatible object storage. Single-instance
PostgreSQL or Valkey serve development only; the local development profile itself runs PostgreSQL
with a standby and Valkey with a replica and three Sentinels ([ha-and-helm.md](ha-and-helm.md)
R-HA-051). Capacity planning assumes the load exceeds one replica: load is shared by adding
replicas of a role. Each of the long-running roles `web` and `worker` runs at least two replicas
spread across nodes (topology spread constraints), each role behind a PodDisruptionBudget that
evicts one pod at a time; `web` replicas sit behind a Kubernetes Service without session affinity,
so any request may reach any replica. The `backup` role runs as a Job, not as replicas
([architecture.md](architecture.md) R-ARCH-024): one Job pod at a time, because an installation
runs one backup operation at a time, and no PodDisruptionBudget selects it, so a drain evicts it
without waiting for it. Its Job then retries: a retried backup skips what the evicted pod already
copied, and an evicted restore resumes where it stopped
([backup-and-restore.md](backup-and-restore.md) R-BAK-010, R-BAK-012, R-BAK-021). A node drain
causes no outage when each of `web` and `worker` has at least two replicas on different nodes: a
replica that is shut down stops being ready, waits for endpoint removal, lets in-flight requests
finish within the termination grace period, and releases its jobs to other replicas. PostgreSQL
connections do not grow without bound with the replica count: the main pool may run through a
transaction-mode pooler; only `worker` replicas hold session connections, for their leases,
besides the one-off `quader migrate` and `quader backup` processes
([architecture.md](architecture.md) R-ARCH-019, Q-ARCH-14; the budget in
[ha-and-helm.md](ha-and-helm.md) R-HA-016). Valkey being unavailable degrades Quader and is
alerted on, but does not make replicas unready ([ha-and-helm.md](ha-and-helm.md) R-HA-057):
request collapsing and negative caching of remote repositories work per replica only, so an
object may be fetched from its upstream once per replica; rate limits are approximated per
replica, at the configured values divided by the live replicas of the role; changes reach the
other replicas at the speed of the change-log poll instead of at once, and signals wait for their
consumers' next poll.

The remaining HA rules: the `web` replicas sit behind a Kubernetes Service and an Ingress or
Gateway route, and readiness is tied to PostgreSQL and process health
([operations-and-observability.md](operations-and-observability.md) R-OPS-001). Object storage
gates only a replica's first readiness (startup check, [storage.md](storage.md) R-STOR-035).
Afterwards S3 failures degrade blob requests one by one through the circuit breaker and are
reported and alerted on, while running replicas stay ready; continuous gating on object storage is
the opt-in `health.require_object_store: true` ([storage.md](storage.md) Q-STOR-1,
[ha-and-helm.md](ha-and-helm.md) Q-HA-1,
[operations-and-observability.md](operations-and-observability.md) Q-OPS-2). Replicas coordinate
through PostgreSQL (the durable job queue, the change log of [architecture.md](architecture.md)
R-ARCH-018, and leases whose loss would corrupt data) and Valkey (request collapsing, the negative
cache of remote repositories, rate-limit counters with cluster scope, the fast path of change
messages and signals); [architecture.md](architecture.md) R-ARCH-030 assigns each mechanism.
PostgreSQL and Valkey high availability and S3 durability come from the platform
(e.g. CloudNativePG, Patroni, Amazon RDS; Valkey with Sentinel; AWS S3); the chart consumes them
and does not bundle production instances.

**INV-13 · Deployment.** The Helm chart `quader` in `deploy/helm/quader` is the supported
deployment; the chart `quader-bastion` in `deploy/helm/quader-bastion` deploys the role `bastion` and
nothing else ([bastion.md](bastion.md) R-BAS-045). The chart `quader` renders one Deployment per role (`api`, `packages`, `worker`, and
the units of the role `scanner` while their scanning is on, INV-2), the backup CronJob, a migration
Job hook, Services, an Ingress or Gateway route, PodDisruptionBudgets, HorizontalPodAutoscalers,
a ServiceMonitor and NetworkPolicies. No ReadWriteMany volume is used anywhere: scratch space is
`emptyDir` or a generic ephemeral volume (ReadWriteOnce, deleted with its pod). A role that ever
needs persistent local storage gets one ReadWriteOnce volume per pod; the only one planned is the
optional persistent cache volume of the role `bastion` ([bastion.md](bastion.md) R-BAS-030). Secrets
come from existing Kubernetes Secrets; S3 credentials from workload identity (IRSA and similar)
or static keys.

**INV-14 · MVP formats.** npm (clients: npm, pnpm, Yarn classic and Berry) and NuGet v3 (dotnet
CLI, nuget.exe, Visual Studio), each with local, remote and virtual repositories. NuGet v2
(OData) is P2.

**INV-15 · Configuration.** One YAML file (`/etc/quader/quader.yaml`), every key overridable by
an environment variable `QUADER_<SECTION>_<KEY>`; secrets are referenced from files or
environment variables, never written inline into a ConfigMap. Repositories, permissions and CI
identity mappings (INV-10) live in PostgreSQL and are managed through the API and UI. Login
providers, including their claim mapping and group rules, are file configuration only
([identity-and-authentication.md](identity-and-authentication.md) R-AUTH-004). Endpoints are split
by lifecycle ([endpoints.md](endpoints.md) Q-EP-2): their network binding (listener, hosts, wildcard
host, host-root bindings, base URL, certificates, pool, surface, accepted credentials, exposure
mode, cache-fill policy, rate-limit class) is file configuration, while the exposure rules of an
endpoint live in PostgreSQL and are managed through the API and UI, audited. A declarative
bootstrap file (configuration as code) is P1.

**INV-16 · Observability and audit.** Structured JSON logs through `log/slog`; Prometheus
metrics prefixed `quader_`; optional OpenTelemetry traces over OTLP. Audit events (actor,
action, repository, path, outcome, source) are stored in PostgreSQL and emitted to the log
stream.

**INV-17 · UI.** The Angular UI uses only public, documented endpoints: the operations of the
OpenAPI document (`/api/v1/…` and `/files/…`) and the browser sign-in flow under `/auth/…`. It
has no private UI endpoints, so every UI action is scriptable.

**INV-18 · No state between requests on a replica.** No request may depend on state that an
earlier request left in one replica's memory or local disk. A protocol that spans several requests
(chunked or resumable uploads, login polling, paged listings) keeps its state in PostgreSQL or
Valkey and its data in S3 (multipart uploads), so consecutive requests may land on different
replicas. Local disk is scratch space for one request or one job only. Owner constraint since
2026-10-28 (random distribution by the Kubernetes Service).

**INV-19 · Backup.** `quader backup create` produces a consistent backup of the service: a
transactionally consistent snapshot of Quader's PostgreSQL data together with every blob that
snapshot references, written to a configurable S3 target (endpoint, bucket, prefix, credentials,
retention). The chart schedules it as a CronJob; `quader backup restore` restores a backup into an
empty installation, and an interrupted restore of the same backup resumes where it stopped
([backup-and-restore.md](backup-and-restore.md) Q-BAK-10). Valkey is not part of a backup
(INV-3). Owner constraint since 2026-10-28; format and procedure in
[backup-and-restore.md](backup-and-restore.md).

**INV-20 · Transport encryption on every connection.** Every connection that Quader or a component of this
repository makes or accepts can run with TLS, Quader's own listeners included. TLS material that Quader presents or
trusts is reloaded without a restart. The product does not depend on a connection being plaintext inside a cluster.
This is the owner constraint of 2026-10-29, recorded as [ADR-127](../decisions.md#adr-127--transport-encryption-on-every-connection-quaders-listeners-included).
An installation may set `tls.enabled: false` (H-38); the invariant forbids a design that needs plaintext, not that
choice. The plaintext switches are explicit and named: `tls.enabled: false` (chart), `server.tls` left empty,
`tracing.allow_insecure: true` (an `http://` collector endpoint or `OTEL_EXPORTER_OTLP_INSECURE=true`, refused without it,
[Q-OPS-35](operations-and-observability.md#q-ops-35--tls-to-the-span-collector)) and the `sslmode`/`tls` keys of each client.

## Requirement format

```markdown
### R-NPM-012 · Publish times and release-age policies
Priority: **MVP** · Covers: PKG-NPM-027

Normative text (MUST/SHOULD/MAY in the RFC 2119 sense), data model, API, configuration,
acceptance criteria.
```

- The heading and the `Priority:` line are machine-read; `Covers:` lists catalog IDs or says
  `quader-only`. A requirement ID stands under one heading only: a fenced example quotes a real requirement word for word, as the one
  above does ([Q-ARCH-1496](architecture.md#q-arch-1496--a-requirement-id-stands-under-one-heading-and-a-fenced-example-quotes-its-heading)).
- Configuration values are marked `# default (proposed)` or `# example`. The copies of the charts' values files
  (R-HA-031, R-BAS-046) follow the values files instead: every value there is its default, and a comment says only what
  the name does not (owner, 2026-11-04).
- Every page ends with `## Decisions` followed by `## What this does not cover`.
- `## Decisions` opens with one sentence: each question below was decided by the development agent
  from the listed options, and the choices stand until the owner objects. Each question is a
  block headed `### Q-<AREA>-<n> · <title>`; other pages link to these headings, so a published
  heading keeps its wording. A block holds, in this order: the status line, optional context, an
  options table, the choice, the rationale (including the condition under which the development
  agent would revisit the choice), and what the choice changed in the spec. A decision that changes
  an invariant says so and lists the edit to this page as a cross-page consequence. A question
  raised later goes into the same section and is decided in the same form. The index in
  [decisions.md](../decisions.md#decisions-by-the-development-agent) is generated from these blocks by
  `go run ./internal/tools/coverage`: its row repeats the title, the status line's value, the first sentence of the
  choice and the ADRs the block names, so anything a row should say is written in the block.

  ```markdown
  ### Q-<AREA>-<n> · <title>

  Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

  | Option | What it means | For | Against |
  |---|---|---|---|
  | (a) … | … | … | … |

  **Choice:** (a) — …

  **Rationale:** … The development agent would revisit this if …

  **Applied in the spec:** R-<AREA>-…: …; cross-page: INV-… in README.md.
  ```

- Security-relevant gaps that stay open go into `## What this does not cover` as
  `### H-<n> · <title>`. H numbers are unique across all pages of this directory and of
  [docs/security](../security/README.md); a new item takes the next free number. Each item names the
  component, the subject it affects, whether it is live or dormant (and which requirement makes it live),
  and what makes it real. Once the mechanism is built, the security page of its perspective links the
  item under its number; the heading stays here.

## Pages

| Page | Requirement prefix | Scope |
|---|---|---|
| [architecture.md](architecture.md) | `R-ARCH` | Components, Go and Angular code layout, request paths, format plug-in interface, background jobs, caching |
| [repositories-and-proxy.md](repositories-and-proxy.md) | `R-REPO` | Repository model and API, virtual resolution, the built-in project `upstream` with the product's well-known repositories, their state, the admin operations and the placeholders of virtual repositories (R-REPO-066 to R-REPO-074), pull-through proxy semantics, the mirror mode of remote repositories (background passes as jobs on the queue `mirror`, discovery, bounds, throttling, clients first, status; R-REPO-050 to R-REPO-059), proxy state across replicas, without Valkey and during a drain (R-REPO-049) |
| [storage.md](storage.md) | `R-STOR` | Blob store on S3, metadata schema, upload/download pipeline, garbage collection, quotas, cleanup, storage work per role and across replicas, storage state in backups |
| [identity-and-authentication.md](identity-and-authentication.md) | `R-AUTH` | OIDC login, sessions, users, groups, service accounts, tokens, client authentication |
| [authorization.md](authorization.md) | `R-AUTHZ` | Permission model, visibility levels and the wiki, evaluation, package ownership, administration roles |
| [ci-federation.md](ci-federation.md) | `R-CI` | CI OIDC token exchange for GitLab, GitHub, Bitbucket and generic issuers, provider profiles, identity mappings, the CI view, picking a pipeline at its provider |
| [formats/npm.md](formats/npm.md) | `R-NPM` | npm registry protocol, local/remote/virtual behavior |
| [formats/nuget.md](formats/nuget.md) | `R-NUGET` | NuGet v3 protocol, symbols, local/remote/virtual behavior |
| [formats/oci.md](formats/oci.md) | `R-OCI` | OCI distribution API under `/v2/` for container images and other OCI content (Docker image manifests included): token service, uploads across replicas, indexes, referrers, deletion, remote in both modes with the mirror's discovery of images, tags and platforms, virtual resolution, bound hosts (phase T-16) |
| [formats/debian.md](formats/debian.md) | `R-DEB` | APT repositories for Debian and Ubuntu: the format `deb`, uploads with suites and components, indexes built by a job as signed snapshots served by hash, a signing key per repository with rotation, remotes that pass upstream releases through and verify them, the mirror of an APT archive, virtual repositories that merge and re-sign (phase T-17) |
| [formats/ansible.md](formats/ansible.md) | `R-ANS` | Ansible Galaxy repositories: the format `ansible` for collections (publish with import tasks, install, immutability), roles by translation through remotes, the public Galaxy as a remote with a mirror, virtual merge, the `Token` scheme of the Galaxy clients, the import of an existing Galaxy, setup and tests (unit F0) |
| [formats/terraform.md](formats/terraform.md) | `R-TF` | Terraform and OpenTofu registries (built): the format `terraform` for modules and providers in one repository, service discovery on a host bound to it (the main host included), module and provider publish and the registry protocols, a generated RSA signing key per repository that signs `SHA256SUMS`, the download grant for the URLs the clients fetch without a credential, `TF_TOKEN_<host>` for CI pipelines, remotes of registry.terraform.io and registry.opentofu.org (providers through the network mirror, GitHub-hosted modules cached), virtual merge, key rotation, setup and tests |
| [formats/generic.md](formats/generic.md) | `R-GENERIC` | Generic format: raw files at free-form paths; the local class (MVP, M1, Q-ROAD-1) with descriptor, flat layout, request classification, deploy, download, patterns and settings; the remote and virtual classes and cross-format copy (P1) |
| [formats/clamav.md](formats/clamav.md) | `R-CLAMAV` | ClamAV definitions: the format `clamav` of the one system repository `upstream/clamav`, one package per database, the metadata of each version, the endpoint a stock `freshclam` updates from with `PrivateMirror`, answers that never put a client on a cool-down (no `403`, no `429`), the client setup (with a token, a client certificate, or a plain download), the admission of a ClamAV installation by its client certificate on an endpoint of its own, what the format leaves out |
| [formats/huggingface.md](formats/huggingface.md) | `R-HF` | Hugging Face models and datasets: model repositories, phase L1 (block L; built): the format `huggingface` for remote repositories of the Hub's read API, the endpoint as `HF_ENDPOINT`, branches and tags resolved to commits by a stored model info, files stored and verified by commit, `HEAD` of `resolve` answered from a commit's listing, errors in the Hub's shape, files up to 50 GB, probes; phase L3 (built): local and virtual repositories, uploads by `hf upload` through the LFS batch or Xet, branches and tags, removal to the trash, Xet downloads above a threshold (50 GB by default; built in both classes); datasets (partly built: names, paths and routes): the Hub's second repository type in every class of the same repositories, the package `datasets/<org>/<name>`, a remote's convert refs and gated datasets, the dataset card's facts, the client `datasets` |
| [formats/ollama.md](formats/ollama.md) | `R-OLL` | Ollama models, phase L2 (block L; built): the format `ollama` with local, remote and virtual repositories, reached by `ollama pull` and `ollama push` on a host bound to the repository, the token handshake signed with the Ollama server's key, blobs whose `Location` carries a grant for the parts, models up to 150 GiB pushed and fetched, the presets `registry.ollama.ai` and Hugging Face's GGUF view |
| [formats/pypi.md](formats/pypi.md) | `R-PYPI` | Python package indexes, phase F2 (block B; the classes local, remote and virtual built): the format `pypi` with local, remote and virtual repositories, the simple repository API in HTML and JSON by `Accept`, uploads by Twine, uv and Poetry, one project per normalized name and PEP 440 versions, file names published once, wheels' core metadata, yanked versions, the preset pypi.org with its file host, the merged pages of a virtual repository, the Python runtime's end of life |
| [formats/helm.md](formats/helm.md) | `R-HELM` | Helm chart repositories, phase F3 (block B; built): the format `helm` with local, remote and virtual repositories, an `index.yaml` computed from the stored charts with relative URLs, uploads through ChartMuseum's API for `helm cm-push` and `curl` and through `/files/`, chart names and SemVer versions as Helm reads them, a version published once, provenance files, remotes that read an upstream index once into rows and serve its archives from any host, the presets, the merged index of a virtual repository, the Kubernetes runtime's end of life |
| [formats/go.md](formats/go.md) | `R-GO` | Go modules, phase F6 (block B; built): the format `go` with local, remote and virtual repositories, the module proxy protocol for `GOPROXY`, a version published once by `PUT` of its module zip with the files the go command would zip, module paths as written and canonical versions, a remote of proxy.golang.org whose zips and `go.mod` files are checked against the checksum database, the database relayed to clients, the merged lists of a virtual repository, the preset proxy.golang.org |
| [formats/maven.md](formats/maven.md) | `R-MVN` | Maven repositories, phase F7 (block B; built): the format `maven` with local, remote and virtual repositories in the Maven 2 layout for Maven and Gradle, releases that never change and timestamped snapshot builds in one repository, `maven-metadata.xml` computed from the stored files, checksum files and `.asc` signatures, Maven Central and two more presets, the merge of a virtual repository, the screens, the setup and the tests |
| [formats/rpm.md](formats/rpm.md) | `R-RPM` | RPM repositories for dnf, yum and zypper (built, but for R-RPM-028's list of the packages that depend on one; the owner's order of 2026-12-17): the format `rpm` with local, remote and virtual repositories, metadata roots at a folder depth, `repomd.xml` and its files built per root from entries rendered once per package and signed with the repository's key, rotation by announcing the next key, uploads by `PUT`, group, module and advisory files beside a root, remotes that pass a distribution's tree through and check its signature, virtual repositories that merge advisories, groups and modules and sign with their own key, presets of Rocky Linux, AlmaLinux, CentOS Stream, Fedora, EPEL and openSUSE |
| [formats/alpine.md](formats/alpine.md) | `R-APK` | Alpine and OpenWrt apk repositories (built): the format `apk` with local, remote and virtual repositories, architecture directories below a free path, the two indexes `APKINDEX.tar.gz` and `Packages.adb` built per directory and signed with the repository's own RSA key, the key files clients install in `/etc/apk/keys/`, a package published once by `PUT`, a remote that passes Alpine's and OpenWrt's trees through and stores an index only when an upstream key verifies it, a virtual that merges and re-signs, OSV's `Alpine` advisories by branch and origin, a v2 package's signature, the setup with `.netrc` on Alpine and the URL on OpenWrt, and the e2e set `apk` |
| [formats/conda.md](formats/conda.md) | `R-CONDA` | Conda channels (built): the format `conda` with local, remote and virtual repositories, one repository one channel, CEP-16's sharded index for every class and the classic `repodata.json` beside it, a file published once by `PUT` and read from its `info/index.json`, a remote of conda-forge or bioconda that passes its upstream's shards and holds each file to its record, a virtual that takes each package name from the first member that has it, the classic index of a virtual built by a job, credentials from `.netrc`, no advisories |
| [formats/cargo.md](formats/cargo.md) | `R-CARGO` | Cargo registries for Rust crates, block D (built, but for R-CARGO-015's removal of a leading `sparse+`): the format `cargo` with local, remote and virtual repositories, the sparse index and Cargo's web API, a bare token on Cargo's routes, a version published once with its line from Cargo's publish, yank, a remote of crates.io whose crate files are checked against their lines, the merged index files of a virtual repository, the preset crates.io |
| [formats/composer.md](formats/composer.md) | `R-COMPOSER` | Composer repositories for PHP packages (the owner's choice of 2026-12-18; built): the format `composer` with local, remote and virtual repositories, Composer 2's minified metadata documents, archives uploaded with `PUT` and served once per version, a remote of Packagist or Drupal's registry whose archives Quader fetches from the version-control hosts and Drupal's file server with no `source` passed on, the merged documents of a virtual repository, the advisories Composer asks answered from Quader's data, the presets Packagist and Drupal |
| [formats/rubygems.md](formats/rubygems.md) | `R-GEMS` | RubyGems sources for Ruby gems, block D (built): the format `rubygems` with local, remote and virtual repositories, the compact index for every class and the classic index `gem install` needs, written with a Ruby Marshal writer in Go, a `.gem` read as a YAML node tree and published once, push and yank with RubyGems' bare key, a remote of rubygems.org whose `versions` grows by its tail and whose gems are checked against their info lines, a virtual that serves each gem name from one member with an index a job builds by appending, the gem's X.509 signatures and push attestations, the setup for Bundler and `gem`, the screens and the e2e set |
| [formats/conan.md](formats/conan.md) | `R-CONAN` | Conan remotes for C and C++ packages (the owner's order of 2026-12-19; local, remote and virtual repositories built but for the format's screens): the format `conan` with local, remote and virtual repositories for Conan 2's server API v2, recipe revisions and binaries with package revisions as rows, the login that hands back the token it was sent, uploads file by file completed by the manifest and checked down to the archives' members, a remote of ConanCenter whose answers are rendered anew and whose files are checked against their revision, a virtual repository that answers `latest` from its first member and merges revisions and binaries so a lockfile's pin is found, recipe facts read from `conanfile.py` without running it, no advisories (OSV holds no Conan data), the preset ConanCenter, the setup, the screens and the e2e set |
| [formats/pub.md](formats/pub.md) | `R-PUB` | Dart and Flutter pub repositories, the owner's order of 2026-12-19 (the three classes built; the setup and the client's end-to-end set to come): the format `pub` with local, remote and virtual repositories, the hosted pub repository specification version 2 for `dart pub` and `flutter pub`, listings rendered from rows, archives below the hosted URL published once through the upload that commits and the finalize that confirms, refusals in the JSON, XML and `Bearer realm="pub"` challenge the client prints, retraction and discontinuation through the platform's operations, a remote of pub.dev whose archives are fetched by the listing's `archive_url` and checked against `archive_sha256`, a virtual that merges by version, the advisories the client asks answered from OSV's `Pub`, a sixth error shape of the Bastion, the setup with `PUB_HOSTED_URL` and `dart pub token add`, the screens and the e2e set |
| [formats/vsx.md](formats/vsx.md) | `R-VSX` | VS Code extensions, the owner's order of 2026-12-20 (the three classes built, the e2e set too; the screens of a local and a virtual not yet): the format `vsx`, a local repository that takes `ovsx publish` and answers from its own rows, a virtual one that merges its members by version and platform and publishes to its deploy target, a remote of Open VSX read through its REST API and checked per `.vsix` (identity, `.sha256`, Open VSX's Ed25519 signature), the gallery API of the VS Code family and Open VSX's read API answered from rows, the editors that take another gallery from a setting, a policy or the environment and not VS Code itself, no preset of the Visual Studio Marketplace by its terms, advisories from OSV's `VSCode`, blocking by publisher and name, a minimum release age, the control manifest the editors read, the preset Open VSX, the setup, the screens and the e2e set |
| [formats/hex.md](formats/hex.md) | `R-HEX` | Hex repositories for Elixir, Erlang and Gleam packages, the owner's order of 2026-12-20 (a local repository's publish, signed registry, documentation, retirement, revert and copies, a remote of hex.pm and a virtual repository built): the format `hex` with local, remote and virtual repositories for Mix with the Hex client 2.8.0 and rebar3 3.28.1, a registry of signed Protocol Buffers resources rendered from rows and signed with each repository's own RSA key, which the client is set up to trust as its `hexpm` (a remote's key a change of the platform), `mix hex.publish` with answers in the Erlang term format, documentation, retirement and revert, a remote of hex.pm verified with hex.pm's root keys, key lists and freshness header whose held versions stay listed, a virtual that merges by version, advisories from OSV's `Hex` in the registry, the preset hex.pm, the setup without the client's OAuth exchange, the screens and the e2e set |
| [formats/cran.md](formats/cran.md) | `R-CRAN` | CRAN-style repositories of R packages, the owner's order of 2026-12-20 (a local repository's uploads built): the format `cran` with local, remote and virtual repositories, R's repository layout with the index in three forms rendered from rows (`PACKAGES`, `.gz` and an `.rds` Quader writes), archived versions below `Archive/` with `Meta/archive.rds`, the Windows, macOS and R 4.6 binary trees, the upload by `PUT` at the path R reads with a binary's directory checked against its `Built`, remotes of the CRAN cloud mirror, Bioconductor and an R-universe whose indexes are re-rendered and whose files are checked against `SHA256` or `MD5sum`, a strict reader of an upstream's `archive.rds`, a virtual that takes each name from the first member that lists it, R 4.6's `SHA256.sig`, the advisories of OSV's `CRAN`, the setup with a netrc file and one repository named `CRAN`, the screens and the e2e set |
| [backup-and-restore.md](backup-and-restore.md) | `R-BAK` | Backup job, backup format in S3, consistency with garbage collection, restore, retention |
| [ha-and-helm.md](ha-and-helm.md) | `R-HA` | High availability, failure modes, upgrades, backup CronJob and restore Job (chart side), platform backup (PITR, bucket versioning), disaster recovery, Helm chart values |
| [operations-and-observability.md](operations-and-observability.md) | `R-OPS` | Health, metrics, logs, audit, Valkey and coordination observability, operational signals and alerts, maintenance operations, webhooks, configuration as code |
| [api-and-ui.md](api-and-ui.md) | `R-API`, `R-UI` | Management API conventions and surface, Angular UI information architecture |
| [endpoints.md](endpoints.md) | `R-EP` | Endpoints: a client listener per endpoint with its hosts (exact and one wildcard), base URL, certificates by SNI and optional pool; identification by listener and `421` for foreign hosts; surface and accepted credentials per endpoint, endpoint-bound tokens; host-root bindings and where host roots are needed; exposure rules as a ceiling in the decision point, their API and screen; filtered metadata, URLs, cache keys and cache fill per endpoint; chart rendering and observability |
| [vulnerability-scanning.md](vulnerability-scanning.md) | `R-VULN` | Vulnerability scanning by package identity: the advisory mirror from the OSV dumps of the served ecosystems (GitHub Advisory Database, OpenSSF malicious packages) and the CISA known-exploited list, online and offline synchronization on `worker`, matching with each format's version order and the rule for claimed names, findings with severities, triage statuses and history, download blocking of malicious versions, `npm audit` and NuGet audit answered from Quader's data, the vulnerability report in API and UI, operations, backups and replicas; the scanning of container images in the role `scanner`, and its detection in the scanner pod with the database read-only there (R-VULN-048, R-VULN-049) |
| [malware-scanning.md](malware-scanning.md) | `R-MAL` | Malware scanning of every downloaded artifact with ClamAV (owner, 2026-11-20): one verdict per blob digest and its states, the worker's job and its order, the malware scanner (a kind of the role `scanner` with `clamd` beside it) and its read of one blob through the scan listener, the unpacking of `ar` and zstd, the limits, the updater `malware-updater-freshclam` and the repository `upstream/clamav` with the verification and the cleanup of its sets, rescans, the gate in the two serve points with each format's answer and the bounded wait, the installation's switch **Only checked artifacts can be downloaded** and a repository's stricter-only setting, the release by the instance auditor, the API, the settings page, the status at a file and the security dashboard's malware view, operations, defaults and their cost, tests |
| [signatures.md](signatures.md) | `R-SIG` | Signatures on artifacts of every format, stage 1 (owner, 2026-11-21): the store of signature objects, signatures and their attachments, once per content and per repository; the read, the integrity check of each scheme (Sigstore bundles, the older cosign layout, Notation, NuGet's CMS, OpenPGP, npm's registry signature, raw keys) and the trust step per scope with its states; time and its proofs; the artifact's badge and the three states without one; the origin of an upload; the worker's job and the recomputation of trust without reading an artifact; the bounds on hostile containers and the libraries; trust anchors of four kinds, shipped, from the Helm values, the administrator's and a project's with the administrator's switch; blocked signers; the format contract's declaration and kit check 18; OCI's referrers and attachment tags in no list and following their image, the background fetch of a remote's signatures, npm's keys and attestations endpoints, NuGet's embedded signature, Debian's signed index, Ansible's `signatures[]`, generic sibling files; the API, the screens, the security dashboard's view; audit events, metrics, alerts, configuration, backups, tests; what stage 3 finds; stage 2, Quader signs: one signing identity per installation from the Helm values or the admin area, the job `signing` in the worker, npm's registry signatures of local packages and their keys, a receipt attestation of every artifact in a Sigstore bundle, as an image's referrer or through the API; stage 3, the gate per repository: a detail setting "only artifacts with a verified signature", optionally of chosen anchors, on every class of every format but Debian, judged at download from the stored verdicts in the repository's scope, what the format names as an artifact, an image's index covering its platforms, narrowings subtracted at the gate, the pending case with a bounded wait, each client's answer, the order with the malware gate and the vulnerability block, releases per repository, the preview and the impact before a change |
| [bastion.md](bastion.md) | `R-BAS` | The Bastion ("Bastion by Quader"): the role `bastion` and its chart `quader-bastion`; the Bastion token and registrations on the main installation; the Bastion interface (handshake, credential and read check, read shapes, marking of responses, write refusal by probe, revocation feed, download intake) and its own version; serving without format knowledge: the mirrored URL space, fetching with the caller's token, answers and their validity, shared and per-caller documents, the negative cache, the concurrency budget; the main installation unreachable; the cache on an own bucket or a local volume; optional Valkey; blocking in two stages; audit, metrics, alerts, the chart's values and the test suites |
| [usage-and-limits.md](usage-and-limits.md) | `R-LIM` | Download limits and usage (W-26, owner's decisions of 2026-11-19): the subject of a request (users with their sessions and personal tokens, technical tokens, CI projects, anonymous addresses), the figures and what they count in every format, profiles, assignments at the instance, a project and a repository with their resolution, the ceilings of a remote, counters across replicas and their cost, the answer at each limit, pacing, parallel transfers, blocks after refused requests, Audit and Enforce, the usage store and its overview, the API, the format contract's rule, the hook of W-25's background downloads |
| [remote-curation.md](remote-curation.md) | `R-CUR` | Curating a remote repository (owner, 2026-11-23, task T-24; built): the delivery mode (everything except what is blocked, or only what is allowed) and the delivery rules on a sub-section, a package or a version, which replace a remote's include and exclude patterns; the refusal before a fill, at the serve point as the fourth check of the one decision, and in documents, each format's answer, virtual repositories and Bastions; the upstream catalogue as a declared port of the format contract (search by the upstream or by Quader over an index it holds, levels, lookup by exact name, versions with what the upstream tells), its budget, cache and bounds; downloads ahead of a client at three levels with a preview and bounds; the download queue of a repository with its states, failures in the failure's own words and retries, the probe's background download as a row of it; fetching for examination and what each gate does to it; requests for an allow with the examination they start; the retention of what is not delivered; future versions and the mirror's scope; the tabs Upstream and Downloads; audit, metrics, configuration, tests; what later formats would declare |
| [import.md](import.md) | `R-IMP` | Import tooling: `quader admin import` for npm and NuGet copies the packages of an existing registry into a local repository through the target's own publish protocol with the operator's token (so permissions, digests, immutability, audit, vulnerability evaluation and quota apply); the source's address, credential and egress rules, naming the packages, the strongest-digest verification, what is kept and not kept, outcomes and conflicts, resume after an interruption, politeness towards the source, and the seam for another format |
| [agent.md](agent.md) | `R-AGENT` | The agent (owner, 2026-12-14; built): a chat in Quader's UI on the OpenAI-compatible model endpoint the instance administrator enters, which reads with the user's rights and prepares views and forms that only the user's click saves; turns streamed in a UI session, the history in the browser only, per-user limits of turns and tokens, no content logged; the tool registry of every view and form, no token value to the model; the chat panel; the manual's search (the binary `docs-search` over a read-only PostgreSQL with pgvector each release fills, hybrid search fused by reciprocal rank, `search_docs` and `read_page`, its own pod started on request); the public MCP endpoint with its abuse limits, and `llms.txt` |
| [terraform-provider.md](terraform-provider.md) | `R-TFP` | The Terraform provider `quader` and the module `quader-project` (owner, 2026-12-10; built): the provider on the plugin framework for Terraform and OpenTofu from 1.11, its home in this repository, its version and release, a static token or the CI token of a provisioning pipeline, what every resource does alike (import IDs, ETag, idempotency, retries, the authorization epoch, jobs), projects, members, repositories with generated format blocks, write-only secrets, policies and CI mappings, data sources, the module, the pipeline snippet, the relation to configuration as code |
| `builds.md` (not yet written) | `R-BLD` | Build records, their API, retention, promotion and storage: the record schema and its PostgreSQL tables, the API and permissions ([authorization.md](authorization.md) R-AUTHZ-027), mapping of CI job names to build names, promotion, run retention and the retention hooks of [storage.md](storage.md) R-STOR-043. P1; written before P1 build work starts (milestone M9), and the page that creates it turns `builds.md` in this cell into a link to itself. One owner, decided the same way three times: option (a) of [Q-AUTHZ-8](authorization.md#q-authz-8--spec-page-for-build-metadata), [Q-STOR-3](storage.md#q-stor-3--owner-of-build-records) and [Q-API-5](api-and-ui.md#q-api-5--owning-page-for-build-information); build records are not deferred to P2. It must provide R-STOR-043's contract: a run has a name, a number, a start time and its files as repository, path and SHA-256, and records live in PostgreSQL tables, not as repository items. |
