# Security fixes · Low findings · group `language`

One group of [the plan of the security review's fixes](../security-fixes-plan.md#the-low-findings): Low findings no package of
the Medium findings took, as two agents read them in the code on 2026-12-23 at main `49a4e7d59a`. The first assessed each
finding and wrote its options; the second checked the facts again and decided. Read only: nothing was built, run or measured. A
third reading settled names, merges and order across the groups; what it changed stands in a package's "Settled across the
groups" and holds where it differs.

The texts of the decisions below name a package as its decider did. Where the reading across the groups renamed or merged it,
the final name is:

| The decider's name | The package |
|---|---|
| SRL-NUGET-1 | SRL-NUGETSYM-1 |
| SRL-PYPI-1 | SRL-PYPIFORM-1 |
| SRL-NPM-1 | SRL-NPMVER-1 |
| SRL-CARGO-1 | SRL-SEARCHGUARD-1 |
| SRL-MAVEN-1 | SRL-MAVENPOLICY-1 |
| SRL-COPY-1 | SRL-COPYMARK-1 |

## Verdicts

| Finding | What it is | Reading | Verdict | Where it goes |
|---|---|---|---|---|
| SR-106 | A NuGet remote addressed directly serves and fetches symbol files without the decision point | holds as reported | fix | SRL-NUGETSYM-1 |
| SR-107 | The PyPI upload form has no bound on the whole body: repeated fields, empty parts and part headers cost nothing | holds differently | fix | SRL-PYPIFORM-1 |
| SR-108 | npm remote: a version key of an upstream document is not held to SemVer and goes unescaped into served URLs | holds as reported | fix | SRL-NPMVER-1 |
| SR-110 | A Cargo search is passed to the upstream with the caller's words also when they name a claimed crate | holds as reported | fix | SRL-SEARCHGUARD-1 |
| SR-111 | NuGet remote: the address rule for an upstream's unknown catalog-entry members sees only http(s) and exact-case keys | holds as reported | ride | SRF-NUGET-1, landed |
| SR-112 | A copy into a local Maven repository ignores the target's maven.versionPolicy | holds as reported | fix | SRL-MAVENPOLICY-1 |
| SR-113 | A NuGet symbol key is answered from any package of the repository, so another package's PDB can replace or hide it | holds differently | fix | SRL-NUGETSYM-1 |
| SR-114 | A version copied out of a remote becomes a local version without the content rules of a publish | holds as reported | fix | SRL-COPYMARK-1 |

## Packages

### SRL-NUGETSYM-1: A NuGet remote's symbol files follow name claims and narrowed permissions also when the remote is addressed directly, and a later symbol package can no longer replace or hide another package's debug file

- **Findings:** SR-106, SR-113
- **Size:** M (up to a day)
- **Wave:** 1
- **What is built:**
  1. A remote's symbol file is decided before the engine is called: `remoteSymbols` calls `Host.Authorize` with `Target{Path: SymbolCachePath(key, sums), Actions: read}` and no package (R-NUGET-013: repository level), after the view and pattern checks it has. A refusal is answered as `localSymbol` answers one (404, or the challenge for an anonymous caller).
  2. The host refuses a claimed routing name: `Host.Authorize` and `Host.rules` ask `RemoteRefused` with the target's package or, where it names none, the `RoutingName` of the format's `Classify` for the path. One helper in host.go; only for a remote, a read and a bound refuser, as today. Decision: in the host and not in the handler, because the listing form must agree and Debian's pool files with an unusual name have the same hole. `RemoteRefused` is not changed: a name the format cannot fold is not asked upstream (fail closed, as the virtual road).
  3. Among the files of one key the symbol package pushed first answers: `NuGetSymbolFiles` orders by `sp.item_id ASC` instead of the newest version. Decision: no owner per key and no refusal at indexing, which would refuse one assembly shipped in two packages; files of one key are the same build output, so the version that serves them does not matter.
  4. The request's checksums are asked in the statement, before `LIMIT 100`: when the request names SHA-256 checksums, a Portable PDB whose checksum is none of them is left out; a Windows PDB passes as today. `admits` stays; the twin store of nugettest orders and filters alike.
  5. `symbols.windows` returns `ErrUnparseable` for age 0xFFFFFFFF, the value the key conventions keep for Portable PDBs, so the two kinds never share a key.
  6. The gap that stays is written down with an identifier of its own: a key is not bound to the package whose assembly it describes; who pushes a key's file before the rightful package answers requests without a checksum.
- **Where:** internal/formats/nuget/handlers_symbols_serve.go (`remoteSymbols`, `SymbolReader`, `localSymbol`); internal/formathost/host.go (`Authorize`, `rules`, the helper); internal/meta/postgres/queries/nuget_symbols.sql with `make generate`; internal/formatdata/nuget/symbols.go (`SymbolFiles`); internal/formats/nuget/symbols/pdb.go (`windows`); internal/formats/nuget/nugettest/store.go. No migration.
- **Tests:**
  - Unit, internal/formathost: a remote target without a package whose path classifies to a routing name is refused when the fake refuser covers the name, in `Authorize` and in `PathsAllowed`; a path without a routing name asks nothing. Rows in memory, milliseconds.
  - Unit, internal/formats/nuget (handlers_symbols_serve_test.go, the test host): `remoteSymbols` with a refusing `Authorize` answers 404 and the counting `Remote().Artifact` was not called. Bytes, milliseconds.
  - Unit, internal/formats/nuget/symbols: a Windows PDB stub of age ffffffff is unparseable. Bytes, microseconds.
  - Integration in process, area `nuget`, one case beside the existing R-NUGET-021 case: two packages whose PDB stubs share name and GUID, the second pushed later at a higher version; without a checksum and with the first one's checksum the first package's file answers; 101 older foreign rows with another checksum, written by SQL, do not hide it. A few KB, about 1 s added to the `nuget` leg. Nothing else grows.
- **Gate:** nuget, debremote, postgres, conventions
- **Docs:** docs/spec/formats/nuget.md: R-NUGET-021 (which file of a key answers, the checksum before the limit, the reserved age), R-NUGET-022 and R-NUGET-015 (the direct road decides and asks the claim). docs/security/nuget-remote.md: row 2 of "Symbol files". docs/security/nuget-publish.md: the symbol push, and the new gap under "What this does not cover". docs/spec/repositories-and-proxy.md R-REPO-025 step 2 if it lists what the refusal reads (the routing name). docs/spec/formats/debian.md where the routing name of a pool file is stated. The manual's NuGet page only if it describes the symbol server's choice of file.
- **Depends on / collides with, by its decider:** No package of the plan changes these files. docs/security/nuget-remote.md is also edited by SRF-NUGET-1 and SRF-PROXY-1 in other rows: the later landing rebases. SRF-FILES-1 changes internal/formathost/hooks.go, not host.go.
- **What a user or administrator notices:** On a remote addressed directly a symbol file of a claimed assembly name answers 404 without an upstream request, and a grant or token scope that excludes `.symbols/**` or names packages only no longer reads symbol files. A symbol key answers with the file of the symbol package pushed first; a later package cannot replace or hide it. Debian: a pool file with an unusual name whose routing name a global claim covers answers 404 on a remote. As built also: a stored symbol file of a claimed name is gone from `/files/` (the item API shows it to a holder of `manage`); a key whose file name is no NuGet ID, and a Debian pool file whose routing name is no Debian package name, answer 404 on a remote.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-106** (holds as reported): A NuGet remote addressed directly serves and fetches symbol files without the decision point

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: decide in the handler, and let the host refuse a claimed routing name | `remoteSymbols` calls `Host.Authorize` with the path `.symbols/...` and the action read, without a package, because R-NUGET-013 says a remote's symbol file belongs to none. `Host.Authorize` and `Host.rules` take the classification's `RoutingName` for the claim refusal when a target names no package. That is one small helper in internal/formathost/host.go. | A claimed assembly name answers 404 on the remote itself, as it already does through a virtual repository. A caller whose grant excludes `.symbols/**`, or names packages only, gets 404 for a remote's symbol files. Everyone else notices nothing. | One rule for every format that derives a routing name; it also closes the Debian case. The kit's check 13 stays satisfied, because no package is named that `Classify` does not give. | `Authorize` classifies the path once more for a remote target without a package. A caller whose grant names packages only loses the remote's symbol files. |
  | B: pass the routing name as the package in the handler | The report's fix: `Target{Package: routingName(key), Path: ...}` in `remoteSymbols` only. | As A for claims. A grant on packages `Acme.*` would admit `acme.widgets.pdb`. | Three lines, one file. | Treats an assembly name as a package ID, which Q-NUGET-177 declined for exposure and R-NUGET-013 does not say. Check 13 of the kit refuses a package that `Classify` does not give for the path. Debian and the path listing stay open. |

  **Chosen:** Package SRL-NUGET-1, option A. `remoteSymbols` calls `Host.Authorize` with `Target{Path: SymbolCachePath(key,
  sums), Actions: read}` and no package before the engine is called. `Host.Authorize` and `Host.rules` ask `RemoteRefused` with
  the target's package or, where it names none, with the `RoutingName` the format's `Classify` gives the path (one helper in
  internal/formathost/host.go; only for a remote, a read and a bound refuser, as today). `RemoteRefused` stays as it is, fail
  closed for a name the format cannot fold.

  **Why:** The refusal of a claimed name belongs where every road and the listing form read it; it also closes the same hole of
  Debian's pool files with an unusual name. Small: one helper and one call.

  **Checked in the code by the decider:** Read internal/formats/nuget/handlers_symbols_serve.go:301-308: `remoteSymbols` checks
  `viewOf(rq)` and `rq.Repo.Admits(routingName(key), false)` and calls `Host.Remote().Artifact`; no `Authorize`.
  internal/formathost/host.go:356 and :436: `Authorize` and `rules` ask `RemoteRefused` only for `t.Package != ""`.
  internal/formats/nuget/paths.go:191 gives a `.symbols/` path a `RoutingName` and no package; internal/formats/deb/paths.go:183
  is the only other format that sets one, and deb/handlers_remote.go:57 authorizes with the empty package, so its claim is
  skipped too. internal/formathost/remote.go `Artifact` decides nothing. R-NUGET-013's table (docs/spec/formats/nuget.md) says a
  remote's symbol file is decided at repository level, so the pre-assessment is right to refuse option B (the routing name as a
  package). One thing it did not say: `RemoteRefused` (internal/repository/routing.go:402-410) answers true for a name the
  format cannot fold, whatever the switch, so after the fix a key whose file name is no NuGet ID (a space in it) answers 404 on
  the direct road; the virtual road already does that (`memberAdmits`, routing.go:343-362, fail closed).

  **SR-113** (holds differently): A NuGet symbol key is answered from any package of the repository, so another package's PDB can replace or hide it

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: the package that held the key first answers first, and the checksum is asked in the statement | `NuGetSymbolFiles` takes the request's SHA-256 checksums and leaves out Portable PDBs that do not match, before the limit. It orders the rows by the package that first held the key (the lowest item of its symbol packages), then by newest version. `Identify` refuses a Windows PDB of age ffffffff as unparseable, since the key conventions reserve that value for Portable PDBs. | Nothing for normal use. The same library shipped in two packages keeps working. A later package can no longer replace or hide another package's symbols. | No table, no migration, no refusal of a push. One statement and one line in the reader. The newest version of the package still wins. | Whoever pushes the key first is taken for its owner. In a repository into which packages are promoted later, someone could be quicker; then only the checksum decides, and debuggers send it for Portable PDBs. |
  | B: one package owns a key, and a foreign one is refused at indexing | The report's fix: an owner per key is recorded, and a symbol package of another ID that holds the key ends with an index error. | A team that ships the same assembly in two packages finds the symbols of the second one refused. | No ambiguity remains. | Refuses a legitimate case, needs a table column and a migration, and lets whoever comes first block the rightful package for good. |
  | C: document it | A gap on docs/security/nuget-publish.md. | None. | No code. | The checksum bypass would stay, although it is one line to close. |

  **Chosen:** Package SRL-NUGET-1, a simpler variant of option A. (1) Among the files of a key the symbol package pushed first
  answers: `NuGetSymbolFiles` orders by the symbol package's item (`sp.item_id ASC`) instead of the newest version. (2) The
  statement takes the request's SHA-256 checksums and leaves out, before the limit, a Portable PDB whose checksum is none of
  them; `admits` stays as the second check. (3) `symbols.windows` refuses age 0xFFFFFFFF as unparseable, the value the key
  conventions keep for Portable PDBs. No owner table, no refusal of a push. The rest is a gap on docs/security/nuget-publish.md:
  a key is not bound to the package whose assembly it describes, so who pushes a key's file before the rightful package answers
  requests without a checksum.

  **Why:** Honest files under one key are the same build output, so which version serves them does not matter; with the first
  push answering, a later push can never replace or hide what a key answers, in one line of the statement. The checksum filter
  before the limit closes the hiding for every debugger that sends the checksum. Refusing a second package's file would refuse
  the legitimate case of one assembly shipped in two packages.

  **Checked in the code by the decider:** Read internal/meta/postgres/queries/nuget_symbols.sql:78-98 (`NuGetSymbolFiles`: by
  repository and key over all packages, `ORDER BY nv.sort_key DESC LIMIT 100`), handlers_symbols_serve.go:146-151 (`admits`
  passes every Windows PDB whatever the request's checksums) and :259-295 (`localSymbol` serves the first admitted row the
  caller may read), symbols/pdb.go:238-248 (`windows` writes the age with `%x` from the file). The pre-assessment's extra point
  is right: a Windows PDB of age 0xFFFFFFFF gets the key of a Portable PDB and is served to a request that names the right
  checksum. Read, not run; what a debugger does with it nobody verified. Where I differ: its ordering (the package that first
  held the key, then the newest version) needs a window over the key's rows and guards the same thing as a plain order by push.


### SRL-MAVENPOLICY-1: A copy into a Maven repository that takes releases only, or snapshots only, is refused like an upload of the same version

- **Findings:** SR-112
- **Size:** S (half a day)
- **Wave:** 2
- **What is built:**
  1. Rule (R-MVN-005, Q-STOR-741): a version of the kind the target's `maven.versionPolicy` does not take is not written, by a deploy or by a copy. One helper holds the refusal (`400 version_policy`, the sentence of upload.go); `deploy` and `OnItemsCopied` call it.
  2. `OnItemsCopied` asks it first, with `settingsOf(e.TargetConfig)` and `e.TargetVersion`, before any row is read or written. The copy's report names the version with `version_policy`; the other versions of the copy are copied.
  3. `version_policy` joins the API's `CopyCode` list (api/openapi.yaml, generated code) and the copy dialog's refusal sentences in English and German.
  4. The copy report with this refusal is rendered and looked at (both schemes, wide and narrow) before it lands.
- **Where:** internal/formats/maven/copy.go (`OnItemsCopied`), upload.go (the shared refusal); api/openapi.yaml (`CopyCode`) with `make generate`; web/src/app/features/repositories/content/copy-model.ts with its translations.
- **Tests:** Unit, internal/formats/maven/copy_test.go with the existing in-memory copy: `1.0-SNAPSHOT` into a target of policy `releases` is refused with `version_policy` and writes no row; a release into `snapshots` likewise; the default policy takes both. One tiny POM, milliseconds. Web unit: the sentence of the code, in copy-model's spec. No leg gains a second.
- **Gate:** mavenlocal, transfer, conventions; make web-test, make web-i18n-check, the render of the copy report
- **Docs:** docs/spec/formats/maven.md: R-MVN-005 (the refusal holds for a copy), R-MVN-025 (the copier asks the policy). docs/security/file-transfer.md where the copy's decisions are listed. The manual's Maven page: the version policy also holds for a copy, a move and a promotion.
- **Depends on / collides with, by its decider:** None; SRF-OWN-1 says it does not change maven/copy.go. `CopyCode` in api/openapi.yaml and copy-model.ts are also touched by SRL-COPY-1 and by SRF-COPY-1 in other lines: the later landing rebases.
- **What a user or administrator notices:** Copying, moving or promoting a snapshot into a releases repository (or the reverse) is refused for that version with the sentence that the repository does not take it.
- **Settled across the groups (this holds where it differs from the points above):** No merge. Its code stands under the rule settled for copies: where the target's own setting refuses a version, the copy answers the upload's own code (version_policy joins CopyCode and the dialog here). The one new code of SRL-COPYMARK-1 is for a file the source remote could not read as an upload reads it.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-112** (holds as reported): A copy into a local Maven repository ignores the target's maven.versionPolicy

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: the copy asks the same rule as the upload | At the start of `OnItemsCopied`, `settingsOf(e.TargetConfig).takes(e.TargetVersion)`. The refusal, moved out of `deploy` into one helper, is `400 version_policy` with the same sentence. The copy's report shows it for that version and copies the others. | Promoting a snapshot into a releases repository is refused with the reason. The copy dialog gets its sentence for `version_policy` in both languages. | One line of rule, one shared sentence; Q-STOR-741 already requires it. | None known. |

  **Chosen:** Package SRL-MAVEN-1, option A. One helper holds the refusal of upload.go:68-74 (`400 version_policy`, the same
  sentence); `deploy` and `OnItemsCopied` call it, the copy at its start with `settingsOf(e.TargetConfig)` and
  `e.TargetVersion`, before any row is written. `version_policy` joins `CopyCode` and the copy dialog's refusal sentences in
  both languages.

  **Why:** The rule exists and one road forgot it; Q-STOR-741 already says a copy is decided as a publish.

  **Checked in the code by the decider:** Read internal/formats/maven/copy.go:37-93: `OnItemsCopied` never reads
  `e.TargetConfig`. settings.go:32-40 (`takes`) is called in upload.go:68-74 only on the write side.
  internal/formathost/copy.go:89-98 fills `TargetConfig` from the copy's binding for every copy. The pre-assessment is right.
  One addition: `version_policy` is not a member of the API's `CopyCode` list (web/src/app/api/generated/schema.d.ts:15096), so
  the refusal needs the list's new member as well as the dialog's sentence.


### SRL-PYPIFORM-1: A PyPI upload can no longer keep Quader reading without end: everything around the file counts against 16 MiB

- **Findings:** SR-107
- **Size:** S (half a day)
- **Wave:** 2
- **What is built:**
  1. Rule: every byte of an upload's body that is not a byte of the `content` part's own body counts against `maxFormBytes` (16 MiB): the preamble, boundaries, part headers, the known fields, `attestations` and the fields read past. Enforced in the reader under the multipart parser (`limited`), which counts what it hands out; the bytes of `content` are taken off by the spool's size, so the parser's read-ahead cannot hide bytes.
  2. A part's header: before each `NextPart` the reader is armed with at most 64 KiB (and never more than the budget's rest). Crossing it is `400`, the body is malformed.
  3. The limit is lifted only while the spool reads `content` (the spool has the upload limit). It is armed again with the budget's rest before the part is closed, also when the spool or a field's reader failed, so the drain of `Part.Close` ends at the budget.
  4. Crossing the budget is `413` with the existing sentence ("The fields of the upload besides its content are larger than 16 MiB."); the reader marks which bound tripped, so the answer does not depend on how the parser wraps the error.
  5. Decisions: no count of parts (a real package sends one part per `classifiers`, `requires_dist` and `provides_extra` entry); no `Ingest().Bound` on the body (a file exactly at the upload limit would fail for the form around it); a repeated known field stays allowed and is charged.
- **Where:** internal/formats/pypi/upload.go (`readForm`, `readPart`, `limited`).
- **Tests:** Unit, internal/formats/pypi/upload_test.go, with the budget lowered in the test and a generated endless reader that counts what was read: (a) repeated empty unknown parts end with 413; (b) a repeated `name` field ends with 413; (c) a part header above 64 KiB ends with 400; (d) a `name` part without end ends with an error and the reader saw no more than the bound; (e) a `content` part past the spool's limit followed by endless bytes ends, bounded; (f) a form of 2,000 short `requires_dist` parts with one small file passes. Kilobytes, milliseconds; no leg gains a second.
- **Gate:** pypilocal, conventions
- **Docs:** docs/spec/formats/pypi.md R-PYPI-009: the bound in one sentence (16 MiB for everything besides the file, 64 KiB a part header). The security page that describes the PyPI upload (docs/security/file-transfer.md or upload-sessions.md, whichever carries it) if it states the form's bounds.
- **Depends on / collides with, by its decider:** None. SR-273 (Info, decide the permission before `content` is spooled) changes the same loop and is not taken here.
- **What a user or administrator notices:** A normal upload by Twine, uv or Poetry is unchanged. An upload whose form besides the file is larger than 16 MiB ends with 413, one with a part header above 64 KiB with 400, and Quader stops reading the body after a refusal instead of reading it to its end.
- **Settled across the groups (this holds where it differs from the points above):** No merge with SRL-FORMS-1, which offered to take PyPI with Ingest().Bound over the whole body: this package's own decision holds for PyPI (everything but the content part counts against the 16 MiB the format already states; no bound on the whole body, so a file exactly at the upload limit still passes). Helm keeps the whole-body bound pub and RubyGems have. Different files, either order.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-107** (holds differently): The PyPI upload form has no bound on the whole body: repeated fields, empty parts and part headers cost nothing

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: every byte outside the file counts against the 16 MiB that exist | The reader under the multipart parser (`limited`) counts. Before each `NextPart` it is armed with 64 KiB for the boundary and the headers. The bodies of all fields except `content`, and the header bytes, are charged to the one budget `maxFormBytes`. The limit is lifted only while `content` streams into the spool, which has the upload limit. A known field that comes twice is refused with 400, as `content` and `attestations` already are. | A normal upload by Twine, uv or Poetry sees nothing. An endless form ends with 413 after 16 MiB. | No new number and no count of parts. The sentence Quader already gives ("the fields besides its content are larger than 16 MiB") becomes true. A real package with many repeated `classifiers` or `requires_dist` fields passes. | The parser reads up to a few KB ahead, so the count is exact only to its buffer. |
  | B: `Ingest().Bound` around the body and at most 1,024 parts | The report's fix: the repository's upload limit on the whole body and a part count. | A package with more than about 1,000 metadata fields is refused. | Same helper as Cargo's publish. | Twine sends each `requires_dist`, `provides_extra` and `classifiers` entry as a part of its own, so a package with very many extras could cross 1,024 and be refused wrongly. The upload limit can be many GB, so the form around the file would still be loose. A file exactly at the limit would fail because of the form's extra bytes. |

  **Chosen:** Package SRL-PYPI-1, a variant of option A. The reader under the multipart parser counts every byte it hands out;
  every byte of the body that is not a byte of the `content` part's own body counts against the one existing budget
  `maxFormBytes` (16 MiB): boundaries, part headers, known fields, attestations, unknown fields. A part's header gets at most 64
  KiB of it (armed before each `NextPart`). The limit is lifted only while the spool reads `content`, and is armed again before
  the part is closed, so no drain runs past the budget. No part count, no `Ingest().Bound`, and no refusal of a repeated known
  field (the charge closes it; the first value stays, as today).

  **Why:** One number that exists already closes all four holes at the one place every byte passes, and refuses nothing Twine,
  uv or Poetry send (their forms repeat `classifiers`, `requires_dist` and the like in many small parts, which a part count
  would refuse). I dropped the pre-assessment's 400 for a repeated known field: it is not needed to close the finding.

  **Checked in the code by the decider:** Read internal/formats/pypi/upload.go:151-230 and :515-535: no part count, `pre.left =
  -1` after the first part, `rest` charged only for unknown fields, known fields read to 64 KiB each time and dropped when
  repeated, `rq.Body` not bounded. Go's mime/multipart (GOROOT/src/mime/multipart/multipart.go:360) bounds a part's header at 10
  MiB. The pre-assessment is right. It missed a fourth hole that is worse than the three: `readPart` starts with `defer
  part.Close()`, and `Part.Close` copies the rest of the part to nothing (multipart.go:337-340). After a known field longer than
  64 KiB, or after the spool refused the content (upload limit), the handler therefore reads that part to its end with the limit
  lifted, which a client can make endless. Read, not run.


### SRL-COPYMARK-1: A package file that an upload would refuse is no longer copied out of a remote repository into a local one (npm, PyPI, Maven)

- **Findings:** SR-114
- **Size:** M (up to a day)
- **Wave:** 3
- **What is built:**
  1. Rule: a version is not copied, moved or promoted out of a remote when the remote's own read of one of its files found what an upload refuses. The copy reads no byte (R-STOR-019).
  2. The mark: an item property under the format's reserved prefix, `<PropertyPrefix>unpublishable`, whose value is the upload's refusal sentence (at most 512 characters); the suffix is one constant of the format contract. Decision: a property as Conan's `conan.unchecked`, not a column: no migration, and clients cannot write a reserved key.
  3. Who sets it, each where the file is read already: PyPI's `InspectFill` returns an inspection with the mark, and no metadata, when the reader refuses the file or its metadata names another project or version; Maven's `InspectFill` of a POM sets it when the POM does not read or names other coordinates than its path (the checks of `checkPOM`; the remote still serves the POM as fetched, Q-MVN-17); npm's describe job sets it on the tarball's item when the publish reader refused the tarball or `manifest.CheckIdentity` fails.
  4. Who refuses, once for every format: the host's copy hook (`formatCopied`) reads the mark of the unit's source items when the source is a remote and refuses the unit before the format's `OnItemsCopied`, with one new copy code (422) and the sentence `An upload of <file> would be refused: <reason>`. The copy report shows the reason.
  5. The new code joins `CopyCode` and the copy dialog's sentences in both languages; the report with this refusal is rendered and looked at.
  6. Not built, written as one gap with an identifier: npm's `manifestConsistency` is not applied to a copied version, which keeps its upstream's registry entry as its manifest; a Cargo remote reads no `.crate`, so its copy takes the facts of the index line. Conan's own check stays as it is.
- **Where:** internal/formats/hooks.go or copy.go (the constant); internal/formathost/copy.go (`formatCopied`); internal/formats/pypi/remote_fill.go, hooks_remote.go; internal/formats/maven/remote_fill.go; internal/formatdata/npm/describe.go with its statement in internal/meta/postgres/queries/npm_remote.sql (`make generate`); api/openapi.yaml (`CopyCode`); web/src/app/features/repositories/content/copy-model.ts with its translations. No migration.
- **Tests:**
  - Unit, internal/formathost/copy_test.go (the stub copier exists): a unit out of a remote with a marked source item is refused with the code and the reason and the hook is not called; the same unit out of a local source is copied. Rows in memory, milliseconds.
  - Unit, one small case per format in its own package: PyPI `InspectFill` of a wheel whose METADATA names another project carries the mark; Maven `InspectFill` of a POM with other coordinates carries it and a matching POM does not; npm `describedRow` for a refused tarball and for a tarball whose package.json names another version returns the mark. Bytes, milliseconds.
  - Integration in process, one case in the area `npm`: a remote caches a tarball the reader refuses, the describe job runs, the copy into a local repository reports the refusal and writes nothing. A few hundred bytes, about 1 to 2 s added to the `npm` leg. One format is enough: the refusal is the host's.
- **Gate:** npm, pypiremote, mavenremote, transfer, files, conventions; make web-test, make web-i18n-check, the render of the copy report
- **Docs:** docs/spec/storage.md: R-STOR-019 and Q-STOR-741 (a version out of a remote that an upload would refuse is not copied; the mark). docs/security/file-transfer.md: the row, and the gap for npm's manifest consistency and Cargo under "What this does not cover". docs/spec/formats/npm.md R-NPM-050, pypi.md R-PYPI-012 and R-PYPI-013, maven.md R-MVN-014 and R-MVN-025, cargo.md R-CARGO-013 (the pointer at the gap). docs/developer/formats.md: the mark in the contract's list. The manual's page on copying and promoting: the refusal and its reason.
- **Depends on / collides with, by its decider:** After SRF-OWN-1 (queue 8), which changes `formatCopied` and `copyWriter` of internal/formathost/copy.go and npm/copy.go, pypi/copy.go. After SRL-MAVEN-1 (`CopyCode`, copy-model.ts). SRF-MEM-1 and SRF-LISTS-1 touch PyPI's and Maven's remote readers in other functions. The packages that take SR-102, SR-235 and SR-236 use the same mark and code.
- **What a user or administrator notices:** Copying, moving or promoting a version out of an npm, PyPI or Maven remote is refused with the upload's own reason when its file is one an upload would refuse. Everything else copies as before; downloads through the remote do not change.
- **Lands after:** SRL-MAVENPOLICY-1
- **Settled across the groups (this holds where it differs from the points above):** No merge (with SRL-COPYREAD-1 it would be two days); it lands first and builds what SRL-COPYREAD-1 and SRL-HELMFILL-1 use. Settled between three groups, who chose three marks and three answers for one rule: (1) The mark is `<PropertyPrefix>unread`, one suffix constant of the format contract, with the code of the reader's refusal as its value, as pub.unread holds today (internal/formats/pub/fill.go); `unpublishable` with a sentence is not introduced. Debian (deb.unread) and RubyGems (gem.unread) follow the same key. (2) The refusal is this package's: once, in the host's copy hook (formatCopied) for a remote source, before the format's OnItemsCopied, with one new copy code (422) in CopyCode and in the dialog, sentence 'An upload of <file> would be refused: <reason>', the reason being the catalogue sentence of the mark's code. Not copy_not_supported, whose dialog sentence says the format copies nothing between the two repositories; Conan's `whole` (internal/formats/conan/copy.go), which writes the same sentence under copy_not_supported today, moves to the new code in this package (one line and its test). (3) The upload's own code stays where the target's setting refuses (SRL-MAVENPOLICY-1).
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-114** (holds as reported): A version copied out of a remote becomes a local version without the content rules of a publish

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: the source's row says why an upload would be refused, and the copy refuses with those words | The rule: a version copied out of a remote is taken only when Quader read the file and the publish's content rules accept it. The result is recorded where the remote already reads the file, as Conan does, and the copy reads no byte. npm: the describe job records the reader's or the identity check's refusal, and keeps the tarball's own `package.json` in the row only when it differs from the upstream's entry; the copy then stores the tarball's manifest, as `npm publish` of that tarball would. PyPI and Maven: the fill's inspection records its refusal with the file or the version's facts. Cargo: a new inspection of the `.crate` at the fill does the same. | Copying an odd version out of a remote is refused with the publish's reason, or, for npm, is stored with the facts of the tarball. Downloads through the remote do not change. | Keeps R-STOR-019 (a copy is metadata only). The pattern exists in Conan and half of it in pub. npm refuses nothing merely because an old registry entry differs, so old genuine packages can still be promoted. | Columns for npm and PyPI (one migration). Cargo reads each `.crate` once at its first fetch. A PyPI release whose old source archive has no readable metadata can no longer be copied; uploading it is refused today as well. |
  | B: the copy reads the stored file and runs the publish's check | Before the copy's transaction the format opens the stored blob and calls the same function as the publish. | As A, but copying many versions takes longer. | One function for both roads, no columns, nothing at the fill. | Reads every file of a large promotion from the object store, which R-STOR-019 and Q-NPM-97 ruled out. The contract has no place for it yet. |
  | C: apply the report's npm rule as written | Refuse an npm copy when the upstream's entry and the tarball differ. | Packages whose registry entry differs from their `package.json` in a harmless way cannot be promoted. | Same answer as a publish request with two differing manifests. | A copier sends no manifest of their own. Refusing them for the registry's old normalisation is a false alarm they cannot fix. |
  | D: no code, document it as a gap | One paragraph on docs/security/file-transfer.md. | None. | No new bytes reach anyone. | Contradicts Q-STOR-741 and leaves the local repository's promise untrue. |

  **Chosen:** Package SRL-COPY-1, narrower than option A. Rule: a version is not copied out of a remote when the remote's own
  read of its file found what an upload refuses. Where the remote already reads the file it records the refusal as an item
  property under the format's reserved prefix (`<prefix>unpublishable`, the reason as its value), as Conan records
  `conan.unchecked`: PyPI's `InspectFill` (reader refusal, or metadata that names another project or version), Maven's
  `InspectFill` of a POM (unreadable, or other coordinates than the path), npm's describe job (the publish reader refused the
  tarball, or `CheckIdentity` fails). The host's copy hook refuses a unit out of a remote that holds a marked item, once for
  every format, with one new copy code and the sentence `An upload of <file> would be refused: <reason>`. No byte is read at the
  copy, no migration. Not built, written as one gap on docs/security/file-transfer.md: npm's `manifestConsistency` is not
  applied to a copied version (it keeps the upstream's entry as its manifest, which is also what npm installs by), and a Cargo
  remote does not read a `.crate`, so its copy takes the index line's facts.

  **Why:** The certain half costs about a day and can refuse nothing an upload would take: the file was read already and the
  refusal is the upload's own. The other half is not worth its price for a Low whose bytes were readable through the remote
  anyway: comparing npm's entry with the tarball would refuse genuine old packages at a rate nobody measured, and Cargo would
  have to unpack every crate at its first fetch for the sake of a rare promotion.

  **Checked in the code by the decider:** npm, read: internal/formatdata/npm/describe.go:140-250 (`describedRow` takes the
  upstream's entry first; a tarball the reader refuses leaves `res` nil and the row is written; `Scanned` is only a parameter),
  internal/meta/postgres/queries/npm_local.sql:69-75 (`NPMCopySource` has no such condition), npm/copy.go:103-211
  (`storeCopied`, `storedCopy` store the row's manifest). PyPI, read: remote_fill.go:32-48 (`InspectFill` returns no inspection
  for a refused or disagreeing file), copy.go:245-279 (`copiedDists` takes the row). Maven, read: remote_fill.go (a fetched POM
  "is read for the version's facts and never checked"), facts.go:117-135 (`checkPOM` of a deploy). Cargo: I read only that the
  package has no `InspectFill` and that `commitFill` (hooks_remote.go:32-60) takes the index line; the rest is the report's. The
  pre-assessment's facts are right. Where it is wrong: the sibling it names records its mark as an item property set by the fill
  (`conan.unchecked`, conan/fill.go:175, read in conan/copy.go:142), not in a column, so no migration is needed; and
  Q-STOR-741's own list of what a copy decides (tombstones, immutability, claims, ownership, quota) does not name content rules,
  so the rule is an extension of it, not something it already states. Not measured by anyone: how often an npm registry entry
  differs from its tarball's package.json.


### SRL-NPMVER-1: An npm remote no longer lists a version whose name is not a version, and no upstream text can shape the addresses Quader writes

- **Findings:** SR-108
- **Size:** S (half a day)
- **Wave:** 3
- **What is built:**
  1. Rule: a key of an upstream document's `versions` that is not canonical SemVer (`semver.Parse` succeeds and `Canonical()` equals the text) is no version of the remote. One predicate in internal/formats/npm/remote.
  2. `readVersions` skips such an entry before it checks anything of it, so one odd old version does not fail the package; it records no row and no URL mapping for it. A bound on the number of entries (SRF-NPM-1) counts skipped entries too.
  3. `Parse` does not list such an entry, so `Full`, `Abbreviated`, `Version`, the merge of a virtual repository, the catalogue and the mirror plan never see it.
  4. `Entry` and `attestationsAt` escape the version with `url.PathEscape`, so the builders are safe on their own.
  5. `canonicalVersion` of paths.go and the filter of mirror_plan.go use the one predicate.
  6. Decision: dist-tags and `time` stay as the upstream wrote them (R-NPM-027); a tag that names no listed version exists today already and clients fall back to the highest listed version (read from npm's selection code from memory, not run).
- **Where:** internal/formats/npm/remote/check.go (`readVersions`), document.go (`Parse`, the predicate), rewrite.go (`Entry`, `attestationsAt`); internal/formats/npm/paths.go, mirror_plan.go.
- **Tests:** Unit, internal/formats/npm/remote: a document with `1.0.0`, `1.0.0+b`, `v2.0.0` and a key holding `/../x?y#z`: `Check` records one version and one tarball; `Full`, `Abbreviated` and `Version` name one; a direct call of `Entry` with a hostile version yields a `dist.tarball` whose last path segment is `<basename>-<escaped version>.tgz` and an attestations URL with no new path segment or query. A few hundred bytes, microseconds; no leg gains a second.
- **Gate:** npm, conventions
- **Docs:** docs/spec/formats/npm.md: R-NPM-024 (what the check leaves out), R-NPM-025 (the address is built from an escaped canonical version), a pointer at Q-NPM-74. docs/security/npm.md: the row on what is read of an upstream's document. The manual's npm page: one sentence that a version whose name is not a SemVer version is not listed.
- **Depends on / collides with, by its decider:** After SRF-NPM-1 (queue 29), which gives `readVersions` in internal/formats/npm/remote/check.go its new form. SR-240 (another group) changes the same functions; whichever lands second rebases.
- **What a user or administrator notices:** A version whose text is not canonical SemVer is no longer listed by an npm remote or by a virtual repository above it; its download answered 404 before.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-108** (holds as reported): npm remote: a version key of an upstream document is not held to SemVer and goes unescaped into served URLs

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: leave out a version no client can fetch, in both readers | One predicate, the canonical SemVer form that the tarball route and the mirror plan use, lives in the `remote` package. `Check` skips such an entry before it checks it. `Parse` skips it as well, together with the dist-tags that point to it. The two URL builders escape the version anyway. | A version whose text is no canonical SemVer (build metadata, a leading `v`, old free-form versions) is no longer listed. Today it is listed and its download answers 404, so nothing that worked stops working. | The rule Q-NPM-74 set for the mirror then holds for the request road too. The listing and the tarball route agree. A strange old version in a real package does not make the whole package fail. | A person who compares with the upstream sees a version missing, so the format page has to say so. |
  | B: refuse the whole document | `Check` answers `npm_invalid_upstream_document` for any such key. | A package with one odd old version cannot be installed through the remote. | Shortest code. | Real registries may hold such versions in old packages. One of them would block the whole package. |
  | C: only escape in the two builders | `url.PathEscape` of the version in `Entry` and `attestationsAt`. | None visible. | A few lines; no address can point elsewhere. | Unfetchable versions with arbitrary text stay listed and stored. |

  **Chosen:** Package SRL-NPM-1, option A without the dist-tag part. One predicate in package `remote` (canonical SemVer:
  `semver.Parse` succeeds and `Canonical()` equals the text). `readVersions` skips an entry whose key fails it before any check
  of the entry; `Parse` does not list it. `Entry` and `attestationsAt` escape the version with `url.PathEscape` all the same.
  paths.go and mirror_plan.go use the same predicate. Dist-tags stay as the upstream wrote them.

  **Why:** It applies the rule the tarball route (R-NPM-015) and the mirror plan (Q-NPM-74) already have to the request road: a
  version no client can fetch is not listed. Refusing the whole document would block a real package for one odd old version.
  Rewriting dist-tags is not needed to close the finding and would touch a member R-NPM-027 passes through; a tag that names no
  listed version exists today already.

  **Checked in the code by the decider:** Read internal/formats/npm/remote/check.go:182-245 (`readVersions` compares the key
  with the entry's `version` only), remote/rewrite.go:50-97 (`Entry` and `attestationsAt` concatenate the version),
  remote/document.go:26-75 (`Parse` keeps every key of `versions`), internal/formats/npm/remote.go:118-131 (`PrepareFill` builds
  `TarballPath` from it), paths.go:61-85 (`VersionOfFile`, `canonicalVersion`: the tarball route takes canonical SemVer only),
  mirror_plan.go:48-49 (the plan leaves such keys out). The pre-assessment's correction of the report is right: the served
  document comes from `Parse` of the stored document, so a fix in `Check` alone leaves the entry served. I also checked that
  every reader of a stored document goes through `remote.Parse` (13 call sites: the remote handlers, merge/merge.go:133, the
  catalogue, the mirror plan, `Rewrite`, held.go), so one filter there serves the remote, the virtual and the catalogue.
  Dist-tags pass through unchanged today whatever they name (rewrite.go `Full`, `Abbreviated`).


Parts of this group that are built in a package of another group's file:

- `language/SRL-CARGO-1`: [SRL-SEARCHGUARD-1](low-sweeps-gates.md)

## Not fixed by a change of its own

### SR-111: ride

**Landed:** 2026-12-23, with SRF-NUGET-1; the report's row names the change.

NuGet remote: the address rule for an upstream's unknown catalog-entry members sees only http(s) and exact-case keys (holds as
reported).

**Chosen:** Rides with SRF-NUGET-1 (queue, not landed; it changes the type of `Leaf.Entry` and edits remote/catalog.go, and its
plan names SR-111 as working on the same members). It adds: `computed` compares the lower-cased key with the same list;
`looksLikeAddress` is true for a trimmed string that starts with a scheme followed by `://`, with `//` or with two backslashes,
used by `unknown` and `scrub` alike. One table test of `Convert` in internal/formats/nuget/remote (a few hundred bytes,
microseconds): `PackageContent`, `ReadmeUrl` and `ID` in another letter case and unknown keys with `//host/x`, `ftp://host/x`
and a UNC path are absent; an unknown text member and `Deprecated: use X` stay. One sentence each in Q-NUGET-52 and Q-NUGET-85
of docs/spec/formats/nuget.md.

**Why:** A few lines in two functions of a file SRF-NUGET-1 rewrites, with the same gate area and the same page; a package of
its own would only wait for that one and gate `nuget` a second time.

**Checked in the code by the decider:** Read internal/formats/nuget/remote/catalog.go:57-64 (`computed`, an exact-case switch),
:204-236 (`unknown`, `holdsAddress`), remote/passthrough.go:60-103 (`scrub`, `looksLikeAddress`: `http://` and `https://` only)
and registration/registration.go:236-254 (`entry.MarshalJSON` writes the kept members after Quader's own). So `PackageContent`
with a value that is no http(s) address stands behind Quader's `packageContent`; the value need not be an address at all
(`Version`, `Listed`, `ID`). The pre-assessment is right, also that the report's `url.Parse` test would take `Deprecated: use X`
for an address (scheme `deprecated`, opaque rest) and drop messages for people. What a NuGet client does with the second member
was not run by anyone.

## Notes

The decider: Everything was read in the checkout at 49a4e7d59a; nothing was built or run. No finding needs the owner. Where I
left the pre-assessment's recommendation: - SR-110: the guard stays in the format (option B). A guard inside `Query` needs the
member's request to carry its virtual repository; today it carries the name only (internal/formats/route.go:627-651). - SR-113:
order by the push of the symbol package instead of "first package, then newest version"; same protection, no window in the
statement. - SR-114: about a day instead of L. The mark is an item property as Conan's, so no migration; npm's
entry-against-tarball comparison and Cargo are written down as a gap and not built. - SR-107: no 400 for a repeated known field.
Added: the unbounded drain of `Part.Close` after a refusal, which the report and the pre-assessment missed. - SR-108: dist-tags
are not rewritten. - SR-111 rides with SRF-NUGET-1; its brief needs the two functions, the table test and the two sentences.
Seen and not in any finding: - internal/formats/ansible/role_search.go:116 forwards `ansible-galaxy role search` to the upstream
without the search guard. It belongs to whoever takes SR-207 and SR-208, or gets a line in open.md. - The NuGet remote's
vulnerability page shares the table row "repository level" with the symbol file (R-NUGET-013); I did not check whether its
handler calls `Authorize`. - SR-273 (Info) changes the loop of SRL-PYPI-1 and is not taken. Not verified by anyone: what a
debugger does with a Windows PDB served under a Portable key; what NuGet clients read of a second member that differs in letter
case; that no pool file of a real Debian archive has a routing name Debian's name rule cannot fold (the builder of SRL-NUGET-1
runs `debremote` and reports such a case instead of loosening the rule); how npm clients treat a dist-tag that names an unlisted
version (from memory of npm's selection code). Order: SRL-PYPI-1, SRL-CARGO-1, SRL-MAVEN-1 and SRL-NUGET-1 depend on nothing in
the queue. SRL-NPM-1 waits for SRF-NPM-1; SRL-COPY-1 for SRF-OWN-1 and SRL-MAVEN-1. Identifiers (R-, Q-, H-) are reserved at the
start of each package: SRL-NUGET-1 and SRL-COPY-1 each need one H- for their gap.

The first reader: All eight were traced by reading; nothing was built or run. No finding is fixed yet, and none needs the owner:
existing decisions settle each (Q-STOR-741, R-CUR-002, Q-NPM-74, R-NUGET-013, Q-NUGET-52). Corrections to the report: - SR-108:
the fix has to be in `Parse` as well as in `Check`, because the served document is rendered from the stored document and not
from the rows. - SR-111: the proposed address test would drop deprecation messages such as `Deprecated: use X`. - SR-113: a
crafted Windows PDB of age ffffffff gets past the `SymbolChecksum` check, so the case is somewhat worse than described. -
SR-114: npm's manifest consistency is an installation setting, not the target repository's. - SR-110: Ansible's role search has
the same omission and no finding names it. Not verified: what NuGet clients and debuggers do with the altered documents and
files, how many metadata fields the largest real PyPI packages send, and how often npm registry entries differ from their
tarballs. The last one should be counted once before SR-114 is built.
