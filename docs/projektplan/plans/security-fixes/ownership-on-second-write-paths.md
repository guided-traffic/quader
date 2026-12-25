# Security fixes · The ownership or fine-grained decision missing on a second write path, and unchecked names on a write

One group of [the plan of the security review's fixes](../security-fixes-plan.md): its planner's reading of each finding in the
code and its packages. The order across groups, what two groups share and what the orchestrator settled stand in the plan;
where this page and the plan differ, the plan holds.


## Verdicts

Everything below was read in today's code (main at 089f8c4ae3). Nothing was run.

| Finding | Verdict | Read at | Note |
|---|---|---|---|
| SR-019 | holds | `internal/formats/rpm/upload.go:140-232` (`publish`), `:259-268` (`checkVersion`), `internal/formats/rpm/paths.go:232` (`fileForm`); host side `internal/formathost/state.go:180` (`recheck`), `internal/formathost/ingest.go:163` (`Link`), `:416` (`commit`), `internal/formathost/host.go:516` (`Write`) | A file name that does not split into a package runs no `Authorize` (`named` is false). After the body is read only `want != rp.file` is asked, and both spellings agree when the header's ARCH ends in a dot. The comment "deploy on it was decided above" is then untrue. The host commits: `recheck` returns nil for an empty decision list. The same request also skips the repository's include and exclude patterns, which `Authorize` applies. A dot inside ARCH is the quieter case: a decision is taken, but on a version that is not the one stored. |
| SR-046 | holds | `internal/formats/rubygems/hooks.go:125-131`, `rubygems/copy.go:75-173`, `internal/formats/hex/docs.go:174-208`, `hex/copy.go:26-66`, `internal/formats/conan/copy.go:319-362` | The branch that links a file to a held version asks no `Claim`. Three places the report does not name have the same flaw: a RubyGems copy that brings only an attestations file (returns before any claim), `internal/formats/conan/hooks.go:72` (`commitMetadata`), and `internal/formats/pypi/hooks.go:112-117` (`joinVersion`, held branch). For requests the read-only pre-check `CheckOwnership` ran earlier; for a copy nothing ran at all. |
| SR-056 | holds | `internal/formats/npm/copy.go:58-63` and `:177`, `internal/formats/nuget/copy.go:157`, `internal/formats/helm/copy.go:158`, `internal/formats/pypi/copy.go:222-226` | Same flaw in four more formats. npm also links a `Replaced` provenance bundle, which NuGet and Helm refuse. Go has a branch of the same kind (`internal/formats/go/copy.go:64-68`): a repeat is judged by the `h1:` hash, so a zip with other bytes and the same `h1:` arrives with no claim. |
| SR-047 | holds | `internal/formats/huggingface/refs_write.go:27` (`validRefName`), `:131` (`createName`), `:200` (`tagCreate`), `names.go:129` (`ValidRevision`), `local.go:619`, `cleanup.go:71-80`; `internal/cleanup/run.go:548`, `:591` | The tag name comes from the JSON body and meets only the format's own rule: `a/../b`, `a//b`, a bidirectional control or a segment over 255 bytes pass. No write counts the names of a model. Above 10,000 names the refs route answers 413 and the cleanup run of the repository fails, because one model's error is the error of its whole page. A restore from the trash (`repos.go:273`, `giveNamesBack`) can pass the bound too. |
| SR-311 (rider) | holds | `internal/formats/helm/upload_prov.go:237-261` (`commitProv`) | Pre-check only, then the link under the package lock. |
| SR-098 (rider) | holds | `internal/formats/huggingface/repos.go:161-215` (`repoDelete`) | Neither a pre-check nor a claim. The sibling `refs_write.go:94` claims. |
| SR-171 (rider) | holds | `internal/formathost/properties.go:39-73` (`readProperties`), `ingest.go:416` | With no deploy decision recorded at the first `Spool`, `annotate` is decided on the repository only; the answer is cached and never decided on the package. |
| SR-204 (rider) | holds | `internal/formats/huggingface/commit.go:278` (`checkCommitPath`), `names.go:143` (`ValidFilePath`) | Holds for a local commit. The same function also reads a remote's listing (`listing.go:222`); that half is left on purpose, see SRF-HF-1 point 5. |
| SR-321 (rider) | holds | `commit.go:150-180` (summary, description), `refs_write.go:213` (tag message) | Length only. |

## Packages

### SRF-OWN-1: Copying or uploading a file into a package version that others own is refused, in every format, as publishing it is

- **Findings:** SR-046, SR-056 (riders: SR-311, SR-098)
- **Size:** L. Each claim is a few lines, but the kit's rule meets every format and eight format packages change.
- **What is built:** the rule afterwards: *whoever changes what a version of an owned package holds passes R-AUTHZ-018 in the
  transaction of the change, by a request or by a copy.*
  1. **The host decides a copy the hook did not decide.** `copyWriter` (`internal/formathost/copy.go`) remembers the package names a
     `Claim` passed for, normalised as `AutoClaim` normalises them. After the format's `OnItemsCopied` returned without an error,
     `formatCopied` looks at the event: it is a version's unit, at least one item is not `Unchanged`, and the hook claimed nothing for
     the target package. Then it asks `Claim` itself, on the target package and version, the path of the first item that arrived, the
     action `deploy` and `OwnershipWrite{Publish: true}`. A refusal is the unit's refusal: the savepoint takes back what was linked, the
     report names the file and `package_owned_by_other_owner`, a dry run says the same. A copy whose items are all unchanged claims
     nothing, as a repeated push does.
  2. **A held companion is not exchanged by a copy where a publish could not exchange it.** npm refuses a `Replaced` provenance bundle
     (409 `npm_version_exists`), PyPI a `Replaced` companion of a file the copy did not bring, RubyGems a `Replaced` attestations file
     of a held `.gem`: what `nuget/copy.go` (`copyOntoStored`) and `helm/copy.go` (`completeCopied`) do already. Hex documentation
     (Q-HEX-61) and Conan metadata (R-CONAN-013) may change by design and stay as they are.
  3. **The request's commits claim under the package lock.** `pypi/hooks.go` `joinVersion` and `rubygems/hooks.go` `joinVersion` (the
     claim moves before the held branch, as `internal/formats/maven/hooks.go:116` has it; `FirstVersion` stays `len(live) == 0`);
     `hex/docs.go` `commitDocs`, `helm/upload_prov.go` `commitProv`, `conan/hooks.go` `commitMetadata`; `huggingface/repos.go`
     `repoDelete`, right after `EnsureLocked`, as `refs_write.go:94` does. Each uses the `OwnershipWrite` of its own pre-check, so the
     early answer and the one at the commit are the same question. `repoDelete` has no pre-check and uses `OwnershipWrite{}`, as every
     other removal does.
  4. **The kit sees the omission.** Check 27 (`internal/formats/formattest/checks_refusals.go`) judges a claim only where one was asked.
     It gains: a change case that asked `CheckOwnership` for a package, or that changed the items or versions of a package, and asked no
     `Claim` for it fails. Exceptions are named with their reason, in the style of `NoRevision`: the blob commits of OCI and Ollama
     (H-662) and names without a package row.
- **Decisions** (both the development agent's; decided by the recommendation):

  Where a copy's ownership is decided:

  | Option | For | Against |
  |---|---|---|
  | A. A `Claim` in each hook's held branch | Each hook reads like its publish | Seven patches of the same line; the RubyGems attestations branch, Go's `h1:` branch and the next format stay open until somebody finds them |
  | **B. The host asks after the hook, when the hook did not (recommended)** | One place, closes all of them and every later format, tested once; a hook that claims with `FirstVersion` keeps its own answer; the savepoint already undoes a late refusal | The refusal comes after the links were written, which costs a rollback of one unit |
  | C. The host asks before the hook, for every copier | The refusal comes first | The host would need the package lock, the display name and the live versions that each hook reads itself, and would claim for a copy that changes nothing |

  What a request's commit does when a format forgot its claim:

  | Option | For | Against |
  |---|---|---|
  | **Explicit claims, and the kit refuses an omission (recommended)** | The unit tier shows it, production keeps one path | A format outside the kit's cases is not seen; every change route needs a case already (check 9) |
  | The host claims after `OnCommit` too | Closes an omission at run time | Needs exceptions in production for blobs, replays and generated files, and hides the omission |
- **Where:** `internal/formathost/copy.go` (`copyWriter`, `formatCopied`), `internal/formats/copy.go` (the contract's comment);
  `internal/formats/npm/copy.go`, `pypi/copy.go`, `pypi/hooks.go`, `rubygems/copy.go`, `rubygems/hooks.go`, `hex/docs.go`,
  `helm/upload_prov.go`, `conan/hooks.go`, `huggingface/repos.go`; `internal/formats/formattest/checks_refusals.go` and
  `formattest/testformat`.
- **Tests:**
  - Unit, `internal/formathost/copy_test.go` (the stub copier and `fakeOwnership` exist): a hook that claims nothing and an item that
    arrived is refused; a hook that claimed is not asked twice; all items unchanged asks nothing. Data: rows in memory. Milliseconds.
  - Unit, kit check 27 over the change cases that exist: RubyGems "a platform of a version", PyPI "a second file of the version", Hex
    "documentation published", Helm "a provenance file after its archive", Conan "a metadata file", Hugging Face `delete_repo`. One new
    fault of the test format proves the rule. No new data, milliseconds; nothing grows with the number of formats.
  - Unit, one case each in the copy tests of npm, PyPI and RubyGems: a replaced companion is refused. Bytes, milliseconds.
  - Integration, one case in the area `rubygemslocal`: a user who may deploy but does not own the gem copies a second platform into a
    held version; the report refuses it with `package_owned_by_other_owner` and the version holds what it held. Two gems of about 1 KiB,
    under a second. One format is enough: the decision is the host's.
- **Gate:** `conventions`, `files`, `authz`, `npm`, `nuget`, `pypilocal`, `helmlocal`, `rubygemslocal`, `hexlocal`, `conanlocal`,
  `golocal`, `huggingfacelocal`. No migration, no chart, web or image gate.
- **Docs:** `docs/spec/storage.md` R-STOR-019 and Q-STOR-762 (amended: the host decides where the hook did not);
  `docs/spec/authorization.md` R-AUTHZ-018 (one sentence: a file that joins a held version is such a write);
  `docs/spec/formats/`: R-GEMS-013, R-HEX-013, R-CONAN-013, R-HELM-009, R-HELM-023, R-PYPI-012, R-HF-022, and npm's copy decision
  Q-NPM-101; `docs/security/file-transfer.md` ("Ownership and claims") and `docs/security/permissions.md` (row "Package ownership");
  `docs/developer/formats.md` (check 27, the copier), `docs/developer/authorization.md` ("Who asks");
  `docs/manual/administer/permissions.md` (one sentence on copies and package owners). H-662 is left; its heading is in
  `docs/security/oci-uploads.md`.
- **Depends on / collides with:** SRF-HOST-1 touches the same kit package in other files (`store.go`, `host.go`), SRF-HF-1 touches
  `huggingface/repos.go` in another function: this package lands first. Of other groups, by file: SR-102, SR-114, SR-235, SR-236 (what a
  copy may bring, the same copy hooks), SR-112 (`maven/copy.go`, not changed here). `internal/files/copy.go` is not changed. The
  superlinear-work group's SRF-LISTS-1 shares no file. None with SR-001, SR-002, SR-003-004 or KEY-LIST.
- **For the owner:** none

### SRF-HOST-1: A package is stored only after the permission on its own name was decided, whatever its file name looks like

- **Findings:** SR-019 (riders: SR-171)
- **Size:** M. The RPM part is an hour or two; the host's guard is small but sits in every format's commit, so its proof takes the day.
- **What is built:** the rule afterwards: *no commit without an allowed decision that covers the committed path.*
  1. **RPM refuses the name.** `checkVersion` holds ARCH to letters, digits and underscore (422 `rpm_malformed`); every architecture rpm
     knows fits. That closes the trailing dot and the dot inside. After the header is read, `publish` also refuses when the path had not
     named a package (`!named || want != rp.file`), with the present message that says which file name to use, so that the comment on
     the decision is true for every upload.
  2. **The host fails closed.** `requestState` gains `covers`: an allowed `deploy` decision on the request's repository whose path is the
     committed path, or whose package is the non-empty package the format's `Classify` gives that path. `ingestor.commit` and `Link` ask
     it for the lead file and each companion and answer an internal error otherwise: it is a defect of a format, not the caller's.
     `Host.Write` refuses a request that holds no allowed write decision; `annotate` alone does not count. The kit's Host applies the
     same rule to a writer bound to a request, so an omission fails in a format's unit tests.
  3. **Properties are decided on the package (SR-171).** `commit` and `Link` decide `annotate` on the decision that covers the committed
     path before `recheck`, when the request carries properties, and record it, so the re-check repeats it. The early decision at the
     first `Spool` stays as a first refusal before the body is read.
- **Decisions** (the development agent's; decided by the recommendation). What "covers" means:

  | Option | For | Against |
  |---|---|---|
  | The exact path only | Strictest | Breaks correct writes: RubyGems' attestations companion, and the files of a Hugging Face commit, which is decided on the model |
  | **The path, or the same package (recommended)** | Holds for every caller read today; catches a commit of a package nobody was asked about | A decision on one version of a package covers another version of it; the format's own check stays responsible for that |
  | Any write decision on the repository | Simplest | Catches only the empty list, not a decision on another package |
- **Where:** `internal/formats/rpm/upload.go` (`publish`, `checkVersion`); `internal/formathost/state.go` (`covers`), `ingest.go`
  (`commit`, `Link`), `host.go` (`Write`), `properties.go`; `internal/formats/formattest/store.go`, `host.go`.
- **Tests:**
  - Unit, `internal/formats/rpm/upload_test.go` (`TestR_RPM_009_WhatAnUploadRefuses`, packages from `rpmtest.Build`): an ARCH that ends
    in a dot and one with a dot inside are 422 and nothing is stored. Packages of a few hundred bytes, milliseconds.
  - Unit, `internal/formathost`: a commit without a decision, and one of package `b` after a decision on `a`, are refused and no item is
    written; a companion of the same package passes; `Write` without a decision is refused; properties are refused when `annotate` is
    allowed on another package only. Bytes, milliseconds.
  - Unit, one fault of the test format: a format that commits without `Authorize` fails the kit. Milliseconds.
- **Gate:** `conventions`, `rpmlocal`, `rpmvirtual`, `uploads`, `itempublish`, `authz`, and each format's local area once, since every
  upload passes the guard: `npm`, `nuget`, `pypilocal`, `helmlocal`, `rubygemslocal`, `hexlocal`, `conanlocal`, `golocal`,
  `mavenlocal`, `huggingfacelocal`, `ocilocal`, `ollamalocal` and the other `<format>local` areas. No migration, no chart, web or image
  gate.
- **Docs:** `docs/spec/architecture.md` Q-ARCH-225 (its choice says a request that was allowed no write takes no new index; amended: such
  a request commits nothing); `docs/spec/authorization.md` R-AUTHZ-015; `docs/spec/storage.md` R-STOR-009 (`annotate` on the package);
  `docs/spec/formats/rpm.md` R-RPM-004, R-RPM-009; `docs/security/permissions.md`, `docs/security/item-properties.md` ("Properties at
  deploy"); `docs/developer/formats.md` (the re-check, the kit), `docs/developer/rpm.md`. `docs/manual/formats/rpm.md` only if it lists
  what an upload refuses. No documented gap covers this, so none closes.
- **Depends on / collides with:** after SRF-OWN-1 (same kit package). Of other groups: SR-099 (`ingest.go`, `Link`); SR-015, SR-016,
  SR-020, SR-021, SR-059, SR-119, SR-172 are in other RPM files. A package that decides before the body is read (SR-117, SR-273, SR-310)
  fits on top of it. None with SR-001, SR-002, SR-003-004 or KEY-LIST.
- **For the owner:** none

### SRF-HF-1: Tags, branches and file names of a Hugging Face model follow the same rules as every other path, and a model holds at most 10,000 branches and tags

- **Findings:** SR-047 (riders: SR-204, SR-321)
- **Size:** M. One format, one new query, several small rules with their tests and spec rows.
- **What is built:** the rule afterwards: *a name that comes in a body is held to the rules of a name that comes in a URL, and no write
  leaves a model in a state its own readers refuse.*
  1. **One path rule for formats.** `internal/formats/handover.go` gains `CheckPath(decoded string) error` beside `CleanPath`: it is
     `repository.CheckPath` (`internal/repository/path.go:70`), which a format package may not import itself.
  2. **Names.** `validRefName` also asks `formats.CheckPath`. Branches and tags use the same function, so both are held to it.
  3. **The count.** Under the package lock `refWrite` holds, `createName` counts the model's live names by a new method of the format's
     port and refuses at `rows.MaxLocalRefs` with 422 and a sentence that names the bound. `giveNamesBack` holds the same bound and
     refuses the restore, instead of leaving names out silently. The readers keep their bound.
  4. **The tag's message** is bounded to 4 KiB instead of 64 KiB.
  5. **File paths of a commit.** `checkCommitPath` asks `formats.CheckPath` beside the format's own bound of 1,024 bytes. What reads a
     remote's listing keeps the present rule under a name of its own.
  6. **Texts (SR-321).** Summary, description and tag message refuse control characters other than tab, line feed and carriage return
     (400), where their length is checked.
- **Decisions** (the development agent's; decided by the recommendation):

  How the tag messages of a model are bounded in sum:

  | Option | For | Against |
  |---|---|---|
  | **4 KiB per message (recommended)** | With point 3 a model holds at most about 40 MiB instead of 640 MiB; no new counter. Quader stores the message and shows it nowhere | A longer annotation is refused |
  | A sum per model | Exact | One more query and one more bound to explain, for a text nobody reads |
  | Count it against the quota | Uniform | The quota counts files, not rows |

  Whether a remote's listing gets the stricter path rule:

  | Option | For | Against |
  |---|---|---|
  | **Local writes only (recommended)** | One odd file name of an upstream does not take the whole model away; the request path refuses such a file anyway | Such a name can stand in a listing |
  | Refuse the listing | One rule | A model becomes unreadable for one name |
  | Leave the entry out | Readable model | A client is told a model is complete that is not |
- **Where:** `internal/formats/handover.go`; `internal/formats/huggingface/refs_write.go`, `names.go`, `commit.go`, `local.go`,
  `listing.go`, `repos.go` (`giveNamesBack`), `port.go`; `internal/formatdata/huggingface/local.go`;
  `internal/meta/postgres/queries/huggingface_local.sql` with its generated code. No migration: the columns' CHECKs may stay wider than
  the code's bound.
- **Tests:**
  - Unit, `TestR_HF_002_NamesAndRevisions` as a table: a bidirectional control, a dot-dot segment, an empty segment, a trailing slash and
    a segment of 256 bytes are refused for a tag, a branch and a commit's file. Bytes, milliseconds.
  - Unit, against the in-memory store of `fixture_local_test.go` whose count is set, not filled: the last name passes, the next is 422, a
    restore above the bound is refused. No rows, milliseconds.
  - Unit: a control character in a summary, a description and a tag message is 400; a message over 4 KiB is refused. KiB, milliseconds.
  - Integration, one case in `huggingfacelocal` for the count query: a handful of names in two models, one of them in the trash, counts
    the live ones of one model. A few rows, under a second.
- **Gate:** `conventions`, `huggingfacelocal`, `huggingfacevirtual`, `cleanup`, `querybudget`. No migration, no chart, web or image gate.
- **Docs:** `docs/spec/formats/huggingface.md` R-HF-002, R-HF-025, R-HF-026, R-HF-036, R-HF-038 (the table of bounds: names per model,
  tag message) and Q-HF-77 amended, or a new decision block beside it; `docs/security/huggingface.md`,
  `docs/security/repository-model.md` (the path rule now holds for names from a body too); `docs/developer/huggingface.md`,
  `docs/developer/formats.md` (`CheckPath`); `docs/manual/formats/hugging-face.md` (a model holds at most 10,000 branches and tags).
  H-133 is left; its heading is in `docs/security/repository-model.md`.
- **Depends on / collides with:** SRF-OWN-1 changes `repos.go` in another function: land after it, or rebase one hunk. Of other groups:
  SR-104 (`commit.go`, `applyOps`), SR-010 (`lfs.go`), SR-012 (`handlers.go`), SR-097 and SR-101 (the xet files), SR-272, and whoever
  plans sweep 11 (SR-321 is the Hugging Face part of it). None with SR-001, SR-002, SR-003-004 or KEY-LIST.
- **For the owner:** none. The bound of 10,000 is the one the readers have today; only its answer moves to the write.

## Order

1. **SRF-OWN-1** first: package ownership applies to every repository, and it closes two findings across seven formats.
2. **SRF-HOST-1** next: it changes the same kit package. If the RPM hole should close sooner, its point 1 is separable and lands alone.
3. **SRF-HF-1** needs neither for its content. A second builder can take it at the same time; whoever lands second rebases `repos.go`.

## Not planned

None of the four findings is without a package. Riders looked at and left:

- **SR-081** (the signature of an Ansible collection is added and removed without the ownership decision): the same rule on another road,
  `internal/api/v1/ansible_signatures.go` and its store, not a format hook. A small package of its own; the sibling to follow is
  `internal/api/v1/deb_coordinates.go:82`. SRF-OWN-1 does not close it.
- **SR-117, SR-273, SR-310** (the decision comes after the body was spooled): one shared question, "decide before the body", over other
  handlers. SRF-HOST-1 does not close them.
- **SR-102, SR-114, SR-236** (what a copy may bring that a publish refuses): content rules, not the caller's right.
- **SR-272** (whether path patterns reach below a model): a design question of its own.
- **SR-305** (the item store applies no path rule itself): narrowed by SRF-HF-1 for the one format found, closed by
  SRI-ITEMPATH-1 for every format.

## Notes

- **A visible consequence of SRF-OWN-1.** Under R-AUTHZ-018 a further publish into a name that has versions and no owner needs `manage`.
  A copy of a further file into such a version is now held to that too. It is the rule a publish already follows, so no decision, but
  worth a sentence in the release note.
- **Lock order.** The ownership check runs under the package row's lock, then takes the claim row. The copy hooks of npm, NuGet, PyPI,
  RubyGems, Hex, Helm, Go and Conan (`conan/copy.go:239`) take the package lock before their held branch, so the host's question after
  the hook keeps the order. A new copier that returns without the lock would break it: the contract's comment says so.
- **A gap beside the finding, not planned.** An attestation or provenance file that arrives by copy for a file the target holds already
  is stored and linked, but the format's row does not name it (PyPI's provenance digest, RubyGems' attestations flag), so its page does
  not offer it. PyPI's present row write would also reset the upload time. This is behaviour, not access.
- **Corrections for the report:** SR-046 should also name the PyPI held branch of `joinVersion`, Conan's `commitMetadata` and the
  RubyGems copy that brings only attestations; SR-056 the Go branch by `h1:`.
- **Callers read for the host's guard.** I read every caller of `Host.Write` and of `Ingest().Commit`, `Link` and `Finalize`: each
  authorizes a write first, and each committed path is a decided path or in the decided package. The RPM case is the only omission found.
  This is reading only: the kit and the integration areas are the proof.
- **Not verified:** which formats the tightened check 27 names beyond the known cases (the builder finds out by running the kit once over
  all formats); whether a move asks the ownership of the source's package before it removes the source; whether the UI neutralises a
  bidirectional control in a remote's listing.
