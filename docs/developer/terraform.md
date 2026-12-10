# The Terraform format

The format `terraform` ([formats/terraform.md](../spec/formats/terraform.md)): the registry protocols of Terraform and OpenTofu. Built is
the local class with modules (TF-3): the publish of a module archive, the module registry protocol by path, delete, restore and reindex.
Providers, the bound host, the download grant and the client setup of the plan are not built yet; the status line of each requirement
says which package builds what. The format contract is [formats.md](formats.md); the security view is
[security/terraform.md](../security/terraform.md).

## What has to be in your head first

- **A module is one archive, stored once.** `PUT <repo URL>upload/modules/<ns>/<name>/<system>/<version>` stores the body as the item
  `modules/<ns>/<name>/<system>/<version>/archive.<tar.gz|zip>`; the type is the body's first bytes, never `Content-Type`
  ([archive.go](../../internal/formats/terraform/archive.go) `readArchive`). The publish answers synchronously, as Debian's does: the
  archive is read through `untrusted` before anything is stored, and a refusal stores nothing.
- **The package name is the address in lower case.** `<ns>/<name>/<system>`: namespace and name fold, the system must already be lower
  case ([names.go](../../internal/formats/terraform/names.go)). The ownership's namespace rule uses `/`, so a claim of `acme` covers
  `acme/*/*`.
- **The documents come from the generic versions.** The version list reads `Host.Packages().Versions` and orders by
  [version](../../internal/formats/terraform/version/version.go) precedence; the download answer reads the archive's type from the
  version's `attributes` (`{"archive":"tar.gz"}`, written by `OnCommit`). Neither reads the format's own tables.
- **The format's tables are for the screens, the tombstones and the reindex.** `tf_versions`, `tf_files` and `tf_tombstones` (migration
  [00228](../../internal/meta/postgres/migrations/00228_terraform_versions.sql)) are written by the storage hooks in the transaction that
  writes or removes the item.
- **Immutable, with tombstones.** The same bytes again answer `200`, other bytes `409 terraform_version_exists`; a trash or a delete
  writes a tombstone, after which the number answers `409 terraform_version_deleted`; a restore from the trash clears it.

```mermaid
flowchart LR
  client[curl / CI job] -- "PUT upload/modules/ns/name/system/version" --> upload[upload.go<br/>names, version, readArchive]
  upload -- "Ingest().Commit(CreateOnly)" --> items[(items)]
  items -- "OnCommit (hooks.go)" --> rows[(packages, package_versions<br/>tf_versions, tf_files)]
  tf[terraform / tofu] -- "GET …/versions" --> handlers[handlers.go]
  handlers -- "Packages().Versions" --> rows
  tf -- "GET …/download → 204 X-Terraform-Get" --> handlers
  tf -- "GET …/archive.tar.gz" --> items
  reindex[job terraform-reindex] -- "path + item" --> rows
```

## Files

| File | Responsibility |
|---|---|
| [format.go](../../internal/formats/terraform/format.go) | The descriptor (class `local`, clients `terraform` and `tofu`, namespace rule `/`, `untrusted.Limits`), the five routes, `Classify`, `PackageDocumentPath` and its rewrite rule |
| [names.go](../../internal/formats/terraform/names.go) | The address grammar of R-TF-003 (held against terraform-registry-address v0.5.0), `Normalize`, the stored layout (`ArchivePath`, `ParsePath`) |
| [version/](../../internal/formats/terraform/version/version.go) | A leaf: SemVer 2.0.0 without build metadata, the leading `v` of an upload, the memcmp-ordered key of `versionkey` |
| [archive.go](../../internal/formats/terraform/archive.go) | `readArchive`: zip or tar.gz by the first bytes, regular files and directories only, no absolute name or `..`, a configuration file at the root (Q-TF-6) |
| [upload.go](../../internal/formats/terraform/upload.go) | The publish and `Inspect`: `201` with the answer of R-TF-004, `200` for the same bytes, `409` otherwise; the item properties `terraform.*` |
| [handlers.go](../../internal/formats/terraform/handlers.go) | Discovery, the version list, the download answer and the archive; the ETag of a document |
| [hooks.go](../../internal/formats/terraform/hooks.go) | `OnCommit` (the generic version with its `attributes`, the format's rows), `OnItemsRemoved` (tombstone, and the rows' deletion at a delete), `OnItemsRestored` (the tombstone cleared) |
| [errors.go](../../internal/formats/terraform/errors.go) | `WriteError` as problem details and the format's codes `terraform_*` |
| [signatures.go](../../internal/formats/terraform/signatures.go) | No signatures for a module, every module archive attested ([signatures.md](../spec/signatures.md) R-SIG-002, R-SIG-044) |
| [view.go](../../internal/formats/terraform/view.go), [cleanup.go](../../internal/formats/terraform/cleanup.go) | The package view (precedence, stored versions, the archive's metadata) and the release line of the cleanup |
| [setup.go](../../internal/formats/terraform/setup.go), [guide/](../../internal/formats/terraform/guide/) | A first setup (the `credentials` block, `init`) and the guide, which the kit asks of every format with clients |
| [port.go](../../internal/formats/terraform/port.go), [rows/](../../internal/formats/terraform/rows/rows.go) | The data port the format declares and its values |
| [internal/formatdata/terraform](../../internal/formatdata/terraform/store.go) | The data port over the statements of [terraform.sql](../../internal/meta/postgres/queries/terraform.sql), the tables' backup class `data`, and the job `terraform-reindex` ([reindex.go](../../internal/formatdata/terraform/reindex.go)) |

## The reindex

`POST …/reindex` of a local repository enqueues `terraform-reindex` (queue `index`, coalesce under `index:<repository id>`). The job walks
the live module archives by path, 200 per transaction, and writes `tf_versions` and `tf_files` from each archive's path and item: the
path names the module, the version and the type, so no archive's bytes are read. A tombstoned number is left alone; a row it finds as it
is stays untouched (the upserts count only the rows they change), so the revision of a module rises only when its rows changed. The job
checkpoints by path; its result counts `read`, `written` and `skipped`.

## Tests

| Tier | Where | Run time [V, 2026-12-10, development machine] | Data |
|---|---|---|---|
| Unit and kit | [internal/formats/terraform](../../internal/formats/terraform) | 1.4 s plain, 3.0 s with race and coverage; the kit 0.22 s | the fixtures of `testdata`, 2.3 KB together, made with bsdtar 3.5.3 and Info-ZIP 3.0 from a module `terraform validate` of Terraform 1.15.8 accepts; the crafted archives with the same tools (a link, a hard link, `..`, an absolute name, no configuration at the root) |
| Unit | [internal/formatdata/terraform](../../internal/formatdata/terraform/reindex_test.go) | 0.3 s | paths |
| Integration | [test/integration/terraformlocal](../../test/integration/terraformlocal) (shard a) | 4.3 s of tests, 5.1 s for the package | the two fixture archives |

The e2e set of the clients, the grant's cases and the bound host's come with their packages.

## What TF-4 and TF-5 build on

- **TF-4 (providers):** `rows.KindProvider` and the `kind` columns exist; `RemoveVersion` takes the tombstone's kind; the version
  `attributes` carry what the download answer needs without a read of the format's tables; discovery gains `providers.v1` in
  `discovery` of handlers.go. Declaring signatures there makes a module archive `GateArtifact` ([H-3006](../security/terraform.md#h-3006--the-signature-gate-of-a-terraform-repository-passes-every-module)).
- **TF-5 (client surface):** `setup.go` is replaced by the bound host's data and the `TF_TOKEN_<host>` lines; the guide's headings are
  units of [guide-titles.ts](../../web/src/app/features/guides/guide-titles.ts); `FORMAT_CLIENTS` names `terraform` and `tofu`; the
  render set lists `terraform` with an empty budget.
