# Security fixes · Decoded size and memory of foreign documents: npm, NuGet, RubyGems, pub, Cargo, Terraform, Composer, Ollama, Hugging Face and the shared zip reader

One group of [the plan of the security review's fixes](../security-fixes-plan.md): its planner's reading of each finding in the
code and its packages. The order across groups, what two groups share and what the orchestrator settled stand in the plan;
where this page and the plan differ, the plan holds.


## Verdicts

Code read at 089f8c4ae3 (code state 4cbed434e1, only documentation since). Nothing was run; every size below is computed from type sizes.

| Finding | Verdict | Read at | Note |
|---|---|---|---|
| SR-011 | holds | `internal/formats/ollama/handlers_manifest.go:243`, `:389` (`readChildren`), `:425` (`checkReferences`); `hooks.go:204-249`; `virtual.go:346-368` (`linkFromMembers`) | One read, one parse and one kept manifest per child entry, repeats included. A push through a virtual repository reads the children twice. No charge in the package |
| SR-012 | holds | `internal/formats/huggingface/handlers.go:178`, `:237` (`withoutXet`); `remote.go:262`, `:296` (`infoCommit`, `parseRefs`); `listing.go:157`, `:286`; `catalogue.go:200-223`; `screens.go:308` | The stored info becomes a tree of `any` at every read. The bounds of refs and of a tree page are compared after the whole decode |
| SR-014 | holds | `internal/formats/npm/handlers_unpublish.go:119`, `:226-285` | The body is read before `Authorize`. Keys have no bound and are compared with a linear search under the package's lock. `skipValue` keeps each skipped member whole |
| SR-040 | holds differently (wider) | `internal/formats/untrusted/zip.go:132-146`, `:410-440`, `:445-496`; `internal/formats/nuget/nupkg/scan.go` (`scan`, `endRecord`), `nupkg.go:91-111`; Go 1.27.5 `archive/zip/reader.go` (`init`, `readDirectoryEnd`, `findDirectory64End`) | The report names NuGet's reader as the correct sibling. It refuses a second end record, but it does not check that the directory ends where the end record begins, and compares after `zip.NewReader` has parsed every header. The memory half holds there too |
| SR-043 | holds, now traced | `internal/formats/composer/minify/minify.go:182`, `:224`; `rewrite.go:150` (`readDocument`); callers `remote.go:224`, `:304`, `:336`, `handlers_remote.go:119`, `:253`, `catalogue.go:335`, `virtual.go:239` | Count and size of one entry are bounded, their sum is not. New: a virtual repository's merge writes every expanded entry as text of its own, so the expanded bytes need a bound too, not only the members |
| SR-049 | holds | `internal/formats/nuget/remote/documents.go:43`, `:104`, `:155`, `:193`; callers `remote.go:419-583`, `handlers_remote.go:267`, `:455`, `:553`, `virtual.go:153`, `catalogue.go:173`, `:229` | `VersionListBounded` in the same package is the correct sibling. Two neighbours share the defect: `ParseDiscovery` (`discovery.go:96`), `ParseVulnIndex` (`vulnerabilities.go:67`) |
| SR-050 | holds, one correction | `internal/formats/rubygems/remote.go:276`, `:293` (`infoLines`), `:379`; `held.go:70`, `:97`; `catalogue.go:246`; `hooks_remote.go:169` | `index.ParseInfo`, `ParseNames` and `ParseVersions` have no caller in the product, only in tests. The fill keeps every dependency although it needs the version names only |
| SR-051 | holds | `internal/formats/pub/rewrite.go:86-117`; callers `remote.go` (`PrepareFill`, `Rewrite`), `held.go:50`, `virtual.go:235`, `fill.go:211`, `catalogue.go:224` | One reserved entry per element, and one URL-map statement per element at the fill |
| SR-052 | holds | `internal/formats/cargo/remote_index.go:47-66`, `:119`; callers `remote.go:164`, `:199`, `virtual.go:197`, `catalogue.go:202` | One slice header per line; 16 MiB of line feeds is about 400 MB. A single line is bounded |
| SR-053 | holds | `internal/formats/terraform/mirror_docs.go:177-190`; `internal/formats/conan/manifest/manifest.go:64-78`; `internal/formats/cran/pkgfile/sha256.go:107-126` | All three split first and count afterwards. The Conan upload decides `deploy` before it takes the body (`upload.go:61`, `:75-88`, `:147`), so only holders of `deploy` and upstreams reach it |
| SR-109 (rider, npm half) | holds | `internal/formats/npm/remote/check.go:182` (`readVersions`), `remote.go` (`PrepareFill`), `internal/formatdata/npm/remote.go` (`ApplyFill`) | One mapping per version and one audit event per removed version, no bound on the count |
| SR-217 (rider) | holds | `internal/formats/npm/handlers_audit.go:361-410` | Body, decompressed body and decoded map are held together; names are counted last |
| SR-250 (rider) | holds | `internal/formats/ollama/manifest.go:86-95`, `facts.go:347-363` | The correct sibling is the OCI manifest, `manifest.go:236-262` |
| SR-312 (rider) | holds | `internal/formats/pub/rewrite.go:55`, `held.go:87` | A linear search per held version |

What all of them share: **a bound that is compared after the decode bounds nothing.** One more fact decides the design. A remote's fill
runs detached from the request (`internal/app/wire_proxy_engine.go:61`, Q-ARCH-1080) and charges nothing today, so a charge in
`PrepareFill` protects no replica. The rule for every package here is therefore: bounded by construction first, charged second.

**The shared mechanism of both memory groups, and who builds it.** Two packages, no shared file, at the same time and before all others:

| Part | Built by | Used by |
|---|---|---|
| Walks over foreign text and JSON with a bound on the count, in `internal/formats/untrusted`; the bound keys; the check that keeps the pattern out | **SRF-DECODE-1** (this plan) | five packages here, SRF-APKIDX-1 and the RPM modules of the OS formats, SRF-LISTS-1 |
| The meter in `internal/workmem` that charges while a reader builds, and a ticket for a fill's flight | **SRF-MEM-1** (plan of the OS formats) | SRF-DECODE-2, SRF-NUGET-1, SRF-HFDOC-1, SRF-COMPOSER-1 here, SRF-APKIDX-1 and SRF-CRAN-1 there |

The plan of the OS formats lists the text walk under SRF-MEM-1 (its point 4). It should move to SRF-DECODE-1, which has its first users
and the check; if SRF-MEM-1 lands first with it, SRF-DECODE-1 takes that walk over and adds the JSON half.

## Packages

### SRF-DECODE-1: A checksum list or manifest with millions of lines is refused before it is taken apart, in Terraform, Conan and CRAN repositories

- **Findings:** SR-053 (riders: none)
- **Size:** M (up to a day): the three fixes are lines; the shared readers, three bound keys through API and screen and the check that
  keeps the pattern out are the work
- **What is built:** the rule that holds afterwards: a count is compared before anything is allocated per counted thing. This is the
  mechanism that this group and the OS formats' group both build on.
  1. **`internal/formats/untrusted/walk.go`** (new), beside `CheckJSON`, which already counts without allocating:
     - `WalkText(doc, sep, max, fn)`: counts the separators first and refuses above `max` before the first piece is handed over, then goes
       over `bytes.SplitSeq`. With `"\n"` it is lines, with `"\n\n"` paragraphs. Empty pieces count. The refusal carries the number counted.
       A bound on a piece's length is optional: Cargo's too long line costs one version and not the file.
     - `WalkArray(dec, max, fn)` and `WalkObject(dec, max, fn)`: hand over one element or member at a time and refuse number `max+1`
       before it is decoded.
     - `SkipValue(dec)`: passes a value token by token and keeps nothing. Today's helpers decode it into a `RawMessage`.
  2. **Bound keys**, so that a failed download says Quader refused it and is not tried again (R-CUR-034): `upstream_document_lines`,
     `upstream_document_values`, and `upstream_list_entries`, the name SRF-LISTS-1 (group "superlinear work") has chosen. Added once here,
     so no later package touches `bounds.go`, the API or the screen's words.
  3. **The three readers of SR-053** count first. Terraform keeps `sha256sums_lines` and reports the number counted. Conan's `manifest`
     stays a leaf package: `strings.Count` and `SplitSeq` of the standard library.
  4. **An architecture check** refuses `strings.Split` and `bytes.Split` with a constant separator that starts with a line feed in
     `internal/formats`, `internal/formatdata` and `internal/formathost`, outside a list with a reason per entry. About 30 places
     exist today. Most read own or small text and become `SplitSeq` in one word or enter the list; `apk/apkindex` enters it with SR-054
     as its reason until that package lands.
- **Decisions:**

  | How the pattern is kept out | Strengths | Weaknesses |
  |---|---|---|
  | (a) Helper and architecture check **(recommended)** | The report has the pattern in six formats; the next format cannot add it. The check runs on packages the test loads anyway | A list of exceptions to keep |
  | (b) Helper alone | Less to build | Nothing stops the sixth |
  | (c) A linter's rule on every `Split` | No code of our own | Hundreds of harmless hits on `"/"` and `","` |

  | Where the walker lives | Strengths | Weaknesses |
  |---|---|---|
  | (a) `untrusted`, over `encoding/json`'s token reader **(recommended)** | One package holds every bound on foreign content (R-ARCH-028); NuGet and Composer already read this way in private copies | Token reading is slower than one decode; documents are read once per fill or request |
  | (b) A copy per format | No shared contract | What the code has today |
- **Where:** `internal/formats/untrusted/walk.go` (new); `internal/errs/bounds.go`; `api/openapi.yaml` (`RemoteDownloadBoundKey`) with its
  generated files; `web/src/app/features/repositories/downloads/download-words.ts` and `messages.de.xlf`;
  `internal/formats/terraform/mirror_docs.go` (`parseSums`); `internal/formats/conan/manifest/manifest.go` (`Parse`);
  `internal/formats/cran/pkgfile/sha256.go` (`parseSums`); `internal/archtest` (one new file)
- **Tests:** all unit:
  - `untrusted`: each function at its bound and one above it; `WalkArray` does not call `fn` for the element above; `SkipValue` over a
    value of 1 MiB made in the test allocates less than a tenth of it. Under 20 ms
  - terraform, conan, cran: one line above the bound is refused with today's error, and a document of 2 MB of line feeds made in the
    test allocates less than twice its size (`TotalAlloc`, as `internal/formats/nuget/mirror_bound_test.go` measures). Under 20 ms each
  - `archtest`: the check finds a planted case. No new package load
  - the closed lists of keys and words are held by the tests that exist (`TestR_CUR_034_*`)
- **Gate:** `conventions`, `terraformremote`, `terraformvirtual`, `conanlocal`, `conanremote`, `cranlocal`, `cranremote`;
  `make generate-check`, `make web-test`, `make web-i18n-check`. The failure view is rendered once with a new word and looked at
- **Docs:** `docs/spec/architecture.md` R-ARCH-028 (the readers and the rule) and a decision block (Q-ARCH, next free number at landing);
  `docs/spec/remote-curation.md` R-CUR-034 with Q-CUR-330; R-TF-016, R-CONAN-012, R-CRAN-004 (one sentence each);
  `docs/developer/formats.md` ("Untrusted content", the list of keys); `docs/security/terraform.md`. No gap (`H-`) covers the case
- **Depends on / collides with:** depends on nothing. **SRF-LISTS-1** (group "superlinear work") adds `upstream_list_entries` and a reader
  of its own for PyPI's `files`: this package first, SRF-LISTS-1 then uses key and walker; the other way round works too if the name is
  kept. It changes other functions of `terraform/mirror_docs.go`. **SRF-MEM-1** (OS formats) lists the text walk too: see the table above. SRF-APKIDX-1
  (SR-054) uses the walk with `"\n\n"` and removes its entry from the check's list. None with SR-001, SR-002, SR-003-004 or KEY-LIST
- **For the owner:** none

### SRF-DECODE-2: RubyGems, pub and Cargo remotes read a package's version list entry by entry and refuse one that no real package has

- **Findings:** SR-050, SR-051, SR-052 (riders: SR-312)
- **Size:** M (up to a day): the same change in three formats, each with about six callers of one reader
- **What is built:** the rule that holds afterwards: each format has one reader for this document, it holds one entry at a time, and a
  caller keeps only what it needs.
  1. **RubyGems:** `infoLines` becomes a `WalkText` with at most 100,000 lines. The fill keeps version names; `upstreamLine` and
     `BeforeArtifact` stop at their line; only the filtered page and the catalogue keep entries.
  2. **pub:** `readUpstreamListing` walks `versions` with at most 50,000 entries, appends as it reads (no reservation by a foreign
     count) and keeps an index by version. The index replaces the linear searches of `entry` and `hasEntry` (SR-312).
  3. **Cargo:** `readIndex` becomes a `WalkText` with the same number. An unreadable line still costs only its own version (Q-CARGO-49);
     too many lines refuse the file. `lineOf` stops at its line.
  4. A crossed bound is the format's existing 502 for a document that is no index, with `upstream_document_lines` or
     `upstream_list_entries`; the stored copy before it stays served.
  5. Each reader charges what it keeps through the meter of SRF-MEM-1, so a fill, a request and the merge of a virtual repository are
     counted alike. None of the three charges anything today.
- **Decisions:**

  | The numbers | Strengths | Weaknesses |
  |---|---|---|
  | (a) 100,000 lines, 50,000 pub versions, package variables a test lowers **(recommended)** | CRAN and Conan use 100,000 lines already. pub writes one statement per entry, so its number is lower | Real maxima were not counted; the builder looks once at the largest known package of each registry and writes the figure into the spec |
  | (b) 32,768 as NuGet (Q-NUGET-83) | One number | A refusal of an honest package is worse than some megabytes |

  Keeping a parsed document between requests: not taken. The work is linear and bounded afterwards, and a cache is memory nobody is
  charged for.
- **Where:** `internal/formats/rubygems/{remote,held,catalogue,hooks_remote}.go`; `internal/formats/pub/{rewrite,remote,held,virtual,fill,catalogue}.go`;
  `internal/formats/cargo/{remote_index,remote,virtual,catalogue}.go`
- **Tests:** unit, bounds lowered to 10, one table per format: one entry above is refused with the key, the bound itself is read, order is
  kept; a recording charger sees what is kept and has it back at the end. One allocation test per format over 1 MB of line feeds
  or empty entries. Under 30 ms per format
- **Gate:** `conventions`, `rubygemsremote`, `rubygemsvirtual`, `pubremote`, `pubvirtual`, `cargoremote`, `cargovirtual`
- **Docs:** R-GEMS-015 and R-GEMS-016, R-PUB-014 and R-PUB-015, R-CARGO-015 and R-CARGO-016 with Q-CARGO-49; one decision block for the
  numbers; `docs/developer/{rubygems,pub,cargo}.md`. H-1730 (a catalogue call holds a whole document) stays; what it holds decoded is
  bounded afterwards, one sentence there
- **Depends on / collides with:** after SRF-DECODE-1 and SRF-MEM-1. SRF-GEMSIDX-1 (superlinear work) changes `rubygems/build.go`, `index/index.go` and
  `handlers_remote.go`: no shared file if this package leaves `index/index.go` alone, which it can. SRF-TEXT-2 (bounds and validation) and
  SR-202 change other functions of `rubygems/hooks_remote.go`. None with the builders at work or KEY-LIST
- **For the owner:** none

### SRF-NUGET-1: A NuGet remote stops reading an oversized version list at its bound instead of after it

- **Findings:** SR-049 (riders: none; closes `ParseDiscovery` and `ParseVulnIndex`, not in the report)
- **Size:** M (up to a day): one package of code, but `Leaf.Entry` changes its type for six callers
- **What is built:** the rule that holds afterwards: page 513 and version 32,769 are refused before they are decoded.
  1. `VersionList` is removed. `VersionListBounded` with `MaxLeaves` is the only reader of a flat container's list.
  2. `parseIndex`, `parsePage` and `rawPage.leaves` walk pages and leaves with `WalkArray`; the count of leaves runs across all pages of
     an index, as today.
  3. `Leaf.Entry` holds the catalog entry as its JSON text and is decoded where it is converted, so one entry's map exists at a time.
     `catalogue.go:266` and `catalogue_v2.go:149` marshal the map back into text today and take the text instead.
  4. Every reader calls `untrusted.CheckJSON` (its default of 2,000,000 values) once after `Decode`.
  5. `ParseDiscovery` and `ParseVulnIndex` walk their lists the same way.
  6. The readers charge the inflated text and what they build through the meter of SRF-MEM-1.
- **Decisions:**

  | The bound of the inflated bytes | Strengths | Weaknesses |
  |---|---|---|
  | (a) Stays at 128 MiB **(recommended)** | Q-NUGET-83 chose it with real registrations; entries of a page are large and few. The counts are what was missing | One read may charge a lot, and wait |
  | (b) 32 MiB, as the report proposes | Less to hold | Reverses a decision without a measurement against it |
- **Where:** `internal/formats/nuget/remote/{documents,discovery,vulnerabilities,catalog,remote,budget}.go`;
  `internal/formats/nuget/{handlers_remote,virtual,catalogue,catalogue_v2,v2feed,mirror_plan}.go`
- **Tests:** unit: a table over the five readers, one above the bound (lowered) refused with the key; an index whose pages together cross
  the bound; a leaf after the bound that is broken JSON proves it is not decoded; one allocation test over 1 MB of empty leaves; the
  existing goldens hold the served documents. Kilobytes, under 50 ms
- **Gate:** `conventions`, `nuget`
- **Docs:** R-NUGET-015, Q-NUGET-83, Q-NUGET-107 (its option (b) disappears with `VersionList`); `docs/security/nuget-remote.md` (the table of
  what is read of an upstream's document); `docs/developer/nuget.md`. No gap
- **Depends on / collides with:** after SRF-DECODE-1 and SRF-MEM-1. SR-111 (Low, `remote/catalog.go`) works on the same entry members and should land after.
  SRF-PROXY-1 edits a line of `docs/security/nuget-remote.md`. No overlap with the builders or KEY-LIST
- **For the owner:** none

### SRF-NPM-1: Unpublishing an npm version checks the caller's permission before it reads the request

- **Findings:** SR-014 (riders: SR-217, SR-109's npm half)
- **Size:** M (up to a day): three readers in one format; the audit events need an integration case
- **What is built:**
  1. **Unpublish:** name, permission, the refusal of a merged revision and the write target come first, then the body, then the
     transaction. The version keys go into a set: a repeated key is 400 `npm_bad_publish`, more than 100,000 are 413. Other members are
     passed with `SkipValue`. Under the package's lock, comparisons are look-ups. The rule that the revision is compared only when
     something is removed (Q-NPM-30) stays.
  2. **Audit body (SR-217):** names and versions are decoded straight from the bounded gzip stream, at most 100,000 names and 500,000
     versions over all names. Neither the sent nor the decompressed body is held.
  3. **A remote's packument (SR-109):** more than 50,000 versions are refused as `npm_invalid_upstream_document` with
     `upstream_list_entries`. When one fill finds more than 100 versions removed upstream, it writes one audit event with the count and
     the first 100 instead of one event each.
- **Decisions:**

  | A repeated version key in an unpublish | Strengths | Weaknesses |
  |---|---|---|
  | (a) Refused **(recommended)** | No client writes it, and two readers could see different documents | None known |
  | (b) Counted once | Lenient | Hides a broken request that deletes versions |

  | Many versions removed upstream at once | Strengths | Weaknesses |
  |---|---|---|
  | (a) One event with the count and the first 100 names **(recommended)** | The trail says what happened in one line; the names stay in the version rows | A reader of the trail looks up the rest |
  | (b) One event each, as today | Every name in the trail | An upstream decides how many rows a transaction writes |
- **Where:** `internal/formats/npm/handlers_unpublish.go` (`versionsOfBody`, `unpublish`, `pick`, `skipValue`);
  `internal/formats/npm/handlers_audit.go` (`readAuditBody`); `internal/formats/npm/remote/{check,remote}.go`;
  `internal/formatdata/npm/remote.go` (`ApplyFill`)
- **Tests:** unit: a caller without `delete` gets 403 and the body's reader was never read (a counting reader); a repeated key, one key
  above the bound (lowered), an unknown member of 1 MB that allocates little; the audit reader at both bounds, with and without gzip; a
  packument above the bound. Kilobytes, under 50 ms. Integration, one case in `npm`: a fill in which 101 small versions vanish writes one
  event. A few KB, about 0.2 s
- **Gate:** `conventions`, `npm`, `vulnaudit`, `audit`
- **Docs:** R-NPM-017 with Q-NPM-30, Q-NPM-64, R-NPM-026 and the event table of `docs/spec/formats/npm.md`; `docs/security/npm.md` (unpublish,
  removed versions). **Narrows H-301** (`docs/security/data-and-secret-flow.md`): a slot holds the decoded names and versions, no longer
  the body eleven times over; the figure is restated, the heading stays
- **Depends on / collides with:** after SRF-DECODE-1. SR-108 and SR-240 (Low, `remote/check.go`, another cause): this package first, since it
  gives that reader its new form. SRF-LISTS-1 leaves the npm half of SR-109 to this package. No overlap with the builders or KEY-LIST
- **For the owner:** none

### SRF-HFDOC-1: Reading a Hugging Face model's page no longer costs a remote many times the size of the upstream's answer

- **Findings:** SR-012 (riders: none)
- **Size:** M (up to a day): one new pass over JSON text that has to be exact, and four readers
- **What is built:**
  1. **A budget of values for an info:** 1,000,000 (100,000 files at about eight values each), through `untrusted.CheckJSON`, at the fill and
     in the one helper every reader of a stored info goes through.
  2. **`withoutXet` copies instead of decoding:** one pass over the text that leaves out every member whose decoded name is `xetHash`,
     with its comma, and writes everything else as the upstream wrote it. No tree of `any`.
  3. **Refs and tree pages are walked:** ref 10,001 and entry 100,001 are refused before they are decoded, and a page ends at its first bad
     entry. Members read as `any` today (`gated`, `license`) stay text until they are asked for; the unused `Xet` field goes.
  4. The readers charge through the meter of SRF-MEM-1; the copying pass charges the size of its copy.
- **Decisions:**

  | Where the Xet members are removed | Strengths | Weaknesses |
  |---|---|---|
  | (a) At the read, by the copying pass **(recommended)** | R-HF-008 holds for whatever is stored; the stored document stays what the upstream sent | One linear pass per read |
  | (b) Once, when the answer arrives | No work at a read | An info at a commit is fetched once and never again, so infos stored before the change would keep the member; a path for them is what the pre-alpha rule forbids |
  | (c) Both | Double safety | Two places for one rule |
- **Where:** `internal/formats/huggingface/{handlers,remote,listing,catalogue,screens}.go` and a new file for the copying pass
- **Tests:** unit: a table for the pass (member first, last, only, nested, in a list, written with an escape, a string that contains the
  name), each compared with today's result as a decoded value; an info over the lowered budget is refused at the fill; one ref and one
  entry above the bound, with a broken element after it; one allocation test over 1 MB. Kilobytes, under 50 ms.
  `TestR_HF_004_TheModelInfoCarriesNoXetHash` stays
- **Gate:** `conventions`, `huggingfaceremote`, `huggingfacevirtual`, `huggingfacelocal`
- **Docs:** R-HF-016 (rows for the values, refs and the page), R-HF-004, R-HF-008, one decision block; `docs/developer/huggingface.md`,
  `docs/security/huggingface.md`. H-1730 stays
- **Depends on / collides with:** after SRF-DECODE-1 and SRF-MEM-1. **SRF-HF-1** (ownership on second write paths) also lists `listing.go`
  (the rule of a file's path): another function, either order. SRF-LFS-1 (bounds and validation, `lfs.go`), SR-097 and SR-101 (Xet) share
  the package and the spec page, no file. No overlap with the builders or KEY-LIST
- **For the owner:** none

### SRF-OLLAMA-1: Pushing an Ollama model list reads every model it names once, however often the list names it

- **Findings:** SR-011 (riders: SR-250)
- **Size:** M (up to a day): one format, but push, virtual push and stored hook share the children
- **What is built:** the rule that holds afterwards: the cost of a list follows its distinct children, and their sum is bounded.
  1. `readChildren` reads each distinct digest once and keeps the entries of the list as references to it.
  2. **Bounds of what a list names together:** 4,096 distinct children, 100,000 distinct blobs, 64 MiB of children's manifests. Above it: 413 as
     `overBound` answers today. The bound of 10,000 entries of one document stays (Q-OLL-71).
  3. `checkReferences` and `PutManifest` work on the distinct children; wanted blobs are a set across all of them.
  4. `linkFromMembers` hands the children it read to the write, so a push through a virtual repository reads them once.
  5. Parsing charges as the OCI manifest does (`min(25 × size, 32 MiB)`), and the children's bytes stay charged until the request ends.
  6. **SR-250:** `ContentSize` and the sum in `tagLookup.list` stop at the largest number instead of wrapping, as the OCI manifest does.
- **Decisions:**

  | A child named twice | Strengths | Weaknesses |
  |---|---|---|
  | (a) Read once, both entries kept **(recommended)** | A list may name one model for two runners; the client gets its list back byte for byte | None |
  | (b) Refused | Simplest | Refuses a list the client can use |

  | How many children | Strengths | Weaknesses |
  |---|---|---|
  | (a) 4,096 **(recommended)** | The bound a copy has (Q-OLL-61): what can be pushed can be copied | None known; real lists have a handful |
  | (b) 10,000, as for entries | One number | A list that can be pushed and not copied |
- **Where:** `internal/formats/ollama/{handlers_manifest,hooks,virtual,manifest,facts}.go`
- **Tests:** unit with the package's store in memory, which counts reads: 1,000 entries of one child cause one read and one write; one child, one
  blob and one byte above each lowered bound are refused; a virtual push reads each child once; the recording charger sees both charges;
  two declared sizes near the maximum do not become negative. Kilobytes, under 50 ms
- **Gate:** `conventions`, `ollamalocal`, `ollamaremote`, `ollamavirtual`
- **Docs:** R-OLL-009, Q-OLL-71 (a row in "What multiplies by the bound, and what holds it"); `docs/security/ollama-content.md`,
  `docs/developer/ollama.md`. No gap
- **Depends on / collides with:** nothing; the bound keys it needs exist. SR-328 (`internal/formatdata/ollama/remote.go`) is in SRF-KEEP-1, another
  file. No overlap with the builders or KEY-LIST
- **For the owner:** none

### SRF-COMPOSER-1: A small Composer document can no longer unfold into gigabytes in a remote or virtual repository

- **Findings:** SR-043 (riders: none)
- **Size:** M (up to a day): the bound is small; seven callers and the charge of each are the work
- **What is built:** Packagist's documents name only what differs from the version before, so a few kilobytes can stand for many full
  entries. The rule that holds afterwards: the expanded document has a bound of its own.
  1. `minify.Bounds` gets the sum of members over all expanded entries (1,000,000: 20,000 versions with 50 each) and the sum of their text
     (64 MiB, the bound a rendered document has already, `documents.go:40`). Both are counted while expanding, and the entry that crosses one is refused before it is
     built.
  2. `ordered` keeps its size as it changes instead of writing every key again for each version.
  3. `readDocument` takes the context and looks at it per entry.
  4. The expander charges the expanded entries as they grow, through the meter of SRF-MEM-1, instead of three times the size fetched.
  5. The refusal is a 502 with `upstream_document_values` or `upstream_document_bytes`.
- **Decisions:**

  | How the expansion is held | Strengths | Weaknesses |
  |---|---|---|
  | (a) A running sum with a bound **(recommended)** | Small, in the one function every caller uses; Q-COMPOSER-3 measured a document of 1 MB that expands to 7.5 MB, a ninth of the bound | Up to 64 MiB for one request, charged |
  | (b) Keep the differences, expand while writing | Memory of one entry, as R-COMPOSER-005 promises | Filter, merge and held versions all work on whole entries: a rewrite of the three |
- **Where:** `internal/formats/composer/minify/minify.go` (`Bounds`, `ordered`, `Expander.Next`, `ReadList`);
  `internal/formats/composer/{rewrite,remote,handlers_remote,catalogue,virtual}.go`
- **Tests:** unit: 200 versions that each keep 200 members of the first, against a lowered bound of members and one of bytes, refused at the
  entry that crosses it; the same document below the bound expands as today; a cancelled context ends it; the recording charger sees the
  expanded size, also in the merge of a virtual repository. Under 20 KB, under 30 ms
- **Gate:** `conventions`, `composerremote`, `composervirtual`, `composerlocal`
- **Docs:** R-COMPOSER-005 (its sentence "one version's entry in memory at a time" is not what the code does; it is corrected to the bound),
  R-COMPOSER-015, one decision block; `docs/developer/composer.md`
- **Depends on / collides with:** after SRF-DECODE-1 (the bound key) and SRF-MEM-1 (the meter). SR-241 (Low, `rewrite.go`, what of an entry is passed on) is another
  function. No overlap with the builders or KEY-LIST
- **For the owner:** none

### SRF-ZIP-1: A zip archive whose table of contents can be read in two ways is refused before it is opened, for every format

- **Findings:** SR-040 (riders: none)
- **Size:** M (up to a day): about sixty lines in two files, but every zip Quader reads passes here
- **What is built:** the rule that holds afterwards: the directory Quader has scanned and bounded is the one `archive/zip` then reads, by
  construction and not by a comparison afterwards. The scan refuses:
  1. an archive in which another whole end record could stand after the one it reads;
  2. a zip64 locator whose disk fields are not those of a single file, which Go's reader takes as "no zip64";
  3. an archive whose directory does not end exactly where the end record begins (for zip64: where the zip64 record begins, and that record
     ends where its locator begins).

  With 3, the start offset that `archive/zip` computes is zero, so it reads the scanned headers and stops at the end record. Afterwards
  the entries are compared by name, flags, method and sizes, which costs no read. NuGet's own scan (`nupkg/scan.go`) gets the third rule.
- **Decisions:**

  | How the two readings are held together | Strengths | Weaknesses |
  |---|---|---|
  | (a) The directory has to touch the end record **(recommended)** | Decided from bytes the scan reads anyway, before any header is parsed; no read more for archives in the object store | Refuses an archive with bytes between the two, for example the old "digital signature" record |
  | (b) Compare every entry's data offset afterwards | Accepts such archives | The headers are parsed by then, which is the finding; one more read per entry, from the object store for four callers |
  | (c) A directory parser of our own handed to the decompressors | One reading, no comparison | Replaces a well-tested reader for one gap |

  Archives with a prefix (self-extracting) keep the behaviour of today: accepted when their offsets count the prefix, refused when not.
- **Where:** `internal/formats/untrusted/zip.go` (`endRecord`, `scanCentral`, `openZip`); `internal/formats/nuget/nupkg/scan.go`
  (`endRecord`, `scan`)
- **Tests:** unit in both packages, archives under 1 KB made in the test: a gap before the end record, an end record after the read one, zip64
  with other disk fields, zip64 with a gap, a comment that contains the signature but no whole record (accepted), a prefix in both forms;
  a counting reader shows that a refused archive is not read further. Under 10 ms together. No test per format: their fixtures pass the
  same reader in `make test`
- **Gate:** `conventions`, `nuget`, `vsxlocal`, `vsxremote`, `pypilocal`, `golocal`, `composerlocal`, `condalocal`, `mavenlocal`, `terraformlocal`,
  `signatures`, `vulnsync`
- **Docs:** `docs/spec/architecture.md` R-ARCH-028 and a decision block (Q-ARCH, next free number); `docs/spec/formats/nuget.md` R-NUGET-005 and
  Q-NUGET-89 (one condition more); `docs/developer/formats.md` ("Untrusted content"). No gap
- **Depends on / collides with:** nothing blocks it. **SR-058** (another group: names that differ in letter case) changes `centralReader.next` of the
  same file: this package first, SR-058 on top. SRF-CONANLINK-1 changes `untrusted/tar.go`, SRF-STREAM-1 the xz and zstd readers. SRF-DECODE-1 edits the same paragraph of
  R-ARCH-028: a text conflict at landing, no more. No overlap with the builders or KEY-LIST
- **For the owner:** none

## Order

1. **SRF-ZIP-1, SRF-OLLAMA-1 and SRF-DECODE-1 at once**, with SRF-MEM-1 of the OS formats beside them. The four share no production file.
   SRF-ZIP-1 has the widest reach (every format with zip archives, and an upload is enough); SRF-OLLAMA-1 needs nothing; SRF-DECODE-1
   and SRF-MEM-1 carry the others.
2. **SRF-NPM-1** as soon as SRF-DECODE-1 is in: a body of 128 MiB is read before the permission is decided, and no upstream is needed
   for that. It does not need the meter.
3. **SRF-COMPOSER-1** next (a few kilobytes are enough), then **SRF-DECODE-2, SRF-NUGET-1 and SRF-HFDOC-1** in any order or side by side:
   each needs a hostile or broken upstream.

If SRF-MEM-1 is late, the four packages that name it land without their point on charging: their bounds close the findings alone.
SRF-DECODE-1 should land before SRF-LISTS-1 of the group "superlinear work": both want the key `upstream_list_entries` and an element-wise reader.

About eight builder days in all.

## Not planned

Findings of this group without a package: none.

Riders looked at and left:

- **SR-218** (plain `json.Unmarshal` in Terraform and Ansible) and **SR-109's PyPI half**: SRF-LISTS-1 takes them, in the functions it
  changes anyway.
- **PyPI's project page**, a neighbour the report does not name: `internal/formats/pypi/index/parse.go` decodes up to 64 MiB into a list with no
  count, and its HTML form adds one file per anchor. SRF-LISTS-1 already plans 100,000 files read one at a time, which closes it. If that
  package is cut down, this part belongs into SRF-DECODE-2.
- SR-304 (RubyGems): in SRF-GEMSIDX-1.
- SR-045, SR-058, SR-108, SR-194, SR-239, SR-240, SR-241, SR-317: same files or readers, another cause (quadratic work, two readings of one
  document, what is passed on).
- SR-122 (the zstd window): in SRF-STREAM-1.
- SR-200 (Hex charges by the compressed size, Low, in no group's list): the OS formats' plan names it as this group's. The meter is its whole
  fix and SRF-MEM-1 already runs `hexremote`, so it fits there as a rider better than in a package here.
- H-2465 (the importer decodes a source's document of up to 256 MiB): left; it could use the walker of SRF-DECODE-1 later.
  GAP-37 closed it on 2026-12-26 with that walker.

## Notes

- **To correct in the report:** SR-040 also holds for NuGet's own reader, which the report calls correct. SR-050 names three functions of `index` that
  only tests call. SR-043 has a further copy in the virtual merge. SR-053's Conan upload is reached only with `deploy`.
- **Two package names were taken** by other plans of the same day: this plan uses SRF-HFDOC-1 (SRF-HF-1 is the ownership plan's) and
  SRF-DECODE-1 and -2 (SRF-LISTS-1 is the superlinear plan's).
- **Test pattern:** the allocation tests measure `runtime.MemStats.TotalAlloc` around one call, as
  `internal/formats/nuget/mirror_bound_test.go` does; the recording charger exists in `internal/formats/oci/parse_charge_test.go`.
- **Not one of the eight packages** needs a migration, a setting, an end-to-end test or a chart change.
- **Stored documents and archives** that a new bound refuses are answered like a broken upstream document until the next fetch. By the
  pre-alpha rule there is no path for them.
- **Decision numbers** are taken at landing; several planners count from the same free number.
- **Not verified:**
  - all memory figures and run times: computed or estimated, nothing was run
  - the largest real documents behind 100,000 lines, 50,000 versions (pub, npm) and 1,000,000 members (Composer): the builder looks each
    up once before the number goes into the spec
  - whether honest tools write bytes between a zip's directory and its end record. The builder runs the new scan once over a sample of real
    packages (`.whl`, `.nupkg`, `.vsix`, `.jar`, Go module zips) and writes the result into the decision block. From memory, not checked here,
    the zip readers of Java and Python find the directory by counting back from the end record and cannot read such archives either
  - what an Ollama client does with a list that names one child twice; the plan keeps the list as it was sent
  - the division of the shared mechanism was made by reading the plan of the OS formats; its planner has not confirmed it
