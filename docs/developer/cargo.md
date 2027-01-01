# The Cargo format

Status: the leaves (package CARGO-2 of [cargo-plan.md](../projektplan/plans/cargo-plan.md)), the bare token of Cargo's routes (CARGO-1),
the format with its class `local` (CARGO-3), its delete, restore, copy, move and receipt attestation (CARGO-4) and the class `remote`
with its preset, probe and lookup (CARGO-5), its hint, search, mirror and shadowing check (CARGO-6), the view data, the advisories, the
dependencies, the cleanup's lines and the exposure (CARGO-7), the class `virtual` (CARGO-8) and the setup, the guide and the screens
(CARGO-9) and the e2e set `cargo` (CARGO-10) are built. The requirements are in
[spec/formats/cargo.md](../spec/formats/cargo.md).

## The local class

```mermaid
flowchart LR
  pub["PUT api/v1/crates/new<br/>JSON and .crate"] --> publish["publish.go<br/>frame, checks, admit"]
  publish -- "spool, Commit" --> hook["hooks.go OnCommit<br/>package row, version, claim"]
  hook --> rows[("cargo_versions<br/>line, facts, yank, state")]
  yank["DELETE …/yank<br/>PUT …/unyank<br/>the platform's yank"] --> y["yank.go<br/>the Yanker"]
  y --> rows
  rm["delete, trash, purge, move<br/>restore from the trash"] --> del["delete.go<br/>OnItemsRemoved, OnItemsRestored"]
  del --> rows
  cp["copy, move into the repository"] --> copy["copy.go<br/>OnItemsCopied"]
  copy --> rows
  idx["GET &lt;dir&gt;/&lt;lname&gt;"] --> index["index.go<br/>the lines, filtered"]
  search["GET api/v1/crates?q="] --> s["search.go<br/>by canonical name"]
  rows --> index
  rows --> s
  index --> filter["filter.go<br/>readable"]
  s --> filter
  crate["GET crates/&lt;name&gt;/&lt;name&gt;-&lt;version&gt;.crate"] --> items[("items")]
```

| File | Responsibility |
|---|---|
| [format.go](../../internal/formats/cargo/format.go) | The descriptor of the classes `local`, `remote` and `virtual` (R-CARGO-001): `FetchLeadFile`, the name rule of patterns (`crateNames`); `Inspect` of a `.crate` that reaches the repository by its path |
| [routes.go](../../internal/formats/cargo/routes.go) | The eleven routes of R-CARGO-002, each with its own matcher, one kind in every class (Q-CARGO-44) and the scheme `AuthSchemeBare`, `cargo.crate.get` with its `ClientDigest` (a signed link may serve a `.crate`); `Classify`, the index file a metadata document and the search a volatile query; `PackageDocumentPath`, the crate's index file |
| [config.go](../../internal/formats/cargo/config.go) | `config.json` (R-CARGO-003): `dl` and `api` on the endpoint's base URL, `auth-required` from whether a caller without a credential may read the repository (`Host.ReadableAnonymously`) |
| [index.go](../../internal/formats/cargo/index.go) | An index file read from the version rows on every request, filtered, with a strong `ETag`, `304` and `Last-Modified` (R-CARGO-006, Q-CARGO-35); `writeDoc`, the document answer every computed route shares |
| [handlers_local.go](../../internal/formats/cargo/handlers_local.go) | A `.crate` as stored, `private, max-age=31536000, immutable` |
| [publish.go](../../internal/formats/cargo/publish.go) | The publish (R-CARGO-010): the frame, `deploy` and the ownership check before the body is read, the spelling (R-CARGO-004), the `.crate` spooled and read against the JSON, the line, the admission of a version once (R-CARGO-011), the shadowing check of a first version |
| [manifest.go](../../internal/formats/cargo/manifest.go) | `agree`: the JSON's dependencies and features held to those of the `.crate`'s `Cargo.toml` (Q-CARGO-5750); `registries`: which address is this registry, crates.io's or another one's (Q-CARGO-5751) |
| [hooks.go](../../internal/formats/cargo/hooks.go) | `OnCommit`: the crate locked by its canonical name, the admission again, the claim, the package version, the properties, the version row, `package.published` |
| [delete.go](../../internal/formats/cargo/delete.go) | `LockRemoval`, `OnItemsRemoved`, `OnItemsRestored` (R-CARGO-013): a removed `.crate`'s row goes to the trash or becomes the tombstone, so its line leaves the index file; the restore lists it again at its place |
| [copy.go](../../internal/formats/cargo/copy.go) | `OnItemsCopied` (R-CARGO-013): a copy is a publish of the source's line, cksum and yank, decided by the publish's `admissible` |
| [yank.go](../../internal/formats/cargo/yank.go) | Cargo's yank and unyank and the platform's `Yanker` in one function (R-CARGO-012): the right a copied version's mark takes (`formats.AuthorizeMark`), the line's `yanked`, the reason, the revision, `package.metadata_changed` |
| [search.go](../../internal/formats/cargo/search.go) | The search of a local (R-CARGO-014): the canonical `q` in the canonical name, an exact name first, `max_version` and `total` of what the caller may read; `keptAway`: a remote's search with a protected word, or of more than 16, is answered from the rows (Q-CARGO-1650) |
| [owners.go](../../internal/formats/cargo/owners.go) | Owners `403` with the sentence that names the repository's members; the token page `/me` redirects to, a constant answer of [routes.go](../../internal/formats/cargo/routes.go) that is the same for every repository name ([Q-ARCH-1602](../spec/architecture.md#q-arch-1602--a-route-without-an-allowing-decision-answers-every-repository-name-alike-a-login-aside)) |
| [filter.go](../../internal/formats/cargo/filter.go) | `readAccess` by the host's read scope; `readable`, the one filter of every list: the endpoint's and the delivery rules' view and the caller's read of each version's `.crate` |
| [errors.go](../../internal/formats/cargo/errors.go) | Cargo's error list in the shape `galaxy`, the two challenges of a `401` (R-CARGO-008); `cargo_name_taken`, `cargo_version_exists` |
| [store.go](../../internal/formats/cargo/store.go) | The data port `Store`, implemented by [formatdata/cargo](../../internal/formatdata/cargo/store.go) over [cargo.sql](../../internal/meta/postgres/queries/cargo.sql); its row types in [rows](../../internal/formats/cargo/rows/rows.go) |
| [view.go](../../internal/formats/cargo/view.go) | The version screens' order (SemVer); `Describe` by package version id: the summary (description, keywords, the yank), the details (the license, what a build runs of the crate (`runsOf`, Q-CARGO-8430) and the metadata members `kind`, `crate`, `dependencies`, `features`, `checksum`, `yankedUpstream`, `readmeCut`) and the README; `Find` by description and keyword (R-CARGO-023) |
| [dependencies.go](../../internal/formats/cargo/dependencies.go), [cleanup.go](../../internal/formats/cargo/cleanup.go), [vulnerability.go](../../internal/formats/cargo/vulnerability.go) | `DependencyRanges` by Cargo's requirements, `VersionLiner` (one line, Q-CARGO-58), the advisory adapter of OSV's `crates.io` by the canonical name (R-CARGO-024) |
| [exposure.go](../../internal/formats/cargo/exposure.go) | `Exposure()`: crate names, versions and a range in Cargo's requirement grammar of at most 256 bytes, read by its comparators' bounds (R-CARGO-025, Q-CARGO-59) |
| [signatures.go](../../internal/formats/cargo/signatures.go), [bastion.go](../../internal/formats/cargo/bastion.go) | No signature and the receipt attestation of every `.crate` (R-CARGO-026), the Bastion's facts |
| [formatdata/cargo/facts.go](../../internal/formatdata/cargo/facts.go) | The dependencies of a line (normal and build, by the package's canonical name, crates.io's index or the line's own registry) written as `package_dependencies` with the package version, and read again for the task describe (`DependencySource`); the view's reads |
| [cargotest](../../internal/formats/cargo/cargotest/cargotest.go) | A deterministic `.crate`, whose `Cargo.toml` names the spec's dependencies and features, and its publish body of 600 to 900 bytes for the tests of the format and of the integration tier |

The migration [00301_cargo.sql](../../internal/meta/postgres/migrations/00301_cargo.sql) holds one table (Q-CARGO-34):

| Column | What it holds |
|---|---|
| `repo_id`, `name_canon`, `version_canon` | the key: a crate version once per repository, the name in its canonical form, the version without build metadata |
| `name`, `version` | the crate's spelling and the version as published |
| `seq` | the publish order, the order of the lines in the index file |
| `cksum`, `line` | the `.crate`'s SHA-256 and the index line as served |
| `yanked`, `yank_reason` | the yank; the reason only the platform's operation gives |
| `facts`, `readme`, `readme_cut` | the texts for the screens: the publish's (R-CARGO-007), a remote's from its `.crate` (R-CARGO-015) |
| `state`, `removed_at` | `live`, `trashed` or `deleted`: a removed version stays as a tombstone that keeps its `cksum` and the crate's spelling |

The table is named in `upstream_repository_purge`, which the migration recreates.

A row moves between its states with the `.crate`:

| Event | Row | Index file |
|---|---|---|
| publish, copy | `live`, last in `seq` (a tombstone of the same `cksum` too) | lists the line |
| delete into the trash | `trashed` | drops the line |
| restore from the trash | `live`, its `seq` kept | lists it at its place again |
| delete for good, purge, move out | `deleted`, the tombstone | drops the line; only the same `.crate` takes the version back |

## The remote class

```mermaid
flowchart LR
  cfg["GET config.json"] --> config["config.go<br/>the remote's own dl and api"]
  idx["GET &lt;dir&gt;/&lt;lname&gt;"] --> ri["remote_index.go<br/>Metadata, unreadable lines left out"]
  ri -- "stale or absent" --> up[("upstream<br/>&lt;dir&gt;/&lt;lname&gt;")]
  ri --> held["withHeld<br/>the rows the file no longer lists"]
  held --> filter["filter.go<br/>readable"]
  crate["GET crates/…/…-&lt;version&gt;.crate"] --> art["handlers_local.go<br/>Remote().Artifact"]
  art --> before["remote.go BeforeArtifact<br/>the line's cksum announced"]
  art --> req["remote.go UpstreamRequest<br/>dl expanded"]
  req --> disc[("upstream config.json<br/>discovery.go")]
  req --> dl[("dl host<br/>the .crate")]
  art -- "fill" --> insp["remote_fill.go InspectFill<br/>Cargo.toml and README of the .crate"]
  insp -- "Commit" --> hook["hooks_remote.go commitFill<br/>version row from the line and what was read"]
  ri -- "OnFill" --> rec["hooks_remote.go recordLines<br/>held rows' line and yank"]
  hook --> rows[("cargo_versions")]
  rec --> rows
  rows --> held
  q["GET api/v1/crates?q="] --> s["search.go remoteSearch<br/>Volatile, upstream's api;<br/>keptAway: the rows"]
```

What the platform asks of the remote adapter beside a client's request:

| Asked by | Method | File |
|---|---|---|
| the connection test | `ProbeHint`: a web page, a git index, a success that is no `config.json` (Q-CARGO-50) | [probe_hint.go](../../internal/formats/cargo/probe_hint.go) |
| the catalogue | `Lookup`, `Search` through `<api>/api/v1/crates` (first 100 hits, Q-CARGO-51), `VersionProbe` | [catalogue.go](../../internal/formats/cargo/catalogue.go) |
| the shadowing check | `DocumentSpellings`: an index file with `_` also with every `_` written `-` (Q-CARGO-52), one with two or more also as the crate at the upstream's `api`; `ShadowProbe`, `ReadShadowProbe`: that answer read (Q-CARGO-28420) | [shadow.go](../../internal/formats/cargo/shadow.go) |
| a mirror pass | `MirrorNames` (the include's literal names), `MirrorPlan` (every listed version's `.crate`, Q-CARGO-53) | [mirror.go](../../internal/formats/cargo/mirror.go) |
| the upstream's `404` | `DeletedVersions` (a file never stored), `DeletedStoredVersions` (a stored file, any spelling; Q-CARGO-46) | [remote.go](../../internal/formats/cargo/remote.go) |

| File | Responsibility |
|---|---|
| [remote.go](../../internal/formats/cargo/remote.go) | The descriptor's remote facts (the periods, `MaxDocumentBytes`, `ChecksumAlwaysVerified`, the probe, the catalogue caps); the adapter: `UpstreamRequest` (the index file below the upstream, a `.crate` at the expanded `dl`, the search at `api`), `PrepareFill` (the discovery document and the index file read before they are stored), `BeforeArtifact` (the line's `cksum`, a missing line `404`), `UpstreamQuery`, `ListedVersions`, `DeletedVersions` and `DeletedStoredVersions` (Q-CARGO-46) |
| [discovery.go](../../internal/formats/cargo/discovery.go) | The upstream's `config.json` as the discovery document: `dl`, `api`, `auth-required`; the `dl` expansion with Cargo's markers (Q-CARGO-45) |
| [remote_index.go](../../internal/formats/cargo/remote_index.go) | An upstream's index file read line by line (`walkIndex`, at most `maxIndexLines`, Q-ARCH-1588), a line Quader cannot read left out alone (Q-CARGO-49); `index.ParseLine` takes the members by their exact names, each once, as Cargo does (Q-CARGO-740); `readIndex` keeps and charges every line, `findLine` ends at a version's; the file served with the held lines appended (R-CARGO-016) |
| [remote_fill.go](../../internal/formats/cargo/remote_fill.go) | `FillInspector` and `FillStreamer` (Q-CARGO-20420): the spooled `.crate` read as a publish reads it, then a second time for the README its `Cargo.toml` names ([about.go](../../internal/formats/cargo/crate/about.go)); one a publish would refuse is stored and marked `cargo.unread` |
| [hooks_remote.go](../../internal/formats/cargo/hooks_remote.go) | The fill's commit: the version row from the line the `.crate` was checked against, read by `InspectFill` and taken while the stored index file has the same digest ([Q-ARCH-150040](../spec/architecture.md#q-arch-150040--what-a-hook-needs-of-a-stored-document-is-read-before-its-transaction-and-the-documents-digest-compared-in-it)) and names the `cksum` the `.crate` was held to; the file's row stays held until the commit ends, before the crate's row ([Q-ARCH-150140](../spec/architecture.md#q-arch-150140--a-file-fill-holds-the-row-of-the-document-its-facts-came-from)); with the facts and the README the fill read; `rereadFill`, the same after a second read, by the row's line (Q-STOR-8750); `OnFill`, an upstream's change of a held version's line and yank written onto its row (Q-CARGO-47) |
| [catalogue.go](../../internal/formats/cargo/catalogue.go) | The catalogue: the lookup by exact name in each spelling Cargo tries, the guide `cargo` (Q-CARGO-48), the search through the upstream's `api` (Q-CARGO-51), `VersionProbe` |
| [shadow.go](../../internal/formats/cargo/shadow.go) | The shadowing check's further documents: the other spelling's index file (Q-CARGO-52), the crate at the `api` (Q-CARGO-28420) |
| [probe_hint.go](../../internal/formats/cargo/probe_hint.go) | The connection test's hint: `cargo_sparse_index_expected`, `cargo_git_index`, `cargo_config_unreadable` (Q-CARGO-50) |
| [mirror.go](../../internal/formats/cargo/mirror.go) | The mirror's method `names` and a crate's plan from its index file (Q-CARGO-53) |
| [presets.go](../../internal/formats/cargo/presets.go) | The preset `crates-io` and its two extra hosts |
| [formatdata/cargo/remote.go](../../internal/formatdata/cargo/remote.go) | The stored index file read from the blob store outside any transaction, its digest read in one, the held rows' lines written, the purge of a restore ([backup/fixup/cargo.go](../../internal/backup/fixup/cargo.go)) |

A remote's `.crate` is a version row as a local's, so delete.go, view.go and filter.go treat both classes alike; a remote keeps no
publish and no yank of its own: those routes answer a local and a virtual alone.

## The virtual class

The engine ([internal/virtual](../../internal/virtual)) plans a request (patterns, pins, claims, what each caller may read and fill) and
caches the merge of one index file; the format gives a local member's part, the merge and the spelling.

```mermaid
flowchart LR
  idx["GET &lt;dir&gt;/&lt;lname&gt;"] --> lines["virtual.go virtualLines<br/>the spelling asked, then the others"]
  lines -- "Resolver().Metadata, per spelling" --> eng["the engine<br/>plan, claims, merged-metadata cache"]
  eng --> ld["LocalDocument<br/>a local's rows of that spelling"]
  eng --> rm[("a remote's stored index file")]
  eng --> merge["Merge<br/>first spelling, first member per version"]
  lines -- "the first member's spelling, else 404" --> read["virtualReadable<br/>each line by its member's read"]
  crate["GET crates/…/…-&lt;version&gt;.crate"] --> art["Resolver().Artifact<br/>local, remote stored, remote fetched"]
  w["PUT api/v1/crates/new<br/>DELETE …/yank, PUT …/unyank"] --> wt["writeTarget<br/>the deploy target, else 405"]
  q["GET api/v1/crates?q="] --> vs["search_virtual.go<br/>each member in order, a name once,<br/>counted once"]
```

A version's line comes from the member first in (tier, position), a remote's stored version (its version row) ranking as cached, so the line
and the `.crate` the engine's walk serves come from one member (Q-CARGO-55):

| Part | Read as | Left out |
|---|---|---|
| a local member | `LocalDocument`: its rows of the crate whose spelling's lower case is the path's | a crate held in another spelling |
| a remote member | its stored upstream file as `remote_index.go` reads it, with its held lines (`appendHeld`) | a line Quader cannot read; a version its delivery rules hold back; for a caller who may not fill it, a version it does not store |
| a remote member whose file cannot be read | its held lines alone, `LeftOutMember.Held` | the rest |

| File | Responsibility |
|---|---|
| [virtual.go](../../internal/formats/cargo/virtual.go) | The adapter (`Strategy`, `LocalDocument`, `Merge`); the index file of a spelling decided over the merges of the name's spellings (Q-CARGO-54), the partial mark of a member left out; a `.crate` through the engine's walk; `writeTarget`, the deploy target of a publish, a yank and an unyank (Q-CARGO-56) |
| [search_virtual.go](../../internal/formats/cargo/search_virtual.go) | The virtual's search: each member's own search in resolution order, a name once unless a claim keeps it away, a copy giving way to a remote member's crate (`searchCrate.yields`), a failing upstream answered by the member's rows (Q-CARGO-57); `total` of what the answer could list (`countLess`, Q-CARGO-2760); the members planned anywhere in each, so a caller whose grant names crates searches them (`Classify`'s `NameFiltered` of the search path, Q-AUTHZ-456) |

The publish, the yank and the unyank serve the classes `local` and `virtual` (routes.go): the handler acts on the target and still knows
the virtual's URL, so a dependency that names the virtual's index loses its `registry` as one of the target's does.

A publish, a fill and a copy write the version's dependencies in the commit that inserts its package version (`PutVersionFacts`); the
view reads a version's row by its package version id. The view names a crate's content by the line's `cksum` and marks a remote's crate
that Quader did not read (`Facts.Unread`) incomplete, so its page takes the README and
the license of a local copy of the same `.crate` (api-and-ui.md Q-UI-2413). On an endpoint with exposure rules the index file, the `.crate` and the search are filtered by the version
as published, which a rule's literal names with its build metadata (`publishedVersion`, Q-CARGO-60, Q-CARGO-13020); a remote's search there answers from its rows.

## The setup, the guide and the screens

```mermaid
flowchart LR
  key["repository key<br/>cargo.all"] -- "registryname" --> name["registry name<br/>cargo-all"]
  name -- "envname" --> env["CARGO_REGISTRIES_CARGO_ALL_TOKEN"]
  name --> snip["setup.go<br/>config.toml, cargo login, cargo add, publish"]
  name --> guide["guide.go, guide/*.md<br/>providers, CI lines"]
  snip --> api["the client setup API<br/>token line per credential mode"]
  api --> dialog["Set up client<br/>clients.ts"]
  api --> line["repository page<br/>cargo publish line"]
  view["view.go metadata<br/>kind cargo-crate"] --> facts["cargo-facts.ts"]
  facts --> page["version page<br/>Crate, Dependencies, Features"]
```

| File | Responsibility |
|---|---|
| [setup.go](../../internal/formats/cargo/setup.go) | The client `cargo` and its snippets (R-CARGO-022): `config.toml` with the registry and `cargo:token`, a remote's and a virtual's replacement of crates-io, `cargo login` on standard input where the repository asks a token, `cargo add` per class (Q-CARGO-64), `publish = [...]` and `cargo publish` |
| [guide.go](../../internal/formats/cargo/guide.go), [guide/](../../internal/formats/cargo/guide/) | The guide's sections of every class: the three classes, the configuration, the token and its providers with the CI lines (Q-CARGO-65), install, publish, yank and delete, `Cargo.lock`, troubleshooting |
| [formats/setup.go](../../internal/formats/setup.go) | The template functions `registryname` (the key as Cargo takes it, Q-CARGO-62) and `envname` (its form in a variable's name) |
| [vuln/advisory/source.go](../../internal/vuln/advisory/source.go) | `RUSTSEC-` named the RustSec Advisory Database and linked at rustsec.org (Q-CARGO-63), with the licence the record states, kept at the import (`RecordLicense`, `SourceOfRecord`, Q-CARGO-13021) |
| [clients.ts](../../web/src/app/features/setup/clients.ts) | The tab **Cargo** and the captions of its snippets |
| [cargo-facts.ts](../../web/src/app/views/packages/cargo-facts.ts) | A version's metadata read into the block **Crate**, the dependencies grouped by Cargo's tables, the features and the links (R-CARGO-023, Q-CARGO-66) |
| [repository-content.ts](../../web/src/app/features/repositories/content/repository-content.ts) | `cargoPublish`: the line `cargo publish` where an upload would stand, for a caller who may deploy (Q-UI-2351) |
| [web/e2e/renders/cargo.ts](../../web/e2e/renders/cargo.ts) | The renders' crates: three versions published with the frame Cargo sends, one yanked |

## The leaves

| Package | Responsibility |
|---|---|
| [names](../../internal/formats/cargo/names) | crates.io's names, the canonical name, the index directory and path, the storage path of a `.crate` (R-CARGO-004) |
| [semver](../../internal/formats/cargo/semver) | SemVer 2.0 versions, their canonical form and sort key, Cargo's requirements (R-CARGO-005) |
| [index](../../internal/formats/cargo/index) | The publish frame and its JSON's checks, the index line (R-CARGO-006, R-CARGO-010) |
| [crate](../../internal/formats/cargo/crate) | The bounded `.crate` reader; its `Cargo.toml` by exact key names with the check of its identity, the dependency tables and the features (R-CARGO-007); Cargo's grammar of a target and a feature ([grammar.go](../../internal/formats/cargo/crate/grammar.go), Q-CARGO-5752) |

## Tests

| Tier | Where | Seconds | Data |
|---|---|---|---|
| Unit and kit, the format | [internal/formats/cargo](../../internal/formats/cargo): the kit (`TestR_CARGO_001_Conformance`, its remote fixture in [remote_conformance_test.go](../../internal/formats/cargo/remote_conformance_test.go)) over an in-memory twin of the data port ([mem_test.go](../../internal/formats/cargo/mem_test.go)); the `dl` expansion, an unreadable line left out alone, the held lines and a stored file's deletion ([remote_test.go](../../internal/formats/cargo/remote_test.go)); the probe, also through a virtual ([probe_test.go](../../internal/formats/cargo/probe_test.go)); the hint ([probe_hint_test.go](../../internal/formats/cargo/probe_hint_test.go)); the further spelling ([catalogue_test.go](../../internal/formats/cargo/catalogue_test.go)); the merge and the spelling of the virtual ([virtual_test.go](../../internal/formats/cargo/virtual_test.go)); a publish of Cargo 1.100.1 taken and one whose JSON differs from its `Cargo.toml` refused ([publish_test.go](../../internal/formats/cargo/publish_test.go)); the kit's catalogue cases and its check 5; the kit's lines, ranges and exposure (checks 11, 29, 35); the advisory adapter ([advisory_test.go](../../internal/formats/cargo/advisory_test.go)), the range's edges and a remote's search on an endpoint with rules ([exposure_test.go](../../internal/formats/cargo/exposure_test.go)); the view's members ([view_test.go](../../internal/formats/cargo/view_test.go)) | about 1.5 | `cargotest` crates of a few hundred bytes |
| Unit, the setup | [setup_test.go](../../internal/formats/cargo/setup_test.go): every snippet of the three classes and a public repository, the guide's CI lines; [formats/setup_test.go](../../internal/formats/setup_test.go): the registry's name of five keys | about 0.2 | the key `cargo.all` |
| Web unit | [cargo-facts.spec.ts](../../web/src/app/views/packages/cargo-facts.spec.ts): the block, the groups and qualifiers, the features; the sources of a crate's grade | under 1 | one version's metadata |
| Unit, the data port | [internal/formatdata/cargo](../../internal/formatdata/cargo): the extractor over a line with a renamed, a target's, a build, a dev and another registry's dependency ([facts_test.go](../../internal/formatdata/cargo/facts_test.go)) | under 0.01 | one line of about 1 KB |
| Integration | [test/integration/cargolocal](../../test/integration/cargolocal): the routes, `config.json` of a private and a public repository, the bare token, Bearer and Basic, the publish and its refusals, the repository's own index on two endpoints, a version once, the spelling, `304`, yank and unyank, search with a caller who reads `acme_*` alone, owners and `/me`, an endpoint whose rule admits `>=1.1`, the version's view and the search by
description, a crate's dependent; the delete, the restore, the tombstone, the copy and the move ([delete_test.go](../../test/integration/cargolocal/delete_test.go)) | about 8 to 11 for the area (7.6 s measured at CARGO-7), of which about 5 the first stack | publish bodies of 600 to 900 bytes |
| Integration | [test/integration/cargoremote](../../test/integration/cargoremote) over the counting stub [test/cargostub](../../test/cargostub/stub.go) (index, files and search on three hosts, a registry with `auth-required`): an index file and `config.json` asked once, a `.crate` once from the `dl` host, a mismatch, a held-back version and a missing line, a `404` remembered, a `500`, a held line, a yank upstream, the search, the token, `ignore` refused, the purge; an unreadable line, the deletion of a crate with `_`, a mirror pass, the shadowing check over `acme-core` ([catalogue_test.go](../../test/integration/cargoremote/catalogue_test.go)) | about 9 for the area, of which about 5 the stack | crates of about 300 bytes |
| Integration | [test/integration/cargovirtual](../../test/integration/cargovirtual): two locals and a remote of the stub; a crate of the three from the first member that has each version and its `.crate`, a caller who may not fill the remote, the first member's spelling, a publish, a yank and an unyank through the virtual into its target, `405` without one, the shadowing check over `core-kit`, the search | 5 to 11 for the area, of which the eight cases 1.5 | crates of about 300 bytes |
| Unit, the stub in the cluster | [stub_test.go](../../test/cargostub/stub_test.go): `NewE2E` behind Services on 443 names its configured hosts without a port in `config.json` and serves its crate's line and `.crate` | about 0.2 | a crate of about 300 bytes |
| e2e, set `cargo` | [cargo_test.go](../../test/e2e/cargo_test.go): the client pod's release and edge; publish, build, lock, yank and a locked build through `cargo-all`; a revoked token; a `.crate` through a signed link and its altered bytes refused ([the Cargo tests](e2e.md#the-cargo-tests)) | go test about 10, the step about 60 on a running cluster | crates of one line, under 1 KB |

Run the integration areas with `make integration-run ARGS="./test/integration/cargolocal/ ./test/integration/cargoremote/ ./test/integration/cargovirtual/"`,
the e2e set with `make e2e SET=cargo` on a running `make dev-up`. CI runs the set as `e2e (cargo)` when Cargo's own files change
([e2e-legs.sh](../../.github/scripts/e2e-legs.sh)) and as `format-cargo` in lane 3 of the nightly.
