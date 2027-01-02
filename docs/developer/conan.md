# The Conan format

Status: the classes `local`, `remote` and `virtual` are built (packages CONAN-1 to CONAN-11 of
[conan-plan.md](../projektplan/plans/conan-plan.md)): the uploads, the reads, the deletes with the trash can, copy and move; another Conan
remote's answers and files, the copy out of it, its connection test, its catalogue and its mirror; the merge of both behind one URL; what a
version's page knows (the recipe's facts, the revisions with their binaries by configuration, the unfinished uploads, the dependencies, the
deprecation), the client setup with its guide, the cleanup's version lines, the exposure on an endpoint and the e2e set `conan`. The requirements are in [spec/formats/conan.md](../spec/formats/conan.md).

Three facts to have in your head first:

- **A revision is complete when its manifest is accepted.** `conan upload` sends `conanmanifest.txt` last; every file before it is
  *pending*: stored as an item without a version, served on no path (`ServeCheck`), listed nowhere.
- **One table holds both kinds of revision.** A recipe revision is a row with an empty package ID, a package revision one with it. A binary
  has no row (Q-CONAN-44).
- **Complete is not held.** `rows.Revision.Held` says that the row is complete *and* its manifest is a live item. A row stays complete with
  its time while its files lie in the trash: a restore makes it held again, an upload completes it anew with a new time (Q-CONAN-53). Every
  read answers from held revisions, and a binary needs its held recipe revision too.

## The write path

```mermaid
flowchart TB
  put["PUT v2/conans/…/files/&lt;file&gt;"] --> nu["upload.go newUpload<br/>paths.go locate, the file's name"]
  nu --> ad["admit<br/>recipe there, ownership, shadowing"]
  ad --> sp["Spool, X-Checksum-Sha1"] --> so{"storeOnce<br/>the revision"}
  so -- "held" --> ag["again<br/>same bytes 201, metadata/, else 400"]
  so -- "pending, a file" --> cp["hooks.go commitPending<br/>TakeRevision, PutFile"]
  so -- "pending, the manifest" --> co["complete.go<br/>manifest, conanfile.py or conaninfo.txt,<br/>each archive against the manifest"]
  co --> cr["hooks.go commitRevision<br/>package and revision locked,<br/>sameFiles, else errMoved"]
  cr -- "errMoved, at most 3 rounds" --> so
  cr --> jv["joinVersion<br/>version, lead file, auto claim,<br/>package.published"]
  cp --> rows[("conan_revisions<br/>conan_files")]
  jv --> rows
```

The checks read the pending files before the transaction, which can take seconds for a large archive; the transaction then only compares
the SHA-256 of the revision's files with the ones that were checked.

## The read path

```mermaid
flowchart LR
  ref["latest, revisions, files, search<br/>of a reference"] --> rr["filter.go readReference<br/>Authorize, then the endpoint's view"]
  rr --> port[("store.go<br/>Revisions, Files, Binaries")] --> an["answers.go render…"]
  q["v2/conans/search?q="] --> ra["filter.go readAccess<br/>all, some or no names"]
  ra --> pg[("References<br/>2,000 a page")] --> pm["refs.Pattern.Match"] --> rd["filter.go readable"] --> sr["renderReferences"]
  rd -- "next page" --> pg
  an --> wj["writeJSON<br/>ETag, 304"]
  sr --> wj
  f["GET …/files/&lt;file&gt;"] --> dl["download.go<br/>the stored item"]
```

| Question | Answer |
|---|---|
| What is "latest"? | The newest `revised_at`; of two with one time the revision whose text is later. `latest` and `revisions` share the statement |
| Who filters a list? | `readable` alone: the endpoint's exposure and delivery view, then the caller's grant on the reference's `…/latest` path. A new list calls it |
| What bounds an answer? | 10,000 references (Q-CONAN-18); of a binary search a body of 16 MiB, which is also what a remote reads of one (`maxSearchBytes`, Q-CONAN-46). Beyond it `400 conan_search_too_large` |
| What may a client keep? | A file of a revision for ever (`immutable`), a `metadata/` file and every JSON answer only by asking again |

`ConanReferences` walks the index from one reference to the next, so a search costs the references it passes, not their binaries. The walk
starts at the pattern's literal prefix (`Pattern.Names`), handed in as the pair it starts after. Measured on 2026-12-20 with 11,000
references of 21 revisions each: `q=<name>/*`, which every version range asks, reads 158 buffers in 0.2 ms; a page of 2,000 takes
25 ms.

## The remote path

```mermaid
flowchart TB
  j["latest, revisions, files, search<br/>of a reference"] --> hd["documents.go handleDocument"] --> md["the engine's Metadata<br/>300 s, absences too"]
  md --> pf["PrepareFill, readAnswer<br/>4 MiB, a binary search 16 MiB,<br/>100,000 entries, else 502"] --> wh["withHeld<br/>what the remote holds"] --> rn["answers.go render…"]
  f["GET …/files/&lt;file&gt;"] --> ba["fill.go BeforeArtifact<br/>latest, else revisions, names the revision;<br/>the manifest first: stored,<br/>or held by the request<br/>(passed_manifest.go)"]
  ba --> fe["one fetch<br/>X-Checksum-Sha256 as it passes"] --> ins["InspectFill<br/>the file against the manifest"] --> cf["commitFill<br/>conan_revisions, conan_files,<br/>the version"]
  q["v2/conans/search?q="] --> su["query.go searchUpstream<br/>a query kept 60 s, the held ones added"]
```

The remote's other questions go to the upstream's ping and recipe search, each once per call:

| Who asks | What | Read by |
|---|---|---|
| The connection test | `v1/ping`: a web page, no `X-Conan-Server-Capabilities`, no `revisions` fail with a hint; the capabilities are the stage's fact | `probe_hint.go` |
| The tab Upstream's search | `search?q=*<text>*`: each name once with its newest version, the text's own name first, the first 100 names | `catalogue.go Search` |
| The lookup | `search?q=<name>/*`, after `ReadLookup` read a reference, a command or a conan.io page as the name | `catalogue.go Package`, `catalogue_read.go` |
| The shadowing check | `v2/conans/search/<name>`, which `UpstreamRequest` sends as `search?q=<name>/*`; served only for a reference of the name | `shadow.go` |
| A mirror pass | `search?q=<name>/*`, then per kept version `latest` and the newest revision's `files`; every recipe file | `mirror.go` |
| A download ahead | the probe's revision's `files`; every recipe file, as the mirror | `remote.go ProbeContent` |

| Question | Answer |
|---|---|
| Which bytes of the upstream reach a client? | A revision's files and `metadata/` files. Every JSON answer is parsed and rendered anew by the local's renderers |
| When is a remote's revision complete? | When its manifest and its `conanfile.py` or `conaninfo.txt` are stored, in whatever order: `completeFetched`. The archives join it as they are fetched (H-4392) |
| What is its time? | The upstream's, read from the stored `latest` or `revisions` by the inspection (`storedListing`) and held by the commit (`holdAnswers`); it never changes after |
| Where do `conaninfo.txt` and a recipe's facts come from in the commit? | From `Inspection.Payload`: the blob cannot be read inside the transaction that stores it |
| What happens after the upstream's `404`? | The engine sets `RemoteDocument.GoneAt`; `handleDocument` then answers what is held, the old copy only where nothing is (Q-CONAN-51), and the version gets R-REPO-079's mark |
| Which revision does the upstream no longer list? | [upstream_revisions.go](../../internal/formats/conan/upstream_revisions.go): `OnFill` of a stored `revisions` marks the held ones it leaves out and clears the ones it names, `latest` clears its one; the 404 of `latest` or `revisions` marks every revision of its level, of a revision's `files` that one (`RevisionsDeleted`). The commit of a file marks its revision where the stored `revisions` leaves it out and `latest` names another (`TakeFetched`, Q-REPO-131280). The version is marked only while no revision is listed (Q-CONAN-78) |
| What is stored unchecked? | An archive past the bounds of the check, with the property `conan.unchecked` (Q-CONAN-49). `pastBounds` looks at the cause the archive check wraps. The version's page marks it (Q-CONAN-66) |

After a restore from a backup without the remote caches, the purger `conan-remote`
([fixup/conan.go](../../internal/backup/fixup/conan.go)) empties every Conan remote; its files are fetched again.

### The client against ConanCenter

Run once on 2026-12-20 with Conan 2.35.0 over a remote of `https://center2.conan.io/` on a developer machine, `zlib/1.3.1` and
`bzip2/1.0.8` for Linux, gcc 13:

| Step | Requests to ConanCenter | Result |
|---|---|---|
| `conan search zlib`, `conan list zlib/1.3.1` | 2 | seven versions; the one |
| `conan list "zlib/1.3.1:*"` | 2 | the binaries with their settings |
| `conan install` of `libpng/1.6.44`, whose range `zlib/[>=1.2.11 <2]` resolved to `zlib/1.4` | 13 | recipes stored; ConanCenter holds no binary of `libpng` for that `zlib` |
| `conan install` of `zlib` and `bzip2`, writing a lockfile | 19 | 1.1 s, both binaries |
| the same with an empty client cache | 0 | from Quader's store |
| the same with the lockfile | 2, the `revisions` of both | from Quader's store |
| both again, `conan search` and `conan list` with the remote set to **Offline** | 0 | installed; the search and the list show what is stored |

### The catalogue against ConanCenter

Run once on 2026-12-20 through the remote adapter over a plain HTTPS client, one request each, no loop (the stack's own path is the
integration tier's):

| Call | Requests | Result |
|---|---|---|
| the connection test's ping, `https://center2.conan.io/v1/ping` | 1 | `200`, no body, the capabilities `complex_search, checksum_deploy, revisions, matrix_params`: no hint |
| the same of `https://conan.io/center/` | 1 (a `308` followed) | `404`, a web page of 10,317 bytes: `conan_web_page` |
| `Search` of `zlib` | 1 | 24 references, two names: `zlib` 1.4 first, then `zlib-ng` 2.3.3; 0.15 s |
| `ReadLookup` of `conan install --requires=zlib/1.3.1` and of `https://conan.io/center/recipes/zlib?version=1.3.1` | 0 | `zlib`, version `1.3.1` |
| `Package` of `zlib` | 1 | seven versions |
| `MirrorPlan` of `zlib` with one version kept, then its files | 3, then 4 | `zlib/1.4`: manifest, `conan_export.tgz`, `conan_sources.tgz`, `conanfile.py`, 4,856 bytes |
| a name ConanCenter lacks, `q=<name>/*` | 1 | `200` with `{"results":[]}`: the shadowing check reads the body (Q-CONAN-62) |

## The virtual path

```mermaid
flowchart TB
  j["latest, revisions, files, binary search<br/>of a reference"] --> mv["virtual_read.go mergedAnswer"] --> md["the engine's Metadata, Merge<br/>one part per member, cached by rev_seq"]
  md --> lp["virtual.go LocalDocument<br/>heldAnswer of a local member"]
  md --> rp["remotePart<br/>the upstream's answer joined with what is held;<br/>a restricted caller: what is held alone"]
  lp --> mg["Merge<br/>union per ID by rank, or the first part"]
  rp --> mg --> rn["answers.go render…"]
  f["GET …/files/&lt;file&gt;"] --> vf["virtualFile<br/>the engine's Artifact: local item,<br/>remote's stored file, a fetch"]
  q["v2/conans/search?q="] --> vs["virtualSearch<br/>each member as a member request,<br/>the search guard per name"]
  w["PUT, DELETE"] --> wt["writeTarget<br/>the deploy target, else 405"] --> up["upload.go, delete.go<br/>as on the local"]
```

| Question | Answer |
|---|---|
| Why is `latest` merged, not `FirstMatch`? | A remote member's part is the upstream's answer, which the merge joins with the revisions the remote holds and cuts to them for a caller who may not fill it; `FirstMatch` would pass the upstream's bytes (Q-CONAN-67). The first part answers |
| Which answers are a union? | A recipe's `revisions` and the binary search of a recipe revision; each entry from the member that ranks first: local, a remote's held revision, a remote's listed one. Every other answer is the first part's |
| What does the merge's cache key on? | The local members' `rev_seq` (`RevSeqs`): an upload to a local member drops the virtual's merged answers of the name |
| A file below `metadata/`? | `FirstMatch`: the first member that has the file (Q-CONAN-68) |
| A remote member whose upstream deleted the reference? | `goneUpstream` reads the member's `EntryState`: what it holds alone, its stored answer only where it holds nothing, as `handleDocument` answers on the remote (Q-CONAN-51) |
| A remote member's search? | Asked as the member's own request (`searchUpstream`), not asked for a pattern that spells a name kept away from it; one name, of a pattern (`KeepsName`) or a hit (`KeepsPackage`), is judged exactly (Q-CONAN-1190); one that cannot be asked leaves the answer partial |

### The client through a virtual repository

Run once on 2026-12-20 with Conan 2.35.0 on a developer machine against a virtual over a local repository (the deploy target) and a remote
whose upstream was a public local repository of the same installation, the remote ConanCenter removed; `tiny/1.0.0` uploaded to the
upstream, `acme-hello/1.0.0` through the virtual, both made by `conan new header_lib`:

| Step | Result |
|---|---|
| `conan upload "acme-hello/1.0.0" -r quader -c` | the recipe and its binary in the local member; the shadowing check let the administrator's token through |
| the client cache emptied, `conan install --requires=tiny/1.0.0 --requires=acme-hello/1.0.0 -r quader` | both recipes and binaries downloaded, `tiny` through the remote member |
| `conan list "*"`, `conan search "*"`, `conan list "<ref>#*:*"` | both references; each revision with its time and its binary |
| `conan remove "acme-hello/1.0.0" -r quader -c` | removed from the local member; `conan list` names `tiny` alone |
| `conan remove "tiny/1.0.0" -r quader -c` | `Recipe not found`: the deploy target does not hold it, and the remote member and its upstream still list it |

## What a version's page knows

```mermaid
flowchart LR
  up["an upload's or a fetch's<br/>conanfile.py"] --> rf["view.go recipeFacts<br/>recipe.Read, never run"] --> col[("conan_revisions.recipe<br/>JSON, recipe rows only")]
  col --> vv["ViewVersions<br/>newest held recipe revision"] --> de["view.go Describe<br/>summary, details, facts"]
  col --> rv["Revisions<br/>20, newest first"] --> de
  bi[("held binaries<br/>conaninfo")] --> vb["ViewBinaries per revision<br/>500, 4 MiB in all"] --> de
  pe[("pending rows")] --> vp["ViewPending<br/>10"] --> de
  col --> pd["PutDependencies<br/>after a revision completes or goes"] --> dep[("package_dependencies")]
  de --> ui["the version's page, tab Revisions<br/>conan-facts.ts"]
```

| Question | Answer |
|---|---|
| Whose facts does a version show? | Those of its newest held recipe revision (`ConanViewVersions`); an older revision's are read by nobody (R-CONAN-027) |
| When are the facts read? | Once, when the revision completes: `complete.go` for an upload, `Inspection.Payload` for a remote's fetch, as `conaninfo.txt`. A recipe the reader cannot read stores no facts and is accepted (Q-CONAN-41) |
| What names a binary? | `Configuration`: os, arch, compiler with its version, build type, the options that differ from the recipe's defaults (R-CONAN-026, Q-CONAN-31). The package ID and the package revision stand in its details |
| What does the tab Revisions list? | The members `revisions` (each recipe revision with its time and binaries), `pending` and `upstream` of `Describe`; `conanRevisionFiles` of [conan-facts.ts](../../web/src/app/views/packages/conan-facts.ts) cuts each stored path into the revision, the binary and the file's name, so no hash names a file (Q-CONAN-72) |
| Where is an unfinished upload deleted? | In its folder among the repository's files, which its line on the tab links (Q-CONAN-73) |
| How does the tab delete a revision or a binary? | [conan-delete-act.ts](../../web/src/app/features/packages/conan-delete-act.ts) at the place `CONAN_DELETE_ACT` of [acts.ts](../../web/src/app/views/acts.ts): the files' delete of the part's folder (`conanPartPath`), for a holder of `delete` in the one local repository that holds the version (Q-CONAN-76, H-4695) |
| Where does a revision's signature show? | In the column **Signature** of its row: the state of its `conanmanifest.txt` (`conanRecipeManifest`, `conanBinaryManifest`), the plugin's method and provider from the version's signatures ([conan-signature-mark.ts](../../web/src/app/views/packages/conan-signature-mark.ts), Q-CONAN-77) |
| What do the dependencies hold? | Every requirement of the facts with its kind (`requires`, `build_requires`, `tool_requires`, `test_requires`); `RangeHolds` reads its range with Conan's own reader (`refs.Holds`) |
| Which versions are deprecated? | Those whose newest recipe sets `deprecated`; `Find` searches the description and the topics the same way |
| How are downloads counted? | `FetchLeadName`: every recipe revision's `conanfile.py` (Q-CONAN-42, Q-ARCH-1407) |
| What is a version's line? | `VersionLine` in [cleanup.go](../../internal/formats/conan/cleanup.go): the first three numbers, the user and channel the line (Q-CONAN-65) |
| Which revisions does a cleanup rule keep? | With `keepNewestRevisions` the newest N of each version: the engine reads `conan_revisions` itself ([revisions.go](../../internal/cleanup/revisions.go), Q-CONAN-10510), the format has no part in it |
| What does an endpoint filter? | `exposure.go`: names, versions and a range over the version part; `readable` applies the view to every list, local and remote |

## Removing, restoring, copying

```mermaid
flowchart TB
  del["conan remove, the files view, Delete on<br/>the tab Revisions, a cleanup rule, the end of a move"] --> rm["delete.go OnItemsRemoved<br/>grouped by version and revision"]
  rm --> fo{"follow<br/>which file went?"}
  fo -- "metadata/, or of an unfinished upload" --> st
  fo -- "of a held revision" --> ca["Cascade: the revision's other files,<br/>a recipe revision's binaries"] --> st
  re["restore.go OnItemsRestored<br/>bringBack, join"] --> st
  cf["CopyFetches: what a remote lacks<br/>is fetched through it first"] --> co
  co["copy.go VersionClosure, then<br/>OnItemsCopied: take, publish"] --> st["settle<br/>lead file of the newest recipe revision,<br/>or the version goes"]
```

| Question | Answer |
|---|---|
| Which rule holds a revision together? | `follow`, in the storage hook, so every way a file goes obeys it (Q-CONAN-54). The route handlers only name a folder |
| Which version row do trashed files belong to? | The one row of their reference: a version made anew takes them over (`Adopt`), and a trashed row nothing belongs to is dropped |
| What does a restore refuse? | `bringBack`: a binary without its held recipe revision, a manifest beside another live file of an unfinished upload, a file of a revision that is gone or complete without it. The unit stays in the trash |
| Restore with **Replace** over a re-uploaded revision? | The occupant goes to the trash by the same hook: whole, and with the binaries uploaded since |
| What does a path take in a copy? | `VersionClosure` answers the revisions at and below `CopyVersion.Path`, without those `CopyVersion.Target` holds in other bytes (Q-CONAN-55, Q-ARCH-1403) |
| Which time does a copy get? | The target's, a microsecond apart in the source's order (Q-CONAN-56) |
| A copy out of a remote? | The revisions the remote holds complete. `CopyFetches` names each revision's `files`, the upstream's list, and asked again the archives the revision has no file of and its `metadata/` files by that list, else what `archive.Missing` finds by the manifest, as `.tgz`; the remote fetches them as a client's request does, and `whole` refuses a revision that still lacks a file its manifest lists members of (`conan_not_cached`; for a failed fetch the host adds why, Q-STOR-21860) or has an unchecked archive (`upload_would_be_refused`). `metadata/` files are documents, not items: `VersionClosure` names them with `ClosureItem.Document` (`StoredMetadata`), and `sayMissingMetadata` notes one that is not in the copy (Q-CONAN-57, Q-CONAN-10500) |
| A move that names less than it would delete? | `mayMove` refuses it: a move never deletes a complete file it did not copy |

The task `conan-sweep` ([sweep.go](../../internal/formatdata/conan/sweep.go), R-CONAN-014) removes an unfinished upload through the item
store. It locks as every removal does, the package's row, the files, the revision's row, and then reads the revision again. An upload whose
file the repository already holds runs no hook, so `arrived` of [upload.go](../../internal/formats/conan/upload.go) notes it.

## The files

| File | Responsibility |
|---|---|
| [format.go](../../internal/formats/conan/format.go) | The descriptor of the class `local` (R-CONAN-001), to which `remoteFacts` adds the remote's, the name rule, `Inspect` of a file that reaches the repository beside the upload |
| [routes.go](../../internal/formats/conan/routes.go) | Every route of R-CONAN-002 with its matcher; `Classify` of a stored and of a client path; the search path as the package's document path |
| [paths.go](../../internal/formats/conan/paths.go) | `location`: a file's place, between the client's path and the stored one (R-CONAN-005); the forms of a revision and a package ID |
| [login.go](../../internal/formats/conan/login.go) | The ping with its capabilities and `ETag`, `authenticate`, which hands back the token the authentication stage accepted without asking `Host.Logins()` (Q-CONAN-3180), `check_credentials` (R-CONAN-007, R-CONAN-008) |
| [upload.go](../../internal/formats/conan/upload.go) | The upload of one file and its decisions |
| [complete.go](../../internal/formats/conan/complete.go) | R-CONAN-012's checks over the pending files, with the leaves below |
| [hooks.go](../../internal/formats/conan/hooks.go) | `OnCommit` of the three kinds of file, `ServeCheck` for a pending file |
| [delete.go](../../internal/formats/conan/delete.go) | The three deletes, `LockRemoval`, `OnItemsRemoved` and the `change` a removal, a restore and a copy share (R-CONAN-015) |
| [restore.go](../../internal/formats/conan/restore.go) | `OnItemsRestored`: the revision held again at its old time, half a revision refused |
| [copy.go](../../internal/formats/conan/copy.go) | `VersionClosure` and `OnItemsCopied`: the revisions at a path into another local repository; out of a remote `CopyFetches`, and `whole`, which holds each revision to its manifest (Q-CONAN-57), read by `VersionClosure` and compared by digest in the copy |
| [answers.go](../../internal/formats/conan/answers.go) | `latest`, `revisions`, `files` and the binary search: the renderers, `writeJSON`, the handlers (R-CONAN-006) |
| [search.go](../../internal/formats/conan/search.go) | The recipe search: its pages, its bound, its order (Q-CONAN-47) |
| [filter.go](../../internal/formats/conan/filter.go) | What a caller may read and a request may see: `readAccess`, `readReference`, `readable` |
| [download.go](../../internal/formats/conan/download.go) | A file of a revision with its `Cache-Control` (R-CONAN-005) |
| [remote.go](../../internal/formats/conan/remote.go) | The remote adapter: the paths below the upstream, the types and the SHA-256 an answer states, the versions an answer names or takes with it (R-CONAN-017, R-CONAN-018) |
| [documents.go](../../internal/formats/conan/documents.go) | An upstream's JSON answers: read within bounds, joined with what is held, rendered; `metadata/` files |
| [fill.go](../../internal/formats/conan/fill.go) | A fetched file: its manifest first, the check, its rows and its version. `InspectFill` reads the stored manifest, the names of its revision and what `latest` and `revisions` say of it; `commitFill` compares their digests and holds the two answers before the package's row ([Q-ARCH-150040](../spec/architecture.md#q-arch-150040--what-a-hook-needs-of-a-stored-document-is-read-before-its-transaction-and-the-documents-digest-compared-in-it)) |
| [passed_manifest.go](../../internal/formats/conan/passed_manifest.go) | A file that is passed through (`cache.storeArtifacts: false`): the request holds its revision's manifest from the gate to the check, charged to the work memory before it is fetched, at most 256 on a replica. What they hold together is charged before it is held: 16 MiB for each while it is fetched, then twice its length and 250 bytes a line (`manifest.Cost`), so the sum stays within the guard's budget (0.8 × the memory limit) whatever their number is, and one remote's within a quarter of it ([Q-CONAN-49100](../spec/formats/conan.md#q-conan-49100--the-manifest-of-a-file-that-is-passed-through-lives-with-its-request)) |
| [query.go](../../internal/formats/conan/query.go) | The recipe search passed through, and its answer without the upstream (R-CONAN-019); `readResults`: the one reader of a recipe search's answer, which charges each reference and stops at the bound (Q-CONAN-34970); `keptAway`: a pattern that spells a protected name is not sent (Q-CUR-1350) |
| [catalogue.go](../../internal/formats/conan/catalogue.go), [catalogue_read.go](../../internal/formats/conan/catalogue_read.go), [presets.go](../../internal/formats/conan/presets.go) | The search, the lookup by exact name and the probe of a version; the lookup's reading of a copied text (Q-CONAN-59, Q-CONAN-60); the preset ConanCenter (R-CONAN-020) |
| [probe_hint.go](../../internal/formats/conan/probe_hint.go) | The connection test's hint and fact from the ping's header (Q-CONAN-24) |
| [mirror.go](../../internal/formats/conan/mirror.go), [shadow.go](../../internal/formats/conan/shadow.go) | The mirror's names and plan, the recipe files of a revision (Q-CONAN-61); the shadowing check's reading of the search (Q-CONAN-62) |
| [virtual.go](../../internal/formats/conan/virtual.go) | The virtual adapter: `virtualFacts`, a member's part (`LocalDocument`, `remotePart`), the merge, `writeTarget` (R-CONAN-021, R-CONAN-022) |
| [virtual_read.go](../../internal/formats/conan/virtual_read.go) | The reads of a virtual: the merged answers, a file through the engine's walk, the recipe search over the members |
| [remove.go](../../internal/formats/conan/remove.go) | `onRemoteRemoved`, what `OnItemsRemoved` does for a remote: the file goes alone, the version with its last one; a later request fetches it again |
| [errors.go](../../internal/formats/conan/errors.go) | Every refusal as one line `<code>: <sentence>`; the format's own with `400`, the one status whose body Conan prints without a second request, a full quota too (R-CONAN-010, Q-CONAN-64); a wait is told as at most 30 s (`maxRetryAfter`, Q-CONAN-20230) |
| [view.go](../../internal/formats/conan/view.go) | The order of versions, the stored versions, `Describe` with the facts, the revisions with their binaries and the unfinished uploads, `Find`, `DeprecatedVersions`, `Configuration` (R-CONAN-026, R-CONAN-027) |
| [file_names.go](../../internal/formats/conan/file_names.go) | The words for a package's folder, its settings and options (`formats.FileNamer`, Q-UI-143390): one statement (`ConanFolderBinaries`) for a page of folders, at most 2,000 packages and 4 MiB of their settings; the times of the revisions' folders are `FolderTimes` of [items](../../internal/items/folder_times.go) |
| [setup.go](../../internal/formats/conan/setup.go), [guide.go](../../internal/formats/conan/guide.go) with [guide/](../../internal/formats/conan/guide/) | The client `conan` and its snippets for each class: the remote, the login by prompt or by the two variables, install by reference or lockfile, upload; the guide's sections with the CI lines (R-CONAN-025, Q-CONAN-71) |
| [dependencies.go](../../internal/formats/conan/dependencies.go), [cleanup.go](../../internal/formats/conan/cleanup.go), [exposure.go](../../internal/formats/conan/exposure.go) | `RangeHolds` of a requirement; `VersionLine` for the cleanup rules; the dimensions and the range of an endpoint's rules (R-CONAN-028) |
| [signatures.go](../../internal/formats/conan/signatures.go), [bastion.go](../../internal/formats/conan/bastion.go) | No signature Quader verifies, a signing plugin's file marked, the receipt attestation's files (R-CONAN-029); the Bastion's shape `text` and the replay header `X-Conan-Server-Capabilities`, the longest wait told |
| [store.go](../../internal/formats/conan/store.go) | The data port `Store`, implemented by [formatdata/conan](../../internal/formatdata/conan/store.go) over [conan.sql](../../internal/meta/postgres/queries/conan.sql), the view's reads and the dependencies in [facts.go](../../internal/formatdata/conan/facts.go); its row types in [rows](../../internal/formats/conan/rows/rows.go) |
| [conantest](../../internal/formats/conan/conantest/conantest.go) | Recipes and binaries under 1 KB with a true manifest, revision and package ID, for the tests of the format and of the integration tier; `center.go` answers for them as ConanCenter does |

The leaves hold Conan's own rules and import nothing of Quader but `errs`, `untrusted` and each other:

| Leaf | What it answers |
|---|---|
| `refs` | References, their two forms, the search's pattern (a set is a table of ASCII, `pattern.go`, Q-CONAN-83), the order of versions with a user and channel (R-CONAN-003), a requirement and whether a version holds it |
| `version` | Conan's versions and ranges (R-CONAN-004) |
| `manifest` | `conanmanifest.txt` and the recipe revision as its hash (R-CONAN-012) |
| `conaninfo` | `conaninfo.txt` and the package ID as its hash |
| `archive` | The members of a `.tgz`, `.txz` or `.tzst` held to the manifest in one pass, nothing unpacked; its links resolved within a budget of work (`resolver`, Q-CONAN-80) |
| `recipe` | The facts of a `conanfile.py`, read as written and never run (R-CONAN-027); its lexer hands on only lines with a token (Q-CONAN-82) |
| `pkgsign` | The method and provider of each signature in a signing plugin's `pkgsign-signatures.json`, read within bounds; `internal/signatures/scheme/conanplugin` shows them |

## The tables

The migrations [00323_conan.sql](../../internal/meta/postgres/migrations/00323_conan.sql),
[00325_conan_recipe.sql](../../internal/meta/postgres/migrations/00325_conan_recipe.sql) and
[00340_conan_revision_upstream_gone.sql](../../internal/meta/postgres/migrations/00340_conan_revision_upstream_gone.sql):

| Table | Column | What it holds |
|---|---|---|
| `conan_revisions` | `repo_id`, `name`, `version`, `rrev`, `package_id`, `prev` | the key; `version` as Quader names it (`1.3.1@acme/stable`), the last two empty for a recipe revision |
| | `state` | `pending` or `complete` |
| | `revised_at` | the revision's time, the database's clock read under the package's lock (Q-CONAN-45); "latest" is the newest |
| | `conaninfo` | a package revision's `conaninfo.txt`, which the binary searches answer from |
| | `recipe` | a recipe revision's facts as JSON (`recipe.Facts`), at most 2 MiB; empty where the reader read none (Q-CONAN-63) |
| | `last_file_at` | when the last file arrived |
| | `upstream_gone_at` | a remote's revision its upstream no longer lists: when Quader learned it (Q-CONAN-79) |
| `conan_files` | `item_id`, `revision_id`, `path` | a file of a revision; the row goes with its item and stays while the item is in the trash |

## Tests

| Tier | Where | Data |
|---|---|---|
| Unit, the leaves | `TestR_CONAN_003_*`, `TestR_CONAN_004_*`, `TestR_CONAN_012_*`, `TestR_CONAN_027_*` in the leaves, the seeds of `FuzzR_CONAN_027_Read` | fixtures of a few kilobytes in `testdata` |
| Kit | `TestR_CONAN_001_Conformance` ([conformance_test.go](../../internal/formats/conan/conformance_test.go)) over the in-memory twin of the data port ([mem_test.go](../../internal/formats/conan/mem_test.go)). Only the two login routes stand in `NoContent`: check 21 compares every read of the Bastion's reader | `conantest` |
| Unit, the write path | [upload_test.go](../../internal/formats/conan/upload_test.go): each refusal, the checks, two uploads at once, a complete revision, a pending file | `conantest` |
| Unit, the read path | [reads_test.go](../../internal/formats/conan/reads_test.go): every body byte for byte, what is not held, the search with its order and bound, what a caller may read, an endpoint with rules | `conantest`; 10,001 rows without files |
| Unit, the lifecycle | [delete_test.go](../../internal/formats/conan/delete_test.go), [copy_test.go](../../internal/formats/conan/copy_test.go): what each delete takes, each refusal of a restore, what a path copies, and a copy out of a remote | `conantest` |
| Unit, the setup | [setup_test.go](../../internal/formats/conan/setup_test.go): every snippet of the three classes and a public repository, the remote's name and variables of the key `conan.all`, the guide's CI lines; the kit's check 8 | none |
| Unit, the view | [view_test.go](../../internal/formats/conan/view_test.go): the newest recipe describes the version, a remote keeps its facts, a binary's configuration, the revisions and an unfinished upload; [facts_test.go](../../internal/formatdata/conan/facts_test.go): the requirements as dependencies | `conantest` |
| Unit, the remote | [remote_test.go](../../internal/formats/conan/remote_test.go): ConanCenter's shapes rendered anew, what is refused and what is held, the checks of a file, the search; [probe_test.go](../../internal/formats/conan/probe_test.go) | `conantest` |
| Unit, the catalogue | [probe_hint_test.go](../../internal/formats/conan/probe_hint_test.go), [catalogue_test.go](../../internal/formats/conan/catalogue_test.go), [catalogue_read_test.go](../../internal/formats/conan/catalogue_read_test.go): the hint, the search's names, the shadowing probe, the lookup's texts | ConanCenter's ping header and answers of a few hundred bytes |
| Integration | [test/integration/conanlocal](../../test/integration/conanlocal/local_test.go): the requests as `conan` sends them against the stack, the uploads, in [reads_test.go](../../test/integration/conanlocal/reads_test.go) the reads, in [delete_test.go](../../test/integration/conanlocal/delete_test.go) the removals, the trash can and the copies, in [view_test.go](../../test/integration/conanlocal/view_test.go) the facts, the search, the dependents, the downloads and an endpoint with a range | recipes and binaries under 1 KB |
| Unit, the virtual | [virtual_test.go](../../internal/formats/conan/virtual_test.go): each merge over fakes, a member left out, a restricted member, a held revision, the answers, the probe's routes, a write without a deploy target; the kit's check of the merge over `mergeFixture`, check 35's virtual case over the search (`exposedVirtual`) | `conantest` |
| Integration | [test/integration/conanremote](../../test/integration/conanremote/remote_test.go): a remote over the counting stub [test/conanstub](../../test/conanstub/stub.go): what is asked once, refused, held, copied and purged; in [catalogue_test.go](../../test/integration/conanremote/catalogue_test.go) a mirror pass and the shadowing check | recipes of one file, two binaries |
| Integration | [test/integration/conanvirtual](../../test/integration/conanvirtual/virtual_test.go): a virtual over a local and a remote of the stub: the merge, a claimed name never asked, the search, an upload and a delete at the deploy target, a deployer without manage refused a name the remote serves (`shadows_remote_package`), a virtual without one | recipes of one file, one binary |
| Web unit | [conan-facts.spec.ts](../../web/src/app/views/packages/conan-facts.spec.ts): the facts, the revisions, a revision's files by name, an unfinished upload's folder, a part's folder and its manifest; [conan-delete-act.spec.ts](../../web/src/app/features/packages/conan-delete-act.spec.ts): the question, a revision's and a binary's Delete, the list after it, a reader without `delete`, a signed revision's mark | metadata of a few hundred bytes |
| Renders | `conan-*` and `setup-conan-*` ([conan.ts](../../web/e2e/renders/conan.ts)): the forms, the setup of the virtual and of a public local, a version of three revisions and twelve binaries with an unfinished upload, the same with Delete, a signed revision and a Delete's question | recipes and binaries under 1 KB |

| e2e | [test/e2e/conan_test.go](../../test/e2e/conan_test.go): Conan 2.35.0 in its pod against a virtual over a local and a remote of the stub in the cluster ([e2e.md](e2e.md#the-conan-tests)) | two header-only recipes of a few hundred bytes |

Run the areas with `make integration-run ARGS="./test/integration/conanlocal/ ./test/integration/conanremote/ ./test/integration/conanvirtual/"`,
the e2e set with `make e2e SET=conan` on a cluster of `make dev-up`.
