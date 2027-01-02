# Repository model, paths and replica state

Status: the model, the path rules and the snapshot of milestone M1 are implemented, and the virtual repositories and their routing
of M2. The authorization of a repository request (who may read or deploy) is the perspective of [permissions.md](permissions.md);
this page covers what the repository model itself decides and what a replica believes about it.

This page describes three mechanisms of [internal/repository](../../internal/repository/) that have a security
relation: the canonical path every repository request passes before authorization, the include and exclude patterns
that act as routing rules, and the per-replica snapshot that tells a request path whether a repository exists, is
disabled or wants authentication.

## Canonical paths

Every repository-relative path passes `repository.CleanPath` ([path.go](../../internal/repository/path.go)) before any
authorization runs (R-ARCH-005). The function decodes the percent-escapes exactly once and only then looks at the
segments, so an escaped traversal (`%2e%2e`, `..%2f`, a doubly escaped dot that stays literal) cannot reach a
comparison as anything but what it is after the one decode. It refuses, with `400 invalid_path`: a malformed escape,
bytes that are not UTF-8, an empty, `.` or `..` segment, NUL, a backslash, any control character (C0, DEL and C1), a
bidirectional control, a path above 2,048 bytes and a segment above 255. A path is a file or a folder, never both, which the items store enforces
([storage.md](../spec/storage.md) R-STOR-007). A path a mirror pass takes from its upstream's index passes the same rules
(`repository.CheckPath`) before it is filled, and so does a name that a Hugging Face client sends in a body, a commit's file path or a new
tag ([huggingface.md](huggingface.md#what-stands-between-the-bytes-and-a-stored-file)), before it is stored. The item store asks the same
rules for every file and folder it writes a new row for, so a format that builds a path from a body cannot store one that no request may name
([Q-ARCH-1960](../spec/architecture.md#q-arch-1960--the-item-store-holds-every-path-it-writes-to-the-rules-of-a-requests-own-path)), and a copy or a move
whose target no request may name is refused before it writes anything
([Q-STOR-3800](../spec/storage.md#q-stor-3800--a-copy-or-a-move-whose-target-no-request-could-name-is-refused-whole)).
The path that authorization, the include and exclude patterns, the item lookup and the object key derivation see is therefore one string, and none of them re-decodes it. The object key
of a blob is derived from the content digest only ([blob-store.md](../developer/blob-store.md)); no path reaches it.

## Patterns as routing rules

`includePatterns` and `excludePatterns` of a repository ([pattern.go](../../internal/repository/pattern.go)) apply to
every caller, administrators included (R-REPO-005): a deploy outside the patterns answers `403 not_admitted`, a read
or delete of a path outside them answers `404` as if it did not exist. The matcher is compiled when the snapshot is
built and cannot fail at request time; a stored list that does not compile marks the repository disabled (below).
Patterns are not permissions: a path that the patterns admit is still subject to the grants of the caller.

The patterns of a format with package names are name patterns, and `/files/` and the items API match them against the package
the format gives a raw path, not against the path: `@x/*` hides `@x/y/-/y-1.0.0.tgz` as it hides `@x/y` on the npm protocol
([files/formats.go](../../internal/files/formats.go), `admits`; Q-AUTHZ-160; `TestR_REPO_005_NameExcludeOfAnNpmRepositoryUnderFiles`).
The items API is the one road that deletes outside the patterns, and in a disabled repository, and only for a holder of
`content:bypass`, the administrator's cleanup of items stored before a pattern change; every other caller deletes there as
through `/files/` (Q-AUTHZ-162).

A listing applies the patterns as a read does. NuGet's search neither lists nor counts an ID its repository's patterns keep out,
and through a virtual repository a member contributes only the IDs that its own patterns and the virtual repository's admit; a
search has no name, so the routing of the plan applies none and the search decides each ID in its scan
([handlers_search.go](../../internal/formats/nuget/handlers_search.go) `patternsOf`, Q-NUGET-77;
`TestR_REPO_005_TheNuGetSearchOfALocalRepositoryAppliesItsPatterns`).

**A remote repository's delivery rules** (specified on 2026-11-23, not built, [remote-curation.md](remote-curation.md)): a remote has no include and exclude
patterns; its delivery mode and rules say what it delivers, set by the holders of `manage` and decided before a fill, at the serve point
and in documents. Unlike a pattern, a rule hides nothing from a view: a stored version it refuses is listed as not delivered with its
verdicts. A rule set is part of the repository's snapshot and propagates as the snapshot does, so H-132 applies to it.

## The snapshot and the configuration document

The snapshot ([reader.go](../../internal/repository/reader.go)) holds, per repository, the settings that request paths
enforce: `disabled`, `hideExistence`, the compiled patterns and the lifecycle. It is an
in-process copy of PostgreSQL rows, rebuilt in full when a change of the area `repo_config` reaches the replica
(Valkey message at once, the change-log poll within `cluster.epoch_poll_interval` otherwise) and at the latest after
`cache.snapshot_safety_ttl`. Valkey grants nothing and carries no copy of it (R-REPO-049).

- **Fail closed on a bad row.** A row whose stored document does not decode, or whose patterns do not compile, is loaded
  disabled and logged. It cannot be written by the service, which validates first; it could appear through a manual
  edit or a restore of a damaged dump.
- **Strict documents.** A configuration document with an unknown or duplicate member is refused (400
  `invalid_document`), so a misspelt `hideExistence` can never be dropped silently and leave the operator
  believing a repository hides its existence.
- **An open session does not widen a repository.** A session's update that moves a remote to another upstream or a further host, weakens a
  gate or adds a Bastion is refused until a recent sign-in, inside the write's transaction ([widening.go](../../internal/repository/widening.go),
  [Q-AUTHZ-1300](../spec/authorization.md#q-authz-1300--a-repository-write-that-widens-asks-for-a-recent-sign-in-inside-the-write)). A remote added to a virtual
  repository's members, `remote.integrity` and `remote.privateAddresses` ask nothing.
- **Every change is audited with the change.** The audit event is inserted in the transaction of the write
  (R-OPS-015), so no repository exists, changes or disappears without its record. Until the audit recorder is wired
  into the composition root, the service is built with a recorder that discards events; that is a wiring state, not a
  property of the design.
- **Lookup of unknown keys.** A key that cannot be a key never reaches the database; any other unknown key costs one
  indexed query per distinct key and entry lifetime (`cache.unknown_repo_keys`, 60 s), so a flood of requests for
  invented keys cannot turn into a query flood (R-ARCH-011).
- **Deletion.** From the first transaction of a deletion the repository is `deleting`: it is not resolvable by clients,
  its key stays taken, and the items go in batches before the row (R-REPO-013). A deleted key can be created again and
  is empty.

## Batch operations

The batch operations of R-REPO-014 ([batch.go](../../internal/repository/batch.go)) and quick setup of R-REPO-015
([quicksetup.go](../../internal/repository/quicksetup.go)) add no path of their own past a check:

| What | How |
|---|---|
| Authorization | Each operation declares its single call's permission on the path's project (`repositories:write-config` or Owner; batch-delete also the recent sign-in); every key is a bare key of that project, so the decision holds for each entry |
| Checks and audit | Each entry is the single call's `…Tx` write, with its validation, its audit event and its change-log row; a refused entry is rolled back to its savepoint with what it recorded |
| Reads | batch-get filters the keys as the list does (`Readable`, or the endpoint's exposure for a configuration reader); a key the caller may not see is under `missing` beside a key that does not exist (R-AUTHZ-016) |
| Size | `repositories.batch_limit` entries (100 by default, at most 1000) and `api.max_configuration_body_bytes` for the whole body |
| Quick setup | Its three parts run as entries of a batch, each the single create with its permission, checks and events; the set fixes each part's class and format and the virtual repository's members, so a part cannot name a repository outside the set; a remote part's settings pass the single create's validation |

## Virtual repositories: members, claims and pin rules

The routing of virtual repositories ([virtual.md](../developer/virtual.md)) decides which member a name resolves from, and
therefore which source a client's `npm install` trusts. It has four properties that matter for dependency confusion
([R-REPO-023](../spec/repositories-and-proxy.md)):

- **It does not look at the caller.** `Routing.Route` takes the virtual repository and the name and nothing else. A caller
  who cannot read the internal member is routed exactly as one who can, so it receives a 404 for a claimed name, never the
  public package of the same name. Per-member permissions are applied after the routing, by the engine. That the claim exists
  is observable by comparison (H-7).
- **A global claim is a separate privilege.** A `global` claim is in effect in every virtual repository of the format and, with
  `proxy.claims.remote_refusal`, at every remote repository: also for the files a remote stored before the claim, which `/files/`, a
  deploy by checksum and a generic virtual repository serve to nobody, an administrator included; the item API shows them on the remote
  to a holder of `manage`, with the reason, so that `delete` can remove them (Q-REPO-738, Q-REPO-739), and so do the package screens and the suggestions,
  which also show a name to the reader of a virtual repository whose pin rules lead the name to the remote (Q-REPO-18850). The vulnerability
  findings follow the package screens (Q-VULN-51170), the malware finds and the lists of the signatures the item API (Q-MAL-26850).
  A file of no package is covered by its routing name,
  in the routing of a virtual repository as well (Q-NUGET-266, Q-NUGET-13580). Writing one needs `repositories:write-config`; `manage` on the
  repository is enough for `members` claims. The claim set is one resource replaced under `If-Match` on `claims_version`
  (428 and 412), and a request that narrows or drops a global claim needs the permission as well, so a manager cannot reopen a
  name by omission (Q-REPO-105), and an Owner cannot by deleting the repository (Q-AUTHZ-15370). The check runs inside the write transaction, after the revision compare, and a refusal changes
  nothing ([claims.go](../../internal/repository/claims.go) `PutClaims`, [claims_api.go](../../internal/api/v1/claims_api.go)).
- **Every name a local repository takes can be claimed.** A first publish claims its name whatever its length (Q-REPO-746), so no long
  private name is left open to a public package of the same name; only a repository at its 10,000 automatic claims goes on without
  ([H-5045](#h-5045--a-name-first-published-at-the-bound-of-the-automatic-claims-is-not-claimed)). A claim by hand has a bound of its own, 1,000, so the remedy
  is never refused for the number of automatic ones (Q-REPO-747). A copy of a version a remote fetched claims nothing: the name is the
  upstream's (Q-REPO-5380) until the repository's first own version of it, which is checked and claimed as a first publish (Q-REPO-8610),
  whether a publish, a copy or a restore from the trash can brings it
  ([Q-STOR-192670](../spec/storage.md#q-stor-192670--a-restore-claims-the-name-it-gives-a-repository-as-a-first-publish-does)).
- **An automatic claim cannot take a name.** The exact claim of a first publish is skipped when another repository's claim is in
  effect in a virtual repository that contains the publisher, and the deploy records `claim: skipped`; the claim of a repository
  being deleted keeps no name, as its delete asked for the names it leaves (Q-REPO-530); taking a name over is
  a manual claim and needs `manage`. The decision reads committed claims in the publish transaction and is checked again under
  the claim's locks in its pre-commit step; a claim or a membership committed in between runs the publish again, so a concurrent
  first publish inserts one claim and an auto claim never lands beside a sibling's claim it did not see, also in a virtual
  repository the publisher joined meanwhile
  ([routing.go](../../internal/repository/routing.go) `AutoClaim`, `writeAutoClaim`; Q-ARCH-1118).
- **Claims and pin rules fail toward protection.** A claim whose repository is disabled or being deleted still decides: the name
  resolves from nothing (404), not from the remote members. The claims of a deleted repository stay in effect until its row goes.
  The delete of a repository whose claims leave names another local member holds to the other members asks first
  (`409 shadowing_unconfirmed`, as removing the claims would, [Q-REPO-530](../spec/repositories-and-proxy.md#q-repo-530--the-delete-of-a-repository-whose-claims-decided-names-asks-first)),
  and the shadowing checks count the claims of a repository being deleted as gone, so a first publish during the deletion job is
  checked against what serves its name once the row is gone ([claims.go](../../internal/repository/claims.go) `claimIndex.without`).
  A member that cannot be linked into the snapshot is left out, never added. A repository that a virtual repository lists cannot
  be deleted without `detach`, and a detach leaves a pin rule that lost its last member as a rule that blocks its names
  (Q-REPO-107).

Every claim and pin-rule change is audited in its transaction (`repository.claims_changed`, `repository.updated`), a change of claims in
full whatever its size, in several events where one would not hold it (Q-REPO-5220), and reaches the other
replicas through the change areas `claims` and `repo_config`, within `cluster.epoch_poll_interval` with or without Valkey. The members
and the deploy target the grant index uses for the virtual gate (R-AUTHZ-009) are the same rows ([permissions.md](permissions.md)).

- **A restore keeps the protection a claim or a pin rule gave a name.** A restore to a point before the first publish of a name
  loses the package and its auto claim together, and the name would reach a remote member again: the case dependency confusion
  uses, because the clients know the name. `repository.claims_changed` (every claims change, the auto claim included) and
  `repository.narrowed` (a pin rule added, a member out of a rule or the member list, `autoClaim` switched on, patterns and a
  stronger `vulnerabilities` member) are in the revocation journal, and every restore re-applies them
  ([R-REPO-061](../spec/repositories-and-proxy.md#r-repo-061--narrowings-of-a-repository-in-the-revocation-journal),
  [journal_replay.go](../../internal/repository/journal_replay.go)). Replay only narrows, and the journal can be written by
  whoever holds the runtime S3 credential, so each part that could widen what the restored repository serves disables the
  repository instead and reports the entry `suspended`:
  - a member removal whose member holds a claim of scope `members` while any other member stays, because the claim would leave
    effect in that virtual repository and its names would reach the member that stays, a remote one or a local one that does not
    hold them (Q-REPO-248);
  - a pin rule that a claim in effect or another rule overlaps, because a rule is the one way a claimed name reaches a remote
    member (Q-REPO-249);
  - an include list that shares no pattern with the restored one, because an empty list admits everything (Q-REPO-247);
  - a manual claim that overlaps a claim in effect together with it, because it could take names from the other repository; the
    claim is created and its repository disabled, and a claim of a disabled repository stays in effect (Q-REPO-250).

  An entry never adds a member, a pattern to an include list or a member to a pin rule, and an auto claim is not created where
  another repository's claim covers the name. A setting of the upstream, of uploads or of the format that was tightened after the
  restore point disables the repository until an administrator has looked at it
  ([Q-REPO-61150](../spec/repositories-and-proxy.md#q-repo-61150--a-setting-tightened-after-the-backup-disables-its-repository-after-a-restore-until-an-administrator-has-looked-at-it)).
  An Alpine remote's list of directories that changed since is reported and closes only a mirror that would keep a directory taken off
  ([Q-REPO-8300](../spec/repositories-and-proxy.md#q-repo-8300--a-restored-list-of-an-alpine-remotes-directories-closes-the-remote-only-where-a-mirror-would-keep-a-directory-taken-off-and-is-reported-otherwise)).

### For whom a prefix is reserved is shown to who manages the repository or reads its configuration

A reservation's owners and who added them are names of users, groups, service accounts and CI mappings. `GET …/claims`
([claims_api.go](../../internal/api/v1/claims_api.go) `readsRepositoryConfiguration`,
[Q-API-629](../spec/repositories-and-proxy.md#q-api-629--for-whom-a-prefix-is-reserved-is-configuration)) is open to every reader of the
repository, an anonymous one of a public repository included, and splits what it says:

| Reader | Pattern, scope, source, time | That it is reserved | Owners, who added them |
|---|---|---|---|
| Holds `manage`, reads or writes the configuration, or an Owner of the project | yes | yes | yes |
| Any other reader; a decision that fails | yes | yes | `null` |

The reduced form has an `ETag` of its own that no write takes. The owners of a package that was published stay visible to its readers
(R-AUTHZ-019), also when a reservation made them its owners.

### The page of a name shows claims to a reader of the configuration only

The page of a namespace, a scope or a path prefix (R-UI-220, `GET /api/v1/packages/namespace`,
[namespace_api.go](../../internal/api/v1/namespace_api.go)) answers the claims, the number of the automatic ones and the package ownership of a
local repository only to a caller who may read that repository's configuration: a holder of `repositories:read-config`, or an Owner
of its project, as `GET /api/v1/projects/{project}/repositories/{key}` decides its full document, and within what the request's
endpoint exposes (`visibleKeys`). Any other caller gets `publishing: null` and the packages it may read through the package list. The
only principals it names are a reservation's owners, and a repository whose configuration the caller may not read is neither named nor counted, so a claim of another
project's repository stays unseen there, also where it decides a name in this project's virtual repositories.

## Virtual resolution: what the engine decides per caller

The routing above is the same for everybody; the engine ([virtual.md](../developer/virtual.md)) adds what depends on the caller
([R-AUTHZ-009](../spec/authorization.md), [R-REPO-019](../spec/repositories-and-proxy.md), [R-REPO-020](../spec/repositories-and-proxy.md)):

- **A member the caller cannot read is never consulted.** `Resolver.Plan` asks `MemberUsableOn` for each member the route kept and
  leaves the others out, so a package that exists only in such a member answers 404, byte for byte as a package that does not exist
  (tested for artifacts and documents, `TestR_AUTHZ_009_PerMemberDecisions`). A document a format filters by name (a Conda index, a Cargo
  search) is planned anywhere in each member, so a caller whose grants name packages uses the members it reads names of, and the format
  shows it those names alone; a member it reads nothing of stays out (Q-AUTHZ-456).
- **A merged document is shared only between callers owed the same bytes.** The key of the merged-metadata cache holds the readable
  members, whether the caller may fill each remote member and the endpoint (Q-REPO-110), so a caller who may not fill a mirror, or who
  is on an endpoint with `cache_fill: false`, never receives the entry of one who may. The entry validates itself against the
  `rev_seq` of the local members on every hit and lives in the replica's memory only.
- **A caller who may not fill a mirror is offered only what it can download.** The engine marks the part `Restricted`, and the format's merge
  lists of it only what the member has cached. Check 5 of the conformance kit holds every format with a virtual adapter to it
  ([Q-EP-97](../spec/endpoints.md#q-ep-97--the-conformance-kit-holds-every-formats-merge-to-restricted)): a format whose virtual
  class merges its members' documents by its merge (the case is derived from every case of its `Merge` fixture), OCI by the tags whose manifest the member stored ([oci-virtual.md](oci-virtual.md)), Debian, whose index is
  one signed document for every caller, by a cached-only index the build writes where such a caller can exist ([deb-virtual.md](deb-virtual.md)).
  RPM, whose merged metadata are one signed document for every caller, serves such a caller a cut of them, signed at the request, that
  lists a remote member's package only where the member caches it
  ([Q-RPM-98](../spec/formats/rpm.md#q-rpm-98--a-caller-who-may-not-fill-a-remote-member-reads-the-cut-on-every-endpoint)); its merge
  runs in a job, so its fixture skips check 5.
- **The explanation names no member the caller cannot read.** Such members are a count, the claimants of `decidedBy` are filtered by `read`, and
  the keys appear only for a holder of `repositories:read-config`. The claim or pin pattern itself is shown (H-7 names the same disclosure).
- **A passed shadowing check names repositories by `read`.** Who passes on `manage` or `content:bypass` is told in which virtual
  repositories the version stands in front of a remote's package. A virtual repository is named where they read it; one they do not read is
  neither named nor counted. Its remote member is named where they read that one too; one they do not read stands without a name, once for
  its virtual repository. The note of a copy and the header `Quader-Shadows` say the same
  ([Q-REPO-219780](../spec/repositories-and-proxy.md#q-repo-219780--who-puts-a-version-in-front-of-a-remotes-package-is-told-after-the-act)).
- **A refused shadowing check names packages by right.** Who reads the package or administers its repository is told its name, a
  `repository-admin` and a provisioning pipeline without a content right included. Everybody else gets `403 shadowing_withheld` and no
  confirmation: none is made where a name is withheld
  ([shadow_names.go](../../internal/api/v1/shadow_names.go),
  [Q-REPO-15350](../spec/repositories-and-proxy.md#q-repo-15350--a-refused-shadowing-check-names-a-package-to-who-reads-it-or-administers-its-repository)). That a name is withheld shows ([H-5307](#h-5307--a-refused-shadowing-check-tells-that-a-repository-the-caller-is-not-shown-holds-a-name)).
- **The shadowing check fails closed.** An upstream that cannot be asked, a stored-state read that fails and a replica without the remote engine
  refuse a `deploy` holder; a `manage` holder proceeds on an undetermined answer and the commit records it. The probe of a package document
  stores nothing and no negative entry is read or written for it, so a forged entry in Valkey cannot admit a write. Each remote repository
  is probed once per publish (Q-REPO-115), for each further document its format names. A directory's package lists that were asked for and not
  settled are held in doubt by the replica for the time the answer named, a minute at most: the hold refuses a `deploy` holder without a
  request and admits nothing
  ([Q-REPO-8240](../spec/repositories-and-proxy.md#q-repo-8240--a-directory-the-check-could-not-settle-is-not-asked-for-again-for-the-time-its-answer-named)).
  A `403` counts as a missing directory only where the same remote reads the same upstream after it and the directory's index is refused
  again after that read
  ([Q-REPO-153590](../spec/repositories-and-proxy.md#q-repo-153590--a-folder-the-upstream-refuses-counts-as-missing-only-with-a-later-read-of-the-same-upstream)).
  A configuration change asks a remote member with its stored settings and credentials alone, whatever its format; a member that the same
  change creates, whose upstream settings it changes, or for which it writes a credential value, is not asked and not read, and its names
  are confirmed unchecked, also where another entry of the same batch asks the member as it is stored ([Q-REPO-8370](../spec/repositories-and-proxy.md#q-repo-8370--a-configuration-change-asks-a-remote-member-as-it-is-stored-or-not-at-all)).
  Another upstream address of a remote member asks for every name a local member serves in front of it
  ([Q-REPO-8380](../spec/repositories-and-proxy.md#q-repo-8380--another-upstream-address-of-a-remote-member-asks-first-and-the-new-upstream-is-not-asked-before-the-address-is-stored)).
  A Debian virtual repository that serves a further suite, component or architecture of its remote members, and an RPM one that serves a
  further path, asks for the held names a remote member serves there and served nowhere in what was served before
  ([Q-REPO-205360](../spec/repositories-and-proxy.md#q-repo-205360--a-virtual-repository-that-serves-more-of-its-remote-members-asks-first)).
- **A copy is not checked against the remote it comes from, where it hides nothing of it.** In a format that declares its versions fixed
  (Cargo, Go, npm, NuGet, pub, PyPI), a `deploy` holder copies a version a remote fetched into the local repository beside it. Three things
  bound it: every other remote beside the target is asked, the first version of the repository's own under the name is checked and claimed
  as a first publish, and a priority member's copy is checked against its source too. A copied version keeps the marks it was copied with (a yank, a deprecation, a
  retraction, its listing state), and only `manage` changes them. A mark the upstream sets later stands on the remote's version, and advisories are matched against the copy
  as against the remote's (R-VULN-010). What a virtual repository says of the package as a whole (npm's `latest`, pub's discontinuation)
  is not taken from a copy while a remote member says it. A format that declares nothing is asked whole. A
  configuration change asks no remote member about a name held only as such copies, unless a claim of the local member leaves the remote out
  ([Q-REPO-233980](../spec/repositories-and-proxy.md#q-repo-233980--a-copy-out-of-a-remote-is-not-checked-against-that-remote-where-it-hides-nothing-of-it))
  or the change makes the local member a priority member in front of a remote that is none
  ([Q-REPO-249710](../spec/repositories-and-proxy.md#q-repo-249710--a-member-switched-to-priority-is-asked-about-the-names-it-newly-hides)).
- **A remote nobody has used yet is asked too.** Where a format's indexes stand beside the packages and the remote stored none of a
  directory the format names for the publish, the upstream is asked for it: apk names the upload's directory and the directories the remote
  names, Conda `noarch`, the platforms Quader knows and the upload's subdir. A configuration change asks the same for each name a local
  member holds, from its first file, and asks a disabled member only for the write that enables it
  ([Q-REPO-8360](../spec/repositories-and-proxy.md#q-repo-8360--a-configuration-change-has-the-directories-of-the-held-names-read-with-the-remotes-stored-settings)).
  Each index found is verified, bounded and stored by the
  system, never on the publisher's behalf and whatever `cacheFillAction` says
  ([ADR-945](../decisions.md#adr-945--a-name-server-names-every-index-set-a-publish-has-to-have-read)). It stays stored also where the
  change is then not confirmed and the remote stays disabled; a disabled remote serves it to nobody.
  The fetch is the remote engine's, which answers a remembered `404` from Valkey with a refusal, never with an admission; that an upstream
  lacks a directory is remembered by the replica that asked, in its memory alone. What is not asked:
  [H-4036](../spec/formats/alpine.md#h-4036--a-name-the-upstream-lists-only-in-a-directory-quader-does-not-ask-for-is-not-found-by-the-shadowing-check),
  [H-4110](../spec/formats/conda.md#h-4110--a-name-the-upstream-lists-only-in-a-subdir-quader-does-not-ask-for-is-not-found-by-the-shadowing-check);
  a stored index is renewed before a name counts as not served, and decides as it is where that fails
  ([H-5204](../spec/repositories-and-proxy.md#h-5204--the-shadowing-check-goes-by-an-index-as-it-is-stored-where-it-cannot-be-renewed)). One read before an invalidation, such as a change of
  the credential, decides nothing until it is renewed, also once the invalidation's row is deleted
  ([Q-REPO-192010](../spec/repositories-and-proxy.md#q-repo-192010--the-check-renews-a-stored-index-before-it-answers-not-served)).
  A package of an RPM remote's list that Quader leaves out counts by its name, and where a root has more than 1,000 of them every
  name without a row does; one without a name that reads is not known to the check
  ([Q-RPM-9710](../spec/formats/rpm.md#q-rpm-9710--an-entry-of-an-upstreams-lists-that-does-not-read-costs-only-itself)).
- **Every remote format can answer the check.** A format whose packages have no document is asked through its `NameServer`, and `Register`
  refuses one with package names and the classes `remote` and `virtual` that has none, so no format lands whose check has nothing to ask
  ([formats.go](../../internal/formats/formats.go) `checkNameServer`;
  [Q-ARCH-1342](../spec/architecture.md#q-arch-1342--register-refuses-a-format-whose-remote-cannot-answer-the-shadowing-check)).
- **A configuration change during a first publish cannot let it through unchecked.** The check runs before the transaction, on the
  replica's snapshot, and hands what it read to the commit (`ShadowBasis`); the publish's pre-commit step reads it again after it holds
  the local repository L's row. What moved answers 503 `shadow_check_unavailable` and stores nothing, and the next attempt is checked; a
  change that meets the step waits for the commit, and its own check asks `shadowing_unconfirmed` for the committed name. A claim of L
  that covers the name when the step runs approves the publish in every order ([routing.go](../../internal/repository/routing.go)
  `ShadowBasis`, `confirmExposure`; Q-ARCH-1118):

  | Change | The step compares | What orders the change with the step |
  |---|---|---|
  | A member list that lists L, before or after the change | the members of each virtual repository with a remote member | the change takes the repository locks of the virtual repository, of those above it and of the members it adds exclusively; the step shares those of L and of the virtual repositories above L (Q-REPO-624) |
  | A virtual repository's patterns, pin rules or switch | its `config_version` | the same: every update of a virtual repository takes its own repository lock and those above it exclusively |
  | L's own patterns | L's `config_version` | the update takes the lock of L's settings exclusively; the step shares it (Q-ARCH-97070) |
  | A remote member switched on (R-REPO-068, or `disabled` cleared) | the member's `config_version` | the same lock of the member |
  | A claim of another repository that decided the name, removed or narrowed | its pattern and scope | `PutClaims` and the replay of claims take `(4, 5)` exclusively first; the step shares it, before L's row |
  | The repository whose claim decided the name, deleted | that it is not being deleted | the same lock of that repository; the step shares it with the remote members' in id order |
  | L's own claim that covered the name, removed | L's claims, when nothing else holds | `PutClaims` takes L `FOR NO KEY UPDATE` |

  A version moves with every write of a configuration, also one that leaves the routing as it was, and a replica's snapshot follows a
  write within the change log's bound (every writer of `config_version` notifies `repo_config`): in that time a first publish into a
  member answers 503 where it need not.

## Members of the project `upstream` and placeholders

Built ([repositories-and-proxy.md](../spec/repositories-and-proxy.md) R-REPO-071, R-REPO-072; [virtual.md](../developer/virtual.md#members-of-the-project-upstream-and-placeholders)).
A virtual repository lists `upstream/<key>` beside its own project's repositories, and no repository of any other project: the document
rule refuses every other qualified name, and the guard AI006 refuses the row of a member of another project whatever wrote it. What the
routing above does with such a member:

- **It is a remote member like any other.** Pin rules name it by `upstream/<key>`, so a repository of the own project with the same key is
  not the same member (and the two are not both members, Q-REPO-401); a `members` claim of a local member keeps the claimed names away from
  it; a `global` claim and remote refusal hold for it, also addressed directly; `dependency_confusion_unprotected` counts it, active or
  not. Its key is the same in every installation, so the explanation names it to every caller, as `no-read` to one who cannot read it.
- **A member that is not switched on is a placeholder**, dropped as a disabled member (`Routing.Route`), and skipped by the shadowing
  check and the auto claim (`Routing.ExposureSet`, both in [routing.go](../../internal/repository/routing.go)); a system repository of
  `upstream` named by a row anyway is dropped the same way. A placeholder takes effect again on every replica when an administrator
  switches the repository on, with no write to the virtual repository
  ([H-1026](#h-1026--switching-a-well-known-repository-on-widens-every-virtual-repository-that-lists-it)).
- **The 404 says why** only where the placeholder would have been consulted (patterns, pin rules, claims) and only to a caller who would
  read it once it is on (a user flagged external is not told about an `internal` one), so the sentence never names a member for a name it
  would not have served. Whether a 404 carries the sentence tells, like the explanation, whether a claim or a pin rule takes the name
  elsewhere: the observation of H-7, no more. An endpoint with exposure rules names no placeholder (R-EP-018).

## What this does not cover

The gaps of the spec pages whose mechanism this page describes:

- [H-5304](../spec/formats/vsx.md#h-5304--a-remote-without-a-copy-answers-no-manifest-its-upstream-does-not-list): a remote of VS Code extensions that keeps no copy answers `404` for a manifest its upstream does not list and for an extension's web resources.
- [H-7](../spec/repositories-and-proxy.md#h-7--claimed-names-are-observable): claimed names are observable.
- [H-9](../spec/repositories-and-proxy.md#h-9--member-scoped-claims-do-not-protect-other-virtual-repositories): member-scoped claims do not protect other virtual repositories.
- [H-10](../spec/repositories-and-proxy.md#h-10--a-publish-the-shadowing-check-allows-or-cannot-see-shadows-public-packages-for-every-consumer): deploy on a local member shadows public packages for every consumer. A virtual repository that is disabled is in no exposure set; the change that switches it on asks for every name its local members hold in front of its remote members.
  A configuration change that would shadow asks first, and its check ends after 10 s
  ([Q-REPO-45760](../spec/repositories-and-proxy.md#q-repo-45760--the-asking-of-a-configuration-change-ends-at-one-bound-and-what-is-late-is-confirmed-unchecked)):
  a name listed as not checked may be one a remote member serves, and who confirms it decides without knowing.
  A remote member that is disabled is not asked; the change that enables it asks for the names published beside it meanwhile,
  every member with its stored settings. Another address of a remote member asks first; its names are confirmed without a comparison. An
  address stored while the member is disabled asks nothing, and the change that enables the member compares the names with it, at that
  try or a later one. For that check alone the index of a CRAN, Debian, Helm or RPM remote is read while the remote is stored disabled: in the
  stored configuration version; a fill may begin until 15 minutes after the last try and runs to its own end, at most 10 minutes later;
  no client is served by it
  ([Q-REPO-142090](../spec/repositories-and-proxy.md#q-repo-142090--the-check-of-a-change-that-enables-a-remote-has-its-index-read-while-it-is-disabled)).
- [H-4036](../spec/formats/alpine.md#h-4036--a-name-the-upstream-lists-only-in-a-directory-quader-does-not-ask-for-is-not-found-by-the-shadowing-check):
  an Alpine name the upstream lists only in a directory Quader does not ask for is not found by the shadowing check.
- [H-4110](../spec/formats/conda.md#h-4110--a-name-the-upstream-lists-only-in-a-subdir-quader-does-not-ask-for-is-not-found-by-the-shadowing-check):
  a Conda name the upstream lists only in a subdir Quader does not ask for is not found by the shadowing check.
- [H-5277](../spec/formats/conda.md#h-5277--an-index-the-upstream-refuses-for-a-time-is-read-as-a-directory-it-lacks):
  a Conda or Alpine index the upstream refuses for a time is read as a directory it lacks.

### H-1026 · Switching a well-known repository on widens every virtual repository that lists it

Stage: the state of a well-known repository (R-REPO-068, built: an administrator switches one on) and the placeholders of R-REPO-072 (built).
Subject: the names that the virtual repositories listing it resolve.

- **Live by design since the switch of R-REPO-068 is built (the owner's placeholder, "b").** While a listed well-known repository is off, a name that no
  local member holds answers 404 through the virtual repository. The moment an administrator switches it on, such a name resolves from
  the public registry in every virtual repository that lists it, with no change there and no event in the team's audit. A team that
  listed `upstream/npmjs` while it was off, did not claim its internal names and relies on the 404 for a name it has not published yet,
  gets the public package of that name: the dependency-confusion case of R-REPO-023, opened by someone outside the team. The first
  publishes made while it was off were not checked against it (the shadowing check skips a placeholder), so a public package of a name
  a team published in that time is shadowed without the check's `manage` decision; the switch itself asks for those names
  first (Q-REPO-502), as does a new address set for it while it is on (Q-REPO-8380), and the auto claim keeps them local.
- **What protects**: the auto claim of every first publish (on by default), manual claims and pin rules, which hold for the member before
  and after the switch; the warning `dependency_confusion_unprotected` counts a placeholder as a remote member when the list is saved.
- What makes it real: a virtual repository with `local.autoClaim: false` or without claims for names it means to publish later.

### H-303 · A format setting is stored and returned as given, so a format's schema must not hold a secret

Component: the member named after the format in the repository document (`npm`; R-REPO-004, Q-ARCH-229) and the settings form rendered
from the format's schema ([web-ui.md](../developer/web-ui.md#the-repository-settings-form-rendered-from-the-formats-schema), Q-UI-78).
Subject: every holder of `repositories:read-config` and every Owner of the repository's project, who read the member in
`GET /api/v1/projects/{projectKey}/repositories/{repoKey}` and see it on the edit
form, in its API tab and in the conflict dialog (the audit event names the changed member, not its value). The upstream credential of a remote repository is
sealed and answered as `{"set": true}` ([data-and-secret-flow.md](data-and-secret-flow.md)); the format member has no such
treatment: what a format declares in its schema is stored in `repositories.config` and returned as it was written. `catalog.Register`
refuses a schema member marked `writeOnly` or `format: password` ([settings.go](../../internal/formats/catalog/settings.go)), so a marked
secret never becomes a setting. Dormant: npm's settings are switches and strategies, and its `providerURL` refuses user information by its
pattern. What makes it real: a format that adds an unmarked setting carrying a credential, for example a token for an outside service; a
review of every change of a `settings.schema.json` is the remaining guard.

### H-329 · A format that reads a member without `rq.Member` skips the per-member read check

Component: the read stores and the package writer of the formats host, scoped by `formats.RepositoryAllowed`
([scope.go](../../internal/formats/scope.go), Q-ARCH-260). Subject: the members of a virtual repository a caller may not read. The stores
take the request's repository and every member below it, and refuse any other (`TestR_ARCH_009_TheStoresRefuseARepositoryOutsideTheRequest`).
They do not know whether the caller may read a member, and `rq.Member` does not ask: it only makes the request for the member. The right is
asked by the resolver's plan, which leaves out every member the caller cannot read, by `Host.Authorize`, or path by path. A handler that
walks `rq.Repo.Members()` and does none of the three skips R-AUTHZ-009 rule 2.

- **Dormant.** Every format with a virtual class walks its members. Read on 2026-12-28: a walk that lists or serves goes through one of the
  three, or reads the members' settings alone; NuGet's search is held by `TestR_NUGET_018_SearchMergesTheLocalMembers`.
- Some walks read every member for every caller, and their answer names no member: whether a local member holds a Go module (Q-GO-39), a VS
  Code extension (Q-VSX-32) or a version of an RPM package that an exposure rule decides, and the union of what npm's remote members
  publish as registry keys and Composer's announce as lists.
- What makes it real: a new handler that walks the members, reads their stores and puts what it finds into an answer.

### H-274 · A stored claim that does not parse protects nothing

Component: the claim index ([claims.go](../../internal/repository/claims.go) `buildClaimIndex`). Subject: the names of a claim row whose
pattern is outside the two admitted forms. Live with milestone M2. The service validates every pattern before it writes, and the
column only bounds the length, so such a row can come from a manual edit of the database or from a restore of a damaged dump. The
index skips it and logs `a stored claim does not parse and protects nothing` at error level; the names it was meant to cover resolve
as unclaimed (tier order, then the remote members) until the row is fixed. The pattern of a repository document that does not compile,
by contrast, disables the repository. What makes it real: a restore from a dump that was edited by hand. The remedy is to
read the log line after a restore and to replace the claim through the API.

### H-5045 · A name first published at the bound of the automatic claims is not claimed

Component: the auto claim of a first publish ([routing.go](../../internal/repository/routing.go) `decideAutoClaim`, Q-REPO-747). Subject:
the names first published into a local repository that already holds 10,000 automatic claims, where no manual claim covers them. Live, and
rare: it needs more than 10,000 names in one repository. Such a publish goes on without a claim, and a virtual repository that also lists a
remote member then offers a public package of that name beside the private one, once somebody registers it.

| What holds | What does not |
|---|---|
| The shadowing check asks the remotes at the first publish (R-REPO-048) | It is not asked again for a public package registered later |
| The names claimed before the bound, and every name under a manual claim | A new name outside both |
| The deploy's audit event says `claim: limit`, the section **Names** warns a manager | The publisher is not told |

What closes it: a manual claim of the names' prefix, or a pin rule in the virtual repository. Names without a common prefix need a claim
each, up to 1,000.

### H-5300 · A claimed package of a remote stays listed where a nested repository's pin rule takes the name from the remote

Component: the package list and the suggestions of the search ([refused_names.go](../../internal/repository/refused_names.go)
`liftsThrough`, Q-REPO-18850). Both show what a remote stored of a globally claimed name to the reader of a virtual repository whose own pin
rule names the remote, also where a nested repository on the way pins the name to another member: `liftsThrough` states two of the three
conditions. The route drops the remote there, no page names the virtual repository with the package, and nothing is served. Dormant: it
takes pin rules for one name at two levels.

### H-3555 · A batch holds the locks of its entries until its last entry

Component: batch-create, batch-update and batch-delete (R-REPO-014, Q-REPO-574, Q-REPO-102370).

Subject: the changes other callers make while a batch runs, in the batch's project and outside it. Live. A run of a batch is one
transaction and holds the locks of its entries to its end; a batch of updates or deletes takes most of them before its first entry. A
batch whose entries ask remote members runs again with the answers, at most three times, each run to its last entry under these locks, and
holds none of them while the remote members are asked.

| What waits for the batch | Where | When |
|---|---|---|
| A change of the project (its level, its members, its deletion, a move into or out of it); a change of a repository the batch changes or that a virtual repository it creates or changes lists, and the start of an upload or a download in such a member, its claims and its keys; a first publish into a repository the batch changes or below a virtual one | The batch's project | Every batch |
| The create, the change and the delete of a virtual repository, the delete of a repository a virtual one lists, and a change that is checked for shadowing (a listed member's patterns, switch or address, a claim removed or narrowed, a well-known repository switched on) | **Every project**: the lock of virtual membership is one for the installation | The batch creates, changes or deletes a virtual repository, deletes a repository a virtual one lists, or makes a change that is checked for shadowing |
| A change of a well-known repository, the start of a download queued in it | The project `upstream` | The batch creates or changes a virtual repository that lists it |

Bounded by: `repositories.batch_limit` entries, and `database.request_statement_timeout` for each statement of the batch; the transaction as
a whole has no bound. A request that waits ends at its own `database.request_statement_timeout`, or at `database.session.lock_timeout`, with
503 `change_in_progress` or `repository_busy`, and stores nothing.

A single change that is checked for shadowing holds the lock of virtual membership from its first lock to its commit, as a save of a
virtual repository does, and so through its own waits for a settings' lock or a row. Every other such change and every save of a virtual
repository of the installation waits meanwhile, and ends as above. A pull and a publish do not take the lock.

What makes it real: a holder of `repositories:write-config` or an Owner of one project who sends large batches with a virtual repository
or with changes that are checked for shadowing back to back.

### H-3556 · A batch-get looks up as many unknown keys as it names

Component: batch-get (R-REPO-014). Subject: the lookup of keys the snapshot does not hold (R-ARCH-011 step 2). Live with RS-7. The
decision point looks up every key of the request the grant index does not hold, so a batch-get of `repositories.batch_limit` invented
keys costs that many indexed queries where a single read costs one, for one request of the rate limit. The negative cache
(`cache.unknown_repo_keys`, 60 s) still bounds each distinct key to one query per lifetime. What makes it real: a caller who sends
batch-gets of fresh invented keys; anonymous callers reach it only while a `public` level opens something.

### H-132 · A replica enforces the previous repository settings until its snapshot is rebuilt

Component: the repository snapshot (R-REPO-049). Subject: `disabled`, `hideExistence` and the
include and exclude patterns of a repository whose settings were just changed. Live with milestone M1. The replica that
handled the write applies the change at once; every other replica applies it when the change-log poll or the Valkey
message reaches it, at most `cluster.epoch_poll_interval` plus one query and the rebuild without Valkey (2 s with the
defaults, [architecture.md](../spec/architecture.md) R-ARCH-018). Within that window another replica still serves a
repository that was just disabled, answers an anonymous read on a repository whose level was just lowered, or admits a path that a pattern now excludes. The grant index of the authorization area has the same
bound for grants. What makes it real: a change made to stop an exposure that is under way, while a client keeps
requesting through a replica that has not polled yet.

### H-133 · Paths are compared byte for byte, without Unicode normalisation

Component: `CleanPath` and the items store. Subject: lookalike paths. Live with milestone M1. `Report.pdf`, `report.pdf`
and two spellings of `é` (one precomposed code point, one letter plus a combining accent) are four different paths, and a
generic repository stores all of them. A person reading a listing, or a pattern written for one spelling, can mistake one
for another. The rule is deliberate: Quader never rewrites what a client sent, and an include or exclude pattern
therefore matches exactly the bytes it is written with. What makes it real: a repository whose uploaders are not
trusted and whose consumers pick files by reading names; the remedy is to grant `deploy` only to accounts that
publish.

A name whose display order differs from its bytes is not among them. The bidirectional controls (U+061C, U+200E, U+200F,
U+202A to U+202E, U+2066 to U+2069, [internal/bidi](../../internal/bidi/bidi.go)) are refused in every path that is requested or
written by the item store, so `invoice<U+202E>fdp.exe` cannot list as `invoiceexe.pdf`; a download's `Content-Disposition` names the last segment of
such a checked path. One listing can still hold such a name: a remote Hugging Face model's, which repeats the upstream's file names. The
screen shows it without the controls; the API and the listing a client reads keep it, and the file is neither served nor stored
(Q-HF-184). Still admitted, because scripts and emoji need them or they reorder nothing: the
joiners U+200C and U+200D, the zero-width space U+200B and the byte order mark U+FEFF, which can make two paths look alike.

The other characters that are not displayed are admitted as well, in paths, display names, token descriptions and preset labels: the soft
hyphen U+00AD, the word joiner and the invisible operators U+2060 to U+2064, the line and paragraph separators U+2028 and U+2029, and the tag
characters U+E0020 to U+E007F. They reorder no character of a line; a page shows U+2028 and U+2029 as signs (R-UI-14180). They can make two names look alike, as letters of another script can, and a refusal
would close nothing: two projects may have the same display name. The key identifies a project, the username a person. A property key
refuses them all, because it is an identifier with reserved namespaces.

| Name chosen by a user or an upstream | Bidirectional controls |
|---|---|
| Path of any format, item path of the API, path of a mirror pass, Debian `Filename` of an upstream index | refused |
| File path of a Hugging Face commit, name of a new branch or tag | refused |
| File name in the listing of a remote Hugging Face model | taken out on the screen; the file is neither served nor stored |
| npm name looked up, npm dependency name of a manifest | refused (the dependency is left out) |
| Project display name, registry preset label, user display name set by an administrator, personal or service-account token description | refused |
| Property key | refused, with every other character that is not displayed ([item-properties.md](item-properties.md#bounds)) |
| Property value | admitted; the block **Properties** draws each as a named mark, in the order of the value's characters, and the editor names them under the field. An allowed value of a property set: refused |
| User display name sent by the identity provider | taken out |
| Keys, user, group and account names, OCI names and tags, npm dist-tags, NuGet IDs, Ansible and Debian names | cannot hold them (ASCII or letter-only grammars) |
| Descriptions, administrator notes, package metadata, the paths in an image's layer | admitted: prose in a right-to-left script uses the marks. A page shows each as its sign, `a[RLO]b`; a mark stays in a text of a right-to-left script ([R-UI-14180](../spec/api-and-ui.md#r-ui-14180--no-text-changes-the-order-in-which-a-page-shows-it)). The API and a client's answers keep them |
| A rendered document (a README, an advisory) | admitted in prose; code and preformatted text lose them ([untrusted-markup.md](untrusted-markup.md#what-it-can-make-a-browser-do)) |

The sign is the web application's. A Bastion's server writes the metadata as it is into the pages it serves
([render.go](../../internal/bastion/gui/page/render.go)): into the head (the title, the description and the structured data) and into the
text for readers without scripts. The application sets the title anew and replaces that text when it starts; the description and the
structured data stay as written.

### H-4397 · A public Ollama model without `latest` is claimed by the first push of another tag

Component: the shadowing check's probe of an Ollama remote member (R-REPO-048, formats/ollama.md R-OLL-015, Q-OLL-51), whatever its
upstream. Subject: a writer without `manage` who pushes the first version of a name through a local repository that a virtual repository
holds beside such a remote; an administrator whose configuration change the check reads (Q-REPO-502).

- **Live, by the protocol**, which lists no tags. The check asks the upstream for the pushed tag and `latest`, a configuration change's for
  `latest` alone, and reads no page of ollama.com (the owner's decision of 2026-12-20,
  [Q-OLL-75](../spec/formats/ollama.md#q-oll-75--ollamacoms-tags-page-is-read-at-a-persons-lookup-and-nowhere-else)). A model that has
  neither is not seen: `glm-5.4` of ollama.com's library, whose one tag is `cloud`, or a GGUF repository on Hugging Face without `latest`.
  The push passes, the auto claim keeps the name local, and the virtual repository serves the team's model under the public name.
- **What protects**: a tag of the name the remote stores serves it (Q-OLL-63), so a model a client pulled through the remote is seen;
  claims and pin rules hold as for every format.
- What makes it real: a team that pushes a model under such a name before anyone pulled it through the remote.

### H-4665 · An offline Debian or RPM remote whose stored index only the upstream would make readable refuses a first upload beside it

Component: the shadowing check's `NameServer` of Debian and RPM (R-REPO-048, formats/debian.md
[Q-DEB-300](../spec/formats/debian.md#q-deb-300--an-offline-remotes-scope-is-settled-by-the-indexes-it-stores), formats/rpm.md
[Q-RPM-200](../spec/formats/rpm.md#q-rpm-200--an-offline-remotes-root-is-settled-by-the-index-it-stores)). Subject: a writer without
`manage` who uploads the first version of a name into a local repository that a virtual repository shares with such a remote.

- **Live, fail-closed.** A stored index without rows keeps the answer unknown until its parse, which reads the form it prefers. Where the
  remote stores another form alone, the parse fails offline and the upload is `503 shadow_check_unavailable` while the remote stays offline.
  A member with **manage** passes. Derived from the code, not run.
- What makes it real:

| Format | What the offline remote stores |
|---|---|
| Debian | the index in a compression the parse does not prefer, never parsed, or an index file without its suite's release document |
| RPM | `primary_db` alone, or a `primary` at a name without a hash that no longer is the one `repomd.xml` names |

### H-5307 · A refused shadowing check tells that a repository the caller is not shown holds a name

Component: `checkShadowing` (R-REPO-048). Subject: a caller who may make a change that moves names and does not read a local member that
holds one of them, such as a holder of `manage` on one member of a virtual repository.

- **Live.** Such a change answers `403 shadowing_withheld` where that member holds a name the change moves, and is stored where it holds
  none; with prefix claims of their own a holder of `manage` narrows this down to names.
- **What protects:** a change that passes is a stored write that changes the routing and is audited. A refused one stores nothing and is audited.
- What makes it real: a policy that grants `manage` on one member of a virtual repository to somebody who may not read the others, where
  these hold names the change moves.
