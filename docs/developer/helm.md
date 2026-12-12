# The Helm format

The format `helm` ([formats/helm.md](../spec/formats/helm.md)) serves chart repositories. It is registered with the class `local`: a
repository takes ChartMuseum's upload API (`POST api/charts`, the push plugin's form or a raw body) and a deploy through `/files/`, stores
the archive at `charts/<name>/<name>-<version>.tgz` beside its provenance file `<archive>.prov` and serves both; a version is published
once, and its row stays as the tombstone of a deleted one. `index.yaml` is rendered from the rows at the request (HELM-3), and
`DELETE api/charts/<name>/<version>` removes a version with its `.prov`. A version's page reads its facts and the archive's README and
values, and the platform deprecates a version (HELM-7). The classes remote and virtual and the screens come later. Four leaves read a
chart's name, its version and its `Chart.yaml` and
write an index one way for the format, its data port and the remote's parse (HELM-1); they import nothing of the format host. The files
come out of an archive through `internal/formats/chartarchive`, the reader the format `oci` shares (HELM-P2).

```mermaid
flowchart LR
  P["POST api/charts<br/>(form fields chart and prov, or raw body)<br/>PUT /files/…/charts/&lt;name&gt;/&lt;archive&gt;"] --> U["upload.go: spool,<br/>chartarchive.Read"]
  U --> L["chart.Load, CheckFileName,<br/>version.Parse; provenance.Parse<br/>and the archive's digest"]
  L --> D["publish: deploy, ownership,<br/>the version once, case, shadowing"]
  D --> C["Commit: the archive,<br/>the .prov its companion"]
  C --> H["hooks.go OnCommit: package lock,<br/>revision row, checks again,<br/>version, properties, helm_versions,<br/>runtimes, dependencies, event"]
  PV["POST api/prov<br/>PUT …/&lt;archive&gt;.prov"] --> UP["upload_prov.go: the version live<br/>with the digest, once"] --> HP["OnCommit: package lock,<br/>the version again, LinkItem"]
  X["DELETE api/charts/&lt;name&gt;/&lt;version&gt;"] --> R
  R["remove, trash, restore"] --> HR["hooks.go: the row's state,<br/>the version, the revision;<br/>Cascade of the .prov when permanent"]
  G["GET charts/&lt;name&gt;/&lt;archive&gt;[.prov]"] --> S["read decision, the stored item"]
  I["GET index.yaml"] --> IX["handlers_local.go: revision → key → 304<br/>or rendition, else IndexRows →<br/>PathsAllowed per batch → index.Writer"]
  DP["PUT/DELETE …/deprecation"] --> DE["deprecation.go: deploy, lock,<br/>helm_versions.chart deprecated,<br/>revision, event"]
```

The index of a caller who reads the whole repository is kept in the replica's rendition cache under the repository's revision, and its
ETag is a hash of that key, so a `304` costs one indexed query. Any other caller renders on every request, and its ETag takes the body's
digest too (Q-HELM-30). The rows come from one statement that returns the revision with them (`HelmIndexRows`), so a rendering is keyed
by the revision of its own rows.

The checks run twice: before the commit, outside any transaction, so a refusal costs no lock; and in `OnCommit` after the repository's
row of `helm_index_revisions` is locked by raising it, so two uploads of one version, or of two spellings of one name, cannot both pass.
Every hook takes the package row lock first and the revision row last, so no two transactions wait on each other
in a circle.

## Files

| File | Responsibility |
|---|---|
| [format.go](../../internal/formats/helm/format.go) | The descriptor (R-HELM-001), the name rule of patterns, `Inspect` of a stored archive or `.prov` |
| [bastion.go](../../internal/formats/helm/bastion.go) | The Bastion's facts (R-HELM-023): the error shape |
| [routes.go](../../internal/formats/helm/routes.go) | The six routes of R-HELM-002, `ArchivePath`, `Classify`, the archive's `GET` (R-HELM-008) |
| [handlers_local.go](../../internal/formats/helm/handlers_local.go) | `index.yaml` (R-HELM-006, R-HELM-007): key, ETag, `304`, rendition, the render in batches; the `.prov`'s `GET`; `DELETE api/charts/<name>/<version>` (R-HELM-012) |
| [upload.go](../../internal/formats/helm/upload.go) | `POST api/charts` (R-HELM-009), `RawDeploy` and `ScreenPublish` (R-HELM-011), the checks and the decision before the commit (R-HELM-010) |
| [upload_prov.go](../../internal/formats/helm/upload_prov.go) | A provenance file: `POST api/prov`, the `PUT` of a `.prov`, the check against the archive, `commitProv` (R-HELM-023) |
| [signatures.go](../../internal/formats/helm/signatures.go) | The declaration, `Detect` of a `.prov` (subject the archive, content the cleartext), `Gate`, `AttestationSubjects` (R-SIG-002, R-SIG-044, R-SIG-063) |
| [provenance/provenance.go](../../internal/formats/helm/provenance/provenance.go) | The leaf that reads a provenance file as Helm does: the cleartext, the chart's name and version, the archive's digest under `files` |
| [hooks.go](../../internal/formats/helm/hooks.go) | `OnCommit`, `OnItemsRemoved` (with the `.prov`'s cascade), `OnItemsRestored`: the version, its row and the repository's revision in the transaction of the item |
| [errors.go](../../internal/formats/helm/errors.go) | ChartMuseum's `{"error": …}` with the Basic challenge (Q-HELM-22) |
| [store.go](../../internal/formats/helm/store.go), [rows/rows.go](../../internal/formats/helm/rows/rows.go) | The data port and its row types |
| [view.go](../../internal/formats/helm/view.go) | The version order and sort key; `Find`; `Describe` in the OCI chart's shape (Q-HELM-31): `chart`, `images`, `digest`, and `chartFiles` and the README out of the stored archive for a details read; the deprecation of `Chart.yaml` or the platform |
| [deprecation.go](../../internal/formats/helm/deprecation.go) | `Deprecator` (R-HELM-012): one version, the flag alone, a `Chart.yaml`'s never cleared; the flag in `helm_versions.chart` with the revision in one transaction (Q-HELM-32) |
| [dependencies.go](../../internal/formats/helm/dependencies.go), [cleanup.go](../../internal/formats/helm/cleanup.go) | `DependencyRanges` by Helm's constraint check, `RangeUnknown` for what it does not read (`""`, `latest`); `VersionLiner`: three numbers, one line |
| [chart/images.go](../../internal/formats/helm/chart/images.go) | `ImagesOf`: the list of `artifacthub.io/images` within 64 entries of 512 bytes, the rest counted, a text that is no list `Invalid` |
| [formatdata/helm/facts.go](../../internal/formatdata/helm/facts.go) | The extractors `Runtimes` (`kubeVersion`) and `Dependencies` (no row for `oci://`, `file://`), `PutVersionFacts` at the upload, the task `describe`'s sources, the view's reads and the deprecation's update ([queries/helm_view.sql](../../internal/meta/postgres/queries/helm_view.sql)) |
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
| `helm_versions` | a chart version of a local repository, keyed by its canonical form: the name as written and folded, the version as written, the archive's SHA-256 and size, the facts of `Chart.yaml` (jsonb, with `deprecated` set or removed by the platform), the state `live`, `trashed` or `deleted` (the tombstone that keeps the digest) | `OnCommit`, `OnItemsRemoved`, `OnItemsRestored`; `Deprecate` |
| `package_runtimes`, `package_dependencies` | the version's `kubeVersion` as `kubernetes`, its dependencies by name and range (the platform's tables) | `OnCommit` through `PutVersionFacts`; the task `describe` |
| `helm_index_revisions` | a repository's revision of its index, raised by every commit, removal and restore (a registered revision column) | the same hooks |

Both cascade with their repository and are purged with a retired one (`upstream_repository_purge`).

## Tests

| Test | Tier, data | Seconds |
|---|---|---|
| `TestR_HELM_001_Conformance`, `FuzzR_ARCH_028_Match` | kit over the in-memory twin of the port ([mem_test.go](../../internal/formats/helm/mem_test.go)); archives of about 260 bytes built in the test, `.prov` files signed with an Ed25519 key made once; check 11 over five versions and six ranges | 0.09 |
| `TestR_HELM_006_*`, `TestR_HELM_009_*` to `TestR_HELM_012_*`, `TestR_HELM_023_AProvenanceFile` of `helm` | unit, the same archives and `.prov` files | under 0.01 each |
| `TestR_HELM_023_*` of `provenance` | unit, signed texts of a few lines, one key per case | under 0.01 |
| `TestR_HELM_012_AVersionIsDeprecated…`, `TestR_HELM_021_*` of `helm` | unit over the twin's facts ([facts_mem_test.go](../../internal/formats/helm/facts_mem_test.go)); archives of about 900 bytes | under 0.01 each |
| `TestR_HELM_022_*` of `chart` and `formatdata/helm` | unit, annotation and `Chart.yaml` texts of a few lines | under 0.01 each |
| `TestR_HELM_003_*` | unit, strings | under 0.01 |
| `TestR_HELM_004_*` | unit, strings | under 0.01 |
| `TestR_HELM_005_*` | unit, `Chart.yaml` texts of a few lines; one of 128 KiB; an alias bomb of 300 bytes | 0.01 (0.09 with the race detector) |
| `TestR_HELM_005_*`, `TestR_OCI_042_*` of `chartarchive` | unit, archives of 110 to 340 bytes built in the test (the cases at a bound inflate to 64 to 128 KiB) | under 0.01 (0.1 package, 1.3 with the race detector) |
| `TestR_HELM_006_*` | unit, the golden [index.yaml](../../internal/formats/helm/index/testdata/index.yaml) of three charts (3 KiB), its strict decode into a copy of Helm's types, the writer's allocations | 0.01 |
| `TestR_HELM_009_TheChartRepositoryAPI`, `TestR_HELM_010_AVersionIsPublishedOnce` of [helmlocal](../../test/integration/helmlocal/) | integration, one installation each, about 25 requests with archives of about 250 bytes | 1.0 and 1.1 |
| `TestR_HELM_006_TheIndexOfALocalRepository` of helmlocal | integration, a second replica, about ten requests | 3.9 |
| `TestR_HELM_023_AProvenanceFileIsStoredServedAndVerified` of helmlocal | integration, a worker replica, the fixture of [testdata/](../../test/integration/helmlocal/testdata/): an archive of 211 bytes, its `.prov` of 556 bytes, the public key | 1.4 |
| `TestR_HELM_022_AVersionsFactsReachThePlatform` of helmlocal | integration, one installation, two archives of 900 and 300 bytes, about ten requests: the store's SQL the twin stands in for | 3.2 |

`go test ./internal/formats/helm/index/ -run Golden -update` writes the golden index again. `go run
./test/integration/helmlocal/testdata/gen.go` makes the signed fixture again with a new key. The cases of Helm's YAML reading are what
Helm 4.3.1's own decode returned for the same texts; that run is not a test (it needs Helm's module).
