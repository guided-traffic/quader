# Decisions #13 onward, screened · base `main` at `0d2c0e794`

> **State (2026-12-08):** every position decided here is built. **Open, parked:** #29 (H-46), #31 (H-22), #33 (H-2), #34 (H-1),
> #37 (H-35), the Java database of #41 (H-810), #47 (H-1188), #48 (H-1215), #49 (H-1189), #50 (H-1192). The owner kept the
> hardenings among them parked on 2026-12-06. Paths under `.dev/` name working files that are not in the repository.

For the orchestrator. Every position from #13 to #53 of `docs/projektplan/plans/decisions-queue.md`, section 3 (themes 1 and 2), went through the screen in `.dev/briefs/decisions-13-plus-planner.md`. For each one I re-read the gap's section on its page at `0d2c0e794`, checked the code it names where the entry says so, and tested it against the owner's rules: D11 (a remote keeps what it cached, and internal processes must not fail), D7 (the values file wins), the Bastion principles, enterprise defaults, simple by default with no invented settings, tests stay runnable, and quality before quantity. Theme 3 (#54 onward) was not reached.

**Result: 41 positions. 0 are real questions (Q), 28 are decided by the rules (D, two of them with a part to park), 13 are features to park or build (P), and none were found closed (C).** Every gap section is still on its page at `0d2c0e794`. H-425 already reflects D5's build (`d7ed371ea`), and what is left of it is the 2-second bound.

Three D entries came closest to being questions, and the D entries say why they are not: #14 (Debian part), #36 (H-10) and #52 (H-578).

Effort: S = up to half a day, M = up to two days, L = more. Paths are from the repository root.

## Summary

| # | H-ids | Class | One line |
|---|---|---|---|
| 13 | H-347 | D | A caller with row-level reads gets a NuGet search count of what the pages seen so far support, not the upstream's whole count. M |
| 14 | H-283 | D | OCI's and Debian's virtual merges honour `Restricted` as their own contract requires: OCI lists only cached tags to a caller who may not fill, and Debian builds a cached-only index variant only where such callers exist. M (OCI, kit) + L (Debian) |
| 15 | H-299, H-335 | D | Package and path patterns are compiled into the statement. Only endpoint version ranges are still decided row by row, so the 200,000 bound and the timing oracle shrink to that case. L |
| 16 | H-1384 | D | A Bastion answers a fresh credential's first read of a cached entry with the conditional request and learns the shape in the background. M |
| 17 | H-2118 | D | Kept. Delivery rules and gates decide what is delivered, not what is read about (Q-CUR-267), and a README is no artifact. Docs line. S |
| 18 | H-71 | D | Kept. Single-role mode stays allowed (R-HA-014, managed databases with one role) with its warning at start; no new required value. Docs line. S |
| 19 | H-74 | D | The standard AWS chain stays. Each connection logs once which provider the chain resolved. S |
| 20 | H-104 | D | The commit-time re-check also authenticates the credential again, so a token revoked or a session ended during an upload does not commit it. M–L |
| 21 | H-424, H-425 | D | A token outlives its owning project's mapping while another contribution lives, and a mapping's end reaches other tiers' tokens within the 2 s revocation bound. M |
| 22 | H-410 | D | Kept. Only `ci:write` holders (administrators) can do it, it reveals only whether a PEM file exists, and confining paths would add a rule for operators. Docs line. S |
| 23 | H-52 | D | Break-glass sessions carry their password's fingerprint. The newest fingerprint is cluster-wide, and older sessions and sign-ins are refused. M |
| 24 | H-18 | D | Not built. The IdP decides MFA for the Quader client, and a per-provider `acr` setting is an option nobody asked for. Docs line. S |
| 25 | H-17 | P | A second factor for the break-glass account (TOTP or WebAuthn, enrolment, recovery). Park or build? L |
| 26 | H-144 | D | One `audit.read` event per distinct query and principal, deduplicated, so the screen's live refresh writes nothing. S–M |
| 27 | H-987 | D | Kept. The browser history holds the same names, and clearing them at sign-out would remove the feature. Docs line. S |
| 28 | H-1941 | D | A replica that reads a changed Secret of a declared upstream account records one event with a keyed fingerprint, deduplicated across replicas. M |
| 29 | H-46 | P | Sign backup manifests with a key kept outside the target and the backup role (on top of D3's age encryption). Park or build? L |
| 30 | H-1312 | D | Not built. Padding taxes every installation's storage to hide sizes that are public for the artifacts the attack needs. Docs line. S |
| 31 | H-22 | P | A two-person rule for permission changes. Park or build? L |
| 32 | H-21 | P | Reserving a name prefix for an owner, like NuGet's prefix reservation. Park or build? L |
| 33 | H-2 | P | Encrypting the upload spool in Quader. Park or build? L |
| 34 | H-1 | P | A sandbox for format parsers. Park or build? L |
| 35 | H-1107 | D | The product refuses unsigned ClamAV `.cud` containers from the `repository` source. The tests' small database comes through the test profile. M |
| 36 | H-10 | D | Configuration changes that would shadow remote packages are checked. The save names the shadowed names and goes through only when confirmed, and each name is audited. M |
| 37 | H-35 | P | R-NUGET-029: a catalog-leaf digest check per NuGet cache miss, measured against nuget.org first. Park or build? L |
| 38 | H-624 | D | Not built. A `Valid-Until` on local Debian releases would make internal `apt update` fail whenever re-signing stalls (D11), and TLS to Quader already closes the freeze. Docs line. S |
| 39 | H-727 | D | A virtual Debian repository's member list shows each remote member's release `Date` beside its age. No max-age setting. S |
| 40 | H-1039 | D | Already decided by the owner's W-25 probe rule. Close H-1018 so that a probe of an index completes the missing layers; the rest is the operator's switch and `onMissingData`. S–M |
| 41 | H-810 | D + P | D: an image with Java archives says they were not analysed, instead of "evaluated, no findings" (S–M). P: keep the Java database so they are analysed (L) |
| 42 | H-2401 | D | Verdicts made by an older `clamd` gain scan pressure when the pin is raised, so they drain in pressure order rather than all at once. S |
| 43 | H-982 | P | A data source of runtime end-of-life dates for non-image packages. Park or build? L |
| 44 | H-495 | D | Kept, no summary event: nobody can act on a count, and the group's lead shows in the data. Docs line. S |
| 45 | H-490 | D | Kept, no host list: a setting nobody asked for, and the destination is already shown beside the link. Docs line. S |
| 46 | H-1216 | D | Kept. Removing the referrer first does not stop the thief of the retired key, and it leaves images without a receipt meanwhile. Docs line. S |
| 47 | H-1188 | P | A second key ring or a seal only the worker holds for uploaded signing identities (the Helm way already avoids it). Park or build? L |
| 48 | H-1215 | P | Quader's attestation as a referrer in a remote's cache too (reverses Q-SIG-183). Park or build? L |
| 49 | H-1189 | P | A timestamp authority or a log as an outside witness of an attestation's time. Park or build? L |
| 50 | H-1192 | P | Signing keys in hardware (PKCS#11 or a cloud key store). Park or build? L |
| 51 | H-79 | D | The released charts pin their images by digest by default. Signing stays out, as the owner's ADR-130 standard says. S |
| 52 | H-578 | D | Kept. Renovate's automerge on green CI is the owner's org standard (ADR-130), which automerges even GitHub Actions majors. Docs line. S |
| 53 | H-589 | D | The download step of a job with write rights sends a placeholder `Authorization` header instead of the real token (Q-ARCH-356 measured that any value works). The cloudnative-pg chart is checked with `helm verify` against a pinned key. S |

## Q · questions for the owner

None. Every position of themes 1 and 2 either follows from a rule he already gave, or is a large feature, which goes to him as a one-line "park or build" (the P list). The three that came closest:

- **#14, the Debian part (H-283):** keeping one index for every caller is cheaper. But the format contract's own text rules it out: `internal/formats/virtual.go:53-56` says "the merge lists only CachedVersions of Doc, so that every version a document lists can be downloaded". npm, NuGet and Ansible already follow it, and "every format" applies.
- **#36 (H-10):** refusing outright adds steps for every legitimate fork. Warning only was already rejected in Q-REPO-6 because it finds the damage after the fact. A confirmation that appears only when names would be shadowed adds no step to the main flow.
- **#52 (H-578):** the gap's text calls this "the owner's policy". His policy is in force (ADR-130, `renovate.json` automerging on green CI, majors of GitHub Actions included), and it decides the case.

## P · park or build, one line each (to the owner as one list, defaulting to "park")

| # | H-id | Line | Size |
|---|---|---|---|
| 25 | H-17 | A second factor for the break-glass account. It is meant to be disabled outside recovery, and its Secret's readers already administer the cluster. | L |
| 29 | H-46 | Signed backup manifests, with the key outside the target and the backup role. D3's age encryption gives confidentiality, not proof of who wrote the backup. | L |
| 31 | H-22 | A two-person rule for permission changes by `admin` and `security-admin`. | L |
| 32 | H-21 | Prefix reservation for an owner. Per-team name patterns and manual claims cover part of it today. | L |
| 33 | H-2 | Encrypting the upload spool in Quader (CPU on every byte). Node disk encryption covers it today. | L |
| 34 | H-1 | A sandbox for format parsers (a separate process, reduced credentials). | L |
| 37 | H-35 | R-NUGET-029, a catalog-leaf digest check per NuGet cache miss. The signature gate (R-SIG-061) and clients' lock files cover part of it. | L |
| 41 | H-810 | Keeping the Java database in a repository as the main database is kept, so that image scans analyse JARs. | L |
| 43 | H-982 | A data source of runtime end-of-life dates, so packages for dead runtimes are graded like images on a dead OS. | L |
| 47 | H-1188 | A second key ring, or a seal only the worker holds, for uploaded signing identities. The Helm way already avoids the gap. | L |
| 48 | H-1215 | Quader's attestation as a referrer in a remote's cache. Q-SIG-183 says to revisit when a cluster of his verifies receipts of remote images. | L |
| 49 | H-1189 | An outside witness of an attestation's time (a company TSA or a log). | L |
| 50 | H-1192 | Signing keys in hardware (PKCS#11 or a cloud KMS). | L |

## D · decided by the rules, what to build

All "kept" and "not built" decisions (#17, #18, #22, #24, #27, #30, #38, #44, #45, #46, #52 and the signing half of #51) go into **one docs commit**. Each gap section gets a line with the decision and its rule; the manual is changed where named. No tests; about two hours.

### #13 · H-347 · NuGet search count for row-level readers · build, M

- **Decision:** for a caller whose read of the remote is `ReadRows`, `totalHits` is what the pages seen so far support: `skip` plus the results kept, plus one page more while the upstream reports more. This applies directly and through a virtual repository, including past the merge window. `take=0` and a `skip` beyond the upstream's results ask for one page and count from it. Callers with an unrestricted read keep the upstream's count less what was removed.
- **Rule:** who reads what. A caller learns nothing about what it may not read; R-NUGET-034 already promises "`totalHits` counts exposed packages only". NuGet clients page until a short page, so restores and browsing are unchanged.
- **Today (verified):** `internal/formats/nuget/search_remote.go:337-338` returns `max(upTotal-removed, p.Skip+len(hits))`. `forwardedHit` (`:347-380`) removes results per caller. The virtual estimate is at `internal/formats/nuget/search_virtual.go:163`.
- **Spec:** R-NUGET-016, R-NUGET-018 step 6, R-NUGET-034 and the H-347 section.
- **Tests:** unit tier in `internal/formats/nuget` against a fake upstream: `take=0`, a `skip` past the end, and a virtual `skip` at or beyond the window. Each asserts that no upstream count reaches a `ReadRows` caller. Seconds, bytes of data, no e2e.
- **Not verified:** how Visual Studio's search screen shows a count that changes as it pages.

### #14 · H-283 · `Restricted` in OCI's and Debian's virtual merges · build, M (OCI and kit) + L (Debian)

- **Decision:** the format contract's rule holds for every format.
  - **OCI:** a member marked `Restricted` contributes only tags whose manifest is cached.
  - **Conformance kit:** check 5 gains a `Restricted` case, so no future format can pass while ignoring the flag.
  - **Debian:** the index job builds a second, cached-only index variant per suite, and serves it to callers who may not fill. It does so only for a virtual repository where such callers exist: a remote member whose `cacheFillAction` is not `read`, or an endpoint with `cache_fill: false`. Every other installation pays nothing.
- **Rule:** the contract text at `internal/formats/virtual.go:53-56` ("so that every version a document lists can be downloaded"), R-EP-018, and every format. D11 is untouched: nothing cached stops being served.
- **Today (verified):**
  - `internal/formats/oci/virtual.go:59-90` and `internal/formats/deb/class_virtual.go:34-51` never read the flag; npm and NuGet do (`internal/formats/nuget/merge/merge.go:144`).
  - A Debian caller who may not fill gets 404 for an uncached pool file it was shown in the index (`internal/formats/deb/handlers_virtual.go:106-117`).
  - Debian has no exposure adapter (`docs/spec/formats/debian.md:1960`).
  - The default `cacheFillAction` is `read` (`docs/spec/repositories-and-proxy.md:571`).
- **Tests:**
  - The kit case runs per format in the existing conformance tests (unit tier, seconds, every format at once).
  - Debian: a unit test of the merge with a restricted part, and one in-process integration case of the job's variant (seconds, a few tiny paragraphs).
  - No e2e.
- **Not verified:** how the engine fills `CachedVersions` for an OCI member (tags with a stored manifest are assumed); the Debian variant's storage and signing cost per suite.

### #15 · H-299, H-335 · row-level reads compiled into SQL · build, L

- **Decision:** the package and path patterns of grants and token scopes are passed into `package_view.sql` and `NuGetSearchScan` as pattern arrays, which is Q-API-165's own revisit condition. Rows are decided in Go only for endpoint exposure rules with version ranges, and the 200,000 bound applies only there.
- **Rule:** enterprise defaults sized for real scale. A `400` for a row-level reader of a large remote is not a generous default, and the time oracle goes with it.
- **Today (verified):** the sections at `docs/security/permissions.md:540` and `:567`, and Q-API-165 at `docs/spec/api-and-ui.md:15599-15616`.
- **Tests:** `TestR_API_029_ReadScopeAgreesWithTheDecisionPoint` is extended to the compiled form (integration tier in process, seconds, a fixture of tiny rows), plus one NuGet search agreement case.
- **Not verified:** whether every pattern form of R-AUTHZ maps one-to-one onto `LIKE` or a regular expression in PostgreSQL (`COLLATE "C"`, case folding); how often real installations exceed the bound.

### #16 · H-1384 · first Bastion read without a shape answer · build, M

- **Decision:** a credential without a shape answer that reads a cached entry gets the conditional request at once (one request, like an uncached path), and the shape is learned in the background. A `none` shape then refuses later reads.
- **Rule:** Bastion principles. It is internet-facing, and Q-BAS-124 already aims for no difference between cached and missing.
- **Today (verified):** `internal/bastion/engine/readflow.go:108-115` does `checkShape` first and the conditional request after it.
- **Tests:** a unit test in `internal/bastion/engine` with a fake link that counts round trips, cached hidden versus missing, modelled on `TestR_BAS_085_NoRoundTripTellsACachedPackageFromAnUncachedOne`. Seconds.
- **Not verified:** what the conditional request answers for a credential the main installation narrows to `none` on a cached path (expected: the refusal, served without the body).

### #17 · H-2118 · a chart's README while its package is refused · kept, docs S

Q-CUR-267's rule: delivery rules decide what is delivered, not what is read about. The decider needs the README; it is sanitized text, not an artifact; the wiki's read still holds. **Verified:** `docs/security/oci-image-facts.md:79-85` and `docs/spec/remote-curation.md:4182-4193`.

### #18 · H-71 · single-role database mode · kept, docs S

R-HA-014 supports single-role mode for managed databases that provide one role (the CloudNativePG `app` owner). A required extra value would be an invented option and a new installation step. The start warning stays, and the manual's hardening note recommends two-role mode. **Verified:** `deploy/helm/quader/values.yaml:606-609` and `docs/spec/ha-and-helm.md` R-HA-014.

### #19 · H-74 · default object-store credential chain · build, S

- **Decision:** the `default` source stays the standard AWS chain, because a node role is a common, intended setup. Each connection logs once, at its first use, which provider the chain resolved (`aws.Credentials.Source`). No setting is added. The metadata address itself is H-56's.
- **Today (verified):** `internal/blob/s3/credentials.go:41-52` calls `config.LoadDefaultConfig` and logs nothing.
- **Tests:** a unit test with a stub provider. Seconds.
- **Not verified:** whether the SDK's IMDS client uses the `WithHTTPClient` client.

### #20 · H-104 · a revoked credential's upload commits · build, M–L

- **Decision:** the commit-time re-check also authenticates the request's credential again: a token revoked or a session ended since the request began is refused before the commit, within R-AUTH-023's bound. This applies to `/files/` (`Caller.Recheck`) and to a format's write in `internal/formathost`.
- **Rule:** the theme "whether a revocation holds", and the owner's D5 answer (a narrowing ends the old grant at once).
- **Today (verified):** `internal/files/files.go:171-177` (Recheck decides on the index, not the credential) and `docs/security/permissions.md:492-509`.
- **Tests:** `TestR_AUTHZ_015_ADeployIsDecidedAgainWhenItCommits` and its `formathost` twin each gain a case that revokes the token while the body arrives. Integration in process, seconds, bytes of data.
- **Not verified:** whether the format host can reach the authenticator without a new seam (the gap says it lacks one, hence M–L).

### #21 · H-424, H-425 · CI token owner and the end of a project mapping · build, M

- **Decision:**
  - **(H-424)** When the owning contribution ends, the token is not revoked while another contribution is live. Ownership passes to the longest remaining contribution, and its expiry is capped at that contribution's TTL.
  - **(H-425)** A mapping's disable, delete or narrowing is published where revocations are, so a contribution ends within `auth.revocation_bound` (2 s), not the index bound (about 10.5 s). `ci.token.revoked` names the tokens whose contribution ended.
- **Rules:** D5 (c), and D11/D12 (an internal job must not break because of a change that does not concern it).
- **Today (verified):** `internal/ci/ttl.go:88-99` (`tokenOwner`), `internal/authz/ci.go:103-135` (`ciContributes`), and `docs/security/ci-federation.md:390-414`.
- **Tests:** unit tier in `internal/ci` and `internal/authz`: a two-project token whose owner's mapping is disabled keeps the other grants; a disabled contribution is refused within the revocation path. Seconds.
- **Not verified:** whether the revocation feed can carry a (mapping, grant version) entry without a schema change.

### #22 · H-410 · `ca_bundle_ref` file probe · kept, docs S

Only `ci:write` holders (`admin`, `security-admin`) can do it, and it tells only whether a readable PEM file exists at a path. Confining `file:` to one directory would add a mounting rule for every operator. The `env:` form is already bounded by its prefix. **Verified:** `internal/ci/keys_fetch.go:138-145, 399-410`.

### #23 · H-52 · break-glass rotation no replica notices · build, M

- **Decision:**
  - A break-glass session carries a keyed fingerprint of the password it was opened with.
  - The database keeps the newest fingerprint any replica has seen, with the time it was first seen.
  - A replica whose mounted file is older than that refuses break-glass sign-ins.
  - Every replica ends sessions whose fingerprint is not the newest.
  - `quader admin break-glass end-sessions` stays.
- **Rule:** the theme "whether a revocation holds". A rotation is a revocation.
- **Today (verified):** the section at `docs/spec/identity-and-authentication.md:6899-6920`.
- **Tests:** a unit test with two replica states (old file and new file, the rollout case). Seconds.
- **Not verified:** the rotation hold's code (R-AUTH-014); the section's text was read, not the code.

### #24 · H-18 · `acr`/`amr` not checked · not built, docs S

The IdP decides authentication strength for its Quader client, as every enterprise IdP can. A per-provider requirement is a setting nobody asked for (the D1 rule). The manual's IdP setup gets one line: require MFA for the Quader client in the IdP.

### #26 · H-144 · reading the audit trail leaves no event · build, S–M

- **Decision:** a read of the trail writes one `audit.read` event: the principal, the query (filters, or the event or row opened) and the time. It is deduplicated per principal and query over a window, so the screen's live refresh (R-UI-213) writes nothing new. The export keeps its own event. No setting.
- **Rule:** the "who reads what" theme. An enterprise audit asks who looked at the trail.
- **Today (verified):** `internal/api/v1/audit_api.go:163, 217` (list and get write no event); `audit_rows_api.go` was not opened.
- **Tests:** in-process API integration: two identical reads write one event, a new filter writes a second. Seconds.
- **Not verified:** the dedup window's size against the screen's refresh interval.

### #27 · H-987 · frequent names stay in the browser · kept, docs S

The browser's own history holds the same repository and project names. Clearing the store at sign-out would end the feature for every user to cover a shared profile that leaks anyway. **Verified:** `web/src/app/core/frequent-places.ts` clears nothing.

### #28 · H-1941 · rotation of a declared account's Secret is not in the trail · build, M

- **Decision:** when a replica reads a changed Secret file of a declared upstream account, it inserts (account, fingerprint under the key ring). The first insert across the cluster writes `repository.upstream_account.credential_changed`, with the time and no value. No setting and no screen.
- **Rule:** D7. The declaration lives outside Quader, but the investigator's question ("which credential was in force at time T") must be answerable from Quader's trail.
- **Today:** section text only (`docs/security/data-and-secret-flow.md:762-768`).
- **Tests:** unit and in-process integration: two replicas reading the same change write one event. Seconds.
- **Not verified:** where replicas re-read the account files (the code was not opened).

### #30 · H-1312 · stored size gives away plaintext size · not built, docs S

The encryption protects contents. An exact-size match confirms only artifacts whose size is public anyway, and padding would charge every installation's storage for it. The gap line becomes "decided: not padded".

### #35 · H-1107 · unsigned `.cud` from the `repository` source · build, M

- **Decision:** the product refuses `.cud` containers from every source. Only ClamAV-signed `.cvd`/`.cld` reach the scanners.
- **Rules:** D11 (dangerous content is the malware gate's job, so the gate's signatures must not be a `deploy` holder's choice) and tests stay runnable.
- **Today (verified):** `internal/malware/database/task.go:340` calls `Assemble(entries, headers, true)` for the repository source; the updater path is at `:387` with `false`; the switch is at `internal/malware/database/set.go:77-82`.
- **Test path:** the tests' small database (`internal/malware/database/dbtest/dbtest.go:73`) reaches `clamd` through a seam the product build does not carry:
  - in-process tests through an unexported hook;
  - the kind leg (`test/e2e/vuln_malware_test.go`) through the `vuln` test profile (`deploy/dev/values-vuln.yaml`), not through a value in the chart's documented values.
- **Tests:** a unit case that a `.cud` is refused from the repository source (seconds). The existing integration and e2e cases keep their data size.
- **Risk:** the e2e leg's seam is the open part of the effort.
- **Not verified:** the exact form the test profile can take without a product setting.

### #36 · H-10 · shadowing by configuration changes · build, M

- **Decision:** the check of R-REPO-048 also runs when a configuration change would create shadowing:
  - a local repository added to a virtual repository with remote members;
  - a remote member added, re-enabled or widened beside a local one;
  - a local repository with exact auto-claims joining a virtual repository where another repository's prefix claim covers them.
- **What the save does:** it answers with the names that would be shadowed (from the remotes' stored documents, plus bounded probes) and goes through only when sent again with a confirmation. Each confirmed name writes `repository.remote_package_shadowed`. The UI shows a dialog listing the names, and only when there are any.
- **Rules:** Q-REPO-6's line (deliberate shadowing is allowed and audited; a silent side effect is not), and simple by default (the dialog appears only in that case, never as a step of the main flow).
- **Today (verified):** the check runs at publish only (`internal/virtual/shadow.go`; `internal/errs/codes.go:655, 1183`). The section is at `docs/spec/repositories-and-proxy.md:11039-11075`. A project Owner holds `repositories:write-config` rights here (`docs/spec/authorization.md:358`).
- **Tests:** an in-process integration case per trigger with two or three tiny names. Seconds. The dialog is rendered before it lands (rule 11).
- **Not verified:** the probe bound for a local repository holding thousands of names (stored state first, probes capped).

### #38 · H-624 · no `Valid-Until` on local Debian releases · not built, docs S

A `Valid-Until` makes every client's `apt update` fail once re-signing stalls past it. That is an internal build broken by Quader's own state, against D11. TLS to Quader already closes the freeze for direct clients. The gap becomes "decided: none".

### #39 · H-727 · virtual Debian member frozen silently · build, S

- **Decision:** the member list of a virtual Debian repository shows each remote member's release `Date` beside its age, so a frozen member is visible. No max-age setting.
- **Rule:** no invented settings; details on demand.
- **Tests:** a component test of the row, and the screen rendered before it lands. Seconds.
- **Not verified:** what the member list shows today (section text only, `docs/security/deb-virtual.md:82-88`).

### #40 · H-1039 · remote image whose layers no client brought · build, S–M

- **Decision:** the owner's W-25 rule (a probe starts the background download, R-REPO-065) decides this. The live bug left is H-1018: a probe of an index whose platform manifests are stored and some of whose layers are not starts nothing. Fix it so the decision also counts the stored platform manifests' missing layers. With `downloadOnProbe` off, the operator chose: the scan ends `layer_missing`, and `onMissingData` decides. The scanner never fetches on its own.
- **Today (verified):** sections at `docs/security/image-scanning.md:338-344` and `docs/spec/repositories-and-proxy.md:11129-11133`, R-REPO-065 at `:4369-4399`.
- **Tests:** a unit test of the decision for an index with one stored manifest and a missing layer. Seconds.
- **Not verified:** the decision's code (Q-REPO-364).

### #41 · H-810, the D part · "evaluated, no findings" for Java images · build, S–M

- **Decision:** an image whose layers hold `*.jar`, `*.war`, `*.ear` or `*.par` files says that its Java archives were not analysed, in the version's findings and in the API. "No findings" is not a claim the scan made. Building the Java database is P.
- **Rule:** no wrong answers to clients; the vulnerability block must not rest on a blind spot that reads as clean.
- **Today (verified):** `internal/vuln/imagescan/analyser.go:48-50, 106` skips those files with `--skip-files`.
- **Tests:** a unit test of the result with a layer listing that holds one tiny `.jar` entry. Seconds. The changed screen is rendered.
- **Not verified:** whether the analysis already has the layer listing at hand, or needs a read of the tar entries (the cost behind S versus M).

### #42 · H-2401 · a new ClamAV engine adds no scan pressure · build, S

- **Decision:** a verdict made by a `clamd` older than the scanners' current engine gains a fixed pressure term, a fraction of the cycle. Raising the pin then drains those verdicts in pressure order, not as one rescan of everything.
- **Rule:** the owner's scan pressure (R-MAL-037, his words: rescan what is stale). An older engine is stale in the same sense.
- **Today (verified):** `internal/malware/malware.go:200-262` has no engine term in the pressure. The section is at `docs/security/malware-scanning.md:300-306`.
- **Tests:** `TestR_MAL_037_PressureOrdersTheRescans` gains an engine case. Unit tier, seconds.

### #44 · H-495 · no event when a `MAL-` record leads a group on the first import · kept, docs S

An event per group would be the whole archive, and nobody can act on a count. The lead is visible in `vuln_advisory.canonical_id` and in the advisory API.

### #45 · H-490 · advisory references lead anywhere · kept, docs S

A host allow-list is a setting nobody asked for. The destination is shown beside the link, and the link opens without a referrer or an opener.

### #46 · H-1216 · a retired identity's referrer stays until re-signed · kept, docs S

Whoever holds the retired key can sign anything elsewhere, so removing Quader's referrer first buys nothing against them. Meanwhile it would leave images without a receipt and break admission policies (D12: an internal process must not break). The fix for a taken key is the verifier's trust root.

### #51 · H-79 · release artifacts · build, S (digest); signing stays out

- **Decision:** the release writes each image's digest into the packaged charts' `image.digest` (`quader`, `quader-bastion`, `quader-docs`), so an installation pulls by digest by default and a moved tag on Docker Hub reaches no one.
- **What stays out:** signing, which ADR-130, the owner's constraint of 2026-10-29, excludes: "Not part of the standard: … keyless cosign signatures". The H-79 section and the stale Q-HA-11 text get the decision line.
- **Today (verified):** `deploy/helm/quader/values.yaml:21` (`digest: ""`). In `.github/workflows/build.yml`, the digest is known at `:221-243` and the chart is packaged at `:374-382`.
- **Tests:** the chart job's render asserts that a packaged chart carries a digest. Seconds.
- **Not verified:** whether the chart packaging job can read the image job's digest output without a new job dependency.

### #52 · H-578 · Renovate automerges digest updates · kept, docs S

The owner's policy is in force: ADR-130, and `renovate.json:143-155` automerges minor, patch and digest updates of the images in `tools/versions.env`, and even GitHub Actions majors at `:194-201`, on green CI. The pins keep every move in the history. The gap gets the decision line.

### #53 · H-589 · release downloads and the job token · build, S

- **Residual 1:** in a job with `contents: write`, the release-asset download sends a placeholder `Authorization` value instead of the job's token. Q-ARCH-356 (`docs/spec/architecture.md:11170`) measured that github.com routes on the header's presence and does not validate it. Jobs with read-only tokens keep the real one.
- **Residual 2:** pin the cloudnative-pg publisher's key and run `helm verify` on its `.prov` in `make dev-charts`.
- **Today (verified):** `.github/actions/install-buildx/action.yml:71, 84` and `tools/versions.env:70, 157`.
- **Tests:** the existing download and `dev-charts` runs; nothing new.
- **Not verified:** whether `tools/github-download.sh` takes the header value from one variable.

## Order of the builds (suggested)

1. **Integrity and access:** #14 (the kit check holds every format), #35, #36, #13.
2. **Revocation:** #20, #21, #23, #16.
3. **Audit:** #26, #28.
4. **Honest scan answers:** #41, #42, #40.
5. **Scale:** #15.
6. **Small ones in one pass:** #19, #39, #51, #53.
7. **The docs commit** of every "kept" or "not built" line.

None of them adds an e2e leg. Two need screens rendered before they land: #36 (the dialog) and #39 and #41 (the rows).

### Critical files for implementation
- internal/formats/virtual.go
- internal/formats/nuget/search_remote.go
- internal/files/files.go
- internal/malware/database/task.go
- internal/virtual/shadow.go
## Orchestrator's check of #35 (2026-12-02, ~21:40)

`.cud` from the repository source was admitted by the development agent's Q-MAL-82 (`docs/spec/malware-scanning.md:3045-3061`), for the
tests' small database only; it is not the owner's choice. An air-gapped mirror made with ClamAV's own tooling (`freshclam` or `cvdupdate`
on a connected host) yields signed `.cvd`/`.cld` with their `.sign` files; `.cud` comes only from `sigtool --unsigned`. Refusing it in the
product breaks no official mirror path. #35 stands as D; the builder amends Q-MAL-82 (the `.cud` part moves to the test profile).
