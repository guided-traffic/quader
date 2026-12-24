# Security review · sweep 12: A number from a cursor, a query, a header or a file is used in arithmetic or as an index without a lower and upper bound

Part of the [security review report](../SECURITY_REPORT.md). After the modules were read, the flaw classes their findings share
were named, and one reviewer per class searched the whole tree for further places of the same class, at the code of commit
`4cbed434e1`. Static reading only; nothing was built, run or changed. A finding stands as its reviewer wrote it and was not
checked a second time.

## The flaw class

A caller- or file-chosen integer is checked on one side only (`>= 0`, or a `min(x, len(xs))` that passes a negative value
through) and then used in a slice expression, an addition, a multiplication or a range request. Results found: a panic in a
request handler (negative `skip` of a format's own catalogue cursor, `offset+size` wrapping near the largest int, an unguarded
index after a guarded one), an `int64` sum of declared sizes that wraps under the limit it is compared with, a duration in
seconds multiplied before its bounds are compared, a tar entry end or a zip offset computed from a declared size before it is
compared with the blob's size, a signed number accepted where only digits are meant. Panics are contained by the chain's recover
stage, so each costs a 500 and a stack in the log; for a remote nothing is recorded and every later request repeats it. The
correct sibling bounds both sides before use and saturates sums: `discover.Offset` refuses a negative offset, `pageOf` takes at
least 1, the VS Code gallery query holds its page to 31 bits and its size to 100, the OCI parser's `ContentSize` saturates,
`token/lifetime.go` compares the seconds before multiplying, the main installation's xorb reader refuses `n < 0`.

First seen in: [SR-004](#sr-004), [SR-035](module-14-scanners-processes-format-host.md#sr-035),
[SR-101](module-06-registry-formats-and-uploads.md#sr-101), [SR-105](module-06-registry-formats-and-uploads.md#sr-105),
[SR-170](module-14-scanners-processes-format-host.md#sr-170), [SR-196](module-18-formats-added-later.md#sr-196),
[SR-199](module-18-formats-added-later.md#sr-199), [SR-264](module-02-authentication.md#sr-264),
[SR-287](module-12-bastion.md#sr-287).

What the reviewer says it read: Listed about 1,190 sibling places (65 cursor sites, 164 pager lines, 320 strconv call sites, 35
declared-size sums, 73 seconds-to-duration products, about 537 split-index sites) and read about 400 of them: all 65 cursor
sites, the caller-facing pagers, about 160 strconv sites, every size sum and duration product that takes a number from outside,
and about 20 lexer and binary-reader files; the rest (most split-index sites, the version parsers, several binary readers,
storage-layer size arithmetic, web/) stands under Not covered.

## Findings

1 High · 1 Medium · 2 Low · 2 Info.

| ID | Severity | Status | Title |
|---|---|---|---|
| [SR-004](#sr-004) | High | Confirmed | A tar entry read into memory panics the worker when a zip inside it names an offset outside the entry |
| [SR-062](#sr-062) | Medium | Confirmed | The zip walk of the scanner adds a member's declared size to its offset before comparing with the blob's size |
| [SR-249](#sr-249) | Low | Confirmed | A SCIM list narrows startIndex to 32 bits without an upper bound |
| [SR-250](#sr-250) | Low | Confirmed | The Ollama manifest sums declared sizes without saturating, unlike the OCI manifest |
| [SR-325](#sr-325) | Info | Confirmed | A CI issuer's maxTtlSeconds is multiplied into a duration before its bounds are compared |
| [SR-326](#sr-326) | Info | Confirmed | An upstream's RateLimit-Reset is multiplied into a duration before the 6 h cap is applied |

<a id="sr-004"></a>

### SR-004: A tar entry read into memory panics the worker when a zip inside it names an offset outside the entry

- **Severity / CWE:** High / CWE-129 (with CWE-248: the panic is in a goroutine nothing recovers)
- **Status:** Confirmed for the arithmetic and the whole path by reading (entry, the two unchecked numbers,
  the slice expression, the goroutine without `recover`); nothing was run. That the row is taken again after
  the restart follows from `work.one`, which records only after both checks returned; how often and how
  fast the lane hands it out again was not traced.
- **Fixed:** 2026-12-23, by the change "a crafted model file no longer ends the worker that checks it for malware" (R-MAL-046,
  R-MAL-047). Every number of a zip or tar is compared with the bytes that exist before it is used, a source of bytes answers
  every range, a file that names bytes it does not have is `unreadable` at once, and a panic in the work of a row ends that row
  only (`check_panicked`). The same change closes the model check's part of SR-170 (the overflow of an entry's end).
- **Module:** Sweep: A number from a cursor, a query, a header or a file is used in arithmetic or as an index
  without a lower and upper bound
- **Location:** `internal/malware/modelcheck/tar.go:411-414` (`cut.Open`), filled at `tar.go:368-378`
  (`checkEntry`, an entry up to 1 MiB); the numbers arrive from `internal/malware/modelcheck/zip.go:97`
  (`walkMember`: `readAt(ctx, src, int64(e.localOff), zipLocalLen)`), `zip.go:243-268` (`zip64`, the
  file's 64-bit offset) and `zip.go:191-195` (`zipDirectory`: `rec > uint64(size)-zipEnd64Len`, then
  `readAt(ctx, src, int64(rec), zipEnd64Len)`); run from `internal/malware/job/job.go:583-616`
  (`work.model`, `go func()` with no `recover`), wired in `internal/app/wire_malware_job.go:70-84`
- **Description:** `cut` is the in-memory source of a small tar entry. Its `Open` computes
  `end := min(off+n, int64(len(c.b)))` and slices `c.b[min(off, end):end]`. Both `min` calls bound the
  upper side only: a negative `off` reaches the slice expression as it is, and an `off` near the largest
  integer makes `off+n` wrap to a negative `end`. The other two sources do not panic there (`Blob.Open`
  hands the range to the object store, `section.Open` reads bytes in front of the entry). Two numbers of
  the file reach `Open` unchecked. (1) A member's local header offset: `zip64` takes a full `uint64` from
  the extra field when the 32-bit field says 0xffffffff, and `walkMember` converts it to `int64` and reads
  before it compares anything with the size (the comment says "checked against the size"; the check
  follows the read). (2) The zip64 end record's offset: for a source of 42 to 55 bytes
  `uint64(size)-zipEnd64Len` wraps to a huge number, so the check `rec > ...` passes every `rec`, and the
  read at `int64(rec)` follows. An entry of a tar is checked as a file of its own, so its first four
  bytes alone decide that it is read as a zip. The model check runs in a goroutine of its own beside the
  scanner call; the jobs framework recovers a handler's panic (`internal/jobs/worker.go:533`), but that
  `recover` is on another goroutine, and `internal/malware` holds no `recover` at all. An unrecovered
  panic in any goroutine ends the process.
- **Trigger condition:** A malware scanner is configured (the model check then runs on every blob the
  worker scans, `Models` and `Tars` are set whenever the worker has a blob store). Whoever can store a
  blob in a scanned repository (a member with write on any local repository, or the content a remote
  repository caches from its upstream) stores a tar with one entry of at most 1 MiB that begins with a
  zip's local-header signature and is shaped as a PyTorch archive (first directory entry `<folder>/...`,
  a member `<folder>/data.pkl`) whose zip64 field names an offset of 2^63 or more; or an entry of 42 to
  55 bytes with a zip64 locator before its end record. Both the whole-blob check (`Blobs.Check`, a blob
  that is a tar) and the split of a large tar (`Blobs.CheckTar`) reach `checkEntry`.
- **Impact:** The worker process ends with a runtime panic. Every background job of that replica stops
  with it (scans, mirror passes, cleanup, signature checks). Nothing was recorded for the blob, so it is
  due again when the worker is back: the worker is ended again for as long as the blob is stored. With
  strict malware settings, new content of every repository waits for a verdict meanwhile. The cost to
  the attacker is one upload of a few hundred bytes.
- **Fix recommendation:** Make the source total, check the numbers where they are read, and contain a
  panic of the check:
  ```go
  func (c *cut) Open(_ context.Context, off, n int64) (io.ReadCloser, error) {
      if off < 0 || n <= 0 || off >= int64(len(c.b)) {
          return io.NopCloser(bytes.NewReader(nil)), nil
      }
      return io.NopCloser(bytes.NewReader(c.b[off:off+min(n, int64(len(c.b))-off)])), nil
  }
  ```
  In `walkMember`, before the read: `if e.localOff > uint64(size) || uint64(size)-e.localOff < zipLocalLen`
  is a truncated file. In `zipDirectory`: `if size < zipEnd64Len || rec > uint64(size)-zipEnd64Len`. In
  `work.model`: `defer` a `recover` that turns a panic into `run.err`, so one file's defect costs one
  attempt of one row and not the process.
- **Regression test:** `internal/malware/modelcheck`: (a) `(&cut{b: make([]byte, 64), size: 64}).Open` with
  the offsets -1, the smallest and the largest `int64` and `n` 30 returns an empty reader and no panic;
  (b) a tar of one entry of under 1 KiB holding a PyTorch-shaped zip whose `data.pkl` entry names an offset
  above 2^63 ends `ModelUnreadable`; (c) an entry of 48 bytes with a zip64 locator is no archive. Bytes and
  microseconds each. `internal/malware/job`: a `Models` fake that panics ends the row as
  `model_read_failed`, the test process lives.
- **Dependencies:**
  [SR-004](#sr-004)
  (the same missing check, reported for the blob source with a range error as its effect; one fix in
  `walkMember` serves both, the fix of `cut.Open` and the `recover` are this finding's own);
  [SR-170](module-14-scanners-processes-format-host.md#sr-170);
  [SR-003](module-14-scanners-processes-format-host.md#sr-003)
  (the same repeating end of the worker by another way); R-MAL-044, R-MAL-046

<details>
<summary>The same flaw as module 14 (Scanners, external processes, the format host) reported it: "The model check reads a zip member's local header at an offset it has not checked against the blob's size"</summary>

The duplicate check's note: Same unchecked `e.localOff` read in `walkMember` (internal/malware/modelcheck/zip.go:97), which the
kept finding holds with the same fix and the worse effect; take over the effect on the blob source: the object store's range
error ends the row as `model_read_failed` after every attempt and back-off instead of `unreadable` at once, with the open point
whether that feeds a circuit breaker.

- **Severity / CWE:** Low / CWE-20
- **Status:** Confirmed for the order of read and check; Suspicion for the effect on the object store's
  connections (whether such an answer feeds a circuit breaker was not traced)
- **Module:** Scanners, external processes, the format host
- **Location:** `internal/malware/modelcheck/zip.go:97-105` (`readAt(ctx, src, int64(e.localOff), ...)`,
  the comment says "checked against the size"; the check follows the read), `zip.go:266-267` (the zip64
  offset), `internal/malware/modelcheck/blob.go` (`Blob.Open`)
- **Description:** `e.localOff` comes from the central directory or its zip64 field, a `uint64` the file
  chooses. It is converted to `int64` and handed to the source as a range before anything compares it
  with the blob's size, so the range may be negative or past the end. The object store answers with a
  range error, which `Open` returns as a read failure, not as a property of the file.
- **Trigger condition:** A malware scanner is configured; whoever can store a blob stores a PyTorch-shaped
  zip whose directory names an offset outside the file.
- **Impact:** The row ends as `model_read_failed` after every attempt and its back-off, instead of
  `unreadable` at once: the worker repeats ranged reads that cannot succeed, the store's copies are asked
  one after another, and an operator reads a storage failure where the file is at fault.
- **Fix recommendation:** Before the read:
  ```go
  if e.localOff > uint64(src.Size()) || uint64(src.Size())-e.localOff < zipLocalLen { return truncated(...) }
  ```
- **Regression test:** `internal/malware/modelcheck`: a zip whose `data.pkl` entry names an offset past
  the size must end `ModelUnreadable` (truncated) with no read of the source at that offset.
- **Dependencies:** none

</details>

<a id="sr-062"></a>

### SR-062: The zip walk of the scanner adds a member's declared size to its offset before comparing with the blob's size

- **Severity / CWE:** Medium / CWE-190
- **Status:** Confirmed by reading from the declared size to the deferred row (the sum, the range request,
  the scan listener's refusal, the scanner's answer, the job's mapping); nothing was run. Not traced: what
  the download gate does with a blob that stays without a verdict, and whether a lane's order lets such
  rows starve others.
- **Fixed:** 2026-12-23, by the change "a crafted zip can no longer end the malware scanner, be scanned again for ever or hide a
  package from it" (package SRF-SCAN-1; R-MAL-005, R-MAL-007, R-CONDA-023, Q-MAL-174, Q-MAL-175, H-4057). Every range is checked
  by `unpack.InBlob`, which cannot overflow: a member that states more bytes than the blob holds is read to the blob's end, and
  a range outside the blob is `scan_failed` with no request sent. Found by the builder beyond this finding, by a run: a `.conda`
  whose zip directory states 2 bytes for `pkg-*.tar.zst` was passed over by the scanner as clean, while Quader's Conda reader
  accepts the file and `rattler` 0.30.2 unpacks it whole. A member to which the zip gives two sizes is now walked both ways;
  malware in a cut member is `infected` only if a file inside it is complete before the stream breaks off, otherwise the zip is
  `unscannable`, never clean. What stays in H-4057: a stored zstd member with a data descriptor that the directory leaves out,
  which of the readers tried only `bsdtar` extracts from a pipe. The Conda upload still accepts a `.conda` whose directory and
  local header disagree on a member's size; the plan's follow-up SRF-CONDASIZE-1 refuses it.
- **Module:** Sweep: A number from a cursor, a query, a header or a file is used in arithmetic or as an index
  without a lower and upper bound
- **Location:** `internal/malware/unpack/zip.go:127` (`walker.zipMember`: `if m.data+m.size > blob`), the
  size from `zip.go:245-246` and `zip.go:279-283` (`central`, `centralZip64`: any value up to the largest
  `int64`) or `zip.go:404-409` (`headers`, a local header's zip64 field); `zip.go:166-175` (`add` bounds
  the size from below only); `internal/malware/scanner/service.go:459-467` (`scanZip`), `service.go:605`
  (`read`: `r.Offset+r.Size-1` in the `Range` header), `service.go:631`;
  `internal/api/scanlisten/scanlisten.go:165-181` (`byteRange`); `internal/malware/scanner/call.go:140-142`
  (`ErrorOf`); `internal/malware/job/job.go:790-797` (`Job.retry`)
- **Description:** After clamd read a zip whole and clean, the scanner reads its stored members again where
  they may be zstd streams. `zipMember` is meant to pass over a member whose bytes lie past the blob's end
  (its comment, and `docs/spec/malware-scanning.md` near line 5121). It tests that with a sum: `m.data` is
  an offset inside the blob, `m.size` is the compressed size the file declares, read from a zip64 field
  and accepted up to 2^63-1. For a size above `2^63-1 - m.data` the sum wraps to a negative number, the
  test says "inside", and `reread(m.data, m.size)` asks for the range. `Service.read` computes the range's
  last byte with the same sum, so the header carries a negative number; the scan listener serves digits
  only and answers 416; `read` maps every answer it does not expect to `registry_unavailable`. That code
  stands in the job's table as a reason of the installation: no attempt is spent, the row is due again
  after a minute (`scannerRetryAfter`), without an end. The file's own defect is thus read as a listener
  that does not answer, every time.
- **Trigger condition:** A malware scanner is configured. Whoever can store a blob in a scanned repository
  (or the upstream of a remote) stores a zip that clamd finds clean, with one stored, unencrypted member
  named by the central directory whose zip64 compressed size is close to 2^63, and whose local header the
  walk either did not see or saw with the zstd magic as the member's first bytes.
- **Impact:** The blob never gets a verdict and never ends as failed: once a minute it is sent whole
  through the scanner and clamd again (up to `malware.scanner.max_file_size` each time), for as long as it
  is stored. Each such blob holds scanner time without a bound, where the table bounds every defect of a
  file by `MaxAttempts`. An operator reads `registry_unavailable` and looks for a fault of the
  installation.
- **Fix recommendation:** Compare without a sum, and let the scanner name a range outside the blob as the
  file's property before it asks:
  ```go
  if m.data < 0 || m.data > blob || m.size > blob-m.data {
      return nil // bytes past the blob's end: passed over
  }
  ```
  In `Service.read`: `if r.Offset < 0 || r.Size <= 0 || r.Size > c.Size-r.Offset` answers a code that
  spends an attempt (`scan_failed`), never a request.
- **Regression test:** `internal/malware/unpack`: a zip of under 200 bytes whose one stored member declares
  a zip64 compressed size of 2^63-1, walked with a `Reread` that counts its calls: no call asks for a size
  above the blob's, and the walk ends without an error. Microseconds.
- **Dependencies:**
  [SR-170](module-14-scanners-processes-format-host.md#sr-170)
  (the same sum in the tar walk; the range check in `Service.read` serves both);
  [SR-034](module-14-scanners-processes-format-host.md#sr-034)
  (same file, another bound); R-MAL-005, R-MAL-046, R-CONDA-023

<a id="sr-249"></a>

### SR-249: A SCIM list narrows startIndex to 32 bits without an upper bound

- **Severity / CWE:** Low / CWE-681
- **Status:** Confirmed by reading from the query to the statement's parameter. That PostgreSQL refuses a
  negative `OFFSET` is its documented behaviour and was not run here; how the error is mapped (an internal
  error is expected) was read only as far as `DBErr`.
- **Fixed:** 2026-12-24, by the change "a very long search text no longer keeps the database busy for seconds" (package
  SRL-LISTTEXT-1; R-AUTH-039): `startIndex` is held to what the database takes, and a page past the last user is empty. A unit
  test and one request of the integration test hold it.
- **Module:** Sweep: A number from a cursor, a query, a header or a file is used in arithmetic or as an index
  without a lower and upper bound
- **Location:** `internal/scim/service.go:281-299` (`page`: `start = max(n, 1)`), `service.go:327` and
  `service.go:435` (`start-1`); `internal/auth/principal/scim.go:150` and `scim.go:418`
  (`Skip: int32(skip)` with the comment "bounded by the handler"); `internal/meta/postgres/q/scim.sql.go:266`
  and `:522` (`OFFSET $4::int`)
- **Description:** `page` bounds `count` on both sides (0 to `MaxCount`) and `startIndex` from below only.
  The store narrows the skip to `int32` and says the handler bounded it; the handler did not. A
  `startIndex` of 2^31+1 or more wraps: a negative skip, which the statement refuses, or (from 2^32 on) a
  small skip, so the answer holds rows of another page than the `startIndex` it names.
- **Trigger condition:** The SCIM connector's bearer token only (`GET /scim/v2/Users` or `/Groups` with a
  large `startIndex`). No other caller reaches these routes.
- **Impact:** An internal error where an empty page belongs, or a page that does not match its
  `startIndex`: an identity provider that pages by the answer could read rows twice. No data of another
  scope, no state change.
- **Fix recommendation:** Bound it where it is read, and answer a `startIndex` past the total with an
  empty page:
  ```go
  start = min(max(n, 1), math.MaxInt32)
  ```
- **Regression test:** `internal/scim`: `page` with `startIndex=2147483649` and with `4294967297` returns a
  start that fits `int32`; a list call with it answers 200 and no `Resources`. Microseconds, no database
  needed for `page`.
- **Dependencies:** [SR-105](module-06-registry-formats-and-uploads.md#sr-105),
  [SR-199](module-18-formats-added-later.md#sr-199) (the same
  one-sided bound of a pager's start)

<a id="sr-250"></a>

### SR-250: The Ollama manifest sums declared sizes without saturating, unlike the OCI manifest

- **Severity / CWE:** Low / CWE-190
- **Status:** Confirmed by reading for the sum and for the path of a remote's fill into the column.
  Suspicion for the effect: how the failed insert is answered to the client, and whether the fill is
  tried again on every request, was not traced.
- **Fixed:** 2026-12-23, with SR-011, by the change "pushing a model list reads every model it names once, however often the
  list names it" (package SRF-OLLAMA-1): the sums stop at the largest number, as the OCI manifest's do. Found beside it: the
  statement that adds up a model's versions could overflow in the database (`OllamaVersionSizes`); it is mended with it.
- **Module:** Sweep: A number from a cursor, a query, a header or a file is used in arithmetic or as an index
  without a lower and upper bound
- **Location:** `internal/formats/ollama/manifest.go:86-95` (`Manifest.ContentSize`), `manifest.go:372-385`
  (`optionalInteger`: any non-negative `int64`); `internal/formats/ollama/hooks.go:273`
  (`ContentSize: m.ContentSize()` into `PutManifest`); `internal/formats/ollama/facts.go:347-363`
  (`tagLookup.list`, the same sum over a list's children);
  `internal/meta/postgres/migrations/00240_ollama.sql:18` (`CHECK (content_size >= 0)`). The sibling that
  does it right: `internal/formats/oci/manifest/manifest.go:240-261`
- **Description:** A descriptor's size is any non-negative `int64`, and a manifest holds up to 10,000
  descriptors. `ContentSize` adds them with plain `+=`. Two descriptors of 2^62 bytes and more wrap the
  sum to a negative number or to any small positive one. The OCI parser saturates the same sum at the
  largest `int64` and says why ("the sizes are the pusher's"). On a push to a local repository the sizes
  are compared with the stored blobs first (`checkReferences`), so the sum is true there. A remote's fill
  parses the upstream's manifest and records it with the sum as it is.
- **Trigger condition:** The upstream of a remote Ollama repository (or whoever answers in its place)
  serves a manifest whose declared sizes add up past 2^63. No credential of Quader is needed; the
  repository's upstream is configuration.
- **Impact:** A negative sum breaks the column's check, so the transaction that records the fill fails:
  that manifest cannot be cached and the request ends as an internal error. A sum that wrapped to a
  positive number is stored and shown as the model's size (`facts.go:167`, `:177`, `:205`) and as the
  size of the download into the cache. No memory or disk is spent by the number itself.
- **Fix recommendation:** Saturate as the OCI parser does, in `ContentSize` and in `tagLookup.list`:
  ```go
  if n > math.MaxInt64-l.Size { return math.MaxInt64 }
  n += l.Size
  ```
  A bound of one descriptor's size at parse time (for example 2^53-1, as the Hugging Face listing has)
  removes the wrap for every later sum.
- **Regression test:** `internal/formats/ollama`: a manifest of a config and two layers that declare 2^62
  bytes each: `ContentSize()` is the largest `int64`, never negative. Bytes, microseconds.
- **Dependencies:**
  [SR-035](module-14-scanners-processes-format-host.md#sr-035);
  [SR-101](module-06-registry-formats-and-uploads.md#sr-101)

<a id="sr-325"></a>

### SR-325: A CI issuer's maxTtlSeconds is multiplied into a duration before its bounds are compared

- **Severity / CWE:** Info / CWE-190
- **Status:** Confirmed by reading for the check and for the two places that multiply the stored number
  again. Not traced: whether the write of the raw number into the `interval` column succeeds for every
  value that passes the check.
- **Fixed:** 2026-12-24, by the same change as SR-324 (package SRI-AUTH-2; R-CI-016, Q-CI-260). A CI issuer's `maxTtlSeconds` is
  compared in whole seconds before it is multiplied, at the one place the API, the configuration and a restore pass.
- **Module:** Sweep: A number from a cursor, a query, a header or a file is used in arithmetic or as an index
  without a lower and upper bound
- **Location:** `internal/ci/issuers_validate.go:149-158` (`buildIssuer`:
  `time.Duration(v) * time.Second` then `d < floor || d > lim.TokenMaxTTL`);
  `internal/ci/exchange_tx.go:379-381` and `internal/ci/mappings_evaluate.go:239-241` (the same product at
  the exchange); `internal/api/v1/openapi.yaml:39399` (`format: int64`, `minimum: 1`, no maximum). The
  siblings that compare seconds first: `internal/ci/mappings_validate.go:104-111`,
  `internal/ci/delegations.go:227-233`, `internal/ci/exchange_request.go:58-63`
- **Description:** The number of the body is multiplied by 10^9 as an `int64` and only the product is
  compared with `ci.token.min_ttl` and `ci.token.max_ttl`. A number above about 9.2 * 10^9 wraps; some of
  those products land inside the bounds, so the check passes and the raw number is kept. The exchange
  multiplies the stored number the same way, so the bound that acts is the wrapped, in-range one: the
  installation's ceiling still holds. What is wrong is the record: the issuer shows a lifetime of
  centuries while minutes act, and an auditor reads a setting that the validation was meant to refuse.
- **Trigger condition:** A caller who may write CI issuers (`ci:write` on the system) sends such a number.
- **Impact:** None on a token's lifetime. A stored and displayed value outside the documented range.
- **Fix recommendation:** Compare in seconds, as the mapping and the delegation do:
  ```go
  if v < int64(floor/time.Second) || v > int64(lim.TokenMaxTTL/time.Second) { ... }
  ```
  and give the schema the `maximum` the configuration allows at most.
- **Regression test:** `internal/ci`: `buildIssuer` with `maxTtlSeconds` 18446744374 (its product wraps to
  about 300 s, inside the default bounds of 30 s and 1 h) reports a field error at `/maxTtlSeconds`.
  Microseconds.
- **Dependencies:** [SR-264](module-02-authentication.md#sr-264) (the same
  shape in the token API; one helper "seconds within bounds, then a duration" serves both)

<a id="sr-326"></a>

### SR-326: An upstream's RateLimit-Reset is multiplied into a duration before the 6 h cap is applied

- **Severity / CWE:** Info / CWE-190
- **Status:** Confirmed by reading for `resetOf` and for three consumers of the wait. The other places of
  the same shape named below were read at the product only, not to their consumers.
- **Fixed:** 2026-12-24, by the change "a rate limit reset an upstream puts far in the future no longer turns into no wait"
  (package SRF-PROXY-1; R-REPO-054): the seconds of all three headers that name them are cut before they become a duration.
- **Module:** Sweep: A number from a cursor, a query, a header or a file is used in arithmetic or as an index
  without a lower and upper bound
- **Location:** `internal/proxy/upstream/ratelimit.go:256-261` (`resetOf`:
  `min(time.Duration(n)*time.Second, MaxRateLimitWait)` with only `n >= 0`), `ratelimit.go:116`
  (the cap after it tests the upper side only). Consumers: `internal/mirror/throttle.go:229`,
  `internal/remotecuration/catalogue/catalogue.go:855`, `internal/proxy/failure.go:311`. The siblings in
  the same file clamp the seconds first (`maxRetryAfterSeconds`, lines 168 and 231), as does
  `internal/ci/keys_fetch.go:373-380`. Same shape, consumers not traced:
  `internal/ci/browse/browse.go:230-231`, `internal/ci/account/kinds.go:261-266`,
  `internal/formats/ansible/hub.go:70`
- **Description:** `Retry-After` and the `RateLimit` field are cut to 2^31 seconds before they become a
  duration; `RateLimit-Reset` is not. A value above about 9.2 * 10^9 wraps, and half of those products are
  negative. `min` and the cap at line 116 let a negative wait through; the consumers read a wait of zero
  or less as "no hint" and fall back to one second or to their own back-off.
- **Trigger condition:** The upstream of a remote repository answers 429 with such a header.
- **Impact:** An upstream that asks for a very long pause is asked again after the shortest one. The
  upstream harms only itself; nothing of Quader is exposed. Reported for completeness of the class.
- **Fix recommendation:** `n = min(n, maxRetryAfterSeconds)` before the product, as the two siblings do;
  one helper `secondsOf(n int64) time.Duration` for every header that carries seconds.
- **Regression test:** `internal/proxy/upstream`: `RateLimitOf` of a 429 with `RateLimit-Reset:
  9223372037` gives `MaxRateLimitWait`, not a negative wait. Microseconds.
- **Dependencies:** [SR-264](module-02-authentication.md#sr-264)

## Documented gaps the review met again

Gaps the project has already written down (an `H-` id, a decision), met again in the code. They are not findings.

None.

## Checked and found sound

| Defence | Where |
|---|---|
| A catalogue cursor is at most 4096 bytes of base64url; the engine clamps every page limit before a format sees it | `internal/api/v1/upstream_catalogue_api.go` (`parseCatalogueCursor`), `internal/remotecuration/catalogue/catalogue.go:230`, `:342`, `:541`, `:964` |
| The shared pagers refuse a negative offset and cut with `min(offset, len)` | `internal/mirror/discover/page.go` (`Offset`, `PageHits`, `PageVersions`, `PageLevels`) |
| Catalogue cursors of the formats bound their numbers on both sides (0 to the search window) or are strings: Cargo, OCI (`pageOf`, `hubSearch`, `catalogChildren`, `hubNamespace`, `gitlabProject`; Quay's level cursor is the reported exception), RubyGems, pub, VS Code extensions, Composer, Conan, npm, Hugging Face, Helm, Ansible, NuGet v2 and v3, deb, apk, rpm | `internal/formats/<format>/catalogue*.go` |
| Mirror cursors are state the format wrote itself (`mirror_state`), and each reader still refuses a negative `Skip`, `Offset`, `Pattern` or `Total` | `internal/formats/{pypi,apk,golang,cargo,maven,composer,oci,rubygems,cran,deb,nuget,conan,pub,helm,vsx}/mirror*.go` |
| The bulk cursor of the curation queue is read from the database only | `internal/remotecuration/queue/bulk.go` |
| NuGet search: `skip` and `take` are digits only and capped (`MaxSkip`, `MaxTake`), `$skip`/`$top` likewise, the v2 page number is bounded | `internal/formats/nuget/search/params.go`, `odata/query.go`, `remote_v2.go`, `search_virtual.go:169-172`, `v2_store.go:377-378` |
| npm, Cargo and Ansible search and list pagers bound `from`, `size`, `per_page`, `offset` and `limit` on both sides | `internal/formats/npm/search.go:58-64`, `:220-223`, `internal/formats/cargo/search.go:47-51`, `internal/formats/ansible/` (`pageParams`, `merge.Page`, `role_search.go:63-65`, `remote_target.go:146`, `:161`, `remote_docs.go:180`, `handlers_remote.go:300-400`, `:553`) |
| VS Code extension paths, OCI tag lists (`n`), the registry catalogue and the Bastion's registry list bound their numbers | `internal/formats/vsx/paths.go:232-233`, `internal/formats/oci/handlers_tags.go:69-73`, `internal/api/registry/catalog.go:147-151`, `internal/bastion/engine/registry.go:297-301` |
| An upload's `Content-Range` is parsed, compared with the session's offset and written back the same | `internal/formats/oci/handlers_upload.go:178-199`, `internal/formats/ollama/push.go:273-292` |
| Hugging Face: an LFS part number is checked against the part count before it is multiplied; sizes of a listing are 0 to 2^53-1; a Xet range is one range inside the file; a xorb's lengths are checked before the slice | `internal/formats/huggingface/lfs.go:63`, `:382-427`, `listing.go:211`, `xet_read.go:415-416`, `xet/synth.go` (`OneRange`), `xet/xorb.go:86-88` |
| Archive readers bound declared sizes before arithmetic: zip sizes up to 2^62 with a running `declared`, the tar reader's `declared < 0` check, `ar` member sizes, Terraform archives, Go module zips, the git pack delta | `internal/formats/untrusted/zip.go`, `untrusted/tar.go:291`, `untrusted/ar.go:84-96`, `internal/formats/terraform/archive.go:95-107`, `git_source.go:54-58`, `git_pack.go` (`applyDelta`), `internal/formats/golang/modzip.go:303` |
| Binary readers check every offset and count against the buffer before the slice: apk's ADB (`u32`, slots, blobs, integers), the RPM header (`check`, `checkStrings`, `checkOverlap`), ClamAV's database headers | `internal/formats/apk/adb/adb.go`, `internal/formats/rpm/rpmfile/header.go`, `internal/malware/clamav/` |
| Text readers that index after a split check the length first (deb Release, RubyGems index, CRAN built file names, PyPI file names, APKINDEX, Conan `conaninfo`, manifests and version ranges, Hex paths, Cargo names); the heuristic listing over `internal` printed 14 remaining sites, all `[0]` after `strings.Split` or guarded | `internal/formats/deb/release/release.go`, `rubygems/index/index.go`, `cran/pkgfile/built.go`, `pypi/dist/filename.go`, `apk/apkindex.go`, `conan/`, `hex/paths.go`, `cargo/names.go` |
| Virtual-repository cache indexes test `at < 0 or at >= len` before the slice | `internal/formats/apk/`, `cran/virtual_serve.go:552-553`, `helm/` |
| Management API pagers and windows are bounded on both sides: deb contents offset, items, usage, docs search, agent usage, the edge's list | `internal/api/v1/deb_contents.go`, `items_api.go:199-205`, `usage_api.go:751-758`, `:952-961`, `docs_search_api.go:166-177`, `agent_usage_api.go`, `internal/api/edge/list.go:108-116` |
| Range and conditional headers: the edge accepts one range inside the size; the scan listener serves digits only with `first <= last < size`; the append path checks its offset against the stored length | `internal/api/edge/conditional.go:117-143`, `internal/api/scanlisten/scanlisten.go:165-181`, `internal/proxy/append.go:219-243` |
| The scanner's split ranges are checked against the blob (order, overlap, inside the size) before a read | `internal/malware/scanner/service.go:340-355` (`checkRanges`) |
| The unpack walker's other zip arithmetic holds: `end()`, the tail slice of `central()`, a header past the size is dropped by `add`, `localData` reads a bounded header; the `ar` walk bounds a member's size | `internal/malware/unpack/zip.go`, `internal/malware/unpack/unpack.go:506-565` |
| The model check multiplies joblib array shapes with `bits.Mul64` and bounds a compressed frame's length; a safetensors header length is compared with the size before the read; a zip's directory offset and a member's data range are compared with the size | `internal/malware/modelcheck/joblib.go`, `compressed.go` (`zfLength`), `modelcheck.go:72`, `zip.go:105-108`, `:192`, `:207` |
| Lifetimes in seconds compared before they become a duration: CI mappings, delegations, the exchange's requested lifetime, the JWKS cache age, `Retry-After` | `internal/ci/mappings_validate.go:104-111`, `delegations.go:227-233`, `exchange_request.go:58-63`, `keys_fetch.go:373-380`, `internal/proxy/upstream/ratelimit.go:168`, `:231` |
| A rotated token's overlap is bounded 0 to 86400 by both handlers before the store multiplies it | `internal/api/v1/tokens_api.go:916-920`, `internal/auth/token/rotate.go:79` |
| The npm audit body size is bounded by the settings schema's pattern (at most four digits and a unit) before `byteSize` multiplies it, and by 1 KiB to 10 MiB after | `internal/formats/npm/settings.schema.json:87`, `internal/formats/npm/settings.go:121-135` |
| The Bastion: served ranges, forward counters, the catalogue reader's lengths, the interface's number parsers (digits only, bounded; the xorb parser is the reported exception), the GUI's pager | `internal/bastion/engine/serve.go:185-220`, `forward.go:683`, `internal/bastion/catalogue/reader.go:407-459`, `internal/bastion/iface/{marking,contact,handover,source}.go`, `internal/bastion/gui/data.go:491-500` |
| Other pagers and windows with both bounds: audit rows, CI views, the claim template's segment index, item search, signature views and the sigstore source, the Bastion main catalogue, package order, the docs search cut, the authorization explanation, the vulnerability fetch's ranges, the support bundle's profile seconds | `internal/audit/rows.go:410-450`, `internal/ci/view.go:240-276`, `internal/ci/claims/template.go:259-538`, `internal/items/search.go:316-327`, `internal/signatures/store/views.go:304-313`, `internal/signatures/scheme/sigstore/source.go:154-166`, `internal/bastionmain/catalogue/prepare.go:402-405`, `internal/packages/view/order.go:150-162`, `internal/docssearch/tools.go`, `internal/authz/explain.go:242-244`, `internal/vuln/sync/fetch.go:320-376`, `internal/support/params.go:129` |
| Repository settings that hold numbers are range-checked at validation | `internal/repository/validate_remote.go:451`, `validate_mirror.go:142-151`, `validate_virtual.go:49`, `internal/api/v1/bastion_registrations_api.go:505-510` |

## Not reviewed

The places of this class the reviewer listed and did not read.

| Not read | Why |
|---|---|
| Most of the about 537 places in `internal/formats` that index the result of a split or a scan: about 20 files were read and two heuristic listings run. Not read: the version parsers (`composer/semver`, `npm/semver`, `nuget/version`, `pub/pubver`), Terraform `names.go`, `provider_names.go`, `format.go`, `huggingface/routes_l3.go`, `ansible/docgen` | time |
| Binary and term readers: the CRAN rds reader, RubyGems marshal and `gemfile`, `hex/erlterm`, `untrusted/msgpack.go`, `pub/pubspec/tags.go`, the member offsets of `internal/malware/clamav/cvd/members.go` | time |
| Size arithmetic of the storage layer: `internal/blob` (`s3/client.go:384`), `internal/backup` (`format/bloblist.go:238`), `internal/uploads/append.go` | time; other modules' scope |
| `internal/vuln/sync/archive.go`, `internal/tfprovider`, `internal/formatdata/deb/remote_parse.go:578`, `:643` | time |
| The numbers a pickle carries (`internal/malware/modelcheck/pickle.go`) | read by the scanner module's reviewers; not read again |
| The upper bound of the local Ansible version list's `offset` on its way into the store's statement (only `>= 0` was seen at the handler) | the store's query was not found by the grep used |
| About 130 of the 320 `strconv` call sites listed (28 of the formats, about 130 outside them) | time; the ones read were those nearest to a request, a header or an upstream's answer |
| The consumers of the seconds-to-duration products at `internal/ci/browse/browse.go:230-231`, `internal/ci/account/kinds.go:261-266`, `internal/formats/ansible/hub.go:70` | time; named in the last finding |
| What the download gate does with a blob whose scan row stays deferred without an end (second finding), and how fast a lane hands out a row again after the worker's restart (first finding) | not traced; the second needs a run to measure |
| `web/` (numbers of a route or a query used as an index in the UI) | time; no server-side effect |

## Notes

- The nine instances already reported for this class were not reported again; the findings above name the
  ones they share a fix with. The two not named there are
  [SR-196](module-18-formats-added-later.md#sr-196) and
  [SR-287](module-12-bastion.md#sr-287); no further instance of either
  shape was found in the files read (see the row on text readers and the Bastion row above).
- Below a finding, same class, each with the reason it is not one:
  - `internal/formats/npm/tarball/tarball.go:439-443` adds `hdr.Size` to `w.declared` and tests
    `hdr.Size < 0 || w.declared > MaxUnpackedBytes` without the `declared < 0` test of
    `internal/formats/untrusted/tar.go:291`. A wrap needs declared sizes near 2^63, and `archive/tar` must
    skip an entry's declared bytes before the next header, so the stream ends first.
  - `internal/formats/rpm/exposed.go:441-460` (`cached`) tests `n > len(rest)` and not `n < 0`; the bytes
    are the replica's own rendition cache, written by `appendCutFile`.
  - `internal/formats/npm/mirror_feed.go:83-87` tests `idx >= len(ranges)` and no lower bound; the cursor is
    stored mirror state.
  - `internal/jobs/probe.go:54-67` makes a ticker from `IntervalMS` with only `>= 1` checked; such jobs are
    inserted by the end-to-end driver alone, no API reaches the kind.
  - `internal/formats/ansible/galaxydoc/galaxydoc.go:225-226` adds `offset+limit` for the `next` link of a
    remote's page with an unbounded `offset` (`handlers_remote.go:299-301`); a wrap changes the link's text
    only.
  - `internal/config/ci.go:301` multiplies a declared issuer's seconds as the fifth finding does; the value
    is the operator's own configuration.
  - `strconv.ParseInt` and `Atoi` accept a leading `+` in several readers of ranges and sizes
    (`internal/api/edge/conditional.go`, `internal/proxy/append.go`, `internal/formats/untrusted/ar.go`,
    `internal/formats/huggingface/lfs.go:382`). Each bounds the value after it, so the sign changes no
    result; the digits-only siblings are `scanlisten.byteRange`, `nuget/search/params.go` and the Bastion
    interface's parsers.
- For the first finding, `section.Open` (`internal/malware/modelcheck/tar.go:424-430`) with a negative
  offset reads bytes of the tar in front of the entry as the member's local header, or hands a negative
  range to the store. No panic and nothing an uploader did not store, but the check in `walkMember` should
  come before the read for this source too.
- Counts of the sweep: 65 cursor sites listed and read; 164 pager lines listed, the caller-facing ones
  read; 320 `strconv` sites listed (128 in the formats, 192 outside), about 160 read in context; 35 lines
  of declared-size arithmetic and 73 seconds-to-duration lines listed, those that take a number from
  outside read; about 537 split-index sites counted, about 20 files of them read.
