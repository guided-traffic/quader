# The security gaps of 2026-12-01 and H-1052

> **State (2026-12-09, 21:30):** P-LNK (H-2513), P-REM (H-2515, H-2519) and P-PEND (H-2516) landed with R-CI-024's P2, P-RGT
> (H-2517, H-2463), P-FORK (H-1052 (b)), P-EXT (H-2514), P-ADV (H-2518) and P-SIG (Q-SIG-53) after it; their sections are gone (the spec's Q-STOR-644 to Q-STOR-647,
> Q-UI-1865, Q-UI-1866, Q-REPO-503, Q-REPO-504, Q-REPO-195, Q-AUTH-667 to Q-AUTH-669, Q-OCI-282, Q-OCI-283, Q-CI-9, Q-CI-109 to
> Q-CI-111, Q-AUTHZ-428, Q-AUTHZ-429, Q-VULN-341, Q-VULN-342, Q-SIG-425 to Q-SIG-428 and Q-UI-1867 to Q-UI-1869 hold them;
> H-2879, H-2883, H-2884, H-2885 and H-2886 are the residuals); P-PUB waits for the owner (R-CI-024's P3 landed). Item 2 of [open.md](../open.md). The owner's order of 2026-12-09: "Die "Sieben
> Sicherheitslücken vom 2026-12-01" können jetzt bearbeitet und geschlossen werden. Arbeite alles ab (außer die ausstehenden Formate)
> was wir vorher noch erledigen sollten." Nine packages; eight start without a question, one (P-PUB) waits for the one item for the
> owner at the end of this page.

Written by the development agent's planner on 2026-12-09 against `main` at `aba2cead0`. Marks: **[V]** read in the spec or the code;
**[I]** inferred. Line numbers are those of that commit.

| Gap | Choice in one line | Package |
|---|---|---|
| H-1052 (a) | A public CI's token is no longer `internal` only if the owner says yes: it changes his definition of Q-AUTHZ-268 | P-PUB |
| Ceph, Alertmanager | Nothing to build; recorded in [decisions.md](../decisions.md) | — |

## 1 · H-1052 (a) · Whether a public CI's token is `internal`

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

## 2 · Ceph and Alertmanager

- **Signed links and the handover with his Ceph:** "Ceph-Objektgateway machen wir NICHT public!" Signed download links (R-STOR-070 to 074,
  off by default, `docs/security/download-links.md`) and a Bastion's direct reads from the store (R-BAS-070 to 079, off per registration,
  `docs/security/bastion-handover.md`) stay off on his installation, so the advice to run the gateway at 19.2.7 (commit `2bd36468e`)
  does not apply there. Recorded in [decisions.md](../decisions.md) of 2026-12-09 and removed from open.md. Nothing to build.
- **Alertmanager:** his alerts go to a Telegram channel. Nothing in Quader depends on where an alert goes. Recorded in the same entry.
  Nothing to build.

## 3 · Packages

Identifier blocks are reserved here; a package uses only its own. Highest in use on 2026-12-09 [V], the R-CI-024 plan's included: Q-STOR-643,
Q-AUTHZ-424, Q-AUTH-666, Q-REPO-502, Q-VULN-340, Q-OCI-281, Q-CI-108, Q-SIG-424, Q-UI-1864, H-2861. Held by running builders: Q-AUTHZ-425
to 427, H-2862 to H-2876.

| Package | What | Days | Files | Depends on | Identifiers | Tests, tier | Areas to run |
|---|---|---|---|---|---|---|---|
| P-PUB | H-1052 (a) | 1 | `ci/claims/grants.go`; `ci/exchange_tx.go`; `authz/visibility.go`; authorization.md, ci-federation.md, visibility.md | R-CI-024 P3; the owner's yes | Q-CI-112 (113 spare) | unit authz; integration ci +0.5 s | `ci`, `authz` |

**Side by side (at most four builders, R-CI-024's included).** P-PUB waits for the owner; R-CI-024's P3 landed.

**Cost per CI leg [I].** Go unit about +1 s wall; web unit about +1 s; integration: `ci` 0 (−0.5 s, +0.5 s
with P-PUB), every other area 0. Every e2e leg and the nightly: 0. No test depends on the number of formats.

## 4 · What goes to the owner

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
- The owner's installation: whether a remote there holds a query in its URL (its next write would be refused).
- Every test time is an estimate from recorded neighbours.
