# Security review · module 8: OS and infrastructure formats

Part of the [security review report](../SECURITY_REPORT.md): what 4 rounds of review found in this module at the code of commit
`4cbed434e1`. Static reading only; nothing was built, run or changed. A finding stands as its reviewer wrote it and was not
checked a second time. The module reached the bound of four rounds while its last reviewer still named unread parts: they stand
under [Not reviewed](#not-reviewed).

## Scope

Scope: `internal/formats/{deb,rpm,apk,conda,ansible,terraform,generic,catalog,clamav}`,
`internal/formatdata/{deb,rpm,ansible,terraform}`; `docs/security/{deb-*,ansible*,terraform}.md`.
Focus: parsers of hostile archives and binaries (lengths from the file used for allocation, offsets, entry counts, bombs,
recursion, panics, links, traversal where anything is written to a path); field injection from an uploaded package into a
generated index (deb `Packages`/`Release`, rpm repodata, `APKINDEX`, conda `repodata.json`, Galaxy and Terraform registry JSON);
index signing (key, algorithm; every RSA, DSA, SHA-1, MD5 use and whether the ecosystem forces it); pool and by-hash paths;
generic repositories (served type and disposition); Terraform download URLs and discovery; Ansible collection parsing and doc
generation; remote and mirror modes (trust in upstream indexes, signature and by-hash verification, URL rewriting);
authorization on upload and delete.

## Findings

12 Medium · 11 Low.

| ID | Severity | Status | Title |
|---|---|---|---|
| [SR-015](#sr-015) | Medium | Confirmed | An RPM header's file list expands to gigabytes of path strings |
| [SR-016](#sr-016) | Medium | Confirmed | An RPM header's string arrays are walked once per index entry before overlaps are refused |
| [SR-017](#sr-017) | Medium | Confirmed | A v3 apk index makes its reader allocate by the declared count and copy one blob per entry |
| [SR-018](#sr-018) | Medium | Suspicion | xz streams of uploads and upstream answers are decoded with the dictionary their header declares |
| [SR-019](#sr-019) | Medium | Confirmed | An RPM whose header ARCH ends in a dot is stored without a decision on its package, version or path |
| [SR-020](#sr-020) | Medium | Confirmed | A module metadata file is parsed into a whole YAML node tree, an upload's and a virtual's remote member's |
| [SR-021](#sr-021) | Medium | Confirmed | The rows of an upstream's primary are collected in memory up to the 4 GiB the file may decompress to |
| [SR-022](#sr-022) | Medium | Confirmed | Members of an uploaded conda index.json reach the shared repodata.json byte for byte |
| [SR-023](#sr-023) | Medium | Confirmed | A classic conda record is held to its file name by a case-insensitive, last-wins reading of its name |
| [SR-024](#sr-024) | Medium | Confirmed | A Terraform upstream's version list is deduplicated by a linear search per entry, at every request |
| [SR-025](#sr-025) | Medium | Confirmed | An entry that names one documentation fragment many times multiplies the fragment's notes before any bound |
| [SR-026](#sr-026) | Medium | Confirmed | A changelog entry of one URL and trailing parentheses costs quadratic time in the changelog renderer |
| [SR-115](#sr-115) | Low | Confirmed | A v3 apk package whose dependency name holds an operator is stored and stops its directory's index |
| [SR-116](#sr-116) | Low | Suspicion | The archive of a Git commit's tree has no bound on its expanded bytes |
| [SR-117](#sr-117) | Low | Suspicion | Terraform's publish routes decide the package's deploy right after the body is spooled and parsed |
| [SR-118](#sr-118) | Low | Suspicion | Terraform repositories sign with a generated RSA key although the clients are said to read ECDSA |
| [SR-119](#sr-119) | Low | Suspicion | A second location element of an upstream package survives the relocation in a virtual RPM repository |
| [SR-120](#sr-120) | Low | Suspicion | Ansible MANIFEST.json and FILES.json are decoded with case-insensitive, merging member names |
| [SR-121](#sr-121) | Low | Confirmed | apk v3 indexes are signed with RSA, and an RPM remote takes SHA-1 as a file's only binding |
| [SR-122](#sr-122) | Low | Suspicion | Zstandard streams of upstream metadata are decoded with the window their frame declares |
| [SR-123](#sr-123) | Low | Suspicion | A conda remote without a shard index scans its whole classic index for every file it has not stored |
| [SR-124](#sr-124) | Low | Confirmed | Text of an Ansible upstream or upload reaches PostgreSQL with NUL characters and an unbounded content name |
| [SR-125](#sr-125) | Low | Confirmed | Text of an apk package, a conda about file and an RPM's SOURCERPM reaches PostgreSQL unchecked |

<a id="sr-015"></a>

### SR-015: An RPM header's file list expands to gigabytes of path strings

- **Severity / CWE:** Medium / CWE-789
- **Status:** Confirmed (read: the reader's bounds, `readFiles`, the upload path up to the read; not run)
- **Fixed:** 2026-12-25, in two halves. The reader, on 2026-12-23, by the change "reading an RPM package's header takes no more
  memory and time than the header's own size allows" (package SRF-RPMHDR-1; R-RPM-003, Q-RPM-206, Q-RPM-207): it sums the joined
  paths before the first one is made, refuses more than 64 MiB with 422 `rpm_malformed`, and charges the replica's memory guard
  before it allocates. The renderer of the metadata, by the change "an RPM package whose file or dependency lists are large no
  longer fills the server's memory when it is uploaded" (package SRF-RPMREPO-1; R-RPM-005, Q-RPM-1750): each entry is written
  straight into its compressed form, so what rendering holds no longer grows with it. The builder measured two entries of 40
  MiB: 274 MiB allocated before, 6 MiB now. Unit tests hold both. What stays is the gap H-5068 of
  [rpm.md](../../spec/formats/rpm.md): the members of a virtual repository's root together may pass the bounds of its merge. The
  entry of one package is held to the bounds of Quader's own readers by the follow-up SRF-RPMSELFREAD-1 (Q-RPM-2900), the lists
  of one local root by SRF-RPMROOTSUM-1 (Q-RPM-4250).
- **Module:** OS and infrastructure formats
- **Location:** `internal/formats/rpm/rpmfile/rpmfile.go:451` (`readFiles`, line 487), bounds at
  `internal/formats/rpm/rpmfile/rpmfile.go:19`; callers `internal/formats/rpm/upload.go:238` (`read`),
  `internal/formats/rpm/upload.go:95` (`Inspect`), `internal/signatures/scheme/openpgp/rpm.go:43` (`rpmHeader`)
- **Description:** `readFiles` builds one string per file as `dirs[idx[i]] + base[i]`. The header bounds are
  per value only: at most 1,000,000 entries of a tag (`MaxIndexEntries`) and 64 KiB per string
  (`MaxStringBytes`), inside a header of at most 32 MiB. A file list may name one directory of 64 KiB and
  point a million one-byte base names at it. The store then holds about 12 MiB (64 KiB of DIRNAMES, 2 MiB of
  BASENAMES, 4 MiB of DIRINDEXES, 2 MiB of FILEMODES, 4 MiB of FILEFLAGS), and `readFiles` allocates a
  million strings of 64 KiB each: about 64 GiB. Nothing bounds the sum of the joined paths, and the three
  rendered entries of `repodata.Render` would copy them again.
- **Trigger condition:** a caller who passes the route's deploy check on a local RPM repository and whose
  file name is the package's own (`publish` authorizes the name, then spools and reads). One upload of
  about 12 MiB. Not verified: whether the signature worker reaches the same reader for a package a remote
  fetched (`rpmHeader` calls `rpmfile.Read` on the stored blob; its callers are another module's).
- **Impact:** the replica that reads the package is killed for lack of memory; repeated uploads keep an
  installation down. Every project of the installation is hit, not only the repository written to.
- **Fix recommendation:** bound the expanded file list in `readFiles` before it allocates: the sum of
  `len(dirs[idx[i]]) + len(base[i])` over all files at most a constant (for example the header bound,
  32 MiB), and refuse with `malformed("header", ...)`. Compute the sum in a first pass over `idx`.
  ```go
  var total int
  for i := range base {
      if idx[i] >= uint64(len(dirs)) { return malformed(...) }
      if total += len(dirs[idx[i]]) + len(base[i]); total > MaxHeaderBytes { return malformed(...) }
  }
  ```
- **Regression test:** `internal/formats/rpm/rpmfile`: a header built in memory with one directory name of
  1 KiB and 100 base names under a lowered bound (make the bound a package variable as `debfile.bounds`
  is); assert `ErrMalformed`. Bytes, microseconds.
- **Dependencies:** same reader, same fix site as
  [SR-016](#sr-016); R-RPM-003

<a id="sr-016"></a>

### SR-016: An RPM header's string arrays are walked once per index entry before overlaps are refused

- **Severity / CWE:** Medium / CWE-407
- **Status:** Confirmed (read: `readHeader`, `check`, `checkStrings`, `checkOverlap` and the callers; the
  run time is computed, not measured)
- **Fixed:** 2026-12-23, by the change "reading an RPM package's header takes no more memory and time than the header's own size
  allows" (package SRF-RPMHDR-1; R-RPM-003). The walk adds up the bytes each entry covers and refuses the header once the sum
  passes its data store, so it ends within twice the store.
- **Module:** OS and infrastructure formats
- **Location:** `internal/formats/rpm/rpmfile/header.go:44` (`readHeader`, loop at line 69, overlap check
  at line 83), `internal/formats/rpm/rpmfile/header.go:132` (`checkStrings`);
  `internal/formats/rpm/upload.go:238` (`read`, no context), `internal/formats/rpm/upload.go:95`
- **Description:** `readHeader` checks every index entry on its own and refuses overlapping data only after
  the loop. An entry of the type STRING_ARRAY or I18NSTRING may declare up to 1,000,000 strings, and
  `checkStrings` walks that many NUL-ended strings. A header of 32 MiB holds up to 1,000,000 index entries
  (16 MiB) and a store of 16 MiB; with every entry a string array at the same offset over a store of NUL
  bytes, the loop runs 10^12 steps before `checkOverlap` would refuse the header. The walk reads no input
  and looks at no context, so neither the reader's deadline of `Inspect` (`readerCtx` only guards reads)
  nor the end of the request stops it; `read` of the publish passes no context at all.
- **Trigger condition:** the same caller as in the finding above: deploy on a local RPM repository, one
  upload of about 32 MiB. A handful of parallel uploads occupy every core of a replica for more than an
  hour (about 5 ns per step assumed).
- **Impact:** CPU exhaustion of the replicas that take uploads; requests of every tenant slow down or time
  out. The goroutine cannot be cancelled.
- **Fix recommendation:** bound the work before it is done. Strings that do not overlap need one byte each,
  so the sum of the counts of all string entries can never pass the store's size: keep a running total in
  `readHeader` and refuse when it passes `len(h.store)`. Alternatively sort the entries by offset and
  refuse an entry that starts before the end of the one before it, inside the loop.
  ```go
  if strings(e.typ) { if walked += uint64(e.count); walked > uint64(len(h.store)) { return malformed } }
  ```
- **Regression test:** `internal/formats/rpm/rpmfile`: a header of 2,000 index entries, each a string array
  of 2,000 strings at offset 0 of a 2,000-byte store of NULs; assert `ErrMalformed` and, with a counter in
  a test hook or a bound on `testing.AllocsPerRun`/elapsed steps, that fewer than 10,000 strings were
  walked. Kilobytes, milliseconds.
- **Dependencies:** [SR-015](#sr-015); R-RPM-003

<a id="sr-017"></a>

### SR-017: A v3 apk index makes its reader allocate by the declared count and copy one blob per entry

- **Severity / CWE:** Medium / CWE-789
- **Status:** Confirmed (read: `readFile`, `ReadIndex`, `info`, `slots`, the budget, `PrepareFill` and
  `verifyIndex`; the sizes are computed, not measured)
- **Fixed:** 2026-12-23, by the change "an Alpine or OpenWrt package index is checked against its signature before Quader reads
  an entry of it" (package SRF-APKIDX-1; R-APK-015, R-APK-016, R-APK-018, Q-APK-81, Q-APK-82, Q-APK-83). The signature is
  checked before an entry is read. What the entries decode to is spent from a budget of 256 MiB before it is built, and it stays
  charged to the replica's memory while the entries are used; an identity or a commit has at most 64 bytes. Measured by the
  builder before the fix: 500 references to one package in a file of 3 KB took 2.5 MB, a list of 10,000 empty entries 3.8 MB
  before its refusal. The largest index known, Alpine's `community` with 22,543 packages, spends 40 MiB. The 64 bytes are read
  in apk-tools' source, not run. What stays: H-4035, the connection test reads an index uncharged; the decode of an uploaded v3
  package and the copies a virtual's merge makes are uncharged too (GAP-55 of [the gaps plan](../plans/gaps-plan.md)).
- **Module:** OS and infrastructure formats
- **Location:** `internal/formats/apk/adb/decode.go:98` (`ReadIndex`, `make` at line 120),
  `internal/formats/apk/adb/decode.go:145` (`info`, line 180), `internal/formats/apk/adb/adb.go:108`
  (`newDoc`, the budget counts slots, not bytes); entry `internal/formats/apk/remote.go:166`
  (`PrepareFill`), `internal/formats/apk/remote.go:202` (`verifyIndex` parses, then verifies),
  `internal/formats/apk/virtual.go:604`, `internal/formats/apk/exposed.go:142`
- **Description:** two allocations of `ReadIndex` grow with a number the file declares and not with its
  bytes. (1) `ix.Packages = make([]apkfile.Info, 0, len(pkgs))` reserves about 350 bytes per element of
  the package array before the first element is decoded; an array costs four bytes per element in the
  block, a factor of about 88. An ADB block may be 256 MiB (`indexLimits`), which a deflated `ADBd` file
  of about 2.6 MiB reaches inside the 100:1 ratio: about 22 GiB reserved. (2) `info` writes
  `i.Commit = hex.EncodeToString([]byte(commit))` for every element. The budget of `doc` counts the slots
  of arrays and objects, so many array elements may point at one object, and that object at one large
  blob: every element gets its own hex copy of twice the blob's size. A block of B bytes yields about
  B/12 elements times 4B/3 bytes, B squared over nine: about 1 GiB for a block of 100 KiB, over 100 GiB
  for one of 1 MiB. `workmem.Charge(indexReadCost(size))` charges at most twelve times the file's size
  and does not bound either. The parse runs before the signature check (`verifyIndex`), so the keys of
  `apk.upstreamKeys` do not protect it.
- **Trigger condition:** the upstream of an apk remote repository (or whoever answers in its place: a
  plain-HTTP upstream, a repository administrator who points a remote at a host of their own) serves a
  `Packages.adb` or an OpenWrt `packages.adb` built this way; any reader of the remote who asks for the
  index starts the fill. No credential on Quader is needed by the upstream. Not read: the path of the
  connection test (H-4035 says it reads the index outside the memory guard).
- **Impact:** the replica that fills the index is killed for lack of memory; the fill is repeated by the
  next request, so the installation stays down while the upstream serves the file.
- **Fix recommendation:** grow `ix.Packages` by `append` without the capacity (or cap it at the budget
  divided by the smallest object), and charge blob bytes that are copied against a byte budget of the
  document: `commit` is a hash, so bound it (`len(commit) > 64` is an error) before the hex copy. Also
  spend the budget per blob read so that shared references cannot multiply any future copy.
- **Regression test:** `internal/formats/apk/adb`: a hand-built index block of a few kilobytes whose
  package array holds 500 references to one info object with a 1 KiB repo-commit blob; assert a refusal
  (`apkfile.InvalidIndex`). A second block with an array of 10,000 null elements; assert a refusal and,
  by `testing.AllocsPerRun` or a size check, that no slice of 10,000 `Info` was made. Kilobytes,
  milliseconds.
- **Dependencies:** H-4035, H-4154 (`docs/spec/formats/alpine.md`); R-APK-015, R-APK-016

<a id="sr-018"></a>

### SR-018: xz streams of uploads and upstream answers are decoded with the dictionary their header declares

- **Severity / CWE:** Medium / CWE-789
- **Status:** Suspicion (verified: the four call paths below reach the xz module's own reader, and the
  module's `lzmafilter.go` and `lzma/decoderdict.go` of v0.5.17 allocate the declared dictionary, which
  `docs/spec/formats/debian.md` Q-DEB-141 states too; not verified: how much of it becomes resident
  memory at run time, which decides between a slowed and a killed replica)
- **Fixed:** 2026-12-23, by the change "a small compressed file can no longer make Quader reserve gigabytes of memory to unpack
  it" (package SRF-STREAM-1; R-ARCH-028, Q-ARCH-1560, Q-ARCH-1561). The builder showed the suspicion: an xz stream of 120 bytes,
  four blocks declaring 4 GiB each, took 8.6 GB resident in the module's reader. Every xz and Zstandard reader of
  `internal/formats/untrusted` refuses a declared window past 64 MiB before it allocates, the dictionaries of one xz stream are
  bounded together, and an architecture test (`CheckDecoders`) names any other file that opens a decoder.
- **Module:** OS and infrastructure formats
- **Location:** `internal/formats/deb/debfile/debfile.go:162` (`decompress`, line 173, the control archive
  of an uploaded .deb), `internal/formats/rpm/repodata/stream.go:63` (`Decompress`, an upstream's
  metadata file), `internal/formatdata/deb/remote_parse.go:534` (an upstream's index),
  `internal/formats/terraform/module_transcode.go:76` (`transcode`, line 83, `xz.NewReader` directly);
  the shared reader `internal/formats/untrusted/xz.go:22` (`NewXZReaderMax`)
- **Description:** the xz module allocates the LZMA2 dictionary a block header declares, up to 4 GiB,
  before it decodes a byte. The project knows this and built `untrusted.NewXZBlocksReader`, which refuses
  a dictionary above a bound, for the data archive of a .deb (R-DEB-039, `deb-contents.md` row 2). The
  four readers above still use the module's reader: three through `untrusted.NewXZReaderMax`, which caps
  the output bytes only, and the Terraform transcoding through `xz.NewReader` with no project reader at
  all. A stream of a few hundred bytes therefore asks for 4 GiB per block; a stream of many blocks asks
  again for every block.
- **Trigger condition:** (a) a deployer of a local Debian repository uploads a .deb whose member is
  `control.tar.xz` (read at the upload, before the package's deploy right is decided by name);
  (b) the upstream of an RPM or Debian remote serves an `.xz` metadata or index file; (c) the download
  answer of a Terraform remote's upstream names a `tar.xz` location, which the remote transcodes.
- **Impact:** memory pressure up to the death of the replica, by one small file; with (b) and (c) from
  outside the installation.
- **Fix recommendation:** read every untrusted xz stream through the blocks reader with a dictionary
  bound (64 MiB as in `debfile.MaxDictionary`): make `NewXZReaderMax` call `newXZBlocks(r, max, maxDict,
  true)` and replace `xz.NewReader(raw)` in `transcode` by it. An arch test that forbids
  `xz.NewReader` outside `internal/formats/untrusted` keeps it so.
- **Regression test:** `internal/formats/untrusted`: the 4 GiB-dictionary stream of the existing test of
  `NewXZBlocksReader` (Q-DEB-141 names it) fed to `NewXZReaderMax`; assert `IsTooLarge`. One case each in
  `debfile` (a .deb with such a `control.tar.xz`) and `terraform` (`transcode`). Bytes, milliseconds.
- **Dependencies:** R-DEB-034, R-DEB-039, Q-DEB-141, Q-TF-110

<details>
<summary>The same flaw as sweep 4 reported it: "An xz archive.rds of a CRAN upstream is decoded with the dictionary its header declares"</summary>

The duplicate check's note: The sweep's finding is a fifth caller of the same shared reader `NewXZReaderMax`
(internal/formats/untrusted/xz.go:22) with the same fix site; the kept finding takes over that call path
(internal/formats/cran/rds/read.go:104, line 117, reached from `readUpstreamArchive`, `PrepareFill` and the catalogue), its
regression case in internal/formats/cran/rds and the dependencies H-4500 and R-CRAN-018.

- **Severity / CWE:** Medium / CWE-789
- **Status:** Suspicion (verified: `rds.Read` hands an xz stream to `untrusted.NewXZReaderMax`, which calls the
  xz module's `NewReader`; `lzmafilter.go` and `lzma/decoderdict.go` of v0.5.17 allocate the declared
  dictionary, `make([]byte, size+1)`, up to 4 GiB, before a byte is decoded; not verified: how much of it
  becomes resident memory at run time)
- **Module:** Sweep: What a foreign document decodes to is not bounded by, or charged for, more than its byte size
- **Location:** `internal/formats/cran/rds/read.go:104` (`decompress`, `NewXZReaderMax` at line 117), `:89`
  (`Read`); `internal/formats/cran/upstream.go:329` (`readUpstreamArchive`), `:326` (`readArchiveCost`),
  `:493` (the charge in `upstreamArchiveOf`); `internal/formats/cran/remote.go:196` (`PrepareFill`),
  `internal/formats/cran/catalogue.go:150`; the shared reader `internal/formats/untrusted/xz.go:22`
- **Description:** the RDS reader picks its decompressor by the stream's first bytes, as R does, and takes
  xz through the shared reader that caps the output only. The reported finding on that reader lists four
  call paths; this is a fifth. The 256 MiB of `rds.DefaultLimits` bound the inflated stream, not the
  dictionary a block header declares, and `readArchiveCost` charges 24 times the file's size, a few
  kilobytes for a file of a few hundred bytes.
- **Trigger condition:** the upstream of a CRAN remote serves `src/contrib/Meta/archive.rds` as an xz stream
  whose block declares a large dictionary; read at the fill and by the catalogue.
- **Impact:** up to 4 GiB asked for per block by a file of a few hundred bytes, from outside the
  installation, in the fill's flight where no ticket is charged.
- **Fix recommendation:** the fix of the shared reader (`NewXZReaderMax` over `newXZBlocks` with a
  dictionary bound of 64 MiB) closes this path with the others; until then call
  `untrusted.NewXZBlocksReader(br, max, 64<<20)` in `decompress`.
- **Regression test:** `internal/formats/cran/rds`: the 4 GiB-dictionary stream of the test of
  `NewXZBlocksReader` fed to `rds.Read`; assert `errs.TooLarge`. Bytes, milliseconds.
- **Dependencies:** [SR-018](#sr-018) (one fix site), [SR-041](module-18-formats-added-later.md#sr-041); H-4500, R-CRAN-018,
  Q-DEB-141

</details>

<a id="sr-019"></a>

### SR-019: An RPM whose header ARCH ends in a dot is stored without a decision on its package, version or path

- **Severity / CWE:** Medium / CWE-863
- **Status:** Confirmed (read: `publish`, `checkVersion`, `fileName`, `fileForm`, `parsePath`, `Classify`, the
  host's `recheck` and `commit`, the dispatcher's coarse check; not run)
- **Fixed:** 2026-12-23, by the changes "a package is stored only after the permission on its own name was decided" and "an RPM
  package whose architecture would hide its name from the permission check is refused" (package SRF-HOST-1; R-AUTHZ-015,
  R-STOR-009, R-ARCH-009, R-RPM-004, R-RPM-009, Q-RPM-208, Q-ARCH-1580, Q-ARCH-1581). The format host refuses a commit whose
  package or path no allowed decision covers, for every format at once, and the formats' contract test holds each format to it.
  An RPM whose architecture holds a dot is refused; that also refuses the four old PA-RISC names `hppa1.0`, `hppa1.1`, `hppa1.2`
  and `hppa2.0`. What stays by decision (Q-ARCH-1580): the host takes a decision on one version of a package for its other
  versions too; the format's own check tells them apart.
- **Module:** OS and infrastructure formats
- **Location:** `internal/formats/rpm/upload.go:163` (`publish`: `named := info.Package != ""`, `Authorize` only
  inside `if named`, line 165; the comment of line 192), `internal/formats/rpm/upload.go:261` (`checkVersion`),
  `internal/formats/rpm/paths.go:232` (`fileForm`, line 252), `internal/formats/rpm/paths.go:153`
  (`validSegment`), `internal/formats/rpm/routes.go:171` (`Classify`), `internal/formathost/state.go:180`
  (`recheck`, line 188: no recorded decision is no refusal), `internal/api/dispatch/dispatcher.go:515`
- **Description:** `publish` asks `Host.Authorize` for deploy on package, version and path only when the file
  name of the URL splits as rpm's form. `checkVersion` refuses an ARCH that is empty, holds `-` or `/` or
  starts with a dot; one that ends in a dot passes. For such a header `fileName` gives
  `<name>-<version>-<release>.<arch>..rpm`: a valid segment and a path of the kind package, for which
  `fileForm` answers `ok=false`, because the arch after the last dot is empty. A request to that path
  therefore skips `Authorize`, passes `want == rp.file` after the read, and is committed. `recheck` decides
  again only what was recorded, so the commit holds no decision either. Only the dispatcher's coarse check
  ran: deploy on the repository-level coordinate, which every deploy grant of the repository matches
  whatever its package and path patterns say (`internal/authz/pattern.go:207`). The same branch skips the
  folder depth (`named && !ok`, line 173): `rootOf` then answers an empty root and href, and the package is
  rendered and stored with them. Round 1 called this path sound (its row "RPM publish: ... a name of another
  form never commits" and its last note); the note's premise, that the header's name always has rpm's form,
  does not hold for this ARCH. An ARCH with a dot in its middle is decided, but on a version shifted by the
  dot (`<v>-<r>.<first part>`), not on the EVR that is stored.
- **Trigger condition:** an authenticated caller with any deploy right in a local RPM repository that is
  narrower than the repository: a grant, a token scope or a CI mapping with package or path patterns, or a
  repository with include or exclude patterns. One upload of a package built with such an ARCH.
- **Impact:** the package and path patterns of grants, scopes and the repository do not apply to the stored
  name, and no allowed write decision is recorded for the write. `CheckOwnership` and the shadowing check
  still run, so an owned name stays protected; an unclaimed name can be planted and is listed in the root's
  signed metadata (dnf installs no unknown arch, so this is a policy and integrity bypass, not code
  delivery). In a repository of a folder depth above 0 the package joins the root "" with an empty href.
- **Fix recommendation:** decide on the header's identity after the read, whatever the file name's form, and
  hold ARCH to a grammar.
  ```go
  if n, v, r, a, ok := fileForm(want); !ok || n != in.pkg.Name || v != in.pkg.Version ||
      r != in.pkg.Release || a != in.pkg.Arch { return nil, false, fileNameMismatch(rp.file, want) }
  if err := rq.Host.Authorize(ctx, rq, target); err != nil { return nil, false, err }
  ```
  In `checkVersion` refuse an ARCH outside `[A-Za-z0-9_]+`. Independently, let a commit of the format host
  fail when the request recorded no write decision.
- **Regression test:** `internal/formats/rpm`: (1) for a table of (version, release, arch) that
  `checkVersion` admits, `fileForm(fileName(...))` is ok and returns the same four fields; (2) with the
  in-memory host, a publish of a header with ARCH `noarch.` by a subject whose `Authorize` refuses the name
  ends in 403 or 422 and no commit. Bytes, milliseconds.
- **Dependencies:** none of the findings; R-RPM-009, Q-RPM-42, R-AUTHZ-015, R-REPO-005. First reported as
  SEC-037.

<details>
<summary>The same flaw as module 14 (Scanners, external processes, the format host) reported it: "The format host commits a format's write when the request recorded no write decision"</summary>

The duplicate check's note: The dropped finding is the callee's side of the same path (`recheck`,
internal/formathost/state.go:180-190, with the rpm upload as its only, untraced lead), which the kept one already locates and
fixes in one sentence; take over the host's part in full: `commit`, `Link` and `Write` (ingest.go:416-434, :163-181,
host.go:516-519) fail closed, the `coversWrite` check that an allowed decision covers the committed path, the explicit marker
for system writes, and its two regression cases in internal/formathost.

- **Severity / CWE:** Low / CWE-862
- **Status:** Confirmed for the missing guard in the host (read in full). Not verified: that a format in the tree
  today reaches `Commit` or `Write` without `Authorize`; the earlier report names one lead for it (rpm upload,
  another module), which this round did not trace.
- **Module:** Scanners, external processes, the format host
- **Location:** `internal/formathost/state.go:180-190` (`Host.recheck`, `if len(allowed) == 0 { return nil }`);
  `internal/formathost/ingest.go:416-434` (`ingestor.commit`), `internal/formathost/ingest.go:163-181`
  (`ingestor.Link`); `internal/formathost/host.go:516-519` (`Host.Write`)
- **Description:** The host is the one place every format's write passes. Before it commits a file or opens a
  format's write transaction it decides the request's recorded write decisions again (`recheck`). When the request
  recorded none, `recheck` returns nil and the write goes on. Nothing in `commit`, `Link` or `Write` asks that a
  recorded, allowed `deploy` (or `delete`, for a removal) covers the repository, let alone the package and the path
  that are written. That a write was authorized at all, and on the coordinate that is written, rests on each of
  about 30 format packages calling `Authorize` with the right target before it commits. A format that forgets the
  call, authorizes one path and commits another, or returns early on a branch, stores the file without a decision
  and without the audit record of one (`record` writes the recorded decisions only).
- **Trigger condition:** A format handler that commits without an allowed decision for what it writes; then any
  caller the route's own declaration admits (often every authenticated reader of the repository). No such handler
  was confirmed in this round.
- **Impact:** A coding error in one format becomes a write without authorization instead of an internal error. The
  host cannot be the enforcement point the security pages describe while an empty decision list passes.
- **Fix recommendation:** Fail closed in the host. In `commit`, `Link` and `Write`, refuse with an internal error
  when no recorded allowed write coordinate exists; in `commit` and `Link` ask further that one of them covers the
  committed path (equal path, or the same package with no path):

  ```go
  if !st.coversWrite(c.Path) { // an allowed Deploy whose Path is c.Path, or whose Package owns it
      return formats.Committed{}, errs.E(errs.Internal, errs.CodeInternal,
          "The format committed a write it did not authorize.")
  }
  ```

  System writes (a remote's fill, a generated index) already run on their own paths with a system subject and need
  an explicit marker rather than the empty list.
- **Regression test:** `internal/formathost`: a prepared request, no `Authorize`, `Ingest().Commit` of a few bytes;
  expect the internal error and no item. A second case authorizes path `a` and commits path `b`. Milliseconds.
- **Dependencies:** shares the place of its fix with
[SR-171](module-14-scanners-processes-format-host.md#sr-171);
  R-AUTHZ-015, Q-ARCH-225; the earlier report's note under SEC-037

</details>

<a id="sr-020"></a>

### SR-020: A module metadata file is parsed into a whole YAML node tree, an upload's and a virtual's remote member's

- **Severity / CWE:** Medium / CWE-789
- **Status:** Confirmed (read: `CheckAttached`, `MergeModules`, `splitYAML`, `handleDocumentPut`, the
  virtual build's `attached` and `data`, and `unmarshal` of the YAML module v3.0.6; the memory is computed
  from the node's fields, not measured)
- **Fixed:** 2026-12-24, by the change "one upstream's or one uploaded RPM metadata file can no longer fill a replica's memory"
  (package SRF-RPMMETA-1; R-RPM-011, R-RPM-020, Q-RPM-210). A modules file is read one document at a time, and a document above
  4 MiB or 100,000 YAML indicators is refused before it is parsed; its tree is charged to the replica's memory and dropped
  before the next. Measured by the builder: before the fix a list of 400 KB allocated 49 MiB, and a mapping of 50,000 keys took
  12 s; the files of CentOS Stream 8 and 9 and of Fedora 38 pass. The figures of several GiB are computed, and no RPM client was
  run. What stays is H-4137: a virtual's build holds each of a member's files whole.
- **Module:** OS and infrastructure formats
- **Location:** `internal/formats/rpm/repodata/attached.go:61` (`CheckAttached`, `yaml.Unmarshal` at line 79),
  `internal/formats/rpm/repodata/merge.go:216` (`MergeModules`, line 229), `merge.go:177` (`moduleDoc`,
  members of the type `any`), `merge.go:192` (`key`, `fmt.Sprint`); entries
  `internal/formats/rpm/documents.go:108` (`handleDocumentPut`, 16 MiB by `MaxDocumentBytes`),
  `internal/formatdata/rpm/virtual_build.go:537` (`attached`, 256 MiB by `MaxMergedBytes`)
- **Description:** a `modules.yaml` is cut into documents at its markers and each document is handed to
  `yaml.Unmarshal`. The YAML module first builds the node tree of the whole document (`p.parse()`), then
  decodes the few members `moduleDoc` names. A node is about 150 bytes plus its slot in the parent, and a
  flow sequence spends two to three input bytes per node, so the tree is 50 to 80 times the document.
  Nothing bounds a document below the file: an uploaded file of 16 MiB may be one document (about 1 GiB of
  nodes), a remote member's file of a virtual repository is read up to 256 MiB decompressed (above 15 GiB).
  The alias guard of the module bounds expansions only, not plain nodes. The members `name`, `stream`,
  `version`, `context`, `arch`, `module` and `modified` are `any`: a sequence or mapping there is decoded
  as well and printed into the merge's key by `fmt.Sprint`.
- **Trigger condition:** (a) a caller with deploy on the path `<root>/modules.yaml` of a local RPM
  repository, one request of 16 MiB; (b) the upstream of an RPM remote that is a member of a virtual
  repository, whose `repomd.xml` names a `modules` file (a few kilobytes compressed): the virtual's build
  parses it. Without `rpm.upstreamKeys` no signature stands before (b) (H-4001).
- **Impact:** the replica that takes the upload, or the process that builds the virtual repository, is
  killed for lack of memory; the build is repeated, so the virtual repository's metadata stay stale while
  the upstream serves the file.
- **Fix recommendation:** bound a document before it is parsed: a module document is a few kilobytes, so
  refuse one above for example 1 MiB in `splitYAML`'s callers, and bound the file's documents by their
  sum. Read the key's members as scalars only (`string`, or `yaml.Node` with `Kind == ScalarNode`) and
  refuse another kind.
  ```go
  if len(raw) > maxModuleDocBytes { return invalid("modules", "a document is larger than %d bytes", ...) }
  ```
- **Regression test:** `internal/formats/rpm/repodata`: `CheckAttached(NameModules, doc, lim)` with one
  document above the new bound (the bound lowered through a package variable) returns `ErrInvalid`; a
  document whose `data.name` is a sequence returns `ErrInvalid`; the same two for `MergeModules`.
  Kilobytes, milliseconds.
- **Dependencies:** [SR-018](#sr-018) (the same member file reaches both); R-RPM-011, R-RPM-020, Q-RPM-39; H-4137 covers
  the file held in memory, not its tree

<a id="sr-021"></a>

### SR-021: The rows of an upstream's primary are collected in memory up to the 4 GiB the file may decompress to

- **Severity / CWE:** Medium / CWE-789
- **Status:** Confirmed (read: `parsePrimary`, `remoteRow`, `putRemotePackages`, `ReadPrimary`,
  `primaryRow.done`, `Decompress`; the size is computed from the bounds, not measured)
- **Fixed:** 2026-12-24, with SR-020, by the change "one upstream's or one uploaded RPM metadata file can no longer fill a
  replica's memory" (package SRF-RPMMETA-1; R-RPM-004, R-RPM-009, R-RPM-016, R-RPM-019, Q-RPM-209). A location has at most 1,024
  bytes, an architecture 64, an epoch, a version and a release 256 each, and the rows of one read 256 MiB together, which the
  members of a virtual repository's root share. An upload is held to the same lengths. Measured by the builder: Fedora 43
  `Everything`, 77,664 packages, takes 32.6 MB of the 256 MiB; the ceiling is about 640,000 such packages.
- **Module:** OS and infrastructure formats
- **Location:** `internal/formatdata/rpm/remote_parse.go:184` (`parsePrimary`, `batch` at line 210),
  `remote_parse.go:265` (`remoteRow`), `internal/formats/rpm/repodata/stream.go:52` (`DefaultLimits`),
  `internal/formats/rpm/repodata/upstream.go:247` (`done`, 64 KiB per value)
- **Description:** the reader of an upstream's primary streams the file element by element so that memory
  is bounded by one element. `parsePrimary` undoes that: it appends a row per package to `batch` and writes
  the rows only after the whole file is read. A row keeps the location (64 KiB), the EVR (three values of
  64 KiB inside one token of 256 KiB) and the arch (64 KiB). The only bound on their sum is the file's:
  4 GiB decompressed, 2,000,000 elements. A primary of 16,000 packages with values at their bounds is
  4 GiB of text that Zstandard or xz packs into well under a megabyte, and nearly all of it is kept as
  rows; `putRemotePackages` then copies the rows into the query's arrays.
- **Trigger condition:** the upstream of an RPM remote (or whoever answers in its place for a remote
  without `rpm.upstreamKeys`, H-4001) serves a `repomd.xml` that names such a primary; the parse job of
  the remote, or a read of the index of one root (`ReadRemoteRoot`), reads it. No credential on Quader.
- **Impact:** the process that parses is killed for lack of memory; the job is retried, the remote's rows
  stay those of the snapshot before.
- **Fix recommendation:** bound a row as the Debian parse does (`cleanFilename`: 1,024 bytes): a location
  of at most 1 KiB, an arch of 64 bytes, EVR parts of 256 bytes, refused in `remoteRow`; and write the
  batch every `packageBatch` rows inside the one transaction instead of after the read.
- **Regression test:** `internal/formatdata/rpm`: `remoteRow` with a location of 2 KiB answers
  `ok=false`; a `parsePrimary` over a fake reader of 3 x `packageBatch` tiny packages calls the insert
  three times before the read ends (a counting fake of the queries). Kilobytes, milliseconds.
- **Dependencies:** [SR-015](#sr-015) (the same class: a
  bound per value, none on the sum); R-RPM-016; H-4137, H-4001

<a id="sr-022"></a>

### SR-022: Members of an uploaded conda index.json reach the shared repodata.json byte for byte

- **Severity / CWE:** Medium / CWE-20
- **Status:** Confirmed for the server path (read: `ParseIndex`, `decode`, `Members`, `writeObject`,
  `compact`, `untrusted.UnmarshalJSON`, `Writer.Add`, the build's call); the clients' refusal of the
  document is reasoned from their parsers, not run
- **Fixed:** 2026-12-24, by the change "one uploaded conda package can no longer break a channel's index, and a virtual channel
  takes each package only from the member it belongs to" (package SRF-CONDA-1; R-CONDA-004, R-CONDA-005, R-CONDA-007,
  Q-ARCH-1593, Q-CONDA-76). A file is refused with 400 `conda_invalid_package`, which names the member, when its `index.json` or
  `run_exports.json` holds a text that is no UTF-8, half a surrogate pair, a member named twice, or a member the clients type of
  another kind; `url`, `urls` and `fn` are left out of the record. Run by the builder with conda 26.9.4, mamba 2.9.0 and pixi
  0.87.0: one record that is no UTF-8 took the whole channel away from all three, half a surrogate pair took one name away from
  pixi alone. None of 1,901,239 records of twelve public indexes is refused. What stays is H-4955: a member of the right kind
  with a content pixi refuses keeps that one name from pixi.
- **Module:** OS and infrastructure formats
- **Location:** `internal/formats/conda/condapkg/record.go:61` (`ParseIndex`, line 76),
  `record.go:211` (`Members`), `record.go:295` (`writeObject`, line 307 writes `m.JSON` as it is),
  `record.go:324` (`compact`); `internal/formats/untrusted/json.go:66` (`UnmarshalJSON`: depth and member
  count only); `internal/formats/conda/repodata/repodata.go:48` (`Writer.Add`),
  `internal/formats/conda/index.go:215`
- **Description:** every member of `info/index.json` that Quader neither writes itself nor drops is kept
  as `json.RawMessage` and written unchanged into the record, and the record unchanged into every later
  `repodata.json` of the subdir. Go's decoder checks a raw value for syntax only: bytes that are no UTF-8
  inside a string, an escape of half a surrogate pair and a member named twice in a nested object pass,
  and `json.Compact` keeps them. The typed members are checked (`name`, `version`, `build`, `subdir`,
  `build_number`), the elements of `depends` and `constrains`, `license` and every unknown member are not.
  The shard's record is encoded again from the parsed JSON and is not affected; the classic index is, and
  so is a virtual repository that merges it (a record a `Reader` read is written the same way).
- **Trigger condition:** a caller with deploy on one package name of a local conda repository uploads one
  package whose `index.json` holds such a member. No other right.
- **Impact:** the subdir's `repodata.json` (and `.zst`) is a document a strict JSON parser refuses, so
  every client that reads the classic index fails for the whole subdir, for every package of every owner,
  until the file is found and deleted. One uploader denies the repository's readers.
- **Fix recommendation:** write a kept member from its parsed form, not from its bytes: in `ParseIndex`
  refuse `!utf8.Valid(data)`, decode each kept member with `UseNumber` and marshal it again with
  `SetEscapeHTML(false)`, and refuse an unpaired surrogate and a repeated member name while walking it.
  The shard path's `MsgpackWriter.JSON` already walks the same tree and can share the check.
- **Regression test:** `internal/formats/conda/condapkg`: `ParseIndex` of an index whose `license_family`
  holds the byte 0xFF, and of one that holds half a surrogate pair as an escape, returns
  `conda_invalid_package`; a property test that `ClassicJSON()` of every accepted seed is `utf8.Valid`
  and decodes with `DisallowUnknownFields` off and no replacement character. Bytes, microseconds.
- **Dependencies:** [SR-120](#sr-120) (one strict decoder in `internal/formats/untrusted` serves both); Q-CONDA-27, R-CONDA-005.
  First reported as SEC-039.

<a id="sr-023"></a>

### SR-023: A classic conda record is held to its file name by a case-insensitive, last-wins reading of its name

- **Severity / CWE:** Medium / CWE-436
- **Status:** Confirmed for the server path (read: `Reader.record`, `Merge`, `entry`, `recordName`, `owner`,
  `classicNames`, `pick`, `mergeMembers`, `writeMerged`, `remoteBuild`; the spec's own statement of the
  defence, `docs/spec/formats/conda.md` line 727). Not run: that conda, mamba and rattler take a record's
  name from the member spelled `name` exactly; that is the reviewer's knowledge of their parsers.
- **Fixed:** 2026-12-24, with SR-022, by the change "one uploaded conda package can no longer break a channel's index, and a
  virtual channel takes each package only from the member it belongs to" (package SRF-CONDA-1; R-CONDA-014, R-CONDA-018,
  Q-CONDA-77). A record is listed only when its `name`, `version` and `build`, and `subdir` and `fn` where present, read by
  their exact names, are those of its file name and index; another is left out and counted, and a member named twice refuses the
  document. Run by the builder: of `name` twice, conda's default solver and mamba take the first, `--solver classic` the last,
  and pixi refuses the record; none reads `Name`. The merge got slower, measured once on a loaded machine: conda-forge's
  `noarch` 4.6 s to 6.1 s, `linux-64` 10.4 s to 14.3 s. What stays: nobody is shown the count of the records left out
  (SRF-CONDACOUNT-1).
- **Module:** OS and infrastructure formats
- **Location:** `internal/formats/conda/repodata/merge.go:174` (`recordName`), `merge.go:142` (`entry`),
  `merge.go:183` (`owner`); `internal/formats/conda/repodata/repodata.go:229` (`record`: the record is
  kept as the upstream's bytes, compacted); `internal/formats/conda/virtual.go:525` (`classicNames`),
  `virtual.go:427` (`pick`); `internal/formats/conda/handlers_virtual.go:426` (`Keep`),
  `handlers_virtual.go:451` (`writeMerged`); `internal/formats/conda/build.go:270` (`remoteBuild`),
  `internal/formats/conda/delivery.go:179` (`classicKeep`)
- **Description:** every decision about a record of a remote's classic `repodata.json` is taken on the
  file name it stands under: which member of a virtual repository a name comes from (`pick`: the first
  member the claims, pin rules and patterns do not keep it away from), the delivery rules
  (`set.Decide(fn.Name, fn.Version)`) and a caller's name filter. The record itself is written into the
  served index byte for byte. The merge therefore leaves out a record whose `name` member is not the
  file name's, and the spec says why: "a client takes a record's name from that member, so such a record
  would bring a name in from a member it does not come from". `recordName` reads that member with
  `encoding/json` into a struct: member names match without regard to case, and a repeated member
  overwrites the one before. A record that holds `name` with one package and, after it, `Name` (or a
  second `name`) with the file name's package passes the check, and a client that reads the exact member
  (or the first of two) gets the other package. The record's `version` and `build` are not compared with
  the file name at all, so the delivery rules decide on a version the client does not see. The shard path
  is sound: its reader takes exact member names and refuses one named twice.
- **Trigger condition:** the upstream of a conda remote that is a member of a virtual repository (or
  whoever answers in its place; conda channels are not signed) serves a classic index with such a record
  under a file name of a package it may serve, and no shard index. No credential on Quader. A client of
  the virtual repository then solves with the merged `repodata.json`.
- **Impact:** the per-name source rule of a virtual repository is passed: the remote member lists a
  package under the name of one a local member owns, in a higher version, and the client installs the
  upstream's file for it (dependency confusion, the case the rule, the claims and the shadowing check
  exist for). On a remote alone, a delivery rule or a caller's name filter passes a record that the
  client reads under a name or version the rule refuses.
- **Fix recommendation:** check the record with a reader that sees what a client sees. Walk the top-level
  members once (the tokens of `json.Decoder`), refuse a member named twice and a member that equals
  `name`, `version`, `build` or `subdir` only when case is folded, and compare all three of name, version
  and build with the parsed file name.
  ```go
  id, err := recordIdentity(e.Record) // exact names, each at most once
  if err != nil || id.Name != f.Name || id.Version != f.Version || id.Build != f.Build { unreadable }
  ```
  The helper belongs beside `untrusted.UnmarshalJSON`, which the Ansible manifest needs too.
- **Regression test:** `internal/formats/conda/repodata`: `Merge` over one member whose index holds a
  record with `name` twice, one with `name` and `Name`, and one whose `version` differs from the file
  name; assert `Written == 0` and `Unreadable == 3`. Bytes, microseconds.
- **Dependencies:** [SR-120](#sr-120) and [SR-022](#sr-022) (one
  strict reader of member names serves all three); R-CONDA-017, R-CONDA-018, Q-CONDA-30, Q-CONDA-14;
  H-4054 describes the check this finding passes

<a id="sr-024"></a>

### SR-024: A Terraform upstream's version list is deduplicated by a linear search per entry, at every request

- **Severity / CWE:** Medium / CWE-407
- **Status:** Confirmed (read: `parseModuleVersions`, `prepareModule`, `upstreamModuleVersions`,
  `remoteModuleVersions`, `remoteList`, `parseUpstreamVersions`, `mirrorIndex`, `virtualMirrorIndex`, the
  bound `maxUpstreamDocument`; the run time is computed, not measured)
- **Fixed:** 2026-12-23, by the change "a very long version list of an upstream no longer slows down Terraform, PyPI, Go, Conan
  and CRAN remotes" (package SRF-LISTS-1; R-ARCH-028, R-TF-016, R-TF-017, Q-ARCH-1582, Q-ARCH-1583). A version seen before is
  found in a map, and a list of more than 20,000 versions or 16 MiB is refused while it is read (502 in Quader's name). Measured
  by the builder: a list of 60,000 versions took 3.31 s before and 39 ms after; 15 MB of empty entries took 1.8 GiB before and
  are refused after 5.8 ms. The largest real list found has 518 versions. A list is still parsed at each request, by decision
  (Q-ARCH-1584): the work is linear and bounded.
- **Module:** OS and infrastructure formats
- **Location:** `internal/formats/terraform/remote_modules.go:213` (`parseModuleVersions`,
  `slices.Contains` at line 224), `internal/formats/terraform/remote_module_handlers.go:55` (`remoteList`,
  line 58), `remote_module_handlers.go:23` (`remoteModuleVersions`),
  `internal/formats/terraform/mirror_handlers.go:154` (`mirrorIndex`, `add` at line 177),
  `internal/formats/terraform/virtual_mirror.go:79` (`virtualMirrorIndex`, line 86); bound
  `internal/formats/terraform/mirror_docs.go:23` (`maxUpstreamDocument`, 16 MiB)
- **Description:** a version list of an upstream is bounded by its bytes only: 16 MiB, which holds about
  700,000 entries of the smallest form. Four places keep each version once by searching the slice built so
  far: the module list's parser, the module list's handler (`remoteList`), the provider index of a remote
  and of a virtual repository. For n distinct versions that is n squared over two string comparisons,
  about 2.5 x 10^11 for a full document: minutes of one core. The module list is parsed when the document
  is fetched (`prepareModule`) and again for every request of the route, from the stored document, and
  `remoteList` repeats the search on the result. None of the loops looks at the context, so the work goes
  on after the client has gone. The provider list's own parser uses a map; the handlers behind it do not.
- **Trigger condition:** the upstream of a Terraform remote serves a module's or a provider's version list
  with several hundred thousand distinct valid versions. Then every caller who may read the remote (or a
  virtual repository over it) starts the work with one request for the list; a public remote needs no
  account.
- **Impact:** minutes of CPU per request from a request of a few hundred bytes; a handful of requests
  occupy every core of a replica, for every tenant. The fill of the document pays the same once.
- **Fix recommendation:** deduplicate with a set, and bound the count where the document is read (the
  largest public module has a few hundred versions).
  ```go
  seen := make(map[string]struct{}, len(d.Modules[0].Versions))
  if len(d.Modules[0].Versions) > maxUpstreamVersions { return nil, upstreamBroken(...) }
  ```
  The same map in `remoteList`, `mirrorIndex` and `virtualMirrorIndex`.
- **Regression test:** `internal/formats/terraform`: `parseModuleVersions` of a list above the new count
  bound (the bound lowered through a package variable) returns the refusal; a benchmark-free check that
  `remoteList` of 20,000 distinct entries makes no more than a small multiple of 20,000 comparisons (a
  counting `Decide`). Kilobytes, milliseconds.
- **Dependencies:** none of the findings; R-TF-015, R-TF-016, R-TF-017

<a id="sr-025"></a>

### SR-025: An entry that names one documentation fragment many times multiplies the fragment's notes before any bound

- **Severity / CWE:** Medium / CWE-789
- **Status:** Confirmed (read: `shapeDoc`, `textList`, `mergeFragments`, `fragmentOf`, `readFragment`,
  `mergeFragment`, `entry`, `parseYAMLWithin`, the limits; the sizes are computed, not measured)
- **Fixed:** 2026-12-23, by the change "the documentation and the changelog of an Ansible collection are read in time in
  proportion to their size" (package SRF-ANSDOC-1; R-ANS-051, Q-ANS-173). It held: 200 namings of a fragment with 50 notes gave
  10,000 notes. A fragment is merged once per entry, and a merge is refused before it is made once the fragments pass the bound
  of an entry or of a version; that fragment and those after it stay listed with one warning `docs_fragment_not_read`. Beyond
  the finding: the merge of many different fragments was quadratic too (4,000 tiny ones took 1.6 s) and is linear now. What
  stays is H-4836: the memory of shaped fragments is bounded and not charged to the memory guard (417 MiB from 15 MB of source,
  measured). SRF-ANSMEM-1 (chain 78) and, for a reindex, SRF-MEM-2 (chain 82, Q-ARCH-179560) charge it.
- **Module:** OS and infrastructure formats
- **Location:** `internal/formats/ansible/docgen/fragments.go:106` (`mergeFragments`), `fragments.go:128`
  (`mergeFragment`, lines 137 and 140), `internal/formats/ansible/docgen/docgen.go:409` (`entry`:
  `mergeFragments` at line 428, `json.Marshal` at line 438, the bound `lim.Entry` after it),
  `internal/formats/ansible/docgen/shape.go:409` (the list is taken as written); entries
  `internal/formats/ansible/inspect.go:52` (`gen.Build`), the reindex job of
  `internal/formatdata/ansible/reindex.go` (not read)
- **Description:** `extends_documentation_fragment` of an entry is read as a list of up to about 20,000
  names (the node bound of one literal) and is not made unique. `mergeFragments` merges the collection's
  own fragment once per name. Options and attributes merge by key and do not grow, requirements become a
  sorted set, but `notes` and `seealso` are appended every time, each time into a new slice. A fragment
  may hold about 20,000 notes under its own node bound. N names of one fragment with M notes give N x M
  strings in the entry (4 x 10^8 at the bounds: 6.4 GiB of string headers), built by N copies of a
  growing slice (N squared x M x 16 bytes moved), and `json.Marshal` then writes all of them before the
  1 MiB bound of an entry is compared. Both literals together are under 200 KiB; nothing the generator
  reserves (`Limits.Held`) counts what a merge makes. Every entry of the archive may do the same.
- **Trigger condition:** a caller with deploy on one collection name of a local Ansible repository uploads
  one small archive whose plugin names a fragment of its own collection thousands of times. The same
  archive is read again whenever its documentation is generated again (a copy without generated
  documentation queues the reindex; a new generator version does).
- **Impact:** the replica that reads the publish is busy for minutes to hours and then killed for lack of
  memory, depending on N and M; the job that generates again repeats it. Every project of the
  installation is hit.
- **Fix recommendation:** merge a fragment once per entry, and bound what a merge may add.
  ```go
  seen := map[string]bool{}
  for _, slug := range names { if seen[slug] { continue }; seen[slug] = true; ... }
  ```
  Bound `len(names)` (ansible-doc's largest lists are a handful) and count the merged notes and see-also
  entries against the node bound of a literal; refuse the merge with the warning `CodeFragmentNotRead`
  past it.
- **Regression test:** `internal/formats/ansible/docgen`: a generator fed one fragment with 50 notes and
  one module that names it 200 times; assert the entry's `notes` has 50 elements (or the entry is listed
  without documentation and a warning), never 10,000. Kilobytes, milliseconds.
- **Dependencies:** [SR-026](#sr-026) (the same generator, the same request); R-ANS-034, R-ANS-051, Q-ANS-96; H-891

<a id="sr-026"></a>

### SR-026: A changelog entry of one URL and trailing parentheses costs quadratic time in the changelog renderer

- **Severity / CWE:** Medium / CWE-407
- **Status:** Confirmed (read: `ChangelogReader.one`, `renderChangelog`, `release`, `list`, `mdInline`,
  `bareURL`, `parseYAMLWithin`, both callers; the run time and the size of the node tree are computed
  from the bounds, not measured)
- **Fixed:** 2026-12-23, by the change "the documentation and the changelog of an Ansible collection are read in time in
  proportion to their size" (package SRF-ANSDOC-1; R-ANS-053, R-ANS-034, Q-ANS-174, Q-ANS-175). It held, with both neighbours
  the plan names: `bareURL` counts parentheses once, `validPrefix` runs in one pass, and `parseTree` refuses text above twice
  its node bound before it builds the tree. With it, by the change "a YAML file with unusual line breaks no longer escapes the
  bound on the memory its reading takes": the shared scan `yamlscan.Indicators` counted no node behind the line breaks NEL, LS
  and PS or in UTF-16, for Ansible, RubyGems and pub alike.
- **Module:** OS and infrastructure formats
- **Location:** `internal/formats/ansible/docgen/changelog.go:534` (`bareURL`, the loop at line 542),
  `changelog.go:451` (`mdInline`, line 463), `changelog.go:292` (`renderChangelog`: the body bound is
  compared after a release is rendered), `changelog.go:185` and
  `internal/formats/ansible/docgen/shape.go:39` (`parseYAMLWithin`: `yaml.Unmarshal` at line 41, the nodes
  counted after it); entries `internal/formats/ansible/remote_fill.go:81` (`cl.Changelog`, the fill of a
  remote's archive), `internal/formats/ansible/inspect.go:52` (a local publish)
- **Description:** `bareURL` takes a URL to the next space or angle bracket and then strips its trailing
  punctuation one character at a time. For a closing parenthesis it counts every parenthesis of the whole
  remaining URL, twice, on each step. A URL followed by n closing parentheses costs n squared bytes
  scanned. `changelogs/changelog.yaml` is read up to 4 MiB, a scalar of it has no bound of its own, and an
  entry is rendered whole before the 512 KiB bound of the stored body is looked at: one entry near 4 MiB
  is about 1.7 x 10^13 bytes of counting, on the order of a quarter of an hour of one core. The function
  takes no context, so neither the end of the request nor a deadline stops it. A second, smaller cost of
  the same file: the YAML module builds the node tree of the whole 4 MiB before `parseYAMLWithin` counts
  100,000 nodes, so a flow sequence of two bytes per node holds about 300 MiB for the parse.
- **Trigger condition:** (a) the upstream of an Ansible remote serves a collection archive with such a
  changelog; the fill of the archive renders it (the digest the upstream's own version document announces
  is the only check before). No credential on Quader. (b) A caller with deploy on a collection name of a
  local Ansible repository uploads one.
- **Impact:** a core of the replica per archive for many minutes, not cancellable; a few archives in
  parallel occupy a replica, and each parse holds some hundred MiB beside it.
- **Fix recommendation:** count the parentheses once and keep the counts while stripping:
  ```go
  open, closed := strings.Count(u, "("), strings.Count(u, ")")
  for len(u) > 0 { last := u[len(u)-1]
      if last == ')' && open < closed { closed--; u = u[:len(u)-1]; continue } ... }
  ```
  Bound one entry before it is rendered (cut it at the body bound), stop rendering releases once the body
  is full, and refuse a changelog whose bytes cannot hold fewer than the node bound's nodes only after a
  streamed count (or lower `ChangelogSource` to the README bound).
- **Regression test:** `internal/formats/ansible/docgen`: `bareURL` of `http://a` followed by 200,000
  closing parentheses returns within a test deadline of 100 ms and gives `http://a`; `mdInline` of the
  same string likewise. 200 KiB, milliseconds after the fix.
- **Dependencies:** [SR-025](#sr-025); [SR-020](#sr-020) (the same parse-then-count order); R-ANS-053, Q-ANS-98

<a id="sr-115"></a>

### SR-115: A v3 apk package whose dependency name holds an operator is stored and stops its directory's index

- **Severity / CWE:** Low / CWE-20
- **Status:** Confirmed (read: the v3 decode, the row, the render and the build's handling of its error)
- **Fixed:** 2026-12-24, by the change "an apk package with a malformed dependency name is refused at the upload and no longer
  blocks its directory's index" (package SRF-APKSPEC-1; R-APK-005): a dependency's name holds none of `<`, `>`, `=` and `~`, and
  its version does not begin with `~`. The second rule was found by the builder's round trip: `a`, `<`, `~1` read back as `a`,
  `<~`, `1`. None of the 786,613 relations of the indexes named at SR-060 is refused.
- **Module:** OS and infrastructure formats
- **Location:** `internal/formats/apk/version/dependency.go:129` (`FromMatch`), line 79 (`check`);
  `internal/formats/apk/adb/decode.go:216` (`dependencies`); `internal/formats/apk/upload.go:96` (`row`,
  `texts`); `internal/formats/apk/dirindex/dirindex.go:95` (`Info`), line 113 (`dependencies`);
  `internal/formatdata/apk/build.go:200`
- **Description:** a v3 package holds a dependency as a name, a version and a match value. `FromMatch`
  takes any name without white space, NUL or `!`, so a name may hold `<`, `>`, `=` or `~`. The upload
  stores the dependency in its text form (`texts`), and the index build reads the text back with
  `ParseDependency`, which splits at the first operator. A name that ends in an operator (a name and
  `=` with no version) does not parse, `dirindex.Info` returns an error, and `Render` fails for the whole
  directory: both indexes stay at their last state, and every later build fails the same way until the
  package is deleted. A name with an operator in its middle parses as another dependency than the package
  declares, and Quader signs that.
- **Trigger condition:** a caller with deploy on one package name of a local apk repository uploads one
  v3 package; no other right is needed.
- **Impact:** new packages of every owner in that architecture directory are no longer listed and deleted
  ones stay listed, until an administrator finds and removes the package; a signed index can state a
  dependency the package does not have.
- **Fix recommendation:** hold both generations to one grammar: in `Dependency.check` refuse a name that
  contains any of `<>=~`, so `FromMatch` refuses what `ParseDependency` cannot write back; and let
  `dirindex.Render` leave out and report a row that does not read instead of failing the directory.
- **Regression test:** `internal/formats/apk/version`: `FromMatch("a=", "", 0, false)` returns
  `ErrInvalidDependency`; a round-trip property `ParseDependency(d.String()) == d` for every dependency
  `FromMatch` accepts (a short fuzz seed list). Bytes, microseconds.
- **Dependencies:** R-APK-004, R-APK-006; none of the findings

<a id="sr-116"></a>

### SR-116: The archive of a Git commit's tree has no bound on its expanded bytes

- **Severity / CWE:** Low / CWE-409
- **Status:** Suspicion (verified: `writeTree` writes a blob once per tree entry and bounds only the number
  of entries and the depth; not verified: that the engine's bound of a fill, `proxy.max_artifact_bytes`
  of `internal/proxy/fetch.go:815`, applies to this rewritten body and when)
- **Fixed:** 2026-12-24, by the change "Terraform modules whose repository holds symbolic links can be installed through a
  remote" (package SRF-TFSYMLINK-1; R-TF-017, R-ARCH-028), which had landed before SRL-TFUPLOAD-1's builder found the finding
  closed. The tree of a commit is read whole and held to the entries and the expanded bytes of a module (`gitBounds.Expanded`,
  `linkTree`) before a byte of the archive is written, so one blob under many names is counted once for each name.
  `TestR_ARCH_028_TheCopiesOfLinksAreBounded` holds that case.
- **Module:** OS and infrastructure formats
- **Location:** `internal/formats/terraform/git_pack.go:407` (`writeTree`, line 455),
  `internal/formats/terraform/git_pack.go:386` (`treeArchive`), bounds at line 46 (`defaultGitBounds`),
  `internal/formats/terraform/git_pack.go:481` (`acceptGitPack`, runs with `context.Background()`)
- **Description:** a pack is bounded to 64 MiB of inflated objects and the archive to 10,000 entries, but
  a tree may name one blob under 10,000 names (and one subtree under many). `writeTree` writes the blob's
  bytes for every entry, so a pack of 64 MiB becomes a tar stream of up to 640 GiB; with content that
  does not compress the gzip output is as large. The bounds an uploaded or a repacked archive meets while
  it streams (`untrusted.NewTarGz`: expanded bytes, ratio) are applied to this archive only by the fill's
  inspection, after the whole body is spooled. The goroutine ends only when the reader of the pipe closes.
- **Trigger condition:** the upstream of a Terraform remote names a Git repository as a module's location
  and the Git server answers the fetch with such a pack.
- **Impact:** spool space and CPU of a replica up to the bound of a fill (10 GiB by default) per request,
  from a 64 MiB answer; with the bound raised or absent, the disk.
- **Fix recommendation:** count the bytes `writeTree` writes against a bound of the archive (the format's
  `StreamBytes`, as `tarNames` holds an uploaded archive to) and refuse with `gitTooLarge`; pass a context
  that ends with the fetch instead of `context.Background()`.
- **Regression test:** `internal/formats/terraform`: a pack built in the test with one 1 KiB blob and a
  tree of 100 names for it, `gitBounds` with a byte bound of 10 KiB; assert the refusal. Kilobytes,
  milliseconds.
- **Dependencies:** R-TF-017, Q-TF-102; H-3734 touches the same reader

<a id="sr-117"></a>

### SR-117: Terraform's publish routes decide the package's deploy right after the body is spooled and parsed

- **Severity / CWE:** Low / CWE-696
- **Status:** Suspicion (verified: the order in both handlers, and that the package and the version come
  from the URL; not verified: what the dispatcher's coarse check of the route's action lets through, that
  is whether a caller whose deploy grant does not cover this package reaches the handler)
- **Fixed:** 2026-12-24, by the change "a Terraform module or provider you may not publish is refused before its upload is
  taken" (package SRL-TFUPLOAD-1; R-TF-004, R-TF-006, Q-TF-160). The decision comes as soon as each stored path is known: a
  module's from the address and the first four bytes, a provider's from the address and each part's file name. Unit tests hold
  that a refused publish keeps nothing and an allowed one is decided once.
- **Module:** OS and infrastructure formats
- **Location:** `internal/formats/terraform/upload.go:40` (`upload`: `Spool` at line 55, `readArchive`,
  then `Authorize` at line 69); `internal/formats/terraform/provider_upload.go:94` (`providerUpload`:
  `readProviderParts` with `spoolZip` and `spoolDocs` at line 117, `Authorize` at line 144)
- **Description:** the module's and the provider's name and version are path parameters, known before a
  byte of the body is read. Both handlers still spool the whole body (a provider: every platform's zip
  and the documentation archive), inspect the archives and only then ask `Host.Authorize` for deploy on
  the package and version. The sibling formats decide first where the URL names the package
  (`internal/formats/rpm/upload.go:163`, `internal/formats/apk/upload.go:187`,
  `internal/formats/conda/upload.go:84`).
- **Trigger condition:** a caller who passes the coarse check of the route (deploy somewhere in the
  repository) but whose grant, package pattern or ownership does not cover the package named.
- **Impact:** such a caller has up to the upload bound spooled and hostile archives parsed for a package
  they may not write; no content is stored. Defence in depth.
- **Fix recommendation:** authorize on `Target{Package: pkg, Version: ver, Actions: deploy}` before
  `Spool` in both handlers (the path of the archive type can be checked again after the read, as rpm
  does with the header's name).
- **Regression test:** `internal/formats/terraform` (the format's in-memory host): a publish by a subject
  the host's `Authorize` refuses for the package; assert the 403 and that the fake ingest saw no `Spool`.
  Bytes, milliseconds.
- **Dependencies:** R-ARCH-008, R-TF-004, R-TF-006; none of the findings

<a id="sr-118"></a>

### SR-118: Terraform repositories sign with a generated RSA key although the clients are said to read ECDSA

- **Severity / CWE:** Low / CWE-327
- **Status:** Suspicion (verified: the generated key is RSA 3072 and an import must be RSA; the spec's own
  table says the oldest client's library reads ECDSA and no EdDSA; not verified: that Terraform 1.0 to
  1.5 and OpenTofu verify an ECDSA signature of Quader's in practice)
- **Fixed:** 2026-12-25, by the change "a Terraform repository signs its providers with an ECDSA key, and an ECDSA key can be
  imported as well as an RSA key" (package SRL-TFKEY-1; R-TF-008, R-TF-021, Q-TF-9, Q-TF-58; a migration). A generated key is
  ECDSA on P-256. RSA keys from 3072 bits on, held or imported, stay valid. Unit tests and the integration areas
  `terraformlocal` and `terraformvirtual` hold it, and in the builder's run Terraform 1.5.7, the newest Terraform and OpenTofu
  installed a provider signed with a generated ECDSA key.
- **Module:** OS and infrastructure formats
- **Location:** `internal/formatdata/terraform/keys.go:65` (`generateKey`, `openpgp.GenerateRSA` at line
  71), `internal/formatdata/terraform/rotation.go:122` (an imported key must be RSA)
- **Description:** the owner's policy is no RSA where the ecosystem does not force it. Q-TF-9 of
  `docs/spec/formats/terraform.md` chose RSA 3072 because Terraform up to 1.5 reads no EdDSA key; its
  options compare RSA with EdDSA only. Line 100 of the same file records that the library of those
  clients reads ECDSA keys. If an ECDSA P-256 or P-384 signature verifies in every supported client, RSA
  is a choice and not a constraint. The decision is marked as the development agent's, standing until
  the owner objects.
- **Trigger condition:** none; every Terraform repository's SHA256SUMS signature.
- **Impact:** a deviation from the crypto policy; no known attack on RSA 3072.
- **Fix recommendation:** test an ECDSA-signed SHA256SUMS against Terraform 1.0, 1.5, the current one and
  OpenTofu; if all verify, add the option to Q-TF-9 and put the decision to the owner.
- **Regression test:** none in code until the decision changes; the client check belongs to the format's
  e2e set as one small case.
- **Dependencies:** Q-TF-9, Q-TF-58, R-TF-008; H-3014

<details>
<summary>The same flaw as module 11 (Cryptography, repo-wide, and the signing packages) reported it: "A Terraform repository's signing key is made as RSA 3072"</summary>

The duplicate check's note: Same `GenerateRSA` call of internal/formatdata/terraform/keys.go:71, the kept one with the import
rule (rotation.go:122) and the spec's own table; take over `GeneratedRSABits`/`GenerateRSA` (internal/openpgp/secret.go:23-31),
that every other OpenPGP repository key is Ed25519 and that Terraform 1.6 and later and OpenTofu read EdDSA, with the option of
RSA as a per-repository choice.

- **Severity / CWE:** Low / CWE-327
- **Status:** Suspicion (the code path is read: `GenerateRSA` is the only generator `terraform/keys.go` calls. Not
  verified: Q-TF-9's claim that Terraform up to 1.5 reads no EdDSA key, and whether ECDSA P-256 would be read by
  those clients; that decides whether the ecosystem forces RSA.)
- **Module:** Cryptography, repo-wide, and the signing packages
- **Location:** `internal/openpgp/secret.go:23-31` (`GeneratedRSABits`, `GenerateRSA`),
  `internal/formatdata/terraform/keys.go:71`
- **Description:** every other repository key Quader makes for OpenPGP is Ed25519 (EdDSALegacy). The key of a
  Terraform repository is RSA 3072 for the sake of Terraform 1.5 and older. Terraform 1.6 and later and OpenTofu
  link an OpenPGP library that reads EdDSA; the choice is fixed in code and not a setting.
- **Trigger condition:** a local Terraform repository is created or its key is rotated.
- **Impact:** policy only: an RSA key where the current clients would take an elliptic-curve one.
- **Fix recommendation:** make Ed25519 the default and RSA a per-repository choice for old clients, or record the
  ecosystem constraint with the client versions measured in `docs/security/repository-signing-keys.md`.
- **Regression test:** `internal/formatdata/terraform`: the key a new repository gets has algorithm 22; a unit test
  on the returned public certificate. Bytes, milliseconds.
- **Dependencies:** Q-TF-9, R-TF-008

</details>

<a id="sr-119"></a>

### SR-119: A second location element of an upstream package survives the relocation in a virtual RPM repository

- **Severity / CWE:** Low / CWE-436
- **Status:** Suspicion (verified: the reader keeps the last `location` of a package, `Relocate` rewrites
  that one alone and the build copies every other byte; not verified: that a client takes the `xml:base`
  of the first element and the `href` of the last, which is the reviewer's memory of libsolv's
  `repo_rpmmd.c`, not checked here)
- **Fixed:** 2026-12-24, with SR-021, by the change "one upstream's or one uploaded RPM metadata file can no longer fill a
  replica's memory" (package SRF-RPMMETA-1; R-RPM-016, Q-RPM-209): a `primary` whose package names its name, architecture,
  version, checksum, size or location twice is refused whole. How dnf and zypper read two locations was read, not run.
- **Module:** OS and infrastructure formats
- **Location:** `internal/formats/rpm/repodata/upstream.go:192` (`primaryRow.token`, line 214),
  `upstream.go:241` (`span`), `upstream.go:146` (`Relocate`);
  `internal/formatdata/rpm/virtual_build.go:454` (the `xml:base` rule), line 465 (the copy)
- **Description:** for a package element of an upstream's primary the reader overwrites name, arch,
  version, checksum and location with each repetition, so the last one decides. A virtual repository
  leaves out a remote member's package whose location has an `xml:base` (R-RPM-016: a client would fetch
  it past Quader) and rewrites the location's `href` to `members/<key>/...`. Both look at the last
  `location` only. A package with two location elements, the first with an `xml:base` and the second
  without, passes the rule, and its first element is copied as it is into the merged primary that Quader
  signs. A client that keeps the base of the first element and the href of the last asks the foreign host
  for `members/<key>/<href>`. The same holds for a repeated `name` or `checksum` if a client reads the
  first: Quader's patterns, claims and shadowing decided on another value than the client uses.
- **Trigger condition:** the upstream of an RPM remote that is a member of a virtual repository serves
  such a primary (signed by its key where `rpm.upstreamKeys` is set).
- **Impact:** if the client behaves so: packages of that member are fetched from a host the upstream
  names instead of through Quader, past the virtual repository's patterns, the delivery rules, the
  scanning gates and the audit, under Quader's signature of the metadata.
- **Fix recommendation:** refuse a second `name`, `arch`, `version`, `checksum` or `location` at depth 2
  of a package in `primaryRow.token` (the file is refused as other malformed metadata are).
  ```go
  if p.seen[p.cur] { return invalid("primary", "a package names its %s twice", p.cur) }
  ```
- **Regression test:** `internal/formats/rpm/repodata`: `ReadPrimary` over one package with two location
  elements returns `ErrInvalid`; the same for two `name` elements. Bytes, microseconds.
- **Dependencies:** none of the findings; R-RPM-016, R-RPM-019, Q-RPM-38. First reported as SEC-042.

<a id="sr-120"></a>

### SR-120: Ansible MANIFEST.json and FILES.json are decoded with case-insensitive, merging member names

- **Severity / CWE:** Low / CWE-436
- **Status:** Suspicion (verified: both documents are decoded into Go structs through
  `untrusted.UnmarshalJSON`, which adds no check of member names; not verified: what ansible-galaxy does
  with an archive whose two readings differ)
- **Fixed:** 2026-12-24, with SR-058, by the change "a package whose metadata file has a twin that differs only in letter case
  is refused in every format" (package SRF-ARCHIVE-1; R-ANS-010, R-ANS-031, Q-ARCH-1587, Q-ARCH-1593): `MANIFEST.json` and
  `FILES.json` are read by their exact member names, and a member used twice is refused. Of 323 collections of the public Galaxy
  the builder read, the new rule refuses none. What stays: the signature check still reads the two documents without regard to
  letter case, which can only cause a needless `digest_mismatch` (SRF-TWINNAMES-1).
- **Module:** OS and infrastructure formats
- **Location:** `internal/formats/ansible/collection/archive.go:345` (`manifestDoc`), line 355
  (`readManifest`), line 460 (`filesDoc`), line 472 (`checkFiles`), line 437 (`reduceInfo`, raw members);
  `internal/formats/untrusted/json.go:66`
- **Description:** `encoding/json` matches a member to a struct field without regard to case and takes
  every repetition: `collection_info` and `Collection_Info` fill the same map, the second merging into
  the first; `files` and `FILES` fill the same list, the second replacing the first. ansible-galaxy reads
  the exact names only. One archive can so show Quader one namespace, name, version, dependency set and
  file list and hold another under the exact names. Quader authorizes the publish, names the artifact,
  serves the dependencies and checks every member's digest by its own reading. `reduceInfo` also copies
  the kept members of `collection_info` as raw bytes into the version document (the flaw of the conda
  finding, for one version's document only).
- **Trigger condition:** a caller with deploy on a collection name of a local Ansible repository uploads
  an archive with such member names.
- **Impact:** the stored version's metadata and the checked file list differ from what the archive says
  to its client; a file the exact `files` list does not name is in the archive unchecked by the client's
  reading. Limited to the uploader's own collection.
- **Fix recommendation:** decode the top level of both documents into `map[string]json.RawMessage`,
  require the exact names, and refuse a name that occurs twice or differs from a known one by case only.
- **Regression test:** `internal/formats/ansible/collection`: an archive whose `MANIFEST.json` holds
  `collection_info` and `Collection_Info` is refused with `ReasonManifestInvalid`; one whose `FILES.json`
  holds `files` and `FILES` with `ReasonFilesInvalid`. Kilobytes, milliseconds.
- **Dependencies:** [SR-022](#sr-022); R-ANS-010. First reported as SEC-041.

<a id="sr-121"></a>

### SR-121: apk v3 indexes are signed with RSA, and an RPM remote takes SHA-1 as a file's only binding

- **Severity / CWE:** Low / CWE-327
- **Status:** Confirmed (read: the signer of a v3 index, the key's generation bound, the checksum types of
  an RPM remote; the clients' acceptance of ECDSA is the spec's own statement, Q-APK-4)
- **Documented:** 2026-12-25, as the gaps H-5062 of [repository-signing-keys.md](../../security/repository-signing-keys.md) and
  H-5063 of [rpm.md](../../spec/formats/rpm.md) (package SRI-DOCUMENT-1; Q-APK-4). No code was changed, so the finding is not
  counted as fixed. The v2 index forces an RSA key into every Alpine repository, so one key signs both indexes. RPM metadata
  name one checksum per file, so where it is SHA-1 there is no stronger one to prefer.
- **Module:** OS and infrastructure formats
- **Location:** `internal/formats/apk/adb/sign.go:101` (`sign`, the repository's key), verified side at
  line 91; `internal/repokeys/rsa.go:34` (`RSAGenerateBits` 4096, generated at line 65);
  `internal/formats/rpm/repodata/upstream.go:45` (`validChecksum`: `sha`, `sha1`),
  `internal/formats/rpm/remote.go:237`, `internal/formatdata/rpm/remote_parse.go:383`
- **Description:** the owner's policy is no RSA where the ecosystem does not force it. Two choices of the
  module are not forced. (1) A repository's one RSA 4096 key signs the v2 index, which takes RSA only, and
  the v3 index, for which the released apk and Quader's own verifier take ECDSA P-256; Q-APK-4 chose one
  key for both to spare a second key file, a decision of the development agent that stands until the
  owner objects. (2) An RPM remote accepts `sha` and `sha1` as the checksum of a metadata file and of a
  package, with no setting that refuses them: where an upstream names nothing stronger, SHA-1 is the only
  binding between a verified `repomd.xml` and the bytes. apk's v2 signatures over SHA-1 are documented
  (H-4164), the Terraform key is round 1's finding.
- **Trigger condition:** none for (1). For (2) an upstream that lists SHA-1 only, and an attacker with a
  SHA-1 collision between the upstream and Quader.
- **Impact:** a deviation from the crypto policy; no known attack on RSA 4096.
- **Fix recommendation:** put option (c) of Q-APK-4 (ECDSA P-256 for v3) to the owner; add a setting of
  an RPM remote that refuses SHA-1 checksums, on by default where the upstream's `repomd.xml` offers
  SHA-256.
- **Regression test:** `internal/formats/apk/adb`: an index signed with a P-256 key verifies with its
  public key. `internal/formats/rpm/repodata`: `ReadRepoMD` with the refusal set returns `ErrInvalid` for
  a `data` element of the type `sha`. Bytes, milliseconds.
- **Dependencies:** [SR-118](#sr-118); Q-APK-4, Q-RPM-38; H-4164, H-4025, H-4120. First reported as SEC-040.

<details>
<summary>The same flaw as module 11 (Cryptography, repo-wide, and the signing packages) reported it: "An apk repository's v3 index is signed with RSA although the v3 format and Quader's own reader take ECDSA"</summary>

The duplicate check's note: The dropped finding is the apk half of the kept one (`sign`, internal/formats/apk/adb/sign.go:101,
RSA 4096 of repokeys/rsa.go), and the kept one alone holds the RPM SHA-1 half; take over `verify` reading RSA and ECDSA
(sign.go:62-73), that `WriteIndex` already takes a list of signers (write.go:32-82), the spec place of Q-APK-4
(alpine.md:1163-1175) and the open point that no apk 3 client was run.

- **Severity / CWE:** Low / CWE-327
- **Status:** Suspicion (read `adb/sign.go` whole, `repokeys/rsa.go:20-70` and Q-APK-4. Verified: Quader's verifier
  reads RSA and ECDSA P-256 in a v3 signature block, and the repository key is RSA 4096. Not verified: that the
  released apk 3 clients read an ECDSA key file as Q-APK-4's context says; no client was run.)
- **Module:** Cryptography, repo-wide, and the signing packages
- **Location:** `internal/formats/apk/adb/sign.go:101-112` (`sign`), `sign.go:62-73` (`verify`);
  `internal/formats/apk/adb/write.go:32-82` (`WriteIndex`, `writeIndexFile`);
  `internal/repokeys/rsa.go:32-36,65` (`RSAGenerateBits = 4096`);
  `docs/spec/formats/alpine.md:1163-1175` (Q-APK-4)
- **Description:** the owner's policy is no RSA where the ecosystem does not force it. The v2 index
  (`APKINDEX.tar.gz`) forces RSA: apk 2 reads RSA or DSA only. The v3 index (ADB) does not: its signature block
  holds RSA or ECDSA, and `verify` reads both. Quader signs both indexes with one RSA 4096 key per repository.
  Q-APK-4 chose this over "RSA for v2 and ECDSA P-256 for v3" for the sake of one key file; it is a decision of
  the development agent that "stands until the owner objects", and it does not weigh the policy.
- **Trigger condition:** none; every local or virtual apk repository with a v3 index.
- **Impact:** no break today (RSA 4096, PKCS#1 v1.5 over SHA-512). A policy deviation in a key that lives for
  years: the half of the repository that only apk 3 clients read could be free of RSA and is not.
- **Fix recommendation:** put the choice before the owner with the policy named. If ECDSA is wanted: a second key
  of the kind ECDSA P-256 per repository for the v3 index (`WriteIndex` already takes a list of signers), the RSA
  key kept for v2 alone; or record in Q-APK-4 that the owner accepts RSA here.
- **Regression test:** `internal/formats/apk/adb` (unit, bytes, milliseconds): `WriteIndex` with an ECDSA P-256
  signer, read back and verified with the public key; and a test of the apk adapter that the signer of the v3
  index is not `*rsa.PrivateKey` once the decision is taken.
- **Dependencies:** [SR-145](module-11-cryptography-and-signing.md#sr-145),
  [SR-118](#sr-118) (one decision on RSA for all three); Q-APK-4,
  R-APK-010, H-4164

</details>

<a id="sr-122"></a>

### SR-122: Zstandard streams of upstream metadata are decoded with the window their frame declares

- **Severity / CWE:** Low / CWE-789
- **Status:** Suspicion (verified: `NewZstdReaderMax` sets the decoded bound only, and the decoder of
  v1.20.2 then admits a window of 512 MiB and allocates it with 1 MiB more, `framedec.go` lines 235 to
  270; not verified: how much of it becomes resident for a small stream)
- **Fixed:** 2026-12-23, with SR-018, by the change "a small compressed file can no longer make Quader reserve gigabytes of
  memory to unpack it" (package SRF-STREAM-1): the builder showed the suspicion (a frame with a 512 MiB window was accepted); a
  declared window past 64 MiB is refused. Since 2026-12-24 the package readers of Conda, CRAN and Conan and the malware walk
  hold a frame to the window its content needs, within the same 64 MiB (package SRF-CONDAZSTD-1, Q-ARCH-1598); the readers of
  upstream metadata named here are not among them.
- **Module:** OS and infrastructure formats
- **Location:** `internal/formats/untrusted/zstd.go:22` (`NewZstdReaderMax`), callers
  `internal/formats/rpm/repodata/stream.go:61` (an upstream's metadata file, bound 4 GiB),
  `internal/formatdata/deb/remote_parse.go:544` (an upstream's index, bound 1 GiB)
- **Description:** the project bounds the window where it wrote a reader for it
  (`NewZstdReaderWindow`: the data archive of a .deb, a conda remote's classic index). The two readers of
  upstream metadata use the reader without that bound, so a frame may declare 512 MiB and the decoder
  holds a buffer of that size while it streams, where the metadata's compressors use a few megabytes.
- **Trigger condition:** the upstream of an RPM or a Debian remote serves a `.zst` metadata file with
  such a frame and enough repeated bytes to fill the window (a few kilobytes compressed).
- **Impact:** up to 512 MiB of memory per stream being parsed, from outside the installation; several
  roots or directories parsed at once multiply it.
- **Fix recommendation:** give `NewZstdReaderMax` a default window bound (64 MiB as
  `debfile.MaxDictionary`) and the low-memory mode, as `NewZstdReaderWindow` sets them.
- **Regression test:** `internal/formats/untrusted`: a frame header that declares a window of 256 MiB fed
  to `NewZstdReaderMax`; the first read fails with `IsTooLarge`. Bytes, microseconds.
- **Dependencies:** [SR-018](#sr-018) (one fix site, `internal/formats/untrusted`); R-DEB-039, R-ARCH-028

<a id="sr-123"></a>

### SR-123: A conda remote without a shard index scans its whole classic index for every file it has not stored

- **Severity / CWE:** Low / CWE-400
- **Status:** Suspicion (verified: `BeforeArtifact` calls `fetchFor`, which without a shard index reads
  the stored classic index record by record until the file's name or the end; not verified: whether the
  engine's negative entry of a path stops a repeated request before the gate, and the CPU time of one
  scan)
- **Fixed:** 2026-12-24, by the change "a conda remote whose upstream has no shard index reads that upstream's package list
  once, not again for every package" (package SRL-CONDACACHE-1; R-CONDA-014, Q-CONDA-85). A replica keeps of each file a stored
  classic index lists the hash of its name, its `sha256` and its size: at most 250,000 files of one index and 1,000,000 of all
  of them together, 64 MB. The read is charged to the replica's memory at 160 bytes a record; without room it answers `503
  server_busy` and keeps nothing. A changed index is read anew, and requests that arrive during the read wait for it. The
  builder measured `linux-64` of a large public channel, 180,554 records: 1.5 to 1.7 s for a read, at a peak of 31 to 33 MB
  against 28.9 MB charged. No real conda client was run. What stays is H-5015: an index past the first bound is read for every
  file, and indexes that together pass the second are read again.
- **Module:** OS and infrastructure formats
- **Location:** `internal/formats/conda/remote.go:472` (`BeforeArtifact`), line 619 (`fetchFor`), line 758
  (`classicRecord`), line 396 (`classicReader`, up to `StreamBytes` decompressed)
- **Description:** for a package file that is not stored, the gate looks for the file's record. With a
  shard index that is one shard. Without one it decompresses and walks the subdir's classic index, which
  may be hundreds of megabytes of JSON, and for a name the index does not list it walks to the end. The
  work is done per request, before the upstream is asked, and nothing of it is kept.
- **Trigger condition:** a caller who may read a conda remote whose upstream serves no
  `repodata_shards.msgpack.zst` for the subdir asks for package files of names the index does not list,
  a new name each time.
- **Impact:** seconds of CPU and one upstream request per small request; a client installing many
  packages pays the same once per file.
- **Fix recommendation:** keep what one walk learned: a small per-replica map from the index's digest to
  the names it lists (as `indexCache` keeps a shard index), so an unlisted name is answered without a
  walk, and read the records of one package name in one pass.
- **Regression test:** `internal/formats/conda`: two gate calls for two unlisted names against a fake
  remote that counts `Open` of the classic document; the second call opens nothing. Kilobytes,
  milliseconds.
- **Dependencies:** none of the findings; R-CONDA-014, Q-CONDA-32; H-4041 and H-4042 touch the same path

<a id="sr-124"></a>

### SR-124: Text of an Ansible upstream or upload reaches PostgreSQL with NUL characters and an unbounded content name

- **Severity / CWE:** Low / CWE-158
- **Status:** Confirmed for the code path from the parser to the INSERT parameter (read statically). Not run: that
  PostgreSQL refuses the statement (a `text` value with the byte 0x00, a `jsonb` value with the escape `\u0000`, a
  CHECK of 256 characters) is the database's documented behaviour, not something this review executed. Not traced:
  which status the engine gives the caller when `OnFill` returns the database's error, and what the import task of
  a local publish shows its deployer.
- **Fixed:** 2026-12-24, by the change "Ansible content and Alpine and RPM packages whose descriptions hold characters the
  database refuses are stored instead of failing" (package SRL-ROWTEXT-1; R-ANS-031, R-ANS-034, R-ANS-035, R-ANS-053, R-ANS-056,
  Q-ANS-220). What the database refuses is replaced by U+FFFD before a text is measured or cut, for a publish and a remote
  alike; the archive stays as it was sent. A content name above 256 bytes is a warning in an archive and makes an upstream's
  document invalid. Unit tests hold it, and one case of the integration area `ansiblelocal`. What stays: a number outside the
  range the database holds still fails the statement (SRF-TEXT-3).
- **Module:** OS and infrastructure formats
- **Location:** `internal/formats/ansible/roles.go:102` (`roleFacts`, `Description`), `roles.go:153` (`cutText`),
  `roles.go:185` (`parseRoleContent`, `readme_html`); `internal/formats/ansible/galaxydoc/docs.go:62`
  (`contentName`, no length bound), `docs.go:120` (collection README), `docs.go:136` (documentation files),
  `docs.go:200` (`upstreamEntry`, entry README), `docs.go:225` (the `doc` members kept as raw JSON);
  `internal/formats/ansible/docgen/docgen.go:547` and `:566` (a README or a file of `docs/` is kept when it is
  valid UTF-8); sinks `internal/formatdata/ansible/roles_store.go:30` (`PutRoles`), `:96` (`SetRoleReadme`),
  `internal/formatdata/ansible/docs_store.go:37` (`PutDocs`); columns in
  `internal/meta/postgres/migrations/00134_ansible_roles.sql:18,30` and `00071_ansible_doc_tables.sql:40,44,64`
- **Description:** Every text the Ansible format takes from an upstream document is bounded in size and made valid
  UTF-8, but a NUL character is valid UTF-8 and passes: `cutText` only drops invalid sequences, `parseRoleContent`
  uses `strings.ToValidUTF8`, the docs blob's HTML bodies are kept as decoded (`encoding/json` turns the escape
  `\u0000` into the byte 0x00), and the `doc` members of an entry are stored as the upstream's raw JSON, escape
  included. The short fields beside them are guarded (`bounded`, `roleWords`, `shortText` refuse or drop control
  characters), the long ones are not. `contentName` holds a content name to a grammar but to no length, while the
  column allows 256 characters. The values are written in the transaction of the fill (`OnFill` at
  `internal/formats/ansible/remote.go:312`, `roles.go:193`, `roles.go:239`), so a statement PostgreSQL refuses
  fails the transaction that stores the document: the document is never stored and the request ends in an error
  of Quader's instead of a refusal that names the upstream's document. The generator of a local publish has the
  same hole: `docgen` keeps a README or a `docs/` file that is valid UTF-8, and `PutDocs` runs in the publish's
  commit (`internal/formats/ansible/hooks.go:171`). Terraform's code shows the intended treatment
  (`providerdocs.noNUL`, `moduledoc.Text` end or replace a NUL before a row is written).
- **Trigger condition:** (a) The upstream of an Ansible remote repository answers a role lookup or search, a
  role's content document or a version's docs blob whose description, README or documentation holds a NUL, or a
  docs blob with a content name longer than 256 characters. An upstream is untrusted by the brief. (b) A user with
  the deploy right publishes a collection whose README.md, `docs/` file or role README holds a NUL byte.
- **Impact:** No data is disclosed or changed. (a) The lookup, the search page or the documentation of that
  upstream's role or version cannot be stored: an install of the role through the remote fails for as long as the
  upstream sends the text, the failure reads as Quader's fault (hard to tell from an outage, against the rule
  that a failed download from a remote says whose it was), and the docs fetch is asked again on its retry period.
  In a virtual repository `virtualRolesFind` (`internal/formats/ansible/virtual_roles.go:127`) passes on to the
  next member, so the damage stays with the one member. (b) The publish fails after the archive was spooled,
  read and scanned, with a database error instead of the 422 the other content checks give.
- **Fix recommendation:** One helper for upstream and generated text, used wherever a long text is kept:
  ```go
  func rowText(s string) string { return strings.ReplaceAll(strings.ToValidUTF8(s, "\uFFFD"), "\x00", "\uFFFD") }
  ```
  Apply it in `cutText`, `parseRoleContent`, `ParseUpstreamDocs` (README, files) and `upstreamEntry`; refuse a
  `doc` member that holds the escape `\u0000` (or decode and encode it again through the helper); bound
  `contentName` to 256 bytes and answer `ErrDocsInvalid` past it; in `docgen` treat a body with a NUL as it
  treats one that is not UTF-8 (the warning `CodeFileNotUTF8`, the file left out).
- **Regression test:** `internal/formats/ansible/galaxydoc`: `ParseUpstreamDocs` of a blob of a few hundred bytes
  whose README HTML, one file and one entry's `doc.description` hold the escape returns a set in which no
  `Body`, `ReadmeHTML` or `Doc` contains 0x00 or the escape; a content name of 300 characters returns
  `ErrDocsInvalid`. `internal/formats/ansible`: `roleFacts` and `parseRoleContent` with the escape return text
  without 0x00. `internal/formats/ansible/docgen`: a README.md with one NUL byte yields a warning and no README.
  Unit tier, bytes of data, milliseconds; no database needed.
- **Dependencies:** none

<a id="sr-125"></a>

### SR-125: Text of an apk package, a conda about file and an RPM's SOURCERPM reaches PostgreSQL unchecked

- **Severity / CWE:** Low / CWE-20
- **Status:** Confirmed for apk and RPM up to the statement's parameter (read: `parsePkgInfo`, `set`, the
  v3 `info`, `row`, `commitFill`, `PutPackage` of both stores, the columns of `00297_apk.sql` and
  `00299_rpm.sql`, `checkIdentifiers`, `forbidden`). Suspicion for conda: `ParseAbout` and `attributesOf`
  were read, the host's `SetVersionAttributes` was not. Not run: that PostgreSQL refuses a `text` value
  that is not UTF-8 or holds 0x00, and a `jsonb` value with the escape of NUL, is its documented behaviour.
- **Fixed:** 2026-12-24, by the same change as SR-124 (package SRL-ROWTEXT-1; R-APK-003, R-APK-004, R-RPM-005, Q-APK-120). The
  descriptive text of an Alpine package and the source package's name of an RPM are cleaned where they are read; an Alpine
  relation that is no valid UTF-8 refuses the package. Its builder found nothing to change for conda, whose record is stored as
  bytes and whose names are held to grammars.
- **Module:** OS and infrastructure formats
- **Location:** `internal/formats/apk/apkfile/pkginfo.go:67` (`set`: `pkgdesc`, `url`, `license`,
  `origin`, `maintainer`, `commit` kept as read), `internal/formats/apk/adb/decode.go:145` (`info`, blobs
  as strings), `internal/formats/apk/upload.go:96` (`row`), `internal/formats/apk/hooks.go:81`,
  `internal/formats/apk/remote_fill.go:118` (`commitFill`), `internal/formatdata/apk/store.go:127`
  (`PutPackage`); `internal/formats/rpm/upload.go:58` (`SourceRPM`),
  `internal/formats/rpm/repodata/render.go:190` (`forbidden` passes bytes above 0x7F),
  `internal/formatdata/rpm/store.go:177`; `internal/formats/conda/condapkg/about.go:32` (`ParseAbout`),
  `internal/formats/conda/view.go:103` (`attributesOf`), `internal/formats/conda/hooks.go:123`
- **Description:** the identity of a package is held to a grammar in all three formats, its descriptive
  text is not. An apk package's description, URL, licence, origin, maintainer and commit are the bytes of
  a `.PKGINFO` line or of an ADB blob and go into `text` columns as they are; a line may hold a NUL or
  bytes that are no UTF-8. An RPM's SOURCERPM is refused only for control characters. A conda package's
  `about.json` and the licence of its `index.json` are decoded from JSON, where the escape of NUL becomes
  the byte, and marshalled into the version's `jsonb` attributes. The statement fails inside the commit
  of the upload or of the remote's fill. Debian shows the intended treatment (`debfile.text`: valid UTF-8,
  no control character, before a row is written).
- **Trigger condition:** (a) the upstream of an apk remote serves a package whose maintainer or
  description is not UTF-8 (old packages in Latin-1 exist) or holds a NUL; (b) a deployer uploads such an
  apk, RPM or conda package.
- **Impact:** no data is disclosed or changed. The package cannot be stored: a client of the remote gets
  an error of Quader's for a file the upstream serves, on every attempt, and an upload ends in a database
  error after it was spooled and read instead of a 422 that names the field.
- **Fix recommendation:** one helper for descriptive text, used where a row is built:
  ```go
  func rowText(s string) string { return strings.ReplaceAll(strings.ToValidUTF8(s, "\uFFFD"), "\x00", "\uFFFD") }
  ```
  in `apk.(*incoming).row` (and the dependency texts), for `SourceRPM` (or refuse it in `checkIdentifiers`
  when it is not UTF-8), and in `condapkg.ParseAbout` and the licence of `attributesOf`.
- **Regression test:** `internal/formats/apk`: `row` of an `Info` whose description holds the bytes 0xFF
  and 0x00 returns a description that is `utf8.ValidString` and holds no NUL; `internal/formats/conda/condapkg`:
  `ParseAbout` of a summary with the escape returns no NUL; `internal/formats/rpm/repodata`: a header with
  a SOURCERPM of 0xFF is refused or cleaned. Bytes, microseconds; no database needed.
- **Dependencies:** [SR-124](#sr-124) (the same class and the same helper); R-APK-003, R-APK-015, R-CONDA-022

## Documented gaps the review met again

Gaps the project has already written down (an `H-` id, a decision), met again in the code. They are not findings.

| Documented as | What | Severity | Where |
|---|---|---|---|
| H-4025 (`docs/spec/formats/alpine.md`) | a v2 apk package's identity is the SHA-1 of its control member | Low | `internal/formats/apk/apkfile/members.go:84` |
| H-4164 (`docs/security/artifact-signatures.md`) | an apk signature of the type `RSA` is verified over SHA-1 | Low | `internal/formats/apk/apkfile/signature.go:61` |
| H-4027 (`docs/spec/formats/alpine.md`) | `DSA` signature members are read and never verified | Info | `internal/formats/apk/apkfile/signature.go:22` |
| H-4035 (`docs/spec/formats/alpine.md`) | the connection test reads an upstream's index outside the memory guard (the reader of the finding on v3 indexes) | Low | `internal/formats/apk/remote_probe.go` (not read) |
| H-3734 (`docs/security/terraform.md`) | a Git location's tree is bound by SHA-1 without collision detection | Low | `internal/formats/terraform/git_pack.go:283` |
| H-3042, H-3043 (`docs/security/terraform.md`) | a provider version is verified with the keys of the answer it verifies, or with none | Medium | `internal/formats/terraform/mirror_verify.go:34` |
| H-2560, H-727 (`docs/security/deb-virtual.md`) | a merged paragraph is signed with the Size and SHA256 the member's index states | Medium | `internal/formats/deb/index/merge.go:251` |
| H-736 (`docs/security/deb-remote.md`) | a Release and its Release.gpg are stored before they are verified as a pair | Low | `internal/formats/deb/handlers_remote.go:154` |
| H-4001 (`docs/spec/formats/rpm.md`) | a remote without `rpm.upstreamKeys` verifies no repomd.xml | Medium | `internal/formats/rpm/remote_snapshot.go:241` |
| H-1163 (`docs/security/clamav-definitions.md`) | a definitions container is held to its legacy RSA signature over MD5 | Low | `internal/formats/clamav/cvd/header.go:43` |
| H-4050, H-4051 (`docs/spec/formats/conda.md`) | a `.tar.bz2` is walked only to the end of its `info/` run | Low | `internal/formats/conda/condapkg/package.go:224` |
| H-3738 (`docs/security/terraform.md`) | a remote's S3, GCS and SSH keys read whatever object or repository the upstream's download answer names on their hosts | Medium | `internal/formats/terraform/remote_modules.go:477` (`withAccess`), `module_sources.go:401` |
| H-3739 (`docs/security/terraform.md`) | an `http://` source without a checksum is fetched and kept | Low | `internal/formats/terraform/module_sources.go:380`, `module_location.go:319` |
| H-2965, H-3046 (`docs/security/terraform.md`) | a remote module is bound by nothing but an optional `checksum=sha256:`; a signed location is read from the stored answer | Low | `internal/formats/terraform/remote_modules.go:360` (`moduleBeforeArtifact`) |
| H-4042 (`docs/spec/formats/conda.md`) | a remote stores a file no record names unverified and marks it; a fetch whose pending entry was dropped (`pendingFetches.put` at 10,000 entries) is treated the same | Low | `internal/formats/conda/remote_fill.go:136`, `remote.go:168` |
| H-4103 (`docs/spec/formats/conda.md`) | a classic index whose info names a `base_url` is refused | Info | `internal/formats/conda/remote.go:388` |
| H-4137 (`docs/spec/formats/rpm.md`) | a virtual's build holds each member's file (256 MiB) and the merged files in memory | Low | `internal/formatdata/rpm/virtual_build.go:401` |
| H-4001 (`docs/spec/formats/rpm.md`) | without `rpm.upstreamKeys` the primary and module files of this round's findings are bound to an unsigned `repomd.xml` | Medium | `internal/formatdata/rpm/remote_parse.go:203` |
| H-4120 (`docs/spec/formats/rpm.md`) | a stored package of a SHA-1 or SHA-512 row is not checked after the fact | Low | `internal/formatdata/rpm/remote_parse.go:265` |
| H-4164 (`docs/security/artifact-signatures.md`) | apk v2 signatures over SHA-1 are accepted (the third part of SEC-040) | Low | `internal/formats/apk/apkfile/signature.go:61` |
| H-739 (`docs/security/deb-remote.md`) | a file below a `*.diff/` directory other than its Index is passed through unverified; the Index a release does not list is passed through too | Low | `internal/formats/deb/handlers_remote.go:328` |
| H-625 (`docs/spec/formats/debian.md`) | a pool file no parsed index names is stored unverified under `verify-if-available` and counted | Low | `internal/formats/deb/remote_gate.go:84` |
| H-840 (`docs/spec/formats/ansible.md`) | a role archive has no announced digest; the checksum policy alone decides | Low | `internal/formats/ansible/remote_gate.go:22` |
| H-4130 (`docs/spec/formats/conda.md`) | a caller who may not read every member of a virtual gets the classic index merged per request | Low | `internal/formats/conda/handlers_virtual.go:376` |
| no id, stated design (`docs/security/ansible.md:123`) | the import task of a publish is read without a decision of its own, guarded by its random id | Info | `internal/formats/ansible/handlers_local.go` (`handleImport`), `internal/formats/ansible/virtual_gate.go:121` |
| H-4054 (`docs/spec/formats/conda.md`) | a record whose file name Quader cannot read, or whose name is another package's, is left out of a built index (the check the first finding passes) | Low | `internal/formats/conda/repodata/merge.go:123` |
| H-891 (`docs/spec/formats/ansible.md`, `docs/security/ansible-documentation.md:77`) | fragments of `ansible.builtin` and of other collections are not merged into a generated entry | Info | `internal/formats/ansible/docgen/fragments.go:30` |
| Q-RPM-95, stated design (`internal/formats/rpm/remote_probe.go:184`) | the connection test offers the key the upstream publishes beside its signature; only a person's act puts it into `rpm.upstreamKeys` | Info | `internal/formats/rpm/remote_probe.go:184` |
| H-4001 (`docs/spec/formats/rpm.md`) | a remote without `rpm.upstreamKeys` is told so by the test and still verifies nothing | Medium | `internal/formats/rpm/remote_probe.go:120` |

## Checked and found sound

| Defence | Where |
|---|---|
| ar reader: eight members, sizes checked against the body, no long names, bodies as sections | `internal/formats/untrusted/ar.go` |
| .deb control archive: 16 MiB member bound, entry count, expanded bytes and ratio, one regular `control` | `internal/formats/deb/debfile/debfile.go` |
| .deb data archive: stream only, no extraction, entry bound, deadline, 64 MiB dictionary, links kept as names | `internal/formats/deb/debfile/contents.go` |
| deb822 parser: strict names, one field once, no control characters, 512 fields, 1 MiB per field, linear | `internal/formats/deb/control/parse.go`, `control.go` |
| Packages and Release are written from parsed fields, a value's line feed becomes a continuation line | `internal/formats/deb/control/control.go` (`Bytes`), `internal/formats/deb/index/packages.go`, `release.go` |
| a member's Filename of a merge cannot leave `members/<key>/`; name, version and arch held to a grammar | `internal/formats/deb/index/merge.go` |
| Release reader: 16 MiB, 200,000 files, paths without dot segments, SHA-256 required | `internal/formats/deb/release/release.go` |
| RPM header: declared size checked before allocation, buffer grows with what arrives, typed and aligned entries | `internal/formats/rpm/rpmfile/header.go` |
| repodata XML: every text and attribute escaped, control characters refused or replaced | `internal/formats/rpm/repodata/render.go` |
| RPM path grammar: no dot segments, bounded length and depth, repodata/ and members/ reserved | `internal/formats/rpm/paths.go` |
| RPM publish: deploy on the package of the file name before the body; a name of another form never commits | `internal/formats/rpm/upload.go` |
| RPM remote: repomd.xml verified with the keys before a snapshot is stored; files held to its checksums | `internal/formats/rpm/remote_snapshot.go`, `remote.go` |
| apk v2 reader: member-wise gzip, ratio and byte bounds, eight signatures of 64 KiB, datahash compared | `internal/formats/apk/apkfile/apkfile.go`, `members.go` |
| APKINDEX is written from v2 packages only, whose values are single lines of .PKGINFO | `internal/formats/apk/dirindex/dirindex.go`, `apkindex/apkindex.go` |
| ADB values: every offset and length checked against the block, 63-bit integers | `internal/formats/apk/adb/adb.go` |
| apk upstream keys: RSA of 2048 to 16384 bits or ECDSA P-256, no private key, 32 keys | `internal/formats/apk/adb/keys.go` |
| v3 signature: version 0 and SHA-512 only, the first block of a trusted key decides | `internal/formats/apk/adb/sign.go` |
| apk and conda publish: deploy on the path's package before the body is read | `internal/formats/apk/upload.go`, `internal/formats/conda/upload.go` |
| .conda: exactly three stored members, the pkg member never opened, info files of 1 MiB as JSON objects | `internal/formats/conda/condapkg/package.go` |
| conda record: md5, sha256, size and run_exports of index.json dropped and written from the stored bytes | `internal/formats/conda/condapkg/record.go` |
| collection archive: names without dot segments, links never read through, every member held to FILES.json | `internal/formats/ansible/collection/archive.go` |
| Ansible YAML: aliases, anchors, tags and merge keys refused or expanded under a node and depth bound | `internal/formats/ansible/docgen/shape.go` |
| Git pack: object count, inflated bytes, delta depth and target size bounded; ids recomputed; no link, no submodule | `internal/formats/terraform/git_pack.go` |
| pkt-line reader: lengths of 4 to 65520, 10,000 refs, object ids of 40 hex digits | `internal/formats/terraform/git_source.go` |
| module archive names: relative, no `..`, no backslash, no drive, no control character | `internal/formats/terraform/archive.go` (`entryName`) |
| uploaded SHA256SUMS: every line names an uploaded file with its digest, every zip listed once | `internal/formats/terraform/sums.go` |
| generic remote: a redirect target inside the upstream is authorized for read again before it is fetched | `internal/formats/generic/routes.go`, `names.go` |
| Debian pool read and delete: permission on the package of the path, claim under the package row lock | `internal/formats/deb/handlers_local.go` |
| ClamAV container: member walk through the bounded tar reader, index of 1 MiB, strict file names | `internal/formats/clamav/cvd/members.go`, `header.go` |
| RPM attached documents: deploy on the path, then the merge's own readers as the check | `internal/formats/rpm/documents.go`, `repodata/attached.go` |
| upstream XML: strict decoder, a declaration with an internal subset refused, token, element, depth and count bounds, no namespace declared below the root | `internal/formats/rpm/repodata/stream.go` |
| `repomd.xml`: one data element per type, locations relative and inside the root, SHA-1 or SHA-2 in hex of its length | `internal/formats/rpm/repodata/upstream.go` (`ReadRepoMD`, `RelativePath`) |
| a virtual's member file is held to the checksum its `repomd.xml` names before it is read | `internal/formatdata/rpm/virtual_build.go` (`data`) |
| conda shard index and shard: a declared count allocates at most 4,096 slots, a name and a file once, a hash of 32 bytes, records kept as checked values | `internal/formats/conda/repodata/shards.go` |
| conda classic reader: streaming, a member name of 1 KiB, the info of 64 KiB, a record bounded and nested within the depth bound | `internal/formats/conda/repodata/repodata.go` |
| conda remote: a shard held to its hash and to the one name the index gives it; a listed file to its record's sha256 and size; a base that is no http or https URL refused | `internal/formats/conda/remote.go`, `remote_fill.go` |
| Terraform module locations: owner, repository, ref and subdirectory held to plain grammars; `file:`, local paths, unknown getters and fragments refused; a credential over HTTP refused | `internal/formats/terraform/module_location.go`, `module_sources.go` |
| a location's credential is taken off before the answer is stored and off every refusal's text | `internal/formats/terraform/module_sources.go` (`stripLocationSecrets`), `module_location.go` (`quoteLocation`) |
| download answer: 64 KiB document, 4 KiB location, no control character; versions outside the grammar left out | `internal/formats/terraform/remote_modules.go` |
| Terraform reads: package, version and path decided before any lookup; an anonymous caller of discovery gets the login alone | `internal/formats/terraform/handlers.go` |
| a Terraform remote answers the network mirror only for its own upstream's hostname | `internal/formats/terraform/mirror_handlers.go:123`, `mirror_names.go` |
| provider publish: preamble bound, every part a named file of the release, a file once, at least one and at most a bounded number of zips, manifest JSON bounded; every stored path decided before the commit | `internal/formats/terraform/provider_files.go`, `provider_upload.go` |
| .tf reader: file count and sizes bounded before the parse, tokens checked for nesting, unary runs and conditionals, a panic recovered, nothing evaluated | `internal/formats/terraform/hclread/hclread.go` |
| provider documentation archive: bounded tar reader, entries, pages, file and total bytes bounded | `internal/formats/terraform/providerdocs/read.go` (first 140 lines) |
| apk publish: the file name splits one way only, so the name decided before the body is the name stored | `internal/formats/apk/routes.go` (`splitFile`), `upload.go` (`publish`, `checkName`) |
| apk reads: the index, a package and the keys are decided before any lookup; a remote serves no keys | `internal/formats/apk/handlers.go`, `index.go`, `handlers_keys.go`, `handlers_remote.go` |
| Debian remote: read decided on name and version; an index served only while its SHA-256 is the listed one; a directory without a verified release serves nothing when keys are set | `internal/formats/deb/handlers_remote.go` |
| Debian remote parse: the index is held to the release's SHA-256 before a row is written; rows written in batches; file names held to a grammar of 1,024 bytes | `internal/formatdata/deb/remote_parse.go` (lines 380 to 560) |
| generic virtual checksum files: read decided on the file, the member chosen by the resolver's plan, a digest answered as text | `internal/formats/generic/virtual.go`, `checksum.go` |
| Ansible publish: the declared digest is hex before it is echoed, the multipart preamble bounded, the declared name decided before the number is looked at | `internal/formats/ansible/publish.go` (first 250 lines) |
| ClamAV reads: database and version decided before the stored file is looked up | `internal/formats/clamav/handlers.go` |
| Every route of an Ansible remote decides the read before a lookup (names through the read scope, a collection on package and path, a role on `role/<id>`); names and versions are held to their grammars | `internal/formats/ansible/handlers_remote.go` |
| An upstream's `download_url` and docs address must be http(s) without userinfo on the upstream's origin or a listed extra host, never http under an https upstream; documents bounded to 16 MiB; identity of a version document equals the path's | `internal/formats/ansible/remote.go`, `remote_docs.go`, `remote_target.go` |
| Role documents: hosts https and listed only, entries dropped by grammar, `github_user` and `github_repo` removed, addresses rewritten to Quader's, archive path built from the document's own role id | `internal/formats/ansible/roles.go` |
| An upstream's HTML is never served as received: stored as `html`, sanitized on every serving through the host's sanitizer; version documents are rendered again with Quader's addresses only | `internal/formats/ansible/galaxydoc/docs.go`, `galaxydoc.go` |
| The archive of a remote collection is verified against the SHA-256 its version document announced, whatever the checksum policy says | `internal/formats/ansible/remote_gate.go` |
| The Galaxy API of a virtual repository decides the read on the package first; a member's version document must name the collection and version asked for and is rendered neutrally; a publish and a signature act on a request made for the deployment target and are decided there | `internal/formats/ansible/handlers_virtual.go`, `virtual_gate.go` |
| Roles through a virtual repository: the served id names a member only by a hash tag, the member must be in the caller's plan, the member's own handler decides the read, answers are held to 16 MiB | `internal/formats/ansible/virtual_roles.go` |
| The documentation generator scans literals in one pass, evaluates nothing, uses no regular expression on input, reserves its budget before a read (512 KiB literal, 2 MiB source, 256 MiB scanned, 40 MiB held) | `internal/formats/ansible/docgen/scan.go`, `docgen.go` |
| RPM reads and deletes are decided on name and EVR of the row before existence shows; generated files on their path; a virtual's metadata needs an unrestricted read of every active member; a member file needs plan membership and the cache gate | `internal/formats/rpm/handlers.go`, `remote_handlers.go`, `handlers_virtual.go`, `exposed.go` |
| deb index files are decided on their path, a virtual's by the gate; a caller who may not fill gets the cached index only; member paths must start `pool/` and be plan-decided | `internal/formats/deb/handlers_dists.go`, `handlers_virtual.go`, `handlers_keys.go` |
| A deb remote decides the read before it looks at a path; a release is served only while a key of the remote verifies the stored bytes (fails closed after a key change, rollback refused by Date); an index only while its SHA-256 is the one the release lists; an exchanged index is checked by size and SHA-256 | `internal/formats/deb/handlers_remote.go` |
| A by-hash file is announced with the digest of its path and checked whatever the policy; a package file with the SHA-256 and size of the newest parsed index | `internal/formats/deb/remote_gate.go` |
| Upstream deb indexes: 256 MiB download, 1 GiB decompressed, 1,000,000 paragraphs, rows flushed in batches, descriptions 8 KiB each and 64 MiB per index, file names at most 1,024 bytes without dot segments, control or bidi characters; the index is checked against the release digest before rows | `internal/formatdata/deb/remote_parse.go`, `remote_parse_generation.go`, `remote_descriptions.go` |
| apk virtual merge is keyed by members' file sums, settings, keys, endpoint and exposure; kept decisions are asked again per request; remote members' files are verified with the current keys; names and versions are checked in both index readers, a v2 entry refuses a field twice | `internal/formats/apk/virtual.go`, `merge.go`, `apkindex/apkindex.go` |
| The ADB block reader takes one ADB block first, at most 8 signature blocks of 64 KiB, refuses extension blocks and non-zero padding, bounds the inflated total | `internal/formats/apk/adb/read.go`, `adb/decode.go` |
| Terraform provider routes decide the read on package, version and path before a lookup; download URLs are Quader's own with the request token's grant; only the file of the asked platform is named; the signing key route is a read of the repository | `internal/formats/terraform/provider_handlers.go` |
| Provider zips are read through the bounded zip reader (64 entries, 2 GiB, 100:1, relative names, executable at root); module repack streams within the format limits with the panic contained | `internal/formats/terraform/provider_zip.go`, `module_repack.go` |
| Discovery documents are held to 64 KiB and each service address to the upstream's scheme and host without a query; a download answer must name the expected OS, architecture and file, a 32-byte sum and absolute http(s) URLs without userinfo | `internal/formats/terraform/mirror_docs.go`, `remote.go`, `mirror_handlers.go` |
| A virtual Terraform repository refuses any member location outside Quader and restricts `qdr_member` to plan members | `internal/formats/terraform/virtual_mirror.go`, `virtual_handlers.go` |
| Provider documentation comes only from the fixed host of the known registry, NUL replaced, slugs by grammar, index 8 MiB and page 2 MiB; a module's README is cut, made valid UTF-8 and ended at a NUL | `internal/formats/terraform/providerdocs/*.go`, `moduledoc/moduledoc.go` (function list and bounds only) |
| A generic remote bounds the name document to 12 KiB, refuses moved answers, takes the upstream's digest as a hint only; signature sniffing is bounded to 16 OpenPGP parts | `internal/formats/generic/remote.go`, `modulelayout.go`, `signatures.go` |
| conda: a package file is decided on name and version before the class switch; a caller restricted by package gets filtered indexes and a shard only for a name it reads wholly in the member the name is chosen from; an earlier shard is served only for a name still chosen from that member | `internal/formats/conda/handlers_local.go`, `handlers_remote.go`, `filter.go`, `handlers_virtual.go` |
| An empty action list of a target is a read | `internal/authz/decide.go:566` (other module, read for `handlers_local.go` of Ansible) |
| Debian upload: name, version, architecture and source held to their grammars before the pool path is built; deploy decided on name, version and pool path before ownership, the shadowing check and a create-only commit; at most 16 values per coordinate parameter and 32 coordinates | `internal/formats/deb/handlers_upload.go`, `inspect.go`, `names.go` |
| Debian routes: a segment is decoded once and may hold no slash, a by-hash name is 64 lower-case hex digits, a leading `./` matches flat routes only, writes are of the local class | `internal/formats/deb/routes.go` |
| Debian path classes: a package and version only from a file name of the full form, a routing name otherwise, documents without a package | `internal/formats/deb/paths.go` |
| Debian relation fields: linear parser, 2,000 relations, names, architectures and profiles by grammar | `internal/formats/deb/control/relations.go` |
| The contents job writes text only as valid UTF-8 without control characters, and a refusal as a state of the row | `internal/formatdata/deb/contents.go`, `internal/formats/deb/debfile/contents.go` (`text`) |
| A virtual Debian build takes a remote member only with upstream keys and a verified release, refuses an expired one and one dated before the recorded one, and reads a member's index under 1 GiB | `internal/formatdata/deb/virtual_build.go` |
| A Debian mirror needs upstream keys, verifies InRelease or the Release pair, and builds by-hash addresses from digests and paths the release reader held to hex and to paths without dot segments | `internal/formatdata/deb/mirror_sync.go`, `internal/formats/deb/release/release.go` (`parseSection512`, `validPath`) |
| conda paths: subdir grammar, a file name cut from the right under grammars that leave no hyphen in version or build, a shard name of 64 lower-case hex digits | `internal/formats/conda/routes.go`, `condapkg/filename.go`, `condapkg/names.go`, `version/version.go` |
| conda about facts: bounded lengths, links only http or https with a host | `internal/formats/conda/condapkg/about.go` |
| conda removal and restore take the names' package locks in sorted order and rewrite the shards in the same transaction | `internal/formats/conda/delete.go` |
| Ansible documentation routes: the read and the wiki check are decided before a row or a stored document is read; a virtual repository asks the wiki check again per member; a validator match loads nothing | `internal/formats/ansible/handlers_docs.go`, `handlers_remote_docs.go` |
| Ansible role search: only four words and two numbers pass, each bounded; the answer keeps the roles the patterns, the delivery rules and the caller's read scope admit, without a download address; a narrow caller's page counts its own roles only; nothing is stored | `internal/formats/ansible/role_search.go` |
| Ansible discovery: a prefix is relative, at most 128 bytes, without query, scheme, backslash or dot segment, and every address is built by the one builder of upstream addresses | `internal/formats/ansible/remote_discovery.go` |
| Ansible copy hook: tombstone and number checked, the claim taken under the package lock, the archive only under its own name and version | `internal/formats/ansible/copy.go` |
| Ansible markup: one pass pairs the parentheses, every text is HTML-escaped, links only http or https, nesting 4, the input cut at its bound | `internal/formats/ansible/docgen/markup.go` (lines 120 to 523) |
| Ansible argument specs: the file is held to its bound before the parse, an alias counts as the copy it makes | `internal/formats/ansible/docgen/argspecs.go` |
| Ansible version merge: keyed by the sort key, a digest conflict between members recorded, at most 512 upstream pages per merge | `internal/formats/ansible/merge/merge.go`, `virtual_remote.go` |
| Ansible signature detection: a version document checked as JSON, 16 signatures of bounded size | `internal/formats/ansible/signatures.go` |
| Terraform module archive: entry names relative without `..`, drive, backslash or control character; a zip's entries checked and summed against the stream bound; the README capped, ended at a NUL, made valid UTF-8; views and `.tf` files bounded with a deadline | `internal/formats/terraform/archive.go`, `moduledoc/moduledoc.go` (lines 1 to 300) |
| A remote module's download answer is Quader's own grant address with a directory held to a grammar; the delivery rules are asked before the location | `internal/formats/terraform/remote_module_handlers.go` |
| Terraform mirror names: hostname labels by grammar, a port in canonical form, stored paths classified by the release's own file names | `internal/formats/terraform/mirror_names.go` |
| Terraform key import: parsed by the OpenPGP package, RSA only, a fingerprint known anywhere refused, the secret cleared and stored sealed; resealing in batches | `internal/formatdata/terraform/rotation.go` (lines 60 to 200), `reseal.go` |
| RPM connection test: `repomd.xml` read under 1 MiB, verified with the configured keys; a key is offered only when it verifies the answer's signature, with its fingerprint shown | `internal/formats/rpm/remote_probe.go`, `remote_shipped.go`, `keys/keys.go` |
| An RPM remote's fill names the package by its parsed row or its path and parses no package; signature detection reads the lead and the signature header only | `internal/formats/rpm/remote_fill.go`, `signatures.go` |
| RPM dependency conversion is linear; a stored entry is decoded under 64 MiB by the strict XML decoder | `internal/formats/rpm/repodata/deps.go` (lines 1 to 200), `describe.go` |
| apk exposure: a version range of 256 bytes of comparators with valid versions; the cut index is kept under a key of its sources, the keys, the endpoint and the exposure fingerprint and signed with the repository's key | `internal/formats/apk/exposure.go`, `exposed.go` |
| `.PKGINFO`: a single key once, the four required keys, numbers not negative, a datahash of 32 bytes, name, version and architecture by grammar | `internal/formats/apk/apkfile/pkginfo.go`, `info.go` |
| Bastion body routes match whole segments; a probe answer is classed by its media type | `internal/formats/catalog/bastion.go`, `catalog.go` (lines 640 to 727) |

## Not reviewed

What was still unread when the last round ended.

| Not read | Why |
|---|---|
| `internal/formats/deb/remote.go`, `remote_fill.go`, `remote_reparse.go`, `mirror.go`, `copy.go`, `hooks.go`, `catalogue.go`, `handlers.go`, `bind.go`, `index/held.go`, `index/retention.go`, `version/version.go`, `advisorykey/`, `rows/` | time |
| `internal/formatdata/deb/remote_store.go`, `remote_names.go`, `keys_store.go`, `build.go`, `build_store.go`, `local_store.go`, `describe.go`, `housekeeping.go`, `journal_replay.go`, `virtual_held.go`, `virtual_store.go`, `mirror_store.go`, `remote_parse.go` lines 1 to 380, `remote_parse_generation.go` outside 310 to 440, `virtual_build.go` after `releaseText` | time |
| `internal/formats/apk/remote_probe.go`, `mirror.go`, `hooks.go` outside line 81, `catalogue.go`, `read_index.go`, `signatures.go`, `adb/write.go`, `version/version.go`, `version/sortkey.go`, `advisorykey/`, `settings.go`, `view.go` | time |
| `internal/formats/rpm/exposure.go`, `remote_catalogue.go`, `hooks.go`, `read_index.go`, `build/`, `repodata/files.go`, `repodata/deps.go` after line 200, `rpmver/`, `advisorykey/`, `setup.go`, `view.go`; `internal/formatdata/rpm/build.go`, `index.go`, `depth.go`, `remote.go`, `exposed.go`, `virtual_store.go`, `store.go` outside `PutPackage` | time |
| `internal/formats/conda/handlers_built.go`, `shadow.go`, `catalogue.go`, `build.go` outside `virtualBuild` and `remoteBuild`, `virtual.go` outside `pick` and `classicNames` (the choice and its key), `index.go` after line 215, `delivery.go` lines 1 to 170, `version/spec.go`, `hooks.go` lines 1 to 114, `setup.go`, `view.go` | time |
| `internal/formats/ansible/virtual.go`, `mirror.go`, `hooks.go` outside 150 to 180, `deprecation.go`, `held.go`, `match.go`, `paths.go`, `routes.go`, `catalogue*.go`, `wikigate.go`, `version/`, `rows/`; `internal/formatdata/ansible/*` except `docs_store.go` 1 to 140 and `roles_store.go` 25 to 110 (the reindex and fetch jobs, the task store) | time |
| `internal/formats/terraform/virtual.go`, `mirror_docs.go` outside 23 to 70, 114 to 192 and 265 to 328, `provider_docs.go`, `providerdocs/frontmatter.go`, `providerdocs/index.go`, `providerdocs/callouts.go`, `moduledoc/moduledoc.go` after line 300, `copy.go`, `hooks.go`, `format.go`, `names.go`, `provider_names.go`, `version/`, `rows/`; `internal/formatdata/terraform/docs.go`, `docs_fetch.go`, `reindex.go`, `reindex_providers.go`, `resign.go`, `remote.go`, `store.go`, `rotation.go` outside 60 to 200 | time |
| `internal/formats/generic/setup.go`, `generic.go`, `guide.go`; `internal/formats/catalog/settings.go`, `catalog.go` outside 640 to 727, `bound.go`, `namespaces.go`; `internal/formats/clamav/format.go`, `hooks.go`, `view.go`, `port.go`, `rows/`, `cvd/levels.go` | time; settings validation and declared facts, no foreign data |
| `docs/security/deb-*.md`, `ansible*.md`, `terraform.md` beyond the gap headings and the rows cited in the rounds: whether each stated defence holds in code | time |
| Whether the signature worker calls `rpmHeader` (and so `rpmfile.Read`) for a remote's package before a key decides | other module (`internal/signatures`) |
| Whether `SetVersionAttributes` of the format host cleans a NUL escape before the `jsonb` write; which status a failed commit or fill gives the caller | other module (format host, remote engine) |
| Whether conda, mamba and rattler read a record's `name` as the first finding assumes; the run times and sizes computed in the findings | not verifiable statically |

## Notes

**Round 1.**

- Reading order of this round: the binary and archive readers first (rpmfile, debfile and control, apkfile, adb,
  apkindex, condapkg, the collection archive, the Git pack, the ClamAV container), then the index writers, then
  the order of authorization on the publish and delete routes. The remote, mirror and virtual modes were read
  only where a reader led into them.
- The two RPM findings and the v3 index finding share one cause: a bound per value where the cost is the product
  of two declared numbers. The same pattern is worth a look in the readers this round did not reach
  (`repodata/stream.go`, the conda shards, `formatdata/deb/remote_parse.go`).
- The parse of an upstream apk index precedes its signature check by construction (the signature is inside the
  container). The same holds for an RPM remote's repomd.xml (`checkPair` reads, then verifies) and a Debian
  Release of an InRelease. The readers in front of a verification are therefore the exposed surface of a keyed
  remote.
- `internal/formats/rpm/upload.go:163`: a file name that is not of rpm's form is spooled and read without a
  check by package name. Traced: such an upload always ends in `rpm_file_name` or `rpm_name_invalid`, because
  the name the header yields always has rpm's form; nothing is stored. No finding.

**Round 2.**

- Round 1's row "RPM publish: deploy on the package of the file name before the body; a name of another form
  never commits" and its last note are wrong for an ARCH that ends in a dot; the first finding of this file
  replaces them. The same check for apk holds (`splitFile` is unique; row above).
- The three memory findings of this round and round 1's share one cause: the bound is on a value or on the
  file, and the cost is a multiple of it (node tree per byte, rows per file, window per stream). The readers
  not yet read for it: `internal/formatdata/deb/virtual_build.go`, `internal/formats/apk/virtual.go`,
  `internal/formats/conda/virtual.go` and `repodata/merge.go`, `internal/formats/ansible/docgen/scan.go`.
- `secretParams` (`internal/formats/terraform/module_sources.go:49`) is a list of known credential names: a
  credential an upstream passes under another query name (`key`, `jwt`, `apikey`) stays in the stored download
  answer and in the URL map. No client is handed the location, so this is Info; an allow-list of the
  parameters each getter reads (`ref`, `depth`, `archive`, `checksum`, `version`, `region`, `rev`) would
  close it.
- `pendingFetches.put` (`internal/formats/conda/remote.go:168`) drops an arbitrary entry when 10,000 are
  held. A fetch whose entry was dropped is stored as unverified and marked (H-4042's path), a shard is
  refused. Reaching 10,000 entries inside the time of one fetch needs a flood of distinct paths.
- `s3Source` reads `s3.<region>.amazonaws.com/<bucket>/<key>` as the bucket `s3` (three labels are taken as
  the virtual-host form). A functional difference to the client's reading only: the fetched host is built
  from validated parts and AWS's own suffix.
- TLS, egress and host allow-lists of upstream-named addresses (conda `base_url`, Terraform locations,
  Ansible `download_url`) are decided in `internal/proxy`; this module's files only build the request.

**Round 3.**

- Correction to round 1, [SR-017](#sr-017): the bound of an upstream apk index, `indexLimits`
  (`internal/formats/apk/remote.go:50`, 256 MiB
  uncompressed, the figure of R-APK-015), is never in force. Both readers start from the defaults and tighten
  (`internal/formats/apk/adb/read.go:83`, `internal/formats/apk/apkindex/apkindex.go:63`), and
  `Limits.Tighten` never raises a default (`internal/formats/untrusted/limits.go:69`), so the effective bound is
  the default 64 MiB. Round 1's figure of about 22 GiB reserved by the declared count becomes about a quarter of
  it; the flaw and its fix are unchanged. The other direction is a functional deviation, not a security one: an
  upstream index between 64 and 256 MiB uncompressed is refused although the requirement admits it. Either the
  readers take a format's higher bound on purpose (a separate, explicit field) or the constant and the
  requirement say 64 MiB.
- `adb.readFile` applies the compression ratio to the ADB block only. The DATA blocks of a compressed v3 package
  inflate up to the stream bound (2 GiB) with no ratio, held only by the 30 s deadline of the upload's read
  (`internal/formats/apk/upload.go:258`). A deployer can spend up to that deadline of CPU with a small upload.
  Not written as a finding: the deadline is a bound, and the caller needs the deploy right.
- `galaxydoc.ParseUpstreamList` does not hold the versions of an upstream's version list to the version grammar.
  They reach only addresses on Quader's own origin (`RenderVersionList`) and the listed set; the version route
  checks the grammar itself. No effect was traced.
- `rewriteRoleRoutes` (`internal/formats/ansible/virtual_roles.go:54`) rewrites every `v1/roles/<digits>/` of a
  member's document, text fields included, and the member tag is 32 bits of a hash, so two members can share a
  tag and the first in plan order answers. Neither decides access: the member's handler authorizes each request.
- The scope's question about the served type and disposition of generic files is answered outside this module:
  `internal/formats/serve.go` wraps every download, metadata and computed route (`content.Wrap`); the format's
  files set a media type only. `rpm` serves "any other file" of a remote with the upstream's media type through
  the same wrapper (`internal/formats/rpm/remote_handlers.go:86`).
- An RPM virtual repository without exposure rules serves its published metadata file by its hashed path to a
  caller who may not fill a remote member; nothing leaks, since the gate already demands an unrestricted read of
  every member. The rendition key of the exposure cut (`internal/formats/rpm/exposed.go:84`) leaves out the
  caller's cache state; the content is named by its own SHA-256 and every caller passed the member gate.
- This round found no High or Critical flaw. The handlers read decide access before a lookup throughout; the one
  finding is a missing character class on long text, the same class the short fields already refuse.

**Round 4.**

- Round 1's open question on its two RPM findings ([SR-015](#sr-015), [SR-016](#sr-016)) is answered half:
  `signatureAdapter.Detect` (`internal/formats/rpm/signatures.go:54`) names a
  candidate for every committed package whose signature header holds an OpenPGP packet, of a remote too
  (the path grammar is blind to the class, and the remote's fill parses no package,
  `internal/formats/rpm/remote_fill.go`). The candidate's signed content is the RPM header, which
  `rpmHeader` reads through `rpmfile.Read`. So an upstream's package can reach the reader of both findings
  without a credential on Quader, if the worker reads the content before a key decides; that order is in
  `internal/signatures` and was not read.
- The four cost findings of this module's rounds that are not memory share one shape with this round's
  two: a bound on bytes or nodes, and work that is a product (names times notes, characters times
  characters, versions times versions). The readers still unread for it are listed above;
  `internal/formats/conda/version/spec.go`, `internal/formats/apk/version/version.go` and
  `internal/formats/rpm/rpmver/` compare strings an upstream or an upload supplies and are the first to
  look at.
- A conda record's `version` and `build` are never compared with the file name's (the first finding's
  fix names it). Without any trick of member names an upstream can list a file under one version and
  state another in the record; the delivery rules decide on the file name's.
- `renderRoleSearch` (`internal/formats/ansible/role_search.go:167`) passes every member of a hit that it
  does not rewrite as the upstream's bytes, and `cleanPrefix`
  (`internal/formats/ansible/remote_discovery.go:65`) admits a percent-encoded dot segment in an announced
  prefix. Both stay on the upstream's own host and reach one answer that is not stored; no effect traced.
- `memberEntries` (`internal/formats/ansible/virtual_remote.go:143`) follows the count an upstream
  announces for up to 512 pages per merge. An upstream that announces a large count makes one list request
  of a virtual repository cost 512 metadata fetches; the engine stores each page, so the cost is paid once
  per freshness period.
- The dedupe key of the conda merge is the first 128 bits of the SHA-256 of a file name
  (`internal/formats/conda/repodata/merge.go:146`). A collision drops one record as a duplicate; finding
  one is not practical and the effect would be a missing record.
- The Debian upload reads the body before it asks for the deploy right, as round 1 found for Terraform,
  but here the package is named by the control file alone, so the order cannot be turned around; only the
  dispatcher's coarse check stands before the spool.
- This round found no High or Critical flaw. The access decisions read (Debian upload and routes, the
  Ansible documentation and search routes, the Terraform module routes of a remote) are made before a
  lookup throughout.
