# The security gaps of 2026-12-01, H-1052 and Q-SIG-53

> **State (2026-12-09, 17:30):** P-LNK (H-2513), P-REM (H-2515, H-2519) and P-PEND (H-2516) landed with R-CI-024's P2, their
> sections are gone (the spec's Q-STOR-644 to Q-STOR-647, Q-UI-1865, Q-UI-1866, Q-REPO-503, Q-REPO-504, Q-REPO-195 and Q-AUTH-667 to
> Q-AUTH-669 hold them); P-RGT in work; P-FORK, P-EXT, P-ADV, P-SIG and P-PUB open. Item 2 of [open.md](../open.md). The owner's order of 2026-12-09: "Die "Sieben
> Sicherheitslücken vom 2026-12-01" können jetzt bearbeitet und geschlossen werden. Arbeite alles ab (außer die ausstehenden Formate)
> was wir vorher noch erledigen sollten." Nine packages; eight start without a question, one (P-PUB) waits for the one item for the
> owner at the end of this page.

Written by the development agent's planner on 2026-12-09 against `main` at `aba2cead0`. Marks: **[V]** read in the spec or the code;
**[I]** inferred. Line numbers are those of that commit.

| Gap | Choice in one line | Package |
|---|---|---|
| H-2514 | An external caller issues no technical token or secret and writes no project-tier or delegated CI mapping | P-EXT |
| H-2517 | Registry token payload version 3 derives its keys with the installation's incarnation; versions 1 and 2 are refused (closes H-2463) | P-RGT |
| H-2518 | Every caller gets the anonymous caller's rule: an advisory exists for a caller only where it names a finding the caller reads | P-ADV |
| H-1052 (b) | No fork pipeline ever gets a token (Q-CI-9 option (c), the owner's); GitLab tokens need `job_project_id`; `pull_request_target` is refused | P-FORK |
| H-1052 (a) | A public CI's token is no longer `internal` only if the owner says yes: it changes his definition of Q-AUTHZ-268 | P-PUB |
| Q-SIG-53 | Option (b): an identity key may be ECDSA P-256 or P-384 or RSA 2048/3072/4096; npm signs only with P-256 | P-SIG |
| Ceph, Alertmanager | Nothing to build; recorded in [decisions.md](../decisions.md) | — |

## 1 · H-2514 · An external project Owner issues a credential that reads every `internal` repository

### What exists [V]

- `technicalIssuer` (`internal/api/v1/technical_tokens_api.go:310-338`) admits an administrator, an Owner of the account's project
  (`pa.Owns`) or the account's own token; nothing asks `External` (`internal/httpserver/principal.go:272`).
- `Subject.Internal` (`internal/authz/visibility.go:70-75`) is true for every service account and every CI subject: Q-AUTHZ-268 (d), the
  owner's: "Ein Service-Account für ein Projekt ist IMMER ein direkter Zugang zum Projekt" (`authorization.md:7152-7178`); he rejected a flag
  on service accounts.
- Owners and Maintainers write project-tier mappings (Q-CI-97); delegates write delegated mappings (R-CI-023, `ci-federation.md:2490`).
- `internal/errs/codes.go` has no code about external callers.

### Options

| Option | For | Against |
|---|---|---|
| (a) An external caller issues no credential that reads as internal: no technical token, no new secret of one, no project-tier or delegated CI mapping write (chosen) | his definition stays as he wrote it; the account itself, its grants and every other act of an Owner stay | an external Owner asks an internal one or an administrator to issue |
| (b) What an external caller issues carries the external mark | the external Owner works alone | a flag on service accounts, which he rejected (Q-AUTHZ-268); a token would read differently from its account |
| (c) No external user may be Owner | simplest | the partner who runs their own project is a purpose of the role |

### Decision block

```markdown
### Q-AUTHZ-428 · An external caller issues no credential that reads as internal

Status: **Decided by the development agent on 2026-12-09** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Refused: a technical token, a new secret and a CI mapping of the project or a delegation tier answer an external caller `403 external_cannot_issue` (chosen) | | Q-AUTHZ-268 unchanged; the account, its grants and the role stay | An external Owner asks an internal one |
| (b) Marked: what an external caller issues is external | | The external Owner works alone | The flag on service accounts the owner rejected |
| (c) No external Owner | | Simplest | A partner's own project needs the role |

**Choice:** (a). It holds for every external caller, through a session or a token. **Applied in the spec:** R-AUTHZ-026, Q-AUTHZ-177,
R-CI-023; closes H-2514.
```

Q-AUTHZ-429 is reserved for the problem text and the role page's sentence. Residual H-2879 on `visibility.md`: a credential an Owner issued
before being marked external keeps reading as internal until it is revoked.

### Tests

| Test | Tier | Time |
|---|---|---|
| a step in `TestR_AUTHZ_026_OwnerServiceAccountsAndTokens` (`test/integration/identity/projects_test.go:395`): the Owner, flagged external, gets `403 external_cannot_issue` for a token and a secret; the account's create answers `201` | integration | +0.3 s |
| the project-tier mapping write of an external caller (`internal/api/v1`, beside `ci_delegations_api_test.go`) | unit | milliseconds |

## 2 · H-2517 · A registry token is valid on a second installation (and H-2463)

### What exists [V]

- Payload 2, MAC key by HKDF info `quader registry token v1`, seal key `quader registry token seal v2`
  (`internal/auth/registrytoken/token.go:52-54`); `NewSigner` (`208`), `Verify` (`329`); version 1 still verified (H-2463,
  `docs/security/oci-registry.md:339-346`).
- The incarnation: "a random ID for one life of an installation's database. A restore starts a new incarnation"
  (`backup-and-restore.md:46`); read by `postgres.SystemFacts` and set by `setSystemFacts` (`internal/app/app.go:367-372`), which also sets
  the hop mark; `internal/app/facts.go:52` reads it fresh because "the incarnation changes with a restore".
- The signer is built in `wire_identity.go:252-262` and also signs the scanners' scan and blob tokens (`ForScans`, `ForBlobs`); no non-test
  code of `internal/bastion*` or `cmd/quader-bastion` imports `registrytoken`.

### Options

| Option | For | Against |
|---|---|---|
| (a) Payload 3: both keys derived with the incarnation in the HKDF info (chosen) | a copy refuses at the MAC step, no query; a restore in place ends registry tokens of a life that no longer exists | every registry token in flight fails once after a restore; clients ask again on `401` |
| (b) The incarnation as a sealed claim compared at verify | readable reason | the same input, one compare more, a claim more |
| (c) A copy runs with a key ring of its own (documented) | no code | nothing enforces it |

### Decision block

```markdown
### Q-OCI-282 · A registry token is bound to the installation's incarnation

Status: **Decided by the development agent on 2026-12-09** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Payload 3: the MAC and the seal key are derived with `quader registry token v3`, `… seal v3` and the incarnation (chosen) | | A restored copy refuses the original's tokens at step 2 | Tokens in flight fail once after a restore |
| (b) A sealed claim compared at verify | | | One more claim for the same effect |
| (c) A copy with its own ring | | | Unenforced |

**Choice:** (a). Versions 1 and 2 are refused (Q-OCI-283, pre-alpha), which closes H-2463. Closes H-2517.
```

The signer follows `setSystemFacts`, as the hop mark does. New gap H-2883 on `backup-and-restore.md`: a copy restored from a backup accepts
the original's Quader tokens and sessions directly, since their rows came with it; binding those to the incarnation would end every token
after a restore in place, so a repair has to decide what a copy does with them.

### Tests

`internal/auth/registrytoken`: a token signed under incarnation A fails under B with the same ring; versions 1 and 2 refused; version 3 round
trip with the scan and blob lifetimes. Unit, milliseconds. The `registry` and `oci*` integration areas exercise version 3 unchanged.

## 3 · H-2518 · A signed-in caller learns which advisories a scan of any image found

### What exists [V]

`GetVulnerabilityAdvisory` (`internal/api/v1/vulnerabilities_api.go:729-768`) answers the `404` of a missing advisory only to an anonymous
caller (`c.Anonymous`); Q-VULN-281 (`vulnerability-scanning.md:8466-8481`) chose that for anonymous callers. The web reaches an advisory only
from a finding (`vulnerability-finding.html:112`, `vuln-context.ts:39`).

### Decision block

```markdown
### Q-VULN-341 · An advisory exists for a caller only where it names a finding the caller reads

Status: **Decided by the development agent on 2026-12-09** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Every caller: an advisory of which the caller reads no finding answers the `404` of a missing one, with the same statements (chosen) | | No caller learns which advisories the private images have; one rule | A typed address of an advisory without a finding of the caller's is `404` |
| (b) External users only | | | An internal user who reads no image learns the same |
| (c) As built | | | H-2518 |

**Choice:** (a). Amends Q-VULN-281 to every caller; what a caller reads decides which findings count. Closes H-2518.
```

Test: `internal/api/v1/vulnerabilities_public_test.go`, a signed-in caller who reads no finding of an `OCI` advisory gets the missing
advisory's `404`; one who reads one gets `200`. Unit, milliseconds.

## 4 · H-1052 · CI tokens and fork pipelines

### (b) No mapping admits a fork's pipeline

The owner, 2026-12-09: "Lässt ein Mapping Pipelines aus Forks zu? Nein, natürlich nicht." That is Q-CI-9's option (c), "Always deny, no
opt-in" (`ci-federation.md:3874-3900`), which the development agent had set aside for (d).

What exists [V]:

| Area | Where |
|---|---|
| The guard | `internal/ci/select.go:140-185`: a cross-project token skips a mapping without `read_only`, caps one with it to `read`; `CrossProjectSourceDenied` |
| The option | `claims/roles.go:110-125`, `check.go:318-323`, `493-494`; `grants.go:243-251`, `291-292` (`Frozen.CrossProject`); `FrozenVersion = 4` (`grants.go:260`) |
| Elsewhere | `ci/issuance.go:43`, `services.go:24`, `exchange_tx.go:268`, `351`, `358`, `journal_replay.go:590-595`, `mappings_store.go:60`, `mappings_evaluate.go:84`, `158`, `issuances.go:177`, `330`; `reason/reason.go:50`, `119`, `140`; `api/v1/ci_issuances_api.go:135`, `ci_mappings_api.go:165`, `199`, `450`, `463`; the column `ci_token_issuances.cross_project` (`00026_ci_oidc.sql:142`); the web's `mapping-editor`, `pipeline-list.ts`, `ci-model.ts`, `claim-tester.ts` |
| GitLab | profile `internal/ci/profile/table.go:10-32`: `Fork` = `project_id`, `job_project_id`, `source_project_id`; `job_project_id` is not required, and GitLab before 18.4 does not send it; the fixtures of `test/oidcstub/testdata` (GitLab 19.0.1) all carry it |
| GitHub, Forgejo | `table.go:60-78`, `128-141`: no fork claim; `event_name` is required; the spec notes `pull_request_target` (`ci-federation.md:2705-2713`): its job runs on the base's ref with the base's identity while it may check out the fork's code |
| Tests | `test/integration/ci/dryrun_test.go:224-233`, `exchange_errors_test.go:159`, `exchange_mappings_test.go:195` |

Design: the guard refuses every cross-project token before any mapping is evaluated, `400 invalid_request` with the reason
`fork_pipeline_refused` (renamed from `cross_project_source_denied`); the option `options.crossProjectSource`, the warning
`cross_project_read_only`, its comparator rule, the store default, the API member, the web toggle, `Frozen.CrossProject` (bundle version 5),
the issuance's and dry run's `crossProject` and the column go. The GitLab profile requires `job_project_id`, so a GitLab before 18.4 fails
`required_claim_missing` and no fork pipeline in the parent passes unclassified. GitHub and Forgejo refuse `event_name:
pull_request_target` with `fork_pipeline_refused` (a profile list `ForkEvents`).

```markdown
### Q-CI-9 · Default for cross-project (fork) pipelines

Status: **Decided by the owner on 2026-12-09** — option (c), replacing the development agent's choice (d).

The owner: "Lässt ein Mapping Pipelines aus Forks zu? Nein, natürlich nicht."

**Choice:** (c), the owner's. No configuration gives a fork's code a token; the per-mapping opt-in of (d) goes.

### Q-CI-109 · A GitLab token without `job_project_id` is refused

Status: **Decided by the development agent on 2026-12-09** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `job_project_id` is a required claim of the GitLab profile (chosen) | | Every token can be classified; Q-CI-9 holds on every version | GitLab before 18.4 gets no token |
| (b) A token without it counts as a fork | | Same effect | A second reading of a missing claim |
| (c) A token without it passes | | | A fork pipeline in the parent passes unclassified |

**Choice:** (a).

### Q-CI-110 · `pull_request_target` is refused on GitHub and Forgejo

Status: **Decided by the development agent on 2026-12-09** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The profile's `ForkEvents` refuse it with `fork_pipeline_refused` (chosen) | | The event that runs a fork's code under the base's identity gets no token | A maintainer's own use of the event needs another trigger |
| (b) A mapping's `event_name` condition decides | | Flexible | Every mapping must remember it; Q-CI-9 says no configuration |

**Choice:** (a).
```

Q-CI-111 records what the owner's first answer settles without a question: R-CI-005's criterion follows his words "Ein öffentliche CI ja
eine private wie ein internes Gitlab natürlich nicht": `public_issuer: false` is for a CI of the organization itself, an internal GitLab
included, and the sentence "Closed sign-up is not that criterion" goes; the default stays `true` (a wrong `false` would let an every-job
mapping reach strangers, a wrong `true` only asks for a pin), and the issuer form's hint (`web/src/locale/messages.de.xlf:14712`) says it in
his terms. Residual gaps on `ci-federation.md`: H-2884 (`workflow_run` on GitHub runs after a fork's workflow with the base's identity; not
refused, since it serves the base's own runs too); H-2885 (GitHub's setting that sends write tokens to fork pull requests of a private
repository, not observed). H-1052 loses its bullets on `read_only` and on GitLab before 18.4; its heading stays, since a service account
reading `internal` is the owner's definition.

Tests: unit in `internal/ci` and `internal/ci/claims` with the recorded fixtures (bytes): a cross-project token refused before evaluation
whatever the mappings; a token without `job_project_id`; `pull_request_target`; the option unknown. Integration `ci`: the three tests above
lose their `read_only` cases and assert the new reason, net about −0.5 s.

### (a) Is a public CI's token `internal`?

His answer classifies CI systems; R-CI-005 already does that per issuer (`public_issuer`, forced for gitlab.com). It says nothing about what a
public CI's job reads. Q-AUTHZ-268 (d), his, lists "CI tokens" among the internal subjects, without a distinction of issuers, and rejects
leaving CI tokens out (option (c) of that question). So making a public CI's token non-internal **changes his definition**, and it is the one
item for him below. The case for it: on a public CI the maintainers of a pinned namespace invite any account of the service, and that
account's pipeline reads every `internal` repository; on a private CI the accounts are the organization's.

If he says yes, P-PUB builds it after R-CI-024 P3: the exchange records the issuer's `public_issuer` in the frozen bundle (Q-CI-112, one
more bundle version), and `Subject.Internal` is false for a CI subject of a public issuer; Q-AUTHZ-268 is changed in place with his words;
the last bullet of H-1052 on public issuers goes. Tests: unit `internal/authz` (milliseconds); one step in integration `ci` (+0.5 s).

### Interlock with the R-CI-024 plan

| Package | Shares with R-CI-024 | Order |
|---|---|---|
| P-FORK | P1: `claims/grants.go`, `check.go`, `ci/mappings_store.go`, `journal_replay.go`, `reason/reason.go`; P2: `select.go`, `exchange_tx.go`, `mappings_evaluate.go`, `grants.go` (bundle) and a migration | after P1 lands, before P2. It takes bundle version 5; P2 then writes 6, and the R-CI-024 plan's "bundle v5" reads 6 |
| P-PUB | P3: `authz/visibility.go`, `auth/stage.go`, `api/edge/subject.go`, `grants.go` | after P3 and the owner's yes |
| P-EXT | P3: `api/v1/ci_mappings_api.go` | before P3; P3's lander rebases |

## 5 · Q-SIG-53 · The signing key's type

The owner, 2026-12-09: "Das hier ist OpenSource, Free 4 all, es gibt keine "Firma", aber ich hoffe natürlich dass es andere Firmen nutzen
werden. Diese können dann ggf. auch interne Zertifikate ausstellen." Q-SIG-53 (`signatures.md:4612-4629`) chose (a) and would "revisit it if
the owner's CA issues RSA only": the CAs are now any organization's, so that case is the normal one.

What exists [V]: `Chain.Check` (`internal/signing/material.go:138-163`) refuses every leaf key but ECDSA P-256 (`P256`, `167-181`); the
intermediates and the root may be of any type (`crypto/x509` builds the path). `bundle.Sign`, `npm.go` (`NPMKeyType`,
`NPMKeyID(*ecdsa.PublicKey)`), `request.go` (`NewKey`, P-256), `importkey.go`, `key/key.go`, `store/store.go` and `signingtest` are typed
`*ecdsa`. The verifier of a certificate's key in `github.com/sigstore/sigstore` v1.11.1 (the module's pin, `go.mod:37`;
`pkg/signature/algorithm_registry.go:300-330`) takes RSA PKCS#1 v1.5 at 2048, 3072 and 4096 bits with SHA-256, ECDSA P-256 with SHA-256,
P-384 with SHA-384; sigstore-go v1.4.0 loads that default (`pkg/verify/signature.go:160-205`).

```markdown
### Q-SIG-53 · The signing key is ECDSA P-256 or P-384, or RSA; npm signs with P-256 only

Status: **Decided by the development agent on 2026-12-09 after the owner's answer** — option (b), replacing (a). The owner: "Das hier ist
OpenSource, Free 4 all, es gibt keine "Firma", aber ich hoffe natürlich dass es andere Firmen nutzen werden. Diese können dann ggf. auch
interne Zertifikate ausstellen."

**Choice:** (b). An identity's key is ECDSA P-256 (SHA-256) or P-384 (SHA-384), or RSA of 2048, 3072 or 4096 bits (PKCS#1 v1.5,
SHA-256): the types sigstore's verifier takes. With a key other than P-256 the npm packages carry no registry signature and the keys
document lists no key of that identity; the identity page says so. **Rationale:** with (a) an installation whose CA issues RSA code-signing
leaves only signs nothing at all; with (b) it signs everything but npm.
```

Q-SIG-425: the certificate request's key type is chosen behind "More options", default P-256, choices P-384 and RSA 3072. Q-SIG-426: the
three RSA sizes and no others (sigstore's registry). Q-SIG-427: an import of another type is refused with the list of the accepted ones.
Q-SIG-428 spare. Q-UI-1867 to Q-UI-1869: the key type field, the identity page's npm sentence, the request page's hint. H-2886 on
`artifact-signatures.md`: with a key other than P-256 local npm packages are unsigned.

Tests: unit `internal/signing` and `internal/signing/bundle`: a bundle signed with each of P-256, P-384 and RSA-3072 verifies with
sigstore-go; `Chain.Check` takes the three and refuses Ed25519 and RSA-1024; a request per type; `NPMKeys` skips a non-P-256 identity. Keys
come from `testdata` (PEM, about 3 KiB), not from key generation, so the tests stay in milliseconds. Web unit for the field, +1 s.

## 6 · Ceph and Alertmanager

- **Signed links and the handover with his Ceph:** "Ceph-Objektgateway machen wir NICHT public!" Signed download links (R-STOR-070 to 074,
  off by default, `docs/security/download-links.md`) and a Bastion's direct reads from the store (R-BAS-070 to 079, off per registration,
  `docs/security/bastion-handover.md`) stay off on his installation, so the advice to run the gateway at 19.2.7 (commit `2bd36468e`)
  does not apply there. Recorded in [decisions.md](../decisions.md) of 2026-12-09 and removed from open.md. Nothing to build.
- **Alertmanager:** his alerts go to a Telegram channel. Nothing in Quader depends on where an alert goes. Recorded in the same entry.
  Nothing to build.

## 7 · Packages

Identifier blocks are reserved here; a package uses only its own. Highest in use on 2026-12-09 [V], the R-CI-024 plan's included: Q-STOR-643,
Q-AUTHZ-424, Q-AUTH-666, Q-REPO-502, Q-VULN-340, Q-OCI-281, Q-CI-108, Q-SIG-424, Q-UI-1864, H-2861. Held by running builders: Q-AUTHZ-425
to 427, H-2862 to H-2876.

| Package | What | Days | Files | Depends on | Identifiers | Tests, tier | Areas to run |
|---|---|---|---|---|---|---|---|
| P-EXT | H-2514 | 1 | `api/v1/technical_tokens_api.go`, `ci_mappings_api.go`; `errs/codes.go`; `openapi.yaml`; web i18n; authorization.md, ci-federation.md, visibility.md, delegated-administration.md | — | Q-AUTHZ-428 to 429, H-2879 | integration identity +0.3 s; unit api/v1 | `identity`, `ci`, `projects` |
| P-RGT | H-2517, H-2463 | 1 | `auth/registrytoken/token.go`; `app/wire_identity.go`, `app.go`; oci.md, oci-registry.md, backup-and-restore.md (spec and security) | — | Q-OCI-282 to 283, H-2883 | unit registrytoken | `registry`, `oci`, `ocilocal`, `vulnimage`, `malware` |
| P-ADV | H-2518 | 0.5 | `api/v1/vulnerabilities_api.go`, `vulnerabilities_public_test.go`; vulnerability-scanning.md (spec and security) | — | Q-VULN-341 (342 spare) | unit api/v1 | `vulnapi` |
| P-FORK | H-1052 (b) | 2 | `ci/select.go`, `exchange_tx.go`, `issuance.go`, `issuances.go`, `services.go`, `journal_replay.go`, `mappings_store.go`, `mappings_evaluate.go`; `ci/claims/roles.go`, `check.go`, `grants.go`; `ci/profile/table.go`, `profile.go`; `ci/reason/reason.go`; a migration; queries + sqlc; `api/v1/ci_issuances_api.go`, `ci_mappings_api.go`; `openapi.yaml`; `web/src/app/features/ci/*`; `test/integration/ci/*`; ci-federation.md, visibility.md, decisions.md row | R-CI-024 P1 landed; before P2 | Q-CI-109 to 111, H-2884 to 2885 | unit ci, claims; integration ci −0.5 s; web unit −0.5 s | `ci`, `postgres`, `conventions`; render of the mapping editor and the issuer form |
| P-PUB | H-1052 (a) | 1 | `ci/claims/grants.go`; `ci/exchange_tx.go`; `authz/visibility.go`; authorization.md, ci-federation.md, visibility.md | R-CI-024 P3; the owner's yes | Q-CI-112 (113 spare) | unit authz; integration ci +0.5 s | `ci`, `authz` |
| P-SIG | Q-SIG-53 | 2.5 | `signing/material.go`, `bundle/bundle.go`, `npm.go`, `npmsign/npmsign.go`, `request.go`, `importkey.go`, `key/key.go`, `store/store.go`, `signing.go`, `signingtest/signingtest.go`, `testdata`; `api/v1/signing_api.go`; `openapi.yaml`; web identity screens, i18n; signatures.md, artifact-signatures.md, manual | — | Q-SIG-425 to 428, Q-UI-1867 to 1869, H-2886 | unit signing, bundle; web +1 s | `signing`, `signatures`, `npm`; renders of the identity screens |

**Side by side (at most four builders, R-CI-024's included).** In work: P-RGT. As builders come free: P-FORK (R-CI-024's P2 has
landed, so it bases on P2 and takes bundle version 6; it lands before P3), P-EXT, P-ADV, P-SIG. P-PUB waits for P3 and the owner.

**Conflicts.** P-EXT, P-FORK and P-SIG each edit `api/openapi.yaml` in their own operations and schemas; the later lander
regenerates `internal/api/v1/gen/api.gen.go` and `web/src/app/api/generated/schema.d.ts` and the i18n files. P-EXT and P-FORK both touch
`ci_mappings_api.go` (P-EXT the write's caller check, P-FORK the option's member). P-EXT lands before R-CI-024 P3. P-RGT and
P-ADV share no file with any other package.

**Cost per CI leg [I].** Go unit about +1 s wall; web unit about +1 s; integration: `ci` 0 (−0.5 s, +0.5 s
with P-PUB), every other area 0; UI layout renders +10 to 20 s (mapping editor and issuer form, identity screens; en and de). Every e2e leg and the nightly: 0. No test depends on the number of formats.

## 8 · What goes to the owner

One item, H-1052 (a). Today a job's token from a public CI service (gitlab.com, github.com) reads every `internal` repository, as a
signed-in person does; his definition of `internal` (Q-AUTHZ-268, 2026-11-20) names CI tokens among the internal subjects. His answer of
2026-12-09 classifies CI systems, which the spec already does; it does not say what a public CI's job reads. Proposal: a token of a public CI
reads only what a mapping grants it and what is `public`; a private CI, an internal GitLab, stays internal. Reason: on gitlab.com the
maintainers of a pinned namespace invite any gitlab.com account, and its pipeline then reads everything `internal`. Yes or no.

## Not verified

- CI systems: whether GitHub sends an ID token to a fork's `pull_request` workflow of a private repository with write tokens switched on;
  Forgejo's `pull_request_target` and its claims; Bitbucket's fork pipelines; that every GitLab token from 18.4 on carries
  `job_project_id` (only fixtures of 19.0.1 were read); whether Google Workspace's SCIM `externalId` equals the login's `sub`. GitLab
  documents `email_verified` in the ID token under the `email` scope (read in its documentation, not against a server); Dex's GitHub
  connector sets `email_verified: true` for every address it passes on (read in its source), so Q-AUTH-667 behind it rests on GitHub
  showing only verified addresses as a profile's public one, which nobody checked.
- Signing: cosign's acceptance of P-384 and RSA leaves was not run; only sigstore's verifier code at the pinned version was read; where the
  chart's cert-manager certificate sets its key type.
- Code: whether a running replica sees a new incarnation without a restart (P-RGT answers it); whether an administrator can be flagged
  external.
- The owner's installation: whether a remote there holds a query in its URL (its next write would be refused).
- Every test time is an estimate from recorded neighbours.
