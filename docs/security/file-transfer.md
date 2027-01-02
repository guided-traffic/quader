# File transfer: content isolation, hidden existence and the write path

Status: the raw transfer of the generic local class and the items operations are implemented
([internal/items](../../internal/items/) stores, [internal/files](../../internal/files/) decides over it,
[internal/api/rawfiles](../../internal/api/rawfiles/) and [internal/api/edge](../../internal/api/edge/) serve; the developer view is
[files.md](../developer/files.md) and [items.md](../developer/items.md)). This page describes the mechanisms of `/files/` and of the items operations that have a
security relation. The decision itself is [permissions.md](permissions.md); the model, the path rules and the patterns are
[repository-model.md](repository-model.md).

## What is stored is served as stored, to whoever may read it

A generic repository neither scans nor validates what it stores (H-131 in
[formats/generic.md](../spec/formats/generic.md)). Everything below is about keeping stored content from becoming a weapon
against Quader's own origin, and about who may write and read it.

## The UI's content routes (R-API-025, Q-UI-106)

The session cookie reaches the role `api` only, so the UI downloads and uploads through `GET`, `HEAD` and `PUT
/api/v1/projects/{projectKey}/repositories/{repoKey}/content/{path}` and not through `/files/`. The routes are the code of `/files/`
(`rawfiles.Handler.serve`), so every decision in this page applies to them unchanged, and a caller without `read` gets the same `404`;
the download limits charge a `GET` or `HEAD` as the same repository's `/files/` download ([usage-and-limits.md](usage-and-limits.md)).
Three properties are particular to them. They answer a request that the session cookie did not authenticate with the `404` of an unknown
path, before any decision, so a token is never accepted on `api` for bulk traffic. A `PUT` carries the session's CSRF token like every
unsafe request of a session: the check reads the token header and the origin and never the body, so a streamed body is checked like a
decoded one. A `PUT` above `ui.deploy.max_upload_bytes` is refused with `413` when the deploy has decided the caller and before the body is
spooled. Their responses carry the content headers below, `same-origin` among them, because the session cookie authenticated the request.

## Content isolation (R-ARCH-007)

The UI, the management API and `/files/` share one origin. A file such as `evil.svg` is therefore served so that a browser can
neither render nor script it as part of that origin. [httpserver.ContentWriter](../../internal/httpserver/content.go) wraps the
writer of a response that carries a file:

| Header | Value | Purpose |
|---|---|---|
| `X-Content-Type-Options` | `nosniff` | the declared type is the type; also set on every answer by the chain |
| `Content-Security-Policy` | `sandbox; default-src 'none'` | a document opened from the URL runs without an origin and without scripts |
| `Cross-Origin-Resource-Policy` | `same-site`; `same-origin` when the session cookie authenticated the request | another site cannot load the content as a subresource, and with the session cookie, which `SameSite=Lax` sends with a sibling host's subresource requests, no other origin can (Q-ARCH-86, `ContentWriterFor`, unit test `TestR_ARCH_007_SessionContentIsSameOrigin`); the UI's downloads are navigations and its images are same-origin, so neither is affected |
| `Content-Disposition` | `attachment; filename*=UTF-8''<name>` | a browser downloads instead of rendering; the name is percent-encoded per RFC 8187 |

The wrapper sets them when it is created, again at `WriteHeader` and again at the first `Write`, so code between those points that
deletes or overwrites one of them does not change what is sent (unit test `TestContentWriter`). The same set, with the same checks,
is on `200`, `206`, `304` and `HEAD`. The directory index of a folder is a page Quader renders itself: it has `nosniff`,
`same-site` and the policy without `sandbox`, and no disposition, and every name in it is HTML-escaped and linked as `./` plus the
percent-encoded name, so `javascript:x` stays a relative path. Problem answers carry none of this: their body is not content.

A format route is wrapped by `formats.ServeRoute` with the same set: `Download` with the disposition, `Metadata`, `Computed` and `Volatile` without it
(`RouteKind.WrapsContent`). A `Volatile` route is a search, and its answer carries package-derived text (titles, descriptions, icon URLs) that an
uploader chose; it is therefore under the headers as a document is (Q-ARCH-258, ADR-137), and `TestR_ARCH_007_ServeRouteWrapsTheContentRoutes` removes the
policy from inside such a handler and reads it back at the status line. Before this, such a route was a contract violation the kit could only report; now the
core guarantees the headers and the kit still fails a `Volatile` route that serves a stored item, or an `Upload`, `Delete` or `Admin` route that returns
package bytes.
The media type is the one the uploader sent, parsed as a media type and stored in its normalised form (a value that does not
parse is `400 invalid_header`). It is never derived from the content. An upload without one, with `application/octet-stream` or
with the type of a form's body (`application/x-www-form-urlencoded`, which wget and PowerShell send by default), stores the type its
name has in the table of content types (`ContentTypes` of [content_types.go](../../internal/items/content_types.go), R-OPS-034, Q-GENERIC-11):
passive text (Markdown, plain text, JSON, YAML, TOML, CSV), archive and package types, and the operator's
`content_types.overrides`. A read of a file whose stored type is empty or `application/octet-stream` asks the same table (Q-OPS-487);
any other name is served as `application/octet-stream`. The table is Quader's own and reads no host file such as `/etc/mime.types`
(Q-OPS-486).

**What a stored `text/html` does today, and what the guess can cause.** An uploader who sends `Content-Type: text/html` stores it, and
the file is served with it, but as an attachment (`Content-Disposition: attachment`), with `nosniff` and the policy `sandbox;
default-src 'none'`: a browser that opens the address saves the file, and one that renders it anyway runs it without an origin and
without scripts. The same holds for `image/svg+xml` (the `evil.svg` of the integration test `TestE1_4_RawTransfer`). The guess adds no
type a browser renders as a document or runs: Quader's own part of the table holds no HTML, SVG, XML, JavaScript, CSS, PDF or image
type, a unit test (`TestR_OPS_034_TheTableHoldsNoTypeABrowserRendersOrRuns`) fails for one, an override an operator adds is his
decision and still served under the headers above, and a name like `index.html` stays `application/octet-stream`. So the
guess gives no uploader a way to get a script to run on Quader's origin that sending the type itself did not give, and that one is
closed by the headers above, not by the type.

## Paths and patterns

The path is canonicalised by `repository.CleanPath` before any authorization (see [repository-model.md](repository-model.md)), and
the paths that `net/http.ServeMux` would silently rewrite (`a//b`, `a/../b`) reach the handler through `Router.HandleUncleaned` and
are refused with `400 invalid_path`, not redirected; so is an empty segment right after the key (`/files/<project>/<key>//x`). The
`path` parameter of the items operations follows the same rules once decoded, the backslash and the 2,048-byte and 255-byte limits
included, and an oversized path is refused by its length before anything else looks at it (`CheckItemPath`). `CleanPath` does not
count the ending of a checksum file, so that the longest file has its checksum files; the item store measures every path it writes
in full (`CheckPath`), so nothing is stored at such a longer path. The patterns of a repository are routing rules for every caller:
a deploy outside them is `403 not_admitted` for an administrator too, a read or a delete of such a path is a `404` through `/files/`
while the management items operations still show it; their delete removes it for a holder of `content:bypass` only (Q-AUTHZ-162).

## Raw paths of a package format

`/files/` is the raw view of every repository, npm's included, and the generic layer decides a path of such a repository on the
coordinate the format gives it: the package and the version of `@acme/ui/-/ui-1.0.0.tgz` ([files.go](../../internal/files/files.go)
`locate`, [formats.go](../../internal/files/formats.go); Q-AUTHZ-160). The repository is looked up in the replica's snapshot for
it, before the decision, and the outcome of that lookup is answered only once the decision allowed the request; no item is
looked up before it. A listing and a subtree are decided per entry with the same classification (`authz.Classifier`), and the
items operations' shared authorization step decides the same coordinate. So a grant's name patterns, a token scope's and an
exposure rule's apply to a tarball as to its package, and a repository's name patterns hide a package under `/files/` as on the
npm protocol (`TestR_AUTHZ_005_FilesDecideNpmItemsOnTheirPackage`, `TestR_REPO_005_NameExcludeOfAnNpmRepositoryUnderFiles`).

Nothing reaches a repository of a format with a protocol of its own (every format but generic) beside the format's publish, so no raw
folder can block the path of a version's tarball and no file can sit where no document lists it. What a deploy through `/files/` does
there depends on the format:

- **The format takes it as its publish** (`formats.RawDeployer`: npm, PyPI, Maven, Helm, Go, Composer, Conda, CRAN, RubyGems, apk, pub and
  Hex). The files handler hands the request to the format's handler, which runs the checks of its own upload route: the archive's name
  and version, the ownership of the name, the immutability, the commit. A path the format does not give the file is refused (400 or
  422), except by PyPI, which stores a distribution at its canonical path whatever the request names. A folder is refused too.
- **Every other format** refuses it with `409 conflict`, after the decision and before the body is read (`FilesSeam.RawDeploy`,
  Q-ARCH-223; `TestR_STOR_007_FilesRefusesRawDeploysIntoFormats` for the order before the body), file or folder alike, and names the
  format's protocol address. A deploy by checksum and a file on the UI's content route are refused the same way in the formats of the
  first group too (`TestR_STOR_007_NoFormatWithAProtocolOfItsOwnTakesARawDeploy` for every registered format).

A delete of such content is a change of every package whose files it removes:
the generic layer hands the removed files to `FilesSeam.CheckRemoval` in the transaction that removes them or queues their job, and
the package ownership of R-AUTHZ-018 is asked for each package under its row lock; one refusal refuses the whole delete
(Q-AUTHZ-161, see [permissions.md](permissions.md)).

## The order of the checks on a write

The multipart forms of Helm, Pub, RubyGems and Ansible are bounded as a whole besides the limit of their file, so a form of empty or
repeated parts ends too: at the upload limit, for Ansible at twice its archive limit and 1 MiB because its client sends the archive as
base64 ([Q-HELM-110](../spec/formats/helm.md#q-helm-110--an-uploads-form-is-held-to-the-upload-limit-as-a-whole),
[Q-ANS-251](../spec/formats/ansible.md#q-ans-251--the-multipart-body-of-a-publish-ends-at-twice-the-archive-limit-and-1-mib)).

A `PUT` is checked in this order, and each step refuses before the next one costs anything:

1. the path (400), then `deploy` on it, before the body is read: a refused request sends no `100 Continue` and reads nothing;
2. class and patterns: a write to a virtual repository is its deploy target's, decided on the virtual address, so the target's grants,
   classified by the target's format, and the virtual repository's gate both hold (R-AUTHZ-009 rule 5, R-REPO-021); `405
   no_deploy_target` is told only to a caller the gate let through (`Decision.NoDeployTarget`), every other caller gets the 401, 403
   or 404 of R-AUTHZ-016, as on every format's routes (Q-REPO-549); the declared length and `storage.upload.max_size` (413) before the spool takes a byte; the replica's spool
   budget and the caller's share of it (503 with `Retry-After`, R-STOR-004), at the declared length and again as a chunked body grows;
3. after the body: length (400) and the digests the client announced (409; nothing is stored);
4. the credential authenticated again and the write decided again on the index the replica holds now, after the body and before
   anything is stored (R-AUTHZ-015's commit-time re-check, Q-AUTH-612): `deploy` with `overwrite` when an existing item has other
   bytes, `deploy` alone for a new file or an identical re-upload. A token revoked (401 `invalid_token`), a session ended (401
   `session_expired`), a group left (403 naming it) or a grant removed while the body was arriving stops the write, and the refused body never reaches the
   object store (integration tests: the put counter does not move; `TestR_AUTHZ_015_ADeployIsDecidedAgainWhenItCommits`,
   [permissions.md](permissions.md#a-write-whose-body-is-still-arriving));
5. in the commit transaction the item is locked; whether `overwrite` is held was settled before the transaction opened, so a path
   that appeared meanwhile is refused as a decision (`items.ErrOverwriteDenied`, then `Decide` for `overwrite`) and no decision waits
   inside the transaction (Q-STOR-144).

The item store that performs step 5 makes no decision and cannot: `internal/items` does not import `internal/authz` (the
architecture test `TestModuleBans` fails the build of that edge), and the generic layer reaches the object store and the items
tables only through it. The proxy's cache fills and a format's publish use the same commit, so a storage path exists that is not
decided by the generic layer; whoever calls it owns the decision before it (the request that caused a fill was decided before the
fill started, a format's request on the index of its dispatcher), and the audit row of an allowed write is the committer's `Extra`.

An allowed write is recorded with the change (`authz.write.allowed`, `artifact.deployed`) in one transaction: a failing audit
insert rolls the write back.

## Hidden existence

A caller without `read` gets the same `404` for a file that exists and one that does not, and for a repository that exists and one
that does not: the answer is made by the decision before any lookup (R-AUTHZ-016), and every "missing" answer on the same route is
built from `authz.NotFound()`. The integration test compares the bodies byte for byte, apart from the request path and the request
ID that the problem echoes. A refused write is `403` whether or not the target exists. An anonymous caller is `401` with a
challenge where no `public` level admits the read. The listing operations drop what the caller may not read, with one `PathsAllowed` call per
page instead of a refusal per entry, which would write a denial event for every omitted name. A page reads at most 100,000 rows in
queries that double in size from `limit + 1` up to 5,000 rows, so a page costs a few dozen queries whatever its size; a page that
ends at that bound beyond its last visible entry carries the item id of the last row it read as its cursor, never its path, sealed
with a key the ring derives for listings over the repository, the folder and the id: a client cannot write another item's id into a
cursor to learn where it sorts ([children.go](../../internal/items/children.go), [cursor.go](../../internal/items/cursor.go),
Q-STOR-62; `TestR_STOR_017_AListingOfAMostlyHiddenFolder`, `TestR_STOR_017_AHiddenPositionOpensOnlyWhereItWasSealed`).

One deliberate exception to "authorization before lookup": the request path looks up a key that the replica's snapshot does not hold
before it decides, so that a repository created through another replica is usable at once (Q-ARCH-40, H-155).

In an unlisted repository a caller who reads only by its level may read a file and no listing (R-GENERIC-018): a folder with its slash,
`children`, `items` and `stats` are refused before any lookup; a folder without its slash and a missing file are found or not by the
one lookup of a file's read and then asked of the decision point (`mayList`, in memory), so both answer the bytes of a missing path
after the same statements, and both count as a refused request ([visibility.md](visibility.md#unlisted-repositories)).

## Integrity of a download

A whole body is verified against the blob's SHA-256 while it is streamed; the last `storage.download.hold_back` bytes are not
released before the digest matched, and a mismatch cuts the connection (R-STOR-013). A file no larger than `hold_back` is checked whole
before its first byte, so its mismatch takes another copy or is answered like any damaged file, within the read's memory charge
([storage.md](../spec/storage.md) Q-STOR-232). A range is served as stored and cannot be
verified (H-11 in [storage.md](../spec/storage.md)). Only evidence about the object marks a blob `corrupt`; a transport error aborts
the response and changes nothing. `Content-Length` is always declared, so a response that a shutdown deadline cut is detectable.
A finished response is not left half delivered by an exiting replica either: a connection that closes during the shutdown with
bytes the peer has not acknowledged is held until it has (at most the commit grace), and one that is cut or still overdue is reset,
so the client never takes a truncated body for a complete one and learns of a cut at once (Q-ARCH-187).

A file whose every stored copy is damaged is refused before its first byte with `500 blob_unreadable`, one whose copies are missing with
`503 content_unavailable` (R-STOR-012). The refusal comes where it came before, after the read checks of the request, so only a caller
who may read the file learns that its copies are damaged. Its sentence says whose the fault is and names the request ID, never the
connection, the bucket, the key or the digest; the copies' states stand only in the log line under that ID
([storage.md](../spec/storage.md) Q-STOR-846, Q-STOR-847). A remote fetches the file again and holds the upstream's bytes to the recorded
digest, so a damaged copy is never replaced by other content (R-REPO-041, Q-REPO-701); a mirror's pass or the download queue that
does so names the damage in its failure, which the readers of those lists see (Q-REPO-702).

## Checksum files (R-STOR-010)

A checksum file beside a file (`<file>.sha256`, `.sha512`, `.sha1`, `.md5`) is decided twice: on its own path and on the file's, so a
path pattern narrows it as it narrows the file (Q-STOR-642). Its answer is the blob row's digest, which the file's description shows to
the same readers; the download gates do not apply to it. An uploaded one is checked against the computed digest and never stored when
it differs, so a declared digest is always the content's. One uploaded before its file binds only the same uploader's upload of that
file (Q-STOR-641): a holder of `deploy` cannot make another's upload fail by declaring a wrong checksum first, and holds at most
10,000 such declarations per repository, each for `storage.sidecars.pending_ttl`.

## Deploy by checksum (R-STOR-008)

A deploy may name its content by SHA-256 instead of sending it: explicitly (`Quader-Deploy-By-Checksum: ?1`, empty body) or by
`Expect: 100-continue`, answered before the body. Subject: content stored for other readers.

```mermaid
flowchart LR
  d["SHA-256 named"] --> r["≤ max_candidates files holding the blob"]
  r --> l{"caller may list it<br/>and download it now?"}
  l -- one yes --> c["the plain deploy's checks on the target<br/>(deploy, overwrite, patterns, limit, quota)"]
  l -- none --> n["404 content_not_found,<br/>same as unknown content"]
```

- **Knowing a digest is not enough.** One of the files that hold the blob must be one the caller may list (the file search's rule,
  `KindMetadata` with `Listing: true`, so a reader of an unlisted repository's level who could fetch a known path gets nothing) and
  download now: admitted by the patterns and the format, held by no gate (malware, vulnerability block, signatures, delivery rules),
  and read by the caller as an artifact, by the decision of its download: who reads metadata alone (`content:metadata-read`) lists the
  file and links nothing ([storage.md](../spec/storage.md) Q-STOR-783, `linkable` of [deploy_checksum.go](../../internal/files/deploy_checksum.go)). The link
  gives the caller nothing a download and an upload would not.
- **One answer for every refusal.** Unknown content, content only unreadable files hold, content held back and a switched-off
  installation answer the same `404 content_not_found` with the same body (Q-STOR-784, the integration cases `deployByChecksum` of
  `TestR_STOR_020_ItemProperties`). The time differs (H-3613).
- **Only SHA-256 names content.** A `sha-512` member must match too; SHA-1 and MD5 are not looked up. The transparent form links only
  a body of the stored length (Q-STOR-785), so a request whose bytes differ from its digest gets its bytes' answer.
- **The target is decided as for an upload.** `deploy` (and `overwrite`), the patterns, the format's rules, the upload limit and the
  quota hold; the commit records the deploy as any other.
- **The source records a download.** The file the link was decided on gets the caller's `artifact.downloaded` (with
  `audit.record_downloads`) and counts a download, once the deploy stored a file
  ([Q-STOR-36060](../spec/storage.md#q-stor-36060--a-deploy-by-checksum-is-a-download-of-its-source)): who reads a file's downloads sees
  who obtained its content. With `authz.audit.reads: all` the read is recorded too, as a download's is.

## Buffers and restarts

The download statistics and the repository activity are write-only buffers of a replica, flushed in batches and at shutdown; a crash
loses at most one interval of one replica. No request reads them. A request that is cut at the shutdown deadline while its body is
still arriving leaves nothing behind (the spool file is removed); one whose body has arrived runs on for the commit grace
(R-ARCH-024).

## A delete and its job

A delete decides `delete` on every item of the subtree, each on the coordinate its format gives it, and, for a package format, the
ownership of every package whose files it removes; one refusal refuses the whole delete before anything is removed (R-STOR-018,
Q-AUTHZ-161). A subtree up to `storage.delete.max_sync_items` is decided and removed in one transaction, on the rows that transaction
removes. A larger one is decided in full at the request and removed by the job `items-delete`, which removes only items up to the
highest id the request saw (Q-STOR-143). A subtree that empties between the count and the check queues no job, and a job that names
no such id, or no subject, removes nothing (Q-STOR-192).

The job acts for the caller only while a request of that caller would be allowed (Q-STOR-190). It carries who asked: the principal,
the ID of the token or the session, and the endpoint ([authz.JobSubject](../../internal/authz/jobsubject.go)), never a grant and never a
secret. Before each batch it reads what that caller holds then ([auth.JobStanding](../../internal/auth/standing.go), Q-AUTHZ-260): the
principal's status, kind, name and groups from the principal cache under the freshness gate of R-AUTH-023, and the token's or the
session's row by its ID from PostgreSQL, from which the token's scope and a CI token's frozen bundle come; for a session it follows the
sessions a re-authentication replaced it by (Q-AUTHZ-262). It finds the repository by its ID: a repository moved to another project is
decided, and named, where it is now, one created under the old name is never touched, and one that is gone or being deleted ends the job
as done; a disabled repository stops it unless the caller holds `content:bypass`; and a batch whose index still holds another
repository under that name waits for the next attempt rather than decide on it (Q-STOR-191). On that subject, and on the index
installed at that moment, the batch decides `delete` on each of its items, the ownership of the packages of its files and every path a
storage hook cascades to ([items/delete.go](../../internal/items/delete.go) `BatchGuard`, [files/delete.go](../../internal/files/delete.go)
`DeleteJobGuard`). In its own transaction, before it removes anything, the batch reads the token or session row again `FOR SHARE`
(`JobStanding.Hold`): a revocation or a withdrawal that committed before refuses it, and one that comes after waits for its commit, so no
batch removes anything after a withdrawal of the credential. The job stops without a further attempt, keeping what is left, naming the reason in its error and recording
`artifact.delete_stopped` with the caller as the actor (Q-STOR-193), when:

| Change | The job's error | Seen by the next batch |
|---|---|---|
| The token was revoked, for any reason | `invalid_token` | at once: the row is read by ID and held by the batch |
| The token's row was purged after it ended (`auth.tokens.retention_after_end`) | `invalid_token`, "no longer exists" | at once (Q-STOR-194) |
| The session was withdrawn: a sign-out (also the end of a user's other sessions), an administrator's end, a disable or a changed local administrator password, of the session itself or of a session that replaced it (a re-authentication, a sign-in of the same principal in the same browser), also after it had ended by time or by the session limit | `session_expired` | at once: the rows are read by ID and held by the batch |
| The session's row was purged, 30 days after its end | `session_expired`, "no longer exists" | at once (Q-STOR-194) |
| The principal was disabled, deleted or changed its kind (its sessions end with it; its tokens need not be revoked) | `principal_disabled` | within `auth.revocation_bound` |
| The principal left the group whose grant covered an item | `forbidden`, naming the root path | within `auth.revocation_bound` |
| A policy, a role binding or the endpoint's exposure no longer covers an item, the repository moved where the caller has no grant, or it was disabled | `forbidden`, naming the root path | within the bound of the index ([permissions.md](permissions.md)) or of the snapshot |
| A format refuses the removal of a batch's files (the package ownership of R-AUTHZ-018) | the format's code, `package_owned_by_other_owner` | in the batch's transaction |

A 403 names the path the request named, never the refused item, which may be one the caller cannot read: the job's error is read by
its creator and by every holder of `settings:read`. A cause behind an error, a database's text among them, goes to the replica's log and
never into the job's error (Q-STOR-193). A token that reached its expiry and a session that timed out, was evicted by the session limit
or was replaced by a re-authentication do not stop the job: nobody withdrew them, and the request they authenticated was accepted while
they lived (Q-AUTHZ-261, H-659). A store that does not answer, or an index that is not current, fails only the attempt; the queue
retries it. A job is never run without the guard. The integration tests withdraw each case before the job's first batch and revoke a
token while a running worker is between two batches (`TestR_STOR_018_TheDeleteJobDecidesEveryBatchOnTheStandingOfItsSubject`), stop
a job between two batches through the component test stage (`TestR_STOR_018_AWithdrawalBetweenTwoBatchesStopsTheJobAtTheNext`), move
and delete the repository between two batches (`TestR_STOR_018_TheDeleteJobFollowsItsRepositoryByID`), and refuse a later batch's
ownership and a folder batch (`TestR_STOR_018_EveryBatchOfTheDeleteJobAsksTheFormatAndDecidesItsFolders`).

## A copy, a move and their job

A copy or a move (R-STOR-019, R-STOR-119, [files/copy.go](../../internal/files/copy.go)) is decided in two steps. At the request: `read` on
the source path (a source the caller cannot see answers its 404), `deploy` on the target path (a target the caller may not know answers
the 404 of a missing one before its class or format is told, one it sees without `deploy` is reported per item). Then on every item,
before the transaction: `read` on each source item and for a move `delete`, `deploy`, the include and exclude patterns and
`storage.maxUploadSize` on each target path, `overwrite` on a target that holds other content, and the target's storage quota per unit; a
refused item refuses its unit, reported per item. A source item without `read`, or one the source keeps from the caller inside a
version, is counted and never named, and a version's copy answers the same for both (Q-STOR-866, Q-STOR-90180). A move asks the
source's format about the removal of its sources in the transaction, before anything changes, as a delete does: the package
ownership of R-AUTHZ-018 refuses the whole move (Q-AUTHZ-161). A dry run takes every step and rolls the transaction back. No byte is
read: the target's items reference the source's blobs.

**The source holds back from a copy what it holds back from a download** (Q-STOR-865, [files/copy_source.go](../../internal/files/copy_source.go)).
Each source file is asked as the caller's download of it at that moment: what an examination, a global claim or the endpoint's rules keep
from the caller is not there (a version kept whole is a 404); the source's patterns, stored bytes that are missing or damaged, the
format's serve check, the malware gate, the vulnerability block, the delivery rules and the signature gate refuse the unit with the
download's code, for a move as for a copy. So
`deploy` on a repository with weaker settings is no way around the source's. A check that is still pending is asked for as the download would,
for at most 100 files a run and none in a dry run (Q-STOR-90170). The transaction locks each source and compares its digest with
the one that was asked about; a file replaced in between is `source_gone`.

A copy out of a remote may ask its upstream before the transaction: a file the source's format names as missing from a version (a Helm
chart's `.prov`) is fetched through the remote as a GET of the caller, after its `read` on the path, through the populate check, the
delivery rules and the remote's limits, as a client's read of it; a failure other than the upstream's 404 refuses the version, so a
signature is never dropped unseen (Q-STOR-808, Q-HELM-41). A Helm chart its upstream no longer lists is asked for at the address the
index last named; where that answers 404 or none is recorded, the copy is made and says that the signature is not known
([Q-HELM-15280](../spec/formats/helm.md#q-helm-15280--the-provenance-file-of-a-held-chart-the-index-dropped-is-asked-for-at-its-recorded-address-and-a-copy-without-it-says-so)).
A target with `signatures.onlyVerified` does not serve it. A file the version is whole without, one below a Conan revision's `metadata/`,
refuses nothing: the copy's result says that one is missing (Q-CONAN-10500). A needed file that was fetched and could
not be stored refuses the version as well (Q-STOR-21870). The
refusal says why, in the request's answer and in the job's stored result, and names neither the upstream's address nor its headers or words,
which fewer may read than may copy (Q-STOR-21860). The role `api` asks no upstream for a caller: there the copy, and a move or a
restore whose name has to be asked for, becomes its job after the decisions and before anything is stored or charged ([Q-ARCH-33160](../spec/architecture.md#q-arch-33160--what-api-would-have-to-ask-an-upstream-for-becomes-its-job)).

Into a format with claims (`catalog.Facts.PinsAndClaims`: every format but generic and ClamAV), two more steps decide each version as its publish would, for the copy's caller:

- **Shadowing.** Before the transaction, R-REPO-048's check runs once per package name with the caller in the publisher's place; a name it
  refuses is reported per item with `shadows_remote_package` or `shadow_check_unavailable` (Q-STOR-761).
- **Ownership and claims.** In the transaction the target's writer is bound to the caller's index and subject: `Claim` decides the package
  ownership of R-AUTHZ-018 and `AutoClaim` claims a first version for the caller, except one a remote fetched that keeps its name and
  version (Q-REPO-5380) and stays marked as the upstream's (Q-REPO-8610), confirmed at the commit against the membership the check
  read (Q-STOR-762). Where the format's hook asked no `Claim` and a file arrived, the host asks it, so a file added to a version others
  own is refused as its upload is, in every format (Q-STOR-861). A move asks the ownership of the source's packages as a delete does
  (Q-AUTHZ-161).

A refused unit drops what its hooks registered for the commit (a claim, an audit record, a notification) with its savepoint (Q-STOR-763).
A file that belongs to a stored one (npm's and Helm's provenance, PyPI's core metadata, RubyGems' attestations, NuGet's symbols) is never
exchanged by a copy (Q-STOR-862).
Maven and PyPI refuse a file name the target holds or held with other bytes, `overwrite` included, as their deploy does
([formats/maven.md](../spec/formats/maven.md) Q-MVN-6, [formats/pypi.md](../spec/formats/pypi.md) R-PYPI-010): a copy cannot replace a
file a client may have cached. A Maven repository that takes releases alone, or snapshots alone, refuses a copied version of the other kind
as it refuses its deploy ([Q-MVN-850](../spec/formats/maven.md#q-mvn-850--a-copy-asks-the-targets-version-policy-as-a-deploy-does)).

**A file an upload would refuse stays in the remote.** A remote serves what its upstream sent, also an archive Quader's reader refuses or
one that names another package or version. Its own read marks such a file with `<format>.unread`, a reserved property no client can write,
and a copy or a promotion of a version with a marked file is refused with `upload_would_be_refused` before the format's hook runs
([Q-STOR-2210](../spec/storage.md#q-stor-2210--a-remote-marks-a-file-an-upload-would-refuse-and-no-copy-takes-it)).
So a local repository lists no version whose file its upload refuses. The remotes that mark: npm, PyPI, Maven (the POM), Debian, Alpine, RPM, pub,
RubyGems, Cargo and Composer (a zip its reader refuses, [Q-COMPOSER-7451](../spec/formats/composer.md#q-composer-7451--a-remote-marks-an-archive-quaders-reader-refuses-not-one-whose-composerjson-says-something-else)); Conan refuses an archive past its check's bounds by its own mark. Helm's remote keeps the same in the chart's row: a copy takes
only an archive that its fill read as an upload reads it ([Q-HELM-901](../spec/formats/helm.md#q-helm-901--a-remotes-fill-reads-the-archive-and-a-copy-takes-only-one-an-upload-would-take)). A Helm copy also
reads the provenance file it brings and refuses one that does not sign the archive beside it ([Q-HELM-900](../spec/formats/helm.md#q-helm-900--a-copy-holds-the-provenance-file-it-brings-to-the-archive)).
A later release may read a file this one refuses, so a marked file is read again, from the store alone
([Q-STOR-8750](../spec/storage.md#q-stor-8750--a-marked-file-is-read-again-once-per-release-and-after-its-limits-changed)):

| Question | Answer |
|---|---|
| When | once per release, and once after the reader's limits changed; the stamp `<format>.unreadBy` says who read it last |
| What decides | the reader and the hook of a fill, with the limits of an upload; the object is verified against its digest where it is read whole |
| What it may change | the file's facts and its mark, in one transaction that holds the file's lock and its SHA-256 |
| What it never does | ask the upstream, remove or replace a file, write a deploy event, charge a quota, count a download |

What the marks do not see is H-5049.

The target judges what it receives as well, for every format, as it judges a publish (Q-STOR-765): its vulnerability policy evaluates each copied
item and blocks it there whatever the source decided (Q-VULN-369), the malware scan gets the row of each blob linked anew and the target's
gate decides its downloads (Q-MAL-158), and a copied OCI manifest is scanned as the target's image. A unit's signature attachments follow
its items, and a checked signature that reaches the target's project for the first time is trusted only once the trust step has computed it
for that project (Q-STOR-764).

A Debian copy carries no index and no signature of the source: the target's `dists/` are its own generated items, rebuilt and signed with the
target's key, so a client that trusts only the target's key installs the copy and nothing the source's key signed reaches it
([debian.md](../spec/formats/debian.md) Q-DEB-158). A restored backup takes a moved file out of the source again, as for every
format ([Q-STOR-801](../spec/storage.md#q-stor-801--a-move-journals-its-sources-removal-on-its-own-artifactmoved)).

```mermaid
flowchart LR
  Q["request"] --> C["read on the source,<br/>deploy on the target"] --> I["per item: read, a move's delete, deploy,<br/>patterns, upload limit, overwrite, quota,<br/>what the source would answer a download"]
  I --> S["claims format: shadowing<br/>check per name"]
  S --> T["one transaction: the move's removal check,<br/>a savepoint per unit, the target's OnItemsCopied<br/>with the caller's ownership"]
```

Above `storage.delete.max_sync_items` items, or handed over by `api`, the jobs `items-copy` and `items-move` run it on the subject that asked, as the delete job
does, and ask the format host of the replica that runs them for the same checks ([Q-ARCH-26810](../spec/architecture.md#q-arch-26810--a-workers-jobs-ask-the-one-format-host-the-worker-has)):
each attempt finds both repositories by ID, plans and decides again on the subject's standing, and holds its credential in every
batch's transaction (`Standings.Hold`), so a withdrawal stops the next batch (Q-STOR-755). A request is answered with a running job only
when it is the same request by the same caller with the same credential, so nobody's operation is taken for another's
([Q-STOR-867](../spec/storage.md#q-stor-867--a-queued-file-operation-is-one-job-per-request-and-caller)). The job outlives the credential's expiry as the
delete job does (H-659).

## A delete keeps the content in the trash can

```mermaid
flowchart LR
  D["delete, overwrite, cleanup rule<br/>(local repository, trash on)"] --> T["rows trashed: no protocol, listing,<br/>/files/ or link serves them"]
  T -- "retentionDays (default 14)" --> P["purge in the collection run"] --> G["blob collected after the grace period"]
```

A person's delete, a format's protocol delete, a person's overwrite and a cleanup rule's removal in a local repository keep the rows as
trashed entries (storage.md R-STOR-022, Q-STOR-745). The same checks decide them as before, the same `artifact.deleted` records them
(with `trashed: true`), and the file's links are revoked in the same transaction (R-STOR-112). From then on nothing serves a trashed item:
every statement over `items` either excludes it or says why it reads it (the SQL rule R-STOR-022), and the cleanup's marks on it end. Its
blob stays referenced, so its bytes stay in the object store and in every backup until the purge. The trash is the deletion for the
restore journal: it is journaled when the item is trashed, for every format, so a backup restored from before the trash withholds
what was deleted, possibly because it was malicious, and the purge journals nothing more (storage.md Q-STOR-760).

## The trash can's restore and removal

```mermaid
flowchart LR
  L["listing: deploy or manage<br/>on each path"] --> R["restore: deploy and delete<br/>on every path, else 403"]
  R -- "refused in a hidden repository" --> H["left out, as an unknown id"]
  X -- "refused in a hidden repository" --> H
  R --> A["patterns, quota, shadowing check,<br/>package ownership;<br/>one savepoint per unit"]
  L --> X["removal: delete or manage<br/>on every path, else 403"]
  X -- "every package the caller's to change, else 403" --> P["purged; blob to the collection"]
  E["POST /trash-can/purge"] -- "admin role, a session after a recent sign-in" --> P
```

The trash can's routes decide on the path of every entry as if the item were live (storage.md R-STOR-023, Q-STOR-768,
[files/trash.go](../../internal/files/trash.go)). A listing shows a deletion where the caller holds `deploy` or `manage` on the path it
named and an entry where it holds them on its own path. A restore decides `deploy` and `delete` on every path of the units it takes, and a
removal `delete` or `manage`, before anything changes: one refused path answers `403` with the repository's name and without the path, so
a request never learns which entry it may not touch. A repository the caller cannot see is a missing one: by its name the `404`, and an
entry or a deletion in it, named by id, is left out as an unknown id is, with the same `404` when nothing is left
([Q-STOR-868](../spec/storage.md#q-stor-868--what-lies-in-a-repository-the-caller-cannot-see-is-not-in-the-trash-can-for-it)). A restore is admitted as an upload is: the repository's
patterns, its quota, and in a format with claims the shadowing check of a first version that is no
upstream's, with the caller as publisher (Q-STOR-769); an occupant replaced with `overwrite` goes to the trash itself. Both ask for the
owners of every package they change, in the act's transaction ([Q-STOR-207320](../spec/storage.md#q-stor-207320--a-restore-and-a-permanent-removal-ask-for-the-owners-of-their-packages)):
a restore leaves a refused package's files where they are and says so, a removal is refused whole at its start, and each of its transactions asks again. The job `trash-restore` decides every batch again on the subject's standing
and holds its credential, as the copy job does. Emptying the whole trash can is the system administrator's (`role: admin`) and records no
per-file event. The restore is journaled as the deletion was, so a backup's replay brings the same bytes back and never admits others
(storage.md Q-STOR-777, Q-STOR-792).

## What this does not cover

The gaps of the spec pages whose mechanism this page describes:

- [H-3](../spec/architecture.md#h-3--ui-and-package-content-share-one-origin): the UI and package content share one origin.
- [H-11](../spec/storage.md#h-11--object-store-principals-bypass-quaders-authorization-and-integrity-checks): object-store principals bypass Quader's authorization and integrity checks.
- [H-552](../spec/storage.md#h-552--a-deduplication-hit-across-projects-can-be-told-apart-by-its-timing): a deduplication hit across projects can be told apart by its timing and, exactly, by a cleanup preview's `bytesFreed`; the timing is accepted by the owner.
- [H-14](../spec/storage.md#h-14--one-principal-holds-its-share-of-every-replicas-spool-and-many-principals-together-the-whole): one caller's uploads and fetched files hold at most its share of a replica's spool (50 %, at least one upload of `storage.upload.max_size`), but that share on every replica at once, and several callers together the whole.
- [H-131](../spec/formats/generic.md#h-131--generic-content-is-served-as-stored-to-whoever-can-read-it): generic content is served as stored, to whoever can read it.
- [H-2820](../spec/storage.md#h-2820--a-checksum-file-read-through-a-bastion-reaches-the-main-installation-every-time): a checksum file read through a Bastion reaches the main installation every time.
- [H-4704](../spec/storage.md#h-4704--a-file-stored-again-after-its-deletion-stays-in-the-trash-can-after-a-restore): a file stored again after its deletion stays in the trash can after a restore.

### H-659 · A delete job outlives the expiry of the credential that queued it

Component: the job `items-delete` (R-STOR-018, Q-AUTHZ-261). Subject: a delete queued with a token that expires, or a session that
times out, before the job ends. Live for every such job. The job stops when the credential is withdrawn, not when it reaches its end
of life: a token past its expiry, and a session past its idle or absolute deadline, evicted by the session limit or replaced by a
re-authentication, keep the job running, on the principal's groups and status as they are at each batch. A credential that no longer
authenticates any request so still has one job acting for it. The bound is the credential's row (Q-STOR-194): a token's row is purged
`auth.tokens.retention_after_end` after its expiry (default 2160 h, at least 1 h), a session's 30 days after its end (R-AUTH-043), and
the next batch then stops the job with "no longer exists". A CI token's contributions of a project tier that end before the token
(`ExpiresAt`) stop counting while the job runs, but the contribution of the mapping that owns the token has no such end, so the owner's
grants act for the job until the row is purged. The rules of the endpoint the request arrived on are not asked again either: the
token types it accepts, its bound-tokens-only rule, its anonymous admission and a scope's endpoint binding are decided at the request
only, while the endpoint's exposure ceiling is applied to every batch (dormant: a change of an endpoint's authentication rules needs a
restart, which the job may outlive). What makes it real: a short-lived token (a CI token, a token about to expire) that queues a large
delete behind other jobs, so that the job begins after the expiry; the owner of a leaked token stops it by revoking the token, as for
every other use of it, and an administrator by disabling the principal, removing its grants or cancelling the job.

### H-155 · The first request for an unknown repository key costs a query that a known key does not

Component: the lookup of R-ARCH-011 step 2 before the decision (Q-ARCH-40). Subject: the response time of a request for a key that this
replica has never seen. Live with milestone M1. A key that the snapshot does not hold is looked up in PostgreSQL once per entry
lifetime (`cache.unknown_repo_keys`, 60 s) and then answered from the negative cache; a key it holds costs a map lookup. A caller who
measures the first answer for a fresh key can tell a key that exists but is hidden from it (a lookup that finds the row and polls the
change log) from a key that does not exist (a lookup that finds nothing) only for that first request, and only by the extra poll. What
makes it real: probing for the names of private repositories with timing measurements against a replica that has not seen them.
The answer bytes are the same (R-AUTHZ-016); the time is not. This is the decision of Q-AUTHZ-152: the specification promises the
bytes and records the time here; padding the first answer was weighed and not chosen.

A token request of the registry names up to 16 repositories ([token.go](../../internal/api/registry/token.go), `grant`), so it costs up to
16 such lookups where every other route costs one. Bounded in `enforce` by the address's request figures, taken before a name is looked up,
and on a further endpoint by its class as well. What makes that real: an anonymous client that sends token requests with random names from
many addresses.

### H-156 · A repository without a storage quota bounds a holder of deploy only by the size limits

Component: admission of a deploy (R-STOR-004, R-STOR-029). Subject: the storage a principal with `deploy` can consume. Narrowed: a repository's quota (`storage.quota`, set by the project's Owner) and its project's (set by an instance administrator)
refuse an upload with `507` before its body is read, in every format. What stays live: a quota is opt-in and none is set by default, so a
repository and a project without one are bounded by `storage.upload.max_size` (and the repository's `storage.maxUploadSize`), by
the spool budget of the replica and by nothing else; a body of unknown length (chunked, an upload session) is refused only once the quota
is reached, so the bodies in flight at that moment overshoot it; the staged bytes of open upload sessions count toward no quota until a
finalize commits them; and a remote's cache fills are never refused (the owner's choice, storage.md Q-STOR-575), so a client who may read
through a project's remote can grow the project above its quota by asking for many distinct upstream packages. What makes it real: a
service account with `deploy` on a repository without a quota whose token leaks; set a quota on the repositories that CI writes to and on
their projects. Where the connections state a capacity, the capacity guard refuses every client upload and every new cache fill from its
refusal level (storage.md R-STOR-029), which bounds the installation, not one caller.

### H-209 · A holder of `deploy` without `read` learns whether a file exists

Component: the deploy of `/files/` (R-STOR-007). Subject: the existence and the content of files the caller may not read. Live in
the MVP for every principal that holds `deploy` without `read` on a path (a write-only drop box). R-STOR-007 answers an identical
re-upload `200`, a new file `201`, different content on an existing file `403` without `overwrite`, and a path below an existing
file `409 path_conflict` naming the ancestor; so such a principal learns that a path holds a file, and, by uploading a guess,
whether the file holds exactly those bytes. Hiding it would make the deploy answer like a new file and lose the status semantics
that clients rely on. What makes it real: a drop box whose readers keep files the depositors must not confirm, such as a shared
inbox for reports. The mitigation is a path pattern of its own for every depositor. A depositor without `read` makes no link to a file there
([file-links.md](file-links.md)).

The registry's form is a manifest push (step 6, `checkReferences` of
[handlers_manifest.go](../../internal/formats/oci/handlers_manifest.go)) by a principal that may push to an image name and not pull it: the
refusal names the first reference the name does not hold, and a reference whose size differs names the size it is stored with, so guessed
digests tell which are stored and how large each is; a growing move of an attachment tag (R-OCI-055) answering `201` tells that the guessed
layers were what the tag held.

### H-3613 · A deploy by checksum answers unknown content faster than content only others may read

Component: the deploy by checksum (R-STOR-008). Subject: whether Quader stores given bytes anywhere. Live wherever
`storage.deploy_by_checksum.enabled` is on (the default), for every holder of `deploy`. Unknown content is refused after one statement;
content with referrers after the repository lookups, the read decisions and the gates of up to `max_candidates` files. The answer bytes are
the same; the time is not. It is H-552's signal by another path, without uploading the bytes: what makes it real is a caller who knows the
digest of a confidential file and times the refusal to learn that some repository of the installation holds it.

### H-5049 · A version copied out of an npm, Cargo or Composer remote keeps the facts its upstream stated

Component: the copy out of a remote (R-STOR-019). Subject: whoever reads the target. Live for these three formats:

- **npm**: the version keeps the entry of the upstream's document as its manifest. A publish compares that manifest with the tarball's
  `package.json` (`npm.publish.manifest_consistency`); a copy compares the name and the version alone.
- **Cargo**: the version keeps the line of the upstream's index. The remote reads the `.crate` for the name, the version, the description
  and the README; it does not compare the line's dependencies and features with those of `Cargo.toml`, which a publish does.
- **Composer**: the version keeps the upstream's entry. The remote reads the archive for its README and does not compare the entry with the
  `composer.json` inside, nor that file with the name and version of the address, which an upload does.

The file itself is the one the upstream announced, by its digest where it named one. What makes it real: an upstream, or whoever may publish
to it, whose stated dependencies differ from those in the archive; the target then lists the stated ones.

### H-3508 · A deleted file stays stored until the trash can's retention passed

Component: the trash can (storage.md R-STOR-022). Subject: a file deleted because it must not be kept, such as a pushed
credential or a file pulled for legal reasons. Live in every local repository while the trash can is on (the default, 14 days):
the delete hides the file from every read at once, but its row, its blob and its copies in the object store and in the backups stay until
a collection run purges it after `retentionDays`, and `storage.gc.grace_period` after that the blob. A holder of `delete` or `manage` on
the path removes the entry at once (`DELETE /api/v1/trash-can/items`, R-STOR-023), which queues its blob for the collection; that is a
second act after the delete, and the blob and its copies in the backups stay until the collection and the backups' own retention. What
makes it real: a secret that must stop existing in storage, not only stop being served, deleted by someone who does not know the trash can
keeps it; what it does not open is a read of the file, which no route serves.
