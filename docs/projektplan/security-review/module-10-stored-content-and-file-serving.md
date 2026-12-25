# Security review · module 10: Stored content and file serving

Part of the [security review report](../SECURITY_REPORT.md): what 4 rounds of review found in this module at the code of commit
`4cbed434e1`. Static reading only; nothing was built, run or changed. A finding stands as its reviewer wrote it and was not
checked a second time.

## Scope

Scope: `internal/blob` with every subpackage,
`internal/{files,filelinks,downloadlinks,items,packages,properties,quota,limits,cleanup,workmem,syncwrite}`;
`docs/security/{stored-content-*,file-transfer,file-links,download-links,object-store-connections}.md`.
Focus: the encryption of stored content (algorithm, nonces, key derivation and wrapping, every segment authenticated,
truncation, reordering and swap, binding to the object key, plaintext released before authentication, rotation, destruction,
unencrypted legacy objects); object keys from digests; deduplication as an existence oracle or a way to read by hash; spool and
temp files (place, mode, names, links); the S3 client (presigned URLs, parameters from user input, TLS, credentials); ranges,
type, disposition and nosniff on served files; file and download links (entropy, hash at rest, expiry, revocation, scope); path
handling; properties; quota and limit races and overflows; garbage collection deleting referenced or foreign content; weak
hashes trusted for integrity. Every MD5, SHA-1 and asymmetric use with file and line.

## Findings

1 Medium · 12 Low · 4 Info.

| ID | Severity | Status | Title |
|---|---|---|---|
| [SR-030](#sr-030) | Medium | Confirmed | A copy or move carries a file past the download gates of its source |
| [SR-132](#sr-132) | Low | Suspicion | Property keys accept look-alikes of the reserved namespaces |
| [SR-133](#sr-133) | Low | Suspicion | A download link asks the store for the item's recorded media type, which H-1279 counts as octet-stream |
| [SR-134](#sr-134) | Low | Confirmed | A cleanup preview's bytesFreed tells whether content exists in another repository |
| [SR-135](#sr-135) | Low | Confirmed | A repository's property-set list names every repository each set is assigned to |
| [SR-136](#sr-136) | Low | Confirmed | A copy's messages name source files the caller may not read |
| [SR-137](#sr-137) | Low | Confirmed | The multipart uploads of Ansible and Helm have no bound over the whole body |
| [SR-138](#sr-138) | Low | Confirmed | The STS endpoint of a storage connection is accepted over plain http |
| [SR-139](#sr-139) | Low | Confirmed | The package suggestions name a package that a request's examination withholds |
| [SR-140](#sr-140) | Low | Confirmed | A ranged download that starts after byte 0 leaves no download event, no statistics and no link use |
| [SR-141](#sr-141) | Low | Confirmed | The download statistics of a file name its last downloader to every reader of the file |
| [SR-142](#sr-142) | Low | Confirmed | The orphan sweep aborts multipart uploads at keys outside Quader's layout |
| [SR-143](#sr-143) | Low | Suspicion | The usage buffer's key bound does not hold across failed flushes |
| [SR-278](#sr-278) | Info | Suspicion | The test link's curl command quotes the URL without escaping single quotes |
| [SR-279](#sr-279) | Info | Confirmed | A multipart or sealed write is recorded as verified without a compare against the ingest digest |
| [SR-280](#sr-280) | Info | Confirmed | A file search's hidden position is sealed for no query, no repository and no caller |
| [SR-281](#sr-281) | Info | Suspicion | A folder above more than 200 files of withheld versions is shown to a reader |

<a id="sr-030"></a>

### SR-030: A copy or move carries a file past the download gates of its source

- **Severity / CWE:** Medium / CWE-863
- **Status:** Confirmed (the missing checks were traced from the route to the link of the blob; not
  verified per format: which withheld or undelivered versions exist in a remote at a given time)
- **Fixed:** 2026-12-23, by the change "a copy or move takes only what you could download from the source" (package SRF-COPY-1;
  R-STOR-019, R-STOR-119, Q-STOR-865). A copy, a move and a deploy by checksum ask the same check: what a download by the caller
  would be refused is refused with the download's code, and what an examination withholds is not there. Held content is released
  at the source before it can be copied. Measured by the builder: the gates take 2.1 to 3.0 ms a file with the malware
  protection on; a dry run of 2,001 files took 16 to 18 s, before the change 19 to 39 s. The end-to-end tier was not run. What
  stays: a copy does not ask for the priority scan (SRF-COPYSCAN-1) nor whether the source's blob is usable (SRF-COPYBLOB-1).
- **Module:** Stored content and file serving
- **Location:** `internal/files/copy.go:515-567` (`decideUnits`), `:579-625` (`refuseUnit`),
  `:159-217` (`prepareCopy`); `internal/items/copy.go:206` (`PlanCopy`), `:252` (`planFiles`),
  `:828` (`linkCopy`); `internal/meta/postgres/queries/copy.sql:5-19` (`ListCopyItems`);
  compare `internal/files/download.go:62,86,129,136-144,287-306` and
  `internal/files/deploy_checksum.go:164-184` (`servable`)
- **Description:** A download of a file through `/files/` passes, after the `read` decision, the
  repository's patterns (`admits`), the examination's withheld set (`hidesFor`, Q-CUR-283), the format's
  `ServeCheck`, the malware gate, the vulnerability block, the signature gate and a remote's delivery
  rules (`rulesRefusal`, R-CUR-003). Deploy by checksum asks the same gates (`servable`) before it links
  content. A copy or move asks none of them for the source. `decideUnits` decides the source paths with
  `PathsAllowed(read)` (move: `delete`) alone; the only `admits` call of the file is for the target path.
  `ListCopyItems` lists every live item below the source path, with no filter for an examination or a
  delivery rule, and `linkCopy` references the source's blob in the target. The documentation says the
  target's gates decide a copy (`docs/security/file-transfer.md:293-297`, Q-STOR-765). That covers the
  malware, vulnerability and signature gates when the target has them. It does not cover what exists only
  at the source: a remote's delivery rules, the examination that withholds a version from who does not
  decide it, the source's include and exclude patterns and the format's `ServeCheck`.
- **Trigger condition:** A principal holds `read` on a remote (or local) repository and `deploy` on any
  local repository of the same format or a generic one. The source holds a cached file that a download
  would refuse to this principal (not delivered by the remote's rules, withheld by a running or failed
  examination, excluded by a pattern added later, or held by a gate the target repository does not
  have). The principal copies the path, or its folder, to the target and downloads it there.
- **Impact:** Content the product refuses to serve to the caller is served to the caller, and to every
  reader of the target, from the target repository. The curation of a remote (R-CUR-003, Q-CUR-283) and a
  gate set per repository are bypassed by a holder of plain `read` plus `deploy` elsewhere.
- **Fix recommendation:** In `decideUnits`, ask for every source file what `servable` asks: `admits`,
  `hidesFor`, `ServeCheck` and the serve point's hold (`Hold` over `sgate.Serve`), and refuse the unit
  with the gate's code. Decide it again per batch in the job. A move by a holder of `delete` may keep the
  current rule only if the owner wants a manager to move quarantined content.
- **Regression test:** Package `internal/files`, in process against the test stack: a remote with a
  delivery rule that refuses one cached version; a caller with `read` there and `deploy` on a local
  repository; `Copy` of the version's path must report the unit refused with the rule's code and link
  nothing. One more case with a withheld examination. Bytes of data, well under a second each.
- **Dependencies:** R-CUR-003, Q-CUR-283, Q-STOR-765, Q-MAL-158. Round 1 lists copy and move under
  "Checked and found sound" for its decisions; the row holds for the decisions and not for the gates.
  First reported as SEC-050.

<a id="sr-132"></a>

### SR-132: Property keys accept look-alikes of the reserved namespaces

- **Severity / CWE:** Low / CWE-1007
- **Status:** Suspicion (verified: `CheckKey` and `Reserved.Owner` accept such keys on every input path;
  not verified: how the UI and the API consumers render them, and whether any reader folds case)
- **Fixed:** 2026-12-24, by the change "a plain reader of a file no longer sees who downloaded it last or which other
  repositories share its property sets, and a property key can no longer imitate one that Quader sets" (package
  SRL-FILEDETAIL-1; R-STOR-020, Q-STOR-872). A key holds no character that is not displayed (the Unicode categories Cf, Zl and
  Zp), and a reserved namespace is reserved in every letter case; the property editor follows the same rules. Unit tests hold
  both. What stays is H-5044: a key in letters of another script, or with a character outside those categories that a font draws
  as nothing, can still look like one of Quader's; it forges nothing for a program and never stands under **Set by Quader**
  (SRF-KEYBLANK-1).
- **Module:** Stored content and file serving
- **Location:** `internal/properties/properties.go:56-70` (`CheckKey`, `isControl`),
  `internal/properties/properties.go:129-141` (`Reserved.Owner`)
- **Description:** A client may not write a key below `quader.` or below a format's namespace, because a
  key there states a fact of the product or of the format. The check is a byte-wise `strings.HasPrefix`
  on the key as sent. The key rule refuses only `= , ; |`, C0 and C1 control characters and keys over the
  length bound. It does not fold case, does not normalise Unicode and does not refuse invisible format
  characters (zero-width characters, bidirectional controls, U+FEFF). A key that differs from a reserved
  one only by letter case, by a homoglyph or by an invisible character inside the prefix is a client key.
- **Trigger condition:** A principal with `annotate` on an item (or `deploy` with properties) sets a
  property whose key renders like a reserved one, for example with another letter case of the prefix or
  with an invisible character before the dot.
- **Impact:** A reader of the item's properties (UI, an auditor, a script that matches keys loosely) can
  take a client's value for a fact the product or a format stated (a scan state, a format's metadata).
  No reader in the code read compares keys other than byte-wise, so no decision of Quader's is changed.
- **Fix recommendation:** In `CheckKey`, refuse the Unicode categories Cf, Zl, Zp and Co, and require NFC.
  In `Reserved.Owner`, compare on a folded form (Unicode case fold, NFKC) so that a key whose folded form
  lies below a reserved namespace is refused with `reserved_property`.
- **Regression test:** Package `internal/properties`, table test of `Reserved.Owner` and `CheckKey` with
  keys built in the test from the reserved prefix: upper-cased first letter, a zero-width character
  before the dot, a full-width letter. Each must be refused. Bytes, microseconds.
- **Dependencies:** R-STOR-020; none

<a id="sr-133"></a>

### SR-133: A download link asks the store for the item's recorded media type, which H-1279 counts as octet-stream

- **Severity / CWE:** Low / CWE-430
- **Status:** Suspicion (verified: `Sign` passes `it.MediaTypeOrDefault()` as `response-content-type`
  and the store answers it when it honours overrides; not verified: which formats whose routes declare
  `ClientDigest` record a type the uploader chose for the item)
- **Fixed:** 2026-12-25, by the change "a signed download link always answers as a plain download, the object store's token
  address must be https, and the store's clean-up leaves other software's uploads alone" (package SRL-STORE-1; R-STOR-072,
  Q-STOR-1340). Every link asks the store for `application/octet-stream`. A unit test holds it. That each client ignores the
  type is read from its check of the digest; it was not run for each.
- **Module:** Stored content and file serving
- **Location:** `internal/downloadlinks/links.go:323` (`Links.Sign`), `internal/blob/s3/client.go:504-509`
  (`Presign`), `internal/items/item.go:150` (`MediaTypeOrDefault`), `docs/security/download-links.md:118`
- **Description:** A link's answer comes from the object store without `X-Content-Type-Options`, the
  sandbox `Content-Security-Policy` and `Cross-Origin-Resource-Policy` (documented, H-1279). The page
  rests the residual risk on two things: `attachment`, and that "the object is stored as
  `application/octet-stream`". The second does not hold for a link: R-STOR-072 has the link sign
  `response-content-type` with the item's own type, so a store that honours overrides answers the
  recorded type, and the stored `application/octet-stream` is never what the browser sees. Only the
  signed `attachment` disposition stands between a recorded active type and the store's origin.
- **Trigger condition:** Delivery by links is on, the item's recorded media type is a type a browser
  renders, and a browser reaches the link within its life in a context that does not honour
  `attachment` as a download (an embedding element of another site, where the type decides).
- **Impact:** The same as H-1279, with one mitigation fewer than the page states: content of an uploader
  answered with an active type from the store's host, which may be the same site as Quader's.
- **Fix recommendation:** Sign `response-content-type: application/octet-stream` for a link unless the
  recorded type is on a short list of inert types the format's client needs; clients of the routes that
  qualify check a digest and do not read the type. Correct the sentence of H-1279 either way.
- **Regression test:** Package `internal/downloadlinks`: `Sign` on an item with an active recorded type
  against a fake connection that records `PresignOptions`; assert the content type signed. No bytes.
- **Dependencies:** H-1279, H-1350, R-STOR-072

<a id="sr-134"></a>

### SR-134: A cleanup preview's bytesFreed tells whether content exists in another repository

- **Severity / CWE:** Low / CWE-203
- **Status:** Confirmed
- **Documented:** 2026-12-25, in the gap H-552 of [storage.md](../../spec/storage.md) (package SRI-DOCUMENT-1; R-STOR-042). No
  code was changed, so the finding is not counted as fixed. The gap says now that a preview's `bytesFreed` gives the answer
  exactly and repeatably, and which rights it takes. A figure of the rule's repository alone would no longer say what the store
  regains.
- **Module:** Stored content and file serving
- **Location:** `internal/meta/postgres/queries/cleanup.sql:284-300` (`CleanupVersionsFreed`,
  `CleanupItemsFreed`), `:527-549` (`CleanupCachedItems`, column `shared`);
  `internal/cleanup/run.go:678-705` (`freed`), `:708-737` (`preview`);
  `internal/api/v1/cleanup_api.go:1197-1245` (preview route), `:75-91` (`cleanupRepo`)
- **Description:** The bytes a rule would free count an item only when no other item references its blob:
  `EXISTS (SELECT 1 FROM items j WHERE j.blob_sha256 = i.blob_sha256 AND j.id <> i.id)`. The subquery
  reads the items of every repository of the installation. A preview and a run's result therefore answer
  0 bytes for a file whose content also lies in a repository the caller cannot see, and its size
  otherwise. H-13 and H-552 accept that deduplication shows through upload timing; this is an exact,
  repeatable answer of an API, not a timing signal, and it is not documented.
- **Trigger condition:** A principal with `manage` and `delete` on one local repository uploads a file
  with the content it asks about, then previews a cleanup rule that selects that file.
- **Impact:** A repository manager learns whether given bytes are stored anywhere in the installation,
  across projects (a known leaked document, a specific build of a private package).
- **Fix recommendation:** Count the bytes an item holds in its own repository (a reference from another
  item of the same repository only), and call the figure "bytes no longer referenced by this
  repository". Document the rest beside H-552.
- **Regression test:** Package `internal/cleanup`, integration tier: the same small blob in two
  repositories of two projects; the preview of a rule over one of them must report the same `bytesFreed`
  as with the other repository empty. Two items of a few bytes, under a second.
- **Dependencies:** H-13, H-552 (same signal, other channel). First reported as SEC-051.

<a id="sr-135"></a>

### SR-135: A repository's property-set list names every repository each set is assigned to

- **Severity / CWE:** Low / CWE-200
- **Status:** Confirmed (for an authenticated reader of the repository; an anonymous reader of a public
  repository was not traced)
- **Fixed:** 2026-12-24, by the same change as SR-132 (package SRL-FILEDETAIL-1; R-STOR-021, Q-STOR-873). A repository's own
  list of property sets answers name, description and keys; which other repositories have a set is told to holders of
  `repositories:read-config` alone. The integration test of the area `files` assigns a set to a second repository and reads both
  answers.
- **Module:** Stored content and file serving
- **Location:** `internal/api/v1/properties_api.go:333-348` (`ListRepositoryPropertySets`),
  `:146-157` (`propertySetRep`); `internal/properties/sets/sets.go:118-123` (`ForRepository`),
  `:146-174` (`listOn`); `internal/meta/postgres/queries/properties.sql:42-58` (`ListPropertySets`);
  `api/openapi.yaml:15711` (permission `read`)
- **Description:** The route that lists the property sets of one repository needs `read` on that
  repository. Its answer is built by `propertySetRep`, which copies `Repositories`: the `project/key` of
  every repository the set is assigned to, aggregated by `ListPropertySets` without a filter by the
  caller. The instance-wide list of sets needs `repositories:read-config` for exactly this reason
  (H-2830); the repository-scoped answer returns the same member to a plain reader.
- **Trigger condition:** A principal with `read` on one repository that has a property set assigned
  which other repositories share.
- **Impact:** The reader learns project keys and repository keys it cannot see, hidden repositories
  included (R-AUTHZ-016 answers 404 for those elsewhere).
- **Fix recommendation:** In the repository-scoped answer, leave `repositories` out, or filter it to the
  repositories the caller may read (`ReadScope.Shape`).
- **Regression test:** Package `internal/api/v1`, in process: a set assigned to a repository the caller
  reads and to a hidden one; the repository-scoped list must not hold the hidden one's key. No bytes.
- **Dependencies:** H-2830, R-AUTHZ-016. First reported as SEC-052.

<a id="sr-136"></a>

### SR-136: A copy's messages name source files the caller may not read

- **Severity / CWE:** Low / CWE-200
- **Status:** Confirmed
- **Fixed:** 2026-12-23, with SR-030, by the change "a copy or move takes only what you could download from the source" (package
  SRF-COPY-1; R-STOR-019, Q-STOR-866): files the caller may not read are counted in the result (`unreadable`) and named nowhere,
  and a source path that holds nothing for the caller is a 404. What stays, from reading and not tested: for a version kept in
  part `source_gone` can name a kept path to a caller with `read` (SRF-COPYNAME-1).
- **Module:** Stored content and file serving
- **Location:** `internal/files/copy.go:579-597` (`refuseUnit`), `:151-153` (plan messages);
  `internal/items/copy.go:252-277` (`planFiles`), `:280-317` (`planVersions`)
- **Description:** The plan of a copy lists every live item below the source path, whatever the caller
  may read; the per-item decision comes afterwards. A file the caller may not read is then reported with
  its full path: `Path: f.Source`, "The action read is not permitted on the source.", and every other
  file of the same unit as "Not copied: <path> of the same unit was refused.". The plan's own messages
  (`not_in_a_version`, generated files skipped) are prepended unfiltered and carry paths too. A dry run
  gives the same answer and changes nothing.
- **Trigger condition:** A principal with `read` on a folder, and a grant or pattern that excludes parts
  below it, starts a copy (or a dry run) of the folder to any target it may see.
- **Impact:** The names of files and packages the caller may not list. A listing of the same folder
  decides every row and hides them.
- **Fix recommendation:** Report a source the caller may not read without its path (one counter, or the
  unit's key only where the caller reads the key), and filter the plan's messages by the same decision.
- **Regression test:** Package `internal/files`, in process: a folder with one readable and one excluded
  file; the dry run's messages must not contain the excluded path. Bytes, milliseconds.
- **Dependencies:** R-STOR-019. First reported as SEC-053.

<a id="sr-137"></a>

### SR-137: The multipart uploads of Ansible and Helm have no bound over the whole body

- **Severity / CWE:** Low / CWE-770
- **Status:** Confirmed (in the handlers; not verified: whether a deadline or body limit of the edge
  server ends such a request earlier)
- **Fixed:** 2026-12-25, by the change "a Helm or Ansible publish form is read no further than an upload may be long, however
  many parts it holds" (package SRL-FORMS-1; R-HELM-009, R-ANS-008, Q-HELM-110, Q-ANS-251). A Helm form ends at the upload
  limit, an Ansible form at twice the largest archive and 1 MiB, both with `413`. Unit tests hold it.
- **Module:** Stored content and file serving
- **Location:** `internal/formats/ansible/publish.go:117-172` (`readPublish`);
  `internal/formats/helm/upload.go:155-190` (`readUpload`), `internal/formats/helm/upload_prov.go:160-208`;
  the bound that exists: `internal/formathost/ingest.go:121` (`Bound`)
- **Description:** Both handlers walk a `multipart/form-data` body part by part. The file part goes to
  the spool under the upload's size bound. Nothing bounds the sum: Ansible's reader sets no `Bound` on
  the request, counts no parts, reads 64 KiB of an unknown part and lets the parser drain the rest, and
  takes the `sha256` part any number of times. Helm charges only the bodies of unknown parts against
  `maxFormBytes`; part headers and repeated known parts are free. The code is the formats' (module 7); the
  finding was filed under this module.
- **Trigger condition:** A principal with `deploy` on an Ansible or a Helm repository sends a publish
  whose body holds an unbounded number of small or unknown parts after, or without, the file.
- **Impact:** A connection and a handler goroutine held for as long as the client sends, with CPU for
  the parser, beyond what the upload's size limit and the spool's share allow. No memory grows with it.
- **Fix recommendation:** Wrap the request body in `Ingest().Bound` with the upload limit plus a small
  allowance for the form, and refuse a second part of a name that may come once.
- **Regression test:** Packages `internal/formats/ansible` and `internal/formats/helm`: a body of the
  bound plus one byte made of unknown parts must answer 413. The bound is set to kilobytes in the test.
- **Dependencies:** none. First reported as SEC-055.

<details>
<summary>The same flaw as module 6 (Registry formats and uploads) reported it: "A Helm upload form has no bound on its parts: empty and header-only parts are read without end"</summary>

The duplicate check's note: The dropped finding is the Helm half (`readUpload`, helm/upload.go:155, and `readProvUpload`,
upload_prov.go:160) of the kept one, both naming SEC-055, and the kept one alone holds Ansible; take over the Helm trace: the 64
KiB preamble limit lifted at the first part, Go's 10 MiB of headers per part, no part counter, `limited` (:453) and `discard`
(upload_prov.go:202), the part-count fix, H-322 and that round 1 of module 6 listed the upload as sound.

- **Severity / CWE:** Low / CWE-770
- **Status:** Confirmed for the code path (the loop, the limiter and `discard` read). Not verified: whether a
  deadline outside the handler ends such a request (the server sets no read timeout, `httpserver/server.go:58`;
  the request context's own deadline was not traced).
- **Module:** Registry formats and uploads
- **Location:** `internal/formats/helm/upload.go:155` (`readUpload`), `:195` (`uploadForm.read`), `:453`
  (`limited`), `internal/formats/helm/upload_prov.go:160` (`readProvUpload`), `:202` (`discard`)
- **Description:** `readUpload` bounds the preamble to 64 KiB and lifts that limit at the first part
  (`pre.left = -1`). From then on the only budget is `rest` (1 MiB), and only the bodies of unknown parts spend
  it. A part with an empty body, or with headers alone, costs nothing, and `mr.NextPart()` accepts up to 10 MiB of
  headers per part by Go's own limit. The loop has no part counter and the body is not wrapped in
  `Ingest().Bound`, so the form outside its two files is not counted against the upload limit. A request can
  therefore send unknown parts without end: the handler parses for as long as the client sends. `readProvUpload`
  runs the same loop. Round 1 listed this upload as sound ("preamble 64 KiB, other parts 1 MiB"); the bound holds
  for part bodies only. The earlier run reported the same as SEC-055 from another module; the code is unchanged.
- **Trigger condition:** A principal with `deploy` on a local Helm repository (the route's check runs before the
  body is read), sending `multipart/form-data` to `api/charts` or to the provenance upload.
- **Impact:** One connection holds a handler, its parser and its memory slot (H-322) for as long as it sends;
  CPU in proportion to the bytes sent, no storage. The upload limit and the form limit are both passed by.
- **Fix recommendation:** Count the whole form and its parts:
  ```go
  body := rq.Host.Ingest().Bound(rq, rq.Body)        // the upload limit over the whole request
  pre := &limited{r: body, left: maxPreamble}
  for parts := 0; ; parts++ {
      if parts > maxFormParts { return uploadForm{}, malformed("The upload holds too many parts.") }
      ...
  }
  ```
  and spend `rest` on every unknown part, at least one byte per part plus its header bytes.
- **Regression test:** `internal/formats/helm`, unit: a form of `maxFormParts+1` empty unknown parts before the
  part `chart` is refused with the malformed-upload error; the same for the provenance upload. A few KiB.
- **Dependencies:** SEC-055 and SEC-033 of the earlier run (the same loop in other formats; one shared helper fixes
  all); H-322.

</details>

<a id="sr-138"></a>

### SR-138: The STS endpoint of a storage connection is accepted over plain http

- **Severity / CWE:** Low / CWE-319
- **Status:** Confirmed (operator configuration only)
- **Fixed:** 2026-12-25, by the same change as SR-133 (package SRL-STORE-1; R-STOR-030, R-STOR-031, Q-STOR-1341). An
  `sts_endpoint` over http stops the start unless `allow_insecure_endpoint` is set for the store beside it, one of a credential
  element always, and so does one without a scheme. A unit test holds it.
- **Module:** Stored content and file serving
- **Location:** `internal/config/storage_connections.go:74-75`, `internal/config/backup.go:120-121,198`,
  `internal/config/storage.go:580-582`; use: `internal/blob/s3/credentials.go:71-87`
- **Description:** The endpoint of a connection must be https unless `allow_insecure_endpoint` is set
  (`checkEndpointURL`). The `sts_endpoint` of the same connection, and of the backup target, is checked
  for user information only. The credential provider sets it as the base endpoint of the STS client for
  both the web identity and the assumed role. An `http://` value is accepted without the opt-in.
- **Trigger condition:** An operator configures `sts_endpoint` with an http URL (a copy of an internal
  address, a typo).
- **Impact:** The web identity token of the pod, and the temporary credentials the answer carries, cross
  the network in the clear; a reader of that path acts as the installation on the object store.
- **Fix recommendation:** Apply `checkEndpointURL` to `sts_endpoint` with the same opt-in.
- **Regression test:** Package `internal/config`: a configuration with an http `sts_endpoint` and no
  opt-in must fail validation. Microseconds.
- **Dependencies:** R-STOR-032. First reported as SEC-056.

<a id="sr-139"></a>

### SR-139: The package suggestions name a package that a request's examination withholds

- **Severity / CWE:** Low / CWE-200
- **Status:** Confirmed (traced from the route to the answer; the examination's stored version is an
  ordinary `package_versions` row, as `Withheld` of `internal/remotecuration/requests/list.go:203-258`
  reads it; not run against a stack)
- **Fixed:** 2026-12-24, by the change "the search field no longer suggests a package that waits for a decision on a request in
  a remote repository" (package SRL-SUGGEST-1; R-API-061, R-API-064, R-CUR-015, Q-API-632). The suggestions leave out, by their
  ids, the versions a request's examination withholds, as the package list does; who decides the remote's requests is still
  suggested everything. The integration case, written first, failed as the finding says: the suggestion named the package,
  `more` counted it, and the deprecation mark followed the withheld version. A caller who reads a remote without deciding its
  requests costs two statements more, and one for each such remote with a pending name (read in the code, not measured).
  Withheld tags of OCI and Ollama were read and not run.
- **Module:** Stored content and file serving
- **Location:** `internal/packages/view/suggest.go:82-151` (`Suggest`, `readable`), `:155-176`
  (`suggestRepos`), `:387-407` (`suggestWithheld`); `internal/api/v1/search_api.go:340-375`
  (`suggestPackages`); `internal/meta/postgres/queries/search.sql:12-29` (`SearchPackagesByPrefix`);
  compare `internal/packages/view/service.go:274-278,314-358` (`examinedOf`, `withhold`)
- **Description:** What a request's examination stored in a remote is the deciders' until an allow
  (R-CUR-015, Q-CUR-283): the entry, the queue, the packages API, the files view and the findings lists
  keep it from a reader who does not hold `manage`. The package list builds its scope with
  `examinedOf` and `withhold`. The suggestions of the search field do not use that scope. `Suggest`
  takes the read scope and the topology, and its only withheld set is `suggestWithheld`, the versions a
  format does not serve (npm's tombstones and the like). `s.examined` is never read. Statements A to C
  keep a package that has any live version outside that set, and `readable` answers true for every
  candidate of a remote the caller reads whole. A package whose only stored version is a withheld
  examination is therefore suggested, with its name and its remote. H-3701 lists the channels the owner
  kept (the asker's usage, `malware_found`, `sort=grade`); the suggestions are not among them.
- **Trigger condition:** A reader of a remote in mode `onlyAllowed` with `examineOnRequest` on asks for
  a name. Once the examination stored a version, the reader types the name into the search field
  (`GET /api/v1/search/suggestions`). No `manage` is needed.
- **Impact:** The reader learns that the private upstream holds the name, which Q-CUR-283 set out to
  hide. One guess per entry, at most 20 open entries per person and repository, as for H-3701.
- **Fix recommendation:** In `Suggest`, read `s.examined` for the remotes the caller does not decide
  (pass `Decides` as `ScopeRequest` does), drop such a remote from `whole`, and refuse a candidate in
  `readable` when `examined[c.repo].Package(c.name)` holds. `suggestWiki` and `markDeprecated` take
  the same set.
- **Regression test:** Package `internal/packages/view`, integration tier beside the test of
  `withhold`: a remote with one package whose only version an examination withholds; `Suggest` for a
  reader must return no item, for a decider one. Rows only, no bytes, well under a second.
- **Dependencies:** R-CUR-015, Q-CUR-283, H-3701, R-API-061. Round 2 lists the package views' withheld
  set as sound for `service.go:238-401`; that row holds for the list and not for `suggest.go`.

<a id="sr-140"></a>

### SR-140: A ranged download that starts after byte 0 leaves no download event, no statistics and no link use

- **Severity / CWE:** Low / CWE-778
- **Status:** Confirmed (traced in the shared serve function; the format routes that call it were not
  read one by one)
- **Documented:** 2026-12-25, as the gap H-5064 of [audit.md](../../security/audit.md) (package SRI-DOCUMENT-1; R-OPS-015,
  R-STOR-015). No code was changed, so the finding is not counted as fixed. The gap says what still records such a read. An
  installation that must attribute every read sets `authz.audit.reads: all`, which does not depend on the range.
- **Module:** Stored content and file serving
- **Location:** `internal/api/edge/content.go:169-171` (`ServeItem`), `:84-89` (ETag and Repr-Digest);
  `internal/items/stats.go:224-262` (`Store.Served`); `internal/api/rawfiles/handler.go:423-431`
  (`serveFile`), `internal/api/rawfiles/link.go:129-140` (`served`, `NoteUse`)
- **Description:** `ServeItem` calls the `Served` hook only when the answer starts at byte 0. The hook is
  the only writer of the download statistics, of `artifact.downloaded` (with `audit.record_downloads`)
  and of a file link's noted use. A `Range` that starts at byte 1 is answered 206 with every other byte
  and records none of the three. The answer still carries the file's SHA-256 as `ETag` and
  `Repr-Digest`, so the one missing byte is found by at most 256 hashes on the client. R-STOR-015 words
  the rule as "a range that starts at byte 0" to count a download once; the effect on the audit trail
  is not written down as a gap (`docs/security/audit.md`, `file-transfer.md`, `file-links.md`).
- **Trigger condition:** Any caller who may download the file (a token, a session, an anonymous reader
  of a public repository, the holder of a file link) sends `Range: bytes=1-`.
- **Impact:** A complete copy of a file without the `artifact.downloaded` event an auditor relies on
  when `audit.record_downloads` is on; a file link read without its use being noted; and a file that
  cleanup's "not downloaded for N days" counts as unused. The request log and the usage store still
  hold the request and its bytes, and `authz.audit.reads: all` still records the decision.
- **Fix recommendation:** Record the event for every answer that carries content (200 and every 206),
  with the range in its details, and keep "starts at byte 0" only for the download counter. Note a
  link's use at the decision, not at the end of the body.
- **Regression test:** Package `internal/api/rawfiles`, in process: a GET with `Range: bytes=1-` on a
  ten-byte file with `record_downloads` on must write one `artifact.downloaded` whose details name the
  range. Ten bytes, milliseconds.
- **Dependencies:** R-STOR-015, R-OPS-015, H-23 (reads are not attributable by default), H-2487

<a id="sr-141"></a>

### SR-141: The download statistics of a file name its last downloader to every reader of the file

- **Severity / CWE:** Low / CWE-359
- **Status:** Confirmed for a caller with `read` on the path; whether an anonymous reader of a public
  repository reaches the route was not traced through the authentication stage
- **Fixed:** 2026-12-24, by the same change as SR-132 (package SRL-FILEDETAIL-1; R-STOR-015, Q-STOR-874). The last downloader is
  named to who manages the file or holds `identities:read`; everyone else reads `null` and keeps the count and the time, and the
  file's page shows no empty row. The question writes no refusal to the audit log. A unit table over seven callers holds it.
- **Module:** Stored content and file serving
- **Location:** `internal/files/children.go:44-53` (`Stats`), `internal/items/read.go:168-191`
  (`DownloadStats`), `internal/meta/postgres/queries/files.sql:267-272` (`GetItemStats`),
  `internal/api/v1/items_api.go:283-315` (`GetItemStats`), `api/openapi.yaml:16390-16406`
- **Description:** `GET .../repositories/{repoKey}/stats?path=` needs `read` on the path and answers
  `lastDownloader`: the kind and the name of the principal that fetched the file last
  (`user:<name>`, a service account, a token's principal, `ci:<mapping>`). R-STOR-015 specifies it, and
  no page of `docs/security` lists it as a disclosure. Elsewhere a principal's name needs
  `identities:read` or a project's Owner (H-392). A reader of an internal or public repository is not a
  member of the project whose people and pipelines fetch from it.
- **Trigger condition:** A principal with `read` on a file polls the route. Each answer names who
  fetched the file since the last flush of the statistics.
- **Impact:** Names of users, service accounts and CI mappings of other teams, and who uses which
  artifact when, to any reader. A list of valid usernames helps a login attack.
- **Fix recommendation:** Answer `lastDownloader` only to a caller who holds `manage` on the repository
  (or `identities:read`), and leave the member out otherwise.
- **Regression test:** Package `internal/api/v1`, in process: a file fetched by user A; the stats read
  by user B with `read` only must not hold A's name, read by a manager it must. Bytes, milliseconds.
- **Dependencies:** R-STOR-015, H-392

<details>
<summary>The same flaw as module 4 (Management API handlers, files a to m) reported it: "The download statistics of a file name the last downloader to every reader"</summary>

The duplicate check's note: Same `lastDownloader` member of the stats answer (items_api.go:283-315, files/children.go:44), the
kept one traced to the query and the declaration; take over that on a public repository the reader is every anonymous caller
(with the open point whether an anonymous download stores a name) and the CI project form of the name.

- **Severity / CWE:** Low / CWE-359
- **Status:** Confirmed (declaration `action: read` with the path, handler and `files.Service.Stats` read;
  the specification asks for exactly this). Not verified: whether an anonymous download stores a name, and
  whether the UI shows the field to anonymous readers.
- **Module:** Management API handlers, files a to m
- **Location:** `internal/api/v1/items_api.go:302` (the stats answer, `lastDownloader`),
  `internal/files/children.go:44` (`Service.Stats`), `internal/items/read.go:183`
- **Description:** `GET …/repositories/{repoKey}/stats?path=` answers `downloads`, `lastDownloadAt` and
  `lastDownloader`, the name of the principal of the latest download (a user's name or a CI project such
  as `ci:<group>/<project>`), to every caller who may read the file. On a public repository that is every
  anonymous caller; on an internal one every signed-in user. The specification
  (`docs/spec/storage.md`, the statistics of R-STOR, "Permission: `read`") states it so, and no page of
  `docs/security` names it.
- **Trigger condition:** any reader of the file, anonymous for a public repository; no configuration.
- **Impact:** a reader learns who (which account, which CI project) fetched a file last and when: account
  names for password guessing, and a view of another party's use of an artifact. Personal data leaves the
  circle of the repository's managers.
- **Fix recommendation:** answer `lastDownloader` only to a caller who holds `manage` on the repository (or
  `content:metadata-read`), and `null` to every other reader; keep the counts for all readers.
- **Regression test:** unit test in `internal/api/v1`: stats of a file read by a plain reader hold
  `lastDownloader: null`, read by a manager the name.
- **Dependencies:** none (specified behaviour; the specification changes with the fix)

</details>

<a id="sr-142"></a>

### SR-142: The orphan sweep aborts multipart uploads at keys outside Quader's layout

- **Severity / CWE:** Low / CWE-283
- **Status:** Confirmed (the path from the task to `AbortMultipart` was read whole; which other software an
  operator puts into the same bucket, and what a given store answers to a listing of uploads with an empty
  prefix, were not verified against a store)
- **Fixed:** 2026-12-25, by the same change as SR-133 (package SRL-STORE-1; R-STOR-026, Q-STOR-1342). The sweep aborts
  unfinished uploads below Quader's own folders only, and counts and logs the others. A unit test holds it.
- **Module:** Stored content and file serving
- **Location:** `internal/blob/sweep.go:811-846` (`abortUploads`), called by `staging` at
  `internal/blob/sweep.go:767-770`, reached from `connection` at `internal/blob/sweep.go:349`;
  the listing is `internal/blob/s3/client.go:457-479` (`ListMultipart`);
  `internal/config/storage.go:429` (`MultipartMaxAge`, default 24h);
  `internal/config/storage_connections.go:190-212` (the prefix check)
- **Description:** For objects the sweep is careful: `foreign` (`sweep.go:378-413`) and `foreignKey`
  (`sweep.go:427-432`) count and log every key outside the families of R-STOR-059 and delete none
  ("a key outside quader's layout is left alone"; `docs/spec/storage.md:3726-3727`: "reported ... and never
  deleted"). For multipart uploads there is no such filter. `abortUploads` lists every upload below
  `<prefix>/`, or of the whole bucket when the connection has no prefix, and aborts each one initiated before
  `now - storage.orphans.multipart_max_age`, whatever its key. The only test is the age. An upload at a key
  that is not below `sha256/` (or `keyed/`), `_uploads/`, `_journal/` or `_probe/` is not Quader's, and is
  aborted all the same. The spec states the reach ("aborts multipart uploads below each connection's
  `<prefix>/`", `docs/spec/storage.md:3728`), but no page says that a foreign upload is lost, and it
  contradicts the sentence two lines above it. The marker check (`foreignMarker`, `sweep.go:360-374`) does
  not help: it reads the connection's own marker only. The configuration refuses nested or equal prefixes
  only among the connections of one installation.
- **Trigger condition:** An operator lets a connection share its bucket with other software, or with a
  second installation whose prefix lies below this one's (an empty prefix here covers every key), and a
  foreign multipart upload is older than `multipart_max_age` when the task `orphan-sweep` reaches the
  connection's staging step. No client input is involved; the task is scheduled or started by a system
  administrator.
- **Impact:** A long-running foreign upload (a backup tool's large object, another installation's upload
  session with a longer `session_max_age` than this installation's `multipart_max_age`) is aborted; its
  parts are gone and its completion fails. No content of Quader is affected. Integrity and availability of
  data that is not Quader's, in a layout the operator chose.
- **Fix recommendation:** Abort an upload only when its key lies in one of the connection's families
  (`blobFamily(conn)`, `<prefix>/_uploads/`, `<prefix>/_journal/`, `<prefix>/_probe/`); count every other
  upload in `foreignKeys` and log it as the objects are. State in `docs/spec/storage.md` (R-STOR-026) and in
  `docs/security/object-store-connections.md` that a connection's prefix is Quader's alone, or that foreign
  uploads are left.
- **Regression test:** Package `internal/blob`, with the in-memory store of `blobtest`: one upload older
  than the cutoff at `<prefix>/other/file` and one at `<prefix>/sha256/ab/cd/<digest>`; after the sweep the
  first is still listed and `foreignKeys` is 1, the second is aborted. Two uploads of a few bytes,
  milliseconds.
- **Dependencies:** R-STOR-026, R-STOR-059, Q-STOR-263; H-1260 (a hidden marker of a second installation)
  is the neighbouring documented gap for objects; none of the earlier findings

<a id="sr-143"></a>

### SR-143: The usage buffer's key bound does not hold across failed flushes

- **Severity / CWE:** Low / CWE-770
- **Status:** Suspicion (the merge after a failed flush was read and exceeds the bound by the code alone; not
  verified: whether requests are still charged while PostgreSQL does not answer, how long a failing write
  keeps the window open, and how many distinct keys a caller can produce in that window)
- **Fixed:** 2026-12-25, by the same change as SR-133 (package SRL-STORE-1; R-LIM-028, Q-LIM-780). A batch that comes back from
  a failed flush obeys the buffer's bound; what does not fit is counted in the overflow row, so no count is lost. A unit test
  holds it. While a flush runs, the buffer can hold up to twice its bound.
- **Module:** Stored content and file serving
- **Location:** `internal/limits/usage/buffer.go:271` (`Buffer.Flush`, the merge of `rest` into `b.rows` and
  `b.events` after `writePart` failed), `:153` (`Buffer.Add`, the check `len(b.rows) >= b.o.MaxKeys`),
  `:204` (the flush loop's context);
  `internal/config/limits.go:29` (`max_buffered_keys`, default 100000)
- **Description:** `Add` holds the bound: once the map has `MaxKeys` keys, a new key is merged into the
  overflow row. `Flush` takes the whole map out and leaves an empty one, so while the write runs `Add`
  accepts up to `MaxKeys` new keys again. When the write fails with anything but a data error, every key of
  the batch is merged back beside the keys that arrived meanwhile, without the bound. Each failed flush can
  therefore add up to `MaxKeys` keys to what the replica keeps; after k failed flushes the buffer can hold
  about k times `MaxKeys` rows, and the same for the limit events. The flush runs under
  `context.WithoutCancel` with no deadline of its own, so a write that hangs keeps the window open for as
  long as the pool lets it. The spec promises the opposite (`docs/spec/usage-and-limits.md:1563-1566`: "the
  buffer holds at most `limits.usage.max_buffered_keys` keys ... A flood of distinct addresses cannot grow a
  replica's memory without bound").
- **Trigger condition:** PostgreSQL does not take the flush for many intervals (an outage, a failover, a
  full pool), and during the write attempts charges of many distinct keys arrive: distinct anonymous
  addresses (H-1007), or the same subjects in a new five-minute bucket.
- **Impact:** A replica's memory grows for the length of the outage instead of staying at the configured
  bound; at worst the replica is ended for memory and the usage of the outage is lost. Availability only,
  and only together with a database outage.
- **Fix recommendation:** Merge a failed batch back through the same rule as `Add`: a key that is not in the
  map when the map is full goes into its overflow row (`ref = overflow`, no credential), and count it in
  `quader_limits_usage_overflow_total`. Give the flush a deadline below the interval.
- **Regression test:** Package `internal/limits/usage`: a buffer with `MaxKeys: 4` and a runner whose `InTx`
  calls `Add` for four new keys and then fails with a plain error; after three flushes the buffer holds at
  most four keys beside the overflow rows. A few rows, milliseconds.
- **Dependencies:** R-LIM-028; H-1007 and H-1008 are the documented neighbours (many addresses, the keys in
  Valkey); none of the earlier findings

<a id="sr-278"></a>

### SR-278: The test link's curl command quotes the URL without escaping single quotes

- **Severity / CWE:** Info / CWE-116
- **Status:** Suspicion (verified: `ParseAddress` returns `"https://" + u.Host` and Go's `url.Parse`
  accepts a single quote in a host; the command is built by plain concatenation; not verified: whether
  the SDK's presigner refuses such a host before a URL is returned)
- **Fixed:** 2026-12-25, by the same change as SR-133 (a rider of the package SRL-STORE-1; R-STOR-074, Q-STOR-1343). The public
  address of a download link names a DNS name or an IP address, refused with `422` otherwise, at the save and at the test, so
  nothing in the command needs quoting. A unit test holds it.
- **Module:** Stored content and file serving
- **Location:** `internal/downloadlinks/testlink.go:98` (`Links.Test`),
  `internal/downloadlinks/settings.go:149-165` (`ParseAddress`)
- **Description:** The test link answers a ready shell command, `curl -fsS '<url>'`. The URL's host is
  the public address an administrator stored, or sent with the test. The address check requires an
  https origin without user information, path, query or fragment, and a host that is no host of Quader;
  it does not restrict the characters of the host. The query is percent-encoded by the signer, the host
  is not. A host with a single quote ends the quoting of the command.
- **Trigger condition:** An administrator with `settings:write` stores, or passes to the test, a public
  address whose host holds a single quote, and a person pastes the returned command into a shell.
- **Impact:** A command other than the one shown runs on the machine of whoever pastes it. Both ends
  hold the same administrative permission, so this crosses no boundary of the product today.
- **Fix recommendation:** In `ParseAddress`, accept only host names of letters, digits, hyphens and dots
  (or a bracketed IPv6 literal) with an optional numeric port. Build the command with a shell-quoting
  helper that refuses or escapes a single quote.
- **Regression test:** Package `internal/downloadlinks`: `ParseAddress` refuses an origin whose host
  holds a quote, a dollar sign or a parenthesis. Bytes, microseconds.
- **Dependencies:** R-STOR-074; none

<a id="sr-279"></a>

### SR-279: A multipart or sealed write is recorded as verified without a compare against the ingest digest

- **Severity / CWE:** Info / CWE-354
- **Status:** Confirmed in code (no way for a client to reach it was found)
- **Fixed:** 2026-12-25, by the change "a large or encrypted upload whose temporary copy on the server was damaged fails instead
  of being stored" (package SRI-BLOBWRITE-1; R-STOR-006, R-STOR-080, Q-STOR-1380). The pass that takes the checksums also hashes
  the plain bytes, and the sum is compared with the upload before the last part is sent. A difference stores nothing, answers
  `500`, and the log names the digest and the connection. Unit tests hold it. Measured once at 256 MiB: 1.54 s where it had
  taken 1.51 s, encrypted 1.50 s and before 1.47 s. With `payload_checksum: none` nothing is compared, and the copy is recorded
  as not verified.
- **Module:** Stored content and file serving
- **Location:** `internal/blob/transfer.go:131-144` (`putOn`), `:190-292` (`putMultipart`),
  `:296-336` (`uploadPart`, `sendChecksum`); `internal/blob/sealedwrite.go:82-107` (`putSealed`);
  `internal/blob/connections.go:169-174` (`Verifies`)
- **Description:** A single Put sends the SHA-256 the ingest computed, so the store refuses other bytes.
  A multipart write computes each part's checksum by reading the spool file again, and a sealed write
  checks the ciphertext; neither compares what was sent with the ingest digest of the plaintext. The copy
  row is still written with `verified: c.Verifies()`. The spec states the assumption ("The spool does not
  change during the request", `docs/spec/storage.md:5834`). If the spool file changes between ingest and
  transfer (a failing disk, another process on the scratch volume), other bytes are stored under the
  blob's digest and marked verified.
- **Trigger condition:** The spool file of an upload above the part size changes after its digest was
  taken and before its parts are sent. No client input does this.
- **Impact:** A damaged object recorded as verified; the scrub or the first verified read finds it.
- **Fix recommendation:** Hash the plaintext again while the parts are read (one more SHA-256 pass over
  bytes already in hand) and compare it with the ingest digest before `CompleteMultipartUpload`.
- **Regression test:** Package `internal/blob`: a spool whose reader returns other bytes on the second
  read; the multipart write must fail and abort the upload. Part size set to kilobytes.
- **Dependencies:** R-STOR-006. First reported as SEC-057.

<a id="sr-280"></a>

### SR-280: A file search's hidden position is sealed for no query, no repository and no caller

- **Severity / CWE:** Info / CWE-200
- **Status:** Confirmed in code (the seal's inputs and the unkeyed cursor); what a caller gains beyond
  its own query's next page was reasoned, not measured
- **Fixed:** 2026-12-25, by the same change as SR-095 (a rider of the package SRL-CURSOR-1; R-API-010, Q-API-2110): the position
  of a search is inside the sealed cursor with its filters and its sort, so it opens in no other search. It is not bound to the
  caller, on purpose: passed on, it is the place to continue the other caller's own list.
- **Module:** Stored content and file serving
- **Location:** `internal/items/search.go:135-136` (`searchSealScope`), `:299` (`page`), `:339-365`
  (`searchStart`); `internal/items/cursor.go:45-88` (`positionMAC`, `openPosition`);
  `internal/meta/postgres/queries/file_search.sql:204-210` (`SearchFilePosition`);
  `internal/api/edge/list.go:185-246` (`fingerprint`, `decodeCursor`)
- **Description:** A page that ends at the scan limit on a row the caller may not see carries that
  row's id, sealed with an HMAC. A folder's listing seals it over the repository, the folder and the
  id. The search seals every position over repository 0 and one constant scope. The outer cursor is
  base64 JSON with a fingerprint of the filters and the sort that a client computes itself. A sealed
  position from one search therefore opens in any other search: another sort, other filters, another
  step, another caller. `SearchFilePosition` then reads the hidden row's folded name and modification
  time by its id alone and the page continues after them.
- **Trigger condition:** A caller who reads a repository in part gets a hidden position (a search that
  scans 10,000 rows it mostly may not see), then sends it with `sort=modifiedAt` and with
  `sort=-modifiedAt`.
- **Impact:** The modification time of a file the caller may not see, bracketed between two visible
  files, besides the place in the name order that the original query gives anyway. No name, path or
  content.
- **Fix recommendation:** Seal a search's position over the cursor's fingerprint (sort, direction,
  filters, step) and the caller's subject, so it opens only in the query that made it.
- **Regression test:** Package `internal/items`: a position sealed for one `SearchQuery` must answer
  `invalid_cursor` in a query with another sort. No bytes, microseconds.
- **Dependencies:** R-STOR-017, Q-STOR-62, R-API-028

<a id="sr-281"></a>

### SR-281: A folder above more than 200 files of withheld versions is shown to a reader

- **Severity / CWE:** Info / CWE-200
- **Status:** Suspicion (verified: `hides` answers "shown" when the probe's page has a next cursor; not
  verified: which format leaves a folder outside every package with more than 200 withheld files)
- **Fixed:** 2026-12-23, with SR-013, by the change "the raw files and the file browser hide what an endpoint's rules or a
  global name claim hide from a package client" (package SRF-FILES-1): a folder that holds only files withheld for an undecided
  request is no longer listed when it holds more than 200 of them.
- **Module:** Stored content and file serving
- **Location:** `internal/files/examined.go:21-23` (`folderProbe`), `:47-78` (`hides`)
- **Description:** A folder that the format places in no package and that lies above a withheld file is
  hidden only when every file below it is withheld. The check reads at most 200 files below the folder;
  `page.Next != ""` returns "not hidden". A folder that exists only because examinations stored files
  below it is then listed, although each file in it is withheld. The comment states the assumption ("an
  examination stores a version's files, not that many").
- **Trigger condition:** A remote of a format with folders above its packages (a Maven group path) in
  which open examinations stored more than 200 files below one such folder; a reader lists its parent.
- **Impact:** The folder's name tells the reader that the upstream holds something below it.
- **Fix recommendation:** Treat a probe that did not end as hidden when every row it read was withheld,
  or ask the store for one file below the folder that is outside the withheld paths.
- **Regression test:** Package `internal/files`: `hides` with `folderProbe` lowered to 2 and three
  withheld files below a folder must answer hidden. Bytes, milliseconds.
- **Dependencies:** Q-CUR-283, H-3701; shares its subject with
  [SR-139](#sr-139)

Reported here as well and kept with another module's finding of the same flaw: "The dedup keys of the copy, restore and delete
jobs omit the options and the caller" in [SR-177](module-16-sql-coordination-deployment-secrets.md#sr-177); "A trash-can request
by entry id names a repository the caller cannot see" in [SR-185](module-16-sql-coordination-deployment-secrets.md#sr-185); "The
cleanup run's CSV report writes client-chosen names without the formula guard" in
[SR-080](module-04-management-api-a-to-m.md#sr-080); "A repository's rule list shows instance-wide cleanup rules with their
selectors and counters" in [SR-088](module-04-management-api-a-to-m.md#sr-088).

## Documented gaps the review met again

Gaps the project has already written down (an `H-` id, a decision), met again in the code. They are not findings.

| Documented as | What | Severity | Where |
|---|---|---|---|
| H-1300 (`docs/security/stored-content-format.md`) | A ranged read of a sealed object authenticates its window only; damage outside is seen by a whole read or the scrub | Low | `internal/blob/sealedread.go:73` (`readSealed`), `internal/blob/blobcrypt/read.go` |
| H-1301 (`docs/security/stored-content-format.md`) | A holder of a storage key writes objects that authenticate | Low | `internal/blob/blobcrypt/record.go` (wrap), `internal/blob/keys/holder.go` |
| H-1302 (`docs/security/stored-content-format.md`) | The commitment binds the record to a data key, not the body to the record | Low | `internal/blob/blobcrypt/record.go` |
| H-1304, H-1309 (`docs/security/stored-content-keys.md`) | Every replica with the key ring opens every encrypted blob; keys stay in memory for the process's life | Medium | `internal/blob/keys/holder.go` |
| H-1311, H-1374 (`docs/security/stored-content-keys.md`) | A leaked data key of one blob, or one handed to a Bastion, has no answer short of a new connection | Low | `internal/downloadlinks/handover.go`, `internal/blob/datakey.go` |
| H-1312, H-1315 (`docs/security/stored-content-visibility.md`) | Stored size gives the plaintext size; without keyed names a lister confirms known files by digest | Low | `internal/blob/blobcrypt/size.go`, `internal/blob/key.go` |
| H-1316, H-1317 (`docs/security/stored-content-visibility.md`) | Journal, marker and probes are plain on an encrypted connection; a plain connection beside it keeps content in the clear | Low | `internal/blob/sealedonly.go`, `internal/blob/sealedread.go:47` (`readPlain`) |
| H-11 (`docs/spec/storage.md`) | Object-store principals bypass authorization; ranged reads of a plain connection and reads with `storage.download.verify: false` deliver unverified bytes | Medium | `internal/blob/download.go` (`verifyReader`), `internal/blob/sealedread.go:47` |
| H-13, H-552 (`docs/spec/storage.md`) | Deduplication shows through upload timing that content exists, also across projects | Low | `internal/blob/commit.go`, `internal/blob/spool.go` |
| H-3613 (`docs/security/file-transfer.md`) | A deploy by checksum answers unknown content faster than content only others may read | Low | `internal/files/deploy_checksum.go` |
| H-209 (`docs/security/file-transfer.md`) | A holder of `deploy` without `read` learns whether a file exists | Low | `internal/files/deploy.go` |
| H-14 (`docs/spec/storage.md`) | One principal holds its share of every replica's spool, several together the whole | Low | `internal/blob/spool.go` (budget and share) |
| H-156 (`docs/security/file-transfer.md`) | A quota is opt-in; admission reserves nothing, so bodies in flight overshoot it; staged session bytes and cache fills are not refused. Seen in code: parallel uploads with a declared length each pass too | Low | `internal/quota/quota.go:114-132` (`Admit`), `internal/files/deploy.go:222` |
| H-2422 (`docs/security/object-store-connections.md`) | The capacity the guard measures against is the operator's statement | Info | `internal/quota/capacity.go:73-105` |
| H-2487, H-2488 (`docs/security/file-links.md`) | A file link is a bearer credential without expiry; an ingress log keeps it in the clear | Medium | `internal/filelinks/filelinks.go`, `internal/files/links.go` |
| H-2489, H-2490 (`docs/security/file-links.md`) | Timing of a refusal tells a link's holder the file is held; the failed-credential timeout refuses an unused link | Low | `internal/filelinks/uses.go`, `internal/filelinks/pg.go` |
| H-2877 (`docs/security/file-links.md`) | A link opens every later version written in place at its path while its creator may deploy | Low | `internal/filelinks/pg.go`, `internal/items/delete.go:358` |
| H-12, H-1275 (`docs/security/download-links.md`) | A signed link is a bearer that outlives a change of what the caller may receive, for its life (10 to 3600 s) | Low | `internal/downloadlinks/links.go:298-340` (`Sign`) |
| H-1277 (`docs/security/download-links.md`) | A link's bytes are checked by the client alone | Low | `internal/formathost/download_links.go:32` |
| H-1279, H-1350 (`docs/security/download-links.md`) | A link's answer lacks nosniff, the sandbox CSP and CORP; a store that stops honouring overrides serves links without them for up to an hour | Low | `internal/downloadlinks/links.go:323`, `internal/blob/linkcheck.go` |
| H-1281 (`docs/security/download-links.md`) | A link names the store's address, bucket, object key (the digest without keyed names) and the signing key's ID | Low | `internal/blob/s3/client.go:482-530` (`Presign`) |
| H-1354 (`docs/security/download-links.md`) | A test link's probe outlives its minute when the replica stops | Info | `internal/downloadlinks/testlink.go:97` |
| H-1265, H-1252 (`docs/security/object-store-connections.md`) | The orphan sweep adopts an object a store still lists after its delete; an adopted object counts as present before it is read | Low | `internal/blob/sweep.go:613-670` (`adopt`, `adoptRow`) |
| H-1450, H-1451 (`docs/security/stored-content-keys.md`) | The offline tool opens every key of the export on the operator's machine; a killed get leaves plaintext in a temporary file | Low | `internal/blob/offline/pull.go` |
| H-3508 (`docs/security/file-transfer.md`) | A deleted file stays stored until the trash can's retention passed | Low | `internal/items/delete.go`, `internal/files/trash.go` |
| H-3742 (`docs/spec/storage.md`) | A copy job's fetches through a remote are charged to no budget key | Low | `internal/files/copy.go:430-470` (`fetchUnits`) |
| H-1005 (`docs/spec/usage-and-limits.md:4229`) | Counters lost in a Valkey outage or failover give a subject up to one more window of every budget | Low | `internal/limits/engine.go` (fallback to the replica's share) |
| H-1006 (`docs/spec/usage-and-limits.md:4236`) | A download admitted before its budget was used up runs to its end | Low | `internal/limits/engine.go` (`Admit`, leases) |
| H-1007 (`docs/spec/usage-and-limits.md:4242`) | Many addresses are many anonymous budgets | Low | `internal/limits/subject.go` |
| H-1008 (`docs/spec/usage-and-limits.md:4249`) | The limits' keys in Valkey grow with the addresses that call and can evict other keys | Low | `internal/limits/store/names.go`, `internal/limits/index.go:230-256` |
| H-2581 (`docs/security/permissions.md:590`) | A cleanup rule keeps removing after its author lost `delete` | Low | `internal/cleanup/run.go` (removals as `system:cleanup`) |
| H-2578 (`docs/spec/storage.md:15749`) | An instance-wide cleanup rule reaches a repository created again under an included name | Low | `internal/cleanup/service.go:188-219` (`reaches`) |
| H-2830 (`docs/spec/storage.md:15773`) | A project's Owner chooses a repository's property sets only among those it already has; the instance list needs `repositories:read-config` | Info | `internal/properties/sets/sets.go` (`AssignRepository`) |
| H-13, H-552 (`docs/spec/storage.md:15714,15739`) | Deduplication shows through upload timing; the documented signal is the timing only, see the `bytesFreed` finding | Low | `internal/blob/commit.go` |
| H-4704 (`docs/spec/storage.md:15830`) | A file stored again after its deletion stays in the trash can after a restore | Low | `internal/items/restore.go` |
| H-1372 (named in `internal/blob/keys/destroy.go:147`) | After a key destruction PostgreSQL keeps the sealed values in old row versions, the write-ahead log and archives until they turn over | Low | `internal/blob/keys/destroy.go:147-148` |
| H-3701 (`docs/security/remote-curation.md:512`) | An asker learns of its examination through three kept channels (usage, `malware_found`, `sort=grade`); the suggestions and the folder probe above are not among them | Low | `internal/packages/view/suggest.go`, `internal/files/examined.go` |
| H-23 (`docs/spec/authorization.md`) | Allowed downloads are not attributable unless `reads: all` or `record_downloads` is set; the ranged read above escapes the second also when it is set | Low | `internal/api/edge/content.go:169` |
| H-1316 (`docs/security/stored-content-visibility.md`) | The marker `_connection` and the probes are plain objects; a writer of the bucket who names another incarnation in the marker fences every replica (no write, no delete, not ready) | Low | `internal/blob/fence.go` (`MarkerWatch.Tick`, `Fence.refuse`) |
| H-11 (`docs/spec/storage.md`) | A ranged read is delivered as stored; the hook's and the format's ranged reads of committed content go the same way | Low | `internal/items/content.go:69-85` (`rangedBlob.ReadAt`), `internal/items/read.go:147-162` |
| H-2422 (`docs/security/object-store-connections.md`) | The capacity guard measures against the operator's statement; its refusal tells an uploader the installation's stored bytes and capacity | Info | `internal/quota/capacity.go:245-258` (`CapacityExceeded`) |
| H-1008 (`docs/spec/usage-and-limits.md`) | A charge per active request is kept in the replica's buffer until its flush | Low | `internal/limits/charge.go`, `flush.go:92-185` |
| H-1252 (`docs/security/object-store-connections.md:103`) | A server-side copy of the reconciliation counts as present before it is read; only a streamed copy is hashed on the way | Low | `internal/blob/reconcile/copy.go:154-187` |
| H-1257 (`docs/security/object-store-connections.md:183`) | A holder of a connection's credential who rewrites the marker keeps replicas from starting; the same marker makes the orphan sweep leave the connection (`foreign_marker`) | Low | `internal/blob/sweep.go:360-374` (`foreignMarker`) |
| H-1260 (`docs/security/object-store-connections.md:154`) | A store that applies an overwrite late can hide a second installation's marker; the sweep then treats the other installation's objects as orphans. The multipart finding above needs no hidden marker | Low | `internal/blob/sweep.go:360-374`, `internal/blob/startcheck.go` (`ReadMarker`) |
| H-2830 (`docs/spec/storage.md:15773`) | A project's Owner chooses among the property sets the repository already has. Seen in code: the assignment accepts any set name and answers an unknown one differently, see Notes | Info | `internal/properties/sets/sets.go` (`AssignRepository`) |
| H-1005 (`docs/spec/usage-and-limits.md:4229`) | Leases a replica could not send in a Valkey outage are dropped, bounded by `kv.MaxFallbackBuckets` | Low | `internal/limits/engine.go:750-1126` (`giveBack`, the unsent leases) |
| H-3508 (`docs/security/file-transfer.md`) | A deleted file stays stored until the trash can's retention passed; the purge reads the setting in the removing transaction | Low | `internal/items/trash.go` |
| H-11 (`docs/spec/storage.md`) | A repair and a streamed reconciliation copy hash their source; a ranged read of a plain connection is still delivered as stored | Low | `internal/blob/scrub/repair.go`, `internal/blob/reconcile/copy.go` |

## Checked and found sound

| Defence | Where |
|---|---|
| Every segment is AES-256-GCM with its index and a mark in the AAD: reordering, truncation, a swapped final segment and a tail taken for data fail the tag | `internal/blob/blobcrypt/format.go`, `read.go`, `seal.go` |
| A segment's plaintext is released only after its tag passed; the last segment is held back until the final segment's length and SHA-256 matched | `internal/blob/blobcrypt/read.go` |
| The record is opened (format, key ID, wrap, commitment, digest, size) before the first byte is read; compares are constant time | `internal/blob/blobcrypt/record.go`, `internal/blob/sealedread.go:73-130` |
| The wrap binds data key, plaintext digest and length under the storage key with the key ID in the AAD; an object moved to another blob's key fails | `internal/blob/blobcrypt/record.go`, `internal/blob/datakey.go` |
| A fresh data key and a fresh 32-byte nonce seed per write; per request for upload sessions; tails under a separately derived key | `internal/blob/sealedwrite.go:44-48`, `internal/blob/sealedstream.go:69-73`, `internal/uploads/sealed.go:104` |
| Format bounds: at most 4 TiB plaintext and 2^31 segments per key; an unwrapped size outside the format is refused | `internal/blob/blobcrypt/size.go`, `record.go` |
| A plain read refuses an object that carries a record; an encrypted connection refuses plaintext writes and copies to blob keys | `internal/blob/sealedread.go:47-68`, `internal/blob/sealedonly.go` |
| `Connection.Read` (record opened without the blob's digest) has no production caller; every reader goes through `ReadBlob` with the wanted digest and size | `internal/blob/sealedread.go`, callers in `download.go`, `staged.go`, `scrub/`, `reconcile/copy.go` |
| Object keys are built from the SHA-256 (or its HMAC) only; `ParseKey` and `isKeyedName` accept the exact layout and nothing else | `internal/blob/key.go`, `internal/blob/blobcrypt/name.go`, `internal/blob/sweep_sealed.go:31-44` |
| Storage key IDs name connection, kind and generation; lookup is per connection; a destroyed key is refused; a draw over a used location is refused | `internal/blob/keys/holder.go`, `ids.go`, `draw.go`, `generation.go` |
| Key export holds sealed rows only and is recorded and audited in its transaction; import checks every row against its ID, opens each with the ring, compares in constant time, never revives a destroyed connection; file bounded to 4 MiB, unknown members refused | `internal/blob/keys/export.go` |
| Spool: directory 0700, files 0600 with `O_EXCL`, random names, foreign entries refused at start, budget and per-uploader share, length and digest checked | `internal/blob/spool.go`, `spool_unix.go`, `spool_segment.go` |
| Whole reads of a plain connection are verified with a hold-back, nothing is released past the declared size; small files are checked whole before the first byte | `internal/blob/download.go` |
| Collection claims under the row lock, re-checks references, honours the backup hold and the hand-over deadline | `internal/blob/gc.go:362-700` |
| The orphan sweep leaves a location whose marker names another connection, installation or incarnation; deletes only objects older than a minimum age above twice the commit deadline, through a claim row; keys outside the layout are counted and left | `internal/blob/sweep.go:144-160`, `:360-432`, `:504-560`, `:679-706`, `sweep_sealed.go` |
| Offline tool: strict name layout with `filepath.IsLocal`, files 0600 `O_EXCL`, directories 0700, bounded reads | `internal/blob/offline/pull.go`, `names.go`, `source.go` |
| S3 client: endpoint https unless `allow_insecure_endpoint`; a CA file replaces the trust store; credentials read from files and never logged; presign signs the response overrides | `internal/blob/s3/client.go`, `credentials.go` |
| File links: 256 random bits, SHA-256 at rest, sealed copy dropped on revoke, revoked in the transaction that removes or trashes the file, journal replay only revokes, throttle before the lookup | `internal/filelinks/filelinks.go`, `pg.go`, `uses.go`, `journal.go`, `internal/items/delete.go:358` |
| Link creation needs the `deploy` decision before the repository or the file is looked up; local, non-OCI only; the public-level restriction is read in the insert transaction | `internal/files/links.go`, `internal/filelinks/pg.go` |
| Download links: https origin only, no user information, path, query or fragment; the host rule covers the bucket-prefixed host and the request's host; a range, a Bastion, a gate not decided and a small file stream instead | `internal/downloadlinks/settings.go`, `hosts.go`, `links.go`, `internal/formathost/download_links.go:32-66` |
| Handover: the data key leaves only after the signature check, is cleared on every path, is never logged, and the audit row commits before the answer | `internal/downloadlinks/handover.go` |
| Deploy by checksum links only content of a file the caller may list and download now, with one answer for every miss | `internal/files/deploy_checksum.go` |
| An identical re-upload changes neither content nor media type; an overwrite needs `overwrite`, decided again after the body on a fresh index | `internal/files/deploy.go`, `internal/items/commit.go:380-600` |
| Delete decides every item of the subtree; the job decides each batch again on the subject's current standing | `internal/files/delete.go` |
| Copy and move: `read` (move: `delete`) on every source item, `deploy`, patterns and quota on every target path, `overwrite` per path, the shadowing check for a format with claims (fails closed without the seam); the job plans and decides again per batch | `internal/files/copy.go` |
| Listing and search decide every row and hit on the caller's index and apply the remote's withheld set; a hidden folder answers 404 | `internal/files/children.go`, `search.go` |
| Trash routes decide per path as for a live item (decision points read, bodies skimmed) | `internal/files/trash.go:183-365` |
| Properties: one key and value rule for header, matrix parameters and merge patch; reserved namespaces refused; 1000 values per item, 100k items recursive; `annotate` needed for a deploy with properties | `internal/properties/*.go`, `internal/items/properties.go`, `internal/files/deploy.go:356` |
| Quota arithmetic: `over` cannot overflow (`limit-used` only when `used < limit`), a quota below 1 MiB is refused, a change is audited in its transaction with an ETag | `internal/quota/quota.go:177-182`, `project.go:61-99` |
| The content-type table for names holds no type a browser renders | `internal/items/content_types.go` |
| README rendering: allowlist sanitizer after goldmark, own-origin images dropped, external images replaced by links, `rel` on external links, size and time bounds | `internal/packages/readme/render.go` |
| The search glob reaches the database with every literal as a `\u` escape and the LIKE pattern escaped (outside the module, read for the sink) | `internal/api/v1/search_items_api.go:235-290`, `internal/items/search.go:76` |
| Cleanup rule input: key by a fixed expression, bounds on patterns, selectors and days, patterns compiled by the repository's admission rule, a minimum interval for a schedule | `internal/cleanup/validate.go` |
| A cleanup rule cannot remove outside its repository: every removal goes through `RemoveIn` with the repository and the paths, after the selection was evaluated again under the package's row lock; the latest, protected and kept versions are never selected | `internal/cleanup/run.go`, `select.go` |
| A run of a repository's rule needs `manage` (and `delete` to write) on it; any other run needs the admin role, else 404; keeping a marked item needs the `delete` decision with the hidden-repository answer | `internal/api/v1/cleanup_api.go:75-91,830-856`, `internal/cleanup/marks.go` |
| A preview is validated as a create and bounded | `internal/cleanup/draft.go` |
| Restore: every statement is scoped by the repository id of the unit; `deploy` and `delete` on every path, then patterns, quota and the shadowing check; an occupant is trashed, not dropped; the job decides each batch again | `internal/files/trash.go:272-420`, `internal/items/restore.go` |
| The purge of the trash can is the collection run's or the admin's; a failure's reason is cut to 1000 characters and cleaned before it is stored | `internal/items/purge.go` |
| Item properties: a read is decided by `read`, a write by `annotate` per item inside the store's transaction; a virtual repository is read only and its member is decided through the virtual with the withheld set | `internal/files/properties.go` |
| Checksum sidecars: `deploy` on the file and the path, a body of at most 4096 bytes, decided again after the body | `internal/files/sidecars.go` |
| The merged listing of a virtual repository decides every row on the virtual and on the member; the member cursor is sealed | `internal/files/children_merged.go` |
| Transfer: failover between connections keeps the checksum of the single Put; a failed multipart is aborted; the size and the key id of the stored object are confirmed by a Head | `internal/blob/transfer.go` |
| Key destruction: one transaction that locks the key rows and the connection's row, refuses a configured, drained-not-retired or detached connection and every holder (replicas, copies, queue, sessions, backups), binds the confirmation to the installation and the live key ids, compares it in constant time, and opens no key | `internal/blob/keys/destroy.go`, `rows.go:163-254` |
| The proxy credential of the object store is read from a file, held as a secret type that does not print, refused when malformed or multi-line | `internal/blob/s3/proxy_credentials.go` |
| Server-side copy: the copy source is percent-encoded per segment, the encryption settings of every write apply, a failed multipart copy is aborted, each request has a deadline from its size | `internal/blob/s3/copy.go` |
| The limits' subject comes from the authenticated caller only; an anonymous caller is its address or its /64; the budget key keeps subject kinds apart by prefix | `internal/limits/subject.go`, `store/names.go`, `index.go:230-256` |
| The limit check takes once and marks a block; `Admit` reads the windows and then the lease | `internal/limits/engine.go:196-755` |
| Package views: a repository is read whole, by a compiled row filter with the repository's patterns, or row by row through the decision point; the withheld set of an examination is added to the filter for a caller who does not decide the remote; a too broad scope is refused | `internal/packages/view/service.go:238-401` |
| A version page gives wiki content only with the wiki decision of the repository it was read from, content read from a file only when the caller may read that file and a download of it would be served now, and borrows from another copy only inside the caller's scope and with that copy's wiki decision | `internal/packages/view/service.go:1908-2269`, `internal/api/v1/packages_api.go:745-759` |
| The file list of a version (paths, sizes, digests) goes to who reads the version; a path pattern inside a package is refused at the save (Q-AUTHZ-255), so no grant hides one file of a readable version | `internal/packages/view/service.go:2000-2008`, `docs/security/permissions.md:51` |
| The describe task reads stored rows and queues bounded jobs; it parses nothing of an upstream | `internal/packages/remotedescribe/remotedescribe.go` |
| The download-link switch: optimistic revision, audit in the transaction, the replay only switches off | `internal/downloadlinks/store.go` |
| Range and If-Range: one range, bounds checked against the size, a suffix range clamped, several ranges and bad syntax answer the whole file, 416 for a start past the end; Content-Length always set | `internal/api/edge/conditional.go:96-140`, `content.go:82-171` |
| Every answer that carries a file goes through the content writer: nosniff, sandbox CSP, CORP and `attachment` with an RFC 8187 name are set again at the status line, so a handler cannot drop them | `internal/httpserver/content/content.go`, `internal/api/edge/content.go:90-96` |
| A deploy's Content-Type is stored only when it parses as a media type, at most 255 bytes, without CR, LF or NUL, in normalised form | `internal/api/rawfiles/handler.go:633-660` (`mediaType`) |
| The directory index escapes every name and link, percent-encodes each segment behind `./`, and is served with `default-src 'none'` | `internal/api/rawfiles/index.go` |
| The link route masks the secret in every problem, sets no-store, no-referrer and noindex first, answers one 404 for every refusal, compares the item id, and decides as the link subject with all gates | `internal/api/rawfiles/link.go` |
| The content routes of the UI answer only a request the session cookie authenticated and bound an upload before the body is read | `internal/api/rawfiles/content.go` |
| A listing's hidden position is an HMAC-SHA-256 (16 bytes) over repository, folder and id under a key the ring derives; a path cursor with a NUL is refused; the opened row must lie below the folder | `internal/items/cursor.go`, `children.go:179-209` |
| The search statements take every filter as a bound value; the page decides each row of a partly read repository and bounds its scan | `internal/items/search.go:201-282,378-407,455-543` |
| The row filter is one JSON value evaluated by `row_readable` and `readable_packages`: a repository it does not name reads nothing, compares are bytewise, the Go evaluator mirrors it; withheld names and versions are quoted before they become expressions | `internal/meta/postgres/migrations/00193_row_readable.sql`, `internal/rowfilter/rowfilter.go`, `internal/packages/view/service.go:360-381` |
| The package list, a package, its versions, dependents and newest versions pass the scope's `whole`, `rows` and `readable` to every statement; wiki matches are kept only with the wiki decision | `internal/packages/view/service.go:572-869,1056-1104`, `dependents.go`, `newest.go` |
| A README rendering runs in a bounded number of slots under a time limit, joins a flight per input digest, recovers a panic, and refuses the three quadratic shapes before goldmark sees them | `internal/packages/readme/work.go`, `shape.go` |
| A checksum file before its file is kept per uploader and bounded; a digest that differs refuses the commit; the declaration locks the file's row | `internal/items/sidecars.go` |
| Generated items are published only to a local or virtual repository, with bounded file counts and distinct paths; a removal takes generated items only | `internal/items/publish.go`, `publish_virtual.go` |
| A commit stores the upstream address without user information and foreign query values; a linked commit needs a live blob under the row's share lock and answers 404 otherwise | `internal/items/commit.go:192-366`, `internal/blob/commit.go:224-322` |
| The journal's replay treats an entry as a claim: bounded files and path length, hex digests, UUIDs, only a local repository, files matched by path and digest in the restored database, nothing deleted | `internal/items/journal.go:393-600`, `journal_links.go` |
| The offline tool's key export: 4 MiB bound, unknown members refused, every row checked against its id, kind and state, each key opened with the ring before anything is read, keys destroyed on close | `internal/blob/offline/keys.go` |
| The offline read: the record is opened before a byte of the body, a plain object only where no record is expected, the name checked against the wrap's digest, output through a 0600 temporary file and a link that never replaces | `internal/blob/offline/read.go` |
| The link check fetches its own probe with the store's client and puts no link into an error or a log | `internal/blob/linkcheck.go` |
| Cached-tag cleanup removes a manifest or blob only when no remaining tag, stored manifest or kept item of the same name reaches it, through `RemoveIn` of the one repository | `internal/cleanup/cachedtags.go` |
| A cleanup run does not judge "not downloaded" where a Bastion's reports are overdue | `internal/cleanup/served.go` |
| The reseal of file links locks its rows per batch and leaves a link it cannot open | `internal/filelinks/reseal.go` |
| The released copies' deletes are claimed like an orphan and end without a delete when the content is live again | `internal/blob/gc_released.go:1-140` |
| Capacity levels: 1 to 100, warn below limit, declared values refused, audited in the transaction; the percent arithmetic cannot overflow | `internal/quota/capacity.go:150-258` |
| `workmem` and `syncwrite` are leaves of the standard library without input of their own; the flush interval is positive by construction | `internal/workmem/workmem.go`, `internal/syncwrite/syncwrite.go` |
| The journal store bounds an object to 4 MiB and sends a SHA-256 with each write | `internal/blob/s3/journalstore.go` |
| The orphan sweep's objects: a foreign or displaced marker ends the walk before anything is adopted or deleted; keys outside the families are counted and never deleted; staging deletes only below canonical-UUID session prefixes of sessions that are over, unknown or pinned elsewhere, older than `session_max_age`; the deletion pause is honoured before every delete and abort | `internal/blob/sweep.go:280-440, 755-939` (`connection`, `foreignMarker`, `foreign`, `staging`, `canonicalID`, `deleteOlder`) |
| The collection of upload sessions and the collector's deletes use the copy rows' own object keys and a hand-over deadline; a delete is recorded before a copy row goes | `internal/blob/gc_uploads.go`, `internal/blob/gc.go:596-1015` (`recordDeleted`, `removeCopies`, `deleteOn`) |
| A scrub repair hashes its source against the blob's SHA-256 before the write completes and reads the repaired copy back before it counts | `internal/blob/scrub/repair.go` |
| A streamed reconciliation copy is hashed against the blob's digest; a mismatch writes nothing | `internal/blob/reconcile/copy.go:225-300` |
| `restore-versions` removes only delete markers younger than the named time on keys of copies recorded as missing; the version listing is filtered to exactly the key | `internal/blob/restoreversions/restoreversions.go`, `internal/blob/s3/versions.go` |
| The replay of a key destruction skips a configured connection and every entry when no configuration is named; an entry is bounded to 1000 ids, each parsed and bound to the entry's connection; the backup check fails closed on an unknown answer | `internal/blob/keys/replay.go`, `reseal.go`, `backups.go`, `rows.go:1-165` |
| The circuit breaker counts neither a caller's cancellation nor its deadline; 404 and other 4xx reset it; a client cannot open the circuit because bodies are spooled before the store sees them; the fence refuses writes | `internal/blob/guard.go:1-300` |
| `Ingest` bounds the body by the caller's bound plus one byte and refuses beyond; a copy is marked and stamped under the blob's row lock | `internal/blob/store.go:108-202`, `internal/blob/copies.go:225-347` |
| `forget-connection` refuses a connection a live replica has configured, deletes rows only, never an object, retires the id and lets each blob's content state follow from the copies that remain | `internal/blob/record.go:143-305` |
| The S3 error mapping, the object protection calls and the plain put of the Bastion cache send no caller-chosen header or key | `internal/blob/s3/errors.go`, `protection.go`, `plain.go`, `internal/blob/object/objects.go:1-120` |
| A file's answer decides `read` before the lookup, applies the format's admission, the hiding of existence and every gate of a download; the recheck after a body holds | `internal/files/files.go`, `internal/files/download.go` (`Stat`, `Folder`, `noFile`), `internal/files/formats.go` |
| The sidecars (metadata of a file) decide `read` on the file and hide existence as the file does | `internal/files/sidecars.go` |
| The trash can's list decides `deploy`, then `manage` per row, and bounds its scan to eight rounds | `internal/files/trash.go:1-275` |
| Trash and purge rows are scoped by the repository id; the delete job refuses without subject or guard and re-decides per batch; the subtree bounds are `p + "/"` to `p + "0"` | `internal/items/trash.go`, `internal/items/delete.go:1-285, 420-1094`, `internal/items/items.go:205-243` |
| A copy reads its sources again in its transaction bound to the source repository's id, refuses a source whose path changed, replaces a target only with `MayOverwrite`, never a generated one or a folder, and keeps each unit in a savepoint | `internal/items/copy.go:330-470, 541-1050` (`Copy`, `linkUnit`, `lockSources`, `linkCopy`, `copyFolder`, `moveSources`) |
| Every statement of the package view carries the scope (`whole`, `rows`, `readable`, `allowed`, `row_readable`); the eight without take ids or repository lists the scope supplied. This closes round 3's open row for these statements | `internal/meta/postgres/queries/package_view.sql`, `internal/packages/view/service.go:869-1056, 1319-1905`, `internal/packages/view/images.go` |
| A format's writer writes properties only below its own namespace prefix | `internal/packages/writer.go` (`SetProperties`) |
| Dependencies and runtimes a format reads from a foreign package are bounded per version (2000 and 20 rows) and per field before they are stored | `internal/packages/dependents/dependents.go` (`clean`), `internal/packages/runtimes/runtimes.go` (`clean`) |
| Property sets: key syntax, reserved namespaces and bounds are checked on every write; every write is audited in its transaction | `internal/properties/sets/sets.go:100-540` |
| The usage reads take a scope of repository ids and a place from the caller's decision; a project without repositories reads with the id -1; the subject suggestions need `limits:read` or ownership of the named project; the pattern is escaped | `internal/limits/usage/read.go`, `internal/api/v1/usage_api.go:572-614, 1041-1100`, `internal/meta/postgres/queries/limits.sql:180-225` |
| The limits' configuration store audits every write in its transaction and takes a block's id as a UUID only; the compiled index is immutable | `internal/limits/store/store.go`, `internal/limits/index.go:1-230` |
| The engine's decisions for a fetch, the failed-credential charge and the hand-back of leases are bounded and take no caller-chosen key part unescaped | `internal/limits/engine.go:1-200, 750-1126` |
| The usage buffer's sums hold at the bounds of `int64`; a row the store refuses is set aside and audited; the daily cleanup folds under savepoints. The bound of keys is the second finding | `internal/limits/usage/buffer.go`, `internal/limits/usage/cleanup.go` |
| A signed link's content type, disposition and cache control are set by the serve point and signed; a snapshot of a link carries no caller text | `internal/downloadlinks/links.go:285-352`, `internal/downloadlinks/snapshot.go` |
| The cleanup dispatcher starts runs only for stored rules and as the system | `internal/cleanup/dispatch.go` |
| No temporary file, rename or link outside the places earlier rounds read: a search over the whole scope for file-system calls finds only `blob/spool.go`, `blob/s3/credentials.go` and `blob/offline/` | `internal/blob`, `internal/files`, `internal/items`, `internal/limits`, `internal/quota`, `internal/cleanup`, `internal/workmem`, `internal/syncwrite` |
| Every `LIKE` and regular-expression match of the module's statements takes a bound value that is escaped or of a checked alphabet | `internal/meta/postgres/queries/{file_search,package_view,search,limits,limits_usage,blob_copies}.sql` |

## Not reviewed

What was still unread when the last round ended.

| Not read | Why |
|---|---|
| Whether a journal entry is authenticated before `Withhold`, `Lift`, `Stored` and the replay of a key destruction act on it | The reader is `internal/journal`, another module |
| The callers of `files.Service.Hold` (`internal/api/v1/packages_api.go:757`, `internal/formathost/ingest.go:340`): whether each decides `read` first; `Hold` decides nothing itself | Other modules' code |
| Whether an anonymous reader of a public repository reaches the stats route and the repository's property-set list | The authentication stage's, not traced in any round |
| Each format route's use of `ServeItem` (whether one records a download on its own) | The formats' modules |
| Whether requests are still charged to the usage buffer while PostgreSQL does not answer (the second finding's open half) | Needs the request path of the edge, another module |
| `internal/limits/`: `flush.go` from line 200, `pacer.go`, `waitgate.go`, `index.go` from line 257, `background.go`, `figures.go`, `model.go` | Time; internal accounting, counter overflow in Valkey not traced |
| `internal/items/`: `hooks.go`, `copy_report.go`, `journal.go` lines 140-385 and 600-767, `copy.go` lines 1-330 outside `PlanCopy` and 1050-1138, the parts of `restore.go` round 2 does not name | Time |
| `internal/files/trash.go` lines 420-567 and 600-703 (the job's side), `signatures.go`, the parts of `children.go` and `search.go` rounds 1 and 3 do not name | Time |
| `internal/blob/s3/s3target/` (`target.go` from line 200, `blobsink.go`, `target_copy.go`, `target_writer.go`), `internal/blob/s3/idle.go` | Time; the backup target's adapter, only its function list was read |
| `internal/blob/`: `gc.go` lines 1015-1300, `gc_released.go` from line 140, `gcjob.go`, `record.go` lines 1-143, `startcheck.go`, `conformance.go`, `conformance_sealed.go`, `fence.go` from line 200, `usagefold.go`, `sql.go`, `copies.go` lines 1-225, `guard.go` lines 300-426, the bodies of `connections.go` | Time; internal protocol and background tasks, no caller's input |
| `internal/blob/reconcile/` except `copy.go`, `scrub/` except `repair.go`, `verify/`, `history/`, `summary/`, `object/objects.go` lines 120-316 | Time; background tasks and administrator read models |
| `internal/blob/keys/columns.go`, `rows.go` lines 255-364 | Time |
| `internal/packages/`: the bodies of `packages.go`, `upstream_gone.go`, `folds.go`, `restored.go` (function lists read), `dependents/fill.go`, `runtimes/fill.go`; `view/service.go` lines 435-572 and 1104-1319, `order.go` outside `newWalk`, `current.go`, `latest.go`, `newest.go`, `topology.go`, `prerelease.go`, `model.go` | Time; row readers by repository id below the scope round 3 and this round read |
| `internal/cleanup/cleanup.sql` lines 300-520; `internal/quota/watch.go` from line 60, `watch_capacity.go`, `gauge.go`, `fill.go`; `internal/downloadlinks/metrics.go` | Time |
| The prose of `docs/security/stored-content-keys.md` (second half), `stored-content-visibility.md` and `file-transfer.md` beyond the sections round 2 read | Only the gaps' headings were read |

## Notes

**Round 1.**

- No High or Critical flaw was found in what was read. The format's read path was traced whole, from the
  item lookup to the released byte, for whole reads, ranged reads and upload sessions.
- `internal/blob/s3/client.go:364-369` (`Get`): a range of length 0 becomes `bytes=<off>-<off-1>`, which
  is no valid range; a store may ignore it and answer the whole object. No caller read passes a length of
  0 (`readSealed` answers such a window itself, HTTP ranges are never empty). Robustness only.
- The spool holds an upload's plaintext on the replica's scratch volume also for an encrypted connection.
  This is the design (storage.md, "Spool"; the storage page lists what is encrypted, H-2432). It matters
  for a party that reads a pod's disk, not for a provider.
- `docs/security/download-links.md` H-1350 is right for its own case (overrides not honoured: the stored
  type is answered). The inaccuracy is in H-1279 only, see the second finding.
- A search glob of many `**/` groups becomes a long chain of optional groups in a PostgreSQL regular
  expression (`internal/api/v1/search_items_api.go:250-258`, at most 1024 bytes of glob). Whether a
  statement timeout bounds its cost belongs to the API module's review.
- A copy needs `read` on the source only and references the source's blob in the target. Whether a
  download gate of the source follows the content was not verified (see Not covered).
- Round 1 did not open `docs/projektplan/SECURITY_REPORT.md`.

**Round 2.**

- All eight earlier findings of this module hold in today's tree. None was fixed, none is documented as
  an accepted gap in `docs/security` or `docs/spec`.
- Round 1's rows "Copy and move: ..." and "Trash routes decide per path ..." under "Checked and found
  sound" stay true for the decisions they name. The first finding (gates of the source) and the trash
  finding (the refusal's text) are flaws in the same code outside those decisions.
- SEC-055's code is in `internal/formats/ansible` and `internal/formats/helm`, the scope of the formats'
  module; it is kept here because the earlier report filed it under this module.
- The 32 bits of the key destruction's confirmation are enough for what it is: the command needs the
  database and the operator's shell, and the value is printed by the dry run.
- `internal/files/trash.go:567-600`: the restore job's key holds at most 200 characters of the id list,
  so two selections that share their first ids are one job (part of the dedup finding).
- No High or Critical flaw was found in round 2.

**Round 3.**

- Pointers of the earlier report that name this module were followed. The entropy of file-link secrets
  and `internal/downloadlinks` are round 1's rows. The `Ingest().Bound` pointer of the formats' module
  is round 2's finding on Ansible and Helm. Item properties (`patchItemProperties` declares `read`,
  the store decides `annotate` per item) are round 2's sound row.
- The scope's focus names ranges, type, disposition and nosniff. Rounds 1 and 2 left the serving code to
  another module; round 3 read it (`internal/api/edge/content.go`, `conditional.go`,
  `internal/httpserver/content/content.go`, `internal/api/rawfiles/`). It is sound apart from the
  ranged-read finding.
- `internal/packages/view/images.go:342` reads `p.key[0]` of an adapter's sort key without a length
  check. An adapter that answers an empty key would panic the request. No adapter was read for it.
- `internal/blob/s3/journalstore.go:85-126` collects every version of a prefix in memory before it
  answers. The store is the operator's; a large versioned journal prefix costs memory at a replay.
- `internal/cleanup/served.go:45-60` writes a Bastion registration's name into a run's skipped row,
  which a repository's manager reads. The manager's repository is distributed by that registration.
- No High or Critical flaw was found in round 3. Nothing an earlier round called sound was found
  wrong; the suggestions lie beside round 2's row on the package views, as the first finding says.

**Round 4.**

- Reviewed at 304ce25f3f; the commits after 4cbed434e1, which the earlier rounds read, change documents only.
- Nothing an earlier round lists under "Checked and found sound" was found wrong in this round.
- The pointers of `docs/projektplan/SECURITY_REPORT.md` to this module (lines 1832, 1837, 1846: the item
  properties' `annotate`, `internal/downloadlinks` and the file links' entropy, the spool bound of `Ingest`)
  were followed by rounds 1 and 2; `Ingest` was read again here (`internal/blob/store.go:108-202`) and holds.
- `AssignRepository` (`internal/properties/sets/sets.go`, reached by `PUT` with `manage` at
  `internal/api/v1/properties_api.go:367`) accepts any property set's name and answers 422 "no property set
  is named X" for an unknown one. A manager of one repository can so confirm a set's name and assign it,
  after which the list of [SR-135](#sr-135)
  shows that set's repositories too. H-2830 describes only what the UI offers. It widens that finding and is
  fixed with it; no finding of its own.
- Robustness, no finding each: `boundedBody.Read` (`internal/blob/store.go:150-159`) computes
  `max - n + 1`, which overflows only for a bound of the largest `int64` (the operator's configuration);
  `internal/blob/s3/errors.go:82` maps every 404 that is neither `NoSuchBucket` nor `NoSuchUpload` to "object
  not found", so an endpoint that routes wrongly reads as a missing object to the scrub;
  `internal/items/delete.go:122-128` answers `generated_item` for a subtree before the per-item check, after
  the decision on the folder; `internal/blob/reconcile/copy.go:232` allocates the object's size (at most one
  part) for a single-request copy; `ForgetConnection` checks for a live replica in a transaction before the
  ones that delete, so a replica that starts with the connection in between is not seen (an operator's
  command, R-STOR-051).
- `dependents.clean` and `runtimes.clean` bound length and count but keep a NUL character in a name
  (`runtimes.clean` refuses invalid UTF-8, `dependents.clean` does not test it). PostgreSQL refuses both in
  `text`; whether a format's extractor can hand such a name over, and whether the refused write then fails a
  publish or a remote's fill, was not traced (the extractors are the formats' modules).
- The first finding's severity rests on the operator's layout: with a bucket or prefix that is Quader's
  alone, which the manual asks for only for the backup target, nothing foreign is in reach.
