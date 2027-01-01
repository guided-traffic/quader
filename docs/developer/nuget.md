# The NuGet format

Status: the package screens, the setup snippets and the guide of the format are written (phase 4, WP3.1h; see "The package view, the setup snippets and the guide" below). The format is registered with its skeleton (phase 4, WP3.1c): the route table of the whole NuGet v3 protocol, the matching
and the classification of paths, the service index, the error shape, the settings and the configuration section, and the data port interface.
The push, the unlist, the relist and the delete are built ([the write side](#the-write-side)). The symbol push is built ([symbol packages](#symbol-packages)). The embedded files of a version are built
([the embedded files](#the-embedded-files)). Autocomplete (R-NUGET-011) runs on the search's road, and the symbol server and the
symbol proxy (R-NUGET-021, R-NUGET-022) serve the PDBs the job `nuget-symbol-index` extracts ([symbol packages](#symbol-packages)): every
route of the table has its handler.
The requirements are in [spec/formats/nuget.md](../spec/formats/nuget.md); the contract the format implements is in [formats.md](formats.md).

## The format

Package [internal/formats/nuget](../../internal/formats/nuget), registered by [internal/formats/all](../../internal/formats/all/all.go). It
imports the format contract and the leaf packages below, and reaches its tables only through the `Store` port.

| File | Responsibility |
|---|---|
| [format.go](../../internal/formats/nuget/format.go) | `Format`, `Descriptor` (the catalog facts: the classes `local`, `remote` and `virtual`, Q-NUGET-28, Q-NUGET-56; the upstream, the 300 s and 1800 s periods, `ChecksumRequireUnsupported`, `NotifyAreas`, `DataPort`), `Inspect` (reads a package for the roads around the push route, Q-NUGET-38) |
| [routes.go](../../internal/formats/nuget/routes.go) | The route table of R-NUGET-001, written once; the route names (`nuget.flatcontainer.nupkg`, Q-NUGET-30); `op`, which records `X-NuGet-Session-Id` |
| [match.go](../../internal/formats/nuget/match.go) | The matchers of the protocol paths of both feeds, `Match` (the 404 `nuget_unknown_path`, the normalization of the ID, the version and the file name), the package-name rule `names` |
| [paths.go](../../internal/formats/nuget/paths.go) | The canonical paths (`NupkgPath`, `NuspecPath`, `PackageDocumentPath`), `Classify`, `CanonicalPath` (route to canonical path) and `StoredPath` (protocol path to canonical path), the routing name of a symbol key |
| [index.go](../../internal/formats/nuget/index.go) | `ServiceIndex` (the document), `handleIndex`, the weak ETag and `If-None-Match` |
| [errors.go](../../internal/formats/nuget/errors.go) | `WriteError`: the one-line `text/plain` body `<code>: <message>`, the Basic challenge, `Retry-After` capped at 30 s, the message of the 404 of an unknown path, which names both roots (`unknownPathMessage`) |
| [settings.go](../../internal/formats/nuget/settings.go), [settings.schema.json](../../internal/formats/nuget/settings.schema.json) | The `nuget` member of a repository document: `deleteMode`, `forwardSearch`, `vulnerabilityInfo`; `settingsOf` |
| [vuln_documents.go](../../internal/formats/nuget/vuln_documents.go) | The vulnerability information of Quader's own data (R-VULN-018): the documents `v3/vulnerabilities/index.json` and `quader.json`, the mode and its default (`vulnInfoModeOf`), whether the service index lists the resource (`vulnListing`, an input of `indexETag`), the weak ETags, the page rendering and the NuGet intervals; [developer/vulnerabilities.md](vulnerabilities.md#d--client-audits-r-vuln-017-r-vuln-018) |
| [vuln_upstream.go](../../internal/formats/nuget/vuln_upstream.go) | Mode `upstream` (R-NUGET-023): the listing of a remote (its stored service index) and of a virtual repository (`vulnMembers`), the index and the pages a remote serves from its cache, the canonical page path by digest (`vulnPagePath`, Q-NUGET-190), the virtual repository's renamed concatenation of at most 16 pages (`concatVulnIndexes`, Q-NUGET-191), whose pages leave out the internal names but for the upstream's copies (`withoutInternal`, `onlyCopies`, Q-NUGET-27260, Q-VULN-41140), written entry by entry within the meter, the context, the bytes of a document (`remote.VulnPageNarrowed`) and `maxCopyPairs` |
| [bind.go](../../internal/formats/nuget/bind.go) | `Bind`: the `nuget` section of the configuration per Host; `archiveLimits` maps `nuget.archive` onto `nupkg.Limits` |
| [store.go](../../internal/formats/nuget/store.go) | The data port interface `Store`; the block `>>> M3 nuget-read` holds the reads of the document and search packages, the block `>>> NuGet v2` the two reads of the v2 feed (`V2Versions`, `V2Entries`); `RecordUpstreamVersions` records the versions a v2 upstream's feed of more pages offers (R-REPO-079) |
| [handlers_v2.go](../../internal/formats/nuget/handlers_v2.go), [v2_store.go](../../internal/formats/nuget/v2_store.go) | The v2 feed ([below](#nuget-v2-the-feed-and-its-odata-leaf)): the service document, `$metadata` and the queries' handler, `answerCandidates` (the entries of an ID's versions a remote or a virtual hands over); a local repository's answer from the store's rows (`v2FromRows`) |
| [handlers_v2_remote.go](../../internal/formats/nuget/handlers_v2_remote.go), [handlers_v2_virtual.go](../../internal/formats/nuget/handlers_v2_virtual.go), [search_v2.go](../../internal/formats/nuget/search_v2.go) | A remote's and a virtual's v2 answers: an ID's versions from the upstream (`v2RemoteVersions`) or the merged registration (`v2VirtualVersions`); the search passed through to a v2 upstream (`askV2Upstream`, `v2Keeper`) or answered from the rows, and a virtual's merged search (`v2VirtualSearch`, `mergeV2`) |
| [view.go](../../internal/formats/nuget/view.go) | The `ViewAdapter` of the package screens: `Compare`, `Describe`, `Find`, `Withheld`, `Stored`, and `viewPort`, the part of the data port it reads (Q-NUGET-48) |
| [setup.go](../../internal/formats/nuget/setup.go) | `clients` (dotnet, nuget, visual-studio on v3; powershell, chocolatey on v2) and `SetupTemplates` (Q-NUGET-49), the v2 clients' in `v2Templates` (R-NUGET-048) |
| [guide.go](../../internal/formats/nuget/guide.go), [guide/](../../internal/formats/nuget/guide) | `Guide` and its Markdown templates, one file per section (Q-NUGET-50) |
| [exposure.go](../../internal/formats/nuget/exposure.go) | The exposure adapter: packages and versions, no tags; NuGet's range grammar. `hiddenVersion` and `onRulesEndpoint` are the questions the handlers ask (R-NUGET-034, [NuGet on a customer endpoint](#nuget-on-a-customer-endpoint)) |
| [remote.go](../../internal/formats/nuget/remote.go), [remote_fill.go](../../internal/formats/nuget/remote_fill.go), [handlers_remote.go](../../internal/formats/nuget/handlers_remote.go) | The remote class ([below](#the-remote-class)) |
| [handlers_symbols_serve.go](../../internal/formats/nuget/handlers_symbols_serve.go) | The symbol server (R-NUGET-021, R-NUGET-022): the key and the `SymbolChecksum` header, `SymbolCachePath` (a remote's cache path per set of checksums, Q-NUGET-176), the local, remote and virtual answers, `symbolMiss` (a symbol server's 403 to a request without checksums is a 404) |
| [handlers_embedded.go](../../internal/formats/nuget/handlers_embedded.go) | The icon, the license and the README of a version, read out of the stored `.nupkg` ([the embedded files](#the-embedded-files)) |
| [nugettest](../../internal/formats/nuget/nugettest/store.go), [view.go](../../internal/formats/nuget/nugettest/view.go), [v2.go](../../internal/formats/nuget/nugettest/v2.go) | The in-memory twin of the port, for the conformance kit and unit tests; it records the versions `InsertVersion` is handed and answers the view reads over them, its find over the repositories `BindRepo` or kit check 15's `BindView` named, and the v2 reads with the download counts of `Downloads` |

### Two kinds of path

A *protocol path* is what a client requests below `/api/nuget/<projectKey>/<repoKey>/` (`v3/flatcontainer/acme.widgets/1.2.3/acme.widgets.1.2.3.nupkg`); the routes match
it. A *canonical path* is where the item lives (`acme.widgets/1.2.3/acme.widgets.1.2.3.nupkg`, R-NUGET-005); `Classify`, `PackageDocumentPath` and the helpers of
`paths.go` speak it, and `CanonicalPath(route, params)` maps one to the other. The two are never mixed, because the package ID `v3` has the canonical path
`v3/index.json`, which is also the service index (Q-NUGET-29). `StoredPath`, the contract's `formats.StoredPather`, maps a protocol path through `Match` and `CanonicalPath`; the kit classifies the route examples through it and the explanation of a virtual repository reads a client's path with it (Q-REPO-689). The fixture maps a package document back (`Fixture.Protocol`, [formats.md](formats.md)).

### The routes

Names are the handler names of R-NUGET-028; paths are relative to `/api/nuget/<projectKey>/<repoKey>/`. A write is a `Local` class route with `Route.APIKey`.

| Route | Method and path | Kind and action |
|---|---|---|
| `nuget.index` | GET `v3`, `v3/`, `v3/index.json` | computed, read; built |
| `nuget.flatcontainer.index` | GET `v3/flatcontainer/{id}/index.json` | metadata, read |
| `nuget.flatcontainer.nupkg` | GET `v3/flatcontainer/{id}/{version}/{id}.{version}.nupkg` | download, read |
| `nuget.flatcontainer.nuspec` | GET `v3/flatcontainer/{id}/{version}/{id}.nuspec` | download, read |
| `nuget.flatcontainer.embedded`, `nuget.flatcontainer.readme` | GET `v3/flatcontainer/{id}/{version}/{icon,license}`, `…/readme` (the README route declared `Wiki`) | metadata, read |
| `nuget.registration.index`, `.page`, `.leaf` | GET `v3/{registration,registration-gz,registration-semver2}/{id}/index.json`, `…/page/{lower}/{upper}.json`, `…/{version}.json` | metadata, read |
| `nuget.search`, `nuget.autocomplete` | GET `v3/search`, `v3/autocomplete` | volatile, read |
| `nuget.push` | PUT `v3/package`, `v3/package/` | upload, deploy, API key |
| `nuget.delete` | DELETE `v3/package/{id}/{version}` | delete, delete, API key |
| `nuget.relist` | POST `v3/package/{id}/{version}` | admin, deploy, API key |
| `nuget.symbolpush` | PUT `v3/symbolpackage`, `v3/symbolpackage/` | upload, deploy, API key |
| `nuget.symbols` | GET `v3/symbols/{key...}` | download, read |
| `nuget.v2.service`, `nuget.v2.metadata` | GET `v2`, `v2/`; `v2/$metadata` | computed, read |
| `nuget.v2.entry` | GET `v2/Packages(Id='{id}',Version='{version}')` | volatile, read |
| `nuget.v2.findpackagesbyid`, `nuget.v2.search`, `nuget.v2.packages` | GET `v2/FindPackagesById[()]`, `v2/Search()`, `v2/Packages[()]` | volatile, read |
| `nuget.v2.download` | GET `v2/package/{id}/{version}` (the flat container's handler) | download, read |
| `nuget.v2.push` | PUT `v2`, `v2/`, `v2/package`, `v2/package/` (the v3 push's handler) | upload, deploy, API key |
| `nuget.v2.delete` | DELETE `v2/{id}/{version}` (the v3 delete's handler) | delete, delete, API key |

The two publish routes take one trailing slash (`matchPublish`): the .NET SDK sends `PUT <feed>/v3/package/` for the index entry `<feed>/v3/package` ([Q-NUGET-66](../spec/formats/nuget.md#q-nuget-66--the-publish-resources-accept-a-trailing-slash)).
Every other route keeps the strict match, in which a trailing slash is a refusal.

`Match` normalizes what the path names: the ID is validated with the upstream rule and lowercased, the version resolved to its URL form, and a file name must be the ID and
version of the directories above it (`{id}.{version}.nupkg`, `{id}.nuspec`) in any casing and spelling. An ID, version or file that cannot exist answers 404 `not_found`
(a client that probes a source for an ID it does not hold must not fail its restore); a path no route accepts answers 404 `nuget_unknown_path` with the absolute URLs of the
service index and the v2 feed of the addressed repository, from `formats.RefusalFrom`. `v2/{id}/{version}` matches only an ID and a version, so PowerShellGet's
probe `v2/api/v2` is a 404 and not the 405 of the delete's address. The routes of the vulnerability information (remote and virtual repositories) are added with the
classes that serve them.

### Adding a handler

1. Name the method in the route table ([routes.go](../../internal/formats/nuget/routes.go)) and write it in `handlers_<topic>.go`.
2. Read the replica's settings with `f.replicaOf(rq.Host)`; read the repository's member with `settingsOf(rq.Repo.Config)`.
3. Map the route to canonical paths with `CanonicalPath`, never by string surgery on `rq.Path`.
4. Answer errors with `errs` codes; `WriteError` renders them. Add a `ContentCase` with the real status to [conformance_test.go](../../internal/formats/nuget/conformance_test.go).
5. Drop the check from `Skip` in the fixture when its subject exists (ingestion: checks 6 and 9; the remote and virtual adapters: 4 and 5). Checks 8 (clients, templates, guide) and 11 (view) run; the fixture's `View.Seed` stores versions through the `PackageWriter` and the twin's `InsertVersion`, which the ingestion replaces by a push.

### Data port and tables

The port is `nuget.Store`; the implementation is [internal/formatdata/nuget](../../internal/formatdata/nuget/store.go) (the statements are in
[nuget_local.sql](../../internal/meta/postgres/queries/nuget_local.sql)); its `Search` is the search read of
[search.go](../../internal/formatdata/nuget/search.go) (R-NUGET-010). The package also registers the four tables of migration 00017 with the
backup ([tables.go](../../internal/formatdata/nuget/tables.go)); [cmd/quader/registry.go](../../cmd/quader/registry.go) links it for `quader migrate`. The reads the document and
search packages need are typed in [rows/read.go](../../internal/formats/nuget/rows/read.go). The reads of the package screens are typed in [rows/view.go](../../internal/formats/nuget/rows/view.go).

### Settings and configuration

The member `nuget` of a repository document holds `deleteMode` (`unlist` default, `delete`; local), `forwardSearch` (`true` default; remote), `symbolServerUrl` (remote, no default: the nuget.org preset stores nuget.org's symbol server, Q-NUGET-178) and `vulnerabilityInfo` (`local` and `off` on every class, `upstream` on remote and virtual; the default follows the installation and the class, `vulnInfoModeOf`, R-VULN-018, Q-VULN-44, R-NUGET-023). The system file has `nuget.archive`, `nuget.registration` and `nuget.search`
([configuration.md](configuration.md#m2-keys)). The metadata period of Q-NUGET-2 is the generic `cache.metadataTtlSeconds` of a remote repository with the format's default of 300 s.

### The package view, the setup snippets and the guide

**The view** (WP3.1h) is `Format.View()`. It reads through `viewPort`, an interface of its own that the bound data port also implements, as npm's does: `ViewSummaries`, `ViewDetails`, `ViewFind`
and `ViewStored`, written in [formatdata/nuget/view.go](../../internal/formatdata/nuget/view.go) over [nuget_view.sql](../../internal/meta/postgres/queries/nuget_view.sql). The README is not a column:
`ViewDetails` opens the version's `.nupkg` through `Options.Blobs` (a `BlobReader`, ranged reads over the blob; [wire_nuget_blobs.go](../../internal/app/wire_nuget_blobs.go) binds it to the blob store) and
reads the file the `.nuspec` names with the `nupkg` leaf. A missing file, one over 1 MiB and one that is not UTF-8 are no README; a failing object store is an error, so that it is not cached as an absent README.
The members of `metadata`, the ordering of `Stored` and the empty `Withheld` are decided in Q-NUGET-48.

**The setup snippets** are `SetupTemplates()`: configure, install and, for every client but Visual Studio, publish; Visual Studio has the `nuget.config` and the `PackageReference`. A credential part sits inside
`{{if .RequiresAuth}}` and spells the token reference of the language of its template (Q-NUGET-49). PowerShell and Chocolatey (`v2Templates`)
name the v2 feed `<registry>v2`; PSResourceGet's reads pass the `$cred` its configure snippet builds, and PowerShellGet's templates render
only inside `{{if not .RequiresAuth}}`, so a repository that asks for a credential has none (Q-NUGET-228). Their guide sections take
`configure-v2.md` and `install-v2.md` in place of the v3 texts (`byProtocol` of `guide.go`); the other sections branch on the client. To change a command, change the template, the expectation in `setup_test.go`
(`TestR_NUGET_026_TheCommandsAreTheOnesOfTheSpecification`) and the one in [guide_nuget_test.go](../../internal/api/v1/guide_nuget_test.go), which renders it through the API with all three credential modes.

**The install forms** (R-NUGET-037, Q-NUGET-155) are further install templates of a client, in the order the panel's select **Form** offers them, the
first the default; `formats.SetupTemplate.Kind` names the kind a form is for. The view sends the version's `kind` (`kindOf`, in the details and in
`ViewSummaries`, so a list's row knows it), decided in this order:

| Kind | Read from |
|---|---|
| `KindTool` `dotnet-tool`, `KindTemplate` `template`, `KindSDK` `msbuild-sdk` | the declared package type (R-NUGET-037) |
| `KindChocolatey` `chocolatey` | `rows.IsChocolatey`: a Chocolatey address of the `.nuspec` or a Chocolatey script in the file list; `NuGetViewSummaries` of [nuget_view.sql](../../internal/meta/postgres/queries/nuget_view.sql) reads the same members by the same rule (R-NUGET-048) |
| `KindPowerShellScript` `powershell-script`, `KindPowerShellModule` `powershell-module` | the tag `PSScript`, else `PSModule`, in any casing |
| none | a library |

The screen passes it as the client setup's `kind`, and `renderSnippets` keeps the client's install templates of that kind. A form
that places the version itself writes `<version>` in its text and has no `VersionSpec`; `text` is the language of a directive (`#r`, `#:package`,
Cake's). To add a form: a template in `setup.go`, its line in `TestR_NUGET_037_TheInstallFormsOfEveryKind`, its name in `installFormLabel` of
[clients.ts](../../web/src/app/features/setup/clients.ts) and its sentence in `snippetText`, then `go test ./internal/api/v1 -run RenderedSnippetIds
-update-snippet-ids`. A client without a form of a kind is not offered for it (`clientsOfKind`); the two v2 clients are offered only for their own
kinds, and their forms of no kind are Set up client's (Q-NUGET-249).

**What the file list says** (R-NUGET-038, R-NUGET-039, Q-NUGET-158, Q-NUGET-159) is `nupkg.ContentsOf` over the entries `nupkg.Open` checked: the
frameworks of the folders, the build logic MSBuild imports, the analyzers, the PowerShell scripts Visual Studio runs and the scripts Chocolatey runs,
at most 20 names a list. `metadataJSON` stores it as the member `contents` at a push and a remote's fill; the view sends `frameworks`,
`dependencyFrameworks`, `buildFiles`, `analyzers`, `scripts` and `chocolateyScripts`, and Chocolatey's five addresses of the `.nuspec` (R-NUGET-049);
the `.nuspec`'s `owners` are stored for the v2 entry and not sent. A
version stored before the reader has no member and sends none of them; nothing reads it later (Q-NUGET-158).

**The icon and the licence file on the screen** (R-NUGET-038, Q-NUGET-157) are `Format.ViewEmbedded`, the optional `formats.ViewEmbedder` the host's
view bridge asks: it reads the file the `.nuspec` names through the data port's `ViewEmbedded` (the lead item's blob, `EmbeddedFile`, at most 1 MiB).
The management operations `GET /api/v1/packages/{packageId}/versions/{version}/icon` and `…/license`
([package_embedded_api.go](../../internal/api/v1/package_embedded_api.go)) decide what is served: a PNG or a JPEG by its bytes, UTF-8 text, with
`nosniff`, a sandboxing CSP and `private, no-cache`.

**Upload package** (R-NUGET-006, Q-NUGET-162, Q-UI-1364) is `Format.ScreenPublish` (`v3/package`, `v3/symbolpackage`), which the
management API's `createUploadToken` ([upload_tokens_api.go](../../internal/api/v1/upload_tokens_api.go)) answers with the session's token;
`pushed` of [handlers_publish.go](../../internal/formats/nuget/handlers_publish.go) names the version in `Quader-Package` and
`Quader-Version`. The browser side is `NuGetApi` ([nuget-api.ts](../../web/src/app/api/nuget-api.ts)), `ScreenPublish` and
`sendForHeaders` of [upload-transfer.ts](../../web/src/app/api/upload-transfer.ts), and
[nuget-upload-dialog.ts](../../web/src/app/features/repositories/content/nuget-upload-dialog.ts).

**The guide** is `guideSections()`, one Markdown file per section in [guide/](../../internal/formats/nuget/guide) (the same template language as npm's, over `formats.GuideData`). `Guide()` returns the sections of the classes the
descriptor lists, so the remote and virtual text is tested (`guide_test.go` renders all three classes) and reachable the day the class registers. The troubleshooting table is checked row by row against the problem
catalog and the status each code answers with; a code of the push that the ingestion has not registered yet is accepted with its specified status (`pendingCodes` in `guide_test.go`: delete an entry
when the code exists). To add a section: a file in `guide/`, a line in `guideSections()`, and, if it is a required topic, the kit refuses a class or client without it.

### Tests

`go test ./internal/formats/nuget/` runs the conformance kit (all thirteen checks run and none is skipped; check 13 holds every handler's target to the canonical path of what it serves or writes, Q-NUGET-113; `TestR_ARCH_010_NoCheckIsSkipped`; check 6 runs the crafted
packages through the remote adapter's fill hook as well, and crafted service indexes (`discoveryFixture`) through `ParseDiscovery`, the embedded files are content cases seeded with a real package (`seedEmbedded`), the symbol server a content case seeded with an extracted PDB and its key (`seedSymbols`), and no route
is a `NoContent` entry, Q-ARCH-281), the route and matching tables, the classification, the error shape and the service index. [test/integration/nuget](../../test/integration/nuget) holds only what needs the stack (PostgreSQL, the blob store, an
upstream): the push, the fill, search and the merge of stored rows; [view_store_test.go](../../test/integration/nuget/view_store_test.go) runs the view reads against PostgreSQL.

### The embedded files

R-NUGET-024, Q-NUGET-135 to Q-NUGET-137. `GET` and `HEAD` of `v3/flatcontainer/{id}/{version}/icon`, `…/license` and `…/readme` are served by
`handleEmbedded` ([handlers_embedded.go](../../internal/formats/nuget/handlers_embedded.go)). Nothing is extracted at a push or a fill: the file is read out
of the stored `.nupkg` when a client asks for it. The push, the fill and the reindex only check the icon and the licence file against the limits and
keep the verdict in the metadata (`embeddedWithinLimits`, Q-NUGET-194), so the documents and the version's page offer only a file the route would serve.

| Step | Where |
|---|---|
| The read decided on the file's canonical path `{id}/{version}/.embedded/{file}` (`EmbeddedPath`), the endpoint's exposure (`hiddenVersion`) | `handleEmbedded`, `embeddedIn` |
| What the `.nuspec` names, from `nuget_version.metadata` in one statement; a file it does not name is the 404 before any object read | `EmbeddedReader.EmbeddedNames`, [embedded.go](../../internal/formatdata/nuget/embedded.go) over [nuget_embedded.sql](../../internal/meta/postgres/queries/nuget_embedded.sql) |
| The `.nupkg` item, the serve-time check (a tombstone) and the checks of its download (`ItemStore.Check`: malware, vulnerability block, signature gate) | `embeddedIn` |
| `If-None-Match` against the `ETag` `"<sha256 of the .nupkg>.<file>"`: a `304` without an object read | `embeddedIn` |
| The bytes, with ranged reads through `nupkg.Open` (at most 1 MiB), then the media type: PNG or JPEG by content for the icon, UTF-8 for the others | `EmbeddedReader.EmbeddedFile` (the view's `readme` reads through it too), `embeddedMediaType` |
| A virtual repository: the members of the `.nupkg`'s plan in resolution order; a miss or a failure goes on, a check's refusal ends the walk | `virtualEmbedded` |
| The verdict: the icon and the licence file read once at the reading of the package (a push, a fill, the reindex) with the route's bounds and media types | `withinLimits` of [publish.go](../../internal/formats/nuget/publish.go), `embeddedMediaType` |
| The links: `iconUrl` and `licenseUrl` of the registration and the search for a file the verdict says is within its limits (`rows.LinkedOf`, `rows.EmbeddedURL`), the service index's `ReadmeUriTemplate/6.13.0` in every class | [registration.go](../../internal/formats/nuget/registration/registration.go) `entry`, [search/document.go](../../internal/formats/nuget/search/document.go) `Render`, [index.go](../../internal/formats/nuget/index.go) |
| The version's page: `hasIcon` and `licenseFile` by the same verdict, `licenseFileNotServed` for a licence file outside it, none of them without a verdict (Q-NUGET-195) | [view.go](../../internal/formats/nuget/view.go) `offeredFiles` |
| The licence's address: `licenseUrl` never NuGet's deprecation notice and never beside a licence file (Q-NUGET-196), one rule for the version's page and the tab Upstream's facts (Q-NUGET-197); the documents link a licence file they do not serve at the version's page, built by `LinkBuilder.Page` on the web interface's origin (Q-NUGET-199) | [rows/license.go](../../internal/formats/nuget/rows/license.go) `LicenseLink`, `LicenseURL`; [index.go](../../internal/formats/nuget/index.go) `versionPages`; [catalogue_about.go](../../internal/formats/nuget/catalogue_about.go) `newestLeaf.about` |

A remote of a v2 upstream answers a cached version's `.nuspec` the same way, out of the `.nupkg` (`v2Nuspec`, `StoredNuspec`, Q-NUGET-256).
The twin (`nugettest`) answers `EmbeddedNames` from the metadata it recorded and `EmbeddedFile` and `StoredNuspec` from the packages a test put with `PutPackage`;
`PackageReads` counts the reads, so a test shows that a 404 or a `304` read nothing. The routes are `Metadata` routes: an embedded file is no download
of the package (no admission of the download limits, no download count). A remote answers from its cache only and starts no fetch.

## Leaf packages

They import only [internal/errs](../../internal/errs), the standard library and each other. They are leaves in the layer table
([layers.go](../../internal/archtest/layers.go)), so the format, its data port and its jobs share one parser.

| Package | Responsibility |
|---|---|
| [internal/formats/nuget/id](../../internal/formats/nuget/id) | `ValidateLocal` (ASCII IDs of a local repository), `ValidateUpstream` (the .NET `\w` rule for cached IDs, by Unicode category), `Lower`, `SameID`, `Tokens` (the words of an ID as published that `search_doc` is built from, R-NUGET-010); code `nuget_invalid_id` |
| [internal/formats/nuget/version](../../internal/formats/nuget/version) | `Parse`, the normalized, full-normalized and URL forms, `Compare` and `SortKey`, `ParseRange` and `Satisfies`; `PackageIsSemver2`, the SemVer 2.0.0 classification of a package from its version and its dependency ranges (R-NUGET-004); codes `nuget_invalid_version` and `nuget_invalid_version_range` (R-NUGET-003, Q-NUGET-20 to Q-NUGET-22) |
| [internal/formats/nuget/nupkg](../../internal/formats/nuget/nupkg) | `Open` and `Inspect` over an `io.ReaderAt`: the central directory scanned by hand (ZIP64 included; it ends where its end record begins, and no end-record signature may follow that record), every local header name compared, the name rules, the one `.nuspec` at the root; `directory.readBy` holds `archive/zip` to the scan, entry by entry, data offsets included; only the central directory, the local headers and the `.nuspec` are read (R-NUGET-005, Q-NUGET-23, Q-NUGET-24, Q-NUGET-89, Q-ARCH-1573); [charge.go](../../internal/formats/nuget/nupkg/charge.go) charges the entries before they are built (Q-NUGET-52770) |
| [internal/formats/nuget/nuspec](../../internal/formats/nuget/nuspec) | `Parse` of the `.nuspec`: UTF-8 and UTF-16 with BOM, no DOCTYPE, no entity expansion, namespace and repeated-element rules (Q-NUGET-25); Chocolatey's five addresses kept only as absolute `http` or `https` URLs of at most 4 KiB (`webAddress`, R-NUGET-049) |
| [internal/formats/nuget/rows](../../internal/formats/nuget/rows) | the plain values of the data port, a leaf by the rule "`formats/<id>/rows`" |
| [internal/formats/nuget/odata](../../internal/formats/nuget/odata) | NuGet v2 ([below](#nuget-v2-the-feed-and-its-odata-leaf)): `ParseQuery` and `ParseFilter` of the forms the clients send, `Query.Encode` and `NextLink`, `ParseKey`; the writer `ServiceDocument`, `MetadataDocument`, `Feed`, `EntryDocument`, `EntryOf`, `LatestOf`; code `nuget_v2_query_unsupported`; [read.go](../../internal/formats/nuget/odata/read.go): `ReadService` and `ReadFeed`, the bounded reader of an upstream's service document and feed page (strict XML, no DTD, `MaxReadDepth`, `MaxEntryProperties`; R-NUGET-045); the standard library alone |

Every refusal of `nupkg` and `nuspec` is a 400 `*errs.Error` with code `nuget_invalid_package`; the rule that fired is the error's cause,
so `errors.Is` works with the `Err*` values and `nupkg.IsRefusal(err)` identifies them. A cancelled context returns its own error. The
four codes are registered in [codes.go](../../internal/errs/codes.go) and the leaves alias them.

A call site that ingests a package calls `nupkg.Inspect` on the spool with `Limits` from the `nuget.archive` settings, then runs step 4 of
R-NUGET-005 on `Result.Metadata` (a symbol package is refused on the package path with `Metadata.IsSymbols()`), stores `Result.Nuspec` as
the generated `.nuspec` item and maps `nupkg.IsRefusal` to the 400 answer.

## The golden vectors

`version/testdata/vectors.json` holds 2977 versions, 299 ranges and 133 IDs, produced by the reference implementation, NuGet.Versioning, in
the pinned .NET SDK image. The pins are `NUGETVECTORS_SDK_IMAGE` and `NUGET_VERSIONING_VERSION` in [tools/versions.env](../../tools/versions.env).

```bash
make nuget-vectors          # regenerate the file (needs Docker; DOTNET=local uses a local dotnet)
make nuget-vectors-check    # fail when the committed file differs from a regeneration (CI job nuget-vectors)
```

The generator is [tools/nugetvectors](../../tools/nugetvectors). The tests `TestR_NUGET_003_Golden*` compare every accept and reject, every
normalized form, every pairwise order (both `Compare` and `SortKey`) and every range with the file. The documented deviations are the signed
pre-release identifiers (Q-NUGET-22) and the 255-byte bound (Q-NUGET-21). Unicode tables of .NET and Go can drift apart; only the vector cases
catch that, so extend the vectors when a rule depends on a category.

## Fuzzing

```bash
make fuzz-nuget NUGET_FUZZTIME=1m   # nupkg Inspect, nuspec Parse, the v2 query, an upstream's v2 feed, version Normalize/Compare/Range, id, the signature's CMS and BER: one minute each
```

`NUGET_FUZZ_TARGETS` holds the `package:Target` pairs, the package below `internal/`. Besides the format's own (`formats/nuget/…`) it names
the reader of a NuGet signature: `signatures/scheme/nugetcms:FuzzSignatureP7s` (a `.signature.p7s` with its countersignatures
and timestamps, seeded with the real tools' signatures) and `signatures/scheme/rawkey/pki:FuzzDefinite` (the BER bounds and the
conversion to definite lengths; [signatures.md](signatures.md#defects-found)). A failing input stays in the package's `testdata/fuzz`; the
one under `version/` and the one under `pki/` are kept regression inputs. The closing dispatch of Test and Release runs each of the ten
targets as its own leg for 30 minutes (job `fuzz-nuget`, [releasing.md](releasing.md#ci)); the nightly runs
them in the rotation of every format's targets ([formats.md](formats.md#fuzzing)), and the unit run runs their seeds as tests.

## NuGet v2: the feed and its OData leaf

The v2 feed of R-NUGET-040 lives at `<v2feed>` = `<repository>/v2`, beside v3, for the same packages. The download, the push and the
delete are the v3 handlers on v2 routes; the service document, `$metadata` and the queries are
[handlers_v2.go](../../internal/formats/nuget/handlers_v2.go). A query is parsed by the leaf below and answered by the class of the
repository (`v2AnswererOf`): a local repository by [v2_store.go](../../internal/formats/nuget/v2_store.go), a remote by
[handlers_v2_remote.go](../../internal/formats/nuget/handlers_v2_remote.go), a virtual by
[handlers_v2_virtual.go](../../internal/formats/nuget/handlers_v2_virtual.go); the search of both is
[search_v2.go](../../internal/formats/nuget/search_v2.go).

```mermaid
flowchart LR
  Q["GET v2/FindPackagesById()?id='X'&$filter=…"] --> P["odata.ParseQuery<br/>(400 nuget_v2_query_unsupported)"]
  P --> I["IDs: the key, id, Filter.ID,<br/>R-NUGET-010's search, or every ID"]
  I --> V["Store.V2Versions<br/>(500 IDs a read)"]
  V --> D["per version: read scope, patterns, view;<br/>LatestOf; the function; Filter.Match"]
  D --> O["order, $skip/$top"]
  O --> E["Store.V2Entries of the page<br/>EntryOf + hash, size, counts"]
  E --> W["Feed.Bytes / EntryDocument<br/>m:count, next link"]
```

The store reads two things (`NuGetV2VersionsOf`, `NuGetV2VersionsAfter` and `NuGetV2Entries` of
[nuget_v2.sql](../../internal/meta/postgres/queries/nuget_v2.sql), [formatdata/nuget/v2.go](../../internal/formatdata/nuget/v2.go)):
the versions of named IDs, or of the next 500 IDs in ID order, with the texts a `$filter` compares and each version's download count;
and, for the page alone, each version's row with its metadata and the SHA-512 and size of its `.nupkg`. Everything else is Go: who may
read a version is the read scope the v3 search asks (`ReadScope`, with the repository's patterns and the endpoint's view), so an ID the
caller reads nothing of answers as an unknown ID; one budget of 200,000 packages and versions per request (`maxSearchScan`) turns a
larger walk into a 400.

**A remote and a virtual repository.** A query that names an ID (`v2NamedID`: the key, `id`, or a `$filter` that fixes one) is answered
from candidates, one per version, by `answerCandidates`, which runs them through the same selection, `$filter`, order and page as a
local's rows: a remote's are the upstream's versions (`upstreamVersions`: a v2 upstream's feed, a v3 upstream's registration, both
through the remote engine, so a read fills; `v2RemoteVersion` for one version of a v2 upstream, with the upstream's latest flags, or through `v2ListedVersions` with the list's where the ID is narrowed) with what the remote stores of a cached version (`storedV2`, `withStored`); a virtual's are
the entries of the merged registration of R-NUGET-017 (`Resolver.Metadata`, variant `registration`). Any other query is a search:
`v2SearchOf` passes it to a v2 upstream's `Search()` (`v2SearchRequest` writes the query anew below the upstream's root; `askV2Upstream`
asks again from where the upstream's entries ended, at most `maxV2SearchAsks`, and hides its paging behind the answer's `paged` and
`next`), or answers from the remote's rows (`v2FromRows`). A virtual asks every member for `$skip` + `$top` entries and merges them in
`mergeV2`.

```mermaid
flowchart LR
  A[v2AnswererOf] -->|local| L[v2FromRows]
  A -->|remote| R{v2NamedID}
  A -->|virtual| V{v2NamedID}
  R -->|ID| RV[v2RemoteVersions] --> C[answerCandidates]
  V -->|ID| VV[v2VirtualVersions] --> C
  R -->|search| S[v2SearchOf]
  V -->|search| VS[v2VirtualSearch] --> S
  VS --> L
  S -->|v2 upstream| U[askV2Upstream] --> K[v2Keeper.keep]
  S -->|otherwise| L
```

**Tests:** `go test ./internal/formats/nuget/ -run 'V2|NUGET_04'` (the routes, the answers over the twin, the read scope, the next link
of 101 versions; a remote's over the kit's in-memory upstream in [remote_v2_feed_test.go](../../internal/formats/nuget/remote_v2_feed_test.go),
a virtual's over `mergeResolver` in [virtual_v2_test.go](../../internal/formats/nuget/virtual_v2_test.go)); the kit's content and change
cases (`TestR_ARCH_010_Conformance`, check 35 reads `FindPackagesById` on an endpoint whose rule hides a version);
`make integration-run ARGS="./test/integration/nuget/ -run 'NUGET_04|NUGET_050'"` reads a local repository, a remote of the stub's v2 and
v3 faces and a virtual over both through the stack ([v2_local_test.go](../../test/integration/nuget/v2_local_test.go),
[v2_remote_test.go](../../test/integration/nuget/v2_remote_test.go), [v2_virtual_test.go](../../test/integration/nuget/v2_virtual_test.go)).

The leaf [internal/formats/nuget/odata](../../internal/formats/nuget/odata) reads and writes the protocol:

| File | Responsibility |
|---|---|
| [query.go](../../internal/formats/nuget/odata/query.go) | `ParseQuery`: the parameters each resource reads (`params`), `$skip`, `$top` up to 6,000, `$inlinecount`, `$orderby`, the quoted `id`, `searchTerm` (`Words`, `Tags` of `tag:`), `includePrerelease`, `semVerLevel`; `Encode`, `NextLink`, `ParseKey`, `Order.Compare` |
| [filter.go](../../internal/formats/nuget/odata/filter.go) | `ParseFilter`: the lexer and the parser of the `$filter` forms (4 KiB, 32 parentheses); `Filter.Match` on a `Row`, `Filter.String`, `Filter.ID`; text without case (`fold`) |
| [metadata.go](../../internal/formats/nuget/odata/metadata.go) | `properties`, the one table of R-NUGET-041's properties that writes `$metadata` and every entry; `MetadataDocument`, `ServiceDocument` |
| [write.go](../../internal/formats/nuget/odata/write.go) | `Entry`, `EntryOf` (a stored version's row), `Dependencies`, `LatestOf`, `Feed.Bytes`, `EntryDocument`: no white space between elements, the prefixes `d:` and `m:` |

**Adding a form a client sends.** Add the request as a vector of `vectors` in
[query_test.go](../../internal/formats/nuget/odata/query_test.go) with the rows it must keep, then the parser's branch; the vector seeds
`FuzzQuery` as well. **Tests:** `go test ./internal/formats/nuget/odata/` (golden documents in `testdata/`, `-update` rewrites them).

## The counting test upstream

[test/nugetstub](../../test/nugetstub) is the NuGet counterpart of the npm stub: a generated corpus, both service hosts on one listener,
registration hives, flat container, search, weak ETags, per-host counters and fault modes. The section "The counting NuGet test upstream" in
[e2e.md](e2e.md) describes it; `make nuget-stub-image` builds its image. `deploy/dev/e2e.sh` deploys it when `QUADER_E2E_NUGETSTUB=1` (marker `M3 nuget-stub`; the sets
`nuget`, `nuget-closing` and `nuget-ha` set it) and exports `QUADER_E2E_NUGETSTUB_HOST` and `QUADER_E2E_NUGETSTUB_CONTENT_HOST`; the dev CA is
already in `proxy.outbound.tls.ca_files` of the dev profile, and a remote repository under test names the content host in its
`extraHosts` ([e2e.md](e2e.md#in-the-cluster-1)). The clients that talk to Quader are the image of [test/e2e/nugetclients](../../test/e2e/nugetclients)
(`make nuget-clients-image`, `make nuget-clients-smoke`; [e2e.md](e2e.md#the-nuget-clients)).
The tests that drive them against the local, remote and virtual repositories and the customer endpoint (`make e2e SET=nuget`, `SET=nuget-closing`) are described in [e2e.md](e2e.md#the-nuget-tests).

## What the contract gives the format

| Need | Where |
|---|---|
| Inspect a fetched `.nupkg` before it is stored; a service index as discovery document | `formats.FillInspector`, `formats.Discoverer`, [proxy.md](proxy.md#what-a-format-adds-to-the-engine) (Q-ARCH-267, Q-ARCH-268) |
| Forward a search and cache the answer | `RemoteFetcher.Query`, `RemoteAdapter.UpstreamQuery` (Q-ARCH-270) |
| Fan out a search over the members, withhold terms, filter the rows | `Resolver.Plan`, `KeepsAway`, `ReadScope` (Q-ARCH-271) |
| Links in a refusal (the service-index URL of a 404) | `formats.RefusalFrom(r)` (Q-ARCH-263) |
| Spool a multipart part with its own length | `IngestOptions.Length` (Q-ARCH-264) |
| A snippet per shell, `dotnet add package <id> --version <v>` | `SetupTemplate.VersionSpec`, the `powershell` and `cmd` languages (Q-API-187 to Q-API-189) |
| `X-NuGet-ApiKey` accepted as a credential | `APIKey: true` on the push, delete, relist and symbol-push routes; the authentication stage reads the header only there, through the dispatcher's match, and never takes the session cookie there (Q-ARCH-266, Q-AUTH-186, Q-AUTH-187; [identity.md](identity.md#request-path)) |
| `checksumPolicy: require` refused | `catalog.Facts.ChecksumRequireUnsupported` (Q-ARCH-269); npm has the counterpart `ChecksumAlwaysVerified`, which refuses `ignore` and `pass-through` (Q-NPM-79) |

## The write side

Push, unlist, relist and delete, the tombstones and the serve check (WP3.1d, WP3.1e; R-NUGET-005 to R-NUGET-007, R-NUGET-032, Q-NUGET-36 to Q-NUGET-40).
The order of the checks and what each refusal answers is on [the security page](../security/nuget-publish.md).

| File | Responsibility |
|---|---|
| [publish.go](../../internal/formats/nuget/publish.go) | `readIncoming`: steps 1 to 4 of R-NUGET-005 over a spooled package (`nupkg.Inspect` with the `nuget.archive` limits, the local ID rule, the version, the dependencies with their frameworks (`checkFramework`, which the copier applies too), the refusal of a symbol package); `incoming` is the payload to the commit; `isSemver2` (`version.PackageIsSemver2`: the version or a bound of a dependency range is SemVer 2.0.0-specific, R-NUGET-004; the push and a remote's fill share it, and the recomputation of the rows stored before applies the same function); the metadata JSON (typed by [rows/metadata.go](../../internal/formats/nuget/rows/metadata.go)) and the lowercased package types |
| [handlers_publish.go](../../internal/formats/nuget/handlers_publish.go) | `handlePush`: the multipart reader (first part is the package, 64 KiB of preamble at most, a bare body is the package), the spool with its own length, the permission on the declared ID, the number (`numberTaken`: replay 201, 409), the shadowing check, the commit with the generated `.nuspec` as a companion, `commitError` |
| [hooks.go](../../internal/formats/nuget/hooks.go) | `OnCommit`: the package row lock first, then the versions and the tombstone, the claim, the version row, the revision, the NuGet row and the published event; the companion's hook links the `.nuspec`; a commit that is not a push is refused (501); `number`, `tombstoneVerdict`, `versionExists` and `versionDeleted` are shared with the copy |
| [hooks_remove.go](../../internal/formats/nuget/hooks_remove.go) | `OnItemsRemoved`: the removal of a `.nupkg` is the removal of the version (tombstone, version row, revision, `package.deleted`); a generated file alone is refused with 409. `OnItemsRestored`: the tombstone goes with a restored package (P1) |
| [copy.go](../../internal/formats/nuget/copy.go) | `OnItemsCopied` (R-STOR-019, R-NUGET-005): a copied version decided as a push of the same package into the target (`tombstoneVerdict`, `versionExists`, the claim for the copy's caller); `storeCopied` writes the version from the source's row with its listing and metadata (`Store.CopyVersion`, Q-NUGET-188), `copyOntoStored` links what a stored version lacked (Q-NUGET-189); the symbol rows travel with their indexing state (`Store.CopySymbols`, Q-NUGET-187); a copy that takes no `.nuspec` (a remote's) sets `CopyInput.ExtractNuspec` (`holdsNuspec`, Q-NUGET-193). The statements are [nuget_copy.sql](../../internal/meta/postgres/queries/nuget_copy.sql), the data port's side [formatdata/nuget/copy.go](../../internal/formatdata/nuget/copy.go) |
| [handlers_delete.go](../../internal/formats/nuget/handlers_delete.go) | `handleDelete` (unlist, or the removal through the package writer in `delete` mode, decided on the `.nupkg`, the `.nuspec` and the `.snupkg`, Q-NUGET-121, the other files of the version's folder by the host as it removes them, Q-AUTHZ-257), `handleRelist`; an unlist and a relist ask `formats.AuthorizeMark`; repeatable; 404 for a number never held, 204 for a tombstoned one |
| [servecheck.go](../../internal/formats/nuget/servecheck.go) | `ServeCheck`: a stored version is served, listed or not; a tombstoned one and a file without a NuGet row are 404. It decides on the rows the item lookup of the download read (`ServeFactsKey`, `ItemRef.Facts`, [download-statements.md](download-statements.md)) and asks `Store.ServeState` only when they were not read |
| [metrics.go](../../internal/formats/nuget/metrics.go) | `quader_nuget_push_replayed_total{repo}` |
| [rows/write.go](../../internal/formats/nuget/rows/write.go) | the values of a removal, a listing change, a lookup and the serve state |
| [internal/formatdata/nuget](../../internal/formatdata/nuget) | `store.go` (every write and the audit events in the change's transaction, the journal entries), `read.go` (`Versions`, `FlatIndex` with the package's revision in the statement of the versions, `Registration`), `search.go` (the search read, replaced by the search package) |
| [nugettest](../../internal/formats/nuget/nugettest/store.go) | the twin with real state: the rows of versions, tombstones and listing, the blob digests a removal reads, a rollback that leaves no trace, the logs `Published`, `Tombstones`, `Listings` and `Journal`; `Revisions` binds the revision and the display name to the host of a test |

How a push goes, in the order of the code:

1. `packagePart` hands the package to the spool; `readIncoming` reads it. A refusal is a 400 with the code of the rule.
2. `Authorize` and `CheckOwnership` decide on the declared ID; `numberTaken` reads `VersionFacts` and `Tombstone` outside a transaction. The identical bytes of a stored version are
   answered 201 here and nothing is written; other bytes and a tombstone are 409.
3. `shadowCheck` asks the resolver for the first version of an ID.
4. `Ingest().Commit` stores the package (lead) and the `.nuspec` (companion, an ordinary item, Q-NUGET-185) in one transaction; `OnCommit` of the lead decides the number again under the package
   row lock and writes the rows and the events.

A hook never takes a second connection: `Store.Tombstone` takes the hook's transaction (Q-NUGET-40). The delete route removes the files through the package writer and the hook of the item store
does the rest, for the protocol, raw and management deletes alike; `formats.RemovedItem.SHA256` carries the digest the hook needs because the item row is gone when it runs (Q-NUGET-39).

The locks of a push and a hard delete: the push holds the ID's folder `FOR SHARE` from its link step and takes the package row in `OnCommit`; the delete takes the
package row first and removes the version's files through `RemoveIn`. The item store never waits inside a removing transaction for a folder it emptied: a folder
another transaction holds is removed after the commit ([sweep.go](../../internal/items/sweep.go), Q-NUGET-88), so the two cannot wait for each other in a circle.
`TestR_NUGET_007_APushAndAHardDeleteOfAnotherVersionNeverDeadlock` arranges the circle with a held row and reads `pg_stat_database.deadlocks` at the end. Its
replicas wait up to 30 s for a statement (`request_statement_timeout` and `lock_timeout`): the race of six pushes and six deletes queues twelve transactions
on the one package row, which took 1.75 to 5.2 s alone on 2026-11-26, and a loaded host pushed the last pushes past the 5 s default into `503 database_timeout`.

The authentication stage reads `Authorization` on a push, and `X-NuGet-ApiKey` on the routes that declare the API key (R-NUGET-012). The integration tests send a Bearer token.

The replay of a restore moves a deleted package into the trash can and back through the same hooks, by the platform's journal, with
`ItemsEvent.Replay` set, and decides the numbers of versions it does not hold in
[journal_replay.go](../../internal/formatdata/nuget/journal_replay.go) (R-NUGET-033, Q-NUGET-259). Unlists, relists and deprecations it repeats in
[journal_marks.go](../../internal/formatdata/nuget/journal_marks.go) (Q-NUGET-20170). `post_restore_test.go` compares what a
client sees at the source and after `quader admin post-restore`, forged entries included.

Tests: `go test ./internal/formats/nuget/ ./internal/formats/nuget/nugettest/ ./internal/formatdata/nuget/` (push, unlist, delete, hooks and the kit's checks 6 and 9 with the twin),
and [test/integration/nuget](../../test/integration/nuget) `push_test.go` against PostgreSQL and the object store (the rows, the events, the outbox, the replica counter, two replicas,
concurrent pushes, a push racing a delete), and `lockorder_test.go` (a push and a hard delete of another version, arranged and raced, without a deadlock).

## Symbol packages

The symbol push `PUT v3/symbolpackage` (WP3.3; R-NUGET-020, Q-NUGET-11, Q-NUGET-60, Q-NUGET-61), the indexing job and the symbol server
`GET v3/symbols/{key...}` (R-NUGET-021, R-NUGET-022, Q-NUGET-176 to Q-NUGET-179), the reindex, the task `describe`'s entry and the lag
gauge (R-NUGET-025, R-NUGET-028, Q-NUGET-181).

| File | Responsibility |
|---|---|
| [handlers_symbols.go](../../internal/formats/nuget/handlers_symbols.go) | `readSymbols` (the archive and `.nuspec` rules, the `SymbolsPackage` type, then `symbols.Validate`), `handleSymbolPush` (the spool, the permission on the declared ID, the lookup of the version, the replay or the 409, the commit), `commitSymbols` (the `OnCommit` of the `.snupkg`: package row lock, the live version, the claim, the link to the version, the symbol row) |
| [symbols](../../internal/formats/nuget/symbols/symbols.go) | A leaf: the allowed entry extensions, the `.pdb` signatures (`Sniff`: `BSJB`, `Microsoft C/C++ MSF 7.00`), `Validate` over an opened archive; [pdb.go](../../internal/formats/nuget/symbols/pdb.go) `Identify`: the key's index of a Portable PDB (the `#Pdb` stream's PDB ID, `ffffffff`) and its checksum (SHA-256 with the PDB ID zeroed), of a Windows PDB (the MSF directory, the info stream's GUID, the DBI stream's age, `ffffffff` refused), every offset checked against the file; [pe.go](../../internal/formats/nuget/symbols/pe.go) `AssemblyIndexes`: the PDBs an assembly names (the CodeView entries of a PE file's debug directory), in the form of the key's index, read by hand because `debug/pe` is not written for hostile input; `FilePath`, the path of an extracted PDB. Its testdata is a symbol package and its assembly a .NET 10 SDK built (12 KB) |
| [nupkg/head.go](../../internal/formats/nuget/nupkg/head.go) | `Archive.Head`: the first bytes of one entry, held to the compression ratio, not counted against the read budget |
| [internal/formatdata/nuget/symbols.go](../../internal/formatdata/nuget/symbols.go) | The job kind `nuget-symbol-index` (`RegisterIndexJob`, queue `index`, exclusive; the handler built by [wire_nuget_symbols.go](../../internal/app/wire_nuget_symbols.go) on a replica that claims jobs), the enqueue in the transaction of `Store.InsertSymbolPackage`, `Indexer.Run`, and `Store.SymbolFiles`, the server's read; the statements are [nuget_symbols.sql](../../internal/meta/postgres/queries/nuget_symbols.sql) |
| [internal/formatdata/nuget/nuspec_job.go](../../internal/formatdata/nuget/nuspec_job.go) | The job kind `nuget-nuspec-extract` (`RegisterNuspecJob`, queue `index`, exclusive per version; the handler built by [wire_nuget_symbols.go](../../internal/app/wire_nuget_symbols.go)), enqueued by `Store.CopyVersion` for a copy that took no `.nuspec`, five seconds ahead when the store has an extractor bound; `NuspecExtractor.Run` reads the entry from the stored `.nupkg` and commits it through the item store with the payload `rows.ExtractedNuspec`, which `commitExtractedNuspec` of [hooks.go](../../internal/formats/nuget/hooks.go) links to the version (Q-NUGET-193); the statement is `NuGetNuspecTarget` of [nuget_copy.sql](../../internal/meta/postgres/queries/nuget_copy.sql) |
| [internal/formatdata/nuget/nuspec_now.go](../../internal/formatdata/nuget/nuspec_now.go) | The extraction in the copy's request (Q-NUGET-193): `noteNuspec` lists a copied version in the transaction's rewindable slot, `extractNow` runs the job's extraction after the commit for the first four versions within 32 MiB read and five seconds (`extractFirst`, `readBound`); `BindNuspecExtractor` is called by `bindNuGetNuspec` of [wire_nuget_symbols.go](../../internal/app/wire_nuget_symbols.go) on every replica with an object store |
| [internal/formatdata/nuget/symbols_reindex.go](../../internal/formatdata/nuget/symbols_reindex.go) | The reindex: `Store.Reindex` (the `api/v1.Reindexer` the endpoint `POST …/reindex` finds), the job kind `nuget-reindex` (`RegisterReindexJob`, queue `index`, coalesce on `index:<repository id>`), `ReindexHandler` (the re-parse of [reparse.go](../../internal/formatdata/nuget/reparse.go) first, Q-NUGET-182) and `Store.ReindexSymbols`, one step of 100 packages (`NuGetSymbolReindexBatch`); `SymbolIndexPort`, the entry of the task `describe` (`NuGetSymbolPackagesUnreached`); `Store.SymbolIndexLags` and `LagByLabel`, the gauge's rows (`NuGetSymbolIndexLag`), rendered by `nugetSymbolLagSource` of [wire_nuget_symbols.go](../../internal/app/wire_nuget_symbols.go) |

How a symbol push goes, in the order of the code:

1. `packagePart` and the spool as for a package; `readSymbols` refuses (400 `nuget_invalid_package`) a package without the type, an entry outside `.pdb .nuspec .xml .psmdcp .rels .p7s`, and a `.pdb` that is neither format.
2. `Authorize` and `CheckOwnership` on the declared ID, then `VersionFacts`: no live version is 404, whatever the reason (never pushed, deleted, tombstoned).
3. `symbolsStored` compares the SHA-256 of the item at the `.snupkg` path with the body: equal is 201 without a write, different is 409 `nuget_symbol_package_exists`. The row and the item are one fact (the row cascades from the item), so the item alone decides.
4. `Ingest().Commit` stores the item; `commitSymbols` links it to the version, so the hard delete of the version removes it, and `InsertSymbolPackage` writes the row and enqueues the job in the same transaction. Linking raises the package revision (the generic rule).

A version can have several symbol packages, one live and older ones in the trash can (Q-NUGET-262). Everything of one hangs on its item:

```
package_versions ──< nuget_symbol_package (item_id = the .snupkg) ──< nuget_symbol_file (package_item_id, item_id = a PDB)
```

| Act | Where | What |
|---|---|---|
| removed, to the trash can or for good | `OnItemsRemoved` | cascades `SymbolFolder`, the PDBs, into the same removal; also in a backup's replay, whose journal names no generated file |
| restored | `OnItemsRestored`, `Store.RestoreSymbolPackage` | refuses without a live `.nupkg` (`nuget_package_missing`); queues the job of one that was never indexed |
| purged | the foreign keys | its rows go with its items |

A statement that asks for the version's symbol package joins the live item (`trashed_at IS NULL`).

The twin (`nugettest.Store`) logs the rows in `SymbolJobs`, and answers `SymbolFiles` from `AddSymbolFile`, the file added first in front.
A test whose symbol package has to be indexed builds its package's assembly with `nugettest.Assembly`
([assembly.go](../../internal/formats/nuget/nugettest/assembly.go)), which names the PDBs it is given.

How an indexing run goes (`Indexer.Run`): it reads the symbol package's row (gone, or indexed already, ends it); opens the stored
`.snupkg` and the version's `.nupkg` with ranged reads (`openStored` of
[symbols_archive.go](../../internal/formatdata/nuget/symbols_archive.go): 256 KiB at least per read, and a read the object store failed is
never taken for a damaged archive); for each `.pdb` entry reads the assembly at its path (`assemblies` of
[symbols_assemblies.go](../../internal/formatdata/nuget/symbols_assemblies.go)), spools the `.pdb` from `Archive.Stream`, reads its identity
(`symbols.Identify`), reads further assemblies only if none so far names it, with the `.pdb`'s spool closed, and publishes it as a
generated item at `symbols.FilePath` through the publication port with the spooled body
(`items.GeneratedFile.Spooled`), whose transaction links the item to its version and writes its key (`NuGetLinkSymbolFile`); then a last
publication locks the row and sets `indexed_at` (`NuGetFinishSymbolIndex`). A PDB that does not parse, that no assembly names
(Q-NUGET-34920), or that no spool can take, sets
`index_error` instead, removes what the run published, logs and counts it (`quader_nuget_symbol_index_failures_total`); an object store or
a spool that is full for now fails the attempt. A key is served only once `indexed_at` is set (`NuGetSymbolFiles`). The version's
metadata says the outcome as `symbols` (`NuGetViewDetails`, `rows.SymbolState`), which the page reads for the fact **Symbols**
(Q-NUGET-66230).

What else queues an indexing job (Q-NUGET-181):

- **The reindex** of a local repository (`POST …/reindex`, R-REPO-016, R-NUGET-025): `nuget-reindex` first re-parses the stored
  packages (below), then walks the repository's symbol packages in the order of their items, 100 per transaction (`ReindexSymbols`); a package
  with `index_error` loses it and `indexed_at` and gets `pending_since = now()`, and every package of the step that waits gets its job.
  The checkpoint holds both cursors and the counts, the result is `{"read", "rewritten", "refused", "cleared", "queued"}`. A remote is
  refused with `422 not_applicable` by the endpoint; a virtual repository's job does nothing.

The re-parse (Q-NUGET-182) exists for a fix of the package reader: the rows a push wrote under the old reader are written as the new one
reads them.

| Step | Where | What |
|---|---|---|
| select | `NuGetReparseBatch` ([nuget_reindex.sql](../../internal/meta/postgres/queries/nuget_reindex.sql)) | the next 50 live versions by version id, the row and the `.nupkg` blob |
| read | `nuget.StoredPackages` ([reindex.go](../../internal/formats/nuget/reindex.go)), outside a transaction | `readLocal`, the reading of a push, over ranged reads of the blob within `nuget.archive`; a refusal wraps `rows.ErrRefused`, a failed read of the object store is the step's error (`reparseOne`) |
| compare | `rows.Reparse` ([reparse.go](../../internal/formats/nuget/rows/reparse.go)) | the columns that differ; metadata as JSON values without `deprecation`; another identity is refused |
| write | `Store.Reparse` ([reparse.go](../../internal/formatdata/nuget/reparse.go)), one transaction per step | `NuGetReparseWrite` (keeps the row's deprecation), the dependency and runtime rows, `NuGetReparseBump` and the `metadata_changed` signal (`nugetRaised`) |

The progress counts the packages read (`SaveProgress`, unit `packages`). The screen
([package-reindex.ts](../../web/src/app/features/repositories/package-reindex.ts), one panel with npm's) shows the page's one read of
`GET …/reindex` (`reindexRead` of [reindex-read.ts](../../web/src/app/features/repositories/reindex-read.ts), Q-UI-2408;
`GetRepositoryReindex` of [reindex.go](../../internal/api/v1/reindex.go): the newest job of `Reindexer.ReindexKind` for the repository,
query `NewestJobViewOfTarget`), read again through `live()` every `LIVE_FAST_MS` while the job waits or runs and every `LIVE_SLOW_MS`
while none does and the section is open, so a reindex started elsewhere shows by itself. The first read comes as the page opens, so
`reindexNote` of [repository-detail.ts](../../web/src/app/features/repositories/repository-detail.ts) puts the note in the closed
section's heading (Q-NUGET-184); `<quader-job-progress [snapshot]>` shows the job as read, because `GET /api/v1/system/jobs/{id}` answers
404 to a manager who did not start it (Q-NUGET-183).
- **The task `describe`** ([remotedescribe.go](../../internal/packages/remotedescribe/remotedescribe.go)): `SymbolIndexPort` selects the
  packages without `indexed_at` whose key `nuget-symbol-index:<item id>` has no queued or running job, and queues them at priority
  200. A package that ended with `index_error` has `indexed_at` and is never selected.

The column `pending_since` (migration
[00219_nuget_symbol_pending_since.sql](../../internal/meta/postgres/migrations/00219_nuget_symbol_pending_since.sql)) is since when a
package waits; `quader_nuget_symbol_index_lag_seconds{repo}` is the age of the oldest waiting one per local repository, 0 for none, read
once per `metrics.db_gauge_interval` through the partial index `nuget_symbol_package_pending`. There is no alert of its own: a queued
indexing job that waits is `QuaderJobsStuck`'s.

How a request is answered (`handleSymbols`): the key is validated and lower-cased, `SymbolChecksum` read; a local repository serves the
first pushed file the checksums admit and the caller may read (`localSymbol`, Q-NUGET-267; the statement asks the checksums too, before its
bound of 100); a remote decides `read` of `SymbolCachePath(key, sums)` with `Host.Authorize`, which also refuses a claimed routing name
(Q-NUGET-266), and asks the engine for it, which
`UpstreamRequest` turns into `<symbolServerUrl>/<key>` with the checksums, and its fill hook holds a Portable PDB to them
(`inspectSymbolFill`); a virtual repository walks its local members itself, then hands the cache path to the core's walk for its remote
members. Every answer names `SymbolChecksum` in `Vary`.

Tests: `go test ./internal/formats/nuget/ ./internal/formats/nuget/symbols/ ./internal/formats/nuget/nupkg/` (`TestR_NUGET_020_*`,
`TestR_NUGET_021_*`, `TestR_NUGET_022_*`), [test/integration/nuget/symbols_test.go](../../test/integration/nuget/symbols_test.go) (the rows,
the job on a `worker`, two replicas, the delete),
[symbol_trash_test.go](../../test/integration/nuget/symbol_trash_test.go) (one deleted, pushed again, restored, purged), [symbol_server_test.go](../../test/integration/nuget/symbol_server_test.go) (the
real symbol package indexed and served, one whose PDB no assembly of its package names, a remote of a symbol server that
answers as nuget.org's does, the virtual walk) and
[symbol_reindex_test.go](../../test/integration/nuget/symbol_reindex_test.go) (the gauge's rows, the task's selection, the reindex of a
failed package through the API and a worker); the reindex's steps and the gauge's folding under the label cap are unit tests of
[symbols_reindex_test.go](../../internal/formatdata/nuget/symbols_reindex_test.go), the matching of PDBs and assemblies of
[symbols_assemblies_test.go](../../internal/formatdata/nuget/symbols_assemblies_test.go). A debugger's own tool runs in the end-to-end set
`nuget`: [nuget_symbols_test.go](../../test/e2e/nuget_symbols_test.go) packs a library with its `.snupkg`, pushes both and fetches the
PDB with dotnet-symbol of the clients image, with the token as PAT and without it. What dotnet-symbol sends (one key shape, a PAT as
Basic) and the measurement against nuget.org's live symbol server are in R-NUGET-021 and R-NUGET-022; Visual Studio and WinDbg were
not run (H-2855).

## Rendered documents and package files

The version list of the flat container, the three registration documents (index, page, leaf) in three hives, and the `.nupkg` and `.nuspec` of a version are
served for local repositories (R-NUGET-008, R-NUGET-009). They read through the `Store` port and the Host's package rows, and write nothing.

| File | Responsibility |
|---|---|
| [documents.go](../../internal/formats/nuget/documents.go) | `serveDocument`: the read permission on the ID, the exposure view, the revision lookup, the weak validator and the 304, the rendition cache, gzip, the reply; `serveFiltered`: the same on an endpoint with rules, with the validator taken from the filtered rendering (Q-NUGET-87); `docSpec` describes one document, whose `render` takes the filter `keep`; `viewOf` is the exposure view of the request |
| [handlers_flat.go](../../internal/formats/nuget/handlers_flat.go) | `handleFlatIndex` (the version list from `Store.FlatIndex`, which returns the revision of the rows it read), `handleNupkg`, `handleNuspec` through `serveFile` (stat, serve with the protocol's media type) |
| [handlers_registration.go](../../internal/formats/nuget/handlers_registration.go) | `handleRegistrationIndex`, `…Page`, `…Leaf`: one `Store.Registration` read, `registration.Visible` for the hive and the exposure, then `registration.Doc`, with `Doc.Vulnerabilities` from Quader's data where it decides (`regVulns` of [vuln.go](../../internal/formats/nuget/vuln.go), R-VULN-032; the remote and the virtual handlers alike), read once the read of the package is decided |
| [document](../../internal/formats/nuget/document/document.go) | The helpers every rendered document shares: `Marshal` (deterministic JSON), `Timestamp`, `VersionList`, `Gzip`, `AcceptsGzip`, `Inputs.ETag` (with `Inputs.Content`, the `ContentDigest` of a rendering, on an endpoint with rules), `IfNoneMatch`, `Reply.Write` (headers, HEAD without a body, the length of the variant sent) |
| [registration](../../internal/formats/nuget/registration) | `Doc.Index`, `Doc.Page`, `Doc.Leaf`, `Visible` (hive and exposure filter), `Hive`, `Paging`, `Feed` (the URLs), `ParseMetadata` (the stored object) |

Both packages are plain edge packages, not layer leaves: the format is their only caller, and `registration` imports `rows`, `id`, `version` and `document`.

The path of a document request:

1. `Authorize(read)` on the ID, then the exposure view: a package the endpoint does not expose is a 404.
2. One `Packages().Package` lookup gives `packages.rev_seq`. The validator is computed from it and the other inputs of `document.Inputs` without rendering, and `If-None-Match`
   answers 304 here, reading no rows.
3. The replica's rendition cache is asked under a key with the same inputs and the coding; a gzip hit is made from a cached identity rendition.
4. On a miss the `Store` is read (`FlatIndex` for the list, `Registration` for the hives, each with the package's revision in the statement of its rows), the document is
   rendered, both codings are cached, and the rows' own revision replaces the looked-up one in key and validator when a write raced the lookup.

On an endpoint with rules steps 2 to 4 run in `serveFiltered`: the identity rendering comes from the cache under the key of step 3 or is rendered, and the validator is
computed from it (`document.ContentDigest` in `Inputs.Content`, `Rev` 0), so it moves only when what the endpoint shows moves, not with a write of a hidden version
(Q-NUGET-87). A 304 there costs a cache hit, or after a write of the ID a read and a rendering.

Things to know when changing a document:

- A member that changes a document's bytes without changing its inputs needs `RenderVersion` (index.go) raised. A new nuget setting that changes the bytes must join `docSpec.settings`.
- Documents are structs, never maps; the order of the members is the order of the sketch in R-NUGET-009, and the golden documents in
  [registration/testdata](../../internal/formats/nuget/registration/testdata) pin it (`go test ./internal/formats/nuget/registration -update` rewrites them; read the diff).
- The registration reads `nuget_version.metadata` with the keys of the table in R-NUGET-005 (Q-NUGET-43). The writer of the row (`rows.VersionInput.Metadata`) must produce
  `title`, `summary`, `description`, `language`, `authors`, `tags` (a list), `projectUrl`, `iconUrl`, `licenseUrl`, `license{type,version,value}`,
  `requireLicenseAcceptance`, `minClientVersion` and `dependencyGroups[{targetFramework, dependencies[{id, version}]}]`; a damaged object makes the document a 500.
- The remote class is served by [handlers_remote.go](../../internal/formats/nuget/handlers_remote.go) and the virtual class is not served here. A handler for them switches on `rq.Repo.Class` before `serveDocument`; `registration.Doc.Extras` carries the pass-through
  `deprecation` and `vulnerabilities` of an upstream entry (without the upstream's `@id` and `@type`, Q-NUGET-85) and the members the remote keeps; the virtual class renders the same `Extras` from the merged entries (Q-NUGET-82).
- Tests: the fixture in [documents_fixture_test.go](../../internal/formats/nuget/documents_fixture_test.go) is a Host of the kit over a `docStore` (the twin, with the two document
  reads) and commits versions the way a write does, raising the revision; each twin row carries the version id the host's writer gave,
  as `nuget_version.version_id` is `package_versions.id`. It is the place to start a test of a document.

## NuGet on a customer endpoint

An endpoint with `exposure: rules` narrows what a NuGet repository serves (R-NUGET-034, R-EP-018). Two pieces cooperate, and the format adds no filter of its own to the second.

| Piece | Where | What it decides |
|---|---|---|
| The ceiling | the decision point, called by `Authorize`, `ReadScope` and the route-level check | The package and version of a request, and every write (403 `endpoint_read_only`, R-EP-013). Its rules are compiled from the rule rows with the adapter in [exposure.go](../../internal/formats/nuget/exposure.go): `ValidateRange`, `InRange`, `Prerelease`, `Dimensions` (packages and versions, no tags) |
| The view | `rq.Endpoint.Exposure`, read by `viewOf` ([documents.go](../../internal/formats/nuget/documents.go)) | What a list or a document contains: the rows are narrowed before the document is rendered and paged (Q-NUGET-63) |

What each route does with it:

| Route | Call | Hidden means |
|---|---|---|
| `flatcontainer/{id}/index.json` | `exposes(viewOf(rq), id)` over `Store.FlatIndex` | the version is not listed; none left is a 404 |
| registration index, page, leaf, three hives | `registration.Visible(versions, hive, keep)` | the leaf is not listed, counts and bounds follow the rest; a leaf of a hidden version is a 404 |
| `.nupkg`, `.nuspec` | `serveFile` asks `hiddenVersion` after `Authorize` | 404, the same body as a missing version |
| search | `Resolver.ReadScope` answers `ReadRows`; `MayRead` is the ceiling, and the scan applies the terms to the readable versions (Q-NUGET-74); through a virtual repository the scope decides as a read through it and `exposedHit` narrows every member's results with the view (Q-NUGET-75) | the version is not in `versions`, the package is not counted when none is left, and a term never meets a hidden version |
| service index | `handleIndex`: `takesPushes(rq) && !onRulesEndpoint(rq)` | no publish resource (Q-EP-68) |
| push, delete, relist | the route-level `Authorize` of the write action | 403 `endpoint_read_only` before the body is read |

Rules for a handler that serves a list or a version, in the order they matter:

1. Ask the view with `lower_id` and the URL form of the version (Q-NUGET-62); never with the original spelling. The decision point compares version names letter by letter with what the format passes; a rule's entry in another spelling is refused at its write (Q-EP-69).
2. A package the view does not expose answers the 404 of a missing package before any lookup (`serveDocument` does this for every document).
3. The rendition key and the validator include `rq.Endpoint.Name` and `rq.Endpoint.ExposureFingerprint`; `serveDocument` and `indexETag` do. A new document that bypasses `serveDocument` must add both, or a rule change leaves the old document valid. Its validator must not follow an input that moves with hidden versions (a revision, a merge fingerprint, an upstream digest): `serveFiltered`, `serveRemoteFiltered` and `serveVirtualFiltered` hash the filtered rendering instead (Q-NUGET-87).
4. The embedded files and a local symbol file call `hiddenVersion` for the version they serve; a remote's symbol file answers 404 wherever `viewOf(rq)` is set (Q-NUGET-177); autocomplete takes the exposure from the read scope, as the search does.
5. A remote or virtual handler that merges versions filters the rows, not the merged bytes (Q-NUGET-63, H-295).

Tests. Adapter, documents, paging, the service index and search over the real adapter's semantics:
[exposure_test.go](../../internal/formats/nuget/exposure_test.go) (`rulesView` stands in for the decision point). The whole stack with real rules, a bound token on a second listener, the writes and
the validators on two replicas: [test/integration/nuget/exposure_test.go](../../test/integration/nuget/exposure_test.go) and
[exposure_versions_test.go](../../test/integration/nuget/exposure_versions_test.go). Run them with `make integration-up` and
`go test -tags integration ./test/integration/nuget -run 'R_NUGET_034|R_EP_018'`.

## Search

The search of a local repository (R-NUGET-010, R-AUTHZ-016; decisions Q-NUGET-45 to Q-NUGET-47) is four pieces. A remote repository forwards its search and falls back to this one over its cached rows ([the remote class](#the-remote-class)); a virtual repository merges its members ([virtual repositories](#virtual-repositories)).

| Piece | Responsibility |
|---|---|
| [internal/formats/nuget/search](../../internal/formats/nuget/search) | `Parse` (terms, phrases, the field prefixes, the folding), `ParseParams` (`skip`, `take`, `prerelease`, `semVerLevel`, `packageType` with the bounds of `nuget.search`), `Render` (the result document). It imports the rows leaf, `id`, `version`, `errs` and the standard library; it sits in the edge layer with the format, so the data port (a domain package) does not import it. |
| [handlers_search.go](../../internal/formats/nuget/handlers_search.go) | `handleSearch`, `runSearch`: the read scope of the caller from `Resolver.ReadScope` and the repository's patterns (`patternsOf`), then `searchRepo`: `searchWhole` or `searchRows` on a `scanBudget`. |
| [internal/meta/postgres/queries/nuget_search.sql](../../internal/meta/postgres/queries/nuget_search.sql) | `NuGetSearchCount`, `NuGetSearchPage` (one page, with or without metadata), `NuGetSearchScan` (the scan: every listed visible version of a candidate with its rank `tier`, null where it does not match), `NuGetSearchVersions` (the named versions). Generated into `q/` by `make generate`. |
| [internal/formatdata/nuget/search.go](../../internal/formatdata/nuget/search.go) | `Store.Search`, `Store.SearchCount`: the terms to JSON with their tsquery texts and their similar words (`termsJSON`, Q-NUGET-180), the rows to `rows.SearchHit`; a `PerVersion` query goes to `NuGetSearchScan` (`searchScan`; `SearchScan` reads the same statement in one transaction and hands its rows over in batches as they arrive, `q.NuGetSearchScanSQL`). |

**The way a request runs.** `ParseParams` answers 400 for what is out of bounds (before anything is read). `ReadScope.Shape` decides the path: `ReadNone` answers an empty result without asking the store;
`ReadAll` (the caller reads the repository whole) of a repository without include and exclude patterns asks `SearchCount` and then `Search` for `[skip, skip+take)`; `ReadRows`, and every caller of a repository with patterns, scans (Q-NUGET-45, Q-NUGET-77). The scan reads `KeysOnly`, `PerVersion` hits through `scanAll`: from a store that is a `Scanner` (the PostgreSQL store's `SearchScan`: `NuGetSearchScan` as one statement in one transaction, batches of 500 handed over as the rows arrive, `start` again when the transaction is retried, the budget given back) or else, for the twin and the fakes of the unit tests, `Search` with `Limit` 500 by offset until a batch is short; it
asks the patterns and `MayRead(repo, lower_id, lower_version)` for every listed visible version, and keeps a package when a readable version is left, `ListedMatch` of the latest readable one is true and every `version:` term names a readable version (Q-NUGET-74);
it applies the `packageType` filter to the latest readable one, counts them and keeps the entries of the requested page. It reads the page with `Search` and `Only`, the readable versions of the page, and puts the hits back in the order of the scan. Where the read scope compiles the caller's read (`ReadScope.CompileRows`) and the patterns are over the name (`admission.compiled`), `SearchQuery.Readable` carries it and `NuGetSearchScan` keeps only the versions `readable_packages` or `row_readable` allows (Q-API-489): the scan walks what the caller may read and spends no budget. Otherwise, and for a remote with delivery rules, every batch is taken from the request's
`scanBudget`; more than 200,000 packages answer 400 (all members of a virtual repository together, Q-NUGET-76).
The endpoint's exposure rules need no code of their own here: the shape and `MayRead` already contain the endpoint's ceiling, and through a virtual repository `MayRead` decides as a read through it (`rq.Addressed()`, Q-AUTHZ-168).

**What the statements do.** One row per package: the latest visible version (listed, not trashed, under `prerelease` and `semVerLevel`), picked by `DISTINCT ON (lower_id)` over `nuget_version_latest`. The terms are tested on that row:
free text by `strpos` on `lower_id`, by the term's tsquery on `search_doc` or by its similar words on `lower_id` (`sim`, below); `id` and `packageid` on `lower_id`; `title`, `tags`, `author`, `description` and `summary` on that key of `nuget_version.search_fields` (the field's folded words, Q-HA-511); `version` over the package's visible versions; every
other field never. The tsquery text is built in `search.go` from the folded words only (`textfold.Words`: `'acme':* <-> 'widgets':*`), so no operator of the query language reaches PostgreSQL; the weight-A variant ranks an ID-token match. The statements read both once per term with `prefix_tsquery`, never a cast: the parser of the vectors cuts `00e3f8` into `00e3` and `f8`, only the same parser cuts the question alike, and only the last part is a prefix (Q-NUGET-198, [Q-NPM-124](../spec/formats/npm.md#q-npm-124--only-the-last-part-of-a-word-the-parser-cuts-is-a-prefix)).
Ranking is the best tier over the free-text terms (exact ID 0, ID prefix 1, ID substring or token 2, other fields 3, a similar word 4), then `lower_id COLLATE "C"`; autocomplete's field `name` ranks exact 0, prefix 1, token 2, substring 3, similar word 4.
**The similar rung** (Q-NUGET-180) is the one of every search of names ([search.md](search.md#the-ladder)): `termsJSON` runs in the read's transaction and, for a free-text term or an autocomplete word that `textfold.HasSimilar` admits (one word of 4 characters or more), sets the threshold (`NuGetSearchSettings`, `textfold.SimilarityThreshold`) and reads the 8 words of the vocabulary most like it (`view.SimilarRe`: `SearchSimilarWords` over the vocabulary's indexes, one edit away first, then `textfold.WholeWords`); the term carries that expression as `sim`, and the statements match `lower_id ~ sim`. No index of NuGet's rows serves it and none is needed: the statements read the latest row of every package anyway, so the rung adds one regular expression per row for such a term. The words of an ID are in the vocabulary because every NuGet package has its `packages` row, whose trigger adds them (00214). The fakes of the unit tests have no vocabulary: the rung is tested against PostgreSQL only.
`NuGetSearchScan` tests the same predicate on the row of every listed visible version instead (without `version:`), and returns the versions of a candidate, each with its `tier`. A candidate has one row per distinct tier, at that tier's place in the order; `scanHitOf` sets `ListedMatch` on the versions of the row's own tier, so `searchRows` keeps the one row whose tier is that of the latest version the caller may read (Q-NUGET-27240). Every statement returns `declared_id` of the latest version, which is the `id` a result shows (Q-NUGET-27250).

**What `search_doc` must hold.** The statement `NuGetInsertVersion` builds the vector from the folded parts the data port hands it
(`foldSearch` in [search_fold.go](../../internal/formatdata/nuget/search_fold.go)). The ID's words are `id.Tokens` of the ID as published
(`DeclaredID`: split at `.`, `-`, `_` and where a capital follows a lower-case letter or a digit), never of the lower-case ID, which has
no capital to split at; the push and the fill of `quader migrate` take them from that one function, and so must the reindex job
(R-NUGET-025). A different split changes which packages the phrase `"json schema"` finds. The metadata object must carry the keys `title`, `summary`, `description`, `authors`, `tags` (a list or a text), `iconUrl`, `licenseUrl`, `projectUrl` and `packageTypes` (a list of objects with `name`): the result and the field terms read them
(the decoding ignores the case of a key).

**Tests.** Parser, bounds and the document: `go test ./internal/formats/nuget/search/`; the words of an ID: `go test ./internal/formats/nuget/id/ ./internal/formatdata/nuget/`. The handler over a fake port with a fake read scope (paths, paging, the scan, the bound): [handlers_search_test.go](../../internal/formats/nuget/handlers_search_test.go); the
fake marks every version as matching a `PerVersion` query unless a hit carries `ListedMatch`. The terms against the readable versions on the twin, the view of the merged search, the member bound and the shared budget: [search_scope_test.go](../../internal/formats/nuget/search_scope_test.go); a remote member's cache-only search on the request's budget and a forwarded hit the view narrows: [search_remote_member_test.go](../../internal/formats/nuget/search_remote_member_test.go); the scan through a `Scanner`, a retried attempt included: [search_scan_test.go](../../internal/formats/nuget/search_scan_test.go).
The statements against PostgreSQL, with rows inserted by SQL whose words the fill of `quader migrate` writes (`Stack.FoldText`), the packages whose ID words are tested pushed, and real grants (package include and exclude patterns): [test/integration/nuget/search_test.go](../../test/integration/nuget/search_test.go); the repository patterns in the
search of a local and of a virtual repository: [search_scope_test.go](../../test/integration/nuget/search_scope_test.go); the terms and the virtual `nuget-customers` of E3.7 on an endpoint with rules: [exposure_test.go](../../test/integration/nuget/exposure_test.go); the place and the ID of a package with a hidden version there: `TestR_NUGET_010_AHiddenVersionDecidesNeitherThePlaceNorTheID`; the scan read as one statement by the store: [search_scan_test.go](../../test/integration/nuget/search_scan_test.go); a remote member's cache-only search with the virtual repository's patterns: [virtual_remote_search_test.go](../../test/integration/nuget/virtual_remote_search_test.go).

**Adding a field or a tier.** Parse it in [query.go](../../internal/formats/nuget/search/query.go), add the branch to the `CASE` of the three statements (`NuGetSearchCount`, `NuGetSearchPage` and `NuGetSearchScan` carry the same predicate and must stay equal), extend the field table of R-NUGET-010, and add the case to `TestR_NUGET_010_ParseSplitsTheQueryIntoTerms` and `TestR_NUGET_010_FieldTermsLimitTheMatch`. A field the format must decide on readable versions (as `version:`) stays out of the scan's `tier` and is applied in `searchRows`.

## Signatures (signatures.md R-SIG-029)

The signature of a package is the entry `.signature.p7s` inside it, detected at every commit ([signatures.go](../../internal/formats/nuget/signatures.go)) and
served with the package byte for byte. The service index lists no `RepositorySignatures` resource: Quader signs no package (Q-SIG-36,
`TestR_SIG_029_TheServiceIndexListsNoRepositorySignaturesResource`).

## The remote class

A remote repository of NuGet proxies and caches a NuGet v3 feed, or a v2 feed (below), and forwards searches to it (R-NUGET-014 to R-NUGET-016, R-NUGET-031; Q-NUGET-51 to Q-NUGET-55, Q-NUGET-78 to Q-NUGET-81). The engine owns the request path, freshness, collapsing,
the negative cache and the circuit ([proxy.md](proxy.md)); the format adds the adapter below.

| File | Responsibility |
|---|---|
| [remote.go](../../internal/formats/nuget/remote.go) | The adapter (`Remote()` returns the stable value `remoteAdapter`, which embeds `formats.RemoteBase`): `parseTarget` (the canonical paths of a remote: discovery `.nuget/index.json`, `{id}/index.json`, `{id}/.registration/index.json`, `{id}/.registration/page/{lower}/{upper}.json`, the `.nupkg` and `.nuspec`, a v2 feed's page `{id}/.v2/<n>.xml`), `DiscoveryDocument`/`ParseDiscovery`, `UpstreamRequest`, `PrepareFill` with the URL-map rows, `OnFill` (the `metadata_changed` signal), `Rewrite`, `UpstreamQuery` |
| [remote_fill.go](../../internal/formats/nuget/remote_fill.go) | `InspectsFill` (the `.nupkg` only) and `InspectFill` (the identity check by `id.SameID`, 502 `upstream_package_mismatch`; `notAPackage` lets only content no reader takes for a package pass without an inspection, every other refusal of the reader is the 502 as well, Q-NUGET-84; the rows take the path's ID), `commitFill` (version, package row and the NuGet row of origin `cache`, and `QueueDescribe` of the ID unless a v2 upstream filled it), `onCacheRemoved`, the counter `quader_nuget_remote_unparseable_packages_total{repo}` |
| [remote_describe.go](../../internal/formats/nuget/remote_describe.go), [formatdata/nuget/describe.go](../../internal/formatdata/nuget/describe.go) | The job `nuget-remote-describe` (R-NUGET-036, Q-NUGET-170): `DescribeCached` reads the registration through the remote's background upstream (the index, and of its pages only those that hold a cached version) and writes the deprecation of every cached version with `SetRemoteDeprecations`; the data port holds the kind, the key, `QueueDescribe` and the handler, which the composition root builds over `DescribeCached` (`wire_remote_describe.go`) |
| [handlers_remote.go](../../internal/formats/nuget/handlers_remote.go) | The documents of a remote: `serveRemote` (permission, exposure, the stored documents, the validator, the rendition cache, the rendering), `serveRemoteFiltered` (on an endpoint with rules the validator from the filtered rendering, Q-NUGET-87), `remoteFlatIndex`, `remoteRegistration`, `remoteFile`, `renderRegistration` |
| [search_remote.go](../../internal/formats/nuget/search_remote.go) | The forwarded search (R-NUGET-016): `runRemoteSearch` (a remote addressed directly), `searchRemoteMember` (a remote member of a virtual repository, on the request `rq.Member` derives), `remoteSearch` (the cache-only search scans with the patterns and on the scan budget the caller hands it: the remote's own, or for a member the virtual repository's as well and the request's one budget), `mayForward` (`forwardSearch`, the cache view, an endpoint without cache fill, the withheld-query rule over `withheldNames`), `forwardSearch` (`Host.Remote().Query` on `v3/search`, the fallback to the cache-only search), `forwardParams` (`q` is `forwardedQ`: the parsed terms written back, never the client's text; a query with a `version:` term that is no version is not forwarded), `keepForCaller`/`forwardedHit` (patterns, `KeepsAway`, the read scope), `hit` (an upstream result to a `rows.SearchHit` with `rows.Forwarded`), `readableOnly` |
| [metrics_search.go](../../internal/formats/nuget/metrics_search.go) | `quader_nuget_search_withheld_total{repo}`, `quader_nuget_search_forward_failures_total{repo}` |
| [remote_v2_entry.go](../../internal/formats/nuget/remote_v2_entry.go) | One version of a v2 upstream (Q-NUGET-66240): `V2EntryPath`, `v2EntryURL`, `v2EntryMappings` and `v2Reader.entryFor`, which asks the held pages (`heldEntry`, the cache view), then the upstream's entry (`askedEntry`), then the feed where `noV2Entry` says that there is none; with `whole`, a page that shortened the version's tags answers only where the entry cannot be had, as does a feed held whole that does not name the version |
| [remote_v2.go](../../internal/formats/nuget/remote_v2.go) | A v2 upstream (R-NUGET-045): `V2PagePath`, `v2UpstreamURL`, `v2PageMappings` (the URL-map rows of a page and its listing for the gone rule), `upstreamSpeaksV2` and `protocolNow` (the protocol of the stored discovery document, kept per configuration in the rendition cache; one of another address is not kept, Q-REPO-206370), `v2Reader` (`feed`: the pages one after another within the bounds; `text`: a page's kept form), `v2Feed.listing` (the versions, hashes, latest flags and shortened versions of the kept pages), `remoteV2Source` (what `remoteFlatIndex` and `remoteRegistration` render), `BeforeArtifact` (the entry's SHA-512, Q-NUGET-224), `ShadowProbe`/`ReadShadowProbe` (the shadowing probe reads the first page of the ID's feed; of a page past `MaxShadowProbeBytes` the entries read whole, `remote.CutV2PageServes` over `odata.ReadFeedStart`, Q-NUGET-239) |
| [catalogue.go](../../internal/formats/nuget/catalogue.go), [catalogue_v2.go](../../internal/formats/nuget/catalogue_v2.go), [catalogue_read.go](../../internal/formats/nuget/catalogue_read.go) | The tab Upstream (R-NUGET-035): the caps, search and lookup of a v3 upstream; of a v2 upstream (`v2CatalogueCaps`, `v2Search`, `v2Package`, `v2CataloguePages`, `v2Readme`); `ReadLookup`, what a lookup reads of a copied command, a project file's line or a gallery's page (Q-NUGET-251) |
| [description.go](../../internal/formats/nuget/description.go) | A Chocolatey package's description is Markdown (Q-NUGET-254): `chocolateyLine` (the summary, else `firstParagraph`); `chocolateyView` of [view.go](../../internal/formats/nuget/view.go) makes it the README |
| [remote/](../../internal/formats/nuget/remote) | The leaf: `ParseDiscovery` (the resource types in the order of R-NUGET-014, the shape of every address; its segments are joined by `upstreamurl.Join`; a v2 service document is `Discovery.V2`), `ReadV2Page`/`V2Dependencies` (a page of a v2 feed into registration leaves, package addresses and hashes, [v2feed.go](../../internal/formats/nuget/remote/v2feed.go)), `V2Bounds`/`V2Feed`/`V2Page.Text`/`keptTags` (the bounds of an ID's feed, its pages read one at a time, the kept form and the kept tags, [v2bounds.go](../../internal/formats/nuget/remote/v2bounds.go)), `docReader` of [reader.go](../../internal/formats/nuget/remote/reader.go) (a document read entry by entry over `untrusted.WalkArray`, Q-NUGET-263), its readers `CatalogIndex`, `CatalogPage` and `SearchIDs` (a mirror's) and `SearchHits` (the catalogue's, over `untrusted.ReadListing`) of [discovered.go](../../internal/formats/nuget/remote/discovered.go) (Q-NUGET-66300), `VersionListBounded`, `ParseIndex` (at most `MaxPages` pages) and `ParsePage`, `Decode` (bounded gunzip, uncharged: the answers of forwarded and v2 searches), `StoredXML` (a v2 feed told by its first bytes), `NewMeter` (what a reader charges; its caller releases it, Q-NUGET-265), `Budget` (the bytes and leaves of one rendering, Q-NUGET-83; `Part` for a member of a merge, `Release`), `Leaf.Entry` (the catalog entry as text, taken apart by `Members`), `Convert`/`Converter`/`Merge`/`Collector` (a leaf to the row the renderer reads, with the pass-through members; `Deprecation`/`Vulnerabilities` drop the upstream's `@id`/`@type` from both members, for the registration and the forwarded search, Q-NUGET-85), `ParseVulnIndex`/`VulnPage` (the checks of an upstream's vulnerability index and page, R-NUGET-023) |

**Request path.** A handler of a remote route switches on `rq.Repo.Class == formats.Remote` before the local code (`handleFlatIndex`, `serveRegistration`, `serveFile`). The version list is read with
`Remote().Metadata` and rendered in URL form, ascending. A registration document is read as the stored index plus the pages it does not inline (fetched in parallel, at most 8 at once, each its own
cache entry; an index of more than 512 pages is refused at its fill, Q-NUGET-83), read page by page within one `remote.Budget` (`registrationVersions`) and parsed into `remote.Version`s and rendered by the renderer of the local class (`registration.Doc` with `Extras`, `UpstreamIDs`) with the hive's filter and Quader's paging. The validator is a
hash of the inputs of the rendering and the digests of the stored documents, so a 304 costs the engine's reads and no parse; the page list of an index is cached per digest in the rendition cache.
`Rewrite` is the semver2 hive with the default paging, which the kit's check 4 exercises. Cached packages go through the engine's `Artifact`; the first byte leaves after `InspectFill` accepted the package. A file the format does not inspect (the `.nuspec`) streams to the request that fetches it only when it is longer than the engine's withheld tail of 64 KiB; a shorter one is answered from the stored entry, with its `ETag` (Q-NUGET-86).

**A v2 upstream.** The discovery document is the URL's answer; a service document makes `Discovery.V2` (Q-NUGET-219). The remote then
reads an ID's feed as pages `{lower_id}/.v2/<n>.xml`, page 0 at the derived `FindPackagesById()` address and every later one at the
address the page before named (a URL-map row), and renders the version list and the registration from them with the v3 renderer:

```mermaid
flowchart LR
  h[remoteFlatIndex / remoteRegistration] -->|upstreamSpeaksV2| f[v2Reader.feed]
  f -->|Metadata| p0["{id}/.v2/0.xml"] -->|next, URL map| p1["{id}/.v2/1.xml"]
  f -->|a new digest| k[(kept page,<br/>rendition cache)]
  f --> v[v2Feed.listing: V2Feed.Kept, Collector] --> r[renderVersionList / renderRegistration]
  k --> v
  g["BeforeArtifact, v2RemoteVersion"] -->|one version| e[v2Reader.entryFor]
  e -->|Metadata| en["{id}/.v2/{version}.entry.xml"]
  e -->|no such entry| f
```

**The bounds of an ID's feed** are one value, `remote.V2Bounds`, which `New()` sets to `DefaultV2Bounds()` (Q-NUGET-81120); every reader takes
it from `remoteAdapter.v2Bounds()`, a test sets `Format.v2Feed` to a few KiB. A page is read under a meter of its own, given back before
the next page; what is kept of it counts against the feed (`V2Feed.Count`) and is charged to the `Budget`.

| Reader | Reads | Keeps the reduced page |
|---|---|---|
| The v2 answers, the v3 documents, a held entry, a virtual repository's member | the stored page through `v2Reader.text`, by its digest | yes: variant `remote/v2page`, key the repository, the ID, the page's digest and the upstream's address; a page above an eighth of the rendition cache is reduced again |
| The fill (`v2PageMappings`), the mirror's plan, the catalogue, a screen's renewal | the page's bytes (`V2Feed.Read`) | no |

A property of an entry that Quader reads stands in `v2Properties`, beside `v2Leaf`'s texts; the reader passes over every other one. An answer
of one version has its tags whole: `answerCandidates` asks `v2Candidate.whole` where the window is one entry whose page lost tags. A filter
that fixes one version (`odata.Filter.OneVersion`) goes the way of `Packages(Id,Version)`.

A resource of the v3 layout without a v2 counterpart (the registration documents, the `.nuspec`, the vulnerability index) answers
NotFound from `UpstreamRequest` under the remote's own variant; the remote's `.nuspec` route never asks it (below). A virtual repository asks a v2 member's version list and registration
under its variants `flat` and `registration`, which `v2MergedPage` maps to the first page of the ID's feed in `UpstreamRequest` and
`PrepareFill`; the merge reads the later pages through the member (`remoteV2MemberEntries`). What a v2 remote holds is seen as a v3
remote's (NV2-FOLLOW):

| Path | A v2 remote | Where |
|---|---|---|
| A fill | the `.nuspec`'s rows as every fill; no `nuget-remote-describe`, a v2 feed states no deprecation (`incoming.fromV2`) | `InspectFill`, `commitFill` of [remote_fill.go](../../internal/formats/nuget/remote_fill.go) |
| A screen's renewal | `ViewPages` names `{id}/.v2/0.xml` beside the v3 documents, the core renews the kind the remote stores; `refreshV2Feed` reads each next page the remote stores and records a feed of more pages read whole (Q-NUGET-257) | [view_refresh.go](../../internal/formats/nuget/view_refresh.go) |
| The `.nuspec` | read out of the cached `.nupkg` (`StoredNuspec` of the data port) after the `.nupkg`'s checks (`servedPackage`), never stored; a version not cached is a 404 (Q-NUGET-256) | `remoteFetch` of [handlers_remote.go](../../internal/formats/nuget/handlers_remote.go), `v2Nuspec` of [handlers_embedded.go](../../internal/formats/nuget/handlers_embedded.go) |

The tab Upstream's catalogue reads the feed itself:
page 0 held (`discover.Held`, the lent upstream's stored copy) or as a document, each later page held while the page before was, else by
`Get` at its next link (`v2CataloguePages`, Q-NUGET-252, Q-NUGET-255), and searches `Search()` (`v2Search`, Q-NUGET-253). A Chocolatey
version's README is its entry's description, from the held pages or `Packages(Id='…',Version='…')` (`v2Readme`, `ReadV2EntryDocument`
over `odata.ReadEntry`, Q-NUGET-254). Every `Search()` Quader sends carries `targetFramework=''` (`odata.Query.Encode`), without which Chocolatey breaks its answer
off at the next link. The mirror reads the feed instead:
`MirrorMethods` offers `names` alone and `v2MirrorPlan` plans from the pages through `Upstream.Document` (Q-NUGET-227). A remote of
`www.powershellgallery.com` or `community.chocolatey.org` is in no OSV ecosystem (`RepositoryEcosystem` of
[ecosystems.go](../../internal/formats/nuget/ecosystems.go)) and has mode local of `vulnerabilityInfo` off (`vulnModeOf`, R-NUGET-051).
A feed of more pages names every version of the ID only when it is read whole: `recordV2Listing` records it then
(`Store.RecordUpstreamVersions`, R-REPO-079), once per content of its pages and replica (a rendition marker). The stub's v2 face is
[v2.go](../../test/nugetstub/v2.go): the corpus as Chocolatey writes it, 40 entries a page with skiptokens, the package's 302 to the
second host, `BadDigest`, and a `Search()` capped at 40 entries a page.

**Search.** `handleSearch` sends a remote repository to `runRemoteSearch`. A query goes to the upstream unless `forwardSearch` is off, the request is the cache view or comes through an endpoint
that fills no caches, or a name of the query is protected (`withheldNames` hands each term, each phrase word and each run of ID characters to `Resolver.KeepsAway`, Q-NUGET-80; `keepsQuery` asks `searchguard.KeepsQuery` for a term that is one whole ID, Q-CUR-2660). The format
calls `Host.Remote().Query` with the path `v3/search` (which `Classify` answers as a volatile path without a package, so the populate check is the repository's), the parameters as
`ParseParams` left them and `nuget.search.remote_result_ttl`; the host resolves the service index on the way (`internal/formathost/query.go`, Q-ARCH-282) and `UpstreamQuery` maps the
query to its search resource. The answer is the upstream's as received and is filtered on every use: a result is converted into a `rows.SearchHit` whose latest version carries the
members a local package has none of (`rows.Forwarded`: owners, verified, deprecation, vulnerabilities, total downloads) and whose versions carry their download counts, so
`search.Render` and the merge of a virtual repository handle it like a local hit (Q-NUGET-78). `ErrOffline` (no contact allowed, nothing cached) falls back to the cache-only search,
which is `searchRepo` over the remote's rows of origin `cache`; so does every upstream failure, counted. A remote member of a virtual repository runs the same code with the virtual
repository's request for the withheld rule and the read scope, and leaves step 2 of R-NUGET-018 (`searchguard.KeepsPackage` per result) to the merge (Q-NUGET-81).

**Adding a resource.** Add its canonical path to `parseTarget` and `upstreamURL`, give `PrepareFill` the validation of its document, decide in `InspectsFill` whether it is inspected, and give the handler its
branch. Mind `Classify`: the engine's gone-ID rule and the URL map act on the package `Classify` names for the path.

**What a virtual repository uses.** `storedDocument` reads a stored document of the remote for a request addressed to it (for a member, the request derived through `Request.Member`), `storedPages` reads the pages an index lists, and `registrationVersions` turns the
stored index and pages into the versions of an ID within a `remote.Budget` (`remote.Version`: the row the renderer reads and the pass-through members). The virtual adapter reads a remote member's registration with exactly these (`remoteMemberEntries`, Q-NUGET-82), so the two classes cannot render one version differently.

**Tests.** The leaf: `go test ./internal/formats/nuget/remote/`. The adapter, the fill hooks and the documents over the in-memory upstream of the kit (`formattest.MemRemote`):
[remote_test.go](../../internal/formats/nuget/remote_test.go). End to end against the counting test upstream in the test process, with two replicas and with Valkey on and off:
[test/integration/nuget/remote_test.go](../../test/integration/nuget/remote_test.go) (`make test-integration INTEGRATION_PKGS=./test/integration/nuget`). The forwarded search over the in-memory
pass-through: [search_remote_test.go](../../internal/formats/nuget/search_remote_test.go); against the counting upstream, with a remote, a remote with `forwardSearch: false`, one with an
exclude pattern and a virtual repository over two replicas: [forwarded_search_test.go](../../test/integration/nuget/forwarded_search_test.go), which counts the upstream's searches by `q`
through a wrapper of the stub's handler. The upstream is a TLS server with a
self-signed CA the replicas trust through `proxy.outbound.tls.ca_files`, reachable under two names (`127.0.0.1` for the index and the registrations, `localhost` for the flat container) with `localhost`
as the remote's extra host; a test wraps the stub's handler to change what it answers (a gzip-coded hive, a flat container without a version, garbage in place of a package).

**Limits worth knowing.** `InspectFill` reads a cached package within the replica's `nuget.archive`, as a push does: it finds the replica by `RemoteContext.Data`, the data port (Q-NUGET-171); a package beyond them is refused with 502. One rendering reads at most 512 pages, 32,768 versions and `MaxDocumentBytes` of an upstream's registration, and the fill of a page or index refuses one that holds more than 32,768 leaves before it maps an address (Q-NUGET-83). A version list holds at most 32,768 versions for every reader (Q-NUGET-107), a service index 1,024 resources (Q-NUGET-264). A mirror reads a catalog's index of at most 200,000 pages, a page of at most 5,000 items and a search answer of at most 5,000 packages (it asks for 1,000; a feed of static files answers all it has), entry by entry ([discovered.go](../../internal/formats/nuget/remote/discovered.go), Q-NUGET-66300). A forwarded search answer is read within 8 MiB inflated, a result of more than 32,768 versions is dropped (Q-NUGET-90). The count of a forwarded search is the upstream's less the page's removals for an unrestricted caller and what the pages seen support for a row-level one, which `countedPage` and `rowLevelCount` decide (Q-NUGET-163). A feed whose flat container
lacks a version its registration lists is served only after a registration of the ID was read (Q-NUGET-54).
## Virtual repositories

The virtual class (R-NUGET-017 to R-NUGET-019; decisions Q-NUGET-56 to Q-NUGET-59). The engine of [virtual.md](virtual.md) plans a request, walks the tiers of an artifact and
caches the merged document of an ID; the format contributes the strategy per path, the document of a local member, the merge, and the rendering of the answer.

| Piece | Responsibility |
|---|---|
| [virtual.go](../../internal/formats/nuget/virtual.go) | `Format.Virtual()`: `Strategy` (the version list and the registration entries are merged, every other path is first match), `LocalDocument` (a member's rows to its document, with the `rev_seq` read before the rows), `Merge` (to package `merge`; a remote member's version list inflated, its registration read by `remoteMemberEntries` in [virtual_remote.go](../../internal/formats/nuget/virtual_remote.go)), `ArtifactPrefix` (`{lower_id}/`). `VariantFlat`, `VariantRegistration`. |
| [merge](../../internal/formats/nuget/merge) | `Do` (the per-version source rule: local, then a remote member whose cache holds the package, then the remote members that would fetch it; ties by position), `FromRemote` (the remote's versions to entries, with the members the remote keeps), the neutral `Doc`. No host, no request, no clock. |
| [handlers_virtual.go](../../internal/formats/nuget/handlers_virtual.go) | `serveVirtual` (authorize, exposure, `Resolver.Metadata`, validator from the lower-case ID and the merge fingerprint, the rendition cache unless the merge is partial), `serveVirtualFiltered` (on an endpoint with rules the validator from the filtered rendering, Q-NUGET-87), `renderMerged`, `virtualFlat`, `virtualRegistration`, `virtualFile` (`Resolver.Artifact`). The existing handlers branch on `rq.Repo.Class` in one line each. |
| [search_virtual.go](../../internal/formats/nuget/search_virtual.go) | `runVirtualSearch`: `Resolver.Plan`, the read scope through the virtual repository, one `searchRepo` per local member, at most `maxMemberSearches` (four) at once on one `scanBudget` (Q-NUGET-76); `memberPatterns` (the member's and the virtual repository's patterns, Q-NUGET-77), `exposedHit` (the view of the addressed repository, Q-NUGET-75) and `KeepsAway` per result; `mergeHits`/`unionHit`, which takes the package-level fields of a remote member where the earlier member's latest version is a copy (`RegistrationVersion.Copied`). `searchRemote` asks a remote member through its forwarded search ([search_remote.go](../../internal/formats/nuget/search_remote.go)); its results pass the same patterns, view and `KeepsAway`. |
| [metrics_virtual.go](../../internal/formats/nuget/metrics_virtual.go) | `quader_nuget_virtual_member_skipped_total{repo,reason}`; the one reason is `unavailable` (a partial merge). |

**The way a request runs.** `GET flatcontainer/{id}/index.json` and the three registration documents authorize the read on the ID, apply the endpoint's exposure, and ask `Resolver.Metadata` for the merge of
`{lower_id}/index.json` (variant `flat`) or `{lower_id}/.registration/index.json` (variant `registration`). The engine reads the document of every local member through `LocalDocument` and of every remote
member from the remote engine, merges them with `Merge`, and keeps the result by member set until the revision of a local member changes. The handler computes the weak ETag from the lower-case ID, the merge fingerprint and the serving inputs
before it decodes anything, answers 304 on a match, and otherwise renders the list or the hive from the merged entries with the registration package. On an endpoint with rules it renders first (or takes the
rendition from the cache) and hashes the filtered bytes into the ETag instead of the fingerprint, which moves with writes of hidden versions (Q-NUGET-87). A package file goes to `Resolver.Artifact` at its canonical path; the engine names the member in `Quader-Resolved-From`.

**Writes.** Nothing here: the dispatcher sends a write route (`Classes: local`) addressed to a virtual repository to its deployment target (`redirectClass`), so `handlePush`, `handleDelete` and `handleRelist` run on the target and `rq.Addressed()` is the target.
The service index lists the publish resources when `Resolver.DeployTarget` resolves one (`takesPushes`); without a target the decision point's refusal is 405 `no_deploy_target` before the dispatcher is reached (Q-REPO-549).

**What a remote member hands over** (Q-NUGET-67, Q-NUGET-82). The engine asks a remote member for `{lower_id}/index.json` (variant `flat`) and `{lower_id}/.registration/index.json` (variant `registration`)
and hands over the bytes the remote stores there: the upstream's, gzip-coded when the upstream codes them, and for the registration the index alone. `Merge` reads a remote member's entries before
`merge.Do` (`remoteMemberPart`): the version list inflated (`remoteFlatEntries`), the registration with `remoteMemberEntries`: the index within the merge's `remote.Budget`, the pages it lists by address
through the member (`Request.Member`, so the member's populate right decides a fetch; a member the caller may not fill leaves out a page it has not stored), converted by the remote's `Collector`. A member of a v2 upstream hands over the first page of the ID's feed under both variants; `remoteV2MemberEntries` reads its later pages through the member and keeps each entry's SHA-512 (`merge.Entry.SHA512`).
A member whose entries cannot be read is left out with its share of the budget given back, and named in `MergeResult.LeftOut`; its part is then its held versions alone (`withHeldEntries`, `Held`, Q-REPO-500). The bridge counts a version as cached only with its `.nupkg` (the artifact the fill hook inspects), and
the engine's merge fingerprint ends with the digest of the merged bytes, so a page that changes under an unchanged index changes the `ETag`.

**Tests.** The merge: `go test ./internal/formats/nuget/merge/`. The handlers over a stand-in for the engine that merges the documents a test names ([virtual_test.go](../../internal/formats/nuget/virtual_test.go), `mergeResolver`), the search over a port per
repository ([search_virtual_test.go](../../internal/formats/nuget/search_virtual_test.go)), and check 5 of the conformance kit ([virtual_fixture_test.go](../../internal/formats/nuget/virtual_fixture_test.go)). Over PostgreSQL, with the real engine, pin rules, claims, grants and two replicas:
[test/integration/nuget/virtual_test.go](../../test/integration/nuget/virtual_test.go). With a remote member over the counting test upstream (its mode `gzip_always`, the 200-version ID, a member the caller may not fill, the first answer of a cache miss): [test/integration/nuget/virtual_remote_test.go](../../test/integration/nuget/virtual_remote_test.go)
(documents) and [forwarded_search_test.go](../../test/integration/nuget/forwarded_search_test.go) (search).

**Adding a document to the merge.** Give it a canonical path that `Classify` knows as metadata of a package, extend `documentOf` and `LocalDocument`, give `merge.Do` its kind, and render it in `handlers_virtual.go`; the validator and the rendition key already carry the fingerprint.
