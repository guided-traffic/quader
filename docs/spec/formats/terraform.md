# Terraform and OpenTofu registries

Status: specification, **built**: the local class's modules and providers with discovery on a bound host, the download grant of their
files, the repository's signing key and the client surface of both: the snippets, the CI snippet, the screens and the e2e set with the
three clients (phase A, TF-1 to TF-5); the remote class's providers and modules, virtual repositories and the key rotation (phase B,
TF-6 to TF-9, [developer/terraform.md](../../developer/terraform.md)); a module's README and its submodules' and examples' on its pages (R-TF-022, TF-DOC, FC-28). The owner's decision
of 2026-12-10 puts the Terraform registry ahead of Hugging Face, so that a
CI pipeline can provision a Quader installation with Terraform or OpenTofu and fetch Quader's provider and the team's modules from a
Quader repository. Phase A (packages TF-1 to TF-5: local modules and providers, discovery on a bound host, the signing key, the download
grant, the client surface) is what that pipeline needs; phase B (TF-6 to TF-9: remotes, virtual repositories, key rotation) completes
the format, and both go before Hugging Face (the owner, 2026-12-10: "Phase A und B vor HF"). The pipeline's state lives outside Quader
(Q-TF-19). Built in nine packages, TF-1 to TF-9, on 2026-12-10 and 2026-12-11; the virtual repository over a remote member that
serves modules was a tenth, TF-8b. A provider's documentation, published with it and shown as pages, came with TF-PDOC
(R-TF-023, 2026-12-11); since FC-31 (2026-12-14) a remote of the OpenTofu Registry fetches a provider version's documentation itself,
and a remote of registry.terraform.io does not, by that registry's terms (R-TF-024, Q-TF-94). Since FC-27 (2026-12-14) a remote also
serves a module in a subdirectory of a GitHub repository itself (Q-TF-60).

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
| The location forms: Terraform's `detect_remote_shorthands.go` detects GitHub (`github.com/<o>/<r>[/<a>]` becomes `git::https://github.com/<o>/<r>.git//<a>`, query kept), Git over SSH (`git@host:path`), Bitbucket (`bitbucket.org/<p>` becomes `git::https://bitbucket.org/<p>.git`), GCS and S3; OpenTofu's `getter.go` the same through go-getter's detectors, Bitbucket's after asking its API for the SCM; **neither detects GitLab** | [V] 2026-12-15, `internal/getmodules/moduleaddrs/` of Terraform `main` ff79b3b4, `internal/getmodules/getter.go` of OpenTofu `main` 08bf77f8 | R-TF-017, Q-TF-100 |
| go-getter's client takes the archive type from `archive=` (taken off the address; `false` turns it off) or the longest path suffix of the decompressors (Terraform: `bz2`, `tbz2`, `tar.bz2`, `tar.tbz2`, `gz`, `tar.gz`, `tgz`, `xz`, `tar.xz`, `txz`, `zip`; OpenTofu the same without `tbz2`), checks `checksum=`, splits `//<dir>` before the query; its HTTP getter without an archive type reads another location from `X-Terraform-Get` or a `terraform-get` meta tag; its Git getter reads `ref`, `sshkey` and `depth`, checks out the ref as `git` resolves a name (a tag before a branch), no ref as the default branch, and clones submodules | [V] 2026-12-15, `client.go`, `get_http.go`, `get_git.go` of go-getter v1.8.6, v1.8.8 and v1.8.10 (the checkout identical) | Q-TF-100, Q-TF-102, Q-TF-103 |
| GitLab's module registry answers a download `204` with `X-Terraform-Get: /api/v4/packages/terraform/modules/v1/<ns>/<name>/<system>/<version>/file?token=<jwt>&archive=tgz`, relative to its own host | [V] 2026-12-15, `lib/api/terraform/modules/v1/namespace_packages.rb` of gitlabhq `master` d7b9a617 | R-TF-017 |
| The getters both clients register: `file`, `gcs`, `git`, `hg`, `http`, `https`, `s3` (Terraform), the same and `oci` (OpenTofu). go-getter's S3 getter reads the region and bucket from `s3[-<region>].amazonaws.com/<bucket>/<key>`, `<bucket>.s3[-.]<region>.amazonaws.com/<key>`, else the bucket from the path and `region=`, `version=` as the object's version and `aws_access_key_id`, `aws_access_key_secret`, `aws_access_token` as its key; its GCS getter a host `*.googleapis.com` with the path `/storage/v1/<bucket>/<object>` and `#<generation>`; its Mercurial getter `rev=`, `hg update` to the default branch without one | [V] 2026-12-15, `internal/getmodules/getter.go` of Terraform and OpenTofu `main`, `get_s3.go` `parseUrl`, `get_gcs.go` `parseURL`, `get_hg.go` of go-getter v1.8.10 | Q-TF-105 to Q-TF-110 |
| Git's smart HTTP, protocol version 2: `POST <repo>/git-upload-pack` with `Git-Protocol: version=2` and `command=ls-refs` answers without a `GET …/info/refs` first on github.com, gitlab.com and bitbucket.org; gitlab.com names an annotated tag's commit as `peeled:`; bitbucket.org advertises `fetch=shallow` and `object-format=sha1` | [V] 2026-12-15, one `curl` each | Q-TF-102 |
| Provider versions and download: the fields of the protocol (`protocols`, `os`, `arch`, `filename`, `download_url`, `shasums_url`, `shasums_signature_url` as a binary detached signature, `shasum`, `signing_keys.gpg_public_keys[]` with `key_id` and `ascii_armor`); Terraform `main` resolves the three URLs against the response's URL | the provider protocol; `internal/getproviders/registry_client.go` | R-TF-007 |
| Terraform fetches `SHA256SUMS`, its signature and the zip without registry credentials (`getFile` with the plain HTTP client; the zip through go-getter with `Netrc: true`); OpenTofu fetches the zip with its own HTTP client (`PackageHTTPURL`) without credentials unless the newer `use_registry_credentials` says so | `internal/getproviders/registry_client.go`, `internal/providercache/package_install.go` (Terraform `main`); `internal/getproviders/package_location_http_archive.go` (OpenTofu `main`) | R-EP-021, R-TF-009 |
| Signature check: Terraform tries every key the registry returned (`findSigningKey`, `ErrUnknownIssuer` moves on); HashiCorp's key makes a provider "official", a partner trust signature "partner", anything else "community"; every line of `SHA256SUMS` is recorded as a `zh:` hash in `.terraform.lock.hcl` | `internal/getproviders/package_authentication.go` (`main`) | Q-TF-8 |
| OpenTofu skips the GPG check only for registry.opentofu.org when it returns no keys (unless `OPENTOFU_ENFORCE_GPG_VALIDATION=true`); for every other host the check is enforced; its download answer may add `packages` and `use_registry_credentials` | `package_authentication.go` (OpenTofu `main`); the OpenTofu provider protocol | R-TF-007 |
| OpenPGP library: Terraform 1.6.0 and later use `github.com/ProtonMail/go-crypto`; 1.0.0 and 1.5.0 use `golang.org/x/crypto/openpgp`, which reads RSA, ElGamal, DSA, ECDH and ECDSA keys and no EdDSA (algorithm 22) | `go.mod` of the tags; `openpgp/packet/packet.go`, `public_key.go` of x/crypto v0.1.0 | Q-TF-9 |
| x/crypto v0.23.0's `openpgp` (the library of Terraform up to 1.5, unchanged since its deprecation) reads a key of `openpgp.GenerateECDSA` with `ReadArmoredKeyRing` and verifies a signature of `openpgp.DetachSignBinary` over a `SHA256SUMS` with `CheckDetachedSignature`, and refuses it over altered bytes; the same for keys on P-384 and P-521, and for RSA 3072 | one-off programs of 2026-12-25 (ECDSA) and 2026-12-10 (RSA), from the module cache, without the network | Q-TF-9, Q-TF-58, R-TF-008 |
| The `h1:` of a provider zip is `dirhash.Hash1` over the unpacked regular files: a zip with a directory entry got `h1:dg9x…` from Terraform, the hash of its three files, not the hash of its four entries | Terraform 1.15.8, `providers lock -fs-mirror` and `init` with a `filesystem_mirror`, both without a registry ([fixture](../../../internal/formats/terraform/testdata/provider/README.md)) | R-TF-006 |
| "The Terraform Registry API accepts both RSA and DSA keys, but not the default ECC type"; the release layout `terraform-provider-{NAME}_{VERSION}_{OS}_{ARCH}.zip`, `_manifest.json` with `metadata.protocol_versions` (default `["5.0"]`), `_SHA256SUMS`, `_SHA256SUMS.sig` (binary); a published version is never replaced. A remote of Quader takes DSA from 2048 bits (Q-DEB-380) | the publishing page | R-TF-006, Q-TF-9 |
| Network mirror: `:hostname/:namespace/:type/index.json` answers `{"versions":{"<v>":{}}}`, `:hostname/:namespace/:type/:version.json` answers `{"archives":{"<os>_<arch>":{"url","hashes"}}}` with optional `hashes`; enabled only in the CLI configuration's `provider_installation`; credentials of the mirror's host (with its port) go with the JSON requests and never with the archives; Terraform `main` takes `h1:` and `zh:` hashes alike (`providerreqs.PreferredHashes`) | the mirror protocol (both projects); source | R-TF-015 |
| Address grammar: provider type of letters, digits and `-`, no `--`; provider namespace may also hold `_`, not first or last (new in v0.5.0); module namespace and name `^[0-9A-Za-z](?:[0-9A-Za-z-_]{0,62}[0-9A-Za-z])?$`, not lower-cased; module system `^[0-9a-z]{1,64}$` | terraform-registry-address v0.5.0 | R-TF-003, Q-TF-2 |
| `TF_TOKEN_<host>` (Terraform 1.2.0 and later, every OpenTofu): dots as `_`, hyphens as `__`, Unicode as punycode; the variable's name has no form for a port | the CLI configuration pages; `collectCredentialsFromEnv` of both clients (`main`) | R-TF-009, Q-TF-10 |
| A provider's documentation is the folder `docs/` of its source repository: `index.md`, `guides/`, `resources/`, `data-sources/`, `ephemeral-resources/`, `list-resources/`, `actions/`, `functions/`, one Markdown file per page named without the provider's prefix, each with a YAML front matter `page_title` (required only for a guide), `subcategory` and `description`; the legacy layout `website/docs/` with `r/`, `d/` and `*.html.markdown` or `*.html.md` is still read; the callouts `->`, `~>`, `!>` open a note or a warning; a page above 500 KB is cut | [V] 2026-12-11, one `curl` of developer.hashicorp.com/terraform/registry/providers/docs | R-TF-023, Q-TF-76, Q-TF-77 |
| registry.terraform.io lists a version's pages in `GET /v1/providers/<ns>/<type>` under `docs` (id, title, path, slug, category, subcategory, language), hashicorp/aws 6.75.0 with 2,786 entries: resources 1,769, data-sources 687, list-resources 291, actions 12, ephemeral-resources 11, guides 11, functions 4, overview 1; 270 subcategories, the longest slug 65 characters, the longest title 73 | [V] 2026-12-11, one `curl` | R-TF-024, Q-TF-78 |
| registry.terraform.io's v2: `GET /v2/providers/<ns>/<type>?include=provider-versions` gives the version's numeric ID; `GET /v2/provider-docs?filter[provider-version]=<id>&filter[category]=<c>&filter[language]=hcl&page[size]=100` lists pages without their content (no paging links, `links` and `meta` null; `&page[number]=2` answers the next 100, none of the first); `GET /v2/provider-docs/<doc id>` answers one page's `content` with its front matter, `category`, `slug`, `subcategory`, `title` and `truncated` (aws's overview: 46,651 bytes) | [V] 2026-12-11, one `curl` each; paging [V] 2026-12-14, three requests | R-TF-024, Q-TF-97 |
| registry.terraform.io's terms ("Last updated: May 28, 2025"): "the use of manual or automated software, devices, or other processes to “crawl,” “scrape,” or “spider” any portion of the Services is strictly prohibited"; Content "solely for use with, or in support of, HashiCorp Terraform"; "You shall not store any significant portion of any Content in any form"; `robots.txt` disallows nothing | [V] 2026-12-14, the terms read from the page's script bundle | Q-TF-94, Q-TF-13 |
| api.opentofu.org is the documented "OpenTofu Registry Docs API" (`/openapi.yml`, 1.0.0-beta, MPL-2.0): `…/index.json`, `…/index.md`, `…/<kind>s/<name>.md` for resource, datasource, function and guide; answers carry `cache-control: public, max-age=3600` and no rate-limit header; no `robots.txt`; a version with `incompatible_license` or a blocked provider gets an index root page "451 Unavailable for Legal Reasons" (opentofu/registry-ui's scraper); the site's terms are the Linux Foundation Projects' (2017), without a clause on automated access, the documentation's content "licensed under the MPL-2.0 license from other authors"; hashicorp/null 3.2.4: MPL-2.0, compatible | [V] 2026-12-14, one `curl` each, the scraper's source read | Q-TF-95, Q-TF-96 |
| registry.opentofu.org serves no documentation API of its own; its documentation is the static `https://api.opentofu.org/registry/docs/providers/<ns>/<type>/v<version>/index.json` (aws 6.75.0: 793,405 bytes, groups `index`, `resources` 1,769, `datasources` 687, `functions` 4, `guides` 11, no ephemeral or list resources and no actions; each entry `name`, `title`, `subcategory`, `description`, `edit_link` into a fork at the tag; the version's `license` and `incompatible_license`) and one page as `…/v<version>/<kind>/<name>.md` (`text/markdown`, with its front matter) | [V] 2026-12-11, one `curl` each | R-TF-024 |
| OSV's list of ecosystems (49 entries on 2026-12-10) names no Terraform or OpenTofu ecosystem; endoflife.date has `terraform` and `opentofu` products | `curl` of `ecosystems.txt` and `/api/v1/products/<p>` | Q-TF-16, Q-TF-17 |

Not verified: HCP Terraform's form of a module's download answer (its public documents show none); the lifetime of GitLab's `token`
in its location; that a client installs a module Quader fetched from an HTTPS archive or over Git (the address it gets is the archive
route of every other module, which the e2e set installs). Not verified: that the Terraform 1.5.7 binary accepts Quader's signature (its library does, above; the e2e set proves the binary, R-TF-008);
that `terraform init` never runs the provider's
executable (the e2e set's tiny provider proves it); the name of the executable inside a provider zip that each client accepts beyond the
prefix `terraform-provider-<type>`; which client log level prints a grant-bearing URL (H-2961). Measured on 2026-12-16: api.opentofu.org did not bound one client's fetch of
a whole set (Q-TF-96).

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

Status: **Built**: the format with the class `local` and both clients (TF-3), the class `remote` (TF-6) and `virtual` (TF-8).

- Format ID `terraform`, display name "Terraform", base path `/api/terraform/<projectKey>/<repoKey>/` (INV-6), classes `local`, `remote`
  and `virtual`.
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
- **Built** (TF-8): the classes `local`, `remote` and `virtual` in the descriptor of [format.go](../../../internal/formats/terraform/format.go),
  with `terraform` among `VirtualFormatName` of the API and the virtual class of the kit (check 5 with `mergeFixture`).

### R-TF-002 · Service discovery on a bound host
Priority: **P2** · Covers: PKG-TF-005, PKG-TF-007

Status: **Built**: the dispatch of a bound path (TF-1), the format's declaration and the document (TF-3); a bound virtual repository's
document (TF-8); the service `login.v1` and the document an anonymous caller gets (FC-30).

- On a host that `host_roots` binds to a Terraform repository R ([endpoints.md](../endpoints.md) R-EP-006, R-EP-007),
  `GET /.well-known/terraform.json` answers `200`, `Content-Type: application/json`, `Cache-Control: no-cache`:

  ```json
  {"modules.v1":"/api/terraform/infra/tf-local/v1/modules/","providers.v1":"/api/terraform/infra/tf-local/v1/providers/"}
  ```

  The service URLs are paths; the client resolves them against the discovery URL, so every later request stays on the bound host.
  Where the host offers Terraform's login, the document adds the service `login.v1`
  ([Q-TF-91](#q-tf-91--loginv1-announces-the-client-terraform-cli-the-ports-10000-to-10010-and-the-two-endpoints-on-the-host-asked)):

  ```json
  "login.v1":{"client":"terraform-cli","grant_types":["authz_code"],"authz":"/api/v1/auth/code/authorize","token":"/api/v1/auth/code/token","ports":[10000,10010]}
  ```

  A bound virtual repository's document names its own address (R-TF-020).
- The request is a `read` of R and is decided like every read of R (R-AUTHZ-007, R-EP-010, exposure). An anonymous caller where R is not
  public gets the document with `login.v1` alone at the root of the bound host where it offers the login, so that `terraform login` can
  start, and the challenge of R-AUTH-002 where it does not. On an endpoint with `auth.anonymous: false` every anonymous caller gets that
  same answer
  ([Q-TF-92](#q-tf-92--an-anonymous-caller-who-may-not-read-the-repository-gets-loginv1-alone)); neither tells a stranger which repository
  the host serves. Below `/api/terraform/<project>/<key>/`, where the clients never ask for the document, that caller hears the challenge
  for every name, before the repository is looked up
  ([Q-ARCH-1602](../architecture.md#q-arch-1602--a-route-without-an-allowing-decision-answers-every-repository-name-alike-a-login-aside)).
  A hidden repository's `404` and a signed-in caller's refusal stand as for every read. Where the host offers the login, a token that is
  refused (run out, revoked, its owner disabled) gets at the root the document of an anonymous caller, so that the login can replace it
  ([Q-AUTH-13850](../identity-and-authentication.md#q-auth-13850--a-login-is-not-stopped-by-the-credential-it-replaces)).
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
- Where the endpoint offers the login, a reader's document ends with `login.v1` byte for byte as above, an anonymous caller of the private
  repository gets `{` and `login.v1` and `}`, and without the login the same caller gets `401`
  (`TestR_TF_002_TheDiscoveryDocumentAnnouncesTheLogin`, unit); the dispatcher lets a refusal for want of a credential reach a route that
  answers anonymous callers on a bound host and answers a hidden repository's `404` itself
  (`TestR_TF_002_TheDiscoveryRouteAnswersAnAnonymousCaller`, unit); below a repository's path a private, a disabled and a missing name and
  one of another format get one `401` (`TestR_ARCH_008_AnAnonymousAnswerIsGivenOnABoundHostOnly`, unit); the default endpoint announces the
  login, to an anonymous caller on its bound host alone, and the packages-only endpoint `tf` does not
  (`TestR_TF_004_AModuleIsPublishedAndReadByPath` of `terraformlocal`).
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
- **Built** (FC-30): `discovery` of [handlers.go](../../../internal/formats/terraform/handlers.go) adds `login.v1` from
  `CommandLineLogins.CodeLogin` of the host and answers a refusal for want of a credential with `login.v1` alone; the route is declared
  `AnswersAnonymous` ([ADR-550](../../decisions.md#adr-550--the-format-contract-gains-a-route-an-anonymous-caller-may-reach-and-the-hosts-authorization-code-login)).
  `TestTerraformLogin` of the e2e set logs both clients in through the bound host of a private repository.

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

Status: **Built** (TF-3; the upload through a virtual repository TF-8).

`PUT <repo URL>upload/modules/<ns>/<name>/<system>/<version>` with the archive as the body. The type comes from the first bytes: a zip
archive (`PK\x03\x04`) or a gzip-compressed tar archive (`\x1f\x8b`); `Content-Type` is not read.

- Action `deploy` on the archive's stored path, decided once, before the body is kept: the address, the version and the first four bytes
  name that path, and a body of neither type is refused there too
  ([Q-TF-160](#q-tf-160--a-publish-is-decided-before-its-body-is-kept)). `201` with `{"namespace","name","system","version","sha256","archive":"zip|tar.gz"}`, the
  namespace and the name as the request spells them. A name or a version outside R-TF-003 is `422` `terraform_invalid_name` or
  `terraform_invalid_version`.
- The archive is untrusted input (`untrusted.NewZip`, `untrusted.NewTarGz`, the read budget of R-ARCH-027): regular files and
  directories only (no symbolic or hard link, no device), no absolute name, no `..`, no name that leaves the archive; entries, expanded
  size, entry size and ratio within the format's `untrusted.Limits`, the ratio of 100:1 held for each file of a zip and for a tar.gz as a
  whole, beyond 64 MiB ([Q-ARCH-219290](../architecture.md#q-arch-219290--an-archive-is-held-to-one-ratio-as-a-whole-whatever-is-done-with-what-it-unpacks-to)). A symbolic link is refused with what to do about it: `The archive is
  refused: "modules/net/variables.tf" is a symbolic link. Terraform and OpenTofu create no link when they unpack an archive. Pack the
  files the links name (tar -h; zip without -y).`
  ([Q-TF-122](#q-tf-122--an-archive-stored-as-served-may-hold-contained-links-an-upload-holds-none)). At least one
  `*.tf`, `*.tf.json`, `*.tofu` or `*.tofu.json` lies at the archive's root. A refusal is `422`
  `terraform_invalid_archive` with the rule that failed (`413` for a bound crossed); nothing is stored.
- Stored: the archive byte for byte as one item (`modules/<ns>/<name>/<system>/<version>/archive.<type>`), its SHA-256 and the version
  row with the README at the archive's root, the inputs, outputs and `required_version` its `.tf` files declare and the views of its
  submodules and examples, read in the same pass (R-TF-022,
  [Q-TF-90](#q-tf-90--the-hcl-read-is-bounded-reads-the-roots-tf-files-and-evaluates-nothing)).
- An upload to a virtual repository goes to its deploy target (R-AUTHZ-009, R-TF-020).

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

Status: **Built** (TF-4, the e2e set's provider cases TF-5, the upload through a virtual repository TF-8).

`PUT <repo URL>upload/providers/<ns>/<type>/<version>`, `multipart/form-data`, one part per file, the part's file name naming the file
([Q-TF-7](#q-tf-7--a-provider-version-is-published-in-one-request)):

| File | Required | Use |
|---|---|---|
| `terraform-provider-<type>_<version>_<os>_<arch>.zip` | one or more | a platform |
| `terraform-provider-<type>_<version>_manifest.json` | no | `metadata.protocol_versions`; without the file, `["5.0"]` |
| `terraform-provider-<type>_<version>_SHA256SUMS` | no | compared with Quader's digests, then kept |
| `terraform-provider-<type>_<version>_SHA256SUMS.sig` | no, and only with the file above | the publisher's signature, kept (R-TF-008) |
| `terraform-provider-<type>_<version>_docs.tar.gz` | no | the provider's documentation (R-TF-023), kept below `publisher/` |

- `<version>` in the file names is the path's version without a leading `v`; another file name answers `422`.
- Each zip is untrusted input (`untrusted.NewZip`): a regular file at its root whose name starts with `terraform-provider-<type>` (the
  executable Terraform looks for), no link, no absolute name, no `..`, no file below a file; at most 10,000 entries
  ([Q-TF-2420](#q-tf-2420--a-providers-zip-may-hold-10000-entries)) and 2 GiB unpacked, each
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
- Action `deploy` on every stored path, each decided once and before its bytes are kept: on Quader's `SHA256SUMS` and signature before
  the body is read, on a zip and on the documentation when the part arrives, on the publisher's manifest, `SHA256SUMS` and signature
  (each at most 64 KiB and held in memory) after the last part
  ([Q-TF-160](#q-tf-160--a-publish-is-decided-before-its-body-is-kept)). `201` with
  `{"namespace","type","version","protocols":[…],"platforms":[{"os","arch","filename","zh":"zh:<hex>","h1":"h1:…"}],"keyId"}`, the
  platforms sorted by file name and `keyId` the 64-bit ID of the key that signed. The same zips again answer `200` with the stored
  version's answer, with the same documentation archive or again without one (Q-TF-80); a version without a primary key (a repository that was not created through the creation hook) is `409` `conflict`.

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
  `terraform_checksums_mismatch`); e2e: `TestTerraformProviders` (TF-5, see R-TF-007), whose release directory the publish snippet
  uploads unchanged.
- **Built** (TF-PDOC, the documentation's part): see R-TF-023.

### R-TF-007 · Provider registry protocol
Priority: **P2** · Covers: PKG-TF-007

Status: **Built** (TF-4, the e2e set TF-5).

| Route (below `<repo URL>`) | Answer |
|---|---|
| `GET v1/providers/<ns>/<type>/versions` | `{"versions":[{"version":"0.3.0","protocols":["6.0"],"platforms":[{"os":"linux","arch":"amd64"},{"os":"darwin","arch":"arm64"}]}]}` |
| `GET v1/providers/<ns>/<type>/<version>/download/<os>/<arch>` | the JSON below; the `404` problem for a platform the version lacks |
| `GET`, `HEAD v1/providers/<ns>/<type>/<version>/terraform-provider-<type>_<version>_<os>_<arch>.zip` | the stored zip |
| `GET v1/providers/<ns>/<type>/<version>/terraform-provider-<type>_<version>_SHA256SUMS` | one line `<hex>  <file>` per zip, sorted by file name, LF; computed from the stored digests |
| `GET v1/providers/<ns>/<type>/<version>/terraform-provider-<type>_<version>_SHA256SUMS.sig` | the stored binary detached signature of exactly those bytes |
| `GET v1/providers/<ns>/<type>/<version>/terraform-provider-<type>_<version>_SHA256SUMS.<KEY ID>.sig` | the signature of the same bytes by a key that signed after the publish (R-TF-021, [Q-TF-55](#q-tf-55--a-signature-of-a-later-key-is-a-row-of-its-own-served-under-a-name-with-the-key-id)); `404` for a key ID that signed nothing |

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
- `signing_keys.gpg_public_keys` holds exactly the key that made the signature `shasums_signature_url` names: the primary key when it has
  signed the version after its publish (R-TF-021), else the key of the publish; `key_id` its 64-bit key ID in upper-case hex,
  `ascii_armor` its armored public key. No `trust_signature`, no `packages`, no `use_registry_credentials` ([Deferred](#deferred)).
- A platform's zip is the route `terraform.provider.zip`, which declares that its clients check a digest (R-STOR-071): both compare it
  with `shasum` and with its line of the signed `SHA256SUMS`. With the delivery by signed links on (R-STOR-070) a zip may therefore come
  from a link of the object store. `SHA256SUMS` and its signatures are the route `terraform.provider.file`, which declares nothing
  ([Q-TF-86](#q-tf-86--a-providers-zip-is-a-route-of-its-own-the-one-that-declares-a-client-digest)).

Acceptance criteria:

- The documents of a two-platform version, `SHA256SUMS` byte for byte, the `404` of a missing platform (unit).
- The signature served verifies over the served `SHA256SUMS` with the key of the download answer (unit, R-TF-008).
- Terraform 1.5.7, the newest Terraform and the newest OpenTofu install the provider, name the repository's key ID as its signer, and
  write `zh:` hashes of both platforms and the `h1:` of their own into `.terraform.lock.hcl` (e2e `terraform`). A client names the key
  only for a signature it verified with the key of the download answer; a `SHA256SUMS.sig` altered in the bucket never reaches a client,
  because Quader's download check cuts it off (R-STOR-013), so the set has no case of it
  ([Q-TF-38](#q-tf-38--the-e2e-set-proves-the-clients-verification-by-the-key-they-name-not-by-an-altered-signature)).
- Only a zip reaches the declaring route (unit). With the switch on, each of the three clients installs a zip through a link, and refuses
  it once its object was altered in the bucket (e2e `terraform`).

- **Built** (TF-4): [provider_handlers.go](../../../internal/formats/terraform/provider_handlers.go) and
  [provider_docs.go](../../../internal/formats/terraform/provider_docs.go). Both documents read the generic version's attributes
  (`kind`, `protocols`, `platforms` with each zip's file, SHA-256 and `h1:`, `signedBy`), so they read no row of the format but the
  public key; the three files are stored downloads, the zip on the route `terraform.provider.zip` and `SHA256SUMS` with its signatures on
  `terraform.provider.file`, both declaring `DownloadGrant`; a path below `publisher/` matches no route. The discovery document names
  `providers.v1` beside `modules.v1`. Unit: `TestR_TF_007_TheVersionsOfAProvider`, `TestR_TF_007_TheDownloadAnswerOfAPlatform`,
  `TestR_TF_007_SHA256SUMSIsRenderedFromQuadersDigests`, `TestR_TF_007_TheProviderDocumentsAndTheSignature`; integration: `TestR_TF_006_AProviderIsPublishedSignedAndFetchedThroughItsGrants`
  of `terraformlocal` fetches the three URLs of the answer without a credential, for a PAT and for a CI token of the exchange, `401`
  without the grant, and verifies the served signature over the served `SHA256SUMS` with the key the answer names. e2e (TF-5):
  `TestTerraformProviders` of [terraform_providers_test.go](../../../test/e2e/terraform_providers_test.go): the publish snippet uploads
  `acme/inventory` 0.3.0 with a zip for `linux_amd64` and one for `linux_arm64` (a shell script of about 60 bytes each, which `init`
  unpacks and never runs) and the manifest; each client installs it with the snippets of its setup, names the key ID of the publish's
  answer and of `listTerraformSigningKeys`, unpacks the zip of its own platform, and its lock file holds both `zh:` and that zip's `h1:`.
- **Built** (FC-26, the client digest): the declaration on `terraform.provider.zip` in [format.go](../../../internal/formats/terraform/format.go)
  (`matchProviderFile`), held by kit check 20 over the content case of a zip; unit `TestR_STOR_071_OnlyAProviderZipReachesTheDeclaringRoute`;
  e2e `TestTerraform_R_STOR_071_ClientsCheckALink` of [terraform_links_test.go](../../../test/e2e/terraform_links_test.go): with the
  switch on, a fresh version's zips are installed through links by the three clients, then overwritten in the bucket (`driver overwrite`
  flips the time of the zip's first local header, so the zip still unpacks), and each client must refuse them on the checksum, every
  attempt counted as an issued link. Not run on the kind cluster when it landed: the leg `terraform` of CI runs it.

### R-TF-008 · The signing key of a repository
Priority: **P2** · Covers: PKG-TF-010

Status: **Built** (TF-4, the signing-key panel TF-5, the import and the rotation TF-9, R-TF-021).

- Every local Terraform repository has a signing key, generated in the transaction that creates the repository (the data port's
  creation hook, R-REPO-009): OpenPGP version 4, ECDSA on P-256, a signing-capable primary key without expiry, user ID
  `Quader <projectKey>/<repoKey>` ([Q-TF-9](#q-tf-9--a-generated-key-is-ecdsa-on-p-256)).
- The management API names a key's `algorithm` (`ecdsa` or `rsa`) and its `bits` (the size of the curve or of the modulus); the audit
  event says `ecdsa-p256`, `ecdsa-p384`, `ecdsa-p521` or `rsa<bits>`.
- Stored in `tf_signing_keys`: the private key sealed with the stored-secret key (R-ARCH-021), the armored public key, fingerprint,
  creation time, its origin (`generated` or `imported`) and its state: `primary`, `next` or `retired` (R-TF-021). Every replica holds the key ring, so the publish signs on the replica
  that takes it.
- The publish (R-TF-006) signs the rendered `SHA256SUMS` with the primary key (`openpgp.DetachSignBinary`: unarmored, SHA-512) and stores the
  signature and the signing key's fingerprint with the version
  ([Q-TF-8](#q-tf-8--quader-signs-sha256sums-with-the-repositorys-key-the-publishers-signature-is-kept-not-served)).
- An uploaded publisher signature is never served at the protocol's URL. It is kept with the uploaded `SHA256SUMS` as a signature of the
  role `publisher` ([signatures.md](../signatures.md) R-SIG-002, Q-SIG-440) and shown with the version.
- The public key: `GET <repo URL>signing-key.asc` (`read`), and the repository's signing-key panel (each key by its creation, its fingerprint behind the key's button).
- An existing key is imported as the next key of a rotation, never as the first key (R-TF-021,
  [Q-TF-58](#q-tf-58--an-imported-key-is-an-ecdsa-key-or-an-rsa-key-of-3072-bits-or-more-that-quader-has-never-held)). A remote and a virtual
  repository hold no key (R-TF-016, R-TF-020).
- The key row and the signature rows are in the same backup class as the repository's metadata, so a restore serves signatures that
  verify with the keys it restores.

Acceptance criteria:

- A generated key is ECDSA on P-256, version 4, signing-capable; its sealed form opens only with the key ring (unit, `internal/openpgp`,
  `internal/formatdata/terraform`).
- A signature over a fixture `SHA256SUMS` verifies with `openpgp.VerifyDetached` (ProtonMail go-crypto, the library of Terraform 1.6
  and later and of OpenTofu) (unit, milliseconds; the key is a test fixture, not generated per run). x/crypto's `openpgp`, the library of
  Terraform up to 1.5, is no longer in the x/crypto release the repository pins (v0.59.0): it was checked once (above), and Terraform
  1.5.7 in the e2e set is its standing check.
- Creating a repository writes one sealed key; the publisher's signature is kept and not served (integration area `terraformlocal`).

- **Built** (TF-4): the table `tf_signing_keys` (migration `00230_terraform_providers.sql`); the creation hook bound in
  [wire_formats.go](../../../internal/app/wire_formats.go) calls `CreateFirstKey` of
  [internal/formatdata/terraform/keys.go](../../../internal/formatdata/terraform/keys.go) for a local repository only, which generates
  the key with `openpgp.GenerateECDSA`, dated an hour before the database's clock so that a replica whose clock lags may sign at once,
  seals the private key with the key ring bound to the row's ID (`secrets.Register("tf_signing_keys", "id", "private_key")`, resealed by
  `ResealSigningKeys` in the key ring's rotation) and records `terraform.signing_key.created`. `Sign` opens the primary key on the
  replica that takes the publish. `GET <repo URL>signing-key.asc` (`terraform.signing_key.get`) answers the armored public keys of the
  states `primary` and `next`, `application/pgp-keys`, `404` while there is none. The management API reads the keys:
  `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/terraform/signing-keys` (`listTerraformSigningKeys`, `read` on the
  repository; `422` `not_applicable` for any but a local Terraform repository), for TF-5's panel. The publisher's `SHA256SUMS` and its
  signature are stored below `publisher/` and declared to the signature layer (`signatures.go`, Q-SIG-440). Unit:
  `TestR_TF_008_AGeneratedKeyIsAVersion4ECDSASigningKeyWithoutExpiry`, `TestR_TF_008_AGeneratedKeyIsECDSAOnP256`,
  `TestR_TF_008_ABinarySignatureOverSHA256SUMSVerifiesWithTheRepositoryKey`, `TestR_TF_008_ASealedKeyOpensOnlyWithTheRingAndItsRow`,
  `TestR_TF_008_TheServedSignatureVerifiesWithTheKeyOfTheDownloadAnswer`; integration:
  `TestR_TF_006_AProviderIsPublishedSignedAndFetchedThroughItsGrants` of `terraformlocal` (the sealed row, its event, the management read
  on a replica of role `api`, the publisher's signature stored and `404` through the protocol, `signing-key.asc`).
- **Built** (TF-5, the panel): [terraform-signing-keys.ts](../../../web/src/app/features/repositories/terraform-signing-keys.ts) in the
  Details tab of a local Terraform repository's page reads `listTerraformSigningKeys` through
  [terraform-api.ts](../../../web/src/app/api/terraform-api.ts) and names each key by its creation time and shows its state and the
  algorithm with its bits; its fingerprint and key ID stand behind the button of its row, each to copy
  ([Q-UI-2173](../api-and-ui.md#q-ui-2173--a-detail-places-own-list-heading-and-link-name-things-a-hash-there-is-a-finding)), and the armored public key is offered to copy (the public key behind a
  disclosure below the table, at its full width, [Q-UI-2062](../api-and-ui.md#q-ui-2062--a-block-a-reader-copies-whole-wraps-its-lines-where-it-would-scroll-sideways-and-a-key-panels-armored-keys-stand-below-its-table)); [terraform-signing-keys.spec.ts](../../../web/src/app/features/repositories/terraform-signing-keys.spec.ts) (unit).

### R-TF-009 · Client authentication
Priority: **P2** · Covers: PKG-TF-017

Status: **Built**: the grant on the URL of `X-Terraform-Get` (TF-3 over R-EP-021, see R-TF-005) and on the three URLs of a provider's
download answer, which a CI token of the exchange reads through as a PAT does (TF-4, see R-TF-007); the snippets with `TF_TOKEN_<host>`,
the CI snippet and the CI token's case (TF-5).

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
- `terraform login <host>` and `tofu login <host>` read `login.v1` (R-TF-002), open the approval page in the browser and store the token
  they receive in `credentials.tfrc.json` of the user's home: a PAT that reads every Terraform repository its owner reads, for
  `auth.cli_login.token_ttl` (identity-and-authentication.md R-AUTH-036, "Terraform's login";
  [Q-AUTH-688](../identity-and-authentication.md#q-auth-688--a-terraform-logins-token-is-a-pat-that-reads-every-terraform-repository-of-the-person)).
  The person sees and revokes it with their tokens as "Terraform login on <time>". Once it has run out, the same command replaces it.
  Until then `init` finds at a repository that is not public the document of a caller without a token, `login.v1` alone, and at a public
  one the services, whose first route answers the `401`
  ([Q-AUTH-13850](../identity-and-authentication.md#q-auth-13850--a-login-is-not-stopped-by-the-credential-it-replaces)).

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
  and `TestTerraformProviders` (e2e `terraform`).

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
  `terraform_version_deleted`; `conflict` for a publish to a repository without a primary key, or one whose signing keys changed while it
  signed (Q-TF-56); for the rotation `terraform_key_state`, `terraform_no_next_key`, `terraform_resign_incomplete` and
  `terraform_key_in_use`), `413`, `422` with the rule (`terraform_invalid_name`, `terraform_invalid_version`,
  `terraform_invalid_archive`, `terraform_checksums_mismatch`, `terraform_key_unsupported` for an import), `503`. The clients show the status; Terraform's registry client prints the status line
  and nothing of the body for the version lists (read in `internal/registry/client.go`). There is no error shape of the format's own for
  the Bastion (`catalog.ErrorShapes`).
- Audit events ([operations-and-observability.md](../operations-and-observability.md) R-OPS-014): `package.published` for a module or a
  provider version, with `package`, `version`, `files` (path, SHA-256, size of each stored file) and `format: terraform`, in the
  publish's transaction; `terraform.signing_key.created` (category repository, transactional, webhook) with `fingerprint`, `state`,
  `algorithm` (`rsa<bits>`) and `origin`, in the creating transaction (R-TF-008, R-TF-021); `terraform.signing_key.promoted` with
  `newFingerprint` and `oldFingerprint` and `terraform.signing_key.retired` with `fingerprint`, in the transaction of the change
  (R-TF-021); the delete's events are the shared ones of R-STOR-018. None is
  journaled.

Acceptance criteria:

- The kit's check 13 holds every protocol route to the action of this table and to its refusal (unit, the kit).

- **Built** (TF-3, TF-4): the codes in [errors.go](../../../internal/formats/terraform/errors.go) over the catalog of
  [internal/errs/codes.go](../../../internal/errs/codes.go); the kit's `Rejects` and `GateCases` hold the module and the provider routes.

### R-TF-011 · Delete, restore and reindex
Priority: **P2** · Covers: PKG-TF-015

Status: **Built**: delete, restore and reindex of a module (TF-3); delete and restore of a provider version (TF-4); the reindex of a
provider version (TF-9); copy and move to another local repository (M8-11).

- A deleted module or provider version goes to the trash with its items; its row leaves a tombstone (R-TF-003); the version lists stop
  naming it at the commit.
- A restore from the trash brings the version back with its stored signature, and a provider version gets the signature of each key that
  signs now in the restore's transaction; one its live files do not prove queues the reindex, which adds them (R-TF-021).
- The reindex (R-REPO-016) rebuilds the version rows from the stored items: digests, `h1:` hashes, platforms and protocols, and a
  module's README, read from its stored archive (R-TF-022, [Q-TF-72](#q-tf-72--a-version-stored-before-gets-its-readme-from-the-reindex)). A provider
  version is rebuilt only when its files prove it: its stored `SHA256SUMS` is what the zips' digests render, and its signature verifies
  under one of the repository's keys; anything else is counted as skipped and left as it is
  ([Q-TF-57](#q-tf-57--the-reindex-rebuilds-a-provider-version-only-from-files-that-prove-it)). The settings of a local repository offer it to a holder of
  `manage` as **Rebuild all indexes** in the section **Indexes** ([api-and-ui.md](../api-and-ui.md) R-UI-291, Q-UI-2407).
- **A copy is a publish of the same files.** A module or provider version copied or moved into another local repository
  ([storage.md](../storage.md) R-STOR-019, R-STOR-119) keeps its address and number, since its files' names carry both
  (`rename_not_supported`). The platform links its files to the same blobs and reads no byte; the target stores the version from the
  source's rows, its README and documentation set included, and decides it as a publish:

  | Target holds | Outcome, whatever `overwrite` says |
  |---|---|
  | the version with the same files | `unchanged` |
  | the version with other files | `terraform_version_exists` |
  | a tombstone of the number | `terraform_version_deleted` |
  | the name, owned by another | `package_owned_by_other_owner` (R-AUTHZ-018) |
  | nothing of the name, or only copies of fetched versions | the first own version; auto-claimed for the caller; a version a remote fetched claims nothing (R-REPO-023) |

  A provider version's `SHA256SUMS` is signed in the target with the target's keys: the copy leaves the publish's `…_SHA256SUMS.sig` out,
  renders `SHA256SUMS` from the copied zips' digests, checks it against the copied `SHA256SUMS` and stores each signature as a row
  ([Q-TF-84](#q-tf-84--a-copied-provider-version-is-signed-with-the-targets-keys-every-signature-a-row)). Only a local repository's
  provider version is copied: a remote holds the upstream's files in the mirror's layout (`copy_not_supported`). `package.published`
  names the source (`copiedFrom`). A move removes the version from its source through the removal hooks and so writes its tombstone there:
  a move back is refused with `terraform_version_deleted`, and the source keeps the publish's signature file, a file of no version
  ([Q-TF-85](#q-tf-85--a-move-leaves-a-tombstone-and-the-publishs-signature-file-in-the-source)).

Acceptance criteria:

- Delete, restore and reindex of a module and of a provider version, each a request and a read of the documents (integration area
  `terraformlocal`, one test).
- A provider version copied into another local repository is served there under the target's key, and its signature verifies with it
  (integration area `terraformlocal`).

- **Built** (TF-3, modules): the storage hooks of [hooks.go](../../../internal/formats/terraform/hooks.go) write the tombstone at the
  trash or the delete, delete the rows at the delete and clear the tombstone at a restore; the job `terraform-reindex`
  ([reindex.go](../../../internal/formatdata/terraform/reindex.go), queue `index`, key `index:<repository id>`) writes the rows of every
  stored archive from its path and its item, leaves a tombstoned number alone and raises the revision only of a module whose rows it
  changed. Since TF-DOC it also reads each archive's README through ranged reads of the blob (R-TF-022), before the step's transaction (R-ARCH-019); an archive whose README cannot
  be read is written without one, a blob that cannot be read fails the step, which the job retries. Delete and reindex are tested in `terraformlocal`; the restore at the unit tier (the kit's change cases), because the trash
  can's restore has no operation of the API yet. `tf_versions`, `tf_files` and `tf_tombstones` are `data` of a backup
  ([backup-and-restore.md](../backup-and-restore.md) R-BAK-004): a restore brings the tombstones back, which no reindex could, and the
  purge of a retired repository of `upstream` deletes them with its content (R-REPO-067).
- **Built** (TF-4, providers): the same hooks group a provider version's files (the zips, Quader's two files and the publisher's files)
  by package and version, so a delete of the version's folder or of one zip trashes the whole version and tombstones its number with the
  kind `provider`; a restore brings the version back with its stored signature and signs it with the keys that sign now (R-TF-021). Tested at the
  unit tier (the kit's change cases and `TestR_TF_006_AProviderVersionIsPublishedInOneRequest`), not in `terraformlocal`.
- **Built** (TF-9, the provider reindex): after the modules, `terraform-reindex` walks the live items below `providers/` in path order,
  500 to a step, one version folder at a time ([reindex_providers.go](../../../internal/formatdata/terraform/reindex_providers.go)); the
  last folder of a full batch waits for the next step, so a step always sees a whole version. A folder is written when it proves the
  version: the zips with their digests and `h1:` hashes, Quader's `SHA256SUMS` equal to what the digests render, its `.sig` verified
  under any key of the repository, a retired one included (that key becomes `signed_by`), the protocols from the publisher's manifest
  or `["5.0"]` without one. A tombstoned number, a folder that proves nothing and a path that is no version's are skipped; no stored
  file is rewritten. A proven version that lacks the signature of a key that signs now (the primary key after a promotion, the next
  key during a rotation) gets it in `tf_signatures`, as `terraform-resign` would give it. The result counts `providersRead`,
  `providersWritten` and `providersSkipped`. Unit: `TestR_TF_011_TheReindexGroupsAProviderVersionsFiles`; integration:
  `TestR_TF_021_TheSigningKeyRotatesAndTheReindexRebuildsAProvider` of `terraformlocal` (the rows of a version deleted in the
  database and rebuilt, the download answer and its signature read again).
- **Built** (TF-PDOC, the documentation): a provider version's documentation set goes with its row (R-TF-023): the trash keeps it for the
  restore, the delete removes it (`ON DELETE CASCADE` from `tf_versions`), and the reindex writes a set that is missing from the stored
  archive `publisher/…_docs.tar.gz` (`providersWritten` counts it). Unit: `TestR_TF_023_TheTrashKeepsTheDocumentation`; integration:
  `TestR_TF_023_AProviderVersionShowsItsDocumentation` of `terraformlocal` (the reindex and the delete).
- **Built** (M8-11, the copy): `VersionClosure` and `OnItemsCopied` of [copy.go](../../../internal/formats/terraform/copy.go) (the
  closure from the version's file rows without the publish's signature; the decisions of the table; the rendered and checked
  `SHA256SUMS` signed through `Store.Sign`); `CopyVersion` of [formatdata/terraform/copy.go](../../../internal/formatdata/terraform/copy.go)
  copies `tf_versions`, `tf_files`, `tf_doc_sets` and `tf_doc_pages` by SQL onto the linked items. The reindex proves a copied version,
  which has no signature file, by the stored signature of the key its row names. Unit: kit check 31 (a provider version with its
  publisher's files and documentation), `TestR_TF_011_TheClosureOfACopiedVersion`; integration:
  `TestR_TF_011_ACopiedProviderVersionIsSignedWithTheTargetsKey` of `terraformlocal` (the target's key in the answer and the signature,
  the same copy again, the move onto the copy and the refused move back).

### R-TF-012 · Setup instructions and the guide
Priority: **P2** · Covers: PKG-TF-017

Status: **Built**: steps 1 to 4 and the CI snippet (TF-5); step 5 (TF-6).

The setup of a Terraform repository, for the clients `terraform` and `tofu`, in the order a user needs it:

1. The token: `export TF_TOKEN_<host>=…` (shell), `$env:TF_TOKEN_<host> = …` (PowerShell), `set TF_TOKEN_<host>=…` (cmd); or
   `terraform login <host>` (`tofu login <host>`) behind a fold of its own
   ([Q-TF-93](#q-tf-93--the-setup-offers-the-clients-login-of-the-host-as-a-fold-beside-the-variable)), shown where the endpoint of the
   host offers the login (R-AUTH-036,
   [Q-TF-35560](#q-tf-35560--the-setup-and-the-guide-name-the-clients-login-where-the-hosts-endpoint-offers-it)); or the
   `credentials "<host>"` block of `~/.terraformrc` or `%APPDATA%\terraform.rc` (Terraform), `~/.tofurc` or `%APPDATA%\tofu.rc`
   (OpenTofu).
2. A module: `module "network" { source = "<host>/acme/network/aws" version = "~> 1.2" }`.
3. A provider: `required_providers { inventory = { source = "<host>/acme/inventory", version = "0.3.0" } }`.
4. Publish: the `curl` lines of a module and of a provider version.
5. A remote: the `provider_installation` block with `network_mirror { url = "<repo URL>mirror/v1/" }` and the credentials block of the
   mirror's host ([Q-TF-45](#q-tf-45--a-remotes-setup-writes-the-mirror-block-and-the-templates-name-their-classes)).

- The snippets need the bound host: the setup data gains the host the repository is bound to on the endpoint the page is read on, and a
  template function makes the variable name from it. A repository bound on no host shows the sentence that an operator binds a host in
  `endpoints.<name>.hostRoots` in place of the install step, and step 4; the guide of a class, which names no repository, says there
  that a module address starts with the host the repository's setup page names.
- The CI snippet of R-CI-027 gains `format=terraform`: the export line after the exchange and `terraform init -input=false`.
- A local repository's snippets leave a configuration's other modules and providers at their own registries; the guide names the
  project's virtual repository as the one address for everything else
  ([Q-UI-2194](../api-and-ui.md#q-ui-2194--a-local-guide-names-the-projects-virtual-repository-for-everything-else)).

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
- **Built** (FC-30): `<client>.configure.login` renders `terraform login <host>` or `tofu login <host>` for a bound host whose
  repository needs a credential and whose endpoint offers the login (`SetupData.CodeLogin`), shown behind the fold "With terraform login"
  ("With tofu login") after the variable's forms; the guide names the login by the same condition (`loginTemplate` of
  [setup.go](../../../internal/formats/terraform/setup.go); `TestR_TF_012_TheSetupOfATerraformRepository`,
  `TestR_TF_012_TheGuideNamesTheLoginWhereTheHostOffersIt`; the endpoint asked:
  `TestR_EP_005_TheClientSetupNamesAHostThatServesPackages`).
- **Built** (TF-5, step 3 and the provider's publish): `<client>.install.provider` writes the provider's requirement into
  `versions.tf`, its local name the last segment of its address through the core's placeholder `<package-leaf>`
  ([Q-TF-36](#q-tf-36--a-providers-local-name-is-the-last-segment-of-its-address-written-by-a-placeholder-of-the-core)), and
  `<client>.publish.provider` uploads every file of a release directory (`dist`, as goreleaser builds one) in one multipart request, the
  publisher's `SHA256SUMS` and signature where the directory has them. A version's page asks for the install of its kind: a provider
  version gets `<client>.install.required-providers` (or `<client>.install.provider-unbound` without a host), templates of the kind
  `provider`, and a module version the module call. The guide's section of the token is one per client, so that its heading names the
  client the reader chose ("Give OpenTofu a token"). `TestR_TF_012_TheSetupOfATerraformRepository` (unit, the API's rendering with the
  version pages of both kinds), `TestR_TF_012_TheTokensHeadingNamesTheChosenClient` (unit).
- **Built** (TF-6, step 5): the templates name their classes (`SetupTemplate.Classes`, ADR-351), so a remote's setup shows
  `<client>.configure.mirror` (the `provider_installation` block and the credentials block of the mirror's host and port, written by the
  template function `hostport`), `<client>.install.mirror-provider` (the requirement under the origin address; of the kind `provider`
  on a version's page, `<client>.install.mirror-required-providers`) and `<client>.install.mirror-init`, and none of the local class's
  token, module and publish snippets. The guide has sections of its own for a remote (`terraform.remote.*`: the mirror, its token, the
  install through it and the answers of the mirror), and the local class's sections name the class local.
  `TestR_TF_012_TheSetupOfATerraformRepository` (unit, a remote's case), the kit's guide check for both classes and
  `TestTerraformMirror` (e2e `terraform`, which runs them unchanged).
- **Built** (TF-PDOC): `<client>.publish.provider` takes `dist/*_docs.tar.gz` too where the directory has it; the guide's publish section
  says in one line how the archive is made (`tar -czf … docs` after `tfplugindocs generate`) and what refuses it.

### R-TF-013 · Screens
Priority: **P2** · Covers: PKG-TF-001

Status: **Built** for the local class (TF-5); a remote's upstream step with TF-6.

- Creation: "New Terraform repository", the plain path of every format (key, description, visibility, members); a local repository asks
  nothing else. A remote asks for its upstream with the presets of R-TF-018 and the connection test, from TF-6.
- The repository page names the bound host, or says that none is bound; the signing-key panel names each key by its creation time, shows its
  state and algorithm, keeps its fingerprint and key ID behind the key's button and offers the public key. Whoever manages the repository finds the rotation of R-TF-021 below the keys, in the folded section
  **Key rotation**; the plain user's panel has no part of it.
- The package list shows modules and providers with their kind; the version page of a module shows its archive, size and SHA-256 and,
  when the module has one, its README in the tab **README** and its submodules and examples in the tabs **Submodules** and
  **Examples** (R-TF-022), which the package page shows for the latest version; of a
  provider its protocols, a table of its platforms (platform and file, the `zh:` and `h1:` hashes behind the file's button), Quader's signature with its key ID, and the publisher's signature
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
- **Built** (TF-5, the providers and the host): the repository's read names `boundHost`, the host the endpoint of the read binds to it
  ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-010,
  [Q-REPO-533](../repositories-and-proxy.md#q-repo-533--the-read-of-a-repository-names-the-host-its-endpoint-binds-to-it-computed-per-request)),
  which the header of a Terraform repository's page shows beside its format and class, or "No host bound"
  ([repository-content.ts](../../../web/src/app/features/repositories/content/repository-content.ts)); the client setup shows that host
  as the repository's address ([client-setup.ts](../../../web/src/app/features/setup/client-setup.ts)); the signing-key panel (R-TF-008);
  a provider version's page names its plugin protocols and the key ID of Quader's signature among its facts and lists its platforms with
  their file, its `zh:` and `h1:` behind the file's button ([terraform-platforms.ts](../../../web/src/app/views/packages/terraform-platforms.ts), the details of
  [view.go](../../../internal/formats/terraform/view.go)), and the publisher's signature with its verdict is the signatures tab's
  ([signatures.md](../signatures.md) R-SIG-035). Unit: `TestR_TF_013_TheDetailsOfAVersion`, the cases `R-TF-013` of
  repository-content.spec.ts, client-setup.spec.ts, terraform-signing-keys.spec.ts, version-metadata.spec.ts and package-version.spec.ts
  (the provider's details tab: its headings, facts, platforms and the whole hash each copy button copies); integration:
  `TestR_TF_013_TheReadOfARepositoryNamesTheHostItsEndpointBinds` of `endpoints` (a replica of the role `api`: the full document and the
  consumer view on the endpoint that binds the host, nothing on one that binds none, the tag of each read its own), and the version's
  details read on a replica of the role `api` in `TestR_TF_006_AProviderIsPublishedSignedAndFetchedThroughItsGrants` of `terraformlocal`
  (the protocols, the key ID and each platform's hashes as the publish answered them, from the rows of `TerraformViewRows`). Renders:
  `repository-terraform-details` (no host bound, the key panel; then a bound host), `package-version-terraform-provider` (a provider of
  two platforms, `publishProvider` of the seed) and `setup-terraform-bound` with the provider's snippets and OpenTofu's guide opened; the
  budget names 9 pairs.
- **Built** (TF-9, the rotation): the panel takes `canManage` from the page (the repository's `manage`) and shows the section **Key
  rotation** folded ([terraform-signing-keys.ts](../../../web/src/app/features/repositories/terraform-signing-keys.ts)): without a next
  key it explains the rotation and offers to generate one or to import an armored secret key with its passphrase; with one it says since
  when both keys sign, how many versions the next key has not signed, and offers the job, the promotion (held while versions are left,
  asked in a confirmation that names the key by its creation date and says what a client sees) and the removal (asked as well). Only the button of the
  change that runs shows the spinner. Render `repository-terraform-keys` (the administrator: folded, opened, the import form, a next key
  with three versions left, one with none, the promotion's confirmation; the next key put into the real answer in the browser); it is not
  in the budget, so it renders when the format's code changed and every night.
- **Built** (TF-PDOC, the documentation): a provider version with documentation has the tab **Documentation**, first (R-TF-023); one
  without shows nothing of it. Renders `package-version-terraform-provider-docs` (the index) and
  `package-version-terraform-provider-doc-page` (a resource's page), English and German; not in the budget.

### R-TF-014 · The test suites
Priority: **P2** · Covers: quader-only

Status: **Partly built**: the leg, the three client images, the module and provider cases and the case of the download limits (TF-5);
the remote's test upstream TF-6.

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
- **Built** (TF-5, providers and the limits): `TestTerraformProviders` (R-TF-006, R-TF-007, R-TF-008) and
  `TestTerraformLimits_R_LIM_021_R_LIM_039_WhatEachClientPrintsAtARefusedDownload` on the second bound host `tf-limits.quader.localhost`
  ([Q-TF-37](#q-tf-37--the-sets-case-of-the-download-limits-has-a-repository-and-a-bound-host-of-its-own)); each test makes the repository
  it uses. Measured locally on 2026-12-11 (`linux/arm64`, beside other sessions' runs) in two runs: the set's tests 15.4 and 16.4 s (the
  clients 2.8 and 2.5 s, the limits 6.3 and 7.0 s, the modules 2.4 and 2.1 s, the providers 3.3 and 4.2 s), the step with its pods 57 and
  69 s, under 3 KB of data; no runner median yet.

### R-TF-015 · Remote providers through the network mirror
Priority: **P2** · Covers: PKG-TF-008, PKG-TF-011

Status: **Built** (TF-6); the e2e case of OpenTofu through `infra/tf-opentofu` is the same mirror and runs with the newest OpenTofu.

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
  version document and carry a grant for a token caller, so the document is that caller's own: its route is `Volatile`, and a Bastion asks
  for it on every read ([Q-BAS-10460](../bastion.md#q-bas-10460--an-answer-that-names-its-caller-is-volatile-and-the-kit-asks-two-signed-in-callers)).
- A provider of a remote is never served through the registry protocol under Quader's host: its address would change, and with it the
  dependency lock of every configuration.

Acceptance criteria:

- The two documents and the zip route against the test upstream (unit, the kit's remote fixtures).
- `terraform init` with the mirror block installs `hashicorp/null` through `infra/tf-hashicorp` from the test upstream, and `tofu init`
  through `infra/tf-opentofu` (e2e `terraform`, nightly and on a push that changes the format).

- **Built** (TF-6): the routes `terraform.mirror.index`, `terraform.mirror.version` and `terraform.mirror.archive` of
  [mirror_handlers.go](../../../internal/formats/terraform/mirror_handlers.go), on the class remote only; the documents of
  [mirror_docs.go](../../../internal/formats/terraform/mirror_docs.go). `index.json` lists the upstream's versions and the versions the
  remote holds, without those a delivery rule refuses; `<version>.json` verifies the version (R-TF-016) and names every platform of its
  verified `SHA256SUMS`, `h1:` first for a stored zip; the zip goes through the remote engine with the SHA-256 of the verified
  `SHA256SUMS` as its announced digest. Service discovery answers on every class; a remote's names no protocol until TF-7
  ([Q-TF-44](#q-tf-44--a-remote-answers-service-discovery-with-an-empty-document-until-it-serves-modules)). Tested by the kit's remote,
  delivery and held fixtures ([remote_fixture_test.go](../../../internal/formats/terraform/remote_fixture_test.go)),
  `TestR_TF_015_TheMirrorDocuments` (unit), `TestR_TF_015_TheMirrorServesAVersionVerifiedAndFetchedOnce` (integration area
  `terraformremote`) and `TestTerraformMirror` (e2e `terraform`: the newest Terraform and the newest OpenTofu through one remote of the
  stub, [terraform_mirror_test.go](../../../test/e2e/terraform_mirror_test.go)).

### R-TF-016 · What a remote fetches and verifies for a provider
Priority: **P2** · Covers: PKG-TF-011

Status: **Built** (TF-6; the signature of the role `registry` FC-25).

- Version list: the upstream's `GET v1/providers/<ns>/<type>/versions`, stored and refreshed like every stored document of a remote
  (R-REPO-024); versions the remote holds stay listed after the upstream dropped them (held versions). A list of more than 20,000
  versions or 16 MiB is refused with `502` in Quader's name
  ([Q-ARCH-1583](../architecture.md#q-arch-1583--a-pypi-page-is-read-up-to-100000-files-a-terraform-list-up-to-20000-versions)).
- One fill per version and platform: the upstream's download answer, its `SHA256SUMS`, its signature and the zip. Quader verifies the
  signature over `SHA256SUMS` with the keys the upstream returned and the zip's SHA-256 against its line and `shasum`, as the client would
  have, except that a key too weak to trust (RSA or DSA below 2048 bits,
  [debian.md Q-DEB-380](debian.md#q-deb-380--a-dsa-key-below-2048-bits-verifies-nothing-the-floor-of-rsa)) and an RSA key above 8192 bits
  ([Q-SIG-68460](../signatures.md#q-sig-68460--every-rsa-key-entered-to-verify-with-has-2048-to-8192-bits))
  are refused; a failure stores
  nothing and answers `502` with the reason
  ([Q-TF-14](#q-tf-14--a-remote-verifies-the-upstreams-signature-at-the-fill-and-keeps-the-signed-files)). The lines of a `SHA256SUMS`
  are counted before it is taken apart (R-ARCH-028).
- Stored with the version: the upstream's `SHA256SUMS`, its signature and the returned keys, byte for byte; the signature is a signature
  of the role `registry` (R-SIG-002) whose subject is the `SHA256SUMS`, checked with the keys the download answer names, and the
  `SHA256SUMS` is the document that covers each zip it names: the zip's and the version's signature panel list it with its signature, and
  the signature gate judges the zip with it, which as a registry signature passes nothing
  ([signatures.md Q-SIG-499](../signatures.md#q-sig-499--terraform-a-remotes-upstream-signature-is-a-registry-signature-of-the-sha256sums-that-covers-its-zips)).
  The remote keeps the newest `SHA256SUMS` of a version. The panel lists it for a zip only while its line for that file is the zip's
  SHA-256 ([Q-TF-15420](#q-tf-15420--a-remotes-zip-is-covered-only-while-the-stored-sha256sums-names-it)).
- A version leaves the package lists with its last cached file; the next fetch brings it back
  ([Q-ARCH-205420](../architecture.md#q-arch-205420--a-remotes-version-leaves-the-lists-with-its-last-cached-file)).
- The version's details name the key that verified the `SHA256SUMS` in the newest check that passed
  ([Q-TF-14790](#q-tf-14790--the-key-a-remote-version-names-is-the-newest-checks)).
- Upstreams that return no keys (registry.opentofu.org may, for some providers): the zip is checked against `SHA256SUMS` alone, and the
  version shows that it carries no signature.
- The format's remote declarations: probes (the download answer starts the background download, R-REPO-065), the upstream catalogue and
  version canon (R-CUR-006, R-CUR-007), the download unit `DownloadUnitFile` (one platform's zip is what a person asked for, R-OPS-049),
  a purger of the remote's caches (R-BAK-008), and pass-through (`catalog.Facts.PassThrough`,
  [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-044, Q-REPO-595): a provider's zip and a module's package are answered
  from the remote engine's answer, verified as above and never read back from the store, so a remote with `cache.storeArtifacts: false`
  passes them through; its version document then names each zip's `zh:` hash alone, since the `h1:` hash is read from a stored zip
  (R-TF-015). Kit check 32.

Acceptance criteria:

- Against the test upstream: a valid version is stored with its hashes; an altered zip, an altered `SHA256SUMS` and a signature by an
  unreturned key each store nothing and answer `502` (integration area `terraformremote`, one test with four cases).
- The kit's remote checks with the format's fixtures (unit).

- **Built** (TF-6): the adapter of [remote.go](../../../internal/formats/terraform/remote.go) maps every stored path below
  `mirror/<hostname>/<ns>/<type>/` to the upstream's provider protocol (the base its service discovery names, stored at
  `upstream/terraform.json`) and the zip, `SHA256SUMS` and signature to the URLs of the download answer; `BeforeArtifact` reads the
  download answer, `SHA256SUMS` and the signature through the engine (each stored as it came) and verifies them in
  [mirror_verify.go](../../../internal/formats/terraform/mirror_verify.go), then announces the zip's SHA-256. A failure answers `502`
  `terraform_upstream_unverified` with the reason. The version is recorded in `tf_versions` with the fingerprint of the key that
  verified it (none for an upstream without keys, migration `00233`), and each stored zip, checked as an uploaded one is, in `tf_files`
  with its `h1:` hash. Held versions are the rows with a live file. The declarations: `Probes` (a `HEAD` of a zip,
  [Q-TF-43](#q-tf-43--the-probe-of-the-mirror-is-a-head-of-a-zip)), `Catalogue`
  ([catalogue.go](../../../internal/formats/terraform/catalogue.go): a lookup by address and the version list, no search; the lookup
  takes the names the registry's pages show, a provider's `gitlabhq/gitlab` or its origin address and a module's
  `terraform-aws-modules/vpc/aws`, a provider type alone as HashiCorp's
  ([Q-CUR-292](../remote-curation.md#q-cur-292--a-terraform-provider-type-alone-is-hashicorps)), the registries' pages and a
  configuration's `source`, a module's download being the probe of its GitHub archive, and the tab links the registry's searches
  of providers and of modules, [R-CUR-029](../remote-curation.md#r-cur-029--where-the-upstream-answers-no-search-the-tab-upstream-links-the-providers-own-search-and-says-how-to-enter-a-name)),
  `VersionCanon` (a semantic version, a leading `v` dropped), `DownloadUnitFile`, and the purger `terraform-remote` of
  [internal/backup/fixup/terraform.go](../../../internal/backup/fixup/terraform.go). Tested by
  `TestR_TF_016_AReleaseThatDoesNotVerifyIsRefused` and its neighbours (unit), and
  `TestR_TF_016_AVersionThatDoesNotVerifyStoresNothing` (integration area `terraformremote`: an altered zip, an altered `SHA256SUMS`, a
  signature by an unreturned key, and an upstream without keys).
- **Built** (FC-25, the upstream's signature): `Detect` of [signatures.go](../../../internal/formats/terraform/signatures.go) names each
  packet of a remote's stored `SHA256SUMS.sig` (and, from the `SHA256SUMS`' side, its first) as an `openpgp` signature of the role
  `registry`; `Covering` and `Gate` read the stored `SHA256SUMS`'s digest and the verifying key from `tf_versions` and
  `remote_cache_entries` (`RemoteSums`), and `Covering` reads the document's lines too (Q-TF-15420); the integrity check takes the keys of the version's stored download answer
  ([checks.go](../../../internal/signatures/store/checks.go)). Tested by
  `TestR_TF_016_TheUpstreamSignatureIsARegistrySignatureOfTheSHA256SUMS`, `TestR_TF_016_ARemotesZipIsCoveredByTheUpstreamsSHA256SUMS`,
  `TestR_SIG_063_TheGateReadsARemotesZipWithTheUpstreamsSHA256SUMS` and the kit's registry case (unit), and
  `TestR_TF_016_TheUpstreamsSignatureIsKeptAsARegistrySignature` (integration area `terraformremote`: one registry signature, `valid`
  by the answer's key, listed as the zip's covering document).

### R-TF-017 · Remote modules
Priority: **P2** · Covers: PKG-TF-005, PKG-TF-006, PKG-TF-011

Status: **Built** (TF-7; a location with a subdirectory FC-27; HTTPS archives, Git over HTTPS and no location handed to a client
LO-110; SSH, S3, GCS, Mercurial, HTTP, credentials in the location, `tar.xz` and `tar.bz2` LO-112; the well-known source hosts
LO-127; the mark of an unencrypted source LO-128; repositories with symbolic links SRF-TFSYMLINK-1; the allow-lists of the source keys
GAP-17).

- A remote answers the module protocol of R-TF-005 for its upstream's modules, on a host bound to it as a local repository does; its
  discovery document names `modules.v1` alone (its providers go through the network mirror, R-TF-015).
- **Version list:** the upstream's `GET <modules.v1><ns>/<name>/<system>/versions`, stored and revalidated as every document of a remote
  (R-REPO-024), together with the versions whose archive the remote holds, newest first; the versions the delivery rules refuse are left
  out (R-TF-019). `404` when none is left. The bounds are those of a provider's list (R-TF-016). A version leaves the package lists with
  its last cached file; the next fetch brings it back (Q-ARCH-205420).
- **Download answer:** the upstream's `GET …/<version>/download`, whether `204` with `X-Terraform-Get` (registry.terraform.io) or `200`
  with a JSON `location` (registry.opentofu.org), is stored as `modules/<ns>/<name>/<system>/<version>/location`, the document
  `{"location":"<the upstream's location>"}`; a location starting with `/`, `./` or `../` is resolved against the download URL, as the
  clients do. An answer without a location, with a control character or longer than 4 KiB is refused with `502` before a byte is stored.
- **No location outside Quader reaches a client** (the owner, 2026-12-15; [Q-TF-100](#q-tf-100--no-location-outside-quader-reaches-a-client-an-https-archive-is-fetched-and-stored)):
  every download answer is `<repo URL>v1/modules/<ns>/<name>/<system>/<version>/archive.<type>?<grant>`, as a local repository answers,
  with `//<dir>` before the grant for a subdirectory (the client moves the grant back to the address, fetches the whole archive and
  descends into `<dir>` itself), or `502 terraform_module_source_refused` naming the location's form and why. Quader reads the location
  as both clients' detection and go-getter read it ([module_location.go](../../../internal/formats/terraform/module_location.go)) and
  maps the version's archive to where it fetches it in the URL map (R-REPO-043):

  | Upstream's location | Quader fetches | Stored as |
  |---|---|---|
  | `git::https://github.com/<owner>/<repo>[.git][//<dir>]?ref=<ref>`, `github.com/<owner>/<repo>[.git][/<a>][//<b>]?ref=<ref>` (Q-TF-60) | `https://codeload.github.com/<owner>/<repo>/tar.gz/<ref>`, without its top directory (Q-TF-61) | `archive.tar.gz` |
  | `https://<host>/<path>.tar.gz`, `.tgz`, `.zip`, or any HTTPS address with `archive=tar.gz`, `tgz` or `zip` (GitLab's module registry, another Quader, a release asset), `[//<dir>]` | the address without `archive` and `checksum`, every other parameter as written | `archive.tar.gz` or `archive.zip` |
  | `git::https://<host>/<path>[//<dir>][?ref=<ref>][&depth=<n>]`, the GitHub forms above with anything else, `bitbucket.org/<path>[//<dir>][?ref=<ref>]` | the commit's tree over Git's smart HTTP, protocol version 2 ([Q-TF-102](#q-tf-102--quader-fetches-a-git-location-over-smart-http-with-a-client-of-its-own)) | `archive.tar.gz` |
  | `git::ssh://git@github.com/<path>`, `git@gitlab.com:<path>`, any SSH address of github.com, gitlab.com or bitbucket.org on port 22 | the same repository over HTTPS, as the row above ([Q-TF-104](#q-tf-104--an-ssh-address-of-github-gitlab-or-bitbucket-is-fetched-over-https)) | `archive.tar.gz` |
  | `git::ssh://<user>@<host>[:<port>]/<path>[//<dir>][?ref=<ref>][&sshkey=<base64>]`, `<user>@<host>:<path>` | the commit's tree over Git's protocol version 2 on SSH, with the host key the remote pins ([Q-TF-105](#q-tf-105--git-over-ssh-with-the-remotes-key-and-a-pinned-host-key)) | `archive.tar.gz` |
  | `s3::https://s3[-<region>].amazonaws.com/<bucket>/<key>`, `s3::https://<bucket>.s3[-.]<region>.amazonaws.com/<key>`, `<bucket>.s3.amazonaws.com/<key>`, `s3::https://<endpoint>/<bucket>/<key>?region=<r>`, with an archive type | the object, a `GET` signed with Signature Version 4 or anonymous ([Q-TF-106](#q-tf-106--an-s3-object-is-fetched-signed-in-house-or-anonymous)) | as its type |
  | `gcs::https://www.googleapis.com/storage/v1/<bucket>/<object>[#<generation>]`, with an archive type | the object over the JSON API (`?alt=media`), with a token of the remote's service account or anonymous ([Q-TF-107](#q-tf-107--a-gcs-object-is-fetched-over-the-json-api-with-a-token-quader-mints)) | as its type |
  | `hg::https://<host>/<path>[//<dir>][?rev=<rev>]` | hgweb's `/archive/<rev>.tar.gz` (`default` without `rev`), without its top directory and `.hg_archival.txt`; a server without archives answers `403`, refused with that reason ([Q-TF-110](#q-tf-110--mercurial-through-hgwebs-archive-tarxz-and-tarbz2-transcoded)) | `archive.tar.gz` |
  | any of the HTTPS forms above as `http://` | the same over HTTP without TLS, the version marked `terraform.unencryptedSource` ([Q-TF-109](#q-tf-109--an-http-source-is-fetched-and-the-version-says-it-came-unencrypted)) | as above |
  | an archive of the type `tar.xz`, `txz`, `tar.bz2`, `tbz2`, `tar.tbz2` | the archive, transcoded as it arrives ([Q-TF-110](#q-tf-110--mercurial-through-hgwebs-archive-tarxz-and-tarbz2-transcoded)) | `archive.tar.gz` |
  | `file::`, a local path, `oci::` and every other getter, a password in an SSH address, an `aws_profile`, an S3 or GCS key without an archive type (a folder), a single compressed file (`gz`, `xz`, `bz2`: go-getter unpacks it into no directory), an unknown Git parameter, an HTTPS address of no archive type, a shorthand of another host (GitLab's `gitlab.com/…` included: neither client detects one), a subdirectory outside the grammar below, a credential over `http://` | nothing | refused |

  ```mermaid
  flowchart LR
    L[stored download answer] --> F{location form}
    F -->|GitHub| C[codeload.github.com archive]
    F -->|HTTPS archive| A[the archive as served]
    F -->|Git over HTTPS, SSH of a forge| G[ls-refs, fetch of the commit]
    F -->|Git over SSH| H[git-upload-pack, pinned host key]
    F -->|s3:: or gcs::| O[the object, signed or anonymous]
    F -->|hg::| M[hgweb's archive]
    F -->|anything else| R[502 terraform_module_source_refused]
    C --> S[stored archive.tar.gz or archive.zip]
    A --> S
    G --> S
    H --> S
    O --> S
    M --> S
    S --> Q[client fetches Quader's archive address]
  ```

  `<dir>` is segments of ASCII letters, digits, `.`, `-` and `_`, none empty, `.` or `..`, at most 255 bytes: a glob, an escaped name or
  one the clients would clean (`a/`, `a/../b`) is refused. A `checksum=sha256:<hex>` binds the fetch to that digest; another checksum
  type is refused.
- **Where the fetch goes and who gets the remote's credential.** Every fetch goes through the remote's egress (R-REPO-043): a host that is
  neither the upstream's nor one of its extra hosts answers `502 foreign_host_denied` and nothing is sent. The remote's credential goes to
  the upstream's host alone (and to an extra host with `sendCredentials`), so a relative location of the upstream (GitLab's
  `/api/v4/packages/terraform/modules/v1/…/file?token=…&archive=tgz`, another Quader's archive) is fetched with it and a location on
  any other host without it; a host that demands one answers the fetch `401` or `403`, `502 terraform_module_source_refused` to the client
  naming the access a private source needs. A location may have ended before the metadata period did, so a `401` or `403` makes the
  archive's request ask the upstream for the download answer once more; when it names another location, the archive is fetched from
  there, once ([Q-TF-15410](#q-tf-15410--a-location-that-refuses-the-fetch-is-asked-for-once-more)). A download that runs without a
  client's request asks the upstream for the location again when the stored one is older than a minute, before it waits for its turn, so it
  needs no second request. Both presets of R-TF-018 carry `codeload.github.com` and `github.com`. A source of S3, GCS,
  Mercurial or HTTP is on a host that must be the upstream's or an extra host as well; an SSH host needs no extra host, only its key in
  `remote.sources.ssh.knownHosts`, which is the list of the SSH hosts the remote fetches from. The remote's own source access is
  `remote.sources` ([Q-TF-105](#q-tf-105--git-over-ssh-with-the-remotes-key-and-a-pinned-host-key) to
  [Q-TF-107](#q-tf-107--a-gcs-object-is-fetched-over-the-json-api-with-a-token-quader-mints)), a detail setting of the remote; a credential
  the location itself carries, the download grant of another Quader (`qdr_exp`, `qdr_tid`, `qdr_sig`) included, is used for that one
  fetch and never stored
  ([Q-TF-108](#q-tf-108--a-credential-in-the-location-is-used-for-its-one-fetch-and-never-stored)):

  | Credential | Goes to | Never to |
  |---|---|---|
  | `remote.sources.ssh.privateKey`, a location's `sshkey` | an SSH host whose key `knownHosts` pins, after the host showed that key | any other host; a host showing another key gets nothing (`502 upstream_ssh_host_key_refused`), and neither side signs with SHA-1 ([Q-TF-790](#q-tf-790--git-over-ssh-signs-with-sha-2-only-and-an-rsa-sign-in-key-has-2048-bits-or-more)) |
  | `remote.sources.s3` | an S3 host of AWS and an extra host with `sendCredentials`, over HTTPS, signing the first hop | a redirect target, any other host |
  | `remote.sources.gcs` | a token it mints, to `www.googleapis.com` and `storage.googleapis.com`, over HTTPS | any other host |
  | the location's user information, its `aws_access_key_*` | the location's own host and port, over HTTPS, on the first hop | a redirect target; over HTTP the location is refused |
  | the remote's password and headers | the upstream's host and the extra hosts with `sendCredentials` | the request of a source that carries its own credential |

  **Each key can be limited to what it may read** ([Q-TF-22290](#q-tf-22290--a-source-key-reads-only-what-its-allow-list-names)):
  `ssh.allowedRepositories`, `s3.allowedBuckets` and `gcs.allowedBuckets`, each empty by default, which leaves the key everything its own
  rights allow. An entry names one thing with everything below it.

  | List | An entry | A location outside the list |
  |---|---|---|
  | `ssh.allowedRepositories` | `<host>[:<port>][/<path>]`, a host `knownHosts` pins | refused before a connection, `502 terraform_module_source_refused` |
  | `s3.allowedBuckets`, `gcs.allowedBuckets` | `<bucket>[/<folder>]` | asked for without the key, as a public object; when the store refuses, `502 terraform_module_source_refused` names the list |

  A stored key of `remote.sources` stays only while the remote's `url`, whose answers name what the key fetches, and the hosts the key can
  reach stay, and while its allow-list names no more than before
  ([Q-TF-22300](#q-tf-22300--a-wider-allow-list-asks-for-its-key-again)); otherwise the write gives it again or removes it (422 `secret_value_required`, the table of
  [R-REPO-033](../repositories-and-proxy.md), [Q-REPO-740](../repositories-and-proxy.md#q-repo-740--a-changed-address-asks-for-the-keys-of-the-module-sources-again),
  [Q-TF-120](#q-tf-120--a-new-further-host-asks-for-the-s3-or-the-google-key-again-only-where-the-key-can-go-to-it)).
- **The well-known source hosts are one click each** ([Q-TF-119](#q-tf-119--the-well-known-source-hosts-are-offered-as-one-click-further-hosts)):
  under **Further hosts** of a remote, in its details, a button per source adds the hosts Quader fetches that source from, none receiving
  the credential; a host already listed (in any case) is not added again, and a source whose hosts are all listed is marked as added.

  | Button | Further hosts | Fetched there |
  |---|---|---|
  | GitHub | `github.com`, `codeload.github.com` (both presets carry them) | Git over HTTPS and SSH; the archive at a ref |
  | GitLab | `gitlab.com` | its archives, Git over HTTPS and SSH |
  | Bitbucket | `bitbucket.org` | its archives, Git over HTTPS and SSH, the shorthand `bitbucket.org/…` |
  | Amazon S3 | `*.s3.*.amazonaws.com`, `s3.*.amazonaws.com` | an object, at `<bucket>.s3.<region>.amazonaws.com`, a bucket with a dot at `s3.<region>.amazonaws.com` |
  | Amazon S3 China | `*.s3.*.amazonaws.com.cn`, `s3.*.amazonaws.com.cn` | the same in AWS's China partition |
  | Google Cloud Storage | `www.googleapis.com`, `storage.googleapis.com` | an object over the JSON API |
- **The archive** is fetched once. GitHub's is rewritten as it arrives without its one top directory: every entry one level higher with
  its mode, the PAX global header of `git archive` left out ([Q-TF-61](#q-tf-61--the-archive-is-stored-without-githubs-top-directory),
  [Q-TF-65](#q-tf-65--the-pax-global-header-of-git-archive-is-passed-over)); an HTTPS archive is stored as served, its check passing over
  the PAX global header a forge's archive of a tag starts with, and refusing any other
  ([Q-ARCH-1599](../architecture.md#q-arch-1599--a-pax-global-header-is-passed-over-only-as-git-archive-writes-it)) and an entry with two
  extension headers of a kind (Q-ARCH-1600); a Git location's ref
  is resolved by `ls-refs` into the stored document `modules/<ns>/<name>/<system>/<version>/refs` (a tag before a branch, a peeled
  annotated tag, a full commit id as it is), and the commit's tree, fetched with `deepen 1` and checked object by object against the
  commit's id with a SHA-1 that detects a collision attack
  ([Q-TF-15400](#q-tf-15400--an-object-made-for-a-sha-1-collision-refuses-the-commit)), is written as a tar.gz whose entries carry the Unix epoch and the modes `0644` and `0755`; a submodule
  and a `.git` entry are refused ([git_source.go](../../../internal/formats/terraform/git_source.go),
  [git_pack.go](../../../internal/formats/terraform/git_pack.go)). Every stored archive is read once more within the format's bounds
  (R-TF-004: regular files and directories, relative names, and in an archive stored as served the links of the next bullet); a GitHub
  archive also needs one top directory with something below it, in place of a configuration file at the root. A refusal answers
  `502 upstream_failed` naming the rule and stores nothing. A location with a subdirectory stores the same whole archive, so a
  module's `../` source inside the repository resolves as it does without Quader. Stored, it is a generic version of the remote with the archive as its lead and the format's rows (`tf_versions`,
  `tf_files`, the README and the views read at the module's own directory, R-TF-022,
  [Q-TF-89](#q-tf-89--a-remotes-module-of-a-subdirectory-is-documented-from-its-own-directory)), served from the store from then on,
  also after the upstream forgot the version; a branch or a tag stays the commit it named at the first fetch
  ([Q-TF-103](#q-tf-103--a-git-ref-is-stored-as-the-commit-it-named-at-the-first-fetch)). The fill records the module's subdirectory on
  the archive, whatever its source, as its property `terraform.subdirectory` (`""` at the archive's root), and the download answer of a
  version the remote holds names the archive with it, without the stored download answer and without the upstream, so a version the
  upstream removed installs as before ([Q-TF-99](#q-tf-99--a-held-module-archive-carries-its-subdirectory)). An archive whose fill did
  not know the subdirectory reads it from the stored download answer and, when none is stored, asks the upstream for it, so it is never
  guessed ([Q-TF-62](#q-tf-62--the-download-answer-is-stored-as-a-document-of-its-own-and-a-held-archive-needs-no-upstream)). Only a
  `checksum=sha256:` binds a module's fetch (H-2965), and a remote whose `integrity.checksumPolicy` is `require` refuses every other
  module archive ([Q-TF-63](#q-tf-63--checksumpolicy-require-refuses-a-module-archive)).
- **Symbolic links.** The clients create no link when they unpack an archive, so in the three archives Quader writes itself (GitHub's and
  Mercurial's rewritten, a Git commit's) a link is stored as a copy of what it names
  ([Q-TF-121](#q-tf-121--a-link-of-a-modules-repository-is-stored-as-a-copy-of-what-it-names)): a
  file with its content and mode, a folder with everything below it. A relative target is followed from the link's own folder, through
  other links too, at most 40 of them; the repository's root is the top. An archive stored as served keeps its links
  ([Q-TF-122](#q-tf-122--an-archive-stored-as-served-may-hold-contained-links-an-upload-holds-none)).

  | The link | An archive Quader writes | An archive stored as served (HTTPS, S3, GCS, `tar.xz`, `tar.bz2`) |
  |---|---|---|
  | names a file or a folder of the repository | a copy | kept; never followed, not shown on the version's page |
  | names nothing the archive holds: missing, a ring, more than 40 links | left out and logged; refused when its name is that of a configuration file (`*.tf`, `*.tf.json`, `*.tofu`, `*.tofu.json`) | kept |
  | has an absolute target, or one that leaves the repository or the archive | refused | refused |
  | leads through more than 40 links, or back into itself, before the last step of its target ([Q-ARCH-56650](../architecture.md#q-arch-56650--a-link-is-followed-through-the-other-links-of-its-archive-and-refused-when-its-way-leaves-it)) | GitHub's and Mercurial's archive: refused; a Git commit's: as a link that names nothing | refused |
  | names a folder that holds the link itself | refused | kept |
  | has the name of another entry, or an entry below it | refused | refused; an entry below it that comes before the link is not |
  | a hard link; any link in a zip | refused | refused |

  A refusal is `502 upstream_failed` naming the entry without GitHub's top directory, and nothing is stored. The copies count with the
  archive's own entries against the 10,000 entries and 1 GiB before the first is written, and so does every file of a Git tree. A
  GitHub or Mercurial archive above 64 MiB compressed that holds a link is refused; one without a link is not bounded by it. The same
  upstream bytes give the same stored bytes.
- **The version list** keeps the versions whose location Quader refuses: the refusal comes with the version's download
  ([Q-TF-101](#q-tf-101--the-version-list-stays-the-upstreams-a-refused-version-is-refused-at-its-download)).
- **A version fetched over HTTP without TLS** carries the property `terraform.unencryptedSource` `true` on its archive, and the version's
  details mark the entry of each repository whose copy it is (`repositories[].marks` `unencryptedSource`; a virtual repository's entry
  carries its members' marks). Its page says so under the facts with the warning badge **Fetched unencrypted** and the sentence of what it
  means, naming those repositories, whichever repository's row the details describe ([Q-TF-109](#q-tf-109--an-http-source-is-fetched-and-the-version-says-it-came-unencrypted),
  [Q-UI-2184](../api-and-ui.md#q-ui-2184--a-module-fetched-without-encryption-is-marked-under-its-facts-with-a-warning-pill-and-its-sentence)).

Acceptance criteria:

- Two modules of the test upstream whose locations are GitHub sources, one at its repository's root and one in `modules/subnet` of a
  monorepo whose module sources `../shared`, install in one `init` through the remote `e2e/terraform-remote` on its bound host
  `tf-remote.quader.localhost` with the newest Terraform and the newest OpenTofu, each archive fetched once from the stub's codeload route
  (e2e `terraform`, `TestTerraformRemoteModules`). The other sources are answered with the same archive address, so no client case of
  its own is needed.
- Every location form, served, fetched with or without the remote's credential, or refused with its reason
  (`TestR_TF_017_EveryLocationFormIsFetchedOrRefused`); no location outside Quader in any download answer
  (`TestR_TF_017_NoLocationOutsideQuaderReachesAClient`, which fails on the code before LO-110 for 13 of its 14 forms); the requests of a
  source (`TestR_TF_017_TheRequestsOfAModulesSource`); a Git ref resolved and its commit's tree stored, packs with deltas and every
  bound (`TestR_TF_017_AGitRefIsResolvedAndItsCommitStoredAsAnArchive`, `TestR_TF_017_APacksDeltasAndBoundsAreRead`); an object made
  for a collision refused (`TestR_TF_017_AnObjectMadeForACollisionRefusesTheCommit`); a location that refuses the fetch asked for once
  more, and which are not (`TestR_TF_017_ALocationThatRefusesTheFetchIsAskedForOnceMore`); a zip checked
  (`TestR_TF_017_AZipArchiveOfAnHTTPSLocationIsChecked`); a forge's tar.gz with its PAX global header stored
  (`TestR_TF_017_AForgesTarGzArchiveOfAnHTTPSLocationIsStored`); the translation of the GitHub forms, the stored download answer of both
  upstream forms, the version list with a held version, the download answer with its subdirectory also of a held version, the archive's
  gate and the rewrite without the top directory with its refusals (unit, `TestR_TF_017_*`, and the kit's content cases).
- Two remotes hold one module version, the first fetched it over TLS and the second over HTTP: the second's entry in the details is
  marked and the first's is not, though the details describe the first's row, and a module fetched over TLS alone has no marked entry
  (integration, `TestR_TF_017_ARemoteFetchesModulesFromEverySource`, its Mercurial and Basic cases; unit,
  `TestR_TF_017_EachHolderOfAModuleIsMarkedByItsOwnCopy` and, for the entries and a virtual repository's,
  `TestR_TF_017_EachHolderCarriesTheMarksOfItsOwnCopy` of [view_test.go](../../../internal/packages/view/view_test.go)); its page shows
  the pill and its sentence under the facts with the marked remote named, and none when no entry is marked (web unit,
  [package-version.spec.ts](../../../web/src/app/features/packages/package-version.spec.ts), milliseconds).
- The well-known source hosts: a click adds a source's hosts after the listed ones, a second adds nothing, a host typed in another case
  counts as listed, and a format without source access has no buttons (web unit,
  [upstream-settings.spec.ts](../../../web/src/app/features/repositories/upstream-settings.spec.ts), milliseconds).
- Every new form read, its credential taken off the stored answer and its request built (`TestR_TF_017_EveryLocationFormIsFetchedOrRefused`,
  `TestR_TF_017_ALocationsCredentialIsNeverStored`, `TestR_TF_017_TheRequestsOfAModulesSource`); a `tar.xz` and a `tar.bz2` stored as
  `tar.gz` against their checksum and bound (`TestR_TF_017_ATarXzOrTarBz2IsStoredAsTarGz`); the unencrypted mark
  (`TestR_TF_017_AnUnencryptedSourceIsMarkedOnTheVersion`); a source's 401 or 403 (`TestR_TF_017_ASourcesRefusalNamesWhy`); the S3
  signature against the AWS SDK's signer, the hosts and credential of each source, a service account's token
  (`TestR_TF_017_AnS3RequestIsSignedAsTheAWSSignerSignsIt`, `TestR_TF_017_TheHostsASourceIsFetchedFrom`,
  `TestR_TF_017_TheCredentialOfASource`, `TestR_TF_017_AServiceAccountMintsItsOwnToken`); Git over SSH, its quoting and where a source's
  credential goes (`TestR_TF_017_GitOverSSHSignsInWithTheRemotesKey`, `TestR_TF_017_NoSHA1SignatureOverSSH`,
  `TestR_TF_017_TheSSHCommandIsQuotedAsGitQuotesIt`, `TestR_TF_017_ASourcesCredentialGoesToItsOriginAlone`); `remote.sources` and a kept key that would move
  (`TestR_TF_017_TheSourcesOfARemote`, `TestR_TF_017_AKeptSourceKeyThatWouldGoElsewhereIsGivenAgain`) (unit).
- Against the stubs: a module over SSH with a pinned host key, a host showing another key refused before a session, a private S3
  `tar.xz`, a private GCS `zip`, a Mercurial archive over HTTP, Basic credentials of the location sent once and stored nowhere, and
  a location that answers `401` replaced by the one the upstream names next, inside the metadata period
  (integration area `terraformremote`, `TestR_TF_017_ARemoteFetchesModulesFromEverySource`, the stub
  [sourcestub](../../../test/sourcestub/sourcestub.go)).
- Against the stub: the archive fetched once and stored with its rows, a held version answered without the upstream, a module of a
  subdirectory answered with `//modules/subnet` and its whole repository stored, an archive with a file beside its top directory
  refused with `502` and nothing stored, and a module at an HTTPS archive and one at a Git tag answered with Quader's archive and served
  from the store after the stub forgot them; the link of the monorepo module and that of the Git module are files in the served archives
  (integration area `terraformremote`, `TestR_TF_017_ARemotesModules`). The module of `modules/subnet` takes a variable a linked file
  declares, so its install fails without the copy (e2e `terraform`, `TestTerraformRemoteModules`).
- Every row of the table of links, in GitHub's rewrite and in a Git commit's archive (`TestR_TF_017_ALinkOfARepositoryIsStoredAsWhatItNames`,
  `TestR_TF_017_AnArchivesLinksAreHeldToTheSharedReadersRules`); the bounds of the copies
  (`TestR_ARCH_028_TheCopiesOfLinksAreBounded`) (unit).

**The mark of a version the registry no longer offers** ([R-REPO-079](../repositories-and-proxy.md#r-repo-079--a-version-the-upstream-no-longer-offers-says-so)): a stored versions document of a module, and of a provider in the network
mirror, names every version, so a held version it leaves out is marked and one it names again loses the mark; the registry's 404 or 410
for a module's versions document marks every held version of the module, for its download document that version, and for a provider's
versions document every held version of the provider. A person's screen of a module renews its versions document and, on a version's
screen, the version's stored download answer, a provider's screen its versions document, each stored past its period, in the background;
which of the two a package is reads off its address, never a guess in an order: a remote's provider is `<hostname>/<ns>/<type>`, whose
hostname holds a `.` or a `:`, which no module namespace holds, so no name is both
([Q-REPO-627](../repositories-and-proxy.md#q-repo-627--every-remote-format-names-the-pages-its-screens-show-the-upstreams-state-from)); the registry protocols carry no deprecation or yank.

### R-TF-018 · Upstreams: presets, terms and tokens
Priority: **P2** · Covers: PKG-TF-011, PKG-TF-012

Status: **Built** (TF-6), without the mirror mode of the OpenTofu preset
([Q-TF-46](#q-tf-46--no-preset-offers-the-mirror-mode-yet)).

| Preset | Upstream URL | Extra hosts the fill may reach | Modes |
|---|---|---|---|
| Terraform Registry | `https://registry.terraform.io/` | `releases.hashicorp.com`, `github.com`, `codeload.github.com` | `pullThrough` only |
| OpenTofu Registry | `https://registry.opentofu.org/` | `api.opentofu.org` (the documentation, R-TF-024), `github.com`, `codeload.github.com` | `pullThrough`, `mirror` |

- The creation form offers both as one-click choices, with the connection test (`GET /.well-known/terraform.json` of the upstream).
- The Terraform Registry preset carries the sentence that its terms limit use to Terraform and forbid storing a significant portion of
  its content; it offers no mirror mode ([Q-TF-13](#q-tf-13--registryterraformio-is-a-pull-through-preset-with-its-terms-and-no-mirror)).
- Another registry (GitLab's, HCP Terraform, another Quader) is a remote with its URL and an optional bearer token as the remote's
  credential (R-REPO-024); the fill sends it to the upstream's API host only, never to the extra hosts.
- The extra hosts of a preset are those its registry's answers name, read once on 2026-12-27
  ([Q-TF-8650](#q-tf-8650--a-preset-lists-the-hosts-an-answer-names-not-those-a-redirect-reaches)):

  | Host | Named by |
  |---|---|
  | `releases.hashicorp.com` | `download_url`, `shasums_url` and `shasums_signature_url` of the Terraform Registry for `hashicorp/random` |
  | `github.com` | the same three fields of the Terraform Registry for `integrations/github` and of the OpenTofu Registry for `hashicorp/random` |
  | `codeload.github.com` | no answer: Quader fetches a module there whose location names a GitHub repository (R-TF-017) |
  | `api.opentofu.org` | no answer: the documentation of a provider (R-TF-024) |

  A release's zip at `github.com` answers `302` with a `Location` on `release-assets.githubusercontent.com`. That host needs no entry: a
  redirect is followed without the credential ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-039).

Acceptance criteria:

- The presets and the connection test against the test upstream (unit and integration area `terraformremote`).

- **Built** (TF-6): both presets in the descriptor of [format.go](../../../internal/formats/terraform/format.go) with the extra hosts of
  the table, none receiving the credential, and the well-known repositories `upstream/terraform-registry` and
  `upstream/opentofu-registry` (R-REPO-066); the connection test reads `/.well-known/terraform.json` (`ProbePath`). The creation form
  shows the terms' sentence under the presets while the Terraform Registry is chosen (`presetTermsText` of
  [upstream-words.ts](../../../web/src/app/features/repositories/upstream/upstream-words.ts)). A token is the remote's bearer credential
  through the stored-secret path. Metadata is cached 600 s and a missing version 300 s
  ([Q-TF-42](#q-tf-42--a-remotes-documents-live-600-s-and-a-missing-version-300-s)). Tested by
  `TestR_TF_018_TheTokenOfARemoteReachesTheRegistryAndNoReleaseHost` (integration area `terraformremote`: the connection test, and the token
  at the registry and never at the release host) and the screen's unit test. The lists are held by
  `TestR_TF_018_ThePresetsListTheHostsOfTheRegistriesAnswers` (unit).

### R-TF-019 · Include and exclude patterns
Priority: **P2** · Covers: PKG-TF-013

Status: **Built** (providers TF-6, modules TF-7).

The patterns of a remote (R-REPO-024, R-AUTHZ-005) match package names: `<hostname>/<ns>/<type>` for a provider through the mirror,
`<ns>/<name>/<system>` for a module; `registry.terraform.io/hashicorp/*` admits HashiCorp's providers, `*/*/kubernetes` excludes a type. On
a remote the patterns are its delivery rules (remote-curation.md R-CUR-002): a version they refuse is absent from the version list, and
its download answer and archive answer the refusal, `403` with `Cache-Control: no-store` and the rule's reason, without a request to the
upstream (R-CUR-003, R-CUR-004); a module they refuse whole answers that refusal for every document
([Q-TF-64](#q-tf-64--a-remotes-patterns-refuse-a-module-as-its-delivery-rules-do)).

Acceptance criteria:

- The pattern subject of each package kind (unit, `TestR_AUTHZ_005_EveryFormatTellsAPatternInsideAPackage`).
- A rule that refuses a module's version leaves it out of the version list and refuses its download answer without asking the upstream;
  one that refuses the module refuses every document (unit, `TestR_TF_019_TheDeliveryRulesOfARemotesModules`).

- **Built** (TF-6, providers): a mirrored provider's package name is `<hostname>/<ns>/<type>` in lower case, the hostname as the clients
  write it, with a `.` or a port ([mirror_names.go](../../../internal/formats/terraform/mirror_names.go)); the name rule normalizes
  it, so a pattern matches it as any name, and a path pattern inside `mirror/<hostname>/<ns>/<type>/<version>/` is refused as inside a
  package. Tested by `TestR_TF_019_AMirroredProviderIsNamedByItsOriginAddress` and the provider rows of
  `TestR_AUTHZ_005_EveryFormatTellsAPatternInsideAPackage` (unit).

### R-TF-020 · Virtual repositories
Priority: **P2** · Covers: PKG-TF-014

Status: **Built** (TF-8).

- Module and provider lists are merged over the members in the resolution order of R-REPO-019, local members first, then remote ones,
  each in member order ([Q-TF-67](#q-tf-67--the-first-member-is-the-first-in-the-resolution-order-local-members-first)); for one version
  the first member that has it wins, with its archive or zips, its `SHA256SUMS`, its signature and its key
  ([Q-TF-15](#q-tf-15--a-virtual-repository-takes-each-version-from-its-first-member)). A virtual repository holds no key: it has no
  `signing-key.asc` and no route of a publish of its own.
- Through the registry protocol a virtual serves its local members' providers and every member's modules; its mirror serves each
  `<hostname>` from the members whose upstream it is, and a local member's providers only for a host that the endpoint of the request
  binds to that member or to this virtual ([Q-TF-68](#q-tf-68--the-mirror-serves-a-local-provider-for-a-host-the-requests-endpoint-binds)).
- Uploads go to the deploy target. The virtual gate, claims and the shadowing check of R-AUTHZ-009 and R-AUTHZ-018 apply to module and
  provider names, so a public module cannot take the name of a claimed namespace. A first version of a name in a local repository asks
  the shadowing check and claims that name exactly (`local.autoClaim`, on by default, R-REPO-023).

Acceptance criteria:

- Merge order, the winning key, the mirror's dispatch by host, the upload through the virtual (integration area `terraformvirtual`, one
  test per rule).

- **Built** (TF-8, the merge): [virtual.go](../../../internal/formats/terraform/virtual.go): `Strategy` merges the two version lists,
  `LocalDocument` renders a local member's list as the member answers it, `Merge` reads every member's answer in the protocol's shape
  and keeps each version's entry as its winner wrote it, newest first; a remote member whose list cannot be read is left out with what
  it holds (`Held`, Q-REPO-500). A remote member that serves modules joins with its document at `modules/<ns>/<name>/<system>/versions`
  ([Q-TF-69](#q-tf-69--a-virtual-repository-answers-through-its-members-own-handlers)).
- **Built** (TF-8b, a remote member that serves modules): its list joins the merge as the remote answers it when addressed: with the
  versions it holds and without those its delivery rules refuse (R-TF-019) or the protocol does not accept (`remoteEntries`,
  `parseList`). Its download answer names the virtual repository's archive, with a fresh grant, when it names the member's own archive
  address of the version (`ownArchive`), keeping the `//<dir>` of a module of a subdirectory; a member's answer that names anything
  else is refused with `502 terraform_module_source_refused` and never handed on (R-TF-017, Q-TF-100). A remote member refuses a
  location it does not fetch itself, with `502`, so the walk goes on to the next member. The archive comes from the member that
  answered the download (FC-24, below), so codeload is asked once by that member. The shadowing check's probe asks the remote's upstream for a module's name: a first version of a
  name it serves needs `manage` (R-REPO-048). Tested by `remoteModules` of
  [modules_test.go](../../../test/integration/terraformvirtual/modules_test.go) (integration) and
  `TestR_TF_020_ARemoteMembersListIsMergedAsItAnswers`, `TestR_TF_020_TheDownloadLocationOfAMember` (unit).
- **Built** (TF-8, the answers): [virtual_handlers.go](../../../internal/formats/terraform/virtual_handlers.go): the lists through the
  merged-metadata cache, a module's download answer from the first member that answers it with the archive's URL rewritten to the
  virtual repository, a provider's download answer and files from the first local member that holds the version, with that member's
  key and the virtual repository's URLs.
- **Built** (FC-24, the archive): the rewritten archive URL carries the tag of the member that answered the download (`qdr_member=<member tag>`,
  `formats.MemberTag`, never the member's key, R-EP-018), and the archive
  is that member's own handler's answer, never another member's cache
  ([Q-TF-87](#q-tf-87--a-virtual-repositorys-archive-address-names-the-member-whose-download-answer-named-it)); an address without an
  admitted member answers 404. Tested by `TestR_TF_020_TheArchiveAddressCarriesTheTagOfTheMemberThatAnswered` (unit), the subtest
  `answeringMember` of [modules_test.go](../../../test/integration/terraformvirtual/modules_test.go) (integration: two remote members of
  the stub, the later one holding the archive; the first one fetches and serves it) and `TestTerraformVirtualModules` of the e2e set
  `terraform` (Terraform and OpenTofu install through a virtual repository, so they keep the query).
- **Built** (TF-8, the mirror): [virtual_mirror.go](../../../internal/formats/terraform/virtual_mirror.go) over
  `formats.EndpointFacts.HostRoot` (ADR-355); a remote member answers by its own handlers, which answer only for its upstream's host.
- **Built** (TF-8, the publish): [shadow.go](../../../internal/formats/terraform/shadow.go) asks `Resolver.ShadowCheck` before a first
  version, the commit claims the namespace and records the outcome in `package.published` and
  `repository.remote_package_shadowed` ([hooks.go](../../../internal/formats/terraform/hooks.go),
  [keys.go](../../../internal/formatdata/terraform/keys.go)). A remote that names no upstream address for the name (a local provider's
  name, a module when the upstream names no modules.v1) is "not served" (repositories-and-proxy.md Q-REPO-538).
- **Built** (TF-8, tests): `TestR_TF_020_AVirtualRepository` of [test/integration/terraformvirtual](../../../test/integration/terraformvirtual),
  one subtest per rule; the unit tests `TestR_TF_020_*` and the kit's check 5.
- **Built** (TF-PDOC): a provider version's documentation read through a virtual repository is the set of the member its route takes
  for the version (R-TF-023); the subtest `memberDocs` (a version of `tf-b` alone, read on the replica of role `api`).

### R-TF-021 · Key rotation
Priority: **P2** · Covers: PKG-TF-010

Status: **Built** (TF-9).

A rotation replaces a local repository's signing key without a client noticing. Each step is an operation of the management API
(`manage` on the repository) and a change in the key panel of the repository's Details tab, behind the folded section **Key rotation**
(R-TF-013); the plain user's view of the keys is unchanged.

```mermaid
stateDiagram-v2
  direction LR
  [*] --> primary: repository created
  [*] --> next: create or import (manage)
  next --> primary: promote, once every live version is signed
  primary --> retired: promote retires the old primary
  next --> retired: remove the next key
```

| Step | Operation | What happens |
|---|---|---|
| Create the next key | `POST …/terraform/signing-keys` with `{"generate": true}` or `{"privateKey": "…", "passphrase": "…"}` | The key is generated (ECDSA P-256, Q-TF-9) or imported (Q-TF-58) as `next`, `201`; the job `terraform-resign` is queued in the same transaction. A second next key is `409` `terraform_key_state`. A session needs a recent authentication ([api-and-ui.md](../api-and-ui.md) R-API-007). |
| Sign the stored versions | the queued job, or `POST …/signing-keys/resign` (`202`, the job's reference) | The job signs every live provider version's `SHA256SUMS` with the next key and stores the signature in `tf_signatures` (Q-TF-55); it signs only a version whose stored `SHA256SUMS` is what its zips' digests render. Resumable; its progress counts versions on the jobs screen. |
| Publish during the overlap | the upload of R-TF-006 | The version is signed by the primary and the next key (Q-TF-56). `signing-key.asc` serves both public keys. |
| Promote | `POST …/signing-keys/promote` | Refused with `409` `terraform_resign_incomplete` while a live version lacks the next key's signature (Q-TF-59). Otherwise, in one transaction: the old primary becomes `retired` and its private key is erased, the next key becomes `primary`, and the stored signatures of every other key are deleted but a copied version's signature by its signer (Q-TF-84). |
| Remove the next key | `DELETE …/signing-keys/{fingerprint}` (`204`) | Only the next key; its private key and its stored signatures are erased, the key is `retired`. The primary key leaves only by a promotion. |
| Restore a version from the trash | `POST /api/v1/trash-can/restorations` (R-STOR-023) | The job and the promotion pass over a version in the trash, which keeps its publish's signature. The restore signs it with the keys that sign now in its transaction, so the answer names the primary key at once and a restore during the overlap holds no promotion back; a version whose live `SHA256SUMS` is not what its zips' digests render is signed with nothing and queues `terraform-reindex` (Q-TF-59). A backup's replay of the restore signs nothing and queues `terraform-reindex`, which the first replica's worker runs ([Q-HA-587](../ha-and-helm.md#q-ha-587--a-backups-replay-queues-the-terraform-reindex-for-a-provider-version-it-restores)). |

- The download answer names the primary key when `tf_signatures` holds its signature of the version, with `shasums_signature_url` at the
  keyed name `<SHA256SUMS name>.<KEY ID>.sig`; otherwise the key of the publish with the canonical `.sig`. During the overlap that is
  the old primary key; after the promotion it is the new one for every version the job signed or a restore signed.
- A copied version has no signature file: every signature of it is a row, its signer is the target's primary key at the copy, and its
  answer always names a keyed URL. The promotion keeps that key's row with the version, as the publish's file stays
  ([Q-TF-84](#q-tf-84--a-copied-provider-version-is-signed-with-the-targets-keys-every-signature-a-row)).
- **A client after the promotion.** Terraform and OpenTofu pin no key: they verify the signature with the key of the download answer, so
  the next `init` installs as before and prints the new key ID (`(self-signed, key ID …)`, `(signed, key ID …)`). A lock file pins only
  the zips' hashes, which a rotation does not change, so `init` with a lock file and `providers lock` pass. A script or a policy that
  compares the printed key ID with the old one fails until it is given the new ID; `signing-key.asc` no longer serves the retired key.
- `listTerraformSigningKeys` answers each key's `origin`, `promotedAt`, `retiredAt`, and for the next key `unsignedVersions`, the live
  versions it has not signed yet; the panel reads it again while that number is above zero (R-UI-213).

Acceptance criteria:

- After promotion, every version's download answer names the new key and its signature verifies (integration area `terraformlocal`); a
  version published during the overlap is signed by the primary and the next key of its commit (unit, `internal/formats/terraform`).

- **Built** (TF-9): migration `00232_terraform_key_rotation.sql` (the columns `origin`, `promoted_at`, `retired_at`, `retired_by`, one
  next key per repository, the table `tf_signatures`); the changes in
  [rotation.go](../../../internal/formatdata/terraform/rotation.go), the job in
  [resign.go](../../../internal/formatdata/terraform/resign.go) (`terraform-resign`, queue `index`, key `terraform-resign:<repository
  id>`, checkpoint by package and version); the operations `createTerraformSigningKey`, `resignTerraformSigningKey`,
  `promoteTerraformSigningKey` and `retireTerraformSigningKey` in
  [terraform_keys.go](../../../internal/api/v1/terraform_keys.go); the panel's section in
  [terraform-signing-keys.ts](../../../web/src/app/features/repositories/terraform-signing-keys.ts). Unit:
  `TestR_TF_021_TheStatesOfTheKeys`, `TestR_TF_021_TheResigningSignsOnlyWhatItChecked` (`internal/formatdata/terraform`),
  `TestR_TF_021_TheDocumentsDuringARotation`, `TestR_TF_021_ARestoredVersionIsSignedWithTheKeysThatSignNow`
  (`internal/formats/terraform`), `TestR_TF_021_ARestoreQueuesTheReindexBehindARunningOne` (`internal/formatdata/terraform`), the
  panel's spec; integration:
  `TestR_TF_021_TheSigningKeyRotatesAndTheReindexRebuildsAProvider` of `terraformlocal` (on a replica of role `api`: an imported next
  key, the job, the promotion, the answers and signatures before and after, the refusals `terraform_key_unsupported`,
  `terraform_key_state` and `terraform_key_in_use`). The publish during the overlap is shown at the unit tier
  (`TestR_TF_021_TheDocumentsDuringARotation`), where both signatures of one publish are read back.
- **Built** (LO-133, the restore signs): `OnItemsRestored` of [hooks.go](../../../internal/formats/terraform/hooks.go) signs a restored
  provider version with `signRestored`: the `SHA256SUMS` rendered from the digests its attributes name, checked against the live files'
  digests read in the transaction (`provenSums` of [copy.go](../../../internal/formats/terraform/copy.go), shared with the copy, and
  `LiveDigests`), signed by `Sign` and stored by `PutSignatures` but the signer's; a version that is not proven, or whose keys changed
  since the signing, queues `terraform-reindex`. Unit: `TestR_TF_021_ARestoredVersionIsSignedWithTheKeysThatSignNow` (after the
  promotion, during the overlap, a `SHA256SUMS` that proves nothing); integration: the restores of
  `TestR_TF_021_TheSigningKeyRotatesAndTheReindexRebuildsAProvider` (a version restored during the overlap and one after the
  promotion, on the replica of role `api`, no reindex queued); the replay of a backup (Q-HA-587): the subtest of a backup's replay,
  `TestR_TF_011_ABackupsReplayBringsARestoredProviderVersionBack` of `terraformlocal` (the journal's deletion and restore replayed
  through the restore's item store) and `TestR_TF_021_APostRestoreQueuesTheReindexThatSignsWithTheNewKey` (`quader admin post-restore`,
  then a replica's reindex signs with the new primary key).

### R-TF-022 · What a module documents: its README, its inputs and outputs, its submodules and examples
Priority: **P2** · Covers: quader-only

Status: **Built** (TF-DOC, FC-28, FC-29).

A module carries its documentation as a `README.md` at its root, as the public registries show it. Quader shows it where the version
page and the package page show the README of every other format (the owner, 2026-12-11: "Okay, dann gilt das auch für terraform? Wurde
dort an eine Doku Seite gedacht?"). A module's submodules (`modules/<name>/`) and examples (`examples/<name>/`), the layout the
registries' standard module structure names, each get a view of their own with their README. The `variable` and `output` blocks of the
`.tf` files at the root and at each view are the module's inputs and outputs, shown as tables as the public registries show them.

```mermaid
flowchart LR
  A[archive] --> R{module's root}
  R -->|publish, reindex| AR[archive's root]
  R -->|remote fill| SD["subdirectory of the stored download answer (Q-TF-89)"]
  AR & SD --> RM[README at the root]
  AR & SD --> V["views: modules/&lt;name&gt;, examples/&lt;name&gt; with their READMEs (Q-TF-88)"]
  AR & SD --> I[".tf files of the root and each view: inputs, outputs, required_version (Q-TF-90)"]
  I --> RT["runtimes terraform, opentofu (Q-TF-16, R-VULN-038)"]
```

| When the version is stored | The archive read | The module's root |
|---|---|---|
| Publish (R-TF-004) | the uploaded archive, in the pass that checks it | the archive's root |
| A remote's fill (R-TF-017) | the stored archive, in the pass that checks it | the subdirectory the stored download answer names after `//`, else the archive's root, which was GitHub's top directory (Q-TF-61, [Q-TF-89](#q-tf-89--a-remotes-module-of-a-subdirectory-is-documented-from-its-own-directory)) |
| Reindex (R-TF-011, local only) | the stored archive, one more pass | the archive's root |

- **Which file:** the regular file at the module's root named `README.md`, else `README.markdown` or `README.txt` (the first of the two
  in the archive), else `README`, the case of the name ignored, the order Helm ranks a chart's README in. A view's README is ranked the
  same way at the view's directory; a file of such a name deeper down is no one's.
- **Which views:** a directory `modules/<name>` or `examples/<name>` directly below the module's root whose name is 1 to 64 of
  `[A-Za-z0-9._-]` (not `.` or `..`) and which holds a README or a `.tf` file; at most 64 per version, the first in the archive's order
  ([Q-TF-88](#q-tf-88--a-submodule-and-an-example-are-views-of-the-version-addressed-by-their-directory)).
- **What is stored:** each README's file name and its first 64 KiB as text, the root's beside the version's row, a view's in
  `tf_module_views`; a cut rune is dropped, an invalid sequence becomes U+FFFD, a NUL ends the text, and text of white space alone
  is none ([Q-TF-70](#q-tf-70--a-modules-readme-is-read-once-when-the-version-is-stored),
  [Q-TF-71](#q-tf-71--a-readme-is-cut-at-64-kib-and-never-refuses-a-version)). A damaged file costs its own documentation, never
  another file's, a publish or a fill; the READMEs are read before the `.tf` files, and a read whose time ends leaves the files
  after it unread. A module of a remote is read once, when it is stored; where that read of a zip archive ends early, one line of
  the log says so, with the repository, the path and the reason. A replica whose memory has no room for the read answers
  `503 server_busy` and stores nothing (R-ARCH-028). A provider has none: its zips hold the executable only.
- **A linked file:** in an archive Quader wrote it is a file with its target's content and is documented as one
  ([Q-TF-121](#q-tf-121--a-link-of-a-modules-repository-is-stored-as-a-copy-of-what-it-names)); in an archive
  stored as served a link has no content and documents nothing
  ([Q-TF-122](#q-tf-122--an-archive-stored-as-served-may-hold-contained-links-an-upload-holds-none)).
- **Inputs and outputs:** each `variable` block's name, its type and default as the source writes them, its description, `sensitive`
  and `nullable`; each `output` block's name, description and `sensitive`; the constraints of `terraform { required_version }`. Read
  from the `.tf` files directly in the root and in each view's directory, never evaluated; a file the read refuses is named with its
  reason and the version is stored without it
  ([Q-TF-90](#q-tf-90--the-hcl-read-is-bounded-reads-the-roots-tf-files-and-evaluates-nothing)). The root's `required_version` declares
  the runtimes `terraform` and `opentofu` of R-VULN-038
  ([Q-TF-16](#q-tf-16--a-modules-required_version-declares-its-runtime-read-with-hashicorphcl)).
- **Provisioners:** the page says that a module runs commands when it is applied (R-UI-221): the names of the `provisioner` blocks in the
  `resource` blocks of its root and its submodules, at most 16, for every reader of the page; an example's are not named there. Each
  `interface` lists its own directory's as `provisioners`.
- **Shown:** the version's details carry `hasReadme`, `metadata.moduleDocs.views` (each view's path, kind, name, without its text) and
  `metadata.moduleDocs.interface` (the root's inputs and outputs), a view's answer its own `interface`;
  `GET /api/v1/packages/{id}/versions/{version}/readme` answers the root's README and
  `GET /api/v1/packages/{id}/versions/{version}/module-views/{modules|examples}/{name}` a view's, rendered and sanitized as every README
  (R-UI-008). The version page shows the tab **README**, the tab **Inputs** with the inputs and the outputs, and the tabs **Submodules** and **Examples**
  with the path `//modules/<name>` a client writes after the module's source; a view opens at the query parameter `doc` with its README
  and its tables. An input's type and default stand line by line as the source writes them, less the indent of the block they stand in;
  a line wider than its column wraps under its own text, two columns further in, and only at its spaces (a word wider than the column
  breaks inside itself), so `"eu-central-1b"` never breaks at its hyphen and the column never scrolls (R-UI-215). The columns **Type** and
  **Default** are each as wide as the longest line they hold, from 10 rem up to 20 rem and at most 30 % of the list, so the name and the
  description keep the rest; stacked rows are not affected. All of it is wiki content: a caller who may not
  read the repository's wiki sees none (R-AUTHZ-034).
- A version stored before gets its README and views from the reindex
  ([Q-TF-72](#q-tf-72--a-version-stored-before-gets-its-readme-from-the-reindex)).

Acceptance criteria:

- The README at the root of a tar.gz and of a zip archive that bsdtar and Info-ZIP made, the ranking of the spellings, a file of the same
  name below the root not taken, the bound, an archive without one; the views of both archives, a view's ranking, a root below the
  archive's, the bound of 64 views; a remote's GitHub archive with its README below the top directory, and a module of a subdirectory
  documented from that subdirectory (unit). The inputs and outputs of the root and of a view, a type and a default as written, a
  malformed, damaged or refused file skipped with its reason, each bound, and a fuzz target of the read (unit, `hclread`, `moduledoc`). A
  `.tf` file of a zip archive that is damaged or whose read runs out of time leaves the README (unit,
  `TestR_TF_022_ASourceThatCannotBeReadCostsNoReadme`, `TestR_TF_022_AnEntryOfAZipThatCannotBeReadCostsItself`).
- A published module with a README answers it on the README read on a replica of the role `api`, one without answers `404`; its
  submodule and example are named in the details and answer their READMEs, a view it lacks `404`; the reindex gives a version back its
  README and views (integration area `terraformlocal`); a filled remote module answers its README, a module of a subdirectory the
  subdirectory's (integration area `terraformremote`); the details of a published module carry its inputs and outputs and a view its own
  (integration area `terraformlocal`).
- The version page of a module with its README and with a submodule's renders in both schemes, wide and narrow (renders
  `package-version-terraform-readme`, `package-version-terraform-inputs`, `package-version-terraform-submodules`,
  `package-version-terraform-submodule`).
- *Added on 2026-12-16 (LO-17):* a type over lines and a list default in their lines, each line's indent less the block's, each word a
  box of its own, the cell's text the source's, and a column's width from its longest line: 10 rem for a short value, growing, the cap
  for a long one (web unit, `terraform-interface.spec.ts`); the inputs on the main installation and on a
  Bastion, English and German, both schemes, at 1440, 1024 and 390 px (renders `package-version-terraform-inputs`,
  `bastion-terraform-module-example`).

- **Built** (TF-DOC): the leaf [moduledoc](../../../internal/formats/terraform/moduledoc/moduledoc.go) (the ranking, the bound, the
  readers of a tar.gz and a zip archive), used by [archive.go](../../../internal/formats/terraform/archive.go) in the publish's and the
  fill's pass and by the reindex ([reindex.go](../../../internal/formatdata/terraform/reindex.go), through ranged reads of the stored
  archive); migration `00235_terraform_module_readme.sql` (`tf_versions.readme`, `readme_file`); `ViewRows` reads the text only for the
  README read ([view.go](../../../internal/formats/terraform/view.go)). Unit: `TestR_TF_022_TheReadmeAtTheModulesRoot`,
  `TestR_TF_022_TheReadmesBound` (`internal/formats/terraform/moduledoc`), `TestR_TF_022_APublishAndAFillStoreTheModulesReadme`
  (`internal/formats/terraform`, a zip whose README fails its CRC is published without one); integration:
  `TestR_TF_022_AModulesReadmeIsReadOnItsVersion` of `terraformlocal` (the web and the api replica, `404` without one, the reindex) and
  `TestR_TF_017_ARemotesModules` of `terraformremote` (the stub's archives carry a README below their top directory). The seed's
  module (`publishModules` of [seed.ts](../../../web/e2e/renders/seed.ts)) has a README with a usage block and two tables.
- **Built** (FC-28): moduledoc's `Collector` reads the root's README and the views in the same pass; migration
  `00271_terraform_module_views.sql` (`tf_module_views`); the fill reads the module's root from the stored download answer
  (`remoteModuleRoot` of [remote_modules.go](../../../internal/formats/terraform/remote_modules.go), `StoredDocument` of the data port);
  the operation `getTerraformModuleView` ([terraform_docs.go](../../../internal/api/v1/terraform_docs.go)); the tabs
  ([terraform-module-views.ts](../../../web/src/app/views/packages/terraform-module-views.ts)). Unit:
  `TestR_TF_022_TheViewsOfAModule` (`moduledoc`), `TestR_TF_022_TheViewsOfAPublishAndOfASubdirectorysModule`
  (`internal/formats/terraform`); web: `R-TF-022` cases of `package-version.spec.ts`; integration: the same two tests, extended. The
  seed's module 1.2.0 has two submodules and an example.
- **Built** (FC-29): the leaf [hclread](../../../internal/formats/terraform/hclread/hclread.go) on `github.com/hashicorp/hcl/v2` (the
  guards and the bounds of Q-TF-90), read by moduledoc's `Collector`; `tf_versions.interface` and `tf_module_views.interface` (migration
  `00271`); the runtimes ([interface.go](../../../internal/formatdata/terraform/interface.go), the products `terraform` and `opentofu`
  of [runtimeeol](../../../internal/vuln/runtimeeol/runtimeeol.go)); the tables
  ([terraform-interface.ts](../../../web/src/app/views/packages/terraform-interface.ts)). Unit:
  `TestR_TF_022_TheInputsAndOutputsOfAModule`, `TestR_TF_022_AMalformedOrRefusedFileIsSkippedWithItsReason`,
  `TestR_TF_022_TheReadersBounds`, `FuzzReadHCL` (`hclread`), `TestR_TF_022_TheInterfaceOfAModuleAndItsViews` (`moduledoc`),
  `TestR_TF_022_TheExtractorReadsRequiredVersion` (`formatdata/terraform`); web: `R-TF-022` cases of `package-version.spec.ts`;
  integration: `TestR_TF_022_AModulesReadmeIsReadOnItsVersion` of `terraformlocal`, extended.
- **Built** (LO-17): a type and a default line by line (`sourceLines` of
  [terraform-interface.ts](../../../web/src/app/views/packages/terraform-interface.ts), the hanging indent and the word boxes of its
  stylesheet) in columns as wide as their longest line (`codeWidth`), on the main installation and the Bastion alike, which shows the
  same component; web:
  [terraform-interface.spec.ts](../../../web/src/app/views/packages/terraform-interface.spec.ts).

### R-TF-023 · A provider's documentation, published with it and shown as pages
Priority: **P2** · Covers: quader-only

Status: **Built** (TF-PDOC).

A provider's zip holds only its executable; the public registries build their documentation pages from the folder `docs/` of the
provider's source, which neither protocol carries. A local repository takes that folder with the publish and shows it with the version.

```mermaid
flowchart LR
  A["tfplugindocs generate<br/>tar -czf …_docs.tar.gz docs"] --> B["PUT upload/providers/…<br/>optional part …_docs.tar.gz"]
  B --> C{"untrusted reader<br/>(providerdocs)"}
  C -- refused --> D["422 terraform_invalid_docs<br/>nothing stored"]
  C -- pages --> E["one transaction: version,<br/>files, tf_doc_sets, tf_doc_pages"]
  E --> F["getTerraformProviderDocs<br/>getTerraformProviderDocPage"]
  F --> G["tab Documentation:<br/>index, page per address"]
```

- **The part.** `terraform-provider-<type>_<version>_docs.tar.gz`, a gzip-compressed tar of `docs/` as `tfplugindocs` writes it
  ([Q-TF-76](#q-tf-76--the-documentation-is-one-targz-part-of-the-publish)), optional, at most one. It is kept as the publisher's file
  `publisher/…_docs.tar.gz`, which no route serves, and read again by the reindex.
- **The reader** ([providerdocs](../../../internal/formats/terraform/providerdocs/read.go)) is untrusted input: the bounded tar reader of
  R-ARCH-027; no link, no absolute name, no `..`, no name deeper than 16 segments, no control character; at most 64 MiB uploaded, 10,000
  entries, 16 MiB per file, 64 MiB of Markdown and 5,000 pages
  ([Q-TF-79](#q-tf-79--the-bounds-are-those-of-the-largest-provider-and-the-registrys-cut)). It takes `docs/index.md` and the Markdown
  files of `guides/`, `resources/`, `data-sources/`, `ephemeral-resources/`, `list-resources/`, `actions/` and `functions/`, and the legacy
  `website/docs/` only when `docs/` holds no page
  ([Q-TF-77](#q-tf-77--the-legacy-layout-is-read-when-docs-holds-no-page)); every other file is passed over and counted (`ignored`). A
  structure it refuses, or an archive without a page, answers `422` `terraform_invalid_docs` with the rule; a bound crossed `413`; the
  version is not published.
- **A page** is its kind (the registries' category), its slug (the file name without extension), the front matter's `page_title`,
  `subcategory` and `description` (bounded to 512, 256 and 4,096 bytes, one line), and the Markdown after it, cut at 500 KB as the
  registries cut it (`truncated`). Bytes that are no UTF-8 and a NUL are replaced by U+FFFD, in the page and in each value as it reads
  once its escapes are decoded ([Q-TF-51480](#q-tf-51480--every-text-of-a-documentation-page-is-replaced-after-it-is-decoded)).
- **The stored set** ([Q-TF-78](#q-tf-78--the-set-is-a-head-row-and-a-row-per-page-whatever-its-source)) is `tf_doc_sets` (`source`
  `publish` or `registry`, the counts, `listed`, the licence a registry names, `built_at`) and `tf_doc_pages`, written in the publish's
  transaction, keyed by the version and removed with its row; delete, restore and reindex carry it (R-TF-011). Nothing in it depends on
  the source but `listed` and the licence: R-TF-024 writes the same.
  A page's Markdown counts into the repository's usage and so against the storage quota (storage.md R-STOR-049), written and removed
  with the rows by triggers as a file's size is; a version in the trash keeps its set for a restore, so its pages count until the purge.
- **A re-publish** of the same zips is the same version only with the same archive, or again without one
  ([Q-TF-80](#q-tf-80--a-re-publish-is-the-same-version-only-with-the-same-documentation)).
- **The operations** of the screens, both `x-quader-part: wiki`
  ([Q-TF-81](#q-tf-81--the-documentation-is-wiki-content)), on the roles `web` and `api`:
  `GET /api/v1/packages/{packageId}/versions/{version}/provider-docs` (`getTerraformProviderDocs`): the index, the overview first, then
  guides, resources, data sources, ephemeral resources, list resources, actions and functions, each by subcategory (none first, then by
  name) and by slug; an entry names what a configuration writes (`<type>_<slug>` of a resource-like page, the slug of a function).
  `…/provider-docs/{kind}/{slug}` (`getTerraformProviderDocPage`): one page rendered by the README renderer of R-UI-008 (sanitized,
  external images as links), the callouts `->`, `~>`, `!>` as quotes, with a strong `ETag`. A version without a set, a repository whose
  wiki the caller may not read and a page the set does not hold answer `404`. `?repository=` names the repository; a virtual one is read
  from the member its route takes for the version (R-TF-020), as Ansible's documentation is (R-ANS-036).
- **The version details** carry `metadata.providerDocs` (`source`, `pages`, `listed`), wiki content too, so the page shows its tab
  without a probing request.
- **The screen** ([terraform-docs.ts](../../../web/src/app/views/packages/terraform-docs.ts),
  [Q-TF-83](#q-tf-83--one-column-the-index-or-a-page-each-with-its-address)): the tab **Documentation**, first, only when the version
  announces a set. The index is one column that grows the page; from 12 pages on a filter by name stands above it. A page has its own
  address, `?tab=documentation&doc=<kind>/<slug>`, with a link back to the index.
- **The search** finds a provider version by the name a configuration writes one of its resources or data sources by (`aws_s3_bucket`
  for the page `resources/s3_bucket` of `hashicorp/aws`), whole and in any case, in the package list and the suggestions, for a caller who
  may read its wiki ([Q-TF-82](#q-tf-82--the-search-finds-a-provider-by-a-resources-name-for-a-reader-of-its-documentation),
  [api-and-ui.md](../api-and-ui.md) R-API-029).
- **At a Bastion** the index and its pages travel in the public catalogue while its switch `docs` is on and the wiki is public, and its
  search finds a provider by a resource of its newest version's index ([bastion.md](../bastion.md) R-BAS-124, R-BAS-125, Q-BAS-584,
  Q-BAS-585).

Acceptance criteria:

- The reader's layouts, every refusal, the cut and the ignored count with a fixture the real tool made; the grouping of the index
  (unit).
- A publish with documentation answers the index and a page, also on a replica of role `api`; one without answers none; a broken archive
  answers `422` and stores nothing; delete and reindex carry the set (integration area `terraformlocal`); a virtual repository reads its
  member's set (`terraformvirtual`).
- The tab, the index, the filter and a page (web unit); both schemes, wide and narrow, English and German (renders).

- **Built** (TF-PDOC): [providerdocs](../../../internal/formats/terraform/providerdocs) (the reader, the front matter, the callouts, the
  index), the part in [provider_files.go](../../../internal/formats/terraform/provider_files.go) and
  [provider_upload.go](../../../internal/formats/terraform/provider_upload.go), the set's write in
  [hooks.go](../../../internal/formats/terraform/hooks.go) and [docs.go](../../../internal/formatdata/terraform/docs.go), migration
  `00236_terraform_provider_docs.sql`, the operations in [terraform_docs.go](../../../internal/api/v1/terraform_docs.go), the tab in
  [terraform-docs.ts](../../../web/src/app/views/packages/terraform-docs.ts). Fixture: the `docs/` of hashicorp/terraform-provider-null
  v3.2.4, generated by `tfplugindocs` ([testdata](../../../internal/formats/terraform/providerdocs/testdata/README.md)). Unit:
  `TestR_TF_023_*` of `providerdocs`, `TestR_TF_023_APublishCarriesItsDocumentation`, `TestR_TF_023_TheTrashKeepsTheDocumentation` and the
  kit's wiki check (check 15) over a publish with documentation; web: `terraform-docs-model.spec.ts` and the cases `R-TF-023` of
  `package-version.spec.ts`; integration: `TestR_TF_023_AProviderVersionShowsItsDocumentation` (`terraformlocal`) and `memberDocs`
  (`terraformvirtual`).
- **Built** (RS-30): the search by a resource's name, `FindWiki` of [view_wiki.go](../../../internal/formats/terraform/view_wiki.go) over
  [docfind.go](../../../internal/formatdata/terraform/docfind.go) and migration `00272_terraform_doc_names.sql`. Unit:
  `TestR_API_029_ASearchTextIsReadAsAResourcesName` and the kit's case `WikiSearch` (check 15); integration: the case `R-API-029` of
  `TestR_TF_023_AProviderVersionShowsItsDocumentation` (`terraformlocal`).

### R-TF-024 · A remote fetches its provider's documentation
Priority: **P2** · Covers: quader-only

Status: **Built** (FC-31) for the OpenTofu Registry; registry.terraform.io's terms forbid the fetch
([Q-TF-94](#q-tf-94--no-documentation-is-fetched-from-registryterraformio-a-remote-of-the-opentofu-registry-fetches-it)).

A remote that filled a provider version (R-TF-016) fetches the documentation its upstream serves and keeps it in R-TF-023's shape, with
`source` `registry`; the tab and the operations are R-TF-023's.

```mermaid
flowchart LR
  Z["zip stored<br/>(commitMirrorZip)"] -->|"origin registry.opentofu.org,<br/>set not complete"| J["job terraform-provider-docs<br/>queue index, coalesced per version"]
  J --> I["GET api.opentofu.org/…/v&lt;ver&gt;/index.json"]
  I -- "incompatible_license, blocked" --> W["nothing stored"]
  I -- entries --> H["tf_doc_sets: source registry,<br/>listed, licence"]
  H --> P["GET …/&lt;kind&gt;s/&lt;name&gt;.md<br/>one at a time, 50 ms apart"]
  P -- "batch of 50" --> T["tf_doc_pages, pages"]
  P -- "404, error page" --> L["listed - 1,<br/>not_served + page"]
  J -- "attempts ran out, set in part" --> R["task describe<br/>(daily, at most 5 without progress)"]
  R --> J
```

- **Which remotes** ([Q-TF-94](#q-tf-94--no-documentation-is-fetched-from-registryterraformio-a-remote-of-the-opentofu-registry-fetches-it)):
  a provider whose origin hostname is `registry.opentofu.org`, through the remote's background requests to `api.opentofu.org`, which the
  OpenTofu Registry's preset lists as an extra host (R-TF-018) and which gets no credential. A remote whose extra hosts lack it, or
  whose egress rules refuse it, fetches nothing; the job fails at once, without retries.
- **What is copied** ([Q-TF-95](#q-tf-95--a-version-is-copied-only-under-an-osi-approved-licence-and-its-licence-is-kept-and-shown)):
  nothing of a version whose index says `incompatible_license` or that the registry blocks; for any other the index's entries in the
  screen's order (overview, guides, resources, data sources, functions), each a page of R-TF-023 with the index's title, subcategory and
  description and the page's Markdown after its front matter; and the compatible licences' SPDX names with the first one's `https` link.
- **When and how** ([Q-TF-96](#q-tf-96--the-whole-set-in-one-job-after-the-first-zip-one-request-at-a-time-resumed-from-the-pages-it-holds)):
  a job of the queue `index`, enqueued in the transaction that stores each zip of the version unless its set is complete, never on the
  install's path. One request at a time, 50 ms apart, as a background request of the remote: the offline switch, the outbound proxy,
  the egress rules, the background share (R-REPO-055) and the waits of a rate-limit answer (R-REPO-054) apply. Pages are written 50 at a
  time; a failed attempt keeps them and the queue's next attempt (five, 2^n seconds apart) asks only for the rest. A server's failure, a
  transport failure and a rate limit are retried; any other refusal fails the job with the pages kept.
- **A set left in part is completed without another zip**
  ([Q-TF-116](#q-tf-116--a-set-left-in-part-is-taken-up-by-the-task-describe-at-most-five-times-without-progress)): the task `describe`
  queues the fetch of every set that holds fewer pages than it lists (up to 5,000) and whose job is not queued or running, at most five
  times without a run adding a page.
- **Bounds:** 5,000 pages of a version (Q-TF-79), the index's further entries counted in `listed` and never fetched; the index at 8 MiB,
  a page's answer at 2 MiB, its Markdown cut at 500 KB (`truncated`); the outbound client's own limits; 30 minutes an attempt.
- **What is shown.** The tab of R-TF-023 with "Taken from the upstream registry" and the licence linked; a set that holds fewer pages
  than its index lists (`pages < listed`) says how many it holds of how many and reads its index again by itself until it is complete
  (R-UI-213). A set whose fetch stopped (`fetchStopped`: it holds the 5,000 pages a set holds, or its five take-ups are spent and no
  fetch is queued or running) says in one sentence that it stays incomplete and is not read again by itself
  ([Q-TF-118](#q-tf-118--a-set-whose-fetch-stopped-says-so-and-the-screen-stops-reading-it-again)). A page the upstream does not serve (`404`, the registry's error page) is not in the
  index, not counted in `listed` and not asked for again, so `listed` never rises during a later run
  ([Q-TF-117](#q-tf-117--a-page-the-upstream-does-not-serve-is-kept-as-such-and-never-asked-for-again)).
- **Patterns.** A remote's include and exclude patterns decide which versions are filled (R-TF-019), and so which are fetched.
- **A virtual repository** shows the set of the member its route takes for the version
  ([Q-TF-98](#q-tf-98--a-virtual-repositorys-set-is-the-one-of-the-member-its-route-takes)).

Acceptance criteria:

- The index is read in the screen's order, bounded at 5,000 entries, and a withheld version lists nothing; the page and index requests
  ask the right addresses with their bounds; an error page is not served, a server's failure is retried, another refusal is not (unit).
- A remote of the OpenTofu Registry fetches a provider version's documentation after its zip: every page, the licence, `listed`; a set
  whose pages fail in part says so, and the queue's next attempt completes it, asking only for the missing pages and never again for a
  page not served; a set whose job failed is taken up by the task `describe`, not once its five take-ups without progress are spent
  (integration area `terraformremote`, against the stub's documentation host).
- The task's selection reads the sets in part only, and the search by a resource's name reads the pages through the index
  `tf_doc_pages_names` (integration area `postgres`, plans of 1,000 seeded pages).
- The licence and the notice of a set fetched in part, and the index read again until the set is complete; a set whose fetch stopped
  says so and is not read again (web unit); both schemes, wide and narrow, English and German (renders
  `package-version-terraform-provider-docs-fetched`, its steps `partial` and `stopped`).

- **Built** (FC-31): the reader in [fetch.go](../../../internal/formats/terraform/providerdocs/fetch.go), the job in
  [docs_fetch.go](../../../internal/formatdata/terraform/docs_fetch.go) and [docs.go](../../../internal/formatdata/terraform/docs.go)
  (`QueueProviderDocs`), the enqueue in `commitMirrorZip` of [mirror_handlers.go](../../../internal/formats/terraform/mirror_handlers.go),
  the preset's extra host in [format.go](../../../internal/formats/terraform/format.go), migration `00273_terraform_registry_docs.sql`
  (`listed`, `license`, `license_url`), the stub's documentation host in [docs.go](../../../test/terraformstub/docs.go). Unit:
  `TestR_TF_024_*` of `providerdocs`; web: the cases `R-TF-024` of `package-version.spec.ts`; integration:
  `TestR_TF_024_ARemoteFetchesItsProvidersDocumentation` (`terraformremote`).
- **Built** (LO-53): migration `00285_terraform_doc_resume.sql` (`not_served`, `resumes`), `ResumePort` in
  [docs.go](../../../internal/formatdata/terraform/docs.go) as an entry of the task `describe`
  ([wire_remote_describe.go](../../../internal/app/wire_remote_describe.go)), `TerraformDocSetsToResume` and `TerraformDocNotServed` in
  [terraform.sql](../../../internal/meta/postgres/queries/terraform.sql); the search by a resource's name takes the type from the last
  segment of the provider's address, so a remote's set (`<hostname>/<namespace>/<type>`) is found as a published one is, and reads the
  pages first, through `tf_doc_pages_names`, in a materialized step: its generic plan had started at the repositories and read every
  page of each for each of its packages (measured on 1,000 pages)
  ([terraform_docfind.sql](../../../internal/meta/postgres/queries/terraform_docfind.sql)). Integration:
  `TestR_TF_024_ARemoteFetchesItsProvidersDocumentation` (`terraformremote`),
  `TestR_TF_024_TheDocumentationStatementsReadTheirIndexes` (`postgres`).
- **Built** (LO-53, Q-TF-118): `fetchStopped` of `TerraformProviderDocIndex` ([openapi.yaml](../../../api/openapi.yaml)), read by
  `TerraformDocSet` ([terraform.sql](../../../internal/meta/postgres/queries/terraform.sql)); the notice and the end of the live reads in
  [terraform-docs.ts](../../../web/src/app/views/packages/terraform-docs.ts). Web: the case `R-TF-024 a set whose fetch stopped …` of
  `package-version.spec.ts`; integration: `TestR_TF_024_ARemoteFetchesItsProvidersDocumentation` reads `fetchStopped`.

## Test plan

Each behaviour once, at the cheapest tier that shows it (CLAUDE.md, "Tests stay runnable"). Estimated seconds are [I] until the
packages measure them; payloads are bytes to kilobytes.

| Tier | What | Data | Seconds [I] |
|---|---|---|---|
| Unit, `internal/formats/terraform` | grammars, route table, documents, archive and zip validation, a module's README, views, inputs and outputs (R-TF-022), the HCL read's bounds and its fuzz target (Q-TF-90), multipart, `h1:`, `SHA256SUMS`, location translation, snippets; the kit (`formattest.Run`) and the fuzz target of `Match` | fixture archives of under 2 KB, a test key | 60 to 90 package seconds (mean of today's formats 88) |
| Unit, `internal/openpgp`, `internal/auth`, `internal/api/dispatch` | ECDSA generation, the signature read back, the grant, the bound-host paths | generated ECDSA keys, two RSA 3072 test keys in `testdata` | under 5 |
| Integration, `terraformlocal` (shard a) | publish, idempotence, conflicts, grants with a token and a CI token, delete, restore, reindex, rotation, a module's README | kilobytes | 60 to 90 |
| Integration, `terraformremote` (shard c) | fill and verification against `test/terraformstub` (stubkit), refusals, presets; a module at an HTTPS archive and one at a Git tag (`test/gitstub`) | the stub's two providers and four modules | 40 to 60 |
| Integration, `terraformvirtual` (shard d) | merge, winning key, mirror dispatch, upload | kilobytes | 20 to 40 |
| e2e `terraform` (its own leg) | Terraform 1.5.7, newest Terraform, newest OpenTofu: install of a module and a two-platform provider from the bound host, the key each names (Q-TF-38), a zip through a signed link and its altered bytes refused (R-STOR-071, about 6 s), each client at a refused download (R-LIM-039), the mirror and a remote module from the stub (TF-6, TF-7) | under 50 KB | about 1 to 2 minutes of tests in a leg of about 12 minutes |
| Renders | creation, setup, repository with key panel, module version with its README, its inputs and outputs and a submodule's, provider version | one module, one provider | at most 12 pairs |
| Unit, `providerdocs`; integration `terraformlocal`, `terraformvirtual` | the documentation's reader, index, publish, wiki rule, reindex, delete, virtual member (R-TF-023) | the null provider's `docs/` (6 KB), archives under 1 KB | under 1; 4.9 and 0.4 measured |
| Unit, `providerdocs`; integration `terraformremote` | the registry's index and pages, bounds, withheld versions (R-TF-024); a remote's fetch, a set in part, its completion by the queue and by the task `describe` (Q-TF-116, Q-TF-117) | index and pages under 2 KiB; the stub's two providers, 6 pages | 0.2 to 0.3 package; 5.3 to 7.7 measured before LO-53 |
| Integration `postgres` | the plans of the task's selection and of the search by a resource's name, and what each reads (R-TF-024, Q-TF-82) | 1,000 seeded pages of about 100 B | about 1 [I] |

- The tiny provider is a zip of a shell script named `terraform-provider-inventory_v0.3.0` per platform: `init` verifies and unpacks it
  but does not run it (`TestTerraformProviders`).
- `test/terraformstub` serves discovery, the module and provider protocols, release files under a second host name, a codeload route,
  HTTPS archives and a Git host (`test/gitstub`, the smallest server of Git's smart HTTP protocol version 2) from fixtures, with a
  counting mode; it is built on `test/stubkit` like the other formats' stubs.

## Catalog coverage

Every entry of the catalog page, with what this page does. "Phase A" and "Phase B" name the plan's phases; "Not offered" means Quader
decided against it.

<details>
<summary>PKG-TF-001 to PKG-TF-023</summary>

| Entry | Decision | Where |
|---|---|---|
| PKG-TF-001 Registry repositories | Phase A (local), phase B (remote, virtual); one repository holds both kinds, no registry type | R-TF-001, Q-TF-1 |
| PKG-TF-002 OpenTofu clients | Phase A; tested with the newest OpenTofu; the mirror snippet routes every provider of `tofu` through the remote | R-TF-001, R-TF-012 |
| PKG-TF-004 Module layout and deploy | Phase A as `PUT upload/modules/…` with a zip or tar.gz archive; the catalog's path `<version>.zip` is not offered | R-TF-004, Q-TF-6 |
| PKG-TF-005 Module addresses | Phase A through a bound host; the repository key is never folded into the namespace | R-TF-002, R-TF-005, Q-TF-2 |
| PKG-TF-006 Module source host override | Phase B as Quader's archive for every location it fetches (GitHub, HTTPS archives, Git over HTTPS), always on; no switch | R-TF-017, Q-TF-12, Q-TF-100 |
| PKG-TF-007 Provider registry protocol | Phase A | R-TF-007 |
| PKG-TF-008 Provider network mirror | Phase B for remotes | R-TF-015 |
| PKG-TF-009 Provider package layout and deploy | Phase A as one multipart request per version | R-TF-006, Q-TF-7 |
| PKG-TF-010 Provider signing key | Phase A: generated by Quader per repository; rotation and import phase B (TF-9) | R-TF-008, R-TF-021, Q-TF-8, Q-TF-58 |
| PKG-TF-011 Remote repositories | Phase B with one URL and presets; the catalog's three URLs are not needed (the extra hosts of a preset) | R-TF-015 to R-TF-018 |
| PKG-TF-012 Token-authenticated upstreams | Phase B as the remote's bearer credential | R-TF-018 |
| PKG-TF-013 Include and exclude patterns | Phase B | R-TF-019 |
| PKG-TF-014 Virtual repositories | Phase B | R-TF-020 |
| PKG-TF-015 Recalculate index | Phase A as the reindex of R-REPO-016 | R-TF-011 |
| PKG-TF-016 Interactive login | Built: `terraform login` and `tofu login` through `login.v1` and the approval page | R-TF-002, R-TF-009, Q-TF-91 |
| PKG-TF-017 Manually configured token | Phase A, `TF_TOKEN_<host>` and the `credentials` block | R-TF-009, R-TF-012 |
| PKG-TF-023 Companion CLI | Not offered: Quader has no companion CLI; `curl` publishes | Q-TF-18 |

</details>

## Changes to other pages

[endpoints.md](../endpoints.md) is changed with this page (R-EP-021, Q-EP-100, Q-EP-101, the Terraform rows of R-EP-007). Every other
change is made by the package that builds its mechanism, in the same change as its code, because several blocks are held equal to the
code by tests; the decision IDs below are reserved for those edits:

| Page | Change | Package | Decision |
|---|---|---|---|
| [README.md](../README.md) | Pages table: the row of this page (made with this page) | — | Q-TF-1 |
| [architecture.md](../architecture.md) | R-ARCH-003: the tree lines of `internal/formats/terraform` and `internal/formatdata/terraform`; R-ARCH-008: the facts' bound-host paths, the route's grant declaration and the setup's `<package-leaf>`, with their ADRs | TF-1, TF-2, TF-3, TF-5 | Q-EP-100, Q-EP-101, Q-TF-36 |
| [identity-and-authentication.md](../identity-and-authentication.md) | R-AUTH-001: the download grant as a credential source on declaring routes | TF-2 | Q-EP-100 |
| [authorization.md](../authorization.md) | R-AUTHZ-007: the Terraform action table; R-AUTHZ-009: the virtual gate of discovery and of the mirror | TF-3, TF-8 | Q-AUTHZ-440 |
| [repositories-and-proxy.md](../repositories-and-proxy.md) | R-REPO-009: the creation hook that generates the key; R-REPO-010: the bound host of the read; R-REPO-024: the presets; R-REPO-065: the format's probes | TF-4, TF-5, TF-6 | Q-REPO-520, Q-REPO-533 |
| [signatures.md](../signatures.md) | R-SIG-002: the Terraform row (OpenPGP over `SHA256SUMS`, roles `registry` and `publisher`); R-SIG-063: what the gate judges | TF-4 | Q-SIG-440 |
| [ci-federation.md](../ci-federation.md) | R-CI-027: `format=terraform` | TF-5 | Q-TF-10 |
| [vulnerability-scanning.md](../vulnerability-scanning.md) | R-VULN-038: a module's `required_version` as the runtimes `terraform` and `opentofu`; R-VULN-003: no ecosystem | TF-3, FC-29 | Q-TF-16, Q-TF-17 |
| [storage.md](../storage.md) | R-STOR-071: the format's rows, `terraform.provider.zip` declares | TF-4, FC-26 | Q-TF-86 |
| [operations-and-observability.md](../operations-and-observability.md) | R-OPS-049: `DownloadUnitFile`; the audit events of a publish and of a key | TF-4, TF-6 | — |
| [backup-and-restore.md](../backup-and-restore.md) | R-BAK-004: the format's tables; R-BAK-008: the remote's purger | TF-3, TF-6 | — |
| [api-and-ui.md](../api-and-ui.md) | None: the signing-key panel and its read operation, the setup templates and the guide are R-TF-008, R-TF-012 and R-TF-013 of this page | TF-4, TF-5 | — |

## Deferred

| What | Why |
|---|---|
| OpenTofu's `packages` and `use_registry_credentials` in the download answer | Optional; Terraform does not read them |
| A binding made at run time in the administration | `host_roots` is Helm configuration today (R-EP-006); a second registry needs a values change and a rollout |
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
  registries announce no digest, beyond a location's own `checksum=sha256:` and a Git commit's object ids, whose SHA-1 detects a collision attack. No module location outside
  Quader ever reaches a client: a location Quader does not fetch refuses the version (Q-TF-100). The gaps are on the security page
  ([H-2965](../../security/terraform.md#h-2965--a-remote-module-is-cached-as-its-first-fetch-with-nothing-to-verify-it-against)).
- **Documentation.** The archive is untrusted input, read by the bounded reader; its Markdown is rendered by the README renderer and is
  wiki content (R-TF-023, [security page](../../security/terraform.md)).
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

### Q-TF-9 · A generated key is ECDSA on P-256

Status: **Decided by the development agent on 2026-12-25** (package SRL-TFKEY-1, SR-118) — selected from the options below; it stands
until the owner objects. It replaces RSA 3072, chosen before ECDSA was compared. Built: `GenerateECDSA` of
[secret.go](../../../internal/openpgp/secret.go), `newKeyMaterial` of [keys.go](../../../internal/formatdata/terraform/keys.go),
[00359_terraform_key_algorithms.sql](../../../internal/meta/postgres/migrations/00359_terraform_key_algorithms.sql).

Context: Quader uses RSA only where an ecosystem forces it. The oldest supported client decides, and the library of Terraform up to 1.5
reads ECDSA on P-256, P-384 and P-521 as well as RSA, but no EdDSA.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) ECDSA on P-256, version 4 (chosen) | A generator beside `openpgp.Generate`; RSA stays for imports | Every supported client reads it (the one-off program and the e2e set `terraform`); shorter signatures; a repository's creation no longer waits up to a second for a key | A provider published to HashiCorp's own registry needs another key, since that registry takes RSA and DSA only |
| (b) RSA 3072 | As before | Sound, and named by the publishing page | Nothing forces it here; slow to generate |
| (c) EdDSALegacy, Quader's default for Debian | `openpgp.Generate` as it is | One kind of key for every format | Terraform 1.5 cannot read algorithm 22 |

**Choice:** (a). A key that exists stays as it is; a rotation from an RSA key signs with each key's own algorithm. **Applied in the
spec:** R-TF-008, R-TF-021, Q-TF-58.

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

### Q-TF-12 · A GitHub location becomes a cached archive

Status: **Decided by the development agent** (TF-7) — selected from the options below; it stands until the owner objects. What it left
to the client, every other location, the owner's rule of 2026-12-15 forbids: those are fetched by Quader or refused since LO-110
([Q-TF-100](#q-tf-100--no-location-outside-quader-reaches-a-client-an-https-archive-is-fetched-and-stored)).

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) Translate `git::https://github.com/<o>/<r>?ref=<ref>` to a cached codeload archive (chosen); TF-7 answered other locations unchanged | The public registries' modules are GitHub sources (the sample read) | About a day in TF-7 | The common case is cached and needs no Git on the runner | Other sources bypassed Quader until Q-TF-100 |
| (b) Run Git in Quader for every Git location | A Git client in the fill | A Git dependency, its sandbox | Covers every Git host | Executes a foreign protocol on untrusted input inside Quader; Q-TF-102 takes Git's fetch alone, without `git` |
| (c) Answer every location unchanged | No archive of remotes | None | Simplest | No caching of modules at all; against the owner's rule |

**Choice:** (a).

**Applied in the spec:** R-TF-017.

### Q-TF-13 · registry.terraform.io is a pull-through preset with its terms and no mirror

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) Preset, `pullThrough` only, the terms named on the form (chosen) | Caching what the installation's users fetch | A sentence and a mode rule | The owner's rule offers the well-known upstreams; a cache of fetched versions is not a copy of a significant portion | The terms' text of 2025-05-28 was read for FC-31 ([Q-TF-94](#q-tf-94--no-documentation-is-fetched-from-registryterraformio-a-remote-of-the-opentofu-registry-fetches-it)) |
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

### Q-TF-16 · A module's required_version declares its runtime, read with hashicorp/hcl

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. **Revised on
2026-12-14** (FC-29, [ADR-548](../../decisions.md#adr-548--a-terraform-modules-tf-files-are-read-with-hashicorphcl-bounded-and-without-evaluation)):
the inputs and outputs table needed the parser anyway, so option (b) costs the cap nothing more.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) The format's row of R-VULN-038 names no runtime, with the reason (chosen until FC-29) | No end-of-life cap | None | A module's `required_version` is HCL and judges either CLI; a provider declares protocols only | No grade cap for a module that runs only on an ended release |
| (b) Parse `required_version` with hashicorp/hcl and map it to `terraform` and `opentofu` of endoflife.date (chosen) | A new dependency and two products | About a day | The cap | A new parser of untrusted input for a cap |

**Choice:** (b). The constraints of the root's `required_version` (several blocks joined with ", ") are one need of each runtime; a
constraint go-version does not read declares none. A module is at its end of life when no supported release of Terraform nor of
OpenTofu meets it (Q-VULN-304: every need at its end of life); a constraint wholly below a product's oldest line is at that product's end
of life without a day, so `~> 1.5.0`, which no OpenTofu release meets, is capped by Terraform 1.5's end
([Q-VULN-378](../vulnerability-scanning.md#q-vuln-378--a-range-below-its-runtimes-oldest-line-is-at-its-end-of-life)). The
format is not scanned (Q-TF-17): the end of life stands beside N/A.

**Applied in the spec:** R-TF-004, R-TF-022; vulnerability-scanning.md R-VULN-038 (FC-29).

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

**Choice:** (b). The provisioning pipeline's snippet ([terraform-provider.md](../terraform-provider.md) R-TFP-012) shows the backend
block with the bucket as a placeholder.

**Applied in the spec:** R-TFP-012.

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
| (c) `terraform login` | The login protocol | `login.v1` and an OAuth client | No token handled by hand | Not offered in this phase; offered since FC-30 as a fold beside the variable ([Q-TF-93](#q-tf-93--the-setup-offers-the-clients-login-of-the-host-as-a-fold-beside-the-variable)) |

**Choice:** (a). Without a bound host the shell's snippet says how an operator binds one, and the snippets of the module and of `init`
are left out; the publish needs no bound host and stays.

**Rationale:** a snippet that works when pasted: the variable is read per process and leaves nothing behind, the block is the documented
way for a port, and the shell expands the token because the file cannot.

**Applied in the spec:** R-TF-009, R-TF-012; [setup.go](../../../internal/formats/terraform/setup.go), ADR-346.

### Q-TF-36 · A provider's local name is the last segment of its address, written by a placeholder of the core

Status: **Decided by the development agent** (TF-5) — selected from the options below; it stands until the owner objects.

A provider's requirement names it twice: by its address (`<host>/acme/inventory`) and by the local name the configuration's
`required_providers` keys it by, which is by convention its type, the address's last segment (`inventory`). The setup data does not
carry the package: the API writes the reader's package, or the template's example, into the rendered snippet after the render
(`<package>`, R-ARCH-008).

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) A placeholder of the core, `<package-leaf>`, which the API replaces with the last segment of what it writes for `<package>` (chosen) | `formats.SetupPackageLeafRef` beside `SetupPackageRef`, one replacement, marked on the page as `<package>` is; kit check 8 refuses an install template that writes it without placing `<package>` | One constant, a line of the frozen contract, a kit check, the amendment of ADR-346 | The snippet is right for every provider the page is asked about; any format whose client names a package by its last segment can use it | An addition to the contract of every format |
| (b) A template function of the setup data | `{{leaf .Package}}` | A field and a function | No new placeholder | The template is rendered without the package, which the API writes afterwards, so the function has nothing to read |
| (c) The example's local name fixed in the template | `inventory = { … }` | None | Nothing to build | Wrong for every other provider: the reader renames it, and a configuration that keeps it holds a misleading name |

**Choice:** (a).

**Rationale:** the API already writes the package after the render, so the leaf is written at the same point from the same value, and a
snippet pasted unchanged is right for the provider it was asked about.

**Applied in the spec:** R-TF-012; [architecture.md](../architecture.md) R-ARCH-008,
[ADR-346](../../decisions.md#adr-346--the-setup-data-names-the-host-bound-to-the-repository-and-the-templates-name-a-hosts-token-variable)
(amended on 2026-12-11); [setup.go](../../../internal/formats/setup.go), [setup_snippets.go](../../../internal/api/v1/setup_snippets.go),
[checks.go](../../../internal/formats/formattest/checks.go).

### Q-TF-37 · The set's case of the download limits has a repository and a bound host of its own

Status: **Decided by the development agent** (TF-5) — selected from the options below; it stands until the owner objects.

The case of R-LIM-039 puts a rule on a repository that refuses its clients' downloads. A module address names the host of its registry,
so a client reads a repository only on a host bound to it.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) A third name of the default endpoint, `tf-limits.quader.localhost`, bound to `e2e/terraform-limits` (chosen) | The name of Q-TF-34 again: the additional base URL, the Ingress and its TLS hosts, the edge certificate, `hostRoots`, the pods' `hostAliases` | One name in each of five places; one repository more in the set's fixture | The rule never meets another case; a rule an aborted run left goes with its repository at the next run | One more name in the dev values |
| (b) The rule on `e2e/terraform`, after the other cases, removed at the end | No new host | None | Nothing to configure | The cases depend on their order; an aborted run leaves a rule that refuses the next run's installs until the repository is made again |
| (c) A refusal shown with `curl` | The client's message is not shown | None | Nothing to configure | R-LIM-039 asks for what each client prints, which is the manual's table |

**Choice:** (a). The case is the download's (a byte figure of one byte an hour after a document). The request figure R-LIM-039 names
beside it is not a case of the set: its rule would need a repository and so a bound host of its own again, and what the clients do at a
refused document is not measured.

**Rationale:** a case that changes what a repository answers gets a repository of its own (as the cases of the other formats do), and a
repository of this format needs a host to be read.

**Applied in the spec:** R-TF-014; the manual's table of the clients ([usage-and-limits.md](../../manual/use/usage-and-limits.md#what-your-client-shows));
[deploy/dev/values-dev.yaml](../../../deploy/dev/values-dev.yaml),
[deploy/dev/pki.yaml](../../../deploy/dev/pki.yaml), [deploy/dev/terraform-clients.yaml](../../../deploy/dev/terraform-clients.yaml),
[deploy/dev/lib.sh](../../../deploy/dev/lib.sh).

### Q-TF-38 · The e2e set proves the clients' verification by the key they name, not by an altered signature

Status: **Decided by the development agent** (TF-5) — selected from the options below; it stands until the owner objects.

R-TF-007 asked that a `SHA256SUMS.sig` altered in the bucket make each client fail. Quader serves the signature it made and stored; no
route of the API writes it, and the publisher's signature is kept below `publisher/` and never served. An object altered in the bucket is
read through the download check of R-STOR-013, which holds back the last 64 KiB until the digest matches: a signature of a few hundred
bytes is held back whole, so the client receives a cut-off transfer and Quader marks the blob `corrupt` before any client reads a
signature.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) Alter the object in the bucket and run each client | A Job of the AWS CLI with the bucket's credentials writes other bytes of the same length; three `init` | About 20 to 30 s and a Job image in the leg | The criterion as written | Each client fails on the cut-off transfer, never on the signature: the case repeats `TestDownloadVerificationOnTheStore` of the integration area `blob` (R-STOR-013) and shows nothing of the signature |
| (b) Each client names the repository's key ID, and the signature's own checks stay at the cheaper tiers (chosen) | Terraform prints `(self-signed, key ID …)` and OpenTofu `(signed, key ID …)` only after the signature verified with the key of the download answer; the unit and the integration tests of R-TF-008 verify the served signature over the served `SHA256SUMS` | None beyond the provider cases | The clients' verification of Quader's signature is shown by each client; Quader's part of a refusal (its download check) is tested once, where it is cheapest | A client's refusal of a bad signature, which is the client's own behaviour, is not run |
| (c) Turn the download check off for the set | `storage.download.verify: false` in the set's values | A profile of its own | The clients would read the altered bytes | Tests a configuration the dev profile does not run, in a leg of its own |

**Choice:** (b). The altered object belongs to the declaration of a client digest on the zip route: that declaration turns Quader's
check off for the route, and its case is the one that needs a client's refusal. *Applied on 2026-12-14 (FC-26): `terraform.provider.zip`
declares, and `TestTerraform_R_STOR_071_ClientsCheckALink` alters a zip behind a link, which each client must refuse
([Q-TF-86](#q-tf-86--a-providers-zip-is-a-route-of-its-own-the-one-that-declares-a-client-digest)).*

**Rationale:** the owner's rule "Tests stay runnable" (2026-11-20): a behaviour once, at the cheapest tier that shows it. That a
client prints the key ID only after the check is derived from the clients' installers (they authenticate the package before they report
its signer), not from a run with a bad signature.

**Applied in the spec:** R-TF-007, R-TF-014, [Test plan](#test-plan).

### Q-TF-55 · A signature of a later key is a row of its own, served under a name with the key ID

Status: **Decided by the development agent** (TF-9) — selected from the options below; it stands until the owner objects.

A rotation needs a second signature of a stored `SHA256SUMS`, by the next key, while the first stays valid for the clients that read the
answer before the promotion. The publish stores its signature as the item `…_SHA256SUMS.sig`, and a version is immutable.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) A row in `tf_signatures` per version and key, served at `…_SHA256SUMS.<KEY ID>.sig` (chosen) | The answer names the keyed URL when the primary key has a row; the item of the publish stays | One table, one route variant | No stored file changes; a promotion and a removal are a delete of rows in the key change's transaction; the cascade follows a version and a key | Two places hold signatures of one version |
| (b) Overwrite the item `…_SHA256SUMS.sig` at the promotion | One signature per version, always at the canonical name | A blob write per version in the promotion | One place | A version's stored file changes, a client between the read of the answer and the fetch gets a signature of the other key, and the promotion becomes a long job |
| (c) A second item per version | `…_SHA256SUMS.<KEY ID>.sig` as a stored file | A blob write per version and key | The file layer holds everything | Trash, restore and purge must follow keys; a removed next key leaves files behind |

**Choice:** (a). **Rationale:** the stored files of a version stay as its publish left them (R-TF-003), and a key change stays one
transaction. **Applied in the spec:** R-TF-021, R-TF-007 (the keyed signature route).

### Q-TF-56 · A publish during the overlap signs with both keys and is refused if the keys changed meanwhile

Status: **Decided by the development agent** (TF-9) — selected from the options below; it stands until the owner objects.

A version published while the job `terraform-resign` runs is not in its walk, or is past its cursor. It must carry the next key's
signature, or the promotion would wait for a job that never signs it.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) The publish signs with every key that signs now and checks at its commit that they are still the ones (chosen) | `Sign` opens primary and next; the commit share-locks the keys and answers `409` "send it again" when they differ | Two signatures per publish during an overlap | The promotion's count is exact; no version slips between job and promotion | A publish that meets a key change is refused once |
| (b) The promotion queues another job for what is missing | The job runs again until the count is zero | A loop of jobs | No refusal | The promotion has no point at which it is sure; a steady publisher keeps it waiting |

**Choice:** (a). **Rationale:** the key change and the publish meet at one lock, so the count the promotion reads is the truth at its
commit. **Applied in the spec:** R-TF-021, R-TF-010.

### Q-TF-57 · The reindex rebuilds a provider version only from files that prove it

Status: **Decided by the development agent** (TF-9) — selected from the options below; it stands until the owner objects.

R-TF-011 asked that a provider version whose rendered `SHA256SUMS` differs from its signed bytes be signed again with the primary key.
That signs whatever the bucket holds: a zip changed in the bucket would get a fresh signature from Quader.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) Write a version only when its stored `SHA256SUMS` is what the zips' digests render and its signature verifies under a key of the repository (chosen) | Retired keys count, the verifying key becomes `signed_by`; anything else is skipped and counted | One small read and a verification per version | Quader never signs what it did not check at the publish; a lost row comes back exactly | A version whose files were damaged stays out until someone looks |
| (b) Render and sign again with the primary key | As the requirement was written | A signature per version | Every version comes back | Turns a changed bucket into a signed release |

**Choice:** (a), with one addition: a proven version that lacks the signature of a key that signs now gets it, as `terraform-resign`
gives it. **Applied in the spec:** R-TF-011.

### Q-TF-58 · An imported key is an ECDSA key, or an RSA key of 3072 bits or more, that Quader has never held

Status: **Decided by the development agent** (TF-9; the algorithms on 2026-12-25, package SRL-TFKEY-1, SR-118) — selected from the
options below; it stands until the owner objects.

An operator who signs providers with a key of their own (a key the clients' documentation names, a key of a former registry) imports it.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) The import rules of `openpgp.ParseSecret` for provider keys (`openpgp.ProviderKeys`: ECDSA on P-256, P-384 or P-521, or RSA from 3072 bits), as the next key of a rotation; a fingerprint any Terraform repository holds in any state is `409` `terraform_key_in_use` (chosen) | The key goes through the overlap and the job like a generated one; a retired key never comes back | None beyond the parse | One way in for every key; only what every supported client reads (Q-TF-9); the RSA key an operator publishes with elsewhere stays usable; erasing a retired key means something | An imported key cannot be the first key |
| (b) Any algorithm the parser takes | Ed25519 too | None | One rule for every format | Terraform up to 1.5 reads no EdDSA (Q-TF-9) |
| (c) An import as the first key at creation | A creation body with a key | A second creation path | One step less | Two paths to test; the creation flow gains an expert field (CLAUDE.md, plain path first) |

**Choice:** (a). **Applied in the spec:** R-TF-008, R-TF-021.

### Q-TF-59 · The promotion waits until the next key has signed every live version

Status: **Decided by the development agent** (TF-9) — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) `409` `terraform_resign_incomplete` while a live version lacks the next key's signature (chosen) | The count is a query of the promotion's transaction; the panel shows it and offers the job | None | After the promotion every answer names the new key; the retired key's private half can be erased at once | A promotion waits for the job |
| (b) Promote at once; versions without the new signature keep naming the old key | The old key stays `primary`-like for some versions | None | No wait | Two keys in the answers for an unbounded time; the old private key cannot be erased |

**Choice:** (a). A version in the trash is not counted; its restore signs it with the keys that sign now.
**Applied in the spec:** R-TF-021.

**Revised on 2026-12-15** (LO-133): the restore had queued the reindex, so a version restored after the promotion was served under its
publish's retired key until the job ran, and one restored during the overlap held the promotion at `409` `terraform_resign_incomplete`.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) Sign in the restore's transaction as the copy signs (chosen) | The `SHA256SUMS` rendered from the digests the version's attributes name, checked against the live files' digests, signed with the keys that sign now; an unproven version queues the reindex | One signature per key and restored version; one read of the version's items | The answer names the primary key when the restore answers; the promotion never waits for a restored version | A restore races a change of the keys: it then queues the reindex |
| (b) An after-commit step | The signing after the restore's commit, narrowed to the restored versions and bounded | A step outside the transaction, its own failure path | None here: nothing is read from the blobs that would need a bound | A window in which the answer names the old key |
| (c) Keep the queued reindex | Unchanged | A walk of the whole repository per restore | No new code | The answer names a retired key until the job ran; the overlap's promotion waits |

**Choice:** (a). **Applied in the spec:** R-TF-021.

### Q-TF-42 · A remote's documents live 600 s and a missing version 300 s

Status: **Decided by the development agent** (TF-6) — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) 600 s for the discovery document, version lists and download answers, 300 s for a path the upstream does not have (chosen) | The format's `DefaultMetadataTTLSeconds` and `DefaultNotFoundTTLSeconds`, editable per remote | Two values | A provider's versions change rarely and a download answer of a version never; a new release shows within ten minutes; an `init` of many providers asks the upstream once per version | A release is visible up to ten minutes late |
| (b) The platform's defaults | Nothing declared | None | One rule for every format | The platform's default revalidates the version lists more often than a registry's release rhythm needs |

**Choice:** (a). **Rationale:** a version is immutable once listed, and the remote's stale entry is served while the upstream is down
(R-REPO-024), so a longer period costs freshness only for a new release. **Applied in the spec:** R-TF-018.

### Q-TF-43 · The probe of the mirror is a HEAD of a zip

Status: **Decided by the development agent** (TF-6) — selected from the options below; it stands until the owner objects.

R-TF-016 named the download answer as the probe. The network mirror has no download answer: a client reads `index.json`, then
`<version>.json`, then the zip of its platform.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) A `HEAD` of a zip starts its background download (chosen) | `Probes` names the route `terraform.mirror.archive` with `HEAD` | One declaration | The one request of the mirror that asks after a file without fetching it; the platform's probe answers it as for every format (R-REPO-065) | A client's `GET` of `<version>.json` starts nothing |
| (b) `<version>.json` starts the download of every platform | A probe of a document | A probe of a document, which no format has | `init` gets every platform cached | A client asks for the document on every `init`: each would fetch every platform's zip, several megabytes per provider and platform |

**Choice:** (a). **Applied in the spec:** R-TF-016.

### Q-TF-44 · A remote answers service discovery with an empty document until it serves modules

Status: **Decided by the development agent** (TF-6) — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) The discovery route serves every class; a remote's document is `{}` until TF-7 adds `modules.v1` (chosen) | `servicesOf` of [handlers.go](../../../internal/formats/terraform/handlers.go) names the protocols a class serves | None | A client that reads the host of a bound remote learns that it serves no registry protocol, and TF-7 adds one member | A document that names nothing |
| (b) The route stays local until TF-7 | 405 on a remote | None | Nothing served that says nothing | TF-7 changes the route's classes and the kit's fixtures again |

**Choice:** (a). A remote never names `providers.v1`: its providers keep their origin address and come through the mirror (R-TF-015).
**Applied in the spec:** R-TF-002, R-TF-015.

### Q-TF-45 · A remote's setup writes the mirror block, and the templates name their classes

Status: **Decided by the development agent** (TF-6) — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) `SetupTemplate.Classes`, as `GuideSection.Classes`; the remote's templates write `provider_installation` and the credentials block of the mirror's host with its port (chosen) | A field and `formats.SetupTemplatesOf` in the core, the function `hostport`; the API renders a repository's templates of its class | An addition to the contract ([ADR-351](../../decisions.md#adr-351--setup-templates-name-the-classes-they-are-for-and-a-template-reads-a-urls-host-with-its-port)) | A remote's page shows what installs through it and no publish; a local one shows no mirror | One more field every format may set |
| (b) Every template on every class, a comment naming the class | As Debian's remote snippet | None | No change of the core | A local repository's page shows a mirror it does not serve, and a remote's a publish it refuses |
| (c) `TF_TOKEN_<host>` for the mirror's host | The variable of R-TF-009 | None | The same form as the local class | The mirror's host is the main host, usually with a port in a development setup, which no variable names |

**Choice:** (a). **Applied in the spec:** R-TF-012; [architecture.md](../architecture.md) R-ARCH-008.

### Q-TF-46 · No preset offers the mirror mode yet

Status: **Decided by the development agent** (TF-6) — selected from the options below; it stands until the owner objects.

R-TF-018 gave the OpenTofu Registry the modes `pullThrough` and `mirror`. A mirror mode lists every provider of the upstream; the
provider registry protocol has no list of providers (the registry's own search API is not part of it), and the format declares no
lister.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) Both presets `pullThrough` only, until a lister of an upstream's providers is designed (chosen) | No `MirrorLister` | None | Nothing offered that cannot list | The OpenTofu Registry is not copied whole |
| (b) A lister over the OpenTofu Registry's search API | An API outside the protocol | A client of a second API, per preset | Parity with other formats' mirror mode | Bound to one registry; any other upstream of the format has none |

**Choice:** (a). **Applied in the spec:** R-TF-018.

### Q-TF-60 · A GitHub repository at one ref is translated, also with a subdirectory

Status: **Decided by the development agent** (TF-7, revised to (b) on 2026-12-14 by FC-27) — selected from the options below; it stands
until the owner objects.

An upstream's location is a go-getter address. Quader serves a version itself only when what it serves is the tree the client would have
fetched from the location.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) `git::https://github.com/<o>/<r>[.git]?ref=<ref>` and the shorthand `github.com/<o>/<r>[.git]?ref=<ref>`, nothing else (TF-7's choice) | Every other form was answered unchanged (before Q-TF-100) | A table of forms | Every translated location names one tree at one ref; the sample answers of both public registries are this form | A module in a subdirectory of a GitHub repository bypassed Quader |
| (b) Also a subdirectory, answered as `archive.tar.gz//<dir>?<grant>` of the whole archive stored without its top directory (Q-TF-61) (chosen) | The clients split `//<dir>` off, fetch the archive with the grant and descend into `<dir>` | A second e2e case per client | Covers monorepos; a module's `../` source inside the repository resolves as without Quader | The README stored was the repository's (H-3632, closed by Q-TF-89) |
| (c) Also no `ref`, as the default branch | `codeload…/tar.gz/HEAD` | Small | Covers unpinned locations | The first fetch fixes a moving branch for every later install (H-2965 at its worst) |

**Choice:** (b), on 2026-12-14. TF-7 chose (a) because (b) rested on what no client run had shown: whether a registry module's
`X-Terraform-Get` of `archive.tar.gz//<dir>?<grant>` sends the grant and descends into `<dir>`. Q-TF-61's case answered that the same
day: both clients split the subdirectory off before the query, sent the grant and looked for the directory as written (they failed only
on the glob `*`, which the registry path does not expand). The forms are those of Terraform's `detectGitHub` and OpenTofu's GitHub
detector, read on 2026-12-14: the shorthand's path below the repository and the part after `//` are the subdirectory, joined; go-getter's
own detector without OpenTofu's query wrapper escapes the `?` of `github.com/<o>/<r>/<dir>?ref=…`, the two current clients do not.

**Rationale:** the translation must never change what a configuration installs. A clone holds the repository's links and an unpacked
archive none, so the stored archive holds copies in their places
([Q-TF-121](#q-tf-121--a-link-of-a-modules-repository-is-stored-as-a-copy-of-what-it-names)). The archive is stored
whole, not cut to `<dir>`, because a module of a monorepo commonly sources its siblings by `../`, which a cut archive would lose; the client descends as it does from GitHub.
Since Q-TF-100 every other GitHub form (a parameter beside `ref`, no `ref` as in (c), a port, a ref outside codeload's path grammar) is
fetched over Git ([Q-TF-102](#q-tf-102--quader-fetches-a-git-location-over-smart-http-with-a-client-of-its-own)), and a subdirectory the
clients would clean or expand (`a/`, `a/../b`, a glob) is refused.

**Applied in the spec:** R-TF-017. Code: `parseGitHubLocation`, `withDirectory` of
[module_location.go](../../../internal/formats/terraform/module_location.go), `remoteModuleLocation` of
[remote_module_handlers.go](../../../internal/formats/terraform/remote_module_handlers.go), `ownArchive` of
[virtual_handlers.go](../../../internal/formats/terraform/virtual_handlers.go).

### Q-TF-61 · The archive is stored without GitHub's top directory

Status: **Decided by the development agent** (TF-7) — selected from the options below; it stands until the owner objects.

R-TF-017 left open whether the download answer can name the archive's top directory by the glob `//*`, with (b) as the fallback. The
e2e case answered it: with `archive.tar.gz//*?<grant>` both the newest Terraform and the newest OpenTofu fetched the archive with the
grant and then failed with `Cannot find directory "*" in module ".terraform/modules/network"` (2026-12-11). A registry module's
subdirectory is joined to the unpacked package as written; only a module source written directly in a configuration expands a glob, which
a local run of Terraform 1.17.3 with `http://…/archive.tar.gz//*?qdr_sig=…` showed the same day (it installed, and both requests carried
the query).

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) Store codeload's bytes; answer `archive.tar.gz//*?<grant>` | go-getter would take the one directory `*` matches | None beyond a check | The stored bytes are the upstream's | Fails with both clients: the registry path expands no glob |
| (b) Rewrite the archive without its top directory as it arrives (chosen) | `AcceptResponse` puts a streaming rewrite around codeload's body; the archive's root is the module's | A tar rewrite in the fill, another digest than codeload's | The answer is the local repository's form, without a subdirectory; every entry passes the upload's checks on the way | Quader stores bytes nobody served, a rewrite of untrusted input bounded as an upload is |
| (c) Answer the top directory by name, `//<repo>-<ref>` | Exact | The name is known only after the fetch (a tag `v1.2.0` becomes `<repo>-1.2.0`) | The upstream's bytes | The answer would wait for the archive |

**Choice:** (b). The rewrite keeps each entry's mode (a script of a module keeps its executable bit) and writes every time as the Unix
epoch, so the same archive gives the same stored bytes. The rewritten archive has no announced length, so the engine holds the client's
answer until the item is stored: a refused archive is a `502`, never a cut transfer. Since
[Q-TF-121](#q-tf-121--a-link-of-a-modules-repository-is-stored-as-a-copy-of-what-it-names) up to 64 MiB of the
upstream's compressed bytes are kept while they pass, for a second pass when the archive holds a link.

**Applied in the spec:** R-TF-017.

### Q-TF-62 · The download answer is stored as a document of its own, and a held archive needs no upstream

Status: **Decided by the development agent** (TF-7) — selected from the options below; it stands until the owner objects.

The registry.terraform.io answer is a `204` whose location is a header; the remote engine stores bodies.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) `AcceptResponse` turns either answer into `{"location":…}`, stored at `modules/<ns>/<name>/<system>/<version>/location` and revalidated as metadata; a version whose archive the remote holds is answered from the store (chosen) | One document per version; the version route stays volatile | Small | Both registries' forms are one stored shape; an install of a held version works with the upstream down | A passed-through location is served from the stored answer for the metadata period, and asked for again only when it refuses the fetch (Q-TF-15410) |
| (b) Ask the upstream on every download answer | No stored answer | None | A signed location is always fresh | Every `init` needs the upstream; nothing is served offline |

**Choice:** (a). Since LO-2 (2026-12-15) a held archive also needs no stored answer: its subdirectory is a property of the archive
([Q-TF-99](#q-tf-99--a-held-module-archive-carries-its-subdirectory)).

**Applied in the spec:** R-TF-017.

### Q-TF-63 · checksumPolicy require refuses a module archive

Status: **Decided by the development agent** (TF-7) — selected from the options below; it stands until the owner objects.

No registry announces a digest of a module, so the remote engine has none to hold the archive to.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) The engine's rule as for every format: `require` refuses an artifact without an announced strong digest, a module archive among them (chosen) | A remote with `require` serves providers and passes no module archive (`502`) | None | The policy means what it says | A team that wants modules sets `verify-if-available` |
| (b) Exempt module archives from `require` | Modules pass unverified | A format exception in the engine | Modules work under `require` | The policy silently admits what it promised to refuse |
| (c) Refuse `require` on a Terraform remote | `notApplicable` at the setting | A validation rule | No surprise at the fill | Takes `require` from the providers, which announce SHA-256 |

**Choice:** (a). The manual's guide of a remote says so.

**Applied in the spec:** R-TF-017.

### Q-TF-64 · A remote's patterns refuse a module as its delivery rules do

Status: **Decided by the development agent** (TF-7) — selected from the options below; it stands until the owner objects.

R-TF-019 said a refused name answers `404`; a remote has no include and exclude lists, its delivery rules take their place (R-CUR-002).

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) The delivery refusal of R-CUR-003: `403`, `Cache-Control: no-store`, the rule's reason; a refused version left out of the list (chosen) | As every format's remote | None | One behaviour across formats; the reader learns which rule refused | A client prints a `403`, not "no such module" |
| (b) `404` as R-TF-019 wrote | A format exception | A second refusal path | Hides the module's existence | Contradicts R-CUR-003; the kit's delivery check would need an exception |

**Choice:** (a).

**Applied in the spec:** R-TF-019.

### Q-TF-65 · The PAX global header of git archive is passed over

Status: **Decided by the development agent** (TF-7) — selected from the options below; it stands until the owner objects.

`git archive`, and with it every archive codeload.github.com serves, writes a PAX global header (type `g`, the commit in its comment)
before the first entry. Quader's bounded tar reader refused every entry type but a file, a directory and a contained link.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) An option `GlobalHeaders` of the bounded reader passes over a global header, counted against the entries and never handed out; the module rewrite uses it (chosen) | Every other reader keeps refusing it | An option and a test | GitHub's archives are read; no other format's rule changes | A second reader of GitHub archives must ask for it |
| (b) Pass over global headers in every reader | One rule | None | Simpler | Changes what every format admits, without a case that needs it |

**Choice:** (a). The stub's codeload archives carry the header too, so the integration and the e2e cases read the form GitHub serves.
Since LO-110 the check of an HTTPS archive asks for it as well: a forge's archive of a tag (GitLab's `/-/archive/<tag>/…`) is written by
`git archive`, and go-getter passes the header over when it unpacks (`decompress_tar.go` of v1.8.10), so the stored archive keeps it as
served. An uploaded archive still refuses it.

Narrowed on 2026-12-24 by [Q-ARCH-1599](../architecture.md#q-arch-1599--a-pax-global-header-is-passed-over-only-as-git-archive-writes-it):
the option passes over the archive's first header with the comment alone, and refuses every other global header.

**Applied in the spec:** R-TF-017.

### Q-TF-67 · The first member is the first in the resolution order, local members first

Status: **Decided by the development agent** (TF-8) — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) The resolution order of R-REPO-019: local members, then remote members, each in member order (chosen) | The engine's per-version source rule (tier, position) | None | One order for the lists, the download answers and the archives; a remote member never takes a version a local member holds | A remote listed first does not win a version a later local member holds |
| (b) The members' list order alone | A source rule of the format's own | A merge and a walk apart from the engine's | The literal reading of "in their order" | The engine's archive tier walks locals first, so a module's list and its archive could come from different members |

**Choice:** (a). **Applied in the spec:** R-TF-020.

### Q-TF-68 · The mirror serves a local provider for a host the request's endpoint binds

Status: **Decided by the development agent** (TF-8) — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) `host_roots` of the endpoint the request came through, read by the new `EndpointFacts.HostRoot` (chosen) | The binding a client's address names | One field of the format contract (ADR-355) | The provider's address `<host>/<ns>/<type>` names the local provider exactly where the clients reach it by that host | A host bound on another endpoint does not count |
| (b) Any endpoint's binding of the host | A lookup over every endpoint | The same field over the whole configuration | Fewer 404s | An endpoint that does not bind the host would serve under it what its own clients cannot address |

**Choice:** (a). **Applied in the spec:** R-TF-020.

### Q-TF-69 · A virtual repository answers through its members' own handlers

Status: **Decided by the development agent** (TF-8) — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) Merge the members' protocol answers; a version's answer is its member's handler's on a request derived for it, with the virtual repository's addresses (chosen) | The pattern of OCI's virtual reads (R-OCI-027) | Rewriting the URLs of an answer | A remote member that serves modules (TF-7) joins with its answer at the same path, no change of the merge; every decision names the virtual repository as the addressed one | An answer is read twice in memory |
| (b) Render the virtual repository's answers from the members' rows | The format reads the rows itself | A reader per class | One pass | A remote's rows are not its answer; TF-7 would need the merge changed |

**Choice:** (a). **Applied in the spec:** R-TF-020. Corrected by TF-8b: a remote member's stored document is its upstream's list, not
its answer, so `Merge` adds the versions the remote holds and drops those its delivery rules refuse; the download answer is rewritten
only where it names the member's own archive.

### Q-TF-70 · A module's README is read once, when the version is stored

Status: **Decided by the development agent** (TF-DOC) — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) Read in the pass that checks the archive at the publish and the fill, and by the reindex; stored as two columns of `tf_versions` (chosen) | The README is a fact of the version, like its digest | One migration, one pass of the reindex over the stored archives | A page read costs one row; the bounds and the refusals of the archive's reader hold once; the columns go with the version's row (trash, delete, backup) | A version stored before needs the reindex (Q-TF-72) |
| (b) Read from the stored archive on every README read | The view opens the archive through ranged reads | A reader in the view, no migration | Every version has its README at once | A tar.gz is read from its start on every page view; a damaged archive is found on a read, not at the store |
| (c) A table of its own beside `tf_versions` | `tf_readmes (version_id, file, text)` | One migration, one more join | Lists never touch the text | Two rows to keep in step for one fact; the conditional column of the README read keeps the text out of lists already |

**Choice:** (a). The view reads the text only for the README read (`ViewRows` with `readme`); the version's details carry
`hasReadme` alone. **Applied in the spec:** R-TF-022, R-TF-004, R-TF-011, R-TF-013, R-TF-017.

### Q-TF-71 · A README is cut at 64 KiB and never refuses a version

Status: **Decided by the development agent** (TF-DOC) — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) Helm's ranking of the spellings at the module's root; the first 64 KiB as valid UTF-8; a README that cannot be read stores the version without one (chosen) | The README is display text beside a module that is valid without it | None beyond the reader | The bound of npm's README column (migration 00016); a damaged README costs the README, not the module the client installs | A README longer than 64 KiB ends mid-text |
| (b) Refuse an archive whose README cannot be read | The README is checked like the configuration files | None | One rule for every entry | A module Terraform installs is refused for its documentation |
| (c) No bound | The whole file | None | Nothing cut | A README of an archive's expanded size is read into memory and into a row |

**Choice:** (a). A README that fails the archive's own checks (a CRC, a bound of the entry) is none; the archive itself is still
refused by R-TF-004's rules. **Applied in the spec:** R-TF-022.

### Q-TF-72 · A version stored before gets its README from the reindex

Status: **Decided by the development agent** (TF-DOC) — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) The reindex reads the README of every stored archive; nothing else fills it (chosen) | The reindex of a repository (R-REPO-016) fills it | One pass over each archive in the reindex | One mechanism, the one that rebuilds the rows from the stored items anyway; no migration reads blobs | A version shows no README until its repository is reindexed |
| (b) A data migration that reads every archive | Every installation fills its READMEs at the upgrade | A migration with blob reads | Every version has its README after the upgrade | A migration that depends on the blob store; Quader has no installation that needs it (pre-alpha) |
| (c) Read on the first README read and store it | A lazy fill | A write on a read path | No job to start | A read that writes; the replica of the role `api` would write rows |

**Choice:** (a). **Applied in the spec:** R-TF-022, R-TF-011.

### Q-TF-76 · The documentation is one tar.gz part of the publish

Status: **Decided by the development agent** (TF-PDOC) — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) `terraform-provider-<type>_<version>_docs.tar.gz`, tar.gz only (chosen) | One part named in the release's naming | One reader | `tar -czf … docs` is on every runner; the reader of the module archives is the same kind; the stored file is read again by the reindex | A zip-only toolchain packs with tar |
| (b) zip and tar.gz | Two names | Two readers, two refusal sets | Either tool | Twice the untrusted surface for one folder |
| (c) The Markdown files as parts of their own | No archive | A part per page, hundreds for a large provider | No archive | Multipart of thousands of parts; no layout |

**Choice:** (a). **Applied in the spec:** R-TF-006, R-TF-023.

### Q-TF-77 · The legacy layout is read when docs holds no page

Status: **Decided by the development agent** (TF-PDOC) — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) Read `website/docs/` (`r/`, `d/`, `guides/`, `functions/`, `*.html.markdown`, `*.html.md`) when `docs/` holds no page (chosen) | The registries' order | Two folder maps in one reader | A provider that never moved (hashicorp/aws) publishes as it is | Two layouts in one archive: `docs/` wins, the other's files count as ignored |
| (b) `docs/` only | One layout | — | Smaller | The largest providers keep the legacy layout |

**Choice:** (a). **Applied in the spec:** R-TF-023.

### Q-TF-78 · The set is a head row and a row per page, whatever its source

Status: **Decided by the development agent** (TF-PDOC) — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) `tf_doc_sets` (source, counts) and `tf_doc_pages` (kind, slug, title, subcategory, description, body), kinds the registries' categories (chosen) | Rows keyed by the version, cascading from `tf_versions` | One table more than (b) | A page is one indexed read; the index reads no body; a remote writes the same rows with `source` `registry` | Bodies in the database: about 1 KB to 500 KB a page |
| (b) Keep the archive only and read a page out of it | No rows | Every read unpacks | No duplicate | A remote has no archive; a read of a page reads the archive |
| (c) One JSON document per version | One row | Small | One write | A page read loads the whole set (aws: tens of MB) |

**Choice:** (a). **Applied in the spec:** R-TF-023, R-TF-024.

### Q-TF-79 · The bounds are those of the largest provider and the registry's cut

Status: **Decided by the development agent** (TF-PDOC) — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) 64 MiB uploaded, 10,000 entries, 5,000 pages, 16 MiB a file, 64 MiB of Markdown, depth 16; a page cut at 500 KB (chosen) | hashicorp/aws 6.75.0 has 2,786 pages (registry.terraform.io, 2026-12-11) | — | Room for the largest provider; the cut is the registries' | A larger set is refused, not cut |
| (b) Cut the set at a page count | Keep the first pages | — | Never refuses | An index that silently lacks pages |

**Choice:** (a). **Applied in the spec:** R-TF-023.

### Q-TF-80 · A re-publish is the same version only with the same documentation

Status: **Decided by the development agent** (TF-PDOC) — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) `200` when the zips and the archive's SHA-256 (attribute `docs`) are the same, or both have none; else `409` `terraform_version_exists` (chosen) | The documentation is part of the sealed version | One attribute | Immutable like the zips; a retry of the same release passes | Documentation cannot be added to a published version |
| (b) Ignore the archive on a re-publish | — | — | A retry without docs passes | The stored set differs from what the request sent |

**Choice:** (a). **Applied in the spec:** R-TF-006, R-TF-023.

### Q-TF-81 · The documentation is wiki content

Status: **Decided by the development agent** (TF-PDOC) — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) Wiki content: the operations `x-quader-part: wiki`, `metadata.providerDocs` a wiki member, the format's fact `Wiki` (chosen) | R-AUTHZ-034's rule for documentation | None: the core's check | One rule for every format's documentation; a repository with a private wiki keeps it private | A reader of the version who may not read the wiki sees no tab |
| (b) The version's read permission | Readable with the artifacts | — | Simpler | A second rule beside R-AUTHZ-034 |

**Choice:** (a). The wiki's visibility is at most the artifacts' (R-AUTHZ-034), so a reader of a public repository reads both unless
its wiki was set lower. **Applied in the spec:** R-TF-023.

### Q-TF-82 · The search finds a provider by a resource's name for a reader of its documentation

Status: **Decided by the development agent** (TF-PDOC) — selected from the options below; it stands until the owner objects. Revised on
2026-12-14 (RS-30): (a) waited for the core's search to intersect with the wiki permission, which `formats.ViewWikiFinder` now does
([api-and-ui.md](../api-and-ui.md) Q-API-568), so (c) is chosen. **Built.**

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) Not built | The package search finds a provider by its name, as before | — | No leak | `aws_s3_bucket` does not find hashicorp/aws |
| (b) The view adapter's `Find` matches the slugs | One query | Small | Found by a resource | `Find`'s answer is intersected with what the caller may read, not with the wiki: a name of a private wiki would find its version (R-AUTHZ-034) |
| (c) `FindWiki` matches a resource's or a data source's whole name, `<type>_<slug>` or a slug that carries the prefix, by the index `tf_doc_pages_names` (chosen) | One query by two slugs | An index on the pages' slug | Found by the name a configuration writes, only by a reader of the wiki; a text that is no such name asks nothing | A part of a name (`aws_s3`) finds nothing |

**Choice:** (c). The name is matched whole: a prefix such as `aws_` names every resource of a provider in every version and would cross
the search's bound. Functions, guides and the overview are not matched. **Applied in the spec:** R-TF-023.

### Q-TF-83 · One column: the index or a page, each with its address

Status: **Decided by the development agent** (TF-PDOC) — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) The index grows the page; a page replaces it, addressed by `doc=<kind>/<slug>` (chosen) | One column | — | One scrollbar (R-UI-215) for an index of thousands of pages; every page a link | The index is one step away while a page is read |
| (b) The two panes of Ansible's documentation | A tree beside the page | — | The tree stays in view | The tree pane scrolls by itself |

**Choice:** (a). **Applied in the spec:** R-TF-023.

### Q-TF-84 · A copied provider version is signed with the target's keys, every signature a row

Status: **Decided by the development agent** on 2026-12-14 (package M8-11) — selected from the options below; it stands until the owner
objects. **Built.**

Context: a publish signs the rendered `SHA256SUMS` with the repository's primary key and stores that signature as the generated item
`…_SHA256SUMS.sig`; a later key's signature is a row of `tf_signatures` (Q-TF-55). A copy links items to the same blobs and writes no
byte (R-STOR-019), and the source's signature verifies only under the source's key, which the target's `signing-key.asc` does not serve.

| Option | For | Against |
|---|---|---|
| (a) Every signature of every version a row, the publish's too; `SHA256SUMS` and `.sig` ordinary items or gone | One place for signatures; the contract's `Companion.Generated` could go | The rows go with `tf_versions` (`ON DELETE CASCADE`): a version whose rows are lost loses its only proof, and the reindex that rebuilds a published version from its files today could not |
| (b) The publish as it is; the copy leaves the `.sig` out, signs the copied `SHA256SUMS` with the target's keys and stores every signature as a row, `signed_by` the target's primary key (chosen) | No byte written; the target vouches only for bytes it checked (the copied `SHA256SUMS` must be what the copied zips' digests render); the publish and the reindex of a published version are unchanged | A copied version's proof is a row, lost with its version's rows (H-3549 on the security page); `ServedKey` and the promotion learn that a signer's signature may be a row |
| (c) The copy writes a new `.sig` item with the target's signature | One shape for every version | A copy that writes a blob; the engine has no seam for a format's new item in a copy |

**Choice:** (b). The download answer names a keyed URL for a copied version, since its signer's signature is a row; the promotion keeps
the row of each version's signer; `Companion.Generated` stays in the contract. **Applied in the spec:** R-TF-011, R-TF-021. Code:
`copied.store` and `VersionClosure` of [copy.go](../../../internal/formats/terraform/copy.go), the queries `TerraformServedKey`,
`TerraformDeleteSignaturesBut` and `TerraformSignerSignature`. Tests: `TestR_TF_011_ACopiedProviderVersionIsSignedWithTheTargetsKey`
(integration), kit check 31.

### Q-TF-85 · A move leaves a tombstone and the publish's signature file in the source

Status: **Decided by the development agent** on 2026-12-14 (package M8-11) — selected from the options below; it stands until the owner
objects. **Built.**

Context: a move is the copy and the source's removal with the reason `move` (ADR-480); the source's removal hook tombstones a removed
number (R-TF-003). The copy leaves the publish's `.sig` out (Q-TF-84), so the move does not take it.

| Option | For | Against |
|---|---|---|
| (a) The tombstone as for every removal, the `.sig` left as a file of no version (chosen) | One removal rule; clients that cached the version never see other bytes under its number | A move back is refused (`terraform_version_deleted`); the source shows one file of a removed version until it is deleted |
| (b) The removal hook cascades the `.sig` on a move | The source's folder is empty | A cascade that only one reason runs breaks [storage.md](../storage.md) Q-STOR-744, which kit check 9 holds |
| (c) No tombstone on a move | A move back works | A pinned number in the source could later name other bytes |

**Choice:** (a), as NuGet decides it ([nuget.md](nuget.md) R-NUGET-006). **Applied in the spec:** R-TF-011.

### Q-TF-86 · A provider's zip is a route of its own, the one that declares a client digest

Status: **Decided by the development agent** (FC-26) — selected from the options below; it stands until the owner objects.

R-STOR-071 declares per route, and `terraform.provider.file` served the zip, `SHA256SUMS` and its signatures. The clients compare a zip
with `shasum` and its line of `SHA256SUMS`; nothing they know before the request covers `SHA256SUMS` or a signature by a digest, and a
rotation's signature (`…SHA256SUMS.<KEY ID>.sig`) is written from its row, not through `Items().Serve`, which kit check 20 refuses.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) The zip on `terraform.provider.zip`, which declares; `SHA256SUMS` and its signatures stay on `terraform.provider.file` (chosen) | Two routes of one template, told apart by the file's kind | One route and a matcher's flag | The declaration says exactly what holds; the largest file of a version may go by a link | One more route name in the metrics and the limits |
| (b) Declare on `terraform.provider.file` | Every file of the route may go by a link | None | One route | `SHA256SUMS` and its signature would leave Quader's check for a signature R-STOR-071 does not count as a digest; the rotation's signature fails kit check 20 |
| (c) Declare nothing | Every provider file streams through Quader | None | No case | The largest file of a version never goes by a link though its clients check it |

**Choice:** (a). **Rationale:** R-STOR-071's rule that a route declares only what every client checks of every answer it serves; the
zip is the one file of a version with that check, and the bulk of its bytes. **Applied in the spec:** R-TF-007, storage.md R-STOR-071.

### Q-TF-87 · A virtual repository's archive address names the member whose download answer named it

Status: **Decided by the development agent** (FC-24) — selected from the options below; it stands until the owner objects. **Built.**

A module has no digest a client checks (no lock-file entry, no announced hash), so the archive must come from the member whose download
answer the client followed. The download answer and the archive are two requests; between them the engine's tiers served any member's
cached copy first (R-REPO-019 step 6), a later remote's among them (H-3049, closed).

```
download ──▶ first member that answers (tf-first) ──▶ X-Terraform-Get: <virtual>/…/archive.tar.gz?qdr_member=<tag of tf-first>&<grant>
archive  ──▶ plan admits that member?    ──yes──▶ tf-first's own archive handler (its cache, else its upstream)
                                         └─no───▶ 404
```

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) The member in a query parameter `qdr_member` of the archive address, by its tag ([Q-EP-44290](../endpoints.md#q-ep-44290--an-answer-names-a-member-of-a-virtual-repository-by-a-tag-of-its-row-id)), served by that member's own handler (chosen) | The address carries the decision of the download answer | A parameter and a lookup in the plan | No new route; the plan still decides, so a changed parameter reaches only a member the caller may read through the virtual repository; the clients keep a query as they keep the grant's | The grant does not cover the parameter (R-EP-021 signs the path), so its holder may pick another admitted member for himself |
| (b) The member as a path segment of a route of its own | The grant covers it | A route, its pattern and its declaration | Tamper-evident | A path segment that is no part of the package's path: patterns, the decision's subject and the route table learn it |
| (c) Walk the members again at the archive, as the download did | No change of the address | A download walk per archive | The client's address stays as it was | A member that failed or was published to between the two requests changes the answer; the walk asks a remote's upstream once more |

**Choice:** (a). **Rationale:** the plan, not the parameter, decides what may be read, so signing it buys nothing a reader could not
already fetch; what matters is that the client following the answer gets that member's bytes. An address without the parameter, or
with the tag of a member the plan does not admit (a claim or pin rule written since), answers 404 and the client asks the download answer again.
**Applied in the spec:** R-TF-020. Code: `archiveLocation`, `virtualArchive` of
[virtual_handlers.go](../../../internal/formats/terraform/virtual_handlers.go).

### Q-TF-91 · login.v1 announces the client terraform-cli, the ports 10000 to 10010 and the two endpoints on the host asked

Status: **Decided by the development agent on 2026-12-14**, building package FC-30 — selected from the options below; it stands until the
owner objects. Where it is offered follows since 2026-12-26 the rule of
[Q-AUTH-3980](../identity-and-authentication.md#q-auth-3980--an-endpoint-offers-a-browser-login-where-it-takes-its-token-and-the-logins-start-then-needs-no-credential): the
endpoint must also name a page and take the token unbound. Built: `loginOf` of [handlers.go](../../../internal/formats/terraform/handlers.go), the constants of
[clilogin/code.go](../../../internal/auth/clilogin/code.go).

Both clients read `client`, `grant_types`, `authz`, `token` and `ports` of `login.v1`, resolve the two URLs against the discovery URL, need
ports of 1024 and above, and listen on a free port of the range for the redirect (their `internal/command/login.go`; the login protocol).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `client: terraform-cli`, `grant_types: ["authz_code"]`, the paths `/api/v1/auth/code/authorize` and `/api/v1/auth/code/token`, `ports: [10000, 10010]`; offered where the endpoint's configured surface has `api`, it takes `pat` tokens and the request is no Bastion's forward (chosen) | The values HCP Terraform announces; paths relative to the host asked | A person who knows the protocol recognises them; the client stays on the host it was given; a host that cannot complete the login announces none | A machine that uses all eleven ports for something else cannot log in |
| (b) Absolute URLs on `server.base_url` | The endpoints on the main address | The approval page's host | The client would leave the host it was given for a second name and certificate |
| (c) The protocol's defaults (no `ports`) | The clients pick any port from 1024 | Shortest document | The redirect check would have to take every port (Q-AUTH-690) |

**Choice:** (a). **Applied in the spec:** R-TF-002, R-TF-009, [identity-and-authentication.md](../identity-and-authentication.md) R-AUTH-036.

### Q-TF-92 · An anonymous caller who may not read the repository gets login.v1 alone

Status: **Decided by the development agent on 2026-12-14**, building package FC-30 — selected from the options below; it stands until the
owner objects. Built: `discovery` of [handlers.go](../../../internal/formats/terraform/handlers.go), `AnswersAnonymous` of
[route.go](../../../internal/formats/route.go) and [dispatcher.go](../../../internal/api/dispatch/dispatcher.go).
[ADR-550](../../decisions.md#adr-550--the-format-contract-gains-a-route-an-anonymous-caller-may-reach-and-the-hosts-authorization-code-login).

`terraform login` reads the discovery document before it holds a token, and both clients take any answer but `200` and `404` as an error
(`svchost/disco`). The repositories people log in to are rarely public.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A refusal for want of a credential reaches the handler, which answers `{"login.v1":…}` alone (chosen) | The route flag `AnswersAnonymous` | The login starts on a private repository's host; a stranger learns only that the host offers a login, which the `401` told before; module and provider paths stay hidden | A change of the frozen contract |
| (b) The whole document to everyone | No check | Simplest | Names the service paths of a repository the caller may not read |
| (c) Keep the `401` | No change | — | `terraform login` stops with "Host does not support Terraform login" wherever it is needed |

**Choice:** (a). A hidden repository answers `404` and a signed-in caller without the right is refused before the handler, as before.
**Applied in the spec:** R-TF-002. **Narrowed** on 2026-12-24 by
[Q-ARCH-1602](../architecture.md#q-arch-1602--a-route-without-an-allowing-decision-answers-every-repository-name-alike-a-login-aside):
the refusal reaches the handler on a bound host alone. **Extended** on 2026-12-26 by
[Q-AUTH-3980](../identity-and-authentication.md#q-auth-3980--an-endpoint-offers-a-browser-login-where-it-takes-its-token-and-the-logins-start-then-needs-no-credential):
an endpoint that admits no anonymous request answers the same; and by
[Q-AUTH-13850](../identity-and-authentication.md#q-auth-13850--a-login-is-not-stopped-by-the-credential-it-replaces): a caller
whose token is refused gets the same answer, where the login is offered.

### Q-TF-93 · The setup offers the client's login of the host as a fold beside the variable

Status: **Decided by the development agent on 2026-12-14**, building package FC-30 — selected from the options below; it stands until the
owner objects. Built: `loginTemplate` of [setup.go](../../../internal/formats/terraform/setup.go), the caption in
[clients.ts](../../../web/src/app/features/setup/clients.ts).

The plain path of the setup page is one snippet per step (the owner's rule "simple by default", R-UI-067); the token step shows `TF_TOKEN_<host>` with
the other shells and the credentials block behind folds (Q-TF-35).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `terraform login <host>` as a snippet of its own behind the fold "With terraform login", only for a bound host whose repository needs a credential (chosen) | One fold more in the token step | The variable stays the plain path that works in a pipeline as on a laptop; a person who prefers the browser finds the login one click away | A person who would rather never handle a token sees the variable first |
| (b) The login as the plain path, the variable behind a fold | The login first | No token handled by hand | A pipeline cannot run the login; the CI snippet and the variable would part ways |
| (c) Only in the guide | No snippet | Nothing on the page changes | Not found where people set up the client |

**Choice:** (a). **Applied in the spec:** R-TF-012, Q-TF-35.

### Q-TF-35560 · The setup and the guide name the client's login where the host's endpoint offers it

Status: **Decided by the development agent on 2027-01-01** (package SRF-TFLOGINFOLD-1) — selected from the options below; it stands until
the owner objects.

Context: an endpoint offers the authorization code login (R-AUTH-036) where it names a page of the web interface, takes a personal token
bound to no endpoint and serves the management API. The discovery document of a bound host names the login by that condition (Q-TF-91), and
the address a setup shows may lie on another endpoint than the page's (Q-EP-64020).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The endpoint the shown address lies on decides, for the snippet and for the guide; a class's guide, which names no host, names the login (chosen) | the page and the discovery document say the same | a reader is shown only what the host answers | one field more in the data of a template |
| (b) The endpoint the page is read on decides | one look at the request | | the page's endpoint offers the login while the host's does not, in the common setup of a host of its own for clients |
| (c) The fold always stands, with a sentence that the host may not offer it | no condition | | the reader has to try |

**Choice:** (a). Without the login the variable and the `credentials` block stand as they are; neither needs it.

**Applied in the spec:** R-TF-012. Code: `codeLogin` of [clients_host.go](../../../internal/api/v1/clients_host.go).

### Q-TF-88 · A submodule and an example are views of the version, addressed by their directory

Status: **Decided by the development agent** (FC-28) — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) A row per view in `tf_module_views`, read in the pass that reads the root's README; the details name the views, one operation answers one (chosen) | `modules/<name>` and `examples/<name>` directly below the root | One migration, one table that goes with its version (cascade, copy, backup) | The address is the `//modules/<name>` a client writes; a list never carries a text; the bounds of Q-TF-71 hold per view | A version stored before needs the reindex |
| (b) Every README of the archive as a file tree | Any directory | A tree view | Nothing left out | A tree of a monorepo's every README; no name a client writes |
| (c) The views' texts in a JSON column of `tf_versions` | One row | No table | No join | Every version read carries up to 64 texts of 64 KiB unless every query leaves the column out |

**Choice:** (a). At most 64 views, the first in the archive's order; a directory without a README is no view.
**Applied in the spec:** R-TF-022, R-TF-013.

### Q-TF-89 · A remote's module of a subdirectory is documented from its own directory

Status: **Decided by the development agent** (FC-28) — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) The fill reads the stored download answer and takes its subdirectory as the module's root; without a stored answer it stores no README (chosen) | The download answer is fetched before the archive anyway (Q-TF-62), so the fill finds it in the cache | One read of a stored document at the fill | The README shown is the one the client's `//<dir>` descends to; nothing is guessed | An answer removed between the download's read and the fill (a purge in that moment) leaves the version without a README until the next fill |
| (b) Read the README at the root, as before | No change | None | Simple | The monorepo's text shown as the module's (H-3632) |
| (c) Store every README and pick at the read | The view decides | A view per directory | Changes nothing at the fill | The read must know the answer; a list shows the wrong one until it does |

**Choice:** (a). The fill records the root it read on the archive, which the download answer of the held version reads
([Q-TF-99](#q-tf-99--a-held-module-archive-carries-its-subdirectory)); H-3632 is closed. **Applied in the spec:** R-TF-017, R-TF-022.

### Q-TF-90 · The HCL read is bounded, reads the roots' .tf files and evaluates nothing

Status: **Decided by the development agent** (FC-29) — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) hashicorp/hcl's parser on the `.tf` files directly in the root and each view, guarded and bounded, nothing evaluated (chosen) | Types, defaults and constraints as source text, a description only as a literal | One leaf, one direct dependency already in the module graph | HCL's grammar read as Terraform reads it; nothing an author writes runs | A third party's parser of untrusted bytes in the replica |
| (b) A reader of our own for `variable` and `output` | A small grammar | About two days | Less code to trust | Heredocs, templates and nested braces are where a reader of our own goes wrong |
| (c) Every `.tf` and `.tf.json` of the archive, with the language's evaluation | What `terraform-config-inspect` reads | A second library | Complete | Evaluation of untrusted input; a monorepo's every directory |

**Choice:** (a). The bounds (R-ARCH-028), each a skip of the file with its reason, never a refusal of the version:

| Bound | Value |
|---|---|
| `.tf` files per directory | 64 |
| A file | 256 KiB |
| All `.tf` files of a version | 4 MiB |
| Nesting of brackets, templates and heredocs, as lexed before the parser | 64 |
| A run of unary operators | 64 |
| Conditionals, template directives per file | 256 each |
| Time of a version's read | 2 s |
| Inputs and outputs per directory; their text | 1,024; 512 KiB, each text cut at its own bound |
| Files named as skipped per directory | 16 |

A panic of the parser is recovered and skips the file. `.tf.json` and `.tofu` files are not read, nor an override file
(`override.tf`, `<name>_override.tf`), which Terraform merges into the other files' blocks.
**Applied in the spec:** R-TF-022, R-TF-004.

### Q-TF-94 · No documentation is fetched from registry.terraform.io; a remote of the OpenTofu Registry fetches it

Status: **Decided by the development agent on 2026-12-14**, building package FC-31 — selected from the options below; it stands until the
owner objects. Built: `SourceOf` of [fetch.go](../../../internal/formats/terraform/providerdocs/fetch.go).

registry.terraform.io's terms ([registry.terraform.io/terms](https://registry.terraform.io/terms), "Last updated: May 28, 2025", read
from the page's script bundle on 2026-12-14 [V]) say in RESTRICTIONS: "the use of manual or automated software, devices, or other
processes to “crawl,” “scrape,” or “spider” any portion of the Services is strictly prohibited", and in SERVICES CONTENT: "You may
download providers, modules, policy libraries and/or other Services or Content from this website solely for use with, or in support of,
HashiCorp Terraform" and "You shall not store any significant portion of any Content in any form." Its `robots.txt` disallows nothing
[V]; the terms decide, not the file. The OpenTofu Registry's documentation is served by a public, documented API (`api.opentofu.org`,
"OpenTofu Registry Docs API", MPL-2.0 [V]) under the Linux Foundation Projects' terms of use, which hold no clause on automated access
(Q-TF-95).

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) Only the OpenTofu Registry's remotes fetch documentation; registry.terraform.io's do not (chosen) | A job reads `api.opentofu.org` for a provider whose origin is `registry.opentofu.org` | One reader | Within both upstreams' terms; the OpenTofu Registry serves `hashicorp/*` too | A remote of registry.terraform.io shows no documentation |
| (b) Both, registry.terraform.io's v2 `provider-docs` too | One request per page on registry.terraform.io | A second reader | The documentation of every remote | An automated fetch of its pages is the crawl its terms prohibit, and a provider's set is a significant portion stored |
| (c) None | R-TF-024 not built | None | No term to read | The remotes of an upstream that allows it stay without documentation |

**Choice:** (a). The v2 reader of registry.terraform.io is not built; the facts of its API stay in the research table. A remote whose URL
is a mirror of either registry fetches by the provider's origin hostname, not by the remote's URL. **Applied in the spec:** R-TF-024.

### Q-TF-95 · A version is copied only under an OSI-approved licence, and its licence is kept and shown

Status: **Decided by the development agent on 2026-12-14**, building package FC-31 — selected from the options below; it stands until the
owner objects. Built: `ParseIndex` of [fetch.go](../../../internal/formats/terraform/providerdocs/fetch.go), migration
`00273_terraform_registry_docs.sql`, the licence on the tab.

The OpenTofu Registry's footer: "Documentation materials incorporate content licensed under the MPL-2.0 license from other authors. For
web site terms of use … see https://lfprojects.org/policies." [V]. The [Linux Foundation Projects' terms of use](https://lfprojects.org/policies/terms-of-use/)
(effective September 14, 2017) hold no clause on crawling or automated access; content is used under its own notices [V]. The index of a
version names the licences found in the provider's repository (`license[]`: `spdx`, `is_compatible`, `link`) and `incompatible_license`,
"no license was detected or at least one detected license is not OSI-approved" [V, `api.opentofu.org/openapi.yml`]; for such a version,
and for a provider the registry blocks, the registry's own scraper writes an index of one page "451 Unavailable for Legal Reasons"
(`opentofu/registry-ui`, [V]).

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) A version with `incompatible_license` or blocked stores nothing; any other keeps its compatible licences' SPDX and the first one's `https` link, shown beside the source (chosen) | Two columns of the set | One migration | The copy rests on the documentation's own licence, which the tab names as the MPL asks of a copy | A licence the registry did not detect withholds a set the author meant to share |
| (b) Copy every version | No check | None | Simple | A version the registry itself withholds would be copied from the upstream's error page |
| (c) Copy only MPL-2.0 | One SPDX | None | The licence the footer names | Other OSI licences (Apache-2.0, MIT) withheld for no reason |

**Choice:** (a). **Applied in the spec:** R-TF-024, R-TF-023 (the set's licence).

### Q-TF-96 · The whole set in one job after the first zip, one request at a time, resumed from the pages it holds

Status: **Decided by the development agent on 2026-12-14**, building package FC-31 — selected from the options below; it stands until the
owner objects. Built: [docs_fetch.go](../../../internal/formatdata/terraform/docs_fetch.go), the enqueue in `commitMirrorZip` of
[mirror_handlers.go](../../../internal/formats/terraform/mirror_handlers.go).

hashicorp/aws 6.75.0 lists 2,472 pages on the OpenTofu Registry (1,769 resources, 687 data sources, 11 guides, 4 functions, the overview;
research table [V]): 2,473 requests for one version. `api.opentofu.org` answers through a CDN with `cache-control: public,
max-age=3600` and sends no rate-limit header [V].

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) A job of the queue `index` after a version's zip is stored: the index, then every page in order, one request at a time and 50 ms apart, through the remote's background requests; pages written in batches of 50, an attempt resumed from the pages held (chosen) | About two minutes of waits for aws, nothing for a small provider | One job kind | Never on an install's path; the offline switch, the proxy, the background share and the rate-limit waits apply as to every background request; the tab is complete without a person's wait | Requests for pages nobody opens |
| (b) A page fetched when it is opened, then kept | The index at the fill, a page on its first read | A fetch on the read path | Few requests | A person waits on the upstream; an offline remote shows an index of pages it cannot open; the read path gains an outbound request |
| (c) The index only, each page a link to the registry | No copy of a page | Smallest | No requests per page | The documentation leaves Quader; an offline installation has none |

**Choice:** (a). The job is enqueued in the transaction that stores each zip of the version and coalesces by version; a version whose set
is complete is not enqueued again, so a later platform's zip resumes a set an earlier run left in part. Bounds: 5,000 pages (the
index's further entries counted in `listed`, never fetched), the index at 8 MiB, a page's answer at 2 MiB and its Markdown cut at 500 KB
(Q-TF-79), five attempts of 30 minutes each. **Applied in the spec:** R-TF-024.

*Measured on 2026-12-16* through a remote of the OpenTofu Registry preset on the local profile: one `darwin_arm64` zip of
`hashicorp/vault` 5.3.0 fetched through the network mirror started the job, which read the index and 211 pages (210 listed and the
overview) from api.opentofu.org in 54.9 s, 212 requests, every answer `200`, no `429`; the set holds 211 of 211 pages, licence
MPL-2.0. About 259 ms a request, the 50 ms pause included.

### Q-TF-97 · registry.terraform.io's page list pages by number, without links

Status: **Decided by the development agent on 2026-12-14**, building package FC-31 — selected from the options below; it stands until the
owner objects. Nothing built (Q-TF-94).

`GET /v2/provider-docs?filter[provider-version]=120622&filter[category]=resources&filter[language]=hcl&page[size]=100` (hashicorp/aws
6.75.0) answered 100 entries with `links` and `meta` both null; the same with `&page[number]=2` answered 100 other entries, none of the
first [V, 2026-12-14, three requests].

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) Record the fact; no reader (chosen) | The research table holds it | None | A later reader, should the terms change, starts from a verified fact | None |
| (b) A reader that counts `page[number]` up until an answer holds fewer than 100 | The list read whole | A reader | Ready | Built against Q-TF-94 |

**Choice:** (a). **Applied in the spec:** the research table.

### Q-TF-98 · A virtual repository's set is the one of the member its route takes

Status: **Decided by the development agent on 2026-12-14**, building package FC-31 — selected from the options below; it stands until the
owner objects. Built before (R-TF-023): the documentation is read from the member `?repository=` or the route names.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) The member its route takes for the version, as for the files (R-TF-020); a local member that holds the version without a set shows none (chosen) | No change | None | The documentation shown is that of the bytes a client gets | A remote member's set is not shown in its place |
| (b) The first member that holds a set of the version | A second lookup | A query per member | More versions show documentation | A local provider shows the documentation of another provider of the same name and version |

**Choice:** (a). **Applied in the spec:** R-TF-024, R-TF-020.

### Q-TF-99 · A held module archive carries its subdirectory

Status: **Decided by the development agent on 2026-12-15**, building package LO-2 — selected from the options below; it stands until the
owner objects.

The subdirectory of a remote's module (`//<dir>` of its location) lived only in the stored download answer. With that answer purged and
the version removed upstream, the download answer of a held version asked the upstream, got `404` and failed, though the archive and
its README were stored.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) The fill writes `terraform.subdirectory` on the archive, a file property of the format's reserved namespace (`""` at the root); the held version's download answer reads it (chosen) | One property per archive, one indexed read per download answer of a held version | No migration | The archive and the subdirectory it was read at are stored together; a client cannot write the namespace (R-STOR-020) | An archive whose fill did not know the subdirectory carries none and still needs the answer |
| (b) A column of `tf_files` | The row carries it | A migration, the copy and the reindex carry it | Typed | More code for one value of the remote's archives |
| (c) Keep the stored download answer for as long as the archive is held | The purge spares it | An exception in the engine's purge | No new value | One format's rule in the shared cache; a purge that empties a cache would not |

**Choice:** (a). The value is read back through the grammar of a subdirectory; one outside it counts as none. Since LO-110 the fill
records it for every source Quader fetches (GitHub, an HTTPS archive, a Git commit), and a held `archive.zip` is answered as such.
**Applied in the spec:** R-TF-017.

### Q-TF-100 · No location outside Quader reaches a client; an HTTPS archive is fetched and stored

Status: **Decided by the owner on 2026-12-15** for the rule ("Unter keinen Umständen wird ein Client an einen Remote außerhalb von Quader
weitergeleitet. Ein Download eines Terraform modules muss durch Quader-interne Daten abgedeckt werden."); the forms and the refusal
**decided by the development agent** building LO-110 — selected from the options below; they stand until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) Fetch what can be fetched as the client would (GitHub, an HTTPS archive by `archive=` or its suffix, Git over HTTPS), refuse the rest with `502 terraform_module_source_refused` naming the form (chosen) | One parser of the clients' forms; the refusal's detail says why | LO-110 | Every module a client installs is Quader's stored archive; a refusal is readable | A version of SSH, S3 or GCS is not installable through a remote |
| (b) Refuse every location but GitHub's | No new fetch | None | Smallest | GitLab's registry, another Quader and HCP Terraform answer archives on their own host: their modules would all be refused |
| (c) Also follow an HTTPS address without an archive type (go-getter's `X-Terraform-Get` or meta tag indirection) | A second document per version | A day | One more form | A chain of upstream answers to bound and store; no registry answered one in the sample |

**Choice:** (a). The archive types are those both clients decompress that Quader reads (`tar.gz`, `tgz`, `zip`; Terraform's and
OpenTofu's `goGetterDecompressors`); a `zip` is stored as `archive.zip`. A `checksum=sha256:<hex>` binds the fetch, as go-getter checks
it; the parameters `archive` and `checksum` are taken off and every other one kept as written, so a signed address keeps its signature.
Credentials in the address, an SSH key, `http://` and a getter other than `git` are refused, never sent on. The refusal is `502`, an
upstream failure, so a virtual repository's walk goes on to its next member.

**Applied in the spec:** R-TF-017, R-TF-020. Code: `parseModuleSource` of
[module_location.go](../../../internal/formats/terraform/module_location.go), `sourceRefusedError`, `moduleSourceRequest` of
[remote_modules.go](../../../internal/formats/terraform/remote_modules.go), `virtualDownload` of
[virtual_handlers.go](../../../internal/formats/terraform/virtual_handlers.go); the code `terraform_module_source_refused` of
[codes.go](../../../internal/errs/codes.go).

### Q-TF-101 · The version list stays the upstream's; a refused version is refused at its download

Status: **Decided by the owner on 2026-12-15** ("(a) Zeigen wie Registry"): the list shows what the registry shows.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) The list stays as it is; the download of a version whose location Quader refuses answers `502 terraform_module_source_refused` (chosen) | No request beyond today's | None | A constraint like `~> 1.0` meets the refusal with its reason instead of silently installing an older version | `terraform init` lists the version and fails at its download |
| (b) Leave out a version whose stored download answer is a refused location | The list reads the stored answers | A query per list | A refused version does not look installable once someone asked for it | The list depends on what earlier clients asked; a constraint then resolves to another version without a word |
| (c) Read every version's download answer before the list | One upstream request per version | Hundreds of requests for a long list | The list is exact | Against the registries' terms on load (Q-TF-13); a slow list |

**Choice:** (a), the owner's. The rule of Q-TF-100 is about where the bytes come from, which (a) holds; the list is the registry's.

**Applied in the spec:** R-TF-017.

### Q-TF-102 · Quader fetches a Git location over smart HTTP with a client of its own

Status: **Decided by the development agent** building LO-110 ([ADR-623](../../decisions.md#adr-623--quader-fetches-a-git-repository-with-a-client-of-its-own-not-a-git-library-or-binary))
— selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) A client of Git's smart HTTP, protocol version 2, `ls-refs` and one `fetch` with `deepen 1`, of its own (chosen) | About 900 lines with the pack reader, no dependency | LO-110 | No new module, no binary, no sandbox; every object is checked against the commit's id, every bound is Quader's | Quader keeps a pack reader; the SHA-1 that detects a collision attack is a module of its own since Q-TF-15400 |
| (b) `github.com/go-git/go-git/v5` (Apache-2.0) | A complete Git in Go | About 40 modules in `go.mod` (go-billy, go-crypto, gcfg, ssh agents) | Every Git feature | Its clone writes a work tree through a filesystem abstraction; SSH and file transports Quader must keep off |
| (c) The `git` binary in the image | `git clone --depth 1` | A binary of about 4 MB and its libraries in every image, a sandbox | The client's own tool | Runs a foreign program on untrusted input; hooks, config and submodules to turn off |

**Choice:** (a). `ls-refs` (with `peel` and `symrefs`) runs once per version, stored as the document `…/<version>/refs`; the `fetch`
wants the resolved commit, so a ref is never resolved twice. Measured with one `curl` each on 2026-12-15: github.com, gitlab.com and
bitbucket.org answer a protocol version 2 `POST <repo>/git-upload-pack` without the `GET …/info/refs` first. Bounds: 64 MiB of pack,
200,000 objects, a delta depth of 64, 10,000 entries and 1 GiB of the tree; a submodule and a `.git` entry are refused (go-getter
clones submodules; Quader does not fetch a second repository); a SHA-256 repository is refused. A symbolic link was refused until
[Q-TF-121](#q-tf-121--a-link-of-a-modules-repository-is-stored-as-a-copy-of-what-it-names) stored it as a copy.

**Applied in the spec:** R-TF-017. Code: [git_source.go](../../../internal/formats/terraform/git_source.go),
[git_pack.go](../../../internal/formats/terraform/git_pack.go); the test server [gitstub](../../../test/gitstub/gitstub.go).

### Q-TF-103 · A Git ref is stored as the commit it named at the first fetch

Status: **Decided by the development agent** building LO-110 — selected from the options below; it stands until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) The first fetch's commit is the version: its archive is held and served, and the refs document is not read again for it (chosen) | As a GitHub tag is today (H-2965) | None | The same version always installs the same tree; an upstream that moves a tag cannot change a held version | A branch that moves is not followed |
| (b) Revalidate the refs document and fetch again when it names another commit | A version's bytes change | A second archive per version | Follows a branch | A version number with two contents; a lock file holds no module hash, so nobody notices |
| (c) Refuse a ref that is not a full commit id | Only pinned locations | None | No moving content at all | Refuses most locations: registries answer tags |

**Choice:** (a). The stored refs document follows the metadata period; it only decides the commit of a version not yet held. A ref
resolves as go-getter's `git checkout` would: a full commit id as it is, else `refs/tags/<ref>` before `refs/heads/<ref>`, an
annotated tag by its peeled commit, no ref by `HEAD`.

**Applied in the spec:** R-TF-017. Code: `resolveRef` of [git_source.go](../../../internal/formats/terraform/git_source.go),
`gitCommitOf` of [remote_modules.go](../../../internal/formats/terraform/remote_modules.go).

### Q-TF-104 · An SSH address of GitHub, GitLab or Bitbucket is fetched over HTTPS

Status: **Decided by the owner on 2026-12-15** ("SSH + S3 + GCS"), the rewrite to HTTPS in his words of the same day; the details
**decided by the development agent** building LO-112 — they stand until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) An SSH address of github.com, gitlab.com or bitbucket.org on port 22 is the same repository over HTTPS, fetched as Q-TF-102 (chosen) | The path is the same on both | A table of three hosts | No key, no host key: a public repository installs; a private one with the remote's credential where the extra host sends it | A forge that serves SSH and HTTPS under different paths is not in the table |
| (b) Fetch these over SSH as every other host | One path for every SSH address | A key and a pinned host key for every remote using them | The location as written | A public module from GitHub needs an SSH key |

**Choice:** (a). GitHub's "About remote repositories", GitLab's `ssh_url_to_repo` and `http_url_to_repo`, and Bitbucket's "Clone a Git
repository" name one path for both. A location's `sshkey` means nothing to the HTTPS address and is dropped; a private repository is
fetched with the remote's credential only where the forge is an extra host with `sendCredentials`.

**Applied in the spec:** R-TF-017. Code: `sshSource` and `sshForges` of
[module_sources.go](../../../internal/formats/terraform/module_sources.go).

### Q-TF-105 · Git over SSH with the remote's key and a pinned host key

Status: **Decided by the owner on 2026-12-15** ("SSH + S3 + GCS"), with a key per remote, pinned host keys and no trust on first use;
the details **decided by the development agent** building LO-112 — they stand until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) Git's protocol version 2 over an SSH transport of `golang.org/x/crypto/ssh` (already in `go.mod`): `git-upload-pack '<path>'` with `GIT_PROTOCOL=version=2`, the same `ls-refs` and `fetch` as Q-TF-102 (chosen) | One more transport under the Git client | LO-112 | No binary; the pack reader and its bounds are the ones of HTTPS | A server of protocol version 0 or 1 only is refused |
| (b) The `ssh` and `git` binaries | The client's own tools | A binary in every image | Every server | A foreign program on untrusted input (ADR-623) |

**Choice:** (a). The remote holds `remote.sources.ssh`: `privateKey`, a secret field (a value, sealed at once, write-only, at most 8 KiB,
without a passphrase, an RSA key from 2048 bits, [Q-TF-790](#q-tf-790--git-over-ssh-signs-with-sha-2-only-and-an-rsa-sign-in-key-has-2048-bits-or-more)), and `knownHosts`, the host keys in the form of OpenSSH's `known_hosts`, named in plain (no hashed names,
wildcards or markers), at most 100 lines. A host and port without a pinned key is `502 foreign_host_denied` before a connection; a host
showing another key is `502 upstream_ssh_host_key_refused` and nothing is sent; the key goes to the hosts `knownHosts` names and to no
other. A location's own `sshkey` replaces the remote's for that one fetch (Q-TF-108). The connection is dialled as every connection of
the remote (the egress address policy, the source network) and goes through no outbound proxy, which speaks HTTP. A changed
`knownHosts` that adds a host, and since 2026-12-24 a changed `url` (Q-REPO-740), asks for the key again (`secret_value_required`).

**Applied in the spec:** R-TF-017. Code: [ssh.go](../../../internal/outbound/ssh.go),
[remote_sources.go](../../../internal/repository/remote_sources.go), `AllowedSource` and `SourceContext` of
[source.go](../../../internal/proxy/upstream/source.go).

### Q-TF-106 · An S3 object is fetched, signed in house or anonymous

Status: **Decided by the owner on 2026-12-15** ("SSH + S3 + GCS"), with an optional key per remote and anonymous without; the details
**decided by the development agent** building LO-112 ([ADR-626](../../decisions.md#adr-626--a-remote-signs-an-s3-request-and-mints-a-google-token-itself))
— they stand until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) One `GET` of S3's REST API, signed with Signature Version 4 in house (chosen) | About 100 lines, checked against the SDK's signer in a test | LO-112 | The fetch goes through the remote's egress and hop policy like every other; the SDK stays in `internal/blob/s3` (R-ARCH-002) | A second signer to keep |
| (b) The AWS SDK's client in the Terraform format | The SDK's own requests | A rule of R-ARCH-002 opened | Every S3 feature | Its own HTTP client, outside the remote's egress, proxy and credential policy |

**Choice:** (a). The object is addressed as the S3 getter does: the region and bucket of an AWS host, else the bucket from the path and
`region=` (`us-east-1` without one) on an S3-compatible endpoint; `version=` is `versionId`. A key without an archive type is a folder,
refused. The remote's `remote.sources.s3` (`accessKeyId` and the secret field `secretAccessKey`) signs a request to an S3 host of AWS
or to an extra host with `sendCredentials`, over HTTPS; a location's `aws_access_key_*` signs its own; without either the request is
anonymous. An `aws_profile` is the client machine's and refused. A changed `url` (Q-REPO-740) and a new further host the key can go to
(Q-TF-120) ask for the key again.

**Applied in the spec:** R-TF-017. Code: `s3Source` of [module_sources.go](../../../internal/formats/terraform/module_sources.go),
[sigv4.go](../../../internal/proxy/upstream/sigv4.go).

### Q-TF-107 · A GCS object is fetched over the JSON API with a token Quader mints

Status: **Decided by the owner on 2026-12-15** ("SSH + S3 + GCS"), with an optional service-account key and anonymous without; the
details **decided by the development agent** building LO-112
([ADR-626](../../decisions.md#adr-626--a-remote-signs-an-s3-request-and-mints-a-google-token-itself)) — they stand until the owner
objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) `GET https://www.googleapis.com/storage/v1/b/<bucket>/o/<object>?alt=media`; the token minted in house from the account's JSON key, an RS256 JWT of RFC 7523 exchanged at `oauth2.googleapis.com/token` (chosen) | About 80 lines | LO-112 | No new module; the exchange goes through the remote's egress | A token flow to keep |
| (b) `cloud.google.com/go/storage` with `golang.org/x/oauth2/google` | Google's client | About 30 modules and an ADR | Every GCS feature | Its own HTTP client outside the remote's policy, for one `GET` |

**Choice:** (a). The key of `remote.sources.gcs.serviceAccountKey` (a secret field) is a key of the type `service_account` with an RSA
key and Google's token endpoint or none; another endpoint is refused, so a key cannot send its assertion elsewhere. The token has the
scope `devstorage.read_only`, lives at most an hour, is kept in the replica's memory and goes to `www.googleapis.com` and
`storage.googleapis.com` alone. `#<generation>` is the object's generation. A changed `url` (Q-REPO-740) and one of the two hosts added to
the further hosts (Q-TF-120) ask for the key again.

**Applied in the spec:** R-TF-017. Code: `gcsSource` of [module_sources.go](../../../internal/formats/terraform/module_sources.go),
`gcsToken` of [source.go](../../../internal/proxy/upstream/source.go).

### Q-TF-108 · A credential in the location is used for its one fetch and never stored

Status: **Decided by the owner on 2026-12-15** (a credential the location carries is used for that fetch only, never stored or logged);
the details **decided by the development agent** building LO-112 — they stand until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) The stored download answer holds the location without its credential and `"credentials": true`; the archive's request reads the location from the upstream again and holds it for that request alone (chosen) | One more upstream request per first fetch of such a version | LO-112 | Nothing secret in the store, the URL map, the refs document or a log | The fetch needs the upstream at that moment |
| (b) Seal the location as a secret of the repository | A secret row per version | A migration | No second request | A credential the upstream hands every anonymous client kept as if it were the operator's |

**Choice:** (a). Taken off are the user information of an HTTP address and the parameters `token`, `access_token`, `private_token`,
`sshkey`, `aws_access_key_id`, `aws_access_key_secret`, `aws_access_token`, the signatures of S3, GCS and Azure, and the download grant of
another Quader (`qdr_exp`, `qdr_tid`, `qdr_sig`). The user information goes as Basic credentials to the location's own host on the first
hop, over HTTPS. A credential over `http://` is refused, but for one in the query on the remote's own upstream
([Q-TF-109](#q-tf-109--an-http-source-is-fetched-and-the-version-says-it-came-unencrypted)). A held version is served from the store without
the location and without its credential; a version not yet held asks the upstream again, and while it cannot the answer is
`502 upstream_error` with `Retry-After`.

**Applied in the spec:** R-TF-017. Code: `stripLocationSecrets` of
[module_sources.go](../../../internal/formats/terraform/module_sources.go), [location_hold.go](../../../internal/formats/terraform/location_hold.go),
`moduleSourceOf` of [remote_modules.go](../../../internal/formats/terraform/remote_modules.go).

### Q-TF-109 · An HTTP source is fetched, and the version says it came unencrypted

Status: **Decided by the owner on 2026-12-15** (`http://` is fetched, `checksum=` binds it, the version's details say it came
unencrypted); the details **decided by the development agent** building LO-112 — they stand until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) Fetch an `http://` archive (and `hg::http://`, an S3 endpoint over HTTP) on the upstream's host or an extra host, mark the version `terraform.unencryptedSource` (chosen) | The clients fetch it the same way | LO-112 | An internal server without TLS installs through Quader | Without `checksum=` anyone on the path can change the bytes once, and Quader keeps them (H-3739) |
| (b) Refuse it | As before LO-112 | None | No cleartext source | Such a module does not install through a remote |

**Choice:** (a), the owner's. No credential goes over HTTP to a host the operator did not choose for it: the remote's is sent only to its
own upstream where that is `http://`, and a location's own only where the location lies on that same origin (scheme, host and port) and
carries it in the query, as the download grant of another Quader; on every other `http://` host a location with a credential is refused, and
user information is refused over HTTP everywhere. With `checksum=sha256:` the fetched bytes are checked before anything is stored. The
version's page shows the mark as a warning pill with its sentence under the facts, not only the property, and names the repositories whose
copy came that way: the mark is a copy's, read for every repository that holds the version, never only for the row the details describe
(LO-128, Q-UI-2184). The mark shows also when `checksum=sha256:` verified the bytes, decided by the development agent: the sentence stays
true, since it says how the bytes came and what a checksum in the address would have bound, not that they were changed.

**Applied in the spec:** R-TF-017. Code: `AllowedSource` of [source.go](../../../internal/proxy/upstream/source.go), `sentInCleartext` of
[module_location.go](../../../internal/formats/terraform/module_location.go), `inspectRemoteModule` of
[remote_modules.go](../../../internal/formats/terraform/remote_modules.go), `ViewHolderMarks` of
[view.go](../../../internal/formats/terraform/view.go), `holderEntries` of [service.go](../../../internal/packages/view/service.go).

### Q-TF-110 · Mercurial through hgweb's archive; tar.xz and tar.bz2 transcoded

Status: **Decided by the owner on 2026-12-15** (`hg::` through the archive endpoint, a server without archives refused with that
reason; `.tar.xz` and `.tar.bz2` supported, a single compressed file refused); the details **decided by the development agent**
building LO-112 — they stand until the owner objects.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) `hg::` as hgweb's `/archive/<rev>.tar.gz`, stored without its top directory and `.hg_archival.txt`; `tar.xz` and `tar.bz2` decompressed and stored as `tar.gz` as they arrive (chosen) | No Mercurial client; one stored type | LO-112 | Every archive is checked and served as one type | A server whose `web.allow-archive` lacks `gz` answers `403` and is refused |
| (b) Store `tar.xz` and `tar.bz2` as they came | Two more archive types | Every reader of an archive | The bytes as fetched | Every reader of the format learns two types |

**Choice:** (a). A `403` or `401` of a source is `502 terraform_module_source_refused` naming a private source and a server without
archives. `checksum=` is checked over the fetched bytes, before transcoding; the format's bound of uncompressed bytes holds, and a
`tar.xz` whose dictionary is past 64 MiB is refused
([Q-ARCH-1560](../architecture.md#q-arch-1560--a-foreign-stream-decodes-with-a-dictionary-or-window-of-at-most-64-mib)). A single
`gz`, `xz` or `bz2` is refused: go-getter's decompressors unpack it into no directory. A link of a Mercurial archive becomes a copy
([Q-TF-121](#q-tf-121--a-link-of-a-modules-repository-is-stored-as-a-copy-of-what-it-names)); a transcoded
archive keeps its links ([Q-TF-122](#q-tf-122--an-archive-stored-as-served-may-hold-contained-links-an-upload-holds-none)).

**Applied in the spec:** R-TF-017. Code: `hgSource` of [module_sources.go](../../../internal/formats/terraform/module_sources.go),
[module_transcode.go](../../../internal/formats/terraform/module_transcode.go), [refusal.go](../../../internal/formats/terraform/refusal.go).

### Q-TF-111 · A backup's replay brings a restored provider version back with the signatures the backup holds

Status: **Decided by the development agent** on 2026-12-15 (LO-133) — selected from the options below; it stands until the owner
objects. Superseded in part by [Q-HA-587](../ha-and-helm.md#q-ha-587--a-backups-replay-queues-the-terraform-reindex-for-a-provider-version-it-restores):
the replay queues `terraform-reindex` for every provider version it restores, since the kind is declared and the replay's queue writes it.

Context: the replay of the revocation journal lifts a restore from the trash through the restore's item store (storage.md Q-STOR-792),
whose Terraform port holds no key ring and whose job queue refuses (`restoreItemStore` of
[wire_restore_items.go](../../../internal/app/wire_restore_items.go)). Signing there failed the replay, and so had queuing the
reindex before. The keys are the backup's, rotations after it are lost (R-BAK-004), and the trash kept the version's signatures.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) The replay signs and queues nothing; the version comes back with the signatures the backup holds (chosen) | `CanSign` of the port is false, `OnItemsRestored` clears the tombstone alone | One port method | The replay restores what the backup held; it never fails on a version; every signature it keeps verifies under a key the backup holds | A version that lay in the trash at the snapshot across a promotion is served under its publish's retired key (H-3800) |
| (b) Give the replay's item store the key ring | The replay signs as a restore does | The key ring in `quader backup restore` and `admin post-restore` | The answer names the primary key at once | The restore's process opens private keys it otherwise never needs |
| (c) Give the replay's item store a job queue | The replay queues `terraform-reindex`, run by the first replica | The job registry in the restore's process | The lag ends at the first start | The restore's process writes jobs, which its item store refuses by design (`refusedJobs`) |

**Choice:** (a). A version that lacks the next key's signature holds a promotion at `409` `terraform_resign_incomplete`, whose re-signing
job signs it; one that lacks the primary key's is signed by `terraform-reindex` once `POST …/reindex` queues it, or by the next
rotation's `terraform-resign`. **Applied in the spec:** R-TF-021. Code: `CanSign` of
[port.go](../../../internal/formats/terraform/port.go) and `OnItemsRestored` of [hooks.go](../../../internal/formats/terraform/hooks.go).

### Q-TF-116 · A set left in part is taken up by the task describe, at most five times without progress

Status: **Decided by the development agent on 2026-12-15**, building LO-53 — selected from the options below; it stands until the owner
objects. **Built.**

A set holds fewer pages than it lists when its job ended after its five attempts (an upstream that failed for minutes, an offline switch,
a refusal). Before LO-53 only another zip of the version queued its fetch again, and a version whose platforms were all fetched never did.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) An entry of the task `describe`, which already queues the jobs that ended after their attempts (`23 4 * * *`, `maintenance.tasks.describe`), bounded to five take-ups without a run adding a page (chosen) | Once a day; a worker that starts queues a run while a set waits | A statement, a column, one entry | No new task or setting: the period is the task's own schedule, which an operator already sets; a set the upstream never completes stops asking after five days | A set waits up to a day after its attempts |
| (b) A task of its own, hourly | Faster completion | A task, its configuration, a chart entry | A set waits up to an hour | One more task for what `describe` does for every other format |
| (c) A setting of the period per remote | Each remote its own period | A field, its validation, the screen | Fits a slow upstream | A detail nobody needs to tune (CLAUDE.md, "details on demand"), and the task's schedule already sets it for the installation |

**Choice:** (a). The bound counts the take-ups since a run last wrote a page or found one not served (`tf_doc_sets.resumes`); each
take-up is one job of five attempts, so a set that never progresses costs the upstream 25 runs of its index over five days and then
nothing until another zip of its version queues it. A set whose version is in the trash is not taken up. **Applied in the spec:** R-TF-024.

### Q-TF-117 · A page the upstream does not serve is kept as such and never asked for again

Status: **Decided by the development agent on 2026-12-15**, building LO-53 — selected from the options below; it stands until the owner
objects. **Built.**

A later run wrote the index's count into `listed` and asked again for every page not held, so `listed` stood higher than the set could
reach, by the pages not served, until the run came to them again, and stayed so when the run stopped before.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) Keep the keys of the pages not served on the set (`not_served`); a run counts `listed` without those the index still lists and does not ask for them (chosen) | `listed` never rises during a run | A column of at most 5,000 keys | Right at every moment; fewer requests | A page the upstream serves later is not fetched for that version |
| (b) A run never raises `listed` | No column | — | Small | A page not served is subtracted again on each run, so `listed` falls below what the set reaches |
| (c) Write `listed` only at the end of a run | No column | — | Small | Wrong during every run, and for good after a run that stops early |

**Choice:** (a). A version's documentation is that of a tagged release, so a page its host does not serve stays so; a key the index no
longer lists is dropped. **Applied in the spec:** R-TF-024.

### Q-TF-118 · A set whose fetch stopped says so, and the screen stops reading it again

Status: **Decided by the development agent on 2026-12-15**, building LO-53 — selected from the options below; it stands until the owner
objects. **Built.**

A set in part read its index again by itself for as long as it was shown (R-UI-213), also when no fetch would ever add a page: one that
holds the 5,000 pages of a set (Q-TF-79), or one whose five take-ups without progress are spent (Q-TF-116).

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) The index answers `fetchStopped`; the screen reads no more and says in one sentence that the documentation is incomplete and will not be fetched further (chosen) | The server decides, from the set and the job table | A computed column, a field | One rule, where the take-ups and the jobs are known; no poll that cannot end | A set taken up again by a later zip is shown as stopped until the page is opened again |
| (b) The screen stops after a time of its own | No API change | Small | — | Stops a fetch that still runs; a guess the server does not share |
| (c) The take-ups and the job's state in the answer, the screen decides | More fields | Larger | The screen could say more | Tuning detail in the main view (CLAUDE.md, "details on demand") and the rule in two places |

**Choice:** (a). `fetchStopped` is true only for a `registry` set with `pages < listed` and either `pages >= 5000`, or its take-ups spent
and no `terraform-provider-docs` job of the version queued or running; false for a complete set and for a publish. The sentence names no
cause and no count of attempts. **Applied in the spec:** R-TF-024.

### Q-TF-119 · The well-known source hosts are offered as one-click further hosts

Status: **Decided by the development agent on 2026-12-16**, building LO-127 — selected from the options below; it stands until the owner
objects. **Built.**

A source on another host is fetched only when its host is a further host of the remote (R-REPO-043), so an operator had to know and type
`*.s3.*.amazonaws.com` before a module of S3 installed. The creation form offers the well-known upstreams as buttons (CLAUDE.md, "Remote
repositories"); the sources a module's download names are the same kind of choice.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) A button per well-known source under **Further hosts**, adding exactly the hosts the matcher fetches that source from, without the credential (chosen) | The patterns follow `module_sources.go` | One component | The operator's choice stays visible as rows he can edit or remove | A pattern of AWS reaches every bucket of the partition, as the client would |
| (b) Allow the well-known source hosts without a further host | No step | The egress rule changed | Nothing to click | A remote reaches hosts its operator never named (R-REPO-043) |
| (c) A wider pattern per source (`*.amazonaws.com`, `*.googleapis.com`) | Fewer rows | The same | Shorter | Reaches services that serve no module source |

**Choice:** (a). The buttons stand where the further hosts are entered, in the details of the remote, only for a format with source
access; GitHub's is marked as added under either preset. A click adds the hosts not listed yet at the end; a second click adds nothing.
**Applied in the spec:** R-TF-017. Code: `SOURCE_HOSTS` and `SourceHosts` of
[source-access.ts](../../../web/src/app/features/repositories/upstream/source-access.ts).

### Q-TF-120 · A new further host asks for the S3 or the Google key again only where the key can go to it

Status: **Decided by the development agent** on 2026-12-24 (package SRF-KEEP-1, SR-027) — selected from the options below; it stands until
the owner objects. Built: `reachesS3` and `reachesGoogleStorage` of [remote_sources.go](../../../internal/repository/remote_sources.go).
Test: `TestR_TF_017_AKeptSourceKeyThatWouldGoElsewhereIsGivenAgain` (unit, 0.2 s, most of it an RSA key).

Context: the remote's S3 key signs for every host of Amazon S3 the remote reaches, and its Google token goes to Google's two storage
hosts, both without `sendCredentials`. A new further host can thus open a place for a stored key, and no rule counted it.

| Option | For | Against |
|---|---|---|
| (a) An entry that can match a host the key is sent to (chosen) | A click on **GitHub** (Q-TF-119) asks for no S3 key | A small matcher of patterns |
| (b) Every new entry | No matcher | Every one-click source host asks for keys it has nothing to do with |

**Choice:** (a), with a matcher that errs towards asking:

| New further host | S3 key | Google key |
|---|---|---|
| `*.s3.*.amazonaws.com`, `s3.*.amazonaws.com.cn`, `*.amazonaws.co?`, any pattern that can match a name ending in `.amazonaws.com` or `.amazonaws.com.cn` | asked again | kept |
| `www.googleapis.com`, `storage.googleapis.com`, `*.googleapis.com` | kept | asked again |
| `*`, `*.com` | asked again | asked again |
| `github.com`, `*.github.com`, `gitlab.com`, `bitbucket.org` | kept | kept |

Entries are compared by their text, so a narrower pattern beside a wider stored one asks as well. The hosts stand once (`S3Domains`,
`GoogleStorageHosts`), read by this rule and by the client that signs. **Applied in the spec:** R-TF-017,
[R-REPO-033](../repositories-and-proxy.md).

### Q-TF-121 · A link of a module's repository is stored as a copy of what it names

Status: **Decided by the development agent** on 2026-12-24 (SRF-TFSYMLINK-1) — selected from the options below; it stands until the
owner objects.

Context: a remote refused every module whose repository holds a symbolic link. Of the 600 most downloaded modules of the public Terraform
registry, latest version each, 599 could be fetched (2026-12-24); 34 were refused, every one for a link. They hold 768 links, all
relative and inside their repository: 713 name a file or a folder of the archive, 55 name nothing in it. A client that unpacks an archive
writes a link of a tar as an empty file (go-getter's `decompress_tar.go`), so a link handed on would break the module without a word at
the install.

What a link becomes in an archive Quader writes:

| Option | For | Against |
|---|---|---|
| (a) A copy of what it names: a file, or a folder with everything below it (chosen) | At every path the client reads what it reads in a clone; none of the 34 is refused; the stored archive holds no link, so the scan, the reindex, a copy and the page need no rule for one; the page shows a linked file as its target | The largest change; the archive grows by the copies, at most by 23 % in the sample |
| (b) Kept as a link | The smallest change; what formats do whose client creates links | A path below a linked folder cannot be installed and a linked configuration file is empty: worse than the refusal, and against Q-TF-60 |
| (c) Refused with a better sentence | Very small | One in 18 of the most used modules stays out of reach, and no client goes past the remote (Q-TF-100) |
| (d) Every link left out | Small | A linked configuration file is missing without a word: 691 of the 768 links are configuration files by name |

A link whose target the archive does not hold:

| Option | For | Against |
|---|---|---|
| (a) Left out and logged; refused when its name is that of a configuration file (chosen) | 19 of the 34 modules hold such links and none is a configuration file: 18 link a `Makefile`, a `ci` folder and a `.pre-commit-config.yaml` into a Git submodule, one a notes file; a missing configuration file is the one case that can change a plan without an error | The stored tree differs from the clone in these files (H-5023) |
| (b) Refused always | Never an archive that lacks an entry of the repository | 19 modules refused for files Terraform never reads, though GitHub's archive lacks a submodule's files anyway |
| (c) Left out always | No refusal | A plan can lose resources without an error |
| (d) An empty file | What a client makes of a link | States content the repository does not have |

How the rewrite of GitHub's and Mercurial's archive reaches a link's target, which may stand before or after it in the stream:

| Option | For | Against |
|---|---|---|
| (a) The compressed bytes are kept while they pass, up to 64 MiB; a second pass only when the archive holds a link (chosen) | No second request; an archive without a link gives the bytes it gave before; the Git path holds as much in memory; the largest archive of the sample is 9.7 MB, the median 43 KB | Up to 64 MiB of memory per running fill |
| (b) Fetch the archive again | Nothing kept | A second request; at a branch or a tag the second answer may be another tree |
| (c) Keep every file's content until the end | One pass | Up to 1 GiB in memory |
| (d) Fetch a repository with links over Git | Its objects are in memory | The links are known only after the first fetch, and the Git path refuses a submodule |

**Choice:** (a), (a) and (a). **Rationale:** the refusal protected Q-TF-60's rule, that a client gets from Quader the tree it would have
fetched, by taking the module away; a copy keeps the rule and the module. Quader writes these archives itself since Q-TF-61 and Q-TF-102,
so no upstream bytes are given up. A link that is absolute, leaves the repository or names a folder around itself has no such copy and is
refused; none of the sample does.

Checked on 2026-12-24 with the code of this block: none of the 599 is refused, 16 modules get copies, 19 lose links and one of them has
both; the 565 without a link are stored byte for byte as before. Five of the modules installed with the pinned Terraform and OpenTofu
through a remote of the public registry; compared with a direct install, links followed, the folders of four are equal and the fifth
lacks its submodule's files and the three links into it. A Mercurial server's archive holds a repository's links as links of the tar.

**Applied in the spec:** R-TF-017, R-TF-022, Q-TF-60, Q-TF-61, Q-TF-102, Q-TF-110. Code:
[module_links.go](../../../internal/formats/terraform/module_links.go), `repackModule` of
[module_repack.go](../../../internal/formats/terraform/module_repack.go), `treeArchive` of
[git_pack.go](../../../internal/formats/terraform/git_pack.go).

### Q-TF-122 · An archive stored as served may hold contained links; an upload holds none

Status: **Decided by the development agent** on 2026-12-24 (SRF-TFSYMLINK-1) — selected from the options below; it stands until the
owner objects.

Context: the archive of an HTTPS address, of an S3 or a GCS object, and a `tar.xz` or `tar.bz2` that Quader only compresses again, is
the upstream's own; an upload is the publisher's.

| Option | For | Against |
|---|---|---|
| (a) Stored as served with links that stay inside the archive, never followed by Quader and not shown on the page; an upload with a link refused with a sentence that says how to pack it (chosen) | The client gets the bytes it gets from the upstream and makes the same of them; a publisher can act before the version is immutable (R-TF-003), with one flag of the packer | Two rules in one format; no real archive of this kind was measured, since every location of the sample is GitHub's |
| (b) Both admitted | One rule | A published version with links installs with empty files for good, and nobody is told |
| (c) Both refused | No link in the store | Refuses an archive the client installs directly, and changes nothing of what the client gets |
| (d) Copies in these too | One behaviour for every source | The stored bytes are no longer the upstream's or the publisher's: a `checksum=` and the digest answered to the publisher name others |

**Choice:** (a). An absolute link, one that leaves the archive, a hard link, an entry below a link and any link of a zip stay refused. A
version copied from a remote into a local repository keeps its archive, so the reindex reads one with contained links and with the global
header of `git archive`.

**Applied in the spec:** R-TF-004, R-TF-017, R-TF-022. Code: `readArchive` and `uploadedLink` of
[archive.go](../../../internal/formats/terraform/archive.go), `readRemoteArchive` of
[remote_modules.go](../../../internal/formats/terraform/remote_modules.go), `FromTarGz` of
[moduledoc.go](../../../internal/formats/terraform/moduledoc/moduledoc.go).

### Q-TF-160 · A publish is decided before its body is kept

Status: **Decided by the development agent on 2026-12-24** (package SRL-TFUPLOAD-1, SR-117) — selected from the options below; it stands
until the owner objects.

**Built:** `upload` of [upload.go](../../../internal/formats/terraform/upload.go), `archiveType` of
[archive.go](../../../internal/formats/terraform/archive.go), `providerUpload` of
[provider_upload.go](../../../internal/formats/terraform/provider_upload.go).

Context: both publish routes spooled, hashed and unpacked the whole body before they asked whether the caller may publish that package,
although the URL names it. A caller with `deploy` on another package of the repository could have the upload limit taken for nothing.

| Option | For | Against |
|---|---|---|
| (a) Decide on the paths that are committed, as soon as each is known: a module's from the URL and the first four bytes, a provider's own two files from the URL, a part's from its file name (chosen) | The decision is the one of today, on the same paths, taken once; no client sends anything different | A handler reads four bytes before it decides |
| (b) Decide on the package and the version without a path first, and on the paths afterwards | Two lines a handler | Two decisions a publish; what a grant with a path pattern answers for no path is not defined |
| (c) Keep the order and say so | No code | Other formats have a reason, the name is inside the archive; here it is in the URL |

**Choice:** (a). The ownership check, the tombstone and the stored version stay after the read, as in the other formats. A body that is
no archive is refused by its first bytes with the same sentence as before.

**Applied in the spec:** R-TF-004, R-TF-006.

### Q-TF-790 · Git over SSH signs with SHA-2 only, and an RSA sign-in key has 2048 bits or more

Status: **Decided by the development agent on 2026-12-25** (package SRL-SSH-1, SR-128) — selected from the options below; it stands until
the owner objects. Built: [ssh.go](../../../internal/outbound/ssh.go) (`hostKeyAlgorithms`, `handshakeFailure`),
[sshkey.go](../../../internal/outbound/sshkey.go) (`ParseSSHKey`, `withoutSHA1`). Tests: `TestR_TF_017_NoSHA1SignatureOverSSH`,
`TestR_TF_017_TheSourcesOfARemote`, `TestR_TF_017_TheCredentialOfASource` (unit).

Context: a pinned RSA host key was accepted with a signature of SHA-1 (`ssh-rsa`), an RSA sign-in key fell back to one against a host that
announces nothing better, and an RSA sign-in key could have any length.

| Option | For | Against |
|---|---|---|
| **(a) No SHA-1 in either direction, RSA sign-in keys from 2048 bits (chosen)** | What a current OpenSSH does by default; the floor `weak_key` already means; RSA stays for Git hosts that take no other key | A Git server without `rsa-sha2` is not reached over SSH; HTTPS remains |
| (b) No RSA sign-in keys | The shortest rule | Locks out Git hosts that take only RSA keys, and closes no attack (a) leaves open |
| (c) RSA from 3072 bits | A longer margin | Refuses the 2048-bit keys such hosts issue and take |

**Choice:** (a). Quader refuses the short key where it is saved (`weak_key`) and in a location's own `sshkey`. The host's pinned key keeps
its length: the server owns it. A host that offers only SHA-1 fails with a sentence that says so, `502 upstream_unreachable` for its own
key and `502 upstream_auth_failed` for the sign-in; neither counts toward the circuit of the remote's upstream, which is another host.

**Applied in the spec:** R-TF-017, [Q-TF-105](#q-tf-105--git-over-ssh-with-the-remotes-key-and-a-pinned-host-key).

### Q-TF-2420 · A provider's zip may hold 10,000 entries

Status: **Decided by the development agent on 2026-12-25** (package SRF-TFPROVIDERZIP-1) — selected from the options below; it stands until
the owner objects. Built: `providerZipLimits` and `fileWithEntriesBelow` of
[provider_zip.go](../../../internal/formats/terraform/provider_zip.go); tests `TestR_TF_006_AProviderShipsTheLicencesOfItsModules`,
`TestR_TF_006_ACraftedProviderZipIsRefused`.

Context: the bound was 64 entries, set from the largest provider, whose zip holds 2. `ovh/ovh` 2.27.0 holds 72, the licence of every module
it is built from among them, and was refused by a publish and by a remote. The `linux_amd64` zips of 299 providers of registry.terraform.io,
each in its latest version, hold (measured on 2026-12-24 from their central directories):

| Entries | 1 to 4 | 5 to 7 | 16 | 72 |
|---|---|---|---|---|
| Providers | 287 | 10 | 1 | 1 |

| Option | For | Against |
|---|---|---|
| (a) 10,000, the default of every format (R-ARCH-028) (chosen) | One rule; no provider's licences reach it; the reader, the 2 GiB and the 30 seconds bound the cost | The check that no file lies below a file has to keep no record of folders, which would grow with the depth of the names; it sorts the names now |
| (b) A bound of its own, such as 1,000 | Fourteen times the largest known | A number fitted to the providers of a day again; the record of folders would still grow with the depth of the names |

**Choice:** (a). **Applied in the spec:** R-TF-006.

### Q-TF-8650 · A preset lists the hosts an answer names, not those a redirect reaches

Status: **Decided by the development agent on 2026-12-27** (package GAP-33) — selected from the options below; it stands until the owner
objects.

Context: both presets listed `objects.githubusercontent.com` and `release-assets.githubusercontent.com` for the redirect of a GitHub release.
An extra host is a host a document of the upstream may send the remote to (R-REPO-043). No answer names either; the second is the
`Location` of a release's download, the first appeared nowhere.

| Option | For | Against |
|---|---|---|
| **(a) Leave both out (chosen)** | The list says where an answer may send the remote, and no more; a redirect is followed as before; the preset of GitHub's releases lists none either ([Q-GENERIC-41](generic.md#q-generic-41--githubs-release-downloads-are-the-generic-formats-well-known-upstream)) | A registry that some day names the asset host itself needs an entry |
| (b) Leave out the first alone | The host a redirect does reach stays visible in the form | An entry with no effect on the fill, which allows an answer to name it |

**Choice:** (a) Leave both out.

**Applied in the spec:** R-TF-018.

### Q-TF-14790 · The key a remote version names is the newest check's

Status: **Decided by the development agent on 2027-01-01** — selected from the options below; it stands until the owner objects.

Context: a remote keeps the newest `SHA256SUMS` of a version and checks it each time it fetches a zip of the version or answers its version
document. Between two checks the upstream can sign with another key, begin to return keys, or return none any more. The version's details
name one key, `signedBy` with its `keyId`.

| Option | For | Against |
|---|---|---|
| **(a) Each check that passes records its key, none included (chosen)** | The details name the key of the `SHA256SUMS` the remote keeps; no column and no read more | The key a zip stored earlier was held to is not named any more |
| (b) The key of the first check stays | One write per version | It names a key that did not sign the stored `SHA256SUMS`, or none where there is one |
| (c) Name the key only where the digest it verified is the stored document's | Exact also while a newer `SHA256SUMS` does not verify | A column and a join for the time in which the version's document answers `502` anyway |

**Choice:** (a). A check that fails records nothing: the version answers `502` and names the key of the last check that passed. The check of
a version document writes only where the remote holds the version under another key. The other facts of the row stay those of the first
check. The signature panel and the gate read the signatures of the stored `SHA256SUMS`, not this key.

**Applied in the spec:** R-TF-016. Code: `RecordVerified` of [remote.go](../../../internal/formatdata/terraform/remote.go), `renewSigner` of
[mirror_handlers.go](../../../internal/formats/terraform/mirror_handlers.go). Test: `TestR_TF_016_TheKeyOfAVersionFollowsTheNewestCheck`
(integration area `terraformremote`).

### Q-TF-15400 · An object made for a SHA-1 collision refuses the commit

Status: **Decided by the development agent on 2026-12-27** (package GAP-17) — selected from the options below; it stands until the owner
objects.

Context: Quader reads a Git location's tree by the SHA-1 ids of its objects (Q-TF-102). Go's `crypto/sha1` computes the id and does not
say whether the content was made so that another content has the same id.

| Option | For | Against |
|---|---|---|
| **(a) `github.com/pjbgf/sha1cd`, a SHA-1 in Go that detects the attack (chosen)** | One module without dependencies; Go and Go assembly, so the images stay without cgo; the id of every other object is the same | One more module; about 2.5 times the time of `crypto/sha1`: 73 ms for a pack's 64 MiB |
| (b) Keep `crypto/sha1` and the gap | Nothing to maintain | An id that names two contents is taken for one |
| (c) The C library behind cgo | The original | The images are built without cgo |
| (d) A port of Quader's own | No module | Cryptographic code to keep and test for one caller |

**Choice:** (a), version 0.7.0. An object whose content shows an attack refuses the commit with `502 upstream_failed`, which names the kind
of the object; nothing is stored. Each object is checked, whole or built from a delta. The pack's trailer stays `crypto/sha1`: it shows a
damaged transfer and names nothing.

What was read of the module, in its own files: licence Apache-2.0, `sha1cd.go` derived from Go's SHA-1 under the Go authors' BSD licence;
version 0.7.0 of 2026-09-30; no requirement in its `go.mod`; its C code lies in the package `cgo`, which Quader does not import; its
pipeline runs the tests, CodeQL and a weekly fuzz run. The detection is Marc Stevens' counter-cryptanalysis: it knows the published ways to
make a collision, and a new one would pass. A repository that keeps the published collision files is not refused, because Git's header
before the content undoes the collision (checked with the four files of the module's tests).

**Applied in the spec:** R-TF-017. Code: [git_pack.go](../../../internal/formats/terraform/git_pack.go).

### Q-TF-15410 · A location that refuses the fetch is asked for once more

Status: **Decided by the development agent on 2026-12-27** (package GAP-17) — selected from the options below; it stands until the owner
objects.

Context: the stored download answer is asked for again after the metadata period, 600 s by default. A location can end sooner, as a
signed address of a file server may. A location whose credential Quader recognises is asked for at every fetch anyway
(Q-TF-108); any other one failed until the period ended.

| Option | For | Against |
|---|---|---|
| **(a) After a `401` or `403` of the location, ask the upstream once more and fetch from the location it names now (chosen)** | Needs no setting and no knowledge of the parameter that ends; costs nothing while a location works | A source that is private to the remote costs one small request more at each try |
| (b) A shorter metadata period | Exists | An operator must know the lifetime; more requests for every document |
| (c) Ask for the location at every fetch | Always fresh | A request more for every first fetch, most of them for nothing |

**Choice:** (a), bounded so that no loop is possible:

```mermaid
flowchart TD
  A[archive asked for, not stored] --> B[fetch from the stored location]
  B -->|answers| S[stored and served]
  B -->|401 or 403| C{SSH address, or its credential just read again?}
  C -->|yes| R[502 terraform_module_source_refused]
  C -->|no| D[ask the upstream for the download answer]
  D -->|the same location, or no answer| R
  D -->|another location| E[fetch from it, once]
  E -->|answers| S
  E -->|401 or 403| R
```

An answer the upstream gave since the request began is not asked for again. The new location is read, checked and stored as any other.
A download that runs without a client's request asks the upstream for the location again when the stored one is older than a minute, before
it waits for its turn, so it needs no second request.
A location that carries a credential removes the address kept for its archive, so the next download starts from the location and not from
an address of before.

**Applied in the spec:** R-TF-017. Code: `remoteArchive` of
[remote_module_handlers.go](../../../internal/formats/terraform/remote_module_handlers.go), `movedLocation` and
`prepareModule` of [remote_modules.go](../../../internal/formats/terraform/remote_modules.go).

### Q-TF-15420 · A remote's zip is covered only while the stored SHA256SUMS names it

Status: **Decided by the development agent on 2026-12-27** (package GAP-17) — selected from the options below; it stands until the owner
objects.

Context: a remote keeps one `SHA256SUMS` per version, the newest. A zip stored earlier was held to the one of its day. The panel listed the
newest beside every zip of the version, with its valid signature, also when it no longer named the zip.

| Option | For | Against |
|---|---|---|
| **(a) Read the stored document and list it only when its line for the file is the zip's SHA-256 (chosen)** | The panel says what is true now | One small read from the object store for each zip shown |
| (b) Keep the `SHA256SUMS` each zip was held to | The old signature stays beside its zip | A second store of documents for a case an upstream should never cause |
| (c) Refuse the zip | | It was verified at its fill, and its bytes did not change |

**Choice:** (a). The zip is served as before; its panel then shows no covering document. A stored document whose object is lost or damaged
covers nothing either, so the version's other signatures still show; an object store that does not answer is an error. The signature gate
does not read the lines: a signature of the role `registry` passes nothing, whether the document names the zip or not.

**Applied in the spec:** R-TF-016. Code: `Covering` of [signatures.go](../../../internal/formats/terraform/signatures.go).

### Q-TF-22290 · A source key reads only what its allow-list names

Status: **Decided by the development agent on 2026-12-27** (package GAP-17) — selected from the options below; it stands until the owner
objects.

Context: the upstream's download answer decides which repository, bucket or object a remote's source key fetches, so the key read
whatever its own rights allowed. The plan gives each key an optional list; two points were open.

| What an entry matches | For | Against |
|---|---|---|
| **(a) One thing and everything below it, at whole path segments (chosen)** | `acme` never names `acme-private`; no pattern to learn | Buckets that share the beginning of a name are listed one by one |
| (b) The beginning of the text | One entry for `acme-modules-eu` and `-us` | `acme` names `acme-private` as well, and nobody sees it |
| (c) Patterns with `*` | Every case | Whether `*` passes a `/` has to be explained |

| An S3 or Google object outside the list | For | Against |
|---|---|---|
| **(a) Asked for without the key (chosen)** | A public module in somebody else's bucket installs as before; it is what every host the key does not go to gets already | The store, not Quader, refuses a private one, so Quader's refusal adds that the list held the key back |
| (b) Refused | One rule with SSH | A list for the own bucket would stop every public one |

**Choice:** (a) and (a). SSH has no anonymous sign-in: a repository outside the list is refused before a connection. The rules:

- The object is read from the address that is sent, whichever way it writes the bucket, so what is compared is what is asked for.
- A name with an empty, a `.` or a `..` segment or a backslash is on no list, because a store may read it as another object's.
- A repository is the same with and without `.git`; a host is compared without case, a path and a bucket as written.
- An entry of `ssh.allowedRepositories` whose host and port `knownHosts` does not pin is refused at the write: it could never match.
- A credential the location brings itself is not the remote's key and asks no list, and neither does GitHub, GitLab or Bitbucket, whose
  SSH addresses are fetched over HTTPS without the key (Q-TF-104).
- A version already stored stays: the list decides what is fetched, not what Quader serves.

**Applied in the spec:** R-TF-017. Code: `AllowsBucket` and `AllowsRepository` of
[source_lists.go](../../../internal/repository/source_lists.go), asked by `AllowedSource`, `SourceContext` and `KeyWithheld` of
[source.go](../../../internal/proxy/upstream/source.go), where the key is added to a request.

### Q-TF-22300 · A wider allow-list asks for its key again

Status: **Decided by the development agent on 2026-12-27** (package GAP-17) — selected from the options below; it stands until the owner
objects.

Context: a write may keep a stored key it cannot read (`{"set": true}`) while where the key goes stays (Q-REPO-503, Q-REPO-740,
Q-TF-120). An allow-list is one more thing that decides it.

| Option | For | Against |
|---|---|---|
| **(a) An entry the stored list does not name, or a list emptied, asks for that key again (chosen)** | Whoever limited the key keeps the limit; the rule of a new host | Whoever adds a bucket types the key |
| (b) Every change of the list | No comparison | A narrower list asks for a key nothing new is read with |
| (c) The list changes freely | Less typing | A project's Owner lifts the limit an administrator set for a key the Owner never saw |

**Choice:** (a), for that key alone. The first list on a key without one, a folder of a listed bucket and an entry less keep the key.

**Applied in the spec:** R-TF-017, [R-REPO-033](../repositories-and-proxy.md). Code: `widerLists` of
[delegated.go](../../../internal/repository/delegated.go).

### Q-TF-36010 · A download without a client holds a location's credential in memory until it ends

Status: **Decided by the development agent** on 2027-01-01 (SRF-TFSTOREDGRANT-1, SRF-TFBACKGROUNDREASK-1) — selected from the options
below; it stands until the owner objects. **Built.** R-TF-017, Q-TF-108, Q-TF-15410.

Context: a location's credential is read again for the fetch that needs it and held on the client's archive request (Q-TF-108). The
download queue, a mirror and a sync fetch an archive without such a request, and a module of another Quader carries a grant at every
download.

| Option | For | Against |
|---|---|---|
| (a) The replica that read the location again keeps it in its memory until the download ends, at most a minute and at most 1,024 of them (chosen) | Every module downloads ahead as it does for a client; nothing is stored | The credential lies in the process while the download runs |
| (b) Such a module is fetched for a client only | No place beside the request | No download ahead, mirror or sync of it |
| (c) A new hook of the format contract around a background fill | The credential ends with the fill | A contract for one format's case |

**Choice:** (a). A later answer for the version replaces the held one. A location is dropped from the memory when its download ends. A
replica whose memory is full does not start a further such download and says that it has no room; it never reports that as a failure of the
upstream. A full memory keeps no further location: that download waits as one the replica has no room for and starts again from a fresh
location. So does one whose minute ended before its turn came. A replica that stops forgets them. A location without a credential is read
again when the stored answer is older than a minute, one small request for each archive.

**Applied:** `storedLocationOf` and `moduleSourceOf` of [remote_modules.go](../../../internal/formats/terraform/remote_modules.go),
[locations.go](../../../internal/formatdata/terraform/locations.go). Tests: `TestR_TF_017_ADownloadWithoutAClientStartsFromTheUpstreamsLocation`,
`TestR_TF_017_ADownloadWithoutRoomForItsLocationWaits`, `TestR_TF_017_ALocationIsHeldForItsFetchAlone`,
`TestR_TF_017_TheContextOfAGateEndsWithTheFill`, `TestR_TF_017_EveryParameterOfADownloadGrantIsACredential` (unit).

### Q-TF-51480 · Every text of a documentation page is replaced after it is decoded

Status: **Decided by the development agent** on 2027-01-02 (SRF-PROVIDERDOCTEXT-1) — selected from the options below; it stands until the
owner objects. **Built.** R-TF-023, R-TF-024.

Context: a page is stored as text, which holds neither a NUL nor bytes that are no UTF-8. A quoted value of the front matter and a string
of an index may spell either as an escape.

| Option | For | Against |
|---|---|---|
| (a) One replacement, by U+FFFD, for the page, for each value after its escapes are decoded and for the index's texts (chosen) | Every page is stored, whatever its header spells; one helper | The reader sees the replacement character |
| (b) Refuse such a page | The author is told | A provider's documentation fails on one character of one page; a remote's author is not there to be told |

**Choice:** (a). The values are cut after the replacement, so each stays within its bound.

No fetched page is set aside because the database refuses it: a page's kind and name are checked before, its texts are replaced and cut to
the bounds of the columns, and a page that is held already is passed over, so no content is left that the database refuses.

**Applied in the spec:** R-TF-023, [terraform.md](../../security/terraform.md). Code: `columnText` of
[read.go](../../../internal/formats/terraform/providerdocs/read.go). Test: `TestR_TF_023_ThePagesValuesHoldTextAColumnTakes` (unit).

## What this does not cover

The gaps of what is built are on the security page [terraform.md](../../security/terraform.md#what-this-does-not-cover), the remote
modules' H-2965 and H-3739 among them. Below are H-2962 and H-2964, gaps of the design that are live since TF-4 built
the provider publish, and the gaps of mechanisms that are not built.

### H-2962 · A deploy permission on a Terraform repository runs code in every pipeline that installs from it

Live with R-TF-006 and R-TF-008. The client's signature check proves only that a provider came through Quader (Q-TF-8): whoever may
deploy to `infra/tf-local` (a person, a stolen CI token of a mapping that grants `deploy`) publishes a provider that every pipeline runs
with its cloud credentials. Versions are immutable and the publish is audited (`package.published`); the signature gate of a repository
(R-SIG stage 3) can require a verified publisher signature over the zips (Q-SIG-440), which is the mitigation available today.

### H-2964 · Provider binaries are not scanned for known vulnerabilities

Live with R-TF-006. A provider is a Go executable; no advisory ecosystem covers Terraform providers (Q-TF-17), and the image scanner
does not read zips. A provider built with a vulnerable Go module shows no finding.

