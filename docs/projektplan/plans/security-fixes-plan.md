# The fixes of the security review's findings

**State (2026-12-23):** the queue runs since the owner's word of the day ("Option A"): [in work](#in-work). Landed: the four
High (SR-001 to SR-004) and the packages SRF-BASTION-1, SRF-SCOPE-1, SRF-DECODE-1, SRF-STREAM-1, SRF-RPMHDR-1, SRF-NUM-1,
SRF-TEXT-1, SRF-OWN-1, SRF-MEM-1, SRF-EDGE-1, SRF-OCI-1, SRF-IMG-1, SRF-ANSDOC-1 and SRF-GEMSIDX-1. This plan cuts the 58 Medium
findings of [SECURITY_REPORT.md](../SECURITY_REPORT.md) into 49 packages (10 S, 31 M, 8 L, about 52 builder-days) that also
close 39 Low and 11 Info findings lying in the same code; the builders' reports added the follow-ups at the end of [the
queue](#the-queue). The options of every package still in the queue are [decided](#the-decisions), and no question waits for the
owner ([below](#for-the-owner)). The 154 Low findings no package took were assessed and decided on the same day; their packages
join this plan with the next landing. The Info findings no package takes are not planned yet.

By the owner's word of 2026-12-23 ("Lass uns gleich die nächsten Finding-fixes planen") ten planners read the findings in ten
groups at `089f8c4ae3`, traced each in the code and cut the packages; no code was changed, built or run. A package's frame, its
decisions with their options, its tests with tier, data and run time, its gate and its documentation stand in its group's file.

## In work

A free slot takes the next package of [the queue](#the-queue); its builder runs at effort high on the model the owner named. A
package's row leaves this table and the queue at its landing, which also marks its findings in the report. The identifiers reserved
so far end at `H-4858`.

| Package | Started | Identifiers reserved |
|---|---|---|
| SRF-ZIP-1 | 2026-12-23 | `Q-ARCH-1573` to `Q-ARCH-1576`, `H-4846` to `H-4850` |
| SRF-EROFS-1 | 2026-12-23 | `Q-OCI-367`, `Q-OCI-368`, `H-4851` to `H-4853` |
| SRF-FILES-1 | 2026-12-23 | `Q-EP-119` to `Q-EP-121`, `Q-OCI-369`, `Q-OCI-370`, `Q-REPO-738`, `Q-REPO-739`, `Q-STOR-865`, `Q-STOR-866`, `Q-ARCH-1577`, `Q-ARCH-1578`, `H-4854` to `H-4858` |

Free again, unused by the landed builders: `R-AUTHZ-047`, `R-AUTH-051`, `Q-AUTHZ-469` to `474`, `H-4760` to `H-4764` (SR-001,
SRF-SCOPE-1); `R-MAL-048`, `Q-MAL-171`, `H-4777` to `H-4779` (SR-003-004); `Q-BAK-149` to `154`, `H-4767` to `H-4774`,
`ADR-918`, `ADR-919` (SR-002); `R-BAS-142`, `R-BAS-143`, `Q-BAS-594` to `597`, `H-4780` to `H-4784` (SRF-BASTION-1);
`Q-ARCH-1557` to `1559`, `Q-CUR-340` to `342`, `H-4785` to `H-4789` (SRF-DECODE-1); `Q-ARCH-1562`, `Q-DEB-305` to `307`,
`H-4790` to `H-4794` (SRF-STREAM-1); `Q-RPM-208`, `H-4796` to `H-4799` (SRF-RPMHDR-1); `Q-REPO-736`, `Q-REPO-737`, `H-4800` to
`H-4804` (SRF-NUM-1); `Q-SIG-542`, `H-4806` to `H-4809` (SRF-TEXT-1); `Q-STOR-863`, `Q-STOR-864`, `H-4811` to `H-4814`
(SRF-OWN-1); `Q-ARCH-1567`, `Q-ARCH-1568`, `H-4816` to `H-4819` (SRF-MEM-1); `Q-ARCH-1569`, `H-4820` (the test fix of the kit's
check 36); `Q-ARCH-1571`, `Q-ARCH-1572`, `H-4821` to `H-4825` (SRF-EDGE-1); `Q-OCI-365`, `Q-VULN-397`, `Q-VULN-398`, `H-4826` to
`H-4830` (SRF-OCI-1); `Q-VULN-400`, `Q-VULN-401`, `H-4831` to `H-4835` (SRF-IMG-1); `H-4837` to `H-4840` (SRF-ANSDOC-1);
`H-4842` to `H-4845` (SRF-GEMSIDX-1).

## The second reading

Every Medium finding was traced again by its planner: 51 hold as reported, 7 hold differently, none falls. Two Low findings a
planner looked at as riders do not hold. The report keeps each finding as its reviewer wrote it and names these readings.

| Finding | Reading | What differs |
|---|---|---|
| SR-058 | holds differently | Worse for a .vsix: by VS Code's source three of four other spellings of extension/package.json (a missing slash, a backslash, an Info-ZIP Unicode Path field) reach the same file on every operating system, not only on a disk that ignores case (read, not run). For the other formats the report's fix, folding every name, would refuse real archives; only the members a format reads by name need the rule. ([two-readers-disagree](security-fixes/two-readers-disagree.md)) |
| SR-054 | holds differently | apkindex.go:181: the text is at most 64 MiB, so the split takes about 770 MiB, not 3 GiB. The same factor stands in entry (:199) and deps (:269). The signature can be verified before the parse. ([memory-os-formats](security-fixes/memory-os-formats.md)) |
| SR-041 | holds differently | The under-charge, the uncharged catalogue and the parallel parses hold. But a charge in PrepareFill would count nothing today: a client's fill runs in a flight without the request's ticket (wire_proxy_engine.go:61, flight.go:353, memory.go:395). The charges eight other formats make there are dead for the same reason. ([memory-os-formats](security-fixes/memory-os-formats.md)) |
| SR-040 | holds differently | Wider than reported. internal/formats/untrusted/zip.go:132-146, :410-496, and also NuGet's own reader (internal/formats/nuget/nupkg/scan.go, nupkg.go:91-111), which the report calls the correct sibling: it does not check that the directory ends where the end record begins and compares after every header was parsed. ([memory-language-and-registry-formats](security-fixes/memory-language-and-registry-formats.md)) |
| SR-044 | holds differently | It breaks earlier than reported: from 1 MiB of one field parseEntries silently returns nothing, so a gem reads back without versions; from 2 MiB of the state line every run fails as reported, and only a reindex gets past the read. ([superlinear-work](security-fixes/superlinear-work.md)) |
| SR-028 | holds differently | internal/proxy/fetch.go:811-829. 22 of 24 formats bound every document themselves (at most 256 MiB); only Terraform and generic do not, and they refuse in PrepareFill, so a high value there reaches the spool, not memory. What holds: an operator's lowered proxy.max_metadata_bytes is overruled by an Owner, and a fill reads a document whole for a cache that discards it. maxArtifactBytes above the system value is decided product behaviour (OCI, Hugging Face, Ollama store 150 GiB); the report's cap for artifacts would break those formats. ([bounds-and-validation](security-fixes/bounds-and-validation.md)) |
| SR-035 | holds differently | The arithmetic at internal/vuln/imagescan/layout.go:196-206 is as described. The status should be Confirmed, not Suspicion: a remote's fill compares no sizes, and a local push reaches it too, because References() (internal/formats/oci/manifest/manifest.go:204-235) keeps only the first size of a digest. The report's 'a local push cannot store one' is wrong. A negative config size passes as well. ([scanners](security-fixes/scanners.md)) |
| SR-099 | does not hold | Looked at, no package. An endpoint with exposure rules is read-only (internal/authz/exposure.go:475-483), so the mount is refused at its own deploy decision. The report should say it is not reachable. ([gates-on-sibling-paths](security-fixes/gates-on-sibling-paths.md)) |
| SR-241 | does not hold | Looked at, not taken. Composer applies transport-options only when its loader is built with loadOptions, and a repository builds it without (source read, not run). The report's other two keys, installation-source and default-branch, were not followed. ([two-readers-disagree](security-fixes/two-readers-disagree.md)) |

## The groups

| Group | Medium findings | Packages | File |
|---|---|---|---|
| Authentication, authorization and the HTTP edge | SR-005, SR-006, SR-007, SR-008, SR-039 | SRF-SCOPE-1, SRF-EDGE-1, SRF-CI-1, SRF-AUTH-1 | [auth-and-edge.md](security-fixes/auth-and-edge.md) |
| A read or download gate missing on a second road to the same content | SR-009, SR-013, SR-030, SR-036, SR-037, SR-038 | SRF-FILES-1, SRF-COPY-1, SRF-QUEUE-1, SRF-MALWARE-1, SRF-OCI-1, SRF-CLAIM-1 | [gates-on-sibling-paths.md](security-fixes/gates-on-sibling-paths.md) |
| The ownership or fine-grained decision missing on a second write path, and unchecked names on a write | SR-019, SR-046, SR-056, SR-047 | SRF-OWN-1, SRF-HOST-1, SRF-HF-1 | [ownership-on-second-write-paths.md](security-fixes/ownership-on-second-write-paths.md) |
| Quader and a client read the same document differently | SR-022, SR-023, SR-057, SR-058, SR-059, SR-060 | SRF-VSX-1, SRF-APKSPEC-1, SRF-CONDA-1, SRF-CONDA-2, SRF-RPMBASE-1, SRF-ARCHIVE-1, SRF-RPMZCK-1 | [two-readers-disagree.md](security-fixes/two-readers-disagree.md) |
| Decoded size and memory of foreign documents: RPM, Debian, apk, CRAN and the shared decompressors | SR-015, SR-016, SR-017, SR-018, SR-020, SR-021, SR-054, SR-041 | SRF-STREAM-1, SRF-RPMHDR-1, SRF-RPMMETA-1, SRF-MEM-1, SRF-APKIDX-1, SRF-CRAN-1 | [memory-os-formats.md](security-fixes/memory-os-formats.md) |
| Decoded size and memory of foreign documents: npm, NuGet, RubyGems, pub, Cargo, Terraform, Composer, Ollama, Hugging Face and the shared zip reader | SR-011, SR-012, SR-014, SR-040, SR-043, SR-049, SR-050, SR-051, SR-052, SR-053 | SRF-DECODE-1, SRF-DECODE-2, SRF-NUGET-1, SRF-NPM-1, SRF-HFDOC-1, SRF-OLLAMA-1, SRF-COMPOSER-1, SRF-ZIP-1 | [memory-language-and-registry-formats.md](security-fixes/memory-language-and-registry-formats.md) |
| Work that grows faster than its input, and a RubyGems index build that stops itself | SR-024, SR-025, SR-026, SR-042, SR-045, SR-055, SR-044 | SRF-ANSDOC-1, SRF-GEMSIDX-1, SRF-CONANLINK-1, SRF-LISTS-1 | [superlinear-work.md](security-fixes/superlinear-work.md) |
| Remote settings, kept credentials, stored upstream headers, and values the database refuses | SR-027, SR-028, SR-029, SR-010, SR-048, SR-061 | SRF-KEEP-1, SRF-PROXY-1, SRF-LFS-1, SRF-NUM-1, SRF-TEXT-1, SRF-TEXT-2 | [bounds-and-validation.md](security-fixes/bounds-and-validation.md) |
| The Bastion: unbounded keys, a pinned stale document, the catalogue batch read | SR-031, SR-032, SR-033 | SRF-BASTION-1, SRF-BASTION-2, SRF-BASTION-3 | [bastion.md](security-fixes/bastion.md) |
| The malware and image scanners: the zip walk and the image layout | SR-034, SR-035, SR-062 | SRF-SCAN-1, SRF-IMG-1 | [scanners.md](security-fixes/scanners.md) |

## The queue

A free slot takes the first package of this order whose column "After" is met (four builders at most, rules.md rule 10). The order
puts first what an anonymous or any signed-in caller reaches, what takes down a replica or stops a job of the whole installation,
and what other packages build on; inside that it follows the planners' orders.

| # | Package | What is fixed | Findings | Riders | Size | After |
|---|---|---|---|---|---|---|
| 15 | [SRF-ZIP-1](security-fixes/memory-language-and-registry-formats.md) | A zip archive whose table of contents can be read in two ways is refused before it is opened, for every format | SR-040 |  | M |  |
| 15a | SRF-EROFS-1 | An image whose layers are EROFS is scanned and held like every other image | found beside SR-037 by the decider of SRF-OCI-1's layer rule | | S |  |
| 16 | [SRF-FILES-1](security-fixes/gates-on-sibling-paths.md) | The raw files view and the items operations hide what an endpoint's rules, a request's examination and a global name claim hide everywhere else | SR-013 | SR-206, SR-281 | L |  |
| 17 | [SRF-QUEUE-1](security-fixes/gates-on-sibling-paths.md) | The download queue and the upstream catalogue of a remote show you only the packages you may read | SR-009 | SR-271 | L |  |
| 18 | [SRF-AUTH-1](security-fixes/auth-and-edge.md) | The local administrator stays signed in with a security key while a replica reads sessions from the database | SR-006 |  | S |  |
| 19 | [SRF-SCAN-1](security-fixes/scanners.md) | The malware scanner's second read of a zip stays within its memory and within the blob, and a crafted zip always ends with a verdict | SR-034, SR-062 | SR-167, SR-170 (only if the SR-003-004 change left it open) | M |  |
| 20 | [SRF-MALWARE-1](security-fixes/gates-on-sibling-paths.md) | A model file passes without the antivirus engine only when size alone kept the engine from reading it | SR-036 |  | M |  |
| 21 | [SRF-CI-1](security-fixes/auth-and-edge.md) | After a restore, a provisioning pipeline administers no more than it was last narrowed to | SR-039 |  | S |  |
| 22 | [SRF-BASTION-2](security-fixes/bastion.md) | The memory of a Bastion no longer grows with the length of the addresses it is asked for | SR-031 | SR-152 | M |  |
| 23 | [SRF-BASTION-3](security-fixes/bastion.md) | Reading a Bastion's catalogue costs the main installation no more memory than the answer it sends | SR-033 |  | M |  |
| 24 | [SRF-OLLAMA-1](security-fixes/memory-language-and-registry-formats.md) | Pushing an Ollama model list reads every model it names once, however often the list names it | SR-011 | SR-250 | M |  |
| 25 | [SRF-VSX-1](security-fixes/two-readers-disagree.md) | A VS Code extension whose archive could unpack to another package.json than the one Quader checked is refused | SR-058 | SR-238 | M | SRF-ZIP-1 |
| 26 | [SRF-COPY-1](security-fixes/gates-on-sibling-paths.md) | A copy or move carries a file into another repository only when you could download it from where it lies | SR-030 | SR-136, SR-211, SR-212, SR-237 | L | SRF-FILES-1 |
| 27 | [SRF-HOST-1](security-fixes/ownership-on-second-write-paths.md) | A package is stored only after the permission on its own name was decided, whatever its file name looks like | SR-019 | SR-171 | M |  |
| 28 | [SRF-HF-1](security-fixes/ownership-on-second-write-paths.md) | Tags, branches and file names of a Hugging Face model follow the same rules as every other path, and a model holds at most 10,000 branches and tags | SR-047 | SR-204, SR-321 | M |  |
| 29 | [SRF-NPM-1](security-fixes/memory-language-and-registry-formats.md) | Unpublishing an npm version checks the caller's permission before it reads the request | SR-014 | SR-217, SR-109 (npm half) | M |  |
| 30 | [SRF-LISTS-1](security-fixes/superlinear-work.md) | A long version list of an upstream no longer slows down Terraform, PyPI, Go, Conan and CRAN remotes | SR-024, SR-055 | SR-219, SR-220, SR-221, SR-218, SR-246, SR-109 (PyPI half only) | M |  |
| 31 | [SRF-DECODE-2](security-fixes/memory-language-and-registry-formats.md) | RubyGems, pub and Cargo remotes read a package's version list entry by entry and refuse one that no real package has | SR-050, SR-051, SR-052 | SR-312 | M |  |
| 32 | [SRF-NUGET-1](security-fixes/memory-language-and-registry-formats.md) | A NuGet remote stops reading an oversized version list at its bound instead of after it | SR-049 |  | M |  |
| 33 | [SRF-COMPOSER-1](security-fixes/memory-language-and-registry-formats.md) | A small Composer document can no longer unfold into gigabytes in a remote or virtual repository | SR-043 |  | M |  |
| 34 | [SRF-HFDOC-1](security-fixes/memory-language-and-registry-formats.md) | Reading a Hugging Face model's page no longer costs a remote many times the size of the upstream's answer | SR-012 |  | M |  |
| 35 | [SRF-APKIDX-1](security-fixes/memory-os-formats.md) | An Alpine or OpenWrt package index is checked against its signature before Quader reads a single entry of it | SR-017, SR-054 |  | L |  |
| 36 | [SRF-CRAN-1](security-fixes/memory-os-formats.md) | A CRAN repository reads its upstream's archive list piece by piece, and what it reads counts against the memory | SR-041 | SR-203 | L | SRF-LISTS-1 |
| 37 | [SRF-RPMMETA-1](security-fixes/memory-os-formats.md) | One upstream's or one uploaded RPM metadata file can no longer fill a replica's memory | SR-020, SR-021 | SR-119 | M |  |
| 38 | [SRF-RPMBASE-1](security-fixes/two-readers-disagree.md) | An RPM repository whose metadata sends dnf or zypper to another server is refused instead of passed on | SR-059 |  | M | SRF-RPMMETA-1 |
| 39 | [SRF-RPMZCK-1](security-fixes/two-readers-disagree.md) | The zchunk package list Fedora serves is examined like every other. Built only if a run in SRF-RPM-1 shows that dnf5 reads that file | SR-059 |  | L | SRF-RPMBASE-1, and only if its run shows that dnf5 reads the file |
| 40 | [SRF-APKSPEC-1](security-fixes/two-readers-disagree.md) | An Alpine package index that sends apk to another server is refused | SR-060 | SR-115 | S | SRF-APKIDX-1 |
| 41 | [SRF-CONDA-1](security-fixes/two-readers-disagree.md) | One uploaded conda package can no longer break a channel's index, and a virtual channel takes each package only from the member it belongs to | SR-022, SR-023 | SR-194 | M |  |
| 42 | [SRF-CONDA-2](security-fixes/two-readers-disagree.md) | A conda channel that sends clients past Quader for its files is recognised wherever its index says so | SR-057 |  | M | SRF-CONDA-1 |
| 43 | [SRF-CONANLINK-1](security-fixes/superlinear-work.md) | Checking the links of a Conan package takes bounded time and stops at its deadline | SR-042 |  | S |  |
| 44 | [SRF-ARCHIVE-1](security-fixes/two-readers-disagree.md) | A package whose metadata file has a twin that differs only in letter case is refused in every format | SR-058 | SR-120 | M | SRF-CONDA-1, SRF-CONANLINK-1, SRF-VSX-1 |
| 45 | [SRF-KEEP-1](security-fixes/bounds-and-validation.md) | A stored SSH, S3 or Google key of a remote is asked for again when the remote's address or the hosts it can reach change | SR-027 | SR-257, SR-329, SR-328 | M |  |
| 46 | [SRF-PROXY-1](security-fixes/bounds-and-validation.md) | What an upstream sends beside a file is bounded, and a remote can no longer raise the installation's document limit | SR-029, SR-028 | SR-277, SR-326 | M |  |
| 47 | [SRF-LFS-1](security-fixes/bounds-and-validation.md) | The list of upload addresses for a large model is written piece by piece and has a bound | SR-010 |  | S |  |
| 48 | [SRF-CLAIM-1](security-fixes/gates-on-sibling-paths.md) | A team's name claim no longer hides public security findings in repositories it has nothing to do with | SR-038 |  | L |  |
| 49 | [SRF-TEXT-2](security-fixes/bounds-and-validation.md) | A package whose description holds a character the database refuses can be stored, and no such character keeps an event out of the audit trail |  | SR-182, SR-245, SR-247, SR-248 | M | SRF-LISTS-1 |
| 50 | SRF-PANIC-1 | A defect in one item's work ends that item only, in every job of the worker | reported by SR-003-004's builder | | M | |
| 51 | SRF-MODEL-2 | A harmless model file with many distinct strings is no longer reported infected, and a failed read inside a model's header is tried again | reported by SR-003-004's builder | | S | |
| 52 | SRF-MALMEM-1 | The chart's memory check counts the malware queue's checks | H-4775, reported by SR-003-004's builder | | S | |
| 53 | SRF-GROUPUI-1 | The member picker of a group does not offer the local administrator, and a leftover membership of it can be removed | reported by SR-001's builder | | S | |
| 54 | SRF-RPMREPO-1 | Rendering an RPM package's metadata no longer holds its paths several times in memory | SR-015 (the rest), H-4795, reported by SRF-RPMHDR-1's builder | | M |  |
| 55 | SRF-BAK-2 | A create run reads the target's marker with a bound, and `restore --json` writes nothing but JSON | SR-166 (the rest), reported by SR-002's builder | | S |  |
| 56 | SRF-BAKUI-1 | The list of stored backups shows which are signed and which are refused | reported by SR-002's builder | | S |  |
| 57 | SRF-BASKIT-1 | The Bastion's kit asks for each document with a second `Accept` | reported by SRF-BASTION-1's builder | | S |  |
| 58 | SRF-CIGRANT-1 | The inline grants of a CI mapping are validated before their path patterns are judged | reported by SRF-SCOPE-1's builder | | S |  |
| 59 | SRF-EXPLAIN-1 | The explanation of a project's CI mapping reads its inline grants with their project | reported by SRF-SCOPE-1's builder, from reading only | | S |  |
| 60 | SRF-COMPANION-1 | A copy that adds only a provenance or metadata file to a PyPI file or a gem the target holds records it with that file | H-4810, reported by SRF-OWN-1's builder, from reading only | | S |  |
| 61 | SRF-MEM-2 | What a mirror or a discovery reads counts against the replica's memory, and a Helm index is charged what its read takes | SR-041 (the rest), H-4815, reported by SRF-MEM-1's builder | | M |  |
| 62 | SRF-BUSYTEXT-1 | The download queue says in a sentence of its own that a download waited for memory | reported by SRF-MEM-1's builder | | S |  |
| 63 | SRF-OCIKIND-1 | An image under a Helm chart's or an SBOM's artifact type is listed as an image | reported by SRF-OCI-1's builder | | S |  |
| 64 | SRF-GEMSMEM-1 | Building the index of a RubyGems repository with millions of versions stays within the worker's memory | H-4841, reported by SRF-GEMSIDX-1's builder | | M |  |
| 65 | SRF-ANSMEM-1 | What the documentation of an Ansible collection takes in memory counts against the replica's memory | H-4836, reported by SRF-ANSDOC-1's builder | | S |  |

## Follow-ups the builders reported

What a builder reports as seen and not changed is reworked (rules.md rule 10); these stand at the end of the queue.

| Package | What its builder gets as the frame |
|---|---|
| SRF-PANIC-1 | The job runner recovers only a handler's own goroutine. The goroutines these jobs start go through `internal/panics`, as `internal/malware/job` does since SR-004's fix, and their trees join the architecture test: `internal/vuln/imagescan/service.go:360`, `grype.go:260`; `internal/vuln/sync/records.go:162`, `:175`, `:185`, `states.go:135`; `internal/signatures/job/job.go:408`; `internal/signing/job/job.go:346`; `internal/backup/verify/verify.go:559`, `internal/backup/restore/blobs.go:68`; `internal/blob/verify/verify.go:336`, `internal/blob/scrub/scrub.go:134`, `recheck.go:38`. Each row or item ends with a state of its own that is not retried for ever. |
| SRF-MODEL-2 | (1) The pickle walk's memo models 2^16 values: a harmless protocol 4 pickle with 70,000 distinct strings ahead of its classes is reported `infected` (`<computed>`), 60,000 is clean; it was so before SR-003's fix. (2) A failed store read inside a safetensors header becomes `malformed` instead of a retry (`jsonError`, `internal/malware/modelcheck/safetensors.go`). |
| SRF-MALMEM-1 | H-4775: from about six scanner replicas of two slots, many light checks together can still reach a worker of 1 GiB; the chart's memory check (Q-HA-584) counts the queue `malware`. |
| SRF-GROUPUI-1 | The group member picker still offers the local administrator (the pick answers `409 break_glass_immutable`), and a leftover manual membership still shows **Remove**, which the API now refuses: the picker leaves it out, and a leftover membership has a way out. A UI change: rendered, looked at, and shown to the owner before it lands. |
| SRF-RPMREPO-1 | H-4795: `repodata.Render` builds a package's `primary` and `filelists` entries whole before it compresses them. Measured by SRF-RPMHDR-1's builder on the renderer alone: 62 MiB of paths full of `&` below `bin/` allocate 2 GiB and leave two entries of 309 MiB; a header of about 80 KB describes such paths. The entries are written straight into their frames; the test counts the live heap. With it SR-015 is fixed whole. |
| SRF-BAK-2 | (1) `readMarker` of the create run reads the target's marker without a bound (what SR-166 keeps). (2) `restore --json` mixes plain text into its standard output. |
| SRF-BAKUI-1 | The management API carries `signatureKeyId` and `refused` for a stored backup; the screen Stored backups shows neither. A UI change: rendered, looked at, and shown to the owner before it lands. |
| SRF-BASKIT-1 | The kit's check 12 serves each document with another `Accept` as well, so a Bastion that keys its cache without the forwarded header's value fails the kit and not only SRF-BASTION-1's own tests. |
| SRF-CIGRANT-1 | The path patterns of a CI mapping's inline grants are judged before the CI service validates the grants, so only the request body bounds their number (nothing is cached, and the saver's right is checked first): validate first. |
| SRF-EXPLAIN-1 | `internal/authz/explain_service.go` (around line 311) copies a project mapping's stored inline grants with bare keys into a context that expects `project/key`. Read only, not shown: a test of a project mapping's explanation first, the fix if it fails. |
| SRF-EROFS-1 | `runtimeLayerType` and `rootfsLayerType` of `internal/formats/oci/signatures_gate.go` know the layer types `application/vnd.oci.image.layer.*` and `application/vnd.docker.image.rootfs.*`. containerd 2.4 also unpacks `application/vnd.erofs.layer.v1` (read in its source by the decider of SRF-OCI-1's layer rule, not run), so an image of such layers is no image to Quader whatever its config says: it is not scanned, and a repository that holds unscanned images back lets it pass. Encrypted layers (`…+encrypted`) are layers of a root filesystem too and no archive to Quader's reader. The builder reads which layer types the runtimes unpack and brings the two functions in line, one fixture each. It stands early in the queue because it is a road around a landed gate. |
| SRF-COMPANION-1 | H-4810, read and not run: when a copy adds only a companion (PyPI's core metadata or provenance, a gem's attestations) to a file the target already holds, the companion is stored and the held file's row does not name it. PyPI's page does not announce it, and a later copy or removal of the gem leaves the attestations behind. A test shows the state first; then the two copiers write the companion into that row. |
| SRF-MEM-2 | (1) H-4815: a process without client endpoints has no memory guard, so the charges of mirror and discovery code (for example `internal/formats/hex/mirror.go`, `cran/mirror.go`) count nothing. (2) Helm's `PrepareFill` charges 20 times the index's size. Measured by SRF-MEM-1's builder on `PrepareFill` alone, with a real index of 27.7 MB: at a container limit of 1 to 1.25 GiB the replica refuses new requests for 1.5 to 3 s when the index is read again, 0.6 to 0.9 s of it added by SRF-MEM-1; the meter (`workmem.NewMeter`) charges what the read takes. (3) A refused flight is logged and not counted in `quader_http_requests_shed_total`, which counts requests: left unless an operator misses it. |
| SRF-BUSYTEXT-1 | A download that found no room in the replica's memory ends `server_busy`, and the download queue shows the generic sentence of a failure inside Quader: one sentence of its own in `web/src/app/features/repositories/downloads/download-words.ts` that says whose it was and that it is tried again (R-UI-299). A UI change: rendered, looked at, and shown to the owner before it lands. |
| SRF-OCIKIND-1 | (1) An image under a Helm chart's or an SBOM's `artifactType` is scanned and still labelled a chart or an SBOM: the recorded column `oci_manifests.image` decides the kind there too, as for a model since SRF-OCI-1 (`artifactKind`). The label only, not the gate. (2) The empty config and BuildKit's cache config over image layers still skip the scan, on the assumption nobody ran that no runtime starts such a manifest: one run with containerd and Docker Engine, and the fix or an `H-` entry by what it shows. |
| SRF-GEMSMEM-1 | H-4841, measured by SRF-GEMSIDX-1's builder: the index job holds about 0.9 GiB of heap for 1.8 million versions and 2.1 to 2.5 GiB for 4.9 million versions of one gem, the bound; the chart's default worker has 1 GiB. The specs files are written gem by gem, and the job charges what it holds through the meter (`workmem.NewMeter`). Left unless it is seen: a lost or corrupt state object in the store fails every run until a reindex. |
| SRF-ANSMEM-1 | H-4836, measured by SRF-ANSDOC-1's builder: fragments with thousands of empty options held 417 MiB from 15 MB of source, within the 16 MiB bound of the JSON. The generator's trees and the fragments it keeps are charged to `workmem`, as RubyGems charges; the charge needs a context, which reopens Q-ANS-175. |

`SRF-MALWARE-1` also takes H-4776 (ClamAV's `infected` is recorded only once the model check has ended; a burst of crafted xz
files holds the two turns): `infected` is recorded at once. Left as they are: the avatar removal without the role-holder guard
(cosmetic, SR-001's builder) and the links and memberships of the local administrator from before the fix, which have no effect
any more.

What the landed builders leave to packages still in the queue; each goes into that package's brief:

- **SRF-APKIDX-1, SRF-DECODE-2, SRF-GEMSIDX-1:** each deletes its entry of `WholeSplitAllowed`
  (`internal/archtest/wholesplit.go`) when it moves its reader to `untrusted.WalkText`; a stale entry fails the check.
  SRF-APKIDX-1 marks a key of its own where `WalkText` counts paragraphs, since the screen says "lines".
- **SRF-OLLAMA-1:** `tooLarge()` of `internal/formats/ollama/manifest.go` drops the cause, so its bound of values shows no key:
  one `errs.WithCause`.
- **SRF-MALWARE-1:** for a stream past the budget of dictionaries the model check's reason says "whose dictionary is larger than
  67108864 bytes"; the verdict is right, the sentence is imprecise: one line.
- **Whatever takes SR-159 (the two backup readers):** it removes their two entries of `DecodersAllowed`
  (`internal/archtest/decoders.go`); they still decode without the 64 MiB bound, and a stale entry fails the check.
- **SRF-CRAN-1, SRF-RPMMETA-1 and every later package that reads an upstream's document in `PrepareFill`:** it charges through
  the meter (`workmem.NewMeter`, `Add`, `Release`); since SRF-MEM-1 a fill's flight holds a ticket (`MemoryGuard.Flight`), so
  the charge counts. `rpmfile.Read` already uses the meter.
- **SRF-OLLAMA-1:** by the plan its reference check keeps only the first size of a digest, as the image manifest's did
  (SRF-IMG-1's builder did not read it): the same refusal of one digest with two sizes in its parser, as `manifest.Parse` has it
  now.
- **SRF-TEXT-2:** it takes the known writers of H-4805 (a commit hook or a fill that records a signature with text the database
  refuses) and uses `internal/storedtext` (`Clean`, `Cut`, `JSON`, `Storable`), which SRF-TEXT-1 built.
- **A test that a piece of work grows in proportion to its input** uses `cputime.Linear` (`test/cputime/growth.go`, moved there
  by SRF-GEMSIDX-1); `internal/formats/ansible/docgen/growth_test.go` calls it.
- **SRF-DECODE-2:** RubyGems' upstream lines are read by one reader since SRF-GEMSIDX-1 (`upstream_lines.go`), which passes a
  line above 1 MiB and reads on.
- **The final signatures of the shared readers** (SRF-DECODE-1): `WalkText(doc, sep, max, fn, opts...)`, `PieceBytes(max)`,
  `WalkArray(dec, max, fn)`, `WalkObject(dec, max, fn)`, `SkipValue(dec)`; a refused count carries its own key, `null` is
  refused and not read as an empty list.

## What the orchestrator settled between the groups

- **Six names.** Two groups named a package `SRF-RPM-1`, `SRF-RPM-2` and `SRF-APK-1`. The memory group's are `SRF-RPMHDR-1`,
  `SRF-RPMMETA-1` and `SRF-APKIDX-1`; the two-readers group's are `SRF-RPMBASE-1`, `SRF-RPMZCK-1` and `SRF-APKSPEC-1`.
- **The shared readers and the meter.** `SRF-DECODE-1` builds the walks over foreign text and JSON with a bound on the count, the
  bound keys and the check that keeps a whole-document split out; `SRF-MEM-1` builds the meter that charges while a reader builds
  and the ticket of a fill's flight, and does not build the text walk its plan also lists. Every later package of the two memory
  groups and `SRF-LISTS-1` build on them.
- **SR-119** (a package of an RPM primary names each element once) is closed by `SRF-RPMMETA-1`, which lands first; `SRF-RPMBASE-1`
  builds on it and changes the same files (`internal/formatdata/rpm/remote_parse.go`, `virtual_build.go`,
  `internal/formats/rpm/repodata/upstream.go`).
- **SR-246** (a yank reason of a PyPI page) is closed by `SRF-LISTS-1`, where the page is parsed; `SRF-TEXT-2` does not take it.
- **SR-058** has two packages by its planner's cut: `SRF-VSX-1` (the spellings of a `.vsix`'s `package.json`) and `SRF-ARCHIVE-1` (a
  twin that differs in letter case, every format). **SR-059** has `SRF-RPMBASE-1` and, only if that package's run with the real
  client asks for it, `SRF-RPMZCK-1`. **SR-041** has `SRF-MEM-1` (the fill's charge) and `SRF-CRAN-1` (the reader). **SR-109** is
  closed in halves by `SRF-NPM-1` and `SRF-LISTS-1`.
- **Files two packages change**, so they do not run side by side: `internal/formats/untrusted/zip.go` (`SRF-ZIP-1` before
  `SRF-VSX-1`), `untrusted/tar.go` (`SRF-CONANLINK-1` before `SRF-ARCHIVE-1`), `internal/bastion/engine/answerstore.go`
  (`SRF-BASTION-1` before `SRF-BASTION-2`), `internal/files/deploy_checksum.go` (`SRF-FILES-1` before `SRF-COPY-1`),
  `internal/formats/huggingface/repos.go` (`SRF-OWN-1` before `SRF-HF-1`), `internal/formats/apk/merge.go` (`SRF-APKIDX-1` before
  `SRF-APKSPEC-1`), `internal/formats/cran/mirror.go` and `terraform/mirror_docs.go` (`SRF-DECODE-1` and `SRF-LISTS-1` before
  `SRF-CRAN-1`), `internal/formats/pypi/index/parse.go` (`SRF-LISTS-1` before `SRF-TEXT-2`), the conda index (`SRF-CONDA-1` before
  `SRF-CONDA-2` and `SRF-ARCHIVE-1`). `api/openapi.yaml`, `internal/errs/bounds.go` and the download words of the UI are touched by
  several packages in separate places: the later landing rebases.
- **The builders at work.** `SRF-AUTH-1` (SR-006) builds on SR-001's fix of `internal/auth/session/store.go`, and
  `SRF-SCAN-1` and `SRF-MALWARE-1` on SR-003-004's (all three landed on 2026-12-23); `SRF-CI-1` lands after SR-002, with which it shares the integration area
  `backup` and a security page. No package touches the manifest's `secrets.keyIds` (KEY-LIST).
- **Statements about clients are read, not run.** The two-readers group read the clients' sources (apk-tools, libsolv, dnf5,
  librepo, conda, VS Code, Composer); each of its packages names the run with the real tool its builder makes first and the fixture
  it keeps.

## The decisions

By the owner's word of 2026-12-23 ("Versuche die richtige Option für unsere Software selbstständig zu finden, wenn es nicht
offensichtlich ist, komm mit den Fragen auf mich zu") the options of the 44 packages then in the queue were decided before their
builders start, and by his word of the same day the decision is made by an agent on the model he named for deciding and built by
one on the model he named for building. 79 decisions: 75 as their planner recommended, 4 as a variant, none left for him. A
second reading by another agent raised points on seven packages, each decided the same way (SRF-FILES-1, SRF-QUEUE-1,
SRF-ARCHIVE-1, SRF-RPMMETA-1, SRF-LISTS-1, SRF-PROXY-1, SRF-TEXT-2). A package's builder gets its decisions with its brief and
writes each as a decision block of the specification, with its options, where the owner reads and can reverse it.

The four variants:

- **SRF-MALWARE-1:** whether a model file is whole is read from the zip's central directory alone.
- **SRF-OCI-1 (landed):** a model's config exempts a manifest from the image scan only while no layer has an image layer's type.
- **SRF-OLLAMA-1:** a model list names at most 4,095 children; one past it is refused with 400 `MANIFEST_INVALID`.
- **SRF-IMG-1 (landed):** a zstd layer decodes with the shared window of 64 MiB.

## For the owner

Nothing of this plan waits for him. The one question it held, of `SRF-CLAIM-1` (SR-038: how far a name claim reaches for stored
packages), is decided under his word above: **(a)**, a claim hides a name only where it is in effect (the repository itself, one
that shares a virtual repository with it, or a global claim), which is the rule his choice of 2026-12-02 set for client audits
(Q-VULN-301). One team's claim no longer switches off another's findings; an unclaimed internal name in an unrelated repository
may show findings again, and a global claim restores today's effect. He was told on 2026-12-23; (b), every claim of the same
project counts, and (c), keep it and document it under H-313, stay written in
[gates-on-sibling-paths.md](security-fixes/gates-on-sibling-paths.md).

Confirmed by him on 2026-12-23 ("Fix so lassen"): a path pattern that is wrong only for a repository its writer may not read is
stored and not refused
([Q-AUTHZ-466](../../spec/authorization.md#q-authz-466--a-path-pattern-that-is-wrong-only-for-a-hidden-repository-is-taken-and-names-nothing),
SRF-SCOPE-1).

## Not planned

What the planners looked at and left, with their reasons, stands under "Not planned" of each group's file: mostly Low and Info
findings of the same class in other files, each named with the package after which it becomes small. They are planned with the
rest of the Low and Info findings when the owner asks for it.
