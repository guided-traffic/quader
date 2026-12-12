# PyPI F2 · the local, remote and virtual class

> **State (2026-12-12):** in work since 2026-12-12: PY-1, PY-P1. Specified in this change: [formats/pypi.md](../../spec/formats/pypi.md) (R-PYPI-001 to
> R-PYPI-025, Q-PYPI-1 to Q-PYPI-21, H-3250 to H-3253) and the platform work F2 needs on the owning pages: Q-REPO-552 and R-REPO-043, the
> preset's row of R-REPO-062 ([repositories-and-proxy.md](../../spec/repositories-and-proxy.md)); Q-ARCH-1178
> ([architecture.md](../../spec/architecture.md)); Q-UI-2016, Q-UI-2017 and R-API-085 ([api-and-ui.md](../../spec/api-and-ui.md));
> ADR-416 ([decisions.md](../../decisions.md)). Twelve packages, two in work. One question for the owner is open. A package that lands is
> deleted here in the same commit.

Written by the development agent on 2026-12-12 against `main` at `b476004d3`. Marks: **[V]** read in this repository's code or a test's
record; **[V-live]** one request to pypi.org or files.pythonhosted.org on 2026-12-12; **[I]** computed or inferred. Builder-days and the
seconds of tests to come are estimates [I].

## F2 in one flow

An install through a virtual repository over a local and a pypi.org remote, and a publish through the same URL:

```mermaid
flowchart TB
  P["uv pip install six --index-url …/pypi-all/simple/"] --> V["GET simple/six/ on the virtual<br/>Accept: v1+json first"]
  V --> CL{"a claim of six<br/>in the local member?"}
  CL -- "yes" --> L["local's rows only (PY-3)"]
  CL -- "no" --> M["merge by file name, first member wins<br/>(PY-5)"]
  M --> L2["local's rows"] & R["remote's stored page,<br/>fresh 600 s (PY-4)"]
  R -- "stale or missing" --> U["pypi.org/simple/six/<br/>stored as it came"]
  L & M --> PG["one model → JSON 1.1 or HTML,<br/>URLs ../../packages/six/&lt;file&gt;#sha256 (PY-3)"]
  PG --> F["GET packages/six/&lt;wheel&gt;.metadata, then the wheel"]
  F --> MAP{"URL map row?"}
  MAP -- yes --> FH["files.pythonhosted.org,<br/>SHA-256 of the page checked"]
  MAP -- "no (a lock file first)" --> DOC["fill simple/six/ first, read the map again (PY-P1)"]
  T["twine upload --repository-url …/pypi-all/"] --> DT["the deploy target's upload:<br/>digests, names, METADATA, once per file name (PY-2, PY-5)"]
```

## The platform, today and what F2 needs

| Topic | Today [V] | What F2 needs | The smallest change | Specified (package) |
|---|---|---|---|---|
| A file's upstream address | the engine takes the format's derived request and replaces its URL by the URL map's row when there is one (`buildRequest` of [fetch.go](../../../internal/proxy/fetch.go), `upstreamURL` of [store.go](../../../internal/proxy/store.go)); a package's document is filled first only for a package marked gone (`goneGate` of [engine.go](../../../internal/proxy/engine.go)) | pypi.org's files live at hashed paths [V-live]: a file asked before its page (a `uv.lock`) has no derivable address | an optional interface `DocumentNamedArtifacts` on the remote adapter; with no map row the engine fills `PackageDocumentPath` first and reads the map again | R-REPO-043, Q-REPO-552, Q-ARCH-1178, ADR-416 (PY-P1) |
| A yanked version | `ViewData` has `Deprecation` and `Unlisted` ([view.go](../../../internal/formats/view.go)); one operation sets a deprecation through `Deprecator` ([deprecation.go](../../../internal/formats/deprecation.go), [deprecation_api.go](../../../internal/api/v1/deprecation_api.go)) | PEP 592's yank: found, installed only by an exact pin, with a reason; no upload-API action | `Yanker`, `ViewData.Yanked`, one operation beside the deprecation's, the mark **Yanked** and the act | R-API-085, Q-UI-2016, Q-ARCH-1178 (PY-P2 the API, PY-P3 the screens) |
| A fetch of a version | `FetchAnyFile` counts every file item linked to the version (`package_view.sql` of [queries](../../../internal/meta/postgres/queries/package_view.sql)) | a wheel's `.metadata` is read by resolvers and is no download | none: the companion is an item not linked to the version, removed and restored with its wheel (`ItemsEvent.Cascade`, `ItemsRestorer` of [hooks.go](../../../internal/formats/hooks.go)); NuGet's `.nuspec` is written the same way (`commitNuspec`) | R-PYPI-008 (PY-2, PY-3) |
| The upload URL | `qname.ParseAddress` gives the rest `""` for the repository URL with and without its slash ([address.go](../../../internal/qname/address.go)) | Twine posts to the URL as configured and follows no redirect | none | R-PYPI-002 (PY-2) |
| `__token__` as the user name | the authentication stage takes Basic with any user name (`stage.go` of [internal/auth](../../../internal/auth/stage.go)) | every client's token convention | none | R-PYPI-020 |
| The connection test | an empty `ProbePath` asks the URL itself; the probe reads at most 64 KiB (`maxProbeBody` of [probe.go](../../../internal/proxy/upstream/probe.go)); `ProbeHinter` reads the answer ([remote.go](../../../internal/formats/remote.go)) | pypi.org's project list is 47 MB [V-live]; a person types `https://pypi.org/` | none: the format's hint | R-PYPI-014 (PY-4) |
| PEP 440 | no PEP 440 library in `go.mod`; Ansible Galaxy's specifier judges release segments only ([specifier.go](../../../internal/formats/ansible/version/specifier.go)) and a format may import no sibling ([imports.go](../../../internal/archtest/imports.go)) | full versions (epochs, pre, post, dev, local) and specifier sets | a leaf `internal/formats/pypi/pep440` that `runtimeeol` may import | R-PYPI-004 (PY-1) |
| The Python runtime | `runtimeeol` knows `nodejs`, `dotnet`, `dotnetfx`, `ansible-core`, `kubernetes`, `debian`, `ubuntu` ([runtimeeol.go](../../../internal/vuln/runtimeeol/runtimeeol.go)); the format rows of [runtimes_test.go](../../../internal/formats/all/runtimes_test.go) | `Requires-Python` graded | the product `python`, one verdict case, the row `"pypi": {runtimeeol.ProductPython}` | R-VULN-056, R-PYPI-023 (PY-6) |
| Digests of an upload | `Digests{SHA256, SHA512, SHA1, MD5}` and `IngestOptions.Expect` ([hooks.go](../../../internal/formats/hooks.go)) | the form's `sha256_digest` and `md5_digest` checked | none; BLAKE2b-256 is not checked (Q-PYPI-5) | R-PYPI-009 (PY-2) |
| Errors and the Bastion | `catalog.ShapeText` is one line of `text/plain` ([bastion.go](../../../internal/formats/catalog/bastion.go)) | the four clients print it | none | R-PYPI-002, R-PYPI-024 (PY-3) |
| The virtual merge and the shadowing check | `VirtualAdapter` with `Merge`; `PackageDocumentPath` for R-REPO-048 ([virtual.go](../../../internal/formathost/virtual.go)) | a page merged by file name; the check on `simple/<project>/` | none | R-PYPI-015, R-PYPI-017 (PY-4, PY-5) |
| The format list | ten formats in [all.go](../../../internal/formats/all/all.go); `FORMATS` of [e2e-legs.sh](../../../.github/scripts/e2e-legs.sh) names eight legs | `pypi` and its leg | rows | R-PYPI-001, R-PYPI-025 (PY-2, PY-9) |

**Where FULL.md, the catalog and the spec differ from the code** (FULL.md is the orchestrator's to correct; the spec is corrected in this change):

| FULL.md, the catalog or the spec said | Read on 2026-12-12 | Verdict |
|---|---|---|
| FULL.md F2: "E2E: install and publish with pip, Twine, Poetry and uv through local, remote and virtual" | four clients by three classes are twelve runs, and the classes' behaviour is the same for every client | corrected: four cases, one per client's difference (Q-PYPI-21); the classes in process |
| Catalog PKG-PYPI-003: names that differ in `.` and `_` are two projects | pip, uv and pypi.org normalize by PEP 503 [V-live: `simple/Six/` → `simple/six/`] | corrected: one project (Q-PYPI-2) |
| Catalog PKG-PYPI-017 and 018: a registry URL, an index suffix `simple`, scoped paths; a metadata period of 7200 s | pypi.org sends `max-age=600` [V-live]; PyTorch's index has no suffix | corrected: the URL is the index URL; 600 s (Q-PYPI-10, Q-PYPI-12) |
| Catalog PKG-PYPI-009 and 010: two instance switches, off by default, comparing literally | pip skips a file whose name disagrees with its project | corrected: always checked, normalized (Q-PYPI-7) |
| Catalog PKG-PYPI-014: an operation that recalculates the index | a page computed from the rows at each request needs none | dropped (R-PYPI-006) |
| Catalog PKG-PYPI-019: "JSON answers only when every member can produce JSON" | Quader renders both forms from one model | dropped (Q-PYPI-4) |
| Catalog PKG-PYPI-015 and 020: the JSON API, `pip search` | no installer reads the JSON API; pypi.org's XML-RPC search is disabled | deferred (the page's Deferred table) |
| Catalog PKG-PYPI-027: a companion CLI wrapper | — | no wrapper; the hashes are in the pages and lock files (R-PYPI-022) |
| R-REPO-066: "today seventeen" preset repositories | the count follows the registered formats | unchanged until PY-4 registers the preset |

## Packages

| ID | Content | Requirements | Files | Tests: tier, data, seconds [I] | Builder-days [I] | Depends on |
|---|---|---|---|---|---|---|
| PY-P1 | Artifacts named by their document: `DocumentNamedArtifacts`, the engine's document-first fill, the contract's rise, the fixture format's case, R-ARCH-008's row | R-REPO-043, Q-REPO-552, Q-ARCH-1178, ADR-416 | `internal/formats/remote.go`, `internal/formats/formats.go` (`CapabilitiesOf`), `internal/formats/testdata/contract.txt`, `internal/proxy/fetch.go`, `internal/proxy/engine.go`, `internal/formathost/remote.go`, `internal/formats/formattest/testformat/`, `docs/spec/architecture.md` | unit (`internal/proxy`, a fake adapter): no map row → the document, then the file; still none → `404` and no derived request; +0.3 s | 1 | — |
| PY-P2 | The yank's state and operation: `Yanker`, `ViewData.Yanked`, `PUT` and `DELETE …/yank`, the audit change, the contract's rise, R-ARCH-008's row | R-API-085, Q-UI-2016, Q-ARCH-1178 | `internal/formats/yank.go` (new), `internal/formats/view.go`, `internal/formats/formats.go`, `internal/formats/testdata/contract.txt`, `internal/packages/view/`, `internal/api/v1/yank_api.go` (new), `api/openapi.yaml`, the fixture format | unit (`internal/api/v1`, `internal/packages/view`, the fixture format): set, change, clear, refusals, the summary read; +0.5 s | 1 | PY-P1 (the same `formats.go` and `contract.txt`) |
| PY-P3 | The yank's screens: the mark, the banner, the dialog and the act | R-API-085, Q-UI-2016 | `web/src/app/shared/ui/deprecation-mark.ts` (the third mark), `web/src/app/features/packages/yank-dialog.ts` (new), `package-version.ts`, the generated client | web unit (`yank-dialog.spec.ts`, the mark's spec), under 1 s; renders `yank-*` both schemes, three widths | 1 | PY-P2 |
| PY-1 | PEP 440 and PEP 503 as leaves: versions, normal form, order, sort key, specifier sets; names; wheel and sdist file names | R-PYPI-003, R-PYPI-004, R-PYPI-005 (names) | `internal/formats/pypi/pep440/`, `internal/formats/pypi/names/`, `internal/formats/pypi/dist/` (`filename.go`) | unit, the specifications' example tables, strings only; about 0.5 s | 1 | — |
| PY-2 | The format and the local upload: descriptor, routes, side tables and their port, the archive reader, the upload with its digests and checks, once per file name and the tombstone, the companion `.metadata`, `RawDeployer`, `ScreenPublisher`; R-ARCH-005's and R-API-079's rows; the area `pypilocal`'s upload cases | R-PYPI-001, R-PYPI-002, R-PYPI-005, R-PYPI-008, R-PYPI-009, R-PYPI-010, R-PYPI-011 | `internal/formats/pypi/` (`format.go`, `routes.go`, `upload.go`, `dist/metadata.go`, `hooks.go`, `store.go`), `internal/formatdata/pypi/`, `internal/meta/postgres/migrations/00246_pypi.sql` (the next free number when it lands), `internal/backup/fixup/pypi.go`, `internal/formats/all/all.go`, `api/openapi.yaml` (the format's enums), `test/integration/pypilocal/` | unit: the reader over crafted archives of a few hundred bytes, the form's checks, about 1 s; kit 0.1 s; integration `pypilocal` upload cases, wheels and sdists of 300 to 600 bytes built in the test, about 4 s | 2.5 | PY-1 |
| PY-3 | The index and the reads: the model, HTML and JSON by `Accept`, the redirects, the project list and pages of a local repository, the files and `.metadata`, the delete's cascade and the restore, `Yanker`, the Bastion facts, the signature declaration with `Attests`; R-SIG-002's, R-SIG-044's and R-MAL-016's rows | R-PYPI-002, R-PYPI-006, R-PYPI-007, R-PYPI-008, R-PYPI-012, R-PYPI-024 | `internal/formats/pypi/` (`index/`, `handlers_local.go`, `yank.go`, `signatures.go`, `bastion.go`), `test/integration/pypilocal/`, `docs/spec/signatures.md`, `docs/spec/malware-scanning.md` | unit (`pypi/index`): the negotiation table, golden pages of a few hundred bytes, about 0.5 s; integration `pypilocal` reads, delete, restore, yank, about 4 s | 2 | PY-2, PY-P2 |
| PY-4 | The remote: the request with JSON first, the parse of both forms, the URL map rows, the expected digests, `Rewrite`, `OnFill`'s rows, `DocumentNamedArtifacts`, the preset and its well-known repository, the probe, the hint, the catalogue and `VersionProbe`, delivery rules, the purger; the counting stub; R-REPO-065's, R-REPO-066's and R-OPS-049's rows | R-PYPI-013, R-PYPI-014, R-PYPI-015 | `internal/formats/pypi/` (`remote.go`, `catalogue.go`, `hint.go`), `internal/backup/fixup/pypi.go`, `test/pypistub/` on `test/stubkit`, `test/integration/pypiremote/`, `docs/spec/repositories-and-proxy.md`, `docs/spec/operations-and-observability.md` | unit: the parse of pypi.org's two forms from fixtures of a few hundred bytes, the hint, about 0.5 s; kit checks 19 and 22; integration `pypiremote` against the stub, pages and files of 300 bytes, about 8 s | 2.5 | PY-3, PY-P1 |
| PY-5 | The virtual: the merge by file name, the project list's union, claims first, the deploy target's upload | R-PYPI-017, R-PYPI-018 | `internal/formats/pypi/virtual.go`, `test/integration/pypivirtual/` | unit: the merge over fakes, 0.2 s; integration `pypivirtual`, the stub and a local, about 5 s | 1.5 | PY-4 |
| PY-6 | The view and the scans: `ViewData` (summary, README, license, project links, Requires-Python, dependencies), `VulnerabilityAdapter`, the extractor of `Requires-Python`, the product `python` and its verdict case, `DependencyRanges`, `VersionLiner`; R-VULN-056's product list | R-PYPI-021 (the view), R-PYPI-023 | `internal/formats/pypi/` (`view.go`, `vulnerability.go`, `dependencies.go`, `cleanup.go`, `runtimes.go`), `internal/vuln/runtimeeol/runtimeeol.go`, `internal/packages/runtimes/runtimes.go`, `internal/formats/all/runtimes_test.go`, `docs/spec/vulnerability-scanning.md` | unit: the extractor, the adapter, one verdict case, the ranges, about 0.5 s | 1.5 | PY-2 |
| PY-7 | The screens and the setup: the snippets of four clients for three classes, the guide, the creation flows, **Files** of a version (Q-UI-2017), the upload on the screen, the renders and the manual's shot | R-PYPI-011 (the screen), R-PYPI-020, R-PYPI-021, R-PYPI-022 | `internal/formats/pypi/setup.go`, `internal/formats/pypi/guide/`, `web/src/app/shared/per-format.ts`, `web/src/app/features/repositories/` (creation), `web/src/app/features/packages/pypi-files.ts` (new), `package-version.ts`, `docs/manual/` | unit (`pypi`): every snippet, 0.2 s; web unit (`pypi-files.spec.ts`), under 1 s; renders `pypi-*` and `setup-pypi-*`, about 12 tests | 2 | PY-6, PY-P3 (the same `package-version.ts`) |
| PY-8 | The mirror: `names` and `listing`, the plan of a project | R-PYPI-016 | `internal/formats/pypi/mirror.go`, `test/integration/pypiremote/` | unit: the list's parse within its bound, 0.1 s; integration `pypiremote` one pass over two files, about 1 s | 1 | PY-4 |
| PY-9 | The e2e set `pypi`: the client image (pip, uv, Poetry, Twine pinned), the stub in the cluster, the four cases, the leg's paths, `e2e-pypi`, the nightly's `format-pypi`, test-cost.md's section | R-PYPI-019, R-PYPI-025 | `test/e2e/pypi_test.go`, `test/e2e/pypiclients/`, `deploy/dev/pypistub.yaml`, `deploy/dev/pypi-clients.yaml`, `deploy/dev/e2e.sh`, `.github/scripts/e2e-legs.sh`, `.github/workflows/release.yml`, `.github/workflows/performance.yml`, `internal/tools/ciworkflows/`, `docs/developer/test-cost.md` | e2e, four cases, two wheels and an sdist of a few hundred bytes; the step about 60 s, the leg about 9 runner-minutes | 1.5 | PY-5, PY-8 |

F2: 18.5 builder-days [I]. At most four builders, and no two at once in the same file:

| Builder | Days 1 to 5 | Then |
|---|---|---|
| 1 | PY-1 (day 1), PY-2 (to day 3.5), PY-3 (to day 5.5) | PY-5 (days 8 to 9.5, after PY-4) |
| 2 | PY-P1 (day 1), PY-P2 (day 2), PY-P3 (day 3), PY-7 from day 5 (after PY-6) | PY-7 to day 7 |
| 3 | PY-6 (days 3.5 to 5, after PY-2) | PY-8 (days 8 to 9, after PY-4) |
| 4 | — | PY-4 (days 5.5 to 8), PY-9 (days 9.5 to 11) |

The longest chain is PY-1 → PY-2 → PY-3 → PY-4 → PY-5 → PY-9, about 11 days. PY-P1 to PY-P3 name no format: they hold a fixture format and
run in no format's leg.

## The tests and what they cost in CI

Each behaviour once, at the cheapest tier (R-PYPI-025). Against [test-cost.md §17](../../developer/test-cost.md#17-what-a-format-costs-per-tier-2026-12-09)
(the means of five formats [V]); F2's numbers are estimates [I] that the packages replace by measured ones in §17's PyPI column.

| Tier | F2 [I] | Mean of §17 [V] | What every push gains [I] |
|---|---:|---:|---|
| Unit, package seconds | about 5 (the format about 4, PY-P1 and PY-P2 about 1) | 88 | about 1 s of the unit job's wall time (3,108 package seconds ran in 12.2 minutes, about 4.3 at once) |
| Kit | 0.1 | 0.5 | under 1 s |
| Integration, package seconds | about 21: `pypilocal` 8, `pypiremote` 8 (9 with the mirror), `pypivirtual` 5 | 200 | about 21 s over the shards the areas go into |
| e2e leg, minutes | about 9: the step about 60 s, `make dev-up` and the image the rest, as the legs of Hugging Face and Ollama (7.2 to 8.7 minutes on `main` [V], §29, §33) | 18 | 0 on a push that does not change PyPI's own files; about 9 runner-minutes on one that does |
| Client image | Python's slim image with four pinned clients, about 250 MB unpacked; built when its key changes | — | 0 from the cache |
| Renders, tests / runner-minutes | about 12 / 2 | 76 / 13 | at most the selection's pairs on a push that does not change the screens |
| Manual screenshots, bytes | about 90,000 (one pair) | 111,186 | — |
| Nightly set, minutes | about 9 (`format-pypi`) | 18 | 0 |

- **What each e2e case shows that no cheaper tier does**: Twine's multipart form with its three digests and its reading of the `409`;
  Poetry's parse of Quader's HTML page and its own form through a virtual repository's target; uv's `--check-url` and its read of the
  `.metadata` before the wheel through a virtual repository over a remote; pip's credential from `.netrc`, an anonymous pip's `401`, and
  its hash check. The classes, the merge, the digests, the tombstone and the yank are the integration areas', with the requests as the clients
  send them.
- **No size.** Payloads are wheels and sdists of 300 to 600 bytes built at test time; "many" (a project page of many files) is a unit
  case of the model, not data.

**With 25 formats.** F2 adds constants and nothing per other format: three integration areas of about 21 s, about 5 unit seconds, one leg
of about 9 runner-minutes that only PyPI's own paths start, and about 9 minutes in a lane of the nightly. Under the structure §4.4 measured
(every push starting every format's leg) a mean format cost about 28.5 runner-minutes per push (12.6 infra, 7.2 client, 8.7 repeated [V]) and 25 formats 939; under the owner's rule of
2026-11-20 a push of shared code runs npm's leg alone, so PyPI adds 0 to such a push and about 9 to its own. Fifteen more formats of this
shape add about 135 nightly minutes, about 45 per lane over three lanes [I]; lane 2 stood at 150 to 159 minutes after Ollama, below lane 1's
260 [V, §33]. The platform's cases (the document-first fill, the yank) run once with the fixture format, whatever the number of formats.

## Screens

By the owner's "simple by default" (R-UI-067): **New PyPI repository** offers local, remote and virtual. The remote's plain path is the
key, **Upstream URL** (`https://pypi.org/simple/` in the field, **PyPI** as the one-click choice), **Authentication** at None and **Test
connection**, whose hint names `…/simple/` when the URL is a site. The virtual's is the key, **Members** and **Deploy target**. A
version's page shows the summary, **Requires Python**, the license, the dependencies, the README and **Files**: kind, Python and platform
in words, size, upload time and **Download**, the SHA-256 in a row's details (Q-UI-2017, R-UI-283). A yanked version carries **Yanked**
with its reason; the version's menu offers **Yank version** (Q-UI-2016). Rendered before landing in both schemes, wide and narrow, with a
version of six wheels and an sdist, a yanked version and the three creation flows (hard rule 11).

## Questions for the owner

### 1 · PEP 740 attestations: keep them in F2, or later

A publisher's provenance (PEP 740) reaches an index as the upload's `attestations` field, and pypi.org serves it as `data-provenance`.
F2 as specified reads it past and serves none (H-3251); Quader's receipt attestation says what Quader received, not who built it.

| Option | Cost [I] | For | Against |
|---|---|---|---|
| (a) Later, a package after F2 (recommended) | 0 in F2 | pip and uv verify no provenance today [I]; F2's scope is FULL.md's | A team that checks provenance with its own tool sees none through Quader until then |
| (b) Keep an upload's attestations and serve them as `data-provenance`, unverified | about 1.5 builder-days | The publisher's evidence passes through | Quader would serve a claim it has not checked, under its own URL |
| (c) As (b), and verify each against the publisher's identity, shown as a publisher signature (R-SIG-009) | about 4 builder-days and a policy of trusted identities per repository | Evidence Quader stands behind | A new signature kind and its settings in a phase whose clients do not read it |

**Recommendation: (a).** No installer reads the provenance yet [I], so (b) and (c) add cost that no client uses in F2, and (b) would put
an unchecked claim under Quader's address. The gap is named (H-3251) and stays visible until a package after F2 closes it.
