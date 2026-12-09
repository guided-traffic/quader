# The security gaps of 2026-12-01, H-1052 and Q-SIG-53

> **State (2026-12-09, 19:00):** P-LNK (H-2513), P-REM (H-2515, H-2519) and P-PEND (H-2516) landed with R-CI-024's P2, P-RGT
> (H-2517, H-2463) and P-FORK (H-1052 (b)) after it; their sections are gone (the spec's Q-STOR-644 to Q-STOR-647, Q-UI-1865, Q-UI-1866,
> Q-REPO-503, Q-REPO-504, Q-REPO-195, Q-AUTH-667 to Q-AUTH-669, Q-OCI-282, Q-OCI-283, Q-CI-9 and Q-CI-109 to Q-CI-111 hold them; H-2883,
> H-2884 and H-2885 are the residuals); P-EXT built (`aa8647f6a`, lands next); P-ADV in work; P-SIG and P-PUB open. Item 2 of [open.md](../open.md). The owner's order of 2026-12-09: "Die "Sieben
> Sicherheitslücken vom 2026-12-01" können jetzt bearbeitet und geschlossen werden. Arbeite alles ab (außer die ausstehenden Formate)
> was wir vorher noch erledigen sollten." Nine packages; eight start without a question, one (P-PUB) waits for the one item for the
> owner at the end of this page.

Written by the development agent's planner on 2026-12-09 against `main` at `aba2cead0`. Marks: **[V]** read in the spec or the code;
**[I]** inferred. Line numbers are those of that commit.

| Gap | Choice in one line | Package |
|---|---|---|
| H-2514 | An external caller issues no technical token or secret and writes no project-tier or delegated CI mapping | P-EXT |
| H-2518 | Every caller gets the anonymous caller's rule: an advisory exists for a caller only where it names a finding the caller reads | P-ADV |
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

## 2 · H-2518 · A signed-in caller learns which advisories a scan of any image found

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

## 3 · H-1052 (a) · Whether a public CI's token is `internal`

His answer classifies CI systems; R-CI-005 already does that per issuer (`public_issuer`, forced for gitlab.com). It says nothing about what a
public CI's job reads. Q-AUTHZ-268 (d), his, lists "CI tokens" among the internal subjects, without a distinction of issuers, and rejects
leaving CI tokens out (option (c) of that question). So making a public CI's token non-internal **changes his definition**, and it is the one
item for him below. The case for it: on a public CI the maintainers of a pinned namespace invite any account of the service, and that
account's pipeline reads every `internal` repository; on a private CI the accounts are the organization's.

If he says yes, P-PUB builds it after R-CI-024 P3: the exchange records the issuer's `public_issuer` in the frozen bundle (Q-CI-112,
bundle version 7), and `Subject.Internal` is false for a CI subject of a public issuer; Q-AUTHZ-268 is changed in place with his words;
the last bullet of H-1052 on public issuers goes. Tests: unit `internal/authz` (milliseconds); one step in integration `ci` (+0.5 s).

### Interlock with the R-CI-024 plan

| Package | Shares with R-CI-024 | Order |
|---|---|---|
| P-PUB | P3: `authz/visibility.go`, `auth/stage.go`, `api/edge/subject.go`, `grants.go` | after P3 and the owner's yes |
| P-EXT | P3: `api/v1/ci_mappings_api.go` | before P3; P3's lander rebases |

## 4 · Q-SIG-53 · The signing key's type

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

## 5 · Ceph and Alertmanager

- **Signed links and the handover with his Ceph:** "Ceph-Objektgateway machen wir NICHT public!" Signed download links (R-STOR-070 to 074,
  off by default, `docs/security/download-links.md`) and a Bastion's direct reads from the store (R-BAS-070 to 079, off per registration,
  `docs/security/bastion-handover.md`) stay off on his installation, so the advice to run the gateway at 19.2.7 (commit `2bd36468e`)
  does not apply there. Recorded in [decisions.md](../decisions.md) of 2026-12-09 and removed from open.md. Nothing to build.
- **Alertmanager:** his alerts go to a Telegram channel. Nothing in Quader depends on where an alert goes. Recorded in the same entry.
  Nothing to build.

## 6 · Packages

Identifier blocks are reserved here; a package uses only its own. Highest in use on 2026-12-09 [V], the R-CI-024 plan's included: Q-STOR-643,
Q-AUTHZ-424, Q-AUTH-666, Q-REPO-502, Q-VULN-340, Q-OCI-281, Q-CI-108, Q-SIG-424, Q-UI-1864, H-2861. Held by running builders: Q-AUTHZ-425
to 427, H-2862 to H-2876.

| Package | What | Days | Files | Depends on | Identifiers | Tests, tier | Areas to run |
|---|---|---|---|---|---|---|---|
| P-EXT | H-2514 | 1 | `api/v1/technical_tokens_api.go`, `ci_mappings_api.go`; `errs/codes.go`; `openapi.yaml`; web i18n; authorization.md, ci-federation.md, visibility.md, delegated-administration.md | — | Q-AUTHZ-428 to 429, H-2879 | integration identity +0.3 s; unit api/v1 | `identity`, `ci`, `projects` |
| P-ADV | H-2518 | 0.5 | `api/v1/vulnerabilities_api.go`, `vulnerabilities_public_test.go`; vulnerability-scanning.md (spec and security) | — | Q-VULN-341 (342 spare) | unit api/v1 | `vulnapi` |
| P-PUB | H-1052 (a) | 1 | `ci/claims/grants.go`; `ci/exchange_tx.go`; `authz/visibility.go`; authorization.md, ci-federation.md, visibility.md | R-CI-024 P3; the owner's yes | Q-CI-112 (113 spare) | unit authz; integration ci +0.5 s | `ci`, `authz` |
| P-SIG | Q-SIG-53 | 2.5 | `signing/material.go`, `bundle/bundle.go`, `npm.go`, `npmsign/npmsign.go`, `request.go`, `importkey.go`, `key/key.go`, `store/store.go`, `signing.go`, `signingtest/signingtest.go`, `testdata`; `api/v1/signing_api.go`; `openapi.yaml`; web identity screens, i18n; signatures.md, artifact-signatures.md, manual | — | Q-SIG-425 to 428, Q-UI-1867 to 1869, H-2886 | unit signing, bundle; web +1 s | `signing`, `signatures`, `npm`; renders of the identity screens |

**Side by side (at most four builders, R-CI-024's included).** P-EXT built, P-ADV in work. As builders come free: P-SIG, and R-CI-024's
P3 on top of P-EXT. P-PUB waits for P3 and the owner.

**Conflicts.** P-EXT and P-SIG each edit `api/openapi.yaml` in their own operations and schemas; the later lander regenerates
`internal/api/v1/gen/api.gen.go`, `web/src/app/api/generated/schema.d.ts` and the i18n files. P-EXT lands before R-CI-024 P3, which
rebases on its caller check in `ci_mappings_api.go`. P-ADV shares no file with any other package.

**Cost per CI leg [I].** Go unit about +1 s wall; web unit about +1 s; integration: `ci` 0 (−0.5 s, +0.5 s
with P-PUB), every other area 0; UI layout renders +10 to 20 s (mapping editor and issuer form, identity screens; en and de). Every e2e leg and the nightly: 0. No test depends on the number of formats.

## 7 · What goes to the owner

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
- Code: whether an administrator can be flagged external. (A running replica reads the incarnation only at start-up, which a restore
  into an empty database with no replica running makes safe: Q-OCI-282.)
- The owner's installation: whether a remote there holds a query in its URL (its next write would be refused).
- Every test time is an estimate from recorded neighbours.
