# Security review · sweep 8: A second write path (copy, move, promote, import, remote fill) does not apply the rules the format's publish applies

Part of the [security review report](../SECURITY_REPORT.md). After the modules were read, the flaw classes their findings share
were named, and one reviewer per class searched the whole tree for further places of the same class, at the code of commit
`4cbed434e1`. Static reading only; nothing was built, run or changed. A finding stands as its reviewer wrote it and was not
checked a second time.

## The flaw class

R-STOR-019 and Q-STOR-741 say the copy hook 'must decide alike'. A publish to a local repository reads the uploaded bytes and
enforces the format's rules: repository settings (`maven.versionPolicy`), identity of archive against name and version, content
checks (`validateTarball`, `manifest.Mismatches`, `cargo_manifest_mismatch`, Chart.yaml against the index entry), ownership and
auto claim in the commit, the gates. The mistake: `OnItemsCopied` (and the importer, and the row a remote's fill wrote) builds a
local version from the source row without reading `e.TargetConfig`, without the content rules, from facts the upstream only
claimed (`Scanned` false, a nil inspection, an index entry instead of the archive), or returns early for a version the target
already holds before `Claim`. A remote's fill deliberately checks less; the flaw is that a copy then turns that unchecked row
into a local version that a direct publish of the same bytes would be refused. The correct sibling: npm's copy reads
`e.TargetConfig` (the only one), Go and NuGet fills write no row for what their inspection refuses, vsx and CRAN copies claim on
every copy, the npm importer compares the tarball's `package.json` with the listing (`identity_mismatch`), pub marks an unread
fill (`pub.unread`, `pub.unchecked`).

First seen in: [SR-030](module-10-stored-content-and-file-serving.md#sr-030), [SR-046](module-18-formats-added-later.md#sr-046),
[SR-102](module-06-registry-formats-and-uploads.md#sr-102), [SR-112](module-07-language-formats.md#sr-112),
[SR-114](module-07-language-formats.md#sr-114), [SR-163](module-13-backup-import-configuration-logging-cli.md#sr-163),
[SR-202](module-18-formats-added-later.md#sr-202).

What the reviewer says it read: Listed about 45 sibling places (19 copy hooks, the fill side of 14 formats, 3 core copy files, 3
importers, raw deploy, the restore hooks) and read about 38 of them: all 19 copy hooks (RubyGems and Hex only as far as the
reported finding), the fills, the core and the npm importer; the NuGet and Ansible importers, raw deploy, the restore hooks and
the fills of rpm, apk, conda and huggingface were not read.

## Findings

1 Medium · 3 Low.

| ID | Severity | Status | Title |
|---|---|---|---|
| [SR-056](#sr-056) | Medium | Confirmed | npm, NuGet, Helm and PyPI add a file to a version the target holds without the ownership decision |
| [SR-235](#sr-235) | Low | Confirmed | A Debian package file the upload's reader refuses is copied out of a remote and listed by a local repository |
| [SR-236](#sr-236) | Low | Confirmed | pub, Composer and Helm provenance files copied out of a remote become local without the archive checks of a publish |
| [SR-237](#sr-237) | Low | Confirmed | A copy or move carries a file larger than the target's storage.maxUploadSize into it |

<a id="sr-056"></a>

### SR-056: npm, NuGet, Helm and PyPI add a file to a version the target holds without the ownership decision

- **Severity / CWE:** Medium / CWE-862 (Missing Authorization)
- **Status:** Confirmed (by reading; no test was run)
- **Fixed:** 2026-12-23, with SR-046, by the change "copying or uploading a file into a package version that others own is
  refused, as publishing it is" (package SRF-OWN-1): the commits of PyPI and RubyGems (`joinVersion`), Hex (`commitDocs`), Helm
  (`commitProv`) and Conan (`commitMetadata`) claim under the package lock, in the transaction that stores the file.
- **Module:** Sweep: A second write path (copy, move, promote, import, remote fill) does not apply the rules the format's
  publish applies
- **Location:** 
  - `internal/formats/helm/copy.go:84-86` (branch), `:158-167` (`completeCopied`, `LinkItem` at `:166`)
  - `internal/formats/nuget/copy.go:68-72` (branch), `:157-190` (`copyOntoStored`, `LinkItem` at `:172`,
    `CopySymbols` at `:180`)
  - `internal/formats/npm/copy.go:58-63` (branch), `:177-192` (`linkCopied`, `LinkItem` at `:183`)
  - `internal/formats/pypi/copy.go:222-224` (return before `Claim` at `:226`)
  - the rule on the direct path: `internal/formats/helm/upload_prov.go:113` (`CheckOwnership`),
    `internal/formats/nuget/handlers_symbols.go:94` (`CheckOwnership`) and `:172` (`Claim` in the commit)
- **Description:** Each of the four hooks has a branch for a version the target already holds with the
  same lead file (`lead.Unchanged`). The branch links the further files the copy brought to the held
  version and returns. `e.Packages.Claim` stands only in the branch for a new version (`storeCopied`),
  so the ownership decision of R-AUTHZ-018 is never taken for the caller of such a copy. The copy core
  decided only `deploy` on the target paths (`internal/files/copy.go:579-625`), which is what package
  ownership is meant to narrow.
  - Helm: a `.prov` the held version lacked joins it. The direct path (`POST api/prov`) asks
    `CheckOwnership` first and runs `checkProvenance` (signed file name and SHA-256). A provenance file is
    published once per version (`provAbsent`, `helm_provenance_exists`), so the slot is taken for good.
  - NuGet: a `.snupkg` and its PDB items join the held version and `CopySymbols` writes their symbol
    rows. The symbol push asks ownership twice (request and commit). No check binds a PDB to the
    package's binaries, only the id and version of the symbol package.
  - npm: a provenance bundle joins the held version and the package's revision moves. A bundle the copy
    replaced under `overwrite` is not refused either (Helm and NuGet refuse `Replaced`).
  - PyPI: `fresh` counts distribution files only. A copy that brings only companions
    (`<file>.metadata`, `<file>.provenance`) to files the target holds returns at `:222` before `Claim`;
    the companions were linked, or replaced under `overwrite`, by the core and are served from their
    item paths (`internal/formats/pypi/routes.go:273-305`).
  The correct siblings take the decision on every branch: OCI and Ollama (`copiedVersion`), Debian,
  vsx, CRAN, and Maven before `joinCopied`.
- **Trigger condition:** A caller with `deploy` in the target repository who is not an owner of the
  package, and `read` on any repository of the same format that holds the same version with the same
  lead bytes plus a companion of the caller's making (for example the caller's own repository, to which
  the public archive was published again). The caller copies that version into the target.
- **Impact:** A non-owner attaches a file to another owner's published version. Helm: a provenance
  file signed by a key of the caller's choice occupies the version's only provenance slot; the owner
  can no longer publish theirs and `helm verify` fails or verifies against the wrong signer. NuGet:
  the symbol server of the target serves PDBs the owner never pushed for the owner's package, and the
  owner's later symbol push is refused (`nuget_symbols_exist`). npm: a bundle is stored and shown for
  the version; it is offered to npm clients only when the trust step vouches for it against the public
  Sigstore, which bounds the effect. PyPI: with `overwrite`, the `.metadata` file pip resolves from is
  replaced for a file the caller does not own (weakest of the four; needs `overwrite`).
- **Fix recommendation:** Take `e.Packages.Claim(..., OwnershipWrite{Publish: true})` before the
  held-version branch in all four hooks, as `oci/copy.go` and `deb/copy.go` do on every copy. In npm
  refuse a `Replaced` bundle and in PyPI refuse a `Replaced` companion of a file the copy did not bring.
  Helm: run `checkProvenance` on a `.prov` that joins a held version.
- **Regression test:** State tier, in process, bytes of data, one case per format in its own copy
  test: target holds `p 1.0.0` owned by A; B (deploy, not owner) copies `p 1.0.0` with the same lead
  and one companion from a second repository; expect the ownership refusal and no linked item.
  Milliseconds each; no client, no new leg.
- **Dependencies:** [SR-046](module-18-formats-added-later.md#sr-046) (same flaw, other formats; one fix pattern for all seven).

<a id="sr-235"></a>

### SR-235: A Debian package file the upload's reader refuses is copied out of a remote and listed by a local repository

- **Severity / CWE:** Low / CWE-345 (Insufficient Verification of Data Authenticity), CWE-424
- **Status:** Confirmed (by reading; the effect of a name outside the grammars on the index build was
  not traced to the end, see Description)
- **Fixed:** 2026-12-25, by the change "a Debian package an upload would refuse, and a chart's signature that belongs to another
  chart, are no longer copied into a local repository" (package SRL-COPYREAD-1; R-DEB-006, R-DEB-037, Q-DEB-1170): the remote
  marks such a package file, and a copy of its version is refused with the file and the reason. A unit test holds it. The state
  before the fix was read by the builder, not run.
- **Module:** Sweep: A second write path (copy, move, promote, import, remote fill) does not apply the rules the format's
  publish applies
- **Location:** 
  - `internal/formats/deb/remote_fill.go:41-58` (`InspectFill` returns `nil, nil` for a refused file),
    `:63-76` (`fillIdentity` takes the index row's name and version then)
  - `internal/formatdata/deb/describe.go:161` (`debfile.Read(..., untrusted.Limits{})`), `:200-222`
    (`cachedParagraph` writes a paragraph made from the index row when the reader refused the file)
  - `internal/formats/deb/copy.go:26-57` (`VersionClosure`), `:95-146` (`OnItemsCopied`), `:199-245`
    (`store` hands `Control: b.Control` to `RecordUpload`)
  - the rule on the direct path: `readPackage` with `Descriptor().Limits`
    (`internal/formats/deb/format.go:208`, `Entries: 1000`) and the grammars of R-DEB-002
- **Description:** An upload reads the control archive within the descriptor's limits, checks package,
  version and architecture against the grammars and refuses what it cannot index ("never stored
  unindexed", Q-DEB-4). A remote stores a file that reader refuses (the fill passes it uninspected, by
  design, H-2093). The job `deb-remote-describe` then writes its row either from a second read with the
  default limits (10,000 entries, no grammar check) or, when that read fails too, from a paragraph it
  builds out of the upstream's index row. The copy's closure and hook take every row alike: they build
  the pool path and the local binary row from the row's strings and store the row's control paragraph
  as the local package's. Nothing marks a row whose paragraph is not the file's, and the copy does not
  read the file. `deb_binaries` has no CHECK on package, version or architecture
  (`internal/meta/postgres/migrations/00060_deb.sql:30-39`). Not verified: what the index builder does
  with an architecture or name outside the grammars; the suite and component are backstopped by CHECK
  constraints (`00060_deb.sql:15,47`), which turn such a copy into a constraint error.
- **Trigger condition:** A remote Debian repository whose upstream serves a `.deb` that is not a
  readable package, or whose control archive has more than 1000 entries, or whose control names break
  R-DEB-002, listed in the upstream's `Packages` index. A client fetches it once, the describe job runs,
  and a user with `read` there and `deploy` in a local Debian repository copies the version.
- **Impact:** The local repository lists, in the `Packages` index it signs with its own key
  (Q-DEB-157), a file with control data that came from the upstream's index and not from the file.
  What an upstream only claimed gets the local repository's signature, and a file the local
  repository would refuse as an upload is among its packages. apt still checks the file's digest
  against the signed index, so the bytes served are the bytes listed; the wrong part is the paragraph.
- **Fix recommendation:** Keep on the cached row whether its paragraph was read from the file within
  the upload's limits and grammars (a column or an item property, as `pub.unread` and
  `conan.unchecked` do), and have `VersionClosure` refuse a version with such a file with the words
  Conan's `whole()` uses ("An upload of ... would be refused"). Use the descriptor's limits in
  `DescribeCached` so that upload and describe agree.
- **Regression test:** State tier: a cached row written by `cachedParagraph` with a read error, then
  `VersionClosure` on its version; expect a refusal. One case, bytes, milliseconds, in the Debian
  copy test.
- **Dependencies:** [SR-114](module-07-language-formats.md#sr-114) (same class, other formats).

<a id="sr-236"></a>

### SR-236: pub, Composer and Helm provenance files copied out of a remote become local without the archive checks of a publish

- **Severity / CWE:** Low / CWE-345 (Insufficient Verification of Data Authenticity), CWE-424
- **Status:** Confirmed (by reading)
- **Fixed:** 2026-12-25, by the changes of SR-114 and SR-235 (packages SRL-COPYMARK-1 and SRL-COPYREAD-1; R-PUB-013, R-HELM-023,
  Q-STOR-2210, Q-HELM-900). An archive marked `pub.unread` is not copied, and a copy holds the provenance file it brings to the
  chart beside it. Unit tests hold it; pub has no copy test of its own. Composer's half is written down and not built: a version
  copied out of a Composer remote keeps its upstream's entry, the gap H-5049 of
  [file-transfer.md](../../security/file-transfer.md).
- **Module:** Sweep: A second write path (copy, move, promote, import, remote fill) does not apply the rules the format's
  publish applies
- **Location:** 
  - pub: `internal/formats/pub/fill.go:67-100` and `:102-185` (row from the listing, item property
    `pub.unread`), `internal/formats/pub/copy.go:36-88` and `:134-157` (`copiedRow` takes any live row;
    no line of the copy reads `pub.unread` or `pub.unchecked`)
  - Composer: `internal/formats/composer/hooks_remote.go:28-108` (`commitFill` records the upstream's
    entry, the archive is not read), `internal/formats/composer/copy.go:25-75` and `:200`
    (`promotedEntry` keeps the entry); the publish rule: `internal/formats/composer/upload.go:150-185`
    (`readArchive`: `composer.json` of the archive must name the package and version)
  - Helm: `internal/formats/helm/remote_fill.go:48-54` (a `.prov` joins the version as it came),
    `internal/formats/helm/copy.go:133-137` (linked to the new local version); the publish rule:
    `internal/formats/helm/upload_prov.go:59-70` (`checkProvenance`)
- **Description:** Three more formats where the local version a copy writes rests on what an upstream
  listed and not on what the publish would read from the bytes.
  - pub: an archive the reader refuses (a bound or a rule of R-PUB-004, unsafe paths included) is
    stored by the remote with the listing's pubspec and the mark `pub.unread` (H-4327). The copy
    carries the row and the mark into a local repository; R-PUB-013 says the copy "runs the publish's
    checks in the target", and the spec's security note says an unsafe archive is "refused at publish".
    Conan is the correct sibling: `conan/copy.go:137-146` refuses a revision marked unchecked.
  - Composer: the remote never opens the archive. The copy writes the local version from the upstream's
    entry, so name, version, `require` and autoload of the local `packages.json` entry are the
    upstream's claims. The closure refuses dev versions and a dist type other than zip by the entry's
    own claim.
  - Helm: a `.prov` the remote cached joins the copied local version without the check that it signs
    this archive's file name and digest.
- **Trigger condition:** A remote whose upstream serves an archive that differs from its listing (pub:
  one the reader refuses; Composer: any archive whose `composer.json` names something else; Helm: a
  `.prov` of another chart), a first fetch through the remote, and a user with `read` there and
  `deploy` in a local repository of the format who copies the version.
- **Impact:** A local repository, whose content members take as published under the publish's rules,
  holds and serves a version those rules would refuse, described by the upstream's words. The bytes
  are the ones the upstream served; the weakening is of the local repository's promise, not a new way
  to place bytes. For pub the mark travels with the item, so the state is at least visible.
- **Fix recommendation:** pub: refuse in `OnItemsCopied` a lead that carries `pub.unread` (and decide
  `pub.unchecked` the same way). Composer: read the archive in the copy (`readArchive` on the stored
  blob) or have the remote's fill record that the archive was read and matches, and refuse the rest.
  Helm: run `checkProvenance` on a copied `.prov`, refuse the unit on a mismatch.
- **Regression test:** State tier, one case per format in its copy test: pub, a source item with
  `pub.unread`; Composer, a zip whose `composer.json` names another package; Helm, a `.prov` naming
  another file. Expect the refusal code of the publish. Bytes of data, milliseconds each.
- **Dependencies:** [SR-114](module-07-language-formats.md#sr-114), [SR-102](module-06-registry-formats-and-uploads.md#sr-102)
  (same class; the fix for the facts and for the `.prov` lands in one hook).

<a id="sr-237"></a>

### SR-237: A copy or move carries a file larger than the target's storage.maxUploadSize into it

- **Severity / CWE:** Low / CWE-424 (Improper Protection of Alternate Path)
- **Status:** Confirmed (by reading; whether the owner means the limit for copies is not stated in
  R-STOR-019)
- **Fixed:** 2026-12-23, with SR-030, by the change "a copy or move takes only what you could download from the source" (package
  SRF-COPY-1; R-STOR-019): a file above the target's `storage.maxUploadSize` is refused with the code an upload answers.
- **Module:** Sweep: A second write path (copy, move, promote, import, remote fill) does not apply the rules the format's
  publish applies
- **Location:** `internal/files/copy.go:579-625` (`refuseUnit`: `deploy`, include and exclude patterns,
  quota; no size limit); the rule on the other write paths: `internal/files/deploy.go:189-235`
  (`maxUpload`, `deployFile`), `internal/files/deploy_checksum.go:94-101`
- **Description:** A repository's `storage.maxUploadSize` bounds a single file. An upload applies it,
  and so does deploy-by-checksum, which stores no new bytes either. The copy's per-unit decision
  applies the target's patterns and quota but not this limit, so a file of any size the source holds is
  linked into the target.
- **Trigger condition:** A target repository with `storage.maxUploadSize` set, a caller with `deploy`
  there and `read` on a repository (a remote's cache or a local one without the limit) that holds a
  larger file, and a copy or move of it.
- **Impact:** The per-file bound an administrator set for a repository does not hold for copied
  files. The quota still bounds the total, and no bytes are stored twice, so the effect is a policy
  that is not enforced, not a resource exhaustion.
- **Fix recommendation:** In `refuseUnit` read `maxUpload(op.target)` once per copy and refuse a unit
  with a file above it with `CodeTooLarge`, naming `storage.maxUploadSize` as the upload does; or
  state in R-STOR-019 that the limit is for uploads only.
- **Regression test:** Unit test of `refuseUnit` with a target whose limit is 10 bytes and a unit
  with an 11-byte file; expect the refusal. Microseconds, no data.
- **Dependencies:** [SR-030](module-10-stored-content-and-file-serving.md#sr-030) (same
  decision point, `decideUnits`; the two checks belong side by side).

## Documented gaps the review met again

Gaps the project has already written down (an `H-` id, a decision), met again in the code. They are not findings.

| Documented as | What | Severity | Where |
|---|---|---|---|
| H-4327 (`docs/spec/formats/pub.md:1947`) | A remote's archive Quader does not read has only its listing's row; the copy of such a row is not named there | Low | `internal/formats/pub/fill.go:102-185` |
| H-2093 (`docs/spec/formats/debian.md:5569`) | A refused package file is described by the index row's facts only; the copy of such a row is not named there | Low | `internal/formatdata/deb/describe.go:200-222` |
| H-4210 (`docs/spec/formats/composer.md:2057`) | A remote's archive from a version-control host is checked against nothing its publisher stated | Low | `internal/formats/composer/hooks_remote.go:28-108` |
| H-3300 (`docs/spec/formats/helm.md:1656`) | A remote's archive whose index entry has no digest is stored unverified | Low | `internal/formats/helm/remote_fill.go` |

## Checked and found sound

| Defence | Where |
|---|---|
| OCI and Ollama copies take the ownership decision on every branch and refuse a closure item without a row or a foreign layer | `internal/formats/oci/copy.go`, `internal/formats/ollama/copy.go` |
| An OCI remote parses a manifest with the push's parser and stores nothing on a refusal | `internal/formats/oci/remote.go:534-545`, `:670-717` |
| Debian copy claims on every copy and refuses other bytes of a held file (`refuseCopied`); a readable file whose control data differs from the index answers 502 at the fill | `internal/formats/deb/copy.go:95-146`, `:260`, `internal/formats/deb/remote_fill.go:63-76` |
| Go: the fill refuses what the zip and `.mod` rules refuse and writes no row; the copy claims; a repeated copy adds nothing | `internal/formats/go/remote_fill.go`, `internal/formats/go/copy.go` |
| vsx: claim on every copy; the fill refuses an unreadable, mismatched or badly signed extension; the copy refuses a row without contents | `internal/formats/vsx/copy.go`, `internal/formats/vsx/fill.go` |
| CRAN: claim on every copy; the fill refuses an unread or misplaced package (502) | `internal/formats/cran/copy.go`, `internal/formats/cran/fill.go:36-60` |
| Maven: `Claim` before `joinCopied`, so a file added to a held version is decided (the version policy gap is reported elsewhere) | `internal/formats/maven/copy.go` |
| Cargo, Composer, pub, Go and Ansible: the branch for a held version adds no file, so no decision is missing there | the `repeat` or `done` branches of each `copy.go` |
| Terraform: claim before the insert; `sameCopy` refuses every item that is not unchanged; providers only out of a local repository; `provenSums`; the mirror's fill refuses a file without inspection | `internal/formats/terraform/copy.go`, `internal/formats/terraform/mirror_handlers.go:331-343` |
| Ansible: a collection's fill reads the archive as an upload does and answers 502 on another identity; the copy claims | `internal/formats/ansible/remote_fill.go:33-83`, `internal/formats/ansible/copy.go` |
| Conan refuses a copied revision past the bounds of the archive check (`whole()`), the pattern the pub and Debian copies lack | `internal/formats/conan/copy.go:137-146` |
| Hex: the fill refuses a tarball it cannot read (502) | `internal/formats/hex/fill.go` |
| npm copy reads `e.TargetConfig` for `latestGuard`; no other publish-time repository setting exists that a copy hook misses (grep of `Repo.Config`, `settingsOf(`, `TargetConfig`) besides the reported Maven one | `internal/formats/npm/copy.go:147` |
| NuGet and Helm refuse a companion the copy replaced on a held version (`nuget_symbols_exist`, `helm_provenance_exists`) | `internal/formats/nuget/copy.go:165-171`, `internal/formats/helm/copy.go:162-165` |
| The copy core decides source read (delete for a move), target `deploy`, the target's patterns and its quota per unit, and the shadowing rule R-REPO-048 on the target package | `internal/files/copy.go:363-400`, `:515-625` |
| `copyWriter.Claim` and `AutoClaim` decide as the caller of the copy; an auto claim with no basis fails closed when the target is behind a virtual | `internal/formathost/copy.go:137-175`, `internal/repository/routing.go` |
| Formats that take no copy (apk, conda, rpm, huggingface, clamav) are refused before a plan is made | `internal/files/copy.go:242-266` (`copyMode`, `Descriptor.NoCopy`) |
| The npm importer reads the tarball's `package.json` and refuses another name or version than the listing | `internal/importer/npm.go:267-310`, `:342-349` |
| Debian suites and components are held to their grammar by CHECK constraints whichever path wrote them | `internal/meta/postgres/migrations/00060_deb.sql:15,47` |

## Not reviewed

The places of this class the reviewer listed and did not read.

| Not read | Why |
|---|---|
| `internal/importer/nuget.go` and `internal/importer/ansible.go` `Publish` | Already reported by a module reviewer; not read again |
| `internal/formats/rawdeploy.go` and each format's raw deploy path | Time; a further second write path of this class |
| Restore hooks (`OnItemsRestored`) and the trash's restore as a write path | Time |
| `internal/formats/rubygems/copy.go`, `internal/formats/hex/copy.go` beyond the reported ownership finding | Already reported; content rules of their copies not compared |
| The fills of rpm, apk, conda and huggingface | No copy leads into these formats; their fill rows were not compared with their publish |
| Generic repositories as a copy target (`ServedAtFiles`, no copier) | Has no publish rules beyond the core's; not compared in detail |
| Ansible role archives in a copy | The `ArtifactPath` check seems to exclude them; not traced |
| Terraform: a remote's module archive (zip allowed, no root configuration required) copied into a local registry | Seen at `internal/formats/terraform/remote_modules.go:585-650` against `archive.go:79`; the local side's handling not traced, so not reported |
| OCI: the push refuses a manifest whose declared blob sizes differ from the stored ones (`handlers_manifest.go:511-548`); the copy's closure checks existence only | Whether a remote's blob fill can leave such a difference was not traced |
| What clients (helm, pip, npm, apt, debuggers, composer, pub) do with the mismatches named above | Not verifiable by reading |

## Notes

- The ownership flaw now stands in seven copy hooks (RubyGems, Hex, Conan reported before; npm, NuGet, Helm,
  PyPI here). The hooks that are right share one shape: `Claim` directly after `EnsureLocked` and before any
  branch on what the target holds. A kit case of the format contract ("a copy onto a held version by a
  non-owner links nothing") would hold every present and future format to it at one constant cost.
- `linkUnit` copies the source's signatures to target items the copy left unchanged
  (`internal/items/copy.go`, `copySignatures`). Signatures are bound to content (Q-STOR-764), so this was
  judged by design and is not a finding; it is named because it is the one write of a copy that no hook sees.
- A Debian remote's suite or component outside the local grammar fails a copy with a database constraint
  error instead of a worded refusal. Robustness, not security.
- `DebForgetCachedRow` in the describe job removes another item's row of the same package, version and
  architecture; not followed further.
- Severity was set by what a holder of `deploy` gains beyond what `deploy` already gives. For the three
  content findings that gain is small (the bytes are the upstream's either way), hence Low.
