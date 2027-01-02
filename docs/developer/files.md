# Files transfer and items

The raw file path of a repository: `PUT`, `GET`, `HEAD` and `DELETE` on `/files/{projectKey}/{repoKey}/{path}`, and the items operations
of the management API (`items`, `children`, `stats`). Requirements: [R-STOR-007, R-STOR-012, R-STOR-013, R-STOR-015 to
R-STOR-018](../spec/storage.md), [R-GENERIC-002 to R-GENERIC-008](../spec/formats/generic.md),
[R-API-025](../spec/api-and-ui.md), [R-ARCH-007, R-ARCH-011, R-ARCH-014, R-ARCH-024](../spec/architecture.md). The transfer is three
packages ([Q-ARCH-206](../spec/architecture.md#decisions)): [internal/items](../../internal/items/) stores and reads without
deciding ([items.md](items.md)), [internal/files](../../internal/files/) is the generic layer that decides, resolves and admits
over it, and [internal/api/rawfiles](../../internal/api/rawfiles/) is the `/files/` handler, with the content response in
[internal/api/edge](../../internal/api/edge/). [items_api.go](../../internal/api/v1/items_api.go) holds the management operations,
the statements are in [queries/files.sql](../../internal/meta/postgres/queries/files.sql). The security view is
[file-transfer.md](../security/file-transfer.md). Milestone M1 serves the local class of the generic format; the generic format has no remote or virtual class (npm has both,
see [npm.md](npm.md)), and the trash can, copy and move, properties, deploy by checksum and
quotas are P1 (all built).

## What has to be in your head first

- **The generic layer decides, the store stores, the handlers translate.** Every operation of
  [Service](../../internal/files/files.go) asks the request's `Access` first (`Decide`, or `PathsAllowed` for many paths) and
  answers a refusal with the error of the decision, so a hidden item is `authz.NotFound()`, the same bytes as a missing one. The
  item store ([items.md](items.md)) is called only after that and decides nothing. A handler never decides on its own.
- **A path is decided on its format's coordinate.** Before the decision the service looks the repository up in the replica's
  snapshot (`locate`, the one lookup R-ARCH-011 step 2 puts before a decision) and asks the format seam what the path is
  (`Formats.Classify`): an npm tarball is decided on its package and version, a generic path on the path alone (R-EP-014,
  Q-AUTHZ-160). The outcome of the lookup is answered only after the decision allowed the request (`target.resolved`), so a
  missing repository and a hidden one answer alike.
- **One index per request.** The entry point begins the request's index once (`edge.Resolve`: `rawfiles`, and the shared step of
  the items operations) and hands the service an `edge.Access` in `Caller.Access`; the service never begins one. The one
  exception is deliberate: a deploy authenticates its credential again and decides again after its body arrived on a new holder
  (`Caller.Recheck`, Q-ARCH-208, Q-AUTH-612), because that re-check must see a grant removed, a group left, a token revoked or a session ended
  while the body was on the wire (R-AUTHZ-015).
- **PostgreSQL decides, nothing is kept between requests.** `Stat`, `ItemInfo`, `Children` and `Stats` read PostgreSQL on every
  call. The only state in memory is write-only: the download statistics (`items.Stats`) and the repository activity
  (`repository.Activity`), flushed in batches and at shutdown; a flush that returns nil has written everything recorded before it.
- **`HEAD` and conditional requests never reach the object store.** The item row carries the digest, the size, the media type and the
  modification time; the ETag is the content address.
- **A body is streamed to the spool, hashed once, committed by the blob protocol.** The service does not buffer a body; the
  integration test uploads 500 MiB and measures the heap.

## Files

| File | Responsibility |
|---|---|
| [files/files.go](../../internal/files/files.go) | `Service`, `Options`, `Caller` (`Access`, `Subject`, `Actor`, `Source`, `Recheck`), the `Access` and `Items` interfaces, `decide` and `coordinate` (with the format's package and version), `recorder` (the `Extra` that records the allowed write), `locate` and `target.resolved` |
| [files/formats.go](../../internal/files/formats.go) | the seam to the formats: `PathClass`, `Removal`, `Formats` (`Classify`, `ServeCheck`, `RawDeploy`, `ChecksumSidecars`, `CheckRemoval`, `CheckRestore`, `Unexposed`, `ImageManifest`), `Exposure` and its reader `ExposureReader`; `classify`, `classifier` (the `authz.Classifier` of a listing), `admits` (the patterns on the package for a format whose patterns match names), `Classified` (the coordinate of the items operations' shared step) |
| [files/deploy.go](../../internal/files/deploy.go) | `Deploy`: the coarse check, a virtual repository's deploy target (`locateWrite`, `writtenTo`), admission, spool, the fine check (`overwrite`), the commit through `items.Store.Commit`, folder creation |
| [files/deploy_checksum.go](../../internal/files/deploy_checksum.go), [items/referrers.go](../../internal/items/referrers.go) | the deploy by checksum (R-STOR-008): `ChecksumMode` (`checksumMode` of [rawfiles/handler.go](../../internal/api/rawfiles/handler.go) reads it), `checkExplicit`, `deployLinked` (the plain deploy's limit, quota and fine check, then the decision on the source as a download's, then `items.Store.CommitLinked`, then the download of the source, Q-STOR-36060), `linkable` (the first referrer the caller may list, read as an artifact and download now, Q-STOR-783); the store's `Referrers` (query `ChecksumReferrers`) |
| [files/download.go](../../internal/files/download.go) | `Stat` (PostgreSQL only): `ownItem`, or for a virtual repository's file `throughMembers`, which runs `resolve` (the checks) on each item of `servingItems` until one serves or `memberWalk` ends the walk (Q-STOR-795, Q-STOR-21500); `serveOf` (the gates of the holder and of the addressed repository), `Open`, `Served`; `Folder`, whether a path the format's route did not serve is a folder of a virtual repository the caller may list (the raw handler's `301`, R-GENERIC-029) |
| [files/sidecars.go](../../internal/files/sidecars.go), [sidecar](../../internal/sidecar/sidecar.go), [items/sidecars.go](../../internal/items/sidecars.go), [rawfiles/sidecar.go](../../internal/api/rawfiles/sidecar.go) | the checksum files beside a file (R-STOR-010): `sidecarRead` (a read `Stat` resolves where no item lives), `deploySidecar` and `applySidecars` (the pending declarations checked in a file's commit); the leaf `sidecar` (`Split`, `Body`, `Parse`, `Mismatch`, `MaxPending`); the store's `DeclareSidecar`, `ApplyPendingSidecars`, `SweepPendingSidecars` (the task `sidecar-sweep`, [wire_sidecars.go](../../internal/app/wire_sidecars.go)); the answers `serveSidecar` and `writeSidecar` |
| [files/children.go](../../internal/files/children.go) | `ItemInfo` (through a virtual repository the item it serves, `servingItem` of [properties.go](../../internal/files/properties.go), R-STOR-016), `Stats`, `Children` (the per-entry decision is the store's `Visibility` callback) |
| [files/children_merged.go](../../internal/files/children_merged.go) | the merged folder of a virtual repository whose format's protocol is `/files/` (`mergedChildren`, `listedMembers`, `mergePages`, `openMergedCursor`; Q-STOR-719) |
| [files/kept.go](../../internal/files/kept.go) | what a repository keeps from a caller who may read it: `keptFrom`, `look`, `clear`; see [What is kept from a caller](#what-is-kept-from-a-caller) |
| [files/delete.go](../../internal/files/delete.go) | `Delete`: the decisions, then `items.Store.Delete` with the subtree check as its callback and, in its `Extra`, the recorded write and the format's `CheckRemoval` |
| [files/copy.go](../../internal/files/copy.go), [items/copy.go](../../internal/items/copy.go), [formathost/copy.go](../../internal/formathost/copy.go), [api/v1/copy_api.go](../../internal/api/v1/copy_api.go), [queries/copy.sql](../../internal/meta/postgres/queries/copy.sql) | the copy and the move (R-STOR-019, R-STOR-119); see [Copy and move](#copy-and-move) |
| [files/trash.go](../../internal/files/trash.go), [items/restore.go](../../internal/items/restore.go), [api/v1/trash_api.go](../../internal/api/v1/trash_api.go), [queries/trash_restore.sql](../../internal/meta/postgres/queries/trash_restore.sql) | the trash can's listing, restore and permanent removal (R-STOR-023); see [The trash can](#the-trash-can) |
| [items/](../../internal/items/) | the store; see [items.md](items.md) |
| [api/edge/content.go](../../internal/api/edge/content.go) | `ServeItem`: ETag, `Last-Modified`, the conditional rules, `Range`, `Content-Length`, the content headers, the aborted body |
| [api/edge/conditional.go](../../internal/api/edge/conditional.go) | `If-Match`, `If-None-Match`, `If-(Un)Modified-Since`, `Range`, `If-Range` of RFC 9110 |
| [api/edge/digest.go](../../internal/api/edge/digest.go) | `Repr-Digest` in (`ParseReprDigest`), `Repr-Digest` / `Want-Repr-Digest` out (RFC 9530) |
| [api/edge/links.go](../../internal/api/edge/links.go) | `Links` (the one place that builds content URLs, R-ARCH-007; `ContentPath` is the relative content route and `ItemView.ContentURL` its member), `ItemView`, `DescribeItem` (the JSON description) |
| [api/edge/json.go](../../internal/api/edge/json.go), [list.go](../../internal/api/edge/list.go) | `WriteJSON`, `WriteJob` (202 with the job and its `Location`); `ParseList`, `ListQuery`, `InvalidCursor` |
| [rawfiles/handler.go](../../internal/api/rawfiles/handler.go) | routes, path parsing, `caller` (begins the index), `get` / `put` / `delete`, `serveFile` (a stored file's answer, shared with the link route) |
| [rawfiles/link.go](../../internal/api/rawfiles/link.go) | the link route `/files/-/<link>/<name>` (R-STOR-113): the route's headers, the name check, the one refusal (`linkAnswer`), the request masked so no problem echoes the link |
| [files/links.go](../../internal/files/links.go), [filelinks](../../internal/filelinks/filelinks.go) | the links to one stored file (R-STOR-112): `LinkTarget` (read and deploy), `MayLink` (deploy, for the list and the revoke) and `CreatorMayOpen` (both, for a link's state and the reveal) decide on the file's coordinate; `filelinks` keeps the table `file_link` (the hash, the sealed link, the creator), resolves a link with its creator for the stage (`auth/link.go`, which reads the creator from the principal cache; `authz/link.go` `creatorMayShare` opens the file only while the creator may read and deploy there, Q-STOR-645), marks a link that opened its file for the throttle once the route's decision allowed it (`Opened`, Q-STOR-542), counts the downloads, replays `file.link.revoked`; `items/delete.go` revokes a removed file's links in its transaction. The API's list ([file_links_api.go](../../internal/api/v1/file_links_api.go)) reads pages in the order of `Position`, the links nobody revoked first, and asks the same of each creator once per page (`creatorsMayLink`, `edge.Access.AsLinkCreator`) |
| [rawfiles/content.go](../../internal/api/rawfiles/content.go) | `Content`: the UI's content routes `GET`, `HEAD`, `PUT /api/v1/projects/{projectKey}/repositories/{repoKey}/content/{path...}` (R-API-025, Q-UI-106): the session check, `qname.ParseContentAddress` (the one parser of the content path), the upload limit `limitBody`, the hiding of the other methods from a caller who is not the session (Q-ARCH-307); everything else is `Handler.serve` |
| [rawfiles/index.go](../../internal/api/rawfiles/index.go) | the directory index, HTML and JSON |
| [httpserver/content.go](../../internal/httpserver/content.go) | `ContentWriter`, `ContentWriterFor`: the content headers of R-ARCH-007, `same-origin` for a request the session cookie authenticated (Q-ARCH-86) |
| [httpserver/router.go](../../internal/httpserver/router.go) | `Router.HandleUncleaned`: paths `ServeMux` would redirect reach the handler; `Router.HideMethods`: the fallback's 404 instead of a 405 for a caller a route hides itself from |
| [api/v1/items_api.go](../../internal/api/v1/items_api.go) | `GetItem`, `DeleteItem` (strict for every caller without `content:bypass`, Q-AUTHZ-162), `ListChildren`, `GetItemStats`; `filesCaller`, `filesAccess` |
| [formathost/hooks.go](../../internal/formathost/hooks.go) | `FilesSeam`, the `Formats` of the composition root: `Classify` over the registry, `ServeCheck`, `RawDeploy` (`/files/` deploys only into a format whose protocol is `/files/`, Q-ARCH-223), `CheckRemoval` and `CheckRestore` (the ownership of the packages a delete removes and a restore brings back, Q-AUTHZ-161, Q-STOR-207320), `Unexposed` (a format's `PathExposer`, OCI's and RPM's, Q-EP-119; for any other format `hiddenPaths`, the files whose path names no version, Q-EP-78360, and by its row's version one whose path does not say it, `VersionInRow`) |
| [app/wire_files.go](../../internal/app/wire_files.go) | `wireFiles` (the store, then the service, then the delete job's guard over `auth.JobStanding`), `filesComponent` (flush loops, `Flusher`; its `Stop` logs what no flush could write), `registerFiles`, `registerFilesJobs`, `filesDecider`, `repositoryAPI` |
| [audit/events_copy.go](../../internal/audit/events_copy.go) | `artifact.copied`, `artifact.moved` (transactional) |
| [audit/events_files.go](../../internal/audit/events_files.go) | `artifact.deployed`, `artifact.deleted`, `artifact.restored`, `artifact.purged` (transactional), `artifact.downloaded` (with `delivery` for a link, a handover and a mount) and `artifact.delete_stopped` (asynchronous; a delete job its guard stopped, Q-STOR-193) |

## What is kept from a caller

A caller who may read a repository is still not given everything it stores. `keptFrom` of [kept.go](../../internal/files/kept.go) is the one
question; every read of the package takes its item through it (`look`, `live`) and every page of rows passes it (`clear`):

| Kept | Asked | From whom |
|---|---|---|
| what a request's examination stored in a remote (R-CUR-015) | `remotecuration.Withheld` | who does not decide the requests (`manage`); a system subject reads it |
| the files of a name a global claim keeps from a remote (R-REPO-023, Q-REPO-739), a file of no package by its `RoutingName` (Q-NUGET-266) | `Router.RemoteRefused` | everyone; a holder of `manage` is shown them by the item API on the remote itself |
| content whose digest, a document whose versions, or an RPM whose row's version the endpoint's rules do not expose (R-EP-014, Q-EP-119, Q-EP-78360, R-RPM-029) | `Formats.Unexposed`, then the format's `PathExposer` or `hiddenPaths` | everyone on that endpoint |

A file whose path does not say the one version it is of (`PathClass.VersionInRow`, a Composer archive under a hash) is asked about with the
version its stored row names. `readRows` reads those versions in one statement for all rows of the question (`Store.RowVersions`), only
where an examination or an endpoint's rules keep something, or, for a file that is read, where the repository has delivery rules: `rowFacts`
puts the version into the item's facts, and `DeliverySubject` decides by it (R-COMPOSER-027). A row that names no version hides the file from
the endpoint, and from who does not decide the requests while a version of the package is withheld; rules that go by the version answer `404`.

```mermaid
flowchart LR
  R["read, page of rows,<br/>checksum, search hit"] --> K["keptFrom(caller, repository, via, road)"]
  K --> W{"withheld by an<br/>examination?"} -- no --> C{"name refused by<br/>a global claim?"} -- no --> E{"digest or document not<br/>exposed on this endpoint?"} -- no --> S[served or shown]
  W & C & E -- yes --> N["as a path that holds nothing"]
```

- **The road.** `serves` hands out content or answers a client, so the claim refuses everyone; `shows` is a read of the management API on
  the repository addressed directly. `Hold` answers the error of a missing path for a kept file, because an empty code reads as "served".
- **The reason.** `getItem` asks `KeptByClaim` of the one file it describes and answers `notServed: claimed` to who manages the remote
  (Q-REPO-739).
- **Folders.** A folder of no package above kept files is probed (`emptied`): at most `folderProbe` (200) files, stopping at the first
  shown one, and only while a claim of the format or a withheld file above it can hide something.
- **Cost.** Nothing is read where nothing can be kept: the three parts load once per request and repository; the exposure asks one
  statement per image name of a page, one per page of RPM packages, and nothing for a format that names whole versions in its paths.
- `Delete` does not ask, so what a manager is shown can be deleted. `TestR_EP_014_EveryReadAsksWhatIsKept` holds the callers of
  `items.Live` to the list it names: a new read goes through `look`.

**The address of the upstream** is kept from a caller at the item's description, not at the read: `edge.DescribeItem` takes an
`edge.ItemAudience`, whose `Address` says whether to show `upstreamUrl`, and `describeItem` of [upstream_address.go](../../internal/api/v1/upstream_address.go) answers it for the management API
(`tellsUpstreamAddress`, [Q-CUR-344](../spec/remote-curation.md#q-cur-344--the-address-a-file-was-fetched-from-follows-the-configurations-consumer-view)):
by `items.Item.UpstreamPublic`, which the fetch stored, and for any other address by the caller's rights at the remote that holds the file.
A new caller of `DescribeItem` asks it too; the answers of a deploy leave it out, since an upload has no address. `Names` says whether
`created.by` and `modified.by` name the principal: `edge.InternalCaller(ctx)`, everywhere
([Q-SIG-2240](../spec/signatures.md#q-sig-2240--who-is-shown-who-uploaded-a-file)). `audienceOf` answers both for the management API.

**The last downloader** is kept the same way: `GetItemStats` asks `tellsDownloader` of [items_api.go](../../internal/api/v1/items_api.go)
(`manage` on the file or `identities:read`, [Q-STOR-874](../spec/storage.md#q-stor-874--who-downloaded-a-file-last-is-told-to-who-manages-the-file))
on the item `Service.Stats` answers with the counts, which names the holder behind a virtual repository. It asks `Access.Check`, never
`Access.Decide`: a refused `Decide` of `manage` is an audit event, and this one would come with every plain reader's visit.

## The content routes

`rawfiles.Handler.Content(maxUpload)` returns the handler of the UI's content routes. `ServeHTTP` of `/files/` and of the content
routes both end in `Handler.serve(w, r, key, rest, maxUpload)`, so path cleaning, the one index per request, `Range`, digests, the
content headers, the blocking of R-VULN-015 and the statistics are one code path; stage 7 charges a `GET` or `HEAD` of a content
route as a `/files/` download (`httplimit.ProtocolRequest`, R-LIM-005). The content routes add only three things: a
request whose credential is not the session cookie (`Principal.Credential.Method`) answers the `404` of an unknown path before an index is begun; a
`PUT` runs its body through `limitBody`, which fails with `413` at the first read of a declared length above
`ui.deploy.max_upload_bytes` (`0` is unlimited) or when a body of unknown length crosses it, after the deploy decided the caller; there is no `DELETE`:
the session's `DELETE` (or `POST`, `PATCH`) is the router's `405` with `Allow: GET, HEAD, PUT`, and every other caller's is the `404` of an
unknown path, because `Register` hides the other methods from it with `Router.HideMethods` (Q-ARCH-307). The
patterns are of the family `api` ([httpserver/surface.go](../../internal/httpserver/surface.go)), so a role that does not serve `api`
drops them. A path that `ServeMux` would clean is redirected, because `HandleUncleaned` takes a literal prefix and `/api/v1/repositories/` is
not one that may be taken whole (Q-API-195). The composition root registers them beside `/files/` in `registerFiles`
([wire_files.go](../../internal/app/wire_files.go)). Tests: [content_test.go](../../internal/api/rawfiles/content_test.go) (units, with the
document check in both directions) and [test/integration/files/content_test.go](../../test/integration/files/content_test.go) (the real stores; the
test authentication presents a session with the header `X-Test-Session`).

## Request path

```text
/files/{projectKey}/{repoKey}/{path...}   (routes registered by rawfiles.Handler.Register; HandleUncleaned takes "a//b" and "a/../b")
  splitPath(EscapedPath)  ->  qname.ParseAddress: project and key, rest (still escaped); one segment or a "%" in a named segment is 404
  repository.CleanPath(rest)            400 invalid_path, before any authorization (R-GENERIC-002)
  Handler.caller(r, key)                 edge.Resolve: the request's index, begun once, with the key made known
                                         (R-ARCH-011 step 2, R-API-052); 503 authz_stale / 412 authz_epoch_unknown
  Service.locate                         the repository from the snapshot, the format's class of the path (package, version)
  Service.decide -> Access.Decide        401 / 404 hidden / 403 / 503 / 412  (R-AUTHZ-016), on that index, on the classified
                                         coordinate, the endpoint's ceiling from the subject (R-EP-013, R-EP-014)
  target.resolved: lookup outcome, lifecycle, disabled (404 repository_disabled), class (`notServed`: 405 at /files/, 422 in the items API), the format's raw deploy (409),
  include/exclude patterns (on the package for a format whose patterns match names)
  GET/HEAD: Stat -> edge.ServeItem (ETag, conditionals, Range, Open, copy)      PUT: Deploy      DELETE: Delete
```

An error before the status line is a problem (`httpserver.Problem`) written to the plain writer. A response that carries the
file or the directory index is written through `ContentWriterFor(w, r, …)` (`edge.ServeItem` for a file), which sets `X-Content-Type-Options`, the sandbox
policy, `Cross-Origin-Resource-Policy` and `Content-Disposition` (the index set without `sandbox` and without a disposition) and
applies them again at `WriteHeader` and at the first `Write`, so a handler cannot weaken them. The resource policy is `same-origin`
when the session cookie authenticated `r` and `same-site` otherwise (Q-ARCH-86); `ContentWriter` without a request is `same-site`.

The path tail is refused with `400 invalid_path` when it starts with a slash (`/files/<project>/<key>//x`), before `CleanPath` drops one
leading slash; the stored media type is the request's `Content-Type` parsed with `mime.ParseMediaType` and written back with
`mime.FormatMediaType` (a value that does not parse is `400 invalid_header`).

## Deploy

`Deploy` is [R-ARCH-014](../spec/architecture.md) in code:

1. `deploy` on the path is decided before the body is read (a refused PUT reads nothing and sends no `100 Continue`).
2. A virtual repository's write is its deploy target's (`writtenTo`, `Repository.WriteTarget`, R-REPO-021): the path is classified by the
   target's format before step 1 (`locateWrite`), every decision stays on the addressed key, which the decision point decides on the
   target behind the gate (R-AUTHZ-009 rule 5), and `DeployResult.Repo` names the target for `Location`. Without a target the decision's
   error is 405 `no_deploy_target` (`Decision.NoDeployTarget`), a disabled target 404. A target whose format publishes the file itself never gets
   here: the handler hands the `PUT` to the dispatcher first (`writeFormat` of [dispatch/files.go](../../internal/api/dispatch/files.go)).
   The repository written to must be a local one (else `notServed`: 405 at `/files/`, `422 not_applicable` for a copy or a move), not disabled (404), of a format whose protocol is `/files/` itself (else 409
   `conflict` naming the format's protocol address, `Formats.RawDeploy`, Q-ARCH-223: an npm repository takes neither a file nor a
   folder here), and its patterns must admit the path (403 `not_admitted`, for every caller).
3. `Store.Spool` spools the body (declared length, `storage.upload.max_size` and the repository's `storage.maxUploadSize`, the digests of
   `Repr-Digest`: 400 for a length mismatch, 409 for a digest mismatch, nothing stored). The repository's own limit is validated
   as a non-negative integer when the configuration is written (`validByteLimit`, 422 at `/storage/maxUploadSize`); a stored value
   that is none (`maxUpload` returns an error) refuses the upload with 500 instead of reading as "no limit" (Q-STOR-145).
4. The commit-time re-check of R-AUTHZ-015: the credential is authenticated again (`rawfiles` hands `auth.JobStanding.Reauthenticate`
   into `Caller.Recheck`: 401 for a revoked token, an ended session or a disabled principal, Q-AUTH-612), then the write is decided
   again now that the body has arrived, on a new holder for the subject with the groups the principal holds now
   (`authz.Subject.Renewed`; `Caller.afterBody`, Q-ARCH-208), `deploy` with `overwrite` for an existing item with other bytes, `deploy` alone otherwise,
   **before** the object is written and before the commit transaction opens (a stale index makes a decision wait). That decision
   is the one `RecordAllowed` records. Whether `overwrite` is held is settled there too (`mayOverwrite`, `PathsAllowed`, no audit
   event), for the case that a concurrent upload creates the path before the link step: the link step then replaces content or
   returns `items.ErrOverwriteDenied` (which `Deploy` turns into the decided 403), and no decision is asked inside the transaction
   (Q-STOR-144). A folder at the path, or a file at an
   ancestor, is 409 `path_conflict`. `If-None-Match: *` makes the deploy create-only (412).
5. `Store.Commit` ([items.md](items.md)) calls `BeginCommit`, which tells the server that the request is committing (R-ARCH-024
   step 5), then runs the protocol of [blob-store.md](blob-store.md). Its link function, in the transaction that holds the blob
   row's `FOR SHARE` lock:
   - inserts the missing ancestor folders (`ON CONFLICT DO NOTHING`) and refuses a file among them;
   - holds every ancestor folder `FOR SHARE` until the commit, deepest first (`lockAncestors`, the order in which a delete takes its
     exclusive locks), and requires all of them present, else the round repeats and `ensureParents` creates them again; so neither the
     removal of an empty implicit folder nor a folder delete can take an ancestor from under the new file (Q-STOR-144);
   - locks the item row `FOR UPDATE` (two uploads to one path serialise here, the second is an overwrite), or inserts it; an insert
     that loses the race against another upload repeats the step (at most 5 rounds);
   - runs `CommitSpec.Extra`, which is `Access.RecordAllowed` (the audit row of the allowed write), then the storage hook, then
     writes `artifact.deployed`, in the same transaction.
6. The answer is the item description: 201 for a new path or a replacement, 200 for an identical re-upload (nothing is written, no
   event) and for an existing folder.

`PUT …/folder/` with an empty body creates an explicit folder and its missing parents.

## Download

`Stat` decides `read`, loads the repository, hides a path the patterns do not admit, reads the item and refuses a blob whose
`content_status` is `missing` (503 `content_unavailable` with `Retry-After`) or `corrupt` (500). `edge.ServeItem` then:

- sets `ETag: "<sha256 hex>"`, `Last-Modified` (second precision), `Accept-Ranges`, `Repr-Digest`, `Cache-Control`;
- evaluates the conditional headers in the order of RFC 9110 section 13.2.2 (`304`, `412`);
- evaluates `Range` and `If-Range`: one satisfiable range is `206`, several ranges or an `If-Range` that does not match give the whole
  content, a start beyond the end is `416` with `Content-Range: bytes */size`;
- declares `Content-Length` for 200 and 206 and never uses the chunked coding;
- opens the body (`Store.Open`, passed to `ServeItem` as a function: a whole body through the verifying reader that holds back the last bytes, a range as stored) **before**
  the status line, so an object-store failure is a problem the client can read: `ServeItem` returns the error of the open with nothing written,
  and the caller answers it (`/files/` writes the problem; the remote engine first fills an item of a remote repository again whose object is
  missing, [proxy.md](proxy.md#lost-content-r-stor-027-q-repo-202-to-q-repo-204)). The first open that finds the object missing marks the blob
  `missing` ([blob-store.md](blob-store.md#download-verification-r-stor-013-q-stor-6)), so later requests are refused by `Stat` from PostgreSQL, except
  that `Stat` asks the store again through `items.Store.Usable` once the mark is 30 s old and serves an object that is back (Q-STOR-153). An error in the middle of
  the body ends in `panic(http.ErrAbortHandler)`, which cuts the connection: the client sees a truncated transfer, never a complete corrupted file.

Any replica answers a resumed range alike, because the ETag is the content address and the item is read from PostgreSQL. The
integration test `TestR_ARCH_024_ADownloadCutAtTheShutdownDeadlineResumesOnAnotherReplica` cuts a download at the shutdown deadline
and resumes it on the other replica with `Range` and `If-Range`.

A folder without its trailing slash is `301` to the URL with it; the folder (or the root) with the slash is the directory index:
HTML for `Accept: text/html`, JSON otherwise, in pages (`limit`, `cursor`), names HTML-escaped and every link `./` plus the
percent-encoded name.

## Checksum files

A repository whose format declares `catalog.Facts.ChecksumSidecars` (the generic format; `Formats.ChecksumSidecars` asks the
catalogue) answers `<file>.sha256`, `.sha512`, `.sha1` and `.md5` where no item has that path (R-STOR-010):

- **Read.** `Stat` finds no item, `sidecarRead` splits the path, decides `read` on the file's path as well (Q-STOR-642), looks the
  file up and returns `Resolved.Sidecar`; `serveSidecar` writes the hex of the blob row's digest through the document header set. No gate,
  no download count, no content address (a Bastion passes it through, H-2820).
- **Upload.** After `deploy` was decided on the request's path, `sidecarPath` finds no item there and `deploySidecar` decides `deploy` on
  the file's path, reads at most 4 KiB, parses the first word (`sidecar.Parse`), decides again after the body and hands the declaration to
  `items.Store.DeclareSidecar`: one transaction that locks the file (`LockSidecarFile`), compares, and records the declared digest (201)
  or keeps a row of `pending_sidecars` for the uploader (202) under `sidecar.MaxPending`.
  The UI's content route sets `DeployRequest.Literal`: its upload stores the file it is given (Q-STOR-642).
- **The file's commit.** `deployFile`'s `Extra` runs `ApplyPendingSidecars` before the recorded write: it takes the uploader's rows of the
  path (`TakePendingSidecars`) and refuses the commit with 409 when a live one differs; the rows stay then (the rollback), so the client
  corrects its checksum file or waits out `storage.sidecars.pending_ttl`.

The statements are in [sidecars.sql](../../internal/meta/postgres/queries/sidecars.sql); the format's side is kit check 26
([checks_sidecars.go](../../internal/formats/formattest/checks_sidecars.go)).

## Delete

`Delete` decides `delete` on the path, then hands the subtree to `items.Store.Delete` with the decision on every item as its
`Check` callback (each path on the coordinate its format gives it) and, as `Extra`, the recorded write followed by the format's
`CheckRemoval` with the paths of the files the removal takes away: for npm, `FilesSeam.CheckRemoval` locks the row of every
package of those files in name order and asks `Ownership.EnforceTx` with `delete` (Q-AUTHZ-161), so one package of another
owner refuses the whole delete. Up to `storage.delete.max_sync_items` items the store lists the subtree in a
transaction, asks the check about every item (403 and nothing changes if one is refused; the message names the path the caller
sent), deletes the files by id, tells the storage hook, writes one `artifact.deleted` per file, removes the folders deepest first
(each only if it is empty then) and the empty implicit folders above. It takes a folder only when no other transaction holds it: a folder a
deploy holds `FOR SHARE` (the deploy may wait for a package row the delete locked in `Extra`) is removed after the commit, when it is still
empty then (`removeEmptied`, Q-NUGET-88). A larger subtree is checked in full at the request and
removed by the job `items-delete` (the store's `RunDeleteJob`) in batches of `storage.delete.batch_size` (files first, then the folders), answered `202` with
the job. The job carries the highest item id the check saw (`DeleteArgs.MaxID`) and removes only items up to it, so a file that is
deployed into the subtree afterwards stays (Q-STOR-143). It also carries who asked (`Access.JobSubject`, an `authz.JobSubject`: the
principal, the token or session ID and the endpoint, no grant), and `DeleteJobGuard` decides every batch again on it (Q-STOR-190): it
finds the repository with `repos.ByID` (a moved repository is decided where it is now; NotFound or lifecycle `deleting` answers
`items.ErrRepositoryGone`, Q-STOR-191), reads the standing through `Standings` (the composition root binds `auth.JobStanding`: the
principal cache for status, kind, name and groups, the token and session rows by ID, Q-AUTHZ-260 to Q-AUTHZ-262), builds the batch's
subject with `JobSubject.Subject`, takes one index with `Begin` on the repository's current name, fails the attempt when the index holds
another repository under that name (`RepositoryIDOn`, a snapshot and an index that applied a move at different moments), refuses a disabled repository unless
the subject `HoldsOn` `content:bypass`, and decides on that index `delete` on the batch's items and the cascade (`PathsAllowedOn`) and
the format's `CheckRemoval` for its files (`checkRemoval`, which builds the `Removal` with `newRemoval`, the one constructor the request's
delete uses too). A refusal is the 403 of the path the request named (`DeleteArgs.Path`), never of the refused item; a withdrawn
principal or credential is the 401 a request would get, and both end the job. A virtual repository holds no items: a delete there is `405` at `/files/`,
as a deploy is, and `422 not_applicable` in the items API (Q-ARCH-1519). Items are deleted for good: the trash can is P1 (Q-STOR-19). The `Extra` of a job runs in the transaction that queues it, with
the files the check saw, so an ownership refusal queues nothing. The items API deletes with `Strict` (patterns and the disabled flag,
as `/files/`) for every caller who does not hold `content:bypass` (Q-AUTHZ-162).

## Copy and move

`Service.Copy` takes `POST /api/v1/content/copy`, `/move` and a version's `…/versions/{version}/copy` alike (`CopyRequest`, the version
route with `Version` set).

```mermaid
flowchart TD
  P["prepareCopy: coarse read and deploy,<br/>resolve, copySources, copyMode"] --> L["planCopy: Store.PlanCopy / PlanVersion<br/>units of files or versions"]
  L -- "more than max_sync_items" --> J["job items-copy / items-move<br/>(CopyJob: plan again, batches)"]
  D -- "a file to fetch, no engine here" --> J
  SH -- "a remote to probe, no engine here" --> J
  L --> RU["readUnits: read per unit;<br/>unreadable files counted, not named"]
  RU --> F["remote source: fetchUnits asks targetRefusal,<br/>fetches what CopyFetching names, plans the unit again"]
  F --> D["decideUnits: a move's delete, deploy, patterns,<br/>upload limit, overwrite, sourceGates, quota per unit"]
  D --> S["Store.Copy: one transaction; Extra holds the credential,<br/>a move's CheckRemoval, the recorded write"]
  D --> SH["claims format: shadowUnits,<br/>one check per name"] --> S
  S --> U["per unit: SAVEPOINT + Mark, linkCopy, OnItemsCopied,<br/>a move's removeRows (reason move), RELEASE or ROLLBACK TO + Discard"]
```

- `copyMode` picks the plan by the target's format: a generic target takes files (Q-STOR-752); any other target takes versions of its
  own format through its `ItemsCopier` (else `422 copy_not_supported` with the format's `NoCopy`) and refuses another format
  (`not_a_package`, Q-STOR-751). A copy runs its versions by package name (`planVersions`), and the result lists them so.
- The source's side is [files/copy_source.go](../../internal/files/copy_source.go) (Q-STOR-865, Q-STOR-866). `Caller.sees` answers whether the
  caller may know the target's repository, through `mayKnow`, whose questions leave no record but the refused read's; the trash asks its write
  without a record too (`writesOrKnows`), `TrashRepo` without the path a request names (Q-STOR-9230). `planSight` is `PlanSpec.See`: the store leaves out the rows it calls
  kept and names none it calls unread. A version is planned without that question, so `readUnits` asks `visible` (the read, then `kept.clear`) of
  every file, and once more of a version `fetchUnits` planned again. `asDownload` asks of one file what `Stat` and the gates would answer, for a copy and for a deploy by
  checksum. `sourceGates` asks it once per source path and run and compares the digest with the plan's; `readAll` looks up the items of all
  units that `refusedTargets` leaves, in one statement (`kept.lookAll`, `Store.LiveAll`).
  `Serve.HoldAsking` also asks for a pending check; `copyOp.checks` counts the files a run may still ask for, over all batches of a job.
  `unitSources` of items/copy.go compares it again in the transaction. A `CopyFile` with `Document` is a remote's cache entry, not an item:
  its `ID` is 0, `sourceGates` asks the patterns alone, and `linkCopy` makes the item from the entry's row (`InsertCopiedDocument`).
- A target path that breaks a rule of `repository.CheckPath`, in practice one that is too long, refuses the whole plan (`checkTarget`,
  `checkVersionTargets`; [Q-STOR-3800](../spec/storage.md#q-stor-3800--a-copy-or-a-move-whose-target-no-request-could-name-is-refused-whole)).
- Out of a remote `fetchUnits` asks `CopyFetching.CopyFetches` (the host's `FilesSeam`, the source format's `formats.CopyFetcher`) which
  files a version unit lacks, then the target what it refuses the unit for without a statement (`targetRefusal`, Q-STOR-79990); a refused unit
  fetches nothing. It then fetches (a `Listing` the format names, an upstream's document, is read first and the format asked again; an `Optional` file's
  failed fetch refuses nothing), decides the caller's `read` on them, and fetches each through `CopyFetch`: a GET of the format's own route
  of the remote (at `DownloadPather`'s path, where the format has one) with the caller's subject and index, its body discarded; a fetch that brought a file has the unit planned again by
  `PlanVersion` (Q-STOR-808, Q-STOR-36070). The fetch is done when the remote holds the file afterwards, whatever the read answered (Q-STOR-21870).
  `Caller.Upstream` carries the caller's charge of the download limits into the fetches: `copyUpstream` of
  [api/v1/copy_api.go](../../internal/api/v1/copy_api.go) in a request, the `CopyJobCharge` handed to `CopyJob` in a job
  (`copyJobCharge` of [app/wire_files.go](../../internal/app/wire_files.go), Q-STOR-15190). The charge names the job's subject
  as the caller in the context, so the records of the fetch say who asked.
- **A failed fetch** is a `files.CopyFetchRefused`: [formathost/copy_fetch.go](../../internal/formathost/copy_fetch.go) joins the format's
  code and sentence (what the copy lacks), the cause's words from `proxy.Describe` and what copying again can do, and `unitFetch.complete` puts text and
  `items.CopyFetchFailure` on the unit's messages (Q-STOR-21860). Every other error of the seam is the operation's, never a unit's.
  A closure that asks the upstream itself (PyPI's page) gets the same answer from `Renew` of the background upstream
  ([formathost/copy_renew.go](../../internal/formathost/copy_renew.go), Q-PYPI-7170): a `copyAskFailed`, which the format puts under its
  `ClosureItem.Refusal` as the cause and `closurePath` turns into the text and `items.ClosurePath.Fetch`.

  ```mermaid
  flowchart LR
    R["the route's error"] --> D["proxy.Describe under the<br/>fetch's own attempt log"]
    D -- "a code of a client's read alone" --> K["by its kind: 429, 503, 500 may pass;<br/>403, 409, 422 repeat"]
    D --> M["CopyFetchRefused:<br/>code, text, fetch"]
    K --> M
    F["CopyFetcher.CopyFetchFailed(path):<br/>code and what the copy lacks"] --> M
    N["Renew: the engine's error, or why<br/>it answered the stored document"] --> D
    M --> U["fetchUnit: a message per file of the unit,<br/>in the request's result and the job's"]
  ```
- A job asks the seam as a request does. In a replica of the role `worker` the seam gets the host of the area `mirror-engine`
  (`App.seamHost` of [app/wire_mirror_host.go](../../internal/app/wire_mirror_host.go), [Q-ARCH-26810](../spec/architecture.md#q-arch-26810--a-workers-jobs-ask-the-one-format-host-the-worker-has)); `runCopyJob` asks for
  it before the copy, because `asDownload` turns an error of the seam into the refusal of a file.
- A replica of the role `api` asks no upstream for a caller ([Q-ARCH-33160](../spec/architecture.md#q-arch-33160--what-api-would-have-to-ask-an-upstream-for-becomes-its-job)). `fetchUnits` asks `CopyFetching.AsksUpstream` first and there only notes
  what it would fetch; `asksElsewhere`, after `decideUnits`, returns `errs.ErrUpstreamElsewhere` when a unit that is not refused needs it, and
  `CopyShadowCheck` returns it for a check with an unasked remote. `Service.Copy` and `RestoreTrash` answer that error with `enqueueCopy` and
  `enqueueRestore`; in a job it fails the attempt.
- Into a format with claims `shadowUnits` runs R-REPO-048's check once per target package name through `CopyShadowing.CopyShadowCheck`
  (the host's `FilesSeam`, the publish's own check) and refuses a name's units per item (Q-STOR-761). A `CopyBinding` (the caller's index,
  subject, actor, source and the check's basis per name) travels through `CopySpec.Binding` to the host, whose `copyWriter` decides
  `Claim` and `AutoClaim` for the caller (Q-STOR-762; no claim for a version a remote fetched, Q-REPO-5380) and which asks `Claim` itself where the format's hook did not and a file arrived
  (Q-STOR-861), and `AutoClaim` where the unit brought the name's first own version (Q-REPO-8610). `shadowUnits` and `shadowTrash` ask the
  check with the unit's origin (`CopyVersion.IsUpstreams`, `TrashUnit.RestoresOwn`) and the path of the first file of the name's first unit, a
  copy's in the target: a format whose indexes stand beside its packages has the upstream asked by it (Q-STOR-8240).
  `runRestoreJob` hands `shadowTrash` and `runCopyJob` hands `shadowUnits` (`copyOp.refused`) the names the attempt has seen refused, and
  their units are refused without a question (Q-STOR-8300).
- `inUnit` of items/copy.go marks the transaction's hooks and values at each unit's savepoint (`TxState.Mark`) and discards back to the
  mark when the unit is refused, so a refused unit's claim, audit record or notification never runs at the commit (Q-STOR-763); a value
  changed in place that a kept hook holds rewinds through `meta.Rewindable` (Q-STOR-776).
- `Store.Copy` first takes the package rows of all its units where the format's hooks take a row of the whole repository after them
  (`inPackageOrder`, `formats.PackagesLocker`, [Q-STOR-60750](../spec/storage.md#q-stor-60750--an-act-of-several-packages-takes-all-their-package-rows-before-its-first-unit)),
  and drops those it made and no version uses after the last unit, a dry run's too.
- Once per transaction ([Q-STOR-192680](../spec/storage.md#q-stor-192680--a-copy-asks-once-per-transaction-what-its-files-share)):
  `shareSources` reads and locks the sources of all units before the first savepoint; `holdFolders` asks about a target's folders only when
  the transaction does not hold them yet (`sharedFolders`, a `meta.Rewindable` of the slot; `removeEmptied` takes a removed folder out);
  `copyRun` collects the events of the released units for one `audit.RecordAllTx`. A move and a copy within one repository lock each unit's
  sources in its savepoint. A new question of a unit whose answer is the same for every file belongs here and not in `linkCopy`; the test
  `TestR_STOR_019_AFileMoreCostsAFolderCopyFewStatements` counts the statements.
- `linkCopy` inserts the target's row first; `linkTaken` reads and decides a path that is taken. Properties and signatures are copied only
  for a source that has some (`copySource.Properties`, `Signed`).
- `Store.Copy` turns a `unitRefusal` (a conflict, a gone source, a hook's 409/422/403/507) into per-item messages and rolls the unit's
  savepoint back; `dryRun` rolls the whole transaction back with `errDryRun`.
- A copier that needs a stored document of the source gets what the closure read (`ClosureItem.Read`, handed on as `CopiedItem.Read`)
  and compares its digest. Where the document was replaced, `runCopy` plans the version units again (`planAgain`) and repeats
  `tryCopy`, rights, quota and shadowing included, three tries in all ([Q-ARCH-150040](../spec/architecture.md#q-arch-150040--what-a-hook-needs-of-a-stored-document-is-read-before-its-transaction-and-the-documents-digest-compared-in-it)).
- The target's rows come from `Hooks.OnItemsCopied` of [formathost/copy.go](../../internal/formathost/copy.go) with a writer on the target
  and the target's configuration document (`CopyEvent.TargetConfig`, Q-NPM-101); a version's closure from `Hooks.VersionClosure`, whose
  items may carry a refusal (`ClosurePath.Refusal`, reported by `refusedClosure`, Q-OCI-336). `FilesSeam.CopyFacts` gives the files layer
  what it needs of the format.
- The hook wrappers judge a copy as the target's (Q-STOR-765): each runs its own `OnItemsCopied` after the format's, the vulnerability
  evaluation per copied item ([evaluate/hooks.go](../../internal/vuln/evaluate/hooks.go)), the malware row per blob linked anew
  ([malware/job/hooks.go](../../internal/malware/job/hooks.go)), the image scan's wake-up ([imagescan/hooks.go](../../internal/vuln/imagescan/hooks.go))
  and the grade's ([wire_vuln_grades.go](../../internal/app/wire_vuln_grades.go)). A wrapper that only forwards would let a copy pass the
  target unjudged.
- `copySignatures` of items/copy.go copies a unit's signature attachments onto its target items (`CopySignatureAttachments`), forgets the
  installation trust rows they may change while a project's anchor is in force (`CopyForgetTrust`, Q-SIG-15300) and then wakes
  `signature-trust` through `CopySpec.WakeTrust` (Q-STOR-764).
  Quader's own receipt is not copied (Q-OCI-57110).
- Properties: `CopyItemProperties` copies user keys with `copyProperties` and the format's own namespace in a version copy (Q-STOR-754).
- `enqueueCopy` keys the job with `jobs.RequestKey` over the whole `CopyRequest` as `prepareCopy` left it, both ids and the `JobSubject`
  (Q-STOR-867): a new option of the request is in the key without a change there. `enqueueRestore` and the store's `deleteKey` do the same.
- The job re-plans on every attempt and holds the credential per batch with `Standings.Hold` (Q-STOR-755); copies found unchanged and
  sources already moved make a retry idempotent.

## The trash can

The listing, the restore and the permanent removal of R-STOR-023 reuse the copy's machinery: units in savepoints (`inUnit`), the shadowing
check of the seam, the job pattern of `CopyJob`.

```mermaid
flowchart TD
  S["TrashSelection: operation, ids,<br/>or repository + path"] --> P["Store.PlanTrash: cutUnits<br/>(op + package, or op + path)"]
  P --> D["planTrash, decideTrash: deploy and delete<br/>on every path, else 403;<br/>a hidden repository's units left out"]
  D -- "more than max_sync_items" --> J["job trash-restore<br/>(RestoreJob: plan again, batches)"]
  A -- "a remote to probe, no engine here" --> J
  D --> A["admitTrash (patterns, quota),<br/>shadowTrash (first version, its claim)"]
  A --> R["Store.Restore: LockPackages for all units,<br/>CheckRestore per repository,<br/>then per unit LockRemoval, withoutRepublished,<br/>clearPath, UntrashItems, UntrashVersions,<br/>OnItemsRestored, the name's claim"]
```

- `cutUnits` keys a file by its deletion and the package `Options.Units` gives its path (Q-STOR-767); a seed id selects its unit.
- `clearPath` creates the folders a file needs, refuses a folder or a generated file at the path, and with `overwrite` sends a live file to
  the trash through `removeRows` with an operation of cause `overwrite`.
- The hook is `Restorer.OnItemsRestored` (`formathost.Hooks` calls the format's `ItemsRestorer`); wrappers pass it on with `RestorerOf`,
  and `vuln/evaluate` evaluates the restored versions again (Q-STOR-769).
- `shadowTrash` gives each unit it checked an `items.RestoreClaim` (`RestoreSpec.Claims`): the repository, the name and the check's basis.
  The name is `TrashUnit.Name`: the package the files were grouped by, else the one of a file's version (`TrashFile.Package`), for a format
  whose units are single files.
  `restoreUnit` sets its origin by the versions that come back, and `Hooks.claimRestored` hands it to the seam `AutoClaim` after the format's
  hook, for every format ([Q-STOR-192670](../spec/storage.md#q-stor-192670--a-restore-claims-the-name-it-gives-a-repository-as-a-first-publish-does)).
  The claim's pre-commit step confirms the basis, so a configuration changed since the check fails the transaction.
- `askOwners` of restore.go puts `RestoreSpec.Owners` (the seam's `CheckRestore`) to each repository's files between the lock pass and the
  units; `restoreUnits` skips a unit with a refused file. The package rows the question made go with `CheckedOwners.Settle`.
- `PurgeTrash` takes the package rows of each transaction's units first, as the restore does, asks `PurgeSpec.Check` (the seam's
  `CheckRemoval`, which drops the package rows it made itself; in the first transaction for the files of all units), purges whole units with `purgeRows` (`LockRemoval`, then the items,
  then `OnItemsRemoved`) and records `artifact.purged`; `items.EmptyTrash` (the job `trash-purge`) purges every operation as the expiry does
  and records nothing per file.
- `decideTrash` takes the operation's right (`mayRestore`, `mayRemove`) and drops a refused unit when `seesTrashed` says that the caller may
  not know its repository and the listing shows it no file of the unit (Q-STOR-868). It records the refusal of its `403` once (`recordRefused`). `enqueueRestore` stores only the ids the plan holds.
- A batch of the job that fails is restored again unit by unit, so one that cannot come back stays alone; the attempt fails at its end
  (`jobs.Failures`, Q-STOR-859). A refusal of the whole request ends it (`endsRestore`).
- A listing filters rows by `trashVisible` (`deploy`, then `manage`, one `PathsAllowed` per repository and action) and reads at most
  `trashScanRounds` store pages per page (Q-STOR-768).

## Listings and statistics

`Children` of the generic layer decides the folder, and `items.Store.Children` reads a keyset batch from PostgreSQL and asks the
layer's `Visibility` callback, which decides `read` for each entry with one `PathsAllowed` call (the request's index, no audit
event per omitted entry), and continues until the page is full or `scanLimit` rows were read (Q-STOR-20). A batch is `limit + 1`
rows and doubles after each batch that left the page short, up to `maxChunk` (5,000), so a page costs a few dozen queries at most.
The cursor is the path of the page's last entry; a page that ended at `scanLimit` beyond its last visible entry carries
`hiddenPosition` (a NUL) and the item id of the last row read instead, sealed by `sealPosition` ([cursor.go](../../internal/items/cursor.go):
the id, the ring key's ID and an HMAC over repository, folder and id under `items.CursorKeyInfo`); `cursorPath` opens it and turns it
back into a path with `ItemPathByID`, refusing a forged or foreign seal, an id outside the repository or below another folder as
`400 invalid_cursor` (Q-STOR-62). A cursor that is a path must lie below the listed folder: a level is paged by the entry's name
(`item_name`, [database.md](database.md#a-path-of-2048-bytes-in-every-key-00364)). The edge seals the whole cursor around it, as every
list's (Q-API-2110). `items.Stats` counts a download after its body was copied (200, or 206 from byte 0; not HEAD, 304 or
`?stats=false`) and flushes with one upsert in item id order every `storage.stats.flush_interval`; `repository.Activity` writes
`last_activity_at` once a minute and at shutdown (R-REPO-012). Both are flushed by `filesComponent.Flush` (R-ARCH-024 step 6). One flush
of a buffer writes at a time (`writing`, a `flushslot.Slot`): the shutdown's waits for the batch the loop is writing, until its context ends
([Q-STOR-43600](../spec/storage.md#q-stor-43600--a-flush-of-a-buffer-waits-for-the-batch-its-loop-is-writing)).

**The merged folder.** A virtual repository holds no items. When its format's protocol is `/files/` (`repository.AnyFormatMembers`),
`Children` lists its members' folders merged (`mergedChildren`, [Q-STOR-719](../spec/storage.md#q-stor-719--a-folder-of-a-virtual-repository-of-a-format-whose-protocol-is-files-lists-its-members-folders-merged));
`Stat` answers such a folder as one and leaves its 404 to the listing. Asked without its slash, the format's route answers first; on its
`404` the raw handler asks `Folder` and redirects to the listing when a member the caller may list holds the folder. A virtual repository
of another format lists its own items.

```mermaid
flowchart LR
  Q["children of a/ in 'all',<br/>after the cursor"] --> L["listedMembers: take part, local before remote,<br/>patterns, read on the folder, holds it"]
  L --> P1["files-local: a page after the cursor"]
  L --> P2["files-remote: a page after the cursor"]
  P1 & P2 --> M["mergePages: a path once, from the first member;<br/>up to the lowest frontier, then the limit"]
  M --> R["entries with resolvedFrom;<br/>cursor = the last path"]
```

Each member's page is decided on the virtual repository's grants and patterns and on the member's (`memberPage`). A member that has
more has a frontier, its last entry: entries past the lowest frontier wait for the next page, so none is skipped. A frontier at the scan
limit is a row the caller may not read: the cursor is then `memberPosition`, the member's ID and the position the store sealed
(`items.ChildrenPage.Reached` is that row's path, `After` the path a page continued after, neither ever sent); `openMergedCursor` reads
that member's page first and continues the others after its `After`.

## The pages of the UI

The UI shows a repository's folders and files on the repository's page, `/ui/projects/<project>/repositories/<key>/files/<path>`
([R-UI-010 to R-UI-012](../spec/api-and-ui.md#r-ui-010--files-of-a-repository),
[ADR-203](../decisions.md#adr-203--browse-goes-a-repositorys-files-live-on-its-page)); there is no file browser of its own. It
uses the operations of this page and nothing else:

| What the page does | Operation | Code |
|---|---|---|
| Says whether the path is a folder or a file, and shows a file's facts | `GET …/items?path=` | `itemRead` in [repository-content.ts](../../web/src/app/features/repositories/content/repository-content.ts), [repository-file.ts](../../web/src/app/features/repositories/content/repository-file.ts) |
| Lists a folder, 200 entries a page | `GET …/children?path=&limit=200&cursor=` | [repository-files.ts](../../web/src/app/features/repositories/content/repository-files.ts) |
| Reads a file's download statistics when its Details opens | `GET …/stats?path=`; no row for a time or a downloader the answer leaves `null` | `stats` in repository-file.ts |
| Decides which operations to offer | `POST /api/v1/authz/check` (`deploy`, `overwrite`, `delete` at the path, through `SessionStore.check`) | `allowed` and `permissions` in repository-content.ts |
| Uploads and creates a folder | `PUT …/content/<path>` and `PUT …/content/<path>/`, the content routes above | [upload-dialog.ts](../../web/src/app/features/repositories/content/upload-dialog.ts), [folder-dialog.ts](../../web/src/app/features/repositories/content/folder-dialog.ts), through [files-api.ts](../../web/src/app/api/files-api.ts) |
| Downloads | a navigation to the item's `contentUrl` (the `downloadUrl` when a replica sent none) | repository-file.ts |
| Deletes a file or a folder | `DELETE …/items?path=` (204, or 202 with the `items-delete` job, whose progress the page shows) after counting the folder with `…/children?recursive=true` and, in a local repository, reading `GET /api/v1/trash-can/settings` for the dialog's sentence | `remove` in repository-content.ts |

| Copies or moves a file or a folder | `POST /api/v1/content/copy` or `/move` (200 with the result, 202 with the `items-copy` or `items-move` job), after `GET /api/v1/repositories` (a virtual's `deployTarget`, Q-API-550) and `/api/v1/formats` for the targets, `POST /api/v1/authz/check` (`deploy` on each, without a path for a copy of files: anywhere in it, Q-API-549) and `…/children?files=false` of the target's folder (Q-STOR-780) | [copy-dialog.ts](../../web/src/app/features/repositories/content/copy-dialog.ts) with [copy-model.ts](../../web/src/app/features/repositories/content/copy-model.ts), through [copy-api.ts](../../web/src/app/api/copy-api.ts); `copy` in repository-content.ts |

The dialog of a copy ([R-UI-013](../spec/api-and-ui.md#r-ui-013--copy-and-move-dialog)) takes generic repositories as targets of files
and repositories of the source's format as targets of whole versions, where the format list says `copies`; the result's `versions` is its
report in such a format ([Q-STOR-766](../spec/storage.md#q-stor-766--a-copys-result-names-each-version-it-took-or-refused)). A version's
**Copy to…** opens the same dialog from [package-version.ts](../../web/src/app/features/packages/package-version.ts).

The trash can ([R-UI-014](../spec/api-and-ui.md#r-ui-014--trash-can)) lives in
[features/repositories/trash/](../../web/src/app/features/repositories/trash/), over [trash-api.ts](../../web/src/app/api/trash-api.ts):

| File | Responsibility |
|---|---|
| [trash-list.ts](../../web/src/app/features/repositories/trash/trash-list.ts) | the table of deletions, one repository's or every one's; a row's details, **Restore**, **Restore and replace**, **Delete permanently**, the restore's job and what it did (`showRestored`, for a request and a job alike); reads itself again (`live()`) |
| [repository-trash.ts](../../web/src/app/features/repositories/trash/repository-trash.ts) | `…/repositories/{key}/trash`: the description from `GET /api/v1/trash-can/settings`, the path filter, the permissions anywhere in the repository |
| [trash-deletion.ts](../../web/src/app/features/repositories/trash/trash-deletion.ts) | `…/repositories/{key}/trash/{id}`: one deletion's files with **Load more**, linked from a row's "and N more files" (Q-UI-2091) |
| [admin-trash.ts](../../web/src/app/features/repositories/trash/admin-trash.ts) | `/admin/trash`: every repository's deletions and **Empty trash can** (`POST /api/v1/trash-can/purge`) |
| [trash-model.ts](../../web/src/app/features/repositories/trash/trash-model.ts) | a deletion's name, its commit's hash as a detail, the days kept, the cause, a restore's outcome and refusals, and the delete dialog's sentence (`deleteFate`), which `remove` in repository-content.ts uses |

```mermaid
flowchart LR
  RC["repository-content.ts<br/>menu: Trash can; delete dialog"] --> TS["GET /trash-can/settings"]
  RT["repository-trash.ts"] --> TL["trash-list.ts"]
  AT["admin-trash.ts"] --> TL
  TL -- "and N more files" --> TD["trash-deletion.ts"]
  TD --> OPS
  TL --> OPS["GET /trash-can/operations, /items"]
  TL --> RES["POST /trash-can/restorations"]
  TL --> DEL["DELETE /trash-can/items"]
  AT --> PUR["POST /trash-can/purge"]
```

## What the generic layer needs of the decision point

The service takes the request's `edge.Access` through the three-method interface `files.Access`:

| Method | Why |
|---|---|
| `Decide(ctx, coordinate)` | every file and listing decision; the endpoint ceiling of R-EP-013 applies inside it, from the subject |
| `PathsAllowed(ctx, base, action, paths, classify)` | the entries of a listing, the items of a subtree and the `overwrite` question, on the request's index, without an audit event per refused entry; `classify` gives each path its format's package and version |
| `Index()` | the index a format's rule in a write transaction is decided on: the ownership question of `CheckRemoval` |
| `RecordAllowed(ctx, tx, coordinate, decision)` | the audit row of an allowed write, in the item store's transaction |

A key the grant index does not hold yet (a repository created through another replica) is made known when the entry point begins
the request's index (`Decider.Begin(ctx, sub, key)`, R-ARCH-011 step 2, Q-ARCH-40).

## Tests

| Tier | Where | Proves |
|---|---|---|
| unit | [internal/files](../../internal/files/files_test.go), [internal/items](../../internal/items/items_test.go), [edge](../../internal/api/edge/) (`content_test.go`, `conditional_test.go`, `digest_test.go`, `links_test.go`), [rawfiles](../../internal/api/rawfiles/) (`rawfiles_test.go`, `access_test.go`), [httpserver/content_test.go](../../internal/httpserver/content_test.go) | the generic layer's decisions on one holder and the post-body re-check, the content response (R-ARCH-007 headers, 200/206/304/412/416, HEAD without an open, abort on a failed body, counting), range and conditional rules, `Repr-Digest`, the item description, the directory index escaping, invalid paths before everything else, one index per request, route parity with the document, the content header wrapper |
| unit | [files/sidecars_test.go](../../internal/files/sidecars_test.go), [sidecar](../../internal/sidecar/sidecar_test.go), kit check 26 ([kit_sidecars_test.go](../../internal/formats/formattest/kit_sidecars_test.go)) | the checksum files: the path rule, the hex answer, the parse, both decisions, pending and recorded declarations; in memory, milliseconds |
| unit | [files/copy_source_test.go](../../internal/files/copy_source_test.go) | every gate of a download refuses a copy and a move with its code, the writer's pass, what the source keeps, a replaced file, no message with an unreadable path, the target's upload limit, a hidden target and trash repository |
| unit | [files/queued_test.go](../../internal/files/queued_test.go), [jobs/request_key_test.go](../../internal/jobs/request_key_test.go), [items/job_guard_test.go](../../internal/items/job_guard_test.go) | the key of a queued copy, move, restore and delete per option and caller, and the trash can's entries in a hidden repository; in memory, milliseconds |
| unit | [files/copy_test.go](../../internal/files/copy_test.go), [items/copy_unit_test.go](../../internal/items/copy_unit_test.go), kit check 31 ([kit_copy_test.go](../../internal/formats/formattest/kit_copy_test.go)) | the copy's mode by the target's format, a refused item refusing its unit, the target paths of a folder's files, a rename only with a closure; the kit copies the test format's version into a second repository; milliseconds |
| unit | [files/elsewhere_test.go](../../internal/files/elsewhere_test.go), [formathost/copy_elsewhere_test.go](../../internal/formathost/copy_elsewhere_test.go) | a copy, a dry run and a restore that have to ask an upstream become their job where the replica asks none, before a charge; a copy refused whole stays a request |
| integration | [helmremote/copy_on_api_test.go](../../test/integration/helmremote/copy_on_api_test.go), [npm/copy_on_api_test.go](../../test/integration/npm/copy_on_api_test.go) | the same on a replica `api` with a `worker`: the worker fetches and probes, the check's answer for a holder of `deploy` and of `manage` |
| integration | [copy_test.go](../../test/integration/files/copy_test.go) (`TestR_STOR_019_CopyAndMove`) | a repeated copy unchanged without nesting and without an object-store request, dry runs without `deploy` and without `delete`, the quota, generic into a format (`not_a_package`), a move with `artifact.moved`, a move the source's format refuses, the job `items-copy`; under a second of subtests, files of a few bytes |
| unit | [files/deploy_checksum_test.go](../../internal/files/deploy_checksum_test.go), [rawfiles/deploy_checksum_test.go](../../internal/api/rawfiles/deploy_checksum_test.go) | the deploy by checksum: a link, a hidden referrer answered as unknown content, a `sha-512` mismatch, the malformed explicit form, the upload limit and a virtual's target, the transparent form linked or uploaded, switched off, the download recorded on the source; the header's forms |
| integration | [deploy_checksum_test.go](../../test/integration/files/deploy_checksum_test.go) (`deployByChecksum`, on the stack of `TestR_STOR_020_ItemProperties` with repositories and users of its own) | both forms without an object-store write, an unreadable referrer answered byte for byte as a random digest, `201` before the body (no `100 Continue`) over a raw connection; about 0.3 s, one file of 12 bytes |
| integration | [oci_copy_test.go](../../test/integration/files/oci_copy_test.go) (`TestR_OCI_059_ASignedIndexIsPromotedWithItsSignatures`) | a signed index promoted through the version route: the pull through the target, its referrers and tags, its rows, the signature attachments and the trust job's wake-up, no object-store request, a dry run without `deploy`; about 1 s, eleven items of a few hundred bytes |
| integration | [ociremote/copy_test.go](../../test/integration/ociremote/copy_test.go) (`TestR_OCI_059_ARemoteCopiesWhatItCachedAndRefusesWhatNoClientPulled`) | a copy out of an OCI remote: an image pulled whole promoted under another name, a half-pulled index refused with `oci_not_cached`, the promotion's wake-up of `vuln-grade`; about 2 s past the area's stack, two replicas, the stub's images of a few KiB |
| integration | [test/integration/files](../../test/integration/files/) | E1.4 (201 then 200, a range of 100 bytes, digest mismatch, `evil.svg`), the checksum files (`TestR_STOR_010_ChecksumFiles`: the four reads, an upload after and before the file, another uploader, the bound of 10,000 and the sweep; about 4 s, bytes), R-GENERIC-002 to -007, hidden existence byte for byte, the overwrite permission, listings filtered by grants, folder and job deletes, statistics and activity, the 500 MiB upload through the spool (heap and spool file measured), a download cut at the shutdown deadline and resumed on another replica, uploads during a rollout restart, concurrent writers and the folder protocol, the item store's commit order and rollback and the delete hooks ([items.md](items.md)), the repository API (contract suite of E1.6, validation, ETag views, merge patch, delete job, idempotency across replicas) |

Run the area with the shared stack:
`set -a; . .dev/integration/env; set +a; go test -count=1 -tags integration ./test/integration/files/...`.
Every replica of the suite is a whole web request path with its own pools, change log, grant index, blob store and spool, behind
the middleware chain and the real handlers; only the authentication stage is a test double (a bearer name is a principal).
Valkey is not part of it: nothing in the transfer needs it.

## Decisions

[Q-STOR-17 to Q-STOR-21, Q-STOR-143 to Q-STOR-146, Q-STOR-640 to Q-STOR-642, Q-STOR-741 to Q-STOR-743, Q-STOR-751 to Q-STOR-755](../spec/storage.md#decisions), [Q-ARCH-40 to Q-ARCH-43, Q-ARCH-206 to Q-ARCH-208](../spec/architecture.md#decisions),
[Q-GENERIC-6](../spec/formats/generic.md#decisions), [Q-API-32 to Q-API-34](../spec/api-and-ui.md#decisions).
