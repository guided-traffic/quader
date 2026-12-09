# R-CI-024 · Grants derived from the job's subject

> **State (2026-12-09, 20:30):** P3 in work on top of this landing (P-EXT's caller check and F-LOAD's claim of a `jti` below it). P1 landed (`1db301b3e`) and P2 (the exchange resolves and freezes the derived grants, bundle v5,
> migration 00221); their package rows are gone. P-FORK of the [security gaps plan](security-gaps-plan.md) landed after P2 (bundle
> version 6, migration 00222): no fork pipeline gets a token, and the read caps went with the fork opt-in, their only source;
> `DerivedReadOnly` (Q-CI-100) is checked on its own in `authz/ci_scope.go` and stays. P3 takes P2's open points: a bound on a mapping's `service_accounts` (OpenAPI `maxItems` and a save
> rule, 64), the issuance record's derived principals and ignored names and the dry run's claim groups in the API, a plain "bound" flag
> in the project's view of a record in place of the triggering user, an issuer update refusing the switch to public while a mapping
> holds `groups_from_claim` (the exchange fails closed on it since P2), the claim groups in the issuance's `groups` marked as from the
> claim; and it extends `test/integration/ci/derived_exchange_test.go` instead of adding a parallel test. P3 builds on P-LNK's small edits
> of `app/m1_convert.go`, `api/edge/subject.go` and `authz/authz.go` (a link carries its creator). Item 6.2 of the [format readiness plan](format-readiness-plan.md#step-6--the-global-work-still-open-planned-beside-steps-2-to-5);
> gate G6 closes with P3. P3 next, P4 beside it. No question for the owner: every candidate is answered by
> the spec or [rules.md](../rules.md#5--decisions-and-the-owners-answers) (table at the end).

Written by the development agent's planner on 2026-12-09 against `main` at `7820ebd0f`. Marks: **[V]** read in the spec or the code;
**[I]** inferred. Line numbers are those of that commit.

## The token's permission after R-CI-024

`⋃ over contributions c: ((policy ∪ group ∪ frozen inline ∪ service accounts ∪ claim groups, capped) ∩ caps ∩ scope) ∧ (c.user = nil ∨ user allows)`

- `triggering_user` only narrows, per contribution. The pseudocode of R-AUTHZ-015 (`authorization.md:1684-1709`) applies it to the
  whole subject after levels; that contradicts the per-tier independence of Q-CI-47 and lets internal reads pass the bound. P3
  rewrites it per contribution.
- **Derived grants write only where the mapping could write (decision G2).** At the exchange a mapping that fails the write rules
  (R-CI-010/011, `claims/check.go:370-409`) gets `DerivedReadOnly`: its service-account and claim-group grants are capped to read.
  The spec asks for this decision at `ci-federation.md:2617`. The alternative G1 (count the accounts' live actions and every group
  an `allowed` glob matches at save) needs a guard on every account policy, group create and rename against every mapping's globs.

## 1 · What is specified

| Kind | Spec | Decided [V] | Open, decided by this plan |
|---|---|---|---|
| `triggering_user` | `ci-federation.md:2647-2658`, `1530-1534`, `767`, `2331-2338`; `authorization.md:100-107`, `175`, `520-526`, `1562-1601`, `1684-1709`, `1797`, `3385` | `{login_provider, if_unknown}`; lookup by (provider issuer, actor-ID claim: GitLab `user_id`, GitHub `actor_id`); provider issuer ≠ CI issuer → 422 `login_provider_issuer_mismatch`; intersected with the user's rights at use time; `deny` fails the exchange when no user or no actor-ID claim; `mapping_only` skips the bound; immutable ID, never the login; no act-as; public reads not bound (R-AUTHZ-035 rule 3); removing the bound is not a narrowing | the pseudocode per contribution; the user side is the user's full decision; an inactive user; the tiers; "fails the exchange" in a project tier (Q-CI-47); default of `if_unknown` |
| `service_accounts` | `2627-2630`, `2331-2333`; `authorization.md:175`, `1562-1601` | union with R-CI-013; the named accounts' live grants; a subset is a pure removal | reference form and storage; tiers; disabled or deleted account; the account's admin role; write rules |
| `groups_from_claim` | `2631-2646`; R-CI-014 `1566`, `1581`, `1586-1587`, `1616-1619`, `1646-1647`; `2335` | `{claim, template, allowed}`; the template runs once per array element with `value`; a string is never split; other types or a missing claim are render errors; `allowed` is required; only existing groups that match `allowed` count, the rest is ignored and listed; public issuer → 422 `claim_groups_on_public_issuer` | write rules (G2); the template's output context; glob anchoring; element bounds; tiers; the issuance column (the schema at `2147-2290` has none) |

## 2 · What exists [V]

| Area | Where | State |
|---|---|---|
| Grant model | `internal/ci/claims/grants.go:108-119` | `Spec{Policies, Groups, Inline}` |
| API refusal | `internal/api/v1/ci_delegations_api_test.go:37-46`; `api/openapi.yaml:33369-33376` (`CiGrants` closed) | the three members answer 400. `ciMappingIn` (`ci_mappings_api.go:41-64`) embeds `claims.Spec`: new fields would pass at once, so P1 keeps a guard |
| Frozen bundle | `grants.go:260` (`FrozenVersion = 4`), `273-330`, `Frozen.Check` `374-416` | groups by ID, rules per tier |
| Template | `claims/template.go:17-27` (contexts), `457-483` (`value` refuses array and object), `522-537` (slug) | no `value` source, no groups context |
| Save rules | `claims/check.go:109-134`, `198-220`, `370-409`, `462-497`; every-job `139-179` | write rules count the actions of policies and listed groups |
| Name resolution | `ci/mappings_bind.go:75-165`, `mappings_store.go:29-72` | groups by name → ID, stored by ID |
| Comparator | `ci/journal_replay.go:571-613`; `mappings_write.go:418-428` | subsets of policies and groups, inline narrowing |
| Exchange | `ci/exchange_tx.go:88-131`, mint `256-318`, record `334-371`; `ci/select.go:115-185`; `ci/exchange_scope.go:49` | the issuance stores `actor_id` and `actor_login` |
| Actor ID per profile | `ci/profile/table.go:17` (GitLab `user_id`), `:65` (GitHub `actor_id`), `:135` (Forgejo `actor_id`) | present |
| Login identity | migration `00008_login.sql:15-25` (`UNIQUE (issuer, subject)`); `auth/oidc/service.go:212`, `provider.go:41,56` | latest migration 00220 |
| Use-time identity | `auth/stage.go:429-452`, `535-565`; `auth/standing.go`; `app/m1_convert.go:90-93`; `api/edge/subject.go:44-81` | groups and the external flag for the credential's own principal only |
| Evaluator | `authz/ci.go`; `authz/decide.go:336-363` (`accountGrantOf`), `379-436`; `visibility.go:70`; `ownership.go:257`; `errors.go:27-28`; `ci_scope.go:46-101` | no bound, no derived principals |
| UI | `web/src/app/features/ci/mapping-editor.html:188-320` | grants card: policies, groups (system tier), inline |
| Docs | `docs/developer/ci-federation.md:17` ("not built"); `:35` says FrozenVersion 3, the code says 4 | |

## 3 · Design

### 3.1 Tiers (Q-CI-99)

| Kind | system | every-job | project | delegation |
|---|---|---|---|---|
| `triggering_user` | yes | no | yes | yes |
| `service_accounts` | yes | no | no | no |
| `groups_from_claim` | yes | no | no | no |

Adding kinds only in the system tier: groups are refused in projects already, delegations are inline only. None in every-job: it
means "every valid job reads" (R-CI-039). A refusal is one new 422 reason, `derived_grant_not_allowed_in_tier`, at the member.

### 3.2 Write rules: G2 (Q-CI-100)

At the exchange `derivedWritable` is computed from the current mapping and issuer with `checkWriteRules` and `checkProtection` as
if the mapping wrote; `DerivedReadOnly` is frozen per contribution and the evaluator caps account and claim-group grants to read.
The save warns `derived_grants_read_only`; the nine warning codes of `ci-federation.md:1286-1327` become ten. `triggering_user` adds
no grant, so the write rules ignore it.

### 3.3 `triggering_user`

- **Model:** `{loginProvider: <config key>, ifUnknown: "deny" | "mapping_only"}` in `ci_mappings.grants`, default `deny` (Q-CI-103).
  The save checks the provider exists (`unknown_login_provider`) and its issuer equals the CI issuer (`login_provider_issuer_mismatch`).
- **Exchange** (in `inTx`, after selection and the jti): the actor-ID claim from the profile, then `user_identity` by (the
  provider's current issuer, actor ID). Provider gone or its issuer changed → the tier fails whatever `if_unknown` says. No actor
  ID or no user with `deny`: a system-tier mapping fails the exchange (`no_matching_mapping`, detail `triggering_user_unknown`); a
  project or delegation tier is dropped like a render failure, no fall-through (Q-CI-105; the text at `2655` is amended to match
  Q-CI-47). No user with `mapping_only`: unbound. A found user who is not active is refused whatever `if_unknown` says (detail
  `triggering_user_inactive`): otherwise disabling a user would widen to the mapping's grant. The bundle freezes the user ID only.
- **Use time:** the stage resolves the user's status, groups and external flag from the principal cache (`Result.CIDerived` →
  `Principal` → `Subject.CIDerived`, renewed by `JobStanding` and `Reauthenticate`). Per contribution:
  `c.allows = c.gives(a) ∧ (c.user == nil ∨ userAllows(a))` (Q-AUTHZ-421). `userAllows` is the user's full decision (grants,
  project roles, capabilities, levels, external flag, same endpoint and Bastion), no scope and no CI part, memoised per request
  (Q-AUTHZ-422); safe because it is only ever intersected. A disabled or deleted user: the bound allows nothing.
- **Levels** (Q-AUTHZ-423): public reads are never bound; the token is internal if at least one live contribution is unbound or
  bound to an active internal user.
- **Read shape, ownership, explanation** (Q-AUTHZ-424): a bound contribution never takes the fast paths of `ciReadShape`,
  `ciActsEverywhere` or `ciReadsByPath`; `ciWriteOf` counts only contributions whose bound admits the action; the user is never an
  owner identity; reason `deny.triggering-user` (new in `authz/errors.go`), the user named to instance administrators only.
- **Exchange scope:** no user term; `Held` and `PolicyItems` stay a ceiling, the bound applies live (Q-CI-108).
- **Reach [I]:** only where the CI issuer is also a login issuer, in practice GitLab; GitHub's and Forgejo's CI issuers are no
  human login issuer. The docs say so.

### 3.4 `service_accounts`

The API takes `sa:` references without the prefix (`deploy-bot`, `web/publisher`), stored by principal ID; an unknown account is
refused (`unknown_service_account`, Q-CI-101). The exchange freezes the IDs per contribution. At use time the stage resolves each
account's status and groups; the grants are `principalGrants` over the account and its groups plus `accountGrantOf` for repository
accounts, never roles, capabilities or manage (an admin account gives no capability), under the contribution's caps and
`DerivedReadOnly`. A disabled or deleted account gives nothing. The account IDs join `ciIdentities` for ownership continuity [I].

### 3.5 `groups_from_claim`

- **Model** (Q-CI-102): `{claim, template, allowed[]}`, `allowed` required; each glob has at least one literal character
  (`claim_groups_allowed_unanchored`); public issuer → `claim_groups_on_public_issuer`; the `unguarded_template_claim` warning
  covers the claim.
- **Template:** a new `value` source and a groups context row in R-CI-014: no glob escaping; output that misses the R-AUTH-018
  group-name pattern is ignored and listed. More than 256 elements is a render error (GitLab caps at 200).
- **Exchange:** render each element, compare literally with the `allowed` globs, one `CiGroupsByName` query in the transaction,
  freeze the IDs (at most 64 per contribution), record the ignored names (at most 100 plus a count) with a reason each:
  `not_allowed`, `no_such_group`, `invalid_name`.
- **Use time:** `principalGrants` over the frozen IDs, live, under caps and `DerivedReadOnly`.

### 3.6 Bundle, comparator, API, audit, UI, docs

| Item | Change |
|---|---|
| Bundle | `FrozenVersion = 5`; `FrozenMapping` gains `TriggeringUser *ID`, `ServiceAccounts []ID`, `ClaimGroups []ID`, `DerivedReadOnly`; `Frozen.Check` holds the tier table; H-427's rolling-update caveat applies (Q-CI-106) |
| Comparator | accounts a subset, claim groups unchanged or removed, the bound unchanged both ways; adding an account or claim groups widens, adding or removing the bound ends the old grants (Q-CI-104) |
| Migration | number at landing (00221 today): `ci_token_issuances.claim_groups_ignored jsonb NULL`; `ci_mappings` unchanged (jsonb) |
| API | `CiGrants` gains the three members; the issuance gains `derived {triggeringUserId?, serviceAccounts, claimGroups, claimGroupsIgnored}`; the project view omits the user and the ignored names (Q-CI-52, Q-CI-107) |
| Dry run | renders claim groups and shows which exist (admin callers, system tier); resolves neither the user nor accounts, as Q-CI-36 (Q-CI-108) |
| Audit | `ci.exchange.succeeded` gains the bound flag, account IDs, claim-group IDs and the ignored count; a failure the detail `triggering_user_unknown`, `triggering_user_inactive` or `login_provider_gone` |
| UI | plain path unchanged; a closed disclosure "Grants that follow the job's subject" (open when a member is set): the bound (toggle, provider select offering matching issuers only, "if no user is found": Refuse (default) or Use the mapping's grants), accounts and claim groups (system tier; claim groups hidden on public issuers with a note, the template default as a value); claim tester rows, issuance detail, list marker, CI view note, en/de |
| Docs | R-CI-024 → Built with its Q-blocks; R-CI-014's groups row; the warnings count; R-AUTHZ-015's pseudocode per contribution; H headings and rows in "What a CI token can do"; developer page (line 17, line 35 → 5); manual `use/ci-pipelines.md` |

## 4 · Security

| Case | What an attacker gets | Configuration that makes it real | What holds |
|---|---|---|---|
| Controls a CI job, bound set | only fewer rights; the job may be attributed to someone else: a schedule's owner, a trigger token's owner, the maintainer who runs a fork MR pipeline, whoever plays a manual job, possibly a retrier [I] | the bound as the only write protection on unprotected refs (`allowUnprotectedRefs`) | R-CI-011 needs protected refs for writes; fork caps (R-CI-012). Residual: **H-2859** |
| Controls a CI job, accounts | the accounts' live grants | a broad system match naming a powerful account | G2 caps to read unless pinned and protected; no roles or capabilities |
| Controls a CI job, claim groups | the groups of the attributed user | unpinned or unprotected mapping | G2 caps to read; writes need a protected ref |
| Controls claim values (membership at the CI system) | joins or creates a CI-side group that renders into an allowed, existing Quader group; slug collisions (`a/b` and `a-b`); guest memberships [I] | a private issuer where users create top-level groups; broad `allowed`; no reserved prefix | the group must exist in Quader; anchored `allowed`; refused on public issuers; literal compare. Residual: **H-2858** |
| Can `groups_from_claim` name any group? | **No**: only existing groups inside the administrator's `allowed` namespace | `allowed` covering groups the issuer should not drive | docs: a reserved prefix per issuer |
| Is the bound only a narrowing? | **Yes, by construction**: an AND per contribution; the internal flag can only turn off; the user is never an owner; scope has no user term | | unit test: an admin user and mapping X give exactly X |
| `mapping_only` | jobs of unknown or deleted users get the mapping's grant; deleting an account widens | the administrator chooses `mapping_only` | default `deny`; inactive users refused. Residual: **H-2860** |
| Forged actor ID | not possible: a signed claim, the CI issuer equals the login issuer | | issuer equality |

**Frozen at the exchange vs live:** the user, account and claim-group IDs are frozen. The user's rights, groups and status and the
accounts' status and grants are live: a loss narrows within the revocation bound, a gain counts only up to the mapping's grant,
disabled or deleted gives nothing. A CI-side membership change waits for the next exchange (TTL 15 min by default, at most 1 h); a
renamed group keeps its ID until the token expires [I]. A mapping edit that does not widen ends the contribution (R-CI-017).

Residuals without an H heading: live account widening (as R-CI-017); the rolling update to bundle v5 (H-427); dormancy (R-AUTH-021)
disables pipeline-only users after 90 days, so their bound jobs fail (manual; the issuance record shows it); a missing
`groups_direct` claim (feature flag off, more than 200 groups) is a render error, the `unguarded_template_claim` warning asks for a
`present: true` guard.

## 5 · Tests

Data: one existing tiny format fixture, two users with identity rows inserted by SQL, two groups. Nothing grows with the formats.

| Tier | What | Time [I] |
|---|---|---|
| unit `claims` | decode of the three members; issuer mismatch, public issuer, unanchored glob, tier refusals, `derived_grants_read_only`; `value`: `["a","b"]` → 2 names, `"a,b"` → `a-b`, a number → error, > 256 → error; bundle v5 round trip and `Check`; comparator | < 1 s |
| unit `ci` | derived resolution with fakes: unknown user with `deny` fails in the system tier and drops in a project tier; `mapping_only` unbound; inactive user refused; provider gone; the `allowed` filter; the ignored list's bounds; `DerivedReadOnly` | ≈ 1 s |
| unit `authz` | the bound per contribution; mixed tiers; a public read not bound; the internal flag; read shape; ownership; `deny.triggering-user`; account grants with repository accounts; an admin account gives no capability; the G2 cap; disabled user or account | 1–2 s |
| unit `auth`, `api/v1` | stage and standing resolve the derived principals; `TestR_CI_024_TheDerivedGrantKindsAreRefusedUntilBuilt` replaced by acceptance and the 422s | < 1 s |
| web unit | the disclosure, the provider filter, hidden on public issuers and project tiers, i18n | ≈ 2 s |
| integration `ci` (shard d) | `TestR_CI_024_ATriggeringUserBoundsWhatTheJobPublishes` (a testenv option for a login provider whose issuer is the issuer double's, `testenv/signin.go`): without deploy 403, with deploy 201, unknown `no_matching_mapping`, disabled mid-token 403 | 7–9 s |
| integration `ci` | `TestR_CI_024_ClaimGroupsAndServiceAccountsAddLiveGrants`: claim `["a","admins","b"]`, the record lists the ignored names, an account's read, an unpinned mapping caps a deploy to read | ≈ 5 s |

Per CI leg [I]: Go unit ≈ +1 s wall, web unit +2 s, integration shard d +12 to 15 s, shards a to c 0, UI layout +15 to 25 s (two or
three screens, en and de), every e2e leg and the nightly 0.

## 6 · Packages, in landing order

Identifier blocks are reserved here; a package uses only its own.

| # | Package | Days | Files | Marks "Built" | Identifiers | Gate, integration areas |
|---|---|---|---|---|---|---|
| P3 | stage, evaluator, the refusal lifted, OpenAPI, integration tests, docs | 3 | `auth/stage.go`, `standing.go`; `app/m1_convert.go`; `api/edge/subject.go`; `authz/authz.go`, `ci.go`, `decide.go`, `visibility.go`, `ownership.go`, `explain_service.go`, `errors.go`, `jobsubject.go`; `api/v1/ci_mappings_api.go`, `openapi.yaml`; `test/integration/ci/derived_test.go`, `testenv/signin.go`; spec, security and developer pages | R-CI-024 (`2607-2666`), `767`, `1534`, `2331-2338`; `authorization.md` `100-107`, `175`, `520-526`, `1562-1601`, `1684-1709`, `1797`, `3385` | Q-AUTHZ-421 to Q-AUTHZ-424, Q-AUTH-666, H-2858 to H-2860 | `ci`, `authz`, `login`, `apikey`, `conventions` |
| P4 | screens and manual, built beside P3 against its OpenAPI, landed after it | 2 | `web/src/app/features/ci/mapping-editor.{html,ts}`, `claim-tester.ts`, `issuance-list.ts`, the issuance detail, `ci-view.ts`, `ci-model.ts`; `web/src/app/api/ci-api.ts`; i18n; `docs/manual/use/ci-pipelines.md` | — | Q-UI-1862 to Q-UI-1864 | `make web-test`, `make web-i18n`, renders en/de of the CI screens |

Highest identifiers in use on 2026-12-09 [V]: Q-CI-98, Q-AUTHZ-420, Q-AUTH-665, Q-UI-1861, H-2857. H-2861 is a spare. No ADR.

## 7 · Questions for the owner: none

| Candidate | Answered by |
|---|---|
| G1 or G2 | [rules.md §5](../rules.md#5--decisions-and-the-owners-answers): the development agent decides; the spec asks for "a decision" (`2617`) |
| tiers, `if_unknown`'s default, an inactive user, a project tier's failure | §5, bounded by Q-CI-47 and R-CI-009 step 6 |
| GitHub's and Forgejo's reach | the spec decided issuer equality (`2652-2654`); a link through connected accounts would be a new feature |
| whether to build it | the owner's order of 2026-12-07 ([rules.md](../rules.md), "Open items are started, not listed") and gate G6 |

## Not verified

- CI systems: GitLab's `user_id` for schedules, triggers, manual jobs and retries; whether `groups_direct` holds guest or
  minimal-access memberships; GitHub's re-run actor; Forgejo's login issuer; R-CI-005's criterion on group creation on private
  issuers.
- Code: whether a query for `user_identity` by (issuer, subject) exists; the repository-level service-account reference; whether
  deleting a user soft-deletes the principal; stored mappings when a login provider is removed; `stage.go` beyond `accept`,
  `groups` and `external`; `explain_service.go` and `ci_scope.go` inside; `CiMappingsOfPolicy`; the web components beyond
  `mapping-editor.html`.
- Every test time is an estimate from recorded neighbours.
