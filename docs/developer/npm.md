# npm format

The npm registry format ([spec/formats/npm.md](../spec/formats/npm.md)). This page grows with the format: each work package adds
its section. Built: the format itself (routes, classification, error shape, setup snippets), the local repository end to end
(publish, the package documents and their validators, tarball downloads, dist-tags, unpublish, whoami and ping, the serve-time check and the
removal hooks), the remote class with its mirror ([mirror.md](mirror.md)) and the virtual class with the merge, the data port and its
PostgreSQL implementation, the leaf libraries every part builds on, the exposure adapter with the filter of documents on endpoints with
rules (R-NPM-048), the format's settings as the `npm` member of the repository document (Q-NPM-59), the security audit in mode `local`
from Quader's own advisory data and in mode `forward` through remote and virtual repositories (R-NPM-038, R-VULN-017), the keys and
attestations endpoints with Quader's registry signatures of local versions ([Signatures](#signatures-signaturesmd-r-sig-028)), the
record of a remote fill's version ([Remote fills record the version](#remote-fills-record-the-version)), and the guide of every npm
variant (R-NPM-041, R-UI-049), `npm deprecate` (R-NPM-018, the metadata `PUT`) the search `-/v1/search` ([Search](#search), R-NPM-037) and the external dependency rewrite of a virtual repository
([External dependencies](#external-dependencies), R-NPM-034).
Not built: the endpoints R-NPM-043 defers, which answer 404 to a `GET`, `PUT` or `DELETE` and 501 to a `POST` (`handleDeferred` in
[routes.go](../../internal/formats/npm/routes.go)).

## Package layout

```text
internal/formats/npm/
├── format.go        the Format: Descriptor (catalog facts, data port, limits), Names, Match, Classify, PackageDocumentPath
├── routes.go        the whole endpoint map of R-NPM-001 with the name of every handler; op() wraps each handler
├── match.go         the grammar of the escaped paths (names in one or two segments, the markers - and -rev, the deferred families)
├── paths.go         file names and item paths of a version (TarballPath, SigstorePath, VersionOfFile); StoredPath (Q-NPM-129)
├── errors.go        WriteError: the native error body, the 401 challenge, the access-log fields npm-command and npm-session
├── publish.go       the publish handler (F1), publishVersion (the steps after the body), Inspect, the acknowledged retry, the shadow check
├── deploy.go        RawDeploy: a .tgz through /files/ is a publish (R-NPM-036); readDeploy, the canonical path
├── hooks.go         OnCommit of a tarball and of a provenance bundle; claim(), the ownership helper of every write
├── hooks_remove.go  OnItemsRemoved (the unpublish of a version), OnItemsRestored, removeVersions
├── servecheck.go    ServeCheck: a tombstoned or withheld version is 404 on the tarball route and on /files/
├── handlers_document.go  GET {name}, {name}/{ref}: validator, rendition cache, rendering; ?write=true
├── handlers_tarball.go   GET {name}/-/{file}: the item with the headers of an immutable file
├── handlers_disttags.go  the dist-tag read and writes
├── handlers_unpublish.go the three unpublish requests; mayDelete decides every removed file (Q-NPM-83)
├── handlers_identity.go  whoami and ping
├── handlers_deprecate.go the metadata PUT of npm deprecate (R-NPM-018): versions[v].deprecated only, a copied version's with manage, one revision; 400 for a body without versions
├── handlers_audit.go     the security audit: the dispatch by mode, the forwarder, the bounds of the body, the forwarded set, the forward and npm 6's endpoints (R-NPM-038)
├── handlers_audit_local.go   the audit in mode local, from Quader's own advisory data: the mode of a repository, the answer and its notice (R-VULN-017)
├── handlers_audit_ranges.go  vulnerable_versions as node-semver text, the pre-release completion, the adapter the audit hands to the matcher (R-VULN-017)
├── search.go        the search (R-NPM-037): the qualifiers and bounds, the members, the decision of each name, the answer
├── lookup.go        LookupVersion, the build tool's lookup the management API hands over (R-NPM-039): the members, the caller's read
├── reindex.go       StoredTarballs, the reader of the reindex: a publish's pass with the replica's publish limits (R-NPM-035)
├── external.go      the external dependency rewrite (R-NPM-034): npm.externalDependencies, the rewrite, the route -/external/ handed to a generic remote
├── tags.go          the dist-tag rules of R-NPM-016 on the SemVer order
├── exposure.go      the exposure adapter (ranges, dimensions) and the filter of rows and documents (R-NPM-048)
├── versions.go      filterOf: the endpoint's filter of a local document's rows (R-NPM-048)
├── store.go         the data port (Store), with marked blocks for the work packages that add to it
├── bind.go          Format.Bind: the settings and the metrics of one replica, kept per Host
├── rev.go           Rev: the _rev of a document and the rev of a write (R-NPM-009)
├── setup.go         the client setup snippets (R-NPM-041)
├── guide.go         the guide (R-NPM-041, R-UI-049): the section table over the embedded texts of guide/
├── guide/           one Markdown template per section (what-local, what-remote, what-virtual, configure, …, troubleshooting)
├── name/  semver/  manifest/  tarball/   the leaf libraries (below)
├── document/        the renderings (full, abbreviated, single version), the ETag, content negotiation, gzip; a leaf
├── publish/         the streaming reader of the request body and the checks of R-NPM-007 step 3 that need no state
├── rows/            the values of the data port: a leaf the format and the data package share
└── npmtest/         the in-memory twin of the data port, for the conformance kit and tests without PostgreSQL
internal/formatdata/npm/   the data port's implementation (SQL in internal/meta/postgres/queries/npm_local.sql; the search's columns
                           and statements in search.go and npm_search.sql; the lookup's in lookup.go and npm_lookup.sql; the
                           reindex's in reindex.go and npm_reindex.sql)
internal/api/v1/npm_versions.go  getNpmVersion: the request of the format for the lookup, the answer (R-NPM-039)
internal/audit/events_npm.go   every audit event type of R-NPM-044
```

The sub-packages `name`, `semver`, `manifest`, `tarball` and `publish` are leaves: the standard library and [internal/errs](../../internal/errs/) (and
their siblings; `tarball` also the bounded readers of [internal/formats/untrusted](../../internal/formats/untrusted/)). The format import rule of R-ARCH-008
([archtest](../../internal/archtest/imports.go)) allows exactly that inside a format's own tree, so a leaf that grows an import of another layer fails
`go test ./internal/archtest/...`. `rows`, `semver`, `manifest` and `tarball` are leaves of the layer table too ([layers.go](../../internal/archtest/layers.go)):
the domain package `internal/formatdata/npm` may import them (the job of R-NPM-050 reads a cached tarball with `tarball.Validate`), which it may not do
with any other package of the format.

## The format

| Question | Where |
|---|---|
| What does the format declare? | `Descriptor()` in [format.go](../../internal/formats/npm/format.go): the local class (remote and virtual join with their adapters), layout `npm`, default upstream and cache periods, pattern subject `name`, `OwnershipDefault: enforce`, property prefix `npm.`, `DataPort: Store`, `MaxDocumentBytes` 128 MiB, the limits of a `package.json` |
| How is a path matched? | `Match` = `formats.MatchRoutes` on the route table, then `name.ParseEscaped` on the name the matcher found: the name is decoded exactly once (R-NPM-002), a second layer of escapes is 400 `npm_invalid_name` for every route |
| How is a path classified? | `Classify` ([R-NPM-003](../spec/formats/npm.md)): `<name>` and `<name>/<ref>` metadata, `<name>/-/<file>` content (tarball and `.sigstore`), `-/…` computed; what it cannot read is metadata (R-REPO-003) |
| How is an error rendered? | `WriteError`: `{"error","message","code"}`, `Content-Type: application/json`; a 401 carries the stage's challenge or `Basic realm="quader"` and never `otp` or `ipaddress` (R-NPM-004) |
| What is logged and counted? | `op()` records `npm-command` and `npm-session` through `observability.RequestInfo.SetField` and counts `quader_npm_requests_total{class,operation,status}`, `quader_npm_request_duration_seconds{class,operation}`; the retry counter is `quader_npm_publish_retries_acknowledged_total{repo}` |
| Where do the settings and the metrics come from? | `Bind(host, cfg, metrics)` is called by the composition root with the Host it built; handlers find the replica by `rq.Host`. A Host nobody bound (the kit's) runs on the defaults without metrics |

## The routes

[routes.go](../../internal/formats/npm/routes.go) is the complete table of R-NPM-001, written once. Another work package adds a handler file and never edits it.

| Route (`npm.` prefix) | Method, path below the registry URL | Kind, action | Handler | State |
|---|---|---|---|---|
| `root` | GET `` | computed, read | `handleRoot` | built (200 `{}`) |
| `document.get`, `version.get` | GET `{name}`, `{name}/{ref}` | metadata, read | `handleDocument`, `handleVersion` | built |
| `tarball.get` | GET `{name}/-/{file}` | download, read | `handleTarball` | built |
| `publish` | PUT `{name}` | upload, deploy | `handlePublish` | built |
| `unpublish.put`, `unpublish.delete`, `unpublish.tarball` | PUT, DELETE `{name}/-rev/{rev}`, DELETE `{name}/-/{file}/-rev/{rev}` | delete, delete | `handleUnpublish*` | built |
| `disttags.get`, `disttag.put`, `disttag.delete` | GET `-/package/{name}/dist-tags`, PUT, DELETE `…/{tag}` | metadata read; admin deploy | `handleDistTags`, `handleDistTagSet`, `handleDistTagDelete` | built |
| `ping`, `whoami` | GET `-/ping`, `-/whoami` | volatile, read (they answer by who asks, kit check 38) | `handlePing`, `handleWhoami` | built |
| `audit.bulk` | POST `-/npm/v1/security/advisories/bulk` | volatile, read | `handleAudit` | built ([Security audit](#security-audit)) |
| `audit.legacy` | POST `-/npm/v1/security/audits`, `…/audits/quick` | volatile, read | `handleAuditLegacy` | built (501) |
| `search` | GET `-/v1/search` | volatile, read (the hits are the caller's) | `handleSearch` | built ([Search](#search)) |
| `external.get` | GET `-/external/{remote}/{path}` | download, read | `handleExternal` | built ([External dependencies](#external-dependencies)) |
| `deferred.get`, `.put`, `.delete`, `.post` | every path of the families npm defines and Quader does not implement | computed or admin, read | `handleDeferred` | built (404; 501 for POST) |

The deferred families (R-NPM-043) are one matcher (`matchDeferred`): `-/user`, `-/v1`, `-/npm`, `-/org`, `-/team`, `-/all`, `-/external`, `-/stage` and `-/package/{name}/access|visibility|collaborators`,
without the audit paths, `GET -/v1/search` and `GET -/external/…`, which have routes of their own (`isAudit`, `matchOp("v1", "search")`, `matchExternal`); a `GET` of an audit path is 405 with `Allow: POST`.
Each family answers GET, PUT and DELETE with 404 and POST with 501, because npm's fetch layer retries a GET and a PUT on a 5xx and never a POST.

The reads serve every class of the format (local, remote, virtual). Every route whose action is not `read` has `Classes: local` (`buildRoutes`): a remote
repository answers 405, which `WriteError` words as `npm_class_not_writable`, and the dispatcher sends every write kind addressed to a virtual repository to its deployment target
(`redirectClass` in [dispatcher.go](../../internal/api/dispatch/dispatcher.go); 405 `no_deploy_target` without one, R-NPM-029, R-REPO-021).

To add a route: add it to `buildRoutes` with an example that no other route of its method matches (`formats.Validate` checks), a matcher in `match.go` if the grammar is new, and a handler
method; then a content case or a change case in [conformance_test.go](../../internal/formats/npm/conformance_test.go) (the kit refuses a route without one).

## Publish

`PUT {name}` (R-NPM-007, flow F1). The order is fixed by what must not hold a resource while bytes arrive (R-NPM-046):

```mermaid
flowchart TD
    A[authorize deploy on the name] --> B[scan the body: spool the tgz and the bundle, hold the metadata]
    B --> C[Request: name, one version, one tag, attachments, announced digests]
    C --> D[CheckDigests: 409 on a mismatch]
    D --> E[validate the tarball from the spool, identity, consistency]
    E --> F[authorize with the version]
    F --> G{VersionFacts}
    G -->|tombstone| X1[409 npm_version_unpublished]
    G -->|live| R{retry of this publish?}
    R -->|yes| ACK[audit retry_acknowledged, 201 + npm-notice]
    R -->|no| X2[409 npm_version_exists]
    G -->|new| S[shadow check, no transaction]
    S --> T[commit the tarball: OnCommit in the item transaction]
    T --> U[commit the bundle, if any]
    U --> V[201 with the rev]
```

- **The order before the body.** `handlePublish` authorizes the name, asks the ownership rule read-only through `Host.CheckOwnership` (`precheckOwnership`: a change of the package, never a claim; `FirstVersion` from the live versions; Q-NPM-56, Q-ARCH-226), and checks `Content-Length` against `bodyLimit`. A caller who may not write the package costs no spool and no validation. The commit decides again.
- **The body cap** is `bodyLimit`: the base64 form of `max_tarball_size` plus `bodySlack`, which is the scanner's metadata budget (768 KiB) plus the base64 form of a 256 KiB bundle, 1,110 KiB in all (Q-NPM-53); `TestR_NPM_007_BodyLimitHoldsEveryPartAtItsLimit` pins the sum.
- **The shadowing check and the commit.** `shadowCheck` reports `skipped` when the repository held a live version. `publishCommit.shadowSkipped` makes `commitVersion` refuse a first version with 503 `shadow_check_unavailable` and `Retry-After`: an unpublish took the last version in between, and R-REPO-048 has not been asked (Q-REPO-118).
- **The body is a stream.** [publish/scan.go](../../internal/formats/npm/publish/scan.go) reads the JSON byte by byte for the metadata (budget 768 KiB, depth 64, a duplicate member or data after
  the document is an error) and pipes the `data` string through a base64 decoder into `Ingestor.Spool`; the spool hashes in one pass. `FuzzPublishScanner` and the 96 MiB streaming test
  pin the memory bound. The sink for a second `.tgz`, an unknown suffix or an oversize attachment answers before the rest is read.
- **`Request`** ([publish/request.go](../../internal/formats/npm/publish/request.go)) applies the checks of step 3 that need no state: the name equals the path's and is valid for a new package, one version (`semver.Clean`
  then `semver.Parse`, no build metadata), one tag (`semver.ValidateTag`), the manifest names that package and version and holds no NUL (jsonb cannot store one), the tarball and at most one bundle with their declared lengths, and a sha512 or shasum to check.
- **`OnCommit`** ([hooks.go](../../internal/formats/npm/hooks.go)) runs in the transaction of the item. Order: `EnsureLocked` (the package row lock), `claim` (ownership, R-AUTHZ-018), `AutoClaim` on a first version
  (R-REPO-023), `InsertVersion` (raises `rev_seq`), properties `npm.name`, `npm.version`, `npm.scope`, `Store.Tags`, the tags by `tagAfterPublish`, `Store.Publish`, the signal `metadata_changed`.
  A tombstone, a live number and a look-alike name each abort the transaction with their 409 or 400.
- **The acknowledged retry** is decided from PostgreSQL alone (`Store.VersionFacts`: publisher, age on its clock, integrity, tag) plus the stored bundle's SHA-256, so every replica decides alike. A retry that races
  its original reaches the commit with identical bytes: the item store reports an identical commit, the hook does not run, and the handler decides again from the committed facts.
- **The ownership helper.** `f.claim(ctx, writer, op, package, version, firstVersion)` is the one place a write of npm asks the ownership question: `opPublish` (claims a first version), `opDistTag`, `opDeprecate`
  (deploy) and `opUnpublish` (delete). The handlers of dist-tags, unpublish and deprecation call it under the package row lock.
- **What is deliberately not done:** a provenance bundle is stored, linked and not read; a refused publish stores nothing except a bundle-less version when the second commit fails (Q-NPM-22); an upload through the screen's content route to an npm repository, file or folder, is refused with `409` before its body is read (Q-ARCH-223; `OnCommit` refuses one that reached it by another road, Q-NPM-24).

**A deploy through `/files/`** (R-NPM-036, Q-NPM-96, [ADR-337](../decisions.md#adr-337--the-format-contract-gains-the-deploy-through-files-that-a-format-publishes-itself)). npm is a `formats.RawDeployer`: the files handler ([handler.go](../../internal/api/rawfiles/handler.go) `formatDeploy`) hands a `PUT` to the dispatcher's route `npm.files.deploy` ([dispatch/files.go](../../internal/api/dispatch/files.go)), which runs the coarse check, the class rules and the write gate and calls `RawDeploy` ([deploy.go](../../internal/formats/npm/deploy.go)). It refuses another file type before the body, prechecks a version path as a publish of that package, spools the body, reads the request from the tarball (`readDeploy`: `validateTarball`, then `publish.FromTarball`, then the canonical path), and continues with `publishVersion`, the same code `handlePublish` ends with. The answer is the files handler's (`deployed`: 201, or 200 for the acknowledged retry, with the item, and the publish's `npm-notice`); a refusal is a problem document with npm's code. A deploy into a virtual repository is moved to its deployment target by the dispatcher (`redirectClass`), so `RawDeploy` publishes there, also through a virtual repository of a format served at `/files/` whose target is npm (`writeFormat`, R-REPO-021); a remote repository's refusal is the dispatcher's 405, whose `Allow` comes from `filesShaped.allowOn`, `repository.FilesMethods` (what `/files/` serves there, `GET, HEAD, DELETE`), not from npm's protocol routes, whose paths are not those of `/files/`. The browser side is `NpmApi` ([npm-api.ts](../../web/src/app/api/npm-api.ts)), which reads the tarball's name and version with `readNpmManifest` ([npm-tarball.ts](../../web/src/app/api/npm-tarball.ts)) only to address the upload and sends it with the upload token of `ScreenPublish` (`UploadTransfer.sendForAnswer`, so the answer's `npm-notice` header becomes `NpmPublished.notice`), and the dialog [npm-upload-dialog.ts](../../web/src/app/features/repositories/content/npm-upload-dialog.ts) ([api-and-ui.md](../spec/api-and-ui.md) Q-UI-1879).

## Documents

`GET {name}` and `GET {name}/{ref}` (R-NPM-009 to R-NPM-014, flow F2). A document is never stored: it is rendered from the rows of one statement and cached per replica
under a key that holds everything it depends on (Q-NPM-10, Q-NPM-26).

```mermaid
flowchart TD
    A[authorize read on the name] --> B[Packages.Package: packages.rev_seq, one indexed lookup]
    B --> C{package row?}
    C -->|no| N[404]
    C -->|yes| D[ETag from the inputs, no rendering]
    D --> E{If-None-Match matches?}
    E -->|yes| F[304: ETag, Vary, Cache-Control]
    E -->|no| G{rendition cache: key with rev_seq, variant, encoding, base URL, endpoint, exposure, settings, render version}
    G -->|hit| H[200 from the cached bytes]
    G -->|miss| I[Store.LocalDocument: rev_seq, tags, versions, README in one statement]
    I --> J{a live version?}
    J -->|no| N
    J -->|yes| K[render, keyed and validated by the revision of the rows read]
    K --> H
```

| Question | Answer |
|---|---|
| Which form? | `document.Negotiate(Accept)`: abbreviated when `application/vnd.npm.install-v1+json` has a higher q than `application/json` (a wildcard counts for `application/json`); `?write=true` is the full form whatever Accept says |
| What is in the ETag? | `document.Inputs.ETag()`: repository, package, `rev_seq`, variant, base URL, endpoint, exposure fingerprint, `serving_version` and `npm.abbreviated_time`, and `document.RenderVersion` (npmRenderVersion), length-prefixed and hashed; weak. No input is per replica |
| What must I do when I change the bytes a rendering produces? | Increment `document.RenderVersion` in the same change, or a replica of the old release and one of the new share a validator for different bytes |
| Where are the links? | In the cached bytes. `Options.TarballPrefix` is `Links(rq).Path(name + "/-") + "/"`, built from the response base URL, which is in the key and the ETag, as are the endpoint and its exposure fingerprint |
| And on an endpoint with exposure rules? | The rows are filtered between the read and the rendering ([Exposure](#exposure)); the rendition is cached under the key that holds the endpoint and the fingerprint, so a rule change misses it and fails every earlier ETag |
| What is cached? | The identity form; the gzip form is made from it once. Each entry starts with the 8 bytes of `time.modified`, so `Last-Modified` needs no query |
| Why is `If-Modified-Since` ignored? | A date can validate bytes that differ (R-NPM-013); the handler never reads it |
| What does `?write=true` do? | Reads the rows in the request, renders the full document with its `_rev`, never caches it, no ETag, `Cache-Control: no-store` |
| What is in the versions? | The stored manifest with `dist.tarball` added, `dist.signatures` from Quader's served registry signatures (none for a version without one, signatures.md R-SIG-050), `deprecated` from the column, no `readme`; SemVer order (Q-NPM-31) |

[document](../../internal/formats/npm/document/): `FullDocument`, `AbbreviatedDocument`, `VersionDocument` (one version, exactly the entry of the full document), `Negotiate`, `Inputs.ETag`, `IfNoneMatch`,
`AcceptsGzip`, `Gzip`. Rendering 1,000 versions takes about 21 ms (`BenchmarkR_NPM_010_RenderThousandVersions`); over the integration stack a miss takes 40 to 60 ms and a hit 3 ms.

## Tarballs and the serve-time check

`handleTarball` finds the version in the file name (`VersionOfFile`, canonical or 404), authorizes `read` on the package and version, looks the item up at the canonical path and hands it to
`Items().Serve`, which runs `ServeCheck`, the strong ETag, the conditionals, Range and the statistics of R-STOR-012. The handler adds one thing: `immutableWriter` sets
`Cache-Control: private, max-age=31536000, immutable` on the status line of a 200, 206 or 304 (Q-NPM-28).

`ServeCheck` ([servecheck.go](../../internal/formats/npm/servecheck.go)) runs for every stored item the core serves, `/files/` included. For a local repository it classifies the path and, for a tarball or a
bundle of a version, decides on the tombstone: a tombstoned version is the 404 of a missing resource. The item lookup of the download reads the tombstone in its own statement
(`ServeFactsKey` names it, `ItemRef.Facts` carries it, [download-statements.md](download-statements.md)); `Store.Tombstoned` is the fallback of a route that passed no key. For a remote repository the same holds for the facts of
the version (`Store.TarballFacts`), and `BeforeArtifactWith` ([remote.go](../../internal/formats/npm/remote.go)) is the gate on the facts of the lookup. It keeps no state; a tombstone written on any replica refuses the next request on every other.

## Dist-tags

`handleDistTags` reads the tag map (`Store.DistTags`, 404 for a package without a document). The writes (`handleDistTagSet`, `handleDistTagDelete`) authorize `deploy`, check that the package row exists
(a write never creates a package), then in `Host.Write`: `EnsureLocked`, `f.claim(opDistTag)`, the live versions (`Store.LiveVersions`), the tags under the lock (`Store.Tags`), the change, `BumpRevision`
(the clock for `modified_at`), `Store.SetTag` or `DeleteTag` (which write the audit event) and the `metadata_changed` notification. A write that changes nothing writes nothing (Q-NPM-29). The tag rules
(`semver.ValidateTag`, `tagsAfterRemoval`) are in [tags.go](../../internal/formats/npm/tags.go).

## Unpublish

```mermaid
sequenceDiagram
    participant C as npm
    participant H as handleUnpublishPut
    participant W as Host.Write (one transaction)
    participant I as items.RemoveIn
    participant K as OnItemsRemoved
    C->>H: GET name?write=true, then PUT name/-rev/rev with the document
    H->>H: mayUnpublish: delete, the merged rev, the package exists
    H->>H: keptVersions: only the keys of versions, streamed, each once, at most 100,000
    H->>W: EnsureLocked
    W->>W: claim(opUnpublish), LiveVersions, remove = live minus body
    W->>W: nothing to remove: 200 with the current rev; rev stale: 409
    W->>I: DeleteItems(tarball and bundle path of each version)
    I->>K: the removed items, in this transaction
    K->>K: tags without the versions, Tombstone (integrity, journal entry), version rows deleted, BumpRevision, notify
    W-->>C: 200 {ok, rev}
    C->>H: DELETE name/-/file.tgz/-rev/rev: 200, nothing changes
```

`OnItemsRemoved` ([hooks_remove.go](../../internal/formats/npm/hooks_remove.go)) is the whole unpublish; the route only decides and removes the files. It therefore also serves a raw delete through `/files/`
and the items API. Its writer is bound to no request and asks no ownership question: for a raw delete the generic layer asked it before, in the same transaction, through
`FilesSeam.CheckRemoval` (every package of the removed files, in name order under `EnsureLocked`, `delete`, Q-AUTHZ-161; `TestR_AUTHZ_018_RawRemovalsAskOwnership`). A raw path
of an npm repository is decided on the package and the version `Classify` gives it, and the repository's name patterns are matched against that package (Q-AUTHZ-160).
`removeVersions` takes versions out of a locked package: tags first (the format holds the SemVer order), then `Store.Tombstone` for the versions the document holds, then `TrashOrDeleteVersion`. A version
that is stored and tombstoned (a restore's replay sets the tombstone before the files go, R-NPM-047) loses its row and keeps its tombstone. The route calls `removeVersions` itself for a version whose files were not there. `OnItemsRestored` clears the
tombstone of a version that is stored again with the integrity the tombstone holds, and gives a package without `latest` the highest version, also when the replay removed the tombstone before it (the trash can is P1; the kit drives it). A restored provenance bundle whose tarball is gone
brings no version back: `keepOut` puts the version into the trash can again (Q-NPM-136).

## Exposure

R-NPM-048, R-EP-018; decisions Q-NPM-38 to Q-NPM-40 and Q-NPM-16. [exposure.go](../../internal/formats/npm/exposure.go) is the adapter
`Format.Exposure()` returns and the filter the handlers call. The view is `rq.Endpoint.Exposure`, which the dispatcher reads from the
request's index ([endpoints.md](endpoints.md#package-formats-on-an-endpoint-r-ep-018-r-ep-019)); `viewOf(rq)` returns it, nil on an
endpoint without rules, and a view that exposes nothing for an endpoint with rules that has none.

| Part | Does |
|---|---|
| `ValidateRange` | `semver.ParseForExposure`: node-semver's strict syntax, accepted with and without `includePrerelease`, at most 4096 bytes; the message is a field error of the rule API |
| `InRange` | `semver.ParseNode(v, false)` (the grammar of document versions, Q-NPM-15); which version is a pre-release is the view adapter's `Prerelease` (`semver.Parse`, the grammar of the order, Q-API-433), which the catalog's versioning asks; a range is evaluated with `includePrerelease`, so the rule's `prereleases` flag decides pre-releases. Parsed ranges are kept in a memo of the format (at most 4,096, cleared when full): the decision point asks `InRange` per version and rule |
| `exposedVersions`, `exposedTags` | The one decision: the versions the view exposes; the tags that stay (name admitted, version exposed, never moved); `latest` kept when exposed, else the highest exposed release, else the highest exposed pre-release; a missing `latest` computed the same way |
| `exposeRows` | The filter of a local document's rows before rendering: versions, tags, and the README of a moved `latest` cleared (Q-NPM-39). `time`, `maintainers` and the top-level fields are then rendered from what remains |
| `filterDocument` (npm's own function; the contract has none, Q-ARCH-257) | The filter of a merged or rewritten document (`{name}` full or abbreviated, `{name}/{version}`): members read like `JSON.parse` (a repeated member takes its last value at its first place), `versions`, `time`, `dist-tags` and `maintainers` filtered, the top-level fields of a moved `latest` taken from its entry or removed, other members kept (Q-NPM-40); another path is an internal error, never an unfiltered answer |
| `readOnly` | `?write=true` on an endpoint with rules: decided as `read` plus `deploy`, which the ceiling refuses with `403 endpoint_read_only` and audits |

What the handlers do on an endpoint with rules, each in a block marked `>>> WP2.9 exposure`:

| Handler | On an endpoint with rules |
|---|---|
| `handleDocument` | `?write=true` is `readOnly` |
| `serveRendering` | `exposeRows` between `rd.read` and `rd.render`; nothing exposed is `notFound()`; the key and the ETag are unchanged, they held the endpoint and the fingerprint already |
| `handleVersion` | a hidden version is `notFound()` before any lookup; a tag reads the whole document, filters it and takes the tag's version from the filtered tags (`latest` is the moved one) |
| `handleDistTags` | the tags of the filtered rows of the whole document (the moved `latest` needs the exposed versions) |
| `handleTarball` | after `Authorize` (whose ceiling decides the version), the view repeats the decision before the item lookup |

The remote and virtual handlers call `f.exposure.filterDocument(ctx, p, doc, viewOf(rq))` on the rewritten or merged package document before compression
(`exposedDocument` in [handlers_remote.go](../../internal/formats/npm/handlers_remote.go)), read the dist-tag map from the filtered document, and key the rendition and the
ETag with `rq.Endpoint.Name` and `rq.Endpoint.ExposureFingerprint`; a tarball repeats the version check (`hiddenVersion`). The test on the R-EP-012 fixture of a virtual
repository with a remote member is `TestR_EP_018_ACustomersEndpointOnAVirtualRepositoryWithARemoteMember` ([exposure_virtual_test.go](../../test/integration/npm/exposure_virtual_test.go)).

## Remote and virtual repositories

The remote class (R-NPM-023 to R-NPM-027) and the virtual class (R-NPM-028 to R-NPM-033). Both serve one **full** document and derive
everything else from it; neither renders from rows.

```text
internal/formats/npm/
├── remote.go          Format.Remote(): the RemoteAdapter (UpstreamRequest, PrepareFill, OnFill, Rewrite, ExpectsType, BeforeArtifact)
├── virtual.go         Format.Virtual(): Strategy (Merge for a package document), LocalDocument (neutral tarball address), Merge
├── settings.go        the npm member of the repository document (settings.schema.json): latestGuard, serveRemovedVersions, latestStrategy, distTagStrategy
├── mirror.go          the mirror's Lister on the remote adapter: methods, hosts, `names`, the cursor (R-REPO-051; mirror_feed.go, mirror_plan.go; see mirror.md)
├── handlers_remote.go serveFull (validator, rendition cache, derivation of the forms), remote documents and tarballs, exposedDocument
├── handlers_virtual.go the merged document, the tarball through the tiers, ?write=true from the deployment target
├── names.go           who published, for the callers who are told: the variant's part and readablePublishers of a merged document
├── remote/            the checks of R-NPM-024 (Check, a stream), Parse, Full / Abbreviated / Version, Rewrite, URL; a leaf
└── merge/             the per-version source rule, the tag strategies (a copy's tag gives way, WithCopied), time and top-level fields, conflicts; a leaf
internal/formatdata/npm/remote.go   ApplyFill, TarballFacts
internal/formatdata/npm/describe.go the job npm-remote-describe: the rows of the versions a remote cached (R-NPM-050)
internal/meta/postgres/queries/npm_remote.sql
```

**A cached version's row** (R-NPM-050, Q-NPM-91): the commit of a cached tarball (`commitFill` in [hooks.go](../../internal/formats/npm/hooks.go)) links it to its
version and queues `npm-remote-describe` for the package; `OnFill` queues it too when it replaced the stored document and the repository holds a live version of the
package (`QueueDescribe` with `ifHeld`). The handler (`DescribeCached` in [describe.go](../../internal/formatdata/npm/describe.go)) reads the stored document by
streaming it and keeps the entries and times of the versions held, reads each tarball without a row once with the publish's reader and limits (`StoredTarballs`), marks one a publish would refuse (`npm.unread`, Q-STOR-2210) with the stamp `npm.unreadBy` of the release and limits that read it, reads a marked one again when the stamp is another's (`settleMark`, Q-STOR-8750), and writes `NPMPutCachedVersion`
(the digests from the blob, the facts of the tarball and its README's text only when it was read, R-NPM-051). The composition root registers the kind in `registerFormatJobs` and builds the handler
on a replica that claims jobs (`startRemoteDescribe` in [wire_remote_describe.go](../../internal/app/wire_remote_describe.go)); the data port reads blobs through
`Options.Blobs` and queues through `Options.Jobs`. A version gets its row in the first run that reaches it whatever is readable
(`describedRow`: the entry, else the tarball's `package.json`, else name and number; `permanent` tells a refusal from a blob store that
fails). A tarball the reader refuses is served all the same: the adapter has no fill hook, and why is
[Q-NPM-142](../spec/formats/npm.md#q-npm-142--an-npm-remote-stores-an-upstreams-tarball-as-it-came). A version whose job failed after its attempts is queued again by the task `describe`
([internal/packages/remotedescribe](../../internal/packages/remotedescribe/remotedescribe.go), Q-NPM-92): `QueueUndescribed` selects a
batch of packages with a version without its row (`NPMUndescribedPackages`) or with a marked tarball that is due (`NPMUnreadPackages`)
and queues their jobs at priority 200; `HasUndescribed` is the
start-up check. The dist-tags of a remote's version are read from the stored document by `storedTags` in
[formatdata/npm/view.go](../../internal/formatdata/npm/view.go), up to the member `versions`. Until its row is written, `NPMViewDetails` answers
the version `described` false with its tarball's blob, and the view describes it by that digest alone as incomplete, so the page shows a copy of the
identical tarball (`describeDetail`, api-and-ui.md Q-UI-2413).

| Question | Answer |
|---|---|
| What is stored? | The upstream's full document, variant `full`, for both request variants (R-NPM-024). `PrepareFill` reads it once as a stream (`remote.Check`, outside any transaction, at most `remote.MaxVersions` versions and `maxEntries` of each other list; members by their exact names with `readMembers`, each once, Q-NPM-850) and returns the per-version facts and the URL-map rows of tarball URLs that are not the default |
| What does `OnFill` do? | Calls `Store.ApplyFill` in the fill transaction: lock `npm_remote_packages`, read the entry as it is now, return `Stale` (older `time.modified`) or `Superseded` (same or unknown `time.modified`, stored entry fetched later) (keep the stored document, change nothing, count the stale copy), else write the records, mark unlisted versions (`npm.remote.version_removed`, one event for more than 100: `removalDetails`), and signal `metadata_changed` (Q-NPM-32); a later `time.modified` than the stored one answers `FillReplaceStored`, so the entry upsert takes the document although the stored entry was fetched later (Q-NPM-57, Q-REPO-120) |
| How is a document served? | `serveFull`: ETag from (repository, form, base URL, endpoint, exposure fingerprint, settings, the document's digest or the merge fingerprint), 304 without reading, rendition cache, else `remote.Parse` and `Full` / `Abbreviated` / `Version`, `dist.tarball` rewritten onto `Links.Registry(servingKey)`. The cache view names `<key>~cache` |
| What does the gate do? | `BeforeArtifact` (tarballs): a version without a record or a document that is not current is revalidated with `EnsureCurrent`; then the marks apply (`refuseRemoved`); the announced digest goes to the engine (`announcedDigests` in [remote.go](../../internal/formats/npm/remote.go): the `sha512` entry of `dist.integrity`, else its `sha256`, else its `sha1`, else `dist.shasum`; an integrity whose strongest entry is `sha384` is refused with `upstream_digest_missing`, because the blob pass computes no `sha384`, Q-NPM-79) (Q-NPM-33) |
| Which checksum policies does an npm remote take? | Only `verify-if-available` and `require`: the descriptor sets `VerifyAnnouncedDigests` (the engine compares whatever the policy says) and the catalog fact `ChecksumAlwaysVerified`, which makes the validation answer 422 with the reason `not_for_kind` for `ignore` and `pass-through` ([validate_remote.go](../../internal/repository/validate_remote.go), Q-NPM-79, ADR-160); `formats.Validate` holds the two flags equal. The tests of the engine rule seed the repository row, because the API refuses those values |
| How is a virtual document built? | `Resolver.Metadata` plans (patterns, claims, pins, `read`, `MayFill`), collects `LocalDocument` and the engine's documents, calls `Merge`; a member the caller may not fill is `Restricted` and supplies cached versions only (R-AUTHZ-008). Tarball addresses are neutral in the cache and rewritten per response (Q-NPM-34) |
| Where do writes go? | Write routes are `Classes: local`. The dispatcher sends every write kind of a virtual repository to its target; a remote repository's 405 becomes `npm_class_not_writable` in `WriteError` (Q-NPM-36). `?write=true` on a virtual repository reads the target's own document |
| What does an exposure rule do here? | `exposedDocument` rewrites, filters with `filterDocument(viewOf(rq))` and parses again; dist-tags and `latest` come from the filtered document; a hidden version is 404 before any fetch (`hiddenVersion`) (R-NPM-048, H-295) |
| Who is told who published? | `rq.Uploaders`, which the dispatcher and `npmRequest` set from `edge.InternalCaller` (Q-NPM-1830). A local rendering takes `OmitPublishers`; `merge.Do` notes the local members' versions in `_quaderLocalNames`, and `exposedDocument` takes the note out, with the names for everyone else, before the exposure filter counts the publishers (Q-NPM-1832); the variant of a full and a version form carries `#names=` |
| Settings | `latestGuard` (local, default `true`), `serveRemovedVersions` (remote, default `true`, [Q-REPO-494](../spec/repositories-and-proxy.md#q-repo-494--every-remote-keeps-serving-what-the-upstream-deleted)) and `audit` (every class from M4b, [Security audit](#security-audit)), `latestStrategy` (virtual, default `highest-member-latest`) and `distTagStrategy` (virtual, default `member-order`) are the `npm` member of the repository document; the repository service validates it against [settings.schema.json](../../internal/formats/npm/settings.schema.json) (a member of another class is refused), and `settingsOf` reads it from the stored document of the request's repository (Q-NPM-59). The repository wizard and edit form render the settings from the schema ([web-ui.md](web-ui.md#the-repository-settings-form-rendered-from-the-formats-schema)) |

Metrics: `quader_npm_virtual_version_conflicts_total`, `quader_npm_removed_upstream_versions_total`, `quader_npm_stale_upstream_documents_total`,
`quader_npm_tarball_document_revalidations_total{outcome}` (`revalidated`, `unreachable`: the document revalidated before a tarball that is not cached is fetched, and with `serveRemovedVersions` false before every tarball),
`quader_npm_audit_names_withheld_total{reason}` ([bind.go](../../internal/formats/npm/bind.go)), each counted in a unit test of the code that
counts it (`counted` of [metrics_forget_test.go](../../internal/formats/npm/metrics_forget_test.go)). A fill reaches its replica through the data
port it is handed (`Format.replicaOfPort`), because a storage hook has no request.

Tests: `remote/remote_test.go` and `merge/merge_test.go` (with `FuzzRewrite`, `FuzzMerge`), `remote_test.go`, `handlers_remote_test.go`, `parity_test.go` (the install and version documents derived from a full
document equal the local renderings), conformance checks 4 and 5, and in [test/integration/npm](../../test/integration/npm/) what needs PostgreSQL or a
second replica: `remote_marks_test.go` (two fills of one document at once, the removal marks, a withdrawn package), `remote_digest_test.go`,
`virtual_test.go`, `exposure_virtual_test.go`, against [test/npmstub](../../test/npmstub/) in the test process (`remote_env_test.go` builds the
repositories; `MetadataTTL: everyRequest` is a period of 0, so a test revalidates without waiting for a clock). A publish read through a
virtual repository on another replica is tested where it can fail: `store_test.go` reads the raised `rev_seq` and the document of the same
revision from another pool right after each publish, `virtual_test.go` has a document the other replica cached show four publishes at once
with Valkey stopped; R-NPM-030's 100 runs with and without Valkey run in the nightly only (`QUADER_PERF_GATE=1`). What the engine does for every
format (one upstream request for concurrent misses, the conditional revalidation, a stale copy while the upstream is down, a refused fill) is
tested once in [test/integration/proxy](../../test/integration/proxy/).

## Signatures (signatures.md R-SIG-028)

| What | Where |
|---|---|
| The routes `npm.keys.get` (`-/npm/v1/keys`) and `npm.attestations.get` (`-/npm/v1/attestations/<name>@<version>`), `Metadata` of every class; no longer deferred endpoints | [routes.go](../../internal/formats/npm/routes.go), [handlers_signatures.go](../../internal/formats/npm/handlers_signatures.go) |
| Keys: a remote's upstream document through the engine (404 is no keys); a local repository Quader's keys from the data port (`RegistryKeys`, none while no signing identity is current, R-SIG-050); a virtual one the union by `keyid` in member order of its remote members' and, once for its first enabled local member, Quader's | `handleKeys`, `remoteKeys`, `localKeys`, `virtualKeys`, `unionKeys` |
| A remote's keys document stored with other content has the registry signatures the remote attaches checked again (R-SIG-006, Q-SIG-80730) | `OnFill` of [remote.go](../../internal/formats/npm/remote.go), `KeysStored` of [store.go](../../internal/formatdata/npm/store.go) |
| Quader's registry signatures of a local version: `dist.signatures` of the full, the abbreviated and the version document, from `rows.LocalVersion.Signatures` (the JSON array the document's statement read, R-SIG-050, Q-SIG-159) | [document/document.go](../../internal/formats/npm/document/document.go) `prepare` |
| A local version's `dist.attestations` (`url`, `provenance.predicateType`) while the attestations endpoint serves its bundle: `provenanceOf` asks `PublicProvenance` for every version's `.sigstore` path when a revision is rendered (also a virtual's merge input, with the neutral address `Entry` rewrites); `document.RenderVersion` 4 | [handlers_document.go](../../internal/formats/npm/handlers_document.go) `provenanceOf`, `document.Options.Provenance` |
| The revision follows the verdict: the signature job calls `Options.Follow` in every transaction that writes verdicts or trust rows, and the trust step once per anchor epoch with the provenances held to another repository, whose block the endpoint reads itself; npm's follower locks the local packages of the provenance among them before the writes and raises each after (Q-SIG-103 revised) | [npmsign/provenance.go](../../internal/signing/npmsign/provenance.go), `SigningNPMProvenancePackages`, [signatures/job](../../internal/signatures/job/job.go) `followed` |
| The work of a publish: `rows.PublishInput.ItemID` names the tarball's item, and the data port's `Publish` hands it to `RegistrySigning.Published` in the commit's transaction (R-SIG-049) | [hooks.go](../../internal/formats/npm/hooks.go) `commitVersion`, [formatdata/npm/store.go](../../internal/formatdata/npm/store.go) |
| A copied version (R-STOR-019, R-STOR-119): `OnItemsCopied` writes the target's rows from the source's `npm_versions` row (`Store.CopySource`) as `commitVersion` does, claim and auto claim for the copy's caller, `latest` under the target's `npm.latestGuard` read from `CopyEvent.TargetConfig`, then the data port's `Publish` with `CopiedFrom` (reason `copied`); a remote's version without its row is refused (`not_described_yet`) and its description queued in a transaction of its own, since the refusal rolls back the unit (Q-NPM-97, Q-NPM-101, Q-NPM-131, Q-NPM-132, Q-NPM-133) | [copy.go](../../internal/formats/npm/copy.go) `OnItemsCopied`, `storeCopied`, `undescribed` |
| Attestations: a remote's upstream document through the engine (the canonical path is the endpoint's, Q-SIG-51), a local version's bundle when `Host.Signatures().PublicProvenance` vouches for it (also one held to another repository, R-SIG-084), a virtual repository's first member in resolution order | `handleAttestations`, `localAttestations`, [virtual.go](../../internal/formats/npm/virtual.go) `LocalDocument` |
| The remote adapter stores both documents, checked and recorded in no row | [remote.go](../../internal/formats/npm/remote.go) `UpstreamRequest`, `PrepareFill`, `OnFill`, `Rewrite` |
| `dist.attestations.url` onto the serving registry | [remote/rewrite.go](../../internal/formats/npm/remote/rewrite.go) `attestationsAt` |
| A provenance held to its version's `repository` (R-SIG-084): the fill's check normalizes each entry's member into `npm_remote_versions.repository`; `Publishers` reads it when the attestations are recorded | [remote/check.go](../../internal/formats/npm/remote/check.go) `readVersions`, [signatures.go](../../internal/formats/npm/signatures.go) `Publishers` |
| The background fetch: a fill of a package document queues `keys` (a refresh, once a day); a remote tarball's fill queues `<name>@<version>`, whose job asks for the attestations only when the stored entry names them | [remote.go](../../internal/formats/npm/remote.go) `OnFill`, [hooks.go](../../internal/formats/npm/hooks.go) `commitFill`, `FetchSignatures` |

Quader's receipt attestation is never named in a document (Q-SIG-60). The signing itself,
the revision raise when the served identities change and discovery are the job `signing`'s ([signatures.md](signatures.md#package-2-of-stage-2-built)).
Tests: unit [handlers_signatures_test.go](../../internal/formats/npm/handlers_signatures_test.go) and
[signing_test.go](../../internal/formats/npm/signing_test.go) (the keys of a local and a virtual repository, `dist.signatures` in every
document), the kit's content cases of both routes; integration `npm` [signatures_test.go](../../test/integration/npm/signatures_test.go) with
the stub's keys and attestations ([test/npmstub/signatures.go](../../test/npmstub/signatures.go)),
[provenance_document_test.go](../../test/integration/npm/provenance_document_test.go) (a local provenance named and no longer named with
its verdict, through the local and a virtual repository, and one held to another repository no longer named after its signer's block)
and `signing` [npm_test.go](../../test/integration/signing/npm_test.go); end to end
[npm_signing_test.go](../../test/e2e/npm_signing_test.go) (Quader's registry signature, and a real local provenance that
`npm audit signatures` verifies).

## Security audit

`POST -/npm/v1/security/advisories/bulk` (R-NPM-038; decisions Q-NPM-61 to Q-NPM-65). [handlers_audit.go](../../internal/formats/npm/handlers_audit.go)
forwards the bulk advisory request of npm 7 and later, pnpm 11 and later and `yarn npm audit` to the advisory provider of a remote
repository, with only the names that remote has fetched, that nothing marks internal and that the caller may read on it (`readableNames` over `Resolver.ReadScope`, Q-NPM-81).

```mermaid
flowchart TD
    A[forwarder: the remote, or the first enabled forwarding member of a virtual repository] -->|none, offline view, endpoint without fills or with rules| X1[501 npm_audit_unavailable]
    A --> R{read on the member}
    R -->|refused| X2[R-AUTHZ-016 refusal]
    R --> B[read the body: maxBodySize as sent, 10x decompressed, 100,000 names, 500,000 versions]
    B -->|beyond| X3[413 npm_too_large / 415 / 400]
    B --> Q[Store.AuditNames: one statement for every name]
    Q --> S[split: local, claimed, pinned, not_proxied or patterns refuse, else forward]
    S -->|nothing to forward| E["200 {} with npm-notice"]
    S --> F[Remote.Exchange through the remote's upstream client, deadline min timeout, shutdown - 1 s]
    F -->|ErrOffline| X1
    F -->|no answer, not 200| X4[502 with the failure's code]
    F --> P[200: the provider's body unchanged, npm-notice when names were withheld]
```

| Question | Answer |
|---|---|
| Which repository forwards? | `forwarder`: a remote whose resolved audit mode is `forward` (`npm.audit.mode` resolved to `forward`); for a virtual repository the first member in resolution order (priority members first) that is remote, enabled and forwards, whoever asks; the caller needs `read` on it (`Host.Authorize` on a copy of the request addressed to the member), a refusal is answered as it is (Q-NPM-62) |
| Where does it never forward? | Local repositories, mode `disabled`, a virtual repository without such a member, the cache view, an endpoint that does not fill caches or has exposure rules, and an offline remote (`Exchange` answers `formats.ErrOffline`): 501 with the text of R-NPM-038 |
| How is the body bounded? | `readAuditBody`: `Content-Length` and the bytes as sent against `npm.audit.maxBodySize` (default 1 MiB), gzip (`Content-Encoding: gzip`) or no coding (415 otherwise), ten times the limit decompressed, an object of version lists (400 otherwise). `decodeAudit` reads it from the stream and refuses above `auditMaxNames` (100,000) names and `auditMaxListed` (500,000) versions in all; `shortStrings` keeps the decoder from holding a string above 64 KiB (Q-NPM-64, Q-NPM-139) |
| What decides the forwarded set? | One statement, `NPMAuditNames` in [npm_remote.sql](../../internal/meta/postgres/queries/npm_remote.sql), through `Store.AuditNames`: the record of the forwarding remote (`npm_remote_packages`, a gone document included), a package row or tombstone of any npm local repository, a claim of any scope of an npm local repository, a pin rule of the requesting virtual repository. The patterns of the remote and of the virtual repository (`Repository.Admits`) and the name rule (`name.Parse`) are applied in the format. One reason per name: `withheldReason` (Q-NPM-63) |
| How does the request reach the provider? | `Host.Remote().Exchange`: `internal/proxy/exchange.go` sends it through the remote's upstream client (egress rules, trust store, redirect rules, credential policy), with no fetch slot and no circuit; the body is the forwarded names as plain JSON, `Accept-Encoding: identity`. `npm.audit.providerURL` is the base, the remote's upstream URL without it |
| What is answered? | The provider's 200 body unchanged (`Content-Type`, `Content-Encoding`, `Content-Length`), at most `MaxDocumentBytes`; `Cache-Control: no-store`, `X-Content-Type-Options: nosniff` (a `Volatile` route has no content wrapper), and `npm-notice` when names were withheld. Any other status and every transport failure is 502 with the code of the failure (`providerFailed`, `providerStatus`) |
| What bounds the time? | `replica.auditBound`: `min(npm.audit.timeout, server.shutdown_timeout - 1 s)`, counted from the start of the handler, so a forward running when the replica starts to drain ends before the shutdown deadline. The statement runs and commits before the provider is asked |
| npm 6's endpoints? | `handleAuditLegacy`: 501 `npm_audit_unavailable`, with the text of the bulk endpoint where no repository forwards (npm 7 to 10 ask the quick endpoint after a failed bulk request and print its answer), else a text that names the bulk endpoint. pnpm 10 asks only these and is not served (Q-NPM-65) |
| What is counted? | `quader_npm_audit_names_withheld_total{repo,reason}`, labelled with the forwarding remote; the request itself in `quader_npm_requests_total{operation="audit.bulk"}` and the upstream request in `quader_remote_upstream_requests_total` |

From M4b `npm.audit.mode` takes `local`, `forward` or `disabled` on every class, and `auditModeOf` resolves it (`local` needs the installation's scanning, else it answers like `disabled`; no mode: the installation's default through `Host.Vulnerabilities().LocalByDefault()`, Q-VULN-44, Q-ARCH-341); mode `local` is [handlers_audit_local.go](../../internal/formats/npm/handlers_audit_local.go) (R-VULN-017, [vulnerabilities.md](vulnerabilities.md#d--client-audits-r-vuln-017-r-vuln-018)), which reads `Host.Vulnerabilities()` and contacts no upstream.

Settings: `npm.audit` `{local, mode, providerURL, timeout, maxBodySize}` with the defaults (mode: see above; `providerURL` and `timeout` apply to `forward` only) null, `30s`, `1MiB`
([settings.schema.json](../../internal/formats/npm/settings.schema.json)); `providerURL` is `https` without user info, query or fragment, so no
credential sits in the document. Security: [data-and-secret-flow.md](../security/data-and-secret-flow.md#the-audit-forward).

Tests: [handlers_audit_test.go](../../internal/formats/npm/handlers_audit_test.go) (`TestR_NPM_038_*`: the forwarded set and the notice, gzip,
the order of the reasons, the bounds, the 501 cases on both kinds of endpoint, 502 per failure, the provider URL and the deadline, the
schema and its defaults); [audit_test.go](../../test/integration/npm/audit_test.go) against the stack with the counting upstream as the
provider (the set through a remote and a virtual repository with a claim, a pin rule, a local package, a gone document and patterns, the
provider's log, the metric, the refusal for a caller without `read` on the member, 501, 413 for a gzip bomb, 502 for a provider that is down
and for one the egress policy refuses, no session idle in a transaction while the provider takes 2 s, the deadline of 4 s and of a remote's
own 1 s, the credential only for the upstream origin, the settings through the management API); the advisory endpoint of the stub
([audit.go](../../test/npmstub/audit.go)); the matrix scenario `audit` ([e2e.md](e2e.md#the-npm-tests)).

## Search

`GET -/v1/search` ([search.go](../../internal/formats/npm/search.go), R-NPM-037, Q-NPM-99, Q-NPM-100). `parseSearch` reads `size`, `from`
and the text: `scope:` and `keywords:` become the store's alternatives, the other terms the folded prefix query
(`textfold.PrefixQuery`), which the statements read once with `prefix_tsquery` (migration 00287), never a cast: the parser that built
`search_vector` cuts `00e3f8` into `00e3` and `f8`, only the same parser cuts the question alike (Q-NPM-115), and only the last part of
a cut word is a prefix, so `1e5x` does not find `1e55 xylophone` (Q-NPM-124). `runSearch` then takes one of two roads:

```mermaid
flowchart TD
  P[parseSearch] --> W{one local repository,<br/>read whole, no view,<br/>no patterns?}
  W -- yes --> DB[store pages and counts<br/>OFFSET/LIMIT, count over]
  W -- no --> S[scan each member in resolution order<br/>1,000 a batch, 50,000 at most]
  S --> A[admits: view, delivery rules,<br/>read scope, patterns, KeepsPackage]
  A -- latest visible --> D[each name from the first member,<br/>a copy gives way to a remote (keptHits),<br/>order score, member, name;<br/>with rules score, name]
  A -- latest hidden --> N[newestSeen: SearchVersions of the batch,<br/>highestText of the visible, textMatches]
  N --> D
  DB --> H[SearchHits of the page]
  D --> H
  H --> R[renderSearch]
```

`renderSearch` links each hit at its page through `Links(rq).Page` (Q-NPM-116), below `/ui/` on the web interface's origin, and leaves
`links.npm` out where `Page` answers `""`, on an endpoint whose `ui_base_url` is empty (spec endpoints.md Q-EP-113). The project is
the member's that supplied the hit, on an endpoint with rules the addressed repository's (`hits`, R-EP-018); there hits of equal
score are ordered by name alone (`order`).

The columns are written where `latest` is written ([decisions.md](../decisions.md) ADR-488): `setTags` in
[store.go](../../internal/formatdata/npm/store.go) ends with `setSearch` (the name, keywords and description of `latest` folded by
`foldSearch`), and a remote's `ApplyFill` calls `setRemoteSearch` with the `rows.SearchSource` that `remote.Check` read from the
document's top level and the `latest` version's `_npmUser`. `FillSearch` writes the local rows whose vector is still NULL; it is one of
`quader migrate`'s text folds ([text_folds.go](../../internal/app/text_folds.go)). The statements read `package_versions` only through a
live (untrashed) `latest`, and no item. `hits` takes the publisher and the maintainers off a local member's hit unless `rq.Uploaders`.

A match whose `latest` the caller may not see (`admits` answers the package but not `sees` its `latest`) is answered by `newestSeen`:
one `SearchVersions` per batch reads the live versions of a local member (`NPMSearchLocalVersions`) or the listed ones of a remote
(`NPMSearchRemoteVersions`), `highestText` picks the newest visible, and a local package stays only where `textMatches` finds the query in
that version's text. The candidate carries the hit, so `SearchHits` is not asked for it
([Q-NPM-114](../spec/formats/npm.md#q-npm-114--a-search-answers-a-hidden-latest-with-the-newest-visible-version-read-at-search-time)).

## The build tool's lookup

`GET /api/v1/projects/{p}/repositories/{r}/npm/packages/{name}/versions/{version}` (R-NPM-039, Q-NPM-104). The declaration decides
`read` on the package; [npm_versions.go](../../internal/api/v1/npm_versions.go) builds a request of the format with the management host
(`Options.NPMHost`) and hands it to `LookupVersion` ([lookup.go](../../internal/formats/npm/lookup.go)):

| Step | Addressed local or remote | Addressed virtual |
|---|---|---|
| Members | the repository, if its patterns admit the tarball and `searchguard.KeepsPackage` does not keep the name | `Resolver.Plan` of the tarball's path, sorted by tier, then position |
| Read | the read scope and a remote's delivery rules, per member | the same |
| Answer | `StoredVersions` (`NPMVersionLookup`): the stored blob's digests, the first member in that order that has a row | the same |

Nothing asks an upstream, so it runs on the role `api` too.

## The reindex

`POST …/reindex` (R-NPM-035, Q-NPM-106, Q-NPM-107) reaches `Store.Reindex` of [formatdata/npm/reindex.go](../../internal/formatdata/npm/reindex.go),
the `api/v1.Reindexer` the composition root finds on the data port (`reindexers` in [wire_formats.go](../../internal/app/wire_formats.go)).
It enqueues `npm-reindex` on `index:<repository id>`; the endpoint refuses a remote or virtual repository before (`reindexerOf` of
[api/v1/reindex.go](../../internal/api/v1/reindex.go)). `ReindexHandler` runs `reindexPass`:

| Step | Function | Transaction |
|---|---|---|
| The next 50 packages after the checkpoint | `ReindexPackages` (`NPMReindexPackages`) | a short read |
| Each package's live versions and what is stored of them | `rereadPackage` (`NPMReindexVersions`, the README as its SHA-256) | a short read per package |
| Each tarball: SHA-512 over the blob beside the reader's pass (`StoredTarballs` of [reindex.go](../../internal/formats/npm/reindex.go)) | `rereadVersion`: `damaged`, `refused` or the facts | none |
| What differs | `rewriteOf` | none |
| The rows, the tag rules, the search columns, `rev_seq` and the signal of each changed package | `writePackages` (`NPMReindexLockPackage`, `NPMReindexWriteVersion`, `repairTags`, `NPMReindexRaise`) | one per step (one more per 8 MiB of changed READMEs) |
| The checkpoint and the progress | `run.SaveCheckpoint`, `run.SaveProgress` | after the step's commit |

A read the blob store cannot serve now (`errs.Unavailable`, the context) fails the step and the job tries it again; any other failed
read is `damaged`. The section on the repository page is [package-reindex.ts](../../web/src/app/features/repositories/package-reindex.ts), one
panel with NuGet's.

## The guide

R-NPM-041 (the guide of npm), [R-UI-049](../spec/api-and-ui.md), decisions Q-NPM-66, Q-NPM-67. [guide.go](../../internal/formats/npm/guide.go) returns twelve
sections; their texts are the files of [guide/](../../internal/formats/npm/guide/), embedded, one per section. Each is a `text/template` over
`formats.GuideData` with branches by `.Class`, `.Client`, `.Anonymous`, `.PublishTarget`, `.Repository` (empty in the guide of a format) and
`.ExposureRules`; a section that renders to nothing is left out by the API. The outline per class and client is the table in the spec (R-NPM-041,
"Sections per class and client").

| Fact the guide states | Pinned by ([guide_test.go](../../internal/formats/npm/guide_test.go)) |
|---|---|
| The troubleshooting table's codes and statuses | `TestR_UI_049_TheTroubleshootingCodesAreQuaders`: each row's code is in `internal/errs` and answers that status |
| Every snake_case code anywhere in the guide | `TestR_UI_049_EveryCodeTheGuideNamesExists`, over every class, client, reader and endpoint kind |
| The notices and the refusal it quotes | `TestR_NPM_041_TheGuideQuotesWhatQuaderSends`, against `latestKeptNotice`, `tagHeldNotice`, `retryAcknowledgedNotice` ([publish.go](../../internal/formats/npm/publish.go)), `auditPartialNotice`, `auditUnavailableText` ([handlers_audit.go](../../internal/formats/npm/handlers_audit.go)) |
| Periods, limits, settings and their defaults | `TestR_NPM_041_TheGuideStatesTheDefaults`: the descriptor, the `default` tags of `config.NPMPublish`, the settings schema |
| No credential step for an anonymous reader; the endpoint note only with rules | `TestR_UI_049_AnAnonymousReaderGetsNoCredentialSteps`, `TestR_UI_049_TheEndpointSectionIsForEndpointsWithRules` |
| Coverage of every class and client, the snippets attached, no credential in code | kit check 8 in `TestR_ARCH_010_Conformance` (the fixture's `OptionNames` `_authToken`, `npmAuthToken`, `QUADER_TOKEN` are the option names a code block may spell) |

When you change behaviour the guide describes (a code, a notice, a default, a client finding of [e2e.md](e2e.md#findings-of-the-npm-tests), a P1
operation that ships), change the section in the same change, and add a test for a new fact a test can hold (R-UI-049). Keep sub-headings
unique across the sections, and keep example names out of the snake_case form of a code (`acme.ui`, not `acme_ui`): the test reads every such word as a code.

## The package view

[view.go](../../internal/formats/npm/view.go) is npm's `ViewAdapter` (R-API-029, Q-API-166). Order and pre-release are SemVer's (`semver.CompareBuild`; two
strings never compare equal). `describeManifest` reads the stored manifest of a version for the screens and leaves out every member whose type is not the
documented one: description and keywords (summary); `license` or the legacy `licenses`; `dependencies`, `devDependencies`, `peerDependencies`,
`optionalDependencies`, `engines`; `author` and `contributors` as "Name <email> (url)"; `homepage`, `repository.url`, `bugs.url`; the deprecation message; and the
dist-tags of the package, restricted to versions the caller may read. The reads are in
[formatdata/npm/view.go](../../internal/formatdata/npm/view.go) over [npm_view.sql](../../internal/meta/postgres/queries/npm_view.sql): the summaries, the
details with the stored README on request (R-NPM-051), the two searches (description contains text case-insensitively; keywords contain a keyword exactly) and the tombstoned
versions that `Withheld` reports (R-NPM-047). The tests are `TestR_API_029_NPM*` ([view_test.go](../../internal/formats/npm/view_test.go)) and the
integration area `test/integration/packages`.

## Identity

`handleWhoami` answers `{"username": principalName(rq)}` (`sa:<name>`, `ci:<name>` for those kinds), `handlePing` answers `{}`; both are 401 for a subject without a name (anonymous, or a token the chain no longer
accepts), with the default challenge of `WriteError` (Q-NPM-29).

## The store port

`Store` ([store.go](../../internal/formats/npm/store.go)) is the interface the format declares (`Descriptor.DataPort`); [internal/formatdata/npm](../../internal/formatdata/npm/store.go) implements it and
[wire_formats.go](../../internal/app/wire_formats.go) binds it (`formatPorts`). The format passes the values of [rows](../../internal/formats/npm/rows/rows.go) and the transaction it received (opaque, `formats.Tx`);
the implementation unwraps it and runs the statements of [npm_local.sql](../../internal/meta/postgres/queries/npm_local.sql). The format computes every decision that needs the SemVer order and hands the store the
complete tag map.

| Method | Does |
|---|---|
| `VersionFacts` | outside a transaction: live or tombstoned, integrity, tag, publisher, age on PostgreSQL's clock |
| `Tags` | the tags of a package under its row lock |
| `Publish` | tombstone check, the npm row (`ON CONFLICT DO NOTHING`, then locked; no row of its own means the unique `(repo_id, name_fold)` refused a look-alike: 400), the version row, the tags, `modified_at = greatest(modified_at + 1 ms, clock)`, `npm.publish`, and the work of Quader's registry signature of the tarball (`Options.Signing.Published`) |
| `RecordRetry`, `RecordMismatch` | the audit event of an acknowledged retry; the asynchronous mismatch event |
| `SetTag`, `DeleteTag`, `SetDeprecated`, `Tombstone` | stored tags and `npm.dist_tag.*`, the message and `npm.deprecate`, each with its journal entry (R-NPM-047; none for a `SetTagInput.ByRestore`); the tombstone with the integrity of the version row, the tags, `npm.unpublish` with its journal entry (`repositoryId`, `package`, `version`, `integrity`, `actorId`) |
| `LocalDocument`, `LocalVersion` | one statement each (`NPMLocalDocument`, `NPMLocalVersion`): `rev_seq`, `created_at`, `modified_at`, the tags, the versions that are neither trashed nor tombstoned with manifest, deprecation, publish time and Quader's served registry signatures of the tarball (signatures.md R-SIG-050), the README of the version `latest` points to |
| `RegistryKeys` | Quader's keys of a local repository through `Options.Signing` (the composition root's `npmSigningPort` over the snapshot of the identities); none without it |
| `DistTags` | the tags with their revision; found only when the document holds a version |
| `LiveVersions` | under the row lock: the versions the document holds, in publish order |
| `Tombstoned` | one lookup, for `ServeCheck` when the item lookup did not read the tombstone with the item (R-ARCH-027) |
| `ClearTombstone` | a restore: removes the tombstone when the stored version has the integrity it holds |
| `QueueDescribe` | in the fill's transaction: queues `npm-remote-describe` for a package of a remote (R-NPM-050); with `ifHeld` only while the repository holds a live version of it |
| `QueueDescribeAgain` | the same job in a transaction of its own (`jobs.Queue.EnqueueNow`), for a copy refused for a version without its row (Q-NPM-132) |
| `Search`, `SearchHits`, `SearchVersions` | the matches of one member, ordered by score and name with the count of all ([Search](#search)); the fields of the page's hits; the visible candidates of a hidden `latest` |
| `StoredVersions` | one statement (`NPMVersionLookup`): the version in each of the given repositories that stores it live with its tarball, the blob's digests and size ([The build tool's lookup](#the-build-tools-lookup)) |
| `AuditNames` | one statement (`NPMAuditNames`): per name of an audit body, the record of the forwarding remote, a package row or tombstone of any npm local repository, a claim of an npm local repository, a pin rule of the requesting virtual repository (R-NPM-038) |

Add to the port in the `>>> M2 npm-read` and `>>> M2 npm-remote` blocks of `store.go` and `npm_local.sql`/`npm_remote.sql` (the reads of the local class are in [read.go](../../internal/formatdata/npm/read.go)); add the method to the twin in `npmtest` in the same change.
The twin reads the revision of a document from `Store.Revisions`, which a test binds to the kit Host's `RevSeq`, because the database reads `packages.rev_seq` in the same statement. The README text and the manifest are
cleaned for the columns (valid UTF-8, no NUL, 64 KiB) in `Publish`.

## Tests

| Tier | Where | Proves |
|---|---|---|
| Unit, handlers | [handlers_test.go](../../internal/formats/npm/handlers_test.go), [conditional_test.go](../../internal/formats/npm/conditional_test.go), [mutations_test.go](../../internal/formats/npm/mutations_test.go), [handlers_unpublish_test.go](../../internal/formats/npm/handlers_unpublish_test.go), [identity_test.go](../../internal/formats/npm/identity_test.go) | the handlers over the kit's in-memory Host and the twin: the document (`TestR_NPM_010_*`, `TestR_NPM_011_*`), the write-read (`TestR_NPM_009_*`), validators and cache headers (`TestR_NPM_013_*`), the rendition cache (`TestR_ARCH_012_RenditionCache`), tarballs (`TestR_NPM_015_*`), `ServeCheck` (`TestR_NPM_047_*`), tags (`TestR_NPM_016_*`), unpublish (`TestR_NPM_017_*`), restore (`TestR_NPM_008_*`), whoami and ping (`TestR_NPM_019_*`) |
| Unit, rendering | [document](../../internal/formats/npm/document/) | the three renderings, the order, the ETag inputs, negotiation, the benchmark for 1,000 versions |
| Unit, exposure | [exposure_test.go](../../internal/formats/npm/exposure_test.go) | the ranges of rules (`TestR_NPM_048_RangesOfRules`: strict syntax, `includePrerelease`, the catalog facts, the bounded memo); the rows of the R-EP-012 fixture (`TestR_NPM_048_TheFilterOfALocalDocument`, with the bytes filter of the rendered document compared to the rendering of the filtered rows); upstream-shaped documents with duplicate members, unpublished times, e-mails and a moved `latest` (`TestR_NPM_048_TheFilterOfAMergedOrRewrittenDocument`); the handlers on the kit's Host with endpoint facts (`TestR_NPM_048_HandlersOnAnEndpointWithRules`) |
| Unit | [internal/formats/npm](../../internal/formats/npm/) `*_test.go` | the route table and every status (`TestR_NPM_001_RouteTable`, `TestR_NPM_043_UnimplementedEndpointsAnswerPredictably`), classification (`TestR_NPM_003_Classification`), the error shape over all routes and all statuses (R-NPM-005), no `otp` (R-NPM-004), the access-log fields and the metrics, the hook's order and refusals with a fake writer, the dist-tag rules, the snippet lint (R-NPM-041) |
| Conformance | `TestR_ARCH_010_Conformance` | the thirteen checks of the kit (check 13 over the targets of every content and change case, Q-NPM-80; check 11 over a package published in an order that is not the SemVer order); check 7 over every document, tarball, tag and identity route (a subject is set in `HostOptions.Subject`), check 9 over a change case for publish, tag set and remove, the unpublish `PUT` and `DELETE` and the removal hook; checks 4 (rewrite) and 5 (merge) over the fixtures `Remote` (an unscoped and a scoped upstream document) and `Merge` (a local and a remote member sharing a version; a remote member with a cached tarball before one without) |
| Unit, search | [search_test.go](../../internal/formats/npm/search_test.go), [remote/search_test.go](../../internal/formats/npm/remote/search_test.go), [manifest/keywords_test.go](../../internal/formats/npm/manifest/keywords_test.go), [formatdata/npm/search_test.go](../../internal/formatdata/npm/search_test.go) | the qualifiers and bounds (`TestR_NPM_037_TheQualifiersAndTheBoundsOfASearch`), the answer's bytes (`TestR_NPM_037_TheAnswerIsWhatNpmAndPnpmRead`), what a fill reads of a document, the keywords of a manifest, the folded columns |
| Unit, lookup | [lookup_test.go](../../internal/formats/npm/lookup_test.go) | the digests as npm writes them and the 404s (`TestR_NPM_039_TheLookupAnswersWhatTheRepositoryStores`); the member of a virtual repository by tier, read scope and delivery rules (`TestR_NPM_039_AVirtualRepositoryAnswersFromTheMemberTheTarballWouldComeFrom`) |
| Unit, reindex | [formatdata/npm/reindex_test.go](../../internal/formatdata/npm/reindex_test.go) | the rebuild of one version from a tiny tarball, damaged, refused and an unavailable blob store (`TestR_NPM_035_TheRebuildOfOneVersion`); the checkpoint after every step at a batch of two and the tag rules (`TestR_NPM_035_TheCheckpointFollowsEveryStep`) |
| Unit, deploy | [deploy_test.go](../../internal/formats/npm/deploy_test.go) | the request read from tiny tarballs (`TestR_NPM_036_ADeployReadsThePublishFromTheTarball`: the normalized manifest, the canonical path, the name, version, tag and archive refusals), and the refusals before the body (`TestR_NPM_036_ADeployOfAnotherFileIsRefusedBeforeTheBody`) |
| Scanner | [publish](../../internal/formats/npm/publish/) | the body rules, the 96 MiB streaming bound, `FuzzPublishScanner` |
| Fuzz | `FuzzMatch` (own, escaped-path properties), `FuzzKitMatch` and `FuzzInspect` (the kit's, R-ARCH-028), `FuzzPublishScanner` | no panic, canonical names, classified errors |
| Integration | [test/integration/npm](../../test/integration/npm/) | against PostgreSQL and the object store, with replicas started through `app.New` (`testenv.NewStack`, `Start`, `Do`): publish rows and item, tags and the latest guard, immutability, the retry on another replica, concurrent publishes of two versions, of one new name and of look-alike names, ownership races, auto claim, archive rules, limits, a slow 64 MiB publish (no transaction held while the body arrives, a live heap below the tarball's size), the route contract over the real chain and the store's writes; [documents_test.go](../../test/integration/npm/documents_test.go): publish then view on another of three replicas 100 times with Valkey reachable, 50 iterations of publish, tag and unpublish with Valkey unreachable, validators and `304` on every replica, the clock rules, 1,000 versions; [mutations_test.go](../../test/integration/npm/mutations_test.go): tag writes and concurrent writes of all kinds; [deploy_files_test.go](../../test/integration/npm/deploy_files_test.go): a tarball through `/files/` at another path and at its own, then the package document and the byte-identical tarball, then other bytes refused (R-NPM-036); [search_test.go](../../test/integration/npm/search_test.go): a package found right after its publish, `scope:`, a caller without `read` on a member, one name of two members, a remote's stored document and no search upstream, a remote package whose `latest` a block hides found by the version below, a local package's visible candidates read by the data port (R-NPM-037, Q-NPM-114); [reindex_test.go](../../test/integration/npm/reindex_test.go): a cleared file count restored after a seeded checkpoint and by a second reindex, the revisions only where values changed, a virtual's drop in `cache_invalidation` (R-NPM-035); [lookup_test.go](../../test/integration/npm/lookup_test.go): the lookup on the role `api` for a local version, through `npm-all` a local and a cached remote version, an uncached one 404 without an upstream request, `read` required (R-NPM-039); [exposure_test.go](../../test/integration/npm/exposure_test.go): R-NPM-048 and R-EP-018 on a second endpoint `customers` with the rule of R-EP-012 (see [endpoints.md](endpoints.md#tests)) |

```sh
go test ./internal/formats/npm/...
go test -run '^$' -fuzz '^FuzzPublishScanner$' -fuzztime 2m ./internal/formats/npm/publish/
go test -run '^$' -fuzz '^FuzzMatch$' -fuzztime 2m ./internal/formats/npm/
set -a; . .dev/integration/env; set +a; go test -count=1 -p 1 -tags integration ./test/integration/npm/...
```

### What is not verified

- The order in which libnpmpublish, pnpm and Yarn write the members of the body (the scanner does not assume one).
- Publish with pnpm, Yarn 1 and Yarn 2+ in the unit and integration tiers: the clients run in the end-to-end client matrix only ([e2e.md](e2e.md)), which is not part of `make test`.
- The revocation criterion of R-NPM-019 (`npm ping` fails on every replica within 2 s of a revocation) is not tested here: the authentication stage's bound is tested in the identity area (R-AUTH-023); ping and whoami answer 401 for the subject that stage produces.
- Compression of documents is tested with gzip only; a client that sends another coding gets the identity form.
- Publish, `npm view`, `npm unpublish`, `npm dist-tag`, `pnpm` and Yarn against the documents in the unit and integration tiers: the real clients run in the end-to-end client matrix ([e2e.md](e2e.md)).
- The audit with real clients is not in the unit and integration tiers: npm 10, 11 and 12, pnpm 10, 11 and 12 and Yarn 4 were run by hand on
  2026-10-31 against an in-process replica with the counting upstream as provider (advisories reported, the notice printed by npm only, the 501
  at `npm-local`, pnpm 10 after 2 min 20 s); the matrix scenario `audit` repeats it in CI. The criterion that compares with the public
  registry's advisories and the drain criterion of R-NPM-038 (the forwarding pod deleted during a 20 s forward) have no test yet.

## Names and versions

### `name`

R-NPM-002. Code: [internal/formats/npm/name](../../internal/formats/npm/name/).

| File | Responsibility |
|---|---|
| [name.go](../../internal/formats/npm/name/name.go) | `Name`, `Parse` (an already decoded name, lookup rules), `ParseEscaped` (decode once, then `Parse`), `Normalize`, `Name.EscapedPath`, `Fold`, `LookAlike`; the error shape |
| [new.go](../../internal/formats/npm/name/new.go) | `ValidateNew` and `ParseNew` (the rules for a newly published name), `IsCoreModule` |

Two rule sets, one canonical form. `@scope/name` or `name`, case kept, is the package identity in the request descriptor, in
include and exclude patterns ([R-NPM-003](../spec/formats/npm.md)) and in permission and claim coordinates.

| Question | Function |
|---|---|
| A name from a request path (`@acme%2fui`, `%40acme%2Fui`, `@acme/ui`) | `ParseEscaped`: decodes exactly once and refuses a `%` that is left, so `a%2525b` never reaches an upstream. The router must hand it the *escaped* path segment(s), never a path in which `%2f` has become `/` |
| A name that is only looked up (remote and virtual repositories serve upstream names unchanged) | `Parse`: legacy capitals allowed; refuses empty, `.` and `..` segments, control characters, a backslash, `%`, invalid UTF-8, more than one `/`, more than 512 bytes (Q-NPM-14) and `-` |
| A name being published | `ParseNew`: also lower case, `[a-z0-9._-]` only, 1 to 214 characters, scope and name start with a letter or digit (Q-NPM-14), unscoped names are no core module, `node_modules` or `favicon.ico` |
| The look-alike check of a local repository | `Fold` (value stored in `npm_packages.name_fold`) and `LookAlike`. The unique index on `name_fold` is what enforces it under concurrency; `LookAlike` is for messages and tests |
| A request path to build | `Name.EscapedPath`: `@scope%2fname`, the form npm clients use |

Every refusal is an `*errs.Error` of kind `Invalid` and code `npm_invalid_name` (`name.CodeInvalid`). The detail quotes the name as
printable ASCII, cut at 64 characters, so it is safe to log and to return.

The Node.js core-module list (`IsCoreModule`) is a `switch`, not a package variable (R-ARCH-032 forbids package-level maps and
slices outside the registries). It is validate-npm-package-name 8.0.0's list. When a new Node.js release adds a core module,
add the name to the switch and to the table in `TestCoreModules`.

### `semver`

R-NPM-007 (version check, tag rule), R-NPM-016 (dist-tags, `latest`), R-NPM-031 (highest SemVer), R-NPM-048 (exposure ranges).
Code: [internal/formats/npm/semver](../../internal/formats/npm/semver/).

| File | Responsibility |
|---|---|
| [version.go](../../internal/formats/npm/semver/version.go) | `Version`, `Parse`, `ParseCanonical` (the one rule for a version Quader stores, lists and serves, Q-NPM-180), `ParseNode`, `Clean`, `Compare`, `CompareBuild`, `Sort`, `Rsort`, `OrderTexts`, error codes |
| [range.go](../../internal/formats/npm/semver/range.go) | `Options`, `ParseRange`, `Range.Satisfies`, `Validate`, `ParseForExposure`, `MaxSatisfying`, `MaxSatisfyingStrings`; the port of node-semver's `Range.parseRange` |
| [tokens.go](../../internal/formats/npm/semver/tokens.go) | node-semver's token grammar as Go regular expressions (compiled on first use), the ECMAScript whitespace set |
| [tag.go](../../internal/formats/npm/semver/tag.go) | `ValidateTag`: the dist-tag name rule |
| [corpus_test.go](../../internal/formats/npm/semver/corpus_test.go) | the node-semver corpus: about 600 rows of range, options, formatted range and satisfying versions |

Which entry point to use (Q-NPM-15):

| Situation | Function |
|---|---|
| A version a client publishes | `Clean` (npm's `clean()`: trim, strip leading `=` and `v`), then `Parse` on the result, and compare `Canonical()` with it (R-NPM-007 step 3) |
| A version Quader stores, compares or renders | `Parse`: SemVer 2.0.0 as written, no `v`, no whitespace. `Version.String()` keeps the build metadata, `Canonical()` is node-semver's `version` without it |
| A version from an upstream document or a tarball file name | `ParseNode(s, false)`: what `new SemVer(s)` accepts (trim, leading `v`) |
| A client's loose text (none today) | `ParseNode(s, true)` |
| A dist-tag name | `ValidateTag`: 1 to 128 characters, starts with a letter or digit, and not a strict-valid range (`1.x`, `v1.4`, `x`, `1.2.3`) |
| The version bound of an exposure rule | `ParseForExposure` (R-NPM-048, Q-NPM-16); the adapter's `ValidateRange` calls it and discards the range, its `InRange` keeps the parsed range in the format's memo ([Exposure](#exposure)) |
| The highest of a document's versions | `MaxSatisfying` / `MaxSatisfyingStrings`, or `Sort` + the last element; ties of equal precedence keep the first, as node-semver does |

Ranges are a port of node-semver 7.8.5, not a reimplementation of its documentation: the same token grammar, the same
rewriting steps in the same order (build strip, hyphen, comparator trim, tilde and caret trim, caret, tilde, x-range, star, `>=0.0.0`),
so the accepted language is the library's and not a neighbour of it. `Options.IncludePrerelease` changes the desugaring (lower bounds
become `-0`) and the satisfaction test; `Options.Loose` is node-semver's loose mode, which drops comparators it cannot parse
instead of refusing the range. The pre-release rule is node-semver's: a version with a pre-release satisfies a comparator set only
when a comparator of that set has a pre-release on the same `[major, minor, patch]`, unless `IncludePrerelease`.

Deliberate differences from node-semver (everything else is identical):

| Difference | Where it is decided |
|---|---|
| Numeric pre-release and build identifiers compare exactly at any length; node-semver converts to a float, so identifiers above 2^53 compare equal there | Q-NPM-15 |
| A range longer than `MaxRangeLength` (4096 bytes) is refused | Q-NPM-16 |
| `ParseForExposure` accepts a range only if it parses with and without `IncludePrerelease` | Q-NPM-16 |

An `*errs.Error` of kind `Invalid` carries the code: `npm_invalid_version`, `npm_invalid_range`, `npm_invalid_tag`. The codes are
declared in the package and registered in [errs/codes.go](../../internal/errs/codes.go) (`CodeNPM…`, block `M2 npm`).

### Tests and how to extend them

| Test | What it pins |
|---|---|
| `TestParseEscaped`, `TestNormalizeAndEscape`, `TestValidateNew`, `TestCoreModules`, `TestFold` ([name_test.go](../../internal/formats/npm/name/name_test.go)) | the tables of R-NPM-002: accepted and refused names, every escaping form, the new-name rules including the length edge at 214, the fold |
| `TestParse`, `TestParseNode`, `TestClean`, `TestCompare`, `TestSort`, `TestValidateTag` ([semver_test.go](../../internal/formats/npm/semver/semver_test.go)) | the version grammar and precedence tables, the chain of SemVer 2.0.0 item 11, the tag rule |
| `TestCorpus` ([range_test.go](../../internal/formats/npm/semver/range_test.go), data in [corpus_test.go](../../internal/formats/npm/semver/corpus_test.go)) | node-semver behavior: valid or not, formatted range, satisfying versions, for strict, `includePrerelease` and loose |
| `TestPrereleaseRule`, `TestStrictAndLoose`, `TestWhitespace`, `TestRangeLength`, `TestExposureRange`, `TestMaxSatisfying` | the pre-release rule, strict against loose, ECMAScript whitespace, the size bound, R-NPM-048 |
| `FuzzName`, `FuzzRange` | no panic; the canonical name is a fixed point of normalization and `Parse`, and its escaped path parses back; `parse(format(v)) == v`; the formatted range re-parses to one that accepts the same versions |

The corpus is plain data in a Go file, with no JavaScript in the repository. To add a row, run node-semver on the range locally
(the expected values of the current rows come from 7.8.5: `new Range(text, opts)`, its `range` property, and `test` on
`corpusVersions`) and paste the result. Run the fuzz targets longer than the unit run when you touch the grammar:

```bash
go test ./internal/formats/npm/semver/ -run '^$' -fuzz FuzzRange -fuzztime 2m
go test ./internal/formats/npm/name/   -run '^$' -fuzz FuzzName  -fuzztime 2m
```

If you change `tokens.go` or the rewriting in `range.go`, compare against node-semver on a few ten thousand generated ranges before
you trust the corpus alone; the corpus pins known cases, a differential run finds the ones nobody thought of.

## Manifests and tarballs

A publish carries two descriptions of one package: the version manifest in the request body and the
`package.json` inside the tarball. R-NPM-007 requires that the tarball is what an installer would
extract, and that the two descriptions agree on everything that changes what is installed or run. The two
packages implement exactly that; neither opens a connection or touches a store.

### Request path through the libraries

```mermaid
flowchart LR
    body[publish body] --> pub[publish scanner<br/>publish/]
    pub -->|decoded tarball stream| tb[tarball.Validate]
    pub -->|version manifest bytes| mp[manifest.Parse]
    tb -->|Result: package.json, Facts, digests| cmp
    mp --> cmp[manifest.CheckIdentity<br/>manifest.CheckConsistency]
    cmp --> st[manifest.Stored]
```

The publish path ([publish.go](../../internal/formats/npm/publish.go)) streams the attachment into the spool, validates the tarball from the spool with
`tarball.Validate`, parses the version manifest with `manifest.Parse`, and compares with `CheckIdentity` and `Mismatches` (rejecting through `CheckConsistency` in `reject` mode).

### `manifest`

| File | Responsibility |
|---|---|
| [manifest.go](../../internal/formats/npm/manifest/manifest.go) | `Manifest` (generic JSON tree, numbers kept as `json.Number`), `Limits`, `Read`, `Parse`, `Decode`, the depth scan, the three error constructors and their codes |
| [version.go](../../internal/formats/npm/manifest/version.go) | `CleanVersion`: semver's loose `clean()` |
| [steps.go](../../internal/formats/npm/manifest/steps.go) | One function per normalization step, `Facts` |
| [gitspec.go](../../internal/formats/npm/manifest/gitspec.go) | `CanonicalGitSpec`: hosted-git ranges in npm's canonical form |
| [compare.go](../../internal/formats/npm/manifest/compare.go) | `Normalize` (the union, in dependency order), `Mismatches`, `CheckConsistency`, `CheckIdentity` |
| [stored.go](../../internal/formats/npm/manifest/stored.go) | `Stored`: the request manifest with server-controlled fields replaced, `HasInstallScript` |
| [repository.go](../../internal/formats/npm/manifest/repository.go) | `RepositoryURL`: a version's `repository` as the https URL a provenance's certificate names (R-SIG-084) |

Steps (R-NPM-007 step 3), each tested alone and each idempotent:

| Function | Does |
|---|---|
| `NormalizeName`, `NormalizeVersion` | trim the name; clean the version |
| `NormalizeDependencies` | string and array forms to objects; drop non-string ranges; canonical hosted-git ranges |
| `NormalizeBundleDependencies` | rename, expand `true`, reduce an object, add missing names with `*`, sort |
| `NormalizeBin` | string/array to object; base-name keys; clean targets; `directories.bin` from `Facts` |
| `NormalizeScripts`, `AddGypInstall` | strip `node_modules/.bin/`; add `node-gyp rebuild` by npm's and Yarn 1's rules |
| `NormalizeEngines` | array form to object (Yarn 1) |

Bounded reading: `Read` takes at most `max+1` bytes, so a 2 GiB source costs about 1 MiB; `Parse` refuses
an oversize or too deeply nested document (default 1 MiB, depth 64) before the decoder allocates a node.
Errors are `*errs.Error` with the native npm codes `npm_bad_publish` (400), `npm_manifest_mismatch` (400) and
`npm_too_large` (413). The codes are strings of these packages and are registered in `internal/errs` (the problem catalog).

### `tarball`

| File | Responsibility |
|---|---|
| [tarball.go](../../internal/formats/npm/tarball/tarball.go) | `Validate`, `Limits`, `Result`; the reader stack over `untrusted.NewGuardedTar` (Q-ARCH-1600) with `AdmitGlobalHeader` (Q-ARCH-1599); the walker with the path, link and duplicate rules; `splitName` cleans a name after its first component, `twin` holds a second copy of a file against the first (Q-NPM-141); `openArchive` tells gzip from a plain tar, `place` passes over a folder that comes again (Q-NPM-7690); `charge` charges an entry before it is kept (Q-NPM-33570) |

`Validate(ctx, r, limits)` reads a tar once, gzip-compressed or plain. The reader stack, outermost first: a source
reader (context, compressed-bytes cap, count) feeds a tee into SHA-1 and SHA-512, then a buffered reader and a
byte counter (compressed position for the ratio check, and a 64 KiB guard while the gzip header is parsed),
then `compress/gzip` with multistream off (left out for a plain tar), then a reader that caps the inflated bytes, then `archive/tar`. The
walker looks at each header, reads every regular file through one SHA-256 and keeps its size and sum (40 bytes, counted
against `MaxPathBytes`); content is kept only of `package.json` (1 MiB) and the first top-level README (64 KiB). The rest is
still inflated, so the inflation cap is what bounds the cost of a bomb. After the last entry the rest of the inflated stream must be zero padding, the gzip
trailer is verified, and the rest of the file must be zero padding too (`untrusted.OnlyZeros`, Q-ARCH-1601).

Two more rules sit beside the per-entry limits. The inflating reader caps the whole archive at `MaxTotalRatio` (100) times the compressed bytes the inflater has consumed plus 64 MiB (Q-NPM-3460), so a publish that costs gigabytes of inflation
pays for them in upload (Q-NPM-54). The walker keeps the link entries, and `linkChains` runs after the last entry: a link target that passes through another link before its last component is refused, because the lexical check
resolves `sub/l2/../..` as if `l2` were a folder (Q-NPM-55).

What a walk records: `Facts.Files` (install paths of regular files, for `binding.gyp`, `*.gyp` and
`directories.bin`), file count and unpacked size (`dist.fileCount`, `dist.unpackedSize`), `HasShrinkwrap`, the
README, the parsed `package.json`, the digests of the compressed bytes. Memory is proportional to the entry
names (capped at 32 MiB of bookkeeping) plus 1 MiB for the manifest, not to the tarball.

The limits and the reasons for each are in [Q-NPM-17](../spec/formats/npm.md#q-npm-17--limits-of-the-streaming-tarball-pass-and-of-manifest-reading);
the archive rules in [Q-NPM-18](../spec/formats/npm.md#q-npm-18--tarball-archives-that-two-readers-could-resolve-differently).

### Tests

| Tier | Where | What it proves |
|---|---|---|
| Table tests | `*_test.go`, names start with the requirement ID | every step; every path rule; every limit with a crafted input (a 2 GiB declared `package.json`, JSON nested 100,000 deep, a gzip bomb, a ratio bomb) |
| Differential corpus | [testdata/prepare/](../../internal/formats/npm/manifest/testdata/prepare/) | the manifest npm's own `prepare()` produces and the raw `package.json` compare equal under `Normalize` |
| Fuzz | `FuzzManifest`, `FuzzTarball` | no panic; limits hold; `Normalize` idempotent; every accepted tarball satisfies the path invariants and the digests match |

Crafted archives are built in the test by code ([build_test.go](../../internal/formats/npm/tarball/build_test.go));
no large blob is committed. Fuzz regressions live in `testdata/fuzz/` and replay on every `go test`.

Run the fuzz targets for two minutes each:

```sh
go test -run '^$' -fuzz '^FuzzManifest$' -fuzztime 2m ./internal/formats/npm/manifest/
go test -run '^$' -fuzz '^FuzzTarball$'  -fuzztime 2m ./internal/formats/npm/tarball/
```

### Extension checklists

Add a normalization step:

1. Add a failing case to [corpus.json](../../internal/formats/npm/manifest/testdata/prepare/corpus.json) that shows the
   rejection (a manifest and the files of the tarball).
2. Regenerate the expectation from the npm that ships the step (the script and its arguments are at the top of
   [generate.js](../../internal/formats/npm/manifest/testdata/prepare/generate.js)); commit `prepared.json`.
3. Write the step as a function in `steps.go` that mutates one manifest, is idempotent and leaves what it does
   not understand alone; call it in `Normalize` in dependency order.
4. Add a table test for the step in `steps_test.go` (the helper `runStep` also runs it twice).
5. If it touches a field that is not compared yet, add the field to `comparedFields` in `compare.go`.
6. Update the step list in R-NPM-007 and, when it is a deviation, a decision block.

Add a tarball rule:

1. Put the check where the information is available: header-only rules in `walker.entry`, tree rules in
   `walker.place`, whole-stream rules in `Validate`.
2. Add a crafted archive to `TestPathRules`, `TestLinks` or `TestStreamErrors`, and a seed to `FuzzTarball`.
3. Document the rule in R-NPM-007 step 3 and in [Q-NPM-18](../spec/formats/npm.md#q-npm-18--tarball-archives-that-two-readers-could-resolve-differently).

### Security notes

- Every byte `tarball.Validate` and `manifest.Parse` see is publisher-controlled. Entry names are never used
  as file-system paths, nothing is unpacked, and a name in an error message is cut to 80 bytes.
- The rules that exist so that the validated manifest is the installed one (copies of a file that differ, unclean
  names, case variants of `package.json`, links, a PAX global header with more than the comment of `git archive`) are listed in R-NPM-007; each has a test that
  would fail if the rule were removed.
- The comparison of `scripts.preinstall`, `install` and `postinstall` is what stops a manifest that shows no
  install script from publishing a tarball that has one.

### What is not verified

- Yarn 1's normalization steps (`binding.gyp` rule, `engines` arrays) follow the specification text; no Yarn runs
  in the development environment.
- `directories.bin` cannot see an empty folder of the source tree, which npm lists as a bin entry.
- Hosted-git ranges for the gist host and ranges that need percent-decoding are left unchanged.
- Unicode normalization collisions between entry names are not checked.
- The ratio check is approximate by design (a 128 KiB allowance for the inflater's read-ahead).

## Remote fills record the version

The fill hook of a remote repository (`commitFill` in [hooks.go](../../internal/formats/npm/hooks.go)) records the tarball it cached as a version: for a path that `Classify` maps to a content item with a package and a
canonical version it ensures the package row, writes the version row (or links the item to the live one) with the item as lead item and raises the revision. No npm rows are written: the remote's documents come from the
`npm_remote_*` tables. A published and a cached version are told apart by the class of the repository. The removal hook of a remote (`removeCached`) deletes the version row of a removed tarball, so a cache that
evicts and fetches again writes a new row and a finding of the version re-detects (R-VULN-011, R-VULN-012, Q-VULN-37). The fill and the removal are
the only writers of a cached tarball's version, so every cached tarball has one (Q-VULN-67). Tested by
[remote_vuln_test.go](../../test/integration/npm/remote_vuln_test.go).

## External dependencies

A virtual repository rewrites the tarball URL dependencies its listed generic remotes fetch exactly as written
([R-NPM-034](../spec/formats/npm.md#r-npm-034--external-dependency-rewrite), [external.go](../../internal/formats/npm/external.go)).

| Step | Where |
|---|---|
| A write refuses a key that names no generic remote of the project (422 `unknown`) | `checkNPMExternal` ([repository/validate_npm.go](../../internal/repository/validate_npm.go)) |
| The list's keys, read against the snapshot: generic remotes of the project that serve today; a key that stopped serving is logged once per process | `(*Format).externalRemotes`, `externalSkipped`, `Host.Files().Remote` |
| Their keys and upstream URLs join the merged document's content, so its ETag and rendition follow them | `virtualSource` ([handlers_virtual.go](../../internal/formats/npm/handlers_virtual.go)), `externalFingerprint` |
| The rewrite of `dependencies`, `optionalDependencies`, `peerDependencies` of every version, after the merged-metadata cache | `rewriteExternal` in `serveFull` ([handlers_remote.go](../../internal/formats/npm/handlers_remote.go)) |
| `GET -/external/{remote}/{path}` handed to the remote's route at `/files/`, decided for the caller there | `handleExternal`, `Host.Files().ServeFile` ([dispatch/handover.go](../../internal/api/dispatch/handover.go), ADR-525) |

Tests: the rule, the list, the log and the route in [external_test.go](../../internal/formats/npm/external_test.go) (unit), the write's
refusal in [validate_npm_test.go](../../internal/repository/validate_npm_test.go) (unit), the hand-over in
[dispatch/handover_test.go](../../internal/api/dispatch/handover_test.go) (unit), the install through a virtual repository in
[test/integration/npm/external_test.go](../../test/integration/npm/external_test.go), with the refusal on the role `api`.
