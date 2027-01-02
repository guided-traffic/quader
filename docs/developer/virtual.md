# Virtual repositories: members, deploy target, pin rules, claims and routing

The caller-independent part of virtual repositories ([R-REPO-017](../spec/repositories-and-proxy.md) to R-REPO-023,
R-REPO-048): which repositories a virtual repository lists, which of them take part in a request, which local
repository owns a name, and the API that edits the claims. Code: [internal/repository](../../internal/repository/)
(the files in the table below), the statements in [queries/virtual.sql](../../internal/meta/postgres/queries/virtual.sql)
and [queries/claims.sql](../../internal/meta/postgres/queries/claims.sql), the handlers in
[claims_api.go](../../internal/api/v1/claims_api.go). The resolution itself (per-caller steps, tiers, the merged
metadata, the shadowing check, the explanation API) is the virtual engine of [R-REPO-019](../spec/repositories-and-proxy.md)
and R-REPO-020, in [internal/virtual](../../internal/virtual/); its sections start at [The virtual engine](#the-virtual-engine).

What the two packages hold: the model and its validation, the routing and the claim index, the auto claim of a first publish, the
claims API, the detach of R-REPO-013, the grant index reading the members from their rows, and the engine: the plan, the
tiers of an artifact, the merged-metadata cache, the shadowing check, the deploy target and the explanation API, the binding of the
proxy engine to the engine's `Remotes` seam ([below](#binding-the-proxy-engine)), and npm as the first format with package names and a
virtual class ([npm.md](npm.md#remote-and-virtual-repositories)), and the model of nested virtual repositories (R-REPO-018,
[below](#nested-virtual-repositories)) with its resolution. The engine's own tests use a format registered in a test
catalog and the fakes of [virtualtest](../../internal/virtual/virtualtest/); npm's virtual class is tested in
[test/integration/npm](../../test/integration/npm/).

The member editor of the UI (R-UI-022, a tab of the repository screen) patches `virtual.members` and `virtual.deployTarget` with the loaded `ETag` and explains a path through `GET …/resolution`; see [web-ui.md](web-ui.md#the-member-editor-the-general-settings-and-the-banner).

## Files

| File | Responsibility |
|---|---|
| [virtual.go](../../internal/repository/virtual.go) | `VirtualSettings`, `Pinning`, `PinRule`; the rows of a virtual repository (`virtualRel`) and how they are read (`loadVirtualRels`), rendered into the document and linked into the snapshot (`linkVirtual`); `Repository.Virtual`, `Members`, `DeployTarget` |
| [members.go](../../internal/repository/members.go) | the checks that need PostgreSQL (`resolveVirtual`: member exists, of the virtual repository's format (any format where `AnyFormatMembers`, but a virtual member always of the own format), not being deleted; a member of `upstream` is a preset repository that is not retired, `checkMember`, `memberFacts`; the Debian key check of a Debian virtual repository; deploy target local; the warnings `dependency_confusion_unprotected` and `member_inactive`), the replace of the rows (`writeVirtual`), the detach of a deleted repository (`detachReferences`) |
| [effective.go](../../internal/repository/effective.go) | nested virtual repositories (R-REPO-018): `memberGraph.expand` (the effective members with their chain), `nesting.check` (`virtual_cycle`, `virtual_too_deep`), `checkNesting`, `effectiveMembers`, `graphOfRels`, and the locks (`lockMembership`, taken by `lockForCreate`, `lockForWrite` and `lockForDelete`; `lockVirtualSave`, `lockVirtualSaves`) |
| [validate_virtual.go](../../internal/repository/validate_virtual.go) | `AnyFormatMembers` (a format whose protocol is `/files/`, Q-REPO-543); the rules a document decides alone (`validateVirtual`: duplicates, a bare key or `upstream/<key>` and no other qualified name, not a key twice across the two projects, the deploy target among the members, pin-rule shape, no pin rule where `AnyFormatMembers`) and the warning `pattern_unscoped_only` (`warnUnscopedOnly`) |
| [placeholder.go](../../internal/repository/placeholder.go) | members of the built-in project `upstream` (R-REPO-071, R-REPO-072): `MemberRef` (how a member is written), `Repository.Placeholder`, the sentences of a placeholder's 404 (`PlaceholderSentence`, `PlaceholderNotFound`) |
| [pins.go](../../internal/repository/pins.go) | the set of claim and pin-rule patterns, by their literal (`patSet`), and the pin index of one virtual repository (`pinIndex.best`) |
| [claims.go](../../internal/repository/claims.go) | `ClaimPattern` (the two admitted forms, specificity, overlap), the claim index (`claimIndex`), and the API service: `Service.Claims`, `Service.PutClaims` |
| [claims_record.go](../../internal/repository/claims_record.go) | The record of a change of claims: `recordClaims`, the data of `repository.claims_changed` and its journal entry, and `cutClaims`, which cuts a change between two claims (`claimUnit`) into as many events as the bounds of one ask for (Q-REPO-5220) |
| [reservations.go](../../internal/repository/reservations.go) | A claim's reservation (R-AUTHZ-018 rule 1): its owners (`ClaimOwner`, `namespace_claim_owners`), their resolution through the caller's `OwnerResolver` (authz's `ResolveReservationOwner`) with each 422 at its owner's pointer, the difference of a replace (`diffReservations`), and the warnings `reservation_names_owned` (`namesOwned`, by the key of a name's spellings, `catalog.NameFold`) and `reservations_inert`. The claim index does not hold reservations: the ownership check reads them in the writer's transaction |
| [journal_replay_reservations.go](../../internal/repository/journal_replay_reservations.go) | The replay of a reservation created and an owner removed (R-AUTHZ-031): only onto a claim that is no reservation in the restored database, only owners it holds |
| [routing.go](../../internal/repository/routing.go) | `Routing`: `Route` (`routeAnyFormat` where `AnyFormatMembers`), `RemoteRefused`, `RoutedMembers`, `CoveredByOwnClaim`, `ClaimsFor`, `ExposureSet`, `AutoClaim`. One member is decided in one place, `decideMember` (`decideAnyFormat`), for the route and for `RoutedMembers` |
| [ruling.go](../../internal/repository/ruling.go) | which pin rule or claims decide a name for one member: `ruleFor`, and `pinFor` of a nested repository's rules; a member in which the name has two spellings is decided by a rule on either (Q-OCI-37920). Every reader of a pin rule or a claim goes through them |
| [claims_api.go](../../internal/api/v1/claims_api.go) | `GET` and `PUT /api/v1/projects/{projectKey}/repositories/{repoKey}/claims` |
| [app/wire_virtual.go](../../internal/app/wire_virtual.go) | `wireVirtual`, the step after `wireRepository`: builds `Routing` on the repository area's snapshot reader; the result is `virtualArea.routing` |

## Where the data lives

- **Members, deploy target and pin rules are rows** (`virtual_members`, `virtual_deploy_targets`, `virtual_pin_rules`,
  `virtual_pin_members`; Q-REPO-104). `repositories.config` keeps only `virtual.mergedMetadataTtlSeconds`; `marshalConfig` writes
  that form and `marshalFull` the complete document, which is what an update compares to find the changed members. The
  foreign keys are `ON DELETE RESTRICT` on the member side, so a listed repository cannot be deleted.
- **Reads render the document** from both (`Service.Get`, `List`, `Create`, `Patch` all go through `stored`, which loads
  `loadVirtualRels` in the same transaction). A pin rule's members come back in the order of the member list.
- **Claims are rows of `namespace_claims`**, revisioned by `repositories.claims_version`. Patterns are stored in the folded
  form of the format's name rule.
- **The grant index reads the same rows**: `authz.Snapshot.VirtualMembers` and `DeployTargets` are read in the snapshot of the
  index build (`AuthzBuildVirtualMembers`, `AuthzBuildDeployTargets`), so `members` and `deployTarget` of a `repoInfo` come from
  there and not from the document. Each member is named with its own project (`member_project`), so a member of `upstream`
  is `upstream/<key>` in the index as in the snapshot: the scope lift of Q-AUTHZ-163 (`Index.reaches`), the anonymous rule 6
  (`publicThroughout`), a listing through the virtual repository (`addressedReaches`) and a Bastion's reach follow it
  ([permissions.md](../security/permissions.md#a-well-known-member-read-through-a-teams-virtual-repository)).
- **A member is written as the member list writes it**: a bare key for a repository of the virtual repository's own project,
  `upstream/<key>` for a repository of the built-in project (R-REPO-071, Q-REPO-381). `ListVirtualMembers` and
  `ListVirtualPinMembers` compute that form (`member_key`), so the document, the pin rules, `Repository.Virtual()` and the journal
  entries of R-REPO-061 carry it; `MemberRef(project, name)` is the same rule in Go, which routing uses to match a pin rule's member.

## Nested virtual repositories

A virtual member is of the own format (`checkMember`). A save of a virtual repository takes `pg_advisory_xact_lock(4, 1)`
(`cluster.ConfigVirtualMembership`) before it locks any repository row, so two saves run one after the other (Q-REPO-583); a change of
another repository whose shadowing check compares the routing takes the same lock (`lockSerial`, Q-REPO-166360). Then, still
before its row, a save takes the repository locks (category 5) of the saved repository and of every virtual repository above it
exclusively (`lockVirtualSave`), and before the members' rows those of the members it adds (`lockAddedMembers`): the step of a first
publish shares the locks of its repository and of the virtual repositories above it, so it and the save are ordered, and a first
publish below none of them waits for nothing the save holds (Q-REPO-624). A delete takes the same locks before the repository's row
(`lockForDelete`): a virtual repository's delete those of its save, the delete with detach of a repository that virtual repositories
list those of a save of each of them (`ReferencingVirtualIDs`, read without a lock; `lockedDelete.check` runs the delete again when the
row shows one it did not lock). A batch takes these locks for all its entries first ([batch_locks.go](../../internal/repository/batch_locks.go)). Under the
lock, `checkNesting` reads the stored members below each new virtual member (`ListVirtualEdgesBelow`) and the chains above the saved
repository (`ListVirtualEdgesAbove`), both recursive queries of [virtual.sql](../../internal/meta/postgres/queries/virtual.sql), and
refuses a member that reaches the saved repository (`virtual_cycle`) or makes a chain longer than `max_virtual_depth`
(`virtual_too_deep`, Q-REPO-581), each at `/virtual/members/<i>` and as the top-level code (Q-API-554).

```mermaid
sequenceDiagram
  participant A as save of npm-x (replica a)
  participant B as save of npm-y (replica b)
  participant PG as PostgreSQL
  A->>PG: pg_advisory_xact_lock(4, 1)
  B->>PG: pg_advisory_xact_lock(4, 1) (waits)
  A->>PG: edges below npm-y, above npm-x: no cycle; write; commit
  PG-->>B: lock granted
  B->>PG: edges below npm-x reach npm-y: virtual_cycle; roll back
```

`virtual.effectiveMembers` is computed on every read, never stored (Q-REPO-582): `stored` reads it with `effectiveMembers`, `List`
from the rows it holds (`graphOfRels`).

The resolution reads the same expansion from the snapshot. `linkVirtual` links every virtual repository's direct members first and
then expands each (`virtualState.link`): `Members()` is the flat list of local and remote repositories, and `chainOf` the nested
virtual repositories each was reached through. A nested repository that is disabled or being deleted is not entered. Everything that
asks `Members()` (the engine's plan, every format, the vulnerability scope) therefore sees no nested repository; what has to apply
the chain's rules reads the chain:

```mermaid
flowchart LR
  snap["linkVirtual: direct, then link()"] --> eff["Members(): flat list"]
  snap --> chain["chainOf(member) / Through(member)"]
  chain --> route["routeOf: chainAdmits, chainPinsOut, remoteRefused"]
  chain --> keeps["keptFromMember: exclude patterns, pin rules"]
  chain --> fmt["npm and NuGet search: patterns on the chain"]
  idx["authz linkChains"] --> gate["nestedGateShut: read on each nested repository"]
  gate --> one["nestedGateRefuses: a single read"]
  gate --> list["ReadScopeOn, CompileRows: a listing"]
  idx --> reach["reaches: below, computed once"]
```

The grant index computes its own chains from its rows (`linkChains` of [index.go](../../internal/authz/index.go)), the same walk,
so the gate of each nested repository is asked on the path the routing takes. The readers that run in a transaction ask PostgreSQL
with recursive queries: `MembershipsOfMember` (the shadowing basis and its confirmation, Q-REPO-589), `ListOtherClaims`, `ListOtherClaimsOfName`,
`LockRepositoriesByKeys` (a save locks the effective members of itself, of every repository above it and of the virtual members it
names), `CountUpstreamListedBy` and `UpstreamListedByNames` (Q-REPO-590) and `DebVirtualsOfMember`. R-REPO-018's Built line has the
table of every reader.

## Change areas and caches

| What changes | Written by | Area | Seen through |
|---|---|---|---|
| Members, deploy target, pin rules, `mergedMetadataTtlSeconds` | `Service.Create`, `Patch`, `Replace` (the update bumps `config_version`) | `repo_config` | the repository snapshot (`Repository.Members()`, `Virtual()`), the grant index |
| Pin rules | the same write, additionally | `claims` | the snapshot is the reader; the area is notified so everything that routes reads one area |
| Claims | `Service.PutClaims`, `Routing.AutoClaim`, the delete job (when the row of a repository with claims goes) | `claims` | the claim index (`claims` cache, `cache.Registry`), filled under the fill rule of R-ARCH-018 |
| A detach | `detachReferences` in the transaction that marks the repository for deletion | `repo_config` (one event per virtual repository) and `claims` | as above |

The snapshot carries, per virtual repository, the direct member `Repository` values in list order, the effective members with
their chains, the deploy target and the pin index; per repository `keys` (id to key) and `containing` (the id of a repository to
every virtual repository that reaches it, through nested ones included). The claim index is a
second cache because a claim write is frequent (every first publish) and must not rebuild the snapshot. It holds ids only, and
`Route` resolves them through the snapshot of the same call. Both work without Valkey: the PostgreSQL change log carries every
change within `cluster.epoch_poll_interval` (tested with two in-process replicas and no Valkey client in
[test/integration/repository](../../test/integration/repository/)).

## Routing API for the virtual engine

`Routing` is built by `repository.NewRouting(RoutingOptions{Runner, Reader *SnapshotReader, Catalog, Caches, Notifier, Recorder, RemoteRefusal func() bool, SafetyTTL, Log})`.
In the app it is `virtualArea.routing`: `wireFormats` and `wireVirtualEngine` take the area as a typed input, and the Debian
virtual class reads it with `part[virtualArea](a.parts)`; the shell profile, which has no PostgreSQL, builds no virtual area. Every method is caller
independent: stored configuration only, never a permission.

```go
type RouteRequest struct {
	Name string // normalized package name or routing name; "" for a request without one
	Path string // canonical path, for formats whose patterns match paths
}
type Route struct {
	Admitted bool                // V's own patterns admit the request (step 1: else 404)
	Members  []Repository        // taking part, in resolution order
	Dropped  map[string]string   // member key -> DropDisabled | DropNotAdmitted | DropPinnedOut | DropClaimedElsewhere | DropRefusedClaimed
	Decision RouteDecision       // {Kind: DecidedByPin|DecidedByClaim|"", Pattern, ClaimedBy []string}
	Placeholders []Repository    // members of upstream that are not active and would have been kept (R-REPO-072)
}
func (rt *Routing) Route(ctx context.Context, virtual Repository, req RouteRequest) (Route, error)
func (rt *Routing) RemoteRefused(ctx context.Context, remote Repository, name string, via *Repository) (bool, error)
func (rt *Routing) RemoteRefusals(ctx context.Context, remote Repository, via *Repository) (func(name string) bool, error) // for many names: the claims read first, then in memory
func (rt *Routing) RoutedMembers(ctx context.Context) (func(virtual, member Repository, name string) bool, error) // is a request for the name put to the member: what the package and finding pages name (Q-REPO-234560)
func (rt *Routing) RefusesSome(ctx context.Context, remote Repository) (bool, error) // can RemoteRefused refuse any name of it now
func (rt *Routing) CoveredByOwnClaim(ctx context.Context, local Repository, name string) (bool, error)
func (rt *Routing) ClaimsFor(ctx context.Context, format, name string) ([]ClaimMatch, error) // most specific first
func MostSpecificClaims(matches []ClaimMatch) []ClaimMatch
func (rt *Routing) ExposureSet(ctx context.Context, local Repository, name string) ([]Exposure, ShadowBasis, error) // R-REPO-048 pairs (V, R), what they were read from
func (rt *Routing) AutoClaim(ctx context.Context, tx meta.Tx, local Repository, name string, origin NameOrigin, by Caller, checked ShadowBasis) (AutoClaimResult, error)

func (r Repository) Virtual() (VirtualSettings, bool)   // members (keys), deploy target key, merged TTL, pin rules
func (r Repository) Members() []Repository              // the member repositories in list order
func (r Repository) DeployTarget() (Repository, bool)   // R-REPO-021
```

`RefusedNames` ([refused_names.go](../../internal/repository/refused_names.go)) states what `RemoteRefused` answers for every name of a remote
as factors of a row decision (`internal/rowfilter`), for the statements of the package view (Q-REPO-18850). A virtual repository that
reaches the remote through nested ones gives each expression two factors, its own rule hands the name down and a rule on the way names the
remote (`liftsThrough`, Q-REPO-588); past three such repositories a further one gives the second alone, which shows a name more and hides
none that is served.

`DropRefusedClaimed` is a remote member that `remoteRefused` refuses the name through the virtual repository, with
`proxy.claims.remote_refusal` on: of a virtual repository of any format by the member's own package name (`decideAnyFormat`, Q-REPO-738), else
below a nested one that a pin rule hands the name to while no rule names the remote (`decideMember`, Q-REPO-588). So no route holds a remote
that refuses the name.

`Route` implements R-REPO-019 steps 2, 3 and 5. A member is dropped as `disabled` when it is disabled or being deleted,
as `not_admitted` when its include and exclude lists do not admit the request (name patterns match the normalized name, path
patterns the path; a request without a name is admitted), as `pinned-out` when the pin rule that the name selects does not
list it, and as `claimed-elsewhere` when a claim in effect in V covers the name and the member is not among the repositories
with the most specific claim. A pin rule decides before claims. `Dropped` holds one reason per member, the first in this order, for the explanation. What the pin
rule or the claims say of a member stands beside it in `keptOut`, whatever a pattern says, and the search guard (`keptFromMember`) reads that, never `Dropped`.
A claim is in effect in V when its scope is `global`, or its repository is a member of V. If a claim decides and no member is left, the answer is 404 and no remote member is asked: the
engine must not consult the cache or the upstream for it. A name that the format's name rule cannot fold (`NormalizeName` answers `!ok`) is no name of the
format and fails closed: `Admitted` is false, the remote members are dropped as `not_admitted`, no claim or pin is looked up as written (the unfolded
spelling would miss the claim on the folded form), `RemoteRefused` answers true whatever `proxy.claims.remote_refusal` says, `CoveredByOwnClaim` is false (so the
shadowing check asks) and `ClaimsFor` returns nothing (Q-REPO-123, `TestR_ARCH_008_AnUnfoldableNameFailsClosedInRouting`). The members left are ordered priority members first when the format
declares `PriorityMembers`, else in list order. Per-member `read`, the cache-fill check, the tiers and the merge belong to the
engine and follow `Route`.

`Route` takes the member `Repository` values from the snapshot of the `virtual` it is given, so pass a value that came from
`Reader.ByName` or `List`; a `Repository` from `Service.Get` has no resolved members. `Admitted` is false when the virtual
repository's own patterns refuse the request.

## Members of the project `upstream` and placeholders

A virtual repository lists repositories of its own project and of the built-in project `upstream` ([wellknown.md](wellknown.md),
R-REPO-071, R-REPO-072). What that changes here:

| Step | What a member of `upstream` gets | Where |
|---|---|---|
| Document rules | `upstream/<key>` is a member and a pin member; any other qualified name, the own project's included, is `key`; a key of the own project beside `upstream/<the same key>` is `duplicate` (Q-REPO-401); a deploy target is a bare key | `validateVirtual`, `upstreamMemberKey` |
| Rows | `LockRepositoriesByKeys` locks the members of both projects `FOR SHARE` in one statement, in id order, and reads the row of `upstream_repository` beside each member of `upstream` | `resolveVirtual` |
| Validation | a preset repository of the format that is not retired (a retired one the stored document lists stays); a system repository is "used by Quader only"; one that is not active is accepted with `member_inactive`, whose detail names it and its state | `checkMember` |
| Route | a placeholder (`Repository.Placeholder`: a preset repository of `upstream` that is not `active`) is dropped as `disabled`, and a system repository named by a row anyway too; a placeholder that steps 2 and 3 would have kept had it been active (its patterns, the pin rule, the claims) is listed in `Route.Placeholders` | `routeOf`, `takesNoPart` |
| Pin rules, remote refusal, search filters | a rule names the member as written, so `upstream/npmjs` and a repository `npmjs` of the own project are told apart | `MemberRef` in `routeOf`, `remoteRefused`, `keptFromMember` |
| Shadowing check, auto claim | a placeholder is not in `Route.Members`, so the exposure set skips it | `ExposureSet` |
| Move | only members of the source project are `member` references (Q-REPO-389); the guard AI007 of migration 00086 agrees | `ProjectRepositoryReferences` |
| Journal | a removed member of `upstream` is in `membersRemoved` by its ID with its qualified name, and is replayed by the ID | `refOf`, `qualified` |

The 404 of a name only a placeholder would have been asked for is the engine's ([below](#a-placeholder-in-the-engine)). The
switch of a well-known repository is a `repo_config` change like every write of a repository, so the snapshot of every replica
resolves through the member from the next request after the switch-on, within `cluster.epoch_poll_interval`, with no write to the
virtual repository (R-REPO-072: measured 0.3 s with a poll interval of 300 ms in
[virtual_members_test.go](../../test/integration/upstream/virtual_members_test.go)).

`AutoClaim` is called inside the publish transaction of a local repository whose format supports claims, after the package row
is locked and the ownership claim has been made. It returns an error only for a name the format rejects or a database failure,
never to refuse a publish. Its result is the detail `claim` of the deploy's audit event (`PublishGuards` of
[publish_guards.go](../../internal/audit/publish_guards.go)). Its `origin` says whose name it is: `OwnName`, or `FetchedName` for a copy
of a version a remote fetched (`IsUpstreams` of [items/copy.go](../../internal/items/copy.go), Q-REPO-5380).

| `Reason` | Meaning | `claim` in the deploy event |
|---|---|---|
| (`Created` is true) | the exact claim `Pattern` was inserted, `claims_version` moved, `repository.claims_changed` (source `auto`) recorded, `claims` notified | `created "<pattern>"` |
| `disabled` | `local.autoClaim` is false, or the format has no claims | `disabled` |
| `covered` | a claim of the repository, of either scope, already covers the name (also a concurrent first publish that inserted it) | `covered` |
| `skipped` | a claim of another repository is in effect in a virtual repository that contains this one: a `members` claim of a repository that shares a virtual repository with it, or a `global` claim while it is a member of any virtual repository | `skipped` |
| `limit` | the repository holds `MaxAutoClaims` (10,000) automatic claims; the manual ones count apart (`MaxClaims`, 1,000; Q-REPO-747) | `limit` |
| `fetched` | the claim would have been created, and the name is a fetched version's (`FetchedName`): nothing is written, and the exposure is confirmed as for every first publish | `fetched` |

The decision reads the committed claims in `tx` with no lock (`AutoClaimState`, and for a virtual member the other repositories'
claims); a claim the transaction decided earlier counts as the repository's own. A `Created` claim is written by a pre-commit step
(`writeAutoClaim`), which takes the locks of
[Q-REPO-285](../spec/repositories-and-proxy.md#q-repo-285--the-decision-of-an-auto-claim-takes-the-auto-claim-configuration-lock-for-a-virtual-member-and-the-row-of-the-repository)
and checks the decision again
([Q-ARCH-1118](../spec/architecture.md#q-arch-1118--a-row-every-publish-writes-is-taken-in-the-pre-commit-step-and-a-decision-on-it-is-checked-there));
the first publishes into one repository share every lock of the step and wait for each other only from the raise of
`claims_version`, in the stage of the repository's rows, to the commit
([Q-REPO-624](../spec/repositories-and-proxy.md#q-repo-624--the-first-publishes-into-one-repository-share-their-checks-and-raise-the-claims-version-last)):

| Step | Where | Lock | Reads |
|---|---|---|---|
| decide | the publish's body (`AutoClaim`) | none | `AutoClaimState`: `claims_version`, membership, the manual patterns, whether the exact claim of the name exists, the number of automatic claims; for a member `ListOtherClaimsOfName`, which reads no other automatic claim (`autoClaimCovered`) |
| check | pre-commit, stage of the work (`writeAutoClaim`) | `lockFirstPublish`: `(4, 5)` shared, then the repository locks (category 5) of the repository and of the virtual repositories above it (`VirtualsAbove`) shared, those of the format above a repository the transaction writes an auto claim into exclusively, read again until a read finds none it does not hold; then the lock of the repository's settings shared and its row `FOR KEY SHARE` (`holdSettings`: `HoldRepositoryForPublish`, with `claims_version` and the count of the automatic claims) | `checked` confirmed (see below), then (`checkOthersUnderLocks`) a new member runs again and, for a member, the other claims; `AutoClaimState` when `claims_version` is not the one the decision read; `InsertAutoClaim`; for a member, whether another local repository stores the name (`OtherLocalStoresName`) |
| raise | pre-commit, stage of the repository's rows (`raiseAtCommit`, once per transaction and repository) | the repository row `FOR NO KEY UPDATE` by `RaiseClaimsVersion` (by the number of claims), to the commit | the count of the automatic claims (`CountAutoClaims`) when other first publishes raised the version since and the limit could be passed; the job `vuln-claimed-names` for the names another local repository stores ([Q-VULN-401](../spec/vulnerability-scanning.md#q-vuln-401--a-change-of-where-a-claim-is-in-effect-queues-the-claimed-names-in-its-own-transaction)); `recordClaims` per claim (audit with its version, journal, `claims` note) |
| confirm | pre-commit, stage of the work (`confirmExposure`), when nothing is written (`disabled`, `covered`, `skipped`, `limit`), once per transaction and repository | `lockFirstPublish`, then `holdSettings` | every `checked` of the transaction confirmed; where one does not hold, a claim of the repository that covers the name approves it: one this transaction writes, the name's exact claim or a manual one (`AutoClaimState`). It asks for the claims that cover its names, never for the repository's list |

A check that fails returns `meta.ErrConcurrentChange` and `meta.InTx` runs the publish again, which then decides `covered`,
`skipped` or `limit`; two replicas publishing the same new name insert one claim and move the revision once. The reads under
the locks see every membership change: every save of a virtual repository takes the repository locks of the repository, of the virtual
repositories above it and of the members it adds exclusively, one of which the step shares, so it committed before the step or waits
for the publish. Two auto claims into members of one virtual repository take its lock exclusively and run one after the other; first
publishes into repositories that share no virtual repository take no lock in common but `(4, 5)` shared. Until the
transaction commits, `res.Created` is the decision, not a row: the formats' hooks only record `res.String()` in the audit event.
`CoveredByOwnClaim` and `ExposureSet` are the two inputs of the shadowing check (R-REPO-048) and
read the replica's index and snapshot; they run before the transaction. `checked` is the `ShadowBasis` the check's `ExposureSet`
read, which the formats' host keeps per request and name (`noteShadowCheck` in [formathost/state.go](../../internal/formathost/state.go))
and hands to `AutoClaim`; the zero basis when no check of the name ran or a claim of the repository covered it. The step confirms it
under the locks (`committedExposure.confirms`):

| `checked` holds | Read again under the locks | Ordered with the step by |
|---|---|---|
| each virtual repository that lists the repository, with its member ids | `MembershipsOfMember` (only those with a remote member count) | the repository locks of the virtual repositories above the repository and of the repository, which every create and update of a virtual repository takes exclusively for itself, those above it and the members it adds (`lockVirtualSave`, `lockAddedMembers`), as does the replay of a narrowing (`lockNarrowing`) |
| its `config_version` | the same statement | the same |
| the repository's `config_version` | `HoldRepositoryForPublish` | the lock of its settings (category 9), which its update takes exclusively |
| each remote member's `config_version` | `HoldExposureRowsForPublish`, `FOR KEY SHARE`, after the locks of their settings shared, both in id order | the lock of the member's settings, which its update (patterns, switch) takes exclusively; a write of several (**Switch all on**) takes them in id order first (`lockUpstreamRows`) |
| the claims of other repositories that decided the name (`Route.claims`) | `ClaimsStillHeld`: pattern and scope | `(4, 5)`, which `PutClaims` and the replay of claims take exclusively first |
| the repositories of those claims, active | the same statement as the remote members (`committedExposure.owners`): `lifecycle` | the same lock, which the delete takes exclusively (Q-REPO-530) |

With no virtual repository with a remote member listing the repository nothing past the memberships is read. What does not hold
refuses the publish with `errExposureChanged` (503 `shadow_check_unavailable`, `Retry-After: 1`), not `meta.ErrConcurrentChange`: the
check is outside the transaction, so only the client's next attempt runs it again on the new configuration.

`ClaimsFor` is the lookup by normalized name for engines that need the claimants (the search and audit-forwarding filters of
R-NPM-033 withhold every name any claim or pin rule covers).

## Claims API

| Operation | Declaration | Behavior |
|---|---|---|
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/claims` | `read` on the repository | the manual claims sorted by pattern (byte order) and `auto` with `count` and `limit`, `ETag: "<claims_version>"`, `304` on `If-None-Match`; `include=auto` lists the automatic claims among them, with the tag `"<claims_version>-auto"` (`claimsView`); `release=<name>` adds `released` without a tag: who serves the name once its automatic claim is removed, from `Resolver.ReleasedName` over `Routing.ExposureWithoutClaim`, for a holder of `manage`; a repository that cannot hold claims answers an empty list. `readsRepositoryConfiguration` decides whether a reservation carries its owners; without them they are `null` and the tag is `"<claims_version>-reader"` or `-reader-auto` (Q-API-629) |
| `PUT /api/v1/projects/{projectKey}/repositories/{repoKey}/claims` | `manage` on the repository, `x-quader-if-match: required` | replaces the manual set; `removeAuto` lists automatic claims to drop; 428 without `If-Match` (the shared step), 412 with `currentEtag` when stale; the tag of either form with the owners is taken (`claimsPrecondition`) |

`Service.PutClaims(ctx, caller, key, pre, in, guard)` runs in one transaction. On plain reads it compares `claims_version`, counts the two
lists and checks every pattern and scope (`readClaimsWrite`: `invalid_pattern`, `invalid_value`, `out_of_range`, `not_applicable`). Then
under `(4, 5)` and the row `FOR NO KEY UPDATE` (`LockRepositoryForClaims`, which a publish's key share does not hold back): compare
`claims_version` again, check the removals and the owners of the reservations, each reference resolved once (`resolveReservations`), call `guard` when the request adds, keeps,
narrows or removes a global claim, write (one statement over arrays for each kind of row: `DeleteClaims`, `UpsertManualClaims`, `DeleteClaimOwners`,
`SetClaimsReserved`, `DeleteClaimOwnersByID`, `InsertClaimOwners`), bump
`claims_version`, record `repository.claims_changed` (with its journal entry) and notify `claims`. The handler passes
`Server.globalClaimGuard`, which asks the request's access holder for `repositories:write-config` (Q-REPO-105). A write that
changes nothing keeps the revision and records nothing. The response carries the warning `claim_overlaps` for a manual claim that
overlaps a claim of another repository which is in effect together with it; its text does not name the other repository.
An update that clears `disabled` of a local repository asks the same of its stored manual claims (`warnClaimsOverlap`, called by
`updatedDocument`) and answers the warning once, at `/disabled`.

## Across a restore

A restore to a point before a claim or a pin rule would let the name fall through to a remote member again, so the changes that
protect a name are copied into the revocation journal (R-REPO-061, R-REPO-023). `recordClaims` records
`repository.claims_changed` with an entry on every claims change, in several events when one would not hold it, each entry complete
in itself: `{repositoryId, key, source, added, reserved, ownersRemoved}`, where `added` holds the
claims that were created and those widened from `members` to `global` (`diffClaims` returns them as `journaled`, apart from the
`added` of the event's details) and is empty for a removal or a narrowing. The auto claim of a first publish
(`Routing.AutoClaim`) records it too, which is the case that matters most: a restore loses the package and its claim together.
A pin rule added, a member taken out of a rule or of the member list, and `local.autoClaim` switched on are parts of
`repository.narrowed` ([repositories.md](repositories.md#narrowings-in-the-revocation-journal)).

The replay of the claims event (`replayer.claims`, [journal_replay.go](../../internal/repository/journal_replay.go)) creates each
added claim without a creator and bumps `claims_version`. An auto claim follows the rule of a first publish
(`autoClaimCovered`, the function `Routing.AutoClaim` asks) and is not created where another repository's claim
in effect covers the name; a manual claim that overlaps one in effect together with it (the condition of `claim_overlaps`) is
created and its repository disabled. The replay of a member removal disables the virtual repository when the removed local member
holds a `members` claim and any other member stays (`replayer.membersRemoved`, `JournalMembersClaimHolders`); a pin rule is added
only where no claim in effect and no other restored rule overlaps its pattern (`pinOverlaps`). The limits do not stop a replayed claim (a dropped claim leaves a name unclaimed); an entry that
created a claim and leaves its repository above the limit of one kind is printed with a warning (`aboveClaimLimit`). An auto claim must be one exact name of scope `members`, and an entry without `added` is skipped.

## Patterns

A claim or pin-rule pattern is an exact name, or a literal (possibly empty) followed by one trailing `*` or `**`
(`ParseClaimPattern`); everything else is `invalid_pattern`. It has at most 1,024 bytes (`MaxClaimPatternLength`, the bound of every
pattern), and so has every format's name, so each name can be claimed (Q-REPO-746). The pattern is folded with the format's name rule
before it is parsed and stored (`parseFolded`) and matches what the matcher of permissions and include lists matches (R-AUTHZ-005), by
comparing the literal: `*` stops at `/`, so a bare `*` claims unscoped names only. Specificity is `rank()`: exact beats prefix,
a longer literal beats a shorter one, `*` beats `**` at an equal literal. `TestMostSpecificIsTotal` checks over every pattern and name
of a small alphabet that two different patterns that cover a name never rank equal.

The index (`patSet`) asks for the name's prefix once per length its literals have:

```mermaid
flowchart LR
  N["name<br/>@acme/billing-api"] --> L["each literal length<br/>up to the name's, ascending"]
  L --> M["map: prefix of that length<br/>→ its patterns"]
  M --> C["ClaimPattern.Match:<br/>exact · no / after * · any after **"]
  C --> R["the highest rank() decides"]
```

| 1,000 claims of | Memory | Built in | A match |
|---|---|---|---|
| 30 bytes | 0.1 MiB | 0.8 ms | 0.1 µs |
| 256 bytes | 0.4 MiB | 5.6 ms | 0.1 µs |
| 1,024 bytes | 1.5 MiB | 21 ms | 0.2 µs |

A name of 1,022 bytes under 1,000 nested prefixes takes 0.10 ms, one that matches none of 1,000 lengths 0.02 ms (measured once on
2026-12-24, `darwin/arm64`).

Every change of a claim makes each replica load the index again (`ListNamespaceClaims`, `buildClaimIndex`), which `MaxAutoClaims` follows
from: one full repository stays in the low tens of milliseconds (medians, measured once on 2026-12-24 on a loaded `darwin/arm64` host,
names of about 40 bytes).

| Automatic claims in the installation | Read | Built | Together |
|---|---|---|---|
| 10,000, one full repository | 14 ms | 14 ms | 27 ms |
| 100,000, ten full repositories | 88 to 188 ms | 137 ms | 0.25 to 0.3 s |

`AutoClaimState` of a repository with 10,000 automatic claims takes 3 ms. `ListOtherClaimsOfName` reads the claims of the other
repositories through an index each ([database.md](database.md#the-claims-that-can-cover-one-name-00396)).

## Deleting a repository

`DeleteTx` calls `detachReferences` before it marks a repository for deletion, a nested virtual one included. Without `detach` a repository that is a member, a
deploy target or a pin-rule member answers 409 `repository_referenced` naming the virtual repositories. With `detach` the same
transaction removes the references, moves the `config_version` of each virtual repository, records `repository.updated` (`changes:
["virtual"]`) and calls the hooks of an update (`Hooks.OnUpdated`) for each, and notifies `claims`. The shadowing check then compares the routing (`deleteBaseline`: a local repository's
claims; for a virtual one the names of the repositories that listed it). A pin rule that loses its last member stays and answers 404 for its names. The claims of a
deleted repository stay in effect until its row goes (so a global claim keeps protecting the names while the job runs); the job's
last transaction notifies `claims` when the repository had any, so every replica drops them within the change-log bound.

## Configuration

| Key | Default | Meaning |
|---|---|---|
| `repositories.max_virtual_members` | `100` | the most members one virtual repository lists (`out_of_range` at `/virtual/members`) |
| `repositories.max_virtual_depth` | `5` | the most virtual repositories standing inside each other, the outermost counted, 1 to 16; 1 forbids nesting (`virtual_too_deep`) |
| `proxy.claims.remote_refusal` | `true` | read by `Routing.RemoteRefused` through `RoutingOptions.RemoteRefusal` |
| `proxy.merged_metadata_cache_bytes` | `256MiB` | the size of the cache `merged_metadata` of one replica (`virtual.Options.CacheBytes`); `0` turns the cache off |
| `virtual.mergedMetadataTtlSeconds` (a repository setting) | `7200` | the period of a merged entry, `0` to `86400`; `0` keeps nothing |

## Tests

| Test | Covers |
|---|---|
| [claims_test.go](../../internal/repository/claims_test.go), [routing_test.go](../../internal/repository/routing_test.go), [validate_virtual_test.go](../../internal/repository/validate_virtual_test.go) | pattern forms, total order, claim and pin lookup, routing (claims, pins, priority, admission, the R-AUTHZ-005 matcher table through `routeOf`), remote refusal, validation, the stored form; a member that patterns refuse and a pin rule or a claim leaves out |
| [withheld_test.go](../../internal/repository/withheld_test.go) | the search guard: stems, exact names, claims and pin rules beside patterns of the virtual repository and of a nested one (R-REPO-023), microseconds |
| [anyformat_test.go](../../internal/repository/anyformat_test.go), [virtual/anyformat_test.go](../../internal/virtual/anyformat_test.go), [formathost/virtual_anyformat_test.go](../../internal/formathost/virtual_anyformat_test.go) | a virtual repository of members of every format (Q-REPO-543), rows and fakes, no database, under 1 s together: `checkMember`, no pin rule, `routeAnyFormat`, the Debian signers; the engine's route request, coordinates, tiers and explanation per member format; the bridge's `MemberDescriptors` and the serve check of the member's format |
| [placeholder_test.go](../../internal/repository/placeholder_test.go) | R-REPO-071 and R-REPO-072 as tables, no database, under 1 s: how a member is written, the document rules of `upstream/<key>`, `checkMember` per state, kind and format, the placeholders of a route under patterns, pin rules and claims, a pin rule naming `upstream/npmjs`, the sentences, the journal's qualified name |
| [virtual_members_test.go](../../test/integration/upstream/virtual_members_test.go) | the integration area `upstream`, one test of about 3 s with the test upstream of `test/npmstub` and the issuer double of `test/oidcstub`, documents of the corpus (about 1 KiB): a create with `member_inactive`, the refused qualified names, the guard AI006, the 404 with the sentence and the explanation, the switch-on, the rows 1, 3, 5, 7 and 8 of R-AUTHZ-041 with a CI token, also one whose job requested the scope `read:web/npm-all`, a service account's token and an external user's token, the journal replay of a removed member, a move with the member |
| [effective_test.go](../../internal/repository/effective_test.go) | R-REPO-018 on in-memory graphs, no database, about 0.3 s: the expansion with its chains, the first occurrence, a cycle that ends the walk, the cycle and depth faults of a member list (above, below, the limit 1), a write's `effectiveMembers` ignored |
| [virtual/nested_test.go](../../test/integration/virtual/nested_test.go) | the integration area `virtual`, about 0.8 s, up to six repositories and one published version of a few hundred bytes: R-REPO-018's two acceptance cases, `effectiveMembers` with the chain, `virtual_cycle` at its member, two concurrent saves of two replicas held behind the lock that together close a cycle, exactly one committed; the inner repository's exclude pattern and pin rule through the outer one, and a version reached through it served merged |
| [virtual/shadowing_delete_test.go](../../test/integration/virtual/shadowing_delete_test.go) | the area `virtual`, about 0.5 s each, up to seven repositories and one-version names: the shadowing check of a delete (Q-REPO-530); the delete of a virtual repository that another lists: refused by name, detached from its list and pin rule, its members' claims asked about |
| [routing_nested_test.go](../../internal/repository/routing_nested_test.go) | the routing and `KeepsAway` through a nested virtual repository (Q-REPO-588) on the in-memory snapshot, microseconds: the effective order, the inner patterns and pins, outer pins naming the nested repository or a member below, a disabled nested repository not expanded, claims, the remote refusal |
| [nested_gate_test.go](../../internal/authz/nested_gate_test.go), [e13_test.go](../../test/integration/authz/e13_test.go) | the gate at each level (R-AUTHZ-009 rule 2), the fixed rule that meets none in a read scope and the reach computed once, in memory; the same gate against PostgreSQL in the area `authz` (about 2 s for the whole test) |
| [postgres/nested_virtual_test.go](../../test/integration/postgres/nested_virtual_test.go) | the recursive queries of R-REPO-018's Built line against a nested fixture in one rolled-back transaction, about 1.6 s, no content |
| [formattest/checks_nested.go](../../internal/formats/formattest/checks_nested.go) | check 5's nested case, every format with a virtual adapter: the flat member list and the same merged answer through a nested repository, milliseconds a format |
| [virtual_test.go](../../test/integration/repository/virtual_test.go) | members and deploy target against PostgreSQL, order change on two replicas within 2 s without Valkey, detach, pin rules, warnings |
| [journal_replay_test.go](../../internal/repository/journal_replay_test.go), [journal_narrowed_test.go](../../test/integration/repository/journal_narrowed_test.go), [journal_repository_narrowing_test.go](../../test/integration/backup/journal_repository_narrowing_test.go) | the narrowings and claims of R-REPO-061: the comparison of an update, the strict reader, the writer's transaction, the replay of each step into a restored copy, the fail-closed cases |
| [claims_test.go](../../test/integration/repository/claims_test.go), [claims_http_test.go](../../test/integration/repository/claims_http_test.go) | claims service and API (428, 412, global permission), the auto claim and its skip rule, two replicas, the exposure set, the delete job |

## How to

**Call the auto claim from a format's publish.** In the publish transaction, after the version row and the ownership claim: look the
local repository up with `Reader.ByName`, call `Routing.AutoClaim(ctx, tx, repo, name, OwnName, caller, checked)` with the normalized name, put the
result in the deploy's audit event (`claim`), and do nothing else with it. Do not call it for a later version of a name of which the repository holds an own version
(`formats.OwnVersions`, Q-REPO-8610).

**Add a new pin or claim form.** Do not: both are limited to the forms for which `rank()` is total. A new form needs a new total order,
a new case of `ClaimPattern.Match` and a change of R-REPO-023.

## The virtual engine

The engine ([internal/virtual](../../internal/virtual/)) is R-REPO-019 steps 1 to 6 for one caller, the merged-metadata cache of
R-REPO-020, the shadowing check of R-REPO-048 and the explanation. It is a domain package and knows no format and no request:
what it needs of its neighbours it declares as interfaces ([Q-REPO-111](../spec/repositories-and-proxy.md)), and
[formathost](../../internal/formathost/virtual.go) turns a `formats.Request` into what the engine takes.

| File | Responsibility |
|---|---|
| [types.go](../../internal/virtual/types.go) | `Descriptor`, `Caller`, `Plan`, `Member`, `Part`, `Merged`, `Strategy`, `Tier` and the seams: `Router`, `Decider`, `Locals`, `Remotes`, `Tiers`, `Merger` |
| [engine.go](../../internal/virtual/engine.go) | `Options`, `New`, `Start`/`Stop` (the `metadata_changed` subscription), `Plan`, `planFingerprint`, `DeployTarget` |
| [internal/formathost/virtual.go](../../internal/formathost/virtual.go) | `tiers.forMember`: the request for a member of the addressed virtual repository, made with `Request.Member` so that the member's decisions (read check, populate check, revalidation) carry the addressed key (Q-ARCH-252); `virtual.RemoteCall.Addressed` is the same repository on the engine's call |
| [artifact.go](../../internal/virtual/artifact.go) | `Artifact`: the three tiers, `Quader-Resolved-From`, the 404-or-failure rule of step 7, the failure after the first byte |
| [metadata.go](../../internal/virtual/metadata.go) | `Metadata`: strategy, cache lookup and validation, `build` (one goroutine per member), `mergeFingerprint`, `firstMatch` |
| [mcache.go](../../internal/virtual/mcache.go) | the registered cache `merged_metadata`: key, entry, `weigh`, `onMergedChange`, the payload of `metadata_changed` |
| [shadow.go](../../internal/virtual/shadow.go) | `ShadowCheck`, `ShadowOutcome` and its error |
| [shadow_config.go](../../internal/virtual/shadow_config.go) | `ShadowAnswers`: the questions of a configuration change, each of which holds the remote as it is stored, and their bounds; a pair of a format whose indexes stand beside the packages asks the upstream for the index sets of the held names' first files (`hold`, `askHeld`, Q-REPO-8360) |
| [explain.go](../../internal/virtual/explain.go) | `Explain` and the `Explanation` of the API; a member of `upstream` as `upstream/<key>`, named to every caller, a placeholder with `upstreamState` |
| [metrics.go](../../internal/virtual/metrics.go) | `quader_virtual_resolutions_total`, `quader_shadow_checks_total` |
| [virtualtest](../../internal/virtual/virtualtest/) | the fakes and fixtures: repositories with members, `Rows` (package rows), `Merger` (a test format), `Remote` (a programmable remote engine), `Artifacts` (tiers), `Router`, `NewDecider` (the real decision point over a few grants) |
| [formathost/virtual.go](../../internal/formathost/virtual.go) | `NewResolver` (the `formats.Resolver` over the engine; the key of the read sets' fingerprints, `ReadSetKeyInfo`), `NewVirtualLocals` (`Locals` over the package rows and the item store) |
| [api/v1/resolution_api.go](../../internal/api/v1/resolution_api.go) | `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/resolution?path=` |
| [app/wire_virtual_engine.go](../../internal/app/wire_virtual_engine.go) | the wiring step `virtual-engine` (inputs: `infra`, `virtualArea`, `authzArea`; the item store from the files area): builds the engine as a component; `resolutionExplainer` for the API; `newVirtualEngine`, which the builder of a worker's format host calls too, with `CacheBytes: 0` (no cache, no component to start) (Q-ARCH-26810) |

### The request path

`Plan(ctx, caller, v, descriptor)` is steps 1 to 5: `Routing.Route` (patterns, pin rules, claims, order; the caller plays no part),
then `Decider.MemberUsableOn` for each member the route kept, which is the per-member `read` and the populate check
(R-AUTHZ-009 rules 2 and 3), on the request's coordinate, or without its path for a path in no package of a plan marked
`Descriptor.NameFiltered` (a document the format filters by name, its `Classify`'s `PathInfo.NameFiltered`, Q-AUTHZ-456); the
resolution explanation builds the same descriptor (`resolutionDescriptor`), so it decides each member as the request does. The plan holds the members in resolution order with `MayFill`, the number of members the caller cannot read,
and the fingerprint. The plan does not repeat the gate on the virtual repository (rule 1) nor the rule for anonymous callers (rule 6):
the coarse check of the request decided both through `DecideOn` before the format ran; `Plan` of a request that skipped it would
consult only the members the caller can read, which is safe, but would not refuse.

`Artifact(ctx, caller, plan, tiers, w)`: local members in order, then the caches of the remote members, then the upstreams of the
remote members with `MayFill`. `tiers.RemoteCached` asks the member's delivery rules (`undelivered`) before it reads the cache
([Q-REPO-2271](../spec/repositories-and-proxy.md#q-repo-2271--a-remote-members-delivery-rules-answer-before-its-cache-is-read)). A stored item that the member's format withholds (`ServeCheck` answers not found: a tombstoned
version) is a miss of its tier in the bridge's tiers ([virtual.go](../../internal/formathost/virtual.go), `tiers.servable`; Q-REPO-117). A remote member's
cached copy whose object turns out to be missing (`content_unavailable` before the first byte), or that the engine's `Cached` already answers as lost
(`proxy.IsLost`), is a miss of the cache tier too and the member's transient failure: the walk goes on to the fetch tier, which fills it again, and
the `503` is the answer when nothing serves the item, also for a caller who may not fill the member ([Q-REPO-205](../spec/repositories-and-proxy.md#q-repo-205--a-lost-item-that-cannot-be-filled-is-a-503-everywhere-and-a-fill-that-cannot-restore-it-is-not-repeated-for-5-minutes));
a local member's lost object is the answer ([Q-REPO-204](../spec/repositories-and-proxy.md#q-repo-204--through-a-virtual-repository-a-remote-members-lost-cached-copy-is-a-miss-of-the-cache-tier-a-local-members-loss-is-the-answer)).
What an error of a remote member's stored item does (`walkMisses.missed` and `passes`, `Stored` alike; `memberWalk` of
[files/download.go](../../internal/files/download.go) applies the same lists to a `/files/` read, which has no fetch tier, Q-STOR-21500):

| Error of `RemoteCached`, or of the hit before its first byte | The walk | The member's fetch tier |
|---|---|---|
| a miss (`errs.IsMemberMiss`), or an item its format holds back (`errs.IsHeldBack`) | goes on, a refusal by the rules or of a held item kept | asked |
| a lost object (`errs.ContentLost`) | goes on, the failure kept | asked: it fills the item again |
| another failure the walk names (`errs.IsMemberFailure`): its format's check of the item failed | goes on, the failure kept | not asked: the check would run again ([Q-REPO-24640](../spec/repositories-and-proxy.md#q-repo-24640--a-member-whose-check-of-a-stored-item-fails-is-passed-over-as-one-whose-fetch-fails)) |
| anything else | ends with it | – |

Each tier costs one statement
(the item lookup of the member, which carries the check's rows; `Cached` and `GateWith` for a remote member), so a file of the second member costs two ([Q-ARCH-290](../spec/architecture.md#q-arch-290--what-does-a-download-of-a-file-of-a-virtual-repository-cost-in-statements),
[download-statements.md](download-statements.md)).
The first hit is served with `Quader-Resolved-From: <member>` (never on an endpoint with rules). A member
the caller may not fill is not consulted in the third tier; when the reason is the endpoint's `cache_fill: false`
(`Subject.Endpoint != "" && !Subject.CacheFill`), `Options.FillRefused` counts it in `quader_endpoint_cache_fill_refused_total`, the remote
engine's family (`proxy.Engine.FillRefused`, Q-EP-58). Nothing found: 404 if every consulted member said "not found" (or refused to
populate, which counts as a miss), else the failure of the first member that failed transiently. A failure after the first byte ends the
request.

On an endpoint with rules (`Subject.ExposureRules`) no answer names a member (R-EP-018, Q-EP-56). `formats.ServeRoute` words the error of every
virtual route there, also of a format that walks its members itself ([endpoints.md](endpoints.md#package-formats-on-an-endpoint-r-ep-018-r-ep-019)); the engine words its own too: `Artifact` and `Metadata` pass every error through
`Caller.asAddressed` (`errs.AsAddressed`), which keeps kind, code, `Retry-After`, headers and the extension members of no installation, writes a detail that names the virtual repository, keeps the
member's error as the logged cause, and turns a `NotFound` into the engine's one `404`.

**Members of every format.** A virtual repository of a format whose protocol is `/files/` (`repository.AnyFormatMembers`) lists
members of every format, and each is decided as its own format decides a read of the path ([Q-REPO-543](../spec/repositories-and-proxy.md#q-repo-543--a-virtual-repository-of-a-format-whose-protocol-is-files-takes-members-of-every-format-each-decided-by-its-own)).
The bridge (`formathost.MemberDescriptors`, also the explanation's descriptor) puts the descriptor each member's format gives the path
into `Descriptor.Members`; the engine uses a member's own everywhere:

| Step | What decides a member of another format |
|---|---|
| 2, 3 | its own patterns on its own name or path (`routeAnyFormat`); no pin rule, no claim (Q-GENERIC-33) |
| 4 | `MemberUsableOn` with its own format, package and version (`memberCoordinate`) |
| 6 (a), (b) | its own format's `ServeCheck`, served with the request made for the member (`tiers.servedBy`); a remote member's gate and global claims as at the member |
| 6 (c) | only a remote member whose format's protocol is `/files/`, filled by its format's own route with the request made for it, so its names and probes are its own (`tiers.filesRoute`, Q-GENERIC-46); any other is `StoredOnly` (Q-GENERIC-29) |

A member whose format the replica does not know takes no part and is not counted.

`Metadata(ctx, caller, plan, merger)`: by `merger.Strategy`. `FirstMatch` serves the document of the first member that has it (local members,
then remote members) and caches nothing. `Merge` collects one document per member concurrently and calls `merger.Merge`. The contract has no `Newest` (Merge with the remote
members revalidated first, R-REPO-036): nothing returned it, the engine resolved it as `Merge`, and it was removed before the freeze (Q-ARCH-257); it returns
with the first format that needs a latest-version request, as a new strategy.

### A placeholder in the engine

A member of the built-in project `upstream` that is not switched on takes no part ([above](#members-of-the-project-upstream-and-placeholders)); the
engine says why where it could have changed the answer (R-REPO-072, Q-REPO-382, Q-REPO-400):

- `Plan` keeps, of the route's `Placeholders`, the first in list order that the caller would read by its level or a grant once it is
  active (`Decider.MemberUsableOn`, step 4: a user flagged external is not told about an `internal` one), and counts the others the caller
  would read (`waitingFor`). On an endpoint with exposure rules it keeps none: no answer there names a member.
- A 404 of step 7 (every consulted member said "not found", or none was consulted) of `Artifact`, of a `Merge` and of a `FirstMatch` is
  `Plan.notFound`: the kind and the code of every other 404, so each format keeps its own not-found code and status, with the sentence of
  `repository.PlaceholderSentence` as its message, which each format renders in its error shape (npm's `error` and `message`, NuGet's one
  line, Ansible Galaxy's `detail`, the problem `detail` of Debian and of `/files/`); the kit's check 7 holds every format with the class
  virtual to it (the duty `placeholder`, ADR-819). A 404 of the virtual repository's own patterns names nothing.
- A format that walks the plan's members itself (OCI, [oci.md](oci.md)) reads the sentence from `formats.VirtualPlan.NotFound`
  (`Plan.NotFoundMessage`) and puts it into its own not-found error with `VirtualPlan.Unknown`, which keeps the format's code
  (`MANIFEST_UNKNOWN`, `BLOB_UNKNOWN`, `NAME_UNKNOWN`). Debian's `members/<member tag>/` path is the exception: APT reads no body, and a member it names
  that is a placeholder answers the format's plain 404.
- `Explain` names a member of `upstream` as `upstream/<key>` to every caller (its key is the same in every installation), as `no-read`
  when the caller cannot read it and never in `unreadableMembers`; a placeholder's line is `disabled` with `upstreamState`.
- `Quader-Resolved-From` writes the member as the member list writes it: `upstream/npmjs`.
- A format that must tell members apart in an answer writes `formats.MemberTag(member.ID)` and finds the member again with
  `formats.MemberByTag`; a member's key stands in no body, path or header but `Quader-Resolved-From` (R-EP-018, Q-EP-44290). Kit
  check 41 holds every format to it.
- The usage store learns the virtual repository a member of `upstream` served a request of another project through: the bridge's tiers
  call `limits.Charge.ServedThrough(member, virtual)` before a stored item of such a member is served and before its fetch, and put the
  addressed repository back after a fetch that found nothing ([usage-and-limits.md](usage-and-limits.md#the-usage-of-a-well-known-member-through-a-teams-virtual-repository)).

### The merged-metadata cache

| Aspect | Rule |
|---|---|
| Key | `mergedKey`: virtual id, path, variant, endpoint, the plan fingerprint (endpoint and ordered member id, class, populate right: D-7, Q-REPO-110), the member ids and the SHA-256 of the package name (the last two make eviction a scan of keys) |
| Entry | merged bytes, merge fingerprint, the rev_seq of every eligible local member (0 when absent), expiry |
| Hit | the entry is not expired and one `Locals.RevSeqs` call returns the recorded revisions; otherwise the entry is removed and the document is built again. No message is needed |
| Expiry | the earlier of `virtual.mergedMetadataTtlSeconds` after the merge and the earliest `ExpiresAt` of the remote documents; the cache's safety TTL is 2 hours |
| Not cached | a partial merge, an entry already expired (a stale remote document), a path with no package name, a period of 0, `proxy.merged_metadata_cache_bytes: 0` |
| Partial | a remote member that failed transiently and has no copy, or that the format's merge could not read (`MergeResult.LeftOut`, logged with its cause and `held`, Q-REPO-500), is left out; a left-out member the format marks `Held` still lists what it holds, and a merge whose every member was left out answers the first failure only when none is `Held`; `Cache-Status: quader; detail=partial`. A member that answers not found, or that the caller may not populate and that has nothing stored, is a miss and not a reason for `partial` |
| Cache-Status | `quader; hit; ttl=<s>` for a hit, `quader; fwd=miss` for a built document, `quader; detail=partial` |
| Early eviction | the signal `metadata_changed` with `PackageChanged(repoID, name)` drops the entries that contain the member and the package; a coarse signal or a payload that does not parse drops everything. The area `cache_invalidation` drops by `invalidation.ParsePayload`: `virt` the entries of that virtual repository under the prefix (whole segments), `add` the entries that contain that remote repository under the prefix, `del` nothing; `claims`, `repo_config`, `reload` (the installation-wide negative flush of R-OPS-047) and an unknown kind flush |
| Fill rule | the cache's `Load` (R-ARCH-018): a result computed while one of the three areas changed is served and not stored |

`PackageChanged` is the payload that a publisher of a local change and the remote engine (after a refresh with new content) publish on the
signal area `metadata_changed`. Its name and the function are declared once, in the leaf `catalog.MetadataChangedArea` and `catalog.PackageChanged`, which the engine, the
cluster and the formats host import (`virtual.PackageChanged` is the same function, which a test in `internal/formathost` pins to the leaf until it delegates). The package
writer of the host attaches the signal itself, once per package a transaction raised (`packages.Writer` with `packages.WithRaised`, wired in `formathost.Deps.newWriter`;
Q-ARCH-259), so a format calls nothing for a publish, a tag change, an unpublish or a restore.
The remote engine sends no signal of its own (Q-REPO-116): the format's `OnFill` attaches it for the package a fill stored with `PackageWriter.Notify`, an area its descriptor
declares in `NotifyAreas` (npm:
[remote.go](../../internal/formats/npm/remote.go)). The engine is correct without any signal: a hit checks the revisions of the local members, and an entry expires with the earliest
remote document it was merged from.

### The contract of a format's merge

A format implements `formats.VirtualAdapter` (`Strategy`, `Merge`, `LocalDocument`); `formathost` builds the engine's `Merger` from it. What the
engine requires:

- `LocalDocument` returns the revision the document was rendered at **whether or not** it found a document (a package row without a live
  version has a `rev_seq`), and renders from committed rows, never from a cache the engine does not validate.
- `Merge` gets the parts in resolution order. A part has `Tier` `Local` or `Remote`; the version entry comes from the lowest (tier, position)
  that holds it, where a remote part's version is in the second tier when `CachedVersions` has it (R-REPO-020). A part with `Restricted` set
  lists **only** `CachedVersions` of its document (R-AUTHZ-008, Q-REPO-113): the field is the only thing that stops a caller who may not fill a
  mirror from being offered a version it cannot download. Check 5 of the conformance kit holds every format to it (Q-EP-97).
- The merged bytes hold no absolute link: the format rewrites links to the response base URL after the cache, which is why the base URL is not in
  the key.
- `ArtifactPrefix` is the virtual adapter's (`VirtualAdapter.ArtifactPrefix(name)`, Q-ARCH-272): the bridge knows no layout. npm answers the name and a slash,
  NuGet will answer the directory of its version list. The version of a cached path is read from `Format.Classify`; a format that answers "" has no cached
  versions in a merge.

### The fan-out of a format that queries the members itself

A format whose request is not a document of one package (NuGet's search, R-NUGET-018) asks the `Resolver` instead of reading `rq.Repo.Members()`
(Q-ARCH-271; bridge in [virtual.go](../../internal/formathost/virtual.go)):

| Method | Answers | Behind it |
|---|---|---|
| `Plan(rq, path, info)` | the members that take part for this caller, in resolution order, each with tier, position and `MayFill`; `Admitted` false when the virtual repository's patterns refuse the request; of a remote addressed directly itself, and no member where a global claim covers the name (Q-ANS-1360) | `Resolver.Plan`: the route, then the per-member read and populate check; `planRemote` of the bridge, `Resolver.RemoteRefused` |
| `KeepsAway(rq, member, term)` | whether a claim, a pin rule or an exclude pattern (the addressed repository's, a nested one's on the chain, the member's) keeps the term, or the stem of a prefix pattern, away from the member (R-NUGET-016, Q-NUGET-17, Q-CUR-18710) | `Router.KeepsAway`, [withheld.go](../../internal/repository/withheld.go): the claim index and the compiled patterns, no query; a pin rule or a claim counts whether or not a pattern refuses the name as well |
| `ReadScope(rq, repos)` | the unaudited read scope of the caller for a listing: `ReadAll`, `ReadRows` (ask `MayRead` per package) or `ReadNone`, each row decided as a read through `rq.Addressed()`, so the virtual repository's exposure and the lift of a scope that names it apply; a key it does not reach, or whose first place in the resolution order lies in a nested virtual repository the caller may not read, is `ReadNone` (Q-AUTHZ-168, Q-AUTHZ-25210); `ReadSet` is the caller's read of one repository as a value with a fingerprint, for a filtered document that is kept (Q-ARCH-80570) | `authz.ReadScoper` (`NewResolver` takes it) |

One exact name is asked of [searchguard.go](../../internal/formats/searchguard/searchguard.go), never of `KeepsAway`, which also holds a protected prefix's stem (Q-CUR-2660):

| Function | The name is kept from the member where | For |
|---|---|---|
| `KeepsPackage` | a pattern of the virtual repository, of a nested one on the member's chain or of the member refuses it (`Repository.AdmitsThrough`, no resolution), or `KeepsQuery` keeps it | the package a request names, a search's hit, a merged index's name |
| `KeepsQuery` | `KeepsAway` holds it, and the member's delivery rules do not deliver it or its own plan leaves the member out | an exact name a query sends upstream (NuGet's one ID, Go's checksum lookup): an include list keeps none |
| `Routing.KeepsPackage` ([withheld.go](../../internal/repository/withheld.go)) | the same as `KeepsPackage`, over the name's route | an index built without a request (Conda, RubyGems) |
| `KeepsName` | `KeepsAway` holds it, and its own plan leaves the member out | a format that holds the name to the delivery rules itself (Conan, Ansible) |

`KeepsAway` refuses a member that is neither of the request's virtual repository nor the request's own repository. A term that is no name of the format
keeps nothing away, include patterns do not protect, and a global claim keeps a name from a remote addressed directly only while `proxy.claims.remote_refusal` is on.
The members of the plan whose `Tier` is remote are queried with `Host.Remote().Query` on `rq.Member(...)`, which is how the populate check, the credential and the
cache key follow the member ([proxy.md](proxy.md)).

### The shadowing check

`ShadowCheck(ctx, caller, local, name, docPath, origin)` runs after the write was authorized and before the commit, in no transaction: it does nothing when
the local repository holds an own version of the name, any version for the origin `FetchedName` (`Locals.HoldsVersion`), or
`Router.CoveredByOwnClaim` says so, asks `Router.ExposureSet`, then each distinct remote repository
**once** and concurrently: `Remotes.EntryState` (a stored document serves the name, also one the upstream deleted, R-REPO-029; `Negative` is never
read) and, with nothing stored, `Remotes.Probe` with the call of the publisher without the populate check. A format whose names have no
document is asked through `NameServers.ServesName`; `Caller.Publish` carries the path the write stores (a publish's, the first file's of a
restored name, a copy's first target; none for a configuration change), whose directories, as the format names them, a remote that stored no
index of them is asked for ([proxy.md](proxy.md)). `Caller.AskedBy` goes with that fetch to the event of its fill (reason `shadow-check`, R-AUTHZ-008); `ShadowAnswers` takes it from the
`repository.Caller` of the change. A copy names its source in `Caller.CopiedFrom` (`CopyOutShadowCheck` of
[formathost/copy.go](../../internal/formathost/copy.go), a remote one alone): `besideSource` takes that remote's pairs out of the set for the origin `FetchedName`,
where `Options.FixedVersions` says so of the format (`catalog.Facts.VersionsFixed`) and `repository.CopyHidesNothing` of the two members as the
set was read (the target of `Exposure.Virtual.Members()`, not the one the copy read before). `Basis`
stays the whole set's, and a set left empty counts as `no-exposure`. `shadowCandidates` drops the same remote members of a name its query
says is held without an own version ([Q-REPO-233980](../spec/repositories-and-proxy.md#q-repo-233980--a-copy-out-of-a-remote-is-not-checked-against-that-remote-where-it-hides-nothing-of-it)),
and keeps one the copies hid nothing of until the change (`undecided`: a switch of `priorityMember`,
[Q-REPO-249710](../spec/repositories-and-proxy.md#q-repo-249710--a-member-switched-to-priority-is-asked-about-the-names-it-newly-hides)).
The outcome follows the table of R-REPO-048;
over the read-only view of the role `api` a probe answers `errs.ErrUpstreamElsewhere`, and a check that no stored document settles is `Unasked`:
no verdict and no count, and `Err` is that error, on which the files layer enqueues the job ([Q-ARCH-33160](../spec/architecture.md#q-arch-33160--what-api-would-have-to-ask-an-upstream-for-becomes-its-job));
`manage` is `Decider.CheckOn`, which audits nothing. `ShadowOutcome.Err(name)` is the 403 or 503; the formats see it as `formats.ShadowOutcome.Refusal`,
with the pairs in `Shadowed` for the audit event of the commit transaction. `ShadowOutcome.InFront` holds the pairs a `manage` holder
reads, at most `repository.MaxInFrontPairs` of them: the host tells them once the write is committed (`tellInFront` of
[state.go](../../internal/formathost/state.go) over [repository.TellInFront](../../internal/repository/in_front.go)), and the answer's
writer in [serve.go](../../internal/formats/serve.go) sets `Quader-Shadows` on a `2xx` ([Q-REPO-219780](../spec/repositories-and-proxy.md#q-repo-219780--who-puts-a-version-in-front-of-a-remotes-package-is-told-after-the-act)). The codes are registered in `errs` (`shadows_remote_package`,
`shadow_check_unavailable`); the 403 says so where the repository held the name as copies alone (`ShadowOutcome.Copies`). A format calls
`Host.Resolver().ShadowCheck(ctx, rq, name)` for a first own version of a name and answers `Refusal` when
`Proceed` is false. `Basis` is what the exposure set was read from (`ShadowBasis`); the host keeps it for the commit's `AutoClaim`, whose pre-commit step
confirms it (above).

**A configuration change** (Q-REPO-502) runs the same question from the other side. `repository.Service` compares, in the write's
transaction, the routing before and after the write (`shadowCandidates` of [repository/shadowing.go](../../internal/repository/shadowing.go):
every held name of each local member of the virtual repositories the write can move). A virtual repository that was disabled before the write
has no routing before it (`routedBefore`), so its enabling is checked as its create is (Q-REPO-8390). Questions to remote members roll the transaction
back (`shadowAsk`); `WithShadowing` asks the bound `ShadowGuard`, the engine's `ShadowAnswers` ([shadow_config.go](../../internal/virtual/shadow_config.go):
stored state first, at most `ConfigShadowProbes` probes), outside every transaction and runs the write again. All rounds share one end,
`shadowAskEnd`: 10 s after the first question, at most half of what `Options.RequestCut` (`httpserver.BoundDeadline`) leaves. The engine
asks under a context cancelled at that end (`askUntil`) and answers what is open then `ShadowLate` where a remote member was waited for on
the name's account, `ShadowUnsettled` where a job was to read its index, else `ShadowUnread`; a probe that ended undetermined is `ShadowLate`
or `ShadowFailed` by its `Why` (Q-REPO-153600); only the request's own end is an error. The names of a format with a `NameServer` are asked per
pair: read without waiting while the index is read and current (`AskLook`), else one wait for all of them (`AskUntil`, Q-REPO-45760), which has a
stored index that is due renewed; a pair the bound of the probes leaves out goes by what is stored (`AskStored`,
[Q-REPO-192010](../spec/repositories-and-proxy.md#q-repo-192010--the-check-renews-a-stored-index-before-it-answers-not-served)). A remote member is asked as its
stored row, switched on, on every road (`asStored`, read after the write rolled back; Q-REPO-8370); one whose upstream settings the
write changes, or for which it carries a credential value (the mark of `remoteUpdated`), is neither asked nor read, nor is one that is
stored disabled and that the write does not enable. One the write enables is recorded in `remote_check_fills` in its stored version for
`checkFillKeep` (`allowCheckFills` of [check_fill.go](../../internal/repository/check_fill.go)), so that the fill its name server queues may
read it while it is disabled ([Q-REPO-142090](../spec/repositories-and-proxy.md#q-repo-142090--the-check-of-a-change-that-enables-a-remote-has-its-index-read-while-it-is-disabled); [mirror.md](mirror.md#background-fetches-outside-a-pass)). A write that gives a remote member another `remote.url` gets a baseline in which the
remote takes no part (`shadowBase.apart`), so every name in front of it is a candidate; `ShadowKey` holds the remote's configuration
version, so an answer decides only a candidate whose remote holds the version the answer was asked under (Q-REPO-8380), and the scope of the
virtual repository, the settings its format names in `Facts.NameScope` with their defaults (`scopeOf`), so an answer in one scope decides no
name in another.

A write that adds an entry to a list of that scope (`widerScope`) gets a baseline too, and keeps the remotes that stood behind the local
member before as candidates, each with `Former`, the virtual repository and its scope as they were. `Former` is part of `ShadowKey`. The
engine asks in the new scope; a name served there is looked up in the former one by `AskRows` (`dropFormer`), which the host asks with
`NameQuery.StoredOnly`: rows alone, no wait and no job. A row there takes the name off
([Q-REPO-205360](../spec/repositories-and-proxy.md#q-repo-205360--a-virtual-repository-that-serves-more-of-its-remote-members-asks-first)).

An entry of a batch leaves its question, and its refusal without a confirmation, in the `shadowBatch` of its caller and goes on. The end of
the run (`batchFailure.end`, for a delete `BatchDeleteTx`) answers the refusals, then asks for all entries at once (`shadowAsk.parts`, each
with its own `AsStored`), then answers the first missing confirmation, and only without any of these is the batch stored
([Q-REPO-179180](../spec/repositories-and-proxy.md#q-repo-179180--a-batch-is-evaluated-whole-before-it-asks-a-remote-member-and-asks-once)).
A remote the write created (`createdKey`) is `ShadowUnsaved` from the first run on. A run keeps the questions of at most
`MaxShadowPairs` pairs (`shadowBatch.hold`), the bound of the guard's reads; what it leaves out is open in the next run.

A change that shadows answers 409 `shadowing_unconfirmed` with every name, unless `Caller.ConfirmShadowing` covers each of them:
`confirmShadowing` ([shadow_confirmation.go](../../internal/repository/shadow_confirmation.go), Q-REPO-53370) compares the value with
the run's lists and makes the next one, which carries on what the sent one covered. Both hashes of the value hold each
name with the pairs it stands for (`shadowedPairs`): the virtual repository, the local member, and the remote member with its address or the
claiming repository, so a value confirms each name in front of those alone. Before the value is looked at, `confirmsShadowing` asks
`Caller.Told` for each name and the local repository that holds it, and a name that is not told ends the check with 403
`shadowing_withheld` ([Q-REPO-15350](../spec/repositories-and-proxy.md#q-repo-15350--a-refused-shadowing-check-names-a-package-to-who-reads-it-or-administers-its-repository)).
`Server.repositoryCaller` sets it for every handler ([shadow_names.go](../../internal/api/v1/shadow_names.go)). It runs inside the write's
transaction and MUST read memory alone; what it may have to read from the database first, a repository the request's index of grants
lacks, is `Caller.Learn`, which `WithShadowing` calls once between two runs (`shadowAsk.learn`). The refusal is recorded by
`Caller.Refused` after the last run ([authorization.md](authorization.md#audit)). A caller without `Told` is told
everything: a write that is no request, and a test. `SetUpstreamAddress` and `ResetUpstreamAddress` of a
well-known registry run under `WithShadowing` for another address too; the reconcile's address (`ReasonCatalog`) has no baseline. The
same check runs around two writes that are no configuration
update: `shadowSwitchOn` of [upstream_ops.go](../../internal/repository/upstream_ops.go) (the switch-on of well-known repositories,
one `shadowScope` over all a **Switch all on** changes) and `claimsBaseline` of [claims.go](../../internal/repository/claims.go) (a
claim removed or narrowed: the claim index before the write in `shadowBase.claims`, the names its patterns cover, and for a `global`
claim every virtual repository of the format); `deleteBaseline` of [delete.go](../../internal/repository/delete.go) runs it for the
delete of a local repository with claims (Q-REPO-530): all its claims as lost, and the virtual repositories its detach takes it out of
in `shadowScope.listed`. The checks read the claim index `without` the claims of repositories being deleted (`deletingIn`), which
routing keeps until the deletion job removes the row: the delete, a configuration change during the job and `ExposureSet` decide on
what serves the names once they are gone, and `ListOtherClaims` leaves such a repository out, so its claims keep no first publish from
its auto claim. The engine is wired after the repository area,
so `wireVirtualEngine` binds it (`BindShadowGuard`); `Options.Documents` names a format's package document (`formathost.ShadowDocuments`).

### The explanation API

`Explain` is `Plan` for every member of the list, then `decide` for each: the reasons of the route, `hit`/`miss` for a local member
(`Locals.Holds`), and for a remote member `refused-claimed` (`Router.RemoteRefused`), `not-allowed` (`Remotes.Cached` answers a rule
refusal, `errs.IsRuleRefusal`), `hit`, `no-cache-fill`, then
`EntryState`: `negative`, `offline`, `circuit-open`, `miss`. It makes no call that can reach an upstream. The handler
[resolution_api.go](../../internal/api/v1/resolution_api.go) reads the client's path as the format's stored path (`formats.StoredPather`, Q-REPO-689; `422
not_applicable` for a path that names nothing stored), classifies it with the format's `Classify`, passes `Subject` and the request's
index, and answers 503 on a replica without the engine; the answer's `descriptor` is `Descriptor.Explained`: the stored path, its kind, package
and version (Q-REPO-691). The operation declares `read` on the virtual repository, which the shared step decides.

### The seams

The parameter types of `ctx` are elided below.

```go
// Router: *repository.Routing implements it.
type Router interface {
	Route(ctx, virtual repository.Repository, req repository.RouteRequest) (repository.Route, error)
	RemoteRefused(ctx, remote repository.Repository, name string, via *repository.Repository) (bool, error)
	CoveredByOwnClaim(ctx, local repository.Repository, name string) (bool, error)
	ExposureSet(ctx, local repository.Repository, name string) ([]repository.Exposure, error)
	KeepsAway(ctx, via *repository.Repository, member repository.Repository, term string) (bool, error) // withheld search terms, Q-NUGET-17
}
// Decider: authz.Decider implements it.
type Decider interface {
	MemberUsableOn(ctx, idx *authz.Index, sub authz.Subject, member string, c authz.Coordinate) (read, fill bool)
	ReadableOn(ctx, idx *authz.Index, sub authz.Subject, keys []string) ([]string, error)
	HoldsOn(idx *authz.Index, sub authz.Subject, permission string) bool
	CheckOn(idx *authz.Index, sub authz.Subject, items []authz.CheckItem) ([]bool, error)
}
// Locals: formathost.NewVirtualLocals(pkgs, items); *packages.Store implements RevSeqs.
type Locals interface {
	RevSeqs(ctx, repoIDs []int64, name string) (map[int64]int64, error)
	Holds(ctx, m repository.Repository, d Descriptor) (bool, error)
	HoldsVersion(ctx, m repository.Repository, name string) (held, own bool, err error) // own: one that is no upstream's
}
```

### Binding the proxy engine

The remote engine is bound: `Options.Remotes` takes `formathost.NewVirtualRemotes` over the proxy engine ([wire_virtual_engine.go](../../internal/app/wire_virtual_engine.go), [proxy.md](proxy.md) "Binding to the virtual engine"). Without a remote engine the virtual engine would treat every remote member as one that cannot be asked (502 for an artifact, `partial` for a merge, `offline` in the explanation, undetermined
for the shadowing check). The seam it binds:

```go
type Remotes interface {
	Cached(ctx, rc RemoteCall) (bool, error)                      // the member's rule refusal, else proxy.Engine.Cached: Request{Path, Kind from the path}
	Metadata(ctx, rc RemoteCall) (*RemoteDoc, error)              // proxy.Engine.Metadata: Request{Mode Normal, MayFill: rc.MayFill}
	EntryState(ctx, repoID int64, path string) (EntryState, error) // proxy.Engine.EntryState, plus the three fields below
	Probe(ctx, rc RemoteCall) (ProbeResult, error)                // proxy.Engine.Probe: Served | NotServed | Undetermined(retryAfter, why, refused)
	CachedArtifacts(ctx, repoID int64, prefix string) ([]string, error) // proxy.Engine.CachedArtifacts
	StoredIndex(ctx, repoID int64, names []string) (string, bool, error) // proxy.Engine.StoredIndex: the control probe's path (Q-REPO-153590)
}
```

| Engine field | Source |
|---|---|
| `RemoteCall.MayFill` | the engine's `Request.MayFill`: without it `Metadata` serves what the cache holds (an expired document too) and never contacts the upstream; a path the cache lacks answers `NotFound` or `populate_not_permitted`, both a miss |
| `RemoteDoc` | `proxy.Document`: `Digest`, `Bytes`, `ExpiresAt`, `Stale`; `Fetched` is true when the call contacted the upstream (its `CacheStatus` is not a hit) |
| `EntryState.Stored`, `GoneAt` | R-REPO-048 steps 1 and 2: any variant stored, the gone mark |
| `EntryState.Negative`, `Offline`, `CircuitOpenFor` | only for the explanation: a peek at the negative entry (the L1, then Valkey; unavailable Valkey means false), `remote.availability.mode`/the global switch, the circuit copy's remaining open time. The shadowing check ignores all three |
| `Probe` | a name the member's delivery rules do not deliver: `NotServed`, decided before the engine is called; offline: `NotServed`; open circuit: `Undetermined` with the remaining time; else one GET through the fetch client, storing nothing and writing no negative entry |

`RemoteCall` carries the remote and virtual repositories, the path, variant and package, the subject (for the audit and the upstream log, with
`flight_role: probe` for a probe) and the endpoint. Two more lines complete the wiring for the formats with a virtual class: the Host
takes `formathost.NewResolver(engine, readScoper, nil, readSets)` as `Options.Resolver` in `wireFormatHost`
([wire_formats.go](../../internal/app/wire_formats.go); the step takes `virtualEngineArea` as an input, requires the engine and runs after `wireVirtualEngine`, which takes the item store from `filesArea`), and the format's writer calls `ShadowCheck`
(npm: `shadowCheck` in [publish.go](../../internal/formats/npm/publish.go); a proceeding outcome reaches the publish transaction, which writes `repository.remote_package_shadowed` and `shadowCheck: undetermined`).
The management API already takes the engine (`Options.Resolution`, set in `startClient` of [app.go](../../internal/app/app.go) by `resolutionExplainer`).

### Tests of the engine

| Test | Covers |
|---|---|
| [artifact_test.go](../../internal/virtual/artifact_test.go) | R-REPO-019 tiers, header, 404 and 502, a failed check of a stored item, step 1 to 5, R-AUTHZ-009 rules 3 and 5 to 8 with the real decision point (rules 2 and 4 are in the next row) |
| [metadata_test.go](../../internal/virtual/metadata_test.go) | R-REPO-020 (different readable members, shared entries, the rev_seq check without any signal, partial merges, the fingerprint of D-7, expiry, early eviction, the areas), R-ARCH-015 across two engines |
| [shadow_test.go](../../internal/virtual/shadow_test.go) | R-REPO-048: every outcome row, one probe per remote repository, no negative entry, concurrent probes |
| [shadow_config_test.go](../../internal/virtual/shadow_config_test.go) | R-REPO-048 of a configuration change: stored state answers without a probe, the bound of the probes, unchecked beyond it |
| [explain_test.go](../../internal/virtual/explain_test.go) | R-REPO-019 decisions, hidden members, `decidedBy` of the answer and of a member |
| [upstream_test.go](../../internal/virtual/upstream_test.go) | R-AUTHZ-041's seven rows through the engine with the real decision point (a CI token, a service account's token, a user flagged external), and R-REPO-072: the sentence per state in a merge and in the tiers, none where the member's patterns keep the name away or on an endpoint with exposure rules, several placeholders, the explanation; under 1 s |
| [exposure_test.go](../../internal/virtual/exposure_test.go) | R-EP-018: a member's failure of an artifact and of a document names only the addressed repository on an endpoint with rules and keeps code and `Retry-After`, a missing item is the one 404, the member stays visible elsewhere; R-EP-019: the members skipped on an endpoint without cache fill are counted, a subject's missing populate right is not |
| [virtual_test.go (formathost)](../../internal/formathost/virtual_test.go) | the bridge: caller, descriptor, tiers on a request of the member, merger, deploy target, shadow outcome |
| [resolution_api_test.go](../../internal/api/v1/resolution_api_test.go) | the operation: declared permission, descriptor, 422, 404, 503, answers validated against the document |
| [resolution_examples_test.go](../../internal/api/v1/resolution_examples_test.go) | each format's example of [explain_examples.json](../../internal/api/v1/explain_examples.json), the screen's hint, read as the stored path, kind, package and version its request decides on; a path that names nothing stored is `422` |
| [virtual_test.go (integration)](../../test/integration/virtual/virtual_test.go) | three replicas on PostgreSQL without Valkey: publish on A visible on B and C at once (50 iterations), claims reaching the merged entries, the explanation against the real routing, the shadowing check against the real exposure set and with no transaction open while a probe runs; [shadowing_config_test.go](../../test/integration/virtual/shadowing_config_test.go): each trigger of a configuration change, the refusal, the confirmation and its events |

**Bind a format to the engine.** Implement `VirtualAdapter` as above, list `Virtual` in the descriptor's classes, and run check 5 of the conformance kit ([formattest](../../internal/formats/formattest/), the per-version source rule and `Restricted`, derived from the fixture's cases: give one a remote part that supplies a version; a member left out keeps what it holds through the
fixture's `Hold`, or `NoHold` names why the merge never meets that case). Add nothing to `internal/virtual`.
