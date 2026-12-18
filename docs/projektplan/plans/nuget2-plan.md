# NuGet v2 · PowerShell modules and Chocolatey packages through every NuGet repository

> **State (2026-12-18):** specified, nothing built, no package in work. Specified in this change:
> [formats/nuget.md](../../spec/formats/nuget.md) (R-NUGET-040 to R-NUGET-052, Q-NUGET-216 to Q-NUGET-232, H-4195 to H-4203, and
> R-NUGET-001's and R-NUGET-026's v2 sentences) and on the owning pages the two presets' rows and the terms sentence of R-REPO-062
> ([repositories-and-proxy.md](../../spec/repositories-and-proxy.md)), the NuGet entry of the ecosystems
> ([vulnerability-scanning.md](../../spec/vulnerability-scanning.md)) and the setup sentence of NuGet's clients
> ([api-and-ui.md](../../spec/api-and-ui.md)). Eight packages, 23.5 builder-days, no change of the platform's contracts. No question for
> the owner is open. A package that lands is deleted here in the same commit.

Written by the development agent on 2026-12-18 against `main` at `8433f3b44`. Marks: **[V]** read in this repository's code or a test's
record; **[V-doc]** read in a client's source: NuGet.Client at the tag `7.9.1.1`, PSResourceGet `v1.2.0` and `v1.3.1`, PowerShellGet
`v2.2.5.1`, the PackageManagement NuGet provider at `6c486d0` (2024-03-27), the Chocolatey CLI at the tag `2.8.0`; **[V-live]** a few
requests by hand to the PowerShell Gallery, Chocolatey's community repository, nuget.org and osv.dev on 2026-12-18; **[V-run]** the
clients run on 2026-12-18 against a stand-in v2 feed that logged every request: PowerShell 7.6.8 with PSResourceGet 1.2.0,
PowerShellGet 2.2.5 and PackageManagement 1.4.8.1, the .NET CLI 10.0.403 and nuget.exe 7.9.0, all in this project's NuGet clients image
(`quader-e2e-nugetclients:dev`), and the Chocolatey CLI 2.8.0 in its official image `chocolatey/choco:v2.8.0-linux`; **[I]** computed
or inferred. Builder-days and the seconds of tests to come are estimates [I].

## NuGet v2 in one flow

`Install-PSResource` through a virtual repository over a local one and a remote of the PowerShell Gallery, and a `choco push` through
the same virtual:

```mermaid
flowchart TB
  R["Register-PSResourceRepository -Uri …/api/nuget/acme/ps-all/v2<br/>(the URL ends in /v2: PSResourceGet takes it for v2)"] --> F["GET v2/FindPackagesById()?$filter=Id eq 'Az.Accounts' and IsLatestVersion eq true&amp;$inlinecount=allpages&amp;id='Az.Accounts'<br/>401, then Basic (NV2-2, R-NUGET-050)"]
  F --> P["the $filter parsed to a predicate; 400 for a form no client sends (NV2-1)"]
  P --> V{"virtual: claims, priority members,<br/>the first member wins a version (NV2-5)"}
  V --> L["the local's rows"]
  V --> M["the remote: the ID's version list and registration,<br/>rendered from the upstream's feed pages (NV2-4)"]
  M --> U["upstream FindPackagesById()?id='Az.Accounts'&amp;semVerLevel=2.0.0,<br/>next links by $skip or $skiptoken, within 32,768 entries"]
  L & M --> E["Atom entries of Quader's own: content src = …/ps-all/v2/package/Az.Accounts/5.3.0 (NV2-1)"]
  E --> D["GET v2/package/Az.Accounts/5.3.0 on the virtual → the member whose entry was served"]
  D --> H{"remote: SHA-512 = the entry's PackageHash?<br/>(302 to cdn.powershellgallery.com followed)"}
  H -- "no" --> X["502, nothing stored (NV2-4)"]
  H -- "yes" --> OK["stored and served; never a redirect to the upstream"]
  C["choco push acme-tool.1.2.3.nupkg -s …/acme/ps-all/v2 -k $env:QUADER_TOKEN"] --> PUT["PUT v2/ multipart, X-NuGet-ApiKey (NV2-2)"]
  PUT --> DT["the deploy target: R-NUGET-006's ingestion; the kind chocolatey, its links and scripts (NV2-3)"]
```

## The platform, today and what NuGet v2 needs

| Topic | Today [V] | What v2 needs | The smallest change | Specified (package) |
|---|---|---|---|---|
| Paths below a repository | every route is below `/v3/` ([routes.go](../../../internal/formats/nuget/routes.go)); any other path answers 404 `nuget_v2_unsupported` ([match.go:196](../../../internal/formats/nuget/match.go), `v2Message` of [errors.go](../../../internal/formats/nuget/errors.go), [codes.go:873](../../../internal/errs/codes.go)) | the routes of R-NUGET-040 below `/v2` | routes of the format; the code removed, `nuget_unknown_path` naming both roots; the manual's error codes and the naming conventions follow | R-NUGET-001, R-NUGET-040 (NV2-2) |
| A query language | the v3 search reads `q`, `skip`, `take` ([handlers_search.go](../../../internal/formats/nuget/handlers_search.go)) | the `$filter` forms of R-NUGET-042 | a parser in a new leaf `internal/formats/nuget/odata` ([layers.go](../../../internal/archtest/layers.go)) | R-NUGET-042 (NV2-1) |
| The rows an entry needs | `nuget_version` with `listed`, `published_at`, `is_semver2`, `metadata` jsonb ([00017_nuget.sql](../../../internal/meta/postgres/migrations/00017_nuget.sql)); the blob's `sha512` ([00002_storage_core.sql](../../../internal/meta/postgres/migrations/00002_storage_core.sql)); the download counts (`VersionEntry.Downloads`, [rows/read.go](../../../internal/formats/nuget/rows/read.go)) | every property of R-NUGET-041 | none: no migration | R-NUGET-041 (NV2-1, NV2-2) |
| Owners and Chocolatey's elements | `rows.Metadata` has neither ([rows/metadata.go](../../../internal/formats/nuget/rows/metadata.go)); the reader accepts every namespace below `http://schemas.microsoft.com/packaging/` ([nuspec.go](../../../internal/formats/nuget/nuspec/nuspec.go)), the 2013/05 namespace `choco pack` 2.8.0 writes included [V-run] | `owners` and five URLs | members of the jsonb, read by the `.nuspec` reader | R-NUGET-049 (NV2-3) |
| The kinds of a package | `kindOf` reads the declared package types: `dotnet-tool`, `template`, `msbuild-sdk` ([view.go](../../../internal/formats/nuget/view.go)) | `powershell-module`, `powershell-script`, `chocolatey` | `kindOf` reads the tags and the file list too | R-NUGET-048 (NV2-3) |
| The push body | the v3 push reads the multipart body through the spool and computes the SHA-512 ([handlers_publish.go](../../../internal/formats/nuget/handlers_publish.go)) | the same body on `PUT v2/` and `v2/package/`, chunked [V-run] | two routes to the same handler | R-NUGET-043 (NV2-2) |
| The upstream's discovery | `Discoverer` resolves a discovery document before every fetch ([remote.go](../../../internal/formats/remote.go)); NuGet's `ParseDiscovery` refuses anything but a JSON object ([remote/discovery.go](../../../internal/formats/nuget/remote/discovery.go)) | a v2 `service` document too | `ParseDiscovery` reads both kinds; `Discovery` names the v2 root | R-NUGET-045 (NV2-4) |
| The connection test | the stages HTTP, Credential and Format of the probe at the upstream URL ([probe.go](../../../internal/proxy/upstream/probe.go)); NuGet's `ProbeHint` refuses an answer without `resources` ([probe_hint.go](../../../internal/formats/nuget/probe_hint.go)) | a v2 service document passes | the hint reads both kinds and names both in its message | R-NUGET-045 (NV2-4) |
| An upstream's digest | `BeforeArtifact` announces `Digests`; the format declares `ChecksumRequireUnsupported` ([format.go](../../../internal/formats/nuget/format.go), [remote.go](../../../internal/formats/remote.go)) | the entry's `PackageHash` binds | the adapter announces it for a v2 upstream; the flag stays | R-NUGET-045 (NV2-4) |
| A provider's terms | `PresetTerms`, `TermsNoteAnaconda`, `termsNotes` ([catalog.go](../../../internal/formats/catalog/catalog.go)); the words of a note ([upstream-words.ts](../../../web/src/app/features/repositories/upstream/upstream-words.ts)) | Chocolatey's terms | `TermsNoteChocolatey` and its three texts | R-NUGET-046 (NV2-6) |
| The ecosystem of a repository | `formats.RepositoryEcosystems` (ADR-714) used by RPM and apk ([vulnerability.go](../../../internal/formats/vulnerability.go)) | none for the two galleries | NuGet implements it | R-NUGET-051 (NV2-6) |
| The client setup | `sourceURL` is `RegistryURL + "v3/index.json"` ([setup.go](../../../internal/formats/nuget/setup.go)); `SetupTemplate.Kind` and `RequiresAuth` exist ([formats/setup.go](../../../internal/formats/setup.go)) | `<v2feed>` and two clients | templates of the format; no contract change | R-NUGET-048 (NV2-7) |
| The e2e leg | set `nuget` runs every `TestNuGet…` but the closing and HA names ([e2e.sh](../../../deploy/dev/e2e.sh)), on `ubuntu-24.04` because of the 2.28 GB clients image ([release.yml](../../../.github/workflows/release.yml) `e2e-nuget`); `format_paths` of nuget ([e2e-legs.sh](../../../.github/scripts/e2e-legs.sh)); pwsh 7.6.8 with PSResourceGet 1.2.0 and PowerShellGet 2.2.5 come with the SDK base image `E2E_NUGETCLIENTS_SDK_IMAGE` ([versions.env](../../../tools/versions.env)) [V-run] | a Chocolatey CLI | a fourth client pod of `chocolatey/choco:v2.8.0-linux` by digest, its pin in `versions.env` | R-NUGET-052, Q-NUGET-231 (NV2-8) |

**Where FULL.md, the catalog and the spec differ from the code** (FULL.md is the orchestrator's to correct; the spec is corrected in this
change):

| FULL.md, the catalog or the spec said | Read on 2026-12-18 | Verdict |
|---|---|---|
| FULL.md block D: "NuGet v2 (OData; also Chocolatey, PowerShell)", a registry of its own | the packages are NuGet's; every client pushes with NuGet.Client [V-run] | a second protocol of the format `nuget` (Q-NUGET-216) |
| Catalog PKG-NUGET-004: the base feed address answers v1 and v2 | PSResourceGet takes a URL for v2 only when it ends in `/v2` [V-doc, V-run]; no v1 client exists in any image | v2 at `<repo>/v2`, no v1 (Q-NUGET-217, Q-NUGET-223) |
| Catalog PKG-NUGET-004: nuget.exe appends `api/v2/packages` to a v2 source | NuGet.Client 7.9.1 appends `/api/v2/package/` only to a source without a path [V-doc]; every client pushed to `<source>/` or `<source>/package/` [V-run] | the two push paths, no `api/v2` (R-NUGET-043) |
| Catalog PKG-NUGET-037: `Register-PSRepository … -Credential`, `Install-Module -Credential`, `-NuGetApiKey <username>:<token>` | PowerShellGet 2.2.5 finds and installs nothing from a feed that answers 401, with or without `-Credential` [V-run]; the key is the token alone (R-NUGET-012) | PSResourceGet the client; PowerShellGet for repositories readable without a credential (Q-NUGET-228, H-4196) |
| Catalog PKG-NUGET-038: "Supported from Chocolatey 1.2.0"; open whether it reads v3 | the CLI 2.8.0 reads v3 feeds too, without its list optimisation (`NugetList.cs` [V-doc]) | the setup names the v2 feed; v3 works without being offered |
| Catalog PKG-NUGET-038: a raised minimum metadata period for remotes of Chocolatey | its limits are per address and minute, its feed answers `max-age=1800` [V-live] | the format's 300 s; the upstream budget of R-LIM-022 is the tool (H-4199) |
| Spec R-NUGET-001: every path outside `<feed>/` answers `nuget_v2_unsupported` | as built [V] | replaced by R-NUGET-040 and `nuget_unknown_path` (NV2-2) |
| Spec api-and-ui.md: PowerShellGet and Chocolatey instructions are not offered | as built [V] | two clients (R-NUGET-048) |

## Packages

| ID | Content | Requirements | Files | Tests: tier, data, seconds [I] | Builder-days [I] | Depends on |
|---|---|---|---|---|---|---|
| NV2-1 | The leaf `nuget/odata`: the query parser (`$filter` subset, `$orderby`, `$skip`, `$top` with its bound, `$inlinecount`, `$select`, `id`, `searchTerm` with `tag:`, `includePrerelease`, `semVerLevel`, `targetFramework`, the 4 KiB and nesting bounds) and the writer (service document, `$metadata`, feed, entry, `m:count`, `next` link), with R-NUGET-041's properties from a row value; the leaf in `layers.go` | R-NUGET-041 (the writer), R-NUGET-042 (the parser) | `internal/formats/nuget/odata/{query,filter,write,metadata}.go`, `internal/archtest/layers.go` | unit: every request logged on 2026-12-18 as a vector, entries read back by a parser of NuGet's shape; about 1 s; a fuzz target of the parser in NuGet's fuzz matrix (dispatch and nightly only) | 3 | — |
| NV2-2 | The v2 feed of a local repository: the routes of R-NUGET-040, the handlers (service document, `$metadata`, `FindPackagesById`, `Packages(Id,Version)`, `Packages()`, `Search()`, the download, both pushes, the delete), the predicate on the store's rows with the search of R-NUGET-010 for `searchTerm`, `IsLatestVersion` over what a request may see, the 401 challenge, `nuget_unknown_path` in place of `nuget_v2_unsupported` (code, message, the manual's error codes, the naming conventions, the guide's troubleshooting, their tests) | R-NUGET-040, R-NUGET-041 (local), R-NUGET-042, R-NUGET-043, R-NUGET-044 (local), R-NUGET-050 | `internal/formats/nuget/{routes,match,errors,handlers_v2,v2_store}.go`, `internal/formats/nuget/store.go`, `internal/errs/codes.go`, `docs/manual/reference/error-codes.md`, `docs/developer/{nuget,naming-conventions}.md`, `internal/formats/nuget/guide/troubleshooting.md`, `test/integration/nuget/v2_local_test.go` | unit: routes and 404s, 0.3 s; integration `nuget`: queries, paging, push, delete, download, challenge on three IDs of a few 2 KiB packages, about 5 s | 4 | NV2-1, NV2-3 |
| NV2-3 | The package's facts: `owners` and Chocolatey's five URLs in the `.nuspec` reader and `rows.Metadata`, the kinds `powershell-module`, `powershell-script`, `chocolatey` in `kindOf`, Chocolatey's three scripts in R-NUGET-039's file list and its sentence | R-NUGET-048 (the kinds), R-NUGET-049 (backend) | `internal/formats/nuget/nuspec/nuspec.go`, `internal/formats/nuget/rows/metadata.go`, `internal/formats/nuget/view.go`, the file-list reader of R-NUGET-039 | unit: `.nuspec` documents and file lists of a few hundred bytes, 0.2 s | 1.5 | — |
| NV2-4 | The remote of a v2 upstream: `ParseDiscovery` and `ProbeHint` for the service document, the ID's feed (`FindPackagesById` and its `next` links by `$skip` and `$skiptoken`, on the origin and the extra hosts, within 32,768 entries and 32 MiB) stored as its pages, the version list and the registration rendered from them, an entry's ID from its title, Chocolatey's dependencies, the package from `content src` with its redirect, the `PackageHash` announced; the upstream feed reader in the leaf; the NuGet stub's v2 face (service document, pages of 40 with skiptokens, a redirect to its second host, a wrong hash on demand) | R-NUGET-045 (the upstream) | `internal/formats/nuget/odata/read.go`, `internal/formats/nuget/remote/{discovery,v2feed}.go`, `internal/formats/nuget/{remote,remote_fill,probe_hint}.go`, `test/nugetstub/v2.go`, `test/integration/nuget/v2_remote_test.go` | unit: the galleries' pages of 2026-12-18 cut to three entries (a few KiB), 0.3 s; integration `nuget` against the stub: 150 versions in pages of 40, a hash mismatch, the v3 version list and registration of a v2 remote, about 3 s | 4.5 | — |
| NV2-5 | v2 through every remote and every virtual: v2 entries of a remote from its rendered registration (a v3 upstream's too), the ID reads that fill, the search passed through in the upstream's protocol and answered from the remote's rows in the other, the upstream's paging hidden; the virtual's merged ID reads and merged search with its own `$skip`, push and delete to the deploy target | R-NUGET-044 (remote, virtual), R-NUGET-045 (every remote), R-NUGET-047 | `internal/formats/nuget/{handlers_v2_remote,handlers_v2_virtual,search_v2}.go`, `test/integration/nuget/v2_virtual_test.go` | unit: the merge over fakes, 0.2 s; integration `nuget`: a virtual over a local and the stub's v2 remote, a v2 read of a v3 upstream, a passed-through search counting one upstream request, about 3 s | 4 | NV2-2, NV2-4 |
| NV2-6 | The presets `powershell-gallery` and `chocolatey` with their hosts, Chocolatey's terms and `TermsNoteChocolatey` with its three texts, the presets' repositories of the project `upstream`, a v2 upstream's mirror by `names` alone, `RepositoryEcosystems`; R-REPO-062's verification sentence after a check of both probes | R-NUGET-045 (the mirror), R-NUGET-046, R-NUGET-051 | `internal/formats/nuget/{format,presets,mirror_plan,ecosystems}.go`, `internal/formats/catalog/catalog.go`, `web/src/app/features/repositories/upstream/upstream-words.ts`, `docs/spec/repositories-and-proxy.md` | unit: presets, terms, the ecosystem per repository, the mirror's methods, 0.2 s; web unit: the three texts | 1.5 | NV2-4 |
| NV2-7 | The screens and the setup: the clients `powershell` and `chocolatey` with configure, publish and the install forms of the three kinds, PowerShellGet's fold for a repository readable without a credential, the guide's sections and troubleshooting rows, the clients in the web's list, the version page's five links and the scripts' note; the renders | R-NUGET-048, R-NUGET-049 (screen) | `internal/formats/nuget/setup.go`, `internal/formats/nuget/guide/{configure,authenticate,install,publish,troubleshooting}.md`, `web/src/app/features/setup/clients.ts`, `web/src/app/features/packages/package-version.ts`, `web/src/app/views/packages/package-version-view.html` | unit: every snippet with and without a credential, kit check 8, 0.3 s; web unit; renders about 8 | 2.5 | NV2-2, NV2-3 |
| NV2-8 | The e2e cases `TestNuGetV2PSResourceGet`, `TestNuGetV2PowerShellGet`, `TestNuGetV2Chocolatey` in the set `nuget`; the Chocolatey client pod by digest and its pin; the stub's v2 face in the cluster; `docs/developer/e2e.md`'s NuGet clients and test-cost.md's NuGet rows | R-NUGET-052 | `test/e2e/nuget_v2_test.go`, `deploy/dev/{e2e.sh,chocolatey-client.yaml}`, `tools/versions.env`, `.github/scripts/client-images.sh`, `docs/developer/{e2e,test-cost}.md` | e2e: three cases, packages of about 2 KiB built in the test, about 2.5 min of the step and about 40 s of the image's pull and load [I] | 2.5 | NV2-5, NV2-7 |

NuGet v2: 23.5 builder-days [I]. At most four builders, and no two at once in the same file:

| Builder | Packages, in days from the start |
|---|---|
| 1 | NV2-1 (0 to 3), NV2-2 (3 to 7), NV2-5 (7 to 11) |
| 2 | NV2-4 (0 to 4.5), NV2-6 (4.5 to 6) |
| 3 | NV2-3 (0 to 1.5), NV2-7 (7 to 9.5) |
| 4 | NV2-8 (11 to 13.5) |

The longest chain is NV2-1 → NV2-2 → NV2-5 → NV2-8, about 13.5 days. NV2-1 and NV2-4 write separate files of the new leaf
(`query`, `filter`, `write`, `metadata` against `read`); NV2-4 renders a v2 upstream into the v3 forms with the existing renderer and
needs no writer. NV2-2 owns `routes.go`, `match.go` and `errors.go` and declares every v2 route, the remote's and the virtual's
included, so NV2-5 adds handlers in files of its own. NV2-3 is the only package in `view.go` and the `.nuspec` reader; NV2-6 the only
one in `format.go`; NV2-7 the only one in `setup.go` and the web. The word `nuget` of the leg's list covers every file of the plan
(`^internal/formats/nuget/`, `^test/nugetstub/`, `^test/e2e/nuget_`), so `format_paths` does not change.

## The tests and what they cost in CI

Each behaviour once, at the cheapest tier (R-NUGET-052): the forms of the clients are unit vectors and integration cases with the
requests as logged on 2026-12-18; the clients themselves run three cases. Against
[test-cost.md §17](../../developer/test-cost.md#17-what-a-format-costs-per-tier-2026-12-09) and the leg `e2e (nuget)` of 1,341 s in
run 2 [V]:

| Tier | NuGet v2 [I] | What every push gains [I] |
|---|---:|---|
| Unit, package seconds | about 2.5 (the leaf 1.3, the format 1.2) | about 1 s of the unit job |
| Kit | 0 (check 8 holds the new templates in the existing run) | 0 |
| Integration, package seconds | about 11 in the area `nuget` (local 5, remote 3, virtual 3) | about 11 s on the shard of `nuget` |
| Fuzz | one target in NuGet's fuzz matrix | 0: the matrix runs on a dispatch and in the nightly [V: skipped on both pushes of test-cost.md] |
| e2e leg, minutes | about 3.2 more on `e2e (nuget)`: the three cases about 2.5, the Chocolatey image's pull and load about 0.7 (342 MB compressed [V-live]) | 0 on a push that does not change NuGet's paths; about 3.2 runner-minutes on one that does |
| Client image | `chocolatey/choco:v2.8.0-linux@sha256:387969cd…`: 342,458,789 bytes compressed, 916 MB unpacked, amd64 only [V-live, V-run]; PowerShell is in the NuGet clients image already | 0 on other pushes: only NuGet's leg loads it |
| Renders, tests | about 8 (two setup tabs, the version page of a module and of a Chocolatey package, the creation flow with the two presets and the terms' dialog) | at most the selection's pairs on a push that does not change the screens |
| Nightly, minutes | about 3.2 more on `format-nuget` (GitHub-hosted, outside the lanes [V]) | 0 |

- **What each e2e case shows that no cheaper tier does**: PSResourceGet's reading of the `/v2` address, its 401 retry with Basic and
  its message without `-Credential`, its own `$skip` paging and its install by a path it builds itself; PowerShellGet's registration
  probes and its find and install on a public repository; the Chocolatey CLI's `$metadata` read, its `Packages()` queries for `info`,
  `outdated` and `upgrade`, its dependency install and its 401 message. The queries, the merges, the digests and the challenge are the
  integration cases'.
- **No size.** Payloads are a module of one function and two Chocolatey packages of a `.nuspec` and a one-line script, about 2 KiB each,
  built in the test; the bounds (6,000 entries, 32,768 versions, 4 KiB of `$filter`) are unit cases of declared counts, not data.
- **On a developer's arm64 machine** the Chocolatey image runs under emulation and needs `MONO_ENV_OPTIONS=--interpreter`; without it
  Mono 6.12 aborts in its first managed call [V-run]. CI's runners are amd64.

**With 25 formats.** NuGet v2 is NuGet's: it adds no leg, no set and no image to any other format, and nothing to a push that does not
change NuGet's paths. A push that does pays about 3.2 runner-minutes more on the one NuGet leg; the nightly's `format-nuget` grows by
the same. Under the structure §4.4 measured (every push starting every leg) that would have been 3.2 minutes on every push; under the
owner's rule of 2026-11-20 a push of shared code runs npm's leg alone, so v2 adds 0 to it [I].

## Screens

By the owner's "simple by default" (R-UI-067): **New NuGet repository** is unchanged in its steps; the remote's one-click upstreams are
nuget.org, **PowerShell Gallery** and **Chocolatey community**, the last with its red terms mark and the confirmation "Our machines use
the community repository only through this repository" when the remote is switched on, created or moved there (Q-UI-2322). No protocol
field: the connection test says which protocol it found. **Set up client** gains the tabs **PowerShell** and **Chocolatey** beside .NET
CLI, NuGet CLI and Visual Studio; PowerShellGet's registration sits in a fold of the PowerShell tab for a repository readable without a
credential. A module's and a script's page offer the PowerShell tab's install forms, a Chocolatey package's page the Chocolatey tab's,
with the links Package source, Software source, Documentation, Issues and Mailing list among the links, and the note that its scripts
run on install and may download. The `PackageHash` stays in the details (R-UI-283). Rendered before landing in both schemes, wide and
narrow, with a module of five commands, a Chocolatey package with all five links and three scripts, the two presets in the creation
flow and the terms' dialog (hard rule 11).

## Questions for the owner

None. The nearest to one is the Chocolatey preset's terms (Q-NUGET-225): its terms allow exactly what a remote is, a caching repository
with the community repository as upstream, and the development agent put them on the preset because they restrict organisations
and because the limits count against Quader's address, under the owner's rule of 2026-12-18 for a provider's terms. The second is that
an install script's vendor download stays outside Quader (Q-NUGET-226), which follows the owner's rule of 2026-12-15 for an address an
author wrote into a package; internalizing installers would change the packages' bytes and is not offered.
