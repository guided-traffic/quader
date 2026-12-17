# Helm F3 · chart repositories in the local, remote and virtual class

> **State (2026-12-12):** specified; HELM-1, HELM-P2, HELM-2, HELM-3, HELM-7, HELM-4, HELM-5, HELM-6, HELM-9, HELM-8 and HELM-10 landed on 2026-12-12: F3 is built whole; HELM-P1 landed on 2026-12-12. Specified in this change:
> [formats/helm.md](../../spec/formats/helm.md) (R-HELM-001 to R-HELM-024, Q-HELM-1 to Q-HELM-25, H-3300 to H-3307) and the platform
> work F3 needs on the owning pages: Q-REPO-570 and R-REPO-043, the presets' rows of R-REPO-062
> ([repositories-and-proxy.md](../../spec/repositories-and-proxy.md)); Q-ARCH-1195 ([architecture.md](../../spec/architecture.md));
> Q-UI-2030 and Q-UI-2031 ([api-and-ui.md](../../spec/api-and-ui.md)); R-SIG-002's row ([signatures.md](../../spec/signatures.md));
> R-OCI-042's sentence on the index-based flavor ([oci.md](../../spec/formats/oci.md)). Eleven packages. No question for the owner is
> open. A package that lands is deleted here in the same commit.

Written by the development agent on 2026-12-12 against `main` at `738ca2454`. Marks: **[V]** read in this repository's code or a test's
record; **[V-live]** a run of Helm 4.3.3 or of the push plugin 0.11.1 against a local stub, a measurement on a workstation, or one request
to the upstream named, on 2026-12-12; **[I]** computed or inferred. Builder-days and the seconds of tests to come are estimates [I].

## F3 in one flow

An install through a virtual repository over a local and a remote of prometheus-community, and a publish through the same URL:

```mermaid
flowchart TB
  A["helm repo add quader …/helm-all --password-stdin<br/>helm repo update"] --> I["GET index.yaml on the virtual"]
  I --> CL{"a claim of the chart<br/>in the local member?"}
  CL -- "yes" --> LR["the local's rows only"]
  CL -- "no" --> MG["per version, the first member's entry (HELM-6)"]
  MG --> LR & RR["the remote's rows, parsed once from<br/>the upstream index (HELM-4), fresh 600 s"]
  LR & RR --> W["streaming writer, relative URLs,<br/>contextPath, a rendition per revision (HELM-1, HELM-3)"]
  W --> X["helm install quader/kube-state-metrics"]
  X --> MAP{"URL map row of<br/>charts/…/….tgz?"}
  MAP -- "yes" --> GH["github.com release asset,<br/>SHA-256 of the entry checked"]
  MAP -- "no (an old index after a purge)" --> DOC["fill index.yaml first, read the map again (HELM-P1)"]
  P["helm cm-push mychart-0.1.0.tgz quader"] --> UP["POST …/helm-all/api/charts<br/>(contextPath of the cached index)"]
  UP --> DT["the deploy target: Chart.yaml checked,<br/>a version once, the revision raised (HELM-2, HELM-6)"]
```

## The platform, today and what F3 needs

| Topic | Today [V] | What F3 needs | The smallest change | Specified (package) |
|---|---|---|---|---|
| An artifact named by a document | `DocumentNamedArtifacts.NamedByDocument(path) bool`; `documentFirst` fills the package's document (`PackageDocumentPath`) of [engine.go](../../../internal/proxy/engine.go); `recordMappings` of [metadata.go](../../../internal/proxy/metadata.go) keeps rows of the fetched package only and deletes a row equal to the derived address | one `index.yaml` names every chart's archive, two of the four presets of 2026-12-12 on github.com [V-live]; the format has no package document (as Debian) | `NamingDocument(path) (doc, ok)`; the engine fills that document; a repository's document records the rows it names; such rows are kept; PyPI's adapter returns its project page | R-REPO-043, Q-REPO-570 (HELM-P1) |
| A chart archive's reader | `internal/formats/oci/chart` read README and `values.yaml`, bounded (since HELM-P2 the leaf [chartarchive.go](../../../internal/formats/chartarchive/chartarchive.go)); a format imports no sibling ([imports.go](../../../internal/archtest/imports.go)) | the same walk and `Chart.yaml`, `requirements.yaml` | the walk moves to a leaf `internal/formats/chartarchive` both formats import | Q-ARCH-1195 (HELM-P2) |
| A repository-wide rendering | the rendition cache keys a package's `rev_seq` (`RenditionKey` of [host.go](../../../internal/formats/host.go); `packages.rev_seq` of [00002_storage_core.sql](../../../internal/meta/postgres/migrations/00002_storage_core.sql)); no revision per repository | one index per repository, current on every replica after every commit | none in the platform: a revision row in the format's own table, raised in its hooks; a restore raises it as every column named `revision` | R-HELM-006 (HELM-2, HELM-3) |
| A large upstream document | `MaxDocumentBytes` and `proxy.max_metadata_bytes` (256 MiB) ([formats.go](../../../internal/formats/formats.go), [outbound.go](../../../internal/config/outbound.go)); `workmem.Charge` ([workmem.go](../../../internal/workmem/workmem.go)) | indexes of 2 to 28 MB [V-live] whose parse allocates about 16 bytes per byte [V-live] | none: the format's 32 MiB and its charge before the parse | R-HELM-013, Q-HELM-14 (HELM-4) |
| The shadowing check without a package document | `NameServer` of the remote adapter ([remote.go](../../../internal/formats/remote.go)), Debian's | the index rows answer | none | R-HELM-015 (HELM-5) |
| The Kubernetes runtime | `runtimeeol` judges `kubernetes` by Helm's constraint forms ([runtimeeol.go](../../../internal/vuln/runtimeeol/runtimeeol.go)); `declarations` of [runtimes.go](../../../internal/packages/runtimes/runtimes.go) names ansible, npm, nuget, pypi | `kubeVersion` of a chart version graded | a row `"helm"` there and in [runtimes_test.go](../../../internal/formats/all/runtimes_test.go) | R-HELM-022 (HELM-7) |
| Helm's versions | `github.com/Masterminds/semver/v3` v3.2.0 indirect in [go.mod](../../../go.mod); npm's `semver` leaf is npm's | Helm's order and constraints exactly | a direct requirement at its newest release, one version in `go.mod` | R-HELM-004, Q-HELM-4 (HELM-1) |
| Errors | `catalog.ShapeNPM`, `{"error": …}` ([bastion.go](../../../internal/formats/catalog/bastion.go)) | the push plugin prints it | none | R-HELM-002, Q-HELM-22 (HELM-2) |
| Provenance | the OpenPGP verifier reads cleartext (Debian's `InRelease`), `SignatureLocatorCleartext` ([signatures.go](../../../internal/formats/signatures.go)) | a `.prov` checked and shown | none: the format's declaration and detector | R-HELM-023 (HELM-3) |
| A chart's page | the blocks of an OCI chart (`chartOf` of `web/src/app/views/packages/image-facts.ts`, `package-version-view.html`) | the same for a Helm version | the view data in the same shape | Q-UI-2030 (HELM-8) |
| The format list and the legs | eleven formats in [all.go](../../../internal/formats/all/all.go); `FORMATS` of [e2e-legs.sh](../../../.github/scripts/e2e-legs.sh) names eight legs; every e2e leg installs Helm (`azure/setup-helm`, `HELM_VERSION` of [versions.env](../../../tools/versions.env)) | `helm` and its leg | rows; no client image | R-HELM-001, R-HELM-024 (HELM-2, HELM-9) |

**Where FULL.md, the catalog and the spec differ from the code** (FULL.md is the orchestrator's to correct; the spec is corrected in this change):

| FULL.md, the catalog or the spec said | Read on 2026-12-12 | Verdict |
|---|---|---|
| FULL.md F3: "E2E: `helm repo add`, `helm push`, `helm install`" | `helm push` speaks only OCI [V-doc]; no Helm command uploads to a chart repository | corrected: the push plugin's `helm cm-push`, against ChartMuseum's API (Q-HELM-9, Q-HELM-25) |
| Catalog PKG-HELM-001: one Helm format with two flavors, OCI the default, a switch per repository | the OCI flavor is the built format `oci` (R-OCI-042) [V] | two formats; the creation flow points to OCI (Q-HELM-1, Q-UI-2031) |
| Catalog PKG-HELM-002: Helm 2.9 or later | Helm 2 ended in 2020 and reads no relative URL | Helm 3 and 4 (R-HELM-019) |
| Catalog PKG-HELM-004, 009: a `PUT` to any path; a setting against duplicate paths | — | ChartMuseum's API and `/files/` at one canonical path per version (Q-HELM-2, Q-HELM-9) |
| Catalog PKG-HELM-005 to 007: an index calculated synchronously or not, and operations that recalculate it in whole or in part | an index rendered from rows per revision is never stale | dropped (Q-HELM-5) |
| Catalog PKG-HELM-008: relative URLs behind a flag | Helm 3 resolves them [V-live]; credentials stay on the repository's host | always relative (Q-HELM-6) |
| Catalog PKG-HELM-010: name, version and SemVer checks behind a setting, `403` | — | always, `400` and `409` (Q-HELM-10, Q-HELM-11) |
| Catalog PKG-HELM-012: a charts base URL per remote | each entry names its own URL; two hosts in one index [V-live] | the entry's URL and `extraHosts` (Q-HELM-13) |
| Catalog PKG-HELM-014: a merged index per permission set, a wait of six minutes | the core's merge per members' revisions [V] | kept per revisions and the caller's compiled read; no wait setting (R-HELM-017) |
| Catalog PKG-HELM-023: a companion CLI | — | no wrapper (R-HELM-019) |
| Catalog PKG-HELM-025: charts not scanned | every stored file is scanned for malware [V] | malware scan, the Kubernetes runtime, images named (R-HELM-022) |
| R-OCI-042: "There is no Helm repository format (no `index.yaml`)" | F3 specifies one | corrected in this change |

## Packages

| ID | Content | Requirements | Files | Tests: tier, data, seconds [I] | Builder-days [I] | Depends on |
|---|---|---|---|---|---|---|
| HELM-P1 | `NamingDocument` in place of `NamedByDocument` (formats and proxy), `documentFirst` fills the named document, `recordMappings` takes the rows a repository's document names and keeps a row equal to the derived address; PyPI's adapter returns its project page; R-ARCH-008's row; `contract.txt` | R-REPO-043, Q-REPO-570 | `internal/proxy/{engine,metadata,types}.go`, `internal/formats/remote.go`, `internal/formathost/remote.go`, `internal/formats/pypi/remote.go`, `internal/proxy/proxytest/`, `internal/formats/testdata/contract.txt`, `docs/spec/architecture.md` | unit (`proxy`, the test adapter): a repository document naming two packages' archives, one asked before the document, a row equal to the derived address kept, about 0.5 s | 1 | PY-4 (the one implementer, in work) |
| HELM-2 | The format with the class local: descriptor, routes, ChartMuseum's upload API and `/files/` (`RawDeployer`), the checks, a version once and its tombstone, the store and its migration (versions' facts, the revision, tombstones), the commit hook, `ScreenPublisher`; R-ARCH-005's and R-API-079's rows; from HELM-P2's report: an upload reads `chartarchive.Read(…, ChartYAML|Requirements)` and answers `400` when `ChartYAML` is nil; `helm/chart` takes the leaf's `MaxChartYAML` and `MaxRequirementsYAML` instead of its own, and its package comment loses "a v1 chart's" (Helm reads `requirements.yaml` for every apiVersion); the migration is `00249` | R-HELM-001, R-HELM-002, R-HELM-005, R-HELM-009 to R-HELM-011 | `internal/formats/helm/{format,routes,upload,store,hooks}.go`, `internal/formats/helm/rows/`, `internal/formatdata/helm/store.go`, a migration `<n>_helm.sql`, `internal/formats/all/all.go`, `test/integration/helmlocal/` | kit `TestR_HELM_001_Conformance`; integration `helmlocal` (the plugin's request replayed, raw body, `409`s), archives of 300 to 600 bytes built in the test, about 4 s | 2.5 | HELM-1, HELM-P2 |
| HELM-3 | The local index with its rendition and revision, archives and `.prov` served, `DELETE api/charts/…`, the cascade and the restore, the signature declaration and detector, the Bastion facts; R-SIG-044's, R-SIG-063's and R-MAL-016's rows; from HELM-1's report: the store returns the rows in the index's order and feeds them to `index.Writer`, `index.Write` and `index.Sort` only for small sets (`Sort` copies the entries and parses every version, about 24 MB at 30,000); from HELM-2's report: an archive is served already (the kit's checks 21 and 25 need a read) and the restore hook is built, so what is left is the index, `.prov`, `api/prov`, the delete and its cascade, which answer `501` until then | R-HELM-006 to R-HELM-008, R-HELM-012, R-HELM-023 | `internal/formats/helm/{handlers_local,signatures,bastion}.go`, `test/integration/helmlocal/`, `test/integration/helmlocal/testdata/` (the archive of 307 bytes, its `.prov` of 559 bytes, a public key) | kit checks 12, 18, 19, 21, 25; integration `helmlocal` (index, headers, filter, `304`, `.prov`), about 3 s | 2 | HELM-2 |
| HELM-4 | The remote: the request, the bounded parse with its charge, the rows of the entries that changed, the URL map rows of archives and `.prov`, the expected digests, the remote's rendered index, `OnFill`'s rows, the purge of the format's rows; the classes remote and virtual and every descriptor field they need; the counting stub; from HELM-P1's report: `NamingDocument` names `index.yaml` for every archive and `.prov`, a refresh writes and updates the URL map's rows but deletes none (the purge removes the rows an index dropped), each recorded row is one statement in the fill's transaction (write only the entries that changed), `ContractVersion` is 24 | R-HELM-013 | `internal/formats/helm/{remote,format}.go`, a migration `<n>_helm_remote.sql`, `internal/backup/fixup/helm.go`, `test/helmstub/` on `test/stubkit`, `test/integration/helmremote/` | unit: the parse of fixtures of a few hundred bytes and of a 32 MiB plus one byte bound; integration `helmremote`, archives of 300 bytes on two host names, about 6 s | 2.5 | HELM-3, HELM-P1 |
| HELM-5 | The presets and their well-known repositories, the probe, the hint, the catalogue and `VersionProbe`, `NameServer`, delivery rules, the mirror; R-REPO-065's, R-REPO-066's and R-OPS-049's rows; from HELM-4's report: the probe of an archive, the catalogue's `Lookup` and `VersionProbe`, the delivery rules on the index and archives and the rows of R-REPO-065 and R-OPS-049 are built (the remote class needs them to register), so what is left is the presets, the connection test's hint, `Search`, `NameServer`, the shadowing check and the account, the mirror; the cache view lists every row of a remote's index, not only the cached archives (filter it); two concurrent fills can leave the older index's address in the URL map for an archive (the digest still holds, a `502` until the next fill): fix it or record it as a gap | R-HELM-014 to R-HELM-016 | `internal/formats/helm/{catalogue,hint,names_server,mirror}.go`, `test/integration/helmremote/`, `docs/spec/repositories-and-proxy.md`, `docs/spec/operations-and-observability.md` | unit: the hint, about 0.2 s; kit checks 19 and 22; integration `helmremote` (a rule, the shadowing check, a mirror pass), about 2 s | 2 | HELM-4 |
| HELM-6 | The virtual: the merge by version from rows, claims first, the restricted caller, `contextPath`, the deploy target's upload; from HELM-4's report: the descriptor fields of both classes are set, the virtual class is listed once its adapter exists in `virtual.go`; from HELM-5's report: the shadowing check's subtest in `helmremote` uses a virtual written as a raw row, which keeps passing once the class registers (or moves to `helmvirtual`) | R-HELM-017, R-HELM-018 | `internal/formats/helm/virtual.go`, `test/integration/helmvirtual/` | unit: the merge over fakes, 0.2 s; integration `helmvirtual`, the stub and a local, about 4 s | 1.5 | HELM-4 |
| HELM-7 | The view in the OCI chart's shape, the extractors `Runtimes` and `Dependencies`, the runtimes row, `DependencyRanges`, `VersionLiner`, `Deprecator`, the images annotation | R-HELM-012 (the deprecation), R-HELM-022 | `internal/formats/helm/{view,dependencies,cleanup,deprecation}.go`, `internal/formatdata/helm/facts.go`, `internal/packages/runtimes/runtimes.go`, `internal/formats/all/runtimes_test.go` | unit (`formatdata/helm`, `helm`): `kubeVersion` forms, dependencies, the kit's ranges and lines, about 1 s | 1.5 | HELM-2 |
| HELM-8 | The screens and the setup: the snippets of `helm`, `helm-push` and `curl` for three classes, the guide, the clients in the web's list, the creation flows with the presets and the line to OCI, the version page's blocks with **Images** and **Provenance**, the upload on the screen, the renders and the manual's shot; from HELM-2's report: `ScreenPublish` returns no path, so the screen's upload computes the archive's canonical path; a render budget for `helm`; the final icon in place of the placeholder "H"; the dependencies view; the sentence that a chart's archive is not scanned; from HELM-3's report: R-MAL-016's Helm row says `helm` prints the status line of a `403` or `503`, which comes from the format's error shape and was not run with Helm (HELM-9's set confirms it); from HELM-7's report: `chartOf` in `web/src/app/views/packages/image-facts.ts` reads the top-level `metadata.chart` for `kind: helm-chart`, and Helm's deprecation dialog has no message field (the format carries the flag alone); from HELM-5's report (Q-HELM-33): switch on the connection test's hint and the remote's search in the same change as their sentences (the codes `helm_index_expected` and `helm_index_unreadable` as `Hint*` constants in `probe_hint.go` with `ProbeHint`, a search hint in `discover` and the API's enum, `Search` and `CatalogueCaps` switched over and `NoSearch` dropped, `PROPER_NAMES` of the presets in `web/src/app/core/upstream-project.ts`) | R-HELM-011 (the screen), R-HELM-020, R-HELM-021, Q-UI-2030, Q-UI-2031 | `internal/formats/helm/setup.go`, `internal/formats/helm/guide/`, `web/src/app/features/setup/clients.ts`, `web/src/app/shared/per-format.ts`, `web/src/app/features/repositories/` (creation), `web/src/app/views/packages/` (the chart blocks), `docs/manual/` | unit (`helm`): every snippet, 0.2 s; web unit (the chart blocks over both formats' data), under 1 s; renders `helm-*` and `setup-helm-*`, about 10 tests | 2 | HELM-7, HELM-5; PY-7 (the same web files) |
| HELM-9 | The e2e set `helm`: the stub in the cluster, the plugin pinned (`HELM_PUSH_VERSION`, kept current by Renovate), the three cases, the leg's paths, `e2e-helm`, the nightly's `format-helm`, test-cost.md's section | R-HELM-019, R-HELM-024 | `test/e2e/helm_test.go`, `deploy/dev/helmstub.yaml`, `deploy/dev/e2e.sh`, `tools/versions.env`, `renovate.json`, `.github/scripts/e2e-legs.sh`, `.github/workflows/release.yml`, `.github/workflows/performance.yml`, `internal/tools/ciworkflows/`, `docs/developer/test-cost.md` | e2e, three cases, two charts of a few hundred bytes and the `.prov` fixture (from HELM-3's report: `helm`, `helm cm-push`, `--verify` and `helm verify` against the served index and `.prov` were run by no test before this set, and R-MAL-016's line of what `helm` prints on a `403` or `503` is confirmed here; from HELM-6's report: `helmvirtual` publishes the local member's first versions before the members join, a workaround for the `NameServer` HELM-5 landed with it, so an upload of a chart's first version through the virtual can be one step of that area); the step about 40 s, the leg about 8 runner-minutes | 1.5 | HELM-5, HELM-6 |
| HELM-10 | From HELM-9's report: (a) a deploy-only user's first push through a virtual whose remote member's index was never read is answered `503 shadow_check_unavailable` until the remote's background fill ends: the remote's index fill is queued when it joins a virtual (or when the shadowing check finds it unread), so the first push waits for one fill, not for the next schedule; (b) `internal/openpgp` is classed as Debian's alone in `.github/scripts/e2e-legs.sh`, though Helm's provenance, Terraform, the repositories and the signature anchors import it: a change there starts only `e2e (deb)`; it becomes shared code (the npm reference leg) and the stale comment at its line is corrected; from HELM-8's report: (c) Helm's logo: the terms of its mark are read (the CNCF's artwork and the Linux Foundation's trademark usage, as for OCI's icon, H-877) and, if they allow it, the icon switches to the original in `FORMAT_ICONS` with its line in Q-UI-225's permission table and `NOTICE.txt`, else Helm joins that table as not allowed; (d) the Artifact block of a signed version says "Archive size", since the facts line counts the archive with its `.prov` | R-HELM-015 (the shadowing check), R-HELM-018 (an upload through a virtual), R-REPO-048, R-HELM-021, Q-UI-225 | `internal/formats/helm/` (the virtual's and the remote's hooks), `test/integration/helmvirtual/`, `.github/scripts/e2e-legs.sh`, `internal/tools/ciworkflows/`, `web/src/app/shared/format-icon.ts`, `web/public/formats/`, the version page's Artifact block | integration `helmvirtual`, a deploy-only push through a virtual over an unread remote, about 1 s; unit, the leg's classification of one `internal/openpgp` path, milliseconds; the icon's and the label's unit cases and one render pass of Helm's screens | 1 | HELM-9, HELM-8 |

F3: 19.5 builder-days [I]. At most four builders, and no two at once in the same file:

| Builder | Days 1 to 6.5 | Then |
|---|---|---|
| 1 | HELM-1 (days 0 to 2, landed on 2026-12-12), HELM-2 (2 to 4.5, landed on 2026-12-12), HELM-3 (4.5 to 6.5, landed on 2026-12-12) | — |
| 2 | HELM-P2 (0 to 1, landed on 2026-12-12), HELM-P1 (one day, landed on 2026-12-12), HELM-7 (4.5 to 6, landed on 2026-12-12) | HELM-8 (9 to 11, after HELM-5 and PY-7, landed on 2026-12-12) |
| 3 | — | HELM-4 (6.5 to 9, landed on 2026-12-12), HELM-6 (9 to 10.5, landed on 2026-12-12) |
| 4 | — | HELM-5 (9 to 11, landed on 2026-12-12), HELM-9 (11 to 12.5, landed on 2026-12-12), then HELM-10 (landed on 2026-12-12) |

The longest chain is HELM-1 → HELM-2 → HELM-3 → HELM-4 → HELM-5 → HELM-9, about 12.5 days. HELM-3 and HELM-7 run side by side in
files of their own: HELM-7's methods live in new files, and the descriptor fields of the classes remote and virtual are HELM-4's alone,
so HELM-5 and HELM-6 touch no `format.go`. HELM-P1 and HELM-P2 name no format: HELM-P1 holds the proxy's test adapter, HELM-P2 the archive
fixtures of the OCI chart view, and neither runs in a format's leg.

## The tests and what they cost in CI

Each behaviour once, at the cheapest tier (R-HELM-024). Against [test-cost.md §17](../../developer/test-cost.md#17-what-a-format-costs-per-tier-2026-12-09)
(the means of five formats [V]); F3's numbers are estimates [I] that the packages replace by measured ones in §17's Helm column.

| Tier | F3 [I] | Mean of §17 [V] | What every push gains [I] |
|---|---:|---:|---|
| Unit, package seconds | about 5 (the format about 4, HELM-P1 and HELM-P2 about 1) | 88 | about 1 s of the unit job's wall time |
| Kit | 0.1 | 0.5 | under 1 s |
| Integration, package seconds | about 19: `helmlocal` 7, `helmremote` 8 with the mirror, `helmvirtual` 4 | 200 | about 19 s over the shards the areas go into |
| e2e leg, minutes | about 8: the step about 40 s, `make dev-up` the rest, as the legs of Hugging Face and Ollama (7.2 to 8.7 minutes on `main` [V], §29, §33) | 18 | 0 on a push that does not change Helm's own files; about 8 runner-minutes on one that does |
| Client image | none: Helm is on the runner for the stack's install [V]; the plugin's archive about 10.7 MB [V-live] | — | 0 |
| Renders, tests / runner-minutes | about 10 / 2 | 76 / 13 | at most the selection's pairs on a push that does not change the screens |
| Manual screenshots, bytes | about 90,000 (one pair) | 111,186 | — |
| Nightly set, minutes | about 8 (`format-helm`) | 18 | 0 |

- **What each e2e case shows that no cheaper tier does**: Helm's own reading of Quader's index (its strict loader, the relative URLs, the
  digest it keys its cache by, `--password-stdin`, the credential kept on the repository's host, the anonymous `401`) through a virtual
  repository over a local and a remote whose archive lives on a second host, and `--verify` with a `.prov`; the push plugin's reading of
  `contextPath` from its cached index and its chunked multipart form; `helm dependency update` choosing the stored credentials by the
  dependency's URL. The classes, the merge, the digests, the tombstone and the bounds are the integration areas', with the requests as the
  clients send them.
- **No size.** Payloads are archives of 300 to 600 bytes built at test time and a committed `.prov` fixture of 559 bytes; the bound of
  32 MiB is a unit case of the parse's limit reader, not data.

**With 25 formats.** F3 adds constants and nothing per other format: three integration areas of about 19 s, about 5 unit seconds, one leg
of about 8 runner-minutes that only Helm's own paths start, and about 8 minutes in a lane of the nightly. Under the structure §4.4 measured
(every push starting every format's leg) a mean format cost about 28.5 runner-minutes per push and 25 formats 939 [V]; under the owner's
rule of 2026-11-20 a push of shared code runs npm's leg alone, so Helm adds 0 to such a push and about 8 to its own. Thirteen more formats
of this shape add about 105 nightly minutes, about 35 per lane over three lanes [I]; lane 2 stood at 150 to 159 minutes after Ollama, below
lane 1's 260 [V, §33]. HELM-P1's case runs once with the test adapter, whatever the number of formats.

## Screens

By the owner's "simple by default" (R-UI-067): **New Helm repository** offers local, remote and virtual, with one line under the title
that sends charts at an `oci://` address to **New OCI repository** (Q-UI-2031). The remote's plain path is the key, **Upstream URL** (the
default preset's URL in the field; **Prometheus Community**, **Jetstack (cert-manager)**, **Argo** and **Grafana** as one-click choices),
**Authentication** at None and **Test connection**, whose hint names the folder of `index.yaml` when the URL is a site. The virtual's is
the key, **Members** and **Deploy target**. A version's page shows the OCI chart's blocks (Q-UI-2030): **Chart**, **Maintainers**, the
dependencies, the README first, **Values**, and **Images** and **Provenance**; the digest stands in the details (R-UI-283). Rendered
before landing in both schemes, wide and narrow, with a version of README, values, three dependencies and two images, a deprecated
version and the three creation flows (hard rule 11).

## Questions for the owner

None open. How large an upstream index a remote reads is the development agent's choice by rules.md §5 (open questions are decided
by the agent; this one changes nothing the owner chose and needs no act of his): 32 MiB, the parse charged to the replica's memory guard
([Q-HELM-14](../../spec/formats/helm.md#q-helm-14--a-remote-reads-an-index-of-at-most-32-mib-its-parse-charged-to-the-memory-guard), H-3304).
Measured indexes: prometheus-community 6.9 MB, grafana 4.1 MB, argo 1.7 MB, Bitnami 27.7 MB [V-live]; the parse holds about 16 bytes of
memory per byte of index [V-live], about 530 MiB of a 2 GiB replica for about a second, once per upstream change.
