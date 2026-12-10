# Terraform and OpenTofu registries

Status: specification; the local class's modules and providers are **built**, with discovery on a bound host, the download grant of
their files and the repository's signing key (TF-1 to TF-4, [developer/terraform.md](../../developer/terraform.md)); the rest is not. The owner's decision of 2026-12-10 puts the Terraform registry ahead of Hugging Face, so that a
Status: specification; the local class's modules are **built**, with discovery on a bound host, the download grant of their archives
and the client surface of modules: the snippets, the CI snippet, the screens and the e2e set with the three clients
(TF-1 to TF-3 and TF-5's first part, [developer/terraform.md](../../developer/terraform.md)); the rest is not. The owner's decision of 2026-12-10 puts the Terraform registry ahead of Hugging Face, so that a
CI pipeline can provision a Quader installation with Terraform or OpenTofu and fetch Quader's provider and the team's modules from a
Quader repository. Phase A (packages TF-1 to TF-5: local modules and providers, discovery on a bound host, the signing key, the download
grant, the client surface) is what that pipeline needs; phase B (TF-6 to TF-9: remotes, virtual repositories, key rotation) completes
the format, and both go before Hugging Face (the owner, 2026-12-10: "Phase A und B vor HF"). The pipeline's state lives outside Quader
(Q-TF-19). The packages, their order and their cost are in the format's plan
([terraform-registry-plan.md](../../projektplan/plans/terraform-registry-plan.md)).

This page specifies how Quader serves the registry protocols of Terraform and OpenTofu: the format `terraform` for local, remote and
virtual repositories; how a host bound to a repository answers service discovery; how a local repository takes module archives and
provider releases; the module and provider registry protocols it answers; the signing key of a repository and what Terraform verifies
with it; how a token reaches the clients and how the URLs they fetch without one are authorized; how a remote repository serves the
providers of registry.terraform.io and registry.opentofu.org through the network mirror protocol and their modules through the registry
protocol; how a virtual repository merges its members; the client setup; and the test suites. Mechanisms shared by all formats are owned
by other pages and only refined here:

| Topic | Owner |
|---|---|
| Host-root bindings, the reserved prefix `/.well-known/`, the download grant | [endpoints.md](../endpoints.md) (R-EP-006, R-EP-007, R-EP-021) |
| Repository model, virtual resolution, remote request path, mirror engine, the reindex operation | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-009, R-REPO-016, R-REPO-024, R-REPO-065) |
| Items, blobs, the upload pipeline, the trash can, checksum files from Quader's digests | [storage.md](../storage.md) (R-STOR-003 to R-STOR-005, R-STOR-010, R-STOR-022, R-STOR-071) |
| Credential sources, challenges, tokens | [identity-and-authentication.md](../identity-and-authentication.md) (R-AUTH-001, R-AUTH-002, R-AUTH-038) |
| Actions, patterns, ownership, claims, the virtual gate | [authorization.md](../authorization.md) (R-AUTHZ-005, R-AUTHZ-007, R-AUTHZ-009, R-AUTHZ-018) |
| Format contract, stored-secret key ring, untrusted input, read budget | [architecture.md](../architecture.md) (R-ARCH-008, R-ARCH-009, R-ARCH-021, R-ARCH-027, R-ARCH-028) |
| CI token exchange, lifetime, snippets | [ci-federation.md](../ci-federation.md) (R-CI-007, R-CI-016, R-CI-027) |
| Signatures, publisher and registry roles, the gate | [signatures.md](../signatures.md) (R-SIG-002, R-SIG-022, R-SIG-063) |

Covers: [formats/terraform.md](../../features/formats/terraform.md) (`PKG-TF-*`); the section [Catalog coverage](#catalog-coverage)
lists every entry with what is built, what stays and what is not offered.

External references, normative wherever this page does not say otherwise (read on 2026-12-10):
[remote service discovery](https://developer.hashicorp.com/terraform/internals/remote-service-discovery),
[module registry protocol](https://developer.hashicorp.com/terraform/internals/module-registry-protocol),
[provider registry protocol](https://developer.hashicorp.com/terraform/internals/provider-registry-protocol),
[provider network mirror protocol](https://developer.hashicorp.com/terraform/internals/provider-network-mirror-protocol),
[login protocol](https://developer.hashicorp.com/terraform/internals/login-protocol),
[CLI configuration](https://developer.hashicorp.com/terraform/cli/config/config-file),
[publishing providers](https://developer.hashicorp.com/terraform/registry/providers/publishing), and OpenTofu's copies of them
([module protocol](https://opentofu.org/docs/internals/module-registry-protocol/),
[provider protocol](https://opentofu.org/docs/internals/provider-registry-protocol/),
[network mirror protocol](https://opentofu.org/docs/internals/provider-network-mirror-protocol/),
[CLI configuration](https://opentofu.org/docs/cli/config/config-file/)); [semantic versioning 2.0.0](https://semver.org/spec/v2.0.0.html);
[OpenPGP, RFC 4880](https://www.rfc-editor.org/rfc/rfc4880).

## Conventions on this page

| Placeholder | Meaning |
|---|---|
| `<base>` | Quader's public base URL of the endpoint the request arrived on; `https://quader.example.com` in examples (# example) |
| `<host>` | a host that `host_roots` binds to a Terraform repository (R-EP-006); the first segment of every module and provider address of that repository |
| `<repo URL>` | `<base>/api/terraform/<projectKey>/<repoKey>/` with its trailing slash; route paths below are relative to it |
| `<ns>`, `<name>`, `<system>` | a module's namespace, name and target system (`acme`, `network`, `aws`); the module address is `<host>/<ns>/<name>/<system>` |
| `<ns>`, `<type>` | a provider's namespace and type (`acme`, `inventory`); the provider address is `<host>/<ns>/<type>` |
| `<grant>` | the query of a download grant, `qdr_exp=…&qdr_tid=…&qdr_sig=v1.…` (R-EP-021) |
| `$QUADER_TOKEN` | a Quader token (`qdr_pat_…`, `qdr_sat_…` or `qdr_cit_…`, INV-8) |

Project and repository keys used in examples (# example): the project `infra` with `tf-local` (local), `tf-hashicorp` (remote of
`https://registry.terraform.io/`, mode `pullThrough`), `tf-opentofu` (remote of `https://registry.opentofu.org/`) and `tf` (virtual over
`tf-local`, `tf-hashicorp` and `tf-opentofu`, deploy target `tf-local`). The main host is bound in the Helm values:
`endpoints: {default: {hostRoots: {quader.example.com: infra/tf-local}}}` in phase A, `infra/tf` once the virtual class exists.

Priorities: every requirement below is **P2**, as the catalog page rates its entries; the owner moved the format ahead of block L on
2026-12-10.

## Client behaviour this page relies on

<details>
<summary>Verified on 2026-12-10 against the protocol documents, the clients' source and the public registries, and what is not verified</summary>

Versions read: Terraform `main` and the tags v1.0.0, v1.5.0 and v1.6.0 to v1.11.0 (github.com/hashicorp/terraform); OpenTofu `main`
(github.com/opentofu/opentofu); hashicorp/go-getter v1.8.6 (Terraform's pin) and v1.8.8 (OpenTofu's); hashicorp/terraform-registry-address
v0.5.0; golang.org/x/crypto v0.1.0 `openpgp`. Newest releases that day: Terraform 1.17.3 (checkpoint API), OpenTofu 1.13.11 (GitHub API,
published 2026-11-30). No client was run against Quader; the e2e set (R-TF-014) proves the wire behaviour.

| Fact | How it was verified | Where this page uses it |
|---|---|---|
| Discovery reads `https://<host>/.well-known/terraform.json`, needs `200`, `application/json` and a JSON object, follows at least one redirect, resolves relative service URLs against the final discovery URL; the service IDs are `modules.v1`, `providers.v1`, `login.v1`; a non-standard port may be part of the hostname (`host:port`); the client sends the host's credentials with the discovery request | the discovery document (both projects) | R-TF-002 |
| Module versions: `GET :namespace/:name/:system/versions` answers `{"modules":[{"versions":[{"version":…}]}]}`; `404` when absent | the module protocol | R-TF-005 |
| Module download: Terraform's registry client (`internal/registry/client.go`, `main`) accepts `200` or `204` and requires `X-Terraform-Get`; OpenTofu's reads a JSON body's `location` on `200` and falls back to the header, and reads the header on `204`; a relative location starting with `/`, `./` or `../` resolves against the download URL | source of both | Q-TF-5 |
| registry.terraform.io answers the download of `terraform-aws-modules/vpc/aws` 5.1.0 with `204` and `x-terraform-get: git::https://github.com/terraform-aws-modules/terraform-aws-vpc?ref=b588428cf7026e378c6438fc9b8a6e7d960c040b`; registry.opentofu.org answers `200` with a JSON `location` of the same source; both discovery documents are `{"modules.v1":"/v1/modules/","providers.v1":"/v1/providers/"}` | one `curl` each | R-TF-017 |
| The module archive is fetched by go-getter's HTTP getter with `Netrc: true` and no registry credentials (Terraform and OpenTofu); `GetFile` sends a `HEAD` before the `GET`; the archive type comes from the path's suffix (`.zip`, `.tar.gz`) or `?archive=`, the parameter `archive` is stripped and other query parameters are kept | go-getter v1.8.6 and both clients' installers | R-TF-005, R-EP-021 |
| Provider versions and download: the fields of the protocol (`protocols`, `os`, `arch`, `filename`, `download_url`, `shasums_url`, `shasums_signature_url` as a binary detached signature, `shasum`, `signing_keys.gpg_public_keys[]` with `key_id` and `ascii_armor`); Terraform `main` resolves the three URLs against the response's URL | the provider protocol; `internal/getproviders/registry_client.go` | R-TF-007 |
| Terraform fetches `SHA256SUMS`, its signature and the zip without registry credentials (`getFile` with the plain HTTP client; the zip through go-getter with `Netrc: true`); OpenTofu fetches the zip with its own HTTP client (`PackageHTTPURL`) without credentials unless the newer `use_registry_credentials` says so | `internal/getproviders/registry_client.go`, `internal/providercache/package_install.go` (Terraform `main`); `internal/getproviders/package_location_http_archive.go` (OpenTofu `main`) | R-EP-021, R-TF-009 |
| Signature check: Terraform tries every key the registry returned (`findSigningKey`, `ErrUnknownIssuer` moves on); HashiCorp's key makes a provider "official", a partner trust signature "partner", anything else "community"; every line of `SHA256SUMS` is recorded as a `zh:` hash in `.terraform.lock.hcl` | `internal/getproviders/package_authentication.go` (`main`) | Q-TF-8 |
| OpenTofu skips the GPG check only for registry.opentofu.org when it returns no keys (unless `OPENTOFU_ENFORCE_GPG_VALIDATION=true`); for every other host the check is enforced; its download answer may add `packages` and `use_registry_credentials` | `package_authentication.go` (OpenTofu `main`); the OpenTofu provider protocol | R-TF-007 |
| OpenPGP library: Terraform 1.6.0 and later use `github.com/ProtonMail/go-crypto`; 1.0.0 and 1.5.0 use `golang.org/x/crypto/openpgp`, which reads RSA, ElGamal, DSA, ECDH and ECDSA keys and no EdDSA (algorithm 22) | `go.mod` of the tags; `openpgp/packet/packet.go`, `public_key.go` of x/crypto v0.1.0 | Q-TF-9 |
| x/crypto v0.23.0's `openpgp` (the library of Terraform up to 1.5, unchanged since its deprecation) reads a key of `openpgp.GenerateRSA` with `ReadArmoredKeyRing` and verifies a signature of `openpgp.DetachSignBinary` over a `SHA256SUMS` with `CheckDetachedSignature`, and refuses it over altered bytes | a one-off program of 2026-12-10, from the module cache, without the network | Q-TF-9, R-TF-008 |
| The `h1:` of a provider zip is `dirhash.Hash1` over the unpacked regular files: a zip with a directory entry got `h1:dg9x…` from Terraform, the hash of its three files, not the hash of its four entries | Terraform 1.15.8, `providers lock -fs-mirror` and `init` with a `filesystem_mirror`, both without a registry ([fixture](../../../internal/formats/terraform/testdata/provider/README.md)) | R-TF-006 |
| "The Terraform Registry API accepts both RSA and DSA keys, but not the default ECC type"; the release layout `terraform-provider-{NAME}_{VERSION}_{OS}_{ARCH}.zip`, `_manifest.json` with `metadata.protocol_versions` (default `["5.0"]`), `_SHA256SUMS`, `_SHA256SUMS.sig` (binary); a published version is never replaced | the publishing page | R-TF-006, Q-TF-9 |
| Network mirror: `:hostname/:namespace/:type/index.json` answers `{"versions":{"<v>":{}}}`, `:hostname/:namespace/:type/:version.json` answers `{"archives":{"<os>_<arch>":{"url","hashes"}}}` with optional `hashes`; enabled only in the CLI configuration's `provider_installation`; credentials of the mirror's host (with its port) go with the JSON requests and never with the archives; Terraform `main` takes `h1:` and `zh:` hashes alike (`providerreqs.PreferredHashes`) | the mirror protocol (both projects); source | R-TF-015 |
| Address grammar: provider type of letters, digits and `-`, no `--`; provider namespace may also hold `_`, not first or last (new in v0.5.0); module namespace and name `^[0-9A-Za-z](?:[0-9A-Za-z-_]{0,62}[0-9A-Za-z])?$`, not lower-cased; module system `^[0-9a-z]{1,64}$` | terraform-registry-address v0.5.0 | R-TF-003, Q-TF-2 |
| `TF_TOKEN_<host>` (Terraform 1.2.0 and later, every OpenTofu): dots as `_`, hyphens as `__`, Unicode as punycode; the variable's name has no form for a port | the CLI configuration pages; `collectCredentialsFromEnv` of both clients (`main`) | R-TF-009, Q-TF-10 |
| OSV's list of ecosystems (49 entries on 2026-12-10) names no Terraform or OpenTofu ecosystem; endoflife.date has `terraform` and `opentofu` products | `curl` of `ecosystems.txt` and `/api/v1/products/<p>` | Q-TF-16, Q-TF-17 |

Not verified: that the Terraform 1.5.7 binary accepts Quader's signature (its library does, above; the e2e set proves the binary, R-TF-008);
that `terraform init` never runs the provider's
executable (the e2e set's tiny provider proves it); the name of the executable inside a provider zip that each client accepts beyond the
prefix `terraform-provider-<type>`; the current text of registry.terraform.io's terms (its page is a script application; Q-TF-13 rests
on secondary quotes of 2023); which client log level prints a grant-bearing URL (H-2961).

</details>

## The install flow

```mermaid
sequenceDiagram
    participant C as terraform init / tofu init
    participant Q as Quader, bound host
    C->>Q: GET /.well-known/terraform.json (Bearer from TF_TOKEN_host)
    Q-->>C: modules.v1, providers.v1 (relative paths below the repository URL)
    C->>Q: GET v1/modules/acme/network/aws/versions (Bearer)
    Q-->>C: versions
    C->>Q: GET v1/modules/acme/network/aws/1.2.0/download (Bearer)
    Q-->>C: 204, X-Terraform-Get: …/archive.tar.gz?grant
    C->>Q: HEAD and GET archive.tar.gz?grant (no credential)
    C->>Q: GET v1/providers/acme/inventory/versions (Bearer)
    C->>Q: GET v1/providers/acme/inventory/0.3.0/download/linux/amd64 (Bearer)
    Q-->>C: download_url, shasums_url, shasums_signature_url (each with a grant), shasum, signing_keys
    C->>Q: GET SHA256SUMS?grant, SHA256SUMS.sig?grant, zip?grant (no credential)
    Note over C: signature of SHA256SUMS by a returned key, zip SHA-256 equal to shasum and to its line, zh: of every line and h1: into .terraform.lock.hcl
```

## Requirements

### R-TF-001 · The format `terraform`, its classes and its clients
Priority: **P2** · Covers: PKG-TF-001, PKG-TF-002

Status: **Partly built**: the format with the class `local` and both clients (TF-3); the class `remote` TF-6, `virtual` TF-8.

- Format ID `terraform`, display name "Terraform", base path `/api/terraform/<projectKey>/<repoKey>/` (INV-6), classes `local`, `remote`
  and `virtual`. The format registers `local` alone until TF-6 and TF-8 add the others.
- One repository holds modules and providers; there is no registry type to choose
  ([Q-TF-1](#q-tf-1--one-format-for-both-clients-and-one-repository-for-modules-and-providers)).
- Clients: `terraform` and `tofu`. Supported: Terraform 1.5 and later, OpenTofu 1.6 and later. Tested: Terraform 1.5.7, the newest
  Terraform and the newest OpenTofu, pinned when the leg is built (1.17.3 and 1.13.11 on 2026-12-10)
  ([Q-TF-4](#q-tf-4--terraform-15-and-later-and-opentofu-16-and-later-three-clients-tested)).
- The registry protocols are answered to a client only through a host bound to the repository (R-TF-002); every route below also works
  by path on every endpoint, which is what the setup screens and scripts use.
- A local repository has no format settings. A remote has the settings of R-TF-018.

Acceptance criteria:

- `GET /api/v1/formats` lists `terraform` with the registered classes and the clients `terraform` and `tofu`
  (`TestR_API_053_EveryFormatNamesItsClients`, unit).
- A local repository `infra/tf-local` of the format is created without settings (integration area `terraformlocal`).

- **Built** (TF-3): [internal/formats/terraform](../../../internal/formats/terraform) registered by `internal/formats/all`, with
  `terraform` among `FormatName` and `LocalFormatName` of the API; its data port
  [internal/formatdata/terraform](../../../internal/formatdata/terraform) over migration `00228` (`tf_versions`, `tf_files`,
  `tf_tombstones`).

### R-TF-002 · Service discovery on a bound host
Priority: **P2** · Covers: PKG-TF-005, PKG-TF-007

Status: **Built**: the dispatch of a bound path (TF-1), the format's declaration and the document (TF-3); a bound virtual repository's
document TF-8.

- On a host that `host_roots` binds to a Terraform repository R ([endpoints.md](../endpoints.md) R-EP-006, R-EP-007),
  `GET /.well-known/terraform.json` answers `200`, `Content-Type: application/json`, `Cache-Control: no-cache`:

  ```json
  {"modules.v1":"/api/terraform/infra/tf-local/v1/modules/","providers.v1":"/api/terraform/infra/tf-local/v1/providers/"}
  ```

  The service URLs are paths; the client resolves them against the discovery URL, so every later request stays on the bound host.
  `login.v1` is not announced ([Deferred](#deferred)). From TF-8, a bound virtual repository's document names its own address.
- The request is a `read` of R and is decided like every read of R (R-AUTHZ-007, R-EP-010, exposure): an anonymous caller where R is not
  public gets the challenge of R-AUTH-002, so the document does not tell a stranger which repository a host serves.
- A host binds one repository; a second Terraform registry needs a second host. The main host may be bound
  ([Q-TF-3](#q-tf-3--the-main-host-may-be-bound-so-the-first-registry-needs-no-new-name-or-certificate)), and a binding is the only
  way to address a repository by module or provider address
  ([Q-TF-2](#q-tf-2--a-registry-is-a-bound-host-never-a-namespace-that-carries-the-repository)).
- On an unbound host, or one bound to a repository of another format, `/.well-known/terraform.json` answers the `404` problem; a host
  bound to a Terraform repository keeps `/v2/` and every path-based route unchanged
  ([endpoints.md](../endpoints.md#q-ep-101--a-format-declares-its-bound-host-paths-and-a-binding-serves-only-its-repositorys-format) Q-EP-101).
- `HEAD` is answered like `GET` without a body; another method answers `405`.

Acceptance criteria:

- The document of `infra/tf-local` equals the JSON above byte for byte (unit, `internal/formats/terraform`).
- Bound to `infra/tf-local`, `GET /.well-known/terraform.json` reaches the format with the repository fixed; bound to an OCI repository
  it answers `404`; `GET /v2/` on a host bound to a Terraform repository keeps path mode; an anonymous request where `infra/tf-local` is
  private gets `401` (unit, `internal/api/dispatch`, TF-1).
- `terraform init` and `tofu init` of a configuration with a module `<host>/acme/network/aws` and a provider `<host>/acme/inventory`
  succeed with the host the set's values bind, a second name of the default endpoint
  ([Q-TF-34](#q-tf-34--the-dev-profile-binds-a-second-name-of-the-default-endpoint-not-the-main-host)) (e2e `terraform`).

- **Built** (TF-1, TF-3): `catalog.Facts.BoundPaths` of [format.go](../../../internal/formats/terraform/format.go) declares
  `/.well-known/terraform.json`, and the route of that template answers at the root of a bound host and by path; the module service (and,
  from TF-4, the provider service) is the repository's full path on either host, because a format without the registry root answers on a bound host only below
  `/api/terraform/<project>/<key>/` ([links.go](../../../internal/formathost/links.go)). `TestR_TF_002_TheDiscoveryDocument` (unit);
  `TestR_TF_004_AModuleIsPublishedAndReadByPath` of `terraformlocal` reads the document on a bound endpoint, `401` anonymously, `404` on
  the unbound host. **Built** (TF-5, modules): `TestTerraformModules` of the e2e set installs modules with the three clients through
  `tf-registry.quader.localhost`; the provider's half comes with TF-4.

### R-TF-003 · Names, versions and immutability
Priority: **P2** · Covers: PKG-TF-004, PKG-TF-005, PKG-TF-007, PKG-TF-009

Status: **Built** (TF-3 the module rows, TF-4 the provider rows).

| Part | Accepted | Compared |
|---|---|---|
| Module namespace, module name | `^[0-9A-Za-z](?:[0-9A-Za-z_-]{0,62}[0-9A-Za-z])?$` | ASCII case-folded; shown as first published |
| Module system | `^[0-9a-z]{1,64}$` | as is |
| Provider namespace | ASCII letters, digits, `-` and `_`, 1 to 64, not starting or ending with `-` or `_`, no `--` | case-folded |
| Provider type | ASCII letters, digits and `-`, 1 to 64, not starting or ending with `-`, no `--` | case-folded |
| Version | SemVer 2.0.0; a leading `v` of an uploaded version is dropped; build metadata (`+…`) is refused | SemVer precedence |
| `<os>`, `<arch>` of a provider zip | `^[a-z0-9]{1,32}$` | as is |

- Package names: a module is `<ns>/<name>/<system>`, a provider `<ns>/<type>`, both lower-cased; three segments and two never collide.
  The namespace rule of ownership ([authorization.md](../authorization.md) R-AUTHZ-018) uses `/` as its separator, so a claim of `acme`
  covers the modules and the providers of `acme`.
- A version is immutable. The same bytes again answer `200` with the stored version; different bytes, or a different set of provider
  files, answer `409` `terraform_version_exists`. A deleted version leaves a tombstone, and its number cannot be published again (`409`
  `terraform_version_deleted`): lock files pin its hashes ([Q-TF-6](#q-tf-6--a-module-is-one-archive-with-a-configuration-file-at-its-root)).

Acceptance criteria:

- A table test of every row above, with the narrowing against terraform-registry-address v0.5.0 (unit).
- A re-publish of identical bytes answers `200`, of different bytes `409` `terraform_version_exists`; after a delete, `409`
  `terraform_version_deleted` (integration area `terraformlocal`, one test).

- **Built** (TF-3, modules): the grammars in `names.go` and the leaf
  [internal/formats/terraform/version](../../../internal/formats/terraform/version), held against the expressions of
  terraform-registry-address v0.5.0 (`TestR_TF_003_TheModuleAddressGrammar`); the immutability and the tombstones in `upload.go` and
  `hooks.go` (`TestR_TF_004_APublish`, `TestR_TF_003_ADeletedVersionLeavesATombstone` of `terraformlocal`).
- **Built** (TF-4, providers): `ValidProviderNamespace` and `ValidProviderType` of
  [provider_names.go](../../../internal/formats/terraform/provider_names.go), held against terraform-registry-address v0.5.0
  (`TestR_TF_003_TheProviderAddressGrammar`); a stored provider path names its package in lower case, and the request's spelling is
  compared case-folded. A provider version's set of files is its platforms: the same zips again answer `200`, another zip under a
  platform or another set of platforms `409` (`TestR_TF_006_AProviderVersionIsPublishedInOneRequest`, unit, and
  `TestR_TF_006_AProviderIsPublishedSignedAndFetchedThroughItsGrants` of `terraformlocal`); the tombstone of a deleted provider version
  answers `409` `terraform_version_deleted` at the unit tier.

### R-TF-004 · Publish a module
Priority: **P2** · Covers: PKG-TF-004

Status: **Built** (TF-3); the upload through a virtual repository TF-8.

`PUT <repo URL>upload/modules/<ns>/<name>/<system>/<version>` with the archive as the body. The type comes from the first bytes: a zip
archive (`PK\x03\x04`) or a gzip-compressed tar archive (`\x1f\x8b`); `Content-Type` is not read.

- Action `deploy` on the module's path; `201` with `{"namespace","name","system","version","sha256","archive":"zip|tar.gz"}`, the
  namespace and the name as the request spells them. A name or a version outside R-TF-003 is `422` `terraform_invalid_name` or
  `terraform_invalid_version`.
- The archive is untrusted input (`untrusted.NewZip`, `untrusted.NewTarGz`, the read budget of R-ARCH-027): regular files and
  directories only (no symbolic or hard link, no device), no absolute name, no `..`, no name that leaves the archive; entries, expanded
  size, entry size and ratio within the format's `untrusted.Limits`. At least one `*.tf`, `*.tf.json`, `*.tofu` or `*.tofu.json` lies at
  the archive's root. A refusal is `422` `terraform_invalid_archive` with the rule that failed (`413` for a bound crossed); nothing is
  stored.
- Stored: the archive byte for byte as one item (`modules/<ns>/<name>/<system>/<version>/archive.<type>`), its SHA-256 and the version
  row. The HCL is not parsed ([Q-TF-16](#q-tf-16--no-runtime-is-declared-while-the-hcl-is-not-parsed)).
- From TF-8, an upload to a virtual repository goes to its deploy target (R-AUTHZ-009).

Acceptance criteria:

- Crafted archives, one per refusal, and the kit's crafted inputs (unit, `internal/formats/terraform`).
- An upload with `curl -T` answers `201`; the refusals answer `422` naming the rule (integration area `terraformlocal`).
- The e2e set publishes its module with `curl`, then both clients install it (e2e `terraform`).

- **Built** (TF-3): [upload.go](../../../internal/formats/terraform/upload.go) and [archive.go](../../../internal/formats/terraform/archive.go);
  the fixtures are made with bsdtar and Info-ZIP from a module `terraform validate` accepts (`internal/formats/terraform/testdata`, 2.3
  KB together); `TestR_TF_004_AModuleIsPublishedAndReadByPath` of `terraformlocal`.

### R-TF-005 · Module registry protocol
Priority: **P2** · Covers: PKG-TF-005

Status: **Built** (TF-3, with the grant of R-EP-021).

| Route (below `<repo URL>`) | Answer |
|---|---|
| `GET v1/modules/<ns>/<name>/<system>/versions` | `200` `{"modules":[{"versions":[{"version":"1.2.0"},{"version":"1.1.0"}]}]}`, newest first; the `404` problem when no version is visible to the caller |
| `GET v1/modules/<ns>/<name>/<system>/<version>/download` | `204`, `X-Terraform-Get: <repo URL>v1/modules/<ns>/<name>/<system>/<version>/archive.tar.gz?<grant>` (or `archive.zip`) ([Q-TF-5](#q-tf-5--a-module-download-answers-204-with-x-terraform-get)) |
| `GET`, `HEAD v1/modules/<ns>/<name>/<system>/<version>/archive.tar.gz` or `archive.zip` | the stored archive; only the suffix of its type exists |

- The URL in `X-Terraform-Get` is absolute, from the response base URL (R-EP-003). It carries a download grant
  ([endpoints.md](../endpoints.md) R-EP-021) when the request was authenticated by a token; an anonymous caller gets it without one.
  The archive route declares the grant; the clients fetch it without a credential (verified above).
- The archive route declares no client digest (R-STOR-071): Terraform records no hash of a module, so nothing on the client compares it.
- Version lists and download answers carry `Cache-Control: no-cache`; the archive the cache headers of a stored download.

Acceptance criteria:

- The route table, the three answers and the `404` problem (unit; the kit's checks of routes and examples).
- A token's `X-Terraform-Get` URL answers `HEAD` and `GET` without a header and `401` after the token is revoked; an anonymous caller of a
  public repository gets a URL without a grant that works (integration area `terraformlocal`).

- **Built** (TF-3): [handlers.go](../../../internal/formats/terraform/handlers.go): the version list from the generic versions, newest by
  precedence, with an ETag of its bytes; the download answer with the archive's absolute address through
  `rq.Host.DownloadGrants().URL`; the archive as a stored download on the route that declares `DownloadGrant`. The archive's type is the
  version's `attributes.archive`, so the download answer reads no row of the format. `TestR_TF_005_TheDownloadAnswerCarriesTheGrant`
  (unit); `TestR_TF_004_AModuleIsPublishedAndReadByPath` of `terraformlocal` fetches both archives through the grant on a bound host
  without a header, `401` without the grant and after the revocation of the token, and an anonymous caller of a public repository gets
  and reads the URL without one.

### R-TF-006 · Publish a provider version
Priority: **P2** · Covers: PKG-TF-009

Status: **Built** (TF-4); the e2e set TF-5, the upload through a virtual repository TF-8.

`PUT <repo URL>upload/providers/<ns>/<type>/<version>`, `multipart/form-data`, one part per file, the part's file name naming the file
([Q-TF-7](#q-tf-7--a-provider-version-is-published-in-one-request)):

| File | Required | Use |
|---|---|---|
| `terraform-provider-<type>_<version>_<os>_<arch>.zip` | one or more | a platform |
| `terraform-provider-<type>_<version>_manifest.json` | no | `metadata.protocol_versions`; without the file, `["5.0"]` |
| `terraform-provider-<type>_<version>_SHA256SUMS` | no | compared with Quader's digests, then kept |
| `terraform-provider-<type>_<version>_SHA256SUMS.sig` | no, and only with the file above | the publisher's signature, kept (R-TF-008) |

- `<version>` in the file names is the path's version without a leading `v`; another file name answers `422`.
- Each zip is untrusted input (`untrusted.NewZip`): a regular file at its root whose name starts with `terraform-provider-<type>` (the
  executable Terraform looks for), no link, no absolute name, no `..`, no file below a file; at most 64 entries and 2 GiB unpacked, each
  entry streamed through SHA-256 and never held in memory. The largest provider of registry.terraform.io, measured on 2026-12-10, is
  hashicorp/aws 6.75.0: a linux_amd64 zip of 177,758,111 bytes holding 2 entries and an executable of 814,387,360 bytes. Quader stores
  each zip as an item and its SHA-256 (`zh:`) and its `h1:` hash: golang.org/x/mod's `dirhash.Hash1` over the unpacked regular files,
  directories left out, as Terraform records it.
- An uploaded `SHA256SUMS`: every line names an uploaded file and carries that file's SHA-256, no file twice, and every uploaded zip has
  its line, or the request answers `422` `terraform_checksums_mismatch` (the rule of [storage.md](../storage.md) Q-STOR-640: Quader
  answers checksums from its own digests; [Q-TF-28](#q-tf-28--an-uploaded-sha256sums-names-every-uploaded-zip)). The code carries the
  format's prefix as the format's other codes do; Q-STOR-640 fixes the rule, not a code.
- The request seals the version: Quader renders `SHA256SUMS` from its digests and signs it with the primary key (R-TF-008), and one
  transaction stores the version, its zips, both files and the publisher's files. The signature is made before that transaction, so a
  request the transaction refuses leaves a signature nobody stores. There is no later upload of a platform to a sealed version.
- Action `deploy` on every stored path; `201` with
  `{"namespace","type","version","protocols":[…],"platforms":[{"os","arch","filename","zh":"zh:<hex>","h1":"h1:…"}],"keyId"}`, the
  platforms sorted by file name and `keyId` the 64-bit ID of the key that signed. The same zips again answer `200` with the stored
  version's answer; a version without a primary key (a repository that was not created through the creation hook) is `409` `conflict`.

Acceptance criteria:

- Multipart parsing, file names, zip validation, the `h1:` hash against a vector computed by Terraform's own hash function on a fixture,
  `SHA256SUMS` comparison (unit).
- Publish, idempotent re-publish, `409`, `422` (integration area `terraformlocal`).
- The e2e set publishes a tiny provider of two platforms and both clients install it (e2e `terraform`).

- **Built** (TF-4): [provider_upload.go](../../../internal/formats/terraform/provider_upload.go) reads the parts
  ([provider_files.go](../../../internal/formats/terraform/provider_files.go)), inspects each zip as it spools
  ([provider_zip.go](../../../internal/formats/terraform/provider_zip.go)), compares an uploaded `SHA256SUMS`
  ([sums.go](../../../internal/formats/terraform/sums.go)), signs through the data port and commits the lead zip with the other files as
  companions, so that [hooks.go](../../../internal/formats/terraform/hooks.go) writes the version, the rows of `tf_versions` and
  `tf_files` (with `protocols`, `signed_by` and each zip's `h1`) and the event `package.published` in one transaction. Stored layout:
  `providers/<ns>/<type>/<version>/<file>` for the zips and Quader's two files, `providers/<ns>/<type>/<version>/publisher/<file>` for
  the uploaded manifest, `SHA256SUMS` and signature. Unit: the `TestR_TF_006_*` tests of `provider_files_test.go`, `provider_zip_test.go`,
  `sums_test.go` and `provider_routes_test.go`, and the kit's provider cases; integration:
  `TestR_TF_006_AProviderIsPublishedSignedAndFetchedThroughItsGrants` of `terraformlocal` (publish `201`, the same again `200`, other
  bytes `409` `terraform_version_exists`, a body that is no zip `422` `terraform_invalid_archive`, a `SHA256SUMS` that does not match `422`
  `terraform_checksums_mismatch`). The e2e set is TF-5's.

### R-TF-007 · Provider registry protocol
Priority: **P2** · Covers: PKG-TF-007

Status: **Built** (TF-4); the e2e set TF-5.

| Route (below `<repo URL>`) | Answer |
|---|---|
| `GET v1/providers/<ns>/<type>/versions` | `{"versions":[{"version":"0.3.0","protocols":["6.0"],"platforms":[{"os":"linux","arch":"amd64"},{"os":"darwin","arch":"arm64"}]}]}` |
| `GET v1/providers/<ns>/<type>/<version>/download/<os>/<arch>` | the JSON below; the `404` problem for a platform the version lacks |
| `GET`, `HEAD v1/providers/<ns>/<type>/<version>/terraform-provider-<type>_<version>_<os>_<arch>.zip` | the stored zip |
| `GET v1/providers/<ns>/<type>/<version>/terraform-provider-<type>_<version>_SHA256SUMS` | one line `<hex>  <file>` per zip, sorted by file name, LF; computed from the stored digests |
| `GET v1/providers/<ns>/<type>/<version>/terraform-provider-<type>_<version>_SHA256SUMS.sig` | the stored binary detached signature of exactly those bytes |

```json
{
  "protocols": ["6.0"],
  "os": "linux",
  "arch": "amd64",
  "filename": "terraform-provider-inventory_0.3.0_linux_amd64.zip",
  "download_url": "https://quader.example.com/api/terraform/infra/tf-local/v1/providers/acme/inventory/0.3.0/terraform-provider-inventory_0.3.0_linux_amd64.zip?qdr_exp=1765370000&qdr_tid=7f3c…&qdr_sig=v1.2.…",
  "shasums_url": "https://quader.example.com/api/terraform/infra/tf-local/v1/providers/acme/inventory/0.3.0/terraform-provider-inventory_0.3.0_SHA256SUMS?qdr_exp=…",
  "shasums_signature_url": "https://quader.example.com/api/terraform/infra/tf-local/v1/providers/acme/inventory/0.3.0/terraform-provider-inventory_0.3.0_SHA256SUMS.sig?qdr_exp=…",
  "shasum": "5f0c…(64 hex)",
  "signing_keys": {"gpg_public_keys": [{"key_id": "3C1F0A9B5D7E2C44", "ascii_armor": "-----BEGIN PGP PUBLIC KEY BLOCK-----\n…"}]}
}
```

*(example)*

- The three URLs are absolute and carry a download grant for a token caller (R-EP-021): the clients fetch them without a credential.
- `signing_keys.gpg_public_keys` holds exactly the key that made the version's stored signature: `key_id` its 64-bit key ID in upper-case
  hex, `ascii_armor` its armored public key. No `trust_signature`, no `packages`, no `use_registry_credentials` ([Deferred](#deferred)).
- The zip route declares no client digest in phase A (R-STOR-071; [Deferred](#deferred)).

Acceptance criteria:

- The documents of a two-platform version, `SHA256SUMS` byte for byte, the `404` of a missing platform (unit).
- The signature served verifies over the served `SHA256SUMS` with the key of the download answer (unit, R-TF-008).
- Terraform 1.5.7, the newest Terraform and the newest OpenTofu install the provider and write `zh:` hashes of both platforms and the
  `h1:` of their own into `.terraform.lock.hcl`; a `SHA256SUMS.sig` altered in the bucket makes each of them fail (e2e `terraform`).

- **Built** (TF-4): [provider_handlers.go](../../../internal/formats/terraform/provider_handlers.go) and
  [provider_docs.go](../../../internal/formats/terraform/provider_docs.go). Both documents read the generic version's attributes
  (`kind`, `protocols`, `platforms` with each zip's file, SHA-256 and `h1:`, `signedBy`), so they read no row of the format but the
  public key; the three files are stored downloads on the route `terraform.provider.file`, which declares `DownloadGrant`; a path below
  `publisher/` matches no route. The discovery document names `providers.v1` beside `modules.v1`. Unit:
  `TestR_TF_007_TheVersionsOfAProvider`, `TestR_TF_007_TheDownloadAnswerOfAPlatform`, `TestR_TF_007_SHA256SUMSIsRenderedFromQuadersDigests`,
  `TestR_TF_007_TheProviderDocumentsAndTheSignature`; integration: `TestR_TF_006_AProviderIsPublishedSignedAndFetchedThroughItsGrants`
  of `terraformlocal` fetches the three URLs of the answer without a credential, for a PAT and for a CI token of the exchange, `401`
  without the grant, and verifies the served signature over the served `SHA256SUMS` with the key the answer names. The e2e set is TF-5's.

### R-TF-008 · The signing key of a repository
Priority: **P2** · Covers: PKG-TF-010

Status: **Built** (TF-4); the signing-key panel TF-5, rotation TF-9 (R-TF-021).

- Every local Terraform repository has a signing key, generated in the transaction that creates the repository (the data port's
  creation hook, R-REPO-009): OpenPGP version 4, RSA 3072 bits, a signing-capable primary key without expiry, user ID
  `Quader <projectKey>/<repoKey>` ([Q-TF-9](#q-tf-9--the-key-is-rsa-3072)).
- Stored in `tf_signing_keys`: the private key sealed with the stored-secret key (R-ARCH-021), the armored public key, fingerprint,
  creation time, state `primary` (rotation adds `next` and `retired`). Every replica holds the key ring, so the publish signs on the replica
  that takes it.
- The publish (R-TF-006) signs the rendered `SHA256SUMS` with the primary key (`openpgp.DetachSignBinary`: unarmored, SHA-512) and stores the
  signature and the signing key's fingerprint with the version
  ([Q-TF-8](#q-tf-8--quader-signs-sha256sums-with-the-repositorys-key-the-publishers-signature-is-kept-not-served)).
- An uploaded publisher signature is never served at the protocol's URL. It is kept with the uploaded `SHA256SUMS` as a signature of the
  role `publisher` ([signatures.md](../signatures.md) R-SIG-002, Q-SIG-440) and shown with the version.
- The public key: `GET <repo URL>signing-key.asc` (`read`), and the repository's signing-key panel (fingerprint, algorithm, created).
- Import of an existing key is not offered ([Deferred](#deferred)). A remote and a virtual repository hold no key (R-TF-016, R-TF-020).
- The key row and the signature rows are in the same backup class as the repository's metadata, so a restore serves signatures that
  verify with the keys it restores.

Acceptance criteria:

- A generated key is RSA 3072, version 4, signing-capable; its sealed form opens only with the key ring (unit, `internal/openpgp`,
  `internal/formatdata/terraform`).
- A signature over a fixture `SHA256SUMS` verifies with `openpgp.VerifyDetached` (ProtonMail go-crypto, the library of Terraform 1.6
  and later and of OpenTofu) (unit, milliseconds; the key is a test fixture, not generated per run). x/crypto's `openpgp`, the library of
  Terraform up to 1.5, is no longer in the x/crypto release the repository pins (v0.59.0): it was checked once (above), and Terraform
  1.5.7 in the e2e set is its standing check.
- Creating a repository writes one sealed key; the publisher's signature is kept and not served (integration area `terraformlocal`).

- **Built** (TF-4): the table `tf_signing_keys` (migration `00230_terraform_providers.sql`); the creation hook bound in
  [wire_formats.go](../../../internal/app/wire_formats.go) calls `CreateFirstKey` of
  [internal/formatdata/terraform/keys.go](../../../internal/formatdata/terraform/keys.go) for a local repository only, which generates
  the key with `openpgp.GenerateRSA`, dated an hour before the database's clock so that a replica whose clock lags may sign at once,
  seals the private key with the key ring bound to the row's ID (`secrets.Register("tf_signing_keys", "id", "private_key")`, resealed by
  `ResealSigningKeys` in the key ring's rotation) and records `terraform.signing_key.created`. `Sign` opens the primary key on the
  replica that takes the publish. `GET <repo URL>signing-key.asc` (`terraform.signing_key.get`) answers the armored public keys of the
  states `primary` and `next`, `application/pgp-keys`, `404` while there is none. The management API reads the keys:
  `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/terraform/signing-keys` (`listTerraformSigningKeys`, `read` on the
  repository; `400` `not_applicable` for any but a local Terraform repository), for TF-5's panel. The publisher's `SHA256SUMS` and its
  signature are stored below `publisher/` and declared to the signature layer (`signatures.go`, Q-SIG-440). Unit:
  `TestR_TF_008_GenerateRSAMakesAVersion4RSA3072SigningKeyWithoutExpiry`,
  `TestR_TF_008_ABinarySignatureOverSHA256SUMSVerifiesWithTheRepositoryKey`, `TestR_TF_008_ASealedKeyOpensOnlyWithTheRingAndItsRow`,
  `TestR_TF_008_TheServedSignatureVerifiesWithTheKeyOfTheDownloadAnswer`; integration:
  `TestR_TF_006_AProviderIsPublishedSignedAndFetchedThroughItsGrants` of `terraformlocal` (the sealed row, its event, the management read
  on a replica of role `api`, the publisher's signature stored and `404` through the protocol, `signing-key.asc`).

### R-TF-009 · Client authentication
Priority: **P2** · Covers: PKG-TF-017

Status: **Partly built**: the grant on the URL of `X-Terraform-Get` (TF-3 over R-EP-021, see R-TF-005) and on the three URLs of a
provider's download answer, which a CI token of the exchange reads through as a PAT does (TF-4, see R-TF-007); the snippets with
`TF_TOKEN_<host>` TF-5.
Status: **Built** for modules: the grant on the URL of `X-Terraform-Get` (TF-3 over R-EP-021, see R-TF-005); the snippets with
`TF_TOKEN_<host>`, the CI snippet and the CI token's case (TF-5). The provider's URLs follow with TF-4.

- The clients send `Authorization: Bearer <token>` to a host whose credentials they hold: from `TF_TOKEN_<host>` (Terraform 1.2 and later,
  every OpenTofu), from a `credentials "<host>" { token = "…" }` block of the CLI configuration, or from a credentials helper. Quader
  accepts a PAT, a SAT and a CI token there (R-AUTH-001) within the endpoint's rules (R-EP-010).
- The credential goes with discovery, the version lists and the download answers. The archives, `SHA256SUMS` and its signature are
  fetched without one, so their URLs carry the download grant of [endpoints.md](../endpoints.md) R-EP-021.
- A host with a port other than 443 cannot be named in `TF_TOKEN_<host>`; its token goes into the CLI configuration's
  `credentials "<host>:<port>"` block.
- A CI job exports the token of its exchange (R-CI-007) as `TF_TOKEN_<host>` right after the exchange; no credentials helper is needed.
  A job that outlives its token exchanges again before the next client command (R-CI-016)
  ([Q-TF-10](#q-tf-10--a-ci-job-exports-its-exchanged-token-as-tf_token_host-and-needs-no-credentials-helper)):

  ```sh
  # after the exchange step of R-CI-027, which sets QUADER_TOKEN
  export TF_TOKEN_quader_example_com="$QUADER_TOKEN"
  terraform init -input=false
  ```

- The mapping that issues the job's token grants `read` on the bound repository (and, for a virtual repository, what R-AUTHZ-009 asks of
  its members). Which pipeline may provision Quader, and with which rights, is the provider's design (`docs/spec/terraform-provider.md`,
  planned beside this page); the registry asks nothing more of the token.
- A request without a credential to a repository that is not public gets the `401` challenge of R-AUTH-002.
- `terraform login` and `tofu login` (`login.v1`) are not offered in this phase ([Deferred](#deferred)).

Acceptance criteria:

- The snippet's variable name for `quader.example.com`, `tf-registry.example.com` (`TF_TOKEN_tf__registry_example_com`) and a host
  with a non-ASCII label (its punycode form) (unit, the template function).
- A CI token from the exchange reads the version list and downloads through the grant of its answer (integration area `terraformlocal`).
- Both Terraform versions install with `TF_TOKEN_<host>`, OpenTofu with the `credentials` block (e2e `terraform`).

- **Built** (TF-5): `formats.HostVariable` and the template function `hostvar`
  ([setup.go](../../../internal/formats/setup.go), ADR-346), `TestR_TF_009_TheTokenVariableOfAHost` (unit, `registry.bücher.example`
  among the hosts); the CI snippet's job of `format=terraform` ([mappings_snippet_providers.go](../../../internal/ci/mappings_snippet_providers.go)
  `terraformScript`), `TestR_TF_009_TheCISnippetOfATerraformRepository` (unit); `TestR_TF_009_ACITokenReadsThroughTheGrant` (integration
  area `terraformlocal`, an issuer double of `test/oidcstub`, a project mapping that grants `read`, the exchange, the version list and
  the download answer on the bound endpoint, the archive through the grant, refused after the job's revocation); `TestTerraformModules`
  (e2e `terraform`).

### R-TF-010 · Actions, errors and headers
Priority: **P2** · Covers: quader-only

Status: **Built** (TF-3 the module rows, TF-4 the provider rows); the mirror's row TF-6.

| Routes | Action |
|---|---|
| discovery, version lists, download answers, archives, zips, `SHA256SUMS`, its signature, `signing-key.asc` | `read` |
| `upload/modules/…`, `upload/providers/…` | `deploy` |
| `mirror/v1/…` (TF-6) | `read`; a fill follows the remote's rules (R-REPO-024) |

- A version is deleted through the management API's delete of its folder or archive (`delete`, R-STOR-018), never through a protocol
  route.
- Errors are problem details: `400` a malformed path, `401` with the challenge, `403`, `404`, `405`, `409` (`terraform_version_exists`,
  `terraform_version_deleted`; `conflict` for a publish to a repository without a primary key), `413`, `422` with the rule
  (`terraform_invalid_name`, `terraform_invalid_version`, `terraform_invalid_archive`, `terraform_checksums_mismatch`), `503`. The clients show the status; Terraform's registry client prints the status line
  and nothing of the body for the version lists (read in `internal/registry/client.go`). There is no error shape of the format's own for
  the Bastion (`catalog.ErrorShapes`).
- Audit events ([operations-and-observability.md](../operations-and-observability.md) R-OPS-014): `package.published` for a module or a
  provider version, with `package`, `version`, `files` (path, SHA-256, size of each stored file) and `format: terraform`, in the
  publish's transaction; `terraform.signing_key.created` (category repository, transactional, webhook) with `fingerprint`, `state` and
  `algorithm: rsa3072`, in the creating transaction (R-TF-008); the delete's events are the shared ones of R-STOR-018. None is
  journaled.

Acceptance criteria:

- The kit's check 13 holds every protocol route to the action of this table and to its refusal (unit, the kit).

- **Built** (TF-3, TF-4): the codes in [errors.go](../../../internal/formats/terraform/errors.go) over the catalog of
  [internal/errs/codes.go](../../../internal/errs/codes.go); the kit's `Rejects` and `GateCases` hold the module and the provider routes.

### R-TF-011 · Delete, restore and reindex
Priority: **P2** · Covers: PKG-TF-015

Status: **Partly built**: delete, restore and reindex of a module (TF-3); delete and restore of a provider version (TF-4); the reindex of
a provider version is not built.

- A deleted module or provider version goes to the trash with its items; its row leaves a tombstone (R-TF-003); the version lists stop
  naming it at the commit.
- A restore from the trash brings the version back with its stored signature.
- The reindex (R-REPO-016) rebuilds the version rows from the stored items: digests, `h1:` hashes, platforms and protocols; a provider
  version whose rendered `SHA256SUMS` differs from its signed bytes is signed again with the primary key.

Acceptance criteria:

- Delete, restore and reindex of a module and of a provider version, each a request and a read of the documents (integration area
  `terraformlocal`, one test).

- **Built** (TF-3, modules): the storage hooks of [hooks.go](../../../internal/formats/terraform/hooks.go) write the tombstone at the
  trash or the delete, delete the rows at the delete and clear the tombstone at a restore; the job `terraform-reindex`
  ([reindex.go](../../../internal/formatdata/terraform/reindex.go), queue `index`, key `index:<repository id>`) writes the rows of every
  stored archive from its path and its item, leaves a tombstoned number alone and raises the revision only of a module whose rows it
  changed. Delete and reindex are tested in `terraformlocal`; the restore at the unit tier (the kit's change cases), because the trash
  can's restore has no operation of the API yet. `tf_versions`, `tf_files` and `tf_tombstones` are `data` of a backup
  ([backup-and-restore.md](../backup-and-restore.md) R-BAK-004): a restore brings the tombstones back, which no reindex could, and the
  purge of a retired repository of `upstream` deletes them with its content (R-REPO-067).
- **Built** (TF-4, providers): the same hooks group a provider version's files (the zips, Quader's two files and the publisher's files)
  by package and version, so a delete of the version's folder or of one zip trashes the whole version and tombstones its number with the
  kind `provider`; a restore brings the version back with its stored signature, which verifies while its key is stored. Tested at the
  unit tier (the kit's change cases and `TestR_TF_006_AProviderVersionIsPublishedInOneRequest`), not in `terraformlocal`. **Not built**:
  the reindex of a provider version: `terraform-reindex` reads only `modules/…/archive.*` and leaves the provider rows as they are; a
  provider version whose rows were lost is not rebuilt, and a rendered `SHA256SUMS` is not signed again.

### R-TF-012 · Setup instructions and the guide
Priority: **P2** · Covers: PKG-TF-017

Status: **Partly built**: steps 1, 2 and 4 and the CI snippet (TF-5); step 3 with TF-4's providers, step 5 with TF-6.

The setup of a Terraform repository, for the clients `terraform` and `tofu`, in the order a user needs it:

1. The token: `export TF_TOKEN_<host>=…` (shell), `$env:TF_TOKEN_<host> = …` (PowerShell), `set TF_TOKEN_<host>=…` (cmd); or the
   `credentials "<host>"` block of `~/.terraformrc` or `%APPDATA%\terraform.rc` (Terraform), `~/.tofurc` or `%APPDATA%\tofu.rc`
   (OpenTofu).
2. A module: `module "network" { source = "<host>/acme/network/aws" version = "~> 1.2" }`.
3. A provider: `required_providers { inventory = { source = "<host>/acme/inventory", version = "0.3.0" } }`.
4. Publish: the `curl` lines of a module and of a provider version.
5. From TF-6: the `provider_installation` block with `network_mirror { url = "<repo URL>mirror/v1/" }` and `direct { exclude = […] }`.

- The snippets need the bound host: the setup data gains the host the repository is bound to on the endpoint the page is read on, and a
  template function makes the variable name from it. A repository bound on no host shows the sentence that an operator binds a host in
  `endpoints.<name>.hostRoots` in place of the install step, and step 4; the guide of a class, which names no repository, says there
  that a module address starts with the host the repository's setup page names.
- The CI snippet of R-CI-027 gains `format=terraform`: the export line after the exchange and `terraform init -input=false`.

Acceptance criteria:

- Every snippet renders for a bound and an unbound repository (unit, kit check 8); the guide's headings have their units in both
  languages (`TestR_UI_049_EveryGuideHeadingHasAUnitInBothLanguages`).
- The e2e set runs the rendered snippets (e2e `terraform`).

- **Built** (TF-5): `SetupData.BoundHost` is the host the endpoint of the page binds to the repository (`Endpoint.BoundHost` of
  [endpoint.go](../../../internal/httpserver/endpoint.go), the first of its hosts with the port of its base URL), empty on the Bastion's
  pages; the templates of [setup.go](../../../internal/formats/terraform/setup.go) write the snippets `<client>.configure.token-env`
  (and `-powershell`, `-cmd`), `terraform.configure.terraformrc` and `tofu.configure.tofurc`, `<client>.install.module`,
  `<client>.install.init` and `<client>.publish.module`, and for a repository bound to no host `<client>.install.unbound` alone before
  the publish
  ([Q-TF-35](#q-tf-35--the-token-of-the-bound-host-goes-into-tf_token_host-per-shell-or-a-credentials-block-the-shell-writes)); the
  guide's sections name the bound host or the sentence of the binding. The kit renders every template and guide with no bound host, a
  host and a host with a port (`boundHosts` of [checks.go](../../../internal/formats/formattest/checks.go));
  `TestR_TF_012_TheSetupOfATerraformRepository` (unit, the API's rendering); the CI snippet's job runs `terraform init -input=false`
  after the export of R-TF-009 in all three kinds (`stages: [provision]`, the image `hashicorp/terraform` with its entrypoint cleared).

### R-TF-013 · Screens
Priority: **P2** · Covers: PKG-TF-001

Status: **Partly built**: the creation, the client setup, the module rows and a module's version page, and the CI snippet (TF-5); the
signing-key panel and the provider's version page with TF-4's providers. The repository page does not yet name the bound host: the
repository's API answer carries no host, and the client setup shows it in its snippets.

- Creation: "New Terraform repository", the plain path of every format (key, description, visibility, members); a local repository asks
  nothing else. A remote asks for its upstream with the presets of R-TF-018 and the connection test, from TF-6.
- The repository page names the bound host, or says that none is bound; the signing-key panel shows fingerprint, algorithm and creation
  time and offers the public key.
- The package list shows modules and providers with their kind; the version page of a module shows its archive, size and SHA-256; of a
  provider its protocols, a table of its platforms (file, `zh:`, `h1:`), Quader's signature with its key ID, and the publisher's signature
  with its verdict.
- At most 12 pairs of screen and kind of user in the render set of a push.

Acceptance criteria:

- The screens render in both schemes, wide and narrow, with a module and a two-platform provider (the render set of the format).

- **Built** (TF-5, modules): the render set of [screens.ts](../../../web/e2e/renders/screens.ts) holds the creation
  (`new-terraform-local`), the client setup of a repository bound to no host and of one bound to a host with both clients
  (`setup-terraform-local`, `setup-terraform-bound`), the module's versions (`package-terraform-versions`), its version page with the
  archive, its size and its SHA-256 (`package-version-terraform-details`, `package-version-terraform-files`) and the CI snippet
  (`admin-ci-mapping-terraform`); the budget of [selection.ts](../../../web/e2e/renders/selection.ts) names 7 pairs. The module and its
  two versions are the seed's (`publishModules` of [seed.ts](../../../web/e2e/renders/seed.ts)).

### R-TF-014 · The test suites
Priority: **P2** · Covers: quader-only

Status: **Partly built**: the leg, the three client images and the module cases (TF-5); the provider cases follow TF-4, the remote's
test upstream TF-6.

The tiers are in [Test plan](#test-plan). The e2e set `terraform` runs in its own leg, on a push only when the format's own code
changes, and in the nightly; it loads three client images (Terraform 1.5.7, the newest Terraform, the newest OpenTofu), one test
upstream (`test/terraformstub`, from TF-6), payloads of kilobytes.

Acceptance criteria:

- `TestEveryRegisteredFormatHasAnE2ELeg` lists `terraform`; the leg's median stays below 15 minutes (the format's row in
  [test-cost.md](../../developer/test-cost.md#17-what-a-format-costs-per-tier-2026-12-09)).

- **Built** (TF-5): [test/e2e/terraformclients](../../../test/e2e/terraformclients) (one image per client, the archive checked against
  its SHA-256 pin), the pods of [terraform-clients.yaml](../../../deploy/dev/terraform-clients.yaml), the set `terraform` of
  [e2e.sh](../../../deploy/dev/e2e.sh), the job `e2e-terraform` of Test and Release and `format-terraform` in lane 2 of the nightly
  ([developer/e2e.md](../../developer/e2e.md#the-terraform-tests)). Measured locally on 2026-12-10: the set's tests 6.7 s, the step
  with its pods 52 s, under 2 KB of data; no runner median yet.

### R-TF-015 · Remote providers through the network mirror
Priority: **P2** · Covers: PKG-TF-008, PKG-TF-011

Status: **Not built** (package TF-6).

A remote repository serves the providers of its upstream through the network mirror protocol below `<repo URL>mirror/v1/`, with their
origin addresses unchanged ([Q-TF-11](#q-tf-11--remote-providers-are-served-through-the-network-mirror-under-their-origin-address)):

| Route (below `<repo URL>mirror/v1/`) | Answer |
|---|---|
| `GET <hostname>/<ns>/<type>/index.json` | `{"versions":{"3.2.4":{},…}}` |
| `GET <hostname>/<ns>/<type>/<version>.json` | `{"archives":{"linux_amd64":{"url":"<version>/<file>.zip","hashes":["h1:…","zh:…"]},…}}` |
| `GET`, `HEAD <hostname>/<ns>/<type>/<version>/<file>.zip` | the zip, fetched once from the upstream and stored |

- `<hostname>` is the origin registry's host (`registry.terraform.io`); a remote answers only for the host of its upstream (`404`
  otherwise). No binding is needed: the client names the URL in its CLI configuration.
- `zh:` comes from the upstream's verified `SHA256SUMS` (R-TF-016); `h1:` once the zip is stored. The archive URLs are relative to the
  version document and carry a grant for a token caller.
- A provider of a remote is never served through the registry protocol under Quader's host: its address would change, and with it the
  dependency lock of every configuration.

Acceptance criteria:

- The two documents and the zip route against the test upstream (unit, the kit's remote fixtures).
- `terraform init` with the mirror block installs `hashicorp/null` through `infra/tf-hashicorp` from the test upstream, and `tofu init`
  through `infra/tf-opentofu` (e2e `terraform`, nightly and on a push that changes the format).

### R-TF-016 · What a remote fetches and verifies for a provider
Priority: **P2** · Covers: PKG-TF-011

Status: **Not built** (package TF-6).

- Version list: the upstream's `GET v1/providers/<ns>/<type>/versions`, stored and refreshed like every stored document of a remote
  (R-REPO-024); versions the remote holds stay listed after the upstream dropped them (held versions).
- One fill per version and platform: the upstream's download answer, its `SHA256SUMS`, its signature and the zip. Quader verifies the
  signature over `SHA256SUMS` with the keys the upstream returned and the zip's SHA-256 against its line and `shasum`, as the client would
  have; a failure stores nothing and answers `502` with the reason
  ([Q-TF-14](#q-tf-14--a-remote-verifies-the-upstreams-signature-at-the-fill-and-keeps-the-signed-files)).
- Stored with the version: the upstream's `SHA256SUMS`, its signature and the returned keys, byte for byte; the signature is a signature
  of the role `registry` (R-SIG-002).
- Upstreams that return no keys (registry.opentofu.org may, for some providers): the zip is checked against `SHA256SUMS` alone, and the
  version shows that it carries no signature.
- The format's remote declarations: probes (the download answer starts the background download, R-REPO-065), the upstream catalogue and
  version canon (R-CUR-006, R-CUR-007), the download unit `DownloadUnitFile` (one platform's zip is what a person asked for, R-OPS-049),
  a purger of the remote's caches (R-BAK-008).

Acceptance criteria:

- Against the test upstream: a valid version is stored with its hashes; an altered zip, an altered `SHA256SUMS` and a signature by an
  unreturned key each store nothing and answer `502` (integration area `terraformremote`, one test with four cases).
- The kit's remote checks with the format's fixtures (unit).

### R-TF-017 · Remote modules
Priority: **P2** · Covers: PKG-TF-005, PKG-TF-006, PKG-TF-011

Status: **Not built** (package TF-7).

- A remote answers the module protocol of R-TF-005 for its upstream's modules: the version list from the upstream, the download answer
  with a location Quader chooses.
- The upstream's location `git::https://github.com/<owner>/<repo>?ref=<ref>` (the form registry.terraform.io and registry.opentofu.org
  answer, verified above) becomes Quader's archive route: Quader fetches `https://codeload.github.com/<owner>/<repo>/tar.gz/<ref>` once,
  stores it and answers `X-Terraform-Get: <repo URL>v1/modules/…/<version>/archive.tar.gz//*?<grant>`, the `//*` taking the archive's single
  top directory as the module root ([Q-TF-12](#q-tf-12--a-github-location-becomes-a-cached-archive-other-locations-pass-through)).
  That go-getter keeps the query with the archive's URL and not with the subdirectory is not verified; TF-7's e2e case shows it, and
  otherwise the fill stores the archive without its top directory.
- Every other location (another Git host, S3, GCS, a URL of the upstream's own) is passed to the client unchanged: the client fetches it
  itself, past Quader (H-2963).

Acceptance criteria:

- A module of the test upstream whose location is a GitHub source installs through `infra/tf-hashicorp` with Terraform and through
  `infra/tf-opentofu` with OpenTofu, the archive fetched once from the stub's codeload route (e2e `terraform`).
- The translation of each location form, and the pass-through (unit).

### R-TF-018 · Upstreams: presets, terms and tokens
Priority: **P2** · Covers: PKG-TF-011, PKG-TF-012

Status: **Not built** (package TF-6).

| Preset | Upstream URL | Extra hosts the fill may reach | Modes |
|---|---|---|---|
| Terraform Registry | `https://registry.terraform.io/` | `releases.hashicorp.com`, `github.com`, `objects.githubusercontent.com`, `release-assets.githubusercontent.com`, `codeload.github.com` | `pullThrough` only |
| OpenTofu Registry | `https://registry.opentofu.org/` | `github.com`, `objects.githubusercontent.com`, `release-assets.githubusercontent.com`, `codeload.github.com` | `pullThrough`, `mirror` |

- The creation form offers both as one-click choices, with the connection test (`GET /.well-known/terraform.json` of the upstream).
- The Terraform Registry preset carries the sentence that its terms limit use to Terraform and forbid storing a significant portion of
  its content; it offers no mirror mode ([Q-TF-13](#q-tf-13--registryterraformio-is-a-pull-through-preset-with-its-terms-and-no-mirror)).
- Another registry (GitLab's, HCP Terraform, another Quader) is a remote with its URL and an optional bearer token as the remote's
  credential (R-REPO-024); the fill sends it to the upstream's API host only, never to the extra hosts.
- The extra hosts of a preset are those its download answers were seen to name on 2026-12-10 (`releases.hashicorp.com`, a GitHub release
  for registry.opentofu.org); the GitHub release-asset hosts a redirect reaches are not verified and are confirmed by TF-6 against the
  live answers once.

Acceptance criteria:

- The presets and the connection test against the test upstream (unit and integration area `terraformremote`).

### R-TF-019 · Include and exclude patterns
Priority: **P2** · Covers: PKG-TF-013

Status: **Not built** (packages TF-6 and TF-7).

The patterns of a remote (R-REPO-024, R-AUTHZ-005) match package names: `<hostname>/<ns>/<type>` for a provider through the mirror,
`<ns>/<name>/<system>` for a module; `registry.terraform.io/hashicorp/*` admits HashiCorp's providers, `*/*/kubernetes` excludes a type. A
name the patterns exclude is absent from the documents and its routes answer `404`.

Acceptance criteria:

- The pattern subject of each package kind (unit, `TestR_AUTHZ_005_EveryFormatTellsAPatternInsideAPackage`).

### R-TF-020 · Virtual repositories
Priority: **P2** · Covers: PKG-TF-014

Status: **Not built** (package TF-8).

- Module and provider lists are merged over the members in their order; for one version the first member that has it wins, with its
  archive or zips, its `SHA256SUMS`, its signature and its key ([Q-TF-15](#q-tf-15--a-virtual-repository-takes-each-version-from-its-first-member)).
  A virtual repository holds no key.
- Through the registry protocol a virtual serves its local members' providers and every member's modules; its mirror serves each
  `<hostname>` from the members whose upstream it is, and a local member's providers only for a host bound to that member or to this
  virtual.
- Uploads go to the deploy target. The virtual gate, claims and the shadowing check of R-AUTHZ-009 and R-AUTHZ-018 apply to module and
  provider names, so a public module cannot take the name of a claimed namespace.

Acceptance criteria:

- Merge order, the winning key, the mirror's dispatch by host, the upload through the virtual (integration area `terraformvirtual`, one
  test per rule).

### R-TF-021 · Key rotation
Priority: **P2** · Covers: PKG-TF-010

Status: **Not built** (package TF-9).

- An operation generates a `next` key; a job signs every version's `SHA256SUMS` with it and stores the new signature beside the old one;
  promotion makes it `primary`, and from then the download answer returns the new key with the new signature. The old key becomes
  `retired`.
- Clients pin no key: Terraform takes the keys of each download answer, so a rotation needs nothing on the client. A lock file pins only
  hashes, which a rotation does not change.

Acceptance criteria:

- After promotion, every version's download answer names the new key and its signature verifies; a version published during the job is
  signed by the primary key of its commit (integration area `terraformlocal`).

## Test plan

Each behaviour once, at the cheapest tier that shows it (CLAUDE.md, "Tests stay runnable"). Estimated seconds are [I] until the
packages measure them; payloads are bytes to kilobytes.

| Tier | What | Data | Seconds [I] |
|---|---|---|---|
| Unit, `internal/formats/terraform` | grammars, route table, documents, archive and zip validation, multipart, `h1:`, `SHA256SUMS`, location translation, snippets; the kit (`formattest.Run`) and the fuzz target of `Match` | fixture archives of under 2 KB, a test key | 60 to 90 package seconds (mean of today's formats 88) |
| Unit, `internal/openpgp`, `internal/auth`, `internal/api/dispatch` | RSA generation, the signature read back, the grant, the bound-host paths | one RSA 3072 test key in `testdata` | under 5 |
| Integration, `terraformlocal` (shard a) | publish, idempotence, conflicts, grants with a token and a CI token, delete, restore, reindex, rotation | kilobytes | 60 to 90 |
| Integration, `terraformremote` (shard c) | fill and verification against `test/terraformstub` (stubkit), refusals, presets | the stub's two providers and one module | 40 to 60 |
| Integration, `terraformvirtual` (shard d) | merge, winning key, mirror dispatch, upload | kilobytes | 20 to 40 |
| e2e `terraform` (its own leg) | Terraform 1.5.7, newest Terraform, newest OpenTofu: install of a module and a two-platform provider from the bound main host, a tampered signature refused, the mirror and a remote module from the stub (TF-6, TF-7) | under 50 KB | about 1 to 2 minutes of tests in a leg of about 12 minutes |
| Renders | creation, setup, repository with key panel, module version, provider version | one module, one provider | at most 12 pairs |

- The tiny provider is a zip of a shell script named `terraform-provider-inventory_v0.3.0` per platform: `init` verifies and unpacks it
  but does not run it (not verified; the e2e set proves it, and a Go-built stub of a few MB replaces it if it does not hold).
- `test/terraformstub` serves discovery, the module and provider protocols, release files under a second host name and a codeload route
  from fixtures, with a counting mode; it is built on `test/stubkit` like the other formats' stubs.

## Catalog coverage

Every entry of the catalog page, with what this page does. "Phase A" and "Phase B" name the plan's phases; "Deferred" means it stays in
FULL.md; "Not offered" means Quader decided against it.

<details>
<summary>PKG-TF-001 to PKG-TF-023</summary>

| Entry | Decision | Where |
|---|---|---|
| PKG-TF-001 Registry repositories | Phase A (local), phase B (remote, virtual); one repository holds both kinds, no registry type | R-TF-001, Q-TF-1 |
| PKG-TF-002 OpenTofu clients | Phase A; tested with the newest OpenTofu; the mirror snippet excludes `registry.opentofu.org` for `tofu` | R-TF-001, R-TF-012 |
| PKG-TF-003 State backend type | Deferred: the pipeline keeps its state in an `s3` bucket (Q-TF-19) | [Deferred](#deferred) |
| PKG-TF-004 Module layout and deploy | Phase A as `PUT upload/modules/…` with a zip or tar.gz archive; the catalog's path `<version>.zip` is not offered | R-TF-004, Q-TF-6 |
| PKG-TF-005 Module addresses | Phase A through a bound host; the repository key is never folded into the namespace | R-TF-002, R-TF-005, Q-TF-2 |
| PKG-TF-006 Module source host override | Phase B as the translation of GitHub locations, always on; no switch | R-TF-017, Q-TF-12 |
| PKG-TF-007 Provider registry protocol | Phase A | R-TF-007 |
| PKG-TF-008 Provider network mirror | Phase B for remotes | R-TF-015 |
| PKG-TF-009 Provider package layout and deploy | Phase A as one multipart request per version | R-TF-006, Q-TF-7 |
| PKG-TF-010 Provider signing key | Phase A: generated by Quader per repository; rotation phase B; import Deferred | R-TF-008, R-TF-021, Q-TF-8 |
| PKG-TF-011 Remote repositories | Phase B with one URL and presets; the catalog's three URLs are not needed (the extra hosts of a preset) | R-TF-015 to R-TF-018 |
| PKG-TF-012 Token-authenticated upstreams | Phase B as the remote's bearer credential | R-TF-018 |
| PKG-TF-013 Include and exclude patterns | Phase B | R-TF-019 |
| PKG-TF-014 Virtual repositories | Phase B | R-TF-020 |
| PKG-TF-015 Recalculate index | Phase A as the reindex of R-REPO-016 | R-TF-011 |
| PKG-TF-016 Interactive login | Deferred | [Deferred](#deferred) |
| PKG-TF-017 Manually configured token | Phase A, `TF_TOKEN_<host>` and the `credentials` block | R-TF-009, R-TF-012 |
| PKG-TF-018 to PKG-TF-022 State storage, locking, encryption, history, client configuration | Deferred with PKG-TF-003 | [Deferred](#deferred) |
| PKG-TF-023 Companion CLI | Not offered: Quader has no companion CLI; `curl` publishes | Q-TF-18 |

</details>

## Changes to other pages

[endpoints.md](../endpoints.md) is changed with this page (R-EP-021, Q-EP-100, Q-EP-101, the Terraform rows of R-EP-007). Every other
change is made by the package that builds its mechanism, in the same change as its code, because several blocks are held equal to the
code by tests; the decision IDs below are reserved for those edits:

| Page | Change | Package | Decision |
|---|---|---|---|
| [README.md](../README.md) | Pages table: the row of this page (made with this page) | — | Q-TF-1 |
| [architecture.md](../architecture.md) | R-ARCH-003: the tree lines of `internal/formats/terraform` and `internal/formatdata/terraform`; R-ARCH-008: the facts' bound-host paths and the route's grant declaration, with their ADR | TF-1, TF-2, TF-3 | Q-EP-100, Q-EP-101 |
| [identity-and-authentication.md](../identity-and-authentication.md) | R-AUTH-001: the download grant as a credential source on declaring routes | TF-2 | Q-EP-100 |
| [authorization.md](../authorization.md) | R-AUTHZ-007: the Terraform action table; R-AUTHZ-009: the virtual gate of discovery and of the mirror | TF-3, TF-8 | Q-AUTHZ-440 |
| [repositories-and-proxy.md](../repositories-and-proxy.md) | R-REPO-009: the creation hook that generates the key; R-REPO-024: the presets; R-REPO-065: the format's probes | TF-4, TF-6 | Q-REPO-520 |
| [signatures.md](../signatures.md) | R-SIG-002: the Terraform row (OpenPGP over `SHA256SUMS`, roles `registry` and `publisher`); R-SIG-063: what the gate judges | TF-4 | Q-SIG-440 |
| [ci-federation.md](../ci-federation.md) | R-CI-027: `format=terraform` | TF-5 | Q-TF-10 |
| [vulnerability-scanning.md](../vulnerability-scanning.md) | R-VULN-038: the row without a runtime; R-VULN-003: no ecosystem | TF-3 | Q-TF-16, Q-TF-17 |
| [storage.md](../storage.md) | R-STOR-071: the format's row, nothing declared | TF-4 | — |
| [operations-and-observability.md](../operations-and-observability.md) | R-OPS-049: `DownloadUnitFile`; the audit events of a publish and of a key | TF-4, TF-6 | — |
| [backup-and-restore.md](../backup-and-restore.md) | R-BAK-004: the format's tables; R-BAK-008: the remote's purger | TF-3, TF-6 | — |
| [api-and-ui.md](../api-and-ui.md) | The signing-key panel and its read operation; the setup templates and the guide | TF-4, TF-5 | — |

## Deferred

| What | Why |
|---|---|
| A state backend (PKG-TF-003, PKG-TF-018 to PKG-TF-022) | The provisioning pipeline keeps its state in an `s3` bucket beside Quader (Q-TF-19); a backend in Quader stays in FULL.md block D |
| `terraform login` and `tofu login` (`login.v1`, PKG-TF-016) | A pipeline uses `TF_TOKEN_<host>`; an OAuth flow with loopback redirects for people comes after phase B |
| Import of a signing key | Clients pin no key, so a generated key serves every case of phase A |
| OpenTofu's `packages` and `use_registry_credentials` in the download answer | Optional; Terraform does not read them |
| The client digest of the zip route (R-STOR-071) | Both clients compare the zip with `shasum`; the declaration needs its e2e case of an altered object |
| A binding made at run time in the administration | `host_roots` is Helm configuration today (R-EP-006); a second registry needs a values change and a rollout |
| Runtime end of life from a module's `required_version` | Needs the HCL parsed (Q-TF-16) |
| Testing the oldest supported OpenTofu (1.6) | Three client images bound the leg; the newest OpenTofu shares its OpenPGP library with Terraform 1.6 and later |

## Security notes

- **What the signature proves.** Terraform trusts whatever key the registry returns with a version, so for a local repository the
  signature proves that the bytes came through Quader, not who built them; TLS to the bound host is what the client relies on. A
  deploy permission on a Terraform repository is a permission to run code in every pipeline that installs from it (H-2962). The
  publisher's own signature, when uploaded, is kept and judged by the signature layer.
- **Grants.** A grant works for whoever holds the URL until `qdr_exp` (300 s by default) and only while its token is valid and still
  allowed to read; it is never logged in clear (R-EP-021, H-2961).
- **Keys.** A repository's private key is sealed with the stored-secret key ring like the Debian keys (R-ARCH-021); whoever holds the key
  ring and a database dump can sign for that repository's host.
- **Remotes.** A remote verifies the upstream's signature before it stores a provider; it cannot verify a module, for which the
  registries announce no digest (H-2965), and it does not fetch module locations outside GitHub (H-2963).
- **Dependency confusion.** An address names its host, so a local provider and a public provider of the same name are distinct to the
  client; inside one virtual repository, claims and the shadowing check decide (R-TF-020).

## Decisions

### Q-TF-1 · One format for both clients, and one repository for modules and providers

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) One format `terraform`; a repository holds modules and providers (chosen) | No registry type; the package name's segment count tells the kind | Nothing beyond the format | One bound host serves a pipeline's modules and providers; one key, one set of members | A repository's lists mix two kinds (the screen shows the kind) |
| (b) A registry type per local repository, as the catalog lists | A local repository is a module or a provider repository | A setting, its validation and its screen | Mirrors the catalog | A host binds one repository, so modules and providers would need two hosts, which the discovery document cannot split |
| (c) Two formats, `terraform-module` and `terraform-provider` | Each with its own routes | Two format packages, two legs | Clean separation | Doubles the format's constant in every tier (CLAUDE.md); one discovery document must still name both |

**Choice:** (a). OpenTofu is a client of the same format (PKG-TF-002).

**Rationale:** discovery names both services on one host, and the host binds one repository, so the protocol itself asks for one
repository that serves both kinds.

**Applied in the spec:** R-TF-001, R-TF-003.

### Q-TF-2 · A registry is a bound host, never a namespace that carries the repository

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) One host per registry through `host_roots` (chosen) | `quader.example.com/acme/network/aws` reaches the bound repository | The bound-host paths of TF-1 (about 1.5 builder-days) | Addresses are the ecosystem's own; R-EP-007 already reserved it | A second registry needs a second host (name, certificate) |
| (b) The repository folded into the namespace, as the catalog proposes (`tf-local__acme`) | Discovery on every host, the namespace split at a separator | A parser and its edge cases | No binding | Provider namespaces accept `_` only since terraform-registry-address v0.5.0, so older clients cannot even parse such an address; module namespaces are 64 characters at most, shared with the key; every address of a team changes when a repository is renamed |
| (c) A host per repository under a wildcard | `tf-local.registry.example.com` | Wildcard host, label binding | No configuration per repository | A label cannot name a project and a repository (Q-EP-76) |

**Choice:** (a).

**Rationale:** the address grammar has no room for a repository (verified in terraform-registry-address v0.5.0), and the binding is the
mechanism the endpoints page reserved for exactly this case.

**Applied in the spec:** R-TF-002; [endpoints.md](../endpoints.md) R-EP-007.

### Q-TF-3 · The main host may be bound, so the first registry needs no new name or certificate

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) `endpoints.default.hostRoots` may bind the main host (chosen) | `quader.example.com/acme/network/aws`; only `/.well-known/terraform.json` changes meaning there | None: the configuration accepts the main host today (`resolveEndpoint` puts the base URL's host in the default endpoint's hosts) | The owner's pipeline needs no DNS name, certificate or Ingress change | One Terraform registry per installation on the main host |
| (b) A dedicated host per registry, always | `tf.example.com` | A DNS name, a certificate and an Ingress rule per registry | Separation | Infrastructure work before the first `terraform init` |

**Choice:** (a); a further registry takes (b).

**Rationale:** the dispatcher reads a binding per format (`BoundRepository` returns no binding for a repository of another format), so
`/v2/` and every path-based route on the main host keep their meaning; this is verified in the code and held by TF-1's unit test.

**Applied in the spec:** R-TF-002; the conventions above.

### Q-TF-4 · Terraform 1.5 and later and OpenTofu 1.6 and later, three clients tested

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) Supported: Terraform 1.5+, OpenTofu 1.6+; tested: Terraform 1.5.7, newest Terraform, newest OpenTofu (chosen) | Three client images | About 1 minute of tests in the leg | 1.5.7 is the last release under the MPL and still common; it is the last with x/crypto's OpenPGP, the riskiest difference | OpenTofu 1.6 untested |
| (b) Terraform 1.0+, as the catalog lists | `TF_TOKEN_<host>` exists only from 1.2 | A fourth image | Catalog parity | Pipelines would need a credentials file; 1.0 to 1.4 share 1.5's library, so a test of 1.0 adds little |
| (c) Newest only | One image per client | Smallest leg | Cheapest | The x/crypto path untested, and it decides the key type (Q-TF-9) |

**Choice:** (a).

**Rationale:** the two OpenPGP libraries are the one client difference that can fail a signature; (a) tests both with the least images.

**Applied in the spec:** R-TF-001, R-TF-014.

### Q-TF-5 · A module download answers 204 with X-Terraform-Get

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) `204` with the header (chosen) | What registry.terraform.io answers | None | Both clients read it (verified in their source) | — |
| (b) `200` with a JSON `location` | What registry.opentofu.org answers | None | OpenTofu's newer form | Terraform needs the header and fails without it |
| (c) Both, by `User-Agent` | Two answers | A branch and two tests | Each client its native form | A behaviour switched on a header the client may not send faithfully |

**Choice:** (a).

**Rationale:** one answer that both clients accept.

**Applied in the spec:** R-TF-005.

### Q-TF-6 · A module is one archive with a configuration file at its root

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) `PUT upload/modules/<ns>/<name>/<system>/<version>`, zip or tar.gz by its first bytes, a configuration file at the root required, a deleted version tombstoned (chosen) | One request per version | Validation in TF-3 | A packaging error (an extra top directory) fails at publish, not at the first `terraform init`; a version number never names two contents | A module whose files sit only in a subdirectory is refused |
| (b) The catalog's `PUT <ns>/<name>/<system>/<version>.zip` | The suffix tells the type | Same | Catalog parity | A path that looks like a file of a generic repository; tar.gz not covered |
| (c) Accept any archive | No root check | Less | Fewer refusals | The error reaches every user of the module instead of its publisher |

**Choice:** (a).

**Rationale:** a refusal at publish costs one person once; a broken version costs every pipeline that locks it.

**Applied in the spec:** R-TF-003, R-TF-004.

### Q-TF-7 · A provider version is published in one request

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) One multipart `PUT` per version with every file (chosen) | The version is sealed and signed in one transaction | Multipart parsing (as NuGet's push) | A client never sees a half-uploaded version or a `SHA256SUMS` and a signature of two different moments | A loop in the publishing script builds the parts |
| (b) One `PUT` per file, as the catalog lists | Platforms arrive one by one | Re-render and re-sign after each file | `curl -T` per file | Between two uploads the signed file set changes; a client in between reads a mismatch; when is a version complete? |
| (c) Per-file uploads and a closing `POST …/publish` | Staged | A staging state and its cleanup | Large releases in pieces | State that no other format has |

**Choice:** (a).

**Rationale:** the signature covers the version's file set, so the file set has to arrive at once.

**Applied in the spec:** R-TF-006.

### Q-TF-8 · Quader signs SHA256SUMS with the repository's key; the publisher's signature is kept, not served

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) A key per repository generated by Quader signs every version; an uploaded publisher signature is stored for the signature layer (chosen) | Publishing needs no key on the publisher's side | The key table, generation and signing (part of TF-4) | Any CI job publishes with `curl`; the client's check never fails for a key mismatch; rotation is Quader's alone | The client's check proves only that the bytes came through Quader (H-2962) |
| (b) The publisher's signature and key are required and served, as the catalog lists | The repository holds the publisher's public key | Key upload and matching | The client checks the publisher | Terraform trusts any key the registry returns, so the check adds nothing a compromised Quader could not forge; every publisher needs GPG in CI |
| (c) Both signatures in one `.sig` file | Two signature packets | Same as (a) plus (b) | Both proofs | Whether both libraries read a second packet is not verified |

**Choice:** (a).

**Rationale:** with the keys taken from the registry's own answer, the protocol's signature can only prove the registry; Quader makes
that proof cheap and keeps the publisher's proof where it can be judged against trust anchors (R-SIG).

**Applied in the spec:** R-TF-006, R-TF-008; signatures.md (Q-SIG-440, reserved).

### Q-TF-9 · The key is RSA 3072

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) RSA 3072, version 4 (chosen) | A generator beside `openpgp.Generate` | About half a day in TF-4 | x/crypto's `openpgp` (Terraform up to 1.5) reads it; the publishing page names RSA; 3072 is `MinImportRSABits` | Larger signatures |
| (b) EdDSALegacy, Quader's default for Debian | `openpgp.Generate` as it is | None | Already built | x/crypto's `openpgp` reads no algorithm 22, so Terraform 1.5 fails |
| (c) RSA 4096 | Same generator | Same | Margin | Slower generation per repository, no client asks for it |

**Choice:** (a).

**Rationale:** the oldest supported client decides the algorithm, and Terraform 1.5 reads no EdDSA key.

**Applied in the spec:** R-TF-008.

### Q-TF-10 · A CI job exports its exchanged token as TF_TOKEN_host and needs no credentials helper

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) `export TF_TOKEN_<host>="$QUADER_TOKEN"` after the exchange (chosen) | The token minted at job start; each client process reads the variable | One snippet line | Read per process, so a re-exchange takes effect at the next command; no file holds the token | No form for a host with a port (the `credentials` block then) |
| (b) A `credentials` block written to `TF_CLI_CONFIG_FILE` | A file in the job's workspace | One heredoc | Works with a port | The token sits in a file an artifact upload may carry away |
| (c) A credentials helper that exchanges on demand | A program the CLI calls | A helper binary per platform, its distribution | Refresh without the job's help | The helper would need the ID token, which is the job's anyway; Terraform asks the helper per host, not per expiry |

**Choice:** (a); (b) for a host with a port.

**Rationale:** the CI token lives 15 minutes by default (R-CI-016) and a GitLab job can exchange the same ID token again until its
timeout, so a variable set at the exchange covers every `init` of the job without a program of Quader's on the runner.

**Applied in the spec:** R-TF-009, R-TF-012; ci-federation.md R-CI-027 (TF-5). For a host with a port the snippet appends the block to
`~/.terraformrc` in the job's home, which no artifact upload of the workspace carries.

### Q-TF-11 · Remote providers are served through the network mirror under their origin address

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) The network mirror protocol, addresses unchanged (chosen) | `hashicorp/aws` stays `registry.terraform.io/hashicorp/aws` | The mirror routes in TF-6 | Lock files and configurations stay valid with and without Quader; no binding | Each client configures the mirror in its CLI configuration |
| (b) Re-serve them through the registry protocol under Quader's host | `quader.example.com/hashicorp/aws` | Re-signing or passing keys | No CLI configuration | Every address in every configuration changes, and with it the provider's identity in state files |

**Choice:** (a).

**Applied in the spec:** R-TF-015.

### Q-TF-12 · A GitHub location becomes a cached archive; other locations pass through

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) Translate `git::https://github.com/<o>/<r>?ref=<ref>` to a cached codeload archive, pass other locations through (chosen) | The public registries' modules are GitHub sources (the sample read) | About a day in TF-7 | The common case is cached and needs no Git on the runner | Other sources bypass Quader (H-2963) |
| (b) Run Git in Quader for every Git location | A Git client in the fill | A Git dependency, its sandbox | Covers every Git host | Executes a foreign protocol on untrusted input inside Quader |
| (c) Pass every location through | No archive of remotes | None | Simplest | No caching of modules at all |

**Choice:** (a).

**Applied in the spec:** R-TF-017.

### Q-TF-13 · registry.terraform.io is a pull-through preset with its terms and no mirror

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) Preset, `pullThrough` only, the terms named on the form (chosen) | Caching what the installation's users fetch | A sentence and a mode rule | The owner's rule offers the well-known upstreams; a cache of fetched versions is not a copy of a significant portion | The terms' current text is not verified |
| (b) No preset | The administrator types the URL | None | No reading of the terms needed | Against the owner's rule on presets |
| (c) Preset with mirror mode | A copy of the registry | None | Parity with other formats | The terms (as quoted in 2023) forbid storing a significant portion |

**Choice:** (a).

**Rationale:** the terms quoted in 2023 ("solely for use with, or in support of, HashiCorp Terraform"; "You shall not store any significant
portion of any Content in any form"; LinuxFR 2023-09-01, TechTarget 2023-10-11) bound a mirror, not a cache; OpenTofu clients resolve
`hashicorp/*` through registry.opentofu.org, whose preset has no such restriction found.

**Applied in the spec:** R-TF-018.

### Q-TF-14 · A remote verifies the upstream's signature at the fill and keeps the signed files

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) Verify the signature with the returned keys and the zip against `SHA256SUMS`, store all four byte for byte (chosen) | Quader does the check the mirror protocol takes from the client | Part of TF-6 | A mirror client checks only hashes, so the check must happen somewhere | Trusts the upstream's keys, as the client would |
| (b) Store without verifying | Hashes only | Less | — | A poisoned answer would be served with matching hashes |

**Choice:** (a).

**Applied in the spec:** R-TF-016.

### Q-TF-15 · A virtual repository takes each version from its first member

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) First member in order wins per version, with its signature and key (chosen) | The platform's merge rule (R-AUTHZ-009) | Part of TF-8 | A signature and its key always come from one member | — |
| (b) Re-sign merged versions with a key of the virtual | A key per virtual | A key and a signing job | One key per host | A second signature of bytes a member already signs; rotation of two keys |

**Choice:** (a).

**Applied in the spec:** R-TF-020.

### Q-TF-16 · No runtime is declared while the HCL is not parsed

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) The format's row of R-VULN-038 names no runtime, with the reason (chosen) | No end-of-life cap | None | A module's `required_version` is HCL and judges either CLI; a provider declares protocols only | No grade cap for a module that runs only on an ended release |
| (b) Parse `required_version` with hashicorp/hcl and map it to `terraform` and `opentofu` of endoflife.date | A new dependency and two products | About a day | The cap | A new parser of untrusted input for a cap |

**Choice:** (a).

**Applied in the spec:** R-TF-004; vulnerability-scanning.md R-VULN-038 (TF-3).

### Q-TF-17 · No vulnerability ecosystem for the format

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) The format is not matched; its versions are `not_covered` (chosen) | OSV names no Terraform ecosystem (its list of 2026-12-10) | None | Nothing to match against | Provider binaries are not scanned (H-2964) |
| (b) Scan provider zips with the image scanner's Go binary detection | A new scan input | Several days | Finds vulnerable Go modules | A new kind of scan for one format |

**Choice:** (a).

**Applied in the spec:** vulnerability-scanning.md R-VULN-003 (TF-3).

### Q-TF-18 · What of the catalog is not offered

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) No companion CLI (PKG-TF-023), no switch for the module source override (PKG-TF-006), no registry type (PKG-TF-001), no three-URL remote (PKG-TF-011) (chosen) | `curl` publishes; the translation is always on; one URL and a preset's extra hosts | None | Each is either a product Quader does not have or a knob nobody asked for | — |
| (b) Build them | Catalog parity | Days | — | No user asks for them |

**Choice:** (a).

**Applied in the spec:** [Catalog coverage](#catalog-coverage).

### Q-TF-19 · The provisioning pipeline keeps its state in an `s3` bucket beside Quader

Status: **Decided by the owner on 2026-12-10** (the plan's question 1, his choice of the recommended option).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The CI system's own state (GitLab's `http` backend) | The project that runs the pipeline holds it | No infrastructure | GitLab only |
| (b) The `s3` backend on a bucket of the installation's object store, `use_lockfile = true` (chosen) | A bucket next to Quader's, not inside Quader | Both clients support it ([Terraform](https://developer.hashicorp.com/terraform/language/backend/s3), [OpenTofu](https://opentofu.org/docs/language/settings/backends/s3/)); a broken Quader can still be repaired by the pipeline | Whether the Ceph object gateway honours `If-None-Match` for the lock file is not verified; the `kubernetes` backend is the fallback |
| (c) The `kubernetes` backend | A Secret per state, a Lease as the lock | Runners in the cluster reach it | A Secret's size limit |
| (d) A state backend in Quader (PKG-TF-003) | A repository type with locking, encryption, history | One product | 6 to 10 builder-days, and circular: a Quader that fails holds the state needed to repair it |

**Choice:** (b). The provisioning pipeline's snippet ([terraform-provider.md](../terraform-provider.md) R-TFP-012) shows the backend
block with the bucket as a placeholder.

**Applied in the spec:** [Deferred](#deferred), the catalog coverage of PKG-TF-003, R-TFP-012.

### Q-TF-28 · An uploaded SHA256SUMS names every uploaded zip

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) Every line names an uploaded file with its SHA-256, and every uploaded zip has a line (chosen) | The publisher's file describes exactly the platforms Quader serves | One loop | The publisher's signature, shown with the version, covers every zip of it | A release uploaded with fewer platforms than it built needs its `SHA256SUMS` cut to them, and its signature made again |
| (b) Only the lines are checked | A zip may be missing from the publisher's file | None | Fewer refusals | A version whose publisher signature covers only some of its zips looks signed by the publisher |

**Choice:** (a).

**Rationale:** the publisher's signature is judged by the signature layer and can be required by a gate (H-2962); it may only be read as
covering the version when it covers each of its zips.

**Applied in the spec:** R-TF-006.
### Q-TF-34 · The dev profile binds a second name of the default endpoint, not the main host

Status: **Decided by the development agent** (TF-5) — selected from the options below; it stands until the owner objects.

The e2e set needs a host bound to its repository that the clients reach on 443 (a module address has no port) and whose name holds a dot
(terraform-registry-address refuses a module hostname without one). The dev profile's main host is `localhost` on the edge's port of
the run: neither holds.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) A second name of the default endpoint, `tf-registry.quader.localhost`, bound to `e2e/terraform` (chosen) | `config.server.additional_base_urls` names it without a port, the Ingress, the edge certificate and `hostRoots` name it; the client pods resolve it to their loopback, where a forwarder on 443 relays to the edge | Five lines of `values-dev.yaml`, one name in `pki.yaml`, a `hostAliases` and a second forwarder in the client pods | The binding of a production installation's second registry, exercised as an operator writes it; the main host keeps its meaning | It does not exercise Q-TF-3's binding of the main host |
| (b) Bind the main host `localhost` | As Q-TF-3 (a) | None in the values | Q-TF-3 as written | `localhost` has no dot, so no client accepts it in a module address; its port is the run's, so no `TF_TOKEN_<host>` names it |
| (c) Run the clients against a further endpoint of its own | A Service and an Ingress of the endpoint | A further endpoint in the dev values, its certificate, its Ingress | Separation | More to start in every leg; the default endpoint's binding untested |

**Choice:** (a).

**Rationale:** (b) cannot work with any client, and (a) is the same mechanism with a name the clients accept: what Q-TF-3 binds on the
main host is the binding of R-EP-006 on a host of the default endpoint, which (a) exercises on the other host of that endpoint. The
main host's binding stays covered by the unit test of TF-1.

**Applied in the spec:** R-TF-002 (the acceptance criterion names the set's bound host), R-TF-014; [deploy/dev/values-dev.yaml](../../../deploy/dev/values-dev.yaml),
[deploy/dev/terraform-clients.yaml](../../../deploy/dev/terraform-clients.yaml).

### Q-TF-35 · The token of the bound host goes into TF_TOKEN_host per shell or a credentials block the shell writes

Status: **Decided by the development agent** (TF-5) — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) The variable `TF_TOKEN_<host>` in a line per shell (sh, PowerShell, cmd), and as a fold a shell's heredoc that appends the `credentials "<host>"` block to `~/.terraformrc` or `~/.tofurc` with the token expanded, the file made the reader's alone first (chosen) | The setup data names the bound host (`SetupData.BoundHost`, ADR-346), a template function writes the variable's name | One field, one function | The variable is what a pipeline sets too (Q-TF-10); a host with a port, which no variable names, still has a way | The token stands in a file when the block is used |
| (b) The `credentials` block with `${QUADER_TOKEN}` in the file, TF-3's first setup | The reader replaces the reference | None | One snippet | The CLI configuration expands no variable, so the file as shown holds a reference the client sends as the token |
| (c) `terraform login` | The login protocol | `login.v1` and an OAuth client ([Deferred](#deferred)) | No token handled by hand | Not offered in this phase |

**Choice:** (a). Without a bound host the shell's snippet says how an operator binds one, and the snippets of the module and of `init`
are left out; the publish needs no bound host and stays.

**Rationale:** a snippet that works when pasted: the variable is read per process and leaves nothing behind, the block is the documented
way for a port, and the shell expands the token because the file cannot.

**Applied in the spec:** R-TF-009, R-TF-012; [setup.go](../../../internal/formats/terraform/setup.go), ADR-346.

## What this does not cover

The gaps of what is built are on the security page [terraform.md](../../security/terraform.md#what-this-does-not-cover). Below are
H-2962 and H-2964, gaps of the design that are live since TF-4 built the provider publish, and the gaps of mechanisms that are not built.

### H-2962 · A deploy permission on a Terraform repository runs code in every pipeline that installs from it

Live with R-TF-006 and R-TF-008. The client's signature check proves only that a provider came through Quader (Q-TF-8): whoever may
deploy to `infra/tf-local` (a person, a stolen CI token of a mapping that grants `deploy`) publishes a provider that every pipeline runs
with its cloud credentials. Versions are immutable and the publish is audited (`package.published`); the signature gate of a repository
(R-SIG stage 3) can require a verified publisher signature over the zips (Q-SIG-440), which is the mitigation available today.

### H-2963 · Remote module locations outside GitHub bypass Quader

Dormant until TF-7. A module of a remote whose upstream location is not a GitHub source is fetched by the client from its origin: no
cache, no malware scan, no curation rule, and an installation without internet access fails there. Real for modules of the public
registries hosted elsewhere.

### H-2964 · Provider binaries are not scanned for known vulnerabilities

Live with R-TF-006. A provider is a Go executable; no advisory ecosystem covers Terraform providers (Q-TF-17), and the image scanner
does not read zips. A provider built with a vulnerable Go module shows no finding.

### H-2965 · A remote module is cached as its first fetch, with nothing to verify it against

Dormant until TF-7. The registries announce no digest for a module, only a location. A location pinned to a commit (`ref=<sha>`, the
form the sample answers carry) fixes the content; a location naming a tag or a branch is cached as it was at the first fetch, and a
poisoned first fetch is kept.
