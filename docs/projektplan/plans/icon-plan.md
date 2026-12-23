# ICON · Pictures for users, projects and repositories, with a crop tool

> **State (2026-12-23):** ICON-1 (the server) is built and has not landed: it is pushed together with ICON-2 (the crop dialog
> and the user's avatar), on the owner's word on ICON-2's preview, and never alone. ICON-2 is in work. SRL-AVATAR-1 and
> SRL-PROJECTREAD-1 of the [security fixes](security-fixes-plan.md), which ICON-1 builds on, are on `main`. ICON-3 (projects and
> repositories in the UI) waits for one answer of the owner ([below](#for-the-owner)); the plan is written for the
> recommendation. Five things were [told to him](#to-tell-him-not-to-ask) on 2026-12-23. Where ICON-1 differs from this plan
> stands under [Added after the plan](#where-icon-1-differs-from-the-plan) and holds. Identifiers: ICON-1 used `Q-API-616` to
> `Q-API-627` and `H-4898`, and `H-4899` to `H-4903` are free again; reserved are for ICON-2 `R-UI-301`, `Q-UI-2614` to
> `Q-UI-2619`, `H-4904` to `H-4906`, for ICON-3 `Q-UI-2620` to `Q-UI-2623`, `H-4907`, `H-4908`. A package that lands is deleted
> here in the same commit.

Written by the development agent on 2026-12-23 against `main` at `ed07a25684`, checked by a second reader the same day and
corrected. Marks: **[V]** read in this repository's code or spec; **[V-run]** measured the same day with a small program outside
the repository (go1.27.5, darwin/arm64, CPU time); **[I]** inferred or estimated. No build, test or render of Quader was run.

## Why

The owner, 2026-12-23, with two screenshots (the list **Projects** with its letter tiles, and the icon dialog of his own tool for
his clusters):

> "Mir fällt gerade auf, das wir aktuell nur für User einen Foto-Upload haben. Das soll in Zukunft aber auch für Projekte und
> Repositories möglich sein. Was auch ganz fehlt ist das Zoom/Schiebetool welches wir auch für Cogpit schom gebaut haben
> (screenshot 2). Das Tool kann dann verwendet werden um genau den Ausschitt aus einem Bild in das Icon zu übernehmen. Diese
> Freiheit das noch nach dem Upload im Browser zu tun finde ich super hilfreich. Bitte für User-Avatar, Projekte und Repositories
> implementieren."

His earlier decision, 2026-11-07 (R-UI-051); [decision 1](#1-one-mechanism-for-the-three-kinds) says what of it stays:

> "Upload jetzt mitbauen: nur PNG/JPEG/WebP, serverseitig neu kodiert, max. 1 MiB, als Blob gespeichert, vom api-Pod ausgeliefert;
> Spec, Security-Seite und Tests dazu."

## What exists

| Part | Today | Where |
|---|---|---|
| The upload | `PUT /api/v1/users/me/avatar` takes one image of at most 1 MiB and 4,194,304 pixels, cuts the centre square and stores a PNG of 256 by 256 pixels; nothing else is kept [V] | `internal/avatar/process.go`, `store.go`, `internal/api/v1/avatar_api.go` |
| The row | `user_avatars`, one row a user, with the three blob reference triggers and the revision bump of the user [V] | migration `00047_user_avatars.sql` |
| The read | `GET /api/v1/avatars/{digest}`, any signed-in caller, one year `private, immutable`; it looks the digest up alone, which is safe only while the table holds nothing but users' icons [V] | `GetAvatar`, `AvatarByDigest` in `queries/avatars.sql` |
| The card | **Settings › Profile › Public avatar**; choosing a file sends it at once [V] | `web/src/app/features/profile/profile-avatar.*`, `avatar-file.ts`, `avatar-messages.ts` |
| A project's mark | A letter on a stone, an arrow for `upstream`; 20 and 32 px [V] | `web/src/app/shared/ui/project-mark.ts` |
| A repository's mark | The format's icon, 32 px, before the key [V] | `web/src/app/shared/format-icon.ts` (`FormatMark`) |
| Zoom, drag, canvas | Nothing: no slider, no canvas, no pointer capture in `web/src` [V] | |

The reference tool [V, read in its source]: a square frame over the dimmed picture, drag to move, wheel or slider to zoom from 1 to
8, **Fit**, previews at the real sizes, **Choose Image…**, **Cancel**, **Save**. It keeps the source and three numbers (zoom, x, y),
so the dialog opens again where it was left.

## What is built

1. A user, a project and a repository can each have one picture. Without one, everything looks as today.
2. One dialog for all three: choose a picture, drag it, zoom it, see it at its real sizes, save.
3. The cut can be changed later without a new upload. Quader keeps the whole picture, reduced and encoded anew, beside the icon.
4. The picture stands wherever the letter, the robot or the format's icon leads a name today.

**One word in the code, two in the UI.** Code, API, table and events say `avatar`: the routes and `avatarUrl` exist, and `iconUrl`
would collide with a package's icon. The UI says **Avatar** for a user and **Icon** for a project or a repository, the owner's own
word ("in das Icon zu übernehmen").

## The decisions

Each becomes a decision block of the spec, status "Decided by the development agent"; its identifier is from the brief.

### 1. One mechanism for the three kinds

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `internal/avatar` serves three kinds; one table `avatars` with one nullable key per kind and a `part` (chosen) | One processor, one set of decode slots, one set of triggers | One place for every bound; a fourth kind is a column | `user_avatars` goes; its queries move and each must say which kind and part it means |
| (b) A table per kind | Three copies of the triggers and queries | Plain foreign keys | Q-STOR-167 says it: "then the pattern is a helper, not a third copy" |
| (c) Columns on `project` and `repositories` | No join | — | The blob triggers know only the column `blob_sha256`, so a second blob needs a second row; every write of a project would touch it |

**Choice:** (a). **Reason:** the untrusted decode is the costly and dangerous part, and it must have one bound per replica, not
three. `user_avatars` is dropped without carrying its rows (pre-alpha).

What becomes of the owner's decision of 2026-11-07:

| His words | Now |
|---|---|
| "nur PNG/JPEG/WebP" | Stays, for all three. SVG stays out |
| "serverseitig neu kodiert" | Stays, for the icon and for the kept picture |
| "max. 1 MiB" | Stays for what is sent to the server. It no longer bounds the file a person picks: that may be 20 MiB, because the browser reduces it first |
| "als Blob gespeichert" | Stays; there are two blobs a picture now |
| "vom api-Pod ausgeliefert" | Stays |

### 2. Where the cut is computed, and what is kept

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The browser sends only the finished square | The server stays as it is | Least work, least storage | The cut cannot be changed later: a new upload each time |
| (b) The browser sends the file and the numbers, the server cuts, the file is dropped | One place cuts | — | A phone's photo is refused at 1 MiB; no change later either |
| (c) The browser reduces the picture and sends it with the numbers; the server encodes it anew, keeps it as the **source** and cuts the icon from it (chosen) | A later change sends three numbers | Large photos work; the dialog opens where it was left; one formula cuts; metadata leaves the file before it leaves the computer | A second blob per picture, about 1 to 2 MiB for a photo and at most about 4.1 MiB [V-run]; the part cut away stays on the server |

**Choice:** (c). **Reason:** the owner's sentence is "Diese Freiheit das noch **nach dem Upload** im Browser zu tun", and the tool he
points at keeps its source. The bounds of the server get smaller, not larger: 1,048,576 pixels instead of 4,194,304.

- **In the browser:** the file is decoded, turned as its EXIF says, and reduced to at most 1,048,576 pixels in all. The bound is the
  area, not the longer side, so a panorama keeps its detail. What stands on the canvas is what is sent. A PNG or WebP is sent as PNG
  when that is at most 1 MiB; otherwise an opaque picture is sent as JPEG at quality 0.9, then 0.8, then 0.7; what still does not
  fit, and every transparent picture, is reduced by a factor of 0.7 in area until it fits.
- **On the server:** decode, turn, write the source (PNG), cut and scale the icon (PNG, 256 by 256). Today the turn comes after the
  scaling, which is right only for the centre square; now it comes first, because the numbers mean the turned picture.
- **The source is always a PNG.** A JPEG source would be about a fifth of the size [I], but then an icon cut later would differ from
  one cut at the upload, and the server would need a second encoder and a second media type. A few MiB per picture do not matter
  beside one image layer.
- **The source is encoded with `png.DefaultCompression`, the icon with `png.BestCompression`.** The best level is cheap for 256 by
  256 pixels and a weapon for a megapixel: a picture of black and white noise, 132 KB as an upload, costs 1.6 s of CPU at the best
  level and 0.05 s at the default one [V-run]. The encode runs after the decode's deadline and holds the slot. The default level
  makes a photo's source 4 % larger (1.75 instead of 1.68 MiB) [V-run].

**The formula**, the same in Go (`internal/avatar/cut.go`) and TypeScript (`web/src/app/shared/picture/crop.ts`), with
`round(v) = floor(v + 0.5)`:

```text
m    = min(w, h)
zoom in [1, min(8, m / 32)]              so a cut never covers fewer than 32 source pixels
side = clamp(round(m / zoom), 32, m)
left = clamp(round(x * w - side / 2), 0, w - side)
top  = clamp(round(y * h - side / 2), 0, h - side)
x, y = the point of the picture under the centre of the square, as fractions; the default is zoom 1, x 0.5, y 0.5

stored and answered: the clamped zoom, x = (left + side / 2) / w, y = (top + side / 2) / h
```

So the record always says what the icon really shows, and cutting with the stored numbers gives the same square again. One JSON file
of cases, `internal/avatar/testdata/cut-cases.json`, is read by the Go test and the web test, so the two cannot drift.

### 3. The bounds of the decode

| Bound | Today | Then | Why |
|---|---|---|---|
| Body | 1 MiB | the same | the owner's decision |
| Pixels | 4,194,304 | 1,048,576 | the browser reduces; a cut at zoom 4 of a square picture still has 256 pixels |
| Memory of one decode | 48 MiB | 40 MiB | the largest estimate is 36.1 MiB for a square (a progressive four-component JPEG 20, the turned copy 4, the scaler 8, the buffer of the source PNG 4.1) and 37.4 MiB for a strip of 33 by 31,775 pixels |
| Both slots | 96 MiB | 80 MiB | |
| Block visits | 3,145,728 | 786,432 | 48 scans of a full component, as today |
| Scans, deadline, slots, wait | 64, 5 s, 2, 2 s | the same | |

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The smaller bounds (chosen) | The table above | Less memory although more is done; every picture within the pixel bound passes the memory bound, so that special refusal ends | A script that sends a larger picture is refused and must reduce it |
| (b) Keep 4 megapixels and reduce on the server | Scripts may send more | — | A second scaling pass over untrusted pixels, and more memory, for a caller nobody has asked for |

**Choice:** (a). One megapixel was refused twice: Q-UI-173, option (b), "Refuses ordinary 1,500 px photos for a 256 px result", and
Q-API-211, option (d), "Refuses ordinary 1600 x 1200 photos to protect against a rare class". Both reasons end with the browser that
reduces the photo first; both blocks say so.

- **The estimate counts the padding of a JPEG.** The decoder allocates whole units of 8, 16 or 32 pixels. A progressive JPEG of 33 by
  31,775 pixels with three components takes 29.1 MiB where today's `decodeCost` says 15.0 [V-run]. `decodeCost` and the block visits
  take the frame's sides rounded up to 8 pixels for one component, 32 for three and 16 for four.
- The buffer of the source PNG is allocated once, at its largest size (4 bytes a pixel, one a row, 64 KiB), so it does not double
  while it grows, and it is part of the estimate.
- The memory check stays as a guard; a test pins the largest estimate below it.
- The slowest accepted inputs are measured again (Q-UI-173, Q-UI-174): decode, turn, source, scale and icon together, each below the
  present budget of 1 s of CPU. The noise picture above is a new input, cut at zoom 4, where the icon is noise too: 0.16 s
  [V-run].

### 4. The API

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The same five calls below each owner's path; the cut as `zoom`, `x`, `y` of the `PUT` and as a merge patch (chosen) | `…/avatar`, `…/avatar/source` | The body stays the image itself, as today; the bounded reader stays | Fifteen new operations |
| (b) JSON with the image in base64 | One call | — | A third more bytes, held whole before they are checked |
| (c) The cut as a member of the user, project and repository records | No new record | — | Three write paths for one thing; the cut is no property a reader needs |

**Choice:** (a). A successful write answers the record `Avatar`, no longer the user. The tag of the record is made of the source's
digest and the stored cut. A `PATCH` checks it twice: before it takes a slot, and again in its transaction, where it locks both rows
and builds the tag from them. Two changes of the cut with the same tag therefore cannot overwrite each other unseen (R-API-012).

### 5. Who reads a picture, and hidden existence

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A project's or repository's image has its owner in the path and is decided by the code that decides the owner's own read (chosen) | `GET /api/v1/projects/{projectKey}/avatar/{digest}` | Who may not see the project gets the answer of a missing one; a public project's picture reaches an anonymous reader | Two image routes more |
| (b) One route by digest for all three | One route | — | It would tell anyone that some hidden project uses a known logo |

**Choice:** (a). The order is: the anonymous gate, the access to the owner, the digest. The gate answers 401 while nothing is public,
before anything is looked up. The access part of `GetProject` and of `GetRepository` moves into one function each, which the record
and the picture both call, so the two cannot answer differently. A user's image keeps its route and its rule (Q-AUTH-195), and that
route answers for a user's icon alone. The source is read only by whoever may change the picture, with `Cache-Control: no-store`.

### 6. A rate class for pictures

A page of 50 repositories asks for up to 50 pictures. The class `anonymous` admits 20 requests in 4 s [V], so an anonymous reader of
a public list would see broken pictures.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A class `image` for the three image reads: 50 a second, burst 400, per principal or client address (chosen) | One row in R-API-016 | A list of pictures never uses up the reads; pictures stay bounded | One class more |
| (b) Raise `anonymous` | One number | — | Every anonymous call gets the room |
| (c) Pictures inside the list's answer | No request | — | Lists of megabytes that no browser keeps (Q-API-207, option (c)) |

**Choice:** (a). Its two keys in the configuration were not asked for. They only follow the pattern: each of the four classes of
`APIRateLimits` (`internal/config/m1.go`) has the same two [V], and an operator who tunes one looks for the other there. They are no
setting in the UI. Both numbers are defaults (proposed).

**What a list loads:** an icon made of a photo is about 105 KB [I, from the measured source], at most about 262 KB. A page of 50
repositories that all have photos loads about 5 MB on the first visit and nothing for a year after. Marks in lists are loaded lazily.

### 7. Who sets and removes a picture

| Owner | Sets, changes, removes | Not |
|---|---|---|
| User | The user, by a session or a token with all their rights. Who holds `identities:write` removes | An administrator never sets one; service accounts and CI tokens have none |
| Project | Its Owner, or `projects:write` | |
| Repository | Its project's Owner, or `repositories:write-config` | A repository that is being deleted: 404 |
| Project `upstream` and its repositories, the system repositories too | Nobody: 409 `managed_by_product`, and the database refuses the row (`AI010`) | The arrow (Q-UI-837) and the formats' icons stay |

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Those who change the name and the description (chosen) | No new capability | One rule a person can guess | — |
| (b) A capability of its own | Finer | — | A picture opens nothing; one more row in every role |

**Choice:** (a). No recent sign-in is asked for. A token follows the rules of those settings: the Owner's role acts through a session or
a token with `admin: true`. A CI provisioning token and the Terraform provider cannot set a picture: it is a person's choice, not
configuration.

### 8. Records and versions

`avatarUrl` stands on the project (also in the list), the repository (both views) and the repository's summary, read-only, `null`
without a picture. A page reads its pictures in one statement. A project's version does not change (Q-AUTHZ-185, Q-AUTHZ-202). A
repository's `ETag` gets a decimal part that follows the digest, as the bound host does today; `config_version` does not change. A
user's revision changes with the icon, as today (Q-API-210); the source changes nothing.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The tag follows the picture, the version does not (chosen) | As above | No false conflict for someone editing the settings; no stale record | One more part in the tag |
| (b) A picture raises the version | One counter | — | A conflict dialog in the settings for a picture someone else changed |

### 9. The dialog

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An own component on a canvas, after the reference (chosen) | `web/src/app/shared/picture/` | Exactly the formula of the server; no new dependency; loaded only when opened | More code of our own |
| (b) A cropper library | Less code | — | A dependency with its own look, its own keyboard and its own rounding |

**Choice:** (a). Its text is the new requirement [below](#the-crop-dialog-identifier-from-the-brief). Three points a builder would
have to decide otherwise:

- **The picture always fills the frame**, as in the reference. A wide logo cannot be shown whole; its margins belong in the file.
- **A circle for a user, a square with rounded corners for a project and a repository.** What is stored is always the square; the shape
  is the style sheet's.
- **A click beside the dialog does not close it.** Its main gesture is a drag, and a stray click would lose the cut without a word.
  `disableClose` of `QuaderDialog` also stops Escape [V, the CDK's `DialogRef`], so the dialog closes itself on Escape from
  `keydownEvents`, except while it sends.

### 10. Transparent pictures

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One white ground in both schemes, with a hairline border (chosen) | The token `--quader-avatar-ground` | A logo made for a white page looks the same everywhere | A white tile in the dark scheme |
| (b) The page's ground | The logo floats | — | A black logo vanishes in the dark scheme |
| (c) The mark's stone | Beside letters it fits | — | The stone is dark in the light scheme; most logos are made for white |

**Choice:** (a), shown to the owner in the renders. The stored PNG stays transparent.

### 11. Where the picture stands

`<quader-project-mark>` and `<quader-format-mark>` get an input `imageUrl`. Their places do not change. A picture that cannot be loaded
gives way to the letter, the arrow, the robot or the format's icon. Where the project's letter lights up amber (Q-UI-424), the picture
gets an amber ring.

| Option for a repository's row | What it means | For | Against |
|---|---|---|---|
| (a) The picture at 32 px, the format's icon as a badge of 16 px on its lower right corner (recommended) | One mark | The picture is seen, the format stays readable, no column more | The format's icon is small in rows with a picture |
| (b) Rows keep the format's icon; the picture stands on the repository's page only | Nothing changes in lists | The rule of 2026-12-02 untouched | The picture is hardly ever seen |
| (c) Both at 32 px | Nothing is lost | — | 40 px less for the key in every row, or names that do not line up |

This touches the owner's own rule of 2026-12-02, so it is [his](#for-the-owner).

### 12. The Bastion shows no pictures

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Letters and format icons there, as today (chosen) | Nothing to build: the catalogue's builder takes named fields only (`publicSet`) [V] | Not one byte more leaves through a Bastion; the owner did not name it | A public reader there sees no logo |
| (b) Pictures in the Bastion's catalogue | Fields, a byte path and a store at the Bastion | The same look | A fourth package, and pictures of the inside on the open internet by default |

**Choice:** (a). It is a limit of the product, not a weakness, so it gets no `H-` entry. R-BAS-118 (`bastion.md`) and R-UI-273
(`api-and-ui.md`) say it in one sentence each.

### 13. The life of a picture

- **Delete:** the rows go with their owner; both blobs are queued for collection (R-STOR-024).
- **Move of a repository:** the picture stays, the row names the repository's ID. Its address follows the new project.
- **Rename:** keys never change; a new display name changes only the letter.
- **Backup:** the table is class `data`; rows and blobs travel and come back.
- **Malware scan:** not scanned, as today (malware-scanning.md: blobs that back no item): what is stored are pixels Quader encoded.
- **Limits:** one picture per owner, the class `write`, two decode slots a replica. A picture does not count against a quota.

| Option for the scan and the quota | What it means | For | Against |
|---|---|---|---|
| (a) Neither (chosen) | As for the user's avatar | At most about 4.4 MiB per owner | A scan would find nothing in re-encoded pixels |
| (b) Both | A picture is treated as a file | — | A full quota would refuse a logo; a picture would wait for a scanner |

### 14. Audit

| Event | Details | Journal |
|---|---|---|
| `user.avatar.set`, `user.avatar.removed` | as today; `set` adds `change`: `picture` or `cut` | no |
| `authz.project.avatar_set`, `authz.project.avatar_removed` | `project`, `projectId`, `sha256`, `size`; `set` also `change` | no |
| `repository.avatar_set`, `repository.avatar_removed` | `project`, `sha256`, `size`; `set` also `change` | no |

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Events of their own (chosen) | Two per kind | "who put this logo there" is one filter | Four names more |
| (b) `repository.updated` with `changes: ["avatar"]` | No new name | — | It means a new configuration version, which this is not |

They are written in the transaction of the change and hold no image bytes. The same picture with the same cut records nothing.

## The requirements' text

### Rewritten whole, R-API-055: "Avatars of users, projects and repositories"

Priority: **MVP** · Covers: quader-only

A user, a project and a repository each have at most one picture. The owner's decision of 2026-11-07 fixes its shape: only PNG, JPEG
and WebP and never SVG; the server decodes the image and stores a new one; at most 1 MiB is accepted; it is a blob; the `api` role
serves it from Quader's origin. On 2026-12-23 he asked for projects and repositories and for a cut that can still be changed after the
upload.

The paths below stand for `/api/v1/users/me/avatar`, `/api/v1/projects/{projectKey}/avatar` and
`/api/v1/projects/{projectKey}/repositories/{repoKey}/avatar`.

| Method | Path | Purpose |
|---|---|---|
| GET | `…/avatar` | The record `Avatar`; 404 without a picture |
| PUT | `…/avatar?zoom=&x=&y=` | Set the picture; the body is the image, `Content-Type` is `image/png`, `image/jpeg` or `image/webp`; answers the record |
| PATCH | `…/avatar` | Change the cut (`{"cut": {"zoom", "x", "y"}}`, a merge patch); `If-Match` is required; answers the record |
| DELETE | `…/avatar` | Remove the picture; 204 also when there is none |
| GET | `…/avatar/source` | The whole stored picture, for the crop dialog |
| DELETE | `/api/v1/users/{username}/avatar` | Remove another user's avatar (moderation); `identities:write` |
| GET | `/api/v1/avatars/{digest}` | A user's image |
| GET | `/api/v1/projects/{projectKey}/avatar/{digest}` | A project's image |
| GET | `/api/v1/projects/{projectKey}/repositories/{repoKey}/avatar/{digest}` | A repository's image |

- **The record.** `Avatar` is `{url, cut: {zoom, x, y}, width, height}`: the address of the image, the cut, and the size of the stored
  source in pixels. Its `ETag` follows the source's digest and the cut.
- **The owner's record names the image.** `avatarUrl` of the user, the project, the repository and the repository's summary is the
  address of the image or `null`. It is read-only.
- **The cut.** `zoom` is 1 to 8, `x` and `y` are 0 to 1: the point of the turned picture under the square's centre. Without them the
  cut is the centre square. A number outside its range, or not a number, is 422 `out_of_range` and names the parameter. Inside the
  range the server moves the square into the picture and lowers the zoom until it covers at least 32 pixels a side. The cut that was
  made is what is stored and answered, so a dialog opens at what the icon shows.
- **The input is untrusted and is never stored or served.** The format is decided from the bytes, not from the declared type. In
  this order: the declared type is one of the three, else `415`; the body is read by a reader that stops at 1,048,576 bytes, a longer
  one is `413`; the first 512 bytes sniff as the declared type, else `415`; an animated PNG or WebP is 422 `animated_image`; the size
  in the header is at least 32 x 32 and at most 1,048,576 pixels in all, else 422 `image_dimensions`, before a pixel is allocated; a
  JPEG with more than 64 scans or more than 786,432 block visits (Q-UI-174) is 422 `image_complex`; an estimated memory above 40 MiB,
  a JPEG's frame taken as the decoder pads it, is 422 `image_dimensions`; the decode runs under a deadline of 5 s, on expiry 422
  `image_complex`; an image that does not decode is 422 `image_damaged`.
- **What is stored are two new images.** The decoded pixels are turned as the EXIF orientation of a JPEG says and encoded as a PNG: the
  **source**. The square of the cut is scaled to 256 x 256 (Catmull-Rom) and encoded as a PNG: the **icon**. Both are made of the
  pixels alone: no metadata, nothing appended, one frame. Transparency is kept. The same image and cut always give the same bytes.
- **Changing the cut** reads the stored source, cuts it and replaces the icon. When the picture or its cut was changed meanwhile, the
  answer is `412` and nothing changes; both rows are locked for that check.
- **Bounded cost.** A replica decodes two images at a time, a changed cut included; a request that finds no slot within 2 s is `503
  server_busy` with `Retry-After: 1`. The estimate covers the decode, the turned copy, the scaler and the source's PNG. It is charged
  to the memory guard before the decode (Q-ARCH-1080), so a replica holds at most 80 MiB for it. The source is encoded at Go's
  default level of compression, the icon at the best one. The slowest accepted picture costs less than 1 s of CPU, everything after
  the decode included. A source that is read is charged with its size.
- **The image answer** carries `Content-Type: image/png`, `X-Content-Type-Options: nosniff`, `Content-Security-Policy: default-src
  'none'; sandbox`, `Content-Disposition: inline; filename="avatar.png"`, `Cross-Origin-Resource-Policy: same-origin`, the digest as
  `ETag` and `Cache-Control: private, max-age=31536000, immutable`. The source has the same headers with `Cache-Control: no-store`.
- **Who reads.** Any signed-in caller reads a user's image (Q-AUTH-195). A project's image is read by whoever may read the project, a
  repository's by whoever may read the repository's record, an anonymous caller included where that record is open to one. The order is
  the owner's own read's: an anonymous caller gets 401 while nothing is public, before anything is looked up; then the access to the
  owner; then the digest. A refusal is, byte for byte, what the owner's own read answers this caller for an owner that does not exist
  (R-AUTHZ-016): 404, and at a repository 401 for an anonymous caller. A digest that is not this owner's current icon is `404`.
- **A digest opens one thing.** `GET /api/v1/avatars/{digest}` answers for the icon of a user and for nothing else: a project's or a
  repository's icon and every source are `404` there. The record and the source are read by whoever may change the picture.
- **Who writes.** A user their own (`x-quader-owner-rights`, as before); a project's picture its Owner or a holder of `projects:write`;
  a repository's its project's Owner or a holder of `repositories:write-config`. Service accounts and CI tokens have no avatar and
  answer `403` on the `me` routes. The pictures of the project `upstream` and its repositories cannot be set: 409 `managed_by_product`.
- **Storage.** The table `avatars` names both blobs: one row per part (`icon`, `source`), with exactly one of user, project and
  repository, `ON DELETE CASCADE` from each. Both rows are written in one transaction with both blobs (R-STOR-005). A replaced or
  removed blob is queued for collection (R-STOR-024). The table is exported by a backup (R-BAK-004, `data`).
- **Audit.** The events of R-OPS-016, in the transaction of the change. A write that changes nothing records nothing.
- **Writes from the browser** need `X-CSRF-Token` (R-API-006). `If-Match` is required on `PATCH` alone: a `PUT` replaces the picture.

| Status | `code` | When |
|---|---|---|
| 400 | `malformed_request` | The body is empty |
| 401 | `unauthenticated` | An anonymous caller where the owner's own read answers 401; any anonymous caller at a user's image and at the record, the source and every write |
| 403 | `forbidden`, `csrf_failed` | As above; a caller who may read the owner but not change it |
| 404 | `not_found` | No such owner for this caller; no picture; not this owner's digest; a repository that is being deleted |
| 409 | `managed_by_product` | The project `upstream` or one of its repositories |
| 412, 428 | `precondition_failed`, `precondition_required` | `PATCH`: the picture or its cut was changed; no `If-Match` |
| 413, 415 | `payload_too_large`, `unsupported_media_type` | As above |
| 422 | `validation_failed` | `animated_image`, `image_dimensions`, `image_complex`, `image_damaged`, `out_of_range` |
| 503 | `server_busy`, `unavailable`, `object_store_unavailable` | No slot or no memory within 2 s; the store cannot take the request |

Acceptance criteria: today's, with the new bounds, and:

- Every case of `cut-cases.json` gives the stated square and the stated stored cut; cutting with the stored cut gives the same square.
- A JPEG with EXIF orientation 6 and a cut away from the centre gives the square a person sees in the upright picture.
- Of two `PATCH` requests with the same `If-Match`, one is `200` and one `412`.
- The digest of a project's icon and the digest of a user's source are both `404` at `/api/v1/avatars/{digest}`.
- For a caller who may not see a project or a repository, the picture's route answers like a missing owner, also with the right digest.
- An upload of black and white noise of 1,024 by 1,024 pixels costs less than 1 s of CPU in all.

### Rewritten whole, R-UI-051: "Avatar and icon: where a picture is set"

Priority: **MVP** · Covers: quader-only

The owner's decisions of 2026-11-07 and 2026-12-23. The picture of a user is called **Avatar**, that of a project or a repository
**Icon**.

- **One card, three places** (`<quader-picture-card>`): **Settings › Profile** (heading **Public avatar**), a project's settings and a
  repository's settings (heading **Icon**), there directly after the name and the description and before **Visibility**. It is shown only
  to who may change the picture, never for the project `upstream` and its repositories, and is no step of a creation flow.
- **What it shows:** the picture as it is now (a user 96 px, a project and a repository 64 px), or what stands there without one (robot,
  letter, format's icon); one sentence what it is for; **Choose image…**, or with a picture **Change…** and **Remove avatar** or
  **Remove icon**. Under the buttons stand the formats and sizes, and that Quader keeps the whole picture and who can open it: a person
  reads this before choosing a file.
- **Choose image…** opens the file picker; a good file opens the crop dialog. **Change…** opens the dialog with the stored picture at its
  cut. **Remove** asks first.
- **Refusals before sending,** next to the button or in the dialog, without a request: an empty file, a type other than PNG, JPEG and
  WebP, a file over 20 MiB, a file the browser cannot read as an image, a side under 32 pixels. The server repeats its own checks.
- **The server's answers** each have a sentence in English and German (R-UI-042, R-UI-045); any other answer is the general error notice.
- **No reload** (R-UI-213): after a save or a removal the top bar, the side bar, the project switcher and the page show it at once.
- **Moderation.** The administrator's user screen (R-UI-024) keeps the avatar at 48 px and **Remove avatar** for a holder of
  `identities:write`.
- **Lists stay light.** A mark in a list loads its picture with `loading="lazy"` and `decoding="async"` and has a fixed width and
  height: a list does not jump, and a row far below the view asks for nothing.
- **Accessibility and security.** Pictures are decoration (`alt=""`): the name stands beside them. All are same-origin addresses that the
  CSP (`img-src 'self' data:`) admits; the CSP does not change.

Acceptance criteria:

- Choosing a PNG on the profile opens the dialog and sends nothing; **Save** sends it, and the profile and the top bar show it without a
  reload. **Change…** opens at the saved cut. **Remove avatar** brings the robot back.
- An Owner sets a project's icon in its settings; the list **Projects**, the switcher and the side bar show it without a reload. A
  Developer of the project sees the icon and no card.
- A GIF, an empty file, a file over 20 MiB and an image of 31 by 400 pixels are refused with a sentence and no request.
- The settings of `upstream` and of its repositories have no card **Icon**.

### The crop dialog (identifier from the brief)

Priority: **MVP** · Covers: quader-only

The owner, 2026-12-23: "Das Tool kann dann verwendet werden um genau den Ausschitt aus einem Bild in das Icon zu übernehmen." One
dialog (`<quader-picture-dialog>`) serves the avatar and both icons.

- **Title:** "Your avatar", "Icon of <project's name>", "Icon of <project>/<repository>". A long one wraps.
- **The editor:** the picture on a ground of 6 to 5 and over it the frame, 0.8 of its height; what is outside the frame is dimmed. The
  frame shows a circle for a user, a square with rounded corners otherwise. The picture always fills the frame.
- **Moving and zooming:** dragging moves the picture with the pointer, also when the pointer leaves the editor (it is captured); the
  wheel zooms at the pointer; two fingers move and zoom; a trackpad's pinch zooms. The slider **Zoom** runs from 1 to the largest zoom
  in even steps of the ratio; it is off when the picture is too small to zoom. **Fit** stands beside it, fills the frame and centres.
  The wheel and touch are taken only over the editor.
- **The keyboard:** the editor takes the focus and is named "Picture section". Arrows move by 2 % of the frame, with Shift 10 %;
  `+` and `-` zoom; `0` fits. The slider is a native one and says "Zoom 1.5". A polite live text names the zoom after a pause.
- **The previews** follow at once, at the real sizes and in the real shapes, each with where it appears. User: Profile (96 px), Top bar
  (32 px). Project: Lists (32 px), Side bar (20 px). Repository: Repository page (40 px), Lists (32 px, with the format's badge).
- **The buttons:** **Choose image…** takes another file. **Save** is off until something changed; while it sends it shows the spinner
  (R-UI-217) and the dialog cannot be closed. A success closes it with "Avatar saved." or "Icon saved."; a refusal keeps it open with
  the sentence and the cut. **Cancel** and Escape close it without a question; the focus returns to the button that opened it. A click
  beside the dialog does not close it.
- **Opening a stored picture** shows the spinner in the editor's place until the picture is there.
- **The sentence under the editor:** "Drag the image to move it; the mouse wheel or the slider zooms."
- **Room:** the editor is at most 18.75 rem high and never higher than 40 % of the window, 30 % in a window under 48 rem wide, at least
  8 rem. In a wide window the previews stand beside it, in a narrow one in a row under it. The dialog fits 390 by 700 px in both
  languages without a scrollbar, with a title of one line for a user and up to three for a repository. A longer title or a lower
  window (a phone on its side) scrolls the dialog's body, the one scroll R-UI-215 allows an overlay.
- **Transparent pictures** stand on one white ground in both schemes, in the editor, the previews and every mark.

Acceptance criteria:

- Every case of `cut-cases.json` gives the same square in the browser and on the server.
- A photo of 4,000 by 3,000 pixels and 6 MiB is accepted; at most 1 MiB leaves the browser, and it holds no EXIF block.
- A photo stored on its side with EXIF orientation 6 stands upright in the editor, and the icon is the square seen in the frame.
- With the keyboard alone: open, move, zoom, fit, save. No axe finding in both schemes.
- After **Save** with only the zoom changed, one `PATCH` and no image leaves the browser.
- A click on the backdrop leaves the dialog and its cut as they are; Escape closes it.
- At 390 by 700 px, in German, for `release-candidates-for-the-customer-portal-frontend`, nothing in the dialog scrolls.

### Changed parts of other requirements

- **R-UI-102**, after "The project's mark": "A project with an icon (R-UI-051) shows it in the mark's place and size, on a white ground
  with a hairline border; where the letter's stone turns amber, the picture gets an amber ring. A picture that cannot be loaded gives way
  to the letter. The suggestions of the search and the switcher show the same mark." The copy `.search-letter` goes.
- **R-UI-020**, after "The format's icon leads the row" (option (a) of the question): "A repository with an icon of its own shows it at
  32 px, and the format's icon as a badge of 16 px on its lower right corner. The mark's name, its tooltip and its keyboard stop stay the
  format's. A repository without one is shown as before. The head of the repository's page and of its settings shows the icon at 40 px."
- **R-UI-087**, a new step after 1: "**Icon**, open: the card of R-UI-051, not on a repository of `upstream`." The project's settings get
  the same step.
- **R-API-016**, a new row: "`image` | The three image reads of R-API-055 | Principal, or client address without credentials | `api_image`
  | always"; the classes `read` and `anonymous` say "but the image reads". Configuration: `image: {requests_per_second: 50, burst: 400}`
  `# default (proposed)`. Criterion: "An anonymous caller reads 60 pictures of a public project within 2 s without a 429, and its next
  call of the class `anonymous` is admitted."
- **R-API-012:** "the avatar image of a user (R-API-055)" becomes "the picture of a user, a project or a repository (R-API-055), whose
  `PUT` replaces it as a whole; its `PATCH` requires `If-Match`".
- **R-AUTHZ-026:** "the Owner changes the display name and the description" gets "and the icon". **R-AUTHZ-041:** `upstream` holds no
  picture. **R-REPO-069:** its table says that a well-known repository has no picture of its own, 409 `managed_by_product`.
- **R-OPS-016:** the rows of decision 14. **R-UI-273** and **R-BAS-118:** "A Bastion shows the letter and the format's icon; the picture of
  a project or a repository is not part of its public set."

## The new sentences

| English | German |
|---|---|
| Icon | Icon |
| Choose image… | Bild auswählen… |
| Change… | Ändern… |
| Remove icon | Icon entfernen |
| Shown next to the project's name. Without one, Quader shows its first letter. | Steht neben dem Namen des Projekts. Ohne Icon zeigt Quader den ersten Buchstaben. |
| Shown next to the repository's key. Without one, Quader shows the icon of its format. | Steht neben dem Namen des Repositorys. Ohne Icon zeigt Quader das Icon des Formats. |
| PNG, JPEG or WebP, at most 20 MiB and at least 32 by 32 pixels. | PNG, JPEG oder WebP, höchstens 20 MiB und mindestens 32 mal 32 Pixel. |
| Quader keeps the whole picture so that you can change the section later; only you can open it. | Quader behält das ganze Bild, damit Sie den Ausschnitt später ändern können; öffnen können es nur Sie. |
| Quader keeps the whole picture so that the section can be changed later; only those who may change the icon can open it. | Quader behält das ganze Bild, damit sich der Ausschnitt später ändern lässt; öffnen kann es nur, wer das Icon ändern darf. |
| Your avatar | Ihr Avatar |
| Icon of {name} | Icon von {name} |
| Picture section | Bildausschnitt |
| Fit | Einpassen |
| Drag the image to move it; the mouse wheel or the slider zooms. | Ziehen Sie das Bild, um es zu verschieben; Mausrad oder Regler zoomen. |
| Profile · Top bar · Lists · Side bar · Repository page | Profil · Kopfzeile · Listen · Seitenleiste · Repository-Seite |
| Icon saved. / Icon removed. | Icon gespeichert. / Icon entfernt. |
| The file is larger than 20 MiB. | Die Datei ist größer als 20 MiB. |
| The image must be at least 32 by 32 pixels. | Das Bild muss mindestens 32 mal 32 Pixel groß sein. |
| Someone else has changed the picture meanwhile. Close the dialog and open it again. | Jemand anderes hat das Bild inzwischen geändert. Schließen Sie den Dialog und öffnen Sie ihn erneut. |

The other refusals keep the sentences they have in `avatar-messages.ts`, with the new pixel bound.

## Packages

| Package | What | Depends on | Size |
|---|---|---|---|
| ICON-1 | The server: three kinds of owner, source and cut, the API, the rate class, audit | SRL-AVATAR-1, SRL-PROJECTREAD-1 | L |
| ICON-2 | The crop dialog, the card, the user's avatar | ICON-1's contract commit; pushed with ICON-1 | L |
| ICON-3 | Icons of projects and repositories in the UI | ICON-2, the owner's answer | M |

**The contract commit.** The first commit on ICON-1's branch holds `cut.go`, `cut-cases.json`, `api/openapi.yaml` with everything
generated from it, and the small change of `profile-avatar.ts` and `identity-api.ts` to the new answer. Handlers not written yet answer
501. It never lands alone. ICON-2 starts from this commit and not earlier. `docs/spec/api-and-ui.md`, `docs/security/user-avatars.md`
and `docs/developer/test-cost.md` are ICON-1's until it reports; ICON-2 writes its parts after that. ICON-1 is not pushed alone: its
smaller pixel bound would refuse photos the old card sends.

**Beside other packages:**

| Package | Shares | Order |
|---|---|---|
| SRL-AVATAR-1 ([low-edge-auth.md](security-fixes/low-edge-auth.md)) | `walkJPEG`, `bounds_test.go` | before ICON-1 |
| SRL-PROJECTREAD-1 ([low-authz.md](security-fixes/low-authz.md)) | `GetProject`, `toProject`, the schema `Project`, `project_data.go`, `projects-home.ts`, `project-settings.ts`, `repository-list.ts`; it moves the anonymous gate before the lookup, the order the picture's route needs | before ICON-1, never beside ICON-1 or ICON-3 |
| SRL-RECENTREPO-1 ([low-sweeps-recent-auth.md](security-fixes/low-sweeps-recent-auth.md)) | `repository-detail.ts` | not beside ICON-3 |
| GAP-37 ([gaps-plan.md](gaps-plan.md#gap-37--small-bounds)) | `process.go`, `user-avatars.md` (H-641) | after ICON-1. Its part is not pulled in here: the owner wants to discuss every GAP package first |

SRL-LISTTEXT-1 (`repositories_api.go`), SRL-SUGGEST-1 (`queries/search.sql`) and SRL-GROUPGUARD-1 (`queries/identity.sql`) change other
lines of files ICON-1 changes; the later landing rebases.

### ICON-1 · The server

**Frame.** After it, all operations of R-API-055 work for the three kinds; the UI does not change yet.

**Where.**

- `internal/avatar`: `process.go` (the new bounds; `decodeCost` and the block visits over the padded frame; decode, turn into one
  `image.NRGBA`, encode the source at `png.DefaultCompression`, cut), new `cut.go`, `orient.go` (turns the whole picture), `store.go`
  (an `Owner` with a kind; `Put`, `Recut`, `Remove`, `Record`, `OpenIcon`, `OpenSource`). `Put` commits both blobs with
  `blob.Store.CommitAll` and writes the source row before the icon row on every path. `Recut` locks both rows in that order, builds the
  tag from them and answers 412 when it is not the one of `If-Match`.
- `internal/meta/postgres`: a migration (its number at landing). It deletes the rows of `user_avatars` first, so that its triggers queue
  the blobs, then drops it and creates `avatars`: `id` identity; `user_id`, `project_id` (`uuid`), `repository_id` (`bigint`), each
  nullable with `ON DELETE CASCADE`, a check that exactly one is set; `part` (`icon`, `source`); `blob_sha256`; `size`, at most 1 MiB for
  an icon and 5 MiB for a source; `zoom`, `x`, `y` (`double precision`) on the icon row and `width`, `height` on the source row, held by
  checks; `updated_at`; a unique partial index per owner kind and part; an index on the blob; the three blob triggers; the revision bump
  for a user's icon row, as three triggers (insert, delete, update of the blob); a guard with `AI010` for `upstream` and its
  repositories.
- **Every query says which row it means.** `queries/avatars.sql`: the user route's lookup asks for `user_id IS NOT NULL AND part =
  'icon'` and the digest; the lookups of a project and a repository ask for the owner's ID, `part = 'icon'` and the digest;
  `AvatarDigests` gets `part = 'icon'`. The five joins on `user_avatars` (`authz_effective.sql`, `identity.sql`, `project.sql` twice,
  `search.sql`) get `AND a.part = 'icon'`, or a user would come twice. Then `tables_avatar.go` and the list `kept` of
  `test/integration/conventions/conventions_test.go`.
- `internal/api/v1`: `avatar_api.go`; `projects_api.go` and `repositories_api.go` (the access part of `GetProject` and `GetRepository` as
  one function each, the records, `repositoryETag`); `ratelimit.go` (`classify`); `owner_rights_test.go`, `ci_provisioning_test.go`.
  `internal/config/m1.go` with `schema.json`; `internal/audit`; `internal/auth/principal/manager.go`; `internal/project/upstream.go`
  (`refuseUpstream`); `internal/app/wire_avatar.go`.
- `api/openapi.yaml` and everything generated from it: Go, TypeScript, the provider's client, the assistant's list of screens and calls.
  The three new reads of the user's own picture declare `x-quader-owner-rights: required`.

**Tests.** The tests pinned to 2048 by 2048 pixels (`bounds_test.go`, `budget_test.go`, `process_test.go`, `worstcase_test.go` and the
case SRL-AVATAR-1 adds) move to the smaller bound.

| Tier | Tests | Data | Run time [I] |
|---|---|---|---|
| Unit, `internal/avatar` | the cases of the cut, the stored cut among them; NaN and out of range; an orientation with a cut off the centre; the new bounds; the estimate of a padded strip; the largest estimate below its bound; the source holds no metadata; the same input gives the same bytes | pictures of 64 to 200 pixels made in the test, under 5 KB; headers alone for the estimates | under 0.5 s |
| Unit, `internal/api/v1` | who may do what, for each kind; the answer for a hidden project and repository equals that for a missing one, also with the right digest, signed in and anonymous; 401 before any lookup while nothing is public; 412 for the same source with another cut, 428; the rate class; the tag of a repository | the same | under 0.3 s |
| Integration, `api` | one project and one repository through set, change of the cut, two changes with one tag, anonymous read of a public one, 409 on `upstream`, a move, a delete that queues both blobs; the digests of a project's icon and of a user's source are 404 on the user route; the user's lifecycle that exists, adapted, with the user once in the lists | three PNGs of a few hundred bytes | 2 s |
| Integration, `conventions`, `backup` | the lists of tables; no new test | | 0 |
| Nightly | the slowest accepted inputs, made for 1,048,576 pixels, and one more: black and white noise cut at zoom 4 (`TestR_API_055_TheSlowestAcceptedImagesDecodeInsideTheDeadline`), the whole of `Process` against the budget of 1 s of CPU a picture | made in memory | measured by the builder |

**Gate areas:** `api`, `projects`, `repository`, `upstream`, `conventions`, `postgres`, `identity`, `idapi`, `search`, `authz`, `audit`,
`backup`, `querybudget`, `tfprovider`.

**Docs.**

- Spec: R-API-055, R-API-016, R-API-012, R-AUTHZ-026, R-AUTHZ-041, R-REPO-069 (`repositories-and-proxy.md`), R-OPS-016, R-BAS-118 and
  the decisions 1 to 8 and 12 to 14; the "Applied" lines and changed facts of Q-API-207, Q-API-208, Q-API-211, Q-UI-173, Q-UI-174,
  Q-STOR-166, Q-STOR-167, Q-AUTH-195, Q-AUTH-197; `architecture.md`: the table of packages, R-ARCH-005's sentence on 48 MiB, the row of
  Q-ARCH-1080.
- Security: `user-avatars.md`: the order of checks, "What is stored" (two pictures now), who reads and changes, the costs, H-559 to
  H-562, H-641. H-640: the work after the deadline now includes the source's encode, with the measured figures. One new gap (identifier
  from the brief): the part cut away stays on the server, and who reads the bucket or a backup reads it. `README.md` (its two rows),
  `delegated-administration.md`, `permissions.md`, `tokens-and-credentials.md` (the list of owner-rights operations).
- Developer: `identity.md`, `projects.md`, `repositories.md`, `http-api.md`, `api-operations.md`, `naming-conventions.md`,
  `m1-contracts.md` (the list of paths), `configuration.md`, `database.md`, `built-features.md`, `test-cost.md`.
- Manual: `reference/api.md`, `reference/audit-events.md`, `reference/configuration.md`.

**Renders:** none. **Migration:** yes.

### ICON-2 · The crop dialog and the user's avatar

**Frame.** After it, **Settings › Profile › Public avatar** uses the dialog. The card and the dialog already take the three kinds.

**Where.** New folder `web/src/app/shared/picture/`: `crop.ts` (the formula and the gestures as pure functions), `picture-file.ts`
(checks, decode, reduce, encode, behind an injection token), `picture-messages.ts` (from the profile's `avatar-messages.ts`; also the path
in `internal/errs/docs_codes_test.go`), `crop-editor.ts`, `picture-dialog.ts` (loaded when it is opened, at the shared width of 40 rem,
Q-UI-2559), `picture-card.ts`. The profile's `profile-avatar.*` and `avatar-file.ts` go; `web/scripts/busy-rule.mjs` names the card
instead. The slider's style in the shared controls, the token `--quader-avatar-ground` in `_tokens.scss` for both themes.
`QuaderAvatar` falls back to the robot when a picture cannot be loaded; the user suggestions of the search show the uploaded avatar.
`web/src/locale`. `web/e2e/tests/15-avatar.spec.ts`.

**The dialog at 390 by 700 px** [I, from the styles]: title 59, editor 210, sentence 42, **Zoom** with **Fit** 40, **Choose image…** 36,
previews with their names 121, four gaps 48, the body's padding 16, the actions 72: 644 of the 668 px a dialog may take. A repository's
previews are 56 px lower, which leaves room for a title of three lines.

**Tests.**

| Tier | Tests | Data | Run time [I] |
|---|---|---|---|
| Vitest | `cut-cases.json`; drag, wheel, pinch and keys as functions; each refusal and its two sentences; the choice between PNG and JPEG and the steps down; the card's states; a click on the backdrop keeps the dialog, Escape closes it, neither while it sends | none, or a few bytes | under 1 s |
| `make ui-states` | one file for the dialog: wide, tall, transparent, EXIF turned, each way to move and zoom, a drag that ends outside the editor, the previews' pixels, the focus, 390 by 700 px in both languages with the longest repository name | drawn on a canvas in the test; one JPEG of about 2 KB | 5 s a language |
| e2e, `access-long` | `15-avatar` opens the dialog, zooms, saves, changes the cut, removes | the 64 by 64 PNG that is there | 1 s more |

**Gate:** `docssearch`; `go test ./internal/errs/`; `make web-i18n`, `make web-i18n-check`; `make ui-states`.

**Renders** (both schemes, 1,440 and 390 px): the profile without and with an avatar; the dialog with a wide photo, a tall one and a
transparent logo; the dialog loading, sending and refusing; once in German at 390 by 700 px. They go to the owner as a preview, with a
page he can try the dialog on; ICON-2 lands on his word. The three options of [his question](#for-the-owner) are rendered in the same
step, from a patch that is not committed.

**Docs.** R-UI-051 and the new requirement, the decisions 9 and 10, Q-UI-170 and Q-UI-171 marked as superseded, Q-UI-169; the two places
of `architecture.md` that link `avatar-messages.ts`. `docs/security/user-avatars.md`: "What the browser does with it", and the gap that a
browser which alters what is read back from a canvas (a protection against fingerprinting) sends an altered picture. `docs/developer`:
`web-ui.md`, `ui-style-guide.md`, `design-language.md`, `test-cost.md`. `docs/manual/get-started/sign-in-and-find-your-way.md`, "Your
avatar": the dialog, that the whole picture is kept, and one new docs shot. Its sentence "nothing else of the file" goes.

### ICON-3 · Icons of projects and repositories

**Frame.** After it, an Owner sets both icons in the settings, and they stand in every list.

**Where.** `features/projects/project-settings.*`, `features/repositories/repository-detail.html` (the card); `shared/ui/project-mark.ts`,
`shared/format-icon.ts` (`imageUrl`, the badge, the fallback), `_list-screens.scss`, `_search.scss` (without `.search-letter`);
`core/project-context.ts` (the one place the app takes a project's picture from, by its key); the lists of projects, the switcher,
the side bar, the search's results and suggestions, the lists of repositories, the guides' lists, `project-link.ts`; the slot `[picture]` of
`page-header.ts` on the repository's pages. The Bastion's bundle uses the same marks without the input and does not change.

- Marks load with `loading="lazy"` and `decoding="async"` and have a fixed width and height. The figures of
  [decision 6](#6-a-rate-class-for-pictures) go into `web-ui.md`.
- Suggestions of repositories, the member picker, the usage and the finding tables keep the format's icon, as R-UI-020's table says.

**Tests.** Vitest: the marks with, without and with a broken picture; the card only for who may change it; none on `upstream`; the lists
after a save; under 1 s [I]. No integration test, no e2e test: the server's part is ICON-1's, the dialog's ICON-2's.

**Gate:** `docssearch`; `make web-i18n`, `make web-i18n-check`.

**Renders** (both schemes, 1,440 and 390 px): the list of projects and the start page with and without icons, among them a transparent
logo and `release-candidates-for-the-customer-portal-frontend`; the list of repositories with several formats; a repository's page; both
settings pages; the search and the switcher; once in the theme Cold; once in German. Preview to the owner; it lands on his word.

**Docs.** R-UI-102, R-UI-020, R-UI-087, R-UI-273, Q-UI-424, the decision 11. `docs/developer/web-ui.md`, `ui-style-guide.md`,
`built-features.md`. `docs/manual/administer/projects.md` ("What a project is", "What an Owner may do") and `repositories.md` ("Settings
every repository has"): a short paragraph each. The seed gets one project and one repository with an icon; the docs shots that show them
are made again, because their check compares names and not pixels.

## Added after the plan

SRL-AVATAR-1's builder found H-4895 on 2026-12-23: a second frame header of a JPEG replaces, in Quader's walk, the shape the
estimate is made of. The deciding agent measured it, a second reader checked the decision. These points bind ICON-1; each goes
into the decision blocks of [decision 3](#3-the-bounds-of-the-decode).

1. **A second frame header is refused in the walk** (`ErrCorrupt`, 422 `image_damaged`), before a decoding slot and the memory
   are taken, and the first header's shape is never replaced. Go's decoder refuses every such file too, but only after it
   allocated.
2. **`decodeCost` counts what the decoder allocates:** the components times the padded width and height, five times that when
   the picture is progressive; 4 bytes a pixel more for every frame of three or four components, because an RGB or CMYK picture
   is converted into a second image; then the scaler. The estimates in the table of decision 3 are made again with it, and the
   bound of 40 MiB is held by the test that pins the largest one.
3. **The block visits are counted per scan as the decoder makes them:** a scan of several components visits, in every unit, each
   component's horizontal times vertical factor; a scan of one component visits its own blocks, its width and height divided by
   8 and rounded up.
4. **One walk over the markers, for the bounds and for the EXIF orientation.** The walk hands the first EXIF segment before the
   first scan to the code that reads the orientation. Today a stray byte, `0xFF 0x00` or a restart marker before that segment
   leaves the photo unturned (run).
5. **A test pins the decoder's own refusal** of each of the 13 frame header markers after a first one, so that a new Go version
   that takes one is found.

Measured on a copy of `internal/avatar` with go1.27.5:

| Input | Estimate | Allocated |
|---|---|---|
| 33 KB: a progressive header of four components, 2,048 by 2,048 pixels, one scan, then a second header of one component; the decoder refuses it | 20.00 MiB | 80.03 MiB |
| An accepted progressive RGB picture of 50 by 65,535 pixels, 491,700 bytes | 47.26 MiB | 74.35 MiB |

The block visits are undercounted by a factor of up to 1.6 today. The rule of point 1 refused 219,334 of 3,000,000 mutated
inputs, and none of those decodes; every input that decodes was taken. The second reader repeated it with 4,000,000 inputs of
his own and with 58 files of real encoders and 6,517 JPEGs found on the machine: none of them was refused.

### Where ICON-1 differs from the plan

- **Both PNGs are written at the default level.** The plan's best level for the icon was wrong: it took 2.15 s for noise of
  twelve colours at 256 by 256 pixels (measured). Icons grow by 2 to 6 %, one flat banner by 22 %. The slowest accepted input,
  an interlaced PNG of 8 bits, takes 236 ms of CPU of the budget of 1 s.
- **19 operations,** not fifteen. The bounds are 1,048,576 pixels, 40 MiB for a decode and 786,432 block visits.
- **The record's tag** is a hash over both digests and the cut.
- **Status codes.** A cut that is no number is the general 400. A new cut that finds no time answers 503 `server_busy`, a
  damaged stored picture 503 `object_store_unavailable`. A write by a caller who cannot see the project is 404, by one whose
  role is too low 403. For a repository that is being deleted the record, the source and every write are 404.
- **The contract changed once** after its first commit: `Project.avatarUrl` is no longer `readOnly`.
- **H-4895 is closed** by the rule of point 1 above. H-4898 is new and stays open: the part of a picture that was cut away stays
  on the server; ICON-2's dialog says so. Of H-641 only the figures changed.
- **Where the decision blocks stand:** `Q-API-624` in `bastion.md`, `Q-API-625` in `storage.md`, `Q-API-627` in
  `operations-and-observability.md`, the others in `api-and-ui.md`.
- **The migration drops `user_avatars`** and gets its number at the landing. The number also stands in `database.md`,
  `wellknown.md`, Q-API-210, Q-API-616, Q-STOR-167 and the file of the migrations' checksums.
- **Until ICON-2 lands** the card of the profile keeps its old bound of 4,194,304 pixels, one more reason not to push ICON-1
  alone.
- **Not checked by its builder:** the end-to-end tier, renders, Linux, a pod with a CPU limit, lossy WebP (no encoder at hand),
  and the two nightly worst cases after the last edits. The area `idapi` has no test files, so the gate leaves it out.

If ICON-1 does not land, a small package of its own carries point 1, and the estimate of point 2, to `internal/avatar`. ICON-3
may take SRF-OWNERHINT-1 of the [security fixes](security-fixes-plan.md#follow-ups-the-builders-reported) with it: it changes
the same screen.

## The tests and what they cost in CI

| Tier | What is added | What every push gains [I] |
|---|---|---|
| Unit (Go) | about 18 cases in two packages | under 1 s |
| Integration | one test in the area `api` (120 s today [V]) | 2 s on one shard |
| Vitest | about 40 cases | 2 s |
| `make ui-states` | one file, in two languages | 10 s |
| Renders | about 8 tests of 9.7 s [V] | 80 s of runner time, only when the change selects those screens |
| e2e | nothing new, one journey longer | 1 s in `access-long` |
| Nightly | one input more, the others a quarter of their pixels | 0 on a push; measured by the builder |

**With 25 formats:** the same. No test names a format; the badge is one component whatever the icon. **Data:** no fixture above 2 KB.

## For the owner

One question, before ICON-3; ICON-1 and ICON-2 do not wait for it. It goes to him with renders of the three options.

His rule of 2026-12-02 (R-UI-020): "Ich will in dieser Tabelle vorne das Format-Icon haben … Das Format-Icon soll so groß sein, wie das
Icon der Projekte, so dass es die Zeile füllt." The column **Format** went with it, so that icon is the only sign of the format in a row.
**Where does a repository's own picture stand in the lists?**

- **(a), recommended:** the picture at 32 px, the format's icon as a small badge on its corner, with the same tooltip. Repositories without
  a picture look as today. Reason: the picture is seen where people look for a repository, and the format stays readable in every row.
- **(b):** the lists keep the format's icon; the picture stands only on the repository's page and in its settings.
- **(c):** both beside each other at 32 px.

With (b), ICON-3 loses the badge and the changed lists of repositories; with (c), the name cell of R-UI-102 gets a second icon column.
Nothing else changes.

### To tell him, not to ask

Said to him on 2026-12-23, when ICON-1 started:

1. Quader now keeps the whole picture, reduced to about one megapixel, beside the icon. Only the user can open their own; a project's or
   repository's can be opened by everyone who may change it. Until now nothing but the square was kept.
2. His "max. 1 MiB" of 2026-11-07 now bounds what the browser sends. The file a person picks may be 20 MiB. A script may send a quarter of
   today's pixels, 1,048,576.
3. A wide logo cannot be shown whole: the picture always fills the square, as in his own tool. Margins belong in the file.
4. A Bastion shows letters and format icons, no pictures. That is left for later.
5. His own avatar on his installation must be uploaded once more.

## Left out, and why

- **SVG:** the owner's decision of 2026-11-07.
- **Empty edges around a picture, turning, mirroring, filters:** not in the reference.
- **A letter and a colour chosen by hand,** which the reference has: the generated mark does that.
- **Pictures at a Bastion:** decision 12.
- **Pictures for groups and service accounts:** nobody asked.
- **Terraform and CI pipelines:** a picture is a person's choice.
- **Several sizes of an icon:** 256 pixels are enough for 96 px on a screen of double density. For the small marks they are more than
  needed; the figures of decision 6 and the lazy loading make a second size unnecessary now.
- **Carrying the uploaded avatars over:** pre-alpha, no data migration.
