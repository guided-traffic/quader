# The Helm format

The format `helm` ([formats/helm.md](../spec/formats/helm.md)) serves chart repositories. It is registered with the class `local`: a
repository takes ChartMuseum's upload API (`POST api/charts`, the push plugin's form or a raw body) and a deploy through `/files/`, stores
the archive at `charts/<name>/<name>-<version>.tgz` and serves it; a version is published once, and its row stays as the tombstone of a
deleted one. The index (`index.yaml`), the provenance files and the removal through the API answer `501` until HELM-3; the classes
remote and virtual, the view's facts and the screens come later. Four leaves read a chart's name, its version and its `Chart.yaml` and
write an index one way for the format, its data port and the remote's parse (HELM-1); they import nothing of the format host. The files
come out of an archive through `internal/formats/chartarchive`, the reader the format `oci` shares (HELM-P2).

```mermaid
flowchart LR
  P["POST api/charts<br/>(form field chart or raw body)<br/>PUT /files/…/charts/&lt;name&gt;/&lt;archive&gt;"] --> U["upload.go: spool,<br/>chartarchive.Read"]
  U --> L["chart.Load, CheckFileName,<br/>version.Parse"]
  L --> D["publish: deploy, ownership,<br/>the version once, case, shadowing"]
  D --> C["Commit: the archive"]
  C --> H["hooks.go OnCommit: package lock,<br/>revision row, checks again,<br/>version, properties, helm_versions, event"]
  R["remove, trash, restore"] --> HR["hooks.go: the row's state,<br/>the version, the revision"]
  G["GET charts/&lt;name&gt;/&lt;archive&gt;"] --> S["routes.go handleArchive:<br/>read decision, the stored item"]
```

The checks run twice: before the commit, outside any transaction, so a refusal costs no lock; and in `OnCommit` after the repository's
row of `helm_index_revisions` is locked by raising it, so two uploads of one version, or of two spellings of one name, cannot both pass.
Every hook takes the package row lock first and the revision row last, so no two transactions wait on each other
in a circle.

## Files

| File | Responsibility |
|---|---|
| [format.go](../../internal/formats/helm/format.go) | The descriptor (R-HELM-001), the name rule of patterns, `Inspect` of a stored archive, the signature declaration (none yet) |
| [routes.go](../../internal/formats/helm/routes.go) | The six routes of R-HELM-002, `ArchivePath`, `Classify`, the archive's `GET` (R-HELM-008) and the routes that answer `501` |
| [upload.go](../../internal/formats/helm/upload.go) | `POST api/charts` (R-HELM-009), `RawDeploy` and `ScreenPublish` (R-HELM-011), the checks and the decision before the commit (R-HELM-010) |
| [hooks.go](../../internal/formats/helm/hooks.go) | `OnCommit`, `OnItemsRemoved`, `OnItemsRestored`: the version, its row and the repository's revision in the transaction of the item |
| [errors.go](../../internal/formats/helm/errors.go) | ChartMuseum's `{"error": …}` with the Basic challenge (Q-HELM-22) |
| [store.go](../../internal/formats/helm/store.go), [rows/rows.go](../../internal/formats/helm/rows/rows.go) | The data port and its row types |
| [view.go](../../internal/formats/helm/view.go) | The version order and sort key of the package screens; the facts come with HELM-7 |
| [formatdata/helm/store.go](../../internal/formatdata/helm/store.go) | The port over `helm_versions` and `helm_index_revisions` ([00249_helm.sql](../../internal/meta/postgres/migrations/00249_helm.sql), [queries/helm.sql](../../internal/meta/postgres/queries/helm.sql)); `package.published` |
| [names/names.go](../../internal/formats/helm/names/names.go) | The name rule of `helm create` (R-HELM-003): `Check`; `Fold` and `Confused` for the case confusion a store refuses (Q-HELM-3) |
| [version/version.go](../../internal/formats/helm/version/version.go) | Versions through `github.com/Masterminds/semver/v3`, Helm's library (R-HELM-004): `Parse`, `Original`, `Canonical`, `Compare`, `SortKey`; `Order`, the index's order (precedence, then the newer upload); `ParseConstraint`, `Admits`; `Select`, the version `helm install --version` takes |
| [chartarchive.go](../../internal/formats/chartarchive/chartarchive.go) | The files at a chart archive's root (R-HELM-005, Q-ARCH-1195): `Read` with the members asked for; `Chart.yaml` and `requirements.yaml` refused above their bounds and the walk Helm's loader agrees with, README and `values.yaml` cut for the format `oci` |
| [chart/chart.go](../../internal/formats/helm/chart/chart.go) | The `Chart.yaml` model (R-HELM-005): `Load` with Helm's validation and the bounds, `*Error` naming the file and the field of the `400`, `ArchiveName`, `CheckFileName`; its JSON is the version's facts |
| [chart/decode.go](../../internal/formats/helm/chart/decode.go) | Helm's reading of YAML over the YAML module's node tree (Q-HELM-26): YAML 1.1 scalars, a number's text as Helm makes it, keys without regard to case, aliases and merge keys within 100,000 nodes |
| [index/index.go](../../internal/formats/helm/index/index.go) | The index model (`Header`, `Entry`, `Chart`), `ArchiveURL`, `Sort`, `Write` and the streaming `Writer` (R-HELM-006, Q-HELM-7) |
| [index/write.go](../../internal/formats/helm/index/write.go) | An entry's fixed shape in Helm's field order, the quoting every YAML reader takes |

## Tables

| Table | A row is | Written by |
|---|---|---|
| `helm_versions` | a chart version of a local repository, keyed by its canonical form: the name as written and folded, the version as written, the archive's SHA-256 and size, the facts of `Chart.yaml` (jsonb), the state `live`, `trashed` or `deleted` (the tombstone that keeps the digest) | `OnCommit`, `OnItemsRemoved`, `OnItemsRestored` |
| `helm_index_revisions` | a repository's revision of its index, raised by every commit, removal and restore (a registered revision column) | the same hooks |

Both cascade with their repository and are purged with a retired one (`upstream_repository_purge`).

## Tests

| Test | Tier, data | Seconds |
|---|---|---|
| `TestR_HELM_001_Conformance`, `FuzzR_ARCH_028_Match` | kit over the in-memory twin of the port ([mem_test.go](../../internal/formats/helm/mem_test.go)); archives of about 260 bytes built in the test | 0.04 |
| `TestR_HELM_009_*`, `TestR_HELM_010_*`, `TestR_HELM_011_*` of `helm` | unit, the same archives | under 0.01 each |
| `TestR_HELM_003_*` | unit, strings | under 0.01 |
| `TestR_HELM_004_*` | unit, strings | under 0.01 |
| `TestR_HELM_005_*` | unit, `Chart.yaml` texts of a few lines; one of 128 KiB; an alias bomb of 300 bytes | 0.01 (0.09 with the race detector) |
| `TestR_HELM_005_*`, `TestR_OCI_042_*` of `chartarchive` | unit, archives of 110 to 340 bytes built in the test (the cases at a bound inflate to 64 to 128 KiB) | under 0.01 (0.1 package, 1.3 with the race detector) |
| `TestR_HELM_006_*` | unit, the golden [index.yaml](../../internal/formats/helm/index/testdata/index.yaml) of three charts (3 KiB), its strict decode into a copy of Helm's types, the writer's allocations | 0.01 |
| `TestR_HELM_009_TheChartRepositoryAPI`, `TestR_HELM_010_AVersionIsPublishedOnce` of [helmlocal](../../test/integration/helmlocal/) | integration, one installation each, about 25 requests with archives of about 250 bytes | 2.3 and 1.5 (4.8 the package; shard a) |

`go test ./internal/formats/helm/index/ -run Golden -update` writes the golden index again. The cases of Helm's YAML reading are what
Helm 4.3.1's own decode returned for the same texts; that run is not a test (it needs Helm's module).
