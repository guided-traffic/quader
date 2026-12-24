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
| SR-226 | The description of a file and the origin of its signatures name the uploader to every reader | holds differently | fix | SRL-ORIGIN-1, SRL-ORIGIN-2 |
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
- **Shares files with** (not built side by side): SRL-REPOFILTER-1, SRL-LISTTEXT-1, SRL-FINDS-1, SRL-CURSOR-1, SRL-ORIGIN-1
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
  1. One helper in internal/api/v1 decides it per file, on the repository the file lies in (the member behind a virtual one): true for a caller who manages that repository or reads its configuration (the test `failureReader` makes; both use one function), else true only when `presetName(format, upstream)` names a preset. Decision: keyed on the repository's upstream, not on the address's host, because `ghcr.io`, `registry.gitlab.com` and `github.com` are preset hosts and a custom upstream there has a private path. As built (Q-CUR-344), the repository the file lies in now decides: a file copied from a preset remote into a local repository no longer shows its address to plain readers, nor in its receipt (H-5042).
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
- **Shares files with** (not built side by side): SRL-FILEDETAIL-1, SRL-CURSOR-1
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


### SRL-ORIGIN-1: Who uploaded a file is shown only to people of the company, npm's own publisher fields apart, and Quader's signed receipt names only the kind of account that uploaded it

- **Findings:** SR-226
- **Size:** M (up to a day; at its upper edge, the documentation is the larger part)
- **Wave:** 1
- **What is built:**
  - Rule: the name of the account that uploaded a file, and a CI job's claims (project path, branch, commit, workflow, the login
    of who started it), are answered to an internal caller at the main installation's own door and to nobody else. Every other
    caller reads that it was an upload and when. The signed receipt is one document for every reader, so it states only the kind
    of account. npm's publisher is not covered yet: SRL-ORIGIN-2 (point 13).
  1. The one audience test. `edge.InternalCaller(ctx)` is new in internal/api/edge/subject.go and holds the body of v1's
     `internalCaller` unchanged: `SubjectOf(ctx).Internal()` and no `bastionmain.RecognitionFrom(ctx)`. v1's `internalCaller`
     (internal/api/v1/malware_controller_api.go) keeps its name, which the six packages of point 4 of the plan page's settled
     rules call, and returns `edge.InternalCaller(ctx)`. Reason for the move: internal/api/rawfiles answers a deploy and cannot
     call into v1. No second rule is written anywhere.
  2. A file's description. `edge.DescribeItem` (internal/api/edge/links.go) takes the audience as a struct
     `edge.ItemAudience{Address, Names bool}`, so no call passes two bare booleans; a bare bool that SRL-UPSTREAMADDR-1 added
     for the address becomes its member `Address`. Without `Names`, `created.by` and `modified.by` are null; `created.at` and
     `modified.at` stay. `GetItem` (internal/api/v1/items_api.go) passes `internalCaller(ctx)`. The three deploy answers pass
     `edge.InternalCaller(r.Context())`: `deploy`'s answer and `deployed` (internal/api/rawfiles/handler.go), `writeSidecar`
     (sidecar.go).
  3. The origin in the signatures answers. `signatureOrigin` (internal/api/v1/signatures_views.go) takes the same
     `edge.ItemAudience`. Without `Names` an upload answers `kind: uploaded` and `at`, and `principalKind`, `principalName` and
     `ci` are null. This holds for both upload branches: the recorded row of `artifact_origins` and the fallback from
     `it.CreatedBy`. `repositorySignatures` (a version's signatures) and `fileSignatureReport` (a file's) pass
     `internalCaller(ctx)` as `Names`. What a fetched origin says stays as SRL-UPSTREAMADDR-1 built it.
  4. The API document. In `SignatureOrigin`, `principalKind`, `principalName` and `ci` become nullable and required, `ci` as a
     `oneOf` of the reference and null: the generator writes an optional member with omitempty, and a required one of that form
     as a pointer without it. If SRL-UPSTREAMADDR-1 left `upstreamUrl` optional in `SignatureOrigin`, this package makes it
     required and nullable with the other three, so one object has one reading of a withheld member. The descriptions of the
     three members and of `Stamp.by` say: null for a caller who is not internal. `make generate` for Go and the web types.
  5. The receipt's predicate (internal/signing/statement/statement.go). An upload's origin is `{"kind": "upload",
     "principalKind": "<kind>"}`. No `principal` object, no name, no `ci`. `principalKind` is `omitempty`: an upload whose kind
     was not recorded says `{"kind": "upload"}`. `statement.Origin` loses `PrincipalName` and `CI`; the wire struct `principal`
     and `withoutEmail` go; `Build` and `Read` follow. The predicate type stays `…#receipt-attestation-v1`.
  6. The kind's values. A new function `accountKind` in internal/signing/attest/attest.go, called by `originOf`, answers `user`,
     `service_account`, `ci` and `anonymous` for these recorded kinds, `user` for `break_glass`, and nothing for an empty kind
     and for every other kind. `anonymous` is stated only where an upload recorded it, as `RecordOrigin` does for an upload
     without a principal kind. An item without a row in `artifact_origins` has no kind to state: a file copied from one local
     repository to another is one (`InsertCopiedFile` writes `created_by` and no origin row), and a signed-in user may have
     copied it. Not verified: whether the restore replay's commit records a row of the kind `system`; the receipt states no such
     kind either way. The statement `SigningAttestItem` (internal/meta/postgres/queries/signing_attest.sql) no longer selects
     `principal_name` and `ci`; the job reads only what it signs.
  7. The decoded receipt in the signatures answers. `receiptOrigin` (internal/api/v1/signatures_receipt.go) answers, for every
     caller, `principalKind` from the statement (null where it states none) and `principalName` and `ci` null; for an upload it
     writes `upstreamUrl` null where point 4 made that member required.
  8. What is stored does not change. `artifact_origins`, `RecordOrigin` and `items.created_by` stay as they are. No migration,
     no re-signing.
  9. A version's metadata. `formats.ViewData` gains `OutsideMetadata map[string]any`: the members of `Metadata` as a caller
     reads them who is not shown who uploaded; each replaces the member of the same name. `view.Data` carries it
     (internal/formathost/view.go copies it). `view.ScopeRequest` gains `Uploaders bool`, `view.Scope` keeps it, and
     `readableMetadata` (internal/packages/view/service.go) applies the replacement when it is false. The zero value is the
     outside caller, so a scope built elsewhere (status badges, a Bastion's renderer) fails closed. `packageScopes`
     (internal/api/v1/packages_api.go) sets `req.Uploaders = internalCaller(ctx)` beside `req.Decides`. Maven is the one user:
     `earlierBuilds` (internal/formats/maven/view.go) sets `OutsideMetadata[earlierBuilds]` to the same list without `uploader`.
  10. Ansible's import tasks. `ansibleTaskRep` (internal/api/v1/ansible_tasks.go) takes `names bool`; `ListAnsibleImportTasks`
      and `GetAnsibleImportTask` (ansible_upload.go) pass `internalCaller(ctx)`. `createdBy` of `AnsibleImportTask` becomes
      required and nullable: the principal's id for an internal caller, null otherwise and for none.
  11. The Bastion's strip (internal/bastionmain/catalogue/prepare.go). `stripOrigin` sets the three members to null and no
      longer deletes them, so a document keeps the main installation's shape; a withheld `upstreamUrl` is null in the same way
      where point 4 made it required. `stripObject` also deletes a member `uploader`. The strip stays generic, with no special
      case for the receipt: it runs on every object under a key `origin`, so also on the decoded receipt (`attestation.origin`
      of a signature's entry), whose kind it nulls. Both are a second hold: the anonymous render carries no name already after
      points 3 and 9.
  12. The screens. `originWords` (web/src/app/views/signatures/signature-words.ts) gets sentences for a kind without a name,
      which only a receipt's details show: "Uploaded by a user", "Uploaded by a service account", "Uploaded by a CI job", and
      the existing "Uploaded without signing in". No kind stays "Uploaded". The VS Code extension block
      (web/src/app/views/packages/vsx-extension.ts) prints the same words for its line **Origin**, so its text changes for an
      outside caller without a change of its own. `maven-builds.ts` leaves the column "Deployed by" out when no listed build
      names anyone. `file-view.ts` already hides a null `by`. The fakes of receipts carry a kind only. `make web-i18n` and `make
      web-i18n-check`.
  13. Left as it is, on purpose. A signature's `certificateCi` and `publisher` members and the receipt's `signatures[].identity`
      and `issuer` stay for every reader. PyPI's `publisher` statement is Quader's own writing, from the uploading CI job's
      token (internal/formathost/signature_gate.go, internal/formats/pypi/attestations.go); it stays because an upload passes
      only when its attestation's certificate, which the pipeline signed, names the same publisher (R-SIG-080, R-SIG-081), so it
      states nothing the signed certificate does not. A Hugging Face model or dataset created without an organization is named
      `<caller's name>/<name>` (internal/formats/huggingface/repos.go), and `author` of its info document is that first segment:
      the name is the package's name and stays; who wants no account name in it creates it under an organization. An upstream's
      own statements stay: VSX's `publishedBy`, a package's `authors`. npm's publisher (`_npmUser` in the package document,
      `maintainers`, the search's `publisher`, `publisher` in the version's metadata, `publishedBy` of `getNpmVersion`) is one
      fact in five places and goes into SRL-ORIGIN-2; this package writes its gap into docs/security/npm.md.
- **Where:**
  - Go: internal/api/edge/subject.go (`InternalCaller`), internal/api/edge/links.go (`DescribeItem`, `ItemAudience`);
    internal/api/v1/malware_controller_api.go (`internalCaller` becomes the call), items_api.go (`GetItem`), signatures_views.go
    (`signatureOrigin`, `repositorySignatures`, `fileSignatureReport`), signatures_receipt.go (`receiptOrigin`), packages_api.go
    (`packageScopes`), ansible_tasks.go (`ansibleTaskRep`, `ListAnsibleImportTasks`), ansible_upload.go
    (`GetAnsibleImportTask`); internal/api/rawfiles/handler.go and sidecar.go; internal/signing/statement/statement.go with its
    golden files under testdata; internal/signing/attest/attest.go (`originOf`, `accountKind`);
    internal/signing/bundle/bundle_test.go (it builds a `statement.Origin` with `PrincipalName`);
    internal/meta/postgres/queries/signing_attest.sql with the generated internal/meta/postgres/q; internal/formats/view.go
    (`ViewData.OutsideMetadata`), internal/formathost/view.go, internal/packages/view/model.go and service.go (`ScopeRequest`,
    `Scope`, `readableMetadata`); internal/formats/maven/view.go (`earlierBuilds`); internal/bastionmain/catalogue/prepare.go
    (`stripOrigin`, `stripObject`).
  - API: api/openapi.yaml (`SignatureOrigin`, `Stamp`, `AnsibleImportTask`, the examples that show a name) with
    internal/api/v1/gen and web/src/app/api/generated.
  - Web: web/src/app/views/signatures/signature-words.ts, web/src/app/views/packages/maven-builds.ts,
    web/src/app/api/testing/fakes-signatures.ts and the Maven fakes, web/e2e/renders/receipts.ts (its receipt origin holds a
    `principalName`), web/src/locale/messages.xlf and messages.de.xlf.
  - Not touched: internal/signatures/store (`RecordOrigin`, `Origin`), internal/formathost/signatures.go (`recordOrigin`), every
    npm file.
- **Tests:**
  - All new tests are unit tests with no payload beyond a few hundred bytes. Run times are expectations; nothing was run.
  - Unit, Go, milliseconds each:
  1. internal/api/edge: `InternalCaller` over four contexts: an internal user, the same user with a Bastion recognition in the
     context, an external user, anonymous. `Subject.Internal()` itself is tested in internal/authz and is not repeated.
  2. internal/api/edge/links_test.go (`TestDescribeItem` extended, named for R-STOR-016): without `Names` both `by` are null and
     both `at` stay; with it they name the principal.
  3. internal/api/v1/signatures_views_test.go: one table over `signatureOrigin`: an upload by a user, an upload by a CI job with
     claims, an item with only `CreatedBy`; each for an internal and an outside caller. Outside: `kind` and `at` stay, the three
     members are null. The existing tests call with `context.Background()`, which is the anonymous caller: the calls behind the
     assertions at lines 137 (`versionSignatureReport`) and 390 (`fileSignatureReport`) get `caller.WithPrincipal(ctx, <an
     internal user>)`, and those assertions stay. One new case through `fileSignatureReport` keeps `context.Background()` and
     shows the wiring for the outside caller; the answer validates against the API document (`specDocument`).
  4. internal/signing/statement: the five golden files are written again; `upload-with-ci-claims.json` becomes
     `upload-by-a-ci-job.json`. One golden file is added: an upload without a kind, as a copied file has it. The existing check
     that no statement carries a trust state or an e-mail also asserts no `name` and no `ci`.
     `TestR_SIG_055_AStatementReadsBackAsItsFacts` loses its claims branch.
  5. internal/signing/attest/attest_test.go: `TestR_SIG_051_AnUploadNamesItsPrincipalAndAFillItsUpstream` becomes a table with a
     name that covers both halves: an upload's kind and a fill's upstream. The rows of the kinds: `user`, `service_account`,
     `ci`, `break_glass` to `user`, `anonymous` from a recorded `anonymous`, an empty kind and `system` with no member. The fill
     rows SRL-UPSTREAMADDR-1 added (a preset remote states the address, a custom one states none) stay.
  6. internal/api/v1/signatures_receipt_test.go (`TestR_SIG_055_QuadersReceiptInTheSignaturesAnswers`, adapted): the decoded
     origin has the kind, `principalName` and `ci` are null. It needs no new signing; the bundle of about 2.5 KiB is the one the
     test builds today.
  7. internal/packages/view: `readableMetadata` with `OutsideMetadata`: replaced without `Uploaders`, kept with it.
  8. internal/formats/maven (view test): `earlierBuilds` sets the outside list, equal but for `uploader`.
  9. internal/api/v1: `ansibleTaskRep` with and without names.
  10. internal/bastionmain/catalogue (`TestR_BAS_106_NoDocumentNamesAnInternalIdentityOrTheMainInstallation`, adapted): the
      three origin members are null, a member `uploader` is gone, and a document that carries a decoded receipt goes in with a
      kind in `attestation.origin` and comes out with null. The list of forbidden words of
      `TestR_BAS_104_ASignedGenericFileGetsItsReportOfSignatures` (builder_test.go, line 609) loses the key `principalKind` and
      keeps the names.
  - Unit, web, milliseconds: signatures.spec.ts: `originWords` for the four kinds without a name and for no kind; a spec of
    `maven-builds` with builds that name nobody (no column) and that name someone.
  - Integration, existing tests adapted, no new set:
  - Area `transfer`, test/integration/transfer/files_test.go: one subtest added to the test that already deploys the file: a
    caller who is not internal reads the file's description and both `by` are null. A few bytes, about 0.1 s. The assertions at
    lines 125 and 384 stay green if their callers `ci` and `maint` are internal (no external flag was found in the area's files;
    not run).
  - Area `signing`, test/integration/signing/attest_test.go: the statement it already reads is also checked for `principalKind`
    and for not containing the uploader's name. No added time.
  - Area `mavenlocal`, test/integration/mavenlocal/sweep_test.go: the helper `earlierBuilds` also decodes `uploader`, and the
    existing case asserts that its reader carol reads the deployer's name. It shows the wiring of point 9 (`req.Uploaders` in
    `packageScopes`), which no unit test shows. The builder confirms first that carol is internal. No new test, no added time.
  - Renders, looked at by the builder and not committed (hard rule 11), in English and German, light and dark, wide and narrow:
    the Signatures section of a version and of a file as an internal and as an external user; a receipt's technical details with
    the new sentence; a file's Details as an external user; a Maven snapshot's earlier builds as both; a local VSX version's
    block as both. The owner is shown a preview before the change lands
    ([rules.md](../../rules.md#5--decisions-and-the-owners-answers)).
  - Cost: under one second for the unit legs, about 0.1 s for `transfer`, nothing for a format's e2e leg. Nothing grows with the
    number of formats.
- **Gate:**
  - Integration areas: api, conventions, postgres, transfer, files, search, genericvirtual, signatures, signing, bastion,
    packages, mavenlocal, ansiblelocal.
  - Always: build, go vet, make lint, make cyclo, make generate-check, make versions-check, the coverage checks, make test, the
    white-label scan.
  - Web: make web-test, make web-i18n-check, make ui-layout-test; make ui-renders for the signature report, the file detail, the
    Maven version page and the VSX version's block; `make docs-shots GREP=signatures-version`, because that shot shows an origin
    line ("Uploaded by priya"; as which user it is taken, and so whether the picture changes, is not verified).
  - Before the push: grep test/integration and web/e2e for `principalName`, `principalKind`, `"by"`, `uploader`, `createdBy` and
    `upload-with-ci-claims`.
- **Docs:** the identifiers for the new blocks and for npm's gap are reserved when the package starts and come from its brief.
  - Decision blocks: docs/spec/signatures.md gets a new block "Who is shown who uploaded a file", status "Decided by the owner
    on 2026-12-23: "Option b"", with the three options of the question as put to him, and its row in docs/decisions.md. Q-SIG-11
    and Q-SIG-12 get one line each, "Narrowed by the owner on 2026-12-23", linked to the new block: the origin a receipt states
    is the kind of account (Q-SIG-11), the recorded origin is shown to internal callers (Q-SIG-12). Each decision of the
    deciding agent below becomes a block of its own. Q-SIG-40 and Q-SIG-61 get a sentence each: the row still feeds the pages,
    the statement takes only the kind.
  - docs/spec/signatures.md: R-SIG-010 (for whom), R-SIG-035 (the Origin bullet and the sentences for a kind without a name),
    R-SIG-051 (the example; the table row `origin`; the kind is stated where an upload recorded it; "Left out" gains the
    account's name and the pipeline's claims; the bound on CI claims goes; the sentence on the predicate version; "Built"; the
    golden files' names), R-SIG-055 (the decoded predicate and the test's description), R-SIG-056 if it words the receipt's
    origin.
  - docs/spec/storage.md: R-STOR-016 and R-STOR-007 (`by` is null for a caller who is not internal). docs/spec/api-and-ui.md:
    Q-UI-1452 (the main installation's outside callers too), the block near line 31010 on how a file's page names a person,
    R-API-058 (the third class of metadata members).
  - docs/spec/bastion.md: R-BAS-106 (the origin row says null; the row `uploader`; the anonymous answer carries no name already;
    a decoded receipt's kind is nulled too, so a Bastion's receipt details read "Uploaded" while the receipt's bytes state the
    kind).
  - docs/spec/formats/maven.md R-MVN-009 and R-MVN-021; docs/spec/formats/ansible.md R-ANS-009; docs/spec/formats/vsx.md line
    865, and one sentence each on for whom at R-VSX-034, Q-VSX-29 and Q-VSX-103. docs/spec/authorization.md R-AUTHZ-030 only if
    SRL-ACTORNAMES-1 added there a list of what an internal subject is shown.
  - Security pages: docs/security/visibility.md, "Who reads what": who uploaded, beside the rule SRL-ACTORNAMES-1 writes, and
    one sentence on the name of a Hugging Face model created without an organization; docs/security/huggingface.md: the same
    sentence; docs/security/artifact-signatures.md: the section on Quader's own signature (lines 162, 163, 179) and H-1187 (line
    418), a receipt states the kind of account, not the uploader or a pipeline's claims; docs/security/bastion.md: what the
    strip removes, and that a receipt's details there read "Uploaded" while its bytes state the kind; docs/security/npm.md: a
    new gap in "What this does not cover", a local npm repository's package document names the publishing account to every
    reader.
  - Developer pages: docs/developer/signatures.md (line 42 and the receipt), http-api.md (line 271, the origin; the item
    description), files.md, maven.md, formats.md (the new field of `ViewData`), database.md if it describes `SigningAttestItem`.
  - Manual: docs/manual/security/signatures.md (line 25 on the origin, line 72 "when and from whom"), docs/manual/formats/vsx.md
    line 64, docs/manual/formats/maven.md line 119, docs/manual/administer/sign-in-and-identity.md near line 202 (one sentence:
    an external user is not shown who uploaded), docs/manual/reference/api.md if it names these members.
  - The commit's body and the report to the owner say in one sentence that npm's publisher is still shown and follows in
    SRL-ORIGIN-2.
- **Depends on / collides with, by its decider:** SRL-UPSTREAMADDR-1 changes the same functions and lands first: `DescribeItem`
  (internal/api/edge/links.go), `signatureOrigin`, `repositorySignatures`, `fileSignatureReport`
  (internal/api/v1/signatures_views.go), `GetItem` (items_api.go), the three deploy answers (internal/api/rawfiles/handler.go,
  sidecar.go), `originOf` (internal/signing/attest/attest.go), signing_attest.sql, api/openapi.yaml. How it will have changed
  their signatures and the schema is not verified. Not side by side with SRL-ACTORNAMES-1
  (internal/api/v1/malware_controller_api.go where `internalCaller` lives, the signature screens, api/openapi.yaml),
  SRL-FILEDETAIL-1 (items_api.go, the file detail's fakes) and SRL-CURSOR-1 (`ListAnsibleImportTasks`). SRL-ORIGIN-2 follows it
  and closes the gap this package writes into docs/security/npm.md.
- **What a user or administrator notices:**
  - Anonymous visitors, external users, tokens of a public CI and requests through a Bastion read "Uploaded" and the time where
    a version's or a file's Signatures section, or a VS Code extension's page, said "Uploaded by …". A file's Details show when
    it was created and last changed, without a name. A Maven snapshot's earlier builds show no column "Deployed by". Signed-in
    internal users, service accounts and private CI see these pages as before.
  - At the main installation the details of Quader's receipt say for every reader "Uploaded by a user", "Uploaded by a service
    account" or "Uploaded by a CI job", and "Uploaded" where no kind was recorded. At a Bastion they read "Uploaded". A
    downloaded receipt states the kind of account wherever it is fetched, and no longer the account's name or the pipeline's
    project, branch, commit, workflow and login.
  - A local npm repository still names the publishing account to every reader until SRL-ORIGIN-2 lands.
- **Lands after:** SRL-UPSTREAMADDR-1
- **Shares files with** (not built side by side): SRL-ACTORNAMES-1, SRL-FILEDETAIL-1, SRL-CURSOR-1
- **Decisions** (the first is the owner's; the others were made by the deciding agent and checked by a second reader; each
  becomes a decision block of the specification):

  **SR-226** (holds differently): The description of a file and the origin of its signatures name the uploader to every reader

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | (a) Every reader of the file, as today | Nothing changes; the documentation says it plainly. | Anonymous visitors of a public repository read account names and pipeline paths. | No work. A customer who verifies a receipt reads which pipeline built the artifact. | Account names and pipeline paths go to anonymous visitors of a public repository, while a Bastion's pages already leave them out. |
  | (b) Only people of the company (recommended) | Signed-in internal users, service accounts and private CI see "Uploaded by …"; anonymous visitors, external users, public CI and requests through a Bastion see "Uploaded" and the time. | The receipt says for every reader only that it was an upload, by which kind of account, and when, because one signed document cannot differ per reader. | Matches what a Bastion's pages do and what the malware and key answers will do. A publisher who wants to show provenance to the outside signs in CI. | Changes what the signed receipt states and so narrows Q-SIG-11 and Q-SIG-12. |
  | (c) Hide on the pages and in the API, leave the receipt | Outside callers lose the names on the pages and in the API; the receipt stays as it is. | Whoever fetches the receipt still reads the names. | Cheapest. | Whoever fetches the receipt still reads the names. |

  **Decided by the owner on 2026-12-23:** "Option b". Only the people of the company see who uploaded a file. It narrows two
  decisions of his of 2026-11-21: Q-SIG-11 (a signed receipt per artifact states the origin; now by the kind of account) and
  Q-SIG-12 (Quader records who uploaded and shows it as origin; now to internal callers).

  **Checked in the code by the decider and a second reader** (at `00334fb3c6`; nothing was built or run): `internalCaller` has
  one caller today and none of the six packages of the settled point 4 has landed. `DescribeItem` has four callers, each with
  the request at hand; `Stamp.by` is required and nullable already. `artifact_origins` is read in two places, `signatureOrigin`
  and `SigningAttestItem`. The recorded kind is the audit actor's (`edge.ActorFrom`, `caller.PrincipalKind`). A receipt reaches
  a reader four ways: `GetAttestation`, `GetSignatureObject`, an image's referrer, and a Bastion (R-SIG-054, R-BAS-053). Places
  that name no uploader: the folder listing (`Child`), the file search, package and version lists (`arrivedBy` is a word), the
  Terraform and NuGet rows (`PublishedBy` is stored and not served), the Galaxy protocol's own task document, hex, pub, cargo
  and RubyGems documents. The audit views need `audit:read`, the usage views `usage:read` or the project Owner role.

  **Not verified:** that a declaration `action: read` admits an anonymous caller on a public repository (taken from the
  declarations); that a Maven version's document with `earlierBuilds` is part of a Bastion's catalogue; whether an item can lack
  its origin row because the signature service is not configured; whether `ErrTooLarge` of the statement can still occur without
  the CI claims. Webhook deliveries, e-mails, the support bundle and the command line were not traced for the uploader's name.
  Line numbers under docs/ may move with earlier landings.

  **A service account counts as a person of the company**

  | Option | For | Against |
  |---|---|---|
  | Yes, as every internal subject | The option's own words name service accounts. `Subject.Internal()` already counts a technical token of the instance, a project or a repository (R-AUTHZ-030). | A technical token reads the names of every repository it can read (the known breadth of H-1052). |
  | Only users | Tighter. | Against the words of the option the owner chose, and a second audience rule. |

  **Chosen:** Yes, as every internal subject. It stands in the option the owner chose on 2026-12-23, so it is his.

  **Why:** The code's existing rule says the same.

  **What private CI and public CI mean in the code**

  | Option | For | Against |
  |---|---|---|
  | The CI rule of `Subject.Internal()` | The existing rule: a token of an issuer that is not public, with a contribution whose writer is internal and that is unbound or bound to an active internal user (`ciInternal`, Q-AUTHZ-268, Q-AUTHZ-423). | A job on a private issuer that an external user started is outside, which the short word "private CI" does not say. |
  | The issuer's public flag alone | Easy to explain. | A second rule beside the one the levels use, and it would name people to a job an external user started. |

  **Chosen:** The CI rule of `Subject.Internal()`.

  **Why:** The settled point 4 asks for the one existing test. Public CI is a token whose bundle has `PublicIssuer` set. A
  private issuer's token bound only to an external user counts as outside.

  **The audience test and where it lives**

  | Option | For | Against |
  |---|---|---|
  | `edge.InternalCaller`, with v1's `internalCaller` calling it | One body, reachable from internal/api/rawfiles. The six packages of point 4 keep the name they call. | One function moves. |
  | Copy the two lines into rawfiles | No move. | A second helper, which the plan forbids. |
  | A method on `authz.Subject` using `Subject.Bastion` | Reachable from format code too. | `Subject.Bastion` and the recognition in the context differ in two cases, so it would change what Q-MAL-131 built. |

  **Chosen:** `edge.InternalCaller`, with v1's `internalCaller` calling it.

  **Why:** The same rule and the same body for every caller in this package. Format code does not need it here, because npm is a
  package of its own.

  **What a request through a Bastion gets**

  | Option | For | Against |
  |---|---|---|
  | Never a name | `internalCaller` is false for a recognized forward whoever the caller is. The catalogue is rendered as anonymous and the strip holds it a second time. The receipt a Bastion passes on states the kind only. | An internal user who signs in at a Bastion reads less than at the main installation. |
  | Names to an internal user also through a Bastion | The same person reads the same everywhere. | Against the owner's rule that a Bastion reveals nothing internal, and against the option he chose. |

  **Chosen:** Never a name.

  **Why:** It is in the option he chose and it is what the existing test does.

  **A withheld member: null or absent**

  | Option | For | Against |
  |---|---|---|
  | Null and required | The settled point 4. The generator writes an optional member with omitempty, so only a required member can be null. One reading for a client: null means none or not shown. | `SignatureOrigin` gains required members; the web fakes and the Bastion's strip follow. |
  | Absent | No schema change; the Bastion's strip does this today. | Against point 4, which corrected two groups that had chosen it. |

  **Chosen:** Null and required, for `upstreamUrl` of the same object too.

  **Why:** One convention across the six packages and this one. `Stamp.by` is that already. In a version's format metadata a
  replaced member stays in the metadata's own convention: a member that does not apply is absent.

  **The kind of account in the receipt: its values and the predicate's shape**

  | Option | For | Against |
  |---|---|---|
  | `origin.principalKind` with user, service_account, ci, anonymous, left out where no kind was recorded | The same word as the API's member. A closed set a verifier's policy can test. `break_glass` is written as `user`, so the receipt does not tell that the emergency administrator uploaded. | The object `principal` goes, a change of shape. |
  | Keep `origin.principal` with `kind` only | Smallest change. | An object named for an identity that holds none; it reads as if a name were missing. |
  | The recorded kind as it is | No mapping. | Publishes `break_glass`, a fact about how the installation is run. |

  **Chosen:** `origin.principalKind` with user, service_account, ci, anonymous, left out where no kind was recorded.

  **Why:** The words of the option the owner chose are "by which kind of account". The values are the kinds that can upload: the
  certificate, link, system and Bastion subjects of `caller.PrincipalKind` only read. A receipt is signed, so it states no kind
  that nobody recorded: `anonymous` for a file a signed-in user copied would be a false statement.

  **The predicate type after the change**

  | Option | For | Against |
  |---|---|---|
  | Stays receipt v1 | No installation is in use and nothing was released as stable. A v2 would be a version switch only older receipts need (the stage rule, Q-ARCH-340). | R-SIG-051 says a removed field is v2; that sentence is amended to count from the first stable release. |
  | Becomes v2 | Follows R-SIG-051's own rule. | The verify command of the client setup, the referrer's annotation and the stored rows change for nobody's benefit. |

  **Chosen:** Stays receipt v1.

  **Why:** Pre-alpha: the format changes in place, and the spec, the docs and the tests change with it.

  **Receipts that are already signed and stored**

  | Option | For | Against |
  |---|---|---|
  | Left as they are | No migration of stored data (the stage rule). SRL-UPSTREAMADDR-1 decided the same for the address. The decoded member in the API shows no name even for an old receipt, because `Read` no longer knows the members. | The bytes of an old receipt still state the name and the claims to who fetches it, until it is made again (a changed malware state, a new identity, an overwrite). |
  | Re-sign all by discovery | No old receipt stays. | Needs a column for the predicate's revision and a discovery rule: a migration path only old data needs. |
  | Stop serving old receipts | No name leaves. | The job cannot tell an old receipt without the same column. |

  **Chosen:** Left as they are.

  **Why:** No installation is in use. A verifier of an old receipt sees it verify as before with its old content. An operator
  who wants none left changes the signing identity, which makes every receipt again (R-SIG-053). No gap entry and no test is
  written for it: both would describe only an older version. The owner is told in the report that receipts his installation
  issued before keep the names until they are made again.

  **Whether an outside caller's page shows the kind of account**

  | Option | For | Against |
  |---|---|---|
  | No: `principalKind` is null in the origin of the signatures answers | The words of the option the owner chose: outside callers see "Uploaded" and the time. The screen has this sentence already. | The receipt's details on the same page say the kind. |
  | Yes, as the receipt does | One statement on the page. | More than the option he chose, and an installation that signs no receipts would publish the kind for no reason. |

  **Chosen:** No: `principalKind` is null in the origin of the signatures answers.

  **Why:** His rule is built as written. The receipt's own details show what the receipt says, to everyone at the main
  installation.

  **The answer of a deploy**

  | Option | For | Against |
  |---|---|---|
  | The same rule as the description | One document, one rule. Internal deployers see no change. | An external deployer reads `by: null` for its own upload. |
  | Always null | No audience needed in rawfiles. | The same internal caller would read two different descriptions of one file. |
  | Always named | A deployer knows who it is. | An overwrite by an external user would answer the first uploader's name in `created.by`. |

  **Chosen:** The same rule as the description.

  **Why:** No exception for a caller's own name either: one rule is easier to hold than a comparison of names in every answer.

  **Format metadata that names who uploaded (Maven's earlier builds)**

  | Option | For | Against |
  |---|---|---|
  | `ViewData.OutsideMetadata`: the format gives the member as an outside caller reads it, the view service picks | Typed, a few lines, beside the two existing classes (wiki and content members). The zero value of the scope is the outside caller. | A third class of metadata members to know. |
  | Tell the format's adapter who asks | No second copy of the member. | The audience would enter every format's view code; the adapters know no caller today. |
  | Drop `uploader` for everyone | Simplest. | Internal users lose "Deployed by", which the owner's option keeps for them. |

  **Chosen:** `ViewData.OutsideMetadata`: the format gives the member as an outside caller reads it, the view service picks.

  **Why:** The decision stays in the view service, where the caller's other reads are decided. No kit check is added: one format
  uses it, and its unit test holds it.

  **`createdBy` of an Ansible import task**

  | Option | For | Against |
  |---|---|---|
  | Null unless the caller is internal | It says who published, by the principal's id; the same fact under the same rule. The review named it with this finding. | An id names nobody by itself. |
  | Remove the member | No screen reads it. | An internal script loses who published. |
  | Leave it | No work. | An id still links every upload of one account for an outside reader. |

  **Chosen:** Null unless the caller is internal.

  **Why:** One rule for who uploaded, also where it is an id.

  **npm's publisher (`_npmUser`)**

  | Option | For | Against |
  |---|---|---|
  | A package of its own, SRL-ORIGIN-2, with the gap written down now | It is one fact in five places (the package document, `maintainers`, the search, the version's metadata, `getNpmVersion`). Hiding two of them while the client's document still names the account would be the option (c) the owner declined. The document is a client's wire format with its own cache key, a virtual merge and an upstream's `_npmUser` that must stay for pnpm's trust policy. | After this package a local npm repository still names the publishing account to every reader. |
  | Build it here | One landing. | The package grows past a day, and format code needs the audience test in a place this package does not create. |
  | Leave npm as specified | The ecosystem shows a publisher. | A decision at one format holds for every format (rules.md, section 5). |

  **Chosen:** A package of its own, SRL-ORIGIN-2, with the gap written down now.

  **Why:** npm is the only format that writes the account's name into a client's document as its publisher (`Principal:
  principalName(rq)` in internal/formats/npm/publish.go). The README of the same document already differs per caller through the
  rendition key (`#wiki=` in `serveRendering`), which gives SRL-ORIGIN-2 its pattern. This replaces the note of the group's
  decider that the member belongs in the same package.

  **What stays for every reader**

  | Option | For | Against |
  |---|---|---|
  | What a publisher signed, what an upstream states, and a package's own name | A signature's certificate identity travels with the artifact and is what the owner's option points to: who wants to show provenance signs in CI. PyPI's `publisher` statement repeats only what the signed certificate names. VSX's `publishedBy` and a package's authors are the upstream's or the package's own words. A Hugging Face name of the form `<account>/<name>` is the address clients use. | A provenance signature's identity can name a pipeline path, also in the receipt's list of signatures. A model created without an organization names its creator's account. |
  | Withhold those too | No pipeline path and no account name anywhere. | A reader could no longer verify a publisher's signature, and the fact is in the signature every client fetches; a model could not be fetched by its name. |

  **Chosen:** What a publisher signed, what an upstream states, and a package's own name.

  **Why:** This package withholds what Quader recorded about its own accounts, not what a publisher chose to publish or how a
  package is called.

  **The Bastion's strip after the change**

  | Option | For | Against |
  |---|---|---|
  | Keep it as a second hold: null the three origin members, add `uploader` | A later member of the same name cannot reach a Bastion. Null keeps the document in the main installation's shape now that the members are required. | Two places know the member names. The strip also nulls the kind of a decoded receipt, whose bytes state it. |
  | Remove the origin rule from the strip | Less code. | The strip is the Bastion's own guarantee (R-BAS-106). |

  **Chosen:** Keep it as a second hold: null the three origin members, add `uploader`.

  **Why:** The strip's own comment gives this reason for members the anonymous answer no longer carries. A special case for the
  receipt would make the guarantee depend on where an origin stands.

### SRL-ORIGIN-2: The account that published a version of a local npm repository is shown only to people of the company

- **Findings:** SR-226 (the rest: npm's publisher)
- **Size:** not estimated; it comes with the frame
- **Wave:** 1
- **State:** the follow-up of SRL-ORIGIN-1. Its frame (what is built, tests, gate, documentation, decisions) is written after
  SRL-ORIGIN-1 has landed, because it builds on that package's audience test. Until it lands, a gap in docs/security/npm.md says
  that a local npm repository's package document names the publishing account to every reader; this package closes it.
- **Why it is needed:** the owner's answer of 2026-12-23 on SR-226, "Option b" (only the people of the company see who uploaded
  a file), holds for every format (rules.md, section 5), and npm is the one format that writes the account's name into a
  client's document as its publisher.
- **What is known** (read in the code at `00334fb3c6`, nothing run):
  - The name stands in five places: `_npmUser` and `maintainers` of the package document, the `publisher` of npm's search,
    `publisher` in the version's metadata, and `publishedBy` of `getNpmVersion`. It is written by `Principal: principalName(rq)`
    in internal/formats/npm/publish.go.
  - The full document's README already differs per caller, through the rendition key and the validator (`#wiki=` in
    `serveRendering`, `membersWiki` for a virtual repository). That is the pattern for a document that differs by audience.
  - A remote's `_npmUser` is the upstream's and must stay (R-NPM-027). A copy keeps the source's publisher.
  - Format code has `rq.Subject` but not `edge.InternalCaller`, and `Subject.Bastion` is not the same test as the recognition in
    the context: the frame decides how the audience reaches the format.
  - A user's bare name as npm's publisher passes the Bastion's strip today, because `principalRE` matches only values with the
    prefix `user:`, `sa:`, `ci:` or `bastion:` and `principalName` writes a user's name without one (read, not run). This
    package closes it at the source.
- **What the frame states first:** whether npm's client and pnpm's trust policy work without `_npmUser`. pnpm's `trustPolicy`
  reads `_npmUser.trustedPublisher` and `_npmUser.approver` (R-NPM-027); how it reads a version without the member is not
  verified. If one of them does not work without it, that goes to the owner as a question of its own.
- **Lands after:** SRL-ORIGIN-1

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
- **Lands after:** SRL-COPYMARK-1, SRL-HELMFILL-1, SRF-REALPKG-1
- **Shares files with** (not built side by side): SRL-FORMS-1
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

## Notes

The question named below was answered by the owner on 2026-12-23; the package's section holds the answer.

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
