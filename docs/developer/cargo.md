# The Cargo format

Status: the leaves (package CARGO-2 of [cargo-plan.md](../projektplan/plans/cargo-plan.md)), the bare token of Cargo's routes (CARGO-1)
and the format with its class `local` (CARGO-3) are built: the descriptor, the eleven routes, `config.json`, the index files read from
rows, the downloads, the publish and its checks, a version once, the name's spelling, yank and unyank, search, owners and `/me`, errors in
Cargo's form. Delete, restore and copy (CARGO-4), the remote and the virtual class (CARGO-5, CARGO-6, CARGO-8), the view data and the
advisories (CARGO-7), the screens and the setup (CARGO-9) and the e2e set (CARGO-10) are not. The requirements are in
[spec/formats/cargo.md](../spec/formats/cargo.md).

## The local class

```mermaid
flowchart LR
  pub["PUT api/v1/crates/new<br/>JSON and .crate"] --> publish["publish.go<br/>frame, checks, admit"]
  publish -- "spool, Commit" --> hook["hooks.go OnCommit<br/>package row, version, claim"]
  hook --> rows[("cargo_versions<br/>line, facts, yank, state")]
  yank["DELETE …/yank<br/>PUT …/unyank<br/>the platform's yank"] --> y["yank.go<br/>the Yanker"]
  y --> rows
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
| [format.go](../../internal/formats/cargo/format.go) | The descriptor of the class `local` (R-CARGO-001): `FetchLeadFile`, `NoCopy` until CARGO-4, the name rule of patterns (`crateNames`); `Inspect` of a `.crate` that reaches the repository by its path |
| [routes.go](../../internal/formats/cargo/routes.go) | The eleven routes of R-CARGO-002, each with its own matcher and the scheme `AuthSchemeBare`; `Classify`; `PackageDocumentPath`, the crate's index file |
| [config.go](../../internal/formats/cargo/config.go) | `config.json` (R-CARGO-003): `dl` and `api` on the endpoint's base URL, `auth-required` by the repository's visibility |
| [index.go](../../internal/formats/cargo/index.go) | An index file read from the version rows on every request, filtered, with a strong `ETag`, `304` and `Last-Modified` (R-CARGO-006, Q-CARGO-35); `writeDoc`, the document answer every computed route shares |
| [handlers_local.go](../../internal/formats/cargo/handlers_local.go) | A `.crate` as stored, `private, max-age=31536000, immutable` |
| [publish.go](../../internal/formats/cargo/publish.go) | The publish (R-CARGO-010): the frame, `deploy` and the ownership check before the body is read, the spelling (R-CARGO-004), the `.crate` spooled and read against the JSON, the line, the admission of a version once (R-CARGO-011), the shadowing check of a first version |
| [hooks.go](../../internal/formats/cargo/hooks.go) | `OnCommit`: the crate locked by its canonical name, the admission again, the claim, the package version, the properties, the version row, `package.published` |
| [yank.go](../../internal/formats/cargo/yank.go) | Cargo's yank and unyank and the platform's `Yanker` in one function (R-CARGO-012): the line's `yanked`, the reason, the revision, `package.metadata_changed` |
| [search.go](../../internal/formats/cargo/search.go) | The search of a local (R-CARGO-014): the canonical `q` in the canonical name, an exact name first, `max_version` and `total` of what the caller may read |
| [owners.go](../../internal/formats/cargo/owners.go) | Owners `403` with the sentence that names the repository's members; `/me` `303` to the token page |
| [filter.go](../../internal/formats/cargo/filter.go) | `readAccess` by the host's read scope; `readable`, the one filter of every list: the endpoint's and the delivery rules' view and the caller's read of each version's `.crate` |
| [errors.go](../../internal/formats/cargo/errors.go) | Cargo's error list in the shape `galaxy`, the two challenges of a `401` (R-CARGO-008); `cargo_name_taken`, `cargo_version_exists` |
| [store.go](../../internal/formats/cargo/store.go) | The data port `Store`, implemented by [formatdata/cargo](../../internal/formatdata/cargo/store.go) over [cargo.sql](../../internal/meta/postgres/queries/cargo.sql); its row types in [rows](../../internal/formats/cargo/rows/rows.go) |
| [view.go](../../internal/formats/cargo/view.go), [signatures.go](../../internal/formats/cargo/signatures.go), [bastion.go](../../internal/formats/cargo/bastion.go) | The version screens' order (SemVer) and the yank mark, no signature until CARGO-4, the Bastion's facts |
| [cargotest](../../internal/formats/cargo/cargotest/cargotest.go) | A deterministic `.crate` and its publish body of 600 to 900 bytes for the tests of the format and of the integration tier |

The migration [00301_cargo.sql](../../internal/meta/postgres/migrations/00301_cargo.sql) holds one table (Q-CARGO-34):

| Column | What it holds |
|---|---|
| `repo_id`, `name_canon`, `version_canon` | the key: a crate version once per repository, the name in its canonical form, the version without build metadata |
| `name`, `version` | the crate's spelling and the version as published |
| `seq` | the publish order, the order of the lines in the index file |
| `cksum`, `line` | the `.crate`'s SHA-256 and the index line as served |
| `yanked`, `yank_reason` | the yank; the reason only the platform's operation gives |
| `facts`, `readme`, `readme_cut` | the publish's texts for the screens (R-CARGO-007) |
| `state`, `removed_at` | `live`, `trashed` or `deleted`: a removed version stays as a tombstone that keeps its `cksum` and the crate's spelling |

The table is named in `upstream_repository_purge`, which the migration recreates.

**What CARGO-4 to CARGO-10 attach to.** CARGO-4 adds `OnItemsRemoved` and `OnItemsRestored` that move a row between the states, the
copier that writes a row with the source's line, and the signatures; until then the platform's delete of a `.crate` leaves its line in the
index file (H-4107). The remote adapter and the virtual resolution add their classes to `Classes` in format.go and their kinds to the
routes (R-CARGO-002's table); `handleIndex` and `handleSearch` are the local branches the other classes sit beside, and their lines pass
through `readable` too. The view data, `VersionLiner` and `DependencyRanges` extend view.go and filter.go (CARGO-7).

## The leaves

| Package | Responsibility |
|---|---|
| [names](../../internal/formats/cargo/names) | crates.io's names, the canonical name, the index directory and path, the storage path of a `.crate` (R-CARGO-004) |
| [semver](../../internal/formats/cargo/semver) | SemVer 2.0 versions, their canonical form and sort key, Cargo's requirements (R-CARGO-005) |
| [index](../../internal/formats/cargo/index) | The publish frame and its JSON's checks, the index line (R-CARGO-006, R-CARGO-010) |
| [crate](../../internal/formats/cargo/crate) | The bounded `.crate` reader and the check of its `Cargo.toml` (R-CARGO-007) |

## Tests

| Tier | Where | Seconds | Data |
|---|---|---|---|
| Unit and kit, the format | [internal/formats/cargo](../../internal/formats/cargo): the kit (`TestR_CARGO_001_Conformance`) over an in-memory twin of the data port ([mem_test.go](../../internal/formats/cargo/mem_test.go)) | about 0.5 | `cargotest` crates of a few hundred bytes |
| Integration | [test/integration/cargolocal](../../test/integration/cargolocal): the routes, `config.json` of a private and a public repository, the bare token, Bearer and Basic, the publish and its refusals, a version once, the spelling, `304`, yank and unyank, search with a caller who reads `acme_*` alone, owners and `/me` | 3.8 and 6.8 in two local runs | publish bodies of 600 to 900 bytes |

Run the integration area with `make integration-run ARGS="./test/integration/cargolocal/"`. The format has no e2e leg before CARGO-10;
it is listed in [e2e-legs.sh](../../.github/scripts/e2e-legs.sh) as a format without one.
