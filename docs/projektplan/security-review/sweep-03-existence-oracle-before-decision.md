# Security review · sweep 3: A filter, an id or a reference is resolved before the access decision, so the answer tells a hidden thing from a missing one

Part of the [security review report](../SECURITY_REPORT.md). After the modules were read, the flaw classes their findings share
were named, and one reviewer per class searched the whole tree for further places of the same class, at the code of commit
`4cbed434e1`. Static reading only; nothing was built, run or changed. A finding stands as its reviewer wrote it and was not
checked a second time.

## The flaw class

R-AUTHZ-016/017 demand that a repository, project or principal the caller may not see answers exactly like one that does not
exist. The mistake: an operation declared only `authenticated: true` or `public: true` (the handler decides) resolves a name, a
`repository=`/`place=` filter, a sequential id or a principal reference against the whole installation first (`Repos.ByName`,
`svc.Get`, `Principals.ByName`, a plan over ids) and answers a distinct error for 'does not exist' (400/404 'names no
repository'), while the existing-but-hidden case answers 200 empty, 401, 403 or a sentence that prints the qualified name; or a
validation of a write (`errors[]` of a 422) distinguishes `unknown` from `outside_project` / `certificate_host_refused`. The
correct sibling decides first and gives the hidden case the missing one's answer: `ExplainLimits` checks ownership before the
lookup (`ownerSeesSubject`), the trash selection by repository and path goes through `TrashRepo`, the folder listing answers
404, `AsDelegate` sets the hiding option in `projectRule`, the token-scope warning was narrowed to what the owner reads
(Q-AUTHZ-461).

First seen in: [SR-008](module-03-authorization-core.md#sr-008), [SR-071](module-03-authorization-core.md#sr-071),
[SR-072](module-03-authorization-core.md#sr-072), [SR-077](module-03-authorization-core.md#sr-077),
[SR-083](module-04-management-api-a-to-m.md#sr-083), [SR-085](module-04-management-api-a-to-m.md#sr-085),
[SR-091](module-05-management-api-n-to-z.md#sr-091), [SR-092](module-05-management-api-n-to-z.md#sr-092),
[SR-093](module-05-management-api-n-to-z.md#sr-093), [SR-134](module-10-stored-content-and-file-serving.md#sr-134),
[SR-185](module-16-sql-coordination-deployment-secrets.md#sr-185).

What the reviewer says it read: About 325 sibling places listed (225 operations of api/openapi.yaml that leave the decision to
the handler, about 95 lookup call sites of ByName/ByID/principal/project in internal/api/v1 and its services, and the
dispatcher's 6 Identity/AnswersAnonymous routes), of which about 170 were read and traced; the rest stands under Not covered.

## Findings

5 Low.

| ID | Severity | Status | Title |
|---|---|---|---|
| [SR-211](#sr-211) | Low | Confirmed | A copy or move tells any signed-in caller the existence, class and format of a hidden target repository |
| [SR-212](#sr-212) | Low | Confirmed | A trash-can request by repository tells any signed-in caller whether the repository exists |
| [SR-213](#sr-213) | Low | Confirmed | The owner filter of the token list tells a service account of another project from a missing one |
| [SR-214](#sr-214) | Low | Confirmed | The policy list of a project never sets the Owner's hiding, so its principal filter is an oracle |
| [SR-215](#sr-215) | Low | Confirmed | Routes that pass the coarse check for an anonymous caller tell which keys name a repository |

<a id="sr-211"></a>

### SR-211: A copy or move tells any signed-in caller the existence, class and format of a hidden target repository

- **Severity / CWE:** Low / CWE-203
- **Status:** Confirmed (static trace of the whole path; no test run)
- **Fixed:** 2026-12-23, with SR-030, by the change "a copy or move takes only what you could download from the source" (package
  SRF-COPY-1; R-AUTHZ-016): a target the caller may not know answers as one that does not exist, before its class, its format or
  its existence is told.
- **Module:** Sweep: A filter, an id or a reference is resolved before the access decision, so the answer tells a
  hidden thing from a missing one
- **Location:** `internal/files/copy.go:176-208` (`prepareCopy`), `internal/files/copy.go:243-265` (`copyMode`),
  reached from `internal/api/v1/copy_api.go` (`copyContent` of `POST /api/v1/content/copy` and
  `POST /api/v1/content/move`, `CopyPackageVersion` of `POST .../packages/{packageName}/versions/{version}/copy`),
  all declared `authenticated: true`
- **Description:** `prepareCopy` decides `Read` on the source and then `Deploy` (`KindWrite`) on the target, and
  returns the decision's error only when its status is not 403. Its comment says "A target the caller cannot see is
  the decision's 404". The engine never answers 404 for a write: `refusal()` of `internal/authz/decide.go` hides a
  refused read only, and `internal/authz/e13_test.go:229-231` pins "a refused write is 403 whether or not the target
  exists" and "a refused write on a missing repository is 403". So the check passes for a hidden target and for a
  missing one alike, and `tt.resolved(true)` then answers 404 `repository_not_found` ("no repository is named ...")
  only for the missing one. For an existing target the caller may not see, the request goes on: `writtenTo` answers
  422 "A remote repository does not accept deploys.", `copyMode` answers 422 "A repository of the format X takes no
  copy from a Y repository" or "Copies into a repository of the format X are not supported", or the copy (or its
  dry run) answers 200 with a refusal per item. `locate` (`internal/files/files.go:314-328`) promises that its
  outcome is answered only "once the decision allowed the request"; here it is answered after a refusal.
- **Trigger condition:** A signed-in caller who may read one item anywhere names it as the source and any
  `<project>/<key>` as the target, with `dryRun` if it likes. 404 `repository_not_found` means the key is free;
  every other answer means a repository of that name exists, and the 422 texts name its class and its format.
- **Impact:** Any signed-in caller enumerates the repository names of every project, hidden ones included, and
  learns the class (remote or not) and the format of each. No content is read and nothing is written: every item
  of a real copy is refused. It breaks R-AUTHZ-016/017 (a repository the caller may not see answers like a missing
  one).
- **Fix recommendation:** When the deploy decision refuses, decide `Read` on the same target coordinate before
  any lookup and return that decision's error when it refuses too (the hiding 404, or 403 where the repository
  does not hide), as `hiddenOr` does in `internal/api/v1/mirror_api.go:315`. Only a target the caller reads goes
  on to `resolved` and to the per-item refusals. Correct the comment.
- **Regression test:** Unit test in `internal/files` with the fake access of the package's tests: a caller who
  reads the source and holds nothing on the target; one run against a missing target, one against an existing
  local, one against an existing remote of another format. All three must return the same error kind and code.
- **Dependencies:** Same class as [SR-091](module-05-management-api-n-to-z.md#sr-091),
  [SR-083](module-04-management-api-a-to-m.md#sr-083) and
  [SR-134](module-10-stored-content-and-file-serving.md#sr-134). Shares the cause and the
  fix with the trash-can finding below.

<a id="sr-212"></a>

### SR-212: A trash-can request by repository tells any signed-in caller whether the repository exists

- **Severity / CWE:** Low / CWE-203
- **Status:** Confirmed (static trace of the whole path; no test run)
- **Fixed:** 2026-12-23, with SR-211, by the change "a copy or move takes only what you could download from the source" (package
  SRF-COPY-1; R-AUTHZ-016): the trash can asks the same question for a repository named in a request.
- **Module:** Sweep: A filter, an id or a reference is resolved before the access decision, so the answer tells a
  hidden thing from a missing one
- **Location:** `internal/files/trash.go:61-73` (`TrashRepo`), called by `internal/api/v1/trash_api.go:109-131`
  (`trashScope`) for the lists of trash operations (line 64) and trash items (line 176, filters `repository` and
  `path`) and for the selection of a restore or a removal by `source.repository` and `path` (line 279); all
  declared `authenticated: true`
- **Description:** `TrashRepo` decides `Deploy` (`KindWrite`) on the named repository, tolerates a 403 and then
  calls `s.repos.ByName`. Its comment says "a repository the caller cannot see is the 404 of a missing one, as for
  a copy's target". As in the copy finding, a refused write is 403 whether or not the repository exists, so the
  decision never produces that 404. A missing repository answers 404 `repository_not_found` from `ByName`; an
  existing one the caller cannot see answers 200 with an empty page, because `TrashEntries` and `TrashOperations`
  drop every row `trashVisible` refuses. Two module reviewers and this sweep's task text name `TrashRepo` as the
  correct sibling of the entry-id findings; the engine's test `internal/authz/e13_test.go:229-231` shows that it
  is not.
- **Trigger condition:** A signed-in caller with no grant sends `GET /api/v1/trash/items?repository=<p>/<k>` (or
  the operations list) for a name it guesses. 404 means missing, 200 with no rows means it exists.
- **Impact:** Any signed-in caller enumerates repository names of every project. Names only; no entry, path or
  content of the trash can is shown.
- **Fix recommendation:** The same step as for the copy: when the deploy decision refuses, decide `Read` and
  return its refusal before `ByName`. Alternatively answer the empty page for a name `ByName` does not know while
  the caller holds no decision on it. One helper in `internal/files` for both call sites keeps them alike.
- **Regression test:** Unit test in `internal/files`: `TrashRepo` for a caller without grants, once with a missing
  name and once with an existing hidden repository; both must return the same error. An API test in
  `internal/api/v1` may assert the same status and body for `GET /trash/items?repository=`.
- **Dependencies:** Sibling of [SR-185](module-16-sql-coordination-deployment-secrets.md#sr-185),
  [SR-185](module-16-sql-coordination-deployment-secrets.md#sr-185) and
  [SR-185](module-16-sql-coordination-deployment-secrets.md#sr-185); those hold
  the entry-id path, this one the repository filter they took for sound.

<a id="sr-213"></a>

### SR-213: The owner filter of the token list tells a service account of another project from a missing one

- **Severity / CWE:** Low / CWE-203
- **Status:** Confirmed (static trace; no test run)
- **Fixed:** 2026-12-23, with SR-008, by the change "checking or creating a token scope no longer names repositories you may not
  read, and can no longer fill a replica's memory" (package SRF-SCOPE-1; R-AUTH-028, Q-AUTH-699): a missing account answers like
  a foreign one, with the caller's own tokens.
- **Module:** Sweep: A filter, an id or a reference is resolved before the access decision, so the answer tells a
  hidden thing from a missing one
- **Location:** `internal/api/v1/tokens_api.go:553-577` (`listOwner`, `GET /api/v1/tokens?owner=sa:<ref>`,
  declared `authenticated: true`); the lookup is `ServiceAccountByRef` of
  `internal/auth/principal/projectaccounts.go:39`
- **Description:** For a caller without `tokens:read`, `listOwner` looks the named service account up first. An
  account that does not exist answers an empty page (`empty` is true). An account that exists and is not of a
  project the caller owns answers the caller's own tokens (`return p.ID, false, err`). The decision
  (`ownsAccountProject`) runs after the lookup, and the two refusals differ. `docs/security/tokens-and-credentials.md`
  line 325 records the filter as "verified, no leak" for the tokens of the named account, which holds; it does
  not speak of the empty page for a missing account.
- **Trigger condition:** A signed-in caller that has at least one token of its own (always true for a caller that
  signs in with a token) asks for `owner=sa:<projectKey>/<name>` or `owner=sa:<name>`. An empty list means no such
  account; its own tokens mean the account exists, at instance, project or repository level.
- **Impact:** Names of service accounts of projects the caller is not a member of, and with them project keys,
  can be probed one guess at a time. No token of the account is shown.
- **Fix recommendation:** For a caller without `tokens:read`, answer the caller's own tokens for an account that
  is not found as well, so that only an Owner of the account's project sees a difference.
- **Regression test:** API test in `internal/api/v1`: a user with one token and no capability lists with
  `owner=sa:ghost` and with `owner=sa:<other project>/<existing>`; both bodies must be equal.
- **Dependencies:** Same class as [SR-093](module-05-management-api-n-to-z.md#sr-093) and
  [SR-085](module-04-management-api-a-to-m.md#sr-085).

<a id="sr-214"></a>

### SR-214: The policy list of a project never sets the Owner's hiding, so its principal filter is an oracle

- **Severity / CWE:** Low / CWE-203
- **Status:** Confirmed (static trace; the missing setter shown by grep over all non-test code)
- **Fixed:** 2026-12-25, by the same change as SR-072 (package SRL-OWNERORACLE-1; R-AUTHZ-021, Q-AUTHZ-197, Q-AUTHZ-1141).
  Without `policies:read` the filter of a project's policy list selects nothing for an unknown name and does not look through
  groups, and `expandGroups=true` is `403`. Cases of the integration area `authz` hold it.
- **Module:** Sweep: A filter, an id or a reference is resolved before the access decision, so the answer tells a
  hidden thing from a missing one
- **Location:** `internal/api/v1/project_policies_api.go:143-183` (`ListProjectPermissionPolicies`,
  `GET /api/v1/projects/{projectKey}/policies`, declared `permission: policies:read`, `projectRole: owner`,
  `delegatedManager: any`), `internal/api/v1/authz_api.go:150-161` (`policyFilter`, `ExpandGroups` on by default),
  `internal/authz/policy_list.go:27-32` and `:46-160` (`ListFilter.ProjectOwner`, `Select`, `principalFilter`)
- **Description:** The list service hides existence for an Owner only while `ListFilter.ProjectOwner` is set: an
  unknown principal then selects nothing instead of answering 422, and groups are not expanded
  (`policy_list.go:59`, `:68`, `:137`, `:145`; tested in `internal/authz/project_oracle_test.go`). No non-test
  code sets the field: `grep -rn ProjectOwner internal cmd --include='*.go'` finds only the service itself. The
  handler builds the filter with `policyFilter` and passes it on for every caller. So an Owner, or a delegated
  manager, who holds no `policies:read` gets 422 "No principal ... exists." for a principal nobody is and 200 for
  one that exists anywhere in the instance, and `expandGroups` (default on) expands the groups of any principal,
  so which group policies of the project match tells that principal's group memberships. The decision Q-AUTHZ-197
  (`docs/spec/authorization.md:6140-6163`) chose the opposite: an empty list, no expansion, and 403 for
  `expandGroups=true` by a project administrator. It names `narrowPolicyList` of `authz_api.go`, which
  `git log -S narrowPolicyList` shows was added in fbd7e1ce81 and removed with 6c28b73854 (ADR-156). The
  repository filter is not affected: the handler prefixes it with the path's project.
- **Trigger condition:** An Owner of any project sends `GET /api/v1/projects/<own>/policies?principal=user:<name>`
  for names it guesses (also `sa:`, `group:` references), and compares 422 with 200; with a group policy in its
  own project it reads from the matches whether a user is in that group.
- **Impact:** An Owner, a role every user gets by creating a project where that is allowed, tells users, service
  accounts and groups of the whole instance from missing ones and tests group memberships of any user. The
  service-level tests pass while the built handler does not hide.
- **Fix recommendation:** In `ListProjectPermissionPolicies` set `filter.ProjectOwner` when the caller was
  admitted by the project role or the delegation and not by the capability `policies:read` (the shared step knows
  which), and refuse `expandGroups=true` for that caller as Q-AUTHZ-197 says, or change the decision. Add an
  architecture test that a hiding switch of a service has a non-test setter; `AsProjectOwner` has the same shape.
- **Regression test:** API test in `internal/api/v1` over the real handler: an Owner without capabilities lists
  with `principal=user:ghost` and gets 200 with no items; with an existing user of a group that a project policy
  names, the group's policy is not in the answer.
- **Dependencies:** Same cause as [SR-072](module-03-authorization-core.md#sr-072) (a hiding switch of the service that no
  handler turns on). Related: [SR-093](module-05-management-api-n-to-z.md#sr-093).

<a id="sr-215"></a>

### SR-215: Routes that pass the coarse check for an anonymous caller tell which keys name a repository

- **Severity / CWE:** Low / CWE-204
- **Status:** Confirmed for cargo's `me` and Conan's `v2/users/authenticate` (stage, dispatcher and handler
  traced); for Terraform's discovery the route table and the handler were read, the match of the path below
  `/api/terraform/<project>/<key>/` was taken from `format.go:483` and `:568` and not traced further
- **Fixed:** 2026-12-24, by the change "without signing in, nobody can find out which repository names exist by asking cargo's
  login page or Terraform's discovery document" (package SRL-ROUTES-1; R-ARCH-008, R-TF-002, R-CARGO-014, Q-ARCH-1602; ADR-550
  and ADR-907 amended). Terraform's discovery document below a repository's path answers a caller without a credential with the
  same `401` for every name, before any lookup; such a caller reaches the handler only on a host bound to the repository, and
  `Register` refuses the flag on any other route. Cargo's `me` is a constant answer: `303` to the token page for every name,
  `404` on an endpoint that names no page of the web interface. The builder ran the changed tests against the old code first:
  they failed for the reason the finding names. Not run: a real `cargo`, `terraform` or `tofu`. What stays, as decided: the
  login routes of npm and Conan still tell whether a name is a repository of the format (H-2720, which now names Conan's route
  and callers with any valid token; SRF-LOGINNAMES-1 decides it for good), and behind a Bastion `me` can still answer `401`
  while the main installation has no public repository (H-4673).
- **Module:** Sweep: A filter, an id or a reference is resolved before the access decision, so the answer tells a
  hidden thing from a missing one
- **Location:** `internal/api/dispatch/dispatcher.go:509-545` (`serveRoute`: `route.Identity` skips the coarse
  check, `anonymousPasses` lets a `DenyUnauthenticated` through) and `:571-600` (`resolve`);
  `internal/formats/cargo/routes.go:183-184` with `internal/formats/cargo/owners.go:29` (`handleMe`);
  `internal/formats/terraform/format.go:199-202` with `internal/formats/terraform/handlers.go:41` (`discovery`);
  `internal/formats/conan/routes.go:230-231` with `internal/formats/conan/login.go:43` (`handleAuthenticate`);
  the stage that lets the request in is `internal/auth/stage.go:702-716` (`noCredential`)
- **Description:** On an endpoint that admits anonymous requests, every other protocol route answers an anonymous
  caller 401 before the repository is looked up, for an existing private repository and for a missing one alike.
  These three routes reach `resolve` without a decision that allowed the caller. `resolve` answers 404
  `repository_not_found` "no repository is named ..." for a missing key, 404 "The repository is not a <Format>
  repository." for a repository of another format, and 404 "The repository is disabled." for a disabled one. An
  existing repository of the format reaches the handler: cargo answers 303 to the token page whatever the
  repository's level, Terraform answers 200 with `login.v1` (or the 401 challenge), Conan answers 401 without
  credentials and 200 with the caller's token for any valid token. The comment of `resolve` says it runs "after the
  decision allowed the request ... so the key is one the caller may name" (Q-ARCH-263); for these routes it did
  not. The specification knows the mechanism for npm's login routes only (H-2720) and names it as the reason
  against the same flag elsewhere (`docs/spec/architecture.md:18858`, `docs/spec/formats/vsx.md:2921`), while
  `docs/security/terraform.md:237` says the caller "learns nothing about which repository the host serves", which
  holds on a bound host only.
- **Trigger condition:** An anonymous caller on an endpoint with `auth.anonymous: true` asks
  `GET /api/cargo/<p>/<k>/me` for names it guesses: 303 is a Cargo repository, "is not a Cargo repository" is one
  of another format, "is disabled" a disabled one, `repository_not_found` with the name a free key. The Conan
  route gives the same to an anonymous caller and to every token holder.
- **Impact:** Without a credential, the names, the format and the disabled state of private and hidden
  repositories of every project can be enumerated. Names only, no content. The anonymous refusals are bounded per
  address by `refusedPerHour` (R-LIM-025) only where a 404 counts as refused; `serveRoute` marks it for callers
  with a credential alone.
- **Fix recommendation:** Give a route that is reached without an allowing decision one answer for every name: in
  `serveRoute`, when the caller passed by `Identity` or `anonymousPasses` and `resolve` fails with not found,
  another format or disabled, answer what an existing private repository of the format answers (the 401
  challenge), unless a `Read` decision allows the caller. cargo's `me` does not read the repository and can become
  a constant route (`Route.Constant`, the choice of the decision beside `architecture.md:18858`). If the
  behaviour is kept, widen H-2720 to these routes and correct the sentence of `docs/security/terraform.md`.
- **Regression test:** Test in `internal/api/dispatch` with a fake format that declares an `AnswersAnonymous` and
  an `Identity` route: an anonymous request for a missing key, for a private repository of the format and for one
  of another format must get the same status and body.
- **Dependencies:** Sibling of [SR-071](module-03-authorization-core.md#sr-071) and
  [SR-071](module-03-authorization-core.md#sr-071); the documented npm instance is H-2720 below.

## Documented gaps the review met again

Gaps the project has already written down (an `H-` id, a decision), met again in the code. They are not findings.

| Documented as | What | Severity | Where |
|---|---|---|---|
| H-2720 (`docs/spec/identity-and-authentication.md:8301`, linked from `docs/security/command-line-login.md:116`) | npm's login start and legacy login are identity routes: the repository is resolved without a coarse check, so an unauthenticated caller gets 200 for a key that names an npm repository and 404 for one that does not | Low | `internal/api/dispatch/dispatcher.go:517`, `internal/formats/npm/routes.go:108`, `internal/formats/npm/handlers_login.go` |
| R-REPO-071, Q-REPO-372 (by design, no H id) | A member reference `upstream/<key>` of a virtual repository answers its state to whoever configures the repository | Info | `internal/repository/members.go:258` (`checkMember`) |

## Checked and found sound

| Defence | Where |
|---|---|
| The shared step decides `action` forms and `projectRole` with `project` before the handler; a non-member gets 404 "The project ... does not exist." for a real and a missing project alike | `internal/api/v1/authorize.go` (`decide`, `hideProject`, `projectRoleAdmits`, `RequireAction`) |
| A refused read is the hiding 404 for a repository the index does not know and for one that hides; one test pins both | `internal/authz/decide.go` (`refusal`), `internal/authz/errors.go`, `internal/authz/e13_test.go:225-228` |
| A manage refusal becomes the hidden 404 when the caller may not read either, before any lookup | `internal/api/v1/mirror_api.go:315` (`hiddenOr`), `requireMirrorReader`, `requireMirrorWriter`, `exposed` |
| Read decided first, then the lookup; `repository_not_found` mapped to the engine's 404 | `internal/api/v1/repositories_api.go` (`GetRepository`, `listRepositories`, `projectSeen`, `readsConfig`), `repositories_batch_api.go` (`BatchGetRepositories`) |
| The blob of a malware find is 404 unless a repository the caller reads holds it; the rescan resolves a repository under `settings:write` only | `internal/api/v1/malware_api.go:486` (`GetMalwareBlob`), `malwareRepoID` |
| Signature object and releases: lookups after the decision, rows filtered by `readableOf`; the gate read answers the reader's own bytes for a hidden repository | `internal/api/v1/signatures_views.go:840`, `signatures_gate.go:367` (`requireGateRead`), `signatures_gate_releases.go` (`releasesPage`, `releaseReps`, `impactReleased`, `blockWithdrawals`), `signatures_api.go` (`ofProject`) |
| Cleanup: decided with `hiddenOr`, then `ByName` | `internal/api/v1/cleanup_api.go` (`cleanupRepo`, `cleanupDecide`, `cleanupRun`, `KeepCleanupMark`) |
| Cache entries and Debian coordinates: read decided before the lookup | `internal/api/v1/cache_api.go` (`requireCacheReader`, `ListCacheEntries`), `deb_coordinates.go` (`PutDebCoordinates`) |
| Delivery rules and requests: reader or writer decided before the target is resolved | `internal/api/v1/delivery_rules_api.go` (`requireRuleReader`, `requireRuleWriter`, `requireRepoReader`, `readerOrModeWriter`, `deliveryTarget`), `delivery_requests_api.go` (`requestSetup`, `requestDecider`) |
| Remote downloads, download syncs, upstream catalogue: decided in the setup, ids scoped to the decided repository | `internal/api/v1/remote_downloads_api.go` (`downloadSetup`, `packageSetup`), `download_syncs_api.go`, `upstream_catalogue_api.go` (`catalogueSetup`) |
| Deprecation, yank and npm version acts decide deploy first: 403 for a hidden and a missing repository alike | `internal/api/v1/deprecation_api.go` (`localPackageRequest`), `npm_versions.go` (`npmRequest`), `yank_api.go` |
| Upload tokens, file links, item properties, index state: `ByName` only after the shared step decided the declared action; a link the caller may not manage is the 404 of a missing one | `internal/api/v1/upload_tokens_api.go:100` (`screenPublishTarget`), `file_links_api.go:33` and `:231`, `properties_api.go:317`, `index_state.go:151` |
| Owners: the change target is decided before the principal is resolved; lists are scoped to what the caller reads | `internal/api/v1/ownership_api.go`, `internal/authz/ownership.go` (`changeTarget`, `Owners`, `OwnedBy`) |
| Tokens and keys: a token the caller may not see is the 404 of a missing one; the technical issuer is decided before the account lookup | `internal/api/v1/tokens_api.go` (`loadVisible`, `accountOwner`, `GetToken`), `technical_tokens_api.go` (`technicalIssuer`), `ollama_keys_api.go` (`RevokeOllamaKey`), `ci_accounts_api.go` |
| Storage quota of a repository and status badges: one "not found" answer; the badge is decided as the anonymous caller | `internal/api/v1/storage_quota_api.go` (`readableRepository`), `status_badges_api.go` |
| Vulnerability lists: an unknown or unreadable repository or project in a filter is the empty set, never a 404 | `internal/api/v1/vulnerabilities_api.go` (`findingRepos`, `findingDetail`) |
| Package lists, namespaces and searches: the repository filter is no lookup; scope "unknown, or not visible: nothing" | `internal/api/v1/packages_api.go` (`packageScopes`, `packageFilter`, `addAvailable`), `namespace_api.go`, `search_items_api.go` (`fileSearchScope`) |
| Jobs and Bastions: readable job or the capability first, then the id | `internal/api/v1/jobs_api.go` (`readableJob`, `mayCancel`), `bastion_registrations_api.go` (`GetBastion`, `UpdateBastion`, `RevokeBastionToken`) |
| Permission check and explain: the gate before the references; an unreadable repository answers as missing | `internal/api/v1/authz_api.go` (`CheckPermissions`), `internal/authz/explain_service.go` (`Explain`) |
| Limits: the read is decided before `explain`; suggestions are scoped | `internal/api/v1/usage_api.go` (`ExplainLimits`, `ownerSeesSubject`, `GetMyLimits`, `SuggestLimitSubjects`) |
| CI mappings of a project read selectors in the project's context only | `internal/api/v1/ci_mappings_api.go` (`refuseInlinePaths`, `selector.matches`) |
| Signature anchors of a repository: one answer for an unknown anchor and one out of scope | `internal/repository/validate.go:363` (`checkSignatureAnchors`) |
| The files service answers a lookup's outcome only after an allowing decision on every path but the copy target | `internal/files/files.go:314-328` (`locate`, `resolved`) |
| The authentication stage answers 401 for every request without a credential on an endpoint that admits no anonymous request, the open routes included | `internal/auth/stage.go:702-716` (`noCredential`) |
| The dispatcher decides the route's action before `resolve` on every route without `Identity` or `AnswersAnonymous` | `internal/api/dispatch/dispatcher.go:516-527` |

## Not reviewed

The places of this class the reviewer listed and did not read.

| Not read | Why |
|---|---|
| `internal/api/v1/scim_api.go` | Budget; SCIM is reached with its own credential, not by project roles |
| `internal/api/v1/agent_api.go` and the tools of `internal/agent` | Budget; the tools call the handlers read above, not verified per tool |
| `internal/api/v1/ci_issuers_api.go`, `ci_project_api.go`, `ci_delegations_api.go`, `ci_issuances_api.go` | Budget; issuer and mapping references of a project Maintainer were not traced |
| `internal/api/v1/projects_api.go` (`SetProjectMember`, `LookupProjectPrincipals`) | A module reviewer holds the principal lookup of an Owner as by design; not traced again |
| `internal/api/v1/upstream_repositories_api.go` (`listFormatUpstreamRepositories`) | Budget |
| `terraform_keys.go`, `signing_keys.go`, `ansible_api.go`, `ansible_signatures.go`, `generic_latest.go`, `ollama_remote_key.go`, `reindex.go`, `resolution_api.go`, `guide_api.go` of `internal/api/v1` | All declare an `action` form, which the shared step decides before the handler; the handlers were not read one by one |
| `internal/api/v1/audit_api.go`, `avatar_api.go`, `cli_login_api.go` | Budget; `audit:read` alone, the caller's own avatar, the login flow of H-2720 |
| `internal/api/v1/limits_api.go` (`limitPlace`, `whoOf`) and the list and export paths of `usage_api.go` | Module 5 holds findings there; only the already reported instances were compared |
| `internal/api/v1/vulnerabilities_views_api.go` (summary and trend filters) | Budget; they use `findingRepos`, call sites not read |
| `internal/items`, `internal/jobs` id selections; the raw `/files` handler (`internal/rawfiles`) | Budget |
| Format handlers below the dispatcher (cross-repository references such as OCI mounts, npm dist-tags of a virtual, Conan and Maven searches) | Only the dispatcher and the three flagged routes were read; H-661 (OCI mount timing) and H-155 are documented and were not traced |
| Timing differences between a hidden and a missing thing | Out of what a static read shows; answers were compared by status, code and body only |

## Notes

- The decisive fact for this class: a refused write (`deploy`, `manage`, `delete`) is 403 whether or not the repository
  exists, and only a refused read is the hiding 404. Code that tolerates the 403 of a write decision and then looks the
  repository up has no hiding at all. `grep -rn 'Status() [!=]= 40[34]' internal --include='*.go'` finds exactly the two
  sites of the first two findings.
- A second recurring shape: the hiding lives in a service behind a switch (`AsProjectOwner`, `ListFilter.ProjectOwner`),
  the service's tests set the switch, and no handler does. Both switches have no non-test setter today.
- The sibling list was built from `api/openapi.yaml`: of 630 operations, 225 leave the decision to the handler
  (`authenticated`, `public`, or `projectRole` without a project); to these came about 95 call sites of `ByName`, `ByID`
  and the principal and project lookups in `internal/api/v1`, and the dispatcher's flagged routes.
- Met again and left with the reviewers who hold them as notes: `LiftLimitBlock` (`usage_api.go:226`) and
  `requireImpactRight` (`signatures_gate_lists.go:241`) answer 404 for an id nobody has and 403 for one of another
  project (ids are UUIDs); `gateRepository` answers 422 for a deb or system repository before `requireGateRead`;
  `updateAnchor` and `DeleteProjectSignatureAnchor` answer two different "no trust anchor" texts. Cleanup runs and marks
  by id answer different 404 texts for a missing id and for a run of a hidden repository; the ids are UUIDs, no finding.
- `docs/security/tokens-and-credentials.md` line 325 ("verified, no leak") and `docs/security/terraform.md` line 237
  ("learns nothing about which repository the host serves") each state more than the code holds; the third and the
  fifth finding say where.
- No file of the repository was changed, no build and no test was run.
