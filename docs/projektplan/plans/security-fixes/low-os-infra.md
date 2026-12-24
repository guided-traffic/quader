# Security fixes · Low findings · group `os-infra`

One group of [the plan of the security review's fixes](../security-fixes-plan.md#the-low-findings): Low findings no package of
the Medium findings took, as two agents read them in the code on 2026-12-23 at main `49a4e7d59a`. The first assessed each
finding and wrote its options; the second checked the facts again and decided. Read only: nothing was built, run or measured. A
third reading settled names, merges and order across the groups; what it changed stands in a package's "Settled across the
groups" and holds where it differs.

The texts of the decisions below name a package as its decider did. Where the reading across the groups renamed or merged it,
the final name is:

| The decider's name | The package |
|---|---|
| SRL-TF-1 | SRL-TFUPLOAD-1 |
| SRL-CONDA-1 | SRL-CONDACACHE-1 |

## Verdicts

| Finding | What it is | Reading | Verdict | Where it goes |
|---|---|---|---|---|
| SR-116 | The archive of a Git commit's tree has no bound on its expanded bytes | holds as reported | fix | SRL-TFUPLOAD-1 |
| SR-117 | Terraform's publish routes decide the package's deploy right after the body is spooled and parsed | holds as reported | fix | SRL-TFUPLOAD-1 |
| SR-118 | Terraform repositories sign with a generated RSA key although the clients are said to read ECDSA | holds as reported | fix | SRL-TFKEY-1 |
| SR-121 | apk v3 indexes are signed with RSA, and an RPM remote takes SHA-1 as a file's only binding | holds as reported | document | documented, no code |
| SR-123 | A conda remote without a shard index scans its whole classic index for every file it has not stored | holds as reported | fix | SRL-CONDACACHE-1 |
| SR-124 | Text of an Ansible upstream or upload reaches PostgreSQL with NUL characters and an unbounded content name | holds as reported | fix | SRL-ROWTEXT-1 |
| SR-125 | Text of an apk package, a conda about file and an RPM's SOURCERPM reaches PostgreSQL unchecked | holds differently | fix | SRL-ROWTEXT-1 |

## Packages

### SRL-CONDACACHE-1: A conda remote whose upstream has no shard index reads that upstream's package list once, not again for every package

- **Findings:** SR-123
- **Size:** S (half a day)
- **Wave:** 1
- **What is built:**
  - The rule afterwards: the stored classic index of a subdir is walked once per version of it and replica, whatever number of package files is asked for.
  1. A cache on the Format beside `indexCache`, keyed by repository, subdir and the digest of the stored classic document (the `.zst`, else the plain one): for each file the index lists, by name and section, whether its record has a sha256 of 64 hex digits, the sha256 and the size, exactly what `classicFacts` gives today. The first record of a name wins, as the scan returns the first today.
  2. `classicRecord` asks the cache; on a miss one walk to the end of the document fills it. Calls for the same key that arrive during the walk wait for it and do not start their own; a walk whose caller went away does not fail the others (one of them walks).
  3. Bounds, decided again on 2026-12-24 after a measurement: 250,000 files of one index and 1,000,000 of all kept indexes of a replica, 64 MB at most, the least recently used index dropped first, 64 bytes a file kept as fixed-size values (a 16-byte hash of the name, the sha256, the size). The read is charged to the replica's memory at 160 bytes a record; a refused charge is `503 server_busy` and keeps nothing. An index that lists more than the bound is remembered by its key as too large and scanned per request as today. Decision: no lock around those scans, because it would let one caller's invented names hold up every other install; the rest is a documented gap.
  4. A file the index does not list still announces no digest and is stored unverified (Q-CONDA-10): the answer of the cache is the answer of the scan.
  5. A changed document has a new digest and so a new key: nothing is ever stale, no time to live, no setting.
- **Where:** internal/formats/conda/remote.go (`classicRecord`, `fetchFor`, the cache beside `indexCache`), the Format's fields in internal/formats/conda/format.go
- **Tests:** Unit, internal/formats/conda, with a fake remote that counts `Open` of the classic document, documents of a few hundred bytes, milliseconds: two gate calls for two unlisted names and one for a listed name open the document once, and the listed name announces its sha256 and size; a document with a new digest is opened again; with the bound lowered to 2 files a 3-file index is opened on every call and the listed name is still found; ten calls at once for one key open it once. Under 0.1 s added. The existing case of `condaremote` for an upstream without shards covers the wiring; no new integration or e2e case.
- **Gate:** conventions, condaremote, condavirtual
- **Docs:** docs/spec/formats/conda.md: R-CONDA-014 (the record of a file is read from a kept reading of the classic index), Q-CONDA-40 (the second cache, its key and bound, or a new block beside it), a new `H-` gap beside H-4041 and H-4042 for an index with more than 250,000 files. docs/developer/conda.md (remote.go's row, the cache). docs/security/remote-repositories.md only if it lists what a request to a remote costs.
- **Depends on / collides with, by its decider:** After SRF-CONDA-1 and SRF-CONDA-2 (both landed): both changed the classic index reader (internal/formats/conda/repodata/repodata.go) and SRF-CONDA-2 changed `checkClassic` in internal/formats/conda/remote.go, the file this package changes. SRF-ARCHIVE-1 follows the same two and touches the conda index, another function.
- **What a user or administrator notices:** Installs from Anaconda's main, r and msys2 channels and from private channels without shards are faster: one scan when the upstream's index changed, not one per package.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-123** (holds as reported): A conda remote without a shard index scans its whole classic index for every file it has not stored

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: keep what one walk learned, per stored index | A small cache beside `indexCache`, keyed by repository, subdir and the stored document's digest: for each file name a short hash of the name, its sha256 and its size (about 60 bytes per file). One walk fills it; requests that arrive during the walk wait for it. A bound on the files held per replica (for example 250,000, about 15 MiB). An index with more files is scanned as today, but one scan at a time per index. | The first package of an install waits for one scan, all others are immediate. Lock files with unlisted names work as today (Q-CONDA-10). | Closes the repeated work and makes honest installs from Anaconda's channels faster. It follows Q-CONDA-40's pattern, so nothing is ever stale. No setting. | Some memory per replica, and one more cache with a bound. |
  | B: only one scan at a time per index | A lock per stored index around `classicRecord`; the work stays. | Parallel installs of new packages wait for each other. | A few lines, no memory; bounds the CPU to one core per index. | One caller's requests for invented names then hold up everybody else's installs. |
  | C: ask the engine's negative cache first | Move the gate behind the negative lookup. | A repeated missing name is cheap, a new one is not. | Small in thought. | Changes the shared order for every format and leaves the reported case open. |
  | D: document it | A gap beside H-4041. | None. | No code; request rate limits already apply. | The honest install stays slow, and the fix is half a day. |

  **Chosen:** Package SRL-CONDA-1, option A without the lock for oversized indexes. A cache beside `indexCache`, keyed like it
  (repository, subdir, digest of the stored classic document): for each file the index lists, whether it has a sha256, the
  sha256 and the size. One walk to the end fills it; calls for the same key that arrive during the walk wait for that walk. It
  holds at most 250,000 files of one index and 1,000,000 of all its indexes (one bound of 250,000 let the two platforms of one large channel drop each other); an index with more files is remembered as too large and scanned per request
  as today, written down as a gap.

  **Why:** It removes the repeated work instead of queueing it: a caller can no longer buy a full decompression and walk with
  every small request, and an honest install from Anaconda's channels pays one scan per index version instead of one per
  package. A new digest is a new key, so nothing is ever stale, and there is no setting. A lock for oversized indexes would let
  one caller's invented names hold up everybody's installs, so that rare rest is documented instead.

  **Checked in the code by the decider:** Read internal/formats/conda/remote.go: `BeforeArtifact` (470-496) calls `fetchFor`
  (617) for every package file that is not cached; without a shard index that is `classicRecord` (756-779), which opens the
  stored `repodata.json.zst` (or the plain file), decompresses it up to `DefaultLimits().StreamBytes` and walks record by record
  to the name or the end; nothing is kept, while shard indexes have `indexCache` (530-585, keyed by repository, subdir and the
  stored document's digest). internal/formathost/remote.go:105 and :127 call the format's gate before the engine, so a repeated
  request for the same missing name scans again, as the pre-assessment says. The spec (conda.md 81) records that
  `repo.anaconda.com/pkgs/main` serves no shard index, and it is one of the one-click upstreams (conda.md 597), so this is the
  path of the default Anaconda channels, not a corner. Not measured by anyone: the CPU time of one scan.


### SRL-ROWTEXT-1: An Ansible role or collection, an Alpine package or an RPM whose description holds a character the database refuses can be stored and installed

- **Findings:** SR-124, SR-125
- **Size:** S (half a day)
- **Wave:** 2
- **What is built:**
  - The rule afterwards, the one SRF-TEXT-2 decided for the shared writer: descriptive text Quader reads out of a package or an upstream's document is cleaned (bytes that are no UTF-8 and U+0000 become U+FFFD) where it is taken, before it is measured; the stored file is never changed. Built on `internal/storedtext` (`Clean`, `Cut`, `JSON`) of SRF-TEXT-1.
  - Ansible (SR-124):
  1. roles.go: `cutText` becomes `storedtext.Cut`; `parseRoleContent` cleans the HTML first and measures the cleaned text against `MaxRoleReadmeBytes`, since the column checks bytes.
  2. One function over `rows.DocSet` that both producers call before they hand the set over (`ParseUpstreamDocs` and the generator): the README, every file body, each entry's README, its `doc`, return and examples through `storedtext.JSON`, the search text, the changelog's body, the warnings' texts. Decision: clean and never refuse or drop, for a publish too: one rule for every producer, and it also covers U+0000 that a YAML escape produces in a parsed value, which a check of the file's bytes misses.
  3. collection/archive.go `reduceInfo` returns `storedtext.JSON` of what it built.
  4. galaxydoc `contentName` is false for more than 256 bytes; the docs document is then invalid, as for every other bad name.
  - Alpine (SR-125):
  5. apk/upload.go `readPackage` cleans description, URL, licence, origin, maintainer and commit of the package's info, for v2 and v3, so the row, the properties and the page read the same text.
  6. In the same function, an entry of depends, provides, install-if or replaces whose name or version is not valid UTF-8 refuses the package with `apkfile.Invalid` naming the entry. Decision: here and not in `Dependency.check` or `Info.Check`, which an upstream's index also passes, so no index is refused; and refused instead of cleaned, because a changed dependency names another package.
  - RPM (SR-125):
  7. rpm/upload.go `row`: `SourceRPM` through `storedtext.Clean`.
  - conda: the version's attributes are cleaned at `packages.Writer` since SRF-TEXT-2 (landed). Its builder names conda with Ansible, apk and RPM among the formats whose own columns nobody cleans yet (read, not run): the builder of this package reads conda's own columns too, and cleans what he finds in the store's `Put`, as Q-ARCH-1596 has it.
  8. internal/archtest: these format packages may import `internal/storedtext`, if its lists do not allow it yet.
- **Where:** internal/formats/ansible/roles.go, galaxydoc/docs.go, docgen/docgen.go and docgen/changelog.go (the hand-over of the set), collection/archive.go, rows (the set's cleaning function); internal/formats/apk/upload.go; internal/formats/rpm/upload.go; internal/archtest/imports.go
- **Tests:** Unit, bytes, microseconds to milliseconds, one table per place: `roleFacts` and `parseRoleContent` with the escape of U+0000 (and HTML just under the bound that holds it: taken, clean, within the bound); `ParseUpstreamDocs` of a blob of a few hundred bytes with the escape in the README, a file, an entry's README, an option name and `doc.description`, and a content name of 300 characters (invalid); the generator with a NUL byte in README.md, in a `docs/` file and in a YAML escape of a module's description and of the changelog; `reduceInfo` with the escape in a description; apk `readPackage` of a small v2 package whose maintainer holds 0xFF and whose description holds 0x00 (clean text), and one with a dependency holding 0xFF (refused by name); rpm `row` with a SOURCERPM holding 0xFF. Integration, two cases that show the database takes the rows: `ansiblelocal`, publish one collection of a few hundred bytes that holds all of these and read its page back (about 0.2 s); `apklocal`, upload one package of a few hundred bytes with a Latin-1 maintainer and read it back (about 0.1 s). No case for RPM beyond the unit (one field) and none for conda. No e2e case.
- **Gate:** conventions, ansiblelocal, ansibleremote, ansiblevirtual, apklocal, apkremote, rpmlocal
- **Docs:** docs/spec/formats/ansible.md: R-ANS-031, R-ANS-035, R-ANS-053, R-ANS-056 (cleaned text; the content name's 256 bytes). docs/spec/formats/alpine.md: R-APK-003, R-APK-004 (cleaned facts; a dependency that is not text refuses the package). docs/spec/formats/rpm.md: R-RPM-005. docs/security/ansible-documentation.md and ansible-remote.md where they say what an upstream's text can reach. docs/developer/ansible-docs.md, apk.md, rpm.md. docs/manual/formats/ansible-collections.md only if it lists what a publish refuses.
- **Depends on / collides with, by its decider:** After SRF-TEXT-1 (it brings internal/storedtext and its archtest entries; in work). After SRF-ANSDOC-1 (internal/formats/ansible/docgen/changelog.go and fragments.go). SRF-HOST-1 changes other functions of internal/formats/rpm/upload.go (`publish`, `checkVersion`): the later landing rebases. SRF-TEXT-2 (landed) closed conda's attributes and shares no file. SRF-APKSPEC-1 changes `Dependency.check` in internal/formats/apk/version/dependency.go, which this package leaves alone. SRF-LISTS-1 changes internal/formats/ansible/remote_docs.go, another file.
- **What a user or administrator notices:** Such a role, collection or package installs and publishes; its page shows a replacement character where the unreadable one stood. An apk package with a dependency name that is not text is refused with that reason instead of a database error.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-124** (holds as reported): Text of an Ansible upstream or upload reaches PostgreSQL with NUL characters and an unbounded content name

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: clean with internal/storedtext, as SRF-TEXT-2 does | Upstream text is cleaned where it is parsed and before it is measured: `cutText` becomes `storedtext.Cut`, `parseRoleContent` cleans the HTML first, and `ParseUpstreamDocs` cleans bodies and passes each entry's document through `storedtext.JSON`. Generated text is cleaned where docgen hands over its set (README, files, role README, changelog), and `reduceInfo` returns `storedtext.JSON`. `contentName` refuses more than 256 characters, which makes the docs document invalid as every other bad name does. | The role installs, the publish succeeds, and the page shows a replacement character where the unreadable one stood. The stored archive is untouched. | One rule for every format, already decided for SRF-TEXT-2. A remote serves what its upstream serves. | The page differs from the original by a character nobody can see. |
  | B: refuse a publish, clean only a remote's text | The generator treats a file with U+0000 as one that is not UTF-8 (a warning, the file left out), and a manifest with it is 422. | The publisher sees a named reason. | The publisher can repair it. | Two rules for one character. A collection the public Galaxy may well take could be refused over a README. |
  | C: document it | A gap in docs/spec/formats/ansible.md. | None. | No code; rare input. | An install that fails with an error naming nobody breaks the rule that a failed download says why, and the fix is a handful of calls. |

  **Chosen:** Package SRL-ROWTEXT-1 (with SR-125), built on `internal/storedtext` of SRF-TEXT-1; not inside SRF-TEXT-2, whose
  gate is already eight areas. One rule, clean and never refuse: (1) roles: `cutText` becomes `storedtext.Cut`;
  `parseRoleContent` cleans the HTML before it measures it. (2) The docs set of both producers passes one function before it is
  handed over: README, file bodies, each entry's README, its `doc`, return and examples through `storedtext.JSON`, the search
  text, the changelog's body and the warnings' texts; `ParseUpstreamDocs` and the generator both end in it. (3) `reduceInfo`
  returns `storedtext.JSON`. (4) `contentName` is false for more than 256 bytes, which makes the docs document invalid as every
  other bad name does.

  **Why:** A character the database refuses must not make a role uninstallable through a remote or fail a publish with a
  database error that names nobody. The rule and the helper are already decided for the other formats (SRF-TEXT-2, option a: a
  remote stores what its upstream serves), and one function at the set's hand-over also covers what YAML escapes produce, which
  a check of the file's bytes would miss.

  **Checked in the code by the decider:** Read internal/formats/ansible/roles.go: `cutText` (153) only drops invalid UTF-8;
  `parseRoleContent` (169-190) measures the HTML against `MaxRoleReadmeBytes` and then calls `ToValidUTF8`, and the column has
  `CHECK (octet_length(readme_html) <= 524288)` (migration 00134 line 30), so replacing a NUL by three bytes after the
  measurement could break that check: the pre-assessment's trap is real. galaxydoc/docs.go: `contentName` (62-73) has no length
  rule while the column allows 256 (00071 line 40); README, file and entry bodies are kept as decoded (119-136, 199); the `doc`
  members are kept as raw JSON; `cutSearch` (298) cuts bytes only. docgen/docgen.go 547 and 566 and changelog.go 169 test
  `utf8.Valid` only. collection/archive.go `reduceInfo` (437-457) copies `collection_info` with `json.Compact` into a jsonb
  column (00068 line 22): the pre-assessment's extra sink holds. One more that neither names: the generator parses YAML, where
  an escape yields U+0000 in a parsed string although the file holds no such byte, so a check of the file's bytes is not enough.
  Not run by anyone: PostgreSQL's refusal.

  **SR-125** (holds differently): Text of an apk package, a conda about file and an RPM's SOURCERPM reaches PostgreSQL unchecked

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: clean the descriptive text, refuse a dependency that is not text | In `apk.(*incoming).row`: `storedtext.Clean` on description, URL, licence, origin, maintainer and commit. A dependency that is not UTF-8 makes the package invalid when Quader reads the package file (422 for an upload, 502 naming the package at a remote), not when it reads an index. In `rpm.(*incoming).row`: `storedtext.Clean` on SourceRPM. conda: nothing beyond SRF-TEXT-2. | The package is stored and installs. Its page and Quader's own index show a replacement character in the description. No real package has a dependency name that is not plain text. | The rule SRF-TEXT-2 decided. A dependency name is not descriptive: changed, it would name another package, so there it is refused. | A Latin-1 name shows a replacement character instead of the right letter. |
  | B: read bytes that are no UTF-8 as Latin-1 | As RPM's renderer does (`clean`, `utf8ish`), for apk's texts too. | An old maintainer's name reads correctly. | Nicer for the one realistic case. | A second rule beside the shared one, a guess about the encoding, and U+0000 needs the replacement anyway. |
  | C: refuse such a package | 422 at upload, 502 at a remote. | An apk upstream's old package stays out of reach. | Nothing is changed silently. | Refuses a package the apk client itself installs. |

  **Chosen:** Package SRL-ROWTEXT-1 (with SR-124). apk: `readPackage` cleans the six descriptive fields of the package's info
  with `storedtext.Clean`, so the row, the properties and the page all see clean text; in the same function a dependency,
  provided name, install-if or replaces entry that is not valid UTF-8 refuses the package (`apkfile.Invalid`: 422 for an upload,
  the fill's refusal naming the file at a remote). The rule is not put into `Dependency.check` or `Info.Check`, which an
  upstream's index also passes. RPM: `row` stores `storedtext.Clean(SourceRPM)`. conda: nothing; SRF-TEXT-2 closes it at the
  shared writer.

  **Why:** Same class and helper as SR-124. Descriptive text is cleaned so that a package the client itself installs can be
  stored; a dependency name is not descriptive, since changed it would name another package, so there the package is refused,
  and only where Quader reads the package file, so no real index is refused.

  **Checked in the code by the decider:** apk holds as reported: internal/formats/apk/upload.go `row` (96-108) hands
  description, URL, licence, origin, maintainer and commit to the row as read, and `readPackage` (33-58) is the one reader of an
  upload, of `Inspect` and of a remote's fill (remote_fill.go:45, which turns a refusal into an identity mismatch naming the
  path). Dependencies: version/dependency.go `check` (79-84) refuses U+0000 but not bytes that are no UTF-8, and it is shared
  with the index readers (apkindex.go:270, adb/decode.go:246), so a new rule there would also refuse an upstream's index. conda:
  `describeVersion` (hooks.go:123) ends in internal/packages/writer.go:276 `SetVersionAttributes`, the place SRF-TEXT-2's point
  1 cleans, so nothing is left for conda: the pre-assessment is right. RPM: `row` (upload.go:55-63) passes `SourceRPM` as read;
  `checkIdentifiers` and `forbidden` (repodata/render.go 67, 190) stop control characters only; the index itself is safe because
  `xmlw.text` reads bytes that are no UTF-8 as Latin-1 (render.go 285). That the header reader cuts a string at its NUL I did
  not check; the fix covers both cases.


### SRL-TFUPLOAD-1: A Terraform module or provider you may not publish is refused before its upload is read, and a Git module source can no longer unpack into more than a module may hold

- **Findings:** SR-116, SR-117
- **Size:** S (half a day)
- **Wave:** 2
- **What is built:**
  - Two rules in one format.
  - A. The decision on a publish is taken before the body is spooled (SR-117).
  1. Module (`upload`): after the address, the version and the port, read the first four bytes through a buffered reader; zip or tar.gz by the two magic numbers already in archive.go (one small function there, used by `readArchive` too). Build the exact archive path, call `Host.Authorize` with package, version, path and deploy, then `Spool` the buffered reader with the same `IngestOptions`. A body that is neither type returns today's 422 sentence without spooling. The `Authorize` call after `readArchive` is removed; `readArchive` still reads the type from the spool and it must equal the one decided. Decision: peek instead of a decision without a path, because what a grant with a path pattern decides for an empty path is not defined anywhere and a second decision would be a second audit entry.
  2. Provider (`providerUpload`): before `readProviderParts`, `Authorize` on the paths of Quader's SHA256SUMS and its signature, which every publish writes and the URL alone names; this refuses before a byte of the body. In the spool callback, `Authorize` on the part's stored path (the zip of that platform, or the publisher's docs archive) before `spoolZip` or `spoolDocs`. After the read, `Authorize` only on the publisher's manifest, SHA256SUMS and signature, where they were sent. No path is decided twice; every committed path is still decided.
  3. `CheckOwnership`, the tombstone, the version checks and the commit stay as they are.
  - B. The archive of a Git commit's tree is bounded while it is written (SR-116).
  4. `gitBounds` gains `Archive int64`; `defaultGitBounds` sets it to `moduledoc.Limits.StreamBytes` (1 GiB).
  5. `writeTree`, before an entry is written: a path longer than `untrusted.MaxNameBytes` (a directory counted with its slash) returns a `gitError` that names the rule; a blob that would take the files' bytes written so far past `b.Archive` returns `gitTooLarge`. The running sum travels like `entries`. Decision: these two checks and not a counting writer over the tar stream, because they are the two rules the fill's inspection applies afterwards (declared bytes against StreamBytes, a name of at most 4096 bytes), so the early refusal never disagrees with the late one and nothing is compressed for a refused entry.
  6. `context.Background()` in `acceptGitPack` stays; the closed pipe ends the goroutine.
- **Where:** internal/formats/terraform/upload.go (`upload`), archive.go (the type by the first bytes), provider_upload.go (`providerUpload`, the spool callback, the loop over the paths), git_pack.go (`gitBounds`, `defaultGitBounds`, `treeArchive`, `writeTree`)
- **Tests:** All unit, in internal/formats/terraform. (1) upload_test: with formattest.Host whose `Allow` refuses the package, a module publish of a few hundred bytes answers the refusal and `SpooledBytes()` is 0; a body of four other bytes answers 422 with nothing spooled; with `Allow` passing only the exact tar.gz path the publish is 201 and the recorded decisions hold that path once. (2) provider upload test: the same refusal for a multipart body with one zip of a few hundred bytes, `SpooledBytes()` 0; a permitted publish records each stored path once. (3) git_source_test, beside the existing `treeArchive` cases built with test/gitstub: one 1 KiB blob under 100 names with `Archive: 10 << 10` is refused with 'bytes of files'; a directory whose name makes a path of 5,000 bytes is refused with the path rule; the existing tree still passes with the default bounds. Bytes to kilobytes, milliseconds each; under 0.1 s added to the package's unit run. No integration or e2e case: the existing publish cases of `terraformlocal` and the Git cases of `terraformremote` cover the wiring.
- **Gate:** conventions, terraformlocal, terraformvirtual, terraformremote
- **Docs:** docs/spec/formats/terraform.md: R-TF-004 and R-TF-006 (the decision precedes the body; which paths are decided when), R-TF-017 and Q-TF-102 (the two new bounds in the list of the Git reader's bounds). docs/security/terraform.md: the publish section (order of decision and upload) and the Git source's bounds. docs/developer/terraform.md: the rows of upload.go, provider_upload.go and git_pack.go. docs/manual/formats/terraform-module-sources.md only if it lists what a Git source refuses.
- **Depends on / collides with, by its decider:** No package of the queue changes these four files. SRF-OWN-1 and SRF-HOST-1 change internal/formats/formattest (host.go, store.go), which the new tests use: whoever lands later rebases; SRF-HOST-1's guard is met, because the decision is on the committed paths. SRF-LISTS-1, SRF-CRAN-1, SRF-PROXY-1 and SRF-KEEP-1 change other Terraform files (remote.go, remote_modules.go, mirror_docs.go and others). If the judgement of SR-273 and SR-310 (another group) produces a package on the same order in PyPI, Helm, RubyGems and pub, it shares the rule and no file.
- **What a user or administrator notices:** A publish the caller may not make is refused before the upload is taken. A Git module source with more than 1 GiB of files or a path over 4096 bytes answers 502 naming the bound at once.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-116** (holds as reported): The archive of a Git commit's tree has no bound on its expanded bytes

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: bound the tar stream where it is written | In `treeArchive`, put a counting writer between the tar writer and the gzip writer. It fails with `gitTooLarge("more than <n> bytes unpacked")` once the format's StreamBytes (`moduledoc.Limits`, 1 GiB) is passed. A field `Archive int64` in `gitBounds` carries the bound so a test can lower it. File bytes, headers and long names are all counted by the one writer. | No module that is stored today is refused: the fill's inspection already refuses above 1 GiB. The 502 comes earlier and names the module and the rule through `refusedGit`. | One small writer, the same limit as the later check, and it also closes the long-name variant. The refusal is honest about whose limit it is. | Up to 1 GiB is still compressed before the refusal, as for every other rewritten module archive. |
  | B: count only the blob bytes (the report's fix) | Add `len(o.data)` to a counter in `writeTree` before each write and pass a context that ends with the fetch. | As A for the case reported. | The refusal comes before the entry is written. | Misses headers and repeated long names. The context change buys nothing the closed pipe does not already give. |
  | C: document it | A gap in docs/security/terraform.md. | None. | No code. | The fix is about ten lines; a gap text costs as much. |

  **Chosen:** Package SRL-TF-1. A variant of the report's fix plus a name rule, instead of the recommended counting writer. In
  `writeTree`, before an entry is written: (1) a path longer than `untrusted.MaxNameBytes` (4096 bytes, a directory with its
  slash) refuses the commit with a `gitError` naming the rule; (2) the bytes of the files written so far plus this blob may not
  pass `gitBounds.Archive`, a new field set in `defaultGitBounds` to `moduledoc.Limits.StreamBytes` (1 GiB), else
  `gitTooLarge("more than <n> bytes of files")`. Both are the rules the fill's inspection applies afterwards, so no module that
  is stored today is refused. `context.Background()` stays: the closed pipe ends the goroutine, and with the bound the work left
  is at most 1 GiB.

  **Why:** About ten lines in one function close an expansion of 64 MiB into the fill's whole limit per request, repeatable
  because a refusal stores nothing. Checking before the write refuses without compressing the entry, and using the inspection's
  own two rules means the earlier refusal can never disagree with the later one.

  **Checked in the code by the decider:** Read internal/formats/terraform/git_pack.go: `defaultGitBounds` (line 46: 200,000
  objects, 64 MiB inflated, 10,000 entries), `treeArchive` (385), `writeTree` (407-470) writes `o.data` once per tree entry and
  counts only entries and depth; `acceptGitPack` (481) swaps `resp.Body` for the pipe with ContentLength -1 and runs under
  `context.Background()`. internal/proxy/fetch.go:811 `limit()` and :904 `limitReader` do bound the rewritten body, but only by
  the fill's artifact limit, on the gzip output. The format's own bound (moduledoc.go:44: Entries 10,000, Ratio 100, StreamBytes
  1 GiB) is applied only by `inspectRemoteModule` (remote_modules.go:591) after the spool. Pre-assessment right on all of this
  and right that long names expand too: `path := prefix + entry` has no length rule, and the inspecting reader refuses a name
  over 4096 bytes only afterwards (untrusted/tar.go:272). Where I differ: the inspection counts the files' declared bytes
  against StreamBytes (tar.go:291) and allows headers on top (tar.go:217), so a counting writer over the whole tar stream at
  StreamBytes would be a slightly different rule than the one applied later; two checks before an entry is written mirror the
  later rules exactly.

  **SR-117** (holds as reported): Terraform's publish routes decide the package's deploy right after the body is spooled and parsed

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: decide on the real path before the body is spooled | Module: read the first four bytes through a buffered reader, derive zip or tar.gz, build the exact path, call `Authorize`, then spool the buffered reader. Bytes that are neither type are refused with today's sentence without spooling. Provider: in the spool callback of `readProviderParts`, authorize the path of that part before `spoolZip` or `spoolDocs`. The loop over all paths after the read stays, for the files Quader renders and the small parts. Ownership stays where it is, as in rpm, apk and conda. | A refused publish answers before the upload is taken. A permitted publish is unchanged; no client sends anything different. | The decision is on exactly the path that is committed, so a grant with a path pattern behaves as today. No second meaning of `Authorize` with an empty path. | One place more that knows the two magic numbers; they are constants of the same file already. |
  | B: decide on package and version without a path (the report's fix) | `Authorize` with Package and Version and no Path before `Spool`, and again with the path after the read. | The same for grants by package. | Two lines per handler. | What a grant or an include pattern on a path decides for an empty path was not traced. If it refuses, a legitimate publisher whose grant names `modules/acme/**` is locked out. Two decisions and possibly two audit entries per publish. |
  | C: record the order as decided | A decision block like Hex's Q-HEX-60 or a gap like NuGet's H-334. | None. | No code. The cost is bounded by the upload limit and needs a signed-in deployer. | Hex and NuGet have a reason: the name is inside the archive. Here it is in the URL. |

  **Chosen:** Package SRL-TF-1. Option A with one addition for providers. Module: read the first four bytes of the body through
  a buffered reader, derive zip or tar.gz, call `Authorize` on the exact archive path, then spool the buffered reader; a body
  that is neither type answers today's 422 sentence without spooling; the later `Authorize` call goes, so there is still one
  decision per publish. Provider: before any byte of the body, `Authorize` on the paths of Quader's own SHA256SUMS and signature
  (always written, known from the URL); in the spool callback, `Authorize` on the part's path before `spoolZip` or `spoolDocs`;
  after the read only the publisher's small files (manifest, SHA256SUMS, signature, each at most 64 KiB and held in memory) are
  decided. No path is decided twice. `CheckOwnership` stays where it is, as in rpm, apk and conda.

  **Why:** The package is in the URL and the decision is cheap, so it can move forward without changing who may publish: it is
  taken on exactly the paths that are committed, which is also what SRF-HOST-1's guard will ask for. The sibling formats already
  decide first; a caller with deploy for another package can no longer have the upload limit spooled, hashed and unpacked.

  **Checked in the code by the decider:** Read internal/formats/terraform/upload.go `upload` (40-109): `Spool` at 55,
  `readArchive`, `Authorize` at 69 on the exact archive path. provider_upload.go `providerUpload` (94-193): `readProviderParts`
  spools and inspects every zip and the docs archive, then authorizes every path at 143-147. The check before the handler is
  repository-wide: internal/api/dispatch/dispatcher.go:508-524 decides `route.Action` on `Coordinate{Repository: key, ...}` with
  no package and no path. `Host.Authorize` (internal/formathost/host.go:341) decides on package, version and path and then the
  include patterns; Terraform's pattern subject is the name (format.go:132), so patterns need no path. The archive type is known
  from the first four bytes (archive.go:51-69), a provider part's kind from its file name before the spool callback runs
  (provider_files.go:190, :211-228). Quader's SHA256SUMS path follows from the URL alone (`providerPaths`,
  provider_upload.go:283). Pre-assessment right throughout; its doubt about option B (what a path grant decides for an empty
  path) I did not trace either, and option A avoids the question.


### SRL-TFKEY-1: A Terraform repository signs its providers with an ECDSA key instead of RSA, and creating one no longer waits for a key

- **Findings:** SR-118
- **Size:** M (up to a day)
- **Wave:** 3
- **What is built:**
  0. Proof first, nothing committed from it: a one-off program with golang.org/x/crypto v0.23.0 `openpgp` (module cache, no network) reads the armored public key of the new generator with `ReadArmoredKeyRing`, verifies a signature of `DetachSignBinary` over a SHA256SUMS with `CheckDetachedSignature` and refuses altered bytes. Then, with the code built, the existing e2e set `terraform` (Terraform 1.5.7, the newest Terraform, the newest OpenTofu) is run locally once. If either fails, stop: no code lands, Q-TF-9 gets the ECDSA option with what failed, docs/security/terraform.md says which client forces RSA, and the finding closes as documented.
  1. internal/openpgp: `GenerateECDSA(uid, created)` makes a version 4 ECDSA key on P-256 through the existing `generate` (no subkey, SHA-512, the same creation and binding time). `GenerateRSA` and `GeneratedRSABits` are removed; the RSA fixtures of openpgptest stay as import fixtures.
  2. `ParseSecret` takes the set of key kinds its caller accepts. Debian and RPM keys keep EdDSALegacy and RSA from 3072 bits and still refuse ECDSA. Terraform accepts ECDSA on P-256, P-384 and P-521 and RSA from 3072 bits and refuses EdDSA. Decision: exactly the curves the library of Terraform up to 1.5 reads; RSA stays importable because an operator's existing publishing key is RSA (HashiCorp's registry takes RSA and DSA only).
  3. Everything that reads the key back accepts ECDSA: `openKey` and `Sign`, the certificates of the reindex and `VerifyDetached`, `keyBits` (the curve's size), the passphrase and self-test paths of an import.
  4. internal/formatdata/terraform: `generateKey` calls `GenerateECDSA`; `importKey` names both kinds in its refusal; the audit detail `algorithm` reads `ecdsa-p256`, `ecdsa-p384`, `ecdsa-p521` or `rsa<bits>`.
  5. A migration widens the column's check to the algorithms 1 and 19. No path for old rows: an RSA key that exists stays valid.
  6. API: `TerraformSigningKey.algorithm` becomes `[ecdsa, rsa]`, `bits` the curve's or the modulus size; the texts of the create and import operations name both.
  7. UI: the algorithm cell of the signing-key panel shows 'ECDSA P-256' or 'RSA 3072' from the two fields; the import hint and the refusal sentence name both kinds. Rendered in both schemes, wide and narrow, with a primary ECDSA key and an imported RSA key, and looked at before it lands (hard rule 11).
  8. A rotation from an RSA primary to a generated next key works as today: each key signs with its own algorithm.
- **Where:** internal/openpgp/secret.go, openpgp.go, certs.go, sign.go (and its verify side); internal/formatdata/terraform/keys.go, rotation.go; internal/formats/terraform/rows/rows.go (the comment of `Algorithm`); a new migration under internal/meta/postgres/migrations; internal/api/v1/terraform_keys.go; api/openapi.yaml and the generated code; web/src/app/features/repositories/terraform-signing-keys.ts with its spec and the message catalogues
- **Tests:** Unit, internal/openpgp: a generated P-256 key signs and `VerifyDetached` verifies, altered bytes are refused; `ParseSecret` for Terraform takes fixtures of P-256, P-384 and RSA 3072 and refuses Ed25519; for Debian it still refuses ECDSA. Keys of under 2 KiB, milliseconds (and the package's unit run loses the second of RSA generation). Unit, internal/formatdata/terraform: the key of a new repository is algorithm 19 with 256 bits; an imported RSA key is still taken, an Ed25519 key 422. Milliseconds. Web unit: the cell's text for both kinds, the refusal sentence. Integration `terraformlocal`: the existing publish-and-verify and rotation cases run on the new key and show the widened column; no new case, no added time. e2e: the existing set `terraform`, run locally before landing; no new case and nothing added to any leg.
- **Gate:** conventions, postgres, api, terraformlocal, terraformvirtual; the web gate with web-i18n-check and the renders of the signing-key panel; the e2e set `terraform` once locally
- **Docs:** docs/spec/formats/terraform.md: Q-TF-9 (amended: ECDSA P-256, the option table with ECDSA, the reason), Q-TF-58 (what an import takes), R-TF-008, R-TF-021, the row of the client table with the one-off program's result, the operations table (line 1262). docs/security/terraform.md (the key, lines 170 and 208) and docs/security/repository-signing-keys.md where it names the Terraform key. docs/developer/terraform.md. docs/manual/formats/terraform.md (the signing key and the import). docs/decisions.md follows the amended blocks. The builder also writes the sentences of SR-121 (see notes) if the orchestrator hands them to this package: they stand on the same security page.
- **Depends on / collides with, by its decider:** No package of the queue changes internal/openpgp or the Terraform key store. api/openapi.yaml is touched by several packages in other places: the later landing rebases. A package that the judgement of SR-145 (another group, Quader's own signing identity) may cut shares the policy and docs/security pages but no code.
- **What a user or administrator notices:** A new repository's key reads 'ECDSA P-256' in the panel and `ecdsa` in the API; creating a repository or a next key is faster; an ECDSA key can be imported beside an RSA key. Clients notice nothing.
- **Lands after:** SRL-PGP-1
- **Shares files with** (not built side by side): SRL-RECENTTRUST-1
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-118** (holds as reported): Terraform repositories sign with a generated RSA key although the clients are said to read ECDSA

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: generate ECDSA P-256, keep RSA for imports | First step, before any code: a one-off program with x/crypto's `openpgp` reads a P-256 key made by go-crypto and verifies a detached SHA-512 signature of it, as was done for RSA. If it passes: `openpgp.GenerateECDSA` beside `Generate`; `generateKey` uses it; `ParseSecret` gets the set of algorithms its caller takes, so Debian and RPM stay as they are; an import takes ECDSA P-256 or P-384 and RSA from 3072 bits; a migration widens the column's check; the key panel and the API name the algorithm. Q-TF-9 and Q-TF-58 are amended. If the check fails, option B. | A new repository's key reads "ECDSA P-256". `terraform init` behaves the same. Creating a repository no longer waits about a second for an RSA key. An operator can still import the RSA key they publish with elsewhere. | Follows the policy where nothing forces RSA. Shorter signatures, faster creation. The e2e set already runs Terraform 1.5.7, the newest Terraform and OpenTofu, so the clients check it without a new case. | About a day (openpgp package, migration, API text, panel) for no measurable security gain. ECDSA is no post-quantum scheme either. |
  | B: keep RSA 3072 and say why | Q-TF-9 gets the ECDSA option with the reason it was not taken; docs/security/repository-signing-keys.md or terraform.md names the exception to the policy. | None. | No code; RSA 3072 is sound and is what HashiCorp's own publishing page names. | The recorded reason ("the oldest client decides") would not hold for ECDSA, so the exception would rest on effort alone. |
  | C: Ed25519 by default, RSA as a per-repository choice | The option the second reviewer named. | Terraform 1.5 fails against a default repository until an administrator changes a setting. | The same key type as Debian and RPM. | Breaks the oldest supported client by default and adds a setting an ordinary user cannot judge. |

  **Chosen:** Package SRL-TFKEY-1, option A. First step, before any code: a one-off program with x/crypto v0.23.0's `openpgp`
  reads a P-256 key made by go-crypto and verifies a detached SHA-512 signature over a SHA256SUMS, and refuses altered bytes (as
  was done for RSA on 2026-12-10); then the existing e2e set `terraform` is run locally once with the new key. If both pass: a
  generated key is ECDSA P-256; an import takes ECDSA on P-256, P-384 or P-521 (the curves that library reads) and RSA from 3072
  bits; EdDSA stays refused. If either fails: no code, Q-TF-9 records the ECDSA option with what failed, and RSA is then forced
  by that client.

  **Why:** The owner's policy decides it once the oldest client is shown to read the key, and the library's source says it does.
  Keeping RSA here would be an exception to his policy that rests on effort alone, which is not mine to grant; following it
  costs a day, changes nothing a client must do, and takes about a second of RSA key generation out of the transaction that
  creates a repository. An operator's existing RSA publishing key stays importable, because HashiCorp's own registry takes RSA
  and DSA only.

  **Checked in the code by the decider:** Read internal/openpgp/secret.go (`GenerateRSA`, 3072 bits; `ParseSecret` and
  `checkImportRules` take EdDSALegacy and RSA only), internal/formatdata/terraform/keys.go:65-80 (`generateKey`, also the only
  caller of `GenerateRSA`; `openKey` at 115 opens the stored key through `ParseSecret` for every signature), rotation.go:122
  (import must be RSA), migration 00230 line 15 (`CHECK (algorithm = 1)`), api/openapi.yaml 56327 (`algorithm` enum `[rsa]`),
  terraform-signing-keys.ts:107 (the panel prints `RSA {{ bits }}`). In the module cache I read golang.org/x/crypto v0.23.0
  `openpgp/packet/public_key.go` (ECDSA keys on P-256, P-384, P-521 at 83-90, `ecdsa.Verify` at 539-542) and `signature.go`
  (ECDSA at 101, 165); the 2018 snapshot has the same, so the library of Terraform up to 1.5 reads and verifies ECDSA. Q-TF-9
  (terraform.md 1843) compared RSA with EdDSA only. The policy 'no RSA, a deviation the ecosystem does not force is a finding'
  stands in the review's brief (SECURITY_REPORT.md 579) and nowhere in rules.md or a security page.
  docs/security/terraform.md:170 says the key is generated in the transaction that creates the repository, and the generator's
  comment says it takes about a second. Pre-assessment right. Not run by anyone: a real Terraform 1.5.7 against an ECDSA key of
  Quader's.


## Not fixed by a change of its own

### SR-121: document

apk v3 indexes are signed with RSA, and an RPM remote takes SHA-1 as a file's only binding (holds as reported).

**Chosen:** No code. (1) docs/spec/formats/alpine.md Q-APK-4: add that the policy against RSA was weighed on SR-121: the v2
index forces an RSA key into every Alpine repository, a second key would not take RSA out of the repository, and it would give
the administrator two keys and two rotations and the client two key files; one key signs both indexes.
docs/security/repository-signing-keys.md, 'What this does not cover': a gap with a new `H-` id, 'An Alpine repository's v3 index
is signed with its RSA key', saying that apk 3 and OpenWrt would also take ECDSA P-256, that RSA 4096 over SHA-512 has no known
weakness, and that a break of RSA would break the v2 index of the same repository anyway. (2) docs/spec/formats/rpm.md, beside
H-4120: a gap with a new `H-` id, 'A file whose upstream names only a SHA-1 checksum is held to SHA-1': repomd.xml and primary
name one checksum per file; `sha` and `sha1` are taken because repositories written by older createrepo use them and dnf and yum
read them; to use it, somebody between the upstream and Quader needs a second file with the SHA-1 of one the upstream published,
a second preimage, for which no attack is known; an HTTPS upstream closes the position. The `rpm` row of the binding table in
docs/security/remote-repositories.md links the gap. docs/decisions.md follows the amended block.

**Why:** Neither half can be exploited, and each code change costs users more than it removes. For apk the format forces the RSA
key, so the policy's aim cannot be reached for the repository; what is left is a second key per repository against the owner's
rule of the plain path. For RPM a refusal would turn old but valid upstreams into 502 until an administrator finds a switch,
against 'no new setting unless nothing else closes it', to stop an attack nobody can carry out.

**Checked in the code by the decider:** apk: Q-APK-4 (alpine.md 1163-1177) chose one RSA 4096 key for both indexes and did not
weigh the policy; the spec's client table (alpine.md 82) records a run in which apk 3.0.12 took a v3 index signed by an RSA and
an ECDSA P-256 key with either key alone, and line 1167 that the v2 index takes RSA or DSA only. I did not re-read adb/sign.go;
the spec's own run answers the client question. RPM: internal/formats/rpm/repodata/upstream.go:45 `validChecksum` takes `sha`
and `sha1` (40 hex) beside SHA-2; `xmlRepoMD` has one `checksum` and one `open-checksum` per data element, so there is no
stronger hash 'offered beside it' to prefer, and the report's default of the setting has nothing to key on. Q-RPM-38 (rpm.md
1946) decided 'SHA-1 or SHA-2, no MD5'. Pre-assessment right on both halves.

## Notes

The decider: Everything here was read in the checkout at 49a4e7d59a; nothing was built, run or tested. - Not verified by anyone:
that PostgreSQL refuses the statements of SR-124 and SR-125 (documented behaviour; the two integration cases of SRL-ROWTEXT-1
show it); that Terraform 1.5.7 accepts an ECDSA signature of Quader's (I read the client's library, which has the code;
SRL-TFKEY-1 starts with the proof and falls back to documentation if it fails); the CPU time of one conda index scan. - SR-121
is documentation only and has no package. Its sentences stand on docs/security/repository-signing-keys.md, which SRL-TFKEY-1
also changes, so that builder can write them in the same change; otherwise they need a small documentation change of their own.
Two new `H-` identifiers are taken at landing. - The RSA policy. SR-118, SR-121 and SR-145 (another group) hang on the same
sentence of the owner, 'no RSA where the ecosystem does not force it', which stands only in the review's brief
(SECURITY_REPORT.md line 579) and in security-review/cryptography.md, not in rules.md or on a security page. My two answers
follow one reading: where RSA can leave without a cost to the user it leaves (Terraform), where the format forces an RSA key
into the repository anyway the one key stays and the exception is written down (apk). Whoever decides SR-145 should use the same
reading. I did not ask the owner about apk: a second key per Alpine repository would not remove RSA from it and runs against his
rule of the plain path; the amended Q-APK-4 shows him the choice, and he can object there. - SR-117 shares its rule with SR-273
and SR-310 (PyPI, Helm, RubyGems, pub), which are not in this group. I cut the Terraform part with SR-116 because both are small
and run the same gate; if the other group cuts a package for those four formats, the two share no file. - Where I left the
pre-assessment: SR-116 gets two checks before the write instead of a counting writer (the inspection's own two rules); SR-117's
provider publish is first decided on Quader's SHA256SUMS path before any byte; SR-123 has no lock for oversized indexes; SR-124
cleans the whole docs set at one hand-over (YAML escapes produce U+0000 too); SR-125 cleans in `readPackage` instead of `row`
and keeps the dependency rule out of the functions an upstream's index passes; SR-124 and SR-125 are a package of their own
instead of a part of SRF-TEXT-2. - Sizes: SRL-TF-1 S, SRL-CONDA-1 S, SRL-ROWTEXT-1 S (its gate is the larger part), SRL-TFKEY-1
M (the openpgp package, a migration, the API and one screen with renders). Test cost added: under 0.3 s of unit time, 0.3 s in
two integration areas, nothing on any e2e leg.

The first reader: Everything here was read; nothing was built, run or tested. - **Not verified:** that PostgreSQL refuses the
statements of SR-124 and SR-125 (its documented behaviour) and what status the caller gets; the CPU time of one conda index scan
and the size of Anaconda's linux-64 index; that Terraform 1.5.7 accepts an ECDSA signature made by Quader. For the last I read
the client's OpenPGP library, which has the code for it. - **Suspicions answered:** SR-116, SR-117 and SR-123 are now confirmed
by reading. In SR-123 the scan also repeats for the same missing name, because the format's gate runs before the engine's cache
of missing files. - **Beyond the report:** SR-116 also expands through long directory names, so the bound belongs on the whole
tar stream. SR-124 has two more places that write unchecked text: `collection_info` and the changelog. - **Crypto policy:** the
only place I found the owner's rule on RSA is the review's own brief (SECURITY_REPORT.md) and the cryptography inventory beside
it. It is not in rules.md or on a security page. If it is to decide SR-118, SR-121 and SR-145, it should be written there.
