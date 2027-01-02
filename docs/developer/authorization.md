# Authorization

Status: implemented in M1 (WP1.3): the decision engine, the compiled grant index with its invalidation, the policy and
role-binding store, the token-scope ceiling, the epochs of `Quader-Authz-Min-Epoch` and the decision audit, and the
management operations over them (policies, role bindings, the checks of the caller; [below](#management-operations)). M2
adds the populate check and `MemberUsable` ([below](#the-populate-check-and-memberusable)) and package ownership: the check
and the claim in a writer's commit transaction, the owner operations of R-AUTHZ-019 with their HTTP operations, the
deletion hook ([below](#package-ownership)). The callers are the remote engine's populate check, through
[formathost/remote.go](../../internal/formathost/remote.go), the virtual engine's `MemberUsableOn` ([virtual/engine.go](../../internal/virtual/engine.go)),
and the format writers' ownership check in their commit ([formathost/writer.go](../../internal/formathost/writer.go)). Phase 5a adds
projects ([below](#projects)), phase 5 the CI inline grants and the CI project owner
([ci.go](../../internal/authz/ci.go), [ownership_ci.go](../../internal/authz/ownership_ci.go)); #113 the effective read of R-AUTHZ-024
([below](#the-effective-read)) and its decision explanation ([below](#the-decision-explanation)); the delegated managers of a project's
policies (R-AUTHZ-025, [below](#delegated-managers)).

The specification is [authorization.md](../spec/authorization.md); this page says where each rule lives in the code. The
security view is [permissions.md](../security/permissions.md).

## What has to be in your head first

- **Deny by default, allow-only.** A grant adds rights, nothing removes them except the exclude patterns of the same
  resource set, the token scope and the endpoint ceiling. No action implies another (R-AUTHZ-001).
- **Two entry points decide, nothing else does.** `Decide` (`DecideOn` in a request) for a repository action on a
  coordinate, and `Require` (`RequireOn`) for a capability of a management operation. All are methods of `*authz.Engine`.
- **A request takes its index once.** `authz.Decider` is the per-request contract: `Begin` returns the index, every other
  question has an `…On` form that is answered on it (`DecideOn`, `ReadableOn`, `ExposedOn`, `PathsAllowedOn`, `RequireOn`,
  `HoldsOn`, `CheckOn`, `MayPopulateOn`, `PopulateOn`, `MemberUsableOn`), `Know` advances it when the request learns a
  repository key (Q-AUTHZ-159). The edge holds the index with the subject in `edge.Access`. `Authorizer` (`Decide`,
  `Readable`, `Require`) is the same questions with a fresh index per call, for a job or a command.
- **The subject carries the endpoint.** `Subject.Endpoint` selects the exposure ceiling of every decision, whatever the
  context; only `internal/authz` and `internal/api/edge` build a `Subject` (Q-EP-20).
- **A format's name rule comes from the catalog.** Names and patterns of grants, token scopes and exposure rules are folded
  with the `catalog.Names` of the repository's format; nothing in this package names a format (`Options.Formats`,
  `ServiceOptions.Formats`, `NewExposureCeiling(modes, reg)`; nil is `catalog.Default()`).
- **Decisions read memory only.** The engine evaluates a compiled, immutable `Index` held in an atomic pointer. It never
  queries PostgreSQL or Valkey while deciding (R-AUTHZ-015).
- **PostgreSQL decides, Valkey accelerates.** The index follows the change areas `authz` and `repo_config` through
  `cluster.Changes`; a Valkey message only starts a check earlier. Everything here works with Valkey stopped.
- **The answer is made before the lookup.** A refused read is `DenyHidden` (404), identical to a missing resource, because
  authorization runs before any existence check (R-AUTHZ-016).
- **Populating is a question of its own.** Bringing new content into a remote cache needs `read` plus the repository's
  `cacheFillAction`, never through the session cookie and never on an endpoint with `cache_fill: false`; the subject carries
  that endpoint setting (`Subject.CacheFill`, Q-AUTHZ-153).
- **Ownership is decided where the rows are.** `DecideOn` decides the actions in memory; whether the subject may change a
  package name, and whether its publish claims it, is decided by `Ownership.CheckTx`/`ClaimTx` in the writer's commit
  transaction, on the claim row read `FOR UPDATE` (R-AUTHZ-018, Q-AUTHZ-154).

## Pages and files

| File | Responsibility |
|---|---|
| [authz.go](../../internal/authz/authz.go) | The contract: `Decider`, `Authorizer`, `Prober`, `Subject` (with `Endpoint`, the endpoint's `CacheFill` and the `*scope.Scope` ceiling), `Coordinate`, `Decision`, `Outcome`, `Action`, `Capability`; `RequestKind` is the catalog's |
| [decide.go](../../internal/authz/decide.go) | `Decide`, `Begin`/`Know`/`DecideOn`, `Require`/`RequireOn`, `Holds`/`HoldsOn`, `Readable`/`ReadableOn`, `Check`/`CheckOn`, `Effective`; the evaluation of R-AUTHZ-015; token scope as a ceiling; the pattern cache for scopes, which keeps no text that does not parse (Q-AUTHZ-467) |
| [engine.go](../../internal/authz/engine.go) | `Engine`, `Options`: the index lifecycle, the build loop, the watcher, the `cluster.Listener`, the coalesced epoch read |
| [wait.go](../../internal/authz/wait.go) | `forRequest`: confirmation, the stale wait, `Quader-Authz-Min-Epoch` |
| [index.go](../../internal/authz/index.go) | `Index`, `Label`, `Snapshot`, `BuildIndex` (a pure function), the principal set of a request |
| [source.go](../../internal/authz/source.go) | `Source` and its PostgreSQL implementation: the `REPEATABLE READ READ ONLY` build and the epoch read |
| [roles.go](../../internal/authz/roles.go) | The five system roles and the capability table of R-AUTHZ-010, `content:metadata-read` of the auditor (Q-AUTHZ-172) included, and `vulnerabilities:triage` of `admin`, `auditor` and `security-admin` (R-VULN-013, Q-VULN-27) |
| [action.go](../../internal/authz/action.go), [ref.go](../../internal/authz/ref.go) | Action sets and presets; principal references and the IDs of the built-in principals |
| [pattern.go](../../internal/authz/pattern.go), [selector.go](../../internal/authz/selector.go) | The limits, the folding of names and patterns with the format's catalog rule (`fold`, `namesIn`) and the include and exclude semantics of R-AUTHZ-005 on top of `repository.CompilePattern`, the one compiler of the syntax (Q-AUTHZ-25); a package dimension with a name rule and any pattern fails a coordinate without a package (`globSet.match`, Q-AUTHZ-160); a path dimension with any pattern fails a non-repository coordinate without a path (`globSet.matchPath`, Q-AUTHZ-250), and is compared in lower case, pattern and path, for a format with lower-case paths (`caseFold`, `pathFoldIn`, Q-AUTHZ-254); repository selectors (R-AUTHZ-004) |
| [package_path.go](../../internal/authz/package_path.go) | The path of a question about a package as a whole: `atPackage` completes a coordinate that names a package and no path with the package document's path from `catalog.Entry.DocumentPath`; `ReadScope.MayRead`, the ownership checks and operations and `CheckOn` use it, a format's target never (Q-AUTHZ-250); `ExposureView` and check-exposure take the same path from `documentPathIn` (Q-AUTHZ-251). A question about one version takes the same path: a version is decided as its package (Q-AUTHZ-255) |
| [path_inpackage.go](../../internal/authz/path_inpackage.go) | The refusal of a path pattern inside a package (Q-AUTHZ-255): `inPackageIn` asks `catalog.Entry.InPackage` of a format, `inPackagePathFields` refuses a policy's pattern for the repositories it covers, and the exposure rule's validation refuses it for its repository |
| [path_nopackage.go](../../internal/authz/path_nopackage.go) | The refusal of a path pattern that restricts on a repository whose packages have no path (Q-AUTHZ-343): `noPackagePaths` reads `catalog.Facts.NoPackageDocument`, `restrictingPaths` lists every exclude and every include of a list without `**`, `noPackagePathFields` refuses a policy's patterns, and the exposure rule's validation refuses it for its repository; `compileSet` lets an include of `**` admit a coordinate without a path |
| [path_patterns.go](../../internal/authz/path_patterns.go) | `PathPatternProblems`: the path patterns of a token scope's element or a CI inline grant that cannot work on a repository its selectors cover, by the rules of the two files above and the letter case over a format with lower-case paths (Q-AUTHZ-253), counting only what one of the given readers may read (`readableByAny`, Q-AUTHZ-466); the policy validation decides the same from the repositories it covers (`upperCasePathFields` in validate.go for the letter case) |
| [paths.go](../../internal/authz/paths.go) | `PathsAllowed`/`PathsAllowedOn`, the listing form of `Decide`, with the `Classifier` that gives each path the package and version of its format (R-EP-014) |
| [project.go](../../internal/authz/project.go) (`RepositoryID`) | `Index.RepositoryID` and `Engine.RepositoryIDOn`: the ID the index holds under a name, which the delete job compares with its own repository's (Q-STOR-191) |
| [jobsubject.go](../../internal/authz/jobsubject.go) | `JobSubject` (who asked, the credential, the endpoint: what a job stores, no grant), `JobSubjectOf`, `Standing` (the groups, scope, CI bundle and technical token read for a batch) and `JobSubject.Subject`, the one place a job's subject is built (R-EP-013, Q-AUTHZ-260) |
| [errors.go](../../internal/authz/errors.go) | `Decision.Err` (the table of R-AUTHZ-016), `NotFound`, `ParseMinEpoch`, the reason codes |
| [ceiling.go](../../internal/authz/ceiling.go), [exposure.go](../../internal/authz/exposure.go), [exposure_service.go](../../internal/authz/exposure_service.go), [exposure_repository.go](../../internal/authz/exposure_repository.go) | `Ceiling` (evaluated on the request's index, for the endpoint of the subject); the endpoint exposure of R-EP-013 compiled into the index (`ExposureCeiling`) and its rule service; `RepositoryExposure`, one repository's rules decided by the same functions without an index, for the format contract's kit (Q-ARCH-1359); see [endpoints.md](endpoints.md#exposure-r-ep-012-to-r-ep-014) |
| [validate.go](../../internal/authz/validate.go), [store.go](../../internal/authz/store.go), [bindings.go](../../internal/authz/bindings.go), [policy.go](../../internal/authz/policy.go) | `Service`: validate, create (`CreateIn` on the caller's transaction), update, delete and read policies; bind and unbind roles |
| [declared.go](../../internal/authz/declared.go) | `Service.ApplyDeclared`: the role bindings of `authz.role_bindings`, which `quader migrate` applies ([below](#role-bindings-from-the-configuration)); `SourceAPI`, `SourceConfiguration`, `ConfigurationActor`, `ErrDeclared` |
| [policy_list.go](../../internal/authz/policy_list.go) | The filters of the policy list (`principal`, `expandGroups`, `repository`, `project`) and the warnings of a page |
| [project.go](../../internal/authz/project.go), [project_role.go](../../internal/authz/project_role.go) | `ProjectRole` and its actions, `Membership`; the role of a subject in one project (`roleOf`, `Index.isMember`), the list of its roles for `MembershipsOn` (`projectRoles`, `subjectRoles`), `MembershipsOn`, `RoleOn`, `OwnsOn`, `ProjectWideOn` (the role's actions on every repository of the project where no token scope narrows them, Q-CI-98), `Index.ProjectOf` ([Projects](#projects)) |
| [settings.go](../../internal/authz/settings.go) | `SettingsHook`, the `repository.Hooks` that records `authz.settings.changed` in the transaction of a repository update (R-AUTHZ-031) |
| [populate.go](../../internal/authz/populate.go) | The populate check of R-AUTHZ-008 (`MayPopulateOn`, `PopulateOn`) and `MemberUsableOn` of R-AUTHZ-015 |
| [reach.go](../../internal/authz/reach.go) | `Reacher` and `Engine.ReachOn`: the read shape of a repository for a Bastion, full, partial or none with the refusal a read gets ([Read shapes](#read-shapes)) |
| [reach_package.go](../../internal/authz/reach_package.go) | `PackageReacher` and `Engine.PackageReachOn`: the read shape of packages of one repository for a Bastion, full or partial ([Read shapes](#read-shapes), R-BAS-080) |
| [ownership.go](../../internal/authz/ownership.go) | Package ownership: `Ownership` with `CheckTx`, `ClaimTx`, `EnforceTx` for writers, `PrecheckWrite` (the same rule read-only, in a transaction of its own, for a writer that decides before it reads a body; Q-ARCH-226), the owner operations `Owners`, `AddOwner`, `RemoveOwner`, `OwnedBy` (`changeAllowed`: an owner, `manage` or `content:bypass`; an owner's token whose scope does not inherit passes the owner path only where `scopeReachesName` finds `manage` on the name in the scope, Q-AUTHZ-240), and `OwnershipHook` for the repository deletion |
| [holders.go](../../internal/authz/holders.go), [effective.go](../../internal/authz/effective.go), [authz_effective.sql](../../internal/meta/postgres/queries/authz_effective.sql) | The effective read of R-AUTHZ-024 ([below](#the-effective-read)): `Engine.HoldersOn` lists the holders of a coordinate or a namespace on the index, `Ownership.Effective` adds the gate, the ownership rows, the reservation, the CI mappings' inline grants, the principals' rows and the publish verdict |
| [explain.go](../../internal/authz/explain.go), [explain_service.go](../../internal/authz/explain_service.go), [explain_subject.go](../../internal/auth/explain_subject.go) | The decision explanation of R-AUTHZ-024 ([below](#the-decision-explanation)): the trace the evaluation records (`evalState.trace`), `Engine.traceActions` and `traceMissing`, and `Ownership.Explain` with the gate, the subject of another principal or a token (resolved by `auth.ExplainResolver`), the ownership step and the names |
| [ownership.sql](../../internal/meta/postgres/queries/ownership.sql) | The statements of ownership: the locked read of a claim, the claim (`INSERT … ON CONFLICT DO NOTHING`), owners, release, the deletion of a domain, the list by owner |
| [audit.go](../../internal/authz/audit.go), [events_authz.go](../../internal/audit/events_authz.go) | The decision audit, the event registry entries |
| [metrics.go](../../internal/authz/metrics.go) | The `quader_authz_*` families |
| [authz.sql](../../internal/meta/postgres/queries/authz.sql) | Every statement (sqlc); identifiers travel as text, instants as microseconds |
| [wire_authz.go](../../internal/app/wire_authz.go), [access.go](../../internal/app/access.go) | The composition root: the engine at step 8, the header wrapper, the dev-profile bridge |
| [wire_ownership.go](../../internal/app/wire_ownership.go) | The ownership service for the API (through `authzServices`) and the ownership hook in the repository hook list |
| [authorize.go](../../internal/api/v1/authorize.go), [access.go](../../internal/api/v1/access.go), [subject.go](../../internal/api/v1/subject.go) | The declaration forms of `x-quader-permission` and the step that begins the request's index for them; `NewAccess` over the `Decider` and `requestHolder` for a handler that decides; the conversion `Principal` to `Subject` |
| [authz_api.go](../../internal/api/v1/authz_api.go) | The handlers of the permission operations, thin over `Service` and `Engine` |
| [ownership_api.go](../../internal/api/v1/ownership_api.go) | The handlers of the ownership operations, thin over `Ownership` on the request's holder |
| [effective_api.go](../../internal/api/v1/effective_api.go) | `GET /authz/effective`: the parameters (at most one of `package`, `path`, `namespace`; a path completed to its package with `checkedPath`), then `Ownership.Effective` on the request's holder |
| [authz_explain_api.go](../../internal/api/v1/authz_explain_api.go) | `POST /authz/explain`: the question (at most one of `principal` and `token`, of `package` and `path`; a path completed to its package with `checkedPath`), then `Ownership.Explain` on the request's holder with `AuthzServices.Explain` |

## The model

```text
Subject (who, groups, credential scope, MinEpoch)  +  Coordinate (repository, package/path, kind, actions, endpoint)
        │                                                  │
        └────────────── Engine.Decide ─────────────────────┘
                              │ forRequest: confirmed index of at least MinEpoch, else wait / 503 / 412
                              ▼
   anonymous gate ► endpoint ceiling (every action, addressed repository) ► repository lookup ►
        virtual gate ► per action: content:bypass ► grants (principal set × index) ∩ token scope  ──► Decision
```

- **Principal set** (`Index.principalIDs`): a user or local administrator subject is its own ID, its groups and the built-in
  `authenticated`; a service account its own ID and groups, never `authenticated`; a CI subject the IDs of its mapping
  references (looked up by the names the index saw in policy entries) and no `authenticated`; anonymous only the built-in
  `anonymous`. Groups come from `Subject.Groups`, resolved by the authentication stage at request time; tokens carry none.
- **Coordinate.** A coordinate with neither package nor path is repository-level and matches every grant that covers the
  repository; callers must pass the path or the package of an item whenever there is one, otherwise a restricted grant
  would match. A path without a package that the format declares in `catalog.Exposure.RepositoryPaths` (Go's relayed
  `supported`, `latest` and tiles) matches as repository-level too: `resourceSet.matchesIn` asks `repoInfo.ofRepository`,
  bound from the catalog when the index is built, and is the one place a policy's grant, a token scope and a CI mapping's grant
  match, so the decision, the holders and the populate check agree (Q-AUTHZ-460).
- **Outcomes** map one to one to the rows of R-AUTHZ-016: `Allow`, `DenyUnauthenticated` (401), `DenyHidden` (404),
  `DenyVisible` (403), `DenyStale` (503 `authz_stale`), `DenyEpochUnknown` (412 `authz_epoch_unknown`). `Decision.Err()`
  returns the `*errs.Error`; `Decision.Reason` carries the code of R-AUTHZ-029 (`deny.no-grant`, `deny.scope`,
  `deny.virtual-gate`, `deny.anonymous-partial-virtual`, `deny.unlisted`, `deny.exposure`, `deny.endpoint_read_only`, `deny.stale`,
  `deny.capability`, `deny.unauthenticated`, `deny.populate`, `deny.ownership`, `deny.triggering-user`, `allow.grant`, `allow.role`).
  `deny.triggering-user` is a CI token's: a contribution gives the action, and every one that does is bound to a triggering user
  whose own decision refuses it (`ciGrantedBy` in [ci.go](../../internal/authz/ci.go), R-CI-024; the CI federation page's
  [use time](ci-federation.md#derived-grants-r-ci-024-package-p3-use-time-and-the-api)).
  `Decision.Err()` answers `deny.populate` with 403 `populate_not_permitted` and `deny.ownership` with 403
  `package_owned_by_other_owner`, which names only the coordinate the caller sent.
- **Which refusal is which** (`Engine.refusal`): endpoint-read-only is 403; exposure is 404 for every subject; `deny.unlisted`
  (a level reader's listing of an unlisted repository, `unlistedReads`) is 404 for every subject; an anonymous
  subject is otherwise always 401 (reads and writes alike); a read-type request (kinds `artifact`, `metadata`, `search`, or a request
  that asks for nothing but `read`) refused on `read` is 404 unless hiding is off for the repository; everything else is 403
  naming the first refused action. A refused write is 403 whether or not the target exists.
- **Hidden equals missing.** `authz.NotFound()` is the one error for both. Code that answers a missing resource on the same
  route builds its answer from it, so the bytes are identical by construction.
- **System roles and capabilities.** Roles come from `authz_role_binding` rows of the subject and its groups; the
  local administrator kind holds `admin` without a row. A session exercises every role of its user. A token exercises all roles
  only with `admin: true` and only if the subject holds `admin` at use time; otherwise its capabilities are the `system`
  items that one of the subject's roles grants, and `content:bypass` is never a system item. `content:bypass` makes
  `Decide` allow every action except where the ceiling refuses. `content:metadata-read` (the auditor's, Q-AUTHZ-172) makes
  `allowedAction` allow `read` on a coordinate of kind `metadata` or `search` (`metadataKind`) when the token scope admits it,
  before the grants; an artifact, a write and a coordinate without a kind fall through to the grants. A format's host asks a read as an
  artifact when the target's path is content by `Classify`, whatever the route's kind (`formats.DecisionKind`, Q-ARCH-140600). The gate of a virtual
  repository is decided with the request's kind for the same reason. `evalState.metadata` carries the capability; the read
  scope of a listing (`readShape` in [visible.go](../../internal/authz/visible.go)) treats it like `content:bypass` for
  listing, and `MayRead` decides its rows as metadata reads. `nestedGateShut` is the one question a single read
  (`nestedGateRefuses`) and a read scope (its shape and its compiled rows) ask about the gates of nested virtual repositories
  (Q-AUTHZ-25210).
- **Token scope** (`scopeAdmits`): `inherit` admits everything; otherwise an element must match the repository selectors
  (key, key pattern, class, format filter), the package and path patterns, and list the action. A malformed element admits
  nothing. A scope never grants: `granted` is evaluated first, so `deny.scope` is reported only when a grant exists.
- **Virtual repositories** (R-AUTHZ-009, as far as `Decide` is concerned): `read` on the virtual repository is the gate
  (refusal: `deny.virtual-gate`); anonymous callers pass only if anonymous reads the repository and every member,
  recursively; a request for a content-changing action is decided on the deploy target; grants other than `read` and
  `manage` on a virtual repository are masked away when the index is built. The member checks of resolution are
  `MemberUsableOn` ([below](#the-populate-check-and-memberusable)), which the virtual resolver asks per member.

## The grant index

`BuildIndex(snapshot)` turns the rows of one snapshot into:

- `repos`: the active repositories by key with class, format, the levels of its artifacts and wiki (`artifacts`, `wiki`, [visibility.go](../../internal/authz/visibility.go)), `hideExistence`, virtual members and
  deploy target (the rows of `virtual_members` and `virtual_deploy_targets`, read in the same snapshot as
  `Snapshot.VirtualMembers` and `DeployTargets`; a member is named by its own project, `upstream/<key>` for a member of the built-in
  project, a deploy target by the virtual repository's; the remaining settings are decoded from the `config` document by
  `parseRepoConfig`; [virtual.md](virtual.md));
- `grants[repositoryID][principalID]`: the compiled grants (actions, package and path matchers, policy name). Selectors are
  expanded against the repository list; `NuGet` repositories compile their package patterns case-folded;
- `bindings[principalID]`: the system roles; `ci[name]`: the principal IDs of CI mappings named by entries.

Nothing in it is a decision or a token. A policy whose selector or pattern does not compile is skipped and logged; skipping
only removes rights.

### Build, label and install

`Source.Snapshot` runs one `REPEATABLE READ READ ONLY` transaction on the request pool: `SET TRANSACTION ISOLATION LEVEL`
is issued before the first query, then one `q.Pipeline` sets the statement timeout (`authz.cache.max_staleness`,
`AuthzBuildStatementTimeout`), reads `epoch` and `changed_at` of `authz` and `repo_config` and then every input. A build is
four round trips (`BEGIN`, the isolation level, the pipeline, `COMMIT`) whatever the number of its inputs; a new input is
one more statement in the pipeline, never one more round trip. The result is labelled with those four values (`Label`); two labels
are equal only if the instants are equal too, which is how a reused epoch after a failover that lost commits is told apart.

`Engine.install` swaps the index in atomically if its epochs are not lower than the installed index's, or if a flush is
pending (then whatever its epochs). A discarded build is counted (`quader_authz_index_builds_discarded_total`).

### What triggers a build

| Trigger | Where | Notes |
|---|---|---|
| `startup` | `Engine.Start` | A failing first build stops the start: a replica never serves without an index |
| `poll` | `watchLoop` (every 50 ms) | The watcher compares `Changes.AreaState` with the label (memory only). The build is skipped when the index already matches the applied state |
| `message` | `hintLoop` | `ApplyChange` (from the poll, a Valkey message or this replica's own commit) only raises a hint; the hint loop reads the epochs from the database through the coalesced reader and requests a build if they differ from the label, so a forged or duplicated message costs at most one indexed query per 50 ms. The build is skipped only when the index label equals the epochs the hint read, never because the applied state matches: a replica's own commit is applied by the poll later, and a `poll` build would keep the old grants until then (`TestR_AUTHZ_028_OwnWriteIsInForceWithoutWaitingForThePoll`) |
| `flush` | `FlushArea` | The change log found a gap, an unknown payload version or an epoch that went backwards; the next build is installed whatever its epochs |
| `safety` | `watchLoop` | A full rebuild after `authz.cache.safety_ttl`, jittered by 10 percent |
| `min_epoch` | `waitForEpoch` | A request needs an epoch the installed index lacks |

Pending triggers coalesce by strength (`triggerRank`): a flush beats a message, a message beats a poll.

Builds are coalesced (`requestBuild`: one runs, one waits) and a failed build retries with a backoff of at most 2 s.

### Confirmation and staleness

An index is *confirmed* if its own build started less than `authz.cache.max_staleness` ago, or if the last change-log poll
started less than that ago and the poll's applied epochs equal the label (`Engine.confirmed`). A request that finds the
index unconfirmed waits on the installed-channel and a 10 ms ticker until it is, holding no database connection, for at
most the request's own deadline or `database.retry.max_elapsed`, then answers `DenyStale` (503 with `Retry-After`).
Staleness grows when the poll cannot reach PostgreSQL or a needed build fails; it never grows because Valkey is unavailable.
The staleness waits do not themselves trigger a build, by design: a blocked poll must show up as `authz_stale`.

### `Quader-Authz-Min-Epoch`

The composition root reads the header after authentication (`app.withMinEpoch`) into `Principal.MinEpoch`; `edge.SubjectFrom`
copies it to `Subject.MinEpoch`. `forRequest` ignores it for an anonymous subject. If the installed index has that epoch,
nothing happens (`current`). Otherwise `epochReader.read` returns the epochs from a read that *started after the request
arrived*; concurrent callers share one read and reads start at most every 50 ms per replica. An epoch the database has not
reached answers 412 at once (`unknown`); otherwise the request asks for a `min_epoch` build and waits until the installed
index has the epoch (`waited`) or the budget ends (`timeout`, 503).

The writes return their epoch: `afterEpoch` registers a `meta.Tx.Before` hook after the `Changes.Notify` call, so it runs
after the change log bumped the area's row in the same transaction (the row is locked until commit, so the value is the
transaction's own) and reads it for `Quader-Authz-Epoch`; the audit event of the write is recorded in the same hook, so it
carries the epoch.

### Pinning an index to a request

Before it takes the index, `Decide` (and `Begin(ctx, sub, keys...)` for the keys it is given) looks the repository of the
request up (`Engine.know`): a key the index lacks is looked up in the repository snapshot (which asks PostgreSQL and runs the
change-log poll) and, when the repository exists, the index is caught up to the database's epochs (`CatchUp`), so a repository
created through another replica is usable at once (R-API-052). The result of the lookup is not used, which keeps authorization
before existence (R-AUTHZ-016). `Options.Repositories` is the reader; the files service and the repository API do not repeat it.

`Decide` takes the installed index at the moment of the call. A request that decides several coordinates calls `Begin` once
and `DecideOn(idx, …)` per coordinate, so that all of them see one index (R-AUTHZ-015 `index.ForRequest`); a repository key
the request learns afterwards goes through `Engine.Know(ctx, idx, sub, key)`, which returns the index to decide on from then
on (the same one when it holds the key). `edge.Access` ([access.go](../../internal/api/edge/access.go)) keeps the subject, the
index and the decider of a request, travels in the request context (`WithAccess`, `AccessFrom`, `Resolve`) and moves its
index only forward. Losing the holder costs a second index, never a ceiling, because the ceiling is in the subject.

`Access.Manages` is the question, `Decide` the decision (Q-AUTHZ-52950). A read that shows a manager more asks `Manages`; `Sees` and
`Hides` ask the same way whether the repository is readable. None of them records or counts. An act asks every right that admits it by
questions and calls `Decide` last, so that a refusal leaves one event with the right it needed; in `internal/api/v1` that is
`mustManage`. The files service asks by `Caller.quietly`. `CheckDecisionsAreNoQuestions`
([heldquestions.go](../../internal/archtest/heldquestions.go)) refuses `Decide(…).Allowed()` and `Decide(…).Outcome` in
`internal/api/v1` and `internal/files`; a decision kept in a variable or handed to a function is the reviewer's to see.

The index also answers what it knows, for a reader that decides on it: `Index.Repositories()` lists every active repository with
its class and format, sorted by name, and `Index.Levels` the levels of one. The search field's suggestions match the repositories of
the request's index in memory and decide them on the same index (`suggestRepositories` in
[search_api.go](../../internal/api/v1/search_api.go), R-API-064, Q-API-273): a repository the index does not know cannot be decided
readable anyway, so the suggestions need no statement for it, and one created through another replica is suggested within the
propagation bound of R-API-052.

## Policies, role bindings and the checks for the caller

`Service` is the domain API behind the operations of wave 2. Its functions return what a handler needs and add no HTTP:

| Function | Result |
|---|---|
| `Validate(ctx, input)` | `Report{Errors, Warnings, Covers}` for `POST /authz/validate-policy` |
| `Create`, `Update(…, expectedVersion, …)`, `Delete(…, expectedVersion)` | the policy and the epoch of the write; `authz.AnyVersion` is `If-Match: *`; the handler answers 428 for a missing `If-Match` |
| `Get`, `List` | a policy with its warnings; every policy sorted by name (cursor paging is the handler's) |
| `BindRole`, `UnbindRole`, `ListBindings` | `Bound`: the stored binding, read in the transaction of the write, and `Created` (201 or 200; an existing binding keeps its source, Q-AUTHZ-171); the epoch; 409 `auto_join_admin_conflict` (the group row is locked first, as `UpdateGroup` locks it), 409 `role_binding_managed_by_configuration` (the delete removes only `source = 'api'`, then `AuthzBindingSource` tells 409 from 404), 404; `Binding.Source` |
| `ApplyDeclared(ctx, declared, groups)` | `DeclaredOutcome` (bound, taken over, unbound, groups created); an error wrapping `ErrDeclared` that names every refused entry |
| `Engine.Check`, `Engine.Effective` | `POST /authz/check` (up to 100 checks, one index) and `GET /authz/me` |

Validation answers 422 with the code of the **first** problem and every problem as a field error with a JSON pointer:

| Code | Rule |
|---|---|
| `unknown` (an action, a principal, a repository, a format), `pattern`, `duplicate` | R-AUTHZ-021, R-AUTHZ-004, R-AUTHZ-005 |
| `anonymous_write_action`, `anonymous_dynamic_selector` | R-AUTHZ-003 |
| `authenticated_write_action` | R-AUTHZ-030 |
| `principal_not_allowed` (top-level 422) | a policy entry, a role binding or an owner record that names `bastion:<name>`: `ParseRef` parses the kind and each write path refuses it with `principal.BastionNotAllowed`; the filters answer an empty list (R-BAS-004, Q-BAS-60) |
| `action_not_allowed` | a CI mapping never holds `manage` (R-AUTHZ-014) |
| `action_not_allowed` | a key selector of a virtual repository accepts `read` and `manage` only |
| `not_for_kind` | a policy whose every selector names only virtual repositories takes no package or path pattern (`virtualPatternFields`, Q-AUTHZ-452); `Validate` reports `VirtualOnly` also while the policy has problems, from the partial resolution `resolve` returns with them |
| `role_not_allowed`, `not_one_of` | R-AUTHZ-010 |

Warnings (`path_patterns_on_package_format`, `selector_matches_nothing`, `anonymous_populates_remote`, and
`package_patterns_hide_index`, R-AUTHZ-045) are computed from the repository list and returned with `Create`, `Update`, `Get` and
`Validate`. `package_patterns_hide_index` is one rule for three writers, `hidesIndex` in
[index_warning.go](../../internal/authz/index_warning.go):

| Writer | Asks | Covered repositories |
|---|---|---|
| A policy | `policyHidesIndex` in `warningsFor` | the validation's repository list |
| A token scope's element | `Engine.HidesIndexFor` from `scopeWarnings` ([tokens_api.go](../../internal/api/v1/tokens_api.go)), on create and rotate and in `validateTokenScope`, which the token form asks while the scope is filled in, with the owner from `tokenOwner` | the replica's index, instance context, only what the owner may read (`ReadableOn`, Q-AUTHZ-461) |
| A CI mapping's inline grant | `Engine.HidesIndexFor` from `savedMappingOut` ([ci_mappings_api.go](../../internal/api/v1/ci_mappings_api.go)), with the saver | the replica's index, the mapping's project, only what the saver may read (`ReadableOn`, Q-AUTHZ-461) |

The refusal of a path pattern in a token scope (`refusePathPatterns`) and a CI inline grant (`refuseInlinePaths`) asks
`Engine.PathPatternProblems` the same way, with the caller and the token's owner (`scopeReaders`, Q-AUTHZ-468) or the saver as readers.

Every write does, in one transaction: the row changes, `Changes.Notify("authz", …)` with a payload that names the type and
the ID of the object (never a grant), and the audit event. `authz.policy.updated`, `.deleted` and `authz.role.unbound` carry a
journal entry with the policy ID and name and the state before and after, identified by principal and repository IDs
(R-AUTHZ-031). The index is rebuilt from the tables; there is nothing incremental.

### Role bindings from the configuration

`authz.role_bindings` (R-AUTHZ-010, Q-AUTHZ-170, Q-AUTHZ-171) is applied by `quader migrate` only:

```text
cmd/quader migrate ──► postgres.Migrate ──► steps ──► audit policy ──► MigrateOptions.Declared(ctx, *MigrationSession)
                       (session connection,                            app.DeclaredState: change log, audit writer,
                        migration lock held)                           principal.Manager, authz.Service on that one connection
                                                                       └► Service.ApplyDeclared, one transaction
```

- `config.Authz.Validate` ([authz.go](../../internal/config/authz.go)) refuses at load an unknown role, an entry with no or
  several principals, `anonymous` and `authenticated`, an invalid name and a duplicate; `config.SystemRoles` is kept equal to
  `Roles()` by `TestR_AUTHZ_010_ConfigurationKnowsTheSystemRoles`.
- `ApplyDeclared` resolves every entry in the transaction (`IdentityPrincipalByName`), creates a missing group with
  `principal.Manager.CreateGroupTx` (origin `admin`, actor `system:configuration`), locks a declared group's row and refuses an
  auto-join group, and collects every problem before it fails. It then inserts a missing binding with source `configuration`
  (`AuthzInsertDeclaredBinding`), takes over a binding the API made (`AuthzAdoptBinding`), removes every configuration binding
  that is no longer declared, the last `admin` binding too (Q-AUTHZ-360), notifies `authz` once per changed binding and records
  `authz.role.bound` / `authz.role.unbound` (details `source`, and `previousSource` for a take-over) with the epoch of the
  transaction.
- [migrate_session.go](../../internal/meta/postgres/migrate_session.go): `MigrationSession` is the runner's connection as a
  `meta.Runner` (plus `Read` for the audit writer), so the step costs no connection beyond the Job's budget (R-HA-016) and
  runs under the migration lock, which serialises two migrators. Every run calls it, `nothingToDo` or not; nil skips it.
- The API: `UnbindRole` deletes with `AuthzDeleteAPIBinding`; `ListBindings` returns the source; `BindRole` is unchanged
  (`ON CONFLICT DO NOTHING` keeps the source).

## Declaring the permission of an operation

Every operation in `api/openapi.yaml` carries `x-quader-permission`. `parseRequirement` accepts exactly these forms, and
`LoadDocument` stops the start for anything else:

| Declaration | Enforced as |
|---|---|
| `public: true` | nobody is checked |
| `authenticated: true` [`publicSwitch: …`] | any authenticated caller |
| `permission: <capability>` | `Access.Require(ctx, capability)`; the name must be a capability of R-AUTHZ-010 |
| `permission: <capability>`, `project: path.projectKey`, `projectRole: owner \| maintainer \| reader` | the capability, or a member of the project the path names whose role is at least the declared one (`ProjectAccess.Owns` for `owner`, through a session or an `admin: true` token; `Memberships` for `maintainer`, the role in force of any credential, and the project's CI operations bound such a Maintainer by its own rights, `Server.ownRights`, Q-CI-98; `Memberships` for `reader`); a non-member gets `404`, a lower role `403` (`hideProject`). Without `project` (`GET /projects`) a member of any project, and the handler narrows to its projects ([projects.md](projects.md), Q-AUTHZ-207); `owner` without `project` an Owner of any project through a credential that may administer (the download limits' profiles, explanation, blocks and subjects), and the handler decides on the project the request names (Q-API-355) |
| the same with `delegatedManager: path.name \| any` | besides, a delegated manager of the project's policy the source names, or of any policy of the project (`Server.delegateAdmits`, asked after `projectRoleAdmits`: no audit event, `authz.Service.Manages` on the database). The handler tells a manager from a full writer (`policyDelegate`) and passes `authz.AsDelegate` ([below](#delegated-managers)) |
| `role: <role>` | `Access.Require(ctx, "role:<role>")`: the subject holds the role and its credential exercises roles |
| `action: deploy`, `repository: query.repository` [, `package: …`] [, `path: query.path`] | `ActionAccess.RequireAction` with a coordinate built from the request; sources are `query.<name>` and `path.<name>` |

A source the request lacks is the empty string and names no repository, so the request is refused before the handler. A
declaration with a `path` (the items operations) is decided on the coordinate the repository's format gives the path: the step
completes it with `files.Service.Classified` (package and version from the format's `Classify`) when the path is canonical, so a
path of an npm repository is decided on its package as the files service decides it (`Server.classified`, Q-AUTHZ-160).
Decisions that depend on the request body are the handler's, using the request's `edge.Access` (or `authz.Authorizer` in
a job). For a capability, a role or an action declaration the step takes the request's index before it checks the declaration
(`Server.begin`, `v1.Beginner`) and stores the holder in the context, so the check and every question of the handler are answered
on one index; a handler of a `public` or `authenticated` operation that decides begins the holder itself (`requestHolder`,
Q-API-158; [http-api.md](http-api.md) "One index per request").

The existing operations of M0 declare `settings:read` (formerly `system.read`).

## Projects

The contracts of the project family are in [projects.md](projects.md); this section says where the engine and the policy store
do their part (R-AUTHZ-026, Q-AUTHZ-206 to Q-AUTHZ-209, Q-AUTHZ-215, Q-AUTHZ-216). The security view is
[delegated-administration.md](../security/delegated-administration.md).

| What | Where |
|---|---|
| The inputs | `pgSource.Snapshot` reads `AuthzBuildProjects`, `AuthzBuildProjectMembers` (with the auto-join flag of a group) and, in `AuthzBuildEntries`, the entries of both entry tables in the one `REPEATABLE READ READ ONLY` transaction. `addProjects` keeps a project's members by principal ID and the index's `memberships` by principal; a row of another kind than user or group and an auto-join group are skipped and logged |
| The role in the decision | A decision reads the subject's role in the repository's project only (`evalState.roleIn`, `projectInfo.roleOf`: a map lookup per user and group ID, no allocation); `newEvalState` notes once whether the subject is a member of any project (`Index.isMember`), so a subject that is none skips the lookups. `ReadableOn` decides every key on one state (`evaluateWith`), like `readScope.MayRead`. Neither grows with the subject's memberships (`TestR_AUTHZ_015_ARoleDecisionDoesNotGrowWithTheMemberships`); only `MembershipsOn` walks them (`Index.projectRoles`, a list indexed by project once it is longer than `smallRoles`). `grantedBy` adds the source `role:<projectKey>:<role>` (`projectInfo.sources`, built once) when `roleActions` holds the action; the token scope applies after it as after a grant (`allowedAction`). `readShape` treats a role with `read` as an unrestricted read grant; `roleClaimers` names the member through which a role allowed `deploy` as the owner of a new name |
| The questions | `MembershipsOn`, `RoleOn`, `OwnsOn` ([project.go](../../internal/authz/project.go)) answer on the request's index with the role in force for the credential (`inForce`: an Owner through a token without `admin: true` is a Maintainer), for a token only in the projects its scope reaches (`scopeReachesProject`); `edge.Access.Memberships` and `Owns` call them. `Effective` fills `Me.Memberships` |
| Selectors | `parseSelector(text, ctx)` reads a selector with `qname.ParseSelector` in the instance context or a project's; `ValidateSelectorIn` is the entry point of other packages. A token scope (`scopeAdmits`) and the inline grants of every CI tier are read in the instance context (a project tier's bare keys are frozen as instance selectors, Q-CI-67); `patternCache` keys a selector by its context. The exact-name lift of a token scope on a virtual repository compares `<project>/<key>` (`scopeAdmitsThrough`). The CI exchange's items render a project policy's selector in the instance grammar (`instanceText`; a class of a project is named by the repositories it covers) |
| The scoped compile | `BuildIndex` skips a project policy whose project the snapshot does not hold. `builder.covered(sel, project)` lists only the repositories of the policy's project, for a key selector too. The `matchCache` key is `project NUL selector`, so a global `*/npm-*` and `npm-*` of a project policy never share a result |
| Policy writes | `Service.resolve` applies the project rules: the project exists (`unknown`), the stored name is `<key>/<name>` of the policy's project (`invalid_name`), the selectors parse in the policy's context (`pattern`) and a key names a repository of that context (`unknown`), no `anonymous`/`authenticated` entry in a project policy, no service account of another project and, for a global policy, none of a project, no auto-join group in a project policy (`auto_join`). The lookups go through `ServiceOptions.Projects` (`ProjectLookup`), bound to the writer's transaction (`Service.inTx`, `txProjects`), where `AuthzProjectByKey` takes the project's row FOR SHARE; `bindKeySelectors` ([store.go](../../internal/authz/store.go)) then binds every key selector to the repository the database holds, `AuthzBindRepository` FOR SHARE OF the repository row, after the project's row as a move takes them, so a move and a policy write that names the repository run one after the other (`TestR_AUTHZ_004_AKeySelectorIsBoundInTheTransactionOfTheWrite`); the validation alone resolves on the snapshot. A foreign key violation or the name guard `AI003` of the insert (the project went in between) is 422 `unknown`. `AsProjectOwner(project)` marks an Owner's write without a policies capability (`ownsPolicy` under `AuthzLockPolicy`: global 403, foreign 404; another project's account is `unknown`), `AsDelegate(project)` a delegated manager's; `projectPolicyOpts` of [project_policies_api.go](../../internal/api/v1/project_policies_api.go) picks the one by who asks (`policyStanding`), `projectPolicyFilter` does the same for the list; `ExpectProject` is the check for the project delete. `checkProjectBounds` counts the project's policies and patterns after a create, and after an update that adds patterns (409 `policy_limit_reached`, R-AUTHZ-021) |
| Stored form | The policy store addresses a policy by its stored name, `<projectKey>/<name>` or the bare global name (`StoredPolicyName`); `writeChildren` writes the entries of a project policy into `authz_project_policy_entry`, never into `authz_policy_entry` (the trigger `AI004` refuses it there). `Update` refuses another project with 422 and the reason `fixed_value` |
| Journal and audit | `journalState` and the details of the policy events carry `project`; the events name the project (`Event.Project`) |
| The build's fail-closed rows | `AuthzBuildEntries` and `AuthzBuildBindings` carry the project of the account (`principal_project`) and the auto-join flag of a group; `BuildIndex` skips and logs an entry of a global or foreign project policy that names a project service account, a project policy entry of an auto-join group and a role binding of a project account |
| Roles and owners | `bindable` refuses a project service account with `role_not_allowed`; `refuseAccountElsewhere` in `AddOwnerTx` refuses one as the owner of a name outside its project (`outside_project`, `unknown` to a caller without `identities:read`) |

Every policy write notifies `authz` and answers the epoch; the project service's writes (members, a move) notify `authz` and, for a
move, `repo_config`, so the index follows them within the bound of R-AUTHZ-028.

How to test it: the unit tests are [project_roles_test.go](../../internal/authz/project_roles_test.go),
[project_test.go](../../internal/authz/project_test.go), [project_account_test.go](../../internal/authz/project_account_test.go) and
[project_oracle_test.go](../../internal/authz/project_oracle_test.go) (a snapshot per case, every repository in a project: the
fixture's `ensureProject`); the integration tests are [projects_test.go](../../test/integration/authz/projects_test.go) on two engine
replicas with the project service and over HTTP on three replicas.

### Delegated managers

R-AUTHZ-025 with its one rule (Q-AUTHZ-420). The security view is
[delegated-administration.md](../security/delegated-administration.md#delegated-managers-of-a-projects-policy).

| What | Where |
|---|---|
| Who manages what | `AuthzDelegatedPolicies` ([authz.sql](../../internal/meta/postgres/queries/authz.sql)): the project policies whose entries in `authz_project_policy_entry` give one of the principal set's IDs (user and groups, `principalSet`) `manage`; `Service.DelegatedPolicies` and `Service.Manages` ([delegate.go](../../internal/authz/delegate.go)) answer it for a credential that may administer (`MayDelegate`, a session or an `admin: true` token). `GET /authz/me` lists it as `delegatedPolicies` |
| The way in | The declarations of the project's policy list (`any`), read, replace and patch (`path.name`) and of the principal lookup (`any`) name `delegatedManager` ([authorize.go](../../internal/api/v1/authorize.go)). `policyDelegate` ([project_policies_api.go](../../internal/api/v1/project_policies_api.go)) is true for a caller without the capability and without the role Owner: the list keeps the managed policies (`managedOnly`), a write gets `AsDelegate`; validate-policy admits a manager of the named policy before `mayValidate`, so its drafts audit no refusal, and takes the stored fixed members (`delegateDraft`) |
| The rule | `Service.Update` with `AsDelegate`: under `AuthzLockPolicy`, `delegateWrite` reads the stored entries by principal ID (`storedEntries`), `delegateOf` requires `manage` in the union of the set's entries (a project policy only), `fixedUnchanged` refuses a changed description, resource type or resource (`delegate_policy_fixed`; patterns compared as sets) and the write takes the stored ones; after `resolve`, `delegateRule.checkEntries` compares the entries by principal ID: an entry whose actions change at all (added, removed, changed) may not be the set's (`delegate_own_entry`) and its changed actions (`was ^ will`) must be held and not `manage` (`delegate_action_not_held`). `AsDelegate` also sets the Owner's privacy of the validation (`owner`) |
| Audit | `delegatedEvent` adds `"as": "delegated-manager"` to the details of `authz.policy.updated` |
| Screens | `SessionStore.managesPolicy` and `principals`; `projectEntries` offers **Permission policies**; `ProjectPolicies` says "You manage the entries"; `PolicyEditor.delegate`, `actionReason`, `removeReason`, `entryPresets` (none for a delegate), `entryExclude`, `principalLocked`; an unavailable check box is drawn by `_controls.scss` |

How to test it: the rule is unit-tested without a database in [delegate_test.go](../../internal/authz/delegate_test.go); the way in, the
list, `/authz/me`, the codes and the audit detail over HTTP on three replicas in
[test/integration/authz/delegate_test.go](../../test/integration/authz/delegate_test.go); the screens in
[policy-editor.spec.ts](../../web/src/app/features/permissions/policy-editor.spec.ts) and the renders `policy-delegate-list`,
`policy-delegate` and `policy-manager`.

## The populate check and `MemberUsable`

[populate.go](../../internal/authz/populate.go) answers R-AUTHZ-008 for a coordinate of a remote repository, in this order:

| Step | Refuses with |
|---|---|
| `read` on the coordinate (the ceiling, the grants, the scope) | the read's own refusal: 404, 401 or 503, never 403 for a caller who may not read |
| a session cookie (`Subject.SessionID` or `AuthMethod == "session"`) | `deny.populate` |
| an endpoint with `cache_fill: false` (`Subject.Endpoint != ""` and `!Subject.CacheFill`) | `deny.populate` |
| not a remote repository, or a `cacheFillAction` that names neither `read` nor `deploy` | `deny.populate` |
| the action of `cacheFillAction` (`read` by default, `deploy` for a frozen mirror), asked without the two ceilings the read has passed (`withoutCeilings`, Q-AUTHZ-15390) | `deny.populate`, `Missing` the action |

`MayPopulateOn` is the question form: nothing is counted or audited. The remote engine asks it where a refusal is served
from the cache (an expired document served stale); `MemberUsableOn` asks it for a remote member. `PopulateOn` is the form
for a request that has nothing to serve without a fetch: the refusal is counted and recorded as `authz.denied` with
`deny.populate` like a refused write (also with `authz.audit.reads: none`), while a refused read stays a read. An allowed
populate is recorded by the fetching request in its fill transaction with `RecordAllowed` and the decision's `Sources` (the
grants that allowed `read` and the populate action).

`MemberUsableOn(ctx, idx, sub, member, c)` returns `(read, fill)`: `read` on the member for the request's coordinate, with
the exposure ceiling kept on the repository the client addressed (`Coordinate.Addressed`, Q-EP-11), and for a remote member
the populate check. Whether the member needs its upstream (nothing cached, an expired document) is the resolver's to know;
nothing is audited, because a member the subject may not use is skipped silently (R-AUTHZ-009 rule 2).

`Subject.CacheFill` is set by `edge.SubjectOf` from the same `httpserver.Endpoint` that names `Subject.Endpoint`; a subject
without an endpoint (a job, a command) has no cache-fill ceiling. A policy that names `anonymous` or `authenticated` is refused (422 `principal_not_allowed`, `LevelPrincipalNotAllowed`); the warning
`public_populates_remote` of a repository write takes the place of the old `anonymous_populates_remote`.

## Read shapes

`Engine.ReachOn(ctx, idx, sub, keys)` ([reach.go](../../internal/authz/reach.go)) answers R-BAS-012 for the Bastion: whether the
subject may read the whole of a repository (`ReachFull`), something of it (`ReachPartial`) or nothing (`ReachNone`, with the outcome a
read of the repository is refused with). `bastionmain.NewShapeResolver` maps it to the wire; the Mark stage asks it once per forwarded
request on the index the decision used, and the check operation of the Bastion interface asks it for a validated credential.

| Repository | `ReachFull` | `ReachNone` | `ReachPartial` |
|---|---|---|---|
| local, remote | `readShape` over the grants alone and the levels is `ReadAll` (an unrestricted read grant, `content:bypass` or a level that admits the subject, no narrowing scope, an endpoint in mode all); the subject also reads the wiki of every package (R-BAS-012, Q-BAS-149: `readShapeOf` with the part wiki is `ReadAll`, which asks the wiki's own level, and a coordinate with the part wiki is allowed); for a remote repository also the populate check (`populate`, R-AUTHZ-008), and for a frozen mirror its action on every package and path (`actsEverywhere`) | `readShape` is `ReadNone`, an anonymous subject on a repository whose artifacts are not `public`, the endpoint does not expose the key, an unknown key | everything else: rows decided one by one (exposure rules, a scope that lists elements, a path-only grant), the artifacts read without the wiki, a wiki read only through a grant or scope narrowed by package, no populate right or a fill narrowed by package or path, the session cookie, `content:metadata-read` without a grant |
| virtual | the gate (`read` on it, as a metadata and as an artifact read) admits and every member, recursively, is `ReachFull` on the terms of a read through the virtual repository (`Addressed`); a nested virtual repository is a member whose own gate is asked as such | the gate refuses (the anonymous rule 6 included) or no member is readable; no member at all | everything else |

`content:metadata-read` is left out of the shape used for `ReachFull` (`evalState.metadata` cleared), because it reads no artifact
(Q-AUTHZ-172): an auditor is partial wherever it holds no grant. The outcome of a `ReachNone` is the one a metadata read of the
key gets from `evaluate` (401 for anonymous, 403 only where the repository does not hide, 404 otherwise), so the status the Bastion
replays is the main installation's own.

A question about the repository alone, a coordinate without a package and a path, matches every grant and token scope whatever its patterns
say (R-AUTHZ-005). So the wiki and the fill of a frozen mirror are not decided on such a coordinate alone: the build of R-BAS-080 found that
an external user with a grant on `@a/*` of a repository whose artifacts are `public` and whose wiki is `internal`, an internal user's token
scoped to `@a/*` there, and a reader whose `deploy` on a frozen mirror is narrowed to `@acme/*` were `ReachFull`, while the wiki of another
package, or its fill, was refused. They are partial now (`readShapeOf` with `PartWiki`, `actsEverywhere`); the subjects `ext`, `carol scoped
to @a/*` and `filler` of `reachFixture` hold it.

`Engine.PackageReachOn(ctx, idx, sub, repo, pkgs)` ([reach_package.go](../../internal/authz/reach_package.go)) answers R-BAS-080: the
read shape of each package of one repository, `ReachFull` or `ReachPartial` (never `ReachNone`, Q-BAS-243; an empty name is partial). A full
shape on the repository is full on every package, a none shape partial on every package. Otherwise:

| Repository | `ReachFull` on package P | `ReachPartial` |
|---|---|---|
| local, remote | all five: (1) the endpoint exposes everything (`exposesEverything`); (2) `readsByPath` is false, decided on the state without `content:metadata-read`, which never reads an artifact; (3) `readScope.MayRead(R, P, "")` on that state, the package document's path; (4) `readScope.MayReadWiki(R, P, "")` on the full state; (5) for a remote repository, `populate` on P without a path, so a fill narrowed by path patterns is refused | everything else, and any path pattern of a grant or a scope on R for every package (the conservative rule of Q-BAS-240) |
| virtual | its gate admits a metadata and an artifact read, and every member, recursively (depth 16), is full on P as a read through it (`Addressed`); a nested virtual repository's gate is asked as a member's read; a member the index does not hold makes it partial | everything else |

Conditions 2 and 3 together cover every version and file: a version is decided on the package document's path (Q-AUTHZ-255), a file on its
own path, and without a path pattern both decisions come from the package patterns alone. `authz.Subject` holds no registry grant, so the caller (the
marking and the check, R-BAS-082, R-BAS-083) limits a registry token to its grant. The function derives the subject's state once and asks
the repository's reach first; each package then costs at most a handful of decisions per member.

The invariants (a full shape never meets a refused read, a none shape never an allowed one) are held by
`TestR_BAS_012_ShapeAgreesWithTheDecisionPoint` ([reach_test.go](../../internal/authz/reach_test.go)): it asks `DecideOn`, `WikiReadableOn` and
`MayPopulateOn` for every subject, endpoint, repository, package and request kind of its fixture, at the versions and paths of `packageReads`
(a version and a path in pairs, which reach each exposure rule and path pattern of the fixture), for the anonymous subject as well; a partial
reach asserts nothing and is not scanned, and a scan stops at the first read that refutes its reach.
`TestR_BAS_080_PackageShapeAgreesWithTheDecisionPoint` holds a full package shape to every read of the package (metadata, artifact and wiki of
every version at every path, the package's document and tarballs among them, and the fill of a remote member) over the same fixture, and
`TestR_BAS_080_PackageShapes` pins the named cases. Each of the five conditions, the virtual gate's artifact read, the members' rule and the nested
gate was taken out once, and the agreement test failed each time. Change `readShape`, `readsByPath`, `populate`, the virtual rules of `evaluate` or
`MemberUsableOn` and those tests are the ones to run; add the case that your change introduces to their fixture (`reachFixture`, subjects in
`reachSubjects`) before you change the rule.

## Package ownership

The rules are R-AUTHZ-018 and R-AUTHZ-019; the decisions behind the code are Q-AUTHZ-154 to Q-AUTHZ-158.

**Where it applies.** `CheckTx` checks a coordinate whose repository, or a virtual repository's deploy target, is local, has
a format with package names (`catalog.Names`), carries a package name, and whose `packageOwnership` in the index is
`enforce`. The index reads `local.packageOwnership` from the repository document (`repoInfo.ownership`); an unreadable
document is read as `enforce`. The domain is `repo:<repositories.id>`; `ownershipDomain` is refused by the repository
validation until R-AUTHZ-020. The default of a format is `catalog.Facts.OwnershipDefault`, which the repository validation
stores whenever a local repository's document sets none (Q-AUTHZ-155,
[repositories.md](repositories.md#formats)).

**States.** No row is `unclaimed`; `released` counts as unclaimed; `claimed` with owners is owned; `claimed` without owners
(its last owner was a deleted principal, rule 6) needs `manage`.

| The name | A holder of the action may | `manage` may | A publish claims |
|---|---|---|---|
| owned, the subject is an owner (user, group, service account, CI mapping by principal ID) | change it | change it | — |
| owned by others | — (403 `package_owned_by_other_owner`) | change it | — |
| unclaimed or released, no stored version (`FirstVersion`) | change it | change it | yes, for the grants' principals |
| the same, another spelling of it is claimed | an owner of that one; anyone else 403 `package_owned_by_other_owner` | change it | yes, for that one's owners |
| the same, under a reservation | an owner of the reservation; anyone else 403 `name_reserved` | change it | yes, for the reservation's owners |
| unclaimed or released, with versions | — | change it | yes |
| claimed without owners | — | change it | yes |

`content:bypass` passes every row and claims for the subject itself. Only a publish (`OwnershipWrite.Publish`) claims; the
owners of a claim are the principals of every grant that allowed `deploy` on the coordinate (`factsOf`), so a group grant
makes the group the owner. A publish that would claim with no such principal is refused rather than recording an empty
claim.

**Reservations** ([reservation.go](../../internal/authz/reservation.go), Q-AUTHZ-344). For a name without owners in an
`enforce` repository, `readCheckState` also reads the repository's reserved claim patterns (`ReservedClaimPatterns`) and, for
the most specific that covers the name (`coveringPattern`, the claims' order through `repository.MatchClaims`), its owners
(`ClaimReservationOwners`), in the check's transaction and without a lock. `judge` takes the reservation: an unclaimed name
without versions under it admits an owner of the reservation (`reservation.ownedBy`, the same identity test as an owner row,
CI identities included) or `manage`; the refusal carries `Decision.reserved` and answers 403 `name_reserved` naming the
pattern. `recordClaim` writes the reservation's owners with the reason `reserved` (`recordReservedOwner`) when a reservation
with owners covers the name, whoever claimed; a reservation without owners leaves the claim to rule 2. The claims API resolves
a reservation's owner references with `ReservationOwners`, which the repository service calls in its write transaction
(`repository.OwnerResolver`; the repository package cannot import authz). `Owners` names the covering reservation.

**Spellings** ([Q-AUTHZ-66410](../spec/authorization.md#q-authz-66410--a-reservation-and-an-owner-hold-for-every-spelling-a-format-takes-as-one-name)).
`ownKey.fold` is the format's `catalog.NameFold`, read with `Engine.foldOf`. A claim stores the key in `package_ownership.name_fold`. For a
name without a claim and without a version, `readOtherSpelling` reads the claimed name of the same key before the reservations
(`OwnershipOtherSpelling`); it is a `reservation` with `spelling` set, so `judge` and `recordClaim` treat its owners as a reservation's. The
refusal carries `Decision.spelling`, for the audit event alone. `coveringPattern` compares patterns by the key, and
`repository.namesOwned` counts the warning by it; with `NameFold.Exact` both take a pattern with `*` as written.

**In the writer's transaction.** A writer decides the actions with `DecideOn` first, takes its package row lock, and then
calls `EnforceTx(ctx, tx, idx, sub, c, OwnershipWrite{Publish, FirstVersion})` (or `CheckTx`, then `ClaimTx(ctx, tx, chk)`)
with the coordinate it decided on and the request's index. `CheckTx` reads the claim row `FOR UPDATE` and the owners in the
next statement; a refusal is returned as the error and recorded as `authz.denied` with `deny.ownership`. `ClaimTx` inserts the
claim with `ON CONFLICT DO NOTHING`; when another transaction claimed first, the insert waits for it, returns no row, and
`ClaimTx` reads again and decides again (rule 5), so of two first publishes on two replicas exactly one wins without a retry,
an advisory lock or Valkey. A released name or a claimed one without owners is claimed again with an `UPDATE` of the locked
row. The formats contract wraps `EnforceTx` as `PackageWriter.Claim` (C-14).

**Owner operations.** `Owners`, `AddOwner`, `RemoveOwner` and `OwnedBy` take the request's index and subject and run their own
transaction; `AddOwnerTx` and `RemoveOwnerTx` run in the caller's (the management API runs `AddOwnerTx` in the transaction of
an `Idempotency-Key`). Adding and removing answer 401 for an anonymous caller and 403 `ci_token_restricted` for a CI token before any
lookup; the permission (an owner, `manage`, `content:bypass`; `manage` or `content:bypass` when no owner is left or for
`release`) is decided on the owners read under the row lock, before the owner reference is resolved, and a refusal is 403
naming `manage` whether or not the repository or name exists. Both changes take the repository's row `FOR KEY SHARE` before the name's
(`holdTarget`), and a repository that has gone answers as `noOwnership`; the permission is asked once before that wait (`mayChange`, in
both changes). `AddOwner` on an unclaimed or released name creates the claim
(`pre-assigned` without versions, `added` with); 409 `already_exists` for an existing owner; 422 with the reason `unknown` for an
unknown reference, `anonymous`, `authenticated` and, until M4, a CI project. `RemoveOwner` of the last owner is 409
`last_owner` unless `release`, which sets the state `released`. `OwnedBy` lists the entries naming one principal by key
order with an `OwnedCursor`; a caller without `policies:read` (the identity or a member of the group) sees only names of
repositories it may read. It reads one row more than the page, and the cursor is the key of the last row read for the page,
shown or not, so a page may be short and still have a next one.

**HTTP.** The declarations decide only what they can, because the permission depends on the owners: `getPackageOwners` a
repository-level `read` on `path.repoKey` (the action form passes a path value unnormalized, while the service normalizes the
name with the format's rule before it decides `read` on it), the writes and `listOwnedPackages` an authenticated caller;
both writes need recent authentication through a session (R-API-007). The handlers take the holder with `requestHolder` and
ask `AuthzServices.Owners` on it. The package name and an owner reference with a `/` (`ci:<issuer>/<mapping>`) are one
percent-encoded path segment; the router matches segments escaped, so `@acme%2Ffrontend` arrives as `@acme/frontend`. A 201
carries `Location` of the owners view, on which a GET shows the new owner.

**Deletion.** `OwnershipHook` (`repository.Hooks`, `repository.RemovedHooks`) deletes the rows of `repo:<id>` in the transaction
that removes the repository row, after the row has gone (`OnRemoved`); the owners follow by foreign key (Q-AUTHZ-156, Q-AUTHZ-33690).

**Who asks.** Every format's commit asks through `PackageWriter.Claim` for each package it changes (npm: publish, provenance
bundle, dist-tag writes, unpublish; kit check 27 refuses an omission, Q-ARCH-1565), under the package row lock of its
transaction, on the index the host moved the request to when it decided the write again before the transaction
(`Host.recheck`, Q-ARCH-225). A delete through `/files/` or the items API asks through the format seam: the generic layer
hands the files it removes to `files.Formats.CheckRemoval` in the transaction that removes them or queues their job, and
`formathost.FilesSeam.CheckRemoval` locks every package of those files in name order and calls `EnforceTx` with `delete` and
`OwnershipWrite{}` (Q-AUTHZ-161); a move asks it for its sources the same way, a permanent removal from the trash can for its files.
A restore asks through `CheckRestore`, the same question with `deploy`, whose answer holds the refusals by path
([Q-STOR-207320](../spec/storage.md#q-stor-207320--a-restore-and-a-permanent-removal-ask-for-the-owners-of-their-packages)). A copy's hook asks for the versions it
creates, and `copyWriter.copied` of [formathost/copy.go](../../internal/formathost/copy.go) for what the hook left unasked
(Q-STOR-861). All refuse when no ownership rule is bound.

**Wiring.** [wire_ownership.go](../../internal/app/wire_ownership.go): `ownershipService` builds `authz.NewOwnership` over the
engine of step 8 and the database (the engine's recorder records the events); `authzServices` hands it to the handlers as
`AuthzServices.Owners`, and `wireFormats` binds it as `formathost.Deps.Ownership` (`ownershipSeam`), which the package writer and
the files seam share. `ownershipHook` is the last entry of the hook list in `wireRepository`.

## The effective read

R-AUTHZ-024's `GET /authz/effective` (#113, Q-AUTHZ-361) answers who holds actions on a coordinate, or on the names of a namespace,
and who of them may publish there. It is the inverse of a decision and reads the same index; nothing of it is a second
evaluator.

- **The holders** ([holders.go](../../internal/authz/holders.go)). `Engine.HoldersOn(idx, HoldersQuery, mappings)` makes one pass over
  what grants on the repository: `idx.accounts[repoID]` (the repository's service accounts), `idx.grants[repoID]` (each policy
  grant whose resource set reaches the query: `resourceSet.matchesIn` for a coordinate, completed with `atPackage` as a decision
  is; `resourceSet.within` for a namespace), the project's `members` with `roleActions`, `idx.bindings` with a role that holds
  `content:bypass` (`Holder.Bypass`), and the CI mappings' inline grants the caller passes (`CIMappingGrants`, read from the
  database: the index holds no mapping's inline grants). A grant whose selectors or patterns hold `{{` is `Conditional` and
  carries its text. For a namespace each source records the actions that reach every name (`Holder.all`); `Covers` is `all` when
  they are every action of the holder.
- **Proving a namespace.** `resourceSet.within` asks each name pattern `repository.Pattern.Within`, the counterpart of
  `ClaimPattern.Within`: `all` only for a literal with one trailing wildcard that the prefix starts with (and `**` where names
  below the prefix may hold a `/`), `some` where the pattern's literal lead and the prefix meet, `""` where they part. An exclude
  that covers it all takes the grant out; a path dimension with patterns leaves `some`.
- **The read** ([effective.go](../../internal/authz/effective.go)). `Ownership.Effective` refuses an anonymous caller, normalizes the
  name, and gates: `HoldsOn(policies:read)`, else `DecideOn` a metadata read of the coordinate (its refusal is the 404 of a hidden
  repository) and then `manage`. One transaction reads the name's state and owners and the covering reservation
  (`readCheckState` without a lock), `OwnershipHasVersions`, for a namespace `repository.CoveringAll` over
  `ReservedClaimPatterns`, the mappings (`AuthzEffectiveCIMappings`), the principals' rows (`AuthzEffectivePrincipals`; a row
  that is not active and the local administrator are left out) and the memberships of the holders in the owning groups
  (`AuthzEffectiveMemberships`, only where a group owns). The owners of a claimed other spelling are left out, and with them the verdicts
  that rest on them, unless the caller holds `policies:read` or `readsPackage` admits that spelling. `publishVerdict` applies `judge`'s order to each holder; a CI mapping is an
  owner also through the CI projects among the owners that its issuer and its condition can admit (`ownerIdentitiesOf`,
  `claims.Node.MayAdmit`, Q-AUTHZ-17000).
- **Cost.** The pass is linear in the repository's grants, members and bindings; the transaction holds at most eight statements (five for
  a namespace). Nothing is cached, nothing audited.

## The decision explanation

R-AUTHZ-024's `POST /authz/explain` (Q-AUTHZ-400, Q-AUTHZ-401) answers why a subject can or cannot act on a coordinate. It is the
evaluator that enforces decisions, run in trace mode (R-API-034): nothing of the rules is written a second time.

- **The trace** ([explain.go](../../internal/authz/explain.go)). `evalState` carries a `*trace`, nil on every request. `evaluateWith`,
  `allowedAction`, `grantedBy` and `ciGrantedBy` call its methods at each check (the virtual gate, the deploy target, the anonymous
  caller on a virtual repository; `content:bypass`, the level, `content:metadata-read`, the grants with each source, the scope, that a CI
  token never holds `manage`); every method is a no-op on a nil trace, and the sources are built only behind `st.trace != nil`, so a request pays
  one nil check per step and allocates nothing more (the decision benchmarks `BenchmarkRoleDecide*`, `BenchmarkReadableOnMemberships50`,
  `BenchmarkReadScopeMayRead`, `BenchmarkCeilingDecide` keep their allocations and stay within noise). A policy source keeps the
  principal ID of the set that named it (`viaID`) and a role source the member it came through (`projectInfo.roleVia`); `nameSources`
  turns them into references from the subject and the index (`refsOf`).
- **Per action.** `Engine.traceActions` evaluates each asked action alone, as `POST /authz/check` builds its coordinate (a read as a
  metadata read, any other action as a write; a package on its document's path), after the endpoint's exposure (`exposureStep`,
  `ExposureCeiling.explainAt` names the rule as the endpoints' exposure check does). The decision of each is `evaluateWith`'s;
  `markDecides` marks the step that refused, or the one whose source allowed; `combine` takes the first refused action in the order
  asked. `traceMissing` decides the coordinate with no repository, which is the answer for one the index does not hold, for one the
  request's endpoint hides (Q-AUTHZ-472) and for a caller who explains itself on one it may not read (`Engine.explains`): same
  exposure, same decision, same steps. `traceHidden` answers a package or a path the request's endpoint hides in a repository it shows
  (`Engine.shows`): the exposure alone, before any grant or owner is read. `hideTarget` cuts the trace of a write on a virtual
  repository at its `deploy-target` step where that endpoint does not show the coordinate on the target (Q-AUTHZ-53040).
- **The service** ([explain_service.go](../../internal/authz/explain_service.go)). `Ownership.Explain` refuses an anonymous caller,
  validates the actions and the endpoint, and gates (`full`: `policies:read` and `identities:read`). The subject is the caller's own
  (`Subject.explained`: the question's endpoint, nothing renewed), another principal (`WhoResolver.Principal`, then `Who.subject`: a
  group as a user without an ID whose one group it is; a CI mapping gets a bundle of one contribution from its row,
  `AuthzExplainCIMapping`, built by `claims.Freeze` as an exchange builds it, with templated inline grants made inert so the
  ordinals stay), or a token (`WhoResolver.Token`: its owner
  now, its scope, a CI token's bundle). `explainStanding` stops at a principal that is not active or a token that is revoked or
  expired (401). `explainWrites` adds for an allowed `deploy` on a local repository the ownership step: `keyFor`, then in one
  read-only transaction `readCheckState` without a lock, `OwnershipHasVersions`, `factsOf` and `ciResolveClaimers`, and `decide`, never
  `refused` (no count, no audit); and the shadowing check stated, never probed. `explainExtras` adds a remote's populate step and a CI
  mapping's templated grants as conditional sources (`holders.inlineSelects`, `inlineReach`). `finish` hides the owners from a caller
  who explains itself without `read` on the package.
- **The subjects of others** ([explain_subject.go](../../internal/auth/explain_subject.go)). `auth.ExplainResolver` reads the principal
  through the principal cache (`ByName`, `Groups`, the external status) and a token through `token.Service.Explained`, the row as
  `Standing` reads it, a revoked token included. It returns `authz.Who`; the subject is built in `internal/authz`, as every subject is
  (the architecture check R-EP-013).
- **Cost.** At most six evaluations, each the work of one decision of the subject on the index; one principal or token lookup; at most
  two read-only transactions (a CI mapping's row; a name's state, owners, reservation, versions and the claim's mappings). Nothing is
  cached, audited or counted in `quader_authz_decisions`.
- **The screens** (R-UI-028, Q-UI-1810, Q-UI-1811). `ExplainApi` ([explain-api.ts](../../web/src/app/api/explain-api.ts)) asks; the
  page **Explain access** ([explain-page.ts](../../web/src/app/features/permissions/explain-page.ts)) takes its question from the
  address; `<quader-explanation>` ([explanation.ts](../../web/src/app/features/permissions/explanation.ts)) draws an answer from the
  step's codes ([explanation-words.ts](../../web/src/app/features/permissions/explanation-words.ts), the `detail` only for a check it
  has no words for); `<quader-explain-why>` ([explain-why.ts](../../web/src/app/features/permissions/explain-why.ts)) asks for the
  caller when opened (a package's own line, `package-owners.ts`); **Check access** of a personal token is
  [token-check-dialog.ts](../../web/src/app/features/tokens/token-check-dialog.ts).

## Configuration

| Key | Default | Meaning |
|---|---|---|
| `authz.hide_existence` | `true` | A refused read answers 404; `false` answers 403 for a repository that exists (R-AUTHZ-017) |
| `authz.cache.max_staleness` | `10s` | No decision on an index unconfirmed for longer; at least 3 × `cluster.epoch_poll_interval` (config validation and `authz.New` refuse a lower value, naming the key) |
| `authz.cache.safety_ttl` | `10m` | Full rebuild at least this often |
| `authz.audit.reads` | `denied` | `none`, `denied` or `all` (allowed reads too) |
| `audit.denial_dedup_window`, `audit.record_anonymous_denials` | see the audit section | read by the decision audit |

## Audit

| Event | Delivery | When |
|---|---|---|
| `authz.denied` | async | a refusal (outcome `denied`): writes and management operations always, reads with `authz.audit.reads` `denied` or `all`, anonymous only with `audit.record_anonymous_denials`; `deny.stale` included |
| `authz.read.allowed` | async | an allowed read with `authz.audit.reads: all` |
| `authz.write.allowed` | transactional | the writer calls `Engine.RecordAllowed(ctx, tx, sub, coordinate, decision)` in the transaction of the change; a fill the shadowing check makes has the reason `shadow-check`, and `Decision.AskedBy` (`Subject.AskedBy`) puts who made the upload or the change into `askedBy` and `askedById`, with the trace ID of their request |
| `authz.policy.created`, `.updated`, `.deleted`; `authz.role.bound`, `.unbound` | transactional | the writes of `Service`; updated, deleted and unbound are journaled |
| `authz.project.created`, `.updated`, `.deleted`, `.admin_added`, `.admin_removed`, `.repository_assigned`, `.repository_unassigned` | transactional | the writes of the project service ([projects.md](projects.md)); updated, deleted, admin_removed and repository_unassigned are journaled |
| `authz.settings.changed` | transactional, journaled | `SettingsHook`, called by the repository update when `hideExistence`, `cacheFillAction` or `packageOwnership` changed (and the levels, with the writes of work package 1b); the event and its journal entry name the changed settings, before and after |
| `authz.denied` with `deny.populate` or `deny.ownership` | async | `PopulateOn` and `CheckTx`/`ClaimTx`; recorded like a refused write, whatever `authz.audit.reads` says |
| `authz.denied` with `deny.shadowing_withheld`, or `deny.capability` and a repository, project or policy | async | `RecordRefused`: a change refused with 403 after the decision. The refusal carries an [`audit.RefusedChange`](../../internal/audit/refused.go) as its cause: what the change is of (`OfRepository`, `OfFile`, `OfProject`, `OfPolicy`, or none where the caller may not be told of it) and the permission it lacks. A write of a repository attaches it with `Document.refusedFor`; `Service.WithShadowing` hands it to `Caller.Refused` after the last run rolled back, the batch delete for each refused key once its answer stands, and a write outside `WithShadowing` calls `Caller.RecordRefused`. Any other handler attaches it with `lacks` and calls `recordRefused` where it answers the error ([refused_change.go](../../internal/api/v1/refused_change.go)) (Q-AUTHZ-15550) |
| `authz.ownership.claimed` | transactional | `ClaimTx`: the owners and the claim ID that `package_ownership.claim_event` stores (Q-AUTHZ-158) |
| `authz.ownership.added` | transactional | `AddOwner`: the owner, its principal ID, the reason (`added`, `pre-assigned`) |
| `authz.ownership.removed`, `.released` | transactional, journaled | `RemoveOwner`; the journal entry names domain, format, package and the owner's principal ID (R-AUTHZ-031) |

**The engine does not deduplicate** (Q-AUTHZ-24). It records every refusal with `Repository`, `Path` (the path, else the package
name), `details.required_action` (the actions joined by a comma, or the capability of a management operation), `details.project` for a
management operation that names a project (`authz.WithRequestProject`, set by the shared step, `mayValidate` and the 404 of a
hidden token, `recordHidden`) and the actor's token ID, and the audit writer collapses them by the key of R-OPS-015: the first occurrence at once with `details.count` 1, one
summary per window with the exact number of repeats and `repeat_of`. The client address of an anonymous refusal and the trace ID of
every event come from the request context through `v1.WithRequestSource` (Q-OPS-49). Do not add a second stage: a producer-side
summary arrives inside the writer's window and is counted as one repeat.

## Metrics

`quader_authz_epoch`, `quader_authz_index_rebuild_seconds`, `quader_authz_index_rebuilds_total{trigger}`,
`quader_authz_index_staleness_seconds`, `quader_authz_stale_waits_total{outcome}`, `quader_authz_evaluation_seconds`,
`quader_authz_decisions_total{outcome,reason,action}`, `quader_authz_min_epoch_total{outcome}` and
`quader_authz_index_builds_discarded_total` (R-AUTHZ-028, R-AUTHZ-032).

## Wiring

`App.wireAuthz` (step 8, between the identity and files markers) builds the `Engine` over `authz.NewPostgresSource`, the
replica's `cluster.Changes`, the authz and audit configuration and starts it as a component. It returns the engine as
`authzArea.engine` ([areas.go](../../internal/app/areas.go)); the request paths read it through `App.decider()`. There is no anonymous switch input any more (R-AUTH-037); `App.publicContent` asks the installed index whether some artifacts are `public`. A replica without PostgreSQL wires nothing, and nobody holds a permission.
`App.access()` returns `managedAccess` ([access.go](../../internal/app/access.go)): the engine, or nobody holds a permission
where there is none.

`Decider.ExposedOn` (in [ceiling.go](../../internal/authz/ceiling.go); `edge.Access.Exposed`) applies the endpoint's exposure
alone: the repository list and read of a holder of `repositories:read-config` use it through `visibleKeys`, since that caller
needs no read grant but is bound by the ceiling (R-EP-014).

A request without a credential is the anonymous subject: it reads what a `public` level admits and is refused with 401 elsewhere. `Engine.Holds` (interface `authz.Prober`; `v1.Holds` for an `Access`) answers "does the caller hold this permission?" without
recording `authz.denied`: the rate limit's administrator exemption and the handlers that pick between two answers use it
(`authz.ContentBypass`, `authz.SettingsRead`, ...); `Require` is for an operation that is refused.

Writes of other areas that change grant-index inputs call hooks of this package in their own transaction
([hooks.go](../../internal/authz/hooks.go)): `PrincipalHook` (`principal.AuthzHook`, given to the manager and the provisioner)
before a principal row is deleted and after a rename, and `PolicyHook` (`repository.Hooks`) before a repository row is removed.
Each notifies the area and raises the version of every policy whose representation changes (a principal in an entry, a key
selector on the repository), so the ETag of the policy changes with it; a principal that nothing names moves nothing (R-AUTHZ-028,
Q-AUTHZ-132). A new write that touches `authz_*` tables or their foreign keys belongs in the completeness test
`TestR_AUTHZ_028_IdentityAndRepositoryWritesAdvanceTheEpoch`.

`wireAuthz` takes the identity area's principal store (`identityArea.principals`) and the repository area's reader
(`repositoryArea.reader`) as typed inputs, refuses to start without them, and also builds the `authz.Service` (`authzArea.service`);
`App.authzServices` hands it, the engine, the ownership, project and visibility services to the handlers as `v1.AuthzServices`,
which `startClient` passes to every endpoint.
`*authz.Service` is the `principal.AdminBinder` of `service-account create --admin` (R-AUTH-015, `BindAdmin`): the command that
creates a service account with `--admin` builds its own manager and passes the service. The repository service is built with
`authz.NewSettingsHook`, `NewExposureHook` and `NewPolicyHook` in `wireRepository`. Its `Formats` is the format catalog
(`internal/formats/catalog`), so a policy selector names only a registered format.

## Management operations

The document declares every operation with its `x-quader-permission`; the table is generated from it. All are under `/api/v1`.
Writes answer `Quader-Authz-Epoch` (R-AUTHZ-032); an existing role binding answers the current epoch, and a replay of an
idempotent policy create answers the epoch of the first answer (`Outcome.Finish`, see [http-api.md](http-api.md)).

| operationId | Method and path | Permission | Notes |
|---|---|---|---|
| `listPermissionPolicies` | `GET /permission-policies` | `policies:read` | filters `principal`, `expandGroups` (default true), `repository`, `project`; `sort=name\|-name`, policies of one name by project (`pagePolicies`, Q-UI-2604); cursor paging |
| `createPermissionPolicy` | `POST /permission-policies` | `policies:write` | `Idempotency-Key` optional; `201` with `Location`, `ETag`, epoch; `409 already_exists`; `422` with the code of the first problem |
| `getPermissionPolicy` | `GET /permission-policies/{name}` | `policies:read` | `ETag` is the version; `304` |
| `replacePermissionPolicy` | `PUT /permission-policies/{name}` | `policies:write` | `If-Match` required (`428`), `412` with `currentEtag`, `*` is a blind write |
| `patchPermissionPolicy` | `PATCH /permission-policies/{name}` | `policies:write` | merge patch (Q-AUTHZ-26); computed on one version and written conditional on it |
| `deletePermissionPolicy` | `DELETE /permission-policies/{name}` | `policies:write` | `If-Match` optional; `204` with the epoch |
| `validatePermissionPolicy` | `POST /authz/validate-policy` | `policies:read` | `200` with `valid`, `errors`, `warnings`, `covers` |
| `validateTokenScope` | `POST /authz/validate-token-scope` | any authenticated caller; with `account` who may issue its technical tokens (`technicalIssuer`) | `200` with the `warnings` a token create with the scope would answer, counted over what the owner may read; a scope the token service would refuse (`Service.ParseScope`) answers none; nothing stored |
| `listRoles` | `GET /roles` | any authenticated caller | the five roles and their capabilities |
| `listRoleBindings` | `GET /role-bindings` | `roles:read` | filters `role`, `principal`; cursor paging; each item's `source` (`api`, `configuration`) |
| `bindRole` | `PUT /role-bindings/{role}/{principalRef}` | `roles:write` | `201` new, `200` existing (its source kept); `409 auto_join_admin_conflict`; `422 role_not_allowed` |
| `unbindRole` | `DELETE /role-bindings/{role}/{principalRef}` | `roles:write` | `204`, also for the last `admin` binding (Q-AUTHZ-360); `404`; `409 role_binding_managed_by_configuration` |
| `getAuthzMe` | `GET /authz/me` | any authenticated caller | roles, capabilities, principals (never `authenticated`), `internal` (R-AUTHZ-030), memberships, scope summary, epoch |
| `checkPermissions` | `POST /authz/check` | any authenticated caller | up to 100 checks, one index; nothing is audited |
| `getAuthzEffective` | `GET /authz/effective` | authenticated; `policies:read`, or `manage` on the coordinate in the handler | the holders of a coordinate or a namespace with their sources and `publish` verdicts (R-AUTHZ-024); 404 where the caller may not read the coordinate; an answer is not audited |
| `explainPermissions` | `POST /authz/explain` | authenticated; the caller itself and its own tokens, another principal with `policies:read` and `identities:read`, another's token with `tokens:read` as well, in the handler | the decision and its trace (R-AUTHZ-024, Q-AUTHZ-400); a refusal is an answer (`decision`, `reason`, `status`), not an error; a CI token is `403 ci_token_restricted`; nothing is audited or counted |
| `getPackageOwners` | `GET /repositories/{repoKey}/packages/{packageName}/owners` | action `read` on the repository; `read` on the package in the handler | `state` `claimed`, `released` or `unclaimed`; 404 for a caller without `read` and where ownership does not exist; `addedBy` only to `internalCaller` (Q-AUTHZ-1142); a user's `id`, `displayName` and `avatarUrl` where `toldPeople` says so (Q-AUTHZ-9100) |
| `addPackageOwner` | `POST /repositories/{repoKey}/packages/{packageName}/owners` | authenticated; an owner, `manage` or `content:bypass` | `Idempotency-Key` optional, looked at after `MayAddOwner`; `201` with `Location`; pre-assigns an unclaimed name; `403` (also `ci_token_restricted`), `409 already_exists`, `422` with the reason `unknown`; recent sign-in |
| `removePackageOwner` | `DELETE /repositories/{repoKey}/packages/{packageName}/owners/{owner}` | authenticated; as adding, `release=true` needs `manage` | `204`; `403`; `404`; `409 last_owner`; recent sign-in |
| `listOwnedPackages` | `GET /package-owners` | authenticated; `policies:read` or the caller's own identity or group | `owner` required, `repository`; cursor paging; `422` with the reason `unknown` |

The handlers ([authz_api.go](../../internal/api/v1/authz_api.go)) do only what the conventions need: strict decoding into
`authz.Policy` (so a body obtained by GET can be sent back), `If-Match` into an expected version, the cursor over a sorted list,
the headers. `Service.List` and `Select` read PostgreSQL on every call (R-API-052); the page assembles the warnings of its own
items. The list is not a keyset query (Q-AUTHZ-28).

## Visibility levels (T-18)

The mechanism is specified in R-AUTHZ-030 and R-AUTHZ-033 to R-AUTHZ-036 and built in steps; the security view is
[visibility.md](../security/visibility.md).

| What | Where |
|---|---|
| `Level` (`private`, `internal`, `public`; `ParseLevel`, `String`), `Part` (`PartArtifacts` is the zero value, `PartWiki`), `Subject.Internal`: every authenticated subject but a user flagged external, the anonymous subject and a Bastion registration (R-AUTHZ-030, Q-AUTHZ-320) | [visibility.go](../../internal/authz/visibility.go) |
| `Subject.External`, `Coordinate.Part` | [authz.go](../../internal/authz/authz.go); `External` is set by `edge.SubjectOf` only, from `caller.Principal.External`. A forward and the caller of a check are the same subject as a direct request but for `Subject.Bastion` (`TestR_BAS_008_AForwardAndACheckAreDecidedOnTheCallersSubject`) |
| `Subject.Bastion`: the registration a request came through, the ceiling of what it distributes (R-AUTHZ-043, Q-AUTHZ-342) | set by `edge.SubjectOf` only ([subject.go](../../internal/api/edge/subject.go) `bastionOf`): from the recognition of a forward, or from `caller.WithBastion`, which the check stores for its caller ([bastion_check_api.go](../../internal/api/v1/bastion_check_api.go)) and the catalogue's renderer for its run ([wire_bastion_catalogue.go](../../internal/app/wire_bastion_catalogue.go)). The index keeps the rows of `repository_bastion` on each repository (`repoInfo.bastions`, `Index.PublicDistributed`); `distributionRefuses` runs first in `evaluateWith`, `readShapeOf`, `ReadScopeOn`, `ExposedOn`, `reachVirtual` and `publicThroughout` follow it ([distribution.go](../../internal/authz/distribution.go)). A change of the distribution notifies `authz` beside `bastion_distribution`, so the index rebuilds |
| The levels in the index: `repoInfo.artifacts` and `.wiki` (the wiki never above the artifacts), `projectInfo.level`, `Index.Levels`, `Index.PublicContent` | [index.go](../../internal/authz/index.go), fed by the columns of `AuthzBuildProjects` and `AuthzBuildRepositories` |
| The question form of a wiki read: `Decider.WikiReadableOn`, `ReadScope.MayReadWiki`; a wiki coordinate asks `read` only (`ReasonWiki`) | [decide.go](../../internal/authz/decide.go), [visible.go](../../internal/authz/visible.go) |
| The question form of a read of one file of a version by its path: `PathReader.MayReadPath`, the optional property of a read scope, which the version page asks for the members a format read from a file's content (an OCI image's configuration, [formats/oci.md](../spec/formats/oci.md) Q-OCI-273); a scope without it answers no | [visible.go](../../internal/authz/visible.go) |
| A policy entry, a role binding, a membership or an owner record that names `anonymous` or `authenticated` | `Ref.IsLevelPrincipal`, `principal.LevelPrincipalNotAllowed` (422 `principal_not_allowed`); the database refuses the row (`AI009`, [00075_principal_builtins.sql](../../internal/meta/postgres/migrations/00075_principal_builtins.sql)) |

`allowedAction` asks `leveledBy` right after `content:bypass` and `content:metadata-read` and before the grants: `public` reads for every
subject without a scope (`levelAdmits`), `internal` for `Subject.Internal()` within the token scope; the decision then has the reason
`allow.visibility` and the source `visibility:<level>` (`strongerReason`: a role beats a grant beats a level). A wiki coordinate uses the wiki
level, and a wiki read refused where the artifacts read is allowed has the reason `deny.wiki`. The anonymous subject goes through the same
steps: it holds no grant, so only a level reads for it, and through a virtual repository only when the repository and every member,
recursively, are `public` (`Index.publicThroughout`, rule 6). `readShape` follows: a level that reads every package gives `ReadAll`
(`public` also under a narrowing scope), an internal one under a narrowing scope `ReadRows`. On an endpoint with exposure rules
`ReadScopeOn` answers `ReadNone` for a repository read through an addressed one no enabled rule is on (`exposesSome`), else `ReadRows`;
`Engine.TellsHolder` asks the same of a member that holds a file (`ExposureCeiling.ruleOn`): whether Quader's attestation of it is served
through the addressed repository (R-SIG-054);
`TestR_AUTHZ_035_AReadShapeAllNeverMeetsARefusedRead` and `TestR_BAS_012_ShapeAgreesWithTheDecisionPoint` hold the shape to the decision;
`TestR_AUTHZ_035_WorkedRows` are the eight rows of the spec.

### Restricted levels (W-11)

Who may *choose* a level is decided by the writes, not by the decision point: a level is read beside the grants, and the
restriction of R-AUTHZ-037 binds the services that store a level. The security view is the section "Who may open" of
[visibility.md](../security/visibility.md).

| What | Where |
|---|---|
| The settings row: `default_level` and `restricted_levels` (a check keeps the default out of the set), read in the writing transaction by `visibility.ReadRules`; `Rules.Allows`, `Rules.Highest`, `LevelRestricted` (403 `visibility_level_restricted`) | [visibility.go](../../internal/visibility/visibility.go), [00077_visibility_restricted.sql](../../internal/meta/postgres/migrations/00077_visibility_restricted.sql) |
| The settings write: `CheckPatch` (each a level, the set normalized), `Apply` (422 with the reason `restricted_default`), `ChangedEvent` (both settings before and after) | [visibility.go](../../internal/visibility/visibility.go) |
| Whether the caller is an administrator (Q-AUTHZ-283): `security-settings:write` through `Server.holds`, asked without an audit event, in `writeCaller` (repositories, `Caller.MayChooseRestricted`), `CreateProject` (`project.Input.MayChooseRestricted`), `SetProjectVisibility` and `GetVisibilityChoices` | [repositories_api.go](../../internal/api/v1/repositories_api.go), [projects_api.go](../../internal/api/v1/projects_api.go), [visibility_api.go](../../internal/api/v1/visibility_api.go) |
| A repository's levels: `levelChoice.decide` runs the order of R-AUTHZ-038 (field errors, `public_not_allowed`, the restriction); `fallBack` lowers an absent part of a create (Q-AUTHZ-286), `chosen` lets a part keep its stored level (Q-AUTHZ-285); `resolveLevels` asks the recent authentication last | [internal/repository/visibility.go](../../internal/repository/visibility.go) |
| A project's level: `chosenLevel` (create) and `SetVisibility` | [internal/project/visibility.go](../../internal/project/visibility.go) |

The cascade of a lowered project (`ProjectLowerRepositories`) and the lowering of a move (`lowerMoved`) never ask the restriction
(Q-AUTHZ-288). `TestR_AUTHZ_037_TheLevelsAWriteStores` holds the decision of a repository write, `TestR_AUTHZ_037_RestrictedLevels` in
the integration area `projects` the whole path over HTTP.

## How to

**Add a capability.** Add the constant and the entry of `allCapabilities` in [roles.go](../../internal/authz/roles.go) and
[authz.go](../../internal/authz/authz.go), put it in the columns of the roles in `roleCaps`, add the table row to
R-AUTHZ-010, then use it in `x-quader-permission`. `parseRequirement` refuses a name that is not in the list.

**Protect a new management operation.** Declare `x-quader-permission` in the document; run `make generate`; implement the
handler. The shared step runs the check before the handler.

**Protect a content operation of a format or `/files/`.** Build the `Coordinate` (the canonical path, the normalized package
name, the actions; the endpoint is the subject's), take the subject from `edge.SubjectFrom(r)` (it carries `MinEpoch` and the
endpoint), call `edge.Begin` once and decide each coordinate with the holder (`DecideOn`), and answer `decision.Err()`. For a
missing resource build the answer from `authz.NotFound()`.

**Protect a mutating operation on a package name** (the "Ownership" column of R-AUTHZ-007):

1. Decide the actions with `DecideOn` on the request's index, as above.
2. Open the commit transaction and take the package row lock; read whether the package holds a live version.
3. Call `Ownership.EnforceTx(ctx, tx, idx, sub, c, authz.OwnershipWrite{Publish: <stores a version>, FirstVersion: <held none>})`
   with the same coordinate and index; return its error, which is the 403 to answer.
4. Write the rows. The claim and its audit event commit with them.

**Add an audit event.** Register it in [events_authz.go](../../internal/audit/events_authz.go) with its delivery, flag a
type that removes access or updates an access-bearing object with `Journal: audit.JournalRevocation` and pass
`Event.Journal` from the transaction that makes the change.

**The exposure ceiling.** `Options.Ceiling` is the endpoints area's `ExposureCeiling` (wired in
[wire_exposure.go](../../internal/app/wire_exposure.go)); `evaluate` asks it for every action of a coordinate right after
the anonymous gate and before the repository lookup, on the index the request decides on. The endpoint is
`Subject.Endpoint` (`ceilingRefuses` passes it to `Admits`). The rules are rows of the snapshot
(`Snapshot.Exposure`, query `EndpointsExposureBuild`), so they follow the change area `authz` like a policy.

## Tests

| Tier | Where | What |
|---|---|---|
| Unit | [internal/authz](../../internal/authz) | `TestE1_3_AuthorizationCases` (284 cases against the compiled engine), patterns and selectors, the engine's change-log behaviour on fakes, the 422 rules, the audit, `Decision.Err`; names carry the requirement IDs |
| Unit | [internal/api/v1/authorize_test.go](../../internal/api/v1/authorize_test.go), [internal/config/authz_test.go](../../internal/config/authz_test.go) | the declaration forms, the staleness floor, `TestR_AUTHZ_010_RoleBindingsFromTheConfiguration` |
| Unit | [metadata_read_test.go](../../internal/authz/metadata_read_test.go) | `TestR_AUTHZ_011_AuditorReadsMetadataNeverArtifacts`: metadata and search allowed, artifacts, writes and unclassified reads refused, the virtual gate, the token scope, the endpoint ceiling, `Readable`; `TestR_AUTHZ_011_CapabilityIsASystemScopeItem` |
| Integration | [test/integration/authz](../../test/integration/authz) | E1.3 against PostgreSQL, the policy and role store, the reused epoch, the consistent build, E1.12 with three replicas, Valkey stopped and propagation slowed to 30 s |
| Integration | [declared_test.go](../../test/integration/authz/declared_test.go), [declared_cmd_test.go](../../test/integration/postgres/declared_cmd_test.go) | `TestR_AUTHZ_010_BindingsFromTheConfiguration` (the declared group created and bound, a repeat that changes nothing, `DELETE` 409 and `PUT` 200 over HTTP, a member synced by the real provisioner holds `admin`, a take-over, a removal that the member's next request sees, a missing user or service account and an auto-join group stop the run and apply nothing), `TestR_AUTHZ_010_TheLastDeclaredAdministratorIsRemoved` (the last declared administrator is removed), `TestR_AUTHZ_010_MigrateCommandAppliesTheDeclaredBindings` (the binary with a configuration file); `testenv.DeclareRoleBindings` runs the step as the command composes it |
| Integration, HTTP | [auditor_test.go](../../test/integration/packages/auditor_test.go) (npm, raw files) | `TestR_AUTHZ_011_AuditorReadsNpmMetadata`: an auditor bound directly and one through a declared group read documents, folder listings and the configuration, and get 404 for every download and 403 for every write. What a format's document or file is (metadata or an artifact) is its classification, which check 3 of the format contract's kit holds for every format, so the auditor's read is tested once, with npm |
| Unit | [reach_test.go](../../internal/authz/reach_test.go) | `TestR_BAS_012_ShapeAgreesWithTheDecisionPoint` (the oracle over the reach fixture: thirteen kinds of subject, three endpoints, anonymous on and off, ten repositories including remote mirrors, nested and empty virtual repositories) and `TestR_BAS_012_Shapes` (the named cases of the acceptance criteria) |
| Unit | [populate_test.go](../../internal/authz/populate_test.go), [ownership_test.go](../../internal/authz/ownership_test.go) | `TestR_AUTHZ_008_PopulateCheck` (session cookie, frozen mirror, endpoint cache fill, anonymous), `TestR_AUTHZ_015_MemberUsable` (the table), `TestR_AUTHZ_018_OwnershipRules` (rules 1, 2, 3, 6 on the read state), `TestR_AUTHZ_018_WhenOwnershipIsChecked`, `TestR_AUTHZ_018_ClaimOwners` |
| Integration | [ownership_test.go](../../test/integration/authz/ownership_test.go) | `TestR_AUTHZ_018_TwoReplicasClaimOneNewName` (a held claim on replica a, replica b's insert waiting on it, exactly one wins; a rolled-back claim; 20 pairs started at once), group owner, unclaimed with versions needs `manage`, the owner operations of R-AUTHZ-019 (pre-assignment, 409 `last_owner`, release, concurrent removals, `ci_token_restricted`, 403 for refused writes), the deletion hook through the real deletion job, the populate check and the `anonymous_populates_remote` warning on PostgreSQL |
| Integration, HTTP | [ownership_api_test.go](../../test/integration/authz/ownership_api_test.go) | `TestR_AUTHZ_019_OwnershipOperationsOverHTTP`: the four operations on two replicas through `idapi.Handler` with the replicas' engines, every answer validated against the document (the encoded name, `Location`, 409 and an `Idempotency-Key` replay, 403 whatever exists, `ci_token_restricted`, `last_owner` and release, 422, the list with its cursor) |
| Integration, HTTP | [api_test.go](../../test/integration/authz/api_test.go) on the stack of [test/integration/stack](../../test/integration/stack) (its handler is `idapi.Handler` of [test/integration/idapi](../../test/integration/idapi) with the header stand-in for authentication and the replica's own engine, so the identity, login, authorization and audit tests drive one chain) | the policy lifecycle with `ETag` and `If-Match`, merge patch, idempotent create with the epoch replayed, the 422 codes, `validate-policy`, the filters of the list, `apitest.RunContract` on `/permission-policies` over three replicas, roles and bindings with `last_admin` and a limit=1 walk, `authz/check` and `authz/me` including the `authenticated` cases of E1.3, E1.12 through HTTP (twenty parallel requests with `Quader-Authz-Min-Epoch` on two replicas, a grant and its removal, Valkey stopped), and a validator that checks every answer of every operation against the document |

Run the integration area with the shared stack:
`set -a; . .dev/integration/env; set +a; go test -count=1 -tags integration ./test/integration/authz/...`.

Not covered by tests: Valkey-assisted propagation of the authz area (the change log's own tests cover the fast path), a
PostgreSQL failover under load, and the pause-a-build hook of R-AUTHZ-028's acceptance list (the monotonic install rule is
unit-tested on the fakes).
