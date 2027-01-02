# Helm chart repositories

Status: specified on 2026-12-12 for block B's F3 and built whole: HELM-1's leaves (names, versions, `Chart.yaml`, the index writer), the
format with the class local, its upload (HELM-2), its index, provenance files and removal (HELM-3), the class remote reading its
upstream's index (HELM-4) with its presets, catalogue and mirror (HELM-5), the class virtual merging its members (HELM-6), the view and
the extractors (HELM-7), the setup, the guide and the screens (HELM-8) and the e2e set `helm` (HELM-9). Every requirement names the package of
[helm-plan.md](../../projektplan/plans/helm-plan.md) that built it (`HELM-<n>` the format's, `HELM-P<n>` the platform's). Facts marked
[V] were read in the code at `738ca2454` (2026-12-12).

This page specifies how Quader serves Helm charts in chart repositories: the format `helm` with the classes `local`, `remote` and
`virtual`; the `index.yaml` and the chart archives that `helm repo add`, `helm repo update`, `helm install` and `helm dependency update`
read; the upload API that the push plugin `helm cm-push` and a plain `curl` use; how a remote reads an upstream index, whose archives often
live on another host; how a virtual repository merges its members' indexes; what is read of a chart; provenance files; the screens, the
setup and the tests. Mechanisms shared by all formats are owned by other pages and only refined here:

| Topic | Owner |
|---|---|
| Repository model, classes, keys, patterns, the virtual resolution, claims and pins, the deploy target | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-003, R-REPO-018 to R-REPO-023) |
| Remote request path, flights, caches, URL rewriting, presets, probes, the shadowing check, mirrors | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-024 to R-REPO-029, R-REPO-043, R-REPO-048, R-REPO-050 to R-REPO-052, R-REPO-062, R-REPO-065) |
| Ingestion, items, the trash can, quotas, `Range` and conditional requests | [storage.md](../storage.md) (R-STOR-003, R-STOR-015, R-STOR-022) |
| Basic credentials with any user name, the 401 challenge | [identity-and-authentication.md](../identity-and-authentication.md) (R-AUTH-001, R-AUTH-002) |
| Actions `deploy`, `overwrite`, `delete`, name and path patterns, the cache fill, virtual repositories, hidden existence | [authorization.md](../authorization.md) (R-AUTHZ-005, R-AUTHZ-006, R-AUTHZ-008, R-AUTHZ-009, R-AUTHZ-016, R-AUTHZ-017) |
| Deprecated versions; the fetch of a version; the dependencies of a version | [api-and-ui.md](../api-and-ui.md) (R-API-079, R-API-085, R-API-086) |
| Format contract, kit, untrusted input, the route table, renditions | [architecture.md](../architecture.md) (R-ARCH-005, R-ARCH-008, R-ARCH-010, R-ARCH-012, R-ARCH-028) |
| The runtimes' end of life | [vulnerability-scanning.md](../vulnerability-scanning.md) (R-VULN-038, R-VULN-056) |
| The malware gate, signatures and receipt attestations, the Bastion | [malware-scanning.md](../malware-scanning.md) (R-MAL-013, R-MAL-016), [signatures.md](../signatures.md) (R-SIG-002, R-SIG-022, R-SIG-044), [bastion.md](../bastion.md) |
| Helm charts stored as OCI artifacts (`helm push`, `oci://`) | [oci.md](oci.md) (R-OCI-042), phase F5 |

Covers: [features/formats/helm.md](../../features/formats/helm.md) (`PKG-HELM-*`); `PKG-HELM-013` and `PKG-HELM-015` are deferred, and
`PKG-HELM-017` to `PKG-HELM-022` are the OCI flavor's (R-HELM-001, the Deferred table).

External references, normative wherever this page does not say otherwise: Helm's [chart repository guide](https://helm.sh/docs/topics/chart_repository/),
[charts](https://helm.sh/docs/topics/charts/) (`Chart.yaml`, `apiVersion` v1 and v2, dependencies), [provenance and integrity](https://helm.sh/docs/topics/provenance/),
[`helm repo add`](https://helm.sh/docs/helm/helm_repo_add/), [Semantic Versioning 2.0.0](https://semver.org/) as the library
[Masterminds/semver](https://github.com/Masterminds/semver) reads it for Helm, the chart repository API of
[ChartMuseum](https://github.com/helm/chartmuseum#api) and its push plugin [helm-push](https://github.com/chartmuseum/helm-push).

## Conventions on this page

| Placeholder | Meaning |
|---|---|
| `<repo>` | The chart repository URL, `https://quader.example.com/api/helm/<p>/<r>/` *(example)*: what `helm repo add` takes |
| `<p>/<r>` | The project key and the repository key; `helm-local`, `helm-remote`, `helm-all` are example keys of the three classes |
| `<name>` | A chart's name (R-HELM-003): `ingress-gateway`, `cert-manager` |
| `<version>` | A chart version as written in its `Chart.yaml` (R-HELM-004): `1.4.0`, `v1.22.0-beta.0`, `0.1.0+build.7` |
| `<archive>` | A chart archive's file name, `<name>-<version>.tgz`, as `helm package` writes it |

Tags: [V] read in this repository's code; [V-live] a run of Helm 4.3.3 or of the push plugin 0.11.1 against a local stub, a measurement on a
workstation, or one request to an upstream named, on 2026-12-12; [V-doc] read in the references above or in Helm 4.3.3's source on
2026-12-12; [I] inferred, proven by the test the requirement names.

## Client behaviour this page relies on

| Fact | Tag | Used by |
|---|---|---|
| `helm repo add` and `helm repo update` ask `GET <repo>index.yaml` with no `Accept`, no `If-None-Match`, no `If-Modified-Since` and no `Accept-Encoding`: every update downloads the whole index | [V-live] | R-HELM-006, Q-HELM-5 |
| A `401` without credentials makes `helm repo add` fail; with `--username` and `--password-stdin` Helm sends Basic credentials, to the repository's own host only, unless `--pass-credentials` is given | [V-live] | R-HELM-002, R-HELM-020 |
| An archive URL in the index may be relative; Helm resolves it against the repository URL with a trailing slash; `+` stays literal in the path | [V-live] | Q-HELM-6 |
| Helm reads an index in JSON or in YAML; YAML is read strictly: a field Helm does not know refuses the whole index; an entry that fails Helm's validation of a chart (name, SemVer version, `type`, maintainers) is skipped with a warning; two dependencies with one name or alias pass the index loader, which ignores that error, and fail Helm's chart loader | [V-doc] `loadIndex` and `ignoreSkippableChartValidationError` of `repo/index.go` | R-HELM-006, R-HELM-007 |
| Helm reads `Chart.yaml` and an index through `sigs.k8s.io/yaml`: YAML 1.1 into generic values, then JSON into its structs. An unquoted number or boolean in a text field becomes its text as Go writes a 32-bit float or an integer (`version: 1.10` is `1.1`, `appVersion: 0755` is `493`, `yes` is `true`); a key matches its field without regard to case; anchors and merge keys are followed | [V-live] Helm 4.3.1's `chart.Metadata` decode over a test's text, HELM-1 | R-HELM-005, Q-HELM-26 |
| Helm's loader reads `requirements.yaml` over `Chart.yaml` whatever the `apiVersion` (for v2 with a warning). Its archive reader drops the first segment of an entry's name, cleans the rest, refuses a file outside the chart's directory, takes `\` for a separator and removes a UTF-8 byte order mark from every file | [V-doc] `LoadFiles` of `pkg/chart/v2/loader/load.go` and `LoadArchiveFiles` of `pkg/chart/loader/archive/archive.go`, Helm 4.3.1 and 3.22.0, HELM-P2 | R-HELM-005 |
| Helm reads an index of at most 100 MiB (`MaxIndexGetSize`) and 100,000 versions (`MaxIndexEntries`) | [V-doc] | Q-HELM-14 |
| `helm install`, `helm template` and `helm pull --verify` compare the archive with the entry's `digest` and keep archives in a cache keyed by it; a plain `helm pull` does not compare | [V-live], [V-doc] `chart_downloader.go` | R-HELM-007 |
| `--verify` fetches `<archive URL>.prov` and checks it against the user's keyring | [V-doc] | R-HELM-008, R-HELM-023 |
| `--version 1.2.3` takes the version whose string is exactly `1.2.3` first, else the first version of the sorted list the constraint admits | [V-doc] `IndexFile.Get` | Q-HELM-4 |
| `helm push` speaks only OCI; Helm has no command that uploads to a chart repository | [V-doc] | R-HELM-009 |
| The push plugin `cm-push` 0.11.1 runs under Helm 4.3.3 with the Helm 4 manifest its release archive carries; it reads `serverInfo.contextPath` from the client's cached index, posts `multipart/form-data` with the field `chart` to `<contextPath>/api/charts` (chunked, no `Content-Length`), adds `?force` with `--force`, takes `201` or `202` as success, and sends the repository entry's Basic credentials | [V-live], [V-doc] `cm_main.go`, `cm_upload.go` | R-HELM-009, Q-HELM-8 |
| Upstream indexes, read on 2026-12-12: prometheus-community 6,956,742 bytes with archives on github.com; grafana's archives on github.com too; argo's and jetstack's relative URLs, jetstack's below `charts/` with versions with a leading `v`; `max-age=600` but jetstack `14400`; charts.bitnami.com `302` to an index of 27,725,572 bytes | [V-live] | R-HELM-013, Q-HELM-16, Q-HELM-17 |
| Parsing an index with Quader's YAML library allocates about 16 bytes per byte: 5.6 MB 92 MiB in 0.22 s, 17 MB 278 MiB in 0.63 s, 34 MB 557 MiB in 1.27 s; encoding 30,000 versions through a document tree takes 1.37 s | [V-live] a synthetic index, `go.yaml.in/yaml/v3` v3.0.5 | Q-HELM-7, Q-HELM-14 |

## The format

### R-HELM-001 · The Helm format and its descriptor
Priority: **P1** · Covers: PKG-HELM-001

Status: **Built** (HELM-2: [format.go](../../../internal/formats/helm/format.go) registers the format after `pypi` with the class
`local` and the rows `name`, `protocolBasePath`, `patternSubject`, `packageNames`, `noPackageDocument`, `pinsAndClaims`,
`ownershipDefault`, `PropertyPrefix`, `VersionFetch`, the Bastion's error shape and `DataPort`; `ItemsRestorer`, `RawDeployer` and
`ScreenPublisher`; `helm` among `FormatName` and `LocalFormatName` of the API; unit `TestR_API_079_…`'s row and the kit
`TestR_HELM_001_Conformance`; HELM-3: the signature declaration and its detector ([signatures.go](../../../internal/formats/helm/signatures.go)),
the Bastion's facts ([bastion.go](../../../internal/formats/helm/bastion.go)), the kit's checks 12, 18, 19, 21 and 25 over them; HELM-4:
the class remote with `defaultMetadataTtlSeconds`, `defaultNotFoundTtlSeconds`, `checksumAlwaysVerified`, `VerifyAnnouncedDigests`,
`MaxDocumentBytes`, `NotifyAreas`, `Probes`, `Catalogue` (`Lookup` and `NoLevels`; `Search` since HELM-8, Q-HELM-33), `VersionCanon` and
`DownloadUnit` ([remote.go](../../../internal/formats/helm/remote.go)), `priorityMembers` ([virtual.go](../../../internal/formats/helm/virtual.go)),
`helm` among `RemoteFormatName` of the API, and the kit's remote checks 4, 22, 23, 24 and 28; HELM-7:
`Deprecator` ([deprecation.go](../../../internal/formats/helm/deprecation.go)), `VersionLiner` ([cleanup.go](../../../internal/formats/helm/cleanup.go))
and `DependencyRanges` ([dependencies.go](../../../internal/formats/helm/dependencies.go)), the kit's check 11 over five versions and six
ranges; HELM-5: `upstreamPresets` ([presets.go](../../../internal/formats/helm/presets.go)), `probePath`, the `NameServer`
([names_server.go](../../../internal/formats/helm/names_server.go)) and the mirror's `Lister` ([mirror.go](../../../internal/formats/helm/mirror.go));
HELM-6: the class virtual and its adapter ([virtual.go](../../../internal/formats/helm/virtual.go)), `helm` among
`VirtualFormatName` of the API, the kit's check 5 over a local and a remote member; HELM-8: `ProbeHinter` ([probe_hint.go](../../../internal/formats/helm/probe_hint.go))
and `Search` with the screen's sentences (Q-HELM-33), `Clients` ([setup.go](../../../internal/formats/helm/setup.go)) and the guide
([guide.go](../../../internal/formats/helm/guide.go)), the kit's check 8 over both).

The format `helm` is registered in `internal/formats/all` ([all.go](../../../internal/formats/all/all.go) [V], after `pypi`) with this
descriptor; `GET /api/v1/formats` returns it:

| Field | Value | Why |
|---|---|---|
| `name`, display name | `helm`, `Helm` | the name Helm's users know |
| `classes` | `["local","remote","virtual"]` | FULL.md F3 |
| `protocolBasePath` | `/api/helm/{project}/{key}/` | the chart repository URL `helm repo add` takes (Q-HELM-1) |
| `upstreamPresets` | `prometheus-community`, the default and the only one | R-HELM-014, Q-HELM-17 |
| `probePath` | `index.yaml` | R-HELM-014 |
| `defaultMetadataTtlSeconds`, `defaultNotFoundTtlSeconds` | `600`, `1800` | Q-HELM-16 |
| `patternSubject`, `packageNames` | `name`, `true` | patterns, claims and rules act on the chart's name |
| `noPackageDocument` | "a chart repository has one index for all its charts" | R-HELM-015 |
| `priorityMembers`, `pinsAndClaims`, `ownershipDefault` | `true`, `true`, `enforce` | a local chart's name keeps remotes away from it (R-HELM-017) |
| `checksumAlwaysVerified`, `VerifyAnnouncedDigests` | `true` | an entry's `digest` binds its archive (R-HELM-013) |
| `wiki`, `unlistable`, `namespaces`, `checksumSidecars` | `true`, `false`, none, `false` | the README read from the archive is wiki content (R-HELM-005, [authorization.md](../authorization.md) R-AUTHZ-034), so a repository's settings offer its wiki level; clients read the index; no namespaces; the digest is in the index |
| `clients` | `helm`, `helm-push` | R-HELM-019 |
| `PropertyPrefix` | `helm.` | `helm.name`, `helm.version`, `helm.appVersion` on every archive (R-HELM-005) |
| `MaxDocumentBytes` | 128 MiB | a remote's upstream index (Q-HELM-3810) |
| `VersionCanon` | the canonical SemVer of R-HELM-004 | delivery rules and the catalogue |
| `VersionFetch` | `FetchLeadFile` | the archive is the version; its `.prov` is no fetch |
| `DownloadUnit` | `DownloadUnitVersion` | an archive and its `.prov` one caller fetches are one download |
| `Probes` | `helm.chart.get`, `HEAD` | Q-HELM-18 |
| `PassThrough` | `true` | a chart's archive and its `.prov` are answered from the remote engine's answer and never read back from the store, so a remote may pass them through ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-044, Q-REPO-595); kit check 32 |
| `Catalogue` | `Lookup`, `Search`; `NoLevels` with its reason | Q-HELM-19 |
| Bastion facts | error shape `npm` (`{"error": "<detail>"}`); no route read with a body | R-HELM-023 |
| `DataPort`, `NotifyAreas` | the format's store; `metadata_changed` | the side tables; a remote's index replaced |

- The format implements, of R-ARCH-008's tables, `ItemsRestorer`, `PackagesLocker`, `RawDeployer`, `ScreenPublisher`, `Deprecator`,
  `VersionLiner` and `DependencyRanges`, and no `RemovalLocker` (Q-HELM-29); on its remote adapter `Catalogue`, `VersionProber`, `MirrorLister`,
  `ProbeHinter`, `NameServer` and `DocumentNamedArtifacts` in the form HELM-P1 gives it ([repositories-and-proxy.md](../repositories-and-proxy.md) Q-REPO-570). It
  implements no `VulnerabilityAdapter` (R-HELM-022) and no `Yanker`: Helm has no yank.
- **Two flavors of Helm charts, two formats.** A chart pushed with `helm push` to an `oci://` address is an OCI artifact of the format
  `oci`, shown as a chart (R-OCI-042); a chart in a chart repository (`index.yaml`) is this format's. A user of the first runs
  `helm registry login` and `oci://` references against an OCI repository; a user of the second runs `helm repo add` against a Helm
  repository. Each answers only its own protocol: `helm repo add` against an OCI repository finds no `index.yaml`, and an `oci://`
  reference to a Helm repository finds no registry. A virtual repository holds members of its own format, so the two flavors never meet
  in one. F3 changes nothing of the OCI flavor: the version page of both shows the same chart blocks (Q-UI-2030), and the reader of a
  chart archive is shared (HELM-P2, [architecture.md](../architecture.md) Q-ARCH-1195). Moving charts between the flavors is F5's.
- `internal/archtest` keeps the platform free of the format: no package outside `internal/formats/helm`, `internal/formatdata/helm` and the
  composition root names it ([imports.go](../../../internal/archtest/imports.go) [V]). What the platform gains for F3 names no format
  (HELM-P1, HELM-P2).

Acceptance criteria:

- Unit (`formats/all`): the descriptor registers; `TestR_API_079_…` holds `FetchLeadFile`; the kit runs over the format
  (`TestR_HELM_001_Conformance`).

### R-HELM-002 · The repository URL, the index and the archives
Priority: **P1** · Covers: PKG-HELM-003

Status: **Built** (HELM-2: [routes.go](../../../internal/formats/helm/routes.go) declares the six routes; the upload, an archive of
a local repository (R-HELM-008), the error shape with the Basic challenge, `404` and `405`; integration
`TestR_HELM_009_TheChartRepositoryAPI`; HELM-3: `index.yaml`, a provenance file, `api/prov` and the removal of a local repository;
HELM-4: `index.yaml`, an archive and a provenance file of a remote ([handlers_remote.go](../../../internal/formats/helm/handlers_remote.go));
HELM-6: the routes of the virtual class ([handlers_virtual.go](../../../internal/formats/helm/handlers_virtual.go)), integration
`TestR_HELM_017_AVirtualRepositoryMergesItsMembersAndTakesUploads`).

The routes below `/api/helm/{project}/{key}/`, mounted by the dispatcher as every format's (R-ARCH-005):

| Method and path | Route | Classes | Answer |
|---|---|---|---|
| `GET`, `HEAD` `index.yaml` | `helm.index.get` | all | the index (R-HELM-006, R-HELM-013, R-HELM-017) |
| `GET`, `HEAD` `charts/<name>/<archive>` | `helm.chart.get` | all | a chart archive (R-HELM-008) |
| `GET`, `HEAD` `charts/<name>/<archive>.prov` | `helm.prov.get` | all | its provenance file (R-HELM-008) |
| `POST` `api/charts` | `helm.upload.chart` | local, virtual | an upload of a chart and its provenance file (R-HELM-009) |
| `POST` `api/prov` | `helm.upload.prov` | local, virtual | an upload of a provenance file alone (R-HELM-009) |
| `DELETE` `api/charts/<name>/<version>` | `helm.chart.delete` | local, virtual | a version's removal (R-HELM-012); `405` through a virtual (R-HELM-018) |

- `helm repo add <alias> <repo>` takes the URL with or without its last slash; Helm asks `<repo>index.yaml` (Q-HELM-1).
- Any other path answers `404`; a method a route does not take answers `405` with `Allow`. ChartMuseum's read API (`GET api/charts…`)
  is not served: no Helm client reads it, and the package API serves a version's facts.
- **Errors** are `{"error": "<detail>"}` (`catalog.ShapeNPM`, [bastion.go](../../../internal/formats/catalog/bastion.go) [V]), the body
  the push plugin prints (Q-HELM-22); Helm prints a failed index or archive request by its status.
- **Credentials**: Basic with any user name and a token as the password (R-AUTH-001); an anonymous request to a repository the caller may
  not read answers `401` with the challenge, which `helm repo add` reports.

Acceptance criteria:

- Integration (`helmlocal`): each route of the table answers its class; another path `404`; `PUT api/charts` `405` with `Allow: POST`;
  an anonymous `index.yaml` of a private repository `401` with `WWW-Authenticate: Basic`.

### R-HELM-003 · Chart names
Priority: **P1** · Covers: PKG-HELM-010

Status: **Built** (HELM-1: `Check`, `Fold` and `Confused` of [names/names.go](../../../internal/formats/helm/names/names.go); unit
`TestR_HELM_003_*`; HELM-2: an upload's `400` for a name Helm refuses and `409` for a name that differs from a held chart's only by case,
unit `TestR_HELM_010_AVersionIsPublishedOnce`; the delivery rules HELM-5).

- A name is what `helm create` accepts: `^[a-zA-Z0-9._-]+$`, 1 to 250 characters, neither `.` nor `..` ([V-doc] `chartName` and
  `maxChartNameLength` of `chartutil/create.go`). It is a path segment as it stands.
- **The name is the identity as written, case and all**: `helm install repo/Foo` and `repo/foo` are two charts to Helm. A name that
  differs from a chart the repository holds only by case is refused with `409`, naming the chart held (Q-HELM-3): two names one person
  reads as one are a confusion, and a client's cache on a case-insensitive file system holds one of them.
- Patterns, claims and delivery rules match the name as written. A reservation or an owner of one spelling decides who starts the others in
  a local repository ([authorization.md](../authorization.md) R-AUTHZ-018 rule 1).

Acceptance criteria:

- Unit (`helm/names`): the grammar's edges (250 and 251 characters, `.`, `..`, `a/b`, `a b`, `ingress_nginx`); the case confusion found.

### R-HELM-004 · Versions are SemVer as Helm reads them
Priority: **P1** · Covers: PKG-HELM-010

Status: **Built** (HELM-1: `Parse`, `Canonical`, `Compare`, `Order`, `ParseConstraint` and `Select` of
[version/version.go](../../../internal/formats/helm/version/version.go); unit `TestR_HELM_004_*`; HELM-2: `SortKey`, the version row keyed by
the canonical form and the `409` of a second spelling, unit `TestR_HELM_004_TheSortKeyOrdersAsCompare` and
`TestR_HELM_010_AVersionIsPublishedOnce`; HELM-3: the index's order, unit `TestR_HELM_006_R_HELM_007_TheIndexOfALocalRepository`).

- **Read by Helm's library.** A version is what `semver.NewVersion` of [Masterminds/semver](https://github.com/Masterminds/semver) v3
  accepts, as Helm's validation and `helm repo index` read it: SemVer 2, a leading `v`, and a missing minor or patch (`v1.22.0-beta.0`,
  `1.2`). The format imports the library directly (Q-HELM-4), the one version in `go.mod`, v3.5.0, its newest release [V].
- **One version per canonical form**: the library's `String()`, without `v`, with minor and patch filled in, build metadata kept
  (`v1.2` is `1.2.0`; `1.2.3+a` and `1.2.3+b` are two versions). A second upload whose canonical form a version of the chart has answers
  `409` (R-HELM-010). The version is shown, named in the archive's file name and written in the index **as its `Chart.yaml` writes it**.
- **Order**: SemVer precedence, newest first; versions of equal precedence (they differ in build metadata) newest upload first, so that
  `--version 1.2.3` takes the newest build when no version is exactly `1.2.3`.
- A version is at most 128 bytes.

Acceptance criteria:

- Unit (`helm/version`): the canonical form of `v1.2` and `1.2.3-rc.1+build.7`; `1.0.0.0` refused, as Helm's validation refuses it;
  the order of a list with pre-releases and build metadata; 128 and 129 bytes; the version `Select` takes as `IndexFile.Get` does.

### R-HELM-005 · A chart archive and what is read of it
Priority: **P1** · Covers: PKG-HELM-009, PKG-HELM-010

Status: **Built** (HELM-1, HELM-P2: the read of `Chart.yaml` and `requirements.yaml`, `Load`, `Parse` and `CheckFileName` of
[chart/](../../../internal/formats/helm/chart/chart.go), the archive's reader `Read` of
[chartarchive.go](../../../internal/formats/chartarchive/chartarchive.go); unit `TestR_HELM_005_*` of both; HELM-2: the refusal of an
upload and what is kept, the facts of `Chart.yaml` with its dependencies and annotations as JSON in the version's attributes and in
`helm_versions.chart` ([upload.go](../../../internal/formats/helm/upload.go)), unit `TestR_HELM_009_*`; HELM-7: the image list read out of its
annotation, `ImagesOf` of [images.go](../../../internal/formats/chartarchive/images.go) in the same leaf (Q-ARCH-1210), unit
`TestR_HELM_022_TheImageAnnotationIsReadWithinItsBounds`).

- **The archive** is a gzip-compressed tar as `helm package` writes it, every file below one top directory, the chart's name. It is
  read through the reader of chart archives the format `oci` shares (`internal/formats/chartarchive` [V]): at most 10,000 entries, 256
  MiB declared, 100:1 as a whole beyond 64 MiB ([Q-ARCH-219290](../architecture.md#q-arch-219290--an-archive-is-held-to-one-ratio-as-a-whole-whatever-is-done-with-what-it-unpacks-to))
  and 448 KiB read; a link entry is never followed, and one that points out of the archive or an entry below one
  (Q-ARCH-1597) refuses the read, as does an entry with two extension headers of a kind (Q-ARCH-1600). A file the archive holds twice counts once
  where both copies are equal, and refuses the read where they differ (Q-HELM-46). It returns, at the chart's root, `Chart.yaml` (at most 128 KiB) and `requirements.yaml` (at most 64
  KiB, whatever the `apiVersion`, as Helm's loader reads it), each refusing the read above its bound and never cut, and the README and
  `values.yaml` (each cut at 64 KiB and marked, as R-OCI-042's), a UTF-8 byte order mark removed as Helm's archive reader removes it.
  Every entry but a directory is a clean path below the one top directory, without a backslash, else the read is refused: no file
  Helm's loader reads is passed over. An upload that spells one of the two files a second way (`chart.yaml` beside `Chart.yaml`) is
  refused (Q-ARCH-1586); the chart page of an OCI repository shows such a chart.
- **`Chart.yaml`** is read with Helm's field names, Helm's reading of YAML (Q-HELM-26) and Helm's validation (Q-HELM-11): `apiVersion`
  `v1` or `v2`, none is `v1`; `name` by R-HELM-003; `version` by R-HELM-004; `type` empty, `application` or `library`; no null maintainer or
  dependency, an alias of `[a-zA-Z0-9_-]`, and no name or alias twice; text with white space made a space and what does not print removed,
  as Helm's validation leaves it, but annotations as written, with U+FFFD for what the database refuses
  ([Q-ARCH-1596](../architecture.md#q-arch-1596--what-quader-reads-out-of-a-package-is-cleaned-where-it-is-written)).
  A `requirements.yaml` is read over it, as Helm's loader reads it over a chart of any `apiVersion`. A
  chart that Helm's index would skip or Helm's loader refuse is refused with `400` naming the field. The lists stay within R-OCI-042's bounds (64 keywords,
  32 sources, 64 maintainers, 128 dependencies, 128 annotations); a chart beyond them is refused, so that the index never differs from
  the archive.
- **The file name agrees**: an upload that names a file (the form's file name, the path of a `/files/` write) names `<name>-<version>.tgz`
  of its `Chart.yaml`, the version as written; another name answers `400` with the name it should have. An upload without a file name
  takes the archive's.
- **Kept**: the item at `charts/<name>/<archive>` (Q-HELM-2), the properties `helm.name`, `helm.version`, `helm.appVersion`, and in the
  version's attributes the facts the index and the view read (R-HELM-007, R-HELM-021): those of `Chart.yaml` with its annotations, out of which the
  view reads the image list of `artifacthub.io/images` when it describes the version (R-HELM-022, Q-HELM-23), the dependencies (of
  `requirements.yaml` where the chart has one).

Acceptance criteria:

- Unit (`chartarchive`, `helm/chart`): archives of a few hundred bytes built in the test: a v2 chart, a v1 chart with `requirements.yaml`,
  a chart of `type: operator`, two dependencies with one alias, a link out of the archive, a `Chart.yaml` of 128 KiB plus one byte, 129
  dependencies, a name Helm's loader reads otherwise (a second top directory, `web/./requirements.yaml`), a `chart.yaml` beside `Chart.yaml`; a dependency's file twice, equal and not,
  on the walk of the upload and of the page; the file name check. Unit (`helm`): the upload's sentence for two copies that differ, with
  what helps below `charts/` and without it elsewhere.

## The index

### R-HELM-006 · The index of a local repository, computed from its rows
Priority: **P1** · Covers: PKG-HELM-005, PKG-HELM-006, PKG-HELM-007, PKG-HELM-008

Status: **Built** (HELM-1: the model and the streaming writer, `Writer`, `Write`, `Sort` and `ArchiveURL` of
[index/](../../../internal/formats/helm/index/index.go); unit `TestR_HELM_006_*`; HELM-2: the repository's revision
`helm_index_revisions.revision`, raised by every commit, removal and restore ([hooks.go](../../../internal/formats/helm/hooks.go)); HELM-3:
the rendering from the rows of one statement, the rendition and the ETag of its key, `304`, the filter by `PathsDecision` in batches of
whole charts, the headers ([handlers_local.go](../../../internal/formats/helm/handlers_local.go)); unit `TestR_HELM_006_*`, integration
`TestR_HELM_006_R_HELM_007_TheIndexOfALocalRepository`; NAME-INDEX: a caller whose grants name charts reads the index of those, `indexReader`
of [handlers_local.go](../../../internal/formats/helm/handlers_local.go), unit `TestR_HELM_006_ACallerWhoReadsSomeChartsGetsTheIndexOfThose`).

- **Computed, never stored** (Q-HELM-5): `index.yaml` is rendered from the live version rows of the repository at the request, as
  R-ARCH-012 asks of package metadata. After a publish or a delete has returned, the next request on any replica sees it. There is no
  operation that recalculates an index, a whole or a part: nothing goes stale that one would repair.
- **The repository's revision**: every commit, removal and restore that changes the repository's versions raises a revision the format
  keeps per repository in the same transaction (`helm_index_revisions.revision`, which a restore raises as every revision column). The
  rendering is kept in the rendition cache (R-ARCH-012, `RenditionKey` of [host.go](../../../internal/formats/host.go) [V]) under the
  revision, the endpoint, the base URL and the repository's settings for a caller who reads the whole repository; a caller whose read
  depends on the chart gets a rendering of its own on every request (Q-HELM-30, H-3321). A request reads the revision with one indexed
  query, so no replica serves an index older than the last commit. Commits to one repository wait on that
  row in turn (H-3307). A rendering above an eighth of
  `cache.rendition_bytes` is not kept and is rendered again (H-3303).
- **What it holds**: `apiVersion: v1`; `entries` with one list per chart, its versions in the order of R-HELM-004, each entry as R-HELM-007;
  `generated`, the time of the revision, for a caller whose read depends on the chart the upload time of the newest entry it lists
  (Q-HELM-44); `serverInfo.contextPath`, the repository's path on the host the request came to (Q-HELM-8). An
  empty repository answers `entries: {}`, which `helm repo add` takes.
- **Written by a streaming writer** (Q-HELM-7): block YAML of a fixed shape, field names plain, every string value and every chart name
  as a JSON string literal (a YAML double-quoted scalar) with every character YAML does not print escaped, charts sorted by name; an
  annotation key longer than YAML's implicit key (1,024 characters) is an explicit key. No document tree is built: a large index costs its
  bytes, not 16 times them.
- **Filtered by the caller**: an entry whose archive path the caller may not read (R-AUTHZ-005, hidden existence R-AUTHZ-016) is left out.
  A caller whose grants name charts reads the index of those: `index.yaml` names no chart and is classified `NameFiltered`, so such a
  caller's read is decided on the repository, where any of its grants holds, and once without a package, so that the index belongs to no
  chart (R-BAS-081); a caller who reads no chart gets the refusal of the index's path (Q-HELM-43). The decision is prepared before the rows
  are read, the claims of a remote (R-REPO-023) included, so a rendering holds one connection and waits for no second (Q-HELM-20980).
- **Headers**: `Content-Type: application/yaml` (RFC 9512), `Cache-Control: private, max-age=0, must-revalidate`, a strong `ETag` of the
  rendition's key and `Last-Modified` the revision's time; for a caller whose read depends on the chart the key without the revision with
  the body's digest, and the newest listed entry's time (Q-HELM-30, Q-HELM-44); a matching `If-None-Match` answers `304` (clients other
  than Helm send it [I]).

```yaml
apiVersion: v1
entries:
  "ingress-gateway":
    - apiVersion: "v2"
      appVersion: "2.4.1"
      created: "2026-12-12T14:48:06.064718Z"
      description: "The ingress gateway of the payments team"
      digest: "11f88d9b0c4e…"
      kubeVersion: ">=1.29.0-0"
      name: "ingress-gateway"
      type: "application"
      urls:
        - "charts/ingress-gateway/ingress-gateway-1.4.0.tgz"
      version: "1.4.0"
generated: "2026-12-12T14:48:06.064718Z"
serverInfo:
  contextPath: "/api/helm/payments/helm-local"
```

Acceptance criteria:

- Unit (`helm/index`): the writer's output for a fixture of three charts equals its golden file and decodes with `KnownFields` into
  Helm's field set (a copy of `IndexFile` and `ChartVersion` in the test); chart names `true`, `1.0` and `null` stay strings; an entry
  written allocates nothing. 30,000 synthetic versions were measured once, not tested: 30 ms for 11.8 MB (0.47 s under the race detector),
  and Helm 4.3.1's `repo.LoadIndexFile` read all of them [V-live].
- Integration (`helmlocal`): an upload, then `index.yaml` on another replica of the test stack lists it; a delete, then it does not; a
  caller whose grant excludes `charts/secret/` sees no `secret`; `304` for a matching `If-None-Match`; an empty repository's index; a
  caller whose grant names `nginx` alone reads an index of `nginx` with an `ETag` of its own on both replicas, which a new version of
  `secret` does not move.

### R-HELM-007 · An entry: digest, created, deprecated, dependencies, kubeVersion
Priority: **P1** · Covers: PKG-HELM-005, PKG-HELM-008

Status: **Built** (HELM-3: `entryOf` of [handlers_local.go](../../../internal/formats/helm/handlers_local.go) from the stored facts;
`deprecated` is the flag of the stored facts, which the chart's `Chart.yaml` or the platform's deprecation sets, R-HELM-012 and Q-HELM-32).

- An entry holds the fields of the archive's `Chart.yaml` that Helm's index knows (`apiVersion`, `name`, `version` as written,
  `appVersion`, `description`, `type`, `kubeVersion`, `home`, `icon`, `condition`, `tags`, `sources`, `keywords`, `maintainers`,
  `dependencies` with `name`, `version`, `repository`, `condition`, `tags`, `alias`, and `annotations`), and:
  - `urls`: one relative URL, `charts/<name>/<archive>` (Q-HELM-6);
  - `digest`: the SHA-256 of the archive in hex, which Helm compares and keys its cache by;
  - `created`: the time of the upload, RFC 3339 in UTC;
  - `deprecated: true` when the chart's `Chart.yaml` says so or a version is deprecated through the platform (R-HELM-012).
- No field Helm does not know: Helm's strict reading would refuse the whole index.
- `kubeVersion` and `dependencies` are as written; what Quader reads of them is R-HELM-022's.

Acceptance criteria: R-HELM-006's unit and integration cases; the e2e set installs through the index (R-HELM-024).

### R-HELM-008 · An archive and its provenance file
Priority: **P1** · Covers: PKG-HELM-003

Status: **Built** (HELM-2: an archive of a local repository with its headers, `Range` and conditional requests, the kit's content
cases and integration `TestR_HELM_009_TheChartRepositoryAPI`, built ahead of HELM-3 because the kit's checks 21 and 25 judge a read the
format serves; HELM-3: the provenance file, `handleProv`, unit `TestR_HELM_023_R_HELM_008_AProvenanceFile`, integration
`TestR_HELM_023_AProvenanceFileIsStoredServedAndVerified`).

- An archive is served with `Content-Type: application/gzip`, `Content-Length`, a strong `ETag` and `Cache-Control: private,
  max-age=31536000, immutable`; `Range` and conditional requests as every stored file (R-STOR-015).
- A provenance file `charts/<name>/<archive>.prov` is served as stored, `text/plain; charset=utf-8`, with the same caching; a version
  without one answers `404`, which `--verify` reports.

Acceptance criteria:

- Integration (`helmlocal`): an archive and its `.prov` of a few hundred bytes with their headers; a `Range` of the archive; a missing
  `.prov` `404`.

## The local class

### R-HELM-009 · Upload through the chart repository API
Priority: **P1** · Covers: PKG-HELM-004

Status: **Built** (HELM-2: `POST api/charts` with the form and the raw body, the checks and the answers of
[upload.go](../../../internal/formats/helm/upload.go); unit `TestR_HELM_009_*`, integration `TestR_HELM_009_TheChartRepositoryAPI`; the
HELM-3: the field `prov` and `POST api/prov` ([upload_prov.go](../../../internal/formats/helm/upload_prov.go)), unit
`TestR_HELM_023_R_HELM_008_AProvenanceFile`).

Helm has no command that uploads to a chart repository: `helm push` speaks only OCI. CI pipelines upload with the push plugin `helm
cm-push` or with `curl`, both against ChartMuseum's API, which Quader serves for this (Q-HELM-9):

- **`POST <repo>api/charts`** with `multipart/form-data`, the archive in the field `chart` and optionally its provenance file in the field
  `prov`; or the archive as the whole body (`curl --data-binary @<archive>`). A chunked body is read as any other.
- **A form is held to the upload limit as a whole** (R-STOR-004), here and at `api/prov`: `413` before a byte for a longer declared length,
  else where it crosses the limit ([Q-HELM-110](#q-helm-110--an-uploads-form-is-held-to-the-upload-limit-as-a-whole)).
- **`POST <repo>api/prov`** with the field `prov` or the whole body: a provenance file for a version the repository holds, by
  who may publish the chart (R-AUTHZ-018, asked again in the commit).
- **Checks**, before anything is stored: the caller's `deploy` on the chart's archive path (R-AUTHZ-005, the claims of R-REPO-023); the
  archive by R-HELM-005; the version once (R-HELM-010); a provenance file by R-HELM-023.
- **Answers**: `201` with `{"saved": true}`; `409`, `413`, `400` and `403` with `{"error": "<detail>"}`. `?force` changes nothing (R-HELM-010).
- The push plugin finds `api/charts` through `serverInfo.contextPath` of the index (Q-HELM-8): with the repository's own path it posts to
  `<repo>api/charts`.

Acceptance criteria:

- Integration (`helmlocal`): the plugin's request as it sends it (multipart, chunked, Basic) stores the archive; a raw body stores it; an
  archive with its `prov` stores both; `api/prov` for a held version stores it, for an unknown one answers `404`; a caller without
  `deploy` `403` in the error shape.

### R-HELM-010 · A version is published once
Priority: **P1** · Covers: PKG-HELM-009

Status: **Built** (HELM-2: a version once, in the trash and after a delete by its tombstone in `helm_versions`, checked before the
commit and again in `OnCommit` behind the repository's revision row ([hooks.go](../../../internal/formats/helm/hooks.go)); unit and
integration `TestR_HELM_010_AVersionIsPublishedOnce`; HELM-3: a provenance file once, `409 helm_provenance_exists`, unit
`TestR_HELM_023_R_HELM_008_AProvenanceFile`).

- A chart version (its canonical form, R-HELM-004) is published once (Q-HELM-10). A second upload answers `409` `{"error": "<name>
  <version> is published; a published chart version is never replaced"}`, with or without `?force`, for every caller, the holder of
  `overwrite` included: the index's `digest` is in every client's cache key and in every `Chart.lock` that pinned it.
- Each version has one path, `charts/<name>/<archive>`, so the same version at two paths cannot arise (the catalog's "duplicate chart
  paths").
- **After a delete** the version's tombstone keeps its archive's digest: an upload of the same bytes may come back, other bytes answer
  `409` naming the removal, as PyPI's file names do ([pypi.md](pypi.md) R-PYPI-010).
- A provenance file is published once per version; a second answers `409`.

Acceptance criteria:

- Integration (`helmlocal`): a second upload of `1.0.0` with other bytes `409`, with `?force` `409`; `v1.0.0` after `1.0.0` `409`;
  `1.0.0+b` after `1.0.0+a` stored; after a delete the same bytes stored and other bytes `409`.

### R-HELM-011 · Deploy through `/files/` and through the screen
Priority: **P1** · Covers: PKG-HELM-004

Status: **Built** (HELM-2: `RawDeploy` and `ScreenPublish` of [upload.go](../../../internal/formats/helm/upload.go); unit
`TestR_HELM_011_ADeployThroughFilesIsTheUpload`, `TestR_HELM_011_ADeployIsDecidedBeforeItsBodyIsKept`, integration
`TestR_HELM_010_AVersionIsPublishedOnce`; HELM-3: a `PUT` of a `.prov`, unit `TestR_HELM_023_R_HELM_008_AProvenanceFile`; HELM-8: the
answer's `canonicalPath` (Q-HELM-36), the screen's **Upload chart**
([helm-upload-dialog.ts](../../../web/src/app/features/repositories/content/helm-upload-dialog.ts), `HelmApi` of
[helm-api.ts](../../../web/src/app/api/helm-api.ts)), web unit `helm-api.spec.ts`, `helm-upload-dialog.spec.ts` and
`repository-content.spec.ts`, the render `repository-helm-upload`).

- `PUT /files/<p>/<r>/charts/<name>/<archive>` (`RawDeployer`, R-STOR-007) runs the checks of R-HELM-009; a `PUT` of `<archive>.prov`
  beside a held archive runs R-HELM-023's. A `PUT` to any other path answers `400 invalid_chart` with the path the archive belongs at,
  in the sentence and as the problem's member `canonicalPath`.
- **The order** ([Q-HELM-80](#q-helm-80--a-deploy-through-files-is-decided-on-its-path-before-its-body-is-taken)): a path
  that names a chart and a version is decided on them before the body is taken, a provenance file's too; what the archive says is checked
  after it is read. A path that names no chart has its archive read first, since the answer names where it belongs.
- The screen's upload (`ScreenPublisher`, Q-HELM-36): **Upload chart** in the repository's toolbar, for a reader who may deploy, takes an
  archive and optionally its `.prov`. The browser reads the name and version of the archive's `Chart.yaml` and puts the archive at its
  canonical path, then the `.prov` beside it; an archive it cannot read goes to `chart.tgz`, and the server's `canonicalPath` sends it
  once more where it belongs. The dialog links the version it published.
  The archive is stored first. A provenance file that is refused (R-HELM-023) leaves the chart published: the dialog says so, shows the
  reason and takes another `.prov` for it ([Q-HELM-31990](#q-helm-31990--a-chart-whose-provenance-file-is-refused-is-published-and-the-dialog-takes-another)).
  Later one is added with a `PUT` of `<archive>.prov` through `/files/` or a `POST` to `api/prov` (R-HELM-009).

Acceptance criteria:

- Integration (`helmlocal`): a `PUT` at the canonical path stores the version; at the repository's root `400` naming the path.

### R-HELM-012 · Deleting and deprecating a version
Priority: **P1** · Covers: PKG-HELM-005

Status: **Built** (HELM-3: `DELETE api/charts/<name>/<version>` with the `.prov` in one transaction and the cascade of a
permanent removal in `OnItemsRemoved`; unit `TestR_HELM_012_*`, integration `TestR_HELM_006_R_HELM_007_TheIndexOfALocalRepository` and
`TestR_HELM_023_AProvenanceFileIsStoredServedAndVerified`; the restore hook HELM-2's; HELM-7: the deprecation,
[deprecation.go](../../../internal/formats/helm/deprecation.go) and the queries of [helm_view.sql](../../../internal/meta/postgres/queries/helm_view.sql),
unit `TestR_HELM_012_AVersionIsDeprecatedByItsChartOrThroughThePlatform`, integration `TestR_HELM_022_AVersionsFactsReachThePlatform`;
M8-7: the copy and the move, `OnItemsCopied` of [copy.go](../../../internal/formats/helm/copy.go) and the query `HelmCopyVersion` of
[helm.sql](../../../internal/meta/postgres/queries/helm.sql), unit `TestR_HELM_012_ACopyIsDecidedAsAnUploadOfTheSameArchive` and
`TestR_HELM_012_ACopiedProvenanceFileThatReplacedAnotherIsRefused`, the kit's check 31, integration
`TestR_HELM_012_ACopiedChartKeepsItsDigestItsProvenanceAndItsDeprecation`; LO-111: a copy out of a remote fetches the `.prov` first,
`CopyFetches` of [copy.go](../../../internal/formats/helm/copy.go) and storage.md's Q-STOR-808, unit
`TestR_HELM_012_ACopyOutOfARemoteFetchesTheProvenanceFileItLacks`, integration `TestR_HELM_013_ARemoteServesAnUpstreamIndex`, its cases
R-HELM-012; a chart its upstream's index dropped (Q-HELM-15280), unit
`TestR_HELM_012_ACopyOfAChartItsUpstreamDroppedSaysThatItsSignatureIsNotKnown`).

- `DELETE <repo>api/charts/<name>/<version>` (ChartMuseum's) and the platform's delete of the version or its folder remove the archive and
  its `.prov` together (`ItemsEvent.Cascade`); a delete of the `.prov` alone removes only it. The caller needs `delete` (R-AUTHZ-006). The
  index drops the version at the next request (R-HELM-006).
- The trash's restore brings the archive and its `.prov` back with their rows (`ItemsRestorer`).
- **Deprecation** (R-API-085, `Deprecator`, subject a version): sets or clears a version's deprecation, which the index writes as
  `deprecated: true` and every list shows with the mark every format's deprecated version carries. A `Chart.yaml` that says `deprecated:
  true` cannot be cleared: it is in the archive (`422 validation_failed`).
  - The request names the `version`; a message, reasons or an alternate package are refused with `422 validation_failed`: Helm's index
    carries the flag alone, as an OCI chart's `Chart.yaml` does ([api-and-ui.md](../api-and-ui.md) R-API-085).
  - The flag is `deprecated: true` in the facts the index writes (`helm_versions.chart`, Q-HELM-32), set or cleared in one transaction with
    the index's revision and the audit event `package.metadata_changed`; a repeat changes nothing and records nothing.
- **A copy is an upload of the same archive** ([storage.md](../storage.md) R-STOR-019,
  [Q-HELM-38](#q-helm-38--a-copied-version-is-decided-as-an-upload-of-the-same-archive-and-its-row-is-copied)). The copy of a version
  into a local repository brings the archive and its `.prov`; the target raises its revision, so its index lists the version with the
  source's `digest`, facts and platform deprecation, and `created` the copy's time. The `.prov` signs the archive's bytes and file name,
  both kept, so `helm verify` passes in the target. `package.published` names the source as `copiedFrom`.
- **Out of a remote** that holds the archive without its `.prov`, the copy first fetches the `.prov` through the remote as the caller's
  read ([Q-HELM-41](#q-helm-41--a-copy-out-of-a-remote-fetches-the-provenance-file-first-and-refuses-the-version-when-it-cannot-learn-whether-one-exists),
  [storage.md](../storage.md) Q-STOR-808), at the role `api` in the copy's job
  ([Q-ARCH-33160](../architecture.md#q-arch-33160--what-api-would-have-to-ask-an-upstream-for-becomes-its-job)):

  | The upstream answers | The copy |
  |---|---|
  | the `.prov` | stores it in the remote and copies the version with it |
  | 404, and its index lists the version | copies the version unsigned |
  | 404, or no address is recorded, and its index no longer lists the version | copies the version without a `.prov` and says `helm_provenance_unknown` at it: whether the chart was signed is not known ([Q-HELM-15280](#q-helm-15280--the-provenance-file-of-a-held-chart-the-index-dropped-is-asked-for-at-its-recorded-address-and-a-copy-without-it-says-so)) |
  | anything else, or it was not asked (the remote is offline, the circuit is open, the caller may not fill the remote, a limit, a rule, a host `extraHosts` does not name, the checksum policy) | refuses the version `helm_provenance_unavailable`, a listed version and one the index dropped alike, and says why, whose failure it was and whether copying again can help (Q-STOR-21860) |

  A version the index dropped is asked for at the address the index last named for it (R-HELM-013). A `.prov` that comes from there and
  signs other bytes refuses the version as every such file does (Q-HELM-900); the chart stays served by the remote, and its archive can be
  downloaded and uploaded.

  | Target holds | Outcome |
  |---|---|
  | anything, and the source is a remote whose archive an upload would refuse: no chart archive Quader reads, no `Chart.yaml`, another chart's or version's | `upload_would_be_refused` with the file and the reason ([Q-HELM-901](#q-helm-901--a-remotes-fill-reads-the-archive-and-a-copy-takes-only-one-an-upload-would-take)) |
  | anything, and the copy brings a `.prov` that is no signed message of at most 64 KiB, signs another archive or names another SHA-256 | `upload_would_be_refused` with the upload's reason, whatever class the source has ([Q-HELM-900](#q-helm-900--a-copy-holds-the-provenance-file-it-brings-to-the-archive)) |
  | the version, same archive | `unchanged`; a `.prov` it lacked is added, another one refused `helm_provenance_exists` ([Q-HELM-39](#q-helm-39--a-copy-adds-a-missing-provenance-file-to-the-same-version-and-refuses-another)) |
  | the version, other bytes, or its tombstone of other bytes | `helm_version_exists`, also with `overwrite` |
  | a chart whose name differs only by case | `helm_name_confused` (Q-HELM-3) |
  | the chart, owned by another | `package_owned_by_other_owner` (R-AUTHZ-018) |
  | nothing of the name, or only copies of fetched versions | the first own version; auto-claimed for the copy's caller; a version a remote fetched claims nothing (R-REPO-023) |

  A **move** is the copy and the source's permanent removal: the source keeps the version's tombstone, which takes back only the same
  archive (R-HELM-010).
- **Several charts at once.** A copy, a move, a restore or a removal of several charts holds all their package rows before it raises the
  first revision (`PackagesLocker`, [storage.md](../storage.md#q-stor-60750--an-act-of-several-packages-takes-all-their-package-rows-before-its-first-unit) Q-STOR-60750).
  Two moves in opposite directions between the same two repositories are ended by the database and run again (R-ARCH-019). A remote is
  left out: its fill holds a file's row when it asks for the package row.

Acceptance criteria:

- Integration (`helmlocal`): `DELETE api/charts/<name>/<version>` removes both files and the entry; the platform's deprecation shows in
  the index; the restore lists the version again.
- Integration (`helmlocal`): a signed, deprecated version copied into a second local repository is listed there with the source's digest
  and `deprecated: true`, its `.prov` byte for byte; a moved version leaves the source a tombstone that refuses other bytes.
- Integration (`helmlocal`): a copy, a restore and a permanent removal of two charts hold both package rows before the first chart;
  a copy leaves no package of a refused version.
- Integration (`helmremote`): a chart a remote holds without its `.prov` is copied into a local repository with the `.prov`, which the
  upstream is asked for once; a second copy is `unchanged`; an unsigned chart, whose `.prov` the upstream answers 404, is copied alone.
- Integration (`helmremote`): a held chart the index dropped is copied with the `.prov` its upstream still has, asked once; one whose
  `.prov` is gone is copied alone with the note, in the dry run too; offline it is refused.
- Unit (`helm`): the note is said again for the unchanged version, and not for a listed chart, a chart whose `.prov` the copy brings or a
  local source.
- Unit (`helm`): a chart copied out of a remote states its own `Chart.yaml`, not the upstream's entry, in both indexes, and keeps the
  entry's `deprecated: true`; an archive an upload would refuse stays in the remote.

## The remote class

### R-HELM-013 · A remote reads an upstream index and serves its archives from Quader
Priority: **P1** · Covers: PKG-HELM-011, PKG-HELM-012

Status: **Built** (HELM-4: the bounded read of an upstream index, `Read` of [index/read.go](../../../internal/formats/helm/index/read.go)
over the walk of [chart/reader.go](../../../internal/formats/helm/chart/reader.go); the fill, its URL map rows and its rows of the entries
that changed, the expected digests and the version rows of a stored archive ([remote.go](../../../internal/formats/helm/remote.go),
[remote_fill.go](../../../internal/formats/helm/remote_fill.go)); Quader's index of a remote
([handlers_remote.go](../../../internal/formats/helm/handlers_remote.go)); the table `helm_remote_entries` (migration 00251) and the purge
of a restore ([formatdata/helm/remote.go](../../../internal/formatdata/helm/remote.go)); unit `TestR_HELM_013_…` of `helm` and
`helm/index`, the kit's remote checks; integration `helmremote` over the counting stub [test/helmstub](../../../test/helmstub/stub.go)); the
engine's part, the repository's one document naming the archives ([repositories-and-proxy.md](../repositories-and-proxy.md) Q-REPO-570), is
built (HELM-P1).

```mermaid
flowchart LR
    U[upstream index.yaml] -->|at most 128 MiB, chart by chart, charged| P[PrepareFill: Read]
    P -->|entry sums differ from the stored| M[URL map rows: archive, .prov]
    P --> O[OnFill: write changed rows, drop missing, raise revision]
    O --> R[(helm_remote_entries)]
    V[(helm_versions: stored archives)] --> I[Quader's index of the remote]
    R --> I
```

```mermaid
sequenceDiagram
    participant C as helm
    participant Q as Quader (ops/helm-remote)
    participant I as prometheus-community.github.io/helm-charts/
    participant G as github.com (releases)
    C->>Q: GET index.yaml
    Q->>I: GET index.yaml (stale after 600 s, revalidated by ETag)
    I-->>Q: 200, 6.9 MB, archive URLs on github.com
    Note over Q: parse once (128 MiB bound, work memory charged);<br/>one row per entry; URL map rows (R-REPO-043)
    Q-->>C: 200 Quader's index, URLs charts/<name>/<archive>
    C->>Q: GET charts/kube-state-metrics/kube-state-metrics-6.4.1.tgz
    Q->>G: GET /prometheus-community/…/kube-state-metrics-6.4.1.tgz (no credential)
    G-->>Q: 302 to the release asset host, then 200; SHA-256 checked against the entry's digest
    Q-->>C: 200, stored as an item
```

- **The upstream URL is the chart repository URL** (Q-HELM-13): what `helm repo add` would take, normalized with a trailing slash; the
  index is `<url>index.yaml`. There is no separate base URL of the archives: each entry names its own.
- **The index is parsed once, at its fill** (Q-HELM-13, Q-HELM-3810): YAML or JSON as Helm reads it, at most 128 MiB
  (`MaxDocumentBytes`) and 100,000 versions. An index as Helm writes it is parsed chart by chart, about 1 MiB at a time; one in another
  form is parsed whole, up to 32 MiB (H-3304). The work memory (4 times the index's bytes, and 20 times what is parsed at once;
  Q-ARCH-1080's `workmem`) is charged to the replica's memory guard before it is taken. A larger index answers `502`
  `{"error": "The upstream's index is larger than 128 MiB …"}` and stores nothing. The stored
  document stays as it came, for its `ETag` and its next fill; it is never parsed again to answer a request.
- **One row per valid entry**: name, version as written and canonical, digest, created, deprecated, the entry's facts within R-HELM-005's
  bounds, and its archive URL resolved against `<url>`. An entry Helm would skip, a name outside R-HELM-003, a version outside R-HELM-004
  or a URL that is not `http` or `https` is left out and counted. Only the entries that changed since the stored index are written.
- **The archives are named by the index** (Q-HELM-15, HELM-P1): each entry's archive URL, and that URL with `.prov`, are the URL map's
  rows of `charts/<name>/<archive>` and its `.prov`; the format derives no address. An archive asked before the index (a client's
  cached index after the remote was purged) makes the engine fill `index.yaml` first and read the map again; still none answers `404`.
- **Hosts**: a recorded URL on a host that is neither the upstream's nor in `extraHosts` answers `502 foreign_host_denied` when its archive
  is asked (R-REPO-043); the presets carry the hosts they need. Redirects follow R-REPO-039, the credential to no other origin.
- **Digests bind**: the entry's `digest` is the expected SHA-256 of the archive; a mismatch answers `502` and stores nothing. An entry
  without a digest leaves its archive unverified (H-3300).
- **Under `require` a provenance file is bound too** ([Q-HELM-46060](#q-helm-46060--under-require-a-provenance-file-is-held-to-the-digest-the-index-announces-for-its-archive)):
  with `integrity.checksumPolicy: require` a provenance file is stored only when it reads as one and names, for its archive, the file name
  and the SHA-256 of the stored archive, or the one the index announces where the remote holds none; any other is `502 upstream_integrity_mismatch`, and an entry without a digest is `502
  upstream_digest_missing` before a request. With every other policy it is stored as the upstream sent it.
- **A stored archive is read once, at its fill** ([Q-HELM-901](#q-helm-901--a-remotes-fill-reads-the-archive-and-a-copy-takes-only-one-an-upload-would-take)), as an upload reads it, while its first client gets it streamed. The
  version and Quader's index then state the archive's own `Chart.yaml` instead of the upstream's entry, and keep the entry's `deprecated:
  true`; the README and values are kept with the row. An archive an upload would refuse is stored and served as it came: its version has the
  entry's facts, `files[].unread` says why the archive was not read (`too-large`, `invalid`), and it is not copied into a local repository.
- **Quader's index of the remote** is rendered from the rows as R-HELM-006 renders a local one (relative URLs, the streaming writer, a
  rendition per revision of the rows), without `serverInfo`. A version the upstream no longer lists stays in it while its archive is
  stored (R-REPO-029). A stored archive is served as stored, and its entry states the stored archive's digest. A caller whose grants name
  charts reads it as a local index (Q-HELM-43) and brings the upstream's index up to date when it may fill the remote anywhere
  (`formats.Request.WithRepositoryFill`, [H-4183](ansible.md#h-4183--a-caller-with-read-of-some-names-and-deploy-of-others-fills-a-frozen-ansible-or-helm-remotes-repository-wide-documents)); a caller who reads every chart is decided at the index's path.
- **A claim takes effect at the next request** (R-REPO-023, Q-HELM-20981): a chart a global claim covers leaves the index and its validator
  changes, though the claim raises no revision of the remote; it returns when the claim ends.
- **Periods**: the index is fresh for `cache.metadataTtlSeconds` (`600`, Q-HELM-16) and revalidated with its `ETag` after it; an archive
  or `.prov` the index does not name is remembered `1800` s. An archive and a `.prov` never change.
- **A provenance file** is fetched when a client asks for it (`--verify`) and stored beside its archive; Quader fetches none in the
  background. It belongs to the archive's version whichever of the two was fetched first. Of a version the index no longer lists it is
  asked for as well, while the remote holds that version's archive, at the address the index last named
  ([Q-HELM-15280](#q-helm-15280--the-provenance-file-of-a-held-chart-the-index-dropped-is-asked-for-at-its-recorded-address-and-a-copy-without-it-says-so)):
  `helm pull --verify`, also through a virtual repository, and a copy get the signature of a chart the remote kept. It is held to the
  stored archive as any (`require`: at its fill; else at a copy). An archive the remote does not hold is never asked for once its version
  left the index, nor is its `.prov`.
- **What a remote stores** besides: a package and a version row for each archive it stored (the fill's `OnFill`), so that the screens and
  the cleanup rules see a remote's versions as a local's.
- **Who reads what is stored** is Quader's alone: an upstream's account decides only what the remote may fetch; once stored, an archive is
  read by whoever the remote's members, visibility and grants allow ([CLAUDE.md](../../../CLAUDE.md), "A remote's restrictions end where
  the data is stored").

Acceptance criteria:

- Integration (`helmremote`, the counting stub `test/helmstub` serving an index whose archives are relative and absolute on a second host
  name, archives of 300 bytes): the index through the remote twice, one upstream request; an archive once fetched and then served with no
  request; an absolute URL on a host outside `extraHosts` `502`; a wrong digest `502`; an archive asked before the index served after one
  index request and one archive request (HELM-P1); an index of 128 MiB plus one byte `502`; an entry with version `1.0.0.0` left out;
  an unknown archive `404`, then none for 1800 s.
- Unit (`helm/index`, Q-HELM-3810): an index larger than what is parsed at once is read a batch of charts at a time, with the guard asked
  for a batch's tree; read by charts and read whole, any text gives the same entries (a fuzz target).
- Unit (`helm`, `TestR_HELM_013_ARowAnotherFillChangedIsMappedAtTheNextFill`, HELM-5): a row that a concurrent fill wrote without its
  URL map rows is written again by the next fill, which records its address (Q-HELM-34).
- Unit (`helm`, `TestR_HELM_013_TheProvenanceFileOfAHeldArchiveIsAskedAfterTheIndexDroppedIt`): the `.prov` of a held chart the index
  dropped passes the remote's gate; an archive, a chart never held, another spelling and a chart in the trash are `404`; under `require`
  the file is held to the stored archive.

**The mark of a version the chart repository no longer offers** ([R-REPO-079](../repositories-and-proxy.md#r-repo-079--a-version-the-upstream-no-longer-offers-says-so)): a stored `index.yaml` names every chart of the repository with
its versions, so a held version it leaves out is marked, a held chart it does not name has every version marked, and one it names again
loses the mark; an index with an entry the read skipped speaks only for what it names. A 404 marks nothing: a missing index says nothing
of a chart. A person's screen of a chart renews `index.yaml` stored past its period in the background, once per replica and pause for
every chart of the remote ([Q-REPO-627](../repositories-and-proxy.md#q-repo-627--every-remote-format-names-the-pages-its-screens-show-the-upstreams-state-from)); a chart's deprecation is its Chart.yaml's (R-HELM-012), in an archive no renewal changes.

### R-HELM-014 · Remote: presets, the connection test, the probe and the catalogue
Priority: **P1** · Covers: PKG-HELM-011

Status: **Built** (HELM-4, because the class remote needs them to register: the probe, a `HEAD` of `helm.chart.get` that the
remote's index lists, unit `TestR_REPO_065_WhatAProbeOfHelmIs`; the catalogue's `Lookup` and `VersionProbe` over the rows of the stored
index ([catalogue.go](../../../internal/formats/helm/catalogue.go)), the kit's check 22; HELM-5: the presets
([presets.go](../../../internal/formats/helm/presets.go)) and `probePath` ([remote.go](../../../internal/formats/helm/remote.go)), the hint's
reading of an answer ([probe_hint.go](../../../internal/formats/helm/probe_hint.go)) and the search over the rows (`searchIndex` of
catalogue.go, the query `HelmRemoteSearch`), unit `TestR_HELM_014_…`; HELM-INDEX: the upstream's index kept by the catalogue for a remote
that stores none (`source`, `keptIndex` of [catalogue_index.go](../../../internal/formats/helm/catalogue_index.go), Q-CUR-296); HELM-8: the hint's two codes `helm_index_expected` and
`helm_index_unreadable` in the API's list of a stage's reasons with `ProbeHinter`, and the search's hint `helmIndex` in the API's enum with
`Search` switched on (ADR-453), each with the screen's sentence in `connection-test-words.ts` and `upstream-words.ts` (Q-HELM-33); the kit's check 22 over
`Search: "kit"`, `TestEveryFormatsProbeHintCodeIsInTheAPIEnum`, `TestR_CUR_007_TheSearchHintsOfTheAPIAreTheCatalogues`, the render
`new-helm-remote` with the hint; HELM-PRESET: Prometheus Community the one preset, Q-HELM-17).

- **The preset** (R-REPO-062, Q-HELM-17): Prometheus Community alone, a switched-off repository of the project `upstream` from the
  release that brings the format (R-REPO-066). Any other chart repository is typed:

| `id` | Display name | `url` | `extraHosts` | Default |
|---|---|---|---|---|
| `prometheus-community` | Prometheus Community | `https://prometheus-community.github.io/helm-charts/` | `github.com`, no credential | yes |

- **The connection test** asks `<url>index.yaml` (`probePath`) and reads at most 64 KiB of it (`maxProbeBody`,
  [probe.go](../../../internal/proxy/upstream/probe.go) [V]). The format's hint (`ProbeHinter`, Q-HELM-18): for a `404`, or an answer of
  `text/html` (`helm_index_expected`), "`<address>` is no index.yaml. A chart repository's URL is the folder of its index.yaml, as helm repo
  add takes it."; for an answer whose first bytes are neither YAML with `apiVersion` or an index's first key nor JSON
  (`helm_index_unreadable`), "`<address>` answered, but not with a chart repository's index." A refusal and a `5xx` give none. Charts at an `oci://`
  address are an OCI remote's: the URL's scheme is refused by R-REPO-024, and the creation flow says where they belong (Q-UI-2031).
- **The probe** (R-REPO-065): `HEAD` of `helm.chart.get`, "a HEAD of a chart archive". The index is no probe: a `HEAD` of it would start a
  fill of up to 128 MiB.
- **The catalogue** (R-CUR-007, Q-HELM-19): `Lookup` by exact name and `Search` over the names, descriptions and keywords of the
  remote's index, no other upstream request; `NoLevels` "a chart name has no levels". `VersionProbe` names a version's archive. A remote
  that stores its index is read from the rows of its fill; one that stores none from the upstream's index, which the catalogue reads once
  and keeps parsed per replica, revalidated after its period and never stored
  ([Q-CUR-296](../remote-curation.md#q-cur-296--a-helm-remote-that-stores-no-index-reads-the-upstreams-index-once-and-keeps-it-parsed)),
  so a first try of a remote finds its charts. A name in capitals finds the chart of the lower-case name
  ([Q-CUR-295](../remote-curation.md#q-cur-295--a-name-typed-in-another-case-finds-the-package-of-the-case-the-ecosystem-uses)); the
  lookup reads `helm install`, `helm pull` and Artifact Hub's page (R-CUR-029).

Acceptance criteria:

- Unit (`helm`, `TestR_HELM_014_TheHintNamesTheIndex`): a GitHub Pages `404` and an HTML page give the first hint; a PNG the second; an
  index gives none. `TestR_HELM_014_ThePresetsAreTheWellKnownChartRepositories`: the four rows above.
  `TestR_HELM_014_TheSearchFindsChartsByTheWordsOfTheIndex`: a word of a name, a description and a keyword, each chart once with its
  newest version, a cursor, an empty query; an index of about 900 bytes.
- Integration (`helmremote`): the search's statement over the rows of a filled index: a word in another case, two words of one version, a
  search of names alone, a `%` taken as itself.
- Kit: checks 19 and 22 run over the probe and the catalogue.

### R-HELM-015 · Remote: delivery rules, the shadowing check and the account
Priority: **P1** · Covers: PKG-HELM-011

Status: **Built** (HELM-4, because the kit's check 23 holds every remote to them: the delivery rules on Quader's index of a remote
and on its archives, the kit's checks 23 and 24 over `index.yaml` as a listing of the whole repository; HELM-5: the shadowing check, `ServesName` of [names_server.go](../../../internal/formats/helm/names_server.go) over the query `HelmRemoteServesName`,
and the job `helm-remote-index` that fills a remote holding no index ([formatdata/helm/remote_names.go](../../../internal/formatdata/helm/remote_names.go));
the account, which the engine sends; Quader's cache view of a remote, `<key>~cache/index.yaml`, lists only what the remote stores).

- **Delivery rules** (R-CUR-001) act on the name and the canonical version: a chart a rule does not deliver is left out of the index and
  its archives answer `404`; a version it holds back is left out with its archive.
- **The shadowing check** (R-REPO-048, Q-HELM-20) has no package document to read: the format answers it as a `NameServer` from the rows of
  the remote's stored index (Debian's way, Q-REPO-270). A remote whose index was never parsed answers `known: false`, and the format
  enqueues its fill: the job `helm-remote-index` (queue `index`, one per repository) fetches the index through the remote's background
  path, and the check waits for it, at most 10 s (R-REPO-048), so a first push is decided; a fill not ended by then answers
  `503 shadow_check_unavailable`. A stored index past its period is renewed first (R-REPO-048). An offline remote without an index serves no
  chart and queues no fill
  ([Q-ARCH-1470](../architecture.md#q-arch-1470--a-name-servers-question-says-whether-the-remote-is-offline)).
- **The cache view** (`<key>~cache/index.yaml`, R-REPO-032) is rendered from the versions the remote stores alone, never from the
  entries of the upstream's index.
- **An account** (`authMode: basic`) is sent to the upstream's origin only; `github.com` never receives it. A private repository whose
  archives live on another host that needs the credential lists that host in `extraHosts` with the credential (R-REPO-024).

Acceptance criteria:

- Kit: check 23 holds the delivery rules on `index.yaml` and an archive (a rule that holds a version back leaves it out of both).
- Unit (`helm`, `TestR_HELM_015_TheShadowingCheckReadsTheIndexRows`): served, known, unknown with the fill queued, and offline not served.
- Integration (`helmremote`): a publish to a local whose virtual's remote holds no index waits for the fill it queues and answers
  `403 shadows_remote_package`; a name the remote does not list is taken; the index host saw the
  account and the CDN host no `Authorization`; the cache view lists the three stored versions of five entries.

### R-HELM-016 · Remote: a mirror of named charts or of the whole index
Priority: **P1** · Covers: PKG-HELM-011

Status: **Built** (HELM-5: [mirror.go](../../../internal/formats/helm/mirror.go) over the queries `HelmRemoteChartNames` and the
chart's rows; unit `TestR_HELM_016_AMirrorListsTheIndexAndPlansEachVersion`; integration `helmremote`).

```mermaid
flowchart LR
    P[a pass] -->|each page of names| D[index.yaml: stored, revalidated once]
    D --> F[the fill writes the rows]
    F -->|listing| L[the rows' chart names the scope admits]
    P -->|names| N[the include patterns without a wildcard]
    L --> Plan[a chart's plan: its rows, newest first]
    N --> Plan
    Plan --> A[charts/name/archive.tgz, fetched as a client's]
```

- The format lists by two methods (R-REPO-051, `MirrorLister`): `names`, the charts the include patterns name literally, and `listing`,
  every chart of the upstream's index, read once per pass. No `feed`: a chart repository has no change log.
- A pass's plan of a chart is its index entries within the version bounds (R-REPO-052); a mirror of a preset's URL needs include patterns
  with a literal part or `maxBytes` (Q-REPO-323).

Acceptance criteria:

- Unit (`helm`, `TestR_HELM_016_AMirrorListsTheIndexAndPlansEachVersion`): a listing in pages with a cursor, the names method, a plan
  newest first, the index read once per page.
- Integration (`helmremote`): a pass with `include: ["tiny"]` stores the stub's two archives of `tiny` and no other chart's.

## The virtual class

### R-HELM-017 · Virtual: the merged index
Priority: **P1** · Covers: PKG-HELM-014

Status: **Built** (HELM-6: the class and `Merge` of [virtual.go](../../../internal/formats/helm/virtual.go), the index, the rendition and
the files of [handlers_virtual.go](../../../internal/formats/helm/handlers_virtual.go); unit
`TestR_HELM_017_TheVirtualIndexTakesEachVersionFromTheFirstMember`, `TestR_REPO_065_WhatAProbeOfHelmIsThroughAVirtualRepository`, the kit's
check 5; integration `TestR_HELM_017_AVirtualRepositoryMergesItsMembersAndTakesUploads`; NAME-INDEX: a caller whose grants name charts,
unit `TestR_HELM_017_AReaderOfSomeChartsGetsTheVirtualIndexOfThose`).

```mermaid
flowchart LR
  C["helm repo update"] -->|index.yaml| V["virtual"]
  V -->|"live rows"| L["local member"]
  V -->|"entry rows, filled when stale<br/>(stored rows without the fill right)"| R["remote member"]
  L & R --> M["claims, delivery rules, then per version<br/>the first member (tier, position)"]
  M -->|"paths the caller reads"| I["index.yaml, relative URLs,<br/>contextPath of the virtual"]
  A["GET charts/&lt;name&gt;/&lt;archive&gt;[.prov]"] -->|"the first member that lists the version"| L & R
```

- **The merge** (R-REPO-019): the virtual's index is the union of its members' charts; a version (canonical form) is taken from the
  first member that has it in the resolution order (tier, position) (Q-HELM-21), with that member's facts and digest. The merge reads the
  members' rows, never a stored index's bytes: the format merges in its handler, and the strategy it declares to the platform is
  `FirstMatch` (Q-HELM-35).
- **Claims decide first**: a chart a local member holds is claimed (R-REPO-023), so no remote member is consulted for it and a public chart
  of the same name cannot add a higher version (dependency confusion). A chart no claim covers is merged over every member (H-3302),
  one beside a claimed prefix included ([Q-CUR-2660](../remote-curation.md#q-cur-2660--an-exact-name-is-kept-from-a-member-only-where-it-is-protected-itself)).
- A member that cannot answer (an upstream failing, the circuit open) is left out with what it stored and the merge goes on (R-REPO-020,
  Q-REPO-494); such an index carries `Cache-Status: quader; detail=partial` and is never kept.
- A caller who may not fill a remote member's cache sees only that member's stored versions (R-AUTHZ-008); an entry whose path the caller
  may not read in its member is left out (R-AUTHZ-009). The plan decides each member's read and fill of the index anywhere in the member
  (`NameFiltered`, Q-HELM-43), and a member's index is fetched so, so a caller whose grants name charts takes each member it reads some
  charts of and is shown those; an archive stays decided on its chart.
- **Kept** as a local index is (Q-HELM-30): for a caller who reads every member whole, under the members, their revisions, settings and
  delivery rules, with the claims the rendering decided, which a hit checks again (Q-HELM-35); a `304` costs a query per member. Any other
  caller renders on every request (H-3321); a caller who does not read every member whole is dated and validated by what it is shown, its
  key without the members' revisions (Q-HELM-44).
- Every URL is the virtual's own and relative (Q-HELM-6); an archive and its `.prov` are served from the first member that lists the
  version, the one whose entry the index took, with `Quader-Resolved-From`.
- `serverInfo.contextPath` names the virtual repository's path (R-HELM-018).

Acceptance criteria:

- Integration (`helmvirtual`, a local and a remote on the stub): `tiny` in both merges to the local's versions first and the remote's
  others; a chart `acme-app` published to the local hides the stub's `acme-app 99.0.0`; a caller who may not fill the remote sees its
  stored versions only; a caller whose grants on the members name `tiny` alone reads an index of `tiny` with an `ETag` of its own, and the
  whole reader's index after it is unchanged.

### R-HELM-018 · Virtual: uploads go to the deploy target
Priority: **P1** · Covers: PKG-HELM-014

Status: **Built** (HELM-6: the dispatcher's redirect of the class local's routes (R-REPO-021) and the refusal of `DELETE` in
[handlers_local.go](../../../internal/formats/helm/handlers_local.go); unit `TestR_HELM_018_ARemovalThroughAVirtualRepositoryIsRefused`;
integration `TestR_HELM_017_AVirtualRepositoryMergesItsMembersAndTakesUploads`).

- `POST <virtual>api/charts` and `api/prov` go to the virtual's deploy target as an upload to that local repository, with the target's
  checks; without a target they answer `405` (R-REPO-021). The push plugin finds the virtual's `api/charts` through its index's
  `contextPath`, so one URL serves `helm repo add` and `helm cm-push`.
- `DELETE` is not taken through a virtual repository (`405`): its route is of the classes local and virtual, so the dispatcher does not
  send it to the deploy target, and the handler refuses it.
- A first upload of a `deploy` holder over a remote member whose index nobody has read waits for the index's fill (R-HELM-015), so
  `helm cm-push` is answered on its first try.

Acceptance criteria:

- Integration (`helmvirtual`): an upload to the virtual lands in its target and is in the merged index; without a target `405`; a
  `deploy` holder's first push, before anything read the remote's index, is `201` and the stub's index was asked once.

## Clients and screens

### R-HELM-019 · Helm, the push plugin and the tools that read an index
Priority: **P1** · Covers: PKG-HELM-002, PKG-HELM-023

Status: **Built** (HELM-9): the three cases of `TestR_HELM_019_R_HELM_024_HelmAndThePushPlugin` in [helm_test.go](../../../test/e2e/helm_test.go),
Helm 4.3.3 of the runner (`HELM_VERSION`) with the push plugin 0.11.1 (`HELM_PUSH_VERSION` of [versions.env](../../../tools/versions.env),
`make helm-push`), the stub in the cluster from [deploy/dev/helmstub.yaml](../../../deploy/dev/helmstub.yaml), the leg `e2e (helm)` and
the nightly's `format-helm` ([e2e.md](../../developer/e2e.md#the-helm-tests)). [V-e2e]: seen in runs of the set `helm` with those releases
on 2026-12-12.

| Client | Reads | Writes | Its own difference |
|---|---|---|---|
| `helm` 4 (tested) and 3 | `index.yaml`, archives, `.prov` with `--verify` | — | no conditional request; credentials to the repository's host only; the digest checked on install; `helm dependency update` finds the credentials of a dependency's `repository` URL among the repositories `helm repo add` stored [V-e2e]; a refused or unavailable archive ends `helm pull` and `helm template` with `Error: failed to fetch <archive URL> : 403 Forbidden` (or `503 Service Unavailable`), the status line without Quader's text [V-e2e] |
| `helm cm-push` (the plugin `helm-push` 0.11.1) | the client's cached index for `contextPath` | `POST api/charts`, multipart, chunked, the field `chart` alone [V-e2e] | the upload path from `serverInfo.contextPath` [V-e2e]; it loads the chart and packages it anew before the upload, so the archive it posts is not the file it was given and a `.prov` of that file does not fit it [V-e2e]; it takes the credentials `helm repo add` stored but not its CA file, so a private CA needs `--ca-file` once more [V-e2e] |
| `curl` | — | `POST api/charts` with `-F chart=@<archive> -F prov=@<archive>.prov`, the credential on standard input (`--config -`) | the one way up for a signed chart: the archive and its `.prov` as `helm package --sign` wrote them [V-e2e] |

- Helm 2 is not supported: it ended in 2020 and reads no relative URL. Helm 3 reads the index by the same strict loader [I]; the e2e set runs
  Helm 4, the version `tools/versions.env` pins (`HELM_VERSION`) [V].
- Tools that read an index (Flux's source controller, Argo CD, Renovate) read Helm's form [I]; Quader writes nothing beyond it.
- Quader ships no wrapper around Helm. The digest a deployment records is in the index and in `Chart.lock`; build metadata belongs to the
  build-metadata capability, which has no spec page yet (as [npm.md](npm.md) R-NPM-039).

Acceptance criteria: R-HELM-024's e2e set.

### R-HELM-020 · Setup snippets and guide
Priority: **P1** · Covers: PKG-HELM-024

Status: **Built** (HELM-8: [setup.go](../../../internal/formats/helm/setup.go), the guide [guide.go](../../../internal/formats/helm/guide.go)
with [guide/](../../../internal/formats/helm/guide/), the clients and captions of
[clients.ts](../../../web/src/app/features/setup/clients.ts); unit `TestR_HELM_020_…` of setup_test.go, the kit's check 8 over the snippets and the guide, the
renders `setup-helm-*` and the manual's shot `setup-helm`).

The client setup (R-API-030) gives each client its snippets, the token never on a command line (Q-HELM-24):

| Client | Configure | Install | Publish |
|---|---|---|---|
| `helm` | `printf '%s' "$QUADER_TOKEN" \| helm repo add quader <repo> --username quader --password-stdin` | `helm repo update quader`, then `helm install my-release quader/<name> --version <version>` | `helm package ./mychart`, and the upload with `curl --config - --data-binary @mychart-0.1.0.tgz <repo>api/charts` with `user = "quader:$QUADER_TOKEN"` on standard input, as the generic format's snippet ([generic.md](generic.md) Q-GENERIC-9) |
| `helm-push` | `helm plugin install https://github.com/chartmuseum/helm-push --version v0.11.1 --verify=false`, the version the tests run (`PushPluginVersion`); `--verify=false` because Helm 4.3.3 verifies a plugin's signature by default and the plugin's repository carries none [V-live]; the guide says to drop the flag on Helm 3, which predates it (not verified against a Helm 3 binary); then the same `helm repo add` | `helm repo update quader`, then `helm install` as `helm`'s | `helm cm-push mychart-0.1.0.tgz quader`, which takes the credentials `helm repo add` stored but not its CA file, so the guide says to give `--ca-file` again; the plugin sends the field `chart` alone, so the guide uploads a signed chart with curl's `-F chart=@… -F prov=@…` [V-live, HELM-9] |

- A repository open to anonymous readers gets `helm repo add quader <repo>` without credentials.
- `curl` is a publish snippet of the client `helm`, not a client of its own: a person who packages with Helm uploads with it, and the
  setup's tabs stay the two tools a person installs. Each client has an install snippet, as the kit's check 8 asks of every client.
- A remote's and a virtual's configure and install snippets are the same with their own `<repo>`; a remote has no publish snippet.
- The guide (R-UI-049) explains the plain path once: one URL to add, `helm package` and an upload to publish, and that `helm push` is for
  OCI repositories.

Acceptance criteria:

- Unit (`helm`, `TestR_HELM_020_…`): every snippet for the three classes; no snippet holds the token on a command line.
- Web unit and the renders `setup-helm-*` (R-HELM-021).

### R-HELM-021 · The screens of a Helm repository
Priority: **P1** · Covers: PKG-HELM-016

Status: **Built** (HELM-7: the version's data the page reads, [view.go](../../../internal/formats/helm/view.go), unit
`TestR_HELM_021_AVersionIsDescribedInTheShapeOfAnOCIChart`; HELM-8: the creation flows and the line to OCI of
[repository-create.html](../../../web/src/app/features/repositories/repository-create.html), the presets' proper names of
[upstream-project.ts](../../../web/src/app/core/upstream-project.ts), `chartOf` reading the top-level `chart` and the blocks **Images** and
**Provenance** of [image-facts.ts](../../../web/src/app/views/packages/image-facts.ts) and
[package-version-view.html](../../../web/src/app/views/packages/package-version-view.html), the dependencies (Q-UI-2061), the
deprecation without a message (Q-UI-2060), the sentence that a chart is not scanned for vulnerabilities; web unit
`repository-create.spec.ts`, `chart-facts.spec.ts`, `deprecation-dialog.spec.ts`; the renders `new-helm-*`, `package-version-helm*`,
`package-helm-versions`, `repository-helm-upload`; HELM-10: the Helm project's icon as the format's mark, Q-UI-225, and the label
**Archive size**, web unit `format-icon.spec.ts`, `package-version.spec.ts`).

By the owner's "simple by default" ([R-UI-067](../api-and-ui.md#r-ui-067--three-kinds-of-user-the-plain-user-the-power-user-and-the-administrator)):

- **New Helm repository** offers local, remote and virtual, with one line under the title: "For charts at an oci:// address, create an OCI
  repository" and its link (Q-UI-2031). Local: the key. Remote: the key, **Upstream URL** with the default preset's URL in the field and
  **Prometheus Community** as a one-click choice, **Authentication** at None and **Test connection** beside the URL, the hint of
  R-HELM-014 under it. Virtual: the key, **Members** and **Deployment target**. Periods, mirror, delivery and notes stay in the details.
- **The version's page** shows the blocks an OCI chart's page shows (R-OCI-042, Q-UI-2030): **Chart** (app version, description, type,
  Kubernetes version, home, sources, keywords), **Maintainers**, the dependencies (name, range, repository, condition, alias), the README
  first where there is one, **Values**; and **Images**, the images the chart's annotation names, each a link to the version
  held here with its grade, or its text where none is (R-HELM-022), **Provenance**
  (the signature's state, R-HELM-023), **Download** of the archive. The block of the archive's facts names its size **Archive size**: the
  version's size in the facts line counts the archive with its `.prov`. The digest stands in the version's details with a copy action, never
  as a column or a title (R-UI-283). A deprecated version carries the mark and the banner; **Deprecate version** sets the flag alone,
  without a message field (Q-UI-2060). A dependency is a link to its package only when it comes from a chart repository (Q-UI-2061).
  **Provenance** says whether a `.prov` is stored beside the archive and carries the signature's badge, which links to the version's
  signatures.
- The content of a Helm repository says that its charts are not scanned for vulnerabilities (R-HELM-022: Quader scans an archive for
  malware and reads no manifest it would create).
- **The version's data** (Q-HELM-31): `metadata` holds `kind: "helm-chart"`, `chart` (the facts of `Chart.yaml` in the field names of an
  OCI chart's `chart`, R-OCI-042, the annotations a list of `name` and `value`), `digest` (`sha256:<hex>` of the archive), `size` (its bytes), `homepage`,
  `repositoryUrl` (the first source), `images` (`list` of `name` and `image`, `omitted`, `invalid`) and `chartFiles` (`hasValues`, `values`,
  `valuesCut`, `readmeCut`), the last with the README for a details read only, read from the row: an upload's one walk of
  the archive reads them beside `Chart.yaml` and keeps them with the version (`helm_versions.chart_files`), a remote's fill reads them the
  same way ([Q-HELM-901](#q-helm-901--a-remotes-fill-reads-the-archive-and-a-copy-takes-only-one-an-upload-would-take)), and a copy carries them; a view never opens the archive
  ([Q-HELM-42](#q-helm-42--a-versions-readme-and-values-are-read-once-and-kept-with-its-row)).
  The licence is the annotation `artifacthub.io/license`.
- Package lists, the search and the suggestions find charts by name, description and keywords (R-API-062).
- Every view reads again by itself (R-UI-213), every load shows the spinner (R-UI-217), and the page has one scrollbar (R-UI-215).

Acceptance criteria:

- Renders `helm-*` (both schemes, 390, 1,024 and 1,440 px): a version with README, values, three dependencies and two images; a deprecated
  version; the three creation flows; the connection test's hint.
- Web unit: a signed version's block says **Archive size** with the archive's bytes while the facts line counts it with its `.prov`; the
  format's mark is the Helm project's icon, its white variant on the dark scheme.

## Scanning, signatures and the Bastion

### R-HELM-022 · Advisories, the Kubernetes runtime, dependencies, images, cleanup and malware
Priority: **P1** · Covers: PKG-HELM-025

Status: **Built** (HELM-3: the malware row of R-MAL-016; HELM-7: the extractors of [facts.go](../../../internal/formatdata/helm/facts.go),
the rows written at the upload ([hooks.go](../../../internal/formats/helm/hooks.go)), the runtime's rows of `runtimes_test.go` and
`runtimes.go`, the sources of the task `describe` ([wire_remote_describe.go](../../../internal/app/wire_remote_describe.go)),
`DependencyRanges`, `VersionLiner` and the images).

```mermaid
flowchart LR
  U[upload] --> H[hooks: InsertVersion]
  RF[remote's fill of an archive] --> H
  H --> F[PutVersionFacts]
  F --> R[package_runtimes: kubernetes kubeVersion]
  F --> D[package_dependencies: name, range]
  V[version's page] --> C[Chart.yaml facts: chart, images]
  V --> A[the row's chart_files: README, values]
```

- **Advisories**: none. OSV names no ecosystem of Helm charts [I], and a chart's vulnerabilities are its images'. A version's grade is N/A,
  with the runtime beside it, as an OCI chart's (R-OCI-042).
- **The runtime** (R-VULN-056): a version declares Kubernetes by its `kubeVersion`, read by the format's extractor
  (`internal/formatdata/helm`) into `package_runtimes` and judged by the product `kubernetes` of `internal/vuln/runtimeeol`, which reads
  Helm's constraint forms already ([runtimeeol.go](../../../internal/vuln/runtimeeol/runtimeeol.go) [V], Q-VULN-340). The format's row
  of `TestR_VULN_038_EveryFormatDeclaresTheRuntimeItsVersionsNeed` ([runtimes_test.go](../../../internal/formats/all/runtimes_test.go) [V])
  is `"helm": {runtimeeol.ProductKubernetes}`, and `declarations` of
  [runtimes.go](../../../internal/packages/runtimes/runtimes.go) [V] gains it.
- **Dependencies** (R-API-086): the `dependencies` of `Chart.yaml` (of `requirements.yaml` where the chart has one) by name with their range;
  `DependencyRanges` answers by Helm's constraint check (Masterminds) for one candidate, `RangeUnknown` for a range the library does not
  read. A dependency's `repository` is shown as written; one at `oci://` or `file://` links to nothing and is no row: it names no chart of
  a chart repository, so "Used by" of a Helm chart of its name would be wrong ([oci.md](oci.md#h-5166--a-charts-dependency-on-a-chart-of-the-other-kind-of-repository-is-not-under-used-by)
  H-5166). The rows are written in the transaction that creates the
  version, by the upload's hook and by a remote's fill (R-HELM-013), and by the task `describe` for a
  version without them.
- **Images** (Q-HELM-23): the annotation `artifacthub.io/images` (a YAML list of `name` and `image`, at most 64 entries of 512 bytes),
  listed on the version's page. It is read out of the stored annotations when the version is described: entries beyond 64, without
  `image`, above 512 bytes or no mapping are counted in `omitted`, a text that is no YAML list sets `invalid`. Quader renders no template, so images a chart names only in its templates or its values are not
  found, and a chart without the annotation shows none.
- **The images held here** (Q-HELM-11660, [ADR-938](../../decisions.md#adr-938--a-format-reads-the-texts-other-formats-documents-name-its-artifacts-by)):
  `GET /api/v1/packages/{packageId}/versions/{version}/images` answers the images of the page, each with the version that holds it, its
  repository, its malware state and its vulnerability grade in that repository (R-VULN-038). A reference is read as a container client
  reads it ([oci.md](oci.md) R-OCI-060) and looked for where it points, never by its name alone:
  - at an address of this installation (`server.base_url`, the additional ones, an endpoint's) in the repository it names; a virtual
    repository, when the caller may read it, stands for its members in their order;
  - at any other address in the remote repositories whose upstream is that registry, those of the projects that hold the chart first, then
    by name. An image pushed or copied into a local repository under another address is not found through its former one.

  A reference with a digest is the version that has the digest now, whatever its tag names; a digest no tag names any more is not found. The
  caller's read scope decides before a row is read: an image in a repository the caller may not read is answered like one that is not held.
  No upstream is asked. The version's own grade stays N/A: a chart's findings are its images', and each image shows its own.
- **Cleanup rules** read the order of R-HELM-004; `VersionLiner` gives major, minor and patch, and the one line `""` of a format whose
  versions form one line (`v1.2` is 1, 2, 0; a pre-release is in its release's numbers). No version is protected by the format.
- **Malware**: every archive and `.prov` is scanned and gated as every stored file (R-MAL-013); ClamAV reads tar.gz. When the gate holds
  an archive back the answer is `403` in the error shape (R-MAL-016's row, HELM-3).

Acceptance criteria:

- Unit (`formatdata/helm`): the extractor reads `kubeVersion` (`>=1.29.0-0`, `^1.30`, none, a malformed one declares nothing) and the
  dependencies of v1 and v2 charts (`TestR_HELM_022_TheExtractorReads*`). Unit (`helm`): the ranges and lines of the kit (check 11 of
  `TestR_HELM_001_Conformance`). Unit (`chartarchive`): the image annotation's bounds (`TestR_HELM_022_TheImageAnnotationIsReadWithinItsBounds`).
- Unit (`oci`): how a reference is read and in which remote it is found (`TestR_OCI_060_AReference*`). Unit (`packages/view`): where a
  reference is looked for (`TestR_HELM_022_AReferenceIsLookedForAtItsRegistryAlone`). Integration (`ociremote`,
  `TestR_HELM_022_AChartsImagesLeadToTheVersionsHeldHere`): the read over a local, a virtual and two remote repositories, a digest whose tag
  moved, and an image the caller may not read; one chart and four images of a few hundred bytes, about 4 s. Web unit
  (`chart-images.spec.ts`): the list, the table, the digest as a detail.
- Integration (`helmlocal`, `TestR_HELM_022_AVersionsFactsReachThePlatform`): the store's SQL the twin stands in for, the runtime's and the
  dependencies' rows, the version's page, the search and the deprecation; two archives of 900 and 300 bytes, about 3 s.

### R-HELM-023 · Provenance, receipt attestations and the Bastion
Priority: **P1** · Covers: quader-only

Status: **Built** (HELM-3: `ParseProvenance` of [provenance.go](../../../internal/formats/chartarchive/provenance.go) in the leaf the format
`oci` shares (Q-ARCH-1210),
[signatures.go](../../../internal/formats/helm/signatures.go), [bastion.go](../../../internal/formats/helm/bastion.go); unit
`TestR_HELM_023_*`, the kit, integration `TestR_HELM_023_AProvenanceFileIsStoredServedAndVerified` with the fixture of
[testdata/](../../../test/integration/helmlocal/testdata/gen.go): an archive of 211 bytes and its `.prov` of 556 bytes). A provenance file
taken alone (`api/prov`, `PUT …/<archive>.prov`) is joined to its version in `OnCommit`, under the chart's
ownership; it goes with its archive whatever the removal's reason, into the trash with a trash, and comes back with its restore ([Q-STOR-744](../storage.md#q-stor-744--a-cascade-follows-the-reason-of-its-removal)).

- **A provenance file** is an OpenPGP cleartext-signed message: the chart's `Chart.yaml`, then `files:` with `<archive>: sha256:<hex>`
  ([V-live] a file `helm package --sign` wrote with an Ed25519 key, which `helm verify` accepted). On upload Quader reads the text within
  64 KiB; the archive's line must name the stored archive's SHA-256, else `400` (Q-HELM-12). With every policy but `require` a remote
  stores the file as its upstream sent it, unread; a copy that brings it holds it to the same check
  ([Q-HELM-900](#q-helm-900--a-copy-holds-the-provenance-file-it-brings-to-the-archive)).
- **Signatures** (R-SIG-022): the declaration names one kind, `openpgp`, role `publisher`, source `sibling`: the subject is the archive
  whose SHA-256 the signed text names, the signed content the cleartext (`SignatureLocatorCleartext`,
  [signatures.go](../../../internal/formats/signatures.go) [V]), the platform's OpenPGP verifier checks it against the keys the
  repository trusts and the version shows the state. R-SIG-002's row is made with this page. `Attests` "every chart archive": Quader's
  receipt attestation of each (R-SIG-044's row), never of a `.prov`.
- **The Bastion** (bastion.md) serves a Helm repository by its rules alone: `index.yaml` is Computed with an `ETag` and `304`; archives
  and `.prov` are Downloads, immutable, with `Content-Length` and a strong `ETag`; an upload or a delete is refused `403 read_only` in the
  error shape without its body being read.

Acceptance criteria:

- Kit: checks 12, 18, 19, 21 and 25 over the format's facts and declaration. Integration (`helmlocal`): a `.prov` of the committed
  fixture (556 bytes, for an archive of 211 bytes) is stored and verified with the fixture's public key; one naming another digest `400`.

## Tests

### R-HELM-024 · Test suites and their cost
Priority: **P1** · Covers: quader-only

Status: **Built** (HELM-1 to HELM-9): the unit and kit tiers and the three integration areas of [helm.md](../../developer/helm.md#tests),
the counting stub [test/helmstub](../../../test/helmstub) in process and, as its own process with a control API, in the cluster
([deploy/dev/helmstub.yaml](../../../deploy/dev/helmstub.yaml)); the e2e set `helm` of R-HELM-019 with the leg `e2e (helm)` and the
nightly's `format-helm` ([e2e.md](../../developer/e2e.md#the-helm-tests)). The snippets' unit cases come with R-HELM-020 (HELM-8).

By the owner's rule "Tests stay runnable" ([CLAUDE.md](../../../CLAUDE.md)), each behaviour once, at the cheapest tier that shows it:

| Tier | Cases | Data | Seconds [I] |
|---|---|---|---|
| Unit and kit | names, versions, the archive reader, the index writer, the hint, the snippets, the extractor; the kit's checks | strings and archives of a few hundred bytes built in the test | about 4 |
| Integration `helmlocal` | R-HELM-002, R-HELM-006 to R-HELM-012 (the copy's SQL included), the store's SQL of R-HELM-022, R-HELM-023 | archives of 300 to 600 bytes built in the test; the `.prov` fixture | about 10 |
| Integration `helmremote` | R-HELM-013 to R-HELM-016 | the counting stub `test/helmstub` (an index, two host names), archives of 300 bytes | about 7 |
| Integration `helmvirtual` | R-HELM-017, R-HELM-018 | the same | the test 2.5, the package 3.6 (medians of 11 warm runs, 2026-12-17, macOS arm64 of 20 cores at a load of 5 to 14); 6.4 on a freshly started instance, whose first stack builds the migrated template [V] |
| e2e `e2e (helm)` | three cases, one per client's difference (R-HELM-019), and what `helm` prints on Quader's `403` and `503` | `helm` of the runner, the plugin pinned in `tools/versions.env`; the stub's three charts of about 400 bytes, three of the same size and one `.prov` of about 600 bytes built in the test, about 3 KB in all; the stub as upstream | the set 5.1 s, its step 33 s in runs with the images built [V, locally]; the leg 4 min 9 s (`make dev-up` 3 min 22 s, the step 38 s, `make dev-down` 8 s) [V, locally], about 9 runner-minutes [I] |

- **The e2e cases** (Q-HELM-25, Q-HELM-37): (1) on a local repository an anonymous `helm repo add` is refused with the `401`; `helm repo
  add --password-stdin`, `helm cm-push` of an archive, `curl` of a signed archive with its `.prov`, `helm search repo`, `helm pull --verify`
  and `helm verify` with a key made in the test, and `helm template` of the pushed chart; (2) `helm repo add` and `helm template` over a
  remote of a chart whose archive the upstream's index names on its second host, fetched there without the credential; (3) `helm cm-push`
  of a chart directory through a virtual repository into its deploy target, the merged `helm search repo`, and `helm dependency update` of a
  chart whose two dependencies name the virtual's URL, with the credentials `helm repo add` stored. Last, what `helm pull` prints on a
  `403` (a reader of a remote that fills only for deploy, R-AUTHZ-008) and a `503` (an upstream's `429`).
- The set is `helm`; it runs on a push only when Helm's own code changes, and in the nightly as `format-helm`. It loads no client image:
  Helm is on the runner for the stack's install already, and the push plugin is a download of its pin.

## Changes to other pages

Made in this change: Q-REPO-570, R-REPO-043's paragraph of artifacts named by their document and the presets' rows in R-REPO-062's table
([repositories-and-proxy.md](../repositories-and-proxy.md)); Q-ARCH-1195 ([architecture.md](../architecture.md)); Q-UI-2030 and Q-UI-2031
([api-and-ui.md](../api-and-ui.md)); R-SIG-002's row ([signatures.md](../signatures.md)); R-OCI-042's sentence on the index-based flavor
([oci.md](oci.md)); the page's rows in [spec/README.md](../README.md). Made by the packages that build F3 (the plan's checklist): R-ARCH-008's
row of `DocumentNamedArtifacts` (HELM-P1); the allowed leaf of `internal/archtest` (HELM-P2); R-ARCH-005's route row and R-API-079's row
(HELM-2); R-SIG-044's and R-SIG-063's rows and R-MAL-016's row (HELM-3; corrected to what Helm prints by HELM-9); R-REPO-065's probe row and R-OPS-049's row (HELM-4);
R-REPO-066's preset repositories and R-REPO-062's row (HELM-5, made); R-VULN-056's format list (HELM-7); Q-UI-2060 and Q-UI-2061
([api-and-ui.md](../api-and-ui.md)) and the search hint `helmIndex` in Q-CUR-166's table ([remote-curation.md](../remote-curation.md)) (HELM-8, made).

## Deferred

| Catalog ID | Priority | Note |
|---|---|---|
| PKG-HELM-013 | P2 | Rewriting the `repository` URLs of a chart's dependencies to the virtual repository, with an allow list: `helm dependency update` fetches each from where it points (H-3305). |
| PKG-HELM-015 | P2 | A member of a virtual repository addressed by its key in the path: a member's own URL serves the same. |
| PKG-HELM-017 to PKG-HELM-022 | P1, P2 | Helm charts as OCI artifacts: the format `oci` (R-OCI-042) and FULL.md's F5. |

## Security notes

- **Dependency confusion.** A virtual repository over a local and a remote merges charts by name; a claim of the local's chart keeps every
  remote away from it (R-HELM-017, R-REPO-023), and the first publish of a name a remote serves is a `manage` holder's decision
  (R-REPO-048). A chart nobody claimed is merged (H-3302).
- **A chart installs what its templates say.** Helm renders the templates on the client and applies them with the user's rights in the
  cluster; Quader stores, scans for malware and serves an archive, and renders nothing (H-3306).
- **An archive never changes** once published (R-HELM-010): the digests in client caches and in `Chart.lock` stay true, and a deleted
  version cannot come back with other bytes.
- **Credentials stay on the repository's host**: every URL in Quader's indexes is relative, so Helm sends its credentials to no other host
  (Q-HELM-6).

## Decisions

Each question below was decided by the development agent from the listed options; the choices stand until the owner objects.

### Q-HELM-1 · A format of its own at `/api/helm/`, beside the OCI format

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The format `helm` at `/api/helm/<p>/<r>/`, the index at `index.yaml` below it; the OCI flavor stays the format `oci`'s, unchanged (chosen) | The dispatcher's mount as for every format [V]; the two protocols share nothing on the wire; R-OCI-042's chart view is built and stays | Two formats a person might mean by "Helm" (the creation flow points to the other, Q-UI-2031) |
| (b) The index served by OCI repositories | One repository for both flavors | An OCI repository's names are image names with `/`; an index of a registry's charts would list every image name |
| (c) Charts as generic files with an index | No format | No name or version checks, no merge, no remote that reads an index |

**Choice:** (a). **Applied in the spec:** R-HELM-001, R-HELM-002.

### Q-HELM-2 · An archive lives at `charts/<name>/<archive>`

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `charts/<name>/<name>-<version>.tgz` and `.prov` beside (chosen) | One folder per chart for the screens, patterns and deletes; one path per version; `/files/` shows the charts | A path the archive's `Chart.yaml` decides, not the uploader |
| (b) `<archive>` at the root, as `helm repo index` lays out a folder | The layout of a static repository | Thousands of files in one folder; a pattern by chart needs the version in it |
| (c) Any path the uploader names | The catalog's free layout | Two paths of one version, the catalog's "duplicate chart paths" setting to fight it |

**Choice:** (a). **Applied in the spec:** R-HELM-002, R-HELM-005, R-HELM-010.

### Q-HELM-3 · A name is case-sensitive, and a name that differs only by case is refused

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The name as written is the identity; a second name equal but for case answers `409` (chosen) | What Helm does; no two charts one person reads as one; Helm's cache file names do not collide on macOS | A repository cannot hold `Foo` and `foo` |
| (b) Names folded to lower case | One name per chart | `helm install repo/Foo` would no longer find a chart named `Foo` |
| (c) As written, both allowed | Helm allows it | A confusion that a reviewer of a pipeline will not see |

**Choice:** (a). **Applied in the spec:** R-HELM-003.

### Q-HELM-4 · Versions are read by Helm's library; one version per canonical form, build metadata kept

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Masterminds/semver v3 as Helm uses it; `v1.2.3` and `1.2.3` one version; `1.2.3+a` and `1.2.3+b` two; shown as written (chosen) | Helm's order and constraints exactly; CI builds that add `+<commit>` keep each build; the file name stays the one `helm package` wrote | A direct dependency, at one version in `go.mod` |
| (b) npm's semver leaf in its loose mode | In the repository [V] | A format may import no sibling ([imports.go](../../../internal/archtest/imports.go) [V]); npm's order is not Helm's for `v` and short forms |
| (c) Build metadata ignored, `1.2.3+b` refused after `1.2.3+a` | npm's rule | A pipeline that versions builds by metadata fails on its second build |

**Choice:** (a). **Applied in the spec:** R-HELM-004.

### Q-HELM-5 · A local index is computed from the rows and kept per revision

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Rendered at the request from rows, kept in the rendition cache under a revision the format raises in every commit's transaction (chosen) | R-ARCH-012's rule; correct on every replica after every commit and delete; no job, no recalculation operation; Helm downloads the whole index at every update [V-live], so the cache carries the load | Commits to one repository wait on its revision row (H-3307) |
| (b) Rendered for every request | No revision | Every `helm repo update` of every pipeline reads every row |
| (c) A stored `index.yaml` rewritten by a job | One file to serve | Stale until the job ran: a publish then an install in one pipeline fails |

**Choice:** (a). **Applied in the spec:** R-HELM-006.

### Q-HELM-6 · Every archive URL in Quader's indexes is relative

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `charts/<name>/<archive>`, relative to the index (chosen) | Correct through every endpoint, host binding, virtual repository and the Bastion without knowing the base URL; Helm sends credentials to the repository's host only [V-live], which a relative URL never leaves | Helm 2 reads no relative URL (not supported) |
| (b) Absolute URLs of the request's base URL | Every client | A rendition per base URL; a URL that names one host while another serves |
| (c) A setting per repository | The catalog's flag | A switch nobody needs since Helm 3 |

**Choice:** (a). **Applied in the spec:** R-HELM-006, R-HELM-007, R-HELM-013, R-HELM-017.

### Q-HELM-7 · The index is written by a streaming writer of block YAML with JSON-quoted strings

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) A writer of a fixed shape: field names plain, every string and every chart name a JSON string literal (chosen) | Costs its bytes (30 ms for 30,000 versions [V-live]); YAML a person reads; Helm's strict reader takes it; a name like `true` or `1.0` stays a string | A writer of its own, held by a golden file and a strict decode |
| (b) A document tree through the YAML library | Least code | 1.37 s and hundreds of MiB for 30,000 versions [V-live] |
| (c) JSON | Cheap; Helm reads it [V-live] | A file named `index.yaml` a person opens and finds JSON |

**Choice:** (a). **Applied in the spec:** R-HELM-006.

### Q-HELM-8 · The index names the repository's path in `serverInfo.contextPath`

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

The push plugin posts to `path.Join(contextPath, "api", <repository URL's path without contextPath>, "charts")` [V-doc]: without a
context path it posts to `/api/api/helm/<p>/<r>/charts`.

| Option | For | Against |
|---|---|---|
| (a) `contextPath` is the repository's path on the request's host (chosen) | The plugin posts to `<repo>api/charts` with no flag [V-live]; Helm ignores `serverInfo` | A rendition per endpoint path, which R-ARCH-012's key holds already |
| (b) The upload route at `/api/api/helm/…` | No field | A route outside the format's base path |
| (c) The snippet passes `--context-path` | No field | A flag every pipeline must carry |

**Choice:** (a). **Applied in the spec:** R-HELM-006, R-HELM-009, R-HELM-018.

### Q-HELM-9 · Uploads through ChartMuseum's API and through `/files/`

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `POST api/charts` and `api/prov` (multipart or raw), and `PUT` through `/files/` with the same checks (chosen) | The push plugin and `curl --data-binary` of every CI guide for chart repositories work unchanged; the screen and other tools use `/files/` | Two upload paths to keep equal (one check function) |
| (b) `/files/` only, as the catalog describes | One path | No Helm-ecosystem tool uploads that way; `helm cm-push` fails |
| (c) `api/charts` only | One path | The screen and raw tools would need a protocol of their own |

**Choice:** (a). FULL.md's e2e "helm push" is the push plugin's `helm cm-push`; Helm's own `helm push` speaks only OCI and stays the format
`oci`'s. **Applied in the spec:** R-HELM-009, R-HELM-011.

### Q-HELM-10 · A version is published once; `?force` refused; a tombstone after delete

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Once, for everyone; `?force` answers `409`; a deleted version comes back with its own bytes only (chosen) | Helm caches archives by digest [V-doc] and `Chart.lock` pins digests: replaced bytes break installs that held the old ones; PyPI's rule (R-PYPI-010) | A wrong upload needs a new version |
| (b) Overwrite with the `overwrite` action and `?force` | ChartMuseum's `--force` | A version whose digest differs between replicas' caches and clients |
| (c) Overwrite only within minutes of the upload | Fixes a typo | A window in which two digests are live |

**Choice:** (a). **Applied in the spec:** R-HELM-009, R-HELM-010.

### Q-HELM-11 · `Chart.yaml` is read with Helm's validation, and its name and version agree with the file

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Always: Helm's validation, the bounds, the file name; refused with `400` (chosen) | A stored version is always in the index Helm reads; the catalog's two switches become no switch | A chart Helm's own index would skip cannot be uploaded |
| (b) Two settings, off by default, as the catalog describes | The catalog's form | A repository whose index lists what Helm drops, silently |
| (c) Accept and leave out of the index | Nothing refused | An archive nobody can install, stored and counted |

**Choice:** (a). **Applied in the spec:** R-HELM-005.

### Q-HELM-12 · A provenance file is kept beside its archive and is a publisher signature of it

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Stored at `<archive>.prov`, its named SHA-256 checked against the archive, declared to the platform as an OpenPGP publisher signature whose subject is the archive (chosen) | `helm --verify` works unchanged; the platform's verifier reads cleartext OpenPGP already (Debian's `InRelease`) [V]; the version shows the state | The trust of a key is per repository, which someone sets |
| (b) Stored and served, not read | Cheapest | A signature no screen reports |
| (c) Quader signs every archive with a key of its own | Every chart signed | Helm users trust a publisher's key, not the server's; Quader's receipt attestation says what Quader received already (R-SIG-044) |

**Choice:** (a). **Applied in the spec:** R-HELM-008, R-HELM-009, R-HELM-023.

### Q-HELM-13 · A remote's URL is the chart repository URL, and its index is parsed once into rows

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The URL `helm repo add` takes; the index parsed at its fill into one row per entry; every answer rendered from rows (chosen) | An index of 2 to 28 MB [V-live] costs its parse once per change, not per `helm repo update`; delivery rules, the merge, the shadowing check and the catalogue read rows | Rows to keep in step with the stored index |
| (b) The stored index rewritten for each answer (`Rewrite`) | No rows | A parse of about 450 MiB for Bitnami's index [V-live] at every update of every client |
| (c) A charts base URL beside the index's, as the catalog describes | The catalog's form | Each entry names its own URL; one base cannot serve an index whose archives are on two hosts |

**Choice:** (a). **Applied in the spec:** R-HELM-013.

### Q-HELM-14 · A remote reads an index of at most 32 MiB, its parse charged to the memory guard

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects. The 32 MiB
hold since 2026-12-25 for what is parsed at once; the index may have 128 MiB (Q-HELM-3810).

| Option | For | Against |
|---|---|---|
| (a) 32 MiB and 100,000 versions; the parse's work memory (20 times the bytes) charged before it starts (chosen) | Every measured public index fits, Bitnami's 27.7 MB included [V-live]; a parse waits for room instead of ending a replica | About 530 MiB of a replica's memory while it runs |
| (b) 16 MiB | A parse of at most about 270 MiB | Bitnami's index refused |
| (c) Helm's 100 MiB | Every index Helm reads | A parse of about 1.6 GiB, more than a replica's limit (2 GiB, the chart's values [V]) leaves |

**Choice:** (a). **Applied in the spec:** R-HELM-001, R-HELM-013.

### Q-HELM-15 · A remote's archives are named by the index, through the URL map

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Every entry's archive URL and `.prov` URL are URL map rows; the engine fills `index.yaml` first for a path without one (chosen, HELM-P1) | An index's archives live anywhere (github.com releases, relative folders) [V-live]; R-REPO-043's mechanism; a client's old index works after a purge | A platform change: the naming document is the repository's one, not a package's (Q-REPO-570) |
| (b) The format's own table of URLs read by its request builder | No platform change | A second address book beside the engine's, without its foreign-host check |
| (c) Archives at the upstream's relative paths | No rows for relative URLs | Absolute URLs still need rows; two layouts of one format |

**Choice:** (a). **Applied in the spec:** R-HELM-013; [repositories-and-proxy.md](../repositories-and-proxy.md) Q-REPO-570.

### Q-HELM-16 · An upstream index is fresh for 600 seconds

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) 600 s, an unknown archive 1800 s (chosen) | What Prometheus Community, Argo and Grafana send (`max-age=600`) [V-live]; PyPI's period | Jetstack's index is fetched more often than its `14400` asks |
| (b) The upstream's `max-age` | Each upstream's own | Bitnami's `86400` hides a release for a day |
| (c) 7200 s | Fewer requests | A chart released now is not installable through Quader for two hours |

**Choice:** (a). **Applied in the spec:** R-HELM-001, R-HELM-013.

### Q-HELM-17 · The preset: Prometheus Community alone

Status: **Decided by the owner on 2026-12-17**, from options (a) and (b) below as they were put to him: "Helm Defaults in den Upstreams
sind nicht richtig sinnvoll. Davon gibt es einfach zu viele und keiner davon ist richtig führend. Oder vielleicht nur kube-prometheus,
der ist wirklich stark verbreitet", and to the choice: "A". Replaces the development agent's choice of 2026-12-12, option (c).

Helm has no central repository. Artifact Hub's most-starred charts on 2026-12-12 [V-live]: kube-prometheus-stack (prometheus-community,
1,238), cert-manager (jetstack, 998), argo-cd (argo, 849), ingress-nginx (813), prometheus (560), redis (bitnami, 507), traefik (433),
postgresql (bitnami, 433), kubernetes-dashboard (365), loki (grafana, 332).

| Option | For | Against |
|---|---|---|
| (a) Prometheus Community alone, the default (chosen) | The one publisher that leads: kube-prometheus-stack, the most-starred chart | Jetstack's, Argo's and Grafana's charts need their URL typed |
| (b) None, the URL required | No publisher picked among many | The product rule offers the well-known upstreams as one-click choices ([CLAUDE.md](../../../CLAUDE.md)); every Helm remote starts from a typed URL |
| (c) The publishers of the top ten whose index answered without a credential (Q-REPO-321's rule), Bitnami aside: Prometheus Community, Jetstack, Argo and Grafana (the development agent's choice of 2026-12-12) | One click for more of the most-installed charts | Four of many publishers, none of them leading |

**Choice:** (a). The repositories of the three presets it replaced are removed (Q-HELM-45). **Applied in the spec:** R-HELM-014,
[repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-062, R-REPO-066.

### Q-HELM-18 · The connection test reads `index.yaml`; the probe is a `HEAD` of an archive

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `probePath` `index.yaml`, 64 KiB read, a hint for a site; the probe a `HEAD` of an archive (chosen) | Tells a wrong URL apart from a chart repository at once; a probe starts no fill of an index | The test reads only the first 64 KiB of an index |
| (b) The URL itself | No path | A GitHub Pages site answers `200` with HTML for a URL that is no repository |
| (c) The probe a `HEAD` of the index | Cheap upstream | Starts a parse of up to 128 MiB on a cold remote |

**Choice:** (a). **Applied in the spec:** R-HELM-014.

### Q-HELM-19 · The catalogue looks up and searches the stored index

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `Lookup` and `Search` over the rows of the remote's index (chosen) | A chart repository has no search API; its index is the whole listing; no third party is asked | The search sees what the last fill saw |
| (b) Lookup only | Least | A person who does not know the exact name finds nothing |
| (c) Search through Artifact Hub's API | Every public repository | A third party receives an installation's queries |

**Choice:** (a). **Applied in the spec:** R-HELM-014.

### Q-HELM-20 · The shadowing check reads the rows of the remote's index

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `NameServer` over the index rows, as Debian's (chosen) | No package document exists; the rows answer without a request | A remote whose index was never read answers "unknown" until its fill |
| (b) `index.yaml` as every name's document | No new code | `200` for every name: every publish of every new name would be refused |
| (c) No check | — | R-REPO-048's protection against a public name gone |

**Choice:** (a). **Applied in the spec:** R-HELM-015.

**Revised on 2026-12-16** (package LO-52): the check queues the fill `helm-remote-index` at each of its questions while it waits for an
unread index, and each enqueue moved a fill that failed and waits for its retry to now, so a failing upstream was asked about once a
second during a wait. The enqueue now keeps a waiting retry's run time (`EnqueueSpec.KeepRetry`,
[Q-ARCH-384](../architecture.md#q-arch-384--a-coalesce-enqueue-adjusts-the-waiting-job-an-earlier-run-time-moves-it-a-merge-of-arguments-upgrades-it)):
the fill's five attempts run on their backoff, whatever the number of checks. `QueueIndexFill` of
[remote_names.go](../../../internal/formatdata/helm/remote_names.go); test:
the case "R-HELM-015 the checks of a fill that waits for its retry leave its run time" of
`TestR_HELM_013_ARemoteServesAnUpstreamIndex` (integration).

### Q-HELM-21 · A virtual index takes each version from the first member that has it

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Union of charts; per canonical version the first member's entry; claims first (chosen) | R-REPO-019's per-version rule as npm and PyPI apply it; a private chart cannot be outbid | A remote's newer upload of an existing version is not seen |
| (b) A chart from the first member that has it, whole | Simple | A chart split across a local and a remote shows only half its versions |
| (c) Every entry of every member | Nothing lost | Two entries of one version, Helm takes one at random |

**Choice:** (a). **Applied in the spec:** R-HELM-017.

### Q-HELM-22 · Errors are `{"error": "<detail>"}`

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The shape `npm` of the catalog (chosen) | The body ChartMuseum answers and the push plugin prints [I]; a shape that exists [V] | — |
| (b) One line of text | Helm prints the status only | The plugin prints its JSON parse error instead of the reason |
| (c) Problem details | The management API's | No Helm tool reads it |

**Choice:** (a). **Applied in the spec:** R-HELM-001, R-HELM-002.

### Q-HELM-23 · The images a chart names are those of its annotation

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `artifacthub.io/images` read at the upload, bounded, shown as text (chosen) | Cheap: a field of `Chart.yaml`; many public charts carry it [I] | Charts without it show none |
| (b) As (a), each image linked to the OCI repository that holds it, with its grade | The question a person asks | Needs a map from a registry host to the remotes that proxy it, and grades per caller: a package of its own, [Q-HELM-11660](#q-helm-11660--an-image-of-a-chart-leads-to-the-version-held-here) |
| (c) Templates rendered with the default values | Finds the images | Runs a chart's templates on the server, outside F3's scope |

**Choice:** (a). **Applied in the spec:** R-HELM-005, R-HELM-021, R-HELM-022. HELM-7 reads the list out of the annotations the upload
keeps when the version is described, not at the upload: the bounds are the same, and a reading changed later holds for every stored
version.

### Q-HELM-24 · The setup snippets read the token from standard input

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `helm repo add --password-stdin`; `curl --config -`; the plugin reads what `helm repo add` stored (chosen) | No token in a process list or a shell history; Helm 4.3.3 has the flag [V-live] | A pipe in the snippet |
| (b) `--password "$QUADER_TOKEN"` | Shorter | The token on a command line |
| (c) The plugin's `HELM_REPO_ACCESS_TOKEN` | The plugin's own | A second way to the same credential |

**Choice:** (a). **Applied in the spec:** R-HELM-020.

### Q-HELM-25 · One e2e set of three cases, on the runner's Helm and the pinned plugin

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Three cases, one per client's difference: install through a virtual with `--verify`, `cm-push`, `dependency update` (chosen) | Each shows what no cheaper tier shows; Helm is on the runner already, so no client image; the plugin is a download of about 10 MB [V-live] | The plugin is pinned and kept current in `tools/versions.env` |
| (b) FULL.md's three commands for each class | Literal | Nine runs whose class behaviour the integration areas show already |
| (c) No plugin; the upload by `curl` | No download | The one third-party uploader goes unproven against Quader |

**Choice:** (a). **Applied in the spec:** R-HELM-024.

### Q-HELM-26 · `Chart.yaml` is read as Helm reads YAML

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

Helm decodes through `sigs.k8s.io/yaml` (YAML 1.1, then JSON); the repository's YAML module reads YAML 1.2 into its own types. They
differ where a chart is written loosely: `version: 1.10` is `1.1` to Helm, and `helm package` names the archive `<name>-1.1.tgz` [V-live].

| Option | For | Against |
|---|---|---|
| (a) Helm's reading reproduced over the YAML module's node tree: YAML 1.1's scalars, a number's text as Helm makes it, keys without regard to case, aliases and merge keys within a budget of 100,000 nodes (chosen) | The name, the version and the file name agree with what `helm package` wrote and Helm's index shows; one YAML module path | A decode of its own, held by unit cases Helm's own decode gave [V-live] |
| (b) The YAML module's own reading | No code | `version: 1.10` stays `1.10`: the file name check refuses the archive `helm package` wrote, and the index shows another version than Helm's |
| (c) Import `sigs.k8s.io/yaml` | Helm's code | A second YAML module path beside the one the repository uses |

**Choice:** (a). **Applied in the spec:** R-HELM-005.

### Q-HELM-29 · A removal needs no `RemovalLocker`

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

The plan listed `RemovalLocker` for HELM-3. Every hook of the format takes the package row first and the repository's revision row last;
a removal deletes item rows and then takes the package row in `OnItemsRemoved`. An upload of an archive or a `.prov` inserts a new item
row, which no removal waits on, and then takes the package row, so no two transactions wait on each other in a circle; a `.prov` whose
version a removal took meanwhile reads the version's row after the lock and is refused. An act of several charts takes their package rows
first (`PackagesLocker`, R-HELM-012); a removal of one still needs no locker.

| Option | For | Against |
|---|---|---|
| (a) No `RemovalLocker`; the order of the hooks' locks and the read after the lock (chosen) | Nothing to build; the order holds for every road a removal takes | A future writer that locks the package row before an existing item row would need it (one that locks an item row first, as PyPI's fill does, rules it out: [Q-PYPI-60](pypi.md#q-pypi-60--a-removal-takes-no-package-row-before-its-items)) |
| (b) `LockRemoval` takes the package row before the item rows | The order OCI uses | A lock and a query per removal that protect nothing today |

**Choice:** (a). **Applied in the spec:** R-HELM-001.

### Q-HELM-30 · The index's ETag is its key's for a full reader, and the key's with the body's for any other

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

R-HELM-006 keyed the rendering by the caller's compiled read. The read scope says whether a caller reads the whole repository
(`ReadAll`) but gives no fingerprint of a narrower read.

| Option | For | Against |
|---|---|---|
| (a) A full reader gets the cached rendition and an ETag of its key alone, so a `304` costs the revision's query; any other caller renders on every request with the ETag of the key and the body's digest (chosen) | Most callers read all and pay one query for a `304`; a narrower caller's validator moves only with what it sees | A narrower caller renders every time (H-3321) |
| (b) A fingerprint of the compiled read in the key | A narrower caller is cached too | The read scope has no fingerprint; one built here could disagree with the decision point |
| (c) The body's digest for every caller | One path | Every `304` renders the whole index |

**Choice:** (a). **Applied in the spec:** R-HELM-006. *Amended on 2026-12-18 by
[Q-HELM-44](#q-helm-44--a-narrow-readers-index-is-dated-and-validated-by-what-it-lists):* the key of any other caller leaves the
repository's revision out, so that its validator moves with what it sees and nothing else.

### Q-HELM-31 · A version's data has the shape of an OCI chart's, with its chart as a member of its own

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `kind: "helm-chart"`, `chart` in the field names of R-OCI-042's chart facts, `images`, `chartFiles` as the OCI chart's (chosen) | The page's blocks are the OCI chart's (Q-UI-2030), one set of names | The web's reader of an OCI chart takes `configs[digest].chart`: HELM-8 reads `chart` as well |
| (b) The OCI shape verbatim, `configs` keyed by the digest | No change in the web | A Helm version has no config blob: a key that stands for nothing |
| (c) A shape of its own | None | A second set of blocks for the same chart, against Q-UI-2030 |

**Choice:** (a). **Applied in the spec:** R-HELM-021.

### Q-HELM-32 · The platform's deprecation is the flag `deprecated` of the facts the index writes

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `deprecated: true` set in or removed from `helm_versions.chart` (chosen) | The index writes it with every other fact, no join and no migration; the bit Helm and an OCI chart have | Whether `Chart.yaml` said it is read from the version's attributes, which stay as the archive says |
| (b) A column or table of its own with a message, as npm's | Keeps the two sources apart | A migration and a join for the index, and a message no Helm client reads |
| (c) No deprecation through the platform | No code | R-HELM-012 and R-API-085 name it |

**Choice:** (a). **Applied in the spec:** R-HELM-012, R-API-085's row.

### Q-HELM-33 · The hint and the search are switched on with the screen's sentences

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

A hint's code and a search's hint are members of enums of the API that the screen's switches name exhaustively
(`TestEveryFormatsProbeHintCodeIsInTheAPIEnum`, `TestR_CUR_007_TheSearchHintsOfTheAPIAreTheCatalogues`); a new member needs its sentence
in `web/`, which is HELM-8's.

| Option | For | Against |
|---|---|---|
| (a) HELM-5 builds and tests the reading of an answer and the search over the rows; HELM-8 adds the codes to the API, `ProbeHinter` and `Search` with the sentences (chosen) | One change per member, with its words; the work is tested now | The connection test shows no hint and the catalogue no search until HELM-8 |
| (b) HELM-5 adds the codes and HELM-8 the words | The API is complete earlier | A screen that meets a code without its sentence; HELM-5 touches `web/` against its plan |
| (c) No hint and no search for Helm | Least | R-HELM-014 and Q-HELM-19 name both |

**Choice:** (a); the search's hint is [ADR-453](../../decisions.md#adr-453--the-upstream-search-of-a-helm-remote-has-a-hint-of-its-own). **Applied in the spec:** R-HELM-001, R-HELM-014.

### Q-HELM-34 · A row a concurrent fill changed is written without its sum

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

Two fills of one remote may overlap: the one that prepared an entry's URL map rows can lose the document's write to the other, which
writes the entry's row and not its map rows. The next fill then finds the row's sum equal to the entry's and maps nothing.

| Option | For | Against |
|---|---|---|
| (a) `OnFill` writes a row whose map rows its own fill did not prepare with an empty sum, so the next fill sees it changed and records the address (chosen) | A few lines; no lock; the gap ends with the next fill, at most `metadataTtlSeconds` | Until then an archive fetched from the other fill's address is checked against this entry's digest: a mismatch answers `502` |
| (b) A lock per remote across prepare and write | No gap | A lock held over an upstream request of up to 128 MiB |
| (c) A gap of its own | No code | The address stays wrong until the entry changes upstream, which may be never |

**Choice:** (a). **Applied in the spec:** R-HELM-013.

### Q-HELM-35 · A virtual index is merged by the format from its members' rows, and its rendition is checked against the claims it decided

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The handler merges the members' rows; the rendition is keyed by each member's id, tier, fill right, revision, settings and delivery rules and carries the claim decisions it was rendered under, which a hit evaluates again in memory (chosen) | No upstream index is parsed per request; a `304` costs a query per member; a claim set by hand, which raises no revision, takes effect at the next request | The format owns its merge; a kept rendition grows by a line per chart and member decided |
| (b) Strategy `Merge` through the platform's merge of member documents | The platform's path | A local Helm repository keeps no document (Q-HELM-5), and a remote's is its upstream's index of up to 128 MiB, parsed again by every merge |
| (c) The rendition keyed by the revisions alone | Simpler | A chart claimed by hand keeps the remote's versions in the kept index until a member changes |

**Choice:** (a). **Applied in the spec:** R-HELM-017.

### Q-HELM-36 · The screen's upload reads `Chart.yaml` in the browser, and the server names the path

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

Context: a chart's archive lives at `charts/<name>/<name>-<version>.tgz` (Q-HELM-2), and a file name says nothing reliable of the chart in
it (`helm package` names it, a person may rename it). The screen's upload puts a file at a path of `/files/` (R-STOR-007).

| Option | For | Against |
|---|---|---|
| (a) The browser reads the archive's `Chart.yaml` (the reader npm's upload uses, [tar-gz.ts](../../../web/src/app/api/tar-gz.ts)) and puts it at its canonical path; a `PUT` elsewhere answers `400 invalid_chart` with `canonicalPath`, which the browser follows once (chosen) | One request for every readable archive; the server's checks stay the only authority; a script that guesses gets the path | Two readers of `Chart.yaml`, the browser's of name and version alone |
| (b) A screen endpoint of its own that takes the archive and decides the path | One reader | A route and a handler beside `api/charts` that does the same |
| (c) The upload through `api/charts` | Exists | The `.prov` would need a second form field and the screen's token and errors a path of their own |

**Choice:** (a). **Applied in the spec:** R-HELM-011.

### Q-HELM-37 · The e2e set renders with `helm template` and uploads its signed chart with `curl`

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

Q-HELM-25 planned `helm install --verify` into the kind cluster and `helm cm-push` of every chart. The plugin packages a chart anew before
it uploads it (R-HELM-019 [V-e2e]), so it cannot carry a `.prov`; and what Quader serves to an install is what `helm template` downloads.

| Option | For | Against |
|---|---|---|
| (a) `helm template` of a chart from each class; the signed chart by `curl` with `chart` and `prov`, `helm pull --verify` and `helm verify` of it; `helm cm-push` for the unsigned ones (chosen) | The chart downloader of an install, its digest check and its credentials, in under a second per chart and without a release in the cluster; each upload path a user takes | An install's apply to the cluster is not run, which is Kubernetes' and not Quader's |
| (b) `helm install --verify` into the cluster as planned | Literal | A namespace, a release and its removal per case; the signed chart still cannot go up by the plugin |
| (c) `helm install --dry-run` | No release | Needs the cluster's API for what `template` does without it |

**Choice:** (a). **Applied in the spec:** R-HELM-019, R-HELM-024.

### Q-HELM-38 · A copied version is decided as an upload of the same archive, and its row is copied

Status: **Decided by the development agent** on 2026-12-14 — selected from the options below; it stands until the owner objects. Built
(package M8-7).

Context: R-STOR-019 has the target's format decide a copied version as a publish of the same bytes without reading a byte (storage.md
Q-STOR-741). An upload stores the facts the index writes in `helm_versions.chart`, read from `Chart.yaml`, and the platform's deprecation
lives in the same column (Q-HELM-32) [V, `commitArchive` of [hooks.go](../../../internal/formats/helm/hooks.go)]. A `.prov` names the
archive's file name and SHA-256 and no repository [V, `ParseProvenance` of
[provenance.go](../../../internal/formats/chartarchive/provenance.go)]. Corrected on 2026-12-25: a remote's row held the facts of the
upstream's index entry, not of `Chart.yaml`, so a copy out of a remote carried what no upload had checked. Since
[Q-HELM-901](#q-helm-901--a-remotes-fill-reads-the-archive-and-a-copy-takes-only-one-an-upload-would-take) the remote's fill reads the archive, and the ground holds for both classes.

| Option | For | Against |
|---|---|---|
| (a) The copier runs the upload's own checks under the target's revision row and copies the source's `helm_versions` row by SQL (`HelmCopyVersion`) (chosen) | No byte read; the facts the index writes and the platform's deprecation travel in one statement; a version once, tombstones and case by the upload's code | `created` is the copy's time, not the source's |
| (b) Read the archive again and run the upload's pass | The archive checked again | Reads every byte, which R-STOR-019 rules out; loses the platform's deprecation |
| (c) Keep the source's `created` | The index shows the original date | The target's index would say the version arrived before the repository held it |

**Choice:** (a). The `.prov` stays valid: what it signs, the archive's bytes and its file name, is unchanged by the copy. A move leaves the
source a tombstone, as any permanent removal. **Applied in the spec:** R-HELM-012.

### Q-HELM-39 · A copy adds a missing provenance file to the same version, and refuses another

Status: **Decided by the development agent** on 2026-12-14 — selected from the options below; it stands until the owner objects. Built
(package M8-7).

Context: a provenance file is published once per version (R-HELM-010), and one can be added later to a version stored without it
(R-HELM-023). A copy of a version the target holds with the same archive is `unchanged`; the platform links the `.prov` beside it.

| Option | For | Against |
|---|---|---|
| (a) The same archive in the target takes a `.prov` it lacks; one that replaced another is refused `helm_provenance_exists` (chosen) | A repeated copy completes what an upload of the `.prov` would add; a `.prov` is still published once | A second copy can change what the target holds |
| (b) The whole unit `unchanged`, the `.prov` dropped | Nothing changes | The target stays unsigned though the source is signed |
| (c) Every `.prov` accepted | Simple | A published `.prov` replaced, against R-HELM-010 |

**Choice:** (a). **Applied in the spec:** R-HELM-012.

### Q-HELM-40 · A version's README and values are read through the cache the OCI format fills

Status: **Superseded on 2026-12-15 by [Q-HELM-42](#q-helm-42--a-versions-readme-and-values-are-read-once-and-kept-with-its-row)**
(the text is kept with the version's row; the cache is gone). It was decided by the development agent on 2026-12-14 (package SW-4),
[ADR-574](../../decisions.md#adr-574--a-charts-files-are-kept-in-one-replica-cache-by-the-archives-digest-which-the-oci-and-the-helm-data-ports-share);
the text below is kept as it was decided.

Context: `chartFiles` opened and walked the stored archive on every view of a version's page, as an OCI chart's page did (H-2462 of
[oci-image-facts.md](../../security/oci-image-facts.md)); no gap of this page recorded it.

| Option | For | Against |
|---|---|---|
| **(a) The port's `ChartFiles` reads through the OCI port's reader and cache `chart_files` ([Q-OCI-341](oci.md#q-oci-341--a-charts-readme-and-values-are-read-once-per-digest-and-replica)) (chosen)** | One chart in both formats is one blob read once; one bound to size | A Helm page's files count against the OCI pages' bound |
| (b) A cache of the format's own | Bounds apart | The same chart read twice; two caches of the same thing |

**Choice:** (a). The cost per replica and the gap that remained were the OCI page's (H-3677, closed by Q-HELM-42 and
[Q-OCI-348](oci.md#q-oci-348--a-charts-readme-and-values-are-read-once-and-kept-with-the-manifests-row)). **Applied** until Q-HELM-42:
`chartFiles` of `view.go` through the port's `ChartFiles` (removed).

### Q-HELM-41 · A copy out of a remote fetches the provenance file first, and refuses the version when it cannot learn whether one exists

Status: **Decided by the owner** on 2026-12-15 ("(b) .prov vorher holen") as to where the `.prov` comes from; the handling of a
failed fetch **decided by the development agent** on 2026-12-15 — selected from the options below; it stands until the owner objects. Built
(package LO-111).

Context: a remote caches a `.prov` only when a client fetched it, and a copy takes the files the source holds, so a version copied out of
a remote arrived without its signature and `helm verify` failed in the target. The copy runs in one transaction and reads no byte
(ADR-496); the fetch runs before it ([storage.md](../storage.md) Q-STOR-808). The upstream's 404 says the chart is unsigned; a timeout, a
`5xx` or an offline remote (`not_cached_offline`, which asks no upstream) say nothing of it [V, `IsUpstreamNotFound` of
[errs.go](../../../internal/errs/errs.go)].

| Option | For | Against |
|---|---|---|
| **(a) A failed fetch refuses the version with `helm_provenance_unavailable` (chosen)** | A signed chart never arrives unsigned; a pipeline that reads a version's outcome sees it; the repeated copy is cheap and adds the `.prov` (Q-HELM-39) | An unsigned chart of an offline remote, or of an upstream that is down, is not copied until the upstream answers |
| (b) The version is copied without the `.prov`, and the answer carries an `info` message | The copy never waits on the upstream | The target serves the chart unsigned, and a caller that reads only the outcome never learns it |
| (c) Every remote fetches the `.prov` with each archive it caches | Every copy is whole | One more upstream request per archive whether or not anyone verifies; not the owner's choice |

**Choice:** (a). Of a version unit the format names the `.prov` beside an archive that has none (`CopyFetches`), and says that
without it the signature is not known (`CopyFetchFailed`, both of [copy.go](../../../internal/formats/helm/copy.go)); why the fetch failed
is the host's to say ([Q-STOR-21860](../storage.md#q-stor-21860--why-a-copys-fetch-failed-is-classified-once-in-the-format-host-and-its-details-end-at-the-trace-id)). Once stored in the remote, the
`.prov` is read in the target as every file there is, by the target's permissions alone (the owner's rule of 2026-12-10). **Applied in
the spec:** R-HELM-012.

*Changed on 2027-01-02 ([Q-HELM-15280](#q-helm-15280--the-provenance-file-of-a-held-chart-the-index-dropped-is-asked-for-at-its-recorded-address-and-a-copy-without-it-says-so)):* the 404 of a version the index no longer lists
says nothing of a signature; such a version is copied with the note `helm_provenance_unknown`.

### Q-HELM-42 · A version's README and values are read once and kept with its row

Status: **Decided by the development agent on 2026-12-15** (package LO-49, [oci-image-facts.md](../../security/oci-image-facts.md)
H-3677 closed) — selected from the options below; it stands until the owner objects. **Built.** R-HELM-021,
[ADR-670](../../decisions.md#adr-670--a-charts-readme-and-values-are-kept-with-its-row-not-in-a-replica-cache), replaces
[Q-HELM-40](#q-helm-40--a-versions-readme-and-values-are-read-through-the-cache-the-oci-format-fills). Amended on 2026-12-25 by
[Q-HELM-901](#q-helm-901--a-remotes-fill-reads-the-archive-and-a-copy-takes-only-one-an-upload-would-take): a remote's fill reads the
archive itself, as option (b), and the job `helm-describe` is gone.

Context: Q-HELM-40 read a version's README and values through the replica cache of the OCI format; past its size a reader who requested
pages in turn cost an inflation per view (H-3677). An upload walks the whole archive anyway, to read `Chart.yaml` and to check it to its
end (R-HELM-021).

| Option | For | Against |
|---|---|---|
| **(a) The upload's walk reads README and values with `Chart.yaml`; they are kept as JSON in `helm_versions.chart_files`; a remote's fill, an unread copy and the task `describe` queue the job `helm-describe`, which reads the stored archive (chosen)** | No second walk for an upload; a view reads one row; a remote's fill holds no client's stream for the read | A job kind more; a remote's version shows its text a moment after the fill |
| (b) A remote's fill reads them inline as it stores the archive | No job | The fill's streaming path would have to tee the archive into a second reader, and a fill that fails the read would fail the client's download |
| (c) The column shared with OCI by a table keyed by the archive's SHA-256 | One row per content | A table and its removal for a few KiB per version |

**Choice:** (a), its job replaced by the fill's own read. `HelmPutVersion` writes the column and `HelmCopyVersion` copies it. A trashed
version keeps its row, so its restore keeps the text. **Applied:** `readChart` of [upload.go](../../../internal/formats/helm/upload.go),
`chartFiles` of [view.go](../../../internal/formats/helm/view.go), `commitFill` of [remote_fill.go](../../../internal/formats/helm/remote_fill.go),
`storeCopied` of [copy.go](../../../internal/formats/helm/copy.go), migration
[00286](../../../internal/meta/postgres/migrations/00286_chart_files.sql). Tests:
`TestR_HELM_021_AnUploadKeepsItsReadmeAndValuesAndTheViewReadsTheRow` and `TestR_HELM_021_ARemotesArchiveIsReadByItsFill`
(unit, milliseconds, archives of up to 70 KiB), `TestR_HELM_022_AVersionsFactsReachThePlatform` (integration, area `helmlocal`: the row
is what the page shows), `TestR_HELM_013_ARemoteServesAnUpstreamIndex` (integration, area `helmremote`: three fills, three rows read).

### Q-HELM-43 · A caller whose grants name charts reads the index of those charts

Status: **Decided by the development agent on 2026-12-18** (package NAME-INDEX, [permissions.md](../../security/permissions.md) H-4174
narrowed) — selected from the options below; it stands until the owner objects. **Built.** R-HELM-006, R-HELM-013, R-HELM-017.

Context: the index's handlers authorized the read of `index.yaml`, a path in no chart, which a grant by name never matches (R-AUTHZ-005,
Q-AUTHZ-160): a caller with a package include got `404` for the index and so could install nothing, though it could download the archives
its grant names; through a virtual repository no member took part. The rendering already filters every entry by the caller's read of its
archive (R-HELM-007, R-AUTHZ-016).

| Option | For | Against |
|---|---|---|
| **(a) `Classify` marks `index.yaml` `NameFiltered`; the read scope's shape decides the handler: every chart, the kept rendition; some, a rendering of those, the read decided on the repository; none, the refusal of the path. A remote's and a virtual member's index is fetched with the populate check anywhere (chosen)** | The mechanism of Conda and Cargo's search (Q-AUTHZ-456), no new contract; the filter that already ran for a path pattern now serves a package include too; an archive stays decided on its chart | Such a caller renders on every request (H-3321); a fill of a remote's index is asked anywhere (H-4183) |
| (b) Keep refusing | Nothing to build | A package include is useless for Helm, the client's first request is the index |
| (c) A rule in the decision point that lets a path in no package through for a grant by name | No format change | Every format's documents in no package would pass, those served unfiltered too (Debian's signed indexes) |

**Choice:** (a). The read of a caller whose grants name charts is decided once on the repository without a package, so that the index
belongs to no chart at a Bastion (R-BAS-081) and is shared only between readers of the whole repository; the kit's check 21 holds it.
**Applied:** `Classify` of [routes.go](../../../internal/formats/helm/routes.go), `indexReader` and `serveIndex` of
[handlers_local.go](../../../internal/formats/helm/handlers_local.go), `handleRemoteIndex` of
[handlers_remote.go](../../../internal/formats/helm/handlers_remote.go), `virtualMembers` of
[handlers_virtual.go](../../../internal/formats/helm/handlers_virtual.go). Tests: `TestR_HELM_006_ACallerWhoReadsSomeChartsGetsTheIndexOfThose`,
`TestR_HELM_013_AReaderOfSomeChartsReadsTheRemotesIndexOfThose`, `TestR_HELM_017_AReaderOfSomeChartsGetsTheVirtualIndexOfThose` (unit,
milliseconds, archives and rows of a few hundred bytes), the kit's checks 3 and 21, `TestR_REPO_019_TheResolutionExplanationDescribesAPathAsTheRequestPlansIt`;
integration `helmlocal` and `helmvirtual` (one more user and a few requests each).

### Q-HELM-44 · A narrow reader's index is dated and validated by what it lists

Status: **Decided by the development agent on 2026-12-18** (package NAME-INDEX) — selected from the options below; it stands until the
owner objects. **Built.** R-HELM-006, R-HELM-017; amends Q-HELM-30.

Context: an index carries `generated`, `Last-Modified` and an `ETag`. Rendered for a caller whose read depends on the chart, each of them
came from the repository's revision, which every upload and removal of any chart raises: the time and the validator of such a caller's
index moved with a chart it may not read, and the time named when the last such change was.

| Option | For | Against |
|---|---|---|
| **(a) `generated` and `Last-Modified` the upload time of the newest entry listed; the `ETag` the rendition's key without the revisions, with the body's digest (chosen)** | Nothing of the answer moves with a chart the caller may not read; the validator stays the same on every replica; a `304` still says "unchanged" exactly | The time can go back when the newest listed version is removed; an empty index is dated at the zero time, as an empty repository's |
| (b) The revision's time and key, as before | No change | Tells such a caller when a hidden chart changed, and moves its validator for nothing |
| (c) No `generated` for such a caller | Nothing to date | Helm's index has the field; a client that reads it would see an index unlike every other |

**Choice:** (a). A reader of the whole repository keeps the revision's time and the key's `ETag` (Q-HELM-30). **Applied:** `renderIndex`
and `writeBatch` of [handlers_local.go](../../../internal/formats/helm/handlers_local.go), `Writer.Generated` of
[index/index.go](../../../internal/formats/helm/index/index.go), `key` and `render` of
[handlers_virtual.go](../../../internal/formats/helm/handlers_virtual.go). Tests: the cases of Q-HELM-43's unit tests that a new or a
removed version of a hidden chart moves neither the `ETag` nor `Last-Modified` nor `generated`.

### Q-HELM-45 · The repositories of the three presets taken out are removed, by the deletion every repository has

Status: **Decided by the owner on 2026-12-18**; the way decided by the development agent, selected from the options below; it stands until
the owner objects. **Built.** R-HELM-014; [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-067 step 5.

Context: Q-HELM-17 took `jetstack`, `argo` and `grafana` out of the catalog, and step 5 retired their repositories into tombstones that
the list of upstream registries showed as **No longer offered**. The owner: "Helm repos "no longer offered" sollen verschwinden. … DU
SOLLST RESTLOS AUSBAUEN / LÖSCHEN!!!", and of the retirement itself, which stays for every other preset: "NUR DIE HELM REPOS".

| Option | For | Against |
|---|---|---|
| **(a) A migration marks exactly the three retired Helm presets of the project `upstream` as kind `system`; the reconcile of the same run removes them as it removes every undeclared system repository (Q-REPO-490) (chosen)** | The one deletion of R-REPO-013: `repository.deleted` journaled (R-AUTHZ-031), the virtual repositories' member rows detached with their events, the deletion job's hooks; no code | The three rows read `system` between the step and the reconcile of the same run |
| (b) A migration deletes the rows and what restricts them | One step | No event, no journal entry, no hook (the repository's accounts, exposure rules and policies): a second deletion beside R-REPO-013 to keep in step |
| (c) A list of keys the reconcile removes instead of retiring | Visible in Go | A switch in the retire mechanism that outlives its one use |

**Choice:** (a). Step `00310_helm_presets_removed` touches a row only when it is a retired preset of the format `helm` with one of the
three keys; a database without them changes nothing. A backup restored from before the release applies the step again, and the next
`quader migrate` removes them. The keys are free again: they leave `retiredPresetIDs` (Q-REPO-387). Test:
`TestR_REPO_067_TheHelmPresetsTakenOutOfTheCatalogAreRemoved` of the integration area `upstream`.

### Q-HELM-46 · A file a chart archive holds twice with the same content counts once

Status: **Decided by the development agent on 2026-12-24** (package SRF-REALPKG-1) — selected from the options below; it stands until the
owner objects. **Built:** the option `EqualCopies` of [tar_copies.go](../../../internal/formats/untrusted/tar_copies.go), set by `Read` of
[chartarchive.go](../../../internal/formats/chartarchive/chartarchive.go) on both of its walks; the sentence in
[upload.go](../../../internal/formats/helm/upload.go). Tests: `TestR_ARCH_028_AnEqualCopyOfAFileCountsOnce`,
`TestR_ARCH_028_AFilePassedOverIsHashedWithinTheInflatedCapAlone`, `TestR_HELM_005_AFilePackedTwiceIsReadOnceWhenTheCopiesAreEqual`, two
rows of `TestR_HELM_009_TheRefusalsOfAnUpload` (unit, milliseconds).

Context: `helm package` packs a dependency that lies in `charts/` both as a directory and as an archive twice. Quader refused every name used
twice (R-ARCH-028), so widely used charts could not be uploaded.

```
mychart/charts/db/             ─┐
mychart/charts/db-0.1.0.tgz    ─┴─ helm package ─▶ mychart/charts/db/Chart.yaml, … twice in one archive
```

| The second entry of a name | Answer |
|---|---|
| A regular file, spelled as the first, of the same size and SHA-256 | Passed over; the file counts once |
| A regular file, spelled as the first, of other content | Refused: `the archive holds the file "…" twice, and the two copies differ`. Below `charts/` an upload adds what helps: remove one of the two and run `helm package` again |
| A link, a directory, another spelling of the name | Refused as a name used twice |

The second copy counts against the entries and the declared bytes, and every other rule of the reader holds for it.

| Option | For | Against |
|---|---|---|
| (a) An equal copy counts once, on both walks of the chart reader; every other format keeps its refusal (chosen) | Whichever copy a reader takes, it reads the same bytes; Helm writes such archives and installs them | The walk hashes every file it passes |
| (b) The same on the upload's walk only | The page's walk stays as it is | Two rules for one kind of archive |
| (c) Copies below `charts/` pass whatever their content | Also takes an old unpacked dependency beside a newer archive | The chart has two readings: what is shown or scanned may not be what is installed |
| (d) The last copy wins, as when a tar is unpacked | Little code | As (c), for the chart's own `Chart.yaml` too |
| (e) Keep the refusal | No reader changes | Refuses charts that have one reading |

**Choice:** (a). The rule against a name used twice keeps Quader and a client from reading two archives; equal copies are one. A format sets
the option only if its own client reads such an archive: `dart pub` refuses a path twice, so pub does too (R-PUB-004). A PyPI source
distribution takes the rule and holds the executable bits alike too (`EqualCopiesAndModes`, [pypi.md](pypi.md) R-PYPI-005). npm's tarball has the
same rule in its own reader ([npm.md](npm.md#q-npm-141--a-tarball-with-one-reading-is-read-a--inside-a-name-an-equal-copy-of-a-file-the-header-of-git-archive)
Q-NPM-141), with the same sentence: it compares by the path npm installs to and so also takes two spellings of one path, which this reader
refuses.

What is hashed is held to the cap of the inflated bytes, as content passed over always is, and neither to an entry's ratio nor to the bytes
read into memory: a chart that was read before is read now.

Real charts, read before and after [V]: the 215 that could be fetched of the 300 most starred on Artifact Hub, and `elastic-agent` 9.6.0.

| Chart | Entries | Names twice, all equal and below `charts/` | Before | After |
|---|---|---|---|---|
| `openebs` 4.6.2 | 1,805 | 893 | refused | read |
| `elastic-agent` 9.6.0 | 99 | 24 | refused | read |
| `rook-ceph` 1.21.5 | 66 | 9 | refused | read |
| the other 213 | | 0 | read | read |

Helm 4.3.3 pulled the three out of Quader byte for byte as they were uploaded and rendered them [V-run].

An upload's walk takes 3.1 ms a chart instead of 2.5 ms, the mean of the 216 [V, `darwin/arm64`]; the page's stops at the README and the
values and takes 1.3 ms as before.

**Applied in the spec:** R-HELM-005; [oci.md](oci.md) R-OCI-042; [architecture.md](../architecture.md) R-ARCH-028.

### Q-HELM-80 · A deploy through `/files/` is decided on its path before its body is taken

Status: **Decided by the development agent on 2026-12-24** (package SRI-RAWDEPLOY-1, SR-310) — selected from the options below; it stands
until the owner objects.

**Built:** `RawDeploy` of [upload.go](../../../internal/formats/helm/upload.go), `rawDeployProv` of
[upload_prov.go](../../../internal/formats/helm/upload_prov.go).

Context: an archive and a provenance file were taken and read before Quader asked whether the caller may publish the chart their path names.

| Option | For | Against |
|---|---|---|
| (a) Decide on the chart, the canonical version and the path before the body where the path names them, on the coordinate the publish decides again (chosen) | A refusal costs no upload; the decision is recorded once | A path that names no chart keeps the late refusal |
| (b) Decide for every format in the dispatcher, on what the path classifies as | One place | A format that writes a version otherwise in its path than in its rows would be asked twice for two coordinates, and PyPI's screen sends a bare file name that classifies as nothing |
| (c) Decide after the archive is read, as before | No code | Who may not publish learns it after the whole upload |

**Choice:** (a). It is an earlier refusal, not a bound on what a caller may send: a path that names no chart still has its body read,
because the answer names the path the archive belongs at; so has `POST api/charts`. What the archive itself says is checked after the read
as before, the ownership included.

**Applied in the spec:** R-HELM-011.

### Q-HELM-110 · An upload's form is held to the upload limit as a whole

Status: **Decided by the development agent on 2026-12-24** (package SRL-FORMS-1, SR-137) — selected from the options below; it stands
until the owner objects. **Built:** `readUpload` and `readError` of [upload.go](../../../internal/formats/helm/upload.go), `readProvUpload` of
[upload_prov.go](../../../internal/formats/helm/upload_prov.go). Test:
`TestR_HELM_009_AFormIsReadNoFurtherThanAnUploadMayBeLong` (unit). R-HELM-009, R-STOR-004.

Context: the upload limit held each file of the form, and 1 MiB held the bodies of all other parts. Part headers counted toward neither, so a
form of empty parts was read without an end.

| Option | For | Against |
|---|---|---|
| **(a) The form is read through the bound an upload has (`Ingestor.Bound`), as Pub and RubyGems read theirs (chosen)** | A rule the formats have already; holds whatever the form is made of | An archive of exactly the limit is refused in a form, whose frame counts too |
| (b) One form reader for every format, with a budget for everything beside the files | An archive of exactly the limit passes | A change of four formats that closes nothing more |
| (c) Write it down as a gap | No code | The bound is a few lines |

**Choice:** (a). Empty parts up to the limit cost less than the archive the same request may send.

### Q-HELM-900 · A copy holds the provenance file it brings to the archive

Status: **Decided by the development agent on 2026-12-25** (package SRL-COPYREAD-1, SR-236 of the security review) — selected from the
options below; it stands until the owner objects.

**Built:** `checkCopiedProv` of [copy.go](../../../internal/formats/helm/copy.go) over `StoredProvenance` of
[store.go](../../../internal/formatdata/helm/store.go). Test: `TestR_HELM_023_ACopiedProvenanceFileSignsTheArchiveBesideIt` (unit,
milliseconds, files of a few hundred bytes).

Context: a remote stores a `.prov` as its upstream sent it, possibly before the archive, and nothing reads it. A copy linked it to the
version, new or held, so a local repository could hold a provenance file of another chart that its upload answers `400`.

| Option | For | Against |
|---|---|---|
| (a) The copy reads the `.prov`, at most 64 KiB, and runs the upload's check on it (chosen) | One rule for a file, however it arrives; one small read per signed chart | A read in the copy's transaction, as Conan's copy reads its manifest |
| (b) The fill marks a `.prov` that does not fit | No read at the copy | The archive may not be there yet, and one fetched later leaves the mark stale |
| (c) A documented gap | No code | The version page shows a signature that names another chart |

**Choice:** (a). The file is read when the copy brings it, not when the target holds it already. A blob store that does not answer fails
the copy as itself. Composer's half of the finding is written down instead
([H-5049](../../security/file-transfer.md#h-5049--a-version-copied-out-of-an-npm-cargo-or-composer-remote-keeps-the-facts-its-upstream-stated)):
the entry is the upstream's by R-COMPOSER-013, and an upstream that means harm ships a matching `composer.json`.

**Applied in the spec:** R-HELM-012, R-HELM-023.

### Q-HELM-901 · A remote's fill reads the archive, and a copy takes only one an upload would take

Status: **Decided by the development agent on 2026-12-25** (package SRL-HELMFILL-1, SR-102 of the security review) — selected from the
options below; it stands until the owner objects. Amends
[Q-HELM-42](#q-helm-42--a-versions-readme-and-values-are-read-once-and-kept-with-its-row).

**Built:** `InspectFill`, `StreamsFill` and `commitFill` of [remote_fill.go](../../../internal/formats/helm/remote_fill.go) over
`walkChart` and `chartIn` of [upload.go](../../../internal/formats/helm/upload.go), `checkCopiedChart` of
[copy.go](../../../internal/formats/helm/copy.go) over `ArchiveRead` of [store.go](../../../internal/formatdata/helm/store.go). Tests (unit,
milliseconds, archives of a few hundred bytes): `TestR_HELM_012_ACopyOutOfARemoteStatesWhatTheArchiveSays`,
`TestR_HELM_012_AnArchiveAnUploadWouldRefuseStaysInTheRemote`, `TestR_HELM_021_ARemotesArchiveIsReadByItsFill`.

Context: a remote took a version's facts from the upstream's index and read the archive later, in a job, for its README and values alone.
A copy carried those facts, so a local repository could list a chart with dependencies or a description its archive does not have, or
list a file that is no chart.

| Option | For | Against |
|---|---|---|
| (a) The fill reads the archive with the upload's reader; the copy takes only an archive the fill could read (chosen) | The copy reads no byte of the archive; one walk instead of the job's second one; the first client still gets the archive streamed | A walk of the archive in the first client's request |
| (b) The job also reads `Chart.yaml` and corrects the facts | No change of the fill | A copy made right after a download fails, or lists wrong facts first |
| (c) A documented gap | No code | A local repository lists what its upload refuses |

**Choice:** (a). The row says what the read decided: `chart_files.unreadable` is `invalid` or `too-large` for an archive an upload would
refuse, another chart's or another version's included. Such an archive is stored and served as it came: a remote serves what its upstream
serves, and refusing it would break installs that work against the upstream. The walk ends at the first rule or bound the archive breaks, so
nothing of such an archive is taken for its facts: the version keeps those of the upstream's entry, and the README and values met until then
are shown with the mark. A read past the reader's deadline is `too-large`; a spool that fails, or a fetch that ended, fails the fill. The
entry's `deprecated: true` stands in the index alone, where the platform's deprecation of a local version stands, so it can be cleared in
the target of a copy. The job `helm-describe` and Helm's part of the task `describe` are gone.

**Applied in the spec:** R-HELM-012, R-HELM-013, R-HELM-021, Q-HELM-38, Q-HELM-42, [storage.md](../storage.md) Q-STOR-741,
[architecture.md](../architecture.md) Q-ARCH-1597.

### Q-HELM-3810 · A remote reads an index chart by chart, up to 128 MiB

Status: **Decided by the development agent on 2026-12-25** (package GAP-49, H-3304) — selected from the options below; it stands until the
owner objects. Amends [Q-HELM-14](#q-helm-14--a-remote-reads-an-index-of-at-most-32-mib-its-parse-charged-to-the-memory-guard).

**Built:** `Read` of [index/read.go](../../../internal/formats/helm/index/read.go) over `cut` of
[index/pieces.go](../../../internal/formats/helm/index/pieces.go), `PrepareFill` of [remote.go](../../../internal/formats/helm/remote.go).
Tests (unit, texts of KB): `TestR_HELM_013_ALargeIndexIsReadChartByChart`, `FuzzR_HELM_013_PiecesReadAsTheWhole`.

Context: an index above 32 MiB made every chart of its upstream unreachable, and Helm itself reads 100 MiB. A parse of the whole document
holds 11 to 14 times its bytes: at 128 MiB more than a replica of the chart's defaults has (Go limit 1,741 MiB). The memory guard does not
prevent it: it lets one fill at a time pass its free room (Q-ARCH-1566).

| Option | For | Against |
|---|---|---|
| (a) Cut the index at its charts, parse about 1 MiB of charts at a time, prove each cut with a marker key (chosen) | The tree of a batch instead of the document's; the same YAML module reads it | Only the block form Helm writes can be cut |
| (b) Raise the bound alone | One constant | One index above about 100 MiB ends the replica |
| (c) Read the YAML as a stream of events | Any form | The YAML module offers no events; a YAML reader of our own would read some text otherwise than Helm |
| (d) Stay at 32 MiB | Nothing | The gap |

**Choice:** (a). The marker is a key behind a batch at the charts' own indentation: it comes back as the batch's last key only where the
module stood between two charts there. Where one does not come back, or a batch does not parse alone, the index is read whole as before,
within 32 MiB. Measured on public indexes multiplied to size [V-live], the heap beyond the document:

| Index | Whole, as before | By charts | Time |
|---|---|---|---|
| 27 MiB, 18,000 to 28,000 versions | 295 to 373 MiB | 119 to 151 MiB | 1.0 to 1.2 s |
| 99 MiB, 99,000 versions | not run (1.1 to 1.4 GiB, derived) | 405 MiB | 4.2 s |
| 121 MiB, 83,000 versions | not run (1.3 to 1.6 GiB, derived) | 467 MiB | 4.7 s |

A fill holds 3.1 to 3.7 times the index in all, the document, its entries and their rows; 4 times are charged. The 100,000 versions stay,
as Helm's own.

The addresses of the archives are written 1,000 at a time (`recordMappings` of [metadata.go](../../../internal/proxy/metadata.go), for every
format): one statement for each made the first request of a 98 MiB index with 95,000 versions wait 169 s, longer than the 120 s Helm waits;
it now waits 20 s, and 2 s from then on [V-live, one replica on the integration stack].

**Applied in the spec:** R-HELM-001, R-HELM-013, Q-HELM-14, H-3304.

### Q-HELM-11660 · An image of a chart leads to the version held here

Status: **Decided by the development agent** on 2026-12-28 — selected from the options below; it stands until the owner objects.

The page of a chart named its images as text. A person who judges a chart by its images had to copy each reference, guess the repository
and search it.

| Option | For | Against |
|---|---|---|
| (a) Each reference resolved to the repository it points at: an address of this installation, or a remote of the reference's registry (chosen) | The version shown is the one a client gets by that reference; nothing is guessed | An image copied into a local repository under a new address is not found by the old one |
| (b) As (a), and every local repository that holds an image of the same name | Finds copies | Another registry's image of the same name would be linked and graded as the chart's |
| (c) Every image, one without a held version marked "not in this installation" by the server | One list | It would tell a caller that a repository it may not read holds the image, or say something false |

**Choice:** (a). Where several remotes of the registry hold the image, the first in the chart's own projects stands, then the first by name:
one image leads to one page. An image that is not held and one the caller may not read look the same, on the wire and on the page.

The images are a read of their own beside the version (`GET …/versions/{version}/images`), as "Used by" is: the version's page does not
wait for the grades of 64 images, and the list reads itself again by itself. On the page an image is named by its repository and tag; the
digest a reference pins is a detail with a copy action (R-UI-283). While nothing is held the block keeps the plain list.

**Applied in the spec:** R-HELM-021, R-HELM-022, R-OCI-060; [ADR-938](../../decisions.md#adr-938--a-format-reads-the-texts-other-formats-documents-name-its-artifacts-by).

### Q-HELM-20980 · An index prepares its read decision before it reads its rows

Status: **Decided by the development agent on 2026-12-30** (package SRF-HELMROWS-1) — selected from the options below; it stands until the
owner objects. **Built:** `renderIndex` of [handlers_local.go](../../../internal/formats/helm/handlers_local.go), `Host.PathsDecision` of
[host.go](../../../internal/formathost/host.go), `Routing.RemoteRefusals` of [routing.go](../../../internal/repository/routing.go).

Context: an index is written from rows that arrive inside one transaction, and each batch of them is filtered by the caller. For a remote
the filter asks for the claims, which are read from the database where the replica does not hold them.

| Option | For | Against |
|---|---|---|
| (a) What the decision needs is read first, and each batch is decided in memory (chosen) | One connection per rendering; one snapshot, the order, the bytes and the `ETag` stay; one index is decided under one state of the claims | The contract gains `Host.PathsDecision` |
| (b) Collect the rows and decide after, as the virtual index does | No new method | A remote's index may hold 100,000 versions; R-HELM-006 keeps it at its bytes |
| (c) Write every row and cut the refused ones out after | No new method | A caller who reads three charts renders the whole index, and the cut must repair chart headings |
| (d) Read in pages, each in its own transaction | No long read | Two pages can be of two revisions |

**Choice:** (a). `PathsAllowed` is `PathsDecision` and one use of it, so there is one decision. **Applied in the spec:** R-HELM-006,
R-ARCH-008.

### Q-HELM-20981 · A remote's kept index is served by the charts its reader may read now

Status: **Decided by the development agent on 2026-12-30** (package SRF-HELMROWS-1) — selected from the options below; it stands until the
owner objects. **Built:** [claimed.go](../../../internal/formats/helm/claimed.go).

Context: a remote's rendition was keyed by the revision of its rows. A claim set by hand raises no revision, so a chart it covers stayed in
the kept index, and a `304` confirmed it, until the upstream's index changed. Its files were refused at once.

| Option | For | Against |
|---|---|---|
| (a) The names of the index's charts are kept beside it, decided again at a request, and the refused ones are part of the key and the `ETag` (chosen) | A validator changes only for an index that changed; a `304` needs no body, also where the index is too large to be kept | One decision per chart on every request, a `304` included: up to 100,000 at the bound of an upstream's index; not measured. A replica renders once per revision before its first `304` |
| (b) A digest of all Helm claims in the key | One small query | Every claim, also one no chart of the remote falls under, changes the validator, and each client loads the whole index again |
| (c) The claim lines of the virtual index (Q-HELM-35) | One way for both | An index too large to be kept has no lines, so its `304` costs a rendering each time |

**Choice:** (a). The refused names enter the key sealed with the installation's key
([Q-ARCH-88660](../architecture.md#q-arch-88660--the-fingerprint-of-a-read-set-is-made-with-a-key-of-the-installation)), as do the claim
answers a virtual index is validated by, so an `ETag` tells nobody which chart is missing. **Applied in the spec:** R-HELM-013.

### Q-HELM-31990 · A chart whose provenance file is refused is published, and the dialog takes another

Status: **Decided by the development agent** on 2026-12-31 (package SRF-HELMPROVRETRY-1) — selected from the options below; it stands until
the owner objects. R-HELM-011.

Context: the screen sends the archive, then its `.prov`. A chart version is published once, so the archive cannot be sent again.

| Option | For | Against |
|---|---|---|
| **(a) The upload has succeeded once the archive is stored; the dialog names the published chart, shows why its `.prov` is not stored and takes one `.prov` alone (chosen)** | What happened is said as it is; the signature is added where its loss is seen | A second method of the client and a third state of the dialog |
| (b) The `.prov` is checked before the archive is sent | One outcome | The server checks it against the archive it holds; the browser would need the check too |
| (c) The chart is deleted again when its `.prov` is refused | All or nothing | A version that existed for a moment stays taken: a published version is never published with other bytes |

**Choice:** (a). A cancel while the `.prov` goes ends the same way, without a reason. The dialog closes as published, by Escape too, so the
list behind it is read again. **Applied in the spec:** R-HELM-011. Code: `publish` and `publishProvenance` of
[helm-api.ts](../../../web/src/app/api/helm-api.ts), [helm-upload-dialog.ts](../../../web/src/app/features/repositories/content/helm-upload-dialog.ts).
Tests: `helm-api.spec.ts`, `helm-upload-dialog.spec.ts`, the render `repository-helm-upload`.

### Q-HELM-46060 · Under `require` a provenance file is held to the digest the index announces for its archive

Status: **Decided by the development agent on 2027-01-01** (package SRF-HELMPROVREQUIRE-1) — selected from the options below; it stands
until the owner objects. **Built:** `heldProvenance` of [remote_fill.go](../../../internal/formats/helm/remote_fill.go).

Context: `require` admits no file without an announced SHA-256. An index announces one for the archive and none for its provenance file.

| Option | For | Against |
|---|---|---|
| (a) Under `require` a provenance file is fetched, and stored only when it names, for its archive, the SHA-256 the index announces (chosen) | The file is held as strictly as its archive; an absent one is the upstream's 404; the policy's sentence stays true | One optional interface of the format contract (`FillBinder`) |
| (b) A provenance file is exempt from `require` | Small | A file held to nothing is stored under the strict policy |
| (c) `require` is not applicable to Helm | Small | Takes the policy from archives, for which it works |

**Choice:** (a). The index announces a digest for the archive alone. The provenance file names that digest in its signed text, so it can be
held to it. The signature itself is not verified here: that needs a key, which is the business of the signature gate and of the client.
Where the index names no digest for the archive, neither file is asked for, and the refusal says that the remote's policy decided. A
provenance file already stored is served as it is. Where the remote holds the archive, the provenance file is held to the stored archive's
SHA-256, and to the index's where it holds none. An archive takes the provenance file stored before it along as it is stored; a copy holds
it to the archive ([Q-HELM-900](#q-helm-900--a-copy-holds-the-provenance-file-it-brings-to-the-archive)). A refusal of a provenance file
that names another digest is not remembered, since a renewed index may announce that digest
([Q-REPO-744](../repositories-and-proxy.md#q-repo-744--a-replica-remembers-for-five-minutes-that-it-refused-a-file)). **Applied in the
spec:** R-HELM-013, R-HELM-023, H-3300, R-REPO-041, R-CUR-034. Tests: `TestR_HELM_013_RequireHoldsAProvenanceFile` and
`TestR_HELM_013_RequireHoldsAProvenanceFileToTheStoredArchive` of `internal/formats/helm`, `helmremote`.

### Q-HELM-15280 · The provenance file of a held chart the index dropped is asked for at its recorded address, and a copy without it says so

Status: **Decided by the development agent on 2027-01-02** (package SRF-PROVWITHDRAWN-1) — selected from the options below; it stands until
the owner objects. **Built:** `droppedFile` of [remote.go](../../../internal/formats/helm/remote.go), `heldArchive` of
[remote_fill.go](../../../internal/formats/helm/remote_fill.go), `sayUnknownProvenance` of [copy.go](../../../internal/formats/helm/copy.go).

Context: a remote stores a `.prov` only when a client asked for it, and it keeps the archive of a version its upstream's index leaves out.
Such an index names no address for the `.prov` any more, but the one it named before is still recorded: a fill removes no row of the URL map.
An upstream's 404 for a listed version says that the chart is unsigned; for a version its index dropped it says nothing of a signature.

| Option | For | Against |
|---|---|---|
| (a) A dropped chart without a `.prov` is not copied | Nothing arrives unsigned | The copy that rescues a dropped chart never works |
| (b) It is copied, and the copy says that the signature is not known; the `.prov` is not asked for | Small | A signature the upstream still has is lost, and `helm pull --verify` of a version the remote lists fails |
| (c) The `.prov` is asked for at the recorded address while the remote holds the archive; a copy that got none is made and says so (chosen) | The signature arrives wherever it exists; "not known" is said only where nobody can know | One request per held, dropped chart and 1800 s; a dropped chart is refused where the file is not asked or not answered, as a listed one |
| (d) As (c), with a confirmation in the request | The caller decides each time | A field and a dialog step for a rare case, and who may copy may upload the bare archive anyway |

**Choice:** (c). The request passes every check a listed chart's passes; what it drops is "the index names it now", which held nothing for a
file the index announces no digest for. The file is held to the stored archive instead. A failed fetch still refuses
([Q-HELM-41](#q-helm-41--a-copy-out-of-a-remote-fetches-the-provenance-file-first-and-refuses-the-version-when-it-cannot-learn-whether-one-exists));
the note stands only after the upstream's 404 or without an address, where no later copy learns more. A target with
`signatures.onlyVerified` serves a chart without a provenance file under no option.

**Revisit when:** charts are refused at remotes that are offline for good. **Applied in the spec:** R-HELM-012, R-HELM-013, Q-HELM-41,
R-REPO-043, R-REPO-029, R-STOR-019. Tests: `TestR_HELM_013_TheProvenanceFileOfAHeldArchiveIsAskedAfterTheIndexDroppedIt`,
`TestR_HELM_012_ACopyOfAChartItsUpstreamDroppedSaysThatItsSignatureIsNotKnown`, `helmremote`, the render `copy-helm-provenance`.

## What this does not cover

### H-3300 · A remote's archive whose index entry has no digest is stored unverified

Component: the remote's fill (R-HELM-013). Subject: an entry of an upstream index without `digest`, which Helm allows. Live since
HELM-4 for a remote whose upstream writes such entries. The archive is stored as the upstream sent it and its digest is Quader's; a client's later install checks against Quader's
index, which states the stored digest. What makes it real: a remote of a hand-made index without digests and an attacker between Quader
and its archive host, which TLS verification (R-REPO-039) already blocks. With `integrity.checksumPolicy: require` neither the archive nor
its provenance file is fetched for such an entry.

### H-3302 · A chart no claim covers is merged from every member

Component: the virtual merge (R-HELM-017). Subject: an internal chart in a local repository whose claim is missing, because it was
deleted or `autoClaim` is off, while a public chart of the same name exists upstream. Live since HELM-6. The merged index lists
the public versions too, and Helm installs the highest. What makes it real: a virtual repository over that local and a remote, and a
chart name someone published upstream. A manual claim of the name (R-REPO-023) closes it.

### H-3303 · A large local index is rendered whole after every change, on every replica

Component: the local index (R-HELM-006). Subject: a repository of many versions. Live since HELM-3. Each commit changes the
revision, and the first request after it on each replica, per endpoint, renders every version; an index above an eighth
of `cache.rendition_bytes` (32 MiB of the default 256 MiB) is rendered for every request. What makes it real: a repository of tens of
thousands of versions with frequent uploads.

The classic index of a local Conda channel (R-CONDA-010) is the same case for clients without shards. Such a request holds at most 32 MiB of
the index (Q-CONDA-1590), a `.zst` below the bound is still kept, and the shard index of the same channel is small and kept.

### H-3304 · An upstream index above 32 MiB that Helm's library did not write is refused whole

Component: the remote's fill (R-HELM-013, Q-HELM-3810). Subject: an index above 32 MiB in another form than `helm repo index` gives it
(JSON, YAML in flow style, an anchor one chart shares with another), or with more than 32 MiB for one chart; and any index above 128 MiB,
which Helm refuses too (above 100 MiB). Live since HELM-4 for such an upstream. Every chart of it is unreachable through Quader, its stored
archives excepted. What makes it real: a server that writes a very large index as JSON; none is known, and the largest public index
measured has 27.7 MB [V-live].

### H-3305 · A chart's dependencies are fetched from wherever they point

Component: the clients (R-HELM-019). Subject: `helm dependency update` of a chart whose `dependencies` name a repository outside Quader.
Live with the format. Helm fetches those archives from their own hosts, past every rule and scan of Quader; Quader rewrites no
`repository` URL (PKG-HELM-013, deferred). What makes it real: a chart whose dependency's repository is compromised. Pointing the
dependency at a virtual repository that has a remote of that repository closes it per chart. The address is the author's content (the
owner, 2026-12-15: "(a) Inhalt gehört dem Autor").

### H-3306 · Quader renders no template of a chart it serves

Component: the local and remote classes. Subject: the cluster a chart is installed into. Live for every chart. Helm
renders the templates and applies them with the installing user's rights; Quader scans the archive for malware (R-MAL-013) and reads no
manifest it would create. What makes it real: a malicious chart that the scanner's signatures do not know.

### H-3307 · Commits to one Helm repository wait on its index revision

Component: the local class (R-HELM-006, Q-HELM-5). Subject: concurrent uploads and deletes in one repository. Live since HELM-2.
Each commit raises the repository's revision in its transaction, so commits to one repository serialize on that row until each commits.
What makes it real: many pipelines publishing to one repository at the same second; an upload's transaction lasts milliseconds [I].

### H-3321 · A reader whose grant depends on the chart renders the whole index on every request

Component: the local, the remote and the virtual index (R-HELM-006, R-HELM-013, R-HELM-017, Q-HELM-30). Subject: a caller with path or
package patterns, a caller whose grants name charts alone (Q-HELM-43), and of a virtual repository a caller who does not read every member
whole. Live since HELM-3, for a virtual since HELM-6, for a caller of some charts since NAME-INDEX. Such a caller's index
is not kept in the rendition cache, so each request, a `304` included, reads every live row of every member and decides each archive's
path. What makes it real: CI jobs with narrow grants polling a repository of many versions.
