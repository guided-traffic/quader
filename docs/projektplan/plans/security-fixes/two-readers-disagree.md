# Security fixes · Quader and a client read the same document differently

One group of [the plan of the security review's fixes](../security-fixes-plan.md): its planner's reading of each finding in the
code and its packages. The order across groups, what two groups share and what the orchestrator settled stand in the plan;
where this page and the plan differ, the plan holds.


Read at `089f8c4ae3` on main (2026-12-23). Read only: nothing was built, tested or measured, and no client was run. What a client does
was read in the client's own source (downloaded that day, listed under Notes); every such statement is marked **read, not run**, and the
section "What the builder proves with the real tool" of each package names the run that turns it into a fact.

## Verdicts

| Finding | Verdict | Read at | Note |
|---|---|---|---|
| SR-022 | holds | `internal/formats/conda/condapkg/record.go:61` `ParseIndex`, `:295` `writeObject`, `:324` `compact`; `internal/formats/untrusted/json.go:61` `UnmarshalJSON`; `internal/formats/conda/repodata/repodata.go:48` `Writer.Add` | Invalid UTF-8, half a surrogate pair and a nested name used twice go byte for byte into the subdir's `repodata.json`. Wider: an optional member of a wrong kind (`timestamp` as a text) is kept too, and rattler's record is a typed struct (read, not run). `run_exports.json` passes the same `compact` (`package.go:109`). |
| SR-023 | holds | `internal/formats/conda/repodata/merge.go:142` `entry`, `:174` `recordName`; `repodata.go:229` `record`; used by the virtual's merge, `internal/formats/conda/delivery.go:179` and `build.go:270` | conda, libmamba, libsolv and rattler all take member names exactly (read, not run). `version` and `build` are never compared with the file name. The shard path is sound (`shards.go:499` `eachMember`). |
| SR-057 | holds, wider than reported | `internal/formats/conda/remote.go:371` `checkClassic` (loop ends at the first `info`), `repodata.go:194` `topMember`; `handlers_remote.go:154-223` sends the stored bytes | Neighbouring case, not in the report: since mamba 2.10.0 (2026-10-23) a **record's own** `url`, or the first of `urls`, is the package's address (`helpers.cpp`; absent in 2.8.1 and 2.9.0; read, not run). Neither the classic index nor a shard is checked for it. No record of two public indexes carries one (Notes). |
| SR-058 | holds differently | `internal/formats/untrusted/zip.go:541-549`, `tar.go:275-282`; `internal/formats/vsx/vsix/vsix.go:125` `member` | **For a `.vsix` it is worse than reported and does not need a case-insensitive disk.** VS Code drops the literal text `extension` (no slash) from the front of an entry's name before it writes it, and its zip library reads `\` as `/` and prefers an entry's Unicode Path field (0x7075) to its name (read, not run). Quader compares the plain name only. **For the other formats** the report's fix, folding every name, would refuse real archives; only the members a format reads by name need the rule. |
| SR-059 | holds, wider than reported | `internal/formats/rpm/remote.go:116` `PrepareFill`, `:158` (skips an entry with a base), `:176` `Rewrite`; `internal/formatdata/rpm/remote_parse.go:263-287`; no `FillInspector` in the adapter | The same bypass exists as an absolute `href` (`://`) without any `xml:base`: dnf5 takes such a location as an address (read, not run). libsolv reads `location` in `filelists` and `other` as well. Fedora 43 also names a `primary_zck`, which librepo prefers and Quader does not read. |
| SR-060 | holds, the suspicion is confirmed in apk's source | `internal/formats/apk/remote.go:166-215`, `merge.go:36` `readIndexFile`, `:126-128`, `:159`; `adb/decode.go:112` | `apk-mkndx(8)`: a spec containing `://` "is considered an absolute URL"; `database.c` uses it in place of the repository's URL and checks nothing when it loads the index (read, not run). |
| SR-194 (rider) | holds | `internal/formats/untrusted/json.go:17-78` | The reader's contract, not a hole by itself. The report's fix (strict for every caller) would refuse real upstream documents; see SRF-CONDA-1. |
| SR-119 (rider) | holds, the suspicion is confirmed in libsolv's source | `internal/formats/rpm/repodata/upstream.go:192-245`; `internal/formatdata/rpm/virtual_build.go:454-465` | libsolv keeps the base of any `location` that has one and the `href` of the last (`repo_rpmmd.c:820-838`; read, not run). The virtual relocates one span and signs the other as it came. |
| SR-115 (rider) | holds | `internal/formats/apk/version/dependency.go:79` `check`, `:129` `FromMatch`; `dirindex/dirindex.go:113`; `internal/formatdata/apk/build.go:200` | A dependency name with an operator is stored and then stops the directory's index. |
| SR-238 (rider) | holds | `internal/formats/vsx/vsix/vsix.go:156-174` `readPackage`, `:210` `rawManifest` | |
| SR-120 (rider) | holds | `internal/formats/ansible/collection/archive.go:345` `manifestDoc`, `:460` `filesDoc` | |
| SR-241 (looked at, not taken) | does not hold for `transport-options` | `internal/formats/composer/rewrite.go:264`; Composer's `ArrayLoader.php:320`, `ComposerRepository.php:229` | Composer applies the key only when its loader is built with `loadOptions`; a repository builds it without (read, not run). The report should say so. The other two keys (`installation-source`, `default-branch`) were not followed. |

## Packages

### SRF-VSX-1: A VS Code extension whose archive could unpack to another package.json than the one Quader checked is refused

- **Findings:** SR-058 for `.vsix` files (riders: SR-238)
- **Size:** M: a small guard in the shared zip reader, its use in one format, and the proof with a real editor.
- **What is built:**
  1. **The rule.** A member a format finds by name has exactly one spelling in the archive. An entry a client could write to the same
     place under another spelling refuses the archive: `400 vsx_invalid_package` at a publish, `502 upstream_package_mismatch` at a fill.
  2. **The guard**, in `internal/formats/untrusted`: a value built from the names a format reserves, as `path.Match` patterns of whole
     names in which `*` is one segment (`extension/package.json`, `*/PKG-INFO`). It is shown each entry's names and refuses one that equals
     a reserved name, or one of its parent folders, only after folding (NFC, then lower case), and a second spelling of a reserved name.
     It is one rule for a zip (`ZipReader`: over the entries, after opening) and for a tar (a `TarOption`, checked in `admit`); this
     package builds the zip side, SRF-ARCHIVE-1 the tar side. The sibling that already has the rule for one name: npm's
     "differs from package.json only in letter case" (`npm/tarball/tarball.go:452`).
  3. **An entry's names** are what a client may take for it: the header's name with `\` read as `/`, and the name of an Info-ZIP Unicode
     Path field (0x7075), which `centralReader.next` reads from the extra field it already holds and today ignores. The field is not
     refused by itself: `zip` writes it for names outside ASCII.
  4. **The editor's own path.** `vsix.go` adds one check of its own: a top-level entry whose name begins with `extension` is
     `extension.vsixmanifest` or lies below `extension/`; anything else is refused. Both checks run in `Read`, so publish and fill
     share them, and `ReadAssets` reads only archives that passed.
  5. **Rider SR-238.** `package.json` is read with exact member names by the JSON object reader of SRF-CONDA-1, `publisher`, `name`,
     `version` and `engines` at most once; `Metadata` and `Identity` are read as lists and two are refused, as Maven's `rawProject` does.
- **Decisions** (the development agent's; recorded as Q-ARCH and Q-VSX blocks):

  *Which names may not differ only in letter case*

  | Option | For | Against |
  |---|---|---|
  | (a) No two names of any archive (the report's fix) | one line in two readers | refuses archives that exist: Linux headers hold `xt_CONNMARK.h` beside `xt_connmark.h`, shrunk Java archives `a.class` beside `A.class` [own knowledge, not checked]; it protects files Quader never looks at |
  | (b) Only the members a format reads by name, and their parent folders (**recommended**) | exactly the files on which Quader's checks rest; no real archive refused | each format names its members |
  | (c) Nothing in the reader, a check in each format | no shared code | eight copies of a rule that is easy to get half right, as this finding shows |

  (b). NuGet and Go keep their own whole-archive fold: their ecosystems demand it.

- **Where:** `internal/formats/untrusted/zip.go` (`centralReader.next`, `ZipEntry`, a new file for the guard);
  `internal/formats/vsx/vsix/vsix.go` (`Read`, `member`, `readPackage`, `rawManifest`).
- **Tests:** all unit, under 2 KB each, microseconds.
  - `untrusted`: the guard's table: a folded name, a folded parent folder, a backslash, a Unicode Path field, a decomposed letter; and what passes: two other names that differ only in case.
  - `vsx/vsix`: `Read` refuses each of the four spellings and a second `Identity`, `Publisher` beside `publisher` reads as `publisher`; the two committed files of `vsce` still pass.
  - No new integration test: the refusals' codes and events are covered by the existing cases of `vsxlocal` and `vsxremote`.
- **What the builder proves with the real tool:** with code-server (the image of the e2e set `vsx`, `test/e2e/vsxclients/build.sh`),
  installing from a file, that the installed folder's `package.json` is the later entry for: the missing slash, the backslash, the Unicode
  Path field, and letter case on a volume that ignores case. Files are built from the committed `vsce` package with harmless content (another
  description). Each run once; editor version and result go into the table "Client behaviour" of `vsx.md` as [V-run]. A spelling the editor
  does not follow is still refused, and the page says so. Also once: the new `Read` over about twenty popular extensions of open-vsx.org, to show that none is refused.
- **Gate:** `vsxlocal`, `vsxremote`, `signatures`, `conventions`; the unit tests of every `NewZip` caller.
- **Docs:** `docs/spec/formats/vsx.md` R-VSX-014, R-VSX-028, a new decision block (free from Q-VSX-117); `docs/spec/architecture.md` R-ARCH-028
  (the bullet on entries two readers could resolve differently), a new block (free from Q-ARCH-1554); `docs/security/remote-repositories.md`
  (the row of `InspectFill` refusals); `docs/manual/formats/vsx.md` one sentence. No `H-` gap touched.
- **Depends on / collides with:** uses the JSON object reader of SRF-CONDA-1; if this package goes first, it adds that function and
  SRF-CONDA-1 takes it. SR-040's package changes `centralReader`, `openZip` and `checkLocal` of the same `zip.go`: land SR-040 first where possible, else
  the second rebases. SRF-CONANLINK-1 (superlinear-work) touches `tar.go`, not this package. None with SR-001, SR-002, SR-003-004, KEY-LIST.
- **For the owner:** none

### SRF-APKSPEC-1: An Alpine package index that sends apk to another server is refused

- **Findings:** SR-060 (riders: SR-115)
- **Size:** S: one check in one function that both the remote and the virtual already use, one in the dependency grammar.
- **What is built:**
  1. `readIndexFile` (`merge.go:36`) holds a v3 index's `pkgname-spec` to a relative pattern: empty, or without `://`, a leading `/`, a
     backslash, a control character, an empty or `..` segment, and at most 1,024 bytes. Else `502 upstream_error` with the reason, as any
     index that does not parse (Q-APK-42). The function is the one road of a remote's fill (`verifyIndex`) and of a virtual's merge, so
     the merge can no longer sign such a value.
  2. The stored index stays served while the upstream's new one is refused (R-REPO-029).
  3. **Rider SR-115.** `Dependency.check` refuses `<`, `>`, `=` and `~` in a name, so that `FromMatch` accepts only what `ParseDependency`
     reads back. No branch in `dirindex.Render` for a row that does not read: with the round trip held at the door there is none.
- **Decisions** (the development agent's, a Q-APK block):

  | Option | For | Against |
  |---|---|---|
  | (a) Refuse the index (**recommended**) | the remote passes the index byte for byte under the distribution's signature, so it cannot be changed; the reason is shown where a failed fill is shown | a distribution that wrote an absolute spec could not be used through Quader; Alpine writes a relative one, OpenWrt none (alpine.md) |
  | (b) Serve it with the spec replaced | works for such a distribution | breaks the distribution's signature, which clients check (R-APK-015) |
  | (c) Drop it in the merge only | the virtual is safe | the remote itself stays open |

- **Where:** `internal/formats/apk/merge.go` (`readIndexFile`), `internal/formats/apk/version/dependency.go` (`check`).
- **Tests:** unit, about 1 KB, milliseconds: `readIndexFile` with an absolute spec, `..`, a leading slash, an over-long one (each `502`),
  the relative spec Alpine writes and an empty one (each read); the round trip `ParseDependency(d.String()) == d` for every dependency
  `FromMatch` accepts, over a short seed list. The merge needs no case of its own.
- **What the builder proves with the real tool:** in the pinned image of `adb/testdata/make-fixtures.sh` (apk-tools 3.0.12), one index
  written by `apk mkndx --pkgname-spec` with an absolute address on a second local server: `apk fetch` asks that server. The index is
  committed as the unit fixture (under 1 KB). A second one with `..` shows how apk resolves it; the rule refuses it either way. Once: the reader over
  Alpine 3.25 and edge `main`, `community` and OpenWrt 25.12 `base`, to show that no real index is refused by either rule.
- **Gate:** `apklocal`, `apkremote`, `apkvirtual`, `conventions`
- **Docs:** `docs/spec/formats/alpine.md` R-APK-004, R-APK-015, R-APK-018, the row on `pkgname-spec` in its client table, a new block (free
  from Q-APK-81); `docs/developer/apk.md:211`; `docs/security/remote-repositories.md` (the refusals of a remote's documents). No `H-` gap touched.
- **Depends on / collides with:** SR-017, SR-121 (`adb/decode.go`, `adb/sign.go`) and SR-054 (`apkindex`) are other files of the same
  format: no shared function. None with the builders at work or KEY-LIST.
- **For the owner:** none

### SRF-CONDA-1: One uploaded conda package can no longer break a channel's index, and a virtual channel takes each package only from the member it belongs to

- **Findings:** SR-022, SR-023 (riders: SR-194)
- **Size:** M: a shared JSON reader of about a hundred lines and its use in three functions of one format.
- **What is built:**
  1. **The shared reader**, `internal/formats/untrusted/json.go`, on the standard library's `encoding/json/jsontext`, always after `CheckJSON`:
     - `JSONObject(data, limits)` returns an object's members by their exact names and refuses a name used twice at that level. A
       document in which only a nested object repeats a name is read: hand-written `package.json` files do that.
     - `CompactJSON(data)` returns a value without white space and refuses what two parsers read differently, at every level: bytes that
       are no UTF-8, half a surrogate pair, a name used twice. (`jsontext.Value.Compact` allows the first and the last unless told
       otherwise; both options must be set.)
     - The comment of `UnmarshalJSON` says what it does not promise and who must not use it: a caller that decides an identity, a right or an address on
       the result while a client reads the same bytes.
  2. **Uploads (SR-022).** `ParseIndex` reads `index.json` with `JSONObject` and keeps each member through `CompactJSON`; `run_exports.json`
     too. A refusal is `400 conda_invalid_package` and names the member.
  3. **Members that would redirect or replace** what Quader writes are left out of the record, as `md5` and `size` are today: `url`, `urls`, `fn`.
  4. **Kinds.** The optional members the clients' readers type are held to their kind when present and not null: `timestamp` an integer;
     `license_family`, `features`, `python_site_packages_path` texts; `track_features` a text or a list of texts; `purls`, `flags` lists of texts;
     `extra_depends` an object of lists of texts. Any other member is kept as it is.
  5. **Records of an upstream (SR-023).** `Reader.record` compacts with `CompactJSON`; such a record refuses the document, as one that is no
     JSON does today. `recordName` becomes `recordIdentity`: `name`, `version` and `build` by exact names, all three equal to the file name's,
     and `subdir` and `fn` too where the record has them. A record that differs is left out and counted as `Unreadable`. Merge, filtered
     remote and build use that one function already.
- **Decisions** (the development agent's; a Q-ARCH block for the reader, a Q-CONDA block for the records):

  *How strict the shared JSON reading is*

  | Option | For | Against |
  |---|---|---|
  | (a) `UnmarshalJSON` strict for all of its about 60 callers | one place | refuses upstream documents that every client reads; most callers only show what they read |
  | (b) A second reader for callers that decide on what they read (**recommended**) | strict where a decision rests on it; exact names give Quader the client's reading instead of a refusal | each such caller must be moved |
  | (c) A scan of our own for repeated and folded names | no new import | a third such scan beside OCI's, Ollama's and Composer's |

  (b). A name that differs only in letter case is **not** refused here: conda, npm, VS Code, Cargo and PHP read exact names, so reading
  exactly is reading what they read. The readers of OCI, Ollama and Composer documents keep their own rules (Go clients fold names).

  *A record whose identity is not its file name's*

  | Option | For | Against |
  |---|---|---|
  | (a) Leave the record out and count it (**recommended**) | today's rule (R-CONDA-018), widened | the count is the only sign |
  | (b) Refuse the member's index | loud | one bad record takes a channel away |

- **Where:** `internal/formats/untrusted/json.go`; `internal/formats/conda/condapkg/record.go` (`ParseIndex`, `decode`, `compact`),
  `condapkg/package.go` (`keep`); `internal/formats/conda/repodata/repodata.go` (`record`), `repodata/merge.go` (`entry`, `recordName`).
- **Tests:** all unit, bytes, microseconds.
  - `untrusted`: one table for both functions (exact names, a repeated name at the top and nested, a byte 0xFF, half a surrogate pair, a whole pair).
  - `condapkg`: a member with each of the three faults, a `timestamp` as text, `url` in `index.json` absent from the record; for every seed `ClassicJSON()` passes `CompactJSON`.
  - `repodata`: `Merge` over records with `name` twice, `name` beside `Name`, another `version`, another `build`: the first refuses the document, `Name` is ignored, the last two are `Unreadable`.
- **What the builder proves with the real tool:** in the conda client image: (1) conda, mamba and pixi each fail on a subdir whose index
  holds a text that is no UTF-8, and which of them on a wrongly typed `timestamp`; (2) which package each installs from a record with `name` twice and with
  `Name` beside `name`. Once: the new reader over conda-forge `linux-64` and `noarch` and bioconda `linux-64` (downloaded, not
  committed): the number of records refused and left out, expected none, and the time against today's 5.1 s for noarch in two passes (Q-CONDA-30).
- **Gate:** `condalocal`, `condaremote`, `condavirtual`, `conventions`
- **Docs:** `docs/spec/formats/conda.md` R-CONDA-005, R-CONDA-007, R-CONDA-017, R-CONDA-018, the text at line 727 on what a client reads,
  Q-CONDA-27, a new block (free from Q-CONDA-76). **Q-CONDA-32 is out of date:** it says that `jsontext` needs an experiment flag in Go 1.27.5; in
  this toolchain both packages are part of the standard library without one. Its choice, the streaming scanner, stays for its other
  reason: a value is bounded before it is held. `docs/spec/architecture.md` R-ARCH-028 (the list of helpers), a new block;
  `docs/developer/conda.md`. What was H-4054 (conda.md) is a sentence of R-CONDA-018; it names the wider comparison. The manual needs nothing.
- **Depends on / collides with:** SRF-CONDA-2 changes `repodata.go` after it. SR-123 (`conda/remote.go`): no shared function. SR-120, SR-238 and the
  findings under "Not planned" use its reader. None with the builders at work or KEY-LIST.
- **For the owner:** none

### SRF-CONDA-2: A conda channel that sends clients past Quader for its files is recognised wherever its index says so

- **Findings:** SR-057
- **Size:** M: the check itself is small; reading half a gigabyte at a fill has to be measured, and shards get the same rule.
- **What is built:**
  1. **The rule.** What a remote stores and passes on names no address of its own: no non-empty `base_url`, `url` or `urls`, at any depth of the
     document. It is refused with `502` and the reason Q-CONDA-43 gives today; the stored copy stays.
  2. **The classic index is read to its end** in `checkClassic`: a second `info` or section is refused (the reader does that, it was only never
     reached), `info` is read with `JSONObject`, a repeated `base_url` is refused. Members the reader passes over today (`v3` and whatever comes) are
     walked for the three names, because their records may carry an absolute `url` too (rattler reads `v3.whl`; read, not run).
  3. **Shards.** `holdShard` refuses a shard in which a record carries `url` or `urls`. A shard's name is the hash of its bytes, so it cannot be
     rewritten. The shard index's two bases are rewritten already (`RewriteIndexBases`).
  4. **What Quader writes** (merge, filtered index, build): a record with one of the two members is left out and counted, by `recordIdentity`.
- **Decisions** (the development agent's, a Q-CONDA block):

  *Where the classic index is checked*

  | Option | For | Against |
  |---|---|---|
  | (a) The whole document at the fill, once per changed index (**recommended**) | nothing unchecked is ever stored; a `304` costs nothing | seconds of one core per changed index: noarch takes 5.1 s for two passes [measured, Q-CONDA-30], so perhaps half of that here [estimate] |
  | (b) While it is sent | no wait at the fill | the client has the bytes before the verdict |
  | (c) Always serve an index Quader writes | the address members simply disappear, and H-4103 closes | seconds of CPU for every request, or a stored build for every channel; the upstream's bytes and validators are lost |

  (a). If the measured pass takes more than about 5 s for conda-forge `linux-64`, the builder makes the walk cheaper (a scan for member names, compaction only
  where one is found) before thinking of (c).

- **Where:** `internal/formats/conda/remote.go` (`checkClassic`), `remote_fill.go` (`holdShard`), `repodata/repodata.go` (a pass that yields no
  records), `repodata/merge.go` (`recordIdentity`).
- **Tests:** all unit, bytes, microseconds: `checkClassic` over a second `info` behind the records, `base_url` twice in one `info`, a record with `url`, one with `urls`,
  a `url` inside `v3`, and the harmless document; `holdShard` with a record that has `url`. The `502` itself is covered in `condaremote` today.
- **What the builder proves with the real tool:** in the conda client image, with mamba at 2.10.0 or later beside the 2.9.0 of the image: from which server conda, both
  mambas and pixi fetch when (1) a second `info` names a base, (2) one `info` names it twice, (3) a record has `url`, in the classic
  index and in a shard. The table "Client behaviour" of `conda.md` gets the answers with their versions. Once: the full pass over
  conda-forge `linux-64` (62 MB compressed, 484 MB decompressed): seconds and memory; and the three names over the same index, conda-forge's shards
  of some twenty names, bioconda and one vendor channel, expected absent.
- **Gate:** `condaremote`, `condavirtual`, `conventions`
- **Docs:** `docs/spec/formats/conda.md` R-CONDA-012, R-CONDA-013 (the sentence "reads the top-level `info` member while it stores it"), R-CONDA-014,
  Q-CONDA-42, Q-CONDA-43, a new block; the measured time in R-CONDA-013. **H-4103** (conda.md) stays open and is widened: such a channel is still not served,
  now also for `url` and `urls`. `docs/security/remote-repositories.md` (line 213 and the list of refused documents); `docs/manual/formats/conda.md`: one sentence on
  what a `502` of this kind means and that the remote can be pointed at the base itself.
- **Depends on / collides with:** after SRF-CONDA-1 (same `repodata` files, uses `JSONObject` and `recordIdentity`). SRF-PROXY-1 (bounds-and-validation) changes the
  engine's bounds, not this adapter. None with the builders at work or KEY-LIST.
- **For the owner:** none

### SRF-RPMBASE-1: An RPM repository whose metadata sends dnf or zypper to another server is refused instead of passed on

- **Findings:** SR-059 (riders: SR-119)
- **Size:** M: one scanner, one new hook of the remote, one rule in the reader the virtual uses.
- **What is built:**
  1. **`repomd.xml`.** `checkPair` refuses a pair in which a `data` entry has an `xml:base` or a `location` with `://`. As with a bad signature, the stored
     snapshot stays; without one the answer is `502` with the reason.
  2. **The metadata files.** Every XML file below `repodata/` is scanned once when it is filled: a `location` element with a non-empty `xml:base`, or
     with an `href` that contains `://`, refuses the file (`502`). It applies to whichever file holds the element, because libsolv reads
     `location` the same way in `filelists` and `other`. Files whose names carry a digest get it through a `FillInspector` that streams (the
     client receives the file while it arrives, the refusal comes before its last bytes); the others through `PrepareFill`.
  3. **The scan** reads the decompressed stream tag by tag without building XML: it skips comments and CDATA, resolves character references
     in the two attributes, and refuses what would blind it: a document type declaration, an encoding other than UTF-8 or ASCII. A file whose content is not XML
     (`modules.yaml`, a product certificate, a database) passes. A file that `repomd.xml` names as `primary`, `filelists` or `other` and that Quader cannot decompress is refused.
  4. **What keeps working:** a relative `href`, also one with `..`, which stays on Quader's host; files with other namespace prefixes.
  5. **Rider SR-119, and one rule for parse and merge:** `ReadPrimary` refuses a second `name`, `arch`, `version`, `checksum` or `location` of a package and a
     `location` with a base. The branches that silently drop such packages (`virtual_build.go:454`, `remoteRow`) go: nothing can reach them.
- **Decisions** (the development agent's, a Q-RPM block):

  *What a remote does with such a repository*

  | Option | For | Against |
  |---|---|---|
  | (a) Refuse it with the reason (**recommended**) | the remote passes signed metadata byte for byte (Q-RPM-18), so it cannot change them; the same answer as conda's (Q-CONDA-43) | a repository written with `createrepo_c --baseurl` no longer works through Quader; the way out is a remote at that base |
  | (b) Rewrite the metadata and sign with Quader's key | such a repository works | gives up Q-RPM-18 for every client that checks the distribution's key |
  | (c) Pass it on and only show a warning | nothing breaks | the gates, the digest check and the audit are skipped, which is the finding |

  *How the files are examined*

  | Option | For | Against |
  |---|---|---|
  | (a) A scan for the one element (**recommended**) | cost close to decompression alone [estimate]; does not refuse files with other namespace prefixes | a small lexer of its own |
  | (b) The XML reader of the parse | no new code | several times slower over Fedora's `primary` (191 MB) and `filelists`; refuses files clients read today |
  | (c) Only in the background parse | no wait | the parse comes after the client |

- **Where:** `internal/formats/rpm/repodata/` (a new file for the scan; `upstream.go`: `token`, `done`); `internal/formats/rpm/remote.go` (`PrepareFill`,
  `InspectsFill`, `StreamsFill`, `InspectFill`), `remote_snapshot.go` (`checkPair`); `internal/formatdata/rpm/virtual_build.go:454`, `remote_parse.go` (`remoteRow`).
- **Tests:**
  - Unit, `rpm/repodata`: the scan's table (a base, an absolute `href`, one written with a character reference, single quotes, inside a comment, another encoding, a declaration, `..`) and `ReadPrimary` with each element twice. Bytes, microseconds.
  - Unit, `rpm`: `checkPair` with a base in `repomd.xml`; the fixture of `createrepo_c` below through `InspectFill` and through `PrepareFill`. About 2 KB, milliseconds.
  - Integration, one subtest in `rpmremote`: the stub's `primary` with a base is `502` with the reason and is not stored, since the hook is new for this format. 2 KB, under a second.
- **What the builder proves with the real tool:** (1) `make-fixtures.sh` gets one more run of `createrepo_c --baseurl` over the committed package; its `primary` is the
  fixture. (2) In the three RPM client images (dnf 4, dnf5, zypper): from which server each fetches for a base in `primary`, a base in `repomd.xml` and an absolute `href`. zypper
  was not checked in source at all. (3) Whether Fedora's dnf5 reads `primary_zck` when `repomd.xml` names it: this decides SRF-RPMZCK-1. (4) Once, over Fedora 43 `Everything`, Rocky 10,
  EPEL 10, openSUSE Tumbleweed and Docker's repository: no file refused, seconds per file for the largest `primary` and `filelists`.
- **Gate:** `rpmlocal`, `rpmremote`, `rpmvirtual`, `conventions`
- **Docs:** `docs/spec/formats/rpm.md` R-RPM-015, R-RPM-016, R-RPM-019 (line 908: "a remote member's package with an `xml:base` is left out" becomes "its index is refused"),
  a new block beside Q-RPM-18 (free from Q-RPM-205). **New gaps** (free from H-4753) on `rpm.md`: a repository whose metadata name another base is not served; a zchunk
  `primary` is passed on unread, until SRF-RPMZCK-1. H-4014 stayed then; GAP-51c closed it on 2026-12-26. `docs/security/remote-repositories.md` lines 182 and 225 ("no hook" is no longer true);
  `docs/security/repository-model.md:379`; `docs/developer/rpm.md:445`; `docs/manual/formats/rpm.md` one sentence.
- **Depends on / collides with:** SR-021's package changes `remote_parse.go`: here one hunk in `remoteRow`, whoever lands second rebases. SR-020 (`attached.go`) and
  SRF-HOST-1 (`rpm/upload.go`): other files. None with the builders at work or KEY-LIST.
- **For the owner:** none. Worth one line to him in the release notes: a vendor repository written that way worked until now, because its packages went past Quader.

### SRF-ARCHIVE-1: A package whose metadata file has a twin that differs only in letter case is refused in every format

- **Findings:** SR-058 for the other formats (riders: SR-120)
- **Size:** M: the guard's tar side, one line in each of eight readers, exact reading of two Ansible documents.
- **What is built:**
  1. The guard of SRF-VSX-1 as an option of the tar reader, checked in `admit`, and its use by every reader that takes facts from a member it finds by name:

     | Format | Reserved names |
     |---|---|
     | PyPI | `*.dist-info/METADATA` of a wheel, `*/PKG-INFO` of a source distribution |
     | Cargo | `<name>-<version>/Cargo.toml` |
     | pub | `pubspec.yaml` |
     | CRAN | `<package>/DESCRIPTION` |
     | Composer | `composer.json`, `*/composer.json` |
     | Helm | `*/Chart.yaml`, `*/requirements.yaml` |
     | Ansible | `MANIFEST.json`, `FILES.json`, `meta/runtime.yml` |
     | Conda | `info/index.json`, `info/run_exports.json`, `info/about.json` |

  2. **Not listed, and why:** npm, NuGet and Go have the rule; Conan compares every member with its own list; a Java program reads a jar in place and never unpacks it; RubyGems and
     Hex packages have a fixed set of members at the top; a Terraform module has no member from which Quader takes who it is. The builder checks these six sentences in the code and writes them into the decision block.
  3. **Rider SR-120.** `MANIFEST.json` and `FILES.json` are read with `JSONObject`, their known members once and by exact name; the kept members of `collection_info`
     go through `CompactJSON`. Refusals keep `ReasonManifestInvalid` and `ReasonFilesInvalid`.
- **Decisions:** none new; the choice is SRF-VSX-1's.
- **Where:** `internal/formats/untrusted/tar.go` (`admit`, `TarOption`); `pypi/dist/metadata.go`, `cargo/crate/crate.go`, `pub/archive/archive.go`, `cran/pkgfile/pkgfile.go`,
  `composer/archive/archive.go`, `chartarchive/chartarchive.go`, `ansible/collection/archive.go`, `conda/condapkg/package.go` (all below `internal/formats/`).
- **Tests:** unit only, bytes, microseconds: the tar side of the guard in `untrusted` once; one row in each of the eight readers' existing refusal tables, which shows that
  the reader reserves its names; the two Ansible documents with a second spelling of `collection_info` and of `files`. A format added later adds one such row, nothing else.
- **What the builder proves with the real tool:** nothing per client. That two such names become one file is a property of the file system, and the refused archive is one no
  packer on Windows or macOS can have made. Once: the new readers over a few hundred real packages of each public registry's most used names, or over the archives the owner's installation
  has cached, expected none refused.
- **Gate:** `pypilocal`, `pypiremote`, `cargolocal`, `cargoremote`, `publocal`, `pubremote`, `cranlocal`, `cranremote`, `composerlocal`, `composerremote`, `helmlocal`, `helmremote`, `ocilocal`
  (charts in OCI use the same reader), `ansiblelocal`, `ansibleremote`, `condalocal`, `condaremote`, `signatures`, `conventions`
- **Docs:** R-ARCH-028 (its sentence on entries two readers could resolve differently names the rule once for all formats); one row in each format page's list of refusals; R-ANS-010.
  **H-4051** (conda.md: the content of a conda package beside `info/` is not read) stays and covers a twin that lies there.
- **Depends on / collides with:** after SRF-VSX-1 (the guard) and SRF-CONDA-1 (the JSON reader, `condapkg/package.go`). SRF-CONANLINK-1 changes `admit` in `tar.go`: two hunks, whoever
  lands second rebases. SRF-GEMSIDX-1, SRF-LISTS-1 and SRF-ANSDOC-1 touch other files of these formats. None with the builders at work or KEY-LIST.
- **For the owner:** none

### SRF-RPMZCK-1: The compressed-in-pieces package list Fedora serves is examined like every other

- **Findings:** the rest of SR-059 (no finding of its own)
- **Size:** L: a reader for a format the code does not have yet.
- **What is built:** a bounded, streaming reader of zchunk files (header with its checksums, the dictionary chunk, then Zstandard chunks) in `internal/formats/rpm/repodata`, built on
  the Zstandard reader the module already uses; `Decompress` takes `.zck`, and the scan of SRF-RPMBASE-1 then covers `primary_zck`, `filelists_zck` and `other_zck` with no further rule. Quader still writes none (H-4007).
- **Decisions** (the development agent's):

  | Option | For | Against |
  |---|---|---|
  | (a) Read it (**recommended** if the run of SRF-RPMBASE-1 shows that dnf5 takes `primary_zck`) | the rule holds for Fedora's own clients | a reader of perhaps 300 lines [estimate] |
  | (b) Refuse a root that names one | no code | Fedora 43 names one, so Fedora would stop working |
  | (c) Leave the documented gap | nothing to build | for Fedora's roots SR-059 stays open, and their metadata are unsigned (H-4001) |

  SRF-RPMBASE-1's run (2026-12-24) showed that dnf5 and zypper take the file and dnf 4 does not, so (a) is built and H-4987 closes with it.
- **Where:** `internal/formats/rpm/repodata/stream.go` (`Decompress`), a new file beside it.
- **Tests:** unit: a fixture written by the `zck` tool from the committed `primary` (under 3 KB) reads to the same bytes; a damaged header, a chunk larger than declared and a total above the bound are refused; a short fuzz seed list. Milliseconds.
- **What the builder proves with the real tool:** the fixture above, and once Fedora 43's `primary_zck` against its `primary`: equal content, seconds. Whether Fedora's files use a dictionary was not looked at.
- **Gate:** `rpmremote`, `rpmvirtual`, `conventions`
- **Docs:** `rpm.md` R-RPM-016, a Q-RPM block; the zchunk gap SRF-RPMBASE-1 opened is closed; `docs/security/repository-model.md:379` loses `primary_zck` (a root that has only that file becomes readable; `primary_db` stays).
- **Depends on / collides with:** after SRF-RPMBASE-1. SR-122 (`untrusted/zstd.go`) is the reader below it: no shared hunk.
- **For the owner:** none

## Order

1. **SRF-VSX-1** first: by the client's source it needs no special disk, and the installed extension then is not the one whose publisher Quader checked. If SR-040's
   package is ready, that lands just before it.
2. **SRF-APKSPEC-1**: half a day, closes a remote and a virtual at one place.
3. **SRF-CONDA-1**, then **SRF-CONDA-2** (same files).
4. **SRF-RPMBASE-1**: may run beside the conda packages, no shared file.
5. **SRF-ARCHIVE-1**: needs 1 and 3; the mildest effect.
6. **SRF-RPMZCK-1**: directly after SRF-RPMBASE-1, whose run asks for it.

With two builders: VSX-1, CONDA-1, CONDA-2, ARCHIVE-1 in one line, APK-1, RPM-1, RPM-2 in the other. The JSON object reader is the one shared piece between VSX-1 and CONDA-1: whichever starts first adds it.

## Not planned

- **SR-239** (Cargo, Low), **SR-240** (npm, Low), **SR-317** (pub, Info): the same cause, but in files no package above changes, and by the report no content passes a gate in any
  of them. Each is an hour or two once `JSONObject` exists. Best as one small package with SR-108 and SR-109, which sit in the same npm functions, or with the package that takes those two.
- **SR-241** (Composer): does not hold for `transport-options` (Verdicts). The report should be corrected; dropping the keys a local does not carry either is a tidy one-line change for whoever next works in `rewriteEntry`.
- **SR-040** (the shared zip reader): another group; only the collision is named here.
- **SR-111, SR-122, SR-123, SR-125, SR-172**: looked at because they share a format or a file; other functions, other causes.
- **Quader's own index for a conda channel with a base** (would close H-4103): a feature, not a fix.

## Notes

- **What rests on reading a client's source.** Read on 2026-12-23, none was run:

  | Claim | Source read | Proven by |
  |---|---|---|
  | VS Code drops `^extension` and writes entries in order | `src/vs/base/node/zip.ts`, `extensionManagementService.ts:648` | SRF-VSX-1 |
  | its zip library reads `\` as `/` and prefers field 0x7075 | `yauzl` `index.js` (`getFileNameLowLevel`), master; which version the editor ships was not checked | SRF-VSX-1 |
  | apk takes a spec with `://` as an address | `apk-mkndx(8)`, `database.c:660-680`, `:1486-1489` | SRF-APKSPEC-1 |
  | conda: the last of two members, exact names, `info.base_url` | `conda/core/subdir_data.py` | SRF-CONDA-1, -2 |
  | mamba: first match, `base_url` only with `repodata_version` 2, a record's `url` since 2.10.0 | `libmamba` `helpers.cpp` at 2.8.1, 2.9.0, 2.10.0 | SRF-CONDA-2 |
  | rattler types its optional members | `rattler_conda_types` `repo_data` | SRF-CONDA-1 |
  | libsolv: a base of any `location`, the `href` of the last | `repo_rpmmd.c:820-838` | SRF-RPMBASE-1 |
  | dnf5: `://` in a location is an address, the base is passed to the download | `package_downloader.cpp:200-216` | SRF-RPMBASE-1 |
  | librepo: `xml:base` of a `data` entry counts, `primary_zck` is preferred | `repomd.c:317`, `yum.c:796` | SRF-RPMBASE-1 |

  Not read: zypper and libzypp, dnf 4's own code, how Go and Java tools unpack.
- **Public data looked at once:** conda-forge `noarch/current_repodata.json` (59,074 records) and bioconda `osx-arm64` (9,068): no record has `url`, `urls` or `fn`, and `info` holds only `subdir`. Repeated names were
  not counted. `repomd.xml` of Fedora 43, Rocky 10, AlmaLinux 10, EPEL 10, openSUSE Tumbleweed and Docker: no `xml:base`; only Fedora names `primary_zck`.
- **Fixtures.** What a real tool writes is committed at bytes to kilobytes beside the existing fixtures, with the script that made it and the tool's version. The runs over public repositories are measurements: run once, numbers into the spec page, nothing committed, no test.
- **What is stored already** is not examined again: an index or a file a remote fetched before the fix stays until its next fill. Before the first stable release that needs no migration; on the owner's installation the
  conda and RPM remotes' caches can be cleared once after the rollout.
- **One rule for later formats.** A remote that passes a document on unchanged checks at its fill every member of it that can name another host. The checklist for a new format in `docs/developer/formats.md` should carry that sentence and the reserved names; both cost a format one line.
- **Files written besides this one:** the client sources and two public indexes under the planner's scratch directory (outside the repository) and two download scripts beside it. The brief allows this file only; they
  lie outside the repository and can be deleted. Nothing in the repository was changed.
