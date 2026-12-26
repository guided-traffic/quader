# Security review · module 18: Formats added after the first commit

Part of the [security review report](../SECURITY_REPORT.md): what 4 rounds of review found in this module at the code of commit
`4cbed434e1`. Static reading only; nothing was built, run or changed. A finding stands as its reviewer wrote it and was not
checked a second time. The module reached the bound of four rounds while its last reviewer still named unread parts: they stand
under [Not reviewed](#not-reviewed).

## Scope

Scope: `internal/formats/{composer,conan,cran,hex,pub,rubygems,vsx}`, the helpers `internal/formats/{indexhold,yamlscan}`, their
stores under `internal/formatdata/`, their pages under `docs/spec/formats/`.
Focus, per format: the focus of modules 7 and 8 (authorization on every write and read route and the client's login routes; the
fine-grained decision made unconditionally before the commit; name, version and file-name validation; the publish body bounded
and its parts counted; archive, Ruby marshal, YAML, DCF, protobuf and XML parsers on hostile input; field injection into
generated indexes; documents read differently by Quader and by the client; costs not bounded by the input; client checksums;
remote and virtual modes with upstream signatures, upstream-named URLs and markup; index signing and every MD5, SHA-1 and
asymmetric use).

## Findings

6 Medium · 8 Low · 1 Info.

| ID | Severity | Status | Title |
|---|---|---|---|
| [SR-041](#sr-041) | Medium | Confirmed | CRAN remote charges the memory guard by the compressed size of an upstream archive.rds and not at all in PrepareFill |
| [SR-042](#sr-042) | Medium | Confirmed | Conan archive check resolves each link in quadratic time and never looks at its deadline |
| [SR-043](#sr-043) | Medium | Confirmed | Composer remote keeps every expanded entry of a minified upstream document under a charge of its size |
| [SR-044](#sr-044) | Medium | Confirmed | RubyGems index build writes a state line its own reader refuses, after which every build of the repository fails |
| [SR-045](#sr-045) | Medium | Confirmed | RubyGems index build folds a remote member's versions in quadratic time, with no deadline and no memory charge |
| [SR-046](#sr-046) | Medium | Confirmed | RubyGems, Hex and Conan add a file to a version the target holds without the ownership decision |
| [SR-196](#sr-196) | Low | Confirmed | Conan recipe reader panics on a class-body line that holds no token |
| [SR-197](#sr-197) | Low | Confirmed | Conan search bounds the pattern's token count but not the size of a character set |
| [SR-198](#sr-198) | Low | Suspicion | A RubyGems full name with two readings is decided on a gem the file may not belong to |
| [SR-199](#sr-199) | Low | Confirmed | VS Code extension REST search and query panic on an offset near the largest integer |
| [SR-200](#sr-200) | Low | Confirmed | Hex remote charges the memory guard by the compressed size of a registry file |
| [SR-201](#sr-201) | Low | Suspicion | RubyGems takes original_platform from the specification unchecked and writes it into the specs files |
| [SR-202](#sr-202) | Low | Confirmed | RubyGems remote stores a .gem its reader refused and no checksum held, with no row and no mark |
| [SR-203](#sr-203) | Low | Confirmed | CRAN virtual merges its members' indexes into one matrix with no bound on its cells and no memory charge |
| [SR-304](#sr-304) | Info | Confirmed | RubyGems remote serves a versions line it cannot read unfiltered to a caller whose view hides versions |

<a id="sr-041"></a>

### SR-041: CRAN remote charges the memory guard by the compressed size of an upstream archive.rds and not at all in PrepareFill

- **Severity / CWE:** Medium / CWE-770
- **Status:** Confirmed (the charge, the reader's bounds and both call paths were read; the bytes one read holds at the
  bounds are the spec's own figure of H-4500 plus my estimate from the decoder, not measured)
- **Fixed:** by two changes. 2026-12-23, "what a remote reads while it fills its cache counts against the replica's memory"
  (package SRF-MEM-1; R-ARCH-005, R-REPO-052, Q-ARCH-1566): a fill's flight holds a ticket of the replica's memory guard
  (`MemoryGuard.Flight`), so a charge in `PrepareFill` counts; it waits up to 30 s for room, one flight at a time may take more
  than is free, and without room the client gets the stored copy or 503 `server_busy` with `Retry-After`, which is not recorded
  as the upstream's failure. 2026-12-24, "a CRAN repository reads its upstream's archive list piece by piece, and what it reads
  counts against the memory" (package SRF-CRAN-1; R-CRAN-015, R-CRAN-018, Q-CRAN-121, Q-CRAN-122): `archive.rds` is read one
  data frame at a time, at most 1,000,000 files and 64 MiB of paths and package names; both readers charge what they build, a
  compact sequence before it is expanded; and a replica parses a document once for all who ask at the same time. H-4500 is
  closed. Measured by the builder on CRAN's files of 2026-12-23: `archive.rds` with 185,695 files holds 25.5 MB at its peak
  instead of 160.3 MB and is charged 30.3 MB, `PACKAGES.gz` 26.7 MB instead of 34.8 MB, charged 43.0 MB; before the fix a stream
  of 141 bytes made the reader hold 168 MB against 3,384 bytes charged. What stays: a process without client endpoints has no
  guard, so the charges of mirror and discovery code count nothing (H-4815; the plan's package SRF-MEM-2), and the raw document
  of up to 64 MiB that the catalogue or a mirror holds is not charged (H-1730; SRF-FILLCHARGE-1).
- **Module:** Formats added after the first commit
- **Location:** `internal/formats/cran/upstream.go:326` (`readArchiveCost`), `internal/formats/cran/upstream.go:493`
  (`upstreamArchiveOf`), `internal/formats/cran/remote.go:196` and `:199` (`remoteAdapter.PrepareFill`),
  `internal/formats/cran/catalogue.go:150` and `:167`, `internal/formats/cran/rds/read.go:33` (`DefaultLimits`),
  `:104` (`decompress`), `:614` (`compact`), `internal/formats/cran/upstream.go:132` (`readIndexCost`)
- **Description:** The request's work-memory guard (`internal/workmem`) is the control that keeps many parallel reads
  from exhausting a replica. For an upstream `Meta/archive.rds` it is charged `min(size*24, 1 GiB)` where `size` is the
  stored, compressed size, on the assumption that the file inflates 1:6.5 like CRAN's. The strict reader's real bounds
  do not depend on the compressed size: 256 MiB of inflated bytes, 3,000,000 nodes, depth 16. `decompress` uses plain
  `gzip.NewReader`, `bzip2` or xz with no ratio bound, and `compact` expands an ALTREP compact sequence of up to
  256 MiB of doubles from a state of three doubles. A stream of a few kilobytes therefore makes one read hold several
  hundred megabytes (the spec's H-4500 says some 700 MB at the bounds) while the guard is charged a few hundred
  kilobytes. `PrepareFill` parses the same document (and `PACKAGES`/`PACKAGES.gz`, 64 MiB inflated) with no charge at
  all; neither `internal/proxy/metadata.go:613` nor `internal/formathost/remote.go:562` charges for it. The catalogue's
  reads at `catalogue.go:150,167` are uncharged too. `upstreamArchiveOf` has no single flight: every request that
  misses `f.caches.archives` parses on its own, so the under-charge multiplies by the number of parallel readers.
  `readIndexCost` has the same shape for `PACKAGES.gz` (charge by `size*4*3`, real bound 64 MiB inflated plus the
  parsed entries). H-4500 documents that one read is large; that the guard does not see it is not documented.
- **Trigger condition:** The upstream of a CRAN remote serves a small, highly compressed `Meta/archive.rds` (or
  `PACKAGES.gz`) that fills the reader's bounds: a hostile or compromised mirror, or anyone on the path of an upstream
  configured over plain http. Any caller with read on the remote (anonymous where it is public) then starts the parallel
  reads by asking for the archive document or a package page at a cold cache; no Quader credential is needed beyond
  read.
- **Impact:** Memory exhaustion of the replica outside the guard that exists to prevent it: tens of parallel requests
  times several hundred megabytes each, an out-of-memory kill of the process and with it every repository it serves.
- **Fix recommendation:** Charge what the reader may hold, not what the file weighs: either charge the reader's bound
  up front (`rds.DefaultLimits().Bytes` plus nodes times the size of a `Value`) or pass a charger into the decoder and
  charge as `used` and `nodes` grow. Charge in `PrepareFill` and in the catalogue's reads as the other readers do.
  Collapse parallel parses of one `docKey` into one. Sketch:
  `func readArchiveCost(int64) int64 { l := rds.DefaultLimits(); return l.Bytes + int64(l.Nodes)*valueBytes }`.
  The streaming reader H-4500 names (keep only row names and times) removes the cause.
- **Regression test:** Package `internal/formats/cran`, unit, milliseconds: build a gzip stream of under 1 KiB that
  holds one compact double sequence of N elements (N scaled down through a test `Limits`), run the read under a
  recording `workmem` charger and assert the charge is at least the bytes the value holds; a second case asserts that
  `PrepareFill` of an archive path charges at all.
- **Dependencies:** H-4500 (`docs/spec/formats/cran.md`), Q-CRAN-42, R-CRAN-018, R-ARCH-028; none among the findings

<a id="sr-042"></a>

### SR-042: Conan archive check resolves each link in quadratic time and never looks at its deadline

- **Severity / CWE:** Medium / CWE-407
- **Status:** Confirmed by reading (the loop, its bounds, the three callers and the tar reader's bounds were traced; not
  executed, the seconds below are derived from the loop bounds and an assumed hash speed, not measured)
- **Fixed:** 2026-12-24, by the change "a Conan package whose links lead through each other many times no longer occupies the
  server for minutes" (package SRF-CONANLINK-1; R-CONAN-012, R-CONAN-018, R-ARCH-028, Q-CONAN-80). Resolving an archive's links
  has a budget of 1 GiB of work and reads its deadline at every link; the targets of an archive's links count against 16 MiB, in
  every format whose archives may hold links. Past a bound an upload is refused, and a remote stores the archive as not checked.
  Measured by the builder: a link to the head of a chain of 40 paths of 4 KB took about 7.7 ms, so 100,000 of them about 13
  minutes (derived); such an archive is refused after 0.06 s now, and the slowest shape tried takes 0.6 s. A large honest
  archive uses 180 MiB of the budget. The remote's way to the mark was read, not run.
- **Module:** Formats added after the first commit
- **Location:** `internal/formats/conan/archive/archive.go:240` (`resolve`), `:203` (`Members.linked`), `:199` and
  `:165` (`walk`), `:148` (`Read`); callers `internal/formats/conan/complete.go:123` (`uploading.checkArchive`),
  `internal/formats/conan/fill.go:230` (`remoteAdapter.holdArchive`), `internal/formats/conan/format.go:149`
  (`inspectFile`); bounds `internal/formats/conan/archive/archive.go:43` (`MaxMembers`, 100,000),
  `internal/formats/untrusted/tar.go:28` (`MaxNameBytes`, 4096) and `:300` (`containedTarget`)
- **Description:** After the tar walk, `linked` calls `resolve` once for every symbolic link of the archive. `resolve`
  runs up to 40 rounds; each round walks the whole path and, at every `/` and at the end, looks the prefix `p[:i]` up
  in the `links` map. A map lookup hashes its key, so one round over a path of n bytes with n/2 segments hashes about
  n*n/4 bytes. A link's target may be 4096 bytes long (`containedTarget` bounds the spelled target, and the target is
  not counted against the 16 MiB bound of the names), so one round is about 4 MB of hashing, and a round only ends
  early when a prefix is a link. A chain of 40 links whose names are long paths, each pointing at the next, makes every
  round find its link at the very end of the path. Every other link of the archive that points at the head of that
  chain then costs 40 full rounds, about 170 MB of hashing, some tens of milliseconds. The archive may hold 100,000
  members (`PassBounds`), each of them such a link, and a link has no content, so the stream stays small: about 5 KiB
  of tar per link, a few megabytes compressed at the reader's 100:1 ratio. `linked` runs after the walk and never
  reads `ctx`: the deadline of `l.Context` (30 s) and the end of the request stop the walk, not this loop. The
  members are refused afterwards (`Revision.Archive`), but the time is spent by then. Neither Q-CONAN-39 nor H-4355
  names this cost; they bound members, bytes and the walk's time only.
- **Trigger condition:** (a) A user with deploy on a local Conan repository uploads the files of a revision whose
  `conan_export`, `conan_sources` or `conan_package` archive is built that way; the completion of the revision reads
  it (`check` in `complete.go`). (b) The upstream of a Conan remote serves such an archive; any reader of the remote,
  anonymous where it is public, starts the fill that reads it (`holdArchive`). No payload is given here: the shape
  is "many links to the head of a 40-link chain of long paths".
- **Impact:** One request holds one core for minutes to tens of minutes (estimate: 100,000 links times 40 rounds
  times 4 MB hashed), past its own deadline and past the client's disconnect. A few such requests in parallel take
  every core of the replica; all repositories it serves slow down or time out. No data is exposed or changed.
- **Fix recommendation:** Resolve with memory instead of from scratch: keep a map from a link to its resolved end and
  reuse it, so that the whole pass is linear in the names. Bound the work whatever the shape, and read `ctx` in the
  loop. Sketch: `func (ms *Members) linked(ctx context.Context, links map[string]string) error`, inside the loop
  `if err := ctx.Err(); err != nil { return err }`, a shared `budget := 8 * totalNameBytes` that every prefix lookup
  decrements and that refuses the archive at zero (`invalid(f, "its links take too long to resolve")`), and
  `resolved := map[string]string{}` filled per link. Counting the spelled targets against `maxNameTotal` in the tar
  reader closes the same door for other formats that use `ContainedSymlinks`.
- **Regression test:** Package `internal/formats/conan/archive`, unit, milliseconds, a few kilobytes: lower `bounds`
  as the existing tests do, build an in-memory tar of a chain of 40 links with names of some hundred bytes and 200
  links to its head, wrap the `links` map in a counter (or count prefix lookups through a test hook) and assert the
  count stays below a linear bound of the names' bytes; a second case cancels the context before `Read` returns from
  `linked` and asserts the context's error.
- **Dependencies:** Q-CONAN-39, H-4355, H-4391, R-ARCH-028; none among the findings

<a id="sr-043"></a>

### SR-043: Composer remote keeps every expanded entry of a minified upstream document under a charge of its size

- **Severity / CWE:** Medium / CWE-770
- **Status:** Confirmed by reading (the expander, the list reader, the append in `readDocument`, the charge and the
  four callers were traced; the gigabytes and seconds below are derived from the bounds and the size of a `Member`,
  not measured)
- **Fixed:** 2026-12-23, by the change "a small Composer document can no longer unfold into gigabytes in a remote or virtual
  repository" (package SRF-COMPOSER-1; R-COMPOSER-005, R-COMPOSER-015, R-COMPOSER-019, Q-COMPOSER-56, Q-COMPOSER-57). The
  versions of a document together expand to at most 1,000,000 members and 64 MiB of text, counted before each entry is built and
  charged to the replica's memory wherever the document is read; the largest document read on Packagist has 50,803 members and
  7.48 MB. A document of 29 KB that stood for a million members is refused with 502. Beside the finding, a copy that grew with
  the square of the held versions is gone. No real client was run. What stays: H-4929, the commit of an archive reads its
  document uncharged, by decision (about 5 MB for the largest of Packagist, derived), and H-4930, a local member's part of a
  virtual repository's merge is charged but has no bound (SRF-COMPOSERLOCAL-1).
- **Module:** Formats added after the first commit
- **Location:** `internal/formats/composer/minify/minify.go:123` (`ordered.entry`), `:182` (`Expander.Next`), `:224`
  (`ReadList`), `:46` (`Entry.Size`); `internal/formats/composer/rewrite.go:150` (`readDocument`, the append at
  `:182`), `:25` (`maxEntryBytes`); `internal/formats/composer/remote.go:211` (the charge in `PrepareFill`), `:304`
  (`Rewrite`), `:336` (`BeforeArtifact`); `internal/formats/composer/handlers_remote.go:119` (`renderStored`), `:253`
  (`entryIn`); `internal/formats/composer/documents.go:43` (`MaxVersions`);
  `internal/formats/untrusted/limits.go:63` (`JSONMembers`)
- **Description:** A `composer/2.0` document lists each version as its difference from the one before. `ReadList`
  expands it one entry at a time and bounds the count (20,000 versions) and each expanded entry (1 MiB as JSON text),
  but not their sum. `Expander.Next` calls `ordered.entry`, which allocates a new slice of every live member for each
  version, and `readDocument` appends each expanded entry to `out.entries`. The values are shared, the slices are
  not: an entry of K members costs K times 40 bytes again for every version that inherits it. The first entry may
  hold some 130,000 small members inside its 1 MiB (the whole document may hold 2,000,000 JSON values), and 19,999
  further entries that each change only `version` cost about 20 bytes of document each. A document of about 1.5 MiB
  therefore expands to 20,000 slices of about 5 MB, some 100 GB if every entry is kept, and an entry is kept when it
  names the package, a version that normalizes and a zip or tar dist with an http(s) URL, all of which it inherits.
  `Entry.Size` also marshals every key of every expanded entry (`appendKey(nil, m.Key)`), about 2.6 billion
  `json.Marshal` calls at the bounds, and nothing in the loop reads `ctx`. `PrepareFill` charges the work-memory
  guard `3*size`, about 4.5 MiB here; `Rewrite`, `BeforeArtifact`, `renderStored` and `entryIn` read the same
  document with no charge at all. The spec measures Packagist's largest document (1 MiB minified, 7.4 MiB expanded)
  and names no bound of the expansion as a whole; no gap of `composer.md` covers it.
- **Trigger condition:** The upstream of a Composer remote serves such a document for one package: a hostile or
  compromised mirror, or anyone on the path of an upstream configured over plain http. Any caller who may read the
  remote (anonymous where it is public) starts the fill by asking for that package's document or an archive of it,
  on the remote or through a virtual repository that has it as a member. No Quader credential beyond read is needed.
  No payload is given: the shape is "one entry with very many small members, then thousands of entries that change
  one member".
- **Impact:** Memory of the replica far outside the guard: one request allocates gigabytes within seconds and the
  process is killed for lack of memory, with every repository it serves. The fill fails each time, so nothing is
  stored and the next request repeats it. Where memory holds, one core is busy for minutes per request.
- **Fix recommendation:** Bound the expansion as a whole and charge it. In `ReadList`, keep a running sum of the
  expanded entries (members and bytes) and refuse past a bound in the order of the document bound, for example
  `if total += len(e); total > b.Members { return untrusted.TooLarge(...) }` with `Members` near `JSONMembers`.
  Compute an entry's size incrementally in `ordered` (add and subtract on `set` and `unset`) instead of marshalling
  every key per version. In `readDocument`, keep per entry only what the remote reads (name, version, dist, the
  members that differ), or charge `len(e)*40` to `workmem` as entries are kept, and read `ctx` once per entry.
  Charge in `Rewrite`, `BeforeArtifact`, `renderStored` and `entryIn` as `PrepareFill` does.
- **Regression test:** Package `internal/formats/composer/minify`, unit, milliseconds, a few kilobytes: a list of
  one entry with 200 members and 200 entries that each change `version`, read with a test bound of 5,000 expanded
  members; assert `TooLarge`. Package `internal/formats/composer`: `PrepareFill` of the same document under a
  recording `workmem` charger; assert the charge is at least the members kept times the size of a `Member`.
- **Dependencies:** R-COMPOSER-005, Q-COMPOSER-3, R-COMPOSER-015, R-ARCH-028; the same class as
[SR-041](#sr-041)
  and [SR-200](#sr-200)

<a id="sr-044"></a>

### SR-044: RubyGems index build writes a state line its own reader refuses, after which every build of the repository fails

- **Severity / CWE:** Medium / CWE-1284
- **Status:** Confirmed by reading (writer, both readers, the order of `readState` in `run`, the failure path of
  `RunIndex` and the request path were traced; not executed; the job runner's retry rules were not read)
- **Fixed:** 2026-12-23, by the change "the index of a virtual RubyGems repository keeps being built however many versions an
  upstream lists for a gem" (package SRF-GEMSIDX-1; Q-GEMS-56 to Q-GEMS-59). It held: with 10,000 long versions of one gem the
  second run ended with `bufio.Scanner: token too long`. A gem's entries are cut at 256 KiB into several lines, in the state and
  in `versions`; one reader of the state (`walkState`) serves the job and the filtered handler without a bound per line; damaged
  state costs one whole run and a warning. Every index is rebuilt whole once after the update, since an old build may hold a gem
  without its versions.
- **Module:** Formats added after the first commit
- **Location:** `internal/formats/rubygems/build.go:813` (`stateOf`), `:638` (`readServed`, the scanner's bound at
  `:646`), `:619` (`readState`), `:274` (`builder.run`, `readState` first at `:276`), `:186` (`RunIndex`), `:226`
  (`failBuild`), `:667` (`parseEntries`); `internal/formats/rubygems/handlers_built.go:256` (`serveBuiltFiltered`,
  the bound at `:281`), `:184` (`currentBuild`); `internal/formats/rubygems/index/index.go:27` (`MaxLineBytes`),
  `:102` (`ParseVersionsLine`); `internal/formats/rubygems/gemver/version.go:22`,
  `internal/formats/rubygems/gemver/platform.go:15`
- **Description:** The build of a virtual repository's index (and of a remote with delivery rules) stores a file
  `state` with one JSON line per gem name: the member's entries (`r`) and the served entries (`s`), each joined as a
  versions line. `stateOf` writes a line of any length. Both readers scan the file with a token bound of
  `2*MaxLineBytes+1` (2 MiB), and `parseEntries` returns nothing for a field longer than 1 MiB. Nothing bounds what
  one name adds up to: a remote member's lines of one name are folded together (each line is held to 1 MiB, their sum
  is not), and a local member's gem has no bound of its files. Once a name's entries pass about 1 MiB the build
  succeeds and stores a line of more than 2 MiB. Every later run then fails before it does anything: `run` reads the
  old state first, the scanner answers `bufio.ErrTooLong`, `RunIndex` records the failure and returns the error. A
  change of the configuration does not help (the state is read before `full` is decided); only a reindex (`whole`)
  skips the read, and it writes the same line again while the name is there. `currentBuild` keeps serving the last
  build, so the index of the virtual repository stops following its members: a version pushed to a local member
  never appears in `versions`, `names` or the specs files. A caller whose names are filtered is served from the
  same file: `serveBuiltFiltered` sends 200, writes the names sorted before the long line and then fails, a cut
  body. No gap of `rubygems.md` names this.
- **Trigger condition:** (a) A user with deploy on a local member of a virtual RubyGems repository pushes many
  files of one gem: about 5,400 with version and platform strings at their bounds (128 and 64 characters), about
  100,000 with short ones. Each is a valid, tiny `.gem`. (b) The upstream of a remote member (or of a remote with
  delivery rules) lists one name in `versions` with more than about 1 MiB of entries over several lines; any reader
  starts the refresh and the build.
- **Impact:** The index of the whole virtual repository is frozen at the last build for every member and every
  name, until an administrator removes the name's files and reindexes; clients resolve against a stale index and do
  not see new versions (also not a fixed version that replaces a withdrawn one). Callers with filtered names get a
  truncated `versions` or `names`. One member's publisher, or one member's upstream, decides this for all members.
- **Fix recommendation:** Make writer and reader agree and let a state that does not read cost one whole build, not
  every build. Read the state with a `json.Decoder` over the blob (bounded by the blob's size and a per-name entry
  count) instead of a line scanner, or hold a name to the reader's bound when the state is written and leave a name
  past it out with a logged, counted reason. In `RunIndex`, treat an unreadable state as no build:
  `if b.before, err = b.readState(ctx); err != nil { b.old = rows.Build{}; b.before = nil }` (a whole run, as a
  reindex is). Bound the files of one gem in a local repository where the format counts them (Composer has
  `MaxVersions`).
- **Regression test:** Package `internal/formats/rubygems`, unit with the in-memory store, milliseconds: lower the
  line bound through a test variable, build a virtual repository whose local member holds one gem with entries past
  the bound, run `RunIndex` twice with a changed member state between; assert the second run stores a build and
  that `serveBuiltFiltered` answers every other name.
- **Dependencies:** R-GEMS-020, Q-GEMS-24, Q-GEMS-52, H-4236;
  [SR-045](#sr-045)

<a id="sr-045"></a>

### SR-045: RubyGems index build folds a remote member's versions in quadratic time, with no deadline and no memory charge

- **Severity / CWE:** Medium / CWE-407
- **Status:** Confirmed by reading (the fold, its callers, the bounds of the stored document and of a line were
  traced; not executed, the times and bytes are derived from the loop bounds; how the job runner treats a handler
  that does not return was not read)
- **Fixed:** 2026-12-23, by the change "the index of a virtual RubyGems repository keeps being built however many versions an
  upstream lists for a gem" (package SRF-GEMSIDX-1). It held: folding 16,000 entries took 0.41 s and 64,000 took 7.6 s, and a
  cancelled context still built. `Fold`, `appendLine` and `serve` are linear, the bounds of 64 MiB and 5,000,000 entries hold
  for whole reads and for tails, and the context is read per line and per name. What stays is H-4841: at the bound the job holds
  2.1 to 2.5 GiB (measured for 4.9 million versions of one gem), more than the chart's default worker of 1 GiB, so a hostile
  upstream can still get the worker killed while the last build stays served; the plan's package SRF-GEMSMEM-1 takes it.
- **Module:** Formats added after the first commit
- **Location:** `internal/formats/rubygems/index/index.go:161` (`Fold`), `:102` (`ParseVersionsLine`);
  `internal/formats/rubygems/build.go:571` (`readAll`), `:553` (`readTail`), `:606` (`versionsLines`), `:447`
  (`applyTail`), `:749` (`appendLine`), `:186` (`RunIndex`); `internal/formats/rubygems/remote.go:44`
  (`MaxDocumentBytes`, 64 MiB), `:238` (`PrepareFill`, which reads the first 4096 bytes of `versions` only);
  `internal/app/wire_rubygems_index.go:51`
- **Description:** A remote stores its upstream's `versions` when a `---` line stands in its first 4 KiB; nothing
  else of it is read, up to 64 MiB. The job `rubygems-index` reads the stored file whole (`readAll`) and folds it:
  for every entry of every line, `Fold` walks all entries the gem has so far to drop an equal one, then appends.
  A gem with n entries costs about n*n/2 comparisons. `ParseVersionsLine` takes any bytes as a version, so entries
  can be distinct at 5 bytes each: one line of 1 MiB holds about 200,000 entries (some 2*10^10 comparisons, tens of
  seconds), and 64 lines of one name fill the 64 MiB with about 13 million (some 8*10^13, days). `appendLine` has
  the same shape (`slices.Contains` of one list for each entry of the other). Neither loop reads `ctx`, so a
  cancelled or timed-out job keeps its core. The run also holds every parsed line and the folded state at 40 bytes
  per entry, about 1 GB beside the file at the bound, and the job charges nothing to the memory guard. `readTail`
  reads what was appended since the cursor without the 64 MiB check that `readAll` has (the engine's document bound
  is what holds it). rubygems.org's largest gems have a few thousand versions; the cost is the upstream's to choose.
- **Trigger condition:** The upstream of a RubyGems remote that is a member of a virtual repository, or that has
  delivery rules, serves a `versions` whose lines name one gem with very many distinct entries: a hostile or
  compromised mirror, or anyone on the path of an upstream over plain http. Any reader of `versions`, `names` or a
  specs file of the virtual repository (anonymous where it is public) starts the refresh and asks for the build.
- **Impact:** A job worker's core held for minutes to days by one stored document, past any deadline, and about
  1 GB of memory outside the guard; the build of that repository never finishes, and each further request asks for
  it again. Whether the queue hands the job to further workers while the first is still busy was not verified; if
  it does, every worker of the installation ends in the same loop.
- **Fix recommendation:** Fold in linear time and inside bounds. Keep, per gem, a map from version and platform to
  the entry's place and mark a removed one instead of rebuilding the slice; compact once at the end. Bound the
  entries of one name and of the whole file (for example 100,000 and 5,000,000) and leave a name past its bound out
  with a counted reason. Read `ctx` once per line in `versionsLines` and `Fold`. Use a set in `appendLine`. Sketch:
  `at := map[[2]string]int{}` per gem, `if i, ok := at[k]; ok { s.Versions[i].Removed = true }`.
- **Regression test:** Package `internal/formats/rubygems/index`, unit, milliseconds: `Fold` of 200 lines of 100
  distinct entries of one name with a counter in a test hook (or a benchmark-free bound on comparisons); assert the
  work stays linear in the entries and that the result equals the quadratic fold's on a small fixture. Package
  `internal/formats/rubygems`: `RunIndex` with a cancelled context returns the context's error.
- **Dependencies:** R-GEMS-016, R-GEMS-020, Q-GEMS-18, R-ARCH-028;
  [SR-044](#sr-044);
  the same class as [SR-042](#sr-042)

<a id="sr-046"></a>

### SR-046: RubyGems, Hex and Conan add a file to a version the target holds without the ownership decision

- **Severity / CWE:** Medium / CWE-862 (Missing Authorization)
- **Status:** Confirmed (whole path read; not executed)
- **Fixed:** 2026-12-23, by the change "copying or uploading a file into a package version that others own is refused, as
  publishing it is" (package SRF-OWN-1; R-AUTHZ-018, R-STOR-019, Q-STOR-861, Q-STOR-862, Q-ARCH-1565). The host asks the
  ownership after a format's copy hook whenever a file arrived (`copied`, `internal/formathost/copy.go`), for every format; a
  copy into a package that has versions and no owner needs `manage`; a copy with overwrite that would exchange a published
  file's provenance, metadata or attestations is refused with 409. The kit's check 27 fails a change that asks no claim. What
  stays is H-4810 (read, not run): a copy that adds only such a companion to a PyPI file or a gem the target holds stores it
  without naming it in that file's row; the plan's package SRF-COMPANION-1 takes it.
- **Module:** Formats added after the first commit
- **Location:** 
  - `internal/formats/rubygems/copy.go:164-173` (`joinCopied`: the branch of a version the target holds links the
    new files and returns; `Claim` stands only at `:177`, for a new version)
  - `internal/formats/rubygems/hooks.go:127-131` (`joinVersion`: the same early return in the commit of a push;
    the only ownership check of that push is the one before the transaction, `push.go:285`)
  - `internal/formats/hex/copy.go:49-61` (`OnItemsCopied`: `repeat` skips `storeCopied`, the only caller of
    `claimRelease`; `joinDocs` at `:61` asks nothing)
  - `internal/formats/hex/docs.go:174-207` (`commitDocs`, `joinDocs`: no `Claim` in the commit; the check is
    `CheckOwnership` at `:83`, before the transaction)
  - `internal/formats/conan/copy.go:319-329` and `:350` (`take` accepts new and changed files under `metadata/`
    of a revision the target holds; `publish` claims only when a revision is `fresh`)
  - Core, for the trace: `internal/items/copy.go:498` (the copy leaves ownership to the format's hook),
    `internal/files/copy.go:513-566` (the copy decides `deploy`, patterns, quota, `overwrite`; no ownership)
- **Description:** A copy of a version into a local repository (R-STOR-019) authorizes `deploy` on the target paths
  and leaves the package's ownership (R-AUTHZ-018) to the format's `OnItemsCopied`, "so that the format decides
  ownership and its auto claim as a publish does" (`items/copy.go:498`). Three formats of this module ask the
  ownership decision only when the copy creates a new version or revision. Where the target already holds the
  version and the copy brings a further file of it, the file is linked to the version with no `Claim`:
  - RubyGems: a `.gem` of another platform of a version the target holds (`joinCopied`, first branch).
  - Hex: the documentation tarball of a release the target holds with the same tarball (`repeat` is true).
  - Conan: files under `metadata/` of a recipe or package revision the target holds (`row.Held`, not `fresh`),
    `metadata/sign/pkgsign-signatures.json` included, which the screens read as "signed by".
  The formats VS Code extensions (`vsx/copy.go:45`) and CRAN (`cran/copy.go:60`) claim on every copy, also when
  the version exists; pub and Composer hold one file per version, so a repeat changes nothing there.
  The same early return stands in the commit of a RubyGems push (`joinVersion`) and of a Hex docs publish
  (`commitDocs`): there the decision was taken once before the transaction (`CheckOwnership`), so a change of the
  owners between that check and the commit is not seen, against R-AUTHZ-018 ("it runs in the writer's commit
  transaction ... under the writer's package row lock"). That part is a narrow race only.
- **Trigger condition:** A principal who holds `deploy` on a local repository with `packageOwnership: enforce` (the
  default of all three formats), is no owner of package X there, holds neither `manage` nor `content:bypass`, and
  can read any other local repository of the same format (their own suffices). The other repository holds X in
  the same version text with a file the target lacks: for RubyGems a gem of another platform, for Hex the same
  release tarball plus documentation, for Conan the same revision plus files under `metadata/`. The principal
  copies that version into the target. A direct push of the same file is refused with
  `package_owned_by_other_owner`; the copy is not.
- **Impact:** A file is published into a version of a package that others own. For RubyGems this is code that
  runs: `gem` and Bundler prefer the gem of the matching platform, so consumers of the owner's version on that
  platform install the non-owner's file. For Hex the documentation of another owner's release is added (or
  replaced, with `overwrite`). For Conan signature metadata, logs or other metadata are added to another
  owner's revision; a client plugin that verifies `metadata/sign/` then fails or sees a foreign signer. Ownership
  is the control that separates holders of overlapping `deploy` grants; it is bypassed for these writes.
- **Fix recommendation:** Ask the decision on every write of the copy and of the commit, as VSX and CRAN do:
  call `Claim(ctx, target, OwnershipWrite{Publish: true, FirstVersion: first})` before the held-version branch
  in `rubygems.joinCopied` and `rubygems.joinVersion`; call `pw.Claim(ctx, docsTarget, OwnershipWrite{})` in
  `hex.joinDocs` (covers the copy and `commitDocs`); in `conan.change.publish` claim whenever any item of the
  unit is not `Unchanged`, not only when a revision is `fresh`. Consider a check of the format kit (contract
  C-14) that copies a second file into a held version as a non-owner and expects 403.
- **Regression test:** Package `internal/formats/rubygems`, in-process host: the target holds `a 1.0` (platform
  ruby) owned by user A; user B with `deploy` copies a version `a 1.0` that holds `a-1.0-x86_64-linux.gem` from
  B's repository; expect 403 `package_owned_by_other_owner` and no new file row. The same shape in
  `internal/formats/hex` (copy that brings `docs/a-1.0.0.tar.gz` to a held release) and
  `internal/formats/conan` (copy that brings `metadata/sign/pkgsign-signatures.json` to a held revision).
- **Dependencies:** R-AUTHZ-018, Q-STOR-762, R-STOR-019, R-GEMS-013, R-HEX-013, R-HEX-014, R-CONAN-013,
  Q-CONAN-56. Not verified: whether a deploy through `/files/` of the same paths reaches the same hooks;
  whether the copy's unit can be cut to the one new file (the whole version was assumed).

<a id="sr-196"></a>

### SR-196: Conan recipe reader panics on a class-body line that holds no token

- **Severity / CWE:** Low / CWE-129
- **Status:** Confirmed by reading (lexer path and the unguarded index traced, the three callers and the panic
  containment read; not executed)
- **Fixed:** 2026-12-24, by the change "a Conan recipe with an empty continuation line uploads again, and a search with a very
  long character set costs no more than any other" (package SRL-CONANPARSE-1; R-CONAN-027, Q-CONAN-82). The lexer hands on only
  a line that holds a token, at both places, and a fuzz target holds that no input makes the reader panic. The regression test,
  written first, failed with the panic the finding names. By the builder's run the facts of the 4,139 recipes of the public
  recipe index are the same before and after, and none is refused; 90 s of fuzzing, 5.9 million inputs, found nothing. A panic
  of the reader is still not contained as "no facts", as decided: an unknown one would again be a `500`. Read and not run: the
  `500` over HTTP, and a remote that fetches the same recipe on every request. No run with a real client.
- **Module:** Formats added after the first commit
- **Location:** `internal/formats/conan/recipe/recipe.go:172` (`reader.classLine`),
  `internal/formats/conan/recipe/tokens.go:162` (`lexer.next`, the backslash case) and `:71` (`lex`),
  callers `internal/formats/conan/complete.go:115` (`checkNamed`), `internal/formats/conan/fill.go:221` (`hold`),
  `internal/formats/conan/fill.go:368` (`namedRead`) through `recipeFacts` of `internal/formats/conan/view.go:410`
- **Description:** `classLine` guards its first use of `l.toks[0]` with `len(l.toks) > 0` (line 169) and then reads
  `l.toks[0].text` unguarded three lines later. The lexer can hand it a logical line without tokens: a physical line
  inside the recipe's class that holds only indentation and a line-continuation backslash, followed by an empty line
  or the end of the file. `indentation` does not see the line as blank, `next` consumes the backslash and the newline
  without emitting a token, and the following newline (or the end of input) ends the logical line with `toks` empty.
  The index panics. The package's contract is the opposite: a recipe the reader cannot read gives no facts and never
  refuses an upload (Q-CONAN-41, R-CONAN-027). The panic is contained (`internal/httpserver/chain.go:227`,
  `internal/proxy/flight.go` `contained`), so the process survives, but the request answers 500 with a stack in the
  log, and for a remote nothing is recorded for the failure, so every later request fetches the file from the upstream
  and panics again.
- **Trigger condition:** A user with deploy on a local Conan repository uploads a `conanfile.py` of that shape (the
  upload that completes the recipe revision fails), or the upstream of a Conan remote holds one (every fetch of that
  recipe's `conanfile.py`, started by any reader, anonymous on a public remote, fails the same way).
- **Impact:** A recipe revision that can never be completed or proxied, reported as an internal error instead of a
  recipe without facts; a logged stack and a repeated upstream fetch per request. No memory corruption and no crash of
  the process.
- **Fix recommendation:** Return early for an empty line, in `reader.line` or at the top of `classLine`:
  `if len(l.toks) == 0 { return }`. Better still, do not emit a logical line without tokens in `lex`. As a second
  line, let `recipeFacts` run `recipe.Read` under `panics.Contain` and treat a panic as "no facts", which is what
  Q-CONAN-41 promises for a reader that fails.
- **Regression test:** Package `internal/formats/conan/recipe`, unit, microseconds: `Read` of a class deriving from
  `ConanFile` whose body holds a line of spaces and one backslash before an empty line, and the same at the end of the
  file; assert no panic and facts without error. A fuzz target over `Read` with the seed corpus of the existing tests
  would have found it.
- **Dependencies:** Q-CONAN-41, R-CONAN-027, R-ARCH-028; none among the findings

<a id="sr-197"></a>

### SR-197: Conan search bounds the pattern's token count but not the size of a character set

- **Severity / CWE:** Low / CWE-407
- **Status:** Confirmed by reading (compile, match and the row scan traced); the cost figures are derived from the
  loop bounds and were not measured
- **Fixed:** 2026-12-24, by the same change as SR-196 (package SRL-CONANPARSE-1; R-CONAN-003, Q-CONAN-83). A set is compiled
  once into a table of 128 bits, so a search costs the same for each reference however long a set is; no pattern is refused, and
  no bound was added. The builder measured once: a set of 60,000 characters against a reference of 200 characters went from 14
  ms to 4 µs. Two more points of the same function are fixed with it: compiling was not linear in the query (60,000 times `[`
  took 0.9 s, now 9 ms), and a pattern whose dropped range leaves `!-` at a set's start panicked. 217,793 random sets answer as
  Python's `fnmatch` does, but for the dotted and the dotless form of `i`, which no reference can hold (Q-CONAN-83).
- **Module:** Formats added after the first commit
- **Location:** `internal/formats/conan/refs/pattern.go:42` (`CompilePattern`, `p.never = fixed > MaxLength` at `:66`),
  `:73` (`bracket`), `:125` (`classOf`), `:276` (`token.in`), `Pattern.one`, `Pattern.matches`, `Pattern.Match`;
  `internal/formats/conan/search.go:29` (`handleSearch`) and `searchRows`; `internal/formats/conan/query.go:61`
  (`askUpstream`)
- **Description:** The search's `q` is compiled into tokens and refused as matching nothing when it has more than
  200 fixed tokens (`refs.MaxLength`). A `[...]` set counts as one token whatever it holds: `classOf` copies every
  character of the set into `token.runes`, and `token.in` scans them linearly, a second time per case fold because
  `ignorecase` is on unless the caller turns it off. The only bound on the set is the request line
  (`server.max_header_bytes`, default 64 KiB). `matches` backtracks to the last `*`, so a set after a `*` is evaluated
  once per character of the reference, and `Match` tries up to seven prefixes of it. A pattern that starts with a
  wildcard makes `searchRows` page over every reference of the repository; only the number of hits is bounded
  (`maxReferences`), not the rows scanned, and the context is looked at once per page of 2,000. The same matcher runs
  over a remote's stored rows, the upstream's answer and every member of a virtual repository. Estimated cost: about
  query bytes times reference length times two comparisons per prefix, some milliseconds per reference, so tens of
  seconds of one core for one request against a repository of ten thousand references, against microseconds per
  reference for an ordinary pattern.
- **Trigger condition:** Any caller with read on a Conan repository, anonymous where the repository is public, sends
  a search whose pattern holds a wildcard and one or more very large sets. No deploy right is needed; the cost grows
  with the number of references the repository holds.
- **Impact:** CPU of the replica held for the length of the scan by a single cheap request, repeatable in parallel up
  to the in-flight limit; searches and other requests of the replica slow down. No data is exposed.
- **Fix recommendation:** Refuse a pattern longer than a small multiple of `refs.MaxLength` characters before
  compiling (a reference has at most 200 characters, so a longer pattern without sets matches nothing anyway), count a
  set's members into the bound, and compile a set into sorted ranges or a bitmap for ASCII with a map for the rest.
  Check `ctx` per row batch inside `searchRows`. Sketch: `if utf8.RuneCountInString(q) > 4*MaxLength { p.never = true;
  return p }`.
- **Regression test:** Package `internal/formats/conan/refs`, unit, microseconds: a pattern of `*` plus one set of
  10,000 characters compiles to a pattern whose `Names()` range is empty and whose `Match` is false; a set within the
  bound still matches as fnmatch does.
- **Dependencies:** Q-CONAN-18 (bounds the hits only); none among the findings

<a id="sr-198"></a>

### SR-198: A RubyGems full name with two readings is decided on a gem the file may not belong to

- **Severity / CWE:** Low / CWE-436
- **Status:** Suspicion (verified: `ParseFull` returns two readings for one path, both map to one storage path, the
  route and `Classify` take the longest name, `gemReading` takes the first reading whose gem name the repository
  holds; not verified: that the push accepts a platform that begins with a version-like part end to end, how the core
  uses `Classify().Package` for the generic file routes and delivery rules, and what the item store answers when a
  second gem's file lands on an occupied path)
- **Fixed:** 2026-12-24, by the change "a rule on a gem now holds for each of its files, also for a platform that ends in a
  number" (package SRL-GEMNAMES-1; R-GEMS-002, R-GEMS-003, Q-GEMS-60). A file name has one reading, the shortest valid name
  whose rest is a version and a platform that starts with a letter, and rules, permissions, rows and indexes all use it. A gem
  whose own name does not read back is refused: 422 `rubygems_invalid_name` at an upload, 502 at a remote's fill. Measured by
  the builder on rubygems.org's `versions` of 2026-12-24: 1,893,232 files, each valid one reads back; 10,845 files of 295 gems
  have two readings, and the old rule read all of them wrongly. What stays: H-4973, a gem whose name ends in a version and a
  platform is neither stored nor proxied, and H-4974, 1,956 files that a remote cannot fetch (so before the fix too): some spell
  their platform the old way, and 489 are named by their content address, as current gems are. SRF-GEMPLATFORM-1, landed since,
  serves all but 64 of them (H-4974, rewritten).
- **Module:** Formats added after the first commit
- **Location:** `internal/formats/rubygems/names/names.go:83` (`ParseFull`), `internal/formats/rubygems/routes.go:83`
  (`matchFull`, `fs[0]` at `:93`), `:202` (`Classify`, `fs[0]` at `:207`, `:211`, `:215`),
  `internal/formats/rubygems/handlers_local.go:15` (`handleGem`) and `:46` (`gemReading`),
  `internal/formats/rubygems/handlers_remote.go:248` (`handleRemoteFile`), `internal/formats/rubygems/spec.go:51`
  (`heldFile`), `internal/formats/rubygems/push.go` (`publish`)
- **Description:** A gem's name and its platform may both hold `-`, so `<name>-<version>-<platform>` can read two
  ways; the code's own example is `a-1.0-1.0-java`: gem `a-1.0`, version `1.0`, platform `java`, or gem `a`, version
  `1.0`, platform `1.0-java`. Both readings are one path, `gems/a-1.0-1.0-java.gem`. A push stores the file under the
  name its specification states and authorizes deploy on that name. A read does not go back to the stored row of the
  path: the route's package parameter and `Classify` are the longest name, and `gemReading` picks the first reading
  whose gem name exists in the repository, not the gem the file belongs to. Where a repository holds both `a` and
  `a-1.0`, the fine-grained read decision (and whatever the core derives from `Classify`, such as delivery rules and
  the generic file routes) for a file of `a` is made on package `a-1.0`. The spec's gap list does not name this.
- **Trigger condition:** A repository with package-scoped permissions that holds two gems whose names differ by a
  version-like suffix, and a publisher with deploy on one of them who pushes a version whose platform string begins
  with a version-like part. A reader of the other gem then reads that file on the other gem's permission; the same
  publisher can also occupy the path a later file of the other gem would take.
- **Impact:** A package-level read or delivery decision made for the wrong package inside one repository, and a
  blocked file path for another gem. The publisher of the file has to choose the odd platform, so a third party cannot
  turn it against files it did not publish; repository-level access is not affected.
- **Fix recommendation:** Refuse at push a specification whose full name has more than one reading
  (`len(names.ParseFull(full)) > 1`), which RubyGems.org's own file names never have in practice, and decide a read by
  the stored file's row (gem ID of the path) instead of by the name parsed out of the path.
- **Regression test:** Package `internal/formats/rubygems`, unit with the in-memory host, milliseconds: a push of
  gem `a` with version `1.0` and a platform that reads as `1.0-java` is refused with 422; and with both gems held, a
  read of the ambiguous path authorizes on the gem the file's row names.
- **Dependencies:** R-GEMS-002, R-GEMS-010; none among the findings

<a id="sr-199"></a>

### SR-199: VS Code extension REST search and query panic on an offset near the largest integer

- **Severity / CWE:** Low / CWE-190
- **Status:** Confirmed by reading (parameter check, the addition and the slice expression traced for both routes, the
  panic containment read; not executed)
- **Fixed:** 2026-12-23, by the change "a VS Code extension search or query with a huge offset answers 400 instead of an
  internal error" (package SRF-VSX-1; R-VSX-010, Q-VSX-119): an offset above 2,147,483,647 answers 400 in the words the size
  has, for the search and for the query. One within the bound and past the end is an empty page with the total.
- **Module:** Formats added after the first commit
- **Location:** `internal/formats/vsx/localsearch.go:153` (`localSearch.page`), reached from
  `internal/formats/vsx/localsearch.go:194` (`answerLocalSearch`) and `internal/formats/vsx/virtualsearch.go:83`
  (`virtualSearch`); `internal/formats/vsx/restquery.go:296` (`answerQuery`); the check that lets the value in:
  `internal/formats/vsx/restsearch.go:77` and `internal/formats/vsx/restquery.go:184`
  (`bounded(q, "offset", 0, -1)`), `internal/formats/vsx/restquery.go:239` (`bounded`)
- **Description:** `offset` of `GET api/-/search`, `GET api/-/query` and `GET api/v2/-/query` is held to "a number of
  at least 0" and to no upper bound. Both pagers then cut their page with
  `xs[min(offset, len(xs)):min(offset+size, len(xs))]`. With an offset within `size` of the largest `int`, the sum
  wraps to a negative number, `min` returns it, and the slice expression panics with a negative upper index, also
  when the list is empty. The gallery's query is not affected: its page number is held to 31 bits and its size to
  100. The panic is contained by the request chain (`internal/httpserver/chain.go:227`), so the process survives; the
  request answers 500 and the log gets a stack per request.
- **Trigger condition:** Any caller who may read a local or a virtual VS Code extension repository, anonymous where it
  is public, with one query parameter. The search needs nothing else; the query needs one extension the caller can
  read, on any class.
- **Impact:** An internal error instead of the empty page Open VSX answers, and a stack trace in the log per request:
  log noise an attacker can produce at will, and a false alarm for whoever watches panics. No data is exposed.
- **Fix recommendation:** Clamp before adding, in one helper both pagers use:
  `func window(offset, size, n int) (lo, hi int) { lo = min(max(offset, 0), n);`
  `return lo, lo + min(max(size, 0), n-lo) }`.
  Holding `offset` to a bound in `bounded` (for example 2^31-1, as the gallery's page number is) is a second line.
- **Regression test:** Package `internal/formats/vsx`, unit, microseconds: `localSearch{offset: math.MaxInt, size: 18}`
  with no hits and with three hits returns an empty page and the total, without a panic; the same for the query's
  page with `size` 1000.
- **Dependencies:** R-VSX-010, Q-VSX-55, R-ARCH-028; none among the findings

<a id="sr-200"></a>

### SR-200: Hex remote charges the memory guard by the compressed size of a registry file

- **Severity / CWE:** Low / CWE-770
- **Status:** Confirmed by reading for the charge and the order of the steps (charge, gunzip to the bound, then the
  signature); the bytes a decoded file holds at the bounds are an estimate, not measured
- **Fixed:** 2026-12-24, by the change "a Hex remote counts a package list against the replica's memory by what it unpacks to,
  not by its compressed size" (package SRL-HEXMEM-1; R-HEX-016, R-ARCH-005, Q-HEX-170). Every read of a registry file charges
  the file, what it unpacks to before that grows, and what is decoded of it, before any signature is checked; a replica without
  room answers `503`. Its builder measured the charge against what a decoded package keeps: no shape it made kept more than its
  charge.
- **Module:** Formats added after the first commit
- **Location:** `internal/formats/hex/remote.go:275` (`decodeCost`), `:241` (`remoteAdapter.PrepareFill`);
  `internal/formats/hex/mirror.go:124` and `:166`, `internal/formats/hex/catalogue.go:117`,
  `internal/formats/hex/probe_hint.go:177` (the same charge); `internal/formats/hex/registry/registry.go:99`
  (`Gunzip`) and `:39` (`DefaultLimits`: 16 MiB, 2,000,000 fields), `internal/formats/hex/registry/signed.go:159`
  (`OpenRSA`), `internal/formats/hex/registry/keylists.go:426` (`KeyLists.Open`)
- **Description:** Before a fetched `packages/<name>` or `names` is read, the work-memory guard is charged
  `min(64*size, 48 MiB)`, where `size` is the file as it came, gzipped. The reader's bound does not depend on that
  size: `Gunzip` inflates up to 16 MiB with plain `gzip.NewReader` and `io.ReadAll`, and it does so before any
  signature is checked (`OpenRSA` and `KeyLists.Open` both gunzip first). A gzip stream of about 16 KiB inflates to
  the bound, so an unsigned file makes one read hold 16 MiB (more while `ReadAll` grows its buffer) against a charge
  of about 1 MiB. A file that is validly signed is decoded next, up to 2,000,000 fields into `Release`,
  `Dependency` and `Advisory` values and then into rows, several times the 16 MiB again, against the same charge,
  which is capped at 48 MiB whatever is decoded. The engine collapses fetches of one path, but every package name
  is a path of its own. This is the shape of round 1's finding
[SR-041](#sr-041)
  with smaller numbers.
- **Trigger condition:** The upstream of a Hex remote answers small, highly compressed registry files: anyone on the
  path of an upstream configured over plain http for the 16 MiB case (no key needed), the upstream's own operator or
  whoever holds its signing key for the decoded case. Any caller who may read the remote, anonymous where it is
  public, starts the reads by asking for packages that are not stored yet, one path per name.
- **Impact:** Memory of the replica used outside the guard that exists to bound it: parallel requests times 16 MiB
  and more each where the guard counted about 1 MiB each. With a signing upstream the factor is larger. An
  out-of-memory kill needs many parallel names; the in-flight limit is the only bound left.
- **Fix recommendation:** Charge what the reader may hold: `func decodeCost(int64) int64 { l :=
  registry.DefaultLimits(); return 2*l.Bytes + int64(l.Values)*valueBytes }` (or charge `2*l.Bytes` first and the
  decoded part once the signature holds and the field count is known). 16 MiB per read is small enough to charge
  flat.
- **Regression test:** Package `internal/formats/hex`, unit, milliseconds: a gzip stream of under 32 KiB that
  inflates to the bound, `PrepareFill` under a recording `workmem` charger; assert the charge is at least the
  inflated size, and that a guard with less room than that refuses the read before it inflates.
- **Dependencies:** Q-HEX-46, R-HEX-016, R-ARCH-028; shares its fix pattern with
[SR-041](#sr-041)

<a id="sr-201"></a>

### SR-201: RubyGems takes original_platform from the specification unchecked and writes it into the specs files

- **Severity / CWE:** Low / CWE-20
- **Status:** Suspicion (verified: the field is read after the platform's check, held to 64 bytes and to nothing
  else, stored, and written as the platform of the version's tuple in `specs.4.8.gz`, `latest_specs.4.8.gz`,
  `prerelease_specs.4.8.gz` and into the `.rz`; not verified: what a current `gem` does with a tuple whose platform
  is not the file's, and my reading that `Gem::Specification#yaml_initialize` overwrites `original_platform` with
  the platform and that rubygems.org holds the platform it lists to its name pattern, both from memory)
- **Fixed:** 2026-12-24, by the change "gem fetch finds a gem that was built for a platform RubyGems has renamed since" (package
  SRL-GEMNAMES-1; R-GEMS-004, R-GEMS-006, Q-GEMS-61). The specs files name the platform a file is served at. The original
  platform is kept for the `.rz` alone, and only where RubyGems maps it to the gem's platform; no gem is refused for it. The
  column is gone (migration 00353). Run by the builder with `gem` 4.0.16: `gem fetch` of a gem listed under `i686-linux` failed
  before and downloads now.
- **Module:** Formats added after the first commit
- **Location:** `internal/formats/rubygems/gemfile/yaml.go:276` (`readPlatform`, the member read at `:297`, the only
  check at `:304`), `:172` (`str`, which also takes `!binary`); `internal/formats/rubygems/hooks.go:88` and
  `internal/formats/rubygems/hooks_remote.go:115` (stored), `internal/formats/rubygems/specs.go:54` (`specsTuples`),
  `internal/formats/rubygems/marshal/marshal.go:327`; `internal/meta/postgres/migrations/00313_rubygems.sql:32`
- **Description:** A gem's platform is read, mapped and held to `gemver.ParsePlatform` (ASCII letters, digits, `.`,
  `_`, `-`, the form RubyGems writes). The specification's member `original_platform` is then read on its own and
  replaces the original platform; it need not be the platform, and its only rule is a length of 64 bytes (the
  column's check is the same). The page says the opposite ("the platform as written is the original platform",
  R-GEMS-004). The specs files name each file by that value, and a client builds the name of the `.rz` and of the
  `.gem` it asks for from the tuple. So a publisher can make the index list its version under a platform the stored
  file does not have (a pure gem listed as a platform's, or the reverse), or under bytes that are no platform at
  all (a slash, a space, a control character, any bytes through `!binary`). The compact index is not affected: it
  writes the checked platform.
- **Trigger condition:** A user with deploy on a local RubyGems repository pushes a `.gem` whose `metadata.gz` holds
  an `original_platform` of its choice; or the upstream of a remote serves one. Readers of the specs files (`gem`,
  not Bundler's compact index) receive the tuple.
- **Impact:** Limited to the publisher's own gem as far as verified: a version that `gem` cannot resolve from the
  specs files, or that it files under another platform than the one stored. Whether a client can be led further by
  a tuple with path characters was not verified; RubyGems' own cache path uses the file's base name.
- **Fix recommendation:** Do what the page says: set `OriginalPlatform` from the platform as written and ignore the
  member, or accept the member only when `gemver.NewPlatform(member).String()` (or the legacy mapping) equals the
  checked platform. Either way hold it to `platformRule`'s characters.
- **Regression test:** Package `internal/formats/rubygems/gemfile`, unit, microseconds: a specification with
  `platform: ruby` and `original_platform: x86_64-linux` is refused (or reads with `OriginalPlatform == "ruby"`), and
  one whose `original_platform` holds a slash is refused with `rubygems_invalid_platform`.
- **Dependencies:** R-GEMS-004, R-GEMS-006; the same file names from the other side:
  [SR-198](#sr-198)

<a id="sr-202"></a>

### SR-202: RubyGems remote stores a .gem its reader refused and no checksum held, with no row and no mark

- **Severity / CWE:** Low / CWE-354 (Improper Validation of Integrity Check Value)
- **Status:** Confirmed (by reading)
- **Fixed:** 2026-12-24, by the change "a gem that a remote stored without being able to read it says so in its properties"
  (package SRL-GEMNAMES-1; R-GEMS-017, Q-GEMS-42 amended, H-4239 amended). A `.gem` the reader refuses carries the property
  `gem.unread` with the reader's code, and `gem.unchecked` beside it where no checksum held it. Run by the builder on the real
  engine and PostgreSQL: an unreadable gem that matched its checksum got `gem.unread` alone.
- **Module:** Formats added after the first commit
- **Location:** 
  - `internal/formats/rubygems/hooks_remote.go:59` (`InspectFill`: every `Unprocessable` refusal of the gem
    reader returns `nil, nil`)
  - `internal/formats/rubygems/hooks_remote.go:81` (`commitFill`: `c.Inspection == nil` returns before the row,
    the version and `gem.unchecked` at `:120`)
  - `internal/formats/rubygems/remote.go` (`BeforeArtifact`: announces no digest where the gem has no info file
    or its line names no checksum)
  - `internal/formathost/remote.go:700` (a nil inspection stores the file with no payload)
- **Description:** Q-GEMS-42 decides two things separately: a `.gem` without a checksum line is filled unchecked
  and carries `gem.unchecked`; a `.gem` Quader's reader refuses is stored without a row "while the checksum held
  it". The code does not tie the second to the first. When the reader refuses the file and the engine held it to
  no digest, the file is stored and served, and `commitFill` returns before it writes anything: no package or
  version row, no `gem.unchecked`, no property that says it was not read. R-GEMS-017 says the property "is
  absent exactly when the engine held this fill to a SHA-256"; here it is absent on a file held to nothing.
  The check of the path against the specification (502 `upstream_package_mismatch`) did not run either, since
  the specification was not read. The pub remote handles the same case with both marks (`pub.unread` and
  `pub.unchecked`, `internal/formats/pub/fill.go:157-167`).
- **Trigger condition:** A RubyGems remote whose upstream serves no compact index entry with a checksum for the
  file (a static gem server, a hostile or compromised mirror, an upstream over plain http), and bytes at
  `gems/<full>.gem` that the strict reader refuses (R-GEMS-004), for example an inner checksum that does not
  match or a bound passed. Any reader of the remote requests the file once.
- **Impact:** Bytes held to nothing and read by nothing are stored for good and served to every later reader as
  the gem of that name. Nothing in Quader shows it: no version in the screens, in cleanup, in the scanner's
  inventory, and no mark an administrator could search for. A client's reader, which is more lenient than
  Quader's, may still install it. H-4239 documents the unchecked fill but states that it carries the mark.
- **Fix recommendation:** In `InspectFill`, return an `Inspection` with a payload that says "unread" instead of
  nil, and let `commitFill` set `gem.unread` and, where `heldToLine` is false, `gem.unchecked` on the item, as
  the pub remote does. Stricter and simpler: refuse (502, not stored) a file that is both unread and unchecked,
  since Q-GEMS-42's reason for storing an unread gem is that its checksum held it.
- **Regression test:** Package `internal/formats/rubygems` (unit, with the kit's remote stub): a fill of a file
  the reader refuses with `CommitEvent.Verified` empty is refused, or leaves an item with `gem.unchecked` and
  `gem.unread`; the same file with a verified SHA-256 is stored without `gem.unchecked`.
- **Dependencies:** Q-GEMS-42, Q-GEMS-55, R-GEMS-017, H-4239, Q-ARCH-1381.

<a id="sr-203"></a>

### SR-203: CRAN virtual merges its members' indexes into one matrix with no bound on its cells and no memory charge

- **Severity / CWE:** Low / CWE-770 (Allocation of Resources Without Limits or Throttling)
- **Status:** Confirmed (by reading; the figures are derived, not measured)
- **Fixed:** 2026-12-24, with SR-041, by the change "a CRAN repository reads its upstream's archive list piece by piece, and
  what it reads counts against the memory" (package SRF-CRAN-1; R-CRAN-020, Q-CRAN-123): only `PACKAGES.rds` builds the matrix,
  after the members' union is held to 256 field names and 8,000,000 cells and charged. Past a bound that form answers 502
  `upstream_item_too_large`; `PACKAGES` and `PACKAGES.gz` stay complete. Run by the builder: R 4.6.2 asks `PACKAGES.gz` next and
  lists the packages. What renv 1.3.1 does was read, not run. The manual does not name this 502 yet (SRF-CRANMANUAL-1).
- **Module:** Formats added after the first commit
- **Location:** 
  - `internal/formats/cran/served.go:226-249` (`recordsIndex`: one row of `len(cols)` cells per record, the
    columns the union of every record's field names)
  - `internal/formats/cran/virtual.go:122-135` (`mergedIndex` hands the records of all members to it)
  - `internal/formats/cran/virtual_serve.go:318-358` (`indexPart`: each remote member's part is itself built by
    `servedIndex` or `storedIndex`, a full matrix, before the merge), `:396-406`
  - `internal/formats/cran/upstream.go:38-51` (the bounds of one upstream document: 200,000 entries, 256 field
    names, 8,000,000 cells)
  - `internal/formats/cran/rds/write.go` (`Matrix.Value` copies the cells once more for `PACKAGES.rds`)
- **Description:** Q-CRAN-68 bounds one upstream index by its cells (entries times distinct field names),
  because the served index is a matrix with one column per field name. The bound is checked per upstream
  document. A virtual repository merges the entries of all its members into one index whose columns are the
  union of all members' field names and whose rows are the sum of their entries; `recordsIndex` allocates
  every cell (a 24-byte `rds.String`) for every form of the index, `PACKAGES` and `PACKAGES.gz` included, and
  no `workmem.Charge` stands on the path (the charges at `served.go:293` and `virtual_serve.go:387` are the
  archive's). Two members, each within its own bound but shaped differently (many entries with few fields;
  few entries with 256 distinct field names), give about 231,000 rows by about 300 columns: about 68 million
  cells, near 1.6 GB, and the same again in `Matrix.Value` for the `.rds` form. Three members reach about
  3.5 GB. Each remote member's part is also materialized as a matrix of its own before the merge (up to
  192 MB each, uncharged). A caller whose read depends on the name gets no cached rendition, so each such
  request renders again.
- **Trigger condition:** A CRAN virtual repository with two or more remote members whose upstreams serve crafted
  indexes (hostile or compromised mirrors, or upstreams over plain http with an attacker on the path); then any
  reader of `src/contrib/PACKAGES*` of the virtual. Setting up the remotes needs an administrator or a
  repository manager; the upstream's content does not.
- **Impact:** Memory of the replica outside the memory guard, in gigabytes per render, repeated per request for
  callers under a name-dependent read; the process can be killed by the container's limit, which ends every
  request of that replica.
- **Fix recommendation:** Hold the merged index to `indexLimits.fields` and `indexLimits.cells` in
  `mergedIndex` (drop non-standard columns past the bound, or refuse with 502 naming the member), charge
  `rows * cols * 24` to `workmem` before `recordsIndex` allocates, and build `cells` only for the `.rds` form
  (the DCF forms can be written from the records).
- **Regression test:** Package `internal/formats/cran` (unit): two parts under test bounds whose union passes
  the cells bound; `mergedIndex` refuses or trims, and a fake `workmem` records the charge.
- **Dependencies:** Q-CRAN-68, R-CRAN-020, Q-CRAN-6; same class as
  [SR-041](#sr-041).

<a id="sr-304"></a>

### SR-304: RubyGems remote serves a versions line it cannot read unfiltered to a caller whose view hides versions

- **Severity / CWE:** Info / CWE-636
- **Status:** Confirmed by reading for the pass-through (`viewLine` returns the line as it came when the parser
  refuses it); not verified: which of the refused forms Bundler still reads as versions (from memory it splits at
  "," and "-" and does not refuse an empty version)
- **Fixed:** 2026-12-23, with SR-044, by the change "the index of a virtual RubyGems repository keeps being built however many
  versions an upstream lists for a gem" (package SRF-GEMSIDX-1): a line that does not parse is no longer sent to a caller with
  hidden versions.
- **Module:** Formats added after the first commit
- **Location:** `internal/formats/rubygems/handlers_remote.go:275` (`viewLine`, the return at `:278`), `:194`
  (`serveFiltered`); `internal/formats/rubygems/index/index.go:102` (`ParseVersionsLine`, the refusals at `:108` and
  `:120`)
- **Description:** For a caller whose endpoint exposes only some versions, `serveFiltered` rewrites each line of a
  remote's `versions` without the versions the view hides. A line `ParseVersionsLine` refuses (an empty version
  between two commas or after a "-", an empty second field) is written out as the upstream sent it, with every
  version it names. The filter fails open on input the upstream chooses. The name-level filter ran before it, and
  the `.gem` and the `.rz` decide the version again (`handleRemoteFile`), so a hidden version is listed but its
  file is not served. Whether `info/<name>` leaves the version's line out was not read (`info.go`, `held.go`).
- **Trigger condition:** The upstream of a RubyGems remote without delivery rules writes such a line; a caller
  reads `versions` through an endpoint with exposure rules on versions.
- **Impact:** The caller learns that the upstream has a version the endpoint hides, which the upstream publishes
  anyway, and a resolver may pick a version whose file then answers 403 or 404. No file is exposed.
- **Fix recommendation:** Fail closed: `if err != nil { return nil, false }` in `viewLine`, as `versionsLines` of
  the build already leaves out a line it cannot read.
- **Regression test:** Package `internal/formats/rubygems`, unit, microseconds: `viewLine` of a line with an empty
  version under a view that hides one of its versions returns `ok == false`.
- **Dependencies:** R-GEMS-026, Q-GEMS-43; none among the findings

## Documented gaps the review met again

Gaps the project has already written down (an `H-` id, a decision), met again in the code. They are not findings.

| Documented as | What | Severity | Where |
|---|---|---|---|
| H-4500 (`docs/spec/formats/cran.md`) | a read of an upstream `archive.rds` holds the whole value, some 700 MB at the bounds | Low | `internal/formats/cran/rds/read.go:33`, `internal/formats/cran/upstream.go:329` |
| H-4559 (`docs/spec/formats/cran.md`) | a remote's file the index does not list is stored unchecked | Low | `internal/formats/cran/remote.go` |
| H-4511 (`docs/spec/formats/vsx.md`; closed by GAP-35 on 2026-12-26) | Open VSX's verification key is fetched from the upstream it vouches for | Low | `internal/formats/vsx/fill.go:255`, `internal/formats/vsx/signatures.go` |
| H-4520 (`docs/spec/formats/vsx.md`; closed by GAP-35 on 2026-12-26) | a VSX remote follows an upstream's redirect to any host | Low | `internal/formats/vsx/remote.go` |
| H-4684, H-4685 (`docs/spec/formats/vsx.md`) | ovsx sends its token in the URL | Low | `internal/formats/vsx/routes.go` |
| H-4446, H-4432 (`docs/spec/formats/vsx.md`) | a local `.vsix` carries no registry signature; editors check none | Info | `internal/formats/vsx/checks.go:180` |
| H-4233 (`docs/spec/formats/rubygems.md`) | a gem's signing certificate is shown, not judged | Info | `internal/formats/rubygems/signatures.go` |
| H-4239 (`docs/spec/formats/rubygems.md`) | a `.gem` of a gem server without a compact index is stored unchecked | Low | `internal/formats/rubygems/hooks_remote.go` |
| H-4349 (`docs/spec/formats/conan.md`) | Quader verifies no Conan package signature | Info | `internal/formats/conan/pkgsign/pkgsign.go` |
| H-4340 (`docs/spec/formats/conan.md`) | a recipe revision in scm mode is taken as written | Low | `internal/formats/conan/complete.go` |
| H-4343 (`docs/spec/formats/conan.md`) | an unfinished upload keeps its files | Low | `internal/formats/conan/upload.go` |
| H-4210 (`docs/spec/formats/composer.md`) | a remote's archive from a version-control host is checked against nothing its publisher stated | Low | `internal/formats/composer/remote.go` |
| Q-COMPOSER-21 (`docs/spec/formats/composer.md`) | the only checksum Composer reads of a dist is SHA-1 | Info | `internal/formats/composer/dist.go`, `internal/formats/composer/hooks_remote.go` |
| H-4355, H-4391 (`docs/spec/formats/conan.md`) | a Conan archive past the pass's bounds is refused on a local and stored unchecked on a remote | Low | `internal/formats/conan/archive/archive.go:43`, `internal/formats/conan/fill.go:230` |
| H-4463 (`docs/spec/formats/hex.md`) | Quader's own registry files carry no freshness; a one-key repository's file can be replayed where TLS does not hold | Low | `internal/formats/hex/registry/signed.go:146` |
| R-PUB-015 (`docs/spec/formats/pub.md:588`) | a version whose upstream listing names no `archive_sha256` is fetched unchecked | Low | `internal/formats/pub/remote.go` (`BeforeArtifact`), `internal/formats/pub/rewrite.go` |
| Q-GEMS-42, H-4239 (`docs/spec/formats/rubygems.md`) | a `.gem` whose info line names no checksum, or whose gem has no info file, is filled unchecked | Low | `internal/formats/rubygems/remote.go` (`BeforeArtifact`) |
| H-4440 (`docs/spec/formats/vsx.md`) | a remote's search is its upstream's: a caller who may not fill the remote finds nothing | Low | `internal/formats/vsx/restsearch.go`, `internal/formats/vsx/virtualsearch.go` |
| H-4637 (`docs/spec/formats/vsx.md`) | a search of a local reads every extension it finds | Low | `internal/formats/vsx/localsearch.go` |
| Q-CONAN-46 (`docs/spec/formats/conan.md`) | a binary search holds up to 32 MiB of `conaninfo.txt` and its JSON per request; the bound is the decision, the request makes no charge to the memory guard | Low | `internal/formats/conan/answers.go` (`handleBinaries`) |
| Q-VSX-36, Q-VSX-9 (`docs/spec/formats/vsx.md:1869`) | one gallery query may make a remote read about a thousand documents upstream per filter, ten filters per body, eight at a time | Low | `internal/formats/vsx/gallery.go:113`, `:397` |
| H-4539 (`docs/spec/formats/vsx.md`) | a UUID a repository has not read is asked upstream, one request per UUID of a lookup | Low | `internal/formats/vsx/gallery.go:163` |
| H-4440 (`docs/spec/formats/vsx.md`) | a remote's search is passed to its upstream and kept nowhere | Low | `internal/formats/vsx/gallery.go:215` |
| H-4281 (`docs/spec/formats/rubygems.md`) | a virtual's `info` can come from another member than the build's `versions` line | Low | `internal/formats/rubygems/virtual.go:126` |
| H-4236, H-4231 (`docs/spec/formats/rubygems.md`) | a request is served the build before a change; the first request waits up to 8 s | Low | `internal/formats/rubygems/handlers_built.go:184` |
| H-4238 (`docs/spec/formats/rubygems.md`) | a caller with hidden names is served `versions` whole, without validators, on every run | Low | `internal/formats/rubygems/handlers_built.go:256`, `internal/formats/rubygems/handlers_remote.go:194` |
| H-4559 (`docs/spec/formats/cran.md`) | a CRAN remote's file no index entry lists is fetched from the path asked or from `Archive/` and stored unchecked | Low | `internal/formats/cran/remote.go:270` |
| H-4211, H-4220 (`docs/spec/formats/composer.md`) | an upstream entry without a dist, or with a dist other than zip or tar, is left out | Info | `internal/formats/composer/rewrite.go:94` |
| Q-GEMS-42, H-4239 (`docs/spec/formats/rubygems.md`) | A `.gem` without a checksum line is filled held to nothing but the upstream's TLS, with `gem.unchecked`; an unread gem is stored without a row | Low | `internal/formats/rubygems/hooks_remote.go` |
| Q-CONAN-49, H-4391 (`docs/spec/formats/conan.md`) | An archive past the check's bounds or deadline is stored with a mark instead of being refused | Low | `internal/formats/conan/fill.go:174,186` |
| H-4340 (`docs/spec/formats/conan.md`) | A recipe revision of scm mode is taken as the client or upstream writes it | Low | `internal/formats/conan/fill.go` (readManifest) |
| Q-VSX-61 (`docs/spec/formats/vsx.md`) | The minimum release age counts from the upstream's own timestamp; a stored .vsix stays served | Low | `internal/formats/vsx/releaseage.go` |
| Q-CRAN-68 (`docs/spec/formats/cran.md`) | One remote's index of up to 8,000,000 cells is rendered; the bound is per upstream document | Low | `internal/formats/cran/upstream.go:38-51` |
| Q-PUB-41, Q-PUB-44 (`docs/spec/formats/pub.md`) | An archive Quader does not read is stored with `pub.unread` and the listing's facts | Info | `internal/formats/pub/fill.go:83-86` |

## Checked and found sound

| Defence | Where |
|---|---|
| Every Metadata, Download, Computed and Volatile route gets `nosniff`, a sandbox CSP and CORP from the dispatcher, so an extension's web resource served by its extension's type cannot run in the UI's origin (R-ARCH-007) | `docs/spec/architecture.md:1380`, `internal/formats/vsx/assets.go` |
| Push authorizes deploy on the specification's name before the commit, then ownership and the shadow check; the body's parts are counted and bounded (one gem, attestations of at most 16 bundles of 64 KiB, other parts 1 MiB) | `internal/formats/rubygems/push.go` |
| The gem reader bounds the tar walk to 16 entries, verifies `checksums.yaml.gz`, and reads the specification's YAML with a closed tag list, node, depth and alias bounds, merge keys and duplicate keys refused | `internal/formats/rubygems/gemfile/gemfile.go`, `internal/formats/rubygems/gemfile/yaml.go` |
| Ruby Marshal is written only, by a writer with one method per permitted class; nothing of a client or an upstream is ever unmarshalled | `internal/formats/rubygems/marshal/marshal.go` |
| Hex publish and docs publish authorize before the body is read past its bound (16 MiB), the tarball's inner checksum and its four members are checked, docs are stored and never rendered | `internal/formats/hex/publish.go`, `internal/formats/hex/docs.go`, `internal/formats/hex/tarball/tarball.go` |
| The ETF decoder is bounded (64 KiB body, depth 32, counts checked against the bytes left) | `internal/formats/hex/etf/decode.go` |
| A Hex remote needs a verification key; an RSA key under 2048 bits is refused, root keys are P-256 or P-384 in a fixed encoding, at most 16 signature entries, key lists checked for rollback, conflict and expiry | `internal/repository/validate_hex.go`, `internal/formats/hex/registry/keys.go`, `internal/formats/hex/verify.go` |
| A verified upstream Package is held to the name asked and to the repository name of the remote's settings before any row is stored | `internal/formats/hex/verify.go:200` |
| pub's three-request publish bounds the multipart frame and the archive (100 MiB), authorizes deploy and read at finalize, and takes name and version from the pubspec, not from the client's file name | `internal/formats/pub/publish.go` |
| pub's archive reader refuses absolute paths, `..`, `\` and `:` in names, a linked pubspec and links that leave the package; texts kept are cut at 512 KiB | `internal/formats/pub/archive/archive.go` |
| pub's YAML walk counts nodes, alias uses, depth, scalar and JSON size, and refuses duplicate and non-string keys | `internal/formats/pub/pubspec/yaml.go` |
| Composer's reading of an upstream entry drops `source` and `notification-url` and any dist URL that is not http(s); archive URLs go through the URL mapping, credentials only to the upstream's origin | `internal/formats/composer/rewrite.go`, `internal/formats/composer/remote.go`, `internal/proxy/authenticator.go:229` |
| Composer's dynamic `regexp.Compile` quotes the version with `regexp.QuoteMeta`; every other pattern is static and RE2 | `internal/formats/composer/semver/version.go:214` |
| The rendition cache's key holds the caller's visible part, the exposure fingerprint and the settings version | `internal/formats/composer/documents.go`, `internal/formats/composer/virtual.go` |
| CRAN binds an uploaded file to its path by the DESCRIPTION's name and version; the DCF reader refuses duplicate fields and control characters, and the renderer cannot be made to start a new record | `internal/formats/cran/place.go`, `internal/formats/cran/dcf/dcf.go`, `internal/formats/cran/dcf/render.go` |
| The RDS reader refuses closures, environments, promises and every type outside its list, bounds depth and declared counts before it allocates | `internal/formats/cran/rds/read.go` |
| A `.vsix` is read through the bounded zip, JSON and XML readers (no DTD, depth bound, UTF-8 only); publisher, name and version of `package.json` and of the manifest must agree; names, version and platform keep Open VSX's rules | `internal/formats/vsx/vsix/vsix.go`, `internal/formats/vsx/checks.go`, `internal/formats/untrusted/xml.go` |
| Open VSX signature check: Ed25519, 64-byte signature, canonical S, streamed over the file | `internal/formats/vsx/sigzip/sigzip.go` |
| VSX delete checks `PathsAllowed` for every path before it deletes any; the trusted-publishing exchange is rate limited first, bounded to 64 KiB and answered `no-store` | `internal/formats/vsx/delete.go`, `internal/formats/vsx/trusted_publishing.go` |
| Conan's login routes: Basic's password must be a Quader token, `check_credentials` answers 401 to an anonymous caller | `internal/formats/conan/login.go` |
| A Conan upload is held to its manifest: revision is the manifest's MD5, the package ID is the SHA-1 of `conaninfo.txt`, every file's MD5 is compared, the checks run again in the commit hook | `internal/formats/conan/upload.go`, `internal/formats/conan/complete.go`, `internal/formats/conan/hooks.go` |
| fnmatch's set translation cannot index an empty chunk: an empty first chunk only arises when every chunk was merged away (traced by hand) | `internal/formats/conan/refs/pattern.go:73` |
| The recipe lexer bounds brackets (200), tokens of a line (65,536), nested f-strings (150) and the file (1 MiB); its literal parser's recursion is bounded by the brackets | `internal/formats/conan/recipe/tokens.go`, `internal/formats/conan/recipe/literal.go` |
| A panic of a format's code is contained in the request chain and in a remote's flight (R-ARCH-028) | `internal/httpserver/chain.go:227`, `internal/proxy/flight.go`, `internal/panics/panics.go` |
| The formats' stores build no SQL from strings (grep for `Sprintf`, `LIKE` and `strings.Join` only, files not read) | `internal/formatdata/{composer,conan,cran,hex,pub,rubygems,vsx}` |
| `yamlscan` bounds a YAML tree's cost by its indicators before it is built; `indexhold` answers 503 for a withheld index | `internal/formats/yamlscan/yamlscan.go`, `internal/formats/indexhold/indexhold.go` |
| Composer upload: path rules, deploy on name and version and the ownership check before the body is spooled; the archive's `composer.json` must name the path's package and version; the once-rule and the shadow check run again in the commit | `internal/formats/composer/upload.go`, `internal/formats/composer/routes.go` |
| Composer's `composer.json` lookup follows Composer's `Zip::locateFile`; the zip reader refuses a name used twice, so Quader and libzip cannot pick different members; the README path may not leave the package | `internal/formats/composer/archive/archive.go`, `internal/formats/untrusted/zip.go:50` |
| A Composer remote's archive address is a token of `[A-Za-z0-9._-]`; the fill records an entry only when it names the shasum the engine held the bytes to | `internal/formats/composer/dist.go`, `internal/formats/composer/hooks_remote.go:112` |
| Composer's advisories request: 256 KiB, 1,000 names, no content coding, internal and hidden names withheld | `internal/formats/composer/advisories.go` |
| Conan manifest: 16 MiB, 100,000 lines, UTF-8, a path twice refused, `..`, empty segments, `\` and NUL refused; the same path rule holds for archive members | `internal/formats/conan/manifest/manifest.go` |
| `conaninfo.txt`: 1 MiB, UTF-8, a section twice refused, the package ID compared with the SHA-1 of the bytes | `internal/formats/conan/conaninfo/conaninfo.go` |
| Conan delete authorizes delete on the reference before any row is read and claims ownership under the package lock | `internal/formats/conan/delete.go` |
| A Conan remote's JSON answers are held to 100,000 entries and the answer bound, revisions and package IDs to their form; `latest` cannot render an empty list | `internal/formats/conan/documents.go` |
| Conan versions: every text parses, no index without a length check | `internal/formats/conan/version/version.go` |
| An R package file: one top directory, clean relative names, `DESCRIPTION` name equals the directory, `SHA256` and `MD5` lines held to the members, each kept member bounded | `internal/formats/cran/pkgfile/pkgfile.go`, `internal/formats/cran/pkgfile/sha256.go` |
| The registry's protobuf reader: a field budget shared with nested messages, a singular field twice refused, groups refused, at most 16 signature entries counted before decoding | `internal/formats/hex/registry/wire.go`, `internal/formats/hex/registry/messages.go`, `internal/formats/hex/registry/signed.go` |
| A Hex remote drops the upstream's validators so every period checks a freshness, refuses a fill checked with keys that changed meanwhile, and serves no byte the upstream signed | `internal/formats/hex/remote.go` |
| Hex read filter: one function decides every release by its tarball's path and the endpoint's view; retire authorizes before the body is read and bounds the message | `internal/formats/hex/auth.go`, `internal/formats/hex/retire.go` |
| The Erlang term reader: 128 KiB, depth 32, atoms of 255 characters, a scan budget for quoted text, a map key twice refused, no index past a slice's end | `internal/formats/hex/erlterm/lex.go`, `internal/formats/hex/erlterm/parse.go`, `internal/formats/hex/erlterm/erlterm.go` |
| A pub remote's listing must name the package asked; a version is left out unless its `archive_url` is absolute http(s), its SHA-256 is 64 hex digits and its pubspec an object of at most 1 MiB | `internal/formats/pub/rewrite.go`, `internal/formats/pub/remote.go` |
| A pub virtual decides the package's read on the virtual and each version's read on the member it comes from; the merged document names no caller | `internal/formats/pub/virtual.go` |
| Dart's scalar rules: no index past the value's end, `0x` and `0o` forms bounded by `strconv` | `internal/formats/pub/pubspec/dart.go` |
| The compact index writer takes the name, the platform and every dependency name only after their character rules, so no field can start a new line or a new gem in `versions` or `info` | `internal/formats/rubygems/index/index.go`, `internal/formats/rubygems/gemfile/yaml.go:240-296`, `:512-518`, `internal/formats/rubygems/gemver/platform.go` |
| `gem yank`: a form of at most 4 KiB, deploy on the gem's document and the ownership claim under the gem's lock; signin and owners change nothing | `internal/formats/rubygems/yank.go`, `internal/formats/rubygems/signin.go` |
| A RubyGems remote's `Range` reading cannot overflow or go negative | `internal/formats/rubygems/handlers_remote.go:139` |
| VSX publish: body held to the bound while it spools, deploy on the name read from the archive, once-rule, ownership and shadow check, all again under the lock in the commit; the answer shows other versions only to a caller who may read | `internal/formats/vsx/publish.go`, `internal/formats/vsx/hooks.go` |
| The gallery's query: 64 KiB, 10 filters, 1,024 criteria, values of 511 characters, page size 1,024, page number 31 bits | `internal/formats/vsx/query/query.go` |
| An upstream's Open VSX object is held to the extension asked, its version and platform to Open VSX's rules, before a row or a URL mapping is made of it | `internal/formats/vsx/documents.go`, `internal/formats/vsx/remote.go` |
| Every search text of the seven formats reaches PostgreSQL's `~` only through `textfold.Pattern`, which writes each code point as an escape inside a bracket; no statement is built from strings | `internal/formatdata/{composer,conan,cran,hex,pub,rubygems,vsx}/facts.go`, `internal/formatdata/vsx/local.go:144`, `internal/textfold/textfold.go:104`, `internal/meta/postgres/queries/vsx.sql:164` |
| No `io.ReadAll` in the seven formats reads a request's or an upstream's body without a bound (grep over the non-test files) | `internal/formats/{composer,conan,cran,hex,pub,rubygems,vsx}` |
| pub's yank and discontinue authorize deploy on the package before any row is read, answer a version or package the caller may not read as missing, and claim ownership under the package's lock in the write | `internal/formats/pub/yank.go`, `internal/formats/pub/discontinue.go` |
| pub's removal and restore hooks act only on paths that parse as an archive and lock the packages in name order; a local's listing and archive decide read on the package and on each version | `internal/formats/pub/delete.go`, `internal/formats/pub/handlers_local.go`, `internal/formats/pub/archive_route.go` |
| Dart's double formatting repeats zeros only by the exponent `strconv.FormatFloat` wrote (at most 21) | `internal/formats/pub/pubspec/dart.go:196` |
| Hex `metadata.config`: every field is type-checked before use, the requirement forms are told apart without an index, names and requirements are held to `hexver` | `internal/formats/hex/tarball/metadata.go` |
| Hex `contents.tar.gz`: entries held to the unpack directory, bounded by entries, bytes, names and ratio; the README cut at a rune boundary inside the slice | `internal/formats/hex/tarball/contents.go` |
| Hex key lists: threshold of trusted root keys, rollback and conflict by version, revoked root keys stay revoked, expiry and the 60 and 400 day ceilings; freshness entries bounded to 16, canonical base64 and lower-case hex | `internal/formats/hex/registry/keylists.go`, `internal/formats/hex/registry/freshness.go` |
| The fields of a Hex message Quader does not know are kept only for field numbers it does not read, so an upstream cannot add a release or a name through them to what Quader signs | `internal/formats/hex/registry/wire.go:29`, `internal/formats/hex/registry/messages.go:124` |
| A Hex virtual chooses each release's member first and then decides read on the virtual and on that member, so a hidden release lets no other member's in; a file is served by the member's own handler | `internal/formats/hex/virtual.go:159`, `:373` |
| A Hex remote's package and file decide read, the delivery rules and the endpoint's view before the upstream is asked | `internal/formats/hex/remote_serve.go` |
| A Hex copy holds the copied tarball to the source's row by its checksum and decides ownership and the once-rule under the target's lock | `internal/formats/hex/copy.go`, `internal/formats/hex/hooks.go` |
| A RubyGems virtual decides read on the virtual for each reading of a path and serves the file through the owning member's own handler | `internal/formats/rubygems/virtual.go:220` |
| A built index is served whole only to a caller who reads every member whole through an endpoint without rules; any other caller gets each name by its member's read and no specs file | `internal/formats/rubygems/handlers_built.go:81` |
| A RubyGems remote's file decides read, the delivery rules and the view on the reading the repository holds before the upstream is asked; `Range` reading is bounded (round 2) | `internal/formats/rubygems/handlers_remote.go:248` |
| A RubyGems remote's info file is read under a charge of twice its size, within 64 MiB | `internal/formats/rubygems/remote.go:267` |
| A gem's signature entries and a kept attestations file are read through the bounded readers; at most 16 bundles are named | `internal/formats/rubygems/signatures.go` |
| Composer's constraint splitter never indexes past the text and is bounded by 1024 bytes and 64 alternatives | `internal/formats/composer/semver/parse.go:65` |
| A Composer remote's archive is authorized, then held to the delivery rules and the view by the version its address names, before the engine is asked | `internal/formats/composer/handlers_remote.go:176` |
| Conan's range reader: no index without a length check, `~` and `^` never bump an item that is no number, the main part always has one item | `internal/formats/conan/version/range.go`, `internal/formats/conan/version/version.go:53` |
| A Conan exposure rule's range is held to 256 bytes and refused with brackets | `internal/formats/conan/exposure.go` |
| A Conan virtual's merge reads a restricted remote member's part from what it stores alone and names no caller in the cached document | `internal/formats/conan/virtual.go:291` |
| A CRAN upload authorizes deploy on the name its file name says before the body is spooled and holds the file to its path; ownership and the shadow check run before the commit | `internal/formats/cran/upload.go:73` |
| A CRAN virtual shows a name by the caller's read in the member it is taken from, after the choice, and keeps a merge only for callers who read every member whole | `internal/formats/cran/virtual_serve.go:287`, `:483` |
| A VSX remote reads at most 50 pages of 100 objects of one extension | `internal/formats/vsx/documents.go:237`, `internal/formats/vsx/paths.go:56` |
| The gallery decides read for all named extensions in one call before the upstream is asked for any | `internal/formats/vsx/gallery.go:355` |
| Conan routes: segments unescaped once, empty and slash segments refused, revisions and package IDs held to hex forms, `Authorize` before the kind of file is told | `internal/formats/conan/routes.go`, `paths.go`, `refs/refs.go`, `download.go`, `upload.go:76-95` |
| Conan remote: delivery rules and document view before the upstream; a file held to the upstream's SHA-256 header; `InspectFill` holds each file to the manifest | `internal/formats/conan/remote.go`, `fill.go` |
| Conan upload: every file, metadata included, passes `CheckOwnership` before the body; the manifest's commit claims under the package lock and re-checks the files it read | `internal/formats/conan/upload.go:100-125`, `hooks.go:120-212` |
| Conan copy of a new revision: claims, refuses unchecked or incomplete remote revisions, refuses a changed non-metadata file of a held revision | `internal/formats/conan/copy.go:312-364` |
| Conan range parser: no index out of range (`items` never returns an empty list; one-rune and pattern cases refused before `runes[1]`) | `internal/formats/conan/version/range.go:98-156`, `version.go:35-60` |
| Conan signatures file read within bounds (256 KiB, depth 16, 10,000 values), names cut to printable text; nothing is verified and nothing claims to be | `internal/formats/conan/pkgsign/pkgsign.go` |
| VSX: every read through `readable()` (Authorize, delivery rules, document view); release age in file routes, merge and member request; zip member bounded and charged | `internal/formats/vsx/routes.go`, `assets.go`, `restquery.go:48-121`, `releaseage.go`, `vsix/asset.go` |
| VSX query parameters: one extension per query, platform parsed, size cut to the page | `internal/formats/vsx/restquery.go:159-215` |
| VSX and CRAN claim on every commit and every copy, also for a held version | `internal/formats/vsx/copy.go:45`, `vsx/hooks.go:57`, `cran/copy.go:60`, `cran/hooks.go:70` |
| CRAN path grammar: dot segments, backslash and control characters refused, nesting bounded | `internal/formats/cran/paths.go`, `routes.go` |
| CRAN archive of a remote and of a virtual member charged to the memory guard by its files | `internal/formats/cran/served.go:293`, `virtual_serve.go:387` |
| Composer: `entry.Read` checks depth and members before the recursive decode; deprecate authorizes and claims under lock; a virtual's dist is served only where its document names it for the caller | `internal/formats/composer/entry/entry.go`, `deprecate.go`, `virtual.go`, `handlers_local.go` |
| Composer upstream root: template must be absolute http(s) without user info or a path from `/`; document bounded to 1 MiB; a foreign host is the engine's decision (`foreign_host_denied`) | `internal/formats/composer/discovery.go:55-149`, `catalogue.go:221` |
| Composer PHP version compare: empty strings handled before `a[0]` | `internal/formats/composer/semver/phpcompare.go:10-28,132-161` |
| RubyGems local reads: `Authorize` carries the endpoint's exposure ceiling; info, versions and specs filtered by the view | `internal/formats/rubygems/handlers_local.go`, `info.go`, `versions.go`, `filter.go` |
| RubyGems removal and restore hooks lock packages in name order and settle versions under the lock | `internal/formats/rubygems/delete.go` |
| RubyGems version parser: length bounded, no unchecked index | `internal/formats/rubygems/gemver/version.go` |
| Hex revert and docs delete: `Authorize` on both paths, `Claim` in the transaction under the package lock | `internal/formats/hex/revert.go`, `docs.go:139-165` |
| Hex remote fill: tarball held to the inner checksum of the signed registry and to the path's name and version, else 502 and not stored; texts made plain | `internal/formats/hex/fill.go:31-68` |
| pub remote fill: path held to the pubspec; unread and unchecked archives both marked; mark follows `CommitEvent.Verified` | `internal/formats/pub/fill.go:67-202` |
| pub advisories and held listing: Authorize, delivery rules, document view, per-version filter | `internal/formats/pub/held.go`, `advisories.go:1-280` |
| Format data ports: only sqlc constants with parameters, no SQL built from strings (grep of every `Exec`, `Query`, `QueryRow`) | `internal/formatdata/{composer,conan,cran,hex,pub,rubygems,vsx}` |
| System subjects read only OCI repositories, so no merged document of these formats is built outside a caller's filters | `internal/authz/system.go` |

## Not reviewed

What was still unread when the last round ended.

| Not read | Why |
|---|---|
| `internal/formats/hex/{info.go,render.go,paths.go,advisories.go}` bodies, `registry/messages.go` from line 330, `registry/hexpm.go`, `etf/encode.go`, `hexver/{version.go,requirement.go}` | Only function lists and call sites of `Authorize` were read; parsers of version text and the ETF writer unread |
| `internal/formats/pub/{pubspec/pubspec.go,pubspec/facts.go,pubspec/tags.go,listing.go,hooks.go,copy.go (rest),pubver/version.go,pubver/constraint.go}` | Budget; `pubspec` parses YAML of uploaded and upstream archives |
| `internal/formats/vsx/{restquery.go from 230,restrender.go,render.go,listing.go,paths.go (rest),ids.go,names/names.go,copy.go (rest),virtualcontrol.go,vsix/compare.go,version/version.go,platform/platform.go}` | Budget; renderers of rows already filtered, and name and version parsers |
| `internal/formats/conan/{view.go,version/item.go,delete.go (rest),signatures.go}` | Budget |
| `internal/formats/cran/{archive.go,delete.go,copy.go (rest),names.go,render.go (rest),pkgfile/built.go,pkgfile/encoding.go,version/*.go,virtual_serve.go 400-570}` | Budget; `pkgfile` reads fields of uploaded packages |
| `internal/formats/composer/{semver/constraint.go,semver/key.go,documents.go (rest),root.go,catalogue.go,view.go,hooks.go,copy.go (rest),names/names.go,advisories.go from 200,entry/check.go bodies,entry/phpext.go,entry/facts.go}` | Budget; `catalogue.go` sends a search to the upstream's own template |
| `internal/formats/rubygems/{gemver/requirement.go,names/names.go (rest),specs.go (rest)}` | Budget |
| The files of `internal/formatdata/{composer,conan,cran,hex,pub,rubygems,vsx}` line by line | Only the call sites of the SQL were checked |
| `mirror.go`, `probe_hint.go`, `catalogue*.go`, `view.go`, `setup.go`, `filter.go`, `cleanup.go`, `vulnerability.go` of each of the seven formats | Not read in any round; `mirror.go` and `probe_hint.go` read upstream documents |
| Whether a deploy through `/files/` to a format path of these formats (`gems/<full>.gem`, `docs/<n>-<v>.tar.gz`, `metadata/...`) takes the ownership decision | Core of another module; decides how far the first finding reaches |
| The format kit's contract checks for copy and ownership (C-14) | Tests are out of scope; would say whether the kit could have caught the first finding |
| Spec pages of the seven formats beyond the passages cited | Budget |

## Notes

**Round 1.**

No asymmetric algorithm in this scope is Quader's own choice: RSA with PKCS#1 v1.5 is the Hex registry format's, ECDSA
is hex.pm's key scheme, Ed25519 is Open VSX's. None is post-quantum, and the ecosystems offer no post-quantum
alternative a client would verify. The one place where the owner's policy can still be applied is the size of the RSA
key Quader generates for its own Hex registry signature, which lies outside this scope and was not read.

The composer, cran and pub remotes verify nothing an upstream signs because those ecosystems sign nothing; what they
hold an archive to is the index's checksum (SHA-1 for Composer, MD5 or SHA-256 for CRAN, SHA-256 for pub).

**Round 2.**

Nothing new on the cryptographic side: the rows above are the ones round 1 listed, met again at the lines read this
round. No asymmetric algorithm in the scope is Quader's own choice, and none is post-quantum.

Two of the four findings are the same two classes round 1 found in other files (a contained panic on a crafted input;
a memory charge by compressed size). The pattern behind the first is an addition of two request numbers before a
bound; a grep for `offset+` and `start+` over the seven formats found only the two places reported. The pattern behind
the second is `workmem.Charge` with a multiple of a compressed size: `internal/formats/{composer,conan,pub,vsx}/remote.go`
charge `3*size` of an uncompressed JSON document, which holds; CRAN (round 1) and Hex (this round) are the two that
inflate after the charge.

**Round 3.**

The three Medium findings of this round are of the two classes the earlier rounds found, in files they had not read:
a cost the input does not bound (a quadratic fold, an expansion kept whole) and a memory charge taken from the size of
a document whose reading is much larger. Round 2's note says the charge of `3*size` in
`internal/formats/composer/remote.go` "holds" for an uncompressed JSON document; for a `composer/2.0` document it
does not, because the format's own minification is a compression the charge does not see. The same sentence still
holds for pub and VSX as far as read (their documents are not delta-coded). Conan's JSON answers were not looked at
again under this question.

The state-line finding is of a third kind: a writer without a bound and a reader with one, where the reader's failure
is permanent. A grep for `sc.Buffer(` over the seven formats finds the scanners of `rubygems/build.go`,
`rubygems/handlers_built.go` and `rubygems/handlers_remote.go` only; the last one reads the upstream's own file and
ends the answer at a line past 1 MiB, which hurts only that upstream's callers.

Nothing new on the cryptographic side: no asymmetric algorithm in the scope is Quader's own choice, and none is
post-quantum. The earlier report (`docs/projektplan/SECURITY_REPORT.md`) names no question for this module.

**Round 4.**

- The first finding is in code round 1 to 3 did not call sound; the copiers were listed as not covered. It is one
  flaw with three sites (the ownership decision skipped when a file joins a held version) and was kept as one
  finding so that the fix is seen as one rule: every write of a copy or a commit asks `Claim`.
- Answer to an open question of round 3: the Composer virtual's `Merge` (`internal/formats/composer/virtual.go:239`,
  `memberPart`) reads a remote member's minified document through the same expansion with no charge and
  serializes every expanded entry into the merged document. It is one more caller of
  [SR-043](#sr-043), no
  flaw of its own.
- The pre-commit ownership check of a RubyGems push of a further platform and of a Hex docs publish
  (`CheckOwnership` outside the transaction, no `Claim` inside) is a time-of-check race against a change of the
  owners only; it is fixed by the same `Claim` calls and was not reported separately.
- Composer's `metadata-url` may name another host than the remote's upstream, as the protocol allows. The format
  accepts only absolute http(s) URLs without user info; whether credentials follow and whether the address
  policy applies is the remote engine's (`foreign_host_denied`), which belongs to another module.
- Nothing was executed. The figures of the third finding come from the bounds in `cran/upstream.go` and the size
  of `rds.String`, not from a measurement.
