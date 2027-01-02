# The Terraform format

The format `terraform` ([formats/terraform.md](../spec/formats/terraform.md)): the registry protocols of Terraform and OpenTofu. Built is
the local class with modules (TF-3) and providers (TF-4): the publish of a module archive and of a provider release, discovery on a host
bound to the repository and by path, the module and provider registry protocols with the download grant on every URL a client fetches
without its credential, the repository's signing key, delete, restore and the reindex of modules; and the client surface of both (TF-5):
the snippets on the bound host, the CI snippet, the bound host in the repository's read, the screens with the signing-key panel and a
provider's platforms, and the e2e set with three clients; the key rotation (TF-9); the remote class: a remote of a registry
serves its upstream's providers through the network mirror protocol, each version verified before a zip is fetched (TF-6), and its
upstream's modules, each kept as a stored archive fetched from GitHub, an HTTPS archive or a Git repository over HTTPS, never a
location handed to a client (TF-7, LO-110, [below](#a-remotes-modules)); and the virtual class (TF-8): one
address for a team's modules and providers, merged over its members; and a module's README, views, inputs and outputs on its pages (TF-DOC, FC-28, FC-29,
[below](#a-modules-readme-and-views)). The status line of each requirement says which package builds what. The format contract is [formats.md](formats.md); the security view is
[security/terraform.md](../security/terraform.md).

## What has to be in your head first

- **A module is one archive, stored once.** `PUT <repo URL>upload/modules/<ns>/<name>/<system>/<version>` stores the body as the item
  `modules/<ns>/<name>/<system>/<version>/archive.<tar.gz|zip>`; the type is the body's first bytes, never `Content-Type`
  ([archive.go](../../internal/formats/terraform/archive.go) `readArchive`). The publish answers synchronously, as Debian's does: the
  archive is read through `untrusted` before anything is stored, and a refusal stores nothing.
- **A provider version is one multipart request, sealed by it.** `PUT <repo URL>upload/providers/<ns>/<type>/<version>` carries the zips,
  the manifest and optionally the publisher's `SHA256SUMS` and signature, each part named by its file name
  ([provider_upload.go](../../internal/formats/terraform/provider_upload.go)). Each zip is inspected as it is spooled; Quader renders
  `SHA256SUMS` from its own digests and signs it with the repository's primary key through the data port (`Store.Sign`), then commits the
  first zip as the lead with every other file as a `Companion`, so one transaction stores the whole version.
- **The package name is the address in lower case.** A module is `<ns>/<name>/<system>` (namespace and name fold, the system must
  already be lower case, [names.go](../../internal/formats/terraform/names.go)); a provider `<ns>/<type>`, both folded
  ([provider_names.go](../../internal/formats/terraform/provider_names.go)). Three segments and two never collide. The ownership's
  namespace rule uses `/`, so a claim of `acme` covers both kinds.
- **The documents come from the generic versions.** The version lists read `Host.Packages().Versions` and order by
  [version](../../internal/formats/terraform/version/version.go) precedence; a module's download answer reads the archive's type from
  the version's `attributes` (`{"archive":"tar.gz"}`), a provider's reads `providerAttributes` (`kind`, `protocols`, `platforms` with file,
  SHA-256 and `h1:`, `signedBy`), both written by `OnCommit`. Only the provider's download answer reads a row of the format: the public
  key of `signedBy` (`Store.PublicKey`).
- **The format's tables are for the screens, the tombstones, the reindex and the key.** `tf_versions`, `tf_files` and `tf_tombstones`
  (migration [00228](../../internal/meta/postgres/migrations/00228_terraform_versions.sql), extended by
  [00230](../../internal/meta/postgres/migrations/00230_terraform_providers.sql) with `protocols`, `signed_by` and `h1`, by
  [00235](../../internal/meta/postgres/migrations/00235_terraform_module_readme.sql) with a module's `readme` and `readme_file`) are written by
  the storage hooks in the transaction that writes or removes the item; `tf_signing_keys` (00230) by the creation hook;
  `tf_doc_sets` and `tf_doc_pages` ([00236](../../internal/meta/postgres/migrations/00236_terraform_provider_docs.sql)), a provider
  version's documentation, by the provider's `OnCommit` and the reindex, and removed with `tf_versions` by its cascade.
- **Every local repository has a key from its creation.** `bindTerraformCreateHook` of
  [wire_formats.go](../../internal/app/wire_formats.go) registers the creation hook (Q-REPO-273, Q-REPO-520); `CreateFirstKey` of
  [keys.go](../../internal/formatdata/terraform/keys.go) generates an ECDSA P-256 key dated an hour before the database's clock, seals the
  private key with the key ring bound to the row's ID and records `terraform.signing_key.created`. A repository inserted by SQL, as the
  integration fixtures do, has no key, and a provider publish to it answers `409 conflict`.
- **Discovery is a declared bound path.** `catalog.Facts.BoundPaths` lists `/.well-known/terraform.json`; the route of that template
  answers at the root of a bound host and below the repository's path ([formats.md](formats.md#a-path-at-the-root-of-a-bound-host)). An
  anonymous caller who may not read the repository gets `login.v1` on the bound host alone, by path the `401` of every name.
  The document names `modules.v1` and `providers.v1` as the repository's full path on either host: `Host.Links` drops the project and
  the key only for the registry root.
- **Every URL a client fetches without its credential carries the token's grant.** The module download hands
  `rq.Host.DownloadGrants().URL` the archive's absolute address, the provider download the addresses of the zip, `SHA256SUMS` and its
  signature; only the archive route, the provider's zip route and its file route declare `DownloadGrant`
  ([formats.md](formats.md#what-a-download-grant-needs-of-a-format)).
- **Only the zip declares a client digest.** `terraform.provider.zip` declares `ClientDigest` (both clients compare the zip with `shasum`
  and its line of the signed `SHA256SUMS`), so with the signed links on it may go by a link; `SHA256SUMS` and its signatures stay on
  `terraform.provider.file` and always stream. `matchProviderFile(zip)` tells the two routes of one template apart by the file's kind
  ([Q-TF-86](../spec/formats/terraform.md#q-tf-86--a-providers-zip-is-a-route-of-its-own-the-one-that-declares-a-client-digest)).
- **The publisher's files are kept, never served.** They are stored below `providers/<ns>/<type>/<version>/publisher/`, which no route
  matches, the documentation's archive among them (read again only by the reindex); [signatures.go](../../internal/formats/terraform/signatures.go) declares the publisher's signature to the signature layer
  (Q-SIG-440), so a gate judges a provider zip by it and refuses a module archive.
- **Immutable, with tombstones.** The same bytes again answer `200`, other bytes (or another set of platforms) `409
  terraform_version_exists`; a trash or a delete of any file of a version writes a tombstone for the whole version, after which the
  number answers `409 terraform_version_deleted`; a restore from the trash clears it.

```mermaid
flowchart LR
  client[curl / CI job] -- "PUT upload/modules/…" --> upload[upload.go<br/>names, version, deploy, readArchive]
  client -- "PUT upload/providers/… (multipart)" --> pupload[provider_upload.go<br/>parts, zips, SHA256SUMS]
  pupload -- "Store.Sign (primary key)" --> keys[(tf_signing_keys)]
  upload -- "Ingest().Commit(CreateOnly)" --> items[(items)]
  pupload -- "Commit(lead zip + Companions)" --> items
  items -- "OnCommit (hooks.go)" --> rows[(packages, package_versions<br/>tf_versions, tf_files<br/>tf_doc_sets, tf_doc_pages)]
  ui[screens] -- "getTerraformProviderDocs, …DocPage (wiki)" --> docsapi[terraform_docs.go] --> rows
  tf[terraform / tofu] -- "GET …/versions" --> handlers[handlers.go<br/>provider_handlers.go]
  handlers -- "Packages().Versions" --> rows
  handlers -- "Store.ServedKey, StoredSignature" --> keys
  tf -- "GET /.well-known/terraform.json (bound host)" --> handlers
  tf -- "GET …/download → URLs + grant" --> handlers
  tf -- "GET archive, zip, SHA256SUMS, .sig ?qdr_… (no credential)" --> items
  create[repository creation] -- "creation hook" --> keys
  reindex[job terraform-reindex] -- "path + item + README (modules), proven files (providers)" --> rows
  resign[job terraform-resign] -- "signature of the next key" --> sigs[(tf_signatures)]
```

## Files

| File | Responsibility |
|---|---|
| [format.go](../../internal/formats/terraform/format.go) | The descriptor (classes `local`, `remote` and `virtual`, clients `terraform` and `tofu`, namespace rule `/`, `untrusted.Limits`), the eleven routes, `Classify`, `PackageDocumentPath` and its two rewrite rules, `StoredPath` (a client's path to the layout's, Q-REPO-689) |
| [names.go](../../internal/formats/terraform/names.go) | The module address grammar of R-TF-003 (held against terraform-registry-address v0.5.0), `Normalize`, the stored layout (`ArchivePath`, `ParsePath`) |
| [provider_names.go](../../internal/formats/terraform/provider_names.go) | The provider address grammar, `Provider`, the stored layout of a provider version (`ProviderFilePath`, `ParseProviderPath`, the folder `publisher/`), `SigningKeyPath` |
| [version/](../../internal/formats/terraform/version/version.go) | A leaf: SemVer 2.0.0 without build metadata, the leading `v` of an upload, the memcmp-ordered key of `versionkey` |
| [archive.go](../../internal/formats/terraform/archive.go) | `readArchive`: zip or tar.gz by the first bytes, regular files and directories only (`uploadedLink` says what to do about a link, Q-TF-122), no absolute name or `..`, a configuration file at the root (Q-TF-6); the README at the root and the views, read in the same pass (`tarNames` with a `moduledoc.Collector`; `zipNames` checks a zip's names and hands back the opened archive, which `zipDocs` reads once at the module's root) |
| [moduledoc/](../../internal/formats/terraform/moduledoc/moduledoc.go) | A leaf the format and its data port share: the ranking of a README's names at the module's root (`Rank`), the bound and the clean-up of its text (`Text`, `rows.MaxReadmeBytes`), the readers `FromTarGz`, `FromZip`, `FromZipReader`, the archives' `Limits`; the `Collector` that reads the root's README and the views `modules/<name>`, `examples/<name>` below a given root (R-TF-022, Q-TF-88), and their `.tf` files for hclread |
| [hclread/](../../internal/formats/terraform/hclread/hclread.go) | A leaf on `github.com/hashicorp/hcl/v2`: `Read` turns one directory's `.tf` files into `rows.Interface` (inputs, outputs, `required_version`, provisioners, skipped files), the guards on the lexed tokens and `DefaultLimits` (Q-TF-90); `IsSource` names the files it reads |
| [upload.go](../../internal/formats/terraform/upload.go) | The module publish and `Inspect`: `deploy` on the path the first bytes complete (`archiveType`) before the body is spooled (Q-TF-160); `201` with the answer of R-TF-004, `200` for the same bytes, `409` otherwise; the item properties `terraform.*` |
| [provider_files.go](../../internal/formats/terraform/provider_files.go) | The multipart body of a provider publish: the release's file names, the parts' bounds, the manifest's protocols |
| [provider_zip.go](../../internal/formats/terraform/provider_zip.go), [h1.go](../../internal/formats/terraform/h1.go) | A provider zip through `untrusted.NewZip` with the bounds measured on hashicorp/aws; the `h1:` hash as Terraform records it |
| [sums.go](../../internal/formats/terraform/sums.go) | `SHA256SUMS` rendered from Quader's digests; the check of a publisher's `SHA256SUMS` (Q-TF-28) |
| [provider_upload.go](../../internal/formats/terraform/provider_upload.go) | The provider publish: `deploy` on a stored path before its bytes are kept (Q-TF-160), the checks in their order, the signature, the lead and its `Companions`, the answer |
| [handlers.go](../../internal/formats/terraform/handlers.go) | Discovery, the module version list, the download answer and the archive; the ETag of a document |
| [provider_handlers.go](../../internal/formats/terraform/provider_handlers.go), [provider_docs.go](../../internal/formats/terraform/provider_docs.go) | The provider version list, the download answer with its three granted URLs and the signing key, the provider files, `signing-key.asc` |
| [hooks.go](../../internal/formats/terraform/hooks.go) | `OnCommit` (a module's or a provider's generic version with its `attributes`, a companion's link, the format's rows, `package.published`), `OnItemsRemoved` (the tombstone of each version a file belongs to, and the rows' deletion at a delete; of a remote, the version with its last cached file, `cachedversions.Settle`), `OnItemsRestored` (the tombstone cleared; a restored provider version signed with the keys that sign now by `signRestored`, or, when its live files do not prove it, `terraform-reindex` queued by `Store.QueueReindex`) |
| [copy.go](../../internal/formats/terraform/copy.go), [internal/formatdata/terraform/copy.go](../../internal/formatdata/terraform/copy.go) | The copy of a version (R-TF-011): `VersionClosure` (the version's files without the publish's `.sig`; a rename and a remote's provider refused), `OnItemsCopied` (the target's tombstone and stored version decided as a publish, the copied `SHA256SUMS` checked and signed with the target's keys as rows, Q-TF-84), `Store.CopyVersion` (the rows, files and documentation set by SQL) |
| [errors.go](../../internal/formats/terraform/errors.go) | `WriteError` as problem details and the format's codes `terraform_*` |
| [signatures.go](../../internal/formats/terraform/signatures.go) | The publisher's signature over its `SHA256SUMS` (role `publisher`) and a remote's upstream signature over the stored one (role `registry`), the gate's kinds, the remote's `SHA256SUMS` as the document that covers the zips it names (`Covering`, which reads its lines, Q-TF-15420), every module archive and provider zip attested, a remote's below `mirror/` included ([signatures.md](../spec/signatures.md) R-SIG-002, R-SIG-044, R-SIG-063, Q-SIG-440, Q-SIG-499) |
| [providerdocs/](../../internal/formats/terraform/providerdocs/read.go) | The documentation's reader (R-TF-023): `Read` over `untrusted.NewTarGz`, the two layouts and their kinds, `FrontMatter` (a subset of YAML, nothing resolved), `columnText` (each decoded text made one a text column takes, Q-TF-51480), `Callouts` (`->`, `~>`, `!>` as quotes), `Index` (the groups by kind, subcategory, slug); the fixture of `testdata` is `tfplugindocs`' output for terraform-provider-null v3.2.4 |
| [providerdocs/fetch.go](../../internal/formats/terraform/providerdocs/fetch.go) | The OpenTofu Registry's documentation (R-TF-024): `SourceOf` (which origin has a source), `ParseIndex` (the entries in the screen's order, `MaxPages`, the licence, a withheld version), `Source.Index` and `Source.Page` over a `Getter` with their bounds, `RegistryPage` (an error page is not served) |
| [internal/formatdata/terraform/docs_fetch.go](../../internal/formatdata/terraform/docs_fetch.go) | The job `terraform-provider-docs`: `ProviderDocsHandler`, its pace, batches and outcomes; `QueueProviderDocs`, `startRegistrySet`, `addRegistryPages` and `ResumePort` (the entry of the task `describe`) are in [docs.go](../../internal/formatdata/terraform/docs.go) |
| [internal/formatdata/terraform/docs.go](../../internal/formatdata/terraform/docs.go), [internal/api/v1/terraform_docs.go](../../internal/api/v1/terraform_docs.go) | The set's statements (`putDocSet`, `DocHead`, `DocIndex`, `DocPage`); the two operations, the candidates of a virtual repository by `docsCandidates` with the wiki's check per member, the page rendered by `readme` with a strong ETag |
| [web/…/terraform-docs.ts](../../web/src/app/views/packages/terraform-docs.ts), [terraform-docs-model.ts](../../web/src/app/views/packages/terraform-docs-model.ts) | The tab **Documentation** of a provider version: the index with its filter from 12 pages, one page per `?doc=<kind>/<slug>` |
| [view.go](../../internal/formats/terraform/view.go), [cleanup.go](../../internal/formats/terraform/cleanup.go) | The package view (precedence, stored versions; the details of a version: a module's archive, a provider's protocols, platforms with file, `zh:` and `h1:`, `signedBy` and `keyId`) and the release line of the cleanup |
| [setup.go](../../internal/formats/terraform/setup.go), [guide/](../../internal/formats/terraform/guide/) | The snippets of both clients on the bound host (`SetupData.BoundHost`): `TF_TOKEN_<host>` per shell through the template function `hostvar`, the client's own login where the endpoint of the host offers it (`SetupData.CodeLogin`), the `credentials` block a shell appends for a host with a port, the module call, the provider's requirement with its local name `<package-leaf>`, `init`, the publish of a module and of a provider's release directory; a version page's install by its kind (`required-providers`, `provider-unbound` of the kind `provider`); without a bound host the sentence of how one is bound. The guide names the bound host the same way, its token section one per client ([Q-TF-35](../spec/formats/terraform.md#q-tf-35--the-token-of-the-bound-host-goes-into-tf_token_host-per-shell-or-a-credentials-block-the-shell-writes), [Q-TF-36](../spec/formats/terraform.md#q-tf-36--a-providers-local-name-is-the-last-segment-of-its-address-written-by-a-placeholder-of-the-core)) |
| [internal/formats/setup.go](../../internal/formats/setup.go) `HostVariable`, `SetupFuncs`, `SetupPackageLeafRef`; [endpoint.go](../../internal/httpserver/endpoint.go) `BoundHost` | The variable's name of a host (punycode, `.` as `_`, `-` as `__`, none with a port), the placeholder of a package's last segment, and the host an endpoint binds to a repository, with the port of its base URL (ADR-346) |
| [mappings_snippet_providers.go](../../internal/ci/mappings_snippet_providers.go) `terraformScript` | The CI snippet's job of `format=terraform`: the export after the exchange, the block for a port, `terraform init -input=false`; the handler passes the bound host and its variable (`SnippetHosts.Registry`) |
| [repositories_api.go](../../internal/api/v1/repositories_api.go) `boundHost` | The repository's read names the host the request's endpoint binds to it, or the endpoint its client setup names (Q-EP-64020), in the document and the consumer view; the tag carries a hash of it ([Q-REPO-533](../spec/repositories-and-proxy.md#q-repo-533--the-read-of-a-repository-names-the-host-its-endpoint-binds-to-it-computed-per-request)) |
| [web/src/app/api/terraform-api.ts](../../web/src/app/api/terraform-api.ts), [terraform-signing-keys.ts](../../web/src/app/features/repositories/terraform-signing-keys.ts) | The signing-key panel on the tab Details of a local repository: each key named by its creation, its state and algorithm, its fingerprint and key ID behind its button, the public key to copy; for whoever manages the repository the folded section **Key rotation** (generate, import, sign, promote, remove) |
| [repository-content.ts](../../web/src/app/features/repositories/content/repository-content.ts), [client-setup.ts](../../web/src/app/features/setup/client-setup.ts) | The bound host in the header of a Terraform repository's page ("No host bound" without one), and as the setup page's address |
| [terraform-platforms.ts](../../web/src/app/views/packages/terraform-platforms.ts), [version-metadata.ts](../../web/src/app/views/packages/version-metadata.ts) | A provider version's page: its protocols and the key ID among the facts, the table of its platforms with their file, its `zh:` and `h1:` behind the file's button to copy |
| [port.go](../../internal/formats/terraform/port.go), [rows/](../../internal/formats/terraform/rows/rows.go) | The data port the format declares (rows, the keys' `Sign`, `PutSignatures`, `ServedKey`, `StoredSignature`, `Keys`, `RecordPublished`, the restore's `LiveDigests` and `CanSign`) and its values; `RenderSHA256SUMS` and `ResignedSigName` |
| [internal/formatdata/terraform](../../internal/formatdata/terraform/store.go) | The data port over the statements of [terraform.sql](../../internal/meta/postgres/queries/terraform.sql), the tables' backup class `data`, the keys ([keys.go](../../internal/formatdata/terraform/keys.go)) and their reseal in the key ring's rotation ([reseal.go](../../internal/formatdata/terraform/reseal.go)) |
| [rotation.go](../../internal/formatdata/terraform/rotation.go), [resign.go](../../internal/formatdata/terraform/resign.go) | The changes of the keys (`CreateNext`, `Promote`, `RetireNext`, `Resign`) and the job `terraform-resign`; `NewKey`, the imported secret the API hands the port, lives here and not in the format's `rows` (Q-ARCH-1503) |
| [reindex.go](../../internal/formatdata/terraform/reindex.go), [reindex_providers.go](../../internal/formatdata/terraform/reindex_providers.go) | The job `terraform-reindex`: the modules, then the provider versions |
| [reindex_read.go](../../internal/formatdata/terraform/reindex_read.go) | What a step reads of the object store before its transaction ([Q-ARCH-150040](../spec/architecture.md#q-arch-150040--what-a-hook-needs-of-a-stored-document-is-read-before-its-transaction-and-the-documents-digest-compared-in-it)) |
| [internal/api/v1/terraform_keys.go](../../internal/api/v1/terraform_keys.go) | The management operations of a repository's keys: `listTerraformSigningKeys`, `createTerraformSigningKey`, `resignTerraformSigningKey`, `promoteTerraformSigningKey`, `retireTerraformSigningKey` |
| [remote.go](../../internal/formats/terraform/remote.go) | The remote adapter: the upstream's discovery document, the stored paths and their upstream URLs, `BeforeArtifact` (the verified SHA-256 a fetched zip must have), `InspectFill` (a fetched zip checked as an uploaded one), the probe (a `HEAD` of a zip, Q-TF-43), the token sent only to the registry's host |
| [mirror_handlers.go](../../internal/formats/terraform/mirror_handlers.go), [mirror_docs.go](../../internal/formats/terraform/mirror_docs.go) | The three routes of the network mirror below `mirror/v1/<hostname>/`: the version list (the upstream's and the held versions), a version's document with `zh:` and `h1:`, the zip; the upstream's documents read and the mirror's rendered |
| [mirror_verify.go](../../internal/formats/terraform/mirror_verify.go) | `verifyRelease`: the signature over `SHA256SUMS` with the keys of the upstream's download answer, then the zip's line against its `shasum`; a refusal answers `502 terraform_upstream_unverified` |
| [mirror_names.go](../../internal/formats/terraform/mirror_names.go) | The origin address of a mirrored provider (`<hostname>/<ns>/<type>`, R-TF-019) and its stored layout below `mirror/` |
| [catalogue.go](../../internal/formats/terraform/catalogue.go) | The remote's catalogue (the upstream's version list of a provider) for the search of a remote |
| [port_remote.go](../../internal/formats/terraform/port_remote.go), [internal/formatdata/terraform/remote.go](../../internal/formatdata/terraform/remote.go) | `RecordVerified`, the row of a verified version in a transaction of its own, which takes the key of every check that passes (Q-TF-14790), `KeysStored`, the recheck of a version's signature when `OnFill` stores a download answer with other content (Q-SIG-80730), `RemoteSums`, the stored `SHA256SUMS`'s digest and the verifying key for the signature panel and the gate (Q-SIG-499), `StoredDocument`, a stored document read whole (one whose object is lost or damaged is an error `errs.ContentLost` knows), and the remote's purge of its rows (R-BAK-008); migration [00233](../../internal/meta/postgres/migrations/00233_terraform_remote_versions.sql) lets a provider version carry no signer |
| [virtual.go](../../internal/formats/terraform/virtual.go) | The virtual adapter: `Strategy` (the two version lists merged, everything else the first member's), `LocalDocument` (a local member's list as it answers it), `Merge` over the members' answers in the protocol's shape, `heldEntries` of a member left out, `ArtifactPrefix` |
| [virtual_handlers.go](../../internal/formats/terraform/virtual_handlers.go) | The registry protocols on a virtual repository: `planMembers` (local members first), `walkMembers`, the merged lists, a module's download from the first member that answers with the archive's URL rewritten to name that member, the archive from the member it names (`virtualArchive`), a provider's download answer and files from `localWinner` |
| [virtual_mirror.go](../../internal/formats/terraform/virtual_mirror.go) | The network mirror on a virtual repository: `boundLocals` (a local member's provider only under a host `EndpointFacts.HostRoot` binds to it or to the virtual repository), the remote members by their own handlers, the zip through the engine's tiers and its probe |
| [shadow.go](../../internal/formats/terraform/shadow.go) | The shadowing check of a first version (`checkShadowing`), the guard the commit reads (`firstVersion`), and what `package.published` records of it |

## A remote's providers

- **The client names the mirror, not the registry.** A remote answers the network mirror protocol at `<repo URL>mirror/v1/`; the
  setup's snippet `<client>.mirror.configure` writes the `provider_installation` block with that URL and, for a repository that needs a
  credential, the `credentials` block of the mirror's host. The setup templates are per class (`SetupTemplate.Classes`,
  `formats.SetupTemplatesOf`, ADR-351): a remote shows the mirror's snippets, a local the registry's.
- **Only the upstream's host.** The mirror's path names the provider's origin hostname; a remote answers only for its upstream's
  (`mirrorProviderFor`), and stores the provider as `<hostname>/<ns>/<type>` below `mirror/`, so two upstreams' providers of the same
  name never meet.
- **Verified before fetched.** A version's document makes the remote read the upstream's download answer of one platform,
  `SHA256SUMS` and its signature (as remote metadata the engine stores and revalidates) and verify them with `verifyRelease`; where the
  remote holds the version under another key, `renewSigner` records this one. A zip's fetch makes the same check and writes
  the version's row through `RecordVerified`. The zip is fetched once, from the address the download answer named, and the engine
  compares its bytes with the verified SHA-256 while it is fetched; `InspectFill` then runs the upload's zip check. A version that does
  not verify answers `502 terraform_upstream_unverified` and stores nothing.
- **What the remote holds stays listed.** The version list is the upstream's versions and the held ones; a version the upstream
  dropped is served from the rows and files the remote holds.
- **The token reaches the registry only.** A remote's credential goes to the upstream's registry host, never to the release hosts the
  download answers name (`extraHosts` admits them as fetch targets).
- **The documentation follows the zip** (R-TF-024). `commitMirrorZip` enqueues the job `terraform-provider-docs` in the zip's
  transaction (`QueueProviderDocs`: queue `index`, coalesced per version, skipped while the set is complete) for a provider whose origin
  `providerdocs.SourceOf` knows: only `registry.opentofu.org`, read from `api.opentofu.org`, an extra host of the preset (Q-TF-94).
  `ProviderDocsHandler` ([docs_fetch.go](../../internal/formatdata/terraform/docs_fetch.go)) asks through `Host.BackgroundUpstream`:
  the index, then each page neither held nor kept as not served, one at a time and `docsPace` apart, written `docsBatch` at a time. A
  page the upstream does not serve goes into `not_served` and out of `listed`, for good (Q-TF-117). A set whose job ended after its
  attempts is taken up by the task `describe` (`ResumePort` in [docs.go](../../internal/formatdata/terraform/docs.go), Q-TF-116): at most
  five times without a run adding a page (`resumes`). Once they are spent, or a set holds 5,000 pages, `TerraformDocSet` answers
  `fetch_stopped`, the index's `fetchStopped`, and the screen stops reading it again (Q-TF-118).

```mermaid
sequenceDiagram
  participant M as commitMirrorZip
  participant Q as jobs (index)
  participant H as ProviderDocsHandler
  participant U as api.opentofu.org
  participant D as tf_doc_sets / tf_doc_pages
  M->>Q: QueueProviderDocs (same tx)
  Q->>H: run
  H->>U: index.json
  H->>D: startRegistrySet (listed less not_served, licence) → held, not served
  loop each page neither, 50 ms apart
    H->>U: <kind>s/<name>.md
  end
  H->>D: addRegistryPages per 50 (pages += n, listed -= not served, resumes = 0)
  Note over Q,D: job ended after its attempts, set in part: describe's ResumePort queues it again, resumes += 1, at most 5
```
| [module_location.go](../../internal/formats/terraform/module_location.go) | A remote module's location: `parseUpstreamSource` and, for a location that is not fetched, `parseModuleSource` (every form as both clients' detection and go-getter read it, or refused with the reason, Q-TF-100), `parseGitHubLocation` (the GitHub forms Q-TF-60 translates), the codeload address, `withDirectory` (`//<dir>` before the grant), `quoteLocation` (a location in a problem, without query and user information) |
| [remote_modules.go](../../internal/formats/terraform/remote_modules.go) | The remote's module documents: the upstream's addresses below `modules.v1`, `acceptLocation` (the download answer as `{"location":…}`), `prepareModule` (the URL map of each source; none for a location with a credential, and an address of before is dropped), `moduleSourceRequest` (the archive's and the refs' requests, built from the stored location), the archive's gate (`moduleBeforeArtifact`, `gitCommitOf`), `movedLocation` (the location asked for once more after a `401` or `403`, Q-TF-15410), `acceptModuleArchive` (the reader by the first request: Git's pack, codeload's rewrite, an archive as served) and the inspection of the stored archive, tar.gz with contained links (Q-TF-122) or zip |
| [git_source.go](../../internal/formats/terraform/git_source.go) | Git's smart HTTP, protocol version 2 (Q-TF-102): pkt-lines, `lsRefsRequest` and `parseLsRefs` into the stored refs document, `resolveRef` (Q-TF-103), `fetchRequest`, the side bands of the fetch's answer |
| [git_pack.go](../../internal/formats/terraform/git_pack.go) | The pack reader: header, objects, offset and reference deltas, the trailer, the bounds (`gitBounds`); `newObjectHash`, the SHA-1 of the object ids that detects a collision attack (Q-TF-15400); `commitTree` and `treeArchive` (the commit's tree, read and bounded whole, then written as a tar.gz with each link as a copy; submodules and `.git` refused); `acceptGitPack`, the reader `AcceptResponse` puts around a fetch |
| [module_repack.go](../../internal/formats/terraform/module_repack.go) | `acceptGitHubArchive`: codeload's archive rewritten as it arrives, without its top directory and the PAX global header, each entry checked and kept with its mode (Q-TF-61, Q-TF-65); `repackModule` keeps the compressed bytes (`keptBody`) and reads them again for the copies when the archive holds a link; the bounded reader's option `GlobalHeaders`, which admits that one form (Q-ARCH-1599), is in [untrusted/tar.go](../../internal/formats/untrusted/tar.go) |
| [module_links.go](../../internal/formats/terraform/module_links.go) | `linkTree`: the names and links of a repository's tree in, for each link the entries it is stored as, "left out" or a refusal out (`resolve`), within the bounds of the archive; both writers above use it (Q-TF-121) |
| [module_sources.go](../../internal/formats/terraform/module_sources.go) | The forms beyond GitHub's archive (Q-TF-104 to Q-TF-110): `detectShorthand`, `gitSource`, `sshSource`, `archiveSource`, `s3Source`, `gcsSource`, `hgSource`; `stripLocationSecrets` (the stored location without its credential, Q-TF-108) |
| [location_hold.go](../../internal/formats/terraform/location_hold.go) | What one archive request keeps of a version's location (`withHeldLocations` in the `archive` handler): the full one of a credential-carrying download answer (`holdLocation`, `heldLocation`), and the stored one it fetched from, to compare after a refusal (`noteStoredLocation`, `notedLocation`). A fill without that handler (`hasPlace`) holds the full one in the data port until the fill ends, at most a minute (`Store.HoldLocation`, false when the replica has no room, and the fill waits; [locations.go](../../internal/formatdata/terraform/locations.go), Q-TF-36010) |
| [module_transcode.go](../../internal/formats/terraform/module_transcode.go) | `tar.xz` (through `untrusted.NewXZReaderMax`) and `tar.bz2` into `tar.gz` as they arrive, the checksum over the fetched bytes; the packing note the request carries to its answer (`packingNote`) |
| [refusal.go](../../internal/formats/terraform/refusal.go) | `ReadRefusal`: a source's `401` or `403` becomes `terraform_module_source_refused`, marked with `errSourceDenied` for the retry of `remoteArchive` |
| [remote_module_handlers.go](../../internal/formats/terraform/remote_module_handlers.go) | The module routes of a remote (version list, download answer, archive; `remoteArchive` fetches a second time after `movedLocation`) and `commitRemoteModule`, the commit of a fetched archive |

## A virtual repository

```mermaid
flowchart LR
  C[client] -->|v1/modules, v1/providers| V[virtual]
  C -->|mirror/v1/host/ns/type| V
  V -->|merged list: Resolver.Metadata| M[(members' answers)]
  V -->|a version: first member that holds it| L[local member's handler]
  V -->|a module version only a remote has| R[remote member's handler]
  V -->|mirror: host of its upstream| R
  V -->|mirror: host bound by the endpoint| L
```

- **Every read is a member's answer.** The version lists go through the merged-metadata cache: `LocalDocument` renders a local
  member's list as the member answers it, a remote member's list is its stored document at the same canonical path, joined as the
  remote answers it (table below), and `Merge` keeps each version's entry as its winner wrote it. A version's download answer, archive,
  zip or file comes from the first member that holds it, by calling that member's handler on `rq.Member(&m)` and rewriting the
  member's own URLs in the answer to the virtual repository's, with a grant for them
  ([Q-TF-69](../spec/formats/terraform.md#q-tf-69--a-virtual-repository-answers-through-its-members-own-handlers)).
- **The first member is the resolution order's.** Local members first, then remote members, each in member order: the engine's
  source rule (tier, position), the same order the archive tier walks
  ([Q-TF-67](../spec/formats/terraform.md#q-tf-67--the-first-member-is-the-first-in-the-resolution-order-local-members-first)).
- **No key of its own.** A provider version is served with its winner's `SHA256SUMS`, signature and key; `signing-key.asc`, the
  uploads and the key's management are routes of the local class only, and a write to a virtual repository is the dispatcher's
  redirect to the deploy target.
- **The mirror by host.** A remote member answers only for its upstream's host (`mirrorProviderFor`), so the virtual repository asks
  each in order; a local member's provider `<ns>/<type>` is served as `<host>/<ns>/<type>` only for a host the request's endpoint binds
  to that member or to the virtual repository (`EndpointFacts.HostRoot`, ADR-355).
- **A first version is checked and claims.** The publish asks `Resolver.ShadowCheck` before it stores anything; the commit claims the
  name exactly (`AutoClaim`) and records both in `package.published`, and a shadowing a manager approved in
  `repository.remote_package_shadowed`.

A remote member that serves modules (R-TF-017) composes through the same paths, with nothing of its own in the virtual repository:

| Read | What the remote member contributes |
|---|---|
| Version list | Its stored document at `VersionsDocumentPath`; `Merge` adds the versions it holds and drops those its delivery rules refuse (`remoteEntries` over `heldEntries`, its `tf_versions` rows), and `parseList` passes over a version the protocol does not accept, so the virtual lists what the remote lists when addressed. Left out (list unreadable): its held versions alone, with the same rules |
| Download answer | Its `download` handler on `rq.Member`; `ownArchive` rewrites the location when it is the member's own archive address of the version, to the virtual repository's address with `qdr_member=<member tag>` (`formats.MemberTag`) and a fresh grant (`archiveLocation`), keeping a remote member's `//<dir>`; any other location is refused with `502 terraform_module_source_refused`, never handed on (Q-TF-100) |
| Archive | `virtualArchive`: the member whose tag `qdr_member` is, if the plan admits it, answers through its own `archive` handler on `rq.Member` (its cache, else the fetch its adapter maps to codeload by the stored download answer); stored without the top directory (Q-TF-61). No member, or one the plan does not admit: 404 (Q-TF-87) |
| Shadowing check | `Engine.Probe` asks the upstream's version list of the name: a first own version of a name it serves needs `manage`. "Not served" without a request (Q-REPO-538) only when the upstream names no modules.v1 |
| Same name in a local member | Merges with the remote's versions only while no claim takes the name (`local.autoClaim` off, no manual claim); otherwise the local member's first published version claims the name and the remote's versions leave the virtual repository |

## The signing key

`tf_signing_keys` holds one row per key: fingerprint, algorithm (`19`, ECDSA, or `1`, RSA, by
[00359](../../internal/meta/postgres/migrations/00359_terraform_key_algorithms.sql)), bits (the curve's or the modulus size), the key's own creation time, origin (`generated`,
`imported`), state (`primary`, `next`, `retired`), `promoted_at`, `retired_at` and `retired_by`, the armored public key and the sealed
private key (`NULL` only when retired). A repository has one primary key and at most one next key (a unique index).
`tf_signatures` holds the signatures of a version's `SHA256SUMS` by a key other than the publish's (`repo_id`, `name`, `version`,
`fingerprint`); it cascades with the version and the key.

- **Created** by `CreateFirstKey(ctx, tx, repoID, ref)` in the creating transaction; the user ID is `Quader <project>/<key>`.
- **Used** by `Sign(ctx, repoID, data)`, which opens every key that signs now (the primary key, and the next key during a rotation)
  with the key ring and `secrets.Row(id)` and makes a binary detached signature (`openpgp.DetachSignBinary`) with each at the replica's
  clock; the first is the primary key's, whose fingerprint the version stores as `signedBy`. The signatures are made before the
  commit's transaction, so a refused commit leaves signatures nobody stores. In the commit, `PutSignatures` share-locks the keys,
  stores every signature in `tf_signatures` but that of the key whose signature is the version's file (a publish's primary key, a
  restore's signer, none for a copy) and answers `409 conflict` when the keys that sign now are no longer the ones `Sign` used
  (Q-TF-56). A restore signs the same way, the `SHA256SUMS` rendered from the version's attributes and checked against the live files'
  digests (`provenSums`, `LiveDigests`); on that `409` or an unproven version it queues `terraform-reindex` (Q-TF-59). A backup's
  replay restores through an item store without the key ring (`CanSign` false): it signs nothing and queues `terraform-reindex`, a kind
  `reindexKind` declares for the replay's queue (Q-HA-587, Q-ARCH-1513).
- **Read** by `ServedKey(ctx, repoID, name, version, signedBy)` (the download answer: the primary key when it has a stored signature,
  else the publish's key), `StoredSignature` (the route `…_SHA256SUMS.<KEY ID>.sig`), `signing-key.asc` (every key not retired) and
  `Keys` (the management read, with `unsignedVersions` for the next key).

### The rotation

```mermaid
flowchart LR
  P[primary] -->|CreateNext: generate or import| N[next + primary]
  N -->|terraform-resign signs every live version| S[next has signed all]
  S -->|Promote| R[new primary, old retired]
  N -->|RetireNext| P
```

- `CreateNext` imports before any transaction (`openpgp.ParseSecret` with `openpgp.ProviderKeys`: ECDSA on a NIST curve or RSA from 3072 bits, `422 terraform_key_unsupported`), then locks the keys
  (`TerraformLockKeys`, `FOR UPDATE`), refuses a second next key (`409 terraform_key_state`) and a fingerprint any repository holds
  (`409 terraform_key_in_use`), inserts the key and queues `terraform-resign` in the same transaction.
- `terraform-resign` (queue `index`, dedup key `terraform-resign:<repository id>`) walks the versions the next key has not signed by
  package and version (`TerraformUnsignedAfter`), checks that each stored `SHA256SUMS` is what its zips' digests render, signs it and
  stores the row; its checkpoint holds the key's fingerprint and the cursor, its progress counts versions, its result `signed` and
  `skipped`. A step share-locks the keys, so a promotion waits for it.
- `Promote` counts the live versions the next key has not signed (`TerraformUnsignedCount`, `409 terraform_resign_incomplete` above
  zero), retires the old primary key (private key `NULL`), promotes the next key and deletes every other key's rows of `tf_signatures`.
- `RetireNext` retires the next key and deletes its rows; the primary key is never removed this way.
- **Resealed** by `ResealSigningKeys`, which `registerSecretsReencrypt` of [wire_api.go](../../internal/app/wire_api.go) runs after the
  Debian walk.

The management read for TF-5's panel:

```http
GET /api/v1/projects/{projectKey}/repositories/{repoKey}/terraform/signing-keys
```

```json
{"keys":[{"fingerprint":"724D41837E65435A79362A028A8662EDBF94A643","keyId":"8A8662EDBF94A643","algorithm":"ecdsa","bits":256,
  "keyCreatedAt":"2026-12-10T09:00:00Z","state":"primary","publicKey":"-----BEGIN PGP PUBLIC KEY BLOCK-----\n…","createdAt":"2026-12-10T10:00:00Z"}]}
```

*(example)* `read` on the repository; `422 not_applicable` for a repository that is not a local Terraform one.

## The provider publish, step by step

`providerUpload` of [provider_upload.go](../../internal/formats/terraform/provider_upload.go), in this order; the first that fails
answers and nothing is stored:

1. The path's provider address and version (`422 terraform_invalid_name`, `terraform_invalid_version`), the multipart boundary, and
   `deploy` on the paths of Quader's `SHA256SUMS` and signature.
2. The parts: each file name against the release's names, `deploy` on the stored path of a zip or the documentation, each zip spooled and inspected under `providerZipLimits`
   (`422 terraform_invalid_archive`, `413`); the documentation's archive, when sent, spooled and read by `providerdocs.Read`
   (`422 terraform_invalid_docs`, `413`).
3. The publisher's `SHA256SUMS` against the uploaded files (`422 terraform_checksums_mismatch`).
4. `deploy` on the publisher's manifest, `SHA256SUMS` and signature where they were sent, ownership of the name, the tombstone (`409 terraform_version_deleted`), the stored version (`200` for
   the same zips and the same documentation's SHA-256, `409 terraform_version_exists` otherwise).
5. `SHA256SUMS` rendered and signed (`409 conflict` without a primary key).
6. `Commit` of the lead zip with `CreateOnly` and the companions: the other zips, Quader's `SHA256SUMS` and `.sig` (`Generated`), the
   publisher's manifest, `SHA256SUMS`, `.sig` and documentation's archive below `publisher/`. `OnCommit` writes the generic version,
   the format's rows with the documentation's set and `package.published`; each companion's `OnCommit` links its item to the version.

The answer is `201` with `{"namespace","type","version","protocols","platforms":[{"os","arch","filename","zh","h1"}],"keyId"}`.

## The reindex

`POST …/reindex` of a local repository enqueues `terraform-reindex` (queue `index`, coalesce under `index:<repository id>`). The job walks
the live module archives by path, at most 200 per transaction, and writes `tf_versions` and `tf_files` from each archive's path and item: the
path names the module, the version and the type. The only bytes it reads are the README's: `moduleReadme` opens the stored archive
through ranged reads of the blob (`Options.Ranges`, `terraformRanges` of [wire_nuget_blobs.go](../../internal/app/wire_nuget_blobs.go)),
a zip by its central directory and the README's entry, a tar.gz from its start until a `README.md` at the root, else to its end; a refusal, a bound or the
deadline of `moduledoc.Limits` writes the version with what was read of a zip until then and with nothing of a tar.gz; a blob that cannot be read fails the step. A tombstoned number is left alone; a row it finds as it
is stays untouched (the upserts count only the rows they change), so the revision of a module rises only when its rows changed. The job
checkpoints by path; its result counts `read`, `written` and `skipped`.

A step reads its archives before its transaction ([reindex_read.go](../../internal/formatdata/terraform/reindex_read.go)) and takes what
it read by the archive's digest. It reads no further version once it holds more than 16 MiB of texts, so it may cover fewer files than a
full batch; a version whose files were not read ends the step before it, and the next step reads them.

After the modules, `ProviderRebuildStep` walks the live items below `providers/` in path order (`TerraformProviderItemsAfter`, 500 to a
step) and groups them by version folder; the last folder of a full batch waits for the next step. A folder is written when it proves the
version (Q-TF-57): `SHA256SUMS` read through the blob store equals `RenderSHA256SUMS` of the zips' digests, and its `.sig` verifies
under any key of the repository, retired ones included; that key becomes `signed_by`, and the protocols come from the publisher's
manifest or default to `["5.0"]`. It then adds the signature of every key that signs now and is missing (`cosign`), and raises the
package's revision when it changed anything. The result counts `providersRead`, `providersWritten` and `providersSkipped`. A proven
version that holds a documentation's archive and no set gets the set read from it (`rebuildDocs`); an archive the reader refuses now
leaves the version without one.

## A remote's modules

A remote serves its upstream's modules through the same three routes as a local repository (R-TF-017); `handlers.go` branches on the
class at the top of each. The remote engine stores every upstream answer below the module's folder; the adapter of `remote.go` dispatches a
module path to `remote_modules.go` in `upstreamURL`, `AcceptResponse`, `PrepareFill`, `BeforeArtifact`, `InspectsFill` and `InspectFill`,
and `commitFill` of `mirror_handlers.go` hands a fetched archive to `commitRemoteModule`.

| Stored path | Upstream | Kind |
|---|---|---|
| `modules/<ns>/<name>/<system>/versions` | `<modules.v1><ns>/<name>/<system>/versions` | metadata |
| `modules/<ns>/<name>/<system>/<version>/location` | `…/<version>/download`; stored as `{"location":…}` (`acceptLocation`) | metadata |
| `modules/<ns>/<name>/<system>/<version>/refs` | a Git location's `ls-refs` (`POST <repo>/git-upload-pack`), stored as `{"refs":[…]}` (`acceptModuleRefs`) | metadata |
| `modules/<ns>/<name>/<system>/<version>/archive.tar.gz` or `archive.zip` | built by `moduleSourceRequest` from the stored location: codeload's archive, the HTTPS archive, or a Git fetch of the resolved commit; the URL map records where it came from | artifact |

```mermaid
sequenceDiagram
  participant C as terraform / tofu
  participant Q as Quader (remote)
  participant U as upstream registry
  participant G as codeload, an HTTPS host or a Git host
  C->>Q: GET v1/modules/acme/network/aws/versions
  Q->>U: GET …/versions (stored, revalidated)
  Q-->>C: the upstream's versions and the held ones, delivery rules applied
  C->>Q: GET …/1.0.0/download
  Q->>U: GET …/1.0.0/download (204 X-Terraform-Get, stored as location)
  Q-->>C: 204 X-Terraform-Get: <repo URL>…/archive.tar.gz?qdr_…
  C->>Q: GET …/archive.tar.gz?qdr_… (no credential)
  alt GitHub, an HTTP(S) archive, S3, GCS or hgweb
    Q->>G: GET the archive (once), signed for S3, a minted token for GCS
  else Git over HTTPS
    Q->>G: POST git-upload-pack: ls-refs (stored as refs), then fetch of the commit (once)
  else Git over SSH
    Q->>G: the pinned host key, git-upload-pack '<path>': the same ls-refs and fetch
  end
  Q-->>C: the archive, checked and stored (GitHub's without its top directory, Git's commit tree as a tar.gz)
```

- **The download answer's route stays volatile.** The kit holds a volatile route's canonical path to `PathVolatile`, so the upstream's
  answer is stored under its own path, `…/<version>/location`, which `Classify` makes metadata of the version.
- **No location reaches a client** (Q-TF-100). `remoteModuleLocation` answers Quader's archive address or `sourceRefusedError`
  (`502 terraform_module_source_refused`), and the gate refuses the archive of a refused location the same way; a virtual repository
  refuses a member's answer that is not the member's own archive (`virtualDownload`).
- **The request is built from the stored location.** `UpstreamRequest` hands an archive or refs path to `moduleSourceRequest`, which
  reads the stored location (and the refs) through `StoredDocument`: the gate read them through the engine first, so they are there.
  `AcceptResponse` tells the source by the first request of the redirect chain: a `POST` is a Git fetch, `codeload.github.com` a GitHub
  archive, anything else an archive as served.
- **A held archive needs no upstream.** `heldArchive` reads the format's rows (`Store.Held`); a version with a live `archive.tar.gz` or
  `archive.zip` is answered with Quader's address and the subdirectory the fill recorded on it (`recordedSubdirectory`,
  `ModuleSubdirectory` of the data port, Q-TF-99), else the subdirectory of the stored location, read with a copy of the request whose
  `CacheView` is set. Only a held version without either reads it through the upstream.
- **A subdirectory is the client's to enter** (Q-TF-60). A location `…//<dir>?ref=…` stores the same whole archive as one without it
  and is answered as `…/archive.tar.gz//<dir>?<grant>`: the client splits `//<dir>` off before the query, fetches the archive with the
  grant and descends, so a module's `../` sources inside the repository still resolve.
- **The archive's commit** creates or links the generic version (the archive its lead, `{"archive":"tar.gz"}`), sets the properties and
  writes `tf_versions` and `tf_files` with `Store.PutVersion`; it claims no name and records no publish.
- **The archive is stored without GitHub's top directory.** Both clients join the subdirectory of a registry module's `X-Terraform-Get`
  as written and expand no glob (`//*` failed with both, Q-TF-61), so `AcceptResponse` wraps codeload's body in `stripTopDirectory`: a
  goroutine reads it through the bounded tar reader and writes a new tar.gz into a pipe, each entry one level higher with its mode and
  the epoch as its time. The announced length is dropped, so the engine holds the client's answer until the item is stored, and a
  refusal is a `502`. A direct `http://…/archive.tar.gz//*?…` source does expand the glob (a local run of Terraform 1.17.3); the
  registry path does not.
- **A module's host needs to be in the remote's egress**: the upstream's host or an extra host (the presets carry `codeload.github.com`);
  any other host answers `502 foreign_host_denied`. The remote's credential goes to the upstream's host alone.
- **A source's access travels on the request's context.** The engine clones a request with its own context, so the format cannot hand
  it a value there: `withAccess` puts a `formats.SourceAccess` on the request (cleartext, the location's credential, which signer, the
  region, a note for the answer), formathost turns it into `proxy.SourceAccess`, `buildRequest` checks the address with `AllowedSource`
  (an SSH host by its pinned key and its repository by the key's allow-list, `http://` only when marked) and `sendOnce` sets the source
  credential with `SourceContext`, which leaves the S3 key and the Google token out for an object their allow-list does not name
  ([source.go](../../internal/proxy/upstream/source.go), Q-TF-22290; the refusal that follows says so, `KeyWithheld`). `outbound.CredentialPolicy.Decorate` applies a source credential on the first
  hop to its origin over HTTPS and then sends none of the remote's; an `ssh://` request goes to the transport of
  [ssh.go](../../internal/outbound/ssh.go), registered for the purpose `remote`. The answer's request carries the access back, so
  `acceptModuleArchive` reads the packing note from it.
- **A location's credential is never stored** (Q-TF-108). `acceptLocation` stores it without, with `"credentials": true`; the gate
  (`moduleSourceOf`) then asks the upstream for the download answer again (`freshLocation`) and holds the full location in the request's
  context (`location_hold.go`), which the flight's detached context keeps; `moduleSourceRequest` reads it there, and without it answers
  `502 upstream_error` with `Retry-After`.

The guide of a remote says what a team writes in `source`: the remote's bound host, `<host>/<ns>/<name>/<system>`, with a `version`
constraint ([install.md](../../internal/formats/terraform/guide/install.md)).

## A module's README and views

R-TF-022: the README at a module's root and the views of its submodules and examples are read once, when the version is stored, and
kept beside the version's row (Q-TF-70, Q-TF-88).

| Where | What reads it | The archive |
|---|---|---|
| Publish | `readArchive` of [archive.go](../../internal/formats/terraform/archive.go), the pass that checks the archive | the uploaded body, spooled |
| A remote's fill | `inspectRemoteModule` of [remote_modules.go](../../internal/formats/terraform/remote_modules.go), at the root `remoteModuleRoot` reads from the stored download answer (`StoredDocument`, Q-TF-89) | the stored archive, already without GitHub's top directory |
| Reindex (local) | `moduleDoc` of [reindex.go](../../internal/formatdata/terraform/reindex.go) | the stored blob through ranged reads |

- **Which file.** `moduledoc.Rank`: `README.md` 3, `README.markdown` and `README.txt` 2, `README` 1, the case ignored, nothing with a
  `/` in its name. A tar.gz is walked once and keeps the best; a zip tries its root entries rank by rank until one has text, so an empty
  `README.md` gives way to a `README.txt` in both archive types.
- **The text.** `moduledoc.Text`: the first 64 KiB (`rows.MaxReadmeBytes`), a cut rune dropped, invalid UTF-8 as U+FFFD, a NUL ends it,
  a BOM dropped, white space alone is none. A README that fails the archive reader's checks (a CRC, the entry's bound) is none and the
  version is stored without it (Q-TF-71); the archive's own rules still refuse an archive.
- **What cannot be read in a zip.** `FromZipReader` reads the READMEs, then the `.tf` files:

  | What fails | What it costs | Who is told |
  |---|---|---|
  | an entry (`ofEntry`: damaged, past a bound) | itself; the next README in rank is tried | a `.tf` file: `skipped` of the interface |
  | the read (its time, the archive's source) | what was not read yet | the `.tf` files left: `skipped`; a remote's fill: one line of the log (`remoteModuleArchive.unread`) |
  | the replica's memory, the end of the request | the publish or the fill (`zipDocs`) | the client |
- **Stored.** `tf_versions.readme` and `readme_file` (migration 00235: both or neither, a module's only, at most 65,536 octets),
  written by `PutVersion` and its upsert, so a reindex that finds another README changes the row and raises the revision.
- **Read.** `View.Describe` asks `ViewRows` with `readme` only when the README is wanted (`formats.ViewReadme`); the details carry
  `hasReadme` alone, so the package list and the version's details never load the text. The generic README read
  (`/api/v1/packages/{id}/versions/{version}/readme`) renders and sanitizes it as every format's.
- **Views.** `moduledoc.Collector.ViewOf` maps an entry to the root or to a view (`modules|examples/<name>/<file>`, the name 1 to 64
  of `[A-Za-z0-9._-]`); a view gets a `Finder` of its own, at most `rows.MaxModuleViews` (64) in the archive's order, and `Module()`
  keeps those with a README, sorted by path. Stored in `tf_module_views` (migration 00271, cascades with the version, copied by
  `TerraformCopyViews`); `putViews` upserts each and deletes the others. The details carry `metadata.moduleDocs.views` (wiki content),
  and `getTerraformModuleView` of [terraform_docs.go](../../internal/api/v1/terraform_docs.go) renders one view's README.
- **Older versions.** Only the reindex fills them (Q-TF-72); there is no migration that reads blobs.

### Inputs, outputs and the runtime

The same pass hands the `.tf` files of the root and of each view to hclread (Q-TF-90); nothing is evaluated.

```mermaid
flowchart LR
  C["moduledoc.Collector.Take"] -->|".tf at a root, within the 4 MiB budget"| H["hclread.Read per directory, one 2 s deadline"]
  H --> I["rows.Interface"]
  I -->|root| V["tf_versions.interface"]
  I -->|view| MV["tf_module_views.interface"]
  V -->|requiredVersions| RT["terraformdata.Runtimes: terraform, opentofu"]
  RT --> PR["package_runtimes (runtimes.Put)"]
```

- **Kept.** `rows.Interface`: inputs (name, type and default as source text, a literal description, `sensitive`, `nullable`), outputs,
  `requiredVersions` (at most 8), `provisioners` of its `resource` blocks (at most 16), `skipped` (file and reason, at most 16) and `cut`. A view with `.tf` files and no README is a view.
- **Stored.** As JSON in `tf_versions.interface` and `tf_module_views.interface` (migration 00271); with `views` alone, `ViewRows` reads the
  root's and the names of the submodules' provisioners; `ModuleView` reads a view's.
- **Runtime.** `putVersion` of [store.go](../../internal/formatdata/terraform/store.go) calls `putRuntimes`
  ([interface.go](../../internal/formatdata/terraform/interface.go)): the root's constraints joined with ", ", parsed by
  `hashicorp/go-version`, are one need of `terraform` and one of `opentofu`; `RuntimeSource` gives the same to the grade's rebuild
  (`runtimeSources` of [wire_remote_describe.go](../../internal/app/wire_remote_describe.go)).
- **Run.** `moduleRuns` of [view.go](../../internal/formats/terraform/view.go) answers the provisioners of the root and the submodules as
  `RunProvisioners` (R-UI-221).
- **Shown.** `metadata.moduleDocs.interface` and the view's `interface`; the tab **Inputs** (inputs and outputs) and a view's tables are
  [terraform-interface.ts](../../web/src/app/views/packages/terraform-interface.ts), on the main installation and the Bastion. A type
  and a default go through `sourceLines`: the source text is cut into lines, the block's indent taken off, each line into words; a line
  is a block with a hanging indent and a word an inline box, so a line wraps only at its spaces. `codeWidth` gives the columns **Type**
  and **Default** the width of their longest line and half a character, `max(10rem, min(<n>rem, 30cqi - 2 * var(--quader-space-4)))`
  with `<n>` at most 20 (`cqi` is the list's width: the data table's `.table-frame` is the container `table`). The width is written in
  rem, since the header cell that carries it is set in the text's font: `CODE_CHAR_REM` = 0.527 rem a character, Menlo's 0.602 em of the
  cells' 0.875 rem (8.43 px), measured once on 2026-12-16 in the renders' Chromium 156, where `ui-monospace` is Menlo; the generic
  `monospace` measured 0.600 em. A change of the cells' code font or size measures it again.

## Tests

| Tier | Where | Run time [V, 2026-12-10, development machine] | Data |
|---|---|---|---|
| Unit and kit | [internal/formats/terraform](../../internal/formats/terraform) | 1.2 s plain; the kit 0.68 s; each provider test at most 20 ms | the module fixtures of `testdata`, 2.3 KB together, made with bsdtar 3.5.3 and Info-ZIP 3.0 from a module `terraform validate` of Terraform 1.15.8 accepts; the two provider zips of `testdata/provider`, a few hundred bytes each; the crafted archives and zips; the RSA-3072 fixture key of `internal/openpgp/openpgptest` |
| Unit | [internal/formatdata/terraform](../../internal/formatdata/terraform/reindex_test.go) | 0.36 s; the rotation's three tests ([rotation_test.go](../../internal/formatdata/terraform/rotation_test.go)) microseconds | paths; the fixture key sealed with a test ring; the states of the keys, the check before a re-signing, the grouping of a provider folder |
| Unit | [internal/formats/terraform/rotation_test.go](../../internal/formats/terraform/rotation_test.go) | milliseconds | the two fixture zips and the two fixture keys of `openpgptest` (the second is the next key) |
| Unit | [mirror_verify_test.go](../../internal/formats/terraform/mirror_verify_test.go), [remote_fixture_test.go](../../internal/formats/terraform/remote_fixture_test.go), the kit's remote checks | under 1 s | a generated release of a few hundred bytes signed by the fixture key and by a stray key |
| Integration | [test/integration/terraformremote](../../test/integration/terraformremote) | 10.95 s for the package | the stub registry of [test/terraformstub](../../test/terraformstub) in process: one provider, two platforms, zips of a few hundred bytes |
| Unit and kit | [virtual_test.go](../../internal/formats/terraform/virtual_test.go), [virtual_fixture_test.go](../../internal/formats/terraform/virtual_fixture_test.go) (check 5), `TestR_REPO_065_WhatAProbeOfTheMirrorIsThroughAVirtualRepository` | milliseconds | version lists of three members, a few hundred bytes; a remote member's two held rows and one delivery rule; the location table of `ownArchive` |
| Integration | [test/integration/terraformvirtual](../../test/integration/terraformvirtual) | 5.6 to 6.8 s for the package, the remote module member's four cases ([modules_test.go](../../test/integration/terraformvirtual/modules_test.go)) 0.32 to 0.43 s together [V, 2026-12-11, three runs] | three local members, a remote member of the stub registry and one of the stub as registry.terraform.io and codeload.github.com (DialOverride), two virtual repositories, the fixture archives and zips, one zip and one archive of the stub (about 300 bytes); a replica of role `all` with an endpoint bound to the virtual repository and one of role `api` |
| Integration | [test/integration/terraformlocal](../../test/integration/terraformlocal) | 12.6 s for the package; the provider test 11.9 s on its own, most of it the two replicas' start | the two fixture archives and the two fixture zips; one replica with a second endpoint bound to the repository, a second, public repository; for the provider test a replica of role `api` and the OIDC issuer double |
| Unit and kit | `remote_modules_test.go`, `remote_location_test.go`, `git_source_test.go`; `tar_global_test.go` of [untrusted](../../internal/formats/untrusted) | under 10 ms each [V, 2026-12-11]; the Git and location tests under 50 ms together [V, 2026-12-15] | the codeload-shaped archive with a PAX global header, a few hundred bytes; the crafted archives; the location tables; a `gitstub` repository of three files and crafted packs of a few hundred bytes |
| Integration | [test/integration/terraformremote](../../test/integration/terraformremote/modules_test.go) | `TestR_TF_017_ARemotesModules` 3.0 s, its four cases 0.25 s, 0.09 s, 0.15 s and 0.25 s (the HTTPS archive and the Git tag, LO-110), the rest the replica's start [V, 2026-12-15, one run] | `test/terraformstub` in process as registry.terraform.io, codeload.github.com and git.localhost (DialOverride), archives of about 400 bytes, each with a README; a Git repository of `test/gitstub` with one tag |
| Unit | [moduledoc](../../internal/formats/terraform/moduledoc/moduledoc_test.go), [readme_test.go](../../internal/formats/terraform/readme_test.go) | 0.01 s each, the packages 0.22 s and 0.36 s [V, 2026-12-11] | `module-nested.tar.gz` (689 B) and `module-nested.zip` (1.6 KB) of `testdata`, a module with a 410-byte README, a submodule and an example, made with bsdtar 3.5.3 and Info-ZIP 3.0 and accepted by `terraform validate` of Terraform 1.17.3; crafted archives of a few hundred bytes; a 64 KiB README and a 4 MiB one for the bounds; a zip whose README fails its CRC |
| Unit | [hclread](../../internal/formats/terraform/hclread/hclread_test.go), `TestR_TF_022_TheInterfaceOfAModuleAndItsViews` of moduledoc, [interface_test.go](../../internal/formatdata/terraform/interface_test.go) | under 0.01 s each, the hclread package 0.10 s [V, 2026-12-14] | fixtures of under 2 KiB written in the tests; the seeds of `FuzzReadHCL`, under 2 KiB; `go test -fuzz FuzzReadHCL -fuzztime 60s` ran about 1.97 million inputs without a failure [V, 2026-12-14, by hand] |
| Integration | `TestR_TF_022_AModulesReadmeIsReadOnItsVersion` of [terraformlocal](../../test/integration/terraformlocal/readme_test.go) | 2.1 s and 2.4 s, most of it the replica of role `api` [V, 2026-12-11, two runs of three areas] | the nested fixture and `module-v2.tar.gz`; the README read on the web and the api replica, `404` without one, the README columns emptied in the database and the reindex run |
| Unit | [providerdocs](../../internal/formats/terraform/providerdocs), [provider_docs_upload_test.go](../../internal/formats/terraform/provider_docs_upload_test.go), the kit's wiki check | under 1 s [V, 2026-12-11] | the `docs/` of terraform-provider-null v3.2.4 as `tfplugindocs` wrote it (6 KB); crafted archives under 1 KB |
| Integration | `TestR_TF_023_AProviderVersionShowsItsDocumentation` ([terraformlocal](../../test/integration/terraformlocal/docs_test.go)); the subtest `memberDocs` of `terraformvirtual` | 4.9 s, most of it the replica of role `api`; `memberDocs` 0.37 s [V, 2026-12-11] | archives of three pages and of one, under 1 KB; a replica of role `api` |
| Unit | `TestR_TF_024_*` of [providerdocs](../../internal/formats/terraform/providerdocs/fetch_test.go) | the package 0.2 to 0.3 s [V, 2026-12-14] | indexes and pages under 2 KiB written in the tests; one generated index of 5,001 entries for the bound |
| Integration | `TestR_TF_024_ARemoteFetchesItsProvidersDocumentation` ([terraformremote](../../test/integration/terraformremote/docs_test.go)) | 5.3 to 7.7 s, most of it waiting for the queue's retry of the failed pages [V, 2026-12-14, two runs] | the stub's documentation host as api.opentofu.org (DialOverride): hashicorp/null with four pages and acme/tiny with two listed, one absent, each under 1 KB; `Mode.DocsFail` fails the pages for a run |
| Unit | `module_transcode_test.go`, `remote_location_test.go`; [source_test.go](../../internal/proxy/upstream/source_test.go); [ssh_test.go](../../internal/outbound/ssh_test.go); [remote_sources_test.go](../../internal/repository/remote_sources_test.go) | each under 0.1 s, the service account's RSA key 0.08 s, the SSH test 0.01 s [V, 2026-12-15] | the testdata module as `tar.bz2` (305 B, bzip2 1.0.8) and as `tar.xz` made in the test; an ed25519 key and an RSA-2048 key made per run; `sourcestub`'s SSH listener in process |
| Integration | `TestR_TF_017_ARemoteFetchesModulesFromEverySource` ([terraformremote](../../test/integration/terraformremote/sources_test.go)) | 3.6 s, its six cases 0.16 to 0.41 s, the rest the replica's start [V, 2026-12-15, one run] | [test/sourcestub](../../test/sourcestub/sourcestub.go) in process as sources.localhost, www.googleapis.com, oauth2.googleapis.com and an SSH listener (DialOverride); modules of a few hundred bytes |
| e2e | `TestTerraformVirtualModules` of the set `terraform` | not run yet; written for two `init` of one module, a few seconds | one module of about 100 bytes published into the virtual repository's member |
| e2e | `TestTerraformRemoteModules` of the set `terraform` | 1.0 s, two `init` of 0.18 to 0.30 s; the stub's step 8 s warm, 18 s cold ([e2e.md](e2e.md#the-terraform-tests)) | the stub of `deploy/dev/terraformstub.yaml`; two `init` of one module of about 300 bytes |

The bound host and the module's grant are cases of `TestR_TF_004_AModuleIsPublishedAndReadByPath` on the same replica: the discovery
document on the bound endpoint, both archives through their grants without a header, the refusal after the token's revocation, and an
anonymous read of a public repository without a grant. `TestR_TF_006_AProviderIsPublishedSignedAndFetchedThroughItsGrants` creates a
repository through the management API, so the creation hook runs, and covers the key row, its event, the management read on a replica
of role `api`, the publish and its refusals, the publisher's files, and the three URLs of the download answer for a PAT and for a CI
token of the exchange. `TestR_TF_009_ACITokenReadsThroughTheGrant` reads a module through the grant with the token of a CI job's
exchange (3.3 s alone, 6.4 s in a run of the area). `TestR_TF_013_TheReadOfARepositoryNamesTheHostItsEndpointBinds` of the integration
area `endpoints` reads a repository on a replica of role `api` through the endpoint that binds its host and through one that binds none
(2.7 s). `TestR_TF_021_TheSigningKeyRotatesAndTheReindexRebuildsAProvider` imports a next key it generates (a fresh one per run,
since a fingerprint is never imported twice), waits for `terraform-resign`, promotes on a replica of role `api`, verifies the answers and
signatures before and after, then deletes the version's rows and lets `terraform-reindex` rebuild them. The e2e set `terraform` ([e2e.md](e2e.md#the-terraform-tests)) runs the rendered snippets with Terraform 1.5.7, the newest
Terraform and the newest OpenTofu against `tf-registry.quader.localhost`: two modules and a two-platform provider, each client naming
the repository's key ID; and the case of the download limits against `tf-limits.quader.localhost` (15.4 s of tests, under 3 KB).
`TestTerraformMirror` of the same set installs a provider of the stub registry through a remote's mirror with the newest Terraform and
OpenTofu (2.1 s); the remote's verification and refusals are the integration area `terraformremote`'s.
