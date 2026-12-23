# Avatars of users, projects and repositories

R-API-055 ([api-and-ui.md](../spec/api-and-ui.md#r-api-055--avatars-of-users-projects-and-repositories)), its decisions
[Q-API-616](../spec/api-and-ui.md#q-api-616--one-mechanism-holds-the-pictures-of-users-projects-and-repositories) to
[Q-API-627](../spec/operations-and-observability.md#q-api-627--a-picture-has-events-of-its-own-for-each-kind-of-owner), and Q-API-207 to
Q-API-214, Q-AUTH-195 to Q-AUTH-197, Q-STOR-166, Q-STOR-167. A user, a project and a repository can each have one picture. Its upload is the
one piece of untrusted binary input that the management API decodes itself, so this page says what the server does with it, what it
refuses, what it stores and what it serves.

It describes [internal/avatar](../../internal/avatar/) ([process.go](../../internal/avatar/process.go),
[cut.go](../../internal/avatar/cut.go), [orient.go](../../internal/avatar/orient.go), [store.go](../../internal/avatar/store.go)),
[internal/api/v1/avatar_api.go](../../internal/api/v1/avatar_api.go) and the table `avatars`.

```mermaid
flowchart LR
  U[Upload, at most 1 MiB] --> C[Checks from the bytes and the header]
  C --> S[Slot and memory charge]
  S --> D[Decode, 5 s at most]
  D --> T[Turn upright]
  T --> P1[Source: the whole picture, a new PNG]
  T --> P2[Icon: the square of the cut, a new PNG]
  P1 -.->|a changed cut| S
```

## What comes in, and in which order it is judged

The checks run in this order, each before the cost of the next ([Process](../../internal/avatar/process.go)); the first that fails
answers. They are the same for the three kinds of owner. Who may write is decided before the body is read.

1. **The declared type** (`Content-Type`) must be `image/png`, `image/jpeg` or `image/webp`, else `415`. It is checked before a byte
   of the body is read.
2. **The length**, while it is read: the body is read through a reader that stops at 1 MiB + 1 byte, so a longer body is `413` and
   is never held, whatever `Content-Length` claims.
3. **The content decides the type.** The first 512 bytes are sniffed (`http.DetectContentType`). They must be a PNG, a JPEG or a
   WebP, else `415`, and the same one as declared, else `415`. An SVG, an HTML page, a GIF, a script with a GIF header and a file
   with a fake `Content-Type` are all refused here. SVG is never decoded, at any stage.
4. **Animation** is refused with 422 and the reason `animated_image`: a PNG with an `acTL` chunk before its image data, a WebP with the
   animation flag of its extended header. The decoders would otherwise read the default image or fail in ways that differ per format.
5. **The size comes from the header, before any pixel is allocated** (`DecodeConfig` of the format): at least 32 x 32 and at most
   1,048,576 pixels in all, the product taken in 64 bits, else 422 with the reason `image_dimensions`. A PNG that declares 100,000 x
   100,000 pixels in a few dozen bytes, a JPEG frame header of 65,535 x 65,535 and a WebP canvas of 16,000 x 16,000 are refused here.
6. **The work and the memory, from the header.** A JPEG is walked marker by marker (`walkJPEG`), stepping over the entropy-coded data
   and, as the decoder does, over stray bytes between segments
   ([Q-UI-2613](../spec/api-and-ui.md#q-ui-2613--the-check-of-a-jpeg-avatar-steps-over-stray-bytes-between-segments-as-the-decoder-does)).

   | Bound | Refusal | Why |
   |---|---|---|
   | One frame header; the first one's frame counts | 422 `image_damaged` | The decoder allocates by the first and refuses the second only when it reaches it, so a later header must not lower the estimate ([Q-API-626](../spec/api-and-ui.md#q-api-626--a-jpeg-with-a-second-frame-header-is-refused-before-a-slot-is-taken)) |
   | 64 scans | 422 `image_complex` | The decoder walks every block once per scan: thousands of tiny scans would cost minutes of CPU |
   | 786,432 block visits: the blocks of every component of every scan, twice for an AC refinement scan | 422 `image_complex` | A scan can be a few bytes and cost as much as a large one ([Q-UI-174](../spec/api-and-ui.md#q-ui-174--the-scans-of-a-jpeg-are-bounded-by-block-visits-and-the-decoders-input-is-read-in-short-pieces)) |
   | 40 MiB of memory by `decodeCost`: the decoded picture and a progressive JPEG's coefficients over the frame as the decoder pads it, the turned copy, the scaler, both PNGs | 422 `image_dimensions` | A strip of 33 x 31,775 pixels takes twice what its pixels say ([Q-API-618](../spec/api-and-ui.md#q-api-618--the-bounds-of-a-decode-are-smaller-and-count-what-a-jpegs-decoder-pads)) |

7. **A decoding slot and the memory charge.** A replica decodes two images at a time; a request waits up to 2 s for a slot. Then
   the estimate of step 6 is charged to the replica's memory guard before a pixel is allocated, and given back when both PNGs are
   written; a charge that finds no room waits up to 2 s more
   ([Q-ARCH-1080](../spec/architecture.md#q-arch-1080--the-work-memory-of-a-request-is-charged-to-the-guard-before-the-work-starts)).
   Either wait that ends without room answers `503 server_busy` with `Retry-After: 1`. The slots bound the CPU, the charge the memory:
   the guard sees the 80 MiB two decodes may hold before they start.
8. **The decode, with a deadline.** `image/png` and `image/jpeg` of the standard library, and the decoder of
   `golang.org/x/image/webp` (the encoder is not imported). They read through a reader that fails once the decode's context is done:
   5 s after it started, or when the client leaves. It returns at most 16 bytes a read, because the decoders fill 4 KiB buffers and a
   file of few bytes and many scans would otherwise run all its scans after its last read. Past the deadline the answer is 422
   `image_complex`; a client that left gets none. A decoder that panics is recovered and counts as an image that does not decode. A
   truncated or damaged image is 422 `image_damaged`.

**A changed cut** (`PATCH`) takes no picture from the caller. It decodes the stored source, a PNG the server made, through the same steps
6 to 8, slot and charge included.

## What is stored: the pixels and nothing else

After the decode the server does not keep a byte of the upload. It turns the pixels upright and encodes two PNGs with the standard
encoder: the **source**, the whole picture at its size, and the **icon**, the square of the cut scaled to 256 x 256 (Catmull-Rom of
`golang.org/x/image/draw`).

- **No metadata survives in either.** EXIF (the GPS position, the camera, the time), XMP, ICC profiles, comments and text chunks are not
  copied: the encoder writes `IHDR`, `IDAT` and `IEND` only (`TestR_API_055_ResultCarriesNoMetadataAndNoAppendedData`).
- **No appended data survives.** A PNG with an HTML page after `IEND`, or a file that is a valid image and a script at once, comes
  out as a clean PNG.
- **The orientation of a photo is applied, not copied.** Its reader is a bounds-checked parser of the first Exif segment; anything it
  cannot read is orientation 1. It is fuzzed (`FuzzR_API_055_ExifOrientation`).
- **The result is deterministic**, so the same picture with the same cut gives the same digests, and a second upload changes and records
  nothing.
- **The numbers of a cut are checked** (zoom 1 to 8, the point 0 to 1, no `NaN`), and the square is moved into the picture, so no
  number reaches a pixel outside it. The database holds the same ranges.

Both PNGs are blobs of the blob store ([blob-store](../developer/blob-store.md)): hashed while they are spooled, committed by the protocol of
R-STOR-005, deduplicated by SHA-256. `avatars` holds a row for each part with its one owner. Its blob reference triggers keep a blob from
the collector while a row names it and queue it when the row is replaced, removed or deleted with its owner.

## What a request can read

| What | Route | Who |
|---|---|---|
| A user's icon | `GET /api/v1/avatars/{digest}` | Every authenticated caller, any kind of token; no anonymous one, also where a `public` level opens repositories (Q-AUTH-195) |
| A project's icon | `GET /api/v1/projects/{projectKey}/avatar/{digest}` | Whoever may read the project, an anonymous caller of a public one included |
| A repository's icon | `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/avatar/{digest}` | Whoever may read the repository's record |
| The record and the source | `…/avatar`, `…/avatar/source` | Whoever may change the picture |

- **A picture tells nobody that its owner exists.** The two routes below a project ask in this order: is an anonymous caller admitted at
  all (401 before any lookup), may the caller read the owner, is the digest its present icon. The first two are the same function as
  the owner's own read (`projectInSight`, `repositoryInSight`), so a hidden project answers like a missing one, also for the right digest
  (`TestR_API_055_APictureTellsNobodyThatItsOwnerExists`,
  [Q-API-620](../spec/api-and-ui.md#q-api-620--the-picture-of-a-project-or-a-repository-is-read-under-its-owners-own-rule)).
- **A digest opens one thing.** The users' route answers only for the present icon of a user. A project's or a repository's icon, a
  source, a replaced picture and every other blob of the store are `404` there, whoever knows the digest.
- The bytes are read through the blob store with `OpenOptions.Verify` and compared with the digest and the row's size once more; an
  object that was changed in the bucket is never sent. The request answers `503` and the blob is marked corrupt, as for any download.
- **The response cannot be anything but a picture.** `Content-Type: image/png`, `X-Content-Type-Options: nosniff`,
  `Content-Security-Policy: default-src 'none'; sandbox`, `Content-Disposition: inline; filename="avatar.png"`,
  `Cross-Origin-Resource-Policy: same-origin`. The page that shows it admits it by `img-src 'self'` (R-UI-001).
- An icon is `Cache-Control: private, max-age=31536000, immutable` with the digest as the strong ETag: the URL names the content, and a
  replaced picture has a new one. The source is `no-store`.

## Who can change what

| Picture of | Set, change the cut, remove | Not |
|---|---|---|
| a user | the user, or the local administrator, by a session or by a token that inherits the owner's rights; the holder of `identities:write` removes it (moderation) | an administrator cannot put a picture into another person's profile; a service account and a CI token have no user record and answer `403`, and so does a token narrower than its owner's rights: the five operations declare `x-quader-owner-rights` (Q-API-213, Q-API-214, [authorize.go](../../internal/api/v1/authorize.go)) |
| a project | its Owner, the holder of `projects:write` | a Maintainer: `403`; a caller who does not see it: `404` |
| a repository | its project's Owner, the holder of `repositories:write-config` | the same; a CI provisioning token |
| `upstream` and its repositories | nobody: 409 `managed_by_product` | the database refuses the row too (`AI010`) |

A write by a session needs the CSRF header like every unsafe request under `/api/v1/` ([login-and-sessions](login-and-sessions.md));
a write by a token does not (R-API-006). A `PATCH` needs `If-Match` and checks it again under a lock of both rows. Every change is an event
in its transaction, with the icon's digest and no image bytes ([audit](audit.md)): `user.avatar.*`, `authz.project.avatar_*`,
`repository.avatar_*`. A refused upload records nothing.

## What it costs a replica

- **An upload** holds the body (1 MiB at most) and what step 6 estimates (40 MiB at most); at most two decode at once on a replica. The
  slowest picture the checks accept costs about 0.24 s of CPU for the whole of `Process`, both PNGs included
  ([the figures](../developer/test-cost.md#174-what-the-pictures-of-projects-and-repositories-add-icon-1-2026-12-23)). A decode is cut off
  after 5 s, so it needs 0.05 CPU on average to finish; two at once, which an attacker can arrange, need 0.1 CPU of the pod.
- **Both PNGs are encoded at the default level.** The best level costs up to 2.1 s for a 256 x 256 noise of twelve colours, which a crafted
  upload can ask for, against 7 ms.
- **The rate limits** (R-API-016) count an upload and a changed cut as any write. The reads of icons have a class of their own, `image`, for
  the principal or the client address, so a list of pictures uses up no other budget.
- **A read of an icon** is one database lookup after the access to its owner and, for the first request of each browser, one verified
  object-store read. A conditional request that matches is answered `304` from the lookup alone, with the cache policy of the image (not
  `no-store`, which would replace the immutable policy of the entry the browser holds, RFC 9111 section 4.3.4). A source, at most 5 MiB, is
  charged to the memory guard while it is sent.

## What the browser does with it

The UI ([R-UI-051](../spec/api-and-ui.md#r-ui-051--avatar-and-icon-where-a-picture-is-set),
[R-UI-301](../spec/api-and-ui.md#r-ui-301--the-crop-dialog)) prepares a chosen file before it sends it
([picture-file.ts](../../web/src/app/shared/picture/picture-file.ts)). None of the server's checks depends on it, and a client that is not
the UI skips it.

- **What it refuses:** an empty file, a declared type other than the three, a file over 20 MiB, a file it cannot decode, a side under
  32 pixels. A courtesy that saves a request.
- **What leaves the browser** is a new image of at most 1,048,576 pixels and 1 MiB, encoded from the upright pixels of a canvas: the file's
  EXIF block with its place and camera is not sent at all. The dialog says that the whole picture is kept (H-4898).
- **What it shows:** the chosen file and the stored source are drawn on a canvas, and an icon is only the `src` of an `<img>` with an empty
  alternative text, from a same-origin URL that the page's CSP admits (`img-src 'self' data:`). Nothing of the bytes goes into the document.
- **The robot** of a user without a picture is drawn in the browser from the bundled style and shown as a data URI, with no request to
  another host (Q-UI-167).

## What this does not cover

### H-559 · The picture itself is not inspected

Component: the `PUT` of a picture, [Process](../../internal/avatar/process.go). Subject: every user, and every Owner of a project.
Live today.

The server makes sure that what it stores is a harmless PNG; it does not look at what the picture shows. A user can upload an
offensive or misleading picture (for instance one that imitates another user's), and every authenticated caller who sees that
user's record sees it. An Owner can give a project or a repository the logo of something it is not, and where it is public everyone sees
it. There is no automatic check and no approval step; the remedy is the removal by an administrator, which is reactive. A user also cannot
hide their own avatar from other callers (Q-AUTH-195). What would make it matter is an installation with many users who do not
know each other, or a public deployment with open sign-up through the identity provider.

### H-560 · The image is decoded inside the API process

Component: [Process](../../internal/avatar/process.go) in the `api` and `all` roles. Subject: the replica that decodes. Live
today, bounded.

The decoders are the standard library's `image/png` and `image/jpeg` and `golang.org/x/image/webp`, written in a memory-safe
language, and a panic is recovered. They still run in the process that serves the management API, with its credentials and its
memory. The bounds (1 MiB, 1 Mpixel, 64 scans, 40 MiB, two at a time, 5 s a decode) limit what a hostile file can cost, but not what a
defect in a decoder could do that the Go runtime does not prevent. A request holds one of the two slots for at most the 5 s of
the decode and the work after it (H-640), and a burst of uploads from many accounts is bounded only by the per-caller rate limits
(R-API-016, H-43) and the slot wait of 2 s. Moving the decode to a separate, resource limited process was considered and not done
(Q-API-208, option (e)). What would make it matter is a published defect in one of the decoders; the dependency is pinned in `go.mod` and
covered by `govulncheck`.

### H-4898 · The part of a picture that was cut away stays on the server

Component: the row `source` of `avatars` and its blob ([store.go](../../internal/avatar/store.go)). Subject: what a picture shows outside its
cut. Live today for every picture.

The whole picture is kept so that the cut can be changed later (Q-API-617). A person who cuts someone or something out of a photo may
believe that it is gone. Through Quader only those who may change the picture read the source: for a user's avatar the user alone, for a
project's or a repository's every Owner of the project and the administrators. Whoever reads the bucket or a backup reads it too, as every
stored object (H-11). The metadata of the photo is not in it. What would make it matter is a photo with something confidential beside the
face or the logo; the remedy is to upload a picture that is already cut, or to remove the picture.

### H-4904 · A browser that alters what a canvas gives back sends an altered picture

Component: `choosePicture` of [picture-file.ts](../../web/src/app/shared/picture/picture-file.ts). Subject: the picture of whoever uploads
with such a browser. Live today for browsers with a protection against fingerprinting by canvas.

The browser sends what it reads back from a canvas. Such a protection adds noise to that reading, or returns an empty or striped picture,
and Quader cannot tell: the server gets a valid image and stores it. The dialog's previews are drawn and not read back, so they look right,
and the person sees the damage only on the page after saving. Nothing is disclosed and nobody else is affected. What would make it matter is
an organisation that rolls such a browser out; the remedy is an exception for Quader's address in the browser, or an upload through the API.

### H-562 · A user who alternates avatars makes an administrator's conditional edit fail

Component: the triggers `avatars_user_revision_*` on `principal.revision` (Q-API-210).
Subject: `PATCH /api/v1/users/{username}` by an administrator, with `If-Match`. Live today.

Every change of a user's icon, a changed cut included, bumps the revision that is the ETag of the user record, so an administrator who
loaded the record and then sends a `PATCH` with that tag gets `412`. A user who uploads two different pictures in turn, as often as the
rate limits allow, can keep such edits failing; the administrator's remedy is `If-Match: *`, which is a deliberate blind write, or a read
and a retry. Nothing is lost and nothing is changed by the failed edit. It would matter for an administrator who edits profile data of
users who are hostile to it, or in a script that cannot retry. The avatar is part of the record's representation, so keeping its change
out of the revision would leave the ETag of `GET` stale (Q-API-210, option (b) needs a second tagging scheme). Projects and repositories
are not affected: their versions do not follow the picture (Q-API-623).

### H-561 · A removed or replaced picture outlives its removal in the bucket and in browsers

Component: the blob store's collector ([blob-store](../developer/blob-store.md)) and the browser cache. Subject: the removed images, the
icon and the source. Live today.

When a picture is replaced, removed or its owner deleted, the routes stop serving the old digests at once, but the objects stay in
the bucket until the collector has checked their references after `storage.gc.delete_settle` (R-STOR-024); someone with read access
to the bucket can read them until then (the bucket is outside Quader's authorization, H-11). A browser that loaded the icon keeps
it until its cache entry ends, up to a year (`immutable`, Q-API-209), and shows it for the same URL without asking, also to someone who may
no longer read the project. Two owners with the same picture share one object, which stays until both have dropped it. What would make it
matter is a picture that must be gone everywhere at once; nothing in Quader can recall a copy a browser holds.

### H-640 · Only the decode has a deadline, and it is looked at only when the decoder reads

Component: [Process](../../internal/avatar/process.go), `decode` and what follows it. Subject: the replica's CPU and the decoding
slot. Live today, bounded by measurement.

The 5 s deadline is the context of the decoder's reader, looked at on each read of at most 16 bytes. Two stretches of work run without a
read. The first is the reconstruction a JPEG decoder does after its last read (the inverse transform of every block). The second follows
every decode: the picture is turned, the whole of it is encoded as the source, and the cut is scaled and encoded as the icon. The request
checks its own context before it, and the slot is kept until it ends. All of it is bounded by the area, the visit allowance and the fixed
size of the icon, and is part of the measured 0.24 s of CPU of the slowest accepted picture, against a budget of 1 s; nothing enforces it at
run time. The nightly test (`TestR_API_055_TheSlowestAcceptedImagesDecodeInsideTheDeadline` with `QUADER_PERF_GATE=1`) fails when the
slowest input costs more than one second of CPU in the least of seven runs. What would make it matter is a change to the scaler, the
decoders, the encoder or the bounds that the nightly run has not yet judged, or a pod whose CPU limit is far below the 0.1 CPU the two
slots need.

### H-641 · The deadline is wall time, so a pod that is starved of CPU refuses large images

Component: `DecodeTimeout` in [Process](../../internal/avatar/process.go), the CPU limit of the `api` pods
(`api.resources.limits.cpu`, empty by default) and the node's CPU. Subject: whoever uploads a large image. Live today for a
pod with a low CPU limit or a saturated node; dormant with the chart's defaults on a node with spare CPU.

The deadline bounds what an upload costs the replica, which is why it is wall time: a hostile upload must not hold a CPU and a
slot for longer. The same bound refuses a legitimate image when the process gets too little CPU. The slowest accepted picture costs 0.24 s
of CPU in all, so a decode needs 0.05 CPU on average to finish inside 5 s, and the pod 0.1 CPU while two decode at once. Below that the user
sees 422 with the reason `image_complex` and no hint at the cause; a changed cut answers `503 server_busy`. A retry on a calmer node
succeeds. In the measurement of Q-UI-173, hours with a host load of 33 to 128 on 20 cores made decodes more than 25 times slower in the
worst sample. The measured margin is one machine's (darwin/arm64, Go 1.27.5), and the lossy WebP is not measured because the repository has
no encoder to build one. What would make it matter is an operator who sets `api.resources.limits.cpu` below about 100m, or CPU-starved
nodes, together with uploads of large images; the remedy for the first is the limit, not a longer deadline, because the deadline is the
bound on a hostile upload.

The nightly test judges the least CPU time of seven runs and not the wall time, for the same reason this gap exists: the wall time
of a decode measures how busy the runner is (Q-ARCH-220), so a loaded runner would fail the gate for a regression that is not in the code.
