# Security review · sweep 4: What a foreign document decodes to is not bounded by, or charged for, more than its byte size

Part of the [security review report](../SECURITY_REPORT.md). After the modules were read, the flaw classes their findings share
were named, and one reviewer per class searched the whole tree for further places of the same class, at the code of commit
`4cbed434e1`. Static reading only; nothing was built, run or changed. A finding stands as its reviewer wrote it and was not
checked a second time.

## The flaw class

Parsers of uploads and upstream answers bound the bytes read (a `MaxDocumentBytes`, a spool limit) and then build an in-memory
structure whose size depends on what the bytes declare, not on how many there are. Forms found: an allocation sized by a
declared count (`make([]T, 0, n)`); one output value per reference to a shared input value (joined dir+base strings, a hex copy
per element, a slice per inherited version, a manifest per repeated digest, a row batch kept until the file ends); a generic
decode of the whole document (`json.Unmarshal` into `any` or a full slice, `yaml.Unmarshal` building the node tree) before the
count bound is compared; a decompressor that allocates the dictionary or window its header declares (`xz.NewReader`,
`NewXZReaderMax`, `NewZstdReaderMax`, plain `zstd.NewReader`/`gzip.NewReader` with `io.ReadAll`); a `workmem.Charge` computed
from the compressed or stored size, or missing in `PrepareFill`, `Rewrite`, `BeforeArtifact` and catalogue reads; `io.ReadAll`
of an external answer with no limit; a parse that runs before the signature check. The correct sibling streams and counts while
decoding, refuses repeats, bounds the product, and charges by the reader's real bound: the OCI manifest parser (`parseCharged`),
the Helm index reader (`index.ReadCost`), `untrusted.NewXZBlocksReader` and `NewZstdReaderWindow`, NuGet's
`remote.MaxPages`/`MaxLeaves`, the conda shard reader, `copy.go` `maxClosureManifests`.

First seen in: [SR-003](module-14-scanners-processes-format-host.md#sr-003),
[SR-011](module-06-registry-formats-and-uploads.md#sr-011), [SR-012](module-06-registry-formats-and-uploads.md#sr-012),
[SR-014](module-07-language-formats.md#sr-014), [SR-015](module-08-os-and-infrastructure-formats.md#sr-015),
[SR-017](module-08-os-and-infrastructure-formats.md#sr-017), [SR-018](module-08-os-and-infrastructure-formats.md#sr-018),
[SR-020](module-08-os-and-infrastructure-formats.md#sr-020), [SR-021](module-08-os-and-infrastructure-formats.md#sr-021),
[SR-025](module-08-os-and-infrastructure-formats.md#sr-025), [SR-028](module-09-outbound-proxy-mirror-virtual.md#sr-028),
[SR-033](module-12-bastion.md#sr-033), [SR-034](module-14-scanners-processes-format-host.md#sr-034),
[SR-040](module-17-web-ui-and-untrusted-markup.md#sr-040), [SR-041](module-18-formats-added-later.md#sr-041),
[SR-043](module-18-formats-added-later.md#sr-043), [SR-097](module-06-registry-formats-and-uploads.md#sr-097),
[SR-116](module-08-os-and-infrastructure-formats.md#sr-116), [SR-122](module-08-os-and-infrastructure-formats.md#sr-122),
[SR-159](module-13-backup-import-configuration-logging-cli.md#sr-159),
[SR-166](module-13-backup-import-configuration-logging-cli.md#sr-166),
[SR-168](module-14-scanners-processes-format-host.md#sr-168), [SR-176](module-15-ci-federation-assistant-docs-search.md#sr-176),
[SR-200](module-18-formats-added-later.md#sr-200).

What the reviewer says it read: I listed about 230 sibling places (25 PrepareFill, about 20 parsing Rewrite/BeforeArtifact, 49
decompressor sites, 31 workmem.Charge sites, 21 YAML decodes, about 45 count-sized allocations, 25 whole-document splits, 16
unbounded io.ReadAll) and read about 105 of them; the rest, including roughly 480 of the 572 plain JSON decode sites, vsx, the
NuGet vulnerability and v2 readers and most mirror/virtual merges, is named under Not covered, and every size in the findings is
computed from type sizes, not measured.

## Findings

6 Medium · 3 Low.

| ID | Severity | Status | Title |
|---|---|---|---|
| [SR-049](#sr-049) | Medium | Confirmed | A NuGet registration or version list is decoded whole before its page, leaf and entry bounds are compared |
| [SR-050](#sr-050) | Medium | Confirmed | A RubyGems remote's info file becomes one string header and one entry per line, at the fill and at every read |
| [SR-051](#sr-051) | Medium | Confirmed | A pub upstream listing makes its reader reserve one entry per element of `versions`, at every read |
| [SR-052](#sr-052) | Medium | Confirmed | A Cargo remote's index file is split into one slice header per line at every read, with no charge |
| [SR-053](#sr-053) | Medium | Confirmed | The line bound of a sums file or a manifest is compared after the whole file is split into lines |
| [SR-054](#sr-054) | Medium | Confirmed | A v2 APKINDEX is split into one slice header per paragraph before its signature is checked |
| [SR-216](#sr-216) | Low | Suspicion | The image layer check decodes a zstd layer with the window its frame declares |
| [SR-217](#sr-217) | Low | Confirmed | The decoded form of an npm audit body is outside H-301's figure: names are counted after the decode |
| [SR-218](#sr-218) | Low | Confirmed | Terraform and Ansible upstream documents are decoded by plain json.Unmarshal, with no bound on their values |

<a id="sr-049"></a>

### SR-049: A NuGet registration or version list is decoded whole before its page, leaf and entry bounds are compared

- **Severity / CWE:** Medium / CWE-770
- **Status:** Confirmed (read: `Decode`, `VersionList`, `parseIndex`, `rawPage.leaves`, `parsePage`, `Budget`,
  `VersionListBounded`, the callers in `remote.go` and `handlers_remote.go`; the sizes are computed, not measured)
- **Fixed:** 2026-12-23, by the change "a NuGet remote stops reading an oversized version list at its bound instead of after it"
  (package SRF-NUGET-1; R-NUGET-014, R-NUGET-015, Q-NUGET-263, Q-NUGET-264, Q-NUGET-265). Each list is read entry by entry, and
  the entry past its bound is refused before it is decoded; what a read holds is charged while it grows. Measured by the builder
  on about 1 MB of empty entries: a version list 31.6 MB before and 3.1 MB after, a page of leaves 48.3 and 14 MB, a service
  index 203.2 and about 1 MB. Found beside it: the version lists of a virtual's remote members had a second reader without a
  bound, and the service index had no count. Also refused now: more than 2,000,000 values or 64 levels in one document, a
  service index of more than 1,024 resources or types, a `null` list, and a version list with data after its end. A replica
  without room answers `503 server_busy`, also for a virtual repository, which then leaves no member out. Not run: a real client
  and a live upstream. A mirror's own readers are bounded since chain 88 (SRF-NUGETMIRROR-1, Q-NUGET-66300).
- **Module:** Sweep: What a foreign document decodes to is not bounded by, or charged for, more than its byte size
- **Location:** `internal/formats/nuget/remote/documents.go:43` (`VersionList`, `json.Unmarshal` at line 51),
  `:155` (`parseIndex`, the decode at line 159, `MaxPages` compared at line 162), `:104` (`rawPage.leaves`, the
  decode of all items at line 109, the limit compared at line 112), `:21` (`Decode`, gzip up to `max`);
  callers `internal/formats/nuget/remote.go:419`, `:441`, `:480` (`PrepareFill`), `:568`, `:576`, `:583`
  (`Rewrite`), `internal/formats/nuget/handlers_remote.go:267`, `:455`, `:553` (`NewBudget(MaxDocumentBytes)`);
  bound `internal/formats/nuget/format.go:42` (`MaxDocumentBytes`, 128 MiB)
- **Description:** Q-NUGET-83 bounds a registration to 512 pages and 32,768 leaves, and Q-NUGET-107 wrote
  `VersionListBounded`, which decodes a version list entry by entry and refuses at the bound. The path a client
  request takes uses neither while it decodes. `parseIndex` unmarshals the whole document into `[]rawPage`
  (72 bytes per element) and compares `len(d.Items)` with `MaxPages` afterwards; a document of `{}` elements
  costs 3 bytes per page, so 128 MiB make about 44 million elements, some 3 GiB, before the refusal.
  `rawPage.leaves` unmarshals all items of a page into `[]json.RawMessage` (a 24-byte header and an allocation
  per item of 2 bytes) and compares the count afterwards: about 2 GiB for one page. `VersionList` unmarshals
  into `[]string` with no count at all (16 bytes per 3 bytes, about 700 MiB, twice that while the slice
  grows). `Decode` inflates a stored gzip document up to the same 128 MiB first, so the stored document
  needs a few hundred kilobytes. No path charges `workmem`. Q-NUGET-107's own table names the cost of
  decoding the list whole and rejects it for the mirror plan only.
- **Trigger condition:** the upstream of a NuGet remote (or whoever answers in its place) serves such a flat
  container `index.json`, registration index or page. The fill decodes it once (`PrepareFill`, where the
  refusal comes after the allocation). A version list of valid shape is stored and then decoded again for
  every request of a reader of the remote or of a virtual repository over it (`handlers_remote.go:267`,
  `Rewrite`); anonymous where the repository is public.
- **Impact:** gigabytes of heap per request outside the memory guard; a replica is killed by one fill or one
  read, and the read repeats.
- **Fix recommendation:** decode with a `json.Decoder` token loop that counts while it reads, as
  `VersionListBounded` does: `VersionList` becomes `VersionListBounded(doc, max, MaxLeaves)`; `parseIndex`
  reads `items` element by element and refuses at `MaxPages+1`; `leaves` reads its array element by element
  and refuses at `limit+1` before it keeps a raw item. Lower the inflated bound of the client path to the
  32 MiB the plan already uses (`maxDiscoveryBytes`).
- **Regression test:** `internal/formats/nuget/remote`: `parseIndex` of `{"items":[{},{},...]}` with 100,000
  elements (300 KiB) and `VersionList` of 100,000 empty strings; assert the refusal and, with
  `runtime.MemStats.TotalAlloc` around the call, that less than a small multiple of `MaxPages*72` (resp.
  `MaxLeaves*16`) bytes were allocated. Kilobytes, milliseconds.
- **Dependencies:** [SR-109](module-07-language-formats.md#sr-109), [SR-012](module-06-registry-formats-and-uploads.md#sr-012),
  [SR-028](module-09-outbound-proxy-mirror-virtual.md#sr-028); Q-NUGET-83, Q-NUGET-107, R-ARCH-028

<a id="sr-050"></a>

### SR-050: A RubyGems remote's info file becomes one string header and one entry per line, at the fill and at every read

- **Severity / CWE:** Medium / CWE-770
- **Status:** Confirmed (read: `PrepareFill`, `infoLines`, `handleRemoteInfo`, `upstreamEntries`, `entryOf`,
  `BeforeArtifact`, `index.ParseInfo`; the sizes are computed, not measured)
- **Fixed:** 2026-12-23, by the change "a package's version list with millions of entries no longer takes a RubyGems, pub or
  Cargo remote's memory" (package SRF-DECODE-2; R-GEMS-015, R-GEMS-016, Q-ARCH-1588, Q-ARCH-1589). An info file has at most
  100,000 lines, counted before the first is read; the lines are read one at a time, and what is kept of them is charged to the
  replica's memory. Measured by the builder on a crafted file of 1 MiB: 18.9 MB allocated before, 1.06 MB after. The longest
  list found, `sorbet-static`'s, has 13,704 lines. What a fill hands on after it read the document is charged too since
  SRF-FILLCHARGE-1, for every format (Q-ARCH-192340, chain 84).
- **Module:** Sweep: What a foreign document decodes to is not bounded by, or charged for, more than its byte size
- **Location:** `internal/formats/rubygems/remote.go:267` (the charge `2*size` in `PrepareFill`), `:293`
  (`infoLines`, `strings.Split(string(rest), "\n")` at line 301), `:379` (`BeforeArtifact`, no charge);
  `internal/formats/rubygems/held.go:38` (`handleRemoteInfo`), `:97` (`upstreamEntries`, the split at line 103,
  one `infoEntry` per line), `:28` (`infoEntry`, 72 bytes); `internal/formats/rubygems/index/index.go:362`
  (`ParseInfo`), `:395` (`ParseNames`); bound `internal/formats/rubygems/remote.go:44` (`MaxDocumentBytes`,
  64 MiB)
- **Description:** an info file is bounded by its bytes only. `infoLines` copies the document into a string
  and splits it at every line feed; `strings.Split` counts the separators and allocates one 16-byte string
  header per line, so a file of empty lines costs 16 bytes per byte: 64 MiB make 1 GiB, beside the two copies
  of the text. `PrepareFill` charges `2*size` for it, an eighth of that. The handler of `info/<name>`,
  `upstreamEntries`, does the same split with no charge and then keeps one `infoEntry` of 72 bytes for every
  line that is not empty, read or not: a file of two-byte lines makes 32 million entries, about 2.3 GiB, and
  the slice doubles while it grows. `BeforeArtifact` splits the stored file again for every gem that is not
  stored. The lines have no count bound anywhere; a line Quader cannot read is "kept as it came".
- **Trigger condition:** the upstream of a RubyGems remote serves `info/<name>` that begins with `---` and
  holds millions of short lines (it compresses to kilobytes in transit). The file is stored; every reader of
  the remote who asks for `info/<name>`, or for a gem of that name that is not stored, starts the split.
- **Impact:** one to several gigabytes of heap per request, outside the memory guard or under a charge of a
  fraction; a replica is killed by a single read and by every repeat.
- **Fix recommendation:** walk the lines without a slice of them (`bytes.Lines` or `strings.SplitSeq`, as
  `internal/formats/deb/release/release.go:112` does), count them against a bound (rubygems.org's largest info
  file has a few thousand lines) and refuse the file in `PrepareFill` above it; keep in `upstreamEntries`
  only the offsets of unread lines, not a struct per line; charge the handler's read as the fill's.
- **Regression test:** `internal/formats/rubygems`: `infoLines` and `upstreamEntries` of `---\n` plus 100,000
  line feeds (100 KiB); assert the refusal at the new line bound, or that `TotalAlloc` grew by less than four
  times the document. Kilobytes, milliseconds.
- **Dependencies:** [SR-045](module-18-formats-added-later.md#sr-045), [SR-043](module-18-formats-added-later.md#sr-043),
  [SR-200](module-18-formats-added-later.md#sr-200);
  R-GEMS-015, R-GEMS-016, Q-ARCH-1080

<a id="sr-051"></a>

### SR-051: A pub upstream listing makes its reader reserve one entry per element of `versions`, at every read

- **Severity / CWE:** Medium / CWE-789
- **Status:** Confirmed (read: `readUpstreamListing`, `readUpstreamEntry`, `upstreamEntry`, `PrepareFill`,
  `Rewrite`, `listedEntry`, the handler in `held.go`; the sizes are computed, not measured)
- **Fixed:** 2026-12-23, by the change "a package's version list with millions of entries no longer takes a RubyGems, pub or
  Cargo remote's memory" (package SRF-DECODE-2; R-PUB-014, R-PUB-015, Q-ARCH-1588, Q-ARCH-1589). A listing has at most 50,000
  versions, read one at a time and charged. Measured by the builder on a crafted listing of 1 MiB: 324.8 MB allocated before,
  16.7 MB after. The longest listing found has 402 versions.
- **Module:** Sweep: What a foreign document decodes to is not bounded by, or charged for, more than its byte size
- **Location:** `internal/formats/pub/rewrite.go:86` (`readUpstreamListing`: `Versions []json.RawMessage` at
  line 91, `make([]upstreamEntry, 0, len(in.Versions))` at line 102, `make(map[string]bool, len(in.Versions))`
  at line 106), `:31` (`upstreamEntry`, 128 bytes); `internal/formats/pub/remote.go:182` (the charge `3*size`
  in `PrepareFill`), `:235` (`Rewrite`), `:285` (`listedEntry`, for `BeforeArtifact`);
  `internal/formats/pub/held.go:51`, `internal/formats/pub/virtual.go:235`, `internal/formats/pub/fill.go:211`,
  `internal/formats/pub/catalogue.go:224`; bound `internal/formats/pub/remote.go:39` (16 MiB)
- **Description:** the listing is decoded by a plain `json.Unmarshal` into a slice of raw messages with no
  bound on the elements: an element of two bytes (`0,`) costs a 24-byte header and an allocation. The reader
  then reserves an `upstreamEntry` of 128 bytes and a map slot for every raw element before it has looked at
  one, and an element that is no version object is only counted in `left`. A listing of 16 MiB with 8 million
  such elements makes about 270 MiB of raw messages, 1 GiB of reserved entries and the map's buckets, some
  90 times its bytes; the charge is `3*size` (48 MiB) in `PrepareFill` and nothing in the six other readers.
  A listing that names the package and has such a `versions` list passes `PrepareFill` and is stored.
- **Trigger condition:** the upstream of a pub remote serves `api/packages/<name>` built this way. After the
  fill every request for the listing (`held.go`), for an archive that is not stored (`listedEntry`) and
  every merge of a virtual repository over the remote reads it again; any reader, anonymous where public.
- **Impact:** more than a gigabyte of heap per request outside the memory guard; a few parallel requests
  kill a replica, for every tenant of it.
- **Fix recommendation:** decode `versions` with a token loop that refuses above a count (pub.dev's largest
  package has a few thousand versions), grow `entries` and `seen` by `append` without the declared capacity,
  and refuse a listing whose unread elements pass a small share. Charge the readers outside `PrepareFill`.
- **Regression test:** `internal/formats/pub`: `readUpstreamListing` of `{"name":"a","versions":[0,0,...]}`
  with 100,000 elements (200 KiB); assert the refusal, or by `TotalAlloc` that no slice of 100,000
  `upstreamEntry` was made. Kilobytes, milliseconds.
- **Dependencies:** [SR-017](module-08-os-and-infrastructure-formats.md#sr-017),
  [SR-043](module-18-formats-added-later.md#sr-043); R-PUB-014, R-PUB-015, Q-ARCH-1080

<details>
<summary>The same flaw as sweep 7 reported it: "A pub remote's listing has no bound on its versions: one URL-map statement per entry of a 16 MiB document"</summary>

The duplicate check's note: Both rest on the one missing count bound of `versions` in `readUpstreamListing`
(internal/formats/pub/rewrite.go:86) and the kept finding's count bound closes both; take over the second effect: one
`URLMapping` per entry in `PrepareFill` (pub/remote.go:174-200) and one statement each in `recordMappings`
(internal/proxy/metadata.go:870) inside the fill's transaction, rows no quota counts, `MirrorListing`
(formatdata/pub/remote.go:58), the bounds NuGet, Helm and Composer have for the same product, and R-REPO-043.

- **Severity / CWE:** Low / CWE-770
- **Status:** Confirmed for the code path (the reader, `PrepareFill` and `recordMappings` read). Not verified:
  the figures (estimated from the smallest entry the reader accepts, not measured) and whether a statement
  timeout ends such a fill first.
- **Module:** Sweep: Each item is bounded but their number or sum is not: multipart parts, batch members, rows per
  scope, cache entries counted not weighed
- **Location:** `internal/formats/pub/rewrite.go:86-117` (`readUpstreamListing`: no bound on `versions`),
  `internal/formats/pub/remote.go:39` (`MaxDocumentBytes`, 16 MiB), `:174-200` (`PrepareFill`: one mapping per
  entry), `internal/proxy/metadata.go:870` (`recordMappings`: one statement per mapping, in the fill's
  transaction), `internal/formatdata/pub/remote.go:58` (`MirrorListing`: the listed versions as one array)
- **Description:** The byte bound of the listing is the only bound of what its fill writes. `readUpstreamListing`
  keeps every entry whose version parses, whose `archive_url` is absolute http(s) and whose pubspec is an
  object; an entry of that kind needs well under 100 bytes, so a 16 MiB listing holds on the order of 200,000
  of them. `PrepareFill` makes one `URLMapping` per entry, and `recordMappings` runs one `ProxyUrlMapPut` (or one
  `ProxyUrlMapDelete` where the address is the derived one) per mapping in the transaction of the fill. Every
  later read parses the stored document again (`Rewrite`). NuGet (`remote.MaxLeaves`), Helm (100,000 versions,
  `index/read.go`) and Composer (`composer_too_many_versions`) bound the same product; pub does not.
- **Trigger condition:** Control of the upstream's answer (its operator, an on-path attacker of an `http://`
  upstream, or a project Owner who points a remote at a server of their own) and one request for the package
  through the remote or a virtual repository that lists it.
- **Impact:** One small request makes PostgreSQL run some hundred thousand statements in one transaction and
  leaves that many rows in the URL map, which no storage quota counts; repeated for many package names the
  table grows without a bound. No data is disclosed.
- **Fix recommendation:** Bound the entries the reader keeps and refuse the listing beyond it, as the stored
  listing then stays:
  ```go
  const maxListedVersions = 50_000
  if len(in.Versions) > maxListedVersions { return nil, notAListing(name, "it lists too many versions") }
  ```
- **Regression test:** `internal/formats/pub`, unit: `readUpstreamListing` of a generated listing with the bound
  plus one minimal entries is refused with 502; the bound itself passes. A few MiB at most if the bound is a
  package variable the test lowers to 3, then bytes.
- **Dependencies:** the same shape, one shared fix at the callers of `recordMappings`:
[SR-109](module-07-language-formats.md#sr-109),
  [SR-232](sweep-07-per-item-bound-without-sum-bound.md#sr-232);
  R-PUB-014, R-PUB-015, R-REPO-043

</details>

<a id="sr-052"></a>

### SR-052: A Cargo remote's index file is split into one slice header per line at every read, with no charge

- **Severity / CWE:** Medium / CWE-770
- **Status:** Confirmed (read: `readIndex`, `readLine`, `lineOf`, `PrepareFill`, `BeforeArtifact`,
  `handleRemoteIndex`; the sizes are computed, not measured)
- **Fixed:** 2026-12-23, by the change "a package's version list with millions of entries no longer takes a RubyGems, pub or
  Cargo remote's memory" (package SRF-DECODE-2; R-CARGO-001, R-CARGO-016, Q-ARCH-1588, Q-ARCH-1590). An index file has at most
  100,000 lines, read one at a time and charged; before, nothing of it was charged. Measured by the builder on a crafted file of
  1 MiB: 26.3 MB allocated before, 1.06 MB after. An index file may now have 64 MiB, not 16: `swc_core`'s on crates.io has 17.0
  MB and was refused.
- **Module:** Sweep: What a foreign document decodes to is not bounded by, or charged for, more than its byte size
- **Location:** `internal/formats/cargo/remote_index.go:47` (`readIndex`, `bytes.Split(doc, []byte("\n"))` at
  line 50), `:119` (`handleRemoteIndex`); `internal/formats/cargo/remote.go:183` (`PrepareFill`, no charge),
  `:160` (`lineOf`), `:251` (`BeforeArtifact`); `internal/formats/cargo/virtual.go:197`,
  `internal/formats/cargo/catalogue.go:202`, `internal/formats/cargo/hooks_remote.go:45`; bound
  `internal/formats/cargo/remote.go:42` (`MaxDocumentBytes`, 16 MiB)
- **Description:** `bytes.Split` allocates one 24-byte slice header per line before a line is looked at, and a
  line that is empty or that Quader cannot read is skipped afterwards. An index file of line feeds costs 24
  bytes per byte: 16 MiB make about 400 MiB. Nothing bounds the number of lines, and no reader charges
  `workmem`. A file of no line "is read as none", and one valid line among the empty ones is enough for a
  served file, so the document is stored. It is split again by the index route for every request, by
  `BeforeArtifact` for every `.crate` that is not stored, by the virtual merge and by the catalogue.
- **Trigger condition:** the upstream of a Cargo remote serves an index file of a crate with millions of
  empty lines. Every reader of the remote (or of a virtual repository over it) who asks for that index file
  or for a `.crate` of the crate starts the split; anonymous where the repository is public.
- **Impact:** about 400 MiB of heap per request outside the memory guard, 25 times the document; some ten
  parallel requests kill a replica.
- **Fix recommendation:** walk the lines with `bytes.Lines` (or `bytes.IndexByte` in a loop) and count them
  against a bound in `readIndex` (crates.io's largest file has a few thousand lines); refuse the file in
  `PrepareFill` above it.
- **Regression test:** `internal/formats/cargo`: `readIndex` of one valid line and 100,000 line feeds
  (100 KiB); assert the refusal at the new bound, or that `TotalAlloc` grew by less than twice the document.
  Kilobytes, milliseconds.
- **Dependencies:** [SR-024](module-08-os-and-infrastructure-formats.md#sr-024) (the same per-request parse of a stored upstream
  document); R-CARGO-015, R-CARGO-016, R-ARCH-028

<a id="sr-053"></a>

### SR-053: The line bound of a sums file or a manifest is compared after the whole file is split into lines

- **Severity / CWE:** Medium / CWE-770
- **Status:** Confirmed for the three parsers and their byte bounds (read: `parseSums` of Terraform, its callers
  `PrepareFill` and `verifyRelease`; `manifest.Parse` of Conan, `readManifest`, `storedManifest`; `parseSums`
  of CRAN's package reader with `MaxSumsBytes`). Not read: where in the Conan upload handler the deploy
  decision stands relative to `readManifest`, and the compression ratio the CRAN archive reader allows
- **Fixed:** 2026-12-23, by the change "a checksum list or manifest with millions of lines is refused before it is taken apart"
  (package SRF-DECODE-1; R-ARCH-028, R-TF-016, R-CONAN-012, R-CRAN-004, Q-ARCH-1555, Q-ARCH-1556). Terraform, Conan and CRAN
  count the lines before they split them, through the shared readers of `internal/formats/untrusted/walk.go`; an architecture
  test refuses a split of a whole text at line breaks in a format's code.
- **Module:** Sweep: What a foreign document decodes to is not bounded by, or charged for, more than its byte size
- **Location:** `internal/formats/terraform/mirror_docs.go:177` (`parseSums`: the split at line 183,
  `maxSumsLines` compared at line 184), `internal/formats/terraform/remote.go:184`,
  `internal/formats/terraform/mirror_verify.go:29`; `internal/formats/conan/manifest/manifest.go:64` (`Parse`:
  the split at line 71, `MaxLines` compared at line 72, the map sized by the lines at line 78),
  `internal/formats/conan/complete.go:49` (`readManifest`, an upload), `internal/formats/conan/fill.go:268`,
  `internal/formats/conan/copy.go:152`; `internal/formats/cran/pkgfile/sha256.go:107` (`parseSums`: the split
  at line 112, the bound at line 113), `internal/formats/cran/pkgfile/pkgfile.go:45` (`MaxSumsBytes`)
- **Description:** each of the three readers has a bound on its lines (1,024; 100,000; the archive's member
  bound) and a byte bound of 16 MiB, and each copies the file into a string and calls `strings.Split` before
  it compares the count. The split allocates a 16-byte header per line, so a file of line feeds within the
  byte bound costs the copy and 268 MiB to be told that it has too many lines. The correct form is in the
  repository: `internal/formats/deb/release/release.go:112` walks `strings.SplitSeq` and refuses at
  `MaxFiles` while it reads.
- **Trigger condition:** (a) Terraform: the upstream of a remote serves a `SHA256SUMS` of 16 MiB; read at
  the fill and again for every zip that is not stored. (b) Conan: a caller who uploads `conanmanifest.txt`
  to a local repository (deploy on the package), and a remote's upstream. (c) CRAN: an uploaded or fetched
  package whose `SHA256` or `MD5` member is 16 MiB of line feeds, which compresses to kilobytes.
- **Impact:** about 300 MiB of heap per request, uncharged, from a body of 16 MiB or less; (b) and (c) need
  only a deploy right, and parallel uploads multiply it.
- **Fix recommendation:** count while reading and stop at the bound:
  ```go
  n := 0
  for line := range strings.SplitSeq(text, "\n") {
      if n++; n > maxSumsLines { return nil, tooManyLines() }
      ...
  }
  ```
  or refuse on `strings.Count(text, "\n") > max` before the split. One helper in `internal/formats/untrusted`
  serves the three.
- **Regression test:** one case per package (`terraform`, `conan/manifest`, `cran/pkgfile`): a file of the
  line bound plus 100,000 line feeds; assert the refusal and by `TotalAlloc` that less than twice the file
  was allocated. Kilobytes, milliseconds.
- **Dependencies:** [SR-033](module-12-bastion.md#sr-033)
  (the same order of work and bound), [SR-024](module-08-os-and-infrastructure-formats.md#sr-024); R-TF-016, R-CONAN-017,
  R-CRAN-004

<a id="sr-054"></a>

### SR-054: A v2 APKINDEX is split into one slice header per paragraph before its signature is checked

- **Severity / CWE:** Medium / CWE-770
- **Status:** Confirmed (read: `apkindex.Read`, `readIndexMember`, `parse`, `entry`, `readIndexFile`,
  `verifyIndex`, `PrepareFill`, `indexReadCost`, `indexLimits`, `serveRemoteIndex`; the sizes are computed)
- **Fixed:** 2026-12-23, with SR-017, by the change "an Alpine or OpenWrt package index is checked against its signature before
  Quader reads an entry of it" (package SRF-APKIDX-1; R-APK-007, R-APK-015, Q-APK-81, Q-APK-82): the text is read entry by entry
  and never split, and the signature comes first. Measured by the builder on Alpine's `community` index: 51 ms to open and
  verify, 130 to 145 ms to decode. Found beside it, and fixed by the change "Alpine's community repository can be fetched
  through a remote again": Alpine writes a long list on several lines, and Quader refused the whole index for it. The gap this
  left, older than the package, closed with SRF-APKLINE-1 (Q-APK-4660): Quader too writes such a list on several lines.
- **Module:** Sweep: What a foreign document decodes to is not bounded by, or charged for, more than its byte size
- **Location:** `internal/formats/apk/apkindex/apkindex.go:179` (`parse`, `bytes.Split(text, []byte("\n\n"))`
  at line 181), `:142` (`readIndexMember`, `io.ReadAll` at line 160, of the member up to `UncompressedBytes`);
  `internal/formats/apk/remote.go:50` (`indexLimits`, 256 MiB and 100:1), `:198` (`indexReadCost`,
  `min(size*12, 512 MiB)` of the compressed size), `:202` (`verifyIndex`: the parse, then the keys);
  `internal/formats/apk/handlers_remote.go:35`, `internal/formats/apk/virtual.go:600`,
  `internal/formats/apk/exposed.go:138`
- **Description:** the reported flaw of the v3 reader has a sibling in the v2 reader. `APKINDEX` may inflate
  to 256 MiB, and `parse` splits it at every blank line before it reads an entry: 24 bytes of slice header
  per two bytes of text, about 3 GiB for a member of line feeds, which a file of 2.6 MiB reaches inside the
  100:1 ratio. An empty paragraph is skipped afterwards, so no entry has to be valid. The charge is twelve
  times the compressed size (31 MiB here). The split runs in `apkindex.Read`, which `verifyIndex` calls
  before it asks the keys, so `apk.upstreamKeys` do not protect it; the remote's index route runs the same
  read again for the stored document when the keys changed, and the virtual merge and an endpoint's cut read
  the stored index under the same charge.
- **Trigger condition:** the upstream of an apk remote (or whoever answers in its place) serves such an
  `APKINDEX.tar.gz`; any reader of the remote who asks for the index starts the fill. No signature is needed.
- **Impact:** the replica that fills the index is killed for lack of memory; the next request repeats it.
- **Fix recommendation:** walk the paragraphs without a slice of them (`bytes.Cut` in a loop, or
  `bytes.SplitSeq`), bound the entries, and verify the signature members over the raw member bytes before
  `parse` runs (the signed digest is taken in `Read` already, `m.Digests()`). Charge by `indexLimits`'s
  real bound, not by the compressed size.
- **Regression test:** `internal/formats/apk/apkindex`: an index whose `APKINDEX` member is 200,000 line
  feeds (the test's limits lowered); assert that `TotalAlloc` grew by less than three times the member.
  Kilobytes, milliseconds.
- **Dependencies:** [SR-017](module-08-os-and-infrastructure-formats.md#sr-017) (same entry points, same charge, same order of
  parse and signature check); H-4035, R-APK-015,
  R-APK-016

<a id="sr-216"></a>

### SR-216: The image layer check decodes a zstd layer with the window its frame declares

- **Severity / CWE:** Low / CWE-789
- **Status:** Suspicion (verified: `decompressor` opens the decoder with `WithDecoderMaxMemory(1<<31)` and no
  `WithDecoderMaxWindow`; the decoder of v1.20.2 then admits a window up to its default of 512 MiB,
  `framedec.go` lines 58 and 235; not verified: the resident size for a small layer, and what the analyser
  that reads the same layer afterwards allows)
- **Fixed:** 2026-12-23, with SR-035, by the change "a crafted image can no longer fill the image scanner's disk or keep it busy
  for minutes" (package SRF-IMG-1): a zstd layer opens with the shared window of 64 MiB (`untrusted.NewZstdReaderMax`), and the
  reader's entry in the architecture test's list of exceptions is gone.
- **Module:** Sweep: What a foreign document decodes to is not bounded by, or charged for, more than its byte size
- **Location:** `internal/vuln/imagescan/layout.go:343` (`decompressor`, line 356), `:274` (`checkLayer`)
- **Description:** the layer walk bounds the decompressed bytes and the entries of an image, and it is where
  "a decompression bomb ends" (R-VULN-036). Its zstd decoder has no bound on the window a frame declares, so
  a layer of kilobytes makes the scanner hold up to 512 MiB while it walks. The malware scanner's reader of
  the same kind of content bounds it (`internal/malware/unpack/unpack.go:262`, `NewZstdReaderWindow` with
  `MaxWindow`).
- **Trigger condition:** a caller with deploy on an OCI repository pushes an image with such a zstd layer,
  or the upstream of an OCI remote serves one; the image scan reads it.
- **Impact:** up to 512 MiB more memory per scanned layer in the process that checks the layout; scans that
  run side by side multiply it.
- **Fix recommendation:** `zstd.WithDecoderMaxWindow(64<<20)` and `zstd.WithDecoderLowmem(true)` in
  `decompressor`, a layer above it ending `CodeLayerFormat` or a code of its own.
- **Regression test:** `internal/vuln/imagescan`: a layer that is a zstd frame header declaring a window of
  256 MiB; `checkLayer` ends with a terminal `ScanError`. Bytes, microseconds.
- **Dependencies:** [SR-122](module-08-os-and-infrastructure-formats.md#sr-122),
  [SR-168](module-14-scanners-processes-format-host.md#sr-168); R-VULN-036

<a id="sr-217"></a>

### SR-217: The decoded form of an npm audit body is outside H-301's figure: names are counted after the decode

- **Severity / CWE:** Low / CWE-770
- **Status:** Confirmed (read: `readAuditBody`, the slot comment, H-301; the sizes are computed, not measured)
- **Fixed:** 2026-12-23, with SR-014, by the change "unpublishing an npm version checks the caller's permission before it reads
  the request" (package SRF-NPM-1; R-NPM-017): the names and versions of an audit body are counted while it is read (100,000
  names, 500,000 versions, 64 KiB for one text). Measured by the builder, a body of 17 KB compressed: 259 MiB of heap before, 43
  MiB after. The four slots together hold about 150 MiB at the default and 900 MiB at the setting's ceiling (derived); H-301
  states both, and that forwarding an audit also holds the text that is sent on.
- **Module:** Sweep: What a foreign document decodes to is not bounded by, or charged for, more than its byte size
- **Location:** `internal/formats/npm/handlers_audit.go:361` (`readAuditBody`: the decode into
  `map[string][]string` at line 398, `auditMaxNames` compared at line 404), `:136` (the slots' figure)
- **Description:** an audit body may inflate to ten times `npm.audit.maxBodySize` (10 MiB at the default).
  The inflated JSON is decoded whole into a map of names to version lists, and the bound of 100,000 names is
  compared when the map is built; the versions of one name have no bound. A list of empty strings costs 16
  bytes per 3 bytes, a map of short names about ten times its text, and the growing slices double it while
  they are built. One audit therefore holds some 60 to 140 MiB at the default where H-301 and the code's
  comment count 11 MiB, four slots some 250 to 550 MiB, and ten times that at the ceiling of 10 MiB.
- **Trigger condition:** a caller with read on an npm repository whose audits are answered or forwarded, an
  anonymous one where anonymous read is on; four parallel requests of 1 MiB (gzip) each.
- **Impact:** several hundred megabytes of a `packages` replica outside the memory guard at the default
  settings, more than five times what H-301 states.
- **Fix recommendation:** decode with a token loop that refuses at `auditMaxNames+1` names and at a bound of
  versions per name and in all (an audit of a large lock file names a few thousand), and charge the inflated
  bound to `workmem` before the decode.
- **Regression test:** `internal/formats/npm`: `readAuditBody` of `{"a":["","",...]}` with 200,000 versions
  and of 100,001 names; assert `npm_too_large` for both without the whole map built (by `TotalAlloc`).
  Kilobytes, milliseconds.
- **Dependencies:** [SR-014](module-07-language-formats.md#sr-014); H-301, Q-NPM-64, R-NPM-038

<a id="sr-218"></a>

### SR-218: Terraform and Ansible upstream documents are decoded by plain json.Unmarshal, with no bound on their values

- **Severity / CWE:** Low / CWE-770
- **Status:** Confirmed for the places read (`parseUpstreamVersions`, `parseModuleVersions`,
  `parseUpstreamDownload` of Terraform; `parseRoleVersions`, `renderRoleLookup`, `parseUpstreamCollection` of
  Ansible). Not read: the other plain decodes of the two formats (18 in `internal/formats/terraform`, 73 in
  `internal/formats/ansible`), `galaxydoc`, and VS Code extensions' (30)
- **Fixed:** 2026-12-23, with SR-024, by the change "a very long version list of an upstream no longer slows down Terraform,
  PyPI, Go, Conan and CRAN remotes" (package SRF-LISTS-1; R-TF-016, R-TF-017, R-ANS-020, Q-ARCH-1583). Terraform's lists are
  read entry by entry, and a role lookup, a role's version list and a collection document of Ansible hold at most 500,000 JSON
  values; Galaxy's largest page has 40,391. What stays: four other readers of Ansible's role documents do not count yet; the
  plan's follow-up SRF-ANSROLES-1 takes them.
- **Module:** Sweep: What a foreign document decodes to is not bounded by, or charged for, more than its byte size
- **Location:** `internal/formats/terraform/mirror_docs.go:40` (`parseUpstreamVersions`, line 42),
  `internal/formats/terraform/remote_modules.go:213` (`parseModuleVersions`, line 215),
  `internal/formats/terraform/provider_docs.go:44` (`providerVersionJSON`, 64 bytes);
  `internal/formats/ansible/remote_docs.go:150` (`parseRoleVersions`, lines 152 and 157), `:261`
  (`renderRoleLookup`, lines 263 and 268); bounds `internal/formats/terraform/mirror_docs.go:23` and
  `internal/formats/ansible/format.go:38` (16 MiB each)
- **Description:** the shared decoder `untrusted.UnmarshalJSON` scans a document for its depth and its number
  of values before a decoder builds anything (`CheckJSON`, Q-ARCH-217). These readers of upstream documents
  call `json.Unmarshal` directly, so only the byte bound holds: a list of `{}` elements costs 3 bytes per
  element and decodes to a struct of 64 bytes (Terraform's version) or to an allocated map and a pointer
  (Ansible's `[]map[string]json.RawMessage`), about twenty times the document, some 350 MiB for 16 MiB, twice
  that while the slice grows. No path charges `workmem`, and the stored document is decoded again for every
  request of the list (the reported quadratic search runs on the same result).
- **Trigger condition:** the upstream of a Terraform or an Ansible remote serves a version list or a role
  page of 16 MiB with millions of empty elements; every reader of the route decodes the stored copy again.
- **Impact:** several hundred megabytes of heap per request outside the memory guard.
- **Fix recommendation:** decode upstream documents through `untrusted.UnmarshalJSON` with `JSONMembers` set
  to what the document may hold (thousands), and bound the elements of the version lists by a count, as the
  reported fix for the quadratic search proposes. An arch test that forbids `json.Unmarshal` on the
  parameters of `PrepareFill` and `Rewrite` keeps it so.
- **Regression test:** `internal/formats/terraform` and `internal/formats/ansible`: each parser fed
  `[{},{},...]` of 200,000 elements inside its envelope; assert the refusal. Kilobytes, milliseconds.
- **Dependencies:** [SR-024](module-08-os-and-infrastructure-formats.md#sr-024),
  [SR-012](module-06-registry-formats-and-uploads.md#sr-012), [SR-025](module-08-os-and-infrastructure-formats.md#sr-025);
  Q-ARCH-217, R-ARCH-028, H-2473

Reported here as well and kept with another module's finding of the same flaw: "An xz archive.rds of a CRAN upstream is decoded
with the dictionary its header declares" in [SR-018](module-08-os-and-infrastructure-formats.md#sr-018).

## Documented gaps the review met again

Gaps the project has already written down (an `H-` id, a decision), met again in the code. They are not findings.

| Documented as | What | Severity | Where |
|---|---|---|---|
| H-301 (`docs/security/data-and-secret-flow.md`) | a replica holds up to four audit bodies in memory, outside the memory guard; the figure leaves out the decoded map (see the finding) | Low | `internal/formats/npm/handlers_audit.go:136` |
| H-4500 (`docs/spec/formats/cran.md`) | a read of an upstream `archive.rds` holds the whole value, some 700 MB at the bounds | Low | `internal/formats/cran/rds/read.go:33` |
| H-4035 (`docs/spec/formats/alpine.md`) | the connection test reads an upstream's index outside the memory guard | Low | `internal/formats/apk/remote.go:198` |
| H-1730 (`docs/security/remote-curation.md`) | a catalogue call holds a whole upstream document in memory | Low | `internal/formats/cargo/catalogue.go:202`, `internal/formats/pub/catalogue.go:224` |
| H-2473 (`docs/security/ansible-documentation.md`) | a full answer of a remote's `docs-blob/` reads and parses the stored document, up to 42 MB | Low | `internal/formats/ansible/remote.go:188` |
| H-2465 (`docs/security/import.md`; closed by GAP-37 on 2026-12-26) | a source's package document of up to 256 MiB is decoded with no bound on its members | Low | `internal/importer/npm.go:271` |
| Q-ARCH-1080 (`docs/spec/architecture.md`) | work outside a request (a fill's flight, a job) carries no ticket and charges nothing; the heap gate bounds it | Info | `internal/workmem/workmem.go:30` |
| Q-NUGET-107 (`docs/spec/formats/nuget.md`) | the decode of a version list whole is named as the rejected option, for the mirror plan only | Info | `internal/formats/nuget/remote/versionlist.go:13` |

## Checked and found sound

| Defence | Where |
|---|---|
| The ETF decoder checks a declared count against the bytes left before it allocates, bounds depth, and reads 64 KiB at most | `internal/formats/hex/etf/decode.go` |
| A Debian release walks its checksum lines with `strings.SplitSeq` and refuses at `MaxFiles` while it reads | `internal/formats/deb/release/release.go:112` |
| `VersionListBounded` decodes a version list entry by entry and refuses at the bound before it builds them | `internal/formats/nuget/remote/versionlist.go` |
| A Xet chunk declares at most 128 KiB decoded and 256 KiB stored; a xorb at most 8,192 chunks and 64 MiB; the LZ4 output is stopped at the declared length | `internal/formats/huggingface/xet/chunk.go`, `xorb.go` |
| conda: the shard index and a shard inflate to at most 64 MiB (so the zstd window is at most that), a map's declared count reserves at most 4,096 entries, the classic index is streamed with a window bound | `internal/formats/conda/remote.go:396-447`, `internal/formats/conda/repodata/shards.go:478-486` |
| The zstd frames `Describe` and `RelocatePrimary` read are entries Quader wrote, capped at 64 MiB | `internal/formats/rpm/repodata/describe.go:95`, `attached.go:97` |
| The tar reader's zstd and xz codecs bound the window and the dictionary by `UncompressedBytes`; bzip2 holds one block | `internal/formats/untrusted/tar_codec.go` |
| The NuGet package scan refuses an entry count above `MaxEntries` and a central directory smaller than its entries before it reserves the records | `internal/formats/nuget/nupkg/scan.go:53-69` |
| The unsigned-bytes reader of a NuGet signature takes a 16-bit count, refuses zip64 and bounds the central directory | `internal/signatures/scheme/nugetcms/unsigned.go:70-138` |
| The PDB reader bounds the stream directory to 64 MiB and reads fixed sizes of the two streams it needs | `internal/formats/nuget/symbols/pdb.go:186-250` |
| A Git pack's object count is compared with its bound before the map and the slice are sized by it | `internal/formats/terraform/git_pack.go:118-122` |
| Go: `@v/list`, `@latest` and `.info` are bounded to 1 MiB, the `.info` decode runs through `untrusted.UnmarshalJSON` | `internal/formats/go/remote.go:133-170`, `upstream_versions.go:24` |
| Conan: a JSON answer is bounded to 4 MiB, decoded through `untrusted.UnmarshalJSON`, charged three times its bytes | `internal/formats/conan/documents.go:136`, `remote.go:198` |
| Maven: `maven-metadata.xml` is read through `untrusted.UnmarshalXML` with the format's limits | `internal/formats/maven/metadata/read.go:68` |
| generic: the one stored document, a name, is bounded to 12 KiB | `internal/formats/generic/remote.go:72` |
| OCI remote: a manifest, a tags list and a catalog are bounded to 4 MiB and parsed within R-OCI-020's limits | `internal/formats/oci/remote.go:546-584`, `:670` |
| PyPI: a provenance is bounded to 256 KiB and decoded through `untrusted.UnmarshalJSON` | `internal/formats/pypi/remote.go:247` |
| Helm `Chart.yaml` (128 KiB), a model card's front matter (64 KiB), a provenance file and `meta/runtime.yml` are YAML of bounded bytes; node counts are checked on the walk | `internal/formats/helm/chart/decode.go:35`, `internal/formats/huggingface/card.go:127`, `internal/formats/chartarchive/provenance.go:70`, `internal/formats/ansible/collection/runtime.go:21` |
| `.PKGINFO` of an apk package is bounded by `ManifestEntryBytes` before it is split | `internal/formats/apk/apkfile/apkfile.go:231` |
| The scanner's analysis body is bounded as sent and as decoded and written to disk in steps, not held | `internal/vuln/scanner/detect.go:227` |
| A Bastion catalogue document is inflated to at most its declared size and held to its SHA-256; a frame's gzip size is validated before the buffer is made | `internal/bastion/catalogue/state.go:245-270`, `internal/bastion/iface/catalogue.go:770-790` |
| The sitemap that is inflated without a bound is the Bastion's own rendering | `internal/bastion/gui/crawl.go:328` |
| The member index a Debian virtual build reads from the store is Quader's own, read through `untrusted.Limit` | `internal/formatdata/deb/virtual_build.go:650-666` |
| The remote query reads an answer through the engine's limit reader and the charge | `internal/proxy/query.go:339-343` |
| The advisory change file is read through `io.LimitReader` | `internal/vuln/sync/fetch.go:340` |

## Not reviewed

The places of this class the reviewer listed and did not read.

| Not read | Why |
|---|---|
| `PrepareFill`, `Rewrite` and the catalogue of hex, composer, huggingface, ollama, rpm, helm and npm beyond what the reported findings cite; VS Code extensions (`internal/formats/vsx`, 30 plain JSON decodes under an 8 MiB bound and a charge of three times the bytes) | reported by the module reviewers, or time |
| NuGet `ParseVulnIndex`, `VulnPage`, the v2 feed reader and `remote/catalog.go` | time |
| PyPI `index.Parse` (64 MiB) and npm `remote.Parse` and `remote.Check` (128 MiB) for their memory per element; the reported finding counts their rows | time |
| The remaining plain `json.Unmarshal` and `json.NewDecoder` sites of `internal/formats` and `internal/formatdata` (about 480 of 572) | time; read by format where a parser of an upstream document was found |
| `internal/formatdata/*/remote_parse.go` and `*_build.go` other than Debian's readers named above | time |
| `mirror*.go` and `virtual*.go` merges of every format (only the call sites of the parsers found were followed) | time |
| `internal/malware/unpack`, `internal/malware/modelcheck` (the `make` sites of `gguf.go`, `tar.go`, `modelcheck.go`, `pickle.go`) | read by module 14's reviewers; not read again |
| `internal/backup/storagekeys.go:75`, `internal/backup/restore`, `internal/agent`, `internal/bastionmain/catalogue/builder.go:960`, `internal/proxy/metadata.go` (`fillDocument`, `bytesOf`), `internal/importer/order.go`, `journal.go` | held by reported findings or documented gaps; not read again |
| The resident memory of a declared xz dictionary or zstd window, and every size in the findings | not verifiable statically; computed from the types, not measured |
| Where the Conan upload decides deploy relative to `readManifest` | time |

## Notes

The findings share two fix sites. (1) A helper in `internal/formats/untrusted` that walks the lines of a
document and refuses at a count serves the RubyGems, Cargo, apk, Terraform, Conan and CRAN readers; the
Debian release reader already has the form. (2) A streaming JSON list reader with an element bound (the form
of `VersionListBounded`) serves NuGet, pub, Terraform, Ansible and the npm audit body.

Sizes in the findings are computed from Go's type sizes (a string header 16 bytes, a slice header 24, the
struct sizes named) and from how `strings.Split`, `bytes.Split` and `encoding/json` allocate; none was
measured, as the review ran no code.

The sweep listed about 230 sibling places (25 `PrepareFill`, about 20 `Rewrite` and `BeforeArtifact` that
parse, 49 decompressor sites outside `internal/formats/untrusted`, 31 `workmem.Charge` sites, 21 YAML
decodes, about 45 allocations sized by a count, 25 whole-document splits, 16 `io.ReadAll` without a limit
on the line outside generated code) and read about 105 of them; the rest is in `Not covered`.
