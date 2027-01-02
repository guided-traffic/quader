# Permissions

Status: implemented in M1 for the decision engine, the compiled grant index and its propagation, the token scope as a
ceiling, system roles, the epochs of `Quader-Authz-Min-Epoch` and the decision audit. M2 adds the populate check and package
ownership in the decision point, and their callers: npm's writers ask the ownership question for a publish, a provenance
bundle, a dist-tag write and an unpublish, the generic layer asks it for every delete of npm content through `/files/` and the
items API (Q-AUTHZ-161), the remote engine asks the populate check before a fill, the virtual engine asks `MemberUsableOn` per
member and the shadowing check before a first version, and the host decides a format's write again when it commits
(Q-ARCH-225). The role bindings of the system configuration (`authz.role_bindings`, applied by `quader migrate`) and the
auditor's metadata read (`content:metadata-read`) are built. Projects, their members and roles are on [delegated-administration.md](delegated-administration.md);
[what the engine does with them](#projects-and-project-policies) is below.

This page says what keeps a request from doing more than it was granted, how long a removed grant can still work, and what
an attacker who controls one of the inputs gains. The mechanics are in
[developer/authorization.md](../developer/authorization.md); the rules are in [spec/authorization.md](../spec/authorization.md).

## Where a decision is made

```text
 client ──► edge ──► authentication stage ──► handler ──► authz.Engine ──► compiled grant index (replica memory)
                      (credential → Principal)            Decide / Require        ▲
                                                                                  │ rebuilt from PostgreSQL
                                                         cluster.Changes ─────────┘ (epochs; Valkey only hints)
```

- The only code that says allow or deny is `authz.Engine` ([decide.go](../../internal/authz/decide.go)); the management API
  asks it through the shared step of [authorize.go](../../internal/api/v1/authorize.go), so no operation reaches its handler
  without the check its declaration names, and an operation without a declaration stops the start.
- Handlers receive the subject the authentication stage built. A token carries no group list and no administrator flag:
  groups are resolved at request time and roles come from the role-binding table (R-AUTHZ-002, R-AUTHZ-010).

## What narrows and what widens

| Mechanism | Effect | Where |
|---|---|---|
| Deny by default | A request with no grant, no role and no `content:bypass` is refused; a fresh installation has no policy | `evaluate` |
| Allow-only grants | A grant only adds; an exclude pattern removes only inside its own resource set | `BuildIndex`, `globSet.match` |
| No implication | `deploy` does not imply `read`, `manage` does not imply `deploy`; presets are expanded when written | [action.go](../../internal/authz/action.go) |
| Token scope | Intersected with the owner's rights at use time; never grants; a malformed element admits nothing. An element that admits `read` on a virtual repository also admits `read` on the members reached through it, for that request only (Q-AUTHZ-163, below) | `scopeAdmits`, `scopeAdmitsThrough` |
| Roles through tokens | A token exercises roles only with `admin: true` (and only if the owner holds `admin` at that moment) or through `system` items the owner's roles grant; `content:bypass` is never an item | `capabilities` |
| Metadata read | `content:metadata-read` allows `read` on a coordinate of kind metadata or search of every repository and nothing else: no artifact, no write, no coordinate without a kind; the repository part of a token scope narrows it like a grant (Q-AUTHZ-172, [below](#the-auditor)). It downloads no stored file and no part of one: not by a download route, and not by a route of another kind whose answer is a stored file, a range of it or a member a caller names in it ([Q-ARCH-140600](../spec/architecture.md#q-arch-140600--a-read-decision-is-asked-by-what-it-names)). What a format names as a document of a version stays a document where it is read out of the stored file (an extension's manifest, readme, licence and icon; a NuGet package's icon, licence and readme); the routes that answer a stored file itself as a document are a pinned list there. It reads a tag's manifest, as the page shows it, and no blob; at the main installation its reads count as no download and start none ([Q-AUTHZ-42960](../spec/authorization.md#q-authz-42960--a-download-is-counted-for-a-caller-who-may-download-the-item)); what a Bastion reports of such a read is [H-5267](bastion.md#h-5267--a-bastion-reports-a-read-of-metadata-alone-that-it-answers-from-a-counted-entry-as-a-download) | `allowedAction`, `metadataKind`, `DecisionKind` of [decision.go](../../internal/formats/decision.go) |
| `anonymous` and `authenticated` | No policy entry, role binding, project membership or owner record names either: 422 `principal_not_allowed`, and the database refuses the row (`AI009`). A visibility level is the one way to open content to everyone or to every internal user ([visibility.md](visibility.md), Q-AUTHZ-279) | `LevelPrincipalNotAllowed`, `Ref.IsLevelPrincipal`, [00075_principal_builtins.sql](../../internal/meta/postgres/migrations/00075_principal_builtins.sql) |
| Endpoint ceiling | Consulted first for every action and every subject, `content:bypass` included; nil is none | [ceiling.go](../../internal/authz/ceiling.go) |
| A Bastion's distribution | A subject that came through a Bastion (a forward, the check's caller, the catalogue's renderer) reads only the repositories that Bastion distributes and writes nothing: consulted before every rule of the subject, administrators, `content:bypass`, system and certificate subjects included, and answered as a missing repository ([spec/authorization.md](../spec/authorization.md) R-AUTHZ-043) | [distribution.go](../../internal/authz/distribution.go) |
| Virtual repositories | `read` on the virtual repository is a gate, not a source of content rights. The gate is decided on the virtual repository with no package and no path, so a package or path pattern would narrow nothing there: a policy whose every selector names only virtual repositories (a key of one, or `@any-virtual`) and that carries one is refused with 422 `not_for_kind`, and a limit to some packages goes on a policy of the members (Q-AUTHZ-452). A policy stored before the rule still loads; its patterns never narrowed, so its decisions are unchanged. A member is decided on the request's coordinate; for a document the format filters by name (a Conda index, a Cargo search, a Helm index, RubyGems' `versions`, `names` and specs files, an Ansible remote's API root, role lookup and role search) anywhere in the member, so a caller whose grants name packages uses it and is shown its names alone ([Q-AUTHZ-456](../spec/authorization.md#q-authz-456--a-virtuals-member-is-decided-anywhere-in-it-for-a-document-the-format-filters-by-name)); a signed index of Debian, RPM or apk stays refused to it (H-4174) | `evaluate`, [validate.go](../../internal/authz/validate.go) (`virtualPatternFields`), [virtual/engine.go](../../internal/virtual/engine.go) (`memberCoordinate`) |
| Virtual repositories at `/files/` | A file read through a virtual repository is decided on the member that stores it, as a read through the virtual repository (the coordinate's `Addressed`): a caller who may read the virtual repository and not the member gets the `404` of a missing file, and the member's format, gates and delivery rules decide as at the member. Where the member does not serve the file, the next one that stores it is decided the same way, by the walk of the format's address; malware, a vulnerability block, a signature gate and a pending check end it (storage.md Q-STOR-795, Q-STOR-21500, `TestR_STOR_012_AFilesReadOfAPackageVirtualRepositoryServesItsMembersFile`) | [files/properties.go](../../internal/files/properties.go) (`servingMember`, `mayReadThrough`), [files/download.go](../../internal/files/download.go) (`memberWalk`) |
| Populate check | Bringing new content into a remote cache needs `read` plus the repository's `cacheFillAction`; the session cookie never populates, so a link or an image in another site cannot make an administrator's browser fill a frozen mirror (a screen's renewal asks the check without that refusal, [Q-REPO-626](../spec/repositories-and-proxy.md#q-repo-626--a-screens-refresh-asks-the-remotes-populate-check-without-the-session-cookies-refusal): through it a cross-site request can cause one revalidation, conditional where the copy has a validator, of each page of the package or version the remote already stores past its period, at most once per page, replica and 30 s pause, and never a new fill: a page the remote does not store is not read, not even one the renewed page links to; the renewed page's fill queues what every fill of it queues, such as npm's keys and OCI's signatures); an endpoint with `cache_fill: false` refuses every subject, the setting travelling in the subject so a collapsed or fanned-out decision keeps it; a Conda remote's index or shard asked by a caller whose read depends on the name is decided on the repository level, since such a grant matches no such path ([Q-CONDA-68](../spec/formats/conda.md#q-conda-68--a-caller-whose-read-depends-on-the-name-fills-a-remotes-indexes-and-shards-when-it-may-fill-the-remote-anywhere)), also as a member of a virtual repository ([Q-CONDA-74](../spec/formats/conda.md#q-conda-74--a-virtual-decides-its-members-for-a-caller-whose-read-depends-on-the-name-anywhere-in-each-member)) | [populate.go](../../internal/authz/populate.go), [formathost/remote.go](../../internal/formathost/remote.go) (`populate.on`) |
| Package ownership | On an enforcing repository a name is changed by its owners, `manage` holders and `content:bypass` only, however wide a `deploy` grant's patterns are; a new name under a reservation (a manual claim with owners, writable with `manage` and recent authentication) is started by the reservation's owners, `manage` and `content:bypass` only and belongs to the reservation's owners, so a project role's `deploy` no longer reaches another team's prefix (`TestR_AUTHZ_018_AReservationRefusesAndAdmits`); an imported name with versions and no owner needs `manage`; the claim of a first publish is decided by the primary key in the commit transaction, so two replicas cannot both claim. A file that joins a held version is such a change, by an upload (asked in its commit; kit check 27 refuses a format that does not) or by a copy (`copyWriter.copied`, `TestR_STOR_019_TheHostDecidesTheOwnershipACopierDidNot`). A delete through `/files/` or the items API is a change of every package whose files it removes, asked under each package's row lock in the transaction that removes them or queues their job; one refusal refuses the whole delete (`TestR_AUTHZ_018_RawRemovalsAskOwnership`, `TestR_STOR_018_ARawRemovalAboveTheSyncLimitAsksOwnershipBeforeItsJob`) | [ownership.go](../../internal/authz/ownership.go), [hooks.go](../../internal/formathost/hooks.go) (`FilesSeam.CheckRemoval`), [copy.go](../../internal/formathost/copy.go) |
| Paths that name nothing the repository holds | A path the format declares an answer for the repository as a whole (`catalog.Exposure.RepositoryPaths`: Go's relayed `supported`, `latest` and tiles of the public checksum database) matches every grant, token scope and CI mapping's grant of the repository, whatever its patterns, as the repository-level coordinate does: what it answers is the public database's, the same whatever the repository holds, and a lookup is still decided on its module, so a caller whose grants name modules learns nothing of another; without it such a caller read `404` from `supported` and its go command asked the public database itself ([Q-AUTHZ-460](../spec/authorization.md#q-authz-460--a-path-that-names-nothing-the-repository-holds-matches-every-grant-of-the-repository)) | [pattern.go](../../internal/authz/pattern.go) (`matchesIn`), [index.go](../../internal/authz/index.go) (`ofRepository`) |
| Raw paths of package formats | `/files/` and the items API decide a path of an npm repository on the package and the version the format gives it, so a grant's name patterns, a token scope's and an exposure rule's apply to the tarball as to the package; a path the format places in no package does not match a name set with any pattern (Q-AUTHZ-160, `TestR_AUTHZ_005_FilesDecideNpmItemsOnTheirPackage`) | [files.go](../../internal/files/files.go) (`locate`), [paths.go](../../internal/authz/paths.go), [pattern.go](../../internal/authz/pattern.go) |
| Paths on protocol routes | A format's handler names, with the package, the canonical path of the document or file it serves or writes (npm `<name>` or the tarball's path; NuGet `{id}/index.json`, `{id}/.registration/index.json`, the file's path, the version's `.nupkg` for a write; OCI the tag, manifest and blob paths, `<name>/_taglist` for the tags list and the catalog, and the subject's manifest path for referrers, Q-OCI-140), so a grant's, a token scope's and an exposure rule's path patterns decide each protocol read of a file and of a document on that path, as `/files/` decides it. A coordinate that names a package and no path does not match a path set with any pattern; the decision point's own package questions (a listing row, the ownership of a name, a forwarded audit's names, `POST /authz/check` without a path) and an exposure rule's document view and check-exposure are decided on the package document's path, and a check that names a path on the path's package. A version is decided as its package, on the package document's path: a path pattern names a package or a folder, never a version or a file of one, and the writers of grants, token scopes, CI inline grants and exposure rules refuse a pattern the format places inside a package (`catalog.Entry.InPackage`, Q-AUTHZ-255, [below](#versions-and-writes-decided-on-their-files-f-83)). A write is decided on every file it writes or removes (Q-AUTHZ-256, Q-AUTHZ-257). Kit check 13 fails a format whose handler authorizes a package without a path ([below](#path-patterns-on-the-protocol-routes), Q-AUTHZ-250 to Q-AUTHZ-254, Q-NPM-81, Q-NUGET-121) | [pattern.go](../../internal/authz/pattern.go) (`matchPath`), [package_path.go](../../internal/authz/package_path.go) (`atPackage`), [visible.go](../../internal/authz/visible.go) (`MayRead`), [exposure.go](../../internal/authz/exposure.go) (`ExposureView`), [path_inpackage.go](../../internal/authz/path_inpackage.go) (`inPackagePathFields`), [path_patterns.go](../../internal/authz/path_patterns.go) (`PathPatternProblems`), [inpackage.go](../../internal/formats/inpackage.go), [host.go](../../internal/formathost/host.go) (`removalAllowed`), [delete.go](../../internal/items/delete.go) (`RemoveSpec.Check`), [checks_authz.go](../../internal/formats/formattest/checks_authz.go) |

Principals are referenced by their immutable ID in `authz_policy_entry` and `authz_role_binding`, so a deleted and
re-created user, group or service account of the same name inherits nothing, and a repository deleted and re-created under
the same key is not covered by the old key selector (the policy reports `inert`).

## Path patterns on the protocol routes

A grant's `paths` dimension is only as good as the path the decision point is given. Until 2026-11-08 (finding F-82) the
npm and NuGet handlers authorized a package without a path, the dispatcher's coarse check is repository-level, and
`globSet.match` let a coordinate without a path pass a path set that had no include list. A grant or a token scope with
`read` (and `deploy`) and `paths.exclude: ["acme.secret/**"]` therefore:

- read the version list, every registration document, the `.nupkg` and the `.nuspec` of `acme.secret`, and npm's package
  document, version documents, dist-tags and tarballs of an excluded package, through the protocol, while `/files/`
  refused the same principal the same file;
- found the excluded ID in the NuGet search, counted in `totalHits` (`unrestrictedPackages` read an exclude-only path set
  as no restriction, so the listing did not even decide row by row);
- pushed and published new versions of the excluded package and moved its dist-tags.

A set with `paths.include` refused every package through the protocol, the included ones too. An exposure rule's path
exclude on an npm or NuGet repository was passed the same way by the endpoint ceiling.

Now (Q-AUTHZ-250) every target of the npm and NuGet handlers carries the canonical path, `resourceSet.matches` refuses a
non-repository coordinate without a path once its path set holds any pattern, and the decision point decides its own
package-level questions on the package document's path (`Engine.atPackage`, from `catalog.Entry.DocumentPath`). The
reproduction was an npm and a NuGet integration test, red before the change on every read, the search, the push, the
publish and the dist-tag write; NuGet's stays as `TestR_AUTHZ_005_PathPatternsDecideTheNuGetProtocolOnCanonicalPaths`
([path_patterns_test.go](../../test/integration/nuget/path_patterns_test.go)), npm's is the npm run of kit check 13 below,
and `TestR_AUTHZ_005_APathPatternDecidesAPackageOnItsPath` holds the decision point to it. The
conformance kit's check 13 runs every content and change case of a format, the documents of its `Remote` fixture on a
remote repository and the cases of its `Merge` fixture on a virtual one, and fails a handler that authorizes a package
without a path, with a path `Classify` does not place in the package, a served file it did not authorize at its own path,
or a package's request at the repository level, whether the request was served or refused after asking the decision point; a `Remote` document or `Merge` case that matches no route fails as well (both found by the third penetration test), so the next format (OCI included) cannot repeat it. A format that still
forgot a path would refuse every caller with path patterns, not admit them.

A second penetration test of the change (2026-11-08) found the same blind spot in four neighbours, closed with it:

- an exposure rule's document view and check-exposure evaluated a package without a path, so `paths.include:
  ["open-pkg/**"]` hid `open-pkg` on its endpoint and check-exposure reported an excluded package as exposed; both now
  decide on the package document's path (Q-AUTHZ-251, `TestR_EP_018_TheViewDecidesAPackageOnItsDocumentPath`);
- `POST /api/v1/authz/check` answered a check that named a package together with a path of another package on that path;
  a path is now classified and a mismatch answers false (Q-AUTHZ-252);
- a forwarded npm audit sent a name the caller's grant hides to the provider and answered with its advisories, and its
  notice told whether the remote had fetched the name; such a name is now withheld like one never fetched (Q-NPM-81,
  `TestR_NPM_038_ANameTheCallerMayNotReadIsNotForwarded`);
- a NuGet path pattern with an upper-case letter (`Acme.Secret/**`) matched nothing, because NuGet stores lower-case paths
  and the path dimension was compared as written, and was saved without a word. The path dimension of a NuGet repository
  is now compared in lower case, pattern and path alike, where it is compiled (Q-AUTHZ-254), so the result depends
  neither on when a grant was written nor on the selector or CI template that brought it: the third penetration test's
  case of a policy with the selector `it/later-*` saved before the NuGet repository existed, whose token then read
  `acme.secret`, now refuses it. The pattern is also refused where it is written, as feedback (Q-AUTHZ-253).
  A name pattern is folded with its format's name rule, as the names are; the format kit checks it for every format
  ([Q-ANS-250](../spec/formats/ansible.md#q-ans-250--a-name-pattern-is-folded-as-the-name-it-is-compared-with)).

The same test found two gaps the change left, which finding F-83 closed (below).

### Versions and writes decided on their files (F-83)

The second penetration test of F-82 found that a pattern finer than a package's folder hid a file and not the version: with
`paths.exclude: ["hidden/-/hidden-2.0.0.tgz"]` the tarball answered 404 while every document listed 2.0.0 with its manifest and
README, and a write removed or stored files the caller's grant excluded. The first answer (Q-AUTHZ-255 (a), 2026-11-08) decided a
version on its file's path as well and filtered every local document per caller; remote and virtual documents and the other files
of a hidden version through `/files/` stayed open. The owner reversed it on 2026-11-29 (Q-AUTHZ-255 (d)):

- **A version is decided as its package.** A listing row, a document, the search, the package screens, the findings and an exposure
  view decide a version on the package document's path; only an exposure rule's versions dimension tells one version from another.
  Nothing hides a version from a caller who may read its package, so no document, merge or side file can leak one, and every caller
  on one endpoint shares a document's rendition.
- **A pattern inside a package is refused at the save**, with 422 and the reason `pattern` at the pattern (422 `invalid_scope` for a token
  scope) and a sentence that names the package's path. The test is derived from the format's own `Classify` and
  `PackageDocumentPath` (`catalog.Entry.InPackage`); a pattern a format cannot place in a package is taken and decides on the
  paths it matches:

  | Format | Refused | Taken |
  |---|---|---|
  | npm | `hidden/-/hidden-2.0.0.tgz`, `hidden/-/**`, `**/*.sigstore` | `hidden`, `hidden/**`, `@acme/**` |
  | NuGet | `acme.secret/2.0.0/**`, `acme.core/.registration/**`, `**/*.nupkg` | `acme.core/**`, `acme.*/**` |
  | OCI | `team/app/_tags/internal-*`, `**/_manifests/**` | `team/app/**`, `team/**` |
  | Ansible | `collections/acme/tools/*.tar.gz` | `collections/acme/tools/**` |
  | Debian, RPM, Alpine, Conda, Helm, ClamAV | every pattern that restricts: the packages have no path (below) | `**` |
- **A write is decided on every file it writes or removes**, whether or not a file is there, and the first path not held refuses the
  whole request (Q-AUTHZ-256); what a removal takes besides the paths its route names the host decides against what is stored
  (`removalAllowed` over `items.RemoveSpec.Check`, Q-AUTHZ-257).

### Packages without a path (Q-AUTHZ-343)

An APT archive, an RPM, apk, Conda or Helm repository and a ClamAV database have no document per package, so the decision point decides
such a package without a path, and any path pattern on the repository hid every package from the package screens and the search while the
pool route served the files the pattern admitted. Nothing was exposed. The owner chose to refuse such a pattern with a word of why (Q-AUTHZ-343, 2026-12-01):
a format says that its packages have no document (`catalog.Facts.NoPackageDocument`, held to `PackageDocumentPath` by kit check 10),
and the writers of a policy, an exposure rule, a token scope and a CI inline grant refuse every pattern that restricts there, with the
repository named on the problem (a token scope and a CI grant only for a repository their writer may read,
[below](#what-a-refusal-reveals)). A grant the save cannot see (a selector that comes to cover such a repository later, a grant stored
before) fails closed as before: no package of the repository, its files decided on their paths. Package names narrow these
repositories; on Debian a package-scoped `read` downloads files but is no APT source (R-DEB-004), and on RPM it reads no merged metadata
of a virtual repository (`403 rpm_members_unreadable`, Q-RPM-67).

To keep a bad version from callers, an operator uses what decides a version: a triager's block of a finding or the malicious block
([vulnerability-scanning.md](../spec/vulnerability-scanning.md) R-VULN-015), the malware gate
([malware-scanning.md](../spec/malware-scanning.md) R-MAL-013), a remote repository's delivery rule of kind `version`
([remote-curation.md](../spec/remote-curation.md) R-CUR-001), an exposure rule's versions on an endpoint
([endpoints.md](../spec/endpoints.md) R-EP-012), or the deletion of the version.

## What a refusal reveals

- A refused read is `DenyHidden`. `Decision.Err()` returns `authz.NotFound()`, the one error that missing resources use too,
  and authorization runs before any lookup, so neither the body nor the time depends on existence.
- A refused write is 403 naming the action and the coordinate the caller sent, whether or not the target exists.
- An anonymous caller is always 401 (reads, writes, a partially readable virtual repository), so the status does not depend
  on what exists.
- A management operation is checked before any lookup (`Require`), so its 403 does not depend on the object.
- The refusal of a path pattern names the repository it is wrong for. A token scope, which any signed-in caller sends, and a CI inline
  grant are refused only for a repository the caller or the token's owner, or the mapping's saver, may read; a hidden one answers as
  one that does not exist ([Q-AUTHZ-466](../spec/authorization.md#q-authz-466--a-path-pattern-that-is-wrong-only-for-a-hidden-repository-is-taken-and-names-nothing),
  [Q-AUTHZ-468](../spec/authorization.md#q-authz-468--the-refusal-of-a-tokens-path-pattern-counts-what-its-owner-or-the-caller-reads);
  `TestR_AUTHZ_016_ACreateSaysNothingOfAHiddenRepository`). Such a pattern is stored, and is decided in lower case or fails closed.
- What a request says about selectors leaves nothing in the decision point's cache, and a selector that does not parse is never kept
  ([Q-AUTHZ-467](../spec/authorization.md#q-authz-467--a-selector-that-does-not-parse-is-never-kept-and-a-scope-is-validated-before-it-is-judged);
  `TestR_ARCH_032_ARejectedSelectorIsNeverKept`), so no caller can fill a replica's memory with a scope check.
- A refused populate is 403 `populate_not_permitted` only after `read` was allowed; a caller who may not read gets the read's
  404. A refused ownership check is 403 `package_owned_by_other_owner` naming only the coordinate the caller sent, never an
  owner; one refused under a reservation is 403 `name_reserved` naming the name, the reservation's pattern and its repository,
  never an owner (R-AUTHZ-018 rule 1).
- The owner operations decide like the rest: adding or removing an owner is 403 for a caller who may not, whether or not the
  repository or the name exists, and decided before the owner reference is resolved, so a refused caller cannot probe for
  principals; reading the owners is a read (404). A CI token never changes owners (403 `ci_token_restricted`, before any
  lookup): a pipeline runs its dependencies' install scripts, which must not be able to hand a package to another project.
- The package screens' operations (R-API-029) count and list only what the caller may read, and the filter is part of the statement
  that counts: the decision point classifies each repository for the caller (`authz.ReadScoper`, [visible.go](../../internal/authz/visible.go))
  and the statements of [package_view.sql](../../internal/meta/postgres/queries/package_view.sql) take the keys of the repositories read
  whole and the readable `repository, package, version` rows as data. No aggregate (`versionCount`, `downloadCount`, `createdAt`,
  `updatedAt`, `repositories`, `latestVersion`) and no `ETag` is computed from a version the caller may not read; a dist-tag in the details
  names a version only if the caller may read it. A package, a version or a README the caller may not read, a package `id` that is
  none and one that names nothing all answer the same `404` (`TestR_API_029_ListCountsOnlyWhatTheCallerMayRead`). The classification is
  checked against `DecideOn` for every subject, endpoint, repository, package and version of a fixture
  (`TestR_API_029_ReadScopeAgreesWithTheDecisionPoint`). On an endpoint with exposure rules a repository is never classified as read whole.
  A listing that belongs to a request through a virtual repository (NuGet's merged search) names the addressed repository, and every row
  is decided as a read through it: the exposure of the virtual repository and the lift of a token scope that names it apply, and a
  repository it does not reach reads as nothing, and so does a member whose first place in the resolution order lies in a nested virtual
  repository the caller may not read (Q-AUTHZ-168, [Q-AUTHZ-25210](../spec/authorization.md#q-authz-25210--a-read-scope-states-the-gate-of-every-nested-virtual-repository),
  `TestR_AUTHZ_009_AReadScopeThroughAVirtualRepositoryAgreesWithTheDecisionPoint`).
- A document filtered by the names a caller reads (the indexes of a Conda remote or virtual repository, CRAN's lists, RubyGems' `versions`
  and `names` of a remote or a built index) is kept for the callers of one read set only: the key of one repository's document carries the
  fingerprint of the caller's compiled decision on it, and the evaluation of that same decision filters the document. Two
  callers share it only when their own renders would give the same bytes. The fingerprint is made at each request from the subject and the
  current grants, never read from the request, so a removed grant ends the sharing when it ends every other read; a `304` confirms only a
  copy of the caller's present key. The fingerprint is made with a key of the installation's key ring and names
  the repository, and every replica makes the same one. A virtual repository's key holds one mark per member: that
  fingerprint, for a local member of Conda a digest of the names the caller reads there, and a member read whole or not at all has a mark of its own;
  RubyGems' key names only the members the caller reads something of.
  The host seals the marks together with the same key, so the `ETag` of a virtual repository's kept index is bound to the installation's key
  as a remote's is. RubyGems' build is sent as stored only to a caller who reads whole every member the repository has and every member the
  build was made from; to any other it is filtered by the member each of its lines names, asked at the request. So a build older than a change
  lists nothing of a member that has left the repository, is switched off, or that the caller no longer reads
  (`TestR_GEMS_020_ABuildIsHandedOutWholeOnlyToWhoReadsEveryMemberOfIt`,
  `TestR_GEMS_020_AnOldBuildListsNoLineOfAMemberTheCallerMayNotRead`). Conda's classic index is merged for such a caller from the members as the request finds them, each record from the member the
  name is taken from; the stored build is served only to a caller who reads every member whole
  ([Q-CONDA-8280](../spec/formats/conda.md#q-conda-8280--a-caller-whose-read-depends-on-the-name-gets-a-virtuals-classic-index-merged-never-the-build-filtered)).
  A merge for callers who read their members whole is shared by those callers. A rotation of the ring's active key changes every such `ETag` once: each client downloads
  the document once more ([Q-ARCH-88660](../spec/architecture.md#q-arch-88660--the-fingerprint-of-a-read-set-is-made-with-a-key-of-the-installation)). A caller whose decision is not compiled, one on an endpoint whose exposure rule judges a version among them, gets a document of its own, of which
  nothing is kept (of a virtual repository: where the caller reads a remote member by name) ([Q-ARCH-80570](../spec/architecture.md#q-arch-80570--a-callers-read-of-a-repository-is-a-value-a-rendition-key-can-carry),
  `TestR_CONDA_015_AFilteredIndexIsKeptPerReadSet`, `TestR_ARCH_012_TheReadSetOfACallerIsAValue`,
  `TestR_ARCH_012_AReadSetsFingerprintIsKeyed`, `TestR_ARCH_012_AFormatsMarksAreSealedWithTheKeyOfTheReadSets`,
  `TestR_CONDA_018_TheBuildIsServedOnlyToACallerWhoReadsEveryMemberWhole`).
- The repositories of one project (`GET /api/v1/projects/{projectKey}/repositories`) answer an empty page only to a caller that sees
  the project: a holder of `projects:read` or `repositories:read-config`, a member (within its token's scope), or a caller that reads
  one of its repositories whatever the filters. To anyone else a project that exists and one that does not both answer 404 with the
  same detail, so the list is no oracle for project keys (`projectSeen` in
  [repositories_api.go](../../internal/api/v1/repositories_api.go), `hideProject` for the refusals of the other project routes;
  `TestR_AUTHZ_026_AMemberSeesItsOwnProjectsOnly`).
- `authz.hide_existence: false` (R-AUTHZ-017) turns the refusal of a read of an existing repository into 403. It is a
  troubleshooting switch; the endpoint-exposure 404 and the anonymous 401 do not change.
- The search field's suggestions follow the listing rule; [search.md](search.md) says what they show.
- The malware finds, the signature findings, the refused downloads and the releases of the signature gates, open to every signed-in caller,
  answer a filter by a repository the caller does not read and by one that does not exist with the same empty page, from the same statements
  (`repositoryIDFilter`, [Q-API-630](../spec/api-and-ui.md#q-api-630--a-filter-by-a-repository-no-one-has-is-the-empty-page-of-a-hidden-one);
  `TestR_AUTHZ_016_AListsRepositoryFilterTellsNoHiddenRepository`).

## How long a removed grant keeps working

The index is rebuilt from a `REPEATABLE READ READ ONLY` snapshot labelled with the epochs of `authz` and `repo_config` and
their `changed_at` values, so no build combines a policy's entries from one commit with its selectors from another, and an
epoch number reused after a PostgreSQL failover that lost commits is told apart by `changed_at` and flushed.

Every write that changes an input of the index moves the epoch of `authz` in its own transaction, also the writes of other areas:
deleting or renaming a user, group or service account that a policy or role binding names, and deleting a repository that a policy
selects by key, each call a hook of the authorization area (`authz.PrincipalHook`, `authz.PolicyHook`) that notifies the area and
raises the version of the policies whose representation changed. Without it a deleted principal would keep its grants on the
other replicas until the safety rebuild. A replica's own write starts a build of its own (trigger `message`) that is not skipped because
the poll has not applied the write yet, so the writing replica enforces it at once. The before-state in the revocation journal is
read under a row lock (`FOR UPDATE`), so two blind writes journal one after the other.

| Situation | Bound |
|---|---|
| Replica whose change-log poll works | the next poll (`cluster.epoch_poll_interval`) plus one build; with Valkey typically about 100 ms plus one build |
| Valkey stopped, messages lost or forged | the same bound; a message never advances the applied epoch and never confirms an index |
| Replica cut off from PostgreSQL, or whose build fails | never longer than `authz.cache.max_staleness` (10 s) plus one build: after that the replica stops deciding, waits like a request waits for the database, and answers 503 `authz_stale` |
| Client that sent `Quader-Authz-Min-Epoch` with the epoch of its change | the change is in force on the replica that answers, or the request waits or fails (503, 412) |

A holder of a valid credential can keep using a removed right for that long and no longer. Revoking the credential ends it
on the timeline of the identity area, independently of the index. The same holds for the job that finishes a large delete: it
decides every batch on the index installed then and on the groups and the credential of its caller as they are then, so a removed
grant, a group left or a revoked credential stops it at the next batch ([file-transfer.md](file-transfer.md#a-delete-and-its-job),
Q-STOR-190).

### A write whose body is still arriving

A deploy through `/files/` or the screen's content route, and every write of a format, is checked again after its body has arrived
and before its commit transaction opens (R-AUTHZ-015): first the credential, with the principal's groups and external status of now,
then the grants (Q-AUTH-612, Q-ARCH-208, Q-ARCH-225).

| Changed while the body arrived | Read at the re-check | Answer |
|---|---|---|
| Token revoked | its row by ID, from PostgreSQL | 401 `invalid_token` |
| Session ended | its row by ID, from PostgreSQL | 401 `session_expired` |
| Principal disabled or deleted | the principal cache, within `auth.revocation_bound` | 401 `principal_disabled` |
| Member removed from the granting group | the principal cache, within `auth.revocation_bound` | 403 naming the group; a remaining group that grants keeps the write |
| Grant removed | the index the replica holds then (R-AUTHZ-028) | 403, or 404 where the caller may no longer read |
| Token expired, session timed out | — | none: no one withdrew them |

The re-check is also where a format that forgot to ask is stopped: a commit whose path, or whose package, no allowed `deploy` of the request
names answers `500` and stores nothing, and so does a write transaction of a request that was allowed no write
([Q-ARCH-1580](../spec/architecture.md#q-arch-1580--a-commit-needs-an-allowed-decision-on-its-path-or-its-package)). A decision on one
version of a package covers its other versions here; the format's own check holds them apart. Test:
`TestR_AUTHZ_015_AFormatStoresOnlyWhatItAskedToWrite` (unit).

A read is held the same way where the content leaves the host: a route that is no download gets a stored file, a part of it or a
fill of it only after an allowed artifact read of its path or of a file of its package, else `500` and nothing served
([Q-ARCH-149870](../spec/architecture.md#q-arch-149870--a-read-of-stored-content-needs-an-allowed-artifact-decision-on-its-path-or-its-package)).
A decision on one file of a package covers its other files here; the format's own check holds them apart. Not held: a route that
declares that it reads content as a document, the host's own decision on a probe, which reads a stored manifest and hands it to no
route, a format's data port that opens a blob by its digest, and an upstream's answer a format passes on unstored; each of the other
three is a pinned list ([all_test.go](../../internal/formats/all/all_test.go),
[blobreaders.go](../../internal/archtest/blobreaders.go)). Tests: `TestR_ARCH_008_AStateHandsOutTheContentThatWasAskedFor`,
`TestR_ARCH_008_EveryDoorOfTheHostHoldsTheContentARouteDidNotAskFor` (unit), `TestR_ARCH_008_ARouteAsksForTheContentItServes` (kit).

A refused write commits no item: a spooled body is removed when the request ends, as an aborted upload's is, and the parts of an upload
session ([upload-sessions.md](upload-sessions.md)) stay staged until the session expires, as an abandoned session's do. The re-check and the
commit are two steps, so a change in the milliseconds between them does not stop the write; that lies inside the bounds above and
R-AUTH-023's. A refusal that only the group left causes is 403 naming it, also for a read that would be 404: the caller knew the
repository when its request began. Code: `JobStanding.Reauthenticate` ([auth/standing.go](../../internal/auth/standing.go)), called by the files caller's
`Recheck` ([rawfiles/handler.go](../../internal/api/rawfiles/handler.go)) and `Host.recheck`
([formathost/state.go](../../internal/formathost/state.go)). Tests: `TestR_AUTHZ_015_ADeployIsDecidedAgainWhenItCommits`
(integration), `TestR_AUTHZ_015_AFormatsWriteIsDecidedAgainWhenItCommits`,
`TestR_AUTHZ_015_AWritesCredentialIsAuthenticatedAgainWhenItsBodyArrived`, `TestR_AUTHZ_015_ARefusalOfANarrowedSubjectNamesWhatItLost` (unit).

`Quader-Authz-Min-Epoch` can only make a replica wait or refuse; it cannot widen a permission. A malformed value is 400, an
anonymous request ignores the header, so the epoch cannot be probed without a credential, and the replica reads the
database epoch at most every 50 ms however many requests carry an unknown epoch.

## A token scope on a virtual repository

A virtual repository is read through its members: the gate is `read` on the virtual repository, and the content is decided on the
member that holds it (R-AUTHZ-009). A token scope is checked at both steps, so a scope that named only the virtual repository, which
is what **Create a token for this setup** creates, used to pass the gate and be refused by every member (Q-AUTHZ-163).

`scopeAdmitsThrough` in [decide.go](../../internal/authz/decide.go) lifts that refusal under four conditions, all required:

1. the action is `read`;
2. the coordinate carries the virtual repository the client addressed (`Coordinate.Addressed`), which the virtual tiers set for every member request (`formats.Request.Addressed()`, set only by `Request.Member`, so the populate check of a remote member and the revalidation of a stale member document included, Q-AUTHZ-165);
   A read that stands for a write (`GET {name}?write=true` on a virtual repository, R-NPM-029) is derived with `Request.WriteTarget` and carries no addressed repository, so the lift never applies to it: the scope must name the deployment target (Q-ARCH-252).
3. that repository reaches the member, directly or through nested virtual repositories (`Index.reaches`);
4. a scope element that lists the key of the virtual repository exactly admits `read` on it for the same package and path, so the element's `packages` and `paths` still narrow. A class selector (`@any-virtual`) or a key glob that covers the repository does not lift (Q-AUTHZ-164).

What does not change: the grants of the owner are evaluated before the scope and decide alone whether anything is allowed, so the lift
removes a refusal by the scope and grants nothing; a token never reads more through the virtual repository than its owner reads
through it. A member addressed directly (`/api/npm/<projectKey>/<member>/…`), a repository that is no member, search and listing across
repositories (decided on the repository itself), writes (decided on the deploy target, which a scope names itself) and every other action
are decided by the scope as before. Tests: `TestR_AUTHZ_013_AScopeOnAVirtualRepositoryCoversItsMembersWhenReadThroughIt` (the
cases above one by one, a token of a user without the right included) and
`TestR_AUTHZ_013_AMemberRequestCarriesTheOutermostAddressedKeyIntoBothCoordinates` (the member's read and populate check carry the
addressed virtual repository).

## A well-known member read through a team's virtual repository

No code of its own ([authorization.md](../spec/authorization.md) R-AUTHZ-041, Q-AUTHZ-302): the decision is `MemberUsableOn` as for every
member, and the worked rows of R-AUTHZ-041 are tests of the engine and of the virtual engine
([upstream_rows_test.go](../../internal/authz/upstream_rows_test.go), [upstream_test.go](../../internal/virtual/upstream_test.go)) and, with a
CI token (with and without a scope that names the virtual repository), a service account's token and an external user's token, of the
integration area `upstream`. A member of the built-in project
`upstream` is decided through a team's virtual repository as every member is: on its own level and the grants that name it. Nothing of
the virtual repository's grants or roles reaches it, so listing it in a virtual repository opens it to nobody its level does not
already admit. By the level `internal` of R-AUTHZ-030, an `internal` well-known repository is read by every signed-in
subject that is not a user flagged external or that user's token: a team's CI tokens and service-account tokens read it (a service
account carries no external flag), an external member of the team skips it. A `private` one is read only by whom a global policy or a
capability admits. A request through a Bastion is decided as the same request at the main installation's own door (R-AUTHZ-030,
Q-BAS-148); the endpoint's exposure decides what is served.

The grant index names such a member by its own project (`upstream/npmjs` in `web/npm-all`: `AuthzBuildVirtualMembers` returns the
member's project and `addRepositories` in [index.go](../../internal/authz/index.go) uses it), so every question of the index that walks a
virtual repository's members meets the member under its name: a token whose scope names the virtual repository by its exact name reads
the member through it on the member's level or grants (`Index.reaches`, the lift above); an anonymous caller is asked to sign in while the
member is not public (`publicThroughout`, R-AUTHZ-009 rule 6); a listing through the virtual repository decides the member's rows as reads
through it (`addressedReaches`, Q-AUTHZ-168); and a Bastion's reach of the virtual repository counts the member (`reach.go`, R-BAS-012).
`TestR_AUTHZ_009_TheGrantIndexFollowsAMemberOfUpstream` and row 8 of `TestR_AUTHZ_041_…` hold the four.

## What Valkey can do to authorization

Nothing is written to Valkey or read from it by `internal/authz`. The change log delivers Valkey messages to the engine's
listener as hints; the engine reads the epochs from PostgreSQL before it builds. Whoever can write under Quader's Valkey prefix
can make a replica run extra epoch reads (at most 20 per second per replica) and can delay a change by dropping messages
until the poll applies it. They cannot add a grant, suppress an audit event or make a replica decide on older grants than the
bound above.

## Audit

Refusals are recorded as `authz.denied` with the outcome `denied`: asynchronous, sent by the engine without any collapsing and
deduplicated by the audit writer per replica, principal, required action, repository and path, and for an anonymous caller per
client address (R-OPS-015, Q-AUTHZ-24); the address and the trace ID are added to the event by the recorder wrapper of the
composition root from the request context. Policy and role changes are recorded in the transaction of the change, so no change
exists without its audit record, and the events that remove access (`authz.policy.updated`, `authz.policy.deleted`,
`authz.role.unbound`, and `authz.settings.changed` when a repository update tightens or loosens an authorization setting) carry
the journal entry that a restore replays (R-AUTHZ-031). Token values, hashes and claims are never part of an event.

Ownership changes are recorded in the transaction of the change: `authz.ownership.claimed` with the owners and the claim ID
the claim row stores, `.added`, and `.removed` and `.released` with the journal entry (domain, format, name, the owner's
principal ID). A refused populate that is answered 403 and a refused ownership check are recorded as `authz.denied`
(`deny.populate`, `deny.ownership`) like refused writes, also with `authz.audit.reads: none`; a populate refusal that is
answered from the cache is not a refusal and records nothing.

A change of a repository that its service refuses with 403 after the decision point admitted it is recorded the same way, once the
transaction rolled back. With `deny.shadowing_withheld`: a shadowing check that withholds a name. With `deny.capability` and the missing
capability: a write of a claim of scope `global` and the delete of a repository that holds one, a weaker gate of vulnerabilities, malware
or signatures, and a restricted visibility level. The event names the repository the change is of, and neither a package nor a repository
that holds one ([Q-AUTHZ-15550](../spec/authorization.md#q-authz-15550--a-change-its-service-refuses-is-recorded-once-with-the-repository-it-is-of)).

## The policy and role operations

Reading policies and bindings needs `policies:read` and `roles:read`, writing them `policies:write` and `roles:write` (the
auditor holds the reads, the administrator all four). Every write answers `Quader-Authz-Epoch`, and an authenticated caller may name
that epoch in `Quader-Authz-Min-Epoch` on its next request to see the change on whichever replica answers (R-AUTHZ-032;
`TestR_AUTHZ_032_MinEpochOverHTTP` shows it with Valkey stopped and a 30 s poll). `POST /api/v1/authz/check` and `GET
/api/v1/authz/me` tell a caller about its own credential only; a repository the caller cannot see answers `allowed: false`, the
same as one that does not exist. A role is bound to users, groups and service accounts only, and a group that takes members
automatically takes no role: binding a role and turning on auto-join both lock the group's row before each checks the other,
so the two cannot pass at the same moment (`TestR_AUTH_019_ABindingWaitsForAutoJoinOfTheGroup`,
`TestR_AUTH_019_AutoJoinWaitsForARoleBindingOfTheGroup`).

Who holds a role is changed only by a caller that may bind roles (R-AUTHZ-011, Q-AUTHZ-69). A change of a group that carries
any role (its members from either side, its name, description or auto-join flag, its deletion) and of a user or service
account that holds one directly or through a group (profile, identity links, disable, enable, delete) asks the decision point
for `roles:write` in the transaction of the change ([guards.go](../../internal/auth/principal/guards.go), `guardRoleHolder`;
`Caller.RoleHolders` set by the API in [auth_services.go](../../internal/api/v1/auth_services.go)). Without it,
`identities:write` would reach every capability: a security administrator joining an administrator group, a token scoped to
`identities:write` adding its owner, a pending identity link on an administrator claimed at the next login, a rename that lets
the identity provider's sync fill the group (`TestR_AUTHZ_011_IdentitiesWriteDoesNotReachTheRoles`). The local administrator, who
is administrator without a binding, is changed by no caller at all
([login-and-sessions.md](login-and-sessions.md#the-local-administrator-and-the-login-providers)). Ending sessions and
revoking tokens stay with `identities:write` and `tokens:revoke`; they only take access away. The guard covers system roles, not a
project's: `identities:write` fills a group that is Owner of a project
([H-394](../spec/authorization.md#h-394--whoever-controls-a-project-administrator-group-administers-the-project)).

The external status of a role holder follows the same rule through a group
([Q-AUTHZ-1180](../spec/authorization.md#q-authz-1180--a-role-holder-becomes-external-or-internal-through-a-group-only-by-roleswrite)).
Adding or removing a user of a group that marks its members external, turning that switch and deleting such a group ask for
`roles:write` when a user concerned holds a system role (`guardExternalChange`, `guardGroupExternal`; the same test). Without it,
`identities:write` would decide whether an administrator or an auditor reads `internal` content. The sign-in's group synchronization
asks nobody ([H-5030](#h-5030--the-identity-providers-groups-mark-a-role-holder-external-without-roleswrite)).

A user who already signs in is given another login only by a caller that may bind roles, whatever the user holds
([Q-AUTHZ-550](../spec/authorization.md#q-authz-550--another-login-on-an-account-in-use-needs-roleswrite)). `guardNewLogin` asks for `roles:write` when a change adds an
identity at another provider, gives the subject of a pending link, or changes the e-mail address while a pending link waits; without it,
`identities:write` would sign its holder in as any project's Owner (`TestR_AUTHZ_011_AnotherLoginOnAnAccountInUseNeedsRolesWrite`). The
first login of a new user stays with `identities:write`
([H-2881](login-and-sessions.md#h-2881--at-a-private-issuer-whoever-the-provider-gives-the-name-claims-the-pending-account)).

No change is refused because it ends the role `admin` for its last holder ([Q-AUTHZ-360](../spec/authorization.md#q-authz-360--an-installation-may-run-without-an-administrator-and-a-project-without-an-owner)): unbinding
it through the API or the values file, disabling or deleting a holder, the dormancy task's disable, deleting its group, removing it
from the group and the identity provider's group sync all succeed whether an administrator is left or not
(`TestR_AUTHZ_022_TheLastAdministratorIsUnbound`, `TestR_AUTHZ_022_TheLastAdministratorGoesLikeAnyOther`,
`TestR_AUTH_021_DormancyDisablesTheLastAdministrator`). An installation may run without an administrator. The way back is the
local administrator (R-AUTH-014), which holds administration without a binding: the operator names its Secret in
`secrets.breakGlass.existingSecret`, signs in, binds `admin` again, and removes the Secret. Who can do that is whoever can change the
chart values and run the upgrade, the same party that decides the declared role holders below.

## Role bindings from the configuration

`authz.role_bindings` (R-AUTHZ-010, Q-AUTHZ-170, Q-AUTHZ-171) lets the system configuration decide who holds a system role.
Only `quader migrate` writes these bindings: the chart's migration Job, with the migration credential (the schema owner in
two-role mode), under the migration lock and in one transaction that also writes the authz change and the audit events with
the actor `system:configuration` ([declared.go](../../internal/authz/declared.go), `Service.ApplyDeclared`;
[migrate_declared.go](../../internal/app/migrate_declared.go)). Every running replica applies the result from the change log
within the bound of R-AUTHZ-028, Valkey or not. No `web` or `worker` replica writes a binding with the source
`configuration`; the API answers `DELETE` of one with 409 `role_binding_managed_by_configuration` and `PUT` of one with 200,
leaving it to the configuration, and refuses the delete of the user, group or service account a configuration binding names with
the same 409, so the foreign key never removes the binding ([guards.go](../../internal/auth/principal/guards.go)). The API's delete removes only rows with the source `api`, in the statement itself, so a
concurrent take-over by `quader migrate` cannot be lost (`AuthzDeleteAPIBinding`).

Who decides, and what makes it real:

- Whoever can change the chart values and run the upgrade (the GitOps repository and whoever merges to it) decides the role
  holders, as they decide the rest of the configuration and its Secrets.
- For a declared group, whoever controls the group's membership at the identity provider administers Quader: with a GitHub
  team behind Dex, the team's maintainers and the organization's owners. Quader sees the membership only at each member's
  sign-in (R-AUTH-008) and cannot tell who changed it at the provider; a change that empties the group leaves no administrator.
- The group-sync rule that maps a claim value to the declared group's name is part of the same trust. A rule that a claim
  value anyone can obtain matches makes anyone a role holder; R-AUTH-007 refuses a `match_regex` without a namespace for a
  public issuer, and [H-85](tokens-and-credentials.md#h-85--group-names-from-the-login-flow-are-applied-as-given) applies.
- A declared group that does not exist is created as a local group without members, so it holds nobody until the sync or an
  administrator adds one.
- A declared user is named by its username, so whoever the identity provider lets sign in first with that username claim is the
  user the declaration binds; declare a user only once that person has signed in
  ([H-2475](#h-2475--a-user-declared-before-anyone-signed-in-is-bound-to-whoever-signs-in-first-with-that-username)). From then on the role stays with that
  principal: a sign-in does not rename a user a declaration binds (it keeps the declared name and records `user.rename_conflict`
  with the reason `declared`, [provisioner.go](../../internal/auth/principal/provisioner.go)), so the name never comes free for a
  second identity; and a binding keeps the name it was declared for (`declared_name`), so `quader migrate` refuses
  (`declaration_moved`) to bind the role to another principal that holds that name now, instead of moving it
  (`TestR_AUTHZ_010_ADeclaredUsersRoleStaysWithThePrincipalItBound`).

The rules of the API bind the declaration (Q-AUTHZ-171): a declared auto-join group stops the run
(`auto_join_admin_conflict`); a removal applies even when it leaves no administrator (Q-AUTHZ-360). A declaration the binary
cannot accept (an unknown role, two principals, `anonymous` or `authenticated`) fails at configuration load in every process
that reads the file. Tests: `TestR_AUTHZ_010_BindingsFromTheConfiguration`, `TestR_AUTHZ_010_TheLastDeclaredAdministratorIsRemoved`,
`TestR_AUTHZ_010_MigrateCommandAppliesTheDeclaredBindings`, `TestR_AUTHZ_010_RoleBindingsFromTheConfiguration`.

## The auditor

The role `auditor` (R-AUTHZ-011, Q-AUTHZ-172) reads the configuration, the identities, the policies and bindings, the token
metadata, the settings and the audit log, and through `content:metadata-read` the metadata of every repository. The decision
point allows that capability `read` on the request kinds metadata and search only ([decide.go](../../internal/authz/decide.go),
`allowedAction`): the repository list, package lists and pages, versions, the format's documents (an npm package document, a NuGet
version list, registration and search) and the folder listings of raw repositories. An artifact (a tarball, a `.nupkg`, a `.nuspec`,
a raw file) is refused like a missing one, every write with 403, and a coordinate without a request kind is no metadata read. The
gate of a virtual repository is decided with the request's kind, so an artifact through a virtual repository stops at the gate. It
downloads no stored file and no part of one: not by a download route, and not by a route of another kind whose answer is a stored
file, a range of it or a member a caller names in it (a model's Xet ranges, an extension's web resources, a snapshot by its
base-version name), since the kind of a read decision is what the read names
([Q-ARCH-140600](../spec/architecture.md#q-arch-140600--a-read-decision-is-asked-by-what-it-names)). The documents a format names of
a version stay documents where they are read out of the stored file; the routes that answer a stored file itself as a document are a
pinned list there. It reads a tag's manifest, as the page shows it, and no blob; at the main installation its reads count as no
download and start none ([Q-AUTHZ-42960](../spec/authorization.md#q-authz-42960--a-download-is-counted-for-a-caller-who-may-download-the-item));
what a Bastion reports of such a read is [H-5267](bastion.md#h-5267--a-bastion-reports-a-read-of-metadata-alone-that-it-answers-from-a-counted-entry-as-a-download).
A manifest that embeds a blob's content is refused to it as the blob is
([Q-OCI-47190](../spec/formats/oci.md#q-oci-47190--a-manifest-that-embeds-a-blobs-content-is-refused-by-its-tag-to-who-may-not-read-the-blob)). Exposure rules bind the auditor as every subject (R-EP-013). A token carries the capability only when its scope
lists the system item `content:metadata-read`, and its repository part narrows it like a grant (R-AUTHZ-013).
Tests: `TestR_AUTHZ_011_AuditorReadsMetadataNeverArtifacts`, `TestR_AUTHZ_011_AuditorReadsNpmMetadata`,
`TestR_ARCH_008_AReadDecisionIsAskedByWhatItNames`, `TestR_STOR_015_ADownloadIsCountedForACallerWhoMayDownload`; which of a format's
paths are metadata and which are artifacts is its classification, held for every format by check 3 of R-ARCH-010.

What the auditor learns is everything the metadata says: every repository key, every package name and version, the dist-tags
and maintainers of an npm package, the dependencies of a NuGet version, the names, sizes and digests of raw files, internal
names included. It knows the digest of an artifact it cannot fetch. When the role is bound to a declared IdP group, whoever
controls that group decides who sees all of it.

## The ownership operations

Who may change the owners of a name is decided on the owners the transaction reads under the claim row's lock, so a refused
caller cannot change them in a race, and two removals of the last two owners cannot both pass (`last_owner`,
`TestR_AUTHZ_019_OwnerOperations`). The declarations admit an authenticated caller (or a repository-level `read` for the
owners view) and the handler decides the rest; an anonymous caller is 401 and a CI token 403 `ci_token_restricted` before
anything is looked up. Adding and removing owners need recent authentication through a session (R-API-007), because an added
owner may publish the name. Being an owner is a fact about the principal and outlives the rights it came with (a removed member, a
removed policy entry, a moved repository), so the owner path also asks what a publish of the name asks of the principal, `deploy` on
the coordinate, decided on the index of the change (`publishes` in [ownership.go](../../internal/authz/ownership.go),
`TestR_AUTHZ_019_AnOwnerWithoutAnyRightOnTheRepositoryChangesNoOwners`). Nor does it by itself respect a token's scope: an owner that presents a token whose scope does not inherit its rights counts as an owner only where an element of the scope
lists `manage` on the repository and the name (`scopeReachesName` in [ownership.go](../../internal/authz/ownership.go), Q-AUTHZ-240);
a publish token, a token for another repository or for one system capability gets the 403 of any refused change and cannot hand
the owner's names to another principal. A session and an inheriting token keep the owner path
(`TestR_AUTHZ_019_ANarrowedTokenChangesOwnersOnlyWhereItsScopeListsManage`). `GET /api/v1/package-owners` shows a caller without `policies:read` only names of repositories it
may read. The package name and an owner reference are single path segments with an encoded `/`; the router matches escaped
segments, so `@acme%2F..%2Fx` is one name and never a path (`TestR_AUTHZ_019_OwnershipOperationsOverHTTP`).

## Who holds actions on a coordinate

`GET /api/v1/authz/effective` (R-AUTHZ-024, Q-AUTHZ-361) names the principals that hold actions on a coordinate or a namespace, with
their sources and whether each may publish. It reveals who has access, so it answers a holder of `policies:read`, who reads every
policy anyway, or a holder of `manage` on the coordinate, who administers it; anyone else gets the refusal of a read of the
coordinate first, so a repository the caller may not see answers as a missing one, and then 403 naming `manage`
(`TestR_AUTHZ_024_EffectiveReadGate`). A user's row carries what a member's row of a project shows (name, display name, avatar),
never an e-mail address or a sign-in time. It changes nothing; an answer records no audit event, as no read of the policies does, and a refusal is audited as every refused
decision. A
verdict is a reading of the index, not a decision: the publish itself is decided again, under the name's row lock, when it happens.
A CI mapping whose grant binds the project is judged by the name's owners also where the repository does not check ownership.

## Why a subject can or cannot act

`POST /api/v1/authz/explain` (R-AUTHZ-024, Q-AUTHZ-400) shows the decision of a request and every check behind it, so what it may
show depends on who asks about whom ([Q-AUTHZ-401](../spec/authorization.md#q-authz-401--who-may-ask-an-explanation-about-whom)):

| Caller | About | Guarded by |
|---|---|---|
| Any signed-in caller | Itself and its own tokens by ID; a narrowed token only itself | A repository it may not read answers as a missing one, byte for byte: the coordinate is decided with no repository (`traceMissing`), so neither the steps nor the class and format tell a hidden repository from a missing one (`TestR_AUTHZ_024_ExplainGate`); a name's owners are named only where it may read the package (`finish`, `TestR_AUTHZ_024_ExplainOwnership`) |
| `policies:read` and `identities:read` | Any principal | The answer names the principal's groups; `identities:read` is asked as well because a token's scope can carry `policies:read` alone |
| … and `tokens:read` | Any token by ID | The answer names the scope as a summary and a CI token's project identity, never a token value or a claim beyond the issuance record (R-CI-020) |
| Anyone else | Another principal or token | 403 before the reference is resolved, the same for a token that does not exist, so a refused caller learns nothing of who exists |
| A CI token | — | 403 `ci_token_restricted`, as on the rest of the management API (Q-CI-18) |

On an endpoint with exposure rules, a repository the endpoint hides answers as a missing one to every row of the table, and a package or
a path it hides with the exposure alone
([Q-AUTHZ-472](../spec/authorization.md#q-authz-472--the-endpoint-an-explanation-is-asked-on-decides-whether-the-repository-exists),
[endpoints-and-exposure.md](endpoints-and-exposure.md#what-a-refusal-reveals)).

The explanation is the evaluator's own trace: the evaluation state of an explanation carries a trace, a request's carries none, and
the property test `TestR_AUTHZ_024_TheExplanationIsTheDecision` holds the decision of every explained action to the decision of the
request over random policies and scopes, so the page never shows an allow that the enforcement refuses. It changes nothing, contacts
no upstream (the shadowing check is stated, not probed), records no audit event (as no read of the policies does, Q-AUTHZ-361) and is not
counted in `quader_authz_decisions`; its ownership step reads the name's rows without the precheck's count and audit. One explanation
is bounded: six evaluations of the subject on the index, one principal or token lookup, two read-only transactions. The Bastion never
serves it: it serves no path below `/api/v1/` and imports no part of the decision point (the architecture checks of R-BAS-001).

The screens add nothing a caller could not ask the API ([api-and-ui.md](../spec/api-and-ui.md) R-UI-003, R-UI-028). The no-access
state of a page ([no-access.ts](../../web/src/app/shared/no-access.ts)) shows a `404` the same way whether the coordinate is missing or
hidden, and says "No access" only for a `403`, whose answer already told that the coordinate exists (R-AUTHZ-017); it names no
permission. Its **Explain access**, the one in a file's Details, the one of a claim tester's mapping and the list **Who has access**
are links to the explainer and reads of the effective read above, offered to a holder of `policies:read` and `identities:read`;
the API gates each read as above, whatever the screen offers.

## Projects and project policies

Every repository belongs to a project (R-AUTHZ-026). A member's role and a project's policies reach the project's repositories and
nothing else; what keeps that from widening is a property of the grant index and of the write, not of the caller's good behaviour.

| Mechanism | Effect | Where |
|---|---|---|
| Roles | A member's role (the highest over the user and its groups) grants its actions on every repository of its project, as one more source of the union, `role:<projectKey>:<role>`; the token's scope bounds it like a grant, and a token is a member only of the projects its scope reaches (`scopeReachesProject`, [delegated-administration.md](delegated-administration.md#what-a-role-grants-and-through-which-credential)). A service account, a CI identity, a Bastion registration and anonymous carry none, also as a member of a member group; a row of another kind and an auto-join group are skipped by the build ([delegated-administration.md](delegated-administration.md#what-a-role-grants-and-through-which-credential)) | `grantedBy`, `roleOf`, `TestR_AUTHZ_026_EachRoleGrantsItsActionsOnTheProjectsRepositories` |
| Selector contexts | A global policy, a token scope and an exposure rule name `<project>/<key>`, a pattern over project and key, or a class; a bare key there is refused, never read as a selector that matches nothing. A project policy names bare keys of its project only ([Q-AUTHZ-216](../spec/authorization.md#q-authz-216--repository-selectors-name-the-project-in-instance-contexts-and-a-bare-key-inside-a-project)) | `parseSelector`, `ValidateSelectorIn` |
| Scoped compile | A project policy covers only repositories of its project, whatever its stored selectors say. The match cache is keyed by project, so a global pattern and the same text in a project policy cannot share a result | `builder.covered`, `TestR_AUTHZ_026_MatchCacheKeyIncludesTheProject` |
| Write rules | A project policy is stored as `<project>/<name>`, grants to no CI mapping `manage`, to no service account of another project (to an Owner or a delegated manager without the operation's capability that answers the reason `unknown`, as for a name that does not exist), to no auto-join group; a global policy names no project service account; the project of a policy never changes; an Owner's update and delete compare the policy's project again under the policy lock | `projectPolicyOpts` ([project_policies_api.go](../../internal/api/v1/project_policies_api.go)), `Service.resolve`, `Service.projectRule`, `Service.Update`, `ownsPolicy` ([Q-AUTHZ-197](../spec/authorization.md#q-authz-197--what-a-project-administrators-policy-list-and-validation-tell-about-other-objects), [Q-AUTHZ-199](../spec/authorization.md#q-authz-199--a-delegates-policy-write-is-checked-under-the-policy-lock-and-its-project-lookups-run-in-the-writes-transaction), [Q-AUTHZ-200](../spec/authorization.md#q-authz-200--a-global-policy-never-takes-a-projects-prefix-and-a-project-policy-names-no-auto-join-group)) |
| Bounds | A project holds at most 500 policies with 5,000 package and path patterns in all, at most 1,000 service accounts, its repositories' included, and at most 1,000 repositories; a write past a bound, a move into a full project included, is `409 policy_limit_reached`, `409 service_account_limit_reached` or `409 repository_limit_reached` ([Q-AUTH-2030](../spec/identity-and-authentication.md#q-auth-2030--a-project-holds-at-most-1000-service-accounts), [Q-AUTHZ-1220](../spec/authorization.md#q-authz-1220--a-project-holds-at-most-500-policies-and-5000-patterns), [Q-REPO-121430](../spec/repositories-and-proxy.md#q-repo-121430--a-project-holds-at-most-1000-repositories)) | `checkProjectBounds`, `TestR_AUTHZ_021_AProjectHoldsABoundedNumberOfPoliciesAndPatterns`; `checkProjectAccounts`, `TestR_AUTH_046_RepositoryAccountsAndTheirTokens`; `CheckProjectLimit`, `TestR_REPO_009_AProjectHoldsAtMost1000Repositories` |
| Delegated managers | A caller whose user or group holds `manage` in an entry of a project's policy, and that is neither a holder of `policies:write` nor an Owner, changes that policy's entries only: never its own or its groups', never `manage` or an action it does not hold there, never the description or the resources; decided under the policy lock against the stored version; no instance-wide policy has one ([delegated-administration.md](delegated-administration.md#delegated-managers-of-a-projects-policy)) | `delegateWrite`, `delegateRule.checkEntries`, `AsDelegate`, `TestR_AUTHZ_025_DelegatedManagerChangesEntries`, `TestR_AUTHZ_025_ADelegateWritesThroughTheAPI` |
| Second entry table | The grants of a project policy are in `authz_project_policy_entry`; the database refuses a row of `authz_policy_entry` for a project policy (`AI004`) | `writeChildren`, `TestR_AUTHZ_026_ProjectPolicyGrantsHaveTheirOwnTable` |
| Roles and owners | A project service account takes no system role (`role_not_allowed`, also in `authz.role_bindings`) and owns no package outside its project (the refusal says so to a holder of `identities:read` and `unknown` to everybody else, [Q-AUTHZ-1140](../spec/authorization.md#q-authz-1140--an-account-of-another-project-is-named-only-to-who-may-list-the-accounts)); the build skips an entry of a global policy or of another project's policy and a role binding that names one ([Q-AUTHZ-198](../spec/authorization.md#q-authz-198--a-project-service-account-outside-its-project-is-refused-in-every-path-and-skipped-by-the-build)) | `Service.bindable`, `refuseAccountElsewhere` |

Removing a member, lowering a role or moving a repository out of a project takes effect on every replica within the bound of
R-AUTHZ-028 (`TestR_AUTHZ_028_AMemberChangeReachesAnotherReplica`, `TestR_REPO_060_AMoveTakesTheRepositoryOutOfItsProjectsRoles`).

## Account grants

A service account of a repository (R-AUTH-046, `sa:<projectKey>/<repositoryKey>/<name>`) holds its rights in one place: the
actions stored with it in `service_account_repository_grant`, on its own repository and nowhere else (R-AUTHZ-039). They are one more
source of the union, `account:sa:<stored name>` in the explanation, and the token's scope narrows them like any grant. What keeps
the account inside its repository is held four times:

| Line | What holds | Where |
|---|---|---|
| The index | the build loads the actions keyed by the account's repository ID (`AuthzBuildAccountGrants`); a decision asks them only for the repository of the coordinate, so no other repository, no other project and no instance capability is reached; the actions of a virtual repository's account are narrowed to `read` and `manage`, the ones that mean something there | `addAccountGrants`, `accountGrantOf` in [index.go](../../internal/authz/index.go), `grantedBy` in [decide.go](../../internal/authz/decide.go), `TestR_AUTHZ_039_ARepositoryAccountHoldsItsActionsOnItsRepositoryAndNothingElse` in [repository_account_test.go](../../internal/authz/repository_account_test.go) |
| The writes | a policy entry, global or of a project, that names a repository's account is `422 outside_repository` (an Owner without a policies capability gets the reason `unknown` for an account outside its project, as for a name that does not exist); a role binding `role_not_allowed`; a group membership `project_account_not_groupable`, as for every account of a project; an owner record of a package in another repository `422 outside_repository`, `unknown` to a caller without `identities:read` | `Service.projectRule` in [validate.go](../../internal/authz/validate.go), `refuseAccountElsewhere` in [ownership.go](../../internal/authz/ownership.go) |
| The database | the guard of the two policy-entry tables and of the role bindings refuses a repository's account (`AI005`, `project_account_principal_guard`), the group membership's guard every project's account (`AI002`); `service_account.repository_id` is deleted with the repository (`ON DELETE CASCADE`), and the trigger `service_account_repository_gone` deletes the principal with it, so its tokens end | [00080_technical_tokens.sql](../../internal/meta/postgres/migrations/00080_technical_tokens.sql) |
| The life of the repository | a repository that is being deleted is not in the index, so its accounts' actions grant nothing from the moment it is marked; their tokens are revoked in the transaction that marks the repository `deleting` (`RevokeRepositoryAccountsTx`, through the mark hook), so they stop authenticating while a delete job runs; the accounts end in the transaction that removes the repository row, at once for an empty repository and at the end of the delete job otherwise (`EndRepositoryAccountsTx`: the account deleted, `serviceaccount.deleted` with `repositoryDeleted`); a move to another project renames the accounts to `<newProject>/<repositoryKey>/<name>` and moves them in the move's transaction, so the account keeps its actions on the same repository and never holds a right in the old project | the repository hook of [wire_identity.go](../../internal/app/wire_identity.go), `MoveRepositoryAccountsTx` called from [move.go](../../internal/project/move.go) |

A change of the actions is journaled (`serviceaccount.updated` with `actions` before and after) and replayed after a restore only
when it narrows ([backup-and-restore.md](backup-and-restore.md)), and it reaches every replica within the bound of R-AUTHZ-028 as
any grant does (the principal hook notifies the authorization area).

## A Bastion registration holds nothing

A Bastion registration ([R-BAS-004](../spec/bastion.md#r-bas-004--bastion-registrations-and-the-bastion-token-on-the-main-installation)) is a
principal of the kind `bastion`, and no decision of this page is ever made about it: its token is refused by type on every route but the
Bastion interface, and the interface admits the recognition stage's proof, not a grant (`{bastion: true}`). It is not internal
([visibility.md](visibility.md), [Q-AUTHZ-320](../spec/authorization.md#q-authz-320--a-bastion-registration-is-not-internal-a-bastion-reads-for-the-caller-it-forwards-for)):
every other authenticated subject is, but a Bastion reads only for the callers it forwards for, and no request of the registration
reaches the decision point. The rule is held three times:

| Line | What refuses | Answer |
|---|---|---|
| The writes | a policy entry and its validation, a role binding, an owner record, a group member and a project member that names `bastion:<name>` ([Q-BAS-60](../spec/bastion.md#q-bas-60--a-bastion-registration-is-refused-by-every-write-path-with-one-top-level-422-principal_not_allowed)) | `422 principal_not_allowed`; `TestR_BAS_004_ABastionHoldsNoGrant` and the unit tests next to each path |
| The database | the guards of `authz_role_binding` and `group_membership` name the kinds they admit (`AI001`) | the row is refused; the same test writes around the API |
| The decision point | the kind `bastion` has an empty principal set and is not internal: no own ID, no role, no capability, no level but `public` ([decide.go](../../internal/authz/decide.go), [index.go](../../internal/authz/index.go)) | every decision refuses it, should a route ever ask; `TestR_BAS_004_ABastionRegistrationIsNeverInternal` |

Managing registrations needs `endpoints:read` and `endpoints:write`, and revoking one Bastion token `tokens:revoke` as well
([Q-BAS-24](../spec/bastion.md#q-bas-24--bastion-registrations-are-managed-with-the-endpoint-capabilities)): `security-admin` holds all three,
`auditor` and `repository-admin` `endpoints:read` only. A token cut down to the system item `tokens:revoke` revokes a Bastion token and
nothing else (`TestR_BAS_004_CapabilitiesGateTheOperations`).

## The image scanner is a system subject with one fixed rule

Built in [system.go](../../internal/authz/system.go) ([R-AUTHZ-002](../spec/authorization.md#r-authz-002--principals-and-the-principal-set-of-a-request),
[R-AUTHZ-015](../spec/authorization.md#r-authz-015--evaluation-algorithm),
[R-OCI-037](../spec/formats/oci.md#r-oci-037--scan-tokens-the-registry-token-of-the-image-scannings-pull)). The scanner's pull is decided
for the subject `system:vuln-scanner-grype` or `system:vuln-scanner-trivy` (the installation's tool), which has no principal row and is decided before every other step of `Allowed`: `read` of the one
repository its scan token names, while that repository exists, is of the format `oci`, is local or remote and is not disabled; nothing
else. No grant, level, scope or exposure rule enters the decision, so no policy, binding or level change can widen it, and `MayPopulate`
refuses every system subject, so it never fills a remote. It reads `private` repositories and, because the vulnerability block is not asked
for it, blocked images: what bounds it is the token, one manifest by its digest and the blobs of its name for minutes, accepted only on the
scan listener ([oci-registry.md](oci-registry.md#scan-tokens)). The level `internal`, which since 2026-11-20 admits technical subjects as
well, could not do this: no level opens a `private` repository or lifts a block.

## The cleanup rules

A cleanup rule deletes, so writing one takes more than reading ([storage.md](../spec/storage.md) R-STOR-037 to R-STOR-042,
[cleanup_api.go](../../internal/api/v1/cleanup_api.go)):

| Act | Decided on |
|---|---|
| Read a repository's rules, runs, marks, exceptions, a run's report | `manage` on the repository (the role `admin` holds it everywhere), through the decision point with the request's scope |
| Write, run, execute, stop a repository's rule; remove an exception | `manage` and `delete` on the repository |
| Keep a marked version | `delete` on the version (its package and lead file), so a person who may delete it may also keep it |
| Anything of an instance-wide rule, every run, disable all | the system role `admin` (the declaration `role: admin`) |

An instance-wide rule stands in the list of every repository it reaches, as what it does there: without its selectors, its last run and its
authors, and with this repository's marks, so its reader learns of no other repository (`cleanupListedRule`,
[Q-STOR-1221](../spec/storage.md#q-stor-1221--a-repositorys-list-says-of-an-instance-wide-rule-what-it-does-to-that-repository)). A cell of
a run's report a spreadsheet would read as a formula starts with an apostrophe (`csvSafeRow`).

A repository hidden from the caller answers `404` for its rules as for its content (`hiddenOr`). The run removes as the system subject
`system:cleanup` through the item store, so every removal is audited with that actor and the format's own events, and the rule's
`cleanup.*` events name the person who wrote, triggered, stopped or kept. Whoever may run one project's rules cannot hold up another
project's: the projects take turns ([Q-STOR-869](../spec/storage.md#q-stor-869--the-projects-take-turns-at-the-cleanups-waiting-places-slots-and-dispatch)).

## Database footprint

The engine's statements read `authz_policy*`, `authz_project_policy_entry`, `authz_role_binding`, `project`, `project_admin`,
`repositories`, `principal` and `cluster_epoch`; the policy service also reads `service_account` for the project of an account
and writes the five `authz_*` tables and `authz_project_policy_entry` and, through `cluster.Changes`, `cluster_epoch` and `cluster_change`. Ownership reads
and writes `package_ownership` and `package_owner` and reads `packages` and `package_versions` (whether an unclaimed name holds
a version); it locks the claim row of a name `FOR UPDATE` in the writer's transaction and takes no advisory lock. The build runs
as a read-only transaction on the request pool, never on the control connection, so a slow build cannot delay the poll or the
heartbeats. The build also reads `service_account_repository_grant` and `service_account` for the account grants, and ownership
`service_account` for the repository of an account. See [privilege-footprint.md](privilege-footprint.md) for the grants of the runtime role.

## What this does not cover

The gaps of the spec pages whose mechanism this page describes:

- [H-21](../spec/authorization.md#h-21--a-generic-repository-has-no-reservation-and-a-reservation-is-per-repository): a generic
  repository has no reservation, and a reservation does not reach beyond its repository.
- [H-22](../spec/authorization.md#h-22--no-two-person-rule-for-permission-changes): no two-person rule for permission changes.
- [H-45](../spec/api-and-ui.md#h-45--hiding-unauthorized-resources-is-not-timing-safe): hiding unauthorized resources is not timing-safe.

The bounds on what a project adds to the grant index hold per project: the sum over all projects is not bounded, and neither are the
global policies. Only an administrator creates a project (`projects:write`) or writes a global policy (`policies:write`). A
repository that moves brings its service accounts into the new project, also past its bound.

### H-102 · A caller that decides several coordinates without `Begin` can straddle an index swap

`Decide` takes the installed index at the moment of the call. A request that decides several coordinates (the members of a
virtual repository, a copy) must call `Engine.Begin` once and `DecideOn` per coordinate to decide on one index; a caller that
calls `Decide` repeatedly can see two indexes if a build installs in between. Dormant: the callers that decide several coordinates
in one request do so on one begun index. The package dispatcher resolves one holder per request
([edge/access.go](../../internal/api/edge/access.go), `Resolve`, `Begin`) and the format host decides the members on that index
(`rq.Index`, [formathost/host.go](../../internal/formathost/host.go)) and re-checks a request's writes on one index begun before the
commit ([formathost/state.go](../../internal/formathost/state.go), `Decider.Begin`); the management API decides on the holder of its
shared step. Nothing enforces the rule for a new caller: it becomes live with code that calls `Decide` more than once per request.

### H-5030 · The identity provider's groups mark a role holder external without roles:write

Stage: the group synchronization of a sign-in (R-AUTH-008) and SCIM, on a group that marks its members external (R-AUTH-044). Subject: a
user who holds a system role. Dormant until an administrator turns the switch on for a group the identity provider fills; from then on
the provider's groups decide who is external, role holders included, and Quader asks for no `roles:write`: a sign-in has no caller to
ask, and SCIM reaches every user by the owner's decision (Q-AUTHZ-380). What makes it real: whoever manages that group at the provider
adds or removes an administrator or an auditor. What bounds it: the status decides only what a level `internal` admits; roles, grants
and memberships stay, and the membership's event is in the audit log.

### H-396 · A project administrator's policy write is decided on the replica's index

The declaration admits an Owner of the project on the index of the request, which
may be up to `authz.cache.max_staleness` behind (R-AUTHZ-028), and the policy write does not decide again on the state its own
transaction reads. An Owner that was removed or demoted, or a group it belonged to that lost the role, can therefore still create,
replace or delete a project policy, and change members, for as long as the replica it reaches holds the older index: typically
100 ms plus one build, at most `cluster.epoch_poll_interval` plus 1 s on a replica whose change-log poll works, never longer than
`authz.cache.max_staleness`. Live for every project write; what makes it real is a member whose role is being removed and who acts
in that window. The write itself stays inside the project (the rules of the service read the database, not the index), so the window
widens who may write, not what a project policy can grant.

### H-2581 · A cleanup rule keeps removing after its author lost `delete`

Stage: [storage.md](../spec/storage.md) R-STOR-037, R-STOR-040. Subject: every repository's cleanup rule whose author's `manage` or
`delete` on the repository is withdrawn later. A rule is decided when it is written, replaced, run by a person or executed by a person;
its scheduled runs and the executions whose time came run as `system:cleanup` and decide nothing about the author again, unlike the job
`items-delete`, which decides every batch on the subject that asked (Q-STOR-190). A maintainer who leaves the project leaves the rules
they wrote running. Live from the cleanup rules for every permanent rule and every timed execution. What bounds it: the rule acts
only within its own repository and conditions, it is listed on the repository with its author, a holder of `manage` and `delete` can
disable or delete it, and `POST /api/v1/cleanup-rules/disable-all` disables every rule and stops every open run at once.

### H-686 · A removal refused for a file its route does not name tells that the file exists

Stage: a removal whose folder holds a file the route does not name and the caller may not delete (Q-AUTHZ-257): the host refuses the
whole removal with that file's audited refusal (403, or the 404 of a missing resource when the caller may not read the file), where the
same removal of a folder without such a file goes through. Dormant: no local route stores a file under a version's folder besides those
the route decides itself (NuGet's `.nupkg`, `.nuspec` and `.snupkg`; NuGet and npm refuse a raw upload), and a path pattern inside a
package is refused at the save (Q-AUTHZ-255); live once a format stores more there, as R-NUGET-021's symbol files would, for a pattern
that format cannot place in a package. What the caller learns is that the file exists, never what it holds.

### H-299 · The cost of a package list for a caller with row-level grants depends on versions the caller cannot read

Narrowed on 2026-12-03 (api-and-ui.md Q-API-489). A caller whose read of a repository is narrowed (`authz.ReadRows`) has the decision compiled
into the statements of R-API-029 (`CompileRows`; `readable_packages` and `row_readable` of 00193): no bound refuses it. What remains:

- **Go-decided forms.** Where the decision point cannot state the decision exactly (an exposure rule with a version range or without
  pre-releases, a system, certificate or link subject, a repository's include or exclude patterns over the path, a path pattern of
  a format without rules for its documents' paths), the service lists the versions of those repositories (at most 200 000) and asks
  `MayRead` about each: the time grows with the versions, hidden ones included, and the answer is `422` above the bound. Live for an endpoint
  with such exposure rules.
- **A filter with version globs.** An exposure rule's version include or exclude globs make the filter decide each version with
  `row_readable`, about 15 µs a version: the time of a list grows with the repository's versions at that rate. Live for an endpoint whose
  rules name versions by glob.
- **Every other narrowed read** is decided per package in one pass (`readable_packages`), whose time grows with the repository's packages at
  the rate a reader of the whole repository pays: measured once (2026-12-03, `TestMeasureCompiledRows`, an npm and a NuGet repository of
  20,000 packages of 10 versions each, a reader of one package in ten, medians on a shared developer machine):

  | Read | Whole reader | Narrowed reader |
  |---|---|---|
  | count of the 200,000 versions | 53 ms (no filter) | 63 ms (`readable_packages`); 3,357 ms with `row_readable` per version |
  | `GET /api/v1/packages` by name, 25 | 291 ms | 489 ms |
  | the same by update time (counts every version) | 787 ms | 610 ms |
  | NuGet search, no query | 2,822 ms | 1,564 ms |
  | NuGet search `q=team` | 3,280 ms | 1,687 ms |

  Before the change the narrowed reader was decided in Go, one `MayRead` per version. The cost is bounded by the repository's size as a
  whole reader's is, so this part tells a narrowed caller no more than a reader of the whole repository learns from its own time.

A caller with an unrestricted read of a repository (`ReadAll`) pays nothing for the versions of other repositories.

### H-326 · A token scoped to a virtual repository by its key reaches the members the repository has when it is used

A token with a scope element that lists the key of a virtual repository reads whatever members the repository has at the time of the request, as far as
its owner reads them (Q-AUTHZ-163, Q-AUTHZ-164). Live today for every such token, including those the client setup page creates. What makes it real:

- An administrator holding `repositories:write-config` adds a member to the virtual repository after the token was issued: the token then reads that member's content through the virtual repository, within the owner's rights and no further. Nothing records the members a token was created with and the token list does not show the reach.
- The lift also lets the populate check fill the cache from the upstream on the token's behalf, for remote members with `cacheFillAction` `read`: such a token causes upstream requests and cache entries that it could not cause before.
- The key of the member that served a request reaches the token through the `Quader-Resolved-From` header and the resolution explanation ([artifact.go](../../internal/virtual/artifact.go), [engine.go](../../internal/virtual/engine.go), [explain.go](../../internal/virtual/explain.go)), although the token's creator may not hold `repositories:read-config`.

All of this stays inside the owner's own rights; the bound is the owner, the lifetime of the token (30 days by default on the setup page), and the administrators who edit the members. A scope by class or glob never lifts.

### H-335 · A NuGet search by a caller with row-level grants scans up to 200,000 matches per request

Narrowed on 2026-12-03 (Q-API-489). The scan of a caller whose read of a NuGet repository is narrowed row by row, or of a repository with
include or exclude patterns over the name (Q-NUGET-77), applies the compiled read in its statement (`NuGetSearchScan` with
`readable_packages`, or `row_readable` for a filter with version globs), so it hands the format only versions the caller may read and
spends no budget; measured on 200,000 versions it takes less time than a whole reader's search (H-299's table). The scan is one statement
in one transaction that tests the terms on every listed visible version the caller may read (Q-NUGET-74) and hands its rows over in
batches of 500 (`Store.SearchScan`); the transaction holds a connection for the whole scan and nothing caches it, as for a whole reader.
The bound of 200,000 packages with `422` stays where Go decides rows the statement did not: the delivery rules of a remote (R-CUR-003)
and the forms of H-299 that stay in Go. Through a virtual repository at most four members are asked at once
([search_virtual.go](../../internal/formats/nuget/search_virtual.go), Q-NUGET-76), so a request holds at most four database connections,
and the scans in which Go decides rows share one budget of 200,000 packages.

### H-4174 · A caller whose grants name packages reads no signed index of a Debian, RPM or apk repository

Component: the read of a signed document of a whole repository: Debian's `dists/`, RPM's `repodata/`, apk's `APKINDEX.tar.gz` and
`Packages.adb` (R-AUTHZ-005, Q-AUTHZ-160, [Q-AUTHZ-457](../spec/authorization.md#q-authz-457--a-signed-index-of-a-whole-repository-stays-refused-to-a-caller-whose-read-depends-on-the-package)).
Subject: a caller whose grant on such a repository carries a package pattern, include or exclude. Live: the handler authorizes the document's path, which
names no package, so the read is `404` though the caller may download the packages it names; through a virtual repository the merged
index needs read without package restriction on every member (formats/debian.md Q-DEB-19, formats/rpm.md Q-RPM-67). It fails closed: no
name the caller may not read is shown, and no view is signed per caller. What makes it real: a grant with a package pattern on a
repository of those formats, whose clients need the index to install anything. A policy, a token scope and a CI mapping's inline grant
are saved with the warning `package_patterns_hide_index` ([R-AUTHZ-045](../spec/authorization.md#r-authz-045--a-grant-that-narrows-a-debian-rpm-or-apk-repository-by-package-says-that-its-clients-get-no-index));
a token's warning stands in its form before **Create**, on a command-line login's page for the scope a device asks for, and in the
answer of its create (Q-AUTHZ-459). A token's warning counts only the repositories the token's owner may read, by the decision
point's own read check ([Q-AUTHZ-461](../spec/authorization.md#q-authz-461--the-warning-of-a-token-scope-or-a-ci-mapping-counts-only-what-its-owner-or-saver-may-read)):
`validate-token-scope` answers any signed-in caller, and counting every covered repository would tell it that a Debian, RPM or apk
repository it may not read exists. A service account's reads are asked only by who may issue its technical tokens. A CI mapping's
save counts in the same way only the repositories its saver may read, so a holder of `ci:write` learns nothing of a repository
hidden from it. Without a warning stays a CI inline grant whose repository is a template, known only at the exchange. What serves such a caller is a repository it
reads whole, or for RPM an endpoint whose exposure selects the packages (R-EP-018; formats/rpm.md R-RPM-029); Debian has no exposure
adapter (formats/debian.md Q-DEB-26), and apk's rules by name build no index per endpoint (formats/alpine.md Q-APK-29). The documents of the other formats that list
many packages are filtered by name for such a caller (`PathInfo.NameFiltered` of the format's `Classify`: Conda's indexes and shards, CRAN's
indexes and `Meta/archive.rds`, Cargo's
search, Helm's index, Maven's `archetype-catalog.xml`, RubyGems' `versions`, `names` and specs files, an Ansible remote's API root, role lookup and role search;
[formats/helm.md](../spec/formats/helm.md#q-helm-43--a-caller-whose-grants-name-charts-reads-the-index-of-those-charts)
Q-HELM-43, [formats/ansible.md](../spec/formats/ansible.md#q-ans-168--a-caller-whose-grants-name-roles-or-collections-reads-a-remotes-api-root-role-lookup-and-role-search) Q-ANS-168).

### H-2475 · A user declared before anyone signed in is bound to whoever signs in first with that username

Stage: `quader migrate` resolving `authz.role_bindings` ([declared.go](../../internal/authz/declared.go) `resolveOne`) and the creation of a
principal at the first sign-in (R-AUTH-007). Subject: the system role a declaration names, `admin` included. Dormant until a declaration
names a user who has not signed in: the migration stops, naming the user that does not exist, until someone signs in with that username
claim; the next migration binds the role to that principal and keeps it there (`declared_name`). Who that is, the identity provider decides.
What makes it real: a provider whose users choose their own username claim (`preferred_username` by default), and an operator who declares
a user ahead of that person's first sign-in.
