# Security fixes · Decoded size and memory of foreign documents: RPM, Debian, apk, CRAN and the shared decompressors

One group of [the plan of the security review's fixes](../security-fixes-plan.md): its planner's reading of each finding in the
code and its packages. The order across groups, what two groups share and what the orchestrator settled stand in the plan;
where this page and the plan differ, the plan holds.


Read on main `5b419c7bc1` (the commits since are documentation only). Everything below is read, not run: no test, build or measurement.
Sizes are computed from the code's bounds unless a source is named.

## Verdicts

| Finding | Verdict | Read at | Note |
|---|---|---|---|
| SR-015 | holds | `internal/formats/rpm/rpmfile/rpmfile.go:482-487` (`readFiles`), bounds `:19-32` | `dirs[idx[i]] + base[i]` per file, no bound on the sum: up to 1,000,000 files times a 64 KiB directory name out of a 32 MiB header. Three callers: `upload.go:95` (`Inspect`), `upload.go:238` (`read`, without a context), `internal/signatures/scheme/openpgp/rpm.go:43` (the signature check's job). Nothing under `internal/formats/rpm` charges the memory guard. |
| SR-016 | holds | `internal/formats/rpm/rpmfile/header.go:69-85`, `:132-156` (`checkStrings`), `:159` (`checkOverlap`) | Wider than reported: the overlap is refused only after the loop, and many entries of count 1 that each name the same long string walk it once each. The report's bound on the sum of the counts does not catch that shape; a bound on the sum of the bytes walked does. |
| SR-017 | holds | `internal/formats/apk/adb/decode.go:120`, `:174`, `:180`; `adb.go:108-115` (`newDoc`, `spend`) | Three corrections. (1) The block is at most 64 MiB, not 256: `untrusted.DefaultLimits().Tighten(indexLimits)` never loosens (`limits.go:69-83`, `adb/read.go:83`, `:200`), so the declared-count allocation is some 5 GiB instead of 22. (2) Line 174 has the same flaw as line 180: the hash blob is copied per entry and `apkfile.Info.Check` never asks its length. (3) The budget counts slots, so an `Info` of some 350 bytes costs a handful of units: growing by `append` alone does not bound the decode. |
| SR-054 | holds differently | `internal/formats/apk/apkindex/apkindex.go:63`, `:181`, `:199`, `:269`; order at `:104-113` | Same correction: the text is at most 64 MiB, so the split takes some 770 MiB, not 3 GiB. Still enough to end a small replica. The same factor stands in `entry` (`strings.Split` by line) and `deps` (`strings.Fields`). R-APK-015 and the comment of `indexLimits` (`remote.go:49`) say 256 MiB, which the code does not do. |
| SR-018 | holds | `internal/formats/untrusted/xz.go:22-28`; callers `deb/debfile/debfile.go:173`, `rpm/repodata/stream.go:63`, `internal/formatdata/deb/remote_parse.go:534`, `cran/rds/read.go:117`; and `terraform/module_transcode.go:83` directly on the module | The suspicion is confirmed by reading `ulikunitz/xz` v0.5.17: the block header's dictionary (up to 4 GiB) is allocated in `lzma/buffer.go` before a byte is decoded, and `ReaderConfig.DictCap` is only a minimum. How much of it becomes resident is not measured; it fills as output fills the ring (up to 4 GiB of output on the RPM path). |
| SR-020 | holds | `internal/formats/rpm/repodata/attached.go:69-86`, `merge.go:177-238`, `:279-287` | Wider: `stripComments` splits every document by line (24 bytes per line) before the parse; the identity is `fmt.Sprint` of any YAML value; a document of an unknown kind is its own key and stands in memory twice; the virtual build reads each member's file whole (`virtual_build.go:551`) and `MergeModules` reads it again. |
| SR-021 | holds | `internal/formatdata/rpm/remote_parse.go:210-221`, `:265`, `:287`; `repodata/upstream.go:247-269`, `stream.go:52` | Wider: the virtual build keeps the same values of the same file in the merge's maps (`repodata/merge.go:31-60`) and in `vb.allowed` (`virtual_build.go:427-433`). A bound in `remoteRow` alone, as reported, leaves those open. |
| SR-041 | holds differently | `internal/formats/cran/upstream.go:132`, `:326`, `:493`; `remote.go:191-203`; `catalogue.go:149-171`; `rds/read.go:33`, `:614` | The under-charge, the missing charge in the catalogue and the parallel parses hold as written. The part on `PrepareFill` is different: a charge there would count nothing. A client's fill runs in a flight without the request's ticket (`internal/app/wire_proxy_engine.go:61`, `internal/proxy/flight.go:353`), and a nil ticket charges nothing (`internal/httpserver/memory.go:395`; Q-ARCH-1080 says so). The charges that apk, Helm, Hex, Composer, RubyGems, pub, Conan and VS Code already make in `PrepareFill` are dead in a client's fill for the same reason. |
| SR-122 (rider) | holds | `internal/formats/untrusted/zstd.go:22-28` | No window bound; klauspost v1.20.2 admits 512 MiB by default. Its windowed sibling `NewZstdReaderWindow` stands beside it. |
| SR-203 (rider) | holds | `internal/formats/cran/virtual.go:122`, `served.go:226-249`, `virtual_serve.go:318-358` | The cells are built for all three forms, although `plain()` writes from the records (`render.go:105`) and only `rds()` reads the cells (`render.go:117`). |
| SR-119 (rider) | holds | `internal/formats/rpm/repodata/upstream.go:192-245` | The last `location` wins and `Relocate` rewrites that one alone. What a client makes of two is still not verified. |

## Packages

The mechanism both memory groups build on, named once here and built by **SRF-MEM-1**:

1. **The reader charges what it builds, while it builds it.** A `workmem` meter replaces every charge computed from the compressed size.
2. **A fill's flight has a ticket of the memory guard**, so that a charge in `PrepareFill` counts.
3. **A foreign text is walked line by line or paragraph by paragraph with a count bound**, never split into a slice first: one helper in
   `internal/formats/untrusted`.

A bound on what a reader may build is the first control everywhere; the charge is the second. For YAML the correct sibling exists
(`internal/formats/yamlscan`, used by pub and RubyGems). A decoder that counts the elements of a JSON array is the other group's to add.

### SRF-STREAM-1: A small compressed file can no longer make Quader reserve gigabytes to unpack it

- **Findings:** SR-018 (riders: SR-122)
- **Size:** M (up to a day): the change is small, the check that keeps it so and the xz dictionary budget take the rest
- **What is built:** the rule: a stream of someone else's decodes with a dictionary or window of at most 64 MiB, whatever its header
  declares, and no code outside `internal/formats/untrusted` opens an xz or Zstandard decoder on foreign bytes.
  1. `untrusted.MaxWindow = 64 << 20` (what `xz -9` writes; the value of the data archive's walk, R-DEB-039, and of the malware walk).
  2. `NewXZReader` and `NewXZReaderMax` read through `newXZVerified` (`xzblocks.go:41`) with that dictionary. Not through
     `newXZBlocks(…, true)` as the report proposes: that reader verifies no check, and the module's reader used today does.
  3. `NewZstdReader` and `NewZstdReaderMax` become `NewZstdReaderWindow` with that window, in its low-memory mode.
  4. A dictionary budget over the blocks of one xz stream. Every block allocates its dictionary anew (`xzblocks.go:194`), so many tiny blocks
     cost 64 MiB each of allocation and clearing. The dictionary of a block is cut to the uncompressed size its header states, where it states
     one, and the sum of the dictionaries allocated stays within `MaxWindow` + 64 times the bytes decoded so far; past it `TooLarge`.
  5. `terraform/module_transcode.go` opens xz through `untrusted`. The scanner's layer reader (SR-216) is changed by SRF-IMG-1 of the scanner group,
     through the same `NewZstdReaderWindow` with a bound of its own.
- **Decisions:** the window of the metadata readers

  | Option | For | Against |
  |---|---|---|
  | (a) 64 MiB for both formats (**recommended**) | The number of the data archive's walk, of conda's classic index and of the malware walk; every xz preset and `zstd` up to level 21 | A file above 64 MiB written with `zstd --ultra -22` (128 MiB of window) is refused |
  | (b) 128 MiB | What the `zstd` tool reads without a flag | Twice the memory per open reader, on paths where many run at once |
  | (c) The caller's cap on the output, as today | Nothing refused | The finding stays |

  The builder reads the frame headers of live files once (Fedora's `primary.xml.zst`, the shards of a conda channel), since a writer that does
  not know the size declares its level's whole window.
- **Where:** `internal/formats/untrusted/{xz,zstd,xzblocks}.go`, `internal/formats/terraform/module_transcode.go`; new `internal/archtest/decoders.go` beside `processes.go`; `debfile.MaxDictionary` becomes the shared
  constant. The callers in deb, rpm, conda and cran keep their calls.
- **Tests:** all unit, bytes, together under half a second.
  - `untrusted`: a block header that declares 4 GiB (the fixture of `xzblocks_test.go`) through `NewXZReader` and `NewXZReaderMax` is `ErrWindow`;
    a Zstandard frame header with a 512 MiB window the same; a real `xz -9` and `zstd -19` stream of 1 KiB still reads; a stream with a wrong
    block check is still refused; 200 empty-ish blocks that declare 64 MiB are refused by the dictionary budget.
  - `terraform`: a `.tar.xz` source with such a header answers the archive's refusal.
  - `archtest`: a fixture that opens a decoder outside `untrusted` is named; the current tree is clean but for the written list
    (`internal/backup/format/bloblist.go`, bounded; `internal/malware/modelcheck/compressed.go`, bounded LZMA; the two backup readers of SR-159
    and, until SRF-IMG-1 lands, `internal/vuln/imagescan/layout.go`, each with its finding's id). It uses the typed tree the package already loads, so no new load.
- **Gate:** `conventions`, `deblocal`, `debremote`, `rpmremote`, `condalocal`, `condaremote`, `cranlocal`, `cranremote`, `conanlocal`, `terraformremote`.
  No chart, web or image gate.
- **Docs:** `R-ARCH-028` (the window and the dictionary among the shared bounds) with a decision block in `docs/spec/architecture.md`; `R-DEB-034`,
  `Q-DEB-24` and the bounds table of `debian.md` (`:1980`, control archive), `R-RPM-016`, `Q-CRAN-42`, `Q-TF-110`; `docs/developer/deb.md` (the row of `untrusted/{ar,xz,zstd}.go`), `docs/developer/terraform.md`. No `H-` names this gap.
- **Depends on / collides with:** no shared file with another package; SRF-IMG-1 takes its entry off the check's list. SR-003-004 works in `internal/malware/modelcheck`, which already passes its own 64 MiB: do not touch
  that package here. SR-002 holds `internal/backup`: its two unbounded readers (SR-159) stay on the check's list until it has landed.
- **For the owner:** none

### SRF-RPMHDR-1: Reading an RPM package's header takes no more memory and time than the header's own size allows

- **Findings:** SR-015, SR-016 (riders: none)
- **Size:** S (up to half a day): two bounds in one leaf package and one changed signature with three callers
- **What is built:**
  1. *The bytes walked are bounded by the store* (`readHeader`): the loop adds each entry's span (`end - offset`) to a sum, and a sum past the length
     of the data store is refused there as the overlap it is. Spans that do not overlap can never sum to more, so no valid package is
     refused, and the walk ends within twice the store. `checkOverlap` stays for overlaps that fit.
  2. *The file list has a bound of its own* (`readFiles`): a first pass over `idx` and `base` sums the lengths of the joined paths, before the
     slice and the first string are made; past `MaxFileListBytes` the package is malformed.
  3. *The reader takes a context and charges itself*: `rpmfile.Read(ctx, r)` charges the declared header and the joined paths to `workmem`
     before it allocates them, so the uploads of many large packages wait at the guard instead of adding up. The context readers that
     `Inspect` and the signature check wrap around it today go away, and `upload.go`'s `read` gets the deadline it lacks. In the signature
     check's job there is no ticket and only the bounds act.
- **Decisions:** the size of `MaxFileListBytes`

  | Option | For | Against |
  |---|---|---|
  | (a) 32 MiB, the header's own bound, as the report says | No new number | A header at its bound holds some 290,000 files (about 110 bytes each of names, digests, modes and times); at 110 bytes a path that is 32 MiB: too close for a debug-information package |
  | (b) 64 MiB (**recommended**) | Twice the largest package the header bound lets in at usual path lengths | One constant more |
  | (c) No bound, the charge alone | No number | A job without a ticket is not bounded at all |
- **Where:** `internal/formats/rpm/rpmfile/{rpmfile,header}.go`, `internal/formats/rpm/upload.go` (`Inspect`, `read`), `internal/signatures/scheme/openpgp/rpm.go`
- **Tests:** unit in `rpmfile`, milliseconds, with a built header: 1,000 entries of one tag each naming the same 1 KiB string are refused, and
  the bytes walked stay under twice the store (counted, not timed); 1,000 files over one 64 KiB directory name (a header of some 80 KiB)
  are refused before a path is joined; a header at both bounds reads; a recording charger sees the declared size before the read. One
  existing fuzz seed list gets both shapes. The kit's upload test already covers the answer 422.
- **Gate:** `conventions`, `rpmlocal`, `rpmremote`, `signatures`
- **Docs:** `R-RPM-003` (both bounds, and that the reader charges) with a decision block; the bounds table of `docs/developer/rpm.md`;
  `docs/manual/formats/rpm.md` only if its limits section lists header bounds.
- **Depends on / collides with:** `upload.go` with SRF-HOST-1 of the ownership group (SR-019: `publish` and `checkVersion`; here `Inspect` and `read`): either order.
- **For the owner:** none

### SRF-RPMMETA-1: One upstream's or one uploaded RPM metadata file can no longer fill a replica's memory

- **Findings:** SR-020, SR-021 (riders: SR-119)
- **Size:** M (up to a day): one reader rewritten, one bound added, both used by two callers
- **What is built:**
  1. *One reader of module documents* for the upload (`CheckAttached`) and the merge (`MergeModules`): it walks the file line by line, keeps one document
     at a time, refuses one above 4 MiB, counts its indicators with `yamlscan` and refuses more than 100,000 (the bound pub and RubyGems use)
     before the YAML module sees it, charges `yamlscan.TreeCost`, reads `document` and the identity as scalars (`yaml.Node` of the scalar kind; a
     mapping or list there is refused), and drops the tree before the next document. An unknown kind is keyed by its SHA-256 instead of
     its bytes. `stripComments` becomes a walk that stops at the first line with content. `checkDocument` gets the request's context.
  2. *`ReadPrimary` holds a package to bounds a package has*: a location of 1,024 bytes (Debian's `cleanFilename`), an architecture of 64, each part of
     the version of 256; and holds the *sum* of what it hands over (the texts and 256 bytes per package) to 256 MiB per read. The bound stands in
     `primaryRow.done`, so the remote's rows, the virtual's merge maps and the names asked of the rules are bounded by one rule. In a virtual
     build the members of one root share the sum.
  3. *A package names each of its elements once* (SR-119): a second `name`, `arch`, `version`, `checksum`, `size` or `location` refuses the file.
  4. The virtual build hands `MergeModules` the member's stream instead of reading the file whole first.
- **Decisions:** how the rows of a primary stay bounded (SR-021)

  | Option | For | Against |
  |---|---|---|
  | (a) A bound on the sum in `ReadPrimary`, the rows written after the read as today (**recommended**) | One rule for all three places that keep the values; the parse stays outside the transaction; Fedora's `Everything` (77,664 packages, rows of some 150 bytes) uses about 30 MB of the 256 MiB | Up to 256 MiB per parse at the bound |
  | (b) The report's: the rows of every batch written inside the one replacing transaction | Constant memory in the parse | The transaction stays open while up to 4 GiB decompress and parse, up to the job's ten minutes; the virtual's maps stay unbounded |
  | (c) Generations of rows, as Debian's remote keeps | Constant memory, short transactions | A migration and another reader for a size no real repository has |
- **Where:** `internal/formats/rpm/repodata/{attached,merge,upstream,stream}.go`, `internal/formats/rpm/documents.go`,
  `internal/formatdata/rpm/{remote_parse,virtual_build}.go`
- **Tests:** unit in `repodata`, bytes to kilobytes, under 0.2 s: a flow sequence of 200,000 entries (400 KB) is refused before the tree is built (a
  recording charger sees no `TreeCost`); a document of 5,000 artifacts passes; two documents of one identity merge to one; an identity that is
  a mapping is refused; an unknown kind twice is kept once; a location of 1,025 bytes, a sum past a lowered bound and a second `location`
  are refused. `formatdata/rpm`: a virtual of two tiny members past the lowered shared sum names the member.
- **Gate:** `conventions`, `rpmlocal`, `rpmremote`, `rpmvirtual`
- **Docs:** `R-RPM-011`, `R-RPM-016`, `R-RPM-019`, `R-RPM-020`, `Q-RPM-39`, a decision block for (a); `docs/developer/rpm.md`. **`H-4137`** (`rpm.md:3207`) is
  narrowed: the modules file of a member is no longer held whole; the compressed files of the members and the merged files still are.
- **Depends on / collides with:** `repodata/upstream.go` with whoever takes SR-059 (a remote's own reading of `xml:base`): the package that lands
  first carries SR-119. It uses `workmem.Charge` as it stands and waits for nothing.
- **For the owner:** none

### SRF-MEM-1: What Quader reads from an upstream while it fills a repository counts against the replica's memory

- **Findings:** the `PrepareFill` part of SR-041 (riders: none; it is what makes the fix of SR-200 and of the other group's charges count)
- **Size:** M (up to a day): three small pieces in shared code, each with its own tests, and one decision revised
- **What is built:**
  1. *A meter* in `internal/workmem`: `NewMeter(ctx, step)`, `Add(n) error`, `Release()`. A reader adds what it is about to build; the meter charges the guard
     in steps and returns the guard's refusal or the context's end, so a long read also ends with its request. Standard library only, as the leaf is.
  2. *A ticket for the flight*: the proxy's `Detach` gives the flight's context a work ticket of the same guard instead of none. It holds no
     admission slot, ends with the flight (which gives back what a reader forgot), and is nil where the process has no guard.
  3. *The refusal is Quader's own*: a `server_busy` out of `PrepareFill` reaches the waiting clients as `503` with `Retry-After`, a stale copy is served where the
     engine serves one after a failed refresh, and it is not recorded as the upstream's failure (`clientFailure`, `internal/proxy/failure.go:551`,
     skips it as it skips the shutdown) nor counted by the upstream's circuit.
  4. *A bounded walk* in `internal/formats/untrusted`: the lines, or the paragraphs, of a text as an iterator with a bound on their number and their
     length, on `strings.SplitSeq`. First users here: apk and the RPM modules; in the other group SR-050, SR-052 and SR-053.
- **Decisions:** what a fill does when the memory is taken; this revises the sentence of `Q-ARCH-1080` that a flight charges nothing

  | Option | For | Against |
  |---|---|---|
  | (a) As today: a flight charges nothing, the readers' bounds alone act | Nothing to build | Ten fills of ten paths add up unseen; the eight formats that charge in `PrepareFill` do so for nothing |
  | (b) The request's rule: wait 2 s, then `503` | One rule | A flight is never alone (the request that waits for it holds its own charge), so an index whose charge is larger than the free share is never filled on a small replica |
  | (c) A flight waits up to 30 s, and one flight at a time may pass the free share (**recommended**) | One large index always gets through, two do not run beside each other; many small ones run as today | While the one large read runs, the door refuses new large downloads with `503`: true, since the memory is in use |

  The wait is a constant, no setting. The builder checks once, by hand, that Helm's and Fedora's largest index still fills with a limit of 1 GiB
  and writes the figures into the decision block.
- **Where:** `internal/workmem`, `internal/httpserver/memory.go`, `internal/proxy/{flight,failure,types}.go` (`metadata.go` only if the stale copy needs it), `internal/app/wire_proxy_engine.go`,
  `internal/formats/untrusted` (new file)
- **Tests:** unit, bytes, under 0.5 s with a shortened wait: the meter charges in steps, gives all back once and returns the refusal; a flight's
  charge is seen by the guard and gone after the flight, also after a panic; a charge past the free share passes for one flight and makes the
  second wait; `workmem` without a guard charges nothing. `internal/proxy` with the kit's adapter: a `PrepareFill` that ends in `server_busy` answers `503`, records no
  client failure and leaves the circuit closed. The walk: one line more than the bound is refused, and its allocations do not grow with the lines.
- **Gate:** `conventions`, `proxy`, `overload`, `helmremote`, `hexremote`, `apkremote`
- **Docs:** `Q-ARCH-1080` (its last sentence points to the new decision), a new decision block, `R-ARCH-005` step 4, `R-ARCH-028` (the walk);
  `docs/developer/architecture.md`, `docs/developer/proxy.md`, `docs/developer/formats.md` (how a format's reader charges). One new gap on the page of the guard: a
  worker process without a client endpoint has no guard (`internal/app/memory.go`), so in its jobs only the readers' bounds act.
- **Depends on / collides with:** SRF-PROXY-1 of the bounds group changes `fillDocument` in `internal/proxy/metadata.go`; where this package needs that
  file, it lands after. It blocks SRF-APKIDX-1, SRF-CRAN-1 and the other memory group's packages that charge.
- **For the owner:** none

### SRF-APKIDX-1: An Alpine or OpenWrt package index is checked against its signature before Quader reads a single entry of it

- **Findings:** SR-017, SR-054 (riders: none)
- **Size:** L (up to two days): both readers are cut in two and five callers follow
- **What is built:**
  1. *Open, verify, decode* for both generations. `apkindex.Open` and `adb.Open` read the frame alone: the members or blocks, the signatures, the
     digests; `Verify(keys)` needs nothing more; `Packages(ctx)` decodes. An upstream's index is decoded only after a key of `apk.upstreamKeys` verified it, at the
     fill, in the connection test and before a virtual's merge. After a change of the keys `currentKeys` verifies without decoding at all.
  2. *v2 without the text in memory*: the first pass inflates to nothing to find the members and their digests; the decode inflates again and walks the
     lines (SRF-MEM-1's walk). An `APKINDEX` of some 12 MB is inflated twice, tens of milliseconds.
  3. *v3 with a budget in bytes*: what the decode builds (an `Info`, a dependency, a tag, a copied blob) is spent from a budget of 256 MiB, never a slice with the
     declared count as its capacity; `commit` and `hash` at most 64 bytes each, refused before the copy. The same budget holds for v2.
  4. The decode charges through the meter; `indexReadCost` goes away. A decode's charge is held as long as its entries are used: today
     `virtual.go:605` and `exposed.go:143` give it back before the merge starts.
  5. `indexLimits` says the 64 MiB it has always meant, and `R-APK-015` with it.
- **Decisions:** the order of parse and signature

  | Option | For | Against |
  |---|---|---|
  | (a) Verify first, bounds on the decode as well (**recommended**) | A file nobody signed costs an inflate and a hash; what the keys' holder signs is still bounded | Two passes over a v2 index |
  | (b) Bounds alone, the order as it is | The smaller change | Every bound is reachable without a key, and a change of the keys decodes every index again for nothing |

  One thing changes for a person: an index whose entries do not parse and that no key signs is reported as `apk_upstream_signature_invalid`
  where it was `upstream_error` before. The connection test must keep saying "answered no index apk reads" for an HTML page (its frame does not read).
- **Where:** `internal/formats/apk/apkindex/apkindex.go`, `adb/{read,adb,decode}.go`, `internal/formats/apk/{remote,merge,handlers_remote,virtual,exposed,remote_probe}.go`
- **Tests:** unit, kilobytes, under 0.3 s. `adb`: a block of a few kilobytes with 500 references to one `Info` whose commit is 1 KiB is refused; an array of 10,000
  null elements allocates no 10,000 `Info`; a hash of 65 bytes is refused; a budget lowered to 64 KiB ends the decode. `apkindex`: a member of 200,000
  line feeds allocates less than its own size. `apk`: an index without a valid signature never reaches the decode (a counting hook), for the
  fill, the test and a virtual's member; a key change verifies without a decode. The fuzz targets take `Open` and `Packages`.
- **Gate:** `conventions`, `apklocal`, `apkremote`, `apkvirtual`, `upstream`
- **Docs:** `R-APK-007`, `R-APK-008`, `R-APK-015`, `R-APK-016`, `R-APK-018`, `Q-APK-42`, `Q-APK-44`, a decision block for (a); `docs/developer/apk.md`. **`H-4035`** (`alpine.md:2281`) is
  narrowed: the test decodes a signed index only and keeps no text. It stays open for the charge, since `ProbeVerify` has no context
  (`internal/formats/remote.go:650`, the frozen contract). `H-4154` stays.
- **Depends on / collides with:** SRF-MEM-1 (the meter, the walk). SR-060 (`pkgname-spec`) changes `verifyIndex` and the same decode: it is one check in
  the function this package writes anew, so it comes after, or into it if one builder takes both.
- **For the owner:** none

### SRF-CRAN-1: A CRAN repository reads its upstream's archive list piece by piece, and what it reads counts against the memory

- **Findings:** SR-041 (riders: SR-203)
- **Size:** L (up to two days): a streaming reader, its six callers and the merged index
- **What is built:**
  1. *`rds.ReadArchive` streams*: it reads the top list element by element, turns each data frame into its files at once (`decodeFrame`), drops the frame, and
     matches the names when they come at the end. The rules of the strict reader stay (versions, types, depth, 3,000,000 nodes, 256 MiB inflated). What is
     kept is bounded on its own: 1,000,000 files and 64 MiB of paths. CRAN has 185,580 files of 28,861 names (`cran.md`, the measurement above `H-4500`).
  2. *The readers charge themselves* through the meter, the index reader too; `readArchiveCost` and `readIndexCost` go away, and with them the difference
     between the fill, the catalogue, the served list, the mirror, the names and the connection test's hint. `compact` is charged before it expands.
  3. *One parse per document and replica*: `parsedCache` gets `load(ctx, key, parse)`; who asks for a document that is being parsed waits for that parse, and
     takes over if the first one's request ends. Twenty lines in the cache; no new dependency.
  4. *The merged index of a virtual* (SR-203): `recordsIndex` builds no cells; `rds()` builds them, after it has held rows times columns to the 256
     field names and 8,000,000 cells of `Q-CRAN-68` and charged them. The two text forms never need them.
- **Decisions:** what a virtual answers when its members' union passes the bound of the matrix (SR-203)

  | Option | For | Against |
  |---|---|---|
  | (a) `PACKAGES.rds` answers `502 upstream_item_too_large` with the bound; `PACKAGES` and `PACKAGES.gz` are served (**recommended**) | Nothing is left out; R asks for the next form when the first fails, and the text forms carry every field | A repository in that state is slower to read |
  | (b) Fields beyond the bound are left out of the matrix | Every form answers | Two forms of one index differ, and nobody sees why |
  | (c) The whole index is refused | One rule | One hostile member ends the repository for every client |

  Not verified in this repository: that every supported R falls back after a `502` as it does after a `404`; the builder reads
  `available.packages` for it, and takes `404` if it does not.
- **Where:** `internal/formats/cran/rds/read.go`, `internal/formats/cran/{upstream,remote,catalogue,served,virtual,virtual_serve,render,mirror,names,probe_hint}.go`
- **Tests:** unit, bytes to kilobytes, under 0.5 s. `rds`: the archive of the existing fixtures reads to the same result as the whole-value reader; a list whose
  frames are 1,000 times the kept part is charged for the kept part; one file and one path byte past lowered bounds are refused; a compact
  sequence is charged before it is built. `cran`: `PrepareFill`, the catalogue and the served list each charge under a recording charger; ten parallel
  readers of one document parse once, and the second takes over when the first's context ends; two parts whose union passes a lowered bound
  answer `502` for the `.rds` and both text forms in full.
- **Gate:** `conventions`, `cranlocal`, `cranremote`, `cranvirtual`, `mirror`
- **Docs:** `R-CRAN-015`, `R-CRAN-018`, `R-CRAN-020`, `Q-CRAN-42`, `Q-CRAN-68`, a decision block for (a); `docs/developer/cran.md`; the measurement above `H-4500` (166 MB
  allocated) taken once again with the new reader. **`H-4500`** (`cran.md:2609`) is closed and its heading deleted.
- **Depends on / collides with:** SRF-MEM-1 (the meter, the flight's ticket). SRF-LISTS-1 of the superlinear group (SR-220) changes one loop of `cran/mirror.go` (`MirrorPlan`; here `mirrorIndex`): either order; SR-053 changes
  `cran/pkgfile/sha256.go`, which this package does not touch.
- **For the owner:** none

## Order

1. **SRF-STREAM-1** and **SRF-RPMHDR-1** first, at the same time: no dependency, no shared file, and each ends a case where one small file or one upload takes a replica
   down.
2. **SRF-MEM-1** beside or right after them: it blocks SRF-APKIDX-1, SRF-CRAN-1 and the charging packages of the other memory group.
3. **SRF-RPMMETA-1** at any time; after SRF-RPMHDR-1 if one builder takes both.
4. **SRF-APKIDX-1**, then **SRF-CRAN-1**; they share no file and can run at the same time once SRF-MEM-1 has landed. If SRF-MEM-1 is delayed, the bounds of
   both (points 1 to 3 of apk, point 1 of CRAN) close the single-request case without it.

About seven to eight builder days in all.

## Not planned

No finding of the group is without a package. Riders looked at and left:

- **SR-115** (a v3 dependency name with an operator): the fix is in `apk/version/dependency.go` and `dirindex`, a rule of the grammar and not of the size. It fits SR-060's package.
- **SR-216** (the window of an image layer): taken by SRF-IMG-1 of the scanner group, which rewrites that walk. Confirmed here too (`layout.go:356`).
- **SR-125** (text into PostgreSQL unchecked): one helper for apk, conda and RPM; belongs with SR-124 and the helper of SRF-TEXT-2.
- **SR-200** (Hex's charge): the other memory group's format. The meter and the flight's ticket of SRF-MEM-1 are its fix.
- **SR-159** (a restore's Zstandard readers): in `internal/backup`, where SR-002 is at work. After it has landed, `NewZstdReaderWindow` is the reader, and the entry leaves the
  list of SRF-STREAM-1's check.
- **SR-116**, **SR-123**, **SR-220**, **SR-221**, **SR-235**: other mechanisms (a tree's archive, a scan per request, square loops, a copy hook).

## Notes

- **The gap plan overlaps.** `docs/projektplan/plans/gaps-plan.md` GAP-55 (MEMORY-GUARD-READS) plans H-4035, H-4017, H-4137 and H-4500. After these packages it keeps H-4017, the rest
  of H-4137 and H-4035's charge; its row has to be cut in the same change that closes H-4500. GAP-56 names GAP-55 as not at once: the same holds for SRF-RPMMETA-1.
- **Two places say 256 MiB and mean 64**: `R-APK-015` and the comment of `indexLimits`. A format's limits only tighten the shared defaults
  (`limits.go:69`), so a format that writes a larger number gets the smaller one without a word. Worth a check in the format contract: a limit above the default fails.
- **The connection test's contract** (`ProbeVerifier.ProbeVerify`) has no context, so no format can charge there. A context in it is a change of the frozen surface; if another
  package opens the contract anyway, take it along and close H-4035.
- **Not verified:** the resident memory of an allocated xz dictionary; the memory of any read at its bound (computed from the types' sizes); the largest module document of
  a real distribution against 4 MiB and 100,000 indicators (read Fedora's and CentOS Stream's `modules.yaml` once); R's fallback after a `502`; what a DNF or zypper client makes of two `location` elements (SR-119).
- **Reports to mark at landing:** the findings and riders above in `docs/projektplan/security-review/`, as the lander does for SR-001 to SR-004.
