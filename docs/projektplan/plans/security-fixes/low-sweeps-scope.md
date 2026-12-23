# Security fixes · Low findings · group `sweeps-scope`

One group of [the plan of the security review's fixes](../security-fixes-plan.md#the-low-findings): Low findings no package of
the Medium findings took, as two agents read them in the code on 2026-12-23 at main `49a4e7d59a`. The first assessed each
finding and wrote its options; the second checked the facts again and decided. Read only: nothing was built, run or measured. A
third reading settled names, merges and order across the groups; what it changed stands in a package's "Settled across the
groups" and holds where it differs.

The texts of the decisions below name a package as its decider did. Where the reading across the groups renamed or merged it,
the final name is:

| The decider's name | The package |
|---|---|
| SRL-ADDR-1 | SRL-UPSTREAMADDR-1 |
| SRL-NAMES-1 | SRL-ACTORNAMES-1 |
| SRL-LIMITS-1 | SRL-LIMITVIEW-1 |
| SRL-COPY-1 | SRL-COPYREAD-1 |

## Verdicts

| Finding | What it is | Reading | Verdict | Where it goes |
|---|---|---|---|---|
| SR-223 | The description of a file and the origin of its signatures show the upstream address the settings withhold | holds differently | fix | SRL-UPSTREAMADDR-1 |
| SR-224 | The signing key list of a repository names who created, promoted and retired each key to every reader | holds as reported | fix | SRL-ACTORNAMES-1 |
| SR-225 | The malware member and the release lists name who released an artifact to every reader and to anonymous | holds as reported | fix | SRL-ACTORNAMES-1 |
| SR-226 | The description of a file and the origin of its signatures name the uploader to every reader | holds differently | ask-owner | a question for the owner |
| SR-227 | The profiles of the download limits show a project Owner installation-wide use counts and administrators | holds as reported | fix | SRL-LIMITVIEW-1 |
| SR-228 | The limits explanation resolves the path of any CI project for a project Owner | holds as reported | fix | SRL-LIMITVIEW-1 |
| SR-229 | The cursors of the malware finds and of the signature findings carry the position of a hidden entry | holds as reported | fix | SRL-CURSOR-1 |
| SR-230 | The cursors of the trash lists carry the id and time of a deletion the caller is not shown | holds as reported | fix | SRL-CURSOR-1 |
| SR-235 | A Debian package file the upload's reader refuses is copied out of a remote and listed by a local repository | holds as reported | fix | SRL-COPYREAD-1 |
| SR-236 | pub, Composer and Helm provenance files copied out of a remote become local without the archive checks of a publish | holds as reported | fix | SRL-COPYREAD-1 |

## Packages

### SRL-ACTORNAMES-1: Who rotated a signing key, who released a blocked file and why are shown to internal users only

- **Findings:** SR-224, SR-225
- **Size:** M (up to a day)
- **Wave:** 1
- **What is built:**
  - Rule: an administrator's name on a signing key or a release, and a release's written reason, go to an internal caller at the main installation's own door (`internalCaller`: R-AUTHZ-030, not through a Bastion). Every other caller reads null; states and times stay.
  1. Signing keys: `signingKeyRep` takes the audience; `createdBy`, `promotedBy`, `retiredBy` are null without it, in the list and in the answers of create, promote and reinstate.
  2. Malware member: `edge.MalwareContext` gains `Names` beside `Replica`; `DescribeMalware` sets `releasedBy` only with it, so `SummarizeMalware` follows. `malwareContexts` sets it from `internalCaller`, the controller's queue sets it for its administrators. Decision: a second field, not a reuse of `Replica`, because the controller's queue deliberately names no replica.
  3. Release answers: `malwareReleaseRep` (finds list, `GetMalwareBlob`, the create answer), `releaseRep` and `refusalRep` (the signature gate's lists) take the audience and answer `releasedBy` and `reason` null without it.
  4. Schema: `reason` of `MalwareRelease`, `SignatureRelease` and `SignatureRefusalRelease` becomes nullable; the descriptions of the name members say for whom. Generated Go and web types follow.
  5. Screens: where a release's reason is null the reason line or cell is left out (malware finds, signature releases and refusals, the gate's view, the block dialog). A null name keeps today's "someone". Decision: no new wording for a withheld name, since a Bastion's pages already show it this way.
  - Decision on the audience: internal callers, not only triage holders: it is the boundary Q-MAL-131 drew for the replica, and colleagues keep seeing who released a file they meet.
- **Where:** internal/api/v1/signing_keys.go; internal/api/edge/malware.go; internal/api/v1/malware_member.go, malware_api.go, malware_controller_api.go, signatures_gate.go, signatures_gate_lists.go, signatures_gate_releases.go; api/openapi.yaml with internal/api/v1/gen and the web's generated types; web: features/vulnerabilities/malware-finds.html, signature-releases.ts, signature-refusals.ts, shared/signatures/block-dialog.ts, views/signatures/signature-gate.ts.
- **Tests:** Unit, milliseconds, no payload: (1) signing_keys_test.go: a table for an internal and an outside caller: the three names null, the times kept. (2) internal/api/edge/malware_test.go: a released verdict without `Names` has `released` true, `releasedBy` nil, `releasedAt` set, for the member and the summary. (3) internal/api/v1: one table over `malwareReleaseRep`, `releaseRep` and `refusalRep`: name and reason null for an outside caller, present for an internal one. (4) Web unit specs of the changed components with a null reason. Renders of the changed screens as an external user, both schemes, wide and narrow, looked at and not committed (rule 11). No new integration case: the areas validate the answers against the changed schema as they run. Added CI time: under a second.
- **Gate:** api, conventions, malware, signatures, repokeys, bastion; the web gate (lint, unit, render checks)
- **Docs:** docs/spec/api-and-ui.md R-API-089; docs/spec/malware-scanning.md R-MAL-021, R-MAL-022, R-MAL-039 and a decision block beside Q-MAL-131; docs/spec/signatures.md at the gate's release and refusal lists; docs/security/visibility.md ("Who reads what": the one rule for these names), docs/security/malware-scanning.md, docs/security/artifact-signatures.md, docs/security/repository-signing-keys.md; docs/developer/malware.md, docs/developer/repokeys.md, docs/developer/signatures.md; the manual's page on malware scanning where it says who sees a release.
- **Depends on / collides with, by its decider:** Shares no Go file with SRL-ADDR-1 and can run beside it. SRF-MALWARE-1 and SRF-SCAN-1 change internal/malware, not these files. api/openapi.yaml, the generated types and the web's words are touched by several packages of the queue in other places: the later landing rebases. The packages other groups cut for SR-079, SR-086, SR-141 and SR-313 enforce the same rule and should use `internalCaller` as this one does.
- **What a user or administrator notices:** Anonymous visitors, external users, public CI tokens and requests through a Bastion no longer read who created or rotated a signing key, who released a blocked file, or the written reason of a release. Internal users see no change.
- **Shares files with** (not built side by side): SRL-REPOFILTER-1, SRL-LISTTEXT-1, SRL-FINDS-1, SRL-CURSOR-1
- **Settled across the groups (this holds where it differs from the points above):** No merge. Its audience stands under the rule settled for the class (one rule per kind of data): who created, rotated or released something every reader of the content can see is named to an internal caller at the main installation's own door (internalCaller); null for everyone else. It is not the rule for configuration a plain reader is not shown (SRL-CLAIMOWNERS-1, the profiles of SRL-LIMITVIEW-1) nor for who downloaded (SRL-FILEDETAIL-1); SRL-PROJECTREAD-1 uses the same helper for a project's Owners and authors.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-224** (holds as reported): The signing key list of a repository names who created, promoted and retired each key to every reader

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: names to internal callers only | signingKeyRep takes the caller's internalCaller(ctx) and leaves the three names null otherwise; the times stay. | Signed-in internal users see who rotated a key; external, public-issuer CI, anonymous and Bastion callers see only when. | The rule Quader already applies to replica names (Q-MAL-131); a few lines, no schema change. | An internal reader without manage still sees the names. |
  | B: names to managers only | The three names only for a caller who manages the repository or reads its configuration. | Plain internal readers lose the names. | Tightest reading that still serves the manager. | A different rule from the one proposed for the other names of this group; two rules to remember. |
  | C: remove the three members | Drop them from the API; the audit trail keeps who did it. | No client sees a name; the UI shows none today. | Simplest, and like the Terraform sibling. | R-API-089 promises 'who and when for each change'; a manager without audit access loses it. |

  **Chosen:** Package SRL-NAMES-1, option A: `signingKeyRep` takes the audience; `createdBy`, `promotedBy` and `retiredBy` are
  null unless `internalCaller(ctx)`; the times and states stay. Also on the answers of create, promote and reinstate, which use
  the same function.

  **Why:** One rule for an administrator's name in this group, a few lines, no schema or UI change, and R-API-089's "who and
  when" stays true for the people who run the installation.

  **Checked in the code by the decider:** `signingKeyRep` (internal/api/v1/signing_keys.go:46-56) copies `CreatedBy`,
  `PromotedBy`, `RetiredBy` into `ListSigningKeys` (:87), declared `action: read` (api/openapi.yaml, `listSigningKeys`). The
  three members are nullable in the schema already. No screen reads them (repository-signing-keys.ts, public-keys.ts: no hit).
  `internalCaller` (malware_controller_api.go:47) is the existing audience test. The pre-assessment is right. Not traced: that
  `RequireAction` admits the anonymous caller on a public repository; taken from the declaration.

  **SR-225** (holds as reported): The malware member and the release lists name who released an artifact to every reader and to anonymous

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: names and reason to internal callers only | Every representation of a release (malware and signature gate) takes the audience and leaves releasedBy and reason null for a caller who is not internal; the state and the time stay. reason becomes nullable in the schema. | Outside callers see that a file was released and when. The UI already renders a missing name as 'someone'. | Same rule and same place as the replica's name; matches what the Bastion strip already removes (R-BAS-106). | Internal readers still see the reason. |
  | B: only to who triages | Name and reason only for holders of the triage or metadata permission. | An internal user who meets a released file no longer sees who decided it. | Tightest. | Removes something useful from colleagues and is a second rule. |
  | C: no code, document as a gap | State in docs/security/visibility.md that a release is shown with name and reason to every reader. | Nothing changes. | No work. | The same data is deliberately stripped at a Bastion; leaving it on the main installation is inconsistent. |

  **Chosen:** Package SRL-NAMES-1, option A: `releasedBy` and a release's `reason` are null unless `internalCaller(ctx)`, in
  `DescribeMalware` (a field `Names` of `MalwareContext` beside `Replica`, so the controller's queue keeps its own setting),
  `malwareReleaseRep`, `releaseRep` and `refusalRep`; `released`, the state and `releasedAt` stay. `reason` becomes nullable in
  the three schemas, and the screens leave the reason out where it is null.

  **Why:** The neighbouring line already draws this boundary for the replica's name (Q-MAL-131), the owner's Q-VULN-280 keeps
  triage reasons from anonymous callers, and the Bastion strip nulls `releasedBy`. Limiting it to triage holders would take a
  useful fact from colleagues and be a second rule.

  **Checked in the code by the decider:** `DescribeMalware` (internal/api/edge/malware.go:102) sets `ReleasedBy`
  unconditionally, eleven lines above the `mc.Replica` rule; `SummarizeMalware` goes through it. `malwareReleaseRep`
  (malware_api.go:456) adds the free-text `Reason` for the finds list, the public `GetMalwareBlob` (:486) and the create answer.
  `releaseRep` (signatures_gate.go:400), `refusalRep` (signatures_gate_lists.go:146) and `releaseReps`
  (signatures_gate_releases.go:282) do the same for the signature gate, on `authenticated: true` lists. The pre-assessment's
  open point is settled: `gateViewRep` (signatures_gate_members.go:141-143) answers only `passedBy.kind: release`, no name. The
  receipt carries only `released: true` (signatures_receipt.go:47), so no decision of the owner publishes who released. The
  pre-assessment missed the UI cost: `reason` is a required string in `MalwareRelease`, `SignatureRelease` and
  `SignatureRefusalRelease`, and five templates print it (malware-finds.html:164, signature-releases.ts:112, block-dialog.ts:107
  and the gate's views); a null name already renders as "someone" (person-name.ts:8).


### SRL-UPSTREAMADDR-1: Where a remote fetched a file from is shown only to who may see the repository's settings, unless the upstream is a well-known public registry

- **Findings:** SR-223
- **Size:** M (up to a day)
- **Wave:** 1
- **What is built:**
  - Rule: the address a file was fetched from leaves the readers of the repository's configuration only when the remote's upstream is one of its format's presets.
  1. One helper in internal/api/v1 decides it per file, on the repository the file lies in (the member behind a virtual one): true for a caller who manages that repository or reads its configuration (the test `failureReader` makes; both use one function), else true only when `presetName(format, upstream)` names a preset. Decision: keyed on the repository's upstream, not on the address's host, because `ghcr.io`, `registry.gitlab.com` and `github.com` are preset hosts and a custom upstream there has a private path.
  2. `edge.DescribeItem` takes the decision as a parameter and answers `upstreamUrl` null without it. The three deploy answers of internal/api/rawfiles pass false (a deployed file has no upstream). Decision: a parameter, not a field cleared afterwards, so a new caller cannot forget it.
  3. `signatureOrigin` takes the same decision: `kind: fetched` and `at` stay, `upstreamUrl` is null without it. Both callers (a version's signatures, a file's signatures) ask the helper for the item they describe.
  4. The receipt: `originOf` (internal/signing/attest) names the address only where the item's repository has a preset upstream; `SigningAttestItem` reads the remote's upstream for that. Otherwise the origin is `kind: fill` with `fetchedAt`. Decision: one signed document serves every reader, so it follows the rule of the reader who sees least. Receipts issued earlier are not rewritten (no installation in use).
  5. The lookups run only for a file that has an upstream address, in the order index decision, capability, repository read.
  - Nothing changes for a manager, for a reader of the configuration, or for a preset remote.
- **Where:** internal/api/v1 (a new file for the helper; items_api.go `GetItem`; signatures_views.go `signatureOrigin`, `repositorySignatures`, `fileSignatureReport`; remote_downloads_api.go `failureReader` uses the shared test), internal/api/edge/links.go (`DescribeItem`), internal/api/rawfiles/handler.go and sidecar.go (three callers), internal/signing/attest/attest.go (`originOf`), internal/meta/postgres/queries/signing_attest.sql with its generated code, api/openapi.yaml (the descriptions of `upstreamUrl`).
- **Tests:** All unit, no payload, milliseconds each. (1) internal/api/v1: a table over the helper: manager, configuration reader, project Owner, plain reader, anonymous, each with a preset and a custom upstream. (2) items_api_test.go and signatures_views_test.go: a plain reader of a cached file of a custom-upstream remote reads `upstreamUrl` null in the description and in the origin while `kind` and `at` stay; a manager reads it; one item row in the fakes. (3) internal/api/edge/links_test.go: `DescribeItem` without the decision answers null. (4) internal/signing/attest/attest_test.go, the existing `TestR_SIG_051_AnUploadNamesItsPrincipalAndAFillItsUpstream` extended: a fill of a preset remote states the address, one of a custom remote states none. No new integration case: the areas `signing` and `transfer` run the changed statement and handlers as they are; an existing assertion on a test upstream's address in a receipt is adapted. Added CI time: under a second.
- **Gate:** api, conventions, transfer, files, signatures, signing, bastion
- **Docs:** docs/spec/storage.md R-STOR-016; docs/spec/signatures.md R-SIG-010, R-SIG-035, R-SIG-051 (a fill's origin); docs/spec/remote-curation.md: a decision block of the development agent beside Q-CUR-325 (the places added and the preset exception with its options), linked from Q-CUR-325's "Applied"; docs/spec/bastion.md R-BAS-106 (one sentence: the main installation already withholds a custom upstream's address); docs/security/visibility.md ("Who reads what"), docs/security/remote-curation.md, docs/security/artifact-signatures.md (what a receipt states); docs/developer/remote-curation.md, docs/developer/signatures.md, docs/developer/files.md; docs/manual/administer/remote-repositories.md (who sees where a file came from).
- **Depends on / collides with, by its decider:** No package of the queue changes these functions by the files their plans name. SRF-TEXT-1 is in work on signatures and its file list was not read: if it changes internal/api/v1/signatures_views.go, the later landing rebases. The package that follows the owner's answer on SR-226 changes the same functions and lands after this one. api/openapi.yaml: the later landing rebases.
- **What a user or administrator notices:** A reader without access to a remote repository's settings reads "Fetched from the remote's upstream" where the upstream is not a well-known public registry, and a receipt for such a file no longer states the address. Managers, readers of the configuration and remotes of the presets see no change.
- **Shares files with** (not built side by side): SRF-QUEUE-1, SRL-FILEDETAIL-1, SRL-CURSOR-1
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-223** (holds differently): The description of a file and the origin of its signatures show the upstream address the settings withhold

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: withhold, except for a public registry | One helper decides upstreamUrl on the repository the item lies in (the member behind a virtual one): it is given to a caller who manages that repository or reads its configuration, and to everyone when the host is one of the well-known public registries of the presets (the host rule the Bastion strip R-BAS-106 already uses). Otherwise null. Used by DescribeItem and signatureOrigin. | A reader still sees that a file came from Docker Hub or npmjs. For an internal mirror the origin says only that it was fetched from the remote's upstream; the UI has that sentence already. | Applies the owner's Q-CUR-325 to the two places left out, uses an existing host rule, needs no new member, and keeps Bastion pages as they are. | The public-host exception is a small widening of the wording of Q-CUR-325 and must be written there. |
  | B: withhold for everybody else, name the preset | upstreamUrl null for every caller who neither manages nor reads the configuration, plus a new member with the preset's name. | Readers see 'Docker Hub' or 'the upstream' instead of an address. | The literal text of Q-CUR-325. | New API member and UI text; the Bastion catalogue is rendered as an anonymous request, so its pages would lose the public addresses too. |
  | C: no code, document as a gap | State in docs/security/visibility.md that a file's origin shows the upstream's address to its readers. | Nothing changes. | No work. | Contradicts a decision the owner already took for the same address. |

  **Chosen:** Package SRL-ADDR-1, a variant of option A. Rule: the address a file was fetched from goes to a caller who manages
  the file's repository or reads its configuration (the rule of `failureReader`); every other reader gets it only where the
  remote's configured upstream is one of its format's presets (`presetName`, the name Q-CUR-325 already tells such a reader),
  otherwise null. Enforced in `DescribeItem` (the decision is a parameter, so no caller can forget it), in `signatureOrigin`,
  and in the receipt's `originOf`, which names the address only for a preset upstream because one signed document serves every
  reader. The exception is keyed on the repository's upstream being a preset, not on the address's host.

  **Why:** Q-CUR-325 is the owner's rule for this address; these are places it left out. Keying the exception on the preset
  keeps what R-BAS-106 keeps (a public registry is no internal host) without showing a private path on a public host, and it
  tells a reader nothing the preset's name does not already tell. No new API member and no UI change.

  **Checked in the code by the decider:** Read at 49a4e7d59a: `edge.DescribeItem` (internal/api/edge/links.go:135-141) sets
  `UpstreamURL` for every caller; `GetItem` (internal/api/v1/items_api.go:86-100, `action: read`) passes it on;
  `signatureOrigin` (internal/api/v1/signatures_views.go:263-288) answers it as `kind: fetched` to both callers (:612 public,
  :830 read). The owner's Q-CUR-325 (docs/spec/remote-curation.md:6918) and its code (`failureReader`,
  remote_downloads_api.go:809; `readsConfig`, repositories_api.go:1085) withhold the same address. The pre-assessment is right
  on these. It missed a third place: the receipt attestation states the address a fill was fetched from (`originOf`,
  internal/signing/attest/attest.go:485; R-SIG-051), and that signed document is served to every reader of the file (API object,
  OCI referrer, also through a Bastion), so a fix of the two JSON answers alone leaves the address readable wherever the
  installation signs. It is also wrong on the exception: the host rule of R-BAS-106 counts every preset's host, and `ghcr.io`,
  `registry.gitlab.com` and `github.com` are preset hosts (oci/format.go:42-60, generic/generic.go:50), so a custom upstream on
  such a host (a private GitLab project's registry path) would count as public. The Bastion catalogue is rendered as the
  anonymous caller (catalogue/render.go:21), so withholding from every non-configuration reader would also empty R-BAS-106's
  public-registry row; that part of the pre-assessment's reasoning holds. The UI shows the address only in the origin line
  (`originWords`, signature-words.ts:594) and has the sentence for a missing one.


### SRL-COPYREAD-1: A package the remote could not read, and a chart signature that belongs to another chart, can no longer be promoted into a local repository

- **Findings:** SR-235, SR-236
- **Size:** M (up to a day)
- **Wave:** 3
- **What is built:**
  - Rule (Q-STOR-741): a copy out of a remote refuses what an upload of the same bytes would refuse, with 422 `copy_not_supported` and the upload's reason.
  1. Debian, the fill: for a file the upload's reader refuses, `InspectFill` returns an inspection that carries the refusal's code; `commitFill` writes it as the item property `deb.unread`, also for a file no index lists. The file is stored and served as before and `fillIdentity` keeps falling back to the index row.
  2. Debian, the copy: `DebCopyFiles` and the copy's source query read the mark (the property key as a parameter, as Conan's query does). `VersionClosure` gives such a file a refusal, so the plan and a dry run say it, and `OnItemsCopied` refuses again in the transaction. The describe job is not changed. Decision: the mark at the fill, not a column the describe job writes: the fill already runs the upload's reader with the upload's limits and grammars, and no migration is needed. Files cached before the change carry no mark (no installation in use).
  3. pub: `OnItemsCopied` reads the source archive's `pub.unread` through the pub data port and refuses the version. `pub.unchecked` stays allowed: that archive was read.
  4. Helm: when a unit brings a `.prov` that was not already at the target, the copy reads its stored bytes through the data port (at most `chartarchive.MaxProvenanceBytes`), parses them and runs `checkProvenance` against the target's chart name, display version and the archive's SHA-256, in `storeCopied` and in `completeCopied`, whatever class the source has. A file that does not parse or signs another archive refuses the unit. Decision: at the copy, not at the fill, because a `.prov` can be cached before its archive and is fetched during the copy.
  5. Composer: no code. A new gap under "What this does not cover" of docs/spec/formats/composer.md: a version promoted out of a remote keeps the upstream's entry and its archive was never opened; what makes it real is an upstream whose archive differs from its entry.
  - Decision: each format reads its own mark through its own data port; the copy contract (`formats.CopiedItem`) does not change.
- **Where:** internal/formats/deb/remote_fill.go, hooks.go (`commitFill`), copy.go, store.go and rows; internal/formatdata/deb and internal/meta/postgres/queries/deb_local.sql with generated code; internal/formats/pub/copy.go, store.go; internal/formatdata/pub and its queries; internal/formats/helm/copy.go, upload_prov.go (`checkProvenance` reused), store.go; internal/formatdata/helm.
- **Tests:** Unit, archives of a few hundred bytes, milliseconds each: internal/formats/deb/remote_fill_test.go: a fill of a broken package and of one with a name outside the grammar sets `deb.unread`, a readable one does not; deb/copy_test.go: the closure and the hook refuse a marked file with the code, an unmarked one is copied. internal/formats/pub (a new copy test): a marked archive is refused, one with `pub.unchecked` arrives. internal/formats/helm/copy_test.go: a `.prov` of another chart is refused on both branches, a matching one arrives, one that does not parse is refused. Store tier, where the stores of internal/formatdata/deb and pub already test against PostgreSQL: the copy query returns the mark of a marked item; one row each, well under a second. No client leg and no new integration case; the copy cases of the areas stay green. Added CI time: about one second.
- **Gate:** conventions, deblocal, debremote, publocal, pubremote, helmlocal, helmremote
- **Docs:** docs/spec/formats/debian.md R-DEB-037, Q-DEB-158 and H-2093 (such a file is not copied into a local); docs/spec/formats/pub.md R-PUB-013, Q-PUB-44 and H-4327; docs/spec/formats/helm.md R-HELM-012 and R-HELM-023; docs/spec/formats/composer.md R-COMPOSER-013, its security notes and the new gap; docs/spec/storage.md Q-STOR-741 (the formats that now hold it, Composer's exception); docs/security/file-transfer.md and docs/security/deb-remote.md; docs/developer/deb.md, pub.md, helm.md, composer.md, properties.md (the new property); the manual's pages on copying and promoting where they list refusals.
- **Depends on / collides with, by its decider:** After SRF-OWN-1 (internal/formats/helm/upload_prov.go, internal/formathost/copy.go and the kit's check 27, which decide the same copies). Not beside SRF-MEM-1 if it charges the fill's reads in internal/formats/deb/remote_fill.go (its file list was not read). SRF-COPY-1 changes internal/files/copy.go and no copier: no collision. The packages other groups cut for SR-102 (internal/formats/helm/remote_fill.go, copy.go) and SR-114 change the same copiers: not side by side. SRF-ZIP-1 and SRF-COMPOSER-1 are not needed, since Composer gets no code.
- **What a user or administrator notices:** Promoting a Debian package or a pub archive that Quader could not read, or a chart whose provenance file belongs to another chart, is refused with a sentence that says why. The remotes keep serving these files, and Composer promotion is unchanged.
- **Lands after:** SRF-OWN-1, SRL-COPYMARK-1, SRL-HELMFILL-1
- **Shares files with** (not built side by side): SRF-MEM-1, SRL-FORMS-1
- **Settled across the groups (this holds where it differs from the points above):** No merge. Settled between groups: it builds on SRL-COPYMARK-1's mark and refusal. Debian's fill sets deb.unread and pub keeps pub.unread (the settled mark); the refusal is the host's copy hook with the one new copy code, not 422 copy_not_supported per format, so pub's and Debian's OnItemsCopied need no check of their own. Debian's VersionClosure still gives the refusal where the plan or a dry run would otherwise not say it, with the same code. Helm's .prov check stays this package's (it reads bytes at the copy) and answers the same code; it changes storeCopied and completeCopied after SRL-HELMFILL-1 reworked the hook. Composer: the gap only.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-235** (holds as reported): A Debian package file the upload's reader refuses is copied out of a remote and listed by a local repository

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: mark at the fill, refuse at the copy | The fill stores the reader's refusal code as an item property (such as deb.unread). VersionClosure turns it into a 422 copy_not_supported with the reason an upload would give, and the copy hook checks again. | The remote serves the package as before. Promoting it is refused with a plain sentence. | What Conan does today, and pub already sets such a mark; no byte is read at the copy, no migration. | A package with an unusual but valid compression that upload refuses can no longer be promoted; that is the upload's rule. |
  | B: column written by the describe job | The job checks grammar and limits and stores the result in deb_binaries. | As A, once the job has run. | Typed column. | Schema change, and the job would have to repeat the fill's judgement. |
  | C: read the package at the copy | The copy opens the control archive again. | As A, but slower. | Needs no mark. | Against R-STOR-019, no byte is read by a copy. |
  | D: no code, document as a gap | Extend H-2093 in debian.md. | Nothing changes. | No work. | Contradicts Q-STOR-741 where other formats keep it. |

  **Chosen:** Package SRL-COPY-1, option A: the fill records the reader's refusal code as the item property `deb.unread`;
  `VersionClosure` and `OnItemsCopied` refuse a version with such a file with 422 `copy_not_supported` and the sentence "An
  upload of <file> would be refused". No byte is read at the copy and the describe job is unchanged.

  **Why:** It makes Q-STOR-741 true for Debian with the pattern Conan and pub already use, at no cost at copy time and without a
  schema change.

  **Checked in the code by the decider:** `InspectFill` (internal/formats/deb/remote_fill.go:41-58) returns no inspection for a
  file `readPackage` refuses; `readPackage` (inspect.go:35-51) is the upload's reader with the descriptor's limits and the
  grammars of R-DEB-002, so the fill already knows exactly what an upload would refuse. `fillIdentity` then takes the index row,
  `commitFill` (hooks.go:88) links the file without a mark, `DescribeCached` (internal/formatdata/deb/describe.go:161) reads
  again with `untrusted.Limits{}` and no grammar, or writes the index row's paragraph (`cachedParagraph`, :200-222).
  `VersionClosure` and `OnItemsCopied` (copy.go) take every described row. A fill's inspection reaches the commit whatever its
  payload (formathost/hooks.go:127), and a fill's commit may set properties (pub does). Conan reads its mark through its own
  query with the property key as a parameter (formatdata/conan/facts.go:70). The pre-assessment is right. Not traced: what the
  index builder does with a name outside the grammar.

  **SR-236** (holds as reported): pub, Composer and Helm provenance files copied out of a remote become local without the archive checks of a publish

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: refuse what the fill marked, check the small file | pub: the copy refuses a file marked pub.unread. Composer: the fill inspects the zip and marks it when it is unsafe or its composer.json names another package or version; a missing composer.json is no mark; the copy refuses a marked one. Helm: the copy reads the .prov (bounded, small) and runs checkProvenance on both branches. All refuse with 422 copy_not_supported and the upload's reason. | Remotes serve as before; a promotion that an upload would refuse is refused with a plain sentence. Composer archives without a composer.json stay promotable. | Makes Q-STOR-741 true in the three formats with patterns Conan already uses. | Composer needs a new fill inspection that must keep streaming downloads, and its reader must tell a missing composer.json from an unsafe archive. |
  | B: as A, but strict for Composer | A missing composer.json is refused as well, as an upload does. | Archives without the file cannot be promoted. | Exactly the upload's rule, no exception to explain. | Would probably stop legitimate packages whose listing entry carries everything Composer needs. |
  | C: pub and Helm only, Composer documented | The two small parts are built; Composer's gap is stated at H-4210. | Composer promotion keeps trusting the upstream's entry. | Most of the value for a small change. | Leaves the one case where the archive can be a different package. |
  | D: no code, document as a gap | State all three in the format pages. | Nothing changes. | No work. | pub already records the mark and ignores it. |

  **Chosen:** Package SRL-COPY-1, option C. pub: the copy refuses an archive marked `pub.unread`. Helm: the copy reads the
  `.prov` it brings (bounded by `MaxProvenanceBytes`) and runs `checkProvenance` on the new-version branch and on the
  held-version branch, for every source class. Both refuse the unit with 422 `copy_not_supported` and the publish's reason.
  Composer: no code; a gap under "What this does not cover" of docs/spec/formats/composer.md: a version promoted out of a remote
  keeps the upstream's entry and its archive was never opened.

  **Why:** pub already records the mark and ignores it, and the Helm check is one small read that also covers a `.prov` joining
  a held version. The Composer check would add work to every fill and remove no risk that a matching `composer.json` does not
  restore.

  **Checked in the code by the decider:** pub: `commitFill` sets `pub.unread` (internal/formats/pub/fill.go:157-159) and
  `copy.go` never reads it. Helm: a remote's `.prov` joins its version uninspected (helm/remote_fill.go:48-54) and `storeCopied`
  and `completeCopied` (helm/copy.go:133-137, :158-167) link it without `checkProvenance` (upload_prov.go:59-70); Conan's copy
  reads a small stored file in its hook (conan/copy.go:146), so reading the `.prov` there has a precedent. Composer: the remote
  has no fill inspection at all and `promotedEntry` (composer/copy.go:200) keeps the upstream's entry, as reported. Where I
  differ from the pre-assessment: for Composer this is the specified behaviour. R-COMPOSER-013 says a promoted version "keeps
  its entry" ("a promotion of what a remote fetched"), the entry stays the upstream's even after a name check, and a hostile
  upstream simply ships a matching `composer.json`; a new inspection of every archive at every fill would buy a consistency
  check, not a defence. `pub.unchecked` is rightly left alone: that archive was read, only no checksum was offered.


Parts of this group that are built in a package of another group's file:

- `sweeps-scope/SRL-LIMITS-1`: [SRL-LIMITVIEW-1](low-api-n-z.md)
- `sweeps-scope/SRL-CURSOR-1`: [SRL-CURSOR-1](low-api-n-z.md)

## Not fixed by a change of its own

### SR-226: ask-owner

The description of a file and the origin of its signatures name the uploader to every reader (holds differently).

**Chosen:** No package until the answer. With (b) a package SRL-ORIGIN-1 follows SRL-ADDR-1 in the same functions
(`DescribeItem`, `signatureOrigin`, `originOf`, the receipt's predicate and R-SIG-051). With (a) the finding closes with one
sentence in docs/security/visibility.md ("Who reads what") and at R-STOR-016 and R-SIG-010: who uploaded a file is shown to
every reader of the file.

**Why:** Two of the owner's own lines meet here: the origin is shown and signed (Q-SIG-11, Q-SIG-12), and nothing internal
leaves through a Bastion. A real fix changes what the signed receipt says, which narrows a decision he made; a fix of the
screens alone would only look like one.

**The question for the owner:** Who may see who uploaded a file? Today everyone who can read a file sees the uploader's account
name, and for an upload by a CI pipeline the pipeline's project path, branch, commit, workflow and the login of the person who
started it. On a public repository that includes visitors who are not signed in. Where the installation signs receipts, the same
facts stand in the signed receipt that every reader can fetch, also through a Bastion, while the Bastion's own pages already
leave them out. (a) Everyone who may read the file, as today. Nothing changes; the documentation says it plainly. A customer who
verifies a receipt reads which pipeline built the artifact. (b) Only people of the company: signed-in internal users, service
accounts and private CI see "Uploaded by ..."; anonymous visitors, external users, public CI and requests through a Bastion see
"Uploaded" and the time. The receipt then says only that it was an upload, by which kind of account, and when, for every reader,
because one signed document cannot differ per reader. (c) Hide it on the pages and in the API for outside callers and leave the
receipt as it is: cheapest, but whoever fetches the receipt still reads the names. Recommended: (b). It matches what a Bastion's
pages do and what the malware and key answers will do; account names and pipeline paths are the map of who publishes what, and a
publisher who wants to show provenance to the outside signs in CI.

**Checked in the code by the decider:** The code is as reported: `DescribeItem` fills `created.by` and `modified.by`
(links.go:138-139), `signatureOrigin` fills `principalKind`, `principalName` and `ci` (signatures_views.go:274-287,
`originCIRep` with actor login, workflow, repository path, commit, ref) for every reader. What the report and the pre-assessment
did not see: the same facts are published on purpose. By the owner's Q-SIG-12 of 2026-11-21 Quader "records who uploaded, for CI
the verified claims of the pipeline, and shows it as origin", and by his Q-SIG-11 a signed receipt per artifact states the
origin (R-SIG-051: `origin.principal` with kind and name, `origin.ci` with the claims; `originOf`,
internal/signing/attest/attest.go:487-494). The receipt is served to every reader of the artifact, as an API object and as an
OCI referrer, and a Bastion passes it on (docs/spec/bastion.md:3876-3879). So hiding the names in the JSON answers alone leaves
them one fetch away on an installation that signs, and taking them out of the receipt narrows Q-SIG-11. On the other side stand
the Bastion strip (R-BAS-106, which removes exactly these members from a Bastion's pages) and the owner's rule that a Bastion
reveals nothing internal. The UI copes with a missing name (file-view.ts:91, `originWords`). npm's packument names the publisher
as `_npmUser` by docs/spec/formats/npm.md:596; not part of this finding.

## Notes

The decider: Read at 49a4e7d59a in the landing-sr worktree; nothing was built, run or written, so run times are expectations.
Verdicts: nine findings are fixed in five packages (SRL-ADDR-1, SRL-NAMES-1, SRL-LIMITS-1, SRL-CURSOR-1, SRL-COPY-1; four M, one
S), one goes to the owner (SR-226). Nothing rides with a package of the existing plan and nothing is dropped. Where the
pre-assessment was wrong or incomplete: - SR-223 and SR-226: it did not see the receipt attestation. The signed receipt states a
fill's address and an upload's account name and CI claims to every reader of the file, also through a Bastion
(attest.go:482-494, R-SIG-051, the owner's Q-SIG-11 and Q-SIG-12). For the address the owner's later Q-CUR-325 settles it, so
the receipt follows in SRL-ADDR-1. For the uploader no later decision exists, so it is his question. - SR-223: the proposed
public-host exception would show a private path on `gitlab.com`, `ghcr.io` or `github.com`; the exception is keyed on the
remote's upstream being a preset. R-BAS-106's strip has the same weakness for a Bastion's pages today; after SRL-ADDR-1 the
anonymous render no longer hands it such an address. - SR-229: the folder listing's hidden position is authenticated, not
encrypted; the edge's seal is new code, not a reuse. - SR-225: `gateViewRep` names nobody (checked); the nullable `reason` needs
screen work the pre-assessment did not count. - SR-236: Composer is documented, not built; promotion keeping the upstream's
entry is what R-COMPOSER-013 specifies. Not verified: that an `action: read` declaration admits the anonymous caller on a public
repository (taken from the declarations and the earlier findings); how common callers with a partial read scope are; the file
lists of SRF-TEXT-1 and SRF-MEM-1; SR-185's 403 that names the repository; what the Debian index builder does with a name
outside the grammar; which column holds a remote's upstream for the attester's query. The UI's handling of null was read in the
templates, not rendered. For the orchestrator: SR-079, SR-086, SR-141 and SR-313 of other groups are the rule of SRL-NAMES-1 (an
administrator's or account's name goes to an internal caller only) and are not covered by Q-SIG-11, so they need no question.
SR-095 closes with SRL-CURSOR-1. The usage list and the upstream catalogue have cursors of their own that do not pass the edge
and are not sealed by it; no finding of this group names them. npm's packument names a version's publisher as `_npmUser` to
every reader of the packument, as npm.md:596 specifies; if the owner answers (b) on SR-226, that member belongs in the same
package. Identifiers for the new decision blocks and the Composer gap are reserved when a package starts.

The first reader: All ten were traced by reading at 49a4e7d59a; nothing was built or run, so test run times are expectations.
None is fixed already and no package of the fix plan takes any of them. No question for the owner: each choice follows a rule
already decided (Q-CUR-325, R-BAS-106, Q-MAL-131, R-LIM-035, Q-STOR-62, Q-STOR-741). The one point where a recommendation goes
beyond the wording of an owner's decision is SR-223: the exception for public registries is not in Q-CUR-325, it comes from the
Bastion rule R-BAS-106; the final assessor should confirm it. Not verified: the Debian index builder with a name outside the
grammar; the release member filled by gateViewRep; which real Composer upstreams serve archives without a composer.json; whether
list answers carry an ETag over the body (the reason for proposing deterministic sealing). The relation to findings of other
groups (SR-079, SR-085, SR-086, SR-095, SR-102, SR-114, SR-141, SR-185, SR-280, SR-313) is from reading their text or the shared
code, not a full trace. Related place outside the ten: npm's packument names the publisher as _npmUser, as npm.md specifies;
whether an anonymous reader should see it was not assessed. After sealed cursors, a page with a cursor and no rows still shows
that something hidden exists, which Q-STOR-62 accepts.
