# CI OIDC federation

Spec [ci-federation.md](../spec/ci-federation.md) (R-CI-001 to R-CI-041), beta phase 5 (M4) for GitLab. The page is the contract between the work packages
that build the federation in parallel, in the shape of [projects.md](projects.md). The decisions behind it are
[Q-CI-17 to Q-CI-22, Q-CI-26, from W2 Q-CI-27 to Q-CI-29, from W3 Q-CI-35 to Q-CI-37, from W5 Q-CI-38 to Q-CI-40, from W4 Q-CI-41 to Q-CI-43 and, from the fix wave A of the security audit, Q-CI-47 to Q-CI-51](../decisions.md) with [ADR-147](../decisions.md#adr-147--a-ci-token-carries-its-frozen-grants-in-its-cache-entry-and-the-management-api-refuses-ci-tokens-by-default).

Status: built. W1 (issuers and keys, [below](#w1-issuers-and-signing-keys)), W2 (the claim engine, the subject-token
validation and the shared JWS leaf, [below](#w2-the-claim-engine-and-the-validation)), W3 (the mappings, the dry run and the snippet,
[below](#w3-the-mappings)), W4 (the token exchange, [below](#w4-the-exchange)), W5 (CI tokens at use time, [below](#w5-use-time)) and W6
(the admin UI) and W7 ([below](#w7-the-end-to-end-tests-on-kind)) are built. The issuer double the tests exchange against is
test/oidcstub. Specified and not built: the picker (R-CI-038, package P5); each package adds its section here. The issuers available
to projects (R-CI-035) are built by package P2 ([below](#issuers-available-to-projects-package-p2)), the CI view (R-CI-036) by package
P3 ([below](#the-ci-view-package-p3)), the provider connections (R-CI-037) by package P4 and the read of every job of an issuer
(R-CI-039) by package P7 ([below](#p7-every-job-of-an-issuer-reads)). The CI systems beside GitLab
(R-CI-031 to R-CI-034) are built by package P1 ([below](#p1-ci-systems-beside-gitlab)), which also removed the code of the withdrawn
R-CI-022. The delegations of mappings (R-CI-023) are built in the server, the API and the screens ([below](#delegations-of-mappings-r-ci-023));
Of R-CI-024, package P1 built the model and the save rules ([below](#derived-grants-r-ci-024-package-p1-the-model-and-the-save-rules)) and package P2 the
exchange ([below](#derived-grants-r-ci-024-package-p2-the-exchange)), package P3 use time and the API ([below](#derived-grants-r-ci-024-package-p3-use-time-and-the-api)) and
package P4 the screens ([web-ui.md](web-ui.md#ci-identity)). The provisioning pipeline (R-CI-040) is built in its server and API by
package TFP-1 ([below](#tfp-1-the-provisioning-pipeline-r-ci-040)), its screen by package TFP-2
([below](#tfp-2-the-screen-provisioning-pipelines)); a project's provisioning pipeline (R-CI-041) and the delegate's snippet
(R-CI-027) by package RS-19 ([below](#rs-19-a-projects-provisioning-pipeline-r-ci-041)).

## What has to be in your head

- **Two kinds of work, two kinds of package.** The pure parts (conditions, glob, templates, grants, the scope grammar, the save-time rules, the
  validation of a subject token) are leaves with no I/O ([claims](../../internal/ci/claims), [subject](../../internal/ci/subject),
  [reason](../../internal/ci/reason)); the exchange, the dry run and a save evaluate one implementation. The services are in
  [internal/ci](../../internal/ci) behind interfaces, wired in [wire_ci.go](../../internal/app/wire_ci.go): every role builds the
  issuers, the mappings, the revoker and the issuances (step `wireCI`), a role with a client listener the exchange (step
  `wireCIExchange`, area `ci_exchange`, which takes the two limiters of the limits area).
- **PostgreSQL decides.** Issuers, mappings, key sets, the replay set and the issuance records are rows; replicas hold in-process copies
  invalidated through the areas `ci_mappings` and `ci_issuer_keys`; the exchange re-reads issuer and mappings `FOR SHARE` and compares
  `version` and `mappings_version` (Q-CI-15); Valkey holds only the two limiters' counters (R-CI-029).
- **A CI token carries its frozen grants** (Q-CI-17): `claims.Frozen` is written to `api_token.ci_context` by the exchange, read into the token
  cache entry, and travels `token.Info.CI` → `auth.Result.CI` → `caller.Principal.CI` → `authz.Subject.CI`. It is per contributing mapping
  (Q-CI-17 as amended 2026-11-02): `Frozen.Contributions` holds one `claims.FrozenMapping` per tier that matched, with its tier, its project
  (key and ID) for a project tier, its groups by principal ID, its inline grants, its mapping's `GrantVersion` and its own
  `ExpiresAt`. Policy and group grants stay live through the principal set
  (`Subject.Mappings`, each contribution's `Groups`); the derived principals of R-CI-024 are frozen by ID beside them (`TriggeringUser`,
  `ServiceAccounts`, `ClaimGroups`, `DerivedReadOnly`). The JSON is versioned (`claims.FrozenVersion` 6, with `AuthzEpoch`);
  `claims.DecodeFrozen` reads version 6 only ([below](#issued-tokens-follow-a-narrowing)).
- **Each contribution is its tier's** (Q-CI-47, [below](#fix-wave-a-tier-isolation-and-issuer-hardening)). The token belongs to the system tier's
  contributing mapping, else to the longest-lived project contribution (`tokenOwner`); a project's render failure, `max_ttl_seconds` and disable or
  delete reach its own contribution only, and the evaluator drops a contribution after its `ExpiresAt` and once an index at least as fresh as the
  bundle's `AuthzEpoch` no longer holds its mapping as active (`Index.CIGrants`).
- **The management API refuses CI tokens by default** (Q-CI-18): `ciGate` in [authorize.go](../../internal/api/v1/authorize.go); only public operations,
  the action form and `x-quader-ci: admitted` (`GET` and `DELETE /tokens/current`) admit one. Package protocols and `/files/…` are outside that table.
- **Tiers.** First match inside a tier, union across tiers (R-CI-009). The tier `system` is the administrators'; a project's Owners manage the tier
  `project:<key>` (Q-CI-26), bounded like project policies: inline grants over the project's repositories (the contribution's `Project` makes the evaluator
  compile them against those only), the project's own policies, no groups, never `manage`. A mapping is named within its issuer's tier: `ci_mappings.name` is
  the bare name under `UNIQUE (issuer_id, tier, name)`, the principal is `<issuer>/<name>` for the system tier and `<issuer>/<projectKey>/<name>` for a project's
  (Q-AUTHZ-214; `Mapping.PrincipalName`, `claims.MappingRef(issuer, project, name)`), and the exchange and the issuance filters write a project's mapping as
  `<projectKey>/<name>` (`Mapping.ShortName`). Issuers are the system administrators' and the Helm values' (`ci.issuers`, Q-CI-16); a project Owner lists them
  read-only. A delegation's tier `delegation:<id>` (R-CI-023) is the delegate's: inline grants only, within the delegation's bounds, principal
  `<issuer>/delegation:<id>/<name>`, short name `delegation:<id>/<name>` ([below](#delegations-of-mappings-r-ci-023)).
- **One selector grammar.** `claims` has no grammar of its own: `claims/selector.go` reads every selector with `qname.ParseSelector` in a context
  (R-CI-007, Q-AUTHZ-216). The scope items of the exchange and the grants of a system mapping are instance selectors (`<projectGlob>/<keyGlob>[:<format>]`,
  `@any…`); the grants of a project mapping are bare keys of the project. A bare key in an instance context is `scope_malformed` in the exchange and
  `invalid_pattern` at the save of a mapping, a qualified one in a project's mapping `invalid_pattern`; a template is read with a stand-in for each
  substitution (`Template.Skeleton`), so a template of the wrong shape is refused at the save. `Freeze` writes the selectors of a project mapping in their instance
  form (`instanceForm`: `npm-*` becomes `web/npm-*`, `@any` becomes `web/*`), so the token carries one grammar and the engine and `NarrowFrozen` read it alike.
- **Stored JSON is the wire JSON.** `ci_mappings.match`, `.grants`, `.options` hold the lowerCamelCase forms of the `claims` types.
- **No attribution, no vendor names** in anything the work packages write; the decider of design questions is "the development agent".

## The contracts

### Schema (migrations 00026 to 00031)

| File | What |
|---|---|
| [00026_ci_oidc.sql](../../internal/meta/postgres/migrations/00026_ci_oidc.sql) | `ci_issuers`, `ci_issuer_keys`, `ci_mappings` (with `tier`, `project_id`, the bare `name` unique per `(issuer_id, tier)`), `ci_subject_token_uses`, `ci_token_issuances`; the epoch rows of `ci_mappings` and `ci_issuer_keys`; `package_owner.ci_issuer_id → ci_issuers` `NOT VALID` |
| [00027](../../internal/meta/postgres/migrations/00027_ci_oidc_owner_index.sql), [00028](../../internal/meta/postgres/migrations/00028_ci_oidc_validate.sql) | the index `CONCURRENTLY`, the validation (R-HA-018) |
| [00029](../../internal/meta/postgres/migrations/00029_ci_issuances_issued_index.sql), [00030](../../internal/meta/postgres/migrations/00030_ci_issuances_issuer_index.sql), [00031](../../internal/meta/postgres/migrations/00031_ci_issuances_contributions_index.sql) | the three indexes of the issuance statements, each its own `CONCURRENTLY` step (Q-CI-53): `(issued_at DESC, token_id DESC)`, `(issuer_id, issued_at DESC, token_id DESC)`, a GIN on `grants -> 'contributions'`; none on `audit_event` (it is partitioned) |
| the migration `ci_bounds` in [migrations](../../internal/meta/postgres/migrations) | `CHECK (clock_skew >= 0)` on `ci_issuers` and `CHECK (max_ttl > 0)` on `ci_issuers` and `ci_mappings`, `NULL` being unbounded (Q-CI-69) |
| [00220_ci_delegations.sql](../../internal/meta/postgres/migrations/00220_ci_delegations.sql) | `ci_delegations` (R-CI-023), the foreign key of `ci_mappings.delegation_id` (`ON DELETE RESTRICT`) with the check that the tier names it, and the principal name `<issuer>/delegation:<id>/<mapping>` |
| [tables_ci.go](../../internal/meta/postgres/tables_ci.go) | export classes (`ci_issuer_keys` transient, the rest data) and the revision columns `ci_issuers.version`, `.mappings_version`, `ci_mappings.version`, `.grant_version`, `ci_delegations.version` |

Deviations from the spec's data models are Q-CI-20 and Q-CI-26: no key on `ci_token_issuances.token_id`, `ON DELETE CASCADE` on its issuer, `project_id` on mappings.
Queries (one file per work package; add yours there, `make generate`): [ci_issuers.sql](../../internal/meta/postgres/queries/ci_issuers.sql) (W1),
[ci_mappings.sql](../../internal/meta/postgres/queries/ci_mappings.sql) (W3), [ci_exchange.sql](../../internal/meta/postgres/queries/ci_exchange.sql) (W4),
[ci_issuances.sql](../../internal/meta/postgres/queries/ci_issuances.sql) (W5). Plain Go types only (no `pgtype`): nullable columns are `COALESCE`d, optional
values are `NULLIF(text, '')` or `0`. [TestCIMigration](../../test/integration/postgres/ci_test.go) runs each statement against the schema.

### Packages

| Where | What |
|---|---|
| [internal/ci/reason](../../internal/ci/reason/reason.go) | every `reason` of R-CI-008 (`Reason.OAuth()` gives status and OAuth `error`), every management `code`, the warnings |
| [internal/ci/claims](../../internal/ci/claims) | `Claims` (normalization), `Roles` (`ForkPipeline`, `Snapshot`, the identity, P1), `Node` (parse, `Validate`, `Evaluate` with `LeafResult` trace, `Pins`), `GlobValid`, `GlobMatch`, `Template`, `Spec`, `InlineGrant`, `Rendered`, `Options`, `Frozen`, `FrozenMapping`, `Freeze`, `DecodeFrozen`, `ParseScope`, `Narrow`, `NarrowFrozen`, `FormatScope`, `Check` (save-time rules; `IssuerFacts.Project`) (built, W2) |
| [internal/ci/subject](../../internal/ci/subject/subject.go) | `Parse` (steps 1, 2, 3 shape, 4), `CheckIssuer` (step 5 for the caller's lookup) and `Unverified.Verify` (3 alg and typ, 6 to 9); `Settings`, `Key`, `KeySource` (the unknown-`kid` protocol is the key source's), `Failure` (built, W2) |
| [internal/ci](../../internal/ci) | types (`Issuer`, `IssuerInput`, `KeyStatus`, `Mapping`, `MappingInput`, `MappingOptions`, `MappingSet`, `Issuance`, `IssuanceFilter`, `EvaluateRequest`, `EvaluateResult`), the interfaces `Issuers` (W1), `Mappings` (W3), `Exchanger` (W4, built: `ExchangeService`), `Revoker`, `Issuances` (W5, built: `TokenRevoker`, `IssuanceStore`), `Select`, `ComputeTTL`, `Metrics`, `DeclaredFromConfig`; `NotImplemented` for a service option left nil |
| [internal/auth/jws](../../internal/auth/jws) | the compact-JWS verifier and JWK sets the login, the key store and the CI validation share (Q-CI-19, Q-CI-42): `Parse`, `Token.VerifyWith`, `Fits`, `ParseJWKS` with the report of ignored keys (the one implementation of R-CI-003's key rules), `SelectKey` (the login's), `Candidates` (the key store's), `DecodeObject` (also the exchange's JSON body) (built, W2) |

### Token and evaluation seam (the part W4 and W5 share)

| Step | Where |
|---|---|
| W4 builds the bundle | `Frozen{Version: claims.FrozenVersion, Issuer, IssuerID, RepositoryID, RepositoryPath, AuthzEpoch}` (the repository of the normalised identity, P1) (the epoch of `CiExchangeClock`), then `Frozen.Add(claims.Freeze(identity, rendered))` per contributing mapping (`Contribution.Frozen`: the identity carries ref, ID, tier, project, group IDs and grant version) in evaluation order, then `claims.NarrowFrozen` with the request's `scope` items, then `ExpiresAt` = the clock's `now()` plus the window of `ComputeLifetime` for every contribution whose window is shorter than the token's; `Frozen.Check` before the write |
| W4 issues the token in the exchange transaction | `token.Service.IssueCITx(ctx, tx, token.CITRequest{OwnerID: the owner's principal (tokenOwner), Frozen, Scope, TTL, Claims, Source})` in [cit.go](../../internal/auth/token/cit.go) (built by W5): `created_via` `ci-exchange`, the owner read `FOR SHARE` and checked active and of kind `ci_mapping`, the expiry the database clock plus `TTL` (1 s to `auth.tokens.cit.max_ttl`), `Frozen.Check` before the write, `token.created` with `ciIssuer`, `ciMappings`, `ciClaims`; no user token list, no per-principal limit; the issuance record is written beside it (`CiExchangeInsertIssuance`) with `grants` = the same bundle and `expires_us` = `CITIssued.ExpiresAt` |
| the validator reads it | `Service.load` decodes `ci_context` into `Info.CI` for type `cit` with `claims.DecodeFrozen` (built, W5): a missing bundle, another version and an inconsistent bundle are storage faults, never an acceptance |
| the stage and the chain pass it on | `auth.Result.CI`, `Principal.CI` and `Principal.Mappings` ([m1_convert.go](../../internal/app/m1_convert.go)), `authz.Subject.CI` ([edge/subject.go](../../internal/api/edge/subject.go)) (done) |
| W5: the evaluator (built) | [authz/ci.go](../../internal/authz/ci.go): `Index.CIGrants(sub)` resolves the contributions against the index and leaves out those `ciContributes` refuses (ended, or of a mapping the index no longer holds as active, Q-CI-47), `ciGrantedBy` in `allowedAction`, `ciReadShape` in `readShape`, `Subject.CIProject()`; [below](#w5-use-time) |
| W5: ownership (built) | [ownership_ci.go](../../internal/authz/ownership_ci.go): the owner operations accept `ci:<issuer>:repo:<id>` (the issuer by name), `ownerOfRow` shows the issuer name, `keyFor` and `ciFacts` add the project identity, the check of a `bind_project` write and its claim, `ci.package_ownership.*` |
| W5: revocation (built) | [revoke.go](../../internal/ci/revoke.go): `Revoker` (mapping, issuer, bulk), the reasons of the token table (Q-CI-38), `ci.token.revoked` with the journal entry; the token service adds the causes `single` and `self` |

### API

[ci_services.go](../../internal/api/v1/ci_services.go) holds `CIServices`; one handler file per work package:
[ci_issuers_api.go](../../internal/api/v1/ci_issuers_api.go) (W1), [ci_mappings_api.go](../../internal/api/v1/ci_mappings_api.go) and
[ci_snippets_api.go](../../internal/api/v1/ci_snippets_api.go) (W3), [ci_exchange.go](../../internal/api/v1/ci_exchange.go) (W4),
[ci_issuances_api.go](../../internal/api/v1/ci_issuances_api.go) (W5), [ci_project_api.go](../../internal/api/v1/ci_project_api.go) (the project routes of the
tier `project:<projectKey>`, the work behind them W1, W3, W5). Declarations: `ci:read` and `ci:write` (recent authentication on create, replace, delete),
`tokens:read` and `tokens:revoke` (Q-CI-22); the project routes add `project: path.projectKey` and `projectRole: maintainer` (a Maintainer or an Owner, Q-CI-97; the create, replace and
delete pass a Maintainer's own rights to the service, `Server.ownRights`, Q-CI-98); the exchange is `public: true` with `security: []`.

| Operation | Path | Package |
|---|---|---|
| issuers | `GET/POST /ci/issuers`, `GET/PUT/DELETE /ci/issuers/{name}`, `GET …/keys`, `POST …/keys/refresh` | W1 |
| mappings, dry run, snippet | `…/ci/issuers/{issuer}/mappings[/{name}]`, `POST …/evaluate`, `GET …/snippets/{kind}`; `?tier=delegation:<id>` for a delegation's tier | W3, R-CI-023 |
| delegations | `GET/POST /ci/issuers/{issuer}/delegations`, `GET/PUT/DELETE …/delegations/{id}` | R-CI-023 |
| issuances | `GET /ci/issuances[/{tokenId}]`, `POST /ci/issuances/revoke` | W5 |
| exchange | `POST /api/v1/auth/oidc/token` | W4 |
| a project's | `/projects/{key}/ci/issuers`, `…/ci/mappings[/{issuer}/{name}]`, `…/ci/issuers/{issuer}/evaluate`, `…/ci/issuances` | W1, W3, W5 |

The exchange needs no work in the stage (it answers the anonymous principal for the route, `isExchangeRoute`); the general API rate limit
skips the route (`ExchangePath` in `limitedPath`, [ratelimit.go](../../internal/api/v1/ratelimit.go)), which has the limiters of R-CI-021 of
its own, and every answer but the 404 of a switched-off exchange and the router's 405 is in the OAuth shape ([below](#w4-the-exchange)).

### Configuration, coordination, audit

| Where | What |
|---|---|
| [config/ci.go](../../internal/config/ci.go) | every `ci.*` key with its default; refusals: `ci.token.max_ttl` above `auth.tokens.cit.max_ttl` (both keys named), `ci.mappings.max_per_project` above `ci.mappings.max_per_issuer`, `ci.replay.retention_after_expiry` below 1 m, a declared issuer's `max_ttl_seconds` outside `ci.token.min_ttl` to `ci.token.max_ttl`, the retired `ci.exchange.rate_limit.per_issuer_per_second` (file and environment, names the replacements), a declared issuer's kind outside `gitlab`, `github`, `bitbucket`, `generic` and a recipe or role claim on a named kind; `ci.issuers` (list elements now hold pointers to scalars and string lists, [schema.go](../../internal/config/schema.go)); `quader migrate` calls `ApplyDeclared` always ([migrate_declared.go](../../internal/app/migrate_declared.go)) |
| [cluster/areas.go](../../internal/cluster/areas.go) | `ci_mappings`, `ci_issuer_keys` |
| [app/wire_ci.go](../../internal/app/wire_ci.go) | the services (`wireCI`), the exchange (`wireCIExchange`, a component whose flush writes the denial counts at shutdown), limiters `ci_exchange_address` and `ci_exchange_subject` (cluster scope, held in `limitsArea`), tasks `ci-keys-refresh` `*/5 * * * *`, `ci-replay-cleanup` `7 * * * *`, `ci-issuance-retention` `40 3 * * *` (exclusive; a not-implemented answer is a success), the metrics and the two database gauges |
| [audit/events_ci.go](../../internal/audit/events_ci.go) | the events of R-CI-020, categories and modes in Q-CI-22; journal flag on `ci.token.revoked` and the `.updated`, `.disabled`, `.deleted` events of issuers and mappings; the record schema has `project` |
| [errs/codes.go](../../internal/errs/codes.go) | `>>> M4 ci`: `ci_not_implemented` and the management codes |

## Work packages

| Package | Builds | Files it owns |
|---|---|---|
| **W1** issuers and keys (built) | R-CI-001 to R-CI-003, R-CI-005, Q-CI-16; the issuer, key and `Choices` operations; `ApplyDeclared` (migrate: call it always); `ci-keys-refresh`; the key source | `internal/ci/issuers*.go`, `keys*.go`, `ci_issuers_api.go`, `queries/ci_issuers.sql`, the issuer part of `wire_ci.go`, `migrate_declared.go` |
| **W2** claim engine and validation (built) | R-CI-004, R-CI-010 to R-CI-014, the save-time rules and warnings; `internal/auth/jws`; [what it built and the contract changes](#w2-the-claim-engine-and-the-validation) | `internal/ci/claims/**`, `internal/ci/subject/**`, `internal/auth/jws/**`, `internal/auth/oidc/jws*.go` |
| **W3** mappings (built) | store, principals, `mappings_version`, R-CI-009, the system and the project routes, the project bounds, the dry run, `Select`, the snippet; `project_not_empty` for a project with mappings; [what it built and the contract changes](#w3-the-mappings) | `internal/ci/mappings*.go`, `select.go`, `ci_mappings_api.go`, `ci_snippets_api.go`, `queries/ci_mappings.sql`, `internal/project` (the delete check) |
| **W4** exchange (built) | R-CI-007, R-CI-008, R-CI-016, R-CI-018, R-CI-021, the issuance write; calls `IssueCITx`; [what it built and the contract changes](#w4-the-exchange) | `internal/ci/exchange*.go`, `ttl.go`, `ci_exchange.go`, `queries/ci_exchange.sql`, the exchange part of `wire_ci.go`, `internal/authz/ci_scope.go` |
| **W5** use time (built) | R-AUTHZ-014 in the evaluator, R-CI-015 ownership, R-CI-017 revocation, issuances (also a project's), bulk revoke, the two retention tasks, `quader_ci_tokens_active`; `IssueCITx` (moved from W4); [what it built](#w5-use-time) | `internal/authz/ci.go`, `ownership_ci.go` and the CI parts of `ownership.go`, `internal/ci/revoke*.go`, `issuances*.go`, `internal/auth/token/cit.go`, `ci_issuances_api.go` and the issuance part of `ci_project_api.go`, `queries/ci_issuances.sql` |
| **W6** admin UI (built) | R-UI-035, R-UI-036, the issuances tab, the project's CI screens (see [web-ui.md](web-ui.md#ci-identity)); the browser journey `13-ci` is W7's | `web/**` |
| **W7** tests and e2e (built) | the acceptance criteria of R-CI-001 to R-CI-030 against the issuer double (test/oidcstub) | `test/integration/ci/**`, `test/e2e/**` |

Order: W2 first (pure), then W1 and W3, then W4, then W5 and W6; W7 throughout.

### The manual pages

[administer/ci-systems.md](../manual/administer/ci-systems.md) holds the administrator's side (the exchange, registering a CI system
by kind and host, availability to projects, issuances, revocation, every refusal reason);
[use/ci-pipelines.md](../manual/use/ci-pipelines.md) the Owner's (how mappings are evaluated, the save refusals, the claims each CI
system pins and the notes of R-CI-032, a publish and a read mapping, the dry run); and [use/ci-jobs.md](../manual/use/ci-jobs.md)
the job's (the exchange script, `scope`, npm and NuGet, the closing revocation, one section per named kind with its job file and one
per recipe with its issuer values and job side). A new profile or recipe adds its row to the pin table of `use/ci-pipelines.md` and
its section to `use/ci-jobs.md`. The fields of an issuer and the `ci.*` keys are in the generated reference: an issuer field's meaning and
default are the `doc` tag of `config.CIIssuer` ([ci.go](../../internal/config/ci.go)), so a change of a field updates that tag and
`go generate ./internal/config ./internal/manual`. A change of a documented path, code, default or rule updates the pages in the same
change.

## Tests that pass now

These contract tests carry their requirement IDs in comments, not in their names: they pin the contract and are no
evidence that a requirement is implemented (the coverage generator counts a named passing test as evidence, Q-ROAD-5);
the evidence comes from the tests of each work package.

| Test | What it pins |
|---|---|
| `TestACITokenIsRefusedOnTheManagementAPIByDefault`, `TestOnlyTheCurrentTokenOperationsAdmitACIToken` ([ci_gate_test.go](../../internal/api/v1/ci_gate_test.go)) | the gate |
| `TestTheCISectionDefaults`, `TestTheLifetimeCeilingIsOne`, `TestThePerIssuerBucketIsRetired`, `TestTheJobTokenFallbackIsRefusedByName` (R-CI-022, withdrawn, refused), `TestIssuersFromTheConfiguration` ([ci_test.go](../../internal/config/ci_test.go)) | defaults, refusals, declared issuers |
| `TestCIMigration` ([test/integration/postgres/ci_test.go](../../test/integration/postgres/ci_test.go)) | schema, classes, areas, every CI statement |
| `TestDeclaredCIIssuersReachTheMigrationJob` ([test/chart/ci_test.go](../../test/chart/ci_test.go)) | `config.ci.*` reaches the migration Job and the replicas |
| the document tests of [internal/api/v1](../../internal/api/v1) | declarations, recent authentication, reserved names, problem responses |

## W1: issuers and signing keys

Built in [internal/ci](../../internal/ci) (`issuers*.go`, `keys*.go`), [ci_issuers_api.go](../../internal/api/v1/ci_issuers_api.go),
[ci_issuers.sql](../../internal/meta/postgres/queries/ci_issuers.sql), [wire_ci.go](../../internal/app/wire_ci.go) and
[migrate_declared.go](../../internal/app/migrate_declared.go). The wiring is the step `wireCI` (area `ci`, every role): W3 to W5 replace
their member of `ciArea` there.

| What | Where |
|---|---|
| validation and defaults of an issuer (pure) | [issuers_validate.go](../../internal/ci/issuers_validate.go) |
| create, replace, delete, events, journal entries | [issuers_write.go](../../internal/ci/issuers_write.go) |
| `ApplyDeclared` (Q-CI-16): create or replace by name, disable the removed, stop with an error naming both on a clash; `quader migrate` calls it always | [issuers_declared.go](../../internal/ci/issuers_declared.go) |
| the key rules and the stored form (public members only, at most 100 keys) | [keys_jwks.go](../../internal/ci/keys_jwks.go) |
| discovery and key fetch through the outbound factory, failure classes | [keys_fetch.go](../../internal/ci/keys_fetch.go) |
| the write rule, the failure record, metrics | [keys_store.go](../../internal/ci/keys_store.go) |
| the copy, the unknown-kid protocol, the age check (`KeySource`) | [keys_source.go](../../internal/ci/keys_source.go) |
| status, forced refresh, the task `ci-keys-refresh` | [keys_task.go](../../internal/ci/keys_task.go) |

What the later work packages need to know:

- **The shape of a rule violation (Q-CI-30), for W3.** Every violation is in `errors[]` with its pointer and code; a rule the
  specification names by its code (`pin_required`, `catch_all_condition`, `priority_taken` is a 409, …) is also the problem's `code`
  (`validationError` in issuers_validate.go; `errs.E(errs.Invalid, <named code>, …, errs.WithFields(…))`). Any other violation is
  `validation_failed`.
- **`Mappings.DeleteForIssuerTx` (W3, built).** Added to the interface for the cascade of an issuer's deletion; W3's store deletes the
  mappings and their principals on the issuer's transaction, one `ci.mapping.deleted` each.
- **The revoker (W5).** `Issuers.Replace` (disable), `Delete` and `ApplyDeclared` (removal) call `Revoker.RevokeIssuerTx` in their
  transaction only when the issuer has a row in `ci_token_issuances`; the revoker is the real one (W5), so the tokens are revoked
  in the same transaction (the stub that answered 501 is gone).
- **The key source (W4).** `Issuers.KeySource(issuer).Keys(ctx, kid, alg)` returns `subject.ErrUnknownKey` and
  `subject.ErrKeysUnavailable`; a token without kid for an issuer with no stored set counts as an unknown kid. `Resolve` answers from
  the copy of all issuers; a miss or a disabled hit re-reads them at most once per replica and `cluster.epoch_poll_interval`
  (`rereadIssuers`, Q-CI-51), so an unknown `iss` costs at most one query per interval. The JWK rules are `jws.ParseJWKS`'s
  ([Q-CI-42](../spec/ci-federation.md#q-ci-42--one-implementation-of-the-key-rules-the-shared-leaf)): keys_jwks.go reduces a fetched set
  entry by entry with it (a usable key keeps its public members, an ignored one its `kid`, `kty`, `alg` and the reason) and reads the
  stored form with it again; the candidates of a token are `jws.Candidates`, so the key status and the validation cannot disagree.
- **The metric** `quader_ci_signing_keys_refresh_total{issuer,trigger,outcome}` is incremented by every fetch; the gauge
  `quader_ci_signing_keys_age_seconds` skips an issuer whose first fetch failed (the placeholder row, Q-CI-32).
- **Counting the reads of `ci_issuer_keys` in a test.** The test of the random-kid bound
  (`TestR_CI_003_ARotationCausesOneFetchAndRandomKidsCauseNone`) reads `pg_stat_user_tables`, which a backend fills late: it flushes
  its counts when a statement ends at least 1 s after its last flush, or after 1 s of idleness, so a replica backend that is
  polled every 500 ms lands them up to 1.5 s late. A test that measures a window waits `statsFlushWait` (2.5 s) before each
  reading, so the reads of the activity before the window are not counted inside it. A shorter wait makes the count drift by the
  reads of the previous step (exactly 10 for the rotation of that test).

## Pending criteria

Criteria that need something that is not built. The build tag `ci_pending` and its file `pending_test.go` are gone: W4 moved the last
of its tests into the run ([exchange_mappings_test.go](../../test/integration/ci/exchange_mappings_test.go), through the exchange). What
waits is listed here with what it waits for; none of it has a test behind a tag.

| Criterion | Needs |
|---|---|
| R-CI-030's drained cleanup over 100,000 rows (a node drained under the worker): W7 checks where the three tasks run, not a drain under one | a test with 100,000 expired rows and a worker node drained |

The tests of W1 itself are [test/integration/ci](../../test/integration/ci) (`issuers_test.go`, `keys_test.go`, `declared_test.go`,
`tasks_test.go`) and the unit tests of [internal/ci](../../internal/ci).

| `TestR_CI_004_*` of [subject_test.go](../../internal/ci/subject/subject_test.go) | every step of R-CI-004 with a failing token from the issuer double and its reason, the algorithm-confusion token (Q-CI-24), the audience and skew criteria, the step order, at most 10 keys without `kid` |
| `TestR_CI_004_*` of [jws_test.go](../../internal/auth/jws/jws_test.go), `TestTheKeyRulesOfAJWKSet` | every supported algorithm, `none` and HMAC never, key fit, no key from a header, the parser's refusals, R-CI-003's key rules and their reasons |
| `TestR_CI_010_*`, `TestR_CI_011_*`, `TestR_CI_012_*`, `TestR_CI_013_*`, `TestR_CI_014_*`, the scope tests `TestR_CI_007_*` (the IDs restored with the exchange), `TestR_AUTHZ_014_AnEscapedClaimMatchesOnlyItsLiteralName` ([internal/ci/claims](../../internal/ci/claims)) | the glob table, normalization, arrays, `null` and missing claims, `(a+)+$` (median under 1 ms without the race detector, the p99 with `QUADER_PERF_GATE=1`), the limits, the save-time rules and warnings, the fork classification, the grant specification, every template example and render error, the pure scope cases |
| the login's tests of [internal/auth/oidc](../../internal/auth/oidc) | unchanged and green on the shared verifier |

## W2: the claim engine and the validation

Built: the subject-token validation of R-CI-004, the claim engine of R-CI-010 to R-CI-014 with the save-time rules and the nine
warnings, the pure part of R-CI-007's scope grammar, and the shared leaf `internal/auth/jws` with the login moved onto it. Decided on the
way: [Q-CI-27](../spec/ci-federation.md#q-ci-27--the-reason-of-a-missing-or-malformed-time-claim) (the reason of a missing or malformed
time claim), [Q-CI-28](../spec/ci-federation.md#q-ci-28--what-a-condition-accepts-where-r-ci-010-sets-no-rule) (depth, numbers, glob
length, `ignoreCase`), [Q-CI-29](../spec/ci-federation.md#q-ci-29--what-a-template-substitution-may-render) (empty values, segments,
anchors), and the per-mapping bundle (Q-CI-17 as amended).

### Files

| File | Responsibility |
|---|---|
| [jws/parse.go](../../internal/auth/jws/parse.go) | `Parse` (three strict base64url parts, the header as a UTF-8 JSON object with unique members, `alg`, `kid` ≤ 256, no `crit`), `Token.Unsecured`, `DecodeObject` (no duplicate member names at any level, numbers as `json.Number`), the error classes with fixed details |
| [jws/verify.go](../../internal/auth/jws/verify.go) | the nine algorithms, `Supported`, `KeyType`, `Fits` (type, curve, RSA of 2048 to 8192 bits, the key's own `alg`), `Token.VerifyWith` |
| [jws/jwk.go](../../internal/auth/jws/jwk.go) | `ParseJWKS` with `Set.Ignored` and the stable reasons (`use_not_sig`, `key_ops_without_verify`, `unsupported_key_type`, `unsupported_curve`, `rsa_key_too_small`, `rsa_key_too_large`, `unsupported_algorithm`, `algorithm_key_mismatch`, `private_key_material`, `invalid_key_material`), `SelectKey`, `Candidates` |
| [oidc/jws.go](../../internal/auth/oidc/jws.go) | the login's names over the leaf; the login's behavior and tests are unchanged |
| [subject/subject.go](../../internal/ci/subject/subject.go) | `Parse`, `CheckIssuer`, `Unverified.Verify` and its steps |
| [claims/claims.go](../../internal/ci/claims/claims.go) | `Error`, normalization (`Normalized`, `First`), `Snapshot`, the three reasons the reason leaf does not name yet |
| [claims/condition.go](../../internal/ci/claims/condition.go), [evaluate.go](../../internal/ci/claims/evaluate.go) | the tree, `ParseCondition` (also `Node.UnmarshalJSON`), `Validate`, `Pins` (only a leaf without `ignoreCase`, `exact`, Q-CI-850), `RequiresProtectedRef`, `TestsPipelineSource`, `GuardedClaims`; `Evaluate` and the trace |
| [claims/glob.go](../../internal/ci/claims/glob.go), [regex.go](../../internal/ci/claims/regex.go) | the glob of R-CI-010 (greedy, at most the product of the lengths); RE2 anchored as `^(?:…)$` |
| [claims/template.go](../../internal/ci/claims/template.go) | the grammar, the filters, the contexts, `Anchored` |
| [claims/grants.go](../../internal/ci/claims/grants.go) | `Spec.Render`, `InlineGrant.ResolvedOwnership`, `Frozen`, `FrozenMapping`, `DecodeFrozen` |
| [claims/scope.go](../../internal/ci/claims/scope.go), [selector.go](../../internal/ci/claims/selector.go) | `ParseScope`, `Narrow`, `NarrowFrozen`, `FormatScope`, `Frozen.InlineScope`, `Freeze`; the selector grammar of R-AUTHZ-004 through `qname.ParseSelector` (a test holds the scope grammar equal to `authz.ValidateSelector`); `instanceForm`, `covers`, `disjoint` over instance selectors |
| [claims/check.go](../../internal/ci/claims/check.go) | `Check` and the warnings; `CheckInline`, its part on the inline grants (their number, then each), which the API asks before the path patterns, and `CheckNames`, the number of the policies and the groups, which the save asks before it looks a name up |
| [claims/own_rights.go](../../internal/ci/claims/own_rights.go) | `Rights`, `CheckOwnRights`: a Maintainer's project mapping within what it holds itself (R-CI-019, Q-CI-98), each member outside an `outside_own_rights` |

### What the other packages rely on

- **W1, the key source.** Build `subject.Key{KID, KTY, Alg, Public}` from `jws.ParseJWKS(body).Keys`; show `Set.Ignored` (kid, kty, alg,
  reason) in the key status. `jws.Candidates(keys, kid, alg, subject.MaxKeysWithoutKID)` is the selection of `KeySource.Keys`; a key that does
  not `Fits` the token is not a candidate, so a source that wants the refetch of R-CI-003 for such a key answers `ErrUnknownKey`. Verify
  answers `unknown_signing_key` when no returned key fits and `signature_invalid` when one fits and none verifies.
- **W3, the save.** Decode `match` with `claims.ParseCondition` (or `json.Unmarshal` into `Node`, the same rules) and prefix its pointers
  with `/match`; `Check`'s pointers are already relative to the body. Fill `SaveInput.Name` and `SaveInput.PolicyActions` (the actions the
  listed policies and groups give the mapping: `unprotected_write` and `unpinned_write` count them, `manage` among them is
  `action_not_allowed`). Store `Checked.Grants` and `Checked.Options` (resolved ownership). Whether a key selector
  of a project mapping is the project's (`repository_outside_project`) and whether policies and groups exist stay the service's.
- **W3, `Select`.** `Roles.ForkPipeline` (before any mapping), `Node.Evaluate` (the trace: `FailedLeaf` "" is the root leaf), `Spec.Render` (an `*Error`
  `grant_render_failed` whose pointer is relative to `grants`), and per contributing mapping `claims.Freeze`. `Selection.Rendered` of the
  contracts is the union; W3 and W4 keep the per-mapping rendering for the bundle.
- **W4, the exchange.** `subject.Parse(raw, ci.exchange.max_subject_token_bytes)`, the lookup by `Unverified.Issuer`, `subject.CheckIssuer`,
  `Verify`; `ErrKeysUnavailable` comes back as is (503). `claims.ParseScope` (`scope_malformed`), `NarrowFrozen` with `held` answering the
  policy and group grants and the selectors the text cannot decide (classes, format filters) from the index (`scope_not_granted`),
  `FormatScope` per mapping or `Frozen.InlineScope`, with the policy and group items in front. No `Detail` holds a claim value or token
  material, except the condition trace's, which quotes the claim values and belongs to the dry run and the audit event only.
- **The reason leaf.** `claims.ReasonInvalidPattern` and `ReasonInvalidValue` have the names of registered
  `errs` codes; they move to `internal/ci/reason` with the next change of that file.

### Contract changes

- `claims.SaveInput` gained `Name` (the project prefix needs it) and `PolicyActions` (the write rules count policy and group writes,
  which only the service can read).
- `claims.Frozen` is per contributing mapping (Q-CI-17 as amended): `Groups`, `Inline`, `Caps` and `Project` moved into
  `Contributions []FrozenMapping`; `Version`, `Add`, `Check`, `Groups()` and `DecodeFrozen` are new; `Frozen.HasCap` became
  `FrozenMapping.HasCap`. Nothing outside the package read the moved fields.
- Added: `subject.CheckIssuer`, `subject.DefaultMaxBytes`, `subject.JobTokenPrefix`, `claims.ApplyCaps`, `Freeze`, `NarrowFrozen`,
  `Frozen.InlineScope`, `ScopeItem.String`, `Action.Valid`, `InlineGrant.Writes`, `InlineGrant.ResolvedOwnership`, `MaxGlobLength`.
- The regular-expression memo of the first draft is not there: R-ARCH-032 allows no package-level `sync.Map`. Since Q-CI-49 the mapping set
  of a replica holds each condition compiled (`claims.CompileCondition`, object state of the set), so the exchange compiles nothing; the
  traced `Node.Evaluate` of the dry run compiles per evaluation.

### Fuzz targets

Run each locally for a minute (`-fuzztime 1m`); a failing input stays in the package's `testdata/fuzz`.

| Target | Package | What it holds |
|---|---|---|
| `FuzzR_CI_004_Parse` | `internal/auth/jws` | the parser never panics, errors are `ErrMalformed` with a fixed detail, an unsecured token never verifies |
| `FuzzR_CI_004_SubjectToken` | `internal/ci/subject` | Parse and Verify on arbitrary input: only the structural reasons from Parse, only 400 reasons from Verify, no foreign acceptance |
| `FuzzR_CI_010_Condition` | `internal/ci/claims` | parse, validate, evaluate, and the stored form parses back to itself |
| `FuzzR_CI_010_Glob` | `internal/ci/claims` | `GlobMatch` against an RE2 translation of the glob semantics |
| `FuzzR_CI_014_Template` | `internal/ci/claims` | parse and render in every context; only `template_invalid` and `grant_render_failed`; the length bound |

```sh
go test ./internal/ci/claims -run '^$' -fuzz '^FuzzR_CI_014_Template$' -fuzztime 1m
```

## W3: the mappings

Built: the mapping store with its principals and the issuer's `mappings_version`, the save-time rules of R-CI-010 to R-CI-014 on every
write, the policy binding of R-CI-013, the per-replica copy of the mapping sets, `Select`, the dry run, the snippet, the project tier
with its bounds and its routes, and the delete check of a project. Decided on the way:
[Q-CI-35](../spec/ci-federation.md#q-ci-35--what-a-mapping-save-writes-into-a-policys-principal-list) (what a save writes into a
policy's principal list),
[Q-CI-36](../spec/ci-federation.md#q-ci-36--what-the-dry-run-answers-where-it-cannot-know) (what the dry run answers where it cannot know),
[Q-CI-37](../spec/ci-federation.md#q-ci-37--the-edges-of-a-projects-mapping-the-policies-it-sees-the-project-lock-and-a-system-administrators-edit)
(the edges of a project's mapping).

### Files

| File | Responsibility |
|---|---|
| [mappings.go](../../internal/ci/mappings.go) | `MappingService`, `MappingsOptions`, `NewMappings`, the copy `CacheMappings` (key: issuer ID, area `ci_mappings`, `SafetyTTL` `ci.mappings.cache_safety_ttl`), the two notifies |
| [mappings_store.go](../../internal/ci/mappings_store.go) | row to `Mapping`, the stored forms (`grants` without `policies`), the record, `mappingEvent` with its journal entry, the PUT event rule |
| [mappings_validate.go](../../internal/ci/mappings_validate.go) | the shape rules, `mappingViolation` (the answer of Q-CI-30 with the named codes), the defaults |
| [mappings_read.go](../../internal/ci/mappings_read.go) | `List`, `Get`, `ListIn`, `GetIn`, `CountIn`, `Set`, `SetTx`; the policies are filled from the principal lists |
| [mappings_write.go](../../internal/ci/mappings_write.go) | `Create(In)`, `Replace(In)`, `Delete(In)`, `DeleteForIssuerTx`, the revocation, the principal's status; a Maintainer's bound (`tierRef.rights`, `withinOwnRights` on the body, `storedWithinOwnRights` on the mapping a replace or a delete changes) |
| [mappings_bind.go](../../internal/ci/mappings_bind.go) | the policies and groups of a save, `applyBindings`, the project's repositories |
| [mappings_evaluate.go](../../internal/ci/mappings_evaluate.go) | `Evaluate`, `EvaluateIn` |
| [mappings_snippet.go](../../internal/ci/mappings_snippet.go) | `Snippet`, `renderSnippet`; the hosts are those of `SnippetRequest.Hosts`, which `snippetHosts` of [ci_snippets_api.go](../../internal/api/v1/ci_snippets_api.go) picks (Q-EP-65420); `yamlString` writes every stored value that stands in the file as YAML (Q-CI-201) |
| [select.go](../../internal/ci/select.go) | `Select`, `Selection`, `Contribution`, `TraceEntry` (moved out of exchange.go) |
| [subject/times.go](../../internal/ci/subject/times.go) | `CheckTimes`, step 8 of R-CI-004 for a claim set, called by the dry run |
| [ci_mappings_api.go](../../internal/api/v1/ci_mappings_api.go), [ci_snippets_api.go](../../internal/api/v1/ci_snippets_api.go), [ci_project_api.go](../../internal/api/v1/ci_project_api.go) | the handlers; the condition goes through `claims.ParseCondition`, so the pointers of a violation are the body's |
| [ci_mappings.sql](../../internal/meta/postgres/queries/ci_mappings.sql) | the statements; `project.sql` counts `ci_mappings` for the project |

### The write

One READ COMMITTED transaction: the project row `FOR UPDATE` (a project's create only), the issuer row `FOR UPDATE`
(`lockIssuer`), the mapping, the policies named (`CiPoliciesLock`, in name order), then the rules (`check`: the policies and groups,
`claims.Check` with `SaveInput.PolicyActions` and `IssuerFacts.Project`, the project's repositories), the priority, the principal, the
row, the bindings, `CiIssuerBumpMappings` and `cluster.Notify` on `ci_mappings`, a create, enable, disable or delete also on `authz`
(`notifyMappingState`, Q-CI-47), and the event with the journal entry. A name is looked up in the issuer's tier only (`mappingByName(issuer, tier, name)`), so the same name may be a system mapping and a mapping of each project and a
taken name is 409 `already_exists` within its own tier; a project mapping lists the policies of its project by their name within the project (stored as
`<project>/<name>`, `storedPolicyName`). A name that exists is 409 `already_exists`, a priority held by another mapping of the tier 409
`priority_taken`, a limit 422 `mapping_limit_reached` (`ci.mappings.max_per_issuer`, or `ci.mappings.max_per_project` for a project's tier,
`checkProjectQuota`). A disable or delete revokes only when the mapping has a row in `ci_token_issuances` (`CiMappingHasIssuances`, bounded to unexpired records, Q-CI-53) and
then calls `Revoker.RevokeMappingTx` in the same transaction.

### What the other packages rely on

- **W4, the exchange.** `Mappings.Set(ctx, issuerID)` is the copy with the versions it was read at (read as: the issuer's counters first,
  then the rows, so a set is never labelled newer than it is); `SetTx` reads PostgreSQL in the exchange's transaction with every mapping
  row `FOR SHARE` and refreshes the copy. `Select(set, "id_token", claims)` returns `Selection{Contributions, Dropped,
  Failure, Detail}` without a trace (the exchange's, Q-CI-49) and `SelectTraced` the same with `Trace` (the dry run's); there is no flat
  union of the rendered grants, because a project bounds only its own mapping's. Build the
  bundle with `Frozen.Add(c.Frozen())` per contribution. `Contribution.Mapping` has `ID`, `Ref`, `Tier`, `Project`, `ProjectID`,
  `Version` and `PrincipalID`. `Mapping.Grants.Policies` is read from the policies' principal lists for display; the evaluator reads
  the live index, not this field. The dry run computes the lifetime with `ComputeLifetime`, the exchange's formula (`dryRunTTL` builds its
  input, Q-CI-36, Q-CI-41, Q-CI-47).
- **W5, the revoker.** `RevokeMappingTx(ctx, tx, actor, mapping, CauseMapping)` runs in the write's transaction before the mapping row
  and its principal are deleted (delete) and before the principal's status is set (disable); the mapping is the one read under the issuer
  lock. W3 notifies the change area `auth` for the principal (`principal.NotifyPrincipals`) on a status change and a delete, and the
  area `authz` for each policy it touches; the tokens' own eviction is the revoker's. `wireCI` builds the store with `Revoker:
  out.revoker`: replace `out.revoker` before `NewMappings` is called. `DeleteForIssuerTx` leaves the tokens to `RevokeIssuerTx`.
- **W6, the UI.** The wire forms are `ciMappingOut`, `ciEvaluateOut` in ci_mappings_api.go: `grants` always has `policies`, `groups` and
  `inline`; `options` is resolved; `warnings` is on the answer of a save only; `failedLeaf` is present for a mapping that did not
  match (`""` for a root leaf).

### Contract changes

- `Selection.Mappings`, `Selection.Rendered` and `Selection.Caps` are gone: `Selection.Contributions` (`Contribution{Mapping,
  Rendered, Caps}`) replaces them, `Selection.Mappings()` is a method. `Select`, `Selection` and `TraceEntry` moved from exchange.go
  to select.go (the one edit of W4's file).
- `Mapping.ProjectID` is new. `TraceEntry.Contributes` is false for a mapping that did not match, too.
- `StubMappings` is gone; `migrate_declared.go` passes no mapping store to the issuer service (the migration deletes no issuer).
- `Project.CIMappings` and `ProjectGet`/`ProjectList`'s `ci_mappings` column; the problem text of `project_not_empty` names CI mappings
  (the web message in problem-messages-access.ts still names repositories and service accounts: W6).
- The route `GET /projects/{key}/ci/issuers/{issuer}/snippets/{kind}` (`getProjectCiSnippet`) is new.
- The list of mappings is ordered with the system tier first, then the projects' tiers by key (the SQL order `tier` alone put
  `project:…` before `system`).
- The reference pipeline's closing revocation is a block scalar (the plain form is a YAML mapping) and its error line prints
  `requestId`.

## W4: the exchange

Built: `POST /api/v1/auth/oidc/token` (R-CI-007, R-CI-008), the lifetime (R-CI-016), the replay set and the restore cut-off (R-CI-018),
the issuance record and the events and metrics of an exchange (R-CI-020), the two budgets and the denial aggregation (R-CI-021), the
one implementation of the key rules (Q-CI-42). Decided on the way:
[Q-CI-41](../spec/ci-federation.md#q-ci-41--the-reason-of-a-request-that-cannot-succeed-by-its-own-parameters) (the reason of a
request that cannot succeed by its own parameters: `ttl_below_minimum`, an empty `subject_token`),
[Q-CI-42](../spec/ci-federation.md#q-ci-42--one-implementation-of-the-key-rules-the-shared-leaf) and
[Q-CI-43](../spec/ci-federation.md#q-ci-43--the-reasons-the-integration-tier-cannot-reach) (the reasons the integration tier cannot
reach). The gaps are H-419 and H-420 of [ci-federation.md](../security/ci-federation.md#what-this-does-not-cover).

### Files

| File | Responsibility |
|---|---|
| [ci_exchange.go](../../internal/api/v1/ci_exchange.go) | the handler: the switch (404), `CheckAddress` before the body, the body limit, form or JSON (`jws.DecodeObject`), a parameter twice, the unknown ones ignored and never quoted, the OAuth answer with `Cache-Control: no-store` and `Pragma: no-cache`, `expose_reason`, `Retry-After` |
| [exchange.go](../../internal/ci/exchange.go) | `ExchangeRequest` (prints without its tokens), `ExchangeResult`, `ExchangeError`, the interface `Exchanger` |
| [exchange_service.go](../../internal/ci/exchange_service.go) | `ExchangeService`, `ExchangeOptions`, `NewExchange`; `CheckAddress` with `exempt_cidrs`, `Refused`, `Exchange` (steps 1 and 2, the subject budget), the mapping of errors to reasons, the metrics, the log line and the denial event |
| [exchange_request.go](../../internal/ci/exchange_request.go) | step 1: the parameters (Q-CI-41) |
| [exchange_tx.go](../../internal/ci/exchange_tx.go) | the transaction: `LockShareTx`, the comparison with the copies, the second validation and `SetTx` on a mismatch, `configuration_changed`, the restore cut-off, the `jti`'s claim and upsert, the bundle, the scope, `ComputeTTL`, `IssueCITx`, the issuance record, `ci.exchange.succeeded`; the statements behind `exchangeQueries` |
| [restored.go](../../internal/ci/restored.go) | the CI parts of a restore (R-CI-029): `predatesRestore`, the cut-off of R-CI-018 the transaction applies to a single-use issuer, and `restoredAtOf`; the note of what a restore does with each piece of CI state |
| [exchange_scope.go](../../internal/ci/exchange_scope.go) | `GrantIndex`, `GrantIndexes`, `GrantIndexFunc`; `narrow`: the stored scope, `NarrowFrozen` with the index as `held` (an unknown key is `scope_not_granted` like any item the grants do not hold, Q-CI-51), the answer's `scope` |
| [exchange_denials.go](../../internal/ci/exchange_denials.go) | the per-replica aggregation of `ci.exchange.denied` (R-CI-021): per address (an IPv6 address as its `/64`), reason and minute, a timer the first entry arms, at most 10,000 of them, the flush at shutdown |
| [ttl.go](../../internal/ci/ttl.go) | `TTLInput`, `ComputeTTL` with the reason of its cause (moved out of exchange.go); `ComputeLifetime`, `Lifetime` and `tokenOwner`: the token's lifetime from its owner's bound and the window of every other contribution (Q-CI-47) |
| [authz/ci_scope.go](../../internal/authz/ci_scope.go) | `Engine.CIScopeOf`: `Held`, `PolicyItems` on the installed index; the index records the policy entries of CI mapping principals and groups as text (`ciTexts`, [index.go](../../internal/authz/index.go)) |
| [keys_jwks.go](../../internal/ci/keys_jwks.go) | the stored form of a key set over `jws.ParseJWKS` (Q-CI-42) |
| [ci_exchange.sql](../../internal/meta/postgres/queries/ci_exchange.sql) | `CiExchangeLockMappings`, `CiExchangeClock` (the transaction's `now()` and the `authz` epoch, Q-CI-47), `CiExchangePrepareJTI` (single use: the `jti`'s row at count 0, in a short transaction before the exchange's), `CiExchangeLockJTI` (single use: that row `FOR UPDATE SKIP LOCKED`, the claim taken without waiting), `CiExchangeUseJTI`, `CiExchangeRestoredAt`, `CiExchangeInsertIssuance` |

### The request path

1. The handler answers 404 when `ci.exchange.enabled` is false, then `CheckAddress` (one counter; an address of `exempt_cidrs` skips
   it), then reads at most `ci.exchange.max_body_bytes` and decodes. A refusal of its own goes through `Refused`, so it is counted and
   recorded like every denial.
2. `Exchange`: step 1 (`checkRequest`); `subject.Parse`; `Issuers.Resolve` from the copy; `subject.CheckIssuer`; `ci_issuer`;
   `Verify` with the issuer's key source behind `heldKeys`, which asks it once and keeps the answer; the `jti` rule of single use; the
   subject budget (the first pin claim, else `sub`); `Mappings.Set` from the copy, before the transaction, because a miss reads on a
   connection of its own; `Select` on the copy, without a trace and with the conditions the set holds compiled (Q-CI-49).
3. One `InTx`: the issuer row `FOR SHARE`; when its `version` and `mappings_version` equal the copies', the selection made before stands
   and only the matched rows are re-read `FOR SHARE` (`CiExchangeLockMappings`); on any difference the stale path: `Verify` again against
   the re-read row with the keys held (an issuer whose `version` moved), `SetTx`, `Select` again, and a second difference is
   `configuration_changed`. Then the restore cut-off for a single-use issuer, the `jti`'s claim for a single-use issuer (held by a
   concurrent exchange: `subject_token_replayed` at once), the `jti` upsert, the selection's failure if any,
   `CiExchangeClock`, the bundle (`Contribution.Frozen` per contribution, `AuthzEpoch`), `narrow`, `ComputeLifetime` (and each shorter
   contribution's `ExpiresAt`), `IssueCITx` (owner: `tokenOwner`), `CiExchangeInsertIssuance` (the record's expiry is the token row's) and
   `ci.exchange.succeeded`, all in that transaction.
4. After it: `Issuers.Reload` when the copy was stale (`SetTx` already refreshed the mapping copy), `quader_ci_mapping_set_stale_total`,
   `ci.exchange.replayed` or `.repeated` through the buffer, `quader_ci_exchanges_total` and `quader_ci_exchange_duration_seconds`.

### What the other packages rely on

- **The scope's index answers are the replica's.** `PolicyItems` and `Held` read the installed grant index without waiting for an
  epoch, as every request decides on the confirmed index (R-AUTHZ-028); a test that exchanges right after a mapping save waits for the
  replica's index (`xenv.settled` in the tests). The policy grants of the token are decided live at use time either way.
- **The denials are aggregated per replica.** A test that counts `ci.exchange.denied` rows uses an address of its own
  (`X-Forwarded-For` through the trusted loopback proxy) or stops the replica, whose flush writes the counts; a summary row carries
  `count` and no `iss`, `kid` or claims.
- **The issuance record exists for every token**, written beside the token row (Q-CI-32): the revoker and the bulk revoke find tokens
  through it.

### Contract changes

- `Exchanger.CheckAddress` takes the `audit.Source` (the address, the user agent and the request ID for the denial event), not an
  address string; `Exchanger.Refused` is new; `ExchangeRequest.RequestID` is `Source.TraceID`.
- `ComputeTTL` returns the reason and a detail naming the bound (`(ttl, reason, detail)`) and lives in ttl.go; the reason
  `ttl_below_minimum` is new (Q-CI-41). The reason names `invalid_pattern` and `invalid_value` moved from
  `internal/ci/claims` to `internal/ci/reason`.
- `StubExchanger` is gone, and so are the stubs: stubs.go keeps `NotImplemented`.
- `v1.CIServices.Exchange` (the `ci.exchange` settings the handler applies) is new; `ciPending` is gone.
- `CiExchangeLockIssuer` is gone (the issuer row is `Issuers.LockShareTx`'s); `CiExchangeRestoredAt` is new.
- The key status names the reasons of `jws.ParseJWKS` (`rsa_key_too_small`, `rsa_key_too_large`, `private_key_material`, …) and lists a repeated `kid` as two
  usable keys (Q-CI-42).
- The OpenAPI operation: the 501 is gone, 404 and 405 are documented, `ttl` is a string of digits (a JSON body may send a number),
  `Pragma` and `Retry-After` are declared.

### Tests

| Test | What it proves |
|---|---|
| [exchange_test.go](../../test/integration/ci/exchange_test.go) | R-CI-007's form and JSON exchange with the answer's fields and headers, the scope's policy and inline items; R-CI-017's install and publish with the token; R-CI-016's lifetime criteria and `ttl_below_minimum` |
| [exchange_errors_test.go](../../test/integration/ci/exchange_errors_test.go) | R-CI-008: every reason the MVP reaches with status, `error` and `reason` (`database_unavailable` by the issuer row and by a `jti`'s row held beyond the lock timeout, `signing_keys_unavailable` by an aged key row and an unreachable double, `internal` by a mapping row that does not decode); the denial event before and after the signature; `expose_reason: false`; the 404 and 405 |
| [replay_test.go](../../test/integration/ci/replay_test.go) | R-CI-018: single use on and off, concurrent exchanges on two replicas, a `jti` whose claim an open transaction holds (refused at once, unused after that transaction's rollback), a failed transaction that leaves no `jti`, the restore cut-off with its skew, `ci.exchange.replayed` and `.repeated` |
| [ratelimit_test.go](../../test/integration/ci/ratelimit_test.go) | R-CI-021: 1,000 requests from one address on three replicas, one replica and three with Valkey stopped, bounded by the address budget over the time the flood took (burst plus rate times that window, 150 for the criterion's 5 s); `exempt_cidrs` and the subject budget; 2,000 forged tokens from 20 addresses beside a legitimate project; 10,000 garbage requests without a fetch and under 100 audit rows; R-CI-029: the Valkey keys of the keyspace and an outage that changes no answer |
| [exchange_mappings_test.go](../../test/integration/ci/exchange_mappings_test.go) | R-CI-007's criteria on a replica whose change log is stopped with Valkey stopped (R-CI-019's shadowing mapping, a disabled mapping, and, in a test of its own, an audience removed on A that B refuses from the issuer row it re-reads in the transaction; `quader_ci_mapping_set_stale_total`), R-CI-009's first match and render failure, R-CI-012's fork pipelines and the recorded fork-in-parent fixture, R-CI-013's live policy binding, R-CI-017's revocation of an exchanged token on three replicas, R-CI-001's removed issuer, R-CI-020's issuance record and events |
| [exchange_service_test.go](../../internal/ci/exchange_service_test.go), [exchange_request_test.go](../../internal/ci/exchange_request_test.go), [exchange_denials_test.go](../../internal/ci/exchange_denials_test.go), [ttl_test.go](../../internal/ci/ttl_test.go) | the exchange without PostgreSQL: the stale paths and the second mismatch (Q-CI-43), a `jti` whose claim another exchange holds, the log line of a transaction that never began, step 1, the aggregation, `ComputeTTL` |
| [ci_exchange_test.go](../../internal/api/v1/ci_exchange_test.go), [authz/ci_scope_test.go](../../internal/authz/ci_scope_test.go) | the body's decoding and the rate-limit exemption; the index's scope answers |

Every `xenv` of the integration tests checks at its end that no error answer and no log line of its replicas holds a subject token it
sent or a `qdr_cit_` value, and that no log line holds a CI token an answer issued (`checkNoSecrets`).

## W5: use time

Built: R-AUTHZ-014 in the evaluator, the ownership of a GitLab project (R-CI-015), the revocation of CI tokens (R-CI-017), the
issuance API with the project's view (R-CI-020, Q-CI-26), the two retention tasks (R-CI-030), the gauge `quader_ci_tokens_active`, and
`IssueCITx` (moved from W4 so that the tests have real CI tokens). Decided on the way:
[Q-CI-38](../spec/ci-federation.md#q-ci-38--the-revocation-reason-of-a-ci-tokens-row-and-the-events-of-a-revocation) (the row reason
and the events of a revocation), [Q-CI-39](../spec/ci-federation.md#q-ci-39--a-refused-install-of-a-ci-token-answers-as-every-refused-read)
(a refused install is a `404` under `hide_existence`), [Q-CI-40](../spec/ci-federation.md#q-ci-40--what-a-ci-publish-claims-when-several-grants-allow-it-and-what-an-added-ci-project-owner-shows)
(a `bind_project` grant decides the claim; an added project owner's display). What it left open is built
([below](#issued-tokens-follow-a-narrowing)).

### Files

| File | Responsibility |
|---|---|
| [authz/ci.go](../../internal/authz/ci.go) | `CIProject`, `CIGrants` (the contributions resolved against the index: the mapping principal by name, the listed groups by principal ID, the project of a project tier), `ciGrantedBy` (per contribution: never `manage`, only `read` under the cap, the project's own policies for a project tier, the inline grants through the token scope's matcher and only on the project's repositories), `ciReadShape`, `ciWriteOf` (whether a `bind_project` grant allows the write, the claimers of rule 2) |
| [authz/ownership_ci.go](../../internal/authz/ownership_ci.go) | the owner identities of a CI token (`ciOwnFacts`: the project by issuer ID and project ID, the groups by principal ID, the mappings also by principal name), the claim of the project, the display update, `ci.package_ownership.claimed` and `.conflict`, the reference `ci:<issuer>:repo:<id>` in the owner operations and in `GET /package-owners` |
| [authz/ownership.go](../../internal/authz/ownership.go) | the hooks: `keyFor`, `ciResolveClaimers` in `CheckTx` and `PrecheckWrite`, the CI owner in `judge`, `ownerOfRow`, `ClaimTx`, `recordClaim`, `AddOwnerTx`, `RemoveOwnerTx`'s journal entry, `ownedRows` |
| [authz/index.go](../../internal/authz/index.go), [decide.go](../../internal/authz/decide.go), [visible.go](../../internal/authz/visible.go) | `Index.groupNames` (a group's name for a claim's display), `grant.project`; `evalState.isCI` and `ci`; the CI branch of `allowedAction` and `readShape` |
| [auth/token/cit.go](../../internal/auth/token/cit.go) | `IssueCITx`, `checkCIT`, `decodeCIContext` (with `claims.DecodeFrozen`), `RecordCIRevoked` (at most 1,000 IDs per event, the journal entry), `recordCIRevoked` (called by `revokeTree`: causes `single` and `self`) |
| [ci/revoke.go](../../internal/ci/revoke.go) | `TokenRevoker`: `RevokeMappingTx` (ends the mapping's contribution in every token that carries it, revokes a token left without another live one, passes an ended owner's token on, Q-CI-70), `RevokeIssuerTx`, `RevokeMatching` (422 without `issuer` or a filter, 404 for an unknown issuer) |
| [ci/issuances.go](../../internal/ci/issuances.go) | `IssuanceStore`: `List`, `ListForProject` (found through the bundle's contributions, shown with the project's mappings only and without the scope strings, the person and the client, `onlyProject`, Q-CI-52; its claims by `Roles.ProjectView` of the issuer's profile, Q-CI-37750), `Get` with the usage summary, `CleanupReplay` (waits for `config.CIMaxClockSkewSeconds` past `exp`, not the issuer's own skew, Q-CI-250), `RetainIssuances` (single-statement batches of 1,000), `ActiveTokens`, `IssuanceSortKey` |
| [ci_issuances_api.go](../../internal/api/v1/ci_issuances_api.go), [ci_project_api.go](../../internal/api/v1/ci_project_api.go) | the three issuance operations and `listProjectCiIssuances`; `issuanceBody` renders `state` and `active` from the database's value |
| [queries/ci_issuances.sql](../../internal/meta/postgres/queries/ci_issuances.sql) | the statements above; `OwnershipOwners` of [ownership.sql](../../internal/meta/postgres/queries/ownership.sql) joins the issuer's name |
| [app/wire_ci.go](../../internal/app/wire_ci.go), [migrate_declared.go](../../internal/app/migrate_declared.go) | the revoker and the issuance service replace their stubs, also in `quader migrate`; `App.CIRevoker`, `App.CITokenIssuer` for the integration tests |

### What the other packages rely on

- **W3, the mapping store.** `Revoker.RevokeMappingTx(ctx, tx, actor, mapping, CauseMapping)` needs `Mapping.ID`, `PrincipalID`, `IssuerID`,
  `Issuer` and `Name`. Call it before the principal is deleted: `api_token.principal_id` cascades, so a principal deleted first takes
  its token rows with it and the revocation finds nothing to record. Disabling sets the principal's status in the same transaction; the
  token validator then refuses a token of the disabled owner with `principal_disabled`. A mapping's end revokes only a token left
  without another live contribution; in the others `endContribution` takes the contribution out of `ci_context` and, when the mapping
  owned the token, passes it to the longest remaining contribution (`CiTokenEndContribution`), named in the change of the area `auth`
  and in `ci.token.revoked` with the cause `contribution` (Q-CI-70). The evaluator's index check is the second line.
- **W4, the exchange.** `IssueCITx` refuses a bundle that fails `Frozen.Check`, a `TTL` outside 1 s to `auth.tokens.cit.max_ttl` and an
  owner that is not an active `ci_mapping`; pass the allowlisted claim snapshot as `Claims`. The issuance record's `expires_us` is
  `CITIssued.ExpiresAt`, the token row's expiry, so the record and the row agree. A record must exist for every token: the revoker of an
  issuer and the bulk revoke find tokens through it (Q-CI-32).
- **W6, the UI.** The issuance list is the `CiIssuanceList` of the document with `nextCursor`; `usage.auditedRequests` counts the requests of the audit log and not every one (Q-CI-7080); `usage.packagesDeployed` holds
  `<repository>/<package>@<version>`; the bulk revoke answers `{"revoked": n}`, `422 validation_failed` without a filter (`errors[]`
  names `/issuer` or the missing filter) and `404` for an unknown issuer. A project's list shows the project's mappings only, with an empty `grantedScope`, without `requestedScope`, the person and the client. `state` is `active`, `revoked`, `expired` or `removed` (the token row went with its mapping); `active` is `state == active` and is what `?active=` filters on (Q-CI-52).
- **The evaluator for everyone.** A CI subject is decided on its bundle; a CI subject without one holds nothing. Code that builds a
  `Subject` of kind `ci` by hand (a test) must set `CI`.

### Contract changes

- `CiIssuanceTokensOfMapping` takes the principal, the issuer and the mapping ID (the tokens a mapping contributes to as well);
  `CiReplayDeleteExpired` has a sargable prefilter on the expiry index; the revoking statements order by token ID.
- `OwnershipOwners` returns `ci_issuer_name`; an owner of kind `ci_project` reads `ci:<issuer name>:repo:<id>`.
- `token.CITRequest` gained `Claims`, `token.CITIssued` `CreatedAt`; `token.RecordCIRevoked` and `token.MaxCIRevokedIDs` are new.
- `ci.StubRevoker` and `ci.StubIssuances` are gone; `ci.NewRevoker`, `ci.NewIssuances`, `ci.ActiveTokens` and `ci.IssuanceSortKey` are
  new, and `IssuanceFilter.Cursor` is the sort key joined by a comma.
- The `CIGrantSet.Allows` and `CIGrantSet.Claims` of the contracts became `ciGrantedBy` and `ciWriteOf`: a decision needs the request's
  engine (the token scope's matcher and its cache), not only the index.
- `token.created` records `ciIssuer`, `ciMappings` and `ciClaims`; `ci.package_ownership.conflict` records the current `owners`.

### Tests

| Test | What it proves |
|---|---|
| `TestR_CI_009_*`, `TestR_CI_020_*`, `TestThePrincipalOfAMappingMirrorsEnabled`, `TestR_CI_002_CascadeDeletesTheMappingsAndTheirPrincipals` ([mappings_test.go](../../test/integration/ci/mappings_test.go)) | the lifecycle, the ETags, the first match with p10 and p20, the render failure without fall-through, equal priority 409, two issuers' principals and the policy after delete and re-create, the principal mirroring `enabled`, the PUT event rule and the journal, the cascade, the 501 for a mapping with issuance records, the copy on replica B (100 trials in 1 s with Valkey, 12 trials in the poll interval plus 1 s without), `SetTx` |
| `TestR_CI_010_*`, `TestR_CI_013_*` ([mappings_rules_test.go](../../test/integration/ci/mappings_rules_test.go)) | every save-time rule over HTTP with its code and pointer, the warnings, the policy binding in both directions, the write rules counting policies and groups |
| `TestR_CI_019_*`, `TestR_CI_012_*` ([dryrun_test.go](../../test/integration/ci/dryrun_test.go)) | the dry run of the example claim set and the failing leaf, the scope, `now`, nothing issued, the fork classification and the opt-in |
| `TestR_CI_019_*` ([project_mappings_test.go](../../test/integration/ci/project_mappings_test.go)) | the project tier's bounds and narrowing, the union with the system tier, `project_not_empty`, create against delete |
| `TestR_API_035_*`, `TestR_CI_019_AProjectOwnerReadsTheSnippetOfItsMappings` ([snippets_test.go](../../test/integration/ci/snippets_test.go)), `TestTheSnippetIsYAML` ([mappings_snippet_test.go](../../internal/ci/mappings_snippet_test.go)) | the snippet for npm and NuGet, the project route, the YAML |
| `TestR_CI_009_Select*`, `TestR_CI_012_Select*` ([select_test.go](../../internal/ci/select_test.go)) | `Select` without a database |
| `TestR_AUTHZ_014_*`, `TestR_CI_012_TheCapBoundsOnlyItsOwnMappingsGrants`, `TestR_AUTHZ_013_TheScopeIsTheCeilingOfACIToken`, `TestR_CI_015_TheClaimOfACIPublish` ([authz/ci_test.go](../../internal/authz/ci_test.go)) | the union, the per-contribution cap and project bound, the escaped claim, `manage` never, the scope as ceiling, the listing, the claim and the owner identities, without PostgreSQL |
| [use_test.go](../../test/integration/ci/use_test.go) | R-CI-013's install, publish and refusal; R-AUTHZ-014's escaped claim and the removal from a policy on three replicas with Valkey running and stopped; R-AUTHZ-002; R-CI-017's Bearer, Basic and `X-NuGet-ApiKey` |
| [ownership_test.go](../../test/integration/ci/ownership_test.go) | R-CI-015's four criteria; R-AUTHZ-014's `bind_project` and `none` defaults; a `bind_project` grant in a repository whose ownership is off |
| [revoke_test.go](../../test/integration/ci/revoke_test.go) | R-CI-017's 2 s bound on three replicas with and without Valkey for the bulk, the mapping's and one token's revocation; `DELETE /tokens/current`; R-CI-002's disable and delete of an issuer; R-CI-001's removed configuration issuer |
| [issuances_test.go](../../test/integration/ci/issuances_test.go) | R-CI-020's list, filters, paging, usage, bulk revoke and gauge; who may read; Q-CI-26's project view and what Q-CI-52 leaves out of it; the states of a revoked, an expired and a removed record |
| [retention_test.go](../../test/integration/ci/retention_test.go) | R-CI-030's two tasks over more than one batch, run twice |

## Fix wave A: tier isolation and issuer hardening

The findings of the security audit and the code review of phase 5 (2026-11-03) on the tiers, the declared issuers, the cost of an
exchange and the edges of the exchange and the issuer writes. Decided on the way:
[Q-CI-47](../spec/ci-federation.md#q-ci-47--a-project-tier-changes-only-what-its-own-tier-gives-a-token) (a project tier changes only
its own contribution),
[Q-CI-48](../spec/ci-federation.md#q-ci-48--a-declared-issuers-issuer-url-and-kind-never-change-under-its-name) (a declared issuer's
identity), [Q-CI-49](../spec/ci-federation.md#q-ci-49--what-bounds-the-cost-of-an-exchange) (the cost bounds),
[Q-CI-50](../spec/ci-federation.md#q-ci-50--an-issuer-change-that-moves-trust-resets-the-keys-or-is-refused) (key location and pin
changes), [Q-CI-51](../spec/ci-federation.md#q-ci-51--what-the-exchange-tells-a-caller-and-when-a-replica-learns-an-issuer) (the scope
answer, the prefix order, the replay margin, the issuer re-read). The gaps are H-426 and H-427 of
[ci-federation.md](../security/ci-federation.md#what-this-does-not-cover).

### What the other packages rely on

- **The bundle is version 3.** Write `claims.FrozenVersion`; set `Frozen.AuthzEpoch` from the transaction (`CiExchangeClock`) and a
  contribution's `ExpiresAt` only when its window is shorter than the token's; every contribution carries `GrantVersion` (at least 1)
  and a system tier's group IDs. `DecodeFrozen` reads version 3 only; a reader of an issuance record's `grants` (the issuance views)
  sees `expiresAt`, `authzEpoch`, `grantVersion` and group IDs, and the record's `groups` names each ID as the group is called now,
  `null` for one deleted since (`nameGroups` of [issuances.go](../../internal/ci/issuances.go), one `CiGroupsByID` per page).
- **The evaluator drops contributions.** Code that builds a CI `Subject` by hand (a test) and expects every contribution to count either
  lists the mappings in `Snapshot.CIMappings` at the contributions' grant versions or sets `Frozen.AuthzEpoch` above the index's epoch (`laterEpoch` in
  [authz/ci_test.go](../../internal/authz/ci_test.go)). The grant index reads `CiMappingsActive` in its snapshot.
- **A mapping write notifies `authz`** on create, enable, disable, delete and every edit but a pure widening (payload `{"type": "ci_mapping", "id": …}`), so a test that
  uses a token right after such a write waits for the replicas' index (`xenv.settled`) as it does after a policy change.
- **`Select` has no trace.** The dry run calls `SelectTraced`; `MappingSet` built with `newMappingSet` (`loadSet`, `SetTx`) holds the
  compiled conditions and the evaluation order, and a set built by hand is compiled and sorted per call.

### Contract changes

- `claims.FrozenVersion` is 2; `claims.FrozenVersion1`, `Frozen.AuthzEpoch`, `FrozenMapping.ExpiresAt`, `FrozenMapping.ExpiredAt` are new;
  `Frozen.Check` accepts both versions and refuses a version-1 bundle with a member of version 2.
- `claims.Condition`, `claims.CompileCondition`, `claims.PinViolation`, `claims.CheckProjectName` (was `checkProjectName`) and the size
  bounds `MaxLiteralLength`, `MaxClaimNameLength`, `MaxPathMembers`, `MaxConditionBytes` are new.
- `ci.SelectTraced`, `ci.Dropped`, `Selection.Dropped`, `ci.ComputeLifetime` and `ci.Lifetime` are new; `Select` carries no trace;
  `TTLInput.MappingMax` is the owner's bound (`ComputeLifetime` sets it).
- `GrantIndex.UnknownKey` and `authz.CIScope.UnknownKey` are gone.
- `authz.Snapshot.CIMappings` is new; `Index.CIGrants` leaves out the contributions `ciContributes` refuses.
- `CiIssuanceTokensOfMapping` takes `contributed` (the system tier's), and both revocation statements read unexpired records only;
  `CiExchangeClock`, `CiMappingCountOfTier`, `CiMappingsActive` and `CiKeysReset` are new.
- `ci.mappings.max_per_project` is new; `ci.replay.retention_after_expiry` is at least 1 m, counted from `exp` plus 300 s; `max_ttl_seconds` of a mapping and of an
  issuer is at least `ci.token.min_ttl`.
- The code `mappings_unpinned` (409) is new; `mapping_limit_reached` also answers the project's quota; `condition_invalid` also answers
  the size bounds.

### Tests

| Test | What it proves |
|---|---|
| [tiers_test.go](../../test/integration/ci/tiers_test.go) | Q-CI-47 over HTTP on two replicas: a project's bound of 1 s ends its contribution and not the token, a project's render failure drops its tier only, disabling and deleting a project mapping keeps the system tier's token and ends the contribution on both replicas within 2 s, a token whose only contribution a project mapping gave is revoked, a two-project token passes to the other project when its owner's mapping is disabled (Q-CI-70) |
| [bounds_test.go](../../test/integration/ci/bounds_test.go) | the floor of `maxTtlSeconds` for mappings and issuers, the project quota beside the system tier, a literal over its bound, the prefix before the lookup and the key overlap of Q-AUTHZ-176 |
| [issuer_changes_test.go](../../test/integration/ci/issuer_changes_test.go) | a changed key location fails closed until its set is fetched, a public switch and a narrowed `pinClaims` refused with the unpinned mappings, a lagging replica serving a new and a re-enabled issuer within the poll interval |
| [revoke_bound_test.go](../../test/integration/ci/revoke_bound_test.go) | the revocations of a mapping and an issuer read the unexpired issuance records only (3,000 expired records beside 20,000 live tokens of other kinds) |
| [declared_test.go](../../test/integration/ci/declared_test.go) `TestR_CI_001_ADeclaredIssuerKeepsItsIssuerURL` | `quader migrate` refuses a changed issuer URL, naming both, and applies the new instance under a new name |
| `TestR_CI_009_*`, `TestR_CI_016_*`, `TestR_CI_007_AnUnknownScopeKeyAnswersAsANotGrantedOne`, `TestR_CI_018_*` of [internal/ci](../../internal/ci), [internal/authz](../../internal/authz/ci_test.go), [internal/ci/claims](../../internal/ci/claims/bounds_test.go), [internal/config](../../internal/config/ci_test.go) | the selection per tier, the lifetimes, the bundle of the exchange, the evaluator's drop, version 2 and 1, the size bounds, the compiled condition against the trace, the scope answer, the stored expiry, the configuration floors |

## Issued tokens follow a narrowing

The owner's choice D5 (c) of 2026-11-30 closes three gaps where each arises ([R-CI-013](../spec/ci-federation.md#r-ci-013--grant-specification),
[R-CI-017](../spec/ci-federation.md#r-ci-017--ci-token-identity-presentation-and-revocation),
[R-AUTHZ-002](../spec/authorization.md#r-authz-002--principals-and-the-principal-set-of-a-request)); no setting was added.

| Gap | What holds now | Where |
|---|---|---|
| a group created again under a listed name | a mapping stores its groups by principal ID (`storedGrants`), a read shows the names of those that exist (`fillGroupNames`), an issuance record's read names its bundle's IDs (`nameGroups`), the bundle and the evaluator use the IDs | [mappings_store.go](../../internal/ci/mappings_store.go), [mappings_read.go](../../internal/ci/mappings_read.go), [authz/ci.go](../../internal/authz/ci.go) |
| a narrowed mapping's issued tokens | every replacement that `widens` does not accept (the restore's `mappingNarrower`, read in reverse) runs `endGrants`: `RevokeMappingTx`, `CiMappingEndGrants` (`grant_version + 1`), the area `authz`; `ciContributes` compares the contribution's `GrantVersion` with `CiMappingsActive`'s | [mappings_write.go](../../internal/ci/mappings_write.go), [journal_replay.go](../../internal/ci/journal_replay.go) `writeMapping`, [authz/ci.go](../../internal/authz/ci.go) |
| a policy widened after the save | `authz.Service` calls `ServiceOptions.CIGuard` after a create's or update's entries are written; `ci.PolicyGuard` reads the mappings the entries reach (`CiMappingsOfPolicy`), their actions (`mappingActions`) and applies `claims.WriteRuleViolation`; 409 `mappings_widened`, names only for `authz.ShowsCIMappings` (the handlers pass it to a holder of `ci:read`) or the policy's own project | [policy_guard.go](../../internal/ci/policy_guard.go), [authz/store.go](../../internal/authz/store.go), [authz_api.go](../../internal/api/v1/authz_api.go) `policyWriteOpts` |

The mapping save and the issuer's pin check lock the principal rows of the mapping and its groups (`CiPrincipalsLock`) before they read
the actions; a policy write's entries take the same rows' key-share lock through their foreign key, so the two serialise. Migration
`00167` adds `ci_mappings.grant_version`; a group name stored before it names no group and drops out (pre-alpha, no data carried over).
The column is a registered revision column ([tables_ci.go](../../internal/meta/postgres/tables_ci.go)): a restore raises it, so no
token issued before the restore contributes through a restored mapping.

| Test | Tier | Time, data |
|---|---|---|
| `TestR_CI_017_TheBundleCarriesGroupIDsAndGrantVersions`, `TestR_CI_013_APolicyWriteMeetsTheWriteRulesOfTheSave` ([internal/ci/claims](../../internal/ci/claims)) | unit | milliseconds, none |
| `TestR_CI_017_EveryEditButAPureWideningEndsTheIssuedGrants`, `TestR_CI_013_ARefusedPolicyWriteNamesOnlyTheMappingsTheCallerMayRead` ([narrowing_test.go](../../internal/ci/narrowing_test.go)) | unit | milliseconds, none |
| `TestR_AUTHZ_002_AGroupCreatedAgainUnderAListedNameGivesTheTokenNothing`, the grant-version case of `TestR_CI_009_AContributionEndsWithoutTheOthers` ([authz/ci_test.go](../../internal/authz/ci_test.go)) | unit | milliseconds, none |
| `TestR_CI_017_ANarrowingEndsWhatTheIssuedTokensHold`, `TestR_AUTHZ_002_AMappingListsItsGroupsByID`, `TestR_CI_013_APolicyWriteThatWouldWidenAMappingIsRefused` ([narrowing_test.go](../../test/integration/ci/narrowing_test.go)) | integration, one web replica | about 11 s, 3 s and 5 s; JSON bodies of bytes |

## P1: CI systems beside GitLab

The profiles of R-CI-031 to R-CI-034: GitHub Actions and Bitbucket Pipelines as named kinds, every other CI system a `generic`
issuer with a recipe, the normalised identity, the write rule of R-CI-032, and the removal of the withdrawn job-token code
(R-CI-022). A further CI system is one profile, one fixture and its case in the fixture test; no code path. A claim beside its roles' goes into `Job` when it names the job (a project sees it, Q-CI-37750), into `Extra` when it names the runner. A system whose `sub` names the person who started the job names the word before that part in `SubjectActor`; a project sees `*` there.

```mermaid
flowchart LR
    I[issuer row: kind, recipe, role claims] --> P[profile.Of]
    T[(profile table + fixtures)] --> P
    P --> R[claims.Roles]
    R -->|Check: R-CI-011 or R-CI-032| S[mapping save]
    R -->|Of: claims.Identity| X[exchange: record, owner key, bundle]
    R -->|ForkPipeline, Snapshot| X
```

### Files

| File | Responsibility |
|---|---|
| [internal/ci/profile/profile.go](../../internal/ci/profile/profile.go) | `Profile`, `Host`, `Fixture`; `All`, `ByID`, `Recipes`, `Generic`, `Of` (the profile an issuer evaluates with), `PublicByConstruction`; `check` holds every entry to its fixture at start |
| [internal/ci/profile/table.go](../../internal/ci/profile/table.go) | the table: `gitlab`, `github`, `bitbucket` and the recipes `forgejo`, `jenkins`, `circleci`, `buildkite`, `entra`, `kubernetes` |
| [internal/ci/profile/fixtures](../../internal/ci/profile/fixtures) | one token per profile, `{"source": "recorded …" or "documented <url>", "claims": …}` (Q-CI-88); a profile with `AudienceRequired` (Entra: `aud` is the app registration's client ID) refuses a fixture whose `aud` is a URL |
| [internal/ci/claims/roles.go](../../internal/ci/claims/roles.go) | `ClaimRef` (a claim path), `Roles` (`Of` the identity, `ForkPipeline` with `Fork` and `ForkEvents`, `Snapshot`, `Unconfirmed`, `WritePins`), `Identity` |
| [internal/ci/claims/check.go](../../internal/ci/claims/check.go) | `checkProtection` (R-CI-011 on the profile's protection claim, else R-CI-032), `pinnedBy` (an identity pin counts as a pin), `Unconfirmed` (the note) |
| [internal/ci/issuers_validate.go](../../internal/ci/issuers_validate.go) | `presetOf`, `buildProfile` (kind, recipe, role claims, tolerated audiences), the profile's defaults in `buildPolicy` |
| [internal/ci/issuers_test_connection.go](../../internal/ci/issuers_test_connection.go) | `Service.Test`, behind `POST /api/v1/ci/issuers:test`: the connection test in stages (R-UI-288), the rules of a create, then Discovery and Keys on `outbound.ConnectionTest` |
| [internal/ci/mappings_snippet_providers.go](../../internal/ci/mappings_snippet_providers.go) | the snippets `github-actions` and `bitbucket-pipelines` |
| the migration `ci_provider_profiles` in [migrations](../../internal/meta/postgres/migrations) | the kind `bitbucket`, `recipe` and the four role claims (generic only), `tolerated_audiences`; drops `job_token_fallback`, `subject_kinds`, `subject_kind`; the issuance record's normalised columns; `package_owner.ci_repository_id` |
| [web/src/app/features/ci/ci-profiles.ts](../../web/src/app/features/ci/ci-profiles.ts) | the editor's facts of an issuer's profile: its claims, pin claims, protection claim, case and write pins |

### What the other packages rely on

- `Issuer.Profile()` and `Issuer.Facts(project)` are the one way to an issuer's roles; nothing reads a GitLab claim name by itself.
- `Select(set, roles, claims)` takes the profile's roles for the fork guard. The frozen bundle (version 4) names `RepositoryID` and
  `RepositoryPath`; `authz.CIRepository` is the owner identity `ci:<issuer>:repo:<id>`.
- `Mapping.Unconfirmed` is filled by the management reads (`fillUnconfirmed`) and the saves, never by the exchange's set.
- The double stands for another system by `oidcstub.Config.Path` and `MintOptions.Base` (Q-CI-83); the tests take the base from
  `profile.ByID(id).Fixture.Claims`.

### Tests

| Test | Tier, time, data |
|---|---|
| `TestR_CI_031_EachProfileResolvesItsRolesFromItsFixture`, `TestR_CI_031_TheHostsOfAProfile`, `TestR_CI_032_*` ([profile_test.go](../../internal/ci/profile/profile_test.go)) | unit, milliseconds, the fixtures (KB) |
| `TestR_CI_031_AToleratedAudienceStandsBesideQuadersButNeverAlone` ([subject_test.go](../../internal/ci/subject/subject_test.go)) | unit, 0.1 s |
| `TestR_CI_031_AnIssuerTakesItsProfilesDefaults`, `TestR_CI_034_AnEntraIssuerNamesItsAudience`, `TestR_CI_027_TheGitHubAndBitbucketSnippets` ([internal/ci](../../internal/ci)) | unit, milliseconds |
| `TestDoubleAnIssuerWithAPathMintsAnotherSystemsClaims` ([stub_test.go](../../test/oidcstub/stub_test.go)) | the double's own, 0.1 s |
| `TestR_CI_025_*`, `TestR_CI_033_*`, `TestR_CI_034_*`, `TestR_CI_002_TheConnectionTestOfAnUnsavedIssuer` ([providers_test.go](../../test/integration/ci/providers_test.go)) | integration, about 13 s together with their setup; bytes of claims |

## Issuers available to projects (package P2)

[R-CI-035](../spec/ci-federation.md#r-ci-035--issuers-available-to-projects), [Q-CI-79](../spec/ci-federation.md#q-ci-79--a-withdrawn-issuer-suspends-the-projects-mappings-and-ends-their-tokens).
Migration `00199` adds `ci_issuers.available_to_projects` (default `false`); `config.CIIssuer.AvailableToProjects` declares it.

| What | Where |
|---|---|
| the Owner's list: enabled and available | `choicesOf` of [issuers_read.go](../../internal/ci/issuers_read.go) |
| 422 `issuer_not_available` on a project's create, replace and dry run | `availableTo` of [mappings_write.go](../../internal/ci/mappings_write.go), called under the issuer's lock; `evaluate` of [mappings_evaluate.go](../../internal/ci/mappings_evaluate.go) |
| `Mapping.Suspended`, derived | `markSuspended` of [mappings_read.go](../../internal/ci/mappings_read.go) (one query, `CiIssuersNotAvailable`); `Select` skips it like a disabled mapping |
| the withdrawal's revocation | `availabilityChanged` of [issuers_availability.go](../../internal/ci/issuers_availability.go), from `writeUpdate` after the row's update, so `CiMappingsLive` already leaves the suspended mappings out; `RevokeMappingTx` with the cause `availability`; the area `authz` either way |
| the grant index | `CiMappingsActive` and `CiMappingsLive` join the issuer: `m.project_id IS NULL OR i.available_to_projects` |
| the replay | `issuerNarrower` (true to false narrows), `mergeIssuer`, `validIssuer` of [journal_replay.go](../../internal/ci/journal_replay.go) |

The exchange needs no rule of its own: the switch moves the issuer's `version`, which the exchange compares under its `FOR SHARE`
(R-CI-007), so a selection made on a copy from before the switch is made again from the rows.

| Test | Tier | Time, data |
|---|---|---|
| `TestR_CI_035_ASuspendedProjectMappingContributesNothing` ([select_test.go](../../internal/ci/select_test.go)), the R-CI-035 case of `TestR_CI_020_TheIssuerComparator` | unit | milliseconds, none |
| `TestR_CI_035_AnOwnerReferencesOnlyIssuersAvailableToProjects`, `TestR_CI_035_WithdrawingAnIssuerSuspendsItsProjectMappingsUntilItIsAvailableAgain` ([availability_test.go](../../test/integration/ci/availability_test.go)) | integration, two web replicas | about 3.5 s each; JSON bodies of bytes, three ID tokens |
| the R-CI-035 case of `TestR_CI_020_IssuerAndMappingEntriesReplayIntoTheRestoredDatabase` ([journal_ci_replay_test.go](../../test/integration/backup/journal_ci_replay_test.go)) | integration, in process | milliseconds inside the test's 3 s |
| the issuer list's column, the setting, the suspended mark, the project's empty state and the project row's routes ([ci-issuer-screens.spec.ts](../../web/src/app/features/ci/ci-issuer-screens.spec.ts), [ci-editor-screens.spec.ts](../../web/src/app/features/ci/ci-editor-screens.spec.ts)) | web unit | milliseconds |

## P7: every job of an issuer reads

R-CI-039, Q-CI-87 and Q-CI-89 to Q-CI-91: the owner's "weiter gefasste Freigaben". The every-job mapping is an ordinary mapping of a
tier of its own, `every-job`, so evaluation, revocation, the journal, the bundle and the audit treat it as any mapping; what is its own
is the address (one per issuer, named `every-job`), the condition node `{"everyJob": true}` and three save rules. Nothing about it
depends on the CI system: a further format or CI system adds nothing here.

### Files

| File | Responsibility |
|---|---|
| [internal/ci/claims/condition.go](../../internal/ci/claims/condition.go) | `Node.EveryJob`, `IsEveryJob`, `FindEveryJob`; the parser takes `{"everyJob": true}` alone; `Validate` accepts it as the whole condition only |
| [internal/ci/claims/evaluate.go](../../internal/ci/claims/evaluate.go), [match.go](../../internal/ci/claims/match.go) | the node is true (`opTrue`); with any other member it is false in both, as the fuzz target holds them equal |
| [internal/ci/claims/check.go](../../internal/ci/claims/check.go) | `TierEveryJob`, `EveryJobName`, `IssuerFacts.EveryJob`; `checkEveryJobTier` (`every_job_tier_only`, `every_job_on_public_issuer`), `checkReadOnly` (`every_job_read_only`); `PinViolation` and `WriteRuleViolation` judge the mapping by its tier |
| [internal/ci/mappings_every_job.go](../../internal/ci/mappings_every_job.go) | `GetEveryJob`, `PutEveryJob` (creates without `If-Match`, replaces with it), `DeleteEveryJob`; the 404 sentence of the tier |
| [internal/ci/mappings_write.go](../../internal/ci/mappings_write.go) | `createTx`, `replaceTx`, `lockMappingOf`, `deleteOf`: the writes of any tier inside one transaction; the name `every-job` refused in the system tier |
| [internal/ci/types.go](../../internal/ci/types.go), [ttl.go](../../internal/ci/ttl.go) | `Issuer.FactsOf(mapping)` (the facts of a saved mapping's tier); `tokenOwner`: system, then every-job, then the longest project contribution (Q-CI-90) |
| [internal/ci/issuers_trust.go](../../internal/ci/issuers_trust.go), [policy_guard.go](../../internal/ci/policy_guard.go), `CiMappingsOfPolicy` of [ci_mappings.sql](../../internal/meta/postgres/queries/ci_mappings.sql) | the issuer switch to public (409 `mappings_unpinned` naming `every-job`) and the widening policy write (409 `mappings_widened`), the every-job mapping's groups reached like a system mapping's |
| [internal/api/v1/ci_every_job_api.go](../../internal/api/v1/ci_every_job_api.go) | `GET`, `PUT`, `DELETE /api/v1/ci/issuers/{issuer}/every-job` |
| [00200_ci_every_job.sql](../../internal/meta/postgres/migrations/00200_ci_every_job.sql) | the tier in the check, the name `every-job` for the tier, the partial unique index `ci_mappings_every_job` |
| [web/src/app/features/ci/every-job.ts](../../web/src/app/features/ci/every-job.ts) | the section above the issuer's mappings; `everyJobInput` builds the body and keeps what only the API set (Q-CI-91) |

### What the other packages rely on

- The CI view (P3) finds the every-job mapping among all mappings (`CiMappingListAll`) by `tier = every-job` and heads its issuer's group
  with it ([below](#the-ci-view-package-p3)).
  A grant index, a bundle or a journal entry needs no case of its own: `claims.Frozen.Check` accepts the tier without a project.
- A save of any tier goes through `check` with `facts.EveryJob` set from the tier; a saved mapping's facts come from
  `Issuer.FactsOf(m)`, never from `Facts(project)` alone, or the every-job rules are skipped.
- The issuer's mapping list on the screen leaves the every-job row out; the claim tester names its tier "Every job".
- P2's availability does not reach it (Q-CI-92): `markSuspended`, `CiMappingsActive`, `CiMappingsLive`, `availableTo` and
  `suspendProjects` all key on a project's tier (`Project`, `project_id`), which the every-job mapping has none of. A change there that
  widened the suspension to every tier but `system` would suspend it.

### Tests

| Test | Tier, time, data |
|---|---|
| `TestR_CI_039_TheEveryJobNodeMatchesEveryToken`, `TestR_CI_039_TheSaveRulesOfTheEveryJobMapping`, `TestR_CI_039_PolicyAndIssuerChangesMeetTheEveryJobRules` ([every_job_test.go](../../internal/ci/claims/every_job_test.go)) | unit, under 10 ms together; condition literals |
| `TestR_CI_039_EveryJobNeverShadowsTheSystemTier`, `TestR_CI_039_TheEveryJobMappingOwnsATokenBeforeAProject` ([every_job_test.go](../../internal/ci/every_job_test.go)) | unit, under 10 ms; three mappings built in Go |
| `TestR_CI_039_EveryJobOfAPrivateIssuerReadsWhatIsNamedOnce`, `TestR_CI_039_AJobTheSystemTierMatchesGetsBothContributions` ([every_job_test.go](../../test/integration/ci/every_job_test.go)) | integration, 6 to 11 s together on the shared stack (load-dependent); one npm repository, one package document of bytes |
| [every-job.spec.ts](../../web/src/app/features/ci/every-job.spec.ts) | web, under 1 s; the fake API |

## The CI view (package P3)

[R-CI-036](../spec/ci-federation.md#r-ci-036--the-ci-view-every-mapping-by-pipeline-and-by-repository-with-its-effective-grants),
[R-UI-279](../spec/api-and-ui.md#r-ui-279--the-ci-view), [Q-CI-93](../spec/ci-federation.md#q-ci-93--a-pipeline-of-the-ci-view-is-what-the-pin-rules-read-at-the-top-of-a-condition),
Q-UI-1689 to Q-UI-1691. No migration and no write of its own: an edit is the mapping's `PUT` or `DELETE` with the ETag the row carries.

| What | Where |
|---|---|
| the grants of a principal: its policies, its groups' policies and its inline grants per repository, from the installed index; one pass over the index's grants for a page of holders, each distinct inline selector matched once | `GrantsOf`, `RepositoriesAt` of [grants_of.go](../../internal/authz/grants_of.go) |
| what a condition pins: the top-level `equals` or `in` on a claim, through `topLeaves`; unlike the pin rules it takes a leaf with `ignoreCase` too | `PinnedValues` of [condition.go](../../internal/ci/claims/condition.go) |
| the grouping into pipelines, the filters, the keyset pages, the turn to repositories; the note of R-CI-032 from the actions the index resolves | `buildPipelines`, `pinOf`, `pipelinePage`, `repositoryRows` of [view.go](../../internal/ci/view.go) |
| the statements of a page: `CiIssuerList`, `CiMappingListAll` (with `readMappings`: suspension, policy bindings, groups), `CiViewLastExchanges` (one probe of `ci_issuances_repository` per pinned repository ID) | [ci_mappings.sql](../../internal/meta/postgres/queries/ci_mappings.sql), [ci_issuances.sql](../../internal/meta/postgres/queries/ci_issuances.sql) |
| `GET /api/v1/ci/view/pipelines`, `GET /api/v1/ci/view/repositories` (`ci:read`); the cursor is the sort key (`PipelineSortKey`, `RepositorySortKey`); `CIServices.View`, wired where the decision point is | [ci_view_api.go](../../internal/api/v1/ci_view_api.go), `ciAPI` of [wire_ci.go](../../internal/app/wire_ci.go) |
| the page and its tabs (`?tab=`, a link's `?repository=` or `?pipeline=`); the issuer list, the issued tokens and the provider connections (P4) as tabs | [ci-view.ts](../../web/src/app/features/ci/ci-view.ts), [issuer-list.ts](../../web/src/app/features/ci/issuer-list.ts), [issuances-page.ts](../../web/src/app/features/ci/issuances-page.ts), [provider-list.ts](../../web/src/app/features/ci/provider-list.ts) |
| the tab Pipelines: a table per issuer (`group="ci-pipelines"`: all tables or all blocks, R-UI-277), closed rows, the row's and the grant's menu, `live()` | [pipeline-list.ts](../../web/src/app/features/ci/pipeline-list.ts) |
| the tab Repositories | [repository-reach-list.ts](../../web/src/app/features/ci/repository-reach-list.ts) |
| the editor in a dialog (`MappingEditor` with `embedded`, its `saved` output; closing asks before unsaved changes go, `mayDiscard` of [unsaved-guard.ts](../../web/src/app/shared/unsaved-guard.ts)), the actions of an inline grant | [ci-view-dialogs.ts](../../web/src/app/features/ci/ci-view-dialogs.ts), [mapping-editor.ts](../../web/src/app/features/ci/mapping-editor.ts) |
| the words of a row and the body of an edit (`mappingInputOf`, `withInlineActions`, `withoutSelector`, `withoutGrant`) | [ci-view-model.ts](../../web/src/app/features/ci/ci-view-model.ts) |
| the every-job mapping of P7: the pin kind `every-job` first of its issuer (`pinOrder`), its route `…/every-job` (`mappingRoute`), its writes through `putEveryJob` and `deleteEveryJob` (`saveMapping`), its **Edit** to the issuer's section | [view.go](../../internal/ci/view.go), [ci_view_api.go](../../internal/api/v1/ci_view_api.go), [ci-view-dialogs.ts](../../web/src/app/features/ci/ci-view-dialogs.ts), [pipeline-list.ts](../../web/src/app/features/ci/pipeline-list.ts) |

What the view does not answer: the last exchange of a row pinned by path, by tenant or by nothing (no index on those columns); a
grant whose repositories are a template of the job's claims names its selectors and "decided per job"; packages and paths narrow a
grant only as the words "some packages or paths".

| Test | Tier | Time, data |
|---|---|---|
| `TestR_CI_036_TheGrantsOfAMappingComeFromTheIndex`, `TestR_CI_036_AProjectMappingHoldsItsProjectsGrantsOnly`, `TestR_CI_036_GrantsOfSeveralHoldersAndTheInternalRepositories` ([grants_of_test.go](../../internal/authz/grants_of_test.go)) | unit | milliseconds; the CI fixture's five repositories and four policies |
| `TestR_CI_036_PinnedValuesReadTheTopLevelAsThePinRulesDo` ([pinned_test.go](../../internal/ci/claims/pinned_test.go)) | unit | milliseconds; condition literals |
| `TestR_CI_036_MappingsGroupIntoThePipelinesTheyPin`, `TestR_CI_036_ThePipelineListSortsFiltersAndPages`, `TestR_CI_036_TheRepositoryListNamesThePipelinesAndEveryCIToken`, `TestR_CI_036_TheEveryJobMappingHeadsItsIssuersGroup` ([view_test.go](../../internal/ci/view_test.go)) | unit | milliseconds; six or seven mappings, a fake of the index |
| `TestR_CI_036_TheViewListsEveryGrantOnceByPipelineAndByRepository` ([view_test.go](../../test/integration/ci/view_test.go)) | integration, one web replica | about 5 s; three mappings, two policies, four repositories, one issuance record |
| `TestR_CI_036_APageOfTheCIViewCostsAConstantNumberOfStatements` ([ci_view_test.go](../../test/integration/querybudget/ci_view_test.go)) | integration, one web replica | about 8 s; 3 then 21 mappings, 4 statements a page either way |
| the R-CI-036 case of `TestCIIssuanceIndexes` ([ci_issuance_plans_test.go](../../test/integration/postgres/ci_issuance_plans_test.go)) | integration, EXPLAIN | milliseconds inside the test's seeded 200,000 records |
| [ci-view.spec.ts](../../web/src/app/features/ci/ci-view.spec.ts) | web unit | about 2 s; the fake API |

## W7: the end-to-end tests on kind

The reference pipeline of R-CI-028 with the real npm and .NET clients against the issuer double, in the scatter profile; the page is
[e2e.md](e2e.md#the-ci-tests). What W7 built:

| What | Where |
|---|---|
| The set `ci` (every change: `TestCIPipeline`, `TestCITokens`, `TestCITasks`) and the set `ci-ha` (nightly: the drained node, Valkey stopped, the failover with `FLUSHALL`, the deleted pod) | [test/e2e/ci_*_test.go](../../test/e2e), [deploy/dev/e2e.sh](../../deploy/dev/e2e.sh), the jobs `e2e-ci` of Test and Release (port 8091) and of HA and Performance (port 8092) |
| The browser journey `13-ci` | [web/e2e/tests/13-ci.spec.ts](../../web/e2e/tests/13-ci.spec.ts), started by `TestE1_11Journeys` |
| The double on kind, once per issuer (`STUB=oidcstub`, `oidcstub-single`), pinned to the control-plane node | [deploy/dev/oidcstub.yaml](../../deploy/dev/oidcstub.yaml) |
| `curl` and `jq` in the client images, with exact apt pins | `tools/versions.env`, `test/e2e/clients`, `test/e2e/nugetclients` (Q-CI-45) |
| `make dev-up` rolls the pods when the loaded image changed | [deploy/dev/up.sh](../../deploy/dev/up.sh) |

### Contract changes

- The OpenAPI document has no `501` answer on the CI operations any more (`NotImplementedCI` is gone); `ci_not_implemented` remains in the
  error codes for a service option left nil (the issuer service of `quader migrate`) and for the task handlers.
- The `nuget.config` of the specification's Examples names `nuget-internal` as a source with credentials (Q-CI-44), found by the first run of
  the pipeline.

## P4: provider connections and connected accounts

R-CI-037, R-AUTH-047, R-UI-280. A user connects an account at a provider connection of `ci.providers`; the access lives for the
session, sealed with its cookie ([connected-accounts.md](../security/connected-accounts.md)). The picker of R-CI-038 (P5) is the first
user of `Service.Open` and `Service.Used`.

| File | Responsibility |
|---|---|
| [account/service.go](../../internal/ci/account/service.go) | `Service`: `Providers`, `List`, `Start` and `Callback` of the connect, `Paste`, `Open` (the session's access, for P5), `Used`, `Disconnect`, `PrepareLogout` |
| [account/kinds.go](../../internal/ci/account/kinds.go) | per kind: authorization URL, token exchange, user endpoint, revocation, the provider's own page |
| [account/flow.go](../../internal/ci/account/flow.go) | the connect's flow cookie (`__Secure-qdr_ci_flow_…`, path the callback, sealed with "quader ci-account flow v1") |
| [account/start.go](../../internal/ci/account/start.go) | `StartPath`, the address of a start with the key of the session and the connection, and `StartKeyFits`, which the handler asks (Q-AUTH-58710) |
| [account/declared.go](../../internal/ci/account/declared.go), [account/clients.go](../../internal/ci/account/clients.go) | `ApplyDeclared` of `quader migrate`; the HTTP client per connection (purpose `ci_provider`) |
| [secrets/session_seal.go](../../internal/secrets/session_seal.go) | `RegisterSessionBound`, `SessionSealer` (Q-AUTH-613) |
| [api/login/connect.go](../../internal/api/login/connect.go) | `/auth/connect/{provider}/start|callback` (the start only from Quader's own origin, Q-AUTH-702, and with the key of its address, Q-AUTH-58710), the revocation after a logout |
| [api/v1/ci_accounts_api.go](../../internal/api/v1/ci_accounts_api.go) | the seven operations; `accountCaller` refuses every credential but a UI session (`session_required`) |
| [shared/ci-connect.ts](../../web/src/app/shared/ci-connect.ts) | `CiConnect.start`, which every button of the UI that connects through an app uses: it reads the start's address at the press and leaves for it |
| [test/cistub](../../test/cistub/cistub.go) | the provider REST double: OAuth (PKCE and client authentication checked), revocation, `/user`, a call log |

To add a provider kind: a `config.CIProvider*` constant and its defaults (`EffectiveWebURL`, `EffectiveAPIURL`), the kind in
`validateProviders`, the migration's CHECK, a `kind` in `kindTable`, its prefix in the double, the words of
[ci-account-words.ts](../../web/src/app/shared/ci-account-words.ts), one integration case.

| Test | Tier | Time, data |
|---|---|---|
| `TestR_AUTH_047_SessionSealedAccess` ([session_seal_test.go](../../internal/secrets/session_seal_test.go)) | unit | milliseconds, none |
| `TestR_AUTH_047_ProviderTokensAreScrubbed` ([redact_provider_test.go](../../internal/observability/redact_provider_test.go)) | unit | milliseconds, none |
| `TestR_AUTH_047_OnlyAUISessionReachesAConnectedAccount` ([ci_accounts_api_test.go](../../internal/api/v1/ci_accounts_api_test.go)) | unit | milliseconds, none |
| `TestR_AUTH_047_AConnectStartsOnlyFromQuadersOwnPages` ([connect_test.go](../../internal/api/login/connect_test.go)) | unit | milliseconds, none |
| `TestR_AUTH_047_TheDoubleChecksPKCEAndTheClient` ([cistub_test.go](../../test/cistub/cistub_test.go)) | unit | milliseconds, none |
| `TestR_CI_037_ProviderConnectionsFromTheConfiguration` ([ci_test.go](../../internal/config/ci_test.go)) | unit | milliseconds, none |
| `TestR_AUTH_047_TheAccessIsSealedToTheSession`, `…TheAccessEndsWithTheSession`, `…DisconnectPasteAndRemoval` ([ci_accounts_test.go](../../test/integration/login/ci_accounts_test.go)) | integration, area `login`, two replicas | about 4 s, 9 s (a session of 4 s runs out) and 8 s; bytes |
| `TestR_CI_037_ProviderConnectionSecrets` ([ci_test.go](../../test/chart/ci_test.go)) | chart | seconds |
| `TestR_AGENT_006_AReadOfTheAssistantCarriesNoCookie` ([ci_accounts_api_test.go](../../internal/api/v1/ci_accounts_api_test.go)) | unit | milliseconds, none |
| [connected-accounts.spec.ts](../../web/src/app/features/profile/connected-accounts.spec.ts), [ci-connect.spec.ts](../../web/src/app/shared/ci-connect.spec.ts) | web | under a second |

## P5: the pipeline picker

R-CI-038, R-UI-281, Q-CI-81, Q-CI-84, Q-CI-85. The mapping editor's **Pick from GitHub…** browses with the user's connected account
(P4's `Service.Open`) and turns the pick into the condition on the server; the mapping keeps the IDs' labels.

```mermaid
flowchart LR
    E[mapping editor] -->|"GET …/ci-accounts/{id}/browse/*"| B[browse.Service]
    B -->|Open: this session's access| A[account.Service]
    B -->|one page, outbound client| P[(provider)]
    B -->|Used: ci_account.used| A
    E -->|"POST …/conditions:from-pick"| M[MappingService.FromPick]
    M -->|ConditionOfPick: the profile's roles| C[condition + labels]
    E -->|save with labels| S[(ci_mappings.labels)]
```

| File | Responsibility |
|---|---|
| [browse/browse.go](../../internal/ci/browse/browse.go) | `Tenant`, `Repository`, `Branch`, `Environment`, `Page`, `Query` (a cursor is a page value, never a URL), `get`, `classify` (401, GitHub's SSO 403, rate limits, 404) |
| [browse/github.go](../../internal/ci/browse/github.go), [gitlab.go](../../internal/ci/browse/gitlab.go), [bitbucket.go](../../internal/ci/browse/bitbucket.go), [forgejo.go](../../internal/ci/browse/forgejo.go) | per kind: the calls, the documented shapes, the pagination (`Link`, `X-Next-Page`, `next`) |
| [browse/service.go](../../internal/ci/browse/service.go) | `Service`: opens the session's access, calls once, records `Used`; `connect_required`, `ci_provider_sso_required`, `ci_provider_rate_limited` |
| [mappings_pick.go](../../internal/ci/mappings_pick.go) | `FromPick`, `FromPickIn` (availability), `ConditionOfPick` (the leaves per profile) |
| [issuers_browse.go](../../internal/ci/issuers_browse.go) | `BrowseKind` (Q-CI-81), `DefaultBrowseProvider` (the host match), the validation of `browse_provider`: only a connection of the issuer's own CI system (`422 browse_provider_invalid`; `validateBrowseProvider` of [config/ci.go](../../internal/config/ci.go) for a declared issuer) |
| [api/v1/ci_browse_api.go](../../internal/api/v1/ci_browse_api.go) | the four browse operations and the two `conditions:from-pick` |
| the migration `ci_browse` | `ci_issuers.browse_provider` (`ON DELETE SET NULL`), `ci_mappings.labels` with `ci_labels_bounded` |
| [test/cistub/browse.go](../../test/cistub/browse.go) | the double's lists over a corpus of two tenants × three repositories × three branches, pages of two; `FailNextWith` |
| [pick-field.ts](../../web/src/app/features/ci/pick-field.ts), [pipeline-picker.ts](../../web/src/app/features/ci/pipeline-picker.ts) | a step's search field (300 ms pause, one request in flight, **Show more**), the dialog of the four steps |

`quader migrate` applies `ci.providers` before `ci.issuers` now, because a declared issuer names its `browse_provider` among them. The
connect bounce keeps the editor's draft in the `DraftStore` (session storage of the route) and returns with `?pick=1`, which opens the
picker again ([mapping-editor.ts](../../web/src/app/features/ci/mapping-editor.ts), `returnFromConnect`). The renders answer the
browse in the browser ([ci-picker.ts](../../web/e2e/renders/ci-picker.ts)); no double runs in the UI profile.

To add a browsable kind: its file in `internal/ci/browse` with a fixture per call in `testdata` (and its source in `sources.json`),
`For`, `BrowseKind`, its routes in `test/cistub/browse.go`, one integration case, the tenant's label in
[pipeline-picker.ts](../../web/src/app/features/ci/pipeline-picker.ts).

| Test | Tier | Time, data |
|---|---|---|
| `TestR_CI_038_{GitHub,GitLab,Bitbucket,Forgejo}ListsFromItsDocumentedShapes`, `TestR_UI_281_TheProvidersRefusalsAreToldApart`, `TestR_CI_038_ACursorIsAPageValueNeverAURL` ([browse_test.go](../../internal/ci/browse/browse_test.go)) | unit | under a second together; 18 fixtures, 7 KiB |
| `TestR_CI_038_APickBecomesThePinsOfTheProfile`, `…APickIsRefusedWhereItCannotBecomeAPin`, `…TheBrowseProviderOfAnIssuer`, `…LabelsAreBounded` ([mappings_pick_test.go](../../internal/ci/mappings_pick_test.go)) | unit | milliseconds, none |
| `TestR_CI_038_BrowseGitHubThroughTheApp`, `…BrowseGitLabAndBitbucket`, `…BrowseForgejoWithAPastedToken`, `…BrowsingNeedsThisSignInsAccess` ([ci_browse_test.go](../../test/integration/login/ci_browse_test.go)) | integration, area `login`, two replicas | about 4.7 s, 4.4 s, 3.7 s and 4 s; bytes |
| `TestR_CI_038_APickSavesAWriteMappingThatMatchesItsJob` ([pick_test.go](../../test/integration/ci/pick_test.go)) | integration, area `ci` | about 3.2 s; one ID token |
| [pipeline-picker.spec.ts](../../web/src/app/features/ci/pipeline-picker.spec.ts) | web | about 3 s |

## Delegations of mappings (R-CI-023)

[R-CI-023](../spec/ci-federation.md#r-ci-023--delegated-mapping-management), decisions Q-CI-94 to Q-CI-96. Built 2026-12-07 in the
server and the API, the screens 2026-12-08 ([R-UI-035](../spec/api-and-ui.md#r-ui-035--ci-identity), Q-UI-1860, Q-UI-1861; their
files are in [web-ui.md](web-ui.md#ci-identity)). A
delegation is a row of `ci_delegations` (migration [00220](../../internal/meta/postgres/migrations/00220_ci_delegations.sql)); its
mappings are ordinary rows of `ci_mappings` with `tier = 'delegation:<id>'` and `delegation_id`, so the evaluation, the exchange, the
bundle and the evaluator handle them like any tier: `Select` decides each tier on its own, `tokenOwner` treats the tier like a
project's, and a contribution of the tier is an inline-only contribution of the instance context (`Frozen.Check` refuses one with a
project or groups).

### Files

| File | Responsibility |
|---|---|
| [delegations.go](../../internal/ci/delegations.go) | `Delegation`, `DelegationInput`, the interface `Delegations` (implemented by `MappingService`, wired in `ciAPI` of [wire_ci.go](../../internal/app/wire_ci.go)), the CRUD of a delegation with its events `ci.delegation.*`, the longest record of one (`delegationBytes`, half an event, Q-CI-22310), the cascade of a delete, `DelegationsOf` (the admission and `/authz/me`), and the mapping operations of a delegation's tier (`…Delegated`) |
| [claims/delegation.go](../../internal/ci/claims/delegation.go) | `Bounds`, `CheckDelegated` (every violation with its pointer, reason `outside_delegation`), `BoundsWiden` |
| [mappings_write.go](../../internal/ci/mappings_write.go) | `tierRef.delegation`; `check` reads the delegation `FOR SHARE` (`delegationShareTx`), refuses policies and groups first, fills the delegation's lifetime, runs the rules of every mapping (`checkRules`), then `CheckDelegated`; the tier's quota is a project's (`checkProjectQuota`) |
| [policy_guard.go](../../internal/ci/policy_guard.go) | `delegatedNamed`: a policy write whose entry names a delegated mapping is `422 principal_not_allowed` |
| [authz/delegate.go](../../internal/authz/delegate.go) | `delegateRule.controls`: a delegated policy manager's CI-delegated mappings are its own (`delegate_own_entry`) |
| [authorize.go](../../internal/api/v1/authorize.go) | the declaration member `ciDelegation` and `ciDelegateAdmits` |
| [ci_delegations_api.go](../../internal/api/v1/ci_delegations_api.go), [ci_mappings_api.go](../../internal/api/v1/ci_mappings_api.go) | the delegation routes, each answer with `issuerProfile` (`ci.ChoiceOf` of [issuers_read.go](../../internal/ci/issuers_read.go): what a delegate, who reads no issuer, needs of it); `tierParam` and the `tier` parameter of the six mapping operations |
| [ci_delegations.sql](../../internal/meta/postgres/queries/ci_delegations.sql) | the statements of the delegations and `CiMappingListOfTier` |

### What the other packages rely on

- A delegated mapping's principal is `<issuer>/delegation:<id>/<name>` (`Mapping.segment`, `tierRef.segment`); `Mapping.Project` stays
  empty for it, so every `m.Project == ""` of the system tier also holds for a delegation's mapping: no project bound, no
  suspension. A delegated mapping lists no groups and no policy names it, so nothing that reads groups or policy entries meets one.
- Every write of a delegation takes the issuer row `FOR UPDATE` first, then the delegation's row; a save of a delegated mapping takes
  the issuer row `FOR UPDATE` and the delegation's `FOR SHARE`. A delegation change that does not only widen reads the tier's
  mappings under those locks and refuses with `409 mappings_outside_delegation` (Q-CI-96), so no stored mapping is ever outside.
- A deleted delegate sets `principal_id` NULL (`delegate: null`); the delegation and its mappings stay.
- The journal replay (`validMapping`) treats a `403` of the bounds like a `422`: an after-state outside its delegation is not written.

### Tests

| Test | Tier | Time, data |
|---|---|---|
| `TestR_CI_023_*` of [claims/delegation_test.go](../../internal/ci/claims/delegation_test.go) | unit | milliseconds; the pin (one that ignores case is none), the selectors, the actions, policies and groups, the lifetime, `BoundsWiden`, the bundle |
| `TestR_CI_023_TheTierParameter` of [ci_delegations_api_test.go](../../internal/api/v1/ci_delegations_api_test.go); the `ciDelegation` cases of `TestR_API_008_ParseRequirementForms` | unit | milliseconds |
| `TestR_AUTHZ_025_AMappingOfTheManagersCIDelegationIsItsOwn` of [delegate_test.go](../../internal/authz/delegate_test.go) | unit | milliseconds |
| `TestR_CI_023_ADelegateManagesTheMappingsOfItsDelegation` of [delegations_test.go](../../test/integration/ci/delegations_test.go) | integration, one web replica | about 6 s on an idle host; three npm repositories, two packages of a few hundred bytes, one exchange: both acceptance criteria, the admission, the delegate's read of its delegation with the issuer's profile, the 403s, the policy entry, the narrowing, the delete and a deleted delegate |
| the screens: [ci-delegation-screens.spec.ts](../../web/src/app/features/ci/ci-delegation-screens.spec.ts), the delegate's routes of [ci-routes.spec.ts](../../web/src/app/features/ci/ci-routes.spec.ts) | web unit, against the fakes | about a second; the tab, the delete's question, the form with its 409 and 422, the side bar's entry, the delegate's page, editor (its 403 at every member) and claim tester, a delegated row of the issuer's list |

## Derived grants (R-CI-024), package P1: the model and the save rules

[R-CI-024](../spec/ci-federation.md#r-ci-024--grants-derived-from-the-jobs-subject), decisions Q-CI-99 to Q-CI-104. P1 adds
`triggering_user`, `service_accounts` and `groups_from_claim` to `claims.Spec`, checks them at the save and stores them.

```mermaid
flowchart LR
  body[mapping body] --> api[decodeMapping] --> svc
  svc[MappingService.check] --> rules[claims.Check: checkDerived]
  rules -->|tier, provider, claim, allowed| r422[422 at the member]
  rules -->|DerivedWriteRule fails| warn[warning derived_grants_read_only]
  svc --> bind[resolveGrants: service accounts by name]
  bind --> store[(ci_mappings.grants: account IDs)]
```

### Files

| File | Responsibility |
|---|---|
| [claims/grants.go](../../internal/ci/claims/grants.go) | `Spec.ServiceAccounts`, `ClaimGroups` (`Allows`, `Render`: one name per element, at most `MaxClaimGroupElements`), `TriggeringUser` (`ResolvedIfUnknown`); `Spec.Derived`; the bundle's `FrozenMapping.TriggeringUser`, `ServiceAccounts`, `ClaimGroups`, `DerivedReadOnly` and their tiers in `checkTier` |
| [claims/derived.go](../../internal/ci/claims/derived.go) | `checkDerived` (the tiers, `checkClaimGroups`, `checkTriggeringUser`), `DerivedWriteRule` (the write rules as if a group gave `deploy`), `derivedWarnings` |
| [claims/template.go](../../internal/ci/claims/template.go) | the source `value` (`RenderValue`, `UsesValue`) and the context `groups` (no escaping) |
| [claims/check.go](../../internal/ci/claims/check.go) | `IssuerFacts.Issuer`, `IssuerFacts.Delegation`, `SaveInput.LoginIssuer` |
| [mappings_bind.go](../../internal/ci/mappings_bind.go), [mappings_store.go](../../internal/ci/mappings_store.go), [mappings_read.go](../../internal/ci/mappings_read.go) | service accounts by name → principal ID in the system tier (`unknown_service_account`), stored by ID, read back by name; a deleted account drops out |
| [mappings.go](../../internal/ci/mappings.go), [wire_ci.go](../../internal/app/wire_ci.go) | `MappingsOptions.LoginIssuer` from `auth.oidc.providers`; a replay answers every provider with the CI issuer's own issuer |
| [journal_replay.go](../../internal/ci/journal_replay.go) | `grantsNarrow`: accounts a subset, claim groups unchanged or removed, the bound unchanged |
| [ci_mappings.sql](../../internal/meta/postgres/queries/ci_mappings.sql) | `CiServiceAccountsByName`, `CiServiceAccountsByID` |

### What the other packages rely on

- **The bundle is version 6.** A contribution may carry `triggeringUser` (a user ID), `serviceAccounts` and `claimGroups` (principal
  IDs, at most 64 claim groups) and `derivedReadOnly`; `Frozen.Check` holds the tier table of Q-CI-99 for them.
- **The write rule is one call.** The exchange computes `DerivedReadOnly` as `claims.DerivedWriteRule(facts, input) != nil` from the
  mapping and issuer it reads; the save's warning uses the same call.
- **A claim group is a rendered name**, not yet a group: `ClaimGroups.Render` gives the names, `Allows` the glob test; the lookup, the
  name pattern and the ignored list belong to the exchange.
- **`triggering_user` is checked against the configuration at the save only.** The exchange re-reads the provider's issuer.

### Tests

| Test | Tier | Time, data |
|---|---|---|
| `TestR_CI_024_*`, `TestR_CI_014_ValueRendersEachElementOfAGroupsClaim` of [claims/derived_test.go](../../internal/ci/claims/derived_test.go) | unit | milliseconds; the decode, the tier table, the provider rules, the claim-group rules, the write rule and its warning, the unguarded claim, `value`, the bundle |
| `TestR_CI_024_TheComparatorOfTheDerivedGrantKinds` of [journal_replay_test.go](../../internal/ci/journal_replay_test.go) | unit | milliseconds; every clause narrows or widens, and a journaled record with the members reads |
| `TestR_CI_024_TheMappingServiceStoresServiceAccountsAndChecksLoginProviders` of [derived_model_test.go](../../test/integration/ci/derived_model_test.go) | integration, area `ci`, in process | about 3.3 s; one service account, one project; the name resolution and storage, a deleted account, the project tier's refusal, the configured login provider |

## Derived grants (R-CI-024), package P2: the exchange

Decisions Q-CI-105 to Q-CI-108. The exchange resolves the derived grants of each selected contribution in its transaction, before
the bundle is built; the scope counts them; the issuance record lists the ignored claim groups.

```mermaid
flowchart TD
  sel[selectOn: renderGrants renders Grants and GroupsFromClaim] --> tx[inTx]
  tx --> rd[resolveDerived per contribution]
  rd --> tu[triggeringUser: LoginIssuer, CiExchangeTriggeringUser]
  tu -->|refused| tier{system tier?}
  tier -->|yes| fail[400 no_matching_mapping, detail in ci.exchange.denied]
  tier -->|no| drop[contribution dropped]
  rd --> ro[DerivedWriteRule: DerivedReadOnly]
  rd --> cg[resolveClaimGroups: one CiGroupsByName]
  tx --> mint[mint: liveAccounts, CIScope with accounts]
  mint --> rec[record: claim_groups_ignored, derivedDetails]
```

### Files

| File | Responsibility |
|---|---|
| [exchange_derived.go](../../internal/ci/exchange_derived.go) | `resolveDerived` (the tier rule of Q-CI-105), `triggeringUser`, `resolveClaimGroups` and `unchecked` (the reasons of Q-CI-107), `ignoredRecord`, `liveAccounts`, `derivedDetails`; every judgement of a public issuer is marked there |
| [select.go](../../internal/ci/select.go) | `Contribution.ClaimGroupNames` (rendered at the selection), `Contribution.Derived`, `Contribution.Frozen` with the derived IDs |
| [exchange_tx.go](../../internal/ci/exchange_tx.go), [exchange_service.go](../../internal/ci/exchange_service.go), [exchange.go](../../internal/ci/exchange.go) | the call in `inTx`, the accounts passed to the scope, the record and the event; `ExchangeOptions.LoginIssuer`; `ExchangeError.Detail` (the audit event only) |
| [ci_scope.go](../../internal/authz/ci_scope.go), [index.go](../../internal/authz/index.go) | `CIScopeOf(f, accounts)`: claim groups, active accounts, their groups and their accounts of a repository, under `DerivedReadOnly`; `ciTexts` holds service accounts' policy texts |
| [mappings_evaluate.go](../../internal/ci/mappings_evaluate.go), [services.go](../../internal/ci/services.go) | `dryRunClaimGroups`: `EvaluateResult.ClaimGroups`, one `ClaimGroupOutcome` per name |
| [issuances.go](../../internal/ci/issuances.go), [issuance.go](../../internal/ci/issuance.go) | `Issuance.ClaimGroupsIgnored`; `onlyProject` drops it and the triggering user |
| [ci_exchange.sql](../../internal/meta/postgres/queries/ci_exchange.sql), [00221_ci_claim_groups_ignored.sql](../../internal/meta/postgres/migrations/00221_ci_claim_groups_ignored.sql) | `CiExchangeTriggeringUser`, `CiExchangeServiceAccounts`, the column `claim_groups_ignored` |

### What use time relies on

- **The bundle carries IDs, not grants.** `FrozenMapping.TriggeringUser` is the user's principal ID, `ServiceAccounts` the IDs the
  mapping named (their status is not checked at the exchange's freeze), `ClaimGroups` existing groups; the evaluator reads status,
  memberships and grants live.
- **`DerivedReadOnly` caps the accounts and claim groups only**, never the mapping's own grants.
- **A refused bound never reaches the evaluator**: a contribution whose user is unknown under `deny`, inactive or whose provider is
  gone is not in the bundle.

### Tests

| Test | Tier | Time, data |
|---|---|---|
| `TestR_CI_024_*` of [exchange_derived_test.go](../../internal/ci/exchange_derived_test.go) | unit, fakes | about 1 s; the tier rule, `mapping_only`, the inactive user, the provider gone, each ignore reason, the 64 and 100 bounds, the read cap, the accounts passed to the scope |
| `TestR_CI_024_TheExchangeScopeCountsTheDerivedPrincipals` of [ci_scope_derived_test.go](../../internal/authz/ci_scope_derived_test.go) | unit | milliseconds; claim groups, active accounts, their groups, a repository's account, the read cap, a project tier |
| `TestR_CI_024_FreezeAndTheScopeKeepWhatTheExchangeResolved` of [claims/derived_test.go](../../internal/ci/claims/derived_test.go) | unit | milliseconds |
| `TestR_CI_024_TheExchangeResolvesTheDerivedGrantsAgainstTheDatabase` of [derived_exchange_test.go](../../test/integration/ci/derived_exchange_test.go) | integration, area `ci`, in process | about 3.5 s, most of it the replica's start; two users with identity rows, two groups, one account, rows of bytes; the queries, the migration, the denial detail, the dry run |
| the subtest of R-CI-024 in `TestR_CI_020_IssuerAndMappingEntriesReplayIntoTheRestoredDatabase` of [journal_ci_replay_test.go](../../test/integration/backup/journal_ci_replay_test.go) | integration, area `backup` | one issuer and one mapping more in the twin; the replay's save rules pass a mapping bound to the triggering user |

## Derived grants (R-CI-024), package P3: use time and the API

Decisions Q-AUTHZ-421 to Q-AUTHZ-424 and Q-AUTH-666. Every request reads the bundle's triggering users and service accounts as they
are now; the evaluator unites each contribution's grants with its claim groups and live accounts and bounds a contribution by its user's
own decision. The mapping API takes and shows the three kinds; the issuance record and the dry run show what was derived.

```mermaid
flowchart LR
  tok[qdr_cit_ token] --> stage[auth stage: ciPrincipals]
  stage -->|users, accounts: status, groups, external| sub[Subject.CIPrincipals]
  sub --> grants[ciGrantsAt: derive, boundUser]
  grants --> by[ciGrantedBy per contribution]
  by -->|gives a| bound{bound?}
  bound -->|no| allow[allow]
  bound -->|yes| ua[userAllows: the user's evaluate, memoised]
  ua -->|allow| allow
  ua -->|deny| refuse[deny.triggering-user]
```

### Files

| File | Responsibility |
|---|---|
| [auth/ci_principals.go](../../internal/auth/ci_principals.go) | `ciPrincipals`: each frozen user and account once through the principal store, its groups when active; not found is left out, a store failure is 503 |
| [auth/stage.go](../../internal/auth/stage.go), [auth/standing.go](../../internal/auth/standing.go), [auth/explain_subject.go](../../internal/auth/explain_subject.go) | the stage sets `Result.CIPrincipals`; `Standing` and `Reauthenticate` read them again (the latter through `Subject.WithCIPrincipals`); the explanation of a token reads them |
| [httpserver/caller/principal.go](../../internal/httpserver/caller/principal.go), [app/m1_convert.go](../../internal/app/m1_convert.go), [api/edge/subject.go](../../internal/api/edge/subject.go) | the hand-over of `CIPrincipals` into `authz.Subject` |
| [authz/ci.go](../../internal/authz/ci.go) | `derive` (claim groups, active accounts and their groups), `boundUser`, `userAllows` with `userAnswers`, `principalsFor`, `accountGrant`, `ciGrantedBy`; the shortcuts skip a bound contribution |
| [authz/visibility.go](../../internal/authz/visibility.go), [authz/decide.go](../../internal/authz/decide.go), [authz/explain.go](../../internal/authz/explain.go), [authz/ownership_ci.go](../../internal/authz/ownership_ci.go) | `ciInternal`; `deny.triggering-user`; the explanation's step and the names of claim groups and accounts; the IDs an ownership claim names |
| [ci/claims/derived.go](../../internal/ci/claims/derived.go), [ci/issuers_trust.go](../../internal/ci/issuers_trust.go) | `MaxServiceAccounts` (64); `checkClaimGroupsTx`: an issuer whose mapping takes groups from a claim does not become public |
| [ci/issuance.go](../../internal/ci/issuance.go), [ci/issuances.go](../../internal/ci/issuances.go), [ci_issuances.sql](../../internal/meta/postgres/queries/ci_issuances.sql) | `IssuanceDerived` (`derivedOf`), `IssuanceGroup.FromClaim`, `setGroups` and one `CiIssuancePrincipalNames` read per page; `onlyProject` keeps only `TriggeringUserBound` |
| [api/v1/ci_mappings_api.go](../../internal/api/v1/ci_mappings_api.go), [api/v1/ci_issuances_api.go](../../internal/api/v1/ci_issuances_api.go) | `grantsOut` with the three kinds, `evaluateOut` with `claimGroups`, `derivedBody` |

### Tests

| Test | Tier | Time, data |
|---|---|---|
| `TestR_CI_024_TheTriggeringUserBoundsEachContributionItIsFrozenFor`, `TestR_CI_024_ServiceAccountsAndClaimGroupsAddTheirLiveGrants` of [ci_derived_test.go](../../internal/authz/ci_derived_test.go) | unit | milliseconds; the bound per contribution, an administrator's bound, a disabled and an unknown user, the levels, the shortcuts and ownership, accounts, a repository's account, claim groups, the read cap |
| `TestR_CI_024_TheStageReadsTheBundlesUsersAndAccountsNow` of [ci_principals_test.go](../../internal/auth/ci_principals_test.go) | unit, a fake store | milliseconds; one read per principal, not found left out, groups of an active one only |
| `TestR_CI_024_ARecordNamesItsClaimGroupsUserAndAccounts` of [issuances_test.go](../../internal/ci/issuances_test.go) | unit | milliseconds; `fromClaim`, the names, the project's view |
| `TestR_CI_024_AMappingBodyCarriesTheDerivedGrantKinds`, `TestR_CI_024_TheDryRunAndTheRecordShowWhatWasDerived` of [ci_mappings_api_test.go](../../internal/api/v1/ci_mappings_api_test.go) | unit | milliseconds; the decode and the read of the three kinds, `claimGroups`, `derived` |
| the use-time subtests of `TestR_CI_024_TheExchangeResolvesTheDerivedGrantsAgainstTheDatabase` of [derived_exchange_test.go](../../test/integration/ci/derived_exchange_test.go) | integration, area `ci`, in process | part of its run; four npm tarballs of a few hundred bytes: the bound with and without the user's deploy, the read cap, the record's API shape, the refused switch to public, a user disabled while the token lives |

### What a bound token costs a listing

Measured once on 2026-12-10 by `TestMeasureBoundCITokenListing` of [listing_measure_test.go](../../test/integration/ci/listing_measure_test.go),
a measurement that runs only with `QUADER_TEST_MEASURE_CI_LISTING=1` (its comment has both commands). A generic repository of 3,000 file
rows of one byte is listed whole through `/files/` (one page) by three subjects that read it through the same policy, 51 times each,
interleaved, against one web replica in process. The evaluations are counted in a second build with atomic coverage counters of
`internal/authz`, which reports no time.

| Subject | Evaluations per listing | Of them the user's own | Median (min to max), load 14 | Median, load 43 to 57 |
|---|---|---|---|---|
| a user's token | 3,002 | 0 | 15 ms (12 to 28) | 25 ms |
| CI token, unbound mapping | 3,002 | 0 | 16 ms (13 to 29) | 22 ms |
| CI token, mapping bound to that user | 6,004 | 3,002 | 19 ms (16 to 32) | 28 ms |

Measured: a bound mapping doubles the evaluator's calls, one decision of the user per row; the memo saves none of them within a
listing, since `userAnswers` keys on the path (read in the code). Derived from the medians: about 1 µs a row, 3 ms of 19 ms at 3,000
rows. The two calls beyond the rows belong to the request itself; which decisions they are was not traced.

## The writer of a mapping (Q-AUTHZ-430)

A mapping records the user who last created or replaced it (`ci_mappings.written_by`, `writer_was_external`, migration
[00224](../../internal/meta/postgres/migrations/00224_credential_issuer.sql)); `createTx` and `replaceTx` of
[mappings_write.go](../../internal/ci/mappings_write.go) take it from `token.IssuerOf` (the caller when a user, else the issuer of the
token it presents), the journal's replay keeps it. The exchange reads it again under its lock (`CiExchangeLockMappings`, so a cached
mapping set never hands on a writer deleted meanwhile) into `Contribution.Writer` of [select.go](../../internal/ci/select.go), and
`Frozen` stores it as `writer` and `writerWasExternal` of the contribution. `ciPrincipals` reads each writer once with the triggering
users and accounts; `writerInternal` of [visibility.go](../../internal/authz/visibility.go) lets a contribution count for `internal`
only while its writer is known and not external. A mapping that records no writer counts as before.

| Test | Tier | Time, data |
|---|---|---|
| `TestR_AUTHZ_030_ACITokenReadsInternalOnlyThroughAMappingAnInternalUserWrote` of [ci_writer_test.go](../../internal/authz/ci_writer_test.go) | unit | milliseconds; an internal, a marked and an unknown writer, one deleted while external, none recorded, a second contribution, a bound one; the grant and the public read stay |
| the writer's assertions in `TestR_CI_009_*` of [select_test.go](../../internal/ci/select_test.go) | unit | microseconds |
| the frozen writer in `TestR_CI_020_*` of [exchange_mappings_test.go](../../test/integration/ci/exchange_mappings_test.go) | integration, area `ci` | one SQL read, about 0 s more |

## The CI entries of the revocation journal

The issuer and mapping entries of R-CI-020 are replayed by [journal_replay.go](../../internal/ci/journal_replay.go) (the backup lane's
package E); [backup.md](backup.md#exposure-and-ci-in-the-journal-package-e) describes the handler, the comparators and their tests.
`ci.token.revoked` is replayed by `internal/auth/token`; its cause `contribution` is skipped, because the mapping's own entry ends the
contribution again (Q-CI-70).

## No token for a fork's pipeline (R-CI-012)

No pipeline of a fork gets a token, under any configuration ([Q-CI-9](../spec/ci-federation.md#q-ci-9--default-for-cross-project-fork-pipelines)).
`selectOn` asks the profile's roles first and answers `fork_pipeline_refused` (400 `invalid_request`) before any mapping is evaluated,
so the dry run shows the same failure with an empty trace.

```mermaid
flowchart LR
    C[verified claims] --> F{"Roles.ForkPipeline"}
    F -- "GitLab: project_id, job_project_id,<br/>source_project_id differ" --> R[fork_pipeline_refused]
    F -- "GitHub, Forgejo: event_name<br/>in ForkEvents" --> R
    F -- no --> M[mappings, tier by tier]
```

| File | Responsibility |
|---|---|
| [claims/roles.go](../../internal/ci/claims/roles.go) | `Roles.Fork` (claims that must agree), `Roles.ForkEvents` (events that run a fork's code), `ForkPipeline` |
| [profile/table.go](../../internal/ci/profile/table.go) | GitLab requires `job_project_id` (Q-CI-109); GitHub and Forgejo list `pull_request_target` (Q-CI-110) |
| [issuers_validate.go](../../internal/ci/issuers_validate.go) | an issuer's `required_claims` keep every claim of the profile's `Fork` that the profile requires (the reason `must_include`) |
| [select.go](../../internal/ci/select.go) | the guard in `selectOn`; no caps, no `Selection.CrossProject` |
| migration `00222_ci_no_fork_pipelines.sql` | drops `ci_token_issuances.cross_project` and the option from stored mappings |

What the other packages rely on: a mapping has no option for forks, and a body that names `crossProjectSource` is refused as an unknown
member; the bundle is version 6 and has no cross-project flag and no caps (`DecodeFrozen` reads 6 only); the issuance record and the dry
run have no `crossProject`.

| Test | Tier | What it shows |
|---|---|---|
| `TestR_CI_012_AForkPipelineIsRefusedBeforeAnyMapping`, `TestR_CI_012_PullRequestTargetIsRefusedOnGitHubAndForgejo`, `TestR_CI_012_AGitLabTokenWithoutJobProjectIDIsRefused` of [fork_guard_test.go](../../internal/ci/fork_guard_test.go) | unit, recorded fixtures | refused whatever the mappings, in both selections; the event; the missing claim and the issuer that leaves it out |
| `TestR_CI_012_TheForkPipelineClassification` of [scope_test.go](../../internal/ci/claims/scope_test.go) | unit | the classification per profile |
| `TestR_CI_012_AMappingThatOptsInToForkPipelinesIsRefusedAtDecode` of [ci_mappings_fork_test.go](../../internal/api/v1/ci_mappings_fork_test.go) | unit | the removed option is an unknown member |
| `TestR_CI_012_TheDryRunRefusesAForkPipeline` of [dryrun_test.go](../../test/integration/ci/dryrun_test.go) | integration, area `ci` | the dry run's failure and its empty trace |

## TFP-1: the provisioning pipeline (R-CI-040)

R-CI-040, Q-CI-120 to Q-CI-128 and [authorization.md](../spec/authorization.md) Q-AUTHZ-445 to Q-AUTHZ-450: the owner's "… es soll auch
wieder möglich sein, die Provisionierung Ci-Token based vorzunehmen. Hierfür kann im Admin Panel eine Pipeline gewählt werden." A
provisioning choice is an ordinary mapping of the tier `provisioning` (principal `<issuer>/provisioning:<name>`), so the exchange,
the pins, freezing, the journal and the issuance record treat it as any mapping. What is its own: the routes, what it administers
(`options.provisioning`), the save rules, that it contributes only to an exchange that asks for `admin`, the bundle of capabilities, the
gate's declaration `x-quader-ci: provisioning`, the guard, and the job on every audit event of a CI token. The server and the API are
built, and the screen by TFP-2 ([below](#tfp-2-the-screen-provisioning-pipelines)).

```mermaid
flowchart LR
    X["exchange, scope admin"] --> S["SelectFor(admin): the tier provisioning takes part"]
    S --> A["admitAdmin: stored scope admin: true,<br/>else scope_not_granted"]
    A --> T["token: bundle v8 with Job and<br/>FrozenMapping.Provisioning"]
    T --> G{"ciGate"}
    G -- "x-quader-ci: provisioning<br/>and a choice that covers the path's project" --> C["capabilities = the bundle<br/>(authz.provisioningCapabilities)"]
    G -- otherwise --> R["403 ci_token_restricted"]
    C --> H["handler: RoleHolders guard,<br/>createProject / moveRepository bound"]
    H --> E["audit event: actor.ci"]
```

### Files

| File | Responsibility |
|---|---|
| [internal/ci/claims/provisioning.go](../../internal/ci/claims/provisioning.go) | `TierProvisioning`, `Provisioning` (`{"projects": "all"}` or a list, `Covers`, `Union`, `Check`), `checkProvisioning` (the pins of a write whatever the grants), `provisioningWarning` |
| [internal/ci/claims/check.go](../../internal/ci/claims/check.go), [grants.go](../../internal/ci/claims/grants.go) | `IssuerFacts.Provisioning`; no derived grant kind in the tier (Q-CI-126); `FrozenVersion` 8, `Frozen.Job` (`JobOf`), `FrozenMapping.Provisioning`, `Frozen.Provisioned` |
| [internal/ci/claims/scope.go](../../internal/ci/claims/scope.go) | `ScopeAdmin`, `ParseRequestScope` (the exchange's `admin` item; `admin:<x>` is `scope_malformed`) |
| [internal/ci/mappings_provisioning.go](../../internal/ci/mappings_provisioning.go) | `ListProvisioning` (with `LastExchange`), `GetProvisioning`, `PutProvisioning` (creates without `If-Match`, replaces with it), `DeleteProvisioning` |
| [internal/ci/select.go](../../internal/ci/select.go), [exchange_scope.go](../../internal/ci/exchange_scope.go), [mappings_evaluate.go](../../internal/ci/mappings_evaluate.go) | `SelectFor(…, admin)` skips the tier without `admin`; `admitAdmin` sets the stored scope's `admin` or refuses; the dry run does the same |
| [internal/ci/revoke.go](../../internal/ci/revoke.go), [ttl.go](../../internal/ci/ttl.go), [mappings_write.go](../../internal/ci/mappings_write.go) | `endContribution` revokes the whole token when the ended contribution provisions; `tokenOwner` puts it first; `widens` is false for the tier, so every replace ends its tokens (Q-CI-128) |
| [internal/authz/provisioning.go](../../internal/authz/provisioning.go), [decide.go](../../internal/authz/decide.go) | `provisioningCaps`, `ProvisioningCapabilities`; `capabilities` of a CI subject is the bundle while its scope holds `admin` and a provisioning contribution counts (`ciContributes`) |
| [internal/api/v1/ci_provisioning_api.go](../../internal/api/v1/ci_provisioning_api.go) | the four routes; `provisioningOf` (the caller's choices), `provisioningAdmits` (the gate's project bound), `provisioningCovers` (a body's project), `provisioningUnbound` |
| [internal/api/v1/authorize.go](../../internal/api/v1/authorize.go), [document.go](../../internal/api/v1/document.go) | `ciGate` admits on `Operation.CIProvisioning`; `parseCIAdmitted` reads `admitted` and `provisioning` |
| [internal/api/v1/auth_services.go](../../internal/api/v1/auth_services.go) | `RoleHolders` answers 403 `ci_token_restricted` to a CI token that writes a principal a system role is bound to |
| [internal/audit/event.go](../../internal/audit/event.go), [cijob.go](../../internal/audit/cijob.go), [authz/audit.go](../../internal/authz/audit.go) | `Actor.CI` (`CIJob`), filled by `authz.ActorCI(sub.CI)` wherever an actor is built from a subject; column `audit_event.actor_ci`, the API's `actor.ci`, the CSV's `actorCi` |
| [00229_ci_provisioning.sql](../../internal/meta/postgres/migrations/00229_ci_provisioning.sql) | the tier, the check that `options.provisioning` is the tier's and only the tier's, the principal name `<issuer>/provisioning:<name>`, the column `actor_ci` |

### What the other packages rely on

- **TFP-2 (the screen)** reads `GET /api/v1/ci/provisioning` (`listCiProvisioning`, items `CiProvisioning`: a `CiMapping` with
  `provisioning` and `lastExchangeAt`) and writes `PUT|DELETE /api/v1/ci/issuers/{issuer}/provisioning/{name}`
  (`putCiProvisioning`, `deleteCiProvisioning`: `roles:write` declared, `ci:write` asked by the handler, a recent sign-in). The warning
  `provisioning_without_environment` has its sentence in `ciWarningText` of
  [ci-common.ts](../../web/src/app/features/ci/ci-common.ts). The CI view routes a choice to its address (`mappingRoute`).
- **TFP-3 (the provider's provisioning case)** exchanges with `scope="admin …"` against the issuer double `test/oidcstub`; the token is
  admitted on every operation that declares `x-quader-ci: provisioning`, and every create it calls takes `Idempotency-Key`
  (R-API-014, Q-API-506).
- **TFP-8 (the marker)** hangs on two places: the actor of a write, `audit.Actor.CI` (set by `authz.ActorCI`), says that a provisioning
  token wrote; a choice's end goes through `MappingService.deleteOf` for `TierProvisioning` and `TokenRevoker.RevokeMappingTx`.
- A new management operation is closed to a provisioning token until it declares `x-quader-ci: provisioning`; one that issues a
  credential, binds a role or writes an issuer or a choice goes into `provisioningGuard` of
  [ci_provisioning_test.go](../../internal/api/v1/ci_provisioning_test.go) with its reason instead. An operation without a project in
  its path that a narrowed choice must reach is named in `provisioningUnbound` and checks its body's project with `provisioningCovers`.
- A new create (a POST that answers 201) declares `x-quader-idempotency-key: optional` and runs through `s.idem.Do` with a create of
  its service in the caller's transaction, or goes into `idempotencyExempt` with its reason.

### Tests

| Test | Tier, time, data |
|---|---|
| `TestR_CI_040_TheSaveRulesOfAChoice`, `TestR_CI_040_AChoiceCoversItsProjects` ([provisioning_test.go](../../internal/ci/claims/provisioning_test.go)) | unit, under 10 ms; condition literals |
| `TestR_CI_040_TheBundleHoldsWithinItsProjects` ([provisioning_test.go](../../internal/authz/provisioning_test.go)) | unit, under 10 ms; the CI fixture's index |
| `TestR_CI_040_TheGateAdmitsAProvisioningTokenOnDeclaredOperationsOnly`, `TestR_CI_040_NoGuardedOperationDeclaresProvisioning`, `TestR_API_014_EveryCreateTakesAnIdempotencyKey` ([ci_provisioning_test.go](../../internal/api/v1/ci_provisioning_test.go)) | unit, under 1 s; the embedded API document |
| `TestR_CI_040_AChosenPipelineProvisionsAndMeetsTheGuard`, `TestR_CI_040_DeletingTheChoiceEndsItsTokens`, `TestR_CI_040_TheAuditNamesTheJob` ([provisioning_test.go](../../test/integration/ci/provisioning_test.go)) | integration, area `ci`, about 7 s together; a web replica for the exchange and an api replica for every management call; ID tokens of `test/oidcstub`, no artifact |

## TFP-2: the screen Provisioning pipelines

R-CI-040's screen and R-UI-035: Admin area › Identity › **Provisioning pipelines** (`/admin/ci/provisioning`, Q-UI-1911). The list reads
`listProvisioning` and the issuers and profiles once, again by itself every 30 seconds (`live()`); **Choose a pipeline** opens the
dialog, whose pipeline comes from the picker of R-CI-038 (`write: true`, so the pick pins the protected branch) and whose save is a
`putProvisioning` without `If-Match`. What a choice administers is in the dialog's plain path (Q-CI-136); the name, the reads, the
lifetime and the description are filled in behind **More settings** (Q-CI-137). A connect at the provider leaves the page and comes back
with `?choose=<issuer>&connect=…`, which reopens the dialog and picks. The manual's page is
[administer/provisioning-pipelines.md](../manual/administer/provisioning-pipelines.md).

| File | Responsibility |
|---|---|
| [provisioning-list.ts](../../web/src/app/features/ci/provisioning-list.ts) | the page: rows, the sentence of what a choice may do, **Remove** (asked first, the row's ETag), the return from a connect |
| [provisioning-dialog.ts](../../web/src/app/features/ci/provisioning-dialog.ts) | **Choose a provisioning pipeline**: issuer, pick, what it administers, **More settings**, the save and its warning (Q-UI-1913) |
| [provisioning-words.ts](../../web/src/app/features/ci/provisioning-words.ts) | pure: `choiceWords` (a choice in words by the profile's roles, Q-UI-1912), `provisioningInput` (the body), `suggestedName` |
| [ci-api.ts](../../web/src/app/api/ci-api.ts), [fakes-ci.ts](../../web/src/app/api/testing/fakes-ci.ts) | `listProvisioning`, `putProvisioning`, `deleteProvisioning`, and the fake's rules of the server (428, 412, `pin_required`, the environment warning) |
| [mapping-list.ts](../../web/src/app/features/ci/mapping-list.ts), [pipeline-list.ts](../../web/src/app/features/ci/pipeline-list.ts), [ci-view-dialogs.ts](../../web/src/app/features/ci/ci-view-dialogs.ts) | a choice is not an issuer's mapping: the Mappings tab leaves it out, the CI view edits it on this page and writes it through its own route (Q-UI-1914) |

| Test | Tier, time, data |
|---|---|
| `R-CI-040 …` of [provisioning.spec.ts](../../web/src/app/features/ci/provisioning.spec.ts): the rows and the empty page, the dialog's save through the picker with the warning, **Remove**, a reader without `roles:write`, the body and the words, the CI view's replace | component, about 0.4 s together; the fakes, two choices |
| the renders `admin-ci-provisioning` (the auditor, read-only) and `admin-ci-provisioning-rows` (the empty page, four choices, the dialog, the pick, **More settings**, the saved warning) of [ci-provisioning.ts](../../web/e2e/renders/ci-provisioning.ts) | ui-layout, answered in the browser; no choice enters the render database |

## RS-19: a project's provisioning pipeline (R-CI-041)

R-CI-041, Q-CI-141 to Q-CI-143, Q-UI-2088 and Q-UI-2089. A project's choice is a mapping of the project's tier `project:<key>` whose
`options.provisioning` is exactly `{"projects": ["<key>"]}` (the check of `claims.checkTier` and of migration 00263). Its writer is the
project's Owner who saved it; the choice counts only while that person still is the Owner, asked at the exchange and at every request.

```mermaid
flowchart LR
    X["exchange, scope admin"] --> S["SelectFor: the project's choices,<br/>first-match among themselves (decisionGroup)"]
    S --> W{"writer_owns<br/>(CiExchange query)"}
    W -- no --> R["refused: scope_not_granted"]
    W -- yes --> T["token: Frozen mapping with<br/>Tier project:key, Writer, Provisioning"]
    T --> Q["request on the project"]
    Q --> O{"ciProvisionedRole:<br/>writer still Owner?"}
    O -- yes --> A["RoleOn = Owner;<br/>operations with x-quader-ci: provisioning and a projectRole"]
    O -- no --> N["RoleOn = none: 404 as for a non-member"]
```

| File | Responsibility |
|---|---|
| [internal/ci/claims/grants.go](../../internal/ci/claims/grants.go) | `checkTier`: a project's tier holds `Provisioning` only as its own key, never `all` and never with a triggering user |
| [internal/ci/types.go](../../internal/ci/types.go) | `Mapping.Choice`, `Mapping.ProjectChoice` |
| [internal/ci/mappings_provisioning_project.go](../../internal/ci/mappings_provisioning_project.go) | `ListProvisioningIn` (with `Writer`, whether that person still owns the project), `GetProvisioningIn`, `PutProvisioningIn`, `DeleteProvisioningIn` |
| [internal/ci/mappings_read.go](../../internal/ci/mappings_read.go) | `ListIn` leaves the project's choices out; the mapping routes do not address a choice |
| [internal/ci/select.go](../../internal/ci/select.go) | `decisionGroup` (the project's choices decide among themselves), `withoutProjectChoices` (dropped where an installation choice contributes, Q-CI-142) |
| [internal/ci/exchange_tx.go](../../internal/ci/exchange_tx.go) | `withOwnedChoices`: a choice whose writer is no longer the Owner contributes nothing, and an exchange left with none answers `scope_not_granted` |
| [internal/authz/provisioning.go](../../internal/authz/provisioning.go), [project.go](../../internal/authz/project.go) | `ciProvisionedRole`, `ciProvisionedProjects`, `writerOwns` (the writer's role from the index at every request); `RoleOn` and `MembershipsOn` of a CI subject |
| [internal/api/v1/ci_project_provisioning_api.go](../../internal/api/v1/ci_project_provisioning_api.go) | the four routes; the `PUT` only by the project's Owner (`requireOwner`, 403 for an administrator too, Q-CI-141) |
| [internal/ci/mappings_snippet.go](../../internal/ci/mappings_snippet.go) | the snippet of a project's choice (`tier=provisioning`) and of a delegated mapping (`tier=delegation:<id>`, R-CI-027) |
| [00263_ci_project_provisioning.sql](../../internal/meta/postgres/migrations/00263_ci_project_provisioning.sql) | the check `ci_mappings_provisioning_options` admits the project's own key in a project's tier |
| [project-provisioning-list.ts](../../web/src/app/features/ci/project-provisioning-list.ts) | the section **Pipelines that administer the project** of the project's CI page (Q-UI-2088) |
| [provisioning-dialog.ts](../../web/src/app/features/ci/provisioning-dialog.ts) | `data.project`: the line of what the pipeline administers instead of the fieldset (Q-UI-2089), the project's issuers and repositories |

What the operations rely on: an operation a project's choice reaches declares `x-quader-ci: provisioning` and a `projectRole`; an
operation that declares only a capability (deleting the project, its visibility, its storage quota, a limit's maximum) stays closed to
it (Q-CI-143).

| Test | Tier, time, data |
|---|---|
| `TestR_CI_041_AProjectsChoiceAdministersItsProjectAlone` ([provisioning_test.go](../../internal/ci/claims/provisioning_test.go)) | unit, under 10 ms; condition literals |
| `TestR_CI_041_AProjectsChoiceIsSelectedBesideItsMappings`, `TestR_CI_041_AChoiceWhoseWriterIsNoOwnerContributesNothing` ([project_provisioning_test.go](../../internal/ci/project_provisioning_test.go)) | unit, under 10 ms; mappings in memory |
| `TestR_CI_041_AProjectsChoiceActsWithItsWritersOwnerRole` ([provisioning_test.go](../../internal/authz/provisioning_test.go)) | unit, under 10 ms; the CI fixture's index |
| `TestR_CI_041_AnOwnersChoiceAdministersTheProjectWhileTheOwnerIsOne` ([project_provisioning_test.go](../../test/integration/ci/project_provisioning_test.go)) | integration, area `ci`, about 3 s; two empty projects, three users, ID tokens of `test/oidcstub`, no artifact |
| `R-CI-041 …` of [project-provisioning.spec.ts](../../web/src/app/features/ci/project-provisioning.spec.ts) and the snippet tests of [ci-api.spec.ts](../../web/src/app/api/ci-api.spec.ts), [ci-delegation-screens.spec.ts](../../web/src/app/features/ci/ci-delegation-screens.spec.ts) | component, under 1 s together; the fakes |
| the render `project-ci-provisioning` (the section, its rows, the job, the dialog, the pick) of [ci-provisioning.ts](../../web/e2e/renders/ci-provisioning.ts) | ui-layout, answered in the browser; no choice enters the render database |
