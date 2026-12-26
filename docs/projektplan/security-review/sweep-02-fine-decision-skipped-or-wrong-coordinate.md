# Security review · sweep 2: The fine-grained authorization or ownership decision is skipped, taken late or taken on another coordinate on one branch of a format handler

Part of the [security review report](../SECURITY_REPORT.md). After the modules were read, the flaw classes their findings share
were named, and one reviewer per class searched the whole tree for further places of the same class, at the code of commit
`4cbed434e1`. Static reading only; nothing was built, run or changed. A finding stands as its reviewer wrote it and was not
checked a second time.

## The flaw class

The dispatcher only makes a coarse, repository-level check; every grant of the repository matches it whatever its package and
path patterns say (`internal/authz/pattern.go` `matchesIn`). The package/version/path decision (`Host.Authorize`) and the
ownership rule (`CheckOwnership`, `Claim`, `EnforceTx`) are each handler's duty, and the host commits when no decision was
recorded (`Host.recheck` returns nil for an empty list). The mistake has four forms: (1) a branch that reaches `Commit`,
`Write`, `Link`, `DeleteItems` or `Remote().Artifact` without `Authorize` (a name that does not split, a remote road, a mount);
(2) the decision is taken on a coarser or different coordinate than what is written or listed (the model's document path for
every file of a commit, the collection but not the version path, the longest-name reading of an ambiguous file name, the virtual
repository but not its deploy target, the principal but not the registry token's grant); (3) the body is spooled and parsed
before the decision although the URL or an early form field names the package, and request properties are decided at that moment
on the repository coordinate; (4) a write, delete or signature route that asks `deploy`/`delete` but not the ownership its
publish asks. The correct sibling authorizes the exact package, version and every path before the body is read (rpm for a
well-formed name, apk, conda, npm, Cargo, Go, Maven), decides each committed path (OCI, Helm, Ollama), and claims in the commit
transaction.

First seen in: [SR-019](module-08-os-and-infrastructure-formats.md#sr-019), [SR-046](module-18-formats-added-later.md#sr-046),
[SR-081](module-04-management-api-a-to-m.md#sr-081), [SR-082](module-04-management-api-a-to-m.md#sr-082),
[SR-098](module-06-registry-formats-and-uploads.md#sr-098), [SR-100](module-06-registry-formats-and-uploads.md#sr-100),
[SR-106](module-07-language-formats.md#sr-106), [SR-113](module-07-language-formats.md#sr-113),
[SR-117](module-08-os-and-infrastructure-formats.md#sr-117), [SR-171](module-14-scanners-processes-format-host.md#sr-171),
[SR-198](module-18-formats-added-later.md#sr-198), [SR-272](module-06-registry-formats-and-uploads.md#sr-272),
[SR-273](module-07-language-formats.md#sr-273).

What the reviewer says it read: Listed 31 sibling places (the write, delete and remote-fetch handlers of the 25 format packages
from 369 sink hits, plus the format host's ingest and writer, its upload sessions, the dispatcher with the /files/ deploy, the
registry enforcer and the management API's package operations) and read 26 of them to the decision and the sink; 5 were read
only in part or left to the reviewers that hold them (Hugging Face upload routes, NuGet symbols with Terraform and RubyGems
publish detail, the copy and removal hooks, virtual member read roads and listing routes, the management API's file operations).

## Findings

2 Info.

| ID | Severity | Status | Title |
|---|---|---|---|
| [SR-310](#sr-310) | Info | Confirmed | PyPI, Helm, RubyGems and pub spool and parse a /files/ deploy before the decision on the package its path names |
| [SR-311](#sr-311) | Info | Confirmed | A Helm provenance file joins a held version on an ownership answer taken before the commit transaction |

<a id="sr-310"></a>

### SR-310: PyPI, Helm, RubyGems and pub spool and parse a /files/ deploy before the decision on the package its path names

- **Severity / CWE:** Info / CWE-696 (with CWE-400)
- **Status:** Confirmed (the order `Spool` -> archive read -> `publish` -> `Authorize` read in all four `RawDeploy`
  functions; the dispatcher's check before them read as repository level only). Not run.
- **Fixed:** 2026-12-24, by the change "a Python file, Helm chart, gem or Dart package you may not publish is refused before its
  upload through /files/ is taken" (package SRI-RAWDEPLOY-1; R-PYPI-011, R-HELM-011, R-GEMS-011, R-PUB-011, Q-PYPI-112,
  Q-HELM-80, Q-GEMS-100, Q-PUB-100). A path that names the package and the version is decided before the body is read, with the
  target the publish asks later. Unit tests, one for each format, hold it. What stays: a path that names no package is still
  read, because the answer says where the file belongs.
- **Module:** Sweep: The fine-grained authorization or ownership decision is skipped, taken late or taken on another
  coordinate on one branch of a format handler
- **Location:**
  - `internal/formats/pypi/upload.go:119` (`RawDeploy`: `dist.Parse` of the file name at 121, `Spool` at 127,
    `f.read` at 131, `publish` at 135; the decision is `Authorize` at 334 and `CheckOwnership` at 359)
  - `internal/formats/helm/upload.go:113` (`RawDeploy`: `Spool` at 120, `f.read` at 124, `publish` at 132; the
    decision is `Authorize` at 293 and `CheckOwnership` at 308)
  - `internal/formats/helm/upload_prov.go:212` (`rawDeployProv`: `spoolProv` at 213, `readProvenance` at 217,
    `Authorize` at 225, although `provOf(rq.Path.Path)` gave name and version before; 64 KiB at most)
  - `internal/formats/rubygems/deploy.go:16` (`RawDeploy`: `Spool` at 20, `f.read` at 24, `publish` at 31; the
    decision is `internal/formats/rubygems/push.go:274` and `:285`)
  - `internal/formats/pub/deploy.go:21` (`RawDeploy`: `Spool` at 25, `f.read` at 30, `publish` at 38; the decision
    is `internal/formats/pub/publish.go:206` and `:222`)
  - Correct siblings: `internal/formats/hex/publish.go:76-81` (a deploy whose path names the version is
    authorized before the spool), `internal/formats/go/upload.go:94-105` and `:188-191`,
    `internal/formats/composer/upload.go:225-248`, `internal/formats/npm/deploy.go:33-56`,
    `internal/formats/cran/upload.go:73-91`, `internal/formats/apk/upload.go:188-202`,
    `internal/formats/conda/upload.go:72-87`, `internal/formats/maven/upload.go:141-158`
- **Description:** A `PUT` through `/files/` into a repository of one of these formats is handed to the format's
  `RawDeploy` (`internal/api/dispatch/files.go:26`). The only decision before it is the dispatcher's coarse one:
  `deploy` on the repository, with no package and no path, which every grant and every token scope of the
  repository passes whatever its patterns. Each of the four functions then spools the whole body, opens the archive
  and reads its metadata, and only then calls `publish`, where `Authorize` on the package, the version and the path
  and `CheckOwnership` run. The path already names what is published: the PyPI file name parses to project and
  version before the spool (line 121), and Helm, RubyGems and pub refuse every path that is not the canonical one
  of the archive read (`charts/<name>/<name>-<version>.tgz`, `gems/<full>.gem`,
  `packages/<name>/versions/<version>.tar.gz`). Eight other formats' `/files/` deploys decide on the path's
  coordinate before the body. Nothing is stored without the decision: `publish` authorizes before the commit. The
  decisions of the spec that introduced these deploys (Q-PYPI-25, Q-HELM-36, Q-GEMS-15, Q-PUB-15) do not name the
  order; Hex records its like order for the API publish as Q-HEX-60 and exempts the deploy by path from it.
- **Trigger condition:** A caller who holds `deploy` in a local repository of one of the four formats (or in the
  deployment target of a virtual one) only for other packages or paths, or who is not an owner of the named package,
  sends a `PUT` to the path of that package. No special configuration.
- **Impact:** Per refused request the server takes the body up to the repository's upload limit (pub: 100 MiB),
  hashes it and parses the archive with the format's reader before it answers 403 or 404. A bounded cost by an
  authenticated deployer; no disclosure, nothing stored. Because no write decision is recorded at the first
  `Spool`, these four roads are also among those where properties sent with the request are decided on the
  repository's coordinate (the reported finding named below), which that finding lists as not traced for them.
- **Fix recommendation:** Decide on the path before the spool, as `hex/publish.go:76-81` does, and keep the
  decision on the archive's own identity after the read:

  ```go
  if c := f.Classify(rq.Path); c.Package != "" {
      t := formats.Target{Package: c.Package, Version: c.Version, Path: rq.Path.Path,
          Actions: []formats.Action{formats.ActionDeploy}}
      if err := rq.Host.Authorize(ctx, rq, t); err != nil {
          return formats.Deployed{}, err
      }
  }
  ```

  For PyPI build the target from `file` (line 121) and its canonical path. A path the format cannot classify keeps
  today's order. With a decision recorded before the spool the properties of the request are decided on the
  package as well.
- **Regression test:** Per format, unit tier on the format test host with a spool that counts bytes: a subject
  whose `deploy` grant names package `a` only sends `PUT` to the canonical path of package `b`. Expect 403 or 404
  and zero bytes handed to the spool. A few bytes each, milliseconds, four cases.
- **Dependencies:** [SR-273](module-07-language-formats.md#sr-273) (the form
  road of the same file), [SR-117](module-08-os-and-infrastructure-formats.md#sr-117),
  [SR-171](module-14-scanners-processes-format-host.md#sr-171), [SR-198](module-18-formats-added-later.md#sr-198) (what the path
  of a `.gem` names), [SR-019](module-08-os-and-infrastructure-formats.md#sr-019); Q-HEX-60, H-334

<a id="sr-311"></a>

### SR-311: A Helm provenance file joins a held version on an ownership answer taken before the commit transaction

- **Severity / CWE:** Info / CWE-367
- **Status:** Confirmed at the code (`publishProv`, `commitProv` and the archive's commit hook read). Not run; the
  window is the time between the pre-check and the commit of one request.
- **Fixed:** 2026-12-23, with SR-046, by the change "copying or uploading a file into a package version that others own is
  refused, as publishing it is" (package SRF-OWN-1).
- **Module:** Sweep: The fine-grained authorization or ownership decision is skipped, taken late or taken on another
  coordinate on one branch of a format handler
- **Location:** `internal/formats/helm/upload_prov.go:108` (`publishProv`: `CheckOwnership` at 113, before the
  transaction), `internal/formats/helm/upload_prov.go:237` (`commitProv`: `EnsureLocked` at 242, the version
  check, `LinkItem` at 259, no `Claim`); compare `internal/formats/helm/hooks.go:46-111` (`commitArchive` claims
  under the package lock), `internal/formats/helm/handlers_local.go:420` (the delete claims in its transaction),
  `internal/formats/hex/docs.go:160` (docs delete claims in the transaction)
- **Description:** Both provenance roads (`POST api/prov` and `PUT /files/.../<archive>.prov`) end in
  `publishProv`. It asks the package's ownership with `Host.CheckOwnership`, which locks and claims nothing, then
  commits the file. The commit hook `commitProv` takes the package row lock and checks that the version is still
  live with the same archive, but it does not ask the ownership again with `Packages.Claim`, as the chart's own
  commit and the chart's delete do in their transactions. A change of the package's owners between the pre-check
  and the commit is therefore not seen. The host's `recheck` before the commit repeats the permission decisions,
  not the ownership rule.
- **Trigger condition:** A local Helm repository where package ownership applies; a caller who is an owner when
  the pre-check runs and is removed as an owner before the commit of the same request. The file must still be a
  provenance text that names the held archive and its digest, and the version must have none yet.
- **Impact:** One provenance file is added to a version by a caller whose ownership ended within the same request.
  The archive is not changed, the file is published once and is not verified by Quader on the way in. A narrow
  race; integrity of one companion file.
- **Fix recommendation:** Ask the rule under the lock in `commitProv`, right after `EnsureLocked`:
  `c.Packages.Claim(ctx, formats.Target{Package: p.name, Version: p.version, Path: c.Path.Path, Actions:
  []formats.Action{formats.ActionDeploy}}, formats.OwnershipWrite{})`. Keep the pre-check as the early refusal.
- **Regression test:** Package `helm`, unit tier on the format test host: commit a provenance file through the
  hook with a subject that is no owner of the held chart (the pre-check stubbed to allow). Expect the commit
  refused and no item linked. Bytes, milliseconds.
- **Dependencies:** [SR-046](module-18-formats-added-later.md#sr-046) (its note on the pre-check without a claim in
  `rubygems.joinVersion` and `hex.commitDocs` is the same
  shape); H-662 (the documented like for OCI blob commits)

## Documented gaps the review met again

Gaps the project has already written down (an `H-` id, a decision), met again in the code. They are not findings.

| Documented as | What | Severity | Where |
|---|---|---|---|
| Q-HEX-60 (`docs/spec/formats/hex.md:1876`) | The Hex API publish (`POST api/packages/<name>/releases`) decides `deploy` on the release only after the tarball (at most 16 MiB) is spooled and read, though the URL names the package; recorded as a chosen option with this cost | Info | `internal/formats/hex/publish.go:76-105` |
| H-334 (`docs/security/nuget-publish.md:154`) | A NuGet push is read in full before the permission on its ID can be decided | Info | `internal/formats/nuget/handlers_publish.go`, `handlers_symbols.go` |
| H-662 (`docs/security/oci-uploads.md:95`) | The ownership of an image name is asked when an upload starts and finishes, not on the chunks between and not in the blob's commit | Low | `internal/formats/oci/handlers_upload.go:70-78`, `:239-285`; the same shape in `internal/formats/ollama/push.go:92-107` |
| H-2468 (`docs/security/remote-curation.md:493`; narrowed by GAP-41 and closed by SRF-DEBNAMEFORM-1 on 2026-12-26) | A Debian pool file whose name does not parse is decided by no curation rule | Low | not traced again in this sweep |

## Checked and found sound

| Defence | Where |
|---|---|
| The dispatcher's coarse decision precedes every format handler; a write through a virtual repository is decided on its deployment target; a format with a protocol of its own takes nothing through the files service | `internal/api/dispatch/dispatcher.go:455-645`, `internal/api/dispatch/files.go:26`, `internal/files/deploy.go:76-150` |
| The generic `/files/` deploy decides `deploy` (and `annotate`) on the path before the body and `overwrite` before the commit | `internal/files/deploy.go:76-97`, `:217-260` |
| An upload session is decided on its package at every call; a finalize decides `deploy` on the committed path and refuses a path of another package than the session's | `internal/formathost/uploads.go:147-173`, `:176-199`, `:280-312` |
| `DeclareChecksum` decides `deploy` on the checksum's file path with the format's classification | `internal/formathost/sidecars.go` |
| `DeleteItems` of the package writer decides `delete` on every file it takes | `internal/formathost/writer.go` (`removalAllowed`) |
| Go: zip and `.mod` paths authorized and ownership asked before the spool; the `.mod` companion is committed in the same request after the claimed zip | `internal/formats/go/upload.go:94-105`, `:170-191`, `internal/formats/go/hooks.go:33-48` |
| Composer: upload authorized on name, version and path before the body | `internal/formats/composer/upload.go:80-90`, `:225-248` |
| Cargo: the frame's JSON head is read in memory, `Authorize` and `CheckOwnership` before the crate is spooled; yank claims in its transaction; a crate download is authorized before the remote road | `internal/formats/cargo/publish.go`, `yank.go`, `handlers.go` |
| npm: the publish decides on the package document and pre-checks ownership before the body, then authorizes the tarball's and the attestation's path; metadata update, deprecation, dist-tags and unpublish authorize and claim in the transaction; a `/files/` deploy of a path that names package and version is pre-checked | `internal/formats/npm/publish.go:65-70`, `:458`, `deploy.go:33-56`, `deprecation.go:68`, `hooks.go:294` |
| Conan: `newUpload` authorizes before the spool; delete authorizes, locks, claims, then `DeleteItems` | `internal/formats/conan/upload.go`, `delete.go:58` |
| Helm: `publish` decides the archive's and the `.prov` companion's path and ownership; the chart's commit claims under the lock; `api/prov` can only decide after the signed text is read (the protocol names the version there) | `internal/formats/helm/upload.go:285-310`, `hooks.go:46-111`, `upload_prov.go:73-95` |
| Hex: deploy by path authorized before the spool; docs publish and delete, revert and retire authorize and claim | `internal/formats/hex/publish.go:76-81`, `docs.go:83`, `:160`, `revert.go:39`, `retire.go:215` |
| pub: publish, finalize, yank and discontinue authorize on name and version and claim | `internal/formats/pub/publish.go:206-222`, `yank.go:63`, `discontinue.go:136` |
| PyPI: `publish` decides the file's, the metadata's and the provenance companion's path; yank claims | `internal/formats/pypi/upload.go:328-360`, `yank.go:58` |
| CRAN, apk, conda, Maven: the path's package is authorized before the body; the file is held to its path afterwards; Maven's stamped deploy, discard and checksum declaration each decide their path | `internal/formats/cran/upload.go:73-122`, `apk/upload.go:188-224`, `conda/upload.go:72-105`, `maven/upload.go:141-158` |
| rpm (well-formed name): delete reads the target, authorizes, claims, deletes; repository documents are decided by path before the body | `internal/formats/rpm/handlers.go:284`, `upload.go:202` |
| Debian: pool delete and the coordinate change claim in their transactions (the API's own `EnforceTx` included) | `internal/formats/deb/handlers_local.go:98`, `handlers_upload.go:144`, `:198`, `internal/api/v1/deb_coordinates.go:84` |
| VSX, NuGet (delete, relist, deprecation), Ansible (deprecation, collection patch): authorize on the package and claim | `internal/formats/vsx/publish.go:114`, `delete.go:81`, `nuget/handlers_delete.go:78`, `:170`, `nuget/deprecation.go:150`, `ansible/deprecation.go:99` |
| Terraform provider companions are committed after the claimed lead of the same request | `internal/formats/terraform/hooks.go:25-41`, `:172-183` |
| OCI: monolithic upload, mount, session start and finish decide `deploy` on the blob's (or the name's document) path and ask ownership before a body is read; the mount's source is read as the caller by the host's `Link`; manifest and tag commits authorize each path and claim; a write through a virtual repository authorizes every linked path | `internal/formats/oci/handlers_upload.go:70-150`, `:239-285`, `handlers_mount.go:46-77`, `handlers_manifest.go:252-450`, `hooks.go:72-206`, `virtual_write.go:189-195` |
| Ollama: `mayDeploy` (deploy, then ownership) before the session, the monolithic body and the finish; manifest and tag commits authorize each path and claim; blobs linked through a virtual repository are authorized one by one | `internal/formats/ollama/push.go:103-240`, `:337-366`, `handlers_manifest.go:175-365`, `virtual.go:372-395` |
| Hugging Face branch and tag writes authorize the model, lock and claim | `internal/formats/huggingface/refs_write.go:94` |
| Remote roads: every `Remote().Artifact` call read has an authorizing caller (conda, CRAN, apk, Helm, Go, Conan, Cargo, NuGet package fetch, Terraform, Maven, OCI and Ollama through `gateRemote`) | the formats' `remote_handlers.go`, `handlers_remote.go`, `handlers.go` |
| The management API's yank and deprecation hand the change to the format, whose `Yank` or `Deprecate` authorizes and claims (PyPI, Hex, Cargo, RubyGems, pub, Composer, Ansible, NuGet, Helm, npm) | `internal/api/v1/yank_api.go:60-84`, `deprecation_api.go`, the formats' `yank.go`, `deprecation.go` |
| The upload token of the screen needs `deploy` on the addressed repository by the operation's declared permission; its scope narrows the caller's own rights; the deployment target's name is shown only to a caller who may deploy through the virtual repository | `internal/api/v1/upload_tokens_api.go:27-126`, `api/openapi.yaml:19216-19243`, `internal/api/v1/repositories_api.go:797-831`, `packages_api.go:1460-1485` |

## Not reviewed

The places of this class the reviewer listed and did not read.

| Not read | Why |
|---|---|
| Hugging Face upload routes in detail (`commit.go`, `lfs.go`, `preupload.go`, `xet_write.go`) | Two reported findings and four module reviewers hold them; not read again |
| NuGet symbol push and serve, Terraform publish handlers, RubyGems push and copy in detail | Held by reported findings; only the decision sites were compared |
| The formats' `copy.go` hooks (`OnItemsCopied`) and `hooks_remove.go`, `move.go`, `restore.go` | Time; the claim sites were listed by grep (17 formats claim in `copy.go`), the bodies not read |
| Virtual member read roads (`serveMember`, `memberFile`, `serveMemberFile` of apk, conda, CRAN, Helm, generic) | Only apk's was read to its `Resolver().Plan` gate; the read side is outside the write sinks the sweep names |
| Listing and index routes of the formats (which paths a list filters by `PathsAllowed`) | Time; read only for OCI and generic |
| Management API operations on stored files (`items_api.go`, `trash_api.go`, `copy_api.go`, `properties_api.go`, `ansible_tombstones.go`) | Module reviewers of the files service hold them; listed only |
| Whether a package name can have owners without a package row | Needed for the OCI note below; `AddOwner` and the reservation road were not traced |

## Notes

- Sibling places were listed from 369 hits of the write sinks (`Authorize`, `Spool`, `Commit`, `Host.Write`, `Link`,
  `DeleteItems`, `Remote().Artifact`, `CheckOwnership`, `Claim`) in the 25 format packages, plus the format host,
  the dispatcher, the files service's deploy, the registry enforcer and the management API's package operations.
- No new branch was found that reaches `Commit`, `Write`, `Link` or `DeleteItems` with no decision at all, and no
  new decision on a coarser coordinate than the path written, beyond the reported instances.
- Body-first roads where the package is named only inside the body were not reported: Debian `PUT upload/<file>`,
  Ansible publish, Helm `POST api/charts`, pub's form upload, the RubyGems push, the VSX publish (NuGet is H-334).
  Go's and Composer's `misplaced` branches and npm's deploy of a tarball whose path names no package spool with
  the coarse decision only, store nothing and have no package in the URL to decide on.
- OCI `deleteItem` (`internal/formats/oci/handlers_delete.go:82-105`) reads whether the name has a package row
  outside the transaction and skips `Claim` when it has none (a name that holds blobs only). If a name can carry
  owners or a reservation without a package row, a holder of `delete` who is no owner could remove such a blob.
  Not traced, not reported; the blob is unreferenced by definition.
- `CreateUploadToken` reads the addressed repository and its deployment target without `readsRepository(target)`;
  the declared permission (`deploy` on the addressed repository) is decided before the handler, and the target's
  name is one the caller sees anyway as a deployer through the virtual repository.
- The helper scripts of this sweep are `<scratch>/sweep02-scan.sh` and
  `<scratch>/sweep02-serve.sh`; they only grep the checkout.
