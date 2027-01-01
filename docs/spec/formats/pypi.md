# PyPI package indexes

Status: specified on 2026-12-12 for block B's F2 and built whole: every package of the plan, PY-1 to PY-21 and PY-P1 to PY-P7, landed
on 2026-12-12 and 2026-12-13. Every requirement names the package of
[pypi-plan.md](../../projektplan/plans/pypi-plan.md) that builds it (`PY-<n>` the format's, `PY-P<n>` the platform's). Facts marked [V]
were read in the code at `b476004d3` (2026-12-12).

This page specifies how Quader serves Python packages: the format `pypi` with the classes `local`, `remote` and `virtual`; the simple
repository API in HTML and JSON that pip, uv and Poetry install from; the upload API that Twine, uv and Poetry publish with; how a
remote reads pypi.org, whose index and files live on two hosts; how a virtual repository merges its members' project pages; what the
scans read of a wheel and a source distribution; the screens, the setup and the tests. Mechanisms shared by all formats are owned by
other pages and only refined here:

| Topic | Owner |
|---|---|
| Repository model, classes, keys, patterns, the virtual resolution, claims and pins, the deploy target | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-003, R-REPO-018 to R-REPO-023) |
| Remote request path, flights, caches, URL rewriting, presets, probes, the shadowing check, mirrors | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-024 to R-REPO-029, R-REPO-043, R-REPO-048, R-REPO-050 to R-REPO-052, R-REPO-062, R-REPO-065) |
| Ingestion, items, the trash can, quotas, `Range` and conditional requests | [storage.md](../storage.md) (R-STOR-003, R-STOR-015, R-STOR-022) |
| Basic credentials with any user name, the 401 challenge | [identity-and-authentication.md](../identity-and-authentication.md) (R-AUTH-001, R-AUTH-002) |
| Actions `deploy`, `overwrite`, `delete`, name and path patterns, the cache fill, virtual repositories, hidden existence | [authorization.md](../authorization.md) (R-AUTHZ-005, R-AUTHZ-006, R-AUTHZ-008, R-AUTHZ-009, R-AUTHZ-016, R-AUTHZ-017) |
| Deprecated, unlisted and yanked versions; the fetch of a version; the dependencies of a version | [api-and-ui.md](../api-and-ui.md) (R-API-079, R-API-085, R-API-086) |
| Format contract, kit, untrusted input, the route table | [architecture.md](../architecture.md) (R-ARCH-005, R-ARCH-008, R-ARCH-010, R-ARCH-028) |
| Advisory matching, the runtimes' end of life | [vulnerability-scanning.md](../vulnerability-scanning.md) (R-VULN-009, R-VULN-038, R-VULN-056) |
| The malware gate, signatures and receipt attestations, the Bastion | [malware-scanning.md](../malware-scanning.md) (R-MAL-013, R-MAL-016), [signatures.md](../signatures.md) (R-SIG-022, R-SIG-044, the publisher's attestations of R-SIG-080 to R-SIG-084), [bastion.md](../bastion.md) |

Covers: [features/formats/pypi.md](../../features/formats/pypi.md) (`PKG-PYPI-*`).

External references, normative wherever this page does not say otherwise: the
[simple repository API](https://packaging.python.org/en/latest/specifications/simple-repository-api/) (PEP 503, PEP 592, PEP 629,
PEP 658, PEP 691, PEP 700, PEP 714; the current `api-version` is 1.4), [names](https://packaging.python.org/en/latest/specifications/name-normalization/)
(PEP 503), [version specifiers](https://packaging.python.org/en/latest/specifications/version-specifiers/) (PEP 440),
[core metadata](https://packaging.python.org/en/latest/specifications/core-metadata/), the
[wheel](https://packaging.python.org/en/latest/specifications/binary-distribution-format/) and
[source distribution](https://packaging.python.org/en/latest/specifications/source-distribution-format/) formats, PyPI's
[upload API](https://docs.pypi.org/api/upload/), [PEP 740](https://peps.python.org/pep-0740/) (index-hosted attestations).

## Conventions on this page

| Placeholder | Meaning |
|---|---|
| `<repo>` | The repository URL, `https://quader.example.com/api/pypi/<p>/<r>/` *(example)*: the upload URL of Twine, uv and Poetry |
| `<index>` | The index URL, `<repo>simple/`: pip's `index-url`, uv's `[[index]] url`, Poetry's source URL |
| `<p>/<r>` | The project key and the repository key; `pypi-local`, `pypi-remote`, `pypi-all` are example keys of the three classes |
| `<project>` | A project's normalized name (R-PYPI-003): `requests`, `zope-interface` |
| `<file>` | A distribution's file name: `six-1.17.0-py2.py3-none-any.whl`, `six-1.17.0.tar.gz` |

Tags: [V] read in this repository's code; [V-live] one request to pypi.org or files.pythonhosted.org on 2026-12-12; [V-doc] read in the
references above on 2026-12-12; [V-e2e] seen in the e2e set (R-PYPI-019); [V-run] what the pinned client (R-PYPI-019) sent to a server
that records requests, on 2026-12-12; [I] inferred, proven by the test the requirement names.

## Client behaviour this page relies on

| Fact | Tag | Used by |
|---|---|---|
| pip, uv and Poetry install from an index URL that ends in `simple/` and ask `<index><project>/` with the normalized name and a trailing slash; a repository may redirect another spelling | [V-doc] PEP 503 | R-PYPI-002, R-PYPI-003 |
| pip, uv and Poetry ask for JSON: pip and uv send `application/vnd.pypi.simple.v1+json` first and HTML with a lower q-value, Poetry `application/vnd.pypi.simple.v1+json, */*;q=0.1` | [V-run] | R-PYPI-006, R-PYPI-019 |
| A file's URL in a page may be relative; clients resolve it against the page's URL | [V-doc] PEP 503, PEP 691 | Q-PYPI-6 |
| pip and uv read a wheel's core metadata from `<file URL>.metadata` when the page announces `data-core-metadata` or `core-metadata`, and verify its hash | [V-doc] PEP 658, PEP 714; [V-e2e] for uv; [I] for pip | R-PYPI-008 |
| A yanked file is ignored unless it is the only match of an exact pin (`==`, `===`); pip and uv print the reason | [V-doc] PEP 592 | R-PYPI-012 |
| Twine, uv and Poetry upload one file per request: `POST <repo>` as `multipart/form-data` with `:action=file_upload`, `protocol_version=1`, the core metadata as fields, at least one digest and the file in `content`; Twine follows no redirect | [V-doc] upload API; [I] for the clients | R-PYPI-009 |
| Twine stops on a `409`; its `--skip-existing` is refused for any index but pypi.org's and test.pypi.org's. `uv publish --index <name>` reads the index and uploads with the index's credential and skips a file the index lists; `--check-url` alone reads it without one | [V-e2e], [V-run] | R-PYPI-010, R-PYPI-020 |
| Every client sends Basic credentials; the user name `__token__` with a token is the convention of tokens | [V] the authentication stage takes Basic with any user name (`stage.go` of `internal/auth`, R-AUTH-001) | R-PYPI-020 |
| pypi.org answers a project page with `cache-control: max-age=600, public`, `vary: Accept, Accept-Encoding`, an `ETag`; its files live on `files.pythonhosted.org` at `/packages/<2>/<2>/<60 hex>/<file>` with `cache-control: max-age=365000000, immutable`; an unknown project answers `404`; `simple/Six/` answers `301` to `simple/six/` | [V-live] | R-PYPI-013, Q-PYPI-12 |
| pypi.org's project list `simple/` is 47,374,680 bytes of JSON and 49,819,388 of HTML uncompressed | [V-live] | Q-PYPI-14, R-PYPI-016 |

## The format

### R-PYPI-001 · The PyPI format and its descriptor
Priority: **P1** · Covers: PKG-PYPI-001

Status: **Built** (PY-2 to PY-8): [format.go](../../../internal/formats/pypi/format.go) registers the format with
the classes `local`, `remote` and `virtual` (`virtualFacts`, with `priorityMembers` and `pypi` among `VirtualFormatName` of the API,
PY-5) and the rows `name`, `clients` (pip and Twine, uv, Poetry: [setup.go](../../../internal/formats/pypi/setup.go), Q-PYPI-35), `protocolBasePath`, `upstreamPresets`, `probePath`, the periods, `patternSubject`, `packageNames`, `pinsAndClaims`, `ownershipDefault`, `checksumAlwaysVerified`, `VerifyAnnouncedDigests`, `PropertyPrefix`,
`VersionCanon`, `VersionFetch`, `DownloadUnit`, `Probes`, `Catalogue`, the Bastion's facts, `DataPort` and `NotifyAreas` of the table
below (`remoteFacts`); it implements `ItemsRestorer`, `RawDeployer`, `ScreenPublisher`, `Yanker` (PY-3), `VulnerabilityAdapter`,
`VersionLiner` and `DependencyRanges` (R-PYPI-023), and on its remote adapter `Catalogue`, `VersionProber`, `FillInspector` and
`DocumentNamedArtifacts` (PY-4), `MirrorLister` (PY-8), `ProbeHinter` (PY-7, [probe_hint.go](../../../internal/formats/pypi/probe_hint.go)),
and the `VirtualAdapter` of [virtual.go](../../../internal/formats/pypi/virtual.go) (PY-5). Kit `TestR_PYPI_001_R_PYPI_024_Conformance`;
`TestR_API_079_…` holds `FetchAnyFile`. It implements no `RemovalLocker` ([Q-PYPI-60](#q-pypi-60--a-removal-takes-no-package-row-before-its-items)).

The format `pypi` is registered in `internal/formats/all` ([all.go](../../../internal/formats/all/all.go) [V], after `ollama`) with this
descriptor; `GET /api/v1/formats` returns it:

| Field | Value | Why |
|---|---|---|
| `name`, display name | `pypi`, `PyPI` | the index the ecosystem names |
| `classes` | `["local","remote","virtual"]` | FULL.md F2 |
| `protocolBasePath` | `/api/pypi/{project}/{key}/` | the repository URL takes the uploads, `simple/` below it is the index (Q-PYPI-1) |
| `upstreamPresets` | `pypi`, the default: `https://pypi.org/simple/`, `extraHosts` `files.pythonhosted.org` without the credential | R-PYPI-014 |
| `probePath` | `""`: the upstream URL itself, the project list | R-PYPI-014 |
| `defaultMetadataTtlSeconds`, `defaultNotFoundTtlSeconds` | `600`, `1800` | Q-PYPI-12 |
| `patternSubject`, `packageNames` | `name`, `true` | patterns, claims and rules act on the normalized project name |
| `priorityMembers`, `pinsAndClaims`, `ownershipDefault` | `true`, `true`, `enforce` | a local project's name keeps remotes away from it (R-PYPI-017) |
| `checksumAlwaysVerified`, `VerifyAnnouncedDigests` | `true` | a page's SHA-256 binds the file (R-PYPI-013) |
| `wiki`, `unlistable`, `namespaces`, `checksumSidecars` | `true`, `false`, none, `false` | a release's long description is wiki content (R-PYPI-021, [authorization.md](../authorization.md) R-AUTHZ-034), so a repository's settings offer its wiki level; the clients read listings, no namespaces, digests are in the pages |
| `clients` | `pip` (pip and Twine), `uv`, `poetry` | R-PYPI-019, R-PYPI-020; Twine publishes only, so it is one client with pip (Q-PYPI-35) |
| `PropertyPrefix` | `pypi.` | `pypi.name`, `pypi.version`, `pypi.summary` on every file (R-PYPI-005) |
| `VersionCanon` | PEP 440's normal form (R-PYPI-004) | delivery rules and the catalogue |
| `VersionFetch` | `FetchAnyFile` | each wheel and the sdist is the whole version for its platform; the `.metadata` file is no fetch (R-PYPI-008) |
| `DownloadUnit` | `DownloadUnitVersion` | the files of one version one caller fetches at once |
| `Probes` | `pypi.file.get`, `HEAD` | Q-PYPI-15 |
| `PassThrough` | `true` | a distribution file is answered from the remote engine's answer and never read back from the store, so a remote may pass it through ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-044, Q-REPO-595); kit check 32 |
| `Catalogue` | `Lookup`; `NoSearch`, `NoLevels` with their reasons | Q-PYPI-16 |
| Bastion facts | error shape `text`; no route read with a body | R-PYPI-024 |
| `DataPort`, `NotifyAreas` | the format's store; `metadata_changed` | the side tables; a remote page replaced |

- The format implements, of R-ARCH-008's tables, `ItemsRestorer`, `VulnerabilityAdapter`, `RawDeployer`,
  `ScreenPublisher`, `VersionLiner`, `DependencyRanges` and the new `Yanker` (R-PYPI-012, [architecture.md](../architecture.md) Q-ARCH-1178); on its remote adapter `Catalogue`, `VersionProber`,
  `MirrorLister`, `ProbeHinter` and the new `DocumentNamedArtifacts` (R-PYPI-013, [repositories-and-proxy.md](../repositories-and-proxy.md)
  Q-REPO-552). It implements no `Deprecator`: PyPI has no deprecation.
- `internal/archtest` keeps the platform free of the format: no package outside `internal/formats/pypi`, `internal/formatdata/pypi` and the
  composition root names it ([imports.go](../../../internal/archtest/imports.go) [V]). What the platform gains for F2 names no format
  (PY-P1 to PY-P3).

Acceptance criteria:

- Unit (`formats/all`): the descriptor registers; `TestR_API_079_…` holds `FetchAnyFile`; the kit runs over the format
  (`TestR_PYPI_001_R_PYPI_024_Conformance`).

### R-PYPI-002 · The repository URL, the index and the files
Priority: **P1** · Covers: PKG-PYPI-002, PKG-PYPI-004

Status: **Built** (PY-2, PY-3, PY-4, PY-5): [routes.go](../../../internal/formats/pypi/routes.go) declares
the routes of the table and the redirect `pypi.project.redirect` (Volatile); the upload, the redirects, the pages
([handlers_local.go](../../../internal/formats/pypi/handlers_local.go), a remote's in
[handlers_remote.go](../../../internal/formats/pypi/handlers_remote.go), a virtual's in
[handlers_virtual.go](../../../internal/formats/pypi/handlers_virtual.go)) and the reads of a file and of a core metadata file from their
items, on a remote through the remote engine, on a virtual through the virtual engine. A write route of a virtual repository goes to its
deploy target by the platform's dispatch (R-REPO-021). Integration `pypiremote` (`TestR_PYPI_013_ARemoteServesAnUpstreamIndex`) for the
remote, `pypivirtual` (`TestR_PYPI_017_AVirtualRepositoryMergesItsMembers`) for the virtual. Unit
`TestR_PYPI_002_TheRoutesMatchTheirPaths`, `TestR_PYPI_002_ASpellingIsRedirectedToThePageOfTheProject`; integration `pypilocal`
(`TestR_PYPI_009_TheUploadAPI`, `TestR_PYPI_003_OneProjectPerNormalizedName`, `TestR_PYPI_006_TheReadsTheDeleteAndTheYank`).

| Method | Below `<repo>` | Route | Kind | Classes | Answer |
|---|---|---|---|---|---|
| `GET` | `simple/` | `pypi.index.get` | Metadata | all | the project list (R-PYPI-006) |
| `GET` | `simple/<project>/` | `pypi.project.get` | Metadata | all | the project page (R-PYPI-006) |
| `GET` | `packages/<project>/<file>` | `pypi.file.get` | Download | all | a wheel or a source distribution (R-PYPI-008) |
| `GET` | `packages/<project>/<file>.metadata` | `pypi.metadata.get` | Download | all | a wheel's core metadata (R-PYPI-008) |
| `GET` | `simple`, `simple/<name>`, `simple/<Name>/` | `pypi.project.redirect` | Volatile | all | `301` to the page (below) |
| `POST` | `` (the repository URL, with or without its slash) | `pypi.upload` | Upload | local; a virtual's deploy target | R-PYPI-009 |

- A `HEAD` reaches the `GET` route of its path. The repository URL answers a `POST` with and without its trailing slash and is never
  redirected: `qname.ParseAddress` gives the same empty rest for both ([address.go](../../../internal/qname/address.go) [V]), and Twine
  follows no redirect [I].
- **Redirects of the index.** `simple/<name>` without its slash, and `simple/<name>/` whose name is not the normalized one, answer `301`
  to `simple/<project>/`, built from the request's own path (relative `Location`), as pypi.org does [V-live]. `simple` without its slash
  answers `301` to `simple/`.
- **Reserved.** Every other path below `<repo>` answers `404`: `simple/` and `packages/` are the format's, and nothing else exists. The
  JSON API of pypi.org (`pypi/<project>/json`) and the XML-RPC search are not served (Deferred).
- Errors are one line `<code>: <detail>` of `text/plain` ([catalog.ShapeText](../../../internal/formats/catalog/bastion.go) [V]), which
  pip, uv, Poetry and Twine print as they print an index's text (Q-PYPI-19). A `401` carries `WWW-Authenticate: Basic realm="quader"`
  (R-AUTH-002).

Acceptance criteria:

- Unit (`pypi`, `TestR_PYPI_002_TheRoutesMatchTheirPaths`): each path of the table matches its route; `simple/Six/`, `simple/six` and
  `simple` match the redirect; `pypi/six/json` matches none.
- Integration (`pypilocal`): a `POST` to `<repo>` and to `<repo>` without the slash both store the file; `GET simple/Zope.Interface/`
  answers `301` with `Location: ../zope-interface/`.

### R-PYPI-003 · One project per normalized name
Priority: **P1** · Covers: PKG-PYPI-003

Status: **Built**: the name rule is built (PY-1): `Check`, `Normalize` and `Parse` of
[names/names.go](../../../internal/formats/pypi/names/names.go); unit `TestR_PYPI_003_NamesNormalizeAsPEP503`. The upload's refusal, the
one package row, the display name, the patterns and claims on the normalized name and the path grants below `packages/<project>/` are
built (PY-2, integration `TestR_PYPI_003_OneProjectPerNormalizedName`, the kit's name cases, `TestR_AUTHZ_005_…`'s rows); so are the
delivery rules on the normalized name (PY-4, the descriptor's `Names` in the kit's check 23 with `remoteDelivery` of
[remote_conformance_test.go](../../../internal/formats/pypi/remote_conformance_test.go)) and the shadowing check of a project's first
version (`shadowCheck` of [upload.go](../../../internal/formats/pypi/upload.go), the kit's check 27).

- A project's name is valid when it matches PEP 508's `^([A-Z0-9]|[A-Z0-9][A-Z0-9._-]*[A-Z0-9])$` without regard to case and has at most
  214 characters; anything else is refused at an upload with `400 invalid_name`.
- **One project per normalized name** (Q-PYPI-2): `re.sub(r"[-_.]+", "-", name).lower()`. `Foo.Bar`, `foo_bar` and `FOO--bar` are the
  project `foo-bar`: one package row, one page, one claim, one delivery rule. The spelling of the first stored file's metadata `Name` is
  kept as the display name and shown on the screens.
- Patterns, claims, pin rules, delivery rules, path grants on `packages/<project>/` and the shadowing check all act on the normalized
  name; a rule written with another spelling is normalized when it is stored.

Acceptance criteria:

- Unit (`pypi/names`, `TestR_PYPI_003_NamesNormalizeAsPEP503`): the table of PEP 503's examples, a name of 215 characters refused, a name
  with a trailing `.` refused.
- Integration (`pypilocal`): uploads of `Foo.Bar-1.0.tar.gz` and `foo_bar-1.1-py3-none-any.whl` make one project `foo-bar` with two
  versions; its display name is `Foo.Bar`.

### R-PYPI-004 · Versions are PEP 440's
Priority: **P1** · Covers: PKG-PYPI-007

Status: **Built**: the leaf is built (PY-1): `Parse`, `String`, `Canonical`, `Compare` and `SortKey` of
[pep440/version.go](../../../internal/formats/pypi/pep440/version.go) and [pep440/order.go](../../../internal/formats/pypi/pep440/order.go),
`ParseSpecifiers`, `Match`, `Admits` and `Filter` of [pep440/specifier.go](../../../internal/formats/pypi/pep440/specifier.go); unit
`TestR_PYPI_004_*` and `FuzzR_PYPI_004_TheNormalFormIsIdempotent`. The upload's refusal and the version row keyed by the canonical form,
shown by its first file's spelling, are built (PY-2, `TestR_PYPI_009_AWheelAndAnSdistAreStored`), and so is `VersionLiner` (PY-6,
[cleanup.go](../../../internal/formats/pypi/cleanup.go), the kit's lines and `TestR_PYPI_004_AnEpochIsALineOfItsOwn`), and so is a
delivery rule's version in the normal form (PY-4, `VersionCanon` of [remote.go](../../../internal/formats/pypi/remote.go), the kit's
check 23).

- A version is parsed by PEP 440: an optional epoch `N!`, release segments, a pre-release (`a`, `b`, `rc`), a post-release, a
  development release and a local label `+…`. A string that does not parse is no version: `400 invalid_version` at an upload, `422
  invalid_version` in a delivery rule (R-CUR-006).
- **The canonical form** is PEP 440's normal form (`1.0RC1` is `1.0rc1`, `1.0-post2` is `1.0.post2`, `v1.0` is `1.0`). Two versions
  that differ only in trailing zero release segments are one version (`1.0` and `1.0.0`, Q-PYPI-3): the version row is keyed by the
  normal form without them, and shows the spelling of its first file. A file keeps its own name.
- **Order** is PEP 440's: epoch, release, pre-release before release, post-release after it, development release first, local labels
  after the public version. The stored sort key is built from it (`versionkey`, R-API-029). A pre-release is a version that carries
  `a`, `b`, `rc` or `.dev`.
- **Local versions** (`2.5.1+cu121`) are accepted in every class; PyTorch's indexes publish them [I]. Specifiers compare them as PEP 440
  says (a local label is ignored unless the specifier names one).
- **Specifiers** read PEP 440's operators as the packaging project does, which pip vendors: a pre-release is admitted only when an inclusive
  clause (`==`, `===`, `~=`, `>=`, `<=`) names one or when nothing else matches; `!=`, `<` and `>` request none. A version string is
  ASCII and at most 255 bytes, a specifier set at most 4,096 (Q-PYPI-22).
- **A version's line** for the cleanup rules (`VersionLiner`, R-STOR-038): major, minor and patch are the first three release segments
  (`0` where the version writes none); a pre-, post-, development release and a local label are in the numbers of their release. An epoch
  starts a numbering of its own, so the versions of an epoch other than 0 are the line `<epoch>!` (`1!2.0` is in `1!`) and are compared
  only with each other.
- The rules live in a leaf package `internal/formats/pypi/pep440` (parse, normal form, compare, sort key, specifier sets), which
  `internal/vuln/runtimeeol` imports to judge `Requires-Python` ([runtimeeol.go](../../../internal/vuln/runtimeeol/runtimeeol.go) [V], R-PYPI-023).

Acceptance criteria:

- Unit (`pypi/pep440`, `TestR_PYPI_004_…`, milliseconds): the version and specifier examples of the PEP 440 specification, each as the
  specification orders and matches them; `1.0` and `1.0.0` one key; the specifier `>=3.9` holds for `3.13.1` and not for `3.8.20`;
  `==2.5.*` holds for `2.5.1+cu121`.

### R-PYPI-005 · Distribution files and what is read of them
Priority: **P1** · Covers: PKG-PYPI-007, PKG-PYPI-009, PKG-PYPI-010

Status: **Built** (PY-1, PY-2): the file names by `Parse`, `ParseFor`, `Tags` and `CompareBuild` of
[dist/filename.go](../../../internal/formats/pypi/dist/filename.go), the contents and the agreement by `Read`, `ParseMetadata` and
`Agree` of [dist/metadata.go](../../../internal/formats/pypi/dist/metadata.go), the properties by the upload; unit
`TestR_PYPI_005_FileNamesFollowTheWheelAndSdistGrammars`, `TestR_PYPI_005_AFileNameIsReadForItsProject`,
`TestR_PYPI_005_BuildTagsOrderAsTheWheelFormatSays`, `TestR_PYPI_005_TheMetadataIsReadFromTheDistribution`,
`TestR_PYPI_005_TheFieldsOfTheMetadata`, `TestR_PYPI_005_AMetadataThatDisagreesWithTheFileNameIsRefused`,
`TestR_PYPI_005_ArchivesTheReaderRefuses`, `TestR_PYPI_005_AnEqualSecondCopyOfAnSdistsFileCountsOnce`, `TestR_PYPI_005_ADistributionOfManyFilesIsRead`, and the kit's archive checks. A wheel whose `.dist-info` directory names another project or
version is refused as `invalid_distribution`, before its `METADATA` is compared; a file reached by a path of the layout (a restore, the
kit) is refused by `Inspect` with `422 content_refused`, as every format's is (R-ARCH-028).

| Kind | Name | Metadata read from |
|---|---|---|
| Wheel | `{name}-{version}(-{build})?-{python}-{abi}-{platform}.whl`, the name escaped with `_` | the one `{name}-{version}.dist-info/METADATA` at the top of the zip |
| Source distribution | `{name}-{version}.tar.gz` (PEP 625); `.zip` accepted; a legacy name split as Q-PYPI-23 says | `{name}-{version}/PKG-INFO` at the top of the archive |

- **Agreement is always checked** (Q-PYPI-7): the file name's name and version, the form's `name` and `version` (R-PYPI-009) and the
  metadata's `Name` and `Version` must be one project (normalized) and one version (canonical); a file whose name follows neither
  grammar or is longer than 255 bytes (Q-PYPI-22), an egg, an `.exe`, an `.msi` or a `.tar.bz2` is refused with `400 invalid_filename`.
  There is no switch: an index whose names disagree with its metadata gives pip a file it skips.
- **What is read** of the metadata, within the bounds of R-ARCH-028, but at most 150,000 entries (Q-PYPI-380), and a metadata file of at
  most 4 MiB; a source distribution is held to 100:1 as a whole, beyond 64 MiB ([Q-ARCH-219290](../architecture.md#q-arch-219290--an-archive-is-held-to-one-ratio-as-a-whole-whatever-is-done-with-what-it-unpacks-to)): `Metadata-Version`, `Name`,
  `Version`, `Summary`, `Requires-Python`, `Requires-Dist`, `Provides-Extra`, `License-Expression` (else `License`, else the
  `License ::` classifiers), `Classifier`, `Keywords`, `Project-URL`, `Home-page`, `Author`, `Maintainer`, `Description` with
  `Description-Content-Type`. The rest stays in the file. A wheel's three tags are read from its name.
- A `Requires-Python` of more than 4,096 characters is refused with `400 invalid_distribution`; a remote stores the file without its facts
  (R-PYPI-012, [Q-PYPI-17870](#q-pypi-17870--a-requires-python-past-its-bound-is-refused-not-cut)).
- The properties `pypi.name` (the display name), `pypi.version` and `pypi.summary` are set on the file, so the property search and the
  package search find it (PKG-PYPI-021).
- The reader is the format's, on `internal/formats/untrusted`: a zip or tar with an entry beyond its bound, a path outside the
  archive, two `METADATA` files, a `METADATA` or `PKG-INFO` spelled a second way (`metadata`, Q-ARCH-1586), an entry a client would
  write through a link of the archive (Q-ARCH-1597) or a header line beyond 64 KiB is refused with `400 invalid_distribution`, nothing
  stored. A source distribution may start with the PAX global header of `git archive`; any other global header is refused (Q-ARCH-1599),
  and so is an entry with two extension headers of a kind (Q-ARCH-1600).
- A file a `.tar.gz` holds twice counts once when both entries spell the name alike, hold the same bytes and are executable alike
  ([Q-HELM-46](helm.md#q-helm-46--a-file-a-chart-archive-holds-twice-with-the-same-content-counts-once)): `pyarrow` 27.0.0
  holds its license and its notice so [V-run]. Any other second entry of a name is refused: other bytes, a link, a directory, a file
  executable in one copy only (the tools that unpack a source distribution do not agree on which copy's executable bit holds), and
  every one in a zip, a wheel included.
- A remote keeps a file the reader refuses as it came from its upstream, without its facts.

Acceptance criteria:

- Unit (`pypi/dist`, `TestR_PYPI_005_…`, milliseconds, fixtures of a few hundred bytes built in the test): every grammar's example; a
  wheel whose name says `1.0` and whose metadata says `1.1` refused; the crafted archives of R-ARCH-028 refused; the fields read.

## The simple index

### R-PYPI-006 · The project list and the project pages, in HTML and in JSON
Priority: **P1** · Covers: PKG-PYPI-011, PKG-PYPI-012, PKG-PYPI-013, PKG-PYPI-014, PKG-PYPI-028

Status: **Built** (PY-3, PY-4, PY-5): a local repository's list and pages, from the model and the negotiation of
[index/](../../../internal/formats/pypi/index/index.go) and [handlers_local.go](../../../internal/formats/pypi/handlers_local.go); a
remote's list from the rows of the files it stored and its pages from its stored upstream page
([handlers_remote.go](../../../internal/formats/pypi/handlers_remote.go)); a virtual's list and pages from its members (R-PYPI-017,
[handlers_virtual.go](../../../internal/formats/pypi/handlers_virtual.go)); unit `TestR_PYPI_006_TheFormFollowsAccept`,
`TestR_PYPI_006_PagesMatchTheirGoldenForms`, `TestR_PYPI_006_ThePagesOfALocalRepository`, `TestR_PYPI_017_ThePagesOfAVirtualRepository`;
the kit's checks 4, 21, 23 and 24 over a remote and 5 over the merge; integration `TestR_PYPI_006_TheReadsTheDeleteAndTheYank`,
`TestR_PYPI_013_ARemoteServesAnUpstreamIndex`, `TestR_PYPI_017_AVirtualRepositoryMergesItsMembers`. A remote's and a virtual's page carry
the engine's `Cache-Status`; every page carries the `Cache-Control` of Q-PYPI-28, not the upstream's.

```mermaid
flowchart LR
  C["GET simple/six/<br/>Accept: …v1+json, text/html;q=0.01"] --> N{"negotiation"}
  N -- "v1+json" --> J["JSON, api-version 1.3"]
  N -- "v1+html or text/html" --> H["HTML, pypi:repository-version 1.3"]
  N -- "nothing acceptable" --> E["406"]
  M["the model: one entry per file<br/>local: rows · remote: the stored page · virtual: the merge"] --> J & H
```

- **One model, two forms** (Q-PYPI-4). A page is built from one model in every class: a local repository's rows, a remote's stored
  upstream page parsed (whichever form the upstream sent), a virtual repository's merge. The answer's form follows `Accept` with its
  q-values: `application/vnd.pypi.simple.v1+json`, `application/vnd.pypi.simple.latest+json` and their `+html` and `text/html`. The
  highest q-value wins and a tie goes to HTML, so no `Accept`, `*/*` and `application/*` answer HTML; a `latest` type is answered as
  `v1`. A request that accepts none of them answers `406 not_acceptable`. Every answer carries `Vary: Accept`, a strong `ETag` of its
  bytes, and answers `304` to its `If-None-Match`. A local repository's page carries `Cache-Control: private, max-age=0,
  must-revalidate` (Q-PYPI-28): it is computed at each request, so a client revalidates, which its `ETag` makes a `304`.
- **The project list** `simple/` names every project of the repository with at least one file the caller may read: `<a href="six/">six</a>`,
  in JSON `{"meta": {"api-version": "1.3"}, "projects": [{"name": "six"}]}`. A remote's list is what it stored, never its upstream's
  (Q-PYPI-14).
- **A project page** `simple/<project>/` lists the project's files the caller may read: in HTML one anchor per file; in JSON `name`,
  `files`, `versions` (PEP 700) and `meta`. A project without a readable file answers `404`.
- **URLs are relative** (Q-PYPI-6): a file's URL is `../../packages/<project>/<file>#sha256=<hex>`, so it points to the address the page
  was read through (R-REPO-043). A provenance's URL alone is absolute (R-PYPI-028).
- **A local index is computed at each request** from the format's rows and the package's revision, so it is current after every upload,
  delete and yank, and needs no recalculation and no index job: PKG-PYPI-014's operation does not exist, and the reindex
  ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-016) answers `405` for PyPI.

Acceptance criteria:

- Unit (`pypi/index`, `TestR_PYPI_006_…`): the negotiation table (pip's, uv's and Poetry's `Accept`, none, `application/json` →
  `406`); the HTML and JSON of a model of three files match golden pages of a few hundred bytes; the JSON validates against PEP 691's
  keys.
- Integration (`pypilocal`): after an upload the project page lists the file at once; a second `GET` with the `ETag` answers `304`.

### R-PYPI-007 · A file's entry: hashes, size, Python, yank and core metadata
Priority: **P1** · Covers: PKG-PYPI-028

Status: **Built** (PY-3, PY-4; api-version 1.3 PY-11): every fact of a local repository's file, `File` of
[index.go](../../../internal/formats/pypi/index/index.go), and of a remote's from its upstream's page, read by `Parse` of
[parse.go](../../../internal/formats/pypi/index/parse.go) in either form; unit `TestR_PYPI_007_R_PYPI_022_AFilesEntry`,
`TestR_PYPI_013_PyPIOrgsTwoFormsParseToOneModel`. A file a remote holds that its upstream's page no longer lists carries the hash, size
and fill time of its row (Q-REPO-494).

| Fact | HTML (`<a>`) | JSON (`files[]`) | From |
|---|---|---|---|
| URL and SHA-256 | `href="…#sha256=<hex>"` | `url`, `hashes: {"sha256": "<hex>"}` | the item's digest; a remote's upstream page |
| Size, upload time | — | `size`, `upload-time` (RFC 3339 with `Z`) | the item; a remote's page, else the fill time |
| Requires-Python | `data-requires-python`, HTML-escaped (`&gt;=3.9`) | `requires-python` | the file's metadata |
| Yanked | `data-yanked` (the reason, or empty) | `yanked`: the reason, or `true`, or `false` | the version's yank (R-PYPI-012); a remote's page |
| Core metadata | `data-core-metadata="sha256=<hex>"` and `data-dist-info-metadata` with the same value | `core-metadata: {"sha256": "<hex>"}` | R-PYPI-008 |
| Provenance | `data-provenance="<URL>"` | `provenance`: the URL, or `null` | R-PYPI-028 |

- The JSON form names the core metadata only as `core-metadata`: pip of about 22.3 fails on `dist-info-metadata` (PEP 714) [V-doc]. The
  HTML form carries both attributes, as PEP 714 allows, for clients that know only the old one.
- Signatures (`data-gpg-sig`) and project status (api 1.4) are not served. The pages announce `api-version` 1.3 (Q-PYPI-43).

Acceptance criteria:

- Unit (`pypi/index`): an entry with every fact, one without core metadata, a yanked one without a reason, a `requires-python` with `<`
  and `>` escaped.

### R-PYPI-008 · A file, and a wheel's core metadata beside it
Priority: **P1** · Covers: PKG-PYPI-028

Status: **Built** (PY-2, PY-3, PY-4, PY-5): a local repository writes the companion beside a wheel and none for an sdist, serves both from
their items `immutable`, a delete of the wheel takes the companion and a delete of the companion alone is refused
([hooks.go](../../../internal/formats/pypi/hooks.go)); unit `TestR_PYPI_008_AWheelsCoreMetadataIsStoredBesideIt`,
`TestR_PYPI_008_AFileIsServedImmutable`, `TestR_PYPI_008_TheCoreMetadataGoesOnlyWithItsWheel`; integration
`TestR_PYPI_008_AWheelsCoreMetadataBesideIt`, `TestR_PYPI_006_TheReadsTheDeleteAndTheYank`. The trash and the restore of a wheel take
the companion through `ItemsRestorer` and the cascade, which the kit's change case and the unit test drive; no integration case of this
format restores a wheel from the platform's trash can. A remote fetches a `.metadata` its upstream's page announced, checked against the announced SHA-256, and stores it as an item no
version links (PY-4); integration `TestR_PYPI_013_ARemoteServesAnUpstreamIndex`. A remote's `.metadata` is cached on its own: it neither
holds nor follows its wheel. A virtual serves a file and a `.metadata` through the member that holds them, by the engine's walk of the
tiers (PY-5, `virtualFile` of [handlers_virtual.go](../../../internal/formats/pypi/handlers_virtual.go)); integration
`TestR_PYPI_017_AVirtualRepositoryMergesItsMembers`. The download count of a `.metadata` read is held by the unit test's check that the companion is linked to
no version, not by an integration case.

- **A file** is served from its item (R-STOR-015): `Content-Type: application/octet-stream`, `Content-Length`, a strong `ETag`,
  `Repr-Digest`, `Range`, conditional requests, `Cache-Control: private, max-age=31536000, immutable` (a file never changes, R-PYPI-010;
  private, Q-PYPI-28). The malware gate decides it (R-MAL-013).
- **A wheel's core metadata** (PEP 658) is the `METADATA` of its `.dist-info`, byte for byte, served at `<file>.metadata` with the same
  headers. A local repository writes it as an item beside the wheel when the wheel is stored (as NuGet's `.nuspec` is, `commitNuspec` of
  [hooks.go](../../../internal/formats/nuget/hooks.go) [V]); a remote fetches it from the upstream when the upstream announced it, checked
  against the announced SHA-256. A source distribution gets none: its `PKG-INFO` may declare fields `Dynamic`, and pypi.org announces
  none for an sdist [V-live] (Q-PYPI-8).
- **The companion is no fetch of the version**: it is an item of the project's folder that is not linked to the version, so `FetchAnyFile`
  counts only the wheels and sdists (R-API-079). It goes with its wheel: a delete, a trash and a restore of the wheel take it
  (`ItemsEvent.Cascade` and `ItemsRestorer`, [hooks.go](../../../internal/formats/hooks.go) [V]). A raw write of a `.metadata` path is
  refused: only the format writes it. A delete of the companion while its wheel stays answers `409 conflict`; a delete of the project's
  folder takes both (Q-PYPI-27).

Acceptance criteria:

- Integration (`pypilocal`): a wheel's `.metadata` answers the bytes of its `METADATA`, whose SHA-256 is the page's `core-metadata`; an
  sdist's answers `404`; deleting the wheel removes both, restoring it from the trash brings both back; a download of the `.metadata`
  leaves the version's **Downloads** unchanged.

## The local class

### R-PYPI-009 · Upload through PyPI's upload API
Priority: **P1** · Covers: PKG-PYPI-005, PKG-PYPI-006, PKG-PYPI-029

Status: **Built** (PY-2, PY-5): [upload.go](../../../internal/formats/pypi/upload.go) and
[hooks.go](../../../internal/formats/pypi/hooks.go) over the table `pypi_files` (migration 00246, the data port
[internal/formatdata/pypi](../../../internal/formatdata/pypi/store.go)); unit `TestR_PYPI_009_AWheelAndAnSdistAreStored`,
`TestR_PYPI_009_TheFormIsChecked`; integration `TestR_PYPI_009_TheUploadAPI`. Through a virtual repository the upload goes to its
deploy target (PY-5, R-PYPI-018).

```mermaid
sequenceDiagram
    participant T as Twine, uv or Poetry
    participant Q as Quader (web/pypi-local)
    T->>Q: POST <repo> multipart: :action, protocol_version, name, version, filetype, sha256_digest, …, content
    Note over Q: Basic token, name ↔ version ↔ file name,<br/>deploy on the project (R-AUTHZ-006), its ownership
    Note over Q: stream content once: digests, size, quota
    Q->>Q: file name ↔ form ↔ METADATA (R-PYPI-005), announced digests (R-ARCH-014)
    Q-->>T: 200 (stored; or the same bytes again)
    T->>Q: POST the same file name, other bytes
    Q-->>T: 409 pypi_file_exists
```

- **The request.** `POST <repo>`, `multipart/form-data`, Basic credentials with any user name and a token (R-AUTH-001); an anonymous
  request answers `401` with the challenge. The fields Quader reads: `:action` must be `file_upload`, `protocol_version` `1`, `name`,
  `version`, `filetype` (`bdist_wheel` or `sdist`), `pyversion`, `metadata_version`, `md5_digest`, `sha256_digest`,
  `blake2_256_digest`, and `content` with the file's name as its `filename`. Every other field (the core metadata the client repeats)
  is read past and not stored: the metadata is read from the file (Q-PYPI-7). `attestations` is checked and kept by R-PYPI-026 and
  R-PYPI-027.
- **The bounds of the form**: everything of the body that is no byte of the file (boundaries, part headers, every field) is at most
  16 MiB together, else `413`; at most 64 KiB stand before a part's content, and a field Quader reads is at most 64 KiB, else `400`. How
  many fields there are does not matter. After a refusal no more of the body is read than the form had left
  ([Q-PYPI-110](#q-pypi-110--everything-of-an-uploads-body-but-the-file-counts-against-the-forms-16-mib)).
- **The order**: a form that names `:action`, `protocol_version`, `name` and `version` before `content`, as Twine does, is checked and
  decided before the file is taken: the name, the version and the type against the file name, `deploy` on every path the upload stores,
  the ownership of the project. A form that sends `content` first is decided after it
  ([Q-PYPI-111](#q-pypi-111--an-upload-is-decided-before-its-file-when-the-form-names-it-first)).
- **Digests** (Q-PYPI-5, Q-PYPI-24): `sha256_digest` (hex) and `md5_digest` (hex, or URL-safe base64 without padding) are checked
  against the digests the spool computed of the bytes as they were streamed, after the part ends and before anything is read of the
  archive; a mismatch answers `400 digest_mismatch` and stores nothing. An upload that sends neither answers `400 digest_required`.
  `blake2_256_digest` is not checked.
- **What is stored**: the file at `packages/<project>/<file>`, its companion (R-PYPI-008), the package and version rows, the file's row
  (`pypi_files`: digest, size, Requires-Python, the core metadata's digest, the upload time) and the version's facts from its first
  file (R-PYPI-021). The audit event is the platform's `package.published`.
- **Answers**: `200` with the body `OK` for a stored file and for the same bytes again (R-PYPI-010); `400` with the code for what the
  form or the file breaks; `403` without `deploy`; `409` for a file name taken (R-PYPI-010); `413` beyond the repository's limits; `403
  shadows_remote_package` or `503 shadow_check_unavailable` from the shadowing check (R-REPO-048). Each body is one line `<code>: <detail>`.
- An upload to a remote answers `405`; to a virtual repository it goes to the deploy target (R-PYPI-018).

Acceptance criteria:

- Integration (`pypilocal`, the requests as Twine sends them, files of a few hundred bytes): a wheel and an sdist stored; a wrong
  `sha256_digest` and a wrong `md5_digest` each `400`, nothing stored; a form without digests `400`; `:action=submit` `400`; an
  anonymous request `401` with the challenge; a reader without `deploy` `403`.
- Unit: forms without an end, each stopped at its bound (`TestR_PYPI_009_AFormWithoutEndIsBounded`); a refused upload spools nothing
  when the form names the file first (`TestR_PYPI_009_AnUploadIsDecidedBeforeItsFileIsKept`).

### R-PYPI-010 · A file name is published once
Priority: **P1** · Covers: PKG-PYPI-006

Status: **Built** (PY-2): the check of `pypi_files` under the package's lock in [hooks.go](../../../internal/formats/pypi/hooks.go),
and before the commit in [upload.go](../../../internal/formats/pypi/upload.go); unit `TestR_PYPI_010_AFileNameIsPublishedOnce`,
integration `TestR_PYPI_010_AFileNameIsPublishedOnce`. A delete of a version's last file takes the version (its package row stays).

- **The same bytes again answer `200`** and change nothing: a client's retry after a lost answer succeeds.
- **Other bytes under a stored file name answer `409 pypi_file_exists`**, also for a holder of `overwrite` (Q-PYPI-5). Twine
  stops on the `409` [V-e2e]. A file's hash is in lock files (`uv.lock`, `poetry.lock`, pip's `--require-hashes`)
  and in every page a client cached; a replaced file breaks every one of them.
- **A deleted file name stays taken**: the delete leaves a tombstone of the name and its digest, as npm's unpublish does
  ([npm.md](npm.md) R-NPM-008) and as pypi.org does. The same bytes are accepted again (a restore from the trash, or the same build
  uploaded anew); other bytes answer `409`. A new version is the way to replace a broken file.
- A second file of a version (another wheel, the sdist) is accepted at any time: a version is open for files, as on pypi.org.

Acceptance criteria:

- Integration (`pypilocal`): the same upload twice `200` twice, one item; other bytes `409` for a holder of `overwrite`; after a delete
  other bytes `409` and the same bytes `200`.

### R-PYPI-011 · A distribution deployed through the screen or through `/files/`
Priority: **P1** · Covers: PKG-PYPI-008

Status: **Built** (PY-2, PY-7): `RawDeploy` and `ScreenPublish` of [upload.go](../../../internal/formats/pypi/upload.go); unit
`TestR_PYPI_011_ADeployThroughFilesIsTheUpload`, `TestR_PYPI_011_ADeployIsDecidedBeforeItsBodyIsKept`, integration
`TestR_PYPI_011_ADeployThroughFiles`. The screen's **Upload package**: [pypi-api.ts](../../../web/src/app/api/pypi-api.ts) and
[pypi-upload-dialog.ts](../../../web/src/app/features/repositories/content/pypi-upload-dialog.ts), web units `pypi-api.spec.ts` and
`pypi-upload-dialog.spec.ts`; the render seed uploads its project so (`web/e2e/renders/pypi.ts`). The result links the project, not the
version: the version's normal form may differ from the file name's (`1.17.0` is `1.17`).

- **The screen** uploads through `/files/` (`ScreenPublisher` of a `RawDeployer`, R-NPM-036's mechanism, Q-PYPI-25): **Upload** on a
  local repository's page takes a `.whl` or `.tar.gz` and puts it below the repository's `/files/` address, which runs the deploy below.
- **A `PUT` through `/files/`** of a file whose name is a wheel's or an sdist's becomes the format's upload (`RawDeployer`, R-NPM-036's
  mechanism): the form's fields are taken from the file's own name and metadata, the digest is Quader's, and the file is stored at its
  canonical path whatever path the `PUT` named; the answer is `/files/`'s `201` with that path in `Location`. Any other name answers
  `400 invalid_filename`. The name says the project and the version, so whether the caller may publish them is decided before the body
  is taken ([Q-PYPI-112](#q-pypi-112--a-deploy-through-files-is-decided-on-its-file-name-before-its-body-is-taken)).

Acceptance criteria:

- Integration (`pypilocal`): `PUT /files/<p>/pypi-local/anything/six-1.17.0-py2.py3-none-any.whl` stores
  `packages/six/six-1.17.0-py2.py3-none-any.whl` and its version; the project page lists it.

### R-PYPI-012 · Deleting, and yanking a version
Priority: **P1** · Covers: quader-only

Status: **Built** (PY-3) over the platform's state and operation (PY-P2, R-API-085): `Yank` of
[yank.go](../../../internal/formats/pypi/yank.go) keeps a version's yank in `pypi_yanks` (migration 00247), the pages and the version's
details show it; the kit's `YankFixture`; unit `TestR_PYPI_012_AYankIsShownOnThePagesAndInTheView`; integration
`TestR_PYPI_006_TheReadsTheDeleteAndTheYank` (the yank by a holder of `deploy`, `403` for a reader, the details' `yanked`, the unyank, the delete
of a version's last file, which takes the version and its companion, and of the project's folder). The `409` on a remote is the
platform's, held by its operation's test and shown on a PyPI remote by `TestR_PYPI_013_ARemoteServesAnUpstreamIndex` (PY-4). The mark, the banner and the act on the screens are the platform's (R-API-085, Q-UI-2016).
The copy and the move (M8-6): [copy.go](../../../internal/formats/pypi/copy.go); kit check 31, unit
`TestR_PYPI_012_ACopiedReleaseKeepsItsFilesCompanionsAndYank`, `TestR_PYPI_012_ACompanionThatArrivesLaterIsNamed`, the case R-PYPI-012 of the
integration test above (a project's folder copied with its core metadata and a yank, and again `unchanged`) and that of
`TestR_PYPI_026_AnUploadsAttestationsAreCheckedBeforeTheFileIsStored` (a provenance brought to a held wheel). Out of a remote (SW-9, LO-44): `renewRemote` and `sourceYank` of the same file
over the data port's `StoredPage`, `StoredPageState` and `BackgroundUpstream`; unit
`TestR_PYPI_012_ACopyOutOfARemoteTakesTheUpstreamsYankAndCoreMetadata`,
`TestR_PYPI_012_ACopyOutOfARemoteWhoseUpstreamDoesNotAnswerRefusesAStalePage`, the cases R-PYPI-012 of
`TestR_PYPI_013_ARemoteServesAnUpstreamIndex` (a yanked release copied with the `.metadata` it fetched; offline, a page past its period
refused with `pypi_page_stale` as Quader's own doing, one within it copied). Why a page was not renewed (SRF-PYPICOPYSIDE-1): `Renew` of
[copy_renew.go](../../../internal/formathost/copy_renew.go); unit `TestR_STOR_019_ADocumentACopyCouldNotRenewSaysWhoseFailureItWas`,
`TestR_STOR_019_ADocumentAnsweredWithoutItsRenewalSaysWhy`. A remote's own
yank (SW-30): `recordPageYanks` and `recordFileYank` of [remote_yank.go](../../../internal/formats/pypi/remote_yank.go) over the data
port's `SetRemoteYanks`; unit `TestR_PYPI_012_ARemoteMarksTheVersionsItsUpstreamYanked`, the cases R-PYPI-012 of
`TestR_PYPI_013_ARemoteServesAnUpstreamIndex` (the remote's version details yanked before the copy, unyanked after the upstream lifts it);
the banner's word is the platform's (Q-UI-2148).

- **Delete** is the platform's: a file, a version (all its files) or a project, by a holder of `delete`, through the items API, the
  package API or the screens (R-STOR-018); each leaves the tombstones of R-PYPI-010 and takes the companions (R-PYPI-008).
  A file deleted, uploaded again and deleted again has one row for its two files in the trash can: a purge of one leaves the row to the
  other, live or trashed ([Q-STOR-857](../storage.md#q-stor-857--the-item-store-tells-a-hook-what-another-file-still-holds)).
- **Yank** (PEP 592, Q-PYPI-9): a version of a local repository is yanked with an optional reason of at most 512 characters, and
  unyanked, through the platform's operation of yanked versions ([api-and-ui.md](../api-and-ui.md) R-API-085, Q-UI-2016) by a holder of
  `deploy` on the project, and of `manage` too where the version is a copy of an upstream's
  ([Q-REPO-233980](../repositories-and-proxy.md#q-repo-233980--a-copy-out-of-a-remote-is-not-checked-against-that-remote-where-it-hides-nothing-of-it)).
  Every file of the version is then served with `data-yanked` and `yanked` (R-PYPI-007); the files stay
  downloadable, and pip and uv install a yanked version only for an exact pin. The audit event is `package.metadata_changed` with the
  change `yank` or `unyank`.
- **A remote's yank is its upstream's** ([Q-PYPI-63](#q-pypi-63--a-remote-records-its-upstreams-yank-at-each-fill)): each fill of a
  project's page records it on the versions the remote holds, in the row a local yank takes, without an audit event; a version is yanked
  when a file of it the remote holds is listed yanked, with the first reason such a file names, and loses the yank when the upstream
  lifts it. The reason is kept without control characters and cut at 512 characters
  ([Q-ARCH-1585](../architecture.md#q-arch-1585--an-upstreams-yank-reason-is-cleaned-where-the-page-is-parsed-a-debian-coordinate-list-is-counted-before-its-loop)).
  A version a file's fill creates takes the yank the stored page lists for that file. A virtual shows its members'. The
  operation answers `422 not_applicable` on both. The page a client reads carries the upstream's `data-yanked` as it is stored. The
  remote's package and version screens renew a page past its period themselves (Q-PYPI-70).
- A yanked version is marked **Yanked**, with its reason, in every place R-API-085 marks a deprecated one; a remote's version page says
  **Yanked upstream.** ([api-and-ui.md](../api-and-ui.md) Q-UI-2148).
- **Copy and move** (R-STOR-019, R-STOR-119): a release's closure is its files with the companions the source holds beside them, the
  core metadata and the provenance ([Q-PYPI-58](#q-pypi-58--a-copied-release-takes-the-companions-the-source-holds), ADR-494); a copy
  cannot rename (`422 rename_not_supported`): the format states no `CopyRenames` ([storage.md](../storage.md) Q-STOR-771), and the format
  list's `renames` is false. The target stores it as an upload of the same files: the project's claim for the caller
  (Q-STOR-762), a new version with the source's facts and its yank, or the files a held version lacks with that version's own yank
  ([Q-PYPI-59](#q-pypi-59--a-yank-travels-with-a-new-version-a-held-version-keeps-its-own)); `package.published` with `copiedFrom`. A
  file name the target holds or held with other bytes refuses the release with `pypi_file_exists`, `overwrite` included (R-PYPI-010), and
  so does another companion of a file it holds ([storage.md](../storage.md) Q-STOR-862). What joins a held version needs the project's
  ownership, as its upload does (Q-STOR-861).
  The pages follow the rows; nothing else is written. A move leaves the source's tombstones.
- **Out of a remote** the closure first renews the project's page when it is past its period (the remote's
  `cache.metadataTtlSeconds`, 600 s by default) and fetches the `.metadata` of each wheel the remote has not stored, as background
  requests of the remote within 30 s; the new version takes the yank that page lists
  ([Q-PYPI-61](#q-pypi-61--a-copy-out-of-a-remote-reads-the-upstreams-yank-from-the-page-it-renews-at-the-copy),
  [Q-PYPI-62](#q-pypi-62--a-copy-out-of-a-remote-fetches-the-core-metadata-of-a-wheel-the-remote-has-not-stored)). A page that
  could not be renewed refuses the release with `pypi_page_stale` (`409`): its yank is not known
  ([Q-PYPI-64](#q-pypi-64--a-copy-out-of-a-remote-refuses-a-release-whose-page-the-upstream-did-not-renew)). The message says why, whose
  failure it was and whether copying again can help, in `text` and in the member `fetch`
  ([Q-PYPI-7170](#q-pypi-7170--a-copy-says-why-the-page-was-not-renewed-through-the-one-classification-and-the-refusal-is-a-conflict)). A wheel whose `.metadata`
  did not come is copied without it: the target's page lists it without `core-metadata`, so uv and pip download the whole wheel to resolve
  it. A copy that brings a core metadata or a provenance for a file the target holds writes its digest into the file's row, so the project's
  page announces it ([storage.md](../storage.md) Q-STOR-90200). A release with a file an upload would refuse (`pypi.unread`) is refused
  with `upload_would_be_refused`, the file and the reason
  ([Q-STOR-2210](../storage.md#q-stor-2210--a-remote-marks-a-file-an-upload-would-refuse-and-no-copy-takes-it)).

```mermaid
flowchart LR
  V["source release"] --> R{"remote?"}
  R -->|"yes"| U["renew the page if past its period,<br/>fetch missing .metadata"]
  R -->|"no"| CL
  U --> S{"page current?"}
  S -->|"no"| X["refused: pypi_page_stale,<br/>why, whose failure, copy again?"]
  S -->|"yes"| CL["VersionClosure:<br/>files + .metadata + .provenance"]
  CL -->|"engine links blobs"| T["target items"]
  T --> CP["copier: claim, version, file rows,<br/>yank (row, or a remote's page)"]
  CP --> P["simple index and JSON<br/>computed at the next read"]
```

Acceptance criteria:

- Integration (`pypilocal`): a yank with a reason makes the page's entries carry it, an unyank removes it; on a remote `409`; a holder of
  `read` alone `403`.
- Integration (`pypiremote`): a release the upstream yanked, copied out of the remote before a client read its `.metadata`, is yanked in
  the target with the upstream's reason, and its wheel is listed with `core-metadata` and serves it. The remote's version details carry
  the upstream's yank, and the next fill of the page after the upstream lifted it unyanks the version. While the remote is offline, a
  copy of a release whose page is past its period is refused with `pypi_page_stale`, `fetch.side` `quader`, `fetch.code`
  `not_cached_offline` and `fetch.retry.reason` `repeats`, its text naming no upstream; one whose page is within it is copied.

## The remote class

### R-PYPI-013 · A remote reads a simple index and serves its files from Quader
Priority: **P1** · Covers: PKG-PYPI-017, PKG-PYPI-018

Status: **Built** (PY-4) over the engine's document-first fill (PY-P1, Q-REPO-552): the request, `PrepareFill`'s URL map, the digest
`BeforeArtifact` holds a fill to, `Rewrite`, `OnFill` and `DocumentNamedArtifacts` of [remote.go](../../../internal/formats/pypi/remote.go),
the parse of both forms of [parse.go](../../../internal/formats/pypi/index/parse.go), the fill's read of a file's core metadata
([remote_fill.go](../../../internal/formats/pypi/remote_fill.go)) and the rows of `commitFill`
([hooks_remote.go](../../../internal/formats/pypi/hooks_remote.go)); unit `TestR_PYPI_013_PyPIOrgsTwoFormsParseToOneModel`,
`TestR_PYPI_013_ThePageFactsAndWhatIsRefused` over pypi.org's two forms of six's page (fixtures of about 1.1 KB); the kit's checks 4, 21,
23, 24 and 28; integration `pypiremote` (`TestR_PYPI_013_ARemoteServesAnUpstreamIndex`, the counting stub
[test/pypistub](../../../test/pypistub/stub.go)). A left-out file is not counted: no counter of left-out files exists to count it in.

```mermaid
sequenceDiagram
    participant C as pip
    participant Q as Quader (web/pypi-remote)
    participant I as pypi.org/simple/
    participant F as files.pythonhosted.org
    C->>Q: GET simple/six/
    Q->>I: GET six/ (Accept: v1+json, then html)
    I-->>Q: 200 JSON (files with absolute URLs and sha256)
    Note over Q: store the page; record packages/six/<file> → its URL (R-REPO-043)
    Q-->>C: 200 Quader's page, URLs ../../packages/six/<file>#sha256=…
    C->>Q: GET packages/six/six-1.17.0-py2.py3-none-any.whl
    Q->>F: GET /packages/…/six-1.17.0-py2.py3-none-any.whl (no credential)
    F-->>Q: 200, SHA-256 checked against the page's
    Q-->>C: 200, stored as an item
```

- **The upstream URL is the index URL** (Q-PYPI-10): what pip's `index-url` would name: `https://pypi.org/simple/`, a private
  index's URL whatever its last segment, PyTorch's `https://download.pytorch.org/whl/cu121/`. A project page is
  `<url><project>/`. There is no index suffix and no scoped path: each is a URL of its own.
- **Asking the upstream** (Q-PYPI-11): `Accept: application/vnd.pypi.simple.v1+json, application/vnd.pypi.simple.v1+html;q=0.2,
  text/html;q=0.01`. The page is stored as it came (R-REPO-043), JSON or HTML, and served in the form the client asks (R-PYPI-006). An
  answer of another type, or one that does not parse as a page, answers `502 upstream_error` and stores nothing; what Quader's reader refuses of a page is Quader's refusal (R-CUR-034). A major `api-version`
  above 1 is refused alike; a higher minor version is read. A page above 64 MiB or 100,000 files (links, in HTML) is refused in Quader's
  name, the files counted while they are read
  ([Q-ARCH-1583](../architecture.md#q-arch-1583--a-pypi-page-is-read-up-to-100000-files-a-terraform-list-up-to-20000-versions)).
- **The files are Quader's addresses** (R-REPO-043): each file's URL, resolved against the page's URL, is recorded for
  `packages/<project>/<file>`; a URL on a host that is neither the upstream's nor in `extraHosts` answers `502 foreign_host_denied` when
  the file is asked for. The preset carries `files.pythonhosted.org`, which receives no credential. A file whose name does not parse as
  the project's wheel or sdist (R-PYPI-005: an egg, an `.exe`, another project's name) is left out of the page, as pip skips it.
- **A file's address is the page's** (Q-REPO-552, PY-P1): pypi.org's file paths are hashes no rule derives. A request for a file whose
  path the URL map holds no row for (a lock file's URL after the remote's pages were cleaned up) makes the engine fill the project's page
  first and read the map again; still none answers `404` without a request to a derived address.
- **Digests bind**: the page's `sha256` is the expected digest of the file, and the core metadata's of its `.metadata`; a mismatch
  answers `502` and stores nothing (`checksumAlwaysVerified`). A page whose entry has no SHA-256 leaves its file unverified (H-3250).
- **Periods**: a page is fresh for `cache.metadataTtlSeconds` (`600`, Q-PYPI-12) and revalidated with its `ETag` after it; an unknown
  project is remembered `1800` s (`cache.notFoundTtlSeconds`). A file and its `.metadata` never change.
- **Yank, Requires-Python, core metadata and upload time** come from the upstream page, as the page is fresh; the yank is also recorded
  on the remote's version rows (R-PYPI-012, Q-PYPI-63). A person's screen of the project renews a page past its period in the background
  and shows the yank it brings in place ([Q-PYPI-70](#q-pypi-70--a-remotes-screen-renews-the-projects-page-it-shows-the-yank-from)).
- **What a remote stores** is a project row, version rows and file rows from the files it stored, so the screens, the scans and the
  cleanup rules see a remote's versions as a local's, and its project list names what it holds (Q-PYPI-14). The fill reads a wheel's or
  an sdist's core metadata from the spooled file (`FillInspector`, streamed to the client meanwhile) and the commit writes from it what an
  upload's first file writes: the version's attributes and its rows of the runtime and the dependencies (`PutVersionFacts`, R-PYPI-021,
  R-PYPI-023), the file's properties and Requires-Python (`OnCommit` of the fill, not `OnFill`, which runs for the page). A file whose
  metadata the reader refuses, or whose metadata names another project or version, is stored as it came, with the facts its file name
  tells and the property `pypi.unread`, the code an upload of it answers: no summary, no Requires-Python, its version matched against
  advisories by its name and version alone, its bytes held to the page's SHA-256 where the page names one (H-3250); a copy of its release is
  refused (R-PYPI-012) until a later release reads the stored file and takes it
  ([Q-STOR-8750](../storage.md#q-stor-8750--a-marked-file-is-read-again-once-per-release-and-after-its-limits-changed)); that read asks for
  no provenance again. A file the remote holds that the upstream's page no longer lists stays on the remote's page (Q-REPO-494).
- **The mark of a version the index no longer offers** ([R-REPO-079](../repositories-and-proxy.md#r-repo-079--a-version-the-upstream-no-longer-offers-says-so)): a stored simple page names the versions of its files, so a held version
  none of its files names is marked and one it names again loses the mark; the index's 404 or 410 for the page marks every held version
  of the project.
- **Who reads what is stored** is Quader's alone: an upstream's account decides only what the remote may fetch; once stored, a file is read
  by whoever the remote's members, visibility and grants allow ([CLAUDE.md](../../../CLAUDE.md), "A remote's restrictions end where the
  data is stored").

Acceptance criteria:

- Integration (`pypiremote`, the counting stub `test/pypistub` serving a page in JSON and in HTML and two files of 300 bytes on a second
  host name): a project page through the remote twice, one upstream request; a file once fetched and then served with no request; a file
  on a host outside `extraHosts` `502`; a wrong SHA-256 `502`; an HTML-only upstream served as JSON to a client that asks for it; a file
  asked first, before its page, served after one page request and one file request (PY-P1); an unknown project `404`, then none for 1800
  s; an egg on the page left out; the version row of a cached file described from its core metadata; the purger of R-BAK-008 empties the
  cache, and the first request afterwards asks the page and the file again.

### R-PYPI-014 · Remote: the preset, the connection test, the probe and the catalogue
Priority: **P1** · Covers: PKG-PYPI-017

Status: **Built** (PY-4, PY-5, PY-7): the preset and its well-known repository (`remoteFacts` of
[format.go](../../../internal/formats/pypi/format.go)), the probe (`handleRemoteFile` of
[handlers_remote.go](../../../internal/formats/pypi/handlers_remote.go)), the catalogue and `VersionProbe`
([catalogue.go](../../../internal/formats/pypi/catalogue.go)), the download unit; unit `TestR_REPO_065_WhatAProbeOfPyPIIs`, the kit's
checks 22 and 28, the tables of `internal/formats/all`. A probe names every file of its version the page lists and each wheel's announced
`.metadata` (R-PYPI-016), as `VersionProbe` does:
the version is the download (the kit's check 28). Through a virtual repository (PY-5) a probe names the files of the version the merged
page takes from the probed file's member, the member the host decides the probe on (`virtualVersionFiles` of
[handlers_virtual.go](../../../internal/formats/pypi/handlers_virtual.go)); unit
`TestR_REPO_065_WhatAProbeOfPyPIIsThroughAVirtualRepository`. The hint (PY-7): `ProbeHint` of
[probe_hint.go](../../../internal/formats/pypi/probe_hint.go), the code `pypi_simple_index_expected` of the API and its words
(`connection-test-words.ts`), unit `TestR_PYPI_014_TheHintNamesTheIndexURL`, the render `new-pypi-remote`. An HTML answer is a simple index
when it declares `pypi:repository-version` (PEP 629) or holds links and no script and no form; a JSON answer when it has `projects`.

- **The preset** `pypi` (R-REPO-062): display name **PyPI**, `https://pypi.org/simple/`, `extraHosts` `files.pythonhosted.org` without the
  credential, the default; its well-known repository `upstream/pypi` exists from the release that brings the format (R-REPO-066).
- **The connection test** asks the upstream URL itself (`probePath` `""`), the project list, and reads at most 64 KiB of it
  (`maxProbeBody`, [probe.go](../../../internal/proxy/upstream/probe.go) [V]). The format's hint (`ProbeHinter`, ADR-329) says, for an
  answer of `text/html` without a simple index's anchors or JSON without `projects`, a sentence that names the address: "This is not a
  simple index; index URLs usually end in /simple/ (try https://pypi.org/simple/)", the URL with `simple/` appended when it does not end so.
  The hint fails the test's stage Format. The hint reads answers of `2xx`, `400` and `404`; a refusal, a limit and a server's failure say nothing
  of the address.
- **The probe** (R-REPO-065, Q-PYPI-15): `HEAD` of `pypi.file.get`, "a HEAD of a distribution file". The project page and the
  `.metadata` are no probe: uv reads the core metadata of many candidate versions while it resolves [I], and each would start a download.
- **The catalogue** (R-CUR-007, Q-PYPI-16): the lookup by exact name reads the project page; `NoSearch` "pypi.org offers no search API;
  its XML-RPC search is disabled"; `NoLevels` "a project name has no levels". `VersionProbe` names a version's files. The lookup
  takes a project's name and the requirement `name==version` of pypi.org's pip command (the version left out), and pypi.org's remote
  links its site's search ([R-CUR-029](../remote-curation.md#r-cur-029--where-the-upstream-answers-no-search-the-tab-upstream-links-the-providers-own-search-and-says-how-to-enter-a-name)).
- **The download unit** is a version (`DownloadUnitVersion`): the wheel and the `.metadata` one caller fetches for one version are one
  download in the drawer.

Acceptance criteria:

- Unit (`pypi`, `TestR_PYPI_014_TheHintNamesTheIndexURL`): `https://pypi.org/`'s HTML front page gives the hint and the URL; a project
  list gives none.
- Kit: checks 19 and 22 run over the probe and the catalogue.

### R-PYPI-015 · Remote: delivery rules, the shadowing check and the account
Priority: **P1** · Covers: quader-only

Status: **Built** (PY-4): `remotePage` and `deliveredFiles` of [handlers_remote.go](../../../internal/formats/pypi/handlers_remote.go),
the engine's refusal of a held-back file, the remote's `PackageDocumentPath` for the shadowing check, the host rule of the upstream
client; the kit's check 23; integration `TestR_PYPI_013_ARemoteServesAnUpstreamIndex` (its subtest `R-PYPI-015 …`).

- **Delivery rules** (R-CUR-001) act on the normalized project name and the canonical version: a project a rule does not deliver answers
  the platform's `403 not_allowed_in_repository` for its page before the upstream is asked (R-CUR-004, the kit's check 23), and a version
  it holds back is left out of the page with its files; a held-back file answers `403` alike.
- **The shadowing check** (R-REPO-048) reads `simple/<project>/` on a remote member (`PackageDocumentPath`): `200` serves the name,
  `404` and `410` do not. pypi.org answers `404` for an unknown project [V-live].
- **An account** (`authMode: basic`) is sent to the upstream's origin only; `files.pythonhosted.org` never receives it. A private index
  whose files live on another host that needs the credential lists that host in `extraHosts` with the credential (R-REPO-024).

Acceptance criteria:

- Integration (`pypiremote`): a rule that holds back `1.1` leaves its two files out of the page; the stub's file host saw no
  `Authorization`.

### R-PYPI-016 · Remote: a mirror of named projects or of the upstream's list
Priority: **P1** · Covers: quader-only

Status: **Built** (PY-8, PY-14): `MirrorMethods`, `MirrorNames` and `MirrorPlan` of [mirror.go](../../../internal/formats/pypi/mirror.go),
the list's parse `ParseList` of [list.go](../../../internal/formats/pypi/index/list.go), a version's paths `entryPaths` of
[remote.go](../../../internal/formats/pypi/remote.go); unit
`TestR_PYPI_016_TheListIsReadWithinItsBoundAndPagedByTheScope`, `TestR_PYPI_016_ThePlanOfAProjectIsItsPagesFiles`; the kit's check 28
(a pass and a download ahead store the same files of a version); integration `pypiremote` (`TestR_PYPI_013_…`, its subtest
`R-PYPI-016 …`).

```mermaid
flowchart LR
  P["a pass (R-REPO-051)"] --> M{"method"}
  M -- "listing (auto's first)" --> X{"every include pattern<br/>an exact name?"}
  X -- yes --> N0["no request: the engine<br/>adds the exact names"]
  X -- no --> L["GET &lt;url&gt;, JSON first,<br/>at most 128 MiB"]
  L --> A["names the scope admits,<br/>normalized, sorted,<br/>10,000 a page"]
  M -- names --> E["the include patterns<br/>without a wildcard"]
  A & E & N0 --> PL["plan: simple/&lt;project&gt;/ through the remote<br/>→ every wheel and sdist, newest version first"]
  PL --> MD["after a wheel: its &lt;file&gt;.metadata<br/>where the page announces a SHA-256"]
```

- **Methods** (R-REPO-051, Q-PYPI-17): `listing` and `names`; no `feed`, as pypi.org's change log is its deprecated XML-RPC API.
  `listing` reads the index URL's own project list (PEP 503, PEP 691) with JSON asked first, at most 128 MiB (`MaxListBytes`; pypi.org's
  is 47 MB [V-live]); a list above the bound fails the pass's discovery, and `discovery: names` mirrors such an index. The list is read
  once for each page of up to 10,000 names the scope admits (Q-PYPI-57). A scope whose every pattern is an exact name reads no list: the
  engine adds those names to every full pass. An index that answers its list with `404` ends a listing pass `discovery_unavailable`.
- **The plan** of a project is every wheel and sdist its page lists, read through the remote as a client's page is (R-REPO-051), newest
  version first by PEP 440, a pre-release marked, each with the page's size; the engine applies the version bounds. A yanked file is
  planned as any other (Q-PYPI-56).
- **A wheel's core metadata** follows the wheel in the plan where the page announces it with a SHA-256 (PEP 658, PEP 714), of unknown
  size; an sdist has none. The download ahead (`VersionProbe`) and a probe name the same, so both store a version alike (the kit's check
  28), and an installer that reads the page's announcement finds the `.metadata` while the upstream is unreachable. Its fill is held to
  the announced digest, as a client's is (`BeforeArtifact`, R-PYPI-013).
- **The bound** (R-REPO-052, Q-REPO-323): a mirror of the preset's URL needs include patterns with a literal part or `maxBytes`. Bounded by
  `maxBytes` alone, its scope admits pypi.org's whole list, several hundred thousand projects [I]: a pass reads the list once per 10,000
  of them and asks each one's page until the bytes reach the bound and the pass ends `bound_reached`.

Acceptance criteria:

- Unit (`pypi`): the list in both forms paged by the scope, a scope of exact names without a request, a list refused for its API version or
  its form, `404` as the method unavailable; the plan of a page of seven entries, a wheel's announced `.metadata` in it and an sdist's not.
- Integration (`pypiremote`): a pass with `include: ["mir*"]` reads the stub's list once, the page of `mirrored` once and stores its two
  files and the wheel's `.metadata` with one request each; it asks no other project's page, and a read of a stored file afterwards asks
  the stub nothing. With the stub stopped, the `.metadata` is served with the digest the page announces.

## The virtual class

### R-PYPI-017 · Virtual: the project list and the project pages merged
Priority: **P1** · Covers: PKG-PYPI-019

Status: **Built** (PY-5): the adapter of [virtual.go](../../../internal/formats/pypi/virtual.go) (`Strategy`, `LocalDocument`,
`Merge`, `ArtifactPrefix`) under the platform's virtual engine, the list, the page and the file of
[handlers_virtual.go](../../../internal/formats/pypi/handlers_virtual.go); unit
`TestR_PYPI_017_APageTakesEachFileFromTheFirstMemberThatHasIt`, `TestR_PYPI_017_ThePagesOfAVirtualRepository`, the kit's check 5 over a
local and a remote member; integration `pypivirtual` (`TestR_PYPI_017_AVirtualRepositoryMergesItsMembers`).

```mermaid
flowchart LR
  C["GET simple/six/ on the virtual"] --> P{"the engine's plan<br/>claims, pins, patterns, read"}
  P --> L["local member<br/>LocalDocument: its rows"]
  P --> R["remote member<br/>its stored page + the files it holds"]
  L & R --> M["Merge: by file name,<br/>first member wins (tier, position)"]
  M --> F["the caller's read<br/>per member (PathsAllowed)"]
  F --> O["HTML or JSON, relative URLs"]
```

- **Strategy `Merge`** (R-REPO-019): a project page is the union of the members' files, each file name taken from the first member that
  has it in the resolution order (tier, position) (Q-PYPI-18). Its facts (hash, yank, Requires-Python, core metadata) are that member's.
  The upload time of a file of a copied version is the one the first remote member lists for it, where one does: uv's `--exclude-newer`
  chooses by it ([Q-REPO-233980](../repositories-and-proxy.md#q-repo-233980--a-copy-out-of-a-remote-is-not-checked-against-that-remote-where-it-hides-nothing-of-it)).
  Unit: `TestR_PYPI_017_ACopyHasTheUploadTimeOfItsUpstream`, `TestR_PYPI_017_TheMembersPartNamesItsCopies`.
  The project list is the union of the members' names.
- **Claims decide first**: a project a local member holds is claimed (R-REPO-023), so no remote member is consulted for it and a public
  project of the same name cannot add a higher version to the page (dependency confusion). A project that no claim covers is merged over
  every member (H-3252).
- A member that cannot answer (an upstream failing, the circuit open) leaves its files out and the page says nothing of it; a member
  whose page is stale is merged with what it stored (R-REPO-019).
- Files are served from the member that has them; their URLs are the virtual repository's own (R-PYPI-006, relative).
- **As built** (PY-5): the merged document is the caller-independent merge of the members the plan admits, cached by the engine; each
  file carries its member's key, and the caller's read is decided per member on the merged files at each request, so a path pattern of a
  grant on one member does not hide another member's file. A yank, Requires-Python and the core metadata's hash are the serving member's
  entry. A remote member that the caller may not fill contributes only versions it holds (`CachedVersions`, R-AUTHZ-008), and a remote
  member's delivery rules decide its files (R-CUR-001). A member that cannot answer contributes the files it holds (Q-REPO-500). The
  project list takes each member's own list (a remote's is what it stored, Q-PYPI-14), less a name its delivery rules do not deliver and a
  name the claims, pins and patterns keep away from that member (that very name,
  [Q-CUR-2660](../remote-curation.md#q-cur-2660--an-exact-name-is-kept-from-a-member-only-where-it-is-protected-itself)); a nested
  virtual member is not asked for the list.

Acceptance criteria:

- Integration (`pypivirtual`, a local and a remote on the stub): `six` in both merges to the local's files first and the remote's other
  file names; a project `acme-tools` published to the local hides the stub's `acme-tools 99.0`; the merged list names the union.

### R-PYPI-018 · Virtual: uploads go to the deploy target
Priority: **P1** · Covers: PKG-PYPI-019

Status: **Built** (PY-5): the upload route and `/files/` are write routes of the class local, which the platform's dispatch sends from a
virtual repository to its deploy target (R-REPO-021) with the target's checks; the format adds no code for it. The read per member is
`readable` and `virtualList` of [handlers_virtual.go](../../../internal/formats/pypi/handlers_virtual.go). Integration `pypivirtual`
(`TestR_PYPI_017_AVirtualRepositoryMergesItsMembers`: Twine's form and `/files/` through the virtual land in its target and are on the
merged page; without a target `405 no_deploy_target`; a grant whose path pattern excludes `packages/acme-tools/**` reads `404` for its page
and a list without it).

- The virtual repository's URL is an upload URL: a `POST` goes to its deploy target as an upload to that local repository, with the
  target's checks, and answers `405` without a target (R-REPO-021). Twine, uv and Poetry need one URL to install and publish.
- Name and path patterns of grants (R-AUTHZ-005) and hidden existence (R-AUTHZ-016, R-AUTHZ-017) act per member (R-AUTHZ-009): a file the caller may not read in
  its member is not on the virtual page, and a project with no readable file answers `404` as an unknown one.

Acceptance criteria:

- Integration (`pypivirtual`): an upload to the virtual repository lands in its target and is on the merged page; without a target
  `405`; a caller whose grant excludes `packages/acme-tools/` sees `404` for its page.

## Clients and screens

### R-PYPI-019 · pip, uv, Poetry and Twine
Priority: **P1** · Covers: PKG-PYPI-022, PKG-PYPI-023, PKG-PYPI-024, PKG-PYPI-025

Status: **Built** (PY-9): the four cases of `TestR_PYPI_019_FourClients` and the smoke test `TestR_PYPI_019_PyPIClients` in
[pypi_test.go](../../../test/e2e/pypi_test.go), the image of [test/e2e/pypiclients](../../../test/e2e/pypiclients) with pip 26.3.1,
uv 0.13.15, Poetry 2.5.3 and Twine 7.0.0 on Python 3.15 (`E2E_PYPICLIENTS_*` of [versions.env](../../../tools/versions.env)), the stub
in the cluster from [deploy/dev/pypistub.yaml](../../../deploy/dev/pypistub.yaml), the leg `e2e (pypi)` and the nightly's `format-pypi`
([e2e.md](../../developer/e2e.md#the-pypi-tests)).

What each client does on the wire that no other does, and the one e2e case that shows it (R-PYPI-025). [V-e2e]: seen in runs of the set
`pypi` with those releases on 2026-12-12; Twine's `--skip-existing` and uv's `--check-url` alone only in its first form, which the set no
longer runs, and Twine's refusal also read in its `settings.py`.

| Client | Installs | Publishes | Its own difference |
|---|---|---|---|
| pip | the index URL; JSON by `Accept` | — | sends the credential `.netrc` holds for the index's host with its first request, no `401` before it [V-e2e]; with `--no-input` and no keyring the `401` ends it without a prompt [V-e2e]; installs with `--require-hashes` against the wheel's SHA-256 [V-e2e] and checks the `#sha256=` fragment |
| uv | the index URL; JSON, and `.metadata` before a wheel: `uv lock` reads the core metadata and no wheel, `uv sync` the wheel once [V-e2e] | `uv publish --index <name>`, the index's `publish-url`; token as `__token__` | `--index <name>` reads the index as the check URL with the index's credential and skips a file it holds [V-e2e]; it uploads with that credential too, `UV_PUBLISH_TOKEN` is not needed [V-run]; `--check-url <index>` alone reads it without a credential, takes the `401` and uploads again [V-e2e] |
| Poetry | a source of priority `primary`; JSON: `Accept: application/vnd.pypi.simple.v1+json, */*;q=0.1` [V-run] | `poetry publish -r <name>` | its own multipart form; installs through the virtual repository what it published into the deploy target [V-e2e] |
| Twine | — | `twine upload -r <name>` (`~/.pypirc`) or `--repository-url <repo>` | sends `sha256_digest` and `blake2_256_digest`, no MD5 [V-run]; prints the `409` and Quader's text and stops [V-e2e]. Twine 7 refuses `--skip-existing` for any index but pypi.org's and test.pypi.org's before it sends a request [V-e2e] |

- setuptools and distutils produce the wheels and sdists; their `setup.py upload` and `register` are not supported, as pypi.org no longer
  supports them [I]. Pipenv reads pip's index settings and is not a client of its own.

Acceptance criteria: R-PYPI-025's e2e set.

### R-PYPI-020 · Setup snippets and guide per client
Priority: **P1** · Covers: PKG-PYPI-005, PKG-PYPI-026

Status: **Built** (PY-7, PY-16): [setup.go](../../../internal/formats/pypi/setup.go), the guide
[guide.go](../../../internal/formats/pypi/guide.go) with [guide/](../../../internal/formats/pypi/guide/), the captions of
[clients.ts](../../../web/src/app/features/setup/clients.ts); unit `TestR_PYPI_020_*`, the kit's check of the setup, renders
`setup-pypi-local`, `setup-pypi-remote` and `setup-pypi-uv`. The virtual class's snippets are the local's (`writable` of setup.go).
pip and Twine are one client (Q-PYPI-35): Twine's snippets are pip's publish snippets.

The client setup (R-API-030) gives each client its snippets for the repository, with the token never on a command line (Q-PYPI-20):

| Client | Install | Publish | The token |
|---|---|---|---|
| pip (pip and Twine) | `pip.conf`: `[global] index-url = <index>` | `~/.pypirc`: `[quader] repository = <repo>`, `username = __token__`; `twine upload -r quader dist/*` | `~/.netrc`, written by a command: `machine <host> login __token__ password <token>`; publishing `TWINE_PASSWORD` |
| uv | `pyproject.toml`: `[[tool.uv.index]] name = "quader"`, `url = "<index>"`, `publish-url = "<repo>"`, `default = true` | `uv publish --index quader` | `UV_INDEX_QUADER_USERNAME=__token__`, `UV_INDEX_QUADER_PASSWORD`, for installing and publishing; the publish snippet sets them itself where the configure snippet does not (a repository open to anonymous readers) |
| Poetry | `poetry source add --priority=primary quader <index>` | `poetry config repositories.quader <repo>`, `poetry publish -r quader` | `poetry config http-basic.quader __token__`, which asks for the token at a prompt |

- The commands and variables are the clients' documented ones [I]; the e2e set (R-PYPI-025) runs each client's.
- A remote's and a virtual's install snippets are the same with their own `<index>`; a remote has no publish snippet, and uv's
  `pyproject.toml` of a remote names no `publish-url`.
- `~/.netrc` takes no variable, so its snippet is a command that appends the line with `printf` from `QUADER_TOKEN`, after creating the
  file readable by its owner only.
- The guide (R-UI-049) explains the plain path once: the repository URL to publish, `simple/` below it to install.

Acceptance criteria:

- Unit (`pypi`, `TestR_PYPI_020_…`): every snippet for the three classes; no snippet holds the token on a command line.
- Web unit and the renders `setup-pypi-*` (R-PYPI-021).

### R-PYPI-021 · The screens of a PyPI repository
Priority: **P1** · Covers: PKG-PYPI-016, PKG-PYPI-021

Status: **Built** (PY-6, PY-7): the view's data, `Describe` of [view.go](../../../internal/formats/pypi/view.go) over the facts the first
file of a version leaves in its attributes ([facts.go](../../../internal/formats/pypi/facts.go)); unit
`TestR_PYPI_021_AVersionIsDescribedByItsFirstFilesCoreMetadata`, `TestR_PYPI_021_AReadmeIsAnnouncedOnlyWhereAStoredFileHoldsIt`
(PY-15), integration `TestR_PYPI_013_ARemoteServesAnUpstreamIndex`. The screens (PY-7): **Files** of
[pypi-files.ts](../../../web/src/app/features/packages/pypi-files.ts) in the version's page, the facts, dependencies and project links of
`pypiFacts`, `pypiDependencies` and `pypiLinks` ([version-metadata.ts](../../../web/src/app/views/packages/version-metadata.ts)), the
creation flows of the three classes, the README as text (Q-PYPI-36); web units `pypi-files.spec.ts`, the PyPI cases of
`package-version.spec.ts` and `repository-create.spec.ts`; the renders `new-pypi-*`, `setup-pypi-*`, `package-pypi-versions`,
`package-version-pypi-*`. A file's upload time is the API's `storedAt` of `PackageFile`
(R-API-030), when the file was stored in the repository.

| What the view reads | From | Member of the version's data |
|---|---|---|
| Summary, Keywords | the attributes | `description`, `keywords`; every list |
| License (`License-Expression`, else the first line of `License`, else the classifiers) | the attributes | `licenses` |
| Requires-Python, Requires-Dist and Provides-Extra as written, Home-page and Project-URL, Author, Maintainer | the attributes | `metadata`: `requiresPython`, `dependencies`, `extras`, `projectUrls`, `author`, `maintainer` |
| Description-Content-Type (`text/x-rst` when none is named) | the attributes | `metadata.readmeContentType` |
| Whether a README exists: a description, and a file to read it from | the attributes and the live files | `hasReadme` |
| The description, at most 64 KiB | the stored core metadata: a live wheel's `.metadata`, else the `PKG-INFO` of a live `.tar.gz` sdist | the README |

The attributes hold each text at most 1,024 bytes and each list at most 500 entries, and never the description: a version list reads the
attributes of every version of a project. What an installation runs (`runs`, [api-and-ui.md](../api-and-ui.md) R-UI-221) is said by the kinds
of the version's live files, `runsOf` of [view.go](../../../internal/formats/pypi/view.go)
([Q-PYPI-8410](#q-pypi-8410--the-page-says-by-the-files-that-an-installation-builds)). A remote stores a wheel's `.metadata` only when a client asks for it, so a version whose one
file is such a wheel has no README to show until then (`hasReadme` false), never an empty README block.

By the owner's "simple by default" ([R-UI-067](../api-and-ui.md#r-ui-067--three-kinds-of-user-the-plain-user-the-power-user-and-the-administrator)):

- **New PyPI repository** offers local, remote and virtual. Local: the key. Remote: the key, **Upstream URL** with `https://pypi.org/simple/`
  in the field and **PyPI** as the one-click choice, **Authentication** at None and **Test connection** beside the URL, the hint of
  R-PYPI-014 under it. Virtual: the key, **Members** and **Deployment target**. Periods, mirror, delivery and notes stay in the details.
- **The version's page** ([api-and-ui.md](../api-and-ui.md) Q-UI-2017) shows the summary, **Requires Python**, the license, the
  dependencies (`Requires-Dist` with their extras and markers as written), the project links, the README from the description
  (Markdown rendered, reStructuredText and plain text as text), and **Files**: one row per file, the kind (**Wheel** or **Source**), the
  Python and platform it is for in words read from its tags (`py3`, `cp312` "CPython 3.12", `manylinux_2_17_x86_64` "Linux (glibc 2.17 or later) x86-64",
  `macosx_11_0_arm64` "macOS 11 arm64", `win_amd64` "Windows x64", `any`), the size, the upload time and **Download**. The SHA-256
  stands in a row's details with a copy action, never as a column (R-UI-283). A yanked version carries **Yanked** and its reason
  (Q-UI-2016).
- Package lists, the search and the suggestions find PyPI packages by display name, normalized name and summary (R-API-062).
- Every view reads again by itself (R-UI-213), every load shows the spinner (R-UI-217), and the page has one scrollbar (R-UI-215): a
  version with many wheels grows the page.

Acceptance criteria:

- Web unit (`pypi-files.spec.ts`): tags to words for the table of PEP 425's common platforms; an unknown tag shown as written.
- Renders `pypi-*` (both schemes, 390, 1,024 and 1,440 px): a version with six wheels and an sdist, a yanked version, the creation
  flows of the registered classes, the connection test's hint.

### R-PYPI-022 · Build tools use the native clients
Priority: **P1** · Covers: PKG-PYPI-027

Status: **Built** (PY-7): the guide's section `pypi.lockfiles` ([lockfiles.md](../../../internal/formats/pypi/guide/lockfiles.md)).

Quader ships no wrapper around pip, uv, Poetry, Pipenv or Twine. The hashes a build records are in the pages (R-PYPI-007) and in the
clients' lock files, and a version's files and digests are read through the package API. Recording build metadata belongs to the
build-metadata capability, which has no spec page yet (as [npm.md](npm.md) R-NPM-039).

Acceptance criteria: none beyond R-PYPI-007's.

## Scanning, signatures and the Bastion

### R-PYPI-023 · Vulnerabilities, the Python runtime, dependencies and cleanup
Priority: **P1** · Covers: quader-only

Status: **Built** (PY-6): [vulnerability.go](../../../internal/formats/pypi/vulnerability.go),
[dependencies.go](../../../internal/formats/pypi/dependencies.go), [cleanup.go](../../../internal/formats/pypi/cleanup.go); the
extractors `Runtimes` and `Dependencies` of [internal/formatdata/pypi](../../../internal/formatdata/pypi/facts.go), written when a version
is created and read again by the task `describe`; the product `python` of `runtimeeol`. Unit `TestR_PYPI_023_*`,
`TestR_VULN_038_APyPIVersionDeclaresRequiresPython`, `TestR_API_086_APyPIVersionDependsOnItsRequiresDist`, the verdict cases of
`python` and the kit's ranges and lines.

- **Advisories** (R-VULN-009): `VulnerabilityAdapter` with the OSV ecosystem `PyPI`; an advisory's name is normalized as R-PYPI-003, its
  version as R-PYPI-004, compared by PEP 440. `pypi` is in the default of `public_upstreams` with `pypi.org` and `files.pythonhosted.org`
  ([vulnerabilities.go](../../../internal/config/vulnerabilities.go) [V]), so a remote of the preset is matched with `auto` (R-VULN-010).
- **The runtime** (R-VULN-056): a version declares Python by its `Requires-Python`, read into `package_runtimes` by the format's extractor
  (the first file's, as the version's facts); a `Requires-Python` PEP 440 does not read declares nothing, as pip ignores it.
  `internal/vuln/runtimeeol` has the product `python` (endoflife.date's `python`, release lines `3.9`, `3.13`), judged by a PEP 440
  specifier set with `pep440`, pre-releases matched as any version (pip judges `Requires-Python` so). The format's row of
  `TestR_VULN_038_EveryFormatDeclaresTheRuntimeItsVersionsNeed` ([runtimes_test.go](../../../internal/formats/all/runtimes_test.go) [V]) is
  `"pypi": {runtimeeol.ProductPython}`. A version whose `Requires-Python` admits no supported Python line grades C at best.
- **Dependencies** (R-API-086): `Requires-Dist` names, normalized, with their specifier sets as the range (`@ <url>` for a direct
  reference); `DependencyRanges` answers `RangeHolds` or `RangeOutside` by PEP 440's rule for one candidate, `RangeUnknown` for a
  requirement with a URL or a set PEP 440 does not read; a marker or an extra does not change the verdict.
- **Cleanup rules** read the version line of R-PYPI-004; no version is protected by the format.
- **Malware**: every wheel, sdist and `.metadata` is scanned and gated as every stored file (R-MAL-013); ClamAV reads zip and tar.gz. The
  format's answer when the gate holds a file back is `403` in the text shape, one line, as every error of its routes (R-MAL-016's row, PY-3).
  Image scanning does not apply.

Acceptance criteria:

- Unit (`runtimeeol`, the cases of `python` in the verdict test): over the data's lines 3.14 (supported), 3.1 and 2.7 (ended), `>=3.9`
  is `supported` and `<3.9` `end_of_life`. Unit (`formatdata/pypi`): the extractor reads `Requires-Python` (`>=3.8`, `>=3.8,<4`,
  `~=3.10`, `!=3.9.*`; none and a malformed set declare nothing) and `Requires-Dist`. Unit (`pypi`): the adapter's names and versions;
  the kit's ranges and lines.

### R-PYPI-024 · Signatures, receipt attestations and the Bastion
Priority: **P1** · Covers: quader-only

Status: **Built** (PY-3): the declaration of [signatures.go](../../../internal/formats/pypi/signatures.go) and the facts of
[bastion.go](../../../internal/formats/pypi/bastion.go); the kit `TestR_PYPI_001_R_PYPI_024_Conformance` runs checks 12, 19, 21 and 25 over them,
and `TestR_SIG_002_EveryFormatDeclaresItsRowOfTheSpecification` over the declaration's row.

- **Signatures** (R-SIG-022): the declaration names the two kinds of R-PYPI-027, a publisher's PEP 740 attestations kept in the
  provenance beside the file; and `Attests` "every wheel and source distribution": Quader's receipt attestation of each (R-SIG-044's
  row, through the API and a download), never of a `.metadata` or a `.provenance`.
- **The Bastion** (bastion.md) serves a PyPI repository by its rules alone: the project list and pages are Metadata or Computed with an
  `ETag` and `304`, kept apart by `Vary: Accept` (the Bastion keys learned `Vary` values, Q-BAS-86); files and `.metadata` are Downloads,
  immutable, with `Content-Length` and a strong `ETag`; an upload is refused `403 read_only` in the text shape. No route is read with a
  body.

Acceptance criteria:

- Kit: checks 12, 19, 21 and 25 over the format's facts.

## Tests

### R-PYPI-025 · Test suites and their cost
Priority: **P1** · Covers: quader-only

Status: **Built** (PY-1 to PY-9): the unit and kit tiers and the three integration areas of [pypi.md](../../developer/pypi.md#tests),
the counting stub [test/pypistub](../../../test/pypistub) in process and, as its own process with a control API, in the cluster
([deploy/dev/pypistub.yaml](../../../deploy/dev/pypistub.yaml)); the e2e set `pypi` of R-PYPI-019 with the leg `e2e (pypi)` and the
nightly's `format-pypi` ([e2e.md](../../developer/e2e.md#the-pypi-tests)). The snippets' unit cases come with R-PYPI-020 (PY-7), the
attestations' with R-PYPI-026 to R-PYPI-030.

By the owner's rule "Tests stay runnable" ([CLAUDE.md](../../../CLAUDE.md)), each behaviour once, at the cheapest tier that shows it:

| Tier | Cases | Data | Seconds [I] |
|---|---|---|---|
| Unit and kit | names, PEP 440, file names and metadata, the pages and the negotiation, the hint, the snippets, the extractors; the kit's checks | strings and archives of a few hundred bytes built in the test | about 3 |
| Integration `pypilocal` | R-PYPI-002, R-PYPI-003, R-PYPI-006, R-PYPI-008 to R-PYPI-012 | wheels and sdists of 300 to 600 bytes built in the test | about 15 (14.4 measured with PY-3) |
| Integration `pypiremote` | R-PYPI-013 to R-PYPI-016 | the counting stub `test/pypistub` (JSON and HTML, three host names), files of about 300 bytes | about 5 (4.6 measured with PY-8, one installation; the mirror's pass 0.27) |
| Integration `pypivirtual` | R-PYPI-017, R-PYPI-018 | the same | about 5 (4.4 measured with PY-5, one installation) |
| e2e `e2e (pypi)` | four cases, one per client's difference (R-PYPI-019), and the image's smoke test | one image with pip, uv, Poetry and Twine; the stub's two wheels of 1.2 KB, six files of 311 bytes to 1.2 KB built in the test or by `poetry build`, about 8 KB in all; the stub as upstream | the set 26.3 and 23.8 s, its step 79 s (109 s with the client image rebuilt) in two runs [V, locally]; the leg about 9 runner-minutes [I] |

- **The e2e cases**, each one thing no cheaper tier shows (Q-PYPI-21): (1) Twine uploads a wheel and an sdist to the local repository
  (its form with SHA-256 and BLAKE2b-256) and again after the bytes changed: it prints the `409` and Quader's text and stops; (2) Poetry publishes
  through the virtual repository into its deploy target and installs from the virtual repository; (3) uv publishes to the local
  repository and skips, the second time, the file its check URL finds; it locks over the virtual repository and the remote from
  `.metadata` alone and downloads the wheel only to install it; (4) pip installs with `--require-hashes` from a private remote with the
  credential in `.netrc`, and an anonymous pip gets the `401` with the challenge. Where the clients differ from the plan's expectation
  (Twine's `--skip-existing`, uv's check URL, Poetry's JSON) is R-PYPI-019's.
- The set is `pypi`; it runs on a push only when PyPI's own code changes, and in the nightly as `format-pypi`. It loads one client image
  and no other format's.
- The attestations' cases are R-PYPI-026 to R-PYPI-030's: about 1 unit second and about 6 integration seconds, no end-to-end case
  (Q-PYPI-48). R-PYPI-026 and R-PYPI-027's integration case measured 4.9 s of `pypilocal`'s 12.4 s [V, locally].
- The copy's cases (M8-6, R-PYPI-012): kit check 31 and one unit test, each under 0.01 s; in `pypilocal` one case of a project's copy
  into a second repository, 0.28 s of the package's 15.7 s, the three files the test already uploaded [V, locally, 2026-12-14].

## PEP 740 attestations

The owner's decision of 2026-12-12 ([Q-PYPI-38](#q-pypi-38--pep-740-attestations-are-kept-verified-against-the-publishers-identity-and-served)):
a publisher's attestations are kept, verified against the publisher's identity and served. How an attestation is verified and who counts
as its publisher is the platform's ([signatures.md](../signatures.md) R-SIG-080 to R-SIG-084); this section says what PyPI's protocol
carries, where Quader keeps it and what each class serves. Facts marked [V] were read at `e9a22848a` (2026-12-12).

```mermaid
flowchart LR
  CI["CI job: attestations made beside dist/*<br/>twine upload --attestations, uv publish"] -->|"form field attestations: a JSON array"| U["upload (R-PYPI-026): the file's checks,<br/>then each attestation's, offline"]
  U -- "one refused" --> X["400 attestation_invalid, nothing stored"]
  U -- "all pass" --> S["packages/&lt;project&gt;/&lt;file&gt;.provenance<br/>publisher: the uploading CI job (R-PYPI-027)"]
  PO["pypi.org's page: provenance URL"] --> R["remote: fetched after the file,<br/>checked by the worker (R-PYPI-029)"]
  S & R --> P["pages: data-provenance, provenance,<br/>api-version 1.3 (R-PYPI-028)"]
  S & R --> VM["virtual: the provenance of the member<br/>its page takes the file from (R-PYPI-029)"]
  VM --> P
  S & R --> B["badge and details (R-PYPI-030)"]
```

| Fact | Tag | Used by |
|---|---|---|
| An attestation object is `{"version": 1, "verification_material": {"certificate", "transparency_entries"}, "envelope": {"statement", "signature"}}`; its statement is an in-toto v1 statement with exactly one subject, the distribution's file name and SHA-256; its predicate type is `https://docs.pypi.org/attestations/publish/v1` or `https://slsa.dev/provenance/v1`; "If the index fails to verify any attestation in attestations, it MUST reject the upload" | [V-doc] PEP 740 | R-PYPI-026 |
| A provenance object is `{"version": 1, "attestation_bundles": [{"publisher": {"kind", "claims", …}, "attestations": […]}]}`, `kind` a string and `claims` an object; "Provenance objects are not immutable, and may change over time": an index may add attestations later. It is served at the URL a page names in `data-provenance` (HTML) or `provenance` (JSON: a string or `null`), which "MUST be a fully qualified URL"; api-version 1.3 adds it, optional; 1.2's keys (PEP 708, rejected) and 1.4's project status are optional; a client warns on a higher minor version. A verifier may check the transparency entries "under its own policy" | [V-doc] PEP 740, the index-hosted attestations specification, the simple repository API | R-PYPI-027 to R-PYPI-029 |
| Twine sends `attestations` as `json.dumps` of the objects it read from the `*.publish.attestation` files beside the distributions and warns that only PyPI and TestPyPI support them; uv publish sends the attestations beside the files by default (`--no-attestations` leaves them out) and warns that some indexes "may reject uploads" | [V-doc] Twine's source, uv's guide, Twine's flag `--attestations` in [BEYOND-022](../../features/beyond-baseline.md); [I] uv's field name | R-PYPI-026, R-PYPI-030 |
| pypi.org takes attestations only from a Trusted Publisher's upload ("PyPI will reject non-Trusted Publisher attestations"); its publishers that attest are GitHub Actions, GitLab CI/CD and Google Cloud | [V-live] docs.pypi.org | R-PYPI-026 |
| pypi.org's JSON page names a file's provenance as `https://pypi.org/integrity/<project>/<version>/<file>/provenance` (sampleproject 4.0.0's two files), `null` for a file uploaded before attestations (3.0.0); the integrity API answers `application/vnd.pypi.integrity.v1+json` with `cache-control: max-age=600, public`, `404` for a file without provenance and `403` while the API is "temporarily disabled" | [V-live], [V-doc] docs.pypi.org/api/integrity | R-PYPI-029 |
| sampleproject 4.0.0's wheel provenance is 9,060 bytes: one bundle, publisher `{"kind": "GitHub", "repository": "pypa/sampleproject", "workflow": "release.yml", "environment": "", "claims": null}`, one `publish/v1` attestation whose certificate (1,701 bytes, valid ten minutes on 2024-11-06) names `https://github.com/pypa/sampleproject/.github/workflows/release.yml@refs/heads/main`, one transparency entry with an inclusion proof and promise; the wheel is 4,661 bytes | [V-live] | R-PYPI-029, the tests of PY-P4 and PY-12 |
| pip and uv read no `provenance` when they install | [I] | H-3251 |

### R-PYPI-026 · An upload's attestations are checked before the file is stored
Priority: **P1** · Covers: BEYOND-022

Status: **Built** (PY-10, with the platform's check of PY-P5): the field and the answer in
[upload.go](../../../internal/formats/pypi/upload.go) and [attestations.go](../../../internal/formats/pypi/attestations.go), the check
behind the port `CheckAttestations` (signatures.md R-SIG-081); `TestR_PYPI_026_TheFieldIsBoundedAndSplit`,
`TestR_PYPI_026_ARefusedAttestationRefusesTheUpload` and, in `pypilocal`,
`TestR_PYPI_026_AnUploadsAttestationsAreCheckedBeforeTheFileIsStored`.

- **The field** `attestations` of the upload form (R-PYPI-009) is a JSON array of objects. Absent or `[]`, the upload is as before and the
  file has no provenance. It is read up to 256 KiB, not the 64 KiB of the other fields, and holds at most 8 objects (Q-PYPI-46):
  beyond 256 KiB the upload answers `413 attestations_too_large`; more than 8 objects, no array or an element that is no object
  `400 attestation_invalid`. The format checks only this, so it holds with signatures off too; the object and its statement are the
  platform's.
- **The order.** The checks of R-PYPI-005 and R-PYPI-009 (names, version, digests, the archive) run first, then the platform's check
  (R-SIG-081), the first step that fails deciding the answer `400 attestation_invalid: Attestation <n>: <detail> (<reason>).`:

  | Step | Reason |
  |---|---|
  | 1. Together at most 8 objects of 256 KiB | `limits_exceeded` |
  | 2. A publisher: the upload's credential is a CI job's token of an issuer of the kind `github` or `gitlab` (R-SIG-082); without one every attestation is refused unread | `publisher_unknown` |
  | 3. The object: `version` 1, a certificate, a transparency entry, a statement and a signature | `content_unreadable`, `version_unsupported` |
  | 4. The statement: in-toto v1 in a DSSE envelope, one subject whose name is the uploaded file's (compared as R-PYPI-005 parses it) and whose `sha256` is the spool's; one of PEP 740's two predicate types | `subject_mismatch`, `digest_mismatch`, `version_unsupported` |
  | 5. Offline: the chain to a Fulcio authority of a trust root of the repository's scope, the signature, a verified transparency entry within the certificate's validity, the certificate held to the publisher (R-SIG-080) | `chain_broken`, `signature_mismatch`, `log_entry_invalid`, `publisher_mismatch` |

  ```mermaid
  flowchart LR
    F["form: the file's checks"] --> B{"field: an array of at most 8 objects, 256 KiB"}
    B -- no --> E1["413 attestations_too_large / 400 attestation_invalid"]
    B -- yes --> C["CheckAttestations: publisher, object, statement, chain"]
    C -- "one refused" --> E2["400 attestation_invalid, nothing stored, signature.attestation_refused"]
    C -- "all pass" --> S["file and provenance in one commit"]
    C -- "signatures off" --> N["file, no provenance"]
  ```

- **Refused whole** (Q-PYPI-41): one refused attestation refuses the upload and stores nothing. The detail says what failed in words:
  "Attestation 1: signed by the workflow release.yml of acme/other, not of acme/tools (publisher_mismatch)." The audit event is the
  platform's `signature.attestation_refused` (R-SIG-083).
- **Signatures off** (Q-SIG-459): the host answers that nothing was checked; the file is stored without provenance.
- **Only from a GitHub or GitLab CI job, and the one that signed.** Attestations in an upload through a person's or a service account's token
  or a CI job of the kind `bitbucket` or `generic` are refused with `publisher_unknown`, from another job than the signing one with
  `publisher_mismatch`. A team that signs in one job and uploads from another, or uploads by hand, leaves them out (R-PYPI-030). Google
  Cloud's and CircleCI's publishers are read in a remote's provenance (R-SIG-080), but Quader's CI federation has no issuer of those
  kinds, so none of their uploads carries attestations.
- **The same bytes again** (R-PYPI-010) with attestations: the checks run, and a refusal refuses the request; a pass changes nothing, so
  the file keeps the provenance of its first upload, or none (Q-PYPI-45).
- **Through a virtual repository** the deploy target's upload runs the same checks (R-PYPI-018). A deploy through `/files/` carries no
  attestations.

Acceptance criteria:

- Unit (`pypi`, milliseconds, objects of a few hundred bytes and one of 256 KiB): the field over its two bounds and its shapes, none
  reaching the check; a refusal answers the first refused attestation's number, detail and reason and stores no file, `.metadata`,
  provenance or version. The comparison of the subject's name is the scheme's unit test (R-SIG-080).
- Integration (`pypilocal`, about 5 s): a wheel of 564 bytes with attestations of a virtual Sigstore whose root is an installation
  anchor, all committed under `internal/formats/pypi/testdata/` (about 21 KB, made once by `internal/tools/sigstorefixtures`, so that the
  area imports no Sigstore package), and a CI token of the OIDC double for `acme/tools`, workflow `release.yml`: the upload is stored with
  its provenance; an attestation that names another file's digest, one of the workflow of `acme/other`, and one through a user's token each
  answer `400` with their reason, store nothing and record the event once.

### R-PYPI-027 · The provenance is kept beside its file and detected as its signatures
Priority: **P1** · Covers: BEYOND-022

Status: **Built** (PY-10): the companion in [upload.go](../../../internal/formats/pypi/upload.go) and
[hooks.go](../../../internal/formats/pypi/hooks.go), the column `pypi_files.provenance_sha256` (migration 00250), `Detect`, `Gate` and the
declaration in [signatures.go](../../../internal/formats/pypi/signatures.go); `TestR_PYPI_027_AnAttestedUploadKeepsItsProvenance`,
`TestR_PYPI_027_DetectNamesEachAttestationOfAProvenance`, the kit's check 18 in `TestR_PYPI_001_R_PYPI_024_Conformance`, and the integration case
of R-PYPI-026.

- **What is kept** (Q-PYPI-42): after the checks Quader writes PEP 740's provenance object at `packages/<project>/<file>.provenance`, in
  the commit of the file: one bundle whose `publisher` is the uploading CI job as R-SIG-082 writes it and whose `attestations` are the
  objects as uploaded, byte for byte. The file's row of `pypi_files` records the provenance's SHA-256 (`provenance_sha256`, NULL for none).
- **A companion as the `.metadata` is** (R-PYPI-008, Q-PYPI-27): an ordinary item linked to no version, so no download; it goes with its
  file on every removal, into the trash with a trash and back with its restore, as a `.metadata` does; a delete of it alone
  answers `409 conflict`; a deploy of a `.provenance` through `/files/` is refused as no distribution's name. It is served from its item
  with the file's headers and `Content-Type: application/vnd.pypi.integrity.v1+json`; a remote serves its upstream's as a document
  (R-PYPI-029), a virtual its member's (R-PYPI-029). Quader's receipt attestation (R-PYPI-024) covers the file, never its `.provenance`.
- **Detected** (R-SIG-022): each attestation of the object is a signature of the scheme `pep740` (R-SIG-080) and its own object: the part
  of the provenance located by `#/attestation_bundles/<b>/attestations/<a>`, with that part's SHA-256 and size; subject the file,
  `subject_name` its file name; role `provenance` for SLSA provenance, else `publisher`; source `sibling`; its bundle's `publisher`,
  compact, as the publisher statement. At most 32 per provenance. The worker checks it again as every signature (R-SIG-011).
- **The declaration** (R-SIG-002's row): two kinds, "publish attestation" (`pep740`, `publisher`) and "provenance attestation" (`pep740`,
  `provenance`), at `<file>.provenance`, covering the file.
- **The gate** (R-SIG-063's row): a wheel and an sdist `GateArtifact`; a `.provenance` `GateSignatureFile`, which passes while the worker
  read an attestation attached to its item; a `.metadata` `GateNone` (Q-PYPI-47).

```mermaid
flowchart LR
  U["upload, checked (R-PYPI-026)"] --> W["packages/p/f.whl"]
  U --> P["packages/p/f.whl.provenance<br/>one bundle: publisher and attestations"]
  P -- "Detect: one candidate per attestation<br/>#/attestation_bundles/b/attestations/a" --> V["worker: pep740 against the publisher"]
  V --> S["the version's signatures"]
```

Acceptance criteria:

- Unit (`pypi`, milliseconds): `Detect` over a provenance of two bundles and three attestations names three candidates with their
  locators, digests, roles and statements, and a distribution file none; `Gate` names the four paths; the kit's check 18 over an attested
  upload; the stored provenance is the host's statement and the objects byte for byte, recorded on the file's row.
- Integration (`pypilocal`, in R-PYPI-026's case): the provenance answers its bytes and media type, its SHA-256 is the row's; a delete of
  it alone `409`; deleting the wheel removes it; after the worker's check in process the version's signatures answer lists the
  attestation `pep740` `valid`, and with the repository's gate on the provenance is served.

### R-PYPI-028 · The pages name a file's provenance, at api-version 1.3
Priority: **P1** · Covers: BEYOND-022

Status: **Built** (PY-11): `File.Provenance` of [index.go](../../../internal/formats/pypi/index/index.go), set by
`projectPage` of [handlers_local.go](../../../internal/formats/pypi/handlers_local.go) for a row with a provenance;
`TestR_PYPI_028_AFilesProvenance`, the golden pages of `TestR_PYPI_006_PagesMatchTheirGoldenForms`,
`TestR_PYPI_028_ThePageNamesTheProvenanceAtItsAddress`, and the integration case of R-PYPI-026; a remote's page by `upstreamPage` of
[remote.go](../../../internal/formats/pypi/remote.go) (PY-12, R-PYPI-029); a virtual's by `virtualPage` of
[handlers_virtual.go](../../../internal/formats/pypi/handlers_virtual.go) (PY-13, R-PYPI-029).

- A file with a provenance carries `data-provenance="<URL>"` on its anchor and `"provenance": "<URL>"` in JSON; a file without one carries
  no attribute and `"provenance": null`.
- **The URL is absolute** (Q-PYPI-43): `<repository URL>packages/<project>/<file>.provenance`, built by the host's link builder
  (`Host.Links`, [host.go](../../../internal/formats/host.go) [V]) on the address the page was read through (R-REPO-043; at a Bastion its
  own base URL, [bastion.md](../bastion.md) R-BAS-104 [V]), as PEP 740 asks. A file's own URL stays relative (Q-PYPI-6), so a page read
  through two addresses differs in these attributes alone.
- **`api-version` 1.3** in every class and both forms, with or without a provenance on the page (Q-PYPI-43, which amends Q-PYPI-4). No
  `tracks`, `alternate-locations` or project status is served.
- A remote's page names Quader's URL of a provenance its upstream's entry named, and none otherwise; a virtual's names its member's
  (R-PYPI-029).

Acceptance criteria:

- Unit (`pypi/index`): the golden pages with and without a provenance in both forms at 1.3; the URL on two base URLs.
- Integration (`pypilocal`, in R-PYPI-026's case, one assertion): the JSON page's `provenance` is the absolute URL of the stored
  provenance.

### R-PYPI-029 · A remote fetches its upstream's provenance and checks it; a virtual serves its member's
Priority: **P1** · Covers: BEYOND-022

Status: **Built** (PY-12: the remote; PY-13: the virtual; PY-18: the order): the address and the fetch in
[remote.go](../../../internal/formats/pypi/remote.go) (`PrepareFill`, `prepareProvenance`, `upstreamPage`), the client's read in
[handlers_remote.go](../../../internal/formats/pypi/handlers_remote.go) (`handleRemoteProvenance`), the background fetch in
[signatures_fetch.go](../../../internal/formats/pypi/signatures_fetch.go) queued by `commitFill` of
[hooks_remote.go](../../../internal/formats/pypi/hooks_remote.go); the virtual's page and read in
[handlers_virtual.go](../../../internal/formats/pypi/handlers_virtual.go) (`virtualPage`, `virtualProvenance`) over the merge of
[virtual.go](../../../internal/formats/pypi/virtual.go); `TestR_PYPI_029_*` and `TestR_SIG_026_*PyPI*` of
[remote_provenance_test.go](../../../internal/formats/pypi/remote_provenance_test.go) and
[virtual_test.go](../../../internal/formats/pypi/virtual_test.go), the integration cases
[provenance_test.go](../../../test/integration/pypiremote/provenance_test.go) and
[virtual_test.go](../../../test/integration/pypivirtual/virtual_test.go); the order by the run's detection of
[signatures.md](../signatures.md) R-SIG-026 (Q-SIG-460), the last step of the integration case of
[provenance_test.go](../../../test/integration/pypiremote/provenance_test.go).

- **The address.** `PrepareFill` records `packages/<project>/<file>.provenance` → the URL of the upstream entry's `provenance` or
  `data-provenance`, resolved against the page's URL, beside the file's row; an entry that names none records none, and the path answers
  `404`. The host rule of R-PYPI-013 holds: pypi.org's integrity API is on the index's host [V-live], which receives the remote's account
  as the pages do.
- **The fetch** (Q-PYPI-44): one `GET` with `Accept: application/vnd.pypi.integrity.v1+json`, when a client asks the path, through the
  engine, and in the background after the file's fill: the fill's transaction queues the job `signature-fetch` for every distribution file
  it stores, with the file's SHA-256 as the subject, and the format's `SignatureFetcher` reads the stored page without a request and asks
  only for a provenance the file's entry names (R-SIG-026's row). A client's `GET` reads the page first too, so a file whose entry names
  none answers `404` and costs no request of the integrity API. A `200` within 256 KiB and of PEP 740's form (an object of `version` 1 with
  `attestation_bundles`) is stored, anything else is `502 upstream_error`; it is stored
  at the path as a document of the page's period (`cache.metadataTtlSeconds`, Q-PYPI-12), revalidated with its `ETag` when a client asks
  after it, since an index may add attestations later [V-doc]; a changed provenance replaces its attachments as a refilled document does
  (R-SIG-004). A `404` stores nothing; a `403`, a `5xx` and a timeout are tried again by the job's attempts. The file is served meanwhile:
  its provenance is no condition of it. A remote's provenance is a document, not a file, so the signature gate does not judge it; under a
  gate the file waits for its fetch (R-SIG-067) and is judged by the attestations the fetch stored.
- **Order**: a provenance a client reads before the file is stored with no attestation attached, since its candidates need the file
  stored; the fetch the file's fill queues detects it again, so the attestations attach before the run ends and a gate judges the file by
  them ([signatures.md](../signatures.md) R-SIG-026, Q-SIG-460). npm's remote attestations document is detected so too (R-SIG-028).
- **The check** is the worker's once the provenance is stored (R-SIG-011): `Detect` names its attestations as for a local file
  (R-PYPI-027), each held to the bundle's `publisher` as the upstream wrote it (R-SIG-080). A client gets the provenance as stored whatever
  its verdict, as npm's remote attestations (R-SIG-028); **Invalid signature** shows at the file, records its event, and under a gate
  refuses the file (R-SIG-062). Which publisher a project of the upstream should have is not Quader's to say (H-3310).
- **Delivery rules**: a held-back file's provenance is held back with it (R-PYPI-015).
- **A virtual repository** names, for each file of its merged page, the provenance of the member whose file it serves, at its own address,
  and serves it from that member: a file and its provenance never come from two members (R-PYPI-017). The member is the one the caller's
  merged page takes the file from (the claims, the plan and the caller's read as for the page); its provenance is a local member's item,
  served as the virtual repository's read of it, or a remote member's document, read for that member. A file whose member names none
  answers `404`, whatever another member names. The merged document keeps the provenance's path, never an address (Q-PYPI-6).
- **Who reads it** is Quader's alone, as for the file (R-PYPI-013).

Acceptance criteria:

- Unit (`pypi`, milliseconds): `PrepareFill` over a page in both forms records the provenance rows, an absolute and a relative address
  resolved, and none for an entry without; Quader's page names the provenance at the serving repository's absolute address in both forms;
  a client's `GET` answers the stored provenance with its type and `304`, a file without one `404` with no request but the page's; a
  provenance above 256 KiB or of another form is `502`; the fetcher asks one URL for a file its stored page names and none otherwise; a
  fill of a distribution file queues one fetch with its digest, a `.metadata` none. A virtual's page over a local and a remote member
  names each file's provenance at the virtual's address, the local member's item and the remote member's document are served, and a
  file of the local member without one is `404` with no request for the remote's.
- Integration (`pypiremote`, about 3.7 s with the stack's start, 1.2 s of requests): the stub serves sampleproject 4.0.0's wheel and its provenance as pypi.org served them
  (about 14 KB, committed by PY-P4): the remote's page names the provenance at Quader's address; a `GET` serves it after one upstream
  request; after a client's fetch of the wheel the job stores it without a client asking and the worker in process reads it `valid` under
  the release's public root, and a client's `GET` is answered from the store; a copy whose `publisher` names `pypa/other` reads `invalid`
  (`publisher_mismatch`); an entry with `null` asks nothing and its `.provenance` answers `404`; under a signature gate the wheel's
  first download waits for the fetch and the check and is served, also when a client read its provenance first (the order, about 1 s).
- Integration (`pypivirtual`, in R-PYPI-017's case): through the virtual repository the page names the remote member's provenance at
  the virtual's address and a `GET` serves the remote's bytes; the local member's wheel, whose upstream twin names one, names none and
  its `.provenance` answers `404` with no request to the upstream.

### R-PYPI-030 · What the screens and the guide say of an attestation
Priority: **P1** · Covers: BEYOND-022

Status: **Built** (PY-P6): the column in [package-version-view.html](../../../web/src/app/views/packages/package-version-view.html), the
details of signatures.md R-SIG-083, the guide's [publish.md](../../../internal/formats/pypi/guide/publish.md) and its two rows of
[troubleshooting.md](../../../internal/formats/pypi/guide/troubleshooting.md). Web unit `R-PYPI-030 …` (`package-version.spec.ts`);
unit `TestR_PYPI_030_TheGuideSaysHowToUploadWithAttestations`; renders `package-version-pypi-files`, `package-version-pypi-signatures`,
`files-pypi-attestation`.

- **At a file** the badge of R-SIG-035 stands in the column **Signature** of **Files** (R-PYPI-021) and on the file's page: a valid
  attestation of the public Sigstore reads **Verified · public**, one held to another publisher **Invalid signature**. The `.provenance` is
  no row of **Files**: it is the attestation's **Download original**.
- **The details** (R-SIG-083): "Publisher attestation · PEP 740" or "Provenance attestation · SLSA", **Published from** "GitHub ·
  acme/tools · workflow release.yml", and in the technical details the certificate's identity, the log index and the statement's digest
  (R-UI-283).
- **The guide** (R-PYPI-020's publish section) gains two paragraphs: attestations are made in the CI job that uploads
  (`pypi-attestations sign dist/*`); Twine sends them with `--attestations` and warns that only PyPI and TestPyPI support them, which does
  not hold for Quader (its `upload.py`, read on 2026-12-12 [V-doc]); uv sends those beside the files by default (its packaging guide
  [V-doc]); Poetry sends none (its CLI reference [V-doc]); PyPA's `gh-action-pypi-publish` attaches them only against pypi.org and
  TestPyPI (Q-SIG-459); what Quader checks (R-PYPI-026); an upload from a person's token leaves them out
  (`uv publish --no-attestations`); with signatures off the file is stored without them. The troubleshooting table gains
  `attestation_invalid` and `attestations_too_large`.
- **No setting**: the plain path of a PyPI repository is unchanged (R-SIG-082).

Acceptance criteria:

- Renders `pypi-*` (both schemes, 390, 1,024 and 1,440 px): a version whose wheel carries a valid publish attestation and whose sdist one
  held to another publisher, their details open.

What these cases cost: unit about 1 s, integration about 6 s over three areas, no end-to-end case (Q-PYPI-48), two renders more
([pypi-plan.md](../../projektplan/plans/pypi-plan.md#the-tests-and-what-they-cost-in-ci)).

## Decisions on PEP 740 attestations

Each question below was decided by the development agent from the listed options while specifying Q-PYPI-38's answer; the choices stand
until the owner objects.

### Q-PYPI-41 · An upload whose attestation fails is refused whole

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `400 attestation_invalid`, nothing stored (chosen) | PEP 740's "MUST reject"; pypi.org does the same; no team believes a provenance is kept that is not | A CI job with a broken attestation fails until it is repaired |
| (b) Store the file without the provenance, say so in the answer | The file arrives | Twine and uv print no body of a `200` [I]: the team believes its provenance is served |
| (c) Store both, the attestation shown invalid | The evidence is kept | Quader would serve under its address an attestation it found false; PEP 740 forbids it |

**Choice:** (a). **Applied in the spec:** R-PYPI-026.

### Q-PYPI-42 · The provenance is an item `<file>.provenance` that Quader writes, the attestations byte for byte

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) An item beside the file, the companion of R-PYPI-008 (chosen) | Served, cascaded, gated and restored as the `.metadata` is; the signature object points at the item's blob; the same path in a remote | One item more per attested file |
| (b) The object in a column of `pypi_files`, served by a handler | No item | A second way to serve stored bytes; the signature object would need a copy in `signature_objects.raw`; the gate knows no such path |
| (c) pypi.org's path `integrity/<project>/<version>/<file>/provenance` | pypi.org's shape | A route outside `packages/` and a second rule for the remote's map; no client derives the URL, the page names it |

**Choice:** (a). The publisher is Quader's statement of the uploading job, because an upload carries attestations and no publisher.
**Applied in the spec:** R-PYPI-027.

### Q-PYPI-43 · The pages announce api-version 1.3 and an absolute provenance URL

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects. It amends
Q-PYPI-4 (the version) and Q-PYPI-6 (relative URLs) for the provenance alone.

| Option | For | Against |
|---|---|---|
| (a) 1.3 in every class, the provenance URL absolute through `Host.Links` (chosen) | What PEP 740 and the API ask; 1.2's and 1.4's keys are optional, so no promise is left unkept | A page differs per address in these attributes |
| (b) Stay at 1.1 and serve `provenance` anyway | No version change | A key of 1.3 under 1.1; a tool that reads the version first finds none |
| (c) A relative provenance URL | One page through every address | Breaks the MUST of a fully qualified URL |

**Choice:** (a). **Applied in the spec:** R-PYPI-007, R-PYPI-028.

### Q-PYPI-44 · A remote fetches a provenance after the file and when asked, keeps it as a document of the page's period, and never holds the file back

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) In the background after the file's fill and on a client's request; a document of the page's period, revalidated when asked; checked by the worker (chosen) | The badge is right though no installer asks (the owner's Q-SIG-6); a first install waits for nothing more; npm's attestations go the same way (R-SIG-026); an attestation the upstream adds later arrives with the next read after the period | One request more to the upstream per attested file, and a revalidation per period of a read provenance |
| (b) In the file's fill; a failure refuses the file | Checked before it is served | A second round trip in every first install; an integrity API that answers `403` while disabled [V-doc] would fail installs |
| (c) Only when a client asks | No request more | No installer asks [I], so nothing would be checked |
| (d) As (a), stored once and never revalidated | One request per file, ever | "Provenance objects are not immutable" [V-doc]: an attestation added upstream would never arrive |

**Choice:** (a). The background fetch runs once per file; a provenance no client reads again keeps the bundles of that fetch.
**Applied in the spec:** R-PYPI-029.

### Q-PYPI-45 · The same bytes uploaded again keep what the first upload stored

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The attestations are checked and a failure refuses; a pass changes nothing (chosen) | PEP 740's rule holds for every upload; R-PYPI-010's "the same bytes again change nothing" holds too | A provenance cannot be added to a stored file: its file is deleted and uploaded again |
| (b) A pass adds the provenance to a file without one, or the attestations to its bundle | A provenance can come later; PEP 740 lets an index take later attestations of the same identity [V-doc] | A stored file's served facts and its page's `ETag` change after the fact, for an upload Twine and uv make only with the file's first one [I] |

**Choice:** (a). **Applied in the spec:** R-PYPI-026.

### Q-PYPI-46 · At most 8 attestations of together 256 KiB

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) 8 objects, 256 KiB (chosen) | sampleproject's one attestation is about 9 KB with its bundle [V-live], two predicate types make two; 256 KiB is `MaxSignatureRaw` of a signature object ([signatures.go](../../../internal/formats/signatures.go) [V]) | A provenance with very large SLSA predicates is refused |
| (b) The 64 KiB of the other fields | One bound | Seven attestations of 9 KB would not fit |
| (c) The form's 16 MiB | Nothing refused | A hostile array parsed in the serving replica (H-3311) |

**Choice:** (a). **Applied in the spec:** R-PYPI-026.

### Q-PYPI-47 · The gate judges a wheel and an sdist, passes a `.metadata`, and judges a `.provenance` as a signature file

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Wheel and sdist `GateArtifact`, `.provenance` `GateSignatureFile`, `.metadata` `GateNone` (chosen) | uv and pip read the `.metadata` of many candidates while they resolve [I]: a refused one would break a resolution on a version it does not install; the chosen file is refused at its download | The refusal comes after the resolution |
| (b) `.metadata` an artifact covered by its wheel | The refusal comes earlier | A resolution that reads an unsigned older version's metadata fails, though the chosen version passes |

**Choice:** (a), as npm's `.sigstore` (R-SIG-063). **Applied in the spec:** R-PYPI-027.

### Q-PYPI-48 · No end-to-end case for attestations

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Integration only: the form as Twine sends it, the pages and the fetch in process (chosen) | Twine's field is `json.dumps` of the objects [V-doc], which the integration area sends as is; pip and uv read no provenance [I], so no client on the cluster shows more; the owner's rule that a format adds a constant | Twine's `--attestations` flag itself runs nowhere |
| (b) A fifth case of `e2e (pypi)`: Twine uploads with attestations | The client's own flag | An attestation needs a Sigstore in the cluster: about a minute of the leg for what the integration area already shows |

**Choice:** (a). **Applied in the spec:** R-PYPI-026, R-PYPI-030.

## Changes to other pages

Made in this change: Q-REPO-552, R-REPO-043's paragraph of artifacts named by their document and the preset's row in R-REPO-062's table
([repositories-and-proxy.md](../repositories-and-proxy.md)); Q-ARCH-1178 ([architecture.md](../architecture.md)); Q-UI-2016, Q-UI-2017
and R-API-085's paragraph of yanked versions ([api-and-ui.md](../api-and-ui.md)); ADR-416 ([decisions.md](../../decisions.md)); the
page's rows in [spec/README.md](../README.md). Made by the packages that build F2 (the plan's checklist): R-ARCH-008's two rows (PY-P1
and PY-P2, made); R-ARCH-005's route row and R-API-079's row (PY-2); R-SIG-044's and R-SIG-063's rows and R-MAL-016's row (PY-3, made; R-SIG-002's row
was made with this page); R-REPO-065's probe row,
R-REPO-066's preset repository and R-OPS-049's row (PY-4); R-VULN-056's product list and the ecosystem `PyPI` of R-VULN-003 (PY-6,
made).

The attestations (Q-PYPI-38). Made in their change: R-SIG-080 to R-SIG-084 and Q-SIG-450 to Q-SIG-456 ([signatures.md](../signatures.md));
H-3311 and H-3313 ([security/artifact-signatures.md](../../security/artifact-signatures.md)); ADR-435
([decisions.md](../../decisions.md)). Made by their packages: R-SIG-002's and R-SIG-063's rows (PY-10, made), R-SIG-026's row (PY-12), the
scheme `pep740` and the reasons in R-SIG-003, R-SIG-005 and R-SIG-006, the candidate's member in R-SIG-022 and
[architecture.md](../architecture.md) R-ARCH-008 (PY-P4, made, with Q-SIG-457 and ADR-441), the event and metrics of R-SIG-039 (PY-P5).

## Deferred

| Catalog ID | Priority | Note |
|---|---|---|
| PKG-PYPI-015 | P2 | The JSON API `pypi/<project>/json`: no installer reads it; the package API serves a version's facts. Its paths answer `404`. |
| PKG-PYPI-020 | P2 | `pip search`: pypi.org's XML-RPC search is disabled and pip's command fails against it; Quader's package search is the search. |

## Security notes

- **Dependency confusion.** A virtual repository over a local and a remote merges files by name; a claim of the local's project keeps every
  remote away from it (R-PYPI-017, R-REPO-023), and the first publish of a name a remote serves is a `manage` holder's decision
  (R-REPO-048). A project nobody claimed is merged (H-3252).
- **A source distribution runs code at install.** pip and uv build an sdist with its build backend on the client; Quader stores and
  scans it and builds nothing (H-3253).
- **A file never changes** once published (R-PYPI-010): the hashes in lock files and pages stay true, and a deleted name cannot carry
  other bytes later.
- **An attestation names who published, not that the content is safe** (H-1171): a verified provenance says which CI workflow uploaded
  the file. A remote's provenance is held to the publisher its upstream names, which Quader does not choose (H-3310).
- **An upload costs what the caller may cost.** Everything besides the file is bounded (Q-PYPI-110), the file by the repository's upload
  limit; a caller without `deploy` on the project is refused before the file when the form names it first, as Twine's does, and after it
  otherwise (Q-PYPI-111).

## Decisions

Each question below was decided by the development agent from the listed options; the choices stand until the owner objects.

### Q-PYPI-1 · A format of its own at `/api/pypi/`, whose repository URL takes the uploads

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `/api/pypi/<p>/<r>/` is the upload URL, `simple/` below it the index (chosen) | pypi.org's own split (`upload.pypi.org/legacy/` and `pypi.org/simple/`) in one repository; the dispatcher's mount as for every format [V] | Two URLs to configure, as with pypi.org |
| (b) The upload URL `<repo>legacy/` | pypi.org's path | A word nobody types; a client that posts to `<repo>` fails |
| (c) The index at the repository URL itself | One URL | pip reads `<url><project>/`, so `simple/` would vanish from every snippet, and a project named `packages` collides with the files |

**Choice:** (a). **Applied in the spec:** R-PYPI-001, R-PYPI-002.

### Q-PYPI-2 · One project per normalized name, the first spelling shown, other spellings redirected

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) PEP 503's normalization is the identity; the first file's `Name` is shown; a page asked by another spelling answers `301` (chosen) | What pip, uv and pypi.org do [V-live]; one claim and one rule per project | A project's display spelling is fixed by its first file |
| (b) `.` and `_` kept apart, as the catalog's described system does | — | Two projects that every installer sees as one: the later wins at random |

**Choice:** (a). **Applied in the spec:** R-PYPI-002, R-PYPI-003.

### Q-PYPI-3 · A version is its PEP 440 normal form without trailing zeros; local versions are accepted

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Normal form, `1.0` and `1.0.0` one version, local labels kept (chosen) | PEP 440 compares them equal, so a page that listed both would offer one version twice; PyTorch's wheels need local labels | A version's spelling is its first file's |
| (b) Versions as written | Nothing to fold | `1.0` and `1.0.0` two rows that every resolver treats as one |
| (c) Local versions refused | PEP 440 says a public index should not accept them | Quader is a private index; a mirror of PyTorch's index could not hold its files |

**Choice:** (a). **Applied in the spec:** R-PYPI-004.

### Q-PYPI-4 · One model rendered as HTML or JSON by `Accept`, at api-version 1.1

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects. The
version is 1.3 since PY-11 ([Q-PYPI-43](#q-pypi-43--the-pages-announce-api-version-13-and-an-absolute-provenance-url)).

| Option | For | Against |
|---|---|---|
| (a) Both forms from one model; HTML without `Accept`; `406` for nothing acceptable; 1.1 (chosen) | pip, uv and Poetry ask for JSON [V-run]; HTML is PEP 503's form for a client that asks for no other; a remote's HTML-only upstream still answers JSON; 1.1 is what Quader fills (`size`, `upload-time`, `versions`) | Two renderers |
| (b) HTML only | One renderer | uv and pip lose `size` and `upload-time`, which 1.1 added for their resolvers |
| (c) Announce 1.4 | Newest | 1.2's tracks, 1.3's provenance and 1.4's status would be promises the pages do not keep |

**Choice:** (a). **Applied in the spec:** R-PYPI-006, R-PYPI-007.

### Q-PYPI-5 · A file name is published once; other bytes answer `409` for everyone

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Same bytes `200`, other bytes `409` also for `overwrite`, a deleted name tombstoned (chosen) | Lock files and cached pages hold the hash; pypi.org and npm (R-NPM-008) do the same; Twine stops on the `409` and prints its text [V-e2e] | A broken file is replaced only by a new version |
| (b) `overwrite` replaces a file | A quick fix | Every lock file that recorded the old hash fails to install; a resolver's cached page lies |
| (c) `409` also for the same bytes | Strict | A retry after a lost answer fails |

Digests: of the three the form may carry, Quader checks SHA-256 and MD5, which the ingestion computes [V]; BLAKE2b-256 would add a hasher
for no client that sends it alone [I]. **Choice:** (a). **Applied in the spec:** R-PYPI-009, R-PYPI-010.

### Q-PYPI-6 · A page's file URLs are relative

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `../../packages/<project>/<file>#sha256=…` (chosen) | PEP 503 and PEP 691 allow it; a page is the same bytes through every host, bound host, virtual and Bastion, so its `ETag` and a cache are shared; no base URL can leak into it | A client that does not resolve relative URLs fails; none of the four does [I], the e2e set proves it |
| (b) Absolute URLs from the response base URL | What pypi.org sends | The page differs per host; R-REPO-043's rewriting at serve time for every class |

**Choice:** (a). **Applied in the spec:** R-PYPI-006, R-PYPI-013.

### Q-PYPI-7 · The metadata is read from the file, and its agreement with the name is always checked

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Read from the wheel's or sdist's own metadata; name and version must agree, normalized; no switch (chosen) | The form is the client's copy; pip skips a file whose name disagrees, so a page would offer what no installer takes | A malformed legacy file is refused |
| (b) The form's fields, as the upload API sends them | No archive read | The screens and the scans would show what the client claimed |
| (c) The catalog's two instance switches, off by default, comparing literally | — | Off accepts files pip skips; on, literally, refuses standard wheels whose names use `_` |

**Choice:** (a). **Applied in the spec:** R-PYPI-005, R-PYPI-009.

### Q-PYPI-8 · A wheel's core metadata is a companion item; an sdist gets none

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) An item beside the wheel, not linked to the version, removed and restored with it (chosen) | uv and pip resolve without downloading wheels; `FetchAnyFile` counts only the files; the item store serves it with every header | The format's hooks carry the cascade |
| (b) No core metadata | Less | uv downloads every candidate wheel while it backtracks |
| (c) Linked to the version | The version's delete takes it | Every metadata read would count as a download of the version |
| (d) Also for an sdist | Complete | `PKG-INFO` may declare fields `Dynamic`; pypi.org serves none for an sdist [V-live] |

**Choice:** (a). **Applied in the spec:** R-PYPI-008.

### Q-PYPI-9 · A version is yanked as a whole, with a reason, through the platform's operation

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Per version, through one operation of every format that yanks (chosen) | pypi.org yanks releases [V-doc]; the upload API has no yank, so a management operation is the only way; Cargo and RubyGems yank too, and get the same state | A file of a version cannot be yanked alone |
| (b) Map it to NuGet's **Unlisted** | No new state | Unlisted hides from search and carries no reason; a yanked version is found and its reason printed |
| (c) Map it to **Deprecated** | No new state | A deprecated version is chosen by ranges; a yanked one is not |

**Choice:** (a). **Applied in the spec:** R-PYPI-012; [api-and-ui.md](../api-and-ui.md) R-API-085, Q-UI-2016.

### Q-PYPI-10 · A remote's URL is the index URL

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The URL pip's `index-url` would name (chosen) | One field; an index whose last segment is not `simple`, and PyTorch's, are URLs like any; what a person copies from a project's install line | — |
| (b) A registry URL and an index suffix (`simple`), as the catalog's system has | — | Two fields for one URL; PyTorch's index has no suffix |
| (c) Scoped paths passed through from the client's URL | One remote for many indexes | The client names a path the upstream is asked for; R-REPO-043 forbids a client choosing what Quader fetches |

**Choice:** (a). **Applied in the spec:** R-PYPI-013.

### Q-PYPI-11 · A remote asks for JSON first, stores what came, and serves either

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) One request with JSON preferred and HTML accepted; one stored page per project (chosen) | Every simple index answers one of them; one cache entry, one revalidation | The parse reads two forms |
| (b) The client's `Accept` passed upstream, a cache entry per form | Bytes as the upstream sent them | Two fills and two revalidations per project |

**Choice:** (a). **Applied in the spec:** R-PYPI-013.

### Q-PYPI-12 · A page is fresh for 600 seconds

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) 600 s, revalidated with its `ETag` (chosen) | pypi.org's own `max-age=600` [V-live]; a revalidation is a `304` of a few hundred bytes | Twelve requests an hour per project in use |
| (b) 7200 s, the catalog's system's | Fewer requests | A release reaches a pip behind Quader two hours later than one in front of it |
| (c) 1800 s, npm's | — | Neither the upstream's nor needed |

**Choice:** (a); the not-found period stays the platform's 1800 s. **Applied in the spec:** R-PYPI-001, R-PYPI-013.

### Q-PYPI-13 · A remote's file and `.metadata` are immutable

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Fetched once, never revalidated (chosen) | pypi.org marks them `immutable` [V-live]; the name and the page's SHA-256 fix the bytes | — |
| (b) Revalidated like a page | — | Requests that can only answer the same |

**Choice:** (a). **Applied in the spec:** R-PYPI-013.

### Q-PYPI-14 · A remote's project list is what it stored

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The projects the remote stored (chosen) | No installer reads the list; the upstream's is 47 MB [V-live] | A person browsing the remote sees only what was fetched; the catalogue looks up the rest |
| (b) The upstream's list passed through | Complete | 47 MB per period through a path no client needs |

**Choice:** (a). **Applied in the spec:** R-PYPI-006.

### Q-PYPI-15 · The probe is a `HEAD` of a file

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `HEAD` of a distribution file (chosen) | A client that checks a file it will fetch names exactly one version | — |
| (b) Also a `GET` of the `.metadata` | Starts downloads early | uv reads the metadata of many versions it never installs [I]: a download of each |

**Choice:** (a). **Applied in the spec:** R-PYPI-014.

### Q-PYPI-16 · The catalogue looks up a project; there is no search and no levels

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Lookup by exact name; `NoSearch`, `NoLevels` (chosen) | The simple API has a page per name and nothing else; pypi.org's XML-RPC search is disabled | A person searches by exact name |
| (b) Search over the upstream's project list | A prefix search | 47 MB read per index; the platform's index of a level (R-DEB-036) is for levels |

**Choice:** (a). **Applied in the spec:** R-PYPI-014.

### Q-PYPI-17 · A mirror lists by names and by the upstream's list, never by a feed

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `names` and `listing` (chosen) | Both are the simple API; a private index's list is small | A pass over pypi.org reads 47 MB of list |
| (b) A feed from XML-RPC's `changelog_since_serial` | Incremental | An API pypi.org calls deprecated |

**Choice:** (a). **Applied in the spec:** R-PYPI-016.

### Q-PYPI-18 · A virtual page takes each file name from the first member that has it

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The union by file name, first member wins (chosen) | Files of one name are one file by R-PYPI-010's rule; a version split over members (the sdist local, the wheels upstream) is whole | Two members with different bytes under one name: the first's is served |
| (b) The first member that has the project, whole | Simple | A local sdist hides the upstream's wheels of every version |

**Choice:** (a). **Applied in the spec:** R-PYPI-017.

### Q-PYPI-19 · Errors are one line of text

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `text/plain`, `<code>: <detail>` (chosen) | What the four clients print of an index's error [I]; the platform's text shape, NuGet's | — |
| (b) Problem details | The management API's | Twine and pip print a JSON object |

**Choice:** (a). **Applied in the spec:** R-PYPI-002.

### Q-PYPI-20 · The setup snippets keep the token in the client's credential store

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `.netrc`, uv's and Twine's variables, Poetry's `http-basic` (chosen) | No token in `pip.conf`, `pyproject.toml` or a shell's history; each the client's documented way | One file or variable more |
| (b) The token in the index URL (`https://__token__:<token>@…`) | One line | The token lands in configuration files, logs and `uv.lock` |

**Choice:** (a). **Applied in the spec:** R-PYPI-020.

### Q-PYPI-21 · One e2e set with four cases, one per client's difference

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Four cases in one set and one image, each what one client does differently (chosen) | The owner's "a format adds a constant"; the classes' behaviour is the integration areas' | A difference no case names is found later |
| (b) Every client against every class (twelve runs) | Broad | Repeats the integration areas on the cluster, about three times the minutes |
| (c) No e2e set | Cheapest | Nothing shows that Poetry parses Quader's HTML or Twine reads its `409` |

**Choice:** (a). **Applied in the spec:** R-PYPI-025.

### Q-PYPI-22 · A version, a specifier set and a file name are bounded

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

PEP 440 and the file name grammars set no length; the strings come from uploads, upstream pages and metadata lines.

| Option | For | Against |
|---|---|---|
| (a) A version at most 255 bytes and ASCII, a specifier set at most 4,096, a file name at most 255 and printable ASCII (chosen) | 255 is the longest file name a file system stores, so no installable file is refused; outside ASCII, case folding would make two spellings one version | A version longer than any file name could hold is refused in a delivery rule too |
| (b) No bounds | As the packaging project | A metadata line of 64 KiB (R-PYPI-005) parses as thousands of clauses |
| (c) The 64 characters of NuGet's gallery (Q-NUGET-21) | Short | Refuses versions an installable file name holds |

**Choice:** (a). **Applied in the spec:** R-PYPI-004, R-PYPI-005.

### Q-PYPI-23 · A source distribution's file name is split at its last hyphen, or after the project's name when it is known

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

PEP 625's name has one hyphen; older sdists on pypi.org write the project's name with hyphens (`python-dateutil-2.8.2.tar.gz`) and pip
installs them.

| Option | For | Against |
|---|---|---|
| (a) Without the project the last hyphen, as the packaging project's `parse_sdist_filename`; for a project after its name, as pip (chosen) | The reference library's rule and pip's; every caller in the format knows the project, so the read is exact there | `foo-2-1.tar.gz` read alone is `foo-2` 1, read for `foo` it is `foo` 2.post1 |
| (b) The first hyphen after which a version follows | Reads a legacy version with a hyphen alone | Disagrees with the reference library |
| (c) Exactly one hyphen | PEP 625 | Refuses old sdists pip installs, so a remote leaves them out of its pages |

Measured once on 2026-12-12 against the packaging project 24.1, which pip vendors: of 38 file names, the ones it accepts and Quader
refuses are names R-PYPI-003 refuses (`_foo`, `foo.`, an empty name), an empty tag and path characters; the 27,667 versions and 52
specifier sets of the same run agreed in every form, order and match. **Choice:** (a). **Applied in the spec:** R-PYPI-005.

### Q-PYPI-24 · The form's digests are compared with the spool's after the part, and an MD5 is read in hex or base64

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

A multipart form carries `sha256_digest` and `md5_digest` as fields that Twine writes before `content` and uv and Poetry may write after
it [I]; the spool computes SHA-256 and MD5 of every byte it takes ([hooks.go](../../../internal/formats/hooks.go) `Digests` [V]). Twine
up to 6.1 writes the MD5 as a hexadecimal string (`hashlib.md5().hexdigest()` in `twine/package.py` of 6.1.0), and from 6.2 sends no
`md5_digest` at all (commit `88821f2780`, "remove MD5 hashing entirely", 2025-08-11), only `sha256_digest` and `blake2_256_digest` in hex
[V-doc, Twine's source read on 2026-12-12]; the upload API's documentation names URL-safe base64.

| Option | For | Against |
|---|---|---|
| (a) Spool the part, then compare the announced digests with the spool's before the archive is read; take an MD5 in either form, told apart by its length (chosen) | Works whatever order the fields come in; nothing is read of a file whose digest is wrong; Twine's and the documented form both pass | A wrong file is spooled whole before it is refused, within the repository's bounds |
| (b) `IngestOptions.Expect` while streaming | Refuses at the last byte as the ingestion does for every format | Needs the digests before the part, which a client that writes them after it does not send |
| (c) The MD5 in base64 only | The documentation's form | Refuses the form of Twine up to 6.1, which sends hex |

**Choice:** (a). **Applied in the spec:** R-PYPI-009.

### Q-PYPI-25 · The screen uploads a distribution through `/files/`

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

`ScreenPublisher` of a format that is also a `RawDeployer` names its route relative to the repository's `/files/` address
([view.go](../../../internal/formats/view.go) [V]); npm's screen uploads so (R-NPM-036).

| Option | For | Against |
|---|---|---|
| (a) The screen puts the file below `/files/`, which runs the format's deploy (chosen) | One path for the screen and a script; the deploy runs every check of the upload; no multipart form in the browser | The browser sends no digest of its own; Quader's is the file's |
| (b) The screen posts the multipart form of R-PYPI-009 with the SHA-256 the browser computed | The client's own route | A second upload path in the browser for the same checks |

**Choice:** (a). **Applied in the spec:** R-PYPI-011.

### Q-PYPI-27 · A wheel's core metadata is an ordinary item, and a delete of it alone is refused

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

A delete of a folder refuses the whole subtree with `409 generated_item` when it holds an item Quader generated
([storage.md](../storage.md) R-STOR-018 [V]), so a companion marked generated made `packages/<project>/` undeletable (measured in
`pypilocal` on 2026-12-12). NuGet's `.nuspec` was marked so until [Q-NUGET-185](nuget.md#q-nuget-185--the-nuspec-is-an-ordinary-item-and-a-delete-of-it-alone-is-refused).

| Option | For | Against |
|---|---|---|
| (a) The companion is an ordinary item; the format's removal hook refuses a delete that names it without its wheel (chosen) | A project's folder is deleted in one request; the wheel's delete still takes it (R-PYPI-008); a raw write of it is still refused | The malware gate and the signing job see it as an item: it is scanned (as R-PYPI-023 asks) and enumerated, and attested by no one (R-SIG-044) |
| (b) Generated, as NuGet's `.nuspec` was | The platform's mark of what Quader wrote | A project can be deleted only file by file |
| (c) The platform's folder delete skips generated items whose source goes with them | Right for NuGet too | A change of the storage contract for every format, outside F2's package |

**Choice:** (a). **Applied in the spec:** R-PYPI-008.

### Q-PYPI-28 · A local repository's files are `private, immutable`, its pages `private` and revalidated

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

R-PYPI-008 named `public` for a file. Whether an anonymous caller may read a file is decided by the repository's visibility and rules at
each request; npm's tarball and Debian's package file are served `private` for the same reason ([V] their handlers).

| Option | For | Against |
|---|---|---|
| (a) Files and `.metadata` `private, max-age=31536000, immutable`; pages `private, max-age=0, must-revalidate` (chosen) | No shared cache serves a private repository's file to a caller Quader would refuse; a client keeps a file for a year and revalidates a page with a `304` of no body | A shared cache in front of a public repository fetches again |
| (b) Files `public, …, immutable` | pypi.org's header [V-live] | A proxy between a private repository and its readers keeps a file for everyone |
| (c) Pages fresh for a period | Fewer requests | A local page is current after every upload and yank only if it is revalidated |

**Choice:** (a); a remote's periods stay Q-PYPI-12's and Q-PYPI-13's. **Applied in the spec:** R-PYPI-006, R-PYPI-008.

### Q-PYPI-35 · pip and Twine are one client of the setup

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

R-PYPI-019 names four clients. The format contract's kit requires of every client a configure and an install snippet
(`setup`, check 8 of [checks.go](../../../internal/formats/formattest/checks.go) [V]); Twine only publishes, and pip has no publish of its
own. Hugging Face joined `hf` and `huggingface_hub` the same way ([format.go](../../../internal/formats/huggingface/format.go) [V]).

| Option | For | Against |
|---|---|---|
| (a) One client `pip`, "pip and Twine": pip's index and token, Twine's `.pypirc` and upload as its publish snippets (chosen) | pip and Twine are the pair pypi.org documents for installing and publishing; the kit's rule stands for every format | One tab holds two tools |
| (b) Twine a client of its own with a configure snippet and no install | The four names of R-PYPI-019 | The kit's rule bent for one format; a tab without an install |
| (c) No Twine; uv and Poetry publish | Fewer snippets | The most used upload tool missing |

**Choice:** (a). **Applied in the spec:** R-PYPI-001, R-PYPI-020.

### Q-PYPI-36 · A README of reStructuredText or plain text is escaped by the server and answered as `text/plain`

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

R-PYPI-021 said the screens read `readmeContentType`, since the README operation rendered every source as Markdown. A PyPI description is
reStructuredText unless `Description-Content-Type` names another markup; read as Markdown, its underlines become rules and its `::` blocks
run into the text.

| Option | For | Against |
|---|---|---|
| (a) The view says the README is text (`ViewData.ReadmeText`); the README operation answers it escaped in a `pre` with `contentType` `text/plain`, and the screen wraps its lines (chosen) | One sanitizing place, the server's; every client of the API gets the text as written; the screen needs one class | A member more of the contract's `ViewData` |
| (b) The screen reads `readmeContentType` and shows the source | No server change | The operation still answers Markdown's HTML; the screen would need the source beside it |
| (c) Render reStructuredText | The page pypi.org shows | A second markup renderer and its sanitizing, for one format |

**Choice:** (a). **Applied in the spec:** R-PYPI-021; `PackageReadme.contentType` of [openapi.yaml](../../../api/openapi.yaml);
[architecture.md](../architecture.md) R-ARCH-008's `ViewData`.

### Q-PYPI-56 · A mirror stores a yanked file as any other

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Planned as any file of the page (chosen) | A lock file written before the yank pins it with `==`, which pip and uv still install (PEP 592); the download ahead stores it too | A version yanked whole takes a place of `maxVersionsPerPackage` |
| (b) A version yanked whole left out (`Skipped`) | Storage only for what an unpinned install takes | Such a lock file needs the upstream, which a mirror is there to spare |

**Choice:** (a). **Applied in the spec:** R-PYPI-016.

### Q-PYPI-57 · A listing reads the list again for each page of names

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

A lister keeps no state between calls, and its cursor is at most 4 KiB (`discover.MaxCursorBytes`), so a list's names cannot ride in it.

| Option | For | Against |
|---|---|---|
| (a) Read the list for each page; the cursor is the page's last name, the admitted names sorted (chosen) | Idempotent after a drain or on another replica; a scope with a literal part admits one page in most mirrors [I] | A scope that admits all of pypi.org reads 47 MB once per 10,000 names |
| (b) Keep the last list in the replica's memory for the pass | One read per pass | State the engine does not know of, tens of MB held per mirror, and another replica reads it again |

**Choice:** (a). **Applied in the spec:** R-PYPI-016.

### Q-PYPI-38 · PEP 740 attestations are kept, verified against the publisher's identity and served

Status: **Decided by the owner on 2026-12-12**: "(c) Store and verify", chosen from the options below as the development agent put
them to him. Specified the same day: R-PYPI-026 to R-PYPI-030 and [signatures.md](../signatures.md) R-SIG-080 to R-SIG-084; built
by PY-P4, PY-P5, PY-P7 and PY-10 to PY-13 except the screens and the guide (R-PYPI-030, R-SIG-083's sentences: PY-P6 of
[pypi-plan.md](../../projektplan/plans/pypi-plan.md)).

Context: a publisher's provenance (PEP 740) reaches an index as the upload's `attestations` field, and pypi.org serves it as
`data-provenance`. As specified before this answer, F2 read it past and served none (H-3251); Quader's receipt attestation (R-PYPI-024)
says what Quader received, not who built it. pip and uv verify no provenance when they install, by the sources read on 2026-12-12 [I];
a team checks it with a tool of its own (`pypi-attestations`).

| Option | Cost [I] | For | Against |
|---|---|---|---|
| (a) Later, a package after F2 | 0 in F2 | No installer reads it today [I] | A team that checks provenance with its own tool sees none through Quader until then |
| (b) Keep an upload's attestations and serve them as `data-provenance`, unverified | about 1.5 builder-days | The publisher's evidence passes through | Quader would serve a claim it has not checked, under its own address |
| (c) As (b), and verify each against the publisher's identity, shown as a publisher signature (R-SIG-009) (chosen) | about 4 builder-days and a policy of trusted identities per repository | Evidence Quader stands behind | A new signature kind and its settings in a phase whose clients do not read it |

**Choice:** (c). By rules.md §5 a decision at one format holds for every format: the verification of a publisher's attestation and the
policy of trusted identities are specified for the platform's signatures ([signatures.md](../signatures.md) R-SIG-009), and a format
whose protocol carries such an attestation takes them; one that cannot comes back to the owner as a decision of its own. The policy of
trusted identities per repository is the repository's own grants: an attestation is held to the CI job whose upload the repository
accepted ([signatures.md](../signatures.md) Q-SIG-451), and the formats without a publisher statement are the plan's question to the
owner. **Applied in the spec:** R-PYPI-026 to R-PYPI-030, H-3251, H-3310.

### Q-PYPI-58 · A copied release takes the companions the source holds

Status: **Decided by the development agent** on 2026-12-14 while building M8-6 — selected from the options below; it stands until the
owner objects.

Context: a wheel's core metadata (R-PYPI-008) and a file's provenance (R-PYPI-027) are items beside their file that no version links;
a file's row names their digests, which the page announces. A remote holds a wheel's core metadata only once it fetched it.

| Option | For | Against |
|---|---|---|
| (a) The closure names each companion the source holds; the target's row names the digest of a companion the copy brought, none of one it did not (chosen) | The target's page announces only what it serves; uv and pip resolve from `.metadata` as in the source | A copy from a remote announces no core metadata the remote never fetched (H-3544, closed by Q-PYPI-62) |
| (b) The files alone; the target reads the wheel again for its core metadata | No closure | Reads every wheel; the provenance cannot be rebuilt |
| (c) The source's row as it is | Simple | The target announces a companion it may not hold: a `404` where the page promised a file |

**Choice:** (a). **Applied in the spec:** R-PYPI-012; [decisions.md](../../decisions.md) ADR-494.

### Q-PYPI-59 · A yank travels with a new version; a held version keeps its own

Status: **Decided by the development agent** on 2026-12-14 while building M8-6 — selected from the options below; it stands until the
owner objects.

Context: a yank hangs on a version row (`pypi_yanks`), not on a file. A copy creates the version in the target or joins files to one
the target holds.

| Option | For | Against |
|---|---|---|
| (a) A new version takes the source's yank and reason; a version the target holds keeps its own (chosen) | The promoted release says what the source says, and pip skips it alike; a yank or unyank done in the target is not undone by a later copy | A held version promoted again does not take a yank set in the source since |
| (b) The yank is never copied | Simple | A broken release, yanked in staging, is installable after its promotion |
| (c) The source's yank always replaces the target's | The source decides | A copy silently undoes the target's own yank |

**Choice:** (a). **Applied in the spec:** R-PYPI-012, H-3543.

### Q-PYPI-60 · A removal takes no package row before its items

Status: **Decided by the development agent** on 2026-12-14 while building FC-35 — selected from the options below; it stands until the
owner objects.

Context: R-PYPI-001 listed `RemovalLocker` as implemented, and it is not. `LockRemoval` takes a package row before the item store deletes
the rows of a removal; OCI needs it because its push takes the package row first and then the rows of the layers it names. Read in the
code on 2026-12-14, PyPI's order after M8-1's cascade:

| Transaction | Order of its locks |
|---|---|
| Upload, `/files/` deploy (`commitFile`) | the file's new item row, the package row, the new rows of its companions; a live row at the path is never replaced (no overwrite) |
| A remote's fill (`commitFill`) | the cached file's row, replaced in place on a refresh, then the package row |
| A copy into the target (`OnItemsCopied`) | the target's rows, files before companions, an existing one kept or replaced, then the package row |
| A restore (`OnItemsRestored`) | a removed occupant (a removal), the restored rows, then the package row |
| A removal (`OnItemsRemoved`) | the rows it deletes, the package row, then the companions of its files (the cascade, local only); one for good holds the rows, takes the package row and then deletes ([Q-ARCH-207040](../architecture.md#q-arch-207040--a-removal-for-good-holds-the-files-then-their-packages-and-then-deletes)) |
| A yank | the package row alone |

| Option | For | Against |
|---|---|---|
| (a) No `RemovalLocker`: a removal takes its items, then the package row, the order of every writer (chosen) | A fill, a copy and a restore that hold an existing row while they wait for the package row are waited on, not waited for; nothing to build | The cascade takes a companion after the package row: two removals of one project whose deletes lock a companion before its file would wait in a circle, which PostgreSQL detects and the retry of `InTx` repeats (40P01); every writer inserts a file before its companions, so a delete by id in index order locks the file first |
| (b) `LockRemoval` takes the package rows of the removed files first | The order OCI and Go use; the cascade never meets a companion another removal holds | A fill refreshing a cached file and a copy keeping or replacing a target file hold that row while they wait for the package row, which the removal would then hold while it waits for the row: each a circle |

**Choice:** (a). **Rationale:** a locker serves a format whose writers take the package row before existing item rows; PyPI's writers
take them after, as [Q-HELM-29](helm.md#q-helm-29--a-removal-needs-no-removallocker) found for Helm. **Applied in the spec:** R-PYPI-001.
Unit `TestR_PYPI_001_ARemovalTakesNoPackageRowBeforeItsItems`.

### Q-PYPI-61 · A copy out of a remote reads the upstream's yank from the page it renews at the copy

Status: **Decided by the development agent** on 2026-12-15 while building SW-9 — selected from the options below; it stands until the
owner objects.

Context: a remote's yank is its upstream's, which the page the remote stores says; no yank is set on a remote (R-API-085), so its
version rows carry none, and a copy that read the row alone left a yank pypi.org set behind (H-3543). PEP 592 yanks a file, Quader a
version (Q-PYPI-9). The upstream may lift a yank later.

| Option | For | Against |
|---|---|---|
| (a) The copy reads the remote's stored page, renewed by the closure through the engine's freshness (chosen) | One read per copy, of the page as it stands; nothing written at a page's fill; a lifted yank is read as lifted | A copy while the upstream cannot be reached cannot renew a page past its period: refused ([Q-PYPI-64](#q-pypi-64--a-copy-out-of-a-remote-refuses-a-release-whose-page-the-upstream-did-not-renew)) |
| (b) Each page's fill records the yanks on the remote's version rows | The remote's screens would mark the yank too | A write and an audit event per changed version at every fill; a version whose first file is stored after its page's fill has no yank until the next fill, so the row is older than the page |
| (c) The copy fetches the page from the upstream whatever its freshness | The newest state | A request per copy even within the 600 s every client's read trusts |

**Choice:** (a). A release is yanked when a file the copy takes is listed yanked, with the first reason such a file names: pypi.org yanks a
release whole, and a file pip would skip stays one. A page that is not stored, or no longer lists the files, yanks nothing; the target's
own yank of a version it holds stays (Q-PYPI-59). **Applied in the spec:** R-PYPI-012, H-3543 (closed), Q-PYPI-64;
[decisions.md](../../decisions.md) ADR-580. Option (b) is built besides for the remote's own screens since SW-30
([Q-PYPI-63](#q-pypi-63--a-remote-records-its-upstreams-yank-at-each-fill)); the copy still reads the page it renewed.

### Q-PYPI-62 · A copy out of a remote fetches the core metadata of a wheel the remote has not stored

Status: **Decided by the development agent** on 2026-12-15 while building SW-9 — selected from the options below; it stands until the
owner objects.

Context: a remote stores a wheel's `.metadata` only when a client or a mirror's pass asks for it (R-PYPI-008, R-PYPI-016); a copy takes the
companions the source holds (Q-PYPI-58), so a wheel copied before that is listed without `core-metadata`, and uv and pip download the whole
wheel to resolve it (H-3544). A copy links blobs the source holds and writes none.

| Option | For | Against |
|---|---|---|
| (a) The closure fetches each missing `.metadata` through the remote's upstream, as a download ahead does, before it names the companions (chosen) | The bytes the upstream announces, held to the page's digest (`BeforeArtifact`); the remote keeps them; no new path in the copy | Background requests during a copy, bounded to 30 s; an upstream that cannot be reached leaves the wheel listed as before (R-PYPI-012) |
| (b) The target extracts `METADATA` from the stored wheel | No upstream | A zip needs ranged reads of the blob, which the data port does not make (R-PYPI-021); the copy gains a write of a new blob |
| (c) The remote's fill stores the `METADATA` it reads of the wheel as the `.metadata` | Every remote holds it, also offline | A fill that commits a companion is new to the remote engine; the stored bytes are Quader's, not the upstream's |

**Choice:** (a). Only a wheel's core metadata is fetched; an sdist has none, and a provenance stays the background job's (R-PYPI-029). The
target's row names the digest of the companion the copy brought. **Applied in the spec:** R-PYPI-012, H-3544 (closed);
[decisions.md](../../decisions.md) ADR-580.

### Q-PYPI-63 · A remote records its upstream's yank at each fill

Status: **Decided by the development agent** on 2026-12-15 while building SW-30 — selected from the options below; it stands until the
owner objects. **Built**: [remote_yank.go](../../../internal/formats/pypi/remote_yank.go), `SetRemoteYanks` of
[formatdata/pypi/store.go](../../../internal/formatdata/pypi/store.go); no migration.

Context: the screens read a version's yank from `pypi_yanks` (`Describe` of [view.go](../../../internal/formats/pypi/view.go)), which held
only a local's. A remote's page carried the upstream's `data-yanked` to pip, but its version list, its version page and its package page
never said **Yanked** (Q-PYPI-61's option (b), left open by SW-9). A remote's versions are the files it stored; a page lists more.

| Option | For | Against |
|---|---|---|
| (a) The page's fill writes the yanks of the held versions into `pypi_yanks`; the fill of a version's first file reads the stored page (chosen) | One row and one display for every yank (R-API-085); the view and the API stay as they are; the file's fill closes the window of a version stored after its page | A write per changed version at a fill, in the fill's transaction under the package's lock; the screens show the page as last filled, until a screen's read renews it (Q-PYPI-70) |
| (b) `Describe` of a remote reads the stored page | No write | A page of up to 64 MiB parsed for every list and search hit that names the version |
| (c) A column `source` in `pypi_yanks` | The screens could tell a person's yank from the upstream's by the row | A migration for what the repository's class already says: a remote's yank is always its upstream's, a local's always Quader's |

**Choice:** (a). The rule is the copy's (Q-PYPI-61): a version is yanked when a file of it the remote holds is listed yanked, with the first
reason such a file names in the page's order; a held file the page no longer lists yanks nothing. Nothing is recorded as an audit event: no
one in Quader changed anything. A page older than the stored one changes no row (`FillEvent.StoredAt`). A change raises the package's
revision. A project the remote holds no file of gets no row. **Applied in the spec:** R-PYPI-012, R-PYPI-013, Q-PYPI-70;
[api-and-ui.md](../api-and-ui.md) Q-UI-2148; [decisions.md](../../decisions.md) ADR-595.

```mermaid
sequenceDiagram
    participant C as client
    participant R as remote engine
    participant F as PyPI format
    participant DB as pypi_yanks
    C->>R: GET simple/six/ (stale)
    R->>F: PrepareFill: the page's files and yanks
    R->>F: OnFill (fill tx, package locked)
    F->>DB: yank held versions, unyank the rest
    C->>R: GET packages/six/<new file>
    R->>F: OnCommit: new version
    F->>DB: the stored page's yank of the file
```

### Q-PYPI-64 · A copy out of a remote refuses a release whose page the upstream did not renew

Status: **Decided by the development agent** on 2026-12-15 while building LO-44 — selected from the options below; it stands until the
owner objects. **Built**: `renewRemote` and `staleClosure` of [copy.go](../../../internal/formats/pypi/copy.go), `StoredPageState` of
[formatdata/pypi/remote_copy.go](../../../internal/formatdata/pypi/remote_copy.go); no migration.

Context: a copy out of a remote takes the yank of the page the remote stores (Q-PYPI-61). When the upstream does not answer within the
closure's 30 s (offline, its circuit open, unreachable), that page may be older than its period, and a yank pypi.org set since was missing
in the target; a target that holds the version keeps its own yank at a later copy (Q-PYPI-59), so nothing repaired it. The period is the
remote's `cache.metadataTtlSeconds` (PyPI's default 600 s, pypi.org's own `max-age`), which the page's cache entry records as its
`expires_at` at each validation, shortened by an invalidation. SW-9's closure renewed the page at every copy: the background upstream
counts a document current only when it was validated after its run began, so a copy asked the upstream even within the period.

| Option | For | Against |
|---|---|---|
| (a) A page past its period that the copy could not renew refuses each file of the release with `pypi_page_stale`; the period is the entry's `expires_at` (chosen) | A copy never takes a yank older than what a client's read trusts; the period is the setting the remote's form shows, as the engine reads it; a page within it costs no request | A release is not copied out of a remote whose upstream is away once its page aged past the period |
| (b) Copy with the stored page and a warning in the copy's report | The promotion goes through | The target holds an unyanked release pip installs; a warning in a pipeline's report is read by nobody |
| (c) A constant bound of 600 s whatever the setting | One number in the code | A remote set to 60 s or to a day would be judged by another period than its clients' reads |
| (d) Refuse whenever the upstream does not answer, within the period too | The newest state or nothing | A request per copy within the period every client's read trusts (Q-PYPI-61's option (c)) |

**Choice:** (a). The page is current when it is within its period, deleted upstream (the engine serves it without asking again, R-REPO-029),
or validated during the copy's renewal (so a period of 0 renews and copies); a project the upstream answers 404 for and the remote stores
no page of yanks nothing, as before. Only a page past its period is renewed, so the copy asks the upstream for the page as a client's read
does. The refusal is a closure item's (Q-OCI-336): the version is reported refused with the code and nothing of it copied; its class and
its reason are [Q-PYPI-7170](#q-pypi-7170--a-copy-says-why-the-page-was-not-renewed-through-the-one-classification-and-the-refusal-is-a-conflict)'s. A wheel's `.metadata` the upstream does not send refuses nothing: the copy is
correct without it, and only resolution is slower. **Applied in the spec:** R-PYPI-012; [decisions.md](../../decisions.md) ADR-580.

```mermaid
flowchart LR
  P{"stored page<br/>within its period?"} -->|"yes"| C["copy: the page's yank"]
  P -->|"no"| R["renew through the upstream (30 s)"]
  R --> V{"validated now,<br/>or 404 upstream?"}
  V -->|"yes"| C
  V -->|"no"| X["refused: pypi_page_stale"]
```

### Q-PYPI-70 · A remote's screen renews the project's page it shows the yank from

Status: **Decided by the owner** on 2026-12-15, "(b) Ansicht lädt nach", answering the gap of a remote whose screens showed the yank of the
project's page as last filled (H-3698, closed by this decision). **Built** (LO-63): `ViewPages` and `RefreshPage` of
[view_refresh.go](../../../internal/formats/pypi/view_refresh.go) over the remote's refresh of
[repositories-and-proxy.md](../repositories-and-proxy.md) [Q-REPO-625](../repositories-and-proxy.md#q-repo-625--a-screens-read-renews-a-remotes-stale-page-of-the-package-in-the-background).
Tests: the PyPI row of `TestR_REPO_027_AStalePageAScreenReadsIsRenewedOnceAndAFreshOneNever` (unit, `internal/formathost`).

Context: a remote records its upstream's yank at the fill of the project's page (Q-PYPI-63). The page is filled when a client, a mirror's
pass or a copy reads it after its 600 s; until then the remote's screens showed the yank as last filled, while pip got the newest at its
next read. A person who decides from the screens about a release nobody installed since the upstream yanked it saw no yank.

| Option | For | Against |
|---|---|---|
| (a) The screens show the page as last filled, with the time of the fill | No request a person causes | The person decides on an old state |
| (b) A view of a stale page refills it in the background and shows the new state in place (chosen by the owner) | The screen shows what pip gets, without a wait | A request to the upstream per page and period that a person looks at |
| (c) The view waits for the refill | The first answer is the newest | A screen waits on the upstream |

**Choice:** (b). The project's package screen and a version's screen of a remote that stores the project's page `simple/<project>` past
its period start one refresh of it; the fill's `OnFill` writes the yanks (Q-PYPI-63), and the screen, which reads every 3 s while the
answer says `refreshing`, shows **Yanked upstream.** or loses it in place ([api-and-ui.md](../api-and-ui.md) Q-UI-2206). A project name
that is not the normalized form names no page and starts none. It is a request Quader makes because a person looks at the project, within
the bounds of Q-REPO-625. **Applied in the spec:** R-PYPI-013, Q-PYPI-63; [decisions.md](../../decisions.md) ADR-595.

### Q-PYPI-110 · Everything of an upload's body but the file counts against the form's 16 MiB

Status: **Decided by the development agent on 2026-12-24** (package SRL-PYPIFORM-1, SR-107) — selected from the options below; it stands
until the owner objects.

**Built:** `formReader` and `readForm` of [upload.go](../../../internal/formats/pypi/upload.go).

Context: only the bodies of fields Quader reads past were counted. A known field sent again, a part's header and the rest of a refused
part cost nothing, so a form could go on without an end.

| Option | For | Against |
|---|---|---|
| (a) The reader under the form's parser counts every byte that is not the file's own against the 16 MiB the form has, at most 64 KiB of them before a part's content (chosen) | One number that exists; nothing Twine, uv or Poetry send is refused | The parser reads a few KiB ahead of what it needs |
| (b) The repository's upload limit around the whole body, and at most 1,024 parts | The helper other formats use | A package sends one part for each `classifiers`, `requires_dist` and `provides_extra`, and one with many extras would be refused; a file exactly at the limit would fail for the form around it; the limit can be many GB |

**Choice:** (a). A known field sent twice stays allowed: the first one counts and both are charged.

**Applied in the spec:** R-PYPI-009.

### Q-PYPI-111 · An upload is decided before its file when the form names it first

Status: **Decided by the development agent on 2026-12-24** (package SRL-PYPIFORM-1, SR-273) — selected from the options below; it stands
until the owner objects.

**Built:** `readContent` and `gate` of [upload.go](../../../internal/formats/pypi/upload.go).

Context: the whole file was taken before Quader asked whether the caller may publish the project, though Twine names the project first.

| Option | For | Against |
|---|---|---|
| (a) Decide when `content` begins, if the form has named the action, the protocol, the name and the version by then; else after the file (chosen) | No order of the fields is refused; the decision is the same one, on the same paths, taken once | Two moments for one decision |
| (b) Refuse a form that sends `content` first | One moment | The upload API does not fix the order ([Q-PYPI-24](#q-pypi-24--the-forms-digests-are-compared-with-the-spools-after-the-part-and-an-md5-is-read-in-hex-or-base64)) |
| (c) Decide after the file always | No code | A caller without the right has the upload limit taken for each refusal |

**Choice:** (a). What was decided early is not asked again; the commit checks the ownership and the file name under the package's lock as
before. The digests, the archive and the attestations' content are checked after the file.

**Applied in the spec:** R-PYPI-009.

### Q-PYPI-112 · A deploy through `/files/` is decided on its file name before its body is taken

Status: **Decided by the development agent on 2026-12-24** (package SRI-RAWDEPLOY-1, SR-310) — selected from the options below; it stands
until the owner objects.

**Built:** `RawDeploy` of [upload.go](../../../internal/formats/pypi/upload.go).

Context: a deploy was spooled and read whole before Quader asked whether the caller may publish the project, though the file's name says it.

| Option | For | Against |
|---|---|---|
| (a) The gate of [Q-PYPI-111](#q-pypi-111--an-upload-is-decided-before-its-file-when-the-form-names-it-first) decides on the parsed name before the body (chosen) | The same decision on the same paths, taken once; the ownership too | None found |
| (b) Decide for every format in the dispatcher, on what the path classifies as | One place | A format that writes a version otherwise in its path than in its rows would be asked twice for two coordinates, and PyPI's screen sends a bare file name that classifies as nothing |
| (c) Decide after the archive is read, as before | No code | Who may not publish learns it after the whole upload |

**Choice:** (a). The paths are those the file is stored at, not the one the `PUT` named. The archive is checked after it is read, and the
commit checks the ownership again, as before. It is an earlier refusal, not a bound on what a caller may send.

**Applied in the spec:** R-PYPI-011.

### Q-PYPI-380 · A distribution holds at most 150,000 entries

Status: **Decided by the development agent on 2026-12-25** (package SRF-PYENTRIES-1) — selected from the options below; it stands until the
owner objects.

**Built:** `MaxEntries`, `readZip` and `readTar` of [metadata.go](../../../internal/formats/pypi/dist/metadata.go), `addExtras` of
[zip.go](../../../internal/formats/untrusted/zip.go); tests `TestR_PYPI_005_ADistributionOfManyFilesIsRead`,
`TestR_ARCH_028_TheExtraFieldsAndCommentsOfAZipAreBounded`.

Context: the 10,000 entries of R-ARCH-028 refused real distributions at the upload, and a remote stored them without their facts. Of 59
files of 32 projects read from pypi.org on 2026-12-25, each project's current release, 19 hold more [V-live]:

| Entries, source distribution / wheel | Unpacked | Largest entry |
|---|---|---|
| homeassistant 2026.12.3: 62,448 / 59,585 | 279 / 281 MB | 3 / 7 MB |
| ansible 15.1.0: 58,215 / 19,866 | 336 / 208 MB | 6 / 3 MB |
| msgraph-beta-sdk 1.69.0: 29,714 / 29,714 | 236 / 241 MB | 72 / 72 MB |
| datadog-api-client 2.64.0: 28,138 / 11,850 | 99 / 33 MB | 12 / 2 MB |
| oci 2.195.1: 18,570 / 18,178 | 224 / 224 MB | 3 / 3 MB |
| home-assistant-frontend 20261223.0: 17,528 / 17,469 | 309 / 310 MB | 1 / 2 MB |
| tensorflow-cpu 2.22.1: none / 17,364 | 1,320 MB | 814 MB |
| msgraph-sdk 1.68.0: 17,154 / 17,154 | 133 / 136 MB | 39 / 39 MB |
| mkdocs-material 9.8.3: 14,593 / 14,591 | 13 / 15 MB | 1 / 2 MB |
| torch 2.16.0 (macOS): none / 13,238 | 525 MB | 378 MB |
| django 6.1.4: 10,315 / 3,697 | 47 / 24 MB | 1 / 0.4 MB |

| Option | For | Against |
|---|---|---|
| (a) Keep 10,000 | Nothing to build | The 19 files stay refused at an upload and without facts in a remote |
| (b) 150,000 for a wheel and a source distribution, a bound of the pass as conda's ([Q-CONDA-86](conda.md#q-conda-86--what-info-holds-is-bounded-as-a-pass-that-keeps-nothing-in-both-forms)) (chosen) | 2.4 times the most seen | What the readers keep of an entry takes memory: the figures below. It is charged to the request since [Q-ARCH-169330](../architecture.md#q-arch-169330--what-an-archive-reader-keeps-of-the-entries-is-charged-while-it-reads) |
| (c) No bound of entries | Never refuses a package for its files | An entry costs memory beside its name, which the bound of the names does not hold |

**Choice:** (b). The bound protects the memory of the names, not the content: one file is read, of at most 4 MiB. The inflated total (2 GiB),
the ratio, the 16 MiB of names and the 30 seconds stay. All 59 files are read within them, at an upload and at a remote's fill; the
longest read took 2.2 s.

An entry costs about 170 to 260 bytes of memory in a `.tar.gz` (its name, and the SHA-256 that tells an equal copy) and about 270 in a zip,
the name besides. The largest heap a read held, measured once on a development machine:

| | homeassistant | 10,000 entries, 16 MiB of names | 150,000 entries, short names | 150,000 entries, 16 MiB of names |
|---|---|---|---|---|
| `.tar.gz` | 19 MiB | 19 MiB | 32 MiB | 48 MiB |
| wheel | 31 MiB | 87 MiB, 16 MiB of comments among it | 62 MiB | 131 MiB, 16 MiB of comments among it |

One thing a zip's reader keeps had no bound: the extra field and the comment of every entry, up to 128 KiB each. Comments of 62 MiB held 125 MiB.
They are now held to 16 MiB together, for every format, before the standard library reads the directory. None of the 26 wheels with
1,000 entries or more has any.

**Applied in the spec:** R-PYPI-005, [R-ARCH-028](../architecture.md#r-arch-028--resource-limits-for-untrusted-package-content).

### Q-PYPI-7170 · A copy says why the page was not renewed through the one classification, and the refusal is a conflict

Status: **Decided by the development agent on 2026-12-27** (SRF-PYPICOPYSIDE-1) — selected from the options below; it stands until the
owner objects.

**Built:** `Renew` and `closurePath` of [copy_renew.go](../../../internal/formathost/copy_renew.go), `AttemptLog.Unrenewed` of
[attemptlog.go](../../../internal/proxy/attemptlog.go), `renewRemote` and `staleClosure` of
[copy.go](../../../internal/formats/pypi/copy.go); tests at R-PYPI-012.

Context: every page that was not renewed was refused as the upstream's failure, "copy it again once the upstream answers", also where the
remote was offline or a limit of Quader's held the request back. The closure asks through the remote's background upstream and not
through a route, so the classification of a copy's failed fetch ([Q-STOR-21860](../storage.md#q-stor-21860--why-a-copys-fetch-failed-is-classified-once-in-the-format-host-and-its-details-end-at-the-trace-id))
did not see it. Mostly there was no error to classify: the engine answers a stored page past its period without one.

| Option | For | Against |
|---|---|---|
| (a) The background upstream gets `Renew`, which returns why the page was not renewed, classified and worded by the functions of a file's failed fetch; PyPI puts it under its refusal as the cause, and the host reads it there (chosen) | One classification; PyPI sees no cause and can blame nobody; the format contract stays as it is | The engine's record of an attempt keeps one more fact: why it answered a stored page |
| (b) `ClosureItem` carries the failure | The contract says what travels | The contract's version rises, and every format could fill in a failure of its own |
| (c) PyPI names the page through `CopyFetches` | The path of a file's fetch as it is | A page is no file of the version, its read by a client answers the stored page as a success, and the copy would need the caller's right to fill the cache |

**Choice:** (a). A refusal is three sentences: the remote's stored page is past its period and could not be renewed, so the yank is not
known; why; whether copying again can help.

| Why the page was not renewed | `side` | Copying again |
|---|---|---|
| The upstream's error or rate limit | `upstream` | As R-CUR-034 says, with the time where one is known |
| No connection, or a request without an answer when the copy's 30 s end | `connection` | As R-CUR-034 says |
| The remote is offline | `quader` | Ends the same until somebody changes it |
| The upstream is held as unavailable, the pace, no turn or room within the 30 s, a store that does not answer | `quader` | May pass |

**The code** stays `pypi_page_stale`, since it names what the copy lacks. **Its class is `Conflict`** (`409`), as
`helm_provenance_unavailable`'s: the request asks for what the source's state does not allow, whoever's the failure was, and the failure's
own class stands in `fetch`. A `502` would call an offline remote the upstream's failure.

A process that cannot ask the upstream at all (no remote engine) fails the copy and refuses no release, as with a file's fetch. After a
page that was not renewed no `.metadata` is fetched, since the release is refused.

**Applied in the spec:** R-PYPI-012, Q-PYPI-64, [storage.md](../storage.md) R-STOR-019.

### Q-PYPI-8410 · The page says by the files that an installation builds

Status: **Decided by the development agent** on 2026-12-29 (package SRF-INSTALLSCRIPTS-1) — selected from the options below; it stands
until the owner objects. **Built:** `runsOf` of [view.go](../../../internal/formats/pypi/view.go), `PyPIVersionFiles` of
[pypi.sql](../../../internal/meta/postgres/queries/pypi.sql). Test: the kit's cases of
[runs_test.go](../../../internal/formats/pypi/runs_test.go).

Context: installing a source distribution runs the package's build code; a wheel is unpacked.

| The version's live files | Local | Remote |
|---|---|---|
| wheels alone | nothing | nothing |
| a source distribution and a wheel | `source-fallback` | `source-fallback` |
| a source distribution alone | `source-only` | `source-fallback`: the upstream may have a wheel no client has asked for |

| Option | For | Against |
|---|---|---|
| **(a) By the kinds of the files (chosen)** | Known for every version, from one statement the page ran already | It does not say what the build does |
| (b) Read `setup.py` or the build backend's name | Says more | Proves nothing: any backend runs code. Quader reads no build script (H-3253) |

**Choice:** (a). **Applied in the spec:** R-PYPI-021.

### Q-PYPI-17870 · A `Requires-Python` past its bound is refused, not cut

Status: **Decided by the development agent** on 2026-12-30 (package SRF-LONGTEXT-1) — selected from the options below; it stands until the
owner objects. **Built:** `ParseMetadata` of [metadata.go](../../../internal/formats/pypi/dist/metadata.go). Test:
`TestR_PYPI_005_ARequiresPythonIsBounded`.

Context: a header line may have 64 KiB, the row of a file holds 4,096 characters of `Requires-Python`. A longer one could not be
stored. The longest of 99,013 files of 34 projects of the public index has 53 characters [V].

| Option | For | Against |
|---|---|---|
| (a) Refuse it in the reader (chosen) | An upload learns what is wrong. A remote keeps the file as one whose metadata is not read | A file on a remote's page of the project has no facts |
| (b) Cut it | The file is stored with its facts | A cut condition is another condition |
| (c) A wider column | Nothing is refused | Up to 64 KiB of one file in every reading of the project's page, for a text no real file has |

**Choice:** (a). **Applied in the spec:** R-PYPI-005.

## What this does not cover

### H-3250 · A remote's file whose upstream page has no SHA-256 is stored unverified

Component: the remote's fill (R-PYPI-013). Subject: a file of an upstream index that lists no hash, which PEP 503 allows in HTML and PEP
691 as an empty `hashes`. Live since PY-4 (`BeforeArtifact` of [remote.go](../../../internal/formats/pypi/remote.go) announces no
digest for such an entry). The file is stored as the upstream sent it and its digest is Quader's; a client that
pins hashes catches a change later, one that does not installs it. pypi.org always sends SHA-256 [V-live]. What makes it real: a remote
of a private index that omits hashes, and an attacker between Quader and that index, which TLS verification (R-REPO-039) already blocks.

### H-3251 · pip and uv install without reading a provenance

Component: the pages (R-PYPI-028) and the installers. Subject: a file installed through Quader whose attestation is invalid or missing.
Live: since PY-10 Quader refuses an upload whose attestation fails and checks every stored one; since PY-11 a local repository's page
names the provenance, since PY-12 a remote's page names its upstream's, since PY-13 a virtual's names its member's. Quader shows the verdict at the file and alarms on an
invalid one; pip and uv read no `provenance` [I] and install the file. What makes it real: a team that relies on provenance without a
signature gate on the repository (R-SIG-061), which refuses such a file, and without a tool of its own.

### H-3310 · A remote holds a provenance to the publisher its upstream names, not to one Quader chose

Component: a remote's provenance (R-PYPI-029, [signatures.md](../signatures.md) R-SIG-080). Subject: a project of pypi.org whose Trusted
Publisher was changed by whoever took over the project's account. Live since PY-12. The new publisher's attestations verify against
the publisher pypi.org now names, and the file reads **Verified · public** with the new **Published from**; nothing compares it with the
publisher of the project's earlier versions. What makes it real: a takeover of a project's account on the upstream. The details name the
publisher of each file, and a signature gate with a chosen Sigstore identity anchor (R-SIG-061, a pattern such as
`https://github.com/pypa/.*`) refuses a file of another publisher.

### H-3252 · A project no claim covers is merged from every member

Component: the virtual merge (R-PYPI-017). Subject: an internal project in a local repository whose claim is missing, because it was
deleted or `autoClaim` is off, while a public project of the same name exists upstream. Live since PY-5 (`Merge` of
[virtual.go](../../../internal/formats/pypi/virtual.go); integration `pypivirtual` merges `six` of a local without `autoClaim` with the
stub's). The merged page lists the public versions too, and pip installs the highest. What makes it real: a virtual repository over that local and a remote, and a
project name someone registered upstream. A manual claim of the name (R-REPO-023) closes it.

### H-3253 · Quader builds no source distribution and reads no build script

Component: the local and remote classes. Subject: the client that installs an sdist, whose build backend runs code from the archive.
Live for every sdist. Quader scans the archive for malware (R-MAL-013) and serves it; what `setup.py` or a build backend
does on the client is outside what any index checks. The version's page says that installing it may build it (R-PYPI-021). What makes it real: a malicious sdist that the scanner's signatures do not know.

### H-3261 · The project list of a local repository reads every live file's row

Component: `simple/` of a local repository, since PY-4 of a remote, whose list is the rows of the files it cached (R-PYPI-006,
`projectList` of [handlers_local.go](../../../internal/formats/pypi/handlers_local.go)), and since PY-5 of a virtual, which reads each
member's list so (`virtualList` of [handlers_virtual.go](../../../internal/formats/pypi/handlers_virtual.go)) and decides the claims per
name and member from the replica's claim index, with no query. Subject: a repository of many files. Live since PY-3. Each request reads every live file's row and asks the read decision for their paths in chunks of 4,096, so its cost grows with the files, not the
projects; a caller with `read` can ask it again and again. No installer reads the list (Q-PYPI-14). What makes it real: a repository of
hundreds of thousands of files and a client that polls the list.

### H-3272 · A file the upstream removed stays on a remote's page

Component: a remote's page (R-PYPI-013, `withHeld` of [handlers_remote.go](../../../internal/formats/pypi/handlers_remote.go)). Subject: a
file pypi.org's administrators removed, a malicious upload among them, that a remote cached before. Live since PY-4. The remote keeps a
file it holds on its page when the upstream's page no longer lists it (Q-REPO-494), so a lock file that names it still installs, and so
does a client that resolves the project anew. The malware gate (R-MAL-013) decides the file as any other, by its signatures. What makes it
real: a removal for malware that the scanner's signatures do not know yet. Deleting the file from the remote closes it for that file.

### H-3893 · A direct reference in a distribution's metadata is fetched from where it points

Component: the local and remote classes (R-PYPI-005, R-PYPI-013). Subject: a wheel or sdist whose `Requires-Dist` names a project by a
direct reference (`name @ https://…`, `name @ git+https://…`). Live. Quader refuses no upload for it and cannot rewrite it: the
line is inside the file, whose SHA-256 the page announces. pip 25.2 refuses such a dependency only of a file it downloaded from
`files.pythonhosted.org` (`install_req_from_req_string` of its `req/constructors.py` [V-code]); every file Quader serves, a remote's of
pypi.org too, has Quader's address, so pip fetches the URL itself, past Quader's permissions, gates and audit. The address is the
author's content (the owner, 2026-12-15: "(a) Inhalt gehört dem Autor"). A reader sees the line among the version's dependencies before
installing (`metadata.dependencies`); its range `@ <url>` is read as unknown (`RangeHolds`, R-PYPI-023).
