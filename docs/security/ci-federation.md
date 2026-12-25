# CI federation: issuers, signing keys and mappings

Status: the issuer record, its read-only configuration form and the signing-key store (work package W1 of
[ci-federation.md](../developer/ci-federation.md)), the identity mappings with their save-time rules (work package W3), the token exchange (work
package W4) and the use time of a CI token (work package W5) are built; the other CI systems and the rule for writes where a CI system
asserts no protection (R-CI-031 to R-CI-034) are built by package P1, the read of every job of an issuer (R-CI-039) by package P7, the
grants derived from the job's subject (R-CI-024) on 2026-12-09. Their gaps are H-2572 to H-2574 and H-2858 to H-2860 below. This page answers three questions: what does Quader trust when it
trusts a CI issuer, and what can reach or change that trust; what an anonymous caller of the exchange can cause; and what decides what a
verified job receives.

## What trust in an issuer means

A token is checked the same way for every CI system; what differs is which claims Quader reads as what, the profile of the issuer's kind
or recipe ([R-CI-031](../spec/ci-federation.md#r-ci-031--provider-profiles-and-the-normalised-job-identity),
[internal/ci/profile](../../internal/ci/profile/table.go)). The profile decides what a write has to pin. A pin is compared exactly: a
condition with `ignoreCase` counts as none, so a branch that differs from the pinned one by case only gets nothing
([Q-CI-850](../spec/ci-federation.md#q-ci-850--a-leaf-that-ignores-case-pins-nothing)):

| CI system | The token vouches for | A write pins |
|---|---|---|
| GitLab, GitHub, Forgejo | the repository, the ref and whether the provider protects it (`ref_protected`) | `ref_protected = true` (R-CI-011) |
| Bitbucket, CircleCI, Buildkite, Jenkins | the repository and the branch, not their protection | the repository ID and the exact branch (R-CI-032, H-2572) |
| Azure DevOps via Entra, Kubernetes service accounts | an identity (a service principal, a namespace and service account), no repository or branch | the identity's IDs (R-CI-032, H-2573) |
| a generic issuer without a recipe that names no repository and ref claim | neither | no write can be saved (`unconfirmed_write_unpinned`) |

A CI system's own job token (`CI_JOB_TOKEN`, `GITHUB_TOKEN`, `System.AccessToken`) is never accepted
([Q-CI-71](../spec/ci-federation.md#q-ci-71--a-pipeline-signs-in-with-its-jobs-oidc-id-token-only)): it has no audience, so any service a job
hands it to could replay it. Bitbucket's workspace audience may stand beside Quader's in `aud`, never alone
([Q-CI-78](../spec/ci-federation.md#q-ci-78--bitbuckets-workspace-audience-is-tolerated-never-accepted-alone)).

A CI issuer ([R-CI-001](../spec/ci-federation.md)) is a name, an issuer URL and the keys that URL publishes. Quader accepts a token as
that issuer's when the `iss` claim equals the stored URL byte for byte and the signature verifies with one of the stored keys. Nothing
else makes a token trusted: the audience, the algorithm list and the claims are checks on top of that
([R-CI-004](../spec/ci-federation.md)). Whoever controls the issuer's key set, an administrator of the CI system or whoever takes over its domain
or its TLS, can sign for it; the specification keeps that case as
[H-24](../spec/ci-federation.md#h-24--trust-in-the-ci-system-and-its-signing-key).

| Who | What they can do with an issuer | Where it is enforced |
|---|---|---|
| a system administrator (`ci:write`, recent authentication) | create, replace and delete issuers; force a key refresh | the operation declarations; [issuers_write.go](../../internal/ci/issuers_write.go) |
| an auditor or security administrator (`ci:read`) | read issuers and their key status | the declarations |
| an Owner of a project | list the issuers read-only: name, kind, recipe, issuer URL, public flag, pin claims and role claims | [ci_project_api.go](../../internal/api/v1/ci_project_api.go) (`requireProject`) |
| `quader migrate` | create, replace and disable the issuers of `ci.issuers` (source `configuration`) | [issuers_declared.go](../../internal/ci/issuers_declared.go) |
| a CI token | nothing: the management API refuses it ([Q-CI-18](../spec/ci-federation.md)) | `ciGate` |

An issuer with source `configuration` cannot be changed or deleted through the API (409 `issuer_managed_by_configuration`) and is
deleted only after it was removed from the configuration. That keeps a GitOps repository the one author of such an issuer; no replica
writes it, so replicas of two releases never overwrite each other. The values file is its source of truth also after a restore (the
owner, 2026-11-30: "Values Datei rules them all!",
[Q-AUTHZ-235](../spec/authorization.md#q-authz-235--the-values-file-rules-what-it-declares-quader-migrate-applies-it-over-whatever-a-restore-left)):
a declared issuer is revoked in the values (removed, or `enabled: false`), a restore runs with the values in force, and an older values
file brings back what it declares; the journal's replayed disable holds only until the next `quader migrate`
(`TestR_CI_001_DeclaredIssuersAreReadOnlyAndFollowTheConfiguration`). A declared name keeps its issuer URL and its kind: `quader migrate`
stops on an entry that changes either, naming both values, so the pins, the package owners and the mappings of the name never move to
another GitLab instance under the same issuer ID ([Q-CI-48](../spec/ci-federation.md#q-ci-48--a-declared-issuers-issuer-url-and-kind-never-change-under-its-name)).

Two settings carry trust that other state was derived from, and a write that moves them moves that state in its transaction
([Q-CI-50](../spec/ci-federation.md#q-ci-50--an-issuer-change-that-moves-trust-resets-the-keys-or-is-refused),
[issuers_trust.go](../../internal/ci/issuers_trust.go)): a changed `jwks_uri` or `discovery_url` replaces the stored key set with the
fail-closed placeholder, so no key of the old location validates a token after the commit, and the new location is fetched after it;
switching `public_issuer` on, or removing a claim from `pin_claims`, is refused with `409 mappings_unpinned` while a mapping of the issuer
would fail the pin rule of a save under the new settings, and the answer names those mappings.

The rules that keep a bad issuer out are the pure ones of [issuers_validate.go](../../internal/ci/issuers_validate.go): an https issuer
URL without credentials, no `none` and no HMAC algorithm (RFC 8725), pin claims limited to the immutable ID claims, a public issuer
URL (`gitlab.com`) that cannot be declared private, the closed `kind` enum, and `ca_bundle_ref` limited to `file:<absolute path>` or a
variable named `QUADER_CIC_<NAME>`, so that no variable of Quader's own can be named
([Q-CI-31](../spec/ci-federation.md)).

## Key handling

- **The key set is a PostgreSQL row, never a Valkey value.** The last good set of an issuer is its row in `ci_issuer_keys`; every
  replica holds a copy, invalidated through the change area `ci_issuer_keys`. A key forged into Valkey would let anyone mint CI tokens,
  so nothing that selects or holds a key is read from there ([R-ARCH-030](../spec/architecture.md)).
- **Only public members are stored.** A fetched set is reduced to `kty`, `kid`, `use`, `key_ops`, `alg` and the public key parameters
  of each usable key, and to `kid`, `kty`, `alg` and the reason of each key the rules ignore
  ([keys_jwks.go](../../internal/ci/keys_jwks.go)); a private member, a certificate chain or a URL that the issuer publishes never reaches
  the table. At most 100 keys are kept.
- **A key is used only if it passes the rules of R-CI-003**, applied by one implementation, `jws.ParseJWKS` of the leaf the login shares
  ([Q-CI-42](../spec/ci-federation.md#q-ci-42--one-implementation-of-the-key-rules-the-shared-leaf)): `use` absent or `sig`, `key_ops`
  absent or containing `verify`, RSA, EC on P-256 or P-384 or OKP Ed25519, an RSA modulus of 2048 to 8192 bits, a key's own `alg` that
  fits its type and curve, no private member. The others are shown in the key status with the reason (`rsa_key_too_small`,
  `rsa_key_too_large`, `private_key_material`, …). The largest size bounds what a key the issuer chose costs per token. The key status and the keys the validation tries come from that one parse, so they cannot disagree; the
  candidates of a token are the keys of its `kid` that fit its `alg` (`jws.Candidates`), and two keys of one `kid` are both tried.
- **A removed key is gone.** A set from a successful fetch replaces the stored one; a key that is missing from it is no longer accepted,
  on every replica within the change-area bound.
- **Fail closed.** A set older than `ci.signing_keys.max_stale` is refused (`signing_keys_unavailable`), after the replica re-read the
  row, so every replica fails at the same moment within one `cluster.epoch_poll_interval`. A first fetch that fails stores a placeholder row
  with no set and `fetched_at` at the epoch, which is stale by construction ([Q-CI-32](../spec/ci-federation.md)).
- **The write rule** ([keys_store.go](../../internal/ci/keys_store.go)): a fetch runs outside any transaction; its result is written in one
  short transaction on the key row alone. The `ci_issuers` row, which every exchange holds `FOR SHARE`, is not locked, so a store neither
  waits for an exchange nor blocks one. A set with a later `fetched_at` is kept.

## Egress of discovery and key fetches

Every discovery and key request is made by a client of the outbound factory ([R-ARCH-022](../spec/architecture.md), see
[egress.md](egress.md)): TLS against the installation's trust (system roots and `proxy.outbound.tls.ca_files`) plus the issuer's
`ca_bundle_ref`, at most three redirects, https only (a redirect to http is refused), `ci.signing_keys.max_response_bytes`,
`ci.signing_keys.fetch_timeout`, and the address policy at connect time on every hop. A `jwks_uri` that a discovery document names, or
a redirect target, at an address the policy denies (the metadata addresses, loopback, link-local, private ranges as configured) gets no
connection; the failure class is `egress_denied`.

What a failure records is the class, the HTTP status when the issuer answered, and the host of the URL
([FetchError](../../internal/ci/keys_fetch.go)): in `last_error`, in the key status and in the event `ci.keys.refresh_failed`. No byte of a
response body and no address or rule text is in any of them, so a discovery document that points `jwks_uri` at an internal service cannot
read that service's answer back through Quader. URLs come only from the issuer record and its discovery document: `jku`, `x5u`, `jwk`
and `x5c` of a token never reach the key store, whose lookup takes the `kid` and the algorithm and nothing else.

## What a forged `kid` costs

A token chooses its `kid` freely and is refused only by the signature check, so the lookup for an unknown `kid` is throttled
([keys_source.go](../../internal/ci/keys_source.go)): at most one re-read of the issuer's row per replica and
`cluster.epoch_poll_interval`, shared by concurrent requests, then at most one fetch per replica and
`ci.signing_keys.unknown_kid_refresh_interval`, shared the same way. A flood of random `kid` values therefore costs n row reads and n
fetches per interval for n `web` replicas, never one per request. A token of an unknown issuer is answered from the in-process copy of
all issuers; a miss, and a hit of an issuer the copy holds as disabled, re-read the issuers at most once per replica and
`cluster.epoch_poll_interval` the same way ([issuers_read.go](../../internal/ci/issuers_read.go) `rereadIssuers`,
[Q-CI-51](../spec/ci-federation.md#q-ci-51--what-the-exchange-tells-a-caller-and-when-a-replica-learns-an-issuer)), so made-up `iss`
values cost one read per interval and replica, and a replica whose copy lags serves a just-created or re-enabled issuer within that
interval. The throttles are per-replica state that can change an answer for at most one interval
([R-ARCH-032](../spec/architecture.md)); [H-409](#h-409--an-attacker-can-delay-a-rotated-key-on-one-replica) is the one consequence.

## The mappings: the access control of an anonymous endpoint

The exchange is anonymous: its caller proves a job identity with a token and nothing else. What that identity receives is decided by
the mapping set of the issuer alone ([R-CI-009](../spec/ci-federation.md)), so the mappings are the access control of the
endpoint and the rules on saving them are its configuration checks. A token is evaluated per tier, the first matching mapping of a
tier decides it, and the tiers add up: the administrators' tier `system`, the issuer's `every-job` mapping in a tier of its own, and one
tier `project:<projectKey>` per project ([select.go](../../internal/ci/select.go)). The every-job mapping matches every job of the
issuer by design, so it stands in no tier where it would be the first match before other mappings: it only adds. A disabled mapping is not looked at, so disabling a narrow mapping lets its jobs fall
through to the next one of the tier, which can grant more; the event of the disable carries a journal entry for that reason
([mappings_store.go](../../internal/ci/mappings_store.go)).

| Who | What they can do with a mapping | Where it is enforced |
|---|---|---|
| a system administrator (`ci:write`, recent authentication) | create, replace and delete mappings of every tier; a project's mapping keeps the bounds of its tier | the declarations; [mappings_write.go](../../internal/ci/mappings_write.go) |
| an auditor or security administrator (`ci:read`) | read the mappings, run the dry run, read the snippet | the declarations |
| an Owner of a project | the same for the tier of its project, within the bounds below, on an issuer available to projects | [ci_project_api.go](../../internal/api/v1/ci_project_api.go) (`requireProject`), [mappings_bind.go](../../internal/ci/mappings_bind.go), `availableTo` of [mappings_write.go](../../internal/ci/mappings_write.go) |
| a Maintainer of a project (its role in force, through any credential: an Owner through a token without `admin: true` counts as one) | the same as its Owner, within its own rights as well (below) | `projectRoleAdmits` of [authorize.go](../../internal/api/v1/authorize.go), `Server.ownRights` of [ci_project_api.go](../../internal/api/v1/ci_project_api.go), `check` of [mappings_write.go](../../internal/ci/mappings_write.go) with `claims.CheckOwnRights` |
| the delegate of a delegation (a user, or a member of a group, through a session or an `admin: true` token) | the same for the tier `delegation:<id>` of its delegation, within the delegation's bounds (below) | `ciDelegateAdmits` of [authorize.go](../../internal/api/v1/authorize.go), `check` of [mappings_write.go](../../internal/ci/mappings_write.go) with `claims.CheckDelegated` |
| a holder of `policies:write`, a project's Owner on its project's policies | change what a policy gives a mapping it reaches, directly or through a listed group, within the mapping's write rules (below) | the policy store and its CI guard ([policy_guard.go](../../internal/ci/policy_guard.go)) |
| a CI token | nothing: the management API refuses it ([Q-CI-18](../spec/ci-federation.md)) | `ciGate` |

**The rules on save** are checked in the transaction of the write, by the pure engine ([check.go](../../internal/ci/claims/check.go)) and
the lookups that need the database ([mappings_write.go](../../internal/ci/mappings_write.go) `check`). Each refuses a mapping that would
hand an anonymous caller more than its author meant:

- a condition with no leaf (`catch_all_condition`) matches every job of the issuer. Matching every job is the every-job mapping's
  alone, through the explicit node `{"everyJob": true}` that no other mapping may hold (`every_job_tier_only`), so an empty condition
  is still refused; the every-job mapping exists only on an issuer that is not public (`every_job_on_public_issuer`), grants `read`
  only, also through its policies and groups and after the save (`every_job_read_only`, a widening policy write answers
  `409 mappings_widened`), and an issuer switch to public is refused while it exists (`409 mappings_unpinned`), so no job of a public
  issuer is ever "every job" ([R-CI-039](../spec/ci-federation.md#r-ci-039--every-job-of-an-issuer-reads), H-2574); on a public issuer (gitlab.com) a condition
  without an exact `equals` or `in` leaf on an immutable ID claim (`pin_required`) matches any project of the world that can reach the
  audience ([R-CI-005](../spec/ci-federation.md));
- a grant of `deploy`, `overwrite` or `delete` needs `ref_protected` at the top of the condition (`unprotected_write`), since on an
  unprotected ref anyone who can push a branch gets the grant, and on a private issuer a write through a policy, a group or an
  inline grant without ownership `bind_project` needs a pin (`unpinned_write`). The actions that policies and groups give the
  mapping are read from their entries and counted ([Q-CI-35](../spec/ci-federation.md)), and they hold after the save: a policy
  create or update that would give a mapping it reaches a write these rules refuse is refused with `409 mappings_widened`
  ([R-CI-013](../spec/ci-federation.md)), as an issuer change that would unpin a mapping is. The policy store calls the check of
  the CI area in its transaction ([policy_guard.go](../../internal/ci/policy_guard.go), through `authz.CIPolicyGuard`), and the
  mapping save and the issuer change lock the principal rows of the mapping and its groups before they read the actions, so a
  concurrent policy write either is counted there or sees the saved mapping in its own check. The answer names a mapping only to
  whom may read it: a holder of `ci:read`, or a project's Owner for the project's own mappings; anyone else learns that a CI
  mapping of the installation depends on the policy, and nothing of it;
- `manage` is never grantable, to a CI token or through a group that holds it (`action_not_allowed`);
- a template that a claim value alone can turn into a repository selector is refused (`template_unanchored`): the literal text beside a
  substitution must stand in the same part of `<project>/<key>`, so a claim alone names neither
  ([Q-CI-200](../spec/ci-federation.md#q-ci-200--the-anchor-of-a-repositories-template-is-judged-within-its-part)); a render failure
  at the exchange never falls through to a broader mapping of the tier: a failure of the system tier fails the exchange, a failure of
  a project's tier drops that tier's contribution ([Q-CI-47](../spec/ci-federation.md#q-ci-47--a-project-tier-changes-only-what-its-own-tier-gives-a-token));
- a condition is bounded in size (a literal 1,024 characters, a claim name 256, a path 16 members, the whole 64 KiB) and a project's
  tier in count (`ci.mappings.max_per_project`), because every exchange of the issuer evaluates every tier
  ([Q-CI-49](../spec/ci-federation.md#q-ci-49--what-bounds-the-cost-of-an-exchange), [H-426](#h-426--several-projects-together-can-fill-an-issuers-mapping-limit));
- a fork's pipeline gets no token, whatever the mappings say: the exchange refuses it with `fork_pipeline_refused` before any
  mapping is evaluated, and no mapping has an option for forks ([Q-CI-9](../spec/ci-federation.md#q-ci-9--default-for-cross-project-fork-pipelines),
  `selectOn` of [select.go](../../internal/ci/select.go)). GitLab's profile requires `job_project_id`, which the guard compares, and
  GitHub and Forgejo refuse `pull_request_target`; `workflow_run` is not refused
  ([H-2884](../spec/ci-federation.md#h-2884--a-github-workflow_run-job-after-a-forks-workflow-is-not-refused)).

**A project's mapping** is bounded like a project policy ([Q-CI-26](../spec/ci-federation.md), [Q-CI-37](../spec/ci-federation.md)):
its name is a name within the project (the principal is `<issuer>/<projectKey>/<name>`), its policies are the project's, it has no groups, its
selectors are bare keys of the project (a qualified selector is refused as `invalid_pattern`), a literal repository of an inline grant is a
repository of the project, and every contribution of the token names the project, so the evaluator compiles `@any` and patterns
against the project's repositories only; the token carries the selectors in their instance form (`web/npm-*`). A policy name that is not the project's, existing or not, answers the same
(`policy_outside_project`). A create in the tier locks the project row, so a project cannot be deleted under a mapping. A name is unique within
the issuer's tier, so `409 already_exists` answers only for a name of the caller's own tier and tells nothing of the system tier's or another project's
mappings.

**A Maintainer's mapping** ([Q-CI-97](../spec/ci-federation.md#q-ci-97--a-projects-maintainers-write-its-ci-mappings-within-their-own-rights)) is a project's mapping that grants nothing its author does not hold itself
([Q-CI-98](../spec/ci-federation.md#q-ci-98--what-a-maintainers-own-rights-are-at-the-save-and-what-it-may-change)). The engine answers on the request's index: an action the Maintainer holds on every repository of the
project (`ProjectWideOn`: its role, through a session or an inheriting token) passes with any selector, because a project's selectors
reach the project's repositories only; any other action only on a repository named by its key on which the caller's own check
(`CheckOn`, R-AUTHZ-023) holds it, so a token scoped to one repository writes mappings for that repository alone and no pattern or
template. A policy passes only where the Maintainer holds every action its entry gives the mapping on every repository of the project
(a project's policy covers the project only); a group never. A Maintainer replaces and deletes only a mapping that is within its rights
as stored, so it cannot strip an Owner's wider mapping. The answer is `403 outside_own_rights` with every member outside; the mapping
records its creator (`createdBy`) and the events their actor. What a Maintainer's mapping keeps after its role ends is H-2857.

**A delegation's mapping** ([R-CI-023](../spec/ci-federation.md#r-ci-023--delegated-mapping-management)) is bounded by what a system
administrator wrote into the delegation, and every bound is proven at the save, in the transaction that holds the issuer row and reads
the delegation `FOR SHARE` ([Q-CI-95](../spec/ci-federation.md#q-ci-95--a-delegated-mappings-bounds-are-proven-at-its-save)):

- the condition pins, at its top level, only the delegation's CI repository or tenant IDs (an `in` that adds a stranger's ID does not
  count), so the mapping matches no job of another repository of the CI system;
- it grants inline only: no policy, no group, and no policy entry ever names it (`422 principal_not_allowed` on the policy write), so the
  delegate, who rewrites its condition at will within the pins, holds no door to an administrator's grant;
- each repository selector is literal and covered by one of the delegation's selectors; a template is refused, because its rendering
  is known only at the exchange; the actions are the delegation's, never `manage`; the lifetime is within the delegation's;
- R-CI-010 and R-CI-011 apply unchanged, so a delegated write still needs the protection claim.

A violation answers `403 outside_delegation`. A change of the delegation that would leave a mapping outside its new bounds is refused
(`409 mappings_outside_delegation`, [Q-CI-96](../spec/ci-federation.md#q-ci-96--a-delegation-change-that-would-leave-a-mapping-outside-is-refused)),
so every stored delegated mapping, and every token issued through one, stays inside; deleting a delegation deletes its mappings with
their events and ends their tokens' share. The tier adds like a project's: it neither shadows nor reduces what the system tier gives,
and it holds at most `ci.mappings.max_per_project` mappings. A delegate is admitted only with `?tier=delegation:<id>` of its own
delegation, so it lists and tests no other tier; it learns no other tier's names from a `409`, because a delegated mapping's principal
`<issuer>/delegation:<id>/<name>` lives in a name space of its own ([Q-CI-94](../spec/ci-federation.md#q-ci-94--a-delegated-mapping-is-named-in-its-delegations-tier-and-its-delegate-is-admitted-by-the-declaration)).
A delegated manager of a project's policy never names a mapping of its own CI delegation in that policy (`delegate_own_entry`,
R-AUTHZ-025). Whoever controls a delegate group's members controls the delegation (H-2856). A delegate reads its own delegation with the
issuer's profile (`issuerProfile`: kind, issuer URL, pin and role claims, the picker's connection name), what a project Owner reads of an
issuer it may use (Q-CI-26); it reads no other part of the issuer: no audience, key, setting or other tier.

**Which issuers a project may reference** is the administrator's approval per issuer, `available_to_projects`
([R-CI-035](../spec/ci-federation.md#r-ci-035--issuers-available-to-projects)), off by default: an issuer a system administrator or the
values file trusts for the system tier is not thereby open to every project's Owner. A project's create, replace or dry run on an issuer
that is not available is refused in the transaction that holds the issuer row, so a concurrent withdrawal cannot slip a mapping in.
Withdrawn, the issuer's project mappings are suspended at three places: the evaluation skips them ([select.go](../../internal/ci/select.go)),
the grant index leaves them out (`CiMappingsActive`), and the tokens they gave lose their contribution in the issuer's write
([issuers_availability.go](../../internal/ci/issuers_availability.go)). The withdrawal is a narrowing of the issuer's journal entry, so a
restore to before it does not offer the issuer to projects again.

A project's mapping reaches its own contribution to a token and nothing else of it
([Q-CI-47](../spec/ci-federation.md#q-ci-47--a-project-tier-changes-only-what-its-own-tier-gives-a-token)): a token belongs to the
system tier's mapping whenever it contributes ([ttl.go](../../internal/ci/ttl.go) `tokenOwner`), so the token's lifetime is the system
tier's and the global bounds; the project's `maxTtlSeconds` ends its own contribution (`expiresAt` in the bundle); its render failure
drops its contribution; its disable, delete or narrowing ends its contribution in every token within the revocation bound and revokes
only a token left without another live contribution ([Revocation](#revocation)).

**The principal** of a mapping mirrors `enabled`: disabling it sets the principal `disabled` in the transaction and notifies the
change area `auth`, which is the status token validation reads ([R-CI-017](../spec/ci-federation.md), R-AUTH-023), and the exchange
reads it `FOR SHARE` before it issues a token, so a token of a disabled mapping is neither issued nor accepted. Deleting a mapping
deletes its principal and, through the foreign keys, its entries in policies, so a mapping created under the same name inherits
nothing. A mapping lists its groups by principal ID in the same sense: a deleted group drops out of its list, and a group created
again under the name is another principal that it does not list ([R-AUTHZ-002](../spec/authorization.md)).

**An edit ends the old grant the way a disable does** ([R-CI-017](../spec/ci-federation.md), `widens` and `endGrants` in
[mappings_write.go](../../internal/ci/mappings_write.go)). Every replacement but a pure widening, which the restore's comparator
`mappingNarrower` decides read in reverse, revokes the tokens the mapping owns (a system mapping's also those it contributed to) and
moves the mapping's `grant_version`; a token carries the version of each contribution, so the evaluator ignores a project mapping's
share in a token another tier owns once the grant index holds a newer version. A changed condition, priority or enable state is never
a widening, because each decides which mapping a job matches first.

| Edit | Tokens the mapping owns | Its share in a token another tier owns |
|---|---|---|
| description only; a policy, a group or an inline grant added; a longer lifetime bound; a looser option | stay | stays |
| anything else (a removal, a narrowed pattern, a new condition, a disable) | revoked within `auth.revocation_bound` | ends within the bound of R-AUTHZ-028 |

A job whose token ended fails at its next package request and is run again; it exchanges once, in `before_script`.

**The dry run** takes a claim set and never a token; it issues nothing, records no `jti` and writes no event. A project
administrator's trace shows its tier only. It reads no policy, which the answer says when a `scope` item depends on one
([Q-CI-36](../spec/ci-federation.md)). **The snippet** holds the variables of the job and no token, and the revocation as its last step.
The audience, the branch and the environment it takes from stored data are quoted YAML scalars, so no text of theirs adds a line or a key to
a pipeline file ([Q-CI-201](../spec/ci-federation.md#q-ci-201--a-ci-snippet-quotes-every-stored-value)).

**Every write** records an event with the record before and after (`ci.mapping.*`, category `identity`, the project in the details);
`.updated`, `.disabled` and `.deleted` also enter the revocation journal with the mapping's ID, issuer, name, tier, priority and the
record before ([R-CI-020](../spec/ci-federation.md)). A PUT writes exactly one mapping event, so a change that disables is not hidden
behind an `.updated`. A write that adds or removes the mapping in a policy's principal list, a delete included, also writes the
policy's `authz.policy.updated` with its journal entry, so the policy's trail and a point-in-time restore see the change
([authorization.md](../spec/authorization.md) R-AUTHZ-031; `authz.PolicyListChange`).

## The exchange: an anonymous endpoint

`POST /api/v1/auth/oidc/token` ([ci_exchange.go](../../internal/api/v1/ci_exchange.go),
[exchange_service.go](../../internal/ci/exchange_service.go)) takes no Quader credential. The authentication stage answers the anonymous
principal for the route whatever the request carries, a session and a CSRF token play no part, and the general API rate limit does not
count it (`ExchangePath` in [ratelimit.go](../../internal/api/v1/ratelimit.go)). The subject token is the credential, so what an
anonymous caller can cause is bounded by the order of the checks: each step is cheaper than the next and refuses before it.

| Step | What an anonymous request costs here | The bound |
|---|---|---|
| the address budget `ci_exchange_address` | one counter in Valkey, before the body is read | 600 per minute and address (an IPv6 address as its `/64`), burst 100, cluster-wide; per-replica shares of it while Valkey is unavailable ([R-ARCH-034](../spec/architecture.md)); an address in `exempt_cidrs` skips it and is bounded by `server.max_in_flight` until its token is valid |
| the body and the parameters | `ci.exchange.max_body_bytes` (64 KiB), the content type, a parameter twice, the pure checks of the parameters | a `ttl` below `ci.token.min_ttl` and an empty `subject_token` are refused here ([Q-CI-41](../spec/ci-federation.md#q-ci-41--the-reason-of-a-request-that-cannot-succeed-by-its-own-parameters)) |
| the structure of the subject token | `ci.exchange.max_subject_token_bytes` (16 KiB), the JWS and JSON rules ([subject.go](../../internal/ci/subject/subject.go)) | no lookup |
| the issuer | the in-process copy of every issuer | an unknown `iss` costs at most one read of the issuers per replica and `cluster.epoch_poll_interval` ([above](#what-a-forged-kid-costs)) |
| the signature | the key lookup and at most 10 verifications | an unknown `kid` costs at most one row read and one fetch per interval and replica ([above](#what-a-forged-kid-costs)) |
| the subject budget `ci_exchange_subject` | one counter, per issuer and the first pin claim (`project_id`) | 300 per minute, burst 100, cluster-wide; a forged token never reaches it, so it cannot spend a project's budget |
| the selection | every tier of the issuer's mapping set, on the replica's copy, with the compiled conditions, short-circuit and no trace, before the transaction ([Q-CI-49](../spec/ci-federation.md#q-ci-49--what-bounds-the-cost-of-an-exchange)) | `ci.mappings.max_per_issuer` mappings, `ci.mappings.max_per_project` per project, the size bounds of a condition |
| the transaction | the reads `FOR SHARE`, the replay upsert, the token row, the issuance record | only for a validly signed token of a configured issuer within its project's budget |

**One transaction decides** ([exchange_tx.go](../../internal/ci/exchange_tx.go)). The selection is made on the replica's copy before it;
the transaction re-reads the issuer row and the matched mapping rows `FOR SHARE` and compares `version` and `mappings_version` with the
versions the copy was read at ([Q-CI-15](../spec/ci-federation.md)), which every mapping write moves under `FOR UPDATE` of the same
row, so equal versions mean the selection is the one an evaluation of the committed set would make. On a mismatch it validates the
token again against the re-read issuer (an audience removed a moment ago refuses the token), evaluates the mapping set it reads in the
same transaction and refreshes the copies, so a token reflects the configuration committed when it was issued whether or not a change
message reached the replica. A refused or failed transaction leaves no `jti`, no token and no record.
Single use, the restore cut-off and the `jti` are PostgreSQL's alone ([Q-CI-13](../spec/ci-federation.md)): under single use an
exchange claims the `jti` with an advisory lock of its transaction, taken without waiting, and a concurrent exchange of it is refused
at once, so a replay neither waits for the first exchange's outcome nor holds a database connection meanwhile (R-CI-018); without
single use concurrent exchanges serialise on its row. Valkey holds nothing but the two budgets' counters, so its loss or a forged entry
can refuse exchanges with 429 and cannot make Quader accept one.

**What reaches the answer, the log and the audit trail.**

- The answer is the OAuth error response with `reason` and `requestId`. Its description names parameters, settings, claims by name and
  mappings, never a claim value, a parameter value or token material; the success answer is the one place a CI token appears. Both
  carry `Cache-Control: no-store` and `Pragma: no-cache`. With `ci.exchange.expose_reason: false` every 400 is `invalid_request` with a
  generic description ([H-420](#h-420--the-reason-of-a-refusal-tells-an-anonymous-caller-which-issuers-quader-trusts)).
- The log line of a refusal holds the reason, the issuer's name once it is resolved and the request ID; the request type prints without
  its tokens (`ExchangeRequest.LogValue`). The integration tests grep every answer and every log line of the replicas for the subject
  tokens they sent and for any `qdr_cit_` value.
- `ci.exchange.succeeded` is written in the transaction with the token ID, the mappings, the allowlisted claim snapshot (no
  `user_email`), the scope and the lifetime; `token.created` beside it. `ci.exchange.denied` holds the reason and, before the signature
  is verified, only the unverified `iss` (cut to 256 bytes) and `kid` (at most 256 characters, R-CI-004), after it the snapshot. Denials
  are aggregated per replica, address, reason and minute ([exchange_denials.go](../../internal/ci/exchange_denials.go)): the first at
  once, the rest of the minute as one event with its count, the buffer bounded at 10,000 addresses
  ([H-419](#h-419--a-flood-from-many-addresses-writes-one-denial-row-per-address)). `ci.exchange.replayed` and `.repeated` carry the
  `jti` and its count, a refusal while another exchange of the `jti` ran the detail `exchange_in_progress` instead of a count.
- The metrics label an exchange with the issuer's name only once it was resolved from the configured set, and with a closed outcome
  and reason, so a forged `iss` adds no series.

**The scope** narrows what the token carries and is its ceiling at use time. What the text of the inline grants cannot decide (a policy
or group grant, a class or a format filter) the replica's grant index answers ([ci_scope.go](../../internal/authz/ci_scope.go)); the
index can lag a policy change by the bound of [R-AUTHZ-028](../spec/authorization.md), which can refuse a requested item or leave one
out of the answer's `scope` but never grants, because the policy grants of a CI token are decided live at use time. A key that names no
repository is `scope_not_granted`, with the description of every item the grants do not hold, so the answer tells a job only what its
own grants hold, never which repositories exist ([Q-CI-51](../spec/ci-federation.md#q-ci-51--what-the-exchange-tells-a-caller-and-when-a-replica-learns-an-issuer)).

## What a CI token can do

A CI token (`qdr_cit_`) carries the frozen bundle of its exchange in `api_token.ci_context` ([Q-CI-17](../spec/ci-federation.md)):
its issuer and whether the issuer is public, its GitLab project, the authorization epoch of its exchange and, per contributing mapping, the tier, the project of a
project tier, the IDs of its groups, the rendered inline grants, its mapping's grant version and the end of its own window
when its mapping's `maxTtlSeconds` is shorter than the token's lifetime. The token validator decodes it with
`claims.DecodeFrozen` into the token cache entry (version 8 only, which adds the job and what a provisioning contribution
administers); a bundle of another version or an inconsistent one is a storage
fault and the request fails, never an acceptance without it ([H-427](#h-427--replicas-of-two-releases-refuse-each-others-ci-tokens-of-another-bundle-version)). The
evaluator ([internal/authz/ci.go](../../internal/authz/ci.go)) reads the bundle and the grant index and queries nothing
([R-AUTHZ-015](../spec/authorization.md)). A contribution counts until its own window ends, and only while its mapping is enabled with
an active principal at the contribution's grant version in a grant index at least as fresh as the token's exchange (`ciContributes`,
[Q-CI-47](../spec/ci-federation.md#q-ci-47--a-project-tier-changes-only-what-its-own-tier-gives-a-token)). Per contribution, and for
that contribution only:

| Source | What it gives | The bound |
|---|---|---|
| policies naming the mapping (`ci:<issuer>/<mapping>` of the system tier, `ci:<issuer>/<projectKey>/<mapping>` of a project's tier) | their grants, live: removing the mapping from a policy ends the right on every replica within the bound of R-AUTHZ-028 | a project tier is granted by its project's own policies only |
| groups the mapping lists | the grants of those groups, by principal ID, live: a group deleted since gives nothing, one created again under the name is not listed | the system tier only; a project tier lists none, and a bundle that names some is refused ([Q-CI-26](../spec/ci-federation.md)) |
| inline grants | the grants rendered at the exchange, matched like a token scope's elements, until an edit of the mapping that is not a pure widening ends them (above) | a project tier's grants cover its project's repositories only, so `@any` is the project and a repository that leaves it is inert |
| claim groups ([R-CI-024](../spec/ci-federation.md#r-ci-024--grants-derived-from-the-jobs-subject)) | the grants of the groups the job's claim named, frozen by ID at the exchange, live | the system tier only; read only under `DerivedReadOnly`; [H-2858](#h-2858--whoever-sets-a-jobs-group-claim-at-the-ci-system-chooses-its-claim-groups) |
| service accounts (R-CI-024) | the grants of each account, of its groups and on its own repository, live: the stage reads the account with every request, so a disabled one gives nothing at once | the system tier only; read only under `DerivedReadOnly`; no capability or role of the account |
| the triggering user (R-CI-024) | nothing: it narrows | everything the contribution gives counts only where the user's own decision allows it at use time; a disabled or deleted user allows nothing ([Q-AUTHZ-421](../spec/authorization.md#q-authz-421--the-triggering-user-bounds-each-contribution-it-is-frozen-for), [H-2859](#h-2859--a-triggering-users-bound-is-the-rights-of-whoever-the-ci-system-names), [H-2860](#h-2860--if_unknown-mapping_only-gives-the-whole-mapping-to-a-job-whose-user-quader-does-not-know)) |

**What it reads by a level.** The token of a private issuer is internal and reads what `internal` and `public` open; the token of a
public issuer (gitlab.com, github.com) reads only what is `public` and what its mappings grant (`ciInternal` of
[visibility.go](../../internal/authz/visibility.go), [R-AUTHZ-030](../spec/authorization.md#r-authz-030--internal-subjects-and-external-users)).
On a public CI the maintainers of a pinned namespace can invite any account of the service, and that account's pipeline would
otherwise read every `internal` repository. The bundle carries the issuer's setting as the exchange read it under the issuer row's
lock, and switching an issuer public revokes its tokens
([Q-CI-112](../spec/ci-federation.md#q-ci-112--the-bundle-records-whether-the-issuer-is-public-and-switching-an-issuer-public-ends-its-tokens)):

| Issuer | `public_issuer` | Reads by the level `internal` | Reads `public` | Its mappings' grants |
|---|---|---|---|---|
| a CI anyone can use (gitlab.com, github.com) | `true` | no | yes | yes |
| the organization's own CI (an internal GitLab) | `false` | yes, through each contribution an internal user wrote (Q-AUTHZ-430) | yes | yes |

The token's scope is the ceiling of the union, as for every token. A CI token never holds `manage` (not even through a policy or a
group that grants it), never a system role, no project role but the Owner role of a project's provisioning choice below, no user
identity, no `authenticated` and no auto-join group ([R-AUTHZ-002](../spec/authorization.md)), and no capability but the bundle of a
provisioning token below. The
management API refuses it except for `GET` and `DELETE /api/v1/tokens/current` and the repository-content operations (the gate `ciGate`,
[Q-CI-18](../spec/ci-federation.md)), so it can neither change an owner nor create a token nor read the issuance records.

**A provisioning token.** An administrator's provisioning choice ([R-CI-040](../spec/ci-federation.md#r-ci-040--a-pipeline-an-administrator-chooses-provisions-the-installation))
contributes only to an exchange whose scope names `admin`. Its token holds the bundle of
[Q-AUTHZ-445](../spec/authorization.md#q-authz-445--a-provisioning-token-administers-the-configuration-not-content-credentials-or-roles)
as its capabilities while that contribution counts (`provisioningCapabilities` of
[internal/authz/provisioning.go](../../internal/authz/provisioning.go)), and the gate admits it on the operations that declare
`x-quader-ci: provisioning` only:

| The token | Holds | Never, whatever it holds |
|---|---|---|
| a CI token without `admin`, or whose provisioning contribution ended | the mappings' grants above, no capability | |
| a provisioning token, choice for all configuration | `projects:*`, `repositories:read-config`, `repositories:write-config`, `policies:*`, `ci:*`, `identities:*`, `limits:*`, `endpoints:*`, `webhooks:*`, `settings:*`, `roles:read`, on every declared operation | `content:bypass`, `content:metadata-read`, `roles:write`, `tokens:*`, `security-settings:write`, `audit:read`, `usage:read`, `vulnerabilities:triage`; a token, a technical token, the SCIM or a Bastion token, a download link's test, a user, an issuer, a choice, the authorization or malware settings, the operator's levers (a maintenance task, the maintenance mode, a malware rescan, a blob's recheck, a storage finding's acknowledgement) ([Q-AUTHZ-448](../spec/authorization.md#q-authz-448--the-guard-is-a-list-of-operations-and-a-check-of-the-principal-a-write-changes)); a group or a service account a system role is bound to |
| a provisioning token, choice narrowed to projects | the same, on operations whose path names a project the choice covers, `createProject` of such a key, `getVersion`, `getJob` ([Q-AUTHZ-450](../spec/authorization.md#q-authz-450--a-narrowed-choice-is-bound-at-the-gate-by-the-project-an-operation-names)) | the same, and every operation that names no project |

**A project's provisioning token.** An Owner's choice of a project
([R-CI-041](../spec/ci-federation.md#r-ci-041--a-projects-owner-chooses-a-pipeline-that-provisions-the-project)) gives no capability. It
gives the role Owner in that one project, at each request only while its contribution counts, the scope holds `admin` and the user who
last wrote the choice is an active Owner of the project on the request's grant index, directly or through a group (`ciProvisionedRole`;
the user's status and groups are the stage's read of the request, `CIPrincipals`, [Q-CI-141](../spec/ci-federation.md#q-ci-141--a-projects-choice-acts-with-its-writers-owner-role-checked-at-every-request)).
The gate admits it on declared operations whose path names that project; the declaration decides with the role, so an operation only an
administrator calls answers 403. Beside an installation's choice in the same token it is dropped at the exchange
([Q-CI-142](../spec/ci-federation.md#q-ci-142--a-projects-choices-are-first-match-among-themselves-and-step-back-before-the-installations)),
so no capability of the installation's bundle reaches a project through it.

| The token | Holds | Never |
|---|---|---|
| a project's choice, writer an active Owner | the role Owner in the choice's project: members, policies, repositories, project CI mappings, project service accounts | a capability, another project, the project's own choices, an administrator's operation (deletion, visibility, storage quota, limit maximum) |
| a project's choice, writer no longer an Owner, disabled or deleted | nothing of the choice: the project answers as to a non-member (404); the next exchange with `admin` is `scope_not_granted` | |

The repository actions do not change: the bundle holds neither `content:bypass` nor `content:metadata-read`, and a role gives a CI token
no repository action, so a provisioning token reads and publishes by its mappings' grants alone. Every event a CI token causes names its job (`actor.ci`,
[Q-AUTHZ-447](../spec/authorization.md#q-authz-447--a-provisioning-write-names-the-job-as-its-actor)). The choice owns the token, and
disabling, replacing or deleting it revokes the whole token ([Q-CI-128](../spec/ci-federation.md#q-ci-128--a-provisioning-choice-owns-its-token-and-its-end-ends-the-token)).
A restore to before a narrowing of the choice narrows it again, or disables it where the two lists cannot be ordered
([backup-and-restore.md](backup-and-restore.md), CI issuers and mappings).

**What it writes is marked, and the marker is no authorization.** A write of a project, a member, a repository, a policy or a CI
mapping that carries the Terraform provider's header `Quader-Managed-By: terraform` and a provisioning token stores the choice's
principal and the time with the object ([R-TFP-013](../spec/terraform-provider.md#r-tfp-013--an-object-a-pipeline-writes-is-marked-as-the-pipelines),
`markingWriter` of [authorize.go](../../internal/api/v1/authorize.go), [internal/managed](../../internal/managed/managed.go)). The header
is the client's claim and is read only from a provisioning token
([Q-TFP-29](../spec/terraform-provider.md#q-tfp-29--the-header-marks-only-from-a-provisioning-choices-token)): sent with any other
credential it marks nothing, so no caller can put a pipeline's notice on an object or name itself in one. No decision of authorization
reads the table `managed_marker`: a marked object is written, restricted and deleted by whoever may do so on an unmarked one, and the
screen only adds a notice and a sentence to the restricting act's confirmation. The markers go with the object and with the choice's
principal (a cascade, also from an issuer's deletion).

| Request | Marks |
|---|---|
| provisioning token, header `terraform` | yes, with the choice's principal |
| provisioning token, no header (a script of the pipeline) | no |
| any other token or a session, with or without the header | no; a marker already there stays |

## Package ownership of a GitLab project

An inline grant that writes carries `ownership: bind_project` unless it says `none`. A write such a grant allows is checked for
ownership in every local repository, also one whose `packageOwnership` is `off`, and its first publish claims the name for the owner
`ci:<issuer>:repo:<repository id>`, stored by issuer ID and project ID ([R-CI-015](../spec/ci-federation.md),
[Q-CI-40](../spec/ci-federation.md)); the check and the claim run in the publish's transaction under the claim row's lock
([ownership_ci.go](../../internal/authz/ownership_ci.go)). The token's owner identities are its project, its mappings and the groups they
list, the groups by principal ID; a mapping is matched by its principal name when the index does not know its ID. Another GitLab
project whose pattern renders the same name gets `403 package_owned_by_other_owner` and an asynchronous
`ci.package_ownership.conflict`; a name with versions and no owner needs a person with `manage` to add the project as an owner. `ownership: none` makes the mapping the owner, so every
project it matches shares the name. The project path is a display value only, written by each allowed publish of the owning project, so a
project that later takes over a released path gains nothing.

## Revocation

| Cause | Who | Row reason | Events |
|---|---|---|---|
| a mapping disabled, deleted, or edited in any way but a pure widening: the tokens whose only live contribution it was | `ci:write`, the project's administrators | `mapping_deleted` | `ci.token.revoked` cause `mapping` |
| the same, in a token with another live contribution: not revoked, the contribution leaves the bundle, an ended owner passes the token on | the same | none | `ci.token.revoked` cause `contribution` |
| an issuer disabled, deleted, removed from `ci.issuers`, or switched to `public_issuer: true` (Q-CI-112) | `ci:write`, `quader migrate` | `admin` | `ci.token.revoked` cause `issuer` |
| an issuer withdrawn from projects ([R-CI-035](../spec/ci-federation.md#r-ci-035--issuers-available-to-projects)): the tokens whose only live contribution was one of its project mappings; the others as a mapping's end | `ci:write`, `quader migrate` | `mapping_deleted` | `ci.token.revoked` cause `availability` (and `contribution`) |
| `POST /api/v1/ci/issuances/revoke` | `tokens:revoke` | `admin` | `ci.token.revoked` cause `bulk`, with the filter |
| `DELETE /api/v1/tokens/{id}` | `tokens:revoke` | `admin` | `token.revoked`, `ci.token.revoked` cause `single` |
| `DELETE /api/v1/tokens/current` | the token itself | `owner` | `token.revoked`, `ci.token.revoked` cause `self` |

Every cause ends its tokens in the transaction that decides it ([revoke.go](../../internal/ci/revoke.go)), records the change of the area
`auth` with the token IDs and hashes, and writes `ci.token.revoked` with at most 1,000 IDs per event and its journal entry
([Q-CI-38](../spec/ci-federation.md)). The change-log poll applies it on every replica within `auth.revocation_bound` (2 s) whatever
Valkey does; the integration tests measure it on three replicas with Valkey running and stopped.

A mapping's end, of either tier, reaches its own contribution only
([Q-CI-70](../spec/ci-federation.md#q-ci-70--a-mappings-end-ends-its-contribution-within-the-revocation-bound-and-the-token-passes-to-the-longest-remaining-one)).
The revoker finds every unexpired token that carries the contribution through the issuance records and rewrites it by what stays live:

```mermaid
flowchart LR
  E[mapping disabled, deleted or narrowed] --> L{another contribution live?}
  L -- no --> R[revoke the token]
  L -- yes --> O{was it the owner's?}
  O -- no --> B[contribution leaves the bundle]
  O -- yes --> P[owner = longest remaining contribution, expiry capped at its window; contribution leaves the bundle]
  R --> A[change of the area auth names the token: every replica re-reads it within 2 s]
  B --> A
  P --> A
```

So a project administrator who disables a mapping ends its grants within the revocation bound, and another project's grants in the
same token survive it, because the job would get them again by a new exchange. The evaluator's check against the grant index (a
contribution whose mapping the index no longer holds active at the token's grant version gives nothing) stays as the second line, for a
bundle a restore brings back before the journal's replay ends the contribution again.

The statements read the unexpired issuance records only, through the expiry index, so a revocation under the issuer row's `FOR UPDATE`
costs the tokens of the last `ci.token.max_ttl`, not the records of the retention. An issuance record outlives its token
(Q-CI-20); once the token row is gone it reads as `expired` after the record's expiry and as `removed` before it (the row went with the
principal of a deleted mapping), and in both cases as not active ([Q-CI-52](../spec/ci-federation.md)). A project Owner's view of a
record shows its own mappings and the job's identity only: the scope strings (they list every tier's items), the person who started the
pipeline, the runner and the client address are left out of the record and of its claim snapshot.

## What this does not cover

The gaps of the spec page whose mechanisms this page describes ([ci-federation.md](../spec/ci-federation.md#what-this-does-not-cover)):

- [H-24](../spec/ci-federation.md#h-24--trust-in-the-ci-system-and-its-signing-key): trust in the CI system and its signing key.
- [H-25](../spec/ci-federation.md#h-25--bearer-tokens-without-sender-constraint): the ID token and the CI token are bearer tokens without sender constraint.
- [H-26](../spec/ci-federation.md#h-26--ci-tokens-outlive-the-job): CI tokens outlive the job.
- [H-27](../spec/ci-federation.md#h-27--group-hierarchies-cannot-be-pinned-by-immutable-id): group hierarchies cannot be pinned by immutable ID.
- [H-30](../spec/ci-federation.md#h-30--path-only-read-mappings-on-private-issuers-follow-released-paths): path-only read mappings on private issuers follow released paths; dormant while "Public issuer" keeps its default, live only where an administrator switches it off on a GitLab where people other than trusted ones can create groups or projects.
- [H-2981](../spec/ci-federation.md#h-2981--a-provisioning-pipeline-can-give-lasting-access-to-others), [H-2982](../spec/ci-federation.md#h-2982--whoever-may-push-the-pinned-branch-provisions-the-installation): what a provisioning pipeline writes outlives its token, and whoever may push its branch provisions.
- [H-5037](../spec/ci-federation.md#h-5037--an-issuer-created-again-has-forgotten-the-id-tokens-it-exchanged): an issuer deleted and created again accepts an ID token it already exchanged once more, until the token expires.
- [H-3010](../spec/authorization.md#h-3010--a-narrowed-choice-is-bound-by-the-project-of-the-path): a narrowed choice is bound by the project of the path.
- H-3565 and H-3566 below: what a project's pipeline writes outlives its choice, and whoever may push its branch acts as the project's Owner.
- [H-2995](../spec/terraform-provider.md#h-2995--a-restriction-made-in-the-screen-is-given-back-by-the-pipelines-next-run),
  [H-3031](../spec/terraform-provider.md#h-3031--an-object-the-pipeline-imported-or-never-changed-carries-no-marker),
  [H-3032](../spec/terraform-provider.md#h-3032--the-notice-names-the-choice-not-the-code-that-declares-the-object-today) (the
  provider's page): a restriction in the screen is given back by the pipeline's next run; an imported or unchanged object carries no
  marker; the notice names the choice, not the code.

npm's trusted-publishing exchange rests on these mappings ([npm.md](npm.md#trusted-publishing)); its gap
[H-31](../spec/formats/npm.md#h-31--trusted-publishing-widens-the-set-of-credentials-that-can-publish) is linked on [npm.md](npm.md).
ovsx's exchange below a VS Code extension repository rests on them too; its gaps are linked on
[vsx-trusted-publishing.md](vsx-trusted-publishing.md).

### H-408 · A writer on `ci_issuer_keys` can plant a signing key

The key set of an issuer decides whether a token is accepted, and it is a row that the runtime role of the `web` and `worker`
replicas writes. Anyone who can write that row (a compromised replica, an operator with the runtime credentials) can insert a key and
mint tokens that pass the signature check; the audit event of a fetch does not exist for such a write. Live today for every holder of
the runtime database credentials; the privilege footprint in [privilege-footprint.md](privilege-footprint.md) is what limits who holds
them. The row cannot be signed, because the issuer's key is the thing being stored.

### H-409 · An attacker can delay a rotated key on one replica

A replica whose fetch throttle an earlier request has spent rejects a token signed with a newly rotated key until another replica or
the task has stored it, for at most `ci.signing_keys.unknown_kid_refresh_interval`. An attacker who sends one token with an unknown
`kid` just before a legitimate job's token arrives can spend the throttle on the replicas that answer. Live while a rotation is in
progress; the cost is a retryable 400 `unknown_signing_key` for that interval, and the scheduled refresh stores the key within
`ci.signing_keys.min_refresh_interval` at the latest.

### H-410 · An issuer administrator can probe which files exist on a replica

`ca_bundle_ref` takes an absolute path. The bundle is never shown, but a path that does not load fails the fetch with the class
`trust_store_unavailable` and one that loads does not, so a holder of `ci:write` learns whether a readable PEM file exists at a path
on the replica. Live for holders of `ci:write` only, which the role `admin` and the role `security-admin` hold; the variable form is
limited to the `QUADER_CIC_` prefix and gives no such probe.

*Kept on 2026-12-02 by the development agent (decision #22):* only holders of `ci:write` (`admin`, `security-admin`) can probe, and they
learn only whether a readable PEM file exists at a path. Confining `file:` to one directory would add a mounting rule for every operator;
the `env:` form is already bounded by its prefix.

### H-411 · An issuer administrator can probe addresses that the egress policy allows

Creating an issuer with validation, or forcing a refresh, makes Quader request a URL that the administrator chose. The answer is never
returned, but the failure class and the HTTP status code are: with the default policy every internal range is denied and only public
hosts can be probed; a policy that allows an internal range through `proxy.outbound.address_policy.allow_cidrs` also lets a holder of
`ci:write` learn whether a host in that range answers on https and with which status. Dormant with the default policy; live as soon as
an `allow_cidrs` entry covers an internal range.

### H-416 · The request count of an issuance record leaves out allowed reads that are not audited

Component: `GET /api/v1/ci/issuances/{tokenId}` (R-CI-020). Subject: the request count and the last use of a token. The count is the
audit events whose credential is the token within its lifetime: writes, denials and decisions, but an allowed read only while
`authz.audit.reads` records it, which the default does not. The packages deployed are complete: the publish events and every
`artifact.deployed`, a file of `/files/` named by its path ([issuances.go](../../internal/ci/issuances.go)). Live today. What makes it
real: an incident review that reads the count as every use; the audit log filtered by `tokenId` with read auditing on is the complete
source.

### H-419 · A flood from many addresses writes one denial row per address

Component: the aggregation of `ci.exchange.denied` (R-CI-021). Subject: an attacker who sends refused requests from many source
addresses, an IPv6 prefix or a botnet. The aggregation is per address and reason, so each new address writes its first denial at once:
up to 10,000 rows per replica, reason and minute before the bounded buffer counts further addresses under the reason alone, and each of
the first rows may carry up to 256 bytes of a chosen `iss` and a chosen `kid`. Live today. What bounds it: the per-address budget
before the body is read, the 10,000 keys of the buffer, the audit buffer that drops and counts
(`quader_audit_events_dropped_total`) when it is full, and the retention of the audit store.

### H-420 · The reason of a refusal tells an anonymous caller which issuers Quader trusts

Component: the error answer of the exchange (R-CI-008). Subject: an anonymous caller that sends tokens with chosen `iss` values, or a
validly signed token of a public issuer. With `ci.exchange.expose_reason: true`, the default, `unknown_issuer` tells an `iss` that Quader
does not trust from one it does (`signature_invalid`, `unknown_signing_key`), and for a token of gitlab.com `no_matching_mapping` tells
whether a mapping matches its claims. Live with the default. What bounds it: the per-address budget; `expose_reason: false` answers every
400 with `invalid_request` and keeps the reason in the log and the audit trail, at the cost of the diagnosis a pipeline prints.

### H-426 · Several projects together can fill an issuer's mapping limit

Component: the mapping limits (R-CI-009, Q-CI-49). Subject: an issuer on which many projects save mappings. `ci.mappings.max_per_project`
(100) keeps one project from filling `ci.mappings.max_per_issuer` (1,000), but ten projects at their quota fill it, and the next save of
any tier, a system administrator's included, answers `422 mapping_limit_reached`. Live when many projects use one issuer. What bounds
it: project Owners are named by the administrators of Quader or by other Owners, the quota is a configuration key, and every mapping is listed
with its project.

### H-427 · Replicas of two releases refuse each other's CI tokens of another bundle version

Component: the frozen bundle (Q-CI-17, Q-CI-47, R-CI-017). Subject: a CI token issued by a replica of one release and used on a
replica of the release before or after it, during the rolling update between them. Each release reads its own bundle version only
(version 8 since the job and the provisioning choice, R-CI-040), and treats every other version as a storage fault, so it refuses
the token: a reader of version 7 would read a provisioning token as an ordinary one, as a reader of version 6 would have read a public
issuer's token as internal. Live during an update that moves the version, dormant afterwards. What makes it real: a job whose exchange and whose
package requests reach replicas of different releases while the update rolls; it fails and runs again.

### H-2572 · A write from a CI system that asserts no protection trusts the branch rules at the provider

Component: the rule of [R-CI-032](../spec/ci-federation.md#r-ci-032--writes-where-the-ci-system-asserts-no-protection), the owner's
decision of 2026-12-04 ([Q-CI-73](../spec/ci-federation.md#q-ci-73--a-write-where-the-ci-system-asserts-no-protection-pins-repository-and-branch)).
Subject: a write mapping on an issuer whose `protection_claim` is null (Bitbucket, CircleCI, Buildkite, Jenkins). The token says which
repository and branch a job ran on, not that the branch is protected, so the pinned repository ID and branch are all Quader checks.
Live once such a write mapping exists (built by package P1). What makes it real: anyone who can push the pinned branch at the provider, or open a pipeline on it, publishes through
the mapping. What bounds it: the pins (one repository by its immutable ID, one exact branch, the environment where the system has one),
the note saved with the mapping and shown in the mapping list and the CI view, and the provider's own branch rules.

### H-2573 · A write from a CI system that names no repository or branch trusts every pipeline that may use the pinned identity

Component: the second row of [R-CI-032](../spec/ci-federation.md#r-ci-032--writes-where-the-ci-system-asserts-no-protection), the
owner's decision of 2026-12-04 ([Q-CI-86](../spec/ci-federation.md#q-ci-86--a-write-where-the-token-names-no-repository-or-branch-pins-the-identity)).
Subject: a write mapping on an Azure DevOps (Entra) or Kubernetes service-account issuer. The token names a service connection, or a
namespace and service account, never a repository or a branch. Live once such a write mapping exists (built by package P1). What makes it real: anyone who can run a pipeline under that service connection, or a pod in that namespace
with that service account, publishes through the mapping. What bounds it: the pin on the identity's ID, the note shown with the mapping,
and the provider's own checks on who may use the connection or create pods in the namespace.

### H-2574 · Every job of a private issuer reads, including jobs of projects created later

Component: the `every-job` tier of [R-CI-039](../spec/ci-federation.md#r-ci-039--every-job-of-an-issuer-reads)
([Q-CI-87](../spec/ci-federation.md#q-ci-87--every-valid-job-of-a-private-issuer-may-read-a-set-of-repositories-named-once)). Subject:
an `every-job` mapping. Every valid job of the issuer reads what the mapping names, and, being an internal subject, every `internal`
repository ([H-1052](visibility.md#h-1052--a-technical-token-or-a-private-cis-token-reads-every-internal-repository-not-only-what-it-was-made-for)).
Live once such a mapping exists (built by package P7: [mappings_every_job.go](../../internal/ci/mappings_every_job.go)). What makes it real: anyone who may create a project or
run a pipeline on that instance, today or later, reads through it. What bounds it: the mapping is refused on a public issuer, so it
exists only where an administrator set `public_issuer: false` under its criterion (R-CI-005), and it grants `read` only; the issuer page
shows it above the mappings with the sentence that a private issuer's token also reads every `internal` repository, and its create, replace and
delete are audited as any mapping's (`ci.mapping.created`, `.updated`, `.deleted` with the tier `every-job`).

### H-2575 · A mapping's labels are what its writer says, not what the provider says

Component: the labels of [R-CI-038](../spec/ci-federation.md#r-ci-038--picking-a-pipeline-at-the-provider)
([Q-CI-84](../spec/ci-federation.md#q-ci-84--the-picker-stores-display-labels-beside-the-ids)). Subject: every mapping that carries
labels. The picker writes `repository_id = 812734 (acme/app)` from what the provider listed, but the API takes any text a writer sends,
and the provider may rename the repository later; the label is never evaluated, the ID decides. Live once a mapping carries labels.
What makes it real: a writer of the mapping (`ci:write`, or an Owner of the project for the project's tier) who sends a label naming
another repository, or a rename at the provider, misleads a reader of the list or the CI view about which repository the pin names.
What bounds it: only those who may change the mapping's grants write its labels, the ID stands beside the label wherever it is shown,
and a pick writes the label again.

### H-2856 · Whoever controls a delegate group writes the delegation's mappings

Component: the delegate of [R-CI-023](../spec/ci-federation.md#r-ci-023--delegated-mapping-management) and its admission
(`ciDelegateAdmits`, [Q-CI-94](../spec/ci-federation.md#q-ci-94--a-delegated-mapping-is-named-in-its-delegations-tier-and-its-delegate-is-admitted-by-the-declaration)).
Subject: a delegation whose delegate is a group. Every member of the group, through a session or an `admin: true` token, creates,
changes and deletes the mappings of the delegation's tier, and so decides which pipelines of the delegation's CI repositories get which
of its grants; for a group of the identity provider, whoever controls its members there does (as for a project's administrators,
[H-394](../spec/authorization.md#h-394--whoever-controls-a-project-administrator-group-administers-the-project)). Live once a delegation
names a group. What makes it real: a member added at the identity provider, or a stolen session of a member. What bounds it: the
delegation's bounds, proven at every save (only its CI IDs, its repositories, its actions, its lifetime; no policy, no group), the
protection rules of R-CI-011 for a write, the events of every save with the member as the actor, and an administrator who names a
user instead of a group where one person should decide.

### H-2857 · A Maintainer's mapping outlives the Maintainer's role

Component: the project tier's mappings written by a Maintainer ([Q-CI-97](../spec/ci-federation.md#q-ci-97--a-projects-maintainers-write-its-ci-mappings-within-their-own-rights), [Q-CI-98](../spec/ci-federation.md#q-ci-98--what-a-maintainers-own-rights-are-at-the-save-and-what-it-may-change)). Subject: a mapping
whose creator later leaves the project, is lowered to Developer or Reader, or loses the token through which it wrote it. The mapping
keeps granting what its creator held at the save, as an Owner's mapping does after its Owner leaves: a mapping is a credential of the
pipeline, not of the person, and its save proved the bound once. Live for every Maintainer's mapping since 2026-12-08. What makes it
real: a Maintainer who leaves the project and whose pipelines keep publishing, or a person removed for cause whose mapping is not
reviewed. What bounds it: the mapping grants only on the project's repositories and only what its creator held; the project's list
shows its creator under its name ("Created by …") to the Owners, who see, change and delete it; every save, change and delete is an audit event with
its actor; R-CI-010 and R-CI-011 still require the protection claim for a write.

### H-2858 · Whoever sets a job's group claim at the CI system chooses its claim groups

Component: `groups_from_claim` of [R-CI-024](../spec/ci-federation.md#r-ci-024--grants-derived-from-the-jobs-subject)
([Q-CI-102](../spec/ci-federation.md#q-ci-102--groups-from-a-claim-render-each-element-and-need-an-anchored-allow-list)). Subject: a
system mapping that names the kind on a private issuer. The claim lists the CI-side groups of the person who triggered the job, so
whoever can join or create a CI-side group whose rendered name is an existing Quader group that `allowed` matches gives that person's
jobs the group's grants: a guest membership, a group created under a free path where users may create top-level groups, or two paths
that `slug` renders alike (`a/b` and `a-b`). Live once such a mapping is saved. What makes it real: a CI instance where people other
than trusted ones create groups or are invited into them, and a broad `allowed` (`gitlab-*`) over valuable groups. What bounds it: the
kind is refused on a public issuer and an issuer with it does not become public; only an existing Quader group counts, compared
literally; `allowed` needs a literal character; a mapping that fails a write rule gives read only (`DerivedReadOnly`); the issuance
record lists each group taken from the claim (`fromClaim`) and each name ignored with its reason.

### H-2859 · A triggering user's bound is the rights of whoever the CI system names

Component: `triggering_user` of [R-CI-024](../spec/ci-federation.md#r-ci-024--grants-derived-from-the-jobs-subject) and its bound
([Q-AUTHZ-421](../spec/authorization.md#q-authz-421--the-triggering-user-bounds-each-contribution-it-is-frozen-for)). Subject: a mapping
that names a triggering user. The bound uses the user the job's actor-ID claim names, and a CI system names its own choice: a schedule's
owner, a trigger token's owner, the person who plays a manual job or retries one, a Maintainer who runs a fork's merge-request pipeline.
That person's rights, not those of whoever caused the change, bound the job. Live for every mapping with the kind. What makes it real: a
mapping that relies on the bound as its only protection of a write, for example with `allowUnprotectedRefs`, where a person with few
rights gets a pipeline run as one with many. What bounds it: the bound only narrows, so the job never exceeds the mapping's grant; a
write still needs the protection claim of R-CI-011 unless the mapping opts out; a fork's pipeline gets no token (R-CI-012); the
issuance record names the user.

### H-2860 · `if_unknown: mapping_only` gives the whole mapping to a job whose user Quader does not know

Component: `if_unknown` of `triggering_user`
([Q-CI-103](../spec/ci-federation.md#q-ci-103--the-triggering-user-is-named-by-a-configured-login-provider-and-refuses-by-default),
[Q-CI-105](../spec/ci-federation.md#q-ci-105--the-exchange-resolves-the-triggering-user-in-its-transaction-and-refuses-per-tier)).
Subject: a mapping saved with `mapping_only`. A job whose actor ID links to no Quader user gets the mapping's grant without a bound: a
person who never signed in, one whose account was deleted, or one who unlinked the login identity. Deleting a person's account
therefore widens what that person's next jobs get. Dormant under the default `deny`; live once an administrator chooses
`mapping_only`. What makes it real: a mapping whose grant is wider than what most people who trigger it hold. What bounds it: a
disabled user is refused under either value; a user deleted while a token lives bounds that token to nothing (Q-AUTH-666); the
exchange's audit event and the issuance record say whether a contribution is bound (`triggeringUserBound`).

### H-3565 · A project's pipeline can give lasting access in its project

Component: the Owner role of a project's provisioning choice ([R-CI-041](../spec/ci-federation.md#r-ci-041--a-projects-owner-chooses-a-pipeline-that-provisions-the-project),
[Q-CI-143](../spec/ci-federation.md#q-ci-143--a-projects-choice-administers-its-project-with-the-owners-role-on-the-declared-operations)).
Subject: the token adds members and Owners to the project, writes its policies, CI mappings and project service accounts. What it grants
outlives the token and the choice: a person it made Owner stays Owner after the choice's writer leaves, and that Owner's own choice then
works. Live for every project choice since 2026-12-14. What makes it real: a change to the pipeline's configuration that nobody reviews
(H-3566). What bounds it: the project alone, never another project or the installation; the audit names the job of every such write
(Q-AUTHZ-447); the project's members page shows every Owner.

### H-3566 · Whoever may push the pinned branch acts as the project's Owner

Component: the pins of a project's choice (Q-CI-122) and its writer's role (Q-CI-141). Subject: a person who may push to or merge into the
pinned branch at the CI system, who may be no Owner in Quader, perhaps no member at all, changes what the pipeline applies with the
Owner role of the choice's writer. Quader sees the job's claims, not who wrote the change: branch protection, required reviews and an
environment's approval are the CI system's. Live for every project choice; one without an environment pin lets every job of the branch do
it when it asks for `admin`. What makes it real: a branch whose protection allows a push without review, in a repository whose
contributors are not the project's Owners.
