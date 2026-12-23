# Security fixes · The malware and image scanners: the zip walk and the image layout

One group of [the plan of the security review's fixes](../security-fixes-plan.md): its planner's reading of each finding in the
code and its packages. The order across groups, what two groups share and what the orchestrator settled stand in the plan;
where this page and the plan differ, the plan holds.


Read at main `089f8c4ae3`; its code is that of `5b419c7bc1`. Read only: nothing was built, run or measured.

## Verdicts

| Finding | Verdict | Read at | Note |
|---|---|---|---|
| SR-034 | holds, and is wider | `internal/malware/unpack/zip.go:413-415`; `zip.go:108-113`, `164-210`, `214-252` | A name of up to 65,535 bytes is kept for every noted header that shows a zstd stream, and headers may overlap: about 65,536 × 64 KiB from a blob of a few MiB, against a container of 512 MiB. The report misses a neighbour: `members()` holds up to 4,096 directory members, each with its whole name, up to 256 MiB per slot (that one needs a blob with that much directory). `sum(string(...))` also copies and hashes the name of every noted header, although the sum matters for a zstd member only. |
| SR-062 | holds | `internal/malware/unpack/zip.go:128`; `internal/malware/scanner/service.go:605`, `:631`; `internal/malware/scanner/call.go:129-145`; `internal/malware/job/job.go:770-800` | `m.data+m.size > blob` wraps for a zip64 size near 2^63. The range that leaves the scanner is one the listener refuses with 416, the scanner calls that `registry_unavailable`, and the job is due again every minute without spending an attempt: no verdict and no end. |
| SR-035 | holds differently | `internal/vuln/imagescan/layout.go:196-206`; `internal/formats/oci/manifest/manifest.go:204-235`; `internal/formats/oci/handlers_manifest.go:511-547`; `internal/formats/oci/remote.go:534`, `:621` | The arithmetic is as described. The trigger is confirmed, not a suspicion. A remote's fill compares no declared size with the stored blob. A local push reaches it too: `References()` keeps each digest once with the size of its first descriptor, and `checkReferences` compares only that one, so a digest named again with another size is stored unchecked. The report's "a local push cannot store one" is wrong. Two more cases: a negative config size passes, and a total that wraps below zero ends as `analyser_failed` and is tried again up to five times. |
| SR-167 (rider) | holds | `internal/malware/unpack/unpack.go:423` | `tarEntries` walks a nested tar at the same depth, so tar in tar counts no level and has no bound. |
| SR-168 (rider) | holds | `internal/vuln/imagescan/layout.go:285-286`, `:311` | The counter sits below `tar.NewReader`; the holes of a sparse entry are produced above it and are not counted. |
| SR-216 (rider) | holds | `internal/vuln/imagescan/layout.go:356` | No window bound is given. klauspost/compress v1.20.2 then accepts a window of up to 512 MiB (read in its source). The analyser reads the same layer with the library's default afterwards. |
| SR-170 (conditional rider) | holds at today's code | `internal/malware/modelcheck/tar.go`, `walkTar`, `roundBlock`, `Tar.Split` | The builder of SR-003 and SR-004 was told to check every number of that package before arithmetic, and its uncommitted work already bounds the entry's end by the blob's size (seen in its worktree, not finished). Probably closed when that change lands; taken only if it is not. |

## Packages

### SRF-SCAN-1: The malware scanner's second read of a zip stays within its memory and within the blob, and a crafted zip always ends with a verdict

- **Findings:** SR-034, SR-062 (riders: SR-167; SR-170 only if the SR-003-004 change left it open)
- **Size:** M (up to a day): two files of the walk and two of the service, small changes each, but six edge cases with a test each and three spec requirements to amend.
- **What is built:** The rule afterwards: the walk keeps numbers, not names, for what it noted; every range it asks for lies within the blob; a member is passed over only when no zip reader could read it; every zip ends with a verdict or spends an attempt.
  1. **No name in the noted headers.** `seenMember` loses `name`. `nameSum` is taken only when the member is a zstd stream, over the bytes without a string copy, with a seeded `hash/maphash` in place of FNV-64a, so a name with the same sum cannot be prepared offline. Nothing else reads the sum: for a member that is no zstd stream both branches of the comparison return without adding.
  2. **A name comes from the blob when it is needed.** A member that only a local header names is added with `needsHeader`; its header is read again and gives the name for the part. That is one more small range per such member, at most 4,096, and none for a normal `.conda`. A directory member keeps the name's length, its sum and the name cut to `MaxPartName` (1,024 bytes); `localData` compares length and sum. `join` (`unpack.go:571-589`) clones the cut string (`strings.Clone`), since a substring keeps the whole name alive.
  3. **One check for every range.** `within(off, n, size)`: `off >= 0 && n >= 0 && off <= size && n <= size-off`, used for the header, the member and the directory. The correct sibling is `checkRanges` (`service.go:340-355`), which already compares by subtraction. `scanner.Range` gets it as a method; `checkRanges` and `Service.read` both use it. `Service.read` refuses a range outside the blob before any request, with `scan_failed`, which spends an attempt: a defect of a file or of the walk never again reads as an unreachable listener.
  4. **A member that says more bytes than the blob has** is read to the blob's end instead of being passed over.
  5. **A member whose directory size differs from its local header's** is walked both ways. Today `named` is set although the sizes disagree (`zip.go:186-189`); if the directory says fewer than four bytes, `add` drops the member and nothing reads it. `named` is set only when both sizes agree, or when the local header holds none (a data descriptor).
  6. **Tars inside tars are counted** (SR-167): the walker counts the tars open inside one another, up and down around `tar`; beyond 8 the answer is `LimitError{LimitUnpackDepth}`.
  7. Memory afterwards: some 6 MiB for 65,536 noted headers, as Q-MAL-166 already says and the code did not keep, and at most some 4 MiB for the members of the second read (both derived, not measured).
- **Decisions** (the development agent's; recorded as decision blocks):

  How the names of noted headers are bounded:

  | Option | For | Against |
  |---|---|---|
  | (a) No name is kept; the header is read again where a name is needed **(recommended)** | A fixed cost per noted header, whatever the file says; the stated 6 MiB becomes true; no file is refused that was read before | One small range more for each member only a local header names |
  | (b) Names cut to 1,024 bytes (the report's proposal) | The smallest change | Still 64 MiB per slot, 128 MiB for two, on top of the 400 MiB that R-MAL-007 states for a container of 512 MiB |
  | (c) A budget of name bytes, past it `max_entries` | Simple | A zip with many long names is refused though nothing in it is wrong |

  A member whose declared bytes pass the blob's end:

  | Option | For | Against |
  |---|---|---|
  | (a) Passed over, as today | "zipfile cannot read it either" | Not true for every version: the `zipfile` of Python 3.9 as shipped with the Command Line Tools hands out the bytes that exist before it fails. The verdict is then clean about bytes nobody read |
  | (b) Read to the blob's end **(recommended)** | Malware in it is found; otherwise the stream is `unreadable_content`, as a tar that breaks off already is; never clean unread | A damaged zip is now "could not be checked" instead of clean, which is what happened |

  Tar in tar (SR-167):

  | Option | For | Against |
  |---|---|---|
  | (a) A count of its own, bound 8, then `unpack_depth` **(recommended)** | No real artifact nests that far; the walk's buffers per level are bounded; no new name for the UI | One more constant |
  | (b) Past the bound the tar is handed whole to `clamd` | Nothing refused | Its entries then depend on `clamd`'s own limits, which widens H-2541 |
  | (c) A tar counts as one of the three levels | One rule | A saved image is a tar of compressed tars: ordinary files would reach the bound; Q-MAL-63 decided that splitting a tar counts no level |

  Q-MAL-63's three levels are the owner's (2026-12-02); option (a) leaves them as they are.

  What a range outside the blob answers: `scan_failed` **(recommended)**, since it spends an attempt and ends; `registry_unavailable`, today's answer, blames the listener and repeats for ever.
- **Where:** `internal/malware/unpack/zip.go` (`seenMember`, `headers`, `members`, `zipMember`, `localData`, `central`); `internal/malware/unpack/unpack.go` (`walker`, `tar`, `tarEntries`, `join`); `internal/malware/scanner/call.go` (`Range`); `internal/malware/scanner/service.go` (`checkRanges`, `read`). Only if SR-170 is still open: `internal/malware/modelcheck/tar.go`.
- **Tests:** all unit, beside the code, with the helpers that exist (`zipOf`, `condaOf`, `member`, `walkCounting`, `zstdOf`, `tarOf`, `limitOf`; `newWorld` of the scanner). Milliseconds each, under 0.1 s together; no CI leg gains a measurable second.
  - A few hundred noted headers with long names, `zipSeen` lowered for the test: the noted members hold no name (a few KiB of data).
  - A zstd member only a local header names is still walked, and its part carries the name (under 1 KiB).
  - A directory name longer than `MaxPartName`: the part's name is cut, and the member is still found (some 2 KiB).
  - A zip whose zip64 size is the largest int64: every range asked lies within the blob, and the walk ends with a verdict (under 1 KiB).
  - A member that says more bytes than the blob has: its content is walked, and the answer is not clean (under 1 KiB).
  - Directory size and local size differ, the directory's below four bytes included: the member is walked (under 1 KiB).
  - Eight tars in one another pass, nine are `unpack_depth` (some 10 KiB).
  - `Service.read` with a range outside the blob: the listener sees no request, and the answer is `scan_failed` (bytes).
- **Gate:** `malware`, `conventions`. No chart, web or image gate, no migration. No image is built differently; the nightly's `.conda` case covers the normal path.
- **Docs:** `docs/spec/malware-scanning.md`: R-MAL-005 (`scan_failed` also for a range outside the blob), R-MAL-007 (what a level is, what the second read costs, acceptance criteria), R-MAL-008 (the row `unpack_depth`), Q-MAL-166 amended (no names, read to the end, sizes that differ), one new Q-MAL for the bound of nested tars. `docs/security/malware-scanning.md`: H-4057 is **narrowed** (the disagreement of the two sizes joins its table as read), its heading stays there; H-2540 and H-2541 are left. `docs/developer/malware.md` (the second read of a zip, the bounds of the unpacking). The index rows in `docs/decisions.md` (it holds Q-MAL-166's). The manual's "Could not be checked" table already fits.
- **Depends on / collides with:** starts after the SR-003-004 builder has landed: it may touch `unpack/zip.go`, it owns `modelcheck/tar.go`, and it writes to the same spec and security page. Shares `docs/spec/malware-scanning.md` and `docs/security/malware-scanning.md` with the package for SR-036, but no code file as far as its finding says. None with SR-001, SR-002, KEY-LIST or SRF-IMG-1.
- **For the owner:** none

### SRF-IMG-1: The image scanner counts what an image really holds, and a manifest that gives one blob two sizes is refused

- **Findings:** SR-035 (riders: SR-168, SR-216)
- **Size:** M (up to a day): one function group of the scanner and one rule of the manifest parser, but the parser serves every OCI path, so the four OCI areas run.
- **What is built:** The rule afterwards: the total the scanner admits is the true sum of what it may write; what a layer costs is counted whether its bytes are in the stream or are holes; a layer the scanner cannot read ends once, with a code that says so; and the registry stores no manifest whose sizes contradict each other.
  1. **The sum cannot wrap.** `checkManifest` refuses a negative size of the config as it does a layer's (`manifest_invalid`), and compares before it adds: `size > MaxImageBytes - total` is `image_too_large`. The working space held is then never below what `copyBlob` may write. The correct sibling is `ContentSize` in `manifest.go`, which saturates for the same reason.
  2. **Holes count** (SR-168). An entry costs the larger of its logical size and the bytes it takes from the stream. A header whose size is above what is left is refused at once with `decompressed_size`, before zeros are produced; after the copy the difference is charged. `Contents.Uncompressed` stays the stream's bytes: it is the room the second analyser needs for the uncompressed layer, and holes take none there. The correct sibling is `entryReader` in `internal/malware/unpack/unpack.go:456`.
  3. **A window bound for zstd layers** (SR-216), through the reader the formats already share, `untrusted.NewZstdReaderWindow`. A larger window ends terminal as `layer_format`, and since the walk runs first, the analyser never opens such a layer.
  4. **One mapping of a layer's read errors.** An error in the middle of an entry (a cut or damaged layer, `layout.go:311-316`) is returned raw today, becomes `analyser_failed` and is tried again up to five times. Everything that is neither the end of the call nor the scanner's own disk becomes terminal `layer_format`, as an error between entries already is.
  5. **The door.** `manifest.Parse` refuses a manifest or index that names one digest with two sizes: `MANIFEST_INVALID` on a push, the refusal of an invalid upstream manifest on a remote. The `subject` is left out, since it names nothing the manifest holds. The same digest twice with the same size stays valid; repeated empty layers are common.
- **Decisions** (the development agent's; recorded as decision blocks):

  Where contradicting sizes are refused:

  | Option | For | Against |
  |---|---|---|
  | (a) In `manifest.Parse` **(recommended)** | One rule for push, remote, virtual and referrers; it is Q-OCI-60's own principle: a document two readers could read differently is refused | A remote's manifest of this kind cannot be fetched; no builder of images writes one |
  | (b) Every descriptor compared in `checkReferences` | Also catches it on a push | Push only; a remote stays open |
  | (c) The scanner alone | The smallest change | The registry keeps a manifest whose size on the screens is a claim, against R-OCI-013 step 4 |

  The scanner's own check (point 1) is needed with any of them: a remote's single false size passes the parser.

  The largest zstd window of a layer:

  | Option | For | Against |
  |---|---|---|
  | (a) 64 MiB, the malware scanner's `MaxWindow` | One number for both scanners | Refuses layers written with the strongest zstd level, which declare up to 128 MiB |
  | (b) 128 MiB **(recommended)** | What the `zstd` tool reads without a flag; fits a pod of 2 GiB beside the analyser | A constant of its own |
  | (c) 512 MiB, today's library default | Refuses nothing containerd reads | A quarter of the pod for one layer's window, before the analyser starts |

- **Where:** `internal/vuln/imagescan/layout.go` (`checkManifest`, `checkLayer`, `decompressor`, `countingReader`); `internal/formats/oci/manifest/manifest.go` (`Parse` for both shapes). No migration, no chart, no web: every code used has its text already (`web/src/app/shared/vulnerability/scan-codes.ts`).
- **Tests:** all unit, with the helpers that exist (`imageWith`, `lims`, `tarOf`, `wantScanError`; the parser's tables). Bytes to a few KiB, milliseconds each, under 0.1 s together.
  - Layers whose sizes sum past the largest int64: `image_too_large`, and no room is asked for and no blob is pulled.
  - A config of negative size: `manifest_invalid`.
  - A sparse entry of a large logical size in a small layer, under a budget of 1 MiB: `decompressed_size`, without the zeros being produced.
  - `Contents.Uncompressed` of a layer with a small hole is the stream's size.
  - A zstd header that declares a window above the bound: terminal `layer_format`.
  - A layer cut in the middle of an entry: terminal `layer_format`.
  - The parser's table: one digest with two sizes refused, in an image manifest and in an index; twice with the same size accepted.
- **Gate:** `vulnimage`, `oci`, `ocilocal`, `ociremote`, `ocivirtual`, `signatures`, `conventions`. No chart or web gate.
- **Docs:** `docs/spec/vulnerability-scanning.md`: R-VULN-036 (the bounds' table: holes, the window; acceptance criteria), one new Q-VULN for the window and the holes. `docs/spec/formats/oci.md`: R-OCI-013 step 3, Q-OCI-60 amended. `docs/security/image-scanning.md` (the walk before the analyser, the working space), `docs/security/oci-manifests.md` (step 4 of the push's checks). `docs/developer/vulnerabilities.md` (the row of `layout.go`), and the developer page of OCI if it lists the parser's refusals. The index rows in `docs/decisions.md` (it holds Q-OCI-60's). H-1044 is left. The manual needs no change.
- **Depends on / collides with:** nothing blocks it. The package for SR-037 changes other files of the same area (`internal/formats/oci/signatures_gate.go`, and possibly `manifest/model.go`): no shared file expected, but they run the same integration areas. None with SR-001, SR-002, SR-003-004, KEY-LIST or SRF-SCAN-1.
- **For the owner:** none

## Order

1. **SRF-IMG-1 first, at once.** It touches no file of a running builder, and it closes a gap a local push reaches.
2. **SRF-SCAN-1 as soon as the SR-003-004 change has landed**, on top of it. Its first step is to check whether SR-170 is already closed.

The two share no file, so the second need not wait for the first. If only one can be built, SRF-SCAN-1 has the greater effect: one small upload can end the scanner's pod or keep a job repeating for ever.

## Not planned

Every finding of the group has a package. Riders looked at and left:

- **SR-169** (the worker holds a whole analysis in memory): the client's side, another mechanism, and it wants a measurement first.
- **SR-250** (the sum of an Ollama manifest's sizes): the formats' group. See the note below, it is wider than reported.
- **SR-122** (the zstd window of the formats' metadata readers): same shared reader, other files and another bound to choose.
- **SR-036, SR-037**: the planner of the gates.
- **SR-171, SR-172, SR-292, SR-293**: other files or unrelated.

## Notes

- **Corrections for the report.** SR-035: status Confirmed; "a local push cannot store one" does not hold, for the reason in the table above. SR-034: its description should name the directory's names in `members()` as well.
- **For the builder of SR-250.** Ollama's `Blobs()` keeps each digest once and its `checkReferences` (`internal/formats/ollama/handlers_manifest.go:425-474`) compares only the first size, as OCI's does. A local push reaches that sum too, and refusing one digest with two sizes in its parser would be the same fix as point 5 of SRF-IMG-1.
- **Left as it is:** when the listener answers 416 to a range that does lie within the blob (the stored size and the call's size disagree), the answer stays `registry_unavailable` and is deferred without an end. A file cannot cause that; it would be a defect of the store.
- **Identifiers** free when read, to be reserved by the orchestrator: Q-MAL from 172 (167 to 171 belong to the SR-003-004 builder), Q-VULN from 397. No new `R-` or `H-` is needed.
- **Read, not run:** Python's `zipfile` in the sources present on this machine. The 3.9 of the Command Line Tools has no check for overlapping entries; newer ones refuse such a member.
- **Not verified:** that a client in use reads a `.conda` by its local headers in stream order (the reason for point 5 of SRF-SCAN-1); that `zstd` reads a window of up to 128 MiB without a flag (known behaviour, not run); every memory figure is derived from sizes in the code.
- **Not known yet:** whether the SR-003-004 change will touch `unpack/zip.go` (its worktree had not when last looked at) and whether it closes SR-170 in `Tar.Split` too; `walkTar` it already changes.
- **A helper to look at first:** that change adds a `within(off, n, size)` to `modelcheck` that cuts a range to what exists. SRF-SCAN-1 needs a check of the same shape in `unpack` and `scanner`. The builder should take one form for both packages if it can be shared without a new dependency between them, and must not use one name for two meanings.
