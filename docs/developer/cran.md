# The CRAN format

Status: the leaves and the class `local` are built (packages CRAN-1 to CRAN-6 of
[cran-plan.md](../projektplan/plans/cran-plan.md)): R's DCF, names, versions and dependencies, R's serialization, the reader of a package
file, every path classified, the upload by `PUT` and from the screen with its checks, the three indexes, `Meta/archive.rds` and `Archive/`
rendered from the rows for the caller's view, delete, restore, copy and move, and R 4.6's package signature. Built too is what the
screens and the scanners know of a package: a version's facts, its dependencies, its ranges and release lines, an endpoint's exposure
and OSV's `CRAN` advisories. The class `remote` with its presets, probe, catalogue, connection test and mirror is built (CRAN-7,
CRAN-8), and so is the class `virtual` (CRAN-9). The setup for R, renv and pak, the guide, and the package and version pages are built
(CRAN-11), and so is the e2e set `cran` (CRAN-12). The requirements are in [spec/formats/cran.md](../spec/formats/cran.md).

Three facts to have in your head first:

- **R's code is the protocol.** Each leaf follows R 4.6.2's source (`src/main/dcf.c`, `base/R/version.R`, `tools:::.split_dependencies`)
  and is held to R's own answers, a table `testdata/make.R` wrote once with the pinned `r-base` image. No test runs R.
- **Read as R reads, or refuse.** The DCF reader gives the value R gives, folded or kept white; where R's reading could not be written
  back (a repeated field, a name outside printable ASCII, a " ." that ends a field) it refuses with the field and the line (Q-CRAN-38).
- **Render only what reads back.** `Record.Check` refuses every value R would read otherwise; every index Quader serves passes it
  (R-CRAN-005).
- **A package file is never extracted.** `pkgfile` streams it through the untrusted readers, digests every member and holds only the
  DESCRIPTION and the sums files; its sums hold as R's own check holds them, or it is refused (Q-CRAN-46).

## The write path

```mermaid
flowchart TB
  put["PUT &lt;repo&gt;/&lt;dir&gt;/&lt;file&gt;<br/>or /files/…/&lt;dir&gt;/&lt;file&gt;"] --> pp["paths.go parsePath<br/>a file, Archive/ or a nested path"]
  pp --> az["deploy on the file name's package"]
  az --> sp["Spool, the repository's bound (413)"]
  sp --> rd["readSpool: ReadZip from the spool,<br/>else ReadTar as a stream"]
  rd --> pl["place.go placed<br/>path, kind, Built against the directory (422)"]
  pl --> ad["admit: the directory's file of a version<br/>R holds equal; same bytes 201, else 409"]
  ad --> sn["Spelling of the name (409)<br/>Versions, CheckOwnership, shadowing"]
  sn --> cm["Commit CreateOnly"]
  cm --> hk["hooks.go commitFile<br/>TakeName, RaiseRevision(dir), admit again,<br/>Claim, AutoClaim, joinVersion, PutFile"]
  hk --> rows[("cran_files, cran_names,<br/>cran_directories")]
```

The read and the checks run on the spool before the transaction; the transaction takes the name's row and the directory's revision, then
admits the file once more, so two uploads at once of one version or of two spellings cannot both pass. A source package without
`NeedsCompilation` gets it from its `src/` directory in the row's fields (`descriptionJSON`, Q-CRAN-60).

The screen's upload (`ScreenPublish` of [screen.go](../../internal/formats/cran/screen.go), R-CRAN-013) is the same `PUT` below
`/files/` with a five-minute upload token. The dialog reads the file's `DESCRIPTION` in the browser (`readCranFacts` of
[cran-api.ts](../../web/src/app/api/cran-api.ts)) and proposes the path (`cranPath`): a source below `src/contrib`, a binary by
`Built` and its archive; an R 4.6 binary in xz, bzip2 or Zstandard is named by its file name, its R version, system and build typed
(Q-CRAN-62).

## Removal, restore, copy and move

```mermaid
flowchart TB
  rm["delete or trash of files<br/>(the item store)"] --> lk["LockRemoval<br/>each name's lock, in order"]
  lk --> or["OnItemsRemoved<br/>rows trashed (SetFileState) or removed (RemoveFiles)"]
  or --> sv["settleVersions<br/>VersionCounts: no live file left → version trashed,<br/>none in the trash either → removed"]
  sv --> rv["BumpRevision, RaiseRevision per directory"]
  rs["restore"] --> rr["OnItemsRestored<br/>rows live, revisions raised;<br/>the item store restores the version"]
  cp["copy or move of a version"] --> oc["OnItemsCopied<br/>source rows by item, live, same SHA-256 and path"]
  oc --> ck["TakeName, RaiseRevision, Claim and AutoClaim,<br/>admit per file (409 cran_version_exists)"]
  ck --> wr["linkVersion, SetProperties, PutFile,<br/>package.published with copiedFrom"]
```

A copy, a move, a restore and a permanent removal of several packages take all their package rows first, in name order (`LockPackages`,
R-CRAN-014). A move is a copy into the target and the source's removal with the reason `move`. A trashed file blocks its version's upload and copy
until it is restored or deleted for good (R-CRAN-012); a version goes with its last live file (Q-CRAN-64).

## What screens and scanners know

```mermaid
flowchart LR
  rows[("cran_files<br/>DESCRIPTION as JSON")] --> vw["view.go Describe<br/>kind, package, requires,<br/>dependencies, source, binaries"]
  rows --> fd["formatdata/cran facts.go<br/>Dependencies: five fields, R and base dropped"]
  fd --> dep[("dependencies<br/>PutFile, PutDependencies")]
  dep --> dr["dependencies.go RangeHolds<br/>yes, no, unknown"]
  rows --> fi["filter.go filesView<br/>the endpoint's exposure"]
  fi --> ix["PACKAGES, archive.rds,<br/>Archive/ cut by file"]
  osv["OSV CRAN/all.zip<br/>RSEC-…"] --> ad["advisories.go<br/>name as written, R's order"]
```

| Piece | Where | Rule |
|---|---|---|
| A version's facts | `Describe` of [view.go](../../internal/formats/cran/view.go) | the source package's DESCRIPTION, else the first stored file's; every live file with its platform, R version and digests; the content key over all files' SHA-256 (Q-CRAN-71) |
| The search | `ViewFind`, query `CranViewFind` | the text matched against the stored `Title` (Q-CRAN-75, H-4563) |
| Dependencies | `Dependencies` of [facts.go](../../internal/formatdata/cran/facts.go) | `Depends`, `Imports`, `LinkingTo`, `Suggests`, `Enhances`; a name twice is one row with both conditions (Q-CRAN-72); written by `PutFile` and again by `settleVersions` and a restore |
| Ranges | `ParseRange` of [version/range.go](../../internal/formats/cran/version/range.go), [dependencies.go](../../internal/formats/cran/dependencies.go) | R's conditions joined by `,`; what is not R's is unknown |
| Release lines | [cleanup.go](../../internal/formats/cran/cleanup.go) | the first three numbers, one line per package (Q-CRAN-74) |
| Exposure | [exposure.go](../../internal/formats/cran/exposure.go), `filesView` of [filter.go](../../internal/formats/cran/filter.go) | names, versions, a range of at most 256 bytes; the three indexes, `archive.rds` and `Archive/` drop a hidden file (Q-CRAN-73) |
| Advisories | [advisories.go](../../internal/formats/cran/advisories.go) | ecosystem `CRAN`, the name as written, R's order (`1.0` equals `1.0.0`) |

## The signature

| Step | Where | What |
|---|---|---|
| Commit | `Detect` of [signatures.go](../../internal/formats/cran/signatures.go) | `pkgfile.Read` of the stored package; with a `SHA256.sig` one candidate: the signature as bytes, the package as the subject, the content `r-sha256` (Q-CRAN-61) |
| Check | `rSHA256` of [cran.go](../../internal/signatures/scheme/openpgp/cran.go) | the package read again, every file held to `SHA256` (else `invalid`, `digest_mismatch`), `SHA256` hashed as the signed content; the publishers' anchors verify the packet; a hidden file, which `SHA256` never names, makes it `unsupported`, `content_uncovered` (Q-CRAN-5270) |
| Gate | `Gate` | every package file is an artifact; an index is no item |
| Attestation | `AttestationSubjects` | every package file under its name and version as its file name says them |

## The read path

```mermaid
flowchart TB
  get["GET &lt;dir&gt;/PACKAGES[.gz|.rds]<br/>or src/contrib/Meta/archive.rds"] --> lv["filter.go listView<br/>the caller's read scope"]
  lv -->|"reads every name,<br/>or has a read set"| rev["Revision(dir)"]
  rev --> etag{"If-None-Match<br/>the key's ETag?"}
  etag -->|yes| nm["304"]
  etag -->|no| rc["Renditions().Load(key)<br/>one render per key and replica"]
  lv -->|"reads some names,<br/>no read set"| now["rendered at the request<br/>ETag of the bytes (H-4537)"]
  lv -->|"reads none"| ch["the challenge, 401"]
  rc --> rd["render.go renderIndex / archive.go renderArchive<br/>over Directory(dir): live files, newest per name"]
  now --> rd
  rd --> rows[("cran_files ⨝ items not trashed,<br/>cran_directories.revision")]
```

The key holds the directory's revision, the path, the caller's read set (`callerView.key`, Q-CRAN-21610), the endpoint and its exposure, the
repository's settings version and `RenderVersion`; a commit, a removal and a
restore raise the revision (`OnCommit`, `OnItemsRemoved`, `OnItemsRestored`, Q-CRAN-58), so every replica renders the next list. An entry
holds R's standard fields in R's order, `NA` where a file has none, then `Published` and `SHA256` (Q-CRAN-56); an entry `Record.Check`
refuses is left out of all three forms and logged (Q-CRAN-59). `Archive/<pkg>/<file>` serves an older file of `src/contrib/` by the
item's own path; the newest answers `404`.

## The remote

```mermaid
flowchart TB
  get["GET &lt;dir&gt;/PACKAGES[.gz|.rds]"] --> doc["the engine's document of &lt;dir&gt;/PACKAGES.gz<br/>600 s, If-None-Match / If-Modified-Since"]
  doc -->|404| plain["&lt;dir&gt;/PACKAGES, a document of its own"]
  doc --> prep["PrepareFill: readUpstreamIndex<br/>64 MiB, 200,000 entries, 256 names, 8,000,000 cells"]
  prep --> srv["served.go servedIndex<br/>entries re-rendered, leaving ones dropped,<br/>held names from cran_files"]
  srv --> rc["Renditions().Load<br/>key: the document's digest, the directory's revision<br/>(raised by a fill), the exposure, the read set"]
  file["GET a package file"] --> gate["BeforeArtifact → fetchFor<br/>the entry: upstream address, SHA256 else MD5sum"]
  gate --> eng["the engine fetches, compares the digests (502)"]
  eng --> insp["fill.go InspectFill<br/>DESCRIPTION's name and version against the path"]
  insp --> cm["commitFill → cran_files at &lt;dir&gt;/&lt;file&gt; (Q-CRAN-65)"]
  arch["GET Meta/archive.rds"] --> ad["the document, rds.ReadArchive strict,<br/>frame by frame"]
  ad --> join["joinedArchive: the upstream's rows<br/>and the stored older versions"]
```

- **Documents** are the engine's: `UpstreamRequest` asks the upstream's path, `AcceptResponse` bounds a document at `MaxDocumentBytes`
  (64 MiB), `PrepareFill` parses before anything is stored. `Rewrite` renders an index for a response the engine serves from the stored document itself; `PACKAGES.rds` is never read upstream.
- **A file** is decided by the gate: `fetchFor` finds the entry in the parsed index (`Path` honoured), else `Archive/<pkg>/` for a
  version only `archive.rds` names, and hands the upstream's address to `UpstreamRequest` through `pendingFetches`. One item per file,
  stored at its directory whichever address asked (`src/contrib/`, `Archive/`, a `Path`).
- **The parsed forms** are kept in the replica's reading cache per document digest (`loadIndex`, `readingKey` of
  [upstream.go](../../internal/formats/cran/upstream.go), Q-CRAN-13290), which lets one request parse and the others wait for it
  ([formats.md](formats.md#keeping-what-was-parsed)). The readers charge the memory guard themselves
  (`workmem.Meter`): a new caller charges only the document's bytes it holds. The
  catalogue's lists (`catalogueList`) are kept by `discover.Kept` when nothing is stored (Q-CRAN-67).
- **Bounds are Quader's refusals** (R-CUR-034): `indexTooLarge` (an index's bytes, entries, field names and cells), `AcceptResponse`
  (a document's 64 MiB), the rds reader (bytes, items, depth, files and paths, kept as the cause by `archiveRefused`) and the connection test's
  `countingHash` (the tested file's 64 MiB, `probePackageFile`) mark each with `errs.WithBound`.

### The connection test, the shadowing check and the mirror

```mermaid
flowchart TB
  t["upstream test (proxy/upstream)"] --> hp["http: PACKAGES.gz,<br/>ProbeFallbackPath PACKAGES on 404/410"]
  hp --> fm["format: ProbeHint<br/>cran_web_page, cran_no_index"]
  fm --> ix["own stage index: probeIndex<br/>readUpstreamIndex of the whole body (≤ 64 MiB)"]
  ix -->|"Carry: probeFile (rel, sums)"| fl["own stage file: probePackageFile<br/>Fetch through the test's client, countingHash (≤ 64 MiB)"]
  sc["ServesName (shadowing)"] --> held["StoredVersions: a held file → served"]
  sc --> si["RemoteIndexes → OpenDocument → remoteNames<br/>every stored list, its names read once per digest"]
  si -->|no list has the name, no source list, online| q["QueueIndexFill → job cran-remote-index<br/>→ FillIndex: up.Document per directory"]
  si -->|a list lost, online| q
  si -->|no list has the name, no source list, NameQuery.Offline| ns["not served, no job"]
  mp["mirror pass"] --> mn["MirrorNames: literal R names of the include"]
  mp --> pl["MirrorPlan: mirrorIndex via u.Document,<br/>the name's source entries newest first"]
```

- **The test's stages** are `ProbeStager` (`probe_hint.go`, architecture.md Q-ARCH-1462): `ProbeStages` names `index` and `file`,
  `ProbeStageBytes` is `MaxDocumentBytes`. A request through `Fetch` and its answer are the stage's exchange; a failed request comes back
  as the verdict's `Err` and keeps the engine's reason. `fileHost` is `ProbeAnswer.Reached`'s host where it differs (Q-CRAN-78).
- **The shadowing check** (`names.go`, Q-CRAN-77) reads the lists the remote stores through the port: `CranRemoteIndexes` names one per
  contrib directory, `PACKAGES.gz` before `PACKAGES`, the source list first, including one the upstream deleted. The first list with the
  name ends the check. One that cannot be read is its answer only when no other has the name. The check keeps each list's names
  (`remoteNames`, the reading `index-names`), not the parsed list the routes keep (Q-CRAN-30940). The check fetches a list in two cases,
  both by the job: no source list is stored, or a stored list's blob is not `ok`. A failed read sets that mark, so the check names the
  stored lists once more after one; a list both lost and deleted by the upstream is no row then. The job `cran-remote-index`
  (`formatdata/cran/remote_index.go`, wired in `internal/app/wire_cran_remote.go`) runs `FillIndex` through the remote's background
  upstream; it coalesces per repository. An offline remote (`NameQuery.Offline`, architecture.md Q-ARCH-1470) queues none: it serves the
  names its stored lists have.
- **The mirror** (`mirror.go`) offers `names` alone; its plan reads the index through the pass's `u.Document`, so the mirror's fetch is
  the engine's own document fetch, cached as the remote's.

## The virtual

```mermaid
flowchart TB
  list["GET &lt;dir&gt;/PACKAGES[.gz|.rds] or Meta/archive.rds"] --> plan["Resolver.Plan: the members the caller reads,<br/>tier, position, MayFill"]
  plan --> parts["a part per member: a local's rows (renderIndex);<br/>a remote's served index; storedIndex without fill"]
  parts --> key["key: members, states (revision, document), fill rights,<br/>delivery, the caller's reads (keptKey); Renditions().Load"]
  key -->|hit| re["unpack: each recorded KeepsPackage asked again"]
  key -->|miss| choose["choose: per name the first part that lists it,<br/>KeepsPackage asked once per name and member"]
  choose --> show["ReadScope per member after the choice"]
  show --> out["mergedIndex · mergedArchive → pack, kept"]
  file["GET a package file, Archive/ or a Path"] --> fplan["Plan of the file's path"]
  fplan --> lb["listedBy: the member whose index lists the name, first"]
  lb --> walk["serveMemberFile per member: a miss or a failure goes on;<br/>Quader-Resolved-From"]
  put["PUT below the virtual"] --> dt["the dispatcher → the deploy target, 405 without one"]
```

- **The core merges nothing.** `virtualAdapter` declares `FirstMatch`, and `Merge` refuses: the index's handlers ask the resolver
  themselves (`newMerge`, `members`), as Conda's and RubyGems' do. `handleIndex`, `handleArchiveIndex`, `handleFile`, `handleNested` and
  `handleArchived` send the class `virtual` to [virtual_serve.go](../../internal/formats/cran/virtual_serve.go) and
  [virtual_file.go](../../internal/formats/cran/virtual_file.go).
- **A restricted member** (a remote the caller may not fill) is read through `CacheView`: its stored index and what it stores, never an
  upstream request (`storedIndex`, Q-CRAN-81). Its file is read from the cache with the member's own request.
- **A kept merge** carries its claim decisions (`pack`); a hit asks each again and renders anew when one changed (Q-CRAN-84). A partial
  merge or one a caller's read narrows is not kept.
- **`PACKAGES.rds` alone needs a matrix.** `index.rds` holds the members' union to 256 names and 8,000,000 cells and charges it before a
  cell is built; past a bound that form is a `502`, the text forms are written from the records (Q-CRAN-123).
- **An upload below the virtual** is shadow-checked by the remote member's `ServesName` over its stored package lists
  ([above](#the-connection-test-the-shadowing-check-and-the-mirror)).

## Setup, guide and pages

| Piece | Where | Rule |
|---|---|---|
| Clients | `clients` of [setup.go](../../internal/formats/cran/setup.go) | three tabs: R, renv, pak; each names the repository `CRAN` in an `.Rprofile` (R-CRAN-023), by its URL without the trailing slash: remotes joins the repository and `/src/contrib/Meta/archive.rds` itself, and Quader answers an empty segment `400`; pak's `pkg.cran_metadata_url` keeps the slash, as pkgcache joins it without one (Q-CRAN-95) |
| Token | the snippet `<client>.configure.netrc` | a line for `~/.netrc` by `printf`, only for a private repository with a credential; R 4.6, renv with `RENV_DOWNLOAD_METHOD=libcurl` and pak read it (Q-CRAN-90) |
| Install | `<client>.install`, `<client>.remote.install` | a shell command `Rscript -e '…'`; R by `remotes::install_version`, the one call that takes a version (Q-CRAN-91); renv by `renv::install`, pak by `pak::pkg_install` |
| Upload | `<client>.curl.publish` | `curl -T` below `src/contrib/` with the token of `~/.netrc` |
| Guide | [guide.go](../../internal/formats/cran/guide.go), [guide/](../../internal/formats/cran/guide) | ten sections; the CI lines use `bundlehost`, the API's `hostname` is no guide function |
| The page's facts | [cran-facts.ts](../../web/src/app/views/packages/cran-facts.ts) | the metadata of `Describe` to Package details, Requires, links, the five fields (a base package marked "part of R", not linked) and the table Files by platform; MD5 and SHA-256 are details (R-UI-283) |
| Current, Archived | `cranVersionMark`, [package-detail-view.html](../../web/src/app/views/packages/package-detail-view.html) | by the version's `state`: `ViewCurrent` of [view.go](../../internal/formats/cran/view.go) answers each remote's current entry from the index it stores, `fillCurrent` of [current.go](../../internal/packages/view/current.go) adds the local repositories' highest and derives current, archived or none from the copies (Q-CRAN-120) |

## A package file through the leaves

```mermaid
flowchart LR
  f["package file<br/>pkgfile.Read"] --> d["DESCRIPTION bytes<br/>at most 1 MiB"]
  f --> s["SHA256, MD5<br/>held to the members"]
  d --> p["dcf.Parse<br/>KeepWhite: DescriptionKeepWhite()"]
  p --> r["dcf.Record<br/>fields as R reads them"]
  r --> v["version.Parse(Version)<br/>version.ValidName(Package)"]
  r --> dep["version.ParseDependencies<br/>Depends, Imports, LinkingTo, …"]
  r --> w["dcf.Writer<br/>an index's records"]
  w --> o["PACKAGES<br/>R reads back every field"]
```

| R's rule | What the leaf does |
|---|---|
| CR and CRLF end a line; CR CR is two | `crReader` maps them as `Rconn_fgetc` does |
| `#` at the start of a line is a comment | skipped, also inside a value |
| a folded continuation line loses its blanks; " ." is an empty line before the next line | the same; a " ." that ends a field is refused |
| `keep.white` fields keep their lines whole | `Options.KeepWhite`; `DescriptionKeepWhite()` is R's list |
| a repeated field keeps the last value | refused (Q-CRAN-3) |
| any bytes before `:` name a field | 1 to 128 bytes of printable ASCII without `:` |
| `1.0-2` = `1.0.2`, `1.2` = `1.2.0` | `Compare` part by part, missing parts 0; `SortKey` drops trailing zero parts |

## The files

| File | Responsibility |
|---|---|
| [dcf/dcf.go](../../internal/formats/cran/dcf/dcf.go) | `Reader` and `Parse`: R's DCF with the bounds of R-DEB-034 (512 fields, 1 MiB a field) and 1 MiB a DESCRIPTION; `*Error` names the line and the field |
| [dcf/render.go](../../internal/formats/cran/dcf/render.go) | `Record.Check`, `Append`, `Bytes` and `Writer`: continuation lines of one space, " ." for an empty line, a blank line between records |
| [version/version.go](../../internal/formats/cran/version/version.go) | `ValidName`, `Parse`, `Compare`, `Canonical` (as R prints a version), `SortKey` for `versionkey` |
| [version/deps.go](../../internal/formats/cran/version/deps.go) | `ParseDependencies`, `Condition.Holds` for the six operators, `Holds` over a name's conditions (Q-CRAN-39) |
| [rds](../../internal/formats/cran/rds) | R's serialization: Encode/Write of a Matrix (PACKAGES.rds) and an Archive (Meta/archive.rds) as R 4.6.2 writes them, gzip when served; Read, the strict reader (versions 2 and 3; gzip, bzip2, xz or none; Limits of 256 MiB, 12,000,000 nodes, depth 16); [ReadArchive](../../internal/formats/cran/rds/archive.go), an upstream's archive frame by frame, at most 1,000,000 files and 64 MiB of paths and names, charged as it is built (Q-CRAN-121) |
| [pkgfile/pkgfile.go](../../internal/formats/cran/pkgfile/pkgfile.go) | `Read`, `ReadTar` (a stream), `ReadZip` (a spool): the one top directory, the members digested, `Package` (with `Src`); `ArchiveOf` by the extension, `Sniff` by the first bytes; `*Error` with its `Rule` and `Member` |
| [pkgfile/built.go](../../internal/formats/cran/pkgfile/built.go) | `ParseBuilt`: R's version, platform, date and OS type; `Minor` is the binary tree's `<x.y>` |
| [pkgfile/encoding.go](../../internal/formats/cran/pkgfile/encoding.go) | the DESCRIPTION's values to UTF-8 from UTF-8, latin1 (as Windows-1252) and latin2 (Q-CRAN-47) |
| [pkgfile/sha256.go](../../internal/formats/cran/pkgfile/sha256.go) | `SHA256` and `MD5` held to the members as R's `checkSHA256sums` and `checkMD5sums` (Q-CRAN-46) |
| [format.go](../../internal/formats/cran/format.go) | the descriptor, `IngestOptions`, `Inspect` (the kit's hostile inputs), the name rule of patterns |
| [paths.go](../../internal/formats/cran/paths.go) | the grammar of R-CRAN-002: `parsePath` gives a file, an index, `Meta/archive.rds`, an archived file or a nested path; `contribDir` |
| [routes.go](../../internal/formats/cran/routes.go) | the routes, `Match`, `Classify`; the file's `GET` from the store |
| [index.go](../../internal/formats/cran/index.go) | `handleIndex` and `serveList`; `list.serve`, the one answer of a local's and a remote's list: the rendition's key, `ETag`, `304`, `Cache-Control` (`cacheControl`, a virtual's list too: a shared cache keeps the whole list a caller without a credential gets, Q-PUB-59100); a list made for one request is named by its bytes and states no time (Q-EP-34700) |
| [delete.go](../../internal/formats/cran/delete.go) | `LockRemoval`, `LockPackages`, `OnItemsRemoved` (rows, the version settled, revisions) and `OnItemsRestored` |
| [copy.go](../../internal/formats/cran/copy.go) | `OnItemsCopied`: a version copied or moved into a local, each file decided as its upload (Q-CRAN-63) |
| [screen.go](../../internal/formats/cran/screen.go) | `ScreenPublish`: the screen's upload goes below `/files/` |
| [render.go](../../internal/formats/cran/render.go) | `renderIndex`: the newest file per name, an entry's fields as `write_PACKAGES` writes them, the three forms |
| [archive.go](../../internal/formats/cran/archive.go) | `Meta/archive.rds` from the older files of `src/contrib/`; `Archive/<pkg>/<file>` served from the file's own item |
| [filter.go](../../internal/formats/cran/filter.go) | `listView`: the caller's read scope as a filter of names with its read set (`callerView`), the challenge for a caller who reads none; `filesView`: an endpoint's exposure as a filter of files |
| [dependencies.go](../../internal/formats/cran/dependencies.go), [cleanup.go](../../internal/formats/cran/cleanup.go) | `RangeHolds` over R's conditions; `VersionLine` |
| [exposure.go](../../internal/formats/cran/exposure.go), [advisories.go](../../internal/formats/cran/advisories.go) | the exposure's dimensions and range; OSV's `CRAN` |
| [version/range.go](../../internal/formats/cran/version/range.go), [version/uses.go](../../internal/formats/cran/version/uses.go), [version/base.go](../../internal/formats/cran/version/base.go) | a range, a field's packages once each, the 14 base packages |
| [upload.go](../../internal/formats/cran/upload.go) | `handlePut` and `RawDeploy`: the spool, the read, the checks, the commit; the once-rule (`admit`) |
| [place.go](../../internal/formats/cran/place.go) | where a file belongs: its kind, its name and version, `Built` against the directory (Q-CRAN-14), the sentence of the right path |
| [hooks.go](../../internal/formats/cran/hooks.go) | `OnCommit`: the name's row, the directory's revision, the version joined or made (`linkVersion`, shared with the copy), the claim, the file's row |
| [errors.go](../../internal/formats/cran/errors.go) | the line `<code>: <sentence>`, the challenge, every refusal's sentence (Q-CRAN-51) |
| [store.go](../../internal/formats/cran/store.go), [rows/](../../internal/formats/cran/rows/rows.go) | the data port and its row types (leaf) |
| [view.go](../../internal/formats/cran/view.go), [bastion.go](../../internal/formats/cran/bastion.go) | R's order for the screens, a version's facts and files, the search; the Bastion's shape `text` |
| [signatures.go](../../internal/formats/cran/signatures.go) | the package signature: `Detect`, `Gate`, `AttestationSubjects` (R-CRAN-027) |
| [crantest/](../../internal/formats/cran/crantest/crantest.go) | package files of each kind built in a test, a few hundred bytes; with `src/`, signed sums or a file changed after them |
| [cran-api.ts](../../web/src/app/api/cran-api.ts), [cran-upload-dialog.ts](../../web/src/app/features/repositories/content/cran-upload-dialog.ts) | the screen's upload: `readCranFacts` reads `DESCRIPTION`, `cranPath` proposes the path, the dialog **Upload R package** (render `repository-cran-upload`) |
| [formatdata/cran/store.go](../../internal/formatdata/cran/store.go) | the port on PostgreSQL: the queries of `queries/cran.sql`, the name folded in Go, the published event |
| [remote.go](../../internal/formats/cran/remote.go) | the remote's facts (probe path, digests, `ChecksumAlwaysVerified`, probes, download unit, presets) and the `RemoteAdapter`: the request, the document bound, `Rewrite`, `BeforeArtifact` and `fetchFor`, the versions listed |
| [upstream.go](../../internal/formats/cran/upstream.go) | `readUpstreamIndex` within its bounds (Q-CRAN-68), the entry's checks (`Path`, `File`, query), `archive.rds` through `rds.ReadArchive`, the keys and weights of the kept readings |
| [served.go](../../internal/formats/cran/served.go) | a remote's index (`servedIndex`, `heldFiles`), its `archive.rds` (`joinedArchive`) and its files |
| [fill.go](../../internal/formats/cran/fill.go) | `InspectFill` (the DESCRIPTION against the path, 502) and `commitFill` (the row at its directory, the version joined) |
| [catalogue.go](../../internal/formats/cran/catalogue.go) | the catalogue: `CatalogueCaps`, `Search` (`rankNames`), `Package`, `VersionProbe` over the kept lists |
| [probe_hint.go](../../internal/formats/cran/probe_hint.go) | the connection test: `ProbeHint` and the own stages `index` and `file` (`ProbeStager`) |
| [names.go](../../internal/formats/cran/names.go) | the shadowing check (`ServesName` over the stored package lists) and `FillIndex`, the job's work |
| [mirror.go](../../internal/formats/cran/mirror.go) | the mirror: `MirrorNames` (literal names) and `MirrorPlan` over the upstream's source index |
| [formatdata/cran/remote_index.go](../../internal/formatdata/cran/remote_index.go) | the job `cran-remote-index`, `RemoteIndexes`, `OpenDocument`, `QueueIndexFill` |
| [presets.go](../../internal/formats/cran/presets.go) | the CRAN cloud mirror and Bioconductor's three repositories at 3.24 |
| [formatdata/cran/remote_purge.go](../../internal/formatdata/cran/remote_purge.go), [backup/fixup/cran.go](../../internal/backup/fixup/cran.go) | the purger `cran-remote` of a restore: every CRAN remote's items through the storage delete path, its cache rows |
| [virtual.go](../../internal/formats/cran/virtual.go) | the class `virtual`: the `VirtualAdapter`, the choice per name (`choose`), the merged index and `archive.rds`, a restricted member's part (`storedIndex`) |
| [virtual_serve.go](../../internal/formats/cran/virtual_serve.go) | a virtual's lists: the members and their states, each member's part, the caller's reads of them (`vreads`), the key, the kept merge with its claim decisions, the answer |
| [virtual_file.go](../../internal/formats/cran/virtual_file.go) | a virtual's package file: the member that lists the name first, then the others; `Quader-Resolved-From` |
| [test/cranstub](../../test/cranstub/stub.go) | the counting stub on `test/stubkit`: a repository root with its index in two forms, `archive.rds`, files with `MD5sum` or `SHA256`, files served by a redirect to its second host `files.cran.localhost`, the faults a test sets |
| [formatdata/cran/facts.go](../../internal/formatdata/cran/facts.go) | the view's rows (`queries/cran_view.sql`), the dependency rows, `DependencySource` |

`dcf` and `version` import `versionkey` and the standard library; `rds` imports `errs` and `untrusted` (the bounded xz reader);
`pkgfile` imports `errs`, `untrusted`, `dcf`, `version` and `x/text`'s charmap. All are leaves (`internal/archtest/layers.go`).

## A package file through `pkgfile`

| Rule | Refused when | `Rule` |
|---|---|---|
| the archive | it does not read: a damaged stream, a link, an extension header, a name used twice, a second spelling of `<pkg>/DESCRIPTION`, data after its end | `RuleArchive` |
| the bounds | 100,000 members, 2 GiB inflated; DESCRIPTION 1 MiB, `SHA256` and `MD5` 16 MiB each, `SHA256.sig` 64 KiB | `RuleBound` (413) |
| the layout | a member outside the one top directory, a name not clean or with a backslash, no `<pkg>/DESCRIPTION`, `Package` not the top directory | `RuleLayout` |
| the DESCRIPTION | R's DCF refuses it (Q-CRAN-38); `Package` or `Version` missing or not R's | `RuleDescription` |
| the encoding | another `Encoding`, a byte that is no character of it, a C1 control character | `RuleEncoding` |
| `Built` | not four parts, R's version, a platform triplet and `unix` or `windows`; a binary-only archive without it | `RuleBuilt` |
| the sums | a line not R's, a member missing, another size or sum, a file `SHA256` leaves out, `SHA256.sig` without `SHA256` | `RuleSums` |

Every rule but the bounds is a `422` for the upload (R-CRAN-007); the member's name is in `Error.Member`. The end of the context and a
failure of the source pass through unwrapped.

## The tables

Migration `00327_cran.sql` (formats/cran.md R-CRAN-008):

| Table | A row is | Kept for |
|---|---|---|
| `cran_files` | a stored package file: its directory, name, version and the version as R orders it (`version_canon`), SHA-256, MD5, size, `Built`, the DESCRIPTION's fields as JSON, its state (`live`, `trashed`; removed with a delete for good) | the once-rule per directory, the indexes (`CranDirectoryFiles` joins the items that are not trashed), a version's live and trashed files (`CranVersionCounts`), a copy's source (`CranFileByItem`) |
| `cran_names` | a name in lower case and its one spelling, per repository | one spelling per name (Q-CRAN-50); locked by the commit |
| `cran_directories` | a contrib directory's revision, raised by each commit, removal and restore in it; a remote's fill raises it too, though the migration's comment names the local alone | the rendered lists' cache key (Q-CRAN-7, Q-CRAN-58) |

## Tests

| Tier | Where | Data |
|---|---|---|
| Unit, `cran/dcf` | `TestR_CRAN_004_*`: the 29 cases of `testdata/cases/` against R's `read.dcf` in both modes, Parse's one record, the bounds by declared sizes, each refusal with its line. `TestR_CRAN_005_*`: the renderer's bytes R read back (`cases/rendered.dcf`), every case's records read back, each refusal, the writer | cases of a few hundred bytes; the bounds as strings of 1 MiB built in the test |
| Unit, `cran/version` | `TestR_CRAN_003_*`: R's answers for 25 versions, 22 pairs with all six operators, 14 names and 10 dependency fields; the keys' order; each refusal with its entry and byte | `testdata/*.txt`, under 3 KB |
| Unit and fuzz, `cran/rds` | `TestR_CRAN_005_MatrixRDS`, `TestR_CRAN_009_ArchiveRDS`, `TestR_CRAN_018_StrictReader`, `TestR_CRAN_018_AnArchiveIsReadFrameByFrame`, `FuzzR_CRAN_018_StrictReader`; about 0.3 s | `testdata/*.rds`, 64 to 1,133 bytes; a stream of 100 frames, 20 KB |
| Kit and unit, `cran` | `TestR_CRAN_001_Conformance` (the kit, a source and a Windows package as hostile inputs), `FuzzR_ARCH_028_Match`, `TestR_CRAN_002_Paths`, `TestR_CRAN_002_FileNames`, `TestR_CRAN_007_Sentences`, `TestR_CRAN_006_Challenge` | package files under 1 KB built in the test |
| Unit, `cran` | `TestR_CRAN_005_ThreeForms`: the three forms of a source, a macOS and an empty directory, the `.rds` byte for byte against R's `write_PACKAGES`, a latin1 DESCRIPTION, the filter; `TestR_CRAN_009_ArchiveFromRows`; about 0.35 s | `testdata/*.tar.gz`, `*.tgz`, `index-*.rds`, 206 to 1,168 bytes |
| Integration, `cranlocal` | `TestR_CRAN_002_R_CRAN_006_To_R_CRAN_012_ALocalRepository`: the credentials, each kind of upload, each refusal with nothing stored, the once-rule, the paths that are no route | about forty requests, packages under 1 KB |
| Unit, `cran` | `TestR_CRAN_005_NeedsCompilationDerived`; the kit's check 9 with a delete, a trash and a restore, check 18 with a signed package and the gate's classes, check 31 | package files under 1 KB built in the test |
| Unit, `signatures/scheme/openpgp` | `TestR_CRAN_027_Signature`: each archive signed by a key made in the test, a file changed after the signing, hidden files added, no key, no package, the bound; about 0.02 s | packages of a few hundred bytes |
| Integration, `cranlocal` | `TestR_CRAN_013_R_CRAN_014_TheScreensUploadDeleteRestoreCopyAndMove`: the screen's upload of each kind at its proposed path, a wrong R version, delete and restore, a delete for good, a copy, a refused copy, a move; about 1.5 s after the stack's start | about forty requests, packages under 1 KB |
| Unit, `web` | `cran-api.spec.ts`: the DESCRIPTION of each archive, `Built`, the paths proposed and refused; `cran-upload-dialog.spec.ts`: a source and a binary to their paths, a file that is no package, a refusal; about 0.3 s | packages of a few hundred bytes built in the test |
| Integration, `cranlocal` | `TestR_CRAN_005_R_CRAN_008_R_CRAN_009_TheLocalsReads`: the forms byte for byte, `304` and `HEAD`, a hidden name, an empty Windows directory, three versions and a delete, a second replica; about 1.9 s | four packages under 1 KB |
| Unit, `cran` | `TestR_CRAN_016_ServedIndex`: CRAN's excerpt with its 15 `Path` entries, R-universe's `Path` query removed, pak's `File` dropped, a held entry appended, the three forms alike; `TestR_CRAN_019_SearchNamesTheSpelledNameFirst`; `TestR_REPO_065_WhatAProbeOfCRANIs`; the kit's remote, catalogue and delivery fixtures | `testdata/cran-packages-excerpt`, 11,661 bytes; entries built in the test |
| Unit, `test/cranstub` | `TestR_CRAN_015_TheCountingStubServesARepository` | entries and files under 1 KB |
| Integration, `cranremote` | `TestR_CRAN_015_ARemoteServesAnUpstreamRepository`: the three forms from one fetch, `304`, `PACKAGES` after a `404`, an absence remembered, a broken index, a file once with MD5, a wrong MD5 and SHA256, `Archive/` and a `Path` stored at their directory, a binary, `archive.rds` joined, empty and moving, a reader who may not fill (`fillCase`), the purge; about 4.8 s after the stack's start | the stub's two names, one archived version, one binary; files under 1 KB |
| Unit, `cran`, `cran/version`, `formatdata/cran` | `TestR_CRAN_025_*`: ranges and uses, a version's facts and content key, the dependencies of the five fields, the 14 advisories of OSV's `CRAN/all.zip`; the kit's ranges, lines and exposure in `TestR_CRAN_001_Conformance`; about 0.1 s | `testdata/osv/all.zip`, 11,944 bytes |
| Integration, `cranlocal` | `TestR_CRAN_025_R_CRAN_026_AdvisoriesFactsDependenciesAndAnEndpoint`: `RSEC-2023-0` from the test source, the version page, the search, dependents, an endpoint's rule `< 2.0` on a second replica; about 5 s | four packages under 1 KB |
| Unit, `cran` | `TestR_CRAN_020_TheMergeTakesEachNameFromOneMember`: a local, a remote with a `Path` entry, a failed and a restricted member, a claim, a hidden name, `archive.rds` by the same choice; about 0.01 s; the kit's check 35 holds a virtual's index over a local member to an endpoint's rule (`exposedVirtual`) | entries built in the test; two source packages of a few hundred bytes |
| Unit, `cran` | `TestR_CRAN_015_EveryReadOfAnUpstreamsListIsCharged`, `TestR_CRAN_015_RemotesOfOneContentShareItsReading`, `TestR_CRAN_015_AKeptReadingWeighsItsBytes`, `TestR_CRAN_020_AUnionPastTheMatrixsBoundIsRefusedInItsRDSAlone`; about 0.02 s | lists under 1 KB |
| Integration, `cranvirtual` | `TestR_CRAN_020_AVirtualRepositoryMergesItsMembers`: uploads through the virtual to its deploy target, the index per name from one member with `304`, files from the listing member, a held and a claimed name never asked of the stub, `archive.rds` and `Archive/` by the same choice, a claim set after the merge was kept, a reader without fill, no deploy target; about 4 s with the stack's start | the stub's five names, one archived version; files under 1 KB |
| Unit, `cran` | `TestR_CRAN_019_TheHintsNameAMistypedAddress`, `…_TheIndexStageCountsTheEntries`, `…_TheFileStageHoldsTheFileToItsSum`, `…_TheRegistrationCarriesThePresetsAndTheTest`, `…_TheShadowingCheckReadsTheSourceIndex`, `…_TheShadowingCheckReadsEveryStoredList`, `…_TheMirrorFetchesTheNamedSourcePackages`; about 0.04 s together | indexes of a few entries and files of a few hundred bytes built in the test; 64 MiB of zeros hashed in chunks of 1 MiB for the file bound |
| Integration, `cranremote` | `catalogueCases` of `catalogue_test.go` in the same installation: a mirror pass, the shadowing check of a name a stored list of built packages has and with the job's fill, a lost list stored again by the job, the connection test over a second host and a tampered file, a file a redirect serves from the second host; 0.32 s | four roots of the stub, one or two packages each, under 1 KB |
| Unit, `cran` | `TestR_CRAN_023_Snippets`: every class, a private and a public repository and the credential mode `none`, the token only on the `printf` line, an install with a version; `TestR_CRAN_023_TheGuideGivesACIJobItsLines`; under 0.01 s; the kit's check 8 renders every snippet and guide section | strings only |
| Unit, `web` | `cran-facts.spec.ts`: a version's details, Requires, links, paragraphs, the five fields with a base package and an unreadable field, the files by platform, the MD5, Current and Archived; about 0.01 s | one metadata object written in the test |
| Unit, `cran/pkgfile` | `TestR_CRAN_004_*`: each kind built in the test, the three files of R's own tools, the encodings, every refusal with its rule and member, `Built`; `FuzzR_CRAN_004_ReadTar` and `FuzzR_CRAN_004_ReadZip` | archives under 2 KB built in the test; `testdata/real/`, 13 KB |
| Unit, `test/cranstub` | `TestR_CRAN_028_TheE2EStubServesItsPackageOnAnyHost`: the e2e stub's file and index entry under the name of its Service | one source package of a few hundred bytes |
| e2e | [test/e2e/cran_test.go](../../test/e2e/cran_test.go): R 4.6.2 with renv, remotes and pak in their pod against a virtual over a local and a remote of the stub in the cluster ([e2e.md](e2e.md#the-cran-tests)) | two source packages of a few hundred bytes, two versions of one |

To renew R's answers after an R release, raise the image in the `testdata/make.R` files and run them as their header says; a changed line of
`answers.txt` is a change of R's rules to read before the leaf follows it. The `.rds` fixtures are written once by `rds/testdata/make.R` in
`r-base@sha256:f5160a35…` without network, and no test runs R; a re-run changes the MD5sum and ctime literals in `rds_test.go`.
`pkgfile/testdata/make.sh` builds `tinydep` (and the `tinyhello` it imports) from `testdata/src/` with `R CMD build --md5 --sha256` and
`R CMD INSTALL --build`, the second time with `R_PLATFORM_PKGTYPE=linux.binary.trixie-arm64`, in the same image with `--network none`.
`cran/testdata/make.R` writes the index fixtures: three source packages and two macOS binaries, `write_PACKAGES` of each directory, and
the empty matrix; a re-run changes the tarballs' digests and so the `.rds` files.
